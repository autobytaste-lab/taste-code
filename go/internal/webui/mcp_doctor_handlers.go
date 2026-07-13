// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"net/http"
	"strings"

	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
)

// Server.handleMCPDoctor implements the handle mcp doctor operation for the Server receiver.
func (s *Server) handleMCPDoctor(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, s.mcpDoctorResponse())
}

// Server.mcpDoctorResponse implements the mcp doctor response operation for the Server receiver.
func (s *Server) mcpDoctorResponse() mcpDoctorResponse {
	if s == nil || s.cfg.MCPManager == nil {
		return mcpDoctorResponse{
			Ready:       false,
			ServerCount: 0,
			Servers: []mcpReadinessDiagnostic{
				{
					ServerName: "mcp",
					Ready:      false,
					State:      "not_configured",
					Auth:       mcppkg.MCPAuthDiagnostic{Configured: false, Source: "none"},
					NextAction: &mcpNextAction{
						Kind:    "configure_mcp",
						Label:   "Configure an MCP server",
						Message: "No MCP server manager is active for this runtime.",
					},
				},
			},
		}
	}

	snapshots := s.cfg.MCPManager.StatusSnapshots()
	servers := make([]mcpReadinessDiagnostic, 0, len(snapshots))
	response := mcpDoctorResponse{Ready: true, ServerCount: len(snapshots)}
	for _, snapshot := range snapshots {
		diag := mcpReadinessDiagnosticFromSnapshot(snapshot)
		servers = append(servers, diag)
		if diag.Ready {
			response.ReadyCount++
		} else {
			response.Ready = false
			response.BlockedCount++
		}
		if diag.State == "degraded" || diag.LastError != "" || diag.PreviousError != "" {
			response.DegradedCount++
		}
	}
	response.Servers = servers
	return response
}

// mcpReadinessDiagnosticFromSnapshot implements the mcp readiness diagnostic from snapshot operation.
func mcpReadinessDiagnosticFromSnapshot(snapshot mcppkg.McpServerStatusSnapshot) mcpReadinessDiagnostic {
	state := strings.TrimSpace(snapshot.State)
	if state == "" {
		state = "configured"
	}
	ready := snapshot.Initialized && state == "ready" && snapshot.LastError == "" && !snapshot.Unsupported
	diag := mcpReadinessDiagnostic{
		ServerName:    snapshot.ServerName,
		Ready:         ready,
		State:         state,
		Phase:         snapshot.Phase,
		Transport:     snapshot.Transport,
		Auth:          snapshot.Auth,
		ToolCount:     snapshot.ToolCount,
		PromptCount:   snapshot.PromptCount,
		ResourceCount: snapshot.ResourceCount,
		RestartCount:  snapshot.RestartCount,
		LastError:     snapshot.LastError,
		Reason:        snapshot.Reason,
		Unsupported:   snapshot.Unsupported,
		PreviousState: snapshot.PreviousState,
		PreviousPhase: snapshot.PreviousPhase,
		PreviousError: snapshot.PreviousError,
	}
	diag.NextAction = mcpNextActionForDiagnostic(diag)
	return diag
}

// mcpNextActionForDiagnostic implements the mcp next action for diagnostic operation.
func mcpNextActionForDiagnostic(diag mcpReadinessDiagnostic) *mcpNextAction {
	if diag.Ready {
		return nil
	}
	if !diag.Auth.Configured && diag.Auth.Required {
		if envName := envNameFromAuthSource(diag.Auth.Source); envName != "" {
			return &mcpNextAction{Kind: "set_env", Label: "Set " + envName, EnvVar: envName, Command: "export " + envName + "=...", Message: "Set the token environment variable, then restart or retry MCP."}
		}
		if diag.Auth.Source == "stored_oauth_expired" {
			return &mcpNextAction{Kind: "reconnect_oauth", Label: "Reconnect MCP OAuth", Command: "tastecode mcp auth login --server " + diag.ServerName, Message: nonEmptyString(diag.Auth.Message, "Stored OAuth credentials are expired.")}
		}
		return &mcpNextAction{Kind: "connect_oauth", Label: "Connect MCP OAuth", Command: "tastecode mcp auth login --server " + diag.ServerName, Message: nonEmptyString(diag.Auth.Message, "Authentication is required before this MCP server can be used.")}
	}
	if diag.Unsupported {
		return &mcpNextAction{Kind: "unsupported_transport", Label: "Use a supported MCP transport", Message: nonEmptyString(diag.Reason, "This MCP server transport is not supported by the current runtime.")}
	}
	if strings.TrimSpace(diag.LastError) != "" {
		return &mcpNextAction{Kind: "retry", Label: "Retry MCP server", Command: "tastecode mcp retry " + diag.ServerName, Message: diag.LastError}
	}
	if diag.State == "configured" || diag.State == "starting" {
		return &mcpNextAction{Kind: "wait_or_retry", Label: "Wait for MCP initialization", Message: "The MCP server is configured but not ready yet."}
	}
	return &mcpNextAction{Kind: "inspect", Label: "Inspect MCP server", Message: "Review this MCP server configuration and logs."}
}

// envNameFromAuthSource implements the env name from auth source operation.
func envNameFromAuthSource(source string) string {
	source = strings.TrimSpace(source)
	if strings.HasPrefix(source, "env:") {
		return strings.TrimSpace(strings.TrimPrefix(source, "env:"))
	}
	return ""
}

// nonEmptyString implements the non empty string operation.
func nonEmptyString(value string, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}
