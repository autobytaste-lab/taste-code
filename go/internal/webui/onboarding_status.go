// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"strings"

	mcpproviderpkg "github.com/autobytaste-lab/tastecode-go/internal/mcpprovider"
)

func (s *Server) onboardingStatus() onboardingStatusResponse {
	provider := s.onboardingProviderStatus()
	workspace := s.onboardingWorkspaceStatus()
	runtime := onboardingRuntimeStatus{
		Ready:          true,
		Status:         "connected",
		SessionID:      strings.TrimSpace(s.cfg.SessionID),
		CWD:            strings.TrimSpace(s.cfg.CWD),
		PermissionMode: strings.TrimSpace(s.cfg.PermissionMode),
		SessionBackend: defaultSessionBackend(firstNonEmpty(s.cfg.SessionURI, s.cfg.AutosavePath)),
		SessionURI:     firstNonEmpty(s.cfg.SessionURI, s.cfg.AutosavePath),
		AutosavePath:   strings.TrimSpace(s.cfg.AutosavePath),
		ContextUsed:    s.cfg.ContextUsed,
		ContextMax:     s.cfg.ContextMax,
	}
	if strings.TrimSpace(s.cfg.SessionBackend) != "" {
		runtime.SessionBackend = strings.TrimSpace(s.cfg.SessionBackend)
	}
	plugins := onboardingPluginIntegrationStatus(s.pluginsResponse())
	mcp := onboardingMCPIntegrationStatus(s.mcpProvidersResponse())
	diagnostics := []onboardingDiagnostic{}
	if !provider.Ready {
		diagnostics = append(diagnostics, onboardingDiagnostic{
			Category: "provider",
			Code:     provider.Status,
			Severity: "warning",
			Summary:  "Provider/model setup is not complete.",
			Action:   "Open Settings and configure an active provider and model.",
			Details:  provider.Error,
		})
	}
	if !workspace.Ready {
		diagnostics = append(diagnostics, onboardingDiagnostic{
			Category: "workspace",
			Code:     workspace.Status,
			Severity: "warning",
			Summary:  "Workspace/session setup is not complete.",
			Action:   "Select a workspace before starting the first chat.",
		})
	}
	if plugins.Failed > 0 {
		diagnostics = append(diagnostics, onboardingDiagnostic{Category: "plugin", Code: "failed", Severity: "warning", Summary: "One or more plugins failed to load or set up.", Action: "Open Plugins and review setup details."})
	} else if plugins.NeedsAction > 0 {
		diagnostics = append(diagnostics, onboardingDiagnostic{Category: "plugin", Code: "needs_action", Severity: "info", Summary: "One or more plugins need setup.", Action: "Open Plugins and complete required configuration."})
	}
	if mcp.Failed > 0 {
		diagnostics = append(diagnostics, onboardingDiagnostic{Category: "mcp", Code: "failed", Severity: "warning", Summary: "One or more MCP providers failed health checks.", Action: "Open MCP provider settings and review setup details."})
	} else if mcp.NeedsAction > 0 {
		diagnostics = append(diagnostics, onboardingDiagnostic{Category: "mcp", Code: "needs_action", Severity: "info", Summary: "One or more MCP providers need setup.", Action: "Open MCP provider settings and complete required configuration."})
	}
	ready := runtime.Ready && provider.Ready && workspace.Ready && (plugins.Ready || mcp.Ready)
	return onboardingStatusResponse{
		Runtime:         runtime,
		Provider:        provider,
		Plugins:         plugins,
		MCP:             mcp,
		Workspace:       workspace,
		Diagnostics:     diagnostics,
		RecommendedStep: recommendedStepForOnboarding(provider, plugins, mcp, workspace),
		Ready:           ready,
	}
}

func (s *Server) onboardingProviderStatus() onboardingProviderStatus {
	active := s.currentProviderResult(s.providersResponse().Providers)
	configuredProvider := strings.TrimSpace(s.cfg.Provider)
	configuredModel := strings.TrimSpace(s.cfg.Model)
	provider := configuredProvider
	model := configuredModel
	if configuredProvider != "" || configuredModel != "" {
		provider = firstNonEmpty(configuredProvider, active.Provider, active.ID)
		model = firstNonEmpty(configuredModel, active.Model)
	}
	status := "configured"
	ready := strings.TrimSpace(provider) != "" && strings.TrimSpace(model) != ""
	if !ready {
		status = "missing_configuration"
	}
	if strings.TrimSpace(s.cfg.ProviderError) != "" {
		status = "provider_error"
		ready = false
	}
	return onboardingProviderStatus{
		Ready:          ready,
		Status:         status,
		Provider:       provider,
		ProviderID:     active.ID,
		ProviderLabel:  active.Label,
		Model:          model,
		ModelProfileID: "",
		BaseURL:        active.BaseURL,
		Auth:           active.Auth,
		Health:         strings.TrimSpace(s.cfg.ProviderHealth),
		Error:          strings.TrimSpace(s.cfg.ProviderError),
	}
}

