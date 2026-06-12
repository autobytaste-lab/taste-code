# Go Runtime Tool Error Diagnostics Design

Date: 2026-05-09
Status: Approved for implementation planning

## Summary

Add local-only diagnostics for failed Go runtime tool calls. When `ConversationRuntime.executeTool` runs an allowed tool and the tool execution returns an error, TasteCode records the failure in a per-session diagnostics directory:

```text
.tastecode/diagnostics/<session-id>/
  events.jsonl
  issues.json
```

`events.jsonl` is an append-only raw failure log. `issues.json` is a grouped summary keyed by `tool name + normalized error fingerprint`. A new CLI inspection command reads `issues.json` and prints grouped failures for debugging.

The first version captures only tool execution errors. It does not capture provider errors, turn-level failures, permission denials, hook denials, warnings, or panics.

## Goals

- Capture failed runtime tool calls with enough raw context to debug them later.
- Keep every raw failure event in `events.jsonl`.
- Maintain `issues.json` as a human-readable grouped summary for recurring failures.
- Group repeated failures by canonical tool name and normalized error fingerprint.
- Provide a CLI command for inspecting grouped diagnostics.
- Ensure diagnostics failures never alter normal runtime/tool-call behavior.
- Store all artifacts locally under `.tastecode/diagnostics/<session-id>/`.

## Non-goals

- Provider, HTTP, or turn-level error collection.
- Permission denial or hook denial collection.
- Panic recovery or stack trace capture.
- Automatic fix-plan generation.
- Flutter/Web UI display.
- Remote telemetry upload.
- Privacy filtering or redaction in v1.
- Retention cleanup or rotation unless an existing artifact cleanup mechanism is trivial to reuse.

## Architecture

Introduce a focused runtime component named `ToolErrorDiagnosticsRecorder`, responsible for persistence and grouping. It should be optional on `ConversationRuntime`, similar to `SessionTracer`, and wired through a constructor option such as `WithToolErrorDiagnostics(recorder)`.

`ConversationRuntime.executeTool` is the integration point. It already has the necessary context after hooks, permission checks, AutoByTaste gates, and `executeToolCall`. On error, it can provide:

- session ID and workspace root
- current iteration
- tool use ID and tool name
- hook-modified effective input
- raw executor output, if any
- final runtime-visible failure output
- error text
- duration

Diagnostics recording must happen only for actual execution errors from `executeToolCall`. Tool results that are errors because of permission rejection, hook cancellation, hook denial, or AutoByTaste gate blocking are outside v1 scope.

Plugin tool failures should be included because `executeToolCall` covers both plugin tools and built-in executor tools. The event should include `plugin_tool: true` when the failure comes from a plugin tool and `plugin_tool: false` otherwise. If the implementation cannot determine this without changing `executeToolCall`, add that small metadata return path as part of the feature.

## Artifact Layout

For session `<session-id>`, write:

```text
.tastecode/diagnostics/<session-id>/events.jsonl
.tastecode/diagnostics/<session-id>/issues.json
```

These files are runtime/debug artifacts. They may contain raw tool inputs, raw outputs, and error text, so they should stay local and must not be committed.

## Raw Event Format

Each failed tool execution appends one JSON object to `events.jsonl`.

Required fields:

```json
{
  "session_id": "session-...",
  "tool_use_id": "toolu_...",
  "iteration": 1,
  "sequence": 12,
  "timestamp": "2026-05-09T12:34:56.789Z",
  "source": "conversation_runtime.execute_tool",
  "workspace_root": "/absolute/workspace/root",
  "tool_name": "bash",
  "canonical_tool_name": "bash",
  "input": "{...raw tool input...}",
  "raw_output": "partial/raw executor output before error, if any",
  "failure_output": "final error output returned to the model",
  "error": "exit status 1",
  "duration_ms": 123,
  "normalized_error": "exit status <number>",
  "fingerprint": "bash:exit status <number>"
}
```

Optional fields:

- `plugin_tool`: boolean when cheap to determine.
- `error_category`: string when categorization is obvious, such as `unknown_tool`, `command_exit`, `json_parse`, `timeout`, or `io`.

The chosen behavior is full raw capture. The recorder stores full raw tool input and output on error for maximum debuggability.

## Issue Summary Format

