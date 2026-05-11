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
	TeamAgent         TeamAgentSettings   `json:"teamAgent"`
	AgentModelRouting map[string]any      `json:"agentModelRouting"`
	Monitor           MonitorSettingsView `json:"monitor"`
	Providers         map[string]any      `json:"providers"`
	Models            map[string]any      `json:"models"`
	Performance       map[string]any      `json:"performance"`
}

type TeamAgentSettings struct {
	LaneCount             int    `json:"laneCount"`
	IsolateWorkspace      bool   `json:"isolateWorkspace"`
	Privacy               string `json:"privacy"`
	TimeoutSeconds        int    `json:"timeoutSeconds"`
	DefaultProvider       string `json:"defaultProvider"`
	DefaultModel          string `json:"defaultModel"`
	DefaultBaseURL        string `json:"defaultBaseURL"`
	DefaultResponsibility string `json:"defaultResponsibility"`
	DefaultComplexity     string `json:"defaultComplexity"`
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

type SecretState struct {
	Configured bool   `json:"configured"`
	Source     string `json:"source"`
}

func DefaultTeamAgentSettings() TeamAgentSettings {
	return TeamAgentSettings{
		LaneCount:        3,
		IsolateWorkspace: true,
		Privacy:          "allow_cloud",
		TimeoutSeconds:   600,
	}
}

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

func defaultWorkspaceSettingsView(workspace, settingsPath, raw string) *WorkspaceSettingsView {
	return &WorkspaceSettingsView{
		WorkspacePath: workspace,
		SettingsPath:  settingsPath,
		Settings: WorkspaceSettingsBody{
			TeamAgent:         DefaultTeamAgentSettings(),
			AgentModelRouting: map[string]any{"enabled": false},
			Monitor:           MonitorSettingsView{Labels: map[string]string{}, SnapshotIntervalMS: 5000, QueueSize: 128},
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
	return cfg
}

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

func redactSecretFields(input map[string]any) map[string]any {
	for k, v := range input {
		switch k {
		case "apiKey", "api_key", "token", "secret":
			if s, ok := v.(string); ok && s != "" {
				input[k] = ""
			}
		default:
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

func (e *WorkspaceSettingsValidationError) Error() string {
	return "workspace settings validation failed"
}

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
	if len(fields) > 0 {
		return nil, &WorkspaceSettingsValidationError{Fields: fields}
	}
	var warnings []string
	if team.DefaultProvider != "" && team.DefaultModel == "" {
		warnings = append(warnings, "teamAgent.defaultProvider is set without teamAgent.defaultModel")
	}
	return warnings, nil
}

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
}

func emptyOrURL(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return true
	}
	u, err := url.Parse(trimmed)
	return err == nil && u.Scheme != "" && u.Host != ""
}

func containsSecretWrite(value any) bool {
	switch typed := value.(type) {
	case map[string]any:
		for k, v := range typed {
			lower := strings.ToLower(k)
			if strings.Contains(lower, "apikey") || strings.Contains(lower, "api_key") || strings.Contains(lower, "token") || strings.Contains(lower, "secret") {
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
