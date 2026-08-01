# TasteCode-Go Architecture

Last updated: 2026-05-28

## 1. High-Level Overview

TasteCode-Go is an AI coding assistant application written in Go. It provides an interactive terminal REPL, a local and remote-capable runtime API for Flutter clients, one-shot prompt execution, session persistence, built-in and plugin tools, MCP integration, local code intelligence, multi-agent orchestration, sandbox-aware command execution, runtime authentication, gateway state, and telemetry.

The architecture follows a **layered, dependency-injected** design:

```
┌────────────────────────────────────────────────────────────────────┐
│                    CLI (cmd/tastecode)                              │  Entry point, dispatch, wiring
├────────────────────────┬────────────────────┬──────────────────────┤
│ TUI (internal/tui)     │ Runtime API Server │ Flutter clients      │  Presentation clients
│                        │ + Gateway/Auth     │ (clients/flutter)    │
│                        │ (webui/gateway)    │                      │
├────────────────────────┴────────────────────┴──────────────────────┤
│              ConversationRuntime (internal/runtime)                 │  Turn orchestration, tools, permissions
├───────────┬───────────┬──────────┬──────────┬──────────────────────┤
│   API     │  Tools    │   MCP    │ Plugins  │ KnowledgeGraph        │  Capability providers
└───────────┴───────────┴──────────┴──────────┴──────────────────────┘
```

The core principle is: **the runtime orchestrates; packages specialize**. Frontends submit turns through the same runtime contract, while capability packages expose narrowly scoped services and tool implementations. UI-specific state such as project chat history, file uploads, remote-access controls, and panels stays in the Flutter client and API-adapter layers; model turns, tools, permissions, sandbox status, durable gateway/auth records, and sessions stay in Go runtime/session/gateway packages.

---

## 2. Package Structure & Responsibilities

### `cmd/tastecode/` — CLI Entry Point
- Parses `os.Args` via `cli.ParseArgs()` and dispatches typed actions.
- Main execution surfaces include terminal REPL, runtime API serving, one-shot prompts, session resume/export, diagnostics, doctor auto-fix, ACPX passthrough, manifest dumping, skill/MCP/agent helpers, auth commands, and remote-access helpers.
- Wires dependencies together (config -> API client -> session store -> runtime -> TUI/runtime API) and owns process-level concerns such as provider health checks, interactive permission prompts, browser launch for auth/API health, macOS notifications, public/tailnet runtime API setup, gateway/auth services, and runtime diagnostic checks.
- The terminal frontend and runtime API are both backed by `runReplFrontend(...)`, so they share runtime wiring, session persistence, tool registration, slash-command behavior, and tool-error diagnostics recording.
- `tastecode doctor` lists local health checks plus stored tool-error diagnostic sessions. Session lookup scans user-level and workspace-level diagnostic stores, and `tastecode doctor <session-id>` materializes a local `BUG_REPORT.md` next to the grouped issue summary.

### `internal/types/` — Domain Types
Foundational types shared across the codebase:
| Type | Purpose |
|---|---|
| `ConversationMessage` | A single message in the conversation history (user, assistant, tool) |
| `AssistantEvent` | Stream events emitted during LLM response (`text`, `tool_use`, `tool_result`, `usage`) |
| `CumulativeUsage` / `TurnUsage` | Token usage tracking across turns and sessions |
| `EvictionPolicyConfig` | Context-window compaction configuration |
| `PromptCacheConfig` | Prompt caching strategy settings |

### `internal/config/` — Configuration Management
- `RuntimeConfig` — the complete runtime configuration (model, provider, permissions, MCP servers, LSP, plugins, runtime API, performance, knowledge graph, and plan-mode settings).
- Loaded from `.tastecode/settings.json`, `.tastecode.json`, home-directory settings, and environment variables.
- Supports **scoped overrides** (workspace → home directory cascade via `config.Manager`).
- Validates configuration at load time (`Validate()`) and normalizes feature defaults.
- Parses sandbox configuration in both snake_case and camelCase forms so settings files and runtime API updates remain compatible (`filesystem_mode`/`filesystemMode`, `allowed_mounts`/`allowedMounts`, etc.).
- Persists narrowly scoped UI mutations without rewriting unrelated settings, including plugin enablement (`SetPluginStateInSettings`) and runtime API server settings (`SetWebUIInSettings`).
- `WebUIConfig` centralizes the local server host/port, read-header timeout, file-tree depth limits, chat-history limit, and remote runtime API controls used by both the CLI `web` command and Flutter clients.

### `internal/api/` — LLM API Abstraction
- `Client` — unified API client that abstracts over Anthropic Messages and OpenAI-compatible chat/completions providers, including configured compatible endpoints such as xAI, DashScope, local endpoints, and OAuth-backed Codex/OpenAI flows where available.
- **Provider routing**: combines explicit provider/base URL settings, model-name conventions, saved OAuth credentials, environment variables, and model registry choices. Agent routing policy lives in `internal/modelrouting`, while `internal/api` converts the chosen route into provider-specific HTTP/SSE requests.
- Streaming via SSE (`SSEParser`) with event dispatching.
- Handles prompt caching headers and token limits per model.

### `internal/session/` — Session Persistence
- `Session` — in-memory conversation state (messages, metadata, model). Supports method-chaining builder pattern (`WithPersistencePath`, `WithWorkspaceRoot`).
- `SessionStore` — manages session lifecycle: create, load, list, fork, autosave.
- Sessions are persisted as JSONL files (one line per message) under `.tastecode/sessions/`.
- **Forking** creates a branch from the current session with parent tracking.
- Session load repairs malformed provider transcripts before replay, including dropping unpaired tool uses/results and normalizing legacy tool-result-only messages to the `tool` role so exports and provider replay preserve valid tool pairs.

