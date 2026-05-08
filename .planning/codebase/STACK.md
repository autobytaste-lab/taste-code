# Codebase Stack

Live refreshed: 2026-05-05T16:45Z
Workspace: `/Users/dev/autobytaste/taste-code`
Graph preflight: stale graph was updated to 409 indexed Go/Python/JavaScript files, 8,597 nodes, 53,823 edges. Graph languages: Go 328, Python 73, JavaScript 8. Static GSD scan saw 1,039 repository files including Markdown, Rust, Swift, HTML, and Dart/Flutter assets not fully represented in graph.

## Product And Active Implementations

- **TasteCode** is a CLI agent harness for autonomous coding workflows with interactive REPL, one-shot prompts, session persistence, multi-provider LLM support, rich tools, MCP, plugins, policy, telemetry, cron, remote triggers, codebase scanning, and a Flutter desktop UI (`README.md`).
- **Active primary runtime:** Go module `github.com/autobytaste-lab/tastecode-go` in `go/go.mod`. `go/cmd/tastecode/main.go` dispatches `help`, `version`, `status`, `doctor`, `repl`, `web`, `prompt`, `resume`, `export`, `skills`, and chat actions.
- **Flutter client:** `clients/flutter/tastecode_ui` is a cross-platform Flutter UI that talks to the Go `tastecode web` runtime API. `clients/flutter/tastecode_ui/pubspec.yaml` declares `desktop_drop`, `file_selector`, `http`, `xterm`, Flutter SDK, `flutter_test`, and `flutter_lints`.
- **Rust reference/stable workspace:** `rust/Cargo.toml` has workspace members under `rust/crates/*` (`api`, `commands`, `compat-harness`, `mock-anthropic-service`, `plugins`, `runtime`, `rusty-claude-cli`, `telemetry`, `tools`). Rust workspace sets edition 2021 and `unsafe_code = "forbid"`.
- **Python workflow/support surface:** bundled plugin drivers `go/plugins/gsd/tools/gsd.py` and `go/plugins/video/tools/video.py`, Python reference/support modules under `src/`, and porting tests in `tests/test_porting_workspace.py`.

## Manifests And Toolchains

- `go/go.mod` — Go 1.24.0 module.
- `clients/flutter/tastecode_ui/pubspec.yaml` — Flutter app package `tastecode_ui`, SDK `>=3.4.0 <4.0.0`.
- `rust/Cargo.toml` — Rust workspace with `crates/*`, edition 2021, clippy lint policy.
- No root `package.json`, `pyproject.toml`, `requirements.txt`, or Makefile was found in the live manifest scan.

## Important Dependencies

From `go/go.mod`:

- TUI: `github.com/charmbracelet/bubbletea`, `github.com/charmbracelet/lipgloss`.
- HTTP/WebSocket/local UI bridge: `github.com/gorilla/websocket`, standard `net/http` (`go/internal/webui/server.go`).
- Terminal PTY support: `github.com/creack/pty`.
- Graph/storage: `modernc.org/sqlite`.
- File/glob matching: `github.com/bmatcuk/doublestar/v4`, `github.com/gobwas/glob`.

From Flutter manifest:

- Local desktop file interactions: `desktop_drop`, `file_selector`.
- Runtime API client: `http`.
- Embedded terminal rendering: `xterm`.

## Documented Local Commands

Evidence from `README.md`, `USAGE.md`, and manifests:

- Go build: `cd go && go build ./cmd/tastecode`.
- Go full tests: `cd go && go test ./...`.
- Go vet: `cd go && go vet ./...`.
- Go Web UI/API: `cd go && go run ./cmd/tastecode web --host 127.0.0.1 --port 8765`.
- Flutter desktop UI: `cd clients/flutter/tastecode_ui && flutter run -d macos --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765`.
- Flutter focused tests/analyze used in this workspace: `flutter test test/runtime_models_test.dart`; `flutter analyze lib/main.dart test/runtime_models_test.dart`.
- Rust build/test/lint: `cd rust && cargo build --workspace`; `cargo test --workspace`; `cargo clippy --workspace --all-targets -- -D warnings`; `cargo fmt --all --check`.
- Python porting test surface: `python -m unittest tests/test_porting_workspace.py` or targeted `python -m src.main ...` commands referenced by tests.

## Runtime Configuration Signals

- Default settings template is embedded in `go/internal/config/types.go::DefaultSettingsJSON` and includes provider/model settings, compaction, Web UI defaults, performance parallelism, knowledge graph, MCP, plan mode, LSP, max iterations, and permission mode.
- Knowledge graph defaults are enabled with `autoUpdate: true`, storage `.tastecode/graph`, languages Go/TypeScript/JavaScript/Python, embeddings disabled.
- Default Web UI config in the template uses host `127.0.0.1`, port `8765`, read-header timeout `15000ms`, file tree depth limits, and chat history limit.
- Current git status during mapping shows uncommitted Flutter UI changes only: `clients/flutter/tastecode_ui/lib/main.dart` and `clients/flutter/tastecode_ui/test/runtime_models_test.dart`.

## Confidence

High for Go/Rust/Flutter manifests, active entrypoints, and documented commands because they were read live. Medium for Python packaging because Python appears script/test/plugin based rather than manifest packaged. Medium for file counts because static GSD and graph cover different language sets and graph intentionally excludes Dart/Rust/Swift.
