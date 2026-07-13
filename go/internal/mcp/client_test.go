// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"context"
	"encoding/json"
	"testing"
)

// TestState_String verifies the behavior covered by state string.
func TestState_String(t *testing.T) {
	tests := []struct {
		state State
		want  string
	}{
		{StateNew, "new"},
		{StateStarting, "starting"},
		{StateRunning, "running"},
		{StateStopping, "stopping"},
		{StateStopped, "stopped"},
		{StateDegraded, "degraded"},
		{State(99), "unknown(99)"},
	}

	for _, tt := range tests {
		if tt.state.String() != tt.want {
			t.Errorf("State(%d).String() = %q, want %q", tt.state, tt.state.String(), tt.want)
		}
	}
}

// TestServerConfig_Struct verifies the behavior covered by server config struct.
func TestServerConfig_Struct(t *testing.T) {
	cfg := ServerConfig{
		Name:    "test-server",
		Command: "/usr/bin/test",
		Args:    []string{"--flag"},
		Env:     map[string]string{"KEY": "value"},
	}

	if cfg.Name != "test-server" || len(cfg.Args) != 1 {
		t.Error("server config fields not set correctly")
	}
}

// TestMessage_Struct verifies the behavior covered by message struct.
func TestMessage_Struct(t *testing.T) {
	id := 1
	msg := Message{
		JSONRPC: "2.0",
		ID:      &id,
		Method:  "tools/call",
		Result:  map[string]interface{}{"content": []interface{}{"text"}},
	}

	if msg.JSONRPC != "2.0" || *msg.ID != 1 {
		t.Error("message fields not set correctly")
	}
}

// TestMessage_WithError verifies the behavior covered by message with error.
func TestMessage_WithError(t *testing.T) {
	id := 2
	msg := Message{
		JSONRPC: "2.0",
		ID:      &id,
		Error: &struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}{Code: -32601, Message: "Method not found"},
	}

	if msg.Error == nil || msg.Error.Code != -32601 {
		t.Error("error message fields not set correctly")
	}
}

// TestClient_New verifies the behavior covered by client new.
func TestClient_New(t *testing.T) {
	cfg := ServerConfig{Name: "test", Command: "/bin/test"}
	client := NewClient(cfg)

	if client == nil {
		t.Fatal("client should not be nil")
	}
	if client.config.Name != "test" {
		t.Errorf("unexpected config name: %s", client.config.Name)
	}
	if client.state != StateNew {
		t.Errorf("initial state should be new, got %v", client.state)
	}
}

// TestClient_Name verifies the behavior covered by client name.
func TestClient_Name(t *testing.T) {
	cfg := ServerConfig{Name: "my-server"}
	client := NewClient(cfg)

	if client.Name() != "my-server" {
		t.Errorf("expected name 'my-server', got %q", client.Name())
	}
}

// TestClient_State verifies the behavior covered by client state.
func TestClient_State(t *testing.T) {
	cfg := ServerConfig{Name: "test"}
	client := NewClient(cfg)

	if client.State() != StateNew {
		t.Error("initial state should be new")
	}
}

// TestClient_IsRunning verifies the behavior covered by client is running.
func TestClient_IsRunning(t *testing.T) {
	cfg := ServerConfig{Name: "test"}
	client := NewClient(cfg)

	if client.IsRunning() {
		t.Error("new client should not be running")
	}
}

// TestNextID verifies the behavior covered by next id.
func TestNextID(t *testing.T) {
	id1 := nextID()
	id2 := nextID()
	if id1 >= id2 {
		t.Errorf("IDs should increment: %d, %d", id1, id2)
	}
}

// TestIntPtr verifies the behavior covered by int ptr.
func TestIntPtr(t *testing.T) {
	v := 42
	p := intPtr(v)
	if p == nil || *p != 42 {
		t.Error("intPtr should return pointer to value")
	}
}

