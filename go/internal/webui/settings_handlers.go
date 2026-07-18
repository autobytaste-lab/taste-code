// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	badgersession "github.com/autobytaste-lab/tastecode-go/internal/session/persist/badger"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist/configured"
	jsonlsession "github.com/autobytaste-lab/tastecode-go/internal/session/persist/jsonl"
	sqlitesession "github.com/autobytaste-lab/tastecode-go/internal/session/persist/sqlite"
)

// Server.handleSettings implements the handle settings operation for the Server receiver.
func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.settingsResponse())
	case http.MethodPost, http.MethodPut:
		var req settingsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		settingsScope := strings.TrimSpace(req.SettingsScope)
		if settingsScope == "" {
			settingsScope = strings.TrimSpace(r.URL.Query().Get("scope"))
		}
		if req.WebUI == nil && req.PermissionMode == nil && req.RawJSON == nil && req.Settings == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "webUI settings, permissionMode, rawJson, or settings is required"})
			return
		}
		if req.RawJSON != nil {
			if err := s.saveRawSettings(*req.RawJSON, settingsScope); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, s.settingsResponseForMutationScope(settingsScope))
			return
		}
		if req.Settings != nil {
			activeRuntimeUpdate := activeRuntimeSettingsPresent(req.Settings.ActiveRuntime)
			if _, err := config.ValidateWorkspaceSettingsPatch(config.WorkspaceSettingsPatch{Settings: *req.Settings}); err != nil {
				if validation, ok := err.(*config.WorkspaceSettingsValidationError); ok {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": validation.Error(), "fields": validation.Fields})
					return
				}
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			settings, llmSettingsSaved, err := s.settingsWithLLMConfigInUserSettings(*req.Settings)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			targetWorkspace, err := s.settingsWorkspaceForScope(settingsScope)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			view, err := config.SaveWorkspaceSettingsPatch(targetWorkspace, config.WorkspaceSettingsPatch{Settings: settings})
			if err != nil {
				if validation, ok := err.(*config.WorkspaceSettingsValidationError); ok {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": validation.Error(), "fields": validation.Fields})
					return
				}
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			if llmSettingsSaved {
				if userView, loadErr := s.loadUserSettingsView(); loadErr == nil {
					view = userView
				}
			}
			if activeRuntimeUpdate {
				s.applyActiveRuntimeSettings(view)
			}
			writeJSON(w, http.StatusOK, s.settingsResponseFromWorkspaceView(view))
			return
		}
		if req.WebUI != nil {
			next := normalizeWebUISettings(*req.WebUI)
			targetDir, err := s.settingsDirForScope(settingsScope)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if err := config.SetWebUIInSettings(targetDir, next); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			s.cfg.Settings = next
		}
		if req.PermissionMode != nil {
			next, err := config.ParsePermissionMode(strings.TrimSpace(*req.PermissionMode))
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			targetDir, err := s.settingsDirForScope(settingsScope)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if err := config.SetPermissionModeInSettings(targetDir, next); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			if s.cfg.SetPermissionMode != nil {
				if err := s.cfg.SetPermissionMode(next); err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
					return
				}
			}
			s.cfg.PermissionMode = next.String()
		}
		writeJSON(w, http.StatusOK, s.settingsResponseForMutationScope(settingsScope))
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost+", "+http.MethodPut)
	}
}

func (s *Server) settingsWithLLMConfigInUserSettings(settings config.WorkspaceSettingsBody) (config.WorkspaceSettingsBody, bool, error) {
	userPatch := map[string]interface{}{}
	if activeRuntimeSettingsPresent(settings.ActiveRuntime) {
		mergeActiveRuntimeSettingsForUser(userPatch, settings.ActiveRuntime, settings.Providers)
		settings.ActiveRuntime = config.ActiveRuntimeSettingsView{}
	}
	if len(settings.AgentModelRouting) > 0 {
		userPatch["agentModelRouting"] = cloneSettingsMap(settings.AgentModelRouting)
		settings.AgentModelRouting = map[string]any{}
	}
	if len(settings.Models) > 0 {
		userPatch["models"] = cloneSettingsMap(settings.Models)
		settings.Models = map[string]any{}
	}
	if len(settings.Providers) > 0 {
		userProviders := make(map[string]any, len(settings.Providers))
		for id, raw := range settings.Providers {
			provider, ok := raw.(map[string]any)
			if !ok {
				userProviders[id] = raw
				continue
			}
			userProviders[id] = cloneSettingsMap(provider)
		}
		preserveExistingProviderAPIKeys(userProviders, readUserSettingsProviders(filepath.Join(s.userSettingsDir(), "settings.json")))
		userPatch["providers"] = userProviders
		settings.Providers = map[string]any{}
	}
	if len(userPatch) == 0 {
		return settings, false, nil
	}
	if err := s.saveLLMConfigToUserSettings(userPatch); err != nil {
		return config.WorkspaceSettingsBody{}, false, err
	}
	return settings, true, nil
}

