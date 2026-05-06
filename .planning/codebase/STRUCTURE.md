# Codebase Structure

Live refreshed: 2026-05-05T16:45Z
Workspace: `/Users/dev/autobytaste/taste-code`
Graph preflight: updated to 409 indexed Go/Python/JavaScript files, 8,597 nodes, 53,823 edges.

## Root Layout

- `README.md`, `USAGE.md`, `PARITY.md`, `PHILOSOPHY.md`, `ROADMAP.md`, `CLAUDE.md` — product, usage, parity, roadmap, and assistant guidance docs.
- `go/` — active Go implementation and bundled plugins.
- `clients/flutter/tastecode_ui/` — Flutter desktop/web/mobile-capable client for the Go runtime API.
- `rust/` — stable/reference Rust workspace and release target.
- `src/` — Python reference/porting/support modules.
- `tests/` — Python porting/workspace tests.
- `assets/` — product images and visual assets.
- `.planning/codebase/` — seven standard GSD mapping documents.
- `.tastecode/` — local runtime state: settings, graph DB, sessions, GSD metadata, browser profiles, recordings, etc. Treat as local/generated state unless intentionally curated.

## Go Layout

Live inventory under `go/internal` showed package concentration in `runtime` (95 files), `api` (31), `tui` (26), `tools` (22), `mcp` (22), `session` (15), `types` (13), and `knowledgegraph` (13).

- `go/cmd/tastecode/` — process entry, CLI dispatch, REPL/web/prompt setup. `main.go` is a large integration hub.
- `go/internal/api/` — LLM provider clients, provider routing, auth/OAuth, request conversion, SSE parsing, error handling, mock services.
- `go/internal/runtime/` — central conversation runtime, tool executor/registry, permissions, hooks, compaction, codebase scanner, knowledge graph tools, workers/tasks/teams/autonomous flows, browser/macOS/video tool bridges.
- `go/internal/runtime/modelrouting/` — model registry, routing profiles, health, fallback and route preview.
- `go/internal/tui/` — Bubble Tea REPL UI, stream rendering, tool blocks, status bar, diff viewer, session picker, themes, workforce/team displays.
- `go/internal/webui/` — local HTTP runtime API and browser UI bridge. `NewHandler` registers `/api/session`, `/api/settings`, `/api/files`, `/api/todos`, `/api/plugins`, `/api/chat-history`, `/api/sessions`, `/api/diff`, `/api/logs`, `/api/turn`, `/api/ask/`, and terminal routes.
- `go/internal/commands/` and `go/internal/cli/` — slash command registry and command-line argument parsing/help.
- `go/internal/mcp/` — MCP client/server/transports/lifecycle/tool bridge.
- `go/internal/plugin` and `go/internal/plugins` — plugin discovery, lifecycle hooks, manifests, tool registration.
- `go/internal/tools/` — concrete built-in tool implementations.
- `go/internal/config`, `session`, `prompt`, `policy`, `registry`, `remote`, `telemetry`, `tracing`, `types`, `logger`, `lsp`, `oauth`, `skills`, `cron`, `acpx` — cross-cutting packages.

## Plugin And Asset Layout

- `go/plugins/gsd/` — bundled GSD plugin. Python driver `go/plugins/gsd/tools/gsd.py` manages `.planning` and `.tastecode/gsd` state; graph highlighted `scan_codebase`, `codebase_map_docs`, `initial_planning_docs_from_codebase`, `explore_codebase_action`, and `main`.
- `go/plugins/video/` — video planning/reframe/demo plugin with `go/plugins/video/tools/video.py`.
- Plugin assets are markdown under `assets/commands`, `assets/workflows`, `assets/agents`, and `assets/references`.

## Flutter Client Layout

- `clients/flutter/tastecode_ui/lib/main.dart` — single large Flutter UI/runtime-model file and currently dirty.
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart` — focused tests for JSON models, tool summaries, log formatting, todos, attachments, queue preview, terminal helpers; currently dirty alongside `main.dart`.
- `clients/flutter/tastecode_ui/macos/` — macOS runner, entitlements, Xcode project/workspace, CocoaPods support.

## Rust Layout

- `rust/Cargo.toml` workspace includes crates `api`, `commands`, `compat-harness`, `mock-anthropic-service`, `plugins`, `runtime`, `rusty-claude-cli`, `telemetry`, and `tools`.
- `rust/scripts/run_mock_parity_diff.py` is a Python parity helper.

## Entry Points

- Go process: `go/cmd/tastecode/main.go::main`.
- Interactive terminal: `go/cmd/tastecode/main.go::runRepl` and graph-ranked hub `runReplFrontend`.
- Local Web UI/API: `go/cmd/tastecode/main.go::runWeb` → `go/internal/webui/server.go::Serve` / `NewHandler`.
- One-shot prompt: `go/cmd/tastecode/main.go::runPrompt`.
- Core runtime turn loop: `go/internal/runtime/conversation.go::ConversationRuntime.RunTurn`.
- Tool execution: `go/internal/runtime/tool_executor.go::toolExecutor.Execute`.
- MCP server surface: `go/internal/mcp/server.go`.
- GSD plugin: `go/plugins/gsd/tools/gsd.py::main`.
- Video plugin: `go/plugins/video/tools/video.py::main`.
- Python support CLI: `src/main.py::main`.

## Current Workspace State

`git status --short` during live mapping showed two uncommitted files: `clients/flutter/tastecode_ui/lib/main.dart` and `clients/flutter/tastecode_ui/test/runtime_models_test.dart`. Earlier static context mentioned wider Go changes, but live status now narrowed to Flutter only, so this map reflects the current dirty workspace.
