# Move Skills into Plugins Page Design

Date: 2026-05-13

## Summary

Move the Flutter UI skills manager out of the left sidebar and into the existing Plugins page as the real content for the Plugins page **Skills** tab. The sidebar will expose **Plugins** as the single entry point for both plugin and skill management. The Skills tab will preserve existing skill functionality while adopting the plugin manager visual language.

## Goals

- Remove the standalone **Skills** item from the left project sidebar.
- Make **Plugins** the only sidebar entry point for plugin and skill management.
- Replace the current empty Skills tab in `_PluginMarketplacePage` with the real skill manager feature set.
- Restyle skills management to look and behave like the plugin manager.
- Preserve existing skill operations: refresh, create, select, edit, save, delete, copy, run in new chat, and add to current chat.

## Non-goals

- Do not redesign the runtime skill API or data models.
- Do not change plugin behavior outside what is needed to host the Skills tab.
- Do not add unrelated refactors to the large `sidebar.dart` file.
- Do not add a new top-level sidebar entry or separate standalone page for skills.

## Current State

The Flutter UI currently has:

- `_ProjectSidebar` in `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart` with separate **Plugins** and **Skills** actions.
- `_PluginMarketplacePage` in `sidebar.dart` with existing top tabs for **Plugins** and **Skills**. The **Skills** tab currently renders an empty state.
- `SkillsManagerPage` in `clients/flutter/tastecode_ui/lib/src/components/skills_manager_page.dart` with the working skill CRUD/edit/run/copy/add-to-chat behavior.
- `_TasteCodeHomeState` in `taste_code_home.dart` with standalone page booleans for plugins, skills, and provider manager.
- `_TasteCodeHomeAdapters` in `taste_code_home_adapters.dart` with separate `_buildSkillsPage()` and `_buildPluginsPage()` methods.

## Proposed Architecture

### Navigation ownership

The sidebar will keep **Plugins** as the single entry point for both plugins and skills. The sidebar **Skills** action will be removed entirely from `_ProjectSidebar`, including the `onOpenSkills` callback and call sites where no longer needed.

Clicking **Plugins** opens `_PluginMarketplacePage`. Its existing top tabs remain the page-level navigation:

- **Plugins**: plugin marketplace and manager content.
- **Skills**: real skill manager content.

The separate standalone Skills page route should be removed from the main surface when it is no longer referenced. `_skillsPageVisible` and `_buildSkillsPage()` should be deleted if no other code path depends on them after moving the skills feature into `_PluginMarketplacePage`.

### State ownership

`_TasteCodeHomeState` remains the source of truth for skills data and actions:

- skills list
- selected skill detail
- loading flag
- saving flag
- error string
- refresh/select/create/save/delete/copy/run/add-to-chat handlers

`_buildPluginsPage()` will pass both plugin props and skill props into `_PluginMarketplacePage`. `_PluginMarketplacePage` becomes a combined manager surface, but it should not own long-lived skill state beyond local UI state such as search query, selected tab, selected skill id, or temporary editor contents.

## Skills Tab UI Design

The Skills tab will use the plugin manager visual language:

- `tcConversationBackground` page background.
- Existing top bar with **Plugins** and **Skills** tab buttons.
- Centered content with the same max-width shell used by the Plugins tab.
- Plugin-manager-style search field and filter pills.
- Card-based skill list instead of the current full-height split pane.
- Plugin-manager-style loading, empty, and error states.

### Skills list

The Skills tab list view should include:

1. Header text using the same visual treatment as the Plugins tab header.
2. Search field with placeholder `Search skills`.
3. Optional source/status filters when they can be implemented from existing skill metadata without changing APIs.
4. Skill cards with:
   - skill name
   - description
   - source label
   - editable/read-only badge
   - primary open/select behavior
   - quick actions for **Run** and **Add to chat** where practical

The Skills tab should show actual skills from the existing skills list, not the current `No skills found.` placeholder unless the filtered list is actually empty.

### Skill detail

Selecting a skill opens a plugin-manager-style detail view rather than a permanent split pane. The detail view should include:

- Back button labeled for returning to **Skills**.
- Header with skill name, description, source label, editable/read-only status, and path when available.
- Primary actions:
  - **Run**
  - **Add to chat**
  - **Copy** or **Copy to project** for read-only skills
  - **Delete** for editable skills
  - **Save** for editable skills
- Markdown editor section styled as a card-like plugin manager section.

The markdown editor should retain the behavior from `SkillsManagerPage`: sync when a new skill detail is selected, avoid overwriting unsaved edits except on selection change or refresh, and enforce read-only behavior for non-editable skills.

## Data Flow and Behavior

- Opening the Plugins page should make skills available for the Skills tab. If the skills list is empty or stale, use the existing `_loadSkills` path.
- Selecting a skill calls `_selectSkill` and loads `SkillDetail`.
- Creating a skill calls `_createSkill`.
- Saving markdown calls `_saveSkill`.
- Deleting calls `_deleteSkill` after confirmation.
- Copying calls `_copySkill`.
- Running a skill calls `_runSkillInNewChat`.
- Adding a skill to the current chat calls `_addSkillToCurrentChat`.

Plugin operations and skill operations should remain independent. A plugin refresh or toggle should not block skill actions, and skill loading or saving should not block plugin actions.

## Error Handling and Loading States

- Plugin errors stay scoped to plugin content.
- Skill errors appear only in the Skills tab or selected skill detail view.
- Initial skills loading shows a compact spinner or loading card in the Skills tab.
- Skill save/delete/copy/create actions disable relevant buttons while saving is active.
- Skill errors use a compact banner matching the plugin manager error style.
- Empty list and empty search states use plugin-manager-style empty states.
- If selected skill detail fails to load, show the skill error and keep the UI safe: retain previous detail when available or return to the Skills list prompt.

## Cleanup Plan

- Remove the sidebar **Skills** action.
- Remove unused `onOpenSkills` callback plumbing from `_ProjectSidebar` and adapter construction.
- Remove standalone skills page state and builder if unused after the combined Plugins page is wired.
- Remove `SkillsManagerPage` only if no longer referenced. If some temporary reuse is useful during implementation, it can remain until the new Skills tab fully replaces it.
- Keep changes focused on the combined manager and avoid unrelated cleanup.

## Testing Plan

Run Flutter validation for `clients/flutter/tastecode_ui`, at minimum static analysis. Add or update widget tests only if nearby test coverage already exists for these pages and can be extended without large scaffolding.

Manual verification checklist:

- Sidebar shows **Plugins** but no **Skills** item.
- Plugins page opens with the **Plugins** tab selected.
- **Skills** tab shows actual skills.
- Skills search and filters behave as expected.
- Selecting a skill opens a detail view.
- Run, add-to-chat, copy, save, and delete remain wired.
- Read-only skills cannot save or delete.
- Plugin manager behavior still works.
- Return-to-chat behavior still works from plugin-related paths.

## Acceptance Criteria

- There is no separate **Skills** item in the left sidebar.
- Skills management is accessible from **Plugins → Skills**.
- The Skills tab no longer renders a hardcoded empty state when skills exist.
- Existing skill features remain functional.
- The skills UI visually matches the plugin manager style closely enough to feel like part of the same page.
- Flutter analysis passes for the touched package.
