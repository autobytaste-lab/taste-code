// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package config

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const WorkspaceSettingsSchemaVersion = 1

type WorkspaceSettingsView struct {
	WorkspacePath   string                 `json:"workspacePath"`
	SettingsPath    string                 `json:"settingsPath"`
	Settings        WorkspaceSettingsBody  `json:"settings"`
	Secrets         map[string]SecretState `json:"secrets"`
	RestartRequired bool                   `json:"restartRequired"`
	SchemaVersion   int                    `json:"schemaVersion"`
	Warnings        []string               `json:"warnings,omitempty"`
	RawJSON         string                 `json:"rawJson,omitempty"`
	ParseError      string                 `json:"parseError,omitempty"`
}

type WorkspaceSettingsBody struct {
	TeamAgent         TeamAgentSettings          `json:"teamAgent"`
	AgentModelRouting map[string]any             `json:"agentModelRouting"`
	Monitor           MonitorSettingsView        `json:"monitor"`
	Tailscale         TailscaleSettingsView      `json:"tailscale"`
	AudioInference    AudioInferenceSettingsView `json:"audioInference"`
	ChatDisplay       ChatDisplaySettingsView    `json:"chatDisplay,omitempty"`
	ActiveRuntime     ActiveRuntimeSettingsView  `json:"activeRuntime,omitempty"`
	Providers         map[string]any             `json:"providers"`
	Models            map[string]any             `json:"models"`
	Performance       map[string]any             `json:"performance"`
}

type ActiveRuntimeSettingsView struct {
	DefaultProvider     string   `json:"defaultProvider,omitempty"`
	Model               string   `json:"model,omitempty"`
	BaseURL             string   `json:"baseURL,omitempty"`
	OpenAIAPI           string   `json:"openAIAPI,omitempty"`
	ToolCallParser      string   `json:"toolCallParser,omitempty"`
	ConversationDisplay string   `json:"conversationDisplay,omitempty"`
	Auth                string   `json:"auth,omitempty"`
	OAuthProvider       string   `json:"oauthProvider,omitempty"`
	OAuthTokenEnv       string   `json:"oauthTokenEnv,omitempty"`
	OAuthTokenPath      string   `json:"oauthTokenPath,omitempty"`
	Warnings            []string `json:"warnings,omitempty"`
}

type TeamAgentResponsibilitySettings struct {
	Name           string `json:"name"`
	Description    string `json:"description"`
	SubagentType   string `json:"subagentType"`
	Responsibility string `json:"responsibility"`
}

type TeamAgentSettings struct {
	LaneCount             int                               `json:"laneCount"`
	IsolateWorkspace      bool                              `json:"isolateWorkspace"`
	Privacy               string                            `json:"privacy"`
	TimeoutSeconds        int                               `json:"timeoutSeconds"`
	DefaultProvider       string                            `json:"defaultProvider"`
	DefaultModel          string                            `json:"defaultModel"`
	DefaultBaseURL        string                            `json:"defaultBaseURL"`
	DefaultResponsibility string                            `json:"defaultResponsibility"`
	DefaultComplexity     string                            `json:"defaultComplexity"`
	Responsibilities      []TeamAgentResponsibilitySettings `json:"responsibilities,omitempty"`
	PostMergeCommands     []string                          `json:"postMergeCommands,omitempty"`
}

type MonitorSettingsView struct {
	Enabled            bool              `json:"enabled"`
	CoordinatorURL     string            `json:"coordinatorURL"`
	RuntimeID          string            `json:"runtimeID"`
	Name               string            `json:"name"`
	Labels             map[string]string `json:"labels"`
	SnapshotIntervalMS int               `json:"snapshotIntervalMs"`
	QueueSize          int               `json:"queueSize"`
}

type TailscaleSettingsView struct {
	Enabled         bool                       `json:"enabled"`
	Hostname        string                     `json:"hostname"`
	StateDir        string                     `json:"stateDir"`
	ClientID        string                     `json:"clientID"`
	Ephemeral       bool                       `json:"ephemeral"`
	Tags            []string                   `json:"tags"`
	ServeRuntimeAPI bool                       `json:"serveRuntimeAPI"`
	ServeMonitor    bool                       `json:"serveMonitor"`
	ListenPort      int                        `json:"listenPort"`
	AllowFunnel     bool                       `json:"allowFunnel"`
	AdminAPI        TailscaleAdminSettingsView `json:"adminAPI"`
}

type TailscaleAdminSettingsView struct {
	Enabled       bool     `json:"enabled"`
	Tailnet       string   `json:"tailnet"`
	OAuthClientID string   `json:"oauthClientID"`
	Scopes        []string `json:"scopes"`
}

// AudioInferenceSettingsView controls optional UI behaviors backed by the bundled
// vllm-mlx audio inference server.
type AudioInferenceSettingsView struct {
	Enabled                       bool   `json:"enabled"`
	SpeakAloudTurnActivitySummary bool   `json:"speakAloudTurnActivitySummary"`
	SpeakAloudVoice               string `json:"speakAloudVoice,omitempty"`
}

// ChatDisplaySettingsView controls optional chat display behaviors.
type ChatDisplaySettingsView struct {
	ShowPerformanceMetrics bool `json:"showPerformanceMetrics"`
}

func DefaultChatDisplaySettingsView() ChatDisplaySettingsView {
	return ChatDisplaySettingsView{ShowPerformanceMetrics: true}
}

type SecretState struct {
	Configured bool   `json:"configured"`
	Source     string `json:"source"`
}

