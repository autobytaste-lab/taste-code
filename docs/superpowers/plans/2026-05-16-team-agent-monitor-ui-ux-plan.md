# Team Agent Monitor UI/UX Plan

Date: 2026-05-16

## Goal

Improve the team/agent monitor experience in chat by making workforce state easier to scan while a team run is active. The UI should support both:

1. A compact table-style monitor in the conversation flow.
2. A fixed monitor block outside the scrolling conversation, so users can watch agents without losing their place in the chat transcript.

The first implementation should favor the fixed block for active runs and keep the existing inline block as a historical/fallback summary for completed turns.

## Current State

Relevant Flutter implementation:

- `clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart`
  - Defines `_WorkforceProgressBlock`, `_WorkforceTeamLine`, `_WorkforceAgentLineView`, `_AgentConversationTrace`, status pills, counts, colors, and detail helpers.
  - Current UI is a collapsible inline block rendered inside an assistant message.
  - Expanded state shows team rows and agent rows as stacked lines, not a table.
- `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
  - Renders `_WorkforceProgressBlock(workforce: message.workforce!)` below assistant content when `message.workforce` is present.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`
  - `_TasteCodeConversationSurface` owns the scrollable `ListView.builder` for messages.
  - This is the best insertion point for a fixed monitor above or below the scrollable conversation.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
  - `_buildConversation()` currently passes only `messages`, revision, scroll controller, runtime paths, and callbacks into `_TasteCodeConversationSurface`.
  - It can pass active-chat workforce state without changing backend APIs.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_conversation_state.dart`
  - `_syncWorkforceSubscriptions()` keeps live workforce updates flowing while a chat is busy or has active agents.
  - `_applySubscribedWorkforce()` updates the active assistant workforce and current chat status.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - `ChatMessage.workforce` stores the current `RuntimeWorkforce` snapshot.
  - `chatHasWorkforceTracking`, `scopedWorkforceForChatUpdate`, and workforce model helpers already exist.

Backend impact should be minimal for this UX plan. The current runtime stream already delivers enough state for a monitor table: team name, agent display name, status, responsibility, provider/model, activity, derived state, issue/error/blocker, and recent conversation trace.

## UX Direction

### Recommended Default: Fixed Active Monitor + Inline Historical Summary

Use a fixed monitor block outside the scrollable conversation while a team run is active. Keep the current inline block inside completed assistant messages, but make it more compact and table-like.

Behavior:

- When the active conversation has `activeAssistant?.workforce` and the workforce is non-empty:
  - Show a fixed monitor block in `_TasteCodeConversationSurface` outside the `ListView`.
  - Place it above the conversation list on desktop/tablet.
  - On mobile, render it as a collapsible bottom/top sheet-style compact block to avoid taking too much vertical space.
- While agents are running:
  - Fixed block stays visible as the transcript scrolls.
  - Conversation no longer auto-scrolls only because workforce rows update; only message text/tool content should drive scroll-to-bottom behavior when appropriate.
- When the run completes:
  - Fixed block remains visible briefly or until the latest assistant turn is done, then collapses into the inline historical summary already attached to the assistant message.
  - Completed transcripts remain readable without a large permanent monitor occupying screen space.

### Alternative: Inline Table Only

If fixed layout risk is too high for the first pass, convert `_WorkforceProgressBlock` into a table-like expandable component and keep it inside the assistant message. This is less disruptive but does not solve the “monitor moves away while scrolling” problem.

## Proposed Layout

### Fixed Block Desktop Layout

A new widget, tentatively `_WorkforceMonitorPanel`, should render as a card with:

Header:

- Icon: `Icons.groups_2_outlined`
- Title: `Team agents`
- Summary counts: `N agents · R running · D done · F failed`
- Optional behavior snapshot from `workforceBehaviorSnapshot(workforce)`
- Collapse/expand control
- Optional `Stop` action wired to existing `onStopTurn` when active agents exist

Table columns:

| Column | Source | Notes |
| --- | --- | --- |
| Agent | `RuntimeWorkforceAgent.displayName` | Include status dot. |
| Status | `agent.status` / derived normalized status | Use existing `_WorkforceStatusPill`. |
| Team | parent team display name | Hide if there is only one/no team. |
| Role | `agent.responsibility` | Ellipsize. |
| Activity | `agent.activity`, latest conversation text fallback | Most important live field. |
| Route | `agent.provider` + `agent.model` | Hide on narrow widths. |
| Issue | `agent.error` / `agent.blocker` | Red, visible when present. |

Interactions:

- Click row to expand recent trace (`_AgentConversationTrace`) below the row.
- Keep trace capped to the latest 8 lines as today.
- Persist panel collapsed/expanded state per active chat during the session.
- Support keyboard focus and semantic labels for screen readers.

### Compact/Mobile Layout

For narrow widths:

- Header row only by default.
- Expanded view becomes stacked rows, not a wide table.
- Each row shows: status dot, agent name, status pill, activity, issue.
- Provider/model/team can appear in a small metadata line.

## Implementation Phases

### Phase 1: Extract Reusable Workforce Presentation Helpers

Status: planned.

Refactor `conversation_workforce.dart` without changing behavior:

- Keep current helpers for counts, flattened agent lines, detail text, issue text, status colors, and conversation trace.
- Rename internal helpers if needed to make them reusable by both inline and fixed views.
- Introduce a small view model to avoid duplicating table calculations:

```dart
class _WorkforceMonitorRow {
  const _WorkforceMonitorRow({
    required this.agent,
    required this.teamName,
    required this.status,
    required this.issue,
    required this.activity,
    required this.route,
  });

