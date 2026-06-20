# Windows Terminal Computer-Use Provider Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a first-version Windows terminal computer-use provider that detects Windows-MCP availability, exposes safe `windows_terminal.*` tools, gates dangerous actions, and surfaces provider status in the desktop UI.

**Architecture:** Add a Go runtime provider adapter around the existing MCP manager instead of exposing raw Windows-MCP tools directly. Register high-level `windows_terminal.*` tool specs conditionally by host/provider capability, route execution through a small adapter/permission layer, and add Flutter API/model/UI code for setup/status. Keep raw `windows_desktop.*` out of v1 implementation except as explicit future work.

**Tech Stack:** Go runtime (`go/internal/runtime`, `go/internal/mcp`, `go/internal/config`), existing MCP server manager, existing permission policy/tool registry, Flutter desktop UI (`clients/flutter/tastecode_ui`), Go unit tests, Flutter widget/model tests when the Flutter test harness is available.

---

## Scope split

This plan implements a safe terminal-first v1 from the approved design:

- Included:
  - Provider configuration/status model.
  - Windows host/provider detection.
  - Windows-MCP capability validation through existing MCP manager patterns.
  - `windows_terminal.open`, `windows_terminal.focus`, `windows_terminal.snapshot`, `windows_terminal.send_text`, `windows_terminal.send_command`, `windows_terminal.shortcut`, `windows_terminal.close` specs and executor routing.
  - Permission requirements and shortcut allowlist.
  - UI setup/status card and runtime API plumbing.
  - Unit/integration tests with a fake adapter.
- Deferred:
  - Raw `windows_desktop.*` proxy tools.
  - Real Windows UI automation implementation independent of Windows-MCP.
  - Remote non-localhost provider support beyond status warnings.
  - Perfect shell prompt detection.

## File structure

### Go runtime files

- Create `go/internal/runtime/windows_computer_use_provider.go`
  - Provider config/status structs.
  - Normalization and status text helpers.
  - Required Windows-MCP tool list.
  - Capability validation helper.

- Create `go/internal/runtime/windows_terminal_adapter.go`
  - `WindowsTerminalBackend` interface.
  - `MCPWindowsTerminalBackend` implementation that translates terminal wrapper operations into MCP calls.
  - Fake-friendly structs for open/focus/snapshot/send/shortcut/close requests.

- Create `go/internal/runtime/windows_terminal_tools.go`
  - JSON input structs.
  - Tool handler dispatch for all `windows_terminal.*` tools.
  - Shortcut allowlist.
  - Response shaping.

- Modify `go/internal/runtime/tool_executor.go`
  - Add optional `windowsTerminalBackend WindowsTerminalBackend` field.
  - Add constructors/setter used by tests and runtime bootstrapping.
  - Dispatch `windows_terminal.*` calls to `handleWindowsTerminalTool`.

- Modify `go/internal/runtime/mvp_tool_specs.go`
  - Add tool specs for `windows_terminal.*`.
  - Use `PermissionReadOnly` for snapshot/focus if no input is sent, `PermissionDangerFull` for input/process-control tools.

- Modify `go/internal/runtime/host_environment.go`
  - Add host compatibility helper for Windows terminal tools.
  - Include Windows provider status line in host environment prompt when configured/healthy.

- Create/modify tests:
  - `go/internal/runtime/windows_computer_use_provider_test.go`
  - `go/internal/runtime/windows_terminal_tools_test.go`
  - `go/internal/runtime/tool_registry_test.go`
  - `go/internal/runtime/conversation_test.go`

### MCP/runtime API files

- Inspect and modify exact API server file during Task 7 after locating route definitions with:
  - `rg -n "fetchSettings|tailnet|mcp|status|runtime" /Users/dev/autobytaste/taste-code/go/internal /Users/dev/autobytaste/taste-code/go/cmd`
- Expected additions:
  - `GET /api/windows-computer-use/status`
  - `POST /api/windows-computer-use/check`
  - Response uses `WindowsComputerUseStatus` from runtime package or an API-local DTO mirroring it.

### Flutter UI files

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
  - Add `_fetchWindowsComputerUseStatus()` wrapper.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_workspace.dart`
  - Add settings/workspace panel entry if this is where runtime health cards currently live.

- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
  - Wire status fetch callback into provider/settings page if existing provider manager page is the best location.

- Modify API/model file located during Task 8 with:
  - `rg -n "class .*Api|fetchTailnetStatus|fetchSettings|RuntimeSettings" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib`

---

## Task 1: Provider config/status model and capability validation

**Files:**
- Create: `go/internal/runtime/windows_computer_use_provider.go`
- Test: `go/internal/runtime/windows_computer_use_provider_test.go`

- [ ] **Step 1: Write failing provider normalization/status tests**

Create `go/internal/runtime/windows_computer_use_provider_test.go` with:

```go
package runtime

import "testing"

