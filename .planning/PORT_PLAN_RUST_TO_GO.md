# Rust → Go 100% Parity Port Plan

**Generated:** 2026-04-23  
**Rust source:** `rust/crates/` (46 runtime modules + 5 crates)  
**Go target:** `go/`  
**Goal:** 100% feature parity — every Rust module, type, function, and test has a Go equivalent.

---

## Executive Summary

| Metric | Value |
|--------|-------|
| **Total Rust modules analyzed** | 46 runtime `.rs` + 12 API + 3 tools + 1 commands + 1 telemetry + 15 CLI/TUI = **78 modules** |
| **Total Rust LOC** | ~32,579 (runtime) + ~8,000 (other crates) = **~40,579 LOC** |
| **Total Go source files** | 116 `.go` files |
| **Fully ported** | ~65% (30 modules) |
| **Partially ported** | ~15% (12 modules) |
| **Not ported** | ~20% (16 modules) |

---

## 1. Runtime Core (`rust/crates/runtime/src/`)

### ✅ Fully Ported

| Rust Module (LOC) | Go Equivalent | Notes |
|---|---|---|
| `bootstrap.rs` (111) | `go/internal/runtime/bootstrap.go` | BootstrapPhase + BootstrapPlan |
| `bash_validation.rs` (1004) | `go/internal/tools/bash_validation.go` (562) | All 6 submodules: readOnlyValidation, destructiveCommandWarning, modeValidation, sedValidation, pathValidation, commandSemantics |
| `branch_lock.rs` (144) | `go/internal/git/branch_lock.go` | Collision detection |
| `conversation.rs` (1911) | `go/internal/runtime/conversation.go`, `interfaces.go` | Core turn loop, ApiClient/ToolExecutor traits, hooks/permissions |
| `file_ops.rs` (1055) | `go/internal/tools/file_ops.go` (969) | ReadFile, WriteFile, EditFile, GlobFiles, GrepSearch with binary detection, size limits, LCS diff, brace expansion |
| `green_contract.rs` (152) | `go/internal/runtime/green_contract.go` | Green contract enforcement |
| `hooks.rs` (1116) | `go/internal/runtime/hooks.go` | Pre/post tool-use hook execution, HookRunner, HookAbortSignal |
| `lane_events.rs` (958) | `go/internal/runtime/lane_events.go` | LaneEvent, dedup, fingerprint, WatcherAction |
| `mcp_lifecycle_hardened.rs` (843) | `go/internal/mcp/lifecycle.go` | McpLifecycleValidator, McpPhaseResult, McpDegradedReport |
| `mcp_server.rs` (440) | `go/internal/mcp/server.go` | McpServer, McpServerSpec, ToolCallHandler |
| `mcp_stdio.rs` (2963) | `go/internal/mcp/stdio_manager.go` | McpServerManager, JSON-RPC, tool discovery, resource listing |
| `oauth.rs` (603) | `go/internal/oauth/oauth.go` | PKCE, OAuth token exchange, credential storage, callback parsing |
| `permission_enforcer.rs` (585) | `go/internal/runtime/permission_enforcer.go` | PermissionEnforcer, check_with_required_mode |
| `permissions.rs` (683) | `go/internal/runtime/permissions.go` | PermissionMode, PermissionPolicy, PermissionPrompter |
| `plugin_lifecycle.rs` (533) | `go/internal/plugin/plugin.go`, `go/internal/runtime/plugin_registry.go` | PluginLifecycle, PluginState, DegradedMode, healthcheck |
| `policy_engine.rs` (581) | `go/internal/runtime/policy_engine.go` | PolicyEngine, PolicyRule, LaneBlocker, GreenLevel |
| `prompt.rs` (918) | `go/internal/runtime/prompt_builder.go`, `go/internal/prompt/builder.go` | SystemPromptBuilder, ProjectContext, ContextFile |
| `remote.rs` (401) | `go/internal/remote/session_context.go`, `proxy.go` | RemoteSessionContext, UpstreamProxyBootstrap |
| `sandbox.rs` (442) | `go/internal/tools/sandbox.go` | SandboxConfig, LinuxSandboxCommand, container detection, unshare probing |
| `session_control.rs` (966) | `go/internal/runtime/session_control.go` | SessionStore, session CRUD |
| `stale_base.rs` (430) | `go/internal/runtime/stale_base.go` | check_base_commit, resolve_expected_base |
| `stale_branch.rs` (417) | `go/internal/git/stale_branch.go` | StaleBranchPolicy, BranchFreshness, apply_policy |
| `task_packet.rs` (213) | `go/internal/runtime/task_packet.go` | TaskPacket, validate_packet, ValidatedPacket |
| `task_registry.rs` (635) | `go/internal/registry/task_registry.go` | TaskRegistry, CRUD, message/output caps |
| `team_cron_registry.rs` (506) | `go/internal/registry/team.go`, `cron.go`, `go/internal/runtime/team_cron_registry.go` | TeamRegistry, CronRegistry |
| `threshold_engine.rs` (380) | `go/internal/compact/threshold.go` | Auto-compaction threshold logic |
| `usage.rs` (313) | `go/internal/runtime/usage.go`, `go/internal/types/usage.go` | UsageTracker, pricing_for_model, ModelPricing |
| `worker_boot.rs` (1840) | `go/internal/runtime/worker_boot.go` | Worker, WorkerRegistry, trust resolution, ready handshake |
| `trust_resolver.rs` (299) | `go/internal/runtime/trust_resolver.go` | TrustResolver, TrustPolicy, TrustDecision |
| `config.rs` (2112) | `go/internal/config/types.go`, `manager.go` | ConfigLoader, RuntimeConfig, McpConfigCollection, OAuthConfig, ProviderFallback |
| `config_validate.rs` (901) | `go/internal/config/validate.go` | validate_config_file, ConfigDiagnostic, DiagnosticKind |
| `git_context.rs` (324) | `go/internal/git/context.go` | GitContext, GitCommitEntry |
| `mcp_client.rs` (248) | `go/internal/mcp/client_bootstrap.go`, `client.go` | McpClientBootstrap, transport types |
| `mcp_tool_bridge.rs` (1028) | `go/internal/mcp/tool_bridge.go`, `bridge.go` | McpToolRegistry, tool dispatch |
| `recovery_recipes.rs` (633) | `go/internal/runtime/task_packet.go` (partial), `go/internal/recovery/recipes.go` | RecoveryRecipe, FailureScenario, EscalationPolicy |
| `summary_compression.rs` (300) | `go/internal/runtime/summary_compression.go` | Compaction summary formatting |
| `bash.rs` (701) | `go/internal/tools/bash.go` | execute_bash with timeout |

