# DeepSeek Provider Visibility in tastecode_ui Design

Date: 2026-05-23

## Summary

DeepSeek should appear as a first-class built-in provider option in `tastecode_ui`'s Provider Manager even when the user has not configured `DEEPSEEK_API_KEY` yet. The provider should be visible by default, disabled/unconfigured by default, and editable through the same Provider Manager workflow used by other cloud API-key providers.

The likely current gap is that backend provider routing knows about DeepSeek, but the settings/default-provider data consumed by the Flutter UI does not include a default `deepseek` provider entry. The fix should add DeepSeek to the centralized built-in provider defaults or settings merge layer so the UI receives it as normal settings data rather than relying on special Flutter widget logic.

## Goals

- Always show a `DeepSeek` provider row in the Provider Manager.
- Keep DeepSeek disabled by default unless the user enables or configures it through existing settings behavior.
- Use the existing OpenAI-compatible provider path for DeepSeek requests.
- Preserve user-defined `deepseek` settings without overwriting custom values.
- Add default DeepSeek model choices for `deepseek-chat` and `deepseek-reasoner`.
- Keep existing providers and custom OpenAI-compatible providers unchanged.

## Non-Goals

- Do not redesign the Provider Manager UI.
- Do not add a DeepSeek-specific request protocol if the OpenAI-compatible path already works.
- Do not enable DeepSeek automatically just because the default row is visible.
- Do not change unrelated provider routing or model selection behavior.

## Recommended Approach

Add DeepSeek to the existing built-in provider defaults or backend settings normalization layer used by `tastecode_ui`.

The default provider definition should be equivalent to:

```json
{
  "deepseek": {
    "label": "DeepSeek",
    "type": "openai-compatible",
    "baseURL": "https://api.deepseek.com",
    "apiKeyEnv": "DEEPSEEK_API_KEY",
    "auth": "api_key",
    "enabled": false,
    "local": false
  }
}
```

Default model entries should include:

- `deepseek-chat`
- `deepseek-reasoner`

The defaults must be merged with workspace settings using this rule:

> Built-in defaults fill missing provider/model entries; existing workspace settings override defaults.

## Alternatives Considered

### Backend settings endpoint injects missing built-ins

The backend can ensure the settings response contains built-in provider definitions before the Flutter UI receives it.

Pros:
- All clients get the same provider catalog.
- Avoids duplicating provider defaults in Flutter.
- Keeps provider defaults close to backend routing/config constants.

Cons:
- Requires careful merge behavior so generated defaults do not overwrite user settings.
- Slightly broader backend change than a UI-only patch.

### UI-only fallback provider list

Flutter can append missing built-in providers after parsing settings.

Pros:
- Localized to `tastecode_ui`.
- Fast to implement.

Cons:
- Duplicates provider catalog knowledge in Flutter.
- Other frontends/settings consumers may still omit DeepSeek.
- Increases drift risk between backend routing and UI defaults.

The backend/default-settings approach is preferred unless the current architecture already has a clear frontend-owned provider defaults layer.

## Architecture and Data Flow

The fix should stay within provider/settings boundaries.

1. Go config and routing continue to recognize DeepSeek:
   - provider string: `deepseek`
   - API key env: `DEEPSEEK_API_KEY`
   - base URL env: `DEEPSEEK_BASE_URL`
   - default base URL: `https://api.deepseek.com`
   - model alias: `deepseek` maps to `deepseek-chat`
2. The settings response used by `tastecode_ui` includes a built-in `deepseek` provider entry when workspace settings do not already contain one.
3. Flutter parses `WorkspaceSettingsBody.providers` as it does today.
4. `_ProviderSettingsPanel` renders DeepSeek because it exists in provider settings data.
5. Saving settings follows the existing Provider Manager save behavior.

## Components

### Built-in provider defaults or settings normalization

Add or extend a centralized helper that returns built-in provider and model defaults. It should include DeepSeek and perform a non-destructive merge with user settings.

The helper should be testable independently. Given empty provider settings, it should return built-ins including DeepSeek. Given existing `deepseek` settings, it should preserve those settings.

### Backend provider routing

Backend routing should continue to resolve DeepSeek model names to DeepSeek metadata. Existing current-branch changes already appear to add most of this support. Implementation planning should verify these cases:

- `ParseProvider("deepseek")` returns `ProviderDeepSeek`.
- model alias `deepseek` resolves to `deepseek-chat`.
- `MetadataForModel("deepseek-chat")` uses DeepSeek metadata.
- `MetadataForModel("deepseek-reasoner")` uses DeepSeek metadata.
- `StripRoutingPrefix("deepseek/deepseek-chat")` returns `deepseek-chat`.

### Flutter Provider Manager

Flutter should not need custom DeepSeek rendering logic. It should receive DeepSeek through settings data and display it with the existing provider list, editor fields, secret state, and save flow.

If existing Flutter provider draft parsing requires expected field names, DeepSeek defaults must use those names consistently with other providers. The intended visible label is `DeepSeek`.

## Error Handling

DeepSeek should behave like other cloud API-key providers.

- If the row is visible but disabled, it should not affect runtime routing.
- If enabled without a key or secret, existing missing-secret/API-key validation should produce the normal provider configuration error.
- If `DEEPSEEK_BASE_URL` or a user-configured base URL exists, that value should override the default where existing provider resolution supports override behavior.
- A custom DeepSeek-compatible proxy URL entered in Provider Manager should be preserved.

No new UI error state is required.

## Compatibility

This change is backward-compatible.

- Existing workspace settings without DeepSeek gain a visible default DeepSeek option in the UI response.
- Existing workspace settings with a custom `deepseek` entry are preserved.
- Existing OpenAI, Anthropic, xAI, DashScope, local, and custom OpenAI-compatible providers are unchanged.
- The default DeepSeek provider remains disabled until configured or explicitly selected through existing behavior.

## Test Plan

### Go settings/default merge tests

- Empty provider settings include a `deepseek` provider entry.
- Existing custom `deepseek` provider settings are not overwritten.
- Default model settings include `deepseek-chat` and `deepseek-reasoner`.
- Existing custom model entries are not overwritten.

### Go routing tests

- `deepseek` alias maps to `deepseek-chat`.
- `MetadataForModel("deepseek-chat")` returns DeepSeek metadata.
- `MetadataForModel("deepseek-reasoner")` returns DeepSeek metadata.
- `ParseProvider("deepseek")` succeeds.
- DeepSeek token limits are available for `deepseek-chat` and `deepseek-reasoner`.

### Flutter/provider manager tests

- A settings body containing `deepseek` produces a visible provider draft labeled `DeepSeek`.
- The DeepSeek draft uses `DEEPSEEK_API_KEY` and `https://api.deepseek.com`.
- The DeepSeek row can remain disabled without save or parse errors.

## Open Decisions

None. The desired behavior is that DeepSeek always appears as a built-in provider option in Provider Manager, disabled/unconfigured until the user configures it.
