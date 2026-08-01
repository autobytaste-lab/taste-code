// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// TestWorkerRouteMetadataPersistsThroughPromptReceiptAndStateFile verifies the behavior
// covered by worker route metadata persists through prompt receipt and state file.
func TestWorkerRouteMetadataPersistsThroughPromptReceiptAndStateFile(t *testing.T) {
	workspace := writeRuntimeRoutingSettings(t)
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), "config-home"))
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "true")
	defaultWorkerRegistry = NewWorkerRegistry()

	createdJSON, err := handleWorkerCreate(`{"cwd":"` + workspace + `","trusted_roots":["` + workspace + `"],"responsibility":"implement","privacy":"local_only","prompt":"implement private API key handling"}`)
	if err != nil {
		t.Fatalf("worker_create failed: %v", err)
	}
	var created struct {
		WorkerID string            `json:"worker_id"`
		Route    *WorkerModelRoute `json:"route"`
	}
	if err := json.Unmarshal([]byte(createdJSON), &created); err != nil {
		t.Fatalf("worker_create output should decode: %v; output=%s", err, createdJSON)
	}
	if created.Route == nil || stringPtrValue(created.Route.ModelEntryID) != "local-qwopus" || stringPtrValue(created.Route.Privacy) != "local_only" {
		t.Fatalf("worker route metadata not applied: %+v output=%s", created.Route, createdJSON)
	}
	for _, fallback := range created.Route.FallbackChain {
		if fallback == "default" {
			t.Fatalf("local_only worker route should not include default fallback: %+v", created.Route.FallbackChain)
		}
	}
	if _, err := handleWorkerObserve(`{"worker_id":"` + created.WorkerID + `","screen_text":"ready for prompt"}`); err != nil {
		t.Fatalf("worker_observe failed: %v", err)
	}
	sentJSON, err := handleWorkerSendPrompt(`{"worker_id":"` + created.WorkerID + `","prompt":"implement task","task_receipt":{"repo":"taste-code","task_kind":"implementation","source_surface":"automation","objective_preview":"implement private API key handling"}}`)
	if err != nil {
		t.Fatalf("worker_send_prompt failed: %v", err)
	}
	var sent struct {
		ExpectedReceipt *WorkerTaskReceipt `json:"expected_receipt"`
	}
	if err := json.Unmarshal([]byte(sentJSON), &sent); err != nil {
		t.Fatalf("worker_send_prompt output should decode: %v; output=%s", err, sentJSON)
	}
	if sent.ExpectedReceipt == nil || sent.ExpectedReceipt.Route == nil || stringPtrValue(sent.ExpectedReceipt.Route.ModelEntryID) != "local-qwopus" {
		t.Fatalf("prompt receipt should inherit worker route: %+v output=%s", sent.ExpectedReceipt, sentJSON)
	}
	stateBytes, err := os.ReadFile(filepath.Join(workspace, ".tastecode", "worker-state.json"))
	if err != nil {
		t.Fatalf("worker state file should exist: %v", err)
	}
	var state struct {
		Route *WorkerModelRoute `json:"route"`
	}
	if err := json.Unmarshal(stateBytes, &state); err != nil {
		t.Fatalf("worker state file should decode: %v\n%s", err, stateBytes)
	}
	if state.Route == nil || stringPtrValue(state.Route.ModelEntryID) != "local-qwopus" {
		t.Fatalf("worker state should expose route metadata: %+v\n%s", state.Route, stateBytes)
	}
}

