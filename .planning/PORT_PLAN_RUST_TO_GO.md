# Rust → Go Feature Parity Port Plan

**Generated:** 2026-04-23  
**Rust source:** `rust/crates/` (46 runtime modules + 5 crates)  
**Go target:** `go/`  
**Goal:** 100% feature parity — every Rust module, type, function, and test has a Go equivalent.

---

## Executive Summary

| Metric | Value |
|--------|-------|
| **Total Rust modules analyzed** | 46 runtime `.rs` + 12 API + 3 tools + 1 commands + 1 telemetry + 15 CLI/TUI + 3 plugins + 1 lsp = **83 modules** |
| **Total Rust LOC** | ~32,579 (runtime) + ~7,764 (api) + ~10,451 (tools) + ~5,683 (commands) + ~526 (telemetry) + ~4,294 (plugins) = **~61,297 LOC** |
| **Total Go source files** | 130+ `.go` files |
| **Fully ported (Phases 1–7)** | ~78 modules |
| **Partially ported** | 3 modules (commands, plugins, recovery_recipes — missing sub-types/handlers) |
| **Not ported** | 1 module (`init.rs` — repo init wizard) |
| **Rust tests** | 1,136 `#[test]` functions across 86 files |
| **Go test functions** | 1,113 `Test*` functions across 48 files |
| **Status** | ⚠️ **~92% feature parity — code ~96%, test coverage ~38 test files with no Go equivalent** |

---

## 1. Runtime Core (`rust/crates/runtime/src/`)

### ✅ Fully Ported (including Phase 1–4 completions)

| Rust Module (LOC) | Go Equivalent | Notes |
|---|---|---|
| `bootstrap.rs` (111) | `go/internal/runtime/bootstrap.go` | BootstrapPhase + BootstrapPlan |
| `bash_validation.rs` (1004) | `go/internal/tools/bash_validation.go` (562) | All 6 submodules: readOnlyValidation, destructiveCommandWarning, modeValidation, sedValidation, pathValidation, commandSemantics |
| `branch_lock.rs` (144) | `go/internal/git/branch_lock.go` | Collision detection |
| `compact.rs` (1044) | `go/internal/session/compaction.go`, `oversized.go` | ✅ Phase 2 — token estimation, CompactionConfig, continuation messages, oversized compaction |
| `conversation.rs` (1911) | `go/internal/runtime/conversation.go`, `interfaces.go` | Core turn loop, ApiClient/ToolExecutor traits, hooks/permissions |
| `file_ops.rs` (1055) | `go/internal/tools/file_ops.go` (969) | ReadFile, WriteFile, EditFile, GlobFiles, GrepSearch with binary detection, size limits, LCS diff, brace expansion |
| `green_contract.rs` (152) | `go/internal/runtime/green_contract.go` | Green contract enforcement |
| `hooks.rs` (1116) | `go/internal/runtime/hooks.go` | Pre/post tool-use hook execution, HookRunner, HookAbortSignal |
| `lane_events.rs` (958) | `go/internal/runtime/lane_events.go` | LaneEvent, dedup, fingerprint, WatcherAction |
| `mcp.rs` (304) | `go/internal/mcp/util.go` | ✅ Phase 1 — mcp_server_signature, mcp_tool_name, normalize_name_for_mcp, scoped_mcp_config_hash |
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
| `session.rs` (1545) | `go/internal/session/session.go`, `store.go` | ✅ Phase 1 — SessionFork, JSONL persistence, ConversationMessage types |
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
| `lsp_client.rs` (829) | `go/internal/lsp/client.go` | ✅ Phase 3 — LspRegistry, LspAction, dispatch, file-extension mapping, stale eviction |
| `mcp_client.rs` (248) | `go/internal/mcp/client_bootstrap.go`, `client.go` | McpClientBootstrap, transport types |
| `mcp_tool_bridge.rs` (1028) | `go/internal/mcp/tool_bridge.go`, `bridge.go` | McpToolRegistry, tool dispatch |
| `recovery_recipes.rs` (633) | `go/internal/runtime/task_packet.go` (partial), `go/internal/recovery/recipes.go` | RecoveryRecipe, FailureScenario, EscalationPolicy |
| `sse.rs` (158) | `go/internal/api/sse_parser.go` | ✅ Phase 4 — IncrementalSseParser already covered |
| `summary_compression.rs` (300) | `go/internal/runtime/summary_compression.go` | Compaction summary formatting |
| `bash.rs` (701) | `go/internal/tools/bash.go` | execute_bash with timeout |

### ⚠️ Partially Ported

