# Brain Provider Environment-Based Model Fetch Design

Date: 2026-05-24

## Summary

The Brain page Provider model fetch must use the backend process environment variable named by the provider's `apiKeyEnv` field, such as `OPENAI_API_KEY`, without requiring the user to paste or store the raw API key in the Flutter UI. Flutter sends provider configuration metadata. The Go backend resolves the environment variable and uses the resolved secret only while making the provider model-list request.

## Goal

When a provider is configured with API-key authentication and `apiKeyEnv`, model fetching should work if the TasteCode backend process has that environment variable set. The raw API key should not appear in Flutter state, Flutter request payloads, workspace settings, logs, or user-visible errors.

## Non-goals

- Do not redesign provider settings broadly.
- Do not require users to paste API keys into the UI for env-based model fetching.
- Do not store raw API keys in workspace settings for this behavior.
- Do not change provider runtime chat behavior beyond aligning model-fetch secret resolution where needed.

## Architecture

### Flutter/UI responsibility

Flutter collects and sends provider configuration metadata only:

- provider id
- provider type
- base URL or OpenAI-compatible API URL
- auth mode
- `apiKeyEnv`
- OAuth metadata if relevant
- selected or current model if relevant

Flutter does not resolve environment variables. For a provider configured with `apiKeyEnv: OPENAI_API_KEY`, Flutter sends the string `OPENAI_API_KEY` to the backend model-fetch endpoint.

### Go backend responsibility

The Go backend owns secret resolution. For model-fetch requests where `auth == api_key` and `apiKeyEnv` is set, the backend resolves `os.Getenv(apiKeyEnv)` and applies the resolved key to the provider model-list request.

This behavior applies consistently to:

- Brain page/provider switch model fetching
- Provider Settings manual or automatic model fetching

## Data Flow

1. The user opens the Brain page or Provider Settings.
2. Flutter loads provider choices from the backend.
3. A provider choice includes `apiKeyEnv`, for example `OPENAI_API_KEY`.
4. Flutter fetches models by sending provider metadata, including `apiKeyEnv`, to the backend.
5. The Go backend builds a temporary provider client/config for model fetching.
6. The backend resolves `OPENAI_API_KEY` from its own process environment.
7. The backend calls the provider models endpoint with the resolved key.
8. The backend returns only model ids/names to Flutter.

## Error Handling

If `apiKeyEnv` is present but the environment variable is missing or empty in the backend process, the backend returns a precise error such as:

```text
OPENAI_API_KEY is not set in the TasteCode backend environment
```

Flutter displays that error in the existing model error area and does not replace it with a generic fetch failure.

If the provider rejects the key, the backend returns a secret-safe provider authentication error, such as:

```text
provider model fetch failed: authentication failed for openai
```

If the base URL is invalid, the network fails, or the provider does not support model listing, the existing model-fetch failure path can be reused, but messages should distinguish missing environment configuration, authentication failure, network/base URL failure, and unsupported model listing when practical.

No error message should include the resolved API key.

## Component Impact

### `clients/flutter/tastecode_ui/lib/src/data/runtime_models_plugins.dart`

- `RuntimeProviderChoice` carries `apiKeyEnv` from backend provider JSON.
- `RuntimeProviderModelFetchRequest` serializes `apiKeyEnv`.
- Env-only model fetching does not require serializing a raw `apiKey`.

### `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`

- Brain/provider switch model fetching uses the selected provider's `apiKeyEnv`.
- Model refreshes avoid stale global/default provider config.
- Provider refreshes should not accidentally clear fresh model choices fetched for the selected provider.

### `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`

- Manual and automatic model fetch requests send `apiKeyEnv`.
- The UI does not require a pasted API key when `apiKeyEnv` is configured.
- Validation may check that the env var name is present, but only the backend can verify whether the backend process has the variable set.

### `go/internal/webui/api_types.go` and `go/internal/webui/provider_handlers.go`

- The model-fetch request accepts `apiKeyEnv`.
- The handler passes `apiKeyEnv` into the backend API/model suggestion flow.

### `go/internal/api/model_suggestions.go`, `go/internal/api/client.go`, and auth helpers

- Model-listing /Users/dev/autobytaste/taste-code/clients resolve `apiKeyEnv` using the backend process environment.
- The resolved key is applied to the provider model-list request.
- Missing or empty env vars produce clear, secret-safe errors.

### `go/internal/config/workspace_settings.go`

- Provider settings and provider choices preserve configured `apiKeyEnv`.
- Env-based providers do not require raw stored API keys.

## Testing

Minimum test coverage should include:

1. Backend model fetch succeeds when `apiKeyEnv` is set and the backend environment variable exists.
2. Backend model fetch returns a clear error when `apiKeyEnv` is set but the backend environment variable is missing or empty.
3. Provider choices returned to Flutter include `apiKeyEnv`.
4. Flutter model-fetch request serialization includes `apiKeyEnv`.
5. Brain/provider switch model fetching uses the selected provider config rather than stale global/default model-fetch config.
6. Tests do not require or assert raw API key storage for env-only behavior.

## Acceptance Criteria

- A provider configured with `auth: api_key` and `apiKeyEnv: OPENAI_API_KEY` can fetch models when the backend process has `OPENAI_API_KEY` set.
- The same provider returns a clear missing-env error when the backend process does not have `OPENAI_API_KEY` set.
- The Brain page and Provider Settings use the same env-based model-fetch behavior.
- Flutter does not need a pasted API key for env-based model fetching.
- Raw API keys are not stored in provider settings or sent in Flutter model-fetch requests for this env-only path.
