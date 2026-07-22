# Architecture: Complete Streaming Data from LLM Model Response through Tools, UI Events, and Materialized Views

## Goal

Design a resilient end-to-end streaming architecture for **all runtime data produced during an LLM turn**: text deltas, reasoning/thinking, status updates, tool calls/results, context/token metrics, workforce/sub-agent updates, asks, errors, provider metadata, final turn summaries, and UI/view invalidations.

The architecture must support:

- immediate live rendering in the Flutter UI;
- append-only replay and debugging;
- low CPU usage on long responses;
- robust ordering and idempotency;
- materialized views for expensive UI projections;
- compatibility with existing webui NDJSON/SSE event contracts.

## Current implementation baseline

### Backend live turn stream

The Go web UI turn handler writes newline-delimited JSON stream events from `go/internal/webui/turn_handlers.go`.

Core flow:

1. `handleTurnStream` creates `streamWriter`.
2. Backend emits `start`, then converts `tui.BubbleREPLStreamEvent` through `convertStreamEvent`.
3. `convertStreamEvent` maps typed TUI stream fields into web stream events:
   - `text`
   - `reasoning`
   - `status`
   - `finish`
   - `tool`
   - `ask`
   - `context`
   - `token_speed`
   - `compaction`
   - `workforce`
   - `provider`
   - `AutoByTaste_state_changed`
4. Terminal event is `done` or `error`, both carrying `result` and duration.

`streamWriter` already throttles flushes for high-frequency event types (`text`, `thinking`, `reasoning`, `context`, `token_speed`) while flushing structural events immediately.

### Flutter client event model

`RuntimeEvent` in `clients/flutter/tastecode_ui/lib/src/data/runtime_models_runtime.dart` already parses:

- envelope fields: `type`, `seq`, `eventId`, `turnId`, `workspaceId`, `sessionId`, `chatId`, `createdAt`;
- view invalidation fields: `view`, `viewVersion`, `assistantMessageId`, `derivedThroughEventId`;
- payload fields: `text`, `reasoning`, `status`, `error`, `finishReason`, `tool`, `ask`, `context`, `tokenSpeed`, `compaction`, `workforce`, `provider`, `uiErrors`, `uiCommand`, `result`, `turnSummary`.

`RuntimeTurnViewInvalidation` and `RuntimeTurnViewCache` in `runtime_turn_views.dart` already support fetching an assistant materialized view after `view.invalidated` events.

## Proposed architecture

Use a **two-lane streaming architecture**:

1. **Raw event lane**: append-only, strictly ordered, full-fidelity event stream.
2. **View lane**: materialized projections and invalidation events derived from raw events.

The UI should consume both lanes:

- raw lane for immediate incremental UX;
- view lane for stable, deduplicated, low-CPU final/near-final rendering.

```text
LLM provider / runtime
        |
        v
TUI BubbleREPLStreamEvent
        |
        v
Go webui convertStreamEvent
        |
        +--> live NDJSON/SSE response to Flutter
        |
        +--> append-only turn event store
                  |
                  v
             materializers
                  |
                  +--> assistant view
                  +--> tool timeline view
                  +--> metrics/context view
                  +--> workforce view
                  |
                  v
           view.invalidated events
                  |
                  v
            Flutter fetches / caches view
```

## Canonical event envelope

Every streamed event should have a stable envelope, even if the payload differs by type.

```json
{
  "type": "text",
  "eventId": "evt_...",
  "seq": 42,
  "workspaceId": "...",
  "sessionId": "...",
  "chatId": "...",
  "turnId": "...",
  "assistantMessageId": "...",
  "createdAt": "2026-07-21T12:34:56.789Z",
  "payloadVersion": 1,
  "text": "delta"
}
```

Rules:

- `eventId` is globally unique and immutable.
- `seq` is monotonic within a turn.
- `turnId` scopes replay and materialization.
- `assistantMessageId` ties deltas, reasoning, tools, and final view to a specific assistant response.
- every event is append-only; corrections happen with new events, not mutation.
- clients must tolerate missing optional fields during migration.

## Event taxonomy

### Lifecycle events

- `start`: turn accepted and stream opened.
- `queued`: turn is waiting on server-side turn lock.
- `status`: human-readable runtime status.
- `finish`: provider/runtime stop reason.
- `done`: terminal success; includes `result` and turn summary.
- `error`: terminal failure; includes `error`, optional partial `result`, and turn summary.
- `heartbeat`: optional keepalive if proxies require it.

### Model output events

