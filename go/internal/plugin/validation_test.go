package plugin

import (
	"encoding/json"
	"testing"
)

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
