package tastecodeapp

import (
	"os"
	"path/filepath"
	"testing"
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
