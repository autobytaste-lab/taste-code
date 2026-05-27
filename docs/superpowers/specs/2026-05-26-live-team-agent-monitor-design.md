# Live Team Agent Monitor Design

## Goal

Build a live team/agent monitor in `tastecode_ui` that shows real-time workforce activity while TasteCode teams and child agents run.

The monitor should show active teams, team status, agent/lane status, current agent activity, recent events, tool activity, failures/retries, completion summaries, and connection state. The UI should update automatically without requiring manual refresh.

## Recommendation

Use a hybrid architecture:

1. RPC snapshot endpoints for authoritative state.
2. WebSocket live event stream for fast incremental updates.
3. Backend event broker to publish team/agent status changes.
4. Flutter reducer/controller to apply events to local UI state.
5. Reconnect + resync behavior so dropped connections do not corrupt UI state.

The source of truth remains backend runtime/team status state and ledger data. WebSocket events are live hints and patches.

## MVP Scope

The MVP supports initial load of active/recent teams through RPC, live updates through WebSocket, team cards, agent/lane cards, status badges, current activity text, recent activity list, reconnect state, and fallback resync through RPC.

Non-goals for MVP: interactive team control, pause/resume/cancel, bidirectional agent messaging, diff preview, persisted historical timeline UI, notifications, complex filtering, and full raw child-agent token streaming.

## Event Architecture

All live monitor events use one JSON envelope:

```json
{
  "id": "evt_000001",
  "sequence": 123,
  "type": "agent.status_changed",
  "team_id": "team_abc",
  "agent_id": "agent_01",
  "lane_id": "lane_01",
  "timestamp": "2026-05-26T12:00:00Z",
  "payload": {
    "status": "running",
    "activity": "Searching codebase"
  }
}
```

Required semantics:

- `id`: unique event ID.
- `sequence`: monotonic cursor for reconnect/replay.
- `type`: event type.
- `team_id`: target team.
- `agent_id`: optional target agent.
- `lane_id`: optional target lane.
- `timestamp`: display ordering.
- `payload`: event-specific data.

## MVP Event Types

Team events:

- `team.created`
- `team.started`
- `team.status_changed`
- `team.completed`
- `team.failed`
- `team.cancelled`
- `team.summary_updated`

Agent events:

- `agent.created`
- `agent.started`
- `agent.status_changed`
- `agent.activity_changed`
- `agent.tool_started`
- `agent.tool_finished`
- `agent.message`
- `agent.completed`
- `agent.failed`
- `agent.retrying`

Monitor/system events:

- `monitor.snapshot_required`
- `monitor.heartbeat`
- `monitor.error`

## Backend Design

Add an internal Go event broker that assigns sequence numbers, fans out events to subscribers, and keeps a bounded in-memory replay buffer. The broker does not replace persisted status/ledger data.

Conceptual API:

```go
type TeamMonitorPublisher interface {
    Publish(TeamMonitorEvent) TeamMonitorEvent
}
```

The web layer exposes the broker through:

```text
WS /api/workforce/events
```

Subscribe message:

```json
{ "type": "subscribe", "topics": ["teams"], "last_sequence": 120 }
```

Event message:

```json
{ "type": "event", "event": { "sequence": 121, "type": "agent.status_changed" } }
```

If replay is impossible:

```json
{ "type": "resync_required", "reason": "last_sequence_too_old" }
```

## Flutter Design

Add or extend workforce runtime models with:

- `WorkforceMonitorEvent`
- `WorkforceConnectionStatus`
- `LiveWorkforceMonitorState`

Add a pure reducer for applying events. Add a controller that loads an RPC snapshot, opens a WebSocket, subscribes with `last_sequence`, applies events, reconnects with backoff, and reloads snapshots when the server requests resync.

The UI should render a compact monitor panel with connection badge, team cards, agent rows, and recent activity.

## Testing Strategy

Go tests cover event JSON, broker publish/subscribe, sequence assignment, filtering, replay, stale replay detection, unsubscribe cleanup, and WebSocket subscribe/replay/resync.

Flutter tests cover event JSON parsing, reducer state transitions, controller snapshot/reconnect behavior, and widget rendering.

## Rollout Plan

1. Backend event types and broker.
2. Backend lifecycle event publishing.
3. WebSocket endpoint.
4. Flutter models and reducer.
5. Flutter controller.
6. UI panel.
7. Polish and end-to-end verification.

## Acceptance Criteria

The feature is complete when starting a team causes the monitor to update without refresh, agent status changes appear live, recent activity appears live, disconnect/reconnect states are visible, stale cursors trigger RPC resync, and Go/Flutter tests cover the new behavior.
