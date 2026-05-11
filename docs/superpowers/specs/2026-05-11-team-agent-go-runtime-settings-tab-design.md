# Team Agent Go Runtime Settings Tab Design

Date: 2026-05-11
Status: Approved for user spec review

## Summary

Add per-workspace Team Agent and Go Runtime configuration to the existing Flutter Settings tab. The Settings tab will expose structured controls for team-agent defaults, model/provider routing, and monitor/runtime identity while preserving the existing raw JSON escape hatch. The workspace `.tastecode/settings.json` file remains the source of truth. The Go runtime owns parsing, validation, redaction, and persistence; Flutter renders grouped forms and submits structured patches.

Changes saved from the Settings tab apply after restarting the runtime/app in v1. Running teams and the active runtime keep their original configuration.

## Goals

- Let users view and safely edit per-workspace team-agent/runtime settings from the Settings tab.
- Store editable settings in the existing workspace `.tastecode/settings.json` file.
- Group settings into Team Agents, Model Routing, Monitor/Runtime, and Advanced JSON sections.
- Keep secrets presence-only in the UI; never display raw API keys or monitor tokens.
- Validate settings in Go before saving.
- Preserve unknown and unrelated settings when writing changes.
- Clearly communicate that saved changes require restart in v1.

## Non-goals

- Live-reloading active runtime configuration.
- Mutating running team-agent jobs after a settings save.
- Building a global/default settings hierarchy for this feature.
- Adding a separate team runtime settings file.
- Storing or editing raw secrets from the structured Settings tab UI.
- Replacing all raw JSON editing with structured controls in v1.

## Chosen Approach

Use the workspace `.tastecode/settings.json` file as the source of truth, mediated by typed Go runtime APIs.

Flutter will not directly mutate JSON files. Instead, it will request a redacted typed settings view from the Go runtime and submit structured patches. The Go runtime will load the workspace settings file, merge defaults, redact secrets, validate patches, preserve unknown fields, and write the updated JSON atomically.

This approach matches the existing config architecture, keeps settings portable with the workspace, avoids creating a second source of truth, and lets Go enforce schema and safety rules consistently.

## Architecture

### Go Runtime Settings Service

Add or extend a settings service in the Go runtime/gateway layer for workspace settings. The service is responsible for:

- locating the active workspace `.tastecode/settings.json`
- loading defaults when optional sections are absent
- detecting invalid JSON and returning actionable parse errors
- producing a redacted typed settings response for the UI
- validating structured settings patches
- rejecting raw secret updates through structured saves
- merging valid editable fields into the existing JSON document
- preserving unknown fields and unrelated settings
- writing changes safely with atomic replacement or backup-before-replace behavior
- returning restart-required metadata after successful saves

The service should use existing config types and settings-loading conventions where practical. If existing config structs cannot preserve unknown fields, the implementation should use a raw JSON object merge layer for save operations so unrelated or future settings are not dropped.

### Flutter Settings Tab

The existing right-panel Settings tab becomes a structured settings screen with an advanced raw JSON editor. Flutter responsibilities are:

- request the redacted settings view from the runtime
- render grouped controls for safe editable fields
- track dirty state and local validation hints
- submit structured patches to Go
- render field-level validation errors from Go
- show secret presence/status rows without raw values
- show a persistent restart-required callout after successful saves
- keep existing right-panel tab behavior intact

Flutter should not infer secret values, write secrets, or directly update the workspace settings file.

## Settings Data Model

The feature extends the current `.tastecode/settings.json` shape. Existing relevant sections include:

```json
{
  "agentModelRouting": {
    "enabled": false
  },
  "monitor": {
    "enabled": false,
    "coordinatorURL": "",
    "token": "",
    "runtimeID": "",
    "name": "",
    "labels": {},
    "snapshotIntervalMs": 5000,
    "queueSize": 128
  },
  "performance": {
    "agentLaneParallelism": 0
  }
}
```

Add a focused `teamAgent` section for launch defaults:

```json
{
  "teamAgent": {
    "laneCount": 3,
    "isolateWorkspace": true,
    "privacy": "allow_cloud",
    "timeoutSeconds": 600,
    "defaultProvider": "",
    "defaultModel": "",
    "defaultBaseURL": "",
    "defaultResponsibility": "",
    "defaultComplexity": ""
  }
}
```

### Team Agent Defaults

Editable fields:

- `laneCount`
- `isolateWorkspace`
- `privacy`
- `timeoutSeconds`
- `defaultProvider`
- `defaultModel`
- `defaultBaseURL`
- `defaultResponsibility`
- `defaultComplexity`

These defaults apply to new team/autonomous agent runs after restart. Missing fields fall back to runtime defaults.

### Model / Provider Routing

Editable fields should include safe model/provider routing values already represented by the current config shape, including `agentModelRouting`, model entries, provider route metadata, and safe base URL/model/provider strings where supported.

Raw API keys and secret-like provider fields are not editable through the structured Settings tab. The UI may show provider secret presence metadata separately.

### Monitor / Runtime Identity

Editable fields:

- `monitor.enabled`
- `monitor.coordinatorURL`
- `monitor.runtimeID`
- `monitor.name`
- `monitor.labels`
- `monitor.snapshotIntervalMs`
- `monitor.queueSize`

Non-editable fields:

- `monitor.token` raw value
- any secret-like monitor credential

The UI shows token presence only, for example “Configured” or “Not configured,” and may include the detected source such as settings or environment when the runtime can determine it safely.

## API Shape

