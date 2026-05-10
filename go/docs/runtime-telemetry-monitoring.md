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

`runtime.ToolErrorDiagnosticsRecorder` persists failed tool executions and grouped issue summaries. It is attached to normal REPL and WebUI runtimes.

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
go run ./cmd/tastecode monitor --host 127.0.0.1 --port 8775 --token "$TASTECODE_MONITOR_TOKEN"
```

Dashboard:

```text
http://127.0.0.1:8775/admin/monitor
```

Runtime stream endpoint:

```text
ws://127.0.0.1:8775/admin/monitor/v1/runtime-stream
```

The monitor agent sends:

- `runtime_hello`
- `runtime_snapshot`
- `runtime_shutdown`

Current snapshots include heap allocation, goroutine count, uptime, provider, and model. These are enough to catch obvious process growth, stuck goroutines, reconnect loops, and offline runtimes.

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
- Separate expected policy denials from real tool failures; permission-denied, hook-denied, and Superpower-gate-denied paths are intentionally not recorded as repairable diagnostics.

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
- `goroutines`
- `uptimeSeconds`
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

## Current Gaps

The current telemetry is useful for local debugging, but not yet a complete production observability stack.

Known gaps:

- No Prometheus/OpenTelemetry metrics exporter.
- No built-in pprof endpoint for heap and goroutine profiles.
- Monitor snapshots are process-level, not session-level.
- Tool duration is in operational logs, but `tool_execution_finished` trace events only include success or error.
- The monitor config has a queue size field, but the current runtime monitor agent streams snapshots directly.
- Raw diagnostics can contain sensitive tool input and output; external export needs redaction.

Recommended next improvements:

- Add an OpenTelemetry or Prometheus exporter for counters, histograms, and gauges.
- Add runtime gauges: goroutines, heap alloc, heap sys, GC pause, subprocess count, active MCP requests, active tool executions.
- Add histogram timing for provider requests, tool calls, MCP calls, compaction, and session save.
- Add session-safe redaction for prompts, paths, env vars, command lines, and tool output.
- Add pprof behind localhost-only or authenticated admin routes.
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
