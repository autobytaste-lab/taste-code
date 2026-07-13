// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ToolExecutor: permission checks → hooks → built-in handler dispatch → result capture. PermissionPolicy gates execution, HookConfig fires pre/post shell hooks, then delegates to the appropriate handler function by tool name.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	goruntime "runtime"
	"strings"
	"sync"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	browsertools "github.com/autobytaste-lab/tastecode-go/internal/tools/browser"
)

// toJSON marshals a value to JSON string.
func toJSON(v interface{}) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// toolExecutor implements ToolExecutor by dispatching to registered tools.
type toolExecutor struct {
	fileOps                    *tools.FileOps
	baseDir                    string
	todoBaseDir                string
	todoSessionID              string
	todoSessionPath            string
	defaultAgentProvider       string
	defaultAgentModel          string
	defaultAgentBaseURL        string
	defaultAgentOpenAIAPI      string
	defaultAgentAuth           string
	defaultAgentOAuthProvider  string
	defaultAgentOAuthTokenEnv  string
	defaultAgentOAuthTokenPath string
	askUserQuestion            AskUserQuestionHandler
	mcpManager                 *mcppkg.McpServerManager
	windowsTerminalBackend     WindowsTerminalBackend
	mcpApprovalPrompter        PermissionPrompter
	mcpApprovalMu              sync.Mutex
	mcpApprovalGrants          map[string]struct{}
	browserManager             *browsertools.Manager
	teamMonitorPublisher       TeamMonitorPublisher
	todoKV                     *kvstore.Store
	hostGOOS                   string
}

type searchPromptContextKey struct{}

func contextWithSearchPrompt(ctx context.Context, prompt string) context.Context {
	if strings.TrimSpace(prompt) == "" {
		return ctx
	}
	return context.WithValue(ctx, searchPromptContextKey{}, prompt)
}

func searchPromptFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	prompt, _ := ctx.Value(searchPromptContextKey{}).(string)
	return prompt
}

// NewToolExecutor creates a new tool executor with the given base directory.
func NewToolExecutor(baseDir string) ToolExecutor {
	return &toolExecutor{
		baseDir: baseDir,
		fileOps: tools.NewFileOps(baseDir),
	}
}

func (t *toolExecutor) SetWindowsTerminalBackend(backend WindowsTerminalBackend) {
	if t == nil {
		return
	}
	t.windowsTerminalBackend = backend
}

// AskUserQuestionHandler handles ask_user_question without directly reading process stdin.
type AskUserQuestionHandler func(ctx context.Context, input string) (string, error)

// NewToolExecutorWithAskUserQuestion creates a tool executor with an injected ask_user_question handler.
func NewToolExecutorWithAskUserQuestion(baseDir string, handler AskUserQuestionHandler) ToolExecutor {
	return &toolExecutor{
		baseDir:         baseDir,
		fileOps:         tools.NewFileOps(baseDir),
		askUserQuestion: handler,
	}
}

// NewToolExecutorWithMCP creates a tool executor with configured MCP server transports.
func NewToolExecutorWithMCP(baseDir string, manager *mcppkg.McpServerManager) ToolExecutor {
	return &toolExecutor{
		baseDir:    baseDir,
		fileOps:    tools.NewFileOps(baseDir),
		mcpManager: manager,
	}
}

// NewToolExecutorWithMCPApproval constructs and returns tool executor with mcp approval.
func NewToolExecutorWithMCPApproval(baseDir string, manager *mcppkg.McpServerManager, prompter PermissionPrompter) ToolExecutor {
	return &toolExecutor{
		baseDir:             baseDir,
		fileOps:             tools.NewFileOps(baseDir),
		mcpManager:          manager,
		mcpApprovalPrompter: prompter,
	}
}

// NewToolExecutorWithAskUserQuestionAndMCP creates a tool executor with both TUI question handling and MCP transports.
func NewToolExecutorWithAskUserQuestionAndMCP(baseDir string, handler AskUserQuestionHandler, manager *mcppkg.McpServerManager) ToolExecutor {
	return &toolExecutor{
		baseDir:         baseDir,
		fileOps:         tools.NewFileOps(baseDir),
		askUserQuestion: handler,
		mcpManager:      manager,
	}
}

// NewToolExecutorWithAskUserQuestionMCPAndApproval constructs and returns tool executor with
// ask user question mcp and approval.
func NewToolExecutorWithAskUserQuestionMCPAndApproval(baseDir string, handler AskUserQuestionHandler, manager *mcppkg.McpServerManager, prompter PermissionPrompter) ToolExecutor {
	return &toolExecutor{
		baseDir:             baseDir,
		fileOps:             tools.NewFileOps(baseDir),
		askUserQuestion:     handler,
		mcpManager:          manager,
		mcpApprovalPrompter: prompter,
	}
}

