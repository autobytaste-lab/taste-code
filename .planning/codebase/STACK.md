# Codebase Stack

Live refreshed: 2026-05-09T17:06Z  
Workspace: `/Users/dev/autobytaste/taste-code`

## Evidence Snapshot

- Static GSD scan saw 1,579 files across Markdown, Go, Python, HTML, Swift, JavaScript, CSS, and TypeScript.
- Knowledge graph was stale at the start of live mapping and was refreshed. Current graph: 416 indexed code files, 9,888 nodes, 66,402 edges; languages: Go 394, JavaScript 12, Python 9, TypeScript 1. The graph intentionally does not cover all generated Flutter/Swift/Markdown files.
- Root manifests found live: `Makefile`, `README.md`, `go/go.mod`, `clients/flutter/tastecode_ui/pubspec.yaml`, `landing/tastecode/package.json`.
- No root `package.json`, `pyproject.toml`, or `requirements.txt` was found in the live max-depth manifest inventory.

## Product And Runtime Stack

TasteCode is a local-first autonomous coding agent runtime with CLI, TUI, local web API/UI, Flutter client, plugin tools, MCP, knowledge graph, provider routing, sessions, diagnostics, and workflow automation.

Primary implementations:

- **Go runtime** — module `github.com/autobytaste-lab/tastecode-go`, Go `1.24.0`, entrypoint `go/cmd/tastecode/main.go`.
- **Flutter client** — package `tastecode_ui`, SDK `>=3.4.0 <4.0.0`, located at `clients/flutter/tastecode_ui`.
- **Landing site** — static/vanilla page under `landing/tastecode`, checked by Python script and served by `python3 -m http.server`.
- **Python plugin drivers** — bundled workflow tools under `go/plugins/*/tools/*.py`, especially `go/plugins/gsd/tools/gsd.py`, `go/plugins/video/tools/video.py`, `go/plugins/voice/tools/voice.py`, and `go/plugins/superpower/tools/superpower.py`.
- **macOS/iOS/desktop generated runners** — Flutter platform projects under `clients/flutter/tastecode_ui/{macos,ios,...}`; treat `.dart_tool` and build artifacts as generated.

## Go Dependencies (`go/go.mod`)

Direct dependencies:

- `github.com/charmbracelet/bubbletea` and `github.com/charmbracelet/lipgloss` — terminal UI.
- `github.com/gorilla/websocket` — local API/websocket behavior.
- `github.com/creack/pty` — terminal PTY support.
- `modernc.org/sqlite` — local SQLite storage/knowledge graph/gateway stores.
- `github.com/bmatcuk/doublestar/v4` and `github.com/gobwas/glob` — glob/file matching.

Indirect dependencies include terminal/color/unicode helpers, `golang.org/x/*`, and SQLite libc/math/memory support.

## Flutter Dependencies (`clients/flutter/tastecode_ui/pubspec.yaml`)

Runtime dependencies:

- `http` — communicates with the local TasteCode API.
- `xterm` — embedded terminal rendering.
- `desktop_drop`, `file_selector` — local file interactions.
- `flutter_markdown_plus` — Markdown rendering.
- `shared_preferences` — persisted client preferences.
- `webview_flutter` and `window_manager` — embedded web/native desktop window behavior.

Dev dependencies: `flutter_test`, `flutter_lints`.

## Landing Site Dependencies (`landing/tastecode/package.json`)

- No bundler is declared. Scripts use Python: `python3 -m http.server` for dev/start and `python3 scripts/check.py` for checks.
- CI uses Node 22 only to run npm scripts around the Python check.

## Makefile Commands

Root `Makefile` is the current source of truth for workspace checks/builds:

- `make check` → `check-scripts`, `check-go`, `check-flutter`, `check-landing`.
- `make test` → alias for `check`.
- `make build` → `build-go` and `build-flutter-macos`.
- `make check-scripts` → `bash -n server.sh client.sh simulator.sh tui-install.sh`.
- `make check-go` → `cd go && go test ./... && go vet ./...`.
- `make check-flutter` → `cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test && flutter analyze`.
- `make check-landing` → `cd /Users/dev/autobytaste/taste-code/landing/tastecode && npm run check`.
- `make build-go` → `cd go && go build ./cmd/tastecode`.
- `make build-flutter-macos` → `cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter build macos --release`.
- `make build-flutter-macos-dmg` → `scripts/build_flutter_macos_dmg.sh`.

## Runtime Configuration Signals

- Flutter API base is read from the compile-time environment key `TASTECODE_API_BASE` in `clients/flutter/tastecode_ui/lib/main.dart`.
- Docs and tests reference provider/env integration for `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `OPENAI_AUTH_TOKEN`, `OPENAI_BASE_URL`, `CODEX_HOME`, `XAI`, `DASHSCOPE`, `RAILWAY_API_TOKEN`, `GITHUB_PERSONAL_ACCESS_TOKEN`, `GITHUB_TOOLSETS`, `TASTECODE_CONFIG_HOME`, `TASTECODE_TODO_STORE`, `TASTECODE_PUBLIC_BASE_URL`, `TASTECODE_CLOUDFLARE_URL`, `TASTECODE_REQUIRE_PAIRING_AUTH`, `TASTECODE_GATEWAY_TOKEN`, `TASTECODE_ACPX_BIN`, and `ACPX_BIN`.
- Local runtime state lives under `.tastecode/` and planning state under `.planning/`.

## Confidence

High for manifest/dependency/command mapping because files were read live. Medium for generated Flutter/iOS/macOS surfaces because the scan includes generated runner files and `.dart_tool` artifacts that should not drive architecture decisions.
