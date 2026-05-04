# Codebase Architecture

Live refreshed: 2026-05-04T00:41Z

## Architectural Shape

TasteCode is layered around a CLI/TUI entry point, a conversation runtime, provider API clients, durable session state, and capability providers (built-in tools, MCP, plugins, LSP, knowledge graph, remote triggers). This matches `go/README.md` and direct reads of `go/cmd/tastecode/main.go`, `go/internal/runtime/conversation.go`, `go/internal/api/client.go`, and `go/internal/runtime/tool_registry.go`.

## Main Runtime Flow

1. `go/cmd/tastecode/main.go` parses CLI arguments and dispatches commands.
2. Interactive mode calls `runRepl`; one-shot mode calls `runPrompt`.
3. CLI setup loads config, provider choices, MCP servers, plugin tools, permissions, LSP servers, and session state.
4. `api.NewClient` in `go/internal/api/client.go` validates runtime config, resolves provider/base URL/auth settings, sets model capabilities, and builds an HTTP client.
5. `runtime.NewConversationRuntime` / `ConversationRuntime.RunTurn` in `go/internal/runtime/conversation.go` pushes user messages, builds prompts/tool definitions, streams model events, executes tool calls, tracks usage, retries empty streams, and triggers compaction.
6. Tool calls flow through runtime tool registries/executors and may dispatch to local tools, MCP servers, plugin tools, LSP, subagent/team/automation helpers, or file/shell operations.
7. Session and UI layers persist/render events, usage, tool blocks, summaries, and state.

## Core Boundaries

- **Entry/UX:** `go/cmd/tastecode`, `go/internal/cli`, `go/internal/commands`, `go/internal/tui`.
- **Conversation core:** `go/internal/runtime`, `go/internal/session`, `go/internal/types`, `go/internal/prompt`.
- **Model providers:** `go/internal/api` plus `go/internal/runtime/modelrouting`.
- **Capabilities:** `go/internal/tools`, `go/internal/mcp`, `go/internal/plugin`, `go/internal/plugins`, `go/internal/lsp`, `go/internal/knowledgegraph`, `go/internal/remote`.
- **Control/ops:** permissions, policy, telemetry, tracing, registries, cron, teams, worker boot, autonomous/automation state.
- **Planning plugin:** `go/plugins/gsd` bridges slash/plugin commands to `.planning` artifacts and bundled GSD assets.

## Graph-Ranked Hubs And Important Symbols

Knowledge graph preflight was refreshed and reports these high-degree hubs:

- Package `runtime` (`go/internal/runtime/agent_routing.go` as package representative) — highest graph degree, broad integration point.
- Package `api` (`go/internal/api/anthropic.go`) — provider/client boundary.
- Package `tui` (`go/internal/tui/bubble_repl.go`) — terminal interaction and live tool rendering.
- `go/cmd/tastecode/main.go::runRepl` — large REPL orchestration function.
- Package `tools`, package `mcp`, package `commands`, package `cli`, package `session`, package `knowledgegraph`, package `config`, package `types`, and package `modelrouting`.
- `runtime.ConversationRuntime.RunTurn` (`go/internal/runtime/conversation.go`) — central turn loop.
- `go/plugins/gsd/tools/gsd.py` — large plugin driver used by `/gsd` commands.

## Provider Routing Architecture

- `go/internal/api/provider_routing.go` maps model prefixes and aliases to providers: Claude/Anthropic, Grok/xAI, OpenAI-compatible, Qwen/DashScope, Kimi/DashScope.
- `go/internal/api/client.go` resolves named providers from config, base URLs, OpenAI/Codex backend mode, OAuth/API-key settings, and model capability overrides.
- `go/internal/runtime/modelrouting/` adds higher-level agent model routing and health/registry tools.
- Current `.tastecode/settings.json` config uses a Codex OAuth OpenAI-compatible backend with `defaultProvider: codex` and `openAIAPI: responses`.

## GSD Architecture

- `/gsd map` is backed by `go/plugins/gsd/tools/gsd.py` and writes `.planning/codebase` plus `.tastecode/gsd/codebase-map.json`.
- `go/plugins/gsd/README.md` documents actions for `new_project`, `explore_codebase`, `roadmap_analyze`, `begin_phase`, `complete_phase`, and autonomous run state.
- Slash command rendering/bridging is in `go/internal/commands/slash_commands.go`; graph highlighted `renderGSDPluginOutput`.

## Live Agent/Team Mapping Note

A focused mapper team was attempted (`stack-integrations`, `architecture-structure`, `qa-concerns`), but all subagents failed immediately with provider empty-stream errors. This map therefore relies on live shell/file/LSP/knowledge-graph exploration in the main session.
