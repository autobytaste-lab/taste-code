# Go Runtime Telemetry and Monitoring

This document explains how TasteCode's Go runtime telemetry can catch runtime issues, tool errors, provider failures, and resource leaks, and how operators should monitor those signals.

## Goals

Runtime telemetry should answer four questions:

- What happened in a session or turn?
- Which tool, provider call, hook, plugin, MCP server, or runtime stage failed?
- Is the runtime becoming unhealthy over time, for example through goroutine or heap growth?
- What local artifact should an engineer inspect first?

Telemetry should stay local by default. Do not send raw traces, raw tool inputs, raw tool outputs, or diagnostics files to external systems unless they have been reviewed for secrets.

## Existing Signals

### Operational JSONL logs

The process logger in `internal/logger` writes structured JSONL events. It is initialized from environment variables in `cmd/tastecode/main.go`.

Important environment variables:

```sh
export TASTECODE_LOG_FILE="$HOME/.tastecode/logs/tastecode.jsonl"
export TASTECODE_LOG_LEVEL=info
export TASTECODE_LOG_STDERR=1
```

Default paths:

- Process log: `$HOME/.tastecode/logs/tastecode.jsonl`
- Session log: `$HOME/.tastecode/logs/sessions/<session-id>/tastecode.jsonl`
- Session trace: `$HOME/.tastecode/logs/traces/<session-id>.jsonl`

Operational logs catch lifecycle and setup problems such as:

- `process.started`
- `repl.session_started`
- `repl.trace_enabled`
- `repl.trace_sink_failed`
- `plugins.discovery_failed`
- `plugins.initialize_failed`
- `mcp.configured`
- `mcp.shutdown_failed`
- `tool.started`
- `tool.completed`
- `tool.failed`
- `provider_health_failed`
- `session_save_failed`

### Session trace JSONL

`runtime.SessionTracer` records ordered per-session events to a `TelemetrySink`. The REPL attaches a `JsonlTelemetrySink` when logging is enabled.

Core trace events:

- `turn_started`
- `assistant_iteration_completed`
- `tool_execution_started`
- `tool_execution_finished`
- `turn_completed`
- `turn_failed`
- `context_compaction`
- `provider_context_projection`
- `http_request_started`
- `http_request_succeeded`
- `http_request_failed`
- `analytics`

Use session traces to reconstruct a failed turn. Sequence numbers show the order. Attributes show iteration, tool name, error stage, context pressure, token savings, HTTP status, and retryability.

Example:

```sh
jq -c 'select(.type=="session_trace") | {seq:.sequence,name:.name,attrs:.attributes}' \
  "$HOME/.tastecode/logs/traces/<session-id>.jsonl"
```

### Tool error diagnostics

`runtime.ToolErrorDiagnosticsRecorder` persists failed tool executions and grouped issue summaries. It is attached to normal REPL and runtime API processes.

Default roots:

- User-level doctor root: `$HOME/.tastecode/doctor/<session-id>/`
- Workspace diagnostics root: `<workspace>/.tastecode/diagnostics/<session-id>/`
- Workspace doctor root: `<workspace>/.tastecode/doctor/<session-id>/`

Important files:

- `events.jsonl`: raw failed tool events
- `issues.json`: grouped failures by fingerprint
- `notifications.jsonl`: emitted when a repeated issue reaches the threshold
- `BUG_REPORT.md`: local admin summary with Go runtime snapshot

The default notification threshold is 3 repeated failures for the same fingerprint. The generated bug report intentionally omits raw tool input and raw output; inspect `events.jsonl` only when the summary is not enough.

Use the slash command layer to inspect and trigger follow-up debugging:

```text
/doctor
/doctor <session-id>
/doctor --fix all
```

### Runtime monitor coordinator

`internal/monitor` provides an opt-in runtime monitor.

Start a local coordinator:

```sh
go run ./cmd/tastecode monitor \
  --host 127.0.0.1 \
  --port 8775 \
  --token "$TASTECODE_MONITOR_TOKEN"
```

Useful flags:

- `--token KEY`: required bearer token for the dashboard, APIs, runtime ingest WebSocket, metrics, and pprof.
- `--host HOST`: bind address. Default: `127.0.0.1`.
- `--port PORT`: bind port. Default: `8775`.
- `--retention-days DAYS`: delete old monitor events at startup. Default: `30`.
- `--store PATH`: SQLite store path. Default: `<cwd>/.tastecode/monitor.sqlite`.
- `--pprof`: expose coordinator-process pprof routes under `/admin/monitor/debug/pprof/`.

