// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// TestModelRoutingPreviewTools verifies the behavior covered by model routing preview tools.
func TestModelRoutingPreviewTools(t *testing.T) {
	workspace := writeRuntimeRoutingSettings(t)
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), "config-home"))
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "true")

	statusJSON, err := handleModelRegistryStatusBuiltin(`{"cwd":"` + workspace + `"}`)
	if err != nil {
		t.Fatalf("model_registry_status failed: %v", err)
	}
	var status struct {
		Enabled   bool `json:"enabled"`
		Providers []struct {
			ID      string `json:"id"`
			BaseURL string `json:"base_url"`
		} `json:"providers"`
		Models []struct {
			ID    string `json:"id"`
			Model string `json:"model"`
		} `json:"models"`
		ProviderManagers struct {
			MainAgent struct {
				Provider       string `json:"provider"`
				Model          string `json:"model"`
				ModelEntryID   string `json:"model_entry_id"`
				RoutingEnabled bool   `json:"routing_enabled"`
				SelectedBy     string `json:"selected_by"`
			} `json:"main_agent"`
			SubAgents struct {
				RoutingEnabled bool `json:"routing_enabled"`
				Routes         map[string][]struct {
					ModelEntryID string `json:"model_entry_id"`
					Provider     string `json:"provider"`
					Model        string `json:"model"`
					Enabled      bool   `json:"enabled"`
				} `json:"responsibility_routes"`
				SelectedBy string `json:"selected_by"`
			} `json:"sub_agents"`
		} `json:"provider_managers"`
	}
	if err := json.Unmarshal([]byte(statusJSON), &status); err != nil {
		t.Fatalf("status JSON should decode: %v; output=%s", err, statusJSON)
	}
	if !status.Enabled {
		t.Fatalf("routing should be enabled: %+v", status)
	}
	if !statusHasProvider(status.Providers, "local-lmstudio") || !statusHasModel(status.Models, "local-qwopus") {
		t.Fatalf("status should include configured provider/model: %+v output=%s", status, statusJSON)
	}
	if status.ProviderManagers.MainAgent.Provider != "openai" ||
		status.ProviderManagers.MainAgent.Model != "gpt-4o" ||
		status.ProviderManagers.MainAgent.SelectedBy != "configured_default" ||
		status.ProviderManagers.MainAgent.RoutingEnabled {
		t.Fatalf("main agent provider manager should expose configured default: %+v output=%s", status.ProviderManagers.MainAgent, statusJSON)
	}
	implementRoutes := status.ProviderManagers.SubAgents.Routes["implement"]
	if !status.ProviderManagers.SubAgents.RoutingEnabled ||
		status.ProviderManagers.SubAgents.SelectedBy != "model_router" ||
		len(implementRoutes) == 0 ||
		implementRoutes[0].ModelEntryID != "local-qwopus" ||
		implementRoutes[0].Provider != "local-lmstudio" ||
		!implementRoutes[0].Enabled {
		t.Fatalf("sub-agent provider manager should expose responsibility routes: %+v output=%s", status.ProviderManagers.SubAgents, statusJSON)
	}

	previewJSON, err := handleModelRoutePreviewBuiltin(`{"cwd":"` + workspace + `","responsibility":"plan","tool_using":true,"prompt":"plan the work"}`)
	if err != nil {
		t.Fatalf("model_route_preview failed: %v", err)
	}
	var preview struct {
		Decision struct {
			ModelEntryID   string `json:"model_entry_id"`
			SelectedBy     string `json:"selected_by"`
			Responsibility string `json:"responsibility"`
		} `json:"decision"`
	}
	if err := json.Unmarshal([]byte(previewJSON), &preview); err != nil {
		t.Fatalf("preview JSON should decode: %v; output=%s", err, previewJSON)
	}
	if preview.Decision.ModelEntryID != "planner-opus" || preview.Decision.SelectedBy != "model_router" || preview.Decision.Responsibility != "plan" {
		t.Fatalf("unexpected preview decision: %+v output=%s", preview.Decision, previewJSON)
	}
}

