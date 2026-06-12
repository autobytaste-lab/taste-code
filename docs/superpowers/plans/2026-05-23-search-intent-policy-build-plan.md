# Build Plan: Long-Term Fix for Broad / Noisy Search Results

## Objective

Prevent `grep_search` / `rg` from producing huge, noisy, compacted outputs when the assistant performs a broad repo-wide search.

The long-term fix is to make built-in search tools **intent-aware**, **repo-aware**, and **safe by default**.

Default behavior should prioritize source code and documentation while excluding session history, generated files, logs, build artifacts, and dependency directories.

---

## Problem Summary

The earlier issue happened because the assistant searched too broadly across the whole repository.

The search included noisy paths such as:

```text
.tastecode/sessions/**
.tastecode/archive/**
.tastecode/context-backups/**
clients/flutter/tastecode_ui/.dart_tool/**
build/**
logs/**
```

This caused the tool output to contain mostly historical session logs, generated files, and unrelated matches.

That led to:

- huge search output
- compacted tool results
- poor signal-to-noise ratio
- assistant confusion
- unnecessary repeated searching
- conversation appearing “stuck”

The root cause is not that search returned zero matches. The root cause is that the search was not scoped or filtered properly.

---

## Confirmed Relevant Files

The implementation should target the Go runtime tool layer.

### Main executor dispatch

```text
go/internal/runtime/tool_executor.go
```

This file dispatches `grep_search` and `rg`:

```go
case "grep_search", "rg":
    return t.handleGrepSearch(ctx, input)
```

### Built-in handler logic

```text
go/internal/runtime/handler_builtins.go
```

This likely contains or references:

```go
handleGrepSearch
```

The policy should be applied at or near this boundary.

### Tool schema definitions

```text
go/internal/runtime/mvp_tool_specs.go
```

This file defines schemas for:

```text
grep_search
rg
```

The new `intent` field should be added here.

### Tool registry

```text
go/internal/runtime/tool_registry.go
```

This file manages global tool definitions. It probably does not need major changes unless tool metadata or aliases need updating.

---

# Design: Intent-Aware Search

## New Search Intent Field

Add a new optional field to `grep_search` and `rg` inputs:

```go
Intent string `json:"intent,omitempty"`
```

JSON schema field:

```go
"intent": map[string]interface{}{
    "type": "string",
    "enum": []string{
        "code",
        "docs",
        "tests",
        "sessions",
        "logs",
        "generated",
        "all",
    },
    "description": "Search intent. Defaults to code, which excludes sessions, logs, generated files, build outputs, and dependency folders.",
},
```

## Allowed Intents

```text
code
docs
tests
sessions
logs
generated
all
```

## Default Intent

If no intent is provided:

```text
code
```

This is the most important behavioral change.

Current behavior is effectively:

```text
all
```

The desired behavior is:

```text
code
```

---

# Intent Behavior

## `code`

Default.

Search normal source-code and project files.

Exclude:

```text
.git
.tastecode/sessions
.tastecode/archive
.tastecode/context-backups
.tastecode/recordings
.tastecode/screenshots
.dart_tool
build
node_modules
dist
coverage
*.log
```

Use this for normal assistant code investigation.

---

## `docs`

Search documentation-heavy paths.

Prefer:

```text
docs/**
README*
*.md
```

Still exclude:

```text
.tastecode/sessions
.tastecode/archive
.tastecode/context-backups
.dart_tool
build
node_modules
dist
coverage
*.log
```

---

## `tests`

Search test files.

Prefer files like:

```text
*_test.go
*_test.dart
*.test.ts
*.test.js
*.spec.ts
*.spec.js
test/**
tests/**
```

Still exclude noisy generated/session paths.

---

## `sessions`

Search conversation/session history intentionally.

Include:

```text
.tastecode/sessions/**
.tastecode/archive/**
```

This intent is opt-in because session data is very noisy.

---

## `logs`

Search log files intentionally.

Include:

```text
*.log
logs/**
```

Still avoid generated dependency/build directories unless explicitly needed.

