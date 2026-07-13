// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"context"
	"encoding/json"
	"testing"
)

// TestNewMcpBridge verifies the behavior covered by new mcp bridge.
func TestNewMcpBridge(t *testing.T) {
	bridge := NewMcpBridge()
	if bridge == nil {
		t.Fatal("bridge should not be nil")
	}
	if len(bridge.servers) != 0 || len(bridge.tools) != 0 {
		t.Error("new bridge should have empty maps")
	}
}

// TestRegisterAndGetServer verifies the behavior covered by register and get server.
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

// TestUnregister verifies the behavior covered by unregister.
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

// TestFindServerForTool verifies the behavior covered by find server for tool.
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

// TestGetAllServers verifies the behavior covered by get all servers.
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

// TestIsStale verifies the behavior covered by is stale.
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

// TestToolCount verifies the behavior covered by tool count.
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

// TestStatusReport verifies the behavior covered by status report.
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

// TestMcpToolName verifies the behavior covered by mcp tool name.
func TestMcpToolName(t *testing.T) {
	name := McpToolName("github", "search")
	if name != "github::search" {
		t.Errorf("unexpected qualified name: %q", name)
	}
}

// TestParseMcpToolName verifies the behavior covered by parse mcp tool name.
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

// TestConnectionStatus_String verifies the behavior covered by connection status string.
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

// TestRegister_UpdatesExisting verifies the behavior covered by register updates existing.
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

// TestMcpResourceInfo verifies the behavior covered by mcp resource info.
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

// TestMcpToolInfo verifies the behavior covered by mcp tool info.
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

// TestMcpServerState verifies the behavior covered by mcp server state.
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

// --- McpToolRegistry parity tests ---

func TestRegisterAndRetrieveServer(t *testing.T) {
	bridge := NewMcpBridge()
	state := &McpServerState{
		ServerName: "test-server",
		Status:     StatusConnected,
		Tools:      []McpToolInfo{{Name: "greet", Description: "Greet someone"}},
		Resources:  []McpResourceInfo{{URI: "res://data", Name: "Data", MIMEType: "application/json"}},
		ServerInfo: "TestServer v1.0",
	}
	bridge.Register(state)

	got, ok := bridge.GetServer("test-server")
	if !ok {
		t.Fatal("server should exist")
	}
	if got.Status != StatusConnected {
		t.Errorf("status should be connected, got %v", got.Status)
	}
	if len(got.Tools) != 1 {
		t.Errorf("expected 1 tool, got %d", len(got.Tools))
	}
	if len(got.Resources) != 1 {
		t.Errorf("expected 1 resource, got %d", len(got.Resources))
	}
}

// TestListResourcesFromConnectedServer verifies the behavior covered by list resources from
// connected server.
func TestListResourcesFromConnectedServer(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName: "srv",
		Status:     StatusConnected,
		Resources:  []McpResourceInfo{{URI: "res://alpha", Name: "Alpha"}},
	})

	resources, err := bridge.ListResources("srv")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resources) != 1 {
		t.Errorf("expected 1 resource, got %d", len(resources))
	}
	if resources[0].URI != "res://alpha" {
		t.Errorf("unexpected URI: %s", resources[0].URI)
	}
}

// TestListResourcesRejectsDisconnectedServer verifies the behavior covered by list resources
// rejects disconnected server.
func TestListResourcesRejectsDisconnectedServer(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName: "srv",
		Status:     StatusDisconnected,
	})

	_, err := bridge.ListResources("srv")
	if err == nil {
		t.Error("should fail for disconnected server")
	}
}

// TestReadResource verifies the behavior covered by read resource.
func TestReadResource(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName: "srv",
		Status:     StatusConnected,
		Resources: []McpResourceInfo{
			{URI: "res://data", Name: "Data", Description: "Test data", MIMEType: "text/plain"},
		},
	})

	res, err := bridge.ReadResource("srv", "res://data")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Name != "Data" {
		t.Errorf("unexpected name: %s", res.Name)
	}

	_, err = bridge.ReadResource("srv", "res://missing")
	if err == nil {
		t.Error("should fail for missing resource")
	}
}

