// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"fmt"
	"os"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	commandspkg "github.com/autobytaste-lab/tastecode-go/internal/commands"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
)

type replProviderSwitcherOptions struct {
	CWD                 string
	Config              *config.RuntimeConfig
	Client              **api.Client
	Session             **session.Session
	Runtime             **runtimepkg.ConversationRuntime
	Mode                *config.PermissionMode
	AllowedTools        []string
	Monitor             **logger.Logger
	AskHandler          runtimepkg.AskUserQuestionHandler
	PermissionPrompter  runtimepkg.PermissionPrompter
	MCPManager          *mcppkg.McpServerManager
	PluginTools         []runtimepkg.PluginTool
	PluginToolProvider  func() []runtimepkg.PluginTool
	HookConfigs         []runtimepkg.HookConfig
	SessionRepository   persist.Repository
	SessionHandle       *persist.SessionHandle
	TelemetryOptions    func() []runtimepkg.Option
	ReasoningEffort     string
	InitialLocalBaseURL string
	InitialLocalModel   string
	TeamMonitorBroker   *runtimepkg.TeamMonitorBroker
}

type replProviderSwitcher struct {
	replProviderSwitcherOptions
}

// newReplProviderSwitcher implements the new repl provider switcher operation.
func newReplProviderSwitcher(options replProviderSwitcherOptions) *replProviderSwitcher {
	return &replProviderSwitcher{replProviderSwitcherOptions: options}
}

