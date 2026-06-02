package runtime

import (
	"context"
	"fmt"
	"strings"
)

type WindowsTerminalBackend interface {
	Status(ctx context.Context) WindowsComputerUseStatus
	Open(ctx context.Context, req WindowsTerminalOpenRequest) (WindowsTerminalToolResult, error)
	Focus(ctx context.Context, req WindowsTerminalSessionRequest) (WindowsTerminalToolResult, error)
	Snapshot(ctx context.Context, req WindowsTerminalSnapshotRequest) (WindowsTerminalToolResult, error)
	SendText(ctx context.Context, req WindowsTerminalSendTextRequest) (WindowsTerminalToolResult, error)
	SendCommand(ctx context.Context, req WindowsTerminalSendCommandRequest) (WindowsTerminalToolResult, error)
	Shortcut(ctx context.Context, req WindowsTerminalShortcutRequest) (WindowsTerminalToolResult, error)
	Close(ctx context.Context, req WindowsTerminalCloseRequest) (WindowsTerminalToolResult, error)
}

type WindowsTerminalOpenRequest struct {
	Shell   string `json:"shell,omitempty"`
	Cwd     string `json:"cwd,omitempty"`
	Command string `json:"command,omitempty"`
	Title   string `json:"title,omitempty"`
}

type WindowsTerminalSessionRequest struct {
	SessionID string `json:"session_id"`
}

type WindowsTerminalSnapshotRequest struct {
	SessionID         string `json:"session_id"`
	IncludeScreenshot bool   `json:"include_screenshot,omitempty"`
	IncludeRawUITree  bool   `json:"include_raw_ui_tree,omitempty"`
}

type WindowsTerminalSendTextRequest struct {
	SessionID string `json:"session_id"`
	Text      string `json:"text"`
}

type WindowsTerminalWaitRequest struct {
	Mode           string `json:"mode,omitempty"`
	Text           string `json:"text,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
}

type WindowsTerminalSendCommandRequest struct {
	SessionID string                     `json:"session_id"`
	Command   string                     `json:"command"`
	Wait      WindowsTerminalWaitRequest `json:"wait,omitempty"`
}

type WindowsTerminalShortcutRequest struct {
	SessionID string   `json:"session_id"`
	Keys      []string `json:"keys"`
}

type WindowsTerminalCloseRequest struct {
	SessionID string `json:"session_id"`
	Force     bool   `json:"force,omitempty"`
}

type WindowsTerminalToolResult struct {
	SessionID    string                 `json:"session_id,omitempty"`
	Summary      string                 `json:"summary"`
	ActiveWindow string                 `json:"active_window,omitempty"`
	Text         string                 `json:"text,omitempty"`
	PromptHint   string                 `json:"prompt_hint,omitempty"`
	Raw          map[string]interface{} `json:"raw,omitempty"`
}

func normalizeWindowsTerminalSessionID(sessionID string) (string, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return "", fmt.Errorf("session_id is required")
	}
	return sessionID, nil
}
