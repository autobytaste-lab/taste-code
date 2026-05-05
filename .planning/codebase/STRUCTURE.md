# Codebase Structure

Live refreshed: 2026-05-05T14:28Z
Workspace: `/Users/dev/autobytaste/taste-code`
Graph: refreshed 2026-05-05T14:11:39Z, 409 indexed Go/Python/JavaScript files, 8,565 nodes, 53,518 edges.


## Root Layout

- `README.md`, `USAGE.md`, `PARITY.md`, `PHILOSOPHY.md`, `ROADMAP.md`, `CLAUDE.md` — product, usage, parity, philosophy, roadmap, and assistant guidance docs.
- `go/` — active Go implementation plus bundled plugin assets.
- `clients/flutter/tastecode_ui/` — Flutter client shell for the local Go Web UI/runtime API; includes macOS project files and tests.
- `rust/` — stable/reference Rust workspace and release target.
- `src/` — Python reference/support modules and migration utilities.
- `tests/` — Python porting/workspace coverage tests; graph highlighted `tests/test_porting_workspace.py`.
- `.github/` — release/Rust CI workflows and docs source-of-truth script.
- `.tastecode/` — local runtime metadata, config, sessions, graph, and GSD metadata.
- `.planning/codebase/` — this seven-document GSD codebase map.

## Go Layout

- `go/cmd/tastecode/` — process entry and CLI mode dispatch. Live grep found `main`, `runRepl`, `runWeb`, `runReplFrontend`, and `runPrompt` in `go/cmd/tastecode/main.go`.
- `go/internal/api/` — provider clients, request conversion, streaming/SSE parsing, retry/auth/error handling, mock service, OAuth helpers, and provider routing.
- `go/internal/runtime/` — conversation runtime, tool registry/executor, permission and trust gates, compaction, hooks, codebase scanner, knowledge graph tools, model routing adapters, automation/autonomous/team/worker orchestration, macOS/browser/video tools, telemetry, and remote triggers.
- `go/internal/runtime/modelrouting/` — model registry, routing profiles, health, and fallback selection.
- `go/internal/tui/` — Bubble Tea REPL/UI rendering: stream renderer, tool blocks, status bar, session picker, diff viewer, layout, themes, pager/search, and workforce/team displays.
- `go/internal/webui/` — local HTTP runtime API and browser UI bridge. `Serve` is the package entry point.
- `go/internal/commands/` and `go/internal/cli/` — slash command specs/renderers and command-line parsing/help.
- `go/internal/mcp/` — MCP clients/server/transports/lifecycle/status/tool bridge.
- `go/internal/knowledgegraph/` — graph parser/store/query/export/embedding implementation.
- `go/internal/tools/` — concrete built-in tool implementations for bash, file ops, web, agents, tasks, LSP, skills, notebooks, PDF, sandbox, and helpers.
- `go/internal/config`, `session`, `plugin`, `plugins`, `prompt`, `policy`, `registry`, `remote`, `telemetry`, `tracing`, `types` — cross-cutting state, configuration, plugin model, prompt generation, policy, registries, integrations, metrics, tracing, and shared contracts.

## Plugin And Asset Layout

- `go/plugins/gsd/` — GSD plugin README, Python driver, and assets. Graph identified `scan_codebase`, `codebase_map_docs`, `initial_planning_docs_from_codebase`, `infer_use_cases`, and `main` in `go/plugins/gsd/tools/gsd.py`.
- `go/plugins/video/` — video planning/reframe/demo plugin with Python driver `go/plugins/video/tools/video.py`.
- `go/plugins/*/assets/commands`, `assets/workflows`, `assets/agents`, `assets/references` — bundled command/workflow/agent/reference markdown loaded by plugin tool surfaces.

## Flutter Client Layout

- `clients/flutter/tastecode_ui/lib/main.dart` — single large Flutter UI/runtime-model file in current branch.
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart` — Dart tests for runtime API model parsing, tool summaries, attachments, queued input, terminal helpers.
- `clients/flutter/tastecode_ui/macos/` — macOS runner, generated plugin registrant, CocoaPods Podfile, entitlements, and Xcode project files.

## Rust Layout

- `rust/Cargo.toml` workspace members are `rust/crates/*`.
- Crates found: `api`, `commands`, `compat-harness`, `mock-anthropic-service`, `plugins`, `runtime`, `rusty-claude-cli`, `telemetry`, `tools`.
- `rust/scripts/run_mock_parity_diff.py` is a graph entry point for parity work.

## Entry Points

- Go process: `go/cmd/tastecode/main.go::main`.
- Interactive terminal: `go/cmd/tastecode/main.go::runRepl` and `runReplFrontend`.
- Local app API/browser: `go/cmd/tastecode/main.go::runWeb` → `go/internal/webui/server.go::Serve`.
- One-shot prompt: `go/cmd/tastecode/main.go::runPrompt`.
- Runtime turn loop: `go/internal/runtime/conversation.go::ConversationRuntime.RunTurn`.
- MCP server surface: `go/internal/mcp/server.go`.
- GSD plugin: `go/plugins/gsd/tools/gsd.py::main`.
- Video plugin: `go/plugins/video/tools/video.py::main`.
- Python support: `src/main.py::main`.

## Current Workspace State

`git status --short --untracked-files=no` shows active edits in Flutter UI/macOS files and Go files under `cmd/tastecode`, `docs`, `internal/cli`, `internal/config`, `internal/tui`, and `internal/webui`. Treat this map as live against the dirty workspace rather than HEAD only.