Dashboard:

```text
http://127.0.0.1:8775/admin/monitor
```

Runtime ingest stream:

```text
ws://127.0.0.1:8775/admin/monitor/v1/runtime-stream
```

Read APIs:

```text
GET /admin/monitor/v1/runtimes
GET /admin/monitor/v1/runtimes/<runtime-id>
GET /admin/monitor/v1/events?runtime_id=<runtime-id>&type=<event-type>
GET /admin/monitor/v1/diagnostics
GET /admin/monitor/v1/logs
GET /admin/monitor/metrics
```

All monitor HTTP and WebSocket requests must include:

```text
Authorization: Bearer $TASTECODE_MONITOR_TOKEN
```

Prometheus-style metrics endpoint:

```text
http://127.0.0.1:8775/admin/monitor/metrics
```

Local Prometheus deployment:

```sh
export TASTECODE_MONITOR_TOKEN=tastecode-local-monitor

cd go
go run ./cmd/tastecode monitor \
  --host 127.0.0.1 \
  --port 8775 \
  --token "$TASTECODE_MONITOR_TOKEN" \
  --store ../.tastecode/monitor.sqlite
```

In another terminal from the repository root:

```sh
docker compose -f deploy/monitor/prometheus.compose.yml up -d
```

The local Prometheus config in `deploy/monitor/prometheus.yml` scrapes
`host.docker.internal:8775` with the bearer token `tastecode-local-monitor`.
If you use a different monitor token, update the `bearer_token` there to match.
Prometheus will listen at `http://127.0.0.1:9090`.
Grafana will listen at `http://127.0.0.1:3000` with `admin` /
`tastecode-local-monitor` for the local stack. The provisioned
`TasteCode Runtime Monitor` dashboard covers runtime health, active work,
memory, goroutines, feature warnings/errors, LLM token usage, tool latency, and
dropped monitor events.

Exported metric families:

- `tastecode_monitor_runtimes{status}`: number of known runtimes by status.
- `tastecode_runtime_info{runtime_id,name,host,workspace,status,provider,model}`: static runtime identity labels; value is always `1`.
- `tastecode_runtime_status{runtime_id,status}`: per-runtime status gauge for runtime-specific online/offline/stale alerts; the current status label has value `1`.
- `tastecode_runtime_last_seen_age_seconds{runtime_id}`: seconds since the coordinator last received hello, snapshot, event, or shutdown telemetry for the runtime.
- `tastecode_runtime_cpu_percent{runtime_id}`: current process CPU utilization percentage over the latest runtime snapshot interval.
- `tastecode_runtime_memory_bytes{runtime_id}`: current runtime heap allocation bytes.
- `tastecode_runtime_heap_sys_bytes{runtime_id}`: runtime heap bytes obtained from the OS.
- `tastecode_runtime_heap_objects{runtime_id}`: allocated heap object count.
- `tastecode_runtime_gc_cycles_total{runtime_id}`: completed GC cycle count.
- `tastecode_runtime_last_gc_pause_ns{runtime_id}`: most recent GC pause in nanoseconds.
- `tastecode_runtime_goroutines{runtime_id}`: current goroutine count.
- `tastecode_runtime_uptime_seconds{runtime_id}`: runtime uptime.
- `tastecode_runtime_active_sessions{runtime_id}`: active sessions reported by the runtime.
- `tastecode_runtime_active_turns{runtime_id}`: active runtime turns.
- `tastecode_runtime_active_tools{runtime_id}`: active tool executions.
- `tastecode_runtime_dropped_monitor_events{runtime_id}`: runtime-side monitor events dropped because the bounded queue was full.
- `tastecode_monitor_events_total{runtime_id,type}`: monitor events stored by runtime and event type.
- `tastecode_monitor_event_kinds_total{runtime_id,type,kind,severity}`: monitor events stored by event kind and severity for alerts on turn failures, provider failures, denied permissions, and hook outcomes.
- `tastecode_monitor_event_duration_ms_bucket{runtime_id,type,kind,tool_name,status,le}`: histogram buckets for monitor events that report `duration_ms`.
- `tastecode_monitor_event_duration_ms_sum{runtime_id,type,kind,tool_name,status}`: summed event durations.
- `tastecode_monitor_event_duration_ms_count{runtime_id,type,kind,tool_name,status}`: counted event durations.
- `tastecode_monitor_llm_tokens_total{runtime_id,project,provider,model,direction}`: retained LLM token usage from `llm_usage` telemetry events, split into `input`, `output`, `cache_creation`, `cache_read`, and `total` for each runtime/project/provider/model combination.
- `tastecode_monitor_llm_tokens_all_total{direction}`: retained LLM token usage summed across all monitored runtimes and projects.
- `tastecode_monitor_project_llm_tokens_total{project,direction}`: retained LLM token usage summed for each project across runtimes, providers, and models.