func TestAgentToolRoutesWhenInputContainsMainAgentDefaults(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	configHome := filepath.Join(t.TempDir(), "config-home")
	if err := os.MkdirAll(configHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "true")
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		return nil
	})
	t.Cleanup(restore)

	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{
		"defaultProvider":"codex",
		"provider":"codex",
		"model":"gpt-5.5",
		"baseURL":"https://chatgpt.com/backend-api/codex",
		"providers":{
			"codex":{"type":"codex","baseURL":"https://chatgpt.com/backend-api/codex","auth":"oauth","oauthProvider":"codex","openAIAPI":"responses","enabled":true},
			"deepseek-main":{"type":"openai-compatible","baseURL":"https://api.deepseek.com/v1","enabled":true,"priority":90}
		},
		"models":{
			"technical-deepseek":{"provider":"deepseek-main","model":"deepseek-v4-flash","capabilities":["tool_call","reasoning"],"responsibilities":["implement","debug","qa"],"enabled":true,"quality":8,"speed":9,"cost":2},
			"codex-technical":{"provider":"codex","model":"gpt-5.5","capabilities":["tool_call","reasoning"],"responsibilities":["implement","debug","qa"],"enabled":true,"quality":7,"speed":4,"cost":6}
		},
		"agentModelRouting":{"enabled":true,"defaultProfile":"technical-deepseek","responsibilities":{"implement":["technical-deepseek","codex-technical"],"debug":["technical-deepseek","codex-technical"],"qa":["technical-deepseek","codex-technical"]}}
	}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}

	agentJSON, err := handleAgentBuiltin(`{"name":"technical","prompt":"implement parser","description":"technical implementation lane","responsibility":"implement","workspace_dir":"` + workspace + `","provider":"codex","model":"gpt-5.5","base_url":"https://chatgpt.com/backend-api/codex"}`)
	if err != nil {
		t.Fatalf("agent failed: %v", err)
	}
	var result struct {
		Model        *string `json:"model"`
		Provider     *string `json:"provider"`
		BaseURL      *string `json:"base_url"`
		ModelEntryID *string `json:"model_entry_id"`
		SelectedBy   *string `json:"selected_by"`
	}
	if err := json.Unmarshal([]byte(agentJSON), &result); err != nil {
		t.Fatalf("agent output should decode: %v; output=%s", err, agentJSON)
	}
	if stringPtrValue(result.Model) != "deepseek-v4-flash" ||
		stringPtrValue(result.Provider) != "deepseek-main" ||
		stringPtrValue(result.BaseURL) != "https://api.deepseek.com/v1" ||
		stringPtrValue(result.ModelEntryID) != "technical-deepseek" ||
		stringPtrValue(result.SelectedBy) != "model_router" {
		t.Fatalf("direct agent should use routed technical model, got %+v raw=%s", result, agentJSON)
	}

	select {
	case manifest := <-seen:
		if stringPtrValue(manifest.Model) != "deepseek-v4-flash" || stringPtrValue(manifest.Provider) != "deepseek-main" || stringPtrValue(manifest.ModelEntryID) != "technical-deepseek" {
			t.Fatalf("runner manifest should use routed technical model: %+v", manifest)
		}
		waitForRuntimeAgentManifestStatus(t, manifest.ManifestFile, "completed")
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for agent manifest")
	}
}