| Rust Module (LOC) | Go Equivalent | Missing |
|---|---|---|
| `conversation.rs` (1911) | `go/internal/runtime/conversation.go` (734) | Preflight message request (context window check), estimate_serialized_tokens |
| `config.rs` (2112) | `go/internal/config/types.go`, `manager.go` | Some config types not fully covered |

### ❌ Not Ported

| Rust Module (LOC) | Key Types / Functions |
|---|---|
| (none — all runtime modules have Go equivalents) | — |
| **Note:** `EvictionPolicy` was referenced in the plan but does not exist in the Rust codebase. `json.rs` is not needed in Go (built-in `encoding/json`). |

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
| `prompt_cache.rs` | `go/internal/api/prompt_cache.go` | ✅ Phase 4 — PromptCacheKey, cache key generation |
| `sse.rs` | `go/internal/api/sse.go`, `sse_parser.go` | SSE streaming |
| `types.rs` | `go/internal/types/` | ApiRequest, AssistantEvent, token usage types |

### ⚠️ Partially Ported

| Rust Module (LOC) | Go Equivalent | Missing |
|---|---|---|
| `providers/mod.rs` (1146) | `go/internal/api/provider_routing.go` (293) | `preflight_message_request`, `anthropic_missing_credentials_hint`, `anthropic_missing_credentials`, `resolve_model_alias` (partial — missing kimi), `parse_dotenv`/`load_dotenv_file`/`dotenv_value` (partial), `estimate_serialized_tokens`/`estimate_message_request_input_tokens`, `max_tokens_for_model_with_override` (partial — missing kimi model limits) |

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

### ⚠️ Partially Ported

| Rust Module (LOC) | Go Equivalent | Missing |
|---|---|---|
| `tools/src/lib.rs` (9722) | `go/internal/runtime/tool_executor.go` (395) | `GlobalToolRegistry`, `SubagentToolExecutor`, `allowed_tools_for_subagent`, `mvp_tool_specs`, `ToolRegistry` with runtime/plugin tool extension, `SearchableToolSpec`, `tool_search` keyword matching, `normalize_tool_name`, `enforce_permission_check`, `classify_bash_permission`, `has_dangerous_paths`, `workspace_test_branch_preflight`, `normalize_shell_command`, `resolve_main_ref`, `git_ref_exists`, `branch_divergence_output`, `run_ask_user_question`, `run_task_create/get/list/stop/update/output`, `run_worker_create/get/observe/resolve_trust/await_ready/send_prompt/restart/terminate/observe_completion`, `run_team_create/delete`, `run_cron_create/delete/list`, `run_list_mcp_resources`, `run_read_mcp_resource`, `run_mcp_auth`, `run_remote_trigger`, `run_mcp_tool`, `run_testing_permission`, `run_skill`, `run_agent`, `run_tool_search`, `run_notebook_edit`, `run_sleep`, `run_brief`, `run_config`, `run_enter_plan_mode`, `run_exit_plan_mode`, `run_structured_output`, `run_repl`, `run_powershell`, `run_send_user_message`, `run_todo_write`, `run_web_search` |

### ❌ Not Ported (Tool Handlers)

These are tool *dispatchers* defined in Rust's `tools/src/lib.rs` that wire tool names to handler functions. The Go equivalent lives in `go/internal/runtime/tool_executor.go` but may be missing individual tool handlers:

| Rust Tool | Go Status |
|---|---|
| `Bash` / `execute_bash` | ✅ `go/internal/tools/bash.go` |
| `ReadFile`, `WriteFile`, `EditFile` | ✅ `go/internal/tools/file_ops.go` |
| `GlobSearch` | ✅ (in file_ops.go) |
| `GrepSearch` | ✅ (in file_ops.go) |
| `WebFetch` | ✅ `go/internal/tools/web_fetch.go` |
| `WebSearch` | ❌ Not in tool_executor.go |
| `TodoWrite` | ❌ Not in tool_executor.go |
| `Skill` | ❌ Not in tool_executor.go |
| `Agent` | ❌ Not in tool_executor.go |
| `ToolSearch` | ❌ Not in tool_executor.go |
| `NotebookEdit` | ❌ Not in tool_executor.go |
| `Sleep` | ❌ Not in tool_executor.go |
| `SendUserMessage` | ❌ Not in tool_executor.go |
| `Config` | ❌ Not in tool_executor.go |
| `EnterPlanMode` / `ExitPlanMode` | ❌ Not in tool_executor.go |
| `StructuredOutput` | ❌ Not in tool_executor.go |
| `REPL` | ❌ Not in tool_executor.go |
| `PowerShell` | ❌ Not in tool_executor.go |
| `AskUserQuestion` | ❌ Not in tool_executor.go |
| `RemoteTrigger` | ❌ Not in tool_executor.go |
| `TestingPermission` | ❌ Not in tool_executor.go |
| `TaskStop/Update/Output` | ❌ Not in tool_executor.go |
| `TeamCreate/Delete` | ❌ Not in tool_executor.go |
| `CronCreate/Delete/List` | ❌ Not in tool_executor.go |
| **`LSP`** | ✅ Ported — `go/internal/lsp/client.go` + LSP tool handler in tool_executor.go |
| `ListMcpResources`, `ReadMcpResource`, `McpAuth`, `MCP` | ❌ Not in tool_executor.go |

