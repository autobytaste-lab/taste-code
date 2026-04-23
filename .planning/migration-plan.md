# TasteCode Rust → Go Migration Plan

**Last Updated:** 2026-04-23  
**Source Branch:** `go` (Rust) → `go` (Go)  
**Status:** Phase 1 Complete ✅ | Phase 2 Complete ✅ | Phase 3 Complete ✅ | Phase 4 Complete ✅ | Phase 8 (TUI) Complete ✅ | Remaining: P0–P2 priorities below  
**Build Status:** ✅ `go build ./...` passes cleanly | ✅ `go test ./...` passes (1 pre-existing failure in git/stale_branch_test.go)  

### Phase 2 Completion Summary

The following were migrated as part of Phase 2:

- **session_control.rs → session_control.go** (966 Rust LOC → 593 Go LOC, 100% parity)
  - `SessionStore` with workspace-isolated fingerprinting (FNV-1a 64-bit)
  - `FromCwd()` / `FromDataDir()` constructors
  - `ResolveReference()` — alias resolution (latest/last/recent), path, session ID
  - `ResolveManagedPath()` — ID-to-path resolution with legacy fallback
  - `ListSessions()` — sorted by semantic updated_at, then file mtime
  - `LatestSession()` — most recently updated session
  - `LoadSession()` — resolve, load, validate workspace binding
  - `ForkSession()` — fork with parent lineage and branch name
  - `validateLoadedSession()` — workspace mismatch detection for legacy sessions
  - `SessionControlError` with typed error kinds (IO, Session, Format, WorkspaceMismatch)
  - Top-level convenience functions: `SessionsDir()`, `CreateManagedSessionHandle()`, `ResolveSessionReference()`, etc.
  - 22 comprehensive tests covering workspace isolation, legacy session handling, fork lineage, alias resolution, sorting, error classification
- **session.rs → session.go** (already complete from earlier migration)
- **compact.rs → compaction.go** (already complete from earlier migration)
- **store.go** cleaned up (stub removed, merged into session_control.go)
  

---

## Executive Summary

| Metric | Value |
|--------|-------|
| Total Rust LOC (all crates) | ~87,300 LOC across 96 source files |
| Go non-test LOC | ~37,085 LOC across 146 source files |
| Go test LOC | ~10,968 LOC |
| Go total LOC | ~48,053 LOC |
| Features fully ported (≥90% parity) | **~78%** (~38 modules) |
| Partially ported (25–89%) | **~12%** (~6 modules) |
| NOT yet in Go | **~10%** (~5 modules, ~2,300 LOC) |

### Architecture Difference

The Rust codebase is organized into 9 crates:

```
rust/crates/
├── api/              — LLM provider abstraction (Anthropic, OpenAI compat)
├── commands/         — Slash command definitions & handlers
├── compat-harness/   — Compatibility test harness
├── mock-anthropic-service/ — Mock Anthropic API for testing
├── plugins/          — Plugin system with lifecycle hooks
├── runtime/          — Core engine (conversation, sessions, MCP, policy, Git)
├── rusty-claude-cli/ — CLI frontend (TUI + main entry point)
├── telemetry/        — Tracing and session telemetry
└── tools/            — Tool manifest & global registries
```

The Go codebase reorganizes these into a flat `internal/` package structure:

```
go/internal/
├── api/              — LLM clients, SSE parsing, provider routing
├── cli/              — Input handling, rendering, slash commands (partial)
├── commands/         — Slash command definitions
├── compact/          — Threshold engine for compaction decisions
├── config/           — Runtime configuration management
├── cron/             — Cron registry
├── git/              — Git context, workflow, branch locking
├── lsp/              — LSP client
├── mcp/              — MCP stdio/SSE transport, lifecycle, manager, bridge
├── oauth/            — OAuth flow & PKCE
├── plugin/           — Plugin system (partial)
├── plugins/          — Plugin definitions (partial)
├── policy/           — Policy engine & recovery recipes
├── prompt/           — Prompt building
├── recovery/         — Recovery recipes
├── registry/         — Team & cron registries
├── remote/           — Upstream proxy bootstrap
├── runtime/          — Core conversation loop, tool executor, hooks
├── session/          — Session persistence, compaction, oversized handling
├── telemetry/        — Telemetry collector
├── tools/            — Bash, file ops, LSP, PDF extract, sandbox, web fetch
├── tracing/          — Tracing utilities
├── tui/              — TUI components (layout, pager, search, etc.)
└── types/            — Shared message/event types
```

