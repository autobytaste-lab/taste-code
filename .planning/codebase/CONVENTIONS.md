# Codebase Conventions

Live refreshed: 2026-05-05T16:45Z
Workspace: `/Users/dev/autobytaste/taste-code`

## Repository Practices

- Treat Go as the active implementation and Rust as stable/reference/parity-sensitive unless a task explicitly targets Rust.
- Use focused local tests before broad suites, especially around large Go integration packages and Flutter model/UI changes.
- Keep the seven standard GSD codebase documents: `STACK.md`, `STRUCTURE.md`, `ARCHITECTURE.md`, `INTEGRATIONS.md`, `TESTING.md`, `CONVENTIONS.md`, `CONCERNS.md`.
- Use graph preflight for mapping/refactor tasks, but remember graph coverage excludes Dart/Rust/Swift in this workspace.
- Do not assume local `.tastecode/` state is portable; it contains sessions, graph DBs, settings, browser profiles, and GSD metadata.

## Go Conventions

- Standard Go package layout under `go/internal/...`; shared cross-package contracts are in `go/internal/types`.
- Runtime uses option-style construction (`WithToolExecutor`, `WithAllowedTools`, `WithPluginTools`, `WithPermissionPolicy`, `WithPromptContextProvider`, etc.) around `ConversationRuntime`.
- Tool names are canonicalized and dispatched centrally in `go/internal/runtime/tool_executor.go`; add tests near executor/registry when introducing tool surfaces.
- Slash commands are registered in `go/internal/commands/slash_commands.go::NewCommandRegistry`; new commands should include handler tests/spec coverage.
- Configuration defaults live in `go/internal/config/types.go::DefaultSettingsJSON`; changes here affect fresh installs and runtime assumptions.
- Prefer package-local Go tests with descriptive `Test...` names; provider/network behavior should use mocks/fakes.

## Flutter Conventions

- Flutter app should remain a thin client over the Go Web UI API, not a separate runtime.
- Maintain JSON model parity with Go Web UI responses through `clients/flutter/tastecode_ui/test/runtime_models_test.dart`.
- Use `TASTECODE_API_BASE` dart define for non-default local runtime API endpoints.
- Because `lib/main.dart` is currently a large single-file app, prefer small, tested helper functions for model/formatting changes and consider extraction when making sustained UI changes.

## Rust Conventions

- Rust workspace uses edition 2021 and forbids unsafe code at workspace lint level.
- CI/documented gates are `cargo fmt --all --check`, `cargo test --workspace`, and `cargo clippy --workspace --all-targets -- -D warnings`.
- Treat Rust behavior/docs as parity references for Go work unless the roadmap says otherwise.

## Python / Plugin Conventions

- Python under `go/plugins/*/tools` acts as plugin drivers and writes structured JSON to stdout.
- GSD plugin state lives in `.planning` and `.tastecode/gsd`; asset names are simple markdown basenames and validated in `gsd.py`.
- Root `src/` Python modules and `tests/test_porting_workspace.py` support porting/reference workflows; no Python package manifest was found.

## Documentation And Source Of Truth

- Root README describes product promise, Go/Rust split, local commands, provider/auth matrix, and Flutter startup.
- `USAGE.md`, `PARITY.md`, `ROADMAP.md`, `go/docs`, and Rust README contain deeper operational history and verification notes.
- `.github/scripts/check_doc_source_of_truth.py` suggests docs have enforced source-of-truth constraints.

## Tooling Conventions

- Prefer deterministic local commands and mock services over live provider calls.
- For MCP/LSP/browser/macOS/video integrations, document required host tools/permissions and isolate from core tests.
- When reviewing dirty work, check `git status --short` first; live mapping found current uncommitted work only in Flutter files.