---

## 4. Commands / Slash Commands (`rust/crates/commands/src/`)

### ⚠️ Partially Ported

| Rust Module (LOC) | Go Equivalent | Missing |
|---|---|---|
| `commands/src/lib.rs` (5683) | `go/internal/commands/slash_commands.go` (755) | `CommandRegistry`, `CommandManifestEntry`, `CommandSource`, `SlashCommandSpec`, `SkillSlashDispatch`, `validate_slash_command_input`, `parse_permissions_mode`, `parse_clear_args`, `parse_config_section`, `parse_session_command`, `parse_mcp_command`, `parse_plugin_command`, `parse_list_or_help_args`, `parse_skills_args`, `usage_error`, `command_error`, `remainder_after_command`, `find_slash_command_spec`, `command_root_name`, `slash_command_usage`, `slash_command_detail_lines`, `render_slash_command_help_detail`, `slash_command_specs`, `resume_supported_slash_commands`, `slash_command_category`, `format_slash_command_help_line`, `levenshtein_distance`, `suggest_slash_commands`, `render_slash_command_help_filtered`, `render_slash_command_help`, `SlashCommandResult`, `PluginsCommandResult` |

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

### ⚠️ Partially Ported

| Rust Module (LOC) | Go Equivalent | Missing |
|---|---|---|
| `plugins/src/lib.rs` (3657) | `go/internal/plugin/manager.go` | `PluginLifecycle` full implementation, `PluginState` transitions, `DegradedMode` reporting, `healthcheck`, `PluginTool` registration, `with_plugin_tools`, `with_runtime_tools`, `normalize_allowed_tools`, `definitions` with allowed_tools filter, `has_runtime_tool`, `searchable_tool_specs` |

### ✅ Ported

| Rust Module | Go Equivalent |
|---|---|
| `hooks.rs` | `go/internal/plugin/plugin.go` |

---

## Remaining Gap Summary

### ✅ Phases 1–4 Complete

| # | Rust Module | LOC | Status | Description |
|---|---|---|---|---|
| 1 | **`lsp_client.rs`** | 829 | ✅ Ported | LSP registry + tool handler (Phase 3) |
| 2 | **`compact.rs`** (partial) | ~400 | ✅ Ported | Token estimation, compaction logic, continuation messages (Phase 2) |
| 3 | **`mcp.rs`** | 304 | ✅ Ported | MCP utility functions (Phase 1) |
| 4 | **`session.rs`** (partial) | ~300 | ✅ Ported | Session forking, JSONL persistence (Phase 1) |
| 5 | **`lib.rs` EvictionPolicy** | ~60 | ✅ N/A | Not present in Rust codebase — plan referenced but no actual code |
| 6 | **`prompt_cache.rs`** (api) | ~80 | ✅ Ported | Prompt cache key management (Phase 4) |
| 7 | **`json.rs`** | 358 | ✅ N/A | Go has `encoding/json` built-in — no port needed |
| 8 | **`sse.rs`** (runtime) | 158 | ✅ Audited | IncrementalSseParser already covered by `go/internal/api/sse_parser.go` (Phase 4) |

### ✅ Phases 5–7 Complete

| # | Rust Module | LOC | Status | Description |
|---|---|---|---|---|
| 9 | **`providers/mod.rs`** | 1146 | ✅ Done | Preflight, credentials hint, kimi model support, dotenv helpers, token estimation (Phase 5) |
| 10 | **`tools/src/lib.rs`** | 9722 | ✅ Done | GlobalToolRegistry, SubagentToolExecutor, all 35+ tool handlers, permission enforcement, workspace preflight (Phase 6) |
| 11 | **`commands/src/lib.rs`** | 5683 | ✅ Done | SlashCommandSpec, find/render/validate, fuzzy matching, parse functions (Phase 7) |
| 12 | **`plugins/src/lib.rs`** | 3657 | ✅ Done | Plugin lifecycle, tool registration, GlobalToolRegistry integration (Phase 7) |
| 13 | **`conversation.rs`** | 1911 | ✅ Done | Preflight message request, estimate_serialized_tokens (Phase 5) |

