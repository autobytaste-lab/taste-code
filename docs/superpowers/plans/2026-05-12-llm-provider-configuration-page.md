# LLM Provider Configuration Page Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a TasteCode LLM provider configuration page inspired by the attached LobeHub settings screenshot: searchable provider list on the left, selected provider details on the right, write-only credential entry, connectivity check, model list management, and per-model enable toggles.

**Architecture:** Extend the existing Go settings/provider control plane instead of creating a separate settings store. Go owns provider DTOs, secret redaction, validation, persistence, connectivity checks, model fetching, and active-provider switching. Flutter renders a two-pane provider settings surface inside the existing Settings experience and calls typed APIs. `.tastecode/settings.json` remains the persisted source of truth for provider profiles, model registry entries, routing metadata, and non-secret provider settings.

**Tech Stack:** Go `internal/config`, `internal/webui`, `internal/api`, `internal/runtime/modelrouting`; Flutter/Dart Material UI in `clients/flutter/tastecode_ui`; existing `RuntimeSettings`, provider APIs, settings save APIs, and widget/model tests.

---

## Reference UX From Attached Image

The target page should borrow the information architecture, not the exact visual theme:

- A Settings shell remains visible.
- A provider list pane supports search, enabled/disabled grouping, provider status dots, and add-provider action.
- The detail pane shows selected provider brand/name, enable toggle, API key field, proxy/base URL field, connectivity check, and model list.
- The model list supports search, fetch models, add custom model, tabs/categories, enabled/disabled sections, metadata, and per-model toggles.
- Secrets are never displayed after save. API key fields are write-only with reveal/clear affordances.

TasteCode should keep its current dark UI language and compact operational layout; do not copy LobeHub branding or light visual styling.

---

## Current Codebase Integration Points

- `go/internal/config/types.go`
  - Existing `providers`, `models`, `agentModelRouting`, `defaultProvider`, `model`, `baseURL`.
  - Existing `ProviderEndpointConfig` and `ModelRegistryEntryConfig`.
  - Existing `SetProviderSelectionInSettings`.

- `go/internal/config/workspace_settings.go`
  - Existing `WorkspaceSettingsBody`.
  - Existing redaction and secret-state support.
  - Structured settings currently rejects secret writes.

- `go/internal/webui/server.go`
  - Existing `/api/providers`, `/api/providers/models`, `/api/providers/switch`, `/api/settings`.
  - Existing provider DTOs: `ProviderChoice`, `ProviderSwitchRequest`, `ProviderSwitchResult`.

- `go/cmd/tastecode/main.go`
  - Existing `replProviderChoices`, `SwitchProvider`, active provider propagation to web chats.

- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Existing `RuntimeProviderChoice`, `RuntimeProviderState`, `WorkspaceSettingsBody`.

- `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
  - Existing Settings UI with Team Agents, Model Routing, Monitor/Runtime, Tailscale, Advanced JSON.

- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
  - Existing provider loading, switching, model switching, settings saves.

---

## Data Model

### Provider Profile View

Add UI-facing provider profile DTOs in Go, backed by the existing settings shape:

```go
type ProviderProfileView struct {
	ID              string                  `json:"id"`
	Label           string                  `json:"label"`
	Type            string                  `json:"type"`
	BaseURL         string                  `json:"baseUrl,omitempty"`
	OpenAIAPI       string                  `json:"openAIAPI,omitempty"`
	Auth            string                  `json:"auth,omitempty"`
	APIKeyEnv       string                  `json:"apiKeyEnv,omitempty"`
	Enabled         bool                    `json:"enabled"`
	Available       bool                    `json:"available"`
	Active          bool                    `json:"active"`
	Local           bool                    `json:"local"`
	Priority        int                     `json:"priority,omitempty"`
	Secret          SecretState             `json:"secret"`
	Health          ProviderHealthView      `json:"health,omitempty"`
	Models          []ProviderModelView     `json:"models,omitempty"`
	SupportedModels []ProviderModelTemplate `json:"supportedModels,omitempty"`
	Warnings        []string                `json:"warnings,omitempty"`
}
```

### Model View

```go
type ProviderModelView struct {
	ID               string   `json:"id"`
	ProviderID       string   `json:"providerId"`
	Model            string   `json:"model"`
	Enabled          bool     `json:"enabled"`
	Capabilities     []string `json:"capabilities,omitempty"`
	Responsibilities []string `json:"responsibilities,omitempty"`
	ContextWindow    uint32   `json:"contextWindow,omitempty"`
	MaxOutputTokens  uint32   `json:"maxOutputTokens,omitempty"`
	Quality          int      `json:"quality,omitempty"`
	Speed            int      `json:"speed,omitempty"`
	Cost             int      `json:"cost,omitempty"`
	Source           string   `json:"source,omitempty"`
}
```

### Write Requests

Use dedicated request types instead of exposing raw settings maps to the UI:

```go
type ProviderProfilePatch struct {
	Label     string `json:"label,omitempty"`
	Type      string `json:"type,omitempty"`
	BaseURL   string `json:"baseUrl,omitempty"`
	OpenAIAPI string `json:"openAIAPI,omitempty"`
	Auth      string `json:"auth,omitempty"`
	APIKeyEnv string `json:"apiKeyEnv,omitempty"`
	Enabled   *bool  `json:"enabled,omitempty"`
	Local     *bool  `json:"local,omitempty"`
	Priority  *int   `json:"priority,omitempty"`
}

