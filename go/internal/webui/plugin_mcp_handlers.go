// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	"github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
	mcpproviderpkg "github.com/autobytaste-lab/tastecode-go/internal/mcpprovider"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

// Server.handlePlugins implements the handle plugins operation for the Server receiver.
func (s *Server) handlePlugins(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, s.pluginsResponse())
}

// Server.handleMCPProviders implements the handle mcp providers operation for the Server receiver.
func (s *Server) handleMCPProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, mcpproviderpkg.VisibleResponse(s.mcpProvidersResponse()))
}

// Server.handleMCPProviderCatalog implements the handle mcp provider catalog operation for the
// Server receiver.
func (s *Server) handleMCPProviderCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	catalog, err := mcpproviderpkg.FetchMarketplaceCatalog(ctx, mcpproviderpkg.MarketplaceCatalogOptions{
		URL:       r.URL.Query().Get("url"),
		CachePath: filepath.Join(webUIConfigHome(s.cfg.ConfigHome), "mcp-marketplace-catalog.json"),
		TTL:       time.Hour,
	})
	if err != nil {
		apiErr := apiErrorFrom(err, "catalog_unreachable", "Could not load marketplace catalog.")
		status := http.StatusBadGateway
		if apiErr.Code == "catalog_invalid_url" {
			status = http.StatusBadRequest
		}
		writeAPIError(w, status, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, catalog)
}

// Server.handleMCPProviderInstallTemplate implements the handle mcp provider install template
// operation for the Server receiver.
func (s *Server) handleMCPProviderInstallTemplate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req mcpProviderInstallTemplateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, APIError{Code: "invalid_json", Message: "Request body is not valid JSON.", Detail: err.Error()})
		return
	}
	result, err := mcpproviderpkg.RenderMarketplaceTemplate(mcpproviderpkg.MarketplaceRenderInput{
		Template:  req.Template,
		Values:    req.Values,
		SecretEnv: req.SecretEnv,
	})
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorFrom(err, "template_invalid", "Marketplace template is invalid."))
		return
	}
	if len(result.Missing) > 0 || req.PreviewOnly {
		response := mcpProviderInstallTemplateResponse{
			Parameters: result.Parameters,
			Missing:    result.Missing,
		}
		if len(result.Missing) > 0 && !req.PreviewOnly {
			apiErr := APIError{
				Code:       "template_missing_parameters",
				Message:    fmt.Sprintf("This template needs %d value(s) before it can be installed.", len(result.Missing)),
				Stage:      "template_render",
				Suggestion: "Fill in the required fields and try again.",
			}
			writeAPIErrorWithMissing(w, http.StatusUnprocessableEntity, apiErr, response)
			return
		}
		writeJSON(w, http.StatusOK, response)
		return
	}
	enabled := false
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if s.mcpProviderMarketplaceConflict(result.ProviderID, result.ServerKey) {
		writeAPIError(w, http.StatusConflict, APIError{
			Code:       "provider_conflict",
			Message:    fmt.Sprintf("A provider named %q already exists.", result.DisplayName),
			Stage:      "settings_write",
			Suggestion: "Remove the existing provider or choose a different template key before installing.",
			Metadata: map[string]string{
				"providerId": result.ProviderID,
				"serverKey":  result.ServerKey,
			},
		})
		return
	}
	if _, err := config.UpsertGlobalMCPServer(webUISettingsPath(s.cfg.CWD), result.ServerKey, result.SettingsConfig); err != nil {
		writeAPIError(w, http.StatusInternalServerError, APIError{Code: "settings_write_failed", Message: "Could not save MCP server settings.", Detail: err.Error(), Stage: "settings_write"})
		return
	}
	metadata := config.RuntimeMCPInstalledProvider{
		Origin:      string(mcpproviderpkg.OriginMarketplace),
		DisplayName: result.DisplayName,
		Description: result.Description,
		SourceURL:   result.SourceURL,
		Homepage:    result.Homepage,
		ServerKey:   result.ServerKey,
	}
	if err := config.SetMCPInstalledProviderInSettings(s.cfg.CWD, result.ProviderID, metadata); err != nil {
		writeAPIError(w, http.StatusInternalServerError, APIError{Code: "provider_metadata_write_failed", Message: "Could not save installed provider metadata.", Detail: err.Error(), Stage: "provider_metadata_write"})
		return
	}
	if err := config.SetMCPProviderStateInSettings(s.cfg.CWD, result.ProviderID, enabled); err != nil {
		writeAPIError(w, http.StatusInternalServerError, APIError{Code: "provider_state_write_failed", Message: "Could not save provider enabled state.", Detail: err.Error(), Stage: "provider_state_write"})
		return
	}
	s.cfg.RuntimeConfig.FeatureConfig.MCPProviders.SetInstalledProvider(result.ProviderID, metadata)
	s.cfg.RuntimeConfig.FeatureConfig.MCPProviders.SetProviderState(result.ProviderID, enabled)
	if s.cfg.RuntimeConfig.FeatureConfig.Mcp.Servers == nil {
		s.cfg.RuntimeConfig.FeatureConfig.Mcp.Servers = map[string]config.ScopedMcpServerConfig{}
	}
	s.cfg.RuntimeConfig.FeatureConfig.Mcp.Servers[result.ServerKey] = config.ScopedMcpServerConfig{
		Scope:  config.ConfigSourceUser,
		Config: result.RuntimeConfig,
	}
	activationStatus := "not_requested"
	var warning *APIError
	if enabled {
		activationStatus = "enabled"
		provider, ok := s.findMCPProvider(result.ProviderID)
		if !ok {
			activationStatus = "failed"
			apiErr := APIError{Code: "provider_installed_activation_failed", Message: "Installed provider, but activation failed.", Detail: "installed provider could not be resolved", Stage: "runtime_activation", Suggestion: "Refresh providers and retry enabling this provider."}
			warning = &apiErr
		} else if err := s.applyMCPProviderRuntimeState(provider, true); err != nil {
			activationStatus = marketplaceActivationStatus(err)
			apiErr := APIError{Code: "provider_installed_activation_failed", Message: "Installed provider, but activation failed.", Detail: err.Error(), Stage: "runtime_activation", Suggestion: "Review provider requirements, set missing secrets, then retry the provider."}
			warning = &apiErr
		}
	}
	writeJSON(w, http.StatusCreated, mcpProviderInstallTemplateResponse{
		ProviderID:       result.ProviderID,
		ServerKey:        result.ServerKey,
		DisplayName:      result.DisplayName,
		ConfigPreview:    result.ConfigPreview,
		Parameters:       result.Parameters,
		Providers:        s.mcpProvidersResponse(),
		Installed:        true,
		ActivationStatus: activationStatus,
		Warning:          warning,
	})
}

// Server.handleMCPProviderInstallCustom implements the handle mcp provider install custom
// operation for the Server receiver.
func (s *Server) handleMCPProviderInstallCustom(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req mcpProviderInstallCustomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, APIError{Code: "invalid_json", Message: "Request body is not valid JSON.", Detail: err.Error()})
		return
	}
	serverKey, serverConfig, runtimeConfig, metadata, err := buildCustomRemoteMCPProvider(req)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorFrom(err, "custom_provider_invalid", "Custom remote MCP provider is invalid."))
		return
	}
	providerID := mcpproviderpkg.ManualProviderID(serverKey)
	if s.mcpProviderMarketplaceConflict(providerID, serverKey) {
		writeAPIError(w, http.StatusConflict, APIError{
			Code:       "provider_conflict",
			Message:    fmt.Sprintf("An MCP provider named %q already exists.", metadata.DisplayName),
			Stage:      "settings_write",
			Suggestion: "Choose a unique server key or remove the existing provider first.",
			Metadata: map[string]string{
				"providerId": providerID,
				"serverKey":  serverKey,
			},
		})
		return
	}
	if _, err := config.UpsertGlobalMCPServer(webUISettingsPath(s.cfg.CWD), serverKey, serverConfig); err != nil {
		writeAPIError(w, http.StatusInternalServerError, APIError{Code: "settings_write_failed", Message: "Could not save MCP server settings.", Detail: err.Error(), Stage: "settings_write"})
		return
	}
	if err := config.SetMCPInstalledProviderInSettings(s.cfg.CWD, providerID, metadata); err != nil {
		writeAPIError(w, http.StatusInternalServerError, APIError{Code: "provider_metadata_write_failed", Message: "Could not save installed provider metadata.", Detail: err.Error(), Stage: "provider_metadata_write"})
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if err := config.SetMCPProviderStateInSettings(s.cfg.CWD, providerID, enabled); err != nil {
		writeAPIError(w, http.StatusInternalServerError, APIError{Code: "provider_state_write_failed", Message: "Could not save provider enabled state.", Detail: err.Error(), Stage: "provider_state_write"})
		return
	}
	if strings.TrimSpace(req.ApprovalPolicy) != "" {
		policy := config.NormalizeMCPProviderApprovalPolicy(req.ApprovalPolicy)
		if err := config.SetMCPProviderApprovalPolicyInSettings(s.cfg.CWD, providerID, policy); err != nil {
			writeAPIError(w, http.StatusInternalServerError, APIError{Code: "provider_approval_write_failed", Message: "Could not save provider approval policy.", Detail: err.Error(), Stage: "provider_approval_write"})
			return
		}
		s.cfg.RuntimeConfig.FeatureConfig.MCPProviders.SetApprovalPolicy(providerID, policy)
	}
	s.cfg.RuntimeConfig.FeatureConfig.MCPProviders.SetInstalledProvider(providerID, metadata)
	s.cfg.RuntimeConfig.FeatureConfig.MCPProviders.SetProviderState(providerID, enabled)
	if s.cfg.RuntimeConfig.FeatureConfig.Mcp.Servers == nil {
		s.cfg.RuntimeConfig.FeatureConfig.Mcp.Servers = map[string]config.ScopedMcpServerConfig{}
	}
	s.cfg.RuntimeConfig.FeatureConfig.Mcp.Servers[serverKey] = config.ScopedMcpServerConfig{Scope: config.ConfigSourceUser, Config: runtimeConfig}
	activationStatus := "disabled"
	var warning *APIError
	if enabled {
		activationStatus = "enabled"
		provider, ok := s.findMCPProvider(providerID)
		if !ok {
			activationStatus = "failed"
			apiErr := APIError{Code: "custom_provider_activation_failed", Message: "Installed custom MCP provider, but activation failed.", Detail: "installed provider could not be resolved", Stage: "runtime_activation", Suggestion: "Refresh providers and retry enabling this provider."}
			warning = &apiErr
		} else if err := s.applyMCPProviderRuntimeState(provider, true); err != nil {
			activationStatus = marketplaceActivationStatus(err)
			apiErr := APIError{Code: "custom_provider_activation_failed", Message: "Installed custom MCP provider, but activation failed.", Detail: err.Error(), Stage: "runtime_activation", Suggestion: "Review the URL and authentication headers, then retry the provider."}
			warning = &apiErr
		}
	}
	writeJSON(w, http.StatusCreated, mcpProviderInstallCustomResponse{
		ProviderID:       providerID,
		ServerKey:        serverKey,
		DisplayName:      metadata.DisplayName,
		Providers:        s.mcpProvidersResponse(),
		Installed:        true,
		ActivationStatus: activationStatus,
		Warning:          warning,
	})
}

