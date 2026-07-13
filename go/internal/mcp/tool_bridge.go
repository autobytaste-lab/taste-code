// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// McpToolBridge bridges the McpBridge state registry with ServerManager to invoke tools on remote MCP servers asynchronously via goroutine dispatch.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// McpToolBridge bridges the McpBridge state registry with the ServerManager
// to enable tool invocation through MCP servers.
type McpToolBridge struct {
	mu       sync.RWMutex
	registry *McpBridge
	manager  *ServerManager
}

// NewMcpToolBridge creates a new bridge connecting the state registry and server manager.
func NewMcpToolBridge(registry *McpBridge, manager *ServerManager) *McpToolBridge {
	return &McpToolBridge{
		registry: registry,
		manager:  manager,
	}
}

// CallTool executes a named tool on a specific MCP server with the given arguments.
// It spawns a goroutine to perform the tool call so the caller is not blocked.
func (b *McpToolBridge) CallTool(ctx context.Context, serverName, toolName string, args map[string]interface{}) (*CallToolResult, error) {
	// Validate server state
	b.mu.RLock()
	state, ok := b.registry.GetServer(serverName)
	if !ok {
		b.mu.RUnlock()
		return nil, fmt.Errorf("server '%s' not found", serverName)
	}
	if state.Status != StatusConnected {
		b.mu.RUnlock()
		return nil, fmt.Errorf("server '%s' is not connected (status: %s)", serverName, state.Status.String())
	}

	// Validate tool exists
	toolExists := false
	for _, t := range state.Tools {
		if t.Name == toolName {
			toolExists = true
			break
		}
	}
	b.mu.RUnlock()

	if !toolExists {
		return nil, fmt.Errorf("tool '%s' not found on server '%s'", toolName, serverName)
	}

	// Get the server protocol client
	proto, ok := b.manager.GetServer(serverName)
	if !ok {
		return nil, fmt.Errorf("server '%s' protocol client not found", serverName)
	}

	// Spawn a goroutine for the tool call (non-blocking)
	resultCh := make(chan *CallToolResult, 1)
	errCh := make(chan error, 1)

	go func() {
		callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()

		result, err := proto.CallTool(callCtx, toolName, args)
		if err != nil {
			errCh <- fmt.Errorf("call tool %s on server %s: %w", toolName, serverName, err)
			return
		}

		resultCh <- result
	}()

	// Wait for result or context cancellation
	select {
	case result := <-resultCh:
		return result, nil
	case err := <-errCh:
		return nil, err
	case <-ctx.Done():
		return nil, fmt.Errorf("tool call timed out: %w", ctx.Err())
	}
}

// CallToolBlocking is like CallTool but blocks until the tool call completes or the context is cancelled.
// It uses a 30-second default timeout if the context has no deadline.
func (b *McpToolBridge) CallToolBlocking(ctx context.Context, serverName, toolName string, args map[string]interface{}) (*CallToolResult, error) {
	// Validate server state
	b.mu.RLock()
	state, ok := b.registry.GetServer(serverName)
	if !ok {
		b.mu.RUnlock()
		return nil, fmt.Errorf("server '%s' not found", serverName)
	}
	if state.Status != StatusConnected {
		b.mu.RUnlock()
		return nil, fmt.Errorf("server '%s' is not connected (status: %s)", serverName, state.Status.String())
	}

	// Validate tool exists
	toolExists := false
	for _, t := range state.Tools {
		if t.Name == toolName {
			toolExists = true
			break
		}
	}
	b.mu.RUnlock()

	if !toolExists {
		return nil, fmt.Errorf("tool '%s' not found on server '%s'", toolName, serverName)
	}

	// Get the server protocol client
	proto, ok := b.manager.GetServer(serverName)
	if !ok {
		return nil, fmt.Errorf("server '%s' protocol client not found", serverName)
	}

	// Apply default timeout if context has none
	callCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		callCtx, cancel = context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
	}

	return proto.CallTool(callCtx, toolName, args)
}

// DiscoverTools refreshes the tool list for a specific server by calling tools/list.
func (b *McpToolBridge) DiscoverTools(ctx context.Context, serverName string) error {
	proto, ok := b.manager.GetServer(serverName)
	if !ok {
		return fmt.Errorf("server '%s' protocol client not found", serverName)
	}

	callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	resp, err := proto.Call(callCtx, "tools/list", nil)
	if err != nil {
		return fmt.Errorf("discover tools for %s: %w", serverName, err)
	}

	var result ListToolsResponse
	if resp.Result != nil {
		data, _ := json.Marshal(resp.Result)
		if err := json.Unmarshal(data, &result); err != nil {
			return fmt.Errorf("parse tools list for %s: %w", serverName, err)
		}
	}

	// Update bridge registry
	b.mu.Lock()
	state, ok := b.registry.GetServer(serverName)
	if ok {
		tools := make([]McpToolInfo, len(result.Tools))
		for i, t := range result.Tools {
			tools[i] = McpToolInfo{
				Name:        t.Name,
				Description: t.Description,
				InputSchema: t.InputSchema,
			}
		}
		state.Tools = tools
	}
	b.mu.Unlock()

	return nil
}

// DiscoverResources refreshes the resource list for a specific server.
func (b *McpToolBridge) DiscoverResources(ctx context.Context, serverName string) error {
	proto, ok := b.manager.GetServer(serverName)
	if !ok {
		return fmt.Errorf("server '%s' protocol client not found", serverName)
	}

	callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	resp, err := proto.Call(callCtx, "resources/list", nil)
	if err != nil {
		return fmt.Errorf("discover resources for %s: %w", serverName, err)
	}

	var result ListResourcesResponse
	if resp.Result != nil {
		data, _ := json.Marshal(resp.Result)
		if err := json.Unmarshal(data, &result); err != nil {
			return fmt.Errorf("parse resources list for %s: %w", serverName, err)
		}
	}

	// Update bridge registry
	b.mu.Lock()
	state, ok := b.registry.GetServer(serverName)
	if ok {
		resources := make([]McpResourceInfo, len(result.Resources))
		for i, r := range result.Resources {
			resources[i] = McpResourceInfo{
				URI:         r.URI,
				Name:        r.Name,
				Description: r.Description,
				MIMEType:    r.MIMEType,
			}
		}
		state.Resources = resources
	}
	b.mu.Unlock()

	return nil
}

// Shutdown gracefully shuts down all MCP servers.
func (b *McpToolBridge) Shutdown() error {
	return b.manager.StopAll()
}

// ServerCount returns the number of registered servers.
func (b *McpToolBridge) ServerCount() int {
	return b.registry.Len()
}

// IsEmpty reports whether there are no registered servers.
func (b *McpToolBridge) IsEmpty() bool {
	return b.registry.IsEmpty()
}
