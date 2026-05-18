// Client abstraction: provider dispatch (Anthropic vs OpenAI-compatible), stream orchestration, model detection, and token tracking across requests.
package api

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const defaultMaxOutputTokens = 4096
const systemPromptDynamicBoundary = "__SYSTEM_PROMPT_DYNAMIC_BOUNDARY__"

// Client is the LLM API client abstraction. It handles provider-specific HTTP calls,
// streaming responses via SSE, and token usage tracking.
type Client struct {
	httpClient             *http.Client
	cfg                    *config.RuntimeConfig
	provider               config.Provider
	baseURL                string
	apiKey                 string
	openAIAPI              string
	apiKeyEnv              string
	authMode               string
	oauthProvider          string
	oauthTokenEnv          string
	oauthTokenPath         string
	localOpenAICompatible  bool
	vmlxAPI                bool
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

	model := "claude-sonnet-4-20250514" // default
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
	}
	if cfg.FeatureConfig.BaseURL != nil && strings.TrimSpace(*cfg.FeatureConfig.BaseURL) != "" {
		baseURL = strings.TrimSpace(*cfg.FeatureConfig.BaseURL)
		configHasExplicitBaseURL = true
	}
	if namedProvider != nil && strings.TrimSpace(namedProvider.BaseURL) != "" {
		baseURL = strings.TrimSpace(namedProvider.BaseURL)
		configHasExplicitBaseURL = true
	}
	if envBaseURL := lmStudioBaseURLEnvValue(); preferLMStudioNative && envBaseURL != "" && !configHasExplicitBaseURL {
		baseURL = envBaseURL
	} else if envBaseURL := vmlxBaseURLEnvValue(); preferVMLX && envBaseURL != "" && !configHasExplicitBaseURL {
		baseURL = envBaseURL
	} else if envBaseURL := config.ProviderBaseURLEnvValue(provider); !preferLMStudioNative && !preferVMLX && envBaseURL != "" && !configHasExplicitBaseURL {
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
		openAIAPI:              resolveOpenAIAPI(provider, baseURL, authSettings),
		apiKeyEnv:              authSettings.apiKeyEnv,
		authMode:               authSettings.authMode,
		oauthProvider:          authSettings.oauthProvider,
		oauthTokenEnv:          authSettings.oauthTokenEnv,
		oauthTokenPath:         authSettings.oauthTokenPath,
		localOpenAICompatible:  authSettings.localOpenAICompatible,
		vmlxAPI:                preferVMLX || authSettings.vmlxAPI,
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
	apiKeyEnv             string
	authMode              string
	oauthProvider         string
	oauthTokenEnv         string
	oauthTokenPath        string
	localOpenAICompatible bool
	vmlxAPI               bool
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
	case "openai", "openai-compatible", "openai_compatible", "local", "lmstudio", "lm-studio", "lm_studio", "vmlx", "mlx-studio", "mlx_studio", "mlxstudio", "local-openai", "local_openai", "chatgpt", "codex":
		return config.ProviderOpenAI, true
	case "xai", "grok":
		return config.ProviderXAI, true
	case "dashscope":
		return config.ProviderDashScope, true
	default:
		return config.ProviderOpenAI, false
	}
}

