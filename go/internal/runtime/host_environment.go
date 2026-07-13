// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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
	return fmt.Sprintf("## Host Environment\n- Operating system: %s (%s)\n- Default shell: %s\n- Tool selection: %s", hostOSDisplayName(goruntime.GOOS), goruntime.GOOS, shell, hostToolSelectionGuidance(goruntime.GOOS))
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

// hostToolSelectionGuidance returns platform-specific tool selection guidance for the current
// binary target. The Go runtime uses runtime.GOOS, so desktop builds naturally
// advertise guidance for the OS they were built to run on.
func hostToolSelectionGuidance(goos string) string {
	switch goos {
	case "windows":
		return "use powershell for shell commands on Windows; do not use bash unless the user explicitly provides a Unix-like shell environment."
	case "darwin":
		return "use bash/shell tools on macOS; do not use powershell."
	case "linux":
		return "use bash/shell tools on Linux; do not use powershell."
	default:
		return "use only shell tools that are available on this operating system."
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
	return isHostCompatibleToolNameForGOOS(name, goruntime.GOOS)
}

func isHostCompatibleToolNameForGOOS(name, goos string) bool {
	switch NormalizeToolName(name) {
	case "bash":
		return goos != "windows"
	case "powershell", "cmd":
		return goos == "windows"
	case "macos_system_profiler", "macos_spotlight_search", "macos_app_list", "macos_open", "macos_screen_record", "macos_vm_service_screenshot":
		return goos == "darwin"
	case "windows_terminal.open", "windows_terminal.focus", "windows_terminal.snapshot", "windows_terminal.send_text", "windows_terminal.send_command", "windows_terminal.shortcut", "windows_terminal.close":
		return goos == "windows"
	default:
		if isWindowsComputerUseToolName(name) {
			return goos == "windows"
		}
		return true
	}
}
