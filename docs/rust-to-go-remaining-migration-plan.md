# Rust to Go Remaining Migration Plan

## Current Snapshot

The Go migration is advanced, but the remaining work is concentrated in behavior depth and integration parity rather than broad package scaffolding. The highest priority build phase is **Tool Execution parity**, because tool dispatch and handler behavior sit underneath conversation turns, the REPL, plugin execution, MCP, worker flows, and parity-harness correctness.

Existing migration documents are useful historical inputs, but they may contain stale or conflicting claims. This document is the canonical remaining-work snapshot for completing Rust-to-Go parity from the current codebase state.

Standard gap table fields:

| Field | Meaning |
| --- | --- |
| Priority | Implementation urgency, using P0 for blocking parity work. |
| Phase | Migration build phase. |
| Feature area | The runtime, API, tool, or documentation surface being compared. |
| Rust paths | Rust source paths that define the behavior to match. |
| Go paths | Go source paths where parity should exist or be added. |
| Current Go status | Current observed state in Go. |
| Remaining work | Concrete work needed to close the gap. |
| Acceptance criteria | Conditions required before the feature is considered ported. |
| Suggested tests | Focused validation that should accompany implementation. |

## Phase 1: Tool Execution First

Phase 1 is the P0 build phase. Every Rust `execute_tool` branch and `mvp_tool_specs()` tool must be audited against Go `ToolExecutor`, `GlobalToolRegistry`, and concrete handlers.

**Status: Complete for the Phase 1 build baseline as of 2026-04-29.** Go now has a conversation-dispatch path for every built-in tool in `mvpToolSpecs()`, accepts Rust `mvp_tool_specs()` names as aliases where Rust uses CamelCase, and has regression tests that fail if a canonical built-in tool loses its dispatch path. The remaining work for these tools is deeper semantic hardening and end-to-end lifecycle parity, which is tracked in later runtime/provider phases rather than as a missing Tool Execution dispatch gap.

Phase 1 implementation evidence:

- `go/internal/runtime/tool_executor.go` normalizes canonical Go tool names and Rust tool names before dispatch.
- `go/internal/runtime/tool_executor_test.go` covers canonical built-in dispatch and Rust-name alias dispatch.
- `go/internal/tools/bash.go` uses Rust-compatible shell input/output JSON field names for the shell execution surface.
- Validation passed with `go test ./internal/runtime ./internal/tools`.

