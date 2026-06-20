# Built-in Tool Search Quality Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Improve Go runtime `tool_search` quality for built-in tools with deterministic aliases, intents, categories, usage guidance, and cleaner ranking.

**Architecture:** Keep the current `tool_search` handler and registry flow stable, but enrich the internal built-in search documents and scorer. Add curated metadata in a focused runtime file, extend search result fields additively, and keep plugin/runtime/MCP tools out of scope for this first implementation.

**Tech Stack:** Go, standard library only, existing `go/internal/runtime` tool registry and test suite.

---

## File Structure

- Create: `go/internal/runtime/tool_search_metadata.go`
  - Owns curated built-in search metadata and stopword helpers.
  - No tool execution logic.
- Modify: `go/internal/runtime/tool_registry.go`
  - Applies metadata when building searchable built-in specs.
  - Leaves plugin/runtime specs unenhanced for this first version.
- Modify: `go/internal/runtime/mvp_tool_specs.go`
  - Extends search types and scoring while preserving current fields and behavior.
- Modify: `go/internal/runtime/tool_registry_test.go`
  - Adds quality fixtures and scorer regression tests.
- Modify: `go/internal/runtime/tool_registry_test.go`
  - Also owns handler-level tests for `handleToolSearchBuiltin` because it is in the same `runtime` package and already covers tool search behavior.

---

### Task 1: Add failing quality tests for enriched search metadata

**Files:**
- Modify: `go/internal/runtime/tool_registry_test.go`

- [ ] **Step 1: Add helper functions for asserting ranked search results**

Add these helpers near the existing `searchToolSpecs` tests in `go/internal/runtime/tool_registry_test.go`:

```go
func requireToolSearchTop(t *testing.T, query string, want string) {
	t.Helper()
	reg := NewGlobalToolRegistry()
	out := reg.Search(query, 5)
	if len(out.Matches) == 0 {
		t.Fatalf("Search(%q) returned no matches; want %q first", query, want)
	}
	if out.Matches[0].Name != want {
		t.Fatalf("Search(%q) top match = %q; want %q; all matches: %#v", query, out.Matches[0].Name, want, out.Matches)
	}
}

func requireToolSearchContains(t *testing.T, query string, maxResults int, want string) ToolSearchMatch {
	t.Helper()
	reg := NewGlobalToolRegistry()
	out := reg.Search(query, maxResults)
	for _, match := range out.Matches {
		if match.Name == want {
			return match
		}
	}
	t.Fatalf("Search(%q, %d) did not include %q; matches: %#v", query, maxResults, want, out.Matches)
	return ToolSearchMatch{}
}
```

- [ ] **Step 2: Add product-level quality tests**

Add this test below `TestGlobalToolRegistrySearchNoMatches`:

```go
func TestBuiltInToolSearchQualityExamples(t *testing.T) {
	tests := []struct {
		query string
		want  string
	}{
		{query: "ripgrep", want: "rg"},
		{query: "find code references", want: "rg"},
		{query: "understand repository", want: "codebase_explore"},
		{query: "make a short video", want: "video"},
		{query: "screen capture", want: "macos_screen_record"},
		{query: "page screenshot", want: "browser_screenshot"},
	}
	for _, tc := range tests {
		t.Run(tc.query, func(t *testing.T) {
			requireToolSearchTop(t, tc.query, tc.want)
		})
	}
}
```

- [ ] **Step 3: Add test for additive guidance fields**

Add this test below `TestBuiltInToolSearchQualityExamples`:

```go
func TestBuiltInToolSearchReturnsGuidanceMetadata(t *testing.T) {
	match := requireToolSearchContains(t, "ripgrep", 5, "rg")
	if match.Category != "code_search" {
		t.Fatalf("rg category = %q; want code_search", match.Category)
	}
	if !strings.Contains(strings.ToLower(match.WhenToUse), "search") {
		t.Fatalf("rg when_to_use = %q; want guidance mentioning search", match.WhenToUse)
	}
}
```

- [ ] **Step 4: Add stopword-heavy natural language regression test**

