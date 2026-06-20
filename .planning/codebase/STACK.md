# Codebase Stack

Live refreshed: 2026-05-18T16:05Z  
Workspace: `/Users/dev/autobytaste/taste-code`

## Evidence Snapshot

- Required live `codebase_explore` ran against `/Users/dev/autobytaste/taste-code` and mapped 2,000 scanned files with Go, Markdown, JSON, YAML, JavaScript, and Python dominant in the tool's bounded workspace scan.
- GSD first-pass scan reported 2,500 files: Go 535, Markdown 456, Python 41, JavaScript 8, Swift 7, HTML 6.
- Knowledge graph was stale at live-mapping start (`built_at=2026-05-09T17:05:58Z`, 416 files, 9,888 nodes, 66,402 edges) and was refreshed. Current graph status after update: 983 files, 18,802 nodes, 103,914 edges; indexed languages include Go 535, JavaScript 173, Python 261, TypeScript 14. Graph includes local/generated `.tastecode` and plugin-builder artifacts, so path exclusions matter for interpretation.
- Current manifests found live: `Makefile`, `go/go.mod`, `clients/flutter/tastecode_ui/pubspec.yaml`, `clients/flutter/tastecode_ios/pubspec.yaml`, `landing/tastecode/package.json`.
- Root `git status --short` already had tracked work in Flutter UI/runtime model and Go plugin/webui files before these mapping docs were refreshed; do not treat this mapping pass as the only change source.

## Product And Runtime Stack

TasteCode is an AI coding assistant workspace built around a Go runtime and Flutter clients. The README describes a Go CLI/TUI/runtime API with provider routing, tool execution, sessions, gateway APIs, team agents, safety controls, and project-aware workflows, plus Flutter desktop/iOS clients connected to the same runtime API.

Primary implementations:

- **Go runtime** — module `github.com/autobytaste-lab/tastecode-go`, `go/go.mod` declares Go `1.26.2`; process entrypoint is `go/cmd/tastecode/main.go`, which delegates to `go/internal/tastecodeapp.Main(os.Args)`.
- **Go app composition** — `go/internal/tastecodeapp` now owns the large former command/root orchestration surface; graph/package inventory shows 35 Go files.
- **Flutter macOS UI** — package `tastecode_ui`, SDK `>=3.4.0 <4.0.0`, located at `clients/flutter/tastecode_ui`.
- **Flutter iOS UI** — separate package at `clients/flutter/tastecode_ios`; Makefile now checks and builds it explicitly.
- **Landing site** — `landing/tastecode` with npm scripts around Python checks and a static/dev server flow.
- **Python plugin drivers** — bundled workflow tools under `go/plugins/*/tools/*.py`, especially `go/plugins/gsd/tools/gsd.py` for deterministic GSD planning/codebase scans.
- **Local/generated runtime state** — `.tastecode/`, `go/.tastecode/`, `.dart_tool/`, `build/`, and browser profiles are generated/local unless explicitly targeted.

## Go Dependencies (`go/go.mod`)

Direct dependencies observed live:

- `github.com/charmbracelet/bubbletea`, `github.com/charmbracelet/lipgloss` — terminal UI.
- `github.com/gorilla/websocket` and `github.com/creack/pty` — WebSocket and PTY terminal support.
- `modernc.org/sqlite` — local SQLite-backed runtime/gateway/knowledge graph stores.
- `github.com/jackc/pgx/v5` — PostgreSQL client support for gateway/storage surfaces.
- `tailscale.com`, `tailscale.com/client/tailscale/v2`, `github.com/tailscale/hujson` — tailnet runtime access/admin/policy paths.
- `github.com/bmatcuk/doublestar/v4`, `github.com/gobwas/glob` — glob/file matching.

Indirect dependencies include terminal/color/unicode helpers, `golang.org/x/*`, SQLite libc/math/memory support, Tailscale networking stack dependencies, and compression/netlink/platform helpers.