// TestRunTaskPacketPersistsRouteMetadata verifies the behavior covered by run task packet
// persists route metadata.
func TestRunTaskPacketPersistsRouteMetadata(t *testing.T) {
	workspace := writeRuntimeRoutingSettings(t)
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), "config-home"))
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "true")
	defaultTaskRegistry = taskregistry.NewTaskRegistry()

	packetJSON, err := handleRunTaskPacketBuiltin(`{"cwd":"` + workspace + `","objective":"fix private token leak","scope":"internal/runtime","repo":"taste-code","branch_policy":"none","acceptance_tests":["go test ./internal/runtime"],"commit_policy":"none","reporting_contract":"summary","escalation_policy":"ask","responsibility":"implement","privacy":"local_only"}`)
	if err != nil {
		t.Fatalf("run_task_packet failed: %v", err)
	}
	var task struct {
		TaskID string                 `json:"task_id"`
		Route  map[string]interface{} `json:"route"`
	}
	if err := json.Unmarshal([]byte(packetJSON), &task); err != nil {
		t.Fatalf("task packet output should decode: %v; output=%s", err, packetJSON)
	}
	if task.TaskID == "" || task.Route["model_entry_id"] != "local-qwopus" || task.Route["privacy"] != "local_only" {
		t.Fatalf("task packet route metadata not persisted: %+v output=%s", task, packetJSON)
	}
	listJSON, err := handleTaskListBuiltin()
	if err != nil {
		t.Fatalf("task_list failed: %v", err)
	}
	var list struct {
		Tasks []struct {
			TaskID string                 `json:"task_id"`
			Route  map[string]interface{} `json:"route"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(listJSON), &list); err != nil {
		t.Fatalf("task_list output should decode: %v; output=%s", err, listJSON)
	}
	if len(list.Tasks) != 1 || list.Tasks[0].Route["model_entry_id"] != "local-qwopus" {
		t.Fatalf("task_list should retain route metadata: %+v output=%s", list.Tasks, listJSON)
	}
}

// TestConcurrentTeamCreateRoutesDeterministically verifies the behavior covered by concurrent
// team create routes deterministically.
func TestConcurrentTeamCreateRoutesDeterministically(t *testing.T) {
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
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, _ *tools.AgentJob) error {
		return nil
	})
	t.Cleanup(restore)
	workspace := writeRuntimeRoutingSettings(t)
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()

	const teams = 16
	var wg sync.WaitGroup
	errs := make(chan error, teams)
	for i := 0; i < teams; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			teamJSON, err := handleTeamCreateBuiltin(fmt.Sprintf(`{
				"name":"routing-%02d",
				"tasks":[
					{"prompt":"implement parser %02d","description":"implementation","responsibility":"implement","workspace_dir":"%s"},
					{"prompt":"review parser %02d","description":"review","responsibility":"review","workspace_dir":"%s"}
				]
			}`, i, i, workspace, i, workspace))
			if err != nil {
				errs <- err
				return
			}
			var teamResult struct {
				TeamID string `json:"team_id"`
				Agents []struct {
					Responsibility *string `json:"responsibility"`
					ModelEntryID   *string `json:"model_entry_id"`
					SelectedBy     *string `json:"selected_by"`
					ManifestFile   string  `json:"manifest_file"`
				} `json:"agents"`
				Warnings []string `json:"warnings"`
			}
			if err := json.Unmarshal([]byte(teamJSON), &teamResult); err != nil {
				errs <- fmt.Errorf("decode team %d: %w; output=%s", i, err, teamJSON)
				return
			}
			if len(teamResult.Warnings) != 0 {
				errs <- fmt.Errorf("team %d warnings: %+v", i, teamResult.Warnings)
				return
			}
			if len(teamResult.Agents) != 2 {
				errs <- fmt.Errorf("team %d agents = %d, want 2; output=%s", i, len(teamResult.Agents), teamJSON)
				return
			}
			seen := map[string]string{}
			for _, agent := range teamResult.Agents {
				if stringPtrValue(agent.SelectedBy) != "model_router" {
					errs <- fmt.Errorf("team %d agent not routed: %+v", i, agent)
					return
				}
				seen[stringPtrValue(agent.Responsibility)] = stringPtrValue(agent.ModelEntryID)
			}
			if seen["implement"] != "local-qwopus" || seen["review"] != "planner-opus" {
				errs <- fmt.Errorf("team %d routes = %+v, want implement/local and review/planner", i, seen)
				return
			}
			for _, agent := range teamResult.Agents {
				if err := waitRuntimeAgentManifestStatus(agent.ManifestFile, "completed"); err != nil {
					errs <- err
					return
				}
			}
			if err := waitForRuntimeTeamOrchestrationTerminalByRegistry(defaultTeamRegistry, teamResult.TeamID, 5*time.Second); err != nil {
				errs <- err
				return
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}

// waitForRuntimeAgentManifestStatus implements the wait for runtime agent manifest status operation.
func waitForRuntimeAgentManifestStatus(t *testing.T, manifestFile string, want string) {
	t.Helper()
	if err := waitRuntimeAgentManifestStatus(manifestFile, want); err != nil {
		t.Fatal(err)
	}
}

// waitRuntimeAgentManifestStatus implements the wait runtime agent manifest status operation.
func waitRuntimeAgentManifestStatus(manifestFile string, want string) error {
	deadline := time.Now().Add(time.Second)
	for {
		manifest, err := tools.LoadAgentManifestFile(manifestFile)
		if err == nil && manifest.Status == want {
			return nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return fmt.Errorf("agent manifest %s did not load before timeout: %w", manifestFile, err)
			}
			return fmt.Errorf("agent manifest %s status did not become %q", manifestFile, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitForRuntimeTeamOrchestrationTerminal implements the wait for runtime team orchestration
// terminal operation.
func waitForRuntimeTeamOrchestrationTerminal(t *testing.T, teamID string) {
	t.Helper()
	if err := waitForRuntimeTeamOrchestrationTerminalByRegistry(defaultTeamRegistry, teamID, 5*time.Second); err != nil {
		t.Fatal(err)
	}
}

// waitForRuntimeTeamOrchestrationTerminalByRegistry implements the wait for runtime team
// orchestration terminal by registry operation.
func waitForRuntimeTeamOrchestrationTerminalByRegistry(registry *TeamRegistry, teamID string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		team, ok := registry.Get(teamID)
		if ok && team.Orchestration != nil && team.Orchestration.Status.IsTerminal() {
			return nil
		}
		if time.Now().After(deadline) {
			if !ok {
				return fmt.Errorf("team %s not found before orchestration timeout", teamID)
			}
			if team.Orchestration == nil {
				return fmt.Errorf("team %s orchestration did not start before timeout", teamID)
			}
			activity := strings.TrimSpace(team.Orchestration.CurrentActivity)
			if activity != "" {
				return fmt.Errorf("team %s orchestration did not reach terminal state, last status=%s, activity=%s", teamID, team.Orchestration.Status, activity)
			}
			return fmt.Errorf("team %s orchestration did not reach terminal state, last status=%s", teamID, team.Orchestration.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestModelRegistryStatusHealthCheckUsesCache verifies the behavior covered by model registry
// status health check uses cache.
func TestModelRegistryStatusHealthCheckUsesCache(t *testing.T) {
	t.Setenv("TASTECODE_CONFIG_HOME", t.TempDir())
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("OPENAI_API_KEY", "")
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/models" {
			t.Fatalf("health path = %q, want /models", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()

	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{
		"defaultProvider": "openai",
		"model": "gpt-test",
		"providers": {
			"local-health": {"type":"openai-compatible","baseURL":"` + server.URL + `","enabled":true}
		},
		"models": {
			"local-health-model": {"provider":"local-health","model":"gpt-test","capabilities":["tool_call"],"responsibilities":["implement"],"enabled":true}
		},
		"agentModelRouting": {"enabled": true, "healthCacheTTLSeconds": 300}
	}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}

	first, err := handleModelRegistryStatusBuiltin(`{"cwd":"` + workspace + `","check_health":true,"health_timeout_ms":1000}`)
	if err != nil {
		t.Fatalf("model_registry_status first health failed: %v", err)
	}
	second, err := handleModelRegistryStatusBuiltin(`{"cwd":"` + workspace + `","check_health":true,"health_timeout_ms":1000}`)
	if err != nil {
		t.Fatalf("model_registry_status cached health failed: %v", err)
	}
	if requests != 1 {
		t.Fatalf("health endpoint requests = %d, want cached single request", requests)
	}
	if !statusProviderHealthCached(t, first, "local-health", false) {
		t.Fatalf("first health result should not be cached: %s", first)
	}
	if !statusProviderHealthCached(t, second, "local-health", true) {
		t.Fatalf("second health result should be cached: %s", second)
	}
}

// TestModelRegistryStatusHealthCheckPreservesNamedProviderConnectivity verifies the behavior
// covered by model registry status health check preserves named provider connectivity.
func TestModelRegistryStatusHealthCheckPreservesNamedProviderConnectivity(t *testing.T) {
	t.Setenv("TASTECODE_CONFIG_HOME", t.TempDir())
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("OPENAI_API_KEY", "")
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.URL.Path != "/api/v1/models" {
			http.Error(w, "wrong endpoint", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[{"id":"local-model"}]}`))
	}))
	defer server.Close()

	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{
		"defaultProvider": "openai",
		"model": "local-model",
		"providers": {
			"native-lmstudio-health": {"type":"lmstudio","baseURL":"` + server.URL + `","enabled":true}
		},
		"models": {
			"native-lmstudio-model": {"provider":"native-lmstudio-health","model":"local-model","capabilities":["tool_call"],"responsibilities":["implement"],"enabled":true}
		},
		"agentModelRouting": {"enabled": true, "healthCacheTTLSeconds": 1}
	}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}

	raw, err := handleModelRegistryStatusBuiltin(`{"cwd":"` + workspace + `","check_health":true,"health_timeout_ms":1000}`)
	if err != nil {
		t.Fatalf("model_registry_status health failed: %v", err)
	}
	if gotPath != "/api/v1/models" {
		t.Fatalf("health path = %q, want /api/v1/models; output=%s", gotPath, raw)
	}
	if !statusProviderHealthCached(t, raw, "native-lmstudio-health", false) {
		t.Fatalf("LM Studio health should be ok and uncached: %s", raw)
	}
}

