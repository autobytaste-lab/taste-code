# AutoByTaste Right Sidebar Live State Reliability Design

## Summary

The AutoByTaste right-sidebar panel can show `Live updates disconnected` and remain inactive after the user clicks **Start brainstorming**. Pressing **Refresh** does not recover the active state. The right-sidebar tab layout already treats AutoByTaste as a peer tab, so this design focuses on state reliability rather than visual redesign.

The fix will make REST responses authoritative for AutoByTaste state and treat SSE as an optional live-update enhancement. Start, Refresh, milestone, and approval actions must apply their returned or fetched state immediately. Live-stream failure may show a disconnected warning, but it must not clear or block the current workflow state.

## Problem

The user-visible symptom is:

- The user opens the right-sidebar AutoByTaste tab.
- The panel says live updates are disconnected.
- The user clicks **Start brainstorming**.
- No error appears, the button returns to normal, and the panel remains inactive/disconnected.
- Pressing **Refresh** still does not show the active state.

This creates two reliability issues:

1. The UI appears to depend too much on live updates to reflect workflow state.
2. Start and Refresh do not provide clear state recovery when the live stream is unavailable.

## Goals

- Clicking **Start brainstorming** updates the panel to the active brainstorming workflow when the backend accepts the request.
- Pressing **Refresh** fetches and displays the current backend state even when live updates are disconnected.
- Milestone and approval actions apply their returned state immediately.
- The disconnected message only describes SSE/live-stream health, not whether the workflow state is valid.
- SSE errors or closure preserve the last known AutoByTaste state.
- The AutoByTaste tab opens and stays selected when the user starts brainstorming from the sidebar.
- Add focused tests for client state lifecycle and backend start/fetch consistency.

## Non-goals

- Redesigning the right sidebar or AutoByTaste panel layout.
- Changing brainstorming milestone rules or AutoByTaste hard-gate behavior.
- Adding new AutoByTaste workflows.
- Replacing SSE with a different live transport.
- Large gateway or storage rewrites unless tests prove state is not persisted or fetched correctly.

## Existing context

The Flutter UI already contains a AutoByTaste tab in the right panel through `ReviewPanelMode.AutoByTaste` and `_ReviewPanel`. The relevant client state includes:

- `_projectAutoByTaste`
- `_AutoByTasteConnected`
- `_AutoByTasteBusy`
- `_AutoByTasteTabOpen`
- `_reviewMode`

The client currently has two paths for AutoByTaste state:

- REST calls such as `fetchProjectAutoByTaste`, `startProjectAutoByTaste`, `requestProjectAutoByTasteMilestone`, and `approveProjectAutoByTaste`.
- SSE via `streamProjectAutoByTaste`, backed by `/api/gateway/projects/{projectID}/AutoByTaste/events`.

The gateway `StartProjectWorkflow` path saves state and publishes an event. The event stream also writes an initial `ready` event that does not contain workflow state.

## Design principle

REST owns correctness. SSE owns freshness.

The UI must be correct after REST calls even if live updates are disconnected. SSE should improve freshness when available, but it must not be required for Start, Refresh, milestone, or approval actions to show the correct state.

## Proposed behavior

### Start brainstorming

When the user clicks **Start brainstorming**:

1. The app sets `_AutoByTasteBusy = true`.
2. The app sends the REST start request.
3. If the request succeeds, the app applies the returned `ProjectAutoByTastetate` immediately.
4. The app opens the right panel, opens the AutoByTaste tab, and selects it.
5. The app starts or restarts the SSE subscription for the same project ID.
6. The app sets `_AutoByTasteBusy = false`.

The active workflow must be visible before any SSE event arrives.

### Refresh

When the user clicks **Refresh**:

1. The app fetches current project AutoByTaste state through REST.
2. If the request succeeds, the app applies that state immediately.
3. If the fetched state is active, the app opens the AutoByTaste tab.
4. The app starts or restarts the SSE subscription.
5. If the request fails, the app preserves the last known state and records a visible lightweight error instead of clearing to inactive.

