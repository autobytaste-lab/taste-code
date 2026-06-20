# TasteCode Settings Single Source Design

Date: 2026-05-29

## Summary

TasteCode should manage user-facing configuration through a shared Go Settings Service. The service treats `~/.tastecode/settings.json` as the canonical user configuration, supports a small explicit workspace override layer, stores credential references instead of secrets, and exposes one effective settings view for both CLI and Web UI consumers.

The first version focuses on essentials: active runtime/provider, model registry, provider registry, credential references, and fields needed by the Web Settings UI. Advanced operational settings such as monitor, Tailscale, team-agent tuning, knowledge graph, and performance knobs remain readable and preserved, but are not the main managed surface unless already required by the user-facing settings UI.

## Goals

- Make `~/.tastecode/settings.json` the primary source of truth for user configuration.
- Let workspace settings override only an explicit allowlist of project-specific fields.
- Give CLI and Web UI the same settings behavior by routing both through one shared service.
- Store credential references such as `apiKeyEnv` and `oauthTokenEnv`, not secret values.
- Preserve legacy and unknown fields unless the service is intentionally migrating managed fields.
- Automatically migrate compatible legacy settings on save in a visible, explainable way.
- Return effective settings with provenance so users can understand where values come from.

## Non-goals

- Building a full profile system in v1.
- Migrating monitor, Tailscale, team-agent advanced settings, or knowledge graph settings into the main management surface.
- Introducing encrypted secret storage in v1.
- Removing support for existing workspace `.tastecode/settings.json` files.
- Rewriting unrelated runtime configuration behavior outside the settings-management path.

## Current context

The repository already contains several pieces of settings infrastructure:

- `go/internal/config/types.go` defines broad runtime configuration structures and defaults.
- `go/internal/config/workspace_settings.go` loads, validates, redacts, and saves structured workspace settings for the Web UI.
- `go/internal/webui/settings_handlers.go` exposes HTTP handlers for settings operations.
- Runtime and CLI behavior also read provider, model, and auth-related fields.

The main design issue is that settings behavior is split across layers. Workspace settings, user settings, raw JSON, environment variables, runtime defaults, and web-specific patch logic can all affect the final result. The new design centralizes the managed behavior without removing compatibility with existing files.

## Architecture

Introduce or refactor toward a focused Settings Service in Go. The service owns loading, merging, validation, migration, save behavior, and effective config generation.

Recommended boundaries:

- `internal/config`: settings data types, defaults, validation helpers, atomic JSON file read/write, merge utilities.
- Settings Service layer: canonical user settings, workspace allowlist overrides, migration-on-save, credential-reference policy, effective settings with provenance.
- `internal/webui/settings_handlers.go`: HTTP adapter that calls the service and serializes responses.
- CLI/runtime commands: service consumers for user-facing provider/model/settings operations.

The Web UI and CLI should not independently decide how settings merge. They should call the same service operations and display the returned values, warnings, errors, migration results, and provenance.

## Canonical user schema

The canonical file is `~/.tastecode/settings.json`.

The v1 managed user-facing schema should use existing TasteCode field names where possible:

```json
{
  "schemaVersion": 1,
  "defaultProvider": "openai",
  "model": "gpt-4.1",
  "conversationDisplay": "clean",
  "providers": {
    "openai": {
      "type": "openai",
      "enabled": true,
      "baseURL": "https://api.openai.com/v1",
      "openAIAPI": "responses",
      "apiKeyEnv": "OPENAI_API_KEY"
    }
  },
  "models": {
    "openai": {
      "gpt-4.1": {
        "displayName": "GPT-4.1",
        "contextWindow": 1047576
      }
    }
  }
}
```

Managed v1 fields include:

- `defaultProvider`
- `model`
- `conversationDisplay`
- `providers`
- provider fields such as `type`, `enabled`, `baseURL`, `openAIAPI`, `auth`, `apiKeyEnv`, `oauthProvider`, `oauthTokenEnv`, and `oauthTokenPath`
- `models`
- model metadata that is already used by CLI or Web UI

Unknown provider/model fields should be preserved to avoid breaking custom provider definitions.

## Credential policy

New managed writes must store credential references only. Supported references include:

- `apiKeyEnv`
- `oauthTokenEnv`
- `oauthTokenPath` when already supported by runtime behavior

The service must reject new managed writes for inline secret values such as:

- `apiKey`
- `token`
- `clientSecret`
- `oauthClientSecret`
- similar secret-looking fields under managed provider settings

Legacy inline secrets may be detected and reported for compatibility, but the service must not copy them into canonical user settings during migration. The migration warning should tell the user to set an environment variable and configure the matching reference field.

Missing environment variables are warnings during settings management unless the selected provider is being used immediately for a runtime operation that requires credentials.

## Workspace overrides

Workspace settings remain at `<workspace>/.tastecode/settings.json`, but v1 treats them as a small override layer.

The effective load order is:

1. built-in defaults
2. canonical user settings from `~/.tastecode/settings.json`
3. workspace allowlist overrides from `<workspace>/.tastecode/settings.json`
4. runtime environment resolution for referenced credentials

The workspace override allowlist for v1 is:

- `defaultProvider`
- `model`
- `baseURL` or provider endpoint fields needed for local project runtimes
- `conversationDisplay`
- selected non-secret provider behavior fields such as `openAIAPI` and `auth`
- safe performance fields only when already exposed as user-facing controls

Workspace settings must not override credential references in v1. Managed workspace writes must reject `apiKeyEnv`, `oauthTokenEnv`, inline secrets, OAuth client secrets, and token values.

