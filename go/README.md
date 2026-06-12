# TasteCode Go Codebase Architecture

TasteCode is an AI-powered coding assistant implemented in Go. It supports an interactive TUI REPL, a runtime API for Flutter clients, one-shot prompts, session persistence, built-in tools, permission enforcement, MCP integration, plugin/skill loading, telemetry, and terminal UI rendering.

This document describes the Go codebase architecture, package responsibilities, component connectivity, and the main runtime flows.

For a focused Mermaid diagram of the runtime process boundaries and turn flow, see [docs/runtime-architecture-diagram.md](docs/runtime-architecture-diagram.md).

## Quick Start

```sh
# Interactive REPL
go run ./cmd/tastecode

# Runtime API backed by the same interactive runtime
go run ./cmd/tastecode web

# Flutter desktop/web/mobile client
cd ../clients/flutter/tastecode_ui
flutter run -d macos --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765

# One-shot prompt
go run ./cmd/tastecode -- "summarize this repo"

# Use a specific model
go run ./cmd/tastecode --model claude-sonnet-4-20250514 -- "explain go/internal/runtime/conversation.go"

# Use DeepSeek (OpenAI-compatible API)
# Save providers.deepseek.apiKey in ~/.tastecode/settings.json first.
go run ./cmd/tastecode --provider deepseek --model deepseek-chat -- "summarize this repo"

# Run tests
go test ./...
```

## LLM Provider Configuration

TasteCode supports Anthropic, OpenAI, xAI, Alibaba DashScope, DeepSeek, and custom OpenAI-compatible endpoints.

DeepSeek uses the documented OpenAI-compatible API at `https://api.deepseek.com` with bearer-token authentication, API URL, and model configuration saved under `providers`, `models`, and `agentModelRouting` in `~/.tastecode/settings.json`. Supported documented model names include `deepseek-chat` and `deepseek-reasoner`.

```sh
# Save this first in ~/.tastecode/settings.json:
# {"providers":{"deepseek":{"baseURL":"https://api.deepseek.com/v1","apiKey":"sk-..."}}}

go run ./cmd/tastecode --provider deepseek --model deepseek-chat -- "hello"
# `deepseek` is also a model alias for `deepseek-chat`.
go run ./cmd/tastecode --model deepseek -- "hello"
```

Equivalent settings JSON:

```json
{
  "defaultProvider": "deepseek",
  "model": "deepseek-chat"
}
```

## Repository Layout

```text
go/
├── cmd/tastecode/          CLI entrypoint and REPL orchestration
├── internal/acpx/          openclaw/acpx command resolution, doctor, and passthrough runner
├── internal/api/           Provider clients, request conversion, SSE parsing
├── internal/cli/           CLI argument parsing, help, render helpers
├── internal/commands/      Slash command registry/specification
├── internal/compact/       Compaction threshold policy
├── internal/config/        Runtime config, settings loading, validation
├── internal/cron/          Cron registry primitives
├── internal/git/           Git context, stale branch, branch lock helpers
├── internal/lsp/           Language Server Protocol client helpers
├── internal/mcp/           MCP clients, transports, lifecycle manager
├── internal/oauth/         OAuth state and token helpers
├── internal/plugin/        Plugin manager, plugin descriptors, and plugin-facing models
├── internal/policy/        Policy engine and recovery recipes
├── internal/prompt/        Prompt and tool definition helpers
├── internal/recovery/      Recovery recipe catalog
├── internal/registry/      Task/team/cron registry implementations
├── internal/remote/        Remote proxy and session context helpers
├── internal/runtime/       Conversation runtime, tool dispatch, permissions
├── internal/session/       Session model, JSONL persistence, store/control
├── internal/telemetry/     Telemetry collector
├── internal/tools/         Concrete local tool implementations
├── internal/tracing/       Trace helpers
├── internal/tui/           Terminal UI components and renderers
├── internal/webui/         Runtime API HTTP handler and streaming runtime bridge
└── internal/types/         Shared conversation, event, usage, and hash types
```

## Architectural Overview

TasteCode is organized around a small set of core layers:

- `cmd/tastecode` owns process startup, CLI mode selection, REPL loop setup, and user-facing command flow.
- `internal/tui` presents the terminal frontend, while `internal/webui` exposes the HTTP/SSE/WebSocket runtime API used by Flutter clients.
- `internal/runtime` owns conversation turns, tool advertisement, tool execution, permission decisions, hooks, compaction, and usage accounting.
- `internal/acpx` owns the `tastecode acpx` bridge to the openclaw/acpx headless ACP client.
- `internal/api` owns provider-specific HTTP request construction and streaming event parsing.
- `internal/session` owns durable conversation state.
- `internal/tools`, `internal/mcp`, `internal/plugin`, and `internal/lsp` provide execution capabilities used by the runtime.
- `internal/types` defines the shared message/event contracts that keep the API, runtime, and session packages decoupled.