// replProviderSwitcher.Switch implements the switch operation for the replProviderSwitcher receiver.
func (s *replProviderSwitcher) Switch(req commandspkg.ProviderSwitchRequest) (commandspkg.ProviderSwitchResult, error) {
	cfg := s.Config
	client := s.currentClient()
	nextFeature := cfg.FeatureConfig
	nextFeature.Providers = cloneProviderEndpointConfigMap(nextFeature.Providers)
	target := strings.ToLower(strings.TrimSpace(req.ID))
	if req.Endpoint != nil && target != "" {
		endpoint := *req.Endpoint
		if endpoint.BaseURL == "" {
			endpoint.BaseURL = strings.TrimSpace(req.BaseURL)
		}
		if endpoint.Enabled == nil {
			endpoint.Enabled = boolPtr(true)
		}
		nextFeature.Providers[target] = endpoint
	}
	var selectedEndpoint config.ProviderEndpointConfig
	selectedEndpointSet := false
	switch target {
	case "codex", "chatgpt", "openai-codex", "openai_codex":
		status := api.CodexOAuthStatus("")
		if !status.Valid {
			return commandspkg.ProviderSwitchResult{}, fmt.Errorf("Codex OAuth is not ready; run `tastecode auth login --token-path %s`", api.CodexOAuthDefaultTokenPath())
		}
		id := "codex"
		existingEndpoint := nextFeature.Providers[id]
		conversationDisplay := firstNonEmptyString(existingEndpoint.ConversationDisplay, "codex")
		modelName := strings.TrimSpace(req.Model)
		if modelName == "" || localModelLooksLocal(modelName) {
			modelName = "gpt-5.5"
		}
		baseURL := api.CodexBackendBaseURL()
		_ = os.Setenv("OPENAI_BASE_URL", baseURL)
		nextFeature.DefaultProvider = &id
		nextFeature.Model = &modelName
		nextFeature.BaseURL = &baseURL
		nextFeature.OpenAIAPI = "responses"
		nextFeature.ConversationDisplay = conversationDisplay
		nextFeature.Auth = "oauth"
		nextFeature.OAuthProvider = "codex"
		nextFeature.OAuthTokenPath = status.Path
		selectedEndpoint = config.ProviderEndpointConfig{
			Type:                "codex",
			BaseURL:             baseURL,
			OpenAIAPI:           "responses",
			ConversationDisplay: conversationDisplay,
			Auth:                "oauth",
			OAuthProvider:       "codex",
			OAuthTokenPath:      status.Path,
			Enabled:             boolPtr(true),
			Priority:            100,
		}
		selectedEndpointSet = true
		nextFeature.Providers[id] = selectedEndpoint
	case "local", "lmstudio", "local-openai", "openai-compatible":
		id := "local"
		existingEndpoint := nextFeature.Providers[id]
		conversationDisplay := firstNonEmptyString(existingEndpoint.ConversationDisplay, "lmstudio")
		modelName := strings.TrimSpace(req.Model)
		if modelName == "" {
			modelName = s.InitialLocalModel
		}
		baseURL := strings.TrimSpace(req.BaseURL)
		if baseURL == "" {
			baseURL = s.InitialLocalBaseURL
		}
		_ = os.Setenv("OPENAI_BASE_URL", baseURL)
		nextFeature.DefaultProvider = &id
		nextFeature.Model = &modelName
		nextFeature.BaseURL = &baseURL
		nextFeature.OpenAIAPI = "responses"
		nextFeature.ConversationDisplay = conversationDisplay
		nextFeature.Auth = "none"
		nextFeature.OAuthProvider = ""
		nextFeature.OAuthTokenPath = ""
		selectedEndpoint = config.ProviderEndpointConfig{
			Type:                "openai-compatible",
			BaseURL:             baseURL,
			OpenAIAPI:           "responses",
			ConversationDisplay: conversationDisplay,
			Auth:                "none",
			Enabled:             boolPtr(true),
			Local:               true,
			Priority:            100,
		}
		selectedEndpointSet = true
		nextFeature.Providers[id] = selectedEndpoint
	case "vmlx", "mlxstudio", "mlx-studio", "mlx_studio":
		id := "vmlx"
		existingEndpoint := nextFeature.Providers[id]
		conversationDisplay := firstNonEmptyString(existingEndpoint.ConversationDisplay, "lmstudio")
		modelName := strings.TrimSpace(req.Model)
		if modelName == "" || !localModelLooksLocal(modelName) {
			modelName = api.DefaultVMLXModel
		}
		baseURL := strings.TrimSpace(req.BaseURL)
		if baseURL == "" {
			baseURL = firstNonEmptyString(existingEndpoint.BaseURL, api.DefaultVMLXBaseURL)
		}
		_ = os.Setenv("VMLX_BASE_URL", baseURL)
		_ = os.Setenv("OPENAI_BASE_URL", baseURL)
		nextFeature.DefaultProvider = &id
		nextFeature.Model = &modelName
		nextFeature.BaseURL = &baseURL
		nextFeature.OpenAIAPI = "chat_completions"
		nextFeature.ToolCallParser = firstNonEmptyString(existingEndpoint.ToolCallParser, "qwen3_xml")
		nextFeature.ConversationDisplay = conversationDisplay
		nextFeature.Auth = "none"
		nextFeature.OAuthProvider = ""
		nextFeature.OAuthTokenPath = ""
		selectedEndpoint = config.ProviderEndpointConfig{
			Type:                "vmlx",
			BaseURL:             baseURL,
			OpenAIAPI:           "chat_completions",
			ToolCallParser:      nextFeature.ToolCallParser,
			ConversationDisplay: conversationDisplay,
			Auth:                "none",
			Enabled:             boolPtr(true),
			Local:               true,
			Priority:            95,
		}
		selectedEndpointSet = true
		nextFeature.Providers[id] = selectedEndpoint
	case "openai", "api-key", "apikey":
		id := "openai"
		existingEndpoint := nextFeature.Providers[id]
		conversationDisplay := firstNonEmptyString(existingEndpoint.ConversationDisplay, "codex")
		modelName := strings.TrimSpace(req.Model)
		if modelName == "" || localModelLooksLocal(modelName) {
			modelName = "gpt-5.5"
		}
		baseURL := "https://api.openai.com/v1"
		_ = os.Setenv("OPENAI_BASE_URL", baseURL)
		nextFeature.DefaultProvider = &id
		nextFeature.Model = &modelName
		nextFeature.BaseURL = &baseURL
		nextFeature.OpenAIAPI = "responses"
		nextFeature.ConversationDisplay = conversationDisplay
		nextFeature.Auth = "api_key"
		nextFeature.OAuthProvider = ""
		nextFeature.OAuthTokenPath = ""
		selectedEndpoint = config.ProviderEndpointConfig{
			Type:                "openai",
			BaseURL:             baseURL,
			OpenAIAPI:           "responses",
			ConversationDisplay: conversationDisplay,
			Auth:                "api_key",
			Enabled:             boolPtr(true),
			Priority:            100,
		}
		selectedEndpointSet = true
		nextFeature.Providers[id] = selectedEndpoint
	default:
		endpoint, ok := nextFeature.Providers[target]
		if !ok {
			return commandspkg.ProviderSwitchResult{}, fmt.Errorf("unknown provider %q; use codex, local, vmlx, openai, or a configured provider id", req.ID)
		}
		id := target
		modelName := strings.TrimSpace(req.Model)
		if modelName == "" {
			modelName = client.Model()
		}
		baseURL := firstNonEmptyString(req.BaseURL, endpoint.BaseURL)
		nextFeature.DefaultProvider = &id
		if modelName != "" {
			nextFeature.Model = &modelName
		}
		if baseURL != "" {
			nextFeature.BaseURL = &baseURL
			endpoint.BaseURL = baseURL
			setBaseURLEnvForProviderType(endpoint.Type, baseURL)
		}
		if endpoint.OpenAIAPI != "" {
			nextFeature.OpenAIAPI = endpoint.OpenAIAPI
		}
		if endpoint.ToolCallParser != "" {
			nextFeature.ToolCallParser = endpoint.ToolCallParser
		}
		nextFeature.ConversationDisplay = providerConversationDisplayForEndpoint(id, endpoint)
		if endpoint.Auth != "" {
			nextFeature.Auth = endpoint.Auth
		}
		if endpoint.OAuthProvider != "" {
			nextFeature.OAuthProvider = endpoint.OAuthProvider
		}
		if endpoint.OAuthTokenEnv != "" {
			nextFeature.OAuthTokenEnv = endpoint.OAuthTokenEnv
		}
		if endpoint.OAuthTokenPath != "" {
			nextFeature.OAuthTokenPath = endpoint.OAuthTokenPath
		}
		endpoint.Enabled = boolPtr(true)
		selectedEndpoint = endpoint
		selectedEndpointSet = true
		nextFeature.Providers[id] = endpoint
	}
	nextCfg := *cfg
	nextCfg.FeatureConfig = nextFeature
	nextClient, err := api.NewClient(&nextCfg)
	if err != nil {
		return commandspkg.ProviderSwitchResult{}, err
	}
	cfg.FeatureConfig = nextFeature
	client = nextClient
	*s.Client = client
	sess := s.currentSession()
	if sess != nil {
		sess.Model = client.Model()
	}
	nextMonitor := s.currentMonitor()
	if nextMonitor == nil {
		nextMonitor = logger.Default()
	}
	nextRuntimeOptions := replRuntimeOptions(s.CWD, agentDefaultRouteFromClient(client), s.currentMode(), s.AllowedTools, nextMonitor, s.ReasoningEffort, runtimeMaxIterations(&cfg.FeatureConfig), runtimeAutoCompactionThreshold(&cfg.FeatureConfig), runtimeParallelismConfig(&cfg.FeatureConfig), cfg.FeatureConfig.Performance.TurnEconomy, &cfg.FeatureConfig, s.AskHandler, s.PermissionPrompter, s.MCPManager, s.PluginTools, s.PluginToolProvider, s.HookConfigs)
	nextRuntimeOptions = append(nextRuntimeOptions, runtimepkg.WithTeamMonitorPublisher(s.TeamMonitorBroker))
	nextRuntimeOptions = append(nextRuntimeOptions, toolErrorDiagnosticsRuntimeOption(s.CWD, sess, nextMonitor))
	nextRuntimeOptions = append(nextRuntimeOptions, s.telemetryOptions()...)
	nextRuntimeOptions = appendSessionRepositoryOption(nextRuntimeOptions, s.SessionRepository, *s.SessionHandle)
	*s.Runtime = runtimepkg.New(sess, client, nextRuntimeOptions...)
	providerLabel := providerLabelFromFeature(cfg.FeatureConfig)
	if providerLabel == "" {
		providerLabel = client.Provider().String()
	}
	settingsPath := ""
	var endpointForSettings *config.ProviderEndpointConfig
	if selectedEndpointSet {
		endpoint := selectedEndpoint
		endpointForSettings = &endpoint
	}
	if state, persistErr := config.SetProviderSelectionInSettings(findUserConfigDir(), config.ProviderSelectionSettings{
		ID:                  providerLabel,
		Model:               client.Model(),
		BaseURL:             client.BaseURL(),
		OpenAIAPI:           cfg.FeatureConfig.OpenAIAPI,
		ToolCallParser:      cfg.FeatureConfig.ToolCallParser,
		ConversationDisplay: cfg.FeatureConfig.ConversationDisplay,
		Auth:                cfg.FeatureConfig.Auth,
		OAuthProvider:       cfg.FeatureConfig.OAuthProvider,
		OAuthTokenEnv:       cfg.FeatureConfig.OAuthTokenEnv,
		OAuthTokenPath:      cfg.FeatureConfig.OAuthTokenPath,
		Endpoint:            endpointForSettings,
	}); persistErr != nil {
		nextMonitor.Error("repl.provider_persist_failed", persistErr, "provider", providerLabel)
	} else if state != nil {
		settingsPath = state.SettingsPath
	}
	nextMonitor.Info("repl.provider_switched", "model", client.Model(), "provider", providerLabel, "base_url", client.BaseURL())
	if rt := *s.Runtime; rt != nil {
		rt.RecordFeatureTelemetry("provider", "switched", map[string]interface{}{
			"provider": providerLabel,
			"model":    client.Model(),
			"auth":     cfg.FeatureConfig.Auth,
		})
	}
	return commandspkg.ProviderSwitchResult{
		ID:                  providerLabel,
		Label:               providerLabel,
		Type:                selectedEndpoint.Type,
		Provider:            providerLabel,
		Model:               client.Model(),
		BaseURL:             client.BaseURL(),
		OpenAIAPI:           cfg.FeatureConfig.OpenAIAPI,
		ToolCallParser:      cfg.FeatureConfig.ToolCallParser,
		Auth:                cfg.FeatureConfig.Auth,
		Local:               selectedEndpoint.Local,
		ConversationDisplay: cfg.FeatureConfig.ConversationDisplay,
		SettingsPath:        settingsPath,
	}, nil
}

