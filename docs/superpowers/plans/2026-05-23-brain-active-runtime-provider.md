# Brain Active Runtime Provider Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an Active Runtime Brain section to the Brain page so users can choose the workspace global runtime provider/model, persist it to top-level `.tastecode/settings.json` fields, and live-apply it to new runtime requests when the current runtime can safely switch.

**Architecture:** Keep provider registry, model registry, and `agentModelRouting` as separate settings concepts. Add an explicit structured settings patch field for active runtime defaults. The API field is a patch/view convenience only; the settings file remains top-level `defaultProvider`, `model`, `baseURL`, `auth`, `openAIAPI`, and related provider metadata. Backend saves must merge into the existing JSON document and preserve unknown keys.

**Current code context:**
- Brain UI already lives in `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`.
- Structured settings models live in `clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart`.
- Provider Manager save wiring lives in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`.
- Workspace settings merge/preserve logic lives in `go/internal/config/workspace_settings.go`.
- `/api/settings` structured save handling lives in `go/internal/webui/settings_handlers.go`.
- Runtime provider switching already exists through `webui.Config.SwitchProvider` and `/api/providers/switch`.

---

## File Structure

- Modify `go/internal/config/workspace_settings.go`
  - Add an API-only active runtime defaults struct to `WorkspaceSettingsBody`.
  - Parse top-level runtime defaults into the workspace settings view.
  - Merge active runtime defaults into top-level settings fields on save.
  - Validate active provider/model against the effective provider/model registry.
- Modify `go/internal/config/workspace_settings_test.go`
  - Cover top-level persistence, unknown-key preservation, provider metadata copying, disabled provider rejection, and manual model warning behavior.
- Modify `go/internal/webui/api_types.go`
  - Add warning fields to settings responses if not already available through the config view.
- Modify `go/internal/webui/settings_handlers.go`
  - Return active runtime live-apply warnings.
  - Call the live-apply path only after the settings file write succeeds.
- Modify `go/internal/webui/server_test.go`
  - Cover `/api/settings` active runtime structured save and live-apply failure reporting.
- Modify `go/internal/tastecodeapp/repl_web.go` and/or `go/internal/tastecodeapp/repl.go` only if the web server needs a small callback to refresh the mutable runtime config before `SwitchProvider` can see newly saved provider registry entries.
- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart`
  - Add Dart models for active runtime defaults and response warnings.
  - Include active runtime defaults in structured settings patches.
- Modify `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
  - Add Active Runtime Brain draft state and controls near the top of the Providers tab.
  - Keep existing provider/model/Agent Brains behavior intact.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
  - Extend `_saveProviderManagerSettings(...)` to receive and forward active runtime defaults.
  - Surface restart/live-apply warnings in status text.
- Modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Cover JSON parse/serialize for active runtime defaults and warnings.
- Modify `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Cover source-level and/or widget-level Brain page Active Runtime Brain UI behavior.

---

## Task 1: Add backend active runtime settings shape

**Files:**
- Modify: `go/internal/config/workspace_settings.go`
- Test: `go/internal/config/workspace_settings_test.go`

- [ ] **Step 1: Add failing config tests**

Add tests near `TestSaveWorkspaceSettingsPatchPreservesUnknownAndRejectsSecrets`:

```go
func TestLoadWorkspaceSettingsViewIncludesActiveRuntimeDefaults(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{
  "defaultProvider": "deepseek",
  "model": "deepseek-chat",
  "baseURL": "https://api.deepseek.com/v1",
  "auth": "api_key",
  "openAIAPI": "chat_completions",
  "providers": {"deepseek":{"type":"deepseek","enabled":true,"baseURL":"https://api.deepseek.com/v1","auth":"api_key","openAIAPI":"chat_completions"}}
}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	view, err := LoadWorkspaceSettingsView(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if view.Settings.ActiveRuntime.DefaultProvider != "deepseek" || view.Settings.ActiveRuntime.Model != "deepseek-chat" {
		t.Fatalf("active runtime not parsed: %+v", view.Settings.ActiveRuntime)
	}
}
```

Add a second failing test that saves active runtime defaults and asserts:
- `custom` unknown top-level key remains.
- `defaultProvider`, `model`, `baseURL`, `auth`, and `openAIAPI` are updated at the settings file top level.
- No `brain` object is written.
- Provider registry remains under `providers`.