Unknown workspace fields are preserved. Advanced settings that already live in workspace files remain readable and non-destructive, but they are not part of the v1 user-facing management surface.

## Effective settings and provenance

The service should expose an effective settings view for UI and CLI use. For important user-facing fields, the view should include:

- final value
- source layer: default, user, workspace, or environment
- source path where applicable
- whether it overrides a lower-precedence value
- validation warnings related to the value

Example field provenance shape:

```json
{
  "value": "gpt-4.1",
  "source": "workspace",
  "path": "/repo/.tastecode/settings.json",
  "overrides": "user"
}
```

This lets the CLI and Web UI explain answers such as which model is active and why.

## Save and migration behavior

Migration runs during save through the shared service, not as a background rewrite.

Save behavior:

- User-scope changes write to `~/.tastecode/settings.json`.
- Workspace-scope changes write only allowlisted fields to `<workspace>/.tastecode/settings.json`.
- Combined Web UI saves are split by scope before writing.
- Writes are atomic.
- Malformed JSON prevents overwrite and returns a structured parse error.

Migration-on-save behavior:

- Supported runtime/provider/model fields that exist only in workspace settings are promoted into canonical user settings unless explicitly saved as workspace overrides.
- When a promoted field is not on the workspace override allowlist, the service removes that managed legacy field from the workspace settings file after the user settings write succeeds.
- When a promoted field is on the workspace override allowlist, the service keeps it in workspace settings only if the save request marks it as a workspace override; otherwise it is removed after the user settings write succeeds.
- Allowlisted project overrides remain in workspace settings.
- Non-allowlisted user-level fields in workspace settings are treated as legacy and migrated into user settings when safe.
- Inline secrets are not copied. The service returns warnings that explain how to replace them with env-var references.
- Unknown fields are preserved in their original files.
- Advanced settings such as monitor and Tailscale stay where they are unless later brought into scope.

Migration results should be returned to callers and shown to users. Example messages:

- `Saved to user settings: ~/.tastecode/settings.json`
- `Kept workspace override: .tastecode/settings.json:model`
- `Legacy inline secret found at providers.openai.apiKey; set OPENAI_API_KEY and use apiKeyEnv`
- `Preserved unknown field: providers.foo.experimentalFlag`

## Service API

The service should provide a compact API for adapters:

- `LoadUserSettings()`
- `LoadWorkspaceOverrides(workspace)`
- `LoadEffectiveSettings(workspace)`
- `ValidateSettingsChange(change)`
- `SaveSettingsChange(change)`
- `MigrateOnSave(change)`
- `ExplainSetting(path)`

Exact Go naming can change during implementation, but these operations define the boundary. Web handlers and CLI commands should call these operations rather than reshaping settings JSON directly.

## Web UI behavior

`settings_handlers.go` should become a thin adapter:

- GET settings calls `LoadEffectiveSettings`.
- PATCH settings sends scoped changes to `SaveSettingsChange`.
- Responses include values, provenance, validation errors, migration results, and warnings.
- Secret fields are never returned as values.
- Legacy inline secrets are displayed only as warnings or configured-state indicators.

The Web UI should make scope visible when editing fields: user setting versus workspace override. If a user changes a field that is not workspace-allowlisted, the UI should save it as a user setting.

## CLI behavior

CLI commands for provider/model/settings management should use the same service. Commands such as setting the default provider, setting the active model, listing providers, showing effective config, or explaining a setting should produce the same results as the Web UI.

The CLI should be able to show:

- effective provider and model
- whether a value came from user settings or workspace override
- credential reference status, without printing secrets
- migration warnings after saves

## Validation and errors

Validation rules:

- `defaultProvider` must reference an enabled provider.
- `model` should be known for the selected provider, or return a warning if custom models are allowed.
- `baseURL` must be a valid URL when present.
- `openAIAPI` must be one of the supported API modes.
- `auth` must be one of the supported auth modes.
- Credential reference names must be valid environment variable names.
- Managed writes must reject inline secrets.
- Workspace writes must reject non-allowlisted fields.

Error handling:

- Malformed JSON returns a structured parse error and does not overwrite the file.
- Partial save failure must not corrupt settings because writes are atomic.
- Migration conflicts return warnings and preserve original unknown data.
- Missing credential environment variables are warnings during settings management.

## Testing strategy

Focus tests on the service boundary first:

- loading defaults when no settings files exist
- user settings overriding defaults
- workspace allowlist fields overriding user settings
- workspace non-allowlisted fields migrating to user settings on save
- inline secrets being detected, not copied, and reported
- unknown fields being preserved
- invalid provider, model, URL, auth mode, API mode, and env var names returning structured errors
- malformed JSON returning parse errors without overwriting files
- Web UI handlers calling the service instead of duplicating merge logic
- CLI commands using the same service path as Web UI handlers

## Rollout plan

1. Add the Settings Service and tests around load, merge, validate, provenance, and atomic save behavior.
2. Route Web UI settings handlers through the service while preserving existing response compatibility where practical.
3. Route CLI provider/model/settings commands through the service.
4. Add migration-on-save results and warnings to both Web UI and CLI responses.
5. Keep advanced settings readable and preserved while limiting the v1 management surface to user-facing runtime/provider/model configuration.

## Future extension: profiles

The schema should not block profiles. A later version can add named profiles in user settings, with workspace files selecting a profile plus allowlisted project overrides. Profiles are intentionally deferred so v1 can solve the immediate single-source-of-truth problem without adding a new mental model.
