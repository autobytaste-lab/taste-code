# Rust to Go Remaining Migration Plan

## Current Snapshot

Last audited: 2026-04-29. Last implementation update: 2026-04-30.

The Go migration is advanced: most Rust package surfaces have Go counterparts, every Rust `mvp_tool_specs()` entry has a Go schema entry, and the REPL/runtime can advertise and dispatch built-in tools. The remaining work is not broad scaffolding. It is concentrated in behavior depth, stateful lifecycle parity, provider/session edge cases, and command/runtime integration.

This document supersedes older migration notes. Historical documents in `docs/`, `rust/`, and previous planning files are useful evidence, but this file is the current remaining-work snapshot.

Standard gap table fields:

| Field | Meaning |
| --- | --- |
| Priority | Implementation urgency, using P0 for blocking parity work. |
| Phase | Migration build phase. |
| Feature area | Runtime, API, tool, CLI, or documentation surface being compared. |
| Rust paths | Rust source paths that define the behavior to match. |
| Go paths | Go source paths where parity should exist or be added. |
| Current Go status | Current observed state in Go. |
| Remaining work | Concrete work needed to close the gap. |
| Acceptance criteria | Conditions required before the feature is considered ported. |
| Suggested tests | Focused validation that should accompany implementation. |

## Phase 1: Tool Execution First

Phase 1 remains the highest priority. Go has the tool inventory and dispatch baseline, but several tools still need full Rust behavior parity. Do not mark Phase 1 complete until the semantic gaps below are closed.

