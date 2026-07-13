// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Client abstraction: provider dispatch (Anthropic vs OpenAI-compatible), stream orchestration, model detection, and token tracking across requests.
package api

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/toolparser"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const defaultMaxOutputTokens = 4096
const systemPromptDynamicBoundary = "__SYSTEM_PROMPT_DYNAMIC_BOUNDARY__"

var codexNoResponseTimeoutNS int64 = int64(60 * time.Second)
var codexNoResponseMaxRetries uint32 = 2
var codexNoResponseRetryBackoffNS int64 = int64(250 * time.Millisecond)

// Default retry configuration for high-level Client HTTP requests.
const defaultClientMaxRetries = 3
const defaultClientInitialBackoff = 500 * time.Millisecond
const defaultClientMaxBackoff = 30 * time.Second

func getCodexNoResponseTimeout() time.Duration {
	return time.Duration(atomic.LoadInt64(&codexNoResponseTimeoutNS))
}

func setCodexNoResponseTimeout(timeout time.Duration) {
	atomic.StoreInt64(&codexNoResponseTimeoutNS, int64(timeout))
}

func getCodexNoResponseMaxRetries() uint32 {
	return atomic.LoadUint32(&codexNoResponseMaxRetries)
}

func setCodexNoResponseMaxRetries(retries uint32) {
	atomic.StoreUint32(&codexNoResponseMaxRetries, retries)
}

func getCodexNoResponseRetryBackoff() time.Duration {
	return time.Duration(atomic.LoadInt64(&codexNoResponseRetryBackoffNS))
}

func setCodexNoResponseRetryBackoff(backoff time.Duration) {
	atomic.StoreInt64(&codexNoResponseRetryBackoffNS, int64(backoff))
}

// Client is the LLM API client abstraction. It handles provider-specific HTTP calls,
// streaming responses via SSE, and token usage tracking.
type Client struct {
	httpClient             *http.Client
	cfg                    *config.RuntimeConfig
	provider               config.Provider
	baseURL                string
	apiKey                 string
	apiKeyEnvironment      string
	openAIAPI              string
	authMode               string
	oauthProvider          string
	oauthTokenEnv          string
	oauthTokenPath         string
	localOpenAICompatible  bool
	vmlxAPI                bool
	goaiVLLMAPI            bool
	toolCallParser         ToolCallParserKind
	chatTemplateKwargs     map[string]interface{}
	model                  string
	effectiveContextWindow uint32
	capabilities           map[string]ModelCapabilityRegistration
}

// NewClient creates a new API client from the given runtime configuration.
func NewClient(cfg *config.RuntimeConfig) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	provider, namedProvider := resolveConfiguredProvider(cfg)
	preferLMStudioNative := shouldPreferLMStudioNativeAPI(cfg, namedProvider)
	preferVMLX := shouldPreferVMLXAPI(cfg, namedProvider)
	preferGoAIVLLM := shouldPreferGoAIVLLMAPI(cfg, namedProvider)

	model := "claude-sonnet-4-20250514" // default
	if provider == config.ProviderDeepSeek {
		model = DefaultDeepSeekModel
	}
	if preferVMLX {
		model = DefaultVMLXModel
	}
	if cfg.FeatureConfig.Model != nil && *cfg.FeatureConfig.Model != "" {
		model = *cfg.FeatureConfig.Model
	}

	baseURL := defaultBaseURL(provider)
	configHasExplicitBaseURL := false
	if preferLMStudioNative {
		baseURL = DefaultLMStudioBaseURL
	} else if preferVMLX {
		baseURL = DefaultVMLXBaseURL
	} else if preferGoAIVLLM {
		baseURL = OpenAiCompatConfigVLLM().DefaultBaseURL
	}
	if cfg.FeatureConfig.BaseURL != nil && sanitizeBaseURL(*cfg.FeatureConfig.BaseURL) != "" {
		baseURL = sanitizeBaseURL(*cfg.FeatureConfig.BaseURL)
		configHasExplicitBaseURL = true
	}
	if namedProvider != nil && sanitizeBaseURL(namedProvider.BaseURL) != "" {
		baseURL = sanitizeBaseURL(namedProvider.BaseURL)
		configHasExplicitBaseURL = true
	}
	if envBaseURL := sanitizeBaseURL(lmStudioBaseURLEnvValue()); preferLMStudioNative && envBaseURL != "" && !configHasExplicitBaseURL {
		baseURL = envBaseURL
	} else if envBaseURL := sanitizeBaseURL(vmlxBaseURLEnvValue()); preferVMLX && envBaseURL != "" && !configHasExplicitBaseURL {
		baseURL = envBaseURL
	} else if envBaseURL := sanitizeBaseURL(vllmBaseURLEnvValue()); preferGoAIVLLM && envBaseURL != "" && !configHasExplicitBaseURL {
		baseURL = envBaseURL
	} else if envBaseURL := sanitizeBaseURL(config.ProviderBaseURLEnvValue(provider)); !preferLMStudioNative && !preferVMLX && !preferGoAIVLLM && envBaseURL != "" && !configHasExplicitBaseURL {
		baseURL = envBaseURL
	}
	authSettings := resolveClientAuthSettings(cfg, provider, baseURL, namedProvider)
	if shouldUseOpenAICodexBackend(provider, baseURL, authSettings, namedProvider, cfg.FeatureConfig.DefaultProvider) {
		baseURL = openAICodexBackendBaseURL
	}
	effectiveContextWindow := resolveConfiguredEffectiveContextWindow(cfg, model)

	return &Client{
		httpClient:             newSharedHTTPClient(time.Duration(cfg.FeatureConfig.HTTPClient.TimeoutMS) * time.Millisecond),
		cfg:                    cfg,
		provider:               provider,
		baseURL:                baseURL,
		apiKey:                 authSettings.apiKey,
		apiKeyEnvironment:      authSettings.apiKeyEnvironment,
		openAIAPI:              resolveOpenAIAPI(provider, baseURL, authSettings),
		authMode:               authSettings.authMode,
		oauthProvider:          authSettings.oauthProvider,
		oauthTokenEnv:          authSettings.oauthTokenEnv,
		oauthTokenPath:         authSettings.oauthTokenPath,
		localOpenAICompatible:  authSettings.localOpenAICompatible || preferGoAIVLLM,
		vmlxAPI:                preferVMLX || authSettings.vmlxAPI,
		goaiVLLMAPI:            preferGoAIVLLM || authSettings.goaiVLLMAPI,
		toolCallParser:         resolveToolCallParserKind(authSettings.toolCallParser, namedProvider, provider, baseURL),
		chatTemplateKwargs:     authSettings.chatTemplateKwargs,
		model:                  model,
		effectiveContextWindow: effectiveContextWindow,
		capabilities:           modelCapabilityRegistrationsFromConfig(cfg.FeatureConfig.ModelCapabilities),
	}, nil
}

// Provider returns the configured provider.
func (c *Client) Provider() config.Provider { return c.provider }

// Model returns the configured model name.
func (c *Client) Model() string { return c.model }

// EffectiveContextWindow returns the configured compact/effective context window
// for the model profile, or 0 when the provider default should be used.
func (c *Client) EffectiveContextWindow() uint32 {
	if c == nil {
		return 0
	}
	return c.effectiveContextWindow
}

// Capabilities returns the resolved capability profile for the configured model.
func (c *Client) Capabilities() ModelCapabilities {
	if c == nil {
		return CapabilitiesForModel("")
	}
	caps := CapabilitiesForModelWithOverrides(c.model, c.capabilities)
	caps.Provider = providerKindFromConfig(c.provider)
	return caps
}

// SupportsCapability reports whether the configured model supports a capability.
func (c *Client) SupportsCapability(capability ModelCapability) bool {
	return c.Capabilities().Has(capability)
}

// BaseURL returns the API base URL.
func (c *Client) BaseURL() string { return c.baseURL }

// OpenAIAPI returns the OpenAI-compatible API mode for the configured provider.
func (c *Client) OpenAIAPI() string { return c.openAIAPI }

// Auth returns the configured auth mode.
func (c *Client) Auth() string { return c.authMode }

// OAuthProvider returns the configured OAuth provider alias.
func (c *Client) OAuthProvider() string { return c.oauthProvider }

// OAuthTokenEnv returns the environment variable used for OAuth bearer tokens.
func (c *Client) OAuthTokenEnv() string { return c.oauthTokenEnv }

// OAuthTokenPath returns the token file path used for OAuth auth.
func (c *Client) OAuthTokenPath() string { return c.oauthTokenPath }

// UsesLocalOpenAIResponsesAPI reports whether the client is targeting a local
// OpenAI-compatible Responses endpoint, such as LM Studio.
func (c *Client) UsesLocalOpenAIResponsesAPI() bool {
	if c == nil {
		return false
	}
	return c.usesOpenAIResponsesAPI() && !c.usesOpenAICodexBackend() && isLocalOpenAICompatibleBaseURL(c.baseURL)
}

// UsesLocalOpenAICompatibleAPI reports whether the client is targeting any local
// OpenAI-compatible endpoint. Some local providers (for example LM Studio) may
// be configured for chat-completions instead of Responses, but they still need
// local-runtime safeguards such as progress-only auto-continuation after compact
// provider-context projection.
func (c *Client) UsesLocalOpenAICompatibleAPI() bool {
	if c == nil {
		return false
	}
	if c.provider != config.ProviderOpenAI || c.usesOpenAICodexBackend() {
		return false
	}
	return c.localOpenAICompatible || isLocalOpenAICompatibleBaseURL(c.baseURL)
}

// resolveConfiguredEffectiveContextWindow implements the resolve configured effective context
// window operation.
func resolveConfiguredEffectiveContextWindow(cfg *config.RuntimeConfig, model string) uint32 {
	if cfg == nil || len(cfg.FeatureConfig.Models) == 0 {
		return 0
	}
	for _, key := range modelCapabilityKeys(model) {
		if key == "" {
			continue
		}
		if entry, ok := cfg.FeatureConfig.Models[key]; ok {
			if entry.CompactContextWindow > 0 {
				return entry.CompactContextWindow
			}
			return entry.ContextWindow
		}
	}
	for _, entry := range cfg.FeatureConfig.Models {
		if !modelRegistryEntryMatchesModel(entry, model) {
			continue
		}
		if entry.CompactContextWindow > 0 {
			return entry.CompactContextWindow
		}
		return entry.ContextWindow
	}
	return 0
}

// modelRegistryEntryMatchesModel implements the model registry entry matches model operation.
func modelRegistryEntryMatchesModel(entry config.ModelRegistryEntryConfig, model string) bool {
	needle := modelCapabilityKey(model)
	if needle == "" {
		return false
	}
	for _, candidate := range []string{entry.Model, ResolveModelAlias(entry.Model), StripRoutingPrefix(entry.Model)} {
		if modelCapabilityKey(candidate) == needle {
			return true
		}
	}
	return false
}

// modelCapabilityRegistrationsFromConfig implements the model capability registrations from
// config operation.
func modelCapabilityRegistrationsFromConfig(overrides map[string]config.ModelCapabilityOverride) map[string]ModelCapabilityRegistration {
	if len(overrides) == 0 {
		return nil
	}
	registrations := make(map[string]ModelCapabilityRegistration)
	for model, override := range overrides {
		key := modelCapabilityKey(model)
		if key == "" {
			continue
		}
		registration := ModelCapabilityRegistration{
			Provider:     providerKindFromString(override.Provider),
			Capabilities: modelCapabilitiesFromNames(override.Capabilities),
		}
		registrations[key] = registration
	}
	if len(registrations) == 0 {
		return nil
	}
	return registrations
}

type clientAuthSettings struct {
	openAIAPI             string
	apiKey                string
	apiKeyEnvironment     string
	authMode              string
	oauthProvider         string
	oauthTokenEnv         string
	oauthTokenPath        string
	localOpenAICompatible bool
	vmlxAPI               bool
	goaiVLLMAPI           bool
	toolCallParser        ToolCallParserKind
	chatTemplateKwargs    map[string]interface{}
}

// resolveConfiguredProvider implements the resolve configured provider operation.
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

// providerFromEndpointType implements the provider from endpoint type operation.
func providerFromEndpointType(value string) (config.Provider, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "anthropic", "claude":
		return config.ProviderAnthropic, true
	case "openai", "openai-compatible", "openai_compatible", "local", "lmstudio", "lm-studio", "lm_studio", "vmlx", "mlx-studio", "mlx_studio", "mlxstudio", "local-openai", "local_openai", "chatgpt", "codex", "vllm", "vllm-goai", "vllm_goai", "goai-vllm":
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

// resolveClientAuthSettings implements the resolve client auth settings operation.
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
		break
	}
	settings.finalizeProviderDefaults()
	settings.normalizeForProvider(provider)
	return settings
}

// clientAuthSettings.mergeProvider implements the merge provider operation for the
// clientAuthSettings receiver.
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
		// vLLM renders a server-side Jinja2 chat template; reasoning models (Qwen3,
		// GLM, ...) need enable_thinking to render correctly. Seed the default here
		// so vLLM works out of the box; an explicit chatTemplateKwargs below wins.
		s.ensureChatTemplateKwargs()["enable_thinking"] = true
	}
	if parser := ParseToolCallParserKind(endpoint.ToolCallParser); parser != ToolCallParserUnspecified {
		s.toolCallParser = parser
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

// ensureChatTemplateKwargs lazily allocates the chatTemplateKwargs map and returns
// it for in-place mutation.
func (s *clientAuthSettings) ensureChatTemplateKwargs() map[string]interface{} {
	if s.chatTemplateKwargs == nil {
		s.chatTemplateKwargs = make(map[string]interface{})
	}
	return s.chatTemplateKwargs
}

// clientAuthSettings.inferLMStudioFromAlias implements the infer lm studio from alias
// operation for the clientAuthSettings receiver.
func (s *clientAuthSettings) inferLMStudioFromAlias(value string) {
	if !valueLooksLMStudioNative(value) {
		return
	}
	s.localOpenAICompatible = true
	if strings.TrimSpace(s.openAIAPI) == "" {
		s.openAIAPI = "lmstudio"
	}
}

// clientAuthSettings.inferVMLXFromAlias implements the infer vmlx from alias operation for the
// clientAuthSettings receiver.
func (s *clientAuthSettings) inferVMLXFromAlias(value string) {
	if !valueLooksVMLX(value) {
		return
	}
	s.localOpenAICompatible = true
	s.vmlxAPI = true
	if strings.TrimSpace(s.openAIAPI) == "" {
		s.openAIAPI = "chat_completions"
	}
	if strings.TrimSpace(s.authMode) == "" {
		s.authMode = "none"
	}
}

// clientAuthSettings.inferVLLMFromAlias implements the infer vllm from alias operation for the
// clientAuthSettings receiver.
func (s *clientAuthSettings) inferVLLMFromAlias(value string) {
	if !valueLooksVLLM(value) {
		return
	}
	s.localOpenAICompatible = true
	if strings.TrimSpace(s.openAIAPI) == "" {
		// vLLM only supports the chat/completions endpoint, not the Responses API.
		// Using "responses" causes requests to be sent to /v1/responses which vLLM
		// does not implement, resulting in HTTP 400 errors with JSON parse failures.
		s.openAIAPI = "chat_completions"
	}
	// vLLM uses the qwen3xml structural tag parser by default, which embeds
	// tool calls as <tool_call> XML blocks in the text stream. Setting the
	// parser kind ensures the streaming path filters raw XML markup from
	// the chat conversation display while still accumulating the full text
	// for tool call extraction.
	if s.toolCallParser == ToolCallParserUnspecified {
		s.toolCallParser = ToolCallParserQwen3XML
	}
}

// clientAuthSettings.inferGoAIVLLMFromAlias implements the infer goai vllm from alias operation
// for the clientAuthSettings receiver.
func (s *clientAuthSettings) inferGoAIVLLMFromAlias(value string) {
	if !valueLooksVLLMGoAI(value) {
		return
	}
	s.inferVLLMFromAlias("vllm")
	s.goaiVLLMAPI = true
	if strings.TrimSpace(s.authMode) == "" {
		s.authMode = "none"
	}
}

// clientAuthSettings.finalizeProviderDefaults implements the finalize provider defaults
// operation for the clientAuthSettings receiver.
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

// clientAuthSettings.inferOAuthFromAlias implements the infer o auth from alias operation for
// the clientAuthSettings receiver.
func (s *clientAuthSettings) inferOAuthFromAlias(value string) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "chatgpt", "codex":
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

// resolveOpenAIAPI implements the resolve open aiapi operation.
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

var openAICodexBackendBaseURL = "https://chatgpt.com/backend-api/codex"

// CodexBackendBaseURL implements the codex backend base url operation.
func CodexBackendBaseURL() string {
	return openAICodexBackendBaseURL
}

// shouldUseOpenAICodexBackend implements the should use open ai codex backend operation.
func shouldUseOpenAICodexBackend(provider config.Provider, baseURL string, settings clientAuthSettings, named *config.ProviderEndpointConfig, defaultProvider *string) bool {
	if provider != config.ProviderOpenAI || !codexOAuthAuthSettings(settings, named, defaultProvider) {
		return false
	}
	if isLocalOpenAICompatibleBaseURL(baseURL) && (valueLooksCodexOAuth(settings.authMode) || (defaultProvider != nil && valueLooksCodexOAuth(*defaultProvider))) {
		return true
	}
	if strings.TrimSpace(baseURL) == "" || isOfficialOpenAIBaseURL(baseURL) {
		return true
	}
	return isOpenAICodexBackendBaseURL(baseURL)
}

// codexOAuthAuthSettings implements the codex o auth auth settings operation.
func codexOAuthAuthSettings(settings clientAuthSettings, named *config.ProviderEndpointConfig, defaultProvider *string) bool {
	for _, value := range []string{
		settings.authMode,
		settings.oauthProvider,
		settings.oauthTokenEnv,
		settings.oauthTokenPath,
	} {
		if valueLooksCodexOAuth(value) {
			return true
		}
	}
	if named != nil {
		for _, value := range []string{named.Type, named.Auth, named.OAuthProvider, named.OAuthTokenEnv, named.OAuthTokenPath} {
			if valueLooksCodexOAuth(value) {
				return true
			}
		}
	}
	if defaultProvider != nil && valueLooksCodexOAuth(*defaultProvider) {
		return true
	}
	return false
}

// valueLooksCodexOAuth implements the value looks codex o auth operation.
func valueLooksCodexOAuth(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "codex", "chatgpt", "openai-codex", "openai_codex":
		return true
	default:
		return false
	}
}

// valueLooksLocalOpenAICompatible implements the value looks local open ai compatible operation.
func valueLooksLocalOpenAICompatible(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "local", "lmstudio", "lm-studio", "lm_studio", "vllm", "vllm-local", "vllm_local", "vmlx", "mlx-studio", "mlx_studio", "mlxstudio", "local-openai", "local_openai", "openai-compatible", "openai_compatible":
		return true
	default:
		return false
	}
}

// valueLooksVLLM implements the value looks vllm operation.
func valueLooksVLLM(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "vllm", "vllm-local", "vllm_local":
		return true
	default:
		return false
	}
}

// valueLooksVLLMGoAI implements the value looks vllm go ai operation.
func valueLooksVLLMGoAI(value string) bool {
	normalized := strings.NewReplacer("_", "-", " ", "-").Replace(strings.ToLower(strings.TrimSpace(value)))
	for strings.Contains(normalized, "--") {
		normalized = strings.ReplaceAll(normalized, "--", "-")
	}
	switch strings.Trim(normalized, "-") {
	case "vllm-goai", "goai-vllm":
		return true
	default:
		return false
	}
}

// shouldPreferGoAIVLLMAPI reports whether the runtime config selects the goai-backed vLLM adapter.
func shouldPreferGoAIVLLMAPI(cfg *config.RuntimeConfig, named *config.ProviderEndpointConfig) bool {
	if named != nil && valueLooksVLLMGoAI(named.Type) {
		return true
	}
	if cfg != nil && cfg.FeatureConfig.DefaultProvider != nil && valueLooksVLLMGoAI(*cfg.FeatureConfig.DefaultProvider) {
		return true
	}
	return false
}

func vllmBaseURLEnvValue() string {
	return strings.TrimSpace(os.Getenv("VLLM_BASE_URL"))
}

// isOpenAICodexBackendBaseURL implements the is open ai codex backend base url operation.
func isOpenAICodexBackendBaseURL(baseURL string) bool {
	normalized := strings.TrimRight(strings.ToLower(strings.TrimSpace(baseURL)), "/")
	if normalized != "" && normalized == strings.TrimRight(strings.ToLower(strings.TrimSpace(openAICodexBackendBaseURL)), "/") {
		return true
	}
	return normalized == "https://chatgpt.com/backend-api" ||
		normalized == "https://chatgpt.com/backend-api/codex" ||
		normalized == "https://chat.openai.com/backend-api" ||
		normalized == "https://chat.openai.com/backend-api/codex"
}

// isLocalOpenAICompatibleBaseURL implements the is local open ai compatible base url operation.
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

// normalizedURLHost implements the normalized url host operation.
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

// normalizeOpenAIAPI implements the normalize open aiapi operation.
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

// openAIAPIFromBaseURLPath implements the open aiapi from base url path operation.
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

// modelCapabilitiesFromNames implements the model capabilities from names operation.
func modelCapabilitiesFromNames(names []string) []ModelCapability {
	capabilities := make([]ModelCapability, 0, len(names))
	for _, name := range names {
		if capability, ok := ParseModelCapability(name); ok {
			capabilities = append(capabilities, capability)
		}
	}
	return capabilities
}

// providerKindFromString implements the provider kind from string operation.
func providerKindFromString(provider string) ProviderKind {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "anthropic", "claude":
		return ProviderAnthropic
	case "xai", "grok":
		return ProviderXAI
	case "deepseek", "deep-seek", "deep_seek":
		return ProviderDeepSeek
	case "zai", "z.ai", "z-ai", "z_ai", "bigmodel", "bigmodel.cn", "glm":
		return ProviderZAI
	case "openai", "dashscope", "openai-compatible", "openai_compatible", "vmlx", "mlx-studio", "mlx_studio", "mlxstudio", "vllm":
		return ProviderOpenAI
	default:
		return ProviderUnknown
	}
}

