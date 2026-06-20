# Codebase Architecture

Live refreshed: 2026-05-18T16:05Z  
Workspace: `/Users/dev/autobytaste/taste-code`

## Architectural Shape

TasteCode is a Go-centered agent runtime with multiple frontends and integration surfaces sharing core conversation, provider, session, tool, plugin, and gateway contracts.

```text
go/cmd/tastecode/main.go
  └─ go/internal/tastecodeapp.Main(os.Args)
       ├─ CLI/app command dispatch (`go/internal/cli`, `tastecodeapp/*`)
       ├─ interactive REPL + Bubble Tea TUI (`go/internal/tui`)
       ├─ local Web UI/API (`go/internal/webui`) ──> Flutter macOS/iOS clients
       ├─ GSD/live workflow prompts (`go/internal/tastecodeapp/gsd_live.go`, plugins)
       ├─ project/runtime gateway (`go/internal/gateway`)
       ├─ tailnet/public/pairing runtime access (`go/internal/tailnet`, `webui`)
       └─ provider/session/config/bootstrap wiring
             │
             v
go/internal/runtime.ConversationRuntime
  ├─ provider clients/routing (`go/internal/api`, `runtime/modelrouting`)
  ├─ session/context/todos (`go/internal/session`, `prompt`, `compact`)
  ├─ built-in tools (`go/internal/tools`, `runtime/tool_executor.go`)
  ├─ plugin tools (`go/internal/plugin`, `go/plugins/*`)
  ├─ MCP and MCP provider marketplace (`go/internal/mcp`, `mcpprovider`, `pluginmcp`)
  ├─ knowledge graph (`go/internal/knowledgegraph`, `runtime/knowledge_graph_tools.go`)
  ├─ tasks/teams/workers/autonomous automation (`runtime/*agent*`, `*team*`, `automation*`)
  └─ policy/telemetry/tracing/remote/gateway integrations
```

## Main Runtime Flow

1. `go/cmd/tastecode/main.go::main` is intentionally tiny and delegates all app behavior to `go/internal/tastecodeapp.Main`.
2. `go/internal/tastecodeapp` is the composition layer for CLI command dispatch, REPL/web startup, prompt mode, doctor, ACPX, slash/live workflows, and plugin/runtime setup.
3. `go/internal/api` resolves provider settings, model routing, base URLs, API keys/OAuth tokens, SSE/request formats, and mock/provider test boundaries.
4. `go/internal/runtime.ConversationRuntime` builds prompts/tool definitions, streams provider events, executes tools, mutates session state, handles compaction/retries/tool-call validity, and emits frontend callbacks.
5. `go/internal/runtime/tool_executor.go` centralizes tool dispatch to shell/file/search/web/LSP/MCP/plugins/GSD/video/voice/browser/macOS/knowledge-graph/tasks/teams/workers/cron/model-route/remote helpers.
6. Frontends render the same runtime concepts: Bubble Tea TUI, local Web API, project gateway, and Flutter clients.

## Graph-Ranked Hubs After Refresh

Fresh knowledge graph hub evidence (`built_at=2026-05-18T15:59:14Z`):

- Package `runtime` — highest hub, total degree 1,350.
- Package `webui` — total degree 806.
- Package `api` — total degree 556.
- Package `tastecodeapp` — total degree 533.
- Package `tui` — total degree 513.
- Package `commands` — total degree 402.
- `go/internal/commands/slash_commands.go::renderGSDPluginOutput` — total degree 320; plugin rendering hub.
- Package `mcp` — total degree 316.
- Other high-degree packages include `config`, `cli`, `tools`, `session`, and `gateway`.

Graph caveat: graph communities also include `.tastecode` browser profiles and plugin-builder/service checkouts, so generated/local paths can distort hub results.

## Provider And Model Routing Architecture

- Provider families represented in config/API/routing/docs include Anthropic, OpenAI/OpenAI-compatible, Codex/ChatGPT OAuth style backends, xAI, DashScope, and local OpenAI-compatible endpoints.
- `runtime/modelrouting` plus runtime tools expose model registry status and route previews for agents/teams/workers.
- OAuth/token sources include Codex auth files (`CODEX_HOME/auth.json`, `~/.codex/auth.json`, `~/.config/codex/auth.json`) and environment tokens such as `OPENAI_AUTH_TOKEN`.

## Tool, Plugin, And Workflow Architecture

- Tool execution is centralized in runtime so permission, sandbox, diagnostics, result compaction, and session/tool-call pairing behavior stay consistent.
- Bundled plugin manifests under `go/plugins/*/plugin.json` expose tools with JSON schemas, permissions, and commands.
- GSD has two layers:
  - Deterministic Python scanning in `go/plugins/gsd/tools/gsd.py` (`scan_codebase`, `codebase_map_docs`, `explore_codebase_action`).
  - Live assistant mapping prompts in `go/internal/tastecodeapp/gsd_live.go` that require actual code exploration and evidence-backed `.planning/codebase` refreshes.
- AutoByTaste/video/voice/office/firecrawl/github/higgsfield/text-to-cad/espressif plugins follow the manifest + driver/assets pattern.

## Web, Flutter, And Mobile Boundary

- `go/internal/webui/server.go::Serve` starts the HTTP runtime API, optional public tunnel, optional tailnet listener, runtime SQLite store, and `NewHandler` route stack.
- `NewHandler` creates a default terminal, starts bundled services, and returns `withRuntimeAPICORS(server.withPairingAuth(server.routes()))`.
- Runtime transport includes HTTP, SSE-style turn streams, and WebSocket terminal sessions.
- Flutter desktop reads runtime API base via `TASTECODE_API_BASE`; iOS/mobile can use pairing/auth and public/tailnet runtime access paths.
- Flutter desktop is organized around `src/tastecode_ui.dart`, `src/app/taste_code_home*.dart`, typed `src/data/*` runtime models, and component-level right-sidebar/plugin/MCP/terminal/chat widgets.
- Flutter iOS has separate app/features/data trees and owns mobile pairing/chat/right-panel flows.

## Runtime Auth, Remote Access, And Gateway Architecture

- `go/internal/gateway` is the persistence/auth domain for runtime users, external identities, paired devices, auth sessions, projects, workers, AutoByTaste state, and audit events.
- Web UI exposes auth and remote routes for Tailscale/dev login, runtime auth session status/logout, pairing, gateway status/projects, and Tailscale admin/status paths.
- Protected runtime API access accepts legacy mobile pairing bearer tokens or validated runtime auth session tokens; bootstrap endpoints remain open enough for pairing/login.
- Storage uses SQLite (`modernc.org/sqlite`) and may use PostgreSQL (`pgx`) for gateway/storage surfaces depending on deployment/config.

## Local State Architecture

- `.tastecode/` stores settings, graph DB, sessions, diagnostics, automation, agents, todos, browser profiles, gateway/runtime SQLite data, pairing/runtime auth sessions, generated plugin-builder/service checkouts, and remote-access metadata.
- `.planning/` stores roadmap, codebase map, improvement/video/voice planning artifacts.
- Knowledge graph storage is SQLite-backed and exposed through assistant/runtime tools.

## Architectural Risks

- High-coupling hubs (`runtime`, `webui`, `tastecodeapp`, `api`, `tui`, `commands`, `mcp`, `gateway`) require focused tests and careful blast-radius analysis.
- `webui` combines routing, auth, pairing, Tailscale, terminal, providers, plugins/MCP, workforce, bundled services, and frontend API DTOs.
- Tool/plugin additions must preserve permission/sandbox/diagnostics/session semantics.
- Generated/local paths can pollute scans; future planning should filter them aggressively.
