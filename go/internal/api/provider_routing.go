// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ProviderKind detection from model names (anthropic, xai, openai). Supports env-based overrides via TASTECODE_DEFAULT_PROVIDER and TASTECODE_FORCE_OPENAI_COMPAT.
package api

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
)

// ProviderKind identifies the LLM provider backend.
type ProviderKind int

const ProviderUnknown ProviderKind = -1

const (
	ProviderAnthropic ProviderKind = iota
	ProviderXAI
	ProviderOpenAI
	ProviderDeepSeek
	ProviderZAI
)

// ProviderKind.String returns the string representation used for display and logging.
func (p ProviderKind) String() string {
	switch p {
	case ProviderAnthropic:
		return "anthropic"
	case ProviderXAI:
		return "xai"
	case ProviderOpenAI:
		return "openai"
	case ProviderDeepSeek:
		return "deepseek"
	case ProviderZAI:
		return "zai"
	default:
		return "unknown"
	}
}

// ProviderMetadata holds routing information for a model.
type ProviderMetadata struct {
	Provider       ProviderKind
	AuthEnv        string
	BaseURLEnv     string
	DefaultBaseURL string
}

// ModelTokenLimit holds token limits for a specific model.
type ModelTokenLimit struct {
	MaxOutputTokens     uint32
	ContextWindowTokens uint32
}