func mergeActiveRuntimeSettingsForUser(settings map[string]interface{}, active config.ActiveRuntimeSettingsView, providers map[string]any) {
	provider, _ := providers[strings.TrimSpace(active.DefaultProvider)].(map[string]any)
	setOrDeleteUserString(settings, "defaultProvider", active.DefaultProvider)
	setOrDeleteUserString(settings, "model", active.Model)
	setOrDeleteUserString(settings, "baseURL", firstUserSettingsString(provider, active.BaseURL, "baseURL", "baseUrl", "base_url"))
	setOrDeleteUserString(settings, "openAIAPI", firstUserSettingsString(provider, active.OpenAIAPI, "openAIAPI", "openaiAPI", "openai_api", "api"))
	setOrDeleteUserString(settings, "conversationDisplay", normalizeProviderConversationDisplay(firstUserSettingsString(provider, active.ConversationDisplay, "conversationDisplay", "conversation_display", "chatDisplay", "chat_display")))
	setOrDeleteUserString(settings, "auth", firstUserSettingsString(provider, active.Auth, "auth", "authMode", "auth_mode"))
	setOrDeleteUserString(settings, "oauthProvider", firstUserSettingsString(provider, active.OAuthProvider, "oauthProvider", "oauth_provider"))
	setOrDeleteUserString(settings, "oauthTokenEnv", firstUserSettingsString(provider, active.OAuthTokenEnv, "oauthTokenEnv", "oauth_token_env"))
	setOrDeleteUserString(settings, "oauthTokenPath", firstUserSettingsString(provider, active.OAuthTokenPath, "oauthTokenPath", "oauth_token_path"))
}

func firstUserSettingsString(provider map[string]any, fallback string, keys ...string) string {
	for _, key := range keys {
		if value, ok := provider[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return strings.TrimSpace(fallback)
}

func setOrDeleteUserString(settings map[string]interface{}, key string, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		delete(settings, key)
		return
	}
	settings[key] = value
}

func (s *Server) saveLLMConfigToUserSettings(patch map[string]interface{}) error {
	settingsPath := filepath.Join(s.userSettingsDir(), "settings.json")
	settings := map[string]interface{}{}
	if data, err := os.ReadFile(settingsPath); err == nil && strings.TrimSpace(string(data)) != "" {
		if err := json.Unmarshal(data, &settings); err != nil {
			return fmt.Errorf("parse user settings: %w", err)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read user settings: %w", err)
	}
	deepMergeSettings(settings, patch)
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	_, _, err = s.writeUserSettingsJSON(string(data))
	return err
}

func cloneSettingsMap(input map[string]any) map[string]any {
	out := make(map[string]any, len(input))
	for key, value := range input {
		if nested, ok := value.(map[string]any); ok {
			out[key] = cloneSettingsMap(nested)
			continue
		}
		out[key] = value
	}
	return out
}

func preserveExistingProviderAPIKeys(nextProviders map[string]any, existingProviders map[string]any) {
	for id, raw := range nextProviders {
		next, ok := raw.(map[string]any)
		if !ok || providerHasAPIKey(next) {
			continue
		}
		existing, _ := existingProviders[id].(map[string]any)
		if existing == nil {
			continue
		}
		if key := settingsString(existing, "apiKey", "api_key"); key != "" {
			next["apiKey"] = key
		}
	}
}

func providerHasAPIKey(provider map[string]any) bool {
	for _, key := range []string{"apiKey", "api_key"} {
		if _, ok := provider[key]; ok {
			return true
		}
	}
	return false
}

func readUserSettingsProviders(settingsPath string) map[string]any {
	data, err := os.ReadFile(settingsPath)
	if err != nil || strings.TrimSpace(string(data)) == "" {
		return map[string]any{}
	}
	settings := map[string]any{}
	if err := json.Unmarshal(data, &settings); err != nil {
		return map[string]any{}
	}
	providers, _ := settings["providers"].(map[string]any)
	if providers == nil {
		return map[string]any{}
	}
	return providers
}

func deepMergeSettings(target map[string]interface{}, source map[string]interface{}) {
	for key, value := range source {
		if targetMap, ok := target[key].(map[string]interface{}); ok {
			if sourceMap, ok := value.(map[string]interface{}); ok {
				deepMergeSettings(targetMap, sourceMap)
				continue
			}
		}
		target[key] = value
	}
}

// Server.handleSessionPersistence implements the handle session persistence operation for the
// Server receiver.
func (s *Server) handleSessionPersistence(w http.ResponseWriter, r *http.Request) {
	workspaceRoot, workspaceOK := s.requestChatHistoryWorkspaceRoot(r)
	if !workspaceOK {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspace root is invalid"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.sessionPersistenceStatus(r.Context(), workspaceRoot))
	case http.MethodPost:
		var req sessionPersistenceActionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		resp, err := s.runSessionPersistenceAction(r.Context(), workspaceRoot, req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, resp)
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
	}
}

// Server.handleSettingsValidate implements the handle settings validate operation for the
// Server receiver.
func (s *Server) handleSettingsValidate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req settingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	raw := ""
	if req.RawJSON != nil {
		raw = *req.RawJSON
	} else {
		settings := map[string]interface{}{}
		if req.WebUI != nil {
			settings["webUI"] = req.WebUI
		}
		if req.PermissionMode != nil {
			settings["permissionMode"] = *req.PermissionMode
		}
		data, err := json.Marshal(settings)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		raw = string(data)
	}
	errors := config.ValidateSettingsJSON(raw)
	writeJSON(w, http.StatusOK, settingsValidationResponse{OK: len(errors) == 0, Errors: errors})
}

// Server.handleSettingsReset implements the handle settings reset operation for the Server receiver.
func (s *Server) handleSettingsReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req settingsRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	targetDir, err := s.settingsDirForScope(req.SettingsScope)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if _, _, err := config.WriteSettingsJSON(targetDir, config.DefaultSettingsJSON); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.cfg.Settings = config.DefaultWebUIConfig()
	s.cfg.PermissionMode = config.PermissionDangerFullAccess.String()
	if s.cfg.SetPermissionMode != nil {
		if err := s.cfg.SetPermissionMode(config.PermissionDangerFullAccess); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, s.settingsResponse())
}