### Milestone and approval actions

Milestone and approval actions should follow the same rule as Start:

- Apply the returned state immediately.
- Keep the current workflow visible.
- Preserve state on failure and expose a lightweight warning.

### Live stream connection status

The `_AutoByTasteConnected` flag represents stream health only.

- When the stream is successfully established or a `ready` frame is received, the app may mark live updates connected.
- When a state event arrives, the app applies that state and marks live updates connected.
- When the stream errors or closes, the app marks live updates disconnected but keeps `_projectAutoByTaste` unchanged.
- Stream failure must not reset tabs, status, milestones, or active workflow state.

### Project consistency

All REST and SSE operations must use the same selected project ID. If tests reveal that Start saves state under one project ID while Refresh fetches another, the implementation should normalize the selected project ID at a single boundary and reuse it for all AutoByTaste operations.

## Components and responsibilities

### Flutter app state methods

The main AutoByTaste lifecycle methods should be narrow and explicit:

- `_loadProjectAutoByTaste`: fetch authoritative state and subscribe to updates without clearing current state on failure.
- `_startProjectAutoByTaste`: start workflow, apply returned state, ensure the tab is visible/selected, and subscribe to updates.
- `_requestProjectAutoByTasteMilestone`: apply returned milestone state immediately.
- `_approveProjectAutoByTaste`: apply returned approval state immediately.
- `_subscribeProjectAutoByTaste`: manage stream health without owning workflow correctness.
- `_applyProjectAutoByTastetate`: update workflow state and tab availability without depending on connection state.

### Flutter API client

`streamProjectAutoByTaste` should tolerate non-state SSE frames such as `ready`. It should not treat a valid ready-only stream frame as a parse failure. If connection health needs to be signaled before the first state event, the implementation may add a small typed stream event model, but it should avoid a broad API rewrite unless necessary.

### Gateway

The gateway should continue to expose:

- `GET /api/gateway/projects/{projectID}/AutoByTaste`
- `POST /api/gateway/projects/{projectID}/AutoByTaste/start`
- `GET /api/gateway/projects/{projectID}/AutoByTaste/events`

Tests should verify that start followed by fetch returns the active state for the same project. Gateway changes should be limited to defects found by those tests.

## Error handling

Start, Refresh, milestone, and approval failures should not silently leave the panel looking inactive with no explanation.

The preferred error display is the existing AutoByTaste warning-card style. If the backend returns a structured AutoByTaste validation error, the panel should display that message. If the failure is a transport or unexpected API error, the panel should display a concise message such as `AutoByTaste refresh failed` or `AutoByTaste start failed` while preserving the last known workflow state.

The app should avoid replacing an active workflow with `ProjectAutoByTastetate.inactive()` after transient REST or SSE failures.

## Testing plan

Add focused tests covering:

- Start applies the returned active state without needing SSE.
- Refresh applies a fetched active state while `_AutoByTasteConnected` is false.
- SSE error or closure marks live updates disconnected without clearing active state.
- Milestone and approval actions apply returned state immediately.
- Gateway start followed by fetch returns active brainstorming state for the same project ID.
- The SSE parser ignores or tolerates the `ready` event that has no `state` payload.

Existing right-panel tab tests should remain valid. New tests should avoid snapshot-heavy visual assertions and focus on state lifecycle behavior.

## Acceptance criteria

- From an inactive panel, clicking **Start brainstorming** shows the active brainstorming workflow when the backend returns success.
- Refresh shows the current active workflow even if live updates are disconnected.
- A disconnected stream warning does not hide or reset the active workflow.
- Start and Refresh failures produce visible feedback instead of silently returning to inactive.
- AutoByTaste remains a right-sidebar tab alongside Todos and Review.
- Tests cover the REST-authoritative state path and SSE-disconnect preservation behavior.
