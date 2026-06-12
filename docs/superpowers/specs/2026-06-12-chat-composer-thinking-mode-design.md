# Chat Composer Thinking Mode Design

## Summary

Add a per-message thinking mode selector to the Flutter chat composer. The selector lets users choose **General**, **Coding**, or **Precise** for the next submitted turn. The selected mode maps to fixed app-owned inference presets. Before the request is sent, the app filters preset parameters through the active model registry entry's declared `supportedInferenceParameters` so unsupported provider/model fields are silently omitted.

The selected thinking mode is stored as user-turn metadata so chat history and debug context can show which mode was used. The composer resets to **General** after a turn is accepted or queued.

## Goals

- Let users choose a thinking mode for a single chat message.
- Keep the composer UI simple by showing only the selected mode label.
- Use fixed balanced presets owned by the app.
- Use model registry JSON metadata as the source of truth for supported inference parameters.
- Silently omit unsupported inference parameters.
- Store selected mode metadata on user turns for history/debug display.
- Add unit, widget, and request serialization coverage.

## Non-goals

- User-editable preset values.
- Dedicated settings checkboxes for supported inference parameters.
- Always-visible raw parameter chips in the composer.
- Warnings when parameters are omitted.
- Auto mode.
- Sticky session mode.
- Provider-type fallback support tables.
- Runtime-only preset expansion unless required by the existing runtime API contract.

## Existing project context

The Flutter UI already separates the chat composer into focused components under `clients/flutter/tastecode_ui/lib/src/components/`, including `composer.dart`, `composer_footer.dart`, and composer menus/actions. Provider and model settings are managed in `provider_settings_panel.dart`, while workspace settings models live under `runtime_models_settings.dart` and chat models under `runtime_models_chat.dart`.

The provider settings panel already serializes registered models from `settings.models` through `_ProviderModelDraft`. This makes model registry metadata the right boundary for supported inference parameters without adding a new settings UI.

## Architecture

The feature spans three layers.

### Domain and data model layer

Add a small domain model for thinking modes and inference presets:

- `ChatThinkingMode.general`
- `ChatThinkingMode.coding`
- `ChatThinkingMode.precise`

Add helpers for:

- Display labels.
- Stable wire values: `general`, `coding`, `precise`.
- Case-insensitive parsing with unknown values falling back to `general`.
- Fixed balanced preset lookup.
- Supported-parameter normalization and filtering.

Recognized inference parameter keys are:

- `temperature`
- `top_p`
- `top_k`
- `min_p`
- `presence_penalty`

Support safe aliases when parsing model registry JSON:

- `topP` -> `top_p`
- `topK` -> `top_k`
- `minP` -> `min_p`
- `presencePenalty` -> `presence_penalty`

Unknown supported-parameter names are ignored.

### Model registry metadata

Extend registered model parsing and serialization to support an optional `supportedInferenceParameters` array. Example advanced settings JSON:

```json
{
  "provider": "local",
  "model": "qwen3-coder",
  "enabled": true,
  "supportedInferenceParameters": [
    "temperature",
    "top_p",
    "top_k",
    "min_p",
    "presence_penalty"
  ]
}
```

When the provider settings panel saves model data, it should write normalized canonical parameter keys and omit unknown keys.

### Composer UI layer

Add a compact selector in the composer footer near existing controls. The control shows only the mode label, such as `Thinking: General`, and offers:

- General
- Coding
- Precise

The selector manages pending-turn state only. It defaults to **General** and resets to **General** after the turn is accepted or queued. It does not show raw parameter values, warnings, or parameter chips.

### Submission and runtime API boundary

On submit:

1. Read the selected pending thinking mode.
2. Resolve the active model route.
3. Find the active model registry entry.
4. Load the fixed preset for the selected mode.
5. Normalize the active model's `supportedInferenceParameters`.
6. Filter the preset to supported keys.
7. Include the selected mode and filtered parameters in the outgoing request.
8. Add the selected mode to the user message metadata.
9. Reset the pending selector to **General** once the turn is accepted or queued.

