// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
)

// TestWorkerHandlersUseRegistryLifecycle verifies the behavior covered by worker handlers use
// registry lifecycle.
func TestWorkerHandlersUseRegistryLifecycle(t *testing.T) {
	defaultWorkerRegistry = NewWorkerRegistry()

	createdJSON, err := handleWorkerCreate(`{"cwd":"/workspace/project","trusted_roots":["/workspace"],"auto_recover_prompt_misdelivery":true}`)
	if err != nil {
		t.Fatalf("worker_create failed: %v", err)
	}
	var created struct {
		WorkerID         string `json:"worker_id"`
		Status           string `json:"status"`
		TrustAutoResolve bool   `json:"trust_auto_resolve"`
	}
	if err := json.Unmarshal([]byte(createdJSON), &created); err != nil {
		t.Fatalf("created worker should decode: %v", err)
	}
	if created.WorkerID == "" || created.Status != "spawning" || !created.TrustAutoResolve {
		t.Fatalf("unexpected created worker: %+v", created)
	}
	if !strings.Contains(createdJSON, `"status":"spawning"`) {
		t.Fatalf("worker status should marshal as string: %s", createdJSON)
	}

	observedJSON, err := handleWorkerObserve(`{"worker_id":"` + created.WorkerID + `","screen_text":"Codex is ready for input"}`)
	if err != nil {
		t.Fatalf("worker_observe failed: %v", err)
	}
	if !strings.Contains(observedJSON, `"status":"ready_for_prompt"`) {
		t.Fatalf("observe should mark worker ready: %s", observedJSON)
	}

	readyJSON, err := handleWorkerAwaitReady(`{"worker_id":"` + created.WorkerID + `"}`)
	if err != nil {
		t.Fatalf("worker_await_ready failed: %v", err)
	}
	if !strings.Contains(readyJSON, `"ready":true`) {
		t.Fatalf("await ready should report ready: %s", readyJSON)
	}

	runningJSON, err := handleWorkerSendPrompt(`{"worker_id":"` + created.WorkerID + `","prompt":"implement the task","task_receipt":{"repo":"taste-code","task_kind":"coding","source_surface":"test","objective_preview":"implement"}}`)
	if err != nil {
		t.Fatalf("worker_send_prompt failed: %v", err)
	}
	if !strings.Contains(runningJSON, `"status":"running"`) {
		t.Fatalf("send prompt should mark worker running: %s", runningJSON)
	}

	finishedJSON, err := handleWorkerObserveCompletion(`{"worker_id":"` + created.WorkerID + `","finish_reason":"stop","tokens_output":12}`)
	if err != nil {
		t.Fatalf("worker_observe_completion failed: %v", err)
	}
	if !strings.Contains(finishedJSON, `"status":"finished"`) {
		t.Fatalf("completion should finish worker: %s", finishedJSON)
	}
}

// TestWorkerTrustGateLifecycle verifies the behavior covered by worker trust gate lifecycle.
func TestWorkerTrustGateLifecycle(t *testing.T) {
	defaultWorkerRegistry = NewWorkerRegistry()
	createdJSON, err := handleWorkerCreate(`{"cwd":"/workspace/project"}`)
	if err != nil {
		t.Fatalf("worker_create failed: %v", err)
	}
	var created struct {
		WorkerID string `json:"worker_id"`
	}
	if err := json.Unmarshal([]byte(createdJSON), &created); err != nil {
		t.Fatalf("created worker should decode: %v", err)
	}

	blockedJSON, err := handleWorkerObserve(`{"worker_id":"` + created.WorkerID + `","screen_text":"Do you trust this folder? yes/no"}`)
	if err != nil {
		t.Fatalf("worker_observe failed: %v", err)
	}
	if !strings.Contains(blockedJSON, `"status":"trust_required"`) {
		t.Fatalf("trust prompt should block worker: %s", blockedJSON)
	}

	resolvedJSON, err := handleWorkerResolveTrust(`{"worker_id":"` + created.WorkerID + `"}`)
	if err != nil {
		t.Fatalf("worker_resolve_trust failed: %v", err)
	}
	if !strings.Contains(resolvedJSON, `"status":"spawning"`) {
		t.Fatalf("trust resolution should return to spawning: %s", resolvedJSON)
	}
}

// TestRemoteTriggerExecutesHTTP verifies the behavior covered by remote trigger executes http.
func TestRemoteTriggerExecutesHTTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.Header.Get("X-Test") != "yes" {
			t.Fatalf("missing forwarded header")
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("created"))
	}))
	defer server.Close()

	out, err := handleRemoteTriggerBuiltin(`{"url":"` + server.URL + `","method":"POST","headers":{"X-Test":"yes"},"body":"hello"}`)
	if err != nil {
		t.Fatalf("remote_trigger failed: %v", err)
	}
	if !strings.Contains(out, `"status_code":201`) || !strings.Contains(out, `"success":true`) || !strings.Contains(out, `"body":"created"`) {
		t.Fatalf("unexpected remote trigger output: %s", out)
	}
}

