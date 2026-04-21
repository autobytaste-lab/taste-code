package mcp

import (
	"encoding/json"
	"testing"
)

func TestNewMcpBridge(t *testing.T) {
	bridge := NewMcpBridge()
	if bridge == nil {
		t.Fatal("bridge should not be nil")
	}
	if len(bridge.servers) != 0 || len(bridge.tools) != 0 {
		t.Error("new bridge should have empty maps")
	}
}

func TestRegisterAndGetServer(t *testing.T) {
	bridge := NewMcpBridge()
	state := &McpServerState{
		ServerName: "test-server",
		Status:     StatusConnected,
		Tools:      []McpToolInfo{{Name: "tool1"}},
	}

	bridge.Register(state)

	got, ok := bridge.GetServer("test-server")
	if !ok {
		t.Fatal("server should be found")
	}
	if got.ServerName != "test-server" || got.Status != StatusConnected {
		t.Errorf("unexpected server state: %+v", got)
	}
}

func TestUnregister(t *testing.T) {
	bridge := NewMcpBridge()
	state := &McpServerState{
		ServerName: "test-server",
		Status:     StatusConnected,
		Tools:      []McpToolInfo{{Name: "tool1"}},
	}
	bridge.Register(state)

	bridge.Unregister("test-server")

	if _, ok := bridge.GetServer("test-server"); ok {
		t.Error("server should be removed after unregister")
	}
}

func TestFindServerForTool(t *testing.T) {
	bridge := NewMcpBridge()
	state := &McpServerState{
		ServerName: "github",
		Status:     StatusConnected,
		Tools:      []McpToolInfo{{Name: "search"}, {Name: "create_issue"}},
	}
	bridge.Register(state)

	server, ok := bridge.FindServerForTool("github::search")
	if !ok || server != "github" {
		t.Errorf("expected to find github for tool github::search, got %s, %v", server, ok)
	}

	_, ok = bridge.FindServerForTool("unknown::tool")
	if ok {
		t.Error("should not find unknown tool")
	}
}

func TestGetAllServers(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{ServerName: "server1", Status: StatusConnected})
	bridge.Register(&McpServerState{ServerName: "server2", Status: StatusDisconnected})

	servers := bridge.GetAllServers()
	if len(servers) != 2 {
		t.Errorf("expected 2 servers, got %d", len(servers))
	}

	names := make(map[string]bool)
	for _, s := range servers {
		names[s.ServerName] = true
	}
	if !names["server1"] || !names["server2"] {
		t.Error("missing expected server names")
	}
}

func TestIsStale(t *testing.T) {
	bridge := NewMcpBridge()

	// Non-existent server should be stale
	if !bridge.IsStale("nonexistent", 300) {
		t.Error("non-existent server should be stale")
	}

	// Register a fresh server with a recent timestamp
	state := &McpServerState{
		ServerName:   "fresh-server",
		Status:       StatusConnected,
		RegisteredAt: mcpNowUnix(),
	}
	bridge.Register(state)

	if bridge.IsStale("fresh-server", 3600) {
		t.Error("fresh server should not be stale with long TTL")
	}

	// Simulate an older registration time to test staleness detection
	state2 := &McpServerState{
		ServerName:   "old-server",
		Status:       StatusConnected,
		RegisteredAt: mcpNowUnix() - 2, // registered 2 seconds ago
	}
	bridge.Register(state2)

	if !bridge.IsStale("old-server", 1) {
		t.Error("server should be stale with very short TTL (1s)")
	}
}

func TestToolCount(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName: "srv1",
		Status:     StatusConnected,
		Tools:      []McpToolInfo{{Name: "t1"}, {Name: "t2"}},
	})
	bridge.Register(&McpServerState{
		ServerName: "srv2",
		Status:     StatusConnected,
		Tools:      []McpToolInfo{{Name: "t3"}},
	})

	if bridge.ToolCount() != 3 {
		t.Errorf("expected 3 tools total, got %d", bridge.ToolCount())
	}
}