// DefaultTeamAgentSettings implements the default team agent settings operation.
func DefaultTeamAgentSettings() TeamAgentSettings {
	return TeamAgentSettings{
		LaneCount:        3,
		IsolateWorkspace: true,
		Privacy:          "allow_cloud",
		TimeoutSeconds:   600,
		Responsibilities: []TeamAgentResponsibilitySettings{
			{Name: "explore", Description: "Map the codebase and identify files, risks, and implementation entry points.", SubagentType: "Explore", Responsibility: "research"},
			{Name: "implement", Description: "Implement the requested change in the relevant files and keep edits scoped.", SubagentType: "general-purpose", Responsibility: "implement"},
			{Name: "verify", Description: "Run focused validation, inspect failures, and report remaining risks.", SubagentType: "verification", Responsibility: "qa"},
			{Name: "docs", Description: "Update documentation, usage notes, and migration status when behavior changes.", SubagentType: "general-purpose", Responsibility: "docs"},
			{Name: "review", Description: "Review final changes for regressions, missing tests, and integration issues.", SubagentType: "verification", Responsibility: "review"},
		},
	}
}

// DefaultTailscaleSettingsView implements the default tailscale settings view operation.
func DefaultTailscaleSettingsView() TailscaleSettingsView {
	cfg := DefaultTailscaleConfig()
	return tailscaleSettingsViewFromConfig(cfg)
}

// DefaultAudioInferenceSettingsView returns conservative defaults for audible UI summaries.
func DefaultAudioInferenceSettingsView() AudioInferenceSettingsView {
	return AudioInferenceSettingsView{Enabled: true}
}

func DefaultWorkspaceProviders() map[string]any {
	return map[string]any{
		"openclaw": map[string]any{
			"type":                "openclaw",
			"label":               "OpenClaw",
			"auth":                "none",
			"openAIAPI":           "acpx",
			"oauthProvider":       "openclaw",
			"conversationDisplay": "codex",
			"enabled":             false,
			"local":               true,
		},
		"vllm": map[string]any{
			"type":                "vllm",
			"label":               "vLLM",
			"baseURL":             "http://localhost:8000/v1",
			"auth":                "none",
			"openAIAPI":           "chat_completions",
			"conversationDisplay": "codex",
			"enabled":             true,
			"local":               true,
		},
	}
}

func DefaultWorkspaceModels() map[string]any {
	return map[string]any{
		"vllm_local": map[string]any{
			"provider": "vllm",
			"model":    "local",
			"label":    "vLLM Local",
			"enabled":  true,
		},
	}
}

// LoadWorkspaceSettingsView loads data for workspace settings view.
func LoadWorkspaceSettingsView(workspace string) (*WorkspaceSettingsView, error) {
	settingsPath := filepath.Join(workspace, ".tastecode", "settings.json")
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return defaultWorkspaceSettingsView(workspace, settingsPath, ""), nil
		}
		return nil, fmt.Errorf("read settings: %w", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		view := defaultWorkspaceSettingsView(workspace, settingsPath, string(raw))
		view.ParseError = err.Error()
		return view, nil
	}
	view := workspaceSettingsViewFromDocument(workspace, settingsPath, doc)
	view.RawJSON = string(raw)
	return view, nil
}

// defaultWorkspaceSettingsView implements the default workspace settings view operation.
func defaultWorkspaceSettingsView(workspace, settingsPath, raw string) *WorkspaceSettingsView {
	return &WorkspaceSettingsView{
		WorkspacePath: workspace,
		SettingsPath:  settingsPath,
		Settings: WorkspaceSettingsBody{
			TeamAgent:         DefaultTeamAgentSettings(),
			AgentModelRouting: map[string]any{"enabled": false},
			Monitor:           MonitorSettingsView{Labels: map[string]string{}, SnapshotIntervalMS: 5000, QueueSize: 128},
			Tailscale:         DefaultTailscaleSettingsView(),
			AudioInference:    DefaultAudioInferenceSettingsView(),
			ChatDisplay:       DefaultChatDisplaySettingsView(),
			Providers:         DefaultWorkspaceProviders(),
			Models:            DefaultWorkspaceModels(),
			Performance:       map[string]any{},
		},
		Secrets:         map[string]SecretState{},
		RestartRequired: false,
		SchemaVersion:   WorkspaceSettingsSchemaVersion,
		RawJSON:         raw,
	}
}

// workspaceSettingsViewFromDocument implements the workspace settings view from document operation.
func workspaceSettingsViewFromDocument(workspace, settingsPath string, doc map[string]any) *WorkspaceSettingsView {
	view := defaultWorkspaceSettingsView(workspace, settingsPath, "")
	view.Settings.ActiveRuntime = activeRuntimeSettingsFromDocument(doc)
	if team, ok := doc["teamAgent"].(map[string]any); ok {
		view.Settings.TeamAgent = parseTeamAgentSettings(team)
	}
	if routing, ok := doc["agentModelRouting"].(map[string]any); ok {
		view.Settings.AgentModelRouting = cloneMap(routing)
	}
	if monitor, ok := doc["monitor"].(map[string]any); ok {
		view.Settings.Monitor = parseMonitorSettingsView(monitor)
		if token, ok := monitor["token"].(string); ok && token != "" {
			view.Secrets["monitor.token"] = SecretState{Configured: true, Source: "settings"}
		}
	}
	if tailscale, ok := doc["tailscale"].(map[string]any); ok {
		view.Settings.Tailscale = parseTailscaleSettingsView(tailscale)
		recordTailscaleSecrets(view.Secrets, tailscale)
	}
	if audioInference, ok := doc["audioInference"].(map[string]any); ok {
		view.Settings.AudioInference = parseAudioInferenceSettingsView(audioInference)
	}
	if chatDisplay, ok := doc["chatDisplay"].(map[string]any); ok {
		view.Settings.ChatDisplay = parseChatDisplaySettingsView(chatDisplay)
	}
	if providers, ok := doc["providers"].(map[string]any); ok {
		recordProviderSecrets(view.Secrets, providers)
		view.Settings.Providers = mergeDefaultMapEntries(DefaultWorkspaceProviders(), redactSecretFields(cloneMap(providers)))
	}
	if models, ok := doc["models"].(map[string]any); ok {
		view.Settings.Models = mergeDefaultMapEntries(DefaultWorkspaceModels(), cloneMap(models))
	}
	if perf, ok := doc["performance"].(map[string]any); ok {
		view.Settings.Performance = cloneMap(perf)
	}
	return view
}

