# Plugin Right-Panel Compact Layout Design

Date: 2026-05-12
Status: Approved design direction; pending written-spec review

## Summary

Define a visual UI/UX standard for plugin tabs in the existing TasteCode right panel. The standard is a **Guided Compact Dashboard**: consistent enough that plugin tabs feel familiar, but flexible enough for mixed plugin content such as actions, status, inputs, results, logs, and advanced options.

This design is a visual/layout rule only. It does not introduce a new plugin API, runtime schema, command type, or mobile-first redesign.

## Goals

- Make plugin tabs easy to use in a desktop right-panel space.
- Keep the interface simple, tiny, compact, and low-noise.
- Support mixed plugin content in one common layout pattern.
- Keep primary actions visible and quick to reach.
- Hide verbose details, logs, and advanced controls behind collapsible sections.
- Preserve flexibility so plugins can skip or reorder sections when justified.

## Non-Goals

- Create a new plugin registration API or schema.
- Redesign the right-panel tab strip.
- Add new runtime command types.
- Prioritize mobile or narrow drawer behavior.
- Produce browser mockups as part of this design.

## Existing Context

The Flutter UI already has a right-panel system with grouped tabs. Plugin tabs are represented as right-sidebar tab descriptors and grouped under `Plugins`. The relevant existing surfaces include:

- `clients/flutter/tastecode_ui/lib/src/components/right_sidebar.dart`
- `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_right_panel.dart`
- `clients/flutter/tastecode_ui/lib/src/domain/right_panel_protocol.dart`

The compact plugin layout rule should fit inside the existing plugin tab content area and reuse the current tab selection, close, restore, and refresh behavior.

## Design Approach: Guided Compact Dashboard

Each plugin right-panel tab should be arranged as a compact dashboard with four layers:

1. Tiny header row
2. Primary actions row
3. Dense collapsible sections
4. Compact state feedback

The order is recommended, not mandatory. Plugin tabs can skip sections they do not need or reorder sections when the plugin's purpose makes another order clearer.

## Layout Structure

### 1. Tiny Header Row

Target height: **32-40 px**.

The header should contain:

- Plugin icon and compact title on the left.
- One-line status in the middle, such as `Ready`, `Running…`, `3 results`, or `Needs input`.
- Tiny utility buttons on the right, such as refresh, copy, open externally, or overflow menu.

Rules:

- Plugin title truncates instead of wrapping.
- Status is short and muted unless it needs attention.
- Icon-only buttons must have tooltips and semantic labels.
- Long descriptions do not belong in the header.

Example:

```text
[⚡ Voice]  Ready · 2 files selected              [⟳] [↗] [⋯]
```

### 2. Primary Actions Row

The primary action row contains the 1-4 actions users need most.

Button rules:

- Obvious utility actions can be icon-only, such as refresh, copy, or open.
- Important actions should use icon plus a very short label when space allows, such as `▶ Run` or `＋ Add`.
- Ambiguous actions should use short text or icon plus label, not icon-only.
- Destructive actions should be visually quieter by default but clear on hover/focus and confirmation.

Example:

```text
[▶ Run] [＋ Add] [Copy] [⚙]
```

### 3. Dense Collapsible Sections

Plugin content should be organized into compact collapsible sections.

Recommended sections:

- `Status`
- `Inputs`
- `Results`
- `Logs`
- `Advanced`

Default behavior:

- `Status`: open by default.
- `Inputs`: open only when required for use.
- `Results`: opens after the first result exists.
- `Logs`: collapsed by default.
- `Advanced`: collapsed by default.

Section rules:

- Section headers are one line.
- Collapsed sections show a short summary/count when useful.
- Logs and advanced options start collapsed.
- Results can stay open after an action runs.
- Inputs remain open when user configuration or correction is required.
- Expanded/collapsed state should be preserved while the tab remains open.

### 4. Compact State Feedback

Plugin tabs should avoid noisy layout changes. Prefer:

- One-line status updates.
- Small badges or counts.
- Short result summaries.
- Expandable details.
- Tooltips for secondary explanations.

Avoid:

- Large banners for normal success states.
- Long helper paragraphs in the default view.
- Multiple rows of always-visible buttons.
- Forcing logs open on every action.

## Interaction Behavior

### Tab Opening and Selection

Plugin tabs keep the existing right-panel behavior:

- Plugin tabs appear in the `Plugins` group.
- Selecting a plugin tab shows its compact dashboard.
- Closing and restoring plugin tabs follows the existing right-sidebar behavior.
- This rule does not change how plugin tabs are registered or selected.

### Action Flow

When a user presses a plugin action:

1. The pressed action gives immediate feedback, such as disabled or running state.
2. Header status updates to a short state such as `Running…`.
3. The relevant section opens automatically:
   - `Results` opens after successful output.
   - `Logs` opens for verbose/debug output only when the user asks or when an error needs details.
   - `Inputs` remains open when user correction is needed.
4. Primary actions remain reachable after results appear.

## Empty, Loading, Success, and Error States

Each plugin tab should provide compact states:

- Empty: one sentence plus one primary action.
- Loading: one-line progress; avoid large spinners unless necessary.
- Success: short confirmation plus next action.
- Error: short message plus retry/details actions.

Recommended error pattern:

```text
Status: Failed · permission denied
[Retry] [Details]
```

Error rules:

- Show a short human-readable message first.
- Keep full logs/details collapsed unless the user opens them.
- Provide a retry button when the action can be repeated.
- Keep user input visible when the error requires correction.
- Risky or destructive actions should ask for confirmation in a compact dialog or inline confirmation row.

## Accessibility Rules

Compact UI must remain accessible:

- Icon-only buttons must have tooltips and semantic labels.
- Buttons need clear focus states.
- Color cannot be the only status signal; pair color with text or badges.
- Click/tap targets should remain reasonable even when the visual style is tiny.
- Truncated labels should reveal full text through tooltip.

## Testing and Review Checklist

A plugin tab follows the compact layout rule when:

- It fits in the desktop right panel without horizontal scrolling.
- The primary action is visible without scrolling.
- Header status fits on one line.
- Icon-only actions have tooltips and semantic labels.
- Logs and advanced options start collapsed.
- Error state shows a short message plus retry/details actions.
- Keyboard focus reaches header actions, primary actions, sections, and inputs.
- Long plugin names, long result titles, and many actions truncate or collapse gracefully.

## Implementation Planning Notes

The later implementation plan should identify existing right-panel/plugin content components and decide whether to codify this as:

- shared plugin layout widgets,
- documentation-only design guidance,
- or a combination of shared widgets plus checklist documentation.

The plan should not add a new plugin API unless a later approved design changes the scope.