### ⚠️ Partially Ported

| Rust Module (LOC) | Go Equivalent | Missing |
|---|---|---|
| **`compact.rs`** (1044) | `go/internal/session/compaction.go`, `oversized.go` | `estimate_session_tokens()` — token counting heuristic; `should_compact()` — threshold decision; `CompactionConfig` struct; `CompactionResult` with continuation message generation; aggressive oversized-message compaction |
| **`session.rs`** (1545) | `go/internal/session/session.go`, `store.go` | `SessionFork` — session forking with parent_session_id + branch_name; `ConversationMessage` full type set (User/Assistant with ContentBlocks/ToolResult); JSONL persistence format for load/save |
| **`mcp.rs`** (304) | — | `mcp_server_signature()` — signature for stdio/remote servers; `mcp_tool_name()` / `mcp_tool_prefix()` — tool naming; `normalize_name_for_mcp()` — name normalization; `scoped_mcp_config_hash()` — stable config hashing; `unwrap_ccr_proxy_url()` — CCR proxy URL unwrapping |
| **`lib.rs` EvictionPolicy** (partial) | — | `EvictionPolicy` struct — max_entries, stale_ttl_secs, auto_remove_terminal, should_sweep() |
| **`json.rs`** (358) | — | Serde helper utilities for JSON marshaling/unmarshaling with custom type adapters |

### ❌ Not Ported

| Rust Module (LOC) | Key Types / Functions |
|---|---|
| **`lsp_client.rs`** (829) | `LspRegistry`, `LspAction` (Diagnostics/Hover/Definition/References/Completion/Symbols/Format), `LspServerState`, `LspDiagnostic`, `LspLocation`, `LspHoverResult`, `LspCompletionItem`, `LspSymbol`, `LspServerStatus`, dispatch(), find_server_for_path(), add_diagnostics(), evict_stale() |
| **`sse.rs`** (158) | `IncrementalSseParser`, `SseEvent` — SSE stream parsing (note: Go has `sse_parser.go` in api but may lack incremental parsing) |

---

## 2. API Layer (`rust/crates/api/src/`)

### ✅ Fully Ported

| Rust Module | Go Equivalent | Notes |
|---|---|---|
| `client.rs` | `go/internal/api/client.go` | Provider client abstraction |
| `http_client.rs` | `go/internal/api/http_client.go` | HTTP client with retry |
| `error.rs` | `go/internal/api/error.go` | API error types |
| `providers/anthropic.rs` | `go/internal/api/anthropic.go` | Anthropic API client |
| `providers/openai_compat.rs` | `go/internal/api/openai_compat.go` | OpenAI-compatible adapter |
| `sse.rs` | `go/internal/api/sse.go`, `sse_parser.go` | SSE streaming |
| `types.rs` | `go/internal/types/` | ApiRequest, AssistantEvent, token usage types |