// buildCustomRemoteMCPProvider implements the build custom remote mcp provider operation.
func buildCustomRemoteMCPProvider(req mcpProviderInstallCustomRequest) (string, map[string]any, config.McpServerConfig, config.RuntimeMCPInstalledProvider, error) {
	serverKey := sanitizeCustomMCPServerKey(req.ServerKey)
	if serverKey == "" {
		serverKey = sanitizeCustomMCPServerKey(req.DisplayName)
	}
	if serverKey == "" {
		return "", nil, nil, config.RuntimeMCPInstalledProvider{}, fmt.Errorf("server key is required")
	}
	remoteURL := strings.TrimSpace(req.URL)
	parsedURL, err := url.Parse(remoteURL)
	if err != nil || parsedURL == nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return "", nil, nil, config.RuntimeMCPInstalledProvider{}, fmt.Errorf("a valid remote MCP URL is required")
	}
	if parsedURL.Scheme != "https" && parsedURL.Scheme != "http" {
		return "", nil, nil, config.RuntimeMCPInstalledProvider{}, fmt.Errorf("remote MCP URL must use http or https")
	}
	transport := strings.ToLower(strings.TrimSpace(req.Transport))
	if transport == "" {
		transport = "http"
	}
	if transport != "http" && transport != "sse" {
		return "", nil, nil, config.RuntimeMCPInstalledProvider{}, fmt.Errorf("transport must be http or sse")
	}
	headers := cleanStringMap(req.Headers)
	if token := strings.TrimSpace(req.BearerToken); token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	helpers := strings.TrimSpace(req.HeadersHelper)
	serverConfig := map[string]any{"type": transport, "url": remoteURL}
	runtime := &config.McpRemoteServerConfig{Transport: transport, URL: remoteURL}
	if len(headers) > 0 {
		serverConfig["headers"] = headers
		runtime.Headers = headers
	}
	if helpers != "" {
		serverConfig["headers_helper"] = helpers
		runtime.HeadersHelper = &helpers
	}
	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		displayName = serverKey
	}
	metadata := config.RuntimeMCPInstalledProvider{
		Origin:      string(mcpproviderpkg.OriginManual),
		DisplayName: displayName,
		Description: strings.TrimSpace(req.Description),
		Homepage:    remoteURL,
		SourceURL:   remoteURL,
		ServerKey:   serverKey,
	}
	return serverKey, serverConfig, runtime, metadata, nil
}

// sanitizeCustomMCPServerKey implements the sanitize custom mcp server key operation.
func sanitizeCustomMCPServerKey(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// cleanStringMap implements the clean string map operation.
func cleanStringMap(input map[string]string) map[string]string {
	out := map[string]string{}
	for key, value := range input {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key != "" && value != "" {
			out[key] = value
		}
	}
	return out
}

// Server.handleMCPProviderInstallDeepLink implements the handle mcp provider install deep link
// operation for the Server receiver.
func (s *Server) handleMCPProviderInstallDeepLink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req mcpProviderInstallDeepLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, APIError{Code: "invalid_json", Message: "Request body is not valid JSON.", Detail: err.Error()})
		return
	}
	template, err := decodeMCPProviderInstallDeepLink(req.Link)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, APIError{Code: "deeplink_invalid", Message: "MCP install link is invalid.", Detail: err.Error(), Stage: "deeplink_decode", Suggestion: "Copy the install link again or install the provider from the marketplace catalog."})
		return
	}
	result, err := mcpproviderpkg.RenderMarketplaceTemplate(mcpproviderpkg.MarketplaceRenderInput{Template: template})
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorFrom(err, "template_invalid", "Marketplace template is invalid."))
		return
	}
	writeJSON(w, http.StatusOK, mcpProviderInstallDeepLinkResponse{
		Template:      template,
		ConfigPreview: result.ConfigPreview,
		Parameters:    result.Parameters,
		Missing:       result.Missing,
	})
}

// Server.mcpProviderMarketplaceConflict implements the mcp provider marketplace conflict
// operation for the Server receiver.
func (s *Server) mcpProviderMarketplaceConflict(providerID, serverKey string) bool {
	providerID = strings.TrimSpace(providerID)
	serverKey = strings.TrimSpace(serverKey)
	if providerID != "" {
		if _, ok := s.findMCPProvider(providerID); ok {
			return true
		}
	}
	if serverKey != "" {
		if s.cfg.RuntimeConfig.FeatureConfig.Mcp.Servers != nil {
			if _, ok := s.cfg.RuntimeConfig.FeatureConfig.Mcp.Servers[serverKey]; ok {
				return true
			}
		}
	}
	return false
}

// marketplaceActivationStatus implements the marketplace activation status operation.
func marketplaceActivationStatus(err error) string {
	if err == nil {
		return "enabled"
	}
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "missing") || strings.Contains(message, "secret") || strings.Contains(message, "token") || strings.Contains(message, "api key") {
		return "blocked_missing_secret"
	}
	return "failed"
}

// Server.handleMCPProviderAction implements the handle mcp provider action operation for the
// Server receiver.
func (s *Server) handleMCPProviderAction(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.EscapedPath(), "/api/mcp/providers/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) < 1 || len(parts) > 2 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id, err := urlPathUnescape(parts[0])
	if err != nil || strings.TrimSpace(id) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider id is required"})
		return
	}
	if len(parts) == 1 {
		s.handleMCPProviderDetail(w, r, id)
		return
	}
	switch parts[1] {
	case "enabled":
		s.handleMCPProviderEnabledAction(w, r, id)
	case "approval":
		s.handleMCPProviderApprovalAction(w, r, id)
	case "secret":
		s.handleMCPProviderSecretAction(w, r, id)
	case "retry":
		s.handleMCPProviderRetryAction(w, r, id)
	case "oauth":
		s.handleMCPProviderOAuthBeginAction(w, r, id)
	default:
		http.NotFound(w, r)
	}
}

// Server.handleMCPProviderDetail implements the handle mcp provider detail operation for the
// Server receiver.
func (s *Server) handleMCPProviderDetail(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	provider, ok := s.findMCPProvider(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	writeJSON(w, http.StatusOK, mcpProviderDetailResponse{Provider: provider})
}

// Server.handleMCPProviderEnabledAction implements the handle mcp provider enabled action
// operation for the Server receiver.
func (s *Server) handleMCPProviderEnabledAction(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req pluginEnabledRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	provider, ok := s.findMCPProvider(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	if strings.TrimSpace(provider.PluginID) == "" || strings.TrimSpace(provider.DeclaredName) == "" {
		if err := config.SetMCPProviderStateInSettings(s.cfg.CWD, provider.ID, req.Enabled); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		s.cfg.RuntimeConfig.FeatureConfig.MCPProviders.SetProviderState(provider.ID, req.Enabled)
	} else {
		if err := config.SetPluginStateInSettings(s.cfg.CWD, provider.PluginID, req.Enabled); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		s.cfg.PluginConfig.SetPluginState(provider.PluginID, req.Enabled)
		s.setLivePluginState(provider.PluginID, req.Enabled)
		s.applyBundledServicePluginState(r.Context(), provider.PluginID, req.Enabled)
	}
	if err := s.applyMCPProviderRuntimeState(provider, req.Enabled); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.mcpProvidersResponse())
}

// Server.handleMCPProviderApprovalAction implements the handle mcp provider approval action
// operation for the Server receiver.
func (s *Server) handleMCPProviderApprovalAction(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req mcpProviderApprovalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	provider, ok := s.findMCPProvider(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	policy := config.NormalizeMCPProviderApprovalPolicy(req.ApprovalPolicy)
	if err := config.SetMCPProviderApprovalPolicyInSettings(s.cfg.CWD, provider.ID, policy); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.cfg.RuntimeConfig.FeatureConfig.MCPProviders.SetApprovalPolicy(provider.ID, policy)
	provider.ApprovalPolicy = policy
	if s.cfg.MCPManager != nil && strings.TrimSpace(provider.RuntimeName) != "" {
		s.cfg.MCPManager.SetManagedServerApproval(provider.RuntimeName, provider.ID, provider.DisplayName, policy)
	}
	writeJSON(w, http.StatusOK, s.mcpProvidersResponse())
}

// Server.handleMCPProviderSecretAction implements the handle mcp provider secret action
// operation for the Server receiver.
func (s *Server) handleMCPProviderSecretAction(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	provider, ok := s.findMCPProvider(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	registered, spec, ok := s.pluginBackedMCPProvider(provider)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only plugin-backed MCP providers support secrets"})
		return
	}
	var req pluginMCPSecretRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	key := strings.TrimSpace(req.Key)
	if key == "" || strings.TrimSpace(req.Value) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "secret key and value are required"})
		return
	}
	if !pluginMCPSecretKeyDeclared(spec, key) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "secret key is not declared by this provider"})
		return
	}
	if err := s.setPluginMCPSecret(registered.Metadata.ID, provider.DeclaredName, key, req.Value); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if provider.Active {
		updated, _ := s.findMCPProvider(id)
		if err := s.reapplyMCPProviderRuntimeState(updated, true); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, s.mcpProvidersResponse())
}