// providerKindFromConfig implements the provider kind from config operation.
func providerKindFromConfig(provider config.Provider) ProviderKind {
	switch provider {
	case config.ProviderAnthropic:
		return ProviderAnthropic
	case config.ProviderXAI:
		return ProviderXAI
	case config.ProviderOpenAI, config.ProviderDashScope:
		return ProviderOpenAI
	case config.ProviderDeepSeek:
		return ProviderDeepSeek
	case config.ProviderZAI:
		return ProviderZAI
	default:
		return ProviderUnknown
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

// CheckHealth verifies that the configured provider endpoint is reachable.
// It uses the provider's models endpoint so startup health checks do not spend
// generation tokens.
func (c *Client) CheckHealth(ctx context.Context) error {
	if c == nil {
		return fmt.Errorf("api client is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if c.usesOpenAICodexBackend() {
		if c.providerBearerToken() == "" {
			return fmt.Errorf("provider health check failed: Codex OAuth token is not available")
		}
		return nil
	}

	endpoint := c.providerModelsEndpoint()
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return err
	}

	switch c.provider {
	case config.ProviderAnthropic:
		req.Header.Set("anthropic-version", "2023-06-01")
		if apiKey := c.providerAPIKey(); apiKey != "" {
			req.Header.Set("x-api-key", apiKey)
		} else if auth, authErr := AuthSourceFromEnvOrSaved(); authErr == nil && auth != nil {
			auth.ApplyHeaders(req)
		}
	default:
		if bearer := c.providerBearerToken(); bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}

	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if shouldRetryProviderModelsWithClientVersion(resp.StatusCode, bodyBytes, endpoint) {
		retryReq, retryErr := http.NewRequestWithContext(ctx, "GET", endpointWithClientVersion(endpoint), nil)
		if retryErr != nil {
			return retryErr
		}
		c.applyProviderModelListHeaders(retryReq)
		retryResp, retryErr := c.httpClient.Do(retryReq)
		if retryErr != nil {
			return retryErr
		}
		defer retryResp.Body.Close()
		if retryResp.StatusCode >= 200 && retryResp.StatusCode < 300 {
			return nil
		}
		retryBodyBytes, _ := io.ReadAll(io.LimitReader(retryResp.Body, 512))
		retryBody := strings.TrimSpace(string(retryBodyBytes))
		if retryBody != "" {
			return fmt.Errorf("provider health check failed: HTTP %d: %s", retryResp.StatusCode, retryBody)
		}
		return fmt.Errorf("provider health check failed: HTTP %d", retryResp.StatusCode)
	}
	body := strings.TrimSpace(string(bodyBytes))
	if body != "" {
		return fmt.Errorf("provider health check failed: HTTP %d: %s", resp.StatusCode, body)
	}
	return fmt.Errorf("provider health check failed: HTTP %d", resp.StatusCode)
}

// SendMessage sends a message to the LLM and streams back events via the provided channel.
// The caller must drain the channel until it is closed.
func (c *Client) SendMessage(ctx context.Context, messages []types.ConversationMessage, opts SendOptions) (<-chan types.AssistantEvent, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	events := make(chan types.AssistantEvent, 64)

	go func() {
		defer close(events)

		model := c.model
		if opts.Model != "" {
			model = opts.Model
		}

		if c.goaiVLLMAPI {
			goaiOpts := opts
			if goaiOpts.Model == "" {
				goaiOpts.Model = model
			}
			ch, err := c.streamGoAIVLLMOrFallback(ctx, messages, goaiOpts)
			if err != nil {
				events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("API error: %v", err)}
				return
			}
			for event := range ch {
				events <- event
			}
			return
		}

		if c.provider == config.ProviderDeepSeek {
			deepSeekOpts := opts
			if deepSeekOpts.Model == "" {
				deepSeekOpts.Model = model
			}
			preflightReq := &MessageRequest{
				Model:                  model,
				MaxTokens:              uint32(effectiveMaxTokens(opts.MaxTokens)),
				Messages:               messagesToInputMessages(messages),
				EffectiveContextWindow: opts.EffectiveContextWindow,
			}
			if opts.SystemPrompt != "" {
				preflightReq.System = &opts.SystemPrompt
			}
			if err := PreflightMessageRequest(preflightReq); err != nil {
				events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("preflight check failed: %v", err)}
				return
			}
			ch, err := c.deepSeekClient().StreamMessage(messages, deepSeekOpts)
			if err != nil {
				events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("API error: %v", err)}
				return
			}
			for event := range ch {
				events <- event
			}
			return
		}

		reqBody, err := c.buildRequest(messages, opts)
		if err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("build request: %v", err)}
			return
		}

		// Preflight check: estimate input tokens and reject if context window would be exceeded.
		// This mirrors Rust's provider-level preflight_message_request() call inside
		// AnthropicClient::send_message / stream_message before the HTTP request.
		preflightReq := &MessageRequest{
			Model:                  model,
			MaxTokens:              uint32(effectiveMaxTokens(opts.MaxTokens)),
			EffectiveContextWindow: opts.EffectiveContextWindow,
		}
		switch {
		case c.usesLMStudioAPI():
			if opts.SystemPrompt != "" {
				preflightReq.System = &opts.SystemPrompt
			}
			preflightReq.Messages = messagesToInputMessages(messages)
		case c.provider == config.ProviderAnthropic:
			if opts.SystemPrompt != "" {
				preflightReq.System = &opts.SystemPrompt
			}
			preflightReq.Messages = messagesToInputMessages(messages)
		default:
			// For OpenAI-compatible providers, send a single leading system
			// message. vLLM rejects system-role messages anywhere else in the
			// chat history.
			preflightSystemPrompt := mergeOpenAICompatibleSystemPrompts(opts.SystemPrompt, historySystemPromptFromMessages(messages))
			if preflightSystemPrompt != "" {
				sysMsg := InputMessage{
					Role:    "system",
					Content: []InputContentBlock{{Type: "text", Text: &preflightSystemPrompt}},
				}
				inputMessages := make([]InputMessage, 0, len(messages)+1)
				inputMessages = append(inputMessages, sysMsg)
				for _, msg := range messages {
					if msg.Role == types.MessageRoleSystem {
						continue
					}
					inputMessages = append(inputMessages, conversationToInputMessage(msg))
				}
				preflightReq.Messages = inputMessages
			} else {
				preflightReq.Messages = messagesToInputMessages(messages)
			}
		}

		if err := PreflightMessageRequest(preflightReq); err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("preflight check failed: %v", err)}
			return
		}

		var resp *http.Response
		switch {
		case c.provider == config.ProviderAnthropic:
			resp, err = c.doAnthropicRequest(ctx, reqBody)
		case c.usesLMStudioAPI():
			resp, err = c.doLMStudioChatRequest(ctx, reqBody)
		case c.usesOpenAICodexBackend():
			resp, err = c.doOpenAICodexBackendRequestWithNoResponseRetry(ctx, reqBody)
		default:
			resp, err = c.doOpenAICompatibleRequest(ctx, reqBody)
		}

		if err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("API error: %v", err)}
			return
		}
		if resp.StatusCode >= 500 && c.provider != config.ProviderAnthropic && len(opts.Tools) > 0 {
			originalStatus := resp.StatusCode
			bodyBytes, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			for _, fallbackTools := range openAICompatibleFallbackToolSets(messages, opts.Tools) {
				if len(fallbackTools) == 0 || len(fallbackTools) >= len(opts.Tools) {
					continue
				}
				fallbackOpts := opts
				fallbackOpts.Tools = fallbackTools
				for _, fallbackStream := range []bool{true, false} {
					reqBody, err = c.buildRequestWithStream(messages, fallbackOpts, fallbackStream)
					if err != nil {
						continue
					}
					fallbackResp, fallbackErr := c.doOpenAICompatibleRequest(ctx, reqBody)
					if fallbackErr == nil && fallbackResp != nil && fallbackResp.StatusCode < 500 {
						resp = fallbackResp
						goto handleResponse
					}
					if fallbackResp != nil {
						fallbackResp.Body.Close()
					}
				}
			}
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("HTTP %d: %s", originalStatus, string(bodyBytes))}
			return
		}

	handleResponse:
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			bodyBytes, _ := io.ReadAll(resp.Body)
			events <- types.AssistantEvent{Type: "error", TextDelta: c.providerModelSelectionError(ctx, resp.StatusCode, bodyBytes, model)}
			return
		}

		switch {
		case c.provider == config.ProviderAnthropic:
			c.streamAnthropicResponse(ctx, events, resp.Body)
		case c.usesLMStudioAPI():
			c.streamLMStudioChatResponse(ctx, events, resp.Body)
		default:
			c.streamOpenAICompatibleResponse(ctx, events, resp.Body)
		}

		events <- types.NewMessageStopEvent()
	}()

	return events, nil
}

// GenerateText sends a non-streaming request and returns the concatenated text.
// Use this for short internal planning prompts where an empty or malformed SSE
// stream should not prevent providers that support normal chat completions from
// answering.
func (c *Client) GenerateText(ctx context.Context, messages []types.ConversationMessage, opts SendOptions) (string, error) {
	if c == nil {
		return "", fmt.Errorf("api client is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	model := c.model
	if opts.Model != "" {
		model = opts.Model
	}
	if c.provider == config.ProviderDeepSeek {
		deepSeekOpts := opts
		if deepSeekOpts.Model == "" {
			deepSeekOpts.Model = model
		}
		events, err := c.deepSeekClient().SendMessage(messages, deepSeekOpts)
		if err != nil {
			return "", err
		}
		return textFromAssistantTextEvents(events), nil
	}

	reqBody, err := c.buildRequestWithStream(messages, opts, false)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	preflightReq := &MessageRequest{
		Model:                  model,
		MaxTokens:              uint32(effectiveMaxTokens(opts.MaxTokens)),
		EffectiveContextWindow: opts.EffectiveContextWindow,
	}
	switch {
	case c.usesLMStudioAPI():
		if opts.SystemPrompt != "" {
			preflightReq.System = &opts.SystemPrompt
		}
		preflightReq.Messages = messagesToInputMessages(messages)
	case c.provider == config.ProviderAnthropic:
		if opts.SystemPrompt != "" {
			preflightReq.System = &opts.SystemPrompt
		}
		preflightReq.Messages = messagesToInputMessages(messages)
	default:
		preflightSystemPrompt := mergeOpenAICompatibleSystemPrompts(opts.SystemPrompt, historySystemPromptFromMessages(messages))
		if preflightSystemPrompt != "" {
			sysMsg := InputMessage{
				Role:    "system",
				Content: []InputContentBlock{{Type: "text", Text: &preflightSystemPrompt}},
			}
			inputMessages := make([]InputMessage, 0, len(messages)+1)
			inputMessages = append(inputMessages, sysMsg)
			for _, msg := range messages {
				if msg.Role == types.MessageRoleSystem {
					continue
				}
				inputMessages = append(inputMessages, conversationToInputMessage(msg))
			}
			preflightReq.Messages = inputMessages
		} else {
			preflightReq.Messages = messagesToInputMessages(messages)
		}
	}
	if err := PreflightMessageRequest(preflightReq); err != nil {
		return "", fmt.Errorf("preflight check failed: %w", err)
	}

	var resp *http.Response
	switch {
	case c.provider == config.ProviderAnthropic:
		resp, err = c.doAnthropicRequest(ctx, reqBody)
	case c.usesLMStudioAPI():
		resp, err = c.doLMStudioChatRequest(ctx, reqBody)
	default:
		resp, err = c.doOpenAICompatibleRequest(ctx, reqBody)
	}
	if err != nil {
		return "", fmt.Errorf("API error: %w", err)
	}
	defer resp.Body.Close()
	bodyBytes, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return "", readErr
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("%s", c.providerModelSelectionError(ctx, resp.StatusCode, bodyBytes, model))
	}
	if isSSEPayload(resp.Header.Get("Content-Type"), bodyBytes) {
		return textFromStreamingPayload(bodyBytes)
	}
	switch c.provider {
	case config.ProviderAnthropic:
		return textFromAnthropicMessageResponse(bodyBytes)
	default:
		if c.usesLMStudioAPI() {
			return textFromLMStudioChatResponse(bodyBytes)
		}
		if c.usesOpenAIResponsesAPI() {
			return textFromOpenAIResponsesResponse(bodyBytes)
		}
		events, err := parseChatCompletionResponse(string(bodyBytes), opts.MaxTokens)
		if err != nil {
			return "", err
		}
		return textFromAssistantEvents(events), nil
	}
}

func (c *Client) deepSeekClient() *DeepSeekClient {
	client := NewDeepSeekClient(c.providerBearerToken()).WithBaseURL(c.baseURL)
	client.WithHTTPClient(c.httpClient)
	return client
}

// isSSEPayload implements the is sse payload operation.
func isSSEPayload(contentType string, body []byte) bool {
	if strings.Contains(strings.ToLower(contentType), "text/event-stream") {
		return true
	}
	return strings.HasPrefix(strings.TrimSpace(string(body)), "data:")
}

// forEachStreamLine reads provider streams without bufio.Scanner's token limit;
// large tool-call argument frames can legitimately exceed 1 MiB.
func forEachStreamLine(r io.Reader, handle func(string) (bool, error)) error {
	reader := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")
			cont, handleErr := handle(line)
			if handleErr != nil {
				return handleErr
			}
			if !cont {
				return nil
			}
		}
		if err != nil {
			if isCleanStreamEOF(err) {
				return nil
			}
			return err
		}
	}
}

func isCleanStreamEOF(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	return isCleanStreamEOFText(err.Error())
}

func isCleanStreamEOFText(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	lower := strings.ToLower(text)
	return lower == "eof" ||
		lower == "unexpected eof" ||
		strings.HasSuffix(lower, ": eof") ||
		strings.HasSuffix(lower, ": unexpected eof") ||
		strings.Contains(lower, "unexpected eof while")
}

// textFromStreamingPayload implements the text from streaming payload operation.
func textFromStreamingPayload(body []byte) (string, error) {
	var out strings.Builder
	var dataLines []string
	var parseErr error
	flush := func() error {
		if len(dataLines) == 0 {
			return nil
		}
		payload := strings.TrimSpace(strings.Join(dataLines, "\n"))
		dataLines = nil
		if payload == "" || payload == "[DONE]" {
			return nil
		}
		text, err := textFromStreamingJSONFrame(payload)
		if err != nil {
			return err
		}
		out.WriteString(text)
		return nil
	}

	if err := forEachStreamLine(bytes.NewReader(body), func(line string) (bool, error) {
		if strings.TrimSpace(line) == "" {
			if err := flush(); err != nil {
				parseErr = err
				return false, nil
			}
			return true, nil
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
		return true, nil
	}); err != nil {
		return "", fmt.Errorf("stream error: %w", err)
	}
	if parseErr != nil {
		return "", parseErr
	}
	if err := flush(); err != nil {
		return "", err
	}
	return out.String(), nil
}

// textFromStreamingJSONFrame implements the text from streaming json frame operation.
func textFromStreamingJSONFrame(payload string) (string, error) {
	var frame map[string]interface{}
	if err := json.Unmarshal([]byte(payload), &frame); err != nil {
		return "", fmt.Errorf("SSE parse error: %w", err)
	}
	if message := providerErrorMessage(frame["error"]); message != "" {
		return "", fmt.Errorf("provider stream error: %s", message)
	}

	eventType, _ := frame["type"].(string)
	switch eventType {
	case "error":
		if message := providerErrorMessage(frame); message != "" {
			return "", fmt.Errorf("provider stream error: %s", message)
		}
		return "", fmt.Errorf("provider stream error")
	case "message.delta":
		return textFromUntypedProviderContent(frame["content"]), nil
	case "chat.end":
		return textFromLMStudioChatResult(frame["result"]), nil
	case "response.failed", "response.incomplete":
		if response, ok := frame["response"].(map[string]interface{}); ok {
			if message := openAIResponsesFailureMessage(response); message != "" {
				return "", fmt.Errorf("provider stream error: %s", message)
			}
		}
		if eventType == "response.incomplete" {
			return "", fmt.Errorf("provider stream error: response incomplete")
		}
		return "", fmt.Errorf("provider stream error: response failed")
	case "content_block_delta":
		if delta, ok := frame["delta"].(map[string]interface{}); ok {
			return textFromUntypedProviderContent(delta["text"]), nil
		}
	case "response.output_text.delta", "response.text.delta", "response.refusal.delta":
		return textFromUntypedProviderContent(frame["delta"]), nil
	}

	var out strings.Builder
	if choices, ok := frame["choices"].([]interface{}); ok {
		for _, item := range choices {
			choice, _ := item.(map[string]interface{})
			if delta, ok := choice["delta"].(map[string]interface{}); ok {
				out.WriteString(textFromUntypedProviderContent(delta["content"]))
				out.WriteString(textFromUntypedProviderContent(delta["text"]))
			}
			if message, ok := choice["message"].(map[string]interface{}); ok {
				content := textFromUntypedProviderContent(message["content"])
				if content == "" {
					content = questionFromReasoningContent(textFromUntypedProviderContent(message["reasoning_content"]))
				}
				out.WriteString(content)
			}
		}
	}
	if delta, ok := frame["delta"].(map[string]interface{}); ok {
		out.WriteString(textFromUntypedProviderContent(delta["text"]))
		out.WriteString(textFromUntypedProviderContent(delta["content"]))
	}
	out.WriteString(textFromUntypedProviderContent(frame["delta"]))
	out.WriteString(textFromUntypedProviderContent(frame["text"]))
	out.WriteString(textFromUntypedProviderContent(frame["content"]))
	return out.String(), nil
}

// providerErrorMessage implements the provider error message operation.
func providerErrorMessage(value interface{}) string {
	switch errValue := value.(type) {
	case string:
		return strings.TrimSpace(errValue)
	case map[string]interface{}:
		for _, key := range []string{"message", "error", "detail"} {
			if text := textFromUntypedProviderContent(errValue[key]); text != "" {
				return text
			}
		}
	}
	return ""
}

// textFromUntypedProviderContent implements the text from untyped provider content operation.
func textFromUntypedProviderContent(value interface{}) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case []interface{}:
		var out strings.Builder
		for _, item := range v {
			out.WriteString(textFromUntypedProviderContent(item))
		}
		return out.String()
	case map[string]interface{}:
		for _, key := range []string{"text", "content", "delta", "refusal"} {
			if text := textFromUntypedProviderContent(v[key]); text != "" {
				return text
			}
		}
	}
	return ""
}

// questionFromReasoningContent implements the question from reasoning content operation.
func questionFromReasoningContent(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	lines := strings.Split(value, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := cleanReasoningQuestionLine(lines[i])
		if line != "" {
			return line
		}
	}
	return ""
}

// cleanReasoningQuestionLine implements the clean reasoning question line operation.
func cleanReasoningQuestionLine(line string) string {
	line = strings.TrimSpace(line)
	if line == "" || !strings.Contains(line, "?") {
		return ""
	}
	line = strings.TrimPrefix(line, "*")
	line = strings.TrimSpace(line)
	if idx := strings.LastIndex(line, ":"); idx >= 0 && strings.Contains(line[idx+1:], "?") {
		line = strings.TrimSpace(line[idx+1:])
	}
	line = strings.Trim(line, "\"'`*_ ")
	if idx := strings.Index(line, "?"); idx >= 0 {
		line = strings.TrimSpace(line[:idx+1])
	}
	if len([]rune(line)) < 8 {
		return ""
	}
	return line
}

// textFromAnthropicMessageResponse implements the text from anthropic message response operation.
func textFromAnthropicMessageResponse(body []byte) (string, error) {
	var resp MessageResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}
	var out strings.Builder
	for _, block := range resp.Content {
		if block.Text != nil {
			out.WriteString(*block.Text)
		}
	}
	return out.String(), nil
}

