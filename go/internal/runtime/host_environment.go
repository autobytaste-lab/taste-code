package runtime

import (
	"fmt"
	"os"
	goruntime "runtime"
	"strings"
)

// appendHostEnvironmentContext implements the append host environment context operation.
func appendHostEnvironmentContext(systemPrompt string) string {
	sections := make([]string, 0, 2)
	if !strings.Contains(systemPrompt, "## Assistant Visibility") {
		sections = append(sections, assistantVisibilityPromptSection())
	}
	if !strings.Contains(systemPrompt, "# Search policy") {
		sections = append(sections, getSearchPolicySection())
	}
	if !strings.Contains(systemPrompt, "## Host Environment") {
		sections = append(sections, hostEnvironmentPromptSection())
	}
	section := strings.Join(sections, "\n\n")
	if strings.TrimSpace(systemPrompt) == "" {
		return section
	}
	if strings.TrimSpace(section) == "" {
		return systemPrompt
	}
	return strings.TrimRight(systemPrompt, "\n") + "\n\n" + section
}

// assistantVisibilityPromptSection implements the assistant visibility prompt section operation.
func assistantVisibilityPromptSection() string {
	return "## Assistant Visibility\n- All text output outside of tool use is displayed to the user.\n- Before calling one or more tools, briefly state the immediate visible action you are taking, unless the user explicitly asked for no narration.\n- If the task is not complete, do not stop after only describing the next action; emit the needed tool call in the same response. Only provide a final answer after the requested work is actually complete."
}

// hostEnvironmentPromptSection implements the host environment prompt section operation.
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

// hostOSDisplayName implements the host os display name operation.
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

// filterHostCompatibleToolDefinitions implements the filter host compatible tool definitions
// operation.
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

// filterHostCompatibleToolNames implements the filter host compatible tool names operation.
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

// isHostCompatibleToolName implements the is host compatible tool name operation.
func isHostCompatibleToolName(name string) bool {
	switch NormalizeToolName(name) {
	case "powershell":
		return goruntime.GOOS == "windows"
	case "macos_system_profiler", "macos_spotlight_search", "macos_app_list", "macos_open", "macos_screen_record", "macos_vm_service_screenshot":
		return goruntime.GOOS == "darwin"
	default:
		return true
	}
}