```mermaid
flowchart TD
    User["User / Terminal"] --> CLI["cmd/tastecode"]
    CLI --> CLIArgs["internal/cli"]
    CLI --> Commands["internal/commands"]
    CLI --> TUI["internal/tui"]
    CLI --> RuntimeAPI["internal/webui"]
    CLI --> Config["internal/config"]
    CLI --> Runtime["internal/runtime"]
    CLI --> ACPX["internal/acpx"]

    Runtime --> API["internal/api"]
    Runtime --> Session["internal/session"]
    Runtime --> Types["internal/types"]
    Runtime --> Tools["internal/tools"]
    Runtime --> LSP["internal/lsp"]
    Runtime --> MCP["internal/mcp"]
    Runtime --> Plugin["internal/plugin"]
    Runtime --> Policy["internal/policy"]
    Runtime --> Git["internal/git"]
    Runtime --> Registry["internal/registry"]
    Runtime --> Compact["internal/compact"]
    Runtime --> Telemetry["internal/telemetry"]

    API --> Provider["Anthropic / OpenAI-compatible provider"]
    API --> Types
    API --> Config

    Session --> Types
    Commands --> Session
    Commands --> Runtime
    Tools --> LSP
    Runtime --> Remote["internal/remote"]
    Runtime --> OAuth["internal/oauth"]
```

## Component Connectivity

The runtime is the main integration point. Most packages either feed configuration/state into `internal/runtime` or implement capability surfaces that the runtime exposes to the model as tools.

```mermaid
graph LR
    subgraph Entry["Entry and UX"]
        Main["cmd/tastecode/main.go"]
        CLI["internal/cli"]
        Commands["internal/commands"]
        TUI["internal/tui"]
    end

    subgraph Core["Conversation Core"]
        Runtime["internal/runtime"]
        Session["internal/session"]
        Types["internal/types"]
        Config["internal/config"]
    end

    subgraph Model["Model API"]
        API["internal/api"]
        Anthropic["anthropic.go"]
        OpenAI["openai_compat.go"]
        SSE["sse_parser.go"]
    end

    subgraph Capabilities["Execution Capabilities"]
        Tools["internal/tools"]
        MCP["internal/mcp"]
        LSP["internal/lsp"]
        Plugin["internal/plugin"]
        Registry["internal/registry"]
        Policy["internal/policy"]
        Git["internal/git"]
        Remote["internal/remote"]
    end

    Main --> CLI
    Main --> Commands
    Main --> TUI
    Main --> Runtime
    Main --> Config
    Main --> ACPX["internal/acpx"]
    Runtime --> Session
    Runtime --> Types
    Runtime --> API
    Runtime --> Tools
    Runtime --> MCP
    Runtime --> LSP
    Runtime --> Plugin
    Runtime --> Registry
    Runtime --> Policy
    Runtime --> Git
    Runtime --> Remote
    API --> Anthropic
    API --> OpenAI
    API --> SSE
    API --> Types
    Session --> Types
```

## Main Execution Modes

### Interactive REPL

`cmd/tastecode/main.go` calls `runRepl(...)`. The REPL:

1. Loads runtime configuration and model/provider settings.
2. Creates or resumes a `session.Session`.
3. Creates an `api.Client`.
4. Creates a `runtime.ConversationRuntime`.
5. Reads user input until `/exit`, EOF, or interrupt.
6. Routes slash commands through command handlers.
7. Sends normal prompts to `ConversationRuntime.RunTurn`.
8. Renders streaming text, tool results, errors, and session status.

### One-Shot Prompt

`cmd/tastecode/main.go` calls `runPrompt(...)`. This path constructs the same core runtime pieces as the REPL but performs a single conversation turn and exits. It is intended for scripts, shell usage, and non-interactive workflows.

### ACPX Bridge

