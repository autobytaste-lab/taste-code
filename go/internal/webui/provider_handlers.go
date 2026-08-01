// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	apipkg "github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// Server.handleProviders implements the handle providers operation for the Server receiver.
func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, s.providersResponse())
}

// Server.handleProviderModelProfiles implements the handle provider model profiles operation
// for the Server receiver.
func (s *Server) handleProviderModelProfiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	settings, err := loadProviderModelSettings(s.userSettingsWorkspaceDir())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	profiles := make([]providerModelProfileDTO, 0, len(settings))
	for id, raw := range settings {
		profile := providerModelProfileFromSettings(id, raw)
		if profile.ID != "" {
			profiles = append(profiles, profile)
		}
	}
	sort.Slice(profiles, func(i, j int) bool { return profiles[i].ID < profiles[j].ID })
	writeJSON(w, http.StatusOK, providerModelProfilesResponse{Models: profiles})
}

// Server.handleProviderModelProfile implements the handle provider model profile operation for
// the Server receiver.
func (s *Server) handleProviderModelProfile(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/providers/model-profiles/")
	id = strings.Trim(strings.TrimSpace(id), "/")
	if unescaped, err := url.PathUnescape(id); err == nil {
		id = strings.TrimSpace(unescaped)
	}
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model profile id is required"})
		return
	}
	switch r.Method {
	case http.MethodPut:
		s.handleProviderModelProfilePut(w, r, id)
	case http.MethodDelete:
		s.handleProviderModelProfileDelete(w, r, id)
	default:
		methodNotAllowed(w, http.MethodPut+", "+http.MethodDelete)
	}
}

// Server.handleProviderModelProfilePut implements the handle provider model profile put
// operation for the Server receiver.
func (s *Server) handleProviderModelProfilePut(w http.ResponseWriter, r *http.Request, id string) {
	var req providerModelProfileDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	req.ID = id
	req.Provider = strings.TrimSpace(req.Provider)
	req.Model = strings.TrimSpace(req.Model)
	if req.Provider == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider is required"})
		return
	}
	if req.Model == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model is required"})
		return
	}
	if req.CompactContextWindow > 0 && req.ContextWindow > 0 && req.CompactContextWindow > req.ContextWindow {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "compactContextWindow must be less than or equal to contextWindow"})
		return
	}
	settings, err := readSettingsMap(s.providerModelSettingsDir())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	models, _ := settings["models"].(map[string]interface{})
	if models == nil {
		models = map[string]interface{}{}
		settings["models"] = models
	}
	models[id] = providerModelProfileSettingsMap(req)
	if err := writeSettingsMap(s.providerModelSettingsDir(), settings); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, req)
}

// Server.handleProviderModelProfileDelete implements the handle provider model profile delete
// operation for the Server receiver.
func (s *Server) handleProviderModelProfileDelete(w http.ResponseWriter, r *http.Request, id string) {
	settings, err := readSettingsMap(s.providerModelSettingsDir())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	models, _ := settings["models"].(map[string]interface{})
	if models != nil {
		delete(models, id)
	}
	if err := writeSettingsMap(s.providerModelSettingsDir(), settings); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

func workspaceSettingsDir(workspaceRoot string) string {
	if filepath.Base(workspaceRoot) == ".tastecode" {
		return workspaceRoot
	}
	return filepath.Join(workspaceRoot, ".tastecode")
}

func (s *Server) providerModelSettingsDir() string {
	if strings.TrimSpace(s.cfg.ConfigHome) != "" {
		return s.userSettingsDir()
	}
	return workspaceSettingsDir(strings.TrimSpace(s.cfg.CWD))
}

func (s *Server) providerModelSettingsWorkspaceDir() string {
	if strings.TrimSpace(s.cfg.ConfigHome) != "" {
		return s.userSettingsWorkspaceDir()
	}
	return strings.TrimSpace(s.cfg.CWD)
}

// loadProviderModelSettings implements the load provider model settings operation.
func loadProviderModelSettings(workspaceRoot string) (map[string]interface{}, error) {
	settings, err := readSettingsMap(workspaceSettingsDir(workspaceRoot))
	if err != nil {
		return nil, err
	}
	models, _ := settings["models"].(map[string]interface{})
	if models == nil {
		models = map[string]interface{}{}
	}
	return models, nil
}

// readSettingsMap implements the read settings map operation.
func readSettingsMap(configDir string) (map[string]interface{}, error) {
	settingsPath := filepath.Join(configDir, "settings.json")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return nil, fmt.Errorf("create settings dir: %w", err)
	}
	settings := map[string]interface{}{}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return settings, nil
		}
		return nil, fmt.Errorf("read settings: %w", err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return settings, nil
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return nil, fmt.Errorf("parse settings: %w", err)
	}
	return settings, nil
}