// modelAliasRegistry maps short aliases to canonical model names per provider.
var modelAliasRegistry = map[string]struct {
	canonical string
	provider  ProviderKind
}{
	"opus":        {"claude-opus-4-6", ProviderAnthropic},
	"sonnet":      {"claude-sonnet-4-6", ProviderAnthropic},
	"haiku":       {"claude-haiku-4-5-20251213", ProviderAnthropic},
	"grok":        {"grok-3", ProviderXAI},
	"grok-3":      {"grok-3", ProviderXAI},
	"grok-mini":   {"grok-3-mini", ProviderXAI},
	"grok-3-mini": {"grok-3-mini", ProviderXAI},
	"grok-2":      {"grok-2", ProviderXAI},
	"kimi":        {"kimi-k2.5", ProviderOpenAI},
	"deepseek":    {"deepseek-chat", ProviderDeepSeek},
	"zai":         {"glm-4.5", ProviderZAI},
	"glm":         {"glm-4.5", ProviderZAI},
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

	// DeepSeek models → DeepSeek OpenAI-compatible endpoint.
	if strings.HasPrefix(canonical, "deepseek/") || strings.HasPrefix(canonical, "deepseek-") {
		return &ProviderMetadata{
			Provider:       ProviderDeepSeek,
			AuthEnv:        "DEEPSEEK_API_KEY",
			BaseURLEnv:     "DEEPSEEK_BASE_URL",
			DefaultBaseURL: DeepSeekDefaultBaseURL,
		}
	}

	// Z.ai/GLM models → Z.ai OpenAI-compatible endpoint.
	if strings.HasPrefix(canonical, "zai/") || strings.HasPrefix(canonical, "z.ai/") || strings.HasPrefix(canonical, "glm-") {
		return &ProviderMetadata{
			Provider:       ProviderZAI,
			AuthEnv:        "ZAI_API_KEY",
			BaseURLEnv:     "ZAI_BASE_URL",
			DefaultBaseURL: DefaultZAIBaseURL,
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

	// If an OpenAI-compatible local base URL is set, prefer OpenAI-compatible for
	// unknown models (common for local providers like Ollama, LM Studio, vLLM, vMLX).
	if os.Getenv("VMLX_BASE_URL") != "" || os.Getenv("MLX_STUDIO_BASE_URL") != "" {
		return ProviderOpenAI
	}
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

	// Then DeepSeek
	if hasAPIKey("DEEPSEEK_API_KEY") {
		return ProviderDeepSeek
	}

	// Then Z.ai
	if hasAPIKey("ZAI_API_KEY") {
		return ProviderZAI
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
	canonical := strings.ToLower(ResolveModelAlias(model))
	if idx := strings.LastIndex(canonical, "/"); idx >= 0 {
		canonical = canonical[idx+1:]
	}
	switch {
	case strings.HasPrefix(canonical, "qwopus"):
		return &ModelTokenLimit{MaxOutputTokens: 16000, ContextWindowTokens: 256000}
	case strings.HasPrefix(canonical, "qwen") && strings.Contains(canonical, "coder"):
		return &ModelTokenLimit{MaxOutputTokens: 16000, ContextWindowTokens: 256000}
	}
	switch canonical {
	case "claude-opus-4-6":
		return &ModelTokenLimit{MaxOutputTokens: 32000, ContextWindowTokens: 200000}
	case "claude-sonnet-4-6", "claude-haiku-4-5-20251213":
		return &ModelTokenLimit{MaxOutputTokens: 64000, ContextWindowTokens: 200000}
	case "grok-3", "grok-3-mini":
		return &ModelTokenLimit{MaxOutputTokens: 64000, ContextWindowTokens: 131072}
	case "kimi-k2.5", "kimi-k1.5":
		return &ModelTokenLimit{MaxOutputTokens: 16384, ContextWindowTokens: 256000}
	case "deepseek-chat", "deepseek-reasoner":
		return &ModelTokenLimit{MaxOutputTokens: 64000, ContextWindowTokens: 128000}
	case "glm-4.5", "glm-4.5-air", "glm-4-plus":
		return &ModelTokenLimit{MaxOutputTokens: 64000, ContextWindowTokens: 128000}
	case "qwopus3.6-27b-v1-preview":
		return &ModelTokenLimit{MaxOutputTokens: 16000, ContextWindowTokens: 256000}
	case "google/gemma-4-31b":
		return &ModelTokenLimit{MaxOutputTokens: 16000, ContextWindowTokens: 256000}
	case "google/gemma-4-26b-a4b":
		return &ModelTokenLimit{MaxOutputTokens: 16000, ContextWindowTokens: 256000}
	default:
		return nil
	}
}

// IsReasoningModel returns true for models that reject tuning parameters
// like temperature, top_p, frequency_penalty, and presence_penalty.
func IsReasoningModel(model string) bool {
	return CapabilitiesForModel(model).Has(CapabilityReasoning)
}

// ModelRejectsIsErrorField returns true for models that do NOT support the
// is_error field in tool results (kimi models reject it with 400).
func ModelRejectsIsErrorField(model string) bool {
	lowered := strings.ToLower(model)
	canonical := lowered
	if idx := strings.LastIndex(lowered, "/"); idx >= 0 {
		canonical = lowered[idx+1:]
	}
	return strings.HasPrefix(lowered, "kimi") || strings.HasPrefix(canonical, "kimi")
}

// stripRoutingPrefix removes provider prefix (e.g., "openai/gpt-4" → "gpt-4").
func StripRoutingPrefix(model string) string {
	if idx := strings.Index(model, "/"); idx >= 0 {
		prefix := model[:idx]
		switch prefix {
		case "openai", "xai", "grok", "qwen", "kimi", "vmlx", "deepseek":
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

// hasAnthropicAuth implements the has anthropic auth operation.
func hasAnthropicAuth() bool {
	return os.Getenv("ANTHROPIC_API_KEY") != "" ||
		os.Getenv("ANTHROPIC_AUTH_TOKEN") != "" ||
		hasDotenvValue("ANTHROPIC_API_KEY") ||
		hasDotenvValue("ANTHROPIC_AUTH_TOKEN")
}

// hasDotenvValue implements the has dotenv value operation.
func hasDotenvValue(key string) bool {
	val, err := DotEnvValue(key)
	return err == nil && val != ""
}

// --- Preflight & Token Estimation ---

// PreflightMessageRequest checks whether a request would exceed the model's
// context window before sending it to the provider. Returns an error if the
// estimated total tokens exceed the context window. Skips unknown models.
func PreflightMessageRequest(request *MessageRequest) error {
	if request == nil {
		return nil
	}
	windowTokens := EffectiveContextWindowTokens(request.Model, request.EffectiveContextWindow)
	if windowTokens == 0 {
		return nil // unknown model and no configured context window — skip preflight
	}

	estimatedInput := estimateMessageRequestInputTokens(request)
	estimatedTotal := estimatedInput + request.MaxTokens
	if estimatedTotal > windowTokens {
		return ContextWindowExceeded(
			ResolveModelAlias(request.Model),
			estimatedInput,
			request.MaxTokens,
			estimatedTotal,
			windowTokens,
		)
	}

	return nil
}

// EffectiveContextWindowTokens returns the configured effective context window
// when supplied, otherwise the known model context window. A zero result means
// the model is unknown and no configured context limit is available.
func EffectiveContextWindowTokens(model string, configuredEffective uint32) uint32 {
	if configuredEffective > 0 {
		return configuredEffective
	}
	limit := GetModelTokenLimit(model)
	if limit == nil {
		return 0
	}
	return limit.ContextWindowTokens
}

// estimateMessageRequestInputTokens estimates the input token count for a
// MessageRequest by walking known content fields instead of serializing the
// entire request. Multimodal providers bill images using provider-specific
// image token rules; counting embedded base64 bytes as text tokens can
// overestimate by hundreds of thousands of tokens and incorrectly block normal
// image attachments before the provider sees them.
func estimateMessageRequestInputTokens(request *MessageRequest) uint32 {
	var estimate uint32
	estimate += estimateInputMessagesTokens(request.Messages)
	estimate += estimateSerializedTokens(request.System)
	estimate += estimateSerializedTokens(request.Tools)
	estimate += estimateSerializedTokens(request.ToolChoice)
	return estimate
}

func estimateInputMessagesTokens(messages []InputMessage) uint32 {
	if len(messages) == 0 {
		return 0
	}
	var total uint32
	for _, msg := range messages {
		// Small role / message framing overhead.
		total += estimatePlainTextTokens(msg.Role) + 4
		for _, block := range msg.Content {
			total += estimateInputContentBlockTokens(block)
		}
	}
	return total
}

func estimateInputContentBlockTokens(block InputContentBlock) uint32 {
	// Small content block discriminator/framing overhead.
	total := uint32(4) + estimatePlainTextTokens(block.Type)
	if block.Text != nil {
		total += estimatePlainTextTokens(*block.Text)
	}
	if block.ID != nil {
		total += estimatePlainTextTokens(*block.ID)
	}
	if block.Name != nil {
		total += estimatePlainTextTokens(*block.Name)
	}
	if block.Title != nil {
		total += estimatePlainTextTokens(*block.Title)
	}
	if block.ToolUseID != nil {
		total += estimatePlainTextTokens(*block.ToolUseID)
	}
	if block.Input != nil {
		total += estimateSerializedTokens(block.Input)
	}
	if block.ToolResult != nil {
		total += estimateSerializedTokens(block.ToolResult)
	}
	if block.Source != nil {
		total += estimateMultimodalSourceTokens(*block.Source)
	}
	return total
}

func estimatePlainTextTokens(text string) uint32 {
	if text == "" {
		return 0
	}
	return uint32(len(text)/4 + 1)
}

func estimateMultimodalSourceTokens(raw json.RawMessage) uint32 {
	if len(raw) == 0 {
		return 0
	}
	var source map[string]any
	if err := json.Unmarshal(raw, &source); err != nil {
		return estimateSerializedTokens(raw)
	}
	var total uint32 = 8
	if typ, _ := source["type"].(string); typ != "" {
		total += estimatePlainTextTokens(typ)
	}
	if mediaType, _ := source["media_type"].(string); mediaType != "" {
		total += estimatePlainTextTokens(mediaType)
	}
	if fileID, _ := source["file_id"].(string); fileID != "" {
		total += estimatePlainTextTokens(fileID)
	}
	if url, _ := source["url"].(string); url != "" {
		total += estimateMultimodalURLTokens(url)
	}
	if imageURL, _ := source["image_url"].(string); imageURL != "" {
		total += estimateMultimodalURLTokens(imageURL)
	}
	if data, _ := source["data"].(string); data != "" {
		total += estimateBase64AttachmentTokens(data)
	}
	return total
}

func estimateMultimodalURLTokens(url string) uint32 {
	if strings.HasPrefix(strings.ToLower(url), "data:") {
		if idx := strings.Index(url, ","); idx >= 0 {
			return estimateBase64AttachmentTokens(url[idx+1:])
		}
	}
	return estimatePlainTextTokens(url)
}

func estimateBase64AttachmentTokens(data string) uint32 {
	if data == "" {
		return 0
	}
	// Treat embedded media as an image/file payload, not as literal base64 text.
	// A conservative flat charge covers typical vision tile overhead while
	// avoiding false context-window blocks from encoded bytes.
	return 1500
}

// estimateSerializedTokens estimates token count by serializing a value to JSON
// and applying the heuristic: bytes / 4 + 1.
func estimateSerializedTokens(v any) uint32 {
	if v == nil || isNilInterfaceValue(v) {
		return 0
	}
	bytes, err := json.Marshal(v)
	if err != nil {
		return 0
	}
	return uint32(len(bytes)/4 + 1)
}

func isNilInterfaceValue(v any) bool {
	value := reflect.ValueOf(v)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

// --- Anthropic Credentials Hinting ---

// foreignProviderEnvVar describes a foreign provider's credential env var
// and the hint to suggest when Anthropic auth fails but the foreign var is set.
type foreignProviderEnvVar struct {
	envVar        string
	providerLabel string
	fixHint       string
}

// foreignProviderEnvVars lists env var names used by other provider backends.
// When Anthropic auth resolution fails, we sniff these to hint the user
// that their credentials probably belong to a different provider.
var foreignProviderEnvVars = []foreignProviderEnvVar{
	{
		envVar:        "OPENAI_API_KEY",
		providerLabel: "OpenAI-compat",
		fixHint:       "prefix your model name with `openai/` (e.g. `--model openai/gpt-4.1-mini`) so prefix routing selects the OpenAI-compatible provider, and set `OPENAI_BASE_URL` if you are pointing at OpenRouter/Ollama/a local server",
	},
	{
		envVar:        "XAI_API_KEY",
		providerLabel: "xAI",
		fixHint:       "use an xAI model alias (e.g. `--model grok` or `--model grok-mini`) so the prefix router selects the xAI backend",
	},
	{
		envVar:        "DASHSCOPE_API_KEY",
		providerLabel: "Alibaba DashScope",
		fixHint:       "prefix your model name with `qwen/` or `qwen-` (e.g. `--model qwen-plus`) so prefix routing selects the DashScope backend",
	},
	{
		envVar:        "DEEPSEEK_API_KEY",
		providerLabel: "DeepSeek",
		fixHint:       "use a DeepSeek model (e.g. `--model deepseek-chat` or `--model deepseek`) so prefix routing selects the DeepSeek OpenAI-compatible backend",
	},
}

// envOrDotenvPresent checks whether an env var is set to a non-empty value
// either in the real process environment or in the working-directory .env file.
func envOrDotenvPresent(key string) bool {
	val := os.Getenv(key)
	if val != "" {
		return true
	}
	// Check .env file as fallback
	dotVal, err := DotEnvValue(key)
	return err == nil && dotVal != ""
}

// AnthropicMissingCredentialsHint produces a hint string describing the first
// foreign provider credential that is present in the environment when Anthropic
// auth resolution has just failed. Returns empty string when no foreign credential
// is set.
func AnthropicMissingCredentialsHint() string {
	for _, fp := range foreignProviderEnvVars {
		if envOrDotenvPresent(fp.envVar) {
			return fmt.Sprintf(
				"I see %s is set — if you meant to use the %s provider, %s.",
				fp.envVar, fp.providerLabel, fp.fixHint,
			)
		}
	}
	return ""
}

// AnthropicMissingCredentials builds an Anthropic-specific MissingCredentials
// error, attaching a hint suggesting the probable fix whenever a different
// provider's credentials are already present in the environment.
func AnthropicMissingCredentials() *ApiError {
	const provider = "Anthropic"
	envVars := []string{"ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY"}
	hint := AnthropicMissingCredentialsHint()
	if hint != "" {
		return MissingCredentialsWithHint(provider, envVars, hint)
	}
	return MissingCredentials(provider, envVars)
}

// --- Default base URLs ---

const (
	AnthropicDefaultBaseURL = "https://api.anthropic.com"
	XAIDefaultBaseURL       = "https://api.x.ai/v1"
	OpenAIDefaultBaseURL    = "https://api.openai.com/v1"
	DashScopeDefaultBaseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	DeepSeekDefaultBaseURL  = "https://api.deepseek.com"
)