Add this test below the guidance metadata test:

```go
func TestBuiltInToolSearchDampensStopwordHeavyQueries(t *testing.T) {
	reg := NewGlobalToolRegistry()
	out := reg.Search("what tool should I use to search files", 5)
	if len(out.Matches) == 0 {
		t.Fatal("expected file/code search matches")
	}
	allowedTop := map[string]struct{}{
		"rg":          {},
		"grep_search": {},
		"glob_search": {},
	}
	if _, ok := allowedTop[out.Matches[0].Name]; !ok {
		t.Fatalf("top match for stopword-heavy file search = %q; want one of rg/grep_search/glob_search; matches: %#v", out.Matches[0].Name, out.Matches)
	}
}
```

- [ ] **Step 5: Run tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestBuiltInToolSearch|TestGlobalToolRegistrySearch' -count=1
```

Expected: FAIL. The failures should show missing `Category` and `WhenToUse` fields at compile time, or wrong/no top matches before implementation.

- [ ] **Step 6: Commit failing tests**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_registry_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "test: define built-in tool search quality examples"
```

---

### Task 2: Add search metadata types and curated built-in metadata

**Files:**
- Create: `go/internal/runtime/tool_search_metadata.go`
- Modify: `go/internal/runtime/mvp_tool_specs.go`

- [ ] **Step 1: Create metadata file**

Create `go/internal/runtime/tool_search_metadata.go` with:

```go
package runtime

// ToolSearchMetadata contains curated built-in search quality signals.
type ToolSearchMetadata struct {
	Aliases   []string
	Intents   []string
	Category  string
	WhenToUse string
	Priority  int
}

var builtinToolSearchMetadata = map[string]ToolSearchMetadata{
	"rg": {
		Aliases:   []string{"ripgrep", "code search", "regex search", "text search"},
		Intents:   []string{"find code references", "search file contents", "find text in workspace", "search code with regex"},
		Category:  "code_search",
		WhenToUse: "Use when you need fast text or regex search across workspace files.",
		Priority:  4,
	},
	"grep_search": {
		Aliases:   []string{"grep", "file content search", "text search"},
		Intents:   []string{"search file contents", "find text in files", "find code references"},
		Category:  "code_search",
		WhenToUse: "Use when you need workspace-bounded file content search with context lines.",
		Priority:  3,
	},
	"glob_search": {
		Aliases:   []string{"glob", "file name search", "find files"},
		Intents:   []string{"find files by pattern", "list matching paths", "search filenames"},
		Category:  "file_search",
		WhenToUse: "Use when you need to find files by path or glob pattern before reading them.",
		Priority:  2,
	},
	"lsp": {
		Aliases:   []string{"language server", "references", "definition", "symbols", "diagnostics"},
		Intents:   []string{"find code references", "go to definition", "inspect diagnostics", "find symbols"},
		Category:  "code_intelligence",
		WhenToUse: "Use when you need language-server definitions, references, hover, symbols, or diagnostics.",
		Priority:  3,
	},
	"knowledge_graph_search": {
		Aliases:   []string{"code graph search", "symbol search", "graph search"},
		Intents:   []string{"find symbols", "find packages", "find tests", "search code knowledge graph"},
		Category:  "code_intelligence",
		WhenToUse: "Use when you need symbol, file, package, or test discovery from the indexed code graph.",
		Priority:  3,
	},
	"codebase_explore": {
		Aliases:   []string{"explore codebase", "map repository", "codebase map", "repo overview"},
		Intents:   []string{"understand repository", "inspect architecture", "map codebase", "explore project context"},
		Category:  "code_intelligence",
		WhenToUse: "Use before targeted file reads when you need an evidence-backed map of the codebase.",
		Priority:  5,
	},
	"video": {
		Aliases:   []string{"short video", "video workflow", "app demo video", "smart reframe"},
		Intents:   []string{"make a short video", "create app demo video", "reframe video", "generate video plan"},
		Category:  "media",
		WhenToUse: "Use for video planning, short-form workflows, smart reframing, or mobile-ready app demos.",
		Priority:  5,
	},
	"browser_screenshot": {
		Aliases:   []string{"page screenshot", "browser capture", "capture web page", "web screenshot"},
		Intents:   []string{"take page screenshot", "capture browser page", "save website screenshot"},
		Category:  "browser",
		WhenToUse: "Use after starting or navigating a browser session when you need a screenshot of the current page.",
		Priority:  4,
	},
	"macos_screen_record": {
		Aliases:   []string{"screen capture", "screen recording", "record screen", "desktop capture"},
		Intents:   []string{"record screen", "capture desktop video", "make screen recording"},
		Category:  "macos",
		WhenToUse: "Use on macOS when you need to record the screen to a local .mov file.",
		Priority:  4,
	},
	"macos_vm_service_screenshot": {
		Aliases:   []string{"flutter screenshot", "app screenshot", "vm service screenshot"},
		Intents:   []string{"capture flutter app screenshot", "take app image", "screenshot running app"},
		Category:  "macos",
		WhenToUse: "Use when a Flutter or Dart VM Service URI is available and you need an app screenshot.",
		Priority:  3,
	},
	"web_search": {
		Aliases:   []string{"internet search", "web lookup", "search web"},
		Intents:   []string{"search the web", "look up current information", "find online sources"},
		Category:  "web",
		WhenToUse: "Use when current web information or cited search results are needed.",
		Priority:  3,
	},
	"tool_search": {
		Aliases:   []string{"find tool", "tool discovery", "search tools"},
		Intents:   []string{"find the right tool", "discover available tool", "choose tool"},
		Category:  "tool_discovery",
		WhenToUse: "Use when you need to discover a deferred or specialized built-in tool by capability.",
		Priority:  2,
	},
}

var toolSearchStopwords = map[string]struct{}{
	"a": {}, "an": {}, "and": {}, "for": {}, "how": {}, "i": {}, "in": {}, "make": {},
	"need": {}, "of": {}, "should": {}, "the": {}, "to": {}, "tool": {}, "use": {}, "what": {}, "with": {},
}

func builtinSearchMetadataForTool(name string) ToolSearchMetadata {
	return builtinToolSearchMetadata[name]
}

func isToolSearchStopword(term string) bool {
	_, ok := toolSearchStopwords[canonicalToolToken(term)]
	return ok
}
```

