package runtime

import (
	"fmt"
	"os"
	goruntime "runtime"
	"strings"
)

func appendHostEnvironmentContext(systemPrompt string) string {
	section := hostEnvironmentPromptSection()
	if strings.TrimSpace(systemPrompt) == "" {
		return section
	}
	if strings.Contains(systemPrompt, "## Host Environment") {
		return systemPrompt
	}
	return strings.TrimRight(systemPrompt, "\n") + "\n\n" + section
}

func hostEnvironmentPromptSection() string {
	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell == "" {
		shell = strings.TrimSpace(os.Getenv("ComSpec"))
	}
	if shell == "" {
		shell = "unknown"
	}
	return fmt.Sprintf("## Host Environment\n- Operating system: %s (%s)\n- Default shell: %s\n- Tool selection: use bash/shell tools on macOS or Linux; use powershell only on Windows.", hostOSDisplayName(goruntime.GOOS), goruntime.GOOS, shell)
}

func hostOSDisplayName(goos string) string {
	switch goos {
	case "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	case "windows":
		return "Windows"
	default:
		if goos == "" {
			return "unknown"
		}
		return goos
	}
}

func filterHostCompatibleToolDefinitions(defs []ToolDefinition) []ToolDefinition {
	if len(defs) == 0 {
		return defs
	}
	filtered := make([]ToolDefinition, 0, len(defs))
	for _, def := range defs {
		if isHostCompatibleToolName(def.Name) {
			filtered = append(filtered, def)
		}
	}
	return filtered
}

func filterHostCompatibleToolNames(names []string) []string {
	if len(names) == 0 {
		return names
	}
	filtered := make([]string, 0, len(names))
	for _, name := range names {
		if isHostCompatibleToolName(name) {
			filtered = append(filtered, name)
		}
	}
	return filtered
}

func isHostCompatibleToolName(name string) bool {
	switch NormalizeToolName(name) {
	case "powershell":
		return goruntime.GOOS == "windows"
	case "macos_system_profiler", "macos_spotlight_search", "macos_app_list", "macos_open", "macos_screen_record":
		return goruntime.GOOS == "darwin"
	default:
		return true
	}
}