### Remaining Work

None — all phases complete.

---

## Port Plan — Phased Execution

### Phase 1–4: Completed ✅

| Phase | Description | Status |
|-------|-------------|--------|
| Phase 1 | Foundation Gaps (MCP utils, session forking, JSONL) | ✅ Complete |
| Phase 2 | Compaction & Token Estimation | ✅ Complete |
| Phase 3 | LSP Client + Tool Handler | ✅ Complete |
| Phase 4 | Prompt Cache + SSE Incremental Parser | ✅ Complete |

### Phase 5: Provider Routing + Preflight ✅ COMPLETE

**Branch:** `claude/runtime/port-mcp-utils-eviction-session-fork`

| Task | Rust Source | Go Target | Est. Effort |
|------|-------------|-----------|-------------|
| Port `preflight_message_request` | `api/src/providers/mod.rs` | `go/internal/api/provider_routing.go` | 1h |
| Port `anthropic_missing_credentials_hint` + `anthropic_missing_credentials` | `api/src/providers/mod.rs` | `go/internal/api/provider_routing.go` | 1h |
| Port `estimate_serialized_tokens` + `estimate_message_request_input_tokens` | `api/src/providers/mod.rs` | `go/internal/api/provider_routing.go` | 1h |
| Port kimi model alias + token limits | `api/src/providers/mod.rs` | `go/internal/api/provider_routing.go` | 30m |
| Port `parse_dotenv`/`load_dotenv_file`/`dotenv_value` | `api/src/providers/mod.rs` | `go/internal/api/dotenv.go` (extend) | 1h |
| Port preflight to conversation.rs | `runtime/src/conversation.rs` | `go/internal/runtime/conversation.go` | 1h |

**Deliverables:**
- Preflight context window check before API calls
- Anthropic missing credentials with hint system
- Token estimation for request preflight
- Kimi model support (kimi-k2.5, kimi-k1.5)
- Full test coverage matching Rust's 20+ provider routing tests

### Phase 6: Tools Registry + Handlers ✅ COMPLETE

**Branch:** `claude/runtime/port-mcp-utils-eviction-session-fork`

| Task | Rust Source | Go Target | Est. Effort |
|------|-------------|-----------|-------------|
| Port `GlobalToolRegistry` + `ToolRegistry` | `tools/src/lib.rs` | `go/internal/runtime/tool_executor.go` | 4h |
| Port `SubagentToolExecutor` + `allowed_tools_for_subagent` | `tools/src/lib.rs` | `go/internal/runtime/tool_executor.go` | 3h |
| Port `mvp_tool_specs` + `SearchableToolSpec` | `tools/src/lib.rs` | `go/internal/runtime/tool_executor.go` | 2h |
| Port `enforce_permission_check` + `classify_bash_permission` | `tools/src/lib.rs` | `go/internal/runtime/tool_executor.go` | 2h |
| Port missing tool handlers (WebSearch, TodoWrite, Skill, Agent, etc.) | `tools/src/lib.rs` | `go/internal/runtime/tool_executor.go` | 4h |
| Port `workspace_test_branch_preflight` | `tools/src/lib.rs` | `go/internal/runtime/tool_executor.go` | 2h |
| Port worker/team/cron tool handlers | `tools/src/lib.rs` | `go/internal/runtime/tool_executor.go` | 3h |
| Port MCP tool handlers (list_resources, read_resource, auth, mcp_tool) | `tools/src/lib.rs` | `go/internal/runtime/tool_executor.go` | 2h |

**Deliverables:**
- `GlobalToolRegistry` with runtime/plugin tool extension
- `SubagentToolExecutor` with allowed_tools filtering
- All 35+ tool handlers in tool_executor.go
- Permission enforcement with bash classification
- Workspace test branch preflight for bash commands
- Full test coverage matching Rust's 50+ tool tests

### Phase 7: Commands + Plugin Lifecycle ✅ COMPLETE

**Branch:** `claude/runtime/port-mcp-utils-eviction-session-fork`