// activeRuntimeSettingsFromDocument extracts top-level runtime defaults for the structured
// workspace settings view. It intentionally does not require a nested activeRuntime object.
func activeRuntimeSettingsFromDocument(doc map[string]any) ActiveRuntimeSettingsView {
	return ActiveRuntimeSettingsView{
		DefaultProvider:     firstWorkspaceStringValue(doc, "defaultProvider"),
		Model:               firstWorkspaceStringValue(doc, "model"),
		BaseURL:             firstWorkspaceStringValue(doc, "baseURL", "baseUrl", "base_url"),
		OpenAIAPI:           firstWorkspaceStringValue(doc, "openAIAPI", "openaiAPI", "openai_api", "api"),
		ToolCallParser:      firstWorkspaceStringValue(doc, "toolCallParser", "tool_call_parser"),
		ConversationDisplay: firstWorkspaceStringValue(doc, "conversationDisplay", "conversation_display", "chatDisplay", "chat_display"),
		Auth:                firstWorkspaceStringValue(doc, "auth", "authMode", "auth_mode"),
		OAuthProvider:       firstWorkspaceStringValue(doc, "oauthProvider", "oauth_provider"),
		OAuthTokenEnv:       firstWorkspaceStringValue(doc, "oauthTokenEnv", "oauth_token_env"),
		OAuthTokenPath:      firstWorkspaceStringValue(doc, "oauthTokenPath", "oauth_token_path"),
	}
}

