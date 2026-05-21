# Provider Manager Agent Role Routing Design

Date: 2026-05-21
Status: Approved design; written for user spec review

## Summary

TasteCode's Provider Manager should let users assign ordered provider/model fallbacks to common agent roles without editing raw JSON. The feature adds a dedicated Agent Roles section inside Provider Manager. It edits the existing `agentModelRouting.responsibilities` setting, automatically enables agent model routing when at least one curated role has a configured fallback list, and leaves runtime routing authority with the existing Go model router.

## Goals

- Add a dedicated Agent Roles section inside Provider Manager.
- Expose a curated set of common agent responsibilities.
- Let each role have an ordered fallback list of model registry entries.
- Persist role assignments to `agentModelRouting.responsibilities`.
- Automatically set `agentModelRouting.enabled = true` when at least one curated role has a fallback list.
- Preserve unrelated provider, model, and advanced routing settings.
- Keep the implementation aligned with the existing modelrouting runtime path.

## Non-goals

- Redesign provider creation, model creation, or secret handling.
- Change per-chat provider/model routing.
- Replace or rewrite the Go model router.
- Add provider-level role declarations.
- Expose every internal normalized responsibility in the v1 UI.
- Add a separate settings endpoint only for role routing unless existing settings preservation requires backend support.

## User Decisions Captured

- The UI should configure provider/model assignments per agent role.
- Each agent role should support an ordered fallback list, not a single model.
- The editor should live in a dedicated Agent Roles section inside Provider Manager.
- Configuring any role should automatically enable agent model routing.
- The v1 UI should show a curated starter role set only.
- Visual companion was declined; text-only design is preferred.

## Current Codebase Context

Relevant existing pieces:

- Flutter Provider Manager is implemented around `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`.
- Provider Manager is opened from app adapters and state in:
  - `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
  - `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
