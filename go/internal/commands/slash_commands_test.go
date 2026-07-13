// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package commands

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/lsp"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	"github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	"github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	toolspkg "github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestCommandRegistryStatusUsesActiveSession verifies the behavior covered by command registry
// status uses active session.
func TestCommandRegistryStatusUsesActiveSession(t *testing.T) {
	sess := session.New()
	if err := sess.PushUserText("hello"); err != nil {
		t.Fatalf("push user text: %v", err)
	}
	reg := NewCommandRegistry(&CommandContext{
		PermissionMode: runtime.PermissionWorkspaceWrite,
		ModelName:      "test-model",
		ProviderName:   "openai",
		ActiveSession: func() *session.Session {
			return sess
		},
		SessionPath: func() string {
			return "/tmp/session.jsonl"
		},
	})

	out, err := reg.Execute("/status")
	if err != nil {
		t.Fatalf("execute status: %v", err)
	}
	for _, want := range []string{sess.SessionID, "Messages: 1", "Model: test-model", "Provider: openai", "Autosave: /tmp/session.jsonl"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status output missing %q:\n%s", want, out)
		}
	}
}

// TestCommandRegistryEconomySetsTurnEconomyMode verifies /economy updates live config.
func TestCommandRegistryEconomySetsTurnEconomyMode(t *testing.T) {
	cfg := &config.RuntimeFeatureConfig{}
	var setMode string
	reg := NewCommandRegistry(&CommandContext{
		Config: cfg,
		SetTurnEconomyMode: func(mode string) error {
			setMode = mode
			return nil
		},
	})
	out, err := reg.Execute("/economy status")
	if err != nil {
		t.Fatalf("/economy status: %v", err)
	}
	if !strings.Contains(out, "Turn economy mode: off") {
		t.Fatalf("default economy status = %q, want off", out)
	}

	out, err = reg.Execute("/economy aggressive")
	if err != nil {
		t.Fatalf("/economy aggressive: %v", err)
	}
	if !strings.Contains(out, "Turn economy mode set to: aggressive") {
		t.Fatalf("unexpected /economy output: %s", out)
	}
	if cfg.Performance.TurnEconomy.Mode != "aggressive" || setMode != "aggressive" {
		t.Fatalf("mode not updated: cfg=%q setter=%q", cfg.Performance.TurnEconomy.Mode, setMode)
	}

	out, err = reg.Execute("/turn-economy nope")
	if err != nil {
		t.Fatalf("/turn-economy invalid: %v", err)
	}
	if !strings.Contains(out, "Invalid turn economy mode") {
		t.Fatalf("invalid mode output = %q", out)
	}
}

// TestCommandRegistryContextUsesProviderProjectedTokens verifies /context reports the
// provider-facing projected estimate, not the full stored transcript.
func TestCommandRegistryContextUsesProviderProjectedTokens(t *testing.T) {
	model := "custom-openai-model"
	provider := config.ProviderOpenAI.String()
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			Models: map[string]config.ModelRegistryEntryConfig{
				model: {
					Model:                model,
					Provider:             provider,
					ContextWindow:        20_000,
					CompactContextWindow: 10_000,
				},
			},
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	sess := session.New()
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("inspect the diff"),
		types.NewToolResult("toolu_big", "bash", strings.Repeat("diff line\n", 20_000), false),
	}
	rt := runtime.New(sess, client)
	full := rt.EstimatedTokens()
	projected := rt.ProviderContextEstimatedTokens()
	if projected >= full {
		t.Fatalf("projected tokens = %d, want below full %d", projected, full)
	}

	reg := NewCommandRegistry(&CommandContext{
		Config:              &cfg.FeatureConfig,
		ContextWindowTokens: client.EffectiveContextWindow(),
		ActiveRuntime: func() *runtime.ConversationRuntime {
			return rt
		},
	})
	out, err := reg.Execute("/context")
	if err != nil {
		t.Fatalf("execute /context: %v", err)
	}
	if !strings.Contains(out, fmt.Sprintf("Used: %d / 10000", projected)) {
		t.Fatalf("/context output should use projected tokens %d:\n%s", projected, out)
	}
	if strings.Contains(out, fmt.Sprintf("Used: %d /", full)) {
		t.Fatalf("/context output leaked full transcript estimate %d:\n%s", full, out)
	}
}

// TestCommandRegistryTeamHelpIsRegistered verifies the behavior covered by command registry
// team help is registered.
func TestCommandRegistryTeamHelpIsRegistered(t *testing.T) {
	reg := NewCommandRegistry(&CommandContext{})
	out, err := reg.Execute("/team help")
	if err != nil {
		t.Fatalf("execute team help: %v", err)
	}
	if !strings.Contains(out, "Usage: /team") || !strings.Contains(out, "status <team-id>") {
		t.Fatalf("unexpected team help output: %s", out)
	}
}

// TestAutoByTastePayloadFromText verifies the behavior covered by AutoByTaste payload from text.
func TestAutoByTastePayloadFromText(t *testing.T) {
	payload, err := AutoByTastePayloadFromText(`run systematic-debugging "login fails"`)
	if err != nil {
		t.Fatalf("AutoByTastePayloadFromText returned error: %v", err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal([]byte(payload), &decoded); err != nil {
		t.Fatalf("payload is not JSON: %v", err)
	}
	if decoded["action"] != "run" || decoded["name"] != "systematic-debugging" || decoded["args"] != "login fails" {
		t.Fatalf("payload = %#v, want run systematic-debugging with args", decoded)
	}
}

// TestCommandRegistrySkillsManageProjectSkills verifies the behavior covered by command
// registry skills manage project skills.
func TestCommandRegistrySkillsManageProjectSkills(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("HOME", filepath.Join(workspace, "home"))
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(workspace, "config"))
	t.Setenv("CODEX_HOME", filepath.Join(workspace, "codex"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(workspace, "claude-config"))
	skillPath := filepath.Join(workspace, ".claude", "skills", "reviewer", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skillPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skillPath, []byte("---\nname: Reviewer\ndescription: Reviews code\n---\n\nReview instructions.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".claude", "skills", "README.md"), []byte("not a skill"), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := NewCommandRegistry(&CommandContext{CWD: workspace})
	list, err := reg.Execute("/skills")
	if err != nil {
		t.Fatalf("execute /skills: %v", err)
	}
	if !strings.Contains(list, "Reviewer") || strings.Contains(list, "README.md") {
		t.Fatalf("/skills should list valid skill directories only:\n%s", list)
	}

	show, err := reg.Execute("/skills show reviewer")
	if err != nil {
		t.Fatalf("execute /skills show: %v", err)
	}
	if !strings.Contains(show, "Skill") || !strings.Contains(show, "Reviews code") || !strings.Contains(show, skillPath) {
		t.Fatalf("/skills show output missing metadata:\n%s", show)
	}

	load, err := reg.Execute("/skill load Reviewer extra context")
	if err != nil {
		t.Fatalf("execute /skill load: %v", err)
	}
	if !strings.Contains(load, "Skill loaded") || !strings.Contains(load, "Review instructions.") || !strings.Contains(load, "extra context") {
		t.Fatalf("/skill load output missing prompt:\n%s", load)
	}
}

// TestCommandRegistryModelsStatusAndRoute verifies the behavior covered by command registry
// models status and route.
func TestCommandRegistryModelsStatusAndRoute(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(workspace, "config-home")
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	defaultProvider := "openai"
	defaultModel := "gpt-4o"
	defaultBaseURL := "https://api.openai.com/v1"
	enabled := true
	settings := map[string]interface{}{
		"defaultProvider": defaultProvider,
		"model":           defaultModel,
		"baseURL":         defaultBaseURL,
		"providers": map[string]interface{}{
			"local-lmstudio": map[string]interface{}{
				"type":      "openai-compatible",
				"baseURL":   "http://127.0.0.1:1234/v1",
				"openAIAPI": "responses",
				"enabled":   true,
				"local":     true,
			},
		},
		"models": map[string]interface{}{
			"local-qwopus": map[string]interface{}{
				"provider":         "local-lmstudio",
				"model":            "qwopus3.6-27b-v1-preview",
				"capabilities":     []string{"tool_call", "reasoning"},
				"responsibilities": []string{"implement"},
				"enabled":          true,
			},
		},
		"agentModelRouting": map[string]interface{}{
			"enabled": true,
			"responsibilities": map[string]interface{}{
				"implement": []string{"local-qwopus"},
			},
		},
	}
	settingsBytes, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		t.Fatalf("marshal settings: %v", err)
	}
	settingsPath := filepath.Join(workspace, ".tastecode", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		t.Fatalf("create settings dir: %v", err)
	}
	if err := os.WriteFile(settingsPath, settingsBytes, 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	reg := NewCommandRegistry(&CommandContext{
		CWD: workspace,
		Config: &config.RuntimeFeatureConfig{
			DefaultProvider: &defaultProvider,
			Model:           &defaultModel,
			BaseURL:         &defaultBaseURL,
			Providers: map[string]config.ProviderEndpointConfig{
				"local-lmstudio": {Type: "openai-compatible", BaseURL: "http://127.0.0.1:1234/v1", OpenAIAPI: "responses", Enabled: &enabled, Local: true},
			},
			Models: map[string]config.ModelRegistryEntryConfig{
				"local-qwopus": {Provider: "local-lmstudio", Model: "qwopus3.6-27b-v1-preview", Capabilities: []string{"tool_call", "reasoning"}, Responsibilities: []string{"implement"}, Enabled: &enabled},
			},
			AgentModelRouting: config.AgentModelRoutingConfig{Enabled: true, Responsibilities: map[string][]string{"implement": {"local-qwopus"}}},
		},
	})
	status, err := reg.Execute("/models")
	if err != nil {
		t.Fatalf("execute /models: %v", err)
	}
	for _, want := range []string{"Model routing", "local-lmstudio", "local-qwopus"} {
		if !strings.Contains(status, want) {
			t.Fatalf("/models output missing %q:\n%s", want, status)
		}
	}
	route, err := reg.Execute(`/models route implement "fix provider streaming"`)
	if err != nil {
		t.Fatalf("execute /models route: %v", err)
	}
	for _, want := range []string{"Model route preview", "implement", "local-qwopus", "qwopus3.6-27b-v1-preview"} {
		if !strings.Contains(route, want) {
			t.Fatalf("/models route output missing %q:\n%s", want, route)
		}
	}
	help, err := reg.Execute("/models help")
	if err != nil {
		t.Fatalf("execute /models help: %v", err)
	}
	for _, want := range []string{"Usage: /models", "docs/multi-provider-agent-routing-plan.md", "docs/multi-provider-agent-routing-migration.md"} {
		if !strings.Contains(help, want) {
			t.Fatalf("/models help output missing %q:\n%s", want, help)
		}
	}
}

// TestCommandRegistryProviderListAndSwitch verifies the behavior covered by command registry
// provider list and switch.
func TestCommandRegistryProviderListAndSwitch(t *testing.T) {
	cfg := &config.RuntimeFeatureConfig{}
	var captured ProviderSwitchRequest
	reg := NewCommandRegistry(&CommandContext{
		Config: cfg,
		ListProviders: func() []ProviderChoice {
			return []ProviderChoice{
				{ID: "local", Label: "local", Provider: "openai-compatible", Model: "qwopus3.6-27b-v1-preview", BaseURL: "http://127.0.0.1:1234/v1", Auth: "none", Available: true, Active: true},
				{ID: "codex", Label: "codex", Provider: "openai", Model: "gpt-5.5", BaseURL: "https://api.openai.com/v1", Auth: "oauth", Available: true},
			}
		},
		SwitchProvider: func(req ProviderSwitchRequest) (ProviderSwitchResult, error) {
			captured = req
			return ProviderSwitchResult{
				ID:       "codex",
				Label:    "codex",
				Provider: "codex",
				Model:    "gpt-5.5",
				BaseURL:  "https://api.openai.com/v1",
				Auth:     "oauth",
			}, nil
		},
	})

	list, err := reg.Execute("/provider list")
	if err != nil {
		t.Fatalf("execute /provider list: %v", err)
	}
	for _, want := range []string{"Providers", "* local", "codex", "Usage: /provider use"} {
		if !strings.Contains(list, want) {
			t.Fatalf("provider list missing %q:\n%s", want, list)
		}
	}

	out, err := reg.Execute("/provider use codex gpt-5.5 --base-url https://api.openai.com/v1")
	if err != nil {
		t.Fatalf("execute /provider use: %v", err)
	}
	if captured.ID != "codex" || captured.Model != "gpt-5.5" || captured.BaseURL != "https://api.openai.com/v1" {
		t.Fatalf("captured provider request = %#v", captured)
	}
	for _, want := range []string{"Provider switched", "Profile", "codex", "Model", "gpt-5.5", "Auth", "oauth"} {
		if !strings.Contains(out, want) {
			t.Fatalf("provider switch output missing %q:\n%s", want, out)
		}
	}
	if cfg.Model == nil || *cfg.Model != "gpt-5.5" {
		t.Fatalf("config model not updated: %#v", cfg.Model)
	}
	if cfg.DefaultProvider == nil || *cfg.DefaultProvider != "codex" {
		t.Fatalf("config provider not updated: %#v", cfg.DefaultProvider)
	}
}

// TestRenderTeamListAndDetail verifies the behavior covered by render team list and detail.
func TestRenderTeamListAndDetail(t *testing.T) {
	list := renderTeamList(`{"count":1,"teams":[{"team_id":"team_1","name":"ship","status":"running","task_count":2,"agent_count":2}]}`)
	for _, want := range []string{"Teams (1):", "team_1", "running", "tasks:2", "agents:2", "ship"} {
		if !strings.Contains(list, want) {
			t.Fatalf("team list missing %q:\n%s", want, list)
		}
	}
	detail := renderTeamDetail("Team", `{"team_id":"team_1","name":"ship","status":"completed","task_count":2,"agent_count":2,"summary":{"running":0,"completed":2,"failed":0,"unknown":0}}`)
	for _, want := range []string{"Team:", "ID:", "team_1", "Status:", "completed", "Summary:", "completed:2"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("team detail missing %q:\n%s", want, detail)
		}
	}

	routeDetail := renderTeamDetail("Team", `{
		"team_id":"team_1",
		"name":"ship",
		"status":"running",
		"task_count":1,
		"agent_count":1,
		"summary":{"running":1,"completed":0,"failed":0,"unknown":0},
		"agents":[{
			"agent_id":"agent_1",
			"name":"implementer",
			"status":"running",
			"responsibility":"implement",
			"privacy":"local_only",
			"model_entry_id":"local-qwopus",
			"model":"qwopus3.6-27b-v1-preview",
			"provider":"openai",
			"base_url":"http://127.0.0.1:1234/v1",
			"selected_by":"model_router",
			"fallback_chain":["planner-opus"]
		}]
	}`)
	for _, want := range []string{"role=implement", "privacy=local_only", "entry=local-qwopus", "model=qwopus3.6-27b-v1-preview", "provider=openai", "selected=model_router", "fallback: planner-opus"} {
		if !strings.Contains(routeDetail, want) {
			t.Fatalf("team route detail missing %q:\n%s", want, routeDetail)
		}
	}
}

// TestCommandRegistryClearRewindAndSaveActiveSession verifies the behavior covered by command
// registry clear rewind and save active session.
func TestCommandRegistryClearRewindAndSaveActiveSession(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "session.jsonl")
	sess := session.New()
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("one"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("two")}),
		types.NewUserText("three"),
	}
	saveCount := 0
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
		SaveSession: func() error {
			saveCount++
			return sess.SaveToPath(path)
		},
	})

	out, err := reg.Execute("/rewind 2")
	if err != nil {
		t.Fatalf("execute rewind: %v", err)
	}
	if !strings.Contains(out, "removed 1 messages") {
		t.Fatalf("unexpected rewind output: %s", out)
	}
	if len(sess.Messages) != 2 {
		t.Fatalf("messages after rewind = %d, want 2", len(sess.Messages))
	}

	out, err = reg.Execute("/clear --confirm")
	if err != nil {
		t.Fatalf("execute clear: %v", err)
	}
	if !strings.Contains(out, "Session cleared") {
		t.Fatalf("unexpected clear output: %s", out)
	}
	if len(sess.Messages) != 0 {
		t.Fatalf("messages after clear = %d, want 0", len(sess.Messages))
	}
	if saveCount != 2 {
		t.Fatalf("save count = %d, want 2", saveCount)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("session was not persisted: %v", err)
	}
}

// TestCommandRegistryRewindRelativeForms verifies the behavior covered by command registry
// rewind relative forms.
func TestCommandRegistryRewindRelativeForms(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "session.jsonl")
	sess := session.New()
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("one"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("two")}),
		types.NewUserText("three"),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("call-1", "bash", `{"command":"pwd"}`)}),
		types.NewToolResult("call-1", "bash", "/tmp\n", false),
	}
	saveCount := 0
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
		SaveSession: func() error {
			saveCount++
			return sess.SaveToPath(path)
		},
	})

	out, err := reg.Execute("/rewind --steps 2")
	if err != nil {
		t.Fatalf("execute rewind --steps: %v", err)
	}
	if !strings.Contains(out, "steps=2") || !strings.Contains(out, "removed 2 messages") {
		t.Fatalf("unexpected relative rewind output: %s", out)
	}
	if len(sess.Messages) != 3 {
		t.Fatalf("messages after relative rewind = %d, want 3", len(sess.Messages))
	}

	out, err = reg.Execute("/rewind last-turn")
	if err != nil {
		t.Fatalf("execute rewind last-turn: %v", err)
	}
	if !strings.Contains(out, "last-turn") || !strings.Contains(out, "removed 1 messages") {
		t.Fatalf("unexpected last-turn rewind output: %s", out)
	}
	if len(sess.Messages) != 2 {
		t.Fatalf("messages after last-turn rewind = %d, want 2", len(sess.Messages))
	}
	if saveCount != 2 {
		t.Fatalf("save count = %d, want 2", saveCount)
	}
}