### `internal/acpx/` — ACPX Integration
- Wraps the openclaw/acpx headless ACP client surface for editor and agent-protocol workflows.
- Provides `tastecode acpx` diagnostics, REPL passthrough, skill installation helpers, and subprocess lifecycle handling.
- Keeps ACPX-specific process management isolated from the core runtime so the main conversation engine remains protocol-agnostic.

### `internal/registry/` — Persistent Task, Team, and Cron State
- Stores background task, team, and scheduled cron metadata used by the runtime's orchestration tools.
- Provides durable state for task/team status tools and recurring automation while keeping long-running process coordination outside the session transcript.

### `internal/remote/` — Remote Proxy and Session Context
- Contains remote proxy/session context helpers for webhook-style triggers and remote execution surfaces.
- Bridges external events into the same runtime/session model rather than introducing a separate execution path.
- Complements the web runtime API's Tailscale/public URL support: remote entry points authenticate at the webui/gateway boundary before reaching runtime turns, project state, or tool execution.

### `internal/runtime/` — Turn Application Layer
Contains the **ConversationRuntime** compatibility facade and the application services that coordinate a turn. Independent contracts and domain services are being kept in focused packages rather than added to this root package.

See [`runtime-package.md`](runtime-package.md) for a current implementation-level document covering turn orchestration, tools, parallel execution, teams, automation, MCP/plugins, macOS tools, compaction, and testing.

See [`runtime-clean-architecture.md`](runtime-clean-architecture.md) for dependency direction, package ownership, compatibility rules, and the source-file budget.

See [`knowledge-graph-plan.md`](knowledge-graph-plan.md) for the current persistent code knowledge graph implementation, REPL data flow, GSD/automation integration, and remaining roadmap.

| Sub-module | Purpose |
|---|---|
| `conversation.go` / `turn_runner.go` | Runtime facade plus the main loop: model request → stream events → tool round → iteration |
| `provider_stream.go` / `assistant_stream.go` | Provider retry/watchdog behavior and deterministic stream assembly |
| `tool_execution.go` / `tool_executor_*.go` | Per-turn policy/order plus focused built-in tool adapters |
| `runtime/ports/` | Provider and tool contracts consumed by the application layer |
| `permissions.go` / `permission_enforcer.go` | Permission policy engine: `readOnly` → `workspaceWrite` → `dangerFullAccess` escalation model |
| `sandbox.go` + `internal/tools/sandbox.go` | Resolves sandbox capability/status and builds Linux namespace launchers used by bash execution and `tastecode sandbox` |
| `compact.go` / `summary_compression.go` | Auto-compaction when token count exceeds threshold; LLM-driven summary compression |
| `prompt_builder.go` | Builds system prompts with workspace context (CLAUDE.md, git status, diff) |
| `mcp*.go` | MCP tool bridging — routes tool calls to external MCP servers |
| `plugin*.go` | Plugin tool registration and execution |
| `knowledge_graph_tools.go` | Runtime adapters for local code graph indexing, search, impact analysis, review context, export, and MCP manifest tools |
| `modelrouting_tools.go` / `internal/modelrouting/` | Runtime-facing routing tools plus the independent model registry, responsibility profiles, and fallback selection domain |
| `video_tool.go` / `macos_tools.go` / `browser_tool_executor.go` | Specialized local workflow tools for video planning/reframing, macOS automation, and browser control |
| `automation*.go` / `autonomous.go` | Roadmap-driven automation and autonomous cowork-team execution |
| `worker_*.go` / `handler_worker.go` | Worker state, detection, and lifecycle management |
| `agent_runner*.go` | Sub-agent orchestration, events, and route selection |
| `team_status.go` / `lane_completion.go` | Team-based multi-agent lane management |
| `cron*.go` / `remote/proxy.go` | Cron scheduling and remote webhook triggers |
| `telemetry.go` / `internal/telemetry/` | Runtime-aware session tracing plus independent event contracts and memory/JSONL sinks |
| `tool_error_diagnostics.go` / `internal/diagnostics/toolerrors/` | Runtime compatibility shim plus failed-tool events, grouping, notifications, and reports |
| `sqlite_store.go` / `internal/runtimestore/` | Runtime compatibility shim plus SQLite/Badger values and UI-error infrastructure |
| `git_workflow.go` / `branch_lock.go` | Git integration (branch locking, stale branch detection) |

#### Go runtime internals

The Go runtime root is the turn application layer and compatibility facade. It coordinates tools, permissions, orchestration, and recovery, while independent contracts and transport-neutral models live in focused packages such as `runtime/ports`, `modelrouting`, and `teammonitor`. Concrete adapters are assembled by `internal/tastecodeapp` so CLI, TUI, runtime API, and one-shot prompts exercise the same path.

**`ConversationRuntime` state and construction**
- Composition adapters use `runtime.NewWithDependencies(...)` to inject the session, provider, tool executor, workspace, and operational logger. Legacy `runtime.New(sess, provider, opts...)` preserves cwd/default-executor/default-logger behavior.
- Functional options include `WithPermissionPolicy`, `WithAllowedTools`, `WithPluginTools`, `WithHookRunner`, `WithParallelismConfig`, `WithSessionTracer`, and `WithToolErrorDiagnostics`.
- Holds the active `session.Session`, a `runtime/ports.Provider`, `ToolExecutor`, `OperationalLogger`, permission policy/prompters, prompt context, model generation options, plugin/runtime tool providers, hooks, parallelism settings, usage tracker, telemetry tracer, diagnostics recorder, and a cached API tool-definition list.
- Protects mutable runtime settings with a mutex. Inbound adapters serialize calls for a shared session so message/tool ordering remains valid.
- Keeps provider-facing tool definitions separate from execution. The model sees a filtered/cached manifest; actual execution still goes through the executor, permission enforcer, hooks, sandbox validation, and diagnostics path.

