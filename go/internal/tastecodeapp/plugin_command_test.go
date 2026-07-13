// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/cli"
)

func TestRunPluginCommandValidateJSON(t *testing.T) {
	var stdout bytes.Buffer
	err := runPluginCommandWithIO(cli.PluginCommand{Command: "validate", Args: []string{"../plugin/testdata/plugins/valid-v2-direct-tool"}, OutputFormat: cli.OutputJSON}, &stdout, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("expected JSON output: %v\n%s", err, stdout.String())
	}
	if payload["ok"] != true {
		t.Fatalf("expected ok true, got %#v", payload)
	}
}

func TestRunPluginCommandValidateInvalidReturnsError(t *testing.T) {
	var stdout bytes.Buffer
	err := runPluginCommandWithIO(cli.PluginCommand{Command: "validate", Args: []string{"../plugin/testdata/plugins/invalid-missing-command"}, OutputFormat: cli.OutputText}, &stdout, &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected validation error")
	}
	if !strings.Contains(stdout.String(), "command_missing") {
		t.Fatalf("expected command_missing diagnostic, got %s", stdout.String())
	}
}

func TestRunPluginCommandInstallAndList(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	workspace := t.TempDir()
	if err := os.Chdir(workspace); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	fixture, err := filepath.Abs(filepath.Join(origWd, "../plugin/testdata/plugins/valid-v2-direct-tool"))
	if err != nil {
		t.Fatal(err)
	}
	var installOut bytes.Buffer
	if err := runPluginCommandWithIO(cli.PluginCommand{Command: "install", Args: []string{fixture}, OutputFormat: cli.OutputJSON}, &installOut, &bytes.Buffer{}); err != nil {
		t.Fatalf("install failed: %v\n%s", err, installOut.String())
	}
	if !strings.Contains(installOut.String(), "valid-v2-direct-tool@external") {
		t.Fatalf("expected installed plugin id, got %s", installOut.String())
	}

	var listOut bytes.Buffer
	if err := runPluginCommandWithIO(cli.PluginCommand{Command: "list", OutputFormat: cli.OutputJSON}, &listOut, &bytes.Buffer{}); err != nil {
		t.Fatalf("list failed: %v\n%s", err, listOut.String())
	}
	if !strings.Contains(listOut.String(), "valid-v2-direct-tool@external") {
		t.Fatalf("expected listed plugin id, got %s", listOut.String())
	}
}

func TestDefaultPluginManagerConfigPrefersWorkspaceTastecode(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	workspace := t.TempDir()
	workspaceConfigHomeRaw := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(workspaceConfigHomeRaw, 0o755); err != nil {
		t.Fatal(err)
	}
	workspaceConfigHome, err := filepath.EvalSymlinks(workspaceConfigHomeRaw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(workspace); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origWd)

	cfg := defaultPluginManagerConfig()
	if cfg.ConfigHome != workspaceConfigHome {
		t.Fatalf("ConfigHome = %q, want workspace .tastecode %q", cfg.ConfigHome, workspaceConfigHome)
	}
	if cfg.BinRoot != filepath.Join(workspaceConfigHome, "bin") {
		t.Fatalf("BinRoot = %q", cfg.BinRoot)
	}
}
