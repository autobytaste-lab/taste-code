# Codebase Structure

Live refreshed: 2026-05-18T16:05Z  
Workspace: `/Users/dev/autobytaste/taste-code`

## Root Layout

- `README.md`, `go/README.md`, `docs/`, `go/docs/`, and `clients/flutter/*/README.md` — product/runtime/client documentation.
- `Makefile` — workspace command entrypoint for scripts, Go, Flutter desktop+iOS, landing checks, builds, and monitor helpers.
- `.github/workflows/` — workspace CI and release automation.
- `go/` — active Go runtime, internal packages, docs, and bundled plugins.
- `clients/flutter/tastecode_ui/` — active Flutter macOS desktop client.
- `clients/flutter/tastecode_ios/` — standalone Flutter iOS client with mobile pairing/chat/right-panel features.
- `landing/tastecode/` — marketing/landing site.
- `deploy/monitor/` — Prometheus/Grafana monitor deployment config.
- `scripts/` — release/build/monitor scripts such as macOS DMG and monitor stack helpers.
- `.planning/codebase/` — this seven-document GSD codebase map.
- `.tastecode/` — local runtime state: graph DB, sessions, agents, GSD metadata, diagnostics, browser profiles, generated plugin-builder/service checkouts; generally local/generated.
- `dist/` — distribution artifacts.

## Current Go Package Shape

Live file-count inventory under `go/internal`:

- `go/internal/runtime` — 125 Go files; conversation runtime, tool executor, automation, teams/tasks/workers, built-in tool bridges, knowledge graph tool adapters, model routing.
- `go/internal/webui` — 38 Go files; local runtime HTTP API, auth/pairing, terminal/chat/workforce/provider/plugin/MCP handlers.
- `go/internal/api` — 36 Go files; provider clients, routing, auth/OAuth, SSE/request handling, mocks/tests.
- `go/internal/tastecodeapp` — 35 Go files; app/CLI composition, REPL/web/prompt/doctor/GSD live workflow orchestration.
- `go/internal/tui` — 32 Go files; Bubble Tea TUI rendering, tool blocks, status, session picker, workforce display.
- `go/internal/gateway` — 31 Go files; project-scoped API gateway, runtime auth sessions, audit, repository/storage/worker/sandbox bridges.
- `go/internal/session` — 28 Go files; session persistence, compaction, todo store, export/import, backend-neutral persistence.
- `go/internal/mcp` — 26 Go files; MCP bridge/client/transports/OAuth/plugin overlay.
- `go/internal/tools` — 24 Go files; concrete shell/file/web/LSP/task/skill helpers.
- `go/internal/types`, `go/internal/monitor`, `go/internal/knowledgegraph` — 13 Go files each.
- Other cross-cutting packages include `tailnet`, `git`, `cli`, `mcpprovider`, `config`, `prompt`, `pluginmcp`, `plugin`, `registry`, `mcpconnect`, `commands`, `skills`, `policy`, `remote`, `oauth`, `lsp`, `logger`, `cron`, `compact`, `telemetry`, `tracing`, `recovery`, `railway`, `plugins`, `explorer`, `acpx`.

## Key Entry Points

- Process entrypoint: `go/cmd/tastecode/main.go::main` → `go/internal/tastecodeapp.Main(os.Args)`.
- Interactive/TUI runtime: `go/internal/tastecodeapp/repl.go`, `repl_web.go`, and Bubble Tea types under `go/internal/tui`.
- Web runtime API: `go/internal/webui/server.go::Serve`, `NewHandler`, `newServer`, and handler files under `go/internal/webui/*_handlers.go`.
- Conversation/tool runtime: `go/internal/runtime/conversation.go`, `tool_executor.go`, `plugin_tools.go`, `knowledge_graph_tools.go`, agent/team/task/worker files.
- GSD deterministic mapper: `go/plugins/gsd/tools/gsd.py::scan_codebase`, `infer_use_cases`, `codebase_map_docs`, `initial_planning_docs_from_codebase`, `explore_codebase_action`.
- Flutter desktop app shell: `clients/flutter/tastecode_ui/lib/main.dart`, `lib/src/tastecode_ui.dart`, and `lib/src/app/taste_code_home*.dart`.
- Flutter iOS app shell: `clients/flutter/tastecode_ios/lib/main.dart`, `lib/src/app/*`, `lib/src/features/chat/chat_screen.dart`, `lib/src/features/pairing/pairing_screen.dart`.
- Landing check/site: `landing/tastecode/package.json`, `landing/tastecode/scripts/check.py`, `landing/tastecode/app.js`.

