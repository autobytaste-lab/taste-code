# AutoByTaste Right Sidebar Design

## Summary

Move the AutoByTaste conversation feature out of the conversation composer and into the existing right sidebar tab system. The chat input should remain the normal default composer in all modes, including AutoByTaste mode. AutoByTaste workflow controls, status, milestones, errors, and approvals should live in the right sidebar's `AutoByTaste` tab.

## Goals

- Keep the conversation chat input visually and behaviorally identical to default mode.
- Make AutoByTaste a right-sidebar workflow tab, consistent with the existing Todos, Review, GSD, Markdown, and Browser tabs.
- Automatically open and select the AutoByTaste tab when AutoByTaste mode or a AutoByTaste workflow starts.
- Apply the same behavior on desktop and mobile: AutoByTaste lives in the right review panel/drawer; the composer stays default.
- Preserve existing AutoByTaste workflow functionality and error handling.

## Non-goals

- No backend API redesign.
- No changes to AutoByTaste workflow semantics, milestones, validation, or approval rules.
- No broad visual redesign of the right sidebar tab system.
- No unrelated composer or conversation refactor beyond removing AutoByTaste-specific composer behavior.

## User-facing behavior

The AutoByTaste workflow becomes a right-sidebar tab feature, not a conversation-composer feature.

Behavior rules:

1. Selecting AutoByTaste mode opens the right panel and selects the `AutoByTaste` tab.
2. Starting a AutoByTaste workflow opens the right panel and selects the `AutoByTaste` tab.
3. Receiving active AutoByTaste workflow state makes the AutoByTaste tab available.
4. The AutoByTaste tab is visible only when AutoByTaste mode is selected or an active AutoByTaste workflow exists.
5. Desktop and mobile follow the same model: AutoByTaste is accessed through the right review panel/drawer, while the chat composer remains the default composer.
6. Closing the AutoByTaste tab does not stop an active workflow.

## Architecture

Use the existing right-panel tab architecture.

- `composer.dart` owns normal chat input only.
- `review_panel.dart` owns right-sidebar tab presentation and tab fallback behavior.
- `AutoByTaste_panel.dart` owns AutoByTaste workflow controls and status rendering.
- `main.dart` owns state transitions that open/select the right tab and determine AutoByTaste tab availability.

No new backend model is required. The existing `ProjectAutoByTastetate`, runtime AutoByTaste status, stream/load paths, and `AutoByTastePanel` callbacks remain the source of truth.

## Component and data flow

1. Runtime/project AutoByTaste state arrives through the existing API load/stream paths.
2. `main.dart` stores it in `_projectAutoByTaste`.
3. If the state is active, `main.dart` ensures `_AutoByTasteTabOpen = true`.
4. If the user explicitly selects AutoByTaste mode or starts a AutoByTaste workflow, `main.dart` also sets:
   - `_rightPanelVisible = true`
   - `_AutoByTasteTabOpen = true`
   - `_reviewMode = ReviewPanelMode.AutoByTaste`
5. `_buildReviewPanel()` passes AutoByTaste state, connectivity, busy state, and callbacks into `_ReviewPanel`.
6. `_ReviewPanel` renders the `AutoByTaste` tab and body using `AutoByTastePanel`.
7. The composer receives only normal chat/composer props and does not branch into AutoByTaste-specific UI.

Any helper methods or branches that only render AutoByTaste-specific composer UI should be removed or bypassed. Shared helpers can remain if another active feature uses them, but duplicate AutoByTaste controls must not appear in both the composer and the right sidebar.

## Tab availability and fallback

The AutoByTaste tab should be available when either condition is true:

- The app is in `TasteCodeUIMode.AutoByTaste`.
- `_projectAutoByTaste.active` is true.

The tab should be open and selected when AutoByTaste mode/workflow is explicitly entered or started. If the selected tab later becomes unavailable, existing right-panel fallback logic should select the first available tab, usually Todos or Review.

## Mobile behavior

Mobile uses the same ownership model as desktop. AutoByTaste UI appears in the existing review/right drawer tab surface. The mobile chat composer remains the default chat composer and should not gain AutoByTaste-specific prompt panels, workflow rails, or alternate input layouts.

## Error handling

AutoByTaste API failures and stream disconnects continue to render through `AutoByTastePanel`:

- Start failures preserve AutoByTaste state with an inline error.
- Milestone and approval failures preserve AutoByTaste state with an inline error.
- Disconnected stream state shows the existing disconnected warning.

Errors should not introduce composer-specific AutoByTaste UI.

## Testing plan

Add or update tests for these cases:

1. `effectiveReviewPanelMode()` keeps and falls back from AutoByTaste mode correctly when the tab is available, open, closed, or unavailable.
2. Selecting AutoByTaste mode opens the right panel and selects `ReviewPanelMode.AutoByTaste`.
3. Starting a AutoByTaste workflow opens the right panel and selects `ReviewPanelMode.AutoByTaste`.
4. The default composer UI is used in AutoByTaste mode; no AutoByTaste-specific composer UI is rendered.
5. Mobile/narrow layout accesses AutoByTaste through the review/right drawer while keeping the composer default, if an existing mobile test pattern supports this.
6. Existing `AutoByTaste_panel_test.dart` behavior remains intact.

## Acceptance criteria

- In AutoByTaste mode, the chat input looks and behaves like default chat mode.
- No AutoByTaste workflow controls appear inside the composer.
- AutoByTaste controls/status/actions appear in the right sidebar `AutoByTaste` tab.
- Starting or entering AutoByTaste opens the right panel and selects the `AutoByTaste` tab.
- The AutoByTaste tab is visible only when AutoByTaste mode is selected or a AutoByTaste workflow is active.
- Desktop and mobile share the same ownership model.
- Relevant Flutter tests pass.
