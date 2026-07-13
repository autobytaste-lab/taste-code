// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

var windowsComputerUseAliasToProviderTool = map[string]string{
	"windows_computer.app":          "App",
	"windows_computer.powershell":   "PowerShell",
	"windows_computer.screenshot":   "Screenshot",
	"windows_computer.snapshot":     "Snapshot",
	"windows_computer.click":        "Click",
	"windows_computer.type":         "Type",
	"windows_computer.scroll":       "Scroll",
	"windows_computer.move":         "Move",
	"windows_computer.shortcut":     "Shortcut",
	"windows_computer.wait":         "Wait",
	"windows_computer.wait_for":     "WaitFor",
	"windows_computer.multi_select": "MultiSelect",
	"windows_computer.multi_edit":   "MultiEdit",
	"windows_computer.clipboard":    "Clipboard",
	"windows_computer.process":      "Process",
	"windows_computer.notification": "Notification",
	"windows_computer.filesystem":   "FileSystem",
	"windows_computer.registry":     "Registry",
	"windows_computer.scrape":       "Scrape",
}

var windowsComputerUseProviderTools = map[string]string{
	"app": "App", "powershell": "PowerShell", "shell": "PowerShell", "screenshot": "Screenshot",
	"snapshot": "Snapshot", "click": "Click", "type": "Type", "scroll": "Scroll", "move": "Move",
	"shortcut": "Shortcut", "wait": "Wait", "waitfor": "WaitFor", "wait_for": "WaitFor",
	"multiselect": "MultiSelect", "multi_select": "MultiSelect", "multiedit": "MultiEdit", "multi_edit": "MultiEdit",
	"clipboard": "Clipboard", "process": "Process", "notification": "Notification", "filesystem": "FileSystem",
	"file_system": "FileSystem", "registry": "Registry", "scrape": "Scrape",
}

func isWindowsComputerUseToolName(name string) bool {
	name = NormalizeToolName(name)
	if name == "windows_computer.use" {
		return true
	}
	_, ok := windowsComputerUseAliasToProviderTool[name]
	return ok
}

func windowsComputerUseToolNames() []string {
	return []string{
		"windows_computer.use", "windows_computer.app", "windows_computer.powershell", "windows_computer.screenshot",
		"windows_computer.snapshot", "windows_computer.click", "windows_computer.type", "windows_computer.scroll",
		"windows_computer.move", "windows_computer.shortcut", "windows_computer.wait", "windows_computer.wait_for",
		"windows_computer.multi_select", "windows_computer.multi_edit", "windows_computer.clipboard", "windows_computer.process",
		"windows_computer.notification", "windows_computer.filesystem", "windows_computer.registry", "windows_computer.scrape",
	}
}

func normalizeWindowsComputerUseProviderTool(tool string) string {
	trimmed := strings.TrimSpace(tool)
	if trimmed == "" {
		return ""
	}
	if strings.Contains(trimmed, ".") || strings.Contains(trimmed, "__") {
		return trimmed
	}
	if canonical, ok := windowsComputerUseProviderTools[strings.ToLower(strings.ReplaceAll(trimmed, "-", "_"))]; ok {
		return canonical
	}
	for _, canonical := range windowsComputerUseProviderTools {
		if strings.EqualFold(trimmed, canonical) {
			return canonical
		}
	}
	return trimmed
}

func (t *toolExecutor) handleWindowsComputerUseTool(ctx context.Context, toolName, input string) (string, error) {
	if t == nil || t.windowsTerminalBackend == nil {
		return "", fmt.Errorf("Windows computer-use provider is not configured or healthy")
	}
	canonical := NormalizeToolName(toolName)
	var req WindowsComputerUseRequest
	if canonical == "windows_computer.use" {
		if err := decodeWindowsTerminalInput(input, &req); err != nil {
			return "", err
		}
	} else {
		providerTool, ok := windowsComputerUseAliasToProviderTool[canonical]
		if !ok {
			return "", fmt.Errorf("unsupported Windows computer-use tool %q", toolName)
		}
		var args map[string]interface{}
		if strings.TrimSpace(input) == "" {
			input = "{}"
		}
		if err := json.Unmarshal([]byte(input), &args); err != nil {
			return "", fmt.Errorf("invalid Windows computer-use tool input: %w", err)
		}
		req = WindowsComputerUseRequest{Tool: providerTool, Arguments: args}
	}
	req.Tool = normalizeWindowsComputerUseProviderTool(req.Tool)
	if strings.TrimSpace(req.Tool) == "" {
		return "", fmt.Errorf("tool is required")
	}
	if req.Arguments == nil {
		req.Arguments = map[string]interface{}{}
	}
	result, err := t.windowsTerminalBackend.Use(ctx, req)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}
