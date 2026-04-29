# TasteCode Go Migration Roadmap

**Generated:** 2026-04-21  
**Source branch:** `go` (Rust) → `go` (Go)  
**Status:** Phase 5 Complete — Policy Engine & Recovery Recipes ✅ | Remaining: Phases 6–12  

---

## Executive Summary

| Metric | Value |
|--------|-------|
| Total Rust modules analyzed | ~50 source files across 7 crates |
| Go source files | 48 `.go` files |
| Features fully ported | ~25% |
| Partially ported (skeleton) | ~15% |
| **NOT yet in Go** | **~60%** |

This roadmap defines the phased migration of all remaining Rust features into Go to achieve complete feature parity.

---

## Phase 1: Core Tool Implementations ⭐ CRITICAL PATH

### 1.1 Bash Validation (1004 LOC)
**Priority:** P0 — Required for safe command execution  
**Rust source:** `rust/crates/runtime/src/bash_validation.rs`  
**Go target:** `go/internal/tools/bash_validation.go`  

| Submodule | Key Types/Functions | Description |
|-----------|---------------------|-------------|
| `readOnlyValidation` | `ReadOnlyValidator`, `isReadonlyCommand()` | Classify commands as read-only (cat, ls, grep --count, etc.) |
| `destructiveCommandWarning` | `DestructiveCommandChecker`, `classifyRiskLevel()` | Detect rm, mv, dd, truncate and emit warnings |
| `modeValidation` | `ModeValidator`, `checkPermissionMode()` | Validate against current PermissionMode (ReadOnly/WorkspaceWrite/DangerFullAccess) |
| `sedValidation` | `SedValidator`, `validateSedCommand()` | Check sed in-place editing flags (-i, -e with write) |
| `pathValidation` | `PathValidator`, `validatePathsInCommand()` | Extract file paths from command args and validate existence/accessibility |
| `commandSemantics` | `CommandIntentClassifier`, `classifyIntent()` | Classify intent: read/write/execute/delete/move/copy/chmod/chown |

**Acceptance Tests:**
- [ ] All 6 validation submodules compile and pass unit tests
- [ ] Read-only commands pass through without warnings in any mode
- [ ] Destructive commands (rm, mv) trigger warnings in WorkspaceWrite mode
- [ ] Commands requiring DangerFullAccess are blocked in ReadOnly/WorkspaceWrite modes
- [ ] sed -i commands are flagged as destructive
- [ ] Path extraction correctly identifies files in complex command strings

### 1.2 File Operations Completion (~600 LOC to add)
**Priority:** P0 — Core tool functionality  
**Rust source:** `rust/crates/runtime/src/file_ops.rs` (1055 LOC)  
**Go target:** `go/internal/tools/file_ops.go`  

| Feature | Rust Implementation | Go Status | Gap |
|---------|---------------------|-----------|-----|
| ReadFile | Binary detection, size limits, NUL-byte check | ✅ Implemented | None |
| WriteFile | Size validation, atomic writes | ✅ Implemented | None |
| EditFile | Structured patch hunks, diff generation | ⚠️ Skeleton | Full hunk parsing, unified diff format, context lines |
| GlobSearch | WalkDir with pattern matching | ❌ Missing | Recursive glob with fnmatch-style patterns |
| GrepSearch | Chunked grep with regex assembly | ❌ Missing | Multi-line regex, context lines (-A/-B/-C), file filtering |

**Acceptance Tests:**
- [ ] EditFile correctly applies structured patch hunks to existing files
- [ ] GlobSearch matches patterns like `**/*.go`, `src/**/*.rs` recursively
- [ ] GrepSearch supports -n (line numbers), -A/-B/-C (context lines) flags
- [ ] Binary file detection prevents reading non-text files (>10% NUL bytes)
- [ ] Path traversal guards prevent accessing files outside workspace root

---

## Phase 2: Session Management & Persistence

### 2.1 Session Persistence (~400 LOC)
**Priority:** P1 — Required for session recovery  
**Rust source:** `rust/crates/runtime/src/session.rs` (744 LOC) + `session_control.rs`  
**Go target:** `go/internal/session/persistence.go`, `go/internal/session/fork.go`  

| Feature | Key Types/Functions | Description |
|---------|---------------------|-------------|
| JSONL persistence | `SessionStore::save()`, `load()` | Append-only JSON Lines format for conversation history |
| Session fork | `SessionFork { parent_session_id, branch_name }` | Create branched sessions from existing conversations |
| Message types | `ConversationMessage { role, content_blocks[] }` | User/Assistant/Tool message with structured ContentBlock variants |

