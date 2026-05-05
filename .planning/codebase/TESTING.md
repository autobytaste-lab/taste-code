# Codebase Testing

Live refreshed: 2026-05-05T14:28Z
Workspace: `/Users/dev/autobytaste/taste-code`
Graph: refreshed 2026-05-05T14:11:39Z, 409 indexed Go/Python/JavaScript files, 8,565 nodes, 53,518 edges.


## Test Layout

- Go tests are colocated as `*_test.go` across `go/internal/*` and `go/cmd/tastecode`.
- Live `go test -list` over focused packages (`./internal/api ./internal/runtime ./internal/tui ./internal/webui ./cmd/tastecode`) produced extensive test names, especially for provider clients, mock service, runtime tools, TUI, Web UI, and CLI dispatch. The command emitted output but the shell wrapper timed out due to volume; rerun with narrower packages for pass/fail.
- Flutter tests live in `clients/flutter/tastecode_ui/test/runtime_models_test.dart` and cover runtime model parsing, tool summaries, attachments, queued input, and terminal helpers.
- Python tests live in `tests/test_porting_workspace.py`; graph highlighted `test_root_file_coverage_is_complete_when_local_archive_exists`, `test_route_and_show_entry_cli_run`, and `test_command_graph_and_tool_pool_cli_run`.
- Rust tests run through the workspace per `.github/workflows/rust-ci.yml`.

## Documented Verification Commands

- Go full suite: `cd go && go test ./...`.
- Go focused examples: `cd go && go test ./internal/api ./internal/runtime ./internal/tui ./internal/webui ./cmd/tastecode`.
- Go test discovery: `cd go && go test -list . ./internal/api ./internal/runtime ./internal/tui ./internal/webui ./cmd/tastecode`.
- Flutter analyzer/tests used in recent branch work: `cd clients/flutter/tastecode_ui && dart analyze lib/main.dart`; `flutter test test/runtime_models_test.dart`.
- Rust CI: `cd rust && cargo fmt --all --check`; `cargo test --workspace`; `cargo clippy --workspace`.
- Docs source check: `python .github/scripts/check_doc_source_of_truth.py`.

## Important Test Areas

- Provider API: Anthropic/OpenAI-compatible request building, streaming/SSE parsing, OAuth, retry/error classification, mock service, token/capability handling (`go/internal/api/*_test.go`).
- Runtime/tooling: tool registry/executor, permissions, compaction, knowledge graph, model routing, worker/task/team/autonomous surfaces, browser/macOS/video tools (`go/internal/runtime/*_test.go`).
- TUI: Bubble Tea model update/rendering, tool blocks, layout, themes, status bar, session picker (`go/internal/tui/*_test.go`).
- Web UI: server routes, settings/plugins/todos/terminal/chat API behavior (`go/internal/webui/server_test.go`).
- Config: validation, defaults, settings persistence, plugin/Web UI state (`go/internal/config/config_test.go`).
- Porting/parity: Python tests and Rust workspace checks.

## CI Coverage

- GitHub Actions currently visible for Rust CI/release, not Go or Flutter CI.
- `rust-ci.yml` includes formatting, tests, clippy, and docs source-of-truth checks on Rust/docs paths.
- `release.yml` builds Rust `rusty-claude-cli`; no Go binary release workflow was observed in live scan.

## Verification Gaps

- Go/Flutter have documented local commands but no observed GitHub workflow in `.github/workflows`.
- Some live shell wrappers timed out after producing output; use smaller package/test subsets for deterministic pass/fail in Phase 1.
- Integration tests requiring network credentials, Docker MCP, OAuth files, LSP servers, or macOS/Chrome/FFmpeg should be isolated from default CI.