// writeSettingsMap implements the write settings map operation.
func writeSettingsMap(configDir string, settings map[string]interface{}) error {
	settingsPath := filepath.Join(configDir, "settings.json")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return fmt.Errorf("create settings dir: %w", err)
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(settingsPath, data, 0644); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}
	return nil
}

// providerModelProfileFromSettings implements the provider model profile from settings operation.
func providerModelProfileFromSettings(id string, raw interface{}) providerModelProfileDTO {
	obj, ok := raw.(map[string]interface{})
	if !ok {
		return providerModelProfileDTO{}
	}
	profile := providerModelProfileDTO{ID: strings.TrimSpace(id)}
	profile.Provider = stringFromMap(obj, "provider")
	profile.Model = stringFromMap(obj, "model")
	profile.Capabilities = stringsFromMap(obj, "capabilities")
	profile.Responsibilities = stringsFromMap(obj, "responsibilities")
	profile.Quality = intFromMap(obj, "quality")
	profile.Speed = intFromMap(obj, "speed")
	profile.Cost = intFromMap(obj, "cost")
	profile.ContextWindow = uint32FromMap(obj, "contextWindow", "context_window")
	profile.CompactContextWindow = uint32FromMap(obj, "compactContextWindow", "compact_context_window")
	profile.MaxOutputTokens = uint32FromMap(obj, "maxOutputTokens", "max_output_tokens")
	if enabled, ok := obj["enabled"].(bool); ok {
		profile.Enabled = &enabled
	}
	return profile
}

// providerModelProfileSettingsMap implements the provider model profile settings map operation.
func providerModelProfileSettingsMap(profile providerModelProfileDTO) map[string]interface{} {
	out := map[string]interface{}{
		"provider": profile.Provider,
		"model":    profile.Model,
	}
	if len(profile.Capabilities) > 0 {
		out["capabilities"] = trimNonEmptyStrings(profile.Capabilities)
	}
	if len(profile.Responsibilities) > 0 {
		out["responsibilities"] = trimNonEmptyStrings(profile.Responsibilities)
	}
	if profile.Quality != 0 {
		out["quality"] = profile.Quality
	}
	if profile.Speed != 0 {
		out["speed"] = profile.Speed
	}
	if profile.Cost != 0 {
		out["cost"] = profile.Cost
	}
	if profile.ContextWindow != 0 {
		out["contextWindow"] = profile.ContextWindow
	}
	if profile.CompactContextWindow != 0 {
		out["compactContextWindow"] = profile.CompactContextWindow
	}
	if profile.MaxOutputTokens != 0 {
		out["maxOutputTokens"] = profile.MaxOutputTokens
	}
	if profile.Enabled != nil {
		out["enabled"] = *profile.Enabled
	}
	return out
}

