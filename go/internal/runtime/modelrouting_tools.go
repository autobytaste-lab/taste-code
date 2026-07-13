// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/modelrouting"
)

// handleModelRegistryStatusBuiltin implements the handle model registry status builtin operation.
func handleModelRegistryStatusBuiltin(input string) (string, error) {
	var params struct {
		Cwd             string `json:"cwd,omitempty"`
		CheckHealth     bool   `json:"check_health,omitempty"`
		HealthTimeoutMS int    `json:"health_timeout_ms,omitempty"`
	}
	if err := decodeLooseJSON(input, &params); err != nil {
		return "", fmt.Errorf("invalid model_registry_status input: %w", err)
	}
	cfg, cwd, err := loadRoutingConfig(params.Cwd)
	if err != nil {
		return "", err
	}
	reg, diagnostics := modelrouting.LoadRegistry(cfg)
	providerIDs := make([]string, 0, len(reg.Providers))
	for id := range reg.Providers {
		providerIDs = append(providerIDs, id)
	}
	sort.Strings(providerIDs)
	providers := make([]map[string]interface{}, 0, len(providerIDs))
	providerModels := firstModelByProvider(reg.Models)
	for _, id := range providerIDs {
		provider := reg.Providers[id]
		entry := map[string]interface{}{
			"id":              provider.ID,
			"type":            provider.Type,
			"provider":        provider.Provider.String(),
			"base_url":        provider.BaseURL,
			"api":             provider.OpenAIAPI,
			"auth":            provider.Auth,
			"oauth_provider":  provider.OAuthProvider,
			"oauth_token_env": provider.OAuthTokenEnv,
			"enabled":         provider.Enabled,
			"priority":        provider.Priority,
			"local":           provider.Local,
		}
		if params.CheckHealth {
			entry["health"] = cachedModelProviderHealth(cfg, provider, providerModels[provider.ID], params.HealthTimeoutMS, reg.Policy.HealthCacheTTLSeconds)
		}
		providers = append(providers, entry)
	}
	modelIDs := make([]string, 0, len(reg.Models))
	for id := range reg.Models {
		modelIDs = append(modelIDs, id)
	}
	sort.Strings(modelIDs)
	models := make([]map[string]interface{}, 0, len(modelIDs))
	for _, id := range modelIDs {
		model := reg.Models[id]
		models = append(models, map[string]interface{}{
			"id":                model.ID,
			"provider_id":       model.ProviderID,
			"model":             model.Model,
			"capabilities":      capabilityStrings(model.Capabilities),
			"responsibilities":  responsibilityStrings(model.Responsibilities),
			"quality":           model.Quality,
			"speed":             model.Speed,
			"cost":              model.Cost,
			"context_window":    model.ContextWindow,
			"max_output_tokens": model.MaxOutputTokens,
			"enabled":           model.Enabled,
			"source":            model.Source,
		})
	}
	return toJSON(map[string]interface{}{
		"cwd":               cwd,
		"enabled":           reg.Policy.Enabled,
		"default_id":        reg.DefaultID,
		"policy":            routingPolicyOutput(reg.Policy),
		"provider_managers": providerManagersOutput(cfg, reg),
		"providers":         providers,
		"models":            models,
		"diagnostics":       diagnosticsOutput(diagnostics),
	})
}

// handleModelRoutePreviewBuiltin implements the handle model route preview builtin operation.
func handleModelRoutePreviewBuiltin(input string) (string, error) {
	var params struct {
		Cwd                   string   `json:"cwd,omitempty"`
		Responsibility        string   `json:"responsibility,omitempty"`
		SubagentType          string   `json:"subagent_type,omitempty"`
		LaneName              string   `json:"lane_name,omitempty"`
		Description           string   `json:"description,omitempty"`
		Prompt                string   `json:"prompt,omitempty"`
		Complexity            string   `json:"complexity,omitempty"`
		Privacy               string   `json:"privacy,omitempty"`
		ToolUsing             *bool    `json:"tool_using,omitempty"`
		HasImageInput         bool     `json:"has_image_input,omitempty"`
		OutputKind            string   `json:"output_kind,omitempty"`
		RequiredCapabilities  []string `json:"required_capabilities,omitempty"`
		PreferredCapabilities []string `json:"preferred_capabilities,omitempty"`
		Model                 string   `json:"model,omitempty"`
		Provider              string   `json:"provider,omitempty"`
		BaseURL               string   `json:"base_url,omitempty"`
		BaseURLCamel          string   `json:"baseURL,omitempty"`
	}
	if err := decodeLooseJSON(input, &params); err != nil {
		return "", fmt.Errorf("invalid model_route_preview input: %w", err)
	}
	if strings.TrimSpace(params.BaseURL) == "" {
		params.BaseURL = params.BaseURLCamel
	}
	cfg, cwd, err := loadRoutingConfig(params.Cwd)
	if err != nil {
		return "", err
	}
	toolUsing := false
	if params.ToolUsing != nil {
		toolUsing = *params.ToolUsing
	}
	decision, err := modelrouting.Resolve(cfg, modelrouting.RouteRequest{
		Responsibility: modelrouting.NormalizeResponsibility(params.Responsibility),
		SubagentType:   params.SubagentType,
		LaneName:       params.LaneName,
		Description:    params.Description,
		Prompt:         params.Prompt,
		Complexity:     params.Complexity,
		Privacy:        modelrouting.NormalizePrivacyHint(params.Privacy),
		ToolUsing:      toolUsing,
		HasImageInput:  params.HasImageInput,
		OutputKind:     params.OutputKind,
		Required:       parseRouteCapabilities(params.RequiredCapabilities),
		Preferred:      parseRouteCapabilities(params.PreferredCapabilities),
		Explicit: modelrouting.ExplicitModelOverride{
			Provider: params.Provider,
			Model:    params.Model,
			BaseURL:  params.BaseURL,
		},
	})
	if err != nil {
		return "", err
	}
	return toJSON(map[string]interface{}{
		"cwd":      cwd,
		"decision": routeDecisionOutput(decision),
	})
}