// writeRuntimeRoutingSettings implements the write runtime routing settings operation.
func writeRuntimeRoutingSettings(t *testing.T) string {
	t.Helper()
	workspace := t.TempDir()
	settingsDir := filepath.Join(workspace, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{
		"defaultProvider": "openai",
		"model": "gpt-4o",
		"baseURL": "https://api.openai.com/v1",
		"providers": {
			"local-lmstudio": {
				"type": "openai-compatible",
				"baseURL": "http://127.0.0.1:1234/v1",
				"enabled": true,
				"priority": 80,
				"local": true
			},
			"anthropic-main": {
				"type": "anthropic",
				"baseURL": "https://api.anthropic.com",
				"enabled": true,
				"priority": 50
			}
		},
		"models": {
			"local-qwopus": {
				"provider": "local-lmstudio",
				"model": "qwopus3.6-27b-v1-preview",
				"capabilities": ["tool_call", "reasoning", "vision"],
				"responsibilities": ["implement", "qa", "debug"],
				"quality": 8,
				"speed": 6,
				"cost": 1,
				"contextWindow": 256000,
				"maxOutputTokens": 16000,
				"enabled": true
			},
			"planner-opus": {
				"provider": "anthropic-main",
				"model": "claude-opus-4-6",
				"capabilities": ["tool_call", "reasoning", "vision"],
				"responsibilities": ["plan", "architecture", "review", "research"],
				"quality": 10,
				"speed": 4,
				"cost": 9,
				"contextWindow": 200000,
				"maxOutputTokens": 32000,
				"enabled": true
			}
		},
		"agentModelRouting": {
			"enabled": true,
			"maxFallbacks": 2,
			"responsibilities": {
				"plan": ["planner-opus", "local-qwopus"],
				"implement": ["local-qwopus", "planner-opus"],
				"qa": ["local-qwopus", "planner-opus"],
				"review": ["planner-opus", "local-qwopus"],
				"debug": ["local-qwopus", "planner-opus"]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	return workspace
}

// statusHasProvider implements the status has provider operation.
func statusHasProvider(providers []struct {
	ID      string `json:"id"`
	BaseURL string `json:"base_url"`
}, id string) bool {
	for _, provider := range providers {
		if provider.ID == id {
			return true
		}
	}
	return false
}

// statusHasModel implements the status has model operation.
func statusHasModel(models []struct {
	ID    string `json:"id"`
	Model string `json:"model"`
}, id string) bool {
	for _, model := range models {
		if model.ID == id {
			return true
		}
	}
	return false
}

// stringPtrValue implements the string ptr value operation.
func stringPtrValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// statusProviderHealthCached implements the status provider health cached operation.
func statusProviderHealthCached(t *testing.T, raw string, id string, cached bool) bool {
	t.Helper()
	var status struct {
		Providers []struct {
			ID     string `json:"id"`
			Health struct {
				Status string `json:"status"`
				Cached bool   `json:"cached"`
			} `json:"health"`
		} `json:"providers"`
	}
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		t.Fatalf("status JSON should decode: %v; output=%s", err, raw)
	}
	for _, provider := range status.Providers {
		if provider.ID == id {
			return provider.Health.Status == "ok" && provider.Health.Cached == cached
		}
	}
	return false
}