type ProviderSecretPatch struct {
	APIKey string `json:"apiKey"`
	Clear  bool   `json:"clear,omitempty"`
}

type ProviderModelPatch struct {
	ID               string   `json:"id"`
	Model            string   `json:"model"`
	Enabled          *bool    `json:"enabled,omitempty"`
	Capabilities     []string `json:"capabilities,omitempty"`
	Responsibilities []string `json:"responsibilities,omitempty"`
	ContextWindow    uint32   `json:"contextWindow,omitempty"`
	MaxOutputTokens  uint32   `json:"maxOutputTokens,omitempty"`
	Quality          int      `json:"quality,omitempty"`
	Speed            int      `json:"speed,omitempty"`
	Cost             int      `json:"cost,omitempty"`
}
```

Important: `ProviderSecretPatch` is write-only. No API response returns raw API key material.

---

## API Shape

Add focused provider-management endpoints to `go/internal/webui/server.go`.

```text
GET    /api/provider-settings
GET    /api/provider-settings/{providerId}
POST   /api/provider-settings
PATCH  /api/provider-settings/{providerId}
DELETE /api/provider-settings/{providerId}

POST   /api/provider-settings/{providerId}/secret
POST   /api/provider-settings/{providerId}/check
POST   /api/provider-settings/{providerId}/fetch-models
POST   /api/provider-settings/{providerId}/models
PATCH  /api/provider-settings/{providerId}/models/{modelId}
DELETE /api/provider-settings/{providerId}/models/{modelId}
POST   /api/provider-settings/{providerId}/activate
```

Keep existing endpoints:

- `/api/providers` for the compact provider selector in chat/composer.
- `/api/providers/models` for active-provider model suggestions.
- `/api/providers/switch` for active provider switching.

The new provider-settings endpoints are for editing persisted provider profiles and model registry entries.

---

## Persistence Strategy

Persist non-secret settings into `.tastecode/settings.json`:

```json
{
  "defaultProvider": "anthropic",
  "model": "claude-sonnet-4-6",
  "baseURL": "https://api.anthropic.com",
  "providers": {
    "anthropic": {
      "type": "anthropic",
      "baseURL": "https://api.anthropic.com",
      "auth": "api_key",
      "apiKeyEnv": "ANTHROPIC_API_KEY",
      "enabled": true,
      "priority": 90
    }
  },
  "models": {
    "anthropic-claude-sonnet-4-6": {
      "provider": "anthropic",
      "model": "claude-sonnet-4-6",
      "capabilities": ["tool_call", "reasoning"],
      "responsibilities": ["implement", "qa", "review"],
      "contextWindow": 200000,
      "enabled": true
    }
  }
}
```

Secrets:

- Prefer environment variables through `apiKeyEnv` for v1.
- Allow direct API key save only through `POST /api/provider-settings/{providerId}/secret`.
- If direct API key persistence is implemented in v1, store it under `providers.<id>.apiKey`, preserve it across structured saves, redact it everywhere, and record `secrets["providers.<id>.apiKey"]`.
- Never accept direct API key writes through generic `WorkspaceSettingsPatch`.
- Consider platform keychain storage as a later hardening task.

---

## Provider Catalog

Add a provider catalog in Go so the UI can show enabled and disabled providers consistently.

V1 built-in provider templates:

- Anthropic: `type=anthropic`, default base URL `https://api.anthropic.com`, env `ANTHROPIC_API_KEY`.
- OpenAI: `type=openai`, default base URL `https://api.openai.com/v1`, env `OPENAI_API_KEY`.
- Codex/OpenAI OAuth: `type=openai`, `auth=oauth`, existing Codex OAuth flow.
- OpenAI-compatible local: `type=openai-compatible`, default base URL `http://localhost:1234/v1`, `api=responses`, `auth=none`.
- xAI: `type=xai`, default env `XAI_API_KEY`.
- DashScope: `type=dashscope`, default env `DASHSCOPE_API_KEY`.
- Custom OpenAI-compatible: user-created provider with editable ID/base URL/auth.

