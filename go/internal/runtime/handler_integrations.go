// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Built-in work-ledger, MCP, remote-trigger, and integration handlers.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/workledger"
)

// handleWorkLedgerPruneBuiltin implements the handle work ledger prune builtin operation.
func handleWorkLedgerPruneBuiltin(input string) (string, error) {
	var params struct {
		WorkspaceRoot string `json:"workspace_root,omitempty"`
		Workspace     string `json:"workspace,omitempty"`
		CWD           string `json:"cwd,omitempty"`
		TeamID        string `json:"team_id,omitempty"`
		AgentID       string `json:"agent_id,omitempty"`
		Type          string `json:"type,omitempty"`
		Before        string `json:"before,omitempty"`
		KeepLast      int    `json:"keep_last,omitempty"`
		DryRun        bool   `json:"dry_run,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid work_ledger_prune input: %w", err)
	}
	workspaceRoot := firstNonEmpty(params.WorkspaceRoot, params.Workspace, params.CWD)
	if abs, err := filepath.Abs(strings.TrimSpace(workspaceRoot)); err == nil && strings.TrimSpace(workspaceRoot) != "" {
		workspaceRoot = abs
	}
	var before time.Time
	if strings.TrimSpace(params.Before) != "" {
		parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(params.Before))
		if err != nil {
			parsed, err = time.Parse(time.RFC3339, strings.TrimSpace(params.Before))
		}
		if err != nil {
			return "", fmt.Errorf("invalid before timestamp %q: %w", params.Before, err)
		}
		before = parsed
	}
	result, err := workledger.Prune(workledger.PruneOptions{
		Filter: workledger.Filter{
			WorkspaceRoot: workspaceRoot,
			TeamID:        strings.TrimSpace(params.TeamID),
			AgentID:       strings.TrimSpace(params.AgentID),
			Type:          strings.TrimSpace(params.Type),
		},
		Before:   before,
		KeepLast: params.KeepLast,
		DryRun:   params.DryRun,
	})
	if err != nil {
		return "", err
	}
	return toJSON(map[string]any{
		"source":         "work-ledger",
		"workspace_root": workspaceRoot,
		"result":         result,
	})
}

// handleWorkLedgerBuiltin implements the handle work ledger builtin operation.
func handleWorkLedgerBuiltin(input string) (string, error) {
	var params struct {
		Action        string `json:"action,omitempty"`
		WorkspaceRoot string `json:"workspace_root,omitempty"`
		Workspace     string `json:"workspace,omitempty"`
		CWD           string `json:"cwd,omitempty"`
		TeamID        string `json:"team_id,omitempty"`
		AgentID       string `json:"agent_id,omitempty"`
		Type          string `json:"type,omitempty"`
		Limit         int    `json:"limit,omitempty"`
		Snapshot      *bool  `json:"snapshot,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid work_ledger input: %w", err)
	}
	action := strings.ToLower(strings.TrimSpace(params.Action))
	if action == "" {
		action = "snapshot"
	}
	workspaceRoot := firstNonEmpty(params.WorkspaceRoot, params.Workspace, params.CWD)
	if abs, err := filepath.Abs(strings.TrimSpace(workspaceRoot)); err == nil && strings.TrimSpace(workspaceRoot) != "" {
		workspaceRoot = abs
	}
	filter := workledger.Filter{
		WorkspaceRoot: workspaceRoot,
		TeamID:        strings.TrimSpace(params.TeamID),
		AgentID:       strings.TrimSpace(params.AgentID),
		Type:          strings.TrimSpace(params.Type),
		Limit:         params.Limit,
	}
	switch action {
	case "events", "replay", "list":
		events, err := workledger.Replay(filter)
		if err != nil {
			return "", err
		}
		return toJSON(map[string]any{
			"source":         "work-ledger",
			"workspace_root": workspaceRoot,
			"path":           workledger.Default().Path(),
			"events":         events,
			"count":          len(events),
		})
	case "snapshot", "status", "summary", "get", "show":
		events, err := workledger.Replay(filter)
		if err != nil {
			return "", err
		}
		snapshot := workledger.Reduce(events)
		if strings.TrimSpace(snapshot.WorkspaceRoot) == "" {
			snapshot.WorkspaceRoot = workspaceRoot
		}
		return toJSON(map[string]any{
			"source":         "work-ledger",
			"workspace_root": workspaceRoot,
			"path":           workledger.Default().Path(),
			"snapshot":       snapshot,
			"events":         events,
			"count":          len(events),
		})
	default:
		return "", fmt.Errorf("unknown work_ledger action %q", params.Action)
	}
}

// handleListMcpResourcesBuiltin lists resources from MCP servers.
func handleListMcpResourcesBuiltin(input string) (string, error) {
	var params struct {
		Server string `json:"server,omitempty"`
	}
	_ = json.Unmarshal([]byte(input), &params)
	if params.Server != "" {
		if resolved, ok := defaultMcpRegistry.ResolveServerName(params.Server); ok {
			params.Server = resolved
		}
		resources, err := defaultMcpRegistry.ListResources(params.Server)
		if err != nil {
			return "", err
		}
		return toJSON(map[string]interface{}{
			"server":    params.Server,
			"resources": resources,
			"count":     len(resources),
		})
	}

	type serverResources struct {
		Server    string            `json:"server"`
		Resources []McpResourceInfo `json:"resources"`
		Status    string            `json:"status"`
	}
	servers := defaultMcpRegistry.ListServers()
	out := make([]serverResources, 0, len(servers))
	count := 0
	for _, server := range servers {
		item := serverResources{
			Server:    server.ServerName,
			Resources: nil,
			Status:    server.Status.String(),
		}
		if server.Status == McpConnected {
			item.Resources = server.Resources
			count += len(server.Resources)
		}
		out = append(out, item)
	}
	return toJSON(map[string]interface{}{
		"servers":   out,
		"resources": out,
		"count":     count,
	})
}

