// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDefaultSettingsJSONIncludesTeamAgentDefaults verifies the behavior covered by default
// settings json includes team agent defaults.
func TestDefaultSettingsJSONIncludesTeamAgentDefaults(t *testing.T) {
	var settings map[string]any
	if err := json.Unmarshal([]byte(DefaultSettingsJSON), &settings); err != nil {
		t.Fatalf("DefaultSettingsJSON should be valid JSON: %v", err)
	}
	if _, ok := settings["agentModelRouting"]; ok {
		t.Fatalf("agentModelRouting should be configured from .env, not DefaultSettingsJSON")
	}
	team, ok := settings["teamAgent"].(map[string]any)
	if !ok {
		t.Fatalf("teamAgent defaults missing: %+v", settings)
	}
	if got := int(team["laneCount"].(float64)); got != 3 {
		t.Fatalf("teamAgent.laneCount = %d, want 3", got)
	}
	if got := team["isolateWorkspace"]; got != true {
		t.Fatalf("teamAgent.isolateWorkspace = %v, want true", got)
	}
	if got := team["privacy"]; got != "allow_cloud" {
		t.Fatalf("teamAgent.privacy = %v, want allow_cloud", got)
	}
	if got := int(team["timeoutSeconds"].(float64)); got != 600 {
		t.Fatalf("teamAgent.timeoutSeconds = %d, want 600", got)
	}
	if commands, ok := team["postMergeCommands"].([]any); !ok || len(commands) != 0 {
		t.Fatalf("teamAgent.postMergeCommands = %+v, want empty array", team["postMergeCommands"])
	}
	tailscale, ok := settings["tailscale"].(map[string]any)
	if !ok {
		t.Fatalf("tailscale defaults missing: %+v", settings)
	}
	if tailscale["enabled"] != false || tailscale["ephemeral"] != true || tailscale["serveRuntimeAPI"] != true {
		t.Fatalf("tailscale default booleans = %+v", tailscale)
	}
	if got := int(tailscale["listenPort"].(float64)); got != DefaultTailscaleListenPort {
		t.Fatalf("tailscale.listenPort = %d, want %d", got, DefaultTailscaleListenPort)
	}
	tags := tailscale["tags"].([]any)
	if len(tags) != 1 || tags[0] != "tag:tastecode-runtime" {
		t.Fatalf("tailscale.tags = %+v", tags)
	}
}

// TestLoadWorkspaceSettingsViewDefaultsTeamAgentWhenAbsent verifies the behavior covered by
// load workspace settings view defaults team agent when absent.
func TestLoadWorkspaceSettingsViewDefaultsTeamAgentWhenAbsent(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(`{"defaultProvider":"openai","custom":true}`), 0644); err != nil {
		t.Fatal(err)
	}

	view, err := LoadWorkspaceSettingsView(workspace)
	if err != nil {
		t.Fatalf("LoadWorkspaceSettingsView: %v", err)
	}
	if view.WorkspacePath != workspace {
		t.Fatalf("WorkspacePath = %q, want %q", view.WorkspacePath, workspace)
	}
	if view.SettingsPath != filepath.Join(settingsDir, "settings.json") {
		t.Fatalf("SettingsPath = %q", view.SettingsPath)
	}
	if view.Settings.TeamAgent.LaneCount != 3 {
		t.Fatalf("LaneCount = %d, want default 3", view.Settings.TeamAgent.LaneCount)
	}
	if !view.Settings.TeamAgent.IsolateWorkspace {
		t.Fatalf("IsolateWorkspace = false, want true")
	}
	if view.Settings.TeamAgent.Privacy != "allow_cloud" {
		t.Fatalf("Privacy = %q, want allow_cloud", view.Settings.TeamAgent.Privacy)
	}
	if view.RestartRequired {
		t.Fatalf("GET view should not require restart")
	}
}