Provider catalog entries can be shown as disabled when absent from `providers`, and enabled when persisted or built-in-active.

---

## Flutter UX

### Placement

Add a dedicated "Service Model" or "Providers" settings sub-view in the existing Settings surface. It should be reachable from:

- Settings sidebar/tab.
- Current provider selector overflow action: "Configure providers".

### Layout

Use a responsive two-pane layout:

- Provider list pane:
  - fixed width on desktop, full-screen list on narrow widths,
  - search field,
  - add provider button,
  - "Enabled" and "Disabled" groups,
  - provider icon/initial, label, type, active indicator, health/status dot.

- Provider detail pane:
  - header: provider label, type/brand, active status, enable toggle,
  - fields: API key/write-only secret, API key env, base/proxy URL, auth mode, OpenAI API mode where relevant,
  - actions: Save, Activate, Check, Fetch models,
  - secret status row: configured from settings/env/missing,
  - connectivity result row with success/failure details,
  - model list toolbar with search, tabs, fetch, add, overflow menu,
  - enabled/disabled model sections with per-row toggle.

### Model Rows

Each model row should show:

- display model name,
- raw model ID chip,
- capability chips,
- context window chip,
- responsibility chips,
- enable toggle,
- optional edit/delete menu.

Do not use large marketing-style cards. Use compact rows and dividers so the page remains operational and scannable.

### Empty and Error States

- No provider selected: show a minimal empty detail state with "Select a provider".
- No models: show "No models configured" plus Fetch/Add actions.
- Missing API key: show non-blocking warning and disable Check when auth requires a key and no key/env is configured.
- Invalid base URL: inline field error; do not save.
- Fetch failure: keep existing models and show error row.

---

## Backend Tasks

### Task 1: Provider settings DTOs and tests

**Files:**
- Modify: `go/internal/config/workspace_settings.go`
- Create: `go/internal/config/provider_settings.go`
- Test: `go/internal/config/provider_settings_test.go`

- [ ] Add provider/model view DTOs.
- [ ] Add provider catalog templates.
- [ ] Build `LoadProviderSettingsView(workspace string)` from `.tastecode/settings.json`.
- [ ] Merge built-in templates, configured providers, active provider state, model registry entries, and secret states.
- [ ] Add tests for default catalog, configured provider parsing, model grouping, secret redaction, and unknown-field preservation.

### Task 2: Provider profile persistence

**Files:**
- Modify: `go/internal/config/provider_settings.go`
- Test: `go/internal/config/provider_settings_test.go`

- [ ] Implement `SaveProviderProfilePatch(workspace, providerID, patch)`.
- [ ] Validate provider ID, provider type, URL fields, auth mode, priority, and local flag.
- [ ] Preserve unrelated settings and unknown provider fields.
- [ ] Add create/delete behavior for custom providers.
- [ ] Reject deletion of the active provider unless the caller passes an explicit replacement or deactivates first.

### Task 3: Write-only provider secrets

**Files:**
- Modify: `go/internal/config/provider_settings.go`
- Modify: `go/internal/config/workspace_settings.go`
- Test: `go/internal/config/provider_settings_test.go`

- [ ] Add `SaveProviderSecretPatch(workspace, providerID, patch)`.
- [ ] Persist `providers.<id>.apiKey` only through the dedicated secret path.
- [ ] Redact `providers.<id>.apiKey` from provider settings, workspace settings, and raw JSON responses.
- [ ] Record `secrets["providers.<id>.apiKey"] = {configured:true, source:"settings"}` when present.
- [ ] Support `clear:true` to remove a persisted provider key.
- [ ] Add tests proving generic structured settings still rejects secret writes.

### Task 4: Model registry management

**Files:**
- Modify: `go/internal/config/provider_settings.go`
- Test: `go/internal/config/provider_settings_test.go`

- [ ] Implement add/update/delete model entry helpers.
- [ ] Generate stable model entry IDs from `providerID + model` when the user does not provide one.
- [ ] Validate model ID, provider ID, context window, max output tokens, score ranges, capabilities, and responsibility names.
- [ ] Preserve unrelated `models` entries.
- [ ] Ensure disabling a model does not delete route metadata.

### Task 5: Connectivity check and model fetch service

**Files:**
- Modify: `go/internal/api/client.go` or add a small provider probe helper.
- Modify: `go/internal/webui/server.go`
- Test: `go/internal/webui/server_test.go`

- [ ] Implement provider check using the selected provider profile plus temporary API key input when supplied.
- [ ] For OpenAI-compatible providers, call `/models` via existing provider model listing logic where possible.
- [ ] For providers without model listing support, return a clear unsupported result, not a hard failure.
- [ ] Add timeout and safe error messages.
- [ ] Do not log or return API key values.