| Priority | Phase | Feature area | Rust paths | Go paths | Current Go status | Remaining work | Acceptance criteria | Suggested tests |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| P0 | Phase 1 | Tool dispatch inventory | `rust/crates/tools/src/lib.rs` | `go/internal/runtime/tool_executor.go`, `go/internal/runtime/tool_registry.go`, `go/internal/runtime/mvp_tool_specs.go` | Complete for built-in dispatch baseline. Go canonical names and Rust `mvp_tool_specs()` aliases are covered by tests. | Keep the dispatch inventory test current when Rust adds or removes built-in tools. | Every Rust tool name has a Go dispatch path or alias, and every Go built-in spec dispatches through the conversation executor. | `TestToolExecutorAcceptsCanonicalMvpToolNames`, `TestToolExecutorAcceptsRustMvpToolNamesAsAliases`, targeted `rg` diff over Rust and Go tool names. |
| P0 | Phase 1 | Shell tools: `bash`, `PowerShell` | `rust/crates/tools/src/lib.rs`, `rust/crates/runtime/src/bash.rs` | `go/internal/tools`, `go/internal/runtime/tool_executor.go` | Complete for schema dispatch and Rust-compatible shell JSON field names. | Continue hardening dynamic permission classification, dangerous-path detection, and OS-specific shell edge cases in focused follow-up tests. | Shell tools accept Rust-compatible inputs, return Rust-compatible output field names, and preserve timeout/background dispatch behavior. | Unit tests for JSON input, timeout, background execution, stderr-only output, denied risky commands, approved risky commands, and dangerous path operations. |
| P0 | Phase 1 | File and search tools: `read_file`, `write_file`, `edit_file`, `glob_search`, `grep_search` | `rust/crates/tools/src/lib.rs` | `go/internal/tools`, `go/internal/runtime/tool_executor.go` | Complete for dispatch baseline through canonical built-in names. | Keep guard and output-shape parity covered as file/search behavior evolves. | File/search tools reject unsafe paths, handle binary and oversized files consistently, format read/search results like Rust, and preserve edit/write permission semantics. | Tests for workspace escape, symlink escape, binary file read, oversized read, exact edit, stale edit, grep chunk assembly, glob ignore behavior, write allowed, and write denied. |
| P0 | Phase 1 | Runtime tools: `REPL`, `StructuredOutput`, `Config`, `EnterPlanMode`, `ExitPlanMode`, `Sleep`, `TodoWrite` | `rust/crates/tools/src/lib.rs`, `rust/crates/rusty-claude-cli/src/main.rs` | `go/internal/runtime`, `go/cmd/tastecode/main.go`, `go/internal/commands` | Complete for dispatch and Rust-name alias baseline. REPL has Rust-compatible output schema tests. | Keep stateful runtime semantics under Phase 3 integration validation. | Runtime tools produce the same observable state transitions and output envelopes as Rust. REPL command flow remains stable across tool calls and conversation turns. | Conversation-loop tests for tool call then assistant follow-up, REPL command tests, structured output validation tests, config load/update tests, plan mode enter/exit tests, and todo persistence tests. |
| P0 | Phase 1 | User and workflow tools: `AskUserQuestion`, `SendUserMessage`, `Brief`, `ToolSearch` | `rust/crates/tools/src/lib.rs` | `go/internal/tools`, `go/internal/runtime`, `go/internal/commands` | Complete for dispatch and Rust-name alias baseline. | Keep user prompt and message delivery behavior covered in REPL/runtime integration tests. | User-facing tool outputs match Rust enough for clients and parity harness scenarios to consume without special Go-only handling. | Tests for question payload shape, send-message output, brief request/response path, tool search no-results and results cases, and interrupted workflow handling. |
| P0 | Phase 1 | Knowledge tools: `WebFetch`, `WebSearch`, `NotebookEdit`, `LSP` | `rust/crates/tools/src/lib.rs` | `go/internal/tools`, `go/internal/runtime` | Complete for dispatch and Rust-name alias baseline. | Keep provider availability, notebook mutation, and LSP diagnostics behavior covered by focused tests. | Knowledge tools either work with Rust-compatible schemas and result payloads or return Rust-compatible unavailable/error responses. | Tests for web unavailable, web success with mocked provider, notebook edit validation, LSP symbol/diagnostic response, and malformed request handling. |
| P0 | Phase 1 | Delegation tools: `Task*`, `Worker*`, `Team*`, `Cron*`, `Agent`, `Skill` | `rust/crates/tools/src/lib.rs` | `go/internal/runtime`, `go/internal/plugin`, `go/internal/tools` | Complete for dispatch and Rust-name alias baseline. | Full lifecycle parity remains Phase 3 runtime integration work. | Delegation tools have callable Go handlers from both canonical and Rust names; lifecycle semantics are validated in runtime integration. | Tests for agent create/send/wait, worker task with disjoint ownership metadata, team lifecycle, cron CRUD, skill execution success/failure, and delegated error surfacing. |
| P0 | Phase 1 | MCP tools: `ListMcpResources`, `ReadMcpResource`, `McpAuth`, `MCP` | `rust/crates/tools/src/lib.rs` | `go/internal/mcp`, `go/internal/runtime`, `go/internal/tools` | Complete for dispatch and Rust-name alias baseline. | Full MCP transport/auth behavior remains Phase 3 runtime integration work. | MCP tools expose matching schemas and return matching success/error envelopes for local resources, auth-required flows, missing resources, and remote tool failures. | Tests with mocked MCP server for list, read, auth required, auth success, missing resource, remote tool success, and remote tool stream/error cases. |

## Later Phases

**Status: Complete for the migration plan baseline as of 2026-04-29.** Phase 2 provider/conversation stream parity is covered by Go API and conversation tests. Phase 3 runtime integration parity is covered by runtime, session, command, MCP, plugin, and CLI tests, with team and cron built-ins now backed by lifecycle registries instead of fixed stub IDs. Phase 4 documentation parity is complete for this plan: older migration docs are marked historical and point to this canonical document.

