// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpconnect

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
)

func ActiveServerConfigs(entries []ClientEntry) []mcppkg.ServerConfig {
	var configs []mcppkg.ServerConfig
	for _, entry := range entries {
		if !entry.Active || entry.Status == StatusMissingCredentials || entry.Status == StatusNeedsAuth {
			continue
		}
		cfg, ok := ServerConfigFromEntry(entry)
		if !ok {
			continue
		}
		if entry.Origin == OriginTasteCodeMCPModule {
			cfg.Name = pluginMCPRuntimeServerName(entry.PluginID, entry.DeclaredName)
			resolveModuleRelativeServerConfig(&cfg, entry.ModuleRoot)
			cfg.ProviderID = entry.PluginID + ":" + entry.DeclaredName
			cfg.DisplayName = pluginMCPDisplayName(entry.PluginName, entry.DeclaredName)
		}
		configs = append(configs, cfg)
	}
	return configs
}

func pluginMCPRuntimeServerName(pluginID, declaredName string) string {
	return sanitizePluginMCPRuntimeName(pluginID) + "__" + sanitizePluginMCPRuntimeName(declaredName)
}

func sanitizePluginMCPRuntimeName(value string) string {
	value = strings.TrimSpace(value)
	var b strings.Builder
	lastUnderscore := false
	for _, r := range value {
		valid := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_'
		if valid {
			b.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}

func resolveModuleRelativeServerConfig(cfg *mcppkg.ServerConfig, moduleRoot string) {
	if cfg == nil || strings.TrimSpace(moduleRoot) == "" {
		return
	}
	cfg.Command = resolveModuleRelativePathEntry(moduleRoot, cfg.Command)
	cfg.HeadersHelper = resolveModuleRelativeShellCommand(moduleRoot, cfg.HeadersHelper)
	resolveModuleEnvPlaceholders(cfg, moduleRoot)
}

func resolveModuleEnvPlaceholders(cfg *mcppkg.ServerConfig, moduleRoot string) {
	if cfg == nil || len(cfg.Env) == 0 || strings.TrimSpace(moduleRoot) == "" {
		return
	}
	configHome := tasteCodeConfigHome()
	for key, value := range cfg.Env {
		replacer := strings.NewReplacer(
			"${PLUGIN_DIR}", strings.TrimSpace(moduleRoot),
			"${TASTECODE_CONFIG_HOME}", configHome,
		)
		cfg.Env[key] = replacer.Replace(value)
	}
}

func tasteCodeConfigHome() string {
	if home := strings.TrimSpace(os.Getenv("TASTECODE_CONFIG_HOME")); home != "" {
		return home
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, ".tastecode")
	}
	return ""
}

func resolveModuleRelativePathEntry(moduleRoot, entry string) string {
	entry = expandModuleCommandPlaceholders(strings.TrimSpace(entry))
	if entry == "" || isLiteralCommand(entry) || filepath.IsAbs(entry) {
		return entry
	}
	return filepath.Join(moduleRoot, entry)
}

func expandModuleCommandPlaceholders(command string) string {
	if command == "" {
		return ""
	}
	platform := runtime.GOOS + "-" + runtime.GOARCH
	replacer := strings.NewReplacer(
		"${os}", runtime.GOOS,
		"{{os}}", runtime.GOOS,
		"${arch}", runtime.GOARCH,
		"{{arch}}", runtime.GOARCH,
		"${platform}", platform,
		"{{platform}}", platform,
	)
	return replacer.Replace(command)
}

func resolveModuleRelativeShellCommand(moduleRoot, command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return command
	}
	resolved := resolveModuleRelativePathEntry(moduleRoot, fields[0])
	if resolved == fields[0] {
		return command
	}
	fields[0] = shellQuote(resolved)
	return strings.Join(fields, " ")
}

func isLiteralCommand(command string) bool {
	if strings.HasPrefix(command, "${") || strings.HasPrefix(command, "$HOME") || strings.Contains(command, "/") || strings.HasPrefix(command, ".") {
		return false
	}
	return true
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	if !strings.ContainsAny(value, " \t\n'\"\\$`!&|;()<>*?[]{}") {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
