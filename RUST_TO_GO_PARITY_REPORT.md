# Rust → Go Feature Parity Report

**Generated:** 2026-04-21  
**Source branches:** `go` (Rust) / `go` (Go)  

---

## Executive Summary

| Metric | Count |
|--------|-------|
| **Total Rust modules analyzed** | ~50 source files across 7 crates |
| **Total Go source files** | 48 `.go` files |
| **Rust features fully ported to Go** | ~25% |
| **Rust features partially ported (skeleton only)** | ~15% |
| **Rust features NOT yet in Go** | ~60% |

---

## 1. Runtime Core (`rust/crates/runtime/src/`)

### ✅ Fully Implemented in Go

| Rust Module | Go Equivalent | Notes |
|---|---|---|
| `bootstrap.rs` (BootstrapPhase, BootstrapPlan) | `go/internal/runtime/bootstrap.go` | Phase enum + plan builder |
| `conversation.rs` (ConversationRuntime, ApiClient, ToolExecutor traits) | `go/internal/runtime/conversation.go`, `interfaces.go` | Core turn loop with hooks/permissions |
| `hooks.rs` (HookRunner, HookEvent, HookAbortSignal) | `go/internal/runtime/hooks.go` | Pre/post tool-use hook execution |
| `permissions.rs` (PermissionMode, PermissionPolicy) | `go/internal/runtime/permissions.go` | ReadOnly / WorkspaceWrite / DangerFullAccess modes |
| `summary_compression.rs` | `go/internal/runtime/summary_compression.go` | Compaction summary formatting |

### ⚠️ Partially Implemented in Go (skeleton/interface only)

| Rust Module | Go Equivalent | Missing |
|---|---|---|
| `bash.rs` (701 LOC — async execution, bg reaper, timeout, sandbox) | `go/internal/tools/bash.go` | Async runtime, background process reaper, timeout handling, sandbox isolation |
| `file_ops.rs` (1055 LOC — read/write/edit/glob/grep with binary detection, size limits, workspace boundary, symlink escape) | `go/internal/tools/file_ops.go` | glob_search, grep_search, edit_file structured patch, binary detection, NUL-byte check, canonical path validation |
| `compact.rs` (1044 LOC — token estimation, aggressive compaction, continuation messages) | `go/internal/compact/threshold.go`, `go/internal/session/compaction.go` | Token estimation, aggressive oversized-message compaction, continuation message generation |

### ❌ NOT Implemented in Go

