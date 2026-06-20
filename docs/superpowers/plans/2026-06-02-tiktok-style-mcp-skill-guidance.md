# TikTok-Style MCP Skill Guidance Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Update the Plugin MCP Builder skill documentation so future bundled Go MCP plugins follow the canonical `go/plugins/tiktok-mcp` pattern.

**Architecture:** This is a documentation-only change to one skill file. The implementation adds an early routing rule in `Choose The Extension Shape`, then strengthens the existing `Bundled Plugin-Owned Go MCP Server Pattern` section so it explicitly requires TikTok-based artifact alignment, companion operational guide coverage, verification, and recovery guidance.

**Tech Stack:** Markdown skill documentation, repository-local AutoByTaste assets, shell verification with `rg`, `sed`, and `git diff`.

---

## File Structure

- Modify: `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`
  - Responsibility: advisory skill instructions for agents creating or reviewing TasteCode plugins, MCP integrations, and plugin-owned MCP servers.
  - Planned changes:
    - Add a TikTok-style routing rule near `## Choose The Extension Shape`.
    - Replace/strengthen selected paragraphs and bullets inside `### Bundled Plugin-Owned Go MCP Server Pattern`.
    - Preserve existing sections and avoid broad restructuring.
- Read-only reference: `go/plugins/tiktok-mcp/plugin.json`
  - Responsibility: canonical manifest shape for the docs update.
- Read-only reference: `go/plugins/tiktok-mcp/server.go`
  - Responsibility: canonical MCP tool registration and family organization.
- Read-only reference: `go/plugins/tiktok-mcp/assets/skills/tiktok-mcp/SKILL.md`
  - Responsibility: canonical companion operational guide shape.
- Read-only reference: `docs/AutoByTaste/specs/2026-06-02-tiktok-style-mcp-skill-design.md`
  - Responsibility: approved design spec.

No tests are created because this is a documentation-only skill change. Verification is text-based and checks that required guidance is present without incomplete wording or accidental scope expansion.

---

### Task 1: Add Early TikTok-Style Routing Rule

**Files:**
- Modify: `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`
- Reference: `docs/AutoByTaste/specs/2026-06-02-tiktok-style-mcp-skill-design.md`

- [ ] **Step 1: Inspect the current extension-shape section**

Run:

```bash
sed -n '34,70p' /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
```

Expected: output includes `## Choose The Extension Shape`, the MCP/plugin/both rules, and the classification table.

- [ ] **Step 2: Insert the routing rule before `Before editing, classify the target explicitly:`**

In `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`, find this exact paragraph:

```markdown
Avoid duplicating existing built-in tools. Prefer existing runtime APIs over shelling out unless the external project only exposes a CLI.

Before editing, classify the target explicitly:
```

Replace it with:

```markdown
Avoid duplicating existing built-in tools. Prefer existing runtime APIs over shelling out unless the external project only exposes a CLI.

When the user asks for a future MCP plugin similar to `go/plugins/tiktok-mcp`, classify the work as a bundled plugin-owned Go MCP server by default. Do this unless the user explicitly asks for an external package wrapper, a remote HTTP MCP preset, or prompt-only workflow guidance. Inspect `go/plugins/tiktok-mcp` before designing or implementing that shape.

Before editing, classify the target explicitly:
```

- [ ] **Step 3: Verify the routing rule appears in context**

Run:

```bash
sed -n '40,76p' /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
```

Expected: output includes the new paragraph and still includes `Before editing, classify the target explicitly:` followed by the table.

- [ ] **Step 4: Commit the routing rule**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: route tiktok-style mcp plugin requests"
```

Expected: commit succeeds with one modified file.

---

### Task 2: Strengthen the Bundled Go MCP Contract

**Files:**
- Modify: `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`
- Reference: `go/plugins/tiktok-mcp/plugin.json`
- Reference: `go/plugins/tiktok-mcp/server.go`
- Reference: `go/plugins/tiktok-mcp/config.go`
- Reference: `go/plugins/tiktok-mcp/server_test.go`

- [ ] **Step 1: Inspect the current TikTok-style section**

Run:

```bash
sed -n '200,330p' /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
```

Expected: output starts near `### Bundled Plugin-Owned Go MCP Server Pattern` and includes current companion guide, repository shape, manifest, Go server, and acceptance guidance.