**Turn execution flow**
- `RunTurn(ctx, userInput, opts...)` appends user input, builds provider messages from the repaired session history, refreshes prompt context when needed, and estimates input tokens before each model call.
- Before sending a request it can trigger auto-compaction based on `TASTECODE_AUTO_COMPACT_INPUT_TOKENS` or the configured threshold. Compaction summarizes older transcript ranges, emits a continuation preamble, and preserves tool-pair validity for provider replay.
- Streaming provider events are normalized into `types.AssistantEvent` values. Text deltas are forwarded to frontends immediately; tool-use blocks are accumulated, executed, appended as tool-result messages, and fed into the next model iteration.
- Iteration continues until the assistant stops requesting tools or the configured max-iteration guard is reached. Tool failures are intentionally returned to the model as error tool results rather than hidden exceptions, enabling same-turn correction.
- Token usage is tracked at both turn and cumulative-session levels; optional JSONL telemetry records model calls, tool calls, timing, and usage.

**Tool registry and execution**
- `GlobalToolRegistry` merges built-in MVP tools, runtime-registered tools, and plugin tools. It validates name conflicts, normalizes aliases such as `read` → `read_file`, and applies `--allowedTools` filtering before constructing the API tool list.
- `StaticToolExecutor` is the default runtime executor. It performs permission checks, contextual authorization, pre/post hook execution, built-in dispatch, plugin/MCP/runtime-tool dispatch, output capture, and failure normalization.
- Built-ins are thin runtime adapters over focused packages: file operations stay size/binary-aware; shell execution delegates to sandbox-aware command runners; LSP/MCP/plugin/browser/macOS/video/voice/knowledge-graph/model-routing/team/worker tools are routed through dedicated handlers.
- `SubagentToolExecutor` provides a restricted execution surface for spawned agents so child lanes do not inherit the full parent tool surface by accident.
- Failed executions pass through `ToolErrorDiagnostics`, which fingerprints normalized errors, groups repeated failures, writes doctor artifacts, and keeps the main conversation loop best-effort even if diagnostics writing fails.

**Permissions, sandboxing, and hooks**
- Permission mode (`readOnly`, `workspaceWrite`, `dangerFullAccess`) is a coarse policy gate; contextual authorization then examines the specific tool input and may ask a `PermissionPrompter` for approval.
- The sandbox layer is separate from permission approval. A bash call may be allowed by policy but still run with namespace restrictions, network isolation, and workspace/allow-list filesystem mounts depending on resolved sandbox status.
- Hooks run around tool calls and can observe or abort execution. The runtime shares a hook abort signal across a turn so long-running pre/post hooks can be stopped cleanly.

**Long-running orchestration inside the runtime**
- Agent/team/worker APIs live in the runtime because they need the same tool, permission, git, telemetry, and session semantics as ordinary turns.
- Worker boot handling tracks trust gates, terminal observations, ready handshakes, prompt delivery, prompt replay after misdelivery, restarts, termination, and provider-degraded completion classification.
- Team and lane code records lifecycle events (`started`, `green`, `merge_ready`, blockers), branch-lock intent, stale-base checks, and derived completion state for multi-agent work.
- Team orchestration reports terminal transitions through both the durable work ledger and live monitor publishers. Failures publish summary and failed events; unrecovered-lane skips publish summary updates. This keeps Flutter/live team monitors, CLI status, and persisted orchestration state consistent even when a workflow phase fails before merge or report synthesis.
- Cron/task registries provide process-local scheduling and background task metadata, with durable status mirrored through `internal/registry` where appropriate.

**Recovery and diagnostics**
- Empty provider streams are retried; known failure scenarios are classified into recovery recipes; compaction runs health probes to ensure the executor remains usable after transcript rewrites.
- Session replay is conservative: malformed JSONL and invalid tool-use/tool-result pairings are repaired before provider submission to avoid poisoning subsequent API calls.
- Runtime diagnostics deliberately feed both UI surfaces and CLI doctor flows. The same stored failure artifacts can be inspected from `tastecode doctor`, `/doctor`, or Flutter app error reporting.

### `internal/cli/` — CLI Parsing & Display
- `ParseArgs()` parses command-line arguments into typed action structs (`*Repl`, `*Web`, `*Prompt`, `*Status`, `*DumpManifests`, `*BootstrapPlan`, `*Agents`, `*Mcp`, `*Skills`, `*Auth`, etc.).
- `RenderHelp()` / `RenderHelpTopic()` generate command and topic help.
- Output format support: plain text and JSON (`--output-format json`).
- Shared frontend flags cover model selection, permission mode, allowed tools, base commit, reasoning effort, broad-CWD allowance, and theme.

### `internal/commands/` — Slash Command System
- **Command registry** pattern with spec-based command definitions.
- Commands: `/help`, `/session`, `/compact`, `/resume`, `/fork`, `/undo`, `/retry`, `/spec`, `/doctor`, etc.
- Each command has a `Spec` (name, description, arguments) and an `Execute` handler.
- Spec commands (`/spec`) allow runtime modification of tool specifications.
- `/doctor` mirrors CLI diagnostics inside the REPL: it renders local checks, scans all configured diagnostic roots for stored tool-error sessions, opens the active warning session when one exists, and supports `/doctor --fix <session-id>` or `/doctor --fix all` for guided repair workflows.

### `internal/tui/` — Terminal UI (BubbleTea)
Built on the BubbleTea TUI framework:
| Component | Purpose |
|---|---|
| `bubble_repl.go` | Main REPL program: state machine for input, streaming output, and tool blocks |
| `streaming_renderer.go` | Real-time text rendering as LLM streams tokens |
| `tool_block.go` | Visual representation of tool calls (running → result/error) |
| `status_bar.go` | Bottom status bar showing model, session ID, context window usage |
| `session_picker.go` | Interactive session selection list |
| `diff_viewer.go` | File diff viewer for code changes |
| `pager.go` | Scrollable text pager |
| `theme.go` | Theme system (color schemes) |