// stringFromMap implements the string from map operation.
func stringFromMap(obj map[string]interface{}, key string) string {
	if value, ok := obj[key].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

// stringsFromMap implements the strings from map operation.
func stringsFromMap(obj map[string]interface{}, key string) []string {
	values, ok := obj[key].([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if s, ok := value.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

// trimNonEmptyStrings implements the trim non empty strings operation.
func trimNonEmptyStrings(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// intFromMap implements the int from map operation.
func intFromMap(obj map[string]interface{}, key string) int {
	switch value := obj[key].(type) {
	case float64:
		return int(value)
	case json.Number:
		if n, err := value.Int64(); err == nil {
			return int(n)
		}
	}
	return 0
}

// uint32FromMap implements the uint 32 from map operation.
func uint32FromMap(obj map[string]interface{}, keys ...string) uint32 {
	for _, key := range keys {
		switch value := obj[key].(type) {
		case float64:
			if value > 0 {
				return uint32(value)
			}
		case json.Number:
			if n, err := value.Int64(); err == nil && n > 0 {
				return uint32(n)
			}
		}
	}
	return 0
}

// Server.handleProviderModels implements the handle provider models operation for the Server receiver.
func (s *Server) handleProviderModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
		return
	}
	if r.Method == http.MethodPost {
		s.handleProviderModelsForConfig(w, r)
		return
	}
	writeJSON(w, http.StatusOK, s.providerModels(r.Context()))
}

// Server.handleProviderModelsForConfig implements the handle provider models for config
// operation for the Server receiver.
func (s *Server) handleProviderModelsForConfig(w http.ResponseWriter, r *http.Request) {
	var req providerModelsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, providerModelsResponse{Models: []string{}, Error: fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	writeJSON(w, http.StatusOK, s.providerModelsForConfig(r.Context(), req))
}

func (s *Server) providerModels(ctx context.Context) providerModelsResponse {
	if s.cfg.ProviderModels == nil {
		return providerModelsResponse{Models: []string{}, Error: "provider model listing is not configured"}
	}
	models, err := s.cfg.ProviderModels(ctx)
	if err != nil {
		return providerModelsResponse{Models: []string{}, Error: err.Error()}
	}
	return providerModelsResponse{Models: uniqueSortedStrings(models)}
}

func (s *Server) providerModelsForConfig(ctx context.Context, req providerModelsRequest) providerModelsResponse {
	req.ID = strings.TrimSpace(req.ID)
	req.Type = strings.TrimSpace(req.Type)
	req.BaseURL = strings.TrimSpace(req.BaseURL)
	req.Auth = strings.TrimSpace(req.Auth)
	req.APIKey = strings.TrimSpace(req.APIKey)
	req.OpenAIAPI = strings.TrimSpace(req.OpenAIAPI)
	req.OAuthProvider = strings.TrimSpace(req.OAuthProvider)
	req.OAuthTokenEnv = strings.TrimSpace(req.OAuthTokenEnv)
	req.OAuthTokenPath = strings.TrimSpace(req.OAuthTokenPath)
	req.Model = strings.TrimSpace(req.Model)
	if isCodexProviderModelRequest(req) {
		if req.Type == "" {
			req.Type = "codex"
		}
		if req.BaseURL == "" {
			req.BaseURL = apipkg.CodexBackendBaseURL()
		}
		if req.Auth == "" {
			req.Auth = "oauth"
		}
		if req.OAuthProvider == "" {
			req.OAuthProvider = "codex"
		}
		status := apipkg.CodexOAuthStatus(req.OAuthTokenPath)
		if !status.Valid {
			return providerModelsResponse{Models: []string{}, Error: fmt.Sprintf("Codex OAuth is not ready; run `tastecode auth login --token-path %s`", apipkg.CodexOAuthDefaultTokenPath())}
		}
		if req.OAuthTokenPath == "" {
			req.OAuthTokenPath = status.Path
		}
	}
	if req.BaseURL == "" {
		return providerModelsResponse{Models: []string{}, Error: "provider baseUrl is required"}
	}
	if req.Type == "" {
		req.Type = "openai-compatible"
	}
	endpoint := config.ProviderEndpointConfig{
		Type:           req.Type,
		BaseURL:        req.BaseURL,
		Auth:           req.Auth,
		APIKey:         req.APIKey,
		OpenAIAPI:      req.OpenAIAPI,
		OAuthProvider:  req.OAuthProvider,
		OAuthTokenEnv:  req.OAuthTokenEnv,
		OAuthTokenPath: req.OAuthTokenPath,
	}
	if shouldResolveProviderModelAPIKey(endpoint) && strings.TrimSpace(endpoint.APIKey) == "" {
		apiKey, err := s.providerModelAPIKey(req.ID, endpoint)
		if err != nil {
			return providerModelsResponse{Models: []string{}, Error: err.Error()}
		}
		if apiKey != "" {
			endpoint.APIKey = apiKey
		}
	}
	timeoutMS := s.cfg.RuntimeConfig.FeatureConfig.HTTPClient.TimeoutMS
	if timeoutMS <= 0 {
		timeoutMS = 8000
	}
	models, err := apipkg.FetchProviderModelsForEndpoint(
		ctx,
		endpoint,
		time.Duration(timeoutMS)*time.Millisecond,
	)
	if err != nil {
		return providerModelsResponse{Models: []string{}, Error: err.Error()}
	}
	return providerModelsResponse{Models: uniqueSortedStrings(models)}
}

func (s *Server) providerModelAPIKey(providerID string, endpoint config.ProviderEndpointConfig) (string, error) {
	if key := providerModelAPIKeyFromUserSettings(providerID, endpoint, s.cfg.ConfigHome); key != "" {
		return key, nil
	}
	if key := providerModelAPIKeyFromRuntimeConfig(providerID, endpoint, s.cfg.RuntimeConfig); key != "" {
		return key, nil
	}
	if defaultProviderModelAPIKeyEnv(endpoint) != "" {
		providerName := providerModelAPIKeyProviderName(endpoint)
		providerID := strings.ToLower(strings.NewReplacer(".", "", "-", "", "_", "", " ", "").Replace(providerName))
		return "", fmt.Errorf("%s API key is not configured; save providers.%s.apiKey in %s", providerName, providerID, filepath.Join(webUIConfigHome(s.cfg.ConfigHome), "settings.json"))
	}
	return "", nil
}

func providerModelAPIKeyFromRuntimeConfig(providerID string, endpoint config.ProviderEndpointConfig, cfg config.RuntimeConfig) string {
	for _, id := range providerModelSettingsCandidateIDs(providerID, endpoint) {
		if provider, ok := cfg.FeatureConfig.Providers[id]; ok {
			if key := strings.TrimSpace(provider.APIKey); key != "" {
				return key
			}
		}
	}
	if cfg.FeatureConfig.DefaultProvider != nil {
		defaultProvider := strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider)
		for _, id := range providerModelSettingsCandidateIDs(providerID, endpoint) {
			if strings.EqualFold(defaultProvider, id) {
				return strings.TrimSpace(cfg.FeatureConfig.APIKey)
			}
		}
	}
	return ""
}

func providerModelAPIKeyFromUserSettings(providerID string, endpoint config.ProviderEndpointConfig, configHome string) string {
	for _, settings := range readProviderModelUserSettingsCandidates(configHome) {
		if len(settings) == 0 {
			continue
		}
		providers, _ := settings["providers"].(map[string]interface{})
		for _, id := range providerModelSettingsCandidateIDs(providerID, endpoint) {
			if provider, ok := providers[id].(map[string]interface{}); ok {
				if key := settingsString(provider, "apiKey", "api_key"); key != "" {
					return key
				}
			}
		}
		if providers != nil {
			for _, raw := range providers {
				provider, _ := raw.(map[string]interface{})
				if provider == nil || !providerSettingsMatchesEndpoint(provider, endpoint) {
					continue
				}
				if key := settingsString(provider, "apiKey", "api_key"); key != "" {
					return key
				}
			}
		}
		defaultProvider := settingsString(settings, "defaultProvider")
		for _, id := range providerModelSettingsCandidateIDs(providerID, endpoint) {
			if strings.EqualFold(defaultProvider, id) {
				return settingsString(settings, "apiKey", "api_key")
			}
		}
	}
	return ""
}

func readProviderModelUserSettingsCandidates(configHome string) []map[string]interface{} {
	paths := providerModelUserSettingsPaths(configHome)
	settings := make([]map[string]interface{}, 0, len(paths))
	for _, settingsPath := range paths {
		data, err := os.ReadFile(settingsPath)
		if err != nil {
			continue
		}
		var doc map[string]interface{}
		if err := json.Unmarshal(data, &doc); err != nil {
			continue
		}
		settings = append(settings, doc)
	}
	return settings
}

func providerModelUserSettingsPaths(configHome string) []string {
	paths := []string{filepath.Join(webUIConfigHome(configHome), "settings.json")}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		homeSettingsPath := filepath.Join(home, ".tastecode", "settings.json")
		seen := false
		for _, path := range paths {
			if filepath.Clean(path) == filepath.Clean(homeSettingsPath) {
				seen = true
				break
			}
		}
		if !seen {
			paths = append(paths, homeSettingsPath)
		}
	}
	return paths
}

func readProviderModelUserSettings(configHome string) map[string]interface{} {
	settings := readProviderModelUserSettingsCandidates(configHome)
	if len(settings) == 0 {
		return nil
	}
	return settings[0]
}

func providerModelSettingsCandidateIDs(providerID string, endpoint config.ProviderEndpointConfig) []string {
	values := []string{
		providerID,
		endpoint.Type,
	}
	switch defaultProviderModelAPIKeyEnv(endpoint) {
	case "DEEPSEEK_API_KEY":
		values = append(values, "deepseek")
	case "ZAI_API_KEY":
		values = append(values, "zai", "z.ai", "z-ai", "z_ai")
	}
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		trimmed := strings.ToLower(strings.TrimSpace(value))
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	return out
}

func providerSettingsMatchesEndpoint(provider map[string]interface{}, endpoint config.ProviderEndpointConfig) bool {
	providerType := strings.ToLower(settingsString(provider, "type"))
	if providerType != "" && strings.EqualFold(providerType, endpoint.Type) {
		return true
	}
	baseURL := strings.TrimRight(settingsString(provider, "baseURL", "baseUrl", "base_url"), "/")
	endpointBaseURL := strings.TrimRight(strings.TrimSpace(endpoint.BaseURL), "/")
	return baseURL != "" && endpointBaseURL != "" && strings.EqualFold(baseURL, endpointBaseURL)
}

func settingsString(values map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key].(string); ok {
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func isCodexProviderModelRequest(req providerModelsRequest) bool {
	values := []string{
		req.ID,
		req.Type,
		req.Auth,
		req.OAuthProvider,
	}
	for _, value := range values {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "codex", "chatgpt", "openai-codex", "openai_codex", "openai-gpt", "openai_gpt":
			return true
		}
	}
	return false
}

func shouldResolveProviderModelAPIKey(endpoint config.ProviderEndpointConfig) bool {
	switch strings.ToLower(strings.TrimSpace(endpoint.Auth)) {
	case "none", "disabled", "off", "oauth", "chatgpt", "codex":
		return false
	default:
		return true
	}
}

func defaultProviderModelAPIKeyEnv(endpoint config.ProviderEndpointConfig) string {
	values := []string{
		endpoint.Type,
		endpoint.BaseURL,
	}
	for _, value := range values {
		lower := strings.ToLower(strings.TrimSpace(value))
		if lower == "deepseek" ||
			lower == "deep-seek" ||
			lower == "deep_seek" ||
			strings.Contains(lower, "api.deepseek.com") {
			return "DEEPSEEK_API_KEY"
		}
		if lower == "zai" ||
			lower == "z.ai" ||
			lower == "z-ai" ||
			lower == "z_ai" ||
			strings.Contains(lower, "api.z.ai") ||
			strings.Contains(lower, "open.bigmodel.cn") {
			return "ZAI_API_KEY"
		}
	}
	return ""
}

func providerModelAPIKeyProviderName(endpoint config.ProviderEndpointConfig) string {
	switch defaultProviderModelAPIKeyEnv(endpoint) {
	case "DEEPSEEK_API_KEY":
		return "DeepSeek"
	case "ZAI_API_KEY":
		return "Z.ai"
	default:
		return "Provider"
	}
}

// Server.handleProviderSwitch implements the handle provider switch operation for the Server receiver.
func (s *Server) handleProviderSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.cfg.SwitchProvider == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider switching is not configured"})
		return
	}
	var req ProviderSwitchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	req.Model = strings.TrimSpace(req.Model)
	req.BaseURL = strings.TrimSpace(req.BaseURL)
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider id is required"})
		return
	}
	result, err := s.cfg.SwitchProvider(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.applyProviderResult(result)
	writeJSON(w, http.StatusOK, result)
}

