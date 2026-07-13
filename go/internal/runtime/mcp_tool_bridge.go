// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Bridges the MCP tool bridge into the runtime's tool registry so MCP tools appear as first-class tools alongside built-in handlers, routing invocations to remote servers via the McpToolBridge.
package runtime

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// McpConnectionStatus represents the status of a managed MCP server connection.
type McpConnectionStatus int

const (
	McpDisconnected McpConnectionStatus = iota // Disconnected
	McpConnecting                              // Connecting
	McpConnected                               // Connected
	McpAuthRequired                            // Auth required
	McpError                                   // Error state
)

// McpConnectionStatus.String returns the string representation used for display and logging.
func (s McpConnectionStatus) String() string {
	switch s {
	case McpDisconnected:
		return "disconnected"
	case McpConnecting:
		return "connecting"
	case McpConnected:
		return "connected"
	case McpAuthRequired:
		return "auth_required"
	case McpError:
		return "error"
	default:
		return "unknown"
	}
}

// McpResourceInfo is metadata about an MCP resource.
type McpResourceInfo struct {
	URI         string  `json:"uri"`
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	MimeType    *string `json:"mime_type,omitempty"`
}

// McpToolInfo is metadata about an MCP tool exposed by a server.
type McpToolInfo struct {
	Name        string          `json:"name"`
	Description *string         `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema,omitempty"`
}

// McpServerState is tracked state of an MCP server connection.
type McpServerState struct {
	ServerName   string              `json:"server_name"`
	Status       McpConnectionStatus `json:"status"`
	Tools        []McpToolInfo       `json:"tools"`
	Resources    []McpResourceInfo   `json:"resources"`
	ServerInfo   *string             `json:"server_info,omitempty"`
	ErrorMessage *string             `json:"error_message,omitempty"`
	RegisteredAt uint64              `json:"registered_at"`
}

// Default stale MCP server TTL: 30 minutes.
const DefaultMcpStaleTtlSecs = 1800

// mcpNowSecs implements the mcp now secs operation.
func mcpNowSecs() uint64 {
	return uint64(time.Now().Unix())
}

// McpToolRegistry is a stateful client registry for MCP server connections.
type McpToolRegistry struct {
	mu      sync.Mutex
	servers map[string]McpServerState
}

// NewMcpToolRegistry creates a new empty registry.
func NewMcpToolRegistry() *McpToolRegistry {
	return &McpToolRegistry{
		servers: make(map[string]McpServerState),
	}
}

var defaultMcpRegistry = NewMcpToolRegistry()

// RegisterServer registers or upserts an MCP server state.
func (r *McpToolRegistry) RegisterServer(
	serverName string,
	status McpConnectionStatus,
	tools []McpToolInfo,
	resources []McpResourceInfo,
	serverInfo *string,
) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.servers[serverName] = McpServerState{
		ServerName:   serverName,
		Status:       status,
		Tools:        tools,
		Resources:    resources,
		ServerInfo:   serverInfo,
		ErrorMessage: nil,
		RegisteredAt: mcpNowSecs(),
	}
}

// EvictStale removes servers that have been disconnected or in error state longer than ttlSecs.
func (r *McpToolRegistry) EvictStale(ttlSecs uint64) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := mcpNowSecs()
	before := len(r.servers)
	for name, server := range r.servers {
		if server.Status == McpConnected || server.Status == McpConnecting {
			continue // never evict active servers
		}
		if now-server.RegisteredAt < ttlSecs {
			continue // within TTL
		}
		delete(r.servers, name)
	}
	return before - len(r.servers)
}

// EvictStaleDefault evicts using the default 30-minute TTL.
func (r *McpToolRegistry) EvictStaleDefault() int {
	return r.EvictStale(DefaultMcpStaleTtlSecs)
}

// GetServer retrieves the state of a specific server.
func (r *McpToolRegistry) GetServer(serverName string) (*McpServerState, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if resolved, ok := r.resolveServerNameLocked(serverName); ok {
		serverName = resolved
	}
	s, ok := r.servers[serverName]
	if !ok {
		return nil, false
	}
	return &s, true
}

// ResolveServerName maps model-facing aliases like "git" or "gh" to the
// configured registry server name, usually "github".
func (r *McpToolRegistry) ResolveServerName(serverName string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.resolveServerNameLocked(serverName)
}

// McpToolRegistry.resolveServerNameLocked implements the resolve server name locked operation
// for the McpToolRegistry receiver.
func (r *McpToolRegistry) resolveServerNameLocked(serverName string) (string, bool) {
	requested := strings.TrimSpace(serverName)
	if requested == "" {
		return "", false
	}
	if _, ok := r.servers[requested]; ok {
		return requested, true
	}

	normalized := normalizeMcpRegistryServerKey(requested)
	for name := range r.servers {
		if normalizeMcpRegistryServerKey(name) == normalized {
			return name, true
		}
	}

	for name := range r.servers {
		for _, aliasKey := range pluginRuntimeMcpRegistryServerAliasKeys(name) {
			if aliasKey == normalized {
				return name, true
			}
		}
	}

	if isGitHubMcpRegistryAlias(normalized) {
		if _, ok := r.servers["github"]; ok {
			return "github", true
		}
		for name := range r.servers {
			if strings.Contains(normalizeMcpRegistryServerKey(name), "github") {
				return name, true
			}
		}
	}

	return "", false
}