| Priority | Phase | Feature area | Rust paths | Go paths | Current Go status | Remaining work | Acceptance criteria | Suggested tests |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| P0 | Phase 1 | Tool dispatch inventory | `rust/crates/tools/src/lib.rs` | `go/internal/runtime/mvp_tool_specs.go`, `go/internal/runtime/tool_executor.go`, `go/internal/runtime/tool_registry.go` | Go has all built-in spec names and Rust-name aliases. | Keep Rust/Go tool-name diff automated; remove duplicate behavior drift between `ToolExecutor` direct handlers and `GlobalToolRegistry` built-in handlers. | Every Rust tool has one canonical Go behavior path or clearly shared handler; no tool behaves differently depending on executor entrypoint. | Tool-name diff test; tests that `ToolExecutor.Execute` and `GlobalToolRegistry.Execute` produce equivalent output for representative built-ins. |
| P0 | Phase 1 | OpenAI-compatible streamed tool calls | `rust/crates/api/src/providers/openai_compat.rs` | `go/internal/api/client.go`, `go/internal/api/openai_compat.go` | Recently fixed to accumulate streamed tool-call chunks and sanitize malformed old session fragments. | Keep hardening against provider variants: missing `id`, delayed `name`, multiple parallel tool indexes, `tool_calls: null`, non-SSE JSON fallback. | Go stores one complete tool call per OpenAI `tool_calls[].index`, never stores empty-id/name fragments, and can safely resume old sessions containing malformed fragments. | SSE tests for split argument chunks, delayed name/id, multiple tool calls, `tool_calls:null`, old malformed session history, and provider `500` retry. |
| P0 | Phase 1 | Worker tools | `rust/crates/tools/src/lib.rs`, `rust/crates/runtime/src/worker_boot.rs` | `go/internal/runtime/handler_worker.go`, `go/internal/runtime/worker_boot.go`, `go/internal/runtime/tool_executor.go` | Handler stubs were replaced with the real Go worker registry/state machine. Worker enum fields now marshal as Rust-compatible snake_case strings. Lifecycle tests cover create, trust gate, ready, prompt dispatch, and completion. | Finish deeper parity for prompt misdelivery recovery, startup-timeout evidence, persisted worker-state reload behavior, and exact Rust output field compatibility. | `WorkerCreate/Get/Observe/ResolveTrust/AwaitReady/SendPrompt/Restart/Terminate/ObserveCompletion` return Rust-compatible state snapshots and error transitions. | Add tests for misdelivery recovery, restart, terminate, provider failure completion, startup timeout classification, persisted state snapshot. |
| P0 | Phase 1 | MCP tool execution and resources | `rust/crates/tools/src/lib.rs`, `rust/crates/runtime/src/mcp*.rs`, `rust/crates/runtime/src/mcp_stdio.rs` | `go/internal/mcp`, `go/internal/runtime/handler_builtins.go`, `go/internal/runtime/mcp*.go`, `go/internal/commands/slash_commands.go` | Empty/static MCP built-in responses were removed. List/read/auth now reflect `McpToolRegistry` state, `MCP` validates server/tool instead of faking execution success, `/mcp` slash commands are wired to the active `McpServerManager`, and stdio tool/resource discovery is cached per server with reset/shutdown invalidation and rediscovery before recovered tool calls. | Finish full transport parity for SSE/http/managed proxy, auth-required flows, startup health status persistence, and default runtime registry exposure for discovered MCP tools. | MCP list/read/auth/call behavior matches Rust for configured stdio/SSE/http servers, missing resources, auth-required flows, degraded startup, and remote tool errors. | Mock MCP server tests for live tool calls, handler path equivalence, lifecycle degraded state, unsupported transport, missing server/resource/tool, slash `/mcp` list/show/tools/resources, discovery cache reuse, and reset invalidation. |
| P0 | Phase 1 | Web search | `rust/crates/tools/src/lib.rs` | `go/internal/tools/web_fetch.go`, `go/internal/runtime/tool_executor.go`, `go/internal/runtime/handler_builtins.go` | Placeholder `web search not yet implemented` was replaced with Rust-style DuckDuckGo HTML search using `TASTECODE_WEB_SEARCH_BASE_URL`, result extraction, generic-link fallback, de-duplication, result cap, domain filtering, and Rust-compatible `query/results/duration_seconds` output envelopes. | Add remaining provider failure/no-result edge tests and confirm direct executor and registry entrypoints stay equivalent. | `WebSearch` performs a real configured/default search or returns provider errors without generic unimplemented failures. Domain filtering, invalid base URL behavior, and output envelope match Rust. | Add tests for no results, provider unavailable, DuckDuckGo redirect decoding, and executor/registry output equivalence. |
| P0 | Phase 1 | Remote trigger | `rust/crates/tools/src/lib.rs` | `go/internal/runtime/handler_builtins.go`, `go/internal/runtime/tool_registry.go` | Static `triggered` response was replaced with Rust-like HTTP execution: method/header/body support, 30s timeout, response body/status, success flag, and large-body truncation. | Add timeout and truncation tests; confirm all registry/direct executor entrypoints share this handler. | RemoteTrigger performs the request and returns Rust-compatible `status_code`, body/error, method, URL, and success fields. | `httptest` cases for GET/POST/headers/body, unsupported method, timeout/error, large response truncation. |
| P0 | Phase 1 | Task/team/cron lifecycle | `rust/crates/tools/src/lib.rs`, `rust/crates/runtime/src/task_registry.rs`, `rust/crates/runtime/src/team_cron_registry.rs` | `go/internal/runtime/handler_builtins.go`, `go/internal/runtime/team_cron_registry.go`, `go/internal/registry` | Task placeholders were replaced with `TaskRegistry`-backed create/get/list/update/output/stop and packet creation. Team creation now creates prompt-backed tasks and assigns known tasks to the team. Cron create/list/delete already uses the cron registry. | Add persistence and execution subprocess semantics; harden cron schedule validation and run metadata; ensure TeamDelete stops or detaches member tasks exactly like Rust. | Task/team/cron outputs match Rust envelopes; team creation from prompt list creates/assigns tasks; cron create/list/delete validates schedules and records run metadata. | Add tests for task subprocess execution/output streaming, TeamDelete member task effects, CronCreate invalid schedules, Cron run/enable counters, persisted registry reload. |
| P0 | Phase 1 | Permission classification and enforcement | `rust/crates/tools/src/lib.rs`, `rust/crates/runtime/src/permission_enforcer.rs`, `rust/crates/runtime/src/bash_validation.rs` | `go/internal/runtime/permissions.go`, `go/internal/runtime/permission_enforcer.go`, `go/internal/tools/bash_validation.go` | Go initializes tool requirements and has dynamic shell validation, but behavior can diverge between permission policy, registry enforcer, and direct executor. | Match Rust dynamic bash/PowerShell required mode classification, dangerous path detection, deny/ask/allow rule precedence, hook overrides, and workspace/symlink boundaries. | Same command/input receives same allow/deny/escalation result in Rust and Go; denied tool results have Rust-compatible error shapes. | Table tests for harmless shell, risky shell, dangerous paths, symlink escapes, workspace writes, deny over allow, ask rules, hook allow/deny/updated input. |
| P1 | Phase 1 | File/search semantic hardening | `rust/crates/runtime/src/file_ops.rs`, `rust/crates/tools/src/lib.rs` | `go/internal/tools/file_ops.go`, `go/internal/runtime/file_ops.go` | Core read/write/edit/glob/grep paths exist. | Confirm parity for binary detection, oversized reads, offset/limit formatting, edit conflicts, replace-all behavior, ignore rules, grep output modes, multiline, and symlink/workspace guards. | Go file/search output and errors are consumable by Rust parity scenarios without Go-only branches. | Fixtures for binary/large files, CRLF, offset/limit, missing edit target, repeated edit, glob ignore, grep count/files/content modes, multiline. |
| P1 | Phase 1 | Runtime tool state | `rust/crates/tools/src/lib.rs`, `rust/crates/rusty-claude-cli/src/main.rs` | `go/internal/runtime`, `go/internal/commands`, `go/cmd/tastecode/main.go` | Config, plan mode, todo, structured output, REPL, PowerShell, and user message tools exist. | Close schema/output drift: `Config.value` supports Rust string/boolean/number while Go spec comments note simplification; plan-mode settings must persist/restore like Rust; SendUserMessage/Brief status should be included in output. | Runtime tools mutate config/session state the same way Rust does and return matching output envelopes. | Config get/set boolean/number/string tests; EnterPlanMode/ExitPlanMode restore tests; TodoWrite validation; SendUserMessage attachment/status tests; REPL timeout/error tests. |