// firstWorkspaceStringValue implements tolerant string lookup for workspace settings views.
func firstWorkspaceStringValue(doc map[string]any, keys ...string) string {
	for _, key := range keys {
		if s, ok := doc[key].(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// firstNonEmptyString returns the first non-empty trimmed string.
func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func mergeDefaultMapEntries(defaults, configured map[string]any) map[string]any {
	merged := cloneMap(defaults)
	for key, value := range configured {
		if defaultEntry, ok := merged[key].(map[string]any); ok {
			if configuredEntry, ok := value.(map[string]any); ok {
				merged[key] = mergeDefaultMapEntries(defaultEntry, configuredEntry)
				continue
			}
		}
		merged[key] = value
	}
	return merged
}

// parseTeamAgentSettings implements the parse team agent settings operation.
func parseTeamAgentSettings(raw map[string]any) TeamAgentSettings {
	cfg := DefaultTeamAgentSettings()
	if n, ok := raw["laneCount"].(float64); ok && n > 0 {
		cfg.LaneCount = int(n)
	}
	if b, ok := raw["isolateWorkspace"].(bool); ok {
		cfg.IsolateWorkspace = b
	}
	if s, ok := raw["privacy"].(string); ok && s != "" {
		cfg.Privacy = s
	}
	if n, ok := raw["timeoutSeconds"].(float64); ok && n > 0 {
		cfg.TimeoutSeconds = int(n)
	}
	if s, ok := raw["defaultProvider"].(string); ok {
		cfg.DefaultProvider = s
	}
	if s, ok := raw["defaultModel"].(string); ok {
		cfg.DefaultModel = s
	}
	if s, ok := raw["defaultBaseURL"].(string); ok {
		cfg.DefaultBaseURL = s
	}
	if s, ok := raw["defaultResponsibility"].(string); ok {
		cfg.DefaultResponsibility = s
	}
	if s, ok := raw["defaultComplexity"].(string); ok {
		cfg.DefaultComplexity = s
	}
	if values, ok := raw["responsibilities"].([]any); ok {
		cfg.Responsibilities = nil
		for _, value := range values {
			entry, ok := value.(map[string]any)
			if !ok {
				continue
			}
			item := TeamAgentResponsibilitySettings{
				Name:           strings.TrimSpace(firstWorkspaceStringValue(entry, "name")),
				Description:    strings.TrimSpace(firstWorkspaceStringValue(entry, "description")),
				SubagentType:   strings.TrimSpace(firstWorkspaceStringValue(entry, "subagentType", "subagent_type", "type")),
				Responsibility: strings.TrimSpace(firstWorkspaceStringValue(entry, "responsibility", "role")),
			}
			if item.Name == "" && item.Description == "" && item.SubagentType == "" && item.Responsibility == "" {
				continue
			}
			cfg.Responsibilities = append(cfg.Responsibilities, item)
		}
	}
	if values, ok := raw["postMergeCommands"].([]any); ok {
		cfg.PostMergeCommands = nil
		for _, value := range values {
			if s, ok := value.(string); ok && strings.TrimSpace(s) != "" {
				cfg.PostMergeCommands = append(cfg.PostMergeCommands, strings.TrimSpace(s))
			}
		}
	}
	return cfg
}

// parseMonitorSettingsView implements the parse monitor settings view operation.
func parseMonitorSettingsView(raw map[string]any) MonitorSettingsView {
	cfg := MonitorSettingsView{Labels: map[string]string{}, SnapshotIntervalMS: 5000, QueueSize: 128}
	if b, ok := raw["enabled"].(bool); ok {
		cfg.Enabled = b
	}
	if s, ok := raw["coordinatorURL"].(string); ok {
		cfg.CoordinatorURL = s
	}
	if s, ok := raw["runtimeID"].(string); ok {
		cfg.RuntimeID = s
	}
	if s, ok := raw["name"].(string); ok {
		cfg.Name = s
	}
	if labels, ok := raw["labels"].(map[string]any); ok {
		for k, v := range labels {
			if s, ok := v.(string); ok {
				cfg.Labels[k] = s
			}
		}
	}
	if n, ok := raw["snapshotIntervalMs"].(float64); ok && n > 0 {
		cfg.SnapshotIntervalMS = int(n)
	}
	if n, ok := raw["queueSize"].(float64); ok && n > 0 {
		cfg.QueueSize = int(n)
	}
	return cfg
}

// parseTailscaleSettingsView implements the parse tailscale settings view operation.
func parseTailscaleSettingsView(raw map[string]any) TailscaleSettingsView {
	return tailscaleSettingsViewFromConfig(parseTailscaleConfig(raw))
}

// parseAudioInferenceSettingsView implements the parse audio inference settings view operation.
func parseAudioInferenceSettingsView(raw map[string]any) AudioInferenceSettingsView {
	cfg := DefaultAudioInferenceSettingsView()
	if b, ok := raw["enabled"].(bool); ok {
		cfg.Enabled = b
	}
	if b, ok := raw["speakAloudTurnActivitySummary"].(bool); ok {
		cfg.SpeakAloudTurnActivitySummary = b
	}
	if s, ok := raw["speakAloudVoice"].(string); ok {
		cfg.SpeakAloudVoice = strings.TrimSpace(s)
	}
	return cfg
}

// parseChatDisplaySettingsView implements the parse chat display settings view operation.
func parseChatDisplaySettingsView(raw map[string]any) ChatDisplaySettingsView {
	cfg := DefaultChatDisplaySettingsView()
	if b, ok := raw["showPerformanceMetrics"].(bool); ok {
		cfg.ShowPerformanceMetrics = b
	}
	return cfg
}

// tailscaleSettingsViewFromConfig implements the tailscale settings view from config operation.
func tailscaleSettingsViewFromConfig(cfg TailscaleConfig) TailscaleSettingsView {
	return TailscaleSettingsView{
		Enabled:         cfg.Enabled,
		Hostname:        cfg.Hostname,
		StateDir:        cfg.StateDir,
		ClientID:        cfg.ClientID,
		Ephemeral:       cfg.Ephemeral,
		Tags:            append([]string{}, cfg.Tags...),
		ServeRuntimeAPI: cfg.ServeRuntimeAPI,
		ServeMonitor:    cfg.ServeMonitor,
		ListenPort:      cfg.ListenPort,
		AllowFunnel:     cfg.AllowFunnel,
		AdminAPI: TailscaleAdminSettingsView{
			Enabled:       cfg.AdminAPI.Enabled,
			Tailnet:       cfg.AdminAPI.Tailnet,
			OAuthClientID: cfg.AdminAPI.OAuthClientID,
			Scopes:        append([]string{}, cfg.AdminAPI.Scopes...),
		},
	}
}

// recordTailscaleSecrets implements the record tailscale secrets operation.
func recordTailscaleSecrets(secrets map[string]SecretState, raw map[string]any) {
	for _, key := range []string{"authKey", "clientSecret"} {
		if s, ok := raw[key].(string); ok && strings.TrimSpace(s) != "" {
			secrets["tailscale."+key] = SecretState{Configured: true, Source: "settings"}
		}
	}
	admin, _ := raw["adminAPI"].(map[string]any)
	if admin == nil {
		admin, _ = raw["adminApi"].(map[string]any)
	}
	if admin == nil {
		admin, _ = raw["admin_api"].(map[string]any)
	}
	if admin == nil {
		return
	}
	for _, key := range []string{"oauthClientSecret", "apiKey"} {
		if s, ok := admin[key].(string); ok && strings.TrimSpace(s) != "" {
			secrets["tailscale.adminAPI."+key] = SecretState{Configured: true, Source: "settings"}
		}
	}
}

// recordProviderSecrets records provider API keys that are persisted in settings so the UI can
// show that a blank/redacted API key field is already configured.
func recordProviderSecrets(secrets map[string]SecretState, providers map[string]any) {
	for id, rawProvider := range providers {
		provider, ok := rawProvider.(map[string]any)
		if !ok {
			continue
		}
		if s, ok := provider["apiKey"].(string); ok && strings.TrimSpace(s) != "" {
			secrets["providers."+id+".apiKey"] = SecretState{Configured: true, Source: "settings"}
		}
	}
}

// cloneMap implements the clone map operation.
func cloneMap(input map[string]any) map[string]any {
	out := make(map[string]any, len(input))
	for k, v := range input {
		if nested, ok := v.(map[string]any); ok {
			out[k] = cloneMap(nested)
			continue
		}
		out[k] = v
	}
	return out
}

// redactSecretFields implements the redact secret fields operation.
func redactSecretFields(input map[string]any) map[string]any {
	for k, v := range input {
		if isSecretFieldName(k) {
			if s, ok := v.(string); ok && s != "" {
				input[k] = ""
			}
		} else {
			if nested, ok := v.(map[string]any); ok {
				input[k] = redactSecretFields(nested)
			}
		}
	}
	return input
}

type WorkspaceSettingsPatch struct {
	Settings WorkspaceSettingsBody `json:"settings"`
}

type WorkspaceSettingsFieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type WorkspaceSettingsValidationError struct {
	Fields []WorkspaceSettingsFieldError `json:"fields"`
}

// WorkspaceSettingsValidationError.Error returns the error message for this error value.
func (e *WorkspaceSettingsValidationError) Error() string {
	return "workspace settings validation failed"
}

// ValidateWorkspaceSettingsPatch validates workspace settings patch.
func ValidateWorkspaceSettingsPatch(patch WorkspaceSettingsPatch) ([]string, error) {
	var fields []WorkspaceSettingsFieldError
	team := patch.Settings.TeamAgent
	if team.LaneCount <= 0 || team.LaneCount > 20 {
		fields = append(fields, WorkspaceSettingsFieldError{Field: "teamAgent.laneCount", Message: "lane count must be between 1 and 20"})
	}
	if team.TimeoutSeconds <= 0 || team.TimeoutSeconds > 86400 {
		fields = append(fields, WorkspaceSettingsFieldError{Field: "teamAgent.timeoutSeconds", Message: "timeout must be between 1 and 86400 seconds"})
	}
	if team.Privacy != "" && team.Privacy != "local_only" && team.Privacy != "allow_cloud" && team.Privacy != "cloud_preferred" {
		fields = append(fields, WorkspaceSettingsFieldError{Field: "teamAgent.privacy", Message: "privacy must be local_only, allow_cloud, or cloud_preferred"})
	}
	if !emptyOrURL(team.DefaultBaseURL) {
		fields = append(fields, WorkspaceSettingsFieldError{Field: "teamAgent.defaultBaseURL", Message: "default base URL must be a valid URL"})
	}
	for i, command := range team.PostMergeCommands {
		if strings.TrimSpace(command) == "" {
			fields = append(fields, WorkspaceSettingsFieldError{Field: fmt.Sprintf("teamAgent.postMergeCommands.%d", i), Message: "post-merge command must not be empty"})
		}
	}
	monitor := patch.Settings.Monitor
	if !emptyOrURL(monitor.CoordinatorURL) {
		fields = append(fields, WorkspaceSettingsFieldError{Field: "monitor.coordinatorURL", Message: "coordinator URL must be a valid URL"})
	}
	if monitor.SnapshotIntervalMS < 0 || monitor.SnapshotIntervalMS > 3600000 {
		fields = append(fields, WorkspaceSettingsFieldError{Field: "monitor.snapshotIntervalMs", Message: "snapshot interval must be between 0 and 3600000 ms"})
	}
	if monitor.QueueSize < 0 || monitor.QueueSize > 10000 {
		fields = append(fields, WorkspaceSettingsFieldError{Field: "monitor.queueSize", Message: "queue size must be between 0 and 10000"})
	}
	for k, v := range monitor.Labels {
		if strings.TrimSpace(k) == "" || len(k) > 80 || len(v) > 200 {
			fields = append(fields, WorkspaceSettingsFieldError{Field: "monitor.labels." + k, Message: "label keys and values must be non-empty and reasonably short"})
		}
	}
	if containsDisallowedStructuredSecretWrite(patch.Settings.Providers, "providers") || containsDisallowedStructuredSecretWrite(patch.Settings.AgentModelRouting, "agentModelRouting") || containsDisallowedStructuredSecretWrite(patch.Settings.Models, "models") {
		fields = append(fields, WorkspaceSettingsFieldError{Field: "settings", Message: "structured settings cannot write tokens or secrets outside provider API keys"})
	}
	tailscale := patch.Settings.Tailscale
	if !isZeroTailscaleSettingsView(tailscale) {
		if strings.ContainsAny(strings.TrimSpace(tailscale.Hostname), " \t\r\n/") {
			fields = append(fields, WorkspaceSettingsFieldError{Field: "tailscale.hostname", Message: "hostname must not contain whitespace or slashes"})
		}
		if tailscale.ListenPort < 0 || tailscale.ListenPort > 65535 {
			fields = append(fields, WorkspaceSettingsFieldError{Field: "tailscale.listenPort", Message: "listen port must be between 0 and 65535"})
		}
		for i, tag := range tailscale.Tags {
			if !validTailscaleTag(tag) {
				fields = append(fields, WorkspaceSettingsFieldError{Field: fmt.Sprintf("tailscale.tags.%d", i), Message: "tag must look like tag:tastecode-runtime"})
			}
		}
		for i, scope := range tailscale.AdminAPI.Scopes {
			if strings.TrimSpace(scope) == "" {
				fields = append(fields, WorkspaceSettingsFieldError{Field: fmt.Sprintf("tailscale.adminAPI.scopes.%d", i), Message: "scope must not be empty"})
			}
		}
	}
	if len(fields) > 0 {
		return nil, &WorkspaceSettingsValidationError{Fields: fields}
	}
	var warnings []string
	if team.DefaultProvider != "" && team.DefaultModel == "" {
		warnings = append(warnings, "teamAgent.defaultProvider is set without teamAgent.defaultModel")
	}
	return warnings, nil
}

// SaveWorkspaceSettingsPatch persists data for workspace settings patch.
func SaveWorkspaceSettingsPatch(workspace string, patch WorkspaceSettingsPatch) (*WorkspaceSettingsView, error) {
	warnings, err := ValidateWorkspaceSettingsPatch(patch)
	if err != nil {
		return nil, err
	}
	settingsPath := filepath.Join(workspace, ".tastecode", "settings.json")
	var doc map[string]any
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("read settings: %w", err)
		}
		doc = map[string]any{}
	} else if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse settings: %w", err)
	}
	effectiveProviders := effectiveSettingsSection(doc, "providers", patch.Settings.Providers)
	effectiveModels := effectiveSettingsSection(doc, "models", patch.Settings.Models)
	if activeRuntimePatchPresent(patch.Settings.ActiveRuntime) {
		activeWarnings, validationErr := validateActiveRuntimeSettings(patch.Settings.ActiveRuntime, effectiveProviders, effectiveModels)
		if validationErr != nil {
			return nil, validationErr
		}
		warnings = append(warnings, activeWarnings...)
	}
	warnings = append(warnings, mergeWorkspaceSettingsPatch(doc, patch)...)
	if err := writeJSONAtomic(settingsPath, doc); err != nil {
		return nil, err
	}
	view, err := LoadWorkspaceSettingsView(workspace)
	if err != nil {
		return nil, err
	}
	view.RestartRequired = true
	view.Warnings = append(view.Warnings, warnings...)
	view.Settings.ActiveRuntime.Warnings = append(view.Settings.ActiveRuntime.Warnings, warnings...)
	return view, nil
}