// textFromOpenAIResponsesResponse implements the text from open ai responses response operation.
func textFromOpenAIResponsesResponse(body []byte) (string, error) {
	payload, err := openAIResponsesPayloadFromBody(body)
	if err != nil {
		return "", err
	}
	payloadBody, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}
	var resp struct {
		OutputText string `json:"output_text"`
		Output     []struct {
			Type    string `json:"type"`
			Content []struct {
				Type    string `json:"type"`
				Text    string `json:"text"`
				Refusal string `json:"refusal"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(payloadBody, &resp); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}
	if strings.TrimSpace(resp.OutputText) != "" {
		return resp.OutputText, nil
	}
	var out strings.Builder
	for _, item := range resp.Output {
		if item.Type != "" && item.Type != "message" {
			continue
		}
		for _, content := range item.Content {
			if content.Text != "" && (content.Type == "" || content.Type == "output_text" || content.Type == "text") {
				out.WriteString(content.Text)
			}
			if content.Refusal != "" && content.Type == "refusal" {
				out.WriteString(content.Refusal)
			}
		}
	}
	return out.String(), nil
}

// openAIResponsesPayloadFromBody implements the open ai responses payload from body operation.
func openAIResponsesPayloadFromBody(body []byte) (map[string]interface{}, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	if message := providerErrorMessage(payload["error"]); message != "" {
		return nil, fmt.Errorf("provider response error: %s", message)
	}
	if response, ok := payload["response"].(map[string]interface{}); ok {
		payload = response
		if message := providerErrorMessage(payload["error"]); message != "" {
			return nil, fmt.Errorf("provider response error: %s", message)
		}
	}
	if message := openAIResponsesFailureMessage(payload); message != "" {
		return nil, fmt.Errorf("provider response error: %s", message)
	}
	return payload, nil
}

// textFromAssistantEvents implements the text from assistant events operation.
func textFromAssistantEvents(events []types.AssistantEvent) string {
	return textFromAssistantTextEvents(events)
}

func textFromAssistantTextEvents(events []types.AssistantEvent) string {
	var out strings.Builder
	for _, event := range events {
		if event.Type == types.EventTextDelta && event.TextDelta != "" {
			out.WriteString(event.TextDelta)
		}
	}
	return out.String()
}

// buildRequest constructs the JSON request body for the configured provider.
func (c *Client) buildRequest(messages []types.ConversationMessage, opts SendOptions) ([]byte, error) {
	return c.buildRequestWithStream(messages, opts, true)
}

// Client.buildRequestWithStream implements the build request with stream operation for the
// Client receiver.
func (c *Client) buildRequestWithStream(messages []types.ConversationMessage, opts SendOptions, stream bool) ([]byte, error) {
	model := c.model
	if opts.Model != "" {
		model = opts.Model
	}
	maxTokens := effectiveMaxTokens(opts.MaxTokens)
	if c.usesLMStudioAPI() {
		return c.buildLMStudioChatRequest(messages, opts, model, maxTokens, stream)
	}
	if c.provider != config.ProviderAnthropic && c.usesOpenAIResponsesAPI() {
		return c.buildOpenAIResponsesRequest(messages, opts, model, maxTokens, stream)
	}
	reqBody := map[string]interface{}{
		"model":      model,
		"max_tokens": maxTokens,
		"stream":     stream,
	}

	if opts.Temperature != nil {
		reqBody["temperature"] = *opts.Temperature
	}

	if len(opts.StopSequences) > 0 {
		reqBody["stop_sequences"] = opts.StopSequences
	}

	switch c.provider {
	case config.ProviderAnthropic:
		reqBody["system"] = opts.SystemPrompt
		reqBody["messages"] = messagesToInputMessages(messages)
		if len(opts.Tools) > 0 {
			reqBody["tools"] = opts.Tools
		}
		if opts.ToolChoice != nil {
			reqBody["tool_choice"] = opts.ToolChoice
		}
		// Anthropic supports top_p. Frequency/presence penalty are not part
		// of the Anthropic Messages API and are intentionally not emitted.
		if opts.TopP != nil {
			reqBody["top_p"] = *opts.TopP
		}
	default:
		// OpenAI-compatible APIs expect chat-completions messages, not the
		// internal session shape.
		wireModel := stripRoutingPrefix(model)
		delete(reqBody, "max_tokens")
		maxTokensKey := "max_tokens"
		if strings.HasPrefix(wireModel, "gpt-5") {
			maxTokensKey = "max_completion_tokens"
		}
		reqBody["model"] = wireModel
		reqBody[maxTokensKey] = maxTokens
		var msgArray []map[string]interface{}
		baseSystemPrompt := mergeOpenAICompatibleSystemPrompts(opts.SystemPrompt, historySystemPromptFromMessages(messages))
		systemPrompt := openAICompatibleSystemPrompt(baseSystemPrompt, opts.Tools, c.shouldUsePromptBasedOpenAICompatibleTools())
		if systemPrompt != "" {
			msgArray = append(msgArray, map[string]interface{}{
				"role":    "system",
				"content": systemPrompt,
			})
		}
		for _, msg := range messages {
			// Skip system-role messages from the conversation history.
			// The effective system prompt (opts.SystemPrompt) is already
			// prepended above, and vLLM and other OpenAI-compatible servers
			// reject requests that contain more than one system message or a
			// system message that does not appear at index 0.
			if msg.Role == types.MessageRoleSystem {
				continue
			}
			msgArray = append(msgArray, translateMessage(&msg, wireModel)...)
		}
		msgArray = sanitizeToolMessagePairing(msgArray)
		if c.localOpenAICompatible || isLocalOpenAICompatibleBaseURL(c.baseURL) {
			msgArray = ensureOpenAICompatibleUserQuery(msgArray)
		}
		// Final guard for vLLM/OpenAI-compatible chat templates: queued
		// continuations and compatibility rewrites can leave a system message after
		// the latest user prompt. vLLM rejects that exact shape with "System message
		// must be at the beginning.", so collapse every system message into one
		// leading system message after all message-level rewrites have run.
		msgArray = normalizeOpenAIChatSystemMessageOrdering(msgArray)
		reqBody["messages"] = msgArray
		if len(opts.Tools) > 0 && !c.shouldUsePromptBasedOpenAICompatibleTools() {
			reqBody["tools"] = openAICompatibleTools(opts.Tools)
		}
		if opts.ToolChoice != nil && !c.shouldUsePromptBasedOpenAICompatibleTools() && shouldSendOpenAICompatibleToolChoice(c) {
			reqBody["tool_choice"] = openAICompatibleToolChoice(opts.ToolChoice)
		}
		if effort := normalizeReasoningEffort(opts.ReasoningEffort); effort != "" && isReasoningModel(wireModel) {
			reqBody["reasoning_effort"] = effort
		}
		// Sampling parameters that reduce repetition. top_p is gated on
		// non-reasoning models (matching temperature above); frequency and
		// presence penalty are safe on reasoning models and directly
		// counteract the token/phrase repetition the loop breaker guards.
		if opts.TopP != nil && !isReasoningModel(wireModel) {
			reqBody["top_p"] = *opts.TopP
		}
		if opts.FrequencyPenalty != nil {
			reqBody["frequency_penalty"] = *opts.FrequencyPenalty
		}
		if opts.PresencePenalty != nil {
			reqBody["presence_penalty"] = *opts.PresencePenalty
		}
		if stream && c.provider == config.ProviderOpenAI && !c.localOpenAICompatible && !isLocalOpenAICompatibleBaseURL(c.baseURL) {
			reqBody["stream_options"] = map[string]interface{}{"include_usage": true}
		}
		if c.provider == config.ProviderOpenAI && !c.usesOpenAICodexBackend() && !c.localOpenAICompatible && !isLocalOpenAICompatibleBaseURL(c.baseURL) {
			reqBody["prompt_cache_key"] = openAIPromptCacheKey("chat_completions", wireModel, opts.SystemPrompt, opts.Tools)
		}
		// chat_template_kwargs is consumed by vLLM (and compatible servers) to render
		// the server-side Jinja2 chat template. Only emit it for local/vLLM-style
		// endpoints so we never send the field to hosted OpenAI, which would reject
		// it. Nemotron-class models additionally require force_nonempty_content.
		if (c.localOpenAICompatible || c.goaiVLLMAPI || isLocalOpenAICompatibleBaseURL(c.baseURL)) && len(c.chatTemplateKwargs) > 0 {
			kwargs := cloneStringKeyedMap(c.chatTemplateKwargs)
			if isNemotronModel(wireModel) {
				if _, ok := kwargs["enable_thinking"]; !ok {
					kwargs["enable_thinking"] = true
				}
				if _, ok := kwargs["force_nonempty_content"]; !ok {
					kwargs["force_nonempty_content"] = true
				}
			}
			reqBody["chat_template_kwargs"] = kwargs
		}
	}

	return json.Marshal(reqBody)
}

// cloneStringKeyedMap returns a shallow defensive copy of a map[string]interface{}
// so callers can mutate the copy (e.g. to inject Nemotron defaults) without touching
// the shared Client field. Nil input returns nil.
func cloneStringKeyedMap(in map[string]interface{}) map[string]interface{} {
	if in == nil {
		return nil
	}
	out := make(map[string]interface{}, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func shouldSendOpenAICompatibleToolChoice(c *Client) bool {
	if c == nil {
		return true
	}
	// vLLM and other local OpenAI-compatible chat endpoints can reject otherwise
	// valid streaming tool requests with provider-side template errors such as
	// "list index out of range" when tool_choice is present. Omitting the field
	// preserves the default "auto" behavior for these servers while keeping the
	// stricter field for hosted OpenAI-compatible providers.
	return !c.UsesLocalOpenAICompatibleAPI()
}

func (c *Client) shouldUsePromptBasedOpenAICompatibleTools() bool {
	if c == nil {
		return false
	}
	// vLLM and other local OpenAI-compatible chat-completions servers commonly
	// enable provider-side automatic tool parsing when the OpenAI `tools` field is
	// present. Even when the client parser is configured as `auto`, local/proxied
	// vLLM can fail the request before streaming starts with Python JSON parser
	// errors such as "Extra data: line 1 column ...". Prefer prompt-described
	// tool schemas for local OpenAI-compatible chat endpoints so the server never
	// receives structured `tools`/`tool_choice` fields.
	if c.usesOpenAIChatCompletionsAPI() && c.localOpenAICompatible {
		return true
	}
	if len(c.toolCallParser) == 0 || c.toolCallParser == ToolCallParserDisabled || c.toolCallParser == ToolCallParserAuto || c.toolCallParser == ToolCallParserUnspecified {
		return false
	}
	// For explicitly configured embedded-call parsers, also avoid server-side
	// tool parsing for remote/proxied OpenAI-compatible endpoints. URL locality is
	// not a reliable signal because users often reach vLLM through a proxy.
	return c.usesOpenAIChatCompletionsAPI() && isEmbeddedOpenAICompatibleToolParser(c.toolCallParser)
}

func isEmbeddedOpenAICompatibleToolParser(parser ToolCallParserKind) bool {
	switch parser {
	case ToolCallParserDisabled, ToolCallParserAuto, ToolCallParserUnspecified, ToolCallParserOpenAI:
		return false
	default:
		return parser != ""
	}
}

func (c *Client) usesLocalOpenAIResponsesPayloadCompatibilityMode() bool {
	return c != nil && c.usesOpenAIResponsesAPI() && c.localOpenAICompatible && !c.usesOpenAICodexBackend() && strings.TrimSpace(c.oauthProvider) == "" && strings.ToLower(strings.TrimSpace(c.authMode)) != "oauth"
}

func (c *Client) shouldUsePromptBasedOpenAIResponsesTools() bool {
	if c == nil || len(c.toolCallParser) == 0 || c.toolCallParser == ToolCallParserDisabled || c.toolCallParser == ToolCallParserAuto || c.toolCallParser == ToolCallParserUnspecified {
		return false
	}
	// vLLM's /responses compatibility can route supplied `tools` through the
	// same server-side tool parser used by chat-completions. For qwen3xml and
	// similar text-embedded tool-call formats, provider-side JSON parsing can fail
	// with "Extra data" before streaming starts. Keep the Responses transport, but
	// prompt the tool schema in instructions and let the client parse embedded
	// tool calls locally.
	return c.usesOpenAIResponsesAPI() && (c.UsesLocalOpenAICompatibleAPI() || isEmbeddedOpenAICompatibleToolParser(c.toolCallParser))
}

func openAICompatibleSystemPrompt(systemPrompt string, tools []ToolDef, promptBasedTools bool) string {
	if !promptBasedTools || len(tools) == 0 {
		return systemPrompt
	}
	toolPrompt := promptBasedToolInstructions(tools)
	if strings.TrimSpace(systemPrompt) == "" {
		return toolPrompt
	}
	return strings.TrimRight(systemPrompt, "\n") + "\n\n" + toolPrompt
}

func promptBasedToolInstructions(tools []ToolDef) string {
	type promptTool struct {
		Name        string                 `json:"name"`
		Description string                 `json:"description,omitempty"`
		InputSchema map[string]interface{} `json:"input_schema"`
	}
	promptTools := make([]promptTool, 0, len(tools))
	for _, tool := range tools {
		desc := ""
		if tool.Description != nil {
			desc = *tool.Description
		}
		// Do not embed ToolDef.InputSchema as json.RawMessage here. If a custom or
		// MCP-provided tool schema is malformed, json.Marshal on RawMessage fails and
		// the entire tool instruction block becomes [], which makes prompt-based
		// vLLM tool calling unreliable. normalizeOpenAIParameters already degrades
		// malformed schemas to a valid object schema, matching the wire `tools`
		// conversion path.
		promptTools = append(promptTools, promptTool{Name: tool.Name, Description: desc, InputSchema: normalizeOpenAIParameters(tool.InputSchema)})
	}
	data, err := json.MarshalIndent(promptTools, "", "  ")
	if err != nil {
		data = []byte("[]")
	}
	return "Available tools are described below. When you need to call a tool, do not write prose. Emit exactly one XML tool call using vLLM's qwen3xml format:\n" +
		"<tool_call><function=TOOL_NAME><parameter=ARG_NAME>ARG_VALUE</parameter></function></tool_call>\n" +
		"Use only tool names and argument names from the schemas. Tool schemas:\n" + string(data)
}

func (c *Client) usesOpenAIChatCompletionsAPI() bool {
	return c != nil && c.provider == config.ProviderOpenAI && normalizeOpenAIAPI(c.openAIAPI) == "chat_completions"
}

// Client.usesOpenAIResponsesAPI implements the uses open ai responses api operation for the
// Client receiver.
func (c *Client) usesOpenAIResponsesAPI() bool {
	return c != nil && c.provider == config.ProviderOpenAI && normalizeOpenAIAPI(c.openAIAPI) == "responses"
}

// Client.usesLMStudioAPI implements the uses lm studio api operation for the Client receiver.
func (c *Client) usesLMStudioAPI() bool {
	return c != nil && c.provider == config.ProviderOpenAI && normalizeOpenAIAPI(c.openAIAPI) == "lmstudio"
}

// buildOpenAIResponsesRequest builds the documented POST /v1/responses payload.
// Reference: https://developers.openai.com/api/reference/resources/responses/methods/create
func (c *Client) buildOpenAIResponsesRequest(messages []types.ConversationMessage, opts SendOptions, model string, maxTokens int, stream bool) ([]byte, error) {
	wireModel := stripRoutingPrefix(model)
	promptBasedTools := c.shouldUsePromptBasedOpenAIResponsesTools()
	input := openAIResponsesInput(messages)
	if c.usesLocalOpenAIResponsesPayloadCompatibilityMode() || c.UsesLocalOpenAIResponsesAPI() {
		input = ensureOpenAIResponsesUserQuery(input)
	}
	payload := map[string]interface{}{
		"model":  wireModel,
		"input":  input,
		"stream": stream,
	}
	if c.usesOpenAICodexBackend() {
		payload["store"] = false
	} else if !c.usesLocalOpenAIResponsesPayloadCompatibilityMode() {
		payload["store"] = true
		payload["max_output_tokens"] = maxTokens
	}
	instructions := openAICompatibleSystemPrompt(opts.SystemPrompt, opts.Tools, promptBasedTools)
	if strings.TrimSpace(instructions) != "" {
		payload["instructions"] = instructions
	}
	if !c.usesOpenAICodexBackend() && !c.usesLocalOpenAIResponsesPayloadCompatibilityMode() {
		payload["prompt_cache_key"] = openAIPromptCacheKey("responses", wireModel, opts.SystemPrompt, opts.Tools)
	}
	if opts.Temperature != nil && !isReasoningModel(wireModel) && !c.usesOpenAICodexBackend() && !c.usesLocalOpenAIResponsesPayloadCompatibilityMode() {
		payload["temperature"] = *opts.Temperature
	}
	if opts.TopP != nil && !isReasoningModel(wireModel) && !c.usesOpenAICodexBackend() && !c.usesLocalOpenAIResponsesPayloadCompatibilityMode() {
		payload["top_p"] = *opts.TopP
	}
	// Penalties are safe on reasoning models and help break repetition loops.
	if opts.FrequencyPenalty != nil && !c.usesOpenAICodexBackend() && !c.usesLocalOpenAIResponsesPayloadCompatibilityMode() {
		payload["frequency_penalty"] = *opts.FrequencyPenalty
	}
	if opts.PresencePenalty != nil && !c.usesOpenAICodexBackend() && !c.usesLocalOpenAIResponsesPayloadCompatibilityMode() {
		payload["presence_penalty"] = *opts.PresencePenalty
	}
	if effort := normalizeReasoningEffort(opts.ReasoningEffort); effort != "" && isReasoningModel(wireModel) && !c.usesOpenAICodexBackend() && !c.usesLocalOpenAIResponsesPayloadCompatibilityMode() {
		payload["reasoning"] = map[string]interface{}{"effort": effort}
	}
	if len(opts.Tools) > 0 && !promptBasedTools {
		payload["tools"] = c.openAIResponsesTools(opts.Tools)
	}
	if opts.ToolChoice != nil && !promptBasedTools {
		payload["tool_choice"] = openAIResponsesToolChoice(opts.ToolChoice)
	}
	return json.Marshal(payload)
}

// openAIPromptCacheKey implements the open ai prompt cache key operation.
func openAIPromptCacheKey(apiMode, model, systemPrompt string, tools []ToolDef) string {
	stable := struct {
		Version      int       `json:"version"`
		APIMode      string    `json:"api_mode"`
		Model        string    `json:"model"`
		SystemPrefix string    `json:"system_prefix"`
		Tools        []ToolDef `json:"tools,omitempty"`
	}{
		Version:      1,
		APIMode:      apiMode,
		Model:        stripRoutingPrefix(model),
		SystemPrefix: stableSystemPromptPrefix(systemPrompt),
		Tools:        tools,
	}
	data, err := json.Marshal(stable)
	if err != nil {
		data = []byte(apiMode + "\x00" + model + "\x00" + stableSystemPromptPrefix(systemPrompt))
	}
	sum := sha256.Sum256(data)
	return fmt.Sprintf("tc:v1:%x", sum[:12])
}

// stableSystemPromptPrefix implements the stable system prompt prefix operation.
func stableSystemPromptPrefix(systemPrompt string) string {
	systemPrompt = strings.TrimSpace(systemPrompt)
	if idx := strings.Index(systemPrompt, systemPromptDynamicBoundary); idx >= 0 {
		return strings.TrimSpace(systemPrompt[:idx])
	}
	return systemPrompt
}

// openAIResponsesInput implements the open ai responses input operation.
func openAIResponsesInput(messages []types.ConversationMessage) []map[string]interface{} {
	input := make([]map[string]interface{}, 0, len(messages))
	pairedToolCallIDs := openAIResponsesPairedToolCallIDs(messages)
	for _, msg := range messages {
		switch msg.Role {
		case types.MessageRoleTool:
			for _, block := range msg.Blocks {
				if block.Type != "tool_result" || strings.TrimSpace(block.ToolUseID) == "" {
					continue
				}
				if _, ok := pairedToolCallIDs[block.ToolUseID]; !ok {
					continue
				}
				input = append(input, map[string]interface{}{
					"type":    "function_call_output",
					"call_id": block.ToolUseID,
					"output":  block.Output,
				})
			}
		case types.MessageRoleAssistant:
			if text := msg.TextContent(); text != "" {
				input = append(input, map[string]interface{}{"role": "assistant", "content": text})
			}
			for _, block := range msg.Blocks {
				if block.Type != "tool_use" || strings.TrimSpace(block.ToolUseID) == "" || strings.TrimSpace(block.ToolName) == "" {
					continue
				}
				if _, ok := pairedToolCallIDs[block.ToolUseID]; !ok {
					continue
				}
				input = append(input, map[string]interface{}{
					"type":      "function_call",
					"call_id":   block.ToolUseID,
					"name":      block.ToolName,
					"arguments": defaultJSONString(block.ToolInput),
				})
			}
		default:
			if content := openAIResponsesContentFromBlocks(msg.Blocks); content != "" {
				role := string(msg.Role)
				if role == "" {
					role = "user"
				}
				input = append(input, map[string]interface{}{"role": role, "content": content})
			}
		}
	}
	input = normalizeOpenAIResponsesSystemMessageOrdering(input)
	if len(input) == 0 {
		return []map[string]interface{}{{"role": "user", "content": ""}}
	}
	return input
}

func ensureOpenAIResponsesUserQuery(input []map[string]interface{}) []map[string]interface{} {
	if len(input) == 0 {
		return []map[string]interface{}{{"role": "user", "content": "Continue."}}
	}
	for i := len(input) - 1; i >= 0; i-- {
		role, _ := input[i]["role"].(string)
		if role != "user" {
			continue
		}
		if strings.TrimSpace(openAIMessageContentText(input[i]["content"])) != "" {
			return input
		}
		break
	}
	out := append([]map[string]interface{}(nil), input...)
	out = append(out, map[string]interface{}{"role": "user", "content": "Continue."})
	return out
}

func normalizeOpenAIResponsesSystemMessageOrdering(input []map[string]interface{}) []map[string]interface{} {
	if len(input) == 0 {
		return input
	}
	var systemParts []string
	rest := make([]map[string]interface{}, 0, len(input))
	for _, item := range input {
		role, _ := item["role"].(string)
		if role != "system" {
			rest = append(rest, item)
			continue
		}
		if text := openAIMessageContentText(item["content"]); strings.TrimSpace(text) != "" {
			systemParts = append(systemParts, text)
		}
	}
	if len(systemParts) == 0 {
		return rest
	}
	normalized := make([]map[string]interface{}, 0, len(rest)+1)
	normalized = append(normalized, map[string]interface{}{"role": "system", "content": strings.Join(systemParts, "\n\n")})
	normalized = append(normalized, rest...)
	return normalized
}

// openAIResponsesPairedToolCallIDs implements the open ai responses paired tool call i ds operation.
func openAIResponsesPairedToolCallIDs(messages []types.ConversationMessage) map[string]struct{} {
	paired := make(map[string]struct{})
	for i, msg := range messages {
		if msg.Role != types.MessageRoleAssistant {
			continue
		}
		callIDs := make([]string, 0)
		for _, block := range msg.Blocks {
			if block.Type == "tool_use" && strings.TrimSpace(block.ToolUseID) != "" && strings.TrimSpace(block.ToolName) != "" {
				callIDs = append(callIDs, block.ToolUseID)
			}
		}
		if len(callIDs) == 0 {
			continue
		}
		resultIDs := make(map[string]struct{})
		for j := i + 1; j < len(messages); j++ {
			if messages[j].Role != types.MessageRoleTool {
				break
			}
			for _, block := range messages[j].Blocks {
				if block.Type == "tool_result" && strings.TrimSpace(block.ToolUseID) != "" {
					resultIDs[block.ToolUseID] = struct{}{}
				}
			}
		}
		for _, id := range callIDs {
			if _, ok := resultIDs[id]; ok {
				paired[id] = struct{}{}
			}
		}
	}
	return paired
}

// Client.openAIResponsesTools implements the open ai responses tools operation for the Client
// receiver.
func (c *Client) openAIResponsesTools(tools []ToolDef) []map[string]interface{} {
	if c != nil && c.UsesLocalOpenAIResponsesAPI() {
		return openAIResponsesToolsWithStrictMode(tools, false)
	}
	return openAIResponsesToolsWithStrictMode(tools, true)
}

// openAIResponsesTools implements the open ai responses tools operation.
func openAIResponsesTools(tools []ToolDef) []map[string]interface{} {
	return openAIResponsesToolsWithStrictMode(tools, true)
}

// openAIResponsesToolsWithStrictMode implements the open ai responses tools with strict mode
// operation.
func openAIResponsesToolsWithStrictMode(tools []ToolDef, strict bool) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(tools))
	for _, tool := range tools {
		toolStrict := strict && !schemaHasOpenAdditionalProperties(tool.InputSchema)
		entry := map[string]interface{}{
			"type":       "function",
			"name":       tool.Name,
			"parameters": normalizeOpenAIResponsesParametersWithStrictMode(tool.InputSchema, toolStrict),
		}
		if toolStrict {
			entry["strict"] = true
		}
		if tool.Description != nil {
			entry["description"] = *tool.Description
		}
		result = append(result, entry)
	}
	return result
}

func schemaHasOpenAdditionalProperties(schema json.RawMessage) bool {
	if len(schema) == 0 {
		return false
	}
	var decoded interface{}
	if err := json.Unmarshal(schema, &decoded); err != nil {
		return false
	}
	return schemaValueHasOpenAdditionalProperties(decoded)
}

func schemaValueHasOpenAdditionalProperties(value interface{}) bool {
	obj, ok := value.(map[string]interface{})
	if !ok {
		if values, ok := value.([]interface{}); ok {
			for _, item := range values {
				if schemaValueHasOpenAdditionalProperties(item) {
					return true
				}
			}
		}
		return false
	}
	if open, ok := obj["additionalProperties"].(bool); ok && open {
		return true
	}
	for _, child := range obj {
		if schemaValueHasOpenAdditionalProperties(child) {
			return true
		}
	}
	return false
}

// openAIResponsesToolChoice implements the open ai responses tool choice operation.
func openAIResponsesToolChoice(choice *ToolChoice) interface{} {
	if choice == nil {
		return nil
	}
	switch choice.Type {
	case "auto":
		return "auto"
	case "any", "required":
		return "required"
	case "tool":
		return map[string]interface{}{"type": "function", "name": choice.Name}
	default:
		return choice.Type
	}
}

// defaultJSONString returns a single JSON object string suitable for replaying
// function/tool call arguments to OpenAI-compatible providers. Local providers
// such as vLLM parse this field with Python json.loads; malformed values or
// concatenated JSON values like {"a":1}{"b":2} fail with "Extra data" before a
// stream can start. Degrade bad persisted history to {} instead of poisoning the
// next request.
func defaultJSONString(value string) string {
	return OpenAICompatibleToolArguments(value)
}

// openAICompatibleTools implements the open ai compatible tools operation.
func openAICompatibleTools(tools []ToolDef) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(tools))
	for _, tool := range tools {
		function := map[string]interface{}{
			"name":       tool.Name,
			"parameters": normalizeOpenAIParameters(tool.InputSchema),
		}
		if tool.Description != nil {
			function["description"] = *tool.Description
		}
		if tool.Strict != nil {
			function["strict"] = *tool.Strict
		}
		result = append(result, map[string]interface{}{
			"type":     "function",
			"function": function,
		})
	}
	return result
}

// openAICompatibleFallbackTools implements the open ai compatible fallback tools operation.
func openAICompatibleFallbackTools(tools []ToolDef) []ToolDef {
	base := map[string]struct{}{
		"bash":        {},
		"read_file":   {},
		"write_file":  {},
		"edit_file":   {},
		"glob_search": {},
		"grep_search": {},
		"tool_search": {},
	}
	filtered := make([]ToolDef, 0, len(base))
	for _, tool := range tools {
		if _, ok := base[tool.Name]; ok {
			filtered = append(filtered, tool)
		}
	}
	if len(filtered) == 0 {
		return tools
	}
	return filtered
}

// openAICompatibleFallbackToolSets implements the open ai compatible fallback tool sets operation.
func openAICompatibleFallbackToolSets(messages []types.ConversationMessage, tools []ToolDef) [][]ToolDef {
	var result [][]ToolDef
	if inferred := inferOpenAICompatibleTools(messages, tools); len(inferred) > 0 {
		result = append(result, inferred)
	}
	result = append(result, openAICompatibleFallbackTools(tools))
	return result
}

// inferOpenAICompatibleTools implements the infer open ai compatible tools operation.
func inferOpenAICompatibleTools(messages []types.ConversationMessage, tools []ToolDef) []ToolDef {
	text := latestUserText(messages)
	if text == "" {
		return nil
	}
	lower := strings.ToLower(text)
	var wanted []string
	switch {
	case strings.Contains(lower, "create") && strings.Contains(lower, "file"),
		strings.Contains(lower, "write") && strings.Contains(lower, "file"):
		wanted = []string{"write_file"}
	case strings.Contains(lower, "edit") && strings.Contains(lower, "file"):
		wanted = []string{"edit_file", "read_file"}
	case strings.Contains(lower, "read") && strings.Contains(lower, "file"):
		wanted = []string{"read_file"}
	case strings.Contains(lower, "grep") || strings.Contains(lower, "search"):
		wanted = []string{"grep_search", "glob_search", "read_file"}
	case strings.Contains(lower, "run") || strings.Contains(lower, "command") || strings.Contains(lower, "shell"):
		wanted = []string{"bash"}
	default:
		return nil
	}
	return filterToolsByName(tools, wanted)
}

// latestUserText implements the latest user text operation.
func latestUserText(messages []types.ConversationMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == types.MessageRoleUser {
			return messages[i].TextContent()
		}
	}
	return ""
}

// filterToolsByName implements the filter tools by name operation.
func filterToolsByName(tools []ToolDef, names []string) []ToolDef {
	wanted := make(map[string]struct{}, len(names))
	for _, name := range names {
		wanted[name] = struct{}{}
	}
	filtered := make([]ToolDef, 0, len(names))
	for _, tool := range tools {
		if _, ok := wanted[tool.Name]; ok {
			filtered = append(filtered, tool)
		}
	}
	return filtered
}

// openAICompatibleToolChoice implements the open ai compatible tool choice operation.
func openAICompatibleToolChoice(choice *ToolChoice) interface{} {
	if choice == nil {
		return nil
	}
	switch choice.Type {
	case "auto":
		return "auto"
	case "any", "required":
		return "required"
	case "tool":
		return map[string]interface{}{
			"type": "function",
			"function": map[string]interface{}{
				"name": choice.Name,
			},
		}
	default:
		return choice.Type
	}
}

// normalizeOpenAIParameters implements the normalize open ai parameters operation.
func normalizeOpenAIParameters(schema json.RawMessage) map[string]interface{} {
	params := map[string]interface{}{}
	if len(schema) > 0 {
		_ = json.Unmarshal(schema, &params)
	}
	normalizeOpenAIObjectSchema(params)
	if params["type"] == nil {
		params["type"] = "object"
	}
	normalizeOpenAIObjectSchema(params)
	return params
}

// normalizeOpenAIResponsesParameters implements the normalize open ai responses parameters operation.
func normalizeOpenAIResponsesParameters(schema json.RawMessage) map[string]interface{} {
	return normalizeOpenAIResponsesParametersWithStrictMode(schema, true)
}

// normalizeOpenAIResponsesParametersWithStrictMode implements the normalize open ai responses
// parameters with strict mode operation.
func normalizeOpenAIResponsesParametersWithStrictMode(schema json.RawMessage, strict bool) map[string]interface{} {
	params := normalizeOpenAIParameters(schema)
	if strict {
		normalizeOpenAIResponsesStrictSchema(params)
	}
	return params
}

// normalizeOpenAIObjectSchema implements the normalize open ai object schema operation.
func normalizeOpenAIObjectSchema(value interface{}) {
	obj, ok := value.(map[string]interface{})
	if !ok {
		return
	}
	if obj["type"] == "object" {
		if _, ok := obj["properties"].(map[string]interface{}); !ok {
			obj["properties"] = map[string]interface{}{}
		}
		if _, ok := obj["additionalProperties"]; !ok {
			obj["additionalProperties"] = false
		}
	}
	if props, ok := obj["properties"].(map[string]interface{}); ok {
		for _, prop := range props {
			normalizeOpenAIObjectSchema(prop)
		}
	}
	if items, ok := obj["items"]; ok {
		normalizeOpenAIObjectSchema(items)
	}
}

// normalizeOpenAIResponsesStrictSchema implements the normalize open ai responses strict
// schema operation.
func normalizeOpenAIResponsesStrictSchema(value interface{}) {
	obj, ok := value.(map[string]interface{})
	if !ok {
		return
	}
	normalizeOpenAIResponsesSchemaSubset(obj)

	if props, ok := obj["properties"].(map[string]interface{}); ok {
		originalRequired := openAISchemaRequiredSet(obj)
		keys := make([]string, 0, len(props))
		for key := range props {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			prop := props[key]
			normalizeOpenAIResponsesStrictSchema(prop)
			if !originalRequired[key] && !openAIResponsesOptionalPropertyKeepsConcreteShape(key, prop) {
				markOpenAISchemaNullable(prop)
			}
		}
		obj["required"] = keys
		if openAISchemaLooksObject(obj) && obj["type"] == nil {
			obj["type"] = "object"
		}
		obj["additionalProperties"] = false
	} else if openAISchemaLooksObject(obj) {
		obj["properties"] = map[string]interface{}{}
		obj["required"] = []string{}
		obj["additionalProperties"] = false
	}

	if items, ok := obj["items"]; ok {
		normalizeOpenAIResponsesStrictSchema(items)
	}
	for _, key := range []string{"anyOf", "oneOf", "allOf"} {
		values, ok := obj[key].([]interface{})
		if !ok {
			continue
		}
		for _, item := range values {
			normalizeOpenAIResponsesStrictSchema(item)
		}
	}
	for _, key := range []string{"$defs", "definitions"} {
		defs, ok := obj[key].(map[string]interface{})
		if !ok {
			continue
		}
		for _, def := range defs {
			normalizeOpenAIResponsesStrictSchema(def)
		}
	}
}

// normalizeOpenAIResponsesSchemaSubset implements the normalize open ai responses schema
// subset operation.
func normalizeOpenAIResponsesSchemaSubset(obj map[string]interface{}) {
	// The Responses strict-schema validator accepts a JSON Schema subset. Some
	// common annotations, including format:"uri", are rejected for function tools.
	delete(obj, "format")
}

// openAISchemaRequiredSet implements the open ai schema required set operation.
func openAISchemaRequiredSet(obj map[string]interface{}) map[string]bool {
	required := map[string]bool{}
	switch values := obj["required"].(type) {
	case []interface{}:
		for _, value := range values {
			if key, ok := value.(string); ok {
				required[key] = true
			}
		}
	case []string:
		for _, key := range values {
			required[key] = true
		}
	}
	return required
}

// openAISchemaLooksObject implements the open ai schema looks object operation.
func openAISchemaLooksObject(obj map[string]interface{}) bool {
	if openAISchemaHasType(obj, "object") {
		return true
	}
	_, hasProps := obj["properties"]
	return hasProps
}

// openAISchemaHasType implements the open ai schema has type operation.
func openAISchemaHasType(obj map[string]interface{}, want string) bool {
	switch value := obj["type"].(type) {
	case string:
		return value == want
	case []interface{}:
		for _, item := range value {
			if text, ok := item.(string); ok && text == want {
				return true
			}
		}
	case []string:
		for _, item := range value {
			if item == want {
				return true
			}
		}
	}
	return false
}

// openAIResponsesOptionalPropertyKeepsConcreteShape implements the open ai responses optional
// property keeps concrete shape operation.
func openAIResponsesOptionalPropertyKeepsConcreteShape(key string, prop interface{}) bool {
	return isAllowedMountsKey(key) && openAISchemaValueHasType(prop, "array")
}

// openAISchemaValueHasType implements the open ai schema value has type operation.
func openAISchemaValueHasType(value interface{}, want string) bool {
	obj, ok := value.(map[string]interface{})
	if !ok {
		return false
	}
	return openAISchemaHasType(obj, want)
}

// markOpenAISchemaNullable implements the mark open ai schema nullable operation.
func markOpenAISchemaNullable(value interface{}) {
	obj, ok := value.(map[string]interface{})
	if !ok {
		return
	}
	if enum, ok := obj["enum"].([]interface{}); ok && !openAIEnumContainsNull(enum) {
		obj["enum"] = append(enum, nil)
	}
	switch typ := obj["type"].(type) {
	case string:
		if typ != "null" {
			obj["type"] = []interface{}{typ, "null"}
		}
	case []interface{}:
		if !openAITypeListContains(typ, "null") {
			obj["type"] = append(typ, "null")
		}
	case []string:
		if !openAIStringListContains(typ, "null") {
			obj["type"] = append(typ, "null")
		}
	default:
		if values, ok := obj["anyOf"].([]interface{}); ok {
			obj["anyOf"] = appendNullSchema(values)
			return
		}
		if values, ok := obj["oneOf"].([]interface{}); ok {
			obj["oneOf"] = appendNullSchema(values)
			return
		}
	}
}

// openAIEnumContainsNull implements the open ai enum contains null operation.
func openAIEnumContainsNull(values []interface{}) bool {
	for _, value := range values {
		if value == nil {
			return true
		}
	}
	return false
}

// openAITypeListContains implements the open ai type list contains operation.
func openAITypeListContains(values []interface{}, want string) bool {
	for _, value := range values {
		if text, ok := value.(string); ok && text == want {
			return true
		}
	}
	return false
}

// openAIStringListContains implements the open ai string list contains operation.
func openAIStringListContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// appendNullSchema implements the append null schema operation.
func appendNullSchema(values []interface{}) []interface{} {
	for _, value := range values {
		obj, ok := value.(map[string]interface{})
		if ok && openAISchemaHasType(obj, "null") {
			return values
		}
	}
	return append(values, map[string]interface{}{"type": "null"})
}

// --- Conversation-to-InputMessage conversion helpers for preflight ---

// messagesToInputMessages converts types.ConversationMessage to api.InputMessage,
// used by the preflight check so PreflightMessageRequest can estimate serialized tokens.
func messagesToInputMessages(messages []types.ConversationMessage) []InputMessage {
	if len(messages) == 0 {
		return nil
	}
	result := make([]InputMessage, len(messages))
	for i, m := range messages {
		result[i] = conversationToInputMessage(m)
	}
	return result
}

// conversationToInputMessage converts a single types.ConversationMessage to an api.InputMessage.
func conversationToInputMessage(msg types.ConversationMessage) InputMessage {
	blocks := make([]InputContentBlock, 0, len(msg.Blocks))
	for _, b := range msg.Blocks {
		switch b.Type {
		case "text":
			t := b.Text
			blocks = append(blocks, InputContentBlock{Type: "text", Text: &t})
		case "image", "file":
			resolved, err := resolveAttachmentBlock(b)
			if err != nil {
				t := attachmentFallbackText(b, err)
				blocks = append(blocks, InputContentBlock{Type: "text", Text: &t})
				continue
			}
			if b.Type == "image" {
				source := map[string]interface{}{
					"type":       "base64",
					"media_type": resolved.MediaType,
					"data":       resolved.Data,
				}
				raw, _ := json.Marshal(source)
				rj := json.RawMessage(raw)
				blocks = append(blocks, InputContentBlock{Type: "image", Source: &rj})
			} else {
				source := map[string]interface{}{
					"type":       "base64",
					"media_type": resolved.MediaType,
					"data":       resolved.Data,
				}
				raw, _ := json.Marshal(source)
				rj := json.RawMessage(raw)
				blocks = append(blocks, InputContentBlock{Type: "document", Title: &resolved.FileName, Source: &rj})
			}
		case "tool_use":
			var input *json.RawMessage
			if b.ToolInput != "" {
				rj := json.RawMessage(b.ToolInput)
				input = &rj
			}
			blocks = append(blocks, InputContentBlock{
				Type: "tool_use", ID: &b.ToolUseID, Name: &b.ToolName, Input: input,
			})
		case "tool_result":
			content := []ToolResultContent{{Type: "text", Text: b.Output}}
			blocks = append(blocks, InputContentBlock{
				Type:       "tool_result",
				ToolUseID:  &b.ToolUseID,
				ToolResult: &content,
				IsError:    &b.IsError,
			})
		}
	}
	return InputMessage{
		Role:    string(msg.Role),
		Content: blocks,
	}
}

// EstimateTokens estimates the number of tokens in a set of messages using a simple heuristic.
func (c *Client) EstimateTokens(messages []types.ConversationMessage) int {
	total := 0
	for _, msg := range messages {
		contentLen := estimateMessageContentChars(msg)
		// Rough estimate: ~4 chars per token for English text
		total += contentLen / 4
		if msg.Role == types.MessageRoleUser || msg.Role == types.MessageRoleAssistant {
			total += 3 // role prefix overhead
		} else if msg.Role == types.MessageRoleTool {
			total += 5 // tool result overhead
		}
	}
	return total
}

// estimateMessageContentChars implements the estimate message content chars operation.
func estimateMessageContentChars(msg types.ConversationMessage) int {
	total := 0
	for _, block := range msg.Blocks {
		switch block.Type {
		case "text":
			total += len(block.Text)
		case "tool_use":
			total += len(block.ToolName) + len(block.ToolInput)
		case "tool_result":
			total += len(block.ToolName) + len(block.Output)
		default:
			total += len(block.Text) + len(block.Output) + len(block.ToolName) + len(block.ToolInput)
		}
	}
	return total
}

// --- SSE Streaming: Anthropic ---

func (c *Client) streamAnthropicResponse(ctx context.Context, events chan<- types.AssistantEvent, body io.ReadCloser) {
	var currentText strings.Builder
	var currentToolUseID string
	var currentToolName string
	var currentToolInput strings.Builder
	var totalInputTokens int
	var totalOutputTokens int
	var cacheReadInput int
	var cacheCreation int

	err := forEachStreamLine(body, func(line string) (bool, error) {
		if ctx.Err() != nil {
			return false, nil
		}

		if line == "" || !strings.HasPrefix(line, "data: ") {
			return true, nil
		}

		dataStr := strings.TrimPrefix(line, "data: ")
		if dataStr == "[DONE]" {
			return false, nil
		}

		var event SSEEvent
		if err := json.Unmarshal([]byte(dataStr), &event); err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("SSE parse error: %v", err)}
			return true, nil
		}

		switch event.Type {
		case "message_start":
			if event.Usage != nil {
				totalInputTokens = int(event.Usage.InputTokens)
				totalOutputTokens = int(event.Usage.OutputTokens)
				cacheReadInput = int(event.Usage.CacheReadInput)
				cacheCreation = int(event.Usage.CacheCreation)
			}

		case "content_block_start":
			if event.ContentBlock != nil {
				currentToolUseID = event.ContentBlock.ID
				currentToolName = event.ContentBlock.Name
				currentToolInput.Reset()
				if initialInput := initialToolInputJSON(event.ContentBlock.Input); initialInput != "" {
					currentToolInput.WriteString(initialInput)
				}
			}

		case "content_block_delta":
			if event.Delta == nil {
				return true, nil
			}
			switch event.Delta.Type {
			case "text_delta":
				if event.Delta.Text != "" {
					events <- types.NewTextDeltaEvent(stripAllToolCallMarkup(event.Delta.Text))
					currentText.WriteString(event.Delta.Text)
				}
			case "input_json_delta":
				if event.Delta.PartialJSON != "" {
					currentToolInput.WriteString(event.Delta.PartialJSON)
				}
			}

		case "content_block_stop":
			if currentToolUseID != "" && currentToolName != "" {
				inputStr := currentToolInput.String()
				events <- types.NewToolUseEvent(currentToolUseID, currentToolName, inputStr)
			}
			currentToolUseID = ""
			currentToolName = ""

		case "message_delta":
			if event.Delta == nil {
				return true, nil
			}
			if event.Usage != nil {
				totalOutputTokens += int(event.Usage.OutputTokens)
				cacheReadInput += int(event.Usage.CacheReadInput)
				cacheCreation += int(event.Usage.CacheCreation)

				usage := types.TokenUsage{
					InputTokens:    uint32(totalInputTokens),
					OutputTokens:   uint32(totalOutputTokens),
					CacheReadInput: uint32(cacheReadInput),
					CacheCreation:  uint32(cacheCreation),
				}
				events <- types.NewUsageEvent(usage)
			}

		case "ping":
			// Anthropic sends periodic ping events; ignore them
		}
		return true, nil
	})

	if err != nil {
		events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("stream error: %v", err)}
	}
}

// initialToolInputJSON implements the initial tool input json operation.
func initialToolInputJSON(input any) string {
	if input == nil {
		return ""
	}
	if object, ok := input.(map[string]interface{}); ok && len(object) == 0 {
		return ""
	}
	data, err := json.Marshal(input)
	if err != nil || string(data) == "null" || string(data) == "{}" {
		return ""
	}
	return string(data)
}

// --- SSE Streaming: OpenAI-compatible ---

func (c *Client) streamOpenAICompatibleResponse(ctx context.Context, events chan<- types.AssistantEvent, body io.ReadCloser) {
	var currentText strings.Builder
	var rawBody strings.Builder
	var totalPromptTokens int
	var totalCompletionTokens int
	var sawDataFrame bool
	var currentEvent string
	var promptProcessingEndEmitted bool
	var stopReasonEmitted bool
	var qwenReasoningState qwenReasoningTagStreamState
	// Some OpenAI-compatible providers (and the goai fallback path) send text or
	// reasoning_content as a cumulative snapshot rather than a true delta.
	// Without dedup, Flutter appends each snapshot and displays stacked supersets.
	var textForwarder streamDeltaForwarder
	var reasoningForwarder streamDeltaForwarder
	toolCalls := make(map[uint32]*openAICompatibleToolCallState)
	emittedToolCalls := make(map[string]struct{})

	err := forEachStreamLine(body, func(line string) (bool, error) {
		if ctx.Err() != nil {
			return false, nil
		}

		if line == "" {
			currentEvent = ""
			return true, nil
		}
		if strings.HasPrefix(line, "event:") {
			currentEvent = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			promptProcessingEndEmitted = false
			switch currentEvent {
			case "prompt_processing.start", "prompt_processing.progress":
				events <- types.AssistantEvent{Type: types.EventPromptProcessing}
			case "prompt_processing.end":
				events <- types.AssistantEvent{Type: types.EventPromptProcessingDone}
				promptProcessingEndEmitted = true
			}
			return true, nil
		}
		if !strings.HasPrefix(line, "data:") {
			rawBody.WriteString(line)
			rawBody.WriteByte('\n')
			return true, nil
		}
		sawDataFrame = true

		dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if currentEvent == "prompt_processing.start" || currentEvent == "prompt_processing.progress" || currentEvent == "prompt_processing.end" {
			if currentEvent == "prompt_processing.end" && !promptProcessingEndEmitted {
				events <- types.AssistantEvent{Type: types.EventPromptProcessingDone}
				promptProcessingEndEmitted = true
			}
			return true, nil
		}
		if dataStr == "[DONE]" {
			return false, nil
		}

		if err := c.processOpenAICompatibleChunk(dataStr, currentEvent, events, &currentText, &totalPromptTokens, &totalCompletionTokens, &stopReasonEmitted, &qwenReasoningState, toolCalls, emittedToolCalls, &textForwarder, &reasoningForwarder); err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("SSE parse error: %v", err)}
			return true, nil
		}
		return true, nil
	})

	if err != nil {
		events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("stream error: %v", err)}
		return
	}

	if !sawDataFrame && strings.TrimSpace(rawBody.String()) != "" {
		if c.usesOpenAIResponsesAPI() {
			if err := emitOpenAIResponsesRawResponse(events, &currentText, []byte(rawBody.String()), &totalPromptTokens, &totalCompletionTokens, &stopReasonEmitted, toolCalls, emittedToolCalls); err != nil {
				events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("non-SSE response parse error: %v", err)}
				return
			}
			return
		}
		parsed, err := parseChatCompletionResponse(rawBody.String(), 0)
		if err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("non-SSE response parse error: %v", err)}
			return
		}
		for _, event := range parsed {
			events <- event
		}
		return
	}
	if sawDataFrame {
		flushQwenReasoningTaggedContent(events, &currentText, &qwenReasoningState)
		// Always check for text-embedded tool calls, even when
		// stopReasonEmitted is true. Some local providers embed tool
		// call markers (e.g. <tool_call>) in content/reasoning text
		// instead of using structured delta.tool_calls.
		extracted := maybeExtractToolCallsFromText(events, currentText.String(), c.toolCallParser, toolCalls, emittedToolCalls)
		if !extracted && !stopReasonEmitted {
			events <- types.NewMessageDeltaEvent(
				"end_turn",
				types.TokenUsage{
					InputTokens:  uint32FromNonNegativeInt(totalPromptTokens),
					OutputTokens: uint32FromNonNegativeInt(totalCompletionTokens),
					TotalTokens:  uint32FromNonNegativeInt(totalPromptTokens + totalCompletionTokens),
				},
			)
		}
	}
}

// Client.processOpenAICompatibleChunk implements the process open ai compatible chunk
// operation for the Client receiver.
func (c *Client) processOpenAICompatibleChunk(dataStr, eventName string, events chan<- types.AssistantEvent, currentText *strings.Builder, totalPromptTokens, totalCompletionTokens *int, stopReasonEmitted *bool, qwenReasoningState *qwenReasoningTagStreamState, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}, textForwarder *streamDeltaForwarder, reasoningForwarder *streamDeltaForwarder) error {
	var frame map[string]interface{}
	if err := json.Unmarshal([]byte(dataStr), &frame); err != nil {
		return err
	}
	if strings.HasPrefix(eventName, "response.") && strings.TrimSpace(textFromUntypedProviderContent(frame["type"])) == "" {
		frame["type"] = eventName
	}
	if handled, err := processOpenAIResponsesFrame(frame, events, currentText, totalPromptTokens, totalCompletionTokens, stopReasonEmitted, toolCalls, emittedToolCalls); handled || err != nil {
		return err
	}

	var event openAICompatibleStreamChunk
	if err := json.Unmarshal([]byte(dataStr), &event); err != nil {
		return err
	}

	if event.Error.Message != "" {
		return fmt.Errorf("provider stream error: %s", event.Error.Message)
	}

	for _, choice := range event.Choices {
		// Handle reasoning content (provider thinking/reasoning). Some
		// OpenAI-compatible adapters surface reasoning_content as a cumulative
		// snapshot; reasoningForwarder strips already-emitted prefixes so the
		// thinking block doesn't display stacked supersets.
		if reasoningContent := openAIReasoningText(choice.Delta.ReasoningContent, choice.Delta.Reasoning, choice.Delta.ReasoningText); reasoningContent != "" {
			if reasoningForwarder != nil {
				reasoningContent = reasoningForwarder.delta(reasoningContent)
			}
			if reasoningContent != "" {
				events <- types.NewReasoningDeltaEvent(reasoningContent)
				if qwenReasoningState != nil {
					qwenReasoningState.providerReasoning += reasoningContent
				}
				// Also write to currentText so maybeExtractToolCallsFromText can find
				// tool call markers (e.g. ``) embedded inside reasoning/thinking blocks.
				currentText.WriteString(reasoningContent)
			}
		}

		if content := textFromOpenAIContent(choice.Delta.Content); content != "" {
			if textForwarder != nil {
				content = textForwarder.delta(content)
			}
			if content == "" {
				continue
			}
			if c.toolCallParser == ToolCallParserQwen3XML {
				emitQwenReasoningTaggedContent(events, currentText, qwenReasoningState, content)
			} else {
				events <- types.NewTextDeltaEvent(stripAllToolCallMarkup(content))
				currentText.WriteString(content)
			}
		}

		// Handle tool calls (OpenAI function calling format)
		for _, tc := range choice.Delta.ToolCalls {
			state := toolCalls[tc.Index]
			if state == nil {
				state = &openAICompatibleToolCallState{}
				toolCalls[tc.Index] = state
			}
			if tc.ID != "" {
				state.id = tc.ID
			}
			if tc.Function.Name != "" {
				state.name = tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				state.arguments.WriteString(tc.Function.Arguments)
			}
		}

		if choice.FinishReason == "tool_calls" {
			flushOpenAICompatibleToolCalls(events, toolCalls, emittedToolCalls)
			events <- types.NewMessageDeltaEvent(
				normalizeFinishReason(choice.FinishReason),
				openAIUsageToTokenUsage(&event.Usage),
			)
			*stopReasonEmitted = true
		} else if choice.FinishReason == "stop" && len(choice.Delta.ToolCalls) == 0 {
			// Defer end_turn emission for "stop" finish_reason when no
			// structured tool_calls were received in the delta. Some local
			// providers embed tool call markers (e.g. <tool_call>) in
			// content/reasoning text instead of sending structured
			// delta.tool_calls. The fallback after the SSE loop checks
			// the accumulated text for these markers and emits the
			// appropriate stop reason or tool_use events.
		} else if choice.FinishReason != "" {
			events <- types.NewMessageDeltaEvent(
				normalizeFinishReason(choice.FinishReason),
				openAIUsageToTokenUsage(&event.Usage),
			)
			*stopReasonEmitted = true
		}
	}

	if openAIUsageHasTokens(&event.Usage) {
		usage := openAIUsageToTokenUsage(&event.Usage)
		*totalPromptTokens = int(usage.InputTokens + usage.CacheReadInput)
		*totalCompletionTokens = event.Usage.CompletionTokens
		events <- types.NewUsageEvent(usage)
	}
	return nil
}

// processOpenAIResponsesFrame implements the process open ai responses frame operation.
func processOpenAIResponsesFrame(frame map[string]interface{}, events chan<- types.AssistantEvent, currentText *strings.Builder, totalPromptTokens, totalCompletionTokens *int, stopReasonEmitted *bool, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) (bool, error) {
	eventType, _ := frame["type"].(string)
	if eventType == "" {
		return false, nil
	}
	if !strings.HasPrefix(eventType, "response.") && eventType != "error" {
		return false, nil
	}
	if message := providerErrorMessage(frame["error"]); message != "" {
		return true, fmt.Errorf("provider stream error: %s", message)
	}
	if eventType == "error" {
		if message := providerErrorMessage(frame); message != "" {
			return true, fmt.Errorf("provider stream error: %s", message)
		}
		return true, fmt.Errorf("provider stream error")
	}
	switch eventType {
	case "response.output_text.delta", "response.text.delta", "response.refusal.delta":
		text := textFromUntypedProviderContent(frame["delta"])
		if text != "" {
			events <- types.NewTextDeltaEvent(stripAllToolCallMarkup(text))
			currentText.WriteString(text)
		}
	case "response.reasoning_text.delta", "response.reasoning.delta", "response.reasoning_summary_text.delta":
		text := textFromUntypedProviderContent(frame["delta"])
		if text != "" {
			events <- types.NewReasoningDeltaEvent(text)
			// Also write to currentText so maybeExtractToolCallsFromText can find
			// tool call markers (e.g. <tool_call>) embedded inside reasoning/thinking blocks.
			currentText.WriteString(text)
		}
	case "response.output_text.done", "response.text.done":
		emitOpenAIResponsesCompletedText(events, currentText, textFromUntypedProviderContent(frame["text"]))
	case "response.refusal.done":
		emitOpenAIResponsesCompletedText(events, currentText, textFromUntypedProviderContent(frame["refusal"]))
	case "response.content_part.done":
		emitOpenAIResponsesCompletedText(events, currentText, openAIResponsesOutputTextFromContent(frame["part"]))
	case "response.function_call_arguments.delta":
		index := uint32FromInterface(frame["output_index"])
		state := toolCalls[index]
		if state == nil {
			state = &openAICompatibleToolCallState{}
			toolCalls[index] = state
		}
		if id := textFromUntypedProviderContent(frame["call_id"]); id != "" {
			state.id = id
		} else if id := textFromUntypedProviderContent(frame["item_id"]); id != "" && state.id == "" {
			state.id = id
		}
		state.arguments.WriteString(textFromUntypedProviderContent(frame["delta"]))
	case "response.function_call_arguments.done":
		index := uint32FromInterface(frame["output_index"])
		state := toolCalls[index]
		if state == nil {
			state = &openAICompatibleToolCallState{}
			toolCalls[index] = state
		}
		if id := textFromUntypedProviderContent(frame["call_id"]); id != "" {
			state.id = id
		} else if id := textFromUntypedProviderContent(frame["item_id"]); id != "" && state.id == "" {
			state.id = id
		}
		if name := textFromUntypedProviderContent(frame["name"]); name != "" {
			state.name = name
		}
		if arguments := jsonStringFromUntypedProviderContent(frame["arguments"]); arguments != "" {
			state.arguments.Reset()
			state.arguments.WriteString(arguments)
		}
		flushOpenAICompatibleToolCallIndex(events, toolCalls, index, emittedToolCalls)
	case "response.output_item.done":
		index := uint32FromInterface(frame["output_index"])
		item, _ := frame["item"].(map[string]interface{})
		emitOpenAIResponsesOutputItem(events, currentText, index, item, toolCalls, emittedToolCalls, true)
	case "response.output_item.added":
		index := uint32FromInterface(frame["output_index"])
		item, _ := frame["item"].(map[string]interface{})
		emitOpenAIResponsesOutputItem(events, currentText, index, item, toolCalls, emittedToolCalls, false)
	case "response.completed":
		if response, ok := frame["response"].(map[string]interface{}); ok {
			emitOpenAIResponsesResponsePayload(events, currentText, response, totalPromptTokens, totalCompletionTokens, stopReasonEmitted, toolCalls, emittedToolCalls)
		}
	case "response.failed", "response.incomplete":
		if response, ok := frame["response"].(map[string]interface{}); ok {
			if message := openAIResponsesFailureMessage(response); message != "" {
				return true, fmt.Errorf("provider stream error: %s", message)
			}
		}
		if eventType == "response.incomplete" {
			return true, fmt.Errorf("provider stream error: response incomplete")
		}
		return true, fmt.Errorf("provider stream error: response failed")
	}
	return true, nil
}

// emitOpenAIResponsesRawResponse implements the emit open ai responses raw response operation.
func emitOpenAIResponsesRawResponse(events chan<- types.AssistantEvent, currentText *strings.Builder, body []byte, totalPromptTokens, totalCompletionTokens *int, stopReasonEmitted *bool, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) error {
	payload, err := openAIResponsesPayloadFromBody(body)
	if err != nil {
		return err
	}
	emitOpenAIResponsesResponsePayload(events, currentText, payload, totalPromptTokens, totalCompletionTokens, stopReasonEmitted, toolCalls, emittedToolCalls)
	return nil
}

// emitOpenAIResponsesResponsePayload implements the emit open ai responses response payload operation.
func emitOpenAIResponsesResponsePayload(events chan<- types.AssistantEvent, currentText *strings.Builder, response map[string]interface{}, totalPromptTokens, totalCompletionTokens *int, stopReasonEmitted *bool, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) {
	if text := textFromUntypedProviderContent(response["output_text"]); text != "" {
		emitOpenAIResponsesCompletedText(events, currentText, text)
	}
	emitOpenAIResponsesOutputItems(events, currentText, response["output"], toolCalls, emittedToolCalls)
	usage, hasUsage := emitOpenAIResponsesUsage(events, response["usage"], totalPromptTokens, totalCompletionTokens)
	if !hasUsage {
		usage = types.TokenUsage{
			InputTokens:  uint32FromNonNegativeInt(*totalPromptTokens),
			OutputTokens: uint32FromNonNegativeInt(*totalCompletionTokens),
			TotalTokens:  uint32FromNonNegativeInt(*totalPromptTokens + *totalCompletionTokens),
		}
	}
	events <- types.NewMessageDeltaEvent(
		openAIResponsesFinishReason(response),
		usage,
	)
	*stopReasonEmitted = true
}

// openAIResponsesFinishReason implements the open ai responses finish reason operation.
func openAIResponsesFinishReason(response map[string]interface{}) string {
	if reason := finishReasonFromProviderPayload(response); reason != "" {
		return reason
	}
	return "end_turn"
}

// finishReasonFromProviderPayload implements the finish reason from provider payload operation.
func finishReasonFromProviderPayload(payload map[string]interface{}) string {
	if len(payload) == 0 {
		return ""
	}
	for _, key := range []string{
		"finish_reason",
		"finishReason",
		"stop_reason",
		"stopReason",
		"done_reason",
		"doneReason",
	} {
		if reason := strings.TrimSpace(textFromUntypedProviderContent(payload[key])); reason != "" {
			return normalizeFinishReason(reason)
		}
	}
	return ""
}

// emitOpenAIResponsesOutputItems implements the emit open ai responses output items operation.
func emitOpenAIResponsesOutputItems(events chan<- types.AssistantEvent, currentText *strings.Builder, raw interface{}, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) {
	items, ok := raw.([]interface{})
	if !ok {
		return
	}
	for index, rawItem := range items {
		item, _ := rawItem.(map[string]interface{})
		emitOpenAIResponsesOutputItem(events, currentText, uint32(index), item, toolCalls, emittedToolCalls, true)
	}
}

// emitOpenAIResponsesOutputItem implements the emit open ai responses output item operation.
func emitOpenAIResponsesOutputItem(events chan<- types.AssistantEvent, currentText *strings.Builder, index uint32, item map[string]interface{}, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}, final bool) {
	if len(item) == 0 {
		return
	}
	switch strings.TrimSpace(textFromUntypedProviderContent(item["type"])) {
	case "message":
		emitOpenAIResponsesCompletedText(events, currentText, openAIResponsesOutputTextFromContent(item["content"]))
	case "output_text", "text":
		emitOpenAIResponsesCompletedText(events, currentText, openAIResponsesOutputTextFromContent(item))
	case "function_call", "tool_call":
		if final {
			emitOpenAIResponsesFunctionCallItem(events, index, item, toolCalls, emittedToolCalls)
		} else {
			recordOpenAIResponsesFunctionCallItem(index, item, toolCalls)
		}
	}
}

// openAIResponsesOutputTextFromContent implements the open ai responses output text from
// content operation.
func openAIResponsesOutputTextFromContent(value interface{}) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case []interface{}:
		var out strings.Builder
		for _, item := range v {
			out.WriteString(openAIResponsesOutputTextFromContent(item))
		}
		return out.String()
	case map[string]interface{}:
		typ := strings.TrimSpace(textFromUntypedProviderContent(v["type"]))
		switch typ {
		case "", "message":
			if text := openAIResponsesOutputTextFromContent(v["content"]); text != "" {
				return text
			}
			return textFromUntypedProviderContent(v["text"])
		case "output_text", "text":
			if text := textFromUntypedProviderContent(v["text"]); text != "" {
				return text
			}
			if text := textFromUntypedProviderContent(v["delta"]); text != "" {
				return text
			}
			return openAIResponsesOutputTextFromContent(v["content"])
		case "refusal":
			return textFromUntypedProviderContent(v["refusal"])
		default:
			return ""
		}
	default:
		return textFromUntypedProviderContent(value)
	}
}

// openAIResponsesFailureMessage implements the open ai responses failure message operation.
func openAIResponsesFailureMessage(response map[string]interface{}) string {
	if len(response) == 0 {
		return ""
	}
	if message := providerErrorMessage(response["error"]); message != "" {
		return message
	}
	status := strings.TrimSpace(textFromUntypedProviderContent(response["status"]))
	switch status {
	case "failed":
		return "response failed"
	case "incomplete":
		if reason := openAIResponsesIncompleteReason(response["incomplete_details"]); reason != "" {
			return "response incomplete: " + reason
		}
		return "response incomplete"
	default:
		return ""
	}
}

// openAIResponsesIncompleteReason implements the open ai responses incomplete reason operation.
func openAIResponsesIncompleteReason(value interface{}) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case map[string]interface{}:
		return strings.TrimSpace(textFromUntypedProviderContent(v["reason"]))
	default:
		return strings.TrimSpace(textFromUntypedProviderContent(value))
	}
}

// recordOpenAIResponsesFunctionCallItem implements the record open ai responses function call
// item operation.
func recordOpenAIResponsesFunctionCallItem(index uint32, item map[string]interface{}, toolCalls map[uint32]*openAICompatibleToolCallState) {
	state := toolCalls[index]
	if state == nil {
		state = &openAICompatibleToolCallState{}
		toolCalls[index] = state
	}
	mergeOpenAIResponsesFunctionCallItem(state, item)
}

// emitOpenAIResponsesFunctionCallItem implements the emit open ai responses function call item
// operation.
func emitOpenAIResponsesFunctionCallItem(events chan<- types.AssistantEvent, index uint32, item map[string]interface{}, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) {
	state := toolCalls[index]
	if state == nil {
		state = &openAICompatibleToolCallState{}
	}
	mergeOpenAIResponsesFunctionCallItem(state, item)
	if emitOpenAICompatibleToolUse(events, state, emittedToolCalls) {
		delete(toolCalls, index)
	}
}

// mergeOpenAIResponsesFunctionCallItem implements the merge open ai responses function call
// item operation.
func mergeOpenAIResponsesFunctionCallItem(state *openAICompatibleToolCallState, item map[string]interface{}) {
	if state == nil {
		return
	}
	if id := firstOpenAIResponsesFunctionCallString(item, "call_id", "id"); id != "" {
		state.id = id
	}
	if name := firstOpenAIResponsesFunctionCallString(item, "name"); name != "" {
		state.name = name
	}
	if arguments := firstOpenAIResponsesFunctionCallString(item, "arguments"); arguments != "" {
		state.arguments.Reset()
		state.arguments.WriteString(arguments)
	}
}

// firstOpenAIResponsesFunctionCallString implements the first open ai responses function call
// string operation.
func firstOpenAIResponsesFunctionCallString(item map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value := jsonStringFromUntypedProviderContent(item[key]); value != "" {
			return value
		}
	}
	if fn, ok := item["function"].(map[string]interface{}); ok {
		for _, key := range keys {
			if value := jsonStringFromUntypedProviderContent(fn[key]); value != "" {
				return value
			}
		}
	}
	return ""
}

// jsonStringFromUntypedProviderContent implements the json string from untyped provider
// content operation.
func jsonStringFromUntypedProviderContent(value interface{}) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		data, err := json.Marshal(v)
		if err != nil || string(data) == "null" {
			return ""
		}
		return string(data)
	}
}

// emitOpenAIResponsesCompletedText implements the emit open ai responses completed text operation.
func emitOpenAIResponsesCompletedText(events chan<- types.AssistantEvent, currentText *strings.Builder, text string) {
	text = strings.TrimRight(text, "\n")
	if strings.TrimSpace(text) == "" {
		return
	}
	emitted := strings.TrimRight(currentText.String(), "\n")
	if emitted == text {
		return
	}
	// If already-emitted text is longer than or contains the new text, skip it.
	// This handles LM Studio responses where each message item in the output array
	// may contain the full response text rather than just deltas.
	if len(emitted) >= len(text) {
		if emitted == text || strings.Contains(emitted, text) {
			return
		}
		// emitted is longer but doesn't fully contain text — only skip if
		// the new text is a suffix of what's already been emitted.
		if strings.HasSuffix(emitted, text) {
			return
		}
	}
	if strings.HasPrefix(text, emitted) {
		text = strings.TrimPrefix(text, emitted)
	} else if strings.Contains(emitted, text) {
		// New text is a substring of what's already been emitted — skip.
		return
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	events <- types.NewTextDeltaEvent(stripAllToolCallMarkup(text))
	currentText.WriteString(text)
}

// emitOpenAIResponsesUsage implements the emit open ai responses usage operation.
func emitOpenAIResponsesUsage(events chan<- types.AssistantEvent, raw interface{}, totalPromptTokens, totalCompletionTokens *int) (types.TokenUsage, bool) {
	usage, ok := raw.(map[string]interface{})
	if !ok {
		return types.TokenUsage{}, false
	}
	inputTokens := intFromInterface(usage["input_tokens"])
	outputTokens := intFromInterface(usage["output_tokens"])
	cacheReadTokens := intFromInterface(nestedMapValue(usage, "input_tokens_details", "cached_tokens"))
	if inputTokens == 0 && outputTokens == 0 && cacheReadTokens == 0 {
		return types.TokenUsage{}, false
	}
	if cacheReadTokens < 0 {
		cacheReadTokens = 0
	}
	nonCachedInputTokens := inputTokens - cacheReadTokens
	if nonCachedInputTokens < 0 {
		nonCachedInputTokens = 0
	}
	*totalPromptTokens = inputTokens
	*totalCompletionTokens = outputTokens
	totalTokens := intFromInterface(usage["total_tokens"])
	if totalTokens <= 0 {
		totalTokens = nonCachedInputTokens + cacheReadTokens + outputTokens
	}
	tokenUsage := types.TokenUsage{
		InputTokens:    uint32FromNonNegativeInt(nonCachedInputTokens),
		OutputTokens:   uint32FromNonNegativeInt(outputTokens),
		CacheReadInput: uint32FromNonNegativeInt(cacheReadTokens),
		TotalTokens:    uint32FromNonNegativeInt(totalTokens),
	}
	events <- types.NewUsageEvent(tokenUsage)
	return tokenUsage, true
}

// nestedMapValue implements the nested map value operation.
func nestedMapValue(parent map[string]interface{}, keys ...string) interface{} {
	var current interface{} = parent
	for _, key := range keys {
		obj, ok := current.(map[string]interface{})
		if !ok {
			return nil
		}
		current = obj[key]
	}
	return current
}

// uint32FromInterface implements the uint 32 from interface operation.
func uint32FromInterface(value interface{}) uint32 {
	n := intFromInterface(value)
	if n < 0 {
		return 0
	}
	return uint32(n)
}

// uint32FromNonNegativeInt implements the uint 32 from non negative int operation.
func uint32FromNonNegativeInt(value int) uint32 {
	if value < 0 {
		return 0
	}
	return uint32(value)
}

// intFromInterface implements the int from interface operation.
func intFromInterface(value interface{}) int {
	switch v := value.(type) {
	case float64:
		return int(v)
	case float32:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case uint32:
		return int(v)
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	default:
		return 0
	}
}

type openAICompatibleToolCallState struct {
	id        string
	name      string
	arguments strings.Builder
}

// flushOpenAICompatibleToolCallIndex implements the flush open ai compatible tool call index
// operation.
func flushOpenAICompatibleToolCallIndex(events chan<- types.AssistantEvent, toolCalls map[uint32]*openAICompatibleToolCallState, index uint32, emittedToolCalls map[string]struct{}) {
	state := toolCalls[index]
	if state == nil {
		return
	}
	if emitOpenAICompatibleToolUse(events, state, emittedToolCalls) {
		delete(toolCalls, index)
	}
}

// flushOpenAICompatibleToolCalls implements the flush open ai compatible tool calls operation.
func flushOpenAICompatibleToolCalls(events chan<- types.AssistantEvent, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) {
	indices := make([]int, 0, len(toolCalls))
	for index := range toolCalls {
		indices = append(indices, int(index))
	}
	sort.Ints(indices)
	for _, rawIndex := range indices {
		index := uint32(rawIndex)
		state := toolCalls[index]
		if state == nil {
			delete(toolCalls, index)
			continue
		}
		if emitOpenAICompatibleToolUse(events, state, emittedToolCalls) {
			delete(toolCalls, index)
		}
	}
}

// emitOpenAICompatibleToolUse implements the emit open ai compatible tool use operation.
func emitOpenAICompatibleToolUse(events chan<- types.AssistantEvent, state *openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) bool {
	if state == nil || state.id == "" || state.name == "" {
		if vllmToolTraceEnabled() && state != nil {
			log.Printf("vllm-tool-trace layer=api.openai_compat phase=emit_skip reason=incomplete id=%q name=%q input_bytes=%d",
				state.id, state.name, state.arguments.Len())
		}
		return false
	}
	input := normalizeOpenAICompatibleToolInput(state.name, state.arguments.String())
	fingerprint := toolTraceInputFingerprint(state.name, input)
	if emittedToolCalls != nil {
		idKey := "id:" + state.id
		fingerprintKey := openAICompatibleToolCallFingerprint(state.name, input)
		if _, ok := emittedToolCalls[idKey]; ok {
			if vllmToolTraceEnabled() {
				log.Printf("vllm-tool-trace layer=api.openai_compat phase=emit_suppress reason=id id=%q name=%q fp=%s input_bytes=%d",
					state.id, state.name, fingerprint, len(input))
			}
			return false
		}
		if _, ok := emittedToolCalls[fingerprintKey]; ok {
			if vllmToolTraceEnabled() {
				log.Printf("vllm-tool-trace layer=api.openai_compat phase=emit_suppress reason=fingerprint id=%q name=%q fp=%s input_bytes=%d",
					state.id, state.name, fingerprint, len(input))
			}
			return false
		}
		emittedToolCalls[idKey] = struct{}{}
		emittedToolCalls[fingerprintKey] = struct{}{}
	}
	if vllmToolTraceEnabled() {
		log.Printf("vllm-tool-trace layer=api.openai_compat phase=emit_tool_use id=%q name=%q fp=%s input_bytes=%d",
			state.id, state.name, fingerprint, len(input))
	}
	events <- types.NewToolUseEvent(state.id, state.name, input)
	return true
}

func openAICompatibleToolCallFingerprint(name, input string) string {
	return "fingerprint:" + strings.ToLower(strings.TrimSpace(name)) + "\x00" + strings.TrimSpace(input)
}

func vllmToolTraceEnabled() bool {
	value := strings.TrimSpace(os.Getenv("TASTECODE_TOOL_TRACE"))
	if value == "" {
		value = strings.TrimSpace(os.Getenv("TASTECODE_VLLM_TOOL_TRACE"))
	}
	switch strings.ToLower(value) {
	case "1", "true", "yes", "on", "debug":
		return true
	default:
		return false
	}
}

func toolTraceInputFingerprint(name, input string) string {
	normalized := strings.TrimSpace(input)
	if normalized == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(name)) + "\x00" + normalized))
	return fmt.Sprintf("%x", sum[:6])
}

// normalizeOpenAICompatibleToolInput implements the normalize open ai compatible tool input operation.
func normalizeOpenAICompatibleToolInput(name string, raw string) string {
	input := defaultJSONString(raw)
	if !strings.EqualFold(strings.TrimSpace(name), "bash") && !strings.EqualFold(strings.TrimSpace(name), "shell") {
		return input
	}
	var obj map[string]interface{}
	if err := json.Unmarshal([]byte(input), &obj); err != nil || obj == nil {
		return input
	}
	changed := false
	for key, value := range obj {
		if value == nil {
			if isAllowedMountsKey(key) {
				obj[key] = []interface{}{}
			} else {
				delete(obj, key)
			}
			changed = true
		}
	}
	if !changed {
		return input
	}
	data, err := json.Marshal(obj)
	if err != nil {
		return input
	}
	return string(data)
}

// isAllowedMountsKey implements the is allowed mounts key operation.
func isAllowedMountsKey(key string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(key), "_", ""), "-", ""))
	return normalized == "allowedmounts"
}

type openAICompatibleStreamChunk struct {
	Choices []struct {
		Delta struct {
			Role             string          `json:"role,omitempty"`
			Content          json.RawMessage `json:"content,omitempty"`
			ReasoningContent string          `json:"reasoning_content,omitempty"`
			Reasoning        string          `json:"reasoning,omitempty"`
			ReasoningText    string          `json:"reasoning_text,omitempty"`
			ToolCalls        []struct {
				Index    uint32 `json:"index,omitempty"`
				ID       string `json:"id,omitempty"`
				Type     string `json:"type,omitempty"`
				Function struct {
					Name      string `json:"name,omitempty"`
					Arguments string `json:"arguments,omitempty"`
				} `json:"function,omitempty"`
			} `json:"tool_calls,omitempty"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason,omitempty"`
	} `json:"choices"`
	Usage openAiUsage `json:"usage"`
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

// textFromOpenAIContent implements the text from open ai content operation.
func textFromOpenAIContent(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &blocks); err == nil {
		var b strings.Builder
		for _, block := range blocks {
			if block.Text != "" && (block.Type == "" || block.Type == "text" || block.Type == "output_text") {
				b.WriteString(block.Text)
			}
		}
		return b.String()
	}
	return ""
}

type qwenReasoningTagStreamState struct {
	inReasoning       bool
	pending           string
	inToolCall        bool
	toolCallEndPrefix string
	toolCallPending   string

	// providerReasoning buffers reasoning text already emitted from native
	// provider fields (reasoning_content/reasoning/reasoning_text). Some
	// vLLM-compatible servers also mirror the same bytes inside content as
	// <think>...</think>; consume matching tagged reasoning segments instead
	// of streaming the thinking block twice.
	providerReasoning string
}

func emitQwenReasoningTaggedContent(events chan<- types.AssistantEvent, currentText *strings.Builder, state *qwenReasoningTagStreamState, content string) {
	if content == "" {
		return
	}
	if state == nil {
		events <- types.NewTextDeltaEvent(stripAllToolCallMarkup(content))
		currentText.WriteString(content)
		return
	}
	text := state.pending + content
	state.pending = ""
	for text != "" {
		marker := "<think>"
		if state.inReasoning {
			marker = "</think>"
		}
		idx := strings.Index(text, marker)
		if idx < 0 {
			if keep := qwenReasoningPendingTagPrefix(text, marker); keep > 0 {
				emitQwenReasoningSegment(events, currentText, state, state.inReasoning, text[:len(text)-keep])
				state.pending = text[len(text)-keep:]
				return
			}
			emitQwenReasoningSegment(events, currentText, state, state.inReasoning, text)
			return
		}
		emitQwenReasoningSegment(events, currentText, state, state.inReasoning, text[:idx])
		text = text[idx+len(marker):]
		state.inReasoning = !state.inReasoning
	}
}

func emitQwenReasoningSegment(events chan<- types.AssistantEvent, currentText *strings.Builder, state *qwenReasoningTagStreamState, reasoning bool, segment string) {
	if segment == "" {
		return
	}
	if reasoning {
		if state != nil {
			segment = consumeDuplicateProviderReasoningSegment(state, segment)
			if segment == "" {
				return
			}
		}
		events <- types.NewReasoningDeltaEvent(segment)
		currentText.WriteString(segment)
	} else {
		// Filter out <tool_call> blocks from non-reasoning text so the
		// raw XML markup does not appear in the chat conversation display.
		filterQwenToolCallBlocks(events, currentText, state, segment)
	}
}

// filterQwenToolCallBlocks strips <tool_call>...</tool_call> blocks and
// <function=...>...</function> blocks from visible text output while still
// accumulating the full content (including tool call XML) in currentText
// so that maybeExtractToolCallsFromText can later recover the embedded tool calls.
//
// This is a layered approach:
//
//	Layer 1: Strip <tool_call>...</tool_call> wrapper (maintains current tracking)
//	Layer 2: Strip <function=...>...</function> blocks (qwen3xml inline format)
//	Layer 3: Strip all other known tool call markup formats
func filterQwenToolCallBlocks(events chan<- types.AssistantEvent, currentText *strings.Builder, state *qwenReasoningTagStreamState, content string) {
	if content == "" {
		return
	}
	text := state.toolCallPending + content
	state.toolCallPending = ""
	for text != "" {
		if state.inToolCall {
			endPrefix := state.toolCallEndPrefix
			if endPrefix == "" {
				endPrefix = "</tool_call>"
			}
			idx := strings.Index(text, endPrefix)
			if idx < 0 {
				if keep := qwenReasoningPendingTagPrefix(text, endPrefix); keep > 0 {
					prefix := text[:len(text)-keep]
					currentText.WriteString(prefix)
					state.toolCallPending = text[len(text)-keep:]
					return
				}
				currentText.WriteString(text)
				return
			}
			closeEnd := idx + len(endPrefix)
			if !strings.HasSuffix(endPrefix, ">") {
				relative := strings.Index(text[closeEnd:], ">")
				if relative < 0 {
					currentText.WriteString(text[:idx])
					state.toolCallPending = text[idx:]
					return
				}
				closeEnd += relative + 1
			}
			currentText.WriteString(text[:closeEnd])
			text = text[closeEnd:]
			state.inToolCall = false
			state.toolCallEndPrefix = ""
			continue
		}

		idx, marker, endPrefix := qwenToolCallStartMarker(text)
		if idx < 0 {
			if keep := qwenToolCallPendingStartPrefix(text); keep > 0 {
				prefix := text[:len(text)-keep]
				if prefix != "" {
					events <- types.NewTextDeltaEvent(stripAllToolCallMarkup(prefix))
					currentText.WriteString(prefix)
				}
				state.toolCallPending = text[len(text)-keep:]
				return
			}
			events <- types.NewTextDeltaEvent(stripAllToolCallMarkup(text))
			currentText.WriteString(text)
			return
		}
		prefix := text[:idx]
		if prefix != "" {
			events <- types.NewTextDeltaEvent(stripAllToolCallMarkup(prefix))
			currentText.WriteString(prefix)
		}
		currentText.WriteString(marker)
		text = text[idx+len(marker):]
		state.inToolCall = true
		state.toolCallEndPrefix = endPrefix
	}
}

func consumeDuplicateProviderReasoningSegment(state *qwenReasoningTagStreamState, segment string) string {
	if state == nil || segment == "" || state.providerReasoning == "" {
		return segment
	}
	if strings.HasPrefix(state.providerReasoning, segment) {
		state.providerReasoning = state.providerReasoning[len(segment):]
		return ""
	}
	if strings.HasPrefix(segment, state.providerReasoning) {
		remainder := segment[len(state.providerReasoning):]
		state.providerReasoning = ""
		return remainder
	}
	return segment
}

func qwenToolCallStartMarker(text string) (int, string, string) {
	best := -1
	marker := ""
	endPrefix := ""
	if idx := strings.Index(text, "<tool_call>"); idx >= 0 {
		best = idx
		marker = "<tool_call>"
		endPrefix = "</tool_call>"
	}
	if idx := strings.Index(text, "<function="); idx >= 0 && (best < 0 || idx < best) {
		closeIdx := strings.Index(text[idx:], ">")
		if closeIdx < 0 {
			return -1, "", ""
		}
		best = idx
		marker = text[idx : idx+closeIdx+1]
		endPrefix = "</function"
	}
	return best, marker, endPrefix
}

func qwenToolCallPendingStartPrefix(text string) int {
	keep := qwenReasoningPendingTagPrefix(text, "<tool_call>")
	if functionKeep := qwenReasoningPendingTagPrefix(text, "<function="); functionKeep > keep {
		keep = functionKeep
	}
	if idx := strings.LastIndex(text, "<function="); idx >= 0 && !strings.Contains(text[idx:], ">") {
		if suffix := len(text) - idx; suffix > keep {
			keep = suffix
		}
	}
	return keep
}

// stripAllToolCallMarkup strips all known tool call markup formats from text
// that can leak into the chat conversation display. This is the generic,
// parser-agnostic stripper that prevents raw markup from any vLLM tool call
// parser from appearing in the UI.
//
// Known formats stripped:
//   - <function=NAME>...</function>                         (qwen3xml inline)
//   - <invoke name="NAME"><parameter name="K">V</parameter>...</invoke> (hermes)
//   - <invoke name="NAME">...</invoke>                      (hermes short)
//   - [TOOL_CALLS][{"name":"NAME","arguments":{...}}]       (mistral)
//   - <tool_code>...</tool_code>                            (legacy)
func stripAllToolCallMarkup(text string) string {
	// Layer -1: pi-qwen-tool-parser delimiter-wrapped XML blocks.
	re := regexp.MustCompile(regexp.QuoteMeta(toolparser.QwenToolCallStartDelimiter) + `(?s:.*?)` + regexp.QuoteMeta(toolparser.QwenToolCallEndDelimiter))
	text = re.ReplaceAllString(text, "")

	// Layer 0: <tool_call>...</tool_call> wrappers.
	re = regexp.MustCompile(`(?s)<tool_call>.*?(?:</tool_call>|$)`)
	text = re.ReplaceAllString(text, "")

	// Layer 1: <function=...>...</function> (qwen3xml inline)
	re = regexp.MustCompile(`(?s)<function=[^>]+>.*?(?:</function(?:=[^>]*)?>|$)`)
	text = re.ReplaceAllString(text, "")

	// Layer 2: <invoke name="...">...</invoke> (hermes format)
	re = regexp.MustCompile(`<invoke\s+name="[^"]*">.*?</invoke>`)
	text = re.ReplaceAllString(text, "")

	// Layer 3: [TOOL_CALLS][...] (mistral format)
	re = regexp.MustCompile(`\[TOOL_CALLS\]\[.*?\]`)
	text = re.ReplaceAllString(text, "")

	// Layer 4: <tool_code>...</tool_code> (legacy)
	text = strings.ReplaceAll(text, "<tool_code>", "")
	text = strings.ReplaceAll(text, "</tool_code>", "")

	return text
}

func flushQwenReasoningTaggedContent(events chan<- types.AssistantEvent, currentText *strings.Builder, state *qwenReasoningTagStreamState) {
	if state == nil {
		return
	}
	if state.toolCallPending != "" {
		// Flush any pending tool-call partial content.
		if !state.inToolCall {
			events <- types.NewTextDeltaEvent(stripAllToolCallMarkup(state.toolCallPending))
		}
		currentText.WriteString(state.toolCallPending)
		state.toolCallPending = ""
	}
	if state.pending != "" {
		emitQwenReasoningSegment(events, currentText, state, state.inReasoning, state.pending)
		state.pending = ""
	}
}

func qwenReasoningPendingTagPrefix(text, marker string) int {
	max := len(marker) - 1
	if len(text) < max {
		max = len(text)
	}
	for n := max; n > 0; n-- {
		if strings.HasPrefix(marker, text[len(text)-n:]) {
			return n
		}
	}
	return 0
}

// extractedToolCall represents a tool call parsed from text content.
type extractedToolCall struct {
	id   string
	name string
	args string
}

// maybeExtractToolCallsFromText checks if the accumulated text contains embedded
// tool call JSON (common with local providers that don't use structured tool_calls
// streaming) and extracts them as proper tool_use events.
func maybeExtractToolCallsFromText(events chan<- types.AssistantEvent, text string, parserKind ToolCallParserKind, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}

	extracted := parseTextToolCalls(text, parserKind)

	// If the legacy parser found nothing, try the toolparser package
	// as a secondary fallback for supported formats.
	if len(extracted) == 0 {
		extracted = parseTextToolCallsViaToolParser(text, parserKind)
	}

	if len(extracted) == 0 {
		return false
	}

	// Emit the extracted tool calls
	for _, tc := range extracted {
		index := uint32(len(toolCalls))
		state := &openAICompatibleToolCallState{
			id:   tc.id,
			name: tc.name,
		}
		state.arguments.WriteString(tc.args)
		toolCalls[index] = state
	}

	flushOpenAICompatibleToolCalls(events, toolCalls, emittedToolCalls)
	return true
}