## Phase 2: Provider Conversation and Stream Parity

| Priority | Phase | Feature area | Rust paths | Go paths | Current Go status | Remaining work | Acceptance criteria | Suggested tests |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| P0 | Phase 2 | OpenAI-compatible request history sanitation | `rust/crates/api/src/providers/openai_compat.rs` | `go/internal/api/client.go`, `go/internal/api/openai_compat.go`, `go/internal/session` | Recent fixes address malformed streamed tool-call fragments. | Add migration/repair path for saved sessions already containing malformed assistant `tool_calls` fragments; make sanitizer visible in session load/export tests. | Old bad sessions do not poison future provider requests; sanitized requests preserve valid assistant/tool pairs. | Load a JSONL session with empty-id/name tool fragments and assert the next request contains only valid `tool_calls`. |
| P0 | Phase 2 | Tool advertisement strategy | `rust/crates/rusty-claude-cli/src/main.rs`, `rust/crates/tools/src/lib.rs` | `go/internal/runtime/conversation.go`, `go/internal/api/client.go` | Go now supports `allowedTools` filtering and `tool_choice:auto`, but still advertises all tools by default. Some OpenAI-compatible providers fail with large tool lists. | Add provider/model compatibility policy for reduced default tool sets or tool-search/deferred tools when a provider cannot handle full built-ins. Preserve Rust behavior for providers that can handle full tools. | Full-tool and reduced-tool modes are deterministic, documented, and tested; provider failures retry without corrupting conversation history. | Provider mock tests for full-tool success, 500 full-tool fallback, single inferred tool fallback, no-tools fallback, and allowedTools-only advertisement. |
| P1 | Phase 2 | Anthropic parity and prompt cache | `rust/crates/api/src/providers/anthropic.rs`, `rust/crates/api/src/prompt_cache.rs` | `go/internal/api/anthropic.go`, `go/internal/api/prompt_cache.go`, `go/internal/runtime/conversation.go` | Go has Anthropic stream/request tests. | Audit prompt-cache event recording, OAuth/bearer auth enrichment, count-token preflight, retry telemetry, and usage/cost reconstruction against Rust. | Prompt cache events, request IDs, usage, retry errors, OAuth auth behavior, and context preflight match Rust. | Mock Anthropic tests for cache read/write, OAuth/bearer error, count-token fallback, retry exhaustion, request IDs. |
| P1 | Phase 2 | Conversation loop parity | `rust/crates/runtime/src/conversation.rs` | `go/internal/runtime/conversation.go` | Go loops through assistant/tool iterations and has empty-stream retry logic. | Confirm max-iteration exceeded behavior, post-tool stall/nudge behavior, hook failure merging, auto-compaction boundaries, session health probe, and partial-stream failure persistence. | Multi-tool turns, tool errors, hook feedback, compaction, empty stream retries, and max iteration failures produce Rust-compatible summaries and session messages. | Conversation tests for max iteration error, tool failure result then continue, hook denied/failed/cancelled, post-tool stall retry, compaction around tool-use boundary. |

## Phase 3: Runtime Integration Parity