// mergeWorkspaceSettingsPatch implements the merge workspace settings patch operation.
func mergeWorkspaceSettingsPatch(doc map[string]any, patch WorkspaceSettingsPatch) []string {
	var warnings []string
	team := patch.Settings.TeamAgent
	doc["teamAgent"] = map[string]any{
		"laneCount":             team.LaneCount,
		"isolateWorkspace":      team.IsolateWorkspace,
		"privacy":               team.Privacy,
		"timeoutSeconds":        team.TimeoutSeconds,
		"defaultProvider":       team.DefaultProvider,
		"defaultModel":          team.DefaultModel,
		"defaultBaseURL":        team.DefaultBaseURL,
		"defaultResponsibility": team.DefaultResponsibility,
		"defaultComplexity":     team.DefaultComplexity,
		"postMergeCommands":     append([]string(nil), team.PostMergeCommands...),
	}
	delete(doc, "agentModelRouting")
	if len(patch.Settings.Providers) > 0 {
		providers, _ := doc["providers"].(map[string]any)
		if providers == nil {
			providers = map[string]any{}
		}
		deepMerge(providers, cloneMap(patch.Settings.Providers))
		doc["providers"] = providers
	}
	if len(patch.Settings.Models) > 0 {
		models, _ := doc["models"].(map[string]any)
		if models == nil {
			models = map[string]any{}
		}
		deepMerge(models, cloneMap(patch.Settings.Models))
		doc["models"] = models
	}
	if len(patch.Settings.Performance) > 0 {
		doc["performance"] = cloneMap(patch.Settings.Performance)
	}
	audioInference := map[string]any{
		"enabled":                       patch.Settings.AudioInference.Enabled,
		"speakAloudTurnActivitySummary": patch.Settings.AudioInference.SpeakAloudTurnActivitySummary,
	}
	if strings.TrimSpace(patch.Settings.AudioInference.SpeakAloudVoice) != "" {
		audioInference["speakAloudVoice"] = strings.TrimSpace(patch.Settings.AudioInference.SpeakAloudVoice)
	}
	doc["audioInference"] = audioInference
	if activeRuntimePatchPresent(patch.Settings.ActiveRuntime) {
		providers, _ := doc["providers"].(map[string]any)
		warnings = append(warnings, mergeActiveRuntimeSettings(doc, patch.Settings.ActiveRuntime, providers)...)
	}
	monitor, _ := doc["monitor"].(map[string]any)
	if monitor == nil {
		monitor = map[string]any{}
	}
	m := patch.Settings.Monitor
	monitor["enabled"] = m.Enabled
	monitor["coordinatorURL"] = m.CoordinatorURL
	monitor["runtimeID"] = m.RuntimeID
	monitor["name"] = m.Name
	labels := map[string]any{}
	for k, v := range m.Labels {
		labels[k] = v
	}
	monitor["labels"] = labels
	monitor["snapshotIntervalMs"] = m.SnapshotIntervalMS
	monitor["queueSize"] = m.QueueSize
	doc["monitor"] = monitor

	t := patch.Settings.Tailscale
	if !isZeroTailscaleSettingsView(t) {
		tailscale, _ := doc["tailscale"].(map[string]any)
		if tailscale == nil {
			tailscale = map[string]any{}
		}
		tailscale["enabled"] = t.Enabled
		tailscale["hostname"] = t.Hostname
		tailscale["stateDir"] = t.StateDir
		tailscale["clientID"] = t.ClientID
		tailscale["ephemeral"] = t.Ephemeral
		tailscale["tags"] = append([]string{}, t.Tags...)
		tailscale["serveRuntimeAPI"] = t.ServeRuntimeAPI
		tailscale["serveMonitor"] = t.ServeMonitor
		tailscale["listenPort"] = t.ListenPort
		tailscale["allowFunnel"] = t.AllowFunnel
		admin, _ := tailscale["adminAPI"].(map[string]any)
		if admin == nil {
			admin = map[string]any{}
		}
		admin["enabled"] = t.AdminAPI.Enabled
		admin["tailnet"] = t.AdminAPI.Tailnet
		admin["oauthClientID"] = t.AdminAPI.OAuthClientID
		admin["scopes"] = append([]string{}, t.AdminAPI.Scopes...)
		tailscale["adminAPI"] = admin
		doc["tailscale"] = tailscale
	}
	return warnings
}

