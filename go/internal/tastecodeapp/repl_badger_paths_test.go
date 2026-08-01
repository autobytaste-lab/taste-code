package tastecodeapp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

func TestConfigureWebModeBadgerPathsUsesIndependentUIDefaults(t *testing.T) {
	cwd := t.TempDir()
	t.Setenv("TASTECODE_STATE_DIR", "")
	t.Setenv("TASTECODE_BADGER_KV_PATH", "")
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH", "")

	configureWebModeBadgerPaths(cwd)

	if got, want := os.Getenv("TASTECODE_BADGER_KV_PATH"), filepath.Join(cwd, ".tastecode", "badger-kv-ui"); got != want {
		t.Fatalf("TASTECODE_BADGER_KV_PATH = %q, want %q", got, want)
	}
	if got, want := os.Getenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH"), filepath.Join(cwd, ".tastecode", "badger-sessions-ui"); got != want {
		t.Fatalf("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH = %q, want %q", got, want)
	}
}

func TestConfigureWebModeBadgerPathsUsesStateDir(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("TASTECODE_STATE_DIR", stateDir)
	t.Setenv("TASTECODE_BADGER_KV_PATH", "")
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH", "")

	configureWebModeBadgerPaths(t.TempDir())

	if got, want := os.Getenv("TASTECODE_BADGER_KV_PATH"), filepath.Join(stateDir, "badger-kv-ui"); got != want {
		t.Fatalf("TASTECODE_BADGER_KV_PATH = %q, want %q", got, want)
	}
	if got, want := os.Getenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH"), filepath.Join(stateDir, "badger-sessions-ui"); got != want {
		t.Fatalf("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH = %q, want %q", got, want)
	}
}

func TestConfigureReplSessionPersistenceBadgerPathAvoidsRuntimeKVPath(t *testing.T) {
	cwd := t.TempDir()
	cfg := config.SessionPersistenceConfig{
		Backend:    "badger",
		BadgerPath: filepath.Join(cwd, ".tastecode", "badger-kv"),
	}
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH", "")

	configureReplSessionPersistenceBadgerPath(cwd, &cfg)

	want := filepath.Join(cwd, ".tastecode", "badger-sessions")
	if got := cfg.BadgerPath; got != want {
		t.Fatalf("cfg.BadgerPath = %q, want %q", got, want)
	}
	if got := os.Getenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH"); got != want {
		t.Fatalf("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH = %q, want %q", got, want)
	}
}

func TestConfigureReplSessionPersistenceBadgerPathAvoidsRuntimeKVEnvPath(t *testing.T) {
	cwd := t.TempDir()
	cfg := config.SessionPersistenceConfig{Backend: "badger"}
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH", filepath.Join(cwd, ".tastecode", "badger-kv"))

	configureReplSessionPersistenceBadgerPath(cwd, &cfg)

	want := filepath.Join(cwd, ".tastecode", "badger-sessions")
	if got := cfg.BadgerPath; got != want {
		t.Fatalf("cfg.BadgerPath = %q, want %q", got, want)
	}
	if got := os.Getenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH"); got != want {
		t.Fatalf("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH = %q, want %q", got, want)
	}
}

func TestConfigureReplSessionPersistenceBadgerPathPreservesExplicitSessionPath(t *testing.T) {
	cwd := t.TempDir()
	customPath := filepath.Join(cwd, ".tastecode", "custom-badger-sessions")
	cfg := config.SessionPersistenceConfig{Backend: "badger", BadgerPath: customPath}
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH", "")

	configureReplSessionPersistenceBadgerPath(cwd, &cfg)

	if got := cfg.BadgerPath; got != customPath {
		t.Fatalf("cfg.BadgerPath = %q, want %q", got, customPath)
	}
	if got := os.Getenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH"); got != "" {
		t.Fatalf("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH = %q, want empty", got)
	}
}