func TestTeamCreateRoutesWhenParentDefaultsMatchMainAgentDefaults(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	configHome := filepath.Join(t.TempDir(), "config-home")
	if err := os.MkdirAll(configHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "true")
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		return nil
	})
	t.Cleanup(restore)

	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{
		"defaultProvider":"codex",
		"provider":"codex",
		"model":"gpt-5.5",
		"baseURL":"https://chatgpt.com/backend-api/codex",
		"providers":{
			"codex":{"type":"codex","baseURL":"https://chatgpt.com/backend-api/codex","auth":"oauth","oauthProvider":"codex","openAIAPI":"responses","enabled":true},
			"deepseek-main":{"type":"openai-compatible","baseURL":"https://api.deepseek.com/v1","enabled":true,"priority":90}
		},
		"models":{
			"technical-deepseek":{"provider":"deepseek-main","model":"deepseek-v4-flash","capabilities":["tool_call","reasoning"],"responsibilities":["implement","debug","qa"],"enabled":true,"quality":8,"speed":9,"cost":2},
			"codex-technical":{"provider":"codex","model":"gpt-5.5","capabilities":["tool_call","reasoning"],"responsibilities":["implement","debug","qa"],"enabled":true,"quality":7,"speed":4,"cost":6}
		},
		"agentModelRouting":{"enabled":true,"defaultProfile":"technical-deepseek","responsibilities":{"implement":["technical-deepseek","codex-technical"],"debug":["technical-deepseek","codex-technical"],"qa":["technical-deepseek","codex-technical"]}}
	}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()

	teamJSON, err := handleTeamCreateBuiltinWithDefaults(
		`{"name":"routing-defaults","tasks":[{"prompt":"implement parser","description":"technical implementation lane","responsibility":"implement","workspace_dir":"`+workspace+`"}]}`,
		AgentDefaultRoute{
			Provider:      "codex",
			Model:         "gpt-5.5",
			BaseURL:       "https://chatgpt.com/backend-api/codex",
			OpenAIAPI:     "responses",
			Auth:          "oauth",
			OAuthProvider: "codex",
		},
		nil,
	)
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	var teamResult struct {
		Agents []struct {
			Model        *string `json:"model"`
			Provider     *string `json:"provider"`
			BaseURL      *string `json:"base_url"`
			ModelEntryID *string `json:"model_entry_id"`
			SelectedBy   *string `json:"selected_by"`
			ManifestFile string  `json:"manifest_file"`
		} `json:"agents"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(teamJSON), &teamResult); err != nil {
		t.Fatalf("team_create output should decode: %v; output=%s", err, teamJSON)
	}
	if len(teamResult.Warnings) != 0 || len(teamResult.Agents) != 1 {
		t.Fatalf("unexpected team output: %+v raw=%s", teamResult, teamJSON)
	}
	agent := teamResult.Agents[0]
	if stringPtrValue(agent.Model) != "deepseek-v4-flash" ||
		stringPtrValue(agent.Provider) != "deepseek-main" ||
		stringPtrValue(agent.BaseURL) != "https://api.deepseek.com/v1" ||
		stringPtrValue(agent.ModelEntryID) != "technical-deepseek" ||
		stringPtrValue(agent.SelectedBy) != "model_router" {
		t.Fatalf("team lane should ignore inherited main-agent defaults and use routed technical model, got %+v raw=%s", agent, teamJSON)
	}
	select {
	case manifest := <-seen:
		if stringPtrValue(manifest.Model) != "deepseek-v4-flash" || stringPtrValue(manifest.Provider) != "deepseek-main" || stringPtrValue(manifest.ModelEntryID) != "technical-deepseek" {
			t.Fatalf("runner manifest should use routed technical model: %+v", manifest)
		}
		waitForRuntimeAgentManifestStatus(t, manifest.ManifestFile, "completed")
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for team agent manifest")
	}
}

func TestTeamCreateUsesAgentBrainsFallbackWhenParentDefaultsDifferFromWorkspaceDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	configHome := filepath.Join(t.TempDir(), "config-home")
	if err := os.MkdirAll(configHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "true")
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		return nil
	})
	t.Cleanup(restore)

	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{
		"defaultProvider":"openai",
		"provider":"openai",
		"model":"gpt-4o",
		"baseURL":"https://api.openai.com/v1",
		"providers":{
			"openai":{"type":"openai","baseURL":"https://api.openai.com/v1","enabled":true},
			"codex":{"type":"codex","baseURL":"https://chatgpt.com/backend-api/codex","auth":"oauth","oauthProvider":"codex","openAIAPI":"responses","enabled":true},
			"deepseek-main":{"type":"openai-compatible","baseURL":"https://api.deepseek.com/v1","enabled":true,"priority":90}
		},
		"models":{
			"agent-brains-fallback":{"provider":"deepseek-main","model":"deepseek-v4-flash","capabilities":["tool_call","reasoning"],"enabled":true,"quality":8,"speed":9,"cost":2},
			"openai-main":{"provider":"openai","model":"gpt-4o","capabilities":["tool_call","reasoning"],"enabled":true,"quality":7,"speed":6,"cost":6},
			"codex-parent":{"provider":"codex","model":"gpt-5.5","capabilities":["tool_call","reasoning"],"enabled":true,"quality":7,"speed":4,"cost":6}
		},
		"agentModelRouting":{"enabled":true,"defaultProfile":"agent-brains-fallback","responsibilities":{"implement":["openai-main"]}}
	}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()

	teamJSON, err := handleTeamCreateBuiltinWithDefaults(
		`{"name":"agent-brain-fallback","tasks":[{"prompt":"research options","description":"research lane","responsibility":"research","workspace_dir":"`+workspace+`"}]}`,
		AgentDefaultRoute{
			Provider:      "codex",
			Model:         "gpt-5.5",
			BaseURL:       "https://chatgpt.com/backend-api/codex",
			OpenAIAPI:     "responses",
			Auth:          "oauth",
			OAuthProvider: "codex",
		},
		nil,
	)
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	var teamResult struct {
		Agents []struct {
			Model        *string `json:"model"`
			Provider     *string `json:"provider"`
			BaseURL      *string `json:"base_url"`
			ModelEntryID *string `json:"model_entry_id"`
			SelectedBy   *string `json:"selected_by"`
			ManifestFile string  `json:"manifest_file"`
		} `json:"agents"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(teamJSON), &teamResult); err != nil {
		t.Fatalf("team_create output should decode: %v; output=%s", err, teamJSON)
	}
	if len(teamResult.Warnings) != 0 || len(teamResult.Agents) != 1 {
		t.Fatalf("unexpected team output: %+v raw=%s", teamResult, teamJSON)
	}
	agent := teamResult.Agents[0]
	if stringPtrValue(agent.Model) != "deepseek-v4-flash" ||
		stringPtrValue(agent.Provider) != "deepseek-main" ||
		stringPtrValue(agent.BaseURL) != "https://api.deepseek.com/v1" ||
		stringPtrValue(agent.ModelEntryID) != "agent-brains-fallback" ||
		stringPtrValue(agent.SelectedBy) != "model_router" {
		t.Fatalf("team lane should use Agent Brains fallback instead of inherited parent route, got %+v raw=%s", agent, teamJSON)
	}
	select {
	case manifest := <-seen:
		if stringPtrValue(manifest.Model) != "deepseek-v4-flash" || stringPtrValue(manifest.Provider) != "deepseek-main" || stringPtrValue(manifest.ModelEntryID) != "agent-brains-fallback" {
			t.Fatalf("runner manifest should use Agent Brains fallback model: %+v", manifest)
		}
		waitForRuntimeAgentManifestStatus(t, manifest.ManifestFile, "completed")
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for team agent manifest")
	}
}

