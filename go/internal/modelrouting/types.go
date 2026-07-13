// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package modelrouting

import (
	"fmt"
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

type AgentResponsibility string
type PrivacyHint string

const (
	ResponsibilityResearch         AgentResponsibility = "research"
	ResponsibilityBusinessAnalysis AgentResponsibility = "business_analysis"
	ResponsibilityPlan             AgentResponsibility = "plan"
	ResponsibilityArchitecture     AgentResponsibility = "architecture"
	ResponsibilityImplement        AgentResponsibility = "implement"
	ResponsibilityQA               AgentResponsibility = "qa"
	ResponsibilityReview           AgentResponsibility = "review"
	ResponsibilityDebug            AgentResponsibility = "debug"
	ResponsibilitySummary          AgentResponsibility = "summary"
	ResponsibilityDocs             AgentResponsibility = "docs"
	ResponsibilityClassification   AgentResponsibility = "classification"
	ResponsibilityMultimodal       AgentResponsibility = "multimodal"

	PrivacyInferred       PrivacyHint = ""
	PrivacyLocalOnly      PrivacyHint = "local_only"
	PrivacyAllowCloud     PrivacyHint = "allow_cloud"
	PrivacyCloudPreferred PrivacyHint = "cloud_preferred"
)

type Diagnostic struct {
	Kind    string
	Field   string
	Message string
}

type Diagnostics []Diagnostic

// Diagnostics.HasErrors reports whether errors for the Diagnostics receiver.
func (d Diagnostics) HasErrors() bool {
	for _, item := range d {
		if item.Kind == "error" {
			return true
		}
	}
	return false
}

type ProviderEndpoint struct {
	ID             string
	Type           string
	Provider       config.Provider
	BaseURL        string
	OpenAIAPI      string
	Auth           string
	OAuthProvider  string
	OAuthTokenEnv  string
	OAuthTokenPath string
	Enabled        bool
	Priority       int
	Local          bool
}

type ModelEntry struct {
	ID                     string
	ProviderID             string
	Model                  string
	Capabilities           []api.ModelCapability
	Responsibilities       []AgentResponsibility
	Quality                int
	Speed                  int
	Cost                   int
	ContextWindow          uint32
	CompactContextWindow   uint32
	EffectiveContextWindow uint32
	MaxOutputTokens        uint32
	Enabled                bool
	Source                 string
}

type RoutingPolicy struct {
	Enabled               bool
	DefaultProfile        string
	LocalFirst            bool
	FallbackPolicy        string
	MaxFallbacks          int
	HealthCacheTTLSeconds int
	Responsibilities      map[AgentResponsibility][]string
}

type Registry struct {
	Providers map[string]ProviderEndpoint
	Models    map[string]ModelEntry
	DefaultID string
	Policy    RoutingPolicy
}

// ProviderConfigName implements the provider config name operation.
func ProviderConfigName(provider ProviderEndpoint) string {
	if id := strings.TrimSpace(provider.ID); id != "" && id != "default" {
		return id
	}
	if typ := strings.TrimSpace(provider.Type); typ != "" {
		return typ
	}
	return provider.Provider.String()
}

type ResponsibilityInput struct {
	Responsibility string
	SubagentType   string
	LaneName       string
	Description    string
	Prompt         string
	ToolUsing      bool
}

type ExplicitModelOverride struct {
	Provider string
	Model    string
	BaseURL  string
}

type RouteRequest struct {
	Responsibility AgentResponsibility
	SubagentType   string
	LaneName       string
	Description    string
	Prompt         string
	Complexity     string
	Privacy        PrivacyHint
	ToolUsing      bool
	HasImageInput  bool
	OutputKind     string
	Required       []api.ModelCapability
	Preferred      []api.ModelCapability
	Explicit       ExplicitModelOverride
}

type CapabilityPlan struct {
	Required  []api.ModelCapability
	Preferred []api.ModelCapability
}

type RouteDecision struct {
	ModelEntryID           string
	ProviderID             string
	Provider               string
	Model                  string
	BaseURL                string
	OpenAIAPI              string
	Auth                   string
	OAuthProvider          string
	OAuthTokenEnv          string
	OAuthTokenPath         string
	Responsibility         AgentResponsibility
	RequiredCapabilities   []api.ModelCapability
	PreferredCapabilities  []api.ModelCapability
	Capabilities           []api.ModelCapability
	ContextWindow          uint32
	CompactContextWindow   uint32
	EffectiveContextWindow uint32
	MaxOutputTokens        uint32
	Privacy                PrivacyHint
	FallbackChain          []string
	SelectionReason        string
	Warnings               []string
	SelectedBy             string
}

// EffectiveContextWindow implements the effective context window operation.
func EffectiveContextWindow(contextWindow, compactContextWindow uint32) uint32 {
	if compactContextWindow > 0 {
		return compactContextWindow
	}
	return contextWindow
}

// ApplyRouteToConfig implements the apply route to config operation.
func ApplyRouteToConfig(cfg *config.RuntimeConfig, decision RouteDecision) *config.RuntimeConfig {
	if cfg == nil {
		cfg = &config.RuntimeConfig{}
	}
	copyCfg := *cfg
	copyFeature := cfg.FeatureConfig
	provider := strings.TrimSpace(decision.Provider)
	model := strings.TrimSpace(decision.Model)
	baseURL := strings.TrimSpace(decision.BaseURL)
	if provider != "" {
		copyFeature.DefaultProvider = &provider
	}
	if model != "" {
		copyFeature.Model = &model
	}
	if baseURL != "" {
		copyFeature.BaseURL = &baseURL
	}
	copyFeature.OpenAIAPI = strings.TrimSpace(decision.OpenAIAPI)
	copyFeature.Auth = strings.TrimSpace(decision.Auth)
	copyFeature.OAuthProvider = strings.TrimSpace(decision.OAuthProvider)
	copyFeature.OAuthTokenEnv = strings.TrimSpace(decision.OAuthTokenEnv)
	copyFeature.OAuthTokenPath = strings.TrimSpace(decision.OAuthTokenPath)
	copyFeature.Models = applyRouteModelProfile(copyFeature.Models, decision)
	copyCfg.FeatureConfig = copyFeature
	return &copyCfg
}

// applyRouteModelProfile returns a copied model registry with the selected route's
// registry limits attached to the effective runtime model. This keeps api.NewClient
// from falling back to provider defaults (for example 64k) when routing selected a
// configured model entry whose provider model name differs from its registry key.
func applyRouteModelProfile(models map[string]config.ModelRegistryEntryConfig, decision RouteDecision) map[string]config.ModelRegistryEntryConfig {
	model := strings.TrimSpace(decision.Model)
	if model == "" || (decision.ContextWindow == 0 && decision.CompactContextWindow == 0 && decision.MaxOutputTokens == 0) {
		return models
	}
	copyModels := make(map[string]config.ModelRegistryEntryConfig, len(models)+1)
	for key, value := range models {
		copyModels[key] = value
	}
	entryKey := strings.TrimSpace(decision.ModelEntryID)
	entry, ok := copyModels[entryKey]
	if !ok {
		entryKey = model
		entry, ok = copyModels[entryKey]
	}
	if !ok {
		entry = config.ModelRegistryEntryConfig{Provider: strings.TrimSpace(decision.ProviderID)}
		entryKey = model
	}
	if strings.TrimSpace(entry.Provider) == "" {
		entry.Provider = strings.TrimSpace(decision.ProviderID)
	}
	entry.Model = model
	if decision.ContextWindow > 0 {
		entry.ContextWindow = decision.ContextWindow
	}
	if decision.CompactContextWindow > 0 {
		entry.CompactContextWindow = decision.CompactContextWindow
	}
	if decision.MaxOutputTokens > 0 {
		entry.MaxOutputTokens = decision.MaxOutputTokens
	}
	copyModels[entryKey] = entry
	if entryKey != model {
		aliasEntry := entry
		copyModels[model] = aliasEntry
	}
	return copyModels
}

// sortedModelCapabilities implements the sorted model capabilities operation.
func sortedModelCapabilities(values []api.ModelCapability) []api.ModelCapability {
	seen := map[api.ModelCapability]bool{}
	result := make([]api.ModelCapability, 0, len(values))
	for _, value := range values {
		if parsed, ok := api.ParseModelCapability(string(value)); ok {
			value = parsed
		}
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
		addImpliedCapabilities(&result, seen, value)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

// addImpliedCapabilities implements the add implied capabilities operation.
func addImpliedCapabilities(result *[]api.ModelCapability, seen map[api.ModelCapability]bool, value api.ModelCapability) {
	var implied []api.ModelCapability
	switch value {
	case api.CapabilityVision:
		implied = []api.ModelCapability{api.CapabilityImageInput, api.CapabilityImageToText}
	case api.CapabilityImageToText:
		implied = []api.ModelCapability{api.CapabilityVision, api.CapabilityImageInput}
	case api.CapabilityTextToImage:
		implied = []api.ModelCapability{api.CapabilityImageOutput}
	case api.CapabilityTextToVideo:
		implied = []api.ModelCapability{api.CapabilityVideoOutput}
	case api.CapabilityTextToAudio:
		implied = []api.ModelCapability{api.CapabilityAudioOutput}
	case api.CapabilityAudioToText:
		implied = []api.ModelCapability{api.CapabilityAudioInput}
	}
	for _, cap := range implied {
		if !seen[cap] {
			seen[cap] = true
			*result = append(*result, cap)
		}
	}
}

// hasCapability implements the has capability operation.
func hasCapability(caps []api.ModelCapability, want api.ModelCapability) bool {
	if parsed, ok := api.ParseModelCapability(string(want)); ok {
		want = parsed
	}
	for _, cap := range caps {
		if cap == want {
			return true
		}
	}
	return false
}

// normalizeCapabilityNames implements the normalize capability names operation.
func normalizeCapabilityNames(names []string) []api.ModelCapability {
	caps := make([]api.ModelCapability, 0, len(names))
	for _, name := range names {
		if cap, ok := api.ParseModelCapability(name); ok {
			caps = append(caps, cap)
		}
	}
	return sortedModelCapabilities(caps)
}

// stringList implements the string list operation.
func stringList(values []api.ModelCapability) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, string(value))
	}
	sort.Strings(out)
	return out
}