func resolveClientAuthSettings(cfg *config.RuntimeConfig, provider config.Provider, baseURL string, named *config.ProviderEndpointConfig) clientAuthSettings {
	var settings clientAuthSettings
	if cfg != nil {
		settings.openAIAPI = strings.TrimSpace(cfg.FeatureConfig.OpenAIAPI)
		settings.apiKey = strings.TrimSpace(cfg.FeatureConfig.APIKey)
		settings.apiKeyEnv = strings.TrimSpace(cfg.FeatureConfig.APIKeyEnv)
		settings.authMode = strings.TrimSpace(cfg.FeatureConfig.Auth)
		settings.oauthProvider = strings.TrimSpace(cfg.FeatureConfig.OAuthProvider)
		settings.oauthTokenEnv = strings.TrimSpace(cfg.FeatureConfig.OAuthTokenEnv)
		settings.oauthTokenPath = strings.TrimSpace(cfg.FeatureConfig.OAuthTokenPath)
		if cfg.FeatureConfig.DefaultProvider != nil {
			settings.inferOAuthFromAlias(*cfg.FeatureConfig.DefaultProvider)
			settings.inferLMStudioFromAlias(*cfg.FeatureConfig.DefaultProvider)
			settings.inferVMLXFromAlias(*cfg.FeatureConfig.DefaultProvider)
			if valueLooksLocalOpenAICompatible(*cfg.FeatureConfig.DefaultProvider) {
				settings.localOpenAICompatible = true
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
		settings.finalizeProviderDefaults()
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
		settings.inferLMStudioFromAlias(endpoint.Type)
		settings.inferVMLXFromAlias(endpoint.Type)
		break
	}
	settings.finalizeProviderDefaults()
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
	if strings.TrimSpace(endpoint.APIKeyEnv) != "" {
		s.apiKeyEnv = strings.TrimSpace(endpoint.APIKeyEnv)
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

func (s *clientAuthSettings) inferLMStudioFromAlias(value string) {
	if !valueLooksLMStudioNative(value) {
		return
	}
	s.localOpenAICompatible = true
	if strings.TrimSpace(s.openAIAPI) == "" {
		s.openAIAPI = "lmstudio"
	}
}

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

func (s *clientAuthSettings) finalizeProviderDefaults() {
	if normalizeOpenAIAPI(s.openAIAPI) == "lmstudio" && strings.TrimSpace(s.apiKeyEnv) == "" {
		s.apiKeyEnv = DefaultLMStudioAPIKeyEnv
	}
}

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
	if isOfficialOpenAIBaseURL(baseURL) {
		return "responses"
	}
	if settings.localOpenAICompatible && isLocalOpenAICompatibleBaseURL(baseURL) {
		return "responses"
	}
	return "chat_completions"
}

var openAICodexBackendBaseURL = "https://chatgpt.com/backend-api/codex"

func CodexBackendBaseURL() string {
	return openAICodexBackendBaseURL
}

func shouldUseOpenAICodexBackend(provider config.Provider, baseURL string, settings clientAuthSettings, named *config.ProviderEndpointConfig, defaultProvider *string) bool {
	if provider != config.ProviderOpenAI || !codexOAuthAuthSettings(settings, named, defaultProvider) {
		return false
	}
	if defaultProvider != nil && valueLooksCodexOAuth(*defaultProvider) && isLocalOpenAICompatibleBaseURL(baseURL) {
		return true
	}
	if strings.TrimSpace(baseURL) == "" || isOfficialOpenAIBaseURL(baseURL) {
		return true
	}
	return isOpenAICodexBackendBaseURL(baseURL)
}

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

func valueLooksCodexOAuth(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "codex", "chatgpt", "openai-codex", "openai_codex":
		return true
	default:
		return false
	}
}

func valueLooksLocalOpenAICompatible(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "local", "lmstudio", "lm-studio", "lm_studio", "vmlx", "mlx-studio", "mlx_studio", "mlxstudio", "local-openai", "local_openai", "openai-compatible", "openai_compatible":
		return true
	default:
		return false
	}
}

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

func modelCapabilitiesFromNames(names []string) []ModelCapability {
	capabilities := make([]ModelCapability, 0, len(names))
	for _, name := range names {
		if capability, ok := ParseModelCapability(name); ok {
			capabilities = append(capabilities, capability)
		}
	}
	return capabilities
}

func providerKindFromString(provider string) ProviderKind {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "anthropic", "claude":
		return ProviderAnthropic
	case "xai", "grok":
		return ProviderXAI
	case "openai", "dashscope", "openai-compatible", "openai_compatible", "vmlx", "mlx-studio", "mlx_studio", "mlxstudio":
		return ProviderOpenAI
	default:
		return ProviderUnknown
	}
}