- Flutter settings models live in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`.
- Go config already has `agentModelRouting` with `enabled` and `responsibilities` fields.
- Go routing already normalizes responsibilities and reads responsibility fallback lists in:
  - `go/internal/runtime/modelrouting/responsibility.go`
  - `go/internal/runtime/modelrouting/registry.go`
  - `go/internal/runtime/modelrouting/router.go`
- Runtime route preview and status output already surface model routing details through `go/internal/runtime/modelrouting_tools.go`.

The feature should build on these paths instead of introducing a parallel role routing abstraction.

## UX Scope

Provider Manager gains an Agent Roles section. The section shows this curated role list:

- `research`
- `plan`
- `architecture`
- `implement`
- `qa`
- `review`
- `debug`
- `summary`
- `docs`
- `multimodal`

Each role row or card shows an ordered fallback list of model entries. Each entry should use a friendly provider/model label such as:

```text
Anthropic · claude-sonnet-4-20250514
OpenAI · gpt-4.1
Local · qwen3-coder
```

Users can add model entries to a role, remove entries, and reorder entries. The stored values remain model entry IDs. The UI should explain that the first usable model is preferred and later entries are fallbacks.

The section should be separate from provider detail fields and model list editing, while still sharing the Provider Manager save lifecycle. One Save action should persist provider edits, model edits, and role-routing edits together.

## Data Model and Persistence

The feature reuses the existing workspace settings shape:

```json
{
  "agentModelRouting": {
    "enabled": true,
    "responsibilities": {
      "implement": ["anthropic-sonnet", "openai-gpt-4.1"],
      "review": ["openai-gpt-4.1", "anthropic-haiku"],
      "qa": ["local-qwen", "openai-mini"]
    }
  }
}
```

The fallback list values are model registry entry IDs, not raw model names. Each model entry already carries provider association, model name, enabled state, capabilities, context window, scores, and other routing metadata.

Save behavior:

- Preserve existing provider and model settings.
- Preserve unrelated `agentModelRouting` fields such as `defaultProfile`, `localFirst`, `fallbackPolicy`, `maxFallbacks`, and `healthCacheTTLSeconds` when present.
- Replace managed curated-role entries in `agentModelRouting.responsibilities` with the UI draft values.
- Preserve unmanaged responsibility keys outside the curated role set.
- Drop empty curated role arrays from persisted JSON.
- Set `agentModelRouting.enabled = true` when any curated role has at least one model.
- Set `agentModelRouting.enabled = false` when every curated role list is empty and there are no unmanaged responsibility mappings.
- Preserve the existing enabled state when curated role lists are empty but unmanaged responsibility mappings remain, to avoid disabling advanced config unexpectedly.

## Architecture and Components

### Flutter

The main Provider Manager layout should remain in `_ProviderSettingsPanel`. Add a focused role editor instead of embedding role logic into provider-detail field code.

Suggested component split:

- `_ProviderSettingsPanel`: owns top-level Provider Manager layout, drafts, and save orchestration.
- `_AgentRoleRoutingSection`: renders curated roles and ordered fallback lists.
- `_AgentRoleDraft`: local mutable representation of one responsibility and its selected model entry IDs.
- Helper functions to:
  - parse role drafts from `WorkspaceSettingsBody.agentModelRouting`,
  - serialize curated role drafts back into `agentModelRouting`,
  - merge curated role edits with unmanaged responsibility mappings,
  - build selectable model options from provider/model drafts,
  - produce provider/model labels for selected model entry IDs.

The Agent Roles section should use the same disabled state as Provider Manager when settings JSON has a parse error. It should use the same save button and save error handling as provider/model editing.

### Go

The Go router already supports responsibility-based model selection. The feature should avoid changing routing behavior unless tests reveal a preservation or serialization gap.

Possible backend work:

- Ensure workspace settings read/write preserves the complete `agentModelRouting` object.
- Ensure route preview/model routing tests cover configured responsibility fallback lists if existing coverage is insufficient.
- Keep `modelrouting.Resolve` as the runtime authority for actual provider/model selection.

## Data Flow

1. Provider Manager loads `WorkspaceSettingsBody`.
2. Provider and model drafts are created as they are today.
3. Agent role drafts are created from `settings.agentModelRouting.responsibilities`.
4. The Agent Roles section displays each curated role and its ordered selected model entry IDs.
5. The user adds, removes, or reorders model entries.
6. Save serializes provider drafts, model drafts, and role drafts together.
7. Runtime settings save persists `.tastecode/settings.json`.
8. Future team, autonomous, automation, and route-preview calls read the saved `agentModelRouting` through the existing model router.

## Validation and Error Handling

UI validation before save:

- A role fallback list cannot contain duplicate model entry IDs.
- A selected model entry ID that no longer exists should remain visible as `Missing model: <id>` so the user can remove or replace it.
- Disabled model entries can remain in existing lists, but should be visually marked as disabled.
- The add-model picker should prefer enabled, valid model entries.
- Empty curated role lists should be omitted from saved `responsibilities`.
- Unknown or unmanaged responsibility keys already present in config should be preserved.

Error handling:

- If settings JSON has a parse error, Agent Roles follows the existing Provider Manager disabled state.
- If save fails, reuse existing Provider Manager save failure behavior; do not partially save only providers or only roles.
- If a configured fallback model cannot be used at runtime, the existing model router diagnostics and warnings remain the source of truth.

## Testing Plan

### Flutter model tests

Add or update tests around `WorkspaceSettingsBody` and agent model routing serialization:

- Parses `agentModelRouting.enabled`.
- Parses `agentModelRouting.responsibilities` as ordered lists.
- Serializes updated role fallback lists without losing unrelated routing fields.
- Preserves unmanaged responsibility keys outside the curated role list.
- Disables routing only when curated lists and unmanaged mappings are all empty.

Likely file:

- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

### Flutter UI/widget tests

Add focused Provider Manager tests:

- Agent Roles section appears in Provider Manager.
- Curated roles render.
- A role displays ordered provider/model fallback labels.
- Adding a model entry updates the role draft.
- Removing a model entry updates the role draft.
- Reordering model entries updates the saved order.
- Saving at least one configured role sets `agentModelRouting.enabled = true`.
- Clearing curated roles disables routing only when no unmanaged mappings remain.
- Missing model IDs display as removable missing entries.

Likely location:

- An existing Provider Manager test if present, or a new focused widget test for `provider_settings_panel.dart` behavior.

### Go tests

Keep Go tests narrow because runtime routing already supports responsibility lists:

- Settings save/load preserves `agentModelRouting.responsibilities`.
- Model routing or `model_route_preview` honors configured responsibility fallback lists if existing tests do not already cover this.

Likely files:

- `go/internal/runtime/modelrouting/modelrouting_test.go`
- `go/internal/webui/server_test.go` or settings tests for save preservation.

## Acceptance Criteria

- Provider Manager has a dedicated Agent Roles section.
- The section exposes only the curated v1 role list.
- Each role supports an ordered model-entry fallback list.
- Role fallback lists save to `agentModelRouting.responsibilities`.
- Saving any non-empty curated role list enables `agentModelRouting.enabled`.
- Clearing all curated role lists disables routing only when no unmanaged mappings remain.
- Provider, model, and unrelated settings fields are preserved.
- Advanced/unmanaged responsibility mappings are not accidentally deleted.
- Runtime routing uses the saved role assignments through the existing model router.
- Focused Flutter and Go tests cover parsing, saving, UI behavior, and routing or preservation.

## Implementation Notes

- Prefer small helper functions for parse/merge/serialize logic so Provider Manager UI state does not become tangled.
- Show provider and model names together; raw model entry IDs alone are too technical for the main list.
- Keep missing/disabled model entries visible to prevent silent config loss.
- Do not duplicate router scoring or capability validation in Flutter.
- Use existing save/toast/error affordances for consistency.