## Web UI/API Structure

`go/internal/webui/server.go` constructs the runtime API server, opens the runtime SQLite store when needed, starts optional public/tailnet listeners, creates `Terminal 1`, starts bundled services, then wraps `server.routes()` in pairing auth and CORS.

Handler/route evidence from live search and tests includes:

- Runtime/session/settings/workspaces: `/api/health`, `/api/session`, `/api/settings`, `/api/workspaces`.
- Auth/remote: `/api/auth/providers`, `/api/auth/me`, `/api/auth/logout`, `/api/auth/tailscale/login`, `/api/auth/dev/login`, `/api/pairing`, `/api/pairing/verify`.
- Tailnet admin/status: `/api/tailscale/status`, `/api/tailscale/devices`, `/api/tailscale/users`, `/api/tailscale/keys`, `/api/tailscale/policy`, `/api/tailscale/settings`.
- Providers/models: `/api/providers`, `/api/providers/models`, `/api/providers/switch`, `/api/providers/codex/oauth/login`, `/api/providers/model-profiles/...`.
- Files/todos/logs: `/api/files`, `/api/file`, `/api/image`, `/api/todos`, `/api/logs`, `/api/ui/errors`.
- Plugins/MCP: `/api/plugins`, `/api/plugins/...`, `/api/mcp/providers`, install-template/deeplink/catalog/enabled endpoints.
- Chat/runtime: `/api/chat-history`, `/api/sessions`, `/api/turn`, `/api/turn/stop`, `/api/ask/...`, `/api/workforce`, `/api/workforce/events`.
- Git/review/terminal surfaces are covered by dedicated webui handler/test files and README-described project UI behavior.

## Plugin Layout

- Bundled plugin roots live under `go/plugins/{espressif-docs,firecrawl,github,gsd,higgsfield,officeskills,AutoByTaste,text-to-cad,video,voice}`.
- Each plugin has `plugin.json`; most include `tools/*.py` and asset workflows/skills/references.
- GSD maps this codebase deterministically into `.planning/codebase` and `.tastecode/gsd/codebase-map.json`; the live assistant pass should deepen/refresh stale map sections rather than preserve static scan artifacts.

## Flutter Structure

Desktop (`clients/flutter/tastecode_ui/lib`):

- `main.dart` and `src/tastecode_ui.dart` — package entry/library boundary.
- `src/app/` — app bootstrap/config, `TasteCodeHome`, runtime/chat/history/right-panel/shell/workspace/turn-stream adapters.
- `src/auth/` — auth controller/shell/client/token store.
- `src/components/` — chat conversation, composer, right sidebar, plugin marketplace/sidebar, MCP/provider widgets, terminal, server control, AutoByTaste panels.
- `src/data/` — runtime/API DTOs and model transforms such as `runtime_models.dart`, `mobile_runtime_models.dart`, `todo_models.dart`, pairing/push/deep-link helpers.
- `src/design/` and `src/domain/` — theme/responsive tokens and presentation/domain helpers.

Mobile/iOS (`clients/flutter/tastecode_ios/lib`):

- `main.dart`, `src/app/*` — iOS bootstrap/theme/home.
- `src/features/chat/chat_screen.dart`, `src/features/pairing/pairing_screen.dart`, left/right mobile panels.
- `src/data/*` — iOS pairing/push/runtime models; `src/legacy/desktop_shell.dart` keeps compatibility surfaces.

## CI/Release Structure

- `.github/workflows/workspace-ci.yml` runs scripts, docs source-of-truth, Go test/vet/build, Flutter test/analyze/build, and landing checks for relevant branch/path changes.
- `.github/workflows/release.yml` builds release binaries for tagged/manual releases.

## Generated/Local State Guidance

- Exclude `.tastecode/browser-profile-*`, `go/.tastecode/browser-profile-*`, `.dart_tool`, `build`, and `dist` unless the task is explicitly about generated/runtime artifacts.
- The first-pass GSD use cases included generated Flutter build stamp files; treat those as scan noise, not product flows.