// Server.handleMCPProviderRetryAction implements the handle mcp provider retry action
// operation for the Server receiver.
func (s *Server) handleMCPProviderRetryAction(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	provider, ok := s.findMCPProvider(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, err := s.mcpProviderLifecycleManager().Retry(ctx, provider); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.mcpProvidersResponse())
}

// Server.handleMCPProviderOAuthBeginAction implements the handle mcp provider o auth begin
// action operation for the Server receiver.
func (s *Server) handleMCPProviderOAuthBeginAction(w http.ResponseWriter, r *http.Request, id string) {
	provider, ok := s.findMCPProvider(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	if _, _, ok := s.pluginBackedMCPProvider(provider); !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only plugin-backed MCP providers support OAuth through this endpoint"})
		return
	}
	s.handlePluginMCPOAuthBegin(w, r, provider.PluginID, provider.DeclaredName)
}

// Server.handlePluginMCPGuide implements the handle plugin mcp guide operation for the Server
// receiver.
func (s *Server) handlePluginMCPGuide(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req pluginMCPGuideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	candidate, err := analyzePluginMCPGuideSource(pluginMCPGuideSourceInput{
		Source:          req.Source,
		ServerName:      req.ServerName,
		RequiredSecrets: req.RequiredSecrets,
		SmokeTests:      req.SmokeTests,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	manifest := req.Manifest
	if strings.TrimSpace(manifest.Name) == "" {
		manifest.Name = firstNonEmpty(req.BundleName, "user-mcp")
	}
	bundleDir := s.pluginMCPGuideBundleDir(manifest.Name)
	result, err := writePluginMCPGuideBundle(pluginMCPGuideBundleSpec{
		BundleDir: bundleDir,
		Manifest:  manifest,
		Servers:   map[string]pluginpkg.PluginMcpServerSpec{candidate.ServerName: candidate.Server},
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	pluginID := fmt.Sprintf("%s@%s", result.Manifest.Name, pluginpkg.External)
	if err := config.SetPluginStateInSettings(s.cfg.CWD, pluginID, true); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.cfg.PluginConfig.SetPluginState(pluginID, true)
	s.setLivePluginState(pluginID, true)
	s.applyBundledServicePluginState(r.Context(), pluginID, true)
	writeJSON(w, http.StatusCreated, pluginMCPGuideResponse{
		PluginID:     pluginID,
		ManifestPath: filepath.ToSlash(result.ManifestPath),
		SourceKind:   string(candidate.Kind),
		ServerName:   candidate.ServerName,
		Setup:        candidate.Setup,
		Plugins:      s.pluginsResponse(),
	})
}

// Server.handlePluginAction implements the handle plugin action operation for the Server receiver.
func (s *Server) handlePluginAction(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/plugins/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) < 2 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id, err := urlPathUnescape(parts[0])
	if err != nil || strings.TrimSpace(id) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "plugin id is required"})
		return
	}
	switch {
	case len(parts) == 2 && parts[1] == "enabled":
		s.handlePluginEnabledAction(w, r, id)
	case len(parts) == 2 && parts[1] == "mcp":
		s.handlePluginMCPStatus(w, r, id)
	case len(parts) == 3 && parts[1] == "mcp" && parts[2] == "retry":
		s.handlePluginMCPRetry(w, r, id)
	case len(parts) == 4 && parts[1] == "mcp" && parts[3] == "oauth":
		serverName, err := urlPathUnescape(parts[2])
		if err != nil || strings.TrimSpace(serverName) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mcp server name is required"})
			return
		}
		s.handlePluginMCPOAuthBegin(w, r, id, serverName)
	case len(parts) == 4 && parts[1] == "mcp" && parts[3] == "secret":
		serverName, err := urlPathUnescape(parts[2])
		if err != nil || strings.TrimSpace(serverName) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mcp server name is required"})
			return
		}
		s.handlePluginMCPSecret(w, r, id, serverName)
	case len(parts) == 5 && parts[1] == "mcp" && parts[3] == "tools":
		serverName, err := urlPathUnescape(parts[2])
		if err != nil || strings.TrimSpace(serverName) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mcp server name is required"})
			return
		}
		toolName, err := urlPathUnescape(parts[4])
		if err != nil || strings.TrimSpace(toolName) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tool name is required"})
			return
		}
		s.handlePluginMCPToolCall(w, r, id, serverName, toolName)
	default:
		http.NotFound(w, r)
	}
}

// Server.handlePluginEnabledAction implements the handle plugin enabled action operation for
// the Server receiver.
func (s *Server) handlePluginEnabledAction(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req pluginEnabledRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	if err := config.SetPluginStateInSettings(s.cfg.CWD, id, req.Enabled); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.cfg.PluginConfig.SetPluginState(id, req.Enabled)
	s.setLivePluginState(id, req.Enabled)
	s.applyBundledServicePluginState(r.Context(), id, req.Enabled)
	if err := s.refreshPluginMCPConnectRegistry(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	for _, provider := range s.mcpProvidersResponse().Providers {
		if provider.PluginID != id {
			continue
		}
		if err := s.applyMCPProviderRuntimeState(provider, req.Enabled); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, s.pluginsResponse())
}

// Server.handlePluginMCPStatus implements the handle plugin mcp status operation for the
// Server receiver.
func (s *Server) handlePluginMCPStatus(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	registered, ok := s.findRegisteredPlugin(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "plugin not found"})
		return
	}
	writeJSON(w, http.StatusOK, s.pluginMCPStatusResponse(registered))
}

// Server.handlePluginMCPRetry implements the handle plugin mcp retry operation for the Server
// receiver.
func (s *Server) handlePluginMCPRetry(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	registered, ok := s.findRegisteredPlugin(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "plugin not found"})
		return
	}
	writeJSON(w, http.StatusOK, s.pluginMCPStatusResponse(registered))
}

// Server.handlePluginMCPSecret implements the handle plugin mcp secret operation for the
// Server receiver.
func (s *Server) handlePluginMCPSecret(w http.ResponseWriter, r *http.Request, id string, serverName string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	registered, ok := s.findRegisteredPlugin(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "plugin not found"})
		return
	}
	spec, ok := registered.McpServers[serverName]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mcp server not found"})
		return
	}
	var req pluginMCPSecretRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	key := strings.TrimSpace(req.Key)
	if key == "" || strings.TrimSpace(req.Value) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "secret key and value are required"})
		return
	}
	if !pluginMCPSecretKeyDeclared(spec, key) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "secret key is not declared by this provider"})
		return
	}
	if err := s.setPluginMCPSecret(id, serverName, key, req.Value); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if provider, ok := s.findPluginMCPProvider(id, serverName); ok && provider.Active {
		if err := s.reapplyMCPProviderRuntimeState(provider, true); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, s.pluginMCPStatusResponse(registered))
}

