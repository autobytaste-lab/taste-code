# Codebase Structure

Live refreshed: 2026-05-04T00:41Z

## Root Layout

- `README.md`, `USAGE.md`, `PARITY.md`, `ROADMAP.md`, `CLAUDE.md` — product, usage, parity, and roadmap documentation.
- `go/` — active Go implementation and bundled GSD plugin.
- `rust/` — stable/reference Rust workspace and parity harness material.
- `src/` — Python reference/support data and command/tool pool utilities.
- `tests/` — Python porting/workspace coverage tests.
- `docs/` and `go/docs/` — architecture, compatibility, migration, and GSD tutorial docs.
- `.tastecode/` — local runtime metadata/config/knowledge graph.
- `.planning/` — GSD planning and codebase map artifacts.

## Go Source Structure

From live file inventory and `go/README.md`:

- `go/cmd/tastecode/` — CLI entry point and command orchestration. LSP found many top-level functions in `main.go`, including `main`, `runRepl`, `runPrompt`, `handleReplSlashCommand`, config/MCP/plugin setup, doctor/auth/status/session commands, and LSP registration.
- `go/internal/api/` — provider clients and request/stream handling: `client.go`, `anthropic.go`, `openai_compat.go`, `provider_routing.go`, `codex_oauth.go`, `sse_parser.go`, `prompt_cache.go`, dotenv and mock-service helpers.
- `go/internal/runtime/` — central conversation/tool orchestration: `conversation.go`, `tool_executor.go`, `tool_registry.go`, permissions, compaction, context planning, knowledge graph tools, MCP bridge, subagents/teams/autonomous/automation, worker boot, telemetry, remote triggers, and model routing.
- `go/internal/runtime/modelrouting/` — model registry/router/capability types.
- `go/internal/tui/` — Bubble Tea REPL and renderers: `bubble_repl.go`, status bar, streaming renderer, tool blocks, diff viewer, session picker, pager/search, theme/layout/workforce display.
- `go/internal/commands/` and `go/internal/cli/` — slash command registry/specs and command-line parsing/help/render helpers.
- `go/internal/mcp/` — MCP client/server/transports/lifecycle/status/tool bridge.
- `go/internal/knowledgegraph/` — graph parser/store/query/export/embedding implementations.
- `go/internal/tools/` — concrete tool implementations for bash/file ops/web/agent/task/LSP/skill/PDF/notebook and sandbox helpers.
- `go/internal/session/`, `config/`, `plugin/`, `plugins/`, `prompt/`, `registry/`, `remote/`, `telemetry/`, `tracing/`, `types/` — state, configuration, plugin model, prompt generation, registries, remote dispatch, telemetry, tracing, and shared contracts.

## GSD Plugin Structure

- `go/plugins/gsd/README.md` documents the plugin tool and `.planning` roadmap loop.
- `go/plugins/gsd/tools/gsd.py` is a large Python tool driver; graph identified `main`, `codebase_map_docs`, `initial_planning_docs_from_codebase`, `infer_use_cases`, and document generation helpers as important symbols.
- `go/plugins/gsd/assets/commands/`, `assets/workflows/`, `assets/agents/`, and `assets/references/` contain bundled GSD instruction assets.

## Rust Structure

- `rust/Cargo.toml` defines a workspace over `rust/crates/*`.
- Live inventory found crates: `api`, `commands`, `compat-harness`, `mock-anthropic-service`, `plugins`, `runtime`, `rusty-claude-cli`, `telemetry`, and `tools`.
- Rust is important for parity and legacy behavior validation, but current branch changes are Go-focused.

## Entry Points

Graph and file reads identify likely entry points:

- `go/cmd/tastecode/main.go::main` — process entry and CLI dispatch.
- `go/cmd/tastecode/main.go::runRepl` — interactive REPL mode.
- `go/cmd/tastecode/main.go::runPrompt` — one-shot prompt mode.
- `go/internal/mcp/server.go` — MCP server surface.
- `go/plugins/gsd/tools/gsd.py::main` — GSD plugin tool driver.
- `src/main.py::main` — Python/reference support entry point.

## Current Workspace State

`git status --short` showed modified Go files in `go/cmd/tastecode`, `go/internal/api`, `go/internal/runtime`, and `go/internal/tui`, plus untracked `.planning/`. Treat TUI/API/runtime docs as live against current dirty workspace, not just HEAD.
