# Codebase Testing

Live refreshed: 2026-05-05T16:45Z
Workspace: `/Users/dev/autobytaste/taste-code`
Graph preflight: updated to current dirty workspace before mapping.

## Test Layout

- **Go:** 94 `*_test.go` files found under `go/` excluding local `.tastecode` state. Tests are colocated by package under `go/internal/*` and `go/cmd/tastecode`.
- **Flutter:** `clients/flutter/tastecode_ui/test/runtime_models_test.dart` covers runtime model parsing, developer logs, conversation/tool ordering, diffs, todos, plugin summaries, tool display summaries, attachments, queued input, terminal helpers.
- **Python:** `tests/test_porting_workspace.py` uses `unittest` and `subprocess` to validate the Python porting/reference CLI (`python -m src.main ...`), command/tool snapshots, route/show/bootstrap/session/remote/tool-pool surfaces.
- **Rust:** tests are managed through the Rust workspace and documented CI commands in `README.md`/`USAGE.md`/`ROADMAP.md`.

## Documented Verification Commands

- Go: `cd go && go test ./...`; `cd go && go vet ./...`; `cd go && go build ./cmd/tastecode`.
- Go focused examples: `cd go && go test ./internal/api ./internal/runtime ./internal/tui ./internal/webui ./cmd/tastecode`.
- Flutter: `cd clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart`; `flutter analyze lib/main.dart test/runtime_models_test.dart`.
- Rust: `cd rust && cargo test --workspace`; `cargo clippy --workspace --all-targets -- -D warnings`; `cargo fmt --all --check`.
- Python: `python -m unittest tests/test_porting_workspace.py`; individual `python -m src.main ...` commands are exercised by the test file.
- Docs check: `python .github/scripts/check_doc_source_of_truth.py` appears in docs/CI evidence.

## Recently Observed Verification

- Focused Flutter tests/analyzer were run during this session for current dirty Flutter files: `flutter test test/runtime_models_test.dart` printed all 25 tests passed; `flutter analyze lib/main.dart test/runtime_models_test.dart` printed no issues. The shell tool reported timeout after completion text, so rerun directly if a strict exit code transcript is needed.
- Live inventory of Go tests found provider, runtime, TUI, webui, command, config, mcp, plugin, session, tool, and knowledge graph test files. Full pass/fail was not run during mapping.

## Important Go Test Areas

- Provider/API: `go/internal/api/*_test.go` covers Anthropic, OpenAI-compatible, provider routing, OAuth, dotenv/env, HTTP client, SSE parser, mock service, prompt cache, errors.
- Runtime/tooling: `go/internal/runtime/*_test.go` covers conversation loop, permissions, hooks, tool executor, tool registry, file ops, knowledge graph tools, model routing tools, automation/autonomous/team/task/worker/lane events, macOS/browser-like surfaces, telemetry.
- TUI: `go/internal/tui/*_test.go` covers Bubble REPL behavior, stream rendering, layout, themes, tool blocks, workforce status.
- Web UI: `go/internal/webui/server_test.go` is the key local API route test file.
- CLI/commands/config/session: `go/cmd/tastecode/main_test.go`, `go/internal/cli/*_test.go`, `go/internal/commands/*_test.go`, `go/internal/config/config_test.go`, `go/internal/session/*_test.go`.

## CI Coverage

- README documents Rust and Go local verification commands.
- Visible README/ROADMAP references indicate Rust CI has `cargo fmt`, `cargo test --workspace`, `cargo clippy`, and docs source-of-truth checks.
- No Go or Flutter GitHub workflow was confirmed in the live scan; treat Go/Flutter CI coverage as a gap unless discovered later.

## Verification Gaps

- Full `go test ./...`, `go vet ./...`, and Flutter full platform test/build were not run during this mapping.
- Integration tests requiring provider credentials, OAuth files, Docker MCP, LSP servers, browser/Chrome, macOS screen permissions, or FFmpeg/TTS should be optional and isolated from default CI.
- Knowledge graph currently indexes Go/Python/JavaScript only; Dart/Rust/Swift changes need language-native tests/analyzers rather than graph impact alone.
- Shell tool timeouts after output mean future verification should use narrower commands, explicit package lists, or direct terminal runs when strict pass/fail is required.