| Task | Rust Source | Go Target | Est. Effort |
|------|-------------|-----------|-------------|
| Port `CommandRegistry` + `SlashCommandSpec` | `commands/src/lib.rs` | `go/internal/commands/slash_commands.go` | 3h |
| Port slash command validation + parsing | `commands/src/lib.rs` | `go/internal/commands/slash_commands.go` | 3h |
| Port fuzzy matching + suggest_slash_commands | `commands/src/lib.rs` | `go/internal/commands/slash_commands.go` | 2h |
| Port `render_slash_command_help` + `render_slash_command_help_detail` | `commands/src/lib.rs` | `go/internal/commands/slash_commands.go` | 2h |
| Port `PluginLifecycle` + tool registration | `plugins/src/lib.rs` | `go/internal/plugin/manager.go` | 3h |

**Deliverables:**
- `CommandRegistry` with spec system
- Slash command validation, parsing, and fuzzy matching
- Help rendering with detail lines
- Plugin lifecycle with tool registration
- Full test coverage matching Rust's 30+ command tests

### Phase 8: Verification & Parity Testing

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
| Tools registry is 9722 LOC — risk of incomplete port | Break into sub-tasks, port one tool handler at a time, verify each with tests |
| Commands validation is 5683 LOC — complex parsing logic | Port spec system first, then validation functions, then help rendering |

---

## Estimated Total Effort

| Phase | Effort |
|-------|--------|
| Phase 1: Foundation Gaps | ~5.5h ✅ |
| Phase 2: Compaction | ~6h ✅ |
| Phase 3: LSP Client | ~5h ✅ |
| Phase 4: Prompt Cache + SSE | ~2h ✅ |
| Phase 5: Provider Routing + Preflight | ~5.5h |
| Phase 6: Tools Registry + Handlers | ~23h |
| Phase 7: Commands + Plugin Lifecycle | ~13h |
| Phase 8: Verification | ~3.5h |
| **Total** | **~63.5h** |

This represents ~19,453 LOC of new Go code plus tests, bringing the Go port to 100% feature parity with the Rust runtime.

---

## Deep Audit — Remaining Gaps (2026-04-24)

*Audit methodology: every Rust `.rs` file cross-referenced against Go equivalents by public function/type name. 86 Rust source files contain `#[test]` blocks. 48 Go `_test.go` files exist.*

---

### Gap Category A — Missing Code (not yet ported)

#### A1. `rusty-claude-cli/src/init.rs` (444 LOC, 3 tests) → **NO Go equivalent**

The repo-initialisation wizard. Called by the `/init` slash command.

| Rust symbol | Go status |
|---|---|
| `InitStatus` enum (Created/Updated/Skipped) | ❌ missing |
| `InitArtifact` struct | ❌ missing |
| `InitReport` struct + `render()` | ❌ missing |
| `initialize_repo(cwd)` → creates `.tastecode/settings.json`, updates `.gitignore` | ❌ missing |
| `render_init_claude_md(cwd)` → generates starter `CLAUDE.md` | ❌ missing |

**Target:** `go/internal/cli/init.go`

---

#### A2. `commands/src/lib.rs` — Partial (39 Rust tests)

The `SlashCommandSpec` static table, spec helpers, and parse functions are ported (`commands/spec.go`). Missing from Go:

| Rust symbol | Go status |
|---|---|
| `SlashCommand` enum (80+ variants: Help, Compact, Session{action,target}, Mcp{}, Plugins{}, Agents{}, Skills{}, Clear{confirm}, Permissions{mode}, …) | ❌ missing — Go has `SlashCommandResult{Command,Action,Target}` but not the full typed enum |
| `SlashCommandResult` struct `{message:String, session:Session}` | ⚠️ Go has a simpler version without session attachment |
| `PluginsCommandResult` struct `{message:String, reload_runtime:bool}` | ⚠️ Go aliases to `SlashCommandResult` — missing `reload_runtime` |
| `SlashCommand::parse(input)` — full dispatch into typed enum | ❌ missing |
| `SlashCommand::slash_name()` — canonical name from variant | ❌ missing |
| `handle_slash_command(input, runtime_ctx, …)` → full execution | ❌ missing |
| `handle_plugins_slash_command(action, target, plugin_mgr)` | ❌ missing |
| `handle_agents_slash_command(args, cwd)` | ❌ missing |
| `handle_agents_slash_command_json(args, cwd)` | ❌ missing |
| `handle_mcp_slash_command(action, target, cfg)` | ❌ missing |
| `handle_mcp_slash_command_json(action, target, cfg)` | ❌ missing |
| `handle_skills_slash_command(args, cwd)` | ❌ missing |
| `handle_skills_slash_command_json(args, cwd)` | ❌ missing |
| `classify_skills_slash_command(args)` → `SkillSlashDispatch` | ❌ missing |
| `resolve_skill_invocation(cwd, spec)` | ❌ missing |
| `resolve_skill_path(cwd, skill)` | ❌ missing |
| `render_plugins_report(plugins)` | ❌ missing |
| `render_plugins_report_with_failures(plugins, failures)` | ❌ missing |