// Server.handlePluginMCPToolCall implements direct plugin MCP tool calls for setup flows.
func (s *Server) handlePluginMCPToolCall(w http.ResponseWriter, r *http.Request, id string, serverName string, toolName string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.cfg.MCPManager == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MCP manager is not configured"})
		return
	}
	provider, ok := s.findPluginMCPProvider(id, serverName)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "plugin MCP provider not found"})
		return
	}
	if !provider.Active {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "plugin MCP provider is disabled"})
		return
	}
	if err := s.applyMCPProviderRuntimeState(provider, true); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	var req struct {
		Arguments map[string]interface{} `json:"arguments"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	result, err := s.cfg.MCPManager.CallTool(ctx, provider.RuntimeName+"::"+strings.TrimSpace(toolName), req.Arguments)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"pluginId":  id,
		"server":    serverName,
		"runtime":   provider.RuntimeName,
		"tool":      toolName,
		"result":    result,
		"providers": s.mcpProvidersResponse(),
	})
}

// Server.handlePluginMCPOAuthBegin implements the handle plugin mcpo auth begin operation for
// the Server receiver.
func (s *Server) handlePluginMCPOAuthBegin(w http.ResponseWriter, r *http.Request, id string, serverName string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	registered, ok := s.findRegisteredPlugin(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "plugin not found"})
		return
	}
	spec, ok := registered.McpServers[serverName]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mcp server not found"})
		return
	}
	if spec.OAuth == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mcp server does not declare OAuth"})
		return
	}
	manager := s.cfg.MCPManager
	if manager == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "MCP manager is not configured"})
		return
	}
	runtimeName := pluginpkg.PluginMcpRuntimeServerName(registered.Metadata.ID, serverName)
	connectServer := s.resolvePluginMCPOAuthServer(serverName, runtimeName)
	if connectServer == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "OAuth MCP server is not configured in the active runtime"})
		return
	}
	result, err := manager.Auth(r.Context(), mcppkg.McpOAuthRequest{Server: connectServer, Action: "begin"})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	authURL := _stringFromAny(result["authorization_url"])
	opened := false
	if authURL != "" && s.cfg.OpenURL != nil {
		if err := s.cfg.OpenURL(authURL); err == nil {
			opened = true
		}
	}
	writeJSON(w, http.StatusOK, pluginMCPOAuthBeginResponse{
		PluginID:         registered.Metadata.ID,
		Server:           serverName,
		ConnectServer:    connectServer,
		Status:           _stringFromAny(result["status"]),
		AuthorizationURL: authURL,
		RedirectURI:      _stringFromAny(result["redirect_uri"]),
		Message:          _stringFromAny(result["message"]),
		Opened:           opened,
		Auth:             result,
	})
}

// Server.handleMcpOAuthCallback implements the handle mcp o auth callback operation for the
// Server receiver.
func (s *Server) handleMcpOAuthCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	manager := s.cfg.MCPManager
	if manager == nil {
		writeMcpOAuthCallbackHTML(w, http.StatusServiceUnavailable, "OAuth unavailable", "MCP manager is not configured.")
		return
	}
	query := r.URL.Query()
	if oauthError := strings.TrimSpace(query.Get("error")); oauthError != "" {
		description := strings.TrimSpace(query.Get("error_description"))
		if description == "" {
			description = oauthError
		}
		writeMcpOAuthCallbackHTML(w, http.StatusBadRequest, "OAuth authorization failed", description)
		return
	}
	code := strings.TrimSpace(query.Get("code"))
	state := strings.TrimSpace(query.Get("state"))
	if code == "" {
		writeMcpOAuthCallbackHTML(w, http.StatusBadRequest, "OAuth authorization failed", "The authorization callback did not include a code.")
		return
	}
	if state == "" {
		writeMcpOAuthCallbackHTML(w, http.StatusBadRequest, "OAuth authorization failed", "The authorization callback did not include state.")
		return
	}
	result, err := manager.Auth(r.Context(), mcppkg.McpOAuthRequest{
		Action: "exchange",
		Code:   code,
		State:  state,
	})
	if err != nil {
		writeMcpOAuthCallbackHTML(w, http.StatusBadRequest, "OAuth authorization failed", err.Error())
		return
	}
	status := _stringFromAny(result["status"])
	if status != "authenticated" {
		message := _stringFromAny(result["message"])
		if message == "" {
			message = fmt.Sprintf("OAuth completed with status %q.", status)
		}
		writeMcpOAuthCallbackHTML(w, http.StatusBadRequest, "OAuth authorization incomplete", message)
		return
	}
	serverName := _stringFromAny(result["server"])
	if serverName != "" {
		go s.reconnectMcpServerAfterOAuth(serverName)
	}
	writeMcpOAuthCallbackHTML(w, http.StatusOK, "OAuth complete", "You can return to TasteCode. The MCP server will reconnect automatically.")
}

// Server.handleTikTokMCPOAuthCallback displays the authorization code/state for
// the TikTok plugin-owned OAuth flow. The plugin handles code exchange through
// tiktok_exchange_code after the user returns to the desktop setup dialog.
var tiktokMCPOAuthCallbacks = struct {
	sync.Mutex
	byState map[string]tiktokMCPOAuthCallbackResponse
}{byState: map[string]tiktokMCPOAuthCallbackResponse{}}

func (s *Server) handleTikTokMCPOAuthCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	query := r.URL.Query()
	state := strings.TrimSpace(query.Get("state"))
	if oauthError := strings.TrimSpace(query.Get("error")); oauthError != "" {
		description := strings.TrimSpace(query.Get("error_description"))
		if description == "" {
			description = oauthError
		}
		if state != "" {
			storeTikTokMCPOAuthCallback(tiktokMCPOAuthCallbackResponse{Received: true, State: state, Error: oauthError, Message: description})
		}
		writeMcpOAuthCallbackHTML(w, http.StatusBadRequest, "TikTok login failed", description)
		return
	}
	code := strings.TrimSpace(query.Get("code"))
	if code == "" || state == "" {
		writeMcpOAuthCallbackHTML(w, http.StatusBadRequest, "TikTok login failed", "The TikTok redirect did not include both code and state.")
		return
	}
	storeTikTokMCPOAuthCallback(tiktokMCPOAuthCallbackResponse{Received: true, Code: code, State: state})
	writeMcpOAuthCallbackHTML(w, http.StatusOK, "TikTok login complete", "TasteCode received the TikTok authorization code. You can return to TasteCode; login will finish automatically.")
}

func (s *Server) handleTikTokMCPOAuthCallbackPending(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	if state == "" {
		writeAPIError(w, http.StatusBadRequest, APIError{Code: "missing_state", Message: "OAuth state is required."})
		return
	}
	tiktokMCPOAuthCallbacks.Lock()
	callback, ok := tiktokMCPOAuthCallbacks.byState[state]
	if ok && strings.TrimSpace(r.URL.Query().Get("consume")) != "false" {
		delete(tiktokMCPOAuthCallbacks.byState, state)
	}
	tiktokMCPOAuthCallbacks.Unlock()
	if !ok {
		writeJSON(w, http.StatusOK, tiktokMCPOAuthCallbackResponse{Received: false, State: state})
		return
	}
	writeJSON(w, http.StatusOK, callback)
}

func storeTikTokMCPOAuthCallback(callback tiktokMCPOAuthCallbackResponse) {
	state := strings.TrimSpace(callback.State)
	if state == "" {
		return
	}
	callback.Received = true
	callback.State = state
	tiktokMCPOAuthCallbacks.Lock()
	tiktokMCPOAuthCallbacks.byState[state] = callback
	tiktokMCPOAuthCallbacks.Unlock()
}

// Server.reconnectMcpServerAfterOAuth implements the reconnect mcp server after o auth
// operation for the Server receiver.
func (s *Server) reconnectMcpServerAfterOAuth(serverName string) {
	if s == nil || s.cfg.MCPManager == nil || strings.TrimSpace(serverName) == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := s.cfg.MCPManager.RestartServer(ctx, serverName); err != nil {
		logger.Default().Error("webui.mcp_oauth_reconnect_failed", err, "server", serverName)
	}
}

// writeMcpOAuthCallbackHTML implements the write mcp o auth callback html operation.
func writeMcpOAuthCallbackHTML(w http.ResponseWriter, status int, title string, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	title = html.EscapeString(strings.TrimSpace(title))
	message = html.EscapeString(strings.TrimSpace(message))
	if title == "" {
		title = "OAuth"
	}
	if message == "" {
		message = "You can return to TasteCode."
	}
	fmt.Fprintf(w, `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title>
<style>
body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;background:#101114;color:#f1f1f1;margin:0;min-height:100vh;display:grid;place-items:center}
main{max-width:520px;padding:32px;text-align:center}
h1{font-size:24px;margin:0 0 12px}
p{color:#b9bec8;line-height:1.5;margin:0}
</style>
</head>
<body><main><h1>%s</h1><p>%s</p></main></body>
</html>`, title, title, message)
}

// Server.pluginsResponse implements the plugins response operation for the Server receiver.
func (s *Server) pluginsResponse() pluginsResponse {
	manager, failures := s.pluginManager()
	items := make([]pluginDTO, 0)
	for _, summary := range manager.Summaries() {
		dto := pluginDTO{
			ID:          summary.ID,
			Name:        summary.Name,
			Description: summary.Description,
			Version:     summary.Version,
			Kind:        summary.Kind.String(),
			Enabled:     summary.Enabled,
			State:       summary.State.String(),
			LastError:   summary.LastError,
			ToolCount:   summary.ToolCount,
			Root:        filepath.ToSlash(summary.Root),
			MCPClient:   pluginMCPClientDTOFromSummary(summary.MCPClient),
		}
		if dto.ID == "" {
			dto.ID = summary.Metadata.ID
		}
		if dto.Name == "" {
			dto.Name = summary.Metadata.Name
		}
		if !summary.UI.IsEmpty() {
			ui := summary.UI
			dto.UI = &ui
		}
		if registered, err := manager.Get(summary.ID); err == nil {
			if rp, ok := registered.(*pluginpkg.RegisteredPlugin); ok {
				dto.MCP = s.pluginMCPSummary(rp)
			}
		}
		if status, ok := s.bundledServiceStatus(dto.ID); ok {
			dto.Service = &status
		}
		items = append(items, dto)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Enabled != items[j].Enabled {
			return items[i].Enabled
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
	failureDTOs := make([]failureDTO, 0, len(failures))
	for _, failure := range failures {
		item := failureDTO{
			PluginRoot: filepath.ToSlash(failure.PluginRoot),
			Kind:       failure.Kind.String(),
			Source:     filepath.ToSlash(failure.Source),
		}
		if failure.Err != nil {
			item.Error = failure.Err.Error()
		}
		failureDTOs = append(failureDTOs, item)
	}
	return pluginsResponse{Plugins: items, Failures: failureDTOs}
}

// Server.mcpProvidersResponse implements the mcp providers response operation for the Server receiver.
func (s *Server) mcpProvidersResponse() mcpproviderpkg.Response {
	manager, failures := s.pluginManager()
	_ = s.refreshPluginMCPConnectRegistryForManager(manager)
	return mcpproviderpkg.Compile(mcpproviderpkg.CompileInput{
		PluginManager:  manager,
		PluginFailures: failures,
		RuntimeConfig:  s.cfg.RuntimeConfig,
		MCPManager:     s.cfg.MCPManager,
		SecretPresent:  s.hasPluginMCPSecret,
	})
}

// Server.findMCPProvider implements the find mcp provider operation for the Server receiver.
func (s *Server) findMCPProvider(id string) (mcpproviderpkg.Provider, bool) {
	response := s.mcpProvidersResponse()
	for _, provider := range response.Providers {
		if provider.ID == id || provider.RuntimeName == id {
			return provider, true
		}
	}
	return mcpproviderpkg.Provider{}, false
}

// Server.findPluginMCPProvider implements the find plugin mcp provider operation for the Server
// receiver.
func (s *Server) findPluginMCPProvider(pluginID, declaredName string) (mcpproviderpkg.Provider, bool) {
	pluginID = strings.TrimSpace(pluginID)
	declaredName = strings.TrimSpace(declaredName)
	if pluginID == "" || declaredName == "" {
		return mcpproviderpkg.Provider{}, false
	}
	response := s.mcpProvidersResponse()
	for _, provider := range response.Providers {
		if provider.PluginID == pluginID && provider.DeclaredName == declaredName {
			return provider, true
		}
	}
	return mcpproviderpkg.Provider{}, false
}

// Server.pluginBackedMCPProvider implements the plugin backed mcp provider operation for the
// Server receiver.
func (s *Server) pluginBackedMCPProvider(provider mcpproviderpkg.Provider) (*pluginpkg.RegisteredPlugin, pluginpkg.PluginMcpServerSpec, bool) {
	if strings.TrimSpace(provider.PluginID) == "" || strings.TrimSpace(provider.DeclaredName) == "" {
		return nil, pluginpkg.PluginMcpServerSpec{}, false
	}
	registered, ok := s.findRegisteredPlugin(provider.PluginID)
	if !ok {
		return nil, pluginpkg.PluginMcpServerSpec{}, false
	}
	spec, ok := registered.McpServers[provider.DeclaredName]
	if !ok {
		return nil, pluginpkg.PluginMcpServerSpec{}, false
	}
	return registered, spec, true
}

// pluginMCPSecretKeyDeclared implements the plugin mcp secret key declared operation.
func pluginMCPSecretKeyDeclared(spec pluginpkg.PluginMcpServerSpec, key string) bool {
	key = strings.TrimSpace(key)
	if key == "" {
		return false
	}
	if _, ok := spec.Env[key]; ok {
		return true
	}
	if _, ok := spec.Headers[key]; ok {
		return true
	}
	return false
}

// Server.mcpProviderLifecycleManager implements the mcp provider lifecycle manager operation
// for the Server receiver.
func (s *Server) mcpProviderLifecycleManager() mcpproviderpkg.LifecycleManager {
	return mcpproviderpkg.LifecycleManager{
		MCPManager:          s.cfg.MCPManager,
		ResolveServerConfig: s.mcpServerConfigForProvider,
	}
}

// Server.applyMCPProviderRuntimeState implements the apply mcp provider runtime state
// operation for the Server receiver.
func (s *Server) applyMCPProviderRuntimeState(provider mcpproviderpkg.Provider, enabled bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := s.mcpProviderLifecycleManager().ApplyState(ctx, provider, enabled)
	return err
}

// Server.reapplyMCPProviderRuntimeState restarts a managed provider before
// enabling it so newly saved env/header values are reflected in stdio process
// environments and remote client headers.
func (s *Server) reapplyMCPProviderRuntimeState(provider mcpproviderpkg.Provider, enabled bool) error {
	if enabled && s != nil && s.cfg.MCPManager != nil {
		runtimeName := strings.TrimSpace(provider.RuntimeName)
		if runtimeName != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			s.cfg.MCPManager.RemoveManagedServer(ctx, runtimeName)
			cancel()
		}
	}
	return s.applyMCPProviderRuntimeState(provider, enabled)
}

// Server.mcpServerConfigForProvider implements the mcp server config for provider operation
// for the Server receiver.
func (s *Server) mcpServerConfigForProvider(provider mcpproviderpkg.Provider) (mcppkg.ServerConfig, bool) {
	runtimeName := strings.TrimSpace(provider.RuntimeName)
	if runtimeName == "" {
		return mcppkg.ServerConfig{}, false
	}
	if registered, spec, ok := s.pluginBackedMCPProvider(provider); ok {
		cfg := pluginpkg.MCPServerConfigFromPluginSpec(runtimeName, spec)
		resolveWebUIPluginMCPServerConfig(&cfg, registered.Metadata.Root)
		s.applyPluginMCPSecretsToServerConfig(provider.PluginID, provider.DeclaredName, spec, &cfg)
		applyMCPProviderMetadataToServerConfig(&cfg, provider)
		return cfg, true
	}
	scoped := s.cfg.RuntimeConfig.FeatureConfig.Mcp.Get(runtimeName)
	if scoped != nil {
		cfg, ok := mcpServerConfigFromRuntimeConfig(runtimeName, scoped.Config)
		if ok {
			applyMCPProviderMetadataToServerConfig(&cfg, provider)
			return cfg, true
		}
	}
	if provider.Origin == mcpproviderpkg.OriginMCPConnect {
		entry, ok := s.mcpConnectRegistryEntry(provider)
		if !ok {
			return mcppkg.ServerConfig{}, false
		}
		cfg, ok := mcpconnect.ServerConfigFromEntry(entry)
		if !ok {
			return mcppkg.ServerConfig{}, false
		}
		if strings.TrimSpace(cfg.Name) == "" {
			cfg.Name = runtimeName
		}
		applyMCPProviderMetadataToServerConfig(&cfg, provider)
		return cfg, true
	}
	return mcppkg.ServerConfig{}, false
}

// applyMCPProviderMetadataToServerConfig implements the apply mcp provider metadata to server
// config operation.
func applyMCPProviderMetadataToServerConfig(cfg *mcppkg.ServerConfig, provider mcpproviderpkg.Provider) {
	if cfg == nil {
		return
	}
	cfg.ProviderID = strings.TrimSpace(provider.ID)
	cfg.DisplayName = strings.TrimSpace(provider.DisplayName)
	cfg.ApprovalPolicy = config.NormalizeMCPProviderApprovalPolicy(provider.ApprovalPolicy)
}

func resolveWebUIPluginMCPServerConfig(cfg *mcppkg.ServerConfig, pluginRoot string) {
	if cfg == nil || strings.TrimSpace(pluginRoot) == "" {
		return
	}
	cfg.Command = resolveWebUIPluginPathEntry(pluginRoot, cfg.Command)
	cfg.HeadersHelper = resolveWebUIPluginShellCommand(pluginRoot, cfg.HeadersHelper)
}

func resolveWebUIPluginPathEntry(pluginRoot, entry string) string {
	entry = strings.TrimSpace(entry)
	if entry == "" || filepath.IsAbs(entry) || (!strings.HasPrefix(entry, "./") && !strings.HasPrefix(entry, "../")) {
		return entry
	}
	return filepath.Join(pluginRoot, entry)
}

func resolveWebUIPluginShellCommand(pluginRoot, command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return command
	}
	resolved := resolveWebUIPluginPathEntry(pluginRoot, fields[0])
	if resolved == fields[0] {
		return command
	}
	fields[0] = shellQuoteWebUIPluginPath(resolved)
	return strings.Join(fields, " ")
}

func shellQuoteWebUIPluginPath(value string) string {
	if value == "" {
		return "''"
	}
	if !strings.ContainsAny(value, " \t\n'\"\\$`!&|;()<>*?[]{}") {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

// Server.mcpConnectRegistryEntry implements the mcp connect registry entry operation for the
// Server receiver.
func (s *Server) mcpConnectRegistryEntry(provider mcpproviderpkg.Provider) (mcpconnect.ClientEntry, bool) {
	registry := mcpconnect.NewRegistry(filepath.Join(webUIConfigHome(s.cfg.ConfigHome), "mcp-connect-clients.json"))
	entry, ok, err := registry.Get(firstNonEmpty(provider.ID, provider.RuntimeName))
	if err != nil || !ok {
		return mcpconnect.ClientEntry{}, false
	}
	return entry, true
}

// mcpServerConfigFromRuntimeConfig implements the mcp server config from runtime config operation.
func mcpServerConfigFromRuntimeConfig(name string, cfg config.McpServerConfig) (mcppkg.ServerConfig, bool) {
	switch c := cfg.(type) {
	case config.McpStdioServerConfig:
		return mcppkg.ServerConfig{Name: name, Transport: "stdio", Command: c.Command, Args: append([]string(nil), c.Args...), Env: webCloneStringMap(c.Env), StdioFraming: c.StdioFraming}, true
	case *config.McpStdioServerConfig:
		if c == nil {
			return mcppkg.ServerConfig{}, false
		}
		return mcpServerConfigFromRuntimeConfig(name, *c)
	case config.McpRemoteServerConfig:
		return mcppkg.ServerConfig{Name: name, Transport: webMCPRemoteTransport(c.Transport), URL: c.URL, Headers: webCloneStringMap(c.Headers), HeadersHelper: webStringPtrValue(c.HeadersHelper), OAuth: c.OAuth}, true
	case *config.McpRemoteServerConfig:
		if c == nil {
			return mcppkg.ServerConfig{}, false
		}
		return mcpServerConfigFromRuntimeConfig(name, *c)
	case config.McpWebSocketServerConfig:
		return mcppkg.ServerConfig{Name: name, Transport: "websocket", URL: c.URL, Headers: webCloneStringMap(c.Headers), HeadersHelper: webStringPtrValue(c.HeadersHelper)}, true
	case *config.McpWebSocketServerConfig:
		if c == nil {
			return mcppkg.ServerConfig{}, false
		}
		return mcpServerConfigFromRuntimeConfig(name, *c)
	case config.McpManagedProxyServerConfig:
		headers := map[string]string{}
		if strings.TrimSpace(c.ID) != "" {
			headers["X-TasteCode-MCP-Proxy-ID"] = strings.TrimSpace(c.ID)
		}
		return mcppkg.ServerConfig{Name: name, Transport: "managed_proxy", URL: c.URL, Headers: headers}, true
	case *config.McpManagedProxyServerConfig:
		if c == nil {
			return mcppkg.ServerConfig{}, false
		}
		return mcpServerConfigFromRuntimeConfig(name, *c)
	default:
		return mcppkg.ServerConfig{}, false
	}
}

// webMCPRemoteTransport implements the web mcp remote transport operation.
func webMCPRemoteTransport(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "sse":
		return "sse"
	case "streamable_http":
		return "streamable_http"
	default:
		return "http"
	}
}

// webCloneStringMap implements the web clone string map operation.
func webCloneStringMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	copied := make(map[string]string, len(values))
	for key, value := range values {
		copied[key] = value
	}
	return copied
}