// TestLoadWorkspaceSettingsViewRedactsSecrets verifies the behavior covered by load workspace
// settings view redacts secrets.
func TestLoadWorkspaceSettingsViewRedactsSecrets(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	raw := `{
  "monitor": {"token":"monitor-secret"},
  "tailscale": {"authKey":"tskey-auth","clientSecret":"ts-client-secret","adminAPI":{"oauthClientSecret":"ts-oauth-secret","apiKey":"ts-api-key"}},
  "providers": {"openai":{"apiKey":"provider-secret","model":"gpt-5"}}
}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	view, err := LoadWorkspaceSettingsView(workspace)
	if err != nil {
		t.Fatalf("LoadWorkspaceSettingsView: %v", err)
	}
	if !view.Secrets["monitor.token"].Configured {
		t.Fatalf("monitor token presence should be reported: %+v", view.Secrets)
	}
	for _, key := range []string{"tailscale.authKey", "tailscale.clientSecret", "tailscale.adminAPI.oauthClientSecret", "tailscale.adminAPI.apiKey"} {
		if !view.Secrets[key].Configured {
			t.Fatalf("%s presence should be reported: %+v", key, view.Secrets)
		}
	}
	if !view.Secrets["providers.openai.apiKey"].Configured || view.Secrets["providers.openai.apiKey"].Source != "settings" {
		t.Fatalf("provider apiKey presence should be reported: %+v", view.Secrets)
	}
	openai := view.Settings.Providers["openai"].(map[string]any)
	if openai["apiKey"] != "" {
		t.Fatalf("provider apiKey should be redacted: %+v", openai)
	}
}

// TestSaveWorkspaceSettingsPatchPreservesUnknownAndRejectsSecrets verifies the behavior
// covered by save workspace settings patch preserves unknown and rejects secrets.
func TestSaveWorkspaceSettingsPatchPreservesUnknownAndRejectsSecrets(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "custom": true,
  "monitor": {"token":"keep-secret","name":"old"},
  "tailscale": {"authKey":"keep-auth-key","adminAPI":{"apiKey":"keep-api-key"}},
  "agentModelRouting": {"enabled": true, "defaultProfile": "legacy_profile"},
  "providers": {"openai":{"apiKey":"keep-provider-secret","model":"old"}}
}`
	settingsPath := filepath.Join(settingsDir, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := SaveWorkspaceSettingsPatch(workspace, WorkspaceSettingsPatch{
		Settings: WorkspaceSettingsBody{
			TeamAgent: DefaultTeamAgentSettings(),
			Monitor:   MonitorSettingsView{Labels: map[string]string{}},
			Providers: map[string]any{"openai": map[string]any{"accessToken": "new-token"}},
		},
	})
	if err == nil {
		t.Fatalf("SaveWorkspaceSettingsPatch should reject non-api-key secret writes")
	}

	view, err := SaveWorkspaceSettingsPatch(workspace, WorkspaceSettingsPatch{
		Settings: WorkspaceSettingsBody{
			TeamAgent: TeamAgentSettings{LaneCount: 4, IsolateWorkspace: true, Privacy: "local_only", TimeoutSeconds: 900, PostMergeCommands: []string{"go test ./internal/runtime"}},
			Monitor:   MonitorSettingsView{Name: "new", Labels: map[string]string{"team": "runtime"}, SnapshotIntervalMS: 4000, QueueSize: 64},
			Tailscale: TailscaleSettingsView{Enabled: true, Hostname: "tastecode-dev", Ephemeral: true, Tags: []string{"tag:tastecode-runtime"}, ServeRuntimeAPI: true, ListenPort: 8765, AdminAPI: TailscaleAdminSettingsView{Enabled: true, Tailnet: "example.com", OAuthClientID: "oauth-client", Scopes: []string{"devices:core"}}},
			Providers: map[string]any{"openai": map[string]any{"apiKey": "new-secret"}},
		},
	})
	if err != nil {
		t.Fatalf("SaveWorkspaceSettingsPatch: %v", err)
	}
	if !view.RestartRequired {
		t.Fatalf("save should return restartRequired")
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("saved settings should be JSON: %v\n%s", err, data)
	}
	if saved["custom"] != true {
		t.Fatalf("custom key not preserved: %+v", saved)
	}
	if _, ok := saved["agentModelRouting"]; ok {
		t.Fatalf("agentModelRouting should be removed from settings.json because it is env-driven: %+v", saved["agentModelRouting"])
	}
	team := saved["teamAgent"].(map[string]any)
	if int(team["laneCount"].(float64)) != 4 || team["privacy"] != "local_only" {
		t.Fatalf("teamAgent not saved: %+v", team)
	}
	postMergeCommands := team["postMergeCommands"].([]any)
	if len(postMergeCommands) != 1 || postMergeCommands[0] != "go test ./internal/runtime" {
		t.Fatalf("teamAgent.postMergeCommands not saved: %+v", postMergeCommands)
	}
	monitor := saved["monitor"].(map[string]any)
	if monitor["token"] != "keep-secret" || monitor["name"] != "new" {
		t.Fatalf("monitor secret/name not preserved correctly: %+v", monitor)
	}
	providers := saved["providers"].(map[string]any)
	openai := providers["openai"].(map[string]any)
	if openai["apiKey"] != "new-secret" {
		t.Fatalf("provider apiKey should be replaced by explicit provider settings save: %+v", openai)
	}
	tailscale := saved["tailscale"].(map[string]any)
	if tailscale["authKey"] != "keep-auth-key" || tailscale["hostname"] != "tastecode-dev" {
		t.Fatalf("tailscale secret/hostname not preserved correctly: %+v", tailscale)
	}
	admin := tailscale["adminAPI"].(map[string]any)
	if admin["apiKey"] != "keep-api-key" || admin["oauthClientID"] != "oauth-client" {
		t.Fatalf("tailscale admin secret/client not preserved correctly: %+v", admin)
	}
}

// TestLoadWorkspaceSettingsViewIncludesActiveRuntimeDefaults verifies the behavior covered by
// load workspace settings view includes active runtime defaults.
func TestLoadWorkspaceSettingsViewIncludesActiveRuntimeDefaults(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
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
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}

	view, err := LoadWorkspaceSettingsView(workspace)
	if err != nil {
		t.Fatal(err)
	}
	active := view.Settings.ActiveRuntime
	if active.DefaultProvider != "deepseek" || active.Model != "deepseek-chat" {
		t.Fatalf("active runtime not parsed: %+v", active)
	}
	if active.BaseURL != "https://api.deepseek.com/v1" || active.Auth != "api_key" || active.OpenAIAPI != "chat_completions" {
		t.Fatalf("active runtime metadata not parsed: %+v", active)
	}
}