// TestToolDefinition_Struct verifies the behavior covered by tool definition struct.
func TestToolDefinition_Struct(t *testing.T) {
	tool := ToolDefinition{
		Name:        "search",
		Description: "Search files",
		InputSchema: map[string]interface{}{"type": "object"},
	}

	if tool.Name != "search" || len(tool.InputSchema) != 1 {
		t.Error("tool definition fields not set correctly")
	}
}

// TestResourceDefinition_Struct verifies the behavior covered by resource definition struct.
func TestResourceDefinition_Struct(t *testing.T) {
	res := ResourceDefinition{
		URI:         "file:///test.txt",
		Name:        "Test File",
		Description: "A test resource",
		MIMEType:    "text/plain",
	}

	if res.URI != "file:///test.txt" || res.MIMEType != "text/plain" {
		t.Error("resource definition fields not set correctly")
	}
}

// TestCallToolResult_Struct verifies the behavior covered by call tool result struct.
func TestCallToolResult_Struct(t *testing.T) {
	errMsg := "something went wrong"
	result := CallToolResult{
		Content: []map[string]interface{}{{"type": "text", "text": "output"}},
		Error:   &errMsg,
	}

	if result.Error == nil || *result.Error != errMsg {
		t.Error("call tool result error not set correctly")
	}
}

// TestListToolsResponse_Struct verifies the behavior covered by list tools response struct.
func TestListToolsResponse_Struct(t *testing.T) {
	resp := ListToolsResponse{
		Tools: []ToolDefinition{{Name: "tool1"}, {Name: "tool2"}},
	}

	if len(resp.Tools) != 2 || resp.Tools[0].Name != "tool1" {
		t.Error("list tools response not set correctly")
	}
}

// TestListResourcesResponse_Struct verifies the behavior covered by list resources response struct.
func TestListResourcesResponse_Struct(t *testing.T) {
	resp := ListResourcesResponse{
		Resources: []ResourceDefinition{{URI: "file:///a.txt"}, {URI: "file:///b.txt"}},
	}

	if len(resp.Resources) != 2 || resp.Resources[1].URI != "file:///b.txt" {
		t.Error("list resources response not set correctly")
	}
}

// TestInitializeResult_Struct verifies the behavior covered by initialize result struct.
func TestInitializeResult_Struct(t *testing.T) {
	result := InitializeResult{
		ProtocolVersion: "2024-11-05",
		Capabilities:    map[string]interface{}{"tools": true},
		ServerInfo:      ServerInfo{Name: "test-server", Version: "1.0"},
	}

	if result.ProtocolVersion != "2024-11-05" || result.ServerInfo.Name != "test-server" {
		t.Error("initialize result not set correctly")
	}
}

// TestServerInfo_Struct verifies the behavior covered by server info struct.
func TestServerInfo_Struct(t *testing.T) {
	info := ServerInfo{Name: "my-server", Version: "2.0"}
	if info.Name != "my-server" || info.Version != "2.0" {
		t.Error("server info not set correctly")
	}
}

// TestClientProtocol_New verifies the behavior covered by client protocol new.
func TestClientProtocol_New(t *testing.T) {
	cfg := ServerConfig{Name: "test"}
	client := NewClient(cfg)
	proto := NewClientProtocol(client)

	if proto == nil {
		t.Fatal("protocol should not be nil")
	}
	if proto.client != client {
		t.Error("protocol should reference the same client")
	}
}

// TestClientProtocol_Lifecycle verifies the behavior covered by client protocol lifecycle.
func TestClientProtocol_Lifecycle(t *testing.T) {
	cfg := ServerConfig{Name: "test"}
	client := NewClient(cfg)
	proto := NewClientProtocol(client)

	lc := proto.Lifecycle()
	if lc == nil {
		t.Fatal("lifecycle should not be nil")
	}
	if lc.State() != StateNew {
		t.Error("initial lifecycle state should be new")
	}
}

