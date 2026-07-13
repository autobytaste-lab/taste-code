// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package modelrouting

import (
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// LoadRegistry loads data for registry.
func LoadRegistry(cfg *config.RuntimeConfig) (Registry, Diagnostics) {
	reg := Registry{
		Providers: map[string]ProviderEndpoint{},
		Models:    map[string]ModelEntry{},
		DefaultID: "default",
	}
	if cfg == nil {
		cfg = &config.RuntimeConfig{}
	}
	reg.Policy = routingPolicyFromConfig(cfg.FeatureConfig.AgentModelRouting)
	var diagnostics Diagnostics

	defaultProviderName := defaultProviderString(cfg)
	defaultProvider, defaultProviderType, ok := providerTypeToConfigProvider(defaultProviderName)
	if !ok {
		diagnostics = append(diagnostics, Diagnostic{Kind: "warning", Field: "defaultProvider", Message: "unknown default provider; using openai-compatible routing semantics"})
		defaultProvider = config.ProviderOpenAI
		defaultProviderType = defaultProviderName
	}
	reg.Providers["default"] = ProviderEndpoint{
		ID:             "default",
		Type:           defaultProviderType,
		Provider:       defaultProvider,
		BaseURL:        defaultBaseURLString(cfg),
		OpenAIAPI:      strings.TrimSpace(cfg.FeatureConfig.OpenAIAPI),
		Auth:           strings.TrimSpace(cfg.FeatureConfig.Auth),
		OAuthProvider:  strings.TrimSpace(cfg.FeatureConfig.OAuthProvider),
		OAuthTokenEnv:  strings.TrimSpace(cfg.FeatureConfig.OAuthTokenEnv),
		OAuthTokenPath: strings.TrimSpace(cfg.FeatureConfig.OAuthTokenPath),
		Enabled:        true,
		Priority:       50,
	}

	for id, providerCfg := range cfg.FeatureConfig.Providers {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		provider, typ, ok := providerTypeToConfigProvider(providerCfg.Type)
		if !ok {
			diagnostics = append(diagnostics, Diagnostic{Kind: "error", Field: "providers." + id + ".type", Message: "unsupported provider type " + providerCfg.Type})
			continue
		}
		enabled := true
		if providerCfg.Enabled != nil {
			enabled = *providerCfg.Enabled
		}
		priority := providerCfg.Priority
		if priority == 0 {
			priority = 50
		}
		reg.Providers[id] = ProviderEndpoint{
			ID:             id,
			Type:           typ,
			Provider:       provider,
			BaseURL:        providerCfg.BaseURL,
			OpenAIAPI:      providerCfg.OpenAIAPI,
			Auth:           providerCfg.Auth,
			OAuthProvider:  providerCfg.OAuthProvider,
			OAuthTokenEnv:  providerCfg.OAuthTokenEnv,
			OAuthTokenPath: providerCfg.OAuthTokenPath,
			Enabled:        enabled,
			Priority:       priority,
			Local:          providerCfg.Local,
		}
	}

	defaultModel := defaultModelString(cfg)
	if defaultModel != "" {
		reg.Models["default"] = buildModelEntry("default", "default", defaultModel, config.ModelRegistryEntryConfig{}, "implicit-default", cfg)
	}
	for id, modelCfg := range cfg.FeatureConfig.Models {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		providerID := strings.TrimSpace(modelCfg.Provider)
		if providerID == "" {
			providerID = "default"
		}
		if _, ok := reg.Providers[providerID]; !ok {
			diagnostics = append(diagnostics, Diagnostic{Kind: "error", Field: "models." + id + ".provider", Message: "model references unknown provider " + providerID})
			continue
		}
		model := strings.TrimSpace(modelCfg.Model)
		if model == "" {
			diagnostics = append(diagnostics, Diagnostic{Kind: "error", Field: "models." + id + ".model", Message: "model entry is missing model name"})
			continue
		}
		reg.Models[id] = buildModelEntry(id, providerID, model, modelCfg, "config", cfg)
	}

	if defaultProfile := strings.TrimSpace(cfg.FeatureConfig.AgentModelRouting.DefaultProfile); defaultProfile != "" {
		if _, ok := reg.Models[defaultProfile]; ok {
			reg.DefaultID = defaultProfile
		} else if _, ok := reg.Providers[defaultProfile]; !ok {
			diagnostics = append(diagnostics, Diagnostic{Kind: "warning", Field: "agentModelRouting.defaultProfile", Message: "default profile references unknown model " + defaultProfile})
		}
	}

	if len(reg.Models) == 0 {
		diagnostics = append(diagnostics, Diagnostic{Kind: "warning", Field: "model", Message: "no model configured; routing has no candidates"})
	}
	return reg, diagnostics
}

// routingPolicyFromConfig implements the routing policy from config operation.
func routingPolicyFromConfig(cfg config.AgentModelRoutingConfig) RoutingPolicy {
	policy := RoutingPolicy{
		Enabled:               cfg.Enabled,
		DefaultProfile:        strings.TrimSpace(cfg.DefaultProfile),
		LocalFirst:            cfg.LocalFirst,
		FallbackPolicy:        strings.TrimSpace(cfg.FallbackPolicy),
		MaxFallbacks:          cfg.MaxFallbacks,
		HealthCacheTTLSeconds: cfg.HealthCacheTTLSeconds,
		Responsibilities:      map[AgentResponsibility][]string{},
	}
	if policy.FallbackPolicy == "" {
		policy.FallbackPolicy = "same_responsibility_then_default"
	}
	if policy.MaxFallbacks < 0 {
		policy.MaxFallbacks = 0
	}
	for rawResponsibility, models := range cfg.Responsibilities {
		responsibility := NormalizeResponsibility(rawResponsibility)
		if responsibility == "" {
			continue
		}
		for _, modelID := range models {
			modelID = strings.TrimSpace(modelID)
			if modelID != "" {
				policy.Responsibilities[responsibility] = append(policy.Responsibilities[responsibility], modelID)
			}
		}
	}
	if len(policy.Responsibilities) == 0 {
		policy.Responsibilities = nil
	}
	return policy
}

// buildModelEntry implements the build model entry operation.
func buildModelEntry(id, providerID, model string, cfg config.ModelRegistryEntryConfig, source string, runtimeCfg *config.RuntimeConfig) ModelEntry {
	contextWindow, maxOutputTokens := modelLimitDefaults(model)
	if cfg.ContextWindow > 0 {
		contextWindow = cfg.ContextWindow
	} else if contextWindow == 0 {
		contextWindow = 262000
	}
	if cfg.MaxOutputTokens > 0 {
		maxOutputTokens = cfg.MaxOutputTokens
	}
	compactContextWindow := cfg.CompactContextWindow
	if compactContextWindow == 0 && contextWindow == 262000 {
		compactContextWindow = 256000
	}
	effectiveContextWindow := EffectiveContextWindow(contextWindow, compactContextWindow)
	enabled := true
	if cfg.Enabled != nil {
		enabled = *cfg.Enabled
	}
	capabilities := inferredCapabilities(model, runtimeCfg)
	capabilities = append(capabilities, normalizeCapabilityNames(cfg.Capabilities)...)
	responsibilities := make([]AgentResponsibility, 0, len(cfg.Responsibilities))
	for _, value := range cfg.Responsibilities {
		if responsibility := NormalizeResponsibility(value); responsibility != "" {
			responsibilities = append(responsibilities, responsibility)
		}
	}
	sort.Slice(responsibilities, func(i, j int) bool { return responsibilities[i] < responsibilities[j] })
	quality, speed, cost := defaultScoresForModel(model)
	return ModelEntry{
		ID:                     id,
		ProviderID:             providerID,
		Model:                  model,
		Capabilities:           sortedModelCapabilities(capabilities),
		Responsibilities:       responsibilities,
		Quality:                clampScore(cfg.Quality, quality),
		Speed:                  clampScore(cfg.Speed, speed),
		Cost:                   clampScore(cfg.Cost, cost),
		ContextWindow:          contextWindow,
		CompactContextWindow:   compactContextWindow,
		EffectiveContextWindow: effectiveContextWindow,
		MaxOutputTokens:        maxOutputTokens,
		Enabled:                enabled,
		Source:                 source,
	}
}

// inferredCapabilities implements the inferred capabilities operation.
func inferredCapabilities(model string, cfg *config.RuntimeConfig) []api.ModelCapability {
	caps := api.CapabilitiesForModel(model).Capabilities
	if cfg == nil || len(cfg.FeatureConfig.ModelCapabilities) == 0 {
		return append([]api.ModelCapability(nil), caps...)
	}
	if override, ok := lookupCapabilityOverride(cfg.FeatureConfig.ModelCapabilities, model); ok {
		caps = append(caps, normalizeCapabilityNames(override.Capabilities)...)
	}
	return caps
}

// lookupCapabilityOverride implements the lookup capability override operation.
func lookupCapabilityOverride(overrides map[string]config.ModelCapabilityOverride, model string) (config.ModelCapabilityOverride, bool) {
	keys := []string{model, api.ResolveModelAlias(model), api.StripRoutingPrefix(api.ResolveModelAlias(model))}
	for _, key := range keys {
		for configured, override := range overrides {
			if strings.EqualFold(strings.TrimSpace(configured), strings.TrimSpace(key)) {
				return override, true
			}
		}
	}
	return config.ModelCapabilityOverride{}, false
}

// defaultScoresForModel implements the default scores for model operation.
func defaultScoresForModel(model string) (quality, speed, cost int) {
	lower := strings.ToLower(model)
	switch {
	case strings.Contains(lower, "opus"):
		return 10, 4, 9
	case strings.Contains(lower, "sonnet"):
		return 8, 6, 6
	case strings.Contains(lower, "haiku"), strings.Contains(lower, "mini"):
		return 6, 9, 3
	case strings.Contains(lower, "qwopus"), strings.Contains(lower, "qwen"), strings.Contains(lower, "kimi"), strings.Contains(lower, "deepseek"):
		return 8, 6, 2
	default:
		return 6, 5, 5
	}
}
