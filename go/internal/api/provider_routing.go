package api

import (
	"os"
	"strings"
)

// ProviderKind identifies the LLM provider backend.
type ProviderKind int

const (
	ProviderAnthropic ProviderKind = iota
	ProviderXAI
	ProviderOpenAI
)

func (p ProviderKind) String() string {
	switch p {
	case ProviderAnthropic:
		return "anthropic"
	case ProviderXAI:
		return "xai"
	case ProviderOpenAI:
		return "openai"
	default:
		return "unknown"
	}
}

// ProviderMetadata holds routing information for a model.
type ProviderMetadata struct {
	Provider        ProviderKind
	AuthEnv         string
	BaseURLEnv      string
	DefaultBaseURL  string
}

// ModelTokenLimit holds token limits for a specific model.
type ModelTokenLimit struct {
	MaxOutputTokens    uint32
	ContextWindowTokens uint32
}

// modelAliasRegistry maps short aliases to canonical model names per provider.
var modelAliasRegistry = map[string]struct {
	canonical string
	provider  ProviderKind
}{
	"opus":     {"claude-opus-4-6", ProviderAnthropic},
	"sonnet":   {"claude-sonnet-4-6", ProviderAnthropic},
	"haiku":    {"claude-haiku-4-5-20251213", ProviderAnthropic},
	"grok":     {"grok-3", ProviderXAI},
	"grok-3":   {"grok-3", ProviderXAI},
	"grok-mini":      {"grok-3-mini", ProviderXAI},
	"grok-3-mini":    {"grok-3-mini", ProviderXAI},
	"grok-2":     {"grok-2", ProviderXAI},
	"kimi":       {"kimi-k2.5", ProviderOpenAI},
}

// resolveModelAlias resolves a short model alias to its canonical name.
// Returns the original model string if no alias is found.
func ResolveModelAlias(model string) string {
	trimmed := strings.TrimSpace(model)
	lower := strings.ToLower(trimmed)

	if entry, ok := modelAliasRegistry[lower]; ok {
		return entry.canonical
	}
	return trimmed
}

// metadataForModel returns provider routing metadata for a given model name.
// It checks prefix-based routing first (claude*, grok*, openai/*, gpt-*, qwen/*, kimi/*),
// then falls back to alias resolution.
func MetadataForModel(model string) *ProviderMetadata {
	canonical := ResolveModelAlias(model)

	// Claude models → Anthropic
	if strings.HasPrefix(canonical, "claude") {
		return &ProviderMetadata{
			Provider:       ProviderAnthropic,
			AuthEnv:        "ANTHROPIC_API_KEY",
			BaseURLEnv:     "ANTHROPIC_BASE_URL",
			DefaultBaseURL: AnthropicDefaultBaseURL,
		}
	}

	// xAI/Grok models → xAI
	if strings.HasPrefix(canonical, "grok") {
		return &ProviderMetadata{
			Provider:       ProviderXAI,
			AuthEnv:        "XAI_API_KEY",
			BaseURLEnv:     "XAI_BASE_URL",
			DefaultBaseURL: XAIDefaultBaseURL,
		}
	}

	// OpenAI namespaced or gpt-* models → OpenAI
	if strings.HasPrefix(canonical, "openai/") || strings.HasPrefix(canonical, "gpt-") {
		return &ProviderMetadata{
			Provider:       ProviderOpenAI,
			AuthEnv:        "OPENAI_API_KEY",
			BaseURLEnv:     "OPENAI_BASE_URL",
			DefaultBaseURL: OpenAIDefaultBaseURL,
		}
	}

	// Qwen models via Alibaba DashScope → OpenAI-compatible endpoint
	if strings.HasPrefix(canonical, "qwen/") || strings.HasPrefix(canonical, "qwen-") {
		return &ProviderMetadata{
			Provider:       ProviderOpenAI,
			AuthEnv:        "DASHSCOPE_API_KEY",
			BaseURLEnv:     "DASHSCOPE_BASE_URL",
			DefaultBaseURL: DashScopeDefaultBaseURL,
		}
	}

	// Kimi models via DashScope → OpenAI-compatible endpoint
	if strings.HasPrefix(canonical, "kimi/") || strings.HasPrefix(canonical, "kimi-") {
		return &ProviderMetadata{
			Provider:       ProviderOpenAI,
			AuthEnv:        "DASHSCOPE_API_KEY",
			BaseURLEnv:     "DASHSCOPE_BASE_URL",
			DefaultBaseURL: DashScopeDefaultBaseURL,
		}
	}

	return nil
}

