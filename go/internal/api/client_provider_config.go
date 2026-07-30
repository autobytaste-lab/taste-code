// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

type clientAuthSettings struct {
	openAIAPI              string
	apiKey                 string
	apiKeyEnvironment      string
	authMode               string
	oauthProvider          string
	oauthTokenEnv          string
	oauthTokenPath         string
	localOpenAICompatible  bool
	vmlxAPI                bool
	goaiVLLMAPI            bool
	toolCallParser         ToolCallParserKind
	toolCallParserExplicit bool
	chatTemplateKwargs     map[string]interface{}
}

func resolveConfiguredProvider(cfg *config.RuntimeConfig) (config.Provider, *config.ProviderEndpointConfig) {
	provider := config.ProviderAnthropic
	if cfg == nil || cfg.FeatureConfig.DefaultProvider == nil {
		return provider, nil
	}
	name := strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider)
	if name == "" {
		return provider, nil
	}
	if endpoint, ok := cfg.FeatureConfig.Providers[name]; ok {
		if parsed, ok := providerFromEndpointType(endpoint.Type); ok {
			return parsed, &endpoint
		}
	}
	if parsed, err := config.ParseProvider(name); err == nil {
		return parsed, nil
	}
	return provider, nil
}

func providerFromEndpointType(value string) (config.Provider, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "anthropic", "claude":
		return config.ProviderAnthropic, true
	case "openai", "openai-compatible", "openai_compatible", "local", "lmstudio", "lm-studio", "lm_studio", "vmlx", "mlx-studio", "mlx_studio", "mlxstudio", "local-openai", "local_openai", "chatgpt", "codex", "openai-gpt", "openai_gpt", "vllm", "vllm-goai", "vllm_goai", "goai-vllm", "openclaw", "open-claw", "open_claw", "viettelai", "viettel-ai", "viettel_ai":
		return config.ProviderOpenAI, true
	case "xai", "grok":
		return config.ProviderXAI, true
	case "dashscope":
		return config.ProviderDashScope, true
	case "deepseek", "deep-seek", "deep_seek", "deepkseek", "deepk-seek", "deepk_seek":
		return config.ProviderDeepSeek, true
	case "zai", "z.ai", "z-ai", "z_ai", "bigmodel", "bigmodel.cn", "glm":
		return config.ProviderZAI, true
	default:
		return config.ProviderOpenAI, false
	}
}

func providerFromEndpointBaseURL(baseURL string) (config.Provider, bool) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return config.ProviderOpenAI, false
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	switch host {
	case "api.anthropic.com":
		return config.ProviderAnthropic, true
	case "api.openai.com":
		return config.ProviderOpenAI, true
	case "api.x.ai":
		return config.ProviderXAI, true
	case "dashscope.aliyuncs.com":
		return config.ProviderDashScope, true
	case "api.deepseek.com":
		return config.ProviderDeepSeek, true
	case "api.z.ai", "open.bigmodel.cn":
		return config.ProviderZAI, true
	default:
		return config.ProviderOpenAI, false
	}
}