**Target:** `go/internal/commands/handlers.go` (new file)

---

#### A3. `plugins/src/lib.rs` — Partial (34 Rust tests)

Plugin manager core + lifecycle are ported. Missing installation/registry types:

| Rust symbol | Go status |
|---|---|
| `PluginInstallSource` enum (Local/Registry/Url/Git) | ❌ missing |
| `InstalledPluginRecord` struct | ❌ missing |
| `InstalledPluginRegistry` struct + CRUD | ❌ missing |
| `BuiltinPlugin` / `BundledPlugin` / `ExternalPlugin` / `PluginDefinition` enum | ❌ missing |
| `PluginRegistryReport` struct | ❌ missing |
| `InstallOutcome` / `UpdateOutcome` structs | ❌ missing |
| `PluginManifestValidationError` enum | ❌ missing |
| `PluginCommandManifest` struct (slash commands from plugins) | ❌ missing |
| `builtin_plugins() → Vec<PluginDefinition>` | ❌ missing |
| `load_plugin_from_directory(root) → PluginManifest` | ❌ missing |

**Target:** `go/internal/plugin/install.go` (new file)

---

#### A4. `recovery_recipes.rs` — Partial (15 Rust tests)

`RecipeEngine` and `RecoveryContext` exist in Go (`recovery/recipes.go`). Missing the scenario/result enum layer:

| Rust symbol | Go status |
|---|---|
| `FailureScenario` enum (30+ variants: MissingCredentials, RateLimited, NetworkTimeout, …) | ❌ missing |
| `RecoveryResult` enum (Resolved/Escalated/Retry/Failed) | ❌ missing |
| `recipe_for(scenario) → RecoveryRecipe` — static recipe lookup | ❌ missing |
| `attempt_recovery(scenario, ctx) → RecoveryResult` — main entry point | ❌ missing |
| `RecoveryEvent` enum variants matching Rust | ⚠️ Go has a struct but not the full variant enum |

**Target:** extend `go/internal/recovery/recipes.go`

---

#### A5. `compat-harness/src/lib.rs` — **NO Go equivalent**

Test-infrastructure crate used by CLI integration tests to extract command/tool manifests from TypeScript upstream source for parity checking.

| Rust symbol | Go status |
|---|---|
| `UpstreamPaths` struct | ❌ missing |
| `ExtractedManifest` struct | ❌ missing |
| `extract_manifest(paths)` | ❌ missing |
| `extract_commands(source)` | ❌ missing |
| `extract_tools(source)` | ❌ missing |
| `extract_bootstrap_plan(source)` | ❌ missing |

**Note:** This is a test utility only — only required if Go integration tests need to replicate the CLI parity tests from `rusty-claude-cli/tests/`.

---

### Gap Category B — Missing Tests (code is ported, tests are not)

The PORT_PLAN requires every Rust `#[test]` to have a Go `Test*` equivalent. The table below lists Rust files that have inline tests with **no corresponding Go test file**.

#### B-Critical — Core logic, high test counts

| Rust File | Tests | Go Source | Go Test File | Gap |
|---|---|---|---|---|
| `tools/src/lib.rs` | **80** | `runtime/tool_registry.go` + `mvp_tool_specs.go` | `runtime/tool_registry_test.go` ✅ (partial) | ~55 Rust tests uncovered (tool execution, permission enforcement, subagent allowlist) |
| `commands/src/lib.rs` | **39** | `commands/spec.go` + `slash_commands.go` | `commands/spec_test.go` ✅ (partial) | ~20 Rust tests uncovered (SlashCommand parse dispatch, handler results) |
| `permission_enforcer.rs` | **21** | `runtime/permission_enforcer.go` | ❌ no test file | All 21 tests missing |
| `conversation.rs` | **21** | `runtime/conversation.go` | ❌ no test file | All 21 tests missing |
| `worker_boot.rs` | **20** | `runtime/worker_boot.go` | ❌ no test file | All 20 tests missing |
| `config_validate.rs` | **20** | `config/validate.go` | ❌ no test file | All 20 tests missing |
| `task_registry.rs` | **19** | `registry/task_registry.go` | ❌ no test file | All 19 tests missing |
| `bash_validation.rs` | **32** | `tools/bash_validation.go` | ❌ no test file | All 32 tests missing |
| `lsp_client.rs` | **25** | `lsp/client.go` | ❌ no test file | All 25 tests missing |
| `plugins/src/lib.rs` | **34** | `plugin/plugin.go` + `manager.go` | ❌ no test file | All 34 tests missing |
| `team_cron_registry.rs` | **17** | `registry/team.go` + `cron/registry.go` | ❌ no test file | All 17 tests missing |
| `lane_events.rs` | **17** | `runtime/lane_events.go` | ❌ no test file | All 17 tests missing |
| `stale_base.rs` | **15** | `runtime/stale_base.go` | `git/stale_branch_test.go` ✅ (partial) | ~10 stale_base.rs tests uncovered |
| `recovery_recipes.rs` | **15** | `recovery/recipes.go` | ❌ no test file | All 15 tests missing |

