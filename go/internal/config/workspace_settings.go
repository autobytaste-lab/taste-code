package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
	settingsPath := filepath.Join(workspace, "/Users/dev/autobytaste/taste-code/.tastecode", "settings.json")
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
