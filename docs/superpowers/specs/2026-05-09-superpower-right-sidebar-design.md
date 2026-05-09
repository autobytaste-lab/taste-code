# Superpower Right Sidebar Design

## Summary

Move the Superpower conversation feature out of the conversation composer and into the existing right sidebar tab system. The chat input should remain the normal default composer in all modes, including Superpower mode. Superpower workflow controls, status, milestones, errors, and approvals should live in the right sidebar's `Superpower` tab.

## Goals

- Keep the conversation chat input visually and behaviorally identical to default mode.
- Make Superpower a right-sidebar workflow tab, consistent with the existing Todos, Review, GSD, Markdown, and Browser tabs.
- Automatically open and select the Superpower tab when Superpower mode or a Superpower workflow starts.
- Apply the same behavior on desktop and mobile: Superpower lives in the right review panel/drawer; the composer stays default.
- Preserve existing Superpower workflow functionality and error handling.

## Non-goals

- No backend API redesign.
- No changes to Superpower workflow semantics, milestones, validation, or approval rules.
- No broad visual redesign of the right sidebar tab system.
- No unrelated composer or conversation refactor beyond removing Superpower-specific composer behavior.

## User-facing behavior

The Superpower workflow becomes a right-sidebar tab feature, not a conversation-composer feature.

Behavior rules:

1. Selecting Superpower mode opens the right panel and selects the `Superpower` tab.
2. Starting a Superpower workflow opens the right panel and selects the `Superpower` tab.
3. Receiving active Superpower workflow state makes the Superpower tab available.
4. The Superpower tab is visible only when Superpower mode is selected or an active Superpower workflow exists.
5. Desktop and mobile follow the same model: Superpower is accessed through the right review panel/drawer, while the chat composer remains the default composer.
6. Closing the Superpower tab does not stop an active workflow.

## Architecture

Use the existing right-panel tab architecture.

- `composer.dart` owns normal chat input only.
- `review_panel.dart` owns right-sidebar tab presentation and tab fallback behavior.
- `superpower_panel.dart` owns Superpower workflow controls and status rendering.
- `main.dart` owns state transitions that open/select the right tab and determine Superpower tab availability.

No new backend model is required. The existing `ProjectSuperpowerState`, runtime Superpower status, stream/load paths, and `SuperpowerPanel` callbacks remain the source of truth.

## Component and data flow

1. Runtime/project Superpower state arrives through the existing API load/stream paths.
2. `main.dart` stores it in `_projectSuperpower`.
3. If the state is active, `main.dart` ensures `_superpowerTabOpen = true`.
4. If the user explicitly selects Superpower mode or starts a Superpower workflow, `main.dart` also sets:
   - `_rightPanelVisible = true`
   - `_superpowerTabOpen = true`
   - `_reviewMode = ReviewPanelMode.superpower`
5. `_buildReviewPanel()` passes Superpower state, connectivity, busy state, and callbacks into `_ReviewPanel`.
6. `_ReviewPanel` renders the `Superpower` tab and body using `SuperpowerPanel`.
7. The composer receives only normal chat/composer props and does not branch into Superpower-specific UI.

Any helper methods or branches that only render Superpower-specific composer UI should be removed or bypassed. Shared helpers can remain if another active feature uses them, but duplicate Superpower controls must not appear in both the composer and the right sidebar.

## Tab availability and fallback

The Superpower tab should be available when either condition is true:

- The app is in `TasteCodeUIMode.superpower`.
- `_projectSuperpower.active` is true.

The tab should be open and selected when Superpower mode/workflow is explicitly entered or started. If the selected tab later becomes unavailable, existing right-panel fallback logic should select the first available tab, usually Todos or Review.

## Mobile behavior

Mobile uses the same ownership model as desktop. Superpower UI appears in the existing review/right drawer tab surface. The mobile chat composer remains the default chat composer and should not gain Superpower-specific prompt panels, workflow rails, or alternate input layouts.

## Error handling

Superpower API failures and stream disconnects continue to render through `SuperpowerPanel`:

- Start failures preserve Superpower state with an inline error.
- Milestone and approval failures preserve Superpower state with an inline error.
- Disconnected stream state shows the existing disconnected warning.

Errors should not introduce composer-specific Superpower UI.

## Testing plan

Add or update tests for these cases:

1. `effectiveReviewPanelMode()` keeps and falls back from Superpower mode correctly when the tab is available, open, closed, or unavailable.
2. Selecting Superpower mode opens the right panel and selects `ReviewPanelMode.superpower`.
3. Starting a Superpower workflow opens the right panel and selects `ReviewPanelMode.superpower`.
4. The default composer UI is used in Superpower mode; no Superpower-specific composer UI is rendered.
5. Mobile/narrow layout accesses Superpower through the review/right drawer while keeping the composer default, if an existing mobile test pattern supports this.
6. Existing `superpower_panel_test.dart` behavior remains intact.

## Acceptance criteria

- In Superpower mode, the chat input looks and behaves like default chat mode.
- No Superpower workflow controls appear inside the composer.
- Superpower controls/status/actions appear in the right sidebar `Superpower` tab.
- Starting or entering Superpower opens the right panel and selects the `Superpower` tab.
- The Superpower tab is visible only when Superpower mode is selected or a Superpower workflow is active.
- Desktop and mobile share the same ownership model.
- Relevant Flutter tests pass.
