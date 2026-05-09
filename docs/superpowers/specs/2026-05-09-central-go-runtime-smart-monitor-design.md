# Central Go Runtime Smart Monitor Design

Date: 2026-05-09
Status: Approved for implementation planning

## Summary

Add a central, read-only administrator monitor for TasteCode Go runtimes. Individual runtimes opt in through static configuration and stream live operational data to a central coordinator service. The coordinator stores 7–30 days of operational history and serves a Go web UI for administrators to inspect runtime health, active work, logs, diagnostics, and historical incidents across multiple users, sessions, workspaces, and machines.

The first version is intentionally read-only. It uses a single shared admin token for private deployments. It captures operational details, including tool inputs/outputs, command text, logs, and diagnostic payloads, because the primary use case is team/operator troubleshooting.

## Goals

- Provide a central admin/operator dashboard for multiple TasteCode runtimes.
- Show live runtime health: online/offline/stale state, host, version, uptime, CPU, RAM, goroutine/thread counts, and process state.
- Show live work: active users, sessions, turns, tools, processes, durations, workspace context, model/provider context, and busy/queue state.
- Stream and persist operational events: session, turn, tool, diagnostics, log, reconnect, shutdown, and runtime failure markers.
- Support incident review with persisted history for roughly 7–30 days.
- Serve the admin UI from the Go coordinator service.
- Keep runtime monitoring best-effort so monitor failures never interrupt normal TasteCode work.
- Use static runtime configuration for v1 while leaving room for future pairing/enrollment.

## Non-goals

- Admin mutation actions such as stopping sessions, restarting runtimes, changing settings, or clearing stuck work.
- Role-based access control, named accounts, OAuth, or SSO.
- Privacy-preserving summaries or redaction in v1.
- Perfect replay of all events missed while a runtime is offline.
- Flutter UI integration for v1.
- Auto-discovery of runtimes on private networks.
- Full audit/compliance product scope beyond lightweight operational context.

## Chosen Approach

Use a central coordinator with runtime streaming agents.

Each TasteCode runtime gets optional monitor configuration:

- coordinator URL
- shared admin token
- runtime ID
- display name
- optional labels such as team, environment, host, workspace, or owner

When enabled, the runtime opens an outbound WebSocket-style stream to the coordinator. Outbound connections work better for private networks and machines behind NAT than coordinator polling. The coordinator authenticates the stream, tracks current runtime state, persists history, and broadcasts updates to connected admin browsers.

Polling runtime endpoints and a single-runtime-only dashboard were rejected because they are less live, harder to deploy across machines, and do not satisfy the multi-user/team monitoring requirement.

## Architecture

### Runtime Monitor Agent

A new runtime-side component gathers local state and streams it to the coordinator. It should reuse existing runtime, session, telemetry, and diagnostics concepts where possible instead of duplicating instrumentation.

Responsibilities:

- load static monitor configuration
- collect runtime identity, version, host metadata, labels, capabilities, and uptime
- collect system samples such as CPU, memory, goroutines, and process/thread information where available
- collect active work state: sessions, turns, tools, processes, queue/busy state, workspace/user metadata, model/provider context, and durations
- forward operational events: session events, turn events, tool started/finished/failed, provider/runtime errors, diagnostics events, and selected logs
- maintain a background outbound stream to the coordinator
- retry with exponential backoff when the coordinator is unavailable

The agent must be best-effort. If collection, serialization, or streaming fails, it logs locally and retries without affecting normal runtime behavior.

### Coordinator Ingest Service

A new coordinator mode in the Go server accepts authenticated runtime streams. It validates the shared token, accepts versioned messages, normalizes incoming events, persists them, and maintains an in-memory latest-state index for fast dashboards.

Responsibilities:

- authenticate runtime streams using `Authorization: Bearer <shared-token>`
- validate message version, runtime ID, sequence, timestamps, event type, and payload size
- track connected, stale, offline, restarted, and disconnected runtime states
- update current runtime/session/tool/log/diagnostic indexes
- persist metric samples, events, logs, and diagnostic payloads
- broadcast live updates to admin browser clients
- isolate bad or noisy runtimes so one stream cannot crash or starve the coordinator

### Coordinator Storage

Use the existing Go project's local persistence style, preferably SQLite if it fits the current runtime store patterns.

Persist at least:

