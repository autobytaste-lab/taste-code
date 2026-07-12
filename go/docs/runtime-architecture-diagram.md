# TasteCode Go Runtime Architecture Diagram

Last updated: 2026-07-12

This diagram shows the runtime process boundaries and the main data paths used
by the TasteCode Go runtime. For the full package narrative, see
[`architecture.md`](architecture.md) and [`runtime-package.md`](runtime-package.md).

## TasteCode System Map

This top-level view shows how the TasteCode clients, local Go runtime, model
providers, tool surfaces, and local stores fit together. The same Go runtime
backs the terminal REPL, one-shot CLI prompts, Flutter desktop, and Flutter iOS
clients.

```mermaid
flowchart TB
    subgraph Clients["Client surfaces"]
        Terminal["Terminal REPL
cmd/tastecode"]
        Prompt["One-shot CLI prompt
scripts and automation"]
        Desktop["Flutter macOS UI
chat, review, terminal, projects"]
        Mobile["Flutter iOS UI
pairing, push, mobile chat"]
        RemoteJobs["Remote triggers
cron, agents, teams"]
    end

    subgraph RuntimeBoundary["Local TasteCode Go runtime"]
        Web["tastecode web
HTTP, NDJSON, SSE, WebSocket"]
        TUI["TUI adapter
streamed terminal rendering"]
        Runtime["ConversationRuntime
turn orchestration"]
        Routing["internal/modelrouting
per-chat and fallback policy"]
        Executor["ToolExecutor
permissions, hooks, sandbox"]
        Sessions["Session manager
chat-scoped transcripts"]
    end

    subgraph Intelligence["Model providers"]
        ProviderAPI["internal/api
request conversion + stream parsing"]
        Anthropic["Anthropic"]
        OpenAI["OpenAI-compatible
OpenAI, xAI, DashScope, local"]
    end

    subgraph Capabilities["Capability surfaces"]
        Builtins["Built-in tools
files, shell, search, web, LSP"]
        MCP["MCP clients
stdio, HTTP/SSE, WebSocket"]
        Plugins["Bundled plugins and skills
AutoByTaste, GSD, voice, video, office, CAD
local bin tools + MCP servers"]
        Agents["Workers, teams, automation
parallel agent lanes
monitor events + work ledger"]
        Gateway["Gateway and pairing
project APIs, auth, tailnet"]
    end

    subgraph LocalState["Local state"]
        Workspace["Workspace files
git repo, docs, source"]
        Tastecode[".tastecode/
sessions, settings, diagnostics, graph"]
        Home["~/.tastecode/
provider auth, teams, workers"]
    end

    Terminal --> TUI
    Prompt --> Runtime
    Desktop --> Web
    Mobile --> Web
    RemoteJobs --> Web

    Web --> Runtime
    TUI --> Runtime
    Runtime --> Routing
    Runtime --> ProviderAPI
    ProviderAPI --> Anthropic
    ProviderAPI --> OpenAI

    Runtime --> Executor
    Executor --> Builtins
    Executor --> MCP
    Executor --> Plugins
    Executor --> Agents
    Web --> Gateway

    Runtime --> Sessions
    Sessions --> Tastecode
    Runtime --> Workspace
    Builtins --> Workspace
    Gateway --> Home
    Agents --> Home
    Executor --> Tastecode
```

## Component Diagram