func TestNormalizeWindowsComputerUseProviderConfigDefaults(t *testing.T) {
	cfg := NormalizeWindowsComputerUseProviderConfig(WindowsComputerUseProviderConfig{})

	if cfg.ID != "windows-mcp-local" {
		t.Fatalf("ID = %q; want windows-mcp-local", cfg.ID)
	}
	if cfg.Kind != "windows_computer_use" {
		t.Fatalf("Kind = %q; want windows_computer_use", cfg.Kind)
	}
	if cfg.Backend != "windows-mcp" {
		t.Fatalf("Backend = %q; want windows-mcp", cfg.Backend)
	}
	if cfg.Transport != "stdio" {
		t.Fatalf("Transport = %q; want stdio", cfg.Transport)
	}
	if cfg.Command != "uvx" {
		t.Fatalf("Command = %q; want uvx", cfg.Command)
	}
	if len(cfg.Args) != 2 || cfg.Args[0] != "windows-mcp" || cfg.Args[1] != "serve" {
		t.Fatalf("Args = %#v; want [windows-mcp serve]", cfg.Args)
	}
}

func TestValidateWindowsMCPTools(t *testing.T) {
	status := ValidateWindowsMCPTools([]string{"Snapshot", "Screenshot", "Click", "Type", "Shortcut", "WaitFor"})
	if !status.Healthy {
		t.Fatalf("Healthy = false; missing=%v error=%q", status.MissingTools, status.Error)
	}
	if status.Phase != "healthy" {
		t.Fatalf("Phase = %q; want healthy", status.Phase)
	}

	missing := ValidateWindowsMCPTools([]string{"Snapshot", "Type"})
	if missing.Healthy {
		t.Fatal("Healthy = true; want false for missing tools")
	}
	if len(missing.MissingTools) != 3 {
		t.Fatalf("MissingTools = %#v; want Click, Shortcut, WaitFor", missing.MissingTools)
	}
	if missing.Phase != "missing_tools" {
		t.Fatalf("Phase = %q; want missing_tools", missing.Phase)
	}
}