// handleReadMcpResourceBuiltin reads a resource from an MCP server.
func handleReadMcpResourceBuiltin(input string) (string, error) {
	var params struct {
		Server string `json:"server,omitempty"`
		URI    string `json:"uri"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.URI == "" {
		return "", fmt.Errorf("read_mcp_resource requires uri")
	}
	if params.Server != "" {
		if resolved, ok := defaultMcpRegistry.ResolveServerName(params.Server); ok {
			params.Server = resolved
		}
		resource, err := defaultMcpRegistry.ReadResource(params.Server, params.URI)
		if err != nil {
			return "", err
		}
		return toJSON(map[string]interface{}{
			"server":   params.Server,
			"resource": resource,
		})
	}
	for _, server := range defaultMcpRegistry.ListServers() {
		if server.Status != McpConnected {
			continue
		}
		for _, resource := range server.Resources {
			if resource.URI == params.URI {
				return toJSON(map[string]interface{}{
					"server":   server.ServerName,
					"resource": resource,
				})
			}
		}
	}
	return "", fmt.Errorf("resource %q not found on connected MCP servers", params.URI)
}

// handleMcpAuthBuiltin handles MCP server authentication.
func handleMcpAuthBuiltin(input string) (string, error) {
	var params struct {
		Server string `json:"server"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.Server == "" {
		return "", fmt.Errorf("mcp_auth requires server")
	}
	if resolved, ok := defaultMcpRegistry.ResolveServerName(params.Server); ok {
		params.Server = resolved
	}
	server, ok := defaultMcpRegistry.GetServer(params.Server)
	if !ok {
		return toJSON(map[string]interface{}{
			"server":  params.Server,
			"status":  McpDisconnected.String(),
			"message": "server not registered",
		})
	}
	return toJSON(map[string]interface{}{
		"server":  params.Server,
		"status":  server.Status.String(),
		"message": "authentication must be completed by the configured MCP transport",
	})
}

// handleRemoteTriggerBuiltin triggers a remote action.
func handleRemoteTriggerBuiltin(input string) (string, error) {
	var params struct {
		URL     string            `json:"url"`
		Method  string            `json:"method,omitempty"`
		Headers map[string]string `json:"headers,omitempty"`
		Body    string            `json:"body,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.URL == "" {
		return "", fmt.Errorf("remote_trigger requires url")
	}
	method := strings.ToUpper(strings.TrimSpace(params.Method))
	if method == "" {
		method = http.MethodGet
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodHead:
	default:
		return "", fmt.Errorf("unsupported HTTP method: %s", method)
	}
	var body io.Reader
	if params.Body != "" {
		body = strings.NewReader(params.Body)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, params.URL, body)
	if err != nil {
		return "", fmt.Errorf("create remote trigger request: %w", err)
	}
	req.Header.Set("User-Agent", "tastecode-go-tools/0.1")
	for key, value := range params.Headers {
		if strings.TrimSpace(key) != "" {
			req.Header.Set(key, value)
		}
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return toJSON(map[string]interface{}{
			"url":     params.URL,
			"method":  method,
			"error":   err.Error(),
			"success": false,
		})
	}
	defer resp.Body.Close()
	data, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return toJSON(map[string]interface{}{
			"url":         params.URL,
			"method":      method,
			"status_code": resp.StatusCode,
			"error":       readErr.Error(),
			"success":     false,
		})
	}
	text := string(data)
	if len(text) > 8192 {
		text = fmt.Sprintf("%s\n\n[response truncated - %d bytes total]", text[:8192], len(data))
	}
	return toJSON(map[string]interface{}{
		"url":         params.URL,
		"method":      method,
		"status_code": resp.StatusCode,
		"body":        text,
		"success":     resp.StatusCode >= 200 && resp.StatusCode < 300,
	})
}

// handleMcpToolBuiltin executes a tool from an MCP server.
func handleMcpToolBuiltin(input string) (string, error) {
	var params struct {
		Server    string                 `json:"server"`
		Tool      string                 `json:"tool"`
		Arguments map[string]interface{} `json:"arguments,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid mcp input: %w", err)
	}
	if params.Server == "" || params.Tool == "" {
		return "", fmt.Errorf("mcp requires server and tool")
	}
	if resolved, ok := defaultMcpRegistry.ResolveServerName(params.Server); ok {
		params.Server = resolved
	}
	tools, err := defaultMcpRegistry.ListTools(params.Server)
	if err != nil {
		return "", err
	}
	if params.Tool == "__list_tools" || params.Tool == "list_tools" {
		return toJSON(map[string]interface{}{
			"server": params.Server,
			"tools":  tools,
			"count":  len(tools),
		})
	}
	for _, tool := range tools {
		if tool.Name == params.Tool {
			return toJSON(map[string]interface{}{
				"server": params.Server,
				"tool":   params.Tool,
				"status": "error",
				"error":  "tool execution requires an active MCP client transport",
			})
		}
	}
	return "", fmt.Errorf("tool %q not found on MCP server %q", params.Tool, params.Server)
}

// handleTestingPermissionBuiltin is a test-only permission verification tool.
func handleTestingPermissionBuiltin(input string) (string, error) {
	var params struct {
		Action string `json:"action"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil || params.Action == "" {
		return "", fmt.Errorf("testing_permission requires action")
	}
	result, _ := toJSON(map[string]interface{}{
		"action":  params.Action,
		"allowed": true,
	})
	return result, nil
}