- [ ] **Step 2: Run the failing config tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/config -run 'TestLoadWorkspaceSettingsViewIncludesActiveRuntimeDefaults|TestSaveWorkspaceSettingsPatchActiveRuntime'
```

Expected: FAIL because `WorkspaceSettingsBody` has no active runtime view/patch field yet.

- [ ] **Step 3: Add config model types**

In `go/internal/config/workspace_settings.go`, add:

```go
type ActiveRuntimeSettingsView struct {
	DefaultProvider     string   `json:"defaultProvider,omitempty"`
	Model               string   `json:"model,omitempty"`
	BaseURL             string   `json:"baseURL,omitempty"`
	OpenAIAPI           string   `json:"openAIAPI,omitempty"`
	ConversationDisplay string   `json:"conversationDisplay,omitempty"`
	APIKeyEnv           string   `json:"apiKeyEnv,omitempty"`
	Auth                string   `json:"auth,omitempty"`
	OAuthProvider       string   `json:"oauthProvider,omitempty"`
	OAuthTokenEnv       string   `json:"oauthTokenEnv,omitempty"`
	OAuthTokenPath      string   `json:"oauthTokenPath,omitempty"`
	Warnings            []string `json:"warnings,omitempty"`
}
```

Add this field to `WorkspaceSettingsBody`:

```go
ActiveRuntime ActiveRuntimeSettingsView `json:"activeRuntime,omitempty"`
```

This is an API/patch shape only. `mergeWorkspaceSettingsPatch` must not write an `activeRuntime` object to `.tastecode/settings.json`.

- [ ] **Step 4: Parse top-level runtime defaults into the view**

In `workspaceSettingsViewFromDocument(...)`, populate `view.Settings.ActiveRuntime` from top-level keys:
- `defaultProvider`
- `model`
- `baseURL` / `baseUrl` / `base_url`
- `openAIAPI` / `openaiAPI` / `openai_api` / `api`
- `conversationDisplay` / `conversation_display` / `chatDisplay` / `chat_display`
- `apiKeyEnv` / `api_key_env`
- `auth` / `authMode` / `auth_mode` string forms only
- `oauthProvider` / `oauth_provider`
- `oauthTokenEnv` / `oauth_token_env`
- `oauthTokenPath` / `oauth_token_path`

Keep parsing tolerant; invalid or non-string values should not panic.

- [ ] **Step 5: Add active runtime merge helper**

Add a helper such as:

```go
func mergeActiveRuntimeSettings(doc map[string]any, active ActiveRuntimeSettingsView, providers map[string]any) []string
```

Behavior:
- Require `DefaultProvider` and `Model` to be non-empty when `ActiveRuntime` is present.
- Use the selected provider registry entry as the source for compatible metadata.
- Write top-level `defaultProvider` and `model` from the active runtime patch.
- Write top-level `baseURL`, `auth`, `openAIAPI`, `conversationDisplay`, `apiKeyEnv`, `oauthProvider`, `oauthTokenEnv`, and `oauthTokenPath` using provider metadata first, then explicit active runtime values.
- Delete a compatible top-level key only when both the selected provider metadata and active patch value are empty and the key is part of the active runtime set.
- Preserve every unrelated top-level key.

- [ ] **Step 6: Run config tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/config -run 'WorkspaceSettings|ProviderSelection'
```

Expected: PASS.

---

## Task 2: Validate active runtime selection

**Files:**
- Modify: `go/internal/config/workspace_settings.go`
- Test: `go/internal/config/workspace_settings_test.go`

- [ ] **Step 1: Add failing validation tests**