| Priority | Phase | Feature area | Rust paths | Go paths | Current Go status | Remaining work | Acceptance criteria | Suggested tests |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| P0 | Phase 3 | CLI slash command depth | `rust/crates/rusty-claude-cli/src/main.rs`, `rust/crates/commands/src/lib.rs` | `go/internal/commands/slash_commands.go`, `go/cmd/tastecode/main.go`, `go/internal/tui/bubble_repl.go`, `go/internal/session/session.go` | Active REPL slash commands now expose live session/runtime state for status/context/cost/usage/export/clear/rewind/compact/summary, `/mcp` is wired to the active MCP manager, `/tasks` is wired to runtime task tools, `/agents` inspects task-backed agent work, `/plan` and `/review` create concrete background task prompts, `/hooks` inspects configured hook commands, `/rename` persists a session title, `/resume` and `/session load` load managed sessions into the active REPL, `/share` creates a local markdown share artifact, `doctor` runs real setup checks, and the TUI suggests slash commands while typing `/`. | Replace task-backed `/plan` and `/review` with inline LLM-backed command execution when a Rust-compatible command-stream path exists; extend `/agents` from task-backed inspection to full team/sub-agent lifecycle controls; add any remaining Rust command aliases and output polish. | Slash commands produce Rust-compatible output and side effects in active REPL sessions. | CLI tests for slash command side effects with active session store, mock LLM/task registries, MCP manager fixtures, hook config fixtures, doctor fixtures, share artifact fixtures, TUI slash suggestion coverage, and future inline LLM command streaming. |
| P0 | Phase 3 | Plugin runtime integration | `rust/crates/plugins`, `rust/crates/rusty-claude-cli/src/main.rs` | `go/internal/plugin`, `go/internal/plugins`, `go/internal/runtime/plugin_registry.go`, `go/internal/runtime/plugin_tools.go`, `go/cmd/tastecode/main.go`, `go/internal/commands/slash_commands.go` | Go now discovers configured install/bundled/external plugin roots, parses Rust-style manifest keys (`defaultEnabled`, `inputSchema`, `requiredPermission`), preserves Rust-style plugin ids (`name@kind`), defaults external plugins disabled unless explicitly enabled, aggregates enabled plugin hooks into the runtime hook runner, advertises enabled plugin tools to the model, executes plugin tools with Rust-compatible `CLAWD_*` environment variables, runs enabled plugin init/shutdown hooks during REPL lifecycle, exposes `/plugin`, `/plugins`, and `/marketplace` list/tools/enable/disable/install/uninstall/update commands, persists `/plugin enable/disable` state to `plugins.enabled` in `settings.json`, copies local plugin directories into the install root, only uninstalls plugins under that install root, and updates installed plugins from configured local registry metadata while preserving enabled state. | Harden lifecycle recovery/health status, enforce plugin sandbox policy, and compare hook output/error shapes against Rust fixtures. | Plugins can add tools and hooks to Go runtime exactly as Rust does, including conflict detection, persisted enablement, local install/uninstall/update, and lifecycle errors. | Plugin fixture tests for discovery, hook merge, runtime tool registration, conflict, lifecycle init failure, shutdown, external dirs, CLI plugin commands, settings persistence, local install/uninstall/update, sandbox policy, and Rust mock parity plugin roundtrip. |
| P0 | Phase 3 | MCP lifecycle and transports | `rust/crates/runtime/src/mcp_stdio.rs`, `rust/crates/runtime/src/mcp_lifecycle_hardened.rs`, `rust/crates/rusty-claude-cli/src/main.rs` | `go/internal/mcp`, `go/internal/runtime/mcp_lifecycle_hardened.go`, `go/internal/commands/slash_commands.go` | Go has stdio/SSE/http packages and manager scaffolding. REPL `/mcp` commands now report configured servers immediately and perform bounded best-effort discovery for show/tools/resources, including alias resolution and degraded startup failures. Stdio tool/resource discovery now has TTL caching with reset/shutdown invalidation. Configured remote/websocket/sdk/managed-proxy servers are preserved as lifecycle status snapshots instead of disappearing, `/mcp status` reports transport/state/phase/error/auth, `/mcp show` explains unsupported/auth-required transports, and `mcp_auth` returns structured auth output. Non-OAuth remote HTTP MCP servers are now active manager entries and support initialize, initialized notification, tools/list, tools/call, resources/list, resources/read, static headers, status snapshots, and runtime auth reporting. | Complete OAuth browser/device auth UX, dynamic `headers_helper`, WebSocket and managed proxy startup, richer SSE session negotiation beyond streamable HTTP responses, health status persistence across REPL sessions, and transport restart/reconnect controls. | MCP configured servers become available tools/resources; degraded, auth-required, and unsupported states are surfaced structurally like Rust. | End-to-end MCP stdio fixture, degraded server fixture, auth-required fixture, unsupported transport fixture, wrapper tool invocation, slash `/mcp` status/list resources, cache reuse and invalidation, remote HTTP/SSE fixture, OAuth-required status, and restart/reconnect behavior. |
| P1 | Phase 3 | Prompt/workspace context | `rust/crates/rusty-claude-cli/src/main.rs`, `rust/crates/context` | `go/internal/prompt/builder.go` | File context provider placeholders were replaced with real bounded git/file context: branch, status, git root, recent commits, diff stat, file tree, recent files, git command timeouts, and short TTL caching. | Wire this provider into every runtime prompt path that should receive workspace context, and tune token budgets/truncation against Rust. | Workspace prompts include accurate bounded git/file context without repeated expensive git calls or ignored-directory noise. | Prompt builder tests for git branch/status/diff/recent commits, file-tree ignores, recent files, cache reuse/expiry, and runtime prompt injection. |
| P1 | Phase 3 | LSP code intelligence | `rust/crates/tools/src/lib.rs`, Rust LSP/tool integration paths | `go/internal/tools/lsp.go`, `go/internal/lsp/client.go`, `go/internal/runtime/tool_executor.go`, `go/internal/config/types.go`, `go/cmd/tastecode/main.go`, `go/internal/commands/slash_commands.go` | The direct Go LSP tool client now speaks real `Content-Length` framed JSON-RPC over stdio, performs `initialize` and `initialized` before requests, parses list/object results, supports explicit command args, and surfaces server errors. Runtime config now accepts `lspServers`, REPL startup registers configured servers, and the registry invokes pooled persistent live clients for servers with command paths while preserving cached-diagnostics behavior. Live clients now capture `textDocument/publishDiagnostics` notifications and replace per-file diagnostics in the registry, REPL shutdown closes pooled LSP clients, slash commands now expose `/lsp list/status/diagnostics/restart` plus `/diagnostics [path]`, the registry records last health/error/restart metadata, and REPL startup auto-discovers installed default servers for Go, Rust, TypeScript, JavaScript, Python, and Lua while respecting explicit config. | Add deeper restart probes against real language servers, TUI LSP management polish, and config validation edge cases. | LSP tools can start configured servers and return real diagnostics, symbols, references, definitions, hover, completion, and format results with Rust-compatible output and lifecycle errors. | Add tests for gopls fixture smoke, timeout/restart against a live fixture, TUI LSP management commands, and config validation edge cases. |
| P1 | Phase 3 | Session persistence, resume, export, compaction | `rust/crates/runtime/src/session.rs`, `rust/crates/runtime/src/compact.rs`, `rust/crates/rusty-claude-cli/src/main.rs` | `go/internal/session`, `go/internal/runtime/compact.go`, `go/cmd/tastecode/main.go`, `go/internal/commands` | Core session store exists and REPL autosaves. | Close resume command depth, export formatting, rewind/undo, branch/session metadata, malformed-session repair, compaction summaries and usage reconstruction. | Rust session JSONL/legacy formats load, resume, compact, export, and recover consistently in Go. | Resume by ID/path, export markdown/json/text, compact after tool boundary, malformed old tool fragments, usage reconstruction, session list/fork. |
| P1 | Phase 3 | TUI/UX parity | `rust/crates/rusty-claude-cli/src/tui` | `go/internal/tui`, `go/cmd/tastecode/main.go` | Go has TUI components and tests. | Compare streaming renderer, tool blocks, status bar, theme behavior, session picker, diff viewer, short assistant stream, and terminal resizing with Rust. | TUI displays streamed text, tools, usage, errors, diffs, and session selection with equivalent semantics. | Golden render tests and terminal-width tests for tool blocks, streaming markdown, diff viewer, session picker, theme/status bar. |

