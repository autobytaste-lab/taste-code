# Plan

## Roles

- Researcher: verify current web search implementation and tests; collect evidence from graph and file reads.
- Business analyst: confirm user value for deep-research workflows and context efficiency.
- System engineer: keep network, timeout, and permission behavior unchanged; maintain deterministic tests.
- Software architect: preserve existing `SearchResult` contract and avoid broad runtime/API changes.
- Executor: implement parser helper and tests in a small patch.
- QA: run targeted `go test` packages and inspect output.
- Reviewer: check compatibility, edge cases, and residual risks.

## Steps

1. Add snippet extraction helpers in `internal/tools/web_fetch.go`.
2. Associate snippets with DuckDuckGo result links by scanning content after each `result__a` anchor until the next anchor.
3. Preserve empty snippet for generic fallback links and missing snippet markup.
4. Extend `internal/tools/web_search_test.go` to assert snippet extraction and HTML entity decoding.
5. Run targeted tests:
   - `go test ./internal/tools`
   - `go test ./internal/runtime`
6. Record execution, QA, review, and final summary artifacts.
