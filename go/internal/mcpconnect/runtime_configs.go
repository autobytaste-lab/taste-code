package mcpconnect

import (
	"path/filepath"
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
			resolveModuleRelativeServerConfig(&cfg, entry.ModuleRoot)
			cfg.ProviderID = entry.PluginID + ":" + entry.DeclaredName
			cfg.DisplayName = pluginMCPDisplayName(entry.PluginName, entry.DeclaredName)
		}
		configs = append(configs, cfg)
	}
	return configs
}

func resolveModuleRelativeServerConfig(cfg *mcppkg.ServerConfig, moduleRoot string) {
	if cfg == nil || strings.TrimSpace(moduleRoot) == "" {
		return
	}
	cfg.Command = resolveModuleRelativePathEntry(moduleRoot, cfg.Command)
	cfg.HeadersHelper = resolveModuleRelativeShellCommand(moduleRoot, cfg.HeadersHelper)
}

func resolveModuleRelativePathEntry(moduleRoot, entry string) string {
	entry = strings.TrimSpace(entry)
	if entry == "" || isLiteralCommand(entry) || filepath.IsAbs(entry) {
		return entry
	}
	return filepath.Join(moduleRoot, entry)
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