func (s *Server) onboardingWorkspaceStatus() onboardingWorkspaceStatus {
	cwd := strings.TrimSpace(s.cfg.CWD)
	sessionID := strings.TrimSpace(s.cfg.SessionID)
	status := "ready"
	ready := cwd != "" && sessionID != ""
	if cwd == "" {
		status = "missing_workspace"
	} else if sessionID == "" {
		status = "missing_session"
	}
	sessionURI := firstNonEmpty(s.cfg.SessionURI, s.cfg.AutosavePath)
	backend := strings.TrimSpace(s.cfg.SessionBackend)
	if backend == "" {
		backend = defaultSessionBackend(sessionURI)
	}
	return onboardingWorkspaceStatus{
		Ready:          ready,
		Status:         status,
		CWD:            cwd,
		SessionID:      sessionID,
		SessionBackend: backend,
		SessionURI:     sessionURI,
	}
}

func onboardingPluginIntegrationStatus(response pluginsResponse) onboardingIntegrationStatus {
	status := onboardingIntegrationStatus{Total: len(response.Plugins) + len(response.Failures)}
	for _, plugin := range response.Plugins {
		state := strings.ToLower(strings.TrimSpace(plugin.State))
		if !plugin.Enabled || state == "disabled" {
			status.Disabled++
			continue
		}
		if strings.TrimSpace(plugin.LastError) != "" || state == "error" || state == "failed" {
			status.Failed++
			continue
		}
		if state == "needs_credentials" || state == "needs-credentials" || state == "needs_setup" || state == "setup_required" {
			status.NeedsAction++
			continue
		}
		if state == "ready" || state == "running" || state == "loaded" || state == "" {
			status.ReadyCount++
			continue
		}
		status.NeedsAction++
	}
	status.Failed += len(response.Failures)
	return finalizeOnboardingIntegrationStatus(status)
}

func onboardingMCPIntegrationStatus(response mcpproviderpkg.Response) onboardingIntegrationStatus {
	status := onboardingIntegrationStatus{Total: len(response.Providers) + len(response.Failures)}
	for _, provider := range response.Providers {
		state := strings.ToLower(strings.TrimSpace(provider.Status))
		if !provider.Active || state == "disabled" {
			status.Disabled++
			continue
		}
		if strings.TrimSpace(provider.LastError) != "" || state == "error" || state == "failed" || state == "unhealthy" {
			status.Failed++
			continue
		}
		if len(provider.MissingSecrets) > 0 || state == "needs_auth" || state == "needs_configuration" || state == "needs_action" || state == "blocked" {
			status.NeedsAction++
			continue
		}
		if state == "ready" || state == "running" || state == "healthy" || state == "" {
			status.ReadyCount++
			continue
		}
		status.NeedsAction++
	}
	status.Failed += len(response.Failures)
	return finalizeOnboardingIntegrationStatus(status)
}

func finalizeOnboardingIntegrationStatus(status onboardingIntegrationStatus) onboardingIntegrationStatus {
	status.Ready = status.ReadyCount > 0
	switch {
	case status.Total == 0:
		status.Status = "not_configured"
	case status.Ready && (status.Failed > 0 || status.NeedsAction > 0 || status.Disabled > 0):
		status.Status = "ready_with_warnings"
	case status.Ready:
		status.Status = "ready"
	case status.Failed > 0:
		status.Status = "failed"
	case status.NeedsAction > 0:
		status.Status = "needs_action"
	case status.Disabled > 0:
		status.Status = "disabled"
	default:
		status.Status = "not_configured"
	}
	return status
}

func recommendedStepForOnboarding(provider onboardingProviderStatus, plugins onboardingIntegrationStatus, mcp onboardingIntegrationStatus, workspace onboardingWorkspaceStatus) onboardingRecommendedNextStep {
	if !provider.Ready {
		return onboardingRecommendedNextStep{ID: "configure_provider", Title: "Configure provider", Message: "Choose a provider and model before starting your first chat.", Action: "open_settings"}
	}
	if !workspace.Ready {
		return onboardingRecommendedNextStep{ID: "select_workspace", Title: "Select workspace", Message: "Choose a workspace so TasteCode can save sessions and run tools safely.", Action: "open_workspace_picker"}
	}
	if !plugins.Ready && !mcp.Ready {
		return onboardingRecommendedNextStep{ID: "configure_integration", Title: "Enable an integration", Message: "Enable a bundled plugin or MCP provider to complete the release smoke path.", Action: "open_plugins"}
	}
	return onboardingRecommendedNextStep{ID: "start_chat", Title: "Start first chat", Message: "TasteCode is ready for your first workflow.", Action: "focus_composer"}
}
