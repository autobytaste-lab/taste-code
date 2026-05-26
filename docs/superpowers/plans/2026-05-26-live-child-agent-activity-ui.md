# Live child agent activity UI plan

## Goal

Show live child-agent activity from multi-agent teams in the Flutter conversation UI, so users can see what each lane is doing while a `team_create`, `team_get`, `team_list`, or autonomous/team tool turn is still running. The UI should stay friendly and compact in the chat bubble, and the details dialog should remain live while open.

## Current facts from the codebase

- Backend team snapshots are built in `go/internal/runtime/team_status.go` by `buildTeamStatusSnapshotWithOptions`.
  - Each `teamAgentSnapshot` already includes `current_activity`, `lane_events`, `derived_state`, `current_blocker`, `conversation`, `full_conversation`, and `result_summary`.
  - `team_get` can opt into `include_full_conversation` and `include_result_detail` via `handleTeamGetBuiltin` in `go/internal/runtime/handler_builtins.go`.
  - `team_list` currently uses `buildTeamStatusSnapshot(team)` and therefore only emits default bounded previews.
- Flutter workforce parsing lives in `clients/flutter/tastecode_ui/lib/src/data/runtime_models_workforce.dart`.
  - Existing changes already introduced workforce/team agent snapshot models and parsing for current activity style fields.
- Chat display state lives in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart` and related UI in `taste_code_home.dart`.
- Workforce UI lives in `clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart`.
  - Existing modified tests include `friendly_workforce_status_ui_test.dart` and `completed_tool_turn_summary_display_test.dart`.
- Presentation helpers live in `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`.
- Test harnesses already exist in widget tests through `ConversationMessageTestHarness`, `ConversationElementWidgetsTestHarness`, `ChatMessage`, and conversation element helpers.

## UX behavior to implement

### 1. Chat bubble summary

For any tool result containing workforce/team status:

- Show a friendly compact workforce summary card in the assistant/tool turn.
- Include:
  - team name or fallback `Team <short id>`;
  - aggregate status text (`Running`, `Completed`, `Failed`, etc.);
  - lane counts (`2 running · 1 complete`, etc.);
  - top active lane activities, e.g. `Implement UI: editing conversation_workforce.dart`.
- Prefer `current_activity` when present.
- Fall back to latest meaningful `lane_events` detail/name.
- Fall back to `derived_state`, `status`, or `result_summary` only when no live activity exists.
- Keep summaries short; do not dump raw JSON.

### 2. Details dialog stays live

When the user opens team/workforce details:

- Dialog content should update if the underlying chat message state receives fresher team snapshots.
- The dialog should not capture a stale copy of `WorkforceSnapshot` at open time.
- Preferred implementation:
  - pass a stable team id/tool-call id into the dialog;
  - use a `ValueListenable`, `InheritedNotifier`, stream, or state lookup callback from `TasteCodeHomeConversationState`;
  - have the dialog rebuild from the latest parsed workforce snapshot.
- If the team disappears from state, keep the last known snapshot and show a small stale indicator rather than closing abruptly.

### 3. Lane details inside dialog

For each child agent/lane, show:

- name/responsibility;
- status chip;
- current activity line;
- blocker/error if present;
- recent lane events in chronological order;
- recent conversation preview lines if provided;
- result summary after completion.

Keep advanced/raw fields behind expansion so the default view remains beginner-friendly.

### 4. Active/streaming behavior

While a team is active:

- Poll or refresh with `team_get` for known team ids until the team reaches terminal state.
- Use bounded options for dialog refreshes:
  - `include_full_conversation: false` for normal polling;
  - `max_lane_events` high enough for useful recent activity, e.g. 20;
  - `max_orchestration_events` e.g. 20.
- Avoid requesting `include_result_detail` or full conversations unless the user opens a lane transcript/advanced panel.
- Stop polling when status is terminal (`completed`, `failed`, `deleted`) and no lanes are running.

## Implementation steps

### Phase 1 — Backend snapshot coverage

1. Add/confirm tests in `go/internal/runtime/team_status_test.go`:
   - `buildTeamStatusSnapshotWithOptions` preserves per-lane `current_activity`, `derived_state`, `current_blocker`, recent `lane_events`, and bounded `conversation` preview.
   - `recentLaneEvents` returns the latest N events and compacts long details/data strings.
   - Missing manifest and stale runner paths still produce friendly blocker/current activity fields.

2. Add/confirm tests in `go/internal/runtime/handler_builtins.go` tests:
   - `team_get` honors `max_lane_events` and emits live lane fields.
   - If needed for polling list views, `team_list` includes enough lane fields by default; otherwise leave `team_list` compact and have Flutter use `team_get` for active teams.

3. Do not add unbounded conversation/detail data to default `team_list` responses.

### Phase 2 — Flutter model parsing

1. In `runtime_models_workforce.dart`, ensure the workforce data model supports:
   - `WorkforceSnapshot.teamId`, `name`, `status`, `summary`, `orchestration`, `agents`, `warnings`;
   - `WorkforceAgentSnapshot.agentId`, `name`, `responsibility`, `status`, `currentActivity`, `derivedState`, `laneEvents`, `conversation`, `resultSummary`, `error`, `currentBlocker`;
   - `WorkforceLaneEvent.name`, `at`, `detail`, `data`;
   - blocker class/message fields.

2. Add model tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart` or a focused workforce model test:
   - parse snake_case backend JSON;
   - tolerate missing/null fields;
   - parse nested team snapshots inside `team_get` and `team_list` result shapes;
   - choose current activity fallback from lane events when `current_activity` is blank.