- [ ] **Step 2: Extend `SearchableToolSpec` and `ToolSearchMatch`**

In `go/internal/runtime/mvp_tool_specs.go`, replace the current `ToolSearchMatch` struct with the version below. Also move the existing `SearchableToolSpec` type out of `go/internal/runtime/tool_registry.go` and define it here, near the tool search output types:

```go
// SearchableToolSpec is a lightweight spec for tool search indexing.
type SearchableToolSpec struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Aliases     []string
	Intents     []string
	Category    string
	WhenToUse   string
	Priority    int
}

// ToolSearchMatch represents a single match from tool search.
type ToolSearchMatch struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Score       float64 `json:"score"`
	Category    string  `json:"category,omitempty"`
	WhenToUse   string  `json:"when_to_use,omitempty"`
}
```

Also remove the old `SearchableToolSpec` definition from `go/internal/runtime/tool_registry.go` to avoid duplicate type definitions. Keep package-level comments concise.

- [ ] **Step 3: Run tests to check compile state**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestBuiltInToolSearch|TestSearchToolSpecs' -count=1
```

Expected: FAIL. The code should compile after removing the duplicate type, but quality tests should still fail because metadata is not applied and scoring is not enriched.

- [ ] **Step 4: Commit metadata types**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_search_metadata.go /Users/dev/autobytaste/taste-code/go/internal/runtime/mvp_tool_specs.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_registry.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add built-in tool search metadata model"
```

---

### Task 3: Apply metadata to built-in searchable specs

**Files:**
- Modify: `go/internal/runtime/tool_registry.go`
- Modify: `go/internal/runtime/tool_registry_test.go`

