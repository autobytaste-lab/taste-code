package config

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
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
	RawJSON         string                 `json:"rawJson,omitempty"`
	ParseError      string                 `json:"parseError,omitempty"`
}

type WorkspaceSettingsBody struct {
	TeamAgent         TeamAgentSettings     `json:"teamAgent"`
	AgentModelRouting map[string]any        `json:"agentModelRouting"`
	Monitor           MonitorSettingsView   `json:"monitor"`
	Tailscale         TailscaleSettingsView `json:"tailscale"`
	Providers         map[string]any        `json:"providers"`
	Models            map[string]any        `json:"models"`
	Performance       map[string]any        `json:"performance"`
}

type TeamAgentSettings struct {
	LaneCount             int      `json:"laneCount"`
	IsolateWorkspace      bool     `json:"isolateWorkspace"`
	Privacy               string   `json:"privacy"`
	TimeoutSeconds        int      `json:"timeoutSeconds"`
	DefaultProvider       string   `json:"defaultProvider"`
	DefaultModel          string   `json:"defaultModel"`
	DefaultBaseURL        string   `json:"defaultBaseURL"`
	DefaultResponsibility string   `json:"defaultResponsibility"`
	DefaultComplexity     string   `json:"defaultComplexity"`
	PostMergeCommands     []string `json:"postMergeCommands,omitempty"`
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
	}
}

// DefaultTailscaleSettingsView implements the default tailscale settings view operation.
func DefaultTailscaleSettingsView() TailscaleSettingsView {
	cfg := DefaultTailscaleConfig()
	return tailscaleSettingsViewFromConfig(cfg)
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
			Providers:         map[string]any{},
			Models:            map[string]any{},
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
	if providers, ok := doc["providers"].(map[string]any); ok {
		view.Settings.Providers = redactSecretFields(cloneMap(providers))
	}
	if models, ok := doc["models"].(map[string]any); ok {
		view.Settings.Models = cloneMap(models)
	}
	if perf, ok := doc["performance"].(map[string]any); ok {
		view.Settings.Performance = cloneMap(perf)
	}
	return view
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
	if containsSecretWrite(patch.Settings.Providers) || containsSecretWrite(patch.Settings.AgentModelRouting) || containsSecretWrite(patch.Settings.Models) {
		fields = append(fields, WorkspaceSettingsFieldError{Field: "settings", Message: "structured settings cannot write api keys, tokens, or secrets"})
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
	if _, err := ValidateWorkspaceSettingsPatch(patch); err != nil {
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
	mergeWorkspaceSettingsPatch(doc, patch)
	if err := writeJSONAtomic(settingsPath, doc); err != nil {
		return nil, err
	}
	view, err := LoadWorkspaceSettingsView(workspace)
	if err != nil {
		return nil, err
	}
	view.RestartRequired = true
	return view, nil
}

// mergeWorkspaceSettingsPatch implements the merge workspace settings patch operation.
func mergeWorkspaceSettingsPatch(doc map[string]any, patch WorkspaceSettingsPatch) {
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
	if len(patch.Settings.AgentModelRouting) > 0 {
		doc["agentModelRouting"] = cloneMap(patch.Settings.AgentModelRouting)
	}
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
	var doc map[string]any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return raw
	}
	redactSecretFields(doc)
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return raw
	}
	return string(append(data, '\n'))
}