// Server.settingsResponse implements the settings response operation for the Server receiver.
func (s *Server) settingsResponse() settingsResponse {
	var view *config.WorkspaceSettingsView
	userSettingsPath := filepath.Join(s.userSettingsDir(), "settings.json")
	if _, err := os.Stat(userSettingsPath); err == nil {
		if loaded, loadErr := s.loadUserSettingsView(); loadErr == nil {
			view = loaded
		}
	} else if loaded, loadErr := config.LoadWorkspaceSettingsView(s.cfg.CWD); loadErr == nil {
		view = loaded
	}
	return s.settingsResponseFromWorkspaceView(view)
}

func (s *Server) settingsResponseForScope(scope string) settingsResponse {
	scope = strings.ToLower(strings.TrimSpace(scope))
	if scope == "project" || scope == "workspace" {
		var view *config.WorkspaceSettingsView
		if loaded, err := config.LoadWorkspaceSettingsView(s.cfg.CWD); err == nil {
			view = loaded
		}
		return s.settingsResponseFromWorkspaceView(view)
	}
	return s.settingsResponse()
}

func (s *Server) settingsResponseForMutationScope(scope string) settingsResponse {
	if strings.TrimSpace(scope) == "" {
		return s.settingsResponseForScope("project")
	}
	return s.settingsResponseForScope(scope)
}

// Server.settingsResponseFromWorkspaceView implements the settings response from workspace
// view operation for the Server receiver.
func (s *Server) settingsResponseFromWorkspaceView(view *config.WorkspaceSettingsView) settingsResponse {
	resp := settingsResponse{
		WebUI:          normalizeWebUISettings(s.cfg.Settings),
		PermissionMode: s.currentPermissionMode(),
		Secrets:        map[string]config.SecretState{},
		SchemaVersion:  config.WorkspaceSettingsSchemaVersion,
	}
	if view != nil {
		resp.Settings = view.Settings
		stripProviderAPIKeys(resp.Settings.Providers)
		resp.Secrets = view.Secrets
		resp.RestartRequired = view.RestartRequired
		resp.Warnings = append(resp.Warnings, view.Warnings...)
		resp.SchemaVersion = view.SchemaVersion
		resp.ParseError = view.ParseError
	}
	s.mergeUserProviderAPIKeySecretStates(resp.Secrets)
	userSettingsExisted := false
	userSettingsPath := filepath.Join(s.userSettingsDir(), "settings.json")
	if _, statErr := os.Stat(userSettingsPath); statErr == nil {
		userSettingsExisted = true
	}
	if view != nil {
		resp.SettingsPath = filepath.ToSlash(view.SettingsPath)
		resp.RawJSON = config.RedactWorkspaceSettingsJSON(view.RawJSON)
		resp.ValidationErrors = config.ValidateSettingsJSON(view.RawJSON)
	}
	if path, raw, err := s.readUserSettingsJSON(); err == nil {
		resp.UserSettingsPath = filepath.ToSlash(path)
		redactedRaw := config.RedactWorkspaceSettingsJSON(raw)
		resp.UserRawJSON = redactedRaw
		if userSettingsExisted || strings.TrimSpace(resp.RawJSON) == "" {
			resp.SettingsPath = resp.UserSettingsPath
			resp.RawJSON = redactedRaw
			resp.ValidationErrors = config.ValidateSettingsJSON(raw)
		}
	}
	if path, raw, err := config.ReadSettingsJSON(s.cfg.CWD); err == nil {
		resp.ProjectSettingsPath = filepath.ToSlash(path)
		resp.ProjectRawJSON = config.RedactWorkspaceSettingsJSON(raw)
	}
	return resp
}