**Acceptance Tests:**
- [ ] Sessions save to JSONL file on each turn completion
- [ ] Sessions load correctly from disk (handles partial/corrupt files)
- [ ] Session fork creates new session_id with parent reference
- [ ] Forked sessions inherit conversation history up to fork point

### 2.2 Token Estimation & Aggressive Compaction (~800 LOC)
**Priority:** P1 — Required for long conversations  
**Rust source:** `rust/crates/runtime/src/compact.rs` (1044 LOC)  
**Go target:** `go/internal/compact/token_estimator.go`, `go/internal/compact/aggressive.go`  

| Feature | Key Types/Functions | Description |
|---------|---------------------|-------------|
| Token estimation | `estimate_tokens(text: &str) -> usize` | Approximate token count from text (char ratio heuristic) |
| Aggressive compaction | `compact_oversized_messages(messages[])` | Compress messages exceeding context window limits |
| Continuation messages | `generate_continuation_message()` | Create summary messages for compacted content |

**Acceptance Tests:**
- [ ] Token estimation within ±15% of actual tokenizers (gpt2, cl100k)
- [ ] Oversized messages are compressed to target size with minimal information loss
- [ ] Continuation messages preserve semantic meaning of compacted content
- [ ] Compaction preserves tool call results and user messages intact

---

## Phase 3: MCP Protocol Layer (~1500 LOC)

### 3.1 JSON-RPC Transport & Protocol Handshake
**Priority:** P2 — Required for external tool integration  
**Rust source:** `rust/crates/runtime/src/mcp_stdio.rs` (1028 LOC), `mcp_client.rs`, `mcp_lifecycle_hardened.rs`  
**Go target:** `go/internal/mcp/transport.go`, `go/internal/mcp/handshake.go`, `go/internal/mcp/lifecycle.go`  

| Feature | Key Types/Functions | Description |
|---------|---------------------|-------------|
| JSON-RPC types | `JsonRpcRequest { id, method, params }`, `JsonRpcResponse { id, result, error }` | Standard JSON-RPC 2.0 message format |
| Stdio transport | `McpStdioProcess { stdin, stdout, stderr }` | Spawn child process and communicate via pipes |
| Protocol handshake | `initialize()`, `list_tools()`, `list_resources()` | MCP server initialization sequence |
| Lifecycle state machine | `McpLifecycleValidator`, phases: Discovered → Initializing → Ready/Failed | State transitions with error handling |

**Acceptance Tests:**
- [ ] JSON-RPC messages serialize/deserialize correctly (round-trip)
- [ ] Stdio transport spawns process and establishes bidirectional communication
- [ ] Protocol handshake completes within 5 seconds for valid MCP servers
- [ ] Lifecycle state machine transitions through all phases correctly
- [ ] Failed servers are reported via `McpDegradedReport`

---

## Phase 4: Task/Team/Cron Registries (~1100 LOC)

### 4.1 Thread-Safe In-Memory CRUD
**Priority:** P2 — Required for multi-agent orchestration  
**Rust source:** `rust/crates/runtime/src/task_registry.rs` (635 LOC), `team_cron_registry.rs` (506 LOC)  
**Go target:** `go/internal/registry/task.go`, `go/internal/registry/team.go`, `go/internal/registry/cron.go`  

| Feature | Key Types/Functions | Description |
|---------|---------------------|-------------|
| TaskRegistry | `TaskStatus { Pending, Running, Completed, Failed }`, CRUD operations | Thread-safe task lifecycle management with team assignment |
| TeamRegistry | `Team { id, members[], status }` | Team creation/deletion with member management |
| CronRegistry | `CronEntry { schedule, prompt, next_run }` | Scheduled recurring task execution |

**Acceptance Tests:**
- [ ] Task CRUD operations are thread-safe (concurrent access test)
- [ ] Tasks transition through status states correctly
- [ ] Teams can be created with multiple members and deleted cleanly
- [ ] Cron entries fire at correct intervals (±1 second tolerance)
- [ ] All registries support serialization for persistence

---

## Phase 5: Policy Engine & Recovery Recipes (~1000 LOC)

### 5.1 Lane Governance & Reconciliation
**Priority:** P2 — Required for multi-lane workflow  
**Rust source:** `rust/crates/runtime/src/policy_engine.rs` (~600 LOC), `lane_events.rs`, `stale_base.rs`  
**Go target:** `go/internal/policy/engine.go`, `go/internal/policy/lane_governance.go`  

| Feature | Key Types/Functions | Description |
|---------|---------------------|-------------|
| PolicyEngine | `PolicyRule { lane, action, conditions }` | Rule-based policy evaluation for lanes |
| LaneBlocker | `LaneStatus { Active, Blocked, Merged }`, block reasons | Prevent operations on blocked lanes |
| GreenLevel | `GreenContract { requirements[], status }` | Define and verify green contract compliance |
| ReconcileReason | `ReconciliationResult { actions[], conflicts[] }` | Automatic reconciliation of policy violations |

