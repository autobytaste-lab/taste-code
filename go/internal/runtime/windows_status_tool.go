// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	goruntime "runtime"
	"strings"
)

type windowsStatusCommand struct {
	Available bool   `json:"available"`
	Path      string `json:"path,omitempty"`
}

type windowsStatusOutput struct {
	HostOS                     string                          `json:"host_os"`
	HostOSDisplay              string                          `json:"host_os_display"`
	Arch                       string                          `json:"arch"`
	DefaultShell               string                          `json:"default_shell,omitempty"`
	ToolSelectionGuidance      string                          `json:"tool_selection_guidance"`
	Commands                   map[string]windowsStatusCommand `json:"commands"`
	WindowsComputerUseProvider *WindowsComputerUseStatus       `json:"windows_computer_use_provider,omitempty"`
}

func (t *toolExecutor) handleWindowsStatus(ctx context.Context, input string) (string, error) {
	var params map[string]interface{}
	if strings.TrimSpace(input) != "" {
		if err := json.Unmarshal([]byte(input), &params); err != nil {
			return "", err
		}
	}

	hostGOOS := goruntime.GOOS
	if t != nil && strings.TrimSpace(t.hostGOOS) != "" {
		hostGOOS = strings.TrimSpace(t.hostGOOS)
	}
	out := windowsStatusForGOOS(hostGOOS)
	if t != nil && t.windowsTerminalBackend != nil {
		status := t.windowsTerminalBackend.Status(ctx)
		out.WindowsComputerUseProvider = &status
	}
	return toJSON(out)
}

func handleWindowsStatusBuiltin(input string) (string, error) {
	var params map[string]interface{}
	if strings.TrimSpace(input) != "" {
		if err := json.Unmarshal([]byte(input), &params); err != nil {
			return "", err
		}
	}
	return toJSON(windowsStatusForGOOS(goruntime.GOOS))
}

func windowsStatusForGOOS(hostGOOS string) windowsStatusOutput {
	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell == "" {
		shell = strings.TrimSpace(os.Getenv("ComSpec"))
	}
	return windowsStatusOutput{
		HostOS:                hostGOOS,
		HostOSDisplay:         hostOSDisplayName(hostGOOS),
		Arch:                  goruntime.GOARCH,
		DefaultShell:          shell,
		ToolSelectionGuidance: hostToolSelectionGuidance(hostGOOS),
		Commands: map[string]windowsStatusCommand{
			"powershell":       commandStatus("powershell"),
			"pwsh":             commandStatus("pwsh"),
			"cmd":              firstCommandStatus([]string{"cmd.exe", "cmd"}),
			"windows_terminal": commandStatus("wt"),
			"uvx":              commandStatus("uvx"),
			"go":               commandStatus("go"),
			"msvc_cl":          commandStatus("cl"),
		},
	}
}

func commandStatus(name string) windowsStatusCommand {
	path, err := exec.LookPath(name)
	if err != nil {
		return windowsStatusCommand{}
	}
	return windowsStatusCommand{Available: true, Path: path}
}

func firstCommandStatus(names []string) windowsStatusCommand {
	for _, name := range names {
		status := commandStatus(name)
		if status.Available {
			return status
		}
	}
	return windowsStatusCommand{}
}
