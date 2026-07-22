# Complete Plan: Durable LLM Turn Streaming, Materialized Views, and CPU-Safe Flutter UI

## Objective

Build a complete streaming architecture for all LLM response data so TasteCode can:

1. Persist every turn event durably and replayably.
2. Materialize stable views for assistant text, turn state, tools, metrics, and workforce/team progress.
3. Stream only small invalidation/delta signals to the Flutter client.
4. Let Flutter fetch/project compact views instead of rebuilding from every raw token/tool/workforce event.
5. Keep long-running turns responsive with bounded CPU, memory, layout, markdown, and scrolling cost.
6. Preserve debug/audit capability through raw event replay.

The target end-state is:

```text
Runtime producers
  -> durable canonical turn events
  -> server-side materialized views
  -> SSE invalidations / low-volume deltas
  -> Flutter view cache + scoped notifiers
  -> visible widgets only
```

Raw event streams remain available for debugging/replay, but normal UI rendering should prefer materialized views.

---

## Current State Snapshot

### Implemented / in progress

Backend:

- `go/internal/turnstream/events.go`
  - Defines versioned canonical event envelope with workspace/session/turn IDs, producer IDs, ordering fields, event type, payload, assistant/tool IDs.
- `go/internal/turnstream/store.go`
  - Persists events and views in Badger-backed `kvstore`.
  - Supports:
    - `Append(event)`
    - `ListTurnEvents(workspaceID, sessionID, turnID)`
    - `SaveTurnViews(views)`
    - `GetAssistantView(...)`
    - `GetTurnStateView(...)`
- `go/internal/turnstream/materializer.go`
  - Materializes basic turn state and assistant text from `assistant.content.delta`.
  - Emits `view.invalidated` invalidation records.
- `go/internal/turnstream/views.go`
  - Defines `TurnStateView`, `AssistantView`, `ToolView`, `MetricsView`, `ViewInvalidation`.
- `go/internal/webui/turn_event_views_handlers.go`
  - Exposes:
    - `GET /api/turn/views/assistant`
    - `GET /api/turn/views/state`
    - `GET /api/turn/raw-events`
- Route registration exists in `go/internal/webui/routes.go`.

Flutter:

- `RuntimeEvent` has metadata getters for view invalidation fields.
- `RuntimeAssistantView` / `RuntimeTypedPart` DTOs exist in `runtime_turn_views.dart`.
- `RuntimeTurnApiClient.fetchTurnAssistantView(...)` exists.
- HTTP implementation calls `/api/turn/views/assistant`.
- gRPC client delegates the view fetch to HTTP when `httpBaseUrl` is available.
- DTO tests cover invalidation and assistant view parsing.

### Current gaps

Backend:

- Materializer only handles basic assistant text and turn state.
- Tool, metrics, reasoning, finish reason, typed parts, ask/input, errors, and workforce are not fully materialized.
- View invalidation is not yet the primary Flutter update path.
- No server-side coalescing policy for invalidation volume beyond current stream flushing.
- Raw event list endpoint has no pagination/cursor/limit contract.
- No explicit schema/version compatibility tests across all event/view types.

Flutter:

- Hot path still mutates `ChatConversation` for many event types.
- `view.invalidated` is parsed but not yet used as the primary render update path.
- Materialized assistant view fetch is not yet wired into active turn rendering.
- Workforce updates still use large object replacement/fingerprints in places.
- Broad `_setHomeState`, `_notifyActiveConversationChanged`, summary notification, and scroll calls remain in hot paths.
- Markdown and long transcript rendering are still risk areas.

---

## Core Architecture

### Data planes

Separate the system into four planes:

```text
1. Canonical event plane
   Durable append-only events. Complete, replayable, not optimized for UI.

2. Materialized view plane
   Server-derived compact state snapshots. Optimized for reads/UI.

3. Invalidation/delta plane
   Low-volume notifications that a view changed. Optimized for live sync.

4. Flutter projection plane
   Client-side caches/selectors/notifiers. Optimized for visible widgets.
```

### Server-side ownership

The backend owns:

- canonical ordering
- producer authorization
- payload validation
- materialization correctness
- persistent replay
- view versions
- invalidation causality