// TestCommandRegistryUndoAndRetryTrimAssistantResponse verifies the behavior covered by
// command registry undo and retry trim assistant response.
func TestCommandRegistryUndoAndRetryTrimAssistantResponse(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "session.jsonl")
	sess := session.New()
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("first"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("first response")}),
		types.NewUserText("run pwd"),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("call-1", "bash", `{"command":"pwd"}`)}),
		types.NewToolResult("call-1", "bash", "/tmp\n", false),
	}
	saveCount := 0
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
		SaveSession: func() error {
			saveCount++
			return sess.SaveToPath(path)
		},
	})

	out, err := reg.Execute("/undo")
	if err != nil {
		t.Fatalf("execute undo: %v", err)
	}
	if !strings.Contains(out, "Undid last assistant response") || !strings.Contains(out, "filesystem changes") {
		t.Fatalf("unexpected undo output: %s", out)
	}
	if len(sess.Messages) != 3 || sess.Messages[2].TextContent() != "run pwd" {
		t.Fatalf("undo should leave last user prompt for retry: %#v", sess.Messages)
	}

	sess.Messages = append(sess.Messages,
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("failed")}),
	)
	out, err = reg.Execute("/retry")
	if err != nil {
		t.Fatalf("execute retry: %v", err)
	}
	if !strings.Contains(out, "Prepared retry") || !strings.Contains(out, "Last user prompt: run pwd") {
		t.Fatalf("unexpected retry output: %s", out)
	}
	if len(sess.Messages) != 3 || sess.Messages[2].TextContent() != "run pwd" {
		t.Fatalf("retry should leave last user prompt: %#v", sess.Messages)
	}
	if saveCount != 2 {
		t.Fatalf("save count = %d, want 2", saveCount)
	}
}

// TestCommandRegistryCompactRendersSummaryAndPersists verifies the behavior covered by command
// registry compact renders summary and persists.
func TestCommandRegistryCompactRendersSummaryAndPersists(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "session.jsonl")
	sess := session.New()
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("first request about README.md"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("first response")}),
		types.NewUserText("second request"),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("call-1", "bash", `{"command":"pwd"}`)}),
		types.NewToolResult("call-1", "bash", "/tmp/project\n", false),
		types.NewUserText("third request"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("third response")}),
	}
	saveCount := 0
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
		SessionPath: func() string {
			return path
		},
		SaveSession: func() error {
			saveCount++
			return sess.SaveToPath(path)
		},
	})

	out, err := reg.Execute("/compact")
	if err != nil {
		t.Fatalf("execute compact: %v", err)
	}
	for _, want := range []string{"Compaction", "Result           compacted session", "Messages", "Removed", "Preserved", "Estimated tokens", "Summary preview", "Autosave"} {
		if !strings.Contains(out, want) {
			t.Fatalf("compact output missing %q:\n%s", want, out)
		}
	}
	if saveCount != 1 {
		t.Fatalf("save count = %d, want 1", saveCount)
	}
	if sess.Compaction == nil || sess.Compaction.RemovedMessageCount == 0 {
		t.Fatalf("session compaction metadata missing: %#v", sess.Compaction)
	}
	loaded, err := session.LoadFromPath(path)
	if err != nil {
		t.Fatalf("load compacted session: %v", err)
	}
	if loaded.Compaction == nil || loaded.Compaction.RemovedMessageCount == 0 {
		t.Fatalf("persisted compaction metadata missing: %#v", loaded.Compaction)
	}
}

// TestCommandRegistryCompactBackupsStatusAndRestore verifies the behavior covered by command
// registry compact backups status and restore.
func TestCommandRegistryCompactBackupsStatusAndRestore(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "session.jsonl")
	sess := session.New().WithWorkspaceRoot(tmp)
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("current compacted message"),
	}
	backupDir := filepath.Join(session.ContextBackupBaseDir(tmp), "session-"+sess.SessionID)
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		t.Fatalf("mkdir backup dir: %v", err)
	}
	snapshot := session.ContextBackupSnapshot{
		SessionID:          sess.SessionID,
		CreatedAt:          "2026-05-03T00:00:00Z",
		Reason:             "reserve_compact",
		TaskKind:           "debug",
		CurrentTokens:      9000,
		RequiredFreeTokens: 12000,
		MessageCount:       1,
		Messages: []types.ConversationMessage{
			types.NewUserText("restored secret transcript"),
		},
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatalf("marshal backup: %v", err)
	}
	backupPath := filepath.Join(backupDir, "20260503T000000.000000000Z-reserve-compact.json")
	if err := os.WriteFile(backupPath, data, 0o600); err != nil {
		t.Fatalf("write backup: %v", err)
	}
	saveCount := 0
	reg := NewCommandRegistry(&CommandContext{
		CWD: tmp,
		ActiveSession: func() *session.Session {
			return sess
		},
		SessionPath: func() string {
			return path
		},
		SaveSession: func() error {
			saveCount++
			return sess.SaveToPath(path)
		},
	})

	statusOut, err := reg.Execute("/compact status")
	if err != nil {
		t.Fatalf("compact status: %v", err)
	}
	if !strings.Contains(statusOut, "Backups          1") || !strings.Contains(statusOut, "Latest backup") {
		t.Fatalf("status output missing backup metadata:\n%s", statusOut)
	}

	backupsOut, err := reg.Execute("/compact backups")
	if err != nil {
		t.Fatalf("compact backups: %v", err)
	}
	for _, want := range []string{"Context backups", "reserve_compact", "debug", "messages=1", "tokens=9000"} {
		if !strings.Contains(backupsOut, want) {
			t.Fatalf("backups output missing %q:\n%s", want, backupsOut)
		}
	}
	if strings.Contains(backupsOut, "restored secret transcript") {
		t.Fatalf("backup list leaked transcript content:\n%s", backupsOut)
	}

	restoreOut, err := reg.Execute("/compact restore 20260503T000000.000000000Z-reserve-compact")
	if err != nil {
		t.Fatalf("compact restore: %v", err)
	}
	if !strings.Contains(restoreOut, "restored transcript") || !strings.Contains(sess.Messages[0].TextContent(), "restored secret transcript") {
		t.Fatalf("restore failed output=%q messages=%#v", restoreOut, sess.Messages)
	}
	if saveCount != 1 {
		t.Fatalf("save count = %d, want 1", saveCount)
	}
}

// TestCommandRegistryRenameUpdatesAndPersistsActiveSession verifies the behavior covered by
// command registry rename updates and persists active session.
func TestCommandRegistryRenameUpdatesAndPersistsActiveSession(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "session.jsonl")
	sess := session.New()
	saveCount := 0
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
		SaveSession: func() error {
			saveCount++
			return sess.SaveToPath(path)
		},
	})

	out, err := reg.Execute("/rename Production parity")
	if err != nil {
		t.Fatalf("execute rename: %v", err)
	}
	if !strings.Contains(out, "Session renamed to: Production parity") {
		t.Fatalf("unexpected rename output: %s", out)
	}
	if sess.Title != "Production parity" {
		t.Fatalf("Title = %q, want Production parity", sess.Title)
	}
	if saveCount != 1 {
		t.Fatalf("save count = %d, want 1", saveCount)
	}
	loaded, err := session.LoadFromPath(path)
	if err != nil {
		t.Fatalf("load renamed session: %v", err)
	}
	if loaded.Title != "Production parity" {
		t.Fatalf("loaded title = %q, want Production parity", loaded.Title)
	}

	status, err := reg.Execute("/status")
	if err != nil {
		t.Fatalf("execute status: %v", err)
	}
	if !strings.Contains(status, "Title: Production parity") {
		t.Fatalf("status missing title:\n%s", status)
	}
}

// TestCommandRegistryExportActiveSession verifies the behavior covered by command registry
// export active session.
func TestCommandRegistryExportActiveSession(t *testing.T) {
	tmp := t.TempDir()
	outPath := filepath.Join(tmp, "export.md")
	sess := session.New()
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("hello"),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("call-1", "bash", `{"command":"pwd"}`)}),
		types.NewToolResult("call-1", "bash", "/tmp\n", false),
	}
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
		CWD: tmp,
	})

	out, err := reg.Execute("/export " + outPath)
	if err != nil {
		t.Fatalf("execute export: %v", err)
	}
	if !strings.Contains(out, "wrote markdown transcript") {
		t.Fatalf("unexpected export output: %s", out)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read export: %v", err)
	}
	for _, want := range []string{"# Conversation Export", "hello", "**Tool call** `bash`", "**Tool result** `bash`"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("export missing %q:\n%s", want, string(data))
		}
	}
}

// TestCommandRegistryExportActiveSessionFormats verifies the behavior covered by command
// registry export active session formats.
func TestCommandRegistryExportActiveSessionFormats(t *testing.T) {
	tmp := t.TempDir()
	sess := session.New().WithWorkspaceRoot(tmp)
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("hello formats"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("format response")}),
	}
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
		CWD: tmp,
	})

	out, err := reg.Execute("/export --format text -")
	if err != nil {
		t.Fatalf("execute text export: %v", err)
	}
	if !strings.Contains(out, "Conversation Export") || !strings.Contains(out, "[1] User") || !strings.Contains(out, "hello formats") {
		t.Fatalf("unexpected text export:\n%s", out)
	}

	jsonPath := filepath.Join(tmp, "export.json")
	out, err = reg.Execute("/export --format json " + jsonPath)
	if err != nil {
		t.Fatalf("execute json export: %v", err)
	}
	if !strings.Contains(out, "wrote json transcript") {
		t.Fatalf("unexpected json export output: %s", out)
	}
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read json export: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("json export invalid: %v\n%s", err, data)
	}
	if payload["session_id"] != sess.SessionID {
		t.Fatalf("session_id = %v, want %s", payload["session_id"], sess.SessionID)
	}
}

// TestCommandRegistryCopyWritesRequestedFile verifies the behavior covered by command registry
// copy writes requested file.
func TestCommandRegistryCopyWritesRequestedFile(t *testing.T) {
	tmp := t.TempDir()
	sess := session.New()
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("copy this transcript"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("copied response")}),
	}
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
		CWD: tmp,
	})

	out, err := reg.Execute("/copy --format text copies/session.txt")
	if err != nil {
		t.Fatalf("execute copy: %v", err)
	}
	if !strings.Contains(out, "Copied conversation export to file") || !strings.Contains(out, "session.txt") {
		t.Fatalf("unexpected copy output:\n%s", out)
	}
	data, err := os.ReadFile(filepath.Join(tmp, "copies", "session.txt"))
	if err != nil {
		t.Fatalf("read copy file: %v", err)
	}
	for _, want := range []string{"Conversation Export", "copy this transcript", "copied response"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("copy file missing %q:\n%s", want, string(data))
		}
	}
}

// TestCommandRegistryFeedbackPersistsJSONL verifies the behavior covered by command registry
// feedback persists jsonl.
func TestCommandRegistryFeedbackPersistsJSONL(t *testing.T) {
	tmp := t.TempDir()
	sess := session.New()
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
		CWD:          tmp,
		Version:      "test-version",
		ModelName:    "test-model",
		ProviderName: "test-provider",
	})

	out, err := reg.Execute("/feedback please persist this")
	if err != nil {
		t.Fatalf("execute feedback: %v", err)
	}
	if !strings.Contains(out, "Feedback saved") || !strings.Contains(out, "feedback.jsonl") {
		t.Fatalf("unexpected feedback output:\n%s", out)
	}
	data, err := os.ReadFile(filepath.Join(tmp, ".tastecode", "feedback.jsonl"))
	if err != nil {
		t.Fatalf("read feedback jsonl: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("feedback line count = %d, want 1: %q", len(lines), data)
	}
	var entry map[string]interface{}
	if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
		t.Fatalf("invalid feedback json: %v\n%s", err, lines[0])
	}
	for key, want := range map[string]string{
		"feedback":   "please persist this",
		"version":    "test-version",
		"model":      "test-model",
		"provider":   "test-provider",
		"session_id": sess.SessionID,
	} {
		if entry[key] != want {
			t.Fatalf("entry[%s] = %v, want %s; entry=%v", key, entry[key], want, entry)
		}
	}
	if strings.TrimSpace(fmt.Sprint(entry["created_at"])) == "" {
		t.Fatalf("created_at missing: %v", entry)
	}
}

// TestCommandRegistryShareCreatesLocalMarkdownSnapshot verifies the behavior covered by
// command registry share creates local markdown snapshot.
func TestCommandRegistryShareCreatesLocalMarkdownSnapshot(t *testing.T) {
	tmp := t.TempDir()
	sess := session.New()
	sess.Title = "Share Test"
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("hello share"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("shared response")}),
	}
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
		CWD: tmp,
	})

	out, err := reg.Execute("/share report name")
	if err != nil {
		t.Fatalf("execute share: %v", err)
	}
	if !strings.Contains(out, "Share created") || !strings.Contains(out, "report-name.md") {
		t.Fatalf("unexpected share output:\n%s", out)
	}
	path := filepath.Join(tmp, ".tastecode", "shares", "report-name.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read share file: %v", err)
	}
	for _, want := range []string{"# Conversation Export", "hello share", "shared response"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("share file missing %q:\n%s", want, string(data))
		}
	}
}

// TestCommandRegistryShareRequiresActiveSession verifies the behavior covered by command
// registry share requires active session.
func TestCommandRegistryShareRequiresActiveSession(t *testing.T) {
	reg := NewCommandRegistry(&CommandContext{CWD: t.TempDir()})
	out, err := reg.Execute("/share")
	if err != nil {
		t.Fatalf("execute share: %v", err)
	}
	if !strings.Contains(out, "active session") {
		t.Fatalf("unexpected share output: %s", out)
	}
}

// TestCommandRegistryMCPListUsesActiveManager verifies the behavior covered by command
// registry mcp list uses active manager.
func TestCommandRegistryMCPListUsesActiveManager(t *testing.T) {
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:    "github",
		Command: "definitely-not-started-for-list",
	}}, 100, 100)
	reg := NewCommandRegistry(&CommandContext{MCPManager: manager})

	out, err := reg.Execute("/mcp list")
	if err != nil {
		t.Fatalf("execute /mcp list: %v", err)
	}
	if !strings.Contains(out, "MCP servers:") || !strings.Contains(out, "github") {
		t.Fatalf("/mcp list should show configured servers:\n%s", out)
	}
	if strings.Contains(out, "requires runtime integration") {
		t.Fatalf("/mcp list should not return placeholder text:\n%s", out)
	}
}

// TestCommandRegistryMCPStatusIncludesUnsupportedTransport verifies the behavior covered by
// command registry mcp status includes unsupported transport.
func TestCommandRegistryMCPStatusIncludesUnsupportedTransport(t *testing.T) {
	manager := mcppkg.NewMcpServerManagerWithUnsupported(
		[]mcppkg.ServerConfig{{
			Name:    "github",
			Command: "definitely-not-started-for-status",
		}},
		[]mcppkg.UnsupportedMcpServer{{
			ServerName:   "remote",
			Transport:    "http",
			Reason:       "remote MCP transport requires OAuth",
			AuthRequired: true,
		}},
		100,
		100,
	)
	reg := NewCommandRegistry(&CommandContext{MCPManager: manager})

	status, err := reg.Execute("/mcp status")
	if err != nil {
		t.Fatalf("execute /mcp status: %v", err)
	}
	for _, want := range []string{"MCP status:", "github", "stdio", "remote", "http", "auth_required", "auth_required=true"} {
		if !strings.Contains(status, want) {
			t.Fatalf("/mcp status missing %q:\n%s", want, status)
		}
	}

	show, err := reg.Execute("/mcp show remote")
	if err != nil {
		t.Fatalf("execute /mcp show remote: %v", err)
	}
	for _, want := range []string{"MCP server: remote", "Status: auth_required", "Transport: http", "Auth required: true"} {
		if !strings.Contains(show, want) {
			t.Fatalf("/mcp show remote missing %q:\n%s", want, show)
		}
	}
}

// TestCommandRegistryMCPShowResolvesAliasAndSurfacesDegradedFailure verifies the behavior
// covered by command registry mcp show resolves alias and surfaces degraded failure.
func TestCommandRegistryMCPShowResolvesAliasAndSurfacesDegradedFailure(t *testing.T) {
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:    "github",
		Command: "definitely-not-a-real-mcp-command",
	}}, 100, 100)
	reg := NewCommandRegistry(&CommandContext{MCPManager: manager})

	out, err := reg.Execute("/mcp show git")
	if err != nil {
		t.Fatalf("execute /mcp show: %v", err)
	}
	for _, want := range []string{"MCP server: github", "Alias: git -> github", "Status: degraded", "Failure:", "initialize"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/mcp show missing %q:\n%s", want, out)
		}
	}
}

// TestCommandRegistryMCPToolsAndResources verifies the behavior covered by command registry
// mcp tools and resources.
func TestCommandRegistryMCPToolsAndResources(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("test executable: %v", err)
	}
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:    "github",
		Command: exe,
		Args:    []string{"-test.run=TestMCPCommandHelperProcess", "--"},
		Env:     map[string]string{"TASTECODE_COMMANDS_MCP_HELPER": "1"},
	}}, 1000, 1000)
	reg := NewCommandRegistry(&CommandContext{MCPManager: manager})

	tools, err := reg.Execute("/mcp tools git")
	if err != nil {
		t.Fatalf("execute /mcp tools: %v", err)
	}
	if !strings.Contains(tools, "MCP tools for github") || !strings.Contains(tools, "github::echo") {
		t.Fatalf("/mcp tools should show discovered tools:\n%s", tools)
	}

	resources, err := reg.Execute("/mcp resources github")
	if err != nil {
		t.Fatalf("execute /mcp resources: %v", err)
	}
	if !strings.Contains(resources, "github://repo/example") {
		t.Fatalf("/mcp resources should show discovered resources:\n%s", resources)
	}
}

