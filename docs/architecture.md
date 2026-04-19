# TasteCode Architecture

A Rust-based AI coding assistant CLI that orchestrates LLM conversations, executes tools, manages MCP servers, and automates Git workflows — all within a permission-controlled runtime.

---

## Table of Contents

- [Overview](#overview)
- [High-Level Architecture](#high-level-architecture)
- [Crate Dependency Graph](#crate-dependency-graph)
- [Core Concepts](#core-concepts)
  - [Sessions](#sessions)
  - [Lanes](#lanes)
  - [Turns & The Conversation Loop](#turns--the-conversation-loop)
  - [Tools](#tools)
  - [MCP Servers](#mcp-servers)
- [Crate Reference](#crate-reference)
  - [`rusty-claude-cli`](#rusty-claude-cli) — CLI & TUI Frontend
  - [`runtime`](#runtime) — Core Runtime Engine
  - [`api`](#api) — LLM Provider Abstraction
  - [`commands`](#commands) — Slash Commands
  - [`tools`](#tools) — Utility Tools
  - [`plugins`](#plugins) — Plugin System
  - [`telemetry`](#telemetry`) — Telemetry & Tracing
  - [`compat-harness`](#compat-harness) — Compatibility Harness
  - [`mock-anthropic-service`](#mock-anthropic-service) — Test Mock Service
- [Subsystem Deep Dives](#subsystem-deep-dives)
  - [Conversation Runtime](#conversation-runtime)
  - [Session Management](#session-management)
  - [MCP Server Lifecycle](#mcp-server-lifecycle)
  - [Policy Engine & Permissions](#policy-engine--permissions)
  - [Lane Event System](#lane-event-system)
  - [Git Workflow Automation](#git-workflow-automation)
  - [Configuration System](#configuration-system)
  - [Hook System](#hook-system)
  - [Worker Boot Protocol](#worker-boot-protocol)
  - [Recovery & Resilience](#recovery--resilience)
- [Data Flow](#data-flow)
  - [User Input → Tool Result](#user-input--tool-result)
  - [MCP Tool Call Path](#mcp-tool-call-path)
- [Security Model](#security-model)
- [Testing Strategy](#testing-strategy)
- [Key Design Decisions](#key-design-decisions)

---

## Overview

TasteCode is an AI-powered coding assistant built as a Rust workspace. It provides:

1. **Interactive CLI** with a full TUI (terminal user interface) for real-time conversation streaming, professional layout rendering, and theme support
2. **AI conversation runtime** that manages sessions, tool execution, and LLM API calls across multiple providers (Anthropic, xAI, OpenAI, DashScope)
3. **MCP (Model Context Protocol)** server management — spawning, initializing, and routing tool calls to external MCP servers with hardened lifecycle state machine
4. **Git workflow automation** with lane-based task isolation, branch management, stale base detection, and PR creation
5. **Policy engine** for permission control, branch governance, and automated reconciliation
6. **Plugin system** with lifecycle hooks (pre/post tool use) and bundled plugin support
7. **Skills & Agents** — project-local skill definitions (SKILL.md frontmatter) and agent configurations (TOML), discovered across multiple directory roots

The project follows a clean crate separation where the CLI is thin, the runtime owns all business logic, and providers are abstracted behind traits.

---

## High-Level Architecture

```
┌─────────────────────────────────────────────────────────┐
│                    rusty-claude-cli                      │
│  ┌──────────┬──────────────┬────────────┬────────────┐  │
│  │   Input  │    TUI       │   Render   │  Streaming │  │
│  │ (rusty-  │ (crossterm)  │  (syntect, │  (SSE/     │  │
│  │  line)   │              │ pulldown-  │  streaming)│  │
│  │          │              │  mark)     │            │  │
│  └────┬─────┴──────┬───────┴────────────┴────────────┘  │
│       │            │                                     │
│       ▼            ▼                                     │
│  Commands    Session Picker / Diff Viewer                │
│              Gradient Tool Headers                        │
│              Thinking Line Animation                      │
│              Professional Layout (header/body/footer)     │
│              Theme System                                 │
└───────┬────────────┬────────────────────────────────────┘
        │            │
        ▼            ▼
┌─────────────────────────────────────────────────────────┐
│                      runtime                            │
│  ┌────────────┬──────────────┬──────────────────────┐   │
│  │Conversation│ Session Mgmt │    MCP Manager       │   │
│  │  Runtime   │ (JSONL persist)│ (stdio lifecycle +  │   │
│  ├────────────┼──────────────┼  hardened state mgmt)│   │
│  │ Policy     │ Permissions  │      Hooks           │   │
│  │  Engine    │  Enforcer    │  (pre/post tool)     │   │
│  ├────────────┼──────────────┼──────────────────────┤   │
│  │ Lane Events│ Git Context  │   Worker Boot        │   │
│  │  System    │  & Branches  │   Protocol           │   │
│  ├────────────┼──────────────┼──────────────────────┤   │
│  │ Config     │ Sandbox      │   Recovery Recipes   │   │
│  │  Loader    │  Isolation   │                      │   │
│  └──────┬─────┴──────────────┴──────────────────────┘   │
         │                                                │
         ▼                                                │
┌─────────────────────────────────────────────────────────┐
│                        api                              │
│  ┌──────────────────────────────────────────────────┐   │
│  │  ApiClient (trait) → Anthropic / OpenAI Compat   │   │
│  │  SSE streaming, prompt caching, proxy support    │   │
│  │  Provider routing: Anthropic, xAI, OpenAI,       │   │
│  │  DashScope — auto-detected by model name         │   │
│  └──────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────┘
```

---

## Crate Dependency Graph

```
                    ┌──────────────┐
                    │ telemetry    │◄─── (leaf, no deps)
                    └──────▲───────┘
                           │
              ┌────────────┼────────────┐
              ▼            │            ▼
     ┌─────────────┐       │    ┌─────────────┐
     │   plugins    │       │    │    api      │◄── (leaf deps: reqwest, tokio)
     └──────▲──────┘       │    └──────▲──────┘
            │               │           │
            │         ┌─────┴───────────┤
            ▼         ▼                 ▼
     ┌─────────────┐ ┌─────────────────────────┐
     │   runtime    │◄│  commands (uses plugins) │
     │  (core crate)│ └─────────────────────────┘
     └──┬──┬──┬──┬──┘           ▲
        │  │  │  │              │
        ▼  ▼  ▼  ▼              │
   ┌────────────────────────────┤
   │      rusty-claude-cli      │◄── (binary, uses all crates)
   └────────────────────────────┘

   ┌────────────────────────────┐    ┌─────────────────────┐
   │     compat-harness         │    │ mock-anthropic-svc  │
   │  (uses commands, tools,    │    │  (uses api)         │
   │   runtime)                │    └─────────────────────┘
   └────────────────────────────┘

   ┌────────────────────────────┐
   │        tools               │◄── (uses api, commands, plugins, runtime)
   └────────────────────────────┘
```

**Dependency rules:**
- `telemetry` — leaf crate, no internal dependencies
- `api` — depends only on external HTTP libraries; provides provider abstraction used by runtime and tools
- `plugins` — leaf crate, serde + serde_json only
- `commands` — depends on `runtime` and `plugins`; defines all slash command specs and handlers
- `tools` — depends on `api`, `commands`, `plugins`, `runtime`; implements utility tools (bash, file ops, grep, glob, web fetch, PDF extraction)
- `runtime` — the core crate; depends on `plugins` and `telemetry`; owns conversation loop, session management, MCP lifecycle, policy engine, Git operations, configuration loading, permissions, hooks, recovery
- `rusty-claude-cli` — the binary, depends on everything
- `compat-harness` — test harness, depends on `commands`, `tools`, `runtime`

---

## Core Concepts

### Sessions

A **Session** is a single conversation context with:

- A unique ID (`session-{timestamp}-{counter}`)
- An ordered list of messages (User → Assistant → Tool → Assistant…)
- Optional compaction metadata (summary of removed messages, count)
- Optional fork metadata (parent session + branch name)
- JSONL persistence to disk with atomic writes and file rotation

Sessions are the fundamental unit of conversation state. They support:
- **Persistence**: Messages are appended as JSONL records; full snapshots are written atomically via temp-file + rename
- **Forking**: A session can be forked into a new branch (`/session fork [branch-name]`), preserving message history but getting a new ID and optional branch name
- **Switching**: Switch between sessions with `/session switch <session-id>`
- **Deletion**: Remove sessions with `/session delete <session-id> [--force]` (active session cannot be deleted)
- **Compaction**: Old messages can be summarized and removed when token thresholds are exceeded (`/compact`)

### Lanes

A **Lane** is an isolated task/workflow unit that:

1. Creates its own Git feature branch from `main`
2. Runs AI-assisted work within that branch
3. Produces commits, opens PRs, and merges to a target branch
4. Emits structured events throughout its lifecycle

Lanes are managed by the **Policy Engine**, which evaluates conditions (green level, stale branches, review status) and triggers actions (merge, recover, escalate).

### Turns & The Conversation Loop

A **turn** is one complete user-to-assistant interaction cycle:

```
User input → API call → Assistant response (text + tool uses)
  → Execute tools (with permission checks + hooks)
  → Tool results back to session
  → Repeat until assistant produces text-only response
  → Auto-compaction check
  → Return TurnSummary
```

The loop is governed by:
- `max_iterations` cap (prevents infinite loops)
- Permission policy (allow/deny/ask per tool)
- Hook system (pre/post tool use scripts)
- Auto-compaction when input token threshold is exceeded
- Post-tool stall timeout (10s): if the model doesn't respond after tool execution, a continuation nudge retry is attempted

### Tools

Tools are functions the AI can invoke. They fall into three categories:

1. **Built-in file tools**: `read_file`, `write_file`, `edit_file`, `grep_search`, `glob_search` — implemented in `runtime::file_ops`
2. **Shell tool**: `bash` — executes shell commands with validation (`runtime::bash`) and safety checks (`runtime::bash_validation`)
3. **MCP tools**: Discovered from configured MCP servers, qualified as `server_name/tool_name`

Tools are dispatched through the `ToolExecutor` trait, which the conversation runtime implements. The CLI's `CliToolExecutor` also supports:
- Tool allow-list filtering via `--allowedTools`
- Runtime tool dispatch for MCP wrapper tools (`MCPTool`, `ListMcpResourcesTool`, `ReadMcpResourceTool`)
- Tool search via `ToolSearch`

### MCP Servers

The system manages external **Model Context Protocol** servers:

- **Discovery phase**: Spawn stdio processes → initialize → list tools/resources
- **Routing phase**: Qualified tool names (`mcp_server_name/tool_name`) are routed to the correct server process
- **Lifecycle**: Servers are lazily spawned, cached between calls, and reset on transport errors. Uses a hardened state machine (`McpLifecycleValidator`) with degraded mode reporting
- **Best-effort startup**: If some servers fail, working servers continue operating (degraded mode)
- **Transport types**: stdio, SSE, HTTP, WebSocket, SDK, managed proxy

---

## Crate Reference

### `rusty-claude-cli` — CLI & TUI Frontend

**Path:** `rust/crates/rusty-claude-cli/`  
**Binary name:** `tastecode` (also aliased as `claw`)

The user-facing application. It is intentionally thin — all business logic lives in `runtime`.

**Key modules:**

| Module | Purpose |
|--------|---------|
| `main.rs` | Entry point, CLI argument parsing, subcommand dispatch, REPL loop, streaming output |
| `input.rs` | User input handling (rustyline-based line editor with history navigation) |
| `render.rs` | Output formatting, ANSI rendering, markdown-to-ANSI conversion |
| `init.rs` | Bootstrap and initialization logic (`/init` — creates CLAUDE.md for repo) |
| `tui/mod.rs` | TUI framework using crossterm (re-exports all submodules) |
| `tui/status_bar.rs` | Live status bar with token usage, cost estimation, LLM status indicator |
| `tui/streaming.rs` | Real-time response streaming with animated headers |
| `tui/thinking_line.rs` | Extended thinking trace display and animation |
| `tui/tool_block.rs` | Tool call visualization (bash/read/edit/grep results in framed blocks) |
| `tui/gradient_header.rs` | Animated gradient tool call headers during streaming |
| `tui/turn_summary.rs` | Turn completion summary with cost breakdown |
| `tui/diff_viewer.rs` | Side-by-side file diff display with colorized git diffs |
| `tui/session_picker.rs` | Session selection UI |
| `tui/pager.rs` | Scrollable content pager |
| `tui/search.rs` | In-buffer text search |
| `tui/theme.rs` | Color theme configuration and switching |
| `tui/layout.rs` | Professional header/body/footer layout with model info, branch, workspace context |

**Dependencies:** All other crates + crossterm, pulldown-cmark, rustyline, syntect.

### `runtime` — Core Runtime Engine

**Path:** `rust/crates/runtime/`  
**The heart of the system.**

Owns all business logic: conversation management, session persistence, MCP lifecycle, policy evaluation, Git operations, configuration loading, permissions, hooks, and recovery.

**Key modules (grouped by concern):**

#### Conversation & Session
| Module | Purpose |
|--------|---------|
| `conversation.rs` | `ConversationRuntime<C,T>` — the main loop driving AI turns; parameterized over ApiClient and ToolExecutor |
| `session.rs` | `Session` struct, JSONL persistence, forking, compaction metadata, prompt history |
| `compact.rs` | Session compaction logic (summarize + remove old messages) with token estimation |
| `usage.rs` | Token usage tracking and cost estimation per model tier |

#### MCP Server Management
| Module | Purpose |
|--------|---------|
| `mcp.rs` | MCP naming conventions, tool prefix utilities, scoped config hashing |
| `mcp_client.rs` | Client bootstrap, transport types (stdio, SSE, HTTP, WS, SDK, managed proxy) |
| `mcp_stdio.rs` | `McpServerManager` — spawn, initialize, route tool calls to stdio servers; JSON-RPC framing |
| `mcp_server.rs` | MCP server trait and protocol version constants; stdio MCP server exposing built-in tools |
| `mcp_tool_bridge.rs` | Bridge between runtime tools and MCP-discovered tools |
| `mcp_lifecycle_hardened.rs` | Lifecycle state machine with degraded mode reporting, phase validation |

#### Policy & Permissions
| Module | Purpose |
|--------|---------|
| `policy_engine.rs` | Rule-based policy evaluation (conditions → actions) for lanes; green-level contracts |
| `permissions.rs` | Permission modes (ReadOnly, WorkspaceWrite, DangerFullAccess), prompter trait |
| `permission_enforcer.rs` | Enforcement logic that checks permissions before tool execution |

#### Git & Workflow
| Module | Purpose |
|--------|---------|
| `git_context.rs` | Git repository context extraction |
| `branch_lock.rs` | Branch collision detection |
| `stale_branch.rs` | Stale branch detection and policy application (1-hour freshness threshold) |
| `stale_base.rs` | Base commit staleness checking; reads `.claw-base-commit` or uses flag override |
| `green_contract.rs` | Green-level contract validation for lane merges |
| `lane_events.rs` | Structured event system for lane lifecycle tracking with fingerprint deduplication |
| `task_packet.rs` | Task packet validation (structured task definitions) |
| `task_registry.rs` | Task registration and lookup |
| `team_cron_registry.rs` | Team/cron-based recurring task management |

#### Configuration & Security
| Module | Purpose |
|--------|---------|
| `config.rs` | Multi-source config loading (user, project, local) with deep merge; MCP server configs |
| `config_validate.rs` | JSON schema validation with helpful error messages and typo suggestions |
| `sandbox.rs` | Container/sandbox detection and configuration; Linux namespace isolation |
| `oauth.rs` | OAuth flow (PKCE, token exchange, credential storage) — legacy saved credentials ignored in favor of env vars |
| `remote.rs` | Remote session context, proxy configuration, token reading |

#### Hooks & Plugins
| Module | Purpose |
|--------|---------|
| `hooks.rs` | Hook runner — executes pre/post tool use shell scripts; abort signal for Ctrl-C during hooks |
| `plugin_lifecycle.rs` | Plugin discovery, health checks, state management, bundled plugin support |

#### Resilience & Recovery
| Module | Purpose |
|--------|---------|
| `recovery_recipes.rs` | Failure scenario detection and recovery step execution; escalation policy |
| `worker_boot.rs` | Worker boot protocol (trust gates, ready handshakes, prompt delivery) |
| `summary_compression.rs` | Context summarization utilities |

#### Infrastructure
| Module | Purpose |
|--------|---------|
| `bash.rs` / `bash_validation.rs` | Shell command execution with safety validation; creates new Tokio runtime per call |
| `file_ops.rs` | File read/write/edit/grep/glob operations with structured output |
| `json.rs` | Custom JSON value type for config parsing |
| `sse.rs` | Server-Sent Events parser (used by both api and runtime) |
| `prompt.rs` | System prompt building, project context assembly, instruction file discovery |

### `api` — LLM Provider Abstraction

**Path:** `rust/crates/api/`

Abstracts communication with LLM providers behind a unified `ApiClient` trait. Supports **four provider families**:

- **Anthropic**: Native API format with prompt cache support
- **xAI (Grok)**: OpenAI-compatible wire format
- **OpenAI (GPT)**: OpenAI-compatible wire format with model-specific handling
- **DashScope (Qwen)**: OpenAI-compatible wire format routed to DashScope base URL

**Key modules:**

| Module | Purpose |
|--------|---------|
| `client.rs` | `ApiClient` trait definition, request/response types |
| `providers/mod.rs` | Provider registry and selection logic via `detect_provider_kind()` |
| `providers/anthropic.rs` | Anthropic API implementation (native format) with prompt cache |
| `providers/openai_compat.rs` | OpenAI-compatible provider with model-specific handling |
| `http_client.rs` | HTTP client abstraction with proxy support |
| `sse.rs` | SSE event streaming parser |
| `types.rs` | Shared types: messages, tools, usage, content blocks |
| `error.rs` | Error types and conversion; context window blocked detection |
| `prompt_cache.rs` | Prompt caching integration (Anthropic prompt cache tokens) |

**Model-specific handling in `openai_compat.rs`:**
- **Kimi models**: Strip `is_error` field from tool results (causes 400 otherwise)
- **Reasoning models** (o1, o3, grok-3-mini, qwen-thinking): Strip temperature/top_p/frequency_penalty/presence_penalty
- **GPT-5**: Use `max_completion_tokens` instead of `max_tokens`
- **Qwen models**: Route to DashScope base URL

### `commands` — Slash Commands

**Path:** `rust/crates/commands/`

Defines 141+ slash commands (`/help`, `/compact`, `/session new`, etc.) that users can invoke in the CLI. Commands interact with the runtime to perform actions like session management, compaction, and lane operations.

Key features:
- **Spec-driven**: All commands defined in `SLASH_COMMAND_SPECS` array with name, aliases, summary, argument hint, and resume support flag
- **Categorized help**: Commands grouped into Session, Tools, Config, Debug categories
- **Resume support**: 39+ commands marked as `[resume]` — work with `--resume SESSION.jsonl`
- **Bare-word skill dispatch**: Unrecognized bare words that match known skills are dispatched as `/skills <skill>` invocations

### `tools` — Utility Tools

**Path:** `rust/crates/tools/`

Additional utility tools beyond the built-in file/bash operations:
- `lane_completion.rs` — Lane completion helpers
- `pdf_extract.rs` — PDF text extraction
- `lib.rs` — Tool registration, dispatch, global registry with runtime tool support, MVP tool specs for MCP server exposure

### `plugins` — Plugin System

**Path:** `rust/crates/plugins/`

Lightweight plugin framework with:
- Plugin discovery from bundled and external directories
- Lifecycle management (enable/disable, health checks)
- Hook definitions (`hooks.rs`) for pre/post tool use scripts
- Test isolation utilities
- Bundled plugins with default-enabled flag

### `telemetry` — Telemetry & Tracing

**Path:** `rust/crates/telemetry/`

Leaf crate providing:
- Session tracing (`SessionTracer`) — records turn-started, assistant-iteration-completed, tool-execution events
- Memory telemetry sink for tests
- Structured event emission with attributes

### `compat-harness` — Compatibility Harness

**Path:** `rust/crates/compat-harness/`

Test harness that validates compatibility between commands, tools, and runtime. Used to ensure behavioral parity across different execution paths. Extracts manifest data from upstream TypeScript sources for comparison.

### `mock-anthropic-service` — Test Mock Service

**Path:** `rust/crates/mock-anthropic-service/`

A mock Anthropic API server for testing without real API calls. Provides deterministic responses for integration tests and parity harnesses.

---

## Subsystem Deep Dives

### Conversation Runtime

The `ConversationRuntime<C, T>` struct is parameterized over an `ApiClient` and a `ToolExecutor`. This makes it testable with stubs:

```rust
pub struct ConversationRuntime<C, T> {
    session: Session,
    api_client: C,           // e.g., AnthropicClient or OpenAiCompatClient
    tool_executor: T,        // e.g., CliToolExecutor
    permission_policy: PermissionPolicy,
    system_prompt: Vec<String>,
    max_iterations: usize,
    usage_tracker: UsageTracker,
    hook_runner: HookRunner,
    auto_compaction_input_tokens_threshold: u32,
    // ...
}
```

**The `run_turn` method orchestrates:**

1. Append user message to session
2. Loop (up to `max_iterations`):
   a. Build `ApiRequest` from system prompt + session messages
   b. Stream response via `api_client.stream()` with post-tool stall timeout
   c. Parse events into assistant message (text blocks + tool use blocks + thinking blocks)
   d. For each tool use:
      - Run pre-tool-use hooks
      - Check permissions (allow/deny/ask)
      - Execute tool via `tool_executor.execute()`
      - Run post-tool-use or failure hooks
      - Append tool result to session
   e. Break when no pending tool uses
3. Check auto-compaction threshold
4. Record telemetry events
5. Return `TurnSummary`

**Provider routing:** The `AnthropicRuntimeClient` (despite its name) dispatches to the correct provider at construction time based on `detect_provider_kind(&model)`. Anthropic clients get prompt cache; OpenAI-compat providers use model-specific handling in `openai_compat.rs`.

### Session Management

Sessions are persisted as **JSONL** (one JSON object per line) with these record types:

| Record Type | Content |
|-------------|---------|
| `session_meta` | version, session_id, timestamps, fork info, workspace_root, model |
| `message` | Full conversation message (role + blocks + optional usage) |
| `compaction` | Compaction count, removed_message_count, summary text |
| `prompt_history` | Timestamped user prompts for history tracking |

**Persistence strategy:**
- New sessions: Write full snapshot atomically (temp file → rename)
- Ongoing sessions: Append new messages as individual JSONL lines
- File rotation: When session exceeds 256KB, rotate to `.rot-{timestamp}.jsonl` and keep max 3 rotated files
- Workspace isolation: Sessions are namespaced by workspace fingerprint to prevent cross-workspace collisions

**Forking:** Creates a new session with the same messages but a new ID. Fork metadata records `parent_session_id` and optional `branch_name`. Accessible via `/session fork [branch-name]`.

### MCP Server Lifecycle

The `McpServerManager` manages stdio-based MCP servers through a strict lifecycle managed by `McpLifecycleValidator`:

```
┌─────────────┐    ┌──────────────┐    ┌─────────────┐    ┌─────────────┐
│  Registration │───▶│   Spawn      │───▶│ Initialize  │───▶│ Tool/       │
│  (config)     │    │  Process     │    │ (JSON-RPC)  │    │ Resource    │
└─────────────┘    └──────────────┘    └─────────────┘    │ Calls       │
                                                          └──────▲──────┘
                                                                 │
                                                    ┌────────────┴──────┐
                                                    │ Reset on error:   │
                                                    │ kill → respawn    │
                                                    │ → re-initialize   │
                                                    └───────────────────┘
```

**Key behaviors:**
- **Lazy spawning**: Processes are only spawned when first needed
- **Connection reuse**: Same process handles multiple tool calls (tracked via `initializeCount`)
- **Auto-recovery**: Transport errors and timeouts trigger server reset (kill + respawn + re-initialize)
- **Best-effort discovery**: If some servers fail during startup, working servers continue operating in degraded mode with `McpDegradedReport`
- **Timeouts**: Initialize: 10s, List tools: 30s, Tool call: configurable per-server

**JSON-RPC framing:** Messages use Content-Length header framing:
```
Content-Length: {length}\r\n\r\n{json_payload}
```

### Policy Engine & Permissions

#### Policy Engine (Lane Governance)

The policy engine evaluates rules against lane context to determine actions:

```rust
pub struct PolicyRule {
    name: String,
    condition: PolicyCondition,  // What must be true
    action: PolicyAction,        // What to do
    priority: u32,               // Evaluation order
}
```

**Conditions:** `GreenAt`, `StaleBranch`, `StartupBlocked`, `LaneCompleted`, `LaneReconciled`, `ReviewPassed`, `ScopedDiff`, `TimedOut`, plus `And`/`Or` combinators.

**Actions:** `MergeToDev`, `MergeForward`, `RecoverOnce`, `Escalate`, `CloseoutLane`, `CleanupSession`, `Reconcile`, `Notify`, `Block`, `Chain`.

#### Permission System (Tool Control)

Three permission modes:
| Mode | Behavior |
|------|----------|
| `ReadOnly` | No write operations allowed |
| `WorkspaceWrite` | Can read/write files in workspace, needs approval for shell commands |
| `DangerFullAccess` | Full access, no prompts (default when no config override) |

Permission rules can be configured per-tool via allow/deny/ask lists. Hooks can also override permissions (pre-tool-use hooks can grant or deny). MCP tools inherit permission requirements from their annotation hints (`readOnlyHint`, `destructiveHint`, `openWorldHint`).

### Lane Event System

Lanes emit structured events throughout their lifecycle:

```
lane.started → lane.ready → [lane.red | lane.green]
  → lane.commit.created → lane.pr.opened → lane.merge.ready
  → lane.finished | lane.failed | lane.superseded | lane.merged | lane.closed
```

**Event metadata includes:**
- Monotonic sequence number (`seq`) for ordering
- Provenance (live_lane, test, healthcheck, replay, transport)
- Session identity (title, workspace, purpose)
- Ownership (owner, workflow_scope, watcher_action)
- Fingerprint for terminal event deduplication

**Terminal events** (`Finished`, `Failed`, `Superseded`, `Closed`, `Merged`) are deduplicated by fingerprint to prevent duplicate processing. Supersession handling ensures old events are replaced when a canonical commit is superseded.

### Git Workflow Automation

The system automates Git workflows through:

1. **Branch creation**: Each lane creates a feature branch from the latest `main`
2. **Commit tracking**: Commits carry provenance (canonical commit, supersession info, lineage)
3. **Staleness detection**: Branches older than 1 hour are flagged as stale; base commits can be checked for staleness (`stale_base.rs`)
4. **Base commit validation**: Ensures work is based on the expected base via `.claw-base-commit` file or `--base-commit` flag
5. **PR lifecycle**: Opens PRs, tracks merge readiness
6. **Supersession handling**: When a canonical commit is superseded by another, old events are deduplicated

### Configuration System

Config is loaded from multiple sources with deep merging:

| Source | Path | Precedence |
|--------|------|------------|
| User (legacy) | `~/.tastecode.json` or `$TASTECODE_CONFIG_HOME/../.tastecode.json` | Lowest |
| User | `$TASTECODE_CONFIG_HOME/settings.json` or `~/.tastecode/settings.json` | Medium |
| Project | `.tastecode.json` in CWD | High |
| Project | `.tastecode/settings.json` in CWD | Higher |
| Local | `.tastecode/settings.local.json` in CWD | Highest |

**Merged features:** hooks, plugins, MCP servers (stdio/SSE/HTTP/WebSocket/SDK/proxy), OAuth config, model aliases, permission rules, sandbox settings, provider fallbacks, trusted roots.

Validation provides line-number-accurate errors with suggestions for typos (e.g., `modle` → `model`).

### Hook System

Hooks are shell scripts that run around tool execution:

| Phase | Trigger |
|-------|---------|
| `PreToolUse` | Before each tool call (can modify input, override permissions) |
| `PostToolUse` | After successful tool execution |
| `PostToolUseFailure` | When a tool returns an error |

**Hook results can:**
- Cancel the tool execution
- Deny permission
- Inject feedback text into the tool result
- Modify the tool input

Hooks are configured per-source in settings and merged across config layers. The hook runner supports abort signals (Ctrl-C during hooks).

### Worker Boot Protocol

The worker boot protocol manages autonomous coding workers through a handshake sequence:

```
Trust Gate → Ready Handshake → Prompt Delivery → Execution → Completion
     │           │                │               │             │
  Resolve     AwaitReady    SendPrompt      (working)   ObserveCompletion
```

**Key states:**
- **Trust gate**: Worker must resolve trust prompts before proceeding
- **Ready handshake**: Confirms worker is initialized and ready for prompts
- **Prompt misdelivery detection**: Ensures prompts reach the correct worker
- **Completion classification**: `Finished` or `Failed` (provider-degraded)

**Observability:** Worker state transitions are written to `.tastecode/worker-state.json` and can be read via `claw state`.

### Recovery & Resilience

The recovery system handles failures through:

1. **Failure scenario detection**: Classifies errors into categories (prompt_delivery, trust_gate, branch_divergence, compile, test, plugin_startup, mcp_startup, gateway_routing, tool_runtime, workspace_mismatch, infra)
2. **Recovery recipes**: Predefined sequences of steps for each failure type
3. **Escalation policy**: If recovery fails, escalate with reason
4. **Session health probes**: After compaction, probe tool executor to verify session integrity

---

## Data Flow

### User Input → Tool Result

```
User types in TUI / sends via API
        │
        ▼
  rusty-claude-cli::input (rustyline line editor)
        │
        ▼
  runtime::conversation::ConversationRuntime::run_turn()
        │
        ├──▶ Append user message to Session
        │
        ├──▶ Loop:
        │     │
        │     ├──▶ ApiClient.stream(ApiRequest)
        │     │       │
        │     │       └──▶ api::providers::* (Anthropic / OpenAI Compat / xAI / DashScope)
        │     │               │
        │     │               └──▶ HTTP/SSE → LLM provider
        │     │
        │     ├──▶ Parse AssistantEvent stream into ConversationMessage
        │     │       (text deltas, tool uses, thinking blocks, usage)
        │     │
        │     └──▶ For each ToolUse:
        │           │
        │           ├──▶ hooks::run_pre_tool_use()
        │           ├──▶ permissions::authorize_with_context()
        │           ├──▶ tool_executor.execute(tool_name, input)
        │           │       │
        │           │       ├── runtime::file_ops::* (read/write/edit/grep/glob)
        │           │       ├── runtime::bash::execute_bash() [new Tokio runtime per call]
        │           │       └── runtime::mcp_tool_bridge::call_mcp_tool()
        │           │               │
        │           │               └── McpServerManager.call_tool()
        │           │                       │
        │           │                       └── McpStdioProcess (JSON-RPC)
        │           │
        │           ├──▶ hooks::run_post_tool_use() / run_post_tool_use_failure()
        │           │
        │           └──▶ Append tool result to Session
        │
        ├──▶ maybe_auto_compact() — if input tokens exceed threshold
        │
        └──▶ Return TurnSummary
```

### MCP Tool Call Path

```
Tool name: "github/list_issues"
        │
        ▼
  McpServerManager.call_tool("github/list_issues", args)
        │
        ├──▶ Look up tool_index → ToolRoute { server_name: "github", raw_name: "list_issues" }
        │
        ├──▶ ensure_server_ready("github")
        │       │
        │       ├──▶ If process exited → reset_server()
        │       │       └── kill + respawn + re-initialize
        │       │
        │       └──▶ If not initialized → initialize() via JSON-RPC
        │
        ├──▶ McpStdioProcess.call_tool(request_id, { name: "list_issues", arguments })
        │       │
        │       └──▶ Write framed JSON-RPC to stdin
        │               Content-Length: N\r\n\r\n{"jsonrpc":"2.0","id":1,"method":"tools/call",...}
        │
        └──▶ Read JSON-RPC response from stdout
                → McpToolCallResult { content, structured_content, is_error }
```

---

## Security Model

### Permission Modes

Three escalating levels of access control:

| Mode | File Read | File Write | Bash | Description |
|------|-----------|------------|------|-------------|
| `ReadOnly` | ✓ | ✗ | ✗ | View-only, no modifications |
| `WorkspaceWrite` | ✓ | ✓ (workspace) | Prompt | Can edit files, shell needs approval |
| `DangerFullAccess` | ✓ | ✓ | ✓ | Full access, no prompts |

### Sandbox Isolation

Optional container-based isolation with configurable modes:
- `off`: No isolation
- `workspace-only`: Filesystem limited to workspace directory
- `allow-list`: Explicit list of allowed mount paths

On macOS, sandbox namespace isolation is not available (requires Linux with `unshare`), so the system falls back to filesystem mode.

### Trust Resolution

The worker boot protocol includes a trust gate that must be resolved before workers can execute prompts. This prevents unauthorized prompt injection.

### Bash Validation

Shell commands go through validation (`bash_validation.rs`) to check for dangerous patterns before execution. The broad-CWD policy warns when running from home directory or filesystem root, requiring `--allow-broad-cwd` flag in non-interactive mode.

---

## Testing Strategy

### Unit Tests
Every module has inline `#[cfg(test)] mod tests` with comprehensive coverage:
- Session persistence round-trips (JSON and JSONL)
- Policy engine rule evaluation
- MCP server manager lifecycle (spawn, initialize, call, reset)
- Config loading and deep merge
- Permission mode resolution
- Hook execution and feedback merging
- Slash command parsing (141+ commands tested)
- Provider error formatting and context window handling

### Integration Tests
Located in `tests/` directories:
- `rusty-claude-cli/tests/`: CLI flag parsing, output format contracts, compact output, resume slash commands, mock parity harness
- `runtime/tests/integration_tests.rs`: End-to-end conversation runtime tests
- `api/tests/`: Client integration, provider client integration, proxy integration

### Mock Services
`mock-anthropic-service` provides a deterministic API mock for testing without real LLM calls. The compat-harness validates behavioral parity across execution paths using extracted manifests from upstream TypeScript sources.

---

## Key Design Decisions

1. **Runtime owns all business logic.** The CLI is thin — it handles input/output only. This makes the runtime testable in isolation and reusable across different frontends.

2. **JSONL session persistence.** Sessions are stored as append-only JSONL files, enabling incremental writes (fast) while supporting full snapshot reads (correctness). Atomic writes via temp-file + rename prevent corruption.

3. **Trait-based API abstraction.** `ApiClient` and `ToolExecutor` traits allow swapping providers and tool implementations without changing the conversation loop. Provider routing is automatic based on model name prefix.

4. **Multi-provider support.** The system supports Anthropic (native), xAI, OpenAI, and DashScope via a single `ApiProviderClient` enum that dispatches at construction time. Model-specific handling (Kimi quirks, reasoning model parameter stripping, GPT-5 token field) is centralized in `openai_compat.rs`.

5. **MCP stdio-first.** The `McpServerManager` only manages stdio servers directly; other transports (SSE, HTTP, WS, SDK, managed proxy) are handled via separate transport types. A hardened lifecycle state machine (`McpLifecycleValidator`) tracks server health with degraded mode reporting.

6. **Policy-driven lane governance.** Lanes are governed by a rule engine rather than hardcoded logic, allowing flexible automation policies without code changes.

7. **Best-effort MCP startup.** If some MCP servers fail to initialize, working servers continue operating in degraded mode rather than failing the entire session.

8. **Auto-compaction at token threshold.** Sessions automatically compact when cumulative input tokens exceed a configurable threshold (default 100K), preventing context overflow.

9. **Workspace-scoped sessions.** Session directories are fingerprinted by workspace path, preventing cross-workspace collisions when multiple instances share the same global session store.

10. **Skills & Agents discovery across multiple roots.** Skills (SKILL.md frontmatter) and agents (TOML config) are discovered from `.tastecode/`, `.codex/`, `.claude/`, `.omc/`, `.agents/` directories at both project and user levels, with shadowing resolution for duplicate names.

11. **Auth via environment variables.** The legacy `login`/`logout` OAuth flow has been removed in favor of `ANTHROPIC_API_KEY` or `ANTHROPIC_AUTH_TOKEN` environment variables. Saved OAuth credentials are ignored.

---

*Document updated: 2026-04-19*  
*Based on codebase state at commit 07cc431 (chore branch)*
