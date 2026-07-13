// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type SettingsService struct {
	workspace  string
	configHome string
}

func NewSettingsService(options SettingsServiceOptions) *SettingsService {
	workspace := strings.TrimSpace(options.Workspace)
	if workspace == "" {
		workspace = "."
	}
	if abs, err := filepath.Abs(workspace); err == nil {
		workspace = abs
	}

	configHome := strings.TrimSpace(options.ConfigHome)
	if configHome == "" {
		configHome = defaultConfigHome()
	}

	return &SettingsService{
		workspace:  filepath.Clean(workspace),
		configHome: filepath.Clean(configHome),
	}
}

func (s *SettingsService) UserSettingsPath() string {
	return filepath.Join(s.configHome, "settings.json")
}

func (s *SettingsService) WorkspaceSettingsPath() string {
	return filepath.Join(s.workspace, ".tastecode", "settings.json")
}

func (s *SettingsService) LoadUserSettings() (SettingsDocument, error) {
	return readSettingsDocument(s.UserSettingsPath())
}

func (s *SettingsService) LoadWorkspaceOverrides() (SettingsDocument, error) {
	return readSettingsDocument(s.WorkspaceSettingsPath())
}

func readSettingsDocument(path string) (SettingsDocument, error) {
	doc := SettingsDocument{
		Path:     path,
		Document: map[string]any{},
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return doc, nil
		}
		return doc, fmt.Errorf("read settings %s: %w", path, err)
	}

	doc.RawJSON = string(raw)
	if strings.TrimSpace(doc.RawJSON) == "" {
		return doc, nil
	}

	if err := json.Unmarshal(raw, &doc.Document); err != nil {
		doc.Document = map[string]any{}
		doc.ParseError = err.Error()
		return doc, nil
	}

	return doc, nil
}