- [ ] **Step 1: Add a failing test that metadata is attached to registry specs**

Add this test near `TestGlobalToolRegistrySearch`:

```go
func TestGlobalToolRegistrySearchableSpecsIncludeBuiltInMetadata(t *testing.T) {
	reg := NewGlobalToolRegistry()
	var found bool
	for _, spec := range reg.searchableToolSpecs() {
		if spec.Name == "video" {
			found = true
			if spec.Category != "media" {
				t.Fatalf("video category = %q; want media", spec.Category)
			}
			if len(spec.Intents) == 0 {
				t.Fatal("video should include search intents")
			}
			if spec.WhenToUse == "" {
				t.Fatal("video should include when-to-use guidance")
			}
		}
	}
	if !found {
		t.Fatal("expected video in searchable built-in specs")
	}
}
```

- [ ] **Step 2: Implement metadata application helper**

In `go/internal/runtime/tool_registry.go`, add this helper near `searchableToolSpecs`:

```go
func searchableSpecFromBuiltIn(spec ToolSpec) SearchableToolSpec {
	metadata := builtinSearchMetadataForTool(spec.Name)
	return SearchableToolSpec{
		Name:        spec.Name,
		Description: spec.Description,
		Aliases:     metadata.Aliases,
		Intents:     metadata.Intents,
		Category:    metadata.Category,
		WhenToUse:   metadata.WhenToUse,
		Priority:    metadata.Priority,
	}
}
```

- [ ] **Step 3: Use the helper for built-ins**

In `searchableToolSpecs`, replace the built-in append block:

```go
specs = append(specs, SearchableToolSpec{
	Name:        spec.Name,
	Description: spec.Description,
})
```

with:

```go
specs = append(specs, searchableSpecFromBuiltIn(spec))
```

- [ ] **Step 4: Preserve base search quality examples by making selected base tools searchable**

The current code excludes `glob_search`, `grep_search`, and `rg` from `tool_search`. Because the approved quality goals include natural-language discovery of code/file search tools, adjust the exclusion switch so only direct always-advertised editing/shell primitives remain excluded:

```go
switch spec.Name {
case "bash", "read_file", "write_file", "edit_file":
	continue
}
```

This keeps `rg`, `grep_search`, and `glob_search` discoverable by `tool_search` while still avoiding low-value shell/edit primitives in discovery results.

- [ ] **Step 5: Run focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestGlobalToolRegistrySearchableSpecsIncludeBuiltInMetadata|TestBuiltInToolSearchReturnsGuidanceMetadata' -count=1
```

Expected: The metadata attachment test should PASS. The guidance metadata test may still fail until scoring returns `rg` for `ripgrep`.

- [ ] **Step 6: Commit metadata application**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_registry.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_registry_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: enrich built-in tool search specs"
```

---

### Task 4: Implement enriched deterministic scoring

**Files:**
- Modify: `go/internal/runtime/mvp_tool_specs.go`

- [ ] **Step 1: Add field scoring helper**

In `go/internal/runtime/mvp_tool_specs.go`, replace `toolSearchTermScore` with this version and add the helpers immediately above it:

```go
func toolSearchFieldTermScore(term string, values []string, exactScore, tokenScore int) int {
	canonicalTerm := canonicalToolToken(term)
	if canonicalTerm == "" {
		return 0
	}
	score := 0
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			continue
		}
		lower := strings.ToLower(strings.TrimSpace(value))
		canonicalValue := canonicalToolToken(value)
		if lower == term || canonicalValue == canonicalTerm {
			if exactScore > score {
				score = exactScore
			}
		}
		if toolSearchTokenMatches(canonicalToolSearchTokens(value), canonicalTerm) && tokenScore > score {
			score = tokenScore
		}
	}
	return score
}

func toolSearchTermScore(term string, spec SearchableToolSpec) int {
	canonicalTerm := canonicalToolToken(term)
	if canonicalTerm == "" {
		return 0
	}

	name := strings.ToLower(spec.Name)
	canonicalName := canonicalToolToken(spec.Name)
	nameTokens := canonicalToolSearchTokens(strings.ReplaceAll(spec.Name, "_", " "))
	descTokens := canonicalToolSearchTokens(spec.Description)

	score := 0
	if name == term {
		score += 8
	}
	if canonicalName == canonicalTerm {
		score += 12
	}
	if toolSearchTokenMatches(nameTokens, canonicalTerm) {
		score += 4
	}
	score += toolSearchFieldTermScore(term, spec.Aliases, 10, 7)
	score += toolSearchFieldTermScore(term, spec.Intents, 8, 6)
	score += toolSearchFieldTermScore(term, []string{spec.Category}, 5, 3)
	if toolSearchTokenMatches(descTokens, canonicalTerm) {
		score += 3
	}
	return score
}
```