Use the project’s existing gateway/workspace route conventions. Conceptually, the runtime needs three operations:

```text
GET  /v1/workspaces/{workspaceId}/settings
PUT  /v1/workspaces/{workspaceId}/settings
POST /v1/workspaces/{workspaceId}/settings/validate
```

A redacted settings response should include:

```json
{
  "workspacePath": "/path/to/project",
  "settingsPath": "/path/to/project/.tastecode/settings.json",
  "settings": {
    "teamAgent": {},
    "agentModelRouting": {},
    "monitor": {},
    "providers": {},
    "models": {},
    "performance": {}
  },
  "secrets": {
    "monitor.token": {
      "configured": true,
      "source": "settings"
    },
    "providers.openai.apiKey": {
      "configured": true,
      "source": "environment"
    }
  },
  "restartRequired": false,
  "schemaVersion": 1
}
```

A successful save response returns the updated redacted settings, any warnings, and `restartRequired: true`.

## Validation Rules

The Go runtime validates all structured patches before writing. Validation includes:

- `laneCount` must be greater than zero and within a practical upper bound.
- `timeoutSeconds` must be positive and within a practical upper bound.
- `privacy` must be one of the supported privacy values, such as `local_only`, `allow_cloud`, or `cloud_preferred`.
- provider names, complexity values, and responsibility values must use known values or be empty for default behavior.
- URL fields such as `defaultBaseURL` and `monitor.coordinatorURL` must be empty or URL-shaped.
- monitor snapshot interval and queue size must be positive and within reasonable bounds.
- monitor label keys and values must be strings with reasonable length limits.
- structured saves must reject secret-like fields, including raw tokens and API keys.
- model/provider routing saves should warn when a route references incomplete or unavailable provider/model data.

Invalid saves return field-level errors and do not modify the settings file. Valid saves may return non-blocking warnings, including the restart-required warning.

## Flutter UX

The Settings tab contains five main areas.

### Header

Show:

- workspace/project name
- settings file path
- status badge: Loaded, Unsaved changes, Invalid, or Restart required
- actions: Reload, Save, Advanced JSON

### Team Agents

Controls:

- lane count number field
- isolate workspace toggle
- privacy dropdown
- timeout seconds field
- default provider/model/base URL fields
- default responsibility/complexity selectors when supported

Help text states that these values apply to new team/autonomous agent runs after restart.

### Model Routing

Controls:

- enable/disable agent model routing
- route rows grouped by responsibility where configured
- provider/model/base URL fields for each route
- route preview or status text when available
- warnings for missing provider/model info

### Monitor / Runtime

Controls:

- enabled toggle
- coordinator URL field
- runtime ID and name fields
- labels editor
- snapshot interval and queue size fields
- token presence row that never shows the raw token

### Advanced JSON

Keep the current raw settings editor as an escape hatch. It should be clearly marked as advanced. Raw save should go through Go validation/redaction where feasible. If raw JSON is invalid, the structured controls are disabled and the raw editor shows the parse error so the user can repair the file.

## Error Handling and Safety

### Load Errors

If `.tastecode/settings.json` is missing, Go returns defaults and indicates that the file will be created on save. If JSON is invalid, Go returns the parse error and raw content. Flutter disables structured controls and shows the raw JSON editor for repair.

If the workspace path is unavailable or outside allowed roots, the API rejects the request.

### Save Errors

Invalid saves return field-level errors and do not modify the settings file. Write failures return a clear error and leave the original file intact.

### Write Safety

Go writes with atomic replacement where possible, using a temporary file and rename. If atomic replacement is not available for a platform/filesystem edge case, Go should keep a backup before replacing. Existing unknown settings and unrelated sections are preserved.

### Secret Safety

Raw secrets are never returned to Flutter. Structured Settings-tab saves reject secret-like fields. Secret rows show only presence and safe source metadata.

### Runtime Behavior

Saved changes do not mutate the active runtime config in v1. Running teams keep their original launch config. The UI always communicates that changes apply after restarting the runtime/app.

## Testing Strategy

### Go Config/API Tests

- Load defaults when `teamAgent` is absent.
- Preserve unknown settings and unrelated sections when saving.
- Redact monitor tokens and provider API keys in settings responses.
- Reject raw secret updates through structured settings saves.
- Validate field bounds and enum values.
- Validate URL-like fields.
- Return `restartRequired: true` after a successful save.
- Handle invalid JSON without overwriting the file.
- Verify atomic write or backup behavior.

### Flutter Model/Controller Tests

- Parse redacted settings API responses into runtime settings models.
- Track dirty state for structured controls.
- Show field-level validation errors.
- Show restart-required state after save.
- Ensure secret fields render only as presence/status rows.

### Flutter Widget Tests

- Settings tab renders Team Agents, Model Routing, Monitor/Runtime, and Advanced JSON sections.
- Save button is disabled when local validation fails.
- Reload restores server values.
- Advanced JSON parse/save errors are visible.
- Existing right-panel tab behavior remains unchanged.

## Implementation Order

The future implementation plan should proceed in this order:

1. Add Go settings DTOs, validation, redaction, merge, and persistence tests.
2. Add or extend Go runtime/gateway settings endpoints.
3. Add Flutter settings response/patch models and controller state.
4. Build the structured Settings tab sections.
5. Preserve and harden the Advanced JSON editor.
6. Add widget tests and update docs/help text.

## Open Decisions

No open product decisions remain for this spec. Route names and exact Go package placement should follow existing gateway/runtime conventions during implementation planning.
