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
	APIKeyEnv      string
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
	APIKeyEnv              string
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

func EffectiveContextWindow(contextWindow, compactContextWindow uint32) uint32 {
	if compactContextWindow > 0 {
		return compactContextWindow
	}
	return contextWindow
}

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
	copyFeature.APIKeyEnv = strings.TrimSpace(decision.APIKeyEnv)
	copyFeature.OpenAIAPI = strings.TrimSpace(decision.OpenAIAPI)
	copyFeature.Auth = strings.TrimSpace(decision.Auth)
	copyFeature.OAuthProvider = strings.TrimSpace(decision.OAuthProvider)
	copyFeature.OAuthTokenEnv = strings.TrimSpace(decision.OAuthTokenEnv)
	copyFeature.OAuthTokenPath = strings.TrimSpace(decision.OAuthTokenPath)
	copyCfg.FeatureConfig = copyFeature
	return &copyCfg
}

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

func normalizeCapabilityNames(names []string) []api.ModelCapability {
	caps := make([]api.ModelCapability, 0, len(names))
	for _, name := range names {
		if cap, ok := api.ParseModelCapability(name); ok {
			caps = append(caps, cap)
		}
	}
	return sortedModelCapabilities(caps)
}

func stringList(values []api.ModelCapability) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, string(value))
	}
	sort.Strings(out)
	return out
}

func reasonCapabilities(values []api.ModelCapability) string {
	names := stringList(values)
	if len(names) == 0 {
		return "no extra capabilities"
	}
	return strings.Join(names, "+")
}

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
	case "codex", "chatgpt", "openai-codex":
		return config.ProviderOpenAI, "codex", true
	case "xai", "grok":
		return config.ProviderXAI, "xai", true
	case "dashscope":
		return config.ProviderDashScope, "dashscope", true
	default:
		return config.ProviderOpenAI, normalized, false
	}
}

func defaultProviderString(cfg *config.RuntimeConfig) string {
	if cfg != nil && cfg.FeatureConfig.DefaultProvider != nil && strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider) != "" {
		return strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider)
	}
	return config.ProviderAnthropic.String()
}

func defaultModelString(cfg *config.RuntimeConfig) string {
	if cfg != nil && cfg.FeatureConfig.Model != nil && strings.TrimSpace(*cfg.FeatureConfig.Model) != "" {
		return strings.TrimSpace(*cfg.FeatureConfig.Model)
	}
	return ""
}

func defaultBaseURLString(cfg *config.RuntimeConfig) string {
	if cfg != nil && cfg.FeatureConfig.BaseURL != nil {
		return strings.TrimSpace(*cfg.FeatureConfig.BaseURL)
	}
	return ""
}

func modelLimitDefaults(model string) (uint32, uint32) {
	if limit := api.GetModelTokenLimit(model); limit != nil {
		return limit.ContextWindowTokens, limit.MaxOutputTokens
	}
	return 0, api.MaxTokensForModel(model)
}

func describeRoute(decision RouteDecision) string {
	required := reasonCapabilities(decision.RequiredCapabilities)
	fallbacks := "none"
	if len(decision.FallbackChain) > 0 {
		fallbacks = strings.Join(decision.FallbackChain, ", ")
	}
	return fmt.Sprintf("Selected %s for %s: supports %s. Fallbacks: %s.", decision.ModelEntryID, decision.Responsibility, required, fallbacks)
}
