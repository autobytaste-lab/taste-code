# Team Agent Go Runtime Settings Tab Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add safe per-workspace Team Agent / Go Runtime configuration to the Flutter Settings tab, backed by typed Go validation/redaction APIs and persisted in `.tastecode/settings.json`.

**Architecture:** The Go config package owns workspace settings DTOs, validation, redaction, JSON merge, and safe persistence. The existing gateway `/api/settings` endpoint is extended to return structured/redacted settings and accept structured patches while preserving the current raw JSON save path. Flutter extends `RuntimeSettings` and the existing `_SettingsDialog` with structured grouped controls plus the current advanced JSON editor.

**Tech Stack:** Go standard library HTTP/config tests, existing `go/internal/config` and gateway settings APIs, Flutter/Dart Material widgets, existing `RuntimeSettings` client models and widget tests.

---

## File Structure

- `go/internal/config/types.go`
  - Add `teamAgent` defaults to `DefaultSettingsJSON`.
  - Add typed DTOs only if existing runtime config parsing needs them. Prefer keeping UI-facing patch DTOs in a focused new file below.

- `go/internal/config/workspace_settings.go` (create)
  - Workspace settings DTOs used by the UI: `WorkspaceSettingsView`, `TeamAgentSettings`, `MonitorSettingsView`, `SettingsSecretStatus`, validation errors/warnings, and patch request types.
  - Functions for loading, redacting, validating, merging, and saving workspace settings JSON.

- `go/internal/config/workspace_settings_test.go` (create)
  - Unit tests for defaults, validation, redaction, unknown-field preservation, invalid JSON, and secret rejection.

- `go/internal/gateway/server.go` or current settings handler file if already split
  - Extend `/api/settings` GET/POST to include structured fields and accept structured patch payloads while preserving existing `rawJson` saves.

- `go/internal/gateway/server_runtime_test.go` or a new nearby `server_settings_test.go`
  - HTTP-level tests for GET redaction, structured save, invalid save, and raw JSON compatibility.

- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Extend `RuntimeSettings` with structured settings models and client methods for structured update/validate.

- `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
  - Extend `_SettingsDialog` to render structured sections for Team Agents, Model Routing, Monitor/Runtime, status callouts, and Advanced JSON.

- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Model parsing and serialization tests for structured settings and secrets.

- `clients/flutter/tastecode_ui/test/widget_test.dart` or a new settings widget test if existing test patterns prefer it
  - Widget tests for structured sections, secret presence rows, validation errors, and restart-required status.

---

### Task 1: Add Go workspace settings DTOs and default `teamAgent` config

**Files:**
- Modify: `go/internal/config/types.go`
- Create: `go/internal/config/workspace_settings.go`
- Test: `go/internal/config/workspace_settings_test.go`

- [ ] **Step 1: Write failing tests for default team-agent config and absent-section fallback**

Create `go/internal/config/workspace_settings_test.go` with these initial tests:

```go
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultSettingsJSONIncludesTeamAgentDefaults(t *testing.T) {
	var settings map[string]any
	if err := json.Unmarshal([]byte(DefaultSettingsJSON), &settings); err != nil {
		t.Fatalf("DefaultSettingsJSON should be valid JSON: %v", err)
	}
	team, ok := settings["teamAgent"].(map[string]any)
	if !ok {
		t.Fatalf("teamAgent defaults missing: %+v", settings)
	}
	if got := int(team["laneCount"].(float64)); got != 3 {
		t.Fatalf("teamAgent.laneCount = %d, want 3", got)
	}
	if got := team["isolateWorkspace"]; got != true {
		t.Fatalf("teamAgent.isolateWorkspace = %v, want true", got)
	}
	if got := team["privacy"]; got != "allow_cloud" {
		t.Fatalf("teamAgent.privacy = %v, want allow_cloud", got)
	}
	if got := int(team["timeoutSeconds"].(float64)); got != 600 {
		t.Fatalf("teamAgent.timeoutSeconds = %d, want 600", got)
	}
}

