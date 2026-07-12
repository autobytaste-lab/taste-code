# Runtime Package Implementation

This document describes the current implementation of `go/internal/runtime`. The package is the turn application layer between inbound clients, session state, provider and tool ports, and runtime policies. See [runtime-clean-architecture.md](runtime-clean-architecture.md) for dependency rules and extraction strategy.

## Runtime Role

`ConversationRuntime` is the main turn engine. It owns:

- The active `session.Session`.
- A configured `runtime/ports.Provider` (implemented by `api.Client`).
- Tool execution policy and the active `ToolExecutor`.
- Plugin and MCP tool exposure.
- Streaming callbacks used by the TUI.
- Token usage tracking and auto-compaction thresholds.
- Per-turn iteration limits, empty-stream retry behavior, and telemetry.

The REPL in `go/cmd/tastecode` constructs this runtime with `replRuntimeOptions`, then calls `RunTurn` for normal assistant turns. Slash commands may also route into runtime tools through `internal/commands` or directly through `handleReplSlashCommand`.

## Turn Lifecycle

The core loop is implemented in `turn_runner.go`; `conversation.go` retains facade state, construction, and compatibility options.

1. The runtime appends the user input to the active session unless the session already ends with pending user or tool work from a failed prior turn.
2. Oversized first inputs may be truncated through `session.HandleOversizedFirstInput`.
3. The runtime checks estimated tokens and compacts the session if the active threshold is exceeded.
4. The runtime sends a streaming request through the configured provider port in `provider_stream.go`.
5. Stream events are assembled into an assistant message in `assistant_stream.go`.
6. Text deltas are emitted to the TUI callback immediately.
7. Tool-use events are executed, results are appended to the session, and the loop continues.
8. Usage events update cumulative token accounting.
9. When the assistant stops requesting tools, the runtime returns a `types.TurnSummary`.

The default max iteration count is effectively unbounded by policy via `DefaultMaxIterations`. The runtime still stops when the provider finishes the turn, the context is canceled, a tool error is terminal, or provider/API errors occur.

## Token and Compaction Behavior

The runtime has three compaction paths:

- Proactive context planning: before a provider request, the runtime classifies the next task, forecasts required free context from the model context window, max output tokens, expected tool output, and task complexity, then compacts or checkpoints older history before the fixed threshold is reached.
- Relevance-aware pre-flight compaction: before a provider request, the runtime compares the new task text with older compactable history and recent preserved messages. If the older history has weak lexical overlap with the current task, dominates the prompt, and recent messages are more relevant, the runtime compacts the older history before the fixed threshold is reached.
- Threshold safety compaction: the default auto-compaction input threshold is `100_000` estimated tokens. The threshold can be configured with `WithAutoCompactionThreshold` or the `TASTECODE_AUTO_COMPACT_INPUT_TOKENS` environment variable.

Proactive compaction uses provider routing metadata when the model has a known context window. It can still protect provider context when the fixed threshold is configured as unlimited, because unlimited app threshold does not change the model's real context limit. Aggressive proactive compaction writes a recoverable checkpoint under `.tastecode/context-backups/session-<id>/`.

Planned compaction scores older ranges by lexical overlap, knowledge-graph terms, file/symbol mentions, recency, and tool/error evidence. Low-score ranges are summarized while high-score ranges and the recent tail are preserved verbatim. The compacted summary includes a task-aware capsule with the active task, compaction reason, task kind, and backup checkpoint.

Users can inspect and recover checkpoints with `/compact status`, `/compact backups`, and `/compact restore <id>`. Backup listing is metadata-only and does not print the full transcript.

This makes unrelated task switches and large debug/review/automation turns cheaper for provider prompt processing while preserving the fixed threshold as a final context-window safety net.

The runtime now also exposes:

- `AutoCompactionThreshold()`
- `SetAutoCompactionThreshold(uint32)`
- `UnlimitedAutoCompactionThreshold`

These are used by the REPL to temporarily remove TasteCode's local GSD autonomous token cap during live GSD execution. This does not bypass provider model context windows or provider max output limits.

Compaction behavior is split across:

- `turn_context.go`: pre-flight, relevance-aware, and post-turn compaction triggers.
- `context_planner.go`, `context_scoring.go`, and `context_compaction_planner.go`: proactive planning, scoring, backups, and compaction execution.
- `compact.go`: runtime-level compaction helpers.
- `summary_compression.go`: target summary budgets.
- `threshold_engine.go`: dynamic threshold calculations.
- `internal/session`: message pruning and persisted compaction metadata.

