# Badger-backed Durable LLM Turn Event Stream Design

Date: 2026-07-21

## Purpose

TasteCode currently streams assistant output and turn activity through live server/UI paths. That is useful for immediacy, but it makes exact replay, reconnect, audit, performance diagnosis, and long-term chat durability harder than they should be.

This design introduces a Badger-backed durable event stream for all LLM turn activity. Raw stream events become the primary source of truth. Materialized chat messages, tool states, metrics, and UI snapshots are derived views that can be rebuilt from the canonical stream.

## Goals

- Persist raw streaming data forever as durable chat history.
- Make raw events the canonical source of truth for assistant messages and turn activity.
- Store a unified stream for user input, assistant deltas, tool calls/results, lifecycle events, errors, heartbeats, model metadata, and performance timings.
- Optimize persistence and replay for BadgerDB/Badger-KV.
- Support JSON, CBOR/MessagePack, and Protobuf/FlatBuffers payload codecs.
- Allow multiple producers to append directly while preserving deterministic replay.
- Guarantee assistant content reconstruction by allowing only the authorized model-stream producer to emit assistant content deltas for a given assistant message.
- Maintain incremental materialized views in Badger for efficient UI reads.
- Notify UI clients with lightweight view invalidation/version events instead of token-by-token state pushes.
- Support hybrid reconnect: normal clients resume by materialized view version; debug/replay clients resume by raw event ID.

## Non-goals

- Replacing Badger with SQL as the primary turn-event store.
- Making Flutter reconstruct chat history directly from raw token events during normal operation.
- Designing a full-text search or analytics warehouse. External indexes may be added later, but they are derived from the Badger stream.
- Guaranteeing global distributed consensus ordering across machines. This design targets deterministic per-turn replay using producer-local sequencing and stable ordering rules.

## Recommended approach

Use a canonical Badger event log plus Badger materialized views and lightweight UI invalidations.

- `stream/v1/...` keys store raw immutable turn events forever.
- `view/v1/...` keys store deterministic projections derived from raw events.
- Producers append events directly to the canonical stream.
- A materializer incrementally updates derived views as events arrive.
- UI clients receive compact invalidation events and fetch updated view snapshots.
- Debug clients may inspect or replay raw events directly.

This keeps the event-sourcing model strong without forcing the Flutter UI to process high-volume raw token streams.

## Canonical Badger key layout

Each canonical event is stored as one Badger key/value pair:

```text
stream/v1/ws/{workspaceID}/session/{sessionID}/turn/{turnID}/event/{eventID}
```

The key is intentionally scoped by workspace, session, and turn so Badger iteration can replay a turn with a bounded prefix scan.

`eventID` must be lexicographically sortable and deterministic enough for stable replay. Since multiple producers may append directly, it should not be a simple server sequence. A suitable logical form is:

```text
{turnEpoch}-{logicalTime}-{producerPriority}-{producerID}-{producerSeq}-{randomSuffix}
```

The encoded representation may be binary for compactness, but ordering must remain equivalent. `producerSeq` is owned by the producer. `randomSuffix` prevents collisions when clocks or logical times collide.

## Event envelope

Every event has a normalized envelope. The payload codec is explicit so storage can evolve without changing replay semantics.

```json
{
  "schemaVersion": 1,
  "codec": "json",
  "eventID": "...",
  "workspaceID": "...",
  "sessionID": "...",
  "turnID": "...",
  "turnEpoch": 1,
  "producerID": "...",
  "producerType": "model_stream",
  "producerPriority": 20,
  "producerSeq": 17,
  "eventType": "assistant.content.delta",
  "createdAt": "2026-07-21T00:00:00Z",
  "observedAt": "2026-07-21T00:00:00Z",
  "causalParentEventID": "...",
  "assistantMessageID": "...",
  "nativeProvider": "anthropic",
  "nativePayloadCodec": "json",
  "contentHash": "...",
  "payload": {}
}
```

Required fields:

- `schemaVersion`
- `codec`
- `eventID`
- `workspaceID`
- `sessionID`
- `turnID`
- `producerID`
- `producerType`
- `producerSeq`
- `eventType`
- `createdAt`
- `payload`

Optional fields such as `causalParentEventID`, `assistantMessageID`, `nativeProvider`, and `contentHash` are included when relevant.

## Payload codecs

The stream supports multiple codecs:

- JSON for debugging, migrations, and manual inspection.
- CBOR or MessagePack for compact flexible storage.
- Protobuf or FlatBuffers for high-volume or strict-schema paths.

Replay code must decode every payload into a common internal event model before applying projection logic. Materialized views must not depend on provider-specific raw shapes unless the view explicitly exposes a debug/native section.

