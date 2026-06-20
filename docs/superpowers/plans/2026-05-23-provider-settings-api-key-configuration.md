# Plan: Allow API key configuration in Provider Settings

Date: 2026-05-23

## Goal

Users should be able to open **Provider Settings**, select a provider, enter or replace that provider's API key, save it, and see that the provider is configured without exposing the raw key again.

Provider Settings should become the primary UI for provider credentials. The Brain page can continue to focus on choosing the active provider/model/runtime defaults.

## Current evidence

The current code already has several building blocks:

- `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
  - Has `_apiKeyController`.
  - Has `_apiKeyEnvController`.
  - Receives `secrets: Map<String, SettingsSecretState>`.
  - Clears `_apiKeyController` when loading a selected provider, which is correct for secret safety.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart`
  - `WorkspaceSettingsEnvelope` includes `settings` and `secrets`.
  - `WorkspaceSettingsPatch` currently only sends `settings`, so explicit secret update support likely needs to be added.
- `go/internal/config/workspace_settings.go`
  - `WorkspaceSettingsView` includes `Secrets map[string]SecretState`.
  - Settings are redacted before being sent to the UI.
- `go/internal/webui/provider_handlers.go` and settings handlers already manage provider/model settings.

The missing work is likely wiring the API key input through the Provider Settings save path, backend merge/persistence logic, redaction, and runtime credential resolution.

## Desired behavior

### User flow

1. User opens **Provider Settings**.
2. User selects a provider, for example OpenAI, Anthropic, DeepSeek, or OpenAI-compatible.
3. User sees provider fields such as label, type, base URL, auth mode, API key environment variable, and API key.
4. If an API key is already configured, the UI shows a configured status but does not reveal the raw key.
5. User can paste a new API key.
6. User clicks Save.
7. The key is stored locally.
8. After saving, the API key field is cleared and the UI shows `API key configured`.
9. Runtime requests use the saved key.

### Secret safety rules

- Never return raw API keys to the Flutter UI after save.
- Never prefill the API key text field with an existing secret.
- Leaving the API key field empty must not delete or overwrite an existing saved key.
- Replacing a key requires typing a new non-empty key.
- Removing a key must be an explicit action.

## Recommended settings shape

Store provider API keys inside workspace settings under the provider entry, but redact them from API responses.

Example persisted `.tastecode/settings.json`:

```json
{
  "providers": {
    "openai": {
      "type": "openai",
      "label": "OpenAI",
      "enabled": true,
      "auth": "api_key",
      "apiKeyEnv": "OPENAI_API_KEY",
      "apiKey": "sk-..."
    }
  }
}
```

Example redacted response to Flutter:

```json
{
  "settings": {
    "providers": {
      "openai": {
        "type": "openai",
        "label": "OpenAI",
        "enabled": true,
        "auth": "api_key",
        "apiKeyEnv": "OPENAI_API_KEY"
      }
    }
  },
  "secrets": {
    "providers.openai.apiKey": {
      "configured": true,
      "source": "settings"
    }
  }
}
```

## Frontend implementation

### 1. Add visible API key editor to Provider Settings

File:

- `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`

The panel already has:

```dart
final _apiKeyEnvController = TextEditingController();
final _apiKeyController = TextEditingController();
```

Use `_apiKeyController` in the selected provider detail form.

For providers using `auth == api_key`, show:

1. **API key environment variable**
   - Existing `_apiKeyEnvController` field.
   - Examples: `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `DEEPSEEK_API_KEY`.
2. **API key**
   - Password/obscured text field.
   - If configured, placeholder: `Configured — enter a new key to replace`.
   - If missing, placeholder: `Paste API key`.
   - Helper text: `Saved locally. The key will be hidden after saving.`
3. **Status indicator**
   - `API key configured` when `secrets["providers.<id>.apiKey"].configured == true`.
   - `No API key saved` when missing.
   - `Will replace saved key` when the user types a new key.
4. Optional **Remove saved API key** button.
   - Must require confirmation.

### 2. Track API key update state in provider drafts

Provider drafts should distinguish between these cases:

- No change to an existing key.
- Replace key.
- Clear key.

Add or derive fields similar to:

```dart
String apiKeyEnv;
String apiKeyValue;
bool clearApiKey;
bool hasConfiguredApiKey;
```

Save semantics:

| UI state | Save behavior |
| --- | --- |
| API key field empty, clear false | Keep existing key unchanged |
| API key field non-empty | Replace saved key |
| Clear true | Remove saved key |
| New provider + key empty | No saved key |

The API key field should never be populated from backend data.

### 3. Extend settings patch payload

Current `WorkspaceSettingsPatch` only sends:

```dart
Map<String, dynamic> toJson() => {'settings': settings.toJson()};
```

Prefer adding explicit secret patch fields:

```dart
class WorkspaceSettingsPatch {
  WorkspaceSettingsPatch({
    required this.settings,
    this.secrets = const {},
    this.clearSecrets = const [],
  });

  final WorkspaceSettingsBody settings;
  final Map<String, String> secrets;
  final List<String> clearSecrets;

  Map<String, dynamic> toJson() => {
        'settings': settings.toJson(),
        if (secrets.isNotEmpty) 'secrets': secrets,
        if (clearSecrets.isNotEmpty) 'clearSecrets': clearSecrets,
      };
}
```

Example outgoing save payload:

```json
{
  "settings": {
    "providers": {
      "openai": {
        "label": "OpenAI",
        "type": "openai",
        "auth": "api_key",
        "apiKeyEnv": "OPENAI_API_KEY"
      }
    }
  },
  "secrets": {
    "providers.openai.apiKey": "sk-new..."
  }
}
```

Example clear payload:

```json
{
  "settings": {
    "providers": {
      "openai": {
        "label": "OpenAI",
        "type": "openai",
        "auth": "api_key",
        "apiKeyEnv": "OPENAI_API_KEY"
      }
    }
  },
  "clearSecrets": ["providers.openai.apiKey"]
}
```

## Backend implementation

### 1. Update workspace settings save handler

Likely files:

- `go/internal/webui/settings_handlers.go`
- `go/internal/config/workspace_settings.go`

Add request fields for secret updates:

```go
type workspaceSettingsPatchRequest struct {
    Settings     config.WorkspaceSettingsBody `json:"settings"`
    Secrets      map[string]string            `json:"secrets,omitempty"`
    ClearSecrets []string                     `json:"clearSecrets,omitempty"`
}
```

On save:

1. Load existing `.tastecode/settings.json`.
2. Merge non-secret settings.
3. Preserve existing provider API keys unless explicitly replaced or cleared.
4. Save new keys from `Secrets`.
5. Remove keys listed in `ClearSecrets`.
6. Write the updated settings file.
7. Return `LoadWorkspaceSettingsView(...)`, which must redact secrets.

Pseudocode:

```go
existing := readSettingsDocument()
incoming := req.Settings

for providerID, incomingProvider := range incoming.Providers {
    existingProvider := existingProviderMap(providerID)

    oldAPIKey := stringFromMap(existingProvider, "apiKey")

    merged := mergeProviderSettings(existingProvider, incomingProvider)

    secretKey := "providers." + providerID + ".apiKey"
    if value, ok := req.Secrets[secretKey]; ok {
        if strings.TrimSpace(value) != "" {
            merged["apiKey"] = strings.TrimSpace(value)
        }
    } else if oldAPIKey != "" {
        merged["apiKey"] = oldAPIKey
    }

    if contains(req.ClearSecrets, secretKey) {
        delete(merged, "apiKey")
    }

    existing.Providers[providerID] = merged
}

