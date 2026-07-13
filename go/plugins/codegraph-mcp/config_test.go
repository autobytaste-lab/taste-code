// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var codegraphEnvKeys = []string{
	"CODEGRAPH_PLUGIN_DIR",
	"CODEGRAPH_DATA_DIR",
	"CODEGRAPH_REPOS_DIR",
	"CODEGRAPH_ALLOWED_ROOTS",
	"CODEGRAPH_MAX_FILE_BYTES",
	"CODEGRAPH_INDEX_CONCURRENCY",
	"CODEGRAPH_QUERY_TIMEOUT",
	"CODEGRAPH_LOG_LEVEL",
	"TASTECODE_CONFIG_HOME",
}

func TestNewConfigFromEnvDefaults(t *testing.T) {
	clearCodegraphEnv(t)
	pluginDir := t.TempDir()
	t.Setenv("CODEGRAPH_PLUGIN_DIR", pluginDir)

	cfg, err := NewConfigFromEnv("0.1.0")
	if err != nil {
		t.Fatalf("NewConfigFromEnv returned error: %v", err)
	}
	if cfg.Version != "0.1.0" {
		t.Fatalf("Version = %q, want 0.1.0", cfg.Version)
	}
	if cfg.DataDir == "" {
		t.Fatalf("DataDir is empty")
	}
	wantDataDir := pluginDir
	if cfg.DataDir != wantDataDir {
		t.Fatalf("DataDir = %q, want %q", cfg.DataDir, wantDataDir)
	}
	wantReposDir := filepath.Join(pluginDir, "repositories")
	if cfg.ReposDir != wantReposDir {
		t.Fatalf("ReposDir = %q, want %q", cfg.ReposDir, wantReposDir)
	}
	if len(cfg.AllowedRoots) != 1 || cfg.AllowedRoots[0] != cfg.ReposDir {
		t.Fatalf("AllowedRoots = %+v, want default ReposDir allowed", cfg.AllowedRoots)
	}
	if cfg.MaxFileBytes != 1_000_000 {
		t.Fatalf("MaxFileBytes = %d, want 1000000", cfg.MaxFileBytes)
	}
	if cfg.IndexConcurrency != 2 {
		t.Fatalf("IndexConcurrency = %d, want 2", cfg.IndexConcurrency)
	}
	if cfg.QueryTimeout != 10*time.Second {
		t.Fatalf("QueryTimeout = %v, want 10s", cfg.QueryTimeout)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("LogLevel = %q, want info", cfg.LogLevel)
	}
}

func TestNewConfigFromEnvDefaultsToTasteCodePluginDeployRoot(t *testing.T) {
	clearCodegraphEnv(t)
	configHome := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)

	cfg, err := NewConfigFromEnv("dev")
	if err != nil {
		t.Fatalf("NewConfigFromEnv returned error: %v", err)
	}
	pluginDir := filepath.Join(configHome, "plugins", ServerName)
	if cfg.DataDir != pluginDir {
		t.Fatalf("DataDir = %q, want default plugin root data dir", cfg.DataDir)
	}
	if cfg.ReposDir != filepath.Join(pluginDir, "repositories") {
		t.Fatalf("ReposDir = %q, want default plugin repositories dir", cfg.ReposDir)
	}
	if len(cfg.AllowedRoots) != 1 || cfg.AllowedRoots[0] != cfg.ReposDir {
		t.Fatalf("AllowedRoots = %+v, want default ReposDir allowed", cfg.AllowedRoots)
	}
}

