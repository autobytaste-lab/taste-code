package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNewConfigFromEnvDefaults(t *testing.T) {
	t.Setenv("CODEGRAPH_DATA_DIR", "")
	t.Setenv("CODEGRAPH_ALLOWED_ROOTS", "")
	t.Setenv("CODEGRAPH_MAX_FILE_BYTES", "")
	t.Setenv("CODEGRAPH_INDEX_CONCURRENCY", "")
	t.Setenv("CODEGRAPH_QUERY_TIMEOUT", "")
	t.Setenv("CODEGRAPH_LOG_LEVEL", "")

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
	wantDataDir := filepath.Join(mustUserHomeDir(t), ".tastecode", "plugins", "codegraph-mcp")
	if cfg.DataDir != wantDataDir {
		t.Fatalf("DataDir = %q, want %q", cfg.DataDir, wantDataDir)
	}
	if cfg.ReposDir == "" || filepath.Base(cfg.ReposDir) != "repositories" {
		t.Fatalf("ReposDir = %q, want default repositories folder", cfg.ReposDir)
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

func TestNewConfigFromEnvCustomValues(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	rootA := filepath.Join(t.TempDir(), "a")
	rootB := filepath.Join(t.TempDir(), "b")
	if err := os.MkdirAll(rootA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(rootB, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CODEGRAPH_DATA_DIR", dataDir)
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

func mustUserHomeDir(t *testing.T) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir returned error: %v", err)
	}
	if home == "" {
		t.Fatalf("UserHomeDir returned empty path")
	}
	return home
}
