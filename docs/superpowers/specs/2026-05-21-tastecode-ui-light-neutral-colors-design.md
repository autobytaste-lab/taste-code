# TasteCode UI Light Neutral Colors Design

## Context

`tastecode_ui` already has centralized theme files in `clients/flutter/tastecode_ui/lib/src/design/tokens.dart` and `clients/flutter/tastecode_ui/lib/src/design/theme.dart`, plus many components that read `context.tcPalette`. Light mode currently mixes neutral text with decorative blue/yellow accents and a few direct light constants. The goal is to make the whole light-mode app suitable for a restrained neutral style: dark black for focused content and dark gray for unfocused content, while avoiding multiple decorative colors.

This design applies to the whole `tastecode_ui` light mode. Dark panel mode should remain visually unchanged except where shared code can be updated safely without changing dark colors.

## Goals

- Use a clear light-mode neutral hierarchy across the app.
- Make focused text and icons soft dark black.
- Make unfocused, secondary, placeholder, and disabled content dark gray variants.
- Remove decorative blue/yellow usage from normal light-mode text, icons, markdown, selected states, and component chrome.
- Preserve semantic colors only where color communicates state, risk, or result.
- Keep the implementation anchored in shared theme/palette behavior instead of scattered one-off overrides.

## Non-goals

- Do not redesign layout, spacing, typography scale, navigation, or component structure.
- Do not change the intended dark panel visual style.
- Do not remove all color from semantic states such as errors, success, warnings, diffs, and online/offline indicators.
- Do not add fragile screenshot-golden tests unless the project already has a reliable golden-test setup for this area.

## Chosen approach

Use a palette-first whole-app cleanup.

Update the light palette and adaptive helpers first, then sweep major components to remove direct decorative accent usage. This is preferred over patching components individually because future components that use the palette will inherit the same neutral behavior. It is also smaller than introducing a full new role API while still delivering the requested app-wide style.

## Theme architecture

The light palette should define this neutral hierarchy:

- `text`: soft dark black, `#111111`, for focused and primary labels, headings, selected text, active icons, and markdown body text.
- `conversationText`: the same focused dark black as `text`, so assistant/user messages and markdown default to the primary neutral color.
- `muted`: dark gray, approximately `#4b5563`, for secondary labels, inactive icons, helper text, metadata, unfocused tabs, and less-important markdown elements.
- `toolRunningText` and `toolDoneText`: gray, approximately `#6b7280`, for placeholder, disabled, and very low-emphasis tool/status text.
- background, surface, sidebar, line, and soft gray roles: neutral light grays only.
- semantic colors: remain available for meaningful state only.

`theme.dart` should continue applying `palette.text` to the base `TextTheme`. The default `IconThemeData` should continue using `palette.muted`, with active/focused icons opting into `palette.text`. Button text should be neutral unless a semantic state requires emphasis.

Adaptive helper colors such as selected fills and borders should avoid blue/yellow in light mode. Light selected states should use neutral soft gray fills and neutral borders. Dark panel selected behavior can keep its current accent treatment.

## Component migration scope

The implementation should sweep the whole `tastecode_ui` light-mode UI, prioritizing direct decorative accent usage and old light constants.

### Conversation and markdown

Assistant/user text, markdown headings, lists, block quotes, tables, code, links, tool summaries, ask cards, artifacts, workforce rows, and status rows should use the black/gray hierarchy. Markdown links and code should avoid decorative blue/yellow by default. If an interactive affordance is needed, prefer underline, border, weight, or neutral hover/pressed styling over additional colors.

### Composer

Input text, placeholder text, slash command popup, quick actions, attachment chips, skill chips, send/stop/settings icons, selected controls, and drag/drop borders should be neutral in light mode. Active and selected states should rely on weight, border, fill, and contrast rather than blue/yellow decoration. Drop-active may use a stronger neutral border/fill unless the state is treated as a warning or error.

### Navigation and panels

Sidebars, right sidebar tabs, headers, provider panels, settings panels, plugin panels, skills pages, review panels, marketplace cards, and server controls should replace decorative accent icons/text with `palette.text`, `palette.muted`, or the low-emphasis gray in light mode.

### Semantic exceptions

Red, green, and yellow may remain where they communicate status or risk:

- errors, destructive actions, failed tests, deletion diff markers, and offline states;
- success, online, done, addition diff markers, and healthy states;
- warnings, running/attention states, permission risk, and other meaningful caution states.

A color is not semantic merely because a control is selected, hovered, active, or branded. Those states should be neutral in light mode unless they also represent one of the state categories above.

## Interaction and visual state rules

Focused or active UI should use:

- `#111111` text/icon color;
- stronger font weight where existing components already support it;
- neutral selected fill or border;
- existing spacing, radius, and shadow patterns.

Unfocused or secondary UI should use:

- approximately `#4b5563` for labels, inactive icons, helper text, metadata, inactive tabs, and secondary markdown text;
- approximately `#6b7280` for placeholders, disabled controls, very low-emphasis tool/status details, and tertiary metadata.

Selected UI should avoid blue/yellow in light mode. Use neutral soft gray fill plus a slightly darker neutral border. Keep semantic color only when the selected state itself represents a semantic condition.

Interactive affordance should come from neutral text/icon color plus underline, border, hover/pressed fill, tooltip, or button shape. Links can remain clickable without being blue.

## Testing and acceptance

Automated checks:

- Run `flutter analyze` for `clients/flutter/tastecode_ui`.
- Run relevant Flutter tests if existing tests cover UI/theme behavior.
- Add or update focused theme/widget tests only when existing test structure can assert palette/theme values without fragile screenshots.

Manual acceptance:

- Launch `tastecode_ui` in light mode.
- Inspect the whole app: sidebar, conversation, markdown content, composer, right panels, provider/settings/plugin/skills/review panels, marketplace cards, and server controls.
- Confirm normal text and icons use the black/gray hierarchy.
- Confirm selected and active states are readable without decorative blue/yellow.
- Confirm semantic colors still appear only for meaningful errors, online/offline states, warnings/running states, diffs, and test/status indicators.
- Confirm dark panel mode remains visually unchanged.

## Risks and mitigations

- Some direct color constants may be scattered across large component files. Mitigate by searching for direct accent constants and updating only decorative light-mode usages.
- Removing blue from links can reduce perceived clickability. Mitigate with underline, neutral contrast, hover/pressed treatment, or existing interactive shape.
- Semantic and decorative color uses may look similar in code. Mitigate by reviewing each candidate usage against the semantic exception list before changing it.
- Broad component changes may accidentally affect dark mode. Mitigate by preserving dark-mode branches and using palette-driven changes where possible.

## Implementation boundary

This spec is focused enough for one implementation plan. The implementation should not expand into layout redesign, new theme-mode architecture, or unrelated component refactors.
