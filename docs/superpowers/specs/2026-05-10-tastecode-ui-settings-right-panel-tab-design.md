# TasteCode UI Settings Right-Panel Tab Design

Date: 2026-05-10

## Summary

Refactor TasteCode UI settings from a blocking popup into a first-class Settings experience inside the app shell. The Settings entry in the project sidebar should open a right-panel Settings tab on desktop/tablet and a full-screen settings experience on mobile. The primary success criterion is that users can find and edit common settings without understanding raw JSON.

## Goals

- Replace the primary settings popup with an integrated Settings tab in the existing right-panel tab system.
- Add a settings-specific navigation sidebar with friendly sections: General, Web UI, Permissions, Models / Providers, Plugins, and Advanced JSON.
- Provide friendly dedicated controls for all first-version sections where the app can map settings safely.
- Keep explicit Save and Reload behavior.
- Preserve access to the complete JSON settings structure through Advanced JSON.
- Keep the existing Plugins sidebar action/dialog separate while adding a plugin-related settings section.
- Support mobile with a full-screen Settings experience instead of the old popup.

## Non-goals

- Do not replace the existing plugin manager dialog.
- Do not redesign unrelated right-panel tabs such as Todos, Review, GSD, or AutoByTaste.
- Do not change the backend settings file format.
- Do not introduce autosave.
- Do not remove the recursive JSON editor; move it behind Advanced JSON.

## Current Context

The current Flutter settings UI lives in `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart` as `_SettingsDialog`. It is opened from `TasteCodeApp` via `_openSettingsDialog`, which calls `showDialog` and passes `RuntimeSettings?`, active permission mode, reload, and raw settings save callbacks.

The existing settings editor already supports:

- User and Project settings scopes.
- Per-scope raw JSON form maps.
- Recursive object/list editing.
- Boolean, text, number, and permission-mode controls.
- Reload and explicit Save settings actions.

The refactor should extract and reuse this behavior in a panel/page component rather than discarding it.

## Shell Integration

Settings becomes a first-class workspace panel rather than a blocking popup.

- The project sidebar footer Settings row opens the right panel, selects a new Settings tab, and keeps the left project sidebar and current chat/workspace context visible.
- The right-panel tab strip gains a closable Settings tab following the same availability/open/selected-state pattern used by existing right-panel tabs.
- If Settings is closed and the user clicks Settings again, the app reopens and selects the Settings tab.
- The old `_openSettingsDialog` path is replaced by an open-settings-tab shell action for primary settings access.
- Small sub-dialogs, such as Add setting, may remain modal because they are scoped editing affordances rather than the main settings experience.
- The existing separate Plugins sidebar action/dialog remains available. The Settings Plugins section can link to it but does not replace it.

## Responsive Behavior

Desktop/tablet Settings uses the existing right-panel system.

Mobile/small layouts use a full-screen settings experience instead of the old popup:

- Reuse the same settings content/state component.
- Collapse the settings section sidebar into a section picker/list.
- Show the selected section full-width.
- Keep Save and Reload visible through the mobile layout header or action area.

## Settings Layout

The Settings tab has a two-column layout on desktop/tablet:

1. A narrow settings sidebar/navigation column.
2. A main content area for the selected section.

The panel includes a header area with:

- Title: Settings.
- Active scope: User or Project.
- Backing file path when available.
- Save status or error text.
- Reload and Save settings actions.

The section list is:

1. General
2. Web UI
3. Permissions
4. Models / Providers
5. Plugins
6. Advanced JSON

User/Project scope selection remains globally available because current load/save behavior is scope-based. Switching sections must not lose unsaved edits. Switching scope should first collect and validate the current scope's local form state, matching the current dialog behavior.

## Friendly Section Controls

### General

General shows high-level context and safe summary controls:

- Current settings scope.
- User or Project settings file path.
- Basic runtime/settings status when available.
- Explanatory text about how User and Project settings interact.

### Web UI

Web UI exposes fields from `WebUISettings` with friendly controls:

- Host.
- Port.
- Any additional known Web UI fields currently represented by `WebUISettings`.

Port is validated as an integer before save. Invalid values show inline errors and block save.

### Permissions

Permissions exposes the permission mode as a selector with the existing supported values:

- `read-only`
- `workspace-write`
- `danger-full-access`

Dangerous permission mode must keep an explicit warning/confirmation before applying. The friendly selector writes to the same underlying form state as Advanced JSON.

### Models / Providers

Models / Providers shows active runtime provider/model information when available and surfaces provider/model choices already loaded by the app shell.

This section supports two related concepts:

- Runtime switching through existing provider/model APIs for active-session changes.
- Persistent provider/model settings through the settings form when those keys exist and can be mapped safely.