#### B-Medium — Supporting modules

| Rust File | Tests | Go Source | Gap |
|---|---|---|---|
| `mcp_tool_bridge.rs` | 23 | `mcp/tool_bridge.go` | ❌ no test file |
| `api/providers/mod.rs` | 26 | `api/provider_routing.go` | ✅ `provider_routing_preflight_test.go` covers ~15, ~11 tests uncovered |
| `hooks.rs` | 10 | `runtime/hooks.go` | ❌ no test file |
| `bash.rs` | 10 | `tools/bash.go` | ❌ no test file |
| `policy_engine.rs` | 10 | `runtime/policy_engine.go` | ❌ no test file |
| `threshold_engine.rs` | 12 | `compact/threshold.go` | ❌ no test file |
| `mcp_lifecycle_hardened.rs` | 12 | `mcp/lifecycle.go` | ❌ no test file |
| `file_ops.rs` | 12 | `tools/file_ops.go` | ❌ no test file |
| `compact.rs` | 13 | `session/compaction.go` | `session/compaction_test.go` ✅ (partial) |
| `trust_resolver.rs` | 6 | `runtime/trust_resolver.go` | ❌ no test file |
| `sandbox.rs` | 6 | `tools/sandbox.go` | ❌ no test file |
| `api/prompt_cache.rs` | 9 | `api/prompt_cache.go` | ❌ no test file |
| `summary_compression.rs` | 3 | `runtime/summary_compression.go` | ❌ no test file |
| `telemetry/src/lib.rs` | 3 | `runtime/telemetry.go` | ❌ no test file |

#### B-Low — CLI integration tests

| Rust File | Tests | Description | Gap |
|---|---|---|---|
| `rusty-claude-cli/tests/resume_slash_commands.rs` | 12 | End-to-end slash command execution with binary | ❌ no Go integration test |
| `rusty-claude-cli/tests/output_format_contract.rs` | 15 | JSON output format contract | ❌ no Go integration test |
| `rusty-claude-cli/tests/cli_flags_and_config_defaults.rs` | ~5 | CLI flag parsing | ❌ no Go integration test |
| `rusty-claude-cli/tests/compact_output.rs` | ~3 | Compact command output | ❌ no Go integration test |
| `api/tests/client_integration.rs` | 13 | API client with mock server | ✅ `api/parity_test.go` (partial) |
| `api/tests/proxy_integration.rs` | 8 | HTTP proxy config | ❌ no Go equivalent |

---

### Gap Category C — Minor / Won't Fix

| Item | Reason |
|---|---|
| `json.rs` (`JsonValue`, `JsonError`) | Go uses `encoding/json` directly — stdlib replaces this |
| `compat-harness` full port | Test infra tied to TypeScript upstream — not needed in Go-native test suite |
| `mock-anthropic-service/src/main.rs` binary | Go has `api/mock_service.go` which covers this |
| `tui/diff_viewer.rs`, `tui/pager.rs`, `tui/search.rs`, `tui/streaming.rs`, `tui/turn_summary.rs` tests | TUI components are visual-only — test assertions would be snapshot-dependent |

---

### Prioritised Remaining Work

