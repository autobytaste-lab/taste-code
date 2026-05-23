# Brain Active Runtime Provider Design

## Summary

Add an **Active Runtime Brain** section to the Brain page so users can choose the global LLM provider and model used by normal TasteCode runtime requests. The selection is saved persistently to workspace `.tastecode/settings.json` and applied to the current Go runtime for future requests when live application is possible.

This feature complements the existing Brain provider registry and Agent Brains routing. It does not replace `providers`, `models`, or `agentModelRouting`; it adds a first-class UI and save path for the top-level runtime defaults that currently require manual JSON editing.

## Goals

- Let users set the global active LLM provider/model from the Brain page.
- Persist the selected provider/model in `.tastecode/settings.json`.
- Apply the selected provider/model to the current runtime configuration for new requests without manual JSON editing.
- Preserve existing provider registry behavior and Agent Brains responsibility routing.
- Preserve unknown and unrelated `.tastecode/settings.json` keys during saves.
- Surface validation and live-apply failures clearly without destructive cleanup.

## Non-goals

- No new top-level `brain` schema.
- No replacement of Agent Brains or `agentModelRouting`.
- No retroactive migration of existing or in-flight conversations.
- No provider secret redesign.
- No global/user-level settings scope for this first version; the target is the active workspace `.tastecode/settings.json`.
- No raw JSON editor replacement.

## Product Behavior

The Brain page's **Provider** tab gains a prominent section called **Active Runtime Brain** near the top of the provider configuration workflow.

The section shows the currently active runtime provider and model. The active provider is derived from the top-level runtime default provider field in `.tastecode/settings.json`, and the active model is derived from the top-level model field. Provider details are shown from the matching provider registry entry when one exists.

The section includes:

- Active provider selector.
- Active model selector or editable manual model value.
- Provider details preview:
  - provider type
  - base URL
  - auth mode
  - API mode, such as `responses` or `chat_completions`
- Save/apply status and inline validation messages.

Users can select an enabled provider and a model associated with that provider. If the model is not present in known model entries, the UI preserves it as a manual model string and shows a warning rather than clearing it.

Saving the Brain page persists the selected active provider/model to workspace `.tastecode/settings.json` and applies it to the in-memory runtime configuration for future requests when possible.

Existing open or in-flight requests are not interrupted. New requests after a successful live apply use the selected active runtime provider/model.

## Recommended Approach

Use a dedicated **Active Runtime Brain** selector in the Brain Provider tab.

This approach is preferred over a per-row "Set as Runtime Default" button because it keeps the current active state visible, centralizes validation, and makes the Brain page's purpose clear: providers define what is available, while Active Runtime Brain defines what the runtime uses globally.

It is also preferred over an advanced raw-settings-only approach because the UI can derive consistent top-level runtime fields from a provider entry and prevent avoidable mismatches.

## Settings Data Model

The feature uses the existing workspace settings file and provider registry shape. It does not introduce a new `brain` object.

The selected active runtime provider/model updates top-level runtime fields in `.tastecode/settings.json`, including:

```json
{
  "defaultProvider": "deepseek",
  "model": "deepseek-chat",
  "baseURL": "https://api.deepseek.com/v1",
  "auth": "api_key",
  "openAIAPI": "chat_completions"
}
```

When the selected provider has additional runtime metadata already represented in settings, the save path copies compatible values as well. Examples include `oauthProvider`, `oauthTokenPath`, and provider-specific API mode fields.

The provider registry remains stored under `providers`, and model entries remain stored under `models`. Agent/team routing remains stored under `agentModelRouting`.

The save operation must merge into the existing JSON document instead of serializing only a narrow known settings struct. Unknown top-level keys, plugin settings, MCP settings, knowledge graph settings, performance settings, and other unrelated fields must be preserved.

## Frontend Design

The Flutter Brain page already loads runtime settings and provider/model settings. The Provider tab should add local draft state for the active runtime provider and model.

Initial draft values are derived from the runtime settings response:

- active provider from the top-level default provider value
- active model from the top-level model value
- provider details from `settings.providers[activeProvider]` when available
- model choices from model entries that belong to the selected provider when available

