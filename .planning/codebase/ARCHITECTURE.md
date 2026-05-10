# Codebase Architecture

Live refreshed: 2026-05-09T17:06Z  
Workspace: `/Users/dev/autobytaste/taste-code`

## Architectural Shape

TasteCode is a Go-centered agent runtime with several frontends and integration surfaces sharing the same core conversation/runtime/tool/provider contracts.

```text
/Users/dev/autobytaste/taste-code/go/cmd/tastecode/main.go
  ├─ CLI command parser (`go/internal/cli`)
  ├─ slash commands (`go/internal/commands`)
  ├─ Bubble Tea TUI (`go/internal/tui`)
  ├─ local Web UI/API (`go/internal/webui`) ──> Flutter client
  ├─ project gateway (`go/internal/gateway`)
  └─ prompt/repl/web setup
        │
        v
go/internal/runtime.ConversationRuntime
  ├─ provider clients/routing (`go/internal/api`, `runtime/modelrouting`)
  ├─ sessions/context/todos (`go/internal/session`, `prompt`, `compact`)
  ├─ built-in tools (`go/internal/tools`, `runtime/tool_executor.go`)
  ├─ plugin tools (`go/internal/plugin`, `go/plugins/*`)
  ├─ MCP (`go/internal/mcp`)
  ├─ knowledge graph (`go/internal/knowledgegraph`, `runtime/knowledge_graph_tools.go`)
  ├─ tasks/teams/workers/autonomous automation (`go/internal/runtime/*agent*`, `*team*`, `automation*`)
  └─ policy/telemetry/tracing/remote/gateway integrations
```

## Main Runtime Flow

1. `go/cmd/tastecode/main.go::main` parses args and dispatches actions such as gateway, monitor, doctor, skills, auth, ACPX, chat, session/config/init, REPL/web, slash commands, and prompt mode.
2. `runReplFrontend` is the large composition root for interactive runtime setup. It wires config, providers, sessions, permissions, plugins, MCP, tools, prompt context, and UI/web callbacks.
3. `go/internal/api` resolves provider settings, base URLs, API keys/OAuth tokens, model details, SSE/wire formats, and mock/provider test boundaries.
4. `go/internal/runtime/conversation.go::ConversationRuntime.RunTurn` appends user input, builds tool definitions/system prompt, streams provider events, executes tools, emits callbacks, handles retries/compaction/tool-pair validity, and mutates session state.
5. `go/internal/runtime/tool_executor.go::toolExecutor.Execute` dispatches built-ins, plugin tools, MCP tools, browser/macOS/video/voice/GSD helpers, knowledge graph operations, tasks/teams/cron/workers, model routing diagnostics, and remote triggers.
6. Frontends render the same runtime events: Bubble Tea TUI, local Web UI/API, project gateway, and Flutter client models.

## Graph-Ranked Hubs

Fresh knowledge graph hub evidence:

- Package `runtime` — highest hub, total degree 799.
- Package `api` — total degree 717.
- `go/cmd/tastecode/main.go::runReplFrontend` — total degree 710; large composition/root orchestration risk.
- Package `tui` — total degree 539.
- Packages `commands`, `mcp`, `main`, `webui`, `cli`, `session`, `tools`, `knowledgegraph`, `types`, `gateway`, and `config` are high-coupling integration points.
- `go/internal/commands/slash_commands.go::renderGSDPluginOutput` and `renderVideoPluginOutput` are plugin rendering hubs.
- `go/internal/tui/bubble_repl.go::bubbleREPLModel.Update` is a central TUI update loop.

## Provider And Model Routing Architecture

- Provider families are represented in config/API/routing code and docs: Anthropic, OpenAI/OpenAI-compatible, Codex/ChatGPT OAuth Responses-style backend, xAI, DashScope, and local OpenAI-compatible endpoints.
- Route selection has model registry diagnostics via runtime tools such as model registry status and route preview.
- OAuth/token paths include Codex auth files (`CODEX_HOME/auth.json`, `~/.codex/auth.json`, `~/.config/codex/auth.json`) and environment tokens such as `OPENAI_AUTH_TOKEN`.

## Tool, Plugin, And Workflow Architecture

- Tool execution is centralized; permission/sandbox checks are part of runtime/tool boundaries rather than scattered in frontends.
- Bundled plugin manifests under `go/plugins/*/plugin.json` expose tools to the runtime with JSON schemas and workspace permissions.
- GSD is both a plugin and a live workflow trigger: first-pass codebase mapping is deterministic in `go/plugins/gsd/tools/gsd.py`, while `go/cmd/tastecode/main.go::buildGSDCodebaseMapLivePrompt` instructs the assistant to perform live exploration after `/gsd explore`.
- Superpower/video/voice plugins follow the same manifest/tool-driver pattern.

## Web, Flutter, And Mobile Boundary

- Web API routes live in `go/internal/webui/server.go`; Flutter uses the local API base from `TASTECODE_API_BASE`.
- Pairing/mobile/public URL docs reference `TASTECODE_PUBLIC_BASE_URL`, `TASTECODE_CLOUDFLARE_URL`, and `TASTECODE_REQUIRE_PAIRING_AUTH` for remote/mobile access.
- Flutter model tests are concentrated in `clients/flutter/tastecode_ui/test/*` and are the contract safety net for API JSON shape changes.

## Gateway Architecture

- `go/internal/gateway` exposes a project-oriented API and runtime bridge. README examples use `/api/gateway/projects/...`, `/api/gateway/sessions/...`, and bearer auth with `TASTECODE_GATEWAY_TOKEN`.
- Gateway has independent tests for auth, audit, projects, repository, runtime, sandbox, superpower, tools, SQLite, and workers, which indicates it is a significant integration boundary rather than a thin proxy.

## Local State Architecture

- Runtime state is local-first under `.tastecode/`: settings, graph DB, sessions, diagnostics, automation, agents, todos, browser profiles.
- Planning state is under `.planning/`: roadmap, codebase map, video/voice/improvement plans.
- Knowledge graph storage uses SQLite via `modernc.org/sqlite`; graph APIs are exposed as assistant tools and tested in `go/internal/runtime/knowledge_graph_tools_test.go`.

## Architectural Risks

- `go/cmd/tastecode/main.go` is very large (graph reports 6,391 lines) and contains many responsibilities.
- `go/internal/webui/server.go` is also very large (graph reports 5,991 lines) and combines routing, handlers, and embedded frontend behavior.
- Generated/local files in `.tastecode`, `go/.tastecode`, `.dart_tool`, and build outputs can pollute scans if not excluded.
