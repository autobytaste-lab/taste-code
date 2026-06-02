package runtime

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type fakeWindowsTerminalBackend struct {
	calls []string
}

func (f *fakeWindowsTerminalBackend) Status(ctx context.Context) WindowsComputerUseStatus {
	return WindowsComputerUseStatus{Configured: true, Healthy: true, Phase: "healthy", HostOS: "windows", ProviderID: DefaultWindowsComputerUseProviderID, Backend: WindowsComputerUseBackendWindowsMCP, Transport: "stdio"}
}

func (f *fakeWindowsTerminalBackend) Open(ctx context.Context, req WindowsTerminalOpenRequest) (WindowsTerminalToolResult, error) {
	f.calls = append(f.calls, "open:"+req.Shell+":"+req.Cwd+":"+req.Command)
	return WindowsTerminalToolResult{SessionID: "wt-1", Summary: "opened terminal", ActiveWindow: "Windows Terminal"}, nil
}

func (f *fakeWindowsTerminalBackend) Focus(ctx context.Context, req WindowsTerminalSessionRequest) (WindowsTerminalToolResult, error) {
	f.calls = append(f.calls, "focus:"+req.SessionID)
	return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "focused terminal", ActiveWindow: "Windows Terminal"}, nil
}

func (f *fakeWindowsTerminalBackend) Snapshot(ctx context.Context, req WindowsTerminalSnapshotRequest) (WindowsTerminalToolResult, error) {
	f.calls = append(f.calls, "snapshot:"+req.SessionID)
	return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "PowerShell prompt ready", ActiveWindow: "Windows Terminal", Text: "PS C:\\repo>"}, nil
}

func (f *fakeWindowsTerminalBackend) SendText(ctx context.Context, req WindowsTerminalSendTextRequest) (WindowsTerminalToolResult, error) {
	f.calls = append(f.calls, "send_text:"+req.SessionID+":"+req.Text)
	return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "typed text"}, nil
}

func (f *fakeWindowsTerminalBackend) SendCommand(ctx context.Context, req WindowsTerminalSendCommandRequest) (WindowsTerminalToolResult, error) {
	f.calls = append(f.calls, "send_command:"+req.SessionID+":"+req.Command+":"+req.Wait.Mode)
	return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "command sent", Text: "ok"}, nil
}

func (f *fakeWindowsTerminalBackend) Shortcut(ctx context.Context, req WindowsTerminalShortcutRequest) (WindowsTerminalToolResult, error) {
	f.calls = append(f.calls, "shortcut:"+req.SessionID+":"+strings.Join(req.Keys, "+"))
	return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "shortcut sent"}, nil
}

func (f *fakeWindowsTerminalBackend) Close(ctx context.Context, req WindowsTerminalCloseRequest) (WindowsTerminalToolResult, error) {
	f.calls = append(f.calls, "close:"+req.SessionID)
	return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "closed terminal"}, nil
}

func TestWindowsTerminalBackendInterfaceShapes(t *testing.T) {
	backend := &fakeWindowsTerminalBackend{}
	result, err := backend.Open(context.Background(), WindowsTerminalOpenRequest{Shell: "powershell", Cwd: "C:\\repo", Command: "echo hi"})
	if err != nil {
		t.Fatalf("Open error: %v", err)
	}
	if result.SessionID != "wt-1" || result.Summary == "" {
		t.Fatalf("unexpected result: %#v", result)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	if !strings.Contains(string(data), "session_id") {
		t.Fatalf("result JSON should use snake_case fields, got %s", data)
	}
}