// TestCommandRegistryMCPRestartReconnectsServer verifies the behavior covered by command
// registry mcp restart reconnects server.
func TestCommandRegistryMCPRestartReconnectsServer(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("test executable: %v", err)
	}
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:    "github",
		Command: exe,
		Args:    []string{"-test.run=TestMCPCommandHelperProcess", "--"},
		Env:     map[string]string{"TASTECODE_COMMANDS_MCP_HELPER": "1"},
	}}, 1000, 1000)
	reg := NewCommandRegistry(&CommandContext{MCPManager: manager})

	out, err := reg.Execute("/mcp restart git")
	if err != nil {
		t.Fatalf("execute /mcp restart: %v", err)
	}
	if !strings.Contains(out, "MCP restart") || !strings.Contains(out, "github") || !strings.Contains(out, "reconnected") {
		t.Fatalf("/mcp restart should reconnect github alias:\n%s", out)
	}
	status, err := reg.Execute("/mcp status")
	if err != nil {
		t.Fatalf("execute /mcp status: %v", err)
	}
	if !strings.Contains(status, "restarts=1") {
		t.Fatalf("/mcp status should show restart count:\n%s", status)
	}
}

// TestCommandRegistryMCPStatusShowsPersistedPreviousHealth verifies the behavior covered by
// command registry mcp status shows persisted previous health.
func TestCommandRegistryMCPStatusShowsPersistedPreviousHealth(t *testing.T) {
	statusPath := filepath.Join(t.TempDir(), "mcp-status.json")
	active := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:    "github",
		Command: "definitely-not-started-for-persisted-status",
	}}, 100, 100)
	if err := active.EnableStatusPersistence(statusPath); err != nil {
		t.Fatalf("EnableStatusPersistence: %v", err)
	}
	if err := active.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	reloaded := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:    "github",
		Command: "definitely-not-started-for-persisted-status",
	}}, 100, 100)
	if err := reloaded.EnableStatusPersistence(statusPath); err != nil {
		t.Fatalf("EnableStatusPersistence reload: %v", err)
	}
	reg := NewCommandRegistry(&CommandContext{MCPManager: reloaded})
	out, err := reg.Execute("/mcp status")
	if err != nil {
		t.Fatalf("execute /mcp status: %v", err)
	}
	if !strings.Contains(out, "previous=configured") {
		t.Fatalf("/mcp status should show previous health:\n%s", out)
	}
}