- runtimes seen by the coordinator
- runtime connection/current status
- metric samples
- active work snapshots or snapshot summaries
- operational events
- logs
- diagnostic payload references/details
- timestamps needed for retention cleanup

Retention should default to a longer operational window such as 30 days. The storage layer should make the retention window configurable later, but v1 can ship with a default constant or config field.

### Coordinator Go Web UI

The coordinator serves an administrator web UI. It should not be a chat UI. It consumes coordinator APIs and live coordinator browser streams, not direct runtime endpoints.

Primary pages:

- overview dashboard
- runtime detail
- active sessions/work
- diagnostics/errors
- logs/event timeline

## Data Flow

### Runtime Startup

When a runtime starts, it checks static monitor config. If coordinator URL and token are present, it starts the monitor agent in the background. The agent connects to the coordinator and sends a `runtime_hello` message containing identity, version, host metadata, labels, workspace context, and capabilities.

The coordinator authenticates the stream, creates or updates the runtime record, marks the runtime online, and broadcasts the updated fleet state to admin browsers.

### Live Metrics and Work State

The runtime sends periodic `runtime_snapshot` messages every few seconds. A practical v1 interval is 2–5 seconds. A snapshot includes CPU/RAM/process stats, goroutine count, uptime, active sessions, active turns, running tools/processes, queue/busy state, workspace context, and basic model/provider context.

The coordinator writes metric/history samples to storage and updates an in-memory latest-state map. The dashboard receives live updates through a coordinator-to-browser WebSocket or SSE stream.

### Operational Events

The runtime streams discrete event messages for important transitions:

- session started, completed, or failed
- turn started, completed, or failed
- tool started, completed, or failed
- diagnostic issue created or updated
- log line or structured log event
- runtime reconnect, shutdown, restart, or crash marker where detectable

Events are persisted and forwarded to live browser streams. Tool failure and diagnostic events may include raw inputs, outputs, command text, logs, and payloads because v1 grants admins operational detail visibility.

### Disconnection and Recovery

If a runtime disconnects, the coordinator marks it stale after a short grace period and offline after a longer timeout. The runtime reconnects with exponential backoff. On reconnect, it sends a fresh `runtime_hello`, a current snapshot, and a reconnect event.

V1 does not require perfect replay of events missed while offline. It should make timeline gaps visible so administrators know history may be incomplete.

## API and Message Model

Use a versioned message envelope for all runtime-to-coordinator messages:

```json
{
  "version": 1,
  "runtime_id": "runtime-prod-01",
  "sequence": 42,
  "sent_at": "2026-05-09T12:34:56Z",
  "type": "runtime_snapshot",
  "payload": {}
}
```

Required envelope fields:

- `version`: protocol version, initially `1`
- `runtime_id`: stable configured runtime ID
- `sequence`: monotonically increasing per runtime connection or per runtime process
- `sent_at`: runtime-side timestamp
- `type`: message kind
- `payload`: type-specific object

### Runtime to Coordinator

The runtime agent connects to an authenticated endpoint such as:

```text
WS /admin/monitor/v1/runtime-stream
Authorization: Bearer <shared-token>
```

Supported v1 message types:

- `runtime_hello`
- `runtime_snapshot`
- `session_event`
- `turn_event`
- `tool_event`
- `diagnostic_event`
- `log_event`
- `runtime_shutdown`

WebSocket is preferred for runtime-to-coordinator transport because it supports acknowledgements and leaves room for future operator commands. V1 remains read-only even though the transport is bidirectional.

### Coordinator to Admin Browser

The coordinator exposes token-protected APIs for the Go web UI:

```text
GET /admin/monitor/v1/runtimes
GET /admin/monitor/v1/runtimes/{id}
GET /admin/monitor/v1/runtimes/{id}/sessions
GET /admin/monitor/v1/events?runtime_id=&since=&type=
GET /admin/monitor/v1/diagnostics?runtime_id=&severity=
GET /admin/monitor/v1/logs?runtime_id=&since=
GET /admin/monitor/v1/metrics?runtime_id=&window=
GET /admin/monitor/v1/stream
```

The browser live stream may use WebSocket or SSE. Large raw payloads should be loaded on demand so the dashboard stays responsive.

## UI Design

### Overview Page

Show a compact fleet summary:

- total runtimes, online, offline, and stale
- active users, sessions, turns, and tools
- aggregate CPU/RAM pressure
- recent error rate
- slow or stuck operation count
- latest critical diagnostics/logs