Add table coverage for:
- Empty provider rejected.
- Missing provider rejected.
- Disabled provider rejected.
- Empty model rejected.
- Empty `baseURL` rejected for `openai-compatible`, `deepseek`, `xai`, `dashscope`, or custom providers unless type has a built-in endpoint.
- Unknown manual model is allowed but produces a warning.

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/config -run 'TestSaveWorkspaceSettingsPatchActiveRuntimeValidation'
```

Expected: FAIL until validation exists.

- [ ] **Step 2: Validate against the effective registry**

In `SaveWorkspaceSettingsPatch(...)`, load the existing document first, then validate active runtime using the effective provider/model maps after applying the submitted provider/model patch.

Do not rely only on `ValidateWorkspaceSettingsPatch(...)`, because that function does not have access to existing provider registry values.

Implementation outline:
- Read existing `doc`.
- Build `effectiveProviders` from existing `doc["providers"]`, deep-merged with `patch.Settings.Providers`.
- Build `effectiveModels` from existing `doc["models"]`, deep-merged with `patch.Settings.Models`.
- If `patch.Settings.ActiveRuntime` has either provider or model set, validate it against those effective maps.
- Return `WorkspaceSettingsValidationError` with field names such as:
  - `activeRuntime.defaultProvider`
  - `activeRuntime.model`
  - `activeRuntime.baseURL`
  - `activeRuntime.auth`
  - `activeRuntime.openAIAPI`

- [ ] **Step 3: Add warning support to `WorkspaceSettingsView`**

Add this field to `WorkspaceSettingsView`:

```go
Warnings []string `json:"warnings,omitempty"`
```

Manual model behavior:
- If no model registry entry for the selected provider has `model == active.Model`, preserve the model string.
- Add a warning like `active runtime model is not in the known model registry`.
- Do not fail the save.

- [ ] **Step 4: Run config tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/config
```

Expected: PASS.

---

## Task 3: Wire `/api/settings` live apply after persistence

**Files:**
- Modify: `go/internal/webui/api_types.go`
- Modify: `go/internal/webui/settings_handlers.go`
- Test: `go/internal/webui/server_test.go`
- Optional modify: `go/internal/tastecodeapp/repl_web.go`
- Optional modify: `go/internal/tastecodeapp/repl.go`

- [ ] **Step 1: Add failing webui tests**

Add a test near the existing structured settings save tests:

```go
func TestSettingsEndpointActiveRuntimeSaveAppliesAfterPersist(t *testing.T) {
	dir := t.TempDir()
	settingsDir := filepath.Join(dir, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(`{"custom":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var switched ProviderSwitchRequest
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        dir,
		ConfigHome: filepath.Join(dir, ".tastecode"),
		SwitchProvider: func(req ProviderSwitchRequest) (ProviderSwitchResult, error) {
			switched = req
			return ProviderSwitchResult{ID: req.ID, Provider: req.ID, Model: req.Model, BaseURL: req.BaseURL}, nil
		},
	})
	payload := `{"settings":{"teamAgent":{"laneCount":3,"isolateWorkspace":true,"privacy":"allow_cloud","timeoutSeconds":600},"activeRuntime":{"defaultProvider":"deepseek","model":"deepseek-chat"},"providers":{"deepseek":{"type":"deepseek","enabled":true,"baseURL":"https://api.deepseek.com/v1","auth":"api_key","openAIAPI":"chat_completions"}}}}`
	req := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(payload))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if switched.ID != "deepseek" || switched.Model != "deepseek-chat" {
		t.Fatalf("switch not called with active runtime: %+v", switched)
	}
	data, err := os.ReadFile(filepath.Join(settingsDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"custom": true`) || !strings.Contains(string(data), `"defaultProvider": "deepseek"`) {
		t.Fatalf("settings not persisted before apply: %s", data)
	}
}
```

Add a second test where `SwitchProvider` returns an error. Assert:
- HTTP status remains 200.
- File contains the new active runtime settings.
- Response has `restartRequired: true`.
- Response warnings mention live apply failure or restart.

- [ ] **Step 2: Add response warnings**

In `go/internal/webui/api_types.go`, add:

```go
Warnings []string `json:"warnings,omitempty"`
```

to `settingsResponse`.

In `settingsResponseFromWorkspaceView(...)`, copy `view.Warnings`.

- [ ] **Step 3: Add live apply helper**

In `go/internal/webui/settings_handlers.go`, add a helper such as:

```go
func (s *Server) applyActiveRuntimeSettings(view *config.WorkspaceSettingsView) {
	// Mutates view.RestartRequired and view.Warnings.
}
```

Rules:
- Return without doing anything when no active runtime patch was submitted.
- Do not call live apply before `config.SaveWorkspaceSettingsPatch(...)` succeeds.
- If `s.cfg.SwitchProvider == nil`, keep the saved file authoritative and append a warning that restart is required.
- If `SwitchProvider` fails, append a warning and keep `RestartRequired = true`.
- If `SwitchProvider` succeeds, call `s.applyProviderResult(result)` and set `RestartRequired = false` for this active runtime change.

- [ ] **Step 4: Make newly submitted provider entries visible to live apply**

If `SwitchProvider` cannot see provider entries saved in the same settings request, add a narrow callback to `webui.Config`, for example:

```go
ReloadRuntimeConfig func() (*config.RuntimeConfig, error)
```

or:

```go
ApplyWorkspaceSettingsToRuntimeConfig func(config.WorkspaceSettingsView) error
```

Keep the callback small and only use it before `SwitchProvider`. The callback should update the mutable runtime config used by `replProviderSwitcher.Switch`, not create an independent switching path.

Prefer no callback if tests prove `SwitchProvider` already sees the saved provider registry.

- [ ] **Step 5: Run webui tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'TestSettingsEndpoint.*ActiveRuntime|TestSettingsEndpointStructuredSave'
```

Expected: PASS.

---

## Task 4: Add Flutter active runtime settings models

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add failing Dart model tests**

Add tests that verify:
- `WorkspaceSettingsBody.fromJson(...)` parses `settings.activeRuntime.defaultProvider` and `settings.activeRuntime.model`.
- `WorkspaceSettingsPatch.toJson()` includes `settings.activeRuntime`.
- `RuntimeSettings.fromJson(...)` parses response warnings.

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "workspace settings active runtime"
```

Expected: FAIL until Dart models exist.

- [ ] **Step 2: Add Dart model**

Add:

```dart
class ActiveRuntimeSettings {
  const ActiveRuntimeSettings({
    this.defaultProvider = '',
    this.model = '',
    this.baseURL = '',
    this.openAIAPI = '',
    this.conversationDisplay = '',
    this.apiKeyEnv = '',
    this.auth = '',
    this.oauthProvider = '',
    this.oauthTokenEnv = '',
    this.oauthTokenPath = '',
    this.warnings = const [],
  });
}
```

Implement `defaults`, `fromJson`, `copyWith`, and `toJson`.

Use existing helpers `_string`, `_jsonMap`, and `_list`. Keep field names aligned with Go JSON:
- `defaultProvider`
- `model`
- `baseURL`
- `openAIAPI`
- `conversationDisplay`
- `apiKeyEnv`
- `auth`
- `oauthProvider`
- `oauthTokenEnv`
- `oauthTokenPath`
- `warnings`

- [ ] **Step 3: Add `activeRuntime` to `WorkspaceSettingsBody`**

Update:
- constructor
- `defaults()`
- `fromJson(...)`
- fields
- `toJson()`

Do not remove or rename existing `teamAgent`, `monitor`, `tailscale`, `agentModelRouting`, `providers`, `models`, or `performance`.

- [ ] **Step 4: Add response warnings**

Add `warnings` to `RuntimeSettings` and parse from `json['warnings']`.

- [ ] **Step 5: Run Dart model tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

---

## Task 5: Add Active Runtime Brain UI

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add failing UI/source tests**

Add source-level tests in `widget_test.dart` for:
- The string `Active Runtime Brain` exists in `provider_settings_panel.dart`.
- `_ProviderSettingsPanel.onSave` accepts active runtime defaults.
- The save path forwards `activeRuntime` instead of only providers/models/routing.

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "brain provider tab exposes active runtime brain"
```

Expected: FAIL.

- [ ] **Step 2: Extend save callback signatures**

In `_ProviderManagerPage` and `_ProviderSettingsPanel`, change `onSave` from:

```dart
Future<void> Function(
  Map<String, dynamic> providers,
  Map<String, dynamic> models,
  Map<String, dynamic> agentModelRouting,
)
```

to include:

```dart
ActiveRuntimeSettings activeRuntime,
```

Update `_saveProviderManagerSettings(...)` in `taste_code_home_settings.dart` to include `activeRuntime: activeRuntime` in the `WorkspaceSettingsBody`.

- [ ] **Step 3: Add draft state**

In `_ProviderSettingsPanelState`, add:
- `_activeProviderId`
- `_activeModel`
- `_activeModelController`
- `_activeRuntimeWarning`

Initialize from `widget.settings.activeRuntime` in `_reloadDrafts(...)`.

If active provider is empty, prefer the first enabled provider. If no provider is enabled, keep it empty and show a validation message.

- [ ] **Step 4: Add active runtime selector UI**

Add `_buildActiveRuntimeBrainSection()` near the top of the Providers tab before provider detail/model management.

The section should include:
- Title: `Active Runtime Brain`
- Provider selector scoped to enabled providers.
- Model selector scoped to models for the selected provider.
- Manual model text field when current model is missing from known model entries.
- Provider details preview:
  - type
  - base URL
  - auth
  - API mode
- Inline warning for manual/missing model.

Keep controls compact and consistent with existing Brain styling. Do not add a raw JSON editor or a new settings page.

- [ ] **Step 5: Keep provider changes and active changes synchronized only where useful**

Provider selector behavior:
- Selecting a provider updates details and preferred model choices.
- If the previous active model does not belong to the newly selected provider, keep it as manual text and warn.
- Do not silently clear a manual model.
- Disabled providers cannot be selected as a new active runtime provider.
- If top-level settings reference a disabled or missing provider, show it as stale and require selecting an enabled provider before save.

- [ ] **Step 6: Build active runtime patch in `_save()`**

Before calling `widget.onSave`, validate local active runtime draft:
- provider non-empty
- provider exists in `_providers`
- provider enabled
- model non-empty
- provider has usable metadata

Then pass:

```dart
ActiveRuntimeSettings(
  defaultProvider: activeProvider.id,
  model: _activeModelController.text.trim(),
  baseURL: activeProvider.baseUrl,
  openAIAPI: activeProvider.openAIAPI,
  conversationDisplay: activeProvider.conversationDisplay,
  apiKeyEnv: activeProvider.apiKeyEnv,
  auth: activeProvider.auth,
)
```

Do not include API keys or secret values.

- [ ] **Step 7: Surface save warnings**

In `taste_code_home_settings.dart`, when `_saveWorkspaceSettings(...)` receives `settings.warnings`, include a short status such as:
- `runtime settings saved`
- `runtime settings saved; restart required`
- `runtime settings saved; restart may be required`

Do not append long warning text to the chat unless the current code already uses chat messages for settings failures. Keep warning detail available through inline UI or status copy.

- [ ] **Step 8: Run Flutter tests and analyzer**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name "brain provider tab exposes active runtime brain"
flutter test test/runtime_models_test.dart
flutter analyze
```

Expected: PASS.

---

## Task 6: End-to-end verification

**Files:**
- Verify all touched files.

- [ ] **Step 1: Run focused Go tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/config ./internal/webui
```

Expected: PASS.

- [ ] **Step 2: Run focused Flutter tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
flutter test test/widget_test.dart
flutter analyze
```

Expected: PASS.

- [ ] **Step 3: Manual runtime smoke test**

Use a temporary workspace settings file with:

```json
{
  "custom": true,
  "providers": {
    "deepseek": {
      "type": "deepseek",
      "enabled": true,
      "baseURL": "https://api.deepseek.com/v1",
      "auth": "api_key",
      "openAIAPI": "chat_completions",
      "apiKeyEnv": "DEEPSEEK_API_KEY"
    }
  },
  "models": {
    "deepseek_chat": {
      "provider": "deepseek",
      "model": "deepseek-chat",
      "enabled": true
    }
  }
}
```

Open Brain -> Providers, choose DeepSeek / `deepseek-chat` under Active Runtime Brain, save, then inspect `.tastecode/settings.json`.

Expected:
- `custom` remains.
- Top-level `defaultProvider` is `deepseek`.
- Top-level `model` is `deepseek-chat`.
- Top-level `baseURL`, `auth`, `openAIAPI`, and `apiKeyEnv` match the provider entry.
- There is no top-level `brain` object.
- UI reports saved, or saved with restart warning if live apply is not available.

- [ ] **Step 4: Regression checks**

Verify:
- Provider registry editing still works.
- Fetch models still works.
- Agent Brains tab still saves `agentModelRouting`.
- Manual model strings remain visible and are not cleared.
- Disabled providers cannot be saved as active runtime providers.

---

## Acceptance Checklist

- [ ] Brain Providers tab contains an Active Runtime Brain section.
- [ ] Active provider/model drafts initialize from top-level runtime settings.
- [ ] Save writes top-level `.tastecode/settings.json` runtime fields.
- [ ] Save preserves unrelated and unknown JSON keys.
- [ ] Provider-derived metadata is copied to top-level runtime fields.
- [ ] Unknown/manual model values are preserved with a warning.
- [ ] Disabled or missing providers are rejected for new active runtime saves.
- [ ] Live apply runs only after successful file persistence.
- [ ] Live apply failure returns a warning and restart-required state.
- [ ] Existing provider registry and Agent Brains routing behavior remain intact.
- [ ] No new top-level `brain` schema is introduced.