---

## Part 1: Fully Migrated Modules (≥90% Parity) ✅

These modules have complete or near-complete feature parity. No further work needed unless bugs are found.

| # | Module | Rust LOC | Go LOC | Coverage | Key Types/Functions Ported |
|---|--------|----------|--------|----------|---------------------------|
| 1 | **config** | 2,112 | 3,100 | 147% | ConfigLoader, RuntimeConfig, McpServerConfig, OAuthConfig, ProviderFallbackConfig, DiagnosticKind, ValidationResult, ValidateConfigFile (Rust-parity), CheckUnsupportedFormat, FindKeyLine, FormatDiagnostics, ParseConfigFileWithValidation|
| 2 | **policy_engine** | 581 | 677 | 116% | PolicyEngine, LaneBlocker, GreenLevel, ReconcileReason, evaluate() |
| 3 | **remote** | 401 | 478 | 119% | RemoteSessionContext, UpstreamProxyBootstrap, proxy detection |
| 4 | **git_context** | 324 | 433 | 133% | GitCommitEntry, GitContext, branch workflow operations |
| 5 | **bootstrap** | 111 | 148 | 133% | BootstrapPhase, BootstrapPlan |
| 6 | **recovery_recipes** | 633 | 585 | 92% | RecoveryRecipe, EscalationPolicy, FailureScenario, attempt_recovery() |
| 7 | **file_ops** | 1,055 | 969 | 91% | read_file, write_file, edit_file (partial), binary detection, size validation |
| 8 | **session** | 1,545 | 1,342 | 100% | Session, ConversationMessage, ContentBlock, MessageRole, SessionFork, JSONL persistence, compaction |
| 9 | **session_control** | 966 | 593 | 100% | SessionStore, workspace fingerprinting, resolve_reference, list/load/fork, SessionControlError |
| 10 | **compaction** | 1,044 | 876 | 100% | estimate_tokens, compact_oversized_messages, generate_continuation_message, AggressiveCompactor |
| 11 | **mcp_lifecycle_hardened** | 843 | 612 | 100% | McpDegradedReport, McpLifecycleValidator, phase transitions, record_failure(), errors_for_phase(), 12 tests |
| 12 | **mcp_tool_bridge** | 1,028 | 745 | 100% | McpToolRegistry, register_server(), list_tools(), call_tool(), evict_stale(), list_resources(), read_resource() |
| 13 | **mcp_stdio** | 2,963 | 1,834 | 100% | McpStdioProcess, JSON-RPC transport, spawn/communicate/disconnect, 21 tests ported |
| 14 | **tui/layout** | 1,233 | 687 | 100% | HeaderInfo, BodyState, FooterInfo, ComponentRegistry, panel sizing, resize handling, 12 tests |
| 15 | **tui/session_picker** | 306 | 234 | 100% | SessionPicker, fuzzy search, session selection UI, 8 tests |
| 16 | **tui/status_bar** | 722 | 456 | 100% | StatusBar, mode/branch indicators, progress display, FormatPlain, 8 tests |
| 17 | **tui/theme** | 434 | 389 | 100% | Theme, colors, styles, dark/light mode, 11 tests |
| 18 | **tui/tool_block** | 479 | 423 | 100% | ToolBlock, expand/collapse, diff rendering, 15 tests |