func providerKindFromConfig(provider config.Provider) ProviderKind {
	switch provider {
	case config.ProviderAnthropic:
		return ProviderAnthropic
	case config.ProviderXAI:
		return ProviderXAI
	case config.ProviderOpenAI, config.ProviderDashScope:
		return ProviderOpenAI
	default:
		return ProviderUnknown
	}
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

	req, err := http.NewRequestWithContext(ctx, "GET", c.providerModelsEndpoint(), nil)
	if err != nil {
		return err
	}

	switch c.provider {
	case config.ProviderAnthropic:
		req.Header.Set("anthropic-version", "2023-06-01")
		if c.apiKey != "" {
			req.Header.Set("x-api-key", c.apiKey)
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
			// For OpenAI-compatible providers, prepend system message if present.
			if opts.SystemPrompt != "" {
				sysMsg := InputMessage{
					Role:    "system",
					Content: []InputContentBlock{{Type: "text", Text: &opts.SystemPrompt}},
				}
				inputMessages := make([]InputMessage, 0, len(messages)+1)
				inputMessages = append(inputMessages, sysMsg)
				for _, msg := range messages {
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
		if opts.SystemPrompt != "" {
			sysMsg := InputMessage{
				Role:    "system",
				Content: []InputContentBlock{{Type: "text", Text: &opts.SystemPrompt}},
			}
			inputMessages := make([]InputMessage, 0, len(messages)+1)
			inputMessages = append(inputMessages, sysMsg)
			for _, msg := range messages {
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
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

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

func textFromAssistantEvents(events []types.AssistantEvent) string {
	var out strings.Builder
	for _, event := range events {
		if event.TextDelta != "" {
			out.WriteString(event.TextDelta)
		}
	}
	return out.String()
}

// buildRequest constructs the JSON request body for the configured provider.
func (c *Client) buildRequest(messages []types.ConversationMessage, opts SendOptions) ([]byte, error) {
	return c.buildRequestWithStream(messages, opts, true)
}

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
		if opts.SystemPrompt != "" {
			msgArray = append(msgArray, map[string]interface{}{
				"role":    "system",
				"content": opts.SystemPrompt,
			})
		}
		for _, msg := range messages {
			msgArray = append(msgArray, translateMessage(&msg, wireModel)...)
		}
		reqBody["messages"] = sanitizeToolMessagePairing(msgArray)
		if len(opts.Tools) > 0 {
			reqBody["tools"] = openAICompatibleTools(opts.Tools)
		}
		if opts.ToolChoice != nil {
			reqBody["tool_choice"] = openAICompatibleToolChoice(opts.ToolChoice)
		}
		if effort := normalizeReasoningEffort(opts.ReasoningEffort); effort != "" && isReasoningModel(wireModel) {
			reqBody["reasoning_effort"] = effort
		}
		if stream && c.provider == config.ProviderOpenAI {
			reqBody["stream_options"] = map[string]interface{}{"include_usage": true}
		}
		if c.provider == config.ProviderOpenAI && !c.usesOpenAICodexBackend() {
			reqBody["prompt_cache_key"] = openAIPromptCacheKey("chat_completions", wireModel, opts.SystemPrompt, opts.Tools)
		}
	}

	return json.Marshal(reqBody)
}

func (c *Client) usesOpenAIResponsesAPI() bool {
	return c != nil && c.provider == config.ProviderOpenAI && normalizeOpenAIAPI(c.openAIAPI) == "responses"
}

func (c *Client) usesLMStudioAPI() bool {
	return c != nil && c.provider == config.ProviderOpenAI && normalizeOpenAIAPI(c.openAIAPI) == "lmstudio"
}

// buildOpenAIResponsesRequest builds the documented POST /v1/responses payload.
// Reference: https://developers.openai.com/api/reference/resources/responses/methods/create
func (c *Client) buildOpenAIResponsesRequest(messages []types.ConversationMessage, opts SendOptions, model string, maxTokens int, stream bool) ([]byte, error) {
	wireModel := stripRoutingPrefix(model)
	payload := map[string]interface{}{
		"model":  wireModel,
		"input":  openAIResponsesInput(messages),
		"stream": stream,
		"store":  !c.usesOpenAICodexBackend(),
	}
	if !c.usesOpenAICodexBackend() {
		payload["max_output_tokens"] = maxTokens
	}
	if strings.TrimSpace(opts.SystemPrompt) != "" {
		payload["instructions"] = opts.SystemPrompt
	}
	if !c.usesOpenAICodexBackend() {
		payload["prompt_cache_key"] = openAIPromptCacheKey("responses", wireModel, opts.SystemPrompt, opts.Tools)
	}
	if opts.Temperature != nil && !isReasoningModel(wireModel) && !c.usesOpenAICodexBackend() {
		payload["temperature"] = *opts.Temperature
	}
	if effort := normalizeReasoningEffort(opts.ReasoningEffort); effort != "" && isReasoningModel(wireModel) && !c.usesOpenAICodexBackend() {
		payload["reasoning"] = map[string]interface{}{"effort": effort}
	}
	if len(opts.Tools) > 0 {
		payload["tools"] = c.openAIResponsesTools(opts.Tools)
	}
	if opts.ToolChoice != nil {
		payload["tool_choice"] = openAIResponsesToolChoice(opts.ToolChoice)
	}
	return json.Marshal(payload)
}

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

func stableSystemPromptPrefix(systemPrompt string) string {
	systemPrompt = strings.TrimSpace(systemPrompt)
	if idx := strings.Index(systemPrompt, systemPromptDynamicBoundary); idx >= 0 {
		return strings.TrimSpace(systemPrompt[:idx])
	}
	return systemPrompt
}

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
	if len(input) == 0 {
		return []map[string]interface{}{{"role": "user", "content": ""}}
	}
	return input
}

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

func (c *Client) openAIResponsesTools(tools []ToolDef) []map[string]interface{} {
	if c != nil && c.UsesLocalOpenAIResponsesAPI() {
		return openAIResponsesToolsWithStrictMode(tools, false)
	}
	return openAIResponsesToolsWithStrictMode(tools, true)
}

func openAIResponsesTools(tools []ToolDef) []map[string]interface{} {
	return openAIResponsesToolsWithStrictMode(tools, true)
}

func openAIResponsesToolsWithStrictMode(tools []ToolDef, strict bool) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(tools))
	for _, tool := range tools {
		entry := map[string]interface{}{
			"type":       "function",
			"name":       tool.Name,
			"parameters": normalizeOpenAIResponsesParametersWithStrictMode(tool.InputSchema, strict),
		}
		if strict {
			entry["strict"] = true
		}
		if tool.Description != nil {
			entry["description"] = *tool.Description
		}
		result = append(result, entry)
	}
	return result
}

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

func defaultJSONString(value string) string {
	if strings.TrimSpace(value) == "" {
		return "{}"
	}
	return value
}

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
		result = append(result, map[string]interface{}{
			"type":     "function",
			"function": function,
		})
	}
	return result
}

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

