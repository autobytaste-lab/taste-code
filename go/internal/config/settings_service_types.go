// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package config

import "strings"

type SettingsScope string

const (
	SettingsScopeUser      SettingsScope = "user"
	SettingsScopeWorkspace SettingsScope = "workspace"
)

type SettingsServiceOptions struct {
	Workspace  string
	ConfigHome string
}

type SettingsDocument struct {
	Path       string
	Document   map[string]any
	RawJSON    string
	ParseError string
}

type SettingProvenance struct {
	Value     any    `json:"value,omitempty"`
	Source    string `json:"source"`
	Path      string `json:"path,omitempty"`
	Overrides string `json:"overrides,omitempty"`
}

type SettingsMigrationMessage struct {
	Kind    string
	Path    string
	Message string
}

type SettingsChange struct {
	Scope    SettingsScope
	Settings WorkspaceSettingsBody
}

type SettingsSaveResult struct {
	View       *WorkspaceSettingsView
	Effective  map[string]any
	Provenance map[string]SettingProvenance
	Messages   []SettingsMigrationMessage
	Warnings   []string
}

func normalizeSettingsScope(scope string) SettingsScope {
	if strings.ToLower(strings.TrimSpace(scope)) == string(SettingsScopeWorkspace) {
		return SettingsScopeWorkspace
	}
	return SettingsScopeUser
}