// TestSaveWorkspaceSettingsPatchActiveRuntimePersistsTopLevelFields verifies the behavior
// covered by save workspace settings patch active runtime persists top-level fields.
func TestSaveWorkspaceSettingsPatchActiveRuntimePersistsTopLevelFields(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "custom": true,
  "defaultProvider": "openai",
  "model": "gpt-5",
  "providers": {"openai":{"type":"openai","enabled":true}},
  "models": {"openai_gpt5":{"provider":"openai","model":"gpt-5","enabled":true}}
}`
	settingsPath := filepath.Join(settingsDir, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	view, err := SaveWorkspaceSettingsPatch(workspace, WorkspaceSettingsPatch{
		Settings: WorkspaceSettingsBody{
			TeamAgent: DefaultTeamAgentSettings(),
			Monitor:   MonitorSettingsView{Labels: map[string]string{}},
			ActiveRuntime: ActiveRuntimeSettingsView{
				DefaultProvider: "deepseek",
				Model:           "deepseek-chat",
			},
			Providers: map[string]any{
				"deepseek": map[string]any{
					"type":      "deepseek",
					"enabled":   true,
					"baseURL":   "https://api.deepseek.com/v1",
					"auth":      "api_key",
					"openAIAPI": "chat_completions",
				},
			},
			Models: map[string]any{
				"deepseek_chat": map[string]any{"provider": "deepseek", "model": "deepseek-chat", "enabled": true},
			},
		},
	})
	if err != nil {
		t.Fatalf("SaveWorkspaceSettingsPatch: %v", err)
	}
	if !view.RestartRequired {
		t.Fatalf("save should require restart before web live apply")
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("saved settings should be JSON: %v\n%s", err, data)
	}
	if saved["custom"] != true {
		t.Fatalf("custom key not preserved: %+v", saved)
	}
	for key, want := range map[string]string{
		"defaultProvider": "deepseek",
		"model":           "deepseek-chat",
		"baseURL":         "https://api.deepseek.com/v1",
		"auth":            "api_key",
		"openAIAPI":       "chat_completions",
	} {
		if got, _ := saved[key].(string); got != want {
			t.Fatalf("%s = %q, want %q in %s", key, got, want, data)
		}
	}
	if _, ok := saved["brain"]; ok {
		t.Fatalf("save must not write top-level brain object: %s", data)
	}
	if _, ok := saved["activeRuntime"]; ok {
		t.Fatalf("save must not write top-level activeRuntime object: %s", data)
	}
	providers := saved["providers"].(map[string]any)
	if _, ok := providers["deepseek"]; !ok {
		t.Fatalf("provider registry not preserved: %+v", providers)
	}
}

// TestSaveWorkspaceSettingsPatchActiveRuntimeValidation verifies the behavior covered by save
// workspace settings patch active runtime validation.
func TestSaveWorkspaceSettingsPatchActiveRuntimeValidation(t *testing.T) {
	tests := []struct {
		name        string
		active      ActiveRuntimeSettingsView
		providers   map[string]any
		models      map[string]any
		wantField   string
		wantWarning string
	}{
		{
			name:      "empty provider",
			active:    ActiveRuntimeSettingsView{Model: "deepseek-chat"},
			providers: map[string]any{"deepseek": map[string]any{"type": "deepseek", "enabled": true, "baseURL": "https://api.deepseek.com/v1"}},
			wantField: "activeRuntime.defaultProvider",
		},
		{
			name:      "missing provider",
			active:    ActiveRuntimeSettingsView{DefaultProvider: "missing", Model: "deepseek-chat"},
			providers: map[string]any{"deepseek": map[string]any{"type": "deepseek", "enabled": true, "baseURL": "https://api.deepseek.com/v1"}},
			wantField: "activeRuntime.defaultProvider",
		},
		{
			name:      "disabled provider",
			active:    ActiveRuntimeSettingsView{DefaultProvider: "deepseek", Model: "deepseek-chat"},
			providers: map[string]any{"deepseek": map[string]any{"type": "deepseek", "enabled": false, "baseURL": "https://api.deepseek.com/v1"}},
			wantField: "activeRuntime.defaultProvider",
		},
		{
			name:      "empty model",
			active:    ActiveRuntimeSettingsView{DefaultProvider: "deepseek"},
			providers: map[string]any{"deepseek": map[string]any{"type": "deepseek", "enabled": true, "baseURL": "https://api.deepseek.com/v1"}},
			wantField: "activeRuntime.model",
		},
		{
			name:      "missing base url",
			active:    ActiveRuntimeSettingsView{DefaultProvider: "deepseek", Model: "deepseek-chat"},
			providers: map[string]any{"deepseek": map[string]any{"type": "deepseek", "enabled": true}},
			wantField: "activeRuntime.baseURL",
		},
		{
			name:        "manual model warning",
			active:      ActiveRuntimeSettingsView{DefaultProvider: "deepseek", Model: "deepseek-reasoner"},
			providers:   map[string]any{"deepseek": map[string]any{"type": "deepseek", "enabled": true, "baseURL": "https://api.deepseek.com/v1"}},
			models:      map[string]any{"deepseek_chat": map[string]any{"provider": "deepseek", "model": "deepseek-chat", "enabled": true}},
			wantWarning: "known model registry",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace := t.TempDir()
			settingsDir := filepath.Join(workspace, ".tastecode")
			if err := os.MkdirAll(settingsDir, 0755); err != nil {
				t.Fatal(err)
			}
			view, err := SaveWorkspaceSettingsPatch(workspace, WorkspaceSettingsPatch{
				Settings: WorkspaceSettingsBody{
					TeamAgent:     DefaultTeamAgentSettings(),
					Monitor:       MonitorSettingsView{Labels: map[string]string{}},
					ActiveRuntime: tt.active,
					Providers:     tt.providers,
					Models:        tt.models,
				},
			})
			if tt.wantField != "" {
				if err == nil {
					t.Fatalf("SaveWorkspaceSettingsPatch should fail")
				}
				validation, ok := err.(*WorkspaceSettingsValidationError)
				if !ok {
					t.Fatalf("error = %#v, want WorkspaceSettingsValidationError", err)
				}
				for _, field := range validation.Fields {
					if field.Field == tt.wantField {
						return
					}
				}
				t.Fatalf("missing field %q in %+v", tt.wantField, validation.Fields)
			}
			if err != nil {
				t.Fatalf("SaveWorkspaceSettingsPatch: %v", err)
			}
			if tt.wantWarning != "" && !strings.Contains(strings.Join(view.Warnings, "\n"), tt.wantWarning) {
				t.Fatalf("warnings = %+v, want %q", view.Warnings, tt.wantWarning)
			}
		})
	}
}

// TestValidateWorkspaceSettingsPatchRejectsInvalidValues verifies the behavior covered by
// validate workspace settings patch rejects invalid values.
func TestValidateWorkspaceSettingsPatchRejectsInvalidValues(t *testing.T) {
	_, err := ValidateWorkspaceSettingsPatch(WorkspaceSettingsPatch{
		Settings: WorkspaceSettingsBody{
			TeamAgent: TeamAgentSettings{LaneCount: 0, Privacy: "space", TimeoutSeconds: -1, PostMergeCommands: []string{"  "}},
			Monitor:   MonitorSettingsView{CoordinatorURL: "not a url", SnapshotIntervalMS: -5, QueueSize: 0},
			Tailscale: TailscaleSettingsView{Hostname: "bad host", Tags: []string{"runtime"}, ListenPort: 70000, AllowFunnel: true},
		},
	})
	if err == nil {
		t.Fatalf("ValidateWorkspaceSettingsPatch should fail")
	}
	if validation, ok := err.(*WorkspaceSettingsValidationError); !ok || len(validation.Fields) < 5 {
		t.Fatalf("expected field validation errors, got %#v", err)
	}
}

func TestLoadWorkspaceSettingsViewMergesDefaultVLLMProvider(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(`{"defaultProvider":"anthropic","providers":{"zai":{"type":"zai","enabled":true}},"models":{"zai_glm_4_5":{"provider":"zai","model":"glm-4.5","enabled":true}}}`), 0644); err != nil {
		t.Fatal(err)
	}

	view, err := LoadWorkspaceSettingsView(workspace)
	if err != nil {
		t.Fatalf("LoadWorkspaceSettingsView: %v", err)
	}
	provider, ok := view.Settings.Providers["vllm"].(map[string]any)
	if !ok {
		t.Fatalf("default vllm provider missing from settings view: %#v", view.Settings.Providers)
	}
	if provider["type"] != "vllm" || provider["baseURL"] != "http://localhost:8000/v1" || provider["openAIAPI"] != "chat_completions" {
		t.Fatalf("unexpected vllm provider defaults: %#v", provider)
	}
	if provider["conversationDisplay"] != "codex" {
		t.Fatalf("vllm provider should use codex conversation display by default: %#v", provider)
	}
	model, ok := view.Settings.Models["vllm_local"].(map[string]any)
	if !ok {
		t.Fatalf("default vllm_local model missing from settings view: %#v", view.Settings.Models)
	}
	if model["provider"] != "vllm" || model["model"] != "local" {
		t.Fatalf("unexpected vllm_local model defaults: %#v", model)
	}
	if _, ok := view.Settings.Providers["zai"]; !ok {
		t.Fatalf("configured provider was not preserved: %#v", view.Settings.Providers)
	}
}
