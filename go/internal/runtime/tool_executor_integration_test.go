// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Team, cron, REPL, interaction, alias, and policy integration tests for toolExecutor.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
)

// TestToolExecutorTeamLifecycleMatchesRustShape verifies the behavior covered by tool executor
// team lifecycle matches rust shape.
func TestToolExecutorTeamLifecycleMatchesRustShape(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	installStubAgentRunner(t)
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	exec := NewToolExecutor(t.TempDir())

	createdRaw, err := exec.Execute(context.Background(), "TeamCreate", `{"name":"ship","tasks":[{"task_id":"task-a"},{"task_id":"task-b"},{"prompt":"missing id"}]}`)
	if err != nil {
		t.Fatalf("team create failed: %v", err)
	}
	var created map[string]interface{}
	if err := json.Unmarshal([]byte(createdRaw), &created); err != nil {
		t.Fatalf("team create output is not JSON: %v; output=%s", err, createdRaw)
	}
	teamID, _ := created["team_id"].(string)
	if teamID == "" {
		t.Fatalf("team_id missing: %s", createdRaw)
	}
	if created["name"] != "ship" {
		t.Fatalf("name = %v; want ship", created["name"])
	}
	if created["task_count"] != float64(3) {
		t.Fatalf("task_count = %v; want 3; output=%s", created["task_count"], createdRaw)
	}
	if created["status"] != "running" {
		t.Fatalf("status = %v; want running", created["status"])
	}
	if created["agent_count"] != float64(1) {
		t.Fatalf("agent_count = %v; want 1; output=%s", created["agent_count"], createdRaw)
	}

	listRaw, err := exec.Execute(context.Background(), "TeamList", `{}`)
	if err != nil {
		t.Fatalf("team list failed: %v", err)
	}
	if !strings.Contains(listRaw, teamID) || !strings.Contains(listRaw, `"count":1`) {
		t.Fatalf("team list should include created team: %s", listRaw)
	}

	deletedRaw, err := exec.Execute(context.Background(), "TeamDelete", fmt.Sprintf(`{"team_id":%q}`, teamID))
	if err != nil {
		t.Fatalf("team delete failed: %v", err)
	}
	var deleted map[string]interface{}
	if err := json.Unmarshal([]byte(deletedRaw), &deleted); err != nil {
		t.Fatalf("team delete output is not JSON: %v; output=%s", err, deletedRaw)
	}
	if deleted["team_id"] != teamID || deleted["status"] != "deleted" || deleted["message"] != "Team deleted" {
		t.Fatalf("unexpected team delete output: %s", deletedRaw)
	}
}

// TestToolExecutorCronLifecycleMatchesRustShape verifies the behavior covered by tool executor
// cron lifecycle matches rust shape.
func TestToolExecutorCronLifecycleMatchesRustShape(t *testing.T) {
	defaultCronRegistry = NewCronScheduleRegistry()
	exec := NewToolExecutor(t.TempDir())

	createdRaw, err := exec.Execute(context.Background(), "CronCreate", `{"schedule":"1h","prompt":"check status","description":"hourly check"}`)
	if err != nil {
		t.Fatalf("cron create failed: %v", err)
	}
	var created map[string]interface{}
	if err := json.Unmarshal([]byte(createdRaw), &created); err != nil {
		t.Fatalf("cron create output is not JSON: %v; output=%s", err, createdRaw)
	}
	cronID, _ := created["cron_id"].(string)
	if cronID == "" {
		t.Fatalf("cron_id missing: %s", createdRaw)
	}
	if created["schedule"] != "1h" || created["prompt"] != "check status" || created["enabled"] != true {
		t.Fatalf("unexpected cron create output: %s", createdRaw)
	}

	listRaw, err := exec.Execute(context.Background(), "CronList", `{}`)
	if err != nil {
		t.Fatalf("cron list failed: %v", err)
	}
	var list map[string]interface{}
	if err := json.Unmarshal([]byte(listRaw), &list); err != nil {
		t.Fatalf("cron list output is not JSON: %v; output=%s", err, listRaw)
	}
	if list["count"] != float64(1) {
		t.Fatalf("cron list count = %v; want 1; output=%s", list["count"], listRaw)
	}

	deletedRaw, err := exec.Execute(context.Background(), "CronDelete", fmt.Sprintf(`{"cron_id":%q}`, cronID))
	if err != nil {
		t.Fatalf("cron delete failed: %v", err)
	}
	var deleted map[string]interface{}
	if err := json.Unmarshal([]byte(deletedRaw), &deleted); err != nil {
		t.Fatalf("cron delete output is not JSON: %v; output=%s", err, deletedRaw)
	}
	if deleted["cron_id"] != cronID || deleted["status"] != "deleted" || deleted["message"] != "Cron entry removed" {
		t.Fatalf("unexpected cron delete output: %s", deletedRaw)
	}
}