func stripProviderAPIKeys(providers map[string]any) {
	for _, raw := range providers {
		provider, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		delete(provider, "apiKey")
		delete(provider, "api_key")
	}
}

func (s *Server) mergeUserProviderAPIKeySecretStates(secrets map[string]config.SecretState) {
	if secrets == nil {
		return
	}
	settingsPath := filepath.Join(s.userSettingsDir(), "settings.json")
	data, err := os.ReadFile(settingsPath)
	if err != nil || strings.TrimSpace(string(data)) == "" {
		return
	}
	settings := map[string]interface{}{}
	if err := json.Unmarshal(data, &settings); err != nil {
		return
	}
	providers, _ := settings["providers"].(map[string]interface{})
	for id, raw := range providers {
		provider, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		if secret, ok := provider["apiKey"].(string); ok && strings.TrimSpace(secret) != "" {
			secrets["providers."+strings.TrimSpace(id)+".apiKey"] = config.SecretState{Configured: true, Source: "user settings"}
		}
	}
}

// activeRuntimeSettingsPresent reports whether a structured settings request is updating
// top-level runtime provider defaults.
func activeRuntimeSettingsPresent(active config.ActiveRuntimeSettingsView) bool {
	return strings.TrimSpace(active.DefaultProvider) != "" ||
		strings.TrimSpace(active.Model) != "" ||
		strings.TrimSpace(active.BaseURL) != "" ||
		strings.TrimSpace(active.OpenAIAPI) != "" ||
		strings.TrimSpace(active.ConversationDisplay) != "" ||
		strings.TrimSpace(active.Auth) != "" ||
		strings.TrimSpace(active.OAuthProvider) != "" ||
		strings.TrimSpace(active.OAuthTokenEnv) != "" ||
		strings.TrimSpace(active.OAuthTokenPath) != ""
}

func providerEndpointConfigFromSettings(active config.ActiveRuntimeSettingsView, providers map[string]any) *config.ProviderEndpointConfig {
	return providerEndpointConfigFromSettingsWithSecrets(active, providers, nil)
}

func providerEndpointConfigFromSettingsWithSecrets(active config.ActiveRuntimeSettingsView, providers map[string]any, secretProviders map[string]interface{}) *config.ProviderEndpointConfig {
	id := strings.TrimSpace(active.DefaultProvider)
	if id == "" {
		return nil
	}
	provider, _ := providers[id].(map[string]any)
	if len(provider) == 0 {
		return nil
	}
	enabled := true
	if rawEnabled, ok := provider["enabled"].(bool); ok {
		enabled = rawEnabled
	}
	endpoint := config.ProviderEndpointConfig{
		Type:                firstUserSettingsString(provider, "", "type", "provider"),
		BaseURL:             firstUserSettingsString(provider, active.BaseURL, "baseURL", "baseUrl", "base_url"),
		OpenAIAPI:           firstUserSettingsString(provider, active.OpenAIAPI, "openAIAPI", "openaiAPI", "openai_api", "api"),
		APIKey:              firstUserSettingsString(provider, "", "apiKey", "api_key"),
		ConversationDisplay: normalizeProviderConversationDisplay(firstUserSettingsString(provider, active.ConversationDisplay, "conversationDisplay", "conversation_display", "chatDisplay", "chat_display")),
		Auth:                firstUserSettingsString(provider, active.Auth, "auth", "authMode", "auth_mode"),
		OAuthProvider:       firstUserSettingsString(provider, active.OAuthProvider, "oauthProvider", "oauth_provider"),
		OAuthTokenEnv:       firstUserSettingsString(provider, active.OAuthTokenEnv, "oauthTokenEnv", "oauth_token_env"),
		OAuthTokenPath:      firstUserSettingsString(provider, active.OAuthTokenPath, "oauthTokenPath", "oauth_token_path"),
		Enabled:             &enabled,
	}
	if endpoint.APIKey == "" {
		endpoint.APIKey = providerAPIKeyFromSavedSettings(id, endpoint, secretProviders)
	}
	if endpoint.Type == "" && (endpoint.BaseURL != "" || endpoint.OpenAIAPI != "" || endpoint.APIKey != "") {
		endpoint.Type = "openai-compatible"
	}
	if local, ok := provider["local"].(bool); ok {
		endpoint.Local = local
	}
	if priority, ok := provider["priority"].(float64); ok {
		endpoint.Priority = int(priority)
	}
	return &endpoint
}