// webStringPtrValue implements the web string ptr value operation.
func webStringPtrValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

// Server.applyPluginMCPSecretsToServerConfig implements the apply plugin mcp secrets to server
// config operation for the Server receiver.
func (s *Server) applyPluginMCPSecretsToServerConfig(pluginID, serverName string, spec pluginpkg.PluginMcpServerSpec, cfg *mcppkg.ServerConfig) {
	if cfg == nil {
		return
	}
	for key := range spec.Env {
		if value, ok := s.pluginMCPSecret(pluginID, serverName, key); ok {
			if cfg.Env == nil {
				cfg.Env = map[string]string{}
			}
			cfg.Env[key] = value
		}
	}
	for key := range spec.Headers {
		if value, ok := s.pluginMCPSecret(pluginID, serverName, key); ok {
			if cfg.Headers == nil {
				cfg.Headers = map[string]string{}
			}
			cfg.Headers[key] = value
		}
	}
}

// Server.refreshPluginMCPConnectRegistry implements the refresh plugin mcp connect registry
// operation for the Server receiver.
func (s *Server) refreshPluginMCPConnectRegistry() error {
	manager, _ := s.pluginManager()
	if manager == nil {
		return nil
	}
	return s.refreshPluginMCPConnectRegistryForManager(manager)
}

