# Codebase Architecture

Live refreshed: 2026-05-05T14:28Z
Workspace: `/Users/dev/autobytaste/taste-code`
Graph: refreshed 2026-05-05T14:11:39Z, 409 indexed Go/Python/JavaScript files, 8,565 nodes, 53,518 edges.


## Architectural Shape

TasteCode is layered around process entry/UX surfaces, a shared conversation runtime, model provider clients, durable session/config state, and capability providers. Frontends (TUI, Web UI/API, Flutter client, one-shot CLI) feed the same runtime contract rather than owning separate agent engines.

```text
cmd/tastecode ──> internal/cli + internal/commands
      │
      ├── TUI: internal/tui
      ├── Web/API: internal/webui <── Flutter client
      └── Prompt/REPL setup
             │
             v
internal/runtime.ConversationRuntime
      │
      ├── internal/api provider clients
      ├── internal/session persistence
      ├── internal/tools local tools
      ├── internal/mcp external MCP tools
      ├── internal/plugin + go/plugins bundled tools
      ├── internal/lsp language intelligence
      ├── internal/knowledgegraph graph tools
      └── registry/remote/telemetry/policy/modelrouting
```

## Main Runtime Flow

1. `go/cmd/tastecode/main.go::main` parses commands and dispatches to modes such as `runRepl`, `runWeb`, and `runPrompt`.
2. Setup loads `.tastecode/settings.json`, provider settings, permissions, MCP servers, plugins, LSP servers, session state, telemetry, and prompt context.
3. `go/internal/api/client.go` constructs the provider client and normalizes provider/base URL/auth settings.
4. `go/internal/runtime/conversation.go::New` constructs `ConversationRuntime`; `RunTurn` is the central turn loop.
5. `RunTurn` appends user messages, builds enriched prompts/tool definitions, streams model events, collects tool calls, executes tool uses locally or externally, emits stream callbacks, tracks usage, retries empty streams, and handles pre/post compaction.
6. Tool execution dispatches through runtime registry/executor to `internal/tools`, MCP, plugins, LSP, knowledge graph, browser/macOS/video helpers, task/team/agent/automation workers, or file/shell operations.
7. Sessions and UI layers persist and render messages, streaming events, tool blocks, statuses, todos, diffs, terminal events, and chat history.

## Graph-Ranked Hubs

Knowledge graph architecture highlights these high-degree nodes:

- Package `runtime` — highest-degree integration point.
- Package `api` — provider boundary.
- `go/cmd/tastecode/main.go::runReplFrontend` — large frontend setup/orchestration hub.
- Packages `tools`, `mcp`, `tui`, `commands`, `cli`, `session`, `knowledgegraph`, `config`, `types`.
- `go/internal/commands/slash_commands.go::renderGSDPluginOutput` and `renderVideoPluginOutput` — plugin output rendering hubs.
- `go/internal/tui/bubble_repl.go::bubbleREPLModel.Update` — key TUI event/update hub.

## Provider Routing And Auth

- `go/internal/api/provider_routing.go` maps model aliases/prefixes to Anthropic, OpenAI-compatible, xAI, DashScope/Qwen/Kimi, and Codex-style backends.
- `go/internal/api/openai_compat.go` and `anthropic.go` handle wire formats and SSE parsing.
- `go/internal/api/codex_oauth.go` and `oauth_bearer.go` support OAuth/bearer flows.
- `go/internal/runtime/modelrouting/` adds agent-lane routing and route preview/health tooling above provider clients.

## Web UI / Flutter Architecture

- `go/internal/webui/server.go::Serve` exposes the local HTTP runtime bridge used by browser and Flutter clients.
- The current dirty branch adds/extends APIs for settings, todos, plugins, terminals, files, diffs, sessions, chat turns, runtime metadata, and local app state.
- `clients/flutter/tastecode_ui` is intentionally thin: it models API JSON and renders UI; it does not embed a conversation runtime.

## GSD Architecture

- `/gsd map` is backed by `go/plugins/gsd/tools/gsd.py` and writes `.planning/codebase/*.md` plus `.tastecode/gsd/codebase-map.json`.
- GSD assets under `go/plugins/gsd/assets` define commands, workflows, agents, and references. The slash-command bridge is in `go/internal/commands/slash_commands.go`.
- This live map refreshed the graph, inspected real manifests/entrypoints/config/tests, and launched focused mapper lanes. The team lanes were started as `team_69f9fab8_1`; map updates here do not depend on their completion.

## Boundary Risks

- `go/cmd/tastecode/main.go`, `go/internal/runtime/conversation.go`, `go/internal/webui/server.go`, and `clients/flutter/tastecode_ui/lib/main.dart` are large integration files; changes here can cross many boundaries.
- Provider/API behavior depends on external services; prefer mock-service/unit tests for deterministic verification.
- The Go implementation is active while Rust CI/release still exists, so parity and source-of-truth expectations can diverge.