`tastecode acpx` integrates with [openclaw/acpx](https://github.com/openclaw/acpx), a headless Agent Client Protocol client for structured agent-to-agent workflows.

- `tastecode acpx doctor` checks local `acpx`, `npx`, and Node.js readiness without network access.
- `tastecode acpx repl codex` starts TasteCode's interactive TUI and sends each turn through acpx/ACP to the selected agent.
- `tastecode acpx install-skill` forwards `--skill install acpx`.
- Other arguments pass through to `acpx`, for example `tastecode acpx codex sessions new` and `tastecode acpx codex "fix the tests"`.
- Command resolution prefers `TASTECODE_ACPX_BIN` or `ACPX_BIN`, then `acpx` on `PATH`, then `npx -y acpx@latest`.

### OpenClaw Runtime Control

The Web runtime also exposes a small OpenClaw-facing control contract:

- `GET /api/openclaw/manifest` advertises the control version, pairing flow, supported actions, and event stream shape.
- `POST /api/openclaw/control` accepts `{"action":"status"}` for runtime status.
- `POST /api/openclaw/control` accepts `{"action":"prompt","input":"...","chatId":"...","workspaceRoot":"..."}` and streams the same NDJSON events as `/api/turn`.
- `POST /api/openclaw/control` accepts `{"action":"stop","chatId":"..."}` and forwards to the existing turn stop path.

When the runtime is public or pairing auth is forced, OpenClaw must use the same bearer token issued by `/api/pairing` and `/api/pairing/verify`.

### Session Resume

Resume flows load JSONL session state through `internal/session` or runtime session-control helpers, reconstruct conversation messages, preserve metadata, and continue the conversation with the configured model/provider.

## Conversation Turn Flow

`internal/runtime.ConversationRuntime.RunTurn` is the central runtime loop.

```mermaid
sequenceDiagram
    participant U as User
    participant CLI as cmd/tastecode
    participant R as runtime.ConversationRuntime
    participant S as session.Session
    participant A as api.Client
    participant T as runtime.ToolExecutor
    participant P as PermissionPolicy

    U->>CLI: prompt text
    CLI->>R: RunTurn(ctx, prompt)
    R->>S: PushUserText(prompt)
    R->>R: optional preflight compaction
    R->>R: build tool definitions
    R->>A: SendMessage(messages, options)
    A-->>R: stream AssistantEvent values
    R->>R: assemble assistant message
    R->>S: PushMessage(assistant)
    alt assistant requested tools
        loop each tool call
            R->>P: check permission
            P-->>R: allow / deny / ask
            R->>T: Execute(ctx, tool, input)
            T-->>R: JSON result or error
            R->>S: Push tool result
        end
        R->>A: continue with tool results
    else no tools
        R-->>CLI: TurnSummary
    end
    CLI-->>U: rendered response
```

The conversation loop supports multiple assistant/tool iterations in a single user turn. It stops when the assistant returns a final text answer, an error occurs, or the configured max iteration limit is reached.

## Package Details

### `cmd/tastecode`

Entrypoint package for the executable.

Primary responsibilities:

- Parse process arguments via `internal/cli`.
- Dispatch top-level actions such as REPL, prompt mode, resume, init, and help.
- Construct runtime config, session, API client, permission policy, and TUI rendering helpers.
- Implement the interactive REPL loop.
- Handle one-shot prompt execution.
- Bridge user-facing slash commands into command/runtime/session operations.

Key file:

- `cmd/tastecode/main.go`

### `internal/cli`

Command-line parsing and text/JSON rendering helpers.

Responsibilities:

- Parse flags such as model selection, allowed tools, output mode, resume mode, permission mode, base commit, theme, and prompt text.
- Provide structured action types used by `cmd/tastecode`.
- Render help and command output.
- Parse input forms for prompt and REPL usage.

Important files:

- `args.go`
- `help.go`
- `input.go`
- `render.go`
- `slash_commands.go`

### `internal/runtime`

Core orchestration package. This is the largest and most important package in the Go codebase.

Responsibilities:

- Run conversation turns.
- Build model tool definitions.
- Dispatch built-in tools.
- Enforce permissions.
- Run pre/post tool hooks.
- Track usage and telemetry.
- Handle auto-compaction and session health probes.
- Normalize Rust-style and Go-style tool names.
- Manage worker, task, team, cron, MCP, plugin, session-control, recovery, and git workflow runtime surfaces.

Important files:

- `conversation.go`: main conversation loop.
- `tool_executor.go`: direct tool executor used by runtime turns.
- `tool_registry.go`: global tool registry and built-in tool dispatch.
- `mvp_tool_specs.go`: built-in tool schema definitions advertised to providers.
- `handler_builtins.go`: handlers for many runtime built-ins.
- `handler_worker.go`: worker tool handlers backed by worker boot state.
- `worker_boot.go`: worker lifecycle state machine.
- `permissions.go`, `permission_enforcer.go`, `permission_prompter.go`: permission model.
- `hooks.go`: hook interfaces and execution.
- `compact.go`, `summary_compression.go`, `threshold_engine.go`: compaction support.
- `session_control.go`: runtime session management helpers.
- `mcp.go`, `mcp_lifecycle_hardened.go`, `mcp_tool_bridge.go`: MCP runtime state and bridge helpers.
- `plugin_registry.go`: runtime plugin tool registration.
- `repl.go`: REPL tool implementation.
- `team_cron_registry.go`, `task_packet.go`: delegation support.

Runtime boundaries:

- It imports `internal/api` to call the model.
- It imports `internal/session` to mutate conversation state.
- It imports `internal/tools` for concrete local operations.
- It exposes tool schemas through `mvp_tool_specs.go`.
- It should remain the only package that deeply coordinates all model/tool/session behavior.

### `internal/api`

Provider API layer.

Responsibilities:

- Construct Anthropic and OpenAI-compatible request bodies.
- Convert `types.ConversationMessage` into provider-specific message structures.
- Parse provider streams into `types.AssistantEvent`.
- Handle SSE parsing.
- Apply provider routing and preflight checks.
- Track prompt-cache and usage metadata.
- Provide mock service support for parity and unit tests.

Important files:

- `client.go`: provider-agnostic client entrypoint.
- `anthropic.go`: Anthropic request/stream implementation.
- `openai_compat.go`: OpenAI-compatible request/stream implementation.
- `request_types.go`: provider request/response structs.
- `sse.go`, `sse_parser.go`: SSE parsing.
- `provider_routing.go`: provider/model routing logic.
- `prompt_cache.go`: prompt-cache metadata helpers.
- `mock_service.go`: mock API surface for tests.

Provider flow:

```mermaid
flowchart LR
    Runtime["runtime.ConversationRuntime"] --> Client["api.Client.SendMessage"]
    Client --> Build["buildRequest"]
    Build --> Route{"Provider"}
    Route --> Anthropic["Anthropic request body"]
    Route --> OpenAI["OpenAI-compatible request body"]
    Anthropic --> HTTP["HTTP client"]
    OpenAI --> HTTP
    HTTP --> SSE["SSE parser"]
    SSE --> Events["types.AssistantEvent"]
    Events --> Runtime
```

### `internal/session`

Durable session state package.

Responsibilities:

- Represent conversation state in `Session`.
- Store user, assistant, and tool messages.
- Persist sessions as JSONL.
- Load sessions from disk.
- Track prompt history.
- Track compaction metadata and fork metadata.
- Manage session stores and handles.

Important files:

- `session.go`: session model and JSONL serialization.
- `store.go`: session store helpers.
- `session_control.go`: session handle/control model.
- `compaction.go`: session compaction support.
- `oversized.go`: oversized-session handling.

Persistence model:

```mermaid
flowchart TD
    Session["session.Session"] --> Messages["[]types.ConversationMessage"]
    Session --> Meta["session metadata"]
    Session --> PromptHistory["prompt history"]
    Session --> Compaction["compaction metadata"]
    Session --> JSONL[".tastecode/sessions/*.jsonl"]
    JSONL --> Load["LoadFromPath"]
    Load --> Session
```

### `internal/types`

Shared domain types used across API, runtime, and session.

Responsibilities:

- Define conversation messages and content blocks.
- Define stream events and assistant events.
- Define token usage and cumulative usage structures.
- Define prompt cache and hash support.
- Provide stable JSON contracts for persisted sessions and provider conversion.

Important files:

- `message.go`
- `event.go`
- `stream_event.go`
- `usage.go`
- `prompt_cache.go`
- `hash.go`

### `internal/config`

Configuration model, loading, and validation.

Responsibilities:

- Represent runtime feature configuration.
- Load settings from workspace and user config locations.
- Create default config when needed.
- Validate config values and provider settings.
- Represent permission mode, provider, MCP, git, policy, and tool settings.

Important files:

- `manager.go`: config manager for load/save/update.
- `types.go`: runtime config and feature config types.
- `validate.go`: config diagnostics.
- `jsonutil.go`: JSON helpers.

Common config locations:

- Runtime-behavior environment variables `go/.env` and `go/.env.example`
- Non-LLM runtime defaults `go/config.json`
- Workspace `.tastecode/settings.json`
- Workspace `.tastecode.json`
- User UI customizations, LLM provider API keys, provider API URLs, model registry, and agent brain routing `/Users/dev/.tastecode/settings.json`

### `internal/tools`

Concrete local tool implementations.

Responsibilities:

- Run bash commands.
- Validate shell commands.
- Read/write/edit files.
- Search files by glob and grep.
- Fetch URLs and perform web search.
- Execute local skills and agents.
- Provide sandbox input types.
- Provide LSP and PDF helper implementations.

Important files:

- `bash.go`, `bash_validation.go`
- `file_ops.go`
- `web_fetch.go`
- `skill.go`
- `agent.go`
- `lsp.go`
- `sandbox.go`
- `task_manager.go`

Tool execution is usually reached through `internal/runtime.ToolExecutor`, not by calling `internal/tools` directly from the CLI.

### `internal/mcp`

Model Context Protocol support.

Responsibilities:

- Represent MCP servers and clients.
- Start and manage stdio MCP servers.
- Connect to HTTP/SSE MCP transports.
- Bridge MCP tools/resources into runtime surfaces.
- Manage MCP lifecycle and degraded states.

Important files:

- `client.go`, `client_bootstrap.go`
- `manager.go`
- `stdio.go`, `stdio_manager.go`
- `sse_transport.go`
- `lifecycle.go`
- `tool_bridge.go`
- `bridge.go`
- `server.go`

MCP connectivity:

```mermaid
flowchart LR
    Config["MCP config"] --> Manager["internal/mcp.Manager"]
    Manager --> Stdio["stdio server process"]
    Manager --> HTTP["HTTP / Streamable HTTP transport"]
    Manager --> SSE["SSE transport"]
    Manager --> WS["WebSocket transport"]
    Stdio --> Client["MCP client"]
    HTTP --> Client
    SSE --> Client
    WS --> Client
    Client --> Resources["resources"]
    Client --> Tools["tools"]
    Resources --> Runtime["runtime MCP handlers"]
    Tools --> Runtime
```

MCP server configuration:

TasteCode reads MCP servers from the merged `mcpServers` settings map. User,
project, and local settings can define stdio servers and remote servers.

```json
{
  "mcpServers": {
    "local-stdio": {
      "type": "stdio",
      "command": "my-mcp-server",
      "args": ["stdio"],
      "env": {"EXAMPLE_TOKEN": "..."}
    },
    "remote-http": {
      "type": "http",
      "url": "https://example.com/mcp",
      "headers": {"Authorization": "Bearer ..."}
    },
    "remote-helper": {
      "type": "http",
      "url": "https://example.com/mcp",
      "headers_helper": "printf '{\"Authorization\":\"Bearer %s\"}' \"$EXAMPLE_TOKEN\""
    }
  }
}
```

Supported MCP transports in the Go runtime:

- `stdio`: starts a local server process with `command`, `args`, and optional `env`.
- `http`: remote Streamable HTTP endpoint, usually ending in `/mcp`.
- `sse`: legacy remote SSE endpoint for older MCP servers.
- `ws`: WebSocket MCP endpoint.
- `claudeai-proxy`: TasteCode managed-proxy style endpoint.
- `sdk`: parsed for config compatibility, but reported as unsupported by this Go runtime.

Runtime MCP tools:

- `mcp` executes a tool exposed by a connected MCP server. Call with
  `{"server":"github","tool":"__list_tools"}` first to discover tools.
- `list_mcp_resources` lists resources from a connected MCP server.
- `read_mcp_resource` reads a resource URI from a connected MCP server.
- `mcp_auth` manages OAuth for remote HTTP/SSE MCP servers. Supported actions are
  `status`, `begin`/`login`, `exchange`, and `clear`/`logout`.

Default MCP integrations:

- `github`: remote HTTP preset for GitHub's hosted MCP server at
  `https://api.githubcopilot.com/mcp/`. Set `GITHUB_PERSONAL_ACCESS_TOKEN` or
  `GITHUB_PAT_TOKEN` before starting TasteCode; the default `headers_helper`
  sends it as a bearer token. Optional tool filtering can be supplied with
  `GITHUB_TOOLSETS`, which is sent as the `X-MCP-Toolsets` header.
- `railway-mcp-server`: stdio preset for Railway deployment automation. It runs
  `npx -y @railway/mcp-server`. Install/authenticate the Railway CLI with
  `railway login` before using the external MCP server.
- `higgsfield`: remote HTTP preset for Higgsfield's hosted MCP server at
  `https://mcp.higgsfield.ai/mcp`. It uses OAuth through the MCP client, so run
  `mcp_auth` for `server=higgsfield` before media generation. Higgsfield's
  public connector page also shows the base connector URL
  `https://mcp.higgsfield.ai` for clients that ask for a connector URL.
- `firecrawl-mcp`: remote HTTP preset for Firecrawl's hosted MCP server at
  `https://mcp.firecrawl.dev/v2/mcp`. Set `FIRECRAWL_API_KEY` before starting
  TasteCode; the default `headers_helper` sends it as a bearer token. The
  Firecrawl plugin still exposes a local `npx -y firecrawl-mcp` fallback for
  explicit local/self-hosted setups.
- `cloudflare-docs`: remote HTTP preset for Cloudflare documentation at
  `https://docs.mcp.cloudflare.com/mcp`. This endpoint does not require a token.
- `cloudflare-bindings`: remote HTTP preset for Cloudflare Workers bindings at
  `https://bindings.mcp.cloudflare.com/mcp`. It uses `headers_helper` to inject
  `Authorization: Bearer $CLOUDFLARE_API_TOKEN` when a token is available.
- `cloudflare-observability`: remote HTTP preset for Cloudflare observability at
  `https://observability.mcp.cloudflare.com/mcp`. It also uses
  `CLOUDFLARE_API_TOKEN` through `headers_helper`.

Cloudflare notes:

- Remote Cloudflare MCP servers are real HTTP endpoints, not stdio commands.
  `tastecode doctor` reports them as `remote http endpoint ...` and, for
  authenticated Cloudflare servers, reminds you to set `CLOUDFLARE_API_TOKEN`
  when it is missing.
- You can add more Cloudflare product servers, such as the broad API server
  `https://mcp.cloudflare.com/mcp`, by adding an `mcpServers` entry.
- OAuth-backed Cloudflare MCP login can be configured with an `oauth` block and
  completed with the `mcp_auth` tool. See
  [docs/cloudflare-mcp-mobile-pairing.md](docs/cloudflare-mcp-mobile-pairing.md)
  for examples.

Example:

```sh
export GITHUB_PERSONAL_ACCESS_TOKEN=ghp_...
# or: export GITHUB_PAT_TOKEN=ghp_...
export GITHUB_TOOLSETS=repos,issues,pull_requests
export FIRECRAWL_API_KEY=fc-...
export CLOUDFLARE_API_TOKEN=...
railway login
go run ./cmd/tastecode
```

At runtime:

```json
{"server":"cloudflare-docs","tool":"__list_tools"}
```

TasteCode also includes a built-in `railway` tool for native Railway API
deployment automation. In the default TasteCode-managed mode it uses
`RAILWAY_API_TOKEN` from the TasteCode runtime so end users only receive a live
URL and optional domain setup. For BYO Railway, it can generate an OAuth PKCE
URL, store scoped tokens under `.tastecode/railway-auth.json`, refresh tokens,
read the connected Railway user, and execute Railway GraphQL API calls. See
[docs/railway-option-b.md](docs/railway-option-b.md).

### `internal/lsp`

Language Server Protocol helper package.

Responsibilities:

- Provide LSP client operations for code intelligence.
- Support symbols, references, diagnostics, definitions, and hover-like queries.
- Back the runtime `lsp` tool.

Important file:

- `client.go`

### `internal/commands`

Slash command specification and command registry.

Responsibilities:

- Define slash command metadata.
- Provide command lookup/spec support.
- Support REPL commands such as status, compact, diff, export, resume, MCP, doctor, and related command families.

Important files:

- `slash_commands.go`
- `spec.go`

### `internal/tui`

Terminal UI rendering package.

Responsibilities:

- Render streaming assistant text.
- Render tool blocks and turn summaries.
- Render status bars, layout, themes, session picker, diff viewer, pager, search, and compact terminal views.

Important files:

- `render.go`
- `streaming_renderer.go`
- `tool_block.go`
- `turn_summary.go`
- `status_bar.go`
- `layout.go`
- `theme.go`
- `diff_viewer.go`
- `session_picker.go`
- `pager.go`

### Plugin system packages

The plugin code is split by boundary, not by feature name:

- `internal/plugin` owns plugin manifests and lifecycle: it discovers `plugin.json`, validates descriptors, tracks enabled plugins, exposes manifest-declared direct tools, and fires lifecycle hooks.
- `plugins/mcpservers` contains plugin-owned MCP server implementations such as Office Skills, AutoByTaste, and Espressif docs.
- `internal/webui` owns plugin MCP guide generation, secret storage, and status DTO helpers used by the web UI.
- `internal/plugintool` owns the helper framework for direct plugin tool binaries: JSON stdin/stdout, action dispatch, plugin-root resolution, and error redaction.

This split keeps core plugin manifests/lifecycle in `internal/plugin`, while plugin-owned MCP server implementations live under `plugins/`; web UI-specific MCP helpers remain in `internal/webui`, and direct plugin tool runtime helpers remain in `internal/plugintool`.

## Independent Plugin Bundles

TasteCode plugins are local directory bundles consumed through `plugin.json` plus executable artifacts. Plugin implementation code is not imported into the TasteCode Go runtime. A plugin team can build a bundle in a separate repository and use TasteCode to validate and install it:

```sh
tastecode plugin validate ./dist/my-plugin
tastecode plugin install ./dist/my-plugin
tastecode plugin list
tastecode plugin enable my-plugin@external
tastecode plugin disable my-plugin@external
tastecode plugin uninstall my-plugin@external
```

A v2 manifest declares `manifestVersion: 2`, package identity, compatibility metadata, direct tools, MCP servers, and host-rendered UI metadata. Manifests without `manifestVersion` are treated as v1 for compatibility. Basic validation and install are static and do not execute plugin code; plugin direct tools and stdio MCP servers run later as child processes when enabled and invoked.

Important files:

- `internal/plugin/manager.go`
- `internal/plugin/plugin.go`
- `internal/webui/plugin_mcp_util.go`
- `internal/plugintool/runner.go`

Bundled project plugins live under `plugins/`. TasteCode discovers the nearest
ancestor `plugins/` directory from the current working directory, so running from
`cmd/tastecode` still loads project-level plugin assets. The bundled `plugins/gsd`
plugin exposes Get Shit Done command, workflow, agent, and reference prompts and
adds a workspace-write state driver for autonomous project builds. The `gsd`
tool can inspect `.planning/ROADMAP.md`, create `.planning/STATE.md`, open phase
directories under `.planning/phases`, mark phases complete, and persist
automation run metadata under `.tastecode/gsd/automation`. For fresh projects,
`/automation` and the `gsd` tool can bootstrap `.planning/PROJECT.md`,
`REQUIREMENTS.md`, `ROADMAP.md`, and `STATE.md` before starting the first
phase. Runtime plugin execution passes the active workspace through
`TASTECODE_WORKSPACE` and `TASTECODE_CWD` while keeping the tool process rooted
at the plugin directory so bundled assets remain stable. The bundled
`plugins/AutoByTaste` plugin vendors the AutoByTaste skill library from
`obra/AutoByTaste` and exposes `/AutoByTaste` (`/AutoByTaste`) for full
software-development workflows such as brainstorming, writing plans, TDD,
systematic debugging, subagent-driven development, code review, verification,
and finishing a branch. `/AutoByTaste run ...` and direct skill-name shortcuts
load the selected skill and hand the resulting workflow prompt back into the
assistant turn so the skill is applied live instead of shown as raw JSON.

### AutoByTaste workflow gates

Bundled AutoByTaste can be loaded with `/AutoByTaste`. The first runtime-gated
workflow is brainstorming:

```sh
/AutoByTaste run brainstorming
/AutoByTaste status
```

While the brainstorming gate is active, implementation actions are blocked until
the design spec is written, committed, self-reviewed, and approved for the
`writing-plans` handoff. `/status`, `/AutoByTaste status`, the browser session API,
and the Flutter client expose the active gate, blocked state, and next required
milestone.

The bundled
`plugins/video` plugin adds `/video` for OpenShorts-inspired short-form video
planning sessions under `.planning/video/`, including script, storyboard, asset
registry, Remotion/FFmpeg render plan, QA checklist, assistant handoff, and
smart 9:16 reframing for local videos with OpenCV subject/window tracking,
dynamic zoom in/out, contain-fit for oversized active windows, plus FFmpeg audio
muxing/background-fill fallback.

REPL users can interact with plugin tools directly through `/plugin run` or the
GSD shortcut:

```text
/plugin run gsd autonomous_start
/gsd new_project
/AutoByTaste guide
/AutoByTaste run systematic-debugging "login fails after release"
/video new "Launch short for our product"
/video reframe input_path=media/source.mp4 output_path=media/source-9x16.mp4
/gsd run autonomous
```

See [docs/gsd-tutorial.md](/Users/dev/autobytaste/taste-code/go/docs/gsd-tutorial.md) for a full new-project and automation workflow tutorial.

### `internal/policy`

Policy engine package.

Responsibilities:

- Evaluate structured policy rules.
- Provide recovery recipes connected to policy failures.
- Keep policy behavior separate from the runtime permission prompt machinery.

Important files:

- `engine.go`
- `recovery_recipes.go`

### `internal/registry`

State registries used by delegation/runtime features.

Responsibilities:

- Track tasks and task lifecycle.
- Track teams.
- Track cron entries.
- Provide eviction policy support for stale or terminal entries.

Important files:

- `task_registry.go`
- `team.go`
- `cron.go`

### `internal/cron`

Cron registry primitives. This package is separate from `internal/runtime/team_cron_registry.go` and `internal/registry/cron.go`; it exists for cron-specific state and tests.

Important file:

- `registry.go`

### `internal/git`

Git workflow helpers.

Responsibilities:

- Detect git context.
- Track stale branch/base state.
- Manage branch locks.
- Support workflow-related runtime checks.

Important files:

- `context.go`
- `workflow.go`
- `branch_lock.go`
- `stale_branch.go`

### `internal/oauth`

OAuth helper package.

Responsibilities:

- Represent OAuth state.
- Support auth flows used by MCP or external services.

Important file:

- `oauth.go`

### `internal/remote`

Remote integration helpers.

Responsibilities:

- Provide remote proxy primitives.
- Represent session context for remote execution surfaces.

Important files:

- `proxy.go`
- `session_context.go`

### `internal/compact`

Compaction threshold policy package.

Responsibilities:

- Define threshold behavior used to decide when conversation compaction should run.
- Keep low-level threshold behavior separate from runtime turn orchestration.

Important file:

- `threshold.go`

### `internal/prompt`

Prompt construction support.

Responsibilities:

- Build prompt fragments.
- Represent prompt-time tool definitions.

Important files:

- `builder.go`
- `tool_def.go`

### `internal/recovery`

Recovery recipe package.

Responsibilities:

- Store recovery recipe definitions used by policy/runtime recovery paths.

Important file:

- `recipes.go`

### `internal/telemetry` and `internal/tracing`

Observability packages.

Responsibilities:

- Collect runtime telemetry.
- Represent trace events and helper functions.
- Support session tracing from runtime/API paths.

Important files:

- `internal/telemetry/collector.go`
- `internal/tracing/tracing.go`

## Tool System

Tools are advertised to the model as JSON schemas and executed by the runtime when the model emits tool calls.

```mermaid
flowchart TD
    Specs["runtime/mvp_tool_specs.go"] --> ToolDefs["API tool definitions"]
    ToolDefs --> Provider["LLM provider"]
    Provider --> ToolUse["assistant tool_use / tool_calls"]
    ToolUse --> Runtime["ConversationRuntime"]
    Runtime --> Permission["Permission policy"]
    Permission --> Executor["ToolExecutor.Execute"]
    Executor --> Canonical["canonicalExecutorToolName"]
    Canonical --> Builtins["handler_builtins.go"]
    Canonical --> Worker["handler_worker.go"]
    Canonical --> FileOps["tools.FileOps"]
    Canonical --> Bash["tools.ExecuteBash"]
    Canonical --> MCP["MCP registry/client"]
    Canonical --> LSP["LSP dispatch"]
    Builtins --> Result["tool result message"]
    Worker --> Result
    FileOps --> Result
    Bash --> Result
    MCP --> Result
    LSP --> Result
    Result --> Runtime
```

Major tool groups:

| Tool group | Runtime entry | Implementation |
| --- | --- | --- |
| Shell | `bash`, `powershell`, `cmd`, `windows_status` | `internal/tools/bash.go`, `internal/runtime/tool_executor.go`, `internal/runtime/windows_status_tool.go` |
| Windows desktop/terminal | `windows_terminal.*`, `windows_computer.*` | `internal/runtime/windows_terminal_tools.go`, `internal/runtime/windows_computer_tools.go`, bundled `plugins/windows-mcp` |
| File/search | `read_file`, `write_file`, `edit_file`, `glob_search`, `grep_search` | `internal/tools/file_ops.go` |
| Web | `web_fetch`, `web_search` | `internal/tools/web_fetch.go` |
| Runtime state | `config`, `todo_write`, `sleep`, `structured_output`, `repl` | `internal/runtime/handler_builtins.go`, `internal/runtime/repl.go` |
| User workflow | `ask_user_question`, `send_user_message`, `brief`, `tool_search` | `internal/runtime/handler_builtins.go` |
| Delegation | `task_*`, `worker_*`, `team_*`, `cron_*`, `agent`, `skill` | `internal/runtime`, `internal/registry`, `internal/tools` |
| Knowledge | `notebook_edit`, `lsp` | `internal/tools/notebook`, `internal/lsp` |
| MCP | `list_mcp_resources`, `read_mcp_resource`, `mcp_auth`, `mcp` | `internal/runtime`, `internal/mcp` |
| Remote | `remote_trigger` | `internal/runtime/handler_builtins.go` |

## Permission and Safety Flow

The permission system exists between model-requested tools and concrete execution.

```mermaid
flowchart TD
    ToolCall["Tool call"] --> Requirement["Tool permission requirement"]
    Requirement --> Policy["PermissionPolicy / PermissionEnforcer"]
    Policy --> Decision{"Decision"}
    Decision -->|allow| Execute["Execute tool"]
    Decision -->|deny| Denied["Return denied tool result"]
    Decision -->|ask| Prompt["PermissionPrompter / user prompt"]
    Prompt --> UserDecision{"User decision"}
    UserDecision -->|approve| Execute
    UserDecision -->|reject| Denied
    Execute --> Hooks["Pre/Post hooks"]
    Hooks --> Result["Tool result"]
```

Related runtime files:

- `permissions.go`
- `permission_context.go`
- `permission_enforcer.go`
- `permission_prompter.go`
- `bash_validation.go`
- `hooks.go`

## Session and Compaction Flow

Sessions are the durable contract between turns. Compaction reduces context size while preserving recent messages and a summary.

```mermaid
flowchart TD
    NewTurn["New user turn"] --> Session["session.Session"]
    Session --> Estimate["usage / token estimate"]
    Estimate --> Threshold{"Over threshold?"}
    Threshold -->|no| Send["Send messages to API"]
    Threshold -->|yes| Compact["runtime/session compaction"]
    Compact --> Summary["summary message + metadata"]
    Summary --> Send
    Send --> Assistant["assistant response"]
    Assistant --> Save["Save JSONL session"]
```

Related packages:

- `internal/session`
- `internal/runtime/compact.go`
- `internal/runtime/summary_compression.go`
- `internal/compact`
- `internal/types/usage.go`

## Provider Request Flow

The API client hides provider differences behind `Client.SendMessage`.

```mermaid
flowchart TD
    Runtime["ConversationRuntime"] --> Options["api.SendOptions"]
    Runtime --> Messages["[]types.ConversationMessage"]
    Options --> Client["api.Client"]
    Messages --> Client
    Client --> Provider{"Provider"}
    Provider --> Anthropic["Anthropic format"]
    Provider --> OpenAI["OpenAI-compatible format"]
    Anthropic --> HTTP["HTTP stream request"]
    OpenAI --> HTTP
    HTTP --> Parser["SSE parser"]
    Parser --> Events["types.AssistantEvent"]
    Events --> Runtime
```

Provider-specific concerns live in `internal/api`, not in `cmd/tastecode`.

## Data Contracts

The most important data contracts are:

| Contract | Package | Purpose |
| --- | --- | --- |
| `types.ConversationMessage` | `internal/types` | Session/API/runtime message representation |
| `types.ContentBlock` | `internal/types` | Text, tool use, and tool result blocks |
| `types.AssistantEvent` | `internal/types` | Stream event consumed by runtime |
| `types.TokenUsage` | `internal/types` | Per-turn usage accounting |
| `session.Session` | `internal/session` | Durable conversation state |
| `api.SendOptions` | `internal/api` | Provider call options |
| `runtime.ToolSpec` | `internal/runtime` | Tool advertisement schema |
| `config.RuntimeConfig` | `internal/config` | Provider/runtime feature config |

## Testing Strategy

The Go codebase uses package-level unit tests and focused parity tests.

Common validation commands:

```sh
go test ./...
go test ./internal/runtime ./internal/tools ./internal/api
go test ./cmd/tastecode
```

High-value test areas:

- Provider request/stream conversion in `internal/api`.
- Conversation loop behavior in `internal/runtime`.
- Tool dispatch and schema parity in `internal/runtime`.
- File, bash, web, and agent tool behavior in `internal/tools`.
- Session persistence and compaction in `internal/session`.
- MCP lifecycle and transport behavior in `internal/mcp`.
- CLI parsing and output rendering in `internal/cli`.
- TUI rendering components in `internal/tui`.

## Development Guidelines

- Keep provider-specific behavior inside `internal/api`.
- Keep orchestration behavior inside `internal/runtime`.
- Keep concrete local operations inside `internal/tools`.
- Use `internal/types` for shared message/event structures instead of duplicating provider structs.
- Prefer adding runtime tests when changing conversation, tool, permission, or session behavior.
- Prefer adding API tests when changing provider request/stream shapes.
- Keep session JSON contracts backward compatible whenever possible.

## License

Copyright Autobytaste Lab.

## Local-first API gateway

The local-first gateway exposes a LAN-capable API boundary for paired devices and project-scoped runtime workers.

```sh
# Start the local gateway on the LAN-oriented default port.
go run /Users/dev/autobytaste/taste-code/go/cmd/tastecode gateway --addr 0.0.0.0:8766

# Check health from the same machine.
curl http://127.0.0.1:8766/api/gateway/health
```

V1 uses one local owner, paired-device credentials, project-scoped workers, SQLite persistence under `.tastecode/gateway.sqlite`, and short-retention audit logs. Keep the gateway on trusted networks. Do not expose it directly to the public internet.

### Gateway runtime API smoke flow

After pairing a device and receiving a bearer credential, use the gateway APIs with the credential on a trusted local network:

```sh
# Create a project worker boundary.
curl -sS -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"workspace_path":"/Users/dev/autobytaste/taste-code/go","display_name":"TasteCode Go"}' \
  http://127.0.0.1:8766/api/gateway/projects

# Start a runtime session for a project.
curl -sS -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"Inspect the project status."}' \
  http://127.0.0.1:8766/api/gateway/projects/proj-example/sessions

# Read a project-bounded file.
curl -sS -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  'http://127.0.0.1:8766/api/gateway/projects/proj-example/files?path=README.md'

# Execute a tool in a runtime session.
curl -sS -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"tool_name":"grep_search","input":"{\"path\":\"/Users/dev/autobytaste/taste-code/go\",\"pattern\":\"Local-first API gateway\"}"}' \
  http://127.0.0.1:8766/api/gateway/sessions/sess-example/tools
```

Project file paths are resolved relative to the registered workspace and path escapes are rejected. Tool calls are audited and remain subject to the runtime tool executor and permission policy used by the configured gateway runtime bridge.


### Project AutoByTaste workflow APIs

The local gateway exposes project-scoped AutoByTaste workflow state for paired devices. V1 uses bundled AutoByTaste workflows and validates milestone order before recording progress.

```sh
# Fetch state
curl -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  http://127.0.0.1:8766/api/gateway/projects/$PROJECT_ID/AutoByTaste

# Start bundled brainstorming workflow
curl -X POST -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"skill":"brainstorming"}' \
  http://127.0.0.1:8766/api/gateway/projects/$PROJECT_ID/AutoByTaste/start

# Complete the next required milestone
curl -X POST -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"milestone":"context_explored","note":"Reviewed repository context"}' \
  http://127.0.0.1:8766/api/gateway/projects/$PROJECT_ID/AutoByTaste/milestones

# Stream state changes
curl -N -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  http://127.0.0.1:8766/api/gateway/projects/$PROJECT_ID/AutoByTaste/events
```