- [ ] **Step 2: Replace the opening paragraph with stricter canonical-reference language**

In `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`, find:

```markdown
Use the `go/plugins/tiktok-mcp` implementation as the reference shape when TasteCode should ship and own a local MCP server binary instead of wrapping an external `npx`, Docker, or remote HTTP provider. This is appropriate when the integration needs a curated, versioned tool surface, local token storage, OAuth helpers, mockable API clients, or Go tests in the TasteCode repo.
```

Replace it with:

```markdown
Use the `go/plugins/tiktok-mcp` implementation as the canonical reference shape when TasteCode should ship and own a local MCP server binary instead of wrapping an external `npx`, Docker, or remote HTTP provider. This is appropriate when the integration needs a curated, versioned tool surface, local token storage, OAuth helpers, mockable API clients, or Go tests in the TasteCode repo.

For this shape, inspect the TikTok implementation before writing a design or implementation plan. Treat the pattern as a required contract, not optional advice: the manifest, Go server, README, companion guide skill, focused tests, and bundled binary must describe the same server names, env vars, tools, scopes/toolsets, smoke tests, auth behavior, side effects, and safety rules.
```

- [ ] **Step 3: Strengthen the completion alignment sentence**

Find:

```markdown
Do not mark the workflow complete until the manifest, Go server implementation, README, and guide agree on server names, env vars, tools, scopes/toolsets, and safe smoke-test behavior.
```

Replace it with:

```markdown
Do not mark the workflow complete until the manifest, Go server implementation, README, companion guide, tests, and bundled binary when applicable agree on server names, env vars, registered tools, scopes/toolsets, smoke tests, auth behavior, side effects, redaction rules, and safe-use gates.
```

- [ ] **Step 4: Expand the required repository shape comments without changing the shape**

Find this block:

```markdown
Required repository shape:

```text
go/plugins/<name>-mcp/
  plugin.json          # manifestVersion 2, plugin-owned mcpServers declaration
  main.go              # creates runtime from env and serves stdio MCP
  server.go            # registers MCP tools/toolsets and handlers
  config.go            # reads env, defaults, URLs, timeouts, token dir
  client.go            # external API client; injectable HTTP client for tests
  token_store.go       # local credential/token persistence with safe permissions
  response.go          # structured ok/error MCP response helpers
  server_test.go       # mock server/client tests; no live credentials
  README.md            # build, env, optional live verification
  bin/<name>-mcp       # built binary when bundling a runnable local server
```
```

Replace it with:

````markdown
Required repository shape:

```text
go/plugins/<name>-mcp/
  plugin.json          # manifestVersion 2, plugin-owned mcpServers declaration
  main.go              # creates runtime from env and serves stdio MCP
  server.go            # registers MCP tools/toolsets and handlers; source of truth for tool names
  config.go            # reads env, defaults, URLs, timeouts, token dir
  client.go            # external API client; injectable HTTP client for tests when an API is used
  token_store.go       # local credential/token persistence with safe permissions when OAuth/tokens are used
  response.go          # structured ok/error MCP response helpers
  server_test.go       # mock server/client tests; no live credentials
  README.md            # build, env, optional live verification
  assets/skills/<name>-mcp/SKILL.md  # model-facing guide derived from the implementation
  bin/<name>-mcp       # built binary when bundling a runnable local server
```
````

- [ ] **Step 5: Verify the section has the stronger contract language**

Run:

```bash
rg -n "canonical reference shape|required contract|companion guide, tests|assets/skills/<name>-mcp/SKILL.md" /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
```