// TestWebSearchBuiltinReturnsRustCompatibleEnvelope verifies the behavior covered by web
// search builtin returns rust compatible envelope.
func TestWebSearchBuiltinReturnsRustCompatibleEnvelope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") != "go migration" {
			t.Fatalf("unexpected query: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`<a class="result__a" href="https://docs.example.com/go">Go docs</a>`))
	}))
	defer server.Close()
	t.Setenv("TASTECODE_WEB_SEARCH_BASE_URL", server.URL+"/search")

	out, err := handleWebSearchBuiltin(`{"query":"go migration","allowed_domains":["docs.example.com"]}`)
	if err != nil {
		t.Fatalf("web_search failed: %v", err)
	}
	if !strings.Contains(out, `"query":"go migration"`) ||
		!strings.Contains(out, `"tool_use_id":"web_search_1"`) ||
		!strings.Contains(out, `"url":"https://docs.example.com/go"`) {
		t.Fatalf("unexpected web search output: %s", out)
	}
}

// TestMcpBuiltinsUseRegistryState verifies the behavior covered by mcp builtins use registry state.
func TestMcpBuiltinsUseRegistryState(t *testing.T) {
	defaultMcpRegistry = NewMcpToolRegistry()
	desc := "demo resource"
	mime := "text/plain"
	defaultMcpRegistry.RegisterServer(
		"demo",
		McpConnected,
		[]McpToolInfo{{Name: "echo"}},
		[]McpResourceInfo{{URI: "file://demo/readme", Name: "Readme", Description: &desc, MimeType: &mime}},
		nil,
	)

	listed, err := handleListMcpResourcesBuiltin(`{"server":"demo"}`)
	if err != nil {
		t.Fatalf("list_mcp_resources failed: %v", err)
	}
	if !strings.Contains(listed, `"uri":"file://demo/readme"`) || !strings.Contains(listed, `"count":1`) {
		t.Fatalf("unexpected list output: %s", listed)
	}

	read, err := handleReadMcpResourceBuiltin(`{"uri":"file://demo/readme"}`)
	if err != nil {
		t.Fatalf("read_mcp_resource failed: %v", err)
	}
	if !strings.Contains(read, `"server":"demo"`) || !strings.Contains(read, `"name":"Readme"`) {
		t.Fatalf("unexpected read output: %s", read)
	}

	auth, err := handleMcpAuthBuiltin(`{"server":"demo"}`)
	if err != nil {
		t.Fatalf("mcp_auth failed: %v", err)
	}
	if !strings.Contains(auth, `"status":"connected"`) {
		t.Fatalf("unexpected auth output: %s", auth)
	}

	tool, err := handleMcpToolBuiltin(`{"server":"demo","tool":"echo","arguments":{"message":"hi"}}`)
	if err != nil {
		t.Fatalf("mcp tool handler should validate registered tool without fake success: %v", err)
	}
	if !strings.Contains(tool, `"status":"error"`) || !strings.Contains(tool, `active MCP client transport`) {
		t.Fatalf("unexpected mcp tool output: %s", tool)
	}
}

// TestMcpBuiltinsResolveGitHubAliases verifies the behavior covered by mcp builtins resolve
// git hub aliases.
func TestMcpBuiltinsResolveGitHubAliases(t *testing.T) {
	defaultMcpRegistry = NewMcpToolRegistry()
	desc := "github resource"
	defaultMcpRegistry.RegisterServer(
		"github",
		McpConnected,
		[]McpToolInfo{{Name: "search_repositories"}},
		[]McpResourceInfo{{URI: "github://repo/autobytaste/taste-code", Name: "Repo", Description: &desc}},
		nil,
	)

	listed, err := handleListMcpResourcesBuiltin(`{"server":"git"}`)
	if err != nil {
		t.Fatalf("list_mcp_resources should resolve git alias: %v", err)
	}
	if !strings.Contains(listed, `"server":"github"`) || !strings.Contains(listed, `"github://repo/autobytaste/taste-code"`) {
		t.Fatalf("list_mcp_resources should report resolved github server: %s", listed)
	}

	auth, err := handleMcpAuthBuiltin(`{"server":"gh"}`)
	if err != nil {
		t.Fatalf("mcp_auth should resolve gh alias: %v", err)
	}
	if !strings.Contains(auth, `"server":"github"`) || !strings.Contains(auth, `"status":"connected"`) {
		t.Fatalf("mcp_auth should report resolved github server: %s", auth)
	}
}