// activeRuntimePatchPresent reports whether a structured patch is intentionally updating
// top-level runtime defaults.
func activeRuntimePatchPresent(active ActiveRuntimeSettingsView) bool {
	return strings.TrimSpace(active.DefaultProvider) != "" ||
		strings.TrimSpace(active.Model) != "" ||
		strings.TrimSpace(active.BaseURL) != "" ||
		strings.TrimSpace(active.OpenAIAPI) != "" ||
		strings.TrimSpace(active.ToolCallParser) != "" ||
		strings.TrimSpace(active.ConversationDisplay) != "" ||
		strings.TrimSpace(active.Auth) != "" ||
		strings.TrimSpace(active.OAuthProvider) != "" ||
		strings.TrimSpace(active.OAuthTokenEnv) != "" ||
		strings.TrimSpace(active.OAuthTokenPath) != ""
}

// effectiveSettingsSection returns the settings section after applying a structured patch.
func effectiveSettingsSection(doc map[string]any, key string, patch map[string]any) map[string]any {
	out := map[string]any{}
	if existing, ok := doc[key].(map[string]any); ok {
		out = cloneMap(existing)
	}
	if len(patch) > 0 {
		deepMerge(out, cloneMap(patch))
	}
	return out
}

// validateActiveRuntimeSettings validates the selected runtime provider/model against the
// effective provider and model registries.
func validateActiveRuntimeSettings(active ActiveRuntimeSettingsView, providers map[string]any, models map[string]any) ([]string, error) {
	var fields []WorkspaceSettingsFieldError
	var warnings []string
	providerID := strings.TrimSpace(active.DefaultProvider)
	model := strings.TrimSpace(active.Model)
	if providerID == "" {
		fields = append(fields, WorkspaceSettingsFieldError{Field: "activeRuntime.defaultProvider", Message: "active runtime provider is required"})
	}
	if model == "" {
		fields = append(fields, WorkspaceSettingsFieldError{Field: "activeRuntime.model", Message: "active runtime model is required"})
	}
	rawProvider, providerOK := providers[providerID]
	provider, _ := rawProvider.(map[string]any)
	if providerID != "" && (!providerOK || provider == nil) {
		fields = append(fields, WorkspaceSettingsFieldError{Field: "activeRuntime.defaultProvider", Message: "active runtime provider must exist in providers"})
	}
	if provider != nil {
		if enabledRaw, hasEnabled := provider["enabled"]; hasEnabled && !workspaceBoolValue(enabledRaw) {
			fields = append(fields, WorkspaceSettingsFieldError{Field: "activeRuntime.defaultProvider", Message: "active runtime provider must be enabled"})
		}
		providerType := workspaceProviderString(provider, "type")
		baseURL := firstNonEmptyString(workspaceProviderString(provider, "baseURL", "baseUrl", "base_url"), active.BaseURL)
		if providerRequiresBaseURL(providerType) && strings.TrimSpace(baseURL) == "" {
			fields = append(fields, WorkspaceSettingsFieldError{Field: "activeRuntime.baseURL", Message: "active runtime provider requires a base URL"})
		}
		auth := firstNonEmptyString(workspaceProviderString(provider, "auth", "authMode", "auth_mode"), active.Auth)
		if auth != "" && !validActiveRuntimeAuth(auth) {
			fields = append(fields, WorkspaceSettingsFieldError{Field: "activeRuntime.auth", Message: "active runtime auth mode is invalid"})
		}
		openAIAPI := firstNonEmptyString(workspaceProviderString(provider, "openAIAPI", "openaiAPI", "openai_api", "api"), active.OpenAIAPI)
		if openAIAPI != "" && !validActiveRuntimeOpenAIAPI(openAIAPI) {
			fields = append(fields, WorkspaceSettingsFieldError{Field: "activeRuntime.openAIAPI", Message: "active runtime API mode is invalid"})
		}
	}
	if providerID != "" && model != "" && !activeRuntimeModelKnown(providerID, model, models) {
		warnings = append(warnings, "active runtime model is not in the known model registry")
	}
	if len(fields) > 0 {
		return nil, &WorkspaceSettingsValidationError{Fields: fields}
	}
	return warnings, nil
}