// reasonCapabilities implements the reason capabilities operation.
func reasonCapabilities(values []api.ModelCapability) string {
	names := stringList(values)
	if len(names) == 0 {
		return "no extra capabilities"
	}
	return strings.Join(names, "+")
}

// clampScore implements the clamp score operation.
func clampScore(value, fallback int) int {
	if value == 0 {
		value = fallback
	}
	if value < 1 {
		return 1
	}
	if value > 10 {
		return 10
	}
	return value
}

// providerTypeToConfigProvider implements the provider type to config provider operation.
func providerTypeToConfigProvider(value string) (config.Provider, string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	normalized = strings.ReplaceAll(normalized, "_", "-")
	switch normalized {
	case "anthropic", "claude":
		return config.ProviderAnthropic, "anthropic", true
	case "openai":
		return config.ProviderOpenAI, "openai", true
	case "openai-compatible", "openai-compatible-local", "local-openai":
		return config.ProviderOpenAI, "openai-compatible", true
	case "lmstudio", "lm-studio", "lm-studio-native":
		return config.ProviderOpenAI, "lmstudio", true
	case "vmlx", "mlx-studio", "mlxstudio":
		return config.ProviderOpenAI, "vmlx", true
	case "vllm":
		return config.ProviderOpenAI, "vllm", true
	case "vllm-goai", "goai-vllm":
		return config.ProviderOpenAI, "vllm-goai", true
	case "codex", "chatgpt", "openai-codex":
		return config.ProviderOpenAI, "codex", true
	case "xai", "grok":
		return config.ProviderXAI, "xai", true
	case "dashscope":
		return config.ProviderDashScope, "dashscope", true
	case "deepseek", "deep-seek":
		return config.ProviderDeepSeek, "deepseek", true
	case "zai", "z.ai", "z-ai", "bigmodel", "bigmodel.cn", "glm":
		return config.ProviderZAI, "zai", true
	default:
		return config.ProviderOpenAI, normalized, false
	}
}

