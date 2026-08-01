// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	commandspkg "github.com/autobytaste-lab/tastecode-go/internal/commands"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
)

// replTUIProviderInfo implements the repl tui provider info operation.
func replTUIProviderInfo(cfg *config.RuntimeConfig, client *api.Client) *tui.BubbleREPLProviderInfo {
	if client == nil {
		return nil
	}
	provider := client.Provider().String()
	if cfg != nil {
		provider = firstNonEmptyString(providerLabelFromFeature(cfg.FeatureConfig), provider)
	}
	return &tui.BubbleREPLProviderInfo{
		Model:      client.Model(),
		Provider:   provider,
		ContextMax: contextWindowMaxForClient(client),
	}
}

// replProviderChoices implements the repl provider choices operation.
func replProviderChoices(cfg *config.RuntimeConfig, client *api.Client, initialLocalBaseURL string, initialLocalModel string) []commandspkg.ProviderChoice {
	activeProvider := ""
	activeModel := ""
	activeBaseURL := ""
	if client != nil {
		activeProvider = client.Provider().String()
		activeModel = client.Model()
		activeBaseURL = client.BaseURL()
	}
	if cfg != nil {
		activeProvider = firstNonEmptyString(providerLabelFromFeature(cfg.FeatureConfig), activeProvider)
		if cfg.FeatureConfig.Model != nil {
			activeModel = firstNonEmptyString(strings.TrimSpace(*cfg.FeatureConfig.Model), activeModel)
		}
		if cfg.FeatureConfig.BaseURL != nil {
			activeBaseURL = firstNonEmptyString(strings.TrimSpace(*cfg.FeatureConfig.BaseURL), activeBaseURL)
		}
	}
	activeID := normalizeProviderChoiceID(activeProvider)
	localModel := initialLocalModel
	localBaseURL := initialLocalBaseURL
	if activeID == "local" {
		localModel = firstNonEmptyString(activeModel, localModel)
		localBaseURL = firstNonEmptyString(activeBaseURL, localBaseURL)
	}

	codexStatus := api.CodexOAuthStatus("")
	codexDetail := fmt.Sprintf("run `tastecode auth login --manual --token-path %s`", api.CodexOAuthDefaultTokenPath())
	if codexStatus.Valid {
		codexDetail = fmt.Sprintf("OAuth ready at %s", codexStatus.Path)
	} else if !codexStatus.Exists {
		codexDetail = fmt.Sprintf("OAuth token not found at %s", codexStatus.Path)
	} else if codexStatus.Expired {
		codexDetail = fmt.Sprintf("OAuth token expired at %s", codexStatus.ExpiresAt.Format(time.RFC3339))
	}
	openAIKeyReady := strings.TrimSpace(os.Getenv("OPENAI_API_KEY")) != ""
	openAIDetail := "OPENAI_API_KEY is not set"
	if openAIKeyReady {
		openAIDetail = "OPENAI_API_KEY is set"
	}
	var codexEndpoint, localEndpoint, vmlxEndpoint, openAIEndpoint config.ProviderEndpointConfig
	if cfg != nil {
		codexEndpoint = cfg.FeatureConfig.Providers["codex"]
		localEndpoint = cfg.FeatureConfig.Providers["local"]
		vmlxEndpoint = cfg.FeatureConfig.Providers["vmlx"]
		openAIEndpoint = cfg.FeatureConfig.Providers["openai"]
	}
	codexOpenAIAPI := firstNonEmptyString(codexEndpoint.OpenAIAPI, "responses")
	localOpenAIAPI := firstNonEmptyString(localEndpoint.OpenAIAPI, "responses")
	vmlxOpenAIAPI := firstNonEmptyString(vmlxEndpoint.OpenAIAPI, "chat_completions")
	openAIAPI := firstNonEmptyString(openAIEndpoint.OpenAIAPI, "responses")
	codexConversationDisplay := firstNonEmptyString(codexEndpoint.ConversationDisplay, "codex")
	localConversationDisplay := firstNonEmptyString(localEndpoint.ConversationDisplay, "lmstudio")
	vmlxConversationDisplay := firstNonEmptyString(vmlxEndpoint.ConversationDisplay, "lmstudio")
	openAIConversationDisplay := firstNonEmptyString(openAIEndpoint.ConversationDisplay, "codex")
	codexEnabled := providerChoiceEnabled(cfg, "codex")
	localEnabled := providerChoiceEnabled(cfg, "local")
	vmlxEnabled := providerChoiceEnabled(cfg, "vmlx")
	openAIEnabled := providerChoiceEnabled(cfg, "openai")

	choices := []commandspkg.ProviderChoice{
		{
			ID:                  "codex",
			Label:               "codex",
			Type:                "codex",
			Provider:            "openai",
			Model:               choiceModelForActive(activeID == "codex", activeModel, api.DefaultCodexModel),
			BaseURL:             api.CodexBackendBaseURL(),
			OpenAIAPI:           codexOpenAIAPI,
			Auth:                "oauth",
			ConversationDisplay: codexConversationDisplay,
			Enabled:             codexEnabled,
			Available:           codexEnabled && codexStatus.Valid,
			Active:              activeID == "codex",
			Detail:              codexDetail,
		},
		{
			ID:                  "local",
			Label:               "local",
			Type:                "openai-compatible",
			Provider:            "openai-compatible",
			Model:               firstNonEmptyString(localModel, "qwopus3.6-27b-v1-preview"),
			BaseURL:             firstNonEmptyString(localBaseURL, "http://localhost:1234/v1"),
			OpenAIAPI:           localOpenAIAPI,
			Auth:                "none",
			Local:               true,
			ConversationDisplay: localConversationDisplay,
			Enabled:             localEnabled,
			Available:           localEnabled,
			Active:              activeID == "local",
			Detail:              "OpenAI-compatible local endpoint",
		},
		{
			ID:                  "vmlx",
			Label:               "vMLX",
			Type:                "vmlx",
			Provider:            "vmlx",
			Model:               choiceModelForActive(activeID == "vmlx", activeModel, api.DefaultVMLXModel),
			BaseURL:             firstNonEmptyString(vmlxEndpoint.BaseURL, api.DefaultVMLXBaseURL),
			OpenAIAPI:           vmlxOpenAIAPI,
			Auth:                "none",
			Local:               true,
			ConversationDisplay: vmlxConversationDisplay,
			Enabled:             vmlxEnabled,
			Available:           vmlxEnabled,
			Active:              activeID == "vmlx",
			Detail:              "vMLX local OpenAI-compatible endpoint",
		},
		{
			ID:                  "openai",
			Label:               "openai",
			Type:                "openai",
			Provider:            "openai",
			Model:               choiceModelForActive(activeID == "openai", activeModel, ""),
			BaseURL:             "https://api.openai.com/v1",
			OpenAIAPI:           openAIAPI,
			Auth:                "api_key",
			ConversationDisplay: openAIConversationDisplay,
			Enabled:             openAIEnabled,
			Available:           openAIEnabled,
			Active:              activeID == "openai",
			Detail:              openAIDetail,
		},
	}
	if cfg == nil || len(cfg.FeatureConfig.Providers) == 0 {
		return choices
	}
	seen := map[string]bool{"codex": true, "local": true, "vmlx": true, "openai": true}
	ids := make([]string, 0, len(cfg.FeatureConfig.Providers))
	for id := range cfg.FeatureConfig.Providers {
		normalized := normalizeProviderChoiceID(id)
		if seen[normalized] || seen[strings.ToLower(strings.TrimSpace(id))] {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		endpoint := cfg.FeatureConfig.Providers[id]
		enabled := endpoint.Enabled == nil || *endpoint.Enabled
		auth := firstNonEmptyString(endpoint.Auth, cfg.FeatureConfig.Auth, "default")
		choices = append(choices, commandspkg.ProviderChoice{
			ID:                  id,
			Label:               id,
			Type:                endpoint.Type,
			Provider:            firstNonEmptyString(endpoint.Type, "provider"),
			Model:               choiceModelForActive(activeID == normalizeProviderChoiceID(id), activeModel, ""),
			BaseURL:             endpoint.BaseURL,
			OpenAIAPI:           endpoint.OpenAIAPI,
			Auth:                auth,
			Local:               endpoint.Local,
			ConversationDisplay: providerConversationDisplayForEndpoint(id, endpoint),
			Enabled:             enabled,
			Available:           enabled,
			Active:              activeID == normalizeProviderChoiceID(id),
			Detail:              "configured provider profile",
		})
	}
	return choices
}

// providerChoiceEnabled reports whether the provider is enabled in config. Before a provider
// registry exists, built-ins stay enabled for compatibility. Once Brain provider settings exist,
// missing built-in entries remain enabled so they are still selectable from the switcher menu;
// the Brain page itself can override individual providers via explicit saved settings.
func providerChoiceEnabled(cfg *config.RuntimeConfig, id string) bool {
	if cfg == nil || len(cfg.FeatureConfig.Providers) == 0 {
		return true
	}
	endpoint, ok := cfg.FeatureConfig.Providers[id]
	if !ok {
		// Built-in providers stay enabled for selection even when absent from the custom registry.
		return true
	}
	if endpoint.Enabled == nil {
		return true
	}
	return *endpoint.Enabled
}

// providerConversationDisplayForEndpoint implements the provider conversation display for
// endpoint operation.
func providerConversationDisplayForEndpoint(id string, endpoint config.ProviderEndpointConfig) string {
	if display := strings.TrimSpace(endpoint.ConversationDisplay); display != "" {
		return normalizeProviderConversationDisplay(display)
	}
	if endpoint.Local || normalizeProviderChoiceID(id) == "local" || normalizeProviderChoiceID(id) == "vmlx" || valueLooksVMLXProvider(endpoint.Type) || baseURLLooksLocal(endpoint.BaseURL) {
		return "lmstudio"
	}
	if strings.EqualFold(strings.TrimSpace(endpoint.Type), "codex") {
		return "codex"
	}
	return "auto"
}

// choiceModelForActive implements the choice model for active operation.
func choiceModelForActive(active bool, activeModel string, fallback string) string {
	if active {
		return firstNonEmptyString(activeModel, fallback)
	}
	return fallback
}

// providerLabelFromFeature implements the provider label from feature operation.
func providerLabelFromFeature(feature config.RuntimeFeatureConfig) string {
	auth := strings.ToLower(strings.TrimSpace(feature.Auth))
	oauthProvider := strings.ToLower(strings.TrimSpace(feature.OAuthProvider))
	if auth == "oauth" && oauthProvider != "" {
		return normalizeProviderChoiceID(oauthProvider)
	}
	if feature.DefaultProvider != nil {
		provider := normalizeProviderChoiceID(*feature.DefaultProvider)
		if provider == "openai" && baseURLLooksLocal(stringPtrValue(feature.BaseURL)) {
			return "local"
		}
		return provider
	}
	if strings.TrimSpace(feature.OpenAIAPI) != "" && baseURLLooksLocal(stringPtrValue(feature.BaseURL)) {
		return "local"
	}
	return ""
}

// normalizeProviderChoiceID implements the normalize provider choice id operation.
func normalizeProviderChoiceID(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	alias := strings.NewReplacer("_", "-", " ", "-").Replace(normalized)
	for strings.Contains(alias, "--") {
		alias = strings.ReplaceAll(alias, "--", "-")
	}
	if strings.Contains(alias, "vllm") {
		return "vllm"
	}
	switch normalized {
	case "chatgpt", "openai-codex", "openai_codex":
		return "codex"
	case "vmlx", "mlxstudio", "mlx-studio", "mlx_studio":
		return "vmlx"
	case "lmstudio", "local-openai", "openai-compatible", "openai_compatible":
		return "local"
	case "api-key", "apikey":
		return "openai"
	default:
		return normalized
	}
}

// valueLooksVMLXProvider implements the value looks vmlx provider operation.
func valueLooksVMLXProvider(value string) bool {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "_", "-")) {
	case "vmlx", "mlx-studio", "mlxstudio":
		return true
	default:
		return false
	}
}

