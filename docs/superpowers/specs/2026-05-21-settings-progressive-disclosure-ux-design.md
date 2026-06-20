# Settings Tab Progressive Disclosure UX Design

## Summary

Redesign the TasteCode settings tab so it stays clean, scannable, and safer to edit. The new UX keeps the existing category navigation and persistence paths, but changes each category page to show a compact status summary, the most common controls, and a collapsed **Advanced** area for technical or less-used settings.

The design targets all settings categories: Profile, Notifications, Security, Agents, Providers, Runtime, Remote Access, and Advanced.

## Goals

- Keep advanced settings hidden behind category-level **Advanced** disclosures by default.
- Make each category scannable in about three seconds with bold headers, distinct icons, and compact status chips/cards.
- Remove bulky bottom-oriented save flows from the primary right-sidebar settings experience.
- Auto-save only safe controls such as toggles and dropdowns.
- Keep explicit local Apply/Save/Run actions for text-heavy, sensitive, or operational changes.
- Preserve existing settings APIs, save callbacks, parse-error recovery, provider flows, and Tailscale/session operations.

## Non-goals

- Do not replace the current two-column category navigation with a new settings home.
- Do not rewrite the settings backend or persistence API.
- Do not make raw JSON or provider/API-key editing auto-save while the user types.
- Do not remove any existing setting; every current setting must remain reachable.

## Current context

The settings UI already has `_SettingsDialog`, `_SettingsCategory`, category navigation, category content builders, structured settings save callbacks, provider settings components, Tailscale controls, session persistence controls, and raw settings editing. A recent settings IA plan introduced the two-column category model. This design builds on that model rather than replacing it.

`sidebar_settings.dart` is already large. The implementation should improve local structure with focused reusable helpers and avoid adding more one-off layout code than necessary.

## Architecture and information architecture

`_SettingsDialog` remains the settings container. `_SettingsCategory` remains the category model. Existing save callbacks remain the persistence layer. The redesign is a presentation and interaction update, not an API rewrite.

Each category page follows one consistent layout:

1. **Category hero**
   - Icon, bold title, short description.
   - Optional category-level save/status chip such as `Saved`, `Saving…`, `Error`, or `Needs apply`.

2. **Summary row**
   - One to three compact status cards or chips.
   - Examples: `Providers: 2 enabled`, `Agents: 3 lanes`, `Remote Access: Off`, `Advanced: JSON available`.

3. **Common controls**
   - Three to five controls or actions users are most likely to need.
   - Safe toggles and dropdowns can auto-save inline.
   - Text-heavy, sensitive, or operational controls use small explicit local actions.

4. **Advanced disclosure**
   - Collapsed by default.
   - Contains the category-specific technical fields listed in the content mapping below, including raw JSON, operational tools, monitor internals, migration/restore actions, and detailed provider/runtime forms.

The existing two-column category list plus content area stays in place, including responsive compact behavior.

## Component boundaries

Introduce small reusable presentation helpers in `sidebar_settings.dart` first. They can be extracted later if the file is split, but the initial implementation should avoid a broad file reorganization.

Recommended helpers:

- `_SettingsCategoryHero`: renders icon, title, description, and optional status chip.
- `_SettingsSummaryGrid` and `_SettingsSummaryTile`: render compact at-a-glance status items.
- `_SettingsControlCard`: wraps a common setting with icon, title, subtitle, and trailing control/action.
- `_SettingsAdvancedDisclosure`: provides one consistent collapsed panel style for technical settings.
- `_SettingsInlineSaveIndicator`: shows saving, saved, or error feedback near a control or category header.

Category builders should become easy to scan: hero, summary, common controls, advanced disclosure. Existing specialized widgets such as `_ProviderSettingsPanel`, Tailscale cards/forms, session persistence sections, and raw settings editors remain as inner content instead of being rewritten wholesale.

## Saving behavior and data flow

### Safe inline auto-save

Safe toggles and dropdowns in the common-control area auto-save immediately through existing structured settings save paths. While saving, the affected control should show local feedback or disable briefly. On success, the category or control shows a compact `Saved` state. On failure, show a local error near the affected control or category header.

### Explicit apply for risky or text-heavy changes