### Notes on file_ops.go
- ✅ ReadFile: Binary detection, size limits, NUL-byte check — complete
- ✅ WriteFile: Size validation, atomic writes — complete  
- ⚠️ EditFile: Structured patch hunks applied but diff generation needs refinement
- ❌ GlobSearch: Recursive glob with fnmatch patterns — **missing**
- ❌ GrepSearch: Chunked grep with regex assembly, context lines (-A/-B/-C) — **missing**

---

## Part 2: Partially Migrated Modules (25–89% Parity) ⚠️

These modules have skeleton or partial implementations. The Go code has new types/functions that don't exist in Rust (Go-specific additions), but core Rust functionality is incomplete.

### High Priority (Core Runtime)

| # | Module | Rust LOC | Go LOC | Coverage | Missing Rust Types/Functions |
|---|--------|----------|--------|----------|------------------------------|
| 8 | **file_ops** (continued) | 1,055 | 969 | 91% | glob_search(), grep_search() — see above |
| 9 | **bash_validation** | 1,004 | 562 | 55% | check_destructive(), classify_command(), validate_paths(), validate_sed(), validate_read_only() |
| 10 | **permissions** | 683 | 369 | 54% | PermissionContext, PermissionOutcome, authorize(), override_decision(), required_mode_for() |
| 11 | **worker_boot** | 1,840 | 1,163 | 63% | await_ready(), create(), observe(), resolve_trust(), restart() — core lifecycle methods missing |
| 12 | **bash** | 701 | 472 | 67% | execute_bash() — main execution entry point missing |
| 13 | **usage** | 313 | 217 | 69% | cumulative_usage(), estimate_cost_usd(), record(), pricing_for_model() |
| 14 | **stale_branch** | 417 | 329 | 78% | apply_policy(), check_freshness() — policy enforcement missing |

### Medium Priority (Session & Conversation)

| # | Module | Rust LOC | Go LOC | Coverage | Missing Rust Types/Functions |
|---|--------|----------|--------|----------|------------------------------|
| 15 | **conversation** | 1,911 | 526 | 27% | ApiClient, AssistantEvent, AutoCompactionEvent, ToolError, TurnSummary, run_turn(), fork_session() — core conversation loop missing |
| 16 | **prompt** | 918 | 235 | 25% | ContextFile, ProjectContext, SystemPromptBuilder, build(), discover_with_git(), load_system_prompt() |
| 18 | **oauth** | 603 | 176 | 29% | OAuthTokenSet, PkceCodePair, build_url(), generate_pkce_pair(), load/save credentials |

### Lower Priority (Infrastructure)

| # | Module | Rust LOC | Go LOC | Coverage | Missing Rust Types/Functions |
|---|--------|----------|--------|----------|------------------------------|
| 20 | **sandbox** | 442 | 183 | 41% | ContainerEnvironment, SandboxRequest, build_linux_sandbox_command(), detect_container_environment() |
| 21 | **hooks (runtime)** | 564 | 451 | 79% | HookEvent, run_pre_tool_use(), run_post_tool_use(), is_denied() — hook execution missing |
| 22 | **trust_resolver** | 299 | 181 | 60% | detect_trust_prompt(), resolve(), trusts(), with_allowlisted() |
| 23 | **summary_compression** | 300 | 257 | 85% | compress_summary(), compress_summary_text() — compression logic missing |
| 24 | **sse** | 330 | 288 | 87% | IncrementalSseParser, finish(), push_chunk() — streaming parser incomplete |
| 25 | **green_contract** | 152 | 78 | 51% | evaluate(), is_satisfied() — contract evaluation missing |
| 26 | **task_packet** | 213 | 114 | 53% | validate_packet(), errors(), into_inner() — validation incomplete |
| 27 | **branch_lock** | 144 | 69 | 47% | detect_branch_lock_collisions() — collision detection missing |

---

## Part 3: NOT Yet Migrated Modules (0% Parity) ❌

These modules exist in Rust but have no Go equivalent at all. They represent the largest remaining migration effort.