// loadRoutingConfig implements the load routing config operation.
func loadRoutingConfig(cwd string) (*config.RuntimeConfig, string, error) {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return nil, "", fmt.Errorf("get cwd: %w", err)
		}
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		return nil, "", fmt.Errorf("load config: %w", err)
	}
	return cfg, cwd, nil
}

// routeDecisionOutput implements the route decision output operation.
func routeDecisionOutput(decision modelrouting.RouteDecision) map[string]interface{} {
	return map[string]interface{}{
		"model_entry_id":         decision.ModelEntryID,
		"provider_id":            decision.ProviderID,
		"provider":               decision.Provider,
		"model":                  decision.Model,
		"base_url":               decision.BaseURL,
		"api":                    decision.OpenAIAPI,
		"auth":                   decision.Auth,
		"oauth_provider":         decision.OAuthProvider,
		"oauth_token_env":        decision.OAuthTokenEnv,
		"responsibility":         string(decision.Responsibility),
		"privacy":                string(decision.Privacy),
		"required_capabilities":  capabilityStrings(decision.RequiredCapabilities),
		"preferred_capabilities": capabilityStrings(decision.PreferredCapabilities),
		"capabilities":           capabilityStrings(decision.Capabilities),
		"context_window":         decision.ContextWindow,
		"max_output_tokens":      decision.MaxOutputTokens,
		"fallback_chain":         append([]string(nil), decision.FallbackChain...),
		"selected_by":            decision.SelectedBy,
		"selection_reason":       decision.SelectionReason,
		"warnings":               append([]string(nil), decision.Warnings...),
	}
}

// routingPolicyOutput implements the routing policy output operation.
func routingPolicyOutput(policy modelrouting.RoutingPolicy) map[string]interface{} {
	responsibilities := map[string][]string{}
	for responsibility, models := range policy.Responsibilities {
		responsibilities[string(responsibility)] = append([]string(nil), models...)
	}
	return map[string]interface{}{
		"enabled":                  policy.Enabled,
		"default_profile":          policy.DefaultProfile,
		"local_first":              policy.LocalFirst,
		"fallback_policy":          policy.FallbackPolicy,
		"max_fallbacks":            policy.MaxFallbacks,
		"health_cache_ttl_seconds": policy.HealthCacheTTLSeconds,
		"responsibilities":         responsibilities,
	}
}

// providerManagersOutput implements the provider managers output operation.
func providerManagersOutput(cfg *config.RuntimeConfig, reg modelrouting.Registry) map[string]interface{} {
	main := mainProviderManagerOutput(cfg, reg)
	sub := subAgentProviderManagerOutput(cfg, reg)
	return map[string]interface{}{
		"main_agent": main,
		"sub_agents": sub,
	}
}