// TestReadResourceRejectsDisconnectedServer verifies the behavior covered by read resource
// rejects disconnected server.
func TestReadResourceRejectsDisconnectedServer(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName: "srv",
		Status:     StatusAuthRequired,
		Resources:  []McpResourceInfo{{URI: "res://data", Name: "Data"}},
	})

	_, err := bridge.ReadResource("srv", "res://data")
	if err == nil {
		t.Error("should fail for non-connected server")
	}
}

// TestListToolsFromConnectedServer verifies the behavior covered by list tools from connected server.
func TestListToolsFromConnectedServer(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName: "srv",
		Status:     StatusConnected,
		Tools: []McpToolInfo{
			{Name: "inspect", Description: "Inspect data", InputSchema: map[string]interface{}{"type": "object"}},
		},
	})

	tools, err := bridge.ListTools("srv")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tools) != 1 {
		t.Errorf("expected 1 tool, got %d", len(tools))
	}
	if tools[0].Name != "inspect" {
		t.Errorf("unexpected tool name: %s", tools[0].Name)
	}
}

// TestListToolsRejectsDisconnectedServer verifies the behavior covered by list tools rejects
// disconnected server.
func TestListToolsRejectsDisconnectedServer(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName: "srv",
		Status:     StatusAuthRequired,
	})

	_, err := bridge.ListTools("srv")
	if err == nil {
		t.Error("should fail for non-connected server")
	}
	if err.Error() != "server 'srv' is not connected (status: auth_required)" {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestListToolsRejectsMissingServer verifies the behavior covered by list tools rejects
// missing server.
func TestListToolsRejectsMissingServer(t *testing.T) {
	bridge := NewMcpBridge()

	_, err := bridge.ListTools("missing")
	if err == nil {
		t.Error("should fail for missing server")
	}
	if err.Error() != "server 'missing' not found" {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestGetServerReturnsNoneForMissing verifies the behavior covered by get server returns none
// for missing.
func TestGetServerReturnsNoneForMissing(t *testing.T) {
	bridge := NewMcpBridge()

	_, ok := bridge.GetServer("missing")
	if ok {
		t.Error("should return false for missing server")
	}
}

// TestSetAuthStatusAndDisconnect verifies the behavior covered by set auth status and disconnect.
func TestSetAuthStatusAndDisconnect(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName: "srv",
		Status:     StatusAuthRequired,
	})

	err := bridge.SetAuthStatus("srv", StatusConnected)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, ok := bridge.GetServer("srv")
	if !ok {
		t.Fatal("server should exist")
	}
	if got.Status != StatusConnected {
		t.Errorf("status should be connected, got %v", got.Status)
	}

	removed := bridge.Disconnect("srv")
	if removed == nil {
		t.Error("disconnect should return the removed state")
	}
	if !bridge.IsEmpty() {
		t.Error("bridge should be empty after disconnect")
	}
}

// TestRejectsOperationsOnMissingServer verifies the behavior covered by rejects operations on
// missing server.
func TestRejectsOperationsOnMissingServer(t *testing.T) {
	bridge := NewMcpBridge()

	if _, err := bridge.ListResources("missing"); err == nil {
		t.Error("list_resources should fail for missing server")
	}
	if _, err := bridge.ReadResource("missing", "uri"); err == nil {
		t.Error("read_resource should fail for missing server")
	}
	if _, err := bridge.ListTools("missing"); err == nil {
		t.Error("list_tools should fail for missing server")
	}
	if err := bridge.SetAuthStatus("missing", StatusConnected); err == nil {
		t.Error("set_auth_status should fail for missing server")
	}
}

// TestUpsertOverwritesExistingServer verifies the behavior covered by upsert overwrites
// existing server.
func TestUpsertOverwritesExistingServer(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName: "srv",
		Status:     StatusConnecting,
	})

	bridge.Register(&McpServerState{
		ServerName: "srv",
		Status:     StatusConnected,
		Tools:      []McpToolInfo{{Name: "inspect"}},
		ServerInfo: "Inspector",
	})

	got, ok := bridge.GetServer("srv")
	if !ok {
		t.Fatal("server should exist")
	}
	if got.Status != StatusConnected {
		t.Errorf("status should be connected, got %v", got.Status)
	}
	if len(got.Tools) != 1 {
		t.Errorf("expected 1 tool, got %d", len(got.Tools))
	}
	if got.ServerInfo != "Inspector" {
		t.Errorf("server info should be Inspector, got %q", got.ServerInfo)
	}
}