func resolveClientAuthSettings(cfg *config.RuntimeConfig, provider config.Provider, baseURL string, named *config.ProviderEndpointConfig) clientAuthSettings {
	var settings clientAuthSettings
	if cfg != nil {
		settings.openAIAPI = strings.TrimSpace(cfg.FeatureConfig.OpenAIAPI)
		settings.apiKey = strings.TrimSpace(cfg.FeatureConfig.APIKey)
		settings.apiKeyEnvironment = defaultProviderAPIKeyEnvironment(provider, settings.openAIAPI)
		settings.authMode = strings.TrimSpace(cfg.FeatureConfig.Auth)
		settings.oauthProvider = strings.TrimSpace(cfg.FeatureConfig.OAuthProvider)
		settings.oauthTokenEnv = strings.TrimSpace(cfg.FeatureConfig.OAuthTokenEnv)
		settings.oauthTokenPath = strings.TrimSpace(cfg.FeatureConfig.OAuthTokenPath)
		if cfg.FeatureConfig.DefaultProvider != nil {
			defaultProviderName := strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider)
			if endpoint, ok := cfg.FeatureConfig.Providers[defaultProviderName]; ok {
				endpointType := strings.ToLower(strings.TrimSpace(endpoint.Type))
				if valueLooksLMStudioNative(defaultProviderName) && (endpointType == "openai-compatible" || endpointType == "openai_compatible") && strings.TrimSpace(endpoint.OpenAIAPI) == "" {
					settings.localOpenAICompatible = true
					settings.openAIAPI = "responses"
				}
				if valueLooksVLLM(defaultProviderName) && (endpointType == "openai-compatible" || endpointType == "openai_compatible") && strings.TrimSpace(endpoint.OpenAIAPI) == "" {
					settings.localOpenAICompatible = true
					// vLLM only supports the chat/completions endpoint, not the
					// Responses API. Using "responses" causes requests to be sent
					// to /v1/responses which vLLM does not implement, resulting in
					// HTTP 400 errors with JSON parse failures.
					settings.openAIAPI = "chat_completions"
					// vLLM uses the qwen3xml structural tag parser by default for
					// tool calls. Set the parser kind so the streaming path filters
					// raw <tool_call> XML from the chat display.
					settings.toolCallParser = ToolCallParserQwen3XML
				}
			} else {
				settings.inferOAuthFromAlias(defaultProviderName)
				settings.inferLMStudioFromAlias(defaultProviderName)
				settings.inferVMLXFromAlias(defaultProviderName)
				settings.inferVLLMFromAlias(defaultProviderName)
				settings.inferGoAIVLLMFromAlias(defaultProviderName)
				settings.inferViettelAIFromAlias(defaultProviderName)
				if valueLooksLocalOpenAICompatible(defaultProviderName) {
					settings.localOpenAICompatible = true
				}
			}
		}
		if strings.TrimSpace(settings.openAIAPI) == "" && isLocalOpenAICompatibleBaseURL(baseURL) {
			settings.localOpenAICompatible = true
		}
	}
	if named != nil {
		settings.mergeProvider(*named)
		settings.inferOAuthFromAlias(named.Type)
		settings.inferLMStudioFromAlias(named.Type)
		settings.inferVMLXFromAlias(named.Type)
		settings.inferVLLMFromAlias(named.Type)
		settings.inferGoAIVLLMFromAlias(named.Type)
		settings.inferViettelAIFromAlias(named.Type)
		settings.finalizeProviderDefaults()
		settings.normalizeForProvider(provider)
		return settings
	}
	if cfg == nil {
		return settings
	}
	providerIDs := make([]string, 0, len(cfg.FeatureConfig.Providers))
	for id := range cfg.FeatureConfig.Providers {
		providerIDs = append(providerIDs, id)
	}
	sort.Strings(providerIDs)
	for _, id := range providerIDs {
		endpoint := cfg.FeatureConfig.Providers[id]
		parsed, ok := providerFromEndpointType(endpoint.Type)
		if !ok || parsed != provider {
			continue
		}
		if strings.TrimSpace(endpoint.BaseURL) != "" && strings.TrimRight(strings.TrimSpace(endpoint.BaseURL), "/") != strings.TrimRight(strings.TrimSpace(baseURL), "/") {
			continue
		}
		settings.mergeProvider(endpoint)
		settings.inferOAuthFromAlias(endpoint.Type)
		settings.inferOAuthFromAlias(id)
		settings.inferLMStudioFromAlias(endpoint.Type)
		settings.inferVMLXFromAlias(endpoint.Type)
		settings.inferVMLXFromAlias(id)
		settings.inferVLLMFromAlias(endpoint.Type)
		settings.inferVLLMFromAlias(id)
		settings.inferViettelAIFromAlias(endpoint.Type)
		settings.inferViettelAIFromAlias(id)
		break
	}
	settings.finalizeProviderDefaults()
	settings.normalizeForProvider(provider)
	return settings
}

