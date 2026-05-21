package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestDefaultSettingsJSONIncludesTeamAgentDefaults verifies the behavior covered by default
// settings json includes team agent defaults.
func TestDefaultSettingsJSONIncludesTeamAgentDefaults(t *testing.T) {
	var settings map[string]any
	if err := json.Unmarshal([]byte(DefaultSettingsJSON), &settings); err != nil {
		t.Fatalf("DefaultSettingsJSON should be valid JSON: %v", err)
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
  "providers": {"openai":{"apiKey":"keep-provider-secret","model":"old"}}
}`
	settingsPath := filepath.Join(settingsDir, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := SaveWorkspaceSettingsPatch(workspace, WorkspaceSettingsPatch{
		Settings: WorkspaceSettingsBody{
			TeamAgent: TeamAgentSettings{LaneCount: 4, IsolateWorkspace: true, Privacy: "local_only", TimeoutSeconds: 900},
			Monitor:   MonitorSettingsView{Name: "new", Labels: map[string]string{"team": "runtime"}, SnapshotIntervalMS: 4000, QueueSize: 64},
			Providers: map[string]any{"openai": map[string]any{"apiKey": "new-secret"}},
		},
	})
	if err == nil {
		t.Fatalf("SaveWorkspaceSettingsPatch should reject secret writes")
	}

	view, err := SaveWorkspaceSettingsPatch(workspace, WorkspaceSettingsPatch{
		Settings: WorkspaceSettingsBody{
			TeamAgent: TeamAgentSettings{LaneCount: 4, IsolateWorkspace: true, Privacy: "local_only", TimeoutSeconds: 900, PostMergeCommands: []string{"go test ./internal/runtime"}},
			Monitor:   MonitorSettingsView{Name: "new", Labels: map[string]string{"team": "runtime"}, SnapshotIntervalMS: 4000, QueueSize: 64},
			Tailscale: TailscaleSettingsView{Enabled: true, Hostname: "tastecode-dev", Ephemeral: true, Tags: []string{"tag:tastecode-runtime"}, ServeRuntimeAPI: true, ListenPort: 8765, AdminAPI: TailscaleAdminSettingsView{Enabled: true, Tailnet: "example.com", OAuthClientID: "oauth-client", Scopes: []string{"devices:core"}}},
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
	if openai["apiKey"] != "keep-provider-secret" {
		t.Fatalf("provider secret should be preserved: %+v", openai)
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