---

## `generated`

Search generated or build output intentionally.

Include paths such as:

```text
.dart_tool/**
build/**
dist/**
coverage/**
```

This is opt-in.

---

## `all`

Search everything except maybe `.git`.

This should be explicit and rare.

---

# Default Exclude Globs

For default `intent=code`, apply these excludes:

```text
**/.git/**
**/.tastecode/sessions/**
**/.tastecode/archive/**
**/.tastecode/context-backups/**
**/.tastecode/recordings/**
**/.tastecode/screenshots/**
**/.dart_tool/**
**/build/**
**/node_modules/**
**/dist/**
**/coverage/**
**/*.log
```

These should be applied automatically when:

```text
intent is empty
```

or:

```text
intent == "code"
```

---

# Search Policy Helper

Add a new helper file:

```text
go/internal/runtime/search_policy.go
```

Suggested types:

```go
type SearchIntent string

const (
    SearchIntentCode      SearchIntent = "code"
    SearchIntentDocs      SearchIntent = "docs"
    SearchIntentTests     SearchIntent = "tests"
    SearchIntentSessions  SearchIntent = "sessions"
    SearchIntentLogs      SearchIntent = "logs"
    SearchIntentGenerated SearchIntent = "generated"
    SearchIntentAll       SearchIntent = "all"
)

type SearchPolicy struct {
    Intent              SearchIntent
    ExcludeGlobs        []string
    IncludeGlobs        []string
    PreferredRoots      []string
    FileListFirst       bool
    Warning             string
}
```

Main function:

```go
func BuildSearchPolicy(workspaceRoot, requestedPath, pattern, intent string) SearchPolicy
```

Responsibilities:

1. Normalize intent.
2. Default unknown/empty intent to `code`.
3. Detect whether the requested path is workspace root.
4. Add default excludes for `code`.
5. Add opt-in includes for `sessions`, `logs`, or `generated`.
6. Detect broad repo-root searches.
7. Set `FileListFirst` for broad searches.
8. Return a warning when the search is automatically narrowed.

---

# Intent Normalization

Suggested function:

```go
func normalizeSearchIntent(intent string) SearchIntent {
    switch SearchIntent(strings.ToLower(strings.TrimSpace(intent))) {
    case SearchIntentDocs,
        SearchIntentTests,
        SearchIntentSessions,
        SearchIntentLogs,
        SearchIntentGenerated,
        SearchIntentAll:
        return SearchIntent(strings.ToLower(strings.TrimSpace(intent)))
    default:
        return SearchIntentCode
    }
}
```

Behavior:

```text
""              -> code
"CODE"          -> code
"bad-value"     -> code
"sessions"      -> sessions
"all"           -> all
```

---

# Broad Search Detection

A search should be considered broad when:

1. `path` is empty or workspace root
2. pattern is short or generic
3. output mode is content
4. no restrictive `glob` or `type` is provided

Broad terms include examples like:

```text
search
tool
error
session
not found
no match
handler
config
```

Suggested helper:

```go
func isBroadSearch(pattern string, requestedPath string, workspaceRoot string, glob string, typeFilter string) bool
```

For broad searches, default to file-list-first behavior.

---

# File-List-First Behavior

When the search is broad and repo-root scoped, avoid returning large content immediately.

Instead of returning all matching lines, first return matching files.

Equivalent behavior:

```bash
rg -l ...
```

Result should look like:

```text
Found 24 matching files.

Showing file list first because this was a broad workspace-root search.
Rerun with a narrower path, glob, type, or output_mode=content if line matches are needed.
```

This prevents the tool result from flooding context.

---

# Sessions Must Be Opt-In

Default searches should not include:

```text
.tastecode/sessions/**
.tastecode/archive/**
.tastecode/context-backups/**
```

Searching sessions should require:

```json
{
  "intent": "sessions"
}
```

or:

```json
{
  "intent": "all"
}
```

This prevents historical conversation logs from self-matching and polluting current debugging work.

---

# Schema Updates

Update both tool definitions in:

```text
go/internal/runtime/mvp_tool_specs.go
```

## `grep_search`

Add:

```go
"intent": map[string]interface{}{
    "type": "string",
    "enum": []string{
        "code",
        "docs",
        "tests",
        "sessions",
        "logs",
        "generated",
        "all",
    },
    "description": "Search intent. Defaults to code, which excludes sessions, logs, generated files, build outputs, and dependency folders.",
},
```

## `rg`

Add the same field.

---

# Handler Updates

Update `handleGrepSearch`.

Likely location:

```text
go/internal/runtime/handler_builtins.go
```

Input struct should include:

```go
Intent string `json:"intent,omitempty"`
```

Then build policy:

```go
policy := BuildSearchPolicy(t.baseDir, params.Path, params.Pattern, params.Intent)
```

Depending on the existing implementation, apply policy by:

- adding exclude globs to the search operation
- modifying ripgrep arguments
- filtering candidate files
- changing output mode to file-list-first for broad searches
- appending warning metadata to the result

---

# Output Warning

When default narrowing is applied, include a warning in the result.

Example:

```text
Search narrowed with intent=code.
Excluded sessions, logs, generated files, build outputs, and dependencies.
Use intent=sessions or intent=all to include session history.
```

For broad searches:

```text
Broad workspace-root search detected.
Showing file list first to avoid huge noisy output.
Rerun with a narrower path, glob, type, or intent=all if needed.
```

---

# Noisy Result Detection

Add a second layer of protection after search results are collected.

If most matches are from noisy paths, stop and return a warning instead of huge content.

Noisy paths:

```text
.tastecode/sessions
.tastecode/archive
.tastecode/context-backups
.dart_tool
build
node_modules
dist
coverage
*.log
```

Suggested logic:

```go
if totalMatches > 0 && noisyMatches > totalMatches/2 && policy.Intent == SearchIntentCode {
    return warningResult(...)
}
```

Warning:

```text
Most matches came from session/generated/log paths.
Default code search suppressed noisy output.
Use intent=sessions, intent=generated, intent=logs, or intent=all if that was intended.
```

---

# Tests

Add tests near the implementation.

Suggested file:

```text
go/internal/runtime/search_policy_test.go
```

or if colocated with handler tests:

```text
go/internal/runtime/tool_executor_test.go
```

## Test Fixtures

Create temporary workspace structure:

```text
tmp/
  go/internal/source.go
  docs/AutoByTaste/plan.md
  clients/flutter/tastecode_ui/lib/main.dart
  clients/flutter/tastecode_ui/.dart_tool/generated.js
  .tastecode/sessions/session.jsonl
  .tastecode/archive/sessions/old.jsonl
  build/output.txt
  node_modules/package/index.js
  app.log
```

Each file can contain the same needle:

```text
needle
```

---

## Required Tests

### 1. Defaults to code intent

```go
func TestSearchPolicyDefaultsToCodeIntent(t *testing.T)
```

Expected:

```text
empty intent -> code
unknown intent -> code
```

---

### 2. Excludes sessions by default

```go
func TestSearchPolicyExcludesTastecodeSessionsByDefault(t *testing.T)
```

Given:

```text
.tastecode/sessions/session.jsonl contains needle
go/internal/source.go contains needle
```

Default search should include:

```text
go/internal/source.go
```

Should not include:

```text
.tastecode/sessions/session.jsonl
```

---

### 3. Excludes `.dart_tool` by default

```go
func TestSearchPolicyExcludesFlutterDartToolByDefault(t *testing.T)
```

Default search should not include:

```text
clients/flutter/tastecode_ui/.dart_tool/generated.js
```

---

### 4. Allows sessions with `intent=sessions`

```go
func TestSearchPolicyAllowsSessionsWhenIntentSessions(t *testing.T)
```

Expected result includes:

```text
.tastecode/sessions/session.jsonl
```

---

### 5. Allows all with `intent=all`

```go
func TestSearchPolicyAllowsEverythingWhenIntentAll(t *testing.T)
```

