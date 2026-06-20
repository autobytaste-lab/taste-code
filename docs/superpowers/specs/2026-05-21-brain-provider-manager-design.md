# Brain Provider Manager Design

## Summary

Rename the user-facing Provider Manager area to **Brain** and restructure it into a two-tab page:

1. **Provider** for provider and model configuration.
2. **Agent Brains** for team/workforce agent model assignments.

The first version is UI-first and preserves the existing runtime-compatible settings shape. It does not introduce a new top-level `brain` schema or a new routing algorithm. Agent Brain choices are saved into `agentModelRouting.responsibilities`, where each responsibility maps to existing model entry IDs.

## Goals

- Make the provider/model configuration area easier to understand by framing it as the app's Brain configuration.
- Let users configure default provider/model choices for team/workforce agent responsibilities from the Brain page.
- Keep settings compatible with current `agentModelRouting` behavior.
- Avoid broad refactoring of the existing Provider Manager implementation.
- Preserve stale or unknown settings safely instead of deleting them implicitly.

## Non-goals

- No new top-level `brain` settings object.
- No new runtime routing algorithm.
- No CLI flags or command-line configuration changes.
- No global/user-level Brain defaults.
- No launch-time per-lane override UI.
- No implementation of independent saved Brain profiles such as “Local Brain” or “Cloud Brain.”

## Product Behavior

The sidebar entry currently shown as **Provider Manager** becomes **Brain**. Opening Brain displays a page with two tabs.

### Provider Tab

The Provider tab contains the existing provider and model setup workflow:

- Enable or disable providers.
- Edit provider labels, types, base URLs, auth modes, API key env names, local flags, and priorities.
- Store provider secrets through the existing secret mechanism.
- Fetch and manage model entries.
- Save `providers` and `models` through the existing workspace settings path.

The current embedded “Agent Roles” section should no longer appear inside the Provider tab once the Agent Brains tab exists.

### Agent Brains Tab

The Agent Brains tab contains the existing responsibility-routing UI, renamed and reframed for team/workforce agents.

Rows represent curated team/workforce responsibilities, using friendly labels such as:

- Research Agent
- Planner Agent
- Architecture Agent
- Implement Agent
- QA Agent
- Review Agent
- Debug Agent
- Summary Agent
- Docs Agent
- Classification Agent
- Multimodal Agent

Internally, each row still maps to the existing responsibility keys, such as `research`, `plan`, `architecture`, `implement`, `qa`, `review`, `debug`, `summary`, `docs`, `classification`, and `multimodal`.

For version 1, a Brain means **provider + model**. Because the existing settings support ordered fallback model IDs, the first model in a responsibility list is treated as the primary Brain. Existing additional fallback entries remain visible and editable so the UI does not discard compatible current behavior.

## UI Structure

The implementation should use an incremental component structure:

- Keep the current Provider Manager state ownership where practical.
- Add a Brain page shell with local tab state.
- Reuse existing provider/model draft state and agent role draft state.
- Move the visible agent-role section from the provider content area into the Agent Brains tab.
- Update user-facing labels from Provider Manager to Brain where they describe navigation or page identity.
- Internal variable names may remain `providerManager` in the first implementation if renaming them would create unnecessary churn.

The tab selector should be compact and clear, with two labels: **Provider** and **Agent Brains**.

## Data Model

The feature uses the existing workspace settings shape:

```json
{
  "providers": {},
  "models": {},
  "agentModelRouting": {
    "enabled": true,
    "responsibilities": {
      "implement": ["openai-gpt-4.1"],
      "review": ["anthropic-claude-opus"],
      "qa": ["local-qwen"]
    }
  }
}
```

The Provider tab edits:

- `settings.providers`
- `settings.models`
- provider secrets through the existing secret flow

The Agent Brains tab edits:

- `settings.agentModelRouting.responsibilities`

No new configuration object is required for v1.

## Save Behavior

Saving from the Brain page should preserve the existing save contract that submits providers, models, and agent routing together.

Rules:

- Saving any non-empty managed Agent Brain assignment sets `agentModelRouting.enabled = true`.
- Clearing all managed Agent Brain assignments sets `agentModelRouting.enabled = false` only when no other responsibility mappings remain.
- Existing responsibility mappings outside the curated UI list are preserved.
- Duplicate and blank model IDs are removed from managed responsibility rows before saving.
- Missing model IDs remain in the draft until the user removes them.
- Disabled model entries remain selectable/visible but should be marked as disabled.
- Provider and model settings are not rewritten into a new schema.

## Error Handling

The Brain page keeps the existing Provider Manager safety behavior:

- If workspace settings JSON has a parse error, show the inline parse error and disable editing.
- If provider priority is invalid, block save with an inline error.
- If a selected Agent Brain references a missing model entry, show a missing-model warning and preserve the value.
- If a selected model's provider is disabled, show a disabled warning and preserve the value.
- If no models are configured, the Agent Brains tab explains that users must add or fetch models in the Provider tab first.
- If model fetching fails, keep that error scoped to the Provider tab and do not block editing existing Agent Brain assignments unless saving fails.

The guiding principle is safe preservation: make broken or stale configuration visible without destructive cleanup.

## Testing Plan

Flutter tests should verify:

- The sidebar entry formerly labeled Provider Manager appears as Brain.
- Opening Brain renders the Provider and Agent Brains tabs.
- The Provider tab keeps existing provider/model setup controls.
- The Agent Brains tab renders the curated responsibility rows with friendly agent labels.
- Saving an Agent Brain writes existing model entry IDs to `agentModelRouting.responsibilities`.
- Saving at least one Agent Brain enables `agentModelRouting.enabled`.
- Clearing managed Agent Brain assignments disables routing only when no other responsibility mappings remain.
- Unknown responsibility mappings are preserved.
- Missing model IDs remain visible as warnings.
- Existing Provider Manager tests are updated for the Brain label and tab structure rather than removed.

Go/runtime tests are not required for new behavior in v1 because the runtime settings schema and routing algorithm do not change. Existing config and model routing tests should continue to pass.

## Acceptance Criteria

- Users see **Brain** in the sidebar instead of **Provider Manager**.
- The Brain page has **Provider** and **Agent Brains** tabs.
- Provider setup behavior remains intact.
- Agent Brains are configured from a first-class tab, not buried inside provider editing.
- Agent Brain saves remain compatible with `agentModelRouting.responsibilities`.
- No new top-level `brain` schema is introduced.
- Existing unknown or stale routing settings are preserved unless the user explicitly removes them.