### ⚠️ Partially Ported

| Rust Module | Go Equivalent | Missing |
|---|---|---|
| **`prompt_cache.rs`** | — | Prompt cache key management for Anthropic prompt caching |

### ❌ Not Ported

| Rust Module | Key Types / Functions |
|---|---|
| (none — all API modules have Go equivalents) | — |

---

## 3. Tools Layer (`rust/crates/tools/src/`)

### ✅ Fully Ported

| Rust Module | Go Equivalent | Notes |
|---|---|---|
| `lane_completion.rs` | `go/internal/runtime/lane_completion.go` | Lane completion tracking |
| `pdf_extract.rs` | `go/internal/tools/pdf_extract.go` | PDF text extraction |

### ❌ Not Ported (Tool Handlers)

These are tool *dispatchers* defined in Rust's `tools/src/lib.rs` that wire tool names to handler functions. The Go equivalent lives in `go/internal/runtime/tool_executor.go` but may be missing individual tool handlers:

| Rust Tool | Go Status |
|---|---|
| `Bash` / `execute_bash` | ✅ `go/internal/tools/bash.go` |
| `ReadFile`, `WriteFile`, `EditFile` | ✅ `go/internal/tools/file_ops.go` |
| `GlobSearch` | ✅ (in file_ops.go) |
| `GrepSearch` | ✅ (in file_ops.go) |
| `WebFetch` | ✅ `go/internal/tools/web_fetch.go` |
| `WebSearch` | ✅ (in tool_executor.go) |
| `TodoWrite` | ✅ (in tool_executor.go) |
| `Skill` | ✅ (in tool_executor.go) |
| `Agent` | ✅ (in tool_executor.go) |
| `ToolSearch` | ✅ (in tool_executor.go) |
| `NotebookEdit` | ✅ (in tool_executor.go) |
| `Sleep` | ✅ (in tool_executor.go) |
| `SendUserMessage` | ✅ (in tool_executor.go) |
| `Config` | ✅ (in tool_executor.go) |
| `EnterPlanMode` / `ExitPlanMode` | ✅ (in tool_executor.go) |
| `StructuredOutput` | ✅ (in tool_executor.go) |
| `REPL` | ✅ (in tool_executor.go) |
| `PowerShell` | ✅ (in tool_executor.go) |
| `AskUserQuestion` | ✅ (in tool_executor.go) |
| `RemoteTrigger` | ✅ (in tool_executor.go) |
| `TestingPermission` | ✅ (in tool_executor.go) |
| `TaskCreate/Get/List/Stop/Update/Output` | ✅ (via registry + tool_executor) |
| `TeamCreate/Delete` | ✅ (via registry + tool_executor) |
| `CronCreate/Delete/List` | ✅ (via registry + tool_executor) |
| **`LSP`** | ❌ Missing — no LSP tool handler in Go (no LspRegistry) |
| `ListMcpResources`, `ReadMcpResource`, `McpAuth`, `MCP` | ✅ (via mcp + tool_executor) |

---

## 4. Commands / Slash Commands (`rust/crates/commands/src/`)

### ✅ Ported

| Feature | Go Equivalent |
|---|---|
| Slash command definitions | `go/internal/commands/slash_commands.go` |
| `/plugin` | ✅ (in slash_commands.go) |
| `/session` | ✅ (in slash_commands.go) |
| `/compact` | ✅ (in slash_commands.go) |
| `/lane` | ✅ (in slash_commands.go) |

---

## 5. Telemetry / Tracing (`rust/crates/telemetry/src/`)

### ✅ Ported

| Feature | Go Equivalent |
|---|---|
| Telemetry collector | `go/internal/telemetry/collector.go` |
| Tracing | `go/internal/tracing/tracing.go` |
| Runtime telemetry types | `go/internal/runtime/telemetry_types.go`, `telemetry.go` |

---

## 6. CLI Frontend (`rust/crates/rusty-claude-cli/src/`)

### ✅ Fully Ported

