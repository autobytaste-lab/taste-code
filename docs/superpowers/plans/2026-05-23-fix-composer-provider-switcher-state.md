# Fix Composer LLM Provider Switcher State Drift

Date: 2026-05-23
Status: Draft
Owner: TasteCode UI / Runtime

## Problem

The provider selector shown below the composer (`Switch LLM provider`) can display providers that have been disabled in the Brain/provider configuration UI.

This creates confusing state drift:

- Brain provider settings say a provider is disabled.
- Composer provider switcher still shows that provider as selectable.
- Users can believe the disabled provider is still active or available for chat.
- The active runtime/brain provider and composer provider state may disagree after settings changes.

## Current Likely Cause

The UI appears to maintain separate provider state paths:

1. **Brain/provider settings state**
   - Managed through provider settings UI and workspace/runtime settings.
   - Relevant files:
     - `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
     - `clients/flutter/tastecode_ui/lib/src/components/sidebar_settings.dart`
     - `clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart`
     - `go/internal/config/workspace_settings.go`
     - `go/internal/webui/provider_handlers.go`
     - `go/internal/webui/settings_handlers.go`

2. **Composer provider choices state**
   - Used by the bottom composer switcher.
   - Relevant files:
     - `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
     - `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
     - `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
     - `clients/flutter/tastecode_ui/lib/src/components/composer_footer.dart`
     - `clients/flutter/tastecode_ui/lib/src/components/composer_menus.dart`
     - `clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart`
     - `clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart`

`TasteCodeHome` keeps composer provider choices separately:

```dart
List<RuntimeProviderChoice> _providerChoices = const [];
```

If this list is loaded from runtime provider discovery or model suggestions without applying the enabled/disabled state from Brain/provider settings, disabled providers will continue to appear in the composer switcher.

## Goal

Make the composer `Switch LLM provider` menu reflect the same effective provider state as the Brain/provider configuration UI.

Disabled providers should not appear as normal selectable providers in the composer provider switcher.

## Desired UX

### When a provider is disabled

- It should no longer appear as a selectable provider in `Switch LLM provider`.
- If it was previously selected in the composer, the composer should automatically fall back to a valid enabled provider.
- Prefer fallback order:
  1. Active Brain/runtime provider if enabled.
  2. Current workspace default provider if enabled.
  3. First enabled provider in provider list.
  4. No provider selected, with a clear disabled/empty state message.

### When all providers are disabled

Composer should show an empty/blocked provider state, for example:

> No enabled LLM providers. Enable a provider in Settings.

It should not silently keep a disabled provider selected.

### When provider settings are saved

The composer provider list should refresh immediately, without requiring app restart.

## Implementation Plan

### 1. Confirm data contracts

Inspect the backend responses consumed by Flutter for:

- provider settings list
- runtime provider choices
- model suggestions
- active runtime/brain provider

Relevant Go files:

- `go/internal/webui/api_types.go`
- `go/internal/webui/provider_handlers.go`
- `go/internal/webui/settings_handlers.go`
- `go/internal/api/model_suggestions.go`
- `go/internal/config/workspace_settings.go`

Relevant Flutter model files:

- `clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart`
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart`
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart`

Confirm whether `RuntimeProviderChoice` or its JSON response includes an enabled/disabled field.

### 2. Add or preserve provider enabled state in composer models

If missing, add an `enabled` field to the composer provider model.

Example:

```dart
class RuntimeProviderChoice {
  const RuntimeProviderChoice({
    required this.id,
    required this.label,
    this.enabled = true,
    // existing fields...
  });

  final String id;
  final String label;
  final bool enabled;
}
```

Parsing should default to `true` only for backward compatibility if the backend does not send the field.

Preferred backend behavior: send explicit `enabled` for every provider.

### 3. Make backend expose effective enabled state

Update provider/runtime-choice response generation so each provider choice reflects the effective workspace settings.

Expected behavior:

- Providers disabled in workspace/provider settings return `enabled: false`.
- Active/default provider should never point to a disabled provider unless no enabled providers exist.
- If there are multiple state layers, define precedence clearly:
  1. Workspace explicit provider setting.
  2. Runtime/provider config default.
  3. Built-in provider availability.

Potential Go test targets:

- `go/internal/config/workspace_settings_test.go`
- `go/internal/webui/server_test.go`
- `go/internal/api/client_test.go`

### 4. Filter composer provider menu

In the composer provider switcher rendering path, only show enabled providers as selectable choices.

