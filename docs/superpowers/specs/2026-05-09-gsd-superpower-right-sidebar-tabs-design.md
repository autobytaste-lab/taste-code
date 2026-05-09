# GSD and Superpower Right Sidebar Tabs Design

## Summary

Move GSD and Superpower workflow controls out of the center chat landing and into mode-aware tabs in the existing right sidebar. The center area should remain focused on chat and conversation. When a user switches to GSD or Superpower mode, the app should automatically open the right sidebar, open the matching tab, and select it. On empty chats, the center may show a small hint that workflow tools are available in the right sidebar, but all actionable GSD and Superpower controls should live in the sidebar tab.

## Goals

- Keep the center area focused on chat and conversation.
- Make GSD and Superpower workflow controls behave consistently with existing right-sidebar tabs.
- Make mode switching fast: selecting GSD or Superpower opens the matching right-sidebar tab automatically.
- Preserve the full current GSD Product Builder experience, adapted for the narrower right panel.
- Preserve existing Superpower workflow functionality and project-state behavior.
- Support desktop and mobile through the existing right panel / mobile end-drawer path.

## Non-goals

- Redesign the GSD workflow itself.
- Redesign Superpower milestone behavior or backend project Superpower APIs.
- Add a second sidebar system or a separate workflow drawer.
- Auto-run GSD or Superpower commands when a mode is selected.

## Selected Approach

Extend the existing right-panel tab architecture. The right panel already owns tabs such as Todos, Review, Superpower, Markdown artifacts, and Browser tabs through `ReviewPanelMode` and `_ReviewPanel`. Add GSD as another first-class right-panel mode/tab. Keep Superpower in the same system and make both GSD and Superpower mode-aware, closable, restorable, and automatically selected when their corresponding app mode is activated.

This approach reuses existing sidebar layout, tab fallback behavior, the restore-tabs button, the desktop resize path, and the mobile end-drawer path.

## Architecture

The header mode toggle remains:

```text
Default -> GSD -> Superpower -> Default
```

Mode switching changes right-panel state instead of replacing the center landing with workflow controls:

- **GSD mode** opens the right sidebar, opens the GSD tab, and selects it.
- **Superpower mode** opens the right sidebar, opens the Superpower tab, selects it, and refreshes project Superpower state.
- **Default mode** returns to normal chat behavior and does not force GSD or Superpower tabs open.

The center area stays focused on chat. When a new chat is empty in GSD or Superpower mode, it shows a small non-actionable hint that workflow tools are available in the right sidebar.

## Component Design

### Right Panel Tab Model

Add a new `ReviewPanelMode.gsd` value.

Add app state for GSD tab visibility:

- `_gsdTabOpen`, alongside `_todosTabOpen`, `_reviewTabOpen`, and `_superpowerTabOpen`.
- A derived GSD availability flag, true when `_uiMode == TasteCodeUIMode.gsd`.

Update `effectiveReviewPanelMode(...)` so GSD participates in selected-mode validation and fallback selection. It should keep GSD selected when the tab is available and open, and fall back to another open tab when GSD is unavailable or closed.

### Right Sidebar Tabs

The right sidebar tab row should show:

- Todos when `_todosTabOpen` is true.
- Review when `_reviewTabOpen` is true.
- GSD when GSD is available and `_gsdTabOpen` is true.
- Superpower when Superpower is available and `_superpowerTabOpen` is true.
- Markdown artifact tabs when present.
- Browser tabs when present.

GSD and Superpower tabs are closable. Closing GSD sets `_gsdTabOpen = false`. Closing Superpower sets `_superpowerTabOpen = false`. If the selected tab is closed, `_selectFirstOpenRightPanelTab()` chooses the next available open tab.

The restore-tabs button should be able to restore:

- GSD when `_uiMode == TasteCodeUIMode.gsd`.
- Superpower when `_uiMode == TasteCodeUIMode.superpower` or `_projectSuperpower.active`.

### GSD Tab Content

Move the full current `_GSDProductBuilderLanding` experience into the GSD right-sidebar tab. The tab should include the current sections:

- Home
- New
- Improve
- Copy
- Progress
- Advanced

Preserve existing actions:

- Run generated `/gsd ...` prompts.
- Insert generated commands into the composer.
- Review roadmap.
- Check progress.
- Show planning-file status from the current project root.

Adapt the layout for a narrower right panel by using smaller padding, wrapping controls, and vertical scrolling. Content should not overflow at the minimum right-panel width or in the mobile end drawer.

### Superpower Tab Content

Keep using the existing `SuperpowerPanel` for Superpower content. Preserve current controls:

- Start brainstorming.
- Start Transformer mode.
- Request milestone.
- Approve review gate.
- Refresh project Superpower state.
- Show current milestone, status, evidence, and inline errors.

Mode switching to Superpower should open/select the Superpower tab and refresh project Superpower state as it does today.