### `internal/webui/` — Runtime API for Flutter Clients
- Exposes the same interactive runtime used by the BubbleTea REPL through an HTTP server (`webui.Serve`).
- Serves JSON, SSE, and WebSocket APIs for session metadata, chat turns, pending user/permission questions, file tree browsing, diff views, chat history, session listing, lightweight terminal sessions, todo state, runtime settings, plugin management, provider/model switching, runtime authentication, gateway status, and remote-access management.
- Consumes `config.WebUIConfig` for host/port selection, read-header timeout, file-tree depth limits, and chat-history limits. CLI flags override host/port for the current process; persisted settings provide defaults for later launches.
- Supports `GET/POST /api/settings` to read/update runtime API settings in workspace settings, `GET /api/todos` to expose the local todo store, and `GET /api/plugins` plus `POST /api/plugins/{id}/enabled` to inspect and persist plugin enablement.
- Mounts runtime auth routes (`/api/auth/providers`, `/api/auth/me`, `/api/auth/logout`, `/api/auth/tailscale/login`, `/api/auth/google/exchange`, `/api/auth/clerk/exchange`, `/api/auth/dev/login`, `/api/auth/admin/login`) and accepts either a mobile pairing bearer token or a gateway runtime session token for protected remote/public requests. Tokens are validated by `gateway.AuthService` and are intentionally separate from provider API keys. Google OAuth login is opt-in: set `TASTECODE_GOOGLE_AUTH=1` and `TASTECODE_GOOGLE_CLIENT_ID=<google-web-client-id>` on the `tastecode web` host, and the same client ID as `--dart-define=TASTECODE_GOOGLE_SERVER_CLIENT_ID` on the desktop client so `google_sign_in` issues a verifiable `id_token`.
- Exposes remote-access control/status routes for pairing, public URLs, gateway project status, and Tailscale status/devices/users/keys/policy/settings while keeping pairing/auth/bootstrap endpoints reachable before authorization. When a tailnet listener is configured, the server starts a second tailnet-only runtime API listener with pairing auth required by default.
- Re-discovers configured plugins for management views and writes enablement changes to settings; already-loaded runtime tool registrations are intentionally refreshed on the next runtime restart.
- Serializes turn execution with a mutex so Flutter submissions reuse the same runtime/session safely.
- Supports local CORS headers for Flutter web and an optional `--open` flow to launch the API health endpoint in the default browser.

### `clients/flutter/tastecode_ui/` — Desktop/Mobile Client Shell
- A Flutter client provides a richer local/mobile UI, including chat, project/runtime status panels, workspace browsing, settings, plugin management, provider selection, server/remote access control, runtime auth, and desktop/macOS packaging.
- The client is intentionally thin: it communicates with the Go `internal/webui` HTTP API instead of embedding a separate conversation engine.
- The Flutter package is organized as a Dart part-library rooted at `lib/src/tastecode_ui.dart`. Large UI surfaces are split into focused `src/app`, `src/components`, and `src/data` parts while sharing private styling constants, model helpers, and panel glue through the root library.
- The empty-chat landing now uses the shared new-chat welcome banner across UI modes; GSD and AutoByTaste capabilities remain available through commands/tools and side panels rather than replacing the central composer landing.
- Project management keeps sidebar chat history scoped to the active workspace. Archived history IDs are filtered locally so late panel refreshes do not reinsert archived chats, untouched "New chat" placeholders are hidden from project history, and active/running local chats remain authoritative over matching saved fork snapshots to avoid duplicate sidebar rows while turns are still streaming.
- The right sidebar is a typed client boundary over runtime/plugin metadata. `components/review_panel.dart` owns generic panel orchestration, mode selection, and plugin tab binding; `components/plugin_sidebar_panel.dart` owns plugin-specific compact dashboard rendering (`PluginSidebarHeader`, `PluginWorkflowPanel`, primary actions, and collapsible `Inputs`, `Status`, and `Advanced` sections). Plugin actions still flow through `PluginRightSidebarTabItem`/`PluginRightSidebarActionItem` metadata and prompt generation, so this layout does not introduce a new Go plugin manifest/API contract.
- Chat input accepts text plus temporary attachments. Picked/dropped files and images are copied into an app-owned temp upload directory; prompts expose only those temporary paths to the assistant and never the user's original source path. Temporary uploads are deleted after processing, when removed from queued input, and on client disposal.
- Runtime parity tests in the Flutter tree validate the JSON models used by the app against the Go runtime API shapes (settings, todos, plugins, runtime/session metadata, provider choices, runtime auth, gateway status, Tailscale metadata) and UI-side helpers for tool previews, ANSI-aware terminal-style tool result presentation, attachment prompt composition, temporary upload cleanup, archive/filter/merge behavior, status rendering, and plugin right-sidebar dashboard structure.
- Release automation includes `make build-flutter-macos` for the Flutter release bundle and `make build-flutter-macos-dmg` for the script-driven macOS DMG packaging path.

### `internal/tools/` — Built-in Tool Implementations
Actual implementations of the core tools exposed to the LLM:
| Tool | Purpose |
|---|---|
| `bash.go` | Shell command execution with validation and sandboxing |
| `file_ops.go` | Read, write, edit files in workspace |
| `lsp.go` | Language Server Protocol queries (diagnostics, symbols, definitions) |
| `web_fetch.go` / `web_search.go` | Web page fetching and search |
| `agent.go` | Sub-agent spawning |
| `task_manager.go` | Background task management |
| `notebook/notebook_edit.go` | Jupyter notebook editing |
| `pdf_extract.go` | PDF text extraction |
| runtime tool adapters | Higher-level built-ins for video workflows, macOS automation, browser control, knowledge graph queries, model routing diagnostics, task/team workers, and structured planning helpers |

Shell command execution returns structured stdout/stderr/exit metadata. Non-zero bash and PowerShell exits are surfaced as tool errors with the original output preserved, so the next assistant iteration can diagnose the failure and retry a corrected tool call instead of treating the command as a successful result.