// TestCommandRegistryPluginListEnableDisable verifies the behavior covered by command registry
// plugin list enable disable.
func TestCommandRegistryPluginListEnableDisable(t *testing.T) {
	tmp := t.TempDir()
	externalDir := filepath.Join(tmp, "external")
	pluginRoot := filepath.Join(externalDir, "demo")
	if err := os.MkdirAll(pluginRoot, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(`{"name":"demo","version":"1.0.0","description":"demo","tools":[{"name":"demo_tool","description":"tool","inputSchema":{"type":"object"},"command":"echo"}]}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := pluginpkg.NewManagerConfig(tmp)
	cfg.ExternalDirs = []string{externalDir}
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	manager.DiscoverConfigured()
	persisted := map[string]bool{}
	reg := NewCommandRegistry(&CommandContext{
		PluginManager: manager,
		PersistPluginState: func(pluginID string, enabled bool) error {
			persisted[pluginID] = enabled
			return nil
		},
	})

	list, err := reg.Execute("/plugins list")
	if err != nil {
		t.Fatalf("execute /plugins list: %v", err)
	}
	if !strings.Contains(list, "demo@external") || !strings.Contains(list, "disabled") {
		t.Fatalf("unexpected plugin list:\n%s", list)
	}
	enabled, err := reg.Execute("/plugin enable demo")
	if err != nil {
		t.Fatalf("execute /plugin enable: %v", err)
	}
	if !strings.Contains(enabled, "enabled demo@external") {
		t.Fatalf("unexpected enable output:\n%s", enabled)
	}
	if !persisted["demo@external"] {
		t.Fatalf("plugin enable should persist demo@external=true: %+v", persisted)
	}
	tools, err := reg.Execute("/marketplace tools")
	if err != nil {
		t.Fatalf("execute /marketplace tools: %v", err)
	}
	if !strings.Contains(tools, "demo_tool") {
		t.Fatalf("plugin tools missing enabled tool:\n%s", tools)
	}
	status, err := reg.Execute("/plugin status")
	if err != nil {
		t.Fatalf("execute /plugin status: %v", err)
	}
	if !strings.Contains(status, "Plugin status") || !strings.Contains(status, "demo@external") || !strings.Contains(status, "validated") {
		t.Fatalf("unexpected plugin status:\n%s", status)
	}
	disabled, err := reg.Execute("/plugin disable demo@external")
	if err != nil {
		t.Fatalf("execute /plugin disable: %v", err)
	}
	if !strings.Contains(disabled, "disabled demo@external") {
		t.Fatalf("unexpected disable output:\n%s", disabled)
	}
	if persisted["demo@external"] {
		t.Fatalf("plugin disable should persist demo@external=false: %+v", persisted)
	}
}

// TestCommandRegistryPluginRunExecutesEnabledToolWithWorkspace verifies the behavior covered
// by command registry plugin run executes enabled tool with workspace.
func TestCommandRegistryPluginRunExecutesEnabledToolWithWorkspace(t *testing.T) {
	tmp := t.TempDir()
	manager := pluginManagerWithEchoTool(t, tmp, "demo", "demo_tool")
	reg := NewCommandRegistry(&CommandContext{CWD: tmp, PluginManager: manager})

	out, err := reg.Execute(`/plugin run demo_tool {"message":"hi"}`)
	if err != nil {
		t.Fatalf("execute /plugin run: %v", err)
	}
	if !strings.Contains(out, "Plugin tool: demo_tool") || !strings.Contains(out, `"message": "hi"`) || !strings.Contains(out, tmp) {
		t.Fatalf("unexpected plugin run output:\n%s", out)
	}
}

func TestCommandRegistryPluginRunBundledAutoByTasteUsesManagedBinRoot(t *testing.T) {
	tmp := t.TempDir()
	bundledRoot := filepath.Join(tmp, "bundled")
	pluginRoot := filepath.Join(bundledRoot, "AutoByTaste")
	binDir := filepath.Join(pluginRoot, "bin", pluginpkg.PluginCommandPlatform())
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "AutoByTaste-tool"), []byte("#!/bin/sh\nprintf 'source-tree binary should not run'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"name":"AutoByTaste",
		"version":"1.0.0",
		"description":"demo",
		"defaultEnabled":true,
		"permissions":["read","write","execute"],
		"tools":[{"name":"AutoByTaste","description":"tool","inputSchema":{"type":"object"},"command":"./bin/${platform}/AutoByTaste-tool","requiredPermission":"workspace-write"}]
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	configHome := filepath.Join(tmp, ".tastecode")
	managedBinRoot := filepath.Join(configHome, "bin")
	managedToolPath := filepath.Join(managedBinRoot, "AutoByTaste-tool")
	if err := os.MkdirAll(filepath.Dir(managedToolPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(managedToolPath, []byte("#!/bin/sh\nprintf '{\"ok\":true,\"command\":\"%s\",\"input\":' \"$0\"\ncat\nprintf '}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	manager := pluginpkg.NewPluginManagerWithConfig(&pluginpkg.ManagerConfig{
		ConfigHome:     configHome,
		BundledRoot:    bundledRoot,
		BinRoot:        managedBinRoot,
		EnabledPlugins: map[string]bool{},
	})
	discovered, failures := manager.DiscoverConfigured()
	if len(failures) != 0 {
		t.Fatalf("unexpected plugin discovery failures: %+v", failures)
	}
	if len(discovered) != 1 {
		t.Fatalf("discovered plugins = %d, want 1", len(discovered))
	}
	reg := NewCommandRegistry(&CommandContext{CWD: tmp, PluginManager: manager})
	out, err := reg.Execute(`/plugin run AutoByTaste {"action":"status"}`)
	if err != nil {
		t.Fatalf("execute /plugin run AutoByTaste: %v", err)
	}
	if !strings.Contains(out, "Plugin tool: AutoByTaste") || !strings.Contains(out, "Status          ok") {
		t.Fatalf("unexpected plugin run output:\n%s", out)
	}
	if !strings.Contains(out, managedToolPath) {
		t.Fatalf("bundled AutoByTaste should execute managed binary %q, output:\n%s", managedToolPath, out)
	}
	if strings.Contains(out, pluginRoot+string(os.PathSeparator)+"bin") {
		t.Fatalf("bundled AutoByTaste should not execute source-tree bin dir %q, output:\n%s", filepath.Join(pluginRoot, "bin"), out)
	}
}

// TestCommandRegistryGSDShortcutExecutesGSDPluginTool verifies the behavior covered by command
// registry gsd shortcut executes gsd plugin tool.
func TestCommandRegistryGSDShortcutExecutesGSDPluginTool(t *testing.T) {
	tmp := t.TempDir()
	manager := pluginManagerWithEchoTool(t, tmp, "gsd", "gsd")
	reg := NewCommandRegistry(&CommandContext{CWD: tmp, PluginManager: manager})

	out, err := reg.Execute(`/gsd start objective="ship it now"`)
	if err != nil {
		t.Fatalf("execute /gsd: %v", err)
	}
	if !strings.Contains(out, "Plugin tool: gsd") || !strings.Contains(out, `"action": "autonomous_start"`) || !strings.Contains(out, `"objective": "ship it now"`) {
		t.Fatalf("unexpected /gsd output:\n%s", out)
	}
}

// TestCommandRegistryGSDShortcutAcceptsActionKeyValue verifies the behavior covered by command
// registry gsd shortcut accepts action key value.
func TestCommandRegistryGSDShortcutAcceptsActionKeyValue(t *testing.T) {
	tmp := t.TempDir()
	manager := pluginManagerWithEchoTool(t, tmp, "gsd", "gsd")
	reg := NewCommandRegistry(&CommandContext{CWD: tmp, PluginManager: manager})

	out, err := reg.Execute(`/gsd action=autonomous_start objective="ship it now"`)
	if err != nil {
		t.Fatalf("execute /gsd action=autonomous_start: %v", err)
	}
	if !strings.Contains(out, "Plugin tool: gsd") || !strings.Contains(out, `"action": "autonomous_start"`) || !strings.Contains(out, `"objective": "ship it now"`) {
		t.Fatalf("unexpected /gsd key-value output:\n%s", out)
	}
}

// TestCommandRegistryGSDShortcutFriendlyAliases verifies the behavior covered by command
// registry gsd shortcut friendly aliases.
func TestCommandRegistryGSDShortcutFriendlyAliases(t *testing.T) {
	tests := map[string][]string{
		`/gsd complete 2`:                       {`"action": "complete_phase"`, `"phase": "2"`},
		`/gsd begin phase=3`:                    {`"action": "begin_phase"`, `"phase": 3`},
		`/gsd improve "make it faster"`:         {`"action": "improve"`, `"objective": "make it faster"`},
		`/gsd copy https://example.com pricing`: {`"action": "copy_website"`, `"url": "https://example.com"`, `"args": "pricing"`},
		`/gsd copy https://example.com fidelity="as similar as possible"`: {`"action": "copy_website"`, `"url": "https://example.com"`, `"fidelity": "as similar as possible"`},
		`/gsd collaborate setup auth`:                                     {`"action": "run"`, `"name": "collaborate"`, `"args": "setup auth"`},
		`/gsd workstreams github auth`:                                    {`"action": "run"`, `"name": "workstreams"`, `"args": "github auth"`},
		`/gsd roadmap`:                                                    {`"action": "roadmap_analyze"`},
		`/gsd workflow autonomous`:                                        {`"action": "run"`, `"name": "autonomous"`},
		`/gsd mode`:                                                       {`"action": "autonomous_start"`},
	}
	for input, wants := range tests {
		t.Run(input, func(t *testing.T) {
			tmp := t.TempDir()
			manager := pluginManagerWithEchoTool(t, tmp, "gsd", "gsd")
			reg := NewCommandRegistry(&CommandContext{CWD: tmp, PluginManager: manager})
			out, err := reg.Execute(input)
			if err != nil {
				t.Fatalf("execute %s: %v", input, err)
			}
			for _, want := range wants {
				if !strings.Contains(out, want) {
					t.Fatalf("output missing %q:\n%s", want, out)
				}
			}
		})
	}
}

// TestCommandRegistryVideoShortcutExecutesVideoPluginTool verifies the behavior covered by
// command registry video shortcut executes video plugin tool.
func TestCommandRegistryVideoShortcutExecutesVideoPluginTool(t *testing.T) {
	tmp := t.TempDir()
	manager := pluginManagerWithEchoTool(t, tmp, "video", "video")
	reg := NewCommandRegistry(&CommandContext{CWD: tmp, PluginManager: manager})

	out, err := reg.Execute(`/video ugc product_url=https://example.com objective="ship a launch ad"`)
	if err != nil {
		t.Fatalf("execute /video: %v", err)
	}
	for _, want := range []string{`"action": "ugc"`, `"product_url": "https://example.com"`, `"objective": "ship a launch ad"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

// TestCommandRegistryVideoShortcutFriendlyAliases verifies the behavior covered by command
// registry video shortcut friendly aliases.
func TestCommandRegistryVideoShortcutFriendlyAliases(t *testing.T) {
	tests := map[string][]string{
		`/video new "launch clip"`:                  {`"action": "plan"`, `"objective": "launch clip"`},
		`/video clip https://youtu.be/demo wow`:     {`"action": "clip"`, `"url": "https://youtu.be/demo"`, `"args": "wow"`},
		`/video youtube "release demo"`:             {`"action": "youtube"`, `"topic": "release demo"`},
		`/video render-plan`:                        {`"action": "render_plan"`},
		`/video reframe input.mp4 output.mp4`:       {`"action": "reframe"`, `"input_path": "input.mp4"`, `"output_path": "output.mp4"`},
		`/video demo desktop.mov app walkthrough`:   {`"action": "demo"`, `"input_path": "desktop.mov"`, `"objective": "app walkthrough"`},
		`/video workflow ai-shorts`:                 {`"action": "run"`, `"name": "ai-shorts"`},
		`/video pixelle topic="hello"`:              {`"action": "pixelle"`, `"topic": "hello"`},
		`/video pixelle_plan topic="hello"`:         {`"action": "pixelle_plan"`, `"topic": "hello"`},
		`/video pixelle_run topic="hello"`:          {`"action": "pixelle_run"`, `"topic": "hello"`},
		`/video pixelle topic="hello" dry_run=true`: {`"action": "pixelle"`, `"topic": "hello"`, `"dry_run": true`},
	}
	for input, wants := range tests {
		t.Run(input, func(t *testing.T) {
			tmp := t.TempDir()
			manager := pluginManagerWithEchoTool(t, tmp, "video", "video")
			reg := NewCommandRegistry(&CommandContext{CWD: tmp, PluginManager: manager})
			out, err := reg.Execute(input)
			if err != nil {
				t.Fatalf("execute %s: %v", input, err)
			}
			for _, want := range wants {
				if !strings.Contains(out, want) {
					t.Fatalf("output missing %q:\n%s", want, out)
				}
			}
		})
	}
}

// TestCommandRegistryVideoShortcutUsesBundledPluginEndToEnd verifies the behavior covered by
// command registry video shortcut uses bundled plugin end to end.
func TestCommandRegistryVideoShortcutUsesBundledPluginEndToEnd(t *testing.T) {
	workspace := t.TempDir()
	cfg := pluginpkg.NewManagerConfig(t.TempDir())
	cfg.BundledRoot = repoPluginsRoot(t)
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	_, failures := manager.DiscoverConfigured()
	if len(failures) > 0 {
		t.Fatalf("discover bundled plugins failures: %+v", failures)
	}
	reg := NewCommandRegistry(&CommandContext{CWD: workspace, PluginManager: manager})

	list, err := reg.Execute(`/video list`)
	if err != nil {
		t.Fatalf("execute /video list: %v", err)
	}
	if !strings.Contains(list, "Video assets") || !strings.Contains(list, "Workflows") {
		t.Fatalf("unexpected bundled video list output:\n%s", list)
	}
	pixelleOutputDir := filepath.Join(workspace, "tmp")
	pixelle, err := reg.Execute(`/video pixelle topic="hello" pixelle_output_dir="` + pixelleOutputDir + `"`)
	if err != nil {
		t.Fatalf("execute /video pixelle: %v", err)
	}
	for _, want := range []string{"Video Pixelle", "Action          pixelle", "Status", "Session dir", "Job", "Next"} {
		if !strings.Contains(pixelle, want) {
			t.Fatalf("unexpected bundled pixelle output missing %q:\n%s", want, pixelle)
		}
	}
	pixelleMatches, err := filepath.Glob(filepath.Join(pixelleOutputDir, "video", "pixelle", "hello-*", "job.json"))
	if err != nil || len(pixelleMatches) != 1 {
		t.Fatalf("expected one pixelle job.json, matches=%v err=%v", pixelleMatches, err)
	}
	if strings.Contains(pixelle, "Dry run         true") || strings.Contains(pixelle, "Live requested  false") {
		t.Fatalf("plain /video pixelle should not default to a dry-run plan:\n%s", pixelle)
	}
	if strings.Contains(pixelle, "Plugin tool: video") || strings.Contains(pixelle, `"ok": true`) {
		t.Fatalf("pixelle slash output should be formatted, not raw plugin JSON:\n%s", pixelle)
	}
	pixellePlan, err := reg.Execute(`/video pixelle_plan topic="hello"`)
	if err != nil {
		t.Fatalf("execute /video pixelle_plan: %v", err)
	}
	for _, want := range []string{"Video Pixelle", "Action          pixelle_plan", "Status          planned", "Dry run         true"} {
		if !strings.Contains(pixellePlan, want) {
			t.Fatalf("unexpected pixelle_plan output missing %q:\n%s", want, pixellePlan)
		}
	}
	plan, err := reg.Execute(`/video ugc product_url=https://example.com objective="30 second product launch ad"`)
	if err != nil {
		t.Fatalf("execute /video ugc: %v", err)
	}
	for _, want := range []string{"Video plan", "Mode            ugc", "30 second product launch ad", "openshorts", "PLAN.md", "RENDER_PLAN.md", "video-producer"} {
		if !strings.Contains(plan, want) {
			t.Fatalf("unexpected bundled video plan output missing %q:\n%s", want, plan)
		}
	}
	matches, err := filepath.Glob(filepath.Join(workspace, ".planning", "video", "video-*", "PLAN.md"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("expected one video PLAN.md, matches=%v err=%v", matches, err)
	}
	for _, name := range []string{"SCRIPT.md", "STORYBOARD.md", "ASSETS.md", "RENDER_PLAN.md", "QA.md", "OPENSHORTS_REFERENCE.md"} {
		if _, err := os.Stat(filepath.Join(filepath.Dir(matches[0]), name)); err != nil {
			t.Fatalf("expected video artifact %s: %v", name, err)
		}
	}
	status, err := reg.Execute(`/video status`)
	if err != nil {
		t.Fatalf("execute /video status: %v", err)
	}
	if !strings.Contains(status, "Video status") || !strings.Contains(status, "Artifacts") || !strings.Contains(status, "PLAN.md") {
		t.Fatalf("unexpected bundled video status output:\n%s", status)
	}
}

// TestCommandRegistryAutoByTastehortcutUsesBundledPluginEndToEnd verifies the behavior covered
// by command registry AutoByTaste shortcut uses bundled plugin end to end.
func TestCommandRegistryAutoByTastehortcutUsesBundledPluginEndToEnd(t *testing.T) {
	workspace := t.TempDir()
	cfg := pluginpkg.NewManagerConfig(t.TempDir())
	cfg.BundledRoot = repoPluginsRoot(t)
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	_, failures := manager.DiscoverConfigured()
	if len(failures) > 0 {
		t.Fatalf("discover bundled plugins failures: %+v", failures)
	}
	reg := NewCommandRegistry(&CommandContext{CWD: workspace, PluginManager: manager})

	bootstrap, err := reg.Execute(`/AutoByTaste bootstrap "Build a todo app"`)
	if err != nil {
		t.Fatalf("execute /AutoByTaste bootstrap: %v", err)
	}
	for _, want := range []string{`"ok": true`, `"name": "using-AutoByTaste"`, `"prompt":`, "Build a todo app"} {
		if !strings.Contains(bootstrap, want) {
			t.Fatalf("unexpected bundled AutoByTaste bootstrap output missing %q:\n%s", want, bootstrap)
		}
	}

	debug, err := reg.Execute(`/AutoByTaste run systematic-debugging "login fails"`)
	if err != nil {
		t.Fatalf("execute /AutoByTaste run: %v", err)
	}
	for _, want := range []string{`"ok": true`, `"name": "systematic-debugging"`, `"prompt":`, "login fails"} {
		if !strings.Contains(debug, want) {
			t.Fatalf("unexpected bundled AutoByTaste debug output missing %q:\n%s", want, debug)
		}
	}
}

// TestCommandRegistryGSDShortcutUsesBundledPluginEndToEnd verifies the behavior covered by
// command registry gsd shortcut uses bundled plugin end to end.
func TestCommandRegistryGSDShortcutUsesBundledPluginEndToEnd(t *testing.T) {
	workspace := t.TempDir()
	cfg := pluginpkg.NewManagerConfig(t.TempDir())
	cfg.BundledRoot = repoPluginsRoot(t)
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	_, failures := manager.DiscoverConfigured()
	if len(failures) > 0 {
		t.Fatalf("discover bundled plugins failures: %+v", failures)
	}
	reg := NewCommandRegistry(&CommandContext{CWD: workspace, PluginManager: manager})

	list, err := reg.Execute(`/gsd list`)
	if err != nil {
		t.Fatalf("execute /gsd list: %v", err)
	}
	if !strings.Contains(list, "GSD assets") || !strings.Contains(list, "Workflows") {
		t.Fatalf("unexpected bundled gsd list output:\n%s", list)
	}
	start, err := reg.Execute(`/gsd new "Build a CLI notes app"`)
	if err != nil {
		t.Fatalf("execute /gsd new: %v", err)
	}
	for _, want := range []string{"GSD new project", "interactive discovery", "project_vision", "Ask", "Recommended answers"} {
		if !strings.Contains(start, want) {
			t.Fatalf("unexpected bundled gsd new output missing %q:\n%s", want, start)
		}
	}
	if strings.Contains(start, "/gsd answer") {
		t.Fatalf("interactive /gsd new should not advertise /gsd answer:\n%s", start)
	}
	for _, unwanted := range []string{"Discovery fields", "Tips", "/gsd new auto=true", "/gsd discovery reset"} {
		if strings.Contains(start, unwanted) {
			t.Fatalf("interactive /gsd new should not show tutorial item %q:\n%s", unwanted, start)
		}
	}
	if !strings.Contains(start, "Guide") || !strings.Contains(start, "/gsd discovery status") {
		t.Fatalf("interactive /gsd new should show the current-step guide command:\n%s", start)
	}
	if _, err := os.Stat(filepath.Join(workspace, ".planning", "ROADMAP.md")); !os.IsNotExist(err) {
		t.Fatalf("interactive /gsd new should not create ROADMAP.md before discovery, err=%v", err)
	}
	legacyAnswer, err := reg.Execute(`/gsd answer yes`)
	if err != nil {
		t.Fatalf("execute legacy /gsd answer: %v", err)
	}
	if !strings.Contains(legacyAnswer, "/gsd answer has been removed") {
		t.Fatalf("legacy /gsd answer should be removed:\n%s", legacyAnswer)
	}
	clarify, err := reg.Execute(`/plugin run gsd {"action":"new_project_answer","answer":"yes"}`)
	if err != nil {
		t.Fatalf("execute internal gsd answer vague: %v", err)
	}
	if !strings.Contains(clarify, "Clarify") || !strings.Contains(clarify, "too short") {
		t.Fatalf("expected clarification for vague answer:\n%s", clarify)
	}
	nextQuestion, err := reg.Execute(`/plugin run gsd {"action":"new_project_answer","answer":"A local CLI notes app that helps developers capture and search project notes quickly"}`)
	if err != nil {
		t.Fatalf("execute internal gsd answer clear: %v", err)
	}
	if !strings.Contains(nextQuestion, "target_users") || !strings.Contains(nextQuestion, "Progress") {
		t.Fatalf("expected next discovery question:\n%s", nextQuestion)
	}
	numberedChoice, err := reg.Execute(`/plugin run gsd {"action":"new_project_answer","answer":"1"}`)
	if err != nil {
		t.Fatalf("execute internal gsd answer numeric choice: %v", err)
	}
	if !strings.Contains(numberedChoice, "business_context") || !strings.Contains(numberedChoice, "Recommended answers") {
		t.Fatalf("expected numeric answer to select a recommended answer and advance:\n%s", numberedChoice)
	}
	start, err = reg.Execute(`/gsd new auto=true "Build a CLI notes app"`)
	if err != nil {
		t.Fatalf("execute /gsd new auto=true: %v", err)
	}
	if !strings.Contains(start, "GSD new project") || !strings.Contains(start, "Build a CLI notes app") || !strings.Contains(start, "ROADMAP.md") {
		t.Fatalf("unexpected bundled gsd auto new output:\n%s", start)
	}
	for _, name := range []string{"PROJECT.md", "REQUIREMENTS.md", "ROADMAP.md", "STATE.md", "BUSINESS_ANALYSIS.md", "SYSTEM_ENGINEERING.md", "ARCHITECTURE.md", "DESIGN_SYSTEM.md", filepath.Join("research", "PROJECT_RESEARCH.md")} {
		if _, err := os.Stat(filepath.Join(workspace, ".planning", name)); err != nil {
			t.Fatalf("expected bundled gsd to create %s: %v", name, err)
		}
	}
	roadmap, err := reg.Execute(`/gsd roadmap`)
	if err != nil {
		t.Fatalf("execute /gsd roadmap: %v", err)
	}
	if !strings.Contains(roadmap, "GSD roadmap") || !strings.Contains(roadmap, "Project baseline, stack, and architecture") {
		t.Fatalf("unexpected bundled gsd roadmap output:\n%s", roadmap)
	}
	begin, err := reg.Execute(`/gsd begin 1`)
	if err != nil {
		t.Fatalf("execute /gsd begin: %v", err)
	}
	for _, want := range []string{"Quality agents", "gsd-qa-engineer", "gsd-code-reviewer", "gsd-verifier"} {
		if !strings.Contains(begin, want) {
			t.Fatalf("begin phase output missing %q:\n%s", want, begin)
		}
	}
	next, err := reg.Execute(`/gsd next`)
	if err != nil {
		t.Fatalf("execute /gsd next: %v", err)
	}
	for _, want := range []string{"GSD next", "continue_current_phase", "Execute Phase 1", "Quality agents", "gsd-executor"} {
		if !strings.Contains(next, want) {
			t.Fatalf("next output missing %q:\n%s", want, next)
		}
	}
	improve, err := reg.Execute(`/gsd improve "Find the next best improvement"`)
	if err != nil {
		t.Fatalf("execute /gsd improve: %v", err)
	}
	for _, want := range []string{"GSD improve", "autonomous_improve", "Find the next best improvement", "Improve dir", "Thinking agents", "gsd-business-analyst", "gsd-software-architect"} {
		if !strings.Contains(improve, want) {
			t.Fatalf("improve output missing %q:\n%s", want, improve)
		}
	}
	if _, err := os.Stat(filepath.Join(workspace, ".planning", "improvements")); err != nil {
		t.Fatalf("expected bundled gsd improve to create improvements dir: %v", err)
	}
	copyOut, err := reg.Execute(`/gsd copy https://example.com pricing page`)
	if err != nil {
		t.Fatalf("execute /gsd copy: %v", err)
	}
	for _, want := range []string{"GSD website copy", "https://example.com", "pricing page", "Fidelity", "as similar as possible", "Similarity", "desktop and mobile", "Copy dir", "Copy agents", "gsd-ui-researcher", "/gsd copy"} {
		if !strings.Contains(copyOut, want) {
			t.Fatalf("copy output missing %q:\n%s", want, copyOut)
		}
	}
	if _, err := os.Stat(filepath.Join(workspace, ".planning", "copy")); err != nil {
		t.Fatalf("expected bundled gsd copy to create copy dir: %v", err)
	}
	collaborate, err := reg.Execute(`/gsd collaborate status`)
	if err != nil {
		t.Fatalf("execute /gsd collaborate: %v", err)
	}
	for _, want := range []string{"GSD workflow", "collaborate", "References"} {
		if !strings.Contains(collaborate, want) {
			t.Fatalf("collaborate output missing %q:\n%s", want, collaborate)
		}
	}
	workstreams, err := reg.Execute(`/gsd workstreams github auth`)
	if err != nil {
		t.Fatalf("execute /gsd workstreams: %v", err)
	}
	for _, want := range []string{"GSD workflow", "workstreams", "References"} {
		if !strings.Contains(workstreams, want) {
			t.Fatalf("workstreams output missing %q:\n%s", want, workstreams)
		}
	}
}

// TestCommandRegistryGSDStartHandlesTerminalPlanningStates verifies the behavior covered by
// command registry gsd start handles terminal planning states.
func TestCommandRegistryGSDStartHandlesTerminalPlanningStates(t *testing.T) {
	tests := []struct {
		name    string
		roadmap string
		wants   []string
	}{
		{
			name: "complete roadmap",
			roadmap: strings.Join([]string{
				"| Phase | Name | Status |",
				"| --- | --- | --- |",
				"| 1 | Done | Complete |",
				"",
			}, "\n"),
			wants: []string{"GSD autonomous start", "Status          complete", "All roadmap phases are already marked complete.", "/gsd debug <issue>"},
		},
		{
			name:    "unparseable roadmap",
			roadmap: "# Roadmap\n\nNo parseable phase table yet.\n",
			wants:   []string{"GSD autonomous start", "Status          blocked", "ROADMAP.md exists"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace := t.TempDir()
			planning := filepath.Join(workspace, ".planning")
			if err := os.MkdirAll(planning, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(planning, "ROADMAP.md"), []byte(tt.roadmap), 0o644); err != nil {
				t.Fatal(err)
			}
			cfg := pluginpkg.NewManagerConfig(t.TempDir())
			cfg.BundledRoot = repoPluginsRoot(t)
			manager := pluginpkg.NewPluginManagerWithConfig(cfg)
			_, failures := manager.DiscoverConfigured()
			if len(failures) > 0 {
				t.Fatalf("discover bundled plugins failures: %+v", failures)
			}
			reg := NewCommandRegistry(&CommandContext{CWD: workspace, PluginManager: manager})
			out, err := reg.Execute(`/gsd start`)
			if err != nil {
				t.Fatalf("execute /gsd start: %v", err)
			}
			if strings.Contains(out, "Status           failed") || strings.Contains(out, "exit status 1") {
				t.Fatalf("/gsd start should not fail for terminal planning states:\n%s", out)
			}
			for _, want := range tt.wants {
				if !strings.Contains(out, want) {
					t.Fatalf("output missing %q:\n%s", want, out)
				}
			}
		})
	}
}

// TestCommandRegistryGSDDebugWorksWhenRoadmapComplete verifies the behavior covered by command
// registry gsd debug works when roadmap complete.
func TestCommandRegistryGSDDebugWorksWhenRoadmapComplete(t *testing.T) {
	workspace := t.TempDir()
	planning := filepath.Join(workspace, ".planning")
	if err := os.MkdirAll(planning, 0o755); err != nil {
		t.Fatal(err)
	}
	roadmap := strings.Join([]string{
		"| Phase | Name | Status |",
		"| --- | --- | --- |",
		"| 1 | Done | Complete |",
		"",
	}, "\n")
	if err := os.WriteFile(filepath.Join(planning, "ROADMAP.md"), []byte(roadmap), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := pluginpkg.NewManagerConfig(t.TempDir())
	cfg.BundledRoot = repoPluginsRoot(t)
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	_, failures := manager.DiscoverConfigured()
	if len(failures) > 0 {
		t.Fatalf("discover bundled plugins failures: %+v", failures)
	}
	reg := NewCommandRegistry(&CommandContext{CWD: workspace, PluginManager: manager})
	out, err := reg.Execute(`/gsd debug "save button fails after complete roadmap"`)
	if err != nil {
		t.Fatalf("execute /gsd debug: %v", err)
	}
	for _, want := range []string{"GSD debug", "Roadmap complete true", "gsd-debugger", "gsd-debug-session-manager", "do not reopen"} {
		if !strings.Contains(out, want) {
			t.Fatalf("debug output missing %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(planning, "debug")); err != nil {
		t.Fatalf("expected debug directory to be created: %v", err)
	}
}

// TestCommandRegistryGSDDiscoveryCanCreateNewPlanningDirWhenPlanningExists verifies the
// behavior covered by command registry gsd discovery can create new planning dir when planning
// exists.
func TestCommandRegistryGSDDiscoveryCanCreateNewPlanningDirWhenPlanningExists(t *testing.T) {
	workspace := t.TempDir()
	cfg := pluginpkg.NewManagerConfig(t.TempDir())
	cfg.BundledRoot = repoPluginsRoot(t)
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	_, failures := manager.DiscoverConfigured()
	if len(failures) > 0 {
		t.Fatalf("discover bundled plugins failures: %+v", failures)
	}
	reg := NewCommandRegistry(&CommandContext{CWD: workspace, PluginManager: manager})

	if _, err := reg.Execute(`/gsd new auto=true "Build an old notes app"`); err != nil {
		t.Fatalf("create initial planning docs: %v", err)
	}
	choice, err := reg.Execute(`/gsd new "Build a team meal planner"`)
	if err != nil {
		t.Fatalf("start discovery: %v", err)
	}
	if !strings.Contains(choice, "planning_choice") || !strings.Contains(choice, "Update existing .planning documents") || !strings.Contains(choice, "Create a new planning directory") || !strings.Contains(choice, "Existing planning") {
		t.Fatalf("expected planning strategy prompt when .planning exists:\n%s", choice)
	}
	if _, err := reg.Execute(`/plugin run gsd {"action":"new_project_answer","answer":"Create a new planning directory"}`); err != nil {
		t.Fatalf("choose new planning directory: %v", err)
	}
	answers := []string{
		"A refreshed web app that helps teams plan meals and grocery lists together",
		"Busy families who need weekly meal planning and shopping coordination",
		"Validate weekly active planning and reduce missed grocery items for families",
		"TypeScript web app with local storage first and documented npm run test commands",
		"Single deployable app with clear UI, domain, persistence, and integration boundaries",
		"Use accessible reusable components with simple tokens for color, spacing, and states",
		"Create weekly meal plans; generate grocery lists; mark purchased items",
		"Persist meal plans locally; group grocery items by aisle; show clear validation errors",
		"Use local storage first and avoid paid external APIs for version one",
		"Run tests; complete a demo creating a plan and grocery list; update usage docs",
		"No unresolved risks for the first version right now",
	}
	var final string
	for _, answer := range answers {
		out, err := reg.Execute(`/plugin run gsd {"action":"new_project_answer","answer":` + strconv.Quote(answer) + `}`)
		if err != nil {
			t.Fatalf("answer discovery: %v", err)
		}
		final = out
	}
	if !strings.Contains(final, "100%") || !strings.Contains(final, "Created") {
		t.Fatalf("final discovery output should show completed progress and new docs:\n%s", final)
	}
	oldProjectBytes, err := os.ReadFile(filepath.Join(workspace, ".planning", "PROJECT.md"))
	if err != nil {
		t.Fatalf("read old PROJECT.md: %v", err)
	}
	if !strings.Contains(string(oldProjectBytes), "Build an old notes app") {
		t.Fatalf("existing .planning docs should remain unchanged:\n%s", string(oldProjectBytes))
	}
	newProjects, err := filepath.Glob(filepath.Join(workspace, ".planning-*", "PROJECT.md"))
	if err != nil || len(newProjects) != 1 {
		t.Fatalf("expected one new planning PROJECT.md, projects=%v err=%v", newProjects, err)
	}
	projectBytes, err := os.ReadFile(newProjects[0])
	if err != nil {
		t.Fatalf("read new PROJECT.md: %v", err)
	}
	if !strings.Contains(string(projectBytes), "Build a team meal planner") || strings.Contains(string(projectBytes), "Build an old notes app") {
		t.Fatalf("new planning docs should reflect finalized discovery objective:\n%s", string(projectBytes))
	}
	newPlanningDir := filepath.Dir(newProjects[0])
	for _, name := range []string{"BUSINESS_ANALYSIS.md", "SYSTEM_ENGINEERING.md", "ARCHITECTURE.md", "DESIGN_SYSTEM.md", filepath.Join("research", "PROJECT_RESEARCH.md")} {
		if _, err := os.Stat(filepath.Join(newPlanningDir, name)); err != nil {
			t.Fatalf("expected detailed planning artifact %s: %v", name, err)
		}
	}
}

// TestCommandRegistryGSDNormalizesPlanningDirCWD verifies the behavior covered by command
// registry gsd normalizes planning dir cwd.
func TestCommandRegistryGSDNormalizesPlanningDirCWD(t *testing.T) {
	workspace := t.TempDir()
	planning := filepath.Join(workspace, ".planning")
	if err := os.MkdirAll(planning, 0o755); err != nil {
		t.Fatalf("create planning dir: %v", err)
	}
	cfg := pluginpkg.NewManagerConfig(t.TempDir())
	cfg.BundledRoot = repoPluginsRoot(t)
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	_, failures := manager.DiscoverConfigured()
	if len(failures) > 0 {
		t.Fatalf("discover bundled plugins failures: %+v", failures)
	}
	reg := NewCommandRegistry(&CommandContext{CWD: planning, PluginManager: manager})

	out, err := reg.Execute(`/gsd new auto=true "Build a puzzle game"`)
	if err != nil {
		t.Fatalf("execute /gsd from .planning cwd: %v", err)
	}
	resolvedWorkspace, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		t.Fatalf("resolve workspace: %v", err)
	}
	resolvedPlanning, err := filepath.EvalSymlinks(planning)
	if err != nil {
		t.Fatalf("resolve planning: %v", err)
	}
	if !strings.Contains(out, "Workspace       "+resolvedWorkspace) || !strings.Contains(out, "Planning        "+resolvedPlanning) {
		t.Fatalf("GSD should normalize .planning cwd to project workspace:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(planning, ".planning")); !os.IsNotExist(err) {
		t.Fatalf("GSD should not create nested .planning directory, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(planning, "PROJECT.md")); err != nil {
		t.Fatalf("GSD should create PROJECT.md in existing .planning dir: %v", err)
	}
}

// TestCommandRegistryGSDExploreInitializesClonedCodebasePlanning verifies the behavior covered
// by command registry gsd explore initializes cloned codebase planning.
func TestCommandRegistryGSDExploreInitializesClonedCodebasePlanning(t *testing.T) {
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, "src", "app", "api", "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "README.md"), []byte("# Notes API\n\nA small app for capturing and searching developer notes.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "package.json"), []byte(`{"scripts":{"dev":"vite --host 0.0.0.0","test":"vitest run","build":"vite build"},"dependencies":{"@vitejs/plugin-react":"latest","react":"latest","vite":"latest","tailwindcss":"latest"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "src", "app", "api", "notes", "route.ts"), []byte("export async function GET() { return Response.json([]) }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "src", "app", "api", "notes", "route.test.ts"), []byte("test('notes', () => {})\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := pluginpkg.NewManagerConfig(t.TempDir())
	cfg.BundledRoot = repoPluginsRoot(t)
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	_, failures := manager.DiscoverConfigured()
	if len(failures) > 0 {
		t.Fatalf("discover bundled plugins failures: %+v", failures)
	}
	reg := NewCommandRegistry(&CommandContext{CWD: workspace, PluginManager: manager})

	out, err := reg.Execute(`/gsd explore`)
	if err != nil {
		t.Fatalf("execute /gsd explore: %v", err)
	}
	for _, want := range []string{"GSD codebase explore", "Codebase map", "Use cases", "Mapper agents", "gsd-codebase-mapper", "Frameworks", "Vite", "React", "Guide", "/gsd explore", "/gsd map"} {
		if !strings.Contains(out, want) {
			t.Fatalf("explore output missing %q:\n%s", want, out)
		}
	}
	pluginAliasOut, err := reg.Execute(`/plugin run gsd map`)
	if err != nil {
		t.Fatalf("execute /plugin run gsd map: %v", err)
	}
	if !strings.Contains(pluginAliasOut, "GSD codebase explore") || !strings.Contains(pluginAliasOut, "/gsd explore") {
		t.Fatalf("direct plugin map alias should render codebase explore guide:\n%s", pluginAliasOut)
	}
	for _, name := range []string{
		filepath.Join(".planning", "PROJECT.md"),
		filepath.Join(".planning", "REQUIREMENTS.md"),
		filepath.Join(".planning", "ROADMAP.md"),
		filepath.Join(".planning", "STATE.md"),
		filepath.Join(".planning", "USE_CASES.md"),
		filepath.Join(".planning", "codebase", "STACK.md"),
		filepath.Join(".planning", "codebase", "STRUCTURE.md"),
		filepath.Join(".planning", "codebase", "ARCHITECTURE.md"),
		filepath.Join(".planning", "codebase", "INTEGRATIONS.md"),
		filepath.Join(".planning", "codebase", "TESTING.md"),
		filepath.Join(".planning", "codebase", "CONVENTIONS.md"),
		filepath.Join(".planning", "codebase", "CONCERNS.md"),
		filepath.Join(".tastecode", "gsd", "codebase-map.json"),
	} {
		if _, err := os.Stat(filepath.Join(workspace, name)); err != nil {
			t.Fatalf("expected GSD explore to create %s: %v", name, err)
		}
	}
	useCases, err := os.ReadFile(filepath.Join(workspace, ".planning", "USE_CASES.md"))
	if err != nil {
		t.Fatalf("read USE_CASES.md: %v", err)
	}
	if !strings.Contains(string(useCases), "capturing and searching developer notes") || !strings.Contains(string(useCases), "route.ts") {
		t.Fatalf("USE_CASES.md should include README and route evidence:\n%s", string(useCases))
	}
}

// TestRenderGSDPluginOutputCompactsStatus verifies the behavior covered by render gsd plugin
// output compacts status.
func TestRenderGSDPluginOutputCompactsStatus(t *testing.T) {
	raw := `{
  "ok": true,
  "action": "autonomous_status",
  "run": {
    "run_id": "gsd-1",
    "status": "running",
    "current_phase": {"number": "1", "name": "Baseline", "status": "Todo"}
  },
  "state": {"Current Phase Directory": ".planning/phases/01-baseline"},
  "current_phase_state": {"artifacts": {"PLAN.md": true, "SUMMARY.md": false}}
}`
	got := renderGSDPluginOutput(raw)
	for _, want := range []string{"GSD status", "gsd-1", "1  Baseline", "PLAN.md", "present", "SUMMARY.md", "missing"} {
		if !strings.Contains(got, want) {
			t.Fatalf("rendered output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, `"current_phase_state"`) {
		t.Fatalf("rendered output should be compact, got raw JSON:\n%s", got)
	}
}

// TestRenderVideoPluginOutputCompactsReframe verifies the behavior covered by render video
// plugin output compacts reframe.
func TestRenderVideoPluginOutputCompactsReframe(t *testing.T) {
	raw := `{
  "ok": true,
  "action": "reframe",
  "status": "complete",
  "method": "opencv_subject_tracking",
  "input_path": "/tmp/in.mp4",
  "output_path": "/tmp/out.mp4",
  "target_width": 1080,
  "target_height": 1920,
  "source_width": 1920,
  "source_height": 1080,
  "frames_processed": 42,
  "detections": 7,
  "audio_copied": true,
  "report": "/tmp/REFRAME.md",
  "warnings": ["sample warning"]
}`
	got := renderVideoPluginOutput(raw)
	for _, want := range []string{"Video reframe", "opencv_subject_tracking", "/tmp/out.mp4", "1080x1920", "1920x1080", "Detections", "sample warning"} {
		if !strings.Contains(got, want) {
			t.Fatalf("rendered output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, `"output_path"`) {
		t.Fatalf("rendered output should be compact, got raw JSON:\n%s", got)
	}
}

// TestRenderVideoPluginOutputCompactsDemo verifies the behavior covered by render video plugin
// output compacts demo.
func TestRenderVideoPluginOutputCompactsDemo(t *testing.T) {
	raw := `{
  "ok": true,
  "action": "demo",
  "status": "complete",
  "method": "opencv_action_aware_tracking_zoom_fit",
  "input_path": "/tmp/desktop.mov",
  "output_path": "/tmp/demo.mp4",
  "target_width": 1080,
  "target_height": 1920,
  "subtitle_path": "/tmp/captions.srt",
  "subtitles_burned": true,
  "subtitle_track_muxed": true,
  "narration_path": "/tmp/narration.aiff",
  "audio_method": "macos_say",
  "audio_muxed": true,
  "report": "/tmp/DEMO.md",
  "warnings": ["caption style fallback"]
}`
	got := renderVideoPluginOutput(raw)
	for _, want := range []string{"Video app demo", "opencv_action_aware_tracking_zoom_fit", "/tmp/demo.mp4", "1080x1920", "/tmp/captions.srt", "Subtitle track", "macos_say", "/tmp/DEMO.md", "caption style fallback"} {
		if !strings.Contains(got, want) {
			t.Fatalf("rendered output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, `"output_path"`) {
		t.Fatalf("rendered output should be compact, got raw JSON:\n%s", got)
	}
}

// repoPluginsRoot implements the repo plugins root operation.
func repoPluginsRoot(t *testing.T) string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs(filepath.Join(cwd, "..", "..", "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		t.Fatalf("plugins root not found at %s: %v", root, err)
	}
	return root
}

// pluginManagerWithEchoTool implements the plugin manager with echo tool operation.
func pluginManagerWithEchoTool(t *testing.T, workspace string, pluginName string, toolName string) *pluginpkg.PluginManager {
	t.Helper()
	root := t.TempDir()
	script := filepath.Join(root, "tool.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '{\"workspace\":\"%s\",\"input\":' \"$TASTECODE_WORKSPACE\"\ncat\nprintf '}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	manager := pluginpkg.NewPluginManager()
	pluginID := pluginName + "@external"
	err := manager.Register(&pluginpkg.RegisteredPlugin{
		Metadata: pluginpkg.PluginMetadata{
			ID:      pluginID,
			Name:    pluginName,
			Version: "1.0.0",
			Kind:    pluginpkg.External,
			Root:    root,
		},
		Tools: []*pluginpkg.PluginTool{{
			PluginID:    pluginID,
			PluginName:  pluginName,
			Name:        toolName,
			Description: "echo tool",
			InputSchema: []byte(`{"type":"object"}`),
			Command:     script,
			Permission:  pluginpkg.WorkspaceWrite,
			Root:        root,
		}},
		Active: true,
		State:  pluginpkg.PluginStateHealthy,
	})
	if err != nil {
		t.Fatalf("register plugin: %v", err)
	}
	return manager
}

// TestCommandRegistryPluginInstallUninstall verifies the behavior covered by command registry
// plugin install uninstall.
func TestCommandRegistryPluginInstallUninstall(t *testing.T) {
	tmp := t.TempDir()
	sourceRoot := filepath.Join(tmp, "source", "demo")
	if err := os.MkdirAll(sourceRoot, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceRoot, "plugin.json"), []byte(`{"name":"demo","version":"1.0.0","description":"demo"}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := pluginpkg.NewManagerConfig(tmp)
	cfg.InstallRoot = filepath.Join(tmp, "installed")
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	persisted := map[string]bool{}
	reg := NewCommandRegistry(&CommandContext{
		PluginManager: manager,
		PersistPluginState: func(pluginID string, enabled bool) error {
			persisted[pluginID] = enabled
			return nil
		},
	})

	installed, err := reg.Execute("/plugin install " + sourceRoot)
	if err != nil {
		t.Fatalf("execute /plugin install: %v", err)
	}
	if !strings.Contains(installed, "installed demo@external") || !strings.Contains(installed, "disabled") {
		t.Fatalf("unexpected install output:\n%s", installed)
	}
	if persisted["demo@external"] {
		t.Fatalf("installed plugin should persist disabled by default: %+v", persisted)
	}

	list, err := reg.Execute("/plugin list")
	if err != nil {
		t.Fatalf("execute /plugin list: %v", err)
	}
	if !strings.Contains(list, "demo@external") {
		t.Fatalf("installed plugin should appear in list:\n%s", list)
	}

	uninstalled, err := reg.Execute("/plugin uninstall demo")
	if err != nil {
		t.Fatalf("execute /plugin uninstall: %v", err)
	}
	if !strings.Contains(uninstalled, "uninstalled demo@external") {
		t.Fatalf("unexpected uninstall output:\n%s", uninstalled)
	}
	if persisted["demo@external"] {
		t.Fatalf("uninstalled plugin should persist disabled: %+v", persisted)
	}
	if _, err := os.Stat(filepath.Join(cfg.InstallRoot, "demo")); !os.IsNotExist(err) {
		t.Fatalf("installed plugin directory should be removed, err=%v", err)
	}
}

// TestCommandRegistryPluginUpdate verifies the behavior covered by command registry plugin update.
func TestCommandRegistryPluginUpdate(t *testing.T) {
	tmp := t.TempDir()
	v1Root := filepath.Join(tmp, "source", "v1", "demo")
	v2Root := filepath.Join(tmp, "source", "v2", "demo")
	if err := os.MkdirAll(v1Root, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(v2Root, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v1Root, "plugin.json"), []byte(`{"name":"demo","version":"1.0.0","description":"demo"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v2Root, "plugin.json"), []byte(`{"name":"demo","version":"2.0.0","description":"demo"}`), 0644); err != nil {
		t.Fatal(err)
	}
	registryPath := filepath.Join(tmp, "registry.json")
	if err := os.WriteFile(registryPath, []byte(fmt.Sprintf(`{"plugins":[{"id":"demo@external","path":%q}]}`, v2Root)), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := pluginpkg.NewManagerConfig(tmp)
	cfg.InstallRoot = filepath.Join(tmp, "installed")
	cfg.RegistryPath = registryPath
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	if _, err := manager.InstallFromPath(v1Root); err != nil {
		t.Fatalf("install v1: %v", err)
	}
	if _, err := manager.Enable("demo"); err != nil {
		t.Fatalf("enable v1: %v", err)
	}
	persisted := map[string]bool{}
	reg := NewCommandRegistry(&CommandContext{
		PluginManager: manager,
		PersistPluginState: func(pluginID string, enabled bool) error {
			persisted[pluginID] = enabled
			return nil
		},
	})

	updated, err := reg.Execute("/plugin update demo")
	if err != nil {
		t.Fatalf("execute /plugin update: %v", err)
	}
	if !strings.Contains(updated, "updated demo@external") || !strings.Contains(updated, "2.0.0") || !strings.Contains(updated, "enabled") {
		t.Fatalf("unexpected update output:\n%s", updated)
	}
	if !persisted["demo@external"] {
		t.Fatalf("plugin update should persist enabled state: %+v", persisted)
	}
}

// TestCommandRegistryTasksUsesRuntimeTaskTools verifies the behavior covered by command
// registry tasks uses runtime task tools.
func TestCommandRegistryTasksUsesRuntimeTaskTools(t *testing.T) {
	reg := NewCommandRegistry(&CommandContext{CWD: t.TempDir()})
	prompt := "write migration test " + strconv.FormatInt(int64(os.Getpid()), 10)

	created, err := reg.Execute("/tasks create " + prompt)
	if err != nil {
		t.Fatalf("execute /tasks create: %v", err)
	}
	if !strings.Contains(created, "Created task:") || !strings.Contains(created, prompt) {
		t.Fatalf("unexpected create output:\n%s", created)
	}

	taskID := extractTaskIDFromCommandOutput(t, created)
	listed, err := reg.Execute("/tasks list")
	if err != nil {
		t.Fatalf("execute /tasks list: %v", err)
	}
	if !strings.Contains(listed, taskID) || !strings.Contains(listed, prompt) {
		t.Fatalf("list output missing created task:\n%s", listed)
	}

	got, err := reg.Execute("/tasks get " + taskID)
	if err != nil {
		t.Fatalf("execute /tasks get: %v", err)
	}
	if !strings.Contains(got, "Task:") || !strings.Contains(got, taskID) {
		t.Fatalf("unexpected get output:\n%s", got)
	}

	stopped, err := reg.Execute("/tasks stop " + taskID)
	if err != nil {
		t.Fatalf("execute /tasks stop: %v", err)
	}
	if !strings.Contains(stopped, "Stopped task:") || !strings.Contains(stopped, "stopped") {
		t.Fatalf("unexpected stop output:\n%s", stopped)
	}
}

// TestCommandRegistryAutonomousStartsCoworkTeam verifies the behavior covered by command
// registry autonomous starts cowork team.
func TestCommandRegistryAutonomousStartsCoworkTeam(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	restore := toolspkg.InstallAgentJobRunner(func(_ *toolspkg.AgentStore, job *toolspkg.AgentJob) error {
		job.Result = "done"
		return nil
	})
	defer restore()

	reg := NewCommandRegistry(&CommandContext{CWD: tmp})
	out, err := reg.Execute("/autonomous start finish migration --provider openai --base-url http://localhost:8080/v1 --model gpt-test")
	if err != nil {
		t.Fatalf("execute /autonomous: %v", err)
	}
	if !strings.Contains(out, "Autonomous cowork mode") || !strings.Contains(out, "Coworker lanes") || !strings.Contains(out, "/autonomous status") {
		t.Fatalf("unexpected autonomous output:\n%s", out)
	}
	if !strings.Contains(out, "model=gpt-test") || !strings.Contains(out, "provider=openai") || !strings.Contains(out, "url=http://localhost:8080/v1") {
		t.Fatalf("autonomous output should show provider routing:\n%s", out)
	}
}

// TestCommandRegistryAutomationStartsRoadmapRun verifies the behavior covered by command
// registry automation starts roadmap run.
func TestCommandRegistryAutomationStartsRoadmapRun(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	restore := toolspkg.InstallAgentJobRunner(func(_ *toolspkg.AgentStore, job *toolspkg.AgentJob) error {
		job.Result = "done"
		return nil
	})
	defer restore()
	planning := filepath.Join(tmp, ".planning")
	if err := os.MkdirAll(planning, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(planning, "ROADMAP.md"), []byte(`| Phase | Name | Status |
| --- | --- | --- |
| 1 | Done | Complete |
| 2 | Automation integration | Not started |
`), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := NewCommandRegistry(&CommandContext{CWD: tmp})
	out, err := reg.Execute("/automation")
	if err != nil {
		t.Fatalf("execute /automation: %v", err)
	}
	if !strings.Contains(out, "Automation mode") || !strings.Contains(out, "Automation integration") || !strings.Contains(out, "/automation status") {
		t.Fatalf("unexpected automation output:\n%s", out)
	}
	if !strings.Contains(out, ".tastecode/automation") {
		t.Fatalf("automation output should show state path:\n%s", out)
	}
}

// TestCommandRegistryAutomationHelpIsSimple verifies the behavior covered by command registry
// automation help is simple.
func TestCommandRegistryAutomationHelpIsSimple(t *testing.T) {
	reg := NewCommandRegistry(&CommandContext{CWD: t.TempDir()})
	out, err := reg.Execute("/automation help")
	if err != nil {
		t.Fatalf("execute /automation help: %v", err)
	}
	if !strings.Contains(out, "Usage: /automation") || strings.Contains(out, "--from") || strings.Contains(out, "--provider") {
		t.Fatalf("automation help should expose simple user workflow:\n%s", out)
	}
}

// TestCommandRegistryAgentsListsTaskBackedWork verifies the behavior covered by command
// registry agents lists task backed work.
func TestCommandRegistryAgentsListsTaskBackedWork(t *testing.T) {
	reg := NewCommandRegistry(&CommandContext{CWD: t.TempDir()})
	prompt := "agent slash test " + strconv.FormatInt(int64(os.Getpid()), 10)
	created, err := reg.Execute("/tasks create " + prompt)
	if err != nil {
		t.Fatalf("execute /tasks create: %v", err)
	}
	taskID := extractTaskIDFromCommandOutput(t, created)

	out, err := reg.Execute("/agents list")
	if err != nil {
		t.Fatalf("execute /agents list: %v", err)
	}
	if !strings.Contains(out, "Agents and task-backed work") || !strings.Contains(out, taskID) || !strings.Contains(out, prompt) {
		t.Fatalf("agents list missing task-backed work:\n%s", out)
	}

	detail, err := reg.Execute("/agents task " + taskID)
	if err != nil {
		t.Fatalf("execute /agents task: %v", err)
	}
	if !strings.Contains(detail, "Agent task:") || !strings.Contains(detail, taskID) {
		t.Fatalf("agents task missing detail:\n%s", detail)
	}
}

// TestCommandRegistryPlanCreatesTaskBackedPrompt verifies the behavior covered by command
// registry plan creates task backed prompt.
func TestCommandRegistryPlanCreatesTaskBackedPrompt(t *testing.T) {
	tmp := t.TempDir()
	reg := NewCommandRegistry(&CommandContext{CWD: tmp})
	out, err := reg.Execute("/plan migrate slash command depth")
	if err != nil {
		t.Fatalf("execute /plan: %v", err)
	}
	for _, want := range []string{"Created planning task:", "plan: migrate slash command depth", "Plan the following work", "Persistent plan artifact:"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/plan output missing %q:\n%s", want, out)
		}
	}
	matches, err := filepath.Glob(filepath.Join(tmp, ".planning", "*-migrate-slash-command-depth.md"))
	if err != nil {
		t.Fatalf("glob plan artifacts: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one plan artifact, got %#v", matches)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read plan artifact: %v", err)
	}
	content := string(data)
	for _, want := range []string{"# Plan: migrate slash command depth", "## Metadata", "## Planning Prompt", "Plan the following work", "## Plan Draft"} {
		if !strings.Contains(content, want) {
			t.Fatalf("plan artifact missing %q:\n%s", want, content)
		}
	}
}

// TestCommandRegistryPlanOnOffStatus verifies the behavior covered by command registry plan on
// off status.
func TestCommandRegistryPlanOnOffStatus(t *testing.T) {
	tmp := t.TempDir()
	cfg := &config.RuntimeFeatureConfig{}
	reg := NewCommandRegistry(&CommandContext{
		CWD:            tmp,
		Config:         cfg,
		PermissionMode: runtime.PermissionDangerFull,
	})

	on, err := reg.Execute("/plan on")
	if err != nil {
		t.Fatalf("execute /plan on: %v", err)
	}
	for _, want := range []string{"Plan mode", "Status           on", "Permission mode  readonly", "Restore mode     danger_full_access"} {
		if !strings.Contains(on, want) {
			t.Fatalf("/plan on output missing %q:\n%s", want, on)
		}
	}
	if !cfg.PlanMode.Enabled || cfg.PermissionMode == nil || *cfg.PermissionMode != config.PermissionReadOnly {
		t.Fatalf("config should be updated after /plan on: %+v", cfg)
	}

	status, err := reg.Execute("/plan status")
	if err != nil {
		t.Fatalf("execute /plan status: %v", err)
	}
	if !strings.Contains(status, "Status           on") {
		t.Fatalf("/plan status should show enabled state:\n%s", status)
	}

	off, err := reg.Execute("/plan off")
	if err != nil {
		t.Fatalf("execute /plan off: %v", err)
	}
	for _, want := range []string{"Plan mode", "Status           off", "Permission mode  danger_full_access"} {
		if !strings.Contains(off, want) {
			t.Fatalf("/plan off output missing %q:\n%s", want, off)
		}
	}
	if cfg.PlanMode.Enabled || cfg.PermissionMode == nil || *cfg.PermissionMode != config.PermissionDangerFullAccess {
		t.Fatalf("config should be restored after /plan off: %+v", cfg)
	}
}

// TestCommandRegistryReviewCreatesTaskFromGitDiff verifies the behavior covered by command
// registry review creates task from git diff.
func TestCommandRegistryReviewCreatesTaskFromGitDiff(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	runGit(t, tmp, "init")
	runGit(t, tmp, "config", "user.email", "test@example.com")
	runGit(t, tmp, "config", "user.name", "TasteCode Test")
	path := filepath.Join(tmp, "README.md")
	if err := os.WriteFile(path, []byte("hello\n"), 0644); err != nil {
		t.Fatalf("write initial file: %v", err)
	}
	runGit(t, tmp, "add", "README.md")
	runGit(t, tmp, "commit", "-m", "initial")
	if err := os.WriteFile(path, []byte("hello\nworld\n"), 0644); err != nil {
		t.Fatalf("write changed file: %v", err)
	}

	reg := NewCommandRegistry(&CommandContext{CWD: tmp})
	out, err := reg.Execute("/review README.md")
	if err != nil {
		t.Fatalf("execute /review: %v", err)
	}
	for _, want := range []string{"Created review task:", "review: README.md", "Review the following git diff"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/review output missing %q:\n%s", want, out)
		}
	}
}

// TestCommandRegistryResumeUsesActiveSessionLoader verifies the behavior covered by command
// registry resume uses active session loader.
func TestCommandRegistryResumeUsesActiveSessionLoader(t *testing.T) {
	loaded := session.New()
	loaded.SessionID = "session-loaded"
	loaded.Title = "Loaded Title"
	loaded.Model = "saved-model"
	branch := "feature/resume"
	loaded.ForkInfo = &session.SessionFork{ParentSessionID: "session-parent", BranchName: &branch}
	loaded.RecordCompaction("Summarized prior work", 3)
	loaded.Messages = []types.ConversationMessage{
		types.NewUserText("loaded prompt"),
		types.NewAssistantWithUsage(
			[]types.ContentBlock{types.NewTextBlock("loaded response")},
			&types.TokenUsage{InputTokens: 10, OutputTokens: 5, TotalTokens: 15},
		),
	}
	called := false
	reg := NewCommandRegistry(&CommandContext{
		ModelName: "fallback-model",
		LoadSession: func(reference string) (*session.Session, string, error) {
			called = true
			if reference != "recent" {
				t.Fatalf("reference = %q, want recent", reference)
			}
			return loaded, "/tmp/session-loaded.jsonl", nil
		},
	})

	out, err := reg.Execute("/resume recent")
	if err != nil {
		t.Fatalf("execute /resume: %v", err)
	}
	if !called {
		t.Fatalf("expected LoadSession to be called")
	}
	for _, want := range []string{
		"Loaded session",
		"Session          session-loaded",
		"Title            Loaded Title",
		"Model            saved-model",
		"Autosave         /tmp/session-loaded.jsonl",
		"Messages         2",
		"Parent           session-parent",
		"Branch           feature/resume",
		"Compaction       count=1 removed=3",
		"Compact summary  Summarized prior work",
		"Usage            input=10 output=5 total=15 turns=1",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("/resume output missing %q:\n%s", want, out)
		}
	}
}

// TestCommandRegistryResumeUsesLegacySessionControl verifies the behavior covered by command
// registry resume uses legacy session control.
func TestCommandRegistryResumeUsesLegacySessionControl(t *testing.T) {
	legacy := &runtime.SessionData{
		ID:    "legacy-session",
		Title: "Legacy Title",
		Messages: []runtime.SessionMessage{
			{Role: "user", Content: "hello"},
			{Role: "assistant", Content: "hi"},
		},
		CumulativeUsage: &runtime.CumulativeUsage{
			InputTokens:  12,
			OutputTokens: 4,
			TotalTokens:  16,
		},
	}
	tmp := t.TempDir()
	store, err := runtime.NewSessionStore(tmp)
	if err != nil {
		t.Fatalf("NewSessionStore: %v", err)
	}
	if err := store.Save(legacy); err != nil {
		t.Fatalf("Save: %v", err)
	}
	sc := runtime.NewSessionControl(store)
	reg := NewCommandRegistry(&CommandContext{SessionControl: sc})

	out, err := reg.Execute("/resume legacy-session")
	if err != nil {
		t.Fatalf("execute legacy resume: %v", err)
	}
	for _, want := range []string{
		"Loaded session",
		"Session          legacy-session",
		"Title            Legacy Title",
		"Messages         2",
		"Usage            input=12 output=4 total=16",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("legacy /resume output missing %q:\n%s", want, out)
		}
	}
}

// TestCommandRegistrySessionListAndForkUseManagedCallbacks verifies the behavior covered by
// command registry session list and fork use managed callbacks.
func TestCommandRegistrySessionListAndForkUseManagedCallbacks(t *testing.T) {
	branch := "feature/session-fork"
	parent := "session-parent"
	forked := session.New()
	forked.SessionID = "session-forked"
	forked.Messages = []types.ConversationMessage{types.NewUserText("fork me")}
	forked.ForkInfo = &session.SessionFork{ParentSessionID: parent, BranchName: &branch}
	listCalled := false
	forkCalled := false
	reg := NewCommandRegistry(&CommandContext{
		ListSessions: func() ([]session.ManagedSessionSummary, error) {
			listCalled = true
			return []session.ManagedSessionSummary{
				{
					ID:              parent,
					Path:            "/tmp/session-parent.jsonl",
					MessageCount:    3,
					ParentSessionID: nil,
				},
				{
					ID:              forked.SessionID,
					Path:            "/tmp/session-forked.jsonl",
					MessageCount:    1,
					ParentSessionID: &parent,
					BranchName:      &branch,
				},
			}, nil
		},
		ForkSession: func(branchName string) (*session.Session, string, error) {
			forkCalled = true
			if branchName != branch {
				t.Fatalf("branchName = %q, want %q", branchName, branch)
			}
			return forked, "/tmp/session-forked.jsonl", nil
		},
	})

	out, err := reg.Execute("/session list")
	if err != nil {
		t.Fatalf("execute /session list: %v", err)
	}
	if !listCalled {
		t.Fatal("expected ListSessions callback")
	}
	for _, want := range []string{"Sessions:", parent, "messages=3", forked.SessionID, "branch=feature/session-fork", "parent=session-parent"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/session list missing %q:\n%s", want, out)
		}
	}

	out, err = reg.Execute("/session fork " + branch)
	if err != nil {
		t.Fatalf("execute /session fork: %v", err)
	}
	if !forkCalled {
		t.Fatal("expected ForkSession callback")
	}
	for _, want := range []string{"Forked session session-forked", "Autosave: /tmp/session-forked.jsonl", "Parent: session-parent", "Messages: 1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/session fork missing %q:\n%s", want, out)
		}
	}
}

// TestCommandRegistrySummaryUsesActiveSession verifies the behavior covered by command
// registry summary uses active session.
func TestCommandRegistrySummaryUsesActiveSession(t *testing.T) {
	sess := session.New()
	sess.Title = "Summary Test"
	sess.Model = "test-model"
	sess.Messages = []types.ConversationMessage{
		types.NewSystem([]types.ContentBlock{types.NewTextBlock("system instructions")}),
		types.NewUserText("please explain the change"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("here is the explanation")}),
		types.NewToolResult("tool-1", "bash", "ok", false),
	}
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
	})

	out, err := reg.Execute("/summary")
	if err != nil {
		t.Fatalf("execute /summary: %v", err)
	}
	for _, want := range []string{"Session summary:", "Summary Test", "Messages:   4", "user=1 assistant=1 tool=1 system=1", "please explain the change", "here is the explanation"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/summary output missing %q:\n%s", want, out)
		}
	}
}

// TestCommandRegistryHooksShowsConfiguredHooks verifies the behavior covered by command
// registry hooks shows configured hooks.
func TestCommandRegistryHooksShowsConfiguredHooks(t *testing.T) {
	cfg := &config.RuntimeFeatureConfig{
		Hooks: config.RuntimeHookConfig{
			PreToolUse:         []string{"echo pre"},
			PostToolUse:        []string{"echo post"},
			PostToolUseFailure: []string{"echo failure"},
		},
	}
	reg := NewCommandRegistry(&CommandContext{Config: cfg})

	out, err := reg.Execute("/hooks")
	if err != nil {
		t.Fatalf("execute /hooks: %v", err)
	}
	for _, want := range []string{"pre_tool_use (1)", "echo pre", "post_tool_use (1)", "echo post", "post_tool_use_failure (1)", "echo failure"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/hooks missing %q:\n%s", want, out)
		}
	}

	pre, err := reg.Execute("/hooks pre")
	if err != nil {
		t.Fatalf("execute /hooks pre: %v", err)
	}
	if !strings.Contains(pre, "echo pre") || strings.Contains(pre, "echo post") {
		t.Fatalf("/hooks pre should only show pre hooks:\n%s", pre)
	}
}

// TestCommandRegistryLSPListDiagnosticsAndRestart verifies the behavior covered by command
// registry lsp list diagnostics and restart.
func TestCommandRegistryLSPListDiagnosticsAndRestart(t *testing.T) {
	registry := runtime.GetLspRegistry()
	registry.Disconnect("go")
	registry.Disconnect("rust")
	defer registry.Disconnect("go")
	defer registry.Disconnect("rust")
	defer runtime.CloseLiveLSPClients()

	registry.RegisterWithCommandArgs("go", lsp.LspServerStatusConnected, strPtr(t.TempDir()), []string{"diagnostics"}, "gopls", []string{"serve"})
	registry.Register("rust", lsp.LspServerStatusConnected, nil, []string{"diagnostics"})
	source := "rust-analyzer"
	path := filepath.Join(t.TempDir(), "main.rs")
	if err := registry.AddDiagnostics("rust", []lsp.LspDiagnostic{{
		Path:      path,
		Line:      7,
		Character: 3,
		Severity:  "warning",
		Message:   "unused variable",
		Source:    &source,
	}}); err != nil {
		t.Fatalf("AddDiagnostics: %v", err)
	}

	reg := NewCommandRegistry(&CommandContext{CWD: t.TempDir()})
	out, err := reg.Execute("/lsp list")
	if err != nil {
		t.Fatalf("execute /lsp list: %v", err)
	}
	for _, want := range []string{"LSP servers", "go", "Status         connected", "Command        gopls serve", "Diagnostics    1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/lsp list missing %q:\n%s", want, out)
		}
	}

	out, err = reg.Execute("/diagnostics " + path)
	if err != nil {
		t.Fatalf("execute /diagnostics: %v", err)
	}
	for _, want := range []string{"LSP diagnostics for " + path, "Count            1", "warning", "unused variable", "rust-analyzer"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/diagnostics missing %q:\n%s", want, out)
		}
	}

	out, err = reg.Execute("/lsp restart rust")
	if err != nil {
		t.Fatalf("execute /lsp restart: %v", err)
	}
	if !strings.Contains(out, "reset rust") {
		t.Fatalf("unexpected /lsp restart output:\n%s", out)
	}
	if got := len(registry.GetDiagnostics(path)); got != 0 {
		t.Fatalf("diagnostics after restart = %d, want 0", got)
	}
}