func providerAPIKeyFromSavedSettings(providerID string, endpoint config.ProviderEndpointConfig, providers map[string]interface{}) string {
	if len(providers) == 0 {
		return ""
	}
	for _, id := range providerModelSettingsCandidateIDs(providerID, endpoint) {
		if provider, ok := providers[id].(map[string]interface{}); ok {
			if key := settingsString(provider, "apiKey", "api_key"); key != "" {
				return key
			}
		}
	}
	for _, raw := range providers {
		provider, _ := raw.(map[string]interface{})
		if provider == nil || !providerSettingsMatchesEndpoint(provider, endpoint) {
			continue
		}
		if key := settingsString(provider, "apiKey", "api_key"); key != "" {
			return key
		}
	}
	return ""
}

func activeRuntimeWithProviderDefaults(active config.ActiveRuntimeSettingsView, providers map[string]any) config.ActiveRuntimeSettingsView {
	providerID := strings.TrimSpace(active.DefaultProvider)
	if providerID == "" || providers == nil {
		return active
	}
	provider, _ := providers[providerID].(map[string]any)
	if len(provider) == 0 {
		return active
	}
	active.Model = firstUserSettingsString(provider, active.Model, "model")
	active.BaseURL = firstUserSettingsString(provider, active.BaseURL, "baseURL", "baseUrl", "base_url")
	active.OpenAIAPI = firstUserSettingsString(provider, active.OpenAIAPI, "openAIAPI", "openaiAPI", "openai_api", "api")
	active.ConversationDisplay = normalizeProviderConversationDisplay(firstUserSettingsString(provider, active.ConversationDisplay, "conversationDisplay", "conversation_display", "chatDisplay", "chat_display"))
	active.Auth = firstUserSettingsString(provider, active.Auth, "auth", "authMode", "auth_mode")
	active.OAuthProvider = firstUserSettingsString(provider, active.OAuthProvider, "oauthProvider", "oauth_provider")
	active.OAuthTokenEnv = firstUserSettingsString(provider, active.OAuthTokenEnv, "oauthTokenEnv", "oauth_token_env")
	active.OAuthTokenPath = firstUserSettingsString(provider, active.OAuthTokenPath, "oauthTokenPath", "oauth_token_path")
	return active
}

// Server.applyActiveRuntimeSettings attempts to switch the current runtime after the settings
// file has been persisted. Persistence remains authoritative if live apply fails.
func (s *Server) applyActiveRuntimeSettings(view *config.WorkspaceSettingsView) {
	if view == nil {
		return
	}
	active := activeRuntimeWithProviderDefaults(view.Settings.ActiveRuntime, view.Settings.Providers)
	if !activeRuntimeSettingsPresent(active) {
		return
	}
	if s.cfg.SwitchProvider == nil {
		appendWorkspaceSettingsWarning(view, "active runtime settings saved; restart required to apply them")
		view.RestartRequired = true
		return
	}
	result, err := s.cfg.SwitchProvider(ProviderSwitchRequest{
		ID:       strings.TrimSpace(active.DefaultProvider),
		Model:    strings.TrimSpace(active.Model),
		BaseURL:  strings.TrimSpace(active.BaseURL),
		Endpoint: providerEndpointConfigFromSettingsWithSecrets(active, view.Settings.Providers, readUserSettingsProviders(filepath.Join(s.userSettingsDir(), "settings.json"))),
	})
	if err != nil {
		appendWorkspaceSettingsWarning(view, fmt.Sprintf("active runtime settings saved; restart may be required: %v", err))
		view.RestartRequired = true
		return
	}
	s.applyProviderResult(result)
	view.RestartRequired = false
}

// appendWorkspaceSettingsWarning records a warning on both the response and the active runtime
// view so clients can surface it wherever they already read settings data.
func appendWorkspaceSettingsWarning(view *config.WorkspaceSettingsView, warning string) {
	warning = strings.TrimSpace(warning)
	if warning == "" {
		return
	}
	view.Warnings = append(view.Warnings, warning)
	view.Settings.ActiveRuntime.Warnings = append(view.Settings.ActiveRuntime.Warnings, warning)
}