### Flutter-side ownership

The Flutter client owns:

- visibility-aware fetching
- small local view caches
- coalescing fetch requests
- selector-based UI projection
- markdown/rendering policy
- scroll policy
- CPU/backpressure adaptation

---

## Event Contract

### Canonical event envelope

Every event must include:

```text
schemaVersion
codec
eventID
workspaceID
sessionID
turnID
producerID
producerType
producerSeq
eventType
createdAt
payload
```

Optional routing/association fields:

```text
turnEpoch
producerPriority
observedAt
causalParentEventID
assistantMessageID
toolCallID
nativeProvider
nativePayloadCodec
contentHash
```

### Ordering rule

Events sort by `eventID`, which encodes:

```text
turnEpoch
logical time
producer priority
producer ID
producer sequence
random suffix
```

Acceptance:

- Materialization must be deterministic when given events sorted by key/eventID.
- Re-materializing from raw events must produce the same view versions and final view content.

### Event type coverage

Use these groups as the stable top-level taxonomy:

#### Turn lifecycle

```text
turn.lifecycle.started
turn.lifecycle.completed
turn.lifecycle.failed
turn.lifecycle.cancelled
heartbeat
error
```

#### User/input

```text
user.input.submitted
user.input.ask.requested      # add if needed
user.input.ask.answered       # add if needed
```

#### Assistant output

```text
assistant.message.started
assistant.content.part.started
assistant.content.delta
assistant.content.part.completed
assistant.message.completed
provider.native.delta
provider.stop.reported
provider.usage.reported
```

#### Tool calls

```text
tool.call.started
tool.call.delta
tool.call.completed
tool.call.failed
```

#### Metrics/backpressure

```text
metric.timing
metric.token
metric.backpressure
```

#### Workforce/team activity

Recommended additions:

```text
workforce.team.started
workforce.team.updated
workforce.team.completed
workforce.team.failed
workforce.agent.started
workforce.agent.updated
workforce.agent.completed
workforce.agent.failed
workforce.lane.event
workforce.snapshot.materialized
```

---

## Materialized Views

### Existing views

```go
TurnStateView
AssistantView
ToolView
MetricsView
```

### Required complete view set

#### 1. TurnStateView

Purpose: one compact turn lifecycle/status record.

Fields:

```text
viewVersion
derivedThroughEventID
updatedAt
workspaceID
sessionID
turnID
status                 # queued/running/waiting/completed/failed/cancelled
startedAt
completedAt
error
waitingForInput
activeAssistantMessageID
activeToolCallIDs
activeWorkforceTeamIDs
```

#### 2. AssistantView

Purpose: current assistant answer snapshot.

Fields:

```text
viewVersion
derivedThroughEventID
updatedAt
assistantMessageID
status                 # started/streaming/completed/failed/cancelled
text
reasoningText
typedParts             # markdown/reasoning/code/tool-reference/native parts
finishReason
usage
model/provider metadata if available
```

Rules:

- Only authorized model stream producer may write `assistant.content.delta`.
- `assistant.message.completed` sets final status and finish reason.
- Typed parts should avoid duplicating huge strings repeatedly once part indexing exists.

#### 3. ToolView

Purpose: compact current state for one tool call.

Fields:

```text
viewVersion
derivedThroughEventID
updatedAt
toolCallID
name
status                 # started/running/completed/failed
inputPreview
inputRef               # optional future blob/ref for large input
outputPreview
outputRef              # optional future blob/ref for large output
isError
startedAt
completedAt
```

Rules:

- Tool deltas append to output buffer or update status.
- Large input/output should be truncated in the view and retrievable from raw/blob detail.

#### 4. MetricsView

Purpose: compact performance and token telemetry.

Fields:

```text
viewVersion
derivedThroughEventID
updatedAt
outputTokens
inputTokens
tokensPerSecond
timeToFirstTokenMs
durationMs
backpressureLevel
serverQueueDepth
```

#### 5. WorkforceView

Purpose: compact workforce state for the turn/team without carrying huge detail payloads.

Fields:

```text
viewVersion
derivedThroughEventID
updatedAt
workspaceID
sessionID
turnID
teams[]:
  teamID
  status
  summary
  activeAgentCount
  completedAgentCount
  failedAgentCount
  agentIDs[]
agentsByID:
  agentID
  teamID
  name
  responsibility
  status
  activity
  resultSummary
  error
  blocker
  eventCount
  detailRevision
```

Not included by default:

- full agent conversation
- full result detail
- full lane events
- large logs

Expose those via detail endpoints with pagination.

#### 6. ConversationTurnIndexView

Purpose: list a chat/session’s turns and latest view versions.

Fields:

```text
workspaceID
sessionID
turns[]:
  turnID
  status
  startedAt
  updatedAt
  assistantMessageID
  assistantViewVersion
  turnStateViewVersion
  workforceViewVersion
```

Use for hydration, tab restoration, and history repair.

---

## Invalidation Contract

### Invalidation event

Current shape:

```json
{
  "type": "view.invalidated",
  "workspaceID": "...",
  "sessionID": "...",
  "turnID": "...",
  "view": "assistant",
  "assistantMessageID": "assistant",
  "toolCallID": "...",
  "version": 12,
  "derivedThroughEventID": "...",
  "updatedAt": "..."
}
```

### Required normalization

Support both server `ID` suffix and Flutter camel aliases for compatibility, but standardize new server JSON on existing Go tags for now:

```text
workspaceID
sessionID
turnID
assistantMessageID
toolCallID
derivedThroughEventID
```

Flutter DTOs should keep accepting:

```text
workspaceID / workspaceId / workspace_id
turnID / turnId / turn_id
assistantMessageID / assistantMessageId / assistant_message_id
```

### View names

Use these stable names:

```text
turn.state
assistant
tool
metrics
workforce
conversation.turn_index
```

### Client behavior on invalidation

Flutter should not apply most invalidation events directly to visible chat text. Instead:

1. Record latest invalidated version per `(workspaceID, sessionID, turnID, view, entityID)`.
2. Coalesce fetches for visible views.
3. Fetch materialized view if:
   - view is visible, or
   - terminal/user-blocking, or
   - needed for summary, or
   - local cache is stale beyond threshold.
4. Drop older invalidations if a newer version is already queued/fetched.
5. Terminal invalidations flush immediately.

---

## Backend Implementation Roadmap

### Phase B1 — Harden existing turnstream store and materializer

Files:

- `go/internal/turnstream/events.go`
- `go/internal/turnstream/materializer.go`
- `go/internal/turnstream/store.go`
- `go/internal/turnstream/views.go`
- `go/internal/turnstream/*_test.go`

Tasks:

1. Ensure `ListTurnEvents` returns deterministic sorted order.
2. Add pagination parameters to raw events API:
   - `afterEventId`
   - `limit`
   - `eventType`
   - `producerType`
3. Add explicit `SaveTurnViews` tests for assistant, turn, tool, metrics.
4. Add schema-version constants for view types.
5. Add golden tests for materializing event sequences into views.
6. Add corruption handling tests for bad persisted event/view JSON.
7. Ensure all persistence errors include namespace/key context.

Acceptance:

- `go test ./internal/turnstream ./internal/webui` passes.
- Replaying raw events after restart returns the same final assistant view.
- Invalid event payloads do not crash materialization; they create projection errors.

### Phase B2 — Complete assistant materialization

Tasks:

1. Handle:
   - `assistant.message.started`
   - `assistant.content.part.started`
   - `assistant.content.delta`
   - `assistant.content.part.completed`
   - `assistant.message.completed`
   - `provider.stop.reported`
   - `provider.usage.reported`
2. Add payload structs for each assistant event.
3. Track:
   - text
   - reasoning
   - part boundaries
   - status
   - finish reason
   - usage
4. Emit assistant invalidation only when visible assistant fields changed.
5. Coalesce repeated assistant invalidations if generated inside one stream flush window.

Acceptance:

- Streaming deltas produce growing assistant view.
- Completion event marks assistant complete and sets finish reason.
- Usage event updates metrics/assistant usage without duplicating text.
- Unauthorized assistant producer cannot modify assistant text.

### Phase B3 — Complete tool materialization

Tasks:

1. Decode tool payloads:
   - started: name/input
   - delta: output chunk or status
   - completed: output/final status
   - failed: error output/status