func TestWindowsProviderStatusSecurityWarning(t *testing.T) {
	cfg := NormalizeWindowsComputerUseProviderConfig(WindowsComputerUseProviderConfig{
		Transport: "streamable-http",
		Host:      "0.0.0.0",
		Port:      8000,
		AuthMode:  "none",
	})
	status := WindowsComputerUseStatusFromConfig(cfg, "windows", []string{"Snapshot", "Click", "Type", "Shortcut", "WaitFor"})
	if status.SecurityWarning == "" {
		t.Fatal("expected security warning for unauthenticated non-localhost HTTP provider")
	}
	if status.Healthy {
		t.Fatal("expected unsafe provider to be unhealthy")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestNormalizeWindowsComputerUseProviderConfigDefaults|TestValidateWindowsMCPTools|TestWindowsProviderStatusSecurityWarning' -count=1
```

Expected: FAIL with undefined `NormalizeWindowsComputerUseProviderConfig` and related types.

- [ ] **Step 3: Implement provider model**

Create `go/internal/runtime/windows_computer_use_provider.go` with:

```go
package runtime

import (
	"fmt"
	"sort"
	"strings"
)

const (
	WindowsComputerUseProviderKind    = "windows_computer_use"
	WindowsComputerUseBackendWindowsMCP = "windows-mcp"
	DefaultWindowsComputerUseProviderID = "windows-mcp-local"
)

var requiredWindowsMCPTools = []string{"Snapshot", "Click", "Type", "Shortcut", "WaitFor"}

type WindowsComputerUseProviderConfig struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Backend   string   `json:"backend"`
	Transport string   `json:"transport"`
	Command   string   `json:"command,omitempty"`
	Args      []string `json:"args,omitempty"`
	Host      string   `json:"host,omitempty"`
	Port      int      `json:"port,omitempty"`
	AuthMode  string   `json:"authMode,omitempty"`
	Enabled   bool     `json:"enabled"`
}

type WindowsComputerUseStatus struct {
	Configured      bool     `json:"configured"`
	Healthy         bool     `json:"healthy"`
	Phase           string   `json:"phase"`
	HostOS          string   `json:"hostOS"`
	ProviderID      string   `json:"providerId"`
	Backend         string   `json:"backend"`
	Transport       string   `json:"transport"`
	Endpoint        string   `json:"endpoint,omitempty"`
	AvailableTools  []string `json:"availableTools,omitempty"`
	MissingTools    []string `json:"missingTools,omitempty"`
	SecurityWarning string   `json:"securityWarning,omitempty"`
	Error           string   `json:"error,omitempty"`
}

func NormalizeWindowsComputerUseProviderConfig(cfg WindowsComputerUseProviderConfig) WindowsComputerUseProviderConfig {
	cfg.ID = strings.TrimSpace(cfg.ID)
	if cfg.ID == "" {
		cfg.ID = DefaultWindowsComputerUseProviderID
	}
	cfg.Kind = strings.TrimSpace(cfg.Kind)
	if cfg.Kind == "" {
		cfg.Kind = WindowsComputerUseProviderKind
	}
	cfg.Backend = strings.TrimSpace(cfg.Backend)
	if cfg.Backend == "" {
		cfg.Backend = WindowsComputerUseBackendWindowsMCP
	}
	cfg.Transport = strings.TrimSpace(cfg.Transport)
	if cfg.Transport == "" {
		cfg.Transport = "stdio"
	}
	cfg.Command = strings.TrimSpace(cfg.Command)
	if cfg.Command == "" && cfg.Transport == "stdio" {
		cfg.Command = "uvx"
	}
	if len(cfg.Args) == 0 && cfg.Transport == "stdio" {
		cfg.Args = []string{"windows-mcp", "serve"}
	}
	cfg.Host = strings.TrimSpace(cfg.Host)
	if cfg.Host == "" && cfg.Transport != "stdio" {
		cfg.Host = "127.0.0.1"
	}
	cfg.AuthMode = strings.TrimSpace(cfg.AuthMode)
	if cfg.AuthMode == "" {
		cfg.AuthMode = "none"
	}
	return cfg
}

func ValidateWindowsMCPTools(tools []string) WindowsComputerUseStatus {
	seen := make(map[string]struct{}, len(tools))
	available := make([]string, 0, len(tools))
	for _, tool := range tools {
		name := strings.TrimSpace(tool)
		if name == "" {
			continue
		}
		seen[strings.ToLower(name)] = struct{}{}
		available = append(available, name)
	}
	sort.Strings(available)
	missing := make([]string, 0)
	for _, required := range requiredWindowsMCPTools {
		if _, ok := seen[strings.ToLower(required)]; !ok {
			missing = append(missing, required)
		}
	}
	status := WindowsComputerUseStatus{AvailableTools: available, MissingTools: missing}
	if len(missing) == 0 {
		status.Healthy = true
		status.Phase = "healthy"
		return status
	}
	status.Phase = "missing_tools"
	status.Error = fmt.Sprintf("Windows-MCP provider is missing required tools: %s", strings.Join(missing, ", "))
	return status
}

func WindowsComputerUseStatusFromConfig(cfg WindowsComputerUseProviderConfig, hostOS string, tools []string) WindowsComputerUseStatus {
	cfg = NormalizeWindowsComputerUseProviderConfig(cfg)
	status := ValidateWindowsMCPTools(tools)
	status.Configured = cfg.Enabled
	status.HostOS = strings.TrimSpace(hostOS)
	status.ProviderID = cfg.ID
	status.Backend = cfg.Backend
	status.Transport = cfg.Transport
	if cfg.Transport != "stdio" && cfg.Host != "" && cfg.Port > 0 {
		status.Endpoint = fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	}
	if status.HostOS != "windows" {
		status.Healthy = false
		status.Phase = "unavailable_host"
		status.Error = "Windows computer-use provider requires a Windows host or explicitly configured trusted Windows endpoint"
	}
	if warning := windowsProviderSecurityWarning(cfg); warning != "" {
		status.SecurityWarning = warning
		status.Healthy = false
		status.Phase = "unsafe_transport"
		status.Error = warning
	}
	return status
}

func windowsProviderSecurityWarning(cfg WindowsComputerUseProviderConfig) string {
	transport := strings.ToLower(strings.TrimSpace(cfg.Transport))
	if transport == "" || transport == "stdio" {
		return ""
	}
	host := strings.ToLower(strings.TrimSpace(cfg.Host))
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if !local && strings.EqualFold(cfg.AuthMode, "none") {
		return "Windows computer-use HTTP/SSE provider must bind to localhost or require authentication"
	}
	return ""
}
```

- [ ] **Step 4: Run provider tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestNormalizeWindowsComputerUseProviderConfigDefaults|TestValidateWindowsMCPTools|TestWindowsProviderStatusSecurityWarning' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add go/internal/runtime/windows_computer_use_provider.go go/internal/runtime/windows_computer_use_provider_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add windows computer-use provider status model"
```

## Task 2: Host compatibility and tool specs

**Files:**
- Modify: `go/internal/runtime/host_environment.go`
- Modify: `go/internal/runtime/mvp_tool_specs.go`
- Modify: `go/internal/runtime/tool_registry_test.go`

- [ ] **Step 1: Write failing host/spec tests**

Append to `go/internal/runtime/tool_registry_test.go`:

```go
func TestWindowsTerminalToolsAreBuiltinSpecs(t *testing.T) {
	reg := NewGlobalToolRegistry()
	defs := reg.Definitions(nil)
	nameSet := make(map[string]struct{}, len(defs))
	for _, def := range defs {
		nameSet[def.Name] = struct{}{}
	}
	for _, expected := range []string{
		"windows_terminal.open",
		"windows_terminal.focus",
		"windows_terminal.snapshot",
		"windows_terminal.send_text",
		"windows_terminal.send_command",
		"windows_terminal.shortcut",
		"windows_terminal.close",
	} {
		if _, ok := nameSet[expected]; !ok {
			t.Fatalf("missing expected Windows terminal tool spec %q", expected)
		}
	}
}

func TestWindowsTerminalHostCompatibility(t *testing.T) {
	if !isHostCompatibleToolNameForGOOS("windows_terminal.snapshot", "windows") {
		t.Fatal("windows terminal tools should be compatible on Windows")
	}
	if isHostCompatibleToolNameForGOOS("windows_terminal.snapshot", "darwin") {
		t.Fatal("windows terminal tools should not be host-compatible on macOS without provider override")
	}
	if isHostCompatibleToolNameForGOOS("windows_terminal.snapshot", "linux") {
		t.Fatal("windows terminal tools should not be host-compatible on Linux without provider override")
	}
}

func TestWindowsTerminalPermissionRequirements(t *testing.T) {
	policy := NewPermissionPolicy(PermissionReadOnly, nil, nil, nil)
	if got := policy.RequiredModeFor("windows_terminal.snapshot"); got != PermissionReadOnly {
		t.Fatalf("snapshot permission = %s; want readonly", got)
	}
	for _, name := range []string{"windows_terminal.send_text", "windows_terminal.send_command", "windows_terminal.shortcut", "windows_terminal.close"} {
		if got := policy.RequiredModeFor(name); got != PermissionDangerFull {
			t.Fatalf("%s permission = %s; want danger_full_access", name, got)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestWindowsTerminalToolsAreBuiltinSpecs|TestWindowsTerminalHostCompatibility|TestWindowsTerminalPermissionRequirements' -count=1
```

Expected: FAIL because tool specs and host compatibility are missing.

- [ ] **Step 3: Add tool specs**

In `go/internal/runtime/mvp_tool_specs.go`, add entries to the `mvpToolSpecs()` returned slice. Insert near other platform-specific tool specs, or after shell tools if no platform section exists:

```go
		{
			Name:               "windows_terminal.open",
			Description:        "Open or locate a Windows terminal session through a configured Windows-MCP computer-use provider. Available on Windows when the provider is healthy.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"shell":   map[string]interface{}{"type": "string", "enum": []string{"powershell", "cmd", "pwsh", "wsl", "default"}},
					"cwd":     map[string]interface{}{"type": "string"},
					"command": map[string]interface{}{"type": "string"},
					"title":   map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_terminal.focus",
			Description:        "Focus a known Windows terminal session through the configured Windows-MCP provider.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"session_id"},
				"properties": map[string]interface{}{
					"session_id": map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_terminal.snapshot",
			Description:        "Return terminal-focused observation data from a Windows terminal session using UI Automation snapshots, with optional screenshot/raw UI tree details.",
			RequiredPermission: PermissionReadOnly,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"session_id"},
				"properties": map[string]interface{}{
					"session_id":          map[string]interface{}{"type": "string"},
					"include_screenshot":  map[string]interface{}{"type": "boolean"},
					"include_raw_ui_tree": map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_terminal.send_text",
			Description:        "Type text into a focused Windows terminal session without pressing Enter.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"session_id", "text"},
				"properties": map[string]interface{}{
					"session_id": map[string]interface{}{"type": "string"},
					"text":       map[string]interface{}{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_terminal.send_command",
			Description:        "Type a command into a Windows terminal session, press Enter, and optionally wait for prompt/text/timeout observation.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"session_id", "command"},
				"properties": map[string]interface{}{
					"session_id": map[string]interface{}{"type": "string"},
					"command":    map[string]interface{}{"type": "string"},
					"wait": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"mode":            map[string]interface{}{"type": "string", "enum": []string{"none", "prompt", "text", "timeout"}},
							"text":            map[string]interface{}{"type": "string"},
							"timeout_seconds": map[string]interface{}{"type": "integer", "minimum": 0},
						},
						"additionalProperties": false,
					},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_terminal.shortcut",
			Description:        "Send an allowlisted terminal-scoped keyboard shortcut such as Ctrl+C or Ctrl+L to a Windows terminal session.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"session_id", "keys"},
				"properties": map[string]interface{}{
					"session_id": map[string]interface{}{"type": "string"},
					"keys":       map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:               "windows_terminal.close",
			Description:        "Close or force-kill a Windows terminal session. Force kill requires dangerous tool permission.",
			RequiredPermission: PermissionDangerFull,
			InputSchema: map[string]interface{}{
				"type":     "object",
				"required": []string{"session_id"},
				"properties": map[string]interface{}{
					"session_id": map[string]interface{}{"type": "string"},
					"force":      map[string]interface{}{"type": "boolean"},
				},
				"additionalProperties": false,
			},
		},
```

- [ ] **Step 4: Add host compatibility**

In `go/internal/runtime/host_environment.go`, update `isHostCompatibleToolNameForGOOS` default switch before `default:`:

```go
	case "windows_terminal.open", "windows_terminal.focus", "windows_terminal.snapshot", "windows_terminal.send_text", "windows_terminal.send_command", "windows_terminal.shortcut", "windows_terminal.close":
		return goos == "windows"
```

- [ ] **Step 5: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestWindowsTerminalToolsAreBuiltinSpecs|TestWindowsTerminalHostCompatibility|TestWindowsTerminalPermissionRequirements|TestAPIToolDefinitionsIncludeAllBuiltins' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add go/internal/runtime/host_environment.go go/internal/runtime/mvp_tool_specs.go go/internal/runtime/tool_registry_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: register windows terminal tool specs"
```

## Task 3: Terminal backend interface and fakeable adapter

**Files:**
- Create: `go/internal/runtime/windows_terminal_adapter.go`
- Test: `go/internal/runtime/windows_terminal_tools_test.go`

- [ ] **Step 1: Write failing backend fake tests**

Create `go/internal/runtime/windows_terminal_tools_test.go` with:

```go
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
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run TestWindowsTerminalBackendInterfaceShapes -count=1
```

Expected: FAIL with undefined `WindowsTerminalBackend` request/result types.

- [ ] **Step 3: Implement backend interface/request types**

Create `go/internal/runtime/windows_terminal_adapter.go` with:

```go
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
	SessionID          string `json:"session_id"`
	IncludeScreenshot  bool   `json:"include_screenshot,omitempty"`
	IncludeRawUITree   bool   `json:"include_raw_ui_tree,omitempty"`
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
```

- [ ] **Step 4: Run test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run TestWindowsTerminalBackendInterfaceShapes -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add go/internal/runtime/windows_terminal_adapter.go go/internal/runtime/windows_terminal_tools_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: define windows terminal backend interface"
```

## Task 4: Tool executor routing and validation

**Files:**
- Create: `go/internal/runtime/windows_terminal_tools.go`
- Modify: `go/internal/runtime/tool_executor.go`
- Test: `go/internal/runtime/windows_terminal_tools_test.go`

- [ ] **Step 1: Add failing executor routing tests**

Append to `go/internal/runtime/windows_terminal_tools_test.go`:

```go
func TestToolExecutorRoutesWindowsTerminalSendCommand(t *testing.T) {
	backend := &fakeWindowsTerminalBackend{}
	executor := NewToolExecutor("/tmp").(*toolExecutor)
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

func TestToolExecutorRejectsWindowsTerminalWithoutBackend(t *testing.T) {
	executor := NewToolExecutor("/tmp")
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
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestToolExecutorRoutesWindowsTerminalSendCommand|TestToolExecutorRejectsWindowsTerminalWithoutBackend|TestWindowsTerminalShortcutAllowlist' -count=1
```

Expected: FAIL with missing setter/routing.

- [ ] **Step 3: Add executor field and setter**

In `go/internal/runtime/tool_executor.go`, add this field to `type toolExecutor struct`:

```go
	windowsTerminalBackend     WindowsTerminalBackend
```

Add this method near other setter methods:

```go
func (t *toolExecutor) SetWindowsTerminalBackend(backend WindowsTerminalBackend) {
	if t == nil {
		return
	}
	t.windowsTerminalBackend = backend
}
```

- [ ] **Step 4: Add dispatch case**

Find the `Execute` method switch in `go/internal/runtime/tool_executor.go` using:

```bash
rg -n "func \(t \*toolExecutor\) Execute|switch.*toolName|NormalizeToolName" /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_executor.go
```

In the normalized tool-name dispatch switch, add:

```go
	case "windows_terminal.open", "windows_terminal.focus", "windows_terminal.snapshot", "windows_terminal.send_text", "windows_terminal.send_command", "windows_terminal.shortcut", "windows_terminal.close":
		return t.handleWindowsTerminalTool(ctx, normalizedName, input)
```

Use the local normalized-name variable in that method. If the variable is named differently, use the existing variable that contains `NormalizeToolName(toolName)`.

- [ ] **Step 5: Implement handler**

Create `go/internal/runtime/windows_terminal_tools.go` with:

```go
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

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
```

- [ ] **Step 6: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestToolExecutorRoutesWindowsTerminalSendCommand|TestToolExecutorRejectsWindowsTerminalWithoutBackend|TestWindowsTerminalShortcutAllowlist' -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add go/internal/runtime/tool_executor.go go/internal/runtime/windows_terminal_tools.go go/internal/runtime/windows_terminal_tools_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: route windows terminal tools through executor"
```

## Task 5: MCP-backed Windows terminal adapter

**Files:**
- Modify: `go/internal/runtime/windows_terminal_adapter.go`
- Test: `go/internal/runtime/windows_terminal_tools_test.go`
- May inspect/modify: `go/internal/mcp/stdio_manager.go`

- [ ] **Step 1: Locate existing MCP call method**

Run:

```bash
rg -n "func \(sm \*McpServerManager\).*Call|CallTool|ExecuteTool|toolIndex|RawName" /Users/dev/autobytaste/taste-code/go/internal/mcp
```

Expected: find the existing method that calls an MCP tool by routed/qualified name. Use that exact method in the implementation below. If no public call method exists, add a small public `CallTool(ctx context.Context, toolName string, arguments map[string]interface{}) (string, error)` wrapper around the existing internal call path and cover it with an MCP manager test.

- [ ] **Step 2: Add failing adapter construction/status test**

Append to `go/internal/runtime/windows_terminal_tools_test.go`:

```go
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
```

- [ ] **Step 3: Run test to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run TestMCPWindowsTerminalBackendStatusWithoutManager -count=1
```

Expected: FAIL with undefined `NewMCPWindowsTerminalBackend`.

- [ ] **Step 4: Implement MCP adapter skeleton**

In `go/internal/runtime/windows_terminal_adapter.go`, add imports for the MCP package if not already present:

```go
import mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
```

Then add:

```go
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
	// Temporary minimal status until the call-through implementation maps manager tools.
	status := WindowsComputerUseStatusFromConfig(b.config, "windows", requiredWindowsMCPTools)
	return status
}
```

Make `MCPWindowsTerminalBackend` implement all interface methods with provider-call translations. Start with conservative versions that call provider primitives in sequence:

```go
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
		_, _ = b.callMCPTool(ctx, "process", map[string]interface{}{"action": "kill", "target": req.SessionID})
		return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "force-closed Windows terminal session"}, nil
	}
	_, err := b.callMCPTool(ctx, "Shortcut", map[string]interface{}{"keys": keys})
	if err != nil {
		return WindowsTerminalToolResult{}, err
	}
	return WindowsTerminalToolResult{SessionID: req.SessionID, Summary: "closed Windows terminal session"}, nil
}

func (b *MCPWindowsTerminalBackend) ensureHealthy(ctx context.Context) error {
	status := b.Status(ctx)
	if !status.Healthy {
		if status.Error != "" {
			return fmt.Errorf(status.Error)
		}
		return fmt.Errorf("Windows terminal provider is not healthy")
	}
	return nil
}
```

Implement `callMCPTool`, `windowsTerminalLaunchCommand`, and `windowsTerminalSessionID` using the exact MCP manager method found in Step 1. If the manager public method returns structured content rather than string, marshal it to string for `provider_result`.

- [ ] **Step 5: Run adapter test and all terminal tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestMCPWindowsTerminalBackendStatusWithoutManager|TestWindowsTerminal|TestToolExecutorRoutesWindowsTerminal|TestWindowsTerminalShortcutAllowlist' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add go/internal/runtime/windows_terminal_adapter.go go/internal/runtime/windows_terminal_tools_test.go go/internal/mcp/stdio_manager.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add mcp-backed windows terminal adapter"
```

## Task 6: Permission and conversation/tool exposure checks

**Files:**
- Modify: `go/internal/runtime/conversation_test.go`
- Modify: `go/internal/runtime/permissions_test.go`
- Modify if needed: `go/internal/runtime/permission_context.go`

- [ ] **Step 1: Add failing permission tests**

Append to `go/internal/runtime/permissions_test.go`:

```go
func TestWindowsTerminalInputDeniedInReadOnlyMode(t *testing.T) {
	policy := NewPermissionPolicy(PermissionReadOnly, nil, nil, nil)
	allowed, reason := policy.Check("windows_terminal.send_command")
	if allowed {
		t.Fatal("send_command should be denied in read-only mode")
	}
	if !strings.Contains(strings.ToLower(reason), "danger") && reason == "" {
		t.Fatalf("expected denial reason mentioning escalation, got %q", reason)
	}
}

func TestWindowsTerminalSnapshotAllowedInReadOnlyMode(t *testing.T) {
	policy := NewPermissionPolicy(PermissionReadOnly, nil, nil, nil)
	allowed, reason := policy.Check("windows_terminal.snapshot")
	if !allowed {
		t.Fatalf("snapshot should be allowed in read-only mode: %s", reason)
	}
}
```

If `permissions_test.go` does not already import `strings`, add it to the import block.

- [ ] **Step 2: Add conversation tool exposure test**

In `go/internal/runtime/conversation_test.go`, append:

```go
func TestConversationFiltersWindowsTerminalToolsOnNonWindows(t *testing.T) {
	defs := []ToolDefinition{
		{Name: "read_file"},
		{Name: "windows_terminal.snapshot"},
		{Name: "windows_terminal.send_command"},
	}
	filtered := filterHostCompatibleToolDefinitionsForGOOSForTest(defs, "darwin")
	names := make(map[string]struct{}, len(filtered))
	for _, def := range filtered {
		names[def.Name] = struct{}{}
	}
	if _, ok := names["read_file"]; !ok {
		t.Fatal("read_file should remain")
	}
	if _, ok := names["windows_terminal.snapshot"]; ok {
		t.Fatal("windows_terminal.snapshot should be filtered on darwin")
	}
}
```

If no test helper exists, add this helper in `go/internal/runtime/host_environment.go` or the test file:

```go
func filterHostCompatibleToolDefinitionsForGOOSForTest(defs []ToolDefinition, goos string) []ToolDefinition {
	filtered := make([]ToolDefinition, 0, len(defs))
	for _, def := range defs {
		if isHostCompatibleToolNameForGOOS(def.Name, goos) {
			filtered = append(filtered, def)
		}
	}
	return filtered
}
```

- [ ] **Step 3: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestWindowsTerminalInputDeniedInReadOnlyMode|TestWindowsTerminalSnapshotAllowedInReadOnlyMode|TestConversationFiltersWindowsTerminalToolsOnNonWindows' -count=1
```

Expected: PASS after Task 2; if the helper is missing, add it exactly as above.

- [ ] **Step 4: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add go/internal/runtime/conversation_test.go go/internal/runtime/permissions_test.go go/internal/runtime/host_environment.go
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover windows terminal permissions and host filtering"
```

## Task 7: Runtime status API endpoint

**Files:**
- Modify exact Go API server files found in Step 1.
- Test exact API test file found in Step 1.

- [ ] **Step 1: Locate API routes and tests**

Run:

```bash
rg -n "fetchSettings|settings|tailnet|mcp|status|ServeMux|http\.NewServeMux|router|GET /api|POST /api" /Users/dev/autobytaste/taste-code/go/internal /Users/dev/autobytaste/taste-code/go/cmd
```

Expected: route registration file and API tests. Record the exact paths in this task before editing.

- [ ] **Step 2: Write failing API test**

In the located API test file, add a test shaped like this, adapting only server construction names to existing patterns:

```go
func TestWindowsComputerUseStatusEndpoint(t *testing.T) {
	server := newTestRuntimeServer(t)
	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/windows-computer-use/status", nil)
	server.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("status code = %d body=%s", resp.Code, resp.Body.String())
	}
	var body WindowsComputerUseStatus
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Backend == "" {
		t.Fatalf("expected backend in response: %#v", body)
	}
}
```

If the API package cannot import runtime's unqualified type due to package boundaries, use the fully qualified import alias or define a local response struct with fields `Backend`, `Phase`, and `Healthy`.

- [ ] **Step 3: Run API test to verify failure**

Run the package-specific command from the located test file, for example:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/server -run TestWindowsComputerUseStatusEndpoint -count=1
```