func (s *clientAuthSettings) mergeProvider(endpoint config.ProviderEndpointConfig) {
	endpointType := strings.ToLower(strings.TrimSpace(endpoint.Type))
	if endpoint.Local || endpointType == "openai-compatible" || endpointType == "openai_compatible" {
		s.localOpenAICompatible = true
	}
	if valueLooksLMStudioNative(endpointType) {
		s.localOpenAICompatible = true
		if strings.TrimSpace(endpoint.OpenAIAPI) == "" && strings.TrimSpace(s.openAIAPI) == "" {
			s.openAIAPI = "lmstudio"
		}
	}
	if valueLooksVMLX(endpointType) {
		s.localOpenAICompatible = true
		s.vmlxAPI = true
		if strings.TrimSpace(endpoint.OpenAIAPI) == "" && strings.TrimSpace(s.openAIAPI) == "" {
			s.openAIAPI = "chat_completions"
		}
		if strings.TrimSpace(endpoint.Auth) == "" && strings.TrimSpace(s.authMode) == "" {
			s.authMode = "none"
		}
	}
	if valueLooksVLLM(endpointType) {
		s.localOpenAICompatible = true
		if strings.TrimSpace(endpoint.OpenAIAPI) == "" && strings.TrimSpace(s.openAIAPI) == "" {
			s.openAIAPI = "chat_completions"
		}
		// Prefer qwen3xml parser for vLLM so the stream path filters
		// <tool_call> XML blocks from the chat display.
		if s.toolCallParser == ToolCallParserUnspecified {
			s.toolCallParser = ToolCallParserQwen3XML
		}
		s.toolCallParserExplicit = true
		// vLLM thinking is enabled per-request only when ReasoningEffort is
		// explicitly set (matching the DeepSeek/Codex pattern).  Unconditional
		// enable_thinking causes non-reasoning models to get stuck in thinking
		// loops where they consume all tokens on reasoning without producing
		// any text or tool calls.
		//
		// Explicit per-provider chatTemplateKwargs (merged below) still win,
		// so callers who need enable_thinking for specific models can set it.
	}
	if valueLooksViettelAI(endpointType) {
		s.inferViettelAIFromAlias(endpointType)
	}
	if parser := ParseToolCallParserKind(endpoint.ToolCallParser); parser != ToolCallParserUnspecified {
		s.toolCallParser = parser
		s.toolCallParserExplicit = true
	}
	// Merge explicit per-provider chatTemplateKwargs last so user config overrides
	// any auto-default seeded above (e.g. enable_thinking for vLLM).
	if len(endpoint.ChatTemplateKwargs) > 0 {
		kwargs := s.ensureChatTemplateKwargs()
		for k, v := range endpoint.ChatTemplateKwargs {
			kwargs[k] = v
		}
	}
	if strings.TrimSpace(endpoint.APIKey) != "" {
		s.apiKey = strings.TrimSpace(endpoint.APIKey)
	}
	if strings.TrimSpace(endpoint.OpenAIAPI) != "" {
		s.openAIAPI = strings.TrimSpace(endpoint.OpenAIAPI)
	}
	if strings.TrimSpace(endpoint.Auth) != "" {
		s.authMode = strings.TrimSpace(endpoint.Auth)
	}
	if strings.TrimSpace(endpoint.OAuthProvider) != "" {
		s.oauthProvider = strings.TrimSpace(endpoint.OAuthProvider)
	}
	if strings.TrimSpace(endpoint.OAuthTokenEnv) != "" {
		s.oauthTokenEnv = strings.TrimSpace(endpoint.OAuthTokenEnv)
	}
	if strings.TrimSpace(endpoint.OAuthTokenPath) != "" {
		s.oauthTokenPath = strings.TrimSpace(endpoint.OAuthTokenPath)
	}
}

func (s *clientAuthSettings) ensureChatTemplateKwargs() map[string]interface{} {
	if s.chatTemplateKwargs == nil {
		s.chatTemplateKwargs = make(map[string]interface{})
	}
	return s.chatTemplateKwargs
}

func (s *clientAuthSettings) finalizeProviderDefaults() {
	if normalizeOpenAIAPI(s.openAIAPI) == "lmstudio" {
		s.apiKeyEnvironment = DefaultLMStudioAPIKeyEnv
	}
}

func defaultProviderAPIKeyEnvironment(provider config.Provider, openAIAPI string) string {
	if normalizeOpenAIAPI(openAIAPI) == "lmstudio" {
		return DefaultLMStudioAPIKeyEnv
	}
	switch provider {
	case config.ProviderAnthropic:
		return "ANTHROPIC_API_KEY"
	case config.ProviderOpenAI:
		return "OPENAI_API_KEY"
	case config.ProviderXAI:
		return "XAI_API_KEY"
	case config.ProviderDashScope:
		return "DASHSCOPE_API_KEY"
	case config.ProviderDeepSeek:
		return "DEEPSEEK_API_KEY"
	case config.ProviderZAI:
		return "ZAI_API_KEY"
	default:
		return ""
	}
}