func (s *Server) refreshPluginMCPConnectRegistryForManager(manager *pluginpkg.PluginManager) error {
	if manager == nil {
		return nil
	}
	registry := mcpconnect.NewRegistry(filepath.Join(webUIConfigHome(s.cfg.ConfigHome), "mcp-connect-clients.json"))
	pluginImports := manager.MCPDescriptorImports()
	imports := make([]mcpconnect.PluginMCPImport, 0, len(pluginImports))
	for _, in := range pluginImports {
		imports = append(imports, mcpconnect.PluginMCPImport{
			PluginID:     in.PluginID,
			PluginName:   in.PluginName,
			DeclaredName: in.DeclaredName,
			ModuleRoot:   in.ModuleRoot,
			SourceURL:    in.SourceURL,
			ServerConfig: in.ServerConfig,
			AuthStatus:   in.AuthStatus,
			Active:       in.Active,
		})
	}
	if _, err := mcpconnect.ImportPluginMCPServers(registry, imports); err != nil {
		return err
	}
	manager.SetMCPConnectRegistry(registry)
	return nil
}

// Server.pluginMCPSecret implements the plugin mcp secret operation for the Server receiver.
func (s *Server) pluginMCPSecret(pluginID, serverName, key string) (string, bool) {
	s.pluginMCPMu.RLock()
	defer s.pluginMCPMu.RUnlock()
	value, ok := s.pluginMCPSecrets[pluginMCPSecretStorageKey(pluginID, serverName, key)]
	return value, ok
}

// Server.setPluginMCPSecret implements the set plugin mcp secret operation for the Server receiver.
func (s *Server) setPluginMCPSecret(pluginID, serverName, key, value string) error {
	storageKey := pluginMCPSecretStorageKey(pluginID, serverName, key)
	s.pluginMCPMu.Lock()
	defer s.pluginMCPMu.Unlock()
	if s.pluginMCPSecrets == nil {
		s.pluginMCPSecrets = map[string]string{}
	}
	next := make(map[string]string, len(s.pluginMCPSecrets)+1)
	for existingKey, existingValue := range s.pluginMCPSecrets {
		next[existingKey] = existingValue
	}
	next[storageKey] = value
	if err := writePluginMCPFileSecretStore(pluginMCPSecretStorePath(s.cfg.ConfigHome), next); err != nil {
		return err
	}
	s.pluginMCPSecrets = next
	return nil
}

// Server.hasPluginMCPSecret implements the has plugin mcp secret operation for the Server receiver.
func (s *Server) hasPluginMCPSecret(pluginID, serverName, key string) bool {
	_, ok := s.pluginMCPSecret(pluginID, serverName, key)
	return ok
}

// Server.findRegisteredPlugin implements the find registered plugin operation for the Server receiver.
func (s *Server) findRegisteredPlugin(id string) (*pluginpkg.RegisteredPlugin, bool) {
	manager, _ := s.pluginManager()
	for _, item := range manager.List() {
		registered, ok := item.(*pluginpkg.RegisteredPlugin)
		if !ok {
			continue
		}
		if registered.Metadata.ID == id || registered.Name() == id {
			return registered, true
		}
	}
	return nil, false
}

// Server.pluginMCPSummary implements the plugin mcp summary operation for the Server receiver.
func (s *Server) pluginMCPSummary(plugin *pluginpkg.RegisteredPlugin) pluginMCPSummaryDTO {
	status := s.pluginMCPStatusResponse(plugin)
	return status.Summary
}

// pluginMCPClientDTOFromSummary implements the plugin mcp client dto from summary operation.
func pluginMCPClientDTOFromSummary(summary pluginpkg.PluginMCPClientSummary) pluginMCPClientDTO {
	return pluginMCPClientDTO{
		ClientKind:              summary.ClientKind,
		SourceURL:               summary.SourceURL,
		Intent:                  summary.Intent,
		ServerKey:               summary.ServerKey,
		TransportSummary:        summary.TransportSummary,
		AuthStatus:              summary.AuthStatus,
		Status:                  summary.Status,
		LastTestResult:          summary.LastTestResult,
		DiscoveredToolCount:     summary.DiscoveredToolCount,
		DiscoveredResourceCount: summary.DiscoveredResourceCount,
	}
}