## Flutter Dependencies

`clients/flutter/tastecode_ui/pubspec.yaml` dependencies:

- `http` — local runtime API calls.
- `xterm` — embedded terminal rendering.
- `desktop_drop`, `file_selector` — local file interactions.
- `flutter_markdown_plus`, `flutter_svg` — rendered assistant/UI content.
- `flutter_secure_storage`, `shared_preferences` — persisted auth/preferences.
- `record` — audio capture surfaces.
- `webview_flutter`, `webview_flutter_wkwebview`, `window_manager` — embedded/native desktop behavior.
- Dev: `flutter_test`, `flutter_lints`.

The iOS package is separate and is verified by `make check-flutter`; inspect `clients/flutter/tastecode_ios/pubspec.yaml` before iOS-specific dependency changes.

## Plugin Stack

Live `plugin.json` inventory under `go/plugins/*`:

- `go/plugins/espressif-docs/plugin.json`
- `go/plugins/firecrawl/plugin.json`
- `go/plugins/github/plugin.json`
- `go/plugins/gsd/plugin.json`
- `go/plugins/higgsfield/plugin.json`
- `go/plugins/officeskills/plugin.json`
- `go/plugins/AutoByTaste/plugin.json`
- `go/plugins/text-to-cad/plugin.json`
- `go/plugins/video/plugin.json`
- `go/plugins/voice/plugin.json`

These manifests expose tool schemas and usually delegate to Python drivers in `tools/*.py`.

## Landing Site Dependencies

- `landing/tastecode/package.json` is present. Existing docs and Makefile show `npm run check` invoking `python3 scripts/check.py`; dev/start paths use `python3 -m http.server`.

## Makefile Commands

Root `Makefile` is the current verification/build source of truth:

- `make check` → `check-scripts`, `check-go`, `check-flutter`, `check-landing`.
- `make test` → alias for `check`.
- `make build` → `build-go`, `build-flutter-macos`, `build-flutter-ios`.
- `make check-scripts` → `bash -n server.sh client.sh simulator.sh tui-install.sh scripts/start_monitor_stack.sh scripts/restart_monitor_infra.sh`.
- `make check-go` → `cd go && go test ./... && go vet ./...`.
- `make check-flutter` → checks both `clients/flutter/tastecode_ui` and `clients/flutter/tastecode_ios` with `flutter test && flutter analyze`.
- `make check-landing` → `cd landing/tastecode && npm run check`.
- Build helpers: `make build-go`, `make build-flutter-macos`, `make build-flutter-ios`, `make build-flutter-macos-dmg`.
- Monitor helpers: `make monitor-stack-up`, `make monitor-stack-down`, `make monitor-infra-restart`, `make monitor-grafana-restart`, `make monitor-prometheus-up`, `make monitor-prometheus-down`.

## Runtime Configuration Signals

- Flutter API base is supplied by `--dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765` per README/client docs.
- Provider and auth environment variables referenced in docs/tests include `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `OPENAI_AUTH_TOKEN`, `OPENAI_BASE_URL`, `CODEX_HOME`, xAI/DashScope settings, `RAILWAY_API_TOKEN`, `GITHUB_PERSONAL_ACCESS_TOKEN`, `GITHUB_TOOLSETS`, `TASTECODE_CONFIG_HOME`, `TASTECODE_TODO_STORE`, `TASTECODE_PUBLIC_BASE_URL`, `TASTECODE_CLOUDFLARE_URL`, `TASTECODE_REQUIRE_PAIRING_AUTH`, `TASTECODE_GATEWAY_TOKEN`, `TASTECODE_ACPX_BIN`, and `ACPX_BIN`.
- Local runtime state lives under `.tastecode/`; planning state lives under `.planning/`.

## Confidence

High for manifest/dependency/command mapping because files were read live. Medium for full generated/platform surfaces because graph/code scans include generated local files that must be filtered during implementation planning.