// defaultProviderString implements the default provider string operation.
func defaultProviderString(cfg *config.RuntimeConfig) string {
	if cfg != nil && cfg.FeatureConfig.DefaultProvider != nil && strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider) != "" {
		return strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider)
	}
	return config.ProviderAnthropic.String()
}

// defaultModelString implements the default model string operation.
func defaultModelString(cfg *config.RuntimeConfig) string {
	if cfg != nil && cfg.FeatureConfig.Model != nil && strings.TrimSpace(*cfg.FeatureConfig.Model) != "" {
		return strings.TrimSpace(*cfg.FeatureConfig.Model)
	}
	return ""
}

// defaultBaseURLString implements the default base url string operation.
func defaultBaseURLString(cfg *config.RuntimeConfig) string {
	if cfg != nil && cfg.FeatureConfig.BaseURL != nil {
		return strings.TrimSpace(*cfg.FeatureConfig.BaseURL)
	}
	return ""
}

// modelLimitDefaults implements the model limit defaults operation.
func modelLimitDefaults(model string) (uint32, uint32) {
	if limit := api.GetModelTokenLimit(model); limit != nil {
		return limit.ContextWindowTokens, limit.MaxOutputTokens
	}
	return 0, api.MaxTokensForModel(model)
}

// describeRoute implements the describe route operation.
func describeRoute(decision RouteDecision) string {
	required := reasonCapabilities(decision.RequiredCapabilities)
	fallbacks := "none"
	if len(decision.FallbackChain) > 0 {
		fallbacks = strings.Join(decision.FallbackChain, ", ")
	}
	return fmt.Sprintf("Selected %s for %s: supports %s. Fallbacks: %s.", decision.ModelEntryID, decision.Responsibility, required, fallbacks)
}