### 5.2 Recovery Recipes (~400 LOC)
**Priority:** P3 — Nice-to-have for resilience  
**Rust source:** `rust/crates/runtime/src/recovery_recipes.rs`  
**Go target:** `go/internal/recovery/recipes.go`  

| Feature | Key Types/Functions | Description |
|---------|---------------------|-------------|
| RecoveryRecipe | `FailureScenario { name, steps[] }`, `EscalationPolicy` | Define recovery procedures for common failure modes |

**Acceptance Tests:**
- [ ] Policy rules evaluate correctly against lane state
- [ ] Blocked lanes prevent all operations until unblocked
- [ ] Reconciliation identifies and resolves conflicts automatically
- [ ] Recovery recipes execute step sequences on specified failures

---

## Phase 6: API Provider Implementations (~800 LOC)

### 6.1 Anthropic & OpenAI-Compatible Clients
**Priority:** P2 — Required for LLM communication  
**Rust source:** `rust/crates/api/src/providers/anthropic.rs`, `openai_compat.rs`  
**Go target:** `go/internal/api/provider_anthropic.go`, `go/internal/api/provider_openai.go`  

| Feature | Key Types/Functions | Description |
|---------|---------------------|-------------|
| Anthropic client | `AnthropicClient { api_key, model }`, streaming support | Message format conversion, event stream parsing |
| OpenAI-compatible | `OpenAiCompatibleClient { base_url, api_key }` | Adapter for any OpenAI-compatible endpoint |
| Prompt cache | `PromptCacheKey { content_hash, expires_at }` | Cache key management for prompt caching feature |

**Acceptance Tests:**
- [ ] Anthropic client sends correct message format and receives streaming responses
- [ ] OpenAI-compatible client works with any compatible endpoint (e.g., local LLMs)
- [ ] Prompt cache keys are generated correctly and expire as expected
- [ ] Error handling matches provider-specific error formats

---

## Phase 7: LSP Client Dispatch (~829 LOC)

### 7.1 Language Server Protocol Integration
**Priority:** P3 — Nice-to-have for code intelligence  
**Rust source:** `rust/crates/runtime/src/lsp_client.rs` (829 LOC)  
**Go target:** `go/internal/tools/lsp.go`  

| Feature | Key Types/Functions | Description |
|---------|---------------------|-------------|
| LSP actions | `Symbols`, `References`, `Diagnostics`, `Definition`, `Hover` | Dispatch LSP requests to language servers |

**Acceptance Tests:**
- [ ] All 5 LSP action types execute correctly against a running language server
- [ ] Results are formatted and returned in tool-callable format
- [ ] Timeout handling prevents hanging on unresponsive servers

---

## Phase 8: Telemetry & Tracing (~100 LOC)

### 8.1 Session-Level Event Recording
**Priority:** P3 — Nice-to-have for observability  
**Rust source:** `rust/crates/telemetry/src/session_tracer.rs`, `event_types.go`  
**Go target:** `go/internal/telemetry/tracer.go`  

| Feature | Key Types/Functions | Description |
|---------|---------------------|-------------|
| SessionTracer | `TurnEvent { turn_id, events[] }`, `MemoryTelemetrySink` | Record turn-level telemetry for debugging/analytics |

**Acceptance Tests:**
- [ ] All event types (turn_started, tool_execution_*, turn_completed) are recorded
- [ ] Memory sink stores events in-memory for testing
- [ ] Events can be queried by turn_id and filtered by type

---

## Phase 9: Sandbox Execution (~385 LOC)

### 9.1 Container Isolation Probing
**Priority:** P4 — Nice-to-have for security  
**Rust source:** `rust/crates/runtime/src/sandbox.rs` (385 LOC)  
**Go target:** `go/internal/tools/sandbox.go`  

| Feature | Key Types/Functions | Description |
|---------|---------------------|-------------|
| SandboxConfig | `LinuxSandboxCommand { unshare_flags }`, capability probing | Detect and use Linux namespace isolation for command execution |

**Acceptance Tests:**
- [ ] Capability probing correctly detects available sandbox features
- [ ] Container environment detection works on Linux/macOS/Windows
- [ ] Sandbox commands execute with reduced privileges when possible

---

## Phase 10: TUI Submodules (~1500 LOC)

### 10.1 Interactive UI Components
**Priority:** P4 — Nice-to-have for UX  
**Rust source:** `rust/crates/rusty-claude-cli/src/tui/` (11 files, ~1500 LOC)  
**Go target:** `go/internal/tui/diff_viewer.go`, `pager.go`, `search.go`, etc.  

