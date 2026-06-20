# Provider Model Compact Context Window Design

## Summary

TasteCode will add an optional per-model `compactContextWindow` setting to saved model profiles. The setting represents the usable context budget TasteCode should respect for a model, separate from the model's real or advertised `contextWindow`.

When present, `compactContextWindow` becomes the model's effective context window for proactive conversation compaction and API request preflight. When absent, TasteCode keeps the current global compaction and known model limit behavior unchanged.

The Provider Manager will expose a saved model profile editor so users can configure this value through the UI as well as by editing `.tastecode/settings.json`.

## Goals

- Add a per-model compact context window setting.
- Keep `contextWindow` as the advertised or real model capacity.
- Use `compactContextWindow` for both proactive compaction and request preflight when configured.
- Preserve current behavior for models without `compactContextWindow`.
- Allow users to edit saved model profiles in Provider Manager.
- Validate impossible limits before saving or using them.

## Non-goals

- Add provider-level compact context defaults.
- Add global compact context window behavior.
- Add percentage or reserved-token compact-window settings.
- Change compaction behavior for models without the new field.
- Replace existing provider switching behavior.

## Configuration model

Saved model profiles under `models` gain a new optional token-count field:

```json
{
  "models": {
    "local-qwen": {
      "provider": "lm-studio",
      "model": "qwen/qwen3-coder",
      "contextWindow": 131072,
      "compactContextWindow": 32768,
      "maxOutputTokens": 8192,
      "enabled": true
    }
  }
}
```

Semantics:

- `contextWindow` remains the real or advertised model context capacity.
- `compactContextWindow` is TasteCode's safe usable context budget for that saved model profile.
- `compactContextWindow` is optional.
- Values are absolute token counts.
- The parser accepts both `compactContextWindow` and `compact_context_window`.
- If `compactContextWindow` is absent, behavior remains unchanged.
- If both `contextWindow` and `compactContextWindow` are present, `compactContextWindow` must be less than or equal to `contextWindow`.

Primary backend units:

- `config.ModelRegistryEntryConfig`
- `parseModelRegistryEntryConfigs`
- runtime config validation
- config and model routing tests

## Routing model

The model routing layer will carry three related values:

- `ContextWindow`: real or advertised model capacity.
- `CompactContextWindow`: optional saved model profile budget.
- `EffectiveContextWindow`: usable window for runtime behavior.

Resolution rule:

```text
EffectiveContextWindow = CompactContextWindow when CompactContextWindow > 0
EffectiveContextWindow = ContextWindow otherwise
```

Routing decisions should expose all three values so diagnostics and UI can distinguish advertised capacity from TasteCode's compact budget.

Primary routing units:

- `runtime/modelrouting.ModelEntry`
- `runtime/modelrouting.RouteDecision`
- `buildModelEntry`
- route preview and routing diagnostics responses

## Runtime behavior

### Proactive compaction

Before sending a turn, TasteCode estimates the session token footprint. If the selected model has `compactContextWindow`, that value is used as the compaction budget for the model.

The existing compaction machinery still handles message pruning, summary insertion, recent-message preservation, and tool-use/tool-result pairing. The new field only changes when compaction is triggered for models that opt into it.

If no `compactContextWindow` is configured, runtime compaction uses existing global thresholds and behavior.

### API preflight

API preflight should reject requests where estimated input tokens plus requested output tokens exceed the model's effective context window.

When `compactContextWindow` caused the lower limit, context-window errors should report the effective compact limit so users understand why TasteCode rejected the request before reaching the advertised model capacity.

The effective-window calculation should live in a small shared helper or clearly bounded routing/runtime function so compaction and preflight do not duplicate divergent logic.

## Provider Manager UI and API

Provider Manager will gain a saved model profile editor. It should support creating and editing named `models.<id>` profiles.

Minimum editable fields:

- Profile ID
- Provider ID
- Model name
- Real context window (`contextWindow`)
- Compact context window (`compactContextWindow`)
- Max output tokens (`maxOutputTokens`)
- Enabled flag

Advanced fields already supported by the model registry may be shown in an advanced section:

- Capabilities
- Responsibilities
- Quality
- Speed
- Cost

The UI should validate numeric fields before save:

- `compactContextWindow` must be a positive integer when provided.
- `contextWindow` must be a positive integer when provided.
- If both values are set, `compactContextWindow <= contextWindow`.
- Blank `compactContextWindow` means current default behavior.

Backend API support should expose model profile CRUD operations and preserve unrelated settings JSON keys. Route names may follow existing webui conventions during implementation, but the API should provide a clear model-profile surface rather than overloading provider switching.

Possible API shape:

- `GET /api/providers/model-profiles`
- `PUT /api/providers/model-profiles/{id}`
- `DELETE /api/providers/model-profiles/{id}`

## Data flow

1. User edits a saved model profile in Provider Manager.
2. Flutter sends the profile to the runtime API.
3. Backend validates the profile.
4. Backend persists it under `models.<id>` in `.tastecode/settings.json`, preserving unrelated settings.
5. Config parsing loads `compactContextWindow` into runtime config.
6. Model routing selects the profile and exposes compact and effective context values.
7. Runtime compaction and API preflight use the effective window when present.
8. UI and diagnostics display both real and compact context limits where useful.

## Error handling

- Invalid settings values produce clear validation diagnostics.
- API save attempts with `compactContextWindow > contextWindow` return HTTP 400.
- Non-integer, zero, or negative compact-window values are rejected by UI and backend validation.
- Missing `compactContextWindow` is not an error and emits no warning.
- Context-window errors mention the effective compact limit when that limit applies.

## Testing plan

Backend tests:

- Config parses `compactContextWindow`.
- Config parses `compact_context_window`.
- Validation rejects `compactContextWindow > contextWindow` when both are set.
- Model registry entries include compact and effective context windows.
- Route decisions include compact and effective context windows.
- Runtime compaction triggers based on per-model compact context window when configured.
- API preflight uses the effective compact context window when configured.
- Provider Manager model profile API persists updates without deleting unrelated settings keys.
- Existing behavior remains unchanged for models without `compactContextWindow`.

Flutter tests:

- Runtime data models parse compact context window fields.
- Provider Manager profile editor validates token limits.
- Save payload includes `compactContextWindow` when set.
- Blank compact context window omits `compactContextWindow` from the save payload; the backend treats an omitted field as unset.
- Existing provider switch UI behavior remains unchanged.

## Implementation boundaries

This feature crosses config, model routing, runtime compaction, API preflight, webui Provider Manager APIs, and Flutter UI. The implementation should keep changes isolated by introducing focused model-profile and effective-window helpers instead of scattering ad hoc field checks throughout the codebase.

The first implementation should not add provider-level defaults or derived percentage/reserve behavior. Those can be added later if users need them.