## Phase 4: Test and Documentation Parity

| Priority | Phase | Feature area | Rust paths | Go paths | Current Go status | Remaining work | Acceptance criteria | Suggested tests |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| P0 | Phase 4 | Parity harness coverage | `rust/mock_parity_scenarios.json`, `rust/crates/rusty-claude-cli/tests/mock_parity_harness.rs` | `go/internal/api/parity_test.go`, `go/cmd/tastecode`, `go/internal/runtime` | Go has API parity tests, but not a full Rust mock parity harness equivalent for CLI/runtime behavior. | Port or mirror Rust mock parity scenarios at the Go CLI/runtime layer, including tool turns and session output contracts. | Every Rust mock parity scenario is represented in Go or has a tracked intentional exception. | Scenario coverage check against `rust/mock_parity_scenarios.json`; Go CLI harness with mock provider. |
| P1 | Phase 4 | Documentation status accuracy | `docs`, `rust/PARITY.md`, `rust/MOCK_PARITY_HARNESS.md` | `docs/rust-to-go-remaining-migration-plan.md`, historical docs | This document now records active gaps. | Mark older conflicting docs as historical if they claim full completion; keep status dates and validation commands current. | No migration doc claims 100% completion while P0/P1 gaps remain open. | `rg -n "Complete|100%|all phases"` docs rust go | review stale claims manually. |

