# Search Tool Implementation Body Fix Plan

**Goal:** Fix the TasteCode code search flow so searching for an implementation can return the implementation body, not only call sites or a file list.

**Observed issue:** `grep_search`/`rg` currently default to `files_with_matches`. Even when callers ask for content, the tool returns matching lines around every hit, so a symbol search can surface call sites before the defining function/class body. `search_policy.go` can also force broad searches back to file-list mode, which makes the result useful for navigation but not enough to inspect implementation.

**Primary files:**
- `go/internal/tools/file_ops.go`
- `go/internal/runtime/tool_executor.go`
- `go/internal/runtime/handler_builtins.go`
- `go/internal/runtime/search_policy.go`
- `go/internal/runtime/mvp_tool_specs.go`
- `go/internal/tools/file_ops_test.go`
- `go/internal/runtime/tool_executor_test.go`
- `go/internal/runtime/search_policy_test.go`

## Approach

Add an implementation-oriented search mode instead of changing the existing default behavior for every grep call. The safe API shape is additive:

- `output_mode: "implementation"` returns the enclosing implementation block for likely definition matches.
- `symbol: "<name>"` is an optional exact-ish symbol hint used to prioritize definition lines over call sites.
- Keep `files_with_matches`, `content`, and `count` behavior backward-compatible.
- If no implementation block can be identified, return normal content matches plus a note explaining the fallback.

The first implementation should use deterministic parsing heuristics, not embeddings or network calls:

- Go: use `go/parser` and `go/ast` where possible to find `FuncDecl`, `GenDecl`, and type declarations by name and return exact source ranges.
- Brace languages such as Dart, TypeScript, JavaScript, Java, C/C++: use definition-line patterns plus balanced brace expansion.
- Python/YAML-like indentation: use definition-line patterns plus indentation block expansion.
- Unknown file types: return contextual content matches with the existing `context`/`head_limit` caps.

## Tasks

- [ ] Add failing tests that reproduce the bug.
  - Create a fixture with one real implementation and multiple call sites.
  - Run `rg`/`grep_search` with `output_mode: "implementation"` and `symbol`.
  - Assert the result includes the function/class body and excludes unrelated call-site-only snippets when the implementation is found.
  - Add a broad-search regression proving `search_policy.go` does not force implementation mode back to file-list mode.

- [ ] Extend `tools.GrepSearchInput` and output metadata.
  - Add `Symbol *string json:"symbol,omitempty"`.
  - Document `output_mode` accepted values: `files_with_matches`, `content`, `count`, `implementation`.
  - Add optional output fields only if useful for clients, for example `definitions` or `note`; avoid breaking current JSON fields.

- [ ] Implement block extraction in `go/internal/tools/file_ops.go`.
  - Split existing grep execution into reusable stages: collect files, match files, render filenames/content/count.
  - Add `renderImplementationMatches`.
  - Prefer definition-looking matches over call-site matches.
  - Deduplicate overlapping blocks in the same file.
  - Respect `head_limit`, `offset`, binary skipping, workspace boundaries, excludes, includes, and `intent`.

- [ ] Update runtime handlers and schemas.
  - Let `toolExecutor.handleGrepSearch` pass `symbol` through.
  - Mirror the schema in `mvp_tool_specs.go` for both `grep_search` and `rg`.
  - Update `handleGrepSearchBuiltin` if it still serves any registry/direct execution path.

- [ ] Tune search policy.
  - Preserve broad-search file-list protection for default/content searches.
  - Do not override explicit `output_mode: "implementation"` to `files_with_matches`.
  - Keep noise exclusions for generated/session/log paths unless the caller opts into another `intent`.

- [ ] Improve tool guidance.
  - Update `grep_search`/`rg` descriptions to say: use `output_mode: "implementation"` plus `symbol` when the user asks for the implementation/body/definition.
  - Keep `lsp` guidance for exact IDE definitions, but make search itself capable of returning bodies without requiring a second `read_file`.

- [ ] Verify.
  - Run targeted tests:
    - `cd /Users/dev/autobytaste/taste-code/go && go test ./internal/tools ./internal/runtime -run 'Grep|Rg|SearchPolicy|ToolExecutor' -count=1`
  - Run the broader runtime package if targeted tests pass:
    - `cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime ./internal/tools -count=1`

## Acceptance Criteria

- Searching a symbol with `output_mode: "implementation"` returns the implementation body when the definition is in a searched file.
- Call sites may still appear in fallback/content modes, but implementation mode prioritizes actual declarations.
- Existing grep/rg modes remain backward-compatible.
- Broad search protections still prevent noisy unbounded output, except they do not suppress an explicit implementation search.
- Tests cover Go plus at least one brace-language fixture used by the Flutter client, preferably Dart.