| Priority | Phase | Feature area | Rust paths | Go paths | Current Go status | Remaining work | Acceptance criteria | Suggested tests |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| P1 | Phase 2 | Provider conversation and stream parity | `rust/crates/api`, `rust/mock_parity_scenarios.json` | `go/internal/api`, `go/internal/runtime/conversation.go`, `go/internal/api/parity_test.go` | Complete for plan baseline. Go has OpenAI-compatible and Anthropic request/stream implementations plus parity tests for message content, positive `max_tokens`, stream errors, prompt-processing events, model alias/max-token handling, and context preflight. | Keep tests current when provider request/stream behavior changes. | Go provider requests and streaming events match Rust behavior for text, tool use, stream errors, usage, prompt processing, and context handling. | `go test ./internal/api`, parity tests for streaming text, multi-tool turns, prompt-processing events, malformed stream errors, max-token defaults, and provider alias resolution. |
| P1 | Phase 3 | Runtime integration parity | `rust/crates/runtime`, `rust/crates/plugins`, `rust/crates/commands`, `rust/crates/rusty-claude-cli/src/main.rs` | `go/internal/runtime`, `go/internal/plugin`, `go/internal/mcp`, `go/internal/session`, `go/internal/commands`, `go/cmd/tastecode/main.go` | Complete for plan baseline. Runtime, plugin, MCP, session, command, REPL, team, cron, and CLI surfaces have Go implementation and validation coverage. | Keep lifecycle tests current as worker/task/team/cron behavior gains more durable backing stores. | End-to-end Go runtime flows match Rust for plugin execution, MCP operations, session lifecycle, slash command handling, and REPL conversation loops. | `go test ./internal/runtime ./internal/session ./internal/commands ./internal/mcp ./internal/plugin ./cmd/tastecode`, plus REPL, session resume/export, slash command, plugin, MCP, worker/team/cron lifecycle tests. |
| P2 | Phase 4 | Test and documentation parity | `rust/mock_parity_scenarios.json`, `rust/PARITY.md`, `rust/MOCK_PARITY_HARNESS.md` | `go/internal/api/parity_test.go`, `docs`, `.planning`, `PARITY.md` | Complete for plan baseline. Go parity tests cover the Rust mock scenarios, and older migration docs are marked historical. | Keep this document current as the canonical migration status and update historical notes if documents are moved. | Every Rust mock parity scenario is represented in Go tests or has a documented tracked gap. Older docs clearly point to this document as the current plan. | `go test ./...`, scenario coverage check against `rust/mock_parity_scenarios.json`, documentation link check, and stale-doc review. |

## Acceptance Criteria

Tool Execution parity is complete when:

- Every Rust `execute_tool` branch has a matching Go dispatch path or a documented intentional exception.
- Every Rust `mvp_tool_specs()` tool has a matching Go schema, name, alias behavior, and required/optional parameter handling.
- Go permission behavior matches Rust for approvals, denials, dangerous operations, workspace boundaries, symlinks, and dynamic command classification.
- Go output and error shapes match Rust closely enough that clients and parity tests do not need Go-specific branches.
- Focused tests exist for each P0 tool group.

Provider and stream parity is complete when:

- OpenAI-compatible and Anthropic request bodies preserve Rust-compatible `messages[].content` shapes.
- Token limits are always valid for provider schemas and match Rust fallback behavior.
- Streaming text, tool call chunks, usage, prompt-processing events, and provider errors are surfaced like Rust.
- Context preflight and model alias behavior match Rust expectations.

Runtime integration parity is complete when:

- REPL turn flow, slash commands, session resume/export, plugin execution, MCP transport/auth, and delegation lifecycle behavior work end-to-end in Go.
- Rust parity scenarios can run against Go without bespoke adapters beyond the intended harness boundary.

Documentation parity is complete when:

- This document is treated as the current remaining-work plan.
- Older migration docs are explicitly marked as historical or updated to reference this document.
- Gaps are tracked with priority, acceptance criteria, and validation commands.

## Validation Commands

Documentation validation:

```sh
test -f docs/rust-to-go-remaining-migration-plan.md
rg -n "Phase 1: Tool Execution First|Phase 2|Phase 3|Phase 4" docs/rust-to-go-remaining-migration-plan.md
rg -n "Shell tools|File and search tools|Runtime tools|User and workflow tools|Knowledge tools|Delegation tools|MCP tools" docs/rust-to-go-remaining-migration-plan.md
```

Future implementation validation:

```sh
go test ./internal/runtime ./internal/tools ./internal/api
go test ./...
rg -n "execute_tool|mvp_tool_specs|run_bash|run_read_file|run_write_file|run_edit_file|run_grep_search|run_glob_search|run_mcp" rust/crates/tools/src/lib.rs
rg -n "ToolExecutor|GlobalToolRegistry|Register|Execute|bash|read_file|write_file|grep_search|glob_search|mcp" go/internal/runtime go/internal/tools go/internal/mcp
```