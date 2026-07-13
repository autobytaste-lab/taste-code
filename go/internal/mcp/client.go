// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ToolDefinition, ResourceDefinition, CallToolResult: high-level MCP client protocol types for representing callable tools and readable resources on remote servers.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
)

// ToolDefinition represents an MCP tool that can be called.
type ToolDefinition struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema,omitempty"`
}

// ResourceDefinition represents an MCP resource that can be read.
type ResourceDefinition struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MIMEType    string `json:"mimeType,omitempty"`
}

// CallToolResult is the result of a tool call.
type CallToolResult struct {
	Content []map[string]interface{} `json:"content"`
	Error   *string                  `json:"error,omitempty"`
}

// ListToolsResponse is the response to a list_tools request.
type ListToolsResponse struct {
	Tools []ToolDefinition `json:"tools"`
}

// ListResourcesResponse is the response to a list_resources request.
type ListResourcesResponse struct {
	Resources []ResourceDefinition `json:"resources"`
}

// InitializeResult holds the server's initialization response.
type InitializeResult struct {
	ProtocolVersion string                 `json:"protocolVersion"`
	Capabilities    map[string]interface{} `json:"capabilities"`
	ServerInfo      ServerInfo             `json:"serverInfo"`
	Instructions    string                 `json:"instructions,omitempty"`
}

// ServerInfo holds server identification info.
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ClientProtocol extends the basic MCP client with protocol-level operations.
type ClientProtocol struct {
	client    *Client
	lifecycle *McpLifecycle
	tools     []ToolDefinition
	resources []ResourceDefinition
}

// NewClientProtocol creates a new protocol-aware client wrapper.
func NewClientProtocol(c *Client) *ClientProtocol {
	return &ClientProtocol{
		client:    c,
		lifecycle: NewLifecycle(),
	}
}

// Start initializes the MCP server and discovers tools/resources.
func (p *ClientProtocol) Start(ctx context.Context) error {
	p.lifecycle.Transition(StateStarting, PhaseServerRegistration)

	if err := p.client.Start(ctx); err != nil {
		serverName := &p.client.config.Name
		p.lifecycle.RecordError(PhaseSpawnConnect, serverName, fmt.Sprintf("failed to start: %v", err), nil, true)
		return fmt.Errorf("start MCP server %s: %w", p.client.config.Name, err)
	}

	p.lifecycle.Transition(StateRunning, PhaseInitializeHandshake)

	// Wait for initialize response and parse result
	select {
	case msg := <-p.client.respCh:
		if msg.Error != nil {
			serverName := &p.client.config.Name
			p.lifecycle.RecordError(PhaseInitializeHandshake, serverName, fmt.Sprintf("initialize error: %s", msg.Error.Message), nil, true)
			p.lifecycle.Transition(StateDegraded, PhaseErrorSurfacing)
		} else {
			var result InitializeResult
			if params := msg.Params; params != nil {
				if data, err := json.Marshal(msg.Result); err == nil {
					_ = json.Unmarshal(data, &result)
				}
			}
			p.lifecycle.Transition(StateRunning, PhaseToolDiscovery)

			// Discover tools
			if err := p.discoverTools(ctx); err != nil {
				serverName := &p.client.config.Name
				p.lifecycle.RecordError(PhaseToolDiscovery, serverName, fmt.Sprintf("tool discovery: %v", err), nil, true)
				p.lifecycle.Transition(StateDegraded, PhaseErrorSurfacing)
			}

			// Discover resources
			if err := p.discoverResources(ctx); err != nil {
				serverName := &p.client.config.Name
				p.lifecycle.RecordError(PhaseResourceDiscovery, serverName, fmt.Sprintf("resource discovery: %v", err), nil, true)
				p.lifecycle.Transition(StateDegraded, PhaseErrorSurfacing)
			}

			p.lifecycle.Transition(StateRunning, PhaseReady)
		}
	case <-ctx.Done():
		return ctx.Err()
	}

	return nil
}

// Stop shuts down the MCP server.
func (p *ClientProtocol) Stop() error {
	p.lifecycle.Transition(StateStopping, PhaseShutdown)
	err := p.client.Stop()
	p.lifecycle.Transition(StateStopped, PhaseCleanup)
	return err
}

// discoverTools sends a list_tools request and stores the results.
func (p *ClientProtocol) discoverTools(ctx context.Context) error {
	resp, err := p.Call(ctx, "tools/list", nil)
	if err != nil {
		return fmt.Errorf("list tools: %w", err)
	}

	var result ListToolsResponse
	if resp.Result != nil {
		data, _ := json.Marshal(resp.Result)
		if err := json.Unmarshal(data, &result); err == nil {
			p.tools = result.Tools
			for range p.tools {
				p.lifecycle.AddTool()
			}
		}
	}

	return nil
}

// discoverResources sends a list_resources request and stores the results.
func (p *ClientProtocol) discoverResources(ctx context.Context) error {
	resp, err := p.Call(ctx, "resources/list", nil)
	if err != nil {
		return fmt.Errorf("list resources: %w", err)
	}

	var result ListResourcesResponse
	if resp.Result != nil {
		data, _ := json.Marshal(resp.Result)
		if err := json.Unmarshal(data, &result); err == nil {
			p.resources = result.Resources
			for range p.resources {
				p.lifecycle.AddResource()
			}
		}
	}

	return nil
}

// Call sends a JSON-RPC request and returns the response.
func (p *ClientProtocol) Call(ctx context.Context, method string, params json.RawMessage) (*Message, error) {
	if !p.lifecycle.IsRunning() {
		return nil, fmt.Errorf("server %s is not running", p.client.config.Name)
	}

	p.lifecycle.Transition(StateRunning, PhaseInvocation)

	resp, err := p.client.Call(ctx, method, params)
	if err != nil {
		serverName := &p.client.config.Name
		p.lifecycle.RecordError(PhaseInvocation, serverName, fmt.Sprintf("call %s: %v", method, err), map[string]string{"method": method}, true)
		return nil, err
	}

	return resp, nil
}

// CallTool executes a named tool with the given arguments.
func (p *ClientProtocol) CallTool(ctx context.Context, toolName string, args map[string]interface{}) (*CallToolResult, error) {
	params, _ := json.Marshal(map[string]interface{}{
		"name":      toolName,
		"arguments": args,
	})

	resp, err := p.Call(ctx, "tools/call", params)
	if err != nil {
		return nil, fmt.Errorf("call tool %s: %w", toolName, err)
	}

	result := &CallToolResult{}
	if resp.Result != nil {
		data, _ := json.Marshal(resp.Result)
		if err := json.Unmarshal(data, result); err != nil {
			return nil, fmt.Errorf("parse tool result: %w", err)
		}
	}

	return result, nil
}

// Tools returns the discovered tools.
func (p *ClientProtocol) Tools() []ToolDefinition {
	return p.tools
}

// Resources returns the discovered resources.
func (p *ClientProtocol) Resources() []ResourceDefinition {
	return p.resources
}

// Lifecycle returns the lifecycle tracker.
func (p *ClientProtocol) Lifecycle() *McpLifecycle {
	return p.lifecycle
}