// Server.handleCodexOAuthLogin implements the handle codex o auth login operation for the
// Server receiver.
func (s *Server) handleCodexOAuthLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.cfg.CodexOAuthLogin == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Codex OAuth login is not configured"})
		return
	}
	result, err := s.cfg.CodexOAuthLogin(r.Context())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// Server.providersResponse implements the providers response operation for the Server receiver.
func (s *Server) providersResponse() providersResponse {
	choices := []ProviderChoice{}
	if s.cfg.ProviderChoices != nil {
		choices = s.cfg.ProviderChoices()
	}
	for i := range choices {
		if choices[i].Available {
			choices[i].Enabled = true
		}
	}
	choices = s.providerChoicesWithWorkspaceSettings(choices)
	choices = s.providerChoicesWithActiveRuntimeSettings(choices)
	s.attachProviderUsage(choices)
	active := s.currentProviderResult(choices)
	if len(choices) == 0 && (active.Model != "" || active.Provider != "") {
		choices = append(choices, ProviderChoice{
			ID:                  firstNonEmpty(active.ID, active.Provider, "active"),
			Label:               firstNonEmpty(active.Label, active.Provider, active.ID, "active"),
			Type:                active.Type,
			Provider:            active.Provider,
			Model:               active.Model,
			BaseURL:             active.BaseURL,
			OpenAIAPI:           active.OpenAIAPI,
			ToolCallParser:      active.ToolCallParser,
			Auth:                active.Auth,
			Local:               active.Local,
			ConversationDisplay: active.ConversationDisplay,
			Enabled:             true,
			Available:           true,
			Active:              true,
		})
	}
	return providersResponse{
		Providers: choices,
		Active:    active,
	}
}

