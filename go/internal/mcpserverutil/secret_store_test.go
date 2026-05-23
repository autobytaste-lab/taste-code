package mcpserverutil

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFileSecretStoreRoundTripUsesPrivatePermissions verifies the behavior covered by file
// secret store round trip uses private permissions.
func TestFileSecretStoreRoundTripUsesPrivatePermissions(t *testing.T) {
	path := SecretStorePath(filepath.Join(t.TempDir(), ".tastecode"))
	values := map[string]string{
		MissingSecretStorageKey("demo@external", "github", "TOKEN"): "secret-token",
	}
	if err := WriteFileSecretStore(path, values); err != nil {
		t.Fatalf("WriteFileSecretStore: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat secret store: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("secret store mode = %v, want 0600", got)
	}
	loaded, err := LoadFileSecretStore(path)
	if err != nil {
		t.Fatalf("LoadFileSecretStore: %v", err)
	}
	if loaded[MissingSecretStorageKey("demo@external", "github", "TOKEN")] != "secret-token" {
		t.Fatalf("secret was not loaded")
	}
}