- `text`: assistant visible text delta.
- `reasoning`: hidden/secondary reasoning delta where provider policy allows display/storage.
- `thinking`: alias/legacy type; normalize to `reasoning` or a typed part.
- `provider`: provider/model metadata.

### Tool events

Current stream type is `tool` with a `tool` object. Keep this as the compatibility envelope, but model tool state explicitly:

```json
{
  "type": "tool",
  "tool": {
    "id": "toolu_...",
    "name": "functions.bash",
    "input": "...",
    "output": "...",
    "running": false,
    "isError": false,
    "imagePaths": [],
    "imageUrls": []
  }
}
```

Recommended semantic states:

- `tool.started`: when `running=true` and no output yet;
- `tool.delta`: if output can be streamed progressively;
- `tool.completed`: when `running=false` and output exists;
- `tool.failed`: when `isError=true`.

For compatibility, these can initially be encoded as `type: "tool"` plus fields inside `tool`, while materializers derive the semantic state.

### Runtime metric events

- `context`: context window usage.
- `token_speed`: token throughput and latency timings.
- `compaction`: prompt/context compaction event.

### Coordination events

- `workforce`: team/agent status snapshots.
- `AutoByTaste_state_changed`: AutoByTaste workflow state.
- `ask`: interactive user prompt request.
- `ui_error_summary`: UI diagnostics summary.
- `ui_command`: command for right panel or other UI routing.

### View events

- `view.invalidated`: materialized view changed; client should fetch if version is newer.
- Future: `view.snapshot`: small projections can be inlined directly in stream.

## Append-only storage

Persist raw stream events before or while writing them to live clients.

Recommended table/record shape:

```text
turn_events
- event_id text primary key
- workspace_id text
- session_id text
- chat_id text
- turn_id text
- assistant_message_id text
- seq integer
- type text
- payload_json json/blob
- created_at timestamp
- received_at timestamp
```

Indexes:

- `(workspace_id, session_id, turn_id, seq)` for replay.
- `(chat_id, turn_id, seq)` for chat history replay.
- `(type, created_at)` for diagnostics.
- `(assistant_message_id, seq)` for assistant view derivation.

Invariants:

- no updates to raw event rows;
- `(turn_id, seq)` unique;
- terminal event (`done` or `error`) appears at most once;
- materializers can be re-run from raw events.

## Materialized views

Materialized views reduce Flutter CPU and avoid rebuilding markdown from thousands of deltas.

### Assistant view

Already represented by `RuntimeAssistantView`:

```json
{
  "viewVersion": 12,
  "derivedThroughEventId": "evt_...",
  "updatedAt": "...",
  "assistantMessageId": "...",
  "text": "full assistant answer",
  "typedParts": [
    { "type": "text", "text": "..." },
    { "type": "reasoning", "text": "..." }
  ],
  "finishReason": "stop"
}
```

Derivation:

- concatenate `text` deltas into visible text;
- preserve reasoning as separate typed part if allowed;
- include finish reason from `finish` or terminal result;
- set `derivedThroughEventId` to the newest raw event used;
- bump `viewVersion` monotonically.

### Tool timeline view

Recommended next view:

```json
{
  "viewVersion": 4,
  "tools": [
    {
      "id": "toolu_...",
      "name": "functions.bash",
      "state": "completed",
      "input": "...",
      "outputPreview": "...",
      "isError": false,
      "startedAt": "...",
      "completedAt": "..."
    }
  ]
}
```

This avoids expensive per-event tool aggregation in Flutter.

### Metrics view

Recommended projection for context/token speed:

```json
{
  "context": { "used": 1234, "max": 128000, "overLimit": false },
  "tokenSpeed": { "outputTokens": 600, "tokensPerSecond": 24.3 },
  "provider": { "name": "...", "model": "..." }
}
```

### Workforce view

Materialize the latest team/agent snapshot per chat/team/agent scope so Flutter can render live coordination without replaying all monitor events.

## View invalidation contract

A materializer emits:

```json
{
  "type": "view.invalidated",
  "workspaceId": "...",
  "sessionId": "...",
  "turnId": "...",
  "view": "assistant",
  "assistantMessageId": "...",
  "version": 12,
  "derivedThroughEventId": "evt_...",
  "updatedAt": "..."
}
```

Flutter behavior:

1. Parse `RuntimeTurnViewInvalidation`.
2. Drop if key incomplete or view unsupported.
3. Check cache: fetch only if `version` is newer than cached/requested.
4. Fetch via runtime API.
5. Apply only if returned `viewVersion` is newer than current cache.
6. Trigger a narrow UI update for the affected message/turn only.