// TestClientProtocol_ToolsResources verifies the behavior covered by client protocol tools resources.
func TestClientProtocol_ToolsResources(t *testing.T) {
	cfg := ServerConfig{Name: "test"}
	client := NewClient(cfg)
	proto := NewClientProtocol(client)

	if len(proto.Tools()) != 0 || len(proto.Resources()) != 0 {
		t.Error("initial tools and resources should be empty")
	}
}

// TestMessage_JSONRoundTrip verifies the behavior covered by message json round trip.
func TestMessage_JSONRoundTrip(t *testing.T) {
	id := 1
	msg := Message{
		JSONRPC: "2.0",
		ID:      &id,
		Method:  "tools/call",
		Result: map[string]interface{}{
			"content": []interface{}{"text"},
		},
	}

	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded Message
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.JSONRPC != "2.0" || *decoded.ID != 1 || decoded.Method != "tools/call" {
		t.Errorf("round-trip failed: %+v", decoded)
	}
}

// TestMcpToolCallParamsMarshalPreservesEmptyArguments verifies the behavior covered by mcp
// tool call params marshal preserves empty arguments.
func TestMcpToolCallParamsMarshalPreservesEmptyArguments(t *testing.T) {
	data, err := json.Marshal(McpToolCallParams{
		Name:      "echo",
		Arguments: map[string]interface{}{},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded map[string]interface{}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	args, ok := decoded["arguments"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected arguments object in %s", string(data))
	}
	if len(args) != 0 {
		t.Fatalf("expected empty arguments object, got %#v", args)
	}
}

// TestMessage_JSONRoundTrip_WithError verifies the behavior covered by message json round trip
// with error.
func TestMessage_JSONRoundTrip_WithError(t *testing.T) {
	id := 2
	msg := Message{
		JSONRPC: "2.0",
		ID:      &id,
		Error: &struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}{Code: -32601, Message: "Method not found"},
	}

	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded Message
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Error == nil || decoded.Error.Code != -32601 {
		t.Errorf("round-trip failed: %+v", decoded)
	}
}

// TestMessage_JSONRoundTrip_WithParams verifies the behavior covered by message json round
// trip with params.
func TestMessage_JSONRoundTrip_WithParams(t *testing.T) {
	id := 3
	msg := Message{
		JSONRPC: "2.0",
		ID:      &id,
		Method:  "initialize",
		Params:  json.RawMessage(`{"protocolVersion":"2024-11-05"}`),
	}

	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded Message
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Params == nil || string(decoded.Params) != `{"protocolVersion":"2024-11-05"}` {
		t.Errorf("round-trip failed params: %s", string(decoded.Params))
	}
}

// TestClientProtocol_Call_NotRunning verifies the behavior covered by client protocol call not
// running.
func TestClientProtocol_Call_NotRunning(t *testing.T) {
	cfg := ServerConfig{Name: "test"}
	client := NewClient(cfg)
	proto := NewClientProtocol(client)

	ctx := context.Background()
	_, err := proto.Call(ctx, "tools/call", nil)
	if err == nil {
		t.Error("call should fail when server is not running")
	}
}

// TestClientProtocol_CallTool_NotRunning verifies the behavior covered by client protocol call
// tool not running.
func TestClientProtocol_CallTool_NotRunning(t *testing.T) {
	cfg := ServerConfig{Name: "test"}
	client := NewClient(cfg)
	proto := NewClientProtocol(client)

	ctx := context.Background()
	_, err := proto.CallTool(ctx, "search", map[string]interface{}{"query": "test"})
	if err == nil {
		t.Error("call tool should fail when server is not running")
	}
}

// TestRespWithCallback verifies the behavior covered by resp with callback.
func TestRespWithCallback(t *testing.T) {
	ch := make(chan Message, 1)
	msg := respWithCallback(42, ch)

	if msg.ID == nil || *msg.ID != 42 {
		t.Errorf("unexpected ID: %v", msg.ID)
	}
	close(ch)
}