Preferred request shape:

```json
{
  "thinkingMode": "coding",
  "inferenceParameters": {
    "temperature": 0.2,
    "top_p": 0.9,
    "top_k": 40,
    "min_p": 0.05,
    "presence_penalty": 0.0
  }
}
```

If the existing runtime API already has an equivalent metadata or extra-parameters field, implementation should use that field while preserving the semantics above.

## Fixed preset intent

Use balanced defaults:

- **General**: moderate creativity for normal chat and broad tasks.
- **Coding**: lower randomness for code generation, tool use, and implementation tasks.
- **Precise**: most deterministic for exact answers, careful edits, and low-variance tasks.

The exact numeric values should be centralized in the preset helper so they can be adjusted later without changing composer or request code.

## Error handling and edge cases

### No model registry entry found

Submit the message, include selected `thinkingMode`, and omit inference parameters. This avoids sending unsupported provider fields.

### Registry entry has no `supportedInferenceParameters`

Treat the model as supporting no explicit parameters. Submit mode metadata only. Compatibility is opt-in through advanced JSON.

### Unknown supported parameter names

Ignore unknown names. Normalize safe aliases to canonical keys.

### Unknown thinking mode in restored metadata

Parse unknown values as `general` for behavior. If a raw metadata field already exists in persisted history, preserve it where the current history model supports that without complicating rendering.

### Submit failure

If submission fails before the turn is accepted or queued, keep the selected mode so the user can retry. If the turn is accepted or queued, reset to **General**.

### Busy or streaming state

Disable the selector only when the composer itself is locked. Otherwise, allow choosing the next pending message's mode while the current turn streams, matching queued-input behavior.

### Unsupported preset fields

Silently omit unsupported preset fields. Do not show warnings.

## History and debug display

Store the selected thinking mode as per-user-turn metadata. Past user messages should show the mode in a subtle metadata location, for example `Thinking: Coding`. Assistant messages should not render a thinking mode badge.

The history display should use the parsed mode label. If the metadata is absent, no badge is shown.

## Testing plan

### Unit and model tests

Add tests for:

- Thinking mode parsing for `general`, `coding`, and `precise`.
- Case-insensitive parsing and safe fallback to `general`.
- Preset filtering when all fields are supported.
- Preset filtering when only some fields are supported.
- Empty or missing support lists producing no inference parameters.
- Alias normalization for supported parameter keys.
- Model registry parsing of `supportedInferenceParameters`.
- Model registry serialization with canonical supported parameter keys.
- Unknown supported parameter keys being ignored or omitted.

### Widget tests

Add tests for:

- Default composer mode label is **General**.
- Selecting **Coding** changes the composer label.
- Submitting an accepted turn resets the label to **General**.
- A pre-acceptance submit failure keeps the selected mode.
- User message history/debug display shows selected thinking mode metadata.

### API and request serialization tests

Add tests for:

- Selected `thinkingMode` is serialized.
- Filtered `inferenceParameters` are serialized.
- Unsupported parameters are not serialized.
- Missing registry support serializes mode metadata without inference parameters.

### Manual verification

1. Add a model entry with:

   ```json
   "supportedInferenceParameters": ["temperature", "top_p", "top_k", "min_p"]
   ```

2. Select **Coding** in the composer.
3. Send a prompt.
4. Confirm the outgoing request includes `thinkingMode: "coding"` and only the supported preset parameters.
5. Confirm the composer resets to **General**.
6. Confirm the user message shows the selected mode.

## Implementation boundaries

Keep the feature split into focused units:

- A data/model helper for mode parsing, labels, presets, and filtering.
- Model registry parsing/serialization extensions.
- Composer state and footer selector wiring.
- Request serialization and user-message metadata wiring.
- Conversation rendering for user-message mode metadata.

Avoid broad provider settings UI refactors. The only settings-panel change needed is preserving normalized `supportedInferenceParameters` from advanced model JSON.