| Component | Description |
|-----------|-------------|
| DiffViewer | Interactive diff viewer with navigation |
| Pager | Scrollable content pager |
| Search | In-TUI text search with highlighting |
| SessionPicker | Session selection UI |
| ShortAssistantStream | Compact assistant message display |
| StatusBar | Status bar with mode/branch indicators |
| StreamingRenderer | Streaming response rendering |
| ThinkingLine | Thinking/reasoning indicator |
| ToolBlock | Tool use/result block rendering |
| TurnSummary | Turn summary display |

**Acceptance Tests:**
- [ ] All TUI components render correctly in terminal
- [ ] Navigation and interaction work as expected
- [ ] Components handle edge cases (empty content, very long text)

---

## Phase 11: Slash Commands (~200 LOC)

### 11.1 Command Handlers
**Priority:** P4 — Nice-to-have for convenience  
**Rust source:** `rust/crates/commands/src/`  
**Go target:** `go/internal/cli/slash_commands.go`  

| Command | Description |
|---------|-------------|
| `/plugin` | Plugin install/enable/disable/uninstall flow |
| `/session` | Session management (list, switch, delete) |
| `/compact` | Trigger manual compaction |
| `/lane` | Lane operations (status, merge, delete) |

**Acceptance Tests:**
- [ ] All slash commands parse and execute correctly
- [ ] Commands provide appropriate feedback to user
- [ ] Error handling for invalid command arguments

---

## Phase 12: Remote/Proxy & Prompt Building (~500 LOC)

### 12.1 Upstream Proxy Bootstrap
**Priority:** P4 — Nice-to-have for distributed setups  
**Rust source:** `rust/crates/runtime/src/remote.rs` (~200 LOC), `prompt.rs` (~300 LOC)  
**Go target:** `go/internal/remote/proxy.go`, `go/internal/prompt/builder.go`  

| Feature | Key Types/Functions | Description |
|---------|---------------------|-------------|
| RemoteSessionContext | `UpstreamProxyBootstrap { proxy_url, token }` | Detect and connect to upstream proxy for distributed sessions |
| SystemPromptBuilder | `ProjectContext`, `ContextFile` | Assemble system prompt with OS/git/project info |

**Acceptance Tests:**
- [ ] Proxy detection works in common environments (GitHub Codespaces, etc.)
- [ ] System prompt includes accurate project context and git information

---

## Implementation Order & Dependencies

```
Phase 1 (Bash Validation + File Ops) ──┐
                                        ├──→ Phase 2 (Session Mgmt) ──→ Phase 3 (MCP)
                                        │                                 │
Phase 4 (Task/Team/Cron Registries) ────┼─────────────────────────────────→ Phase 5 (Policy Engine)
                                        │
Phase 6 (API Providers) ────────────────┼─────────────────────────────────→ Phase 7 (LSP Client)
                                        │                                 │
Phase 8 (Telemetry) ────────────────────┼─────────────────────────────────→ Phase 9 (Sandbox)
                                        │                                 │
Phase 10 (TUI Submodules) ──────────────┼─────────────────────────────────→ Phase 11 (Slash Commands)
                                        │                                 │
Phase 12 (Remote/Prompt Building) ──────┴─────────────────────────────────→ Final Integration Testing
```

**Critical Path:** Phases 1 → 2 → 3 → 4 → 5 → 6  
These phases must be completed in order as each depends on the previous.

---

## Verification Checklist

### Pre-Migration
- [ ] All Rust tests pass (`cargo test --workspace`)
- [ ] Current Go code compiles and passes tests
- [ ] PARITY.md is up to date with current status

### Per Phase
- [ ] New Go code compiles without warnings (`go build ./...`)
- [ ] Unit tests cover all new functionality (≥80% coverage)
- [ ] Integration tests verify end-to-end behavior
- [ ] Documentation updated for new/changed APIs
- [ ] No regressions in existing functionality

### Post-Migration
- [ ] All Rust features have Go equivalents (verified against PARITY.md)
- [ ] Feature parity score ≥ 95% (minor TUI differences acceptable)
- [ ] Performance benchmarks show no significant regression vs Rust
- [ ] Security audit completed for all new code paths

---

## Notes

1. **Branch naming:** Follow `claude/<zone>/<short-description>` convention  
2. **Early branch push:** Push branches immediately with WIP marker commit  
3. **Draft PRs:** Create draft PRs as soon as work starts to signal progress  
4. **No direct main pushes:** All changes go through feature branches and PRs  
5. **Follow this roadmap:** Do not skip phases or implement out-of-order