`issues.json` stores a top-level summary plus grouped issues. The JSON shape below is the v1 contract and should be used by the recorder and CLI.

Example:

```json
{
  "session_id": "session-...",
  "workspace_root": "/absolute/workspace/root",
  "updated_at": "2026-05-09T12:34:56.789Z",
  "total_events": 7,
  "issue_count": 2,
  "issues": [
    {
      "fingerprint": "bash:exit status <number>",
      "tool_name": "bash",
      "canonical_tool_name": "bash",
      "normalized_error": "exit status <number>",
      "first_seen": "2026-05-09T12:00:00.000Z",
      "last_seen": "2026-05-09T12:34:56.789Z",
      "count": 5,
      "latest_event_sequence": 12,
      "latest_error": "exit status 1",
      "latest_input": "{...raw latest input...}",
      "latest_output": "...raw latest output...",
      "examples": [8, 10, 12]
    }
  ]
}
```

Each issue keeps the latest raw input/output for convenience. The authoritative raw history is `events.jsonl`.

## Fingerprinting and Normalization

The fingerprint is based on:

```text
canonical_tool_name + normalized_error
```

Normalization should remove common volatile details so recurring failures group together. It should preserve enough meaning for humans to recognize the issue.

Normalize at least:

- workspace-root absolute paths to `<workspace>`
- session IDs to `<session>`
- long hex IDs and UUID-like strings to `<id>`
- timestamps to `<timestamp>`
- durations to `<duration>`
- obvious line/column numbers to `<number>` when they are likely volatile
- standalone exit status numbers to `<number>`

Raw event fields preserve the original exact values.

## Runtime Behavior and Safety

Diagnostics must be best-effort. If the recorder cannot create directories, append to `events.jsonl`, read/update/write `issues.json`, or normalize a failure, the runtime logs the diagnostics error through the existing logger and continues returning the original tool result to the model.

The recorder must not panic on malformed data. It should validate and default missing optional fields.

The recorder must be concurrency-safe for a single TasteCode process. Read-only tool calls can execute in parallel, so append/update operations must be protected by a mutex. Cross-process file locking is out of scope for v1.

## CLI Inspection

Add a first-version CLI command for diagnostics inspection. The implementation should follow the existing CLI style. Acceptable command shapes include:

```bash
tastecode diagnostics
tastecode diagnostics <session-id>
tastecode diagnostics --session <session-id>
```

Behavior:

- With a session ID, read `.tastecode/diagnostics/<session-id>/issues.json`.
- Without a session ID, use the current/latest session only if the runtime already has a reliable convention. Otherwise print available diagnostic session IDs and explain how to choose one.
- Print human-readable output by default:
  - fingerprint or short issue ID
  - tool name
  - count
  - first/last seen
  - latest error
  - path to raw `events.jsonl`
- Do not print full raw inputs/outputs by default because they may be large or sensitive.
- A `--json` flag is optional for v1. Add it only if it fits existing CLI argument patterns cleanly.

## Testing

Component tests for the recorder:

- appends a raw event to `events.jsonl`
- creates `issues.json` for the first failure
- updates `issues.json` for repeated failures
- groups volatile variants of the same error into one fingerprint
- keeps distinct normalized errors as separate issues
- preserves raw input/output in `events.jsonl`
- is safe under concurrent record calls
- returns/logs diagnostics write failures without panicking

Runtime tests:

- `ConversationRuntime.executeTool` records a failure when a tool returns an error.
- successful tool calls do not create diagnostics.
- permission, hook, and AutoByTaste gate denials do not create diagnostics in v1.
- diagnostics write failures do not change the model-visible tool result.

CLI tests:

- command reads an existing `issues.json` and prints grouped issues.
- command handles missing diagnostics with a helpful message.
- command does not print raw input/output in default human-readable mode.

## Acceptance Criteria

- A failed tool call creates `.tastecode/diagnostics/<session-id>/events.jsonl`.
- A failed tool call creates or updates `.tastecode/diagnostics/<session-id>/issues.json`.
- Repeated failures group by canonical tool name and normalized error fingerprint.
- Raw failed tool input/output is stored in `events.jsonl`.
- `tastecode diagnostics` can display grouped issues from `issues.json`.
- Diagnostics persistence failures never break normal conversation or tool-call behavior.
- No remote upload, UI display, panic capture, or automatic fix-plan generation is added in v1.