```mermaid
flowchart TB
    subgraph Clients["User and client surfaces"]
        Terminal["Terminal user"]
        Flutter["Flutter macOS / iOS clients"]
        Prompt["One-shot prompt / scripts"]
        Remote["Remote triggers / cron jobs"]
        ACPX["ACPX bridge"]
    end

    subgraph Entrypoint["Process entry and adapters"]
        Main["cmd/tastecode"]
        CLI["internal/cli\nargument parsing"]
        Commands["internal/commands\nslash commands"]
        TUI["internal/tui\nBubbleTea REPL"]
        WebUI["internal/webui\nHTTP + SSE + WebSocket API"]
        RemotePkg["internal/remote\nremote session context"]
        ACPXPkg["internal/acpx\nACP passthrough"]
    end

    subgraph Core["Conversation application"]
        Runtime["internal/runtime\nTurnRunner + ConversationRuntime"]
        Ports["internal/runtime/ports\nprovider + tool contracts"]
        TeamMonitor["internal/teammonitor\nevents + replay broker"]
        Session["internal/session\nmessages + JSONL persistence"]
        Types["internal/types\nmessages, events, usage"]
        Config["internal/config\nsettings cascade"]
        PromptCtx["internal/prompt\nworkspace prompt context"]
    end

    subgraph TurnControl["Turn control inside runtime"]
        Registry["Tool registry\nbuilt-ins + runtime + plugin + MCP tools"]
        Executor["ToolExecutor\npermission, hooks, dispatch"]
        Perms["Permissions\nreadOnly / workspaceWrite / dangerFullAccess"]
        Sandbox["Sandbox status\ncommand isolation"]
        Compact["Compaction\nthreshold + relevance + recovery"]
        Routing["internal/modelrouting\nprovider/model choice"]
    end

    subgraph Providers["External model providers"]
        API["internal/api\nprovider abstraction + SSE parser"]
        Anthropic["Anthropic"]
        OpenAICompat["OpenAI-compatible\nOpenAI, xAI, DashScope, local"]
        OAuth["internal/oauth\nsaved provider auth"]
    end

    subgraph Capabilities["Runtime capability providers"]
        Tools["internal/tools\nfiles, shell, web, LSP adapters"]
        LSP["internal/lsp\nlanguage servers"]
        MCP["internal/mcp\nstdio, HTTP/SSE, WebSocket MCP"]
        Plugin["internal/plugin + plugins/*\nmanifest tools, bin shims, MCP servers, skills"]
        KG["internal/knowledgegraph\nworkspace code index"]
        Agents["agents / workers / teams\nautonomous lanes"]
        RegistryState["internal/registry\nteam, task, cron state"]
        Git["internal/git\nbranch and workspace state"]
        Gateway["internal/gateway + tailnet\npairing, auth, remote access"]
        Telemetry["internal/telemetry\nevent contracts + sinks"]
        ToolErrors["internal/diagnostics/toolerrors\nevents + grouped reports"]
    end

    subgraph Stores["Durable local state"]
        TastecodeDir[".tastecode/\nsessions, settings, diagnostics"]
        HomeTastecode["~/.tastecode/\nagents, teams, auth, doctor"]
        GraphStore[".tastecode/graph\nSQLite + exports"]
        RuntimeStore["internal/runtimestore\nSQLite + Badger runtime state"]
    end

    Terminal --> Main
    Prompt --> Main
    ACPX --> Main
    Flutter --> WebUI
    Remote --> RemotePkg

    Main --> CLI
    Main --> Commands
    Main --> TUI
    Main --> WebUI
    Main --> ACPXPkg
    Main --> Config
    Main --> Runtime

    TUI --> Runtime
    WebUI --> Runtime
    Commands --> Runtime
    RemotePkg --> Runtime
    ACPXPkg --> Runtime

    Runtime --> Session
    Runtime --> Types
    Runtime --> Config
    Runtime --> PromptCtx
    Runtime --> Ports
    Runtime --> TeamMonitor
    Runtime --> Registry
    Runtime --> Executor
    Runtime --> Compact
    Runtime --> Routing

    Executor --> Perms
    Executor --> Sandbox
    Executor --> Tools
    Executor --> MCP
    Executor --> Plugin
    Executor --> KG
    Executor --> Agents
    Executor --> Git
    Executor --> Telemetry
    Executor --> ToolErrors
    API -. implements provider port .-> Ports
    Executor -. implements tool port .-> Ports

    Tools --> LSP
    Agents --> RegistryState
    WebUI --> Gateway
    WebUI --> RuntimeStore
    Gateway --> HomeTastecode

    API --> Anthropic
    API --> OpenAICompat
    API --> OAuth

    Session --> TastecodeDir
    Config --> TastecodeDir
    Telemetry --> TastecodeDir
    RuntimeStore --> TastecodeDir
    ToolErrors --> HomeTastecode
    RegistryState --> HomeTastecode
    Agents --> HomeTastecode
    KG --> GraphStore
```

## Runtime Turn Flow

```mermaid
sequenceDiagram
    autonumber
    participant Client as TUI / WebUI / Prompt
    participant RT as ConversationRuntime
    participant S as session.Session
    participant C as prompt/config context
    participant API as Provider port (api.Client adapter)
    participant Exec as ToolExecutor
    participant Cap as Tool capability
    participant Store as local stores

    Client->>RT: RunTurn(ctx, user input)
    RT->>S: append user message
    RT->>C: build system + workspace context
    RT->>RT: estimate tokens and compact if needed
    RT->>API: stream provider request with tool definitions
    API-->>RT: text_delta / tool_use / usage events
    RT-->>Client: stream text, tool status, usage

    alt assistant requests tools
        RT->>Exec: execute tool_use
        Exec->>Exec: permission check, hooks, sandbox policy
        Exec->>Cap: dispatch built-in, MCP, plugin, agent, or runtime tool
        Cap-->>Exec: tool output or normalized error
        Exec-->>RT: tool result payload
        RT->>S: append assistant/tool messages
        RT->>Store: autosave session and diagnostics
        RT->>API: continue provider request with tool results
    else final assistant response
        RT->>S: append assistant message
        RT->>Store: autosave session, usage, telemetry
        RT-->>Client: TurnSummary
    end
```