// TestDisconnectMissingReturnsNone verifies the behavior covered by disconnect missing returns none.
func TestDisconnectMissingReturnsNone(t *testing.T) {
	bridge := NewMcpBridge()

	removed := bridge.Disconnect("missing")
	if removed != nil {
		t.Error("disconnect missing should return nil")
	}
}

// TestLenAndIsEmptyTransitions verifies the behavior covered by len and is empty transitions.
func TestLenAndIsEmptyTransitions(t *testing.T) {
	bridge := NewMcpBridge()

	bridge.Register(&McpServerState{ServerName: "alpha", Status: StatusConnected})
	bridge.Register(&McpServerState{ServerName: "beta", Status: StatusConnected})

	if bridge.Len() != 2 {
		t.Errorf("expected 2 servers, got %d", bridge.Len())
	}

	bridge.Disconnect("alpha")
	if bridge.Len() != 1 {
		t.Errorf("expected 1 server after removing alpha, got %d", bridge.Len())
	}

	bridge.Disconnect("beta")
	if bridge.Len() != 0 {
		t.Errorf("expected 0 servers after removing beta, got %d", bridge.Len())
	}
	if !bridge.IsEmpty() {
		t.Error("bridge should be empty")
	}
}

// TestEvictStaleRemovesDisconnectedServersBeyondTTL verifies the behavior covered by evict
// stale removes disconnected servers beyond ttl.
func TestEvictStaleRemovesDisconnectedServersBeyondTTL(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName:   "disconnected-srv",
		Status:       StatusDisconnected,
		RegisteredAt: mcpNowUnix() - 100,
	})
	bridge.Register(&McpServerState{
		ServerName:   "connected-srv",
		Status:       StatusConnected,
		RegisteredAt: mcpNowUnix(),
	})

	// 0-second TTL should evict disconnected server immediately
	evicted := bridge.EvictStale(0)
	if evicted != 1 {
		t.Errorf("expected 1 evicted, got %d", evicted)
	}
	if bridge.Len() != 1 {
		t.Errorf("expected 1 server remaining, got %d", bridge.Len())
	}
	if _, ok := bridge.GetServer("disconnected-srv"); ok {
		t.Error("disconnected server should be evicted")
	}
	if _, ok := bridge.GetServer("connected-srv"); !ok {
		t.Error("connected server should remain")
	}
}

// TestEvictStalePreservesConnectedAndConnecting verifies the behavior covered by evict stale
// preserves connected and connecting.
func TestEvictStalePreservesConnectedAndConnecting(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{ServerName: "connected", Status: StatusConnected, RegisteredAt: mcpNowUnix()})
	bridge.Register(&McpServerState{ServerName: "connecting", Status: StatusConnecting, RegisteredAt: mcpNowUnix()})

	// 0-second TTL should NOT evict connected or connecting servers
	evicted := bridge.EvictStale(0)
	if evicted != 0 {
		t.Errorf("expected 0 evicted, got %d", evicted)
	}
	if bridge.Len() != 2 {
		t.Errorf("expected 2 servers, got %d", bridge.Len())
	}
}

// TestEvictStaleDefaultUses30minTTL verifies the behavior covered by evict stale default uses
// 30 min ttl.
func TestEvictStaleDefaultUses30minTTL(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName:   "disconnected",
		Status:       StatusDisconnected,
		RegisteredAt: mcpNowUnix(), // freshly registered
	})

	// Freshly registered server should NOT be evicted with default 1800s TTL
	evicted := bridge.EvictStaleDefault()
	if evicted != 0 {
		t.Errorf("expected 0 evicted with default TTL, got %d", evicted)
	}
}

// TestServerStateHasRegisteredAt verifies the behavior covered by server state has registered at.
func TestServerStateHasRegisteredAt(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{ServerName: "srv", Status: StatusConnected})
	got, ok := bridge.GetServer("srv")
	if !ok {
		t.Fatal("server should exist")
	}
	if got.RegisteredAt <= 0 {
		t.Error("registered_at should be non-zero")
	}
}

// TestListResourcesRejectsMissingServer verifies the behavior covered by list resources
// rejects missing server.
func TestListResourcesRejectsMissingServer(t *testing.T) {
	bridge := NewMcpBridge()
	_, err := bridge.ListResources("missing")
	if err == nil {
		t.Error("should fail for missing server")
	}
}