## Acceptance Criteria

Tool Execution parity is complete when:

- Every Rust `execute_tool` branch has a matching Go dispatch path and matching behavior from both `ToolExecutor` and `GlobalToolRegistry`.
- Every Rust `mvp_tool_specs()` schema has a matching Go schema, including required fields, union types, nested `additionalProperties`, aliases, and permission requirements.
- Worker, MCP, web search, remote trigger, task/team/cron, config, and runtime tools return Rust-compatible success and error envelopes.
- Permission behavior matches Rust for dynamic shell classification, ask/allow/deny rules, hook overrides, workspace boundaries, symlinks, and dangerous paths.

Provider and stream parity is complete when:

- Anthropic and OpenAI-compatible request bodies preserve Rust-compatible message and tool shapes.
- OpenAI-compatible stream parsing never stores partial tool-call chunks as standalone conversation history.
- Provider retries and fallbacks do not corrupt sessions and are covered by tests.
- Usage, prompt-processing events, prompt cache, request IDs, max-token handling, model aliases, and context preflight match Rust.

Runtime integration parity is complete when:

- REPL turn flow, slash commands, session resume/export/compact/rewind, plugin execution, MCP lifecycle, and delegation tools work end-to-end in Go.
- Existing Rust parity scenarios run against Go without Go-specific behavior branches except documented intentional differences.

Documentation parity is complete when:

- This document remains the canonical migration status.
- Older docs are clearly historical and do not claim full completion while gaps remain.
- Every open P0/P1 gap has acceptance criteria and validation tests.

## Validation Commands

Documentation validation:

```sh
test -f docs/rust-to-go-remaining-migration-plan.md
rg -n "Phase 1: Tool Execution First|Phase 2|Phase 3|Phase 4" docs/rust-to-go-remaining-migration-plan.md
rg -n "Worker tools|MCP tool execution|Web search|Remote trigger|CLI slash command depth" docs/rust-to-go-remaining-migration-plan.md
```

Current Go validation:

```sh
cd go
go test ./internal/api ./internal/runtime ./internal/tools ./cmd/tastecode
go test ./...
```

Targeted Rust/Go parity inventory:

```sh
rg -n "pub fn mvp_tool_specs|match name|WorkerCreate|WebSearch|RemoteTrigger|MCP" rust/crates/tools/src/lib.rs
rg -n "func mvpToolSpecs|handler_worker|web search not yet implemented|placeholder|stub|RemoteTrigger|MCP" go/internal go/cmd
```

High-signal implementation targets:

```sh
rg -n "TODO: wire up real worker|stub implementations|web search not yet implemented|placeholder|not implemented" go/internal go/cmd
rg -n "tool_calls|ToolChoice|sanitize|stream_options|max_completion_tokens" go/internal/api rust/crates/api/src/providers/openai_compat.rs
rg -n "LSPClient|textDocument|Content-Length|LspRegistry|placeholder" go/internal/tools/lsp.go go/internal/lsp
```

## Historical Reference Docs

- `rust/crates/tools/src/lib.rs`
- `rust/crates/api/src/providers/openai_compat.rs`
- `rust/crates/runtime/src/conversation.rs`
- `rust/crates/rusty-claude-cli/src/main.rs`
- `rust/mock_parity_scenarios.json`
- `go/internal/runtime/tool_executor.go`
- `go/internal/runtime/tool_registry.go`
- `go/internal/runtime/handler_worker.go`
- `go/internal/api/client.go`
- `go/internal/api/openai_compat.go`
- `go/internal/commands/slash_commands.go`
- `go/internal/tools/lsp.go`
- `go/internal/lsp/client.go`
