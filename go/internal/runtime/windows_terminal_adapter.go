// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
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
	Use(ctx context.Context, req WindowsComputerUseRequest) (WindowsTerminalToolResult, error)
}

type WindowsComputerUseRequest struct {
	Tool      string                 `json:"tool"`
	Arguments map[string]interface{} `json:"arguments,omitempty"`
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

type MCPWindowsTerminalBackend struct {
	manager *mcppkg.McpServerManager
	config  WindowsComputerUseProviderConfig
}

func NewMCPWindowsTerminalBackend(manager *mcppkg.McpServerManager, cfg WindowsComputerUseProviderConfig) *MCPWindowsTerminalBackend {
	return &MCPWindowsTerminalBackend{manager: manager, config: NormalizeWindowsComputerUseProviderConfig(cfg)}
}

func (b *MCPWindowsTerminalBackend) Status(ctx context.Context) WindowsComputerUseStatus {
	if b == nil || b.manager == nil {
		status := WindowsComputerUseStatusFromConfig(NormalizeWindowsComputerUseProviderConfig(WindowsComputerUseProviderConfig{Enabled: true}), "windows", nil)
		status.Healthy = false
		status.Phase = "missing_manager"
		status.Error = "Windows terminal MCP manager is not configured"
		return status
	}
	tools := b.availableMCPToolNames()
	if len(tools) == 0 {
		tools = requiredWindowsMCPTools
	}
	return WindowsComputerUseStatusFromConfig(b.config, "windows", tools)
}

func (b *MCPWindowsTerminalBackend) Open(ctx context.Context, req WindowsTerminalOpenRequest) (WindowsTerminalToolResult, error) {
	if err := b.ensureHealthy(ctx); err != nil {
		return WindowsTerminalToolResult{}, err
	}
	command := windowsTerminalLaunchCommand(req)
	_, err := b.callMCPTool(ctx, "shell", map[string]interface{}{"command": command})
	if err != nil {
		return WindowsTerminalToolResult{}, err
	}
	return WindowsTerminalToolResult{SessionID: windowsTerminalSessionID(req), Summary: "opened Windows terminal session", ActiveWindow: req.Title}, nil
}

func (b *MCPWindowsTerminalBackend) Focus(ctx context.Context, req WindowsTerminalSessionRequest) (WindowsTerminalToolResult, error) {
	if err := b.ensureHealthy(ctx); err != nil {
		return WindowsTerminalToolResult{}, err
	}
	_, err := b.callMCPTool(ctx, "Snapshot", map[string]interface{}{"include_screenshot": false})
	if err != nil {
		return WindowsTerminalToolResult{}, err
	}
	return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "focused Windows terminal session"}, nil
}

func (b *MCPWindowsTerminalBackend) Snapshot(ctx context.Context, req WindowsTerminalSnapshotRequest) (WindowsTerminalToolResult, error) {
	if err := b.ensureHealthy(ctx); err != nil {
		return WindowsTerminalToolResult{}, err
	}
	raw, err := b.callMCPTool(ctx, "Snapshot", map[string]interface{}{"include_screenshot": req.IncludeScreenshot})
	if err != nil {
		return WindowsTerminalToolResult{}, err
	}
	return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "captured Windows terminal snapshot", Raw: map[string]interface{}{"provider_result": raw}}, nil
}

func (b *MCPWindowsTerminalBackend) SendText(ctx context.Context, req WindowsTerminalSendTextRequest) (WindowsTerminalToolResult, error) {
	if err := b.ensureHealthy(ctx); err != nil {
		return WindowsTerminalToolResult{}, err
	}
	_, err := b.callMCPTool(ctx, "Type", map[string]interface{}{"text": req.Text})
	if err != nil {
		return WindowsTerminalToolResult{}, err
	}
	return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "typed text into Windows terminal"}, nil
}

func (b *MCPWindowsTerminalBackend) SendCommand(ctx context.Context, req WindowsTerminalSendCommandRequest) (WindowsTerminalToolResult, error) {
	if err := b.ensureHealthy(ctx); err != nil {
		return WindowsTerminalToolResult{}, err
	}
	_, err := b.callMCPTool(ctx, "Type", map[string]interface{}{"text": req.Command, "enter": true})
	if err != nil {
		return WindowsTerminalToolResult{}, err
	}
	if req.Wait.Mode == "text" && strings.TrimSpace(req.Wait.Text) != "" {
		_, _ = b.callMCPTool(ctx, "WaitFor", map[string]interface{}{"text": req.Wait.Text, "timeout": req.Wait.TimeoutSeconds})
	}
	return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "sent command to Windows terminal"}, nil
}

func (b *MCPWindowsTerminalBackend) Shortcut(ctx context.Context, req WindowsTerminalShortcutRequest) (WindowsTerminalToolResult, error) {
	if err := b.ensureHealthy(ctx); err != nil {
		return WindowsTerminalToolResult{}, err
	}
	_, err := b.callMCPTool(ctx, "Shortcut", map[string]interface{}{"keys": req.Keys})
	if err != nil {
		return WindowsTerminalToolResult{}, err
	}
	return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "sent shortcut to Windows terminal"}, nil
}