// providerChoicesWithWorkspaceSettings overlays the latest Brain provider registry state onto
// the runtime provider list. This keeps the composer switcher in sync after a settings save,
// even when the runtime's provider-choice callback still holds an older config snapshot.
func (s *Server) providerChoicesWithWorkspaceSettings(choices []ProviderChoice) []ProviderChoice {
	view, err := s.effectiveProviderSettingsView()
	if err != nil || view == nil || len(view.Settings.Providers) == 0 {
		return choices
	}
	providers := view.Settings.Providers
	out := make([]ProviderChoice, 0, max(len(choices), len(providers)))
	seen := make(map[string]bool, len(choices)+len(providers))
	for _, choice := range choices {
		id := strings.TrimSpace(choice.ID)
		if raw, ok := providers[id]; ok {
			if updated, ok := providerChoiceFromWorkspaceSettings(id, raw, choice); ok {
				choice = updated
			}
		}
		out = append(out, choice)
		if id != "" {
			seen[strings.ToLower(id)] = true
		}
	}
	ids := make([]string, 0, len(providers))
	for id := range providers {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" || seen[strings.ToLower(trimmed)] {
			continue
		}
		ids = append(ids, trimmed)
	}
	sort.SliceStable(ids, func(i, j int) bool {
		leftPriority := providerSettingsPriority(providers[ids[i]])
		rightPriority := providerSettingsPriority(providers[ids[j]])
		if leftPriority != rightPriority {
			return leftPriority > rightPriority
		}
		return ids[i] < ids[j]
	})
	for _, id := range ids {
		if choice, ok := providerChoiceFromWorkspaceSettings(id, providers[id], ProviderChoice{}); ok {
			out = append(out, choice)
		}
	}
	return out
}