### `internal/knowledgegraph/` — Local Code Knowledge Graph
- Builds a persistent workspace index under `.tastecode/graph` with SQLite as the primary store plus JSON compatibility exports.
- Parses Go source with the standard library and lightweight parsers for additional file types, recording files, packages, symbols, imports, calls, tests, and ownership-style relationships.
- Runtime tools expose graph operations such as status/update/build, symbol/file search, relationship queries, impact analysis, review context generation, architecture summaries, export, multi-root search, MCP manifests, and optional local/compatible embeddings for semantic search.
- GSD and automation workflows use this package to seed codebase context and keep architecture/review tasks bounded.

### `internal/modelrouting/` — Model Registry and Routing
- Maintains model entries, provider metadata, capability tags, responsibility profiles, privacy hints, and fallback chains.
- Chooses model/provider routes for agent lanes and tool-using responsibilities, with preview/status tools for diagnostics.
- Keeps routing policy separate from API request conversion so `internal/api` remains focused on provider protocol details.

### `internal/skills/` and `plugins/*` — Bundled Workflow Surfaces
- `internal/skills` loads local skill definitions and instructions for the `skill` tool.
- Bundled plugins are packaged as self-contained directories under `go/plugins/*` with a manifest, assets, optional local tool binary in `bin/`, optional install script, and optional plugin-declared MCP servers. The manifest is the host contract; Go implementations and generated command shims are packaging details.
- `plugins/gsd` provides planning, roadmap, discovery, codebase mapping, website-copy, debug, and autonomous execution assets. Its local manifest tool now runs `./bin/gsd-tool`, and the plugin also declares a `gsd-mcp` stdio MCP server (`./bin/tastecode-gsd-mcp`) with content-length framing and smoke tests for status/list/search/load/run.
- `plugins/AutoByTaste` provides bundled AutoByTaste skills and the Plugin MCP Builder workflow. Its local manifest tool now runs `./bin/AutoByTaste-tool`; the Go builder analyzes candidate MCP repositories, emits redacted provider reports, generates plugin bundles, validates static/live acceptance layers, and writes setup/status helper bundles that declare native MCP providers rather than duplicating provider tools locally.
- `plugins/voice` provides voice workflow assets. Its local manifest tool runs `./bin/voice-tool`, and it declares a `voice-mcp` stdio MCP server (`./bin/tastecode-voice-mcp`) with list/search/load/plan/status tools.
- `plugins/officeskills` exposes document, spreadsheet, presentation, Gmail, and inbox-triage skill assets through an Office Skills MCP server with content-length stdio framing; its status payload reports server/command/tool metadata and its run payload includes a prompt field suitable for direct task composition.
- `plugins/video` provides short-form video planning plus local demo/reframe workflows; the runtime also exposes a built-in `video` tool surface for these flows.

### `internal/mcp/` — MCP (Model Context Protocol) Integration
- **Server manager** (`McpServerManager`) manages multiple MCP servers.
- Supports **stdio** transport (process-based) and **HTTP/SSE** transport.
- `StdioManager` handles lifecycle of stdio subprocesses with health checks and restart logic.
- `ToolBridge` maps MCP tools into the runtime's tool registry so they can be called like built-in tools, while runtime-side permission and sandbox policy still govern execution where applicable.
- OAuth support for remote servers (`oauth/oauth.go`).

### `internal/gateway/` — Project Gateway, Runtime Auth, And Durable Local Control Plane
- Provides project-scoped APIs and a runtime bridge under `/api/gateway/...`, with bearer-token protection for gateway clients and audit logging for sensitive operations. `internal/webui` mounts these routes beside the local runtime API so Flutter can manage local and remote access without bypassing the runtime boundary.
- Owns pairing and runtime authentication through `AuthService`: owner bootstrap, short-lived pairing codes, paired-device credentials, external identity upsert, runtime user/identity records, `tcsess_` session tokens, session validation, logout, and revocation.
- Supports auth provider identities for Tailscale, Google, Apple, GitHub, pairing, and development flows. Current web UI endpoints expose provider discovery, current-user state, Tailscale login, development login, and logout.
- Persists gateway and auth state through the repository interface. `SQLiteRepository` manages schema-created tables for owner/devices/projects/workers/gateway sessions/audit/AutoByTaste project state plus `runtime_users`, `runtime_identities`, and `runtime_auth_sessions`.
- Keeps project trust/sandbox/worker state, AutoByTaste project state, and runtime auth records out of chat transcripts while still making them available to Flutter and gateway clients.

### `internal/plugin/` — Plugin System
- `PluginManager` discovers, loads, and manages plugins from `.tastecode/plugins/`, bundled roots, external directories, install roots, or a registry.
- Plugins expose **tools** (similar to MCP but local) with manifest-based definitions.
- Supports lifecycle hooks (`init`) and permission requirements.
- Discovery returns both registered plugins and load failures, allowing management surfaces to show inactive, failed, and disabled plugins without coupling UI code to runtime tool execution.

### `internal/lsp/` — Language Server Protocol Client
- Thin LSP client that communicates with language servers over stdio.
- Provides code intelligence: diagnostics, hover, go-to-definition, references, symbol search.

### `internal/prompt/` — Prompt Builder
- Builds system prompts by combining the user's custom prompt with workspace context:
  - CLAUDE.md content
  - Git status and diff
  - Recent commits and branch info

### `internal/git/` — Git Integration
- Branch locking, stale branch detection, git context extraction.

### `internal/logger/` — Logging Infrastructure
- Structured JSON logging with per-session log files.
- Supports trace-level telemetry output to separate trace files.

### `internal/tracing/` / `internal/telemetry/` — Telemetry
- OpenTelemetry-compatible tracing via the logger's trace sink (JSONL).
- Owns telemetry event contracts plus memory and JSONL sink adapters.
- Runtime `SessionTracer` tracks token usage, tool execution times, and API call latency through the sink port.

