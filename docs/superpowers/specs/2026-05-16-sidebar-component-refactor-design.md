# Sidebar Component Refactor Design

## Goal

Refactor `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart` into smaller, focused component files so the sidebar, settings, project history, add-project dialog, resize handle, and plugin marketplace code are easier to maintain and scale.

This is a strict refactor. It must not intentionally change visible UI, copy, layout, interactions, validation, or runtime behavior.

## Current Context

`sidebar.dart` is roughly 7,000 lines and currently mixes several responsibilities:

- Top-level project sidebar composition.
- Standalone chat and project history rows.
- Sidebar controls such as action rows, search, headers, hover reveal, and resize handle.
- Settings footer, settings dialog, settings form controls, and settings helper functions.
- Add-project dialog and validation UI.
- Plugin marketplace page, filters, detail views, MCP/OAuth controls, marketplace helper widgets, and plugin helper functions.

The Flutter UI uses a shared `tastecode_ui.dart` library with `part` files. The refactor should keep that architecture and add focused part files under `clients/flutter/tastecode_ui/lib/src/components/`.

## Selected Approach

Use a feature-area split with light boundary cleanup.

This approach preserves the existing private symbols and `part`-library structure while moving code into files that match real responsibilities. It gives a large maintainability improvement without the behavior risk of a deeper component redesign.

Rejected alternatives:

- Mechanical line-range extraction: lower risk, but it would preserve unclear boundaries and provide less long-term value.
- Domain-style redesign with reusable public widgets: potentially cleaner long-term, but too much API churn for a strict no-behavior-change refactor.

## File Boundaries

Add new `part` declarations in `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart` near the current sidebar component declaration.

Proposed files:

- `components/sidebar.dart`
  - Keep `_ProjectSidebar` as the top-level sidebar composition and filtering entry point.
  - Keep performance probe recording and high-level callback wiring here.

- `components/sidebar_controls.dart`
  - `_SidebarAction`
  - `_SidebarSearchField`
  - `_SidebarSectionHeader`
  - `_HoverReveal`
  - `_SidebarResizeHandle` and its state

- `components/sidebar_history.dart`
  - `_StandaloneChatRow`
  - `_ConversationStatusLine`
  - `_sidebarConversationStatusLabel`
  - `_sidebarConversationStatusColor`
  - `_sidebarConversationStatusIcon`
  - `_ProjectHistoryTree` and its state
  - `_ProjectHistoryRow` and its state

- `components/sidebar_projects.dart`
  - `_ProjectRow` and its state
  - `_AddProjectDialog` and its state

- `components/sidebar_settings.dart`
  - `_SettingsFooter`
  - `_SettingsSection`
  - `_SettingsDialogSection`
  - `_SettingsDialog` and its state
  - Settings form widgets such as `_SettingsFormTextField`, `_SettingsScopeChip`, `_SettingsMiniButton`, `_SettingsCompactSaveButton`, `_SettingsPathHint`, `_SettingsInlineMessage`, and `_SettingsMetaPill`
  - Settings value helpers such as `_SettingsValueType`, `_SettingsAddedValue`, `_normalizeSettingsValue`, `_splitSettingsList`, `_settingsControllerKey`, `_settingsPathLabel`, and `_settingsFieldTitle`

- `components/plugin_marketplace_page.dart`
  - `_PluginMarketplaceTab`
  - `_PluginAvailabilityFilter`
  - `_PluginBuilderFilter`
  - `_PluginMarketplacePage` and its state
  - Page-level marketplace orchestration that owns tab/filter/selection state

- `components/plugin_marketplace_widgets.dart`
  - `_PluginMcpGuideDialog` and its state
  - Plugin marketplace leaf/detail widgets, including detail cards, metadata rows, buttons, hero/banner widgets, filters, install controls, and empty/error states
  - Plugin helper item classes and helper functions currently used by the marketplace rendering

All extracted files remain `part of '../tastecode_ui.dart';`. Symbols can stay private because all parts share one library scope.

## Component Boundary Rules

The refactor should preserve existing class names unless a name becomes misleading after extraction. Existing keys, icons, tooltips, padding, labels, and callback behavior must remain unchanged.

`_ProjectSidebar` remains responsible for:

- Receiving projects, standalone chats, history maps, expanded/loading sets, search controller/focus node, settings, and callbacks.
- Recording sidebar build performance through `ChatPerformanceProbe`.
- Computing search query filtering for standalone chats and project histories.
- Composing child widgets and passing existing callbacks through.

Settings remain self-contained in `_SettingsDialogState`. Extraction must not alter controller lifecycle, save behavior, validation behavior, section switching, or initial Tailscale-section behavior.

Plugin marketplace state remains self-contained in `_PluginMarketplacePageState`. Extraction must not alter filters, tabs, install controls, OAuth/connect controls, guide dialogs, or detail rendering.

Light cleanup is allowed only when it improves boundaries without changing behavior. Examples:

- Private immutable callback/config holder classes may be introduced if they clearly reduce long constructor signatures.
- Helper functions may move with the feature area that uses them.
- Comments may be updated to describe the new file responsibility.

The refactor should avoid:

- Public API changes.
- UX polish or layout changes.
- Renaming symbols for style only.
- Moving state ownership between parent and child components.
- Adding direct imports to part files.

## Data Flow and Dependencies

Data flow remains unchanged.

`TasteCodeHome` and its adapter files continue constructing sidebar-related widgets through the shared `tastecode_ui.dart` library. Existing references from files such as `taste_code_home_adapters.dart`, `taste_code_home_projects_attachments.dart`, `taste_code_home_shell.dart`, and `review_panel.dart` should continue to resolve after new part declarations are added.

All model and package dependencies continue to come through `tastecode_ui.dart`. New component files should not import packages directly.

## Error Handling

Error handling remains unchanged:

- Settings errors continue to render through the existing settings dialog/banner/message widgets.
- Plugin marketplace errors continue to render through existing plugin error and empty-state widgets.
- Add-project validation errors continue to be handled by `_AddProjectDialogState`.
- Sidebar history loading, empty, and no-match states continue to use the existing UI.

## Testing Strategy

This is an organizational refactor, so tests should verify preservation rather than new behavior.

Required checks:

- Run Dart formatting for changed Flutter files.
- Run Flutter analysis for `clients/flutter/tastecode_ui`.
- Run relevant Flutter tests that cover sidebar, settings, plugin marketplace, add-project, and app shell behavior.

Additional narrow regression tests may be added only if extraction reveals an untested breakage risk. New tests must not assert intentional behavior changes.

## Rollout Plan

Implementation should proceed incrementally:

1. Add the new part files and declarations.
2. Move sidebar controls and resize handle.
3. Move chat/project history rows and status helpers.
4. Move project row and add-project dialog.
5. Move settings components and helpers.
6. Move plugin marketplace page state and marketplace widgets/helpers.
7. Format, analyze, and test.
8. Make only compile/test-fix adjustments needed to preserve behavior.

## Acceptance Criteria

The refactor is complete when:

- `sidebar.dart` is significantly smaller and focused on top-level sidebar composition.
- Plugin marketplace code is no longer inside `sidebar.dart`.
- Settings, add-project, resize-handle, sidebar-control, and history code live in focused files.
- Existing visible UI and behavior are intentionally unchanged.
- Existing relevant Flutter tests pass, or any failures are documented as pre-existing or unrelated.
- The implementation plan treats this as a strict refactor rather than a UX redesign.
