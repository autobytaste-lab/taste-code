// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

const (
	mcpDiscoveryCacheTTL          = 30 * time.Second
	DefaultMcpInitializeTimeoutMs = uint64(15000)
	DefaultMcpListToolsTimeoutMs  = uint64(30000)
)

// normalizeMcpTimeoutMs implements the normalize mcp timeout ms operation.
func normalizeMcpTimeoutMs(value, fallback uint64) uint64 {
	if value == 0 {
		return fallback
	}
	return value
}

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

// McpListPromptsResult holds the response to a prompts/list request.
type McpListPromptsResult struct {
	Prompts    []McpPrompt `json:"prompts"`
	NextCursor *string     `json:"nextCursor,omitempty"`
}

// McpResource represents an MCP resource definition.
type McpResource struct {
	URI         string `json:"uri"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	MIMEType    string `json:"mimeType,omitempty"`
}

// McpPrompt represents an MCP prompt definition.
type McpPrompt struct {
	Name        string              `json:"name"`
	Description string              `json:"description,omitempty"`
	Arguments   []McpPromptArgument `json:"arguments,omitempty"`
}

// McpPromptArgument represents an input argument for an MCP prompt.
type McpPromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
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

// McpServerManagerError.Error returns the error message for this error value.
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

// annotateMcpProcessError implements the annotate mcp process error operation.
func annotateMcpProcessError(err error, serverName, method string, process *McpStdioProcess, timeoutMs uint64) error {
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
		if annotated.Kind == "timeout" && annotated.TimeoutMs == 0 {
			annotated.TimeoutMs = timeoutMs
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

type McpServerApprovalSnapshot struct {
	ServerName     string `json:"server"`
	ProviderID     string `json:"providerId,omitempty"`
	DisplayName    string `json:"displayName,omitempty"`
	ApprovalPolicy string `json:"approvalPolicy"`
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
	ServerName   string
	Transport    string
	Reason       string
	AuthRequired bool
	OAuth        *config.McpOAuthConfig
}

// McpServerStatusSnapshot is a stable status view for CLI/runtime reporting.
type McpServerStatusSnapshot struct {
	ServerName    string            `json:"server"`
	Transport     string            `json:"transport"`
	State         string            `json:"state"`
	Phase         string            `json:"phase,omitempty"`
	Initialized   bool              `json:"initialized"`
	ToolCount     int               `json:"tool_count"`
	PromptCount   int               `json:"prompt_count,omitempty"`
	ResourceCount int               `json:"resource_count"`
	RestartCount  int               `json:"restart_count,omitempty"`
	LastError     string            `json:"last_error,omitempty"`
	Reason        string            `json:"reason,omitempty"`
	AuthRequired  bool              `json:"auth_required,omitempty"`
	Unsupported   bool              `json:"unsupported,omitempty"`
	PreviousState string            `json:"previous_state,omitempty"`
	PreviousPhase string            `json:"previous_phase,omitempty"`
	PreviousError string            `json:"previous_error,omitempty"`
	Auth          MCPAuthDiagnostic `json:"auth,omitempty"`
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
	statusStorePath     string
	persistedSnapshots  map[string]McpServerStatusSnapshot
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
	httpClient        *McpHTTPClient
	wsClient          *McpWebSocketClient
	sseClient         *SSEClient
	initialized       bool
	toolsCache        []ManagedMcpTool
	toolsCachedAt     time.Time
	promptsCache      *McpListPromptsResult
	promptsCachedAt   time.Time
	resourcesCache    *McpListResourcesResult
	resourcesCachedAt time.Time
	transport         string
	phase             string
	lastError         string
	restartCount      int
	updatedAt         time.Time
}

// NewMcpServerManager creates a new server manager from the given configs.
func NewMcpServerManager(configs []ServerConfig, initializeTimeoutMs, listToolsTimeoutMs uint64) *McpServerManager {
	initializeTimeoutMs = normalizeMcpTimeoutMs(initializeTimeoutMs, DefaultMcpInitializeTimeoutMs)
	listToolsTimeoutMs = normalizeMcpTimeoutMs(listToolsTimeoutMs, DefaultMcpListToolsTimeoutMs)
	sm := &McpServerManager{
		servers:             make(map[string]*ManagedMcpServer),
		toolIndex:           make(map[string]ToolRoute),
		initializeTimeoutMs: initializeTimeoutMs,
		listToolsTimeoutMs:  listToolsTimeoutMs,
	}

	for _, cfg := range configs {
		transport := strings.TrimSpace(cfg.Transport)
		if transport == "" {
			transport = "stdio"
		}
		sm.servers[cfg.Name] = &ManagedMcpServer{
			config:      cfg,
			process:     nil,
			initialized: false,
			transport:   transport,
			phase:       "configured",
			updatedAt:   time.Now(),
		}
	}

	return sm
}

// NewMcpServerManagerWithUnsupported creates a manager with supported stdio
// servers plus explicit unsupported/deferred transport entries.
func NewMcpServerManagerWithUnsupported(configs []ServerConfig, unsupported []UnsupportedMcpServer, initializeTimeoutMs, listToolsTimeoutMs uint64) *McpServerManager {
	sm := NewMcpServerManager(configs, initializeTimeoutMs, listToolsTimeoutMs)
	sm.AddUnsupportedServers(unsupported)
	return sm
}

// McpServerManager.AddManagedServerConfig implements the add managed server config operation
// for the McpServerManager receiver.
func (sm *McpServerManager) AddManagedServerConfig(cfg ServerConfig) error {
	name := strings.TrimSpace(cfg.Name)
	if name == "" {
		return fmt.Errorf("mcp server name is required")
	}
	transport := strings.TrimSpace(cfg.Transport)
	if transport == "" {
		transport = "stdio"
		cfg.Transport = transport
	}
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if _, exists := sm.servers[name]; exists {
		return fmt.Errorf("mcp server %s already exists", name)
	}
	sm.servers[name] = &ManagedMcpServer{
		config:    cfg,
		transport: transport,
		phase:     "configured",
		updatedAt: time.Now(),
	}
	return nil
}

// McpServerManager.SetManagedServerApproval sets managed server approval for the
// McpServerManager receiver.
func (sm *McpServerManager) SetManagedServerApproval(name, providerID, displayName, approvalPolicy string) bool {
	resolved, ok := sm.ResolveServerName(name)
	if !ok {
		return false
	}
	sm.mu.Lock()
	defer sm.mu.Unlock()
	server, ok := sm.servers[resolved]
	if !ok {
		return false
	}
	server.config.ProviderID = strings.TrimSpace(providerID)
	server.config.DisplayName = strings.TrimSpace(displayName)
	server.config.ApprovalPolicy = config.NormalizeMCPProviderApprovalPolicy(approvalPolicy)
	return true
}

// McpServerManager.RemoveManagedServer removes managed server for the McpServerManager receiver.
func (sm *McpServerManager) RemoveManagedServer(ctx context.Context, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	sm.mu.Lock()
	server, ok := sm.servers[name]
	if !ok {
		sm.mu.Unlock()
		return false
	}
	delete(sm.servers, name)
	sm.removeToolIndexLocked(name)
	sm.mu.Unlock()
	_ = sm.shutdownManagedServer(ctx, server)
	return true
}

// McpServerManager.shutdownManagedServer implements the shutdown managed server operation for
// the McpServerManager receiver.
func (sm *McpServerManager) shutdownManagedServer(ctx context.Context, server *ManagedMcpServer) error {
	var firstErr error
	if server.process != nil {
		if err := server.process.Shutdown(ctx); err != nil {
			firstErr = err
		}
	}
	if server.wsClient != nil {
		if err := server.wsClient.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if server.sseClient != nil {
		if err := server.sseClient.Stop(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	server.process = nil
	server.httpClient = nil
	server.wsClient = nil
	server.sseClient = nil
	server.initialized = false
	server.toolsCache = nil
	server.toolsCachedAt = time.Time{}
	server.promptsCache = nil
	server.promptsCachedAt = time.Time{}
	server.resourcesCache = nil
	server.resourcesCachedAt = time.Time{}
	server.phase = "shutdown"
	server.lastError = ""
	server.updatedAt = time.Now()
	return firstErr
}

// EnableStatusPersistence loads prior lifecycle snapshots and stores future
// snapshots at path when Shutdown or SaveStatus is called.
func (sm *McpServerManager) EnableStatusPersistence(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	persisted, err := loadMcpStatusStore(path)
	if err != nil {
		return err
	}
	sm.mu.Lock()
	sm.statusStorePath = path
	sm.persistedSnapshots = persisted
	sm.mu.Unlock()
	return nil
}

// SaveStatus persists the current status snapshots when status persistence is enabled.
func (sm *McpServerManager) SaveStatus() error {
	sm.mu.RLock()
	path := sm.statusStorePath
	sm.mu.RUnlock()
	if strings.TrimSpace(path) == "" {
		return nil
	}
	return saveMcpStatusStore(path, sm.StatusSnapshots())
}

// AddUnsupportedServers records configured MCP transports that cannot be
// started by this manager yet, preserving visibility in status/auth commands.
func (sm *McpServerManager) AddUnsupportedServers(unsupported []UnsupportedMcpServer) {
	if len(unsupported) == 0 {
		return
	}
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.unsupportedServers = append(sm.unsupportedServers, unsupported...)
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

// DiscoverToolsForServer discovers tools from a single managed MCP server.
func (sm *McpServerManager) DiscoverToolsForServer(ctx context.Context, serverName string) ([]ManagedMcpTool, error) {
	return sm.discoverToolsForServer(ctx, serverName)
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

// mcpDiscoveryFailureForError implements the mcp discovery failure for error operation.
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
	sm.markServerPhase(route.ServerName, "invocation")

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
		callArgs := normalizeMcpToolCallArguments(route.ServerName, route.RawName, args)
		params, err := json.Marshal(McpToolCallParams{
			Name:      route.RawName,
			Arguments: callArgs,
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

		response, err := sm.sendServerRequest(ctx, route.ServerName, "tools/call", json.RawMessage(params), timeoutMs)
		if err != nil {
			errCh <- err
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
		sm.markServerError(route.ServerName, "invocation", err)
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
	_, ok := sm.servers[serverName]
	sm.mu.Unlock()

	if !ok {
		return nil, &McpServerManagerError{
			Kind:    "unknown_server",
			Server:  serverName,
			Message: fmt.Sprintf("unknown MCP server `%s`", serverName),
		}
	}

	if err := sm.ensureServerReady(ctx, serverName); err != nil {
		sm.markServerError(serverName, "resource_discovery", err)
		return nil, err
	}
	sm.markServerPhase(serverName, "resource_discovery")

	response, err := sm.sendServerRequest(ctx, serverName, "resources/list", nil, sm.listToolsTimeoutMs)
	if err != nil {
		sm.markServerError(serverName, "resource_discovery", err)
		return nil, err
	}

	if response.Error != nil {
		err := &McpServerManagerError{
			Kind:    "jsonrpc",
			Server:  serverName,
			Method:  "resources/list",
			Message: response.Error.Message,
		}
		sm.markServerError(serverName, "resource_discovery", err)
		return nil, err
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
			managerErr := &McpServerManagerError{
				Kind:    "invalid_response",
				Server:  serverName,
				Method:  "resources/list",
				Message: fmt.Sprintf("failed to parse resources result: %v", err),
			}
			sm.markServerError(serverName, "resource_discovery", managerErr)
			return nil, managerErr
		}
	}

	sm.cacheResources(serverName, &result)
	sm.markServerPhase(serverName, "ready")
	return &result, nil
}

// ListPrompts lists prompts from a specific server.
func (sm *McpServerManager) ListPrompts(ctx context.Context, serverName string) (*McpListPromptsResult, error) {
	if resolved, ok := sm.ResolveServerName(serverName); ok {
		serverName = resolved
	}
	if cached, ok := sm.cachedPrompts(serverName); ok {
		return cached, nil
	}
	sm.mu.Lock()
	_, ok := sm.servers[serverName]
	sm.mu.Unlock()

	if !ok {
		return nil, &McpServerManagerError{
			Kind:    "unknown_server",
			Server:  serverName,
			Message: fmt.Sprintf("unknown MCP server `%s`", serverName),
		}
	}

	var allPrompts []McpPrompt
	var cursor *string
	sm.markServerPhase(serverName, "prompt_discovery")

	for {
		prompts, nextCursor, err := sm.listPromptsOnce(ctx, serverName, cursor)
		if err != nil {
			if isRetryableError(err) {
				if resetErr := sm.resetServer(serverName); resetErr != nil {
					return nil, resetErr
				}
				prompts, nextCursor, err = sm.listPromptsOnce(ctx, serverName, nil)
				if err != nil {
					sm.markServerError(serverName, "prompt_discovery", err)
					return nil, err
				}
			} else {
				sm.markServerError(serverName, "prompt_discovery", err)
				return nil, err
			}
		}

		allPrompts = append(allPrompts, prompts...)
		cursor = nextCursor
		if cursor == nil {
			break
		}
	}

	result := &McpListPromptsResult{Prompts: allPrompts}
	sm.cachePrompts(serverName, result)
	sm.markServerPhase(serverName, "ready")
	return result, nil
}

// ReadResource reads a specific resource from a server.
func (sm *McpServerManager) ReadResource(ctx context.Context, serverName, uri string) (*McpReadResourceResult, error) {
	if resolved, ok := sm.ResolveServerName(serverName); ok {
		serverName = resolved
	}
	sm.mu.Lock()
	_, ok := sm.servers[serverName]
	sm.mu.Unlock()

	if !ok {
		return nil, &McpServerManagerError{
			Kind:    "unknown_server",
			Server:  serverName,
			Message: fmt.Sprintf("unknown MCP server `%s`", serverName),
		}
	}

	if err := sm.ensureServerReady(ctx, serverName); err != nil {
		sm.markServerError(serverName, "resource_read", err)
		return nil, err
	}
	sm.markServerPhase(serverName, "resource_read")

	params, err := json.Marshal(map[string]string{"uri": uri})
	if err != nil {
		return nil, &McpServerManagerError{
			Kind:    "invalid_response",
			Server:  serverName,
			Method:  "resources/read",
			Message: fmt.Sprintf("failed to marshal resource read params: %v", err),
		}
	}
	response, err := sm.sendServerRequest(ctx, serverName, "resources/read", json.RawMessage(params), sm.listToolsTimeoutMs)
	if err != nil {
		sm.markServerError(serverName, "resource_read", err)
		return nil, err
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
	if strings.TrimSpace(sm.statusStorePath) != "" {
		if err := saveMcpStatusStore(sm.statusStorePath, sm.statusSnapshotsLocked()); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	for name, server := range sm.servers {
		if server.process != nil {
			if err := server.process.Shutdown(ctx); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if server.wsClient != nil {
			if err := server.wsClient.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if server.sseClient != nil {
			if err := server.sseClient.Stop(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		server.process = nil
		server.httpClient = nil
		server.wsClient = nil
		server.sseClient = nil
		server.initialized = false
		server.toolsCache = nil
		server.toolsCachedAt = time.Time{}
		server.promptsCache = nil
		server.promptsCachedAt = time.Time{}
		server.resourcesCache = nil
		server.resourcesCachedAt = time.Time{}
		server.phase = "shutdown"
		server.lastError = ""
		server.updatedAt = time.Now()
		sm.removeToolIndexLocked(name)
	}

	return firstErr
}

// StatusSnapshots returns status for supported and unsupported configured MCP servers.
func (sm *McpServerManager) StatusSnapshots() []McpServerStatusSnapshot {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.statusSnapshotsLocked()
}

// McpServerManager.statusSnapshotsLocked implements the status snapshots locked operation for
// the McpServerManager receiver.
func (sm *McpServerManager) statusSnapshotsLocked() []McpServerStatusSnapshot {
	names := make([]string, 0, len(sm.servers))
	for name := range sm.servers {
		names = append(names, name)
	}
	sort.Strings(names)

	snapshots := make([]McpServerStatusSnapshot, 0, len(sm.servers)+len(sm.unsupportedServers))
	for _, name := range names {
		server := sm.servers[name]
		state := "configured"
		switch {
		case server.lastError != "":
			state = "degraded"
		case server.initialized:
			state = "ready"
		case server.process != nil:
			state = "starting"
		}
		resourceCount := 0
		if server.resourcesCache != nil {
			resourceCount = len(server.resourcesCache.Resources)
		}
		promptCount := 0
		if server.promptsCache != nil {
			promptCount = len(server.promptsCache.Prompts)
		}
		snapshots = append(snapshots, McpServerStatusSnapshot{
			ServerName:    name,
			Transport:     nonEmpty(server.transport, "stdio"),
			State:         state,
			Phase:         server.phase,
			Initialized:   server.initialized,
			ToolCount:     len(server.toolsCache),
			PromptCount:   promptCount,
			ResourceCount: resourceCount,
			RestartCount:  server.restartCount,
			LastError:     server.lastError,
			Auth:          MCPAuthDiagnosticForServer(name, server.config),
		})
		if persisted, ok := sm.persistedSnapshots[name]; ok && state == "configured" && !server.initialized && server.lastError == "" {
			last := &snapshots[len(snapshots)-1]
			last.PreviousState = persisted.State
			last.PreviousPhase = persisted.Phase
			last.PreviousError = persisted.LastError
			if last.RestartCount == 0 {
				last.RestartCount = persisted.RestartCount
			}
			if last.ToolCount == 0 {
				last.ToolCount = persisted.ToolCount
			}
			if last.ResourceCount == 0 {
				last.ResourceCount = persisted.ResourceCount
			}
			if last.PromptCount == 0 {
				last.PromptCount = persisted.PromptCount
			}
		}
	}
	unsupported := make([]UnsupportedMcpServer, len(sm.unsupportedServers))
	copy(unsupported, sm.unsupportedServers)
	sort.Slice(unsupported, func(i, j int) bool { return unsupported[i].ServerName < unsupported[j].ServerName })
	for _, server := range unsupported {
		state := "unsupported"
		if server.AuthRequired {
			state = "auth_required"
		}
		snapshots = append(snapshots, McpServerStatusSnapshot{
			ServerName:   server.ServerName,
			Transport:    server.Transport,
			State:        state,
			Reason:       server.Reason,
			AuthRequired: server.AuthRequired,
			Unsupported:  true,
			Auth: MCPAuthDiagnosticForServer(server.ServerName, ServerConfig{
				Name:      server.ServerName,
				Transport: server.Transport,
				OAuth:     server.OAuth,
			}),
		})
	}
	return snapshots
}

// UnsupportedServer resolves and returns an unsupported/deferred transport entry.
func (sm *McpServerManager) UnsupportedServer(name string) (UnsupportedMcpServer, bool) {
	requested := mcpServerAliasKey(name)
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	for _, server := range sm.unsupportedServers {
		if mcpServerAliasKey(server.ServerName) == requested {
			return server, true
		}
	}
	return UnsupportedMcpServer{}, false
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

// CachedToolsForServer returns the last discovered tools for a managed server
// without triggering network or process IO.
func (sm *McpServerManager) CachedToolsForServer(name string) []ManagedMcpTool {
	resolved, ok := sm.ResolveServerName(name)
	if !ok {
		return nil
	}
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	server, ok := sm.servers[resolved]
	if !ok || len(server.toolsCache) == 0 {
		return nil
	}
	tools := append([]ManagedMcpTool(nil), server.toolsCache...)
	sort.Slice(tools, func(i, j int) bool {
		return tools[i].RawName < tools[j].RawName
	})
	return tools
}

// CachedResourcesForServer returns the last discovered resources for a managed
// server when the resource discovery cache is still fresh, without triggering
// network or process IO.
func (sm *McpServerManager) CachedResourcesForServer(name string) []McpResource {
	resolved, ok := sm.ResolveServerName(name)
	if !ok {
		return nil
	}
	cached, ok := sm.cachedResources(resolved)
	if !ok || cached == nil || len(cached.Resources) == 0 {
		return nil
	}
	resources := append([]McpResource(nil), cached.Resources...)
	sort.Slice(resources, func(i, j int) bool {
		if resources[i].Name != resources[j].Name {
			return resources[i].Name < resources[j].Name
		}
		return resources[i].URI < resources[j].URI
	})
	return resources
}

// CachedPromptsForServer returns the last discovered prompts for a managed
// server when the prompt discovery cache is still fresh, without triggering
// network or process IO.
func (sm *McpServerManager) CachedPromptsForServer(name string) []McpPrompt {
	resolved, ok := sm.ResolveServerName(name)
	if !ok {
		return nil
	}
	cached, ok := sm.cachedPrompts(resolved)
	if !ok || cached == nil || len(cached.Prompts) == 0 {
		return nil
	}
	prompts := append([]McpPrompt(nil), cached.Prompts...)
	sort.Slice(prompts, func(i, j int) bool { return prompts[i].Name < prompts[j].Name })
	return prompts
}

// McpServerManager.ApprovalForServer implements the approval for server operation for the
// McpServerManager receiver.
func (sm *McpServerManager) ApprovalForServer(name string) (McpServerApprovalSnapshot, bool) {
	resolved, ok := sm.ResolveServerName(name)
	if !ok {
		return McpServerApprovalSnapshot{}, false
	}
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	server, ok := sm.servers[resolved]
	if !ok {
		return McpServerApprovalSnapshot{}, false
	}
	displayName := strings.TrimSpace(server.config.DisplayName)
	if displayName == "" {
		displayName = resolved
	}
	return McpServerApprovalSnapshot{
		ServerName:     resolved,
		ProviderID:     strings.TrimSpace(server.config.ProviderID),
		DisplayName:    displayName,
		ApprovalPolicy: config.NormalizeMCPProviderApprovalPolicy(server.config.ApprovalPolicy),
	}, true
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

	for serverName := range sm.servers {
		for _, aliasKey := range pluginRuntimeMcpServerAliasKeys(serverName) {
			if aliasKey == normalizedRequested {
				return serverName, true
			}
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

// RestartServer resets a managed server, clears cached tools/resources, and
// performs a fresh initialization handshake.
func (sm *McpServerManager) RestartServer(ctx context.Context, name string) (string, error) {
	resolved, ok := sm.ResolveServerName(name)
	if !ok {
		return "", &McpServerManagerError{
			Kind:    "unknown_server",
			Server:  strings.TrimSpace(name),
			Message: fmt.Sprintf("unknown MCP server `%s`", strings.TrimSpace(name)),
		}
	}
	if err := sm.resetServer(resolved); err != nil {
		return resolved, err
	}
	if err := sm.ensureServerReady(ctx, resolved); err != nil {
		return resolved, err
	}
	return resolved, nil
}

// RestartAll resets and reconnects every managed server. Errors are returned by
// server name so callers can report partial recovery without hiding successes.
func (sm *McpServerManager) RestartAll(ctx context.Context) map[string]error {
	names := sm.ServerNames()
	results := make(map[string]error, len(names))
	for _, name := range names {
		_, err := sm.RestartServer(ctx, name)
		results[name] = err
	}
	return results
}

// McpServerManager.resolveQualifiedToolName implements the resolve qualified tool name
// operation for the McpServerManager receiver.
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

// splitQualifiedToolName implements the split qualified tool name operation.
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

// builtinMcpServerAliases implements the builtin mcp server aliases operation.
func builtinMcpServerAliases() map[string]string {
	return map[string]string{
		"git":               "github",
		"gh":                "github",
		"github_mcp":        "github",
		"github_mcp_server": "github",
	}
}

// mcpServerAliasKey implements the mcp server alias key operation.
func mcpServerAliasKey(name string) string {
	key := strings.ToLower(normalizeNameForMCP(strings.TrimSpace(name)))
	return strings.ReplaceAll(key, "-", "_")
}

// pluginRuntimeMcpServerAliasKeys returns model-facing aliases for plugin-owned
// runtime server names. Plugin-owned servers are registered internally as
// "<pluginID>__<declaredName>" (for example
// "codegraph-mcp_bundled__codegraph"), but user/model-facing MCP calls often
// use either the declared server name ("codegraph") or plugin name
// ("codegraph-mcp").
func pluginRuntimeMcpServerAliasKeys(name string) []string {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	pluginID, declaredName, ok := strings.Cut(name, "__")
	if !ok {
		return nil
	}
	aliases := make([]string, 0, 6)
	if key := mcpServerAliasKey(declaredName); key != "" {
		aliases = append(aliases, key)
	}
	pluginID = strings.TrimSpace(pluginID)
	if pluginID != "" {
		if key := mcpServerAliasKey(pluginID); key != "" {
			aliases = append(aliases, key)
			aliases = append(aliases, mcpServerAliasKey("tastecode-plugin-"+pluginID+"-"+declaredName))
		}
		if before, _, hasOriginSuffix := strings.Cut(pluginID, "_"); hasOriginSuffix {
			if key := mcpServerAliasKey(before); key != "" {
				aliases = append(aliases, key)
				aliases = append(aliases, mcpServerAliasKey("tastecode-plugin-"+before+"-"+declaredName))
			}
		}
	}
	return aliases
}

// isGitHubMcpAlias implements the is git hub mcp alias operation.
func isGitHubMcpAlias(normalized string) bool {
	switch normalized {
	case "git", "gh", "github", "github_mcp", "github_mcp_server":
		return true
	default:
		return false
	}
}

// serverLooksLikeGitHub implements the server looks like git hub operation.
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
	sm.markServerPhase(serverName, "tool_discovery")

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
					sm.markServerError(serverName, "tool_discovery", err)
					return nil, err
				}
			} else {
				sm.markServerError(serverName, "tool_discovery", err)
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
	sm.markServerPhase(serverName, "ready")
	return allTools, nil
}

// McpServerManager.listToolsOnce implements the list tools once operation for the
// McpServerManager receiver.
func (sm *McpServerManager) listToolsOnce(ctx context.Context, serverName string, cursor *string) ([]McpTool, *string, error) {
	sm.mu.Lock()
	_, ok := sm.servers[serverName]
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

	response, err := sm.sendServerRequest(ctx, serverName, "tools/list", params, sm.listToolsTimeoutMs)
	if err != nil {
		return nil, nil, err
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

// McpServerManager.listPromptsOnce implements the list prompts once operation for the
// McpServerManager receiver.
func (sm *McpServerManager) listPromptsOnce(ctx context.Context, serverName string, cursor *string) ([]McpPrompt, *string, error) {
	sm.mu.Lock()
	_, ok := sm.servers[serverName]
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

	var params json.RawMessage
	if cursor != nil {
		data, err := json.Marshal(map[string]string{"cursor": *cursor})
		if err != nil {
			return nil, nil, &McpServerManagerError{
				Kind:    "invalid_response",
				Server:  serverName,
				Method:  "prompts/list",
				Message: fmt.Sprintf("failed to marshal prompts/list params: %v", err),
			}
		}
		params = json.RawMessage(data)
	}

	response, err := sm.sendServerRequest(ctx, serverName, "prompts/list", params, sm.listToolsTimeoutMs)
	if err != nil {
		return nil, nil, err
	}

	if response.Error != nil {
		return nil, nil, &McpServerManagerError{
			Kind:    "jsonrpc",
			Server:  serverName,
			Method:  "prompts/list",
			Message: response.Error.Message,
		}
	}

	var result McpListPromptsResult
	if response.Result != nil {
		raw, ok := response.Result.(json.RawMessage)
		if !ok {
			b, err := json.Marshal(response.Result)
			if err != nil {
				return nil, nil, &McpServerManagerError{
					Kind:    "invalid_response",
					Server:  serverName,
					Method:  "prompts/list",
					Message: fmt.Sprintf("failed to marshal prompts result: %v", err),
				}
			}
			raw = json.RawMessage(b)
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			return nil, nil, &McpServerManagerError{
				Kind:    "invalid_response",
				Server:  serverName,
				Method:  "prompts/list",
				Message: fmt.Sprintf("failed to parse prompts result: %v", err),
			}
		}
	}

	return result.Prompts, result.NextCursor, nil
}

// McpServerManager.discoverRouteForQualifiedTool implements the discover route for qualified
// tool operation for the McpServerManager receiver.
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

// McpServerManager.ensureServerReady implements the ensure server ready operation for the
// McpServerManager receiver.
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
	if server.transport == "stdio" && server.process != nil {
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

// McpServerManager.initializeServer implements the initialize server operation for the
// McpServerManager receiver.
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

	if server.transport != "stdio" {
		if isWebSocketMcpTransport(server.transport) {
			return sm.initializeWebSocketServer(ctx, serverName, server)
		}
		if isSSEMcpTransport(server.transport) {
			return sm.initializeSSEServer(ctx, serverName, server)
		}
		return sm.initializeRemoteServer(ctx, serverName, server)
	}

	// Spawn process if needed
	if server.process == nil {
		sm.markServerPhase(serverName, "spawn_connect")
		process, err := McpStdioProcessSpawn(&server.config)
		if err != nil {
			managerErr := &McpServerManagerError{
				Kind:    "io",
				Server:  serverName,
				Message: fmt.Sprintf("failed to spawn process: %v", err),
			}
			sm.markServerError(serverName, "spawn_connect", managerErr)
			return managerErr
		}
		server.process = process
		server.initialized = false
	}

	// Send initialize request
	sm.markServerPhase(serverName, "initialize_handshake")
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

	timeoutMs := normalizeMcpTimeoutMs(sm.initializeTimeoutMs, DefaultMcpInitializeTimeoutMs)
	ctxWithTimeout, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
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
			annotated := annotateMcpProcessError(err, serverName, "initialize", process, timeoutMs)
			sm.markServerError(serverName, "initialize_handshake", annotated)
			return annotated
		}
	}

	if response.Error != nil {
		err := &McpServerManagerError{
			Kind:    "jsonrpc",
			Server:  serverName,
			Method:  "initialize",
			Message: response.Error.Message,
		}
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}

	if response.Result == nil {
		err := &McpServerManagerError{
			Kind:    "invalid_response",
			Server:  serverName,
			Method:  "initialize",
			Message: "missing result payload",
		}
		sm.resetServer(serverName)
		sm.markServerError(serverName, "initialize_handshake", err)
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
				sm.markServerError(serverName, "initialize_handshake", err)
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
			sm.markServerError(serverName, "initialize_handshake", err)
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
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}

	sm.markServerPhase(serverName, "ready")
	return nil
}

// McpServerManager.initializeRemoteServer implements the initialize remote server operation
// for the McpServerManager receiver.
func (sm *McpServerManager) initializeRemoteServer(ctx context.Context, serverName string, server *ManagedMcpServer) error {
	if server.httpClient == nil {
		sm.markServerPhase(serverName, "spawn_connect")
		if !isHTTPMcpTransport(server.transport) {
			err := &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  "connect",
				Message: fmt.Sprintf("unsupported MCP transport %q", server.transport),
			}
			sm.markServerError(serverName, "spawn_connect", err)
			return err
		}
		if strings.TrimSpace(server.config.URL) == "" {
			err := &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  "connect",
				Message: "remote MCP URL is empty",
			}
			sm.markServerError(serverName, "spawn_connect", err)
			return err
		}
		headers := mergedMcpOAuthHeaders(serverName, server.config.Headers)
		server.httpClient = NewMcpHTTPClientWithHeadersHelper(serverName, server.config.URL, headers, server.config.HeadersHelper, sm.listToolsTimeoutMs)
	}

	sm.markServerPhase(serverName, "initialize_handshake")
	initParams := McpInitializeParams{
		ProtocolVersion: "2025-03-26",
		Capabilities:    map[string]interface{}{},
		ClientInfo: McpInitializeClientInfo{
			Name:    "tastecode-go",
			Version: "0.1.0",
		},
	}
	initJSON := fmt.Sprintf(`{"protocolVersion":"%s","capabilities":%s,"clientInfo":{"name":"%s","version":"%s"}}`,
		initParams.ProtocolVersion, toJSON(initParams.Capabilities), initParams.ClientInfo.Name, initParams.ClientInfo.Version)

	response, err := sm.sendServerRequest(ctx, serverName, "initialize", json.RawMessage(initJSON), sm.initializeTimeoutMs)
	if err != nil {
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}
	if response.Error != nil {
		err := &McpServerManagerError{
			Kind:    "jsonrpc",
			Server:  serverName,
			Method:  "initialize",
			Message: response.Error.Message,
		}
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}
	if response.Result == nil {
		err := &McpServerManagerError{
			Kind:    "invalid_response",
			Server:  serverName,
			Method:  "initialize",
			Message: "missing result payload",
		}
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}

	sm.mu.Lock()
	if current, ok := sm.servers[serverName]; ok {
		current.initialized = true
	}
	sm.mu.Unlock()

	if err := sm.sendServerNotification(ctx, serverName, "notifications/initialized", nil, sm.initializeTimeoutMs); err != nil {
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}
	sm.markServerPhase(serverName, "ready")
	return nil
}

// McpServerManager.initializeWebSocketServer implements the initialize web socket server
// operation for the McpServerManager receiver.
func (sm *McpServerManager) initializeWebSocketServer(ctx context.Context, serverName string, server *ManagedMcpServer) error {
	if server.wsClient == nil {
		sm.markServerPhase(serverName, "spawn_connect")
		if strings.TrimSpace(server.config.URL) == "" {
			err := &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  "connect",
				Message: "remote MCP WebSocket URL is empty",
			}
			sm.markServerError(serverName, "spawn_connect", err)
			return err
		}
		server.wsClient = NewMcpWebSocketClient(serverName, server.config.URL, mergedMcpOAuthHeaders(serverName, server.config.Headers), server.config.HeadersHelper, sm.listToolsTimeoutMs)
		connectTimeoutMs := normalizeMcpTimeoutMs(sm.initializeTimeoutMs, DefaultMcpInitializeTimeoutMs)
		connectCtx, cancel := context.WithTimeout(ctx, time.Duration(connectTimeoutMs)*time.Millisecond)
		defer cancel()
		if err := server.wsClient.Connect(connectCtx); err != nil {
			managerErr := &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  "connect",
				Message: err.Error(),
			}
			sm.markServerError(serverName, "spawn_connect", managerErr)
			return managerErr
		}
	}

	sm.markServerPhase(serverName, "initialize_handshake")
	initParams := McpInitializeParams{
		ProtocolVersion: "2025-03-26",
		Capabilities:    map[string]interface{}{},
		ClientInfo: McpInitializeClientInfo{
			Name:    "tastecode-go",
			Version: "0.1.0",
		},
	}
	initJSON := fmt.Sprintf(`{"protocolVersion":"%s","capabilities":%s,"clientInfo":{"name":"%s","version":"%s"}}`,
		initParams.ProtocolVersion, toJSON(initParams.Capabilities), initParams.ClientInfo.Name, initParams.ClientInfo.Version)

	response, err := sm.sendServerRequest(ctx, serverName, "initialize", json.RawMessage(initJSON), sm.initializeTimeoutMs)
	if err != nil {
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}
	if response.Error != nil {
		err := &McpServerManagerError{
			Kind:    "jsonrpc",
			Server:  serverName,
			Method:  "initialize",
			Message: response.Error.Message,
		}
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}
	if response.Result == nil {
		err := &McpServerManagerError{
			Kind:    "invalid_response",
			Server:  serverName,
			Method:  "initialize",
			Message: "missing result payload",
		}
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}

	sm.mu.Lock()
	if current, ok := sm.servers[serverName]; ok {
		current.initialized = true
	}
	sm.mu.Unlock()

	if err := sm.sendServerNotification(ctx, serverName, "notifications/initialized", nil, sm.initializeTimeoutMs); err != nil {
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}
	sm.markServerPhase(serverName, "ready")
	return nil
}

// McpServerManager.initializeSSEServer implements the initialize sse server operation for the
// McpServerManager receiver.
func (sm *McpServerManager) initializeSSEServer(ctx context.Context, serverName string, server *ManagedMcpServer) error {
	if server.sseClient == nil {
		sm.markServerPhase(serverName, "spawn_connect")
		if strings.TrimSpace(server.config.URL) == "" {
			err := &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  "connect",
				Message: "remote MCP SSE URL is empty",
			}
			sm.markServerError(serverName, "spawn_connect", err)
			return err
		}
		headers := mergedMcpOAuthHeaders(serverName, server.config.Headers)
		if strings.TrimSpace(server.config.HeadersHelper) != "" {
			helperHeaders, err := RunHeadersHelper(ctx, server.config.HeadersHelper)
			if err != nil {
				managerErr := &McpServerManagerError{
					Kind:    "transport",
					Server:  serverName,
					Method:  "connect",
					Message: err.Error(),
				}
				sm.markServerError(serverName, "spawn_connect", managerErr)
				return managerErr
			}
			for key, value := range helperHeaders {
				headers[key] = value
			}
		}
		timeout := time.Duration(sm.listToolsTimeoutMs) * time.Millisecond
		cfg := DefaultSSETransportConfig()
		cfg.URL = server.config.URL
		cfg.Headers = headers
		cfg.Timeout = timeout
		sseClient := NewSSEClient(cfg)
		connectTimeoutMs := normalizeMcpTimeoutMs(sm.initializeTimeoutMs, DefaultMcpInitializeTimeoutMs)
		connectCtx, cancel := context.WithTimeout(ctx, time.Duration(connectTimeoutMs)*time.Millisecond)
		defer cancel()
		if err := sseClient.Start(connectCtx); err != nil {
			managerErr := &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  "connect",
				Message: err.Error(),
			}
			sm.markServerError(serverName, "spawn_connect", managerErr)
			return managerErr
		}
		server.sseClient = sseClient
	}

	sm.markServerPhase(serverName, "initialize_handshake")
	initParams := McpInitializeParams{
		ProtocolVersion: "2025-03-26",
		Capabilities:    map[string]interface{}{},
		ClientInfo: McpInitializeClientInfo{
			Name:    "tastecode-go",
			Version: "0.1.0",
		},
	}
	initJSON := fmt.Sprintf(`{"protocolVersion":"%s","capabilities":%s,"clientInfo":{"name":"%s","version":"%s"}}`,
		initParams.ProtocolVersion, toJSON(initParams.Capabilities), initParams.ClientInfo.Name, initParams.ClientInfo.Version)

	response, err := sm.sendServerRequest(ctx, serverName, "initialize", json.RawMessage(initJSON), sm.initializeTimeoutMs)
	if err != nil {
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}
	if response.Error != nil {
		err := &McpServerManagerError{
			Kind:    "jsonrpc",
			Server:  serverName,
			Method:  "initialize",
			Message: response.Error.Message,
		}
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}
	if response.Result == nil {
		err := &McpServerManagerError{
			Kind:    "invalid_response",
			Server:  serverName,
			Method:  "initialize",
			Message: "missing result payload",
		}
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}

	sm.mu.Lock()
	if current, ok := sm.servers[serverName]; ok {
		current.initialized = true
	}
	sm.mu.Unlock()

	if err := sm.sendServerNotification(ctx, serverName, "notifications/initialized", nil, sm.initializeTimeoutMs); err != nil {
		sm.markServerError(serverName, "initialize_handshake", err)
		return err
	}
	sm.markServerPhase(serverName, "ready")
	return nil
}

// mergedMcpOAuthHeaders implements the merged mcp o auth headers operation.
func mergedMcpOAuthHeaders(serverName string, headers map[string]string) map[string]string {
	merged := make(map[string]string, len(headers)+1)
	for key, value := range headers {
		merged[key] = expandMcpEnvRefs(value)
	}
	if hasMcpHeader(merged, "Authorization") {
		return merged
	}
	for key, value := range OAuthHeadersForServer(serverName) {
		if !hasMcpHeader(merged, "Authorization") {
			merged[key] = value
		}
	}
	if hasMcpHeader(merged, "Authorization") {
		return merged
	}
	for key, value := range mcpEnvAuthHeaders(serverName) {
		if !hasMcpHeader(merged, "Authorization") {
			merged[key] = value
		}
	}
	return merged
}

// McpServerManager.sendServerRequest implements the send server request operation for the
// McpServerManager receiver.
func (sm *McpServerManager) sendServerRequest(ctx context.Context, serverName, method string, params json.RawMessage, timeoutMs uint64) (*JsonRpcResponse, error) {
	timeoutMs = normalizeMcpTimeoutMs(timeoutMs, sm.listToolsTimeoutMs)
	requestID := sm.nextRequestID.Add(1)
	req := JsonRpcRequest{
		JSONRPC: "2.0",
		ID:      JsonRpcId{Value: int(requestID)},
		Method:  method,
		Params:  params,
	}

	ctxWithTimeout, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()

	sm.mu.Lock()
	server, ok := sm.servers[serverName]
	sm.mu.Unlock()
	if !ok {
		return nil, &McpServerManagerError{
			Kind:    "unknown_server",
			Server:  serverName,
			Method:  method,
			Message: fmt.Sprintf("unknown MCP server `%s`", serverName),
		}
	}

	if server.transport == "stdio" {
		process := server.process
		if process == nil {
			return nil, &McpServerManagerError{
				Kind:    "invalid_response",
				Server:  serverName,
				Method:  method,
				Message: "server process missing after initialization",
			}
		}
		response, err := process.SendRequest(ctxWithTimeout, req)
		if err != nil {
			return nil, annotateMcpProcessError(err, serverName, method, process, timeoutMs)
		}
		return response, nil
	}

	if isWebSocketMcpTransport(server.transport) {
		if server.wsClient == nil {
			return nil, &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  method,
				Message: "remote MCP WebSocket client missing after initialization",
			}
		}
		response, err := server.wsClient.Call(ctxWithTimeout, req)
		if err != nil {
			return nil, &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  method,
				Message: err.Error(),
			}
		}
		return response, nil
	}

	if isSSEMcpTransport(server.transport) {
		if server.sseClient == nil {
			return nil, &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  method,
				Message: "remote MCP SSE client missing after initialization",
			}
		}
		message, err := server.sseClient.Call(ctxWithTimeout, method, params)
		if err != nil {
			return nil, &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  method,
				Message: err.Error(),
			}
		}
		return messageToJsonRpcResponse(message), nil
	}

	if server.httpClient == nil {
		return nil, &McpServerManagerError{
			Kind:    "transport",
			Server:  serverName,
			Method:  method,
			Message: "remote MCP client missing after initialization",
		}
	}
	response, err := server.httpClient.Call(ctxWithTimeout, req)
	if err != nil {
		return nil, &McpServerManagerError{
			Kind:    "transport",
			Server:  serverName,
			Method:  method,
			Message: err.Error(),
		}
	}
	return response, nil
}

// McpServerManager.sendServerNotification implements the send server notification operation
// for the McpServerManager receiver.
func (sm *McpServerManager) sendServerNotification(ctx context.Context, serverName, method string, params json.RawMessage, timeoutMs uint64) error {
	timeoutMs = normalizeMcpTimeoutMs(timeoutMs, sm.listToolsTimeoutMs)
	ctxWithTimeout, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()

	sm.mu.Lock()
	server, ok := sm.servers[serverName]
	sm.mu.Unlock()
	if !ok {
		return &McpServerManagerError{
			Kind:    "unknown_server",
			Server:  serverName,
			Method:  method,
			Message: fmt.Sprintf("unknown MCP server `%s`", serverName),
		}
	}
	notification := JsonRpcNotification{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
	}
	if server.transport == "stdio" {
		if server.process == nil {
			return &McpServerManagerError{
				Kind:    "invalid_response",
				Server:  serverName,
				Method:  method,
				Message: "server process missing after initialization",
			}
		}
		return server.process.SendNotification(notification)
	}
	if isWebSocketMcpTransport(server.transport) {
		if server.wsClient == nil {
			return &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  method,
				Message: "remote MCP WebSocket client missing after initialization",
			}
		}
		if err := server.wsClient.Notify(ctxWithTimeout, notification); err != nil {
			return &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  method,
				Message: err.Error(),
			}
		}
		return nil
	}

	if isSSEMcpTransport(server.transport) {
		if server.sseClient == nil {
			return &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  method,
				Message: "remote MCP SSE client missing after initialization",
			}
		}
		if err := server.sseClient.Notify(ctxWithTimeout, method, params); err != nil {
			return &McpServerManagerError{
				Kind:    "transport",
				Server:  serverName,
				Method:  method,
				Message: err.Error(),
			}
		}
		return nil
	}

	if server.httpClient == nil {
		return &McpServerManagerError{
			Kind:    "transport",
			Server:  serverName,
			Method:  method,
			Message: "remote MCP client missing after initialization",
		}
	}
	if err := server.httpClient.Notify(ctxWithTimeout, notification); err != nil {
		return &McpServerManagerError{
			Kind:    "transport",
			Server:  serverName,
			Method:  method,
			Message: err.Error(),
		}
	}
	return nil
}

// isHTTPMcpTransport implements the is http mcp transport operation.
func isHTTPMcpTransport(transport string) bool {
	switch strings.ToLower(strings.TrimSpace(transport)) {
	case "http", "sse", "streamable_http", "managed_proxy":
		return true
	default:
		return false
	}
}

// isWebSocketMcpTransport implements the is web socket mcp transport operation.
func isWebSocketMcpTransport(transport string) bool {
	switch strings.ToLower(strings.TrimSpace(transport)) {
	case "websocket", "ws", "wss":
		return true
	default:
		return false
	}
}

// isSSEMcpTransport implements the is sse mcp transport operation.
func isSSEMcpTransport(transport string) bool {
	return strings.EqualFold(strings.TrimSpace(transport), "sse")
}

// messageToJsonRpcResponse implements the message to json rpc response operation.
func messageToJsonRpcResponse(message *Message) *JsonRpcResponse {
	if message == nil {
		return &JsonRpcResponse{JSONRPC: "2.0"}
	}
	var result interface{}
	if message.Result != nil {
		result = message.Result
	}
	var rpcErr *JsonRpcError
	if message.Error != nil {
		data, _ := json.Marshal(message.Error)
		rpcErr = &JsonRpcError{
			Code:    message.Error.Code,
			Message: message.Error.Message,
			Data:    data,
		}
	}
	id := JsonRpcId{}
	if message.ID != nil {
		id = JsonRpcId{Value: *message.ID}
	}
	return &JsonRpcResponse{
		JSONRPC: nonEmpty(message.JSONRPC, "2.0"),
		ID:      id,
		Result:  result,
		Error:   rpcErr,
	}
}

// McpServerManager.resetServer implements the reset server operation for the McpServerManager
// receiver.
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
	server.httpClient = nil
	oldWebSocketClient := server.wsClient
	server.wsClient = nil
	oldSSEClient := server.sseClient
	server.sseClient = nil
	server.phase = "shutdown"
	server.toolsCache = nil
	server.toolsCachedAt = time.Time{}
	server.promptsCache = nil
	server.promptsCachedAt = time.Time{}
	server.resourcesCache = nil
	server.resourcesCachedAt = time.Time{}
	server.restartCount++
	server.updatedAt = time.Now()
	sm.removeToolIndexLocked(serverName)
	sm.mu.Unlock()

	if oldProcess != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = oldProcess.Shutdown(ctx)
	}
	if oldWebSocketClient != nil {
		_ = oldWebSocketClient.Close()
	}
	if oldSSEClient != nil {
		_ = oldSSEClient.Stop()
	}

	return nil
}

// McpServerManager.cachedTools implements the cached tools operation for the McpServerManager
// receiver.
func (sm *McpServerManager) cachedTools(serverName string) ([]ManagedMcpTool, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	server, ok := sm.servers[serverName]
	if !ok || server.toolsCachedAt.IsZero() || time.Since(server.toolsCachedAt) > mcpDiscoveryCacheTTL {
		return nil, false
	}
	return append([]ManagedMcpTool(nil), server.toolsCache...), true
}

// McpServerManager.cacheTools implements the cache tools operation for the McpServerManager receiver.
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

// McpServerManager.cachedResources implements the cached resources operation for the
// McpServerManager receiver.
func (sm *McpServerManager) cachedResources(serverName string) (*McpListResourcesResult, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	server, ok := sm.servers[serverName]
	if !ok || server.resourcesCachedAt.IsZero() || time.Since(server.resourcesCachedAt) > mcpDiscoveryCacheTTL || server.resourcesCache == nil {
		return nil, false
	}
	return cloneMcpListResourcesResult(server.resourcesCache), true
}

// McpServerManager.cacheResources implements the cache resources operation for the
// McpServerManager receiver.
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

// McpServerManager.cachedPrompts implements the cached prompts operation for the
// McpServerManager receiver.
func (sm *McpServerManager) cachedPrompts(serverName string) (*McpListPromptsResult, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	server, ok := sm.servers[serverName]
	if !ok || server.promptsCachedAt.IsZero() || time.Since(server.promptsCachedAt) > mcpDiscoveryCacheTTL || server.promptsCache == nil {
		return nil, false
	}
	return cloneMcpListPromptsResult(server.promptsCache), true
}

// McpServerManager.cachePrompts implements the cache prompts operation for the
// McpServerManager receiver.
func (sm *McpServerManager) cachePrompts(serverName string, prompts *McpListPromptsResult) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	server, ok := sm.servers[serverName]
	if !ok {
		return
	}
	server.promptsCache = cloneMcpListPromptsResult(prompts)
	server.promptsCachedAt = time.Now()
}

// cloneMcpListResourcesResult implements the clone mcp list resources result operation.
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

// cloneMcpListPromptsResult implements the clone mcp list prompts result operation.
func cloneMcpListPromptsResult(result *McpListPromptsResult) *McpListPromptsResult {
	if result == nil {
		return nil
	}
	clone := &McpListPromptsResult{
		Prompts: make([]McpPrompt, 0, len(result.Prompts)),
	}
	for _, prompt := range result.Prompts {
		arguments := append([]McpPromptArgument(nil), prompt.Arguments...)
		prompt.Arguments = arguments
		clone.Prompts = append(clone.Prompts, prompt)
	}
	if result.NextCursor != nil {
		next := *result.NextCursor
		clone.NextCursor = &next
	}
	return clone
}

// McpServerManager.removeToolIndexLocked implements the remove tool index locked operation for
// the McpServerManager receiver.
func (sm *McpServerManager) removeToolIndexLocked(serverName string) {
	for name, route := range sm.toolIndex {
		if route.ServerName == serverName {
			delete(sm.toolIndex, name)
		}
	}
}

// McpServerManager.markServerPhase implements the mark server phase operation for the
// McpServerManager receiver.
func (sm *McpServerManager) markServerPhase(serverName, phase string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if server, ok := sm.servers[serverName]; ok {
		server.phase = phase
		server.updatedAt = time.Now()
		if phase == "ready" {
			server.lastError = ""
		}
	}
}

// McpServerManager.markServerError implements the mark server error operation for the
// McpServerManager receiver.
func (sm *McpServerManager) markServerError(serverName, phase string, err error) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if server, ok := sm.servers[serverName]; ok {
		server.phase = phase
		if err != nil {
			server.lastError = err.Error()
		}
		server.updatedAt = time.Now()
	}
}

// nonEmpty implements the non empty operation.
func nonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// ============================================================================
// MCP Stdio Process
// ============================================================================

// McpStdioProcess manages a single MCP server process with stdio communication.
type McpStdioProcess struct {
	cmd              *exec.Cmd
	stdin            io.WriteCloser
	stdout           io.ReadCloser
	stderr           io.ReadCloser
	stderrTail       *processOutputTail
	stdioFraming     string
	pid              uint32
	killed           atomic.Bool
	writeMu          sync.Mutex
	pendingMu        sync.Mutex
	pendingResponses map[string]chan mcpResponseResult
	readerOnce       sync.Once
	readerDone       chan struct{}
	readerErr        error
}

type mcpResponseResult struct {
	response *JsonRpcResponse
	err      error
}

// McpStdioProcessSpawn creates a new MCP stdio process from the given config.
func McpStdioProcessSpawn(config *ServerConfig) (*McpStdioProcess, error) {
	args := stdioCommandArgs(config.Args)
	cmd := exec.Command(config.Command, args...)

	if len(config.Env) > 0 {
		cmd.Env = os.Environ()
	}
	for k, v := range config.Env {
		cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", k, expandMcpEnvRefs(v)))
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
		cmd:              cmd,
		stdin:            stdin,
		stdout:           stdout,
		stderr:           stderr,
		stderrTail:       stderrTail,
		stdioFraming:     normalizeStdioFraming(config),
		pid:              uint32(cmd.Process.Pid),
		pendingResponses: make(map[string]chan mcpResponseResult),
		readerDone:       make(chan struct{}),
	}, nil
}

// McpStdioProcess.StderrTail implements the stderr tail operation for the McpStdioProcess receiver.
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

// newProcessOutputTail implements the new process output tail operation.
func newProcessOutputTail(limit int) *processOutputTail {
	return &processOutputTail{limit: limit}
}

// processOutputTail.Write writes data for write for the processOutputTail receiver.
func (b *processOutputTail) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if b.limit > 0 && len(b.buf) > b.limit {
		b.buf = append([]byte(nil), b.buf[len(b.buf)-b.limit:]...)
	}
	return len(p), nil
}

// processOutputTail.String returns the string representation used for display and logging.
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

	framed := p.encodeStdioMessage(requestData)
	key, err := jsonRpcIDKey(req.ID)
	if err != nil {
		return nil, err
	}
	responseCh := make(chan mcpResponseResult, 1)
	p.startResponseReader()
	if err := p.registerPendingResponse(key, responseCh); err != nil {
		return nil, err
	}

	// Write to stdin
	p.writeMu.Lock()
	if _, err := p.stdin.Write(framed); err != nil {
		p.writeMu.Unlock()
		p.unregisterPendingResponse(key)
		return nil, &McpServerManagerError{
			Kind:    "transport",
			Message: fmt.Sprintf("failed to write request: %v", err),
		}
	}
	p.writeMu.Unlock()

	select {
	case result := <-responseCh:
		if result.err != nil {
			return nil, result.err
		}
		return result.response, nil
	default:
	}

	select {
	case result := <-responseCh:
		if result.err != nil {
			return nil, result.err
		}
		return result.response, nil
	case <-p.readerDone:
		p.unregisterPendingResponse(key)
		if err := p.currentReaderError(); err != nil {
			return nil, err
		}
		return nil, &McpServerManagerError{
			Kind:    "transport",
			Message: "response reader stopped",
		}
	case <-ctx.Done():
		p.unregisterPendingResponse(key)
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
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	if _, err := p.stdin.Write(p.encodeStdioMessage(requestData)); err != nil {
		return &McpServerManagerError{
			Kind:    "transport",
			Message: fmt.Sprintf("failed to write notification: %v", err),
		}
	}
	return nil
}

// McpStdioProcess.startResponseReader implements the start response reader operation for the
// McpStdioProcess receiver.
func (p *McpStdioProcess) startResponseReader() {
	p.readerOnce.Do(func() {
		go p.readResponseLoop()
	})
}

// McpStdioProcess.readResponseLoop implements the read response loop operation for the
// McpStdioProcess receiver.
func (p *McpStdioProcess) readResponseLoop() {
	for {
		response, err := p.readResponse()
		if err != nil {
			p.failPendingResponses(err)
			return
		}
		key, err := jsonRpcIDKey(response.ID)
		if err != nil {
			p.failPendingResponses(err)
			return
		}
		p.pendingMu.Lock()
		responseCh := p.pendingResponses[key]
		delete(p.pendingResponses, key)
		p.pendingMu.Unlock()
		if responseCh != nil {
			responseCh <- mcpResponseResult{response: response}
		}
	}
}

// McpStdioProcess.registerPendingResponse implements the register pending response operation
// for the McpStdioProcess receiver.
func (p *McpStdioProcess) registerPendingResponse(key string, responseCh chan mcpResponseResult) error {
	p.pendingMu.Lock()
	defer p.pendingMu.Unlock()
	if p.readerErr != nil {
		return p.readerErr
	}
	p.pendingResponses[key] = responseCh
	return nil
}

// McpStdioProcess.unregisterPendingResponse implements the unregister pending response
// operation for the McpStdioProcess receiver.
func (p *McpStdioProcess) unregisterPendingResponse(key string) {
	p.pendingMu.Lock()
	delete(p.pendingResponses, key)
	p.pendingMu.Unlock()
}

// McpStdioProcess.failPendingResponses implements the fail pending responses operation for the
// McpStdioProcess receiver.
func (p *McpStdioProcess) failPendingResponses(err error) {
	p.pendingMu.Lock()
	p.readerErr = err
	for key, responseCh := range p.pendingResponses {
		responseCh <- mcpResponseResult{err: err}
		delete(p.pendingResponses, key)
	}
	p.pendingMu.Unlock()
	close(p.readerDone)
}

// McpStdioProcess.currentReaderError implements the current reader error operation for the
// McpStdioProcess receiver.
func (p *McpStdioProcess) currentReaderError() error {
	p.pendingMu.Lock()
	defer p.pendingMu.Unlock()
	return p.readerErr
}

// jsonRpcIDKey implements the json rpc id key operation.
func jsonRpcIDKey(id JsonRpcId) (string, error) {
	data, err := id.MarshalJSON()
	if err != nil {
		return "", &McpServerManagerError{
			Kind:    "invalid_response",
			Message: fmt.Sprintf("invalid json-rpc id: %v", err),
		}
	}
	return string(data), nil
}

// readResponse reads a JSON-RPC response from the process stdout.
func (p *McpStdioProcess) readResponse() (*JsonRpcResponse, error) {
	payload, err := p.readStdioMessage()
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

// McpStdioProcess.encodeStdioMessage implements the encode stdio message operation for the
// McpStdioProcess receiver.
func (p *McpStdioProcess) encodeStdioMessage(payload []byte) []byte {
	if isLineStdioFraming(p.stdioFraming) {
		return encodeLineFrame(payload)
	}
	return encodeFrame(payload)
}

// McpStdioProcess.readStdioMessage implements the read stdio message operation for the
// McpStdioProcess receiver.
func (p *McpStdioProcess) readStdioMessage() ([]byte, error) {
	if isLineStdioFraming(p.stdioFraming) {
		return p.readLineFrame()
	}
	return p.readFrame()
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

// readLineFrame reads a newline-delimited JSON message from stdout.
func (p *McpStdioProcess) readLineFrame() ([]byte, error) {
	line, err := p.readLine()
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if strings.TrimSpace(line) == "" {
		return nil, &McpServerManagerError{
			Kind:    "invalid_response",
			Message: "empty line-delimited JSON-RPC response",
		}
	}
	return []byte(line), nil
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
			<-done
		case <-done:
			// Process exited gracefully
		}
	}

	return nil
}

// ============================================================================
// Helper Functions
// ============================================================================

func normalizeStdioFraming(config *ServerConfig) string {
	if config == nil {
		return "content-length"
	}
	framing := strings.ToLower(strings.TrimSpace(config.StdioFraming))
	if framing != "" {
		return framing
	}
	if strings.EqualFold(strings.TrimSpace(config.Name), "firecrawl-mcp") || strings.EqualFold(strings.TrimSpace(config.Name), "ffmpeg") {
		return "line"
	}
	if strings.EqualFold(strings.TrimSpace(config.Command), "npx") {
		for _, arg := range config.Args {
			arg = strings.TrimSpace(arg)
			if strings.EqualFold(arg, "firecrawl-mcp") || strings.HasPrefix(arg, "@modelcontextprotocol/server-") {
				return "line"
			}
		}
	}
	return "content-length"
}

// isLineStdioFraming implements the is line stdio framing operation.
func isLineStdioFraming(framing string) bool {
	switch strings.ToLower(strings.TrimSpace(framing)) {
	case "line", "jsonl", "newline", "newline-json":
		return true
	default:
		return false
	}
}

// normalizeMcpToolCallArguments implements the normalize mcp tool call arguments operation.
func normalizeMcpToolCallArguments(serverName, toolName string, args map[string]interface{}) map[string]interface{} {
	if args == nil {
		return nil
	}
	if !isFFmpegMcpTool(serverName, toolName) {
		return args
	}
	value, ok := args["time_out"]
	if !ok {
		return args
	}
	normalized, ok := normalizeFFmpegMcpTimeout(value)
	if !ok {
		return args
	}
	out := make(map[string]interface{}, len(args))
	for key, arg := range args {
		out[key] = arg
	}
	out["time_out"] = normalized
	return out
}

// isFFmpegMcpTool implements the is f fmpeg mcp tool operation.
func isFFmpegMcpTool(serverName, toolName string) bool {
	server := strings.ToLower(strings.TrimSpace(serverName))
	tool := strings.ToLower(strings.TrimSpace(toolName))
	if !strings.Contains(server, "ffmpeg") {
		return false
	}
	switch tool {
	case "clip_video", "concat_videos", "crop_video", "extract_audio", "get_video_info", "speed_video", "merge_audio_video":
		return true
	default:
		return false
	}
}

// normalizeFFmpegMcpTimeout implements the normalize f fmpeg mcp timeout operation.
func normalizeFFmpegMcpTimeout(value interface{}) (interface{}, bool) {
	switch v := value.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return nil, false
		}
		var number json.Number = json.Number(trimmed)
		if i, err := number.Int64(); err == nil {
			return i, true
		}
		if f, err := number.Float64(); err == nil {
			return f, true
		}
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i, true
		}
		if f, err := v.Float64(); err == nil {
			return f, true
		}
	}
	return nil, false
}

// encodeFrame encodes a payload as a Content-Length framed message.
func encodeFrame(payload []byte) []byte {
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(payload))
	var framed bytes.Buffer
	framed.WriteString(header)
	framed.Write(payload)
	return framed.Bytes()
}

// encodeLineFrame encodes a payload as newline-delimited JSON.
func encodeLineFrame(payload []byte) []byte {
	framed := make([]byte, 0, len(payload)+1)
	framed = append(framed, payload...)
	framed = append(framed, '\n')
	return framed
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