Optional pprof endpoints are available only when the coordinator is started with `--pprof`:

```sh
go run ./cmd/tastecode monitor \
  --host 127.0.0.1 \
  --port 8775 \
  --token "$TASTECODE_MONITOR_TOKEN" \
  --pprof
```

```text
http://127.0.0.1:8775/admin/monitor/debug/pprof/
```

When the runtime monitor config is enabled for `tastecode web`, the web/runtime
process also exposes authenticated pprof for the runtime process itself:

```text
http://127.0.0.1:8765/admin/runtime/debug/pprof/
```

Use the same bearer token configured for the monitor agent:

```sh
curl -H "Authorization: Bearer $TASTECODE_MONITOR_TOKEN" \
  http://127.0.0.1:8765/admin/runtime/debug/pprof/goroutine?debug=1
```

The monitor agent sends these envelope types:

- `runtime_hello`
- `runtime_snapshot`
- `session_event`
- `turn_event`
- `tool_event`
- `diagnostic_event`
- `log_event`
- `runtime_shutdown`

The runtime-side monitor agent emits `runtime_hello`, periodic
`runtime_snapshot`, queued session/turn/tool telemetry events, LLM usage,
permission/hook decisions, feature events, and `runtime_shutdown`. The protocol
and coordinator can also ingest diagnostic and log envelopes for richer
integrations.

Current snapshots include measured process CPU percent, memory allocation, heap allocation, heap reservation, heap objects, GC cycles, last GC pause, goroutine count, uptime, active sessions, active turn/tool counters, provider, and model. These are enough to catch obvious CPU spikes, process growth, stuck goroutines, reconnect loops, and offline runtimes.

Configure the runtime monitor in the runtime feature config:

```json
{
  "monitor": {
    "enabled": true,
    "coordinatorURL": "ws://127.0.0.1:8775/admin/monitor/v1/runtime-stream",
    "token": "replace-with-local-token",
    "runtimeID": "runtime-dev-laptop",
    "name": "Dev laptop runtime",
    "snapshotIntervalMs": 5000,
    "labels": {
      "env": "dev",
      "team": "runtime"
    }
  }
}
```

## What Telemetry Can Catch

### Turn failures

Signal:

- `turn_failed` in session trace
- Operational `provider_health_failed`, `session_save_failed`, or nearby runtime errors

Fields to inspect:

- `attributes.stage`
- `attributes.iteration`
- `attributes.error`
- preceding `tool_execution_*` and `http_request_*` events

Typical causes:

- provider stream failure
- invalid streamed JSON
- context-window pressure
- failed session persistence
- panic or cancellation surfaced as a turn error

Monitor rule:

- Alert on any `turn_failed` in production sessions.
- Page if the same `stage` appears in more than 3 sessions in 10 minutes.

### Tool failures

Signal:

- `tool.failed` in operational logs
- `tool_execution_finished` with `is_error=true`
- diagnostics `issues.json`
- diagnostics threshold notification

Fields to inspect:

- `tool_name`
- `duration_ms`
- `normalized_error`
- `fingerprint`
- `count`
- `latest_error`

Typical causes:

- shell command exits non-zero
- permission or sandbox denial
- file path boundary rejection
- MCP tool call failure
- plugin tool failure
- LSP unavailable

Monitor rule:

- Alert when a diagnostics notification is written.
- Alert when one tool has more than 5 failures in 15 minutes.
- Separate expected policy denials from real tool failures; permission-denied, hook-denied, and AutoByTaste-gate-denied paths are intentionally not recorded as repairable diagnostics.

### Provider/API instability

Signal:

- `http_request_started`
- `http_request_succeeded`
- `http_request_failed`
- `analytics` usage events

Fields to inspect:

- `path`
- `attempt`
- `status`
- `request_id`
- `retryable`
- `error`
- token and usage attributes when present

Typical causes:

- provider 429 or 5xx
- network outage
- bad API key
- model-specific failure
- request too large after context projection

Monitor rule:

- Alert when retryable provider failures exceed 10% over 5 minutes.
- Alert immediately on auth failures.
- Track request-id from provider responses so support can correlate external provider incidents.

### Context pressure and compaction issues

Signal:

- `context_compaction`
- `provider_context_projection`
- backup files under `.tastecode/context-backups/session-<id>/`

Fields to inspect:

- `stage`
- `reason`
- `task_kind`
- `before_tokens`
- `after_tokens`
- `saved_tokens`
- `required_free_tokens`
- `available_free_tokens`
- `pressure`
- `backup_path`

Typical causes:

- large session history
- repeated tool outputs
- task switch requiring more output tokens
- model context limit mismatch
- ineffective compaction

Monitor rule:

- Alert when `pressure > 1.0` after compaction.
- Alert when `saved_tokens` is low across repeated compactions in the same session.
- Warn when provider projection saves more than 50% of tokens; the local session may be far larger than the provider-visible context.

### Goroutine, heap, and process growth

Signal:

- monitor `runtime_snapshot`
- diagnostics `BUG_REPORT.md` Go runtime snapshot
- optional local pprof or manual `runtime.ReadMemStats` instrumentation during debugging

Fields to inspect:

- `memoryBytes`
- `heapAllocBytes`
- `heapSysBytes`
- `heapObjects`
- `gcCycles`
- `lastGCPauseNs`
- `goroutines`
- `uptimeSeconds`
- `activeSessions`
- `activeTurns`
- `activeTools`
- `provider`
- `model`

Typical causes:

- leaked MCP response readers
- subprocesses not reaped
- unbounded output buffers
- stuck WebSocket/SSE clients
- background agents left running
- repeated retries with blocked goroutines

Monitor rule:

- Alert when goroutines grow monotonically for 30 minutes without active turns.
- Alert when heap allocation doubles over a fixed idle window.
- Alert when memory grows while active sessions and active turns remain flat.

Current limitation: the monitor snapshot is process-level. It cannot yet attribute goroutine or heap growth to a session, tool, MCP server, or agent lane.

### MCP lifecycle failures

Signal:

- operational `mcp.configured`
- operational `mcp.shutdown_failed`
- MCP lifecycle errors from `internal/mcp`
- tool diagnostics for bridged MCP tool failures

Fields to inspect:

- server name
- phase
- method
- retryability
- stderr tail when available

Typical causes:

- server spawn failure
- initialize handshake failure
- tool or resource discovery failure
- request timeout
- stdio protocol framing error
- shutdown timeout

Monitor rule:

- Alert when one MCP server has repeated startup failures.
- Alert when request timeouts cluster by server or method.
- Include stderr tail in local-only diagnostics, but do not forward it externally without review.

## How To Monitor Locally

### Watch operational errors

```sh
tail -f "$HOME/.tastecode/logs/tastecode.jsonl" | jq -c 'select(.level=="ERROR")'
```

### Watch one session trace

```sh
tail -f "$HOME/.tastecode/logs/traces/<session-id>.jsonl" \
  | jq -c '{type,name,seq:.sequence,attrs:.attributes}'
```

### List failed turns

```sh
jq -c 'select(.name=="turn_failed") | {session_id,sequence,stage:.attributes.stage,error:.attributes.error}' \
  "$HOME/.tastecode/logs/traces/"*.jsonl
```

### List failed tool executions

```sh
jq -c 'select(.name=="tool_execution_finished" and .attributes.is_error==true) |
  {session_id,sequence,tool:.attributes.tool_name,iteration:.attributes.iteration}' \
  "$HOME/.tastecode/logs/traces/"*.jsonl
```

### Inspect grouped diagnostics

```sh
jq '.issues[] | {tool_name,fingerprint,count,latest_error}' \
  "$PWD/.tastecode/diagnostics/<session-id>/issues.json"
```

### Inspect monitor snapshots

```sh
curl -H "Authorization: Bearer $TASTECODE_MONITOR_TOKEN" \
  http://127.0.0.1:8775/admin/monitor/v1/runtimes | jq
```

### Inspect one runtime