// mergeActiveRuntimeSettings writes the API-only active runtime patch into top-level settings.
func mergeActiveRuntimeSettings(doc map[string]any, active ActiveRuntimeSettingsView, providers map[string]any) []string {
	providerID := strings.TrimSpace(active.DefaultProvider)
	provider, _ := providers[providerID].(map[string]any)
	doc["defaultProvider"] = providerID
	doc["model"] = strings.TrimSpace(active.Model)
	setOrDeleteRuntimeString(doc, "baseURL", firstNonEmptyString(workspaceProviderString(provider, "baseURL", "baseUrl", "base_url"), active.BaseURL))
	setOrDeleteRuntimeString(doc, "openAIAPI", firstNonEmptyString(workspaceProviderString(provider, "openAIAPI", "openaiAPI", "openai_api", "api"), active.OpenAIAPI))
	setOrDeleteRuntimeString(doc, "toolCallParser", firstNonEmptyString(workspaceProviderString(provider, "toolCallParser", "tool_call_parser"), active.ToolCallParser))
	setOrDeleteRuntimeString(doc, "conversationDisplay", firstNonEmptyString(workspaceProviderString(provider, "conversationDisplay", "conversation_display", "chatDisplay", "chat_display"), active.ConversationDisplay))
	setOrDeleteRuntimeString(doc, "auth", firstNonEmptyString(workspaceProviderString(provider, "auth", "authMode", "auth_mode"), active.Auth))
	setOrDeleteRuntimeString(doc, "oauthProvider", firstNonEmptyString(workspaceProviderString(provider, "oauthProvider", "oauth_provider"), active.OAuthProvider))
	setOrDeleteRuntimeString(doc, "oauthTokenEnv", firstNonEmptyString(workspaceProviderString(provider, "oauthTokenEnv", "oauth_token_env"), active.OAuthTokenEnv))
	setOrDeleteRuntimeString(doc, "oauthTokenPath", firstNonEmptyString(workspaceProviderString(provider, "oauthTokenPath", "oauth_token_path"), active.OAuthTokenPath))
	delete(doc, "activeRuntime")
	return nil
}

// setOrDeleteRuntimeString sets known top-level runtime string fields from active runtime state.
func setOrDeleteRuntimeString(doc map[string]any, key string, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		delete(doc, key)
		return
	}
	doc[key] = value
}

// workspaceProviderString returns the first string field from a provider registry entry.
func workspaceProviderString(provider map[string]any, keys ...string) string {
	if provider == nil {
		return ""
	}
	for _, key := range keys {
		if s, ok := provider[key].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// workspaceBoolValue parses bool-like values from decoded settings maps.
func workspaceBoolValue(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(strings.TrimSpace(typed), "true")
	default:
		return false
	}
}

// providerRequiresBaseURL reports provider types that do not have a safe built-in endpoint.
func providerRequiresBaseURL(providerType string) bool {
	switch strings.ToLower(strings.TrimSpace(providerType)) {
	case "", "openai-compatible", "deepseek", "xai", "dashscope", "vmlx", "lmstudio", "local":
		return true
	case "openai", "anthropic", "codex":
		return false
	default:
		return true
	}
}

// validActiveRuntimeAuth reports whether a provider auth mode is recognized.
func validActiveRuntimeAuth(auth string) bool {
	switch strings.ToLower(strings.TrimSpace(auth)) {
	case "", "api_key", "api-key", "api", "none", "oauth", "default":
		return true
	default:
		return false
	}
}

// validActiveRuntimeOpenAIAPI reports whether an OpenAI-compatible API mode is recognized.
func validActiveRuntimeOpenAIAPI(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "responses", "chat_completions", "chat-completions", "lmstudio":
		return true
	default:
		return false
	}
}