### Task 6: WebUI endpoints

**Files:**
- Modify: `go/internal/webui/server.go`
- Test: `go/internal/webui/server_test.go`

- [ ] Add route registration for `/api/provider-settings` and child routes.
- [ ] Implement list/get/create/patch/delete.
- [ ] Implement secret save/clear.
- [ ] Implement check/fetch-models.
- [ ] Implement model add/patch/delete.
- [ ] Implement activate by delegating to existing provider switch/persistence flow.
- [ ] Return field-level validation errors with stable `field` keys.

---

## Flutter Tasks

### Task 7: Dart models and API client

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] Add `RuntimeProviderSettings`, `RuntimeProviderProfile`, `RuntimeProviderModel`, `ProviderHealthResult`, and patch request models.
- [ ] Add API methods for provider-settings list/get/save/delete/activate/check/fetch-models/model CRUD/secret save.
- [ ] Parse secret status and validation errors.
- [ ] Add serialization tests for patches and parsing tests for redacted provider settings.

### Task 8: Provider settings state orchestration

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`

- [ ] Add provider settings state: selected provider ID, query, dirty fields, saving/checking/fetching flags, validation errors.
- [ ] Load provider settings with existing settings load.
- [ ] Refresh compact provider choices after provider settings save/activate.
- [ ] Keep active session/provider state in sync after activation.

### Task 9: Provider list pane

**Files:**
- Create or modify: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Test: `clients/flutter/tastecode_ui/test/provider_settings_panel_test.dart`

- [ ] Build searchable provider list.
- [ ] Group providers by enabled/disabled.
- [ ] Show active and health indicators.
- [ ] Add provider creation dialog for custom OpenAI-compatible endpoints.
- [ ] Support keyboard focus and narrow-width list/detail navigation.

### Task 10: Provider detail form

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/provider_settings_panel_test.dart`

- [ ] Build provider header with enable toggle and Activate action.
- [ ] Add fields for API key, API key env, base/proxy URL, auth mode, and OpenAI API mode.
- [ ] Make API key write-only with hidden text, reveal while typing, clear saved key action, and configured/missing status.
- [ ] Add Save and Revert controls.
- [ ] Render field-level backend validation messages.

### Task 11: Connectivity and model management UI

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/provider_settings_panel_test.dart`

- [ ] Add model picker for connectivity check.
- [ ] Add Check action with success/failure result row.
- [ ] Add model search and tabs: All, Chat, Tool, Vision, Local.
- [ ] Add Fetch models action that imports provider-reported models as disabled or staged rows before save.
- [ ] Add Add model dialog.
- [ ] Add per-model enable toggles and edit/delete menu.

### Task 12: Styling and responsive polish

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/design/tokens.dart` if needed.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`

- [ ] Use TasteCode colors, typography, and existing field/button patterns.
- [ ] Keep row heights stable; long model IDs must ellipsize.
- [ ] Avoid nested cards; use panes, section headers, rows, and dividers.
- [ ] Ensure 1280px desktop and narrow mobile/tablet widths are usable.

---

## Verification

Run focused backend tests:

```bash
cd go
go test ./internal/config -run 'ProviderSettings|WorkspaceSettings' -count=1
go test ./internal/webui -run 'ProviderSettings|ProvidersEndpoint' -count=1
```

Run focused Flutter tests:

```bash
cd clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
flutter test test/provider_settings_panel_test.dart
```

Run manual checks:

- Open Settings -> Providers.
- Search for Anthropic.
- Enable Anthropic, enter API key, set base URL, save.
- Run connectivity check.
- Fetch models and enable one model.
- Activate provider and verify chat session provider/model updates.
- Reload settings and verify secrets are redacted but configured status remains.
- Clear API key and verify provider becomes unavailable when no env key exists.

---

## Acceptance Criteria

- Users can configure Anthropic/OpenAI/local/custom providers without editing raw JSON.
- API keys are write-only and redacted from every GET response and raw JSON display.
- Provider profiles persist to `.tastecode/settings.json` without dropping unknown fields.
- Model entries can be fetched, added, edited, enabled, disabled, and deleted.
- Active provider switching still uses existing runtime provider-switch behavior.
- The provider selector in chat and the provider settings page stay in sync.
- The UI matches TasteCode's current visual system while following the attached image's layout pattern.
- Invalid inputs produce field-level errors and do not modify settings.

---

## Follow-Up Work

- Store direct provider secrets in macOS Keychain instead of settings JSON.
- Add provider-specific model catalogs with release dates/pricing/context metadata.
- Add responsibility-route editing UI for `agentModelRouting.responsibilities`.
- Add provider health cache display and historical check logs.
- Add import/export for provider profiles without secrets.
