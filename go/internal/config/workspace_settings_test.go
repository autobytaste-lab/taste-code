package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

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
}

func TestLoadWorkspaceSettingsViewDefaultsTeamAgentWhenAbsent(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, "/Users/dev/autobytaste/taste-code/.tastecode")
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