func (s *clientAuthSettings) normalizeForProvider(provider config.Provider) {
	if provider == config.ProviderOpenAI {
		return
	}
	if strings.TrimSpace(s.authMode) == "oauth" || strings.TrimSpace(s.oauthProvider) != "" {
		s.authMode = "api_key"
	}
	s.oauthProvider = ""
	s.oauthTokenEnv = ""
	s.oauthTokenPath = ""
}

func (s *clientAuthSettings) inferOAuthFromAlias(value string) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "chatgpt", "codex", "openai-gpt", "openai_gpt":
		if strings.TrimSpace(s.authMode) == "" {
			s.authMode = "oauth"
		}
		if strings.TrimSpace(s.oauthProvider) == "" {
			s.oauthProvider = strings.ToLower(strings.TrimSpace(value))
		}
		if strings.TrimSpace(s.openAIAPI) == "" {
			s.openAIAPI = "responses"
		}
	}
}

func resolveOpenAIAPI(provider config.Provider, baseURL string, settings clientAuthSettings) string {
	explicit := normalizeOpenAIAPI(settings.openAIAPI)
	if explicit != "" {
		return explicit
	}
	if provider != config.ProviderOpenAI {
		return "chat_completions"
	}
	if mode := openAIAPIFromBaseURLPath(baseURL); mode != "" {
		return mode
	}
	if isOpenAICodexBackendBaseURL(baseURL) {
		return "responses"
	}
	if isOfficialOpenAIBaseURL(baseURL) {
		return "responses"
	}
	return "chat_completions"
}

func normalizeProviderAlias(value string) string {
	return strings.NewReplacer("_", "-", " ", "-").Replace(strings.ToLower(strings.TrimSpace(value)))
}

func valueLooksLocalOpenAICompatible(value string) bool {
	switch normalizeProviderAlias(value) {
	case "local", "lmstudio", "lm-studio", "vllm", "vllm-local", "openclaw", "open-claw", "vmlx", "mlx-studio", "mlxstudio", "local-openai", "openai-compatible", "viettelai", "viettel-ai":
		return true
	default:
		return false
	}
}

func isLocalOpenAICompatibleBaseURL(baseURL string) bool {
	host := normalizedURLHost(baseURL)
	if host == "" {
		return false
	}
	if host == "localhost" || host == "127.0.0.1" || host == "0.0.0.0" || host == "::1" || host == "host.docker.internal" {
		return true
	}
	if strings.HasPrefix(host, "10.") || strings.HasPrefix(host, "192.168.") {
		return true
	}
	for i := 16; i <= 31; i++ {
		if strings.HasPrefix(host, fmt.Sprintf("172.%d.", i)) {
			return true
		}
	}
	return false
}

func normalizedURLHost(rawURL string) string {
	value := strings.ToLower(strings.TrimSpace(rawURL))
	value = strings.TrimPrefix(value, "http://")
	value = strings.TrimPrefix(value, "https://")
	if idx := strings.Index(value, "/"); idx >= 0 {
		value = value[:idx]
	}
	if idx := strings.LastIndex(value, "@"); idx >= 0 {
		value = value[idx+1:]
	}
	value = strings.Trim(value, "[]")
	if strings.Count(value, ":") == 1 {
		value = strings.SplitN(value, ":", 2)[0]
	}
	return strings.TrimSpace(value)
}

func normalizeOpenAIAPI(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "lmstudio", "lm-studio", "lm_studio", "lmstudio_rest", "lmstudio-rest", "lm_studio_rest", "native_lmstudio", "native-lmstudio":
		return "lmstudio"
	case "response", "responses", "responses_api", "openai_responses", "openai-responses":
		return "responses"
	case "chat", "chat_completion", "chat-completion", "chat_completions", "chat-completions", "completions":
		return "chat_completions"
	default:
		return ""
	}
}

func openAIAPIFromBaseURLPath(baseURL string) string {
	trimmed := strings.TrimRight(strings.ToLower(strings.TrimSpace(baseURL)), "/")
	switch {
	case strings.HasSuffix(trimmed, "/api/v1/chat"):
		return "lmstudio"
	case strings.HasSuffix(trimmed, "/responses"):
		return "responses"
	case strings.HasSuffix(trimmed, "/chat/completions"):
		return "chat_completions"
	default:
		return ""
	}
}

func sanitizeBaseURL(raw string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, raw)
	return strings.TrimSpace(cleaned)
}