// normalizeMcpRegistryServerKey implements the normalize mcp registry server key operation.
func normalizeMcpRegistryServerKey(name string) string {
	key := strings.ToLower(strings.TrimSpace(name))
	key = strings.ReplaceAll(key, "-", "_")
	key = strings.ReplaceAll(key, " ", "_")
	return key
}

func pluginRuntimeMcpRegistryServerAliasKeys(name string) []string {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	pluginID, declaredName, ok := strings.Cut(name, "__")
	if !ok {
		return nil
	}
	aliases := make([]string, 0, 6)
	if key := normalizeMcpRegistryServerKey(declaredName); key != "" {
		aliases = append(aliases, key)
	}
	pluginID = strings.TrimSpace(pluginID)
	if pluginID != "" {
		if key := normalizeMcpRegistryServerKey(pluginID); key != "" {
			aliases = append(aliases, key)
			aliases = append(aliases, normalizeMcpRegistryServerKey("tastecode-plugin-"+pluginID+"-"+declaredName))
		}
		if before, _, hasOriginSuffix := strings.Cut(pluginID, "_"); hasOriginSuffix {
			if key := normalizeMcpRegistryServerKey(before); key != "" {
				aliases = append(aliases, key)
				aliases = append(aliases, normalizeMcpRegistryServerKey("tastecode-plugin-"+before+"-"+declaredName))
			}
		}
	}
	return aliases
}

// isGitHubMcpRegistryAlias implements the is git hub mcp registry alias operation.
func isGitHubMcpRegistryAlias(normalized string) bool {
	switch normalized {
	case "git", "gh", "github", "github_mcp", "github_mcp_server":
		return true
	default:
		return false
	}
}

// ListServers returns all registered server states.
func (r *McpToolRegistry) ListServers() []McpServerState {
	r.mu.Lock()
	defer r.mu.Unlock()

	servers := make([]McpServerState, 0, len(r.servers))
	for _, s := range r.servers {
		servers = append(servers, s)
	}
	return servers
}

// ListResources returns the resources of a connected server.
func (r *McpToolRegistry) ListResources(serverName string) ([]McpResourceInfo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if resolved, ok := r.resolveServerNameLocked(serverName); ok {
		serverName = resolved
	}
	s, ok := r.servers[serverName]
	if !ok {
		return nil, fmt.Errorf("server '%s' not found", serverName)
	}
	if s.Status != McpConnected {
		return nil, fmt.Errorf("server '%s' is not connected (status: %s)", serverName, s.Status)
	}
	return s.Resources, nil
}

// ReadResource reads a specific resource from a connected server.
func (r *McpToolRegistry) ReadResource(serverName, uri string) (*McpResourceInfo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if resolved, ok := r.resolveServerNameLocked(serverName); ok {
		serverName = resolved
	}
	s, ok := r.servers[serverName]
	if !ok {
		return nil, fmt.Errorf("server '%s' not found", serverName)
	}
	if s.Status != McpConnected {
		return nil, fmt.Errorf("server '%s' is not connected (status: %s)", serverName, s.Status)
	}

	for i := range s.Resources {
		if s.Resources[i].URI == uri {
			res := &s.Resources[i]
			return res, nil
		}
	}
	return nil, fmt.Errorf("resource '%s' not found on server '%s'", uri, serverName)
}

// ListTools returns the tools of a connected server.
func (r *McpToolRegistry) ListTools(serverName string) ([]McpToolInfo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if resolved, ok := r.resolveServerNameLocked(serverName); ok {
		serverName = resolved
	}
	s, ok := r.servers[serverName]
	if !ok {
		return nil, fmt.Errorf("server '%s' not found", serverName)
	}
	if s.Status != McpConnected {
		return nil, fmt.Errorf("server '%s' is not connected (status: %s)", serverName, s.Status)
	}
	return s.Tools, nil
}

// SetAuthStatus updates the auth/connection status of a server.
func (r *McpToolRegistry) SetAuthStatus(serverName string, status McpConnectionStatus) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if resolved, ok := r.resolveServerNameLocked(serverName); ok {
		serverName = resolved
	}
	s, ok := r.servers[serverName]
	if !ok {
		return fmt.Errorf("server '%s' not found", serverName)
	}
	s.Status = status
	r.servers[serverName] = s
	return nil
}

// Disconnect removes a server from the registry.
func (r *McpToolRegistry) Disconnect(serverName string) (*McpServerState, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if resolved, ok := r.resolveServerNameLocked(serverName); ok {
		serverName = resolved
	}
	s, ok := r.servers[serverName]
	if !ok {
		return nil, false
	}
	delete(r.servers, serverName)
	return &s, true
}

// Len returns the number of registered servers.
func (r *McpToolRegistry) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.servers)
}

// IsEmpty checks if the registry has no registered servers.
func (r *McpToolRegistry) IsEmpty() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.servers) == 0
}