2. Save one `ToolView` per `toolCallID`.
3. Add endpoint:
   - `GET /api/turn/views/tool?workspaceId=&sessionId=&turnId=&toolCallId=`
4. Add list endpoint for tools in a turn:
   - `GET /api/turn/views/tools?...`
5. Truncate previews at configured byte/character thresholds.
6. Keep raw full output recoverable through raw event replay or future blob refs.

Acceptance:

- Tool card UI can be rebuilt from tool views alone.
- Large tool output does not create huge default view payloads.

### Phase B4 — Metrics and backpressure views

Tasks:

1. Decode timing/token/backpressure metric payloads.
2. Update `MetricsView`.
3. Add endpoint:
   - `GET /api/turn/views/metrics?...`
4. Emit `metrics` invalidations at low priority and low frequency.
5. Include server-side queue depth and materializer flush duration when available.

Acceptance:

- Token speed/TTFT/duration can be displayed without mutating assistant messages.
- Metrics invalidations do not arrive per token.

### Phase B5 — Workforce materialized views

Tasks:

1. Define workforce turnstream event payloads.
2. Normalize teams/agents in `WorkforceView`.
3. Save compact workforce summary view.
4. Add detail endpoints:
   - `GET /api/turn/views/workforce`
   - `GET /api/turn/views/workforce/agent-detail?agentId=&after=&limit=`
   - `GET /api/turn/views/workforce/lane-events?agentId=&after=&limit=`
5. Emit workforce invalidations at 500–2000ms cadence depending on active/terminal state.
6. Make existing workforce SSE able to publish invalidations or transition gradually.

Acceptance:

- Workforce panel can render summary from compact view.
- Expanded agent details fetch lazily and page results.
- Long-running team updates no longer require replacing huge `RuntimeWorkforce` objects in Flutter.

### Phase B6 — Conversation turn index and hydration repair

Tasks:

1. Persist per-session turn index view.
2. Add endpoint:
   - `GET /api/turn/views/index?workspaceId=&sessionId=`
3. Update index when turn starts/completes/fails/cancels.
4. Use index to recover active turns after tab/background/runtime restart.
5. Add repair command/test that rebuilds views from raw event logs.

Acceptance:

- Flutter can hydrate chat history using turn index + view fetches.
- Runtime restart does not lose ability to display latest turn output.

### Phase B7 — Server coalescing and backpressure

Tasks:

1. Add per-turn invalidation aggregator.
2. Flush policy:
   - terminal: immediate
   - active assistant visible potential: 50–200ms server side
   - workforce: 500–2000ms
   - metrics: 1000ms
3. Bound in-memory invalidation queues.
4. Emit `metric.backpressure` when queues grow.
5. Add observability counters:
   - raw events appended
   - views materialized
   - invalidations emitted
   - invalidations coalesced
   - materialization errors
   - Badger write/read latency

Acceptance:

- High token rate does not imply high invalidation event rate.
- Terminal status still reaches UI immediately.

---

## Flutter Implementation Roadmap

### Phase F1 — View cache and invalidation registry

New files recommended:

```text
clients/flutter/tastecode_ui/lib/src/data/runtime_turn_view_cache.dart
clients/flutter/tastecode_ui/lib/src/data/runtime_turn_invalidation.dart
```

Core types:

```dart
class RuntimeTurnViewKey {
  final String workspaceId;
  final String sessionId;
  final String turnId;
  final String view;
  final String entityId; // assistantMessageId/toolCallId/etc.
}

class RuntimeTurnViewCache {
  RuntimeAssistantView? assistant(RuntimeTurnViewKey key);
  void putAssistant(RuntimeTurnViewKey key, RuntimeAssistantView view);
  bool isStale(RuntimeTurnViewKey key, int invalidatedVersion);
}

class RuntimeTurnInvalidationRegistry {
  void record(RuntimeEvent event);
  List<RuntimeTurnViewKey> drainVisibleFetches(...);
}
```

Tasks:

1. Parse invalidation events into typed model.
2. Keep latest invalidation version per view key.
3. Coalesce duplicate/older invalidations.
4. Add fetch-in-flight de-dupe.
5. Add stale/failure retry policy.

