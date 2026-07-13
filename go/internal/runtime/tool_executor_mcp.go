// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Managed MCP resource, authentication, discovery, and approval adapters used by toolExecutor.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
)

// toolExecutor.handleMcpListResources implements the handle mcp list resources operation for
// the toolExecutor receiver.
func (t *toolExecutor) handleMcpListResources(ctx context.Context, input string) (string, error) {
	var params struct {
		Server string `json:"server,omitempty"`
	}
	_ = json.Unmarshal([]byte(input), &params)
	params.Server = t.resolveMcpServerName(params.Server)
	if strings.TrimSpace(params.Server) == "" {
		servers := t.mcpManager.ServerNames()
		resources := make(map[string]interface{}, len(servers))
		var failed []map[string]string
		for _, serverName := range servers {
			result, err := t.mcpManager.ListResources(ctx, serverName)
			if err != nil {
				failed = append(failed, map[string]string{
					"server": serverName,
					"error":  err.Error(),
				})
				resources[serverName] = map[string]interface{}{"resources": []interface{}{}}
				continue
			}
			resources[serverName] = result
		}
		return toJSON(map[string]interface{}{
			"servers":   servers,
			"resources": resources,
			"failed":    failed,
			"hint":      "pass a server name to list resources, or call mcp with tool \"__list_tools\" to discover callable tools",
		})
	}
	result, err := t.mcpManager.ListResources(ctx, params.Server)
	if err != nil {
		return toJSON(map[string]interface{}{
			"server":    params.Server,
			"resources": []interface{}{},
			"failed": []map[string]string{{
				"server": params.Server,
				"error":  err.Error(),
			}},
		})
	}
	return toJSON(result)
}

// toolExecutor.handleMcpReadResource implements the handle mcp read resource operation for the
// toolExecutor receiver.
func (t *toolExecutor) handleMcpReadResource(ctx context.Context, input string) (string, error) {
	var params struct {
		Server string `json:"server,omitempty"`
		URI    string `json:"uri"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid read_mcp_resource input: %w", err)
	}
	params.Server = t.resolveMcpServerName(params.Server)
	if strings.TrimSpace(params.URI) == "" {
		return "", fmt.Errorf("read_mcp_resource requires uri")
	}
	if strings.TrimSpace(params.Server) == "" {
		for _, serverName := range t.mcpManager.ServerNames() {
			result, err := t.mcpManager.ReadResource(ctx, serverName, params.URI)
			if err == nil {
				return toJSON(result)
			}
		}
		return "", fmt.Errorf("resource %q not found on configured MCP servers", params.URI)
	}
	result, err := t.mcpManager.ReadResource(ctx, params.Server, params.URI)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// toolExecutor.handleMcpAuth implements the handle mcp auth operation for the toolExecutor receiver.
func (t *toolExecutor) handleMcpAuth(ctx context.Context, input string) (string, error) {
	var params mcppkg.McpOAuthRequest
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid mcp_auth input: %w", err)
	}
	if strings.TrimSpace(params.Server) == "" {
		return "", fmt.Errorf("mcp_auth requires server")
	}
	params.Server = t.resolveMcpServerName(params.Server)
	result, err := t.mcpManager.Auth(ctx, params)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// mcpAuthUnsupportedStatus implements the mcp auth unsupported status operation.
func mcpAuthUnsupportedStatus(server mcppkg.UnsupportedMcpServer) map[string]interface{} {
	status := "unsupported"
	if server.AuthRequired {
		status = "auth_required"
	}
	out := map[string]interface{}{
		"server":        server.ServerName,
		"status":        status,
		"transport":     server.Transport,
		"auth_required": server.AuthRequired,
		"message":       server.Reason,
	}
	if server.AuthRequired && server.OAuth != nil {
		out["oauth"] = mcpOAuthAuthPayload(server.OAuth)
	}
	return out
}

// mcpOAuthAuthPayload implements the mcp o auth auth payload operation.
func mcpOAuthAuthPayload(oauth *config.McpOAuthConfig) map[string]interface{} {
	payload := map[string]interface{}{
		"type": "oauth_pkce",
		"next": "Open the provider authorization flow, complete login, then retry the MCP command after credentials are configured.",
	}
	if oauth == nil {
		return payload
	}
	if oauth.ClientID != nil && strings.TrimSpace(*oauth.ClientID) != "" {
		payload["client_id"] = strings.TrimSpace(*oauth.ClientID)
	}
	port := uint16(0)
	if oauth.CallbackPort != nil {
		port = *oauth.CallbackPort
	}
	if port > 0 {
		payload["callback_port"] = port
		payload["redirect_uri"] = fmt.Sprintf("http://localhost:%d/callback", port)
	}
	if oauth.AuthServerMetadataURL != nil && strings.TrimSpace(*oauth.AuthServerMetadataURL) != "" {
		payload["auth_server_metadata_url"] = strings.TrimSpace(*oauth.AuthServerMetadataURL)
	}
	if oauth.XAA != nil {
		payload["xaa"] = *oauth.XAA
	}
	return payload
}

// toolExecutor.handleMcpTool implements the handle mcp tool operation for the toolExecutor receiver.
func (t *toolExecutor) handleMcpTool(ctx context.Context, input string) (string, error) {
	var params struct {
		Server    string                 `json:"server"`
		Tool      string                 `json:"tool"`
		Arguments map[string]interface{} `json:"arguments,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid mcp input: %w", err)
	}
	params.Server = strings.TrimSpace(params.Server)
	params.Tool = strings.TrimSpace(params.Tool)
	params.Server = t.resolveMcpServerName(params.Server)
	if params.Tool == "" {
		return "", fmt.Errorf("mcp requires tool")
	}
	if params.Tool == "__list_tools" || params.Tool == "list_tools" {
		report := t.mcpManager.DiscoverToolsBestEffort(ctx)
		publishManagedMcpDiscoveryToDefaultRegistry(report)
		tools := make([]map[string]interface{}, 0, len(report.Tools))
		for _, tool := range report.Tools {
			if params.Server != "" && tool.ServerName != params.Server {
				continue
			}
			tools = append(tools, map[string]interface{}{
				"name":           tool.RawName,
				"qualified_name": tool.QualifiedName,
				"description":    tool.Tool.Description,
				"input_schema":   tool.Tool.InputSchema,
			})
		}
		return toJSON(map[string]interface{}{
			"server": params.Server,
			"tools":  tools,
			"failed": report.FailedServers,
		})
	}
	if params.Server == "" {
		return "", fmt.Errorf("mcp requires server for tool %q", params.Tool)
	}
	if params.Arguments == nil {
		params.Arguments = map[string]interface{}{}
	}
	if err := t.authorizeMcpToolCall(params.Server, params.Tool, input); err != nil {
		return "", err
	}
	result, err := t.mcpManager.CallTool(ctx, qualifyMcpToolName(params.Server, params.Tool), params.Arguments)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