// ToolCallParserKind selects how text-embedded tool calls are recovered from
// providers that do not stream OpenAI structured delta.tool_calls.
type ToolCallParserKind string

const (
	ToolCallParserUnspecified   ToolCallParserKind = ""
	ToolCallParserDisabled      ToolCallParserKind = "disabled"
	ToolCallParserAuto          ToolCallParserKind = "auto"
	ToolCallParserOpenAI        ToolCallParserKind = "openai"
	ToolCallParserFunctionGemma ToolCallParserKind = "functiongemma"
	ToolCallParserJSON          ToolCallParserKind = "json"
	ToolCallParserXML           ToolCallParserKind = "xml"
	ToolCallParserPythonic      ToolCallParserKind = "pythonic"
	ToolCallParserXMLAttributes ToolCallParserKind = "xml-attributes"

	ToolCallParserApertus      ToolCallParserKind = "apertus"
	ToolCallParserDeepSeekV3   ToolCallParserKind = "deepseek-v3"
	ToolCallParserDeepSeekV31  ToolCallParserKind = "deepseek-v31"
	ToolCallParserGigaChat3    ToolCallParserKind = "gigachat3"
	ToolCallParserGranite      ToolCallParserKind = "granite"
	ToolCallParserGranite20BFC ToolCallParserKind = "granite-20b-fc"
	ToolCallParserGranite4     ToolCallParserKind = "granite4"
	ToolCallParserHermes       ToolCallParserKind = "hermes"
	ToolCallParserInternLM     ToolCallParserKind = "internlm"
	ToolCallParserJamba        ToolCallParserKind = "jamba"
	ToolCallParserKimiK2       ToolCallParserKind = "kimi-k2"
	ToolCallParserLlama3JSON   ToolCallParserKind = "llama3-json"
	ToolCallParserLongCat      ToolCallParserKind = "longcat"
	ToolCallParserMiniMax      ToolCallParserKind = "minimax"
	ToolCallParserMistral      ToolCallParserKind = "mistral"
	ToolCallParserOlmo3        ToolCallParserKind = "olmo3"
	ToolCallParserQwen3XML     ToolCallParserKind = "qwen3-xml"
	ToolCallParserQwenTool     ToolCallParserKind = "qwen-tool-parser"
	ToolCallParserXLAM         ToolCallParserKind = "xlam"
)