---

## 3. Request → Response Lifecycle

The core loop lives in `ConversationRuntime.RunTurn()`:

```
┌──────────────┐     ┌──────────────┐     ┌──────────────┐     ┌──────────────┐
│   User Input  │────▶│  Build Prompt │────▶│  API Request  │────▶│  Stream Events│
└──────────────┘     └──────────────┘     └──────────────┘     └──────────────┘
                                                                   │
                                                  ┌────────────────▼────────────────┐
                                                  │                                 │
                                            text_delta                              tool_use
                                                  │                                 │
                                                  ▼                                 ▼
                                           Emit to TUI                     ┌───────────────┐
                                                           ┌──────────────▶│ Permission    │
                                                           │               │ Check         │
                                                           │               └───────┬───────┘
                                                           │                       │
                                                           ▼                allowed?  yes
                                                  Emit to TUI              ┌────────▼────────┐
                                                                           │ Execute Tool    │
                                                                           │ + run hooks     │
                                                                           └────────┬────────┘
                                                                                    │
                                                          ┌─────────────────────────▼───────────────────────┐
                                                          │                     Collect tool results                    │
                                                          └─────────────────────────┬───────────────────────┘
                                                                                    │
                                                   ┌────────────────────────────────▼───────────────────────────────┐
                                                   │                        Check iterations < maxIterations         │
                                                   └───────────────────────────────┬───────────────────────────────┘
                                                                                   │
                                                            yes ◄───────────── more_tool_calls?
```

**Step by step:**
1. **User Input**: The TUI, runtime API, prompt command, or Flutter client captures user text and passes it to `RunTurn(ctx, input)`. Flutter attachment prompts include only temporary upload paths.
2. **Build Prompt**: System prompt is constructed from config + workspace context (CLAUDE.md, git status). Conversation history is assembled from the session's message list.
3. **Provider Request**: Messages are sent through the configured `runtime/ports.Provider`, which returns a channel of stream events.
4. **Stream Events**: Each event is handled:
   - `text_delta`: Emitted to TUI for live rendering, accumulated into assistant message text.
   - `tool_use`: Permission check → tool execution (via `ToolExecutor.Execute()`) → tool result appended as a message.
   - `usage`: Token usage tracked cumulatively.
   - `message_delta` / `stop_reason`: Turn completion signal.
5. **Tool result feedback**: Tool errors are preserved as `is_error` tool results. Bash and PowerShell non-zero exits include stdout, stderr, return-code interpretation, and an instruction for the assistant to diagnose and retry where possible.
6. **Iteration**: If the LLM requests more tool calls, or needs to repair a failed call, steps 3–5 repeat (up to max iterations).
7. **Auto-Compaction**: Before each API request, if input tokens exceed the threshold, the conversation is compacted by summarizing early messages via an LLM call.
8. **Turn Complete**: Final assistant text and tool results are returned as a `TurnSummary`.

---

## 4. Key Design Patterns

### Option Pattern (Functional Options)
`ConversationRuntime` uses the functional options pattern for configuration:
```go
rt := New(session, client,
    WithPermissionPolicy(policy),
    WithMaxIterations(100),
    WithToolExecutor(executor),
    WithPluginTools(pluginTools),
    WithLogger(monitor),
)
```
This allows flexible, readable construction without constructor bloat.

### Dependency Injection via Interfaces
Core interfaces enable testability:
```go
type ToolExecutor interface {
    Execute(ctx context.Context, toolName string, input string) (string, error)
}
type PermissionPolicy interface {
    Check(toolName string) (allowed bool, reason string)
}
```
The runtime depends on abstractions; concrete implementations are injected from `cmd/tastecode/main.go`.

### Command Registry Pattern
Slash commands use a registry with spec-based definitions:
```go
type CommandSpec struct {
    Name        string
    Description string
    Arguments   []ArgumentSpec
}
```
The registry maps command names to handlers and provides help generation from specs.

### Stream Event Dispatcher
LLM responses are streamed as typed events (`AssistantEvent`) rather than raw strings, enabling the TUI to render different event types (text, tool calls, results) differently.

---

## 5. Permission System

Three-tier permission model with escalation:

| Mode | Tools Allowed |
|---|---|
| `readOnly` | Read-only operations: `read_file`, `glob_search`, `grep_search`, `lsp` queries, web search/fetch |
| `workspaceWrite` (default) | Everything in readOnly + file writes/edits within the workspace, git operations |
| `dangerFullAccess` | Everything in workspaceWrite + unrestricted bash execution (no sandbox restrictions) |

Permission checks occur at two levels:
1. **Pre-check** (`PermissionPolicy.Check()`): Quick allow/deny based on tool name and mode.
2. **Contextual authorization** (`AuthorizeWithContext()`): Considers the specific input, permission context, and can prompt the user for approval via `PermissionPrompter`.

Sandboxing is adjacent to, not a replacement for, permissions:
- Permission mode decides whether a tool may run.
- Sandbox config/status decides how shell commands are isolated when they run.
- `tastecode sandbox` now reports the resolved runtime sandbox status from the same `internal/tools` implementation used by bash execution, including namespace support, network isolation, filesystem mode, allowed mounts, container markers, and fallback reasons.
- Supported sandbox config keys accept both JSON naming styles used across the CLI and UI (`namespace_restrictions`/`namespaceRestrictions`, `network_isolation`/`networkIsolation`, `filesystem_mode`/`filesystemMode`, `allowed_mounts`/`allowedMounts`).

---

## 6. Auto-Compaction System

When conversation length approaches the model's context window limit:

1. **Threshold detection**: Before each API request, estimated token count is compared against the compaction threshold (default: 100,000 input tokens).
2. **Summary compression**: Early messages are summarized by an LLM call, preserving key information while reducing token usage.
3. **Session repair**: Malformed or corrupted sessions can be repaired using recovery recipes (`recovery/recipes.go`).
4. **Eviction policy**: Configurable policies determine which messages to summarize first (oldest-first is default).