func openAICompatibleFallbackToolSets(messages []types.ConversationMessage, tools []ToolDef) [][]ToolDef {
	var result [][]ToolDef
	if inferred := inferOpenAICompatibleTools(messages, tools); len(inferred) > 0 {
		result = append(result, inferred)
	}
	result = append(result, openAICompatibleFallbackTools(tools))
	return result
}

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

func latestUserText(messages []types.ConversationMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == types.MessageRoleUser {
			return messages[i].TextContent()
		}
	}
	return ""
}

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

func normalizeOpenAIResponsesParameters(schema json.RawMessage) map[string]interface{} {
	return normalizeOpenAIResponsesParametersWithStrictMode(schema, true)
}

func normalizeOpenAIResponsesParametersWithStrictMode(schema json.RawMessage, strict bool) map[string]interface{} {
	params := normalizeOpenAIParameters(schema)
	if strict {
		normalizeOpenAIResponsesStrictSchema(params)
	}
	return params
}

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

func normalizeOpenAIResponsesSchemaSubset(obj map[string]interface{}) {
	// The Responses strict-schema validator accepts a JSON Schema subset. Some
	// common annotations, including format:"uri", are rejected for function tools.
	delete(obj, "format")
}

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

func openAISchemaLooksObject(obj map[string]interface{}) bool {
	if openAISchemaHasType(obj, "object") {
		return true
	}
	_, hasProps := obj["properties"]
	return hasProps
}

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

func openAIResponsesOptionalPropertyKeepsConcreteShape(key string, prop interface{}) bool {
	return isAllowedMountsKey(key) && openAISchemaValueHasType(prop, "array")
}

func openAISchemaValueHasType(value interface{}, want string) bool {
	obj, ok := value.(map[string]interface{})
	if !ok {
		return false
	}
	return openAISchemaHasType(obj, want)
}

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

func openAIEnumContainsNull(values []interface{}) bool {
	for _, value := range values {
		if value == nil {
			return true
		}
	}
	return false
}

func openAITypeListContains(values []interface{}, want string) bool {
	for _, value := range values {
		if text, ok := value.(string); ok && text == want {
			return true
		}
	}
	return false
}

func openAIStringListContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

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
					events <- types.NewTextDeltaEvent(event.Delta.Text)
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

		if err := c.processOpenAICompatibleChunk(dataStr, currentEvent, events, &currentText, &totalPromptTokens, &totalCompletionTokens, &stopReasonEmitted, toolCalls, emittedToolCalls); err != nil {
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
	if sawDataFrame && !stopReasonEmitted {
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

func (c *Client) processOpenAICompatibleChunk(dataStr, eventName string, events chan<- types.AssistantEvent, currentText *strings.Builder, totalPromptTokens, totalCompletionTokens *int, stopReasonEmitted *bool, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) error {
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
		if content := textFromOpenAIContent(choice.Delta.Content); content != "" {
			events <- types.NewTextDeltaEvent(content)
			currentText.WriteString(content)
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
		}
		if choice.FinishReason != "" {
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
			events <- types.NewTextDeltaEvent(text)
			currentText.WriteString(text)
		}
	case "response.reasoning_text.delta", "response.reasoning.delta", "response.reasoning_summary_text.delta":
		text := textFromUntypedProviderContent(frame["delta"])
		if text != "" {
			events <- types.NewReasoningDeltaEvent(text)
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

func emitOpenAIResponsesRawResponse(events chan<- types.AssistantEvent, currentText *strings.Builder, body []byte, totalPromptTokens, totalCompletionTokens *int, stopReasonEmitted *bool, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) error {
	payload, err := openAIResponsesPayloadFromBody(body)
	if err != nil {
		return err
	}
	emitOpenAIResponsesResponsePayload(events, currentText, payload, totalPromptTokens, totalCompletionTokens, stopReasonEmitted, toolCalls, emittedToolCalls)
	return nil
}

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

func openAIResponsesFinishReason(response map[string]interface{}) string {
	if reason := finishReasonFromProviderPayload(response); reason != "" {
		return reason
	}
	return "end_turn"
}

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

func recordOpenAIResponsesFunctionCallItem(index uint32, item map[string]interface{}, toolCalls map[uint32]*openAICompatibleToolCallState) {
	state := toolCalls[index]
	if state == nil {
		state = &openAICompatibleToolCallState{}
		toolCalls[index] = state
	}
	mergeOpenAIResponsesFunctionCallItem(state, item)
}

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

func emitOpenAIResponsesCompletedText(events chan<- types.AssistantEvent, currentText *strings.Builder, text string) {
	text = strings.TrimRight(text, "\n")
	if strings.TrimSpace(text) == "" {
		return
	}
	emitted := currentText.String()
	if emitted == text {
		return
	}
	if strings.HasPrefix(text, emitted) {
		text = strings.TrimPrefix(text, emitted)
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	events <- types.NewTextDeltaEvent(text)
	currentText.WriteString(text)
}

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

func uint32FromInterface(value interface{}) uint32 {
	n := intFromInterface(value)
	if n < 0 {
		return 0
	}
	return uint32(n)
}

func uint32FromNonNegativeInt(value int) uint32 {
	if value < 0 {
		return 0
	}
	return uint32(value)
}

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

func flushOpenAICompatibleToolCallIndex(events chan<- types.AssistantEvent, toolCalls map[uint32]*openAICompatibleToolCallState, index uint32, emittedToolCalls map[string]struct{}) {
	state := toolCalls[index]
	if state == nil {
		return
	}
	if emitOpenAICompatibleToolUse(events, state, emittedToolCalls) {
		delete(toolCalls, index)
	}
}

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

func emitOpenAICompatibleToolUse(events chan<- types.AssistantEvent, state *openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) bool {
	if state == nil || state.id == "" || state.name == "" {
		return false
	}
	if emittedToolCalls != nil {
		if _, ok := emittedToolCalls[state.id]; ok {
			return false
		}
		emittedToolCalls[state.id] = struct{}{}
	}
	events <- types.NewToolUseEvent(state.id, state.name, normalizeOpenAICompatibleToolInput(state.name, state.arguments.String()))
	return true
}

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

func isAllowedMountsKey(key string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(key), "_", ""), "-", ""))
	return normalized == "allowedmounts"
}

type openAICompatibleStreamChunk struct {
	Choices []struct {
		Delta struct {
			Role      string          `json:"role,omitempty"`
			Content   json.RawMessage `json:"content,omitempty"`
			ToolCalls []struct {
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

// --- HTTP request helpers ---

func (c *Client) doAnthropicRequest(ctx context.Context, bodyBytes []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/v1/messages", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	return c.httpClient.Do(req)
}

func (c *Client) doOpenAICompatibleRequest(ctx context.Context, bodyBytes []byte) (*http.Response, error) {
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
}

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

func (c *Client) usesOpenAICodexBackend() bool {
	return c != nil && c.provider == config.ProviderOpenAI && isOpenAICodexBackendBaseURL(c.baseURL)
}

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
	client := &http.Client{Transport: newStreamingTransport()}
	if len(timeout) > 0 && timeout[0] > 0 {
		client.Timeout = timeout[0]
	}
	return client
}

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
	ReasoningEffort        string
	MaxTokens              int
	EffectiveContextWindow uint32
	StopSequences          []string
}

func normalizeReasoningEffort(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "none", "minimal", "low", "medium", "high", "xhigh":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return ""
	}
}

func effectiveMaxTokens(requested int) int {
	if requested > 0 {
		return requested
	}
	return defaultMaxOutputTokens
}