## Event families

Initial event families:

```text
turn.lifecycle.started
turn.lifecycle.completed
turn.lifecycle.failed
turn.lifecycle.cancelled

user.input.submitted

assistant.message.started
assistant.content.delta
assistant.content.part.started
assistant.content.part.completed
assistant.message.completed

tool.call.started
tool.call.delta
tool.call.completed
tool.call.failed

provider.native.delta
provider.usage.reported
provider.stop.reported

metric.timing
metric.token
metric.backpressure
heartbeat
error
```

The event taxonomy should remain additive. Removing or changing event semantics requires a schema-versioned migration path.

## Producer model

Multiple producers may append directly to a turn stream. Examples:

- Model stream producer.
- Tool runner producer.
- Lifecycle producer.
- Metrics producer.
- UI/session producer.
- Heartbeat producer.

Each producer owns its `producerSeq`. Appends are idempotent by `eventID` and by the tuple:

```text
workspaceID, sessionID, turnID, producerID, producerSeq
```

If a producer retries an append, it must write the same event for the same producer sequence or emit a new later correction/error event. It must not mutate an existing canonical event.

## Replay ordering

General turn replay uses deterministic ordering:

```text
turnEpoch
logicalTime or createdAt
producerPriority
producerID
producerSeq
eventID
```

This provides stable interleaving for lifecycle, tool, metrics, heartbeat, and provider events.

Assistant content replay is stricter. For a given `assistantMessageID`, only the authorized model-stream producer may emit `assistant.content.delta` events. Assistant text reconstruction uses:

```text
assistantMessageID
modelStreamProducerID
producerSeq
eventID
```

A second model stream must create a distinct `assistantMessageID` or `streamID`. Non-model producers may emit tool, lifecycle, metrics, and diagnostic events, but they may not contribute text deltas to an existing assistant message.

## Provider-native and normalized content

Replay supports both normalized typed parts and provider-native raw fragments.

Normalized content is used by the app/UI and may contain:

- Text.
- Markdown.
- Code.
- Tool-call placeholders.
- Citations.
- Attachment references.
- Image/audio references.
- Timing and metadata markers when useful.

Provider-native fragments are retained for audit/debug replay:

- Provider deltas.
- Native tool-call delta shapes.
- Stop reasons.
- Usage chunks.
- Provider-specific annotations.

Provider-native data may be embedded in content events or stored as paired `provider.native.delta` events linked by `causalParentEventID`. In both cases, materialized UI messages are derived from normalized event semantics, while audit/debug tools can inspect the native fragments.

## Materialized Badger views

Derived views live under `view/v1/...` and are rebuildable from `stream/v1/...`.

```text
view/v1/ws/{workspaceID}/session/{sessionID}/turn/{turnID}/state

view/v1/ws/{workspaceID}/session/{sessionID}/turn/{turnID}/assistant/{assistantMessageID}

view/v1/ws/{workspaceID}/session/{sessionID}/turn/{turnID}/tools/{toolCallID}

view/v1/ws/{workspaceID}/session/{sessionID}/turn/{turnID}/metrics

view/v1/ws/{workspaceID}/session/{sessionID}/index/recent_turns
```

Every view includes projection metadata:

```json
{
  "viewVersion": 42,
  "derivedThroughEventID": "...",
  "updatedAt": "2026-07-21T00:00:00Z",
  "state": {}
}
```

The invariant is:

```text
view = deterministic projection of stream
```

If a view is missing, corrupt, or behind, the system scans the canonical stream and rebuilds it.

## Materializer responsibilities

The materializer:

1. Observes newly appended canonical events.
2. Decodes each event envelope and payload.
3. Validates event authorization and sequence invariants.
4. Applies event-specific projection logic.
5. Writes updated `view/v1/...` values with incremented `viewVersion`.
6. Records `derivedThroughEventID` for crash recovery and consistency checks.
7. Emits lightweight invalidation events for subscribed clients.

The materializer should be deterministic and testable as a pure projection from an ordered event list to view values. Badger I/O and subscription delivery should be adapters around that projection.

## UI live update path

Normal UI clients do not receive every raw token event. The flow is:

1. Producer appends a raw event to `stream/v1/...`.
2. Materializer updates one or more `view/v1/...` keys.
3. Server emits a lightweight invalidation event.
4. Flutter fetches or accepts the current materialized view snapshot if its local version is stale.

Invalidation example:

```json
{
  "type": "view.invalidated",
  "workspaceID": "...",
  "sessionID": "...",
  "turnID": "...",
  "view": "assistant",
  "assistantMessageID": "...",
  "version": 42,
  "derivedThroughEventID": "...",
  "updatedAt": "2026-07-21T00:00:00Z"
}
```

