# Codebase Conventions

Live refreshed: 2026-05-05T14:28Z
Workspace: `/Users/dev/autobytaste/taste-code`
Graph: refreshed 2026-05-05T14:11:39Z, 409 indexed Go/Python/JavaScript files, 8,565 nodes, 53,518 edges.


## Repository Practices

- Keep the Go runtime as the active implementation while Rust remains stable/reference and parity-sensitive.
- Prefer package-local tests for Go changes; use focused `go test ./path` commands before broad suites.
- `.planning/codebase` uses seven standard GSD documents: `STACK.md`, `STRUCTURE.md`, `ARCHITECTURE.md`, `INTEGRATIONS.md`, `TESTING.md`, `CONVENTIONS.md`, `CONCERNS.md`.
- `.tastecode/settings.json` is local runtime state; avoid assuming checked-in credentials or provider availability.

## Go Conventions

- Standard Go package layout under `go/internal/...`; shared contracts in `go/internal/types`.
- Runtime integrations are constructor/options driven (`ConversationRuntime` options such as `WithToolExecutor`, `WithAllowedTools`, `WithPluginTools`, `WithPermissionPolicy`, etc.).
- Tests use Go's `testing` package with descriptive `Test...` names and package-local fixtures/mocks.
- Error and provider behavior is heavily tested; prefer adding table/unit tests near changed package.
- Large orchestration files (`cmd/tastecode/main.go`, `runtime/conversation.go`, `webui/server.go`) should be changed carefully and accompanied by targeted tests.

## Flutter Conventions

- Flutter app is a thin local client over the Go Web UI API; maintain JSON model parity with `clients/flutter/tastecode_ui/test/runtime_models_test.dart`.
- Use `TASTECODE_API_BASE` dart-define for non-default local server endpoints.
- macOS file picker/drop behavior depends on CocoaPods/plugin registration and sandbox entitlements.

## Rust Conventions

- Rust workspace uses edition 2021 and `unsafe_code = "forbid"` in `rust/Cargo.toml`.
- CI enforces `cargo fmt`, `cargo test`, and `cargo clippy` for Rust/docs paths.
- Treat Rust as behavior/reference unless a task explicitly targets Rust implementation.

## Documentation And Source Of Truth

- Root README describes the product promise and Go/Rust split.
- `go/README.md` and `go/docs/architecture.md` are Go-specific architecture references.
- `.github/scripts/check_doc_source_of_truth.py` rejects stale branding/links in root/docs files.
- GSD plugin assets contain workflow/agent/reference instructions; changes to GSD behavior should consider both `go/plugins/gsd/tools/gsd.py` and assets.

## Tooling Conventions

- Use graph preflight for mapping/refactor tasks when available.
- Prefer deterministic local tests and mock services before live provider calls.
- For external tools (MCP, LSP, browser, macOS, video), document required local binaries/credentials and isolate failures from core runtime tests.
