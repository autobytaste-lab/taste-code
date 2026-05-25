# Conversation RPC Migration Phase 0: Baseline Instrumentation Design

## Purpose

Phase 0 establishes privacy-safe baseline metrics for the current legacy conversation flow before moving conversation state from Flutter into the Go runtime. The goal is to make later RPC migration phases measurable without changing chat behavior now.

This design is based on `docs/conversation-rpc-migration-plan.md`, specifically Phase 0: Baseline and Instrumentation.

## Scope

Phase 0 adds instrumentation only around the existing Flutter-owned chat state machine and legacy `/api/turn` stream flow.

It measures:

- streamed runtime event count,
- Flutter-side text chunk count,
- average text chunk size,
- time to first token,
- time to final response,
- active conversation retained-state/render-pressure estimate,
- history hydration duration,
- queue depth,
- reconnect/replay counters where existing paths expose them,
- display element count.

Phase 0 does not add new RPC endpoints, does not move state ownership to Go, and does not alter stream semantics.

## Non-goals

Phase 0 will not change:

- `/api/turn`,
- runtime event parsing semantics,
- message mutation order,
- text buffering or flush cadence,
- queue behavior,
- stop behavior,
- ask behavior,
- hydration behavior,
- rendered chat output,
- production telemetry or persistence.

Phase 0 also will not introduce server-owned conversation snapshots, patch streams, or reducer logic. Those belong to later migration phases.

## Current Flow

The current legacy flow remains unchanged:

```text
Flutter submits prompt
  -> POST /api/turn
  -> Go streams raw RuntimeEvent JSON lines
  -> Flutter applies RuntimeEvent into ChatConversation
  -> Flutter renders current chat UI
```

Instrumentation observes this flow and records counters/timings. It must not control the flow.

## Recommended Approach

Extend the existing Flutter diagnostics layer first.

The current code already has `ChatPerformanceSnapshot`, `ChatPerformancePolicy`, and tests in `chat_performance_diagnostics_test.dart`. Phase 0 should build on that foundation instead of introducing a separate monitoring subsystem.

This keeps the first slice low risk, aligns with existing patterns, and produces useful before/after comparison data for later RPC phases.

A small Go-side hook boundary can be documented for future use, but Phase 0 implementation should not require backend changes unless a minimal request/stream timing counter is already available without changing behavior.

## Architecture

### 1. Snapshot metrics

Continue using `ChatPerformanceSnapshot` for retained-state and render-pressure estimates.

Extend or derive fields at call sites for:

- active retained text size,
- visible message count estimate,
- markdown/render block pressure,
- display element count,
- queue depth,
- hydrated conversation count,
- cached summary count.

`toLogFields()` must remain privacy-safe.

### 2. Per-turn trace metrics

Add a Flutter-side per-turn trace helper, for example `ChatTurnPerformanceTrace`.

The trace records one live turn:

- turn start time,
- first token time,
- final/terminal time,
- runtime event count,
- text chunk count,
- total text chunk chars,
- average text chunk size,
- terminal event type,
- completed/error/stopped flags.

The trace may be mutable while the turn is running, but exported log fields should be a stable value map containing only safe metadata.

### 3. Hydration trace metrics

Add a hydration trace helper, for example `ChatHydrationPerformanceTrace`.

The trace records:

- hydration start/end,
- hydration duration,
- replayed or buffered event count,
- message count after hydration,
- display element count after hydration,
- retained text/render-pressure estimate after hydration.

### 4. Debug logging adapter

Add a central debug logger helper, for example `ChatPerformanceDebugLogger`.

Responsibilities:

- decide whether to log in debug/development mode,
- emit stable event names/prefixes for easy comparison,
- accept only privacy-safe field maps,
- avoid production telemetry by default.

## Data Flow

### Per-turn metrics

1. When a user submits a prompt and the live turn begins, Flutter creates or resets a per-chat/per-turn trace.
2. Every received `RuntimeEvent` increments the runtime event counter.
3. Every `text` event increments text chunk count and total streamed text chars.
4. The first non-empty text chunk records time to first token.
5. Terminal events such as `done`, `error`, or `stopped` record final duration and terminal state.
6. The trace is logged as a privacy-safe baseline record.

### Hydration metrics

1. Start a hydration trace before a historical conversation load begins.
2. Count replayed or buffered events when hydration reconciles live updates.
3. End the trace after the chat is usable/renderable.
4. Log duration, final counts, replay/buffered event count, and retained/render pressure estimates.

### Debug-only logs

Logs may include:

- chat ID,
- counters,
- durations,
- queue depth,
- reconnect attempt count,
- hydration replay/buffer count,
- display element count,
- pressure classification,
- terminal event type.

Logs must not include:

- user prompt text,
- assistant response text,
- reasoning text,
- tool arguments,
- tool output,
- raw runtime event JSON,
- secrets,
- file contents,
- file paths when avoidable.

## Integration Points

Likely integration points in `clients/flutter/tastecode_ui/lib/src/app/` are:

- `taste_code_home_turn_stream.dart` for turn start/end and stream lifecycle timing,
- `taste_code_home_turn_events.dart` for event count, text chunk count, terminal events, and hydration replay counters,
- `taste_code_home_turn_text.dart` if pending text buffering is the cleanest place to count chunk sizes,
- `taste_code_home_chat_history.dart` for hydration duration and final pressure snapshots,
- existing performance governor paths for pressure classification when already evaluated.

Integration should be observational. Existing state mutations should happen in the same order as before.

## Testing

Add tests beside the existing chat diagnostics tests.

### `ChatTurnPerformanceTrace` tests

Verify that it:

- counts runtime events,
- counts text chunks,
- computes average chunk size,
- records first token only once,
- records terminal duration,
- records terminal event type,
- excludes prompt/assistant/tool content from `toLogFields()`.

### `ChatHydrationPerformanceTrace` tests

Verify that it:

- records duration,
- records replay/buffered event counts,
- records message/display counts,
- excludes chat content from `toLogFields()`.

### `ChatPerformanceSnapshot` tests

If display element count is added or derived, verify that it appears in log fields without exposing content.

### Integration-light tests

Where practical, simulate a small event sequence and verify emitted counters without changing chat state expectations.

## Acceptance Criteria

Phase 0 is complete when:

- the current legacy chat flow still works unchanged,
- debug baseline logs can compare event count, text chunk count, average chunk size, time to first token, time to final response, active conversation pressure estimate, hydration duration, queue depth, replay/buffered event count, and display element count,
- tests prove diagnostic logs do not include chat content,
- no production telemetry, persistent storage, or new server RPC is added,
- existing Flutter tests still pass.

## Self-review

- Placeholder scan: no TODO/TBD placeholders remain.
- Consistency check: this design keeps Phase 0 observational and defers snapshots/patch streams/reducers to later phases.
- Scope check: this is focused enough for a single implementation plan.
- Ambiguity check: privacy-sensitive fields are explicitly excluded, and acceptance criteria define the measurable baseline.