func TestCodegraphPluginDirDefaultsToUserTasteCodePluginsDir(t *testing.T) {
	clearCodegraphEnv(t)

	got, err := codegraphPluginDir()
	if err != nil {
		t.Fatalf("codegraphPluginDir returned error: %v", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir returned error: %v", err)
	}
	want := filepath.Join(home, ".tastecode", "plugins", ServerName)
	if got != want {
		t.Fatalf("codegraphPluginDir = %q, want %q", got, want)
	}
}

func TestNewConfigFromEnvCustomValues(t *testing.T) {
	clearCodegraphEnv(t)
	dataDir := filepath.Join(t.TempDir(), "data")
	reposDir := filepath.Join(t.TempDir(), "repos")
	rootA := filepath.Join(t.TempDir(), "a")
	rootB := filepath.Join(t.TempDir(), "b")
	if err := os.MkdirAll(rootA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(rootB, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CODEGRAPH_PLUGIN_DIR", t.TempDir())
	t.Setenv("CODEGRAPH_DATA_DIR", dataDir)
	t.Setenv("CODEGRAPH_REPOS_DIR", reposDir)
	t.Setenv("CODEGRAPH_ALLOWED_ROOTS", rootA+string(os.PathListSeparator)+rootB)
	t.Setenv("CODEGRAPH_MAX_FILE_BYTES", "2048")
	t.Setenv("CODEGRAPH_INDEX_CONCURRENCY", "4")
	t.Setenv("CODEGRAPH_QUERY_TIMEOUT", "3s")
	t.Setenv("CODEGRAPH_LOG_LEVEL", "debug")

	cfg, err := NewConfigFromEnv("dev")
	if err != nil {
		t.Fatalf("NewConfigFromEnv returned error: %v", err)
	}
	if cfg.DataDir != dataDir {
		t.Fatalf("DataDir = %q, want %q", cfg.DataDir, dataDir)
	}
	if cfg.ReposDir != reposDir {
		t.Fatalf("ReposDir = %q, want %q", cfg.ReposDir, reposDir)
	}
	if len(cfg.AllowedRoots) != 3 {
		t.Fatalf("AllowedRoots len = %d, want 3 including repos dir", len(cfg.AllowedRoots))
	}
	if cfg.AllowedRoots[2] != cfg.ReposDir {
		t.Fatalf("AllowedRoots = %+v, want repos dir appended", cfg.AllowedRoots)
	}
	if cfg.MaxFileBytes != 2048 || cfg.IndexConcurrency != 4 || cfg.QueryTimeout != 3*time.Second || cfg.LogLevel != "debug" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestNewConfigFromEnvLoadsPluginDotEnv(t *testing.T) {
	clearCodegraphEnv(t)
	pluginDir := t.TempDir()
	allowedRoot := filepath.Join(pluginDir, "allowed")
	dotenv := "\n" +
		"# comments are ignored\n" +
		"CODEGRAPH_DATA_DIR=env-data\n" +
		"CODEGRAPH_REPOS_DIR=env-repos\n" +
		"CODEGRAPH_ALLOWED_ROOTS=" + allowedRoot + "\n" +
		"CODEGRAPH_MAX_FILE_BYTES=4096\n" +
		"CODEGRAPH_INDEX_CONCURRENCY=3\n" +
		"CODEGRAPH_QUERY_TIMEOUT=5s\n" +
		"CODEGRAPH_LOG_LEVEL=warn\n"
	if err := os.WriteFile(filepath.Join(pluginDir, ".env"), []byte(dotenv), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEGRAPH_PLUGIN_DIR", pluginDir)

	cfg, err := NewConfigFromEnv("dev")
	if err != nil {
		t.Fatalf("NewConfigFromEnv returned error: %v", err)
	}
	if cfg.DataDir != filepath.Join(pluginDir, "env-data") {
		t.Fatalf("DataDir = %q", cfg.DataDir)
	}
	if cfg.ReposDir != filepath.Join(pluginDir, "env-repos") {
		t.Fatalf("ReposDir = %q", cfg.ReposDir)
	}
	if len(cfg.AllowedRoots) != 2 || cfg.AllowedRoots[0] != allowedRoot || cfg.AllowedRoots[1] != cfg.ReposDir {
		t.Fatalf("AllowedRoots = %+v", cfg.AllowedRoots)
	}
	if cfg.MaxFileBytes != 4096 || cfg.IndexConcurrency != 3 || cfg.QueryTimeout != 5*time.Second || cfg.LogLevel != "warn" {
		t.Fatalf("unexpected config from .env: %+v", cfg)
	}
}

func TestNewConfigFromEnvDoesNotOverrideExistingEnvWithDotEnv(t *testing.T) {
	clearCodegraphEnv(t)
	pluginDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(pluginDir, ".env"), []byte("CODEGRAPH_LOG_LEVEL=warn\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEGRAPH_PLUGIN_DIR", pluginDir)
	t.Setenv("CODEGRAPH_LOG_LEVEL", "debug")

	cfg, err := NewConfigFromEnv("dev")
	if err != nil {
		t.Fatalf("NewConfigFromEnv returned error: %v", err)
	}
	if cfg.LogLevel != "debug" {
		t.Fatalf("LogLevel = %q, want existing env value debug", cfg.LogLevel)
	}
}

func clearCodegraphEnv(t *testing.T) {
	t.Helper()
	original := make(map[string]string, len(codegraphEnvKeys))
	present := make(map[string]bool, len(codegraphEnvKeys))
	for _, key := range codegraphEnvKeys {
		if value, ok := os.LookupEnv(key); ok {
			original[key] = value
			present[key] = true
		}
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("Unsetenv(%s): %v", key, err)
		}
	}
	t.Cleanup(func() {
		for _, key := range codegraphEnvKeys {
			if present[key] {
				_ = os.Setenv(key, original[key])
			} else {
				_ = os.Unsetenv(key)
			}
		}
	})
}