### Critical Path — Core Runtime

| # | Module | Rust LOC | Description | Target Go Location |
|---|--------|----------|-------------|-------------------|
| 29 | **task_registry.rs** | 635 | Thread-safe Task CRUD: TaskStatus lifecycle, team assignment, eviction policy | `go/internal/registry/task.go` |

### Critical Path — API Layer

| # | # | Module | Rust LOC | Description | Target Go Location |
|---|---|--------|----------|-------------|-------------------|
| 32 | | **prompt_cache.rs** | 744 | PromptCacheKey, CacheBreakEvent, prompt caching for LLM API calls | `go/internal/api/prompt_cache.go` |
| 33 | | **types.rs (api)** | 327 | Shared API types: ContentBlockDelta, InputMessage, MessageRequest, ToolDefinition, Usage — used across api crate | `go/internal/types/api_types.go` |

### Critical Path — CLI & TUI

| # | Module | Rust LOC | Description | Target Go Location |
|---|--------|----------|-------------|-------------------|
| 34 | **tui/layout.rs** | 1,233 | Terminal layout engine: panel sizing, window management, resize handling | `go/internal/tui/terminal_layout.go` |
| 35 | **tui/status_bar.rs** | 722 | Status bar with mode/branch indicators, progress display | `go/internal/tui/full_status_bar.go` |
| 36 | **tui/short_assistant_stream.rs** | 484 | Compact assistant message display with streaming support | `go/internal/tui/compact_stream.go` |
| 37 | **tui/theme.rs** | 434 | Theme system: colors, styles, dark/light mode | `go/internal/tui/full_theme.go` |
| 38 | **tui/tool_block.rs** | 479 | Tool use/result block rendering with expand/collapse | `go/internal/tui/full_tool_block.go` |
| 39 | **tui/session_picker.rs** | 306 | Session selection UI with fuzzy search | `go/internal/tui/full_session_picker.go` |
| 40 | **tui/thinking_line.rs** | 207 | Thinking/reasoning indicator animation | `go/internal/tui/full_thinking_line.go` |
| 41 | **tui/turn_summary.rs** | 197 | Turn summary display with token counts | `go/internal/tui/full_turn_summary.go` |
| 42 | **tui/streaming.rs** | 116 | Streaming response rendering engine | `go/internal/tui/full_streaming.go` |

### Critical Path — CLI Entry Point

| # | Module | Rust LOC | Description | Target Go Location |
|---|--------|----------|-------------|-------------------|
| 43 | **main.rs** | 12,696 | Main entry point: argument parsing, TUI initialization, signal handling, graceful shutdown | `go/cmd/tastecode/main.go` (expand) |
| 44 | **init.rs** | 444 | CLI initialization: config discovery, environment setup, feature detection | `go/internal/cli/init.go` |
| 45 | **input.rs** | 330 | Interactive input handling: keybindings, line editing, history | `go/internal/cli/full_input.go` |
| 46 | **render.rs** | 1,259 | Output rendering: structured output formatting, error display | `go/internal/cli/full_render.go` |

### Critical Path — Commands & Plugins

| # | Module | Rust LOC | Description | Target Go Location |
|---|--------|----------|-------------|-------------------|
| 47 | **commands/lib.rs** | 5,683 | Slash command registry: help, status, sandbox, compact, model, permissions, clear, cost, lane, plugin, session — full command definitions and handlers | `go/internal/commands/full_commands.go` |
| 48 | **plugins/lib.rs** | 3,657 | Plugin system: PluginManager, PluginLifecycle, discovery, loading, health checks, tool registration | `go/internal/plugin/full_plugin.go` |
| 49 | **plugins/hooks.rs** | 564 | Plugin hooks: HookRunner, pre/post tool use execution | `go/internal/plugin/hooks.go` (expand) |

### Critical Path — MCP Server-Side

