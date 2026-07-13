// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	"github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

func runPluginCommand(action *cli.PluginCommand) error {
	return runPluginCommandWithIO(*action, os.Stdout, os.Stderr)
}

func runPluginCommandWithIO(action cli.PluginCommand, stdout io.Writer, stderr io.Writer) error {
	manager := plugin.NewPluginManagerWithConfig(defaultPluginManagerConfig())
	discovered, failures := manager.DiscoverConfigured()
	for _, discoveredPlugin := range discovered {
		_ = manager.Register(discoveredPlugin)
	}
	for _, failure := range failures {
		fmt.Fprintf(stderr, "plugin load warning: %v\n", failure.Err)
	}

	switch action.Command {
	case "list":
		return writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": true, "plugins": manager.Summaries()})
	case "validate":
		if len(action.Args) != 1 {
			return fmt.Errorf("usage: tastecode plugin validate <dir>")
		}
		result := plugin.ValidateBundle(action.Args[0])
		_ = writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": !result.HasErrors(), "result": result})
		return result.Error()
	case "install":
		if len(action.Args) != 1 {
			return fmt.Errorf("usage: tastecode plugin install <dir>")
		}
		installed, err := manager.InstallFromPath(action.Args[0])
		if err != nil {
			_ = writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": false, "error": err.Error()})
			return err
		}
		return writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": true, "plugin": installed.Summary()})
	case "enable":
		return runPluginEnableDisable(manager, stdout, action, true)
	case "disable":
		return runPluginEnableDisable(manager, stdout, action, false)
	case "uninstall":
		if len(action.Args) != 1 {
			return fmt.Errorf("usage: tastecode plugin uninstall <id>")
		}
		removed, err := manager.Uninstall(action.Args[0])
		if err != nil {
			_ = writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": false, "error": err.Error()})
			return err
		}
		return writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": true, "plugin": removed.Summary()})
	default:
		return fmt.Errorf("unknown plugin command %q", action.Command)
	}
}

func runPluginEnableDisable(manager *plugin.PluginManager, stdout io.Writer, action cli.PluginCommand, enabled bool) error {
	if len(action.Args) != 1 {
		if enabled {
			return fmt.Errorf("usage: tastecode plugin enable <id>")
		}
		return fmt.Errorf("usage: tastecode plugin disable <id>")
	}
	var updated *plugin.RegisteredPlugin
	var err error
	if enabled {
		updated, err = manager.Enable(action.Args[0])
	} else {
		updated, err = manager.Disable(action.Args[0])
	}
	if err != nil {
		_ = writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": false, "error": err.Error()})
		return err
	}
	return writePluginOutput(stdout, action.OutputFormat, map[string]any{"ok": true, "plugin": updated.Summary()})
}

func defaultPluginManagerConfig() *plugin.ManagerConfig {
	configHome := filepath.Join(".", ".tastecode")
	if cwd, err := os.Getwd(); err == nil && strings.TrimSpace(cwd) != "" {
		workspaceConfigHome := filepath.Join(cwd, ".tastecode")
		if info, statErr := os.Stat(workspaceConfigHome); statErr == nil && info.IsDir() {
			configHome = workspaceConfigHome
		}
	}
	if configHome == filepath.Join(".", ".tastecode") {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			configHome = filepath.Join(home, ".tastecode")
		}
	}
	cfg := &plugin.ManagerConfig{
		ConfigHome:     configHome,
		InstallRoot:    filepath.Join(configHome, "plugins", "installed"),
		BinRoot:        filepath.Join(configHome, "bin"),
		BundledRoot:    defaultBundledPluginsRoot(),
		EnabledPlugins: map[string]bool{},
	}
	return cfg
}

func defaultBundledPluginsRoot() string {
	if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" {
		exeDir := filepath.Dir(exe)
		candidates := []string{
			filepath.Join(exeDir, "plugins"),
			filepath.Join(exeDir, "tastecode-runtime", "plugins"),
			filepath.Join(exeDir, "..", "Resources", "tastecode-runtime", "plugins"),
			filepath.Join(exeDir, "..", "plugins"),
			filepath.Join(exeDir, "..", "lib", "tastecode", "tastecode-runtime", "plugins"),
			filepath.Join(exeDir, "..", "lib", "tastecode", "plugins"),
			filepath.Join(exeDir, "..", "share", "tastecode", "plugins"),
		}
		for _, candidate := range candidates {
			if pluginRootHasManifests(candidate) {
				return filepath.Clean(candidate)
			}
		}
	}
	return ""
}

func writePluginOutput(stdout io.Writer, format cli.OutputFormat, payload map[string]any) error {
	if format == cli.OutputJSON {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(payload)
	}
	if ok, _ := payload["ok"].(bool); !ok {
		if errText, _ := payload["error"].(string); errText != "" {
			_, err := fmt.Fprintf(stdout, "error: %s\n", errText)
			return err
		}
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, string(data))
	return err
}