This reduces Flutter rebuild pressure and prevents high-volume token streams from becoming high-volume widget state churn.

## Reconnect and resume

Reconnect uses a hybrid model.

### Normal app clients

Normal clients track last seen materialized view versions, for example:

```text
turn/{turnID}/state -> 12
turn/{turnID}/assistant/{assistantMessageID} -> 41
turn/{turnID}/tools/{toolCallID} -> 8
```

On reconnect the client sends its known view versions. The server returns invalidations or snapshots for views with newer versions. If the client has no version for a view, the server sends the current snapshot.

Missed invalidation events are harmless because the Badger view snapshot is authoritative for normal UI reads.

### Debug and replay clients

Debug clients may request raw stream access:

- Events after a raw `eventID`.
- All events for a turn.
- All events for an assistant message.
- A replay-derived assistant message.
- A comparison between the current materialized view and a fresh replay result.

This keeps exact audit/replay available without making it the default Flutter path.

## Error handling and recovery

### Duplicate append

Duplicate appends are idempotent by `eventID` and producer sequence tuple. If the existing event differs from the retried event, the system preserves the existing canonical event and emits an error/correction event.

### Producer out of order

The materializer detects producer sequence gaps. Depending on event type, it may buffer briefly, project non-dependent events, or mark the view as waiting for missing producer events. Assistant content deltas should be projected only when their model-stream order is unambiguous.

### Materializer crash

On restart, the materializer resumes from the last `derivedThroughEventID` in each affected view. If this metadata is absent or inconsistent, the view is rebuilt from the stream prefix.

### Corrupt or missing view

Views are disposable derived state. Delete and rebuild from `stream/v1/...`.

### Codec decode failure

The canonical event bytes are retained. The materializer emits or records `error.decode_failed` metadata and skips unsafe projection for that event until a decoder or migration is available.

### Unauthorized assistant delta

If a non-authorized producer emits `assistant.content.delta` for an existing assistant message, the event is not projected into assistant content. The system records a validation error event or diagnostic view entry so the raw audit trail remains intact.

### Client missed invalidation

The client compares stored view versions on reconnect and fetches current snapshots. No raw stream replay is required for normal UI recovery.

### Badger compaction

Badger compaction must not delete canonical `stream/v1/...` keys. Raw events are retained forever unless a future explicit export/archive design supersedes local retention without violating durable history semantics.

## Migration strategy

Introduce the system incrementally:

1. Define event envelope types, key builders, and codec interfaces.
2. Persist raw model-stream assistant deltas for new turns while keeping existing live UI behavior.
3. Add materialized assistant-message views derived from the raw stream.
4. Switch live UI to invalidation/version updates for assistant messages.
5. Add tool, lifecycle, metrics, heartbeat, and provider-native events.
6. Add reconnect by view version.
7. Add debug/replay APIs and view rebuild tooling.
8. Backfill or bridge existing chat-history formats where practical.

Existing chat/session history should be treated as legacy materialized data unless raw events are available. New turns should use raw events as the source of truth.

## Testing strategy

Test coverage should include:

- Badger key ordering and prefix scan tests.
- Event envelope encode/decode tests.
- JSON, CBOR/MessagePack, Protobuf/FlatBuffers round-trip tests.
- Multi-producer deterministic replay tests.
- Assistant content reconstruction tests.
- Unauthorized assistant-delta rejection tests.
- Materializer projection tests from stream fixtures to expected views.
- Crash/resume tests using `derivedThroughEventID`.
- View rebuild tests after deleting `view/v1/...` keys.
- Reconnect tests using stale and missing view versions.
- Flutter/server integration tests proving token storms become bounded invalidation/view-fetch updates.
- Migration tests for legacy history compatibility.

## Operational notes

- Raw stream keys are append-only canonical data.
- Materialized view keys are derived and rebuildable.
- Schema changes must be additive or explicitly versioned.
- Debug tooling should expose both normalized replay and provider-native fragments.
- Production UI code should prefer materialized views over raw event replay.
- Performance tuning should focus on batching materializer writes and coalescing invalidations without weakening raw-event durability.

## Open implementation decisions

The following are implementation choices, not unresolved requirements:

- Exact binary encoding of sortable `eventID`.
- Default production codec for high-volume events.
- Whether provider-native fragments are embedded in normalized events, paired as separate events, or both depending on provider.
- Coalescing interval for UI invalidations.
- Whether to maintain optional external search/analytics indexes after the Badger design is stable.

These choices can be finalized during implementation planning without changing the approved architecture.