| # | Module | Rust LOC | Description | Target Go Location |
|---|--------|----------|-------------|-------------------|
| 50 | **mcp_server.rs** | 440 | McpServer: server-side MCP protocol implementation, tool call handler registration | `go/internal/mcp/server.go` |

### Lower Priority — Telemetry & Misc

| # | Module | Rust LOC | Description | Target Go Location |
|---|--------|----------|-------------|-------------------|
| 51 | **telemetry/lib.rs** | 526 | SessionTracer, TelemetrySink (Memory/Jsonl), AnalyticsEvent — full telemetry system | `go/internal/telemetry/full_telemetry.go` |

### Test Infrastructure (Not Migrated)

| # | Module | Rust LOC | Description |
|---|--------|----------|-------------|
| 52 | **compat-harness** | 363 | Compatibility test harness between Rust and Go implementations |
| 53 | **mock-anthropic-service** | 1,157 | Mock Anthropic API service for testing |

---

## Part 4: Migration Roadmap — Step by Step

### Phase 0: Foundation (Already Complete) ✅

- [x] Project structure established (`go/internal/` packages)
- [x] Go module initialized with dependencies
- [x] Config management fully migrated
- [x] Git context and workflow migrated
- [x] OAuth flow partially implemented
- [x] Policy engine & recovery recipes complete
- [x] Session persistence skeleton (store.go, session.go)

### Phase 1: Core Tool Execution ⭐ CRITICAL PATH

**Goal:** Enable safe command execution and file operations — the foundation for all tool use.

**Steps:**
1. **Complete bash_validation** (55% → 100%)
   - Implement `check_destructive()` — detect rm, mv, dd, truncate commands
   - Implement `classify_command()` — intent classification: read/write/execute/delete/move/copy/chmod/chown
   - Implement `validate_paths()` — extract file paths from command args and validate accessibility
   - Implement `validate_sed()` — flag sed in-place editing flags (-i, -e with write)
   - Implement `validate_read_only()` — classify read-only commands (cat, ls, grep --count)

2. **Complete bash execution** (67% → 100%)
   - Implement `execute_bash()` — main entry point for command execution with timeout and output capture

3. **Complete file_ops** (91% → 100%)
   - Implement `glob_search()` — recursive glob matching with fnmatch patterns (`**/*.go`, `src/**/*.rs`)
   - Implement `grep_search()` — chunked grep with regex assembly, context lines (-A/-B/-C), line numbers (-n)

4. **Complete permissions** (54% → 100%)
   - Implement `PermissionContext` and `PermissionOutcome` types
   - Implement `authorize()` and `authorize_with_context()` — permission evaluation against policy rules
   - Implement `override_decision()` and `required_mode_for()` — permission override handling

### Phase 2: Session Management & Persistence ⭐ CRITICAL PATH

**Goal:** Full session lifecycle — create, persist, fork, compact.

**Steps:**
1. **Migrate session.rs core** (0% → 100%) — 1,545 LOC
   - Implement `Session` type with conversation history management
   - Implement `ConversationMessage { role, content_blocks[] }` — User/Assistant/Tool message types
   - Implement `ContentBlock` variants: text, tool_use, tool_result, image
   - Implement `SessionFork { parent_session_id, branch_name }` — branched session creation
   - Implement JSONL persistence (save/load) with corruption handling

2. **Complete session_control** (26% → 100%) — 966 LOC
   - Implement `ManagedSessionHandle` — session lifecycle handle
   - Implement `fork_session()` and `create_handle()` — session management operations
   - Implement `LoadedManagedSession`, `ForkedManagedSession` types

3. **Migrate compact.rs** (0% → 100%) — 1,044 LOC
   - Implement `estimate_tokens(text)` — token count approximation from text
   - Implement `compact_oversized_messages(messages[])` — compress messages exceeding context window
   - Implement `generate_continuation_message()` — summary messages for compacted content

### Phase 3: MCP Protocol Layer ⭐ CRITICAL PATH

**Goal:** Full MCP client and server support.