---

## 7. MCP Integration Architecture

```
┌──────────────┐     ┌──────────────────┐     ┌─────────────────┐
│ Conversation │────▶│ McpToolBridge    │────▶│ McpServerManager│
│   Runtime    │     │ (routes tool_use  │     │                 │
│              │◀────│ to MCP servers)   │◀────│ StdioManager    │──▶ subprocess
└──────────────┘     └──────────────────┘     │ HTTP/SSE Client │──▶ remote server
                                              └─────────────────┘
```

1. **Discovery**: At startup, MCP servers are configured from `.tastecode/settings.json`.
2. **Initialization**: Each server is initialized (stdio subprocess spawned or SSE connection established).
3. **Tool listing**: Available tools are enumerated and registered with the runtime's tool executor.
4. **Execution**: When the LLM calls an MCP tool, `McpToolBridge` routes the call to the appropriate server.
5. **Lifecycle**: Servers are health-checked periodically; stdio subprocesses can be restarted on failure.

---

## 8. Plugin System Architecture

Plugins extend the runtime with custom tools:

```
┌──────────────┐     ┌───────────────┐     ┌─────────────────┐
│ PluginManager │────▶│ RegisteredPlugin│──▶│ PluginTool      │
│ (discover,    │     │ (manifest +    │     │ (execute via    │
│  load)        │     │  lifecycle)   │◀────│  subprocess)    │
└──────────────┘     └───────────────┘     └─────────────────┘
```

- **Discovery**: Plugins are found in `.tastecode/plugins/`, external directories, or a plugin registry.
- **Loading**: Each plugin has a `manifest.json` defining its tools, permissions, and lifecycle hooks.
- **Execution**: Plugin tools execute as subprocesses with JSON input/output (similar to MCP stdio).

---

## 9. Session Management Architecture

```
┌───────────────┐     ┌──────────────┐     ┌─────────────────┐
│ SessionStore   │────▶│ Session      │────▶│ SessionHandle   │
│ (create, load, │     │ (messages,   │     │ (path on disk,  │
│  fork)         │     │  metadata)   │◀────│  autosave path) │
└───────────────┘     └──────────────┘     └─────────────────┘
       │                                              │
       ▼                                              ▼
  .tastecode/sessions/*.jsonl          (one JSONL file per session)
```

- **Autosave**: Each turn's messages are persisted to the JSONL file.
- **Forking**: Creates a new session that shares the parent's message history up to the fork point.
- **Resuming**: A saved session can be loaded and continued from any point.

---

## 10. TUI Architecture (BubbleTea)

The TUI follows BubbleTea's Elm-inspired model-view-update pattern:

```
┌─────────────────────────────┐
│      BubbleREPL Program     │
│                             │
│  ┌───────────────────────┐  │
│  │  Gradient Header      │  │  Model + provider info
│  ├───────────────────────┤  │
│  │  Conversation View    │  │  User messages, assistant text,
│  │                       │  │  tool blocks (running/results)
│  │  ┌─────────────────┐  │  │
│  │  │ Thinking Line   │  │  │  Animated while LLM is thinking
│  │  ├─────────────────┤  │  │
│  │  │ Streaming Text  │  │  │  Real-time token rendering
│  │  ├─────────────────┤  │  │
│  │  │ Tool Block      │  │  │  [tool: bash] → running → result
│  │  └─────────────────┘  │  │
│  ├───────────────────────┤  │
│  │  Input Area           │  │  User input with slash command hints
│  ├───────────────────────┤  │
│  │  Status Bar           │  │  Model, session ID, context window
│  └───────────────────────┘  │
└─────────────────────────────┘
```

- **Emit pattern**: The runtime streams events to the TUI via a callback function (`BubbleREPLEmit`), which posts BubbleTea messages.
- **Streaming renderer**: Renders text deltas in real-time as they arrive from the LLM.
- **Tool blocks**: Visual state machine for tool calls (running → result/error) with expandable/collapsible output. Terminal-producing tools are displayed in a cleaned, ANSI-aware terminal style so stdout/stderr/error metadata remains readable without duplicating raw protocol payloads.

---

## 11. Cross-Cutting Concerns

### Logging
Structured JSON logging via `internal/logger`. Each session gets its own log file under `.tastecode/logs/`. The logger is injected into the runtime and can be scoped per-session.

### Telemetry
Optional JSONL trace files are written alongside logs, capturing API calls, tool execution timing, and token usage. Enabled by setting `TASTECODE_LOG_LEVEL=trace` or similar environment variables.

### Error Recovery
- **Stream retries**: Empty streams from the API are retried up to 10 times.
- **Tool-call repair loop**: Failed tool executions are sent back to the provider as error tool results with actionable failure context, allowing the assistant to correct commands or tool inputs in the same turn.
- **Tool-error diagnostics**: Failed tool executions are also recorded best-effort to diagnostic artifacts (`events.jsonl`, grouped `issues.json`, `notifications.jsonl`, and `BUG_REPORT.md`). The recorder fingerprints normalized errors, groups repeats, emits a threshold notification on the third repeat, and intentionally keeps the Markdown bug report concise by omitting raw inputs/outputs unless an operator opens the raw events file.
- **Session repair**: Malformed JSONL entries are repaired before replay; invalid tool-pair ordering is removed and legacy tool-result roles are normalized.
- **MCP restarts**: Stdio subprocesses that crash are automatically restarted.