func (b *MCPWindowsTerminalBackend) Close(ctx context.Context, req WindowsTerminalCloseRequest) (WindowsTerminalToolResult, error) {
	if err := b.ensureHealthy(ctx); err != nil {
		return WindowsTerminalToolResult{}, err
	}
	keys := []string{"alt", "f4"}
	if req.Force {
		keys = []string{"ctrl", "c"}
	}
	_, err := b.callMCPTool(ctx, "Shortcut", map[string]interface{}{"keys": keys})
	if err != nil {
		return WindowsTerminalToolResult{}, err
	}
	return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "closed Windows terminal session"}, nil
}

func (b *MCPWindowsTerminalBackend) Use(ctx context.Context, req WindowsComputerUseRequest) (WindowsTerminalToolResult, error) {
	if err := b.ensureHealthy(ctx); err != nil {
		return WindowsTerminalToolResult{}, err
	}
	tool := normalizeWindowsComputerUseProviderTool(req.Tool)
	if tool == "" {
		return WindowsTerminalToolResult{}, fmt.Errorf("tool is required")
	}
	raw, err := b.callMCPTool(ctx, tool, req.Arguments)
	if err != nil {
		return WindowsTerminalToolResult{}, err
	}
	return WindowsTerminalToolResult{Summary: "called Windows MCP " + tool, Raw: map[string]interface{}{"provider_result": raw}}, nil
}

func (b *MCPWindowsTerminalBackend) ensureHealthy(ctx context.Context) error {
	status := b.Status(ctx)
	if !status.Healthy {
		if status.Error != "" {
			return fmt.Errorf("Windows terminal provider is not configured or healthy: %s", status.Error)
		}
		return fmt.Errorf("Windows terminal provider is not configured or healthy")
	}
	return nil
}

func (b *MCPWindowsTerminalBackend) callMCPTool(ctx context.Context, toolName string, arguments map[string]interface{}) (string, error) {
	if b == nil || b.manager == nil {
		return "", fmt.Errorf("Windows terminal MCP manager is not configured")
	}
	result, err := b.manager.CallTool(ctx, b.qualifiedMCPToolName(toolName), arguments)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(result)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (b *MCPWindowsTerminalBackend) qualifiedMCPToolName(toolName string) string {
	toolName = strings.TrimSpace(toolName)
	serverName := strings.TrimSpace(b.config.ID)
	if serverName == "" {
		serverName = DefaultWindowsComputerUseProviderID
	}
	if strings.Contains(toolName, ".") || strings.Contains(toolName, "__") {
		return toolName
	}
	return serverName + "." + toolName
}

func (b *MCPWindowsTerminalBackend) availableMCPToolNames() []string {
	if b == nil || b.manager == nil {
		return nil
	}
	serverName := strings.TrimSpace(b.config.ID)
	if serverName == "" {
		serverName = DefaultWindowsComputerUseProviderID
	}
	cached := b.manager.CachedToolsForServer(serverName)
	tools := make([]string, 0, len(cached))
	for _, tool := range cached {
		if strings.TrimSpace(tool.RawName) != "" {
			tools = append(tools, tool.RawName)
		} else if strings.TrimSpace(tool.Tool.Name) != "" {
			tools = append(tools, tool.Tool.Name)
		} else if strings.TrimSpace(tool.QualifiedName) != "" {
			tools = append(tools, tool.QualifiedName)
		}
	}
	return tools
}

func windowsTerminalLaunchCommand(req WindowsTerminalOpenRequest) string {
	shell := strings.TrimSpace(req.Shell)
	if shell == "" {
		shell = "powershell"
	}
	command := "wt.exe " + shell
	if cwd := strings.TrimSpace(req.Cwd); cwd != "" {
		command += " -d " + shellQuoteWindowsArg(cwd)
	}
	if title := strings.TrimSpace(req.Title); title != "" {
		command += " --title " + shellQuoteWindowsArg(title)
	}
	if initial := strings.TrimSpace(req.Command); initial != "" {
		command += " -NoExit -Command " + shellQuoteWindowsArg(initial)
	}
	return command
}

func windowsTerminalSessionID(req WindowsTerminalOpenRequest) string {
	if title := strings.TrimSpace(req.Title); title != "" {
		return title
	}
	if cwd := strings.TrimSpace(req.Cwd); cwd != "" {
		return "wt:" + cwd
	}
	return "wt:default"
}

func shellQuoteWindowsArg(value string) string {
	value = strings.ReplaceAll(value, "'", "''")
	return "'" + value + "'"
}

func normalizeWindowsTerminalSessionID(sessionID string) (string, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return "", fmt.Errorf("session_id is required")
	}
	return sessionID, nil
}