```sh
curl -H "Authorization: Bearer $TASTECODE_MONITOR_TOKEN" \
  http://127.0.0.1:8775/admin/monitor/v1/runtimes/<runtime-id> | jq
```

### Inspect monitor events

```sh
curl -H "Authorization: Bearer $TASTECODE_MONITOR_TOKEN" \
  'http://127.0.0.1:8775/admin/monitor/v1/events?runtime_id=<runtime-id>&type=tool_event' | jq
```

Valid event type filters are `session_event`, `turn_event`, `tool_event`, `diagnostic_event`, `log_event`, and `runtime_shutdown`.

### Scrape monitor metrics

```sh
curl -H "Authorization: Bearer $TASTECODE_MONITOR_TOKEN" \
  http://127.0.0.1:8775/admin/monitor/metrics
```

## Instrumentation Guidelines

Add telemetry at boundaries, not inside every helper.

Good places:

- start and end of a turn
- before and after provider requests
- before and after tool execution
- permission, hook, and policy decisions
- MCP spawn, initialize, discovery, request, and shutdown phases
- compaction decisions
- background process creation and cleanup
- agent, worker, team, and automation lifecycle changes

Every event should include:

- `session_id` when available
- `workspace` or `workspace_root` when safe
- stable event name
- stage or phase
- attempt or sequence number
- duration in milliseconds for work that can hang
- error class and safe error message on failure
- tool name, provider, model, server name, or plugin name when relevant

Avoid:

- full prompts
- raw tool input
- raw command output
- API keys
- bearer tokens
- full environment variables
- full file contents
- unbounded stack traces

When raw evidence is necessary, store it locally in diagnostics files and point the operator to the path.

### Monitor event redaction

The monitor coordinator redacts event, diagnostic, and log payloads before writing them to SQLite. Redaction applies to `session_event`, `turn_event`, `tool_event`, `diagnostic_event`, and `log_event` payloads; `runtime_hello` and `runtime_snapshot` identity/resource fields are stored as provided.

Current redaction behavior:

- Replaces map values whose key contains `token`, `secret`, `password`, or `api_key`, or whose normalized key is exactly `authorization`; numeric telemetry counters such as `input_tokens` and `total_tokens` are preserved for metrics.
- Replaces bearer tokens in strings such as `Authorization: Bearer <value>` with `Bearer [REDACTED]`.
- Replaces common assignment forms such as `TOKEN=value`, `api_key: value`, `password=value`, and `secret: value`.
- Walks nested objects and arrays in JSON payloads.

Do not treat monitor redaction as a DLP boundary. It is a local safety net for common mistakes, not a guarantee that arbitrary command output, prompts, file contents, or third-party logs are secret-free.

## Recommended Alert Rules

| Signal | Rule | Severity |
| --- | --- | --- |
| `turn_failed` | Any production session failure | Warning |
| `turn_failed` | Same `stage` in 3 sessions within 10 minutes | Critical |
| `tool_error_diagnostics_threshold` | Notification exists | Warning |
| `http_request_failed` | Retryable provider failures > 10% for 5 minutes | Warning |
| auth failure | Any provider auth failure | Critical |
| `context_compaction` | `pressure > 1.0` after compaction | Warning |
| monitor snapshot | Goroutines grow for 30 minutes while idle | Critical |
| monitor snapshot | Heap doubles during idle window | Critical |
| MCP lifecycle | Same server fails spawn or initialize 3 times | Warning |
| trace sink | `repl.trace_sink_failed` | Warning |

## Current State and Gaps

The current telemetry is useful for local debugging and now has a monitor metrics surface, richer runtime snapshots, pprof for the monitor coordinator, trace-level tool duration, runtime active turn/tool counters, and basic monitor-event redaction.

Verified feature telemetry coverage:

- Runtime feature config has an opt-in `monitor` block with coordinator URL, token, runtime identity, labels, snapshot interval, and queue size fields.
- `tastecode monitor` serves authenticated dashboard, runtime ingest, runtime/event APIs, metrics, and optional coordinator pprof.
- The runtime monitor agent is best-effort and currently starts from normal REPL/web runtime setup when monitor config is enabled.
- Prometheus metrics are derived from coordinator SQLite state and are covered by monitor package tests.
- Local Prometheus and Grafana deployment now exists under `deploy/monitor` with scrape config, provisioned dashboard, and starter alert rules for scrape health, offline runtimes, high goroutines, long-running active tools, turn/provider failures, token spikes, and dropped events.
- The runtime monitor agent forwards session, turn, and tool trace events through a bounded best-effort queue and reports dropped event count in snapshots.
- `tastecode web` exposes runtime-process pprof under `/admin/runtime/debug/pprof/` when monitor config is enabled.
- Monitor metrics now include duration histograms for telemetry events with `duration_ms`.
- Monitor metrics now include event-kind counters plus runtime/provider/model, all-project, and per-project LLM token counters from runtime telemetry.

