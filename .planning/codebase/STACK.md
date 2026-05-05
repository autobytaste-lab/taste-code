# Codebase Stack

Live refreshed: 2026-05-05T14:28Z
Workspace: `/Users/dev/autobytaste/taste-code`
Graph: refreshed 2026-05-05T14:11:39Z, 409 indexed Go/Python/JavaScript files, 8,565 nodes, 53,518 edges.


## Product And Active Implementations

- **TasteCode** is a CLI agent harness for autonomous coding workflows with REPL, one-shot prompts, session persistence, provider routing, tools, MCP, plugins, policy, telemetry, cron, remote triggers, codebase scanning, and Flutter desktop UI (`README.md`).
- **Primary active implementation:** Go module `github.com/autobytaste-lab/tastecode-go` in `go/go.mod`; root README labels Go as v0.1.0 and Rust as stable/reference.
- **Desktop/browser client:** Flutter app in `clients/flutter/tastecode_ui` connects to the Go `tastecode web` runtime API; `pubspec.yaml` declares `desktop_drop`, `file_selector`, `http`, `flutter_lints`, and Flutter SDK dependencies.
- **Legacy/reference implementation:** Rust workspace in `rust/Cargo.toml` with crates under `rust/crates/*`; CI/release workflows still target Rust binaries.
- **Workflow/support Python:** `go/plugins/gsd/tools/gsd.py`, `go/plugins/video/tools/video.py`, Python support under `src/`, root porting tests under `tests/`, and `.github/scripts/check_doc_source_of_truth.py`.

## Languages Observed

- GSD deterministic scan: Go 328 files, Markdown 308, Rust 96, Python 73, Swift 5, HTML 1.
- Knowledge graph indexes Go/Python/JavaScript and was refreshed to 409 files: Go 328, Python 73, JavaScript 8. JavaScript entries include local browser-profile artifacts, so graph language counts should not be treated as product source counts.
- Flutter/Dart and macOS native files are present under `clients/flutter/tastecode_ui` but are not covered by the current graph language index.

## Manifests And Toolchains

- `go/go.mod` — Go 1.24.0 module.
- `clients/flutter/tastecode_ui/pubspec.yaml` — Flutter app package `tastecode_ui`, SDK `^3.5.0`.
- `rust/Cargo.toml` — Rust workspace edition 2021, `unsafe_code = "forbid"`, workspace members `rust/crates/*`.
- `.github/workflows/rust-ci.yml` — Rust CI: `cargo fmt --all --check`, `cargo test --workspace`, `cargo clippy --workspace`, plus doc source-of-truth Python check.
- `.github/workflows/release.yml` — release binary build for Rust crate `rusty-claude-cli` on Linux x64 and macOS arm64.
- No root `package.json`, Makefile, `pyproject.toml`, or requirements file was found in the top-level manifest scan.

## Important Go Dependencies

From `go/go.mod`:

- TUI: `github.com/charmbracelet/bubbletea`, `github.com/charmbracelet/lipgloss`.
- Transports/web: `github.com/gorilla/websocket`, standard `net/http` server in `go/internal/webui/server.go`.
- Graph/storage: `modernc.org/sqlite`.
- File/glob matching: `github.com/bmatcuk/doublestar/v4`, `github.com/gobwas/glob`.
- Terminal/support indirects: `github.com/muesli/termenv`, `github.com/rivo/uniseg`, `golang.org/x/sys`, `golang.org/x/term`.

## Local Commands

Documented and/or live-inspected commands:

- Go REPL: `cd go && go run ./cmd/tastecode` (`go/README.md`).
- Go Web UI/API: `cd go && go run ./cmd/tastecode web --open` or `web --host 127.0.0.1 --port 8765` (`README.md`, `go/README.md`).
- Flutter app: `cd clients/flutter/tastecode_ui && flutter run -d macos --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765` (`go/README.md`, `README.md`).
- One-shot prompt: `cd go && go run ./cmd/tastecode -- "summarize this repo"`.
- Go full tests: `cd go && go test ./...`.
- Go focused test listing was exercised with `go test -list . ./internal/api ./internal/runtime ./internal/tui ./internal/webui ./cmd/tastecode`; it produced a long list but the shell wrapper timed out after output.
- Rust CI commands from workflow: `cargo fmt --all --check`, `cargo test --workspace`, `cargo clippy --workspace` from `rust/`.

## Runtime Configuration Signals

- Workspace config is `.tastecode/settings.json`.
- Current local config uses `defaultProvider: "codex"`, `auth: "oauth"`, `baseURL: "https://chatgpt.com/backend-api/codex"`, `model: "gpt-5.5"`, `openAIAPI: "responses"`, and `permissionMode: "danger-full-access"`.
- Knowledge graph config is enabled with `autoUpdate: true`, local storage `.tastecode/graph`, languages Go/TypeScript/JavaScript/Python, and embeddings disabled.
- Current config defines a GitHub MCP server launched by Docker.

## Confidence

High for Go/Rust/Flutter manifests and documented commands. Medium for Python packaging because no package manifest was found; Python appears used as scripts/plugins/tests rather than a packaged app.