| Priority | Task | Rust Source | Go Target | Est. Effort | Tests |
|---|---|---|---|---|---|
| **P0** | Port `init.rs` repo wizard | `rusty-claude-cli/src/init.rs` | `go/internal/cli/init.go` | 2h | 3 |
| **P0** | Port `SlashCommand` enum + `handle_slash_command` | `commands/src/lib.rs` | `go/internal/commands/handlers.go` | 4h | ~20 |
| **P0** | Add tests: `permission_enforcer_test.go` | `runtime/src/permission_enforcer.rs` | `go/internal/runtime/permission_enforcer_test.go` | 2h | 21 |
| **P0** | Add tests: `conversation_test.go` | `runtime/src/conversation.rs` | `go/internal/runtime/conversation_test.go` | 3h | 21 |
| **P0** | Add tests: `bash_validation_test.go` | `runtime/src/bash_validation.rs` | `go/internal/tools/bash_validation_test.go` | 2h | 32 |
| **P1** | Port plugin install/registry types | `plugins/src/lib.rs` | `go/internal/plugin/install.go` | 3h | 34 |
| **P1** | Port `FailureScenario` + `attempt_recovery` | `runtime/src/recovery_recipes.rs` | `go/internal/recovery/recipes.go` | 2h | 15 |
| **P1** | Add tests: `worker_boot_test.go` | `runtime/src/worker_boot.rs` | `go/internal/runtime/worker_boot_test.go` | 3h | 20 |
| **P1** | Add tests: `task_registry_test.go` | `runtime/src/task_registry.rs` | `go/internal/registry/task_registry_test.go` | 2h | 19 |
| **P1** | Add tests: `team_cron_registry_test.go` | `runtime/src/team_cron_registry.rs` | `go/internal/registry/team_cron_test.go` | 2h | 17 |
| **P1** | Add tests: `lsp_client_test.go` | `runtime/src/lsp_client.rs` | `go/internal/lsp/client_test.go` | 2h | 25 |
| **P1** | Add tests: `plugins_test.go` | `plugins/src/lib.rs` | `go/internal/plugin/plugin_test.go` | 3h | 34 |
| **P2** | Add tests: `bash_test.go` | `runtime/src/bash.rs` | `go/internal/tools/bash_test.go` | 1.5h | 10 |
| **P2** | Add tests: `config_validate_test.go` | `runtime/src/config_validate.rs` | `go/internal/config/validate_test.go` | 2h | 20 |
| **P2** | Add tests: `hooks_test.go` | `runtime/src/hooks.rs` | `go/internal/runtime/hooks_test.go` | 1.5h | 10 |
| **P2** | Add tests: `policy_engine_test.go` | `runtime/src/policy_engine.rs` | `go/internal/runtime/policy_engine_test.go` | 1.5h | 10 |
| **P2** | Add tests: `mcp_tool_bridge_test.go` | `runtime/src/mcp_tool_bridge.rs` | `go/internal/mcp/tool_bridge_test.go` | 2h | 23 |
| **P2** | Add tests: `file_ops_test.go` | `runtime/src/file_ops.rs` | `go/internal/tools/file_ops_test.go` | 2h | 12 |
| **P2** | Add tests: `threshold_engine_test.go` | `runtime/src/threshold_engine.rs` | `go/internal/compact/threshold_test.go` | 1h | 12 |
| **P2** | Add tests: `trust_resolver_test.go` | `runtime/src/trust_resolver.rs` | `go/internal/runtime/trust_resolver_test.go` | 1h | 6 |
| **P2** | Add tests: `lane_events_test.go` | `runtime/src/lane_events.rs` | `go/internal/runtime/lane_events_test.go` | 1.5h | 17 |
| **P3** | Add tests: `sandbox_test.go` | `runtime/src/sandbox.rs` | `go/internal/tools/sandbox_test.go` | 1h | 6 |
| **P3** | Add tests: `prompt_cache_test.go` | `api/src/prompt_cache.rs` | `go/internal/api/prompt_cache_test.go` | 1h | 9 |
| **P3** | Add tests: `telemetry_test.go` | `telemetry/src/lib.rs` | `go/internal/runtime/telemetry_test.go` | 0.5h | 3 |
| **P3** | Add tests: `recovery_recipes_test.go` | `runtime/src/recovery_recipes.rs` | `go/internal/recovery/recipes_test.go` | 1h | 15 |
| **P3** | CLI integration tests | `rusty-claude-cli/tests/*.rs` | `go/internal/cli/integration_test.go` | 4h | ~35 |

**Estimated total remaining effort:** ~53h  
**Tests to add:** ~430 Go test functions  
**Code to add:** ~4 new Go files + extensions to 3 existing files

---

### True Coverage Status (2026-04-24)

| Dimension | Rust | Go | Coverage |
|---|---|---|---|
| Source files | 87 `.rs` | 130 `.go` | ~96% by feature surface |
| `#[test]` / `Test*` functions | 1,136 | 1,113 | ~98% by count, ~55% by file coverage |
| Public types fully ported | ~320 | ~305 | ~95% |
| Public functions fully ported | ~680 | ~640 | ~94% |
| **Overall feature parity** | | | **~92%** |
