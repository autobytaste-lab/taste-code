// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"context"
	"testing"
)

// TestMcpServerManagerAddAndRemovePluginOwnedServer verifies the behavior covered by mcp
// server manager add and remove plugin owned server.
func TestMcpServerManagerAddAndRemovePluginOwnedServer(t *testing.T) {
	manager := NewMcpServerManager(nil, 1000, 1000)
	cfg := ServerConfig{Name: "demo__echo", Transport: "stdio", Command: "node", Args: []string{"server.js"}}
	if err := manager.AddManagedServerConfig(cfg); err != nil {
		t.Fatalf("add managed server: %v", err)
	}
	if names := manager.ServerNames(); len(names) != 1 || names[0] != "demo__echo" {
		t.Fatalf("unexpected server names: %#v", names)
	}
	removed := manager.RemoveManagedServer(context.Background(), "demo__echo")
	if !removed {
		t.Fatal("expected server to be removed")
	}
	if names := manager.ServerNames(); len(names) != 0 {
		t.Fatalf("expected no servers after remove, got %#v", names)
	}
}

// TestMcpServerManagerAddManagedServerRejectsDuplicate verifies the behavior covered by mcp
// server manager add managed server rejects duplicate.
func TestMcpServerManagerAddManagedServerRejectsDuplicate(t *testing.T) {
	manager := NewMcpServerManager([]ServerConfig{{Name: "demo", Command: "node"}}, 1000, 1000)
	err := manager.AddManagedServerConfig(ServerConfig{Name: "demo", Command: "node"})
	if err == nil {
		t.Fatal("expected duplicate server error")
	}
}