// extractTaskIDFromCommandOutput implements the extract task id from command output operation.
func extractTaskIDFromCommandOutput(t *testing.T, output string) string {
	t.Helper()
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ID:") {
			id := strings.TrimSpace(strings.TrimPrefix(line, "ID:"))
			if id != "" {
				return id
			}
		}
	}
	t.Fatalf("task ID not found in output:\n%s", output)
	return ""
}

// runGit implements the run git operation.
func runGit(t *testing.T, cwd string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = cwd
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(output))
	}
}

// TestMCPCommandHelperProcess verifies the behavior covered by mcp command helper process.
func TestMCPCommandHelperProcess(t *testing.T) {
	if os.Getenv("TASTECODE_COMMANDS_MCP_HELPER") != "1" {
		return
	}
	if err := runMCPCommandHelper(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(0)
}

// runMCPCommandHelper implements the run mcp command helper operation.
func runMCPCommandHelper(in io.Reader, out io.Writer) error {
	reader := bufio.NewReader(in)
	for {
		payload, err := readMCPCommandHelperPayload(reader)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		var request struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      interface{}     `json:"id,omitempty"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params,omitempty"`
		}
		if err := json.Unmarshal(payload, &request); err != nil {
			return err
		}
		if request.ID == nil {
			continue
		}
		result := map[string]interface{}{}
		switch request.Method {
		case "initialize":
			result = map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}, "resources": map[string]interface{}{}},
				"serverInfo":      map[string]interface{}{"name": "helper", "version": "0.1.0"},
			}
		case "tools/list":
			result = map[string]interface{}{
				"tools": []map[string]interface{}{{
					"name":        "echo",
					"description": "Echoes text",
					"inputSchema": map[string]interface{}{"type": "object"},
				}},
			}
		case "resources/list":
			result = map[string]interface{}{
				"resources": []map[string]interface{}{{
					"uri":         "github://repo/example",
					"name":        "example",
					"description": "Example repository",
					"mimeType":    "application/json",
				}},
			}
		default:
			result = map[string]interface{}{}
		}
		response := map[string]interface{}{
			"jsonrpc": "2.0",
			"id":      request.ID,
			"result":  result,
		}
		if err := writeMCPCommandHelperPayload(out, response); err != nil {
			return err
		}
	}
}