### Doctor Diagnostics and Stored Failure Artifacts
- Runtime tool failures are written through `runtime.NewToolErrorDiagnosticsRecorder`, injected via `WithToolErrorDiagnostics` in CLI/TUI flows and used by Flutter app-error capture.
- Default REPL diagnostics live in the user-level doctor store (`~/.tastecode/doctor/<session-id>/`). Workspace/UI diagnostics can live under `<workspace>/.tastecode/diagnostics/<session-id>/`, with legacy workspace doctor artifacts under `<workspace>/.tastecode/doctor/<session-id>/` still scanned.
- Both `tastecode doctor` and `/doctor` deduplicate sessions across those roots, prefer the newest issue file for duplicate session IDs, and expose all roots in text/JSON output so operators know where artifacts were found.
- `BUG_REPORT.md` is generated or refreshed when failures are recorded and when doctor views inspect a session. It includes session metadata, grouped issue counts, artifact paths, and a Go runtime cost snapshot (version, OS/arch, CPU count, goroutines, heap, reserved memory, GC count).
- Doctor local checks include `go-runtime-cost`, warning when reserved memory exceeds 1 GiB or goroutines exceed 1000.
- Doctor fix flows use `fix_status.json` beside the diagnostics artifacts to track auto-fix status for single-session or all-session approvals.

---

## 12. Configuration Cascade

Configuration is loaded from multiple sources with priority (highest to lowest):

1. **CLI flags** — command-line arguments override everything.
2. **Workspace config** — `.tastecode/settings.json` and `.tastecode.json` in the working directory.
3. **Home config** — `~/.tastecode/settings.json` for user-wide defaults.
4. **Environment variables** — `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, etc.
5. **Built-in defaults** — hardcoded fallbacks (model, temperature, max tokens).

The `config.Manager` type orchestrates this cascade and merges configurations at each level. Feature configuration is normalized after merge; for example, `webUI` defaults to `127.0.0.1:8765`, a 15s read-header timeout, file-tree depth 2/max 5, and an 80-session chat-history limit unless overridden. Runtime settings mutations from the local UI are written back as focused updates to `.tastecode/settings.json`.

---

## 13. CLI Sub-Commands Reference

| Command | Description |
|---|---|
| `repl [flags]` | Start interactive REPL (main entry point) |
| `web [flags]` | Start the local runtime API used by Flutter clients; may also expose protected public/tailnet access depending on settings |
| `prompt "text"` | Send a single prompt and exit (non-interactive) |
| `status` | Show current model, provider, permission mode, and runtime status |
| `doctor [session-id]` | Run diagnostics, list/inspect stored tool-error sessions, and generate `BUG_REPORT.md` |
| `doctor --fix [session-id|all]` | Start a doctor auto-fix workflow for one session or all sessions with approval |
| `init` | Initialize `.tastecode/` directory with default config |
| `resume-session <id>` | Resume a saved session |
| `export <session> [path]` | Export session to Markdown or text |
| `state` | Show worker state from `.tastecode/worker-state.json` |
| `chat` | Simple non-TUI chat mode (legacy) |
| `sandbox` | Show resolved sandbox status and fallback reasons |
| `acp` | Show ACP/Zed integration status and point to the acpx client surface |
| `acpx` | Run or diagnose the openclaw/acpx headless ACP client (`doctor`, `repl`, `install-skill`, passthrough) |
| `help [topic]` | Display help information |

---

## 14. Testing Strategy

Tests follow the Go convention of `*_test.go` files co-located with source:
- **Unit tests**: Individual functions and types (e.g., `types/message_test.go`, `config/config_test.go`).
- **Integration tests**: Slash command execution, session management, MCP server lifecycle.
- **Helper fixtures**: Shared test helpers in `tools/test_helpers_test.go`.

The dependency-injected design makes it easy to mock interfaces (`ToolExecutor`, `PermissionPolicy`) for isolated testing.

Current full-suite verification command:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./...
```

Flutter UI runtime-model and helper coverage is maintained separately:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

---

## 15. Future Considerations (Migrated from Rust)

This Go codebase is a migration from the original Rust implementation. Remaining work tracked in `docs/rust-to-go-remaining-migration-plan.md` includes:
- Full remote MCP transport support (SSE, WebSocket) with OAuth flows.
- SDK-based MCP server registration.
- Managed proxy server support.
- Native ACP server support beyond the current `tastecode acpx` client passthrough.

---

## 16. Directory Map Summary

```
go/
├── cmd/tastecode/            # CLI entry point + dispatch hub
├── internal/
│   ├── acpx/                 # ACPX headless client wrapper and diagnostics
│   ├── api/                  # LLM API client (Anthropic, OpenAI compat)
│   ├── cli/                  # Argument parsing & help rendering
│   ├── commands/             # Slash command registry & specs
│   ├── compact/              # Compaction threshold engine
│   ├── config/               # Configuration loading & validation
│   ├── cron/                 # Cron scheduling (registry)
│   ├── git/                  # Git integration utilities
│   ├── knowledgegraph/       # Persistent workspace code graph + embeddings
│   ├── logger/               # Structured JSON logging
│   ├── lsp/                  # Language Server Protocol client
│   ├── mcp/                  # Model Context Protocol integration
│   ├── modelrouting/         # Model registry, responsibility routing, fallbacks
│   ├── oauth/                # OAuth authentication for remote MCP
│   ├── plugin/               # Plugin manager & tool system
│   ├── plugins/              # Plugin interface definitions (legacy)
│   ├── policy/               # Permission policy engine
│   ├── prompt/               # System prompt builder with context
│   ├── recovery/             # Session repair recipes
│   ├── registry/             # Task/team/cron registries
│   ├── remote/               # Remote proxy & session context
│   ├── runtime/              # Core conversation engine and application facade
│   ├── session/              # Session persistence (JSONL)
│   ├── telemetry/            # Telemetry collector
│   ├── tools/                # Built-in tool implementations
│   ├── tracing/              # OpenTelemetry-style tracing
│   ├── tui/                  # BubbleTea terminal UI
│   ├── webui/                # Browser UI server and local web app
│   └── types/                # Shared domain types
├── go.mod                    # Module definition
└── go.sum                    # Dependency checksums
```