This is already mostly implemented by `RuntimeTurnViewCache`.

## Live UI rendering policy

### During streaming

- Append `text` deltas to lightweight text buffer.
- Append tool events to tool timeline state keyed by tool ID.
- Throttle rebuilds on text/reasoning to animation-frame or 50-100 ms cadence.
- Render markdown incrementally only for visible viewport or only after enough idle time.
- Apply structural events (`tool`, `ask`, `error`, `done`, `view.invalidated`) immediately.

### After view invalidation

- Fetch assistant view and replace local accumulated text if the view is newer.
- Prefer materialized `typedParts` for final markdown rendering.
- Keep raw event replay available for debugging, not as the primary render path.

### On terminal event

- Flush pending local buffers.
- Apply final `result`.
- Fetch final assistant/tool/metrics views if invalidated version is newer.
- Mark turn complete.

## Ordering and idempotency

Client-side event application must be idempotent:

- ignore duplicate `eventId`;
- for ordered projections, apply only events with `seq` greater than last applied seq for the same turn;
- for state snapshots (`workforce`, `context`, `token_speed`), last-write-wins by `(seq, createdAt)`;
- for views, accept only higher `viewVersion`.

If a client reconnects:

1. query replay endpoint from last seen `seq` or `eventId`;
2. apply missed raw events;
3. fetch latest materialized views;
4. resume live stream.

## API endpoints

Recommended endpoints:

- `POST /api/turn/stream`: live turn submission stream; existing NDJSON contract.
- `GET /api/turns/{turnId}/events?afterSeq=N`: replay raw events.
- `GET /api/turns/{turnId}/views/assistant?assistantMessageId=...`: fetch assistant view.
- `GET /api/turns/{turnId}/views/tools`: fetch tool timeline view.
- `GET /api/turns/{turnId}/views/metrics`: fetch metrics view.
- `GET /api/workforce?...`: latest workforce view filtered by chat/team/agent.

## Backpressure and CPU controls

Backend:

- keep existing flush throttling for token-heavy events;
- batch materializer updates for `text`/`reasoning` deltas;
- emit `view.invalidated` at a bounded cadence during long streams, plus always at terminal event;
- persist raw events asynchronously only if durability guarantees are clear; otherwise write to store before live emit.

Flutter:

- coalesce text/reasoning deltas before `setState`;
- avoid full markdown parse on every token;
- keep per-turn caches outside widget build methods;
- fetch views once per version using `RuntimeTurnViewCache.shouldFetch`;
- use stable keys for message/tool widgets.

## Failure handling

- If raw persistence fails before emit: emit `error` and do not pretend durable replay exists.
- If materialization fails: live raw stream continues; emit diagnostic status or server log; retry materialization from raw events.
- If view fetch fails: keep live accumulated UI state and retry on next invalidation/terminal event.
- If terminal event is missing due to disconnect: replay endpoint should expose last persisted event and status.

## Migration plan

### Phase 1: Normalize envelope

- Ensure all Go `streamEvent` outputs include `eventId`, `seq`, `turnId`, `workspaceId`, `sessionId`, and `createdAt` where available.
- Keep legacy payload fields unchanged.
- Add tests for every event type parsed by Flutter `RuntimeEvent`.

### Phase 2: Raw event replay

- Persist every emitted event to append-only turn event store.
- Add replay endpoint by turn and `afterSeq`.
- Add UI/dev panel for raw event replay.

### Phase 3: Assistant materialized view

- Finalize assistant view endpoint contract.
- Emit `view.invalidated` during streaming at bounded cadence and at terminal event.
- Use Flutter `RuntimeTurnViewCache` as primary cache.

### Phase 4: Tool and metrics views

- Add tool timeline materializer.
- Add metrics/provider materializer.
- Move UI aggregation for these from widgets into data layer.

### Phase 5: Reconnect/resume

- Track last applied event per turn in Flutter.
- On reconnect, replay from last seq and fetch latest views.
- Deduplicate by event ID.

## Acceptance criteria

- Long LLM responses render without high CPU spikes in Flutter.
- Tool calls show running/completed/error states live and remain correct after replay.
- Refreshing the browser can reconstruct the turn from raw events and materialized views.
- Duplicate events do not duplicate text/tool output.
- `view.invalidated` causes at most one fetch per version per view key.
- Terminal `done`/`error` always leaves a stable final assistant view when raw events are available.