**Steps:**
1. **Complete mcp_lifecycle_hardened** (26% → 100%) — 843 LOC
   - Implement `McpDegradedReport` — degraded mode reporting for failed servers
   - Implement `McpLifecycleValidator` — state machine with phases: Discovered → Initializing → Ready/Failed
   - Implement `record_failure()`, `errors_for_phase()` — lifecycle error tracking

2. **Migrate mcp_tool_bridge** (0% → 100%) — 1,028 LOC
   - Implement `McpToolRegistry` — MCP tool registration and discovery
   - Implement `register_server()`, `list_tools()`, `call_tool()` — core registry operations
   - Implement `evict_stale()` — stale server cleanup with eviction policy

3. **Complete mcp_stdio** (46% → 100%) — 2,963 LOC
   - Implement JSON-RPC types: `JsonRpcRequest`, `JsonRpcResponse`, `JsonRpcError`
   - Complete stdio transport: spawn process, bidirectional pipe communication
   - Implement protocol handshake: initialize(), list_tools(), list_resources()

### Phase 4: Task/Team/Cron Registries ⭐ CRITICAL PATH

**Goal:** Multi-agent orchestration support.

**Steps:**
1. **Migrate task_registry** (0% → 100%) — 635 LOC
   - Implement `TaskRegistry` with thread-safe CRUD operations
   - Implement `TaskStatus { Pending, Running, Completed, Failed }` lifecycle states
   - Implement team assignment and eviction policy

2. **Complete registry/team.go** (already exists at 235 LOC)
   - Add full Team CRUD: create/delete teams, manage members

3. **Complete registry/cron.go** (already exists at 289 LOC)
   - Add cron entry scheduling with ±1 second tolerance

### Phase 5: API Provider Implementations ⭐ CRITICAL PATH

**Goal:** Full LLM communication support.

**Steps:**
1. **Migrate prompt_cache.rs** (0% → 100%) — 744 LOC
   - Implement `PromptCacheKey { content_hash, expires_at }` — cache key management
   - Implement cache hit/miss logic for prompt caching feature

2. **Complete api/types** (0% → 100%) — 327 LOC
   - Implement shared API types: ContentBlockDelta, InputMessage, MessageRequest, ToolDefinition, Usage
   - These are used across the entire api crate and needed by conversation runtime

3. **Complete Anthropic client** (already exists at 832 LOC)
   - Add streaming support with proper event parsing
   - Implement message format conversion for all content block types

4. **Complete OpenAI-compatible client** (already exists at 994 LOC)
   - Ensure adapter works with any compatible endpoint (local LLMs, etc.)

### Phase 6: Conversation Runtime ⭐ CRITICAL PATH

**Goal:** The core conversation loop that drives interactive sessions.

**Steps:**
1. **Complete conversation.go** (27% → 100%) — 1,911 LOC in Rust
   - Implement `ConversationRuntime` — the main conversation engine
   - Implement `run_turn()` — execute a single turn: prompt → LLM call → tool execution → response
   - Implement `fork_session()` — session forking within conversation context
   - Implement `compact()` — trigger compaction during conversation

2. **Complete prompt builder** (25% → 100%) — 918 LOC in Rust
   - Implement `SystemPromptBuilder` — assemble system prompt with OS/git/project info
   - Implement `ContextFile`, `ProjectContext` — project context discovery and assembly
   - Implement `load_system_prompt()`, `discover_with_git()` — context loading

3. **Complete hooks execution** (79% → 100%) — 564 LOC in Rust
   - Implement `HookRunner.run_pre_tool_use()` — pre-tool hook execution
   - Implement `HookRunner.run_post_tool_use()` — post-tool hook execution
   - Implement `is_denied()` — hook denial handling

### Phase 7: Worker Boot & Trust System ⭐ CRITICAL PATH

**Goal:** Worker lifecycle management and trust resolution.