## Trust and Persistence Boundaries

```mermaid
flowchart LR
    subgraph PublicOrRemote["Remote or public network edge"]
        Mobile["Flutter mobile"]
        Cloudflare["Cloudflare Tunnel"]
        Tailnet["Tailscale tailnet"]
    end

    subgraph RuntimeAPI["Runtime API boundary"]
        Pairing["pairing endpoints"]
        Auth["gateway.AuthService\npairing token or runtime auth token"]
        WebRoutes["protected /api routes"]
    end

    subgraph LocalRuntime["Local Go runtime"]
        Runtime["ConversationRuntime"]
        Executor["ToolExecutor"]
        Policy["permissions + sandbox"]
    end

    subgraph LocalState["Local state"]
        Sessions[".tastecode/sessions"]
        GatewayDB["gateway/auth SQLite"]
        Diagnostics["doctor + telemetry artifacts"]
    end

    Mobile --> Cloudflare
    Mobile --> Tailnet
    Cloudflare --> Pairing
    Tailnet --> Pairing
    Pairing --> Auth
    Auth --> WebRoutes
    WebRoutes --> Runtime
    Runtime --> Executor
    Executor --> Policy
    Runtime --> Sessions
    Auth --> GatewayDB
    Executor --> Diagnostics
```

## Chat Conversation Flow

The Flutter chat UI and the Go runtime API keep chat presentation, streaming,
and persistence separate. The Flutter client owns local UI state for active
conversations, optimistic messages, queued prompts, reconnection, and rendering.
The Go runtime owns chat-scoped sessions, provider/model routing, tool execution,
permissions, telemetry, and durable transcript persistence.

```mermaid
flowchart TB
    subgraph Flutter["Flutter TasteCode UI"]
        Composer["Composer\ntext + attachments + skills"]
        ChatState["ChatConversation state\nmessages, busy flag, queue, active assistant"]
        TurnStream["Turn stream client\nstreamTurn / stopTurn\nresume after seq"]
        Renderer["Conversation renderer\nmarkdown, Mermaid, tool rows, review panel"]
        Store["ConversationStore\nsummary + hydrated detail cache"]
    end

    subgraph RuntimeAPI["Go WebUI runtime API"]
        TurnEndpoint["POST /api/turn\nNDJSON stream"]
        StopEndpoint["POST /api/turn/stop"]
        HistoryEndpoint["/api/chat-history\nlist, hydrate, delete"]
        StreamHub["chat turn hub\nstart, replay, heartbeat, done/error"]
    end

    subgraph ChatRuntime["Chat-scoped Go runtime"]
        Manager["webChatManager\nchatID + workspaceRoot"]
        ChatRT["webChatRuntime\nsession, runtime, API client, model route"]
        Commands["Slash command handler"]
        Runtime["ConversationRuntime\nturn orchestration"]
        Provider["Provider API stream\ntext/tool/usage events"]
        Tools["ToolExecutor\npermissions + sandbox + tools/MCP/plugins"]
    end

    subgraph DurableState["Durable local state"]
        Sessions["Session repository\nJSONL / SQLite / configured backend"]
        Todos["Chat todo store"]
        Telemetry["Runtime telemetry\nlogs + diagnostics"]
    end

    Composer --> ChatState
    ChatState --> TurnStream
    TurnStream -- "input, chatId, workspaceRoot, modelRoute" --> TurnEndpoint
    TurnStream -- "cancel active turn" --> StopEndpoint
    Store -- "load summaries/details" --> HistoryEndpoint

    TurnEndpoint --> StreamHub
    StreamHub --> Manager
    Manager --> ChatRT
    ChatRT -- "slash input" --> Commands
    ChatRT -- "assistant turn" --> Runtime
    Runtime --> Provider
    Provider -- "tool_use" --> Runtime
    Runtime --> Tools
    Tools -- "tool_result" --> Runtime
    Runtime -- "BubbleREPL stream events" --> StreamHub
    StreamHub -- "seq events: start, text, tool, usage, heartbeat, done/error" --> TurnStream

    TurnStream -- "apply events" --> ChatState
    ChatState --> Renderer
    ChatState -- "summaries/details" --> Store

    ChatRT --> Sessions
    Runtime --> Sessions
    Runtime --> Todos
    Runtime --> Telemetry
```

## Chat Turn Sequence