  final RuntimeWorkforceAgent agent;
  final String teamName;
  final String status;
  final String issue;
  final String activity;
  final String route;
}
```

Acceptance:

- Current inline workforce block renders the same.
- Existing runtime model tests continue passing.

### Phase 2: Add Table-Style Monitor Widget

Status: planned.

Implement `_WorkforceMonitorPanel` in `conversation_workforce.dart` or a new part file such as:

- `clients/flutter/tastecode_ui/lib/src/components/workforce_monitor_panel.dart`

Suggested constructor:

```dart
class _WorkforceMonitorPanel extends StatefulWidget {
  const _WorkforceMonitorPanel({
    required this.workforce,
    required this.active,
    required this.onStopTurn,
    this.fixed = false,
  });

  final RuntimeWorkforce workforce;
  final bool active;
  final VoidCallback onStopTurn;
  final bool fixed;
}
```

Design notes:

- Use `LayoutBuilder` to switch between desktop table and compact stacked rows.
- Use `RepaintBoundary` around the panel because workforce updates can be frequent.
- Avoid rendering full conversation trace for every row by default.
- Use existing color constants (`tcMuted`, `tcBlue`, `tcGreen`, `tcRed`, `tcToolRunningText`, etc.).
- Reuse `_AgentStatusDot`, `_WorkforceStatusPill`, `_AgentConversationTrace`, `workforceStatusColor`, and `isActiveWorkforceStatus`.

Acceptance:

- Active, completed, failed, queued, and unknown statuses have distinct visual states.
- Long agent names, activities, model names, and issues ellipsize cleanly.
- Expanding one row does not expand all rows.

### Phase 3: Pass Active Workforce Into Conversation Surface

Status: planned.

Update `_TasteCodeConversationSurface` to accept the current active workforce separately from messages:

```dart
final RuntimeWorkforce? activeWorkforce;
final bool activeWorkforceRunning;
```

Update `_TasteCodeHomeState._buildConversation()` in `taste_code_home_adapters.dart`:

- Compute `final activeWorkforce = _activeChat.activeAssistant?.workforce;`
- Compute running from `_activeChat.busy || (activeWorkforce?.hasActiveAgents ?? false)`.
- Pass both fields to `_TasteCodeConversationSurface`.

No backend API changes should be required.

Acceptance:

- The fixed monitor updates during subscribed workforce events.
- Switching chats shows the correct active chat’s monitor or no monitor.
- Inactive chats still receive summary/status updates but do not force the fixed panel into the active chat.

### Phase 4: Place Fixed Monitor Outside Scrollable Conversation

Status: planned.

Modify `_TasteCodeConversationSurface.build()`:

- Replace the single `ListView.builder` body with a `Column`:
  - Fixed `_WorkforceMonitorPanel` if active workforce exists and is non-empty.
  - `Expanded(child: ListView.builder(...))` for messages.
- Add top/bottom spacing so the panel does not visually merge with the first message.
- On mobile, gate the expanded panel height with a max height or show collapsed by default.

Pseudo-shape:

```dart
return Container(
  color: tcConversationBackground,
  child: ValueListenableBuilder<int>(
    valueListenable: revision,
    builder: (context, _, __) {
      final monitor = activeWorkforce;
      return Column(
        children: [
          if (monitor != null && !monitor.isEmpty)
            _WorkforceMonitorPanel(
              workforce: monitor,
              active: activeWorkforceRunning,
              fixed: true,
              onStopTurn: onStopTurn,
            ),
          Expanded(child: _buildMessageList(context)),
        ],
      );
    },
  ),
);
```

Acceptance:

- Scrolling the conversation does not move the active monitor out of view.
- Message list retains current padding, max width, repaint boundaries, and entrance animation behavior.
- Empty/error/hydrating conversation statuses still work.

### Phase 5: Decide Inline Summary Behavior

Status: planned.

Choose one of these options:

1. Keep `_WorkforceProgressBlock` inline exactly as a historical summary for completed turns.
2. Hide inline workforce for the latest active assistant message while the fixed panel is visible, then show it once the turn completes.
3. Replace inline block with a compact “Team run summary” that opens/expands the same table component.

Recommended: option 2 for active turns, option 3 for completed turns if time allows.

Implementation detail:

- Add a flag to `_MessageView`, e.g. `suppressInlineWorkforce`, for the latest active assistant message when fixed panel is present.
- Pass from `_TasteCodeConversationSurface` based on message index and active workforce state.

Acceptance:

- Users do not see duplicated active workforce UI.
- Completed historical runs still preserve team/agent state in the transcript.

### Phase 6: Polish, Accessibility, and Settings

Status: planned.

Polish items:

- Add a per-session or local preference for default monitor placement later:
  - `auto` (recommended default)
  - `fixed`
  - `inline`
- Add semantic labels:
  - Header: `Team agents, 3 running, 1 failed`
  - Row: `Agent QA reviewer, running, activity: running tests`
- Add tooltip/copy affordances for error/blocker text if truncated.
- Add visual density tuning for high agent counts:
  - show first 8 rows then `Show all N agents`
  - group by team for multi-team runs
- Avoid storing prompt/agent conversation text in diagnostics or layout telemetry.

Acceptance:

- Panel is usable at desktop, tablet, and mobile widths.
- Failed/blocking agents are immediately visible.
- High-frequency updates do not cause noticeable jank.

## Testing Plan

### Flutter Widget Tests

Add tests around the new monitor panel if the current test harness supports private part widgets. If direct private-widget tests are hard, test via `_TasteCodeConversationSurface`.

Scenarios:

- Renders fixed monitor when `activeWorkforce` is non-empty.
- Does not render fixed monitor when workforce is null/empty.
- Shows table headers/columns on wide layout.
- Switches to compact stacked rows on narrow layout.
- Failed agent shows red issue text and failed status pill.
- Running agent shows active indicator and activity text.
- Row expansion reveals latest conversation trace.
- Latest active assistant message suppresses inline workforce when fixed monitor is visible.
- Completed historical assistant message still shows inline workforce summary.

Potential files:

- `clients/flutter/tastecode_ui/test/runtime_models_test.dart` for model/view-model helpers.
- New `clients/flutter/tastecode_ui/test/workforce_monitor_panel_test.dart` or existing component test location.

### Manual Verification

Run a team/autonomous workflow in the UI and verify:

1. Start a multi-agent team run.
2. Fixed monitor appears immediately and remains visible while scrolling.
3. Agent rows update status/activity without duplicating the inline block.
4. Expanding an agent row shows recent trace.
5. Stop button still stops the active turn.
6. Failed/blocked agent is visually prominent.
7. After completion, the transcript contains a compact historical workforce summary.
8. Switching to another chat hides/shows the correct monitor.

### Commands

Recommended commands after implementation:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze lib/src/app/taste_code_home_content.dart lib/src/app/taste_code_home_adapters.dart lib/src/components/conversation_message.dart lib/src/components/conversation_workforce.dart
flutter test test/runtime_models_test.dart --plain-name Workforce
flutter test test/chat_performance_diagnostics_test.dart
```

