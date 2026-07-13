// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsServicePathsAndEmptyLoad(t *testing.T) {
	tmp := t.TempDir()
	workspace := filepath.Join(tmp, "workspace")
	configHome := filepath.Join(tmp, "config")

	service := NewSettingsService(SettingsServiceOptions{
		Workspace:  workspace,
		ConfigHome: configHome,
	})

	expectedUserPath := filepath.Join(configHome, "settings.json")
	if got := service.UserSettingsPath(); got != expectedUserPath {
		t.Fatalf("UserSettingsPath() = %q, want %q", got, expectedUserPath)
	}

	expectedWorkspacePath := filepath.Join(workspace, ".tastecode", "settings.json")
	if got := service.WorkspaceSettingsPath(); got != expectedWorkspacePath {
		t.Fatalf("WorkspaceSettingsPath() = %q, want %q", got, expectedWorkspacePath)
	}

	userDoc, err := service.LoadUserSettings()
	if err != nil {
		t.Fatalf("LoadUserSettings() error = %v", err)
	}
	if userDoc.Path != expectedUserPath {
		t.Fatalf("LoadUserSettings().Path = %q, want %q", userDoc.Path, expectedUserPath)
	}
	if len(userDoc.Document) != 0 {
		t.Fatalf("LoadUserSettings().Document length = %d, want 0", len(userDoc.Document))
	}

	workspaceDoc, err := service.LoadWorkspaceOverrides()
	if err != nil {
		t.Fatalf("LoadWorkspaceOverrides() error = %v", err)
	}
	if workspaceDoc.Path != expectedWorkspacePath {
		t.Fatalf("LoadWorkspaceOverrides().Path = %q, want %q", workspaceDoc.Path, expectedWorkspacePath)
	}
	if len(workspaceDoc.Document) != 0 {
		t.Fatalf("LoadWorkspaceOverrides().Document length = %d, want 0", len(workspaceDoc.Document))
	}

	if _, err := os.Stat(expectedUserPath); !os.IsNotExist(err) {
		t.Fatalf("LoadUserSettings() created user settings file or unexpected stat error: %v", err)
	}
}