// Server.pluginMCPStatusResponse implements the plugin mcp status response operation for the
// Server receiver.
func (s *Server) pluginMCPStatusResponse(plugin *pluginpkg.RegisteredPlugin) pluginMCPStatusResponse {
	if plugin == nil {
		return pluginMCPStatusResponse{Servers: []pluginMCPServerDTO{}}
	}
	servers := make([]pluginMCPServerDTO, 0, len(plugin.McpServers))
	names := make([]string, 0, len(plugin.McpServers))
	for name := range plugin.McpServers {
		names = append(names, name)
	}
	sort.Strings(names)
	summary := pluginMCPSummaryDTO{DeclaredCount: len(names)}
	toolNameSet := map[string]struct{}{}
	toolSet := map[string]struct{}{}
	addTool := func(serverName, toolName, description string) {
		toolName = strings.TrimSpace(toolName)
		if toolName == "" || toolName == "__list_tools" || toolName == "list_tools" {
			return
		}
		toolNameSet[toolName] = struct{}{}
		toolKey := serverName + "\x00" + toolName
		if _, ok := toolSet[toolKey]; ok {
			return
		}
		toolSet[toolKey] = struct{}{}
		summary.Tools = append(summary.Tools, pluginMCPToolDTO{
			Name:        toolName,
			ServerName:  serverName,
			Description: strings.TrimSpace(description),
		})
	}
	for _, name := range names {
		spec := plugin.McpServers[name]
		runtimeName := pluginpkg.PluginMcpRuntimeServerName(plugin.Metadata.ID, name)
		runtimeConfig := pluginpkg.MCPServerConfigFromPluginSpec(runtimeName, spec)
		auth := mcppkg.MCPAuthDiagnosticForServer(runtimeName, runtimeConfig)
		server := pluginMCPServerDTO{
			DeclaredName:    name,
			RuntimeName:     runtimeName,
			Transport:       pluginMCPServerTransport(spec),
			URL:             strings.TrimSpace(spec.URL),
			AuthType:        pluginMCPServerAuthType(spec),
			AuthSource:      auth.Source,
			Auth:            &auth,
			AuthRequired:    pluginMCPServerAuthRequired(spec),
			State:           pluginMCPStateReady,
			Phase:           "declared",
			SmokeTests:      make([]pluginMCPSmokeDTO, 0, len(spec.SmokeTests)),
			Toolsets:        pluginMCPToolsetsDTO(spec.Toolsets),
			DefaultToolsets: append([]string(nil), spec.DefaultToolsets...),
			ToolsetsSource:  strings.TrimSpace(spec.ToolsetsSource),
			ToolsetsHeader:  strings.TrimSpace(spec.ToolsetsHeader),
			ToolsHeader:     strings.TrimSpace(spec.ToolsHeader),
			ReadOnlyHeader:  strings.TrimSpace(spec.ReadOnlyHeader),
			LockdownHeader:  strings.TrimSpace(spec.LockdownHeader),
			InsidersHeader:  strings.TrimSpace(spec.InsidersHeader),
		}
		if spec.OAuth != nil {
			server.ConnectServer = s.resolvePluginMCPOAuthServer(name, runtimeName)
			server.CanOAuthConnect = server.ConnectServer != ""
			server.OAuthStatus = s.pluginMCPOAuthStatus(server.ConnectServer)
		}
		cachedTools := s.cachedPluginMCPTools(name, runtimeName)
		if len(cachedTools) > 0 {
			server.ToolCount = len(cachedTools)
			for _, tool := range cachedTools {
				addTool(name, tool.RawName, tool.Tool.Description)
			}
		} else {
			for _, tool := range spec.Tools {
				addTool(name, tool.Name, tool.Description)
			}
		}
		for _, smoke := range spec.SmokeTests {
			if len(cachedTools) == 0 && len(spec.Tools) == 0 {
				addTool(name, smoke.Tool, smoke.Name)
			}
			server.SmokeTests = append(server.SmokeTests, pluginMCPSmokeDTO{Name: smoke.Name, Tool: smoke.Tool, State: pluginMCPStateReady})
		}
		missing := s.pluginMCPMissingSecrets(plugin.Metadata.ID, name, spec)
		if len(missing) > 0 {
			server.State = pluginMCPStateBlockedMissingSecret
			server.MissingSecrets = missing
			summary.BlockedCount++
		} else {
			summary.ReadyCount++
		}
		servers = append(servers, server)
	}
	toolNames := make([]string, 0, len(toolNameSet))
	for toolName := range toolNameSet {
		toolNames = append(toolNames, toolName)
	}
	sort.Strings(toolNames)
	summary.ToolNames = toolNames
	summary.ToolCount = len(toolNames)
	sort.Slice(summary.Tools, func(i, j int) bool {
		if summary.Tools[i].ServerName != summary.Tools[j].ServerName {
			return summary.Tools[i].ServerName < summary.Tools[j].ServerName
		}
		return summary.Tools[i].Name < summary.Tools[j].Name
	})
	summary.Servers = servers
	return pluginMCPStatusResponse{PluginID: plugin.Metadata.ID, Servers: servers, Summary: summary}
}