// AgentDefaultRoute carries the active chat composer route that should be used
// as the default for agent/team lanes when a lane does not set an explicit
// provider.
type AgentDefaultRoute struct {
	Provider       string
	Model          string
	BaseURL        string
	OpenAIAPI      string
	Auth           string
	OAuthProvider  string
	OAuthTokenEnv  string
	OAuthTokenPath string
}

type agentDefaultRouteContextKey struct{}

// ContextWithAgentDefaultRoute stores the per-turn default provider route for
// child agent/team lane creation. This lets desktop/web chat model selection
// override executor defaults that may have been captured when the chat runtime
// was originally constructed.
func ContextWithAgentDefaultRoute(ctx context.Context, route AgentDefaultRoute) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	route = trimAgentDefaultRoute(route)
	if route.empty() {
		return ctx
	}
	return context.WithValue(ctx, agentDefaultRouteContextKey{}, route)
}

// AgentDefaultRouteFromContext returns the per-turn child-agent default route.
func AgentDefaultRouteFromContext(ctx context.Context) (AgentDefaultRoute, bool) {
	if ctx == nil {
		return AgentDefaultRoute{}, false
	}
	route, ok := ctx.Value(agentDefaultRouteContextKey{}).(AgentDefaultRoute)
	if !ok {
		return AgentDefaultRoute{}, false
	}
	route = trimAgentDefaultRoute(route)
	return route, !route.empty()
}

func trimAgentDefaultRoute(route AgentDefaultRoute) AgentDefaultRoute {
	return AgentDefaultRoute{
		Provider:       strings.TrimSpace(route.Provider),
		Model:          strings.TrimSpace(route.Model),
		BaseURL:        strings.TrimSpace(route.BaseURL),
		OpenAIAPI:      strings.TrimSpace(route.OpenAIAPI),
		Auth:           strings.TrimSpace(route.Auth),
		OAuthProvider:  strings.TrimSpace(route.OAuthProvider),
		OAuthTokenEnv:  strings.TrimSpace(route.OAuthTokenEnv),
		OAuthTokenPath: strings.TrimSpace(route.OAuthTokenPath),
	}
}

func (route AgentDefaultRoute) empty() bool {
	return route.Provider == "" && route.Model == "" && route.BaseURL == "" && route.OpenAIAPI == "" && route.Auth == "" && route.OAuthProvider == "" && route.OAuthTokenEnv == "" && route.OAuthTokenPath == ""
}

// NewToolExecutorWithAskUserQuestionMCPApprovalAndAgentDefaults creates a tool
// executor for chat runtimes and lets team-created agent lanes inherit the
// active chat composer provider unless the lane sets provider explicitly.
func NewToolExecutorWithAskUserQuestionMCPApprovalAndAgentDefaults(baseDir string, handler AskUserQuestionHandler, manager *mcppkg.McpServerManager, prompter PermissionPrompter, defaults AgentDefaultRoute) ToolExecutor {
	return &toolExecutor{
		baseDir:                    baseDir,
		fileOps:                    tools.NewFileOps(baseDir),
		askUserQuestion:            handler,
		mcpManager:                 manager,
		mcpApprovalPrompter:        prompter,
		defaultAgentProvider:       strings.TrimSpace(defaults.Provider),
		defaultAgentModel:          strings.TrimSpace(defaults.Model),
		defaultAgentBaseURL:        strings.TrimSpace(defaults.BaseURL),
		defaultAgentOpenAIAPI:      strings.TrimSpace(defaults.OpenAIAPI),
		defaultAgentAuth:           strings.TrimSpace(defaults.Auth),
		defaultAgentOAuthProvider:  strings.TrimSpace(defaults.OAuthProvider),
		defaultAgentOAuthTokenEnv:  strings.TrimSpace(defaults.OAuthTokenEnv),
		defaultAgentOAuthTokenPath: strings.TrimSpace(defaults.OAuthTokenPath),
	}
}

var _ ToolExecutor = (*toolExecutor)(nil) // compile-time check

// toolExecutor.SetSearchParallelism sets search parallelism for the toolExecutor receiver.
func (t *toolExecutor) SetSearchParallelism(n int) {
	if t == nil || t.fileOps == nil {
		return
	}
	t.fileOps.SetSearchParallelism(n)
}