Acceptance:

- Multiple invalidations for assistant versions 10, 11, 12 result in at most one fetch for version 12.
- Invalidation for inactive chat updates summary only, not active message UI.

### Phase F2 — Wire assistant view fetch into active turn path

Files:

- `taste_code_home_turn_events.dart`
- `taste_code_home_turn_stream.dart`
- `runtime_turn_views.dart`
- new cache files

Tasks:

1. In `_applyEventToChat`, route `view.invalidated` before legacy event handling.
2. If `event.view == 'assistant'`:
   - record invalidation
   - if chat is active and assistant message is visible, schedule coalesced fetch
   - if inactive, update summary at low cadence only
3. Apply fetched `RuntimeAssistantView` to active assistant message:
   - replace text if version newer
   - set finish reason/status
   - update typed parts metadata
4. Keep legacy `text` event path as fallback for older runtimes.
5. Avoid appending duplicate text when both legacy text events and materialized view invalidations exist.

Acceptance:

- Active chat text updates from assistant view snapshots.
- Duplicate text is not appended.
- Older runtime without view endpoints still streams as today.

### Phase F3 — Scoped notifiers for active turn and message list

New or refactored types:

```dart
class ActiveTurnViewModel { ... }
class MessageListViewModel { ... }
class UiNotificationHub { ... }
```

Tasks:

1. Introduce `ValueNotifier<ActiveTurnViewModel>` for active streaming assistant.
2. Introduce `ValueNotifier<MessageListViewModel>` for message list structure.
3. Replace hot-path `_setHomeState` for text updates with notifier updates.
4. Keep `_setHomeState` for structural UI changes only:
   - new chat
   - chat switch
   - panel open/close
   - settings changes
5. Move elapsed timer to tiny notifier/widget.

Acceptance:

- Streaming text update does not rebuild the whole home screen.
- Elapsed timer does not trigger full home rebuilds.

### Phase F4 — Tool and metrics view integration

Tasks:

1. Add DTOs:
   - `RuntimeToolView`
   - `RuntimeMetricsView`
2. Add API methods:
   - `fetchTurnToolView`
   - `fetchTurnToolViews`
   - `fetchTurnMetricsView`
3. Route invalidations:
   - `tool` invalidation updates only affected tool card/cache.
   - `metrics` invalidation updates only metrics widget.
4. Keep legacy `RuntimeTool` event conversion as fallback.

Acceptance:

- Running tool card can update without rebuilding whole assistant message.
- Token speed/TTFT widgets update at low rate.

### Phase F5 — Workforce view integration

Tasks:

1. Add compact DTOs for workforce summary view.
2. Add API methods:
   - `fetchTurnWorkforceView`
   - `fetchWorkforceAgentDetail`
   - `fetchWorkforceLaneEvents`
3. Add `WorkforceStateStore` normalized by team/agent IDs.
4. Update right panel to subscribe to visible team/agent selectors.
5. Fetch agent details only when row expanded and visible.
6. Stop applying full workforce snapshots on every SSE message once view path is available.
7. Make snapshot polling fallback-only.

Acceptance:

- Workforce-heavy task does not saturate CPU with panel open.
- Panel closed means workforce details are stored/fetched minimally.
- Expanded one agent does not render/fetch all agents.

### Phase F6 — Rendering scalability

Tasks:

1. Conversation message list uses `ListView.builder`/slivers for visible range.
2. Tool lists use builders, collapsed by default for large output.
3. Workforce agents/lane events use builders and recent-N pagination.
4. Add `RepaintBoundary` around expensive cards.
5. Add markdown render cache:
   - active streaming: plain/lightweight text
   - completed: full markdown parse once per content revision
6. Add stable keys so updating one view does not rebuild all messages.

Acceptance:

- Long transcript length does not linearly increase per-token update CPU.
- Full markdown parse does not run on every token/view invalidation.

### Phase F7 — Scroll coordinator

Tasks:

1. Add central scroll coordinator.
2. Only auto-scroll if user is near bottom.
3. At most one scroll request per frame or coalesced text flush.
4. No scroll for hidden/inactive chat updates.
5. No scroll for workforce-only invalidations.

Acceptance:

- Streaming remains smooth at bottom.
- User scrolling up is respected.
- Workforce updates do not trigger message-list layout jumps.

### Phase F8 — Adaptive client backpressure

Tasks:

1. Add UI pressure monitor inputs:
   - pending invalidation count
   - fetch latency
   - frame/build duration where available
   - markdown parse duration
   - visible message/tool/agent counts
2. Adjust flush/fetch cadence:
   - normal assistant: 100–200ms
   - pressured assistant: 250–500ms
   - workforce hidden: 2–5s
   - metrics: 1–2s
3. Drop/summarize low-priority intermediate updates.
4. Show subtle status when updates are throttled.

Acceptance:

- UI remains interactive under high token/workforce event rate.
- Terminal/user-blocking events bypass throttling.

---

## Migration Strategy

### Compatibility mode

For at least one release, Flutter should support both:

1. Legacy event application:
   - `text`
   - `reasoning`
   - `tool`
   - `workforce`
   - `done/error`
2. New view invalidation path:
   - `view.invalidated` + fetch materialized views

Selection:

```text
If runtime emits view.invalidated and view endpoint succeeds:
  prefer view path for that turn/view.
Else:
  use legacy event mutation path.
```

### Duplicate prevention

Risk: both legacy `text` events and assistant view fetches can update the same assistant.

Mitigation:

- Track per-turn render source:

```dart
enum TurnRenderSource { unknown, legacyEvents, materializedViews }
```

Rules:

- Before first view fetch succeeds: legacy text may append.
- After assistant view succeeds: replace assistant text from view and mark source `materializedViews`.
- While source is `materializedViews`: ignore legacy text for visible assistant text, but keep it for diagnostics if needed.
- On view endpoint failure/staleness timeout: allow fallback to legacy events.

### Rollout flags

Add runtime/client flags:

```text
TASTECODE_TURN_VIEWS_ENABLED=true
TASTECODE_TURN_VIEW_FETCH_ENABLED=true
TASTECODE_TURN_VIEW_WORKFORCE_ENABLED=false initially
TASTECODE_LEGACY_STREAM_FALLBACK=true
```

---

## Testing Plan

### Backend unit tests

Packages:

```bash
go test ./internal/turnstream
```

Test groups:

1. Event validation.
2. Event key ordering.
3. Store append/list determinism.
4. Assistant materialization.
5. Tool materialization.
6. Metrics materialization.
7. Workforce materialization.
8. Projection error handling.
9. View save/get round trip.
10. Re-materialization golden tests.

### Backend handler tests

Packages:

```bash
go test ./internal/webui
```

Test groups:

1. Assistant view endpoint success/not found/unavailable.
2. Turn state endpoint success/not found/unavailable.
3. Tool/metrics/workforce endpoints once added.
4. Raw events pagination.
5. Auth behavior follows existing API conventions.
6. JSON field shape compatibility.

### Flutter model/API tests

File:

```text
clients/flutter/tastecode_ui/test/runtime_models_test.dart
```

Test groups:

1. DTO parsing for all view types.
2. Invalidation parsing with ID/camel/snake variants.
3. View cache de-dupe and stale checks.
4. Fetch-in-flight de-dupe.
5. Legacy fallback source switching.
6. No duplicate assistant text after view path activates.

### Flutter widget/performance tests

Add targeted tests for:

1. Active assistant notifier updates only active message widget.
2. Workforce hidden updates do not rebuild workforce detail widgets.
3. Long markdown active stream uses lightweight renderer.
4. Completed markdown uses cache.
5. Scroll coordinator coalesces repeated requests.

### Integration tests

Scenario scripts:

1. Long assistant-only stream, 10k+ chunks.
2. Tool-heavy turn with large outputs.
3. Workforce-heavy turn with many agents/lane events.
4. Browser tab hidden then visible.
5. Runtime restart then hydrate active/recent turn.
6. Bad/corrupt event payload in middle of stream.
7. Network disconnect/reconnect while turn runs.

Metrics to record:

```text
UI frame/build count
assistant fetch count
invalidations received
invalidations coalesced
full setState count in hot path
markdown parse count/time
scroll requests/performed
workforce projections/rendered agent rows
memory growth over time
```