Expected: FAIL with 404 or missing route. Replace `./internal/server` with the actual package path found in Step 1.

- [ ] **Step 4: Add route handler**

In the located route file, register:

```go
mux.HandleFunc("/api/windows-computer-use/status", s.handleWindowsComputerUseStatus)
```

Add handler, adapting receiver name to existing server type:

```go
func (s *Server) handleWindowsComputerUseStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	status := runtime.WindowsComputerUseStatusFromConfig(runtime.NormalizeWindowsComputerUseProviderConfig(runtime.WindowsComputerUseProviderConfig{Enabled: true}), runtime.GOOS, nil)
	writeJSON(w, status)
}
```

Use the repository's existing JSON writer helper and import aliases. If `runtime.GOOS` conflicts with package name `runtime`, import Go runtime as `goruntime "runtime"` and TasteCode runtime as `runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"`:

```go
status := runtimepkg.WindowsComputerUseStatusFromConfig(runtimepkg.NormalizeWindowsComputerUseProviderConfig(runtimepkg.WindowsComputerUseProviderConfig{Enabled: true}), goruntime.GOOS, nil)
```

- [ ] **Step 5: Run API test**

Run the package-specific test command from Step 3.

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add go/internal/gateway/server.go go/internal/gateway/server_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: expose windows computer-use status api"
```

If route implementation lands in a more specific gateway helper file after refactoring, include that concrete helper file in the same `git add` command before committing.

## Task 8: Flutter API model and status card

**Files:**
- Modify API/model file found by search.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart` or `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_workspace.dart`
- Add/modify tests if Flutter test directory exists.