// activeRuntimeModelKnown reports whether the selected model is represented by a model entry
// scoped to the selected provider.
func activeRuntimeModelKnown(providerID string, model string, models map[string]any) bool {
	providerID = strings.TrimSpace(providerID)
	model = strings.TrimSpace(model)
	for _, raw := range models {
		entry, _ := raw.(map[string]any)
		if entry == nil {
			continue
		}
		if workspaceProviderString(entry, "provider") == providerID && workspaceProviderString(entry, "model") == model {
			return true
		}
	}
	return false
}

// emptyOrURL implements the empty or url operation.
func emptyOrURL(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return true
	}
	u, err := url.Parse(trimmed)
	return err == nil && u.Scheme != "" && u.Host != ""
}

// containsDisallowedStructuredSecretWrite reports whether a structured settings patch writes a
// secret outside the provider API key field intentionally supported by the provider settings UI.
func containsDisallowedStructuredSecretWrite(value any, path string) bool {
	switch typed := value.(type) {
	case map[string]any:
		for k, v := range typed {
			childPath := k
			if path != "" {
				childPath = path + "." + k
			}
			if isSecretFieldName(k) {
				if structuredProviderAPIKeyPath(childPath) {
					continue
				}
				if s, ok := v.(string); !ok || strings.TrimSpace(s) != "" {
					return true
				}
			}
			if containsDisallowedStructuredSecretWrite(v, childPath) {
				return true
			}
		}
	case []any:
		for i, item := range typed {
			childPath := fmt.Sprintf("%s.%d", path, i)
			if containsDisallowedStructuredSecretWrite(item, childPath) {
				return true
			}
		}
	}
	return false
}

// structuredProviderAPIKeyPath reports whether a field path is providers.<id>.apiKey.
func structuredProviderAPIKeyPath(path string) bool {
	parts := strings.Split(path, ".")
	return len(parts) == 3 && parts[0] == "providers" && parts[2] == "apiKey"
}

// containsSecretWrite implements the contains secret write operation.
func containsSecretWrite(value any) bool {
	switch typed := value.(type) {
	case map[string]any:
		for k, v := range typed {
			if isSecretFieldName(k) {
				if s, ok := v.(string); !ok || strings.TrimSpace(s) != "" {
					return true
				}
			}
			if containsSecretWrite(v) {
				return true
			}
		}
	case []any:
		for _, item := range typed {
			if containsSecretWrite(item) {
				return true
			}
		}
	}
	return false
}

// isZeroTailscaleSettingsView implements the is zero tailscale settings view operation.
func isZeroTailscaleSettingsView(value TailscaleSettingsView) bool {
	return !value.Enabled &&
		strings.TrimSpace(value.Hostname) == "" &&
		strings.TrimSpace(value.StateDir) == "" &&
		strings.TrimSpace(value.ClientID) == "" &&
		!value.Ephemeral &&
		len(value.Tags) == 0 &&
		!value.ServeRuntimeAPI &&
		!value.ServeMonitor &&
		value.ListenPort == 0 &&
		!value.AllowFunnel &&
		!value.AdminAPI.Enabled &&
		strings.TrimSpace(value.AdminAPI.Tailnet) == "" &&
		strings.TrimSpace(value.AdminAPI.OAuthClientID) == "" &&
		len(value.AdminAPI.Scopes) == 0
}

// isSecretFieldName implements the is secret field name operation.
func isSecretFieldName(key string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(key, "_", ""))
	switch normalized {
	case "apikeyenv", "oauthtokenenv", "oauthtokenpath":
		return false
	}
	return strings.Contains(normalized, "apikey") ||
		strings.Contains(normalized, "token") ||
		strings.Contains(normalized, "secret") ||
		strings.Contains(normalized, "authkey")
}

// writeJSONAtomic implements the write json atomic operation.
func writeJSONAtomic(path string, doc map[string]any) error {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create settings dir: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return fmt.Errorf("write temp settings: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace settings: %w", err)
	}
	return nil
}

// RedactWorkspaceSettingsJSON returns a display-safe settings JSON document with
// known secret fields blanked. Invalid JSON is returned unchanged so callers can
// still surface parse errors and raw editor recovery state.
func RedactWorkspaceSettingsJSON(raw string) string {
	var doc any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return raw
	}
	return redactWorkspaceSettingsJSONFormatting(raw)
}

func redactWorkspaceSettingsJSONFormatting(raw string) string {
	secretKeys := collectSecretStringKeys(raw)
	if len(secretKeys) == 0 {
		return raw
	}
	redacted := []byte(raw)
	for key := range secretKeys {
		pattern := regexp.MustCompile(`(?s)("` + regexp.QuoteMeta(key) + `"\s*:\s*)"(?:\\.|[^"\\])*"`)
		redacted = pattern.ReplaceAll(redacted, []byte(`${1}"********"`))
	}
	return string(redacted)
}

func collectSecretStringKeys(raw string) map[string]struct{} {
	var doc any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return nil
	}
	keys := map[string]struct{}{}
	collectSecretStringKeysFromValue(doc, keys)
	return keys
}

func collectSecretStringKeysFromValue(value any, keys map[string]struct{}) {
	switch typed := value.(type) {
	case map[string]any:
		for key, nested := range typed {
			if isSecretFieldName(key) {
				if s, ok := nested.(string); ok && s != "" {
					keys[key] = struct{}{}
				}
				continue
			}
			collectSecretStringKeysFromValue(nested, keys)
		}
	case []any:
		for _, nested := range typed {
			collectSecretStringKeysFromValue(nested, keys)
		}
	}
}
