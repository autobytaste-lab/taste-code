// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// installStubAgentRunner implements the install stub agent runner operation.
func installStubAgentRunner(t *testing.T) {
	t.Helper()
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	var wg sync.WaitGroup
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, _ *tools.AgentJob) error {
		wg.Add(1)
		defer wg.Done()
		return nil
	})
	t.Cleanup(func() {
		wg.Wait()
		restore()
	})
}

// TestAgentManifestIncrementalUpdatesPreserveLatestDiskFields verifies runner-side
// activity and lane-event saves merge with the latest manifest on disk instead of
// clobbering concurrent heartbeat/status updates from a stale in-memory copy.
func TestAgentManifestIncrementalUpdatesPreserveLatestDiskFields(t *testing.T) {
	tmp := t.TempDir()
	manifestFile := filepath.Join(tmp, "agents", "agent-race.json")
	if err := os.MkdirAll(filepath.Dir(manifestFile), 0o755); err != nil {
		t.Fatal(err)
	}
	initialHeartbeat := "2026-01-01T00:00:00Z"
	latestHeartbeat := "2026-01-01T00:00:05Z"
	stale := &tools.AgentOutput{
		AgentID:         "agent-race",
		Status:          "running",
		DerivedState:    "queued",
		CurrentActivity: "queued",
		HeartbeatAt:     &initialHeartbeat,
		ManifestFile:    manifestFile,
	}
	latest := *stale
	latest.DerivedState = "running"
	latest.CurrentActivity = "thinking"
	latest.HeartbeatAt = &latestHeartbeat
	latest.LaneEvents = []tools.LaneEvent{{Name: "heartbeat", At: latestHeartbeat}}
	if err := tools.SaveAgentManifest(&latest); err != nil {
		t.Fatal(err)
	}

	updateAgentCurrentActivity(stale, "using tool: read_file")
	recordAgentLaneEvent(stale, tools.LaneEvent{Name: "tool_use", At: "2026-01-01T00:00:06Z"})

	got, err := tools.LoadAgentManifestFile(manifestFile)
	if err != nil {
		t.Fatal(err)
	}
	if got.CurrentActivity != "using tool: read_file" {
		t.Fatalf("current activity = %q", got.CurrentActivity)
	}
	if got.HeartbeatAt == nil || *got.HeartbeatAt != latestHeartbeat {
		t.Fatalf("heartbeat was clobbered: got %v want %q", got.HeartbeatAt, latestHeartbeat)
	}
	if len(got.LaneEvents) != 2 || got.LaneEvents[0].Name != "heartbeat" || got.LaneEvents[1].Name != "tool_use" {
		t.Fatalf("lane events were not merged: %+v", got.LaneEvents)
	}
	if stale.HeartbeatAt == nil || *stale.HeartbeatAt != latestHeartbeat || len(stale.LaneEvents) != 2 {
		t.Fatalf("in-memory manifest was not refreshed: heartbeat=%v events=%+v", stale.HeartbeatAt, stale.LaneEvents)
	}
}