- [ ] **Step 1: Locate Flutter API class and tests**

Run:

```bash
rg -n "class .*Api|fetchTailnetStatus|fetchSettings|RuntimeSettings|http\.get|Dio|Client" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test
```

Expected: API client file and any model tests.

- [ ] **Step 2: Add model code**

In the located API/model file, add:

```dart
class WindowsComputerUseStatus {
  const WindowsComputerUseStatus({
    required this.configured,
    required this.healthy,
    required this.phase,
    required this.hostOS,
    required this.backend,
    required this.transport,
    this.providerId = '',
    this.endpoint = '',
    this.availableTools = const [],
    this.missingTools = const [],
    this.securityWarning = '',
    this.error = '',
  });

  final bool configured;
  final bool healthy;
  final String phase;
  final String hostOS;
  final String providerId;
  final String backend;
  final String transport;
  final String endpoint;
  final List<String> availableTools;
  final List<String> missingTools;
  final String securityWarning;
  final String error;

  factory WindowsComputerUseStatus.fromJson(Map<String, dynamic> json) {
    List<String> strings(String key) => (json[key] as List? ?? const [])
        .map((value) => value.toString())
        .toList(growable: false);
    return WindowsComputerUseStatus(
      configured: json['configured'] == true,
      healthy: json['healthy'] == true,
      phase: json['phase']?.toString() ?? '',
      hostOS: json['hostOS']?.toString() ?? '',
      providerId: json['providerId']?.toString() ?? '',
      backend: json['backend']?.toString() ?? '',
      transport: json['transport']?.toString() ?? '',
      endpoint: json['endpoint']?.toString() ?? '',
      availableTools: strings('availableTools'),
      missingTools: strings('missingTools'),
      securityWarning: json['securityWarning']?.toString() ?? '',
      error: json['error']?.toString() ?? '',
    );
  }
}
```