| Rust Module | Key Types / Functions |
|---|---|
| **`bash_validation.rs`** (1004 LOC) | `ValidationResult`, `CommandIntent`, `readOnlyValidation`, `destructiveCommandWarning`, `modeValidation`, `sedValidation`, `pathValidation`, `commandSemantics` — 6 validation submodules |
| **`config.rs`** (2112 LOC) | `ConfigLoader::discover()`, `RuntimeConfig`, `McpConfigCollection`, `OAuthConfig`, `ProviderFallbackConfig`, `RuntimeHookConfig`, `ResolvedPermissionMode`, config merge precedence (user > project > local), `validate_config_file()` |
| **`git_context.rs`** | `GitContext`, `GitCommitEntry` — git state tracking |
| **`lane_events.rs`** | `LaneEvent`, `LaneEventBuilder`, `LaneEventStatus`, `LaneFailureClass`, `compute_event_fingerprint()`, dedup functions, `WatcherAction` |
| **`mcp.rs`** | `mcp_server_signature()`, `mcp_tool_name()`, `mcp_tool_prefix()`, `normalize_name_for_mcp()`, `scoped_mcp_config_hash()` |
| **`mcp_client.rs`** | `McpClientBootstrap`, `McpStdioTransport`, `McpRemoteTransport`, `McpSdkTransport`, `McpManagedProxyTransport` — transport layer |
| **`mcp_lifecycle_hardened.rs`** | `McpLifecycleValidator`, `McpPhaseResult`, `McpDegradedReport`, `McpFailedServer`, state machine phases |
| **`mcp_server.rs`** | `McpServer`, `McpServerSpec`, `ToolCallHandler` — MCP server hosting |
| **`mcp_stdio.rs`** (1028 LOC) | `McpStdioProcess`, `McpServerManager`, JSON-RPC types, tool discovery, resource listing, full protocol handshake |
| **`oauth.rs`** | PKCE generation, OAuth token exchange, credential storage, callback parsing, loopback redirect URI |
| **`plugin_lifecycle.rs`** | `PluginLifecycle`, `PluginState`, `ServerHealth`, `DegradedMode`, discovery + healthcheck lifecycle |
| **`policy_engine.rs`** | `PolicyEngine`, `PolicyRule`, `LaneBlocker`, `GreenLevel`, `ReconcileReason`, lane governance |
| **`prompt.rs`** | `SystemPromptBuilder`, `ProjectContext`, `ContextFile`, prompt assembly with OS/git info |
| **`recovery_recipes.rs`** | `RecoveryRecipe`, `FailureScenario`, `EscalationPolicy`, recovery step execution |
| **`remote.rs`** | `RemoteSessionContext`, `UpstreamProxyBootstrap`, proxy env detection, token reading |
| **`sandbox.rs`** (385 LOC) | `SandboxConfig`, `LinuxSandboxCommand`, unshare capability probing, container environment detection |
| **`session.rs`** | `Session`, `ConversationMessage`, `ContentBlock`, session persistence to JSONL, fork support |
| **`session_control.rs`** | `SessionStore` — session CRUD operations |
| **`sse.rs`** | `IncrementalSseParser`, `SseEvent` — SSE stream parsing |
| **`stale_base.rs`** | `check_base_commit()`, `format_stale_base_warning()`, base commit resolution |
| **`stale_branch.rs`** (506 LOC) | `StaleBranchPolicy`, `BranchFreshness`, `apply_policy()` — stale branch detection |
| **`task_packet.rs`** | `TaskPacket`, validation, validated packet types |
| **`task_registry.rs`** (635 LOC) | `TaskRegistry`, `TaskStatus`, thread-safe CRUD for tasks with team assignment |
| **`team_cron_registry.rs`** (506 LOC) | `TeamRegistry`, `CronRegistry`, team/cron lifecycle management |
| **`threshold_engine.rs`** | Auto-compaction threshold logic |
| **`usage.rs`** | `UsageTracker`, token counting, cost estimation in USD, model pricing |
| **`worker_boot.rs`** | `Worker`, `WorkerRegistry`, trust resolution, ready handshake, prompt delivery |

---

## 2. API Layer (`rust/crates/api/src/`)

### ✅ Partially Implemented in Go

| Rust Module | Go Equivalent | Missing |
|---|---|---|
| `client.rs` + `http_client.rs` | `go/internal/api/client.go` | Provider-specific client implementations, HTTP client abstraction |
| `sse.rs` | `go/internal/api/sse.go` | SSE streaming support |
| `error.rs` | `go/internal/api/error.go` | Error types and handling |

### ❌ NOT Implemented in Go

| Rust Module | Key Types / Functions |
|---|---|
| **`providers/anthropic.rs`** | Anthropic API client, message format, streaming |
| **`providers/openai_compat.rs`** | OpenAI-compatible provider adapter |
| **`prompt_cache.rs`** | Prompt cache key management |
| **`types.rs`** | `ApiRequest`, `AssistantEvent`, token usage types |

---

## 3. Tools Layer (`rust/crates/tools/src/`)

### ✅ Implemented in Go (tool spec + handler)

| Rust Tool Spec | Go Equivalent |
|---|---|
| `Bash` / `execute_bash` | `go/internal/tools/bash.go` |
| `ReadFile`, `WriteFile` | `go/internal/tools/file_ops.go` |

### ⚠️ Partially Implemented in Go

| Rust Tool Spec | Go Equivalent | Missing |
|---|---|---|
| `GlobSearch` | (in file_ops skeleton) | Full glob pattern matching with WalkDir |
| `GrepSearch` | (in file_ops skeleton) | Chunked grep with regex assembly |
| `EditFile` | (in file_ops skeleton) | Structured patch hunks, diff generation |

### ❌ NOT Implemented in Go

