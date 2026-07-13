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

func windowsTerminalToolNames() []string {
	return []string{
		"windows_terminal.open",
		"windows_terminal.focus",
		"windows_terminal.snapshot",
		"windows_terminal.send_text",
		"windows_terminal.send_command",
		"windows_terminal.shortcut",
		"windows_terminal.close",
	}
}

func (t *toolExecutor) handleWindowsTerminalTool(ctx context.Context, toolName, input string) (string, error) {
	if t == nil || t.windowsTerminalBackend == nil {
		return "", fmt.Errorf("Windows terminal provider is not configured or healthy")
	}
	var result WindowsTerminalToolResult
	var err error
	switch NormalizeToolName(toolName) {
	case "windows_terminal.open":
		var req WindowsTerminalOpenRequest
		if err := decodeWindowsTerminalInput(input, &req); err != nil {
			return "", err
		}
		result, err = t.windowsTerminalBackend.Open(ctx, req)
	case "windows_terminal.focus":
		var req WindowsTerminalSessionRequest
		if err := decodeWindowsTerminalInput(input, &req); err != nil {
			return "", err
		}
		req.SessionID, err = normalizeWindowsTerminalSessionID(req.SessionID)
		if err != nil {
			return "", err
		}
		result, err = t.windowsTerminalBackend.Focus(ctx, req)
	case "windows_terminal.snapshot":
		var req WindowsTerminalSnapshotRequest
		if err := decodeWindowsTerminalInput(input, &req); err != nil {
			return "", err
		}
		req.SessionID, err = normalizeWindowsTerminalSessionID(req.SessionID)
		if err != nil {
			return "", err
		}
		result, err = t.windowsTerminalBackend.Snapshot(ctx, req)
	case "windows_terminal.send_text":
		var req WindowsTerminalSendTextRequest
		if err := decodeWindowsTerminalInput(input, &req); err != nil {
			return "", err
		}
		req.SessionID, err = normalizeWindowsTerminalSessionID(req.SessionID)
		if err != nil {
			return "", err
		}
		if req.Text == "" {
			return "", fmt.Errorf("text is required")
		}
		result, err = t.windowsTerminalBackend.SendText(ctx, req)
	case "windows_terminal.send_command":
		var req WindowsTerminalSendCommandRequest
		if err := decodeWindowsTerminalInput(input, &req); err != nil {
			return "", err
		}
		req.SessionID, err = normalizeWindowsTerminalSessionID(req.SessionID)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(req.Command) == "" {
			return "", fmt.Errorf("command is required")
		}
		result, err = t.windowsTerminalBackend.SendCommand(ctx, req)
	case "windows_terminal.shortcut":
		var req WindowsTerminalShortcutRequest
		if err := decodeWindowsTerminalInput(input, &req); err != nil {
			return "", err
		}
		req.SessionID, err = normalizeWindowsTerminalSessionID(req.SessionID)
		if err != nil {
			return "", err
		}
		if !isWindowsTerminalShortcutAllowlisted(req.Keys) {
			return "", fmt.Errorf("shortcut %q is not allowlisted for terminal-only control", strings.Join(req.Keys, "+"))
		}
		result, err = t.windowsTerminalBackend.Shortcut(ctx, req)
	case "windows_terminal.close":
		var req WindowsTerminalCloseRequest
		if err := decodeWindowsTerminalInput(input, &req); err != nil {
			return "", err
		}
		req.SessionID, err = normalizeWindowsTerminalSessionID(req.SessionID)
		if err != nil {
			return "", err
		}
		result, err = t.windowsTerminalBackend.Close(ctx, req)
	default:
		return "", fmt.Errorf("unsupported Windows terminal tool %q", toolName)
	}
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

func decodeWindowsTerminalInput(input string, target interface{}) error {
	if strings.TrimSpace(input) == "" {
		input = "{}"
	}
	if err := json.Unmarshal([]byte(input), target); err != nil {
		return fmt.Errorf("invalid Windows terminal tool input: %w", err)
	}
	return nil
}

func isWindowsTerminalShortcutAllowlisted(keys []string) bool {
	normalized := make([]string, 0, len(keys))
	for _, key := range keys {
		key = strings.ToLower(strings.TrimSpace(key))
		if key != "" {
			normalized = append(normalized, key)
		}
	}
	joined := strings.Join(normalized, "+")
	switch joined {
	case "ctrl+c", "ctrl+l", "ctrl+d", "ctrl+break", "enter", "esc", "escape":
		return true
	default:
		return false
	}
}