### Center New-Chat Area

The center area should not show full GSD or Superpower action cards. In GSD or Superpower mode on an empty chat, it may show a small hint such as:

- `GSD tools are available in the right sidebar.`
- `Superpower workflow controls are available in the right sidebar.`

The hint is informational only. All actionable workflow controls belong in the right sidebar.

### Mobile Behavior

The mobile right-panel drawer uses `_buildReviewPanel()`, so the same GSD and Superpower tab behavior applies on mobile. When a mobile user switches to GSD or Superpower mode, the matching tab should be opened and selected in right-panel state. The user can then open the end drawer to use that tab.

The GSD tab must scroll cleanly at mobile drawer width.

## State and Data Flow

### GSD Mode Switch

When the header mode changes to GSD:

- Set `_uiMode = TasteCodeUIMode.gsd`.
- Set `_rightPanelVisible = true`.
- Set `_gsdTabOpen = true`.
- Set `_reviewMode = ReviewPanelMode.gsd`.
- Do not auto-run a GSD command.
- Do not replace the center chat with the GSD builder.

### Superpower Mode Switch

When the header mode changes to Superpower:

- Set `_uiMode = TasteCodeUIMode.superpower`.
- Set `_rightPanelVisible = true`.
- Set `_superpowerTabOpen = true`.
- Set `_reviewMode = ReviewPanelMode.superpower`.
- Refresh project Superpower state.

### Default Mode Switch

When the header mode changes to Default:

- Set `_uiMode = TasteCodeUIMode.defaultMode`.
- Do not force-close GSD or Superpower tabs.
- GSD is not visible because it is available only in GSD mode.
- Superpower may remain available if a project Superpower workflow is active.

### GSD Command Actions

GSD tab actions keep using existing callbacks:

- Run sends the generated `/gsd ...` prompt.
- Insert command inserts the prompt into the composer.
- Planning status derives from current project root file presence.

The GSD tab owns only local form state such as selected sub-mode, idea text, copy URL, copy feature, product type, depth, fidelity, and advanced details expansion.

### Superpower Actions

Superpower actions keep using existing project Superpower API methods:

- Start workflow.
- Start Transformer mode.
- Request milestone.
- Approve review gate.
- Refresh state.

## Error Handling and Edge Cases

- If Superpower state fails to load, keep existing inline error behavior in `SuperpowerPanel`.
- If GSD prompt execution fails, keep existing chat/runtime error behavior from sending prompts.
- If planning files cannot be read, GSD planning status should keep showing existing exists/missing status and should not block the tab.
- If the right panel is narrow, content should scroll or wrap instead of overflowing.
- If no right-panel tabs are open, show the existing empty right-panel tabs view.
- If GSD is closed while in GSD mode, the tab disappears; the restore button can restore it; switching away and back to GSD reopens/selects it.
- If Superpower is closed while Superpower mode is active, the tab disappears; the restore button can restore it; switching away and back to Superpower reopens/selects it.
- If a Superpower workflow is active while not in Superpower mode, the Superpower tab can remain available so workflow status stays visible.
- Below the desktop right-panel breakpoint, mode switching still updates the selected/open tab state. Display happens through the mobile/right drawer path.

## Testing Plan

Update or add Flutter tests for:

1. `effectiveReviewPanelMode(...)`
   - Keeps GSD selected when GSD is available and open.
   - Falls back when GSD is selected but closed.
   - Falls back when GSD is selected but unavailable.
   - Keeps existing fallback behavior for Todos, Review, Superpower, Markdown, and Browser tabs.

2. Mode-toggle behavior
   - Switching to GSD opens the right panel, opens the GSD tab, and selects it.
   - Switching to Superpower opens the right panel, opens the Superpower tab, selects it, and preserves existing Superpower refresh behavior.
   - Switching to Default does not force workflow controls into the center area.

3. Widget behavior where feasible
   - GSD tab appears in the right panel when GSD mode is active.
   - GSD tab does not appear in the right panel when Default mode is active.
   - Superpower tab appears when Superpower mode is active or a project Superpower workflow is active.
   - Empty GSD/Superpower center landing shows only an informational hint, not full workflow controls.
   - GSD content scrolls without overflow at right-panel widths.

## Acceptance Criteria

- GSD and Superpower workflow controls are displayed in right-sidebar tabs, not as full center landing features.
- Switching to GSD mode opens/selects the GSD right-sidebar tab.
- Switching to Superpower mode opens/selects the Superpower right-sidebar tab.
- GSD and Superpower tabs are closable and restorable when available.
- The full GSD Product Builder feature set remains available in the GSD tab.
- The existing Superpower workflow feature set remains available in the Superpower tab.
- The center area remains chat-focused and shows only a small mode hint on empty GSD/Superpower chats.
- Desktop and mobile use the same right-panel tab model.
- Relevant Flutter tests cover tab fallback, mode switching, and center landing behavior.