// Server.saveRawSettings implements the save raw settings operation for the Server receiver.
func (s *Server) saveRawSettings(raw string, scope string) error {
	var settings map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return fmt.Errorf("parse settings: %w", err)
	}
	targetDir, err := s.settingsDirForScope(scope)
	if err != nil {
		return err
	}
	nextSettings := s.cfg.Settings
	if webRaw, ok := settings["webUI"]; ok {
		var web config.WebUIConfig
		data, _ := json.Marshal(webRaw)
		if err := json.Unmarshal(data, &web); err != nil {
			return fmt.Errorf("parse webUI settings: %w", err)
		}
		nextSettings = normalizeWebUISettings(web)
	}
	var nextMode *config.PermissionMode
	if rawMode, ok := settings["permissionMode"]; ok {
		modeText, ok := rawMode.(string)
		if !ok {
			return fmt.Errorf("permissionMode must be a string")
		}
		next, err := config.ParsePermissionMode(modeText)
		if err != nil {
			return err
		}
		nextMode = &next
	}
	if errors := config.ValidateSettingsMap(settings); len(errors) > 0 {
		return fmt.Errorf("settings validation failed: %s", formatSettingsValidationErrors(errors))
	}
	if _, _, err := config.WriteSettingsJSON(targetDir, raw); err != nil {
		return err
	}
	s.cfg.Settings = nextSettings
	if nextMode != nil {
		if s.cfg.SetPermissionMode != nil {
			if err := s.cfg.SetPermissionMode(*nextMode); err != nil {
				return err
			}
		}
		s.cfg.PermissionMode = nextMode.String()
	}
	return nil
}

// formatSettingsValidationErrors implements the format settings validation errors operation.
func formatSettingsValidationErrors(errors []config.SettingsValidationError) string {
	parts := make([]string, 0, len(errors))
	for _, err := range errors {
		if strings.TrimSpace(err.Field) == "" {
			parts = append(parts, err.Message)
			continue
		}
		parts = append(parts, err.Field+": "+err.Message)
	}
	return strings.Join(parts, "; ")
}

// Server.settingsDirForScope implements the settings dir for scope operation for the Server receiver.
func (s *Server) settingsDirForScope(scope string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "", "project", "workspace":
		return strings.TrimSpace(s.cfg.CWD), nil
	case "user", "global":
		return s.userSettingsDir(), nil
	default:
		return "", fmt.Errorf("unknown settings scope: %s", scope)
	}
}

func (s *Server) settingsWorkspaceForScope(scope string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "", "project", "workspace":
		return strings.TrimSpace(s.cfg.CWD), nil
	case "user", "global":
		return s.userSettingsWorkspaceDir(), nil
	default:
		return "", fmt.Errorf("unknown settings scope: %s", scope)
	}
}

// Server.userSettingsDir implements the user settings dir operation for the Server receiver.
func (s *Server) userSettingsDir() string {
	return webUIConfigHome(s.cfg.ConfigHome)
}

func (s *Server) userSettingsWorkspaceDir() string {
	dir := s.userSettingsDir()
	if filepath.Base(dir) == ".tastecode" {
		return filepath.Dir(dir)
	}
	return dir
}

func (s *Server) loadUserSettingsView() (*config.WorkspaceSettingsView, error) {
	return config.LoadWorkspaceSettingsView(s.userSettingsWorkspaceDir())
}

func (s *Server) readUserSettingsJSON() (string, string, error) {
	settingsPath := filepath.Join(s.userSettingsDir(), "settings.json")
	if err := ensureDefaultSettingsFile(settingsPath); err != nil {
		return "", "", err
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		return "", "", fmt.Errorf("read settings: %w", err)
	}
	if strings.TrimSpace(string(data)) == "" {
		data = []byte("{}")
	}
	var formatted any
	if err := json.Unmarshal(data, &formatted); err != nil {
		return "", "", err
	}
	return settingsPath, string(data), nil
}

func (s *Server) writeUserSettingsJSON(raw string) (string, string, error) {
	settingsPath := filepath.Join(s.userSettingsDir(), "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return "", "", fmt.Errorf("create settings dir: %w", err)
	}
	var formatted any
	if err := json.Unmarshal([]byte(raw), &formatted); err != nil {
		return "", "", err
	}
	out, err := json.MarshalIndent(formatted, "", "  ")
	if err != nil {
		return "", "", err
	}
	out = append(out, '\n')
	if err := os.WriteFile(settingsPath, out, 0644); err != nil {
		return "", "", fmt.Errorf("write settings: %w", err)
	}
	return settingsPath, string(out), nil
}

func ensureDefaultSettingsFile(settingsPath string) error {
	if _, err := os.Stat(settingsPath); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return fmt.Errorf("create settings dir: %w", err)
	}
	return os.WriteFile(settingsPath, []byte(config.DefaultSettingsJSON), 0644)
}

// Server.currentPermissionMode implements the current permission mode operation for the Server
// receiver.
func (s *Server) currentPermissionMode() string {
	mode, err := config.ParsePermissionMode(s.cfg.PermissionMode)
	if err != nil {
		return config.PermissionDangerFullAccess.String()
	}
	return mode.String()
}