// TestReadResourceRejectsMissingServer verifies the behavior covered by read resource rejects
// missing server.
func TestReadResourceRejectsMissingServer(t *testing.T) {
	bridge := NewMcpBridge()
	_, err := bridge.ReadResource("missing", "uri")
	if err == nil {
		t.Error("should fail for missing server")
	}
}

// TestConnectionStatusDisplayAllVariants verifies the behavior covered by connection status
// display all variants.
func TestConnectionStatusDisplayAllVariants(t *testing.T) {
	tests := []struct {
		status McpConnectionStatus
		want   string
	}{
		{StatusDisconnected, "disconnected"},
		{StatusConnecting, "connecting"},
		{StatusConnected, "connected"},
		{StatusAuthRequired, "auth_required"},
		{StatusError, "error"},
	}

	for _, tt := range tests {
		if tt.status.String() != tt.want {
			t.Errorf("McpConnectionStatus(%d).String() = %q, want %q", tt.status, tt.status.String(), tt.want)
		}
	}
}

// TestListServersReturnsAllRegistered verifies the behavior covered by list servers returns
// all registered.
func TestListServersReturnsAllRegistered(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{ServerName: "alpha", Status: StatusConnected})
	bridge.Register(&McpServerState{ServerName: "beta", Status: StatusConnecting})

	servers := bridge.GetAllServers()
	if len(servers) != 2 {
		t.Errorf("expected 2 servers, got %d", len(servers))
	}

	names := make(map[string]bool)
	for _, s := range servers {
		names[s.ServerName] = true
	}
	if !names["alpha"] || !names["beta"] {
		t.Error("missing expected server names")
	}
}

// --- McpToolBridge additional tests ---

func TestMcpToolBridge_CallToolServerNotFound(t *testing.T) {
	bridge := NewMcpBridge()
	manager := NewServerManager(nil)
	tb := NewMcpToolBridge(bridge, manager)

	_, err := tb.CallTool(context.Background(), "missing", "tool", nil)
	if err == nil {
		t.Error("should fail for missing server")
	}
}

// TestMcpToolBridge_CallToolServerNotConnected verifies the behavior covered by mcp tool
// bridge call tool server not connected.
func TestMcpToolBridge_CallToolServerNotConnected(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName: "srv",
		Status:     StatusDisconnected,
		Tools:      []McpToolInfo{{Name: "tool1"}},
	})
	manager := NewServerManager(nil)
	tb := NewMcpToolBridge(bridge, manager)

	_, err := tb.CallTool(context.Background(), "srv", "tool1", nil)
	if err == nil {
		t.Error("should fail for disconnected server")
	}
}

// TestMcpToolBridge_CallToolToolNotFound verifies the behavior covered by mcp tool bridge call
// tool tool not found.
func TestMcpToolBridge_CallToolToolNotFound(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{
		ServerName: "srv",
		Status:     StatusConnected,
		Tools:      []McpToolInfo{{Name: "tool1"}},
	})
	manager := NewServerManager(nil)
	tb := NewMcpToolBridge(bridge, manager)

	_, err := tb.CallTool(context.Background(), "srv", "missing", nil)
	if err == nil {
		t.Error("should fail for missing tool")
	}
}

// TestMcpToolBridge_ServerCount verifies the behavior covered by mcp tool bridge server count.
func TestMcpToolBridge_ServerCount(t *testing.T) {
	bridge := NewMcpBridge()
	bridge.Register(&McpServerState{ServerName: "srv1", Status: StatusConnected})
	bridge.Register(&McpServerState{ServerName: "srv2", Status: StatusConnected})
	manager := NewServerManager(nil)
	tb := NewMcpToolBridge(bridge, manager)

	if tb.ServerCount() != 2 {
		t.Errorf("expected 2 servers, got %d", tb.ServerCount())
	}
	if tb.IsEmpty() {
		t.Error("should not be empty")
	}
}

// TestMcpToolBridge_IsEmpty verifies the behavior covered by mcp tool bridge is empty.
func TestMcpToolBridge_IsEmpty(t *testing.T) {
	bridge := NewMcpBridge()
	manager := NewServerManager(nil)
	tb := NewMcpToolBridge(bridge, manager)

	if !tb.IsEmpty() {
		t.Error("new bridge should be empty")
	}
	if tb.ServerCount() != 0 {
		t.Errorf("expected 0 servers, got %d", tb.ServerCount())
	}
}
