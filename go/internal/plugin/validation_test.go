// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateBundleExpandsPlatformCommandPlaceholders(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "bin", PluginCommandPlatform())
	if err := os.MkdirAll(binDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "demo-tool"), []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"manifestVersion":2,"name":"platform-demo","version":"1.0.0","description":"demo plugin","permissions":["execute"],"tools":[{"name":"demo","description":"demo","inputSchema":{"type":"object"},"command":"./bin/${platform}/demo-tool"}]}`
	if err := os.WriteFile(filepath.Join(root, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
	result := ValidateBundle(root)
	if result.HasErrors() {
		t.Fatalf("expected platform placeholder command to validate, got %#v", result.Diagnostics)
	}
}

func TestPluginManagerResolvesPlatformCommandPlaceholders(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "bin", PluginCommandPlatform())
	if err := os.MkdirAll(binDir, 0755); err != nil {
		t.Fatal(err)
	}
	toolPath := filepath.Join(binDir, "demo-tool")
	if err := os.WriteFile(toolPath, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"manifestVersion":2,"name":"platform-demo","version":"1.0.0","description":"demo plugin","permissions":["execute"],"defaultEnabled":true,"tools":[{"name":"demo","description":"demo","inputSchema":{"type":"object"},"command":"./bin/${platform}/demo-tool"}]}`
	if err := os.WriteFile(filepath.Join(root, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
	pm := NewPluginManagerWithConfig(&ManagerConfig{})
	registered, failure := pm.loadPluginDirectoryLocked(root, Bundled)
	if failure != nil {
		t.Fatalf("load plugin: %v", failure.Err)
	}
	if len(registered.Tools) != 1 {
		t.Fatalf("tool count = %d", len(registered.Tools))
	}
	wantCommand := toolPath
	if registered.Tools[0].Command != wantCommand {
		t.Fatalf("command = %q, want %q", registered.Tools[0].Command, wantCommand)
	}
}

func TestPluginManifestMissingManifestVersionIsV1(t *testing.T) {
	var manifest PluginManifest
	if err := json.Unmarshal([]byte(`{"name":"legacy","version":"1.0.0","description":"legacy plugin"}`), &manifest); err != nil {
		t.Fatal(err)
	}
	if got := manifest.EffectiveManifestVersion(); got != 1 {
		t.Fatalf("expected missing manifestVersion to behave as v1, got %d", got)
	}
}

func TestPluginManifestParsesV2Compatibility(t *testing.T) {
	var manifest PluginManifest
	input := `{"manifestVersion":2,"name":"demo","version":"1.0.0","description":"demo plugin","tastecode":{"minVersion":"2026.05.0"}}`
	if err := json.Unmarshal([]byte(input), &manifest); err != nil {
		t.Fatal(err)
	}
	if got := manifest.EffectiveManifestVersion(); got != 2 {
		t.Fatalf("expected manifestVersion 2, got %d", got)
	}
	if manifest.TasteCode.MinVersion != "2026.05.0" {
		t.Fatalf("expected minVersion to parse, got %q", manifest.TasteCode.MinVersion)
	}
}

func TestValidateBundleAcceptsValidV2DirectTool(t *testing.T) {
	result := ValidateBundle("testdata/plugins/valid-v2-direct-tool")
	if result.HasErrors() {
		t.Fatalf("expected no errors, got %#v", result.Diagnostics)
	}
	if result.Manifest.Name != "valid-v2-direct-tool" {
		t.Fatalf("expected manifest to be populated, got %#v", result.Manifest)
	}
}

func TestValidateBundleWarnsForLegacyV1Manifest(t *testing.T) {
	result := ValidateBundle("testdata/plugins/legacy-v1-plugin")
	if result.HasErrors() {
		t.Fatalf("expected legacy v1 to load with warning, got %#v", result.Diagnostics)
	}
	if !result.HasWarningCode("manifest_legacy_v1") {
		t.Fatalf("expected manifest_legacy_v1 warning, got %#v", result.Diagnostics)
	}
}

func TestValidateBundleRejectsMissingCommand(t *testing.T) {
	result := ValidateBundle("testdata/plugins/invalid-missing-command")
	if !result.HasErrorCode("command_missing") {
		t.Fatalf("expected command_missing error, got %#v", result.Diagnostics)
	}
}

func TestValidateBundleRejectsPathEscape(t *testing.T) {
	result := ValidateBundle("testdata/plugins/invalid-path-escape")
	if !result.HasErrorCode("command_path_escape") {
		t.Fatalf("expected command_path_escape error, got %#v", result.Diagnostics)
	}
}

func TestValidateBundleRejectsSecretValues(t *testing.T) {
	result := ValidateBundle("testdata/plugins/invalid-secret-value")
	if !result.HasErrorCode("secret_value_forbidden") {
		t.Fatalf("expected secret_value_forbidden error, got %#v", result.Diagnostics)
	}
}

func TestValidateBundleRejectsUnknownUIToolReference(t *testing.T) {
	result := ValidateBundle("testdata/plugins/invalid-ui-tool-reference")
	if !result.HasErrorCode("ui_tool_unknown") {
		t.Fatalf("expected ui_tool_unknown error, got %#v", result.Diagnostics)
	}
}

func TestPluginManagerInstallFromPathRejectsInvalidBundle(t *testing.T) {
	installRoot := filepath.Join(t.TempDir(), "installed")
	pm := NewPluginManagerWithConfig(&ManagerConfig{InstallRoot: installRoot})
	_, err := pm.InstallFromPath("testdata/plugins/invalid-missing-command")
	if err == nil {
		t.Fatal("expected invalid bundle install to fail")
	}
	if !strings.Contains(err.Error(), "command_missing") {
		t.Fatalf("expected validation code in error, got %v", err)
	}
}

func TestPluginManagerInstallFromPathAcceptsValidV2Bundle(t *testing.T) {
	installRoot := filepath.Join(t.TempDir(), "installed")
	pm := NewPluginManagerWithConfig(&ManagerConfig{InstallRoot: installRoot})
	installed, err := pm.InstallFromPath("testdata/plugins/valid-v2-direct-tool")
	if err != nil {
		t.Fatalf("expected valid install: %v", err)
	}
	if installed.Metadata.ID != "valid-v2-direct-tool@external" {
		t.Fatalf("unexpected plugin id %q", installed.Metadata.ID)
	}
	if _, err := os.Stat(filepath.Join(installRoot, "valid-v2-direct-tool", "plugin.json")); err != nil {
		t.Fatalf("expected copied plugin.json: %v", err)
	}
}