// SetTeamMonitorPublisher sets the live team monitor event publisher used by team tools.
func (t *toolExecutor) SetTeamMonitorPublisher(publisher TeamMonitorPublisher) {
	if t == nil {
		return
	}
	t.teamMonitorPublisher = publisher
}

// toolExecutor.BindTodoSession implements the bind todo session operation for the toolExecutor
// receiver.
func (t *toolExecutor) BindTodoSession(workspaceRoot, sessionID, persistencePath string) {
	if t == nil {
		return
	}
	t.todoBaseDir = strings.TrimSpace(workspaceRoot)
	t.todoSessionID = strings.TrimSpace(sessionID)
	if t.todoSessionID == "" {
		t.todoSessionPath = strings.TrimSpace(persistencePath)
	} else {
		t.todoSessionPath = ""
	}
}

// Execute dispatches a tool call to the appropriate handler.

func (t *toolExecutor) handleTeamCreate(ctx context.Context, input string) (string, error) {
	defaults := AgentDefaultRoute{
		Provider:       t.defaultAgentProvider,
		Model:          t.defaultAgentModel,
		BaseURL:        t.defaultAgentBaseURL,
		OpenAIAPI:      t.defaultAgentOpenAIAPI,
		Auth:           t.defaultAgentAuth,
		OAuthProvider:  t.defaultAgentOAuthProvider,
		OAuthTokenEnv:  t.defaultAgentOAuthTokenEnv,
		OAuthTokenPath: t.defaultAgentOAuthTokenPath,
	}
	if turnDefaults, ok := AgentDefaultRouteFromContext(ctx); ok {
		defaults = turnDefaults
	}
	return handleTeamCreateBuiltinWithDefaults(input, defaults, t.teamMonitorPublisher)
}

