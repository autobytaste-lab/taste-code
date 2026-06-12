# AutoByTaste Right Sidebar Live Status and Plain UI Design

Date: 2026-05-09

## Summary

Fix the AutoByTaste tab's false live-update warning and simplify the tab into a thinner, friendlier plain-list UI. The current panel can show "Live updates disconnected. Use refresh to reload state." even when live AutoByTaste events are arriving. The new behavior should only warn after a confirmed stream problem. The visual design should remove card-like backgrounds and borders from the AutoByTaste content and show only the current/next milestone by default, with the full checklist behind an expansion control.

## Goals

- Stop showing the disconnected warning while live AutoByTaste updates are working.
- Keep a connection warning, but only for confirmed stream errors, stream closure, or stale/timeout conditions.
- Make the AutoByTaste panel visually simpler: thin rows, subtle icons, compact spacing, no card stack.
- Show the active/current milestone by default and let users expand the full milestone checklist.
- Preserve existing AutoByTaste actions: start brainstorming, start Transformer mode, mark milestone complete, approve review, and refresh.
- Keep the change focused in the Flutter right sidebar/AutoByTaste UI unless investigation proves the backend stream is the source of the false state.

## Non-goals

- Redesigning the entire right sidebar tab system.
- Changing AutoByTaste backend API contracts.
- Removing the AutoByTaste connection warning entirely.
- Changing the brainstorming workflow or milestone semantics.
- Reworking unrelated Todos, Review, Markdown, or Browser panel UI.

## Current Context

Relevant Flutter files:

- `clients/flutter/tastecode_ui/lib/main.dart`
  - Owns `_projectAutoByTaste`, `_AutoByTasteConnected`, `_AutoByTasteBusy`, `_AutoByTasteTabOpen`, and right-panel mode.
  - Subscribes to AutoByTaste stream updates and passes state into `_ReviewPanel`.