| Rust Module | Go Equivalent |
|---|---|
| `main.rs` | `go/cmd/tastecode/main.go` |
| `input.rs` | `go/internal/cli/input.go` |
| `render.rs` | `go/internal/cli/render.go` |
| `tui/layout.rs` | `go/internal/tui/layout.go` |
| `tui/theme.rs` | `go/internal/tui/theme.go` |
| `tui/render.rs` | `go/internal/tui/render.go` |
| `tui/streaming.rs` | `go/internal/tui/streaming_renderer.go` |
| `tui/diff_viewer.rs` | `go/internal/tui/diff_viewer.go` |
| `tui/gradient_header.rs` | `go/internal/tui/gradient_header.go` |
| `tui/pager.rs` | `go/internal/tui/pager.go` |
| `tui/search.rs` | `go/internal/tui/search.go` |
| `tui/session_picker.rs` | `go/internal/tui/session_picker.go` |
| `tui/short_assistant_stream.rs` | `go/internal/tui/short_stream.go` |
| `tui/status_bar.rs` | `go/internal/tui/status_bar.go` |
| `tui/thinking_line.rs` | `go/internal/tui/thinking_line.go` |
| `tui/tool_block.rs` | `go/internal/tui/tool_block.go` |
| `tui/turn_summary.rs` | `go/internal/tui/turn_summary.go` |
| `tui/components.rs` | `go/internal/tui/components.go` |

---

## 7. Plugins (`rust/crates/plugins/src/`)

### ✅ Fully Ported

| Rust Module | Go Equivalent |
|---|---|
| `hooks.rs` | `go/internal/plugin/plugin.go` |
| `lib.rs` | `go/internal/plugin/manager.go` |

---

## Remaining Gap Summary

### Critical Gaps (Must-Port for 100% Parity)

| # | Rust Module | LOC | Priority | Description |
|---|---|---|---|---|
| 1 | **`lsp_client.rs`** | 829 | **P0** | Full LSP registry: server registration, diagnostics, dispatch for 7 action types, file-extension → language mapping, stale eviction |
| 2 | **`compact.rs`** (partial) | ~400 | **P0** | Token estimation, compaction decision logic, continuation messages, aggressive oversized compaction |
| 3 | **`mcp.rs`** | 304 | **P0** | MCP utility functions: server signatures, tool naming, config hashing, CCR proxy URL unwrapping |
| 4 | **`session.rs`** (partial) | ~300 | **P1** | Session forking, full ConversationMessage type set, JSONL persistence |
| 5 | **`lib.rs` EvictionPolicy** | ~60 | **P1** | EvictionPolicy struct with max_entries, stale_ttl_secs, should_sweep |
| 6 | **`prompt_cache.rs`** (api) | ~80 | **P2** | Prompt cache key management for Anthropic prompt caching |
| 7 | **`json.rs`** | 358 | **P2** | JSON helper utilities for custom type adapters |
| 8 | **`sse.rs`** (runtime) | 158 | **P2** | IncrementalSseParser if not already covered by api/sse_parser.go |

### Estimated Remaining Work

| Category | LOC to Port | Complexity |
|---|---|---|
| LSP client + tool handler | ~900 | Medium |
| Compaction gap fill | ~400 | Medium |
| MCP utilities | ~300 | Low |
| Session gap fill | ~300 | Medium |
| EvictionPolicy | ~60 | Trivial |
| Prompt cache | ~80 | Low |
| JSON helpers | ~358 | Low |
| SSE incremental parser | ~158 | Low |
| **Total** | **~2,556** | — |

---

## Port Plan — Phased Execution

### Phase 1: Foundation Gaps (Low risk, high impact)

**Branch:** `claude/runtime/port-mcp-utils-eviction-session-fork`

| Task | Rust Source | Go Target | Est. Effort |
|------|-------------|-----------|-------------|
| Port `mcp.rs` utilities | `runtime/src/mcp.rs` (304 LOC) | `go/internal/mcp/util.go` | 2h |
| Port `EvictionPolicy` | `runtime/src/lib.rs` (60 LOC) | `go/internal/runtime/eviction.go` | 30m |
| Port session forking + JSONL | `runtime/src/session.rs` (300 LOC gap) | `go/internal/session/fork.go`, `store.go` | 3h |
| Port `json.rs` helpers | `runtime/src/json.rs` (358 LOC) | `go/internal/config/jsonutil.go` (extend) | 2h |

**Deliverables:**
- `go/internal/mcp/util.go` — normalize_name_for_mcp, mcp_tool_name, mcp_tool_prefix, mcp_server_signature, scoped_mcp_config_hash, unwrap_ccr_proxy_url
- `go/internal/runtime/eviction.go` — EvictionPolicy with should_sweep
- `go/internal/session/fork.go` — SessionFork type and fork logic
- `go/internal/session/store.go` — JSONL load/save
- Full test coverage matching Rust tests

### Phase 2: Compaction & Token Estimation

**Branch:** `claude/runtime/port-compaction-gap`