| Rust Tool Spec | Key Types / Functions |
|---|---|
| **`WebFetch`** | HTTP fetch with URL validation |
| **`WebSearch`** | Web search integration |
| **`TodoWrite`** | Task list management (add/complete/update) |
| **`Skill`** | Skill loading and instruction execution |
| **`Agent`** | Sub-agent spawning with prompt delivery |
| **`ToolSearch`** | Deferred/specialized tool discovery |
| **`NotebookEdit`** | Jupyter notebook cell manipulation (replace/insert/delete) |
| **`Sleep`** | Duration-based sleep |
| **`SendUserMessage`** | User message dispatch with attachments |
| **`Config`** | Claude Code settings get/set |
| **`EnterPlanMode` / `ExitPlanMode`** | Planning mode toggle |
| **`StructuredOutput`** | Structured output formatting |
| **`REPL`** | REPL subprocess execution |
| **`PowerShell`** | PowerShell command execution |
| **`AskUserQuestion`** | Interactive question with options |
| **`RemoteTrigger`** | Webhook/action triggering |
| **`TestingPermission`** | Permission test tool |
| **`TaskCreate`, `TaskGet`, `TaskList`, `TaskStop`, `TaskUpdate`, `TaskOutput`** | Task lifecycle tools (backed by TaskRegistry) |
| **`TeamCreate`, `TeamDelete`** | Team management tools (backed by TeamRegistry) |
| **`CronCreate`, `CronDelete`, `CronList`** | Cron scheduling tools (backed by CronRegistry) |
| **`LSP`** | Language Server Protocol dispatch (symbols, references, diagnostics, definition, hover) |
| **`ListMcpResources`, `ReadMcpResource`, `McpAuth`, `MCP`** | MCP tool surface (backed by McpToolRegistry) |

---

## 4. Commands / Slash Commands (`rust/crates/commands/src/`)

### ❌ NOT Implemented in Go

| Feature | Details |
|---|---|
| **Slash command handlers** | `/plugin`, `/session`, `/compact`, `/lane` — all missing |
| **Plugin install/enable/disable/uninstall flow** | Delegated to `PluginManager` methods |

---

## 5. Telemetry / Tracing (`rust/crates/telemetry/src/`)

### ❌ NOT Implemented in Go

| Feature | Details |
|---|---|
| **SessionTracer** | Turn-level telemetry recording (turn_started, assistant_iteration_completed, tool_execution_started/finished, turn_completed, turn_failed) |
| **TelemetryEvent / MemoryTelemetrySink** | Event types and in-memory sink for testing |

---

## 6. CLI Frontend (`rust/crates/rusty-claude-cli/src/`)

### ✅ Partially Implemented in Go

| Rust Module | Go Equivalent | Missing |
|---|---|---|
| `main.rs` | `go/cmd/tastecode/main.go` | Full CLI flag parsing, subcommand routing |
| `input.rs` | `go/internal/cli/input.go` | — |
| `render.rs` | `go/internal/cli/render.go` | — |
| `tui/layout.rs` | `go/internal/tui/layout.go` | — |
| `tui/render.rs` (via theme) | `go/internal/tui/theme.go`, `render.go` | Gradient header, diff viewer, pager, search, session picker, short assistant stream, status bar, thinking line, tool block, turn summary |

### ❌ NOT Implemented in Go (TUI submodules)

| Rust TUI Module | Feature |
|---|---|
| `tui/diff_viewer.rs` | Interactive diff viewer |
| `tui/gradient_header.rs` | Gradient-styled header rendering |
| `tui/pager.rs` | Scrollable content pager |
| `tui/search.rs` | In-TUI text search |
| `tui/session_picker.rs` | Session selection UI |
| `tui/short_assistant_stream.rs` | Compact assistant message display |
| `tui/status_bar.rs` | Status bar with mode/branch indicators |
| `tui/streaming.rs` | Streaming response rendering |
| `tui/thinking_line.rs` | Thinking/reasoning indicator |
| `tui/tool_block.rs` | Tool use/result block rendering |
| `tui/turn_summary.rs` | Turn summary display |

---

## 7. Session Management (`rust/crates/runtime/src/session.rs`)

### ✅ Partially Implemented in Go

| Rust Module | Go Equivalent | Missing |
|---|---|---|
| `session.go` (Session struct, messages) | `go/internal/session/session.go` | Message role types, content blocks, fork support |
| `store.go` (persistence) | `go/internal/session/store.go` | JSONL persistence format, load/save |

### ❌ NOT Implemented in Go

| Feature | Details |
|---|---|
| **Session compaction with token estimation** | `estimate_session_tokens()`, `should_compact()` |
| **Session fork/branch** | `SessionFork` with parent_session_id + branch_name |
| **ConversationMessage types** | User, Assistant (with ContentBlocks), Tool result messages |

---

## 8. Git Workflow (`rust/crates/runtime/src/`)

### ✅ Implemented in Go

