package webui

import (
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
	workspaceRoot := s.requestWorkspaceRoot(r)
	settings, err := loadProviderModelSettings(workspaceRoot)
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
	workspaceRoot := s.requestWorkspaceRoot(r)
	settings, err := readWorkspaceSettingsMap(workspaceRoot)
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
	if err := writeWorkspaceSettingsMap(workspaceRoot, settings); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, req)
}

// Server.handleProviderModelProfileDelete implements the handle provider model profile delete
// operation for the Server receiver.
func (s *Server) handleProviderModelProfileDelete(w http.ResponseWriter, r *http.Request, id string) {
	workspaceRoot := s.requestWorkspaceRoot(r)
	settings, err := readWorkspaceSettingsMap(workspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	models, _ := settings["models"].(map[string]interface{})
	if models != nil {
		delete(models, id)
	}
	if err := writeWorkspaceSettingsMap(workspaceRoot, settings); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

// loadProviderModelSettings implements the load provider model settings operation.
func loadProviderModelSettings(workspaceRoot string) (map[string]interface{}, error) {
	settings, err := readWorkspaceSettingsMap(workspaceRoot)
	if err != nil {
		return nil, err
	}
	models, _ := settings["models"].(map[string]interface{})
	if models == nil {
		models = map[string]interface{}{}
	}
	return models, nil
}

// readWorkspaceSettingsMap implements the read workspace settings map operation.
func readWorkspaceSettingsMap(workspaceRoot string) (map[string]interface{}, error) {
	configDir := filepath.Join(workspaceRoot, ".tastecode")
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

// writeWorkspaceSettingsMap implements the write workspace settings map operation.
func writeWorkspaceSettingsMap(workspaceRoot string, settings map[string]interface{}) error {
	configDir := filepath.Join(workspaceRoot, ".tastecode")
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
	if s.cfg.ProviderModels == nil {
		writeJSON(w, http.StatusOK, providerModelsResponse{Models: []string{}, Error: "provider model listing is not configured"})
		return
	}
	models, err := s.cfg.ProviderModels(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, providerModelsResponse{Models: []string{}, Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, providerModelsResponse{Models: uniqueSortedStrings(models)})
}

// Server.handleProviderModelsForConfig implements the handle provider models for config
// operation for the Server receiver.
func (s *Server) handleProviderModelsForConfig(w http.ResponseWriter, r *http.Request) {
	var req providerModelsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, providerModelsResponse{Models: []string{}, Error: fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	req.Type = strings.TrimSpace(req.Type)
	req.BaseURL = strings.TrimSpace(req.BaseURL)
	req.Auth = strings.TrimSpace(req.Auth)
	req.APIKeyEnv = strings.TrimSpace(req.APIKeyEnv)
	req.OpenAIAPI = strings.TrimSpace(req.OpenAIAPI)
	req.OAuthProvider = strings.TrimSpace(req.OAuthProvider)
	req.OAuthTokenEnv = strings.TrimSpace(req.OAuthTokenEnv)
	req.OAuthTokenPath = strings.TrimSpace(req.OAuthTokenPath)
	req.Model = strings.TrimSpace(req.Model)
	if req.BaseURL == "" {
		writeJSON(w, http.StatusBadRequest, providerModelsResponse{Models: []string{}, Error: "provider baseUrl is required"})
		return
	}
	if req.Type == "" {
		req.Type = "openai-compatible"
	}
	endpoint := config.ProviderEndpointConfig{
		Type:           req.Type,
		BaseURL:        req.BaseURL,
		Auth:           req.Auth,
		APIKeyEnv:      req.APIKeyEnv,
		OpenAIAPI:      req.OpenAIAPI,
		OAuthProvider:  req.OAuthProvider,
		OAuthTokenEnv:  req.OAuthTokenEnv,
		OAuthTokenPath: req.OAuthTokenPath,
	}
	timeoutMS := s.cfg.RuntimeConfig.FeatureConfig.HTTPClient.TimeoutMS
	if timeoutMS <= 0 {
		timeoutMS = 8000
	}
	models, err := apipkg.FetchProviderModelsForEndpoint(
		r.Context(),
		endpoint,
		time.Duration(timeoutMS)*time.Millisecond,
	)
	if err != nil {
		writeJSON(w, http.StatusOK, providerModelsResponse{Models: []string{}, Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, providerModelsResponse{Models: uniqueSortedStrings(models)})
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
			Auth:                active.Auth,
			Local:               active.Local,
			ConversationDisplay: active.ConversationDisplay,
			Available:           true,
			Active:              true,
		})
	}
	return providersResponse{
		Providers: choices,
		Active:    active,
	}
}

// Server.currentProviderResult implements the current provider result operation for the Server
// receiver.
func (s *Server) currentProviderResult(choices []ProviderChoice) ProviderSwitchResult {
	provider := strings.TrimSpace(s.cfg.Provider)
	model := strings.TrimSpace(s.cfg.Model)
	id := provider
	for _, choice := range choices {
		if choice.Active {
			id = firstNonEmpty(choice.ID, id)
			provider = firstNonEmpty(choice.Provider, provider)
			model = firstNonEmpty(choice.Model, model)
			return ProviderSwitchResult{
				ID:                  id,
				Label:               firstNonEmpty(choice.Label, id),
				Provider:            provider,
				Model:               model,
				BaseURL:             choice.BaseURL,
				OpenAIAPI:           choice.OpenAIAPI,
				Auth:                choice.Auth,
				Local:               choice.Local,
				ConversationDisplay: choice.ConversationDisplay,
			}
		}
	}
	return ProviderSwitchResult{
		ID:       id,
		Label:    provider,
		Provider: provider,
		Model:    model,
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
	if result.ContextMax > 0 {
		s.cfg.ContextMax = result.ContextMax
	}
}