```mermaid
sequenceDiagram
    autonumber
    participant User
    participant UI as Flutter TasteCode UI
    participant API as /api/turn NDJSON
    participant Hub as chat turn hub
    participant Mgr as webChatManager
    participant RT as ConversationRuntime
    participant LLM as Provider API
    participant Exec as ToolExecutor
    participant Store as Session store

    User->>UI: Send prompt or attachments
    UI->>UI: Add optimistic user + empty assistant messages
    UI->>API: POST input, chatId, workspaceRoot, modelRoute
    API->>Hub: Create or resume stream with sequence numbers
    Hub-->>UI: start / heartbeat events
    Hub->>Mgr: Submit chat turn
    Mgr->>Mgr: Resolve workspace and chat-scoped runtime

    alt Slash command
        Mgr->>Mgr: handleReplSlashCommand
        Mgr-->>Hub: command output + context events
    else Assistant turn
        Mgr->>RT: Run assistant turn
        RT->>Store: append user message
        RT->>LLM: stream request with model route + tool specs
        LLM-->>RT: text deltas, tool_use, usage
        RT-->>Hub: text / usage / tool status events
        alt Tool requested
            RT->>Exec: execute tool_use
            Exec->>Exec: permissions, hooks, sandbox policy
            Exec-->>RT: tool result or normalized error
            RT->>Store: append assistant/tool messages
            RT->>LLM: continue with tool result
        end
        RT->>Store: append final assistant message + usage
    end

    Hub-->>UI: sequenced text/tool/review/artifact events
    UI->>UI: Coalesce text, render markdown/Mermaid/tools
    Hub-->>UI: done or error with TurnSummary
    UI->>UI: mark turn done, refresh todos, run queued prompt if present

    opt Network interruption before terminal event
        UI->>API: Reconnect with resume=true and afterSeq
        API->>Hub: Replay unseen events or attach live
        Hub-->>UI: remaining events
    end

    opt User stops turn
        User->>UI: Stop
        UI->>API: POST /api/turn/stop chatId, workspaceRoot
        API->>Mgr: cancel active chat turn
        UI->>UI: cancel subscription and mark assistant stopped
    end
```

## Reading Notes

- `cmd/tastecode` wires the process together; it should stay thin and delegate
  turn behavior to `internal/runtime`.
- `internal/runtime` is the turn application layer and compatibility facade.
  Provider/tool contracts live in `internal/runtime/ports`, and independent
  transport-neutral state such as team monitoring lives in domain packages.
- Runtime state, tool-error artifacts, and telemetry sinks live in
  `internal/runtimestore`, `internal/diagnostics/toolerrors`, and
  `internal/telemetry` rather than the turn application package.
- `internal/webui` is an adapter over the same runtime used by the TUI. Flutter
  clients do not embed a separate conversation engine.
- Tool execution is intentionally split from provider tool definitions. The
  model sees filtered tool specs; execution still flows through permissions,
  hooks, sandbox policy, diagnostics, and focused capability packages.
- Pairing/runtime auth and gateway state are outside chat transcripts. Session
  JSONL stores conversation history, while gateway/auth, agent/team, graph, and
  diagnostics data use their own local stores.

## Bundled Plugin Runtime Packaging Flow

```mermaid
flowchart LR
    Manifest["go/plugins/*/plugin.json"] --> ToolCmd["local tools[].command
./bin/*-tool"]
    Manifest --> MCPServer["mcpServers[name]
stdio ./bin/*-mcp"]
    Assets["assets/
skills, workflows, references"] --> ToolCmd
    Assets --> MCPServer
    ToolCmd --> Executor["PluginTool executor
JSON stdin, plugin env, permission gate"]
    MCPServer --> Manager["MCP manager
content-length stdio framing"]
    Manager --> Smoke["manifest smoke tests
status/list/search/load/run"]
    Executor --> ModelTools["model-facing plugin tool"]
    Manager --> MCPTools["model-facing MCP tools"]
```

GSD and Voice now follow this packaging path with local `./bin/*-tool` commands plus plugin-declared stdio MCP servers. AutoByTaste's local tool is also a `./bin/AutoByTaste-tool` binary and includes the Plugin MCP Builder flow for generating provider-wrapper plugin bundles. Office Skills declares content-length stdio framing for its MCP server and reports server/command metadata from status.

## Team Orchestration Monitor Flow

```mermaid
sequenceDiagram
    autonumber
    participant Orch as team orchestrator
    participant Reg as TeamRegistry
    participant Ledger as work ledger
    participant Pub as TeamMonitorPublisher
    participant UI as CLI / Flutter monitor

    Orch->>Reg: update orchestration status
    alt unrecovered failed lanes
        Orch->>Reg: mark skipped + warnings
        Orch->>Ledger: team.orchestration.skipped
        Orch->>Pub: TeamSummaryUpdated
    else terminal failure
        Orch->>Reg: mark failed + error
        Orch->>Ledger: team.orchestration.failed
        Orch->>Pub: TeamSummaryUpdated
        Orch->>Pub: TeamFailed
    end
    Pub-->>UI: live team status refresh
```

This keeps durable team state, diagnostics, and live monitors synchronized when waiting, recovery, merge, or report-writing phases fail.