func ParseToolCallParserKind(value string) ToolCallParserKind {
	normalized := strings.ToLower(strings.TrimSpace(value))
	normalized = strings.ReplaceAll(normalized, "_", "-")
	switch normalized {
	case "", "default":
		return ToolCallParserUnspecified
	case "none", "off", "false", "disabled", "disable":
		return ToolCallParserDisabled
	case "auto", "all", "embedded":
		return ToolCallParserAuto
	case "openai", "openai-tools", "tool-calls":
		return ToolCallParserOpenAI
	case "function-gemma", "functiongemma", "gemma", "vllm-function-gemma":
		return ToolCallParserFunctionGemma
	case "apertus":
		return ToolCallParserApertus
	case "deepseek-v3":
		return ToolCallParserDeepSeekV3
	case "deepseek-v31":
		return ToolCallParserDeepSeekV31
	case "gigachat3":
		return ToolCallParserGigaChat3
	case "granite":
		return ToolCallParserGranite
	case "granite-20b-fc":
		return ToolCallParserGranite20BFC
	case "granite4":
		return ToolCallParserGranite4
	case "hermes", "cohere-command3", "glm45", "glm47", "hunyuan-a13b":
		return ToolCallParserHermes
	case "internlm":
		return ToolCallParserInternLM
	case "jamba":
		return ToolCallParserJamba
	case "kimi-k2":
		return ToolCallParserKimiK2
	case "llama3-json":
		return ToolCallParserLlama3JSON
	case "longcat":
		return ToolCallParserLongCat
	case "minimax":
		return ToolCallParserMiniMax
	case "mistral":
		return ToolCallParserMistral
	case "olmo3":
		return ToolCallParserOlmo3
	case "xlam":
		return ToolCallParserXLAM
	case "json":
		return ToolCallParserJSON

	// vLLM XML/structural-tag parsers. vLLM names this parser
	// "qwen3xml" / "qwen3xml_tool_parser" in its CLI/docs, while older
	// TasteCode configs used "qwen3_xml".
	case "qwen3-xml", "qwen3xml", "qwen3xml-tool-parser", "qwen3xml-parser", "vllm":
		return ToolCallParserQwen3XML
	case "qwen-tool-parser", "qwen-tool", "pi-qwen-tool-parser", "pi-qwen-tool", "qwen-xml-delimiters":
		return ToolCallParserQwenTool
	case "xml":
		return ToolCallParserXML

	// vLLM pythonic parsers.
	case "pythonic", "llama4-pythonic":
		return ToolCallParserPythonic

	case "xml-attributes", "local-xml":
		return ToolCallParserXMLAttributes
	default:
		return ToolCallParserUnspecified
	}
}