// mainProviderManagerOutput implements the main provider manager output operation.
func mainProviderManagerOutput(cfg *config.RuntimeConfig, reg modelrouting.Registry) map[string]interface{} {
	provider := ""
	model := ""
	baseURL := ""
	if cfg != nil {
		provider = stringPtrTrim(cfg.FeatureConfig.DefaultProvider)
		model = stringPtrTrim(cfg.FeatureConfig.Model)
		baseURL = stringPtrTrim(cfg.FeatureConfig.BaseURL)
	}
	defaultID := strings.TrimSpace(reg.DefaultID)
	if defaultID == "" {
		defaultID = "default"
	}
	modelEntryID := ""
	selectedBy := "configured_default"
	if entry, ok := reg.Models[defaultID]; ok {
		modelEntryID = entry.ID
		if model == "" {
			model = entry.Model
		}
		if provider == "" {
			if endpoint, ok := reg.Providers[entry.ProviderID]; ok {
				provider = modelrouting.ProviderConfigName(endpoint)
			}
		}
		if baseURL == "" {
			if endpoint, ok := reg.Providers[entry.ProviderID]; ok {
				baseURL = endpoint.BaseURL
			}
		}
	} else if _, ok := reg.Providers["default"]; ok {
		modelEntryID = defaultID
	}
	if provider == "" {
		if endpoint, ok := reg.Providers["default"]; ok {
			provider = modelrouting.ProviderConfigName(endpoint)
			if baseURL == "" {
				baseURL = endpoint.BaseURL
			}
		}
	}
	return map[string]interface{}{
		"scope":           "main_agent",
		"provider":        provider,
		"model":           model,
		"base_url":        baseURL,
		"model_entry_id":  modelEntryID,
		"selected_by":     selectedBy,
		"routing_enabled": false,
		"source":          "runtime_config",
	}
}

// subAgentProviderManagerOutput implements the sub agent provider manager output operation.
func subAgentProviderManagerOutput(cfg *config.RuntimeConfig, reg modelrouting.Registry) map[string]interface{} {
	policy := reg.Policy
	defaultsProvider := ""
	defaultsModel := ""
	defaultsBaseURL := ""
	if cfg != nil {
		defaultsProvider = stringPtrTrim(cfg.FeatureConfig.DefaultProvider)
		defaultsModel = stringPtrTrim(cfg.FeatureConfig.Model)
		defaultsBaseURL = stringPtrTrim(cfg.FeatureConfig.BaseURL)
	}
	return map[string]interface{}{
		"scope":                 "sub_agents",
		"routing_enabled":       policy.Enabled,
		"selected_by":           subAgentProviderManagerSelectedBy(policy),
		"default_provider":      defaultsProvider,
		"default_model":         defaultsModel,
		"default_base_url":      defaultsBaseURL,
		"responsibility_routes": responsibilityRoutesOutput(policy, reg),
		"fallback_policy":       policy.FallbackPolicy,
		"max_fallbacks":         policy.MaxFallbacks,
		"source":                "agentModelRouting",
	}
}

// subAgentProviderManagerSelectedBy implements the sub agent provider manager selected by operation.
func subAgentProviderManagerSelectedBy(policy modelrouting.RoutingPolicy) string {
	if policy.Enabled {
		return "model_router"
	}
	return "configured_default"
}

// responsibilityRoutesOutput implements the responsibility routes output operation.
func responsibilityRoutesOutput(policy modelrouting.RoutingPolicy, reg modelrouting.Registry) map[string][]map[string]interface{} {
	routes := map[string][]map[string]interface{}{}
	responsibilities := make([]string, 0, len(policy.Responsibilities))
	for responsibility := range policy.Responsibilities {
		responsibilities = append(responsibilities, string(responsibility))
	}
	sort.Strings(responsibilities)
	for _, responsibility := range responsibilities {
		modelIDs := policy.Responsibilities[modelrouting.AgentResponsibility(responsibility)]
		for _, modelID := range modelIDs {
			modelID = strings.TrimSpace(modelID)
			if modelID == "" {
				continue
			}
			route := map[string]interface{}{
				"model_entry_id": modelID,
			}
			if entry, ok := reg.Models[modelID]; ok {
				route["model"] = entry.Model
				route["provider_id"] = entry.ProviderID
				if provider, ok := reg.Providers[entry.ProviderID]; ok {
					route["provider"] = modelrouting.ProviderConfigName(provider)
					route["base_url"] = provider.BaseURL
					route["local"] = provider.Local
					route["enabled"] = entry.Enabled && provider.Enabled
				}
			}
			routes[responsibility] = append(routes[responsibility], route)
		}
	}
	return routes
}

// diagnosticsOutput implements the diagnostics output operation.
func diagnosticsOutput(diagnostics modelrouting.Diagnostics) []map[string]string {
	if len(diagnostics) == 0 {
		return nil
	}
	out := make([]map[string]string, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		out = append(out, map[string]string{
			"kind":    diagnostic.Kind,
			"field":   diagnostic.Field,
			"message": diagnostic.Message,
		})
	}
	return out
}

// responsibilityStrings implements the responsibility strings operation.
func responsibilityStrings(values []modelrouting.AgentResponsibility) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			out = append(out, string(value))
		}
	}
	sort.Strings(out)
	return out
}

// decodeLooseJSON implements the decode loose json operation.
func decodeLooseJSON(input string, target interface{}) error {
	input = strings.TrimSpace(input)
	if input == "" {
		input = "{}"
	}
	return json.Unmarshal([]byte(input), target)
}