Changing the active provider updates the visible provider details and scopes preferred model choices to that provider. If the current active model does not belong to the newly selected provider, the UI should keep it as a manual value until the user chooses a replacement.

The save request should include the active runtime provider/model in an explicit settings update shape. If the current settings API can only patch structured workspace sections such as `providers`, `models`, and `agentModelRouting`, extend the request/patch type rather than overloading unrelated fields.

The UI should keep the current provider registry save behavior intact. Users can still edit provider entries, fetch models, and manage Agent Brains routing independently.

## Backend Design

The Go settings endpoint should support saving active runtime defaults as an explicit part of the settings request.

On save, the backend should:

1. Load the existing workspace `.tastecode/settings.json` as a generic JSON document.
2. Validate the selected active provider/model against the submitted or existing provider registry.
3. Merge provider/model defaults into top-level runtime fields.
4. Preserve unrelated and unknown keys.
5. Write the merged JSON document to disk.
6. After successful persistence, update the in-memory runtime config used by new model requests.
7. Return the refreshed settings response, including any live-apply warning or restart requirement.

The runtime update must happen after file persistence succeeds. If persistence fails, the in-memory runtime config must remain unchanged.

If persistence succeeds but live application fails, the saved file remains authoritative for future launches. The response should surface a warning or `restartRequired` state so the UI can explain that the new provider/model was saved but may require restart to affect the current process.

## Runtime Effect

The selected Active Runtime Brain affects the global provider/model used by normal runtime requests.

Rules:

- Persisted settings affect future launches.
- In-memory runtime updates affect new requests in the current session.
- Existing in-flight requests are not interrupted.
- Existing conversation history is not rewritten.
- Agent Brains routing remains independent unless a future feature explicitly links it to the active runtime default.

## Validation and Error Handling

The Active Runtime Brain save path should validate before persisting:

- Provider ID is non-empty.
- Provider exists in the provider registry.
- Provider is enabled.
- Model value is non-empty.
- Provider has enough runtime configuration to be usable.
- Base URL is present unless the provider type has a known built-in endpoint.
- Auth mode is valid for the provider type.
- API mode is valid for the provider type.

Warnings should not destructively clean configuration:

- If the selected model is missing from known model entries, preserve it as a manual model string and warn.
- If stale provider metadata exists, preserve unknown fields unless the user explicitly edits them.
- If disabled or missing providers are referenced by existing top-level settings, show a warning and require the user to choose an enabled provider before saving a new active default.

Failure behavior:

- Save failure keeps local draft values visible.
- File persistence failure does not mutate in-memory runtime config.
- Live-apply failure after successful persistence shows a warning that restart may be required.
- Provider registry and Agent Brains settings are not cleared because active runtime save fails.

## Testing Plan

Frontend tests should verify:

- Brain Provider tab renders **Active Runtime Brain**.
- Current top-level default provider and model appear as selected.
- Changing the provider updates provider details and preferred model choices.
- Missing/manual model strings remain visible with a warning.
- Disabled providers cannot be saved as active runtime providers.
- Saving sends active runtime defaults explicitly, alongside existing provider/model settings when appropriate.
- Existing Agent Brains behavior remains available and unchanged.

Backend tests should verify:

- Saving active runtime defaults updates top-level `.tastecode/settings.json` fields.
- Existing unrelated and unknown JSON keys are preserved.
- Provider-derived fields are copied correctly, including `baseURL`, `auth`, and `openAIAPI`.
- OAuth/provider metadata is copied when present and compatible.
- Persistence failure does not mutate in-memory runtime config.
- Successful persistence followed by live-apply failure returns a visible warning or restart-required state.
- A successful save updates in-memory runtime config for future requests.

## Acceptance Criteria

- Users can select the global active LLM provider/model from the Brain page.
- The selected provider/model persists in workspace `.tastecode/settings.json`.
- The save preserves existing unrelated settings keys.
- New runtime requests use the selected provider/model after a successful live apply.
- If live apply cannot complete, the UI clearly reports that restart may be required.
- Existing provider registry and Agent Brains routing behavior remain intact.
- No new top-level `brain` schema is introduced.