// pluginMCPToolsetsDTO implements the plugin mcp toolsets dto operation.
func pluginMCPToolsetsDTO(toolsets []pluginpkg.PluginMcpToolsetSpec) []pluginMCPToolsetDTO {
	if len(toolsets) == 0 {
		return nil
	}
	out := make([]pluginMCPToolsetDTO, 0, len(toolsets))
	for _, toolset := range toolsets {
		name := strings.TrimSpace(toolset.Name)
		if name == "" {
			continue
		}
		out = append(out, pluginMCPToolsetDTO{
			Name:         name,
			Description:  strings.TrimSpace(toolset.Description),
			Availability: strings.TrimSpace(toolset.Availability),
			URL:          strings.TrimSpace(toolset.URL),
			ReadOnlyURL:  strings.TrimSpace(toolset.ReadOnlyURL),
			Default:      toolset.Default,
			Special:      toolset.Special,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// pluginMCPServerTransport implements the plugin mcp server transport operation.
func pluginMCPServerTransport(spec pluginpkg.PluginMcpServerSpec) string {
	transport := strings.TrimSpace(spec.Transport)
	if transport == "" {
		return "stdio"
	}
	return transport
}

// pluginMCPServerAuthType implements the plugin mcp server auth type operation.
func pluginMCPServerAuthType(spec pluginpkg.PluginMcpServerSpec) string {
	if spec.OAuth != nil {
		return "oauth"
	}
	if strings.TrimSpace(spec.HeadersHelper) != "" || len(spec.Headers) > 0 {
		return "headers"
	}
	if len(spec.Env) > 0 {
		return "env"
	}
	return "none"
}

// pluginMCPServerAuthRequired implements the plugin mcp server auth required operation.
func pluginMCPServerAuthRequired(spec pluginpkg.PluginMcpServerSpec) bool {
	if spec.OAuth != nil || strings.TrimSpace(spec.HeadersHelper) != "" {
		return true
	}
	for _, secret := range spec.Env {
		if secret.Required {
			return true
		}
	}
	for _, secret := range spec.Headers {
		if secret.Required {
			return true
		}
	}
	return false
}

// Server.resolvePluginMCPOAuthServer implements the resolve plugin mcpo auth server operation
// for the Server receiver.
func (s *Server) resolvePluginMCPOAuthServer(declaredName string, runtimeName string) string {
	if s == nil || s.cfg.MCPManager == nil {
		return ""
	}
	if resolved, ok := s.cfg.MCPManager.ResolveServerName(runtimeName); ok {
		return resolved
	}
	if resolved, ok := s.cfg.MCPManager.ResolveServerName(declaredName); ok {
		return resolved
	}
	return ""
}

// Server.cachedPluginMCPTools implements the cached plugin mcp tools operation for the Server
// receiver.
func (s *Server) cachedPluginMCPTools(declaredName string, runtimeName string) []mcppkg.ManagedMcpTool {
	if s == nil || s.cfg.MCPManager == nil {
		return nil
	}
	if tools := s.cfg.MCPManager.CachedToolsForServer(runtimeName); len(tools) > 0 {
		return tools
	}
	return s.cfg.MCPManager.CachedToolsForServer(declaredName)
}

// Server.pluginMCPOAuthStatus implements the plugin mcpo auth status operation for the Server
// receiver.
func (s *Server) pluginMCPOAuthStatus(connectServer string) string {
	if strings.TrimSpace(connectServer) == "" || s == nil || s.cfg.MCPManager == nil {
		return "not_configured"
	}
	result, err := s.cfg.MCPManager.Auth(context.Background(), mcppkg.McpOAuthRequest{Server: connectServer, Action: "status"})
	if err != nil {
		return "error"
	}
	status := _stringFromAny(result["status"])
	if status == "" {
		return "unknown"
	}
	return status
}

// Server.pluginMCPMissingSecrets implements the plugin mcp missing secrets operation for the
// Server receiver.
func (s *Server) pluginMCPMissingSecrets(pluginID, serverName string, spec pluginpkg.PluginMcpServerSpec) []pluginMCPMissingSecretDTO {
	missing := []pluginMCPMissingSecretDTO{}
	addMissing := func(key string, secret pluginpkg.PluginMcpSecretSpec) {
		if !secret.Required {
			return
		}
		if !secret.Secret {
			return
		}
		storageKey := pluginMCPSecretStorageKey(pluginID, serverName, key)
		s.pluginMCPMu.RLock()
		_, ok := s.pluginMCPSecrets[storageKey]
		s.pluginMCPMu.RUnlock()
		if !ok {
			scope := strings.TrimSpace(secret.Scope)
			if scope == "" {
				scope = "user"
			}
			missing = append(missing, pluginMCPMissingSecretDTO{Key: key, Prompt: secret.Prompt, Scope: scope})
		}
	}
	for key, secret := range spec.Env {
		addMissing(key, secret)
	}
	for key, secret := range spec.Headers {
		addMissing(key, secret)
	}
	sort.SliceStable(missing, func(i, j int) bool { return missing[i].Key < missing[j].Key })
	return missing
}

// Server.pluginMCPGuideBundleDir implements the plugin mcp guide bundle dir operation for the
// Server receiver.
func (s *Server) pluginMCPGuideBundleDir(bundleName string) string {
	configHome := webUIConfigHome(s.cfg.ConfigHome)
	installRoot := filepath.Join(configHome, "plugins", "installed")
	if s.cfg.PluginConfig.InstallRoot != nil && strings.TrimSpace(*s.cfg.PluginConfig.InstallRoot) != "" {
		installRoot = resolveWebUIPath(configHome, strings.TrimSpace(*s.cfg.PluginConfig.InstallRoot))
	}
	name := strings.TrimSpace(bundleName)
	if name == "" {
		name = "user-mcp"
	}
	name = strings.Trim(filepath.Base(name), ". ")
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "user-mcp"
	}
	return filepath.Join(installRoot, name)
}

// Server.pluginManager implements the plugin manager operation for the Server receiver.
func (s *Server) pluginManager() (*pluginpkg.PluginManager, []pluginpkg.PluginLoadFailure) {
	if s != nil && s.cfg.PluginManager != nil {
		return s.cfg.PluginManager, nil
	}
	configHome := webUIConfigHome(s.cfg.ConfigHome)
	managerConfig := pluginpkg.NewManagerConfig(configHome)
	managerConfig.EnabledPlugins = copyPluginEnabledMap(s.cfg.PluginConfig.EnabledPlugins)
	managerConfig.ExternalDirs = resolveWebUIPluginDirs(s.cfg.CWD, s.cfg.PluginConfig.ExternalDirectories)
	if s.cfg.PluginConfig.InstallRoot != nil && strings.TrimSpace(*s.cfg.PluginConfig.InstallRoot) != "" {
		managerConfig.InstallRoot = resolveWebUIPath(configHome, strings.TrimSpace(*s.cfg.PluginConfig.InstallRoot))
	}
	if s.cfg.PluginConfig.RegistryPath != nil && strings.TrimSpace(*s.cfg.PluginConfig.RegistryPath) != "" {
		managerConfig.RegistryPath = resolveWebUIPath(configHome, strings.TrimSpace(*s.cfg.PluginConfig.RegistryPath))
	}
	if s.cfg.PluginConfig.BundledRoot != nil && strings.TrimSpace(*s.cfg.PluginConfig.BundledRoot) != "" {
		managerConfig.BundledRoot = resolveWebUIPath(configHome, strings.TrimSpace(*s.cfg.PluginConfig.BundledRoot))
	} else {
		managerConfig.BundledRoot = findWebUIBundledPluginsRoot(s.cfg.CWD, configHome)
	}
	manager := pluginpkg.NewPluginManagerWithConfig(managerConfig)
	manager.SetMCPConnectRegistry(mcpconnect.NewRegistry(filepath.Join(configHome, "mcp-connect-clients.json")))
	_, failures := manager.DiscoverConfigured()
	return manager, failures
}

// webUIConfigHome implements the web ui config home operation.
func webUIConfigHome(configHome string) string {
	configHome = strings.TrimSpace(configHome)
	if configHome == "" {
		if home, err := os.UserHomeDir(); err == nil {
			configHome = filepath.Join(home, ".tastecode")
		} else {
			configHome = ".tastecode"
		}
	}
	if filepath.Base(configHome) != ".tastecode" {
		configHome = filepath.Join(configHome, ".tastecode")
	}
	return filepath.Clean(configHome)
}

// pluginMCPSecretStorePath implements the plugin mcp secret store path operation.
func pluginMCPSecretStorePath(configHome string) string {
	return pluginMCPFileSecretStorePath(webUIConfigHome(configHome))
}

// loadPluginMCPSecrets implements the load plugin mcp secrets operation.
func loadPluginMCPSecrets(configHome string) map[string]string {
	values, err := loadPluginMCPFileSecretStore(pluginMCPSecretStorePath(configHome))
	if err != nil || values == nil {
		return map[string]string{}
	}
	return values
}

// webUISettingsPath implements the web ui settings path operation.
func webUISettingsPath(configDir string) string {
	configDir = strings.TrimSpace(configDir)
	if configDir == "" {
		configDir = ".tastecode"
	}
	if filepath.Base(configDir) != ".tastecode" {
		configDir = filepath.Join(configDir, ".tastecode")
	}
	return filepath.Join(configDir, "settings.json")
}

// decodeMCPProviderInstallDeepLink implements the decode mcp provider install deep link operation.
func decodeMCPProviderInstallDeepLink(raw string) (mcpproviderpkg.MarketplaceTemplate, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return mcpproviderpkg.MarketplaceTemplate{}, fmt.Errorf("install link is required")
	}
	payload := raw
	if parsed, err := url.Parse(raw); err == nil && parsed.Scheme != "" {
		if parsed.Scheme != "tastecode" || parsed.Host != "install-mcp" {
			return mcpproviderpkg.MarketplaceTemplate{}, fmt.Errorf("unsupported MCP install link")
		}
		payload = strings.TrimPrefix(parsed.Fragment, "#")
		if payload == "" && parsed.Opaque != "" {
			payload = strings.TrimPrefix(parsed.Opaque, "install-mcp#")
		}
	}
	payload = strings.TrimSpace(payload)
	if payload == "" {
		return mcpproviderpkg.MarketplaceTemplate{}, fmt.Errorf("install link payload is required")
	}
	var decoded []byte
	var decodeErr error
	for _, encoding := range []*base64.Encoding{base64.RawURLEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.StdEncoding} {
		decoded, decodeErr = encoding.DecodeString(payload)
		if decodeErr == nil {
			break
		}
	}
	if decodeErr != nil {
		return mcpproviderpkg.MarketplaceTemplate{}, fmt.Errorf("decode install link payload: %w", decodeErr)
	}
	var template mcpproviderpkg.MarketplaceTemplate
	if err := json.Unmarshal(decoded, &template); err != nil {
		return mcpproviderpkg.MarketplaceTemplate{}, fmt.Errorf("parse install template: %w", err)
	}
	return template, nil
}

// copyPluginEnabledMap implements the copy plugin enabled map operation.
func copyPluginEnabledMap(values map[string]bool) map[string]bool {
	copied := make(map[string]bool, len(values))
	for key, value := range values {
		copied[key] = value
	}
	return copied
}

// resolveWebUIPluginDirs implements the resolve web ui plugin dirs operation.
func resolveWebUIPluginDirs(base string, dirs []string) []string {
	resolved := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		resolved = append(resolved, resolveWebUIPath(base, dir))
	}
	return resolved
}

// resolveWebUIPath implements the resolve web ui path operation.
func resolveWebUIPath(base string, value string) string {
	value = strings.TrimSpace(value)
	if value == "" || filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	if strings.TrimSpace(base) == "" {
		return filepath.Clean(value)
	}
	return filepath.Clean(filepath.Join(base, value))
}

// findWebUIBundledPluginsRoot implements the find web ui bundled plugins root operation.
func findWebUIBundledPluginsRoot(cwd string, configHome string) string {
	preferRuntimeBundle := strings.TrimSpace(os.Getenv("TASTECODE_DESKTOP_BUNDLED")) == "1"
	configuredCandidates := []string{}
	if strings.TrimSpace(configHome) != "" {
		configuredCandidates = append(configuredCandidates, filepath.Join(configHome, "plugins", "bundled"))
	}
	workspaceCandidates := []string{}
	if strings.TrimSpace(cwd) != "" {
		abs, err := filepath.Abs(cwd)
		if err != nil {
			abs = cwd
		}
		for {
			workspaceCandidates = append(workspaceCandidates,
				filepath.Join(abs, "plugins"),
				filepath.Join(abs, "go", "plugins"),
			)
			parent := filepath.Dir(abs)
			if parent == abs {
				break
			}
			abs = parent
		}
	}
	candidates := configuredCandidates
	if preferRuntimeBundle {
		candidates = append(candidates, webUIExecutablePluginRootCandidates()...)
		candidates = append(candidates, workspaceCandidates...)
	} else {
		candidates = append(candidates, workspaceCandidates...)
		candidates = append(candidates, webUIExecutablePluginRootCandidates()...)
	}
	for _, candidate := range candidates {
		if webUIPluginRootHasManifests(candidate) {
			return filepath.Clean(candidate)
		}
	}
	return ""
}

func webUIExecutablePluginRootCandidates() []string {
	if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" {
		exeDir := filepath.Dir(exe)
		return []string{
			filepath.Join(exeDir, "plugins"),
			filepath.Join(exeDir, "tastecode-runtime", "plugins"),
			filepath.Join(exeDir, "..", "Resources", "tastecode-runtime", "plugins"),
			filepath.Join(exeDir, "..", "plugins"),
			filepath.Join(exeDir, "..", "share", "tastecode", "plugins"),
			filepath.Join(exeDir, "..", "lib", "tastecode", "tastecode-runtime", "plugins"),
			filepath.Join(exeDir, "..", "lib", "tastecode", "plugins"),
		}
	}
	return nil
}

func webUIPluginRootHasManifests(root string) bool {
	root = strings.TrimSpace(root)
	if root == "" {
		return false
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		if _, err := os.Stat(filepath.Join(dir, "plugin.json")); err == nil {
			return true
		}
		if _, err := os.Stat(filepath.Join(dir, ".claude-plugin", "plugin.json")); err == nil {
			return true
		}
	}
	return false
}

// Server.startEnabledBundledServices implements the start enabled bundled services operation
// for the Server receiver.
func (s *Server) startEnabledBundledServices(ctx context.Context) {
	manager, _ := s.pluginManager()
	for _, summary := range manager.Summaries() {
		pluginID := strings.TrimSpace(summary.ID)
		if pluginID == "" {
			pluginID = strings.TrimSpace(summary.Metadata.ID)
		}
		if pluginID == "" || !summary.Enabled {
			continue
		}
		s.applyBundledServicePluginState(ctx, pluginID, true)
	}
}

// Server.setLivePluginState implements the set live plugin state operation for the Server receiver.
func (s *Server) setLivePluginState(pluginID string, enabled bool) {
	if s == nil || s.cfg.PluginManager == nil {
		return
	}
	s.cfg.PluginManager.SetRegisteredPluginActive(pluginID, enabled)
}

// Server.applyBundledServicePluginState implements the apply bundled service plugin state
// operation for the Server receiver.
func (s *Server) applyBundledServicePluginState(ctx context.Context, pluginID string, enabled bool) {
	if s == nil || s.bundledServices == nil || !isPixellePluginID(pluginID) {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	status := s.bundledServices.ApplyPluginState(checkCtx, s.cfg, pluginID, enabled)
	if status.State != "" {
		logger.Default().Info("webui.bundled_service_state", "plugin", pluginID, "state", status.State, "enabled", enabled)
	}
}

// Server.bundledServiceStatus implements the bundled service status operation for the Server receiver.
func (s *Server) bundledServiceStatus(pluginID string) (bundledServiceStatus, bool) {
	if s == nil || s.bundledServices == nil {
		return bundledServiceStatus{}, false
	}
	return s.bundledServices.Status(pluginID)
}
