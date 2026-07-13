// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ServerManager spawns and manages multiple MCP server connections concurrently, creating ClientProtocol instances per configured server name.
package mcp

import (
	"context"
	"fmt"
	"sync"
)

// ServerManager manages multiple MCP server connections.
type ServerManager struct {
	mu      sync.Mutex
	servers map[string]*ClientProtocol
	configs []ServerConfig
}

// NewServerManager creates a new manager for multiple MCP servers.
func NewServerManager(configs []ServerConfig) *ServerManager {
	sm := &ServerManager{
		servers: make(map[string]*ClientProtocol),
		configs: configs,
	}

	for _, cfg := range configs {
		client := NewClient(cfg)
		protocol := NewClientProtocol(client)
		sm.servers[cfg.Name] = protocol
	}

	return sm
}

// StartAll initializes all configured MCP servers.
func (sm *ServerManager) StartAll(ctx context.Context) error {
	var firstErr error

	for name, proto := range sm.servers {
		if err := proto.Start(ctx); err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("start server %s: %w", name, err)
			}
		}
	}

	return firstErr
}

// StopAll gracefully shuts down all MCP servers.
func (sm *ServerManager) StopAll() error {
	var firstErr error

	sm.mu.Lock()
	defer sm.mu.Unlock()

	for name, proto := range sm.servers {
		if err := proto.Stop(); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("stop server %s: %w", name, err)
		}
		delete(sm.servers, name)
	}

	return firstErr
}

// GetServer returns a protocol client by server name.
func (sm *ServerManager) GetServer(name string) (*ClientProtocol, bool) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	proto, ok := sm.servers[name]
	return proto, ok
}

// AllServers returns all managed servers with their lifecycle summaries.
func (sm *ServerManager) AllServers() []map[string]interface{} {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	result := make([]map[string]interface{}, 0, len(sm.servers))
	for name, proto := range sm.servers {
		serverInfo := map[string]interface{}{
			"name":      name,
			"state":     proto.Lifecycle().State().String(),
			"tools":     proto.Lifecycle().ToolCount(),
			"resources": proto.Lifecycle().ResourceCount(),
			"errors":    len(proto.Lifecycle().Errors()),
		}

		if summary := proto.Lifecycle().Summary(); summary != nil {
			for k, v := range summary {
				serverInfo[k] = v
			}
		}

		result = append(result, serverInfo)
	}

	return result
}

// DiscoverReport generates a discovery report for all servers.
func (sm *ServerManager) DiscoverReport() map[string]interface{} {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	totalTools := 0
	totalResources := 0
	servers := make([]map[string]interface{}, 0, len(sm.servers))

	for name, proto := range sm.servers {
		serverReport := map[string]interface{}{
			"name":      name,
			"state":     proto.Lifecycle().State().String(),
			"tools":     len(proto.Tools()),
			"resources": len(proto.Resources()),
		}

		if tools := proto.Tools(); len(tools) > 0 {
			toolNames := make([]string, len(tools))
			for i, t := range tools {
				toolNames[i] = qualifiedName(name, t.Name)
			}
			serverReport["tool_names"] = toolNames
		}

		totalTools += len(proto.Tools())
		totalResources += len(proto.Resources())
		servers = append(servers, serverReport)
	}

	return map[string]interface{}{
		"total_servers":   len(sm.servers),
		"total_tools":     totalTools,
		"total_resources": totalResources,
		"servers":         servers,
	}
}

// qualifiedName prefixes a tool name with its server name (server::tool).
func qualifiedName(server, tool string) string {
	return fmt.Sprintf("%s::%s", server, tool)
}