| Rust Module | Go Equivalent | Notes |
|---|---|---|
| `branch_lock.rs` | `go/internal/git/branch_lock.go` | Branch lock collision detection |
| `stale_branch.rs` (partial) | `go/internal/git/stale_branch.go`, `context.go` | Stale branch policy + context |

### ❌ NOT Implemented in Go

| Feature | Details |
|---|---|
| **Stale base commit checking** | `check_base_commit()`, `resolve_expected_base()` from `stale_base.rs` |
| **Lane event system** | Full lane event tracking with dedup, fingerprinting, provenance |

---

## Summary: Feature Gap by Category

| Category | Rust LOC | Go Status | Gap |
|---|---|---|---|
| **Core conversation loop** | ~1900 (conversation.rs) | ✅ Implemented | None |
| **Hooks system** | ~1100 (hooks.rs) | ⚠️ Skeleton | Hook progress reporter, context propagation |
| **Permissions** | ~340 + 357 (permissions + enforcer) | ✅ Implemented | PermissionEnforcer check_with_required_mode |
| **Bash execution** | ~700 (bash.rs) + 1004 (validation) | ⚠️ Partial | Async runtime, bg reaper, timeout, sandbox, all 6 validation submodules |
| **File operations** | ~1055 (file_ops.rs) | ⚠️ Partial | glob_search, grep_search, edit_file, binary detection, path traversal guards |
| **Session management** | ~744 + session_control | ⚠️ Skeleton | Forking, JSONL persistence, compaction integration |
| **Config system** | ~2100 (config.rs) | ✅ Implemented | Config loading with precedence chain |
| **Compaction** | ~1044 (compact.rs) | ⚠️ Partial | Token estimation, aggressive compaction |
| **MCP lifecycle** | ~406 + 500+ (mcp_tool_bridge + mcp_stdio) | ✅ Skeleton | Full protocol handshake, JSON-RPC, transport layer |
| **Task/Team/Cron registries** | ~1100 combined | ❌ Missing | All three registries and their tool dispatchers |
| **LSP client** | ~829 (lsp_client.rs) | ❌ Missing | Full LSP action dispatch |
| **Policy engine** | ~600+ (policy_engine.rs) | ⚠️ Skeleton | Lane governance, reconciliation logic |
| **Plugin lifecycle** | ~400+ (plugin_lifecycle.rs) | ✅ Implemented | Plugin discovery + healthcheck |
| **OAuth** | ~300+ (oauth.rs) | ✅ Implemented | PKCE, token exchange, credential storage |
| **Sandbox** | ~385 (sandbox.rs) | ❌ Missing | unshare probing, container detection |
| **Recovery recipes** | ~400+ (recovery_recipes.rs) | ❌ Missing | Failure scenario handling |
| **Remote/proxy** | ~200+ (remote.rs) | ❌ Missing | Upstream proxy bootstrap |
| **Prompt building** | ~300+ (prompt.rs) | ❌ Missing | System prompt assembly with context |
| **API providers** | ~800+ (api crate) | ⚠️ Skeleton | Anthropic/OpenAI provider implementations |
| **TUI submodules** | ~1500+ (tui/*) | ⚠️ Partial | Diff viewer, pager, search, streaming, tool blocks, status bar |
| **Slash commands** | ~200+ (commands crate) | ❌ Missing | All slash command handlers |
| **Telemetry/tracing** | ~100+ (telemetry crate) | ❌ Missing | Session tracer, event recording |

---

## Critical Missing Features (Must-Have for Parity)

These features are required to match the Rust implementation's core functionality:

1. **Bash validation** — 6 submodules (1004 LOC): readOnlyValidation, destructiveCommandWarning, modeValidation, sedValidation, pathValidation, commandSemantics
2. **Task/Team/Cron registries** (~1100 LOC combined) — in-memory lifecycle management with thread-safe CRUD
3. **LSP client dispatch** (~829 LOC) — symbols, references, diagnostics, definition, hover actions
4. **Full file operations** (glob_search, grep_search, edit_file with structured patches)
5. **Session persistence** — JSONL save/load, session forking/branching
6. **Token estimation & aggressive compaction** — oversized message handling
7. **Sandbox execution** — unshare capability probing, container detection
8. **Policy engine** — lane governance, reconciliation, green contract enforcement
9. **Recovery recipes** — failure scenario handling with escalation policies
10. **API provider implementations** — Anthropic and OpenAI-compatible clients
11. **MCP protocol layer** — JSON-RPC transport, tool discovery, resource listing
12. **Telemetry/tracing** — session-level event recording
