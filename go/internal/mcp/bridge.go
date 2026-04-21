package mcp

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// McpConnectionStatus represents the connection state of an MCP server.
type McpConnectionStatus int

const (
	StatusDisconnected McpConnectionStatus = iota
	StatusConnecting
	StatusConnected
	StatusAuthRequired
	StatusError
)

func (s McpConnectionStatus) String() string {
	switch s {
	case StatusDisconnected:
		return "disconnected"
	case StatusConnecting:
		return "connecting"
	case StatusConnected:
		return "connected"
	case StatusAuthRequired:
		return "auth_required"
	case StatusError:
		return "error"
	default:
		return "unknown"
	}
}

// McpResourceInfo holds metadata about an MCP resource.
type McpResourceInfo struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MIMEType    string `json:"mimeType,omitempty"`
}

// McpToolInfo holds metadata about an MCP tool exposed by a server.
type McpToolInfo struct {
	Name         string                 `json:"name"`
	Description  string                 `json:"description,omitempty"`
	InputSchema  map[string]interface{} `json:"inputSchema,omitempty"`
}

// McpServerState tracks the state of an MCP server connection.
type McpServerState struct {
	ServerName   string              `json:"serverName"`
	Status       McpConnectionStatus `json:"status"`
	Tools        []McpToolInfo       `json:"tools,omitempty"`
	Resources    []McpResourceInfo   `json:"resources,omitempty"`
	ServerInfo   string              `json:"serverInfo,omitempty"`
	ErrorMessage string              `json:"errorMessage,omitempty"`
	RegisteredAt int64               `json:"registeredAt"` // Unix epoch seconds
}

// Default stale MCP server TTL: 30 minutes in seconds.
const defaultMCPStaleTTLSecs = 1800

func mcpNowUnix() int64 {
	return time.Now().Unix()
}

// McpToolName formats an MCP tool name with its server prefix (server_name::tool_name).
func McpToolName(serverName, toolName string) string {
	return fmt.Sprintf("%s::%s", serverName, toolName)
}

// ParseMcpToolName splits a qualified tool name back into server and tool parts.
func ParseMcpToolName(qualified string) (serverName, toolName string, ok bool) {
	idx := -1
	for i, c := range qualified {
		if c == ':' && i+1 < len(qualified) && qualified[i+1] == ':' {
			idx = i
			break
		}
	}
	if idx < 0 {
		return "", "", false
	}
	return qualified[:idx], qualified[idx+2:], true
}

// McpBridge provides a stateful client registry that maps tool names to MCP servers.
type McpBridge struct {
	mu      sync.RWMutex
	servers map[string]*McpServerState // key: serverName
	tools   map[string]string          // qualified tool name -> serverName
}

// NewMcpBridge creates a new bridge with empty state.
func NewMcpBridge() *McpBridge {
	return &McpBridge{
		servers: make(map[string]*McpServerState),
		tools:   make(map[string]string),
	}
}

// Register adds or updates an MCP server in the bridge registry.
func (b *McpBridge) Register(state *McpServerState) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if state.RegisteredAt == 0 {
		state.RegisteredAt = mcpNowUnix()
	}

	oldName := ""
	if s, ok := b.servers[state.ServerName]; ok {
		oldName = s.ServerName
	}
	b.servers[state.ServerName] = state

	// Rebuild tool index for this server
	for qualifiedName := range b.tools {
		sn, _, ok := ParseMcpToolName(qualifiedName)
		if ok && sn == oldName {
			delete(b.tools, qualifiedName)
		}
	}
	for _, t := range state.Tools {
		b.tools[McpToolName(state.ServerName, t.Name)] = state.ServerName
	}
}

// Unregister removes an MCP server from the bridge.
func (b *McpBridge) Unregister(serverName string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if s, ok := b.servers[serverName]; ok {
		for qualifiedName := range b.tools {
			sn, _, ok := ParseMcpToolName(qualifiedName)
			if ok && sn == serverName {
				delete(b.tools, qualifiedName)
			}
		}
		delete(b.servers, serverName)
		_ = s // suppress unused warning
	}
}

// GetServer returns the state for a named MCP server.
func (b *McpBridge) GetServer(serverName string) (*McpServerState, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	s, ok := b.servers[serverName]
	return s, ok
}

// GetAllServers returns a copy of all registered server states.
func (b *McpBridge) GetAllServers() []*McpServerState {
	b.mu.RLock()
	defer b.mu.RUnlock()

	result := make([]*McpServerState, 0, len(b.servers))
	for _, s := range b.servers {
		cp := *s
		cp.Tools = make([]McpToolInfo, len(s.Tools))
		copy(cp.Tools, s.Tools)
		cp.Resources = make([]McpResourceInfo, len(s.Resources))
		copy(cp.Resources, s.Resources)
		result = append(result, &cp)
	}
	return result
}

// FindServerForTool returns the server name that provides a given qualified tool.
func (b *McpBridge) FindServerForTool(qualifiedTool string) (serverName string, ok bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	sn, ok := b.tools[qualifiedTool]
	return sn, ok
}

// IsStale returns true if the server hasn't been updated within the stale TTL.
func (b *McpBridge) IsStale(serverName string, ttlSecs int64) bool {
	b.mu.RLock()
	defer b.mu.RUnlock()

	s, ok := b.servers[serverName]
	if !ok {
		return true
	}
	if ttlSecs <= 0 {
		ttlSecs = defaultMCPStaleTTLSecs
	}
	return mcpNowUnix()-s.RegisteredAt >= ttlSecs
}

// StatusReport generates a JSON report of all registered servers.
func (b *McpBridge) StatusReport() ([]byte, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	report := make(map[string]interface{})
	for name, s := range b.servers {
		serverData := map[string]interface{}{
			"status":       s.Status.String(),
			"registeredAt": s.RegisteredAt,
			"toolCount":    len(s.Tools),
			"resourceCount": len(s.Resources),
		}
		if s.ServerInfo != "" {
			serverData["serverInfo"] = s.ServerInfo
		}
		if s.ErrorMessage != "" {
			serverData["errorMessage"] = s.ErrorMessage
		}

		toolList := make([]interface{}, len(s.Tools))
		for i, t := range s.Tools {
			toolList[i] = map[string]interface{}{
				"name":        t.Name,
				"description": t.Description,
			}
			if t.InputSchema != nil {
				toolList[i].(map[string]interface{})["inputSchema"] = t.InputSchema
			}
		}
		serverData["tools"] = toolList

		resourceList := make([]interface{}, len(s.Resources))
		for i, r := range s.Resources {
			resourceList[i] = map[string]interface{}{
				"uri":         r.URI,
				"name":        r.Name,
				"description": r.Description,
				"mimeType":    r.MIMEType,
			}
		}
		serverData["resources"] = resourceList

		report[name] = serverData
	}

	return json.MarshalIndent(report, "", "  ")
}

// ToolCount returns the total number of tools across all registered servers.
func (b *McpBridge) ToolCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()

	count := 0
	for _, s := range b.servers {
		count += len(s.Tools)
	}
	return count
}