// readMCPCommandHelperPayload implements the read mcp command helper payload operation.
func readMCPCommandHelperPayload(reader *bufio.Reader) ([]byte, error) {
	length := 0
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			break
		}
		key, value, ok := strings.Cut(trimmed, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "content-length") {
			continue
		}
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return nil, err
		}
		length = parsed
	}
	if length <= 0 {
		return nil, fmt.Errorf("missing content-length")
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(reader, payload); err != nil {
		return nil, err
	}
	return payload, nil
}

// writeMCPCommandHelperPayload implements the write mcp command helper payload operation.
func writeMCPCommandHelperPayload(out io.Writer, value interface{}) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Content-Length: %d\r\n\r\n%s", len(payload), payload)
	return err
}

// TestGenerateCommitMessageFromGitDiffForCommitCommand verifies the behavior covered by
// generate commit message from git diff for commit command.
func TestGenerateCommitMessageFromGitDiffForCommitCommand(t *testing.T) {
	diff := `diff --git a/internal/commands/slash_commands.go b/internal/commands/slash_commands.go
index 1111111..2222222 100644
--- a/internal/commands/slash_commands.go
+++ b/internal/commands/slash_commands.go
@@ -1,2 +1,3 @@
 // CommandRegistry.handleCommit implements the handle commit operation for the CommandRegistry
 // receiver.
 func (r *CommandRegistry) handleCommit(args string, ctx *CommandContext) (string, error) {
+	commitMsg = generateCommitMessageFromGitDiff(diff, nameStatus)
 }
`
	got := generateCommitMessageFromGitDiff(diff, "M\tinternal/commands/slash_commands.go\n")
	want := "chore(commands): generate commit messages from git diff"
	if got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}
}