Add API method to the existing API client class:

```dart
Future<WindowsComputerUseStatus> fetchWindowsComputerUseStatus() async {
  final json = await _getJson('/api/windows-computer-use/status');
  return WindowsComputerUseStatus.fromJson(json as Map<String, dynamic>);
}
```

If the API client does not use `_getJson`, adapt to its existing helper while keeping the endpoint path exact.

- [ ] **Step 3: Add settings wrapper**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`, add near other `_fetch...Status` methods:

```dart
  Future<WindowsComputerUseStatus> _fetchWindowsComputerUseStatus() {
    return _api.fetchWindowsComputerUseStatus();
  }
```

- [ ] **Step 4: Add status card widget**

In the most appropriate existing settings/provider page file from Step 1, add a compact card:

```dart
class _WindowsComputerUseStatusCard extends StatelessWidget {
  const _WindowsComputerUseStatusCard({required this.status, required this.onRefresh});

  final WindowsComputerUseStatus status;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final color = status.healthy ? Colors.green : Colors.orange;
    final subtitle = status.securityWarning.isNotEmpty
        ? status.securityWarning
        : status.error.isNotEmpty
            ? status.error
            : 'Backend: ${status.backend} • Transport: ${status.transport} • Phase: ${status.phase}';
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(status.healthy ? Icons.check_circle : Icons.warning_amber_rounded, color: color),
                const SizedBox(width: 8),
                const Text('Windows terminal computer-use', style: TextStyle(fontWeight: FontWeight.w700)),
                const Spacer(),
                TextButton.icon(onPressed: onRefresh, icon: const Icon(Icons.refresh), label: const Text('Refresh')),
              ],
            ),
            const SizedBox(height: 8),
            Text(subtitle),
            if (status.missingTools.isNotEmpty) ...[
              const SizedBox(height: 8),
              Text('Missing tools: ${status.missingTools.join(', ')}'),
            ],
            const SizedBox(height: 8),
            const SelectableText('Quick start: uvx windows-mcp serve'),
          ],
        ),
      ),
    );
  }
}
```

Wire it into the provider/settings page with a `FutureBuilder<WindowsComputerUseStatus>` using `_fetchWindowsComputerUseStatus` or a callback passed from `_buildProviderManagerPage`.

- [ ] **Step 5: Run Flutter analyze**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
```