// detectProviderKind determines the provider kind for a model name.
// Priority: prefix routing > OPENAI_BASE_URL hint > auth env sniffing > Anthropic fallback.
func DetectProviderKind(model string) ProviderKind {
	if meta := MetadataForModel(model); meta != nil {
		return meta.Provider
	}

	// If OPENAI_BASE_URL is set, prefer OpenAI-compatible for unknown models
	// (common for local providers like Ollama, LM Studio, vLLM).
	if os.Getenv("OPENAI_BASE_URL") != "" && hasAPIKey("OPENAI_API_KEY") {
		return ProviderOpenAI
	}

	// Check Anthropic auth first (most common default)
	if hasAnthropicAuth() {
		return ProviderAnthropic
	}

	// Then OpenAI
	if hasAPIKey("OPENAI_API_KEY") {
		return ProviderOpenAI
	}

	// Then xAI
	if hasAPIKey("XAI_API_KEY") {
		return ProviderXAI
	}

	// Last resort: OPENAI_BASE_URL without API key (local providers)
	if os.Getenv("OPENAI_BASE_URL") != "" {
		return ProviderOpenAI
	}

	return ProviderAnthropic
}

// maxTokensForModel returns the effective max output tokens for a model.
func MaxTokensForModel(model string) uint32 {
	limit := GetModelTokenLimit(model)
	if limit == nil {
		canonical := ResolveModelAlias(model)
		if strings.Contains(canonical, "opus") {
			return 32000
		}
		return 64000
	}
	return limit.MaxOutputTokens
}

// MaxTokensForModelWithOverride returns the effective max output tokens,
// preferring a plugin override when present.
func MaxTokensForModelWithOverride(model string, pluginOverride *uint32) uint32 {
	if pluginOverride != nil {
		return *pluginOverride
	}
	return MaxTokensForModel(model)
}

// GetModelTokenLimit returns token limits for known models.
func GetModelTokenLimit(model string) *ModelTokenLimit {
	canonical := ResolveModelAlias(model)
	switch canonical {
	case "claude-opus-4-6":
		return &ModelTokenLimit{MaxOutputTokens: 32000, ContextWindowTokens: 200000}
	case "claude-sonnet-4-6", "claude-haiku-4-5-20251213":
		return &ModelTokenLimit{MaxOutputTokens: 64000, ContextWindowTokens: 200000}
	case "grok-3", "grok-3-mini":
		return &ModelTokenLimit{MaxOutputTokens: 64000, ContextWindowTokens: 131072}
	case "kimi-k2.5", "kimi-k1.5":
		return &ModelTokenLimit{MaxOutputTokens: 16384, ContextWindowTokens: 256000}
	default:
		return nil
	}
}

// IsReasoningModel returns true for models that reject tuning parameters
// like temperature, top_p, frequency_penalty, and presence_penalty.
func IsReasoningModel(model string) bool {
	lowered := strings.ToLower(model)
	canonical := lowered
	if idx := strings.LastIndex(lowered, "/"); idx >= 0 {
		canonical = lowered[idx+1:]
	}

	// OpenAI reasoning models
	if strings.HasPrefix(canonical, "o1") ||
		strings.HasPrefix(canonical, "o3") ||
		strings.HasPrefix(canonical, "o4") {
		return true
	}

	// xAI reasoning: grok-3-mini always uses reasoning mode
	if canonical == "grok-3-mini" {
		return true
	}

	// Alibaba DashScope reasoning variants (QwQ + Qwen3-Thinking family)
	if strings.HasPrefix(canonical, "qwen-qwq") ||
		strings.HasPrefix(canonical, "qwq") ||
		strings.Contains(canonical, "thinking") {
		return true
	}

	return false
}

// ModelRejectsIsErrorField returns true for models that do NOT support the
// is_error field in tool results (kimi models reject it with 400).
func ModelRejectsIsErrorField(model string) bool {
	lowered := strings.ToLower(model)
	canonical := lowered
	if idx := strings.LastIndex(lowered, "/"); idx >= 0 {
		canonical = lowered[idx+1:]
	}
	return strings.HasPrefix(canonical, "kimi")
}

// stripRoutingPrefix removes provider prefix (e.g., "openai/gpt-4" → "gpt-4").
func StripRoutingPrefix(model string) string {
	if idx := strings.Index(model, "/"); idx >= 0 {
		prefix := model[:idx]
		switch prefix {
		case "openai", "xai", "grok", "qwen", "kimi":
			return model[idx+1:]
		}
	}
	return model
}

// --- Helper functions ---

func hasAPIKey(key string) bool {
	val := os.Getenv(key)
	if val != "" {
		return true
	}
	// Check .env file as fallback (mirrors Rust dotenv_value behavior)
	if dotEnvVal, err := DotEnvValue(key); err == nil && dotEnvVal != "" {
		return true
	}
	return false
}

func hasAnthropicAuth() bool {
	return os.Getenv("ANTHROPIC_API_KEY") != "" ||
		os.Getenv("ANTHROPIC_AUTH_TOKEN") != "" ||
		hasDotenvValue("ANTHROPIC_API_KEY") ||
		hasDotenvValue("ANTHROPIC_AUTH_TOKEN")
}

func hasDotenvValue(key string) bool {
	val, err := DotEnvValue(key)
	return err == nil && val != ""
}

// --- Default base URLs ---

const (
	AnthropicDefaultBaseURL = "https://api.anthropic.com"
	XAIDefaultBaseURL       = "https://api.x.ai/v1"
	OpenAIDefaultBaseURL    = "https://api.openai.com/v1"
	DashScopeDefaultBaseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
)