func TestLoadWorkspaceSettingsViewDefaultsTeamAgentWhenAbsent(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(`{"defaultProvider":"openai","custom":true}`), 0644); err != nil {
		t.Fatal(err)
	}

	view, err := LoadWorkspaceSettingsView(workspace)
	if err != nil {
		t.Fatalf("LoadWorkspaceSettingsView: %v", err)
	}
	if view.WorkspacePath != workspace {
		t.Fatalf("WorkspacePath = %q, want %q", view.WorkspacePath, workspace)
	}
	if view.SettingsPath != filepath.Join(settingsDir, "settings.json") {
		t.Fatalf("SettingsPath = %q", view.SettingsPath)
	}
	if view.Settings.TeamAgent.LaneCount != 3 {
		t.Fatalf("LaneCount = %d, want default 3", view.Settings.TeamAgent.LaneCount)
	}
	if !view.Settings.TeamAgent.IsolateWorkspace {
		t.Fatalf("IsolateWorkspace = false, want true")
	}
	if view.Settings.TeamAgent.Privacy != "allow_cloud" {
		t.Fatalf("Privacy = %q, want allow_cloud", view.Settings.TeamAgent.Privacy)
	}
	if view.RestartRequired {
		t.Fatalf("GET view should not require restart")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./internal/config -run 'TestDefaultSettingsJSONIncludesTeamAgentDefaults|TestLoadWorkspaceSettingsViewDefaultsTeamAgentWhenAbsent' -count=1
```

Expected: FAIL because `teamAgent` and `LoadWorkspaceSettingsView` do not exist yet.

- [ ] **Step 3: Add `teamAgent` defaults to `DefaultSettingsJSON`**

In `go/internal/config/types.go`, add this section after `agentModelRouting` in `DefaultSettingsJSON`:

```json
  "teamAgent": {
    "laneCount": 3,
    "isolateWorkspace": true,
    "privacy": "allow_cloud",
    "timeoutSeconds": 600,
    "defaultProvider": "",
    "defaultModel": "",
    "defaultBaseURL": "",
    "defaultResponsibility": "",
    "defaultComplexity": ""
  },
```

- [ ] **Step 4: Implement initial workspace settings DTOs and loader**

Create `go/internal/config/workspace_settings.go`:

```go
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
	TeamAgent        TeamAgentSettings     `json:"teamAgent"`
	AgentModelRouting map[string]any       `json:"agentModelRouting"`
	Monitor          MonitorSettingsView   `json:"monitor"`
	Providers        map[string]any        `json:"providers"`
	Models           map[string]any        `json:"models"`
	Performance      map[string]any        `json:"performance"`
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
```

- [ ] **Step 5: Run tests to verify task passes**

Run:

```bash
go test ./internal/config -run 'TestDefaultSettingsJSONIncludesTeamAgentDefaults|TestLoadWorkspaceSettingsViewDefaultsTeamAgentWhenAbsent' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add go/internal/config/types.go go/internal/config/workspace_settings.go go/internal/config/workspace_settings_test.go
git commit -m "feat: add workspace team agent settings view"
```

---

### Task 2: Add Go validation, redaction tests, and structured save merge

**Files:**
- Modify: `go/internal/config/workspace_settings.go`
- Modify: `go/internal/config/workspace_settings_test.go`

- [ ] **Step 1: Write failing tests for redaction, validation, secret rejection, and unknown preservation**

Append to `go/internal/config/workspace_settings_test.go`:

```go
func TestLoadWorkspaceSettingsViewRedactsSecrets(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	raw := `{
  "monitor": {"token":"monitor-secret"},
  "providers": {"openai":{"apiKey":"provider-secret","model":"gpt-5"}}
}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	view, err := LoadWorkspaceSettingsView(workspace)
	if err != nil {
		t.Fatalf("LoadWorkspaceSettingsView: %v", err)
	}
	if !view.Secrets["monitor.token"].Configured {
		t.Fatalf("monitor token presence should be reported: %+v", view.Secrets)
	}
	openai := view.Settings.Providers["openai"].(map[string]any)
	if openai["apiKey"] != "" {
		t.Fatalf("provider apiKey should be redacted: %+v", openai)
	}
}

func TestSaveWorkspaceSettingsPatchPreservesUnknownAndRejectsSecrets(t *testing.T) {
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "custom": true,
  "monitor": {"token":"keep-secret","name":"old"},
  "providers": {"openai":{"apiKey":"keep-provider-secret","model":"old"}}
}`
	settingsPath := filepath.Join(settingsDir, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := SaveWorkspaceSettingsPatch(workspace, WorkspaceSettingsPatch{
		Settings: WorkspaceSettingsBody{
			TeamAgent: TeamAgentSettings{LaneCount: 4, IsolateWorkspace: true, Privacy: "local_only", TimeoutSeconds: 900},
			Monitor:   MonitorSettingsView{Name: "new", Labels: map[string]string{"team": "runtime"}, SnapshotIntervalMS: 4000, QueueSize: 64},
			Providers: map[string]any{"openai": map[string]any{"apiKey": "new-secret"}},
		},
	})
	if err == nil {
		t.Fatalf("SaveWorkspaceSettingsPatch should reject secret writes")
	}

	view, err := SaveWorkspaceSettingsPatch(workspace, WorkspaceSettingsPatch{
		Settings: WorkspaceSettingsBody{
			TeamAgent: TeamAgentSettings{LaneCount: 4, IsolateWorkspace: true, Privacy: "local_only", TimeoutSeconds: 900},
			Monitor:   MonitorSettingsView{Name: "new", Labels: map[string]string{"team": "runtime"}, SnapshotIntervalMS: 4000, QueueSize: 64},
		},
	})
	if err != nil {
		t.Fatalf("SaveWorkspaceSettingsPatch: %v", err)
	}
	if !view.RestartRequired {
		t.Fatalf("save should return restartRequired")
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("saved settings should be JSON: %v\n%s", err, data)
	}
	if saved["custom"] != true {
		t.Fatalf("custom key not preserved: %+v", saved)
	}
	team := saved["teamAgent"].(map[string]any)
	if int(team["laneCount"].(float64)) != 4 || team["privacy"] != "local_only" {
		t.Fatalf("teamAgent not saved: %+v", team)
	}
	monitor := saved["monitor"].(map[string]any)
	if monitor["token"] != "keep-secret" || monitor["name"] != "new" {
		t.Fatalf("monitor secret/name not preserved correctly: %+v", monitor)
	}
	providers := saved["providers"].(map[string]any)
	openai := providers["openai"].(map[string]any)
	if openai["apiKey"] != "keep-provider-secret" {
		t.Fatalf("provider secret should be preserved: %+v", openai)
	}
}

func TestValidateWorkspaceSettingsPatchRejectsInvalidValues(t *testing.T) {
	_, err := ValidateWorkspaceSettingsPatch(WorkspaceSettingsPatch{
		Settings: WorkspaceSettingsBody{
			TeamAgent: TeamAgentSettings{LaneCount: 0, Privacy: "space", TimeoutSeconds: -1},
			Monitor:   MonitorSettingsView{CoordinatorURL: "not a url", SnapshotIntervalMS: -5, QueueSize: 0},
		},
	})
	if err == nil {
		t.Fatalf("ValidateWorkspaceSettingsPatch should fail")
	}
	if validation, ok := err.(*WorkspaceSettingsValidationError); !ok || len(validation.Fields) < 5 {
		t.Fatalf("expected field validation errors, got %#v", err)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./internal/config -run 'TestLoadWorkspaceSettingsViewRedactsSecrets|TestSaveWorkspaceSettingsPatchPreservesUnknownAndRejectsSecrets|TestValidateWorkspaceSettingsPatchRejectsInvalidValues' -count=1
```

Expected: FAIL because patch save/validation types are missing.

- [ ] **Step 3: Implement patch, validation, and safe merge**

Append these types and functions to `go/internal/config/workspace_settings.go`:

```go
import (
	"net/url"
	"strings"
)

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
```

Also merge the new imports into the existing import block instead of creating a second import block.

- [ ] **Step 4: Run tests and fix compile issues**

Run:

```bash
go test ./internal/config -run 'TestLoadWorkspaceSettingsView|TestSaveWorkspaceSettingsPatch|TestValidateWorkspaceSettingsPatch|TestDefaultSettingsJSONIncludesTeamAgentDefaults' -count=1
```

Expected: PASS. If compile fails because `deepMerge` is unexported or has a different signature in this package, reuse the existing package-local `deepMerge` from `types.go`; it is in the same package and callable.

- [ ] **Step 5: Commit**

```bash
git add go/internal/config/workspace_settings.go go/internal/config/workspace_settings_test.go
git commit -m "feat: validate and save workspace runtime settings"
```

---

### Task 3: Extend Go gateway `/api/settings` for structured settings

**Files:**
- Modify: `go/internal/gateway/server.go` or the existing file containing `/api/settings` handlers
- Test: `go/internal/gateway/server_settings_test.go` (create if no focused settings test exists)

- [ ] **Step 1: Locate existing `/api/settings` handler**

Run:

```bash
rg -n 'api/settings|handle.*Settings|settingsPath|rawJson' /Users/dev/autobytaste/taste-code/go/internal/gateway /Users/dev/autobytaste/taste-code/go/internal/webui /Users/dev/autobytaste/taste-code/go/cmd/tastecode
```

Expected: identify the handler that currently backs Flutter `fetchSettings()` and `updateRawSettings()`.

- [ ] **Step 2: Write failing HTTP tests**

Create or extend `go/internal/gateway/server_settings_test.go` with tests using the existing gateway test server setup. If the repository already has helper constructors in `server_runtime_test.go`, use the same helper names. The test intent must be:

```go
func TestSettingsEndpointReturnsStructuredWorkspaceSettings(t *testing.T) {
	// Arrange a temp workspace with .tastecode/settings.json containing:
	// {"teamAgent":{"laneCount":5,"privacy":"local_only","timeoutSeconds":120},"monitor":{"token":"secret"}}
	// Start the gateway test server for that workspace.
	// GET /api/settings.
	// Assert status 200.
	// Decode response and assert:
	// response.settings.teamAgent.laneCount == 5
	// response.secrets["monitor.token"].configured == true
	// raw token string is not present anywhere in response body.
}

func TestSettingsEndpointStructuredSavePersistsAndRequiresRestart(t *testing.T) {
	// Arrange temp workspace with {"custom":true,"monitor":{"token":"secret"}}.
	// POST /api/settings with {"settings":{"teamAgent":{"laneCount":4,"isolateWorkspace":true,"privacy":"allow_cloud","timeoutSeconds":600},"monitor":{"name":"runtime","labels":{"team":"dev"},"snapshotIntervalMs":5000,"queueSize":128}}}.
	// Assert status 200 and restartRequired true.
	// Read .tastecode/settings.json and assert custom key and monitor.token are preserved.
}

func TestSettingsEndpointStructuredSaveRejectsSecretPatch(t *testing.T) {
	// POST /api/settings with providers.openai.apiKey set to "secret".
	// Assert HTTP 400 and response body mentions structured settings cannot write secrets.
}
```

Use exact helper APIs from the existing gateway tests. Do not invent a second server harness if one already exists.

- [ ] **Step 3: Run tests to verify they fail**

Run:

```bash
go test ./internal/gateway -run 'TestSettingsEndpoint.*Settings' -count=1
```

Expected: FAIL because endpoint does not yet include structured fields or structured save.

- [ ] **Step 4: Extend GET `/api/settings`**

In the existing settings GET handler, after the current response is built, call:

```go
view, err := config.LoadWorkspaceSettingsView(workspacePath)
```

Merge the structured fields into the existing response rather than replacing legacy fields. Preserve current response keys such as `webUI`, `permissionMode`, `settingsPath`, `rawJson`, `projectSettingsPath`, `projectRawJson`, `userSettingsPath`, and `userRawJson`. Add:

```json
{
  "settings": { ... },
  "secrets": { ... },
  "restartRequired": false,
  "schemaVersion": 1,
  "parseError": ""
}
```

If the handler already has both user and project settings scopes, use the active project/workspace path for `LoadWorkspaceSettingsView` and keep legacy user/project raw JSON fields intact.

- [ ] **Step 5: Extend POST `/api/settings`**

In the existing POST handler:

- If request contains `rawJson`, keep the existing raw save behavior unchanged.
- Else if request contains `settings`, decode into `config.WorkspaceSettingsPatch`, call `config.SaveWorkspaceSettingsPatch(workspacePath, patch)`, and return the view as JSON.
- On `*config.WorkspaceSettingsValidationError`, return HTTP 400 with a JSON body:

```json
{
  "error": "workspace settings validation failed",
  "fields": [
    {"field":"teamAgent.laneCount","message":"lane count must be between 1 and 20"}
  ]
}
```

- On other errors, return HTTP 500 using the existing gateway error style.

- [ ] **Step 6: Run gateway tests**

Run:

```bash
go test ./internal/gateway -run 'TestSettingsEndpoint.*Settings' -count=1
```

Expected: PASS.

- [ ] **Step 7: Run broader Go tests for touched packages**

Run:

```bash
go test ./internal/config ./internal/gateway -count=1
```

Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add go/internal/gateway go/internal/config
git commit -m "feat: expose structured workspace settings API"
```

---

### Task 4: Extend Flutter runtime settings models and API client

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Write failing Dart model tests**

Append to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('RuntimeSettings parses structured workspace settings and secrets', () {
  final settings = RuntimeSettings.fromJson({
    'webUI': {},
    'permissionMode': 'danger-full-access',
    'settings': {
      'teamAgent': {
        'laneCount': 4,
        'isolateWorkspace': true,
        'privacy': 'local_only',
        'timeoutSeconds': 900,
        'defaultProvider': 'openai',
        'defaultModel': 'gpt-5',
        'defaultBaseURL': 'https://api.example.com/v1',
        'defaultResponsibility': 'implement',
        'defaultComplexity': 'high',
      },
      'monitor': {
        'enabled': true,
        'coordinatorURL': 'https://monitor.example.com',
        'runtimeID': 'runtime-1',
        'name': 'Runtime One',
        'labels': {'team': 'dev'},
        'snapshotIntervalMs': 4000,
        'queueSize': 64,
      },
      'agentModelRouting': {'enabled': true},
      'providers': {'openai': {'model': 'gpt-5'}},
      'models': {},
      'performance': {'agentLaneParallelism': 2},
    },
    'secrets': {
      'monitor.token': {'configured': true, 'source': 'settings'},
    },
    'restartRequired': true,
    'schemaVersion': 1,
  });

  expect(settings.workspace.settings.teamAgent.laneCount, 4);
  expect(settings.workspace.settings.teamAgent.privacy, 'local_only');
  expect(settings.workspace.settings.monitor.name, 'Runtime One');
  expect(settings.workspace.secrets['monitor.token']?.configured, isTrue);
  expect(settings.restartRequired, isTrue);
});

test('WorkspaceSettingsPatch serializes structured settings only', () {
  final patch = WorkspaceSettingsPatch(
    settings: WorkspaceSettingsBody(
      teamAgent: TeamAgentSettings.defaults().copyWith(laneCount: 5),
      monitor: MonitorSettingsView.defaults().copyWith(name: 'runtime'),
      agentModelRouting: const {'enabled': true},
      providers: const {},
      models: const {},
      performance: const {},
    ),
  );

  expect(patch.toJson()['settings']['teamAgent']['laneCount'], 5);
  expect(patch.toJson()['settings']['monitor']['name'], 'runtime');
});
```

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'RuntimeSettings parses structured workspace settings and secrets'
```

Expected: FAIL because model classes/fields are missing.

- [ ] **Step 3: Add Dart models**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, near `RuntimeSettings`, add:

```dart
class WorkspaceSettingsEnvelope {
  WorkspaceSettingsEnvelope({
    required this.settings,
    required this.secrets,
    required this.schemaVersion,
  });

  factory WorkspaceSettingsEnvelope.fromJson(Map<String, dynamic> json) {
    return WorkspaceSettingsEnvelope(
      settings: WorkspaceSettingsBody.fromJson(_jsonMap(json['settings'])),
      secrets: {
        for (final entry in _jsonMap(json['secrets']).entries)
          entry.key: SettingsSecretState.fromJson(_jsonMap(entry.value)),
      },
      schemaVersion: _int(json['schemaVersion'], fallback: 1),
    );
  }

  final WorkspaceSettingsBody settings;
  final Map<String, SettingsSecretState> secrets;
  final int schemaVersion;
}

class WorkspaceSettingsPatch {
  WorkspaceSettingsPatch({required this.settings});

  final WorkspaceSettingsBody settings;

  Map<String, dynamic> toJson() => {'settings': settings.toJson()};
}

class WorkspaceSettingsBody {
  WorkspaceSettingsBody({
    required this.teamAgent,
    required this.monitor,
    required this.agentModelRouting,
    required this.providers,
    required this.models,
    required this.performance,
  });

  factory WorkspaceSettingsBody.fromJson(Map<String, dynamic> json) {
    return WorkspaceSettingsBody(
      teamAgent: TeamAgentSettings.fromJson(_jsonMap(json['teamAgent'])),
      monitor: MonitorSettingsView.fromJson(_jsonMap(json['monitor'])),
      agentModelRouting: Map<String, dynamic>.from(_jsonMap(json['agentModelRouting'])),
      providers: Map<String, dynamic>.from(_jsonMap(json['providers'])),
      models: Map<String, dynamic>.from(_jsonMap(json['models'])),
      performance: Map<String, dynamic>.from(_jsonMap(json['performance'])),
    );
  }

  final TeamAgentSettings teamAgent;
  final MonitorSettingsView monitor;
  final Map<String, dynamic> agentModelRouting;
  final Map<String, dynamic> providers;
  final Map<String, dynamic> models;
  final Map<String, dynamic> performance;

  Map<String, dynamic> toJson() => {
        'teamAgent': teamAgent.toJson(),
        'monitor': monitor.toJson(),
        'agentModelRouting': agentModelRouting,
        'providers': providers,
        'models': models,
        'performance': performance,
      };
}

class TeamAgentSettings {
  TeamAgentSettings({
    required this.laneCount,
    required this.isolateWorkspace,
    required this.privacy,
    required this.timeoutSeconds,
    required this.defaultProvider,
    required this.defaultModel,
    required this.defaultBaseURL,
    required this.defaultResponsibility,
    required this.defaultComplexity,
  });

  factory TeamAgentSettings.defaults() => TeamAgentSettings(
        laneCount: 3,
        isolateWorkspace: true,
        privacy: 'allow_cloud',
        timeoutSeconds: 600,
        defaultProvider: '',
        defaultModel: '',
        defaultBaseURL: '',
        defaultResponsibility: '',
        defaultComplexity: '',
      );

  factory TeamAgentSettings.fromJson(Map<String, dynamic> json) {
    final defaults = TeamAgentSettings.defaults();
    return TeamAgentSettings(
      laneCount: _int(json['laneCount'], fallback: defaults.laneCount),
      isolateWorkspace: _bool(json['isolateWorkspace'], fallback: defaults.isolateWorkspace),
      privacy: _string(json['privacy'], fallback: defaults.privacy),
      timeoutSeconds: _int(json['timeoutSeconds'], fallback: defaults.timeoutSeconds),
      defaultProvider: _string(json['defaultProvider']),
      defaultModel: _string(json['defaultModel']),
      defaultBaseURL: _string(json['defaultBaseURL']),
      defaultResponsibility: _string(json['defaultResponsibility']),
      defaultComplexity: _string(json['defaultComplexity']),
    );
  }

  final int laneCount;
  final bool isolateWorkspace;
  final String privacy;
  final int timeoutSeconds;
  final String defaultProvider;
  final String defaultModel;
  final String defaultBaseURL;
  final String defaultResponsibility;
  final String defaultComplexity;

  TeamAgentSettings copyWith({
    int? laneCount,
    bool? isolateWorkspace,
    String? privacy,
    int? timeoutSeconds,
    String? defaultProvider,
    String? defaultModel,
    String? defaultBaseURL,
    String? defaultResponsibility,
    String? defaultComplexity,
  }) {
    return TeamAgentSettings(
      laneCount: laneCount ?? this.laneCount,
      isolateWorkspace: isolateWorkspace ?? this.isolateWorkspace,
      privacy: privacy ?? this.privacy,
      timeoutSeconds: timeoutSeconds ?? this.timeoutSeconds,
      defaultProvider: defaultProvider ?? this.defaultProvider,
      defaultModel: defaultModel ?? this.defaultModel,
      defaultBaseURL: defaultBaseURL ?? this.defaultBaseURL,
      defaultResponsibility: defaultResponsibility ?? this.defaultResponsibility,
      defaultComplexity: defaultComplexity ?? this.defaultComplexity,
    );
  }

  Map<String, dynamic> toJson() => {
        'laneCount': laneCount,
        'isolateWorkspace': isolateWorkspace,
        'privacy': privacy,
        'timeoutSeconds': timeoutSeconds,
        'defaultProvider': defaultProvider,
        'defaultModel': defaultModel,
        'defaultBaseURL': defaultBaseURL,
        'defaultResponsibility': defaultResponsibility,
        'defaultComplexity': defaultComplexity,
      };
}

class MonitorSettingsView {
  MonitorSettingsView({
    required this.enabled,
    required this.coordinatorURL,
    required this.runtimeID,
    required this.name,
    required this.labels,
    required this.snapshotIntervalMs,
    required this.queueSize,
  });

  factory MonitorSettingsView.defaults() => MonitorSettingsView(
        enabled: false,
        coordinatorURL: '',
        runtimeID: '',
        name: '',
        labels: const {},
        snapshotIntervalMs: 5000,
        queueSize: 128,
      );

  factory MonitorSettingsView.fromJson(Map<String, dynamic> json) {
    final defaults = MonitorSettingsView.defaults();
    return MonitorSettingsView(
      enabled: _bool(json['enabled'], fallback: defaults.enabled),
      coordinatorURL: _string(json['coordinatorURL']),
      runtimeID: _string(json['runtimeID']),
      name: _string(json['name']),
      labels: {
        for (final entry in _jsonMap(json['labels']).entries)
          entry.key: _string(entry.value),
      },
      snapshotIntervalMs: _int(json['snapshotIntervalMs'], fallback: defaults.snapshotIntervalMs),
      queueSize: _int(json['queueSize'], fallback: defaults.queueSize),
    );
  }

  final bool enabled;
  final String coordinatorURL;
  final String runtimeID;
  final String name;
  final Map<String, String> labels;
  final int snapshotIntervalMs;
  final int queueSize;

  MonitorSettingsView copyWith({
    bool? enabled,
    String? coordinatorURL,
    String? runtimeID,
    String? name,
    Map<String, String>? labels,
    int? snapshotIntervalMs,
    int? queueSize,
  }) {
    return MonitorSettingsView(
      enabled: enabled ?? this.enabled,
      coordinatorURL: coordinatorURL ?? this.coordinatorURL,
      runtimeID: runtimeID ?? this.runtimeID,
      name: name ?? this.name,
      labels: labels ?? this.labels,
      snapshotIntervalMs: snapshotIntervalMs ?? this.snapshotIntervalMs,
      queueSize: queueSize ?? this.queueSize,
    );
  }

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'coordinatorURL': coordinatorURL,
        'runtimeID': runtimeID,
        'name': name,
        'labels': labels,
        'snapshotIntervalMs': snapshotIntervalMs,
        'queueSize': queueSize,
      };
}

class SettingsSecretState {
  SettingsSecretState({required this.configured, required this.source});

  factory SettingsSecretState.fromJson(Map<String, dynamic> json) {
    return SettingsSecretState(
      configured: _bool(json['configured']),
      source: _string(json['source']),
    );
  }

  final bool configured;
  final String source;
}
```

If `_bool` currently does not have a `fallback` named parameter, add this helper-compatible overload or use the existing boolean helper pattern in this file.

- [ ] **Step 4: Extend `RuntimeSettings`**

Modify `RuntimeSettings` constructor, fields, and `fromJson`:

```dart
RuntimeSettings({
  required this.webUI,
  required this.permissionMode,
  WorkspaceSettingsEnvelope? workspace,
  this.restartRequired = false,
  this.parseError = '',
  ...
}) : workspace = workspace ?? WorkspaceSettingsEnvelope.fromJson(const {});

final WorkspaceSettingsEnvelope workspace;
final bool restartRequired;
final String parseError;
```

In `fromJson`, pass:

```dart
workspace: WorkspaceSettingsEnvelope.fromJson(json),
restartRequired: _bool(json['restartRequired']),
parseError: _string(json['parseError']),
```

- [ ] **Step 5: Add structured update client method**

In `TasteCodeRuntimeApi`, add:

```dart
Future<RuntimeSettings> updateWorkspaceSettings(WorkspaceSettingsPatch patch) async {
  final response = await _client.post(
    _uri('/api/settings'),
    headers: {'Content-Type': 'application/json'},
    body: jsonEncode(patch.toJson()),
  );
  if (response.statusCode != 200) {
    throw TasteCodeApiException(response.statusCode, response.body);
  }
  return RuntimeSettings.fromJson(_jsonMap(jsonDecode(response.body)));
}
```

- [ ] **Step 6: Run Dart model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'RuntimeSettings parses structured workspace settings and secrets'
flutter test test/runtime_models_test.dart --plain-name 'WorkspaceSettingsPatch serializes structured settings only'
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: add flutter workspace settings models"
```

---

### Task 5: Add Flutter structured Settings tab controls

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart` or existing settings widget test file

- [ ] **Step 1: Write failing widget test for Settings tab sections**

Add a widget test using the existing app/widget harness. The test should open or render `_SettingsDialog` through the existing UI and assert these labels are present:

```dart
expect(find.text('Team Agents'), findsOneWidget);
expect(find.text('Model Routing'), findsOneWidget);
expect(find.text('Monitor / Runtime'), findsOneWidget);
expect(find.text('Advanced JSON'), findsOneWidget);
expect(find.textContaining('Changes apply after restarting'), findsOneWidget);
expect(find.textContaining('monitor.token'), findsOneWidget);
```

Use the repository’s existing widget test setup; do not expose private widgets just for the test unless existing tests already do that.

- [ ] **Step 2: Run widget test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'Settings tab renders structured runtime sections'
```

Expected: FAIL because structured labels are missing.

- [ ] **Step 3: Wire structured save callback from `main.dart`**

Add a method near `_saveRawSettingsJSON` in `clients/flutter/tastecode_ui/lib/main.dart`:

```dart
Future<void> _saveWorkspaceSettings(WorkspaceSettingsPatch patch) async {
  final settings = await _api.updateWorkspaceSettings(patch);
  if (!mounted) {
    return;
  }
  setState(() {
    _settings = settings;
  });
}
```

Extend `_ReviewPanel` and `_SettingsDialog` constructor plumbing with:

```dart
final Future<void> Function(WorkspaceSettingsPatch) onSaveWorkspaceSettings;
```

Pass `_saveWorkspaceSettings` from `main.dart` to `_ReviewPanel`, then to `_SettingsDialog`.

- [ ] **Step 4: Add structured form state in `_SettingsDialogState`**

In `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`, add controllers/state for team agent and monitor fields:

```dart
final _teamLaneCountController = TextEditingController();
final _teamTimeoutController = TextEditingController();
final _teamProviderController = TextEditingController();
final _teamModelController = TextEditingController();
final _teamBaseUrlController = TextEditingController();
final _teamResponsibilityController = TextEditingController();
final _teamComplexityController = TextEditingController();
final _monitorCoordinatorController = TextEditingController();
final _monitorRuntimeIdController = TextEditingController();
final _monitorNameController = TextEditingController();
final _monitorSnapshotIntervalController = TextEditingController();
final _monitorQueueSizeController = TextEditingController();
var _teamIsolateWorkspace = true;
var _teamPrivacy = 'allow_cloud';
var _monitorEnabled = false;
var _structuredDirty = false;
```

Update `_replaceSettingsForm` to populate these from:

```dart
final workspace = settings?.workspace.settings;
final team = workspace?.teamAgent ?? TeamAgentSettings.defaults();
final monitor = workspace?.monitor ?? MonitorSettingsView.defaults();
```

Dispose all new controllers in `dispose()`.

- [ ] **Step 5: Add structured save method**

In `_SettingsDialogState`, add:

```dart
Future<void> _saveStructuredSettings() async {
  final laneCount = int.tryParse(_teamLaneCountController.text.trim());
  final timeout = int.tryParse(_teamTimeoutController.text.trim());
  final snapshot = int.tryParse(_monitorSnapshotIntervalController.text.trim());
  final queue = int.tryParse(_monitorQueueSizeController.text.trim());
  if (laneCount == null || laneCount <= 0) {
    setState(() => _error = 'Team agent lane count must be a positive integer.');
    return;
  }
  if (timeout == null || timeout <= 0) {
    setState(() => _error = 'Team agent timeout must be a positive integer.');
    return;
  }
  if (snapshot == null || snapshot < 0) {
    setState(() => _error = 'Monitor snapshot interval must be zero or a positive integer.');
    return;
  }
  if (queue == null || queue < 0) {
    setState(() => _error = 'Monitor queue size must be zero or a positive integer.');
    return;
  }
  final current = widget.settings?.workspace.settings;
  final body = WorkspaceSettingsBody(
    teamAgent: TeamAgentSettings(
      laneCount: laneCount,
      isolateWorkspace: _teamIsolateWorkspace,
      privacy: _teamPrivacy,
      timeoutSeconds: timeout,
      defaultProvider: _teamProviderController.text.trim(),
      defaultModel: _teamModelController.text.trim(),
      defaultBaseURL: _teamBaseUrlController.text.trim(),
      defaultResponsibility: _teamResponsibilityController.text.trim(),
      defaultComplexity: _teamComplexityController.text.trim(),
    ),
    monitor: MonitorSettingsView(
      enabled: _monitorEnabled,
      coordinatorURL: _monitorCoordinatorController.text.trim(),
      runtimeID: _monitorRuntimeIdController.text.trim(),
      name: _monitorNameController.text.trim(),
      labels: current?.monitor.labels ?? const {},
      snapshotIntervalMs: snapshot,
      queueSize: queue,
    ),
    agentModelRouting: current?.agentModelRouting ?? const {},
    providers: current?.providers ?? const {},
    models: current?.models ?? const {},
    performance: current?.performance ?? const {},
  );
  setState(() {
    _saving = true;
    _error = null;
  });
  try {
    await widget.onSaveWorkspaceSettings(WorkspaceSettingsPatch(settings: body));
    if (mounted) {
      setState(() => _structuredDirty = false);
    }
  } catch (error) {
    if (mounted) {
      setState(() => _error = error.toString());
    }
  } finally {
    if (mounted) {
      setState(() => _saving = false);
    }
  }
}
```

- [ ] **Step 6: Render structured sections above Advanced JSON**

In `_SettingsDialogState.build`, insert a structured view before the existing recursive raw JSON form. Include these exact labels so tests are stable:

```dart
_SettingsSection(
  title: 'Team Agents',
  child: Column(children: [
    _settingsTextField('Lane count', _teamLaneCountController, keyboardType: TextInputType.number),
    SwitchListTile(title: const Text('Isolate workspace', style: TextStyle(color: _text)), value: _teamIsolateWorkspace, onChanged: ...),
    DropdownButtonFormField<String>(value: _teamPrivacy, items: const [
      DropdownMenuItem(value: 'local_only', child: Text('local_only')),
      DropdownMenuItem(value: 'allow_cloud', child: Text('allow_cloud')),
      DropdownMenuItem(value: 'cloud_preferred', child: Text('cloud_preferred')),
    ], onChanged: ...),
    _settingsTextField('Timeout seconds', _teamTimeoutController, keyboardType: TextInputType.number),
    _settingsTextField('Default provider', _teamProviderController),
    _settingsTextField('Default model', _teamModelController),
    _settingsTextField('Default base URL', _teamBaseUrlController),
    _settingsTextField('Default responsibility', _teamResponsibilityController),
    _settingsTextField('Default complexity', _teamComplexityController),
  ]),
)
```

Add `Model Routing` as a compact section that shows current `agentModelRouting.enabled` and explains advanced route editing remains in Advanced JSON for fields not yet represented:

```dart
_SettingsSection(
  title: 'Model Routing',
  child: Text('Agent model routing: ${enabled ? 'enabled' : 'disabled'}', ...),
)
```

Add `Monitor / Runtime` with enabled toggle, coordinator URL, runtime ID/name, snapshot/queue fields, and secret presence rows:

```dart
for (final entry in widget.settings?.workspace.secrets.entries ?? const Iterable.empty())
  Text('${entry.key}: ${entry.value.configured ? 'Configured' : 'Not configured'}${entry.value.source.isEmpty ? '' : ' via ${entry.value.source}'}')
```

Add a restart callout:

```dart
const Text('Changes apply after restarting the runtime/app.', style: TextStyle(color: _muted))
```

Rename the existing raw JSON editor header to `Advanced JSON`.

- [ ] **Step 7: Add small reusable UI helpers**

If not already present, add private helper widgets in `sidebar.dart`:

```dart
class _SettingsSection extends StatelessWidget {
  const _SettingsSection({required this.title, required this.child});
  final String title;
  final Widget child;
  @override
  Widget build(BuildContext context) => Container(
    margin: const EdgeInsets.only(bottom: 14),
    padding: const EdgeInsets.all(12),
    decoration: BoxDecoration(
      color: const Color(0xff181818),
      borderRadius: BorderRadius.circular(10),
      border: Border.all(color: const Color(0xff2a2a2d)),
    ),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(title, style: const TextStyle(color: _text, fontSize: 13, fontWeight: _appFontWeight)),
        const SizedBox(height: 10),
        child,
      ],
    ),
  );
}
```

Add `_settingsTextField` as a method on `_SettingsDialogState` returning a `Padding` with a `TextField`, dark styling matching existing settings fields, and `onChanged: (_) => setState(() => _structuredDirty = true)`.

- [ ] **Step 8: Run widget test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'Settings tab renders structured runtime sections'
```

Expected: PASS.

- [ ] **Step 9: Commit**

```bash
git add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/components/sidebar.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: add structured runtime settings tab"
```

---

### Task 6: Harden advanced JSON and run final verification

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart` or settings widget test file
- Modify: `go/internal/gateway/server_settings_test.go` if raw compatibility coverage is missing

- [ ] **Step 1: Add tests for invalid raw JSON and raw compatibility if missing**

Add/extend tests to assert:

- Flutter displays `parseError` when `RuntimeSettings.parseError` is non-empty.
- Existing raw save path still calls `updateRawSettings` with `rawJson` and `settingsScope`.
- Go `/api/settings` raw save behavior still preserves existing user/project scope behavior.

Use existing test harnesses. The assertions should include visible text:

```dart
expect(find.textContaining('Settings JSON parse error'), findsOneWidget);
```

- [ ] **Step 2: Run focused tests to verify failures or current coverage**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/widget_test.dart --plain-name 'Settings JSON parse error'
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestSettingsEndpoint.*Raw|TestSettingsEndpoint.*Settings' -count=1
```

Expected: new tests fail if parse-error display/raw compatibility is not implemented.

- [ ] **Step 3: Implement parse-error callout**

In `_SettingsDialogState.build`, near the top of the settings body, add:

```dart
if ((widget.settings?.parseError ?? '').trim().isNotEmpty)
  Container(
    width: double.infinity,
    margin: const EdgeInsets.only(bottom: 12),
    padding: const EdgeInsets.all(10),
    decoration: BoxDecoration(
      color: const Color(0x24ff4f61),
      borderRadius: BorderRadius.circular(8),
      border: Border.all(color: const Color(0x66ff4f61)),
    ),
    child: Text(
      'Settings JSON parse error: ${widget.settings!.parseError}',
      style: const TextStyle(color: Color(0xffff8a95), fontSize: 12),
    ),
  ),
```

When parse error is present, disable structured Save by checking:

```dart
final structuredDisabled = (widget.settings?.parseError ?? '').trim().isNotEmpty;
```

Use `structuredDisabled ? null : _saveStructuredSettings` for the structured Save button.

- [ ] **Step 4: Ensure raw save path remains unchanged**

Verify `RuntimeApi.updateRawSettings` still posts:

```dart
{'rawJson': rawJson, 'settingsScope': scope}
```

Verify gateway POST still routes `rawJson` requests to the old implementation before checking structured `settings` patches.

- [ ] **Step 5: Run final Go tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/config ./internal/gateway -count=1
```

Expected: PASS.

- [ ] **Step 6: Run final Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/widget_test.dart
```

Expected: PASS.

- [ ] **Step 7: Run formatting**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
gofmt -w internal/config/workspace_settings.go internal/config/workspace_settings_test.go internal/gateway/server_settings_test.go
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/data/runtime_models.dart lib/src/components/sidebar.dart lib/main.dart test/runtime_models_test.dart test/widget_test.dart
```

Expected: files formatted successfully.

- [ ] **Step 8: Run final status check**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: only intentional Go/Flutter files are modified.

- [ ] **Step 9: Commit final hardening**

```bash
git add go/internal/config go/internal/gateway clients/flutter/tastecode_ui/lib clients/flutter/tastecode_ui/test
git commit -m "test: harden runtime settings tab behavior"
```

---

## Self-Review

### Spec coverage

- Per-workspace `.tastecode/settings.json` source of truth: Tasks 1–3.
- Go-owned validation/redaction/persistence: Tasks 1–3 and 6.
- Team Agents, Model Routing, Monitor/Runtime, Advanced JSON UI: Tasks 4–6.
- Secret presence only: Tasks 2, 3, 4, 5.
- Restart-required after save: Tasks 2, 3, 4, 5.
- Preserve unknown fields and unrelated sections: Task 2.
- Existing raw JSON editor retained: Tasks 5–6.
- Tests across Go and Flutter: every task is test-first.

### Placeholder scan

No implementation placeholders remain. The plan includes exact file paths, commands, expected outcomes, and concrete code for new core types and UI integration. Gateway test setup must reuse existing repository helpers because their exact constructor names depend on the located handler; Task 3 explicitly starts by locating the current handler and using existing test patterns.

### Type consistency

Go uses `WorkspaceSettingsView`, `WorkspaceSettingsBody`, `TeamAgentSettings`, `MonitorSettingsView`, `SecretState`, `WorkspaceSettingsPatch`, and `WorkspaceSettingsValidationError` consistently across config and gateway tasks. Dart uses matching `WorkspaceSettingsEnvelope`, `WorkspaceSettingsBody`, `TeamAgentSettings`, `MonitorSettingsView`, `SettingsSecretState`, and `WorkspaceSettingsPatch` models.