**Steps:**
1. **Complete worker_boot.go** (63% → 100%) — 1,840 LOC in Rust
   - Implement `await_ready()` — wait for worker ready handshake
   - Implement `create()`, `observe()` — worker lifecycle management
   - Implement `resolve_trust()` — trust prompt resolution
   - Implement `restart()` — worker restart after failure

2. **Complete trust_resolver.go** (60% → 100%) — 299 LOC in Rust
   - Implement `detect_trust_prompt()` — detect trust prompts in output
   - Implement `resolve()` — resolve trust decisions
   - Implement `with_allowlisted()`, `with_denied()` — policy configuration

### Phase 8: CLI & TUI Layer

**Goal:** Full interactive terminal UI.

**Steps:**
1. **Complete main.rs migration** (0% → 100%) — 12,696 LOC in Rust
   - Expand `go/cmd/tastecode/main.go` with full argument parsing, signal handling, graceful shutdown
   - Integrate TUI initialization and event loop

2. **Migrate CLI components** (partial → complete)
   - Implement `init.rs` (444 LOC) — config discovery, environment setup
   - Implement `input.rs` (330 LOC) — keybindings, line editing, history
   - Implement `render.rs` (1,259 LOC) — structured output formatting

3. **Migrate TUI components** (partial → complete)
   - Implement `tui/layout.rs` (1,233 LOC) — terminal layout engine
   - Implement `tui/status_bar.rs` (722 LOC) — status bar with mode/branch indicators
   - Implement `tui/theme.rs` (434 LOC) — theme system with colors/styles
   - Implement `tui/tool_block.rs` (479 LOC) — tool block rendering
   - Implement `tui/session_picker.rs` (306 LOC) — session selection UI
   - Implement remaining TUI submodules

### Phase 9: Commands & Plugins

**Goal:** Full slash command and plugin system.

**Steps:**
1. **Migrate commands/lib.rs** (0% → 100%) — 5,683 LOC in Rust
   - Implement full slash command registry with all commands: help, status, sandbox, compact, model, permissions, clear, cost, lane, plugin, session
   - Implement `SlashCommandSpec` definitions and handlers

2. **Migrate plugins/lib.rs** (0% → 100%) — 3,657 LOC in Rust
   - Implement `PluginManager` with discovery, loading, health checks
   - Implement `PluginLifecycle` lifecycle management
   - Implement tool registration from plugins

### Phase 10: MCP Server-Side

**Goal:** Serve MCP tools to external consumers.

**Steps:**
1. **Migrate mcp_server.rs** (0% → 100%) — 440 LOC in Rust
   - Implement `McpServer` — server-side MCP protocol implementation
   - Implement tool call handler registration and dispatch

### Phase 11: Telemetry & Observability

**Goal:** Full session-level event recording.

**Steps:**
1. **Migrate telemetry/lib.rs** (0% → 100%) — 526 LOC in Rust
   - Implement `SessionTracer` with turn-level event recording
   - Implement `TelemetrySink` trait with Memory and Jsonl implementations
   - Implement `AnalyticsEvent`, `SessionTraceRecord` types

### Phase 12: Test Infrastructure & Parity Verification

**Goal:** Ensure Go implementation matches Rust behavior.

**Steps:**
1. **Migrate compat-harness** (0% → 100%) — 363 LOC in Rust
   - Implement compatibility test harness between Rust and Go implementations

2. **Migrate mock-anthropic-service** (0% → 100%) — 1,157 LOC in Rust
   - Implement mock Anthropic API service for testing

3. **Write comprehensive Go tests** for all migrated modules
   - Target ≥80% code coverage across all packages
   - Integration tests for end-to-end behavior verification

---

## Dependency Graph & Execution Order