If a provider/model setting cannot be mapped safely for persistence, the UI should show the active runtime information and leave persistent edits to Advanced JSON.

### Plugins

Plugins remains primarily managed by the existing plugin manager dialog.

The Settings Plugins section includes:

- A concise explanation that plugin management is available through the existing manager.
- An Open Plugin Manager action wired to the existing plugin manager callback.
- Friendly controls for plugin-related settings only when those settings exist in JSON and can be mapped safely.

Settings does not replace or remove the separate Plugins sidebar action/dialog.

### Advanced JSON

Advanced JSON reuses the current recursive JSON/object/list editor from `_SettingsDialog`.

- It edits the same underlying per-scope form map as the friendly sections.
- It remains the complete escape hatch for settings not covered by friendly controls.
- Object/list add/remove behavior can keep small scoped dialogs such as Add setting.

## Save, Reload, and Validation

Settings keeps explicit save behavior.

- Users edit fields locally and click Save settings.
- Save serializes the selected scope's form map to formatted JSON and calls the existing raw settings save callback.
- Successful save keeps the Settings tab open and shows a saved status.
- Save validation failures stay inline and do not close the panel.
- Reload calls the existing settings reload callback and replaces local form state with fresh settings.
- If Reload would discard unsaved local edits, the UI should confirm before discarding them.
- Section-specific validation errors block save and identify the field or section that needs attention.

## Data Flow

The app shell opens Settings through a new shell action rather than `showDialog`.

1. Sidebar Settings click calls an open-settings-tab method.
2. The shell marks the Settings tab available/open, selects it in right-panel mode, and ensures the right panel is visible.
3. The shell passes settings dependencies into the Settings panel:
   - `RuntimeSettings?`
   - active permission mode
   - reload callback
   - raw settings save callback
   - provider/model choices and loading/error state where needed
   - provider/model switching callbacks where needed
   - plugin manager open callback
4. The Settings panel manages local unsaved edits by scope.
5. Save writes through the existing raw settings endpoint.
6. Reload replaces local state with the latest runtime settings.

## Component Boundaries

The current `_SettingsDialog` mixes modal layout, form state, JSON editing, scope switching, and save/reload behavior. The refactor should split it into focused units while staying compatible with the existing `part of '../../main.dart'` structure.

Proposed components:

- `_SettingsPanel`: top-level reusable settings experience for right-panel and mobile full-screen use.
- Settings form state helper/controller: owns selected scope, per-scope form maps, text controllers, collection, validation, reload replacement, and save serialization.
- `_GeneralSettingsSection`.
- `_WebUISettingsSection`.
- `_PermissionSettingsSection`.
- `_ModelProviderSettingsSection`.
- `_PluginSettingsSection`.
- `_AdvancedJsonSettingsSection`.
- Reusable field widgets for text, number, switch/boolean, select/dropdown, path/status/info rows.

Existing recursive JSON editor pieces should move under Advanced JSON. Existing plugin manager and server-control dialogs stay separate.

## Error Handling

- Load/reload failures show inline errors in the Settings tab.
- Save failures show inline errors and keep the tab open.
- Friendly sections leave unmapped settings untouched.
- If a friendly section cannot confidently map a setting, the UI explains that the setting remains available in Advanced JSON.
- Provider/model API failures use existing shell/provider error state and section-level messaging.
- Plugin manager load failures remain handled by the existing plugin manager flow.

## Testing Plan

Add or update Flutter widget tests for:

- Clicking sidebar Settings opens a right-panel Settings tab, not the main settings modal.
- Settings tab can be closed and reopened.
- The Settings tab shows the section navigation entries: General, Web UI, Permissions, Models / Providers, Plugins, Advanced JSON.
- User/Project scope switching preserves or validates local edits.
- Web UI host/port controls update the underlying settings form JSON.
- Permission controls update the underlying settings form JSON.
- Save calls the existing raw settings update path with the selected scope and formatted JSON.
- Reload refreshes local form state and confirms before discarding unsaved edits.
- Mobile/small layout opens a full-screen Settings experience.
- Existing Plugins action still opens the plugin manager separately.

## Acceptance Criteria

- Settings no longer opens as the primary blocking popup from the sidebar footer.
- Settings opens in the right-panel tab system on desktop/tablet.
- Settings opens as a full-screen settings experience on mobile/small layouts.
- Users can edit common settings through friendly controls without understanding raw JSON.
- Advanced JSON remains available for complete settings coverage.
- Save/Reload remain explicit.
- Existing plugin manager access remains separate and functional.
- The implementation is split into focused settings panel/state/section units rather than keeping all settings behavior inside the sidebar dialog.