// TestToolExecutorREPLUsesRustCompatibleSchema verifies the behavior covered by tool executor
// repl uses rust compatible schema.
func TestToolExecutorREPLUsesRustCompatibleSchema(t *testing.T) {
	exec := NewToolExecutor(t.TempDir())

	output, err := exec.Execute(context.Background(), "REPL", `{"language":"python","code":"print(1 + 1)","timeout_ms":500}`)
	if err != nil {
		t.Fatalf("REPL tool execution failed: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("REPL output is not JSON: %v", err)
	}

	for _, key := range []string{"language", "stdout", "stderr", "exitCode", "durationMs"} {
		if _, ok := parsed[key]; !ok {
			t.Fatalf("REPL output missing Rust-compatible key %q: %s", key, output)
		}
	}
	if _, ok := parsed["exit_code"]; ok {
		t.Fatalf("REPL output should not use snake_case exit_code: %s", output)
	}
	if _, ok := parsed["duration_ms"]; ok {
		t.Fatalf("REPL output should not use snake_case duration_ms: %s", output)
	}
	if parsed["exitCode"] != float64(0) {
		t.Fatalf("exitCode = %v; want 0", parsed["exitCode"])
	}
	if !strings.Contains(parsed["stdout"].(string), "2") {
		t.Fatalf("stdout = %q; want to contain 2", parsed["stdout"])
	}
}

// TestToolExecutorREPLIgnoresModelTimeout verifies the behavior covered by tool executor repl
// ignores model timeout.
func TestToolExecutorREPLIgnoresModelTimeout(t *testing.T) {
	exec := NewToolExecutor(t.TempDir())

	output, err := exec.Execute(context.Background(), "REPL", `{"language":"python","code":"import time; time.sleep(0.05); print(\"repl-ok\", end=\"\")","timeout_ms":1}`)
	if err != nil {
		t.Fatalf("REPL tool execution should ignore model timeout: %v", err)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("REPL output is not JSON: %v; output=%s", err, output)
	}
	if stdout, _ := parsed["stdout"].(string); stdout != "repl-ok" {
		t.Fatalf("stdout = %q; want repl-ok", stdout)
	}
}

// TestToolExecutorAskUserQuestionUsesInjectedHandler verifies the behavior covered by tool
// executor ask user question uses injected handler.
func TestToolExecutorAskUserQuestionUsesInjectedHandler(t *testing.T) {
	exec := NewToolExecutorWithAskUserQuestion(t.TempDir(), func(ctx context.Context, input string) (string, error) {
		if input != `{"question":"Pick","options":["a","b"]}` {
			t.Fatalf("input = %q", input)
		}
		return `{"question":"Pick","answer":"b","status":"answered"}`, nil
	})

	output, err := exec.Execute(context.Background(), "ask_user_question", `{"question":"Pick","options":["a","b"]}`)
	if err != nil {
		t.Fatalf("Execute ask_user_question: %v", err)
	}
	if !strings.Contains(output, `"answer":"b"`) {
		t.Fatalf("output = %q, want injected answer", output)
	}
}

// nonExecutingProbeInput implements the non executing probe input operation.
func nonExecutingProbeInput(toolName string, roots ...string) string {
	root := ""
	if len(roots) > 0 {
		root = roots[0]
	}
	kgInput := func(fields string) string {
		if strings.TrimSpace(root) == "" {
			if strings.TrimSpace(fields) == "" {
				return `{}`
			}
			return "{" + fields + "}"
		}
		if strings.TrimSpace(fields) == "" {
			return fmt.Sprintf(`{"cwd":%q}`, root)
		}
		return fmt.Sprintf(`{"cwd":%q,%s}`, root, fields)
	}
	switch toolName {
	case "bash", "web_fetch":
		return ""
	case "read_file":
		return `{}`
	case "write_file":
		return `{}`
	case "edit_file":
		return `{}`
	case "glob_search":
		return `{}`
	case "grep_search":
		return `{}`
	case "rg":
		return `{}`
	case "web_search":
		return `{}`
	case "todo_write":
		return `{}`
	case "skill":
		return `{}`
	case "agent":
		return `{}`
	case "automation":
		return `{"action":"status","run_id":"probe"}`
	case "railway":
		return `{"action":"status"}`
	case "video":
		return `{"action":"status"}`
	case "tool_search":
		return `{}`
	case "codebase_explore":
		return kgInput(`"max_files":1`)
	case "knowledge_graph_build":
		return kgInput("")
	case "knowledge_graph_update":
		return kgInput("")
	case "knowledge_graph_status":
		return kgInput("")
	case "knowledge_graph_search":
		return kgInput(`"query":"probe"`)
	case "knowledge_graph_query":
		return kgInput(`"query":"probe"`)
	case "knowledge_graph_impact":
		return kgInput("")
	case "knowledge_graph_review_context":
		return kgInput("")
	case "knowledge_graph_related_context":
		return kgInput(`"query":"probe"`)
	case "knowledge_graph_architecture":
		return kgInput("")
	case "knowledge_graph_embed":
		return kgInput("")
	case "knowledge_graph_semantic_search":
		return kgInput(`"query":"probe"`)
	case "knowledge_graph_export":
		return kgInput("")
	case "knowledge_graph_multi_search":
		if strings.TrimSpace(root) == "" {
			return `{"roots":["."],"query":"probe"}`
		}
		return fmt.Sprintf(`{"roots":[%q],"query":"probe"}`, root)
	case "knowledge_graph_mcp_manifest":
		return kgInput("")
	case "notebook_edit":
		return `{}`
	case "sleep":
		return `{}`
	case "send_user_message":
		return `{}`
	case "config":
		return `{}`
	case "enter_plan_mode":
		return `{}`
	case "exit_plan_mode":
		return `{}`
	case "structured_output":
		return `{}`
	case "repl":
		return `{}`
	case "powershell":
		return `{}`
	case "cmd":
		return `{}`
	case "ask_user_question":
		return `{}`
	case "task_create":
		return ``
	case "run_task_packet":
		return `{}`
	case "task_get":
		return `{}`
	case "task_list":
		return `{}`
	case "task_stop":
		return `{}`
	case "task_update":
		return `{}`
	case "task_output":
		return `{}`
	case "worker_create":
		return `{}`
	case "worker_get":
		return `{}`
	case "worker_observe":
		return `{}`
	case "worker_resolve_trust":
		return `{}`
	case "worker_await_ready":
		return `{}`
	case "worker_send_prompt":
		return `{}`
	case "worker_restart":
		return `{}`
	case "worker_terminate":
		return `{}`
	case "worker_observe_completion":
		return `{}`
	case "team_create":
		return `{}`
	case "team_list":
		return `{}`
	case "team_get":
		return `{}`
	case "team_delete":
		return `{}`
	case "team_orchestrate":
		return `{}`
	case "team_cleanup":
		return `{}`
	case "cron_create":
		return `{}`
	case "cron_delete":
		return `{}`
	case "cron_list":
		return `{}`
	case "lsp":
		return `{}`
	case "list_mcp_resources":
		return `{}`
	case "read_mcp_resource":
		return `{}`
	case "mcp_auth":
		return `{}`
	case "remote_trigger":
		return `{}`
	case "mcp":
		return `{}`
	case "testing_permission":
		return `{}`
	default:
		return `{}`
	}
}

// rustToolNameAliases implements the rust tool name aliases operation.
func rustToolNameAliases() map[string]string {
	return map[string]string{
		"bash":                         "bash",
		"read_file":                    "read_file",
		"write_file":                   "write_file",
		"edit_file":                    "edit_file",
		"glob_search":                  "glob_search",
		"grep_search":                  "grep_search",
		"rg":                           "rg",
		"WebFetch":                     "web_fetch",
		"WebSearch":                    "web_search",
		"TodoWrite":                    "todo_write",
		"Skill":                        "skill",
		"Agent":                        "agent",
		"Railway":                      "railway",
		"Video":                        "video",
		"ToolSearch":                   "tool_search",
		"CodebaseExplore":              "codebase_explore",
		"ModelRegistryStatus":          "model_registry_status",
		"ModelRoutePreview":            "model_route_preview",
		"KnowledgeGraphBuild":          "knowledge_graph_build",
		"KnowledgeGraphUpdate":         "knowledge_graph_update",
		"KnowledgeGraphStatus":         "knowledge_graph_status",
		"KnowledgeGraphSearch":         "knowledge_graph_search",
		"KnowledgeGraphQuery":          "knowledge_graph_query",
		"KnowledgeGraphImpact":         "knowledge_graph_impact",
		"KnowledgeGraphReviewContext":  "knowledge_graph_review_context",
		"KnowledgeGraphRelatedContext": "knowledge_graph_related_context",
		"KnowledgeGraphArchitecture":   "knowledge_graph_architecture",
		"KnowledgeGraphEmbed":          "knowledge_graph_embed",
		"KnowledgeGraphSemanticSearch": "knowledge_graph_semantic_search",
		"KnowledgeGraphExport":         "knowledge_graph_export",
		"KnowledgeGraphMultiSearch":    "knowledge_graph_multi_search",
		"KnowledgeGraphMCPManifest":    "knowledge_graph_mcp_manifest",
		"NotebookEdit":                 "notebook_edit",
		"Sleep":                        "sleep",
		"SendUserMessage":              "send_user_message",
		"Brief":                        "send_user_message",
		"Config":                       "config",
		"EnterPlanMode":                "enter_plan_mode",
		"ExitPlanMode":                 "exit_plan_mode",
		"StructuredOutput":             "structured_output",
		"REPL":                         "repl",
		"PowerShell":                   "powershell",
		"CMD":                          "cmd",
		"AskUserQuestion":              "ask_user_question",
		"TaskCreate":                   "task_create",
		"RunTaskPacket":                "run_task_packet",
		"TaskGet":                      "task_get",
		"TaskList":                     "task_list",
		"TaskStop":                     "task_stop",
		"TaskUpdate":                   "task_update",
		"TaskOutput":                   "task_output",
		"WorkerCreate":                 "worker_create",
		"WorkerGet":                    "worker_get",
		"WorkerObserve":                "worker_observe",
		"WorkerResolveTrust":           "worker_resolve_trust",
		"WorkerAwaitReady":             "worker_await_ready",
		"WorkerSendPrompt":             "worker_send_prompt",
		"WorkerRestart":                "worker_restart",
		"WorkerTerminate":              "worker_terminate",
		"WorkerObserveCompletion":      "worker_observe_completion",
		"TeamCreate":                   "team_create",
		"TeamList":                     "team_list",
		"TeamGet":                      "team_get",
		"TeamStatus":                   "team_get",
		"TeamDelete":                   "team_delete",
		"TeamOrchestrate":              "team_orchestrate",
		"TeamCleanup":                  "team_cleanup",
		"CronCreate":                   "cron_create",
		"CronDelete":                   "cron_delete",
		"CronList":                     "cron_list",
		"LSP":                          "lsp",
		"ListMcpResources":             "list_mcp_resources",
		"ReadMcpResource":              "read_mcp_resource",
		"McpAuth":                      "mcp_auth",
		"RemoteTrigger":                "remote_trigger",
		"MCP":                          "mcp",
		"TestingPermission":            "testing_permission",
	}
}

// TestRailwayMCPConfigAction verifies the behavior covered by railway mcp config action.
func TestRailwayMCPConfigAction(t *testing.T) {
	exec := NewToolExecutor(t.TempDir())
	output, err := exec.Execute(context.Background(), "railway", `{"action":"mcp_config","server_name":"railway"}`)
	if err != nil {
		t.Fatalf("railway mcp_config: %v", err)
	}
	var got struct {
		ServerName string                            `json:"server_name"`
		MCPServers map[string]map[string]interface{} `json:"mcpServers"`
		AuthModes  []string                          `json:"auth_modes"`
		NextSteps  []string                          `json:"next_steps"`
	}
	if err := json.Unmarshal([]byte(output), &got); err != nil {
		t.Fatalf("decode output: %v\n%s", err, output)
	}
	if got.ServerName != "railway" {
		t.Fatalf("server_name = %q, want railway", got.ServerName)
	}
	server := got.MCPServers["railway"]
	if server == nil {
		t.Fatalf("missing railway server in %#v", got.MCPServers)
	}
	if server["type"] != "stdio" || server["command"] != "npx" {
		t.Fatalf("unexpected server config: %#v", server)
	}
	args, ok := server["args"].([]interface{})
	if !ok || len(args) != 2 || args[0] != "-y" || args[1] != "@railway/mcp-server" {
		t.Fatalf("args = %#v, want [-y @railway/mcp-server]", server["args"])
	}
	if len(got.AuthModes) == 0 || len(got.NextSteps) == 0 {
		t.Fatalf("expected auth guidance and next steps: %#v", got)
	}
}

// TestAutoByTasteGateBlocksImplementationTool verifies the behavior covered by AutoByTaste gate
// blocks implementation tool.
func TestAutoByTasteGateBlocksImplementationTool(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	result := state.CheckToolAllowed("write_file", `{"path":"internal/runtime/foo.go","content":"package runtime"}`)
	if !result.Blocked {
		t.Fatalf("write_file should be blocked")
	}
}

// TestAutoByTasteGateAllowsImplementationToolInDangerFullAccess verifies the behavior covered
// by AutoByTaste gate allows implementation tool in danger full access.
func TestAutoByTasteGateAllowsImplementationToolInDangerFullAccess(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	result := state.CheckToolAllowed("write_file", `{"path":"internal/runtime/foo.go","content":"package runtime"}`, PermissionDangerFull)
	if result.Blocked {
		t.Fatalf("write_file should be allowed in danger full access: %+v", result)
	}
}

// TestAutoByTasteGateAllowsSpecWrite verifies the behavior covered by AutoByTaste gate allows
// spec write.
func TestAutoByTasteGateAllowsSpecWrite(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	result := state.CheckToolAllowed("write_file", `{"path":"docs/AutoByTaste/specs/2026-05-08-demo-design.md","content":"# Demo"}`)
	if result.Blocked {
		t.Fatalf("spec write should be allowed: %+v", result)
	}
}