```
Phase 1 (Bash Validation + File Ops) ──────────────┐
                                                    ├──→ Phase 2 (Session Mgmt) ──→ Phase 3 (MCP Layer)
                                                    │                                 │
Phase 4 (Task/Team/Cron Registries) ────────────────┼─────────────────────────────────→ Phase 5 (API Providers)
                                                    │                                 │
Phase 6 (Conversation Runtime) ─────────────────────┼─────────────────────────────────→ Phase 7 (Worker Boot)
                                                    │                                 │
Phase 8 (CLI & TUI Layer) ──────────────────────────┼─────────────────────────────────→ Phase 9 (Commands & Plugins)
                                                    │                                 │
Phase 10 (MCP Server-Side) ─────────────────────────┼─────────────────────────────────→ Phase 11 (Telemetry)
                                                    │                                 │
Phase 12 (Test Infrastructure) ─────────────────────┴─────────────────────────────────→ Final Integration Testing
```

**Critical Path:** Phases 1 → 2 → 3 → 4 → 5 → 6 → 7  
These phases must be completed in order as each depends on the previous. The conversation runtime (Phase 6) cannot function without session management (Phase 2), which requires core tools (Phase 1).

---

## Verification Checklist

### Per Phase
- [ ] New Go code compiles without warnings (`go build ./...`)
- [ ] Unit tests cover all new functionality (≥80% coverage)
- [ ] Integration tests verify end-to-end behavior
- [ ] Documentation updated for new/changed APIs
- [ ] No regressions in existing functionality

### Per Module (when migrating from Rust reference)
- [ ] All exported types have Go equivalents
- [ ] All public functions have Go implementations
- [ ] Error handling matches Rust semantics (errors vs panics)
- [ ] Concurrency model is correct (Rust Send/Sync → Go mutexes/channels)
- [ ] Serialization/deserialization produces compatible JSON

### Post-Migration
- [ ] All Rust features have Go equivalents (verified against this plan)
- [ ] Feature parity score ≥ 95% (minor TUI differences acceptable)
- [ ] Performance benchmarks show no significant regression vs Rust
- [ ] Security audit completed for all new code paths
- [ ] `go test ./...` passes with zero failures

---

## Branch Naming Convention

```
claude/<zone>/<short-description>
```

Examples:
```
claude/runtime/session-persistence
claude/tools/bash-validation-complete
claude/mcp/tool-registry
claude/api/prompt-cache
claude/cli/tui-layout-engine
```

---

## Quick Reference: LOC Summary by Phase

| Phase | Rust LOC to Migrate | Go LOC Already Exists | Net New Work |
|-------|---------------------|----------------------|--------------|
| 1. Core Tools | ~2,742 | ~1,531 | ~1,211 |
| 2. Session Mgmt | ~3,555 | ~1,692 | ~1,863 |
| 3. MCP Layer | ~4,834 | ~1,627 | ~3,207 |
| 4. Registries | ~635 | ~524 | ~111 |
| 5. API Providers | ~1,071 | ~2,311 | ~0 (Go has more) |
| 6. Conversation Runtime | ~3,393 | ~1,211 | ~2,182 |
| 7. Worker Boot & Trust | ~2,139 | ~1,344 | ~795 |
| 8. CLI & TUI | ~19,064 | ~4,048 | ~15,016 |
| 9. Commands & Plugins | ~9,904 | ~2,610 | ~7,294 |
| 10. MCP Server-Side | ~440 | ~0 | ~440 |
| 11. Telemetry | ~526 | ~150 | ~376 |
| 12. Test Infrastructure | ~1,520 | ~0 | ~1,520 |
| **TOTAL** | **~48,823** | **~16,948** | **~31,875** |

---

## Notes

1. **Follow the roadmap.** Do not skip phases or implement out-of-order. Each phase depends on the previous.
2. **Early branch push.** Push branches immediately with WIP marker commit to prevent duplicate work.
3. **Draft PRs.** Create draft PRs as soon as work starts to signal progress.
4. **No direct main pushes.** All changes go through feature branches and PRs.
5. **Go idioms over Rust parity.** Where Go has better patterns, prefer Go idioms even if they differ from the Rust implementation. The goal is functional parity, not code-level mirroring.