The following keep explicit small Apply/Save/Run actions:

- text inputs and numeric inputs;
- provider configuration;
- API key fields;
- raw JSON or tree-style settings editing;
- Tailnet technical configuration;
- session migration and restore actions;
- monitor internals and other operational controls.

This prevents accidental writes from partially typed values and keeps risky operations intentional.

### Primary right-sidebar save UX

The embedded settings tab should not rely on a bulky bottom or header `Save settings` button as the primary path. Reload can stay as a compact icon/action. Local Apply/Save buttons remain inside advanced sections or risky forms. The non-embedded dialog may keep its current global save button only to preserve the existing modal workflow; it must not be introduced into the primary right-sidebar tab UX.

### Existing persistence paths

The implementation should reuse existing callbacks and helpers, including structured settings saves, raw settings saves, provider saves, Tailscale actions, and session persistence actions. Parse-error behavior must remain intact.

## Category content mapping

### Profile

Main view:
- scope selector;
- settings path/status summary;
- permission mode summary.

Advanced:
- raw scope/path details;
- links or affordances to full JSON access.

### Notifications

Main view:
- `showProviderAndModel` inline-saving toggle;
- other lightweight display preferences if present.

Advanced:
- lower-level display/debug preferences that are not frequently changed.

### Security

Main view:
- permission mode summary;
- privacy/trust summary.

Advanced:
- raw permission/config fields;
- sensitive settings that should not auto-save from partial text input.

### Agents

Main view:
- team isolate-workspace toggle;
- privacy dropdown;
- lane count and timeout summaries.

Advanced:
- default provider/model/base URL/responsibility/complexity text fields;
- full team-agent tuning.

### Providers

Main view:
- provider summary chips/cards;
- enabled/selected status;
- safe shortcuts for provider enablement if supported.

Advanced:
- existing `_ProviderSettingsPanel` for full provider, model, API-key, and priority configuration with explicit save behavior.

### Runtime

Main view:
- monitor enabled toggle;
- runtime/session status summary;
- refresh action.

Advanced:
- coordinator URL;
- runtime ID;
- monitor name;
- snapshot interval;
- queue size;
- session migration and restore actions.

### Remote Access

Main view:
- Tailscale enabled toggle;
- runtime API and monitor serving summary;
- status refresh action.

Advanced:
- hostname;
- state directory;
- client ID;
- tags;
- listen port;
- admin API;
- funnel;
- policy and inventory details.

### Advanced

Main view:
- concise warning and summary that this category contains raw settings and expert controls.

Content:
- raw JSON/tree editor;
- parse-error recovery path;
- expert settings not better represented in a focused category.

The Advanced category must remain reachable even when structured settings parsing fails.

## Error handling

- Parse errors must not block access to the Advanced category.
- Inline-save failures show a compact local error near the affected control or category header.
- If an advanced field has a validation issue while the disclosure is collapsed, the collapsed row shows an error indicator.
- Risky actions keep explicit loading and error states.
- The UI should not silently discard failed auto-saves. If reverting is safe and supported, revert; otherwise keep the selected value visibly marked with an error.

## Testing strategy

Update Flutter widget tests around the settings tab. The tests should verify:

- settings still opens as a right-sidebar tab;
- all categories remain reachable;
- each category shows a hero/header and summary content;
- advanced disclosures are collapsed by default and expandable;
- safe toggles/dropdowns no longer require a bulky bottom save button in the embedded settings tab;
- raw JSON / Advanced remains reachable during parse-error states;
- provider and Tailscale specialized flows remain reachable;
- inline save feedback appears for safe controls, including failure feedback where testable.

Backend tests are not required unless implementation changes backend behavior, which this design avoids.

## Acceptance criteria

- Users can identify a category's purpose and current status within about three seconds from the icon, bold title, and summary chips/cards.
- Common controls appear before technical fields.
- Less-used technical settings are hidden in collapsed Advanced disclosures by default.
- Safe toggles and dropdowns save inline with visible feedback.
- Text-heavy, sensitive, and operational changes use small explicit local actions.
- Existing settings persistence paths remain intact.
- Parse-error recovery remains available through Advanced.
- Every existing setting remains reachable.