func resolveToolCallParserKind(configured ToolCallParserKind, endpoint *config.ProviderEndpointConfig, provider config.Provider, baseURL string) ToolCallParserKind {
	if configured != ToolCallParserUnspecified {
		return configured
	}
	if endpoint != nil {
		if parser := ParseToolCallParserKind(endpoint.ToolCallParser); parser != ToolCallParserUnspecified {
			return parser
		}
		if strings.EqualFold(strings.TrimSpace(endpoint.Type), "vllm") {
			return ToolCallParserQwen3XML
		}
	}
	if provider == config.ProviderOpenAI && isLocalOpenAICompatibleBaseURL(baseURL) {
		return ToolCallParserAuto
	}
	return ToolCallParserDisabled
}

func parseTextToolCalls(text string, parserKind ToolCallParserKind) []extractedToolCall {
	switch parserKind {
	case ToolCallParserDisabled:
		return nil
	case ToolCallParserOpenAI:
		return extractOpenAIWrapperToolCalls(text)
	case ToolCallParserFunctionGemma:
		return extractFunctionGemmaToolCalls(text)
	case ToolCallParserApertus:
		return extractApertusToolCalls(text)
	case ToolCallParserDeepSeekV3:
		return extractDeepSeekV3ToolCalls(text)
	case ToolCallParserDeepSeekV31:
		return extractDeepSeekV31ToolCalls(text)
	case ToolCallParserGigaChat3:
		return extractGigaChat3ToolCalls(text)
	case ToolCallParserGranite:
		return extractGraniteToolCalls(text)
	case ToolCallParserGranite20BFC:
		return extractGranite20BToolCalls(text)
	case ToolCallParserGranite4:
		return extractGranite4ToolCalls(text)
	case ToolCallParserHermes:
		return extractHermesToolCalls(text)
	case ToolCallParserInternLM:
		return extractInternLMToolCalls(text)
	case ToolCallParserJamba:
		return extractJambaToolCalls(text)
	case ToolCallParserKimiK2:
		return extractKimiK2ToolCalls(text)
	case ToolCallParserLlama3JSON:
		return extractLlamaJSONToolCalls(text)
	case ToolCallParserLongCat:
		return extractLongCatToolCalls(text)
	case ToolCallParserMiniMax:
		return extractMiniMaxToolCalls(text)
	case ToolCallParserMistral:
		return extractMistralToolCalls(text)
	case ToolCallParserOlmo3:
		return extractOlmo3ToolCalls(text)
	case ToolCallParserQwen3XML:
		return extractQwen3XMLToolCalls(text)
	case ToolCallParserQwenTool:
		return parseTextToolCallsViaToolParser(text, parserKind)
	case ToolCallParserXLAM:
		return extractXLAMToolCalls(text)
	case ToolCallParserJSON:
		return extractJSONToolCalls(text)
	case ToolCallParserXML:
		return extractXMLToolCalls(text)
	case ToolCallParserPythonic:
		return extractPythonicToolCalls(text)
	case ToolCallParserXMLAttributes:
		return extractXMLAttributeToolCalls(text)
	case ToolCallParserAuto, ToolCallParserUnspecified:
		return extractAutoToolCalls(text)
	default:
		return extractAutoToolCalls(text)
	}
}

// parseTextToolCallsViaToolParser attempts tool call extraction using the new
// toolparser package. It is called as a fallback when the legacy inline
// implementations return no results, allowing gradual migration from inline
// extraction functions to the centralized toolparser package.

func parseTextToolCallsViaToolParser(text string, parserKind ToolCallParserKind) []extractedToolCall {
	var p toolparser.Parser
	switch parserKind {
	case ToolCallParserMistral:
		p, _ = toolparser.Global.Get("mistral")
	case ToolCallParserPythonic:
		p, _ = toolparser.Global.Get("pythonic")
	case ToolCallParserQwen3XML:
		p, _ = toolparser.Global.Get("qwen3-xml")
	case ToolCallParserQwenTool:
		p, _ = toolparser.Global.Get("qwen-tool-parser")
	case ToolCallParserDeepSeekV3:
		p, _ = toolparser.Global.Get("deepseek-v3")
	case ToolCallParserDeepSeekV31:
		p, _ = toolparser.Global.Get("deepseek-v31")
	case ToolCallParserHermes:
		p, _ = toolparser.Global.Get("hermes")
	case ToolCallParserJamba:
		p, _ = toolparser.Global.Get("jamba")
	case ToolCallParserXLAM:
		p, _ = toolparser.Global.Get("xlam")
	case ToolCallParserAuto, ToolCallParserUnspecified:
		p, _ = toolparser.Global.Get("auto")
	}
	if p == nil {
		return nil
	}
	result := p.ExtractToolCalls(text)
	if !result.ToolsCalled || len(result.ToolCalls) == 0 {
		return nil
	}
	out := make([]extractedToolCall, len(result.ToolCalls))
	for i, tc := range result.ToolCalls {
		id := tc.ID
		if id == "" {
			id = fmt.Sprintf("extracted_%d", i)
		}
		out[i] = extractedToolCall{id: id, name: tc.Name, args: tc.Arguments}
	}
	return out
}

func extractEmbeddedToolCalls(text string) []extractedToolCall {
	return parseTextToolCalls(text, ToolCallParserAuto)
}

func extractOpenAIWrapperToolCalls(text string) []extractedToolCall {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var extracted []extractedToolCall
	if idx := strings.Index(text, `"tool_calls"`); idx >= 0 {
		start := strings.LastIndex(text[:idx], "{")
		if start >= 0 {
			if candidate := extractJSONObjectAt(text, start); candidate != "" {
				var wrapper struct {
					ToolCalls []struct {
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function struct {
							Name       string          `json:"name"`
							Arguments  json.RawMessage `json:"arguments"`
							Parameters json.RawMessage `json:"parameters"`
						} `json:"function"`
						Name       string          `json:"name"`
						Arguments  json.RawMessage `json:"arguments"`
						Parameters json.RawMessage `json:"parameters"`
					} `json:"tool_calls"`
				}
				if err := json.Unmarshal([]byte(candidate), &wrapper); err == nil && len(wrapper.ToolCalls) > 0 {
					for _, tc := range wrapper.ToolCalls {
						name := firstNonEmptyToolCallField(tc.Function.Name, tc.Name)
						if name == "" {
							continue
						}
						id := tc.ID
						if id == "" {
							id = fmt.Sprintf("extracted_%d", len(extracted))
						}
						args := rawToolArgumentsToJSONString(tc.Function.Arguments, tc.Function.Parameters, tc.Arguments, tc.Parameters)
						extracted = append(extracted, extractedToolCall{id: id, name: name, args: args})
					}
				}
			}
		}
	}
	return extracted
}

func extractFunctionGemmaToolCalls(text string) []extractedToolCall {
	if tagged := extractFunctionGemmaTaggedToolCalls(text); len(tagged) > 0 {
		return tagged
	}
	return extractDirectJSONFunctionToolCalls(text)
}

func extractJSONToolCalls(text string) []extractedToolCall {
	if extracted := extractOpenAIWrapperToolCalls(text); len(extracted) > 0 {
		return extracted
	}
	if extracted := extractDirectJSONFunctionToolCalls(text); len(extracted) > 0 {
		return extracted
	}
	return extractJSONFunctionArrayToolCalls(text)
}