// toolExecutor.Execute implements the execute operation for the toolExecutor receiver.
func (t *toolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	canonicalName := canonicalExecutorToolName(toolName)
	hostGOOS := goruntime.GOOS
	if t != nil && strings.TrimSpace(t.hostGOOS) != "" {
		hostGOOS = strings.TrimSpace(t.hostGOOS)
	}
	if isMVPToolName(canonicalName) && !isHostCompatibleToolNameForGOOS(canonicalName, hostGOOS) {
		return "", fmt.Errorf("tool %s is not available on %s (%s); %s", canonicalName, hostOSDisplayName(hostGOOS), hostGOOS, hostToolSelectionGuidance(hostGOOS))
	}
	switch canonicalName {
	case "read_file":
		return t.handleReadFile(input)
	case "write_file":
		return t.handleWriteFile(input)
	case "edit_file":
		return t.handleEditFile(input)
	case "glob_search":
		return t.handleGlobSearch(input)
	case "grep_search", "rg":
		return t.handleGrepSearch(ctx, input)
	case "bash":
		return t.handleBash(ctx, input)
	case "web_fetch":
		return t.handleWebFetch(ctx, input)
	case "lsp":
		return handleLSP(input)
	case "web_search":
		return t.handleWebSearch(ctx, input)
	case "todo_write":
		return t.handleTodoWrite(input)
	case "storage_status", "storage_migrate":
		return handleRuntimeStorageStatusTool(t.baseDir, input)
	case "storage_doctor":
		return handleRuntimeStorageDoctorTool(t.baseDir, input)
	case "skill":
		return t.handleSkill(input)
	case "tool_search":
		return handleToolSearchBuiltin(input)
	case "codebase_explore":
		return t.handleCodebaseExplore(ctx, input)
	case "model_registry_status", "model_route_preview", "work_ledger", "work_ledger_prune":
		return executeBuiltinTool(canonicalName, input)
	case "knowledge_graph_build", "knowledge_graph_update", "knowledge_graph_status", "knowledge_graph_search",
		"knowledge_graph_query", "knowledge_graph_impact", "knowledge_graph_review_context", "knowledge_graph_related_context",
		"knowledge_graph_architecture", "knowledge_graph_embed", "knowledge_graph_semantic_search",
		"knowledge_graph_export", "knowledge_graph_multi_search", "knowledge_graph_mcp_manifest":
		return executeBuiltinTool(canonicalName, input)
	case "notebook_edit":
		return t.handleNotebookEdit(input)
	case "sleep":
		return t.handleSleep(input)
	case "send_user_message":
		return t.handleBrief(input)
	case "config":
		return t.handleConfig(input)
	case "enter_plan_mode":
		return t.handleEnterPlanMode()
	case "exit_plan_mode":
		return t.handleExitPlanMode()
	case "structured_output":
		return t.handleStructuredOutput(input)
	case "repl":
		return t.handleREPL(ctx, input)
	case "powershell":
		return t.handlePowerShell(ctx, input)
	case "cmd":
		return t.handleCmd(ctx, input)
	case "windows_status":
		return t.handleWindowsStatus(ctx, input)
	case "ask_user_question":
		if t.askUserQuestion != nil {
			return t.askUserQuestion(ctx, input)
		}
		return executeBuiltinTool(canonicalName, input)
	case "macos_system_profiler":
		return handleMacOSSystemProfiler(ctx, input)
	case "macos_spotlight_search":
		return handleMacOSSpotlightSearch(ctx, input, t.baseDir)
	case "macos_app_list":
		return handleMacOSAppList(input)
	case "macos_open":
		return handleMacOSOpen(ctx, input, t.baseDir)
	case "macos_screen_record":
		return handleMacOSScreenRecord(ctx, input, t.baseDir)
	case "macos_vm_service_screenshot":
		return handleMacOSVMServiceScreenshot(ctx, input, t.baseDir)
	case "browser_start", "browser_navigate", "browser_snapshot", "browser_screenshot", "browser_click", "browser_type", "browser_press", "browser_close":
		return t.handleBrowser(ctx, canonicalName, input)
	case "windows_terminal.open", "windows_terminal.focus", "windows_terminal.snapshot", "windows_terminal.send_text", "windows_terminal.send_command", "windows_terminal.shortcut", "windows_terminal.close":
		return t.handleWindowsTerminalTool(ctx, canonicalName, input)
	case "windows_computer.use", "windows_computer.app", "windows_computer.powershell", "windows_computer.screenshot", "windows_computer.snapshot", "windows_computer.click", "windows_computer.type", "windows_computer.scroll", "windows_computer.move", "windows_computer.shortcut", "windows_computer.wait", "windows_computer.wait_for", "windows_computer.multi_select", "windows_computer.multi_edit", "windows_computer.clipboard", "windows_computer.process", "windows_computer.notification", "windows_computer.filesystem", "windows_computer.registry", "windows_computer.scrape":
		return t.handleWindowsComputerUseTool(ctx, canonicalName, input)
	case "agent":
		return t.handleAgent(ctx, input)
	case "autonomous":
		return handleAutonomousBuiltinWithContext(ctx, input)
	case "automation":
		return handleAutomationBuiltin(input)
	case "railway":
		return handleRailwayBuiltinWithWorkspace(input, t.baseDir)
	case "video":
		return t.handleVideo(ctx, input)
	case "voice":
		return t.handleVoice(ctx, input)
	case "task_create", "run_task_packet", "task_get", "task_list", "task_stop", "task_update", "task_output",
		"team_list", "team_get", "team_delete", "team_orchestrate", "team_cleanup", "cron_create", "cron_delete", "cron_list",
		"remote_trigger", "testing_permission":
		return executeBuiltinTool(canonicalName, input)
	case "team_create":
		return t.handleTeamCreate(ctx, input)
	case "list_mcp_resources":
		if t.mcpManager != nil {
			return t.handleMcpListResources(ctx, input)
		}
		return executeBuiltinTool(canonicalName, input)
	case "read_mcp_resource":
		if t.mcpManager != nil {
			return t.handleMcpReadResource(ctx, input)
		}
		return executeBuiltinTool(canonicalName, input)
	case "mcp_auth":
		if t.mcpManager != nil {
			return t.handleMcpAuth(ctx, input)
		}
		return executeBuiltinTool(canonicalName, input)
	case "mcp":
		if t.mcpManager != nil {
			return t.handleMcpTool(ctx, input)
		}
		return executeBuiltinTool(canonicalName, input)
	case "insertions", "deletions":
		return "The names \"insertions\" and \"deletions\" are diff-stat fields, not executable tools. Use read_file, edit_file, write_file, or bash/git diff to inspect or change files.", nil
	case "worker_create":
		return handleWorkerCreate(input)
	case "worker_get":
		return handleWorkerGet(input)
	case "worker_observe":
		return handleWorkerObserve(input)
	case "worker_resolve_trust":
		return handleWorkerResolveTrust(input)
	case "worker_await_ready":
		return handleWorkerAwaitReady(input)
	case "worker_send_prompt":
		return handleWorkerSendPrompt(input)
	case "worker_restart":
		return handleWorkerRestart(input)
	case "worker_terminate":
		return handleWorkerTerminate(input)
	case "worker_observe_completion":
		return handleWorkerObserveCompletion(input)
	default:
		// Keep compatibility for any legacy Worker* spelling not covered above.
		if strings.HasPrefix(strings.TrimSpace(toolName), "Worker") {
			return t.handleWorkerTool(toolName, input)
		}
		return "", fmt.Errorf("unknown tool: %s", toolName)
	}
}

