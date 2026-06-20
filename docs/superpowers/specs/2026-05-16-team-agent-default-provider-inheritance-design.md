# Team Agent Default Provider Inheritance Design

Date: 2026-05-16
Status: Approved for user spec review

## Summary

Team, autonomous, and automation agent lanes should inherit the main runtime default provider when no lane provider is explicitly supplied. The inherited value comes from the workspace runtime config `FeatureConfig.DefaultProvider`. The feature inherits only the provider, not the model or base URL, and it applies before model routing so routing can still choose an appropriate model within the inherited provider constraint.

## Goals

- Make blank team-agent lanes use the same default provider as the main runtime configuration.
- Preserve explicit lane provider overrides.
- Preserve existing top-level autonomous and automation provider overrides.
- Keep model and base URL selection under existing routing logic.
- Cover `team_create`, roadmap-derived teams, autonomous lanes, and automation lanes that delegate through team creation.
- Avoid changing standalone `agent`, worker, and route-preview behavior.

## Non-goals

- Inheriting the main model or base URL.
- Changing global model-router semantics for every route request.
- Adding a new user-facing top-level `team_create.provider` field.
- Validating provider names in a new custom validation path.
- Changing low-level agent store defaults such as `defaultAgentModel`.

## Chosen Approach

Inject the workspace default provider into `teamAgentLaunch` values in the `team_create` launch path before calling `resolveTeamAgentRoute`.

This approach centralizes the behavior at the point where team lanes are converted into routed agent inputs. Because autonomous and automation flows already build team tasks and delegate to `team_create`, they inherit the behavior without duplicate logic. Standalone agent launches and model route previews remain unchanged.

## Architecture

The implementation should add a small helper near the team creation and routing helpers in `go/internal/runtime/handler_builtins.go`.

The helper will:

1. Accept a `teamAgentLaunch` and return an updated launch plus warnings.
2. If `launch.Provider` is non-empty, return it unchanged.
3. Resolve the lane workspace using `launch.WorkspaceDir`, falling back to the current working directory in the same way route resolution does.
4. Load workspace config with `config.LoadFromDir`.
5. Read `FeatureConfig.DefaultProvider`.
6. If the configured default provider is non-empty, set `launch.Provider` to that value.
7. Return warnings instead of failing when config loading or cwd resolution fails.

`handleTeamCreateBuiltin` will call this helper for each launch immediately before `resolveTeamAgentRoute(launch)`. That makes the inherited provider part of `modelrouting.ExplicitModelOverride.Provider` when the router receives the route request.

## Data Flow and Precedence

Provider precedence is:

1. **Lane explicit provider wins.** If a `team_create` task, autonomous lane, or automation-derived lane includes `provider`, that value is preserved.
2. **Top-level autonomous and automation provider stays explicit.** Existing code copies top-level `provider` into generated lane task maps when the lane has no provider. By the time the task reaches `team_create`, it is a lane provider and therefore wins.
3. **Workspace default provider fills remaining blanks.** If a lane reaches `team_create` without a provider, `team_create` loads workspace config and fills the provider from `FeatureConfig.DefaultProvider` when present.
4. **Model routing chooses model under that provider.** The model router receives the filled provider as `Explicit.Provider`. It can select a suitable model, base URL, capabilities, privacy, responsibility, complexity handling, and fallbacks using existing logic.
5. **Agent manifest persists routed metadata.** `applyTeamRouteToAgentInput` copies the route decision into `tools.AgentInput`, and `tools.ExecuteAgent` persists the resulting provider and route metadata in the agent manifest.

This means a workspace default provider such as `openai` constrains blank team lanes to OpenAI while still letting routing choose the lane-appropriate model.

## Error Handling and Edge Cases

Provider inheritance is best-effort and non-fatal.

- If no `defaultProvider` is configured, leave the lane unchanged.
- If config loading fails, append a warning like `task <id> provider inheritance skipped: load config: ...` and continue to normal route resolution.
- If cwd resolution fails, append a warning and continue to normal route resolution.
- If the lane has an explicit provider, do not override it.
- If top-level autonomous or automation provider exists, it remains explicit because those flows already copy it into generated lanes.
- If the inherited provider name is unknown or unusable, let the model router surface its normal warnings or errors.
- Roadmap-derived teams use the resolved planning workspace as the config root because their `WorkspaceDir` is already set during planning launch construction.
- The feature never copies default model or base URL.

## Testing

Add focused Go tests around the runtime team launch path. Tests should avoid network calls and can use existing deterministic agent-runner hooks.

Recommended coverage:

1. **Blank team lane inherits workspace default provider**
   - Create a temporary workspace with `.tastecode/settings.json` containing `defaultProvider`.
   - Run `team_create` with a task that has no provider.
   - Assert the returned agent metadata or persisted manifest contains the inherited provider.

2. **Explicit lane provider wins**
   - Configure workspace default provider to one value.
   - Supply a different task-level provider.
   - Assert the task-level provider is preserved.

3. **Autonomous inherits through team_create**
   - Start autonomous mode with no top-level provider and no lane provider.
   - Configure workspace default provider.
   - Assert generated lane agents use the default provider.

4. **Top-level autonomous provider wins over workspace default**
   - Configure workspace default provider to one value.
   - Supply a different top-level autonomous provider.
   - Assert generated lane agents use the top-level provider.

5. **No default provider preserves current behavior**
   - Use a workspace without `defaultProvider`.
   - Run a blank-provider team lane.
   - Assert no new provider is injected by inheritance.

## Implementation Notes

- Keep the helper small and local to runtime team creation.
- Avoid changing `modelrouting.Resolve` global behavior.
- Avoid changing `tools.AgentStore.ExecuteAgent` model/provider default behavior.
- Include route/provider values in existing debug logs where practical to ease diagnosis.
- If tests need router determinism, configure a minimal routing registry in the temporary workspace or assert the manifest field produced by inherited explicit provider input.

## User Review Notes

This design intentionally chooses provider-only inheritance. It does not inherit model or base URL from the main runtime configuration. It also does not apply to standalone agent or worker launches.
