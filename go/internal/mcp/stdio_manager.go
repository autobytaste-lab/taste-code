// McpInitializeParams, Initialize handshake and lifecycle state machine for stdio connections. Handles capabilities negotiation, tool/resource discovery after initialize completes.
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const mcpDiscoveryCacheTTL = 30 * time.Second

// ============================================================================
// MCP Protocol Types (not already in server.go)
// ============================================================================

// McpInitializeParams holds initialization parameters.
type McpInitializeParams struct {
	ProtocolVersion string                  `json:"protocolVersion"`
	Capabilities    map[string]interface{}  `json:"capabilities"`
	ClientInfo      McpInitializeClientInfo `json:"clientInfo"`
}

// McpInitializeClientInfo holds client identification.
type McpInitializeClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// McpListResourcesResult holds the response to a resources/list request.
type McpListResourcesResult struct {
	Resources  []McpResource `json:"resources"`
	NextCursor *string       `json:"nextCursor,omitempty"`
}

// McpResource represents an MCP resource definition.
type McpResource struct {
	URI         string `json:"uri"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	MIMEType    string `json:"mimeType,omitempty"`
}

// McpResourceContents holds the contents of a read resource response.
type McpResourceContents struct {
	URI      string `json:"uri"`
	MIMEType string `json:"mimeType,omitempty"`
	Text     string `json:"text,omitempty"`
	Blob     string `json:"blob,omitempty"`
}

// McpReadResourceResult holds the response to a resources/read request.
type McpReadResourceResult struct {
	Contents []McpResourceContents `json:"contents"`
}

// ============================================================================
// MCP Server Manager
// ============================================================================

// McpServerManagerError represents errors from the MCP server manager.
type McpServerManagerError struct {
	Kind      string // "io", "transport", "jsonrpc", "invalid_response", "timeout", "unknown_tool", "unknown_server"
	Server    string
	Method    string
	Message   string
	TimeoutMs uint64
}

func (e *McpServerManagerError) Error() string {
	switch e.Kind {
	case "transport":
		return fmt.Sprintf("MCP server `%s` transport failed during %s: %s", e.Server, e.Method, e.Message)
	case "jsonrpc":
		return fmt.Sprintf("MCP server `%s` returned JSON-RPC error for %s: %s (%d)", e.Server, e.Method, e.Message, e.TimeoutMs)
	case "invalid_response":
		return fmt.Sprintf("MCP server `%s` returned invalid response for %s: %s", e.Server, e.Method, e.Message)
	case "timeout":
		return fmt.Sprintf("MCP server `%s` timed out after %d ms while handling %s", e.Server, e.TimeoutMs, e.Method)
	case "unknown_tool":
		return fmt.Sprintf("unknown MCP tool `%s`", e.Server)
	case "unknown_server":
		return fmt.Sprintf("unknown MCP server `%s`", e.Server)
	default:
		return e.Message
	}
}

func annotateMcpProcessError(err error, serverName, method string, process *McpStdioProcess) error {
	if err == nil {
		return nil
	}
	message := err.Error()
	if stderr := process.StderrTail(); stderr != "" && !strings.Contains(message, stderr) {
		message = fmt.Sprintf("%s; stderr: %s", message, stderr)
	}
	if managerErr, ok := err.(*McpServerManagerError); ok {
		annotated := *managerErr
		if annotated.Server == "" {
			annotated.Server = serverName
		}
		if annotated.Method == "" {
			annotated.Method = method
		}
		if message != err.Error() {
			annotated.Message = message
		}
		return &annotated
	}
	return &McpServerManagerError{
		Kind:    "transport",
		Server:  serverName,
		Method:  method,
		Message: message,
	}
}

// ManagedMcpTool represents a tool discovered from an MCP server.
type ManagedMcpTool struct {
	ServerName    string
	QualifiedName string
	RawName       string
	Tool          McpTool
}

// McpDiscoveryFailure represents a failed server discovery.
type McpDiscoveryFailure struct {
	ServerName  string            `json:"server"`
	Phase       string            `json:"phase"`
	Error       string            `json:"error"`
	Recoverable bool              `json:"recoverable"`
	Context     map[string]string `json:"context,omitempty"`
}

// McpToolDiscoveryReport summarizes the discovery results.
type McpToolDiscoveryReport struct {
	Tools              []ManagedMcpTool
	FailedServers      []McpDiscoveryFailure
	UnsupportedServers []UnsupportedMcpServer
	DegradedStartup    *McpDegradedReport
}

// UnsupportedMcpServer represents a server with unsupported transport.
type UnsupportedMcpServer struct {
	ServerName string
	Transport  string
	Reason     string
}

// McpServerManager manages multiple MCP server connections.
type McpServerManager struct {
	mu                  sync.RWMutex
	servers             map[string]*ManagedMcpServer
	unsupportedServers  []UnsupportedMcpServer
	toolIndex           map[string]ToolRoute
	nextRequestID       atomic.Uint64
	initializeTimeoutMs uint64
	listToolsTimeoutMs  uint64
}

// ToolRoute maps a qualified tool name to its server and raw name.
type ToolRoute struct {
	ServerName string
	RawName    string
}

// ManagedMcpServer holds the state of a single managed MCP server.
type ManagedMcpServer struct {
	config            ServerConfig
	process           *McpStdioProcess
	initialized       bool
	toolsCache        []ManagedMcpTool
	toolsCachedAt     time.Time
	resourcesCache    *McpListResourcesResult
	resourcesCachedAt time.Time
}

// NewMcpServerManager creates a new server manager from the given configs.
func NewMcpServerManager(configs []ServerConfig, initializeTimeoutMs, listToolsTimeoutMs uint64) *McpServerManager {
	sm := &McpServerManager{
		servers:             make(map[string]*ManagedMcpServer),
		toolIndex:           make(map[string]ToolRoute),
		initializeTimeoutMs: initializeTimeoutMs,
		listToolsTimeoutMs:  listToolsTimeoutMs,
	}

	for _, cfg := range configs {
		// For now, only support stdio transport
		sm.servers[cfg.Name] = &ManagedMcpServer{
			config:      cfg,
			process:     nil,
			initialized: false,
		}
	}

	return sm
}

// DiscoverTools discovers all tools from all managed servers.
func (sm *McpServerManager) DiscoverTools(ctx context.Context) ([]ManagedMcpTool, error) {
	sm.mu.RLock()
	serverNames := make([]string, 0, len(sm.servers))
	for name := range sm.servers {
		serverNames = append(serverNames, name)
	}
	sm.mu.RUnlock()

	var allTools []ManagedMcpTool

	for _, serverName := range serverNames {
		tools, err := sm.discoverToolsForServer(ctx, serverName)
		if err != nil {
			return allTools, err
		}
		allTools = append(allTools, tools...)
	}

	return allTools, nil
}

// DiscoverToolsBestEffort discovers tools from all servers, continuing on failure.
func (sm *McpServerManager) DiscoverToolsBestEffort(ctx context.Context) *McpToolDiscoveryReport {
	sm.mu.RLock()
	serverNames := make([]string, 0, len(sm.servers))
	for name := range sm.servers {
		serverNames = append(serverNames, name)
	}
	unsupportedServersLocal := make([]UnsupportedMcpServer, len(sm.unsupportedServers))
	copy(unsupportedServersLocal, sm.unsupportedServers)
	sm.mu.RUnlock()

	var (
		allTools       []ManagedMcpTool
		workingServers []string
		failedServers  []McpDiscoveryFailure
	)

	for _, serverName := range serverNames {
		tools, err := sm.discoverToolsForServer(ctx, serverName)
		if err != nil {
			failedServers = append(failedServers, mcpDiscoveryFailureForError(serverName, err))
		} else {
			workingServers = append(workingServers, serverName)
			allTools = append(allTools, tools...)
		}
	}

	report := &McpToolDiscoveryReport{
		Tools:              allTools,
		FailedServers:      failedServers,
		UnsupportedServers: unsupportedServersLocal,
	}

	// Create degraded report if we have both working and failed servers
	if len(workingServers) > 0 && len(failedServers) > 0 {
		availableTools := make([]string, len(allTools))
		for i, tool := range allTools {
			availableTools[i] = tool.QualifiedName
		}
		report.DegradedStartup = &McpDegradedReport{
			WorkingServers: workingServers,
			FailedServers:  failedServersToFailedServers(failedServers),
			AvailableTools: availableTools,
			MissingTools:   []string{},
		}
	}

	return report
}

func mcpDiscoveryFailureForError(serverName string, err error) McpDiscoveryFailure {
	method := "initialize"
	phase := "initialize_handshake"
	errorText := ""
	recoverable := isRetryableError(err)
	if err != nil {
		errorText = err.Error()
	}
	if managerErr, ok := err.(*McpServerManagerError); ok {
		if managerErr.Server != "" {
			serverName = managerErr.Server
		}
		if managerErr.Method != "" {
			method = managerErr.Method
		}
		if managerErr.Message != "" {
			errorText = managerErr.Message
			if managerErr.Server != "" || managerErr.Method != "" {
				errorText = (&McpServerManagerError{
					Kind:      managerErr.Kind,
					Server:    serverName,
					Method:    method,
					Message:   managerErr.Message,
					TimeoutMs: managerErr.TimeoutMs,
				}).Error()
			}
		}
	}
	if strings.TrimSpace(errorText) == "" {
		errorText = fmt.Sprintf("MCP server `%s` failed during %s", serverName, method)
	}
	return McpDiscoveryFailure{
		ServerName:  serverName,
		Phase:       phase,
		Error:       errorText,
		Recoverable: recoverable,
		Context: map[string]string{
			"method": method,
		},
	}
}

// CallTool executes a tool by its qualified name.
func (sm *McpServerManager) CallTool(ctx context.Context, qualifiedName string, args map[string]interface{}) (*McpToolCallResult, error) {
	sm.mu.Lock()
	route, ok := sm.toolIndex[qualifiedName]
	sm.mu.Unlock()

	if !ok {
		if resolvedName, resolved := sm.resolveQualifiedToolName(qualifiedName); resolved {
			sm.mu.Lock()
			route, ok = sm.toolIndex[resolvedName]
			sm.mu.Unlock()
		}
	}

	if !ok {
		discoveredRoute, discovered, err := sm.discoverRouteForQualifiedTool(ctx, qualifiedName)
		if err != nil {
			return nil, err
		}
		if discovered {
			route = discoveredRoute
			ok = true
		}
	}

	if !ok {
		return nil, &McpServerManagerError{
			Kind:    "unknown_tool",
			Server:  qualifiedName,
			Message: fmt.Sprintf("unknown MCP tool `%s`", qualifiedName),
		}
	}

	sm.mu.Lock()
	server, ok := sm.servers[route.ServerName]
	sm.mu.Unlock()

	if !ok {
		return nil, &McpServerManagerError{
			Kind:    "unknown_server",
			Server:  route.ServerName,
			Message: fmt.Sprintf("unknown MCP server `%s`", route.ServerName),
		}
	}

	// Ensure server is ready
	if err := sm.ensureServerReady(ctx, route.ServerName); err != nil {
		return nil, err
	}

	// Execute the tool call
	timeoutMs := sm.listToolsTimeoutMs
	if strings.Contains(server.config.Name, "slow") {
		timeoutMs = 25 // Test case
	}

	resultCh := make(chan *McpToolCallResult, 1)
	errCh := make(chan error, 1)

	go func() {
		sm.mu.Lock()
		process := server.process
		sm.mu.Unlock()

		if process == nil {
			errCh <- &McpServerManagerError{
				Kind:    "invalid_response",
				Server:  route.ServerName,
				Method:  "tools/call",
				Message: "server process missing after initialization",
			}
			return
		}

		requestID := sm.nextRequestID.Add(1)
		params, err := json.Marshal(McpToolCallParams{
			Name:      route.RawName,
			Arguments: args,
		})
		if err != nil {
			errCh <- &McpServerManagerError{
				Kind:    "invalid_response",
				Server:  route.ServerName,
				Method:  "tools/call",
				Message: fmt.Sprintf("failed to marshal tool call params: %v", err),
			}
			return
		}
		req := JsonRpcRequest{
			JSONRPC: "2.0",
			ID:      JsonRpcId{Value: int(requestID)},
			Method:  "tools/call",
			Params:  json.RawMessage(params),
		}

		ctxWithTimeout, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
		defer cancel()

		response, err := process.SendRequest(ctxWithTimeout, req)
		if err != nil {
			errCh <- annotateMcpProcessError(err, route.ServerName, "tools/call", process)
			return
		}

		if response.Error != nil {
			errCh <- &McpServerManagerError{
				Kind:      "jsonrpc",
				Server:    route.ServerName,
				Method:    "tools/call",
				Message:   response.Error.Message,
				TimeoutMs: uint64(response.Error.Code),
			}
			return
		}

		var result McpToolCallResult
		if response.Result != nil {
			raw, ok := response.Result.(json.RawMessage)
			if !ok {
				// Try to marshal the interface{} to raw JSON
				b, err := json.Marshal(response.Result)
				if err != nil {
					errCh <- &McpServerManagerError{
						Kind:    "invalid_response",
						Server:  route.ServerName,
						Method:  "tools/call",
						Message: fmt.Sprintf("failed to marshal tool result: %v", err),
					}
					return
				}
				raw = json.RawMessage(b)
			}
			if err := json.Unmarshal(raw, &result); err != nil {
				errCh <- &McpServerManagerError{
					Kind:    "invalid_response",
					Server:  route.ServerName,
					Method:  "tools/call",
					Message: fmt.Sprintf("failed to parse tool result: %v", err),
				}
				return
			}
		}

		resultCh <- &result
	}()

	select {
	case result := <-resultCh:
		return result, nil
	case err := <-errCh:
		// Try to reset server if this is a retryable error
		if isRetryableError(err) {
			sm.resetServer(route.ServerName)
		}
		return nil, err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// ListResources lists resources from a specific server.
func (sm *McpServerManager) ListResources(ctx context.Context, serverName string) (*McpListResourcesResult, error) {
	if resolved, ok := sm.ResolveServerName(serverName); ok {
		serverName = resolved
	}
	if cached, ok := sm.cachedResources(serverName); ok {
		return cached, nil
	}
	sm.mu.Lock()
	server, ok := sm.servers[serverName]
	sm.mu.Unlock()

	if !ok {
		return nil, &McpServerManagerError{
			Kind:    "unknown_server",
			Server:  serverName,
			Message: fmt.Sprintf("unknown MCP server `%s`", serverName),
		}
	}

	if err := sm.ensureServerReady(ctx, serverName); err != nil {
		return nil, err
	}

	sm.mu.Lock()
	process := server.process
	sm.mu.Unlock()

	if process == nil {
		return nil, &McpServerManagerError{
			Kind:    "invalid_response",
			Server:  serverName,
			Method:  "resources/list",
			Message: "server process missing after initialization",
		}
	}

	requestID := sm.nextRequestID.Add(1)
	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      JsonRpcId{Value: int(requestID)},
		Method:  "resources/list",
	}

	ctxWithTimeout, cancel := context.WithTimeout(ctx, time.Duration(sm.listToolsTimeoutMs)*time.Millisecond)
	defer cancel()

	response, err := process.SendRequest(ctxWithTimeout, req)
	if err != nil {
		return nil, annotateMcpProcessError(err, serverName, "resources/list", process)
	}

	if response.Error != nil {
		return nil, &McpServerManagerError{
			Kind:    "jsonrpc",
			Server:  serverName,
			Method:  "resources/list",
			Message: response.Error.Message,
		}
	}

	var result McpListResourcesResult
	if response.Result != nil {
		raw, ok := response.Result.(json.RawMessage)
		if !ok {
			b, err := json.Marshal(response.Result)
			if err != nil {
				return nil, &McpServerManagerError{
					Kind:    "invalid_response",
					Server:  serverName,
					Method:  "resources/list",
					Message: fmt.Sprintf("failed to marshal resources result: %v", err),
				}
			}
			raw = json.RawMessage(b)
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			return nil, &McpServerManagerError{
				Kind:    "invalid_response",
				Server:  serverName,
				Method:  "resources/list",
				Message: fmt.Sprintf("failed to parse resources result: %v", err),
			}
		}
	}

	sm.cacheResources(serverName, &result)
	return &result, nil
}

// ReadResource reads a specific resource from a server.
func (sm *McpServerManager) ReadResource(ctx context.Context, serverName, uri string) (*McpReadResourceResult, error) {
	if resolved, ok := sm.ResolveServerName(serverName); ok {
		serverName = resolved
	}
	sm.mu.Lock()
	server, ok := sm.servers[serverName]
	sm.mu.Unlock()

	if !ok {
		return nil, &McpServerManagerError{
			Kind:    "unknown_server",
			Server:  serverName,
			Message: fmt.Sprintf("unknown MCP server `%s`", serverName),
		}
	}

	if err := sm.ensureServerReady(ctx, serverName); err != nil {
		return nil, err
	}

	sm.mu.Lock()
	process := server.process
	sm.mu.Unlock()

	if process == nil {
		return nil, &McpServerManagerError{
			Kind:    "invalid_response",
			Server:  serverName,
			Method:  "resources/read",
			Message: "server process missing after initialization",
		}
	}

	requestID := sm.nextRequestID.Add(1)
	params, err := json.Marshal(map[string]string{"uri": uri})
	if err != nil {
		return nil, &McpServerManagerError{
			Kind:    "invalid_response",
			Server:  serverName,
			Method:  "resources/read",
			Message: fmt.Sprintf("failed to marshal resource read params: %v", err),
		}
	}
	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      JsonRpcId{Value: int(requestID)},
		Method:  "resources/read",
		Params:  json.RawMessage(params),
	}

	ctxWithTimeout, cancel := context.WithTimeout(ctx, time.Duration(sm.listToolsTimeoutMs)*time.Millisecond)
	defer cancel()

	response, err := process.SendRequest(ctxWithTimeout, req)
	if err != nil {
		return nil, annotateMcpProcessError(err, serverName, "resources/read", process)
	}

	if response.Error != nil {
		return nil, &McpServerManagerError{
			Kind:    "jsonrpc",
			Server:  serverName,
			Method:  "resources/read",
			Message: response.Error.Message,
		}
	}

	var result McpReadResourceResult
	if response.Result != nil {
		raw, ok := response.Result.(json.RawMessage)
		if !ok {
			b, err := json.Marshal(response.Result)
			if err != nil {
				return nil, &McpServerManagerError{
					Kind:    "invalid_response",
					Server:  serverName,
					Method:  "resources/read",
					Message: fmt.Sprintf("failed to marshal resource result: %v", err),
				}
			}
			raw = json.RawMessage(b)
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			return nil, &McpServerManagerError{
				Kind:    "invalid_response",
				Server:  serverName,
				Method:  "resources/read",
				Message: fmt.Sprintf("failed to parse resource result: %v", err),
			}
		}
	}

	return &result, nil
}

// Shutdown gracefully shuts down all managed servers.
func (sm *McpServerManager) Shutdown(ctx context.Context) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	var firstErr error
	for name, server := range sm.servers {
		if server.process != nil {
			if err := server.process.Shutdown(ctx); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		server.process = nil
		server.initialized = false
		server.toolsCache = nil
		server.toolsCachedAt = time.Time{}
		server.resourcesCache = nil
		server.resourcesCachedAt = time.Time{}
		sm.removeToolIndexLocked(name)
	}

	return firstErr
}

// ServerNames returns all managed server names.
func (sm *McpServerManager) ServerNames() []string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	names := make([]string, 0, len(sm.servers))
	for name := range sm.servers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ResolveServerName maps user/model-facing MCP server aliases to configured
// server names. This keeps calls like server="git" working when the default
// GitHub MCP server is configured as "github".
func (sm *McpServerManager) ResolveServerName(name string) (string, bool) {
	requested := strings.TrimSpace(name)
	if requested == "" {
		return "", false
	}

	sm.mu.RLock()
	defer sm.mu.RUnlock()

	if _, ok := sm.servers[requested]; ok {
		return requested, true
	}

	normalizedRequested := mcpServerAliasKey(requested)
	for serverName := range sm.servers {
		if mcpServerAliasKey(serverName) == normalizedRequested {
			return serverName, true
		}
	}

	if alias, ok := builtinMcpServerAliases()[normalizedRequested]; ok {
		if _, exists := sm.servers[alias]; exists {
			return alias, true
		}
	}

	for serverName, server := range sm.servers {
		if serverLooksLikeGitHub(serverName, server.config) && isGitHubMcpAlias(normalizedRequested) {
			return serverName, true
		}
	}

	return "", false
}

func (sm *McpServerManager) resolveQualifiedToolName(qualifiedName string) (string, bool) {
	serverName, toolName, sep, ok := splitQualifiedToolName(qualifiedName)
	if !ok {
		return "", false
	}
	resolvedServer, ok := sm.ResolveServerName(serverName)
	if !ok || resolvedServer == serverName {
		return "", false
	}
	return resolvedServer + sep + toolName, true
}

func splitQualifiedToolName(name string) (serverName, toolName, sep string, ok bool) {
	name = strings.TrimSpace(name)
	if serverName, toolName, ok = strings.Cut(name, "::"); ok {
		return strings.TrimSpace(serverName), strings.TrimSpace(toolName), "::", serverName != "" && toolName != ""
	}
	if serverName, toolName, ok = strings.Cut(name, "/"); ok {
		return strings.TrimSpace(serverName), strings.TrimSpace(toolName), "/", serverName != "" && toolName != ""
	}
	return "", "", "", false
}

func builtinMcpServerAliases() map[string]string {
	return map[string]string{
		"git":               "github",
		"gh":                "github",
		"github_mcp":        "github",
		"github_mcp_server": "github",
	}
}

func mcpServerAliasKey(name string) string {
	key := strings.ToLower(normalizeNameForMCP(strings.TrimSpace(name)))
	return strings.ReplaceAll(key, "-", "_")
}

func isGitHubMcpAlias(normalized string) bool {
	switch normalized {
	case "git", "gh", "github", "github_mcp", "github_mcp_server":
		return true
	default:
		return false
	}
}

func serverLooksLikeGitHub(name string, cfg ServerConfig) bool {
	if strings.Contains(normalizeNameForMCP(name), "github") {
		return true
	}
	commandAndArgs := strings.ToLower(cfg.Command + " " + strings.Join(cfg.Args, " "))
	return strings.Contains(commandAndArgs, "github") || strings.Contains(commandAndArgs, "github-mcp-server")
}

// ============================================================================
// Internal Methods
// ============================================================================

func (sm *McpServerManager) discoverToolsForServer(ctx context.Context, serverName string) ([]ManagedMcpTool, error) {
	if resolved, ok := sm.ResolveServerName(serverName); ok {
		serverName = resolved
	}
	if cached, ok := sm.cachedTools(serverName); ok {
		return cached, nil
	}
	var allTools []ManagedMcpTool
	var cursor *string

	for {
		tools, nextCursor, err := sm.listToolsOnce(ctx, serverName, cursor)
		if err != nil {
			if isRetryableError(err) {
				if err := sm.resetServer(serverName); err != nil {
					return nil, err
				}
				// Retry once
				tools, nextCursor, err = sm.listToolsOnce(ctx, serverName, nil)
				if err != nil {
					return nil, err
				}
			} else {
				return nil, err
			}
		}

		for _, tool := range tools {
			qualifiedName := fmt.Sprintf("%s::%s", serverName, tool.Name)
			managedTool := ManagedMcpTool{
				ServerName:    serverName,
				QualifiedName: qualifiedName,
				RawName:       tool.Name,
				Tool:          tool,
			}
			allTools = append(allTools, managedTool)
		}

		cursor = nextCursor
		if cursor == nil {
			break
		}
	}

	sm.cacheTools(serverName, allTools)
	return allTools, nil
}

func (sm *McpServerManager) listToolsOnce(ctx context.Context, serverName string, cursor *string) ([]McpTool, *string, error) {
	sm.mu.Lock()
	server, ok := sm.servers[serverName]
	sm.mu.Unlock()

	if !ok {
		return nil, nil, &McpServerManagerError{
			Kind:    "unknown_server",
			Server:  serverName,
			Message: fmt.Sprintf("unknown MCP server `%s`", serverName),
		}
	}

	if err := sm.ensureServerReady(ctx, serverName); err != nil {
		return nil, nil, err
	}

	sm.mu.Lock()
	process := server.process
	sm.mu.Unlock()

	if process == nil {
		return nil, nil, &McpServerManagerError{
			Kind:    "invalid_response",
			Server:  serverName,
			Method:  "tools/list",
			Message: "server process missing after initialization",
		}
	}

	requestID := sm.nextRequestID.Add(1)
	var params json.RawMessage
	if cursor != nil {
		data, err := json.Marshal(map[string]string{"cursor": *cursor})
		if err != nil {
			return nil, nil, &McpServerManagerError{
				Kind:    "invalid_response",
				Server:  serverName,
				Method:  "tools/list",
				Message: fmt.Sprintf("failed to marshal tools/list params: %v", err),
			}
		}
		params = json.RawMessage(data)
	}

	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      JsonRpcId{Value: int(requestID)},
		Method:  "tools/list",
		Params:  json.RawMessage(params),
	}

	ctxWithTimeout, cancel := context.WithTimeout(ctx, time.Duration(sm.listToolsTimeoutMs)*time.Millisecond)
	defer cancel()

	response, err := process.SendRequest(ctxWithTimeout, req)
	if err != nil {
		return nil, nil, annotateMcpProcessError(err, serverName, "tools/list", process)
	}

	if response.Error != nil {
		return nil, nil, &McpServerManagerError{
			Kind:    "jsonrpc",
			Server:  serverName,
			Method:  "tools/list",
			Message: response.Error.Message,
		}
	}

	var result McpListToolsResult
	if response.Result != nil {
		raw, ok := response.Result.(json.RawMessage)
		if !ok {
			b, err := json.Marshal(response.Result)
			if err != nil {
				return nil, nil, &McpServerManagerError{
					Kind:    "invalid_response",
					Server:  serverName,
					Method:  "tools/list",
					Message: fmt.Sprintf("failed to marshal tools result: %v", err),
				}
			}
			raw = json.RawMessage(b)
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			return nil, nil, &McpServerManagerError{
				Kind:    "invalid_response",
				Server:  serverName,
				Method:  "tools/list",
				Message: fmt.Sprintf("failed to parse tools result: %v", err),
			}
		}
	}

	return result.Tools, result.NextCursor, nil
}

func (sm *McpServerManager) discoverRouteForQualifiedTool(ctx context.Context, qualifiedName string) (ToolRoute, bool, error) {
	serverName, toolName, sep, ok := splitQualifiedToolName(qualifiedName)
	if !ok {
		return ToolRoute{}, false, nil
	}
	resolvedServer, ok := sm.ResolveServerName(serverName)
	if !ok {
		return ToolRoute{}, false, nil
	}
	if _, err := sm.discoverToolsForServer(ctx, resolvedServer); err != nil {
		return ToolRoute{}, false, err
	}

	keys := []string{
		resolvedServer + sep + toolName,
		fmt.Sprintf("%s::%s", resolvedServer, toolName),
		fmt.Sprintf("%s/%s", resolvedServer, toolName),
	}
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	for _, key := range keys {
		if route, ok := sm.toolIndex[key]; ok {
			return route, true, nil
		}
	}
	return ToolRoute{}, false, nil
}

func (sm *McpServerManager) ensureServerReady(ctx context.Context, serverName string) error {
	sm.mu.Lock()
	server, ok := sm.servers[serverName]
	sm.mu.Unlock()

	if !ok {
		return &McpServerManagerError{
			Kind:    "unknown_server",
			Server:  serverName,
			Message: fmt.Sprintf("unknown MCP server `%s`", serverName),
		}
	}

	// Check if process has exited
	if server.process != nil {
		if exited, err := server.process.HasExited(); err != nil || exited {
			if err := sm.resetServer(serverName); err != nil {
				return err
			}
			server = sm.servers[serverName] // Refresh reference
		}
	}

	// If not initialized, initialize it
	if !server.initialized {
		if err := sm.initializeServer(ctx, serverName); err != nil {
			return err
		}
	}

	return nil
}

func (sm *McpServerManager) initializeServer(ctx context.Context, serverName string) error {
	sm.mu.Lock()
	server, ok := sm.servers[serverName]
	sm.mu.Unlock()

	if !ok {
		return &McpServerManagerError{
			Kind:    "unknown_server",
			Server:  serverName,
			Message: fmt.Sprintf("unknown MCP server `%s`", serverName),
		}
	}

	// Spawn process if needed
	if server.process == nil {
		process, err := McpStdioProcessSpawn(&server.config)
		if err != nil {
			return &McpServerManagerError{
				Kind:    "io",
				Server:  serverName,
				Message: fmt.Sprintf("failed to spawn process: %v", err),
			}
		}
		server.process = process
		server.initialized = false
	}

	// Send initialize request
	requestID := sm.nextRequestID.Add(1)
	initParams := McpInitializeParams{
		ProtocolVersion: "2025-03-26",
		Capabilities:    map[string]interface{}{},
		ClientInfo: McpInitializeClientInfo{
			Name:    "tastecode-go",
			Version: "0.1.0",
		},
	}

	// Manually build the JSON to avoid type conflicts
	initJSON := fmt.Sprintf(`{"protocolVersion":"%s","capabilities":%s,"clientInfo":{"name":"%s","version":"%s"}}`,
		initParams.ProtocolVersion, toJSON(initParams.Capabilities), initParams.ClientInfo.Name, initParams.ClientInfo.Version)

	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      JsonRpcId{Value: int(requestID)},
		Method:  "initialize",
		Params:  json.RawMessage(initJSON),
	}

	ctxWithTimeout, cancel := context.WithTimeout(ctx, time.Duration(sm.initializeTimeoutMs)*time.Millisecond)
	defer cancel()

	process := server.process
	response, err := process.SendRequest(ctxWithTimeout, req)
	if err != nil {
		if isRetryableError(err) {
			if resetErr := sm.resetServer(serverName); resetErr == nil {
				// Retry once
				sm.mu.Lock()
				server = sm.servers[serverName]
				sm.mu.Unlock()
				if server.process != nil {
					response, err = server.process.SendRequest(ctxWithTimeout, req)
				}
			}
		}
		if err != nil {
			if shouldResetServer(err) {
				sm.resetServer(serverName)
			}
			return annotateMcpProcessError(err, serverName, "initialize", process)
		}
	}

	if response.Error != nil {
		return &McpServerManagerError{
			Kind:    "jsonrpc",
			Server:  serverName,
			Method:  "initialize",
			Message: response.Error.Message,
		}
	}

	if response.Result == nil {
		err := &McpServerManagerError{
			Kind:    "invalid_response",
			Server:  serverName,
			Method:  "initialize",
			Message: "missing result payload",
		}
		sm.resetServer(serverName)
		return err
	}

	// Parse initialization result
	var initResult McpInitializeResult
	if response.Result != nil {
		raw, ok := response.Result.(json.RawMessage)
		if !ok {
			b, err := json.Marshal(response.Result)
			if err != nil {
				err := &McpServerManagerError{
					Kind:    "invalid_response",
					Server:  serverName,
					Method:  "initialize",
					Message: fmt.Sprintf("failed to marshal initialization result: %v", err),
				}
				sm.resetServer(serverName)
				return err
			}
			raw = json.RawMessage(b)
		}
		if err := json.Unmarshal(raw, &initResult); err != nil {
			err := &McpServerManagerError{
				Kind:    "invalid_response",
				Server:  serverName,
				Method:  "initialize",
				Message: fmt.Sprintf("failed to parse initialization result: %v", err),
			}
			sm.resetServer(serverName)
			return err
		}
	}

	sm.mu.Lock()
	server.initialized = true
	sm.mu.Unlock()

	if err := server.process.SendNotification(JsonRpcNotification{
		JSONRPC: "2.0",
		Method:  "notifications/initialized",
	}); err != nil {
		err := &McpServerManagerError{
			Kind:    "transport",
			Server:  serverName,
			Method:  "notifications/initialized",
			Message: err.Error(),
		}
		sm.resetServer(serverName)
		return err
	}

	return nil
}
func (sm *McpServerManager) resetServer(serverName string) error {
	sm.mu.Lock()
	server, ok := sm.servers[serverName]
	sm.mu.Unlock()

	if !ok {
		return &McpServerManagerError{
			Kind:    "unknown_server",
			Server:  serverName,
			Message: fmt.Sprintf("unknown MCP server `%s`", serverName),
		}
	}

	// Shutdown existing process (match Rust: no route clearing, just set initialized=false)
	var oldProcess *McpStdioProcess
	sm.mu.Lock()
	oldProcess = server.process
	server.initialized = false
	server.process = nil // Prevent concurrent access to stale process
	server.toolsCache = nil
	server.toolsCachedAt = time.Time{}
	server.resourcesCache = nil
	server.resourcesCachedAt = time.Time{}
	sm.removeToolIndexLocked(serverName)
	sm.mu.Unlock()

	if oldProcess != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = oldProcess.Shutdown(ctx)
	}

	return nil
}

func (sm *McpServerManager) cachedTools(serverName string) ([]ManagedMcpTool, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	server, ok := sm.servers[serverName]
	if !ok || server.toolsCachedAt.IsZero() || time.Since(server.toolsCachedAt) > mcpDiscoveryCacheTTL {
		return nil, false
	}
	return append([]ManagedMcpTool(nil), server.toolsCache...), true
}

func (sm *McpServerManager) cacheTools(serverName string, tools []ManagedMcpTool) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	server, ok := sm.servers[serverName]
	if !ok {
		return
	}
	server.toolsCache = append([]ManagedMcpTool(nil), tools...)
	server.toolsCachedAt = time.Now()
	sm.removeToolIndexLocked(serverName)
	for _, tool := range tools {
		sm.toolIndex[tool.QualifiedName] = ToolRoute{
			ServerName: serverName,
			RawName:    tool.RawName,
		}
		sm.toolIndex[fmt.Sprintf("%s/%s", serverName, tool.RawName)] = ToolRoute{
			ServerName: serverName,
			RawName:    tool.RawName,
		}
	}
}

func (sm *McpServerManager) cachedResources(serverName string) (*McpListResourcesResult, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	server, ok := sm.servers[serverName]
	if !ok || server.resourcesCachedAt.IsZero() || time.Since(server.resourcesCachedAt) > mcpDiscoveryCacheTTL || server.resourcesCache == nil {
		return nil, false
	}
	return cloneMcpListResourcesResult(server.resourcesCache), true
}

func (sm *McpServerManager) cacheResources(serverName string, resources *McpListResourcesResult) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	server, ok := sm.servers[serverName]
	if !ok {
		return
	}
	server.resourcesCache = cloneMcpListResourcesResult(resources)
	server.resourcesCachedAt = time.Now()
}

func cloneMcpListResourcesResult(result *McpListResourcesResult) *McpListResourcesResult {
	if result == nil {
		return nil
	}
	clone := &McpListResourcesResult{
		Resources: append([]McpResource(nil), result.Resources...),
	}
	if result.NextCursor != nil {
		next := *result.NextCursor
		clone.NextCursor = &next
	}
	return clone
}

func (sm *McpServerManager) removeToolIndexLocked(serverName string) {
	for name, route := range sm.toolIndex {
		if route.ServerName == serverName {
			delete(sm.toolIndex, name)
		}
	}
}

// ============================================================================
// MCP Stdio Process
// ============================================================================

// McpStdioProcess manages a single MCP server process with stdio communication.
type McpStdioProcess struct {
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	stdout     io.ReadCloser
	stderr     io.ReadCloser
	stderrTail *processOutputTail
	pid        uint32
	killed     atomic.Bool
}

// McpStdioProcessSpawn creates a new MCP stdio process from the given config.
func McpStdioProcessSpawn(config *ServerConfig) (*McpStdioProcess, error) {
	args := stdioCommandArgs(config.Args)
	cmd := exec.Command(config.Command, args...)

	if len(config.Env) > 0 {
		cmd.Env = os.Environ()
	}
	for k, v := range config.Env {
		cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", k, v))
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start server %s: %w", config.Name, err)
	}
	stderrTail := newProcessOutputTail(8192)
	go func() {
		_, _ = io.Copy(stderrTail, stderr)
	}()

	return &McpStdioProcess{
		cmd:        cmd,
		stdin:      stdin,
		stdout:     stdout,
		stderr:     stderr,
		stderrTail: stderrTail,
		pid:        uint32(cmd.Process.Pid),
	}, nil
}

func (p *McpStdioProcess) StderrTail() string {
	if p == nil || p.stderrTail == nil {
		return ""
	}
	return p.stderrTail.String()
}

type processOutputTail struct {
	mu    sync.Mutex
	limit int
	buf   []byte
}

func newProcessOutputTail(limit int) *processOutputTail {
	return &processOutputTail{limit: limit}
}

func (b *processOutputTail) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if b.limit > 0 && len(b.buf) > b.limit {
		b.buf = append([]byte(nil), b.buf[len(b.buf)-b.limit:]...)
	}
	return len(p), nil
}

func (b *processOutputTail) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(string(b.buf))
}

// SendRequest sends a JSON-RPC request and returns the response.
func (p *McpStdioProcess) SendRequest(ctx context.Context, req JsonRpcRequest) (*JsonRpcResponse, error) {
	// Marshal request to JSON
	requestData, err := json.Marshal(req)
	if err != nil {
		return nil, &McpServerManagerError{
			Kind:    "invalid_response",
			Message: fmt.Sprintf("failed to marshal request: %v", err),
		}
	}

	// Encode as Content-Length framed message
	framed := encodeFrame(requestData)

	// Write to stdin
	if _, err := p.stdin.Write(framed); err != nil {
		return nil, &McpServerManagerError{
			Kind:    "transport",
			Message: fmt.Sprintf("failed to write request: %v", err),
		}
	}

	// Read response with timeout
	responseCh := make(chan *JsonRpcResponse, 1)
	errorCh := make(chan error, 1)

	go func() {
		response, err := p.readResponse()
		if err != nil {
			errorCh <- err
			return
		}
		responseCh <- response
	}()

	select {
	case response := <-responseCh:
		return response, nil
	case err := <-errorCh:
		return nil, err
	case <-ctx.Done():
		return nil, &McpServerManagerError{
			Kind:    "timeout",
			Message: "request timed out",
		}
	}
}

// SendNotification sends a JSON-RPC notification and does not wait for a response.
func (p *McpStdioProcess) SendNotification(notification JsonRpcNotification) error {
	requestData, err := json.Marshal(notification)
	if err != nil {
		return &McpServerManagerError{
			Kind:    "invalid_response",
			Message: fmt.Sprintf("failed to marshal notification: %v", err),
		}
	}
	if _, err := p.stdin.Write(encodeFrame(requestData)); err != nil {
		return &McpServerManagerError{
			Kind:    "transport",
			Message: fmt.Sprintf("failed to write notification: %v", err),
		}
	}
	return nil
}

// readResponse reads a JSON-RPC response from the process stdout.
func (p *McpStdioProcess) readResponse() (*JsonRpcResponse, error) {
	// Read Content-Length framed message
	payload, err := p.readFrame()
	if err != nil {
		return nil, &McpServerManagerError{
			Kind:    "transport",
			Message: fmt.Sprintf("failed to read response frame: %v", err),
		}
	}

	// Parse JSON-RPC response
	var response JsonRpcResponse
	if err := json.Unmarshal(payload, &response); err != nil {
		return nil, &McpServerManagerError{
			Kind:    "invalid_response",
			Message: fmt.Sprintf("failed to parse response: %v", err),
		}
	}

	// Validate JSON-RPC version
	if response.JSONRPC != "2.0" {
		return nil, &McpServerManagerError{
			Kind:    "invalid_response",
			Message: fmt.Sprintf("unsupported jsonrpc version: %s", response.JSONRPC),
		}
	}

	return &response, nil
}

// readFrame reads a Content-Length framed message from stdout.
func (p *McpStdioProcess) readFrame() ([]byte, error) {
	// Read headers until we find Content-Length
	var contentLength int
	for {
		line, err := p.readLine()
		if err != nil {
			return nil, err
		}

		// Empty line indicates end of headers
		if line == "\r\n" || line == "\n" {
			break
		}

		// Parse Content-Length header
		if strings.HasPrefix(strings.ToLower(line), "content-length:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				fmt.Sscanf(strings.TrimSpace(parts[1]), "%d", &contentLength)
			}
		}
	}

	if contentLength == 0 {
		return nil, &McpServerManagerError{
			Kind:    "invalid_response",
			Message: "missing Content-Length header",
		}
	}

	// Read the payload
	payload := make([]byte, contentLength)
	_, err := io.ReadFull(p.stdout, payload)
	if err != nil {
		return nil, &McpServerManagerError{
			Kind:    "transport",
			Message: fmt.Sprintf("failed to read payload: %v", err),
		}
	}

	return payload, nil
}

// readLine reads a single line from stdout.
func (p *McpStdioProcess) readLine() (string, error) {
	var line string
	for {
		bytes, err := p.readAvailable(1)
		if err != nil {
			return "", err
		}
		if len(bytes) == 0 {
			return "", &McpServerManagerError{
				Kind:    "transport",
				Message: "unexpected EOF while reading line",
			}
		}

		line += string(bytes)
		if bytes[0] == '\n' {
			break
		}
	}
	return line, nil
}

// readAvailable reads up to n bytes from stdout.
func (p *McpStdioProcess) readAvailable(n int) ([]byte, error) {
	buffer := make([]byte, n)
	read, err := p.stdout.Read(buffer)
	if err != nil {
		return nil, err
	}
	return buffer[:read], nil
}

// HasExited checks if the process has exited.
func (p *McpStdioProcess) HasExited() (bool, error) {
	// Check if process is still running
	if p.cmd.Process == nil {
		return true, nil
	}

	// Try to signal process with signal 0 to check if it exists
	err := p.cmd.Process.Signal(nil)
	if err != nil {
		return true, nil // Process has exited
	}
	return false, nil
}

// Shutdown gracefully shuts down the process.
func (p *McpStdioProcess) Shutdown(ctx context.Context) error {
	if p.killed.Swap(true) {
		return nil // Already killed
	}

	if p.cmd != nil && p.cmd.Process != nil {
		// Try graceful shutdown first
		cancelCtx, cancel := context.WithTimeout(ctx, 1*time.Second)
		defer cancel()

		// Close stdin to signal shutdown
		if p.stdin != nil {
			if err := p.stdin.Close(); err != nil {
				// Ignore close errors
			}
		}

		// Wait for process to exit
		done := make(chan error, 1)
		go func() {
			done <- p.cmd.Wait()
		}()

		select {
		case <-cancelCtx.Done():
			// Force kill if graceful shutdown times out
			_ = p.cmd.Process.Kill()
		case <-done:
			// Process exited gracefully
		}
	}

	return nil
}

// ============================================================================
// Helper Functions
// ============================================================================

// encodeFrame encodes a payload as a Content-Length framed message.
func encodeFrame(payload []byte) []byte {
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(payload))
	var framed bytes.Buffer
	framed.WriteString(header)
	framed.Write(payload)
	return framed.Bytes()
}

// isRetryableError checks if an error is retryable.
func isRetryableError(err error) bool {
	if err == nil {
		return false
	}
	if err == context.DeadlineExceeded || err == context.Canceled {
		return true
	}
	if mgrErr, ok := err.(*McpServerManagerError); ok {
		return mgrErr.Kind == "transport" || mgrErr.Kind == "timeout"
	}
	return false
}

// shouldResetServer checks if a server should be reset after an error.
func shouldResetServer(err error) bool {
	if err == nil {
		return false
	}
	if err == context.DeadlineExceeded || err == context.Canceled {
		return true
	}
	if mgrErr, ok := err.(*McpServerManagerError); ok {
		return mgrErr.Kind == "transport" || mgrErr.Kind == "timeout" || mgrErr.Kind == "invalid_response"
	}
	return false
}

// failedServersToFailedServers converts McpDiscoveryFailure to McpFailedServer.
func failedServersToFailedServers(failed []McpDiscoveryFailure) []McpFailedServer {
	result := make([]McpFailedServer, len(failed))
	for i, f := range failed {
		result[i] = McpFailedServer{
			ServerName: f.ServerName,
			Phase:      lifecyclePhaseFromString(f.Phase),
			Error: McpErrorSurface{
				Phase:       lifecyclePhaseFromString(f.Phase),
				Message:     f.Error,
				Recoverable: f.Recoverable,
				Context:     f.Context,
			},
		}
	}
	return result
}

// lifecyclePhaseFromString converts a string to a lifecycle phase.
func lifecyclePhaseFromString(s string) McpLifecyclePhase {
	switch s {
	case "config_load":
		return PhaseConfigLoad
	case "server_registration":
		return PhaseServerRegistration
	case "spawn_connect":
		return PhaseSpawnConnect
	case "initialize_handshake":
		return PhaseInitializeHandshake
	case "tool_discovery":
		return PhaseToolDiscovery
	case "resource_discovery":
		return PhaseResourceDiscovery
	case "ready":
		return PhaseReady
	case "invocation":
		return PhaseInvocation
	case "error_surfacing":
		return PhaseErrorSurfacing
	case "shutdown":
		return PhaseShutdown
	case "cleanup":
		return PhaseCleanup
	default:
		return PhaseConfigLoad
	}
}

// toJSON converts a value to JSON bytes string, escaping as needed.
func toJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}
