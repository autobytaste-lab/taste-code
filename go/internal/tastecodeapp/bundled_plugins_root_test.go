// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

func TestFindBundledPluginsRootPrefersProjectByDefault(t *testing.T) {
	tmp := t.TempDir()
	workspace := filepath.Join(tmp, "workspace")
	projectPlugins := filepath.Join(workspace, "go", "plugins")
	configHome := filepath.Join(tmp, ".tastecode")
	configBundled := filepath.Join(configHome, "plugins", "bundled")
	writePluginManifest(t, filepath.Join(projectPlugins, "project-plugin"))
	writePluginManifest(t, filepath.Join(configBundled, "bundled-plugin"))
	t.Setenv("TASTECODE_DESKTOP_BUNDLED", "")

	got := findBundledPluginsRoot(workspace, configHome)
	if got != projectPlugins {
		t.Fatalf("findBundledPluginsRoot = %q, want project root %q", got, projectPlugins)
	}
}

func TestFindBundledPluginsRootPrefersRuntimeBundleInDesktopMode(t *testing.T) {
	tmp := t.TempDir()
	workspace := filepath.Join(tmp, "workspace")
	projectPlugins := filepath.Join(workspace, "go", "plugins")
	configHome := filepath.Join(tmp, ".tastecode")
	configBundled := filepath.Join(configHome, "plugins", "bundled")
	writePluginManifest(t, filepath.Join(projectPlugins, "project-plugin"))
	writePluginManifest(t, filepath.Join(configBundled, "bundled-plugin"))
	t.Setenv("TASTECODE_DESKTOP_BUNDLED", "1")

	got := findBundledPluginsRoot(workspace, configHome)
	if got != configBundled {
		t.Fatalf("findBundledPluginsRoot = %q, want bundled root %q", got, configBundled)
	}
}

func TestFindBundledPluginsRootDoesNotFallBackToProjectInDesktopMode(t *testing.T) {
	tmp := t.TempDir()
	workspace := filepath.Join(tmp, "workspace")
	projectPlugins := filepath.Join(workspace, "go", "plugins")
	writePluginManifest(t, filepath.Join(projectPlugins, "project-plugin"))
	t.Setenv("TASTECODE_DESKTOP_BUNDLED", "1")

	got := findBundledPluginsRoot(workspace, filepath.Join(tmp, ".tastecode"))
	if got != "" {
		t.Fatalf("findBundledPluginsRoot = %q, want no source-tree fallback in desktop bundled mode", got)
	}
}

func TestPluginManagerFromConfigIgnoresExplicitBundledRootInDesktopMode(t *testing.T) {
	tmp := t.TempDir()
	workspace := filepath.Join(tmp, "workspace")
	projectPlugins := filepath.Join(workspace, "go", "plugins")
	configHome := filepath.Join(tmp, ".tastecode")
	configBundled := filepath.Join(configHome, "plugins", "bundled")
	writePluginManifest(t, filepath.Join(projectPlugins, "project-plugin"))
	writePluginManifest(t, filepath.Join(configBundled, "bundled-plugin"))
	explicit := filepath.Join("go", "plugins")
	t.Setenv("TASTECODE_DESKTOP_BUNDLED", "1")

	manager, failures := pluginManagerFromConfig(config.RuntimePluginConfig{BundledRoot: &explicit}, configHome, workspace)
	if len(failures) != 0 {
		t.Fatalf("plugin discovery failures: %+v", failures)
	}
	plugins := manager.List()
	if len(plugins) != 1 {
		t.Fatalf("discovered plugins = %d, want 1", len(plugins))
	}
	rp, ok := plugins[0].(*pluginpkg.RegisteredPlugin)
	if !ok {
		t.Fatalf("plugin type = %T, want RegisteredPlugin", plugins[0])
	}
	if rp.Metadata.Root != filepath.Join(configBundled, "bundled-plugin") {
		t.Fatalf("plugin root = %q, want app/config bundled root under %q", rp.Metadata.Root, configBundled)
	}
}

func writePluginManifest(t *testing.T, pluginRoot string) {
	t.Helper()
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{"name":"demo","version":"1.0.0","description":"demo"}`), 0o644); err != nil {
		t.Fatal(err)
	}
}