Expected: output includes all four phrases from the edited section.

- [ ] **Step 6: Commit the contract strengthening**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: strengthen bundled go mcp contract"
```

Expected: commit succeeds with one modified file.

---

### Task 3: Strengthen Companion Guide Requirements

**Files:**
- Modify: `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`
- Reference: `go/plugins/tiktok-mcp/assets/skills/tiktok-mcp/SKILL.md`

- [ ] **Step 1: Inspect the current companion guide bullet list**

Run:

```bash
sed -n '210,250p' /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
```

Expected: output includes `The guide must reference the implementation, not an imagined API surface:` and the companion guide bullet list.

- [ ] **Step 2: Replace the guide bullet list with the approved stricter list**

In `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`, find the bullet list under:

```markdown
The guide must reference the implementation, not an imagined API surface:
```

Replace the entire bullet list, from `- use the manifest-derived runtime server name` through `- include troubleshooting steps...`, with:

```markdown
- use the manifest-derived runtime server name such as `tastecode-plugin-<name>-mcp-<server>` when known;
- tell agents to discover with the generic `mcp` tool and `__list_tools` before guessing server or tool names;
- list only tools actually registered in `server.go` and present in the manifest toolsets;
- make the first check a safe status/introspection tool, for example `<name>_token_status`;
- document auth, scopes, permissions, side effects, and recovery using `config.go`, token storage code, README defaults, and manifest env descriptors;
- include copy-pasteable `mcp` JSON calls for safe read/status tools;
- clearly gate write, posting, research, destructive, or privileged tools behind the required scopes, permissions, and explicit user confirmation where appropriate;
- include output guidance that redacts tokens, OAuth codes, auth URLs with live codes, private IDs when not needed, full auth headers, signed media URLs, and generated secrets;
- include troubleshooting steps for missing/disabled plugin state, missing credentials, missing bundled binary, unresolved relative commands, MCP discovery failures, stdio framing mismatches, OAuth callback/state/PKCE failures, missing scopes, stale tokens, raw protocol failures, and TasteCode runtime discovery failures.
```

- [ ] **Step 3: Verify guide requirements cover the approved recovery failures**

Run:

```bash
rg -n "missing bundled binary|unresolved relative commands|stdio framing mismatches|PKCE failures|TasteCode runtime discovery failures" /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
```

Expected: output includes one line with the strengthened troubleshooting bullet.

- [ ] **Step 4: Commit companion guide requirement changes**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: require mcp companion guide coverage"
```

Expected: commit succeeds with one modified file.

---

### Task 4: Strengthen Verification and Acceptance Guidance

**Files:**
- Modify: `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`
- Reference: `docs/AutoByTaste/specs/2026-06-02-tiktok-style-mcp-skill-design.md`

- [ ] **Step 1: Inspect current build and runtime acceptance bullets**

Run:

```bash
sed -n '315,350p' /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
```

Expected: output includes `Build and runtime acceptance for this pattern:` and its bullet list.

- [ ] **Step 2: Replace the acceptance bullet list with the stricter verification list**

Under:

```markdown
Build and runtime acceptance for this pattern:
```

Replace the existing bullets through `Optional live checks must be gated...` with:

```markdown
- Build from the Go module with `cd go && go build -o plugins/<name>-mcp/bin/<name>-mcp ./plugins/<name>-mcp` when the plugin bundles a runnable local server binary.
- Run unit tests for the plugin package with mocked HTTP and temporary token/state directories; default tests must not require live credentials or network.
- Verify the manifest validates, the bundled plugin is discoverable, and the relative MCP command resolves from the plugin root.
- Raw protocol smoke test the built binary with `initialize`, `notifications/initialized`, `tools/list`, and one safe smoke tool using the configured stdio framing.
- Through TasteCode when a live app context is available, verify `/api/plugins` shows the bundled plugin, enabled state, MCP server summary, env requirements, smoke tests, and any failure text.
- Use generic `mcp` discovery with the manifest-derived runtime server name and `tool=__list_tools` before calling live tools.
- Optional live checks must be gated by env credentials and must never run in default CI/unit tests.
```