Expected result includes:

```text
go/internal/source.go
.tastecode/sessions/session.jsonl
.dart_tool/generated.js
build/output.txt
```

Maybe still exclude:

```text
.git/**
```

---

### 6. Uses file-list-first for broad repo-root search

```go
func TestSearchPolicyUsesFileListFirstForBroadRepoRootSearch(t *testing.T)
```

Given:

```text
pattern = "search"
path = workspace root
intent = code
```

Expected:

```go
policy.FileListFirst == true
```

---

### 7. Does not file-list-first for narrow search

```go
func TestSearchPolicyDoesNotNarrowExplicitSubdirectorySearch(t *testing.T)
```

Given:

```text
path = go/internal/runtime
pattern = "handleGrepSearch"
```

Expected:

```go
policy.FileListFirst == false
```

---

# Acceptance Criteria

The build is complete when:

1. `grep_search` schema accepts `intent`.
2. `rg` schema accepts `intent`.
3. Missing or invalid intent defaults to `code`.
4. Default searches exclude:
   - sessions
   - archives
   - context backups
   - logs
   - generated files
   - dependency folders
   - build output
5. `intent=sessions` includes session history.
6. `intent=all` includes all searchable paths except maybe `.git`.
7. Broad repo-root searches return file list first instead of massive line output.
8. Tests cover the policy.
9. Existing search behavior still works for narrow path searches.
10. No unrelated provider/UI changes are introduced.

---

# Recommended Patch Order

## Step 1: Read exact `handleGrepSearch`

Open around the function body in:

```text
go/internal/runtime/handler_builtins.go
```

Search for:

```text
handleGrepSearch
```

or:

```text
GrepSearch
```

---

## Step 2: Add policy helper

Create:

```text
go/internal/runtime/search_policy.go
```

Implement:

```go
SearchIntent
SearchPolicy
normalizeSearchIntent
BuildSearchPolicy
isBroadSearch
defaultCodeExcludeGlobs
```

---

## Step 3: Add schema field

Update:

```text
go/internal/runtime/mvp_tool_specs.go
```

For both:

```text
grep_search
rg
```

---

## Step 4: Apply policy in handler

Update the grep input parsing and search execution.

If handler calls into `tools.FileOps`, either:

- pass excludes into `tools.FileOps`, or
- filter results before returning, or
- modify the internal search request type.

The policy must be applied before producing large output.

---

## Step 5: Add tests

Add:

```text
go/internal/runtime/search_policy_test.go
```

Possibly also add integration tests in:

```text
go/internal/runtime/tool_executor_test.go
```

---

## Step 6: Run targeted tests

Run:

```bash
go test ./internal/runtime
```

If search implementation touches `internal/tools`, also run:

```bash
go test ./internal/tools
```

If schemas affect API/provider behavior, run:

```bash
go test ./internal/api
```

---

# Assistant Tool-Use Guidance Update

In addition to code changes, update internal guidance for search usage:

```text
Before running repo-wide search, choose the narrowest likely path.
If searching workspace root, default to intent=code.
Exclude sessions, archives, generated files, build outputs, logs, and dependencies.
If output is compacted or mostly noisy, rerun once with a narrower scope before synthesizing.
Treat zero matches as useful information, not as a blocker.
```

---

# Why This Fix Works

Before:

```text
workspace-root search
+ broad terms
+ no excludes
= huge noisy output from sessions/generated files
```

After:

```text
workspace-root search
+ default intent=code
+ safe excludes
+ broad-search file-list-first
= small, relevant, actionable results
```

This prevents:

- session history self-matches
- generated file noise
- huge compacted output
- irrelevant historical matches
- repeated broad searches
- assistant getting stuck after noisy search

---

# Final Recommendation

Implement this at the `handleGrepSearch` boundary, because that is where both tool aliases converge:

```go
case "grep_search", "rg":
    return t.handleGrepSearch(ctx, input)
```

That gives one policy path for both:

```text
grep_search
rg
```

and avoids duplicating behavior across tools.