func isolateAgentRunnerConfigHome(t *testing.T, tmp string) {
	t.Helper()
	home := filepath.Join(tmp, "home")
	configHome := filepath.Join(home, ".tastecode")
	t.Setenv("HOME", home)
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	for _, key := range []string{
		"TASTECODE_AGENT_MODEL_ROUTING_ENABLED",
		"TASTECODE_AGENT_MODEL_ROUTING_DEFAULT_PROFILE",
		"TASTECODE_AGENT_MODEL_ROUTING_LOCAL_FIRST",
		"TASTECODE_AGENT_MODEL_ROUTING_FALLBACK_POLICY",
		"TASTECODE_AGENT_MODEL_ROUTING_MAX_FALLBACKS",
		"TASTECODE_AGENT_MODEL_ROUTING_HEALTH_CACHE_TTL_SECONDS",
		"TASTECODE_AGENT_MODEL_ROUTING_RESPONSIBILITIES",
	} {
		t.Setenv(key, "")
	}
	if err := os.MkdirAll(configHome, 0o755); err != nil {
		t.Fatalf("mkdir config home: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte("{}"), 0o644); err != nil {
		t.Fatalf("write isolated user settings: %v", err)
	}
}

func TestAgentActivityUpdatePublishesTeamMonitorEvent(t *testing.T) {
	tmp := t.TempDir()
	manifestFile := filepath.Join(tmp, "agents", "agent-live.json")
	if err := os.MkdirAll(filepath.Dir(manifestFile), 0o755); err != nil {
		t.Fatal(err)
	}
	broker := NewTeamMonitorBroker(10)
	events, unsubscribe := broker.Subscribe(TeamMonitorFilter{TeamID: "team-live", AgentID: "agent-live"})
	defer unsubscribe()
	manifest := &tools.AgentOutput{
		AgentID:            "agent-live",
		TeamID:             "team-live",
		Name:               "Builder",
		Status:             "running",
		CurrentActivity:    "queued",
		ManifestFile:       manifestFile,
		LaneEventPublisher: teamAgentLaneEventPublisher(broker),
	}
	if err := tools.SaveAgentManifest(manifest); err != nil {
		t.Fatal(err)
	}

	updateAgentCurrentActivity(manifest, "using read_file")

	select {
	case event := <-events:
		if event.Type != TeamMonitorEventAgentActivityChanged {
			t.Fatalf("event type = %q, want %q", event.Type, TeamMonitorEventAgentActivityChanged)
		}
		if event.TeamID != "team-live" || event.AgentID != "agent-live" {
			t.Fatalf("event target = team %q agent %q", event.TeamID, event.AgentID)
		}
		if got, _ := event.Payload["activity"].(string); got != "using read_file" {
			t.Fatalf("payload activity = %q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for monitor event")
	}
}

// TestRuntimeBackedAgentRunnerRunsConversationAndWritesResult verifies the behavior covered by
// runtime backed agent runner runs conversation and writes result.
func TestRuntimeBackedAgentRunnerRunsConversationAndWritesResult(t *testing.T) {
	tmp := t.TempDir()
	isolateAgentRunnerConfigHome(t, tmp)

	var requestBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requestBody = string(body)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte(`data: {"choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}` + "\n\n"))
		w.Write([]byte(`data: {"choices":[{"index":0,"delta":{"content":"agent result"},"finish_reason":null}]}` + "\n\n"))
		w.Write([]byte(`data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("OPENAI_API_KEY", "test-key")

	cwd := filepath.Join(tmp, "workspace")
	if err := os.MkdirAll(filepath.Join(cwd, ".tastecode"), 0755); err != nil {
		t.Fatal(err)
	}
	settings := `{"model":"claude-test","defaultProvider":"anthropic","baseURL":"http://127.0.0.1:1"}`
	if err := os.WriteFile(filepath.Join(cwd, ".tastecode", "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatal(err)
	}
	model := "gpt-test"
	baseURL := server.URL
	outputFile := filepath.Join(tmp, "agents", "agent-test.md")
	manifestFile := filepath.Join(tmp, "agents", "agent-test.json")
	job := &tools.AgentJob{
		Manifest: tools.AgentOutput{
			AgentID:      "agent-test",
			BadgerPath:   filepath.Join(tmp, ".tastecode", "badger-agent-test"),
			Model:        &model,
			BaseURL:      &baseURL,
			OutputFile:   outputFile,
			ManifestFile: manifestFile,
		},
		Prompt:       "do the task",
		SystemPrompt: []string{"agent system prompt"},
		AllowedTools: map[string]struct{}{"read_file": {}},
		WorkspaceDir: cwd,
	}

	if err := runRuntimeBackedAgent(tools.NewAgentStore(filepath.Join(tmp, "agents")), job); err != nil {
		t.Fatalf("runRuntimeBackedAgent failed: %v", err)
	}
	if job.Result != "agent result" {
		t.Fatalf("job result = %q; want agent result", job.Result)
	}
	data, err := os.ReadFile(outputFile)
	if err != nil {
		t.Fatalf("read output file: %v", err)
	}
	if !strings.Contains(string(data), "## Result") || !strings.Contains(string(data), "agent result") {
		t.Fatalf("agent output file should include result, got:\n%s", string(data))
	}
	if !strings.Contains(requestBody, "do the task") || !strings.Contains(requestBody, "read_file") {
		t.Fatalf("provider request should contain prompt and restricted tool schema: %s", requestBody)
	}
	if !strings.Contains(requestBody, "agent system prompt") ||
		!strings.Contains(requestBody, "## Context") ||
		!strings.Contains(requestBody, "Workspace context") ||
		!strings.Contains(requestBody, cwd) {
		t.Fatalf("provider request should contain enriched agent workspace system prompt: %s", requestBody)
	}
	if _, err := os.Stat(filepath.Join(tmp, "agents", "agent-test.session.jsonl")); err != nil {
		t.Fatalf("agent session should be persisted: %v", err)
	}
	manifest, err := tools.LoadAgentManifestFile(manifestFile)
	if err != nil {
		t.Fatalf("agent manifest should load: %v", err)
	}
	if manifest.CurrentActivity != "writing result" && manifest.CurrentActivity != "completed" {
		t.Fatalf("agent manifest should expose live activity, got %q", manifest.CurrentActivity)
	}
}

// TestWriteAgentFinalConversationPreviewUsesPersistedAssistantText verifies final team-agent
// snapshots include the assistant response even when no streaming text was captured.
func TestWriteAgentFinalConversationPreviewUsesPersistedAssistantText(t *testing.T) {
	tmp := t.TempDir()
	manifestFile := filepath.Join(tmp, "agents", "agent-summary.json")
	path := filepath.Join(tmp, "agents", "agent-summary.conversation.json")
	job := &tools.AgentJob{
		Manifest: tools.AgentOutput{AgentID: "agent-summary", ManifestFile: manifestFile},
		Prompt:   "inspect the bug",
	}
	agentSession := session.New()
	agentSession.Messages = append(agentSession.Messages,
		types.NewUserText("inspect the bug"),
		types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "The subagent found and fixed the missing response."}}),
	)

	writeAgentFinalConversationPreview(path, job, agentSession, "fallback result should not hide assistant text")

	lines := loadAgentLiveConversationPreview(&job.Manifest)
	if len(lines) != 2 {
		t.Fatalf("conversation lines = %+v, want user and assistant", lines)
	}
	if lines[0].Role != "user" || !strings.Contains(lines[0].Text, "inspect the bug") {
		t.Fatalf("unexpected user line: %+v", lines[0])
	}
	if lines[1].Role != "assistant" || !strings.Contains(lines[1].Text, "found and fixed") {
		t.Fatalf("final preview should expose assistant response, got %+v", lines[1])
	}
}

// TestAgentTurnSummaryAssistantTextPrefersLatestAssistant verifies non-streaming summaries can
// still provide the model's final assistant response to team-agent result snapshots.
func TestAgentTurnSummaryAssistantTextPrefersLatestAssistant(t *testing.T) {
	summary := &types.TurnSummary{AssistantMessages: []types.ConversationMessage{
		types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "first draft"}}),
		types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "final answer"}}),
	}}
	if got := agentTurnSummaryAssistantText(summary); got != "final answer" {
		t.Fatalf("assistant summary text = %q, want final answer", got)
	}
}

// TestAgentRunAttemptsPreferManifestCodexRouteMetadata verifies the behavior covered by agent
// run attempts prefer manifest codex route metadata.
func TestAgentRunAttemptsPreferManifestCodexRouteMetadata(t *testing.T) {
	provider := "codex"
	model := "gpt-5.5"
	openAIAPI := "responses"
	auth := "oauth"
	oauthProvider := "codex"
	cfgProvider := "anthropic"
	cfgAuth := "api_key"
	cfg := &config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{
		DefaultProvider: &cfgProvider,
		Auth:            cfgAuth,
	}}

	attempts := agentRunAttempts(cfg, tools.AgentOutput{
		AgentID:       "agent-codex",
		Provider:      &provider,
		Model:         &model,
		OpenAIAPI:     &openAIAPI,
		Auth:          &auth,
		OAuthProvider: &oauthProvider,
	})
	if len(attempts) == 0 {
		t.Fatal("expected at least one agent run attempt")
	}
	first := attempts[0]
	if first.Provider != "codex" || first.Model != "gpt-5.5" || first.OpenAIAPI != "responses" || first.Auth != "oauth" || first.OAuthProvider != "codex" {
		t.Fatalf("attempt did not preserve manifest codex route: %+v", first)
	}
	attemptCfg := applyAgentRunAttempt(cfg, first)
	client, err := api.NewClient(attemptCfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.BaseURL() != api.CodexBackendBaseURL() {
		t.Fatalf("client should use Codex backend, baseURL=%q provider=%s", client.BaseURL(), client.Provider())
	}
}

// TestAgentRunAttemptsRepairGenericOpenAIProviderFromModelEntry verifies the behavior covered
// by agent run attempts repair generic open ai provider from model entry.
func TestAgentRunAttemptsRepairGenericOpenAIProviderFromModelEntry(t *testing.T) {
	manifestProvider := "openai"
	model := "gpt-5.5"
	modelEntryID := "codex-gpt-5.5"
	enabled := true
	cfgProvider := "codex"
	cfgModel := "gpt-5.5"
	cfgBaseURL := api.CodexBackendBaseURL()
	cfg := &config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{
		DefaultProvider: &cfgProvider,
		Model:           &cfgModel,
		BaseURL:         &cfgBaseURL,
		Providers: map[string]config.ProviderEndpointConfig{
			"codex": {
				Type:          "codex",
				BaseURL:       cfgBaseURL,
				OpenAIAPI:     "responses",
				Auth:          "oauth",
				OAuthProvider: "codex",
				Enabled:       &enabled,
			},
		},
		Models: map[string]config.ModelRegistryEntryConfig{
			"codex-gpt-5.5": {
				Provider: "codex",
				Model:    "gpt-5.5",
				Enabled:  &enabled,
			},
		},
	}}

	attempts := agentRunAttempts(cfg, tools.AgentOutput{
		AgentID:      "agent-old-codex",
		Provider:     &manifestProvider,
		Model:        &model,
		ModelEntryID: &modelEntryID,
	})
	if len(attempts) == 0 {
		t.Fatal("expected at least one agent run attempt")
	}
	first := attempts[0]
	if first.Provider != "codex" || first.OpenAIAPI != "responses" || first.Auth != "oauth" || first.OAuthProvider != "codex" {
		t.Fatalf("attempt did not repair generic OpenAI route from model entry: %+v", first)
	}
}

// TestRuntimeBackedAgentRunnerFallsBackBeforeWorkStarts verifies the behavior covered by
// runtime backed agent runner falls back before work starts.
func TestRuntimeBackedAgentRunnerFallsBackBeforeWorkStarts(t *testing.T) {
	tmp := t.TempDir()
	isolateAgentRunnerConfigHome(t, tmp)
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("OPENAI_API_KEY", "test-key")

	var requestBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requestBody = string(body)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte(`data: {"choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}` + "\n\n"))
		w.Write([]byte(`data: {"choices":[{"index":0,"delta":{"content":"fallback result"},"finish_reason":null}]}` + "\n\n"))
		w.Write([]byte(`data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	cwd := filepath.Join(tmp, "workspace")
	if err := os.MkdirAll(filepath.Join(cwd, ".tastecode"), 0755); err != nil {
		t.Fatal(err)
	}
	settings := `{
		"defaultProvider":"openai",
		"model":"bad-model",
		"baseURL":"http://127.0.0.1:1",
		"providers":{
			"good":{"type":"openai-compatible","baseURL":"` + server.URL + `","enabled":true}
		},
		"models":{
			"good-model":{"provider":"good","model":"gpt-test","capabilities":["tool_call"],"responsibilities":["implement"],"enabled":true}
		},
		"agentModelRouting":{"enabled":true,"responsibilities":{"implement":["good-model"]}}
	}`
	if err := os.WriteFile(filepath.Join(cwd, ".tastecode", "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatal(err)
	}

	model := "bad-model"
	provider := "openai"
	badBaseURL := "http://127.0.0.1:1"
	modelEntryID := "bad-model"
	manifestFile := filepath.Join(tmp, "agents", "agent-fallback.json")
	outputFile := filepath.Join(tmp, "agents", "agent-fallback.md")
	if err := os.MkdirAll(filepath.Dir(manifestFile), 0755); err != nil {
		t.Fatal(err)
	}
	job := &tools.AgentJob{
		Manifest: tools.AgentOutput{
			AgentID:              "agent-fallback",
			BadgerPath:           filepath.Join(tmp, ".tastecode", "badger-agent-fallback"),
			ModelEntryID:         &modelEntryID,
			Model:                &model,
			Provider:             &provider,
			BaseURL:              &badBaseURL,
			RequiredCapabilities: []string{"tool_call"},
			Capabilities:         []string{"tool_call"},
			FallbackChain:        []string{"good-model"},
			OutputFile:           outputFile,
			ManifestFile:         manifestFile,
		},
		Prompt:       "do the task",
		SystemPrompt: []string{"agent system prompt"},
		AllowedTools: map[string]struct{}{"read_file": {}},
		WorkspaceDir: cwd,
	}

	if err := runRuntimeBackedAgent(tools.NewAgentStore(filepath.Join(tmp, "agents")), job); err != nil {
		t.Fatalf("runRuntimeBackedAgent failed: %v", err)
	}
	if job.Result != "fallback result" {
		t.Fatalf("job result = %q; want fallback result", job.Result)
	}
	if !strings.Contains(requestBody, "do the task") {
		t.Fatalf("fallback provider was not called: %s", requestBody)
	}
	data, err := os.ReadFile(manifestFile)
	if err != nil {
		t.Fatalf("fallback manifest should be written: %v", err)
	}
	var manifest tools.AgentOutput
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("manifest should decode: %v\n%s", err, data)
	}
	if len(manifest.FallbackAttempts) != 1 || manifest.FallbackAttempts[0].ModelEntryID != "bad-model" {
		t.Fatalf("expected primary fallback attempt, got %+v", manifest.FallbackAttempts)
	}
}

// TestRuntimeBackedAgentRunnerFindsConfiguredFallbackWhenChainMissing verifies the behavior
// covered by runtime backed agent runner finds configured fallback when chain missing.
func TestRuntimeBackedAgentRunnerFindsConfiguredFallbackWhenChainMissing(t *testing.T) {
	tmp := t.TempDir()
	isolateAgentRunnerConfigHome(t, tmp)
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("OPENAI_API_KEY", "test-key")

	var requestBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requestBody = string(body)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte(`data: {"choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}` + "\n\n"))
		w.Write([]byte(`data: {"choices":[{"index":0,"delta":{"content":"implicit fallback result"},"finish_reason":null}]}` + "\n\n"))
		w.Write([]byte(`data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	cwd := filepath.Join(tmp, "workspace")
	if err := os.MkdirAll(filepath.Join(cwd, ".tastecode"), 0755); err != nil {
		t.Fatal(err)
	}
	settings := `{
		"defaultProvider":"openai",
		"model":"bad-model",
		"baseURL":"http://127.0.0.1:1",
		"providers":{
			"good":{"type":"openai-compatible","baseURL":"` + server.URL + `","enabled":true}
		},
		"models":{
			"good-model":{"provider":"good","model":"gpt-test","capabilities":["tool_call"],"responsibilities":["implement"],"enabled":true}
		},
		"agentModelRouting":{"enabled":true,"maxFallbacks":2}
	}`
	if err := os.WriteFile(filepath.Join(cwd, ".tastecode", "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatal(err)
	}

	model := "bad-model"
	provider := "openai"
	badBaseURL := "http://127.0.0.1:1"
	selectedBy := "model_router"
	responsibility := "implement"
	manifestFile := filepath.Join(tmp, "agents", "agent-implicit-fallback.json")
	outputFile := filepath.Join(tmp, "agents", "agent-implicit-fallback.md")
	if err := os.MkdirAll(filepath.Dir(manifestFile), 0755); err != nil {
		t.Fatal(err)
	}
	job := &tools.AgentJob{
		Manifest: tools.AgentOutput{
			AgentID:              "agent-implicit-fallback",
			BadgerPath:           filepath.Join(tmp, ".tastecode", "badger-agent-implicit-fallback"),
			Model:                &model,
			Provider:             &provider,
			BaseURL:              &badBaseURL,
			SelectedBy:           &selectedBy,
			Responsibility:       &responsibility,
			RequiredCapabilities: []string{"tool_call"},
			Capabilities:         []string{"tool_call"},
			OutputFile:           outputFile,
			ManifestFile:         manifestFile,
		},
		Prompt:       "do the task",
		SystemPrompt: []string{"agent system prompt"},
		AllowedTools: map[string]struct{}{"read_file": {}},
		WorkspaceDir: cwd,
	}

	if err := runRuntimeBackedAgent(tools.NewAgentStore(filepath.Join(tmp, "agents")), job); err != nil {
		t.Fatalf("runRuntimeBackedAgent failed: %v", err)
	}
	if job.Result != "implicit fallback result" {
		t.Fatalf("job result = %q; want implicit fallback result", job.Result)
	}
	if !strings.Contains(requestBody, "do the task") {
		t.Fatalf("fallback provider was not called: %s", requestBody)
	}
	data, err := os.ReadFile(manifestFile)
	if err != nil {
		t.Fatalf("fallback manifest should be written: %v", err)
	}
	var manifest tools.AgentOutput
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("manifest should decode: %v\n%s", err, data)
	}
	if len(manifest.FallbackAttempts) != 1 || manifest.FallbackAttempts[0].Model != "bad-model" {
		t.Fatalf("expected primary fallback attempt, got %+v", manifest.FallbackAttempts)
	}
}

// TestRuntimeBackedAgentRunnerAsksForModelConfirmationWhenFallbacksExhausted verifies the
// behavior covered by runtime backed agent runner asks for model confirmation when fallbacks
// exhausted.
func TestRuntimeBackedAgentRunnerAsksForModelConfirmationWhenFallbacksExhausted(t *testing.T) {
	tmp := t.TempDir()
	isolateAgentRunnerConfigHome(t, tmp)
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("OPENAI_API_KEY", "test-key")

	cwd := filepath.Join(tmp, "workspace")
	if err := os.MkdirAll(filepath.Join(cwd, ".tastecode"), 0755); err != nil {
		t.Fatal(err)
	}
	settings := `{
		"defaultProvider":"openai",
		"model":"bad-model",
		"baseURL":"http://127.0.0.1:1",
		"providers":{
			"manual":{"type":"openai-compatible","baseURL":"http://127.0.0.1:2","enabled":true}
		},
		"models":{
			"manual-model":{"provider":"manual","model":"gpt-manual","capabilities":["tool_call"],"responsibilities":["implement"],"enabled":true}
		},
		"agentModelRouting":{"enabled":true,"fallbackPolicy":"none"}
	}`
	if err := os.WriteFile(filepath.Join(cwd, ".tastecode", "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatal(err)
	}

	model := "bad-model"
	provider := "openai"
	badBaseURL := "http://127.0.0.1:1"
	selectedBy := "model_router"
	manifestFile := filepath.Join(tmp, "agents", "agent-switch.json")
	outputFile := filepath.Join(tmp, "agents", "agent-switch.md")
	if err := os.MkdirAll(filepath.Dir(manifestFile), 0755); err != nil {
		t.Fatal(err)
	}
	job := &tools.AgentJob{
		Manifest: tools.AgentOutput{
			AgentID:              "agent-switch",
			BadgerPath:           filepath.Join(tmp, ".tastecode", "badger-agent-switch"),
			Model:                &model,
			Provider:             &provider,
			BaseURL:              &badBaseURL,
			SelectedBy:           &selectedBy,
			RequiredCapabilities: []string{"tool_call"},
			Capabilities:         []string{"tool_call"},
			OutputFile:           outputFile,
			ManifestFile:         manifestFile,
		},
		Prompt:       "do the task",
		SystemPrompt: []string{"agent system prompt"},
		AllowedTools: map[string]struct{}{"read_file": {}},
		WorkspaceDir: cwd,
	}

	err := runRuntimeBackedAgent(tools.NewAgentStore(filepath.Join(tmp, "agents")), job)
	if err == nil {
		t.Fatal("expected failed primary provider")
	}
	if !strings.Contains(err.Error(), "Ask the user to confirm switching this agent") ||
		!strings.Contains(err.Error(), "manual-model (openai/gpt-manual)") {
		t.Fatalf("expected switch confirmation guidance, got: %v", err)
	}
}

// TestRuntimeBackedAgentRunnerRecordsDoctorIssueOnFailure verifies the behavior covered by
// runtime backed agent runner records doctor issue on failure.
func TestRuntimeBackedAgentRunnerRecordsDoctorIssueOnFailure(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	t.Setenv("HOME", home)
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("OPENAI_API_KEY", "test-key")

	cwd := filepath.Join(tmp, "workspace")
	if err := os.MkdirAll(filepath.Join(cwd, ".tastecode"), 0755); err != nil {
		t.Fatal(err)
	}
	settings := `{"defaultProvider":"openai","model":"gpt-test","baseURL":"http://127.0.0.1:1"}`
	if err := os.WriteFile(filepath.Join(cwd, ".tastecode", "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatal(err)
	}

	model := "gpt-test"
	provider := "openai"
	baseURL := "http://127.0.0.1:1"
	manifestFile := filepath.Join(tmp, "agents", "agent-doctor.json")
	outputFile := filepath.Join(tmp, "agents", "agent-doctor.md")
	if err := os.MkdirAll(filepath.Dir(manifestFile), 0755); err != nil {
		t.Fatal(err)
	}
	job := &tools.AgentJob{
		Manifest: tools.AgentOutput{
			AgentID:      "agent-doctor",
			BadgerPath:   filepath.Join(tmp, ".tastecode", "badger-agent-doctor"),
			Name:         "Doctor agent",
			Description:  "reproduce provider failure",
			Model:        &model,
			Provider:     &provider,
			BaseURL:      &baseURL,
			OutputFile:   outputFile,
			ManifestFile: manifestFile,
		},
		Prompt:       "do the task",
		SystemPrompt: []string{"agent system prompt"},
		AllowedTools: map[string]struct{}{"read_file": {}},
		WorkspaceDir: cwd,
	}

	err := runRuntimeBackedAgent(tools.NewAgentStore(filepath.Join(tmp, "agents")), job)
	if err == nil {
		t.Fatal("expected provider failure")
	}

	summary := readToolDiagnosticsSummaryForTest(t, home, "agent-doctor")
	if summary.SessionID != "agent-doctor" || summary.WorkspaceRoot != cwd {
		t.Fatalf("unexpected doctor summary target: %#v", summary)
	}
	if summary.TotalEvents != 1 || summary.IssueCount != 1 || len(summary.Issues) != 1 {
		t.Fatalf("unexpected doctor summary: %#v", summary)
	}
	issue := summary.Issues[0]
	if issue.ToolName != "agent" || issue.CanonicalToolName != "agent" {
		t.Fatalf("doctor issue should be recorded as an agent failure: %#v", issue)
	}
	if !strings.Contains(issue.LatestError, "connect") && !strings.Contains(issue.LatestError, "Incorrect API key") && !strings.Contains(issue.LatestError, "invalid_api_key") {
		t.Fatalf("doctor issue should include provider connection/auth error: %#v", issue)
	}
	if !strings.Contains(issue.LatestInput, `"agent_id":"agent-doctor"`) ||
		!strings.Contains(issue.LatestInput, `"status":"failed"`) {
		t.Fatalf("doctor issue should include compact agent metadata: %#v", issue)
	}

	events := readToolDiagnosticEventsForTest(t, home, "agent-doctor")
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1: %#v", len(events), events)
	}
	if events[0].Source != agentDoctorDiagnosticsSource || events[0].ToolUseID != "agent-doctor" {
		t.Fatalf("unexpected raw doctor event: %#v", events[0])
	}
}

// TestAgentRunTrackerBlocksFallbackAfterMutatingTool verifies the behavior covered by agent
// run tracker blocks fallback after mutating tool.
func TestAgentRunTrackerBlocksFallbackAfterMutatingTool(t *testing.T) {
	tracker := &agentRunTracker{}
	if !tracker.canFallback() {
		t.Fatal("fresh tracker should allow fallback")
	}
	tracker.markTool("read_file")
	if !tracker.canFallback() {
		t.Fatal("read-only tool should not block fallback")
	}
	tracker.markTool("write_file")
	if tracker.canFallback() {
		t.Fatal("mutating tool should block fallback")
	}
}

// TestRuntimeBackedAgentRunnerUsesDefaultUnlimitedIterations verifies the behavior covered by
// runtime backed agent runner uses default unlimited iterations.
func TestRuntimeBackedAgentRunnerUsesDefaultUnlimitedIterations(t *testing.T) {
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve current test file")
	}
	runnerPath := filepath.Join(filepath.Dir(currentFile), "agent_runner.go")
	data, err := os.ReadFile(runnerPath)
	if err != nil {
		t.Fatalf("read agent_runner.go: %v", err)
	}
	source := string(data)
	if strings.Contains(source, "WithMaxIterations(8)") {
		t.Fatal("runtime-backed subagents must not be capped at eight assistant/tool iterations")
	}
	if strings.Contains(source, "WithMaxIterations(") {
		t.Fatalf("runtime-backed subagents should inherit ConversationRuntime's default unlimited iteration budget; found explicit override in agent_runner.go")
	}
}

// TestAgentActivityPreviewTextProvidesAssistantPlaceholder verifies the live
// conversation can show assistant progress before provider text arrives.
func TestAgentActivityPreviewTextProvidesAssistantPlaceholder(t *testing.T) {
	if got := agentActivityPreviewText(""); got != "Starting runtime agent…" {
		t.Fatalf("empty activity preview = %q", got)
	}
	if got := agentActivityPreviewText("requesting model"); got != "Agent is requesting model…" {
		t.Fatalf("activity preview = %q", got)
	}
}

// TestWriteAgentLiveConversationPreviewKeepsPlaceholder verifies the placeholder
// assistant line is persisted instead of dropping the preview back to user-only.
func TestWriteAgentLiveConversationPreviewKeepsPlaceholder(t *testing.T) {
	tmp := t.TempDir()
	manifestFile := filepath.Join(tmp, "agents", "agent-placeholder.json")
	path := filepath.Join(tmp, "agents", "agent-placeholder.conversation.json")
	job := &tools.AgentJob{
		Manifest: tools.AgentOutput{AgentID: "agent-placeholder", ManifestFile: manifestFile},
		Prompt:   "do work",
	}
	writeAgentLiveConversationPreview(path, []teamAgentConversationLine{
		{Role: "user", Text: compactAgentConversationText(job.Prompt)},
		{Role: "assistant", Text: agentActivityPreviewText("starting runtime")},
	})
	lines := loadAgentLiveConversationPreview(&job.Manifest)
	if len(lines) != 2 {
		t.Fatalf("conversation lines = %+v, want user and assistant placeholder", lines)
	}
	if lines[1].Role != "assistant" || !strings.Contains(lines[1].Text, "starting runtime") {
		t.Fatalf("assistant placeholder missing, got %+v", lines[1])
	}
}

func TestApplyAgentBadgerPersistencePathOnlyOverridesBadgerBackend(t *testing.T) {
	workspace := t.TempDir()
	manifest := tools.AgentOutput{
		WorkspaceDir: workspace,
		BadgerPath:   filepath.Join(".tastecode", "agents", "lane", "badger-kv"),
	}
	cfg := &config.RuntimeConfig{}
	cfg.FeatureConfig.SessionPersistence.Backend = "badger"
	cfg.FeatureConfig.SessionPersistence.BadgerPath = filepath.Join(workspace, ".tastecode", "shared-badger")

	applyAgentBadgerPersistencePath(cfg, manifest)

	want := filepath.Join(workspace, ".tastecode", "agents", "lane", "badger-kv")
	if cfg.FeatureConfig.SessionPersistence.BadgerPath != want {
		t.Fatalf("badger path = %q, want %q", cfg.FeatureConfig.SessionPersistence.BadgerPath, want)
	}

	cfg.FeatureConfig.SessionPersistence.Backend = "jsonl"
	cfg.FeatureConfig.SessionPersistence.BadgerPath = "unchanged"
	applyAgentBadgerPersistencePath(cfg, manifest)
	if cfg.FeatureConfig.SessionPersistence.BadgerPath != "unchanged" {
		t.Fatalf("non-badger backend should not be overridden, got %q", cfg.FeatureConfig.SessionPersistence.BadgerPath)
	}
}

func TestAgentSessionRepositoryOptionUsesConfiguredBadgerPath(t *testing.T) {
	workspace := t.TempDir()
	badgerPath := filepath.Join(workspace, ".tastecode", "agents", "lane", "badger-kv")
	cfg := &config.RuntimeConfig{}
	cfg.FeatureConfig.SessionPersistence.Backend = "badger"
	cfg.FeatureConfig.SessionPersistence.BadgerPath = badgerPath
	sess := session.New()
	sess.WithWorkspaceRoot(workspace)

	opt, closer, err := agentSessionRepositoryOption(context.Background(), cfg, workspace, sess)
	if err != nil {
		t.Fatalf("agentSessionRepositoryOption error: %v", err)
	}
	if opt == nil {
		t.Fatalf("expected repository option for badger backend")
	}
	if closer == nil {
		t.Fatalf("expected closer for badger repository")
	}
	defer closer()

	if _, err := os.Stat(badgerPath); err != nil {
		t.Fatalf("expected badger repository at %s: %v", badgerPath, err)
	}
}

// TestAgentRunAttemptsSkipsFallbacksMissingRequiredCapabilities verifies explicit fallback
// chains do not retry models that cannot run agent tools.
func TestAgentRunAttemptsSkipsFallbacksMissingRequiredCapabilities(t *testing.T) {
	cfg := &config.RuntimeConfig{}
	cfg.FeatureConfig.Providers = map[string]config.ProviderEndpointConfig{
		"local": {Type: "openai", BaseURL: "http://localhost:1234/v1", Local: true, Enabled: boolPtr(true)},
	}
	cfg.FeatureConfig.Models = map[string]config.ModelRegistryEntryConfig{
		"local-no-tools": {Provider: "local", Model: "local", Enabled: boolPtr(true), Capabilities: []string{"text_input", "text_output"}},
		"local-tools":    {Provider: "local", Model: "local-tools", Enabled: boolPtr(true), Capabilities: []string{"text_input", "text_output", "tool_call"}},
	}
	cfg.FeatureConfig.AgentModelRouting = config.AgentModelRoutingConfig{Enabled: true, DefaultProfile: "local-no-tools"}
	modelID := "local-no-tools"
	provider := "openai"
	model := "local"
	baseURL := "http://localhost:1234/v1"
	manifest := tools.AgentOutput{
		ModelEntryID:         &modelID,
		Provider:             &provider,
		Model:                &model,
		BaseURL:              &baseURL,
		RequiredCapabilities: []string{"text_input", "text_output", "tool_call"},
		FallbackChain:        []string{"local-no-tools", "local-tools"},
	}
	attempts := agentRunAttempts(cfg, manifest)
	if len(attempts) != 2 {
		t.Fatalf("attempt count = %d, want primary plus one supported fallback: %#v", len(attempts), attempts)
	}
	if attempts[1].ModelEntryID != "local-tools" {
		t.Fatalf("fallback = %q, want local-tools; attempts=%#v", attempts[1].ModelEntryID, attempts)
	}
}

func TestAgentSystemPromptForVLLMAddsDirectShellSearchGuidance(t *testing.T) {
	provider := "vllm-goai"
	model := "local-model"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	prompt := agentSystemPromptForClient([]string{"agent system prompt"}, client, []string{"bash", "read_file", "grep_search"})
	if !strings.Contains(prompt, "agent system prompt") {
		t.Fatalf("base system prompt missing: %q", prompt)
	}
	if !strings.Contains(prompt, "vLLM agent search guidance") || !strings.Contains(prompt, "use the bash tool for codebase search") {
		t.Fatalf("vLLM shell search guidance missing: %q", prompt)
	}
}

func TestAgentSystemPromptForVLLMSkipsGuidanceWithoutBash(t *testing.T) {
	provider := "vllm-goai"
	model := "local-model"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	prompt := agentSystemPromptForClient([]string{"agent system prompt"}, client, []string{"read_file", "grep_search"})
	if strings.Contains(prompt, "vLLM agent search guidance") {
		t.Fatalf("guidance should not be added when bash is unavailable: %q", prompt)
	}
}
