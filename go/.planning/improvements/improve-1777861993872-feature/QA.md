# QA

Status: satisfied with caveat on shell wrapper timeout reporting.

## Test evidence

| Command | Result | Evidence |
| --- | --- | --- |
| `gofmt -w internal/tools/web_fetch.go internal/tools/web_search_test.go` | Satisfied | Files were formatted; subsequent reads show gofmt-aligned code. |
| `go test ./internal/tools ./internal/runtime` | Satisfied with caveat | Output: `ok github.com/autobytaste-lab/tastecode-go/internal/tools 3.206s` and `ok github.com/autobytaste-lab/tastecode-go/internal/runtime 5.434s`; wrapper later marked timeout. |
| `go test -run 'TestSearchWeb' ./internal/tools` | Satisfied with caveat | Output: `ok github.com/autobytaste-lab/tastecode-go/internal/tools 0.286s`; wrapper later marked timeout. |

## Acceptance checks

- `SearchResult.Snippet` is populated for a DuckDuckGo-style `result__snippet` element adjacent to `result__a`.
- Snippet text is passed through `extractText`, so HTML entities like `&amp;` decode to `&`.
- Domain filtering still runs after extraction; the test includes a blocked result with a snippet and verifies only the allowed result remains.
- Generic fallback link extraction remains unchanged and tested by the existing fallback test.
- No network-dependent tests were added.

## Bugs found/fixed

- No test failures were observed in package output.
- Shell command wrapper intermittently reported timeout even after `go test` printed successful `ok` lines; recorded as tooling caveat, not product defect.

## Residual risk

- DuckDuckGo HTML is parsed heuristically; if markup changes, snippets may be empty. This matches existing best-effort parser behavior for result links.
- The snippet helper stops at the next `result__a` marker, which should prevent cross-result snippet leakage for common DuckDuckGo HTML, but unusual nested markup may still be missed.