// preferredLocalBaseURL implements the preferred local base url operation.
func preferredLocalBaseURL(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && baseURLLooksLocal(value) {
			return value
		}
	}
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return "http://localhost:1234/v1"
}

// baseURLLooksLocal implements the base url looks local operation.
func baseURLLooksLocal(value string) bool {
	host := baseURLHost(value)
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

// baseURLHost implements the base url host operation.
func baseURLHost(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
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

// preferredLocalModel implements the preferred local model operation.
func preferredLocalModel(model string) string {
	model = strings.TrimSpace(model)
	if model != "" && localModelLooksLocal(model) {
		return model
	}
	return "qwopus3.6-27b-v1-preview"
}

// localModelLooksLocal implements the local model looks local operation.
func localModelLooksLocal(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	if model == "" {
		return false
	}
	officialPrefixes := []string{
		"gpt-", "o1", "o3", "o4", "o5", "claude", "gemini", "dall-e", "tts-", "whisper-",
	}
	for _, prefix := range officialPrefixes {
		if strings.HasPrefix(model, prefix) {
			return false
		}
	}
	if strings.HasPrefix(model, "openai/") || strings.HasPrefix(model, "anthropic/") || strings.HasPrefix(model, "xai/") {
		return false
	}
	return true
}

// firstNonEmptyString implements the first non empty string operation.
func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

// stringPtrValue implements the string ptr value operation.
func stringPtrValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

// boolPtr implements the bool ptr operation.
func boolPtr(value bool) *bool {
	return &value
}

// cloneProviderEndpointConfigMap implements the clone provider endpoint config map operation.
func cloneProviderEndpointConfigMap(values map[string]config.ProviderEndpointConfig) map[string]config.ProviderEndpointConfig {
	cloned := make(map[string]config.ProviderEndpointConfig, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

// setBaseURLEnvForProviderType implements the set base url env for provider type operation.
func setBaseURLEnvForProviderType(providerType string, baseURL string) {
	providerType = strings.ToLower(strings.TrimSpace(providerType))
	var provider config.Provider
	switch providerType {
	case "anthropic", "claude":
		provider = config.ProviderAnthropic
	case "openai", "openai-compatible", "openai_compatible", "chatgpt", "codex":
		provider = config.ProviderOpenAI
	case "vmlx", "mlx-studio", "mlx_studio", "mlxstudio":
		if strings.TrimSpace(baseURL) != "" {
			_ = os.Setenv("VMLX_BASE_URL", strings.TrimSpace(baseURL))
			_ = os.Setenv("OPENAI_BASE_URL", strings.TrimSpace(baseURL))
		}
		return
	case "xai", "grok":
		provider = config.ProviderXAI
	case "dashscope":
		provider = config.ProviderDashScope
	default:
		return
	}
	if envName := config.ProviderBaseURLEnv(provider); envName != "" && strings.TrimSpace(baseURL) != "" {
		_ = os.Setenv(envName, strings.TrimSpace(baseURL))
	}
}