Implemented gap closures:

- `/admin/monitor/metrics` exposes Prometheus-style gauges and counters from monitor state.
- `deploy/monitor/prometheus.compose.yml` provides a local Prometheus and Grafana deployment for the monitor metrics endpoint.
- Runtime trace events are forwarded into the monitor coordinator as session, turn, and tool events across REPL sessions, resumed/forked sessions, and web chat runtimes.
- `tastecode_monitor_event_duration_ms` exposes Prometheus histogram series for duration-bearing events such as tool execution completion.
- `tastecode_monitor_event_kinds_total` exposes feature event counts by kind and severity.
- `tastecode_monitor_llm_tokens_total` exposes LLM token usage by runtime, project, provider, model, and token direction.
- `tastecode_monitor_llm_tokens_all_total` and `tastecode_monitor_project_llm_tokens_total` expose all-project and per-project LLM token totals by token direction.
- The monitor agent uses the configured bounded queue size and reports dropped events as `tastecode_runtime_dropped_monitor_events`.
- `runtime_snapshot` includes heap, GC, goroutine, uptime, active turn, and active tool fields.
- `tastecode monitor --pprof` exposes authenticated pprof routes under `/admin/monitor/debug/pprof/`.
- `tastecode web` exposes authenticated runtime-process pprof routes under `/admin/runtime/debug/pprof/` when monitor config is enabled.
- `tool_execution_finished`, provider `http_request_succeeded`/`http_request_failed`, `session_save`, and `mcp_request_finished` include `duration_ms` when runtime code records elapsed time.
- `mcp_request_finished` includes server, MCP method, MCP tool name when applicable, and error status for MCP list/resources/read/auth/tool calls.
- Runtime telemetry now records provider request attempts, `llm_usage`, `permission_decision`, `hook_result`, and `feature_event` records without raw prompts, tool inputs, or command output.
- Monitor event payloads redact common secret keys and token-like assignments before storage.

Remaining gaps:

- There is no OpenTelemetry OTLP exporter.
- Monitor snapshots are still mostly process-level. They include active turn/tool counters but do not yet attribute heap or goroutine growth to a session, MCP server, tool, or agent lane.
- Diagnostic and log event forwarding is supported by the protocol and agent but is not yet wired to every operational logger or diagnostics recorder.
- Prometheus histograms depend on events carrying `duration_ms`; add duration fields to any future long-running telemetry events that should participate in latency metrics.
- Redaction is conservative and pattern-based; raw diagnostics can still contain sensitive data if written outside the monitor event path.

Recommended next improvements:

- Add an OpenTelemetry OTLP exporter alongside the Prometheus-style monitor metrics endpoint.
- Add runtime gauges for subprocess count, active MCP requests, and active provider requests.
- Add consistent duration events for compaction and other long-running runtime stages so they feed the existing monitor duration histogram.
- Wire diagnostic and operational log forwarding into the monitor agent where the payload is already safe to forward.
- Add session-safe redaction for prompts, paths, env vars, command lines, and tool output across diagnostics, traces, and logs.
- Add per-tool and per-MCP-server circuit-breaker signals.

## Operator Flow

When a user reports a bad runtime session:

1. Get the session id.
2. Check the session trace for `turn_failed`, failed tools, provider failures, and compaction pressure.
3. Check operational logs around the same timestamp.
4. Check `<workspace>/.tastecode/diagnostics/<session-id>/issues.json`.
5. Open `BUG_REPORT.md` for grouped issue context and Go runtime snapshot.
6. Inspect raw `events.jsonl` only when grouped diagnostics are insufficient.
7. If heap or goroutines look suspicious, compare monitor snapshots over time.
8. Reproduce with `go test -race ./...` or a focused package test before changing runtime concurrency code.

This keeps normal debugging fast while preserving enough detail for memory leaks, protocol bugs, provider failures, and repeated tool failures.
