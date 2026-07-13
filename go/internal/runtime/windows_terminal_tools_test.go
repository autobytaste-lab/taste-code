// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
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

func (f *fakeWindowsTerminalBackend) Use(ctx context.Context, req WindowsComputerUseRequest) (WindowsTerminalToolResult, error) {
	f.calls = append(f.calls, "use:"+req.Tool)
	return WindowsTerminalToolResult{Summary: "called " + req.Tool, Raw: map[string]interface{}{"arguments": req.Arguments}}, nil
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

func TestToolExecutorRoutesWindowsTerminalSendCommand(t *testing.T) {
	backend := &fakeWindowsTerminalBackend{}
	executor := NewToolExecutor("/tmp").(*toolExecutor)
	executor.hostGOOS = "windows"
	executor.SetWindowsTerminalBackend(backend)

	input := `{"session_id":"wt-1","command":"echo ok","wait":{"mode":"text","text":"ok","timeout_seconds":5}}`
	out, err := executor.Execute(context.Background(), "windows_terminal.send_command", input)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if !strings.Contains(out, "command sent") || !strings.Contains(out, "ok") {
		t.Fatalf("unexpected output: %s", out)
	}
	if len(backend.calls) != 1 || backend.calls[0] != "send_command:wt-1:echo ok:text" {
		t.Fatalf("calls = %#v", backend.calls)
	}
}

func TestDefaultProviderContextIncludesWindowsComputerUseToolsWhenHealthy(t *testing.T) {
	executor := NewToolExecutor("/tmp").(*toolExecutor)
	executor.SetWindowsTerminalBackend(&fakeWindowsTerminalBackend{})
	rt := &ConversationRuntime{toolExecutor: executor}

	names := rt.providerContextAllowedToolNames(nil, nil)
	for _, want := range []string{"cmd", "windows_status", "windows_terminal.snapshot", "windows_computer.snapshot"} {
		if !windowsToolNamesContain(names, want) {
			t.Fatalf("default provider context missing %s in %v", want, names)
		}
	}
}

func TestDefaultProviderContextSkipsWindowsComputerUseToolsWithoutBackend(t *testing.T) {
	rt := &ConversationRuntime{toolExecutor: NewToolExecutor("/tmp")}
	names := rt.providerContextAllowedToolNames(nil, nil)
	if !windowsToolNamesContain(names, "cmd") || !windowsToolNamesContain(names, "windows_status") {
		t.Fatalf("default provider context should include cmd and windows_status: %v", names)
	}
	if windowsToolNamesContain(names, "windows_terminal.snapshot") {
		t.Fatalf("default provider context should not include Windows terminal tools without backend: %v", names)
	}
	if windowsToolNamesContain(names, "windows_computer.snapshot") {
		t.Fatalf("default provider context should not include Windows computer-use tools without backend: %v", names)
	}
}

func TestToolExecutorRejectsWindowsTerminalWithoutBackend(t *testing.T) {
	executor := NewToolExecutor("/tmp").(*toolExecutor)
	executor.hostGOOS = "windows"
	_, err := executor.Execute(context.Background(), "windows_terminal.snapshot", `{"session_id":"wt-1"}`)
	if err == nil {
		t.Fatal("expected missing backend error")
	}
	if !strings.Contains(err.Error(), "Windows terminal provider is not configured") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWindowsTerminalShortcutAllowlist(t *testing.T) {
	backend := &fakeWindowsTerminalBackend{}
	executor := NewToolExecutor("/tmp").(*toolExecutor)
	executor.hostGOOS = "windows"
	executor.SetWindowsTerminalBackend(backend)

	_, err := executor.Execute(context.Background(), "windows_terminal.shortcut", `{"session_id":"wt-1","keys":["ctrl","l"]}`)
	if err != nil {
		t.Fatalf("allowlisted shortcut error: %v", err)
	}

	_, err = executor.Execute(context.Background(), "windows_terminal.shortcut", `{"session_id":"wt-1","keys":["alt","f4"]}`)
	if err == nil {
		t.Fatal("expected non-allowlisted shortcut error")
	}
	if !strings.Contains(err.Error(), "not allowlisted") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMCPWindowsTerminalBackendStatusWithoutManager(t *testing.T) {
	backend := NewMCPWindowsTerminalBackend(nil, WindowsComputerUseProviderConfig{Enabled: true})
	status := backend.Status(context.Background())
	if status.Healthy {
		t.Fatal("backend without MCP manager should be unhealthy")
	}
	if !strings.Contains(status.Error, "MCP manager") {
		t.Fatalf("unexpected status error: %#v", status)
	}
}

func TestConfigureWindowsTerminalBackendFromMCPPluginsRequiresPluginServer(t *testing.T) {
	manager := mcppkg.NewMcpServerManager(nil, 0, 0)
	executor := NewToolExecutor("/tmp")
	if ConfigureWindowsTerminalBackendFromMCPPlugins(executor, manager) {
		t.Fatal("backend should not be configured without an independent Windows MCP plugin server")
	}
}

func TestConfigureWindowsTerminalBackendFromMCPPluginsUsesPluginServer(t *testing.T) {
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{Name: "windows-mcp", Transport: "stdio", Command: "./bin/windows-mcp"}}, 0, 0)
	executor := NewToolExecutor("/tmp")
	if !ConfigureWindowsTerminalBackendFromMCPPlugins(executor, manager) {
		t.Fatal("expected backend to be configured from windows-mcp plugin server")
	}
	te := executor.(*toolExecutor)
	if te.windowsTerminalBackend == nil {
		t.Fatal("expected executor Windows terminal backend to be set")
	}
	status := te.windowsTerminalBackend.Status(context.Background())
	if status.ProviderID != "windows-mcp" || !status.Configured {
		t.Fatalf("unexpected plugin-backed status: %#v", status)
	}
}

func TestWindowsComputerUseGenericToolDispatchesToProvider(t *testing.T) {
	executor := NewToolExecutor("/tmp").(*toolExecutor)
	fake := &fakeWindowsTerminalBackend{}
	executor.SetWindowsTerminalBackend(fake)
	out, err := executor.handleWindowsComputerUseTool(context.Background(), "windows_computer.use", `{"tool":"click","arguments":{"loc":[10,20],"button":"left"}}`)
	if err != nil {
		t.Fatalf("handleWindowsComputerUseTool: %v", err)
	}
	if !strings.Contains(out, "Click") || len(fake.calls) != 1 || fake.calls[0] != "use:Click" {
		t.Fatalf("out=%s calls=%v", out, fake.calls)
	}
}

func TestWindowsComputerUseAliasToolDispatchesToProvider(t *testing.T) {
	executor := NewToolExecutor("/tmp").(*toolExecutor)
	fake := &fakeWindowsTerminalBackend{}
	executor.SetWindowsTerminalBackend(fake)
	out, err := executor.handleWindowsComputerUseTool(context.Background(), "windows_computer.move", `{"loc":[100,200],"drag":true}`)
	if err != nil {
		t.Fatalf("handleWindowsComputerUseTool: %v", err)
	}
	if !strings.Contains(out, "Move") || len(fake.calls) != 1 || fake.calls[0] != "use:Move" {
		t.Fatalf("out=%s calls=%v", out, fake.calls)
	}
}

func windowsToolNamesContain(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestWindowsComputerUseToolsRegisteredWithExpectedPermissions(t *testing.T) {
	specs := mvpToolSpecsByName()
	for _, name := range windowsComputerUseToolNames() {
		spec, ok := specs[name]
		if !ok {
			t.Fatalf("missing Windows computer-use builtin tool %q", name)
		}
		if name == "windows_computer.snapshot" || name == "windows_computer.screenshot" || name == "windows_computer.wait" || name == "windows_computer.wait_for" || name == "windows_computer.process" {
			if spec.RequiredPermission != PermissionReadOnly {
				t.Fatalf("%s permission = %q, want read-only", name, spec.RequiredPermission)
			}
		} else if spec.RequiredPermission != PermissionDangerFull {
			t.Fatalf("%s permission = %q, want danger-full-access", name, spec.RequiredPermission)
		}
		if isHostCompatibleToolNameForGOOS(name, "darwin") {
			t.Fatalf("%s should be Windows-only", name)
		}
		if !isHostCompatibleToolNameForGOOS(name, "windows") {
			t.Fatalf("%s should be available on Windows", name)
		}
	}
}