// replProviderSwitcher.currentClient implements the current client operation for the
// replProviderSwitcher receiver.
func (s *replProviderSwitcher) currentClient() *api.Client {
	if s.Client == nil {
		return nil
	}
	return *s.Client
}

// replProviderSwitcher.currentSession implements the current session operation for the
// replProviderSwitcher receiver.
func (s *replProviderSwitcher) currentSession() *session.Session {
	if s.Session == nil {
		return nil
	}
	return *s.Session
}

// replProviderSwitcher.currentMode implements the current mode operation for the
// replProviderSwitcher receiver.
func (s *replProviderSwitcher) currentMode() config.PermissionMode {
	if s.Mode == nil {
		return config.PermissionDangerFullAccess
	}
	return *s.Mode
}

// replProviderSwitcher.currentMonitor implements the current monitor operation for the
// replProviderSwitcher receiver.
func (s *replProviderSwitcher) currentMonitor() *logger.Logger {
	if s.Monitor == nil {
		return nil
	}
	return *s.Monitor
}

// replProviderSwitcher.telemetryOptions implements the telemetry options operation for the
// replProviderSwitcher receiver.
func (s *replProviderSwitcher) telemetryOptions() []runtimepkg.Option {
	if s.TelemetryOptions == nil {
		return nil
	}
	return s.TelemetryOptions()
}