If new widget tests are added:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/workforce_monitor_panel_test.dart
```

## Risks and Mitigations

| Risk | Mitigation |
| --- | --- |
| Duplicate monitor appears both fixed and inline. | Suppress inline workforce only for latest active assistant message while fixed panel is visible. |
| Fixed panel consumes too much vertical space. | Collapse by default on mobile; cap expanded height; show `Show all` for many agents. |
| Frequent workforce events cause rebuild jank. | Use `RepaintBoundary`, compact view models, avoid building expanded traces unless requested. |
| Chat auto-scroll becomes annoying during monitor-only updates. | Review `_applySubscribedWorkforce()` / `_scrollToBottomIfActive`; avoid scroll-to-bottom for monitor-only updates if possible. |
| Existing historical transcripts lose workforce detail. | Keep inline summary for completed turns. |
| Private part widgets are hard to widget-test directly. | Test through `_TasteCodeConversationSurface` or extract public-ish component under the part library. |

## Open Questions

1. Should the fixed block be above the conversation list or above the composer? Recommended first pass: above the conversation list, because `_TasteCodeConversationSurface` can own it with minimal shell changes.
2. Should completed fixed panels disappear immediately or after a short grace period? Recommended first pass: hide once `activeWorkforceRunning` is false and inline summary is visible.
3. Should agent trace text be shown in the fixed monitor by default? Recommended: no; row expansion only.
4. Should the table support sorting/grouping? Recommended: group by team later; preserve runtime order in first pass.
5. Should monitor placement be user-configurable? Recommended: add after default UX is validated.

## Definition of Done

- Active team/agent runs have a fixed, readable monitor outside the scrolling conversation.
- The monitor presents agents in a table-like desktop layout and compact mobile layout.
- Inline workforce state remains available as historical context after completion.
- No backend API changes are required unless a missing field is discovered during implementation.
- Flutter analysis passes for touched files.
- Widget/model tests cover fixed monitor visibility, row status rendering, responsive layout, and inline suppression behavior.