3. Add helpers if not already present:
   - `bool get isTerminal` on team/agent statuses;
   - `String get displayActivity` on agents;
   - `List<WorkforceAgentSnapshot> get activeAgents` sorted running first, then failed/blockers, then completed.

### Phase 3 — Conversation state live refresh

1. In `taste_code_home_conversation_state.dart`, add a small state store for latest workforce snapshots keyed by team id and/or tool call id.

2. When a tool result is parsed:
   - extract workforce/team snapshots;
   - merge them into the store;
   - notify listeners so open widgets/dialogs rebuild.

3. Add active polling:
   - when a non-terminal team snapshot appears, schedule periodic `team_get` refreshes;
   - dedupe by team id so multiple cards do not create multiple timers;
   - stop polling once the latest snapshot is terminal;
   - cancel timers in dispose/reset.

4. Use existing runtime/tool execution plumbing rather than a new transport if possible. Keep refresh results internal so they update the card/dialog without adding noisy chat messages.

5. Add state tests where possible:
   - receiving a newer snapshot updates the stored snapshot;
   - terminal snapshots cancel polling;
   - stale/out-of-order snapshots do not overwrite newer `updated_at` data if timestamps are available.

### Phase 4 — Workforce UI components

1. In `conversation_workforce.dart`, split the UI into composable widgets if not already done:
   - `ConversationWorkforceCard` for compact chat summary;
   - `ConversationWorkforceDetailsDialog` for team details;
   - `WorkforceAgentActivityTile` for each lane;
   - `WorkforceLaneEventsList` for recent events/conversation preview.

2. Update the card:
   - show aggregate counts and at most 2–3 active lane activity rows;
   - use friendly copy from `presentation_helpers.dart`;
   - use stable keys for tests, e.g.:
     - `conversation-workforce-card`;
     - `conversation-workforce-active-agent-<agentId>`;
     - `conversation-workforce-details-button`.

3. Update the details dialog:
   - resolve latest snapshot by team id from conversation state/listenable;
   - display live status/activity changes without reopening;
   - show `Last updated` or `Live` indicator;
   - provide expanders for lane events and conversation preview.

4. Accessibility:
   - status chips should have semantic labels;
   - details button label should mention the team name/status;
   - avoid color-only status indications.

### Phase 5 — Tests

Add/extend Flutter tests:

1. `friendly_workforce_status_ui_test.dart`
   - compact card renders active lane current activities from JSON tool result;
   - fallback to lane event detail when `current_activity` is blank;
   - failed/blocker lane renders friendly blocker copy;
   - completed team renders final result summary and no live polling indicator.

2. Dialog live update test
   - pump a message with running team snapshot;
   - open details dialog;
   - update the underlying state with a newer snapshot for the same team;
   - assert the dialog changes from old activity to new activity without closing/reopening.

3. Polling behavior test
   - use a fake runtime/tool invoker;
   - verify non-terminal team schedules `team_get`;
   - verify terminal team cancels refresh;
   - verify refresh does not append a new visible chat message.

4. Regression tests
   - existing completed tool turn summary display still hides raw JSON;
   - existing friendly workforce status UI expectations still pass;
   - no duplicate artifact/tool summaries appear.

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime ./internal/tools ./internal/api ./internal/tastecodeapp
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/friendly_workforce_status_ui_test.dart test/completed_tool_turn_summary_display_test.dart test/runtime_models_test.dart
```

## Acceptance criteria

- Starting a team or autonomous multi-agent workflow shows child-agent activity in the chat UI within the existing tool result/card area.
- The details dialog updates while open as newer `team_get` snapshots arrive.
- Users can see at least current activity, blocker/error, recent events, and completion result per lane.
- Default polling remains bounded and does not fetch full transcripts/results unless explicitly requested.
- Raw JSON is not shown in normal chat summaries.
- Backend and Flutter tests pass for model parsing, snapshot content, card rendering, dialog live updates, and polling lifecycle.

## Risks and mitigations

- **Noisy polling/chat spam**: keep refreshes internal to conversation state; never append polling results as user-visible messages.
- **Large payloads**: default to bounded lane/orchestration events and no full conversations/result detail.
- **Stale dialog state**: pass ids/listenables rather than immutable snapshots into dialog builders.
- **Out-of-order updates**: prefer snapshots with newer `updated_at`; if missing, accept the most recent local receipt time.
- **Ambiguous tool result shapes**: centralize parsing in `runtime_models_workforce.dart` and cover `team_get`, `team_list`, and nested tool-result JSON in tests.
