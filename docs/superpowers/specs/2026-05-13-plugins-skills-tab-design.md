# Plugins Page Skills Tab Design

Date: 2026-05-13

## Summary

Move skill management out of the left sidebar and into the existing Plugins page as the real content for its Skills tab. The left sidebar will keep Plugins as the only entry point for plugin and skill management. The current standalone Skills page functionality will be preserved but restyled to match the plugin manager: top tabs, centered content, compact actions, search/filter controls, card-based lists, and detail views.

## Goals

- Remove the standalone Skills item from the left sidebar.
- Make Plugins the single sidebar entry point for both plugin and skill management.
- Replace the current empty Skills tab in `_PluginMarketplacePage` with the actual skills manager features.
- Preserve existing skills behavior: refresh, select, create, save, delete, copy, run in new chat, and add to current chat.
- Restyle skills management to align with the plugin manager UI.
- Keep plugin and skill loading/error/busy states separate.

## Non-goals

- Redesign the plugin manager itself beyond the changes needed to host skills.
- Change skill API models or backend/runtime behavior.
- Add new skill capabilities beyond the existing manager functions.
- Perform unrelated cleanup of the large `sidebar.dart` file.

## Existing Context

The Flutter UI currently has a standalone Skills sidebar action that opens `SkillsManagerPage`. The Plugins sidebar action opens `_PluginMarketplacePage`. `_PluginMarketplacePage` already has top-level tabs for Plugins and Skills, but the Skills tab currently renders an empty state. `SkillsManagerPage` contains the working skill management behavior, but its split-pane editor style does not match the newer plugin manager layout.

Relevant files include:

- `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
  - `_ProjectSidebar`
  - `_PluginMarketplacePage`
  - plugin manager styling helpers such as `_PluginTabButton`, `_PluginTopButton`, `_PluginFilterPill`, `_PluginErrorBanner`, `_PluginEmptyState`, and plugin card/detail widgets.
- `clients/flutter/tastecode_ui/lib/src/components/skills_manager_page.dart`
  - existing skill list/detail/editor behavior.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
  - standalone page visibility state and main-surface routing.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
  - sidebar adapter wiring and `_buildSkillsPage()` / `_buildPluginsPage()`.

## Navigation and Page Ownership

The left sidebar will remove the Skills action entirely. `_ProjectSidebar` should no longer render a Skills row, and the now-unused `onOpenSkills` callback should be removed from sidebar constructor plumbing.

The Plugins page becomes the owner of skill management. Clicking Plugins opens `_PluginMarketplacePage`, whose top tab bar remains Plugins and Skills. The Skills tab becomes the real skills management surface. Standalone Skills page routing should be removed once the combined Plugins page fully receives the skills state/actions. This includes removing `_skillsPageVisible` and `_buildSkillsPage()` if no other code path uses them.

The parent home state remains the source of truth for skills list, selected detail, loading flag, saving flag, and error text. `_PluginMarketplacePage` receives these values and callbacks through `_buildPluginsPage()`.

## Skills Tab Layout and Style

The Skills tab should visually match the plugin manager instead of the current split-pane manager:

- Use `tcConversationBackground` and the same centered max-width content shell as Plugins.
- Keep the same top tab bar: Plugins and Skills.
- Use compact top actions styled like `_PluginTopButton`.
- Use search/filter controls styled like plugin search and filter pills.
- Render skills as cards rather than a permanent left-list/right-editor split pane.

The Skills list view contains:

1. A centered header in the plugin manager style.
2. A search field with placeholder text `Search skills`.
3. Optional filter pills using existing skill metadata, such as source or editable/read-only status, when they can be implemented without new backend behavior.
4. Skill cards showing name, description, source label, editable/read-only status, and quick actions where appropriate.
5. Loading, empty, and error states styled like the Plugins tab.

Selecting a skill opens a plugin-manager-style detail view rather than keeping a split pane visible. The detail view includes:

- A back button to return to the Skills list.
- A header with skill name and metadata chips.
- Primary actions: Run and Add to chat.
- Secondary actions: Copy, Delete, Save, based on skill editability and current busy state.
- A markdown editor section styled as a card, preserving the existing `SKILL.md` editing workflow.

## Behavior and Data Flow

The existing skill manager behavior must be preserved:

- Opening the Plugins page should ensure skills can be displayed on the Skills tab. If skills are empty or stale, the existing `_loadSkills` path can be called in the same spirit as plugin refresh behavior.
- Selecting a skill calls `_selectSkill` and loads full `SkillDetail`.
- Creating a skill calls `_createSkill`.
- Saving markdown calls `_saveSkill`.
- Deleting a skill calls `_deleteSkill`.
- Copying a skill calls `_copySkill`.
- Running a skill calls `_runSkillInNewChat`.
- Adding a skill to the current chat calls `_addSkillToCurrentChat`.

The markdown editor should retain the existing synchronization semantics from `SkillsManagerPage`: sync editor content when the selected skill changes, but avoid overwriting unsaved edits during normal rebuilds. Read-only skills remain viewable and usable, but cannot be saved or deleted. Read-only skills can still be copied and used in chat.

## Error Handling and Loading States

Plugin and skill state must remain independent:

- Plugin refresh/toggle errors appear only in the Plugins tab or plugin detail.
- Skill list/detail/save errors appear only in the Skills tab or skill detail.
- Plugin busy state does not block skill actions.
- Skill loading/saving state does not block plugin actions.

In the Skills tab:

- Initial list loading shows a small spinner or plugin-manager-style loading card.
- Refresh/save/delete/copy buttons are disabled while the relevant skill operation is active.
- Errors appear as compact banners styled like `_PluginErrorBanner`.
- Empty states use plugin-manager-style empty messaging such as `No skills found.`
- If skill detail loading fails, the UI stays safe by showing the error banner and either retaining the previous selected detail if present or returning to the Skills list prompt.

## Testing and Validation

Validation should focus on navigation, preserved behavior, and styling consistency:

- Run Flutter static analysis for `clients/flutter/tastecode_ui`.
- Add or update widget tests only if nearby tests already cover these surfaces; otherwise analyzer/build validation is sufficient for this focused UI refactor.
- Manually verify:
  - The sidebar shows Plugins but no Skills item.
  - Plugins page opens with the Plugins tab.
  - Skills tab shows actual skills instead of the old empty state.
  - Search and available filters work for skills.
  - Selecting a skill opens the detail view.
  - Run, Add to chat, Copy, Save, and Delete remain wired.
  - Read-only skills cannot be saved or deleted.
  - Plugin manager behavior still works.
  - Return-to-chat behavior still works from plugin-related paths.

## Cleanup Scope

Remove unused sidebar skills callback plumbing. Remove standalone skills page visibility and builder code only after the combined Plugins page fully owns the Skills tab and no other code path depends on the standalone page. Remove `SkillsManagerPage` only if it is no longer reused after the refactor; otherwise keep it until a later cleanup. Avoid unrelated refactoring of the large `sidebar.dart` file.