func extractDirectJSONFunctionToolCalls(text string) []extractedToolCall {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var extracted []extractedToolCall
	candidates := findToolCallJSONCandidates(text)
	for _, candidate := range candidates {
		extracted = append(extracted, parseJSONFunctionObject(candidate, len(extracted))...)
	}
	return extracted
}

func extractJSONFunctionArrayToolCalls(text string) []extractedToolCall {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var extracted []extractedToolCall
	for _, candidate := range findJSONArrayCandidates(text) {
		var rawItems []json.RawMessage
		if err := json.Unmarshal([]byte(candidate), &rawItems); err != nil {
			continue
		}
		for _, item := range rawItems {
			extracted = append(extracted, parseJSONFunctionObject(string(item), len(extracted))...)
		}
	}
	return extracted
}

func parseJSONFunctionObject(candidate string, idOffset int) []extractedToolCall {
	var fn struct {
		ID         string          `json:"id"`
		Type       string          `json:"type"`
		Name       string          `json:"name"`
		Arguments  json.RawMessage `json:"arguments"`
		Parameters json.RawMessage `json:"parameters"`
		Function   struct {
			Name       string          `json:"name"`
			Arguments  json.RawMessage `json:"arguments"`
			Parameters json.RawMessage `json:"parameters"`
		} `json:"function"`
	}
	if err := json.Unmarshal([]byte(candidate), &fn); err != nil {
		return nil
	}
	name := firstNonEmptyToolCallField(fn.Function.Name, fn.Name, fn.Type)
	if name == "" {
		return nil
	}
	id := fn.ID
	if id == "" {
		id = fmt.Sprintf("extracted_%d", idOffset)
	}
	return []extractedToolCall{{
		id:   id,
		name: name,
		args: rawToolArgumentsToJSONString(fn.Function.Arguments, fn.Function.Parameters, fn.Arguments, fn.Parameters),
	}}
}

func extractApertusToolCalls(text string) []extractedToolCall {
	return extractMapArrayBetweenTags(text, "<|tools_prefix|>", "<|tools_suffix|>")
}

func extractHermesToolCalls(text string) []extractedToolCall {
	return extractJSONObjectsBetweenTags(text, "<tool_call>", "</tool_call>")
}

func extractJambaToolCalls(text string) []extractedToolCall {
	return extractJSONArrayBetweenTags(text, "<tool_calls>", "</tool_calls>")
}

func extractMiniMaxToolCalls(text string) []extractedToolCall {
	text = regexp.MustCompile(`(?s)<think>.*?</think>`).ReplaceAllString(text, "")
	return extractLineJSONObjectsBetweenTags(text, "<tool_calls>", "</tool_calls>")
}

func extractInternLMToolCalls(text string) []extractedToolCall {
	return extractJSONObjectsBetweenTags(text, "<|action_start|><|plugin|>", "<|action_end|>")
}

func extractMistralToolCalls(text string) []extractedToolCall {
	const token = "[TOOL_CALLS]"
	if !strings.Contains(text, token) {
		return nil
	}
	parts := strings.Split(text, token)
	if len(parts) < 2 {
		return nil
	}
	var out []extractedToolCall
	if len(parts) == 2 {
		payload := strings.TrimSpace(parts[1])
		if strings.HasPrefix(payload, "[") {
			return extractJSONFunctionArrayToolCalls(payload)
		}
	}
	for _, raw := range parts[1:] {
		raw = strings.TrimSpace(raw)
		brace := strings.Index(raw, "{")
		if brace <= 0 {
			continue
		}
		name := strings.TrimSpace(strings.ReplaceAll(raw[:brace], "[ARGS]", ""))
		args := extractJSONObjectAt(raw, brace)
		if name != "" && args != "" {
			out = append(out, extractedToolCall{id: fmt.Sprintf("extracted_%d", len(out)), name: name, args: args})
		}
	}
	return out
}

func extractDeepSeekV3ToolCalls(text string) []extractedToolCall {
	if !strings.Contains(text, "<｜tool▁calls▁begin｜>") {
		return nil
	}
	re := regexp.MustCompile("(?s)<｜tool▁call▁begin｜>.*?<｜tool▁sep｜>(.*?)\\n```json\\n(.*?)\\n```<｜tool▁call▁end｜>")
	matches := re.FindAllStringSubmatch(text, -1)
	out := make([]extractedToolCall, 0, len(matches))
	for _, m := range matches {
		name := strings.TrimSpace(m[1])
		args := strings.TrimSpace(m[2])
		if name != "" {
			out = append(out, extractedToolCall{id: fmt.Sprintf("extracted_%d", len(out)), name: name, args: normalizeToolArgsJSON(args)})
		}
	}
	return out
}

func extractDeepSeekV31ToolCalls(text string) []extractedToolCall {
	if !strings.Contains(text, "<｜tool▁calls▁begin｜>") {
		return nil
	}
	re := regexp.MustCompile(`(?s)<｜tool▁call▁begin｜>(.*?)<｜tool▁sep｜>(.*?)<｜tool▁call▁end｜>`)
	matches := re.FindAllStringSubmatch(text, -1)
	out := make([]extractedToolCall, 0, len(matches))
	for _, m := range matches {
		name := strings.TrimSpace(m[1])
		args := strings.TrimSpace(m[2])
		if name != "" {
			out = append(out, extractedToolCall{id: fmt.Sprintf("extracted_%d", len(out)), name: name, args: normalizeToolArgsJSON(args)})
		}
	}
	return out
}

func extractKimiK2ToolCalls(text string) []extractedToolCall {
	if !strings.Contains(text, "<|tool_calls_section_begin|>") {
		return nil
	}
	re := regexp.MustCompile(`(?s)<\|tool_call_begin\|>\s*([^<]+?:\d+)\s*<\|tool_call_argument_begin\|>\s*(.*?)\s*<\|tool_call_end\|>`)
	matches := re.FindAllStringSubmatch(text, -1)
	out := make([]extractedToolCall, 0, len(matches))
	for _, m := range matches {
		name := strings.TrimSpace(strings.Split(strings.Split(m[1], ":")[0], ".")[len(strings.Split(strings.Split(m[1], ":")[0], "."))-1])
		if name != "" {
			out = append(out, extractedToolCall{id: fmt.Sprintf("extracted_%d", len(out)), name: name, args: normalizeToolArgsJSON(m[2])})
		}
	}
	return out
}

func extractFunctionGemmaTaggedToolCalls(text string) []extractedToolCall {
	re := regexp.MustCompile(`(?s)<start_function_call>call:(\w+)\{(.*?)\}<end_function_call>|<start_function_call>call:(\w+)\{(.*)`)
	matches := re.FindAllStringSubmatch(text, -1)
	out := make([]extractedToolCall, 0, len(matches))
	for _, m := range matches {
		name, body := m[1], m[2]
		if name == "" {
			name, body = m[3], m[4]
		}
		if name == "" {
			continue
		}
		out = append(out, extractedToolCall{id: fmt.Sprintf("extracted_%d", len(out)), name: name, args: functionGemmaArgsToJSON(body)})
	}
	return out
}

func extractGigaChat3ToolCalls(text string) []extractedToolCall {
	text = strings.TrimSuffix(strings.TrimSpace(text), "</s>")
	re := regexp.MustCompile(`(?s)(?:function call<\|role_sep\|>
|<\|function_call\|>)(.*)`)
	m := re.FindStringSubmatch(text)
	if len(m) < 2 {
		return nil
	}
	return parseJSONFunctionObject(strings.TrimSpace(m[1]), 0)
}

func extractLlamaJSONToolCalls(text string) []extractedToolCall {
	text = strings.TrimPrefix(strings.TrimSpace(text), "<|python_tag|>")
	return extractDirectJSONFunctionToolCalls(text)
}

func extractOlmo3ToolCalls(text string) []extractedToolCall {
	m := regexp.MustCompile(`(?s)<function_calls>(.*?)</function_calls>`).FindStringSubmatch(text)
	if len(m) < 2 {
		return nil
	}
	return extractPythonicToolCalls("[" + strings.Join(nonEmptyLines(m[1]), ", ") + "]")
}

func extractQwen3XMLToolCalls(text string) []extractedToolCall {
	if extracted := extractXMLToolCalls(text); len(extracted) > 0 {
		return extracted
	}
	if extracted := extractXMLAttributeFunctionToolCalls(text); len(extracted) > 0 {
		return extracted
	}
	return extractMaskedProtocolToolCalls(text)
}
func extractGraniteToolCalls(text string) []extractedToolCall  { return extractHermesToolCalls(text) }
func extractGranite4ToolCalls(text string) []extractedToolCall { return extractHermesToolCalls(text) }
func extractGranite20BToolCalls(text string) []extractedToolCall {
	return extractJSONAfterRepeatedToken(text, "<function_call>")
}
func extractLongCatToolCalls(text string) []extractedToolCall {
	return extractJSONObjectsBetweenTags(text, "<longcat_tool_call>", "</longcat_tool_call>")
}
func extractXLAMToolCalls(text string) []extractedToolCall {
	if out := extractJSONFunctionArrayToolCalls(text); len(out) > 0 {
		return out
	}
	if out := extractJSONArrayBetweenTags(text, "[TOOL_CALLS]", ""); len(out) > 0 {
		return out
	}
	if out := extractJSONObjectsBetweenTags(text, "<tool_call>", "</tool_call>"); len(out) > 0 {
		return out
	}
	return extractJSONToolCalls(text)
}

func extractTaggedContent(text, startTag, endTag string) []string {
	var out []string
	search := 0
	for search < len(text) {
		start := strings.Index(text[search:], startTag)
		if start < 0 {
			break
		}
		start += search + len(startTag)
		end := len(text)
		if endTag != "" {
			if idx := strings.Index(text[start:], endTag); idx >= 0 {
				end = start + idx
			} else {
				break
			}
		}
		out = append(out, text[start:end])
		if endTag == "" {
			break
		}
		search = end + len(endTag)
	}
	return out
}

func extractJSONObjectsBetweenTags(text, startTag, endTag string) []extractedToolCall {
	var out []extractedToolCall
	for _, content := range extractTaggedContent(text, startTag, endTag) {
		content = strings.TrimSpace(content)
		if strings.HasPrefix(content, "{") {
			out = append(out, parseJSONFunctionObject(content, len(out))...)
			continue
		}
		out = append(out, extractDirectJSONFunctionToolCalls(content)...)
	}
	return renumberExtractedToolCalls(out)
}

func extractJSONArrayBetweenTags(text, startTag, endTag string) []extractedToolCall {
	var out []extractedToolCall
	for _, content := range extractTaggedContent(text, startTag, endTag) {
		out = append(out, extractJSONFunctionArrayToolCalls(content)...)
	}
	return renumberExtractedToolCalls(out)
}

func extractLineJSONObjectsBetweenTags(text, startTag, endTag string) []extractedToolCall {
	var out []extractedToolCall
	for _, content := range extractTaggedContent(text, startTag, endTag) {
		for _, line := range strings.Split(content, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "{") && strings.HasSuffix(line, "}") {
				out = append(out, parseJSONFunctionObject(line, len(out))...)
			}
		}
	}
	return renumberExtractedToolCalls(out)
}

func extractMapArrayBetweenTags(text, startTag, endTag string) []extractedToolCall {
	var out []extractedToolCall
	for _, content := range extractTaggedContent(text, startTag, endTag) {
		for _, arr := range findJSONArrayCandidates(content) {
			var items []map[string]json.RawMessage
			if err := json.Unmarshal([]byte(arr), &items); err != nil {
				continue
			}
			for _, item := range items {
				for name, raw := range item {
					out = append(out, extractedToolCall{id: fmt.Sprintf("extracted_%d", len(out)), name: name, args: normalizeToolArgsJSON(string(raw))})
					break
				}
			}
		}
	}
	return out
}

func extractJSONAfterRepeatedToken(text, token string) []extractedToolCall {
	parts := strings.Split(text, token)
	var out []extractedToolCall
	for _, part := range parts[1:] {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.HasPrefix(part, "[") {
			out = append(out, extractJSONFunctionArrayToolCalls(part)...)
			continue
		}
		if idx := strings.Index(part, "{"); idx >= 0 {
			if obj := extractJSONObjectAt(part, idx); obj != "" {
				out = append(out, parseJSONFunctionObject(obj, len(out))...)
			}
		}
	}
	return renumberExtractedToolCalls(out)
}

func normalizeToolArgsJSON(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "{}"
	}
	if json.Valid([]byte(value)) {
		return value
	}
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func functionGemmaArgsToJSON(body string) string {
	args := map[string]string{}
	re := regexp.MustCompile(`(\w+):<escape>(.*?)<escape>`)
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		args[m[1]] = m[2]
	}
	if len(args) == 0 {
		return "{}"
	}
	encoded, _ := json.Marshal(args)
	return string(encoded)
}

func nonEmptyLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			lines = append(lines, t)
		}
	}
	return lines
}

func renumberExtractedToolCalls(in []extractedToolCall) []extractedToolCall {
	for i := range in {
		if in[i].id == "" || strings.HasPrefix(in[i].id, "extracted_") {
			in[i].id = fmt.Sprintf("extracted_%d", i)
		}
	}
	return in
}

func extractAutoToolCalls(text string) []extractedToolCall {
	if strings.TrimSpace(text) == "" {
		return nil
	}

	var extracted []extractedToolCall

	// Try to find tool_calls JSON array embedded in the text.
	// Pattern: {"tool_calls": [{"id": "...", "type": "function", "function": {...}}]}
	if idx := strings.Index(text, `"tool_calls"`); idx >= 0 {
		// Extract from the opening brace before "tool_calls"
		start := strings.LastIndex(text[:idx], "{")
		if start >= 0 {
			if candidate := extractJSONObjectAt(text, start); candidate != "" {
				var wrapper struct {
					ToolCalls []struct {
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function struct {
							Name       string          `json:"name"`
							Arguments  json.RawMessage `json:"arguments"`
							Parameters json.RawMessage `json:"parameters"`
						} `json:"function"`
						Name       string          `json:"name"`
						Arguments  json.RawMessage `json:"arguments"`
						Parameters json.RawMessage `json:"parameters"`
					} `json:"tool_calls"`
				}
				if err := json.Unmarshal([]byte(candidate), &wrapper); err == nil && len(wrapper.ToolCalls) > 0 {
					for _, tc := range wrapper.ToolCalls {
						name := firstNonEmptyToolCallField(tc.Function.Name, tc.Name)
						if name == "" {
							continue
						}
						id := tc.ID
						if id == "" {
							id = fmt.Sprintf("extracted_%d", len(extracted))
						}
						args := rawToolArgumentsToJSONString(tc.Function.Arguments, tc.Function.Parameters, tc.Arguments, tc.Parameters)
						extracted = append(extracted, extractedToolCall{id: id, name: name, args: args})
					}
				}
			}
		}
	}

	// If no tool_calls wrapper found, try to find direct function call JSON patterns.
	// vLLM's FunctionGemma parser documents tool calls as JSON in <tool_call> tags;
	// tolerate both {"name":"...","arguments":{...}} and {"name":"...","parameters":{...}}.
	if len(extracted) == 0 {
		extracted = extractDirectJSONFunctionToolCalls(text)
	}

	if len(extracted) == 0 {
		extracted = extractJSONFunctionArrayToolCalls(text)
	}

	if len(extracted) == 0 {
		extracted = extractXMLToolCalls(text)
	}

	if len(extracted) == 0 {
		extracted = extractMaskedProtocolToolCalls(text)
	}

	if len(extracted) == 0 {
		extracted = extractPythonicToolCalls(text)
	}

	// If still nothing found, try XML attribute format used by some local providers:
	// <tool_call><function=NAME><parameter=KEY>VALUE</parameter=KEY>...</function=NAME></tool_call>
	if len(extracted) == 0 {
		extracted = extractXMLAttributeToolCalls(text)
	}

	return extracted
}

func extractJSONArrayAt(text string, start int) string {
	if start < 0 || start >= len(text) || text[start] != '[' {
		return ""
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(text); i++ {
		ch := text[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return strings.TrimSpace(text[start : i+1])
			}
		}
	}
	return ""
}

func extractJSONObjectAt(text string, start int) string {
	if start < 0 || start >= len(text) || text[start] != '{' {
		return ""
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(text); i++ {
		ch := text[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return strings.TrimSpace(text[start : i+1])
			}
		}
	}
	return ""
}

func findJSONArrayCandidates(text string) []string {
	var candidates []string
	searchStart := 0
	for searchStart < len(text) {
		idx := strings.Index(text[searchStart:], "[")
		if idx < 0 {
			break
		}
		idx += searchStart
		candidate := extractJSONArrayAt(text, idx)
		if candidate == "" {
			searchStart = idx + 1
			continue
		}
		if json.Valid([]byte(candidate)) {
			candidates = append(candidates, candidate)
		}
		searchStart = idx + len(candidate)
	}
	return candidates
}

func rawToolArgumentsToJSONString(values ...json.RawMessage) string {
	for _, value := range values {
		trimmed := strings.TrimSpace(string(value))
		if trimmed == "" || trimmed == "null" {
			continue
		}
		var asString string
		if err := json.Unmarshal([]byte(trimmed), &asString); err == nil {
			if strings.TrimSpace(asString) == "" {
				continue
			}
			if json.Valid([]byte(asString)) {
				return asString
			}
			encoded, _ := json.Marshal(asString)
			return string(encoded)
		}
		if json.Valid([]byte(trimmed)) {
			return trimmed
		}
	}
	return "{}"
}

func firstNonEmptyToolCallField(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// findToolCallJSONCandidates finds JSON objects that look like tool/function calls
// embedded within text content. Handles formats like:
// - {"name":"...","arguments":{...}}
// - <tool_call>{"name":"...","arguments":{...}}</tool_call>
func findToolCallJSONCandidates(text string) []string {
	var candidates []string

	// Look for JSON objects containing "name" and either "arguments" or
	// "parameters" keys. FunctionGemma/vLLM emits tagged JSON whose argument
	// object may be under "parameters" instead of OpenAI's string-valued
	// "arguments" field.
	searchStart := 0
	for searchStart < len(text) {
		idx := strings.Index(text[searchStart:], `"name"`)
		if idx < 0 {
			break
		}
		idx += searchStart

		start := strings.LastIndex(text[:idx], "{")
		if start < 0 {
			searchStart = idx + len(`"name"`)
			continue
		}
		candidate := extractJSONObjectAt(text, start)
		if candidate == "" {
			searchStart = idx + len(`"name"`)
			continue
		}
		if strings.Contains(candidate, `"arguments"`) || strings.Contains(candidate, `"parameters"`) {
			if json.Valid([]byte(candidate)) {
				candidates = append(candidates, candidate)
			}
		}
		searchStart = start + len(candidate)
	}

	return candidates
}

func extractXMLToolCalls(text string) []extractedToolCall {
	if extracted := extractXMLAttributeToolCalls(text); len(extracted) > 0 {
		return extracted
	}
	return extractDirectJSONFunctionToolCalls(text)
}

func extractMaskedProtocolToolCalls(text string) []extractedToolCall {
	const openMarker = "<|mask_start|>"
	const closeMarker = "<|mask_end|>"
	if !strings.Contains(text, openMarker) || !strings.Contains(text, closeMarker) {
		return nil
	}

	var results []extractedToolCall
	searchStart := 0
	for searchStart < len(text) {
		markerStart := strings.Index(text[searchStart:], openMarker)
		if markerStart < 0 {
			break
		}
		markerStart += searchStart
		nameStart := markerStart + len(openMarker)
		nameEndRel := strings.Index(text[nameStart:], closeMarker)
		if nameEndRel < 0 {
			break
		}
		nameEnd := nameStart + nameEndRel
		toolName := strings.TrimSpace(text[nameStart:nameEnd])
		afterMarker := nameEnd + len(closeMarker)
		searchStart = afterMarker
		if !looksLikeToolName(toolName) || isMaskedProtocolChannel(toolName) {
			continue
		}

		argsSearch := afterMarker
		for {
			argsSearch = skipSpaceAndMaskedProtocolChannels(text, argsSearch)
			if argsSearch >= len(text) || !strings.HasPrefix(text[argsSearch:], openMarker) {
				break
			}
			nextNameStart := argsSearch + len(openMarker)
			nextNameEndRel := strings.Index(text[nextNameStart:], closeMarker)
			if nextNameEndRel < 0 {
				break
			}
			nextNameEnd := nextNameStart + nextNameEndRel
			nextName := strings.TrimSpace(text[nextNameStart:nextNameEnd])
			if !isMaskedProtocolChannel(nextName) {
				break
			}
			argsSearch = nextNameEnd + len(closeMarker)
		}
		argsSearch = skipSpaceAndMaskedProtocolChannels(text, argsSearch)
		if argsSearch >= len(text) || text[argsSearch] != '{' {
			continue
		}
		args := extractJSONObjectAt(text, argsSearch)
		if args == "" || !json.Valid([]byte(args)) {
			continue
		}
		results = append(results, extractedToolCall{
			id:   fmt.Sprintf("extracted_masked_%d", len(results)),
			name: toolName,
			args: args,
		})
		searchStart = argsSearch + len(args)
	}
	return results
}

func skipSpaceAndMaskedProtocolChannels(text string, start int) int {
	for start < len(text) {
		for start < len(text) {
			switch text[start] {
			case ' ', '\t', '\n', '\r':
				start++
			default:
				goto spacesDone
			}
		}
	spacesDone:
		const openMarker = "<|mask_start|>"
		const closeMarker = "<|mask_end|>"
		if !strings.HasPrefix(text[start:], openMarker) {
			return start
		}
		nameStart := start + len(openMarker)
		nameEndRel := strings.Index(text[nameStart:], closeMarker)
		if nameEndRel < 0 {
			return start
		}
		nameEnd := nameStart + nameEndRel
		if !isMaskedProtocolChannel(strings.TrimSpace(text[nameStart:nameEnd])) {
			return start
		}
		start = nameEnd + len(closeMarker)
	}
	return start
}

func isMaskedProtocolChannel(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "analysis", "commentary", "final", "thinking", "thought", "tool", "tools":
		return true
	default:
		return false
	}
}

func looksLikeToolName(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r == '_' || r == '-' || r == '.' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
			continue
		}
		return false
	}
	return true
}

func extractPythonicToolCalls(text string) []extractedToolCall {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var extracted []extractedToolCall
	for _, call := range findPythonicCallCandidates(text) {
		name, args := parsePythonicCall(call)
		if name == "" {
			continue
		}
		extracted = append(extracted, extractedToolCall{
			id:   fmt.Sprintf("extracted_%d", len(extracted)),
			name: name,
			args: args,
		})
	}
	return extracted
}

func findPythonicCallCandidates(text string) []string {
	var candidates []string
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if !(ch == '_' || ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z') {
			continue
		}
		start := i
		i++
		for i < len(text) && (text[i] == '_' || text[i] >= 'A' && text[i] <= 'Z' || text[i] >= 'a' && text[i] <= 'z' || text[i] >= '0' && text[i] <= '9') {
			i++
		}
		j := i
		for j < len(text) && (text[j] == ' ' || text[j] == '\t' || text[j] == '\n' || text[j] == '\r') {
			j++
		}
		if j >= len(text) || text[j] != '(' {
			continue
		}
		if candidate := extractParenthesizedCallAt(text, start, j); candidate != "" {
			candidates = append(candidates, candidate)
			i = start + len(candidate) - 1
		}
	}
	return candidates
}