- `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
  - Renders right sidebar tabs and selects `AutoByTastePanel` when the AutoByTaste tab is active.
- `clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart`
  - Renders the current AutoByTaste panel with boxed status/warning sections and the live-disconnected message.
- Tests already cover right-panel fallback behavior, AutoByTaste panel rendering, milestone action, and Transformer start.

The user clarified that live updates do work automatically. The problem is the persistent disconnected warning, so the likely bug is a connection-status false negative rather than a broken stream.

## Proposed Approach

Use the existing architecture and make a targeted improvement:

1. Treat incoming AutoByTaste stream events as proof that live updates are connected.
2. Show disconnected/stale messaging only after a confirmed stream problem.
3. Restyle `AutoByTastePanel` into a plain list-style component.
4. Collapse the full milestone checklist behind a "Show all milestones" control.

This is lower risk than introducing a new connection-state model and better preserves user feedback than hiding connection status completely.

## Architecture and Data Flow

`main.dart` remains the owner of AutoByTaste state. It continues to subscribe to live AutoByTaste events, apply new `ProjectAutoByTastetate` values, and pass `AutoByTasteConnected` to `_ReviewPanel` and `AutoByTastePanel`.

The meaning of `AutoByTasteConnected` should become stricter and less scary to users:

- When a AutoByTaste stream event arrives, set or keep `_AutoByTasteConnected = true`.
- When the stream emits an error, closes unexpectedly, or cannot be established, set `_AutoByTasteConnected = false`.
- When state is loaded via REST refresh but stream health is unknown, avoid displaying a disconnected warning unless a stream failure has been observed.

The parent right-panel tab model does not need a redesign. The AutoByTaste tab remains controlled by the existing `AutoByTasteTabAvailable`, `AutoByTasteTabOpen`, and `ReviewPanelMode.AutoByTaste` flow. The panel styling and milestone disclosure behavior stay isolated inside `AutoByTastePanel`.

## AutoByTaste Panel UI/UX

The AutoByTaste tab should render as a plain workflow list:

- Remove the full-panel `_surface` color wrapper inside `AutoByTastePanel`.
- Replace status and warning cards with simple rows or text blocks.
- Avoid `BoxDecoration` borders/backgrounds for normal status, evidence, and milestone content.
- Use compact spacing, small icons, muted helper text, and short labels.
- Keep the header simple: icon/title, status text, refresh action.
- Preserve existing actions, but render them in a lighter style:
  - inactive state: `Start brainstorming`
  - inactive state with Transformer support: requirement field plus `Start Transformer mode`
  - active state: `Approve review` only when allowed
- Show only the current/next milestone by default.
- Add a `Show all milestones` / `Hide milestones` toggle for the full checklist.
- Completed milestones use a subtle check icon.
- The actionable next milestone can show a small `Mark complete` text action.
- Spec path and spec commit evidence appear as quiet text rows when available.
- Validation/API errors appear inline with a warning icon and red text, not a red bordered card.

The intended feel is a friendly workflow status list, not a dashboard of cards.

## Connection-State Behavior and Error Handling

The live update message follows these rules:

- Do not show "Live updates disconnected" while AutoByTaste stream events are arriving.
- If the stream subscription receives data, mark AutoByTaste live updates as connected.
- If the stream errors, is cancelled unexpectedly, or cannot be established, mark it disconnected and show the warning.
- If stream health is unknown after a REST-only refresh, avoid a warning unless a stream failure has been observed.
- Keep refresh available at all times.
- Start, Transformer start, milestone, and approval failures preserve the current AutoByTaste state and attach the existing operation-specific error message.
- Project/workspace changes may continue to clear AutoByTaste tab and connection state using existing reset behavior.

This makes the warning actionable: when it appears, live updates are actually suspected broken.

## Components and Boundaries

### `main.dart`

Responsibilities:

- Maintain AutoByTaste state and stream subscription lifecycle.
- Mark `_AutoByTasteConnected` true when stream data arrives.
- Mark `_AutoByTasteConnected` false only for stream failure/closure conditions.
- Keep start/refresh/milestone/approval callbacks unchanged.

### `_ReviewPanel`

Responsibilities:

- Continue rendering the AutoByTaste tab using the existing tab availability/open state.
- Pass AutoByTaste state, connection state, busy state, and callbacks through to `AutoByTastePanel`.

No visual redesign is needed in `_ReviewPanel` beyond any minor alignment needed for the simplified AutoByTaste content.

### `AutoByTastePanel`

Responsibilities:

- Render the simplified list-style UI.
- Own local expanded/collapsed state for the full milestone checklist.
- Compute current/next milestone display from `ProjectAutoByTastetate.nextRequired` and milestone labels.
- Render connection warnings only from the `connected` value it receives.
- Render validation/API errors inline.

## Testing Plan

Flutter widget/helper tests should cover:

- Inactive `AutoByTastePanel` renders simplified start actions.
- Active `AutoByTastePanel` shows compact current/next milestone by default.
- Full milestone checklist is hidden by default and appears after tapping `Show all milestones`.
- `Live updates disconnected` appears when `connected == false` and does not appear when `connected == true`.
- AutoByTaste errors render inline.
- Existing Transformer start test continues to pass with updated layout.
- Existing milestone action test continues to pass, adjusted for the expandable checklist if needed.
- Existing `effectiveReviewPanelMode` tests remain valid.

If feasible at widget/helper level, add coverage that incoming stream events set or preserve `_AutoByTasteConnected = true` so the false disconnected warning does not return.

Go/backend tests are not expected unless implementation reveals that the false negative originates in the web UI bridge or stream endpoint.

## Acceptance Criteria

- When live AutoByTaste updates are working, the panel does not show "Live updates disconnected. Use refresh to reload state."
- The warning still appears after a confirmed live stream error or disconnect.
- The AutoByTaste tab content has no normal card-like backgrounds or borders.
- The panel shows a compact current/next milestone by default.
- Users can expand and collapse the full milestone checklist.
- Existing AutoByTaste actions still work.
- Relevant Flutter tests pass.

## Risks and Mitigations

- **Risk:** Hiding the warning too aggressively could mask real stream failures.
  - **Mitigation:** Keep warning behavior for confirmed stream errors/closure and preserve refresh.
- **Risk:** Moving milestones behind expansion could hide the `Mark complete` action.
  - **Mitigation:** Show the actionable current/next milestone in the default compact view.
- **Risk:** UI tests may rely on old card labels/layout.
  - **Mitigation:** Update tests to assert behavior and text rather than card structure.

## Open Decisions Resolved

- Visual companion declined; brainstorming proceeded text-only.
- User selected plain list style.
- User selected current/next milestone by default with expandable full checklist.
- User selected keeping a connection indicator/warning, but only after confirmed stream error or timeout.