func publishManagedMcpDiscoveryToDefaultRegistry(report *mcppkg.McpToolDiscoveryReport) {
	if report == nil {
		return
	}
	byServer := make(map[string][]McpToolInfo)
	for _, tool := range report.Tools {
		serverName := strings.TrimSpace(tool.ServerName)
		if serverName == "" {
			continue
		}
		var schema json.RawMessage
		if tool.Tool.InputSchema != nil {
			if data, err := json.Marshal(tool.Tool.InputSchema); err == nil {
				schema = json.RawMessage(data)
			}
		}
		byServer[serverName] = append(byServer[serverName], McpToolInfo{
			Name:        strings.TrimSpace(tool.RawName),
			Description: stringPtrTrimEmpty(tool.Tool.Description),
			InputSchema: schema,
		})
	}
	for serverName, tools := range byServer {
		defaultMcpRegistry.RegisterServer(serverName, McpConnected, tools, nil, nil)
	}
	for _, failure := range report.FailedServers {
		serverName := strings.TrimSpace(failure.ServerName)
		if serverName == "" {
			continue
		}
		defaultMcpRegistry.RegisterServer(serverName, McpError, nil, nil, nil)
	}
}

func stringPtrTrimEmpty(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

// toolExecutor.resolveMcpServerName implements the resolve mcp server name operation for the
// toolExecutor receiver.
func (t *toolExecutor) resolveMcpServerName(serverName string) string {
	if t.mcpManager == nil {
		return strings.TrimSpace(serverName)
	}
	serverName = strings.TrimSpace(serverName)
	if resolved, ok := t.mcpManager.ResolveServerName(serverName); ok {
		return resolved
	}
	return serverName
}

// toolExecutor.authorizeMcpToolCall implements the authorize mcp tool call operation for the
// toolExecutor receiver.
func (t *toolExecutor) authorizeMcpToolCall(serverName, toolName, input string) error {
	if t == nil || t.mcpManager == nil {
		return nil
	}
	approval, ok := t.mcpManager.ApprovalForServer(serverName)
	if !ok || approval.ApprovalPolicy == config.MCPProviderApprovalNever {
		return nil
	}
	if approval.ApprovalPolicy == config.MCPProviderApprovalAlways {
		return nil
	}
	grantKey := approval.ProviderID
	if grantKey == "" {
		grantKey = approval.ServerName
	}
	if approval.ApprovalPolicy == config.MCPProviderApprovalOnce {
		t.mcpApprovalMu.Lock()
		_, approved := t.mcpApprovalGrants[grantKey]
		t.mcpApprovalMu.Unlock()
		if approved {
			return nil
		}
	}
	reason := fmt.Sprintf("MCP provider %q requires approval to call tool %q on server %q", approval.DisplayName, toolName, approval.ServerName)
	if t.mcpApprovalPrompter == nil {
		return fmt.Errorf("%s, but no permission prompter is available", reason)
	}
	decision := t.mcpApprovalPrompter.Decide(&PermissionRequest{
		ToolName:     "mcp",
		Input:        input,
		CurrentMode:  PermissionPrompt,
		RequiredMode: PermissionPrompt,
		Reason:       reason,
	})
	if decision != PromptAllow {
		denied := strings.TrimSpace(t.mcpApprovalPrompter.GetDeniedReason())
		if denied == "" {
			denied = "MCP tool call denied by user"
		}
		return fmt.Errorf("%s", denied)
	}
	if approval.ApprovalPolicy == config.MCPProviderApprovalOnce {
		t.mcpApprovalMu.Lock()
		if t.mcpApprovalGrants == nil {
			t.mcpApprovalGrants = map[string]struct{}{}
		}
		t.mcpApprovalGrants[grantKey] = struct{}{}
		t.mcpApprovalMu.Unlock()
	}
	return nil
}

// qualifyMcpToolName implements the qualify mcp tool name operation.
func qualifyMcpToolName(serverName, toolName string) string {
	toolName = strings.TrimSpace(toolName)
	if strings.Contains(toolName, "::") || strings.Contains(toolName, "/") {
		return toolName
	}
	return strings.TrimSpace(serverName) + "::" + toolName
}