func TestAgentToolUsesAgentBrainsFallbackWhenNoRouteMatches(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	configHome := filepath.Join(t.TempDir(), "config-home")
	if err := os.MkdirAll(configHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "true")
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		return nil
	})
	t.Cleanup(restore)

	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{
		"defaultProvider":"codex",
		"provider":"codex",
		"model":"gpt-5.5",
		"baseURL":"https://chatgpt.com/backend-api/codex",
		"providers":{
			"codex":{"type":"codex","baseURL":"https://chatgpt.com/backend-api/codex","auth":"oauth","oauthProvider":"codex","openAIAPI":"responses","enabled":true},
			"deepseek-main":{"type":"openai-compatible","baseURL":"https://api.deepseek.com/v1","enabled":true,"priority":90}
		},
		"models":{
			"agent-brains-fallback":{"provider":"deepseek-main","model":"deepseek-v4-flash","capabilities":["tool_call","reasoning"],"enabled":true,"quality":8,"speed":9,"cost":2},
			"codex-main":{"provider":"codex","model":"gpt-5.5","capabilities":["tool_call","reasoning"],"enabled":true,"quality":7,"speed":4,"cost":6}
		},
		"agentModelRouting":{"enabled":true,"defaultProfile":"agent-brains-fallback","responsibilities":{"implement":["codex-main"]}}
	}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}

	agentJSON, err := handleAgentBuiltin(`{"name":"research","prompt":"research options","description":"research lane","responsibility":"research","workspace_dir":"` + workspace + `","provider":"codex","model":"gpt-5.5","base_url":"https://chatgpt.com/backend-api/codex"}`)
	if err != nil {
		t.Fatalf("agent failed: %v", err)
	}
	var result struct {
		Model        *string `json:"model"`
		Provider     *string `json:"provider"`
		BaseURL      *string `json:"base_url"`
		ModelEntryID *string `json:"model_entry_id"`
		SelectedBy   *string `json:"selected_by"`
	}
	if err := json.Unmarshal([]byte(agentJSON), &result); err != nil {
		t.Fatalf("agent output should decode: %v; output=%s", err, agentJSON)
	}
	if stringPtrValue(result.Model) != "deepseek-v4-flash" ||
		stringPtrValue(result.Provider) != "deepseek-main" ||
		stringPtrValue(result.BaseURL) != "https://api.deepseek.com/v1" ||
		stringPtrValue(result.ModelEntryID) != "agent-brains-fallback" {
		t.Fatalf("direct agent should use Agent Brains fallback model, got %+v raw=%s", result, agentJSON)
	}

	select {
	case manifest := <-seen:
		if stringPtrValue(manifest.Model) != "deepseek-v4-flash" || stringPtrValue(manifest.Provider) != "deepseek-main" || stringPtrValue(manifest.ModelEntryID) != "agent-brains-fallback" {
			t.Fatalf("runner manifest should use Agent Brains fallback model: %+v", manifest)
		}
		waitForRuntimeAgentManifestStatus(t, manifest.ManifestFile, "completed")
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for agent manifest")
	}
}