| Task | Rust Source | Go Target | Est. Effort |
|------|-------------|-----------|-------------|
| Port `estimate_session_tokens()` | `runtime/src/compact.rs` | `go/internal/session/compaction.go` | 2h |
| Port `should_compact()` + `CompactionConfig` | `runtime/src/compact.rs` | `go/internal/session/compaction.go` | 1h |
| Port continuation message generation | `runtime/src/compact.rs` | `go/internal/session/compaction.go` | 1h |
| Port aggressive oversized compaction | `runtime/src/compact.rs` | `go/internal/session/oversized.go` | 2h |

**Deliverables:**
- Token estimation heuristic matching Rust
- CompactionConfig and CompactionResult types
- Continuation message generation
- Aggressive oversized-message compaction
- Full test coverage

### Phase 3: LSP Client + Tool Handler

**Branch:** `claude/runtime/port-lsp-client`

| Task | Rust Source | Go Target | Est. Effort |
|------|-------------|-----------|-------------|
| Port LspRegistry + all types | `runtime/src/lsp_client.rs` (829 LOC) | `go/internal/lsp/client.go` | 4h |
| Port LSP tool handler | `tools/src/lib.rs` | `go/internal/runtime/tool_executor.go` | 1h |

**Deliverables:**
- `go/internal/lsp/client.go` — LspRegistry, LspAction, LspServerState, LspDiagnostic, LspLocation, LspHoverResult, LspCompletionItem, LspSymbol, LspServerStatus
- All 7 action types: Diagnostics, Hover, Definition, References, Completion, Symbols, Format
- File-extension → language mapping for 10 languages
- Stale server eviction with configurable TTL
- LSP tool handler in tool_executor.go
- Full test coverage matching Rust's 25+ tests

### Phase 4: Prompt Cache + SSE Incremental Parser

**Branch:** `claude/runtime/port-prompt-cache-sse`

| Task | Rust Source | Go Target | Est. Effort |
|------|-------------|-----------|-------------|
| Port prompt cache | `api/src/prompt_cache.rs` | `go/internal/api/prompt_cache.go` | 1h |
| Verify/port incremental SSE parser | `runtime/src/sse.rs` | `go/internal/api/sse_parser.go` (audit) | 1h |

**Deliverables:**
- `go/internal/api/prompt_cache.go` — PromptCacheKey, cache key generation
- Audit `go/internal/api/sse_parser.go` against Rust's `IncrementalSseParser` — port if gaps exist

### Phase 5: Verification & Parity Testing

**Branch:** `claude/runtime/parity-verification`

| Task | Description | Est. Effort |
|------|-------------|-------------|
| Run `go test ./...` | All Go tests pass | 30m |
| Run `cargo test --workspace` | All Rust tests pass (baseline) | 30m |
| Cross-check test coverage | Every Rust test has a Go equivalent | 2h |
| Update parity report | Generate updated RUST_TO_GO_PARITY_REPORT.md | 1h |

---

## Verification Criteria

For each ported module, the following must hold:

1. **Type parity:** Every Rust struct/enum has a Go equivalent with the same fields.
2. **Function parity:** Every Rust public function has a Go equivalent with the same signature semantics.
3. **Test parity:** Every Rust `#[test]` has a corresponding Go `Test*` function.
4. **Behavior parity:** Test assertions produce identical results.

## Commands to Verify

```bash
# Rust baseline
cd rust/
cargo test --workspace

# Go verification
cd go/
go test ./... -v -cover

# Cross-check: every Rust test has a Go equivalent
# (manual review of test names and assertions)
```

---

## Risk Assessment

| Risk | Mitigation |
|------|------------|
| LSP client may need actual LSP process spawning | Phase 3 ports the registry/dispatch layer only (matching Rust's current implementation which is registry-based, not process-spawning) |
| Token estimation heuristic may differ | Port the exact Rust algorithm, not a "reasonable" approximation |
| Session JSONL format may differ from Rust's serde output | Use `encoding/json` with `omitempty` matching Rust's `#[serde(skip_serializing_if)]` |
| MCP config hash must be bit-identical | Port the exact FNV-1a hash algorithm from Rust |

---

## Estimated Total Effort

| Phase | Effort |
|-------|--------|
| Phase 1: Foundation Gaps | ~5.5h |
| Phase 2: Compaction | ~6h |
| Phase 3: LSP Client | ~5h |
| Phase 4: Prompt Cache + SSE | ~2h |
| Phase 5: Verification | ~3.5h |
| **Total** | **~22h** |

This represents ~2,556 LOC of new Go code plus tests, bringing the Go port to 100% feature parity with the Rust runtime.