- [ ] **Step 3: Add a concise final consistency check after the acceptance bullets**

Immediately after the acceptance bullet list, add:

```markdown
Final review for this pattern: compare `plugin.json`, `server.go`, `config.go`, `README.md`, `assets/skills/<name>-mcp/SKILL.md`, tests, and `bin/<name>-mcp` when present. If any artifact names a tool, server, env var, scope, smoke test, auth flow, permission, or recovery step that the others contradict, fix the mismatch before reporting completion.
```

- [ ] **Step 4: Verify final consistency and acceptance text exists**

Run:

```bash
rg -n "manifest-derived runtime server name|Final review for this pattern|plugin.json.*server.go.*config.go" /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
```

Expected: output includes the generic `mcp` discovery bullet and final review paragraph.

- [ ] **Step 5: Commit verification guidance changes**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: verify tiktok-style mcp artifacts"
```

Expected: commit succeeds with one modified file.

---

### Task 5: Final Documentation Review

**Files:**
- Modify: `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`
- Reference: `docs/AutoByTaste/specs/2026-06-02-tiktok-style-mcp-skill-design.md`

- [ ] **Step 1: Scan for incomplete or vague wording**

Run:

```bash
rg -n -i 'TBD|TODO|FIXME|placeholder|maybe|should probably|unclear|implement later|fill in details' /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md || true
```

Expected: no output, or only pre-existing unrelated text. If output points to new text from this plan, rewrite that text before continuing.

- [ ] **Step 2: Verify all approved spec acceptance criteria are represented**

Run:

```bash
rg -n "go/plugins/tiktok-mcp|bundled plugin-owned Go MCP server|companion guide|assets/skills/<name>-mcp/SKILL.md|manifest-derived runtime server name|Raw protocol smoke|Final review for this pattern|documentation-only|generator" /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
```

Expected: output demonstrates that the skill now covers routing to TikTok-style bundled MCP, canonical reference, companion guide, manifest-derived server names, raw smoke testing, artifact final review, and no generator/scaffold scope. If `documentation-only` or `generator` does not appear, do not force those exact words into the skill; confirm instead that no generator/scaffold instruction was added.

- [ ] **Step 3: Review the final diff**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff -- /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
```

Expected: diff only changes skill documentation. It must not modify runtime code, generator behavior, plugin manifests, or `go/plugins/tiktok-mcp` implementation files.

- [ ] **Step 4: Commit any final review fixes, if needed**

If Step 1 or Step 3 required fixes, run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: polish tiktok-style mcp guidance"
```

Expected: commit succeeds only if there were final fixes. If there were no final fixes, skip this step.

- [ ] **Step 5: Report final status**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: no uncommitted changes from this plan, except unrelated pre-existing workspace changes listed before implementation began.

Final report should include:

```text
Implemented documentation-only TikTok-style MCP skill guidance.
Changed: go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
Verified: routing rule, canonical TikTok reference, companion guide requirement, artifact alignment, verification/testing, and recovery coverage.
Tests: text verification with rg/sed/git diff; no code tests required for docs-only change.
```

---

## Self-Review

Spec coverage:

- Early routing rule: Task 1.
- Stronger TikTok-style MCP contract: Task 2.
- Companion operational skill requirement: Task 3.
- Verification/testing guidance: Task 4.
- Error and recovery coverage: Task 3 and Task 4.
- Documentation-only scope: File Structure and Task 5 diff review.

Completeness scan:

- This plan contains no incomplete task instructions, unspecified edits, or unresolved implementation steps.
- Each edit step includes exact target text or exact replacement text.

Consistency check:

- All paths use repository paths in the plan body and absolute paths in runnable shell commands.
- The only modified implementation target is `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`.
- Commit messages are documentation-scoped and do not imply runtime or generator work.