// TestTeamCreateRoutesAgentModelsWhenConfigured verifies the behavior covered by team create
// routes agent models when configured.
func TestTeamCreateRoutesAgentModelsWhenConfigured(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	configHome := filepath.Join(t.TempDir(), "config-home")
	if err := os.MkdirAll(configHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "true")
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	releaseRunner := make(chan struct{})
	var releaseOnce sync.Once
	releaseAgents := func() { releaseOnce.Do(func() { close(releaseRunner) }) }
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, _ *tools.AgentJob) error {
		<-releaseRunner
		return nil
	})
	t.Cleanup(func() {
		releaseAgents()
		restore()
	})
	workspace := writeRuntimeRoutingSettings(t)
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()

	teamJSON, err := handleTeamCreateBuiltin(`{"name":"routing","tasks":[{"prompt":"implement parser support","description":"implementation lane","responsibility":"implement","workspace_dir":"` + workspace + `"}]}`)
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	var teamResult struct {
		Agents []struct {
			AgentID        string   `json:"agent_id"`
			Model          *string  `json:"model"`
			Provider       *string  `json:"provider"`
			BaseURL        *string  `json:"base_url"`
			Responsibility *string  `json:"responsibility"`
			ModelEntryID   *string  `json:"model_entry_id"`
			SelectedBy     *string  `json:"selected_by"`
			FallbackChain  []string `json:"fallback_chain"`
			ManifestFile   string   `json:"manifest_file"`
		} `json:"agents"`
		Warnings []string `json:"warnings"`
		TeamID   string   `json:"team_id"`
	}
	if err := json.Unmarshal([]byte(teamJSON), &teamResult); err != nil {
		t.Fatalf("team_create output should decode: %v; output=%s", err, teamJSON)
	}
	if len(teamResult.Warnings) != 0 {
		t.Fatalf("unexpected route warnings: %+v output=%s", teamResult.Warnings, teamJSON)
	}
	if len(teamResult.Agents) != 1 {
		t.Fatalf("expected one agent: %s", teamJSON)
	}
	agent := teamResult.Agents[0]
	if stringPtrValue(agent.Model) != "qwopus3.6-27b-v1-preview" ||
		stringPtrValue(agent.Provider) != "local-lmstudio" ||
		stringPtrValue(agent.BaseURL) != "http://127.0.0.1:1234/v1" ||
		stringPtrValue(agent.Responsibility) != "implement" ||
		stringPtrValue(agent.ModelEntryID) != "local-qwopus" ||
		stringPtrValue(agent.SelectedBy) != "model_router" {
		t.Fatalf("agent route metadata not applied: %+v output=%s", agent, teamJSON)
	}
	if len(agent.FallbackChain) == 0 || agent.FallbackChain[0] != "planner-opus" {
		t.Fatalf("expected planner fallback chain, got %+v", agent.FallbackChain)
	}
	if _, err := os.Stat(agent.ManifestFile); err != nil {
		t.Fatalf("manifest should exist: %v", err)
	}

	statusJSON, err := handleTeamGetBuiltin(`{"team_id":"` + teamResult.TeamID + `"}`)
	if err != nil {
		t.Fatalf("team_get failed: %v", err)
	}
	var status teamStatusSnapshot
	if err := json.Unmarshal([]byte(statusJSON), &status); err != nil {
		t.Fatalf("team_get output should decode: %v; output=%s", err, statusJSON)
	}
	if len(status.Agents) != 1 || stringPtrValue(status.Agents[0].ModelEntryID) != "local-qwopus" || stringPtrValue(status.Agents[0].SelectedBy) != "model_router" {
		t.Fatalf("team status should expose route metadata: %+v output=%s", status.Agents, statusJSON)
	}
	releaseAgents()
	waitForRuntimeAgentManifestStatus(t, agent.ManifestFile, "completed")
}