Likely files:

- `clients/flutter/tastecode_ui/lib/src/components/composer_footer.dart`
- `clients/flutter/tastecode_ui/lib/src/components/composer_menus.dart`
- `clients/flutter/tastecode_ui/lib/src/components/composer.dart`

Implementation pattern:

```dart
final enabledProviderChoices = providerChoices
    .where((provider) => provider.enabled)
    .toList(growable: false);
```

Use `enabledProviderChoices` for menu rendering and selection.

Avoid rendering disabled providers as selectable items.

Optional UX enhancement: show disabled providers in a separate disabled section only if product wants visibility, e.g.:

> Disabled in Settings

But default recommended behavior is to hide disabled providers from the switcher to avoid confusion.

### 5. Normalize selected composer provider after settings changes

Add a normalization step after provider choices/settings are refreshed.

Pseudo-code:

```dart
void _normalizeSelectedProvider() {
  final enabled = _providerChoices.where((p) => p.enabled).toList();
  if (enabled.isEmpty) {
    _selectedProviderId = null;
    return;
  }

  final currentStillEnabled = enabled.any((p) => p.id == _selectedProviderId);
  if (currentStillEnabled) return;

  final preferred = enabled.firstWhereOrNull(
    (p) => p.id == _activeRuntimeProviderId,
  ) ?? enabled.first;

  _selectedProviderId = preferred.id;
}
```

Apply after:

- initial provider load
- provider settings save
- runtime/brain provider update
- workspace settings reload

### 6. Refresh composer provider choices after settings save

When provider settings are saved in the settings/provider panel, trigger refresh of composer provider choices.

Likely owner methods live in:

- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`

Expected flow:

1. User disables provider in settings.
2. Save succeeds.
3. App reloads provider settings and provider choices.
4. Composer switcher rebuilds with enabled-only choices.
5. Selected provider is normalized if necessary.

### 7. Align active Brain provider and composer provider semantics

Decide product semantics explicitly:

- Composer provider selection should be an override for the next chat turn, but must only allow enabled providers.
- Brain/runtime active provider should be the default selected provider when no composer override exists.
- Disabling the active provider should clear or replace both active Brain provider and composer selected provider.

Document this in code comments or API docs to prevent future drift.

## Tests

### Flutter unit/model tests

Add or update tests in:

- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- `clients/flutter/tastecode_ui/test/widget_test.dart`

Test cases:

1. `RuntimeProviderChoice.fromJson` parses `enabled: false`.
2. Missing `enabled` defaults safely for backward compatibility.
3. Composer provider menu does not render disabled providers.
4. If selected provider is disabled, selected provider falls back to an enabled provider.
5. If all providers are disabled, composer shows no-enabled-provider state.

### Go backend tests

Add or update tests in:

- `go/internal/config/workspace_settings_test.go`
- `go/internal/webui/server_test.go`
- `go/internal/api/client_test.go`

Test cases:

1. Disabled provider persists in workspace settings.
2. Provider choice response includes `enabled: false` for disabled providers.
3. Composer/runtime provider endpoint excludes disabled providers or marks them disabled, depending on chosen API contract.
4. Active/default provider is normalized away from disabled provider.
5. Settings save followed by provider choices fetch reflects the new disabled state.

## Acceptance Criteria

- Disabling a provider in Brain/provider settings removes it from the composer `Switch LLM provider` selectable list.
- Re-enabling the provider makes it appear again without app restart.
- If the selected composer provider is disabled, the composer automatically falls back to a valid enabled provider.
- If no providers are enabled, the composer does not display stale disabled provider state.
- Backend API response and Flutter models agree on the provider `enabled` field.
- Tests cover disabled provider persistence, API response, UI filtering, and selected-provider fallback.

## Risk Notes

- If disabled providers are currently used to show setup/auth status, hiding them entirely from composer may remove useful visibility. Keep that status in Settings, not in the chat composer.
- If older runtimes do not send `enabled`, Flutter should default conservatively to `true` for compatibility, but newer runtimes should always send explicit state.
- If active provider and composer override are stored separately, both must be normalized when provider settings change.

## Suggested First Patch Order

1. Add/verify `enabled` in backend provider choice response.
2. Add/verify `enabled` in Flutter `RuntimeProviderChoice` model.
3. Filter composer menu to enabled providers only.
4. Normalize selected provider after provider/settings refresh.
5. Refresh provider choices after settings save.
6. Add tests for backend response and Flutter menu behavior.
