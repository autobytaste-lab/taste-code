# Codebase Structure

Live refreshed: 2026-05-09T17:06Z  
Workspace: `/Users/dev/autobytaste/taste-code`

## Root Layout

- `README.md`, `go/README.md`, `CLAUDE.md`, docs under `docs/` and `go/docs/` — product and operator/developer documentation.
- `Makefile` — workspace command entrypoint for scripts, Go, Flutter, landing, and builds.
- `.github/workflows/` — release and workspace CI.
- `go/` — active Go implementation and bundled plugins.
- `clients/flutter/tastecode_ui/` — Flutter UI client for the local web/runtime API.
- `landing/tastecode/` — marketing/landing site.
- `scripts/` — release/build scripts such as macOS DMG builder.
- `.planning/codebase/` — this seven-document GSD codebase map.
- `.tastecode/` — local runtime state: graph DB, sessions, agents, GSD metadata, diagnostics, browser profiles; generally generated/local.
- `dist/` — distribution artifacts.

## Go Layout

Live package-size inventory under `go/internal`:

- `go/internal/runtime` — 109 Go files; central conversation runtime, tool executor, automation, teams/tasks/workers, built-in tool bridges, knowledge graph tool adapters.
- `go/internal/api` — 32 files; provider clients, routing, auth/OAuth, SSE/request handling, mock provider tests.
- `go/internal/gateway` — 28 files; project-scoped API gateway and runtime bridge.
- `go/internal/tui` — 27 files; Bubble Tea TUI rendering, tool blocks, layout, status, session picker.
- `go/internal/mcp` — 24 files; MCP clients/transports/oauth/server bridge.
- `go/internal/tools` — 22 files; concrete shell/file/web/LSP/task/skill helpers.
- `go/internal/session` — 17 files; session persistence, compaction, todos, export.
- `go/internal/types`, `go/internal/knowledgegraph` — 13 files each.
- Other cross-cutting packages: `monitor`, `git`, `cli`, `webui`, `prompt`, `config`, `registry`, `plugin`, `commands`, `policy`, `remote`, `oauth`, `lsp`, `logger`, `cron`, `compact`, `telemetry`, `tracing`, `skills`, `recovery`, `railway`, `plugins`, `explorer`, `acpx`.

## Key Go Entry Points

- CLI process: `go/cmd/tastecode/main.go::main`.
- Gateway: `go/cmd/tastecode/main.go::runGatewayServer` and `go/internal/gateway/server.go`.
- Monitor: `go/cmd/tastecode/main.go::runMonitor`.
- Diagnostics: `runDoctor`, `runLocalDoctor`, `buildDiagnosticsPlanningPrompt`, `buildDiagnosticsFixPrompt`.
- Interactive runtime: `runRepl`, `runReplFrontend`, `runLegacyReplLoop`.
- Web runtime: `runWeb` and `go/internal/webui/server.go`.
- One-shot prompt: `runPrompt`.
- Slash/plugin live prompts: `buildGSDCodebaseMapLivePrompt`, `buildGSDDebugLivePrompt`, `buildGSDImproveLivePrompt`, `buildGSDWebsiteCopyLivePrompt`, `buildGSDAutonomousLivePrompt`, `handleReplSlashCommand`.

## Runtime And Tool Files

- `go/internal/runtime/conversation.go` — `ConversationRuntime` and `RunTurn` loop.
- `go/internal/runtime/tool_executor.go` — `NewToolExecutor*` constructors and `toolExecutor.Execute` dispatcher.
- `go/internal/runtime/knowledge_graph_tools.go` — built-in knowledge graph tool handlers.
- `go/internal/runtime/plugin_tools.go` — plugin tool adapter.
- `go/internal/runtime/subagent_tool_executor.go` and `agent_runner.go` — subagent/worker execution paths.
- `go/internal/runtime/modelrouting/` — model route selection and diagnostics.

## Web UI/API Structure

`go/internal/webui/server.go` registers local routes including:

- `/api/health`, `/api/session`, `/api/settings`, `/api/workspaces`.
- `/api/providers`, `/api/providers/models`, `/api/providers/switch`, `/api/providers/codex/oauth/login`.
- `/api/files`, `/api/file`, `/api/todos`, `/api/plugins`, `/api/plugins/`.
- `/api/chat-history`, `/api/sessions`, `/api/diff`, `/api/logs`, `/api/ui/errors`.
- `/api/git/status`, `/api/git/checkout`, `/api/git/action`, `/api/git/apply-patch`, `/api/git/comments`.
- `/api/turn`, `/api/turn/stop`, `/api/workforce`, `/api/workforce/events`, `/api/ask/`.
- `/api/terminals`, `/api/terminals/`.

## Gateway Structure

`go/internal/gateway` has tests for auth, audit, projects, repository, runtime bridge, sandbox, files, runtime APIs, superpower, tools, SQLite store, types, and worker behavior. README examples reference gateway endpoints under `/api/gateway/...` protected by `TASTECODE_GATEWAY_TOKEN`.

## Plugin Layout

- `go/plugins/gsd/` — GSD workflow plugin. `plugin.json` version `1.39.0-rc.4`; Python driver has `scan_codebase`, `infer_run_commands`, `infer_use_cases`, `codebase_map_docs`, `initial_planning_docs_from_codebase`, `explore_codebase_action`, and `main`.
- `go/plugins/video/` — short-form video planning/reframe/demo plugin.
- `go/plugins/voice/` — STT/TTS/translation/voice/dubbing planning/execution plugin.
- `go/plugins/superpower/` — vendored Superpowers skills, version `5.1.0`, upstream commit recorded in `plugin.json`.

## Flutter Structure

- `clients/flutter/tastecode_ui/lib/main.dart` — app shell and compile-time API base wiring.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` — runtime JSON/model helpers and UI model transformations.
- `clients/flutter/tastecode_ui/test/` — model, right-panel, scrollbar, superpower state, and widget tests.
- `clients/flutter/tastecode_ui/macos` and `ios` — generated/native runner projects.
- `clients/flutter/tastecode_ui/.dart_tool` — generated; do not treat as source.

## CI/Release Structure

- `.github/workflows/workspace-ci.yml` runs shell syntax checks, docs source-of-truth check, Go test/vet/build, Flutter test/analyze/build on macOS, and landing check.
- `.github/workflows/release.yml` builds Go binaries for Linux x64 and macOS arm64 on tags/workflow dispatch.