// TestTaskHandlersUseRegistryLifecycle verifies the behavior covered by task handlers use
// registry lifecycle.
func TestTaskHandlersUseRegistryLifecycle(t *testing.T) {
	defaultTaskRegistry = taskregistry.NewTaskRegistry()

	createdJSON, err := handleTaskCreateBuiltin(`{"prompt":"ship the feature","description":"implementation"}`)
	if err != nil {
		t.Fatalf("task_create failed: %v", err)
	}
	var created struct {
		TaskID      string `json:"task_id"`
		Status      string `json:"status"`
		Prompt      string `json:"prompt"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal([]byte(createdJSON), &created); err != nil {
		t.Fatalf("task create should decode: %v", err)
	}
	if created.TaskID == "" || created.Status != "created" || created.Prompt != "ship the feature" {
		t.Fatalf("unexpected task create output: %s", createdJSON)
	}

	updatedJSON, err := handleTaskUpdateBuiltin(`{"task_id":"` + created.TaskID + `","message":"continue"}`)
	if err != nil {
		t.Fatalf("task_update failed: %v", err)
	}
	if !strings.Contains(updatedJSON, `"content":"continue"`) {
		t.Fatalf("task update should append message: %s", updatedJSON)
	}

	listJSON, err := handleTaskListBuiltin()
	if err != nil {
		t.Fatalf("task_list failed: %v", err)
	}
	if !strings.Contains(listJSON, `"count":1`) || !strings.Contains(listJSON, created.TaskID) {
		t.Fatalf("task list should include created task: %s", listJSON)
	}

	outputJSON, err := handleTaskOutputBuiltin(`{"task_id":"` + created.TaskID + `"}`)
	if err != nil {
		t.Fatalf("task_output failed: %v", err)
	}
	if !strings.Contains(outputJSON, `"output":""`) {
		t.Fatalf("unexpected task output: %s", outputJSON)
	}

	stoppedJSON, err := handleTaskStopBuiltin(`{"task_id":"` + created.TaskID + `"}`)
	if err != nil {
		t.Fatalf("task_stop failed: %v", err)
	}
	if !strings.Contains(stoppedJSON, `"status":"stopped"`) {
		t.Fatalf("task stop should stop task: %s", stoppedJSON)
	}
}

// TestRunTaskPacketAndTeamPromptTasksUseTaskRegistry verifies the behavior covered by run task
// packet and team prompt tasks use task registry.
func TestRunTaskPacketAndTeamPromptTasksUseTaskRegistry(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	installStubAgentRunner(t)
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()

	packetJSON, err := handleRunTaskPacketBuiltin(`{"objective":"fix bug","scope":"go/internal/runtime","repo":"taste-code","branch_policy":"none","acceptance_tests":["go test ./..."],"commit_policy":"none","reporting_contract":"summary","escalation_policy":"ask"}`)
	if err != nil {
		t.Fatalf("run_task_packet failed: %v", err)
	}
	if !strings.Contains(packetJSON, `"prompt":"fix bug"`) || !strings.Contains(packetJSON, `"description":"go/internal/runtime"`) {
		t.Fatalf("unexpected task packet output: %s", packetJSON)
	}

	teamJSON, err := handleTeamCreateBuiltin(`{"name":"parallel","tasks":[{"prompt":"task one"},{"prompt":"task two","description":"two"}]}`)
	if err != nil {
		t.Fatalf("team_create failed: %v", err)
	}
	if !strings.Contains(teamJSON, `"task_count":2`) {
		t.Fatalf("team should create prompt-backed tasks: %s", teamJSON)
	}
	var teamResult struct {
		AgentIDs []string `json:"agent_ids"`
		Agents   []struct {
			TaskID       string `json:"task_id"`
			AgentID      string `json:"agent_id"`
			Status       string `json:"status"`
			ManifestFile string `json:"manifest_file"`
		} `json:"agents"`
		Status     string `json:"status"`
		UserReport string `json:"user_report"`
	}
	if err := json.Unmarshal([]byte(teamJSON), &teamResult); err != nil {
		t.Fatalf("team_create output should decode: %v", err)
	}
	if len(teamResult.AgentIDs) != 2 || len(teamResult.Agents) != 2 {
		t.Fatalf("team_create should launch one agent lane per prompt task: %s", teamJSON)
	}
	if teamResult.Status != "running" {
		t.Fatalf("team should be running when agent lanes are launched: %s", teamJSON)
	}
	if !strings.Contains(teamResult.UserReport, "parallel started with 2 agents") ||
		!strings.Contains(teamResult.UserReport, "monitor progress in the sidebar") {
		t.Fatalf("team_create should return compact user report, got %q in %s", teamResult.UserReport, teamJSON)
	}
	for _, agent := range teamResult.Agents {
		if agent.TaskID == "" || agent.AgentID == "" || agent.Status != "running" || agent.ManifestFile == "" {
			t.Fatalf("unexpected launched agent metadata: %+v in %s", agent, teamJSON)
		}
	}
	listJSON, err := handleTaskListBuiltin()
	if err != nil {
		t.Fatalf("task_list failed: %v", err)
	}
	if !strings.Contains(listJSON, `"count":3`) || !strings.Contains(listJSON, `"team_id"`) {
		t.Fatalf("task list should include packet task and assigned team tasks: %s", listJSON)
	}
	for _, agent := range teamResult.Agents {
		waitForRuntimeAgentManifestStatus(t, agent.ManifestFile, "completed")
	}
}

// TestTeamCreateLaunchesDirectAgentDefinitions verifies the behavior covered by team create
// launches direct agent definitions.
func TestTeamCreateLaunchesDirectAgentDefinitions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	installStubAgentRunner(t)
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()

	teamJSON, err := handleTeamCreateBuiltin(`{
		"name":"codebase analysis",
		"agents":[
			{"name":"architecture","role":"architecture","description":"Map package boundaries and runtime entry points."},
			{"name":"data-flow","role":"research","goal":"Trace data flow through team agent status APIs."},
			{"name":"risk","role":"review","instructions":"Identify correctness risks and missing tests."},
			{"name":"docs","role":"docs","task":"Summarize findings for maintainers."}
		]
	}`)
	if err != nil {
		t.Fatalf("team_create direct agents failed: %v", err)
	}
	var teamResult struct {
		TaskCount  int      `json:"task_count"`
		AgentCount int      `json:"agent_count"`
		AgentIDs   []string `json:"agent_ids"`
		Agents     []struct {
			Name         string  `json:"name"`
			Status       string  `json:"status"`
			MergePolicy  *string `json:"merge_policy"`
			ManifestFile string  `json:"manifest_file"`
		} `json:"agents"`
	}
	if err := json.Unmarshal([]byte(teamJSON), &teamResult); err != nil {
		t.Fatalf("team_create output should decode: %v; output=%s", err, teamJSON)
	}
	if teamResult.TaskCount != 4 || teamResult.AgentCount != 4 || len(teamResult.AgentIDs) != 4 || len(teamResult.Agents) != 4 {
		t.Fatalf("team_create should launch all direct agent lanes: %+v output=%s", teamResult, teamJSON)
	}
	for _, agent := range teamResult.Agents {
		if agent.Name == "" || agent.Status != "running" {
			t.Fatalf("unexpected direct agent metadata: %+v output=%s", agent, teamJSON)
		}
		if agent.MergePolicy == nil || *agent.MergePolicy != "auto" {
			t.Fatalf("direct agent should default merge policy to auto: %+v output=%s", agent, teamJSON)
		}
		waitForRuntimeAgentManifestStatus(t, agent.ManifestFile, "completed")
	}
}

// TestTeamCreateGeneratesNameWhenOmitted verifies the behavior covered by team create
// generates name when omitted.
func TestTeamCreateGeneratesNameWhenOmitted(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	installStubAgentRunner(t)
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()

	teamJSON, err := handleTeamCreateBuiltin(`{"tasks":[{"prompt":"research payment provider options for checkout"},{"prompt":"draft implementation plan"}]}`)
	if err != nil {
		t.Fatalf("team_create without name failed: %v", err)
	}
	var teamResult struct {
		Name      string   `json:"name"`
		TaskIDs   []string `json:"task_ids"`
		TaskCount int      `json:"task_count"`
		Agents    []struct {
			ManifestFile string `json:"manifest_file"`
		} `json:"agents"`
	}
	if err := json.Unmarshal([]byte(teamJSON), &teamResult); err != nil {
		t.Fatalf("team_create output should decode: %v; %s", err, teamJSON)
	}
	if teamResult.Name != "research payment provider options for checkout" {
		t.Fatalf("generated name = %q; output=%s", teamResult.Name, teamJSON)
	}
	if teamResult.TaskCount != 2 || len(teamResult.TaskIDs) != 2 {
		t.Fatalf("team should still include all tasks: %+v; output=%s", teamResult, teamJSON)
	}
	for _, agent := range teamResult.Agents {
		waitForRuntimeAgentManifestStatus(t, agent.ManifestFile, "completed")
	}
}
