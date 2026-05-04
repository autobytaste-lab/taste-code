# Codebase Testing

Live refreshed: 2026-05-04T00:41Z

## Test Layout

- Go unit tests are colocated with packages as `*_test.go`.
- Live counts for high-traffic packages:
  - `go/internal/api`: 31 Go files, 14 test files.
  - `go/internal/runtime`: 91 Go files, 22 test files.
  - `go/internal/tui`: 25 Go files, 6 test files.
  - `go/internal/mcp`: 22 Go files, 5 test files.
  - `go/internal/knowledgegraph`: 13 Go files, 2 test files.
  - `go/internal/tools`: 20 Go files, 7 test files.
  - `go/cmd/tastecode`: 3 Go files, 1 test file.
- Python root test suite includes `tests/test_porting_workspace.py`; graph highlighted tests for root-file coverage and route/command/tool-pool CLI runs.
- Rust workspace includes crate tests/benches, especially API integration tests under `rust/crates/api/tests` and parity harness material.

## Documented Commands

- Full Go suite: `cd go && go test ./...` (`go/README.md`).
- Run Go app in development: `cd go && go run ./cmd/tastecode`.
- Build Go app: `cd go && go build ./cmd/tastecode`.
- Rust reference build/test commands should be verified with `cd rust && cargo build --workspace` and likely `cargo test --workspace` when Rust parity changes are involved.

## Live Verification Result

Command attempted during mapping:

```sh
cd go && go test ./internal/api ./internal/runtime ./internal/tui ./cmd/tastecode
```

Observed results:

- `go/internal/api`: pass (`ok`, ~0.677s).
- `go/internal/runtime`: pass (`ok`, ~5.481s).
- `go/internal/tui`: build failed.
- `go/cmd/tastecode`: build failed due to the TUI package failure.

Build failure evidence:

```text
internal/tui/bubble_repl.go:359:6: m.applyTurnChangedFilesToSummary undefined (type bubbleREPLModel has no field or method applyTurnChangedFilesToSummary)
internal/tui/bubble_repl.go:387:8: m.applyTurnChangedFilesToSummary undefined (type bubbleREPLModel has no field or method applyTurnChangedFilesToSummary)
internal/tui/bubble_repl.go:403:6: m.applyTurnChangedFilesToSummary undefined (type bubbleREPLModel has no field or method applyTurnChangedFilesToSummary)
```

This is likely related to the current dirty workspace changes in `go/internal/tui/bubble_repl.go`.

## High-Value Package Suites

- Provider routing/auth/SSE: `cd go && go test ./internal/api`.
- Runtime/tool/automation/knowledge graph behaviors: `cd go && go test ./internal/runtime`.
- TUI rendering and REPL behavior: `cd go && go test ./internal/tui`.
- CLI dispatch and GSD slash behavior: `cd go && go test ./cmd/tastecode ./internal/commands ./internal/cli`.
- MCP lifecycle/transports: `cd go && go test ./internal/mcp`.
- Knowledge graph indexing/query: `cd go && go test ./internal/knowledgegraph`.
- Python porting/reference checks: run the project’s Python test command once established; candidate file is `tests/test_porting_workspace.py`.

## Verification Gaps

- Full `go test ./...` was not completed during this mapping because focused tests surfaced a compile error first.
- CI workflow contents were not fully mapped due command timeouts and should be read before changing release/build behavior.
- External provider/MCP tests should avoid real credentials unless explicitly requested; use mocks and local test servers where available (`go/internal/api/mock_service.go`, `mock_service_test.go`).