// canonicalExecutorToolName implements the canonical executor tool name operation.
func canonicalExecutorToolName(toolName string) string {
	trimmed := strings.TrimSpace(toolName)
	if isMVPToolName(trimmed) {
		return trimmed
	}
	normalized := NormalizeToolName(trimmed)
	if isMVPToolName(normalized) {
		return normalized
	}
	legacyAliases := map[string]string{
		"askuserquestion":              "ask_user_question",
		"brief":                        "send_user_message",
		"config":                       "config",
		"enterplanmode":                "enter_plan_mode",
		"exitplanmode":                 "exit_plan_mode",
		"editfile":                     "edit_file",
		"globsearch":                   "glob_search",
		"grepsearch":                   "grep_search",
		"ripgrep":                      "rg",
		"notebookedit":                 "notebook_edit",
		"powershell":                   "powershell",
		"railway":                      "railway",
		"readfile":                     "read_file",
		"readmcpresource":              "read_mcp_resource",
		"repl":                         "repl",
		"sendusermessage":              "send_user_message",
		"skill":                        "skill",
		"sleep":                        "sleep",
		"structuredoutput":             "structured_output",
		"todowrite":                    "todo_write",
		"toolsearch":                   "tool_search",
		"codebaseexplore":              "codebase_explore",
		"modelregistrystatus":          "model_registry_status",
		"modelroutepreview":            "model_route_preview",
		"knowledgegraphbuild":          "knowledge_graph_build",
		"knowledgegraphupdate":         "knowledge_graph_update",
		"knowledgegraphstatus":         "knowledge_graph_status",
		"knowledgegraphsearch":         "knowledge_graph_search",
		"knowledgegraphquery":          "knowledge_graph_query",
		"knowledgegraphimpact":         "knowledge_graph_impact",
		"knowledgegraphreviewcontext":  "knowledge_graph_review_context",
		"knowledgegraphrelatedcontext": "knowledge_graph_related_context",
		"knowledgegrapharchitecture":   "knowledge_graph_architecture",
		"knowledgegraphembed":          "knowledge_graph_embed",
		"knowledgegraphsemanticsearch": "knowledge_graph_semantic_search",
		"knowledgegraphexport":         "knowledge_graph_export",
		"knowledgegraphmultisearch":    "knowledge_graph_multi_search",
		"knowledgegraphmcpmanifest":    "knowledge_graph_mcp_manifest",
		"listmcpresources":             "list_mcp_resources",
		"mcpauth":                      "mcp_auth",
		"macosapplist":                 "macos_app_list",
		"macosopen":                    "macos_open",
		"macosscreenrecord":            "macos_screen_record",
		"macosvmservicescreenshot":     "macos_vm_service_screenshot",
		"macosspotlightsearch":         "macos_spotlight_search",
		"macossystemprofiler":          "macos_system_profiler",
		"remotetrigger":                "remote_trigger",
		"runtaskpacket":                "run_task_packet",
		"taskcreate":                   "task_create",
		"taskget":                      "task_get",
		"tasklist":                     "task_list",
		"taskoutput":                   "task_output",
		"taskstop":                     "task_stop",
		"taskupdate":                   "task_update",
		"workercreate":                 "worker_create",
		"workerget":                    "worker_get",
		"workerobserve":                "worker_observe",
		"workerresolvetrust":           "worker_resolve_trust",
		"workerawaitready":             "worker_await_ready",
		"workersendprompt":             "worker_send_prompt",
		"workerrestart":                "worker_restart",
		"workerterminate":              "worker_terminate",
		"workerobservecompletion":      "worker_observe_completion",
		"teamcreate":                   "team_create",
		"teamlist":                     "team_list",
		"teamget":                      "team_get",
		"teamstatus":                   "team_get",
		"teamdelete":                   "team_delete",
		"teamorchestrate":              "team_orchestrate",
		"teamcleanup":                  "team_cleanup",
		"croncreate":                   "cron_create",
		"crondelete":                   "cron_delete",
		"cronlist":                     "cron_list",
		"testingpermission":            "testing_permission",
		"webfetch":                     "web_fetch",
		"websearch":                    "web_search",
		"writefile":                    "write_file",
	}
	if canonical, ok := legacyAliases[normalized]; ok {
		return canonical
	}
	return normalized
}