---

## Acceptance Criteria

### Correctness

- Final assistant answer displayed in Flutter equals materialized backend assistant view.
- Raw event replay rebuilds the same final views.
- Tool status/output display matches tool views.
- Turn terminal state is never delayed beyond immediate flush policy.
- Runtime restart does not lose completed turn view state.

### Performance

For a long-running active assistant stream:

- UI update cadence is bounded to configured flush rate, not raw token rate.
- No broad home `setState` per token/view invalidation.
- Markdown is not fully reparsed for every streaming update.
- Scroll requests are coalesced.

For workforce-heavy turns:

- Hidden workforce panel does minimal work.
- Open workforce panel updates compact summaries at bounded cadence.
- Expanded detail work is limited to visible expanded agents.
- Snapshot polling is off while SSE/invalidation stream is healthy.

### Compatibility

- Older runtime servers still work via legacy event path.
- New runtime servers can use materialized views without duplicate text.
- JSON parsing tolerates existing Go `ID` suffix fields and client camel/snake variants.

---

## Implementation Order

Recommended order for safest incremental delivery:

1. Backend raw-event/view hardening and tests.
2. Flutter view cache/invalidation registry.
3. Assistant view path for active chat only.
4. Duplicate prevention and legacy fallback.
5. Scoped active-turn notifier.
6. Tool/metrics materialization and UI integration.
7. Workforce compact view and lazy detail path.
8. Rendering virtualization/markdown cache/scroll coordinator.
9. Adaptive backpressure and diagnostics.
10. Migration cleanup after compatibility window.

---

## Immediate Next Build Tasks

### Task 1 — Backend deterministic raw event listing

- Ensure turnstream `ListTurnEvents` returns sorted events.
- Add test with out-of-order writes if key ordering does not already guarantee order.

### Task 2 — Flutter invalidation model/cache

- Add `RuntimeTurnViewInvalidation` typed DTO.
- Add `RuntimeTurnViewKey`.
- Add cache/registry unit tests.

### Task 3 — Active assistant fetch-on-invalidation

- In `_applyEventToChat`, detect `view.invalidated` for `assistant`.
- Schedule coalesced `fetchTurnAssistantView` for active visible chat.
- Apply fetched view by replacing active assistant text if version is newer.
- Mark render source as `materializedViews` to avoid duplicate legacy appends.

### Task 4 — Quick CPU guardrails while view path matures

- Increase active workforce flush delay to 750–1000ms.
- Avoid `_syncWorkforceSubscriptions()` unless scope set changed.
- Avoid scroll for workforce-only updates.
- Stop snapshot polling while SSE healthy.
- Move elapsed timer off full `_setHomeState`.

---

## Risks and Mitigations

### Risk: view endpoint fetch rate becomes too high

Mitigation:

- Client coalesces by key/version.
- Server coalesces invalidations.
- Add fetch-in-flight de-dupe and max fetch cadence.

### Risk: duplicate assistant text during migration

Mitigation:

- Per-turn render source state.
- View application replaces text, not appends.
- Ignore legacy text after successful view activation.

### Risk: materialized view payloads become too large

Mitigation:

- Tool/workforce previews only.
- Detail endpoints with pagination.
- Blob/ref strategy for large payloads later.

### Risk: broad Flutter state still rebuilds too much

Mitigation:

- Instrument full `_setHomeState` calls in hot paths.
- Move active text/workforce/metrics to scoped notifiers.
- Widget tests assert limited rebuild surfaces.

### Risk: schema drift between Go and Dart

Mitigation:

- Golden JSON fixtures shared in tests.
- Dart DTO accepts compatibility aliases.
- Explicit schema/view versions.

---

## Definition of Done

This architecture is complete when:

1. All major LLM turn data types have canonical events and materialized views.
2. Flutter renders active assistant/tool/metrics/workforce from views when available.
3. Legacy event path remains only as compatibility fallback.
4. Long-running assistant and workforce tasks remain responsive with bounded update cadence.
5. Raw event replay can rebuild views for debugging/repair.
6. Automated tests cover materialization, API endpoints, DTO parsing, cache behavior, duplicate prevention, and CPU-safe UI update boundaries.