Expected: no new analyzer errors. If Flutter SDK is unavailable in the environment, record the missing executable in the commit message body and run Dart formatting on edited files when `dart` is available.

- [ ] **Step 6: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_workspace.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: show windows computer-use provider status"
```

If the card is implemented in a more specific extracted component file, include that concrete component file in the same `git add` command before committing.

## Task 9: End-to-end regression tests and documentation update

**Files:**
- Modify: `docs/AutoByTaste/specs/2026-06-02-windows-terminal-computer-use-provider-design.md` if implementation notes are needed.
- Modify/add tests touched by earlier tasks.

- [ ] **Step 1: Run Go runtime tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime ./internal/mcp -count=1
```

Expected: PASS.

- [ ] **Step 2: Run broader Go tests for touched API package**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./... -count=1
```

Expected: PASS. If long-running external integration tests fail for unrelated environment reasons, capture exact failing package/test and rerun the directly touched packages successfully.

- [ ] **Step 3: Run Flutter checks**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
```

Expected: PASS or no Flutter SDK available. Do not ignore analyzer errors in edited files.

- [ ] **Step 4: Verify tool specs are filtered on this macOS host**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestWindowsTerminalHostCompatibility|TestWindowsTerminalToolsAreBuiltinSpecs|TestAPIToolDefinitionsIncludeAllBuiltins' -count=1
```

Expected: PASS.

- [ ] **Step 5: Add implementation note to spec if behavior differs**

If the final implementation defers any item that the design implied was v1, append this section to `docs/AutoByTaste/specs/2026-06-02-windows-terminal-computer-use-provider-design.md`:

```markdown
## Implementation note

