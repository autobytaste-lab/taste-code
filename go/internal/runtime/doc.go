// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package runtime is the core orchestration layer of TasteCode. It manages the
// conversation loop, tool execution with permission enforcement, session compaction,
// MCP integration, worker boot sequences, lane-based git workflows, and recovery
// from known failure modes.
//
// # Architecture overview
//
// ConversationRuntime is the compatibility facade for the turn application
// service. Concrete capabilities enter through ports:
//   - Session state (messages, token estimates)
//   - Provider (model dispatch, streaming, token estimation)
//   - ToolExecutor (permission-gated tool invocation with hooks)
//   - Telemetry (session tracing and JSONL event logging)
//
// On each turn the runtime sends messages to the LLM, iterates through
// assistant text + tool-use blocks, executes permitted tools via the executor,
// appends results back into the session, and repeats until no further tool
// calls remain.
//
// # File layout (grouped by concern)
//
// --- Core conversation loop ---
//
//	conversation.go          — facade state and compatibility options
//	constructor.go           — explicit dependencies plus legacy process defaults
//	turn_runner.go           — turn application loop
//	provider_stream.go       — provider request/retry/watchdog handling
//	assistant_stream.go      — streamed assistant message assembly
//	tool_execution.go        — per-turn tool ordering, hooks, and result projection
//	turn_context.go          — prompt, context-window, and compaction coordination
//	turn_observability.go    — turn/provider/tool trace projection
//	session_persistence.go  — replay repair and session snapshot persistence
//	interfaces.go            — compatibility aliases and application interfaces
//	ports/                   — provider, tool, and observability dependency contracts
//
// --- Tool execution & registry ---
//
//	tool_executor.go         — executor construction and top-level dispatch
//	tool_executor_*.go       — focused workspace, shell, MCP, todo, LSP, REPL, and worker adapters
//	tool_registry.go         — GlobalToolRegistry, SearchableToolSpec, ToolManifestEntry: declarative tool catalog with search indexing
//	mvp_tool_specs.go        — ordered built-in tool catalog aggregator
//	mvp_tool_specs_*.go      — tool definitions grouped by capability
//	subagent_tool_executor.go— SubagentToolExecutor: restricted allowlist executor for spawned sub-agents
//
// --- Built-in tool handlers (delegate from ToolExecutor) ---
//
//	handler_builtins.go      — core IO, search, web, and plan handlers
//	handler_tasks.go         — task lifecycle and task-packet routing
//	handler_team_*.go        — team launch, planning, routing, and lifecycle
//	handler_user_config.go   — skills, config, shell, and user interaction
//	handler_integrations.go  — work ledger, MCP, and remote handlers
//	handler_worker.go        — worker_create / worker_get / worker_observe / worker_restart / worker_terminate / worker_send_prompt etc.
//
// --- Permission system ---
//
//	permissions.go           — PermissionMode enum (readOnly, workspaceWrite, dangerFull), modeLevel comparison
//	permission_enforcer.go   — PermissionEnforcer: gates tool execution against active policy and per-tool requirements
//	permission_context.go    — PermissionOverride / PermissionContext structs for hook-driven overrides
//	permission_prompter.go   — PrompterAdapter: bridges legacy Prompter interface to structured PermissionPromptDecision
//
// --- Session compaction ---
//
//	compact.go               — CompactionConfig, CompactSession: summarization via LLM, message pruning, continuation preamble
//	threshold_engine.go      — ThresholdConfig / DynamicThreshold: adaptive compaction thresholds based on session size tier
//	summary_compression.go   — SummaryCompressionBudget: controls how aggressively summaries are compressed by token budget
//
// --- Worker boot & trust gates ---
//
//	worker_boot.go           — worker state, registry, creation, and observation
//	worker_lifecycle.go      — trust, prompt delivery, restart, and completion
//	worker_detection.go      — terminal detection and state persistence
//	trust_resolver.go        — TrustPromptCues / TrustPolicy: detects trust prompts in terminal output and resolves them
//
// --- Git workflow & lane isolation ---
//
//	git_context.go           — GitContext: branch, upstream, recent commits, staged files for system-prompt injection
//	git_workflow.go          — Lane, GitWorkflow: lane-based git branch creation/checkout for task isolation
//	branch_lock.go           — BranchLockIntent / DetectBranchLockCollisions: prevents multiple lanes from locking the same module+branch
//	stale_branch.go          — BranchFreshness enum and detection logic
//	stale_base.go            — BaseCommitState: compares worktree HEAD against expected base commit
//
// --- Lane events & completion tracking ---
//
//	lane_events.go           — LaneEventName / LaneEvent: typed event stream for lane lifecycle (started → green → merge_ready)
//	lane_completion.go       — AgentOutput, LaneBlocker, DerivedState: classifies lane outcomes and blockers
//	green_contract.go        — GreenLevel / GreenContract: test-coverage requirements before allowing merge
//
// --- MCP integration ---
//
//	mcp.go                   — NormalizeNameForMCP / McpConnectionStatus helpers used by the runtime
//	mcp_lifecycle_hardened.go— Hardened lifecycle state machine for MCP server boot sequences with retry/timeout
//	mcp_tool_bridge.go       — Bridges MCP tool bridge into the runtime's tool registry so MCP tools appear as first-class tools
//
// --- Recovery & resilience ---
//
//	recovery_recipes.go      — FailureScenario / detectFailureScenario: matches errors against known categories (context window, auth, network)
//	health_probe.go          — runSessionHealthProbe: verifies tool executor is responsive after compaction
//
// --- Hooks, plugins, telemetry ---
//
//	hooks.go                 — HookConfig / executeHooks: pre/post tool-use shell hooks with abort-on-output matching
//	plugin_registry.go       — ProjectContext: loads .tastecode/skills/*.md and CLAUDE.md as context files for injection
//	policy_engine.go         — Policy integration point (wraps internal/policy)
//	telemetry.go             — runtime-aware SessionTracer
//	telemetry_types.go       — compatibility aliases over internal/telemetry contracts and sinks
//	tool_error_diagnostics.go— compatibility aliases over internal/diagnostics/toolerrors
//	sqlite_store.go         — compatibility aliases over internal/runtimestore
//
// --- Configuration & validation ---
//
//	bootstrap.go             — BootstrapPhase / BootstrapPlan / BootstrapResult: phased startup diagnostics
//	config_validate.go       — ConfigDiagnostic: detects unknown/wrong-type/deprecated fields in settings.json
//
// --- File operations (runtime-level wrappers) ---
//
//	file_ops.go              — isBinaryFile, readWithLimit, writeWithLimit: safe file I/O with size caps and binary detection
//	codebase_scanner.go      — ExcludedPatterns, scanDirectoryTree: workspace scanning for context injection
//
// --- Bash validation ---
//
//	bash_validation.go       — BashValidationResult (Allow/Block/Warn): validates shell commands against permission mode
//
// --- Other utilities ---
//
//	sandbox.go               — projectSandboxDir: per-project sandbox path under user config home
//	session_control.go       — SessionControl helpers for runtime-level session management
//	repl.go                  — REPL code execution tool (Python/Node/Bash subprocess)
//	skill.go                 — SkillInput/SkillOutput and ResolveSkillPath wrappers around shared skills manager
//	sse.go                   — IncrementalSseParser: re-exports the API-layer SSE parser for runtime use
//	prompt_builder.go        — Prompt builder integration (wraps internal/prompt)
//	oauth.go                 — OAuthConfig and login flow helpers used at runtime bootstrap
//	remote.go                — Remote proxy integration (wraps internal/remote)
//	cron_registry.go         — CronEntry/CronRegistry: ticker-driven scheduled task execution within the runtime
//	eviction_policy.go       — EvictionPolicy / DefaultEvictionPolicy: controls stale entry cleanup in registries
//	team_cron_registry.go    — TeamStatus enum used by both runtime and registry packages
//	task_packet.go           — TaskPacket struct with acceptance tests, branch/commit policies, scope definition
package runtime