func (s *Server) effectiveProviderSettingsView() (*config.WorkspaceSettingsView, error) {
	if strings.TrimSpace(s.cfg.ConfigHome) != "" {
		userSettingsPath := filepath.Join(s.userSettingsDir(), "settings.json")
		if _, err := os.Stat(userSettingsPath); err == nil {
			if view, loadErr := s.loadUserSettingsView(); loadErr == nil {
				return view, nil
			} else {
				return nil, loadErr
			}
		} else if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	return config.LoadWorkspaceSettingsView(s.cfg.CWD)
}

func providerChoiceFromWorkspaceSettings(id string, raw any, base ProviderChoice) (ProviderChoice, bool) {
	provider, ok := raw.(map[string]any)
	if !ok {
		if legacy, legacyOK := raw.(map[string]interface{}); legacyOK {
			provider = map[string]any(legacy)
			ok = true
		}
	}
	if !ok {
		return base, false
	}
	enabled := true
	if rawEnabled, ok := provider["enabled"]; ok {
		enabled = providerSettingsBool(rawEnabled)
	}
	choice := base
	choice.ID = firstNonEmpty(choice.ID, id)
	choice.Label = firstNonEmpty(choice.Label, id)
	choice.Type = firstNonEmpty(providerSettingsString(provider, "type"), choice.Type)
	choice.Provider = firstNonEmpty(choice.Provider, choice.Type, "provider")
	choice.Model = firstNonEmpty(choice.Model)
	choice.BaseURL = firstNonEmpty(providerSettingsString(provider, "baseURL", "baseUrl", "base_url"), choice.BaseURL)
	choice.OpenAIAPI = firstNonEmpty(providerSettingsString(provider, "openAIAPI", "openaiAPI", "openai_api", "api"), choice.OpenAIAPI)
	choice.ToolCallParser = firstNonEmpty(providerSettingsString(provider, "toolCallParser", "tool_call_parser"), choice.ToolCallParser)
	choice.Auth = firstNonEmpty(providerSettingsString(provider, "auth", "authMode", "auth_mode"), choice.Auth)
	choice.ConversationDisplay = normalizeProviderConversationDisplay(firstNonEmpty(providerSettingsString(provider, "conversationDisplay", "conversation_display"), choice.ConversationDisplay))
	choice.Local = choice.Local || providerSettingsBool(provider["local"])
	choice.Enabled = enabled
	choice.Available = enabled
	if !enabled {
		choice.Available = false
		choice.Detail = "disabled in Brain provider settings"
	} else if strings.TrimSpace(choice.Detail) == "" {
		choice.Detail = "configured provider profile"
	}
	return choice, true
}

func providerSettingsPriority(raw any) int {
	provider, ok := raw.(map[string]any)
	if !ok {
		return 0
	}
	for _, key := range []string{"priority", "order"} {
		switch value := provider[key].(type) {
		case int:
			return value
		case float64:
			return int(value)
		case string:
			var parsed int
			if _, err := fmt.Sscanf(strings.TrimSpace(value), "%d", &parsed); err == nil {
				return parsed
			}
		}
	}
	return 0
}

func providerSettingsString(values map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key].(string); ok {
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func providerSettingsBool(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "1", "true", "yes", "on", "enabled":
			return true
		default:
			return false
		}
	default:
		return false
	}
}