func extractParenthesizedCallAt(text string, nameStart, parenStart int) string {
	depth := 0
	inString := byte(0)
	escaped := false
	for i := parenStart; i < len(text); i++ {
		ch := text[i]
		if inString != 0 {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == inString {
				inString = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			inString = ch
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth == 0 {
				return strings.TrimSpace(text[nameStart : i+1])
			}
		}
	}
	return ""
}

func parsePythonicCall(call string) (string, string) {
	open := strings.Index(call, "(")
	if open <= 0 || !strings.HasSuffix(strings.TrimSpace(call), ")") {
		return "", ""
	}
	name := strings.TrimSpace(call[:open])
	if name == "" {
		return "", ""
	}
	body := strings.TrimSpace(strings.TrimSuffix(call[open+1:], ")"))
	args := map[string]interface{}{}
	if body == "" {
		encoded, _ := json.Marshal(args)
		return name, string(encoded)
	}
	for _, part := range splitPythonicArgs(body) {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		args[strings.TrimSpace(key)] = parsePythonicLiteral(strings.TrimSpace(value))
	}
	if len(args) == 0 {
		return "", ""
	}
	encoded, _ := json.Marshal(args)
	return name, string(encoded)
}

func splitPythonicArgs(body string) []string {
	var parts []string
	start := 0
	depth := 0
	inString := byte(0)
	escaped := false
	for i := 0; i < len(body); i++ {
		ch := body[i]
		if inString != 0 {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == inString {
				inString = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			inString = ch
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(body[start:i]))
				start = i + 1
			}
		}
	}
	if tail := strings.TrimSpace(body[start:]); tail != "" {
		parts = append(parts, tail)
	}
	return parts
}

func parsePythonicLiteral(value string) interface{} {
	if value == "" {
		return ""
	}
	jsonish := strings.ReplaceAll(value, "'", "\"")
	jsonish = strings.ReplaceAll(jsonish, "True", "true")
	jsonish = strings.ReplaceAll(jsonish, "False", "false")
	jsonish = strings.ReplaceAll(jsonish, "None", "null")
	var parsed interface{}
	if err := json.Unmarshal([]byte(jsonish), &parsed); err == nil {
		return parsed
	}
	return strings.Trim(value, "'\"")
}

// extractXMLAttributeToolCalls extracts tool calls from the XML attribute format
// used by some local providers:
//
//	<tool_call><function=NAME><parameter=KEY>VALUE</parameter>...</function></tool_call>
//
// The vLLM qwen3xml_tool_parser documentation uses unnamed closing tags
// (</parameter>, </function>); tolerate the older named form
// (</parameter=KEY>, </function=NAME>) as well.
//
// Each <parameter=KEY>VALUE</parameter=KEY> pair becomes a key-value entry
// in the JSON-encoded arguments object.
func extractXMLAttributeToolCalls(text string) []extractedToolCall {
	var results []extractedToolCall
	searchStart := 0

	for {
		openStart, openEnd, ok := findCaseInsensitiveTag(text, "tool_call", searchStart)
		if !ok {
			break
		}
		closeStart, closeEnd, ok := findCaseInsensitiveClosingTag(text, "tool_call", openEnd)
		if !ok {
			break
		}

		content := text[openEnd:closeStart]
		if call, ok := parseXMLAttributeToolCallContent(content, len(results)); ok {
			results = append(results, call)
		}

		searchStart = closeEnd
		if searchStart <= openStart {
			searchStart = openStart + 1
		}
	}

	return results
}

func extractXMLAttributeFunctionToolCalls(text string) []extractedToolCall {
	var results []extractedToolCall
	searchStart := 0

	for {
		fnStart, fnOpenEnd, fnName, ok := findCaseInsensitiveTagWithValue(text, "function", searchStart)
		if !ok {
			break
		}
		toolName := strings.TrimSpace(fnName)
		if toolName == "" {
			searchStart = fnOpenEnd
			continue
		}
		_, closeEnd, ok := findCaseInsensitiveClosingTagWithOptionalValue(text, "function", toolName, fnOpenEnd)
		if !ok {
			break
		}
		content := text[fnStart:closeEnd]
		if call, ok := parseXMLAttributeToolCallContent(content, len(results)); ok {
			results = append(results, call)
		}
		searchStart = closeEnd
		if searchStart <= fnStart {
			searchStart = fnStart + 1
		}
	}

	return results
}

func parseXMLAttributeToolCallContent(content string, index int) (extractedToolCall, bool) {
	fnStart, fnOpenEnd, fnName, ok := findCaseInsensitiveTagWithValue(content, "function", 0)
	if !ok {
		return extractedToolCall{}, false
	}
	toolName := strings.TrimSpace(fnName)
	if toolName == "" {
		return extractedToolCall{}, false
	}

	fnBodyEnd := len(content)
	if closeStart, _, ok := findCaseInsensitiveClosingTagWithOptionalValue(content, "function", toolName, fnOpenEnd); ok {
		fnBodyEnd = closeStart
	}
	if fnBodyEnd < fnOpenEnd || fnStart < 0 {
		return extractedToolCall{}, false
	}
	fnContent := content[fnOpenEnd:fnBodyEnd]

	params := make(map[string]interface{})
	paramSearch := 0
	for {
		_, pOpenEnd, key, ok := findCaseInsensitiveTagWithValue(fnContent, "parameter", paramSearch)
		if !ok {
			break
		}
		key = strings.TrimSpace(key)
		if key == "" {
			paramSearch = pOpenEnd
			continue
		}

		valueEnd := len(fnContent)
		nextSearch := pOpenEnd
		if closeStart, closeEnd, ok := findCaseInsensitiveClosingTagWithOptionalValue(fnContent, "parameter", key, pOpenEnd); ok {
			valueEnd = closeStart
			nextSearch = closeEnd
		}
		params[key] = parseXMLParameterValue(fnContent[pOpenEnd:valueEnd])
		if nextSearch <= paramSearch {
			break
		}
		paramSearch = nextSearch
	}
	if len(params) == 0 {
		return extractedToolCall{}, false
	}

	argsJSON, _ := json.Marshal(params)
	return extractedToolCall{
		id:   fmt.Sprintf("extracted_xml_%d", index),
		name: toolName,
		args: string(argsJSON),
	}, true
}

func parseXMLParameterValue(value string) interface{} {
	value = html.UnescapeString(strings.TrimSpace(value))
	if value == "" {
		return ""
	}
	// Preserve the historical qwen3xml behavior for scalar parameters: values
	// like <parameter=limit>3</parameter> remain the string "3". Decode only
	// object/array payloads so nested JSON arguments can be passed through.
	if strings.HasPrefix(value, "{") || strings.HasPrefix(value, "[") {
		var decoded interface{}
		if err := json.Unmarshal([]byte(value), &decoded); err == nil {
			return decoded
		}
	}
	return value
}

func findCaseInsensitiveTag(text, tag string, start int) (int, int, bool) {
	pattern := "<" + strings.ToLower(tag)
	lower := strings.ToLower(text)
	search := start
	for search < len(text) {
		idx := strings.Index(lower[search:], pattern)
		if idx < 0 {
			return 0, 0, false
		}
		idx += search
		end := strings.Index(text[idx:], ">")
		if end < 0 {
			return 0, 0, false
		}
		end += idx + 1
		nameEnd := idx + 1 + len(tag)
		if nameEnd <= len(text) {
			if rest := strings.TrimSpace(text[nameEnd : end-1]); rest == "" {
				return idx, end, true
			}
		}
		search = idx + 1
	}
	return 0, 0, false
}

func findCaseInsensitiveClosingTag(text, tag string, start int) (int, int, bool) {
	lower := strings.ToLower(text)
	pattern := "</" + strings.ToLower(tag)
	search := start
	for search < len(text) {
		idx := strings.Index(lower[search:], pattern)
		if idx < 0 {
			return 0, 0, false
		}
		idx += search
		end := strings.Index(text[idx:], ">")
		if end < 0 {
			return 0, 0, false
		}
		return idx, idx + end + 1, true
	}
	return 0, 0, false
}

func findCaseInsensitiveTagWithValue(text, tag string, start int) (int, int, string, bool) {
	lower := strings.ToLower(text)
	pattern := "<" + strings.ToLower(tag)
	search := start
	for search < len(text) {
		idx := strings.Index(lower[search:], pattern)
		if idx < 0 {
			return 0, 0, "", false
		}
		idx += search
		endRel := strings.Index(text[idx:], ">")
		if endRel < 0 {
			return 0, 0, "", false
		}
		end := idx + endRel + 1
		inside := strings.TrimSpace(text[idx+1 : end-1])
		if len(inside) >= len(tag) && strings.EqualFold(inside[:len(tag)], tag) {
			rest := strings.TrimSpace(inside[len(tag):])
			if strings.HasPrefix(rest, "=") {
				value := strings.TrimSpace(strings.Trim(rest[1:], `"'`))
				return idx, end, value, true
			}
		}
		search = idx + 1
	}
	return 0, 0, "", false
}

func findCaseInsensitiveClosingTagWithOptionalValue(text, tag, value string, start int) (int, int, bool) {
	lower := strings.ToLower(text)
	pattern := "</" + strings.ToLower(tag)
	search := start
	for search < len(text) {
		idx := strings.Index(lower[search:], pattern)
		if idx < 0 {
			return 0, 0, false
		}
		idx += search
		endRel := strings.Index(text[idx:], ">")
		if endRel < 0 {
			return 0, 0, false
		}
		end := idx + endRel + 1
		inside := strings.TrimSpace(text[idx+2 : end-1])
		if len(inside) >= len(tag) && strings.EqualFold(inside[:len(tag)], tag) {
			rest := strings.TrimSpace(inside[len(tag):])
			if rest == "" {
				return idx, end, true
			}
			if strings.HasPrefix(rest, "=") && strings.EqualFold(strings.TrimSpace(strings.Trim(rest[1:], `"'`)), value) {
				return idx, end, true
			}
		}
		search = idx + 1
	}
	return 0, 0, false
}

// --- HTTP request helpers ---

// clientBackoffForAttempt returns the base delay for a given attempt number
// using exponential backoff (2^(attempt-1) * initialBackoff), capped at maxBackoff.
func clientBackoffForAttempt(attempt uint32) (time.Duration, time.Duration) {
	if attempt < 1 {
		return 0, defaultClientMaxBackoff
	}
	multiplier := uint64(1) << (attempt - 1) // 2^(attempt-1)
	delay := defaultClientInitialBackoff * time.Duration(multiplier)
	if delay > defaultClientMaxBackoff {
		delay = defaultClientMaxBackoff
	}
	// Return base delay and a jitter bucket: base + random(0, base)
	return delay, delay
}

// clientJitteredBackoff returns a random delay in [base, 2*base) for attempt.
func clientJitteredBackoff(attempt uint32) time.Duration {
	base, _ := clientBackoffForAttempt(attempt)
	if base == 0 {
		return 0
	}
	jitter := time.Duration(rand.Int63n(int64(base) + 1))
	return base + jitter
}

// doRequestWithRetry wraps an HTTP request function with retry logic using
// exponential backoff with jitter. It retries on retryable errors (timeouts,
// connection failures, 5xx status codes, rate limits) up to maxRetries times.
// The fn argument should perform a single HTTP request and return the response
// (which must have a non-nil Body that will be closed by this method on retry).
func (c *Client) doRequestWithRetry(ctx context.Context, fn func(context.Context) (*http.Response, error)) (*http.Response, error) {
	var lastErr error
	maxRetries := uint32(defaultClientMaxRetries)
	attempts := maxRetries + 1 // first attempt + retries
	for attempt := uint32(1); attempt <= attempts; attempt++ {
		resp, err := fn(ctx)
		if err == nil {
			// Retry only on 429 (rate limit) at the HTTP level. Do NOT retry on 5xx
			// here because the upper-layer SendMessage has its own tool-fallback
			// retry logic for 500 responses (adaptive tool set reduction).
			if resp.StatusCode == 429 && attempt < attempts {
				bodyBytes, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				bodySnippet := string(bodyBytes)
				if len(bodySnippet) > 200 {
					bodySnippet = bodySnippet[:200]
				}
				lastErr = &ApiError{
					Kind:         KindApi,
					ApiStatus:    resp.StatusCode,
					ApiBody:      bodySnippet,
					ApiRetryable: true,
				}
				backoff := clientJitteredBackoff(attempt)
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(backoff):
				}
				continue
			}
			// Non-retryable status or last attempt — return as-is
			return resp, err
		}

		// Check if error is retryable
		if apiErr, ok := err.(*ApiError); ok {
			if apiErr.IsRetryable() && attempt < attempts {
				lastErr = apiErr
				backoff := clientJitteredBackoff(attempt)
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(backoff):
				}
				continue
			}
			return nil, err
		}

		// For non-ApiError types, check if they look retryable
		if isRetryableError(err) && attempt < attempts {
			lastErr = err
			backoff := clientJitteredBackoff(attempt)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
			continue
		}

		return nil, err
	}
	if lastErr != nil {
		return nil, RetriesExhausted(defaultClientMaxRetries+1, asAPIError(lastErr))
	}
	return nil, fmt.Errorf("request failed after %d attempts", defaultClientMaxRetries+1)
}

// asAPIError converts a generic error to an ApiError if possible.
func asAPIError(err error) *ApiError {
	if err == nil {
		return nil
	}
	if apiErr, ok := err.(*ApiError); ok {
		return apiErr
	}
	return &ApiError{
		Kind:    KindIo,
		IoError: err.Error(),
	}
}

func (c *Client) doAnthropicRequest(ctx context.Context, bodyBytes []byte) (*http.Response, error) {
	return c.doRequestWithRetry(ctx, func(ctx context.Context) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/v1/messages", bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, err
		}

		req.Header.Set("Content-Type", "application/json")
		if apiKey := c.providerAPIKey(); apiKey != "" {
			req.Header.Set("x-api-key", apiKey)
		}
		req.Header.Set("anthropic-version", "2023-06-01")

		return c.httpClient.Do(req)
	})
}

// streamOpenAICompatibleFallback streams the request through the existing OpenAI-compatible path.
func (c *Client) streamOpenAICompatibleFallback(ctx context.Context, messages []types.ConversationMessage, opts SendOptions) (<-chan types.AssistantEvent, error) {
	out := make(chan types.AssistantEvent, 64)
	go func() {
		defer close(out)
		reqBody, err := c.buildRequest(messages, opts)
		if err != nil {
			out <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("build request: %v", err)}
			return
		}
		resp, err := c.doOpenAICompatibleRequest(ctx, reqBody)
		if err != nil {
			out <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("API error: %v", err)}
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			bodyBytes, _ := io.ReadAll(resp.Body)
			out <- types.AssistantEvent{Type: "error", TextDelta: c.providerModelSelectionError(ctx, resp.StatusCode, bodyBytes, opts.Model)}
			return
		}
		c.streamOpenAICompatibleResponse(ctx, out, resp.Body)
		out <- types.NewMessageStopEvent()
	}()
	return out, nil
}

// Client.doOpenAICompatibleRequest implements the do open ai compatible request operation for
// the Client receiver.
func (c *Client) doOpenAICompatibleRequest(ctx context.Context, bodyBytes []byte) (*http.Response, error) {
	return c.doRequestWithRetry(ctx, func(ctx context.Context) (*http.Response, error) {
		url := chatCompletionsEndpoint(c.baseURL)
		if c.usesOpenAIResponsesAPI() {
			url = openAIResponsesEndpoint(c.baseURL)
		}
		req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, err
		}

		req.Header.Set("Content-Type", "application/json")
		if bearer := c.providerBearerToken(); bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		c.applyOpenAICodexBackendHeaders(req)

		return c.httpClient.Do(req)
	})
}

// Client.doOpenAICodexBackendRequestWithNoResponseRetry performs Codex backend requests with
// a no-response watchdog. If Codex accepts the connection but sends no response bytes for a
// long time, cancel that attempt and retry before any events have been emitted to the caller.
func (c *Client) doOpenAICodexBackendRequestWithNoResponseRetry(ctx context.Context, bodyBytes []byte) (*http.Response, error) {
	timeout := getCodexNoResponseTimeout()
	if !c.usesOpenAICodexBackend() || timeout <= 0 {
		return c.doOpenAICompatibleRequest(ctx, bodyBytes)
	}
	var lastErr error
	attempts := getCodexNoResponseMaxRetries() + 1
	for attempt := uint32(1); attempt <= attempts; attempt++ {
		attemptCtx, cancel := context.WithCancel(ctx)
		var timedOut uint32
		timer := time.AfterFunc(timeout, func() {
			atomic.StoreUint32(&timedOut, 1)
			cancel()
		})
		resp, err := c.doOpenAICompatibleRequest(attemptCtx, bodyBytes)
		if err == nil {
			resp, err = ensureFirstResponseByte(attemptCtx, resp)
		}
		if err == nil {
			// The watchdog is only intended to protect the pre-stream phase (request
			// setup, response headers, and the first response byte). Once the provider
			// has started streaming, stop the timer so long-running assistant messages
			// are not aborted mid-stream with "context deadline exceeded".
			if !timer.Stop() && atomic.LoadUint32(&timedOut) != 0 {
				if resp != nil && resp.Body != nil {
					resp.Body.Close()
				}
				cancel()
				lastErr = context.DeadlineExceeded
			} else {
				if resp != nil && resp.Body != nil {
					resp.Body = &cancelOnCloseReadCloser{ReadCloser: resp.Body, cancel: cancel}
				} else {
					cancel()
				}
				return resp, nil
			}
		} else {
			timer.Stop()
			cancel()
			lastErr = err
		}
		if ctx.Err() != nil || attempt >= attempts || atomic.LoadUint32(&timedOut) == 0 {
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, err
		}
		backoff := getCodexNoResponseRetryBackoff()
		if backoff > 0 {
			timer := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
	}
	return nil, lastErr
}

func ensureFirstResponseByte(ctx context.Context, resp *http.Response) (*http.Response, error) {
	if resp == nil || resp.Body == nil || resp.StatusCode >= 400 {
		return resp, nil
	}
	type readResult struct {
		n   int
		err error
	}
	buf := make([]byte, 1)
	resultCh := make(chan readResult, 1)
	go func() {
		n, err := resp.Body.Read(buf)
		resultCh <- readResult{n: n, err: err}
	}()
	select {
	case result := <-resultCh:
		if result.n > 0 {
			resp.Body = &prefixedReadCloser{prefix: buf[:result.n], rc: resp.Body}
			return resp, nil
		}
		if result.err == nil || result.err == io.EOF {
			return resp, nil
		}
		resp.Body.Close()
		return nil, result.err
	case <-ctx.Done():
		resp.Body.Close()
		return nil, ctx.Err()
	}
}

type prefixedReadCloser struct {
	prefix []byte
	rc     io.ReadCloser
}

func (r *prefixedReadCloser) Read(p []byte) (int, error) {
	if len(r.prefix) > 0 {
		n := copy(p, r.prefix)
		r.prefix = r.prefix[n:]
		return n, nil
	}
	return r.rc.Read(p)
}

func (r *prefixedReadCloser) Close() error {
	return r.rc.Close()
}

type cancelOnCloseReadCloser struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (r *cancelOnCloseReadCloser) Close() error {
	err := r.ReadCloser.Close()
	if r.cancel != nil {
		r.cancel()
	}
	return err
}

func isNoResponseTimeoutError(err error, attemptCtx context.Context) bool {
	if err == nil {
		return false
	}
	if attemptCtx != nil && attemptCtx.Err() == context.DeadlineExceeded {
		return true
	}
	return false
}

// Client.applyOpenAICodexBackendHeaders implements the apply open ai codex backend headers
// operation for the Client receiver.
func (c *Client) applyOpenAICodexBackendHeaders(req *http.Request) {
	if c == nil || req == nil || !c.usesOpenAICodexBackend() {
		return
	}
	req.Header.Set("Origin", "https://chatgpt.com")
	req.Header.Set("Referer", "https://chatgpt.com/codex")
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "TasteCode/0.1.0")
	}
	if accountID := c.providerChatGPTAccountID(); accountID != "" {
		req.Header.Set("ChatGPT-Account-Id", accountID)
	}
}

// Client.usesOpenAICodexBackend implements the uses open ai codex backend operation for the
// Client receiver.
func (c *Client) usesOpenAICodexBackend() bool {
	return c != nil && c.provider == config.ProviderOpenAI && isOpenAICodexBackendBaseURL(c.baseURL)
}

// Client.providerChatGPTAccountID implements the provider chat gpt account id operation for
// the Client receiver.
func (c *Client) providerChatGPTAccountID() string {
	if c == nil || !c.usesOpenAICodexBackend() {
		return ""
	}
	for _, path := range c.oauthTokenPathCandidates() {
		if !c.shouldUseCodexOAuthTokenFile(path) {
			continue
		}
		if accountID := readCodexOAuthAccountIDFile(path); accountID != "" {
			return accountID
		}
	}
	return ""
}

// --- HTTP client ---

func newSharedHTTPClient(timeout ...time.Duration) *http.Client {
	// Do not set http.Client.Timeout on provider clients. For streaming responses,
	// Client.Timeout is a whole-request deadline that keeps running after headers
	// arrive and will abort otherwise-healthy long responses with
	// "context deadline exceeded" while the assistant is still working. The
	// transport still bounds connection setup, TLS handshakes, and response-header
	// latency; runtime-level watchdogs handle streams that open but produce no
	// content.
	_ = timeout
	return &http.Client{Transport: newStreamingTransport()}
}

// newStreamingTransport implements the new streaming transport operation.
func newStreamingTransport() *http.Transport {
	return &http.Transport{
		Proxy:                  http.ProxyFromEnvironment,
		DialContext:            (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:      true,
		MaxIdleConns:           10,
		MaxIdleConnsPerHost:    5,
		IdleConnTimeout:        90 * time.Second,
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  providerResponseHeaderTimeout,
		ExpectContinueTimeout:  1 * time.Second,
		MaxResponseHeaderBytes: 1 << 20,
	}
}

// defaultBaseURL implements the default base url operation.
func defaultBaseURL(p config.Provider) string {
	switch p {
	case config.ProviderAnthropic:
		return "https://api.anthropic.com"
	case config.ProviderOpenAI:
		return "https://api.openai.com/v1"
	case config.ProviderXAI:
		return "https://api.x.ai/v1"
	case config.ProviderDashScope:
		return "https://dashscope.aliyuncs.com/compatible-mode/v1"
	case config.ProviderDeepSeek:
		return "https://api.deepseek.com"
	case config.ProviderZAI:
		return DefaultZAIBaseURL
	default:
		return "https://api.anthropic.com"
	}
}

// SendOptions holds optional parameters for API calls.
type SendOptions struct {
	Model                  string
	SystemPrompt           string
	Tools                  []ToolDef
	ToolChoice             *ToolChoice
	Temperature            *float64
	TopP                   *float64
	ReasoningEffort        string
	MaxTokens              int
	EffectiveContextWindow uint32
	StopSequences          []string
	ResponseFormat         string
	// FrequencyPenalty and PresencePenalty penalize tokens proportional to
	// how often they have appeared (frequency) or simply whether they have
	// appeared (presence), reducing repetition. Applied to OpenAI-compatible
	// chat-completions requests; ignored by Anthropic (unsupported on that API).
	FrequencyPenalty *float64
	PresencePenalty  *float64
}

// normalizeReasoningEffort implements the normalize reasoning effort operation.
func normalizeReasoningEffort(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "none", "minimal", "low", "medium", "high", "xhigh":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return ""
	}
}

// effectiveMaxTokens implements the effective max tokens operation.
func effectiveMaxTokens(requested int) int {
	if requested > 0 {
		return requested
	}
	return defaultMaxOutputTokens
}