The initial implementation exposes terminal-first Windows-MCP provider status and `windows_terminal.*` wrappers. Raw `windows_desktop.*` proxy tools remain intentionally deferred until a separate permission UX is implemented.
```

If no behavior differs, do not edit the spec.

- [ ] **Step 6: Commit final verification/doc updates**

If files changed:

```bash
git -C /Users/dev/autobytaste/taste-code add docs/AutoByTaste/specs/2026-06-02-windows-terminal-computer-use-provider-design.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: note windows terminal provider implementation scope"
```

If no files changed, do not create an empty commit.

## Self-review checklist

- Spec coverage:
  - Provider configuration/status: Task 1 and Task 7.
  - Windows host/provider detection: Task 1, Task 2, Task 6.
  - MCP bridge/tool wrappers: Task 3, Task 4, Task 5.
  - Permissions/safety: Task 2, Task 4 shortcut allowlist, Task 6.
  - UI setup/status: Task 8.
  - Tests: every task includes targeted tests; Task 9 runs regression checks.
- Concrete-path scan:
  - Commit commands name concrete files discovered during planning.
  - Steps that ask implementers to locate route/component insertion points include exact search commands and concrete fallback files.
  - No implementation step says to add generic validation without code.
- Type consistency:
  - Go provider types: `WindowsComputerUseProviderConfig`, `WindowsComputerUseStatus`.
  - Go backend types: `WindowsTerminalOpenRequest`, `WindowsTerminalSessionRequest`, `WindowsTerminalSnapshotRequest`, `WindowsTerminalSendTextRequest`, `WindowsTerminalSendCommandRequest`, `WindowsTerminalShortcutRequest`, `WindowsTerminalCloseRequest`, `WindowsTerminalToolResult`.
  - Flutter model: `WindowsComputerUseStatus` mirrors Go JSON names.