- [ ] **Step 2: Add meaningful term parsing helper**

Add this helper below `canonicalToolSearchTokens`:

```go
func meaningfulToolSearchTerms(lowered string) (required []string, optional []string) {
	for _, term := range strings.Fields(lowered) {
		if rest, ok := strings.CutPrefix(term, "+"); ok && len(rest) > 0 {
			if !isToolSearchStopword(rest) {
				required = append(required, rest)
			}
			continue
		}
		if !isToolSearchStopword(term) {
			optional = append(optional, term)
		}
	}
	return required, optional
}
```

- [ ] **Step 3: Update `searchToolSpecs` term parsing and match output**

Inside `searchToolSpecs`, replace the current required/optional parsing block with:

```go
required, optional := meaningfulToolSearchTerms(lowered)
terms := optional
if len(required) > 0 {
	terms = make([]string, 0, len(required)+len(optional))
	terms = append(terms, required...)
	terms = append(terms, optional...)
}
if len(required) == 0 && len(terms) > 1 {
	required = append(required, terms...)
}
if len(terms) == 0 && strings.TrimSpace(lowered) != "" {
	terms = canonicalToolSearchTokens(lowered)
}
```

Then, after summing term scores for each candidate, add the priority boost:

```go
if score > 0 && spec.Priority > 0 {
	score += spec.Priority
}
```

Update the `select:` match construction to include metadata:

```go
matches = append(matches, ToolSearchMatch{
	Name:        spec.Name,
	Description: spec.Description,
	Score:       100.0,
	Category:    spec.Category,
	WhenToUse:   spec.WhenToUse,
})
```

Update the final match construction to include metadata:

```go
matches = append(matches, ToolSearchMatch{
	Name:        c.spec.Name,
	Description: c.spec.Description,
	Score:       float64(c.score),
	Category:    c.spec.Category,
	WhenToUse:   c.spec.WhenToUse,
})
```

- [ ] **Step 4: Run focused quality tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestBuiltInToolSearch|TestSearchToolSpecs|TestGlobalToolRegistrySearch' -count=1
```

Expected: PASS for old search tests and new quality examples. If `find code references` does not put `rg` first, increase `rg` priority to `6` in `tool_search_metadata.go` and rerun.

- [ ] **Step 5: Commit enriched scoring**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/runtime/mvp_tool_specs.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_search_metadata.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: score built-in tool search metadata"
```

---

### Task 5: Add handler-level coverage for output compatibility

**Files:**
- Modify: `go/internal/runtime/tool_registry_test.go`

- [ ] **Step 1: Add handler JSON output test**

Add this test to `go/internal/runtime/tool_registry_test.go`:

```go
func TestHandleToolSearchBuiltinReturnsEnhancedFields(t *testing.T) {
	out, err := handleToolSearchBuiltin(`{"query":"ripgrep","max_results":1}`)
	if err != nil {
		t.Fatalf("handleToolSearchBuiltin returned error: %v", err)
	}
	var decoded ToolSearchOutput
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("invalid tool_search JSON output: %v\n%s", err, out)
	}
	if len(decoded.Matches) != 1 {
		t.Fatalf("matches length = %d; want 1; output: %#v", len(decoded.Matches), decoded)
	}
	match := decoded.Matches[0]
	if match.Name != "rg" {
		t.Fatalf("top match = %q; want rg; output: %#v", match.Name, decoded)
	}
	if match.Category != "code_search" {
		t.Fatalf("category = %q; want code_search", match.Category)
	}
	if match.WhenToUse == "" {
		t.Fatal("expected when_to_use guidance")
	}
}
```

