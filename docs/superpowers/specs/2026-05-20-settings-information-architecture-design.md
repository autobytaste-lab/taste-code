# Settings Information Architecture Redesign

## Context

TasteCode UI currently presents settings in a single long settings surface implemented mainly in `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`. The existing dialog includes user/project scope selection, structured runtime settings, provider configuration, monitor/runtime controls, session persistence, Tailscale remote access, and an Advanced JSON editor. This gives power users access to everything, but the single scrollable list can overwhelm users and mixes beginner-facing preferences with technical controls.

This design reorganizes the settings tab into a compact two-column layout with clear information architecture, short labels, switches, inline editing, and minimal dropdowns.

## Goals

- Group settings logically so users are not overwhelmed.
- Use a two-column layout: navigation on the left, selected settings on the right.
- Keep labels and micro-copy short and self-explanatory.
- Prefer compact switches, inline fields, status pills, and concise action buttons over heavy explanatory text.
- Preserve existing settings data flow and save behavior.
- Keep Advanced JSON as a full first-class section for power users.

## Non-goals

- Do not redesign the entire TasteCode shell or sidebar.
- Do not add new backend settings APIs for this redesign.
- Do not remove existing advanced configuration capabilities.
- Do not perform unrelated refactoring outside the settings surface.

## Recommended approach

Use a user-friendly information architecture with real sections:

- Profile
- Notifications
- Security
- Agents
- Providers
- Runtime
- Remote Access
- Advanced

This approach gives TasteCode a familiar product settings shape while keeping TasteCode-specific controls discoverable. Profile, Notifications, and Security should be real sections in the UI. If a section has limited backend-backed settings today, it should show safe display-only or local UI-backed rows rather than placeholder-only content.

## Layout

The existing `_SettingsDialog` and embedded settings panel should become a settings workspace:

- A top header keeps the current context and actions, including reload/save where appropriate.
- The user/project scope switch remains visible because it affects where settings are saved.
- The main body uses two columns on desktop-sized surfaces:
  - Left: compact vertical navigation with icons, short labels, and selected state.
  - Right: only the selected category content.
- On narrow surfaces, the navigation may collapse into a compact horizontal selector or dropdown-style category selector.

The layout change should not alter runtime API contracts. It should only reorganize how existing settings are exposed.

## Category content

### Profile

Profile is a lightweight local/workspace identity section. It should show current scope, relevant settings path, workspace identity if available, and inline editable fields only when they are backed by existing state or safe local UI preferences. Avoid adding fake account-management behavior.

### Notifications

Notifications should be a real section for concise UI notification preferences. It may include safe local/UI-level switches such as status visibility or message feedback preferences if backed by existing state. If no editable setting is available yet, show concise current-state rows and avoid long placeholder copy.

### Security

Security focuses on trust and safety controls. Include permission mode, cloud/privacy posture, secret status summaries, and remote access safety cues. Use short labels such as `Permission mode`, `Cloud use`, and `Secrets`. Avoid long warnings unless an error or unsafe state needs attention.

### Agents

Agents maps to current Team Agents settings. Present controls in compact grouped rows:

- Lane count
- Isolate workspace
- Privacy
- Timeout
- Default provider
- Default model
- Default base URL
- Default responsibility
- Default complexity

Use switches for booleans, inline text fields for text/numeric settings, and minimal dropdowns only where constrained choices already exist.

### Providers

Providers embeds the existing provider manager panel. It should remain a dedicated section because provider setup is a major TasteCode workflow. The section should use concise surrounding micro-copy and preserve existing save/fetch behavior.

### Runtime

Runtime combines monitor/runtime settings and session persistence. It should use compact switches, status pills, and action buttons. Session persistence actions such as refresh, migrate, and restore remain available, but the layout should reduce dense text.

### Remote Access

Remote Access contains the existing Tailscale configuration, status, inventory, and policy preview. The section should surface enablement, status, secrets, serving options, and safety cues with concise rows and cards.

### Advanced

Advanced remains a full navigation section. It contains the existing Advanced JSON editor and add/remove setting controls for power users. It must remain reachable even if structured settings are disabled by a parse error.

## Component design

Add a small category model, likely an enum such as `_SettingsCategory`, with labels, icons, descriptions, and section metadata.

Split rendering into focused helpers so `sidebar_settings.dart` becomes easier to reason about while staying within the current file/part structure unless a later implementation plan chooses a safe extraction:

- `_buildSettingsNavigation`
- `_buildSelectedSettingsCategory`
- `_buildProfileSettings`
- `_buildNotificationSettings`
- `_buildSecuritySettings`
- Existing structured rendering reused for Agents, Providers, Runtime, Remote Access, and Advanced where practical

Add compact reusable widgets where useful:

- Toggle rows
- Inline setting rows
- Status pills
- Short section headers
- Compact action rows

These components should have clear dependencies and avoid reaching into unrelated state directly when parameters can be passed in.

## Data flow and saving

- Existing state and controllers remain the source of truth.
- Selected category is local UI state only.
- Structured workspace/runtime settings continue saving through `WorkspaceSettingsPatch`.
- Advanced JSON continues saving through `onSaveRawSettings`.
- Provider settings continue using the existing provider save path.
- Profile, Notifications, and Security must not invent backend fields. Editable controls in those sections must either use existing state/settings or safe local UI state.

## Error handling

- Preserve current parse-error behavior.
- If settings JSON has a parse error, structured sections show a concise error and disable controls that depend on parsed structured settings.
- Advanced remains available during parse errors so users can fix raw settings.
- Save and reload errors should remain visible near the selected section or shared footer.
- Disabled controls should use short helper copy rather than long paragraphs.

## Testing plan

Update Flutter widget tests to verify:

- Opening settings shows the left navigation.
- Switching categories updates the right content.
- Advanced JSON remains reachable.
- Existing provider settings controls still render.
- Structured controls disable when parse errors are present while Advanced remains available.
- Key labels use the new concise category names.

## Acceptance criteria

- Settings no longer presents all categories as one long primary scroll by default.
- Desktop settings uses a two-column navigation/content layout.
- Left navigation contains Profile, Notifications, Security, Agents, Providers, Runtime, Remote Access, and Advanced.
- Advanced JSON remains a first-class nav section.
- Existing save/reload/provider/Tailscale/session functionality remains available.
- The UI favors switches, inline editing, short labels, and compact status pills.
- Tests cover category navigation and Advanced JSON reachability.