## Tool Execution

`tool_executor.go` owns construction and top-level dispatch. Focused `tool_executor_*.go` adapters handle workspace/shell, web/LSP, MCP, todos, sessions, REPLs, agents, and workers. Per-turn permission, hook, diagnostic, and result ordering lives in `tool_execution.go`.

Tool metadata is assembled in order by `mvp_tool_specs.go` from capability-focused `mvp_tool_specs_*.go` catalogs. The runtime exposes the specs through the global tool registry in `tool_registry.go`.

The current built-in surfaces include:

- Shell and process tools: `bash`, `powershell`, `repl`.
- File tools: `read_file`, `write_file`, `edit_file`, `glob_search`, `grep_search`.
- Web tools: `web_fetch`, `web_search`.
- Code intelligence: `lsp`.
- User interaction: `ask_user_question`.
- Agent and task tools: `agent`, `task_create`, `task_get`, `task_list`, `task_stop`, `task_update`, `task_output`, `run_task_packet`.
- Team tools: `team_create`, `team_list`, `team_get`, `team_delete`.
- Worker tools: `worker_create`, `worker_get`, `worker_observe`, `worker_await_ready`, `worker_send_prompt`, `worker_restart`, `worker_terminate`, `worker_observe_completion`.
- Automation tools: `autonomous`, `automation`, cron tools, and remote trigger.
- MCP tools: resource listing and resource reads, plus bridged server tools.
- Plugin tools from bundled or configured plugins.
- macOS tools: `macos_system_profiler`, `macos_spotlight_search`, `macos_app_list`, `macos_open`.

Tool aliases preserve compatibility with Rust/PascalCase names, for example `TeamCreate` maps to `team_create` and `TeamList` maps to `team_list`.

## Parallel Tool Execution

Read-only tool calls can execute concurrently in batches. The logic is in `tool_execution.go` and `parallelism.go`.

The runtime checks each pending tool use with `canExecuteToolUseInParallel`. Consecutive read-only tools are grouped into a batch. Results are streamed to the TUI as each tool completes, while the final tool-result messages are still returned in the original assistant-requested order.

Read-only parallel-safe tools currently include:

- File/search reads: `read_file`, `glob_search`, `grep_search`.
- Web reads: `web_fetch`, `web_search`.
- Discovery and code intelligence: `tool_search`, `lsp`.
- MCP reads: `list_mcp_resources`, `read_mcp_resource`.
- Task/team/cron reads: `task_get`, `task_list`, `task_output`, `team_list`, `team_get`, `cron_list`.
- Utility reads: `sleep`.
- macOS reads: `macos_system_profiler`, `macos_spotlight_search`, `macos_app_list`.

Mutating tools are kept sequential.

## Permissions and Hooks

Permissions are modeled by `PermissionMode`:

- `readOnly`
- `workspaceWrite`
- `dangerFullAccess`

`permission_enforcer.go` gates every tool call against the active policy and the required permission declared in the tool spec. `permission_prompter.go` adapts permission prompts for interactive callers.

Hooks live in `hooks.go`. Pre-tool and post-tool hooks can inspect tool calls, return output, and abort execution when configured matchers fire. Hook progress can be reported back into the runtime through `HookProgressReporter`.

## Agents, Workers, Teams, and Automation

The runtime has several related execution surfaces:

- `agent_runner.go` launches sub-agent work and records output manifests.
- `handler_worker.go` manages worker boot lifecycle and prompt delivery.
- `worker_boot.go`, `worker_lifecycle.go`, and `worker_detection.go` separate registry/state, lifecycle actions, and terminal-state detection.
- `team_cron_registry.go` stores in-memory team and cron lifecycle records.
- `team_status.go` aggregates agent manifests into team status snapshots.
- `team_cleanup.go` removes managed git worktrees and branches on team deletion.
- `autonomous.go` starts and monitors multi-agent cowork teams.
- `automation.go` runs roadmap-driven phase automation on top of autonomous teams.

Automation profiles each phase before launching work. The profile classifies task kind and complexity from the objective, roadmap phase, and phase status, then chooses specialized lanes and coordination workers:

- Architecture/discovery phases use researcher, system engineer, architect, implementer, and reviewer lanes.
- Implementation phases use explorer, implementer, QA, reviewer, and docs lanes as complexity grows.
- Integration hardening phases use system engineer, implementer, QA, reviewer, and docs lanes.
- Verification/release phases use QA, reviewer, docs, fixer, and release-check lanes.
- UI, security, performance, and documentation phases get domain-specific lane sets.
- High and very-high complexity phases create worker lifecycle records for coordination and observability.

Team runtime is production-oriented rather than just Rust parity:

- `team_create` accepts existing `task_id` entries or inline task prompts.
- Omitted team names are generated from the first useful task prompt, description, lane name, or task ID.
- Prompt-backed team tasks are stored in the task registry.
- Each launchable task gets an agent lane.
- `team_get` reads agent manifests and aggregates `running`, `completed`, `failed`, and `unknown`.
- `team_list` returns aggregate snapshots for all teams.
- `team_delete` deletes the registry entry and cleans managed worktrees when available.

The slash command layer registers `/team` for list/status/delete, while creation is done by `team_create` or `/autonomous start <objective>`.

## MCP and Plugin Integration

MCP integration is split between the runtime package and `internal/mcp`.

- `mcp.go` provides runtime-facing MCP helper types.
- `mcp_lifecycle_hardened.go` handles server lifecycle state.
- `mcp_tool_bridge.go` exposes MCP tools as runtime tool specs.

Plugin integration is handled through:

- `plugin_tools.go`: runtime tool representation and provider integration.
- `plugin_registry.go`: local instruction/context file loading.
- `tool_executor.go`: top-level dispatch for plugin tool calls supplied by `PluginToolProvider`.

The GSD plugin is not implemented in `go/internal/runtime`, but the REPL routes `/gsd` command output into runtime assistant turns for live autonomous execution when appropriate.

## macOS Built-ins

`macos_tools.go` implements platform-specific tools for Darwin hosts:

- `macos_system_profiler`: JSON output from `system_profiler`.
- `macos_spotlight_search`: Spotlight-backed file discovery.
- `macos_app_list`: installed application listing.
- `macos_open`: open/reveal files, directories, apps, or URLs.

The read-only macOS tools are parallel-safe. `macos_open` is danger-full because it causes host-side side effects.

## LSP Integration

The runtime exposes LSP through the `lsp` tool. The command layer and `cmd/tastecode` register configured and default language servers, including Go and TypeScript defaults when available.

Runtime LSP handling is split across:

- `tool_executor_web_lsp_static.go`: LSP dispatch and live-client management.
- `tool_executor_lsp_test.go`: runtime behavior tests.
- `internal/lsp`: stdio client implementation.
- `cmd/tastecode`: default server discovery and registration.

## Session, Prompt, and Context

The runtime consumes `internal/session` but does not own session persistence directly. The caller provides the active session and save/load behavior.

Prompt context enters through:

- `WithPromptContextProvider`
- `WithWorkspacePromptContext`
- `prompt_builder.go`
- `internal/prompt.NewExplorerContextProvider`

The context provider injects workspace information such as git status, file tree, and instruction files, depending on configuration and budget.

## Telemetry and Usage

Usage is tracked inside the runtime with `UsageTracker` and `types.CumulativeUsage`. `telemetry.go` owns the session tracer, while `internal/telemetry` owns event contracts and memory/JSONL sinks; `telemetry_types.go` is the compatibility facade.

The TUI receives context window updates from `cmd/tastecode` by combining runtime-estimated session tokens with streamed generated text/tool output estimates during a turn.

## Recovery and Resilience

Runtime recovery helpers include:

- `recovery_recipes.go`: maps known error strings to recovery categories.
- `health_probe.go`: verifies tool executor health after compaction.
- Empty-stream retry and watchdog support in `provider_stream.go`.
- Oversized first-input handling before provider requests are built.
- Worker trust prompt detection in `trust_resolver.go`.

## Testing Coverage

The runtime package has focused tests for:

- Conversation streaming and compaction.
- Tool execution, aliases, permissions, and registry behavior.
- Parallel read-only tool execution and streaming.
- macOS built-ins.
- Hooks.
- LSP executor behavior.
- Agent, team, autonomous, automation, and cron flows.
- Lane completion and lane events.
- Recovery recipes and task packets.

The expected verification command for package-level runtime work is:

```bash
go test ./internal/runtime
```

For cross-package changes involving commands, TUI, or CLI wiring, run:

```bash
go test ./...
```