// TestTeamCreateUsesConfiguredDefaultModelWhenRoutingDisabled verifies the behavior covered by
// team create uses configured default model when routing disabled.
func TestTeamCreateUsesConfiguredDefaultModelWhenRoutingDisabled(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	configHome := filepath.Join(t.TempDir(), "config-home")
	if err := os.MkdirAll(configHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "true")
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "false")
	seen := make(chan tools.AgentOutput, 1)
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, job *tools.AgentJob) error {
		seen <- job.Manifest
		return nil
	})
	t.Cleanup(restore)
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{
		"defaultProvider":"codex",
		"model":"gpt-5.5",
		"baseURL":"https://chatgpt.com/backend-api/codex",
		"auth":"oauth",
		"oauthProvider":"codex",
		"openAIAPI":"responses",
		"providers":{"codex":{"type":"codex","baseURL":"https://chatgpt.com/backend-api/codex","auth":"oauth","oauthProvider":"codex","openAIAPI":"responses","enabled":true}},
		"models":{"codex-gpt-5.5":{"provider":"codex","model":"gpt-5.5","capabilities":["tool_call","reasoning"],"responsibilities":["implement","qa"]}},
		"agentModelRouting":{"enabled":false,"responsibilities":{"implement":["codex-gpt-5.5"],"qa":["codex-gpt-5.5"]}}
	}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()

	teamJSON, err := handleTeamCreateBuiltin(`{"name":"default-route","tasks":[{"prompt":"implement default model","description":"implementation lane","responsibility":"implement","workspace_dir":"` + workspace + `"}]}`)
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	var teamResult struct {
		Agents []struct {
			Model        *string `json:"model"`
			Provider     *string `json:"provider"`
			BaseURL      *string `json:"base_url"`
			ModelEntryID *string `json:"model_entry_id"`
			SelectedBy   *string `json:"selected_by"`
			ManifestFile string  `json:"manifest_file"`
		} `json:"agents"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(teamJSON), &teamResult); err != nil {
		t.Fatalf("team_create output should decode: %v; output=%s", err, teamJSON)
	}
	if len(teamResult.Warnings) != 0 || len(teamResult.Agents) != 1 {
		t.Fatalf("unexpected team output: %+v raw=%s", teamResult, teamJSON)
	}
	agent := teamResult.Agents[0]
	if stringPtrValue(agent.Model) != "gpt-5.5" ||
		stringPtrValue(agent.Provider) != "codex" ||
		stringPtrValue(agent.BaseURL) != "https://chatgpt.com/backend-api/codex" ||
		stringPtrValue(agent.ModelEntryID) != "default" ||
		stringPtrValue(agent.SelectedBy) != "default" {
		t.Fatalf("agent should use configured default model via inherited provider override, got %+v output=%s", agent, teamJSON)
	}
	select {
	case manifest := <-seen:
		if manifest.Model == nil || *manifest.Model != "gpt-5.5" {
			t.Fatalf("manifest model = %v, want gpt-5.5", manifest.Model)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for launched agent")
	}
	waitForRuntimeAgentManifestStatus(t, agent.ManifestFile, "completed")
}

// TestDirectAgentRoutingUsesGSDResponsibilityAliases verifies the behavior covered by direct
// agent routing uses gsd responsibility aliases.
func TestDirectAgentRoutingUsesGSDResponsibilityAliases(t *testing.T) {
	workspace := writeRuntimeRoutingSettings(t)
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), "config-home"))
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "true")
	subagentType := "gsd-debugger"
	input := tools.AgentInput{
		Description:  "debug production failure",
		Prompt:       "find root cause",
		SubagentType: &subagentType,
	}

	warnings := routeAgentInputForWorkspace(&input, workspace)
	if len(warnings) != 0 {
		t.Fatalf("unexpected route warnings: %+v", warnings)
	}
	if stringPtrValue(input.Responsibility) != "debug" ||
		stringPtrValue(input.ModelEntryID) != "local-qwopus" ||
		stringPtrValue(input.SelectedBy) != "model_router" ||
		stringPtrValue(input.Model) != "qwopus3.6-27b-v1-preview" {
		t.Fatalf("GSD direct agent routing not applied: %+v", input)
	}
	if len(input.FallbackChain) == 0 || input.FallbackChain[0] != "planner-opus" {
		t.Fatalf("expected planner fallback for debugger, got %+v", input.FallbackChain)
	}
}