// providerChoicesWithActiveRuntimeSettings marks the provider saved in Brain settings as active
// and overlays its selected model/API metadata. This keeps /api/providers consistent immediately
// after settings are saved, even before the runtime callback has rebuilt provider choices.
func (s *Server) providerChoicesWithActiveRuntimeSettings(choices []ProviderChoice) []ProviderChoice {
	view, err := s.effectiveProviderSettingsView()
	if err != nil || view == nil || !activeRuntimeSettingsPresent(view.Settings.ActiveRuntime) {
		return choices
	}
	active := view.Settings.ActiveRuntime
	activeID := strings.TrimSpace(active.DefaultProvider)
	if activeID == "" {
		return choices
	}
	out := make([]ProviderChoice, 0, len(choices)+1)
	matched := false
	for _, choice := range choices {
		if providerChoiceMatchesActiveRuntime(choice, activeID) {
			choice = providerChoiceWithActiveRuntime(choice, active)
			matched = true
		} else {
			choice.Active = false
		}
		out = append(out, choice)
	}
	if !matched {
		out = append(out, providerChoiceWithActiveRuntime(ProviderChoice{
			ID:        activeID,
			Label:     activeID,
			Enabled:   true,
			Available: true,
		}, active))
	}
	return out
}

func providerChoiceMatchesActiveRuntime(choice ProviderChoice, activeID string) bool {
	activeID = strings.ToLower(strings.TrimSpace(activeID))
	if activeID == "" {
		return false
	}
	for _, value := range []string{choice.ID, choice.Label, choice.Provider, choice.Type} {
		if strings.ToLower(strings.TrimSpace(value)) == activeID {
			return true
		}
	}
	return false
}