// Server.sessionPersistenceConfig implements the session persistence config operation for the
// Server receiver.
func (s *Server) sessionPersistenceConfig(workspaceRoot string) config.SessionPersistenceConfig {
	cfg := config.DefaultSessionPersistenceConfig()
	loader := config.NewConfigLoader(workspaceRoot, s.userSettingsDir())
	if loaded, err := loader.Load(); err == nil {
		cfg = loaded.FeatureConfig.SessionPersistence
	}
	if strings.TrimSpace(cfg.Backend) == "" {
		cfg.Backend = config.DefaultSessionPersistenceBackend
	}
	if strings.TrimSpace(cfg.SQLitePath) == "" {
		cfg.SQLitePath = config.DefaultSessionPersistenceSQLitePath
	}
	if strings.TrimSpace(cfg.PostgresDsnEnv) == "" {
		cfg.PostgresDsnEnv = config.DefaultSessionPersistencePostgresDsnEnv
	}
	return cfg
}

// Server.sessionPersistenceStatus implements the session persistence status operation for the
// Server receiver.
func (s *Server) sessionPersistenceStatus(ctx context.Context, workspaceRoot string) sessionPersistenceStatusResponse {
	return s.sessionPersistenceStatusForSQLitePath(ctx, workspaceRoot, "")
}

// Server.sessionPersistenceStatusForSQLitePath implements the session persistence status for
// sq lite path operation for the Server receiver.
func (s *Server) sessionPersistenceStatusForSQLitePath(ctx context.Context, workspaceRoot string, sqlitePath string) sessionPersistenceStatusResponse {
	cfg := s.sessionPersistenceConfig(workspaceRoot)
	resolver := configured.NewResolver(cfg, workspaceRoot)
	if strings.TrimSpace(sqlitePath) == "" {
		sqlitePath = resolver.SQLitePath(workspaceRoot)
	}
	badgerPath := resolver.BadgerPath(workspaceRoot)
	resp := sessionPersistenceStatusResponse{
		Backend:            cfg.NormalizedBackend(),
		WorkspaceRoot:      filepath.ToSlash(workspaceRoot),
		SQLitePath:         filepath.ToSlash(sqlitePath),
		BadgerPath:         filepath.ToSlash(badgerPath),
		PostgresDsnEnv:     strings.TrimSpace(cfg.PostgresDsnEnv),
		PostgresConfigured: strings.TrimSpace(os.Getenv(strings.TrimSpace(cfg.PostgresDsnEnv))) != "",
	}
	resp.JSONLSessions, resp.JSONLError = countSessionRepository(ctx, func() (persist.Repository, func(), error) {
		repo, err := jsonlsession.FromCwd(workspaceRoot)
		return repo, nil, err
	}, workspaceRoot)
	if sqlitePath == ":memory:" {
		resp.SQLiteError = "sqlite status is unavailable for :memory:"
	} else if _, err := os.Stat(sqlitePath); err == nil {
		resp.SQLiteSessions, resp.SQLiteError = countSessionRepository(ctx, func() (persist.Repository, func(), error) {
			repo, err := sqlitesession.Open(sqlitePath, workspaceRoot)
			if err != nil {
				return nil, nil, err
			}
			return repo, func() { _ = repo.Close() }, nil
		}, workspaceRoot)
	} else if err != nil && !os.IsNotExist(err) {
		resp.SQLiteError = err.Error()
	}
	if badgerPath == "" {
		resp.BadgerError = "badger session path is unavailable"
	} else if _, err := os.Stat(badgerPath); err == nil {
		resp.BadgerSessions, resp.BadgerError = countSessionRepository(ctx, func() (persist.Repository, func(), error) {
			repo, err := badgersession.Open(badgerPath, workspaceRoot)
			if err != nil {
				return nil, nil, err
			}
			return repo, func() { _ = repo.Close() }, nil
		}, workspaceRoot)
	} else if err != nil && !os.IsNotExist(err) {
		resp.BadgerError = err.Error()
	}
	switch resp.Backend {
	case persist.BackendJSONL:
		resp.ActiveSessions = resp.JSONLSessions
		resp.ActiveError = resp.JSONLError
	case persist.BackendSQLite:
		resp.ActiveSessions = resp.SQLiteSessions
		resp.ActiveError = resp.SQLiteError
	case persist.BackendBadger:
		resp.ActiveSessions = resp.BadgerSessions
		resp.ActiveError = resp.BadgerError
	case persist.BackendPostgres:
		if !resp.PostgresConfigured {
			resp.ActiveError = fmt.Sprintf("%s is not set", resp.PostgresDsnEnv)
		}
	default:
		resp.ActiveError = fmt.Sprintf("unsupported session persistence backend %q", resp.Backend)
	}
	return resp
}

// countSessionRepository implements the count session repository operation.
func countSessionRepository(ctx context.Context, open func() (persist.Repository, func(), error), workspaceRoot string) (int, string) {
	repo, closeRepo, err := open()
	if closeRepo != nil {
		defer closeRepo()
	}
	if err != nil {
		return 0, err.Error()
	}
	summaries, err := repo.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: workspaceRoot})
	if err != nil {
		return 0, err.Error()
	}
	return len(summaries), ""
}