Below the summary, show a runtime table with status, name, labels, host, uptime, CPU, RAM, goroutines, active sessions, active tools, latest error, and last heartbeat.

### Runtime Detail Page

For one runtime, show:

- identity, version, config labels, host, and uptime
- current resource charts for CPU, RAM, goroutines, and process/thread information where available
- active sessions, users, turns, tools/processes, and elapsed time
- recent event timeline
- latest logs
- diagnostics grouped by issue, tool, category, or error fingerprint

### Diagnostics Page

Show grouped runtime problems across the fleet:

- tool failures grouped by runtime, tool, and error fingerprint
- provider/runtime errors
- slow or stuck work indicators
- restart and disconnect patterns
- links to latest raw payloads and log context

Raw tool inputs, outputs, command text, logs, and diagnostic payloads should be collapsed by default and opened intentionally. This reduces dashboard noise and accidental exposure while still supporting deep troubleshooting.

### Logs and Timeline Page

Provide filters by runtime, workspace, session, event type, severity, and time range. Default to recent history, but allow incident review within the retention window.

The UI must not show mutation controls in v1. Buttons such as stop session, restart runtime, change provider, or clear stuck work are out of scope.

## Security and Privacy

V1 uses a single shared admin token for runtime streams and admin browser APIs. This is acceptable only for private deployments. The coordinator URL, token, and storage must be protected as sensitive operational infrastructure.

Because v1 intentionally captures raw operational detail, stored data may contain prompts, command text, tool inputs/outputs, file paths, log lines, provider errors, and diagnostic payloads. Redaction is not required in v1. Payload size limits are required to prevent unbounded storage growth and UI overload.

Future versions can add named accounts, role-based access, break-glass raw detail access, pairing/enrollment, and redaction policies.

## Error Handling and Safety

Runtime-side behavior:

- monitor failures never block normal TasteCode runtime work
- unsupported metrics return omitted/unknown fields instead of errors
- stream disconnects trigger background reconnect with exponential backoff
- event serialization failures are logged locally and skipped
- local queues should have bounded memory usage and drop oldest/non-critical events under pressure

Coordinator behavior:

- invalid tokens are rejected
- malformed messages are rejected or recorded as ingest errors without crashing the stream
- oversized payloads are rejected or truncated according to explicit limits
- missing heartbeats mark runtimes stale/offline
- storage write failures surface as coordinator health issues but should not crash all streams
- one noisy runtime must not starve dashboard APIs or other runtimes

## Testing

Runtime monitor agent tests:

- agent starts only when monitor config is present
- `runtime_hello`, `runtime_snapshot`, and event payloads match the v1 schema
- coordinator disconnects do not affect normal runtime behavior
- reconnect and exponential backoff work
- metrics collection handles unsupported OS/process values gracefully
- local event buffering stays bounded under coordinator outage

Coordinator tests:

- shared token auth accepts valid runtime streams and rejects invalid ones
- runtime hello creates or updates runtime state
- snapshots update current status and persist metric samples
- session, turn, tool, diagnostic, and log events persist and can be queried
- disconnects mark runtimes stale/offline after expected timeouts
- retention cleanup removes old history
- malformed and oversized messages do not crash ingest

Web UI/API tests:

- overview endpoint returns fleet summary
- runtime detail endpoint returns current state plus recent history
- diagnostics endpoint groups and filters issues correctly
- logs/timeline endpoint filters by runtime, session, type, severity, and time range
- live browser stream broadcasts runtime updates
- raw payload details are represented as collapsed/on-demand data rather than eagerly flooding default responses

## Acceptance Criteria

- A coordinator mode can serve a Go web UI monitor protected by a shared admin token.
- A configured runtime can connect outbound to the coordinator and send live hello/snapshot/event messages.
- The overview dashboard shows online/offline/stale runtimes and live fleet health.
- Runtime detail shows current metrics, active work, recent events, logs, and diagnostics.
- Diagnostics and logs can be queried historically within the retention window.
- Operational raw details are available on demand for admins.
- V1 exposes no mutating admin actions.
- Runtime monitoring failures do not interrupt normal TasteCode operation.
- Coordinator ingest validates auth, message shape, and payload size.
- Tests cover runtime agent behavior, coordinator ingest/storage, and monitor APIs/UI behavior.