writeSettingsDocument(existing)
return LoadWorkspaceSettingsView(...)
```

### 2. Redact provider API keys

In `go/internal/config/workspace_settings.go`, verify or extend redaction so these fields are never returned raw:

- `apiKey`
- `api_key`
- `token`
- `accessToken`
- `oauthToken`
- `clientSecret`

For each provider with a configured key, add secret state:

```go
view.Secrets["providers."+providerID+".apiKey"] = SecretState{
    Configured: true,
    Source: "settings",
}
```

If key is configured by environment variable, add or update secret state with source `env`.

### 3. Preserve existing secrets during normal edits

This is critical.

When the UI sends redacted provider settings without `apiKey`, the backend must not interpret the missing `apiKey` field as a request to remove the saved key.

Only remove the key when `clearSecrets` includes:

```text
providers.<providerID>.apiKey
```

Only replace the key when `secrets` includes:

```text
providers.<providerID>.apiKey
```

## Runtime credential resolution

Saving the key is not enough. Runtime provider clients must read and use it.

Likely files:

- `go/internal/api/client.go`
- `go/internal/api/anthropic.go`
- `go/internal/api/deepseek.go`
- `go/internal/api/openai_compat.go`
- provider routing/config loading code

Credential priority should be:

1. Saved provider `apiKey` from workspace settings.
2. Environment variable named by provider `apiKeyEnv`.
3. Provider default environment variable:
   - OpenAI: `OPENAI_API_KEY`
   - Anthropic: `ANTHROPIC_API_KEY`
   - DeepSeek: `DEEPSEEK_API_KEY`
4. Existing fallback config, if any.

## Model fetching with unsaved API key

Provider Settings may fetch models before the user saves. If the user types a new key and clicks fetch, the fetch request should be able to use that transient key.

Update the Flutter request model to include optional API key:

```dart
apiKey: _apiKeyController.text.trim()
```

Update the Go request DTO:

```go
APIKey string `json:"apiKey,omitempty"`
```

Fetch credential priority:

1. Transient request `apiKey`.
2. Saved provider key.
3. Env key.

Do not persist the transient key during model fetch unless the user also clicks Save.

## UX copy

Recommended labels and helper text:

- Label: `API key`
- Placeholder when configured: `Configured — enter a new key to replace`
- Placeholder when missing: `Paste API key`
- Helper: `Saved locally. The key will be hidden after saving.`
- Status: `Configured from settings`
- Status: `Configured from environment`
- Status: `Not configured`
- Dirty state: `Will replace saved key`
- Clear state: `Will remove saved key`

## Tests

### Flutter tests

Update or add tests in:

- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- `clients/flutter/tastecode_ui/test/widget_test.dart`

Test cases:

1. Provider settings shows API key status when `secrets["providers.openai.apiKey"].configured == true`.
2. API key field is empty even when key is configured.
3. Typing a key marks settings dirty.
4. Saving sends a secret patch or provider API key update.
5. Empty API key field does not clear existing key.
6. Clear key action sends `clearSecrets`.
7. Fetch models includes transient typed key.

### Go tests

Update or add tests in:

- `go/internal/config/workspace_settings_test.go`
- `go/internal/webui/server_test.go`
- `go/internal/webui/settings_handlers_test.go`, if present
- `go/internal/api/client_test.go`

Test cases:

1. Loading settings with provider `apiKey` redacts it from `settings.providers`.
2. Loading settings reports `secrets["providers.<id>.apiKey"].configured == true`.
3. Saving provider settings without an API key preserves the existing key.
4. Saving provider settings with a new API key replaces the existing key.
5. Clearing the secret removes provider `apiKey`.
6. Returned API responses never include the raw API key.
7. Runtime client uses saved provider API key.
8. Env var fallback still works.
9. Transient model fetch API key is used but not persisted.

## Acceptance criteria

The feature is complete when:

- Provider Settings has an API key input for API-key based providers.
- Users can save a provider API key.
- Reloading Provider Settings shows a configured status but never reveals the key.
- Leaving the API key field empty during later edits preserves the saved key.
- Users can replace the key by typing a new one.
- Users can intentionally remove the saved key.
- Runtime requests use the saved provider API key.
- Model fetching can use a newly typed unsaved key.
- API responses never include raw secret values.
- Tests cover redaction, preservation, replacement, clearing, and runtime use.

## Suggested implementation order

1. Backend redaction and provider secret state.
2. Backend save merge semantics for preserving, replacing, and clearing provider secrets.
3. Flutter settings patch support for secret updates.
4. Provider Settings API key UI.
5. Runtime credential resolution from saved provider settings.
6. Model fetch transient API key support.
7. Flutter and Go tests.
8. Manual QA with OpenAI, Anthropic, DeepSeek, and OpenAI-compatible providers.