func providerChoiceWithActiveRuntime(choice ProviderChoice, active config.ActiveRuntimeSettingsView) ProviderChoice {
	choice.ID = firstNonEmpty(choice.ID, active.DefaultProvider)
	choice.Label = firstNonEmpty(choice.Label, choice.ID)
	choice.Type = firstNonEmpty(choice.Type, active.DefaultProvider)
	choice.Provider = firstNonEmpty(choice.Provider, choice.Type, active.DefaultProvider)
	choice.Model = firstNonEmpty(active.Model, choice.Model)
	choice.BaseURL = firstNonEmpty(active.BaseURL, choice.BaseURL)
	choice.OpenAIAPI = firstNonEmpty(active.OpenAIAPI, choice.OpenAIAPI)
	choice.ToolCallParser = firstNonEmpty(active.ToolCallParser, choice.ToolCallParser)
	choice.Auth = firstNonEmpty(active.Auth, choice.Auth)
	choice.ConversationDisplay = firstNonEmpty(active.ConversationDisplay, choice.ConversationDisplay)
	choice.Enabled = true
	choice.Available = true
	choice.Active = true
	return choice
}

// Server.currentProviderResult implements the current provider result operation for the Server
// receiver.
func (s *Server) currentProviderResult(choices []ProviderChoice) ProviderSwitchResult {
	provider := strings.TrimSpace(s.cfg.Provider)
	model := strings.TrimSpace(s.cfg.Model)
	id := provider
	for _, choice := range choices {
		if choice.Active && choice.Enabled {
			return providerSwitchResultFromChoice(choice, id, provider, model)
		}
	}
	if provider != "" {
		for _, choice := range choices {
			if !choice.Enabled {
				continue
			}
			normalizedProvider := strings.ToLower(provider)
			if strings.ToLower(strings.TrimSpace(choice.ID)) == normalizedProvider ||
				strings.ToLower(strings.TrimSpace(choice.Label)) == normalizedProvider ||
				strings.ToLower(strings.TrimSpace(choice.Provider)) == normalizedProvider {
				return providerSwitchResultFromChoice(choice, id, provider, model)
			}
		}
	}
	for _, choice := range choices {
		if choice.Enabled && choice.Available {
			return providerSwitchResultFromChoice(choice, id, provider, model)
		}
	}
	return ProviderSwitchResult{
		ID:       id,
		Label:    provider,
		Provider: provider,
		Model:    model,
	}
}

func providerSwitchResultFromChoice(choice ProviderChoice, fallbackID, fallbackProvider, fallbackModel string) ProviderSwitchResult {
	id := firstNonEmpty(choice.ID, fallbackID)
	provider := firstNonEmpty(choice.Provider, fallbackProvider)
	model := firstNonEmpty(choice.Model, fallbackModel)
	return ProviderSwitchResult{
		ID:                  id,
		Label:               firstNonEmpty(choice.Label, id),
		Type:                choice.Type,
		Provider:            provider,
		Model:               model,
		BaseURL:             choice.BaseURL,
		OpenAIAPI:           choice.OpenAIAPI,
		ToolCallParser:      choice.ToolCallParser,
		Auth:                choice.Auth,
		Local:               choice.Local,
		ConversationDisplay: choice.ConversationDisplay,
	}
}

// Server.applyProviderResult implements the apply provider result operation for the Server receiver.
func (s *Server) applyProviderResult(result ProviderSwitchResult) {
	if model := strings.TrimSpace(result.Model); model != "" {
		s.cfg.Model = model
	}
	if provider := strings.TrimSpace(firstNonEmpty(result.Provider, result.ID, result.Label)); provider != "" {
		s.cfg.Provider = provider
	}
	s.cfg.ProviderHealth = ""
	s.cfg.ProviderError = ""
	if result.ContextMax > 0 {
		s.cfg.ContextMax = result.ContextMax
	}
}
