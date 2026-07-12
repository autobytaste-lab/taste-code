# TasteCode Runtime Architecture

The TasteCode runtime is an application service, not a container for every
runtime-adjacent implementation. Its job is to coordinate one conversation
turn across a model provider, session state, tools, policy, and observers.

## Dependency direction

```text
CLI / TUI / Web / Gateway
            |
            v
   tastecodeapp composition root
            |
            v
 internal/runtime application facade
       |                 |
       v                 v
 runtime/ports      domain packages
       ^            (for example teammonitor)
       |
 API / tools / MCP / persistence adapters
```

Dependencies point toward the application and domain. The runtime accepts
capabilities through narrow ports; it does not require callers to know which
provider transport, tool backend, or persistence implementation is active.
Concrete construction belongs at composition boundaries, primarily
`internal/tastecodeapp` and specialized bridges such as `internal/gateway`.

## Package responsibilities

### `internal/runtime`

The compatibility facade and turn application layer. It owns:

- `ConversationRuntime` lifecycle and functional options;
- the narrow `TurnRunner` inbound contract used by turn-only adapters;
- turn preparation, provider iteration, and completion;
- ordering between assistant messages and tool results;
- coordination of compaction, permissions, hooks, and telemetry;
- compatibility aliases needed while adjacent concerns move out.

It must not become the permanent home of transport clients, UI state, SQL
repositories, or independent workforce domain models.

### `internal/runtime/ports`

Consumer-owned dependency contracts. `Provider` and `ToolExecutor` are defined
here so the application depends on behavior rather than concrete adapters.
Adding a method to a port requires a runtime use case, not adapter convenience.
For source compatibility, `Provider` currently reuses the existing API request
DTO; moving that DTO to a neutral contract package is a later migration step.

### Domain packages

Transport-neutral rules and state machines live outside the runtime facade.
`internal/teammonitor` owns team-monitor events, filters, publishing, and replay.
These packages may depend on the standard library and shared value types, but
not on HTTP, SQL, CLI, or UI packages.

### Outbound adapters

`internal/api`, `internal/tools`, `internal/mcp`, plugin integrations, and
`internal/session/persist` implement capabilities consumed by the runtime.
Adapters are assembled at process/bridge composition boundaries; the runtime
coordinates them.

## Source layout rules

Runtime files are grouped by one reason to change:

- `turn_runner.go`: the application loop;
- `provider_stream.go` and `assistant_stream.go`: provider stream handling;
- `tool_execution.go`: per-turn tool-call policy and ordering;
- `tool_executor_*.go`: concrete built-in tool adapters by domain;
- `handler_*.go`: compatibility handlers grouped by feature;
- `turn_context.go`: prompt and compaction coordination;
- `turn_observability.go`: tracing and diagnostic projection;
- `session_persistence.go`: transcript persistence boundary.

Go files in the root runtime package, including tests, have a 1,000-line
budget. New behavior should be added to a focused file or package instead of
increasing a large coordinator. Generated files use separate review criteria.

## Compatibility strategy

Refactoring follows these rules:

1. Preserve `ConversationRuntime`, `New`, `Option`, `RunOption`, `RunTurn`, and
   existing functional options while internal boundaries move.
2. Introduce ports before replacing concrete fields. Existing concrete types
   should satisfy the new interfaces without caller changes.
3. Move independent domain code behind type aliases or forwarding constructors,
   then migrate callers and remove shims in a separate change.
4. Keep behavior changes separate from mechanical file/package moves.
5. Protect message ordering, stream callback ordering, tool deduplication,
   permission/hook sequencing, persistence rollback, and compaction metadata
   with focused tests.

## Next extractions

The next low-risk boundaries are runtime storage, tool-error diagnostics, and
telemetry sinks. Workforce orchestration and context policy can follow after
their filesystem/process adapters are expressed as ports. A public embedding
API should be designed only after the internal application contract stabilizes;
it should expose public DTOs rather than aliases of `internal` types.