// TestCommandRegistryCommitAutoGeneratesMessageFromDiff verifies the behavior covered by
// command registry commit auto generates message from diff.
func TestCommandRegistryCommitAutoGeneratesMessageFromDiff(t *testing.T) {
	workspace := t.TempDir()
	runGit(t, workspace, "init")
	runGit(t, workspace, "config", "user.email", "test@example.com")
	runGit(t, workspace, "config", "user.name", "Test User")
	if err := os.MkdirAll(filepath.Join(workspace, "internal", "commands"), 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(workspace, "internal", "commands", "slash_commands.go")
	if err := os.WriteFile(filePath, []byte("package commands\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, workspace, "add", ".")
	runGit(t, workspace, "commit", "-m", "chore: initial")
	if err := os.WriteFile(filePath, []byte("package commands\n\nfunc handleCommit() {}\nfunc generateCommitMessageFromGitDiff() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := NewCommandRegistry(&CommandContext{CWD: workspace})
	out, err := reg.Execute("/commit")
	if err != nil {
		t.Fatalf("execute /commit: %v", err)
	}
	want := "Committed: chore(commands): generate commit messages from git diff"
	if !strings.Contains(out, want) {
		t.Fatalf("commit output missing %q:\n%s", want, out)
	}
	cmd := exec.Command("git", "log", "-1", "--pretty=%s")
	cmd.Dir = workspace
	log, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git log: %v\n%s", err, string(log))
	}
	if strings.TrimSpace(string(log)) != "chore(commands): generate commit messages from git diff" {
		t.Fatalf("commit subject = %q", strings.TrimSpace(string(log)))
	}
}

// TestCommandRegistryVoiceShortcutExecutesVoicePluginTool verifies the behavior covered by
// command registry voice shortcut executes voice plugin tool.
func TestCommandRegistryVoiceShortcutExecutesVoicePluginTool(t *testing.T) {
	tmp := t.TempDir()
	manager := pluginManagerWithEchoTool(t, tmp, "voice", "voice")
	reg := NewCommandRegistry(&CommandContext{CWD: tmp, PluginManager: manager})

	out, err := reg.Execute(`/voice build profile=full install=false`)
	if err != nil {
		t.Fatalf("execute /voice: %v", err)
	}
	for _, want := range []string{`"action": "build"`, `"profile": "full"`, `"install": false`} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

// TestCommandRegistryVoiceShortcutFriendlyAliases verifies the behavior covered by command
// registry voice shortcut friendly aliases.
func TestCommandRegistryVoiceShortcutFriendlyAliases(t *testing.T) {
	tests := map[string][]string{
		`/voice plan "dub the launch video"`:      {`"action": "plan"`, `"objective": "dub the launch video"`},
		`/voice build full`:                       {`"action": "build"`, `"profile": "full"`},
		`/voice tts "hello world" voice=Allison`:  {`"action": "tts"`, `"text": "hello world"`, `"voice": "Allison"`},
		`/voice stt audio.mp3 language=auto`:      {`"action": "stt"`, `"input_path": "audio.mp3"`, `"language": "auto"`},
		`/voice dub movie.mp4 target_language=en`: {`"action": "dub"`, `"input_path": "movie.mp4"`, `"target_language": "en"`},
		`/voice youtube https://youtu.be/demo`:    {`"action": "youtube"`, `"url": "https://youtu.be/demo"`},
		`/voice workflow dub-video`:               {`"action": "run"`, `"name": "dub-video"`},
	}
	for input, wants := range tests {
		t.Run(input, func(t *testing.T) {
			tmp := t.TempDir()
			manager := pluginManagerWithEchoTool(t, tmp, "voice", "voice")
			reg := NewCommandRegistry(&CommandContext{CWD: tmp, PluginManager: manager})
			out, err := reg.Execute(input)
			if err != nil {
				t.Fatalf("execute %s: %v", input, err)
			}
			for _, want := range wants {
				if !strings.Contains(out, want) {
					t.Fatalf("output missing %q:\n%s", want, out)
				}
			}
		})
	}
}

// TestCommandRegistryVoiceShortcutUsesBundledPluginEndToEnd verifies the behavior covered by
// command registry voice shortcut uses bundled plugin end to end.
func TestCommandRegistryVoiceShortcutUsesBundledPluginEndToEnd(t *testing.T) {
	workspace := t.TempDir()
	cfg := pluginpkg.NewManagerConfig(t.TempDir())
	cfg.BundledRoot = repoPluginsRoot(t)
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	_, failures := manager.DiscoverConfigured()
	if len(failures) > 0 {
		t.Fatalf("discover bundled plugins failures: %+v", failures)
	}
	reg := NewCommandRegistry(&CommandContext{CWD: workspace, PluginManager: manager})

	list, err := reg.Execute(`/voice list`)
	if err != nil {
		t.Fatalf("execute /voice list: %v", err)
	}
	if !strings.Contains(list, "Plugin tool: voice") || !strings.Contains(list, "speech-to-text") || !strings.Contains(list, "workflow_count") {
		t.Fatalf("unexpected bundled voice list output:\n%s", list)
	}
	build, err := reg.Execute(`/voice build profile=core`)
	if err != nil {
		t.Fatalf("execute /voice build: %v", err)
	}
	for _, want := range []string{"Plugin tool: voice", "\"action\": \"build\"", "\"profile\": \"core\"", "requirements-voice.txt", "BUILD_MANIFEST.json"} {
		if !strings.Contains(build, want) {
			t.Fatalf("unexpected bundled voice build output missing %q:\n%s", want, build)
		}
	}
}

// TestAutoByTastePayloadStatus verifies the behavior covered by AutoByTaste payload status.
func TestAutoByTastePayloadStatus(t *testing.T) {
	payload, err := AutoByTastePayloadFromText("status")
	if err != nil {
		t.Fatalf("payload: %v", err)
	}
	if !strings.Contains(payload, `"action":"status"`) {
		t.Fatalf("payload = %s", payload)
	}
}

// TestAutoByTasteRunBrainstormingActivatesRuntimeGate verifies the behavior covered by
// AutoByTaste run brainstorming activates runtime gate.
func TestAutoByTasteRunBrainstormingActivatesRuntimeGate(t *testing.T) {
	workspace := t.TempDir()
	cfg := pluginpkg.NewManagerConfig(t.TempDir())
	cfg.BundledRoot = repoPluginsRoot(t)
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	_, failures := manager.DiscoverConfigured()
	if len(failures) > 0 {
		t.Fatalf("discover bundled plugins failures: %+v", failures)
	}
	sess := session.New()
	rt := runtime.New(sess, nil)
	ctx := &CommandContext{
		CWD:           workspace,
		PluginManager: manager,
		ActiveRuntime: func() *runtime.ConversationRuntime { return rt },
	}
	reg := NewCommandRegistry(ctx)
	_, err := reg.handleAutoByTaste("run brainstorming", ctx)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	state := rt.AutoByTastetate()
	if state.Skill != "brainstorming" || !state.Blocked {
		t.Fatalf("state not active: %+v", state)
	}
}

// TestAutoByTasteGateBlocksImplementationSlashCommand verifies the behavior covered by
// AutoByTaste gate blocks implementation slash command.
func TestAutoByTasteGateBlocksImplementationSlashCommand(t *testing.T) {
	sess := session.New()
	rt := runtime.New(sess, nil)
	rt.SetAutoByTastetate(runtime.NewBundledBrainstormingAutoByTastetate())
	reg := NewCommandRegistry(&CommandContext{
		ActiveRuntime: func() *runtime.ConversationRuntime { return rt },
	})
	out, err := reg.Execute("/team status")
	if err != nil {
		t.Fatalf("execute /team: %v", err)
	}
	if !strings.Contains(out, "AutoByTaste gate blocked /team") || !strings.Contains(out, "context_explored") {
		t.Fatalf("unexpected block output: %s", out)
	}
}

// TestAutoByTastetatusRendersActiveGate verifies the behavior covered by AutoByTaste status
// renders active gate.
func TestAutoByTastetatusRendersActiveGate(t *testing.T) {
	sess := session.New()
	rt := runtime.New(sess, nil)
	rt.SetAutoByTastetate(runtime.NewBundledBrainstormingAutoByTastetate())
	ctx := &CommandContext{ActiveRuntime: func() *runtime.ConversationRuntime { return rt }}
	reg := NewCommandRegistry(ctx)
	out, err := reg.handleAutoByTaste("status", ctx)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if !strings.Contains(out, "brainstorming") || !strings.Contains(out, "gate active") {
		t.Fatalf("unexpected output: %s", out)
	}
}

// TestStatusIncludesAutoByTasteGate verifies the behavior covered by status includes AutoByTaste gate.
func TestStatusIncludesAutoByTasteGate(t *testing.T) {
	sess := session.New()
	rt := runtime.New(sess, nil)
	rt.SetAutoByTastetate(runtime.NewBundledBrainstormingAutoByTastetate())
	ctx := &CommandContext{ActiveRuntime: func() *runtime.ConversationRuntime { return rt }}
	reg := NewCommandRegistry(ctx)
	out, err := reg.Execute("/status")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if !strings.Contains(out, "AutoByTaste: brainstorming") || !strings.Contains(out, "Blocked: true") {
		t.Fatalf("unexpected output: %s", out)
	}
}

// TestAutoByTastePayloadFromTextTransformer verifies the behavior covered by AutoByTaste payload
// from text transformer.
func TestAutoByTastePayloadFromTextTransformer(t *testing.T) {
	payload, err := AutoByTastePayloadFromText(`transformer "build pairing recovery"`)
	if err != nil {
		t.Fatalf("AutoByTastePayloadFromText: %v", err)
	}
	if !strings.Contains(payload, `"action":"transformer"`) {
		t.Fatalf("payload missing action: %s", payload)
	}
	if !strings.Contains(payload, `"args":"build pairing recovery"`) {
		t.Fatalf("payload missing args: %s", payload)
	}
}

// TestAutoByTasteTransformerAliases verifies the behavior covered by AutoByTaste transformer aliases.
func TestAutoByTasteTransformerAliases(t *testing.T) {
	for _, action := range []string{"transform", "auto"} {
		payload, err := AutoByTastePayloadFromText(action + ` "build pairing recovery"`)
		if err != nil {
			t.Fatalf("%s payload: %v", action, err)
		}
		if !strings.Contains(payload, `"action":"`+action+`"`) {
			t.Fatalf("payload missing action %s: %s", action, payload)
		}
	}
}

// TestAutoByTasteTransformerActivatesRuntimeGate verifies the behavior covered by AutoByTaste
// transformer activates runtime gate.
func TestAutoByTasteTransformerActivatesRuntimeGate(t *testing.T) {
	workspace := t.TempDir()
	cfg := pluginpkg.NewManagerConfig(t.TempDir())
	cfg.BundledRoot = repoPluginsRoot(t)
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	_, failures := manager.DiscoverConfigured()
	if len(failures) > 0 {
		t.Fatalf("discover bundled plugins failures: %+v", failures)
	}
	sess := session.New()
	rt := runtime.New(sess, nil)
	ctx := &CommandContext{
		CWD:           workspace,
		PluginManager: manager,
		ActiveRuntime: func() *runtime.ConversationRuntime { return rt },
	}
	reg := NewCommandRegistry(ctx)

	out, err := reg.handleAutoByTaste(`transformer "build pairing recovery"`, ctx)
	if err != nil {
		t.Fatalf("handle transformer: %v", err)
	}
	if !strings.Contains(out, `"type": "AutoByTaste_transformer"`) {
		t.Fatalf("output missing transformer workflow: %s", out)
	}
	if !strings.Contains(out, "Do not use GSD") {
		t.Fatalf("output missing no-GSD policy: %s", out)
	}

	state := rt.AutoByTastetate()
	if state.Skill != "brainstorming" || state.Mode != runtime.AutoByTasteModeTransformer {
		t.Fatalf("unexpected transformer state: %+v", state)
	}
	if state.Requirement != "build pairing recovery" {
		t.Fatalf("requirement = %q", state.Requirement)
	}
	if !state.AutoClearSpecGate || state.WorkflowStage != runtime.AutoByTastetageSpec {
		t.Fatalf("transformer metadata missing: %+v", state)
	}
	if !state.Blocked || state.NextRequired != string(runtime.MilestoneContextExplored) {
		t.Fatalf("gate should start blocked at context exploration: %+v", state)
	}
}

// TestAutoByTasteTransformerAliasActivation verifies the behavior covered by AutoByTaste
// transformer alias activation.
func TestAutoByTasteTransformerAliasActivation(t *testing.T) {
	for _, action := range []string{"transform", "auto"} {
		t.Run(action, func(t *testing.T) {
			workspace := t.TempDir()
			cfg := pluginpkg.NewManagerConfig(t.TempDir())
			cfg.BundledRoot = repoPluginsRoot(t)
			manager := pluginpkg.NewPluginManagerWithConfig(cfg)
			_, failures := manager.DiscoverConfigured()
			if len(failures) > 0 {
				t.Fatalf("discover bundled plugins failures: %+v", failures)
			}
			sess := session.New()
			rt := runtime.New(sess, nil)
			ctx := &CommandContext{
				CWD:           workspace,
				PluginManager: manager,
				ActiveRuntime: func() *runtime.ConversationRuntime { return rt },
			}
			reg := NewCommandRegistry(ctx)

			_, err := reg.handleAutoByTaste(action+` "build pairing recovery"`, ctx)
			if err != nil {
				t.Fatalf("handle %s: %v", action, err)
			}
			state := rt.AutoByTastetate()
			if state.Mode != runtime.AutoByTasteModeTransformer || state.Requirement != "build pairing recovery" {
				t.Fatalf("unexpected state for %s: %+v", action, state)
			}
		})
	}
}

// TestAutoByTastetatusRendersTransformerMetadata verifies the behavior covered by AutoByTaste
// status renders transformer metadata.
func TestAutoByTastetatusRendersTransformerMetadata(t *testing.T) {
	sess := session.New()
	rt := runtime.New(sess, nil)
	rt.SetAutoByTastetate(runtime.NewTransformerAutoByTastetate("build pairing recovery"))
	ctx := &CommandContext{ActiveRuntime: func() *runtime.ConversationRuntime { return rt }}
	reg := NewCommandRegistry(ctx)

	out, err := reg.handleAutoByTaste("status", ctx)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	for _, want := range []string{
		"AutoByTaste: brainstorming · gate active",
		"Mode: transformer",
		"Stage: spec",
		"Requirement: build pairing recovery",
		"Next required: context_explored",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("status missing %q:\n%s", want, out)
		}
	}
}

// TestCommandRegistryDoctorIsRegistered verifies the behavior covered by command registry
// doctor is registered.
func TestCommandRegistryDoctorIsRegistered(t *testing.T) {
	workspace := t.TempDir()
	reg := NewCommandRegistry(&CommandContext{CWD: workspace})

	out, err := reg.Execute("/doctor")
	if err != nil {
		t.Fatalf("execute /doctor: %v", err)
	}
	for _, want := range []string{"Doctor", "Summary", "Checks", "cwd", "config", "sessions"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/doctor output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(strings.ToLower(out), "unknown command") {
		t.Fatalf("/doctor was not registered:\n%s", out)
	}
}

// TestCommandRegistryDoctorChecksAllStoredSessionStatuses verifies the behavior covered by
// command registry doctor checks all stored session statuses.
func TestCommandRegistryDoctorChecksAllStoredSessionStatuses(t *testing.T) {
	workspace := t.TempDir()
	home := filepath.Join(workspace, "home")
	t.Setenv("HOME", home)

	sess := session.New()
	sess.SessionID = "session-doctor-test"
	sess.WithWorkspaceRoot(workspace)
	writeSlashDoctorIssuesForTest := func(sessionID string, totalEvents, issueCount int, issues []map[string]any) {
		t.Helper()
		issuesDir := filepath.Join(home, ".tastecode", "doctor", sessionID)
		if err := os.MkdirAll(issuesDir, 0o755); err != nil {
			t.Fatal(err)
		}
		payload, err := json.Marshal(map[string]any{
			"session_id":     sessionID,
			"workspace_root": workspace,
			"updated_at":     "2026-05-09T00:00:00Z",
			"total_events":   totalEvents,
			"issue_count":    issueCount,
			"issues":         issues,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(issuesDir, "issues.json"), payload, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeSlashDoctorIssuesForTest("session-doctor-test", 4, 1, []map[string]any{{
		"fingerprint":         "bash:exit-status-1",
		"tool_name":           "bash",
		"canonical_tool_name": "bash",
		"normalized_error":    "exit status 1",
		"count":               4,
		"latest_error":        "exit status 1",
	}})
	writeSlashDoctorIssuesForTest("other-session", 0, 0, nil)

	reg := NewCommandRegistry(&CommandContext{CWD: workspace})
	out, err := reg.Execute("/doctor")
	if err != nil {
		t.Fatalf("execute /doctor: %v", err)
	}
	for _, want := range []string{
		"Session diagnostics",
		"Sessions         2",
		"Status by session",
		"warning  session-doctor-test",
		"1 grouped issues from 4 events",
		"ok       other-session",
		"no grouped tool-error issues",
		"Detail           run /doctor <session-id>",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("/doctor output missing %q:\n%s", want, out)
		}
	}
	for _, notWant := range []string{"Top issues", "Fix plan", "bash:exit-status-1", "Issues file"} {
		if strings.Contains(out, notWant) {
			t.Fatalf("/doctor should report list status, not active-session details %q:\n%s", notWant, out)
		}
	}

	reg = NewCommandRegistry(&CommandContext{
		CWD: workspace,
		ActiveSession: func() *session.Session {
			return sess
		},
	})
	out, err = reg.Execute("/doctor")
	if err != nil {
		t.Fatalf("execute active /doctor: %v", err)
	}
	for _, want := range []string{
		"Session          session-doctor-test",
		"Status           warning",
		"Issues file",
		"Raw events",
		"Result           1 grouped tool-error issues from 4 events",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("active /doctor output missing %q:\n%s", want, out)
		}
	}
}

// TestCommandRegistryDoctorReadsWorkspaceFlutterDiagnostics verifies the behavior covered by
// command registry doctor reads workspace flutter diagnostics.
func TestCommandRegistryDoctorReadsWorkspaceFlutterDiagnostics(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("HOME", filepath.Join(workspace, "home"))
	issuesDir := filepath.Join(workspace, ".tastecode", "diagnostics", "session-ui")
	if err := os.MkdirAll(issuesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"session_id":     "session-ui",
		"workspace_root": workspace,
		"updated_at":     "2026-05-09T00:00:00Z",
		"total_events":   1,
		"issue_count":    1,
		"issues": []map[string]any{{
			"fingerprint":         "tastecode_ui:RenderFlex overflowed",
			"tool_name":           "tastecode_ui",
			"canonical_tool_name": "tastecode_ui",
			"normalized_error":    "RenderFlex overflowed",
			"count":               1,
			"latest_error":        "RenderFlex overflowed by 42 pixels",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issuesDir, "issues.json"), payload, 0o644); err != nil {
		t.Fatal(err)
	}

	reg := NewCommandRegistry(&CommandContext{CWD: workspace})
	out, err := reg.Execute("/doctor session-ui")
	if err != nil {
		t.Fatalf("execute /doctor session-ui: %v", err)
	}
	for _, want := range []string{"Session          session-ui", "tastecode_ui", "Bug report", "BUG_REPORT.md"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/doctor output missing %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(issuesDir, "BUG_REPORT.md")); err != nil {
		t.Fatalf("expected BUG_REPORT.md: %v", err)
	}
}

// TestSlashDoctorRequestedSessionIDSkipsModeFlags verifies the behavior covered by slash
// doctor requested session id skips mode flags.
func TestSlashDoctorRequestedSessionIDSkipsModeFlags(t *testing.T) {
	cases := []struct {
		args string
		want string
	}{
		{args: "--agent auto", want: ""},
		{args: "--agent=auto", want: ""},
		{args: "--format text", want: ""},
		{args: "--format=json", want: ""},
		{args: "--json", want: ""},
		{args: "auto", want: ""},
		{args: "current", want: ""},
		{args: "check", want: ""},
		{args: "--session session-1", want: "session-1"},
		{args: "--session=session-2", want: "session-2"},
		{args: "session session-3", want: "session-3"},
		{args: "session-4 --agent auto", want: "session-4"},
	}
	for _, tc := range cases {
		if got := slashDoctorRequestedSessionID(tc.args); got != tc.want {
			t.Fatalf("slashDoctorRequestedSessionID(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

// TestCommandRegistryDoctorAgentAutoDoesNotTreatAutoAsSession verifies the behavior covered by
// command registry doctor agent auto does not treat auto as session.
func TestCommandRegistryDoctorAgentAutoDoesNotTreatAutoAsSession(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("HOME", filepath.Join(workspace, "home"))
	reg := NewCommandRegistry(&CommandContext{CWD: workspace})

	out, err := reg.Execute("/doctor --agent auto")
	if err != nil {
		t.Fatalf("execute /doctor --agent auto: %v", err)
	}
	if strings.Contains(out, "Session          auto") || strings.Contains(out, "/auto/issues.json") {
		t.Fatalf("/doctor --agent auto should not treat auto as a session id:\n%s", out)
	}
	if !strings.Contains(out, "Session diagnostics") {
		t.Fatalf("/doctor --agent auto should still show diagnostics status:\n%s", out)
	}
}

// TestCommandRegistryDoctorAgentAutoSelectsWorkspaceIssueSession verifies the behavior covered
// by command registry doctor agent auto selects workspace issue session.
func TestCommandRegistryDoctorAgentAutoSelectsWorkspaceIssueSession(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("HOME", filepath.Join(workspace, "home"))
	homeIssueDir := filepath.Join(filepath.Join(workspace, "home"), ".tastecode", "doctor", "home-issue")
	if err := os.MkdirAll(homeIssueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	homePayload, err := json.Marshal(map[string]any{
		"session_id":     "home-issue",
		"workspace_root": workspace,
		"total_events":   1,
		"issue_count":    1,
		"issues":         []map[string]any{{"fingerprint": "bash:home", "tool_name": "bash", "count": 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(homeIssueDir, "issues.json"), homePayload, 0o644); err != nil {
		t.Fatal(err)
	}
	workspaceIssueDir := filepath.Join(workspace, ".tastecode", "diagnostics", "workspace-issue")
	if err := os.MkdirAll(workspaceIssueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	workspacePayload, err := json.Marshal(map[string]any{
		"session_id":     "workspace-issue",
		"workspace_root": workspace,
		"total_events":   1,
		"issue_count":    1,
		"issues":         []map[string]any{{"fingerprint": "tastecode_ui:workspace", "tool_name": "tastecode_ui", "count": 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspaceIssueDir, "issues.json"), workspacePayload, 0o644); err != nil {
		t.Fatal(err)
	}

	reg := NewCommandRegistry(&CommandContext{CWD: workspace})
	out, err := reg.Execute("/doctor --agent auto")
	if err != nil {
		t.Fatalf("execute /doctor --agent auto: %v", err)
	}
	for _, want := range []string{"Session          workspace-issue", "Top issue        tastecode_ui:workspace"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/doctor --agent auto output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Session          auto") || strings.Contains(out, "home-issue") {
		t.Fatalf("/doctor --agent auto selected the wrong session:\n%s", out)
	}
}

// TestCommandRegistryDoctorFixStartsAgentAndWritesStatus verifies the behavior covered by
// command registry doctor fix starts agent and writes status.
func TestCommandRegistryDoctorFixStartsAgentAndWritesStatus(t *testing.T) {
	workspace := t.TempDir()
	home := filepath.Join(workspace, "home")
	t.Setenv("HOME", home)

	restore := toolspkg.InstallAgentJobRunner(func(store *toolspkg.AgentStore, job *toolspkg.AgentJob) error {
		if !strings.Contains(job.Prompt, "Auto-fix TasteCode tool error diagnostics") {
			t.Fatalf("fix prompt missing objective:\n%s", job.Prompt)
		}
		if !strings.Contains(job.Prompt, "bash:exit-status-1") {
			t.Fatalf("fix prompt missing issue fingerprint:\n%s", job.Prompt)
		}
		return nil
	})
	defer restore()

	issuesDir := filepath.Join(slashDoctorDiagnosticsRoot(&CommandContext{CWD: workspace}), "session-fix-test")
	if err := os.MkdirAll(issuesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"session_id":     "session-fix-test",
		"workspace_root": workspace,
		"updated_at":     "2026-05-09T00:00:00Z",
		"total_events":   3,
		"issue_count":    1,
		"issues": []map[string]any{{
			"fingerprint":         "bash:exit-status-1",
			"tool_name":           "bash",
			"canonical_tool_name": "bash",
			"normalized_error":    "exit status 1",
			"count":               3,
			"latest_error":        "exit status 1",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issuesDir, "issues.json"), payload, 0o644); err != nil {
		t.Fatal(err)
	}

	reg := NewCommandRegistry(&CommandContext{CWD: workspace})
	out, err := reg.Execute("/doctor --fix session-fix-test")
	if err != nil {
		t.Fatalf("execute /doctor --fix: %v", err)
	}
	for _, want := range []string{
		"Doctor auto-fix",
		"Session          session-fix-test",
		"Status           fix_started",
		"Fixed issue      bash: bash:exit-status-1 (exit status 1)",
		"Status file",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("/doctor --fix output missing %q:\n%s", want, out)
		}
	}
	statusData, err := os.ReadFile(filepath.Join(issuesDir, "fix_status.json"))
	if err != nil {
		t.Fatalf("expected fix_status.json: %v", err)
	}
	if !strings.Contains(string(statusData), `"status": "fix_started"`) {
		t.Fatalf("unexpected fix status file:\n%s", string(statusData))
	}
}

// TestCommandRegistryDoctorFixAllStartsAgentsForIssueSessions verifies the behavior covered by
// command registry doctor fix all starts agents for issue sessions.
func TestCommandRegistryDoctorFixAllStartsAgentsForIssueSessions(t *testing.T) {
	workspace := t.TempDir()
	home := filepath.Join(workspace, "home")
	t.Setenv("HOME", home)
	root := slashDoctorDiagnosticsRoot(&CommandContext{CWD: workspace})

	writeIssues := func(sessionID string, issueCount int, issues []map[string]any) {
		t.Helper()
		issuesDir := filepath.Join(root, sessionID)
		if err := os.MkdirAll(issuesDir, 0o755); err != nil {
			t.Fatal(err)
		}
		payload, err := json.Marshal(map[string]any{
			"session_id":     sessionID,
			"workspace_root": workspace,
			"updated_at":     "2026-05-09T00:00:00Z",
			"total_events":   issueCount,
			"issue_count":    issueCount,
			"issues":         issues,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(issuesDir, "issues.json"), payload, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeIssues("needs-fix-a", 1, []map[string]any{{"fingerprint": "bash:a", "tool_name": "bash", "count": 1, "latest_error": "exit status 1"}})
	writeIssues("clean-session", 0, nil)
	writeIssues("needs-fix-b", 1, []map[string]any{{"fingerprint": "browser:b", "tool_name": "browser", "count": 1, "latest_error": "timeout"}})

	var promptsMu sync.Mutex
	var prompts []string
	restore := toolspkg.InstallAgentJobRunner(func(store *toolspkg.AgentStore, job *toolspkg.AgentJob) error {
		promptsMu.Lock()
		defer promptsMu.Unlock()
		prompts = append(prompts, job.Prompt)
		return nil
	})
	defer restore()

	reg := NewCommandRegistry(&CommandContext{CWD: workspace})
	out, err := reg.Execute("/doctor --fix all")
	if err != nil {
		t.Fatalf("execute /doctor --fix all: %v", err)
	}
	for _, want := range []string{
		"Doctor auto-fix all",
		"Sessions         3 total, 2 started, 1 skipped, 0 failed",
		"Approval         explicit /doctor --fix all",
		"Verification     each fix agent must re-check",
		"started  needs-fix-a",
		"skipped  clean-session",
		"started  needs-fix-b",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("/doctor --fix all output missing %q:\n%s", want, out)
		}
	}
	promptCount := func() int {
		promptsMu.Lock()
		defer promptsMu.Unlock()
		return len(prompts)
	}
	promptSnapshot := func() []string {
		promptsMu.Lock()
		defer promptsMu.Unlock()
		return append([]string(nil), prompts...)
	}
	if promptCount() != 2 {
		deadline := time.Now().Add(2 * time.Second)
		for promptCount() != 2 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
	}
	if got := promptCount(); got != 2 {
		t.Fatalf("expected 2 fix agents, got %d", got)
	}
	for _, prompt := range promptSnapshot() {
		if !strings.Contains(prompt, "Research the diagnostics files") || !strings.Contains(prompt, "Check whether the issue is fixed") {
			t.Fatalf("fix prompt missing research/verification instructions:\n%s", prompt)
		}
	}
	for _, sessionID := range []string{"needs-fix-a", "needs-fix-b"} {
		if _, err := os.Stat(filepath.Join(root, sessionID, "fix_status.json")); err != nil {
			t.Fatalf("expected fix_status for %s: %v", sessionID, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "clean-session", "fix_status.json")); !os.IsNotExist(err) {
		t.Fatalf("clean session should not get fix_status.json, err=%v", err)
	}
}

// TestCommandRegistryMCPConnectRendersConfirmationProposal verifies the behavior covered by
// command registry mcp connect renders confirmation proposal.
func TestCommandRegistryMCPConnectRendersConfirmationProposal(t *testing.T) {
	dir := t.TempDir()
	service := mcpconnect.NewService(mcpconnect.ServiceConfig{
		SettingsPath: filepath.Join(dir, "settings.json"),
		RegistryPath: filepath.Join(dir, "clients.json"),
	})
	registry := NewCommandRegistry(&CommandContext{MCPConnectService: service})
	out, err := registry.Execute("/mcp connect \"https://github.com/example/repo\"")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for _, want := range []string{
		"MCP Connect proposal",
		"GitHub: example/repo",
		"global TasteCode settings: mcpServers.github",
		"Add MCP Client",
		"/mcp confirm",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "ghp_") {
		t.Fatalf("output leaked token-like secret:\n%s", out)
	}
}

type fakeMCPConnectTester struct{ result mcpconnect.ConnectionResult }

// fakeMCPConnectTester.Test verifies the behavior covered by test for the fakeMCPConnectTester
// receiver.
func (f fakeMCPConnectTester) Test(serverKey string) mcpconnect.ConnectionResult { return f.result }

// TestCommandRegistryMCPConfirmAndConnectTest verifies the behavior covered by command
// registry mcp confirm and connect test.
func TestCommandRegistryMCPConfirmAndConnectTest(t *testing.T) {
	dir := t.TempDir()
	service := mcpconnect.NewService(mcpconnect.ServiceConfig{
		SettingsPath: filepath.Join(dir, "settings.json"),
		RegistryPath: filepath.Join(dir, "clients.json"),
		Tester: fakeMCPConnectTester{result: mcpconnect.ConnectionResult{
			Status:        mcpconnect.StatusConnected,
			Message:       "connected",
			ToolCount:     3,
			ResourceCount: 2,
		}},
	})
	registry := NewCommandRegistry(&CommandContext{MCPConnectService: service})
	proposalOut, err := registry.Execute("/mcp connect https://github.com/example/repo")
	if err != nil {
		t.Fatalf("proposal Execute: %v", err)
	}
	token := proposalOut[strings.LastIndex(proposalOut, "/mcp confirm ")+len("/mcp confirm "):]
	confirmOut, err := registry.Execute("/mcp confirm " + strings.TrimSpace(token))
	if err != nil {
		t.Fatalf("confirm Execute: %v", err)
	}
	if !strings.Contains(confirmOut, "Status           Not connected") {
		t.Fatalf("confirm output:\n%s", confirmOut)
	}
	testOut, err := registry.Execute("/mcp connect-test mcp-client-github-example-repo")
	if err != nil {
		t.Fatalf("connect-test Execute: %v", err)
	}
	if !strings.Contains(testOut, "Status           Connected") || !strings.Contains(testOut, "Tools            3") {
		t.Fatalf("connect-test output:\n%s", testOut)
	}
}

// TestCommandRegistryMCPConnectUnsupportedDocsDoesNotWrite verifies the behavior covered by
// command registry mcp connect unsupported docs does not write.
func TestCommandRegistryMCPConnectUnsupportedDocsDoesNotWrite(t *testing.T) {
	dir := t.TempDir()
	service := mcpconnect.NewService(mcpconnect.ServiceConfig{
		SettingsPath: filepath.Join(dir, "settings.json"),
		RegistryPath: filepath.Join(dir, "clients.json"),
	})
	reg := NewCommandRegistry(&CommandContext{MCPConnectService: service})
	out, err := reg.Execute("/mcp connect https://docs.example.com/local-only")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "Unsupported") {
		t.Fatalf("output should explain unsupported URL:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "clients.json")); !os.IsNotExist(err) {
		t.Fatalf("registry should not be created for unsupported docs, stat err=%v", err)
	}
}
