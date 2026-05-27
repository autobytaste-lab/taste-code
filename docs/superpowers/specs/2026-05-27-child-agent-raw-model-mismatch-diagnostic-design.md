# Child-Agent Raw Model Mismatch Diagnostic Design

Date: 2026-05-27

## Goal

Diagnose why child agents shown in `tastecode_ui` display a model different from the expected team or Brain model while preserving the current display contract: the UI must show the actual raw model value supplied by the runtime payload.

The desired outcome is not a UI fallback that hides the mismatch. The desired outcome is a clear finding of where the unexpected child-agent model first appears and, if necessary, an implementation plan targeted at that boundary.

## Current Context

The relevant Flutter UI areas are:

- `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
  - Brain/provider settings UI.
  - Saves provider models and `agentModelRouting`.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models_workforce.dart`
  - Runtime workforce/team/agent JSON parsing.
- `clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart`
  - Team and child-agent display UI.
- Chat/workforce stream handling files such as `runtime_models_chat.dart` and turn stream/event adapters.
  - Apply `team_create`, `team_get`, autonomous, and agent workforce events to chats.

The reported symptom is specifically that the UI shows a different model for child agents. The intended behavior is to show the raw runtime model value, not an inherited parent/team Brain value.

## Diagnostic Data Flow

Trace the model value through this chain:

```text
Agents Brains settings
  -> active runtime / provider model config
  -> team_create request or equivalent team launch request
  -> backend/runtime child-agent payload
  -> RuntimeWorkforceAgent.fromJson
  -> conversation workforce details UI
```

The investigation should answer one question:

```text
At which step does the child-agent model first become different from the expected value?
```

## Design Principles

1. **Raw display remains authoritative**
   - The workforce UI should not replace a child model with a parent/team model.
   - The UI should not silently inherit from Brain settings.
   - If the runtime payload says the child model is `x`, the displayed child model should be `x`.

2. **Find the failing boundary before changing behavior**
   - Do not assume the display layer is wrong.
   - Verify the settings, request payload, runtime response, parser, and renderer in order.

3. **Prefer explicit contracts over inference**
   - Every child-agent payload should ideally include the actual provider/model used.
   - Missing fields should remain distinguishable from inherited or defaulted values.

## Investigation Steps

### 1. Brain Settings Source

Inspect the Brain/provider settings source and saved settings shape:

- Confirm how provider models are represented.
- Confirm how `agentModelRouting` is represented.
- Confirm whether team child-agent roles are expected to use role-routed models.
- Confirm whether the selected Brain model is intended to affect team agents globally or only specific roles.

### 2. Team Creation Path

Find the UI/runtime path that starts team agents or creates child lanes:

- Identify the request object or tool-call payload for team creation.
- Check whether top-level `model` and `provider` are included.
- Check whether each child lane/task includes explicit `model` and `provider`.
- Check whether role or responsibility fields trigger role-based routing.

This step determines whether the unexpected model is already present before the backend/runtime responds.

### 3. Runtime Response Parsing

Inspect workforce JSON parsing:

- Confirm the exact keys accepted for child-agent model, such as `model`, `model_name`, or `modelName`.
- Confirm the exact keys accepted for provider.
- Confirm there is no accidental cross-field mapping from provider, role, lane name, responsibility, or default model fields.
- Confirm missing/empty model values remain missing/empty and are not replaced by UI-side defaults.

### 4. UI Rendering

Inspect workforce details rendering:

- Confirm the displayed model value comes directly from `RuntimeWorkforceAgent` or the equivalent parsed raw field.
- Confirm labels do not imply inheritance when the displayed field is raw.
- Avoid fallback display logic unless a later approved design changes the display contract.

## Edge Cases to Check

The diagnostic work must account for these cases:

- Child agent includes `model: ""`.
- Child agent omits the model key entirely.
- Child agent includes a role-specific model from `agentModelRouting`.
- Team has a top-level model while child agents have individual models.
- Backend normalizes model aliases, for example display name versus canonical model ID.
- Parser accepts multiple model key variants and one variant takes precedence unexpectedly.
- Provider and model are both present but one is stale or from a previous runtime event.

## Validation Plan

Validation should be selected based on where the mismatch is found:

- If parsing is involved, add or update a unit test for `RuntimeWorkforceAgent.fromJson` using representative child-agent payloads.
- If rendering is involved, add or update a widget/golden-adjacent test or targeted UI assertion that the raw parsed model is displayed without substitution.
- If request creation is involved, add or update a request-shape test proving the intended provider/model fields are sent.
- If backend/runtime defaulting is involved, document the runtime contract and adjust the implementation plan to the runtime layer rather than hiding it in Flutter UI.

## Non-Goals

This diagnostic design does not include:

- Making child-agent UI inherit the parent/team model.
- Replacing raw runtime payload values with Brain page settings.
- Hiding runtime/model mismatches behind fallback labels.
- Redesigning the Agents Brains page.
- Changing model routing policy without a separate approved design.

## Expected Output

The implementation phase should produce a concise issue finding that identifies one of these boundaries as the first mismatch point:

- Brain settings save/read shape.
- Team creation request shape.
- Backend/runtime defaulting or role-routing behavior.
- Workforce JSON parsing.
- Workforce UI rendering.

If code changes are needed, they should target only the identified boundary and preserve the raw runtime model display contract.