func TestStatusReport(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName: "test-server",
		Status:     StatusConnected,
		Tools:      []McpToolInfo{{Name: "tool1"}},
	})

	report, err := bridge.StatusReport()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(report, &parsed); err != nil {
		t.Fatalf("failed to parse report JSON: %v", err)
	}

	srv, ok := parsed["test-server"]
	if !ok {
		t.Fatal("report should contain test-server")
	}
	srvMap := srv.(map[string]interface{})
	if srvMap["status"] != "connected" {
		t.Errorf("unexpected status: %v", srvMap["status"])
	}
	if srvMap["toolCount"].(float64) != 1 {
		t.Errorf("expected toolCount 1, got %v", srvMap["toolCount"])
	}
}

func TestMcpToolName(t *testing.T) {
	name := McpToolName("github", "search")
	if name != "github::search" {
		t.Errorf("unexpected qualified name: %q", name)
	}
}

func TestParseMcpToolName(t *testing.T) {
	server, tool, ok := ParseMcpToolName("github::search")
	if !ok || server != "github" || tool != "search" {
		t.Errorf("unexpected parse result: %s, %s, %v", server, tool, ok)
	}

	_, _, ok = ParseMcpToolName("no-colons-here")
	if ok {
		t.Error("should fail to parse name without :: separator")
	}

	_, _, ok = ParseMcpToolName("")
	if ok {
		t.Error("should fail to parse empty string")
	}
}

func TestConnectionStatus_String(t *testing.T) {
	tests := []struct {
		status McpConnectionStatus
		want   string
	}{
		{StatusDisconnected, "disconnected"},
		{StatusConnecting, "connecting"},
		{StatusConnected, "connected"},
		{StatusAuthRequired, "auth_required"},
		{StatusError, "error"},
		{McpConnectionStatus(99), "unknown"},
	}

	for _, tt := range tests {
		if tt.status.String() != tt.want {
			t.Errorf("McpConnectionStatus(%d).String() = %q, want %q", tt.status, tt.status.String(), tt.want)
		}
	}
}

func TestRegister_UpdatesExisting(t *testing.T) {
	bridge := NewMcpBridge()
	state1 := &McpServerState{
		ServerName: "test-server",
		Status:     StatusConnected,
		Tools:      []McpToolInfo{{Name: "tool1"}},
	}
	bridge.Register(state1)

	state2 := &McpServerState{
		ServerName: "test-server",
		Status:     StatusError,
		Tools:      []McpToolInfo{{Name: "tool2"}},
	}
	bridge.Register(state2)

	got, ok := bridge.GetServer("test-server")
	if !ok {
		t.Fatal("server should still exist after update")
	}
	if got.Status != StatusError {
		t.Errorf("status should be updated to error, got %v", got.Status)
	}

	// Old tool should be removed, new tool added
	server, ok := bridge.FindServerForTool("test-server::tool1")
	if ok || server == "test-server" {
		t.Error("old tool should be removed after update")
	}

	server, ok = bridge.FindServerForTool("test-server::tool2")
	if !ok || server != "test-server" {
		t.Error("new tool should replace old one")
	}
}

func TestMcpResourceInfo(t *testing.T) {
	res := McpResourceInfo{
		URI:         "file:///test.txt",
		Name:        "Test File",
		Description: "A test resource",
		MIMEType:    "text/plain",
	}

	if res.URI != "file:///test.txt" || res.MIMEType != "text/plain" {
		t.Error("resource info fields not set correctly")
	}
}

func TestMcpToolInfo(t *testing.T) {
	tool := McpToolInfo{
		Name:        "search",
		Description: "Search files",
		InputSchema: map[string]interface{}{"type": "object"},
	}

	if tool.Name != "search" || len(tool.InputSchema) != 1 {
		t.Error("tool info fields not set correctly")
	}
}

func TestMcpServerState(t *testing.T) {
	state := &McpServerState{
		ServerName:   "test",
		Status:       StatusConnected,
		RegisteredAt: 1234567890,
	}

	if state.ServerName != "test" || state.RegisteredAt != 1234567890 {
		t.Error("server state fields not set correctly")
	}
}