Add `encoding/json` to the `go/internal/runtime/tool_registry_test.go` import block.

- [ ] **Step 2: Add raw string fallback and empty query test**

Add these tests below the enhanced-fields test:

```go
func TestHandleToolSearchBuiltinRawStringFallbackStillWorks(t *testing.T) {
	out, err := handleToolSearchBuiltin(`ripgrep`)
	if err != nil {
		t.Fatalf("handleToolSearchBuiltin raw string returned error: %v", err)
	}
	var decoded ToolSearchOutput
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("invalid tool_search JSON output: %v\n%s", err, out)
	}
	if len(decoded.Matches) == 0 || decoded.Matches[0].Name != "rg" {
		t.Fatalf("raw string top match should be rg; output: %#v", decoded)
	}
}

func TestHandleToolSearchBuiltinEmptyQueryErrors(t *testing.T) {
	_, err := handleToolSearchBuiltin(`{"query":""}`)
	if err == nil {
		t.Fatal("expected empty query error")
	}
	if !strings.Contains(err.Error(), "tool_search requires a query") {
		t.Fatalf("empty query error = %v; want tool_search requires a query", err)
	}
}
```

The existing `go/internal/runtime/tool_registry_test.go` import block already includes `strings`; keep that import for this test.

- [ ] **Step 3: Run handler tests**

Run the exact tests in the chosen package:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestHandleToolSearchBuiltin' -count=1
```

Expected: PASS.

- [ ] **Step 4: Commit handler tests**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_registry_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover enhanced tool search handler output"
```

---

### Task 6: Run full runtime verification and polish comments

**Files:**
- Verify: `go/internal/runtime/mvp_tool_specs.go`
- Verify: `go/internal/runtime/tool_registry.go`
- Verify: `go/internal/runtime/tool_search_metadata.go`
- Verify: `go/internal/runtime/tool_registry_test.go`

- [ ] **Step 1: Run full runtime tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -count=1
```

Expected: PASS.

- [ ] **Step 2: Run gofmt**

Run:

```bash
gofmt -w /Users/dev/autobytaste/taste-code/go/internal/runtime/mvp_tool_specs.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_registry.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_search_metadata.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_registry_test.go
```

Expected: no output.

- [ ] **Step 3: Re-run focused and full tests after formatting**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestBuiltInToolSearch|TestHandleToolSearchBuiltin|TestSearchToolSpecs|TestGlobalToolRegistrySearch' -count=1 && go test ./internal/runtime -count=1
```

Expected: PASS for both commands.

- [ ] **Step 4: Inspect diff for scope control**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff -- /Users/dev/autobytaste/taste-code/go/internal/runtime/mvp_tool_specs.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_registry.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_search_metadata.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_registry_test.go
```

Expected: diff only covers search metadata, scoring, output fields, and tests. No plugin/runtime/MCP tool inclusion beyond leaving existing loops intact.

- [ ] **Step 5: Commit final formatting changes when present**

Run `git -C /Users/dev/autobytaste/taste-code diff --quiet -- go/internal/runtime/mvp_tool_specs.go go/internal/runtime/tool_registry.go go/internal/runtime/tool_search_metadata.go go/internal/runtime/tool_registry_test.go`. If it exits non-zero because formatting changed tracked files, run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/runtime/mvp_tool_specs.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_registry.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_search_metadata.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_registry_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "chore: polish built-in tool search quality"
```

If the diff command exits zero, record in the task notes that no final formatting commit was necessary.

---

## Final Verification

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -count=1
```

Expected: PASS.

Then confirm the quality examples manually with a tiny temporary test run is unnecessary because `TestBuiltInToolSearchQualityExamples` covers the product-level cases.
