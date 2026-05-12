# Codebase Architecture

Live refreshed: 2026-05-12T00:00Z  
Workspace: `/Users/dev/autobytaste/taste-code`

## Architectural Shape

TasteCode is a Go-centered agent runtime with several frontends and integration surfaces sharing the same core conversation/runtime/tool/provider contracts.

```text
/Users/dev/autobytaste/taste-code/go/cmd/tastecode/main.go
  ├─ CLI command parser (`go/internal/cli`)
  ├─ slash commands (`go/internal/commands`)
  ├─ Bubble Tea TUI (`go/internal/tui`)
  ├─ local Web UI/API (`go/internal/webui`) ──> Flutter client
  ├─ runtime auth + remote access (`go/internal/gateway`, Tailscale, pairing)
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

- Web API routes live in `go/internal/webui/server.go`; Flutter uses the local API base from `TASTECODE_API_BASE` and attaches either a pairing token or a signed-in runtime auth token for protected remote/public requests.
- Runtime transport is HTTP + SSE + WebSocket. Chat turns stream typed events over `/api/turn`; terminals use `/api/terminals/{id}/ws`; tool calls and results are normalized into Flutter `RuntimeTool`/conversation elements before rendering.
- Pairing/mobile/public URL docs reference `TASTECODE_PUBLIC_BASE_URL`, `TASTECODE_CLOUDFLARE_URL`, and `TASTECODE_REQUIRE_PAIRING_AUTH` for remote/mobile access. Tailscale routes now sit beside Cloudflare/public URL routes as a first-class remote runtime access path.
- Flutter is organized as a part-library rooted at `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`; large surface areas are split into focused parts under `src/app`, `src/components`, and `src/data` while sharing private constants/helpers through the root library.
- The right sidebar is a typed Flutter boundary over runtime/plugin metadata. Generic panel orchestration and mode selection remain in `components/review_panel.dart`, while plugin-specific dashboard rendering is isolated in `components/plugin_sidebar_panel.dart` with `PluginSidebarHeader`, `PluginWorkflowPanel`, compact primary actions, and collapsible `Inputs`/`Status`/`Advanced` sections. Plugin action execution still flows through the existing `PluginRightSidebarTabItem`/`PluginRightSidebarActionItem` metadata and prompt generation rather than introducing a new plugin API.
- Chat-history sidebar state is local-first and merges active local chats with saved project history in `runtime_models.dart`; active/running local chats are treated as authoritative over matching persisted fork snapshots to avoid duplicate rows while a turn is still streaming.
- Flutter model and widget tests are concentrated in `clients/flutter/tastecode_ui/test/*` and are the contract safety net for API JSON shape and UI boundary changes. Recent client architecture includes runtime auth DTOs, gateway status DTOs, Tailscale metadata, terminal-style tool result presentation with ANSI-aware spans, chat-history merge behavior, and plugin right-sidebar dashboard structure.

## Runtime Auth, Remote Access, And Gateway Architecture

- `go/internal/gateway` is now both a project-oriented API boundary and the persistence/auth domain for runtime users, external identities, paired devices, runtime auth sessions, projects, workers, Superpower state, and audit events.
- `gateway.AuthService` owns owner bootstrap, short-lived pairing sessions, paired-device credentials, external identity upsert, `tcsess_` runtime session creation/validation, and logout/revocation. Providers include `tailscale`, `google`, `apple`, `github`, `pairing`, and `dev`; implemented runtime UI flows currently expose Tailscale and development login endpoints.
- `go/internal/webui/server.go` mounts auth and remote routes before the ordinary runtime routes: `/api/auth/providers`, `/api/auth/me`, `/api/auth/logout`, `/api/auth/tailscale/login`, `/api/auth/dev/login`, `/api/gateway/status`, `/api/gateway/projects/...`, and `/api/tailscale/...` status/device/user/key/policy/settings routes.
- Protected API access accepts either the legacy mobile pairing bearer token or a validated runtime auth session token; pairing, health, gateway status, and auth endpoints remain open enough to bootstrap login/pairing.
- Gateway storage has a SQLite implementation with schema-managed tables for owners/devices/projects/workers/sessions/audit/Superpower state plus `runtime_users`, `runtime_identities`, and `runtime_auth_sessions`.
- Gateway has independent tests for auth, audit, projects, repository, runtime, sandbox, superpower, tools, SQLite, server auth, and workers, which indicates it is a significant integration boundary rather than a thin proxy.

## Local State Architecture

- Runtime state is local-first under `.tastecode/`: settings, graph DB, sessions, diagnostics, automation, agents, todos, browser profiles, gateway SQLite data, pairing/runtime auth sessions, and remote-access metadata.
- Planning state is under `.planning/`: roadmap, codebase map, video/voice/improvement plans.
- Knowledge graph storage uses SQLite via `modernc.org/sqlite`; graph APIs are exposed as assistant tools and tested in `go/internal/runtime/knowledge_graph_tools_test.go`.

## Architectural Risks

- `go/cmd/tastecode/main.go` is very large (graph reports 6,391 lines) and contains many responsibilities.
- `go/internal/webui/server.go` is also very large and combines routing, handlers, auth/pairing, Tailscale/public access, terminal, provider, and embedded frontend behavior.
- Generated/local files in `.tastecode`, `go/.tastecode`, `.dart_tool`, and build outputs can pollute scans if not excluded.