// Server.runSessionPersistenceAction implements the run session persistence action operation
// for the Server receiver.
func (s *Server) runSessionPersistenceAction(ctx context.Context, workspaceRoot string, req sessionPersistenceActionRequest) (sessionPersistenceActionResponse, error) {
	cfg := s.sessionPersistenceConfig(workspaceRoot)
	sqlitePath := sessionPersistenceSQLitePath(workspaceRoot, cfg, req.SQLitePath)
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "migrate", "migrate-jsonl-to-sqlite", "jsonl-to-sqlite":
		jsonlRepo, err := jsonlsession.FromCwd(workspaceRoot)
		if err != nil {
			return sessionPersistenceActionResponse{}, err
		}
		sqliteRepo, err := sqlitesession.Open(sqlitePath, workspaceRoot)
		if err != nil {
			return sessionPersistenceActionResponse{}, err
		}
		defer sqliteRepo.Close()
		result, err := sqliteRepo.ImportFrom(ctx, jsonlRepo, workspaceRoot)
		if err != nil {
			return sessionPersistenceActionResponse{}, err
		}
		return sessionPersistenceActionResponse{
			Kind:          "session_migration",
			Action:        "migrate-jsonl-to-sqlite",
			WorkspaceRoot: filepath.ToSlash(workspaceRoot),
			From:          persist.BackendJSONL,
			To:            persist.BackendSQLite,
			SQLitePath:    filepath.ToSlash(sqlitePath),
			Imported:      result.Imported,
			Skipped:       result.Skipped,
			Sources:       result.Sources,
			Status:        s.sessionPersistenceStatusForSQLitePath(ctx, workspaceRoot, sqlitePath),
		}, nil
	case "restore", "restore-jsonl", "restore-sqlite-to-jsonl", "sqlite-to-jsonl":
		sqliteRepo, err := sqlitesession.Open(sqlitePath, workspaceRoot)
		if err != nil {
			return sessionPersistenceActionResponse{}, err
		}
		defer sqliteRepo.Close()
		jsonlRepo, err := jsonlsession.FromCwd(workspaceRoot)
		if err != nil {
			return sessionPersistenceActionResponse{}, err
		}
		result, err := persist.CopySnapshots(ctx, sqliteRepo, jsonlRepo, workspaceRoot, persist.BackendJSONL)
		if err != nil {
			return sessionPersistenceActionResponse{}, err
		}
		return sessionPersistenceActionResponse{
			Kind:          "session_restore_jsonl",
			Action:        "restore-sqlite-to-jsonl",
			WorkspaceRoot: filepath.ToSlash(workspaceRoot),
			From:          persist.BackendSQLite,
			To:            persist.BackendJSONL,
			SQLitePath:    filepath.ToSlash(sqlitePath),
			Imported:      result.Imported,
			Skipped:       result.Skipped,
			Status:        s.sessionPersistenceStatusForSQLitePath(ctx, workspaceRoot, sqlitePath),
		}, nil
	default:
		return sessionPersistenceActionResponse{}, fmt.Errorf("action must be migrate-jsonl-to-sqlite or restore-sqlite-to-jsonl")
	}
}

// sessionPersistenceSQLitePath implements the session persistence sq lite path operation.
func sessionPersistenceSQLitePath(workspaceRoot string, cfg config.SessionPersistenceConfig, override string) string {
	override = strings.TrimSpace(override)
	if override != "" {
		return resolveWebUIPath(workspaceRoot, override)
	}
	return configured.NewResolver(cfg, workspaceRoot).SQLitePath(workspaceRoot)
}

// Server.requestWorkspaceRoot implements the request workspace root operation for the Server receiver.
func (s *Server) requestWorkspaceRoot(r *http.Request) string {
	root := ""
	if r != nil {
		root = firstNonEmpty(
			r.URL.Query().Get("workspaceRoot"),
			r.URL.Query().Get("cwd"),
		)
	}
	root = firstNonEmpty(root, strings.TrimSpace(s.cfg.CWD))
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	if info, err := os.Stat(root); err == nil && info.IsDir() {
		return filepath.Clean(root)
	}
	return strings.TrimSpace(s.cfg.CWD)
}

// Server.requestChatHistoryWorkspaceRoot implements the request chat history workspace root
// operation for the Server receiver.
func (s *Server) requestChatHistoryWorkspaceRoot(r *http.Request) (string, bool) {
	root := ""
	explicit := false
	if r != nil {
		root = firstNonEmpty(
			r.URL.Query().Get("workspaceRoot"),
			r.URL.Query().Get("cwd"),
		)
		explicit = strings.TrimSpace(root) != ""
	}
	root = firstNonEmpty(root, strings.TrimSpace(s.cfg.CWD))
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	if info, err := os.Stat(root); err == nil && info.IsDir() {
		return filepath.Clean(root), true
	}
	if explicit {
		return filepath.Clean(root), false
	}
	return strings.TrimSpace(s.cfg.CWD), false
}
