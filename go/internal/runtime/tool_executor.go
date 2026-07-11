// ToolExecutor: permission checks → hooks → built-in handler dispatch → result capture. PermissionPolicy gates execution, HookConfig fires pre/post shell hooks, then delegates to the appropriate handler function by tool name.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	"github.com/autobytaste-lab/tastecode-go/internal/lsp"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/tools"
	browsertools "github.com/autobytaste-lab/tastecode-go/internal/tools/browser"
	"github.com/autobytaste-lab/tastecode-go/internal/tools/notebook"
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

// toolExecutor.handleReadFile implements the handle read file operation for the toolExecutor receiver.
func (t *toolExecutor) handleReadFile(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		path := strings.TrimSpace(input)
		if path == "" {
			return "", fmt.Errorf("read_file requires a file path")
		}
		output, err := t.fileOps.ReadFile(path, nil, nil)
		if err != nil {
			return "", err
		}
		result, _ := toJSON(output)
		return result, nil
	}

	path, _ := params["path"].(string)
	if path == "" {
		return "", fmt.Errorf("read_file requires a file path")
	}

	var offset *int
	if v, ok := intPointerFromToolNumber(params["offset"]); ok {
		offset = v
	}
	var limit *int
	if v, ok := intPointerFromToolNumber(params["limit"]); ok {
		limit = v
	}

	output, err := t.fileOps.ReadFile(path, offset, limit)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

// toolExecutor.handleWriteFile implements the handle write file operation for the toolExecutor
// receiver.
func (t *toolExecutor) handleWriteFile(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		parts := strings.SplitN(input, "\n", 2)
		if len(parts) < 2 {
			return "", fmt.Errorf("write_file requires path and content")
		}
		path := strings.TrimSpace(parts[0])
		content := parts[1]
		output, err := t.fileOps.WriteFile(path, content)
		if err != nil {
			return "", err
		}
		result, _ := toJSON(output)
		return result, nil
	}

	path, _ := params["path"].(string)
	content, _ := params["content"].(string)
	output, err := t.fileOps.WriteFile(path, content)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

// toolExecutor.handleEditFile implements the handle edit file operation for the toolExecutor receiver.
func (t *toolExecutor) handleEditFile(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		parts := strings.SplitN(input, "\n", 3)
		if len(parts) < 3 {
			return "", fmt.Errorf("edit_file requires path, old_string, and new_string")
		}
		path := strings.TrimSpace(parts[0])
		oldStr := parts[1]
		newStr := parts[2]
		output, err := t.fileOps.EditFile(path, oldStr, newStr, false)
		if err != nil {
			return "", err
		}
		result, _ := toJSON(output)
		return result, nil
	}

	path, _ := params["path"].(string)
	oldStr, _ := params["old_string"].(string)
	newStr, _ := params["new_string"].(string)
	replaceAll := false
	if r, ok := params["replace_all"].(bool); ok {
		replaceAll = r
	}
	output, err := t.fileOps.EditFile(path, oldStr, newStr, replaceAll)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

// toolExecutor.handleGlobSearch implements the handle glob search operation for the
// toolExecutor receiver.
func (t *toolExecutor) handleGlobSearch(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		pattern := strings.TrimSpace(input)
		if pattern == "" {
			return "", fmt.Errorf("glob_search requires a glob pattern")
		}
		output, err := t.fileOps.GlobFiles(pattern, nil)
		if err != nil {
			return "", err
		}
		result, _ := toJSON(output)
		return result, nil
	}

	pattern, _ := params["pattern"].(string)
	if pattern == "" {
		return "", fmt.Errorf("glob_search requires a glob pattern")
	}
	var path *string
	if p, ok := params["path"].(string); ok && p != "" {
		path = &p
	}
	output, err := t.fileOps.GlobFiles(pattern, path)
	if err != nil {
		return "", err
	}
	result, _ := toJSON(output)
	return result, nil
}

// toolExecutor.handleGrepSearch implements the handle grep search operation for the
// toolExecutor receiver.
func (t *toolExecutor) handleGrepSearch(ctx context.Context, input string) (string, error) {
	_ = ctx
	var grepInput tools.GrepSearchInput
	normalizedInput := input
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err == nil {
		coerceToolUintFields(params, "-B", "-A", "-C", "context", "head_limit", "offset", "before", "after")
		if data, err := json.Marshal(params); err == nil {
			normalizedInput = string(data)
		}
	}
	if err := json.Unmarshal([]byte(normalizedInput), &grepInput); err != nil {
		parts := strings.SplitN(input, "\n", 3)
		if len(parts) < 2 {
			return "", fmt.Errorf("grep_search requires pattern and glob")
		}
		pattern := strings.TrimSpace(parts[0])
		globPattern := strings.TrimSpace(parts[1])
		beforeCtx := uint(0)
		afterCtx := uint(0)
		if len(parts) >= 3 {
			fmt.Sscanf(parts[2], "%d,%d", &beforeCtx, &afterCtx)
		}
		grepInput = tools.GrepSearchInput{
			Pattern: pattern,
			Glob:    &globPattern,
			Before:  &beforeCtx,
			After:   &afterCtx,
		}
	} else {
		// Accept legacy friendly aliases in addition to the ripgrep-style -A/-B
		// JSON keys exposed in the schema.
		if params != nil {
			if grepInput.Before == nil {
				if v, ok := uintPointerFromToolNumber(params["before"]); ok {
					grepInput.Before = v
				}
			}
			if grepInput.After == nil {
				if v, ok := uintPointerFromToolNumber(params["after"]); ok {
					grepInput.After = v
				}
			}
		}
	}
	if strings.TrimSpace(grepInput.Pattern) == "" {
		return "", fmt.Errorf("grep_search requires a pattern")
	}
	applyPromptSearchDefaults(searchPromptFromContext(ctx), &grepInput)

	policy := applySearchPolicyToGrepInput(t.baseDir, &grepInput)
	output, err := t.fileOps.GrepSearch(&grepInput)
	if err != nil {
		return "", err
	}
	applySearchPolicyToGrepOutput(policy, output)
	result, _ := toJSON(output)
	return result, nil
}

func intPointerFromToolNumber(value interface{}) (*int, bool) {
	switch v := value.(type) {
	case float64:
		n := int(v)
		return &n, true
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return nil, false
		}
		return &parsed, true
	default:
		return nil, false
	}
}

func uintPointerFromToolNumber(value interface{}) (*uint, bool) {
	switch v := value.(type) {
	case float64:
		if v < 0 {
			return nil, false
		}
		n := uint(v)
		return &n, true
	case string:
		parsed, err := strconv.ParseUint(strings.TrimSpace(v), 10, 0)
		if err != nil {
			return nil, false
		}
		n := uint(parsed)
		return &n, true
	default:
		return nil, false
	}
}

func coerceToolUintFields(params map[string]interface{}, fields ...string) {
	for _, field := range fields {
		value, ok := params[field]
		if !ok {
			continue
		}
		parsed, ok := uintPointerFromToolNumber(value)
		if !ok {
			continue
		}
		params[field] = *parsed
	}
}

// toolExecutor.handleBash implements the handle bash operation for the toolExecutor receiver.
func (t *toolExecutor) handleBash(ctx context.Context, input string) (string, error) {
	bashInput := parseBashToolInput(input)
	if strings.TrimSpace(bashInput.Command) == "" {
		return "", fmt.Errorf("bash requires a command")
	}
	bashInput = disableModelBashTimeouts(bashInput)
	if DangerouslyDisableSandboxFromContext(ctx) {
		disable := true
		bashInput.DangerouslyDisableSandbox = &disable
	}
	if strings.TrimSpace(t.baseDir) != "" {
		bashInput.Command = normalizeAssistantBashPathOperands(bashInput.Command, t.baseDir)
		bashInput.Command = "cd " + shellQuote(t.baseDir) + " && " + bashInput.Command
	}
	if _, err := t.prepareInteractiveBashStdin(ctx, &bashInput); err != nil {
		return "", err
	}
	output, err := tools.ExecuteBash(ctx, bashInput)
	if err != nil {
		result, _ := toJSON(output)
		if strings.TrimSpace(result) == "" || result == "null" {
			result = output.Stderr
		}
		return result, err
	}
	result, err := toJSON(output)
	if err != nil {
		return "", err
	}
	if err := shellOutputFailure(output, "bash command"); err != nil {
		return result, err
	}
	return result, nil
}

// toolExecutor.prepareInteractiveBashStdin prompts the active chat UI for stdin when the
// bash call explicitly asks for interactive input and did not already provide stdin.
func (t *toolExecutor) prepareInteractiveBashStdin(ctx context.Context, input *tools.BashCommandInput) (bool, error) {
	if t == nil || input == nil || input.Interactive == nil || !*input.Interactive {
		return false, nil
	}
	if input.Stdin != nil || input.Input != nil {
		return false, nil
	}
	if t.askUserQuestion == nil {
		return false, fmt.Errorf("bash interactive input requested but no chat prompt handler is available; provide stdin/input explicitly")
	}
	question := strings.TrimSpace(derefString(input.InteractivePrompt))
	if question == "" {
		question = "The bash command is requesting interactive input (for example a password, secret, token, or confirmation). Enter the text to send to stdin."
	}
	payload, _ := toJSON(map[string]interface{}{"question": question})
	answerJSON, err := t.askUserQuestion(ctx, payload)
	if err != nil {
		return false, err
	}
	stdin := extractAskUserAnswer(answerJSON)
	if stdin != "" && !strings.HasSuffix(stdin, "\n") {
		stdin += "\n"
	}
	input.Stdin = &stdin
	input.Interactive = nil
	return true, nil
}

func extractAskUserAnswer(answer string) string {
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return ""
	}
	var decoded struct {
		Answer string `json:"answer"`
	}
	if err := json.Unmarshal([]byte(answer), &decoded); err == nil && decoded.Answer != "" {
		return decoded.Answer
	}
	return answer
}

func mustMarshalBashInput(input tools.BashCommandInput) string {
	data, err := json.Marshal(input)
	if err != nil {
		return input.Command
	}
	return string(data)
}

// normalizeAssistantBashPathOperands implements the normalize assistant bash path operands operation.
func normalizeAssistantBashPathOperands(command string, workspaceRoot string) string {
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if strings.TrimSpace(command) == "" || workspaceRoot == "" {
		return command
	}
	gitRoot := nearestGitRoot(workspaceRoot)
	if gitRoot == "" {
		gitRoot = workspaceRoot
	}
	return rewriteShellCommandWords(command, func(word string) string {
		return normalizeAssistantBashPathWord(word, workspaceRoot, gitRoot)
	})
}

// normalizeAssistantBashPathWord implements the normalize assistant bash path word operation.
func normalizeAssistantBashPathWord(word string, workspaceRoot string, gitRoot string) string {
	trimmed := strings.TrimSpace(word)
	if trimmed == "" || filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "-") {
		return word
	}
	if strings.ContainsAny(trimmed, "$`*?[]{};|&<>()\n\r") {
		return word
	}
	if trimmed == "." || trimmed == ".." || strings.HasPrefix(trimmed, "../") || strings.Contains(trimmed, "/../") {
		return word
	}
	if strings.Contains(trimmed, "=") && !strings.Contains(trimmed, "/") {
		return word
	}
	if !looksLikeWorkspacePathOperand(trimmed) {
		return word
	}
	workspaceCandidate := filepath.Clean(filepath.Join(workspaceRoot, trimmed))
	if pathExists(workspaceCandidate) {
		return workspaceCandidate
	}
	if gitRoot != "" && gitRoot != workspaceRoot {
		gitCandidate := filepath.Clean(filepath.Join(gitRoot, trimmed))
		if pathExists(gitCandidate) {
			return gitCandidate
		}
	}
	return word
}

// looksLikeWorkspacePathOperand implements the looks like workspace path operand operation.
func looksLikeWorkspacePathOperand(word string) bool {
	if strings.Contains(word, "/") {
		return true
	}
	if strings.HasPrefix(word, ".") {
		return true
	}
	switch word {
	case "app", "apps", "client", "clients", "lib", "src", "test", "tests", "web":
		return true
	default:
		return false
	}
}

// nearestGitRoot implements the nearest git root operation.
func nearestGitRoot(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	cmd := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	root := strings.TrimSpace(string(out))
	if root == "" {
		return ""
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	return filepath.Clean(root)
}

// pathExists implements the path exists operation.
func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// rewriteShellCommandWords implements the rewrite shell command words operation.
func rewriteShellCommandWords(command string, rewrite func(string) string) string {
	var out strings.Builder
	var word strings.Builder
	quote := rune(0)
	escaped := false
	flush := func() {
		if word.Len() == 0 {
			return
		}
		out.WriteString(rewrite(word.String()))
		word.Reset()
	}
	for _, r := range command {
		if escaped {
			word.WriteRune(r)
			escaped = false
			continue
		}
		if quote == 0 && r == '\\' {
			word.WriteRune(r)
			escaped = true
			continue
		}
		if r == '\'' || r == '"' {
			if quote == 0 {
				flush()
				quote = r
				out.WriteRune(r)
				continue
			}
			if quote == r {
				flush()
				quote = 0
				out.WriteRune(r)
				continue
			}
		}
		if quote == 0 && (r == ' ' || r == '\t' || r == '\n' || r == '\r') {
			flush()
			out.WriteRune(r)
			continue
		}
		if quote == 0 && strings.ContainsRune(";|&<>()", r) {
			flush()
			out.WriteRune(r)
			continue
		}
		word.WriteRune(r)
	}
	flush()
	return out.String()
}

// parseBashToolInput implements the parse bash tool input operation.
func parseBashToolInput(input string) tools.BashCommandInput {
	trimmed := strings.TrimSpace(input)
	var bashInput tools.BashCommandInput
	if err := json.Unmarshal([]byte(trimmed), &bashInput); err == nil {
		return bashInput
	}
	var nested string
	if err := json.Unmarshal([]byte(trimmed), &nested); err == nil {
		return parseBashToolInput(nested)
	}
	if command := malformedJSONToolStringField(trimmed, "command"); command != "" {
		bashInput.Command = command
		return bashInput
	}
	if command := malformedJSONToolStringField(trimmed, "cmd"); command != "" {
		bashInput.Command = command
		return bashInput
	}
	if looksLikeJSONToolInput(trimmed) {
		return bashInput
	}
	bashInput.Command = trimmed
	return bashInput
}

// looksLikeJSONToolInput implements the looks like json tool input operation.
func looksLikeJSONToolInput(input string) bool {
	trimmed := strings.TrimSpace(input)
	return strings.HasPrefix(trimmed, "{") ||
		strings.Contains(trimmed, `"command"`) ||
		strings.Contains(trimmed, `"cmd"`) ||
		strings.Contains(trimmed, `"allowedMounts"`) ||
		strings.Contains(trimmed, `"allowed_mounts"`)
}

// malformedJSONToolStringField implements the malformed json tool string field operation.
func malformedJSONToolStringField(input string, key string) string {
	needle := `"` + key + `"`
	offset := 0
	for {
		index := strings.Index(input[offset:], needle)
		if index < 0 {
			return ""
		}
		index += offset + len(needle)
		index = skipJSONWhitespace(input, index)
		if index >= len(input) || input[index] != ':' {
			offset = index
			continue
		}
		index = skipJSONWhitespace(input, index+1)
		if index >= len(input) || input[index] != '"' {
			offset = index
			continue
		}
		end := index + 1
		escaped := false
		for end < len(input) {
			ch := input[end]
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				var value string
				if err := json.Unmarshal([]byte(input[index:end+1]), &value); err == nil {
					return strings.TrimSpace(value)
				}
				return ""
			}
			end++
		}
		return ""
	}
}

// skipJSONWhitespace implements the skip json whitespace operation.
func skipJSONWhitespace(input string, index int) int {
	for index < len(input) {
		switch input[index] {
		case ' ', '\n', '\r', '\t':
			index++
		default:
			return index
		}
	}
	return index
}

// disableModelBashTimeouts implements the disable model bash timeouts operation.
func disableModelBashTimeouts(input tools.BashCommandInput) tools.BashCommandInput {
	// Chat tools should keep running until the process exits or the user stops
	// the turn. Model-supplied hard/idle timeouts are too eager for builds,
	// tests, installs, and ordinary searches in large workspaces.
	input.Timeout = nil
	input.IdleTimeoutMs = nil
	return input
}

// shellQuote implements the shell quote operation.
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

// toolExecutor.handleWebFetch implements the handle web fetch operation for the toolExecutor receiver.
func (t *toolExecutor) handleWebFetch(ctx context.Context, input string) (string, error) {
	var params struct {
		URL    string `json:"url"`
		Prompt string `json:"prompt,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		parts := strings.SplitN(input, "\n", 2)
		params.URL = strings.TrimSpace(parts[0])
	}
	url := strings.TrimSpace(params.URL)
	if url == "" {
		return "", fmt.Errorf("web_fetch requires a URL")
	}
	result, err := tools.FetchURL(url, 30*time.Second)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// toolExecutor.handleTaskCreate implements the handle task create operation for the
// toolExecutor receiver.
func (t *toolExecutor) handleTaskCreate(input string) (string, error) {
	var pkt tools.TaskPacket
	if err := json.Unmarshal([]byte(input), &pkt); err != nil {
		return "", fmt.Errorf("invalid task packet: %w", err)
	}
	id, err := tools.NewManager("").CreateTask(pkt)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Created task: %s", id), nil
}

// toolExecutor.handleTaskGet implements the handle task get operation for the toolExecutor receiver.
func (t *toolExecutor) handleTaskGet(input string) (string, error) {
	id := strings.TrimSpace(input)
	task, err := tools.NewManager("").GetTask(id)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Task %s: status=%s", task.ID, task.Status), nil
}

// toolExecutor.handleTaskList implements the handle task list operation for the toolExecutor receiver.
func (t *toolExecutor) handleTaskList() (string, error) {
	tasks, err := tools.NewManager("").ListTasks()
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, t := range tasks {
		sb.WriteString(fmt.Sprintf("%s: %s\n", t.ID, t.Status))
	}
	return sb.String(), nil
}

// ToolHandlerFunc is a function that handles a tool call with JSON input and returns output or error.
type ToolHandlerFunc func(input string) (string, error)

// StaticToolExecutor is a test-friendly tool executor that allows registering custom handlers.
type StaticToolExecutor struct {
	handlers map[string]ToolHandlerFunc
}

// NewStaticToolExecutor creates a new empty static tool executor for testing.
func NewStaticToolExecutor() *StaticToolExecutor {
	return &StaticToolExecutor{
		handlers: make(map[string]ToolHandlerFunc),
	}
}

// Register adds a handler for the given tool name. Returns self for chaining.
func (e *StaticToolExecutor) Register(name string, handler ToolHandlerFunc) *StaticToolExecutor {
	e.handlers[name] = handler
	return e
}

// Execute dispatches to a registered handler or returns an error if unknown.
func (e *StaticToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	handler, ok := e.handlers[toolName]
	if !ok {
		return "", fmt.Errorf("unknown tool: %s", toolName)
	}
	return handler(input)
}

var _ ToolExecutor = (*StaticToolExecutor)(nil) // compile-time check

// Global LSP registry — mirrors Rust's static LspRegistry.
var lspRegistry = lsp.New()
var liveLSPClients sync.Map

// init performs package initialization before normal execution starts.
func init() {
	lspRegistry.SetInvoker(invokeLiveLSP)
}

// GetLspRegistry returns the global LSP registry for testing.
func GetLspRegistry() *lsp.LspRegistry {
	return lspRegistry
}

// invokeLiveLSP implements the invoke live lsp operation.
func invokeLiveLSP(ctx context.Context, server lsp.LspServerState, action lsp.LspAction, path string, line *int, character *int, query *string) (map[string]interface{}, error) {
	client := getLiveLSPClient(server)
	client.SetNotificationHandler(func(method string, params interface{}) {
		if method != "textDocument/publishDiagnostics" {
			return
		}
		diagPath, diagnostics, err := lsp.DiagnosticsFromPublishParams(params)
		if err != nil {
			return
		}
		_ = lspRegistry.ReplaceDiagnostics(server.Language, diagPath, diagnostics)
	})
	l := 1
	if line != nil {
		l = *line
	}
	c := 0
	if character != nil {
		c = *character
	}

	var result interface{}
	var err error
	switch action {
	case lsp.LspActionSymbols:
		q := ""
		if query != nil {
			q = *query
		}
		values, callErr := client.Symbols(ctx, path, q)
		err = callErr
		result = values
	case lsp.LspActionReferences:
		values, callErr := client.References(ctx, path, l, c)
		err = callErr
		result = values
	case lsp.LspActionDiagnostics:
		values, callErr := client.Diagnostics(ctx, path)
		err = callErr
		result = values
	case lsp.LspActionDefinition:
		values, callErr := client.Definition(ctx, path, l, c)
		err = callErr
		result = values
	case lsp.LspActionHover:
		value, callErr := client.Hover(ctx, path, l, c)
		err = callErr
		result = value
	case lsp.LspActionCompletion:
		values, callErr := client.Completion(ctx, path, l, c)
		err = callErr
		result = values
	case lsp.LspActionFormat:
		values, callErr := client.Format(ctx, path)
		err = callErr
		result = values
	default:
		return nil, fmt.Errorf("unsupported live LSP action: %s", action)
	}
	if err != nil {
		_ = lspRegistry.MarkError(server.Language, err)
		closeLiveLSPClient(server)
		return nil, err
	}
	_ = lspRegistry.MarkHealthy(server.Language)

	out := map[string]interface{}{
		"action":       string(action),
		"path":         path,
		"language":     server.Language,
		"status":       "ok",
		"command_path": server.CommandPath,
		"result":       result,
	}
	if line != nil {
		out["line"] = *line
	}
	if character != nil {
		out["character"] = *character
	}
	return out, nil
}

// getLiveLSPClient implements the get live lsp client operation.
func getLiveLSPClient(server lsp.LspServerState) *tools.LSPClient {
	key := liveLSPClientKey(server)
	if existing, ok := liveLSPClients.Load(key); ok {
		return existing.(*tools.LSPClient)
	}
	client := tools.NewPersistentLSPClientWithArgs(server.Language, server.CommandPath, server.CommandArgs)
	actual, _ := liveLSPClients.LoadOrStore(key, client)
	if actual != client {
		_ = client.Close()
	}
	return actual.(*tools.LSPClient)
}

// closeLiveLSPClient implements the close live lsp client operation.
func closeLiveLSPClient(server lsp.LspServerState) {
	key := liveLSPClientKey(server)
	if existing, ok := liveLSPClients.LoadAndDelete(key); ok {
		_ = existing.(*tools.LSPClient).Close()
	}
}

// CloseLiveLSPClients shuts down all pooled live language server clients.
func CloseLiveLSPClients() {
	liveLSPClients.Range(func(key interface{}, value interface{}) bool {
		liveLSPClients.Delete(key)
		_ = value.(*tools.LSPClient).Close()
		return true
	})
}

// LiveLSPClientCount returns the number of pooled live language server clients.
func LiveLSPClientCount() int {
	count := 0
	liveLSPClients.Range(func(key interface{}, value interface{}) bool {
		count++
		return true
	})
	return count
}

// liveLSPClientKey implements the live lsp client key operation.
func liveLSPClientKey(server lsp.LspServerState) string {
	root := ""
	if server.RootPath != nil {
		root = *server.RootPath
	}
	return strings.Join([]string{
		server.Language,
		root,
		server.CommandPath,
		strings.Join(server.CommandArgs, "\x1f"),
	}, "\x00")
}

// handleLSP dispatches an LSP tool call, matching Rust's lsp_client.rs dispatch.
func handleLSP(input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid LSP input: %w", err)
	}

	action, ok := params["action"].(string)
	if !ok || action == "" {
		return "", fmt.Errorf("LSP action is required")
	}

	// Normalize alias to canonical action name, matching Rust behavior.
	if normalized, ok := lsp.LspActionFromString(action); ok {
		action = string(normalized)
	} else {
		return "", fmt.Errorf("unknown LSP action: %s", action)
	}

	var path *string
	if p, ok := params["path"].(string); ok && p != "" {
		path = &p
	}

	var line *int
	if l, ok := params["line"].(float64); ok {
		v := int(l)
		line = &v
	}

	var character *int
	if c, ok := params["character"].(float64); ok {
		v := int(c)
		character = &v
	}

	var query *string
	if q, ok := params["query"].(string); ok && q != "" {
		query = &q
	}

	result, err := lspRegistry.Dispatch(action, path, line, character, query)
	if err != nil {
		return "", err
	}

	return toJSON(result)
}

// handleWebSearch dispatches a web search request.
func (t *toolExecutor) handleWebSearch(ctx context.Context, input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid web_search input: %w", err)
	}

	query, _ := params["query"].(string)
	if query == "" {
		return "", fmt.Errorf("web_search requires a query")
	}

	var allowedDomains []string
	if ad, ok := params["allowed_domains"].([]interface{}); ok {
		for _, d := range ad {
			if s, ok := d.(string); ok {
				allowedDomains = append(allowedDomains, s)
			}
		}
	}

	var blockedDomains []string
	if bd, ok := params["blocked_domains"].([]interface{}); ok {
		for _, d := range bd {
			if s, ok := d.(string); ok {
				blockedDomains = append(blockedDomains, s)
			}
		}
	}

	output, err := tools.SearchWebOutput(tools.WebSearchInput{
		Query:          query,
		AllowedDomains: allowedDomains,
		BlockedDomains: blockedDomains,
	})
	if err != nil {
		return "", fmt.Errorf("web search failed: %w", err)
	}

	return toJSON(output)
}

// handleTodoWrite dispatches a TodoWrite tool call.
type todoItem struct {
	Content           string `json:"content"`
	ActiveForm        string `json:"activeForm"`
	Status            string `json:"status"`
	VerificationNudge *bool  `json:"verificationNudgeNeeded,omitempty"`
}

// todoItem.UnmarshalJSON unmarshals json for the todoItem receiver.
func (t *todoItem) UnmarshalJSON(data []byte) error {
	var raw struct {
		Content           string `json:"content"`
		ActiveForm        string `json:"activeForm"`
		ActiveFormSnake   string `json:"active_form"`
		Status            string `json:"status"`
		VerificationNudge *bool  `json:"verificationNudgeNeeded"`
		VerificationSnake *bool  `json:"verification_nudge_needed"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	t.Content = raw.Content
	t.ActiveForm = raw.ActiveForm
	if t.ActiveForm == "" {
		t.ActiveForm = raw.ActiveFormSnake
	}
	t.Status = strings.ReplaceAll(raw.Status, "-", "_")
	t.VerificationNudge = raw.VerificationNudge
	if t.VerificationNudge == nil {
		t.VerificationNudge = raw.VerificationSnake
	}
	return nil
}

type todoWriteOutput struct {
	OldTodos          []todoItem `json:"oldTodos"`
	NewTodos          []todoItem `json:"newTodos"`
	VerificationNudge *bool      `json:"verificationNudgeNeeded,omitempty"`
}

// toolExecutor.handleTodoWrite implements the handle todo write operation for the toolExecutor
// receiver.
func (t *toolExecutor) handleTodoWrite(input string) (string, error) {
	storePath, err := t.todoStorePath()
	if err != nil {
		return "", err
	}
	workspaceRoot, sessionID := t.todoPersistenceScope()
	return t.executeTodoWrite(storePath, workspaceRoot, sessionID, input)
}

// executeTodoWrite implements the execute todo write operation.
func executeTodoWrite(baseDir, input string) (string, error) {
	storePath, err := todoStorePath(baseDir)
	if err != nil {
		return "", err
	}
	return executeTodoWriteAtPath(storePath, input)
}

// executeTodoWriteAtPath implements the execute todo write at path operation.
func executeTodoWriteAtPath(storePath, input string) (string, error) {
	var params struct {
		Todos []todoItem `json:"todos"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid TodoWrite input: %w", err)
	}

	// Validate todos.
	if len(params.Todos) == 0 {
		return "", fmt.Errorf("todos must not be empty")
	}
	for _, todo := range params.Todos {
		if strings.TrimSpace(todo.Content) == "" {
			return "", fmt.Errorf("todo content must not be empty")
		}
		if strings.TrimSpace(todo.ActiveForm) == "" {
			return "", fmt.Errorf("todo activeForm must not be empty")
		}
	}

	oldTodos := readPersistedTodos(storePath)
	incomingContents := make(map[string]struct{})
	for _, todo := range params.Todos {
		incomingContents[todoMergeKey(todo.Content)] = struct{}{}
	}

	persisted := append([]todoItem{}, params.Todos...)
	for _, oldTodo := range oldTodos {
		if _, replaced := incomingContents[todoMergeKey(oldTodo.Content)]; !replaced {
			persisted = append(persisted, oldTodo)
		}
	}

	if err := writePersistedTodos(storePath, persisted); err != nil {
		return "", err
	}

	output := todoWriteOutput{
		OldTodos: oldTodos,
		NewTodos: params.Todos,
	}

	allDone := true
	for _, todo := range params.Todos {
		if todo.Status != "completed" {
			allDone = false
			break
		}
	}
	if allDone && len(params.Todos) >= 3 {
		hasVerify := false
		for _, todo := range params.Todos {
			if strings.Contains(strings.ToLower(todo.Content), "verif") {
				hasVerify = true
				break
			}
		}
		if !hasVerify {
			v := true
			output.VerificationNudge = &v
		}
	}

	return toJSON(output)
}

// toolExecutor.handleMcpListResources implements the handle mcp list resources operation for
// the toolExecutor receiver.
func (t *toolExecutor) handleMcpListResources(ctx context.Context, input string) (string, error) {
	var params struct {
		Server string `json:"server,omitempty"`
	}
	_ = json.Unmarshal([]byte(input), &params)
	params.Server = t.resolveMcpServerName(params.Server)
	if strings.TrimSpace(params.Server) == "" {
		servers := t.mcpManager.ServerNames()
		resources := make(map[string]interface{}, len(servers))
		var failed []map[string]string
		for _, serverName := range servers {
			result, err := t.mcpManager.ListResources(ctx, serverName)
			if err != nil {
				failed = append(failed, map[string]string{
					"server": serverName,
					"error":  err.Error(),
				})
				resources[serverName] = map[string]interface{}{"resources": []interface{}{}}
				continue
			}
			resources[serverName] = result
		}
		return toJSON(map[string]interface{}{
			"servers":   servers,
			"resources": resources,
			"failed":    failed,
			"hint":      "pass a server name to list resources, or call mcp with tool \"__list_tools\" to discover callable tools",
		})
	}
	result, err := t.mcpManager.ListResources(ctx, params.Server)
	if err != nil {
		return toJSON(map[string]interface{}{
			"server":    params.Server,
			"resources": []interface{}{},
			"failed": []map[string]string{{
				"server": params.Server,
				"error":  err.Error(),
			}},
		})
	}
	return toJSON(result)
}

// toolExecutor.handleMcpReadResource implements the handle mcp read resource operation for the
// toolExecutor receiver.
func (t *toolExecutor) handleMcpReadResource(ctx context.Context, input string) (string, error) {
	var params struct {
		Server string `json:"server,omitempty"`
		URI    string `json:"uri"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid read_mcp_resource input: %w", err)
	}
	params.Server = t.resolveMcpServerName(params.Server)
	if strings.TrimSpace(params.URI) == "" {
		return "", fmt.Errorf("read_mcp_resource requires uri")
	}
	if strings.TrimSpace(params.Server) == "" {
		for _, serverName := range t.mcpManager.ServerNames() {
			result, err := t.mcpManager.ReadResource(ctx, serverName, params.URI)
			if err == nil {
				return toJSON(result)
			}
		}
		return "", fmt.Errorf("resource %q not found on configured MCP servers", params.URI)
	}
	result, err := t.mcpManager.ReadResource(ctx, params.Server, params.URI)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// toolExecutor.handleMcpAuth implements the handle mcp auth operation for the toolExecutor receiver.
func (t *toolExecutor) handleMcpAuth(ctx context.Context, input string) (string, error) {
	var params mcppkg.McpOAuthRequest
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid mcp_auth input: %w", err)
	}
	if strings.TrimSpace(params.Server) == "" {
		return "", fmt.Errorf("mcp_auth requires server")
	}
	params.Server = t.resolveMcpServerName(params.Server)
	result, err := t.mcpManager.Auth(ctx, params)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

// mcpAuthUnsupportedStatus implements the mcp auth unsupported status operation.
func mcpAuthUnsupportedStatus(server mcppkg.UnsupportedMcpServer) map[string]interface{} {
	status := "unsupported"
	if server.AuthRequired {
		status = "auth_required"
	}
	out := map[string]interface{}{
		"server":        server.ServerName,
		"status":        status,
		"transport":     server.Transport,
		"auth_required": server.AuthRequired,
		"message":       server.Reason,
	}
	if server.AuthRequired && server.OAuth != nil {
		out["oauth"] = mcpOAuthAuthPayload(server.OAuth)
	}
	return out
}

// mcpOAuthAuthPayload implements the mcp o auth auth payload operation.
func mcpOAuthAuthPayload(oauth *config.McpOAuthConfig) map[string]interface{} {
	payload := map[string]interface{}{
		"type": "oauth_pkce",
		"next": "Open the provider authorization flow, complete login, then retry the MCP command after credentials are configured.",
	}
	if oauth == nil {
		return payload
	}
	if oauth.ClientID != nil && strings.TrimSpace(*oauth.ClientID) != "" {
		payload["client_id"] = strings.TrimSpace(*oauth.ClientID)
	}
	port := uint16(0)
	if oauth.CallbackPort != nil {
		port = *oauth.CallbackPort
	}
	if port > 0 {
		payload["callback_port"] = port
		payload["redirect_uri"] = fmt.Sprintf("http://localhost:%d/callback", port)
	}
	if oauth.AuthServerMetadataURL != nil && strings.TrimSpace(*oauth.AuthServerMetadataURL) != "" {
		payload["auth_server_metadata_url"] = strings.TrimSpace(*oauth.AuthServerMetadataURL)
	}
	if oauth.XAA != nil {
		payload["xaa"] = *oauth.XAA
	}
	return payload
}

// toolExecutor.handleMcpTool implements the handle mcp tool operation for the toolExecutor receiver.
func (t *toolExecutor) handleMcpTool(ctx context.Context, input string) (string, error) {
	var params struct {
		Server    string                 `json:"server"`
		Tool      string                 `json:"tool"`
		Arguments map[string]interface{} `json:"arguments,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid mcp input: %w", err)
	}
	params.Server = strings.TrimSpace(params.Server)
	params.Tool = strings.TrimSpace(params.Tool)
	params.Server = t.resolveMcpServerName(params.Server)
	if params.Tool == "" {
		return "", fmt.Errorf("mcp requires tool")
	}
	if params.Tool == "__list_tools" || params.Tool == "list_tools" {
		report := t.mcpManager.DiscoverToolsBestEffort(ctx)
		publishManagedMcpDiscoveryToDefaultRegistry(report)
		tools := make([]map[string]interface{}, 0, len(report.Tools))
		for _, tool := range report.Tools {
			if params.Server != "" && tool.ServerName != params.Server {
				continue
			}
			tools = append(tools, map[string]interface{}{
				"name":           tool.RawName,
				"qualified_name": tool.QualifiedName,
				"description":    tool.Tool.Description,
				"input_schema":   tool.Tool.InputSchema,
			})
		}
		return toJSON(map[string]interface{}{
			"server": params.Server,
			"tools":  tools,
			"failed": report.FailedServers,
		})
	}
	if params.Server == "" {
		return "", fmt.Errorf("mcp requires server for tool %q", params.Tool)
	}
	if params.Arguments == nil {
		params.Arguments = map[string]interface{}{}
	}
	if err := t.authorizeMcpToolCall(params.Server, params.Tool, input); err != nil {
		return "", err
	}
	result, err := t.mcpManager.CallTool(ctx, qualifyMcpToolName(params.Server, params.Tool), params.Arguments)
	if err != nil {
		return "", err
	}
	return toJSON(result)
}

func publishManagedMcpDiscoveryToDefaultRegistry(report *mcppkg.McpToolDiscoveryReport) {
	if report == nil {
		return
	}
	byServer := make(map[string][]McpToolInfo)
	for _, tool := range report.Tools {
		serverName := strings.TrimSpace(tool.ServerName)
		if serverName == "" {
			continue
		}
		var schema json.RawMessage
		if tool.Tool.InputSchema != nil {
			if data, err := json.Marshal(tool.Tool.InputSchema); err == nil {
				schema = json.RawMessage(data)
			}
		}
		byServer[serverName] = append(byServer[serverName], McpToolInfo{
			Name:        strings.TrimSpace(tool.RawName),
			Description: stringPtrTrimEmpty(tool.Tool.Description),
			InputSchema: schema,
		})
	}
	for serverName, tools := range byServer {
		defaultMcpRegistry.RegisterServer(serverName, McpConnected, tools, nil, nil)
	}
	for _, failure := range report.FailedServers {
		serverName := strings.TrimSpace(failure.ServerName)
		if serverName == "" {
			continue
		}
		defaultMcpRegistry.RegisterServer(serverName, McpError, nil, nil, nil)
	}
}

func stringPtrTrimEmpty(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

// toolExecutor.resolveMcpServerName implements the resolve mcp server name operation for the
// toolExecutor receiver.
func (t *toolExecutor) resolveMcpServerName(serverName string) string {
	if t.mcpManager == nil {
		return strings.TrimSpace(serverName)
	}
	serverName = strings.TrimSpace(serverName)
	if resolved, ok := t.mcpManager.ResolveServerName(serverName); ok {
		return resolved
	}
	return serverName
}

// toolExecutor.authorizeMcpToolCall implements the authorize mcp tool call operation for the
// toolExecutor receiver.
func (t *toolExecutor) authorizeMcpToolCall(serverName, toolName, input string) error {
	if t == nil || t.mcpManager == nil {
		return nil
	}
	approval, ok := t.mcpManager.ApprovalForServer(serverName)
	if !ok || approval.ApprovalPolicy == config.MCPProviderApprovalNever {
		return nil
	}
	if approval.ApprovalPolicy == config.MCPProviderApprovalAlways {
		return nil
	}
	grantKey := approval.ProviderID
	if grantKey == "" {
		grantKey = approval.ServerName
	}
	if approval.ApprovalPolicy == config.MCPProviderApprovalOnce {
		t.mcpApprovalMu.Lock()
		_, approved := t.mcpApprovalGrants[grantKey]
		t.mcpApprovalMu.Unlock()
		if approved {
			return nil
		}
	}
	reason := fmt.Sprintf("MCP provider %q requires approval to call tool %q on server %q", approval.DisplayName, toolName, approval.ServerName)
	if t.mcpApprovalPrompter == nil {
		return fmt.Errorf("%s, but no permission prompter is available", reason)
	}
	decision := t.mcpApprovalPrompter.Decide(&PermissionRequest{
		ToolName:     "mcp",
		Input:        input,
		CurrentMode:  PermissionPrompt,
		RequiredMode: PermissionPrompt,
		Reason:       reason,
	})
	if decision != PromptAllow {
		denied := strings.TrimSpace(t.mcpApprovalPrompter.GetDeniedReason())
		if denied == "" {
			denied = "MCP tool call denied by user"
		}
		return fmt.Errorf("%s", denied)
	}
	if approval.ApprovalPolicy == config.MCPProviderApprovalOnce {
		t.mcpApprovalMu.Lock()
		if t.mcpApprovalGrants == nil {
			t.mcpApprovalGrants = map[string]struct{}{}
		}
		t.mcpApprovalGrants[grantKey] = struct{}{}
		t.mcpApprovalMu.Unlock()
	}
	return nil
}

// qualifyMcpToolName implements the qualify mcp tool name operation.
func qualifyMcpToolName(serverName, toolName string) string {
	toolName = strings.TrimSpace(toolName)
	if strings.Contains(toolName, "::") || strings.Contains(toolName, "/") {
		return toolName
	}
	return strings.TrimSpace(serverName) + "::" + toolName
}

// todoMergeKey implements the todo merge key operation.
func todoMergeKey(content string) string {
	return strings.TrimSpace(content)
}

// todoStorePath implements the todo store path operation.
func todoStorePath(baseDir string) (string, error) {
	return sessionpkg.TodoStorePath(baseDir, "", "")
}

func scopedTodoStorePath(workspaceRoot, sessionID, persistencePath string) (string, error) {
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if workspaceRoot == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		workspaceRoot = cwd
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		sessionID = todoSessionIDFromPath(persistencePath)
	}
	if sessionID == "" {
		return filepath.Join(workspaceRoot, ".tastecode-todos.json"), nil
	}
	return filepath.Join(workspaceRoot, ".tastecode", "todos", sanitizeTodoStoreSessionID(sessionID), "tastecode-todos.json"), nil
}

func sanitizeTodoStoreSessionID(sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	var builder strings.Builder
	for _, r := range sessionID {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			builder.WriteRune(r)
		default:
			builder.WriteByte('_')
		}
	}
	safe := strings.TrimSpace(builder.String())
	if safe == "" || safe == "." || safe == ".." {
		return "session"
	}
	return safe
}

// toolExecutor.todoStorePath implements the todo store path operation for the toolExecutor receiver.
func (t *toolExecutor) todoStorePath() (string, error) {
	if t == nil {
		return todoStorePath("")
	}
	baseDir := strings.TrimSpace(t.todoBaseDir)
	if baseDir == "" {
		baseDir = t.baseDir
	}
	return scopedTodoStorePath(baseDir, t.todoSessionID, t.todoSessionPath)
}

func (t *toolExecutor) todoPersistenceScope() (string, string) {
	if t == nil {
		return "", ""
	}
	workspaceRoot := strings.TrimSpace(t.todoBaseDir)
	if workspaceRoot == "" {
		workspaceRoot = strings.TrimSpace(t.baseDir)
	}
	if workspaceRoot == "" {
		if cwd, err := os.Getwd(); err == nil {
			workspaceRoot = cwd
		}
	}
	sessionID := strings.TrimSpace(t.todoSessionID)
	if sessionID == "" {
		sessionID = todoSessionIDFromPath(t.todoSessionPath)
	}
	return workspaceRoot, sessionID
}

func todoSessionIDFromPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	base := filepath.Base(path)
	if ext := filepath.Ext(base); ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	return strings.TrimSpace(base)
}

func (t *toolExecutor) executeTodoWrite(storePath, workspaceRoot, sessionID, input string) (string, error) {
	if badgerDisabled() || strings.TrimSpace(workspaceRoot) == "" {
		return executeTodoWriteAtPath(storePath, input)
	}
	if t != nil && t.todoKV != nil {
		return executeTodoWriteWithStore(storePath, workspaceRoot, sessionID, input, t.todoKV)
	}
	kv, err := t.todoKVStoreForWorkspace(workspaceRoot)
	if err != nil || kv == nil {
		return executeTodoWriteAtPath(storePath, input)
	}
	defer kv.Close()
	return executeTodoWriteWithStore(storePath, workspaceRoot, sessionID, input, kv)
}

func (t *toolExecutor) todoKVStore() (*kvstore.Store, error) {
	workspaceRoot := ""
	if t != nil {
		workspaceRoot = strings.TrimSpace(t.todoBaseDir)
		if workspaceRoot == "" {
			workspaceRoot = strings.TrimSpace(t.baseDir)
		}
	}
	return t.todoKVStoreForWorkspace(workspaceRoot)
}

func (t *toolExecutor) todoKVStoreForWorkspace(workspaceRoot string) (*kvstore.Store, error) {
	if badgerDisabled() {
		return nil, fmt.Errorf("badger kv disabled")
	}
	if t != nil && t.todoKV != nil {
		return t.todoKV, nil
	}
	if path := strings.TrimSpace(os.Getenv(runtimeBadgerPathEnv)); path != "" {
		return kvstore.Open(path)
	}
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if workspaceRoot == "" {
		return nil, fmt.Errorf("workspace root is required for todo badger store")
	}
	return kvstore.Open(kvstore.RuntimeBadgerPath(workspaceRoot))
}

// executeTodoWriteWithStore implements TodoWrite using Badger as canonical
// storage, with lazy migration from the legacy JSON file.
func executeTodoWriteWithStore(storePath, workspaceRoot, sessionID, input string, kv *kvstore.Store) (string, error) {
	var params struct {
		Todos []todoItem `json:"todos"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid TodoWrite input: %w", err)
	}
	if len(params.Todos) == 0 {
		return "", fmt.Errorf("todos must not be empty")
	}
	for _, todo := range params.Todos {
		if strings.TrimSpace(todo.Content) == "" {
			return "", fmt.Errorf("todo content must not be empty")
		}
		if strings.TrimSpace(todo.ActiveForm) == "" {
			return "", fmt.Errorf("todo activeForm must not be empty")
		}
	}

	oldTodos := readPersistedTodosFromBadgerOrMigrate(storePath, workspaceRoot, sessionID, kv)
	incomingContents := make(map[string]struct{})
	for _, todo := range params.Todos {
		incomingContents[todoMergeKey(todo.Content)] = struct{}{}
	}

	persisted := append([]todoItem{}, params.Todos...)
	for _, oldTodo := range oldTodos {
		if _, replaced := incomingContents[todoMergeKey(oldTodo.Content)]; !replaced {
			persisted = append(persisted, oldTodo)
		}
	}

	if err := writePersistedTodosToBadger(workspaceRoot, sessionID, kv, persisted); err != nil {
		return "", err
	}

	output := todoWriteOutput{OldTodos: oldTodos, NewTodos: params.Todos}
	applyTodoVerificationNudge(&output, params.Todos)
	return toJSON(output)
}

func readPersistedTodosFromBadgerOrMigrate(storePath, workspaceRoot, sessionID string, kv *kvstore.Store) []todoItem {
	if kv == nil {
		return readPersistedTodos(storePath)
	}
	data, found, err := kv.Get(kvstore.SessionTodosNamespace(workspaceRoot), kvstore.SessionTodoKey(sessionID))
	if err == nil && found {
		var todos []todoItem
		if json.Unmarshal(data, &todos) == nil {
			return todos
		}
	}
	markerFound := false
	if _, found, err := kv.Get(runtimeMigrationNamespace, kvstore.SessionTodosMigrationMarkerKey(workspaceRoot, sessionID)); err == nil {
		markerFound = found
	}
	if markerFound {
		return nil
	}
	legacyTodos := readPersistedTodos(storePath)
	if len(legacyTodos) == 0 {
		_ = writeSessionTodosMigrationMarker(storePath, workspaceRoot, sessionID, kv, 0)
		return nil
	}
	if err := writePersistedTodosToBadger(workspaceRoot, sessionID, kv, legacyTodos); err != nil {
		return legacyTodos
	}
	_ = writeSessionTodosMigrationMarker(storePath, workspaceRoot, sessionID, kv, len(legacyTodos))
	return legacyTodos
}

func writePersistedTodosToBadger(workspaceRoot, sessionID string, kv *kvstore.Store, todos []todoItem) error {
	data, err := json.MarshalIndent(todos, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := kv.Put(kvstore.SessionTodosNamespace(workspaceRoot), kvstore.SessionTodoKey(sessionID), data); err != nil {
		return fmt.Errorf("write session todos to badger: %w", err)
	}
	return nil
}

func writeSessionTodosMigrationMarker(storePath, workspaceRoot, sessionID string, kv *kvstore.Store, records int) error {
	if kv == nil {
		return nil
	}
	marker := runtimeMigrationMarker{
		SourcePath: storePath,
		Version:    runtimeMigrationVersion,
		MigratedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Records:    records,
	}
	data, err := json.Marshal(marker)
	if err != nil {
		return err
	}
	return kv.Put(runtimeMigrationNamespace, kvstore.SessionTodosMigrationMarkerKey(workspaceRoot, sessionID), data)
}

func applyTodoVerificationNudge(output *todoWriteOutput, todos []todoItem) {
	if output == nil {
		return
	}
	allDone := true
	for _, todo := range todos {
		if todo.Status != "completed" {
			allDone = false
			break
		}
	}
	if allDone && len(todos) >= 3 {
		hasVerify := false
		for _, todo := range todos {
			if strings.Contains(strings.ToLower(todo.Content), "verif") {
				hasVerify = true
				break
			}
		}
		if !hasVerify {
			v := true
			output.VerificationNudge = &v
		}
	}
}

// readPersistedTodos implements the read persisted todos operation.
func readPersistedTodos(path string) []todoItem {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var todos []todoItem
	if err := json.Unmarshal(data, &todos); err != nil {
		return nil
	}
	return todos
}

// writePersistedTodos implements the write persisted todos operation.
func writePersistedTodos(path string, todos []todoItem) error {
	data, err := json.MarshalIndent(todos, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

// handleSkill dispatches a Skill tool call.
func (t *toolExecutor) handleSkill(input string) (string, error) {
	var params tools.SkillInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Skill input: %w", err)
	}

	output, err := tools.ExecuteSkill(params)
	if err != nil {
		return "", err
	}

	return toJSON(output)
}

// handleToolSearch dispatches a ToolSearch tool call.
func (t *toolExecutor) handleToolSearch(input string) (string, error) {
	var params struct {
		Query      string `json:"query"`
		MaxResults int    `json:"max_results,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid ToolSearch input: %w", err)
	}

	if params.MaxResults == 0 {
		params.MaxResults = 5
	}

	// Return the list of available tools matching the query.
	availableTools := filterHostCompatibleToolNames([]string{
		"read_file", "write_file", "edit_file", "glob_search", "grep_search", "rg",
		"bash", "web_fetch", "web_search", "lsp", "TodoWrite", "Skill",
		"ToolSearch", "NotebookEdit", "Sleep", "Brief", "Config",
		"EnterPlanMode", "ExitPlanMode", "StructuredOutput", "REPL",
		"PowerShell", "Agent", "WorkerCreate", "WorkerGet", "WorkerObserve",
		"WorkerAwaitReady", "WorkerResolveTrust", "WorkerSendPrompt",
		"WorkerRestart", "WorkerTerminate", "WorkerObserveCompletion",
	})

	lowered := strings.ToLower(params.Query)
	var matches []string
	for _, tool := range availableTools {
		if strings.Contains(strings.ToLower(tool), lowered) {
			matches = append(matches, tool)
		}
	}

	if len(matches) > params.MaxResults {
		matches = matches[:params.MaxResults]
	}

	return toJSON(map[string]interface{}{
		"query":   params.Query,
		"results": matches,
	})
}

// handleNotebookEdit dispatches a NotebookEdit tool call.
func (t *toolExecutor) handleNotebookEdit(input string) (string, error) {
	var params struct {
		NotebookPath string `json:"notebook_path"`
		CellID       string `json:"cell_id,omitempty"`
		CellType     string `json:"cell_type,omitempty"`
		EditMode     string `json:"edit_mode,omitempty"`
		NewSource    string `json:"new_source,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid NotebookEdit input: %w", err)
	}

	if params.NotebookPath == "" {
		return "", fmt.Errorf("notebook_path is required")
	}

	// Delegate to the notebook edit tool.
	nbInput := notebook.NotebookEditInput{
		NotebookPath: params.NotebookPath,
	}
	if params.CellID != "" {
		nbInput.CellID = &params.CellID
	}
	if params.CellType != "" {
		nbInput.CellType = &params.CellType
	}
	if params.EditMode != "" {
		nbInput.EditMode = &params.EditMode
	}
	if params.NewSource != "" {
		nbInput.NewSource = &params.NewSource
	}
	output, err := notebook.ExecuteNotebookEdit(nbInput)
	if err != nil {
		return "", fmt.Errorf("notebook edit failed: %w", err)
	}

	return toJSON(output)
}

// handleSleep dispatches a Sleep tool call.
const maxSleepDurationMs = 60_000 // 1 minute max, matching Rust's MAX_SLEEP_DURATION_MS

// toolExecutor.handleSleep implements the handle sleep operation for the toolExecutor receiver.
func (t *toolExecutor) handleSleep(input string) (string, error) {
	var params struct {
		DurationMs uint64 `json:"duration_ms"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Sleep input: %w", err)
	}

	if params.DurationMs > maxSleepDurationMs {
		return "", fmt.Errorf("duration_ms %d exceeds maximum allowed sleep of %dms", params.DurationMs, maxSleepDurationMs)
	}

	time.Sleep(time.Duration(params.DurationMs) * time.Millisecond)

	return toJSON(map[string]interface{}{
		"duration_ms": params.DurationMs,
		"message":     fmt.Sprintf("Slept for %dms", params.DurationMs),
	})
}

// handleBrief dispatches a Brief (SendUserMessage) tool call.
func (t *toolExecutor) handleBrief(input string) (string, error) {
	var params struct {
		Message     string   `json:"message"`
		Status      string   `json:"status,omitempty"`
		Attachments []string `json:"attachments,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Brief input: %w", err)
	}

	if strings.TrimSpace(params.Message) == "" {
		return "", fmt.Errorf("message must not be empty")
	}

	if params.Status == "" {
		params.Status = "normal"
	}

	// Resolve attachments.
	type resolvedAttachment struct {
		Path    string `json:"path"`
		Size    int64  `json:"size"`
		IsImage bool   `json:"is_image"`
	}
	var resolved []resolvedAttachment
	for _, p := range params.Attachments {
		info, err := os.Stat(p)
		if err != nil {
			continue // skip unresolvable attachments
		}
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(p), "."))
		isImage := ext == "png" || ext == "jpg" || ext == "jpeg" || ext == "gif" || ext == "webp" || ext == "bmp" || ext == "svg"
		resolved = append(resolved, resolvedAttachment{
			Path:    p,
			Size:    info.Size(),
			IsImage: isImage,
		})
	}

	return toJSON(map[string]interface{}{
		"message":     params.Message,
		"status":      params.Status,
		"attachments": resolved,
		"sent_at":     time.Now().UTC().Format(time.RFC3339),
	})
}

// handleConfig dispatches a Config tool call.
func (t *toolExecutor) handleConfig(input string) (string, error) {
	var params struct {
		Setting string      `json:"setting"`
		Value   interface{} `json:"value,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Config input: %w", err)
	}

	if strings.TrimSpace(params.Setting) == "" {
		return "", fmt.Errorf("setting must not be empty")
	}

	// Supported settings (matching Rust's supported_config_setting).
	supportedSettings := map[string]bool{
		"verbose": true,
		"model":   true,
		"theme":   true,
	}

	if !supportedSettings[params.Setting] {
		return toJSON(map[string]interface{}{
			"success": false,
			"error":   fmt.Sprintf("Unknown setting: \"%s\"", params.Setting),
		})
	}

	// For now, return a simple get/set response.
	if params.Value != nil {
		return toJSON(map[string]interface{}{
			"success":   true,
			"operation": "set",
			"setting":   params.Setting,
			"value":     params.Value,
		})
	}

	return toJSON(map[string]interface{}{
		"success":   true,
		"operation": "get",
		"setting":   params.Setting,
		"value":     nil,
	})
}

// handleEnterPlanMode dispatches an EnterPlanMode tool call.
func (t *toolExecutor) handleEnterPlanMode() (string, error) {
	current := config.PermissionWorkspaceWrite
	if cfg, err := config.LoadFromDir(t.baseDir); err == nil && cfg.FeatureConfig.PermissionMode != nil {
		current = *cfg.FeatureConfig.PermissionMode
	}
	state, err := config.SetPlanModeInSettings(t.baseDir, true, current)
	if err != nil {
		return "", err
	}
	return toJSON(map[string]interface{}{
		"success":                  true,
		"operation":                "enter",
		"changed":                  state.Changed,
		"active":                   state.Enabled,
		"managed":                  true,
		"permission_mode":          PermissionReadOnly,
		"previous_permission_mode": runtimePermissionModeFromConfigState(state.PreviousPermissionMode),
		"settings_path":            state.SettingsPath,
		"message":                  "Enabled worktree-local plan mode override.",
	})
}

// handleExitPlanMode dispatches an ExitPlanMode tool call.
func (t *toolExecutor) handleExitPlanMode() (string, error) {
	current := config.PermissionWorkspaceWrite
	if cfg, err := config.LoadFromDir(t.baseDir); err == nil && cfg.FeatureConfig.PermissionMode != nil {
		current = *cfg.FeatureConfig.PermissionMode
	}
	state, err := config.SetPlanModeInSettings(t.baseDir, false, current)
	if err != nil {
		return "", err
	}
	return toJSON(map[string]interface{}{
		"success":         true,
		"operation":       "exit",
		"changed":         state.Changed,
		"active":          state.Enabled,
		"managed":         true,
		"permission_mode": runtimePermissionModeFromConfig(state.ActivePermissionMode),
		"settings_path":   state.SettingsPath,
		"message":         "Cleared worktree-local plan mode override.",
	})
}

// runtimePermissionModeFromConfig implements the runtime permission mode from config operation.
func runtimePermissionModeFromConfig(mode config.PermissionMode) PermissionMode {
	switch mode {
	case config.PermissionReadOnly:
		return PermissionReadOnly
	case config.PermissionDangerFullAccess:
		return PermissionDangerFull
	default:
		return PermissionWorkspaceWrite
	}
}

// runtimePermissionModeFromConfigState implements the runtime permission mode from config
// state operation.
func runtimePermissionModeFromConfigState(mode *config.PermissionMode) PermissionMode {
	if mode == nil {
		return ""
	}
	return runtimePermissionModeFromConfig(*mode)
}

// handleStructuredOutput dispatches a StructuredOutput tool call.
func (t *toolExecutor) handleStructuredOutput(input string) (string, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(input), &payload); err != nil {
		return "", fmt.Errorf("invalid StructuredOutput input: %w", err)
	}

	if len(payload) == 0 {
		return "", fmt.Errorf("structured output payload must not be empty")
	}

	return toJSON(map[string]interface{}{
		"data":              "Structured output provided successfully",
		"structured_output": payload,
	})
}

// handleREPL dispatches a REPL tool call.
func (t *toolExecutor) handleREPL(ctx context.Context, input string) (string, error) {
	var params struct {
		Language  string `json:"language"`
		Code      string `json:"code"`
		TimeoutMs *int64 `json:"timeout_ms,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid REPL input: %w", err)
	}

	replInput := ReplInput{
		Code:     params.Code,
		Language: params.Language,
		// Chat tool execution intentionally ignores model-supplied REPL timeouts;
		// direct ExecuteREPL callers can still pass TimeoutMs explicitly.
	}
	out, err := ExecuteREPL(ctx, replInput)
	if err != nil {
		return "", err
	}

	if isPythonREPLLanguage(params.Language) && out.ExitCode != 0 {
		if recovered, ok, recoverErr := t.tryRecoverPythonREPLDependency(ctx, replInput, out); ok || recoverErr != nil {
			if recoverErr != nil {
				return recovered, recoverErr
			}
			return recovered, nil
		}
	}

	return out.ToJSON()
}

// isPythonREPLLanguage implements the is python repl language operation.
func isPythonREPLLanguage(language string) bool {
	switch strings.TrimSpace(strings.ToLower(language)) {
	case "python", "py":
		return true
	default:
		return false
	}
}

// toolExecutor.tryRecoverPythonREPLDependency implements the try recover python repl
// dependency operation for the toolExecutor receiver.
func (t *toolExecutor) tryRecoverPythonREPLDependency(ctx context.Context, input ReplInput, original *ReplOutput) (string, bool, error) {
	if original == nil {
		return "", false, nil
	}
	issue := detectPythonDependencyIssue(original.Stderr)
	if issue == nil {
		return "", false, nil
	}
	plan, err := buildPythonSandboxPlan(t.baseDir, "runtime-tools", issue.SuggestedPip)
	if err != nil {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency recovery unavailable",
			"dependency_issue":    issue,
			"recovered_attempted": false,
			"reason":              err.Error(),
			"original":            original,
		})
		return payload, true, fmt.Errorf("python dependency recovery unavailable: %w", err)
	}
	if t.askUserQuestion == nil {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency missing: " + issue.ModuleName,
			"dependency_issue":    issue,
			"sandbox_plan":        plan,
			"recovered_attempted": false,
			"recovery":            "Install into sandbox requires user approval, but no approval handler is available.",
			"original":            original,
		})
		return payload, true, fmt.Errorf("python dependency missing: %s", issue.ModuleName)
	}
	approval, err := t.askUserQuestion(ctx, pythonDependencyApprovalPrompt(issue, plan))
	if err != nil {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency recovery approval failed",
			"dependency_issue":    issue,
			"sandbox_plan":        plan,
			"recovered_attempted": false,
			"reason":              err.Error(),
			"original":            original,
		})
		return payload, true, fmt.Errorf("python dependency recovery approval failed: %w", err)
	}
	if !isAffirmativeApproval(approval) {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency missing: " + issue.ModuleName,
			"dependency_issue":    issue,
			"sandbox_plan":        plan,
			"recovered_attempted": false,
			"recovery":            "Install into sandbox was not approved.",
			"original":            original,
		})
		return payload, true, fmt.Errorf("python dependency install was not approved")
	}

	installOutput, err := ensurePythonSandboxPackages(ctx, plan)
	if err != nil {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency install failed",
			"dependency_issue":    issue,
			"sandbox_plan":        plan,
			"recovered_attempted": true,
			"install_output":      installOutput,
			"reason":              err.Error(),
			"original":            original,
		})
		return payload, true, fmt.Errorf("python dependency install failed: %w", err)
	}

	retry, err := executeREPLWithRuntime(ctx, input, &replRuntime{program: plan.PythonPath, args: []string{"-c"}})
	if err != nil {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency retry failed",
			"dependency_issue":    issue,
			"sandbox_plan":        plan,
			"recovered_attempted": true,
			"installed_packages":  plan.Packages,
			"install_output":      installOutput,
			"reason":              err.Error(),
			"original":            original,
		})
		return payload, true, fmt.Errorf("python dependency retry failed: %w", err)
	}
	if retry.ExitCode != 0 {
		payload, _ := toJSON(map[string]interface{}{
			"error":               "Python dependency retry exited non-zero",
			"dependency_issue":    issue,
			"sandbox_plan":        plan,
			"recovered_attempted": true,
			"installed_packages":  plan.Packages,
			"install_output":      installOutput,
			"original":            original,
			"retry":               retry,
		})
		return payload, true, fmt.Errorf("python dependency retry exited with code %d", retry.ExitCode)
	}
	payload, _ := toJSON(map[string]interface{}{
		"ok":                 true,
		"recovered":          true,
		"dependency_issue":   issue,
		"installed_packages": plan.Packages,
		"python_env":         plan.EnvDir,
		"result":             retry,
	})
	return payload, true, nil
}

// handlePowerShell dispatches a PowerShell tool call.
func (t *toolExecutor) handlePowerShell(ctx context.Context, input string) (string, error) {
	var params struct {
		Command         string `json:"command"`
		Timeout         uint64 `json:"timeout,omitempty"`
		Description     string `json:"description,omitempty"`
		RunInBackground bool   `json:"run_in_background,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid PowerShell input: %w", err)
	}

	if strings.TrimSpace(params.Command) == "" {
		return "", fmt.Errorf("command must not be empty")
	}

	// Check if pwsh is available.
	program := detectFirstCommand([]string{"pwsh", "powershell"})
	if program == "" {
		return "", fmt.Errorf("PowerShell runtime not found (pwsh or powershell)")
	}

	if params.RunInBackground {
		cmd := exec.CommandContext(ctx, program, "-NoProfile", "-NonInteractive", "-Command", params.Command)
		if err := cmd.Start(); err != nil {
			return "", fmt.Errorf("start PowerShell process: %w", err)
		}
		backgroundedByUser := true
		assistantAutoBackgrounded := false
		noOutputExpected := true
		return toJSON(tools.BashCommandOutput{
			BackgroundTaskID:          stringPtr(fmt.Sprintf("%d", cmd.Process.Pid)),
			BackgroundedByUser:        &backgroundedByUser,
			AssistantAutoBackgrounded: &assistantAutoBackgrounded,
			NoOutputExpected:          &noOutputExpected,
		})
	}

	args := []string{"-NoProfile", "-NonInteractive", "-Command", params.Command}

	cmd := exec.CommandContext(ctx, program, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("create stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", fmt.Errorf("create stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start PowerShell process: %w", err)
	}

	stdoutBytes, _ := io.ReadAll(stdout)
	stderrBytes, _ := io.ReadAll(stderr)
	err = cmd.Wait()

	exitCode := 1
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
	} else {
		exitCode = 0
	}

	var returnCodeInterpretation *string
	if exitCode != 0 {
		value := fmt.Sprintf("exit_code:%d", exitCode)
		returnCodeInterpretation = &value
	}
	noOutputExpected := len(stdoutBytes) == 0 && len(stderrBytes) == 0
	output := tools.BashCommandOutput{
		Stdout:                   string(stdoutBytes),
		Stderr:                   string(stderrBytes),
		Interrupted:              false,
		ReturnCodeInterpretation: returnCodeInterpretation,
		NoOutputExpected:         &noOutputExpected,
	}
	result, jsonErr := toJSON(output)
	if jsonErr != nil {
		return "", jsonErr
	}
	if err := shellOutputFailure(output, "PowerShell command"); err != nil {
		return result, err
	}
	return result, nil
}

// handleCmd dispatches a Windows cmd.exe tool call.
func (t *toolExecutor) handleCmd(ctx context.Context, input string) (string, error) {
	var params struct {
		Command         string `json:"command"`
		Timeout         uint64 `json:"timeout,omitempty"`
		Description     string `json:"description,omitempty"`
		RunInBackground bool   `json:"run_in_background,omitempty"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid cmd input: %w", err)
	}

	if strings.TrimSpace(params.Command) == "" {
		return "", fmt.Errorf("command must not be empty")
	}

	program := detectFirstCommand([]string{"cmd.exe", "cmd"})
	if program == "" {
		return "", fmt.Errorf("cmd runtime not found (cmd.exe)")
	}

	if params.RunInBackground {
		cmd := exec.CommandContext(ctx, program, "/D", "/S", "/C", params.Command)
		if err := cmd.Start(); err != nil {
			return "", fmt.Errorf("start cmd process: %w", err)
		}
		backgroundedByUser := true
		assistantAutoBackgrounded := false
		noOutputExpected := true
		return toJSON(tools.BashCommandOutput{
			BackgroundTaskID:          stringPtr(fmt.Sprintf("%d", cmd.Process.Pid)),
			BackgroundedByUser:        &backgroundedByUser,
			AssistantAutoBackgrounded: &assistantAutoBackgrounded,
			NoOutputExpected:          &noOutputExpected,
		})
	}

	cmd := exec.CommandContext(ctx, program, "/D", "/S", "/C", params.Command)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("create stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", fmt.Errorf("create stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start cmd process: %w", err)
	}

	stdoutBytes, _ := io.ReadAll(stdout)
	stderrBytes, _ := io.ReadAll(stderr)
	err = cmd.Wait()

	exitCode := 1
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
	} else {
		exitCode = 0
	}

	var returnCodeInterpretation *string
	if exitCode != 0 {
		value := fmt.Sprintf("exit_code:%d", exitCode)
		returnCodeInterpretation = &value
	}
	noOutputExpected := len(stdoutBytes) == 0 && len(stderrBytes) == 0
	output := tools.BashCommandOutput{
		Stdout:                   string(stdoutBytes),
		Stderr:                   string(stderrBytes),
		Interrupted:              false,
		ReturnCodeInterpretation: returnCodeInterpretation,
		NoOutputExpected:         &noOutputExpected,
	}
	result, jsonErr := toJSON(output)
	if jsonErr != nil {
		return "", jsonErr
	}
	if err := shellOutputFailure(output, "cmd command"); err != nil {
		return result, err
	}
	return result, nil
}

// shellOutputFailure implements the shell output failure operation.
func shellOutputFailure(output tools.BashCommandOutput, label string) error {
	if output.Interrupted {
		return fmt.Errorf("%s interrupted", label)
	}
	if output.ReturnCodeInterpretation == nil || strings.TrimSpace(*output.ReturnCodeInterpretation) == "" {
		return nil
	}
	return fmt.Errorf("%s failed with %s", label, strings.TrimSpace(*output.ReturnCodeInterpretation))
}

// handleAgent dispatches an Agent tool call.
func (t *toolExecutor) handleAgent(ctx context.Context, input string) (string, error) {
	var params tools.AgentInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid Agent input: %w", err)
	}
	if defaults, ok := AgentDefaultRouteFromContext(ctx); ok {
		applyAgentDefaultRouteToAgentInput(&params, defaults)
	}
	_ = routeAgentInputForWorkspace(&params, t.baseDir)

	output, err := tools.ExecuteAgent(params)
	if err != nil {
		return "", err
	}

	return toJSON(output)
}

func applyAgentDefaultRouteToAgentInput(input *tools.AgentInput, defaults AgentDefaultRoute) {
	if input == nil {
		return
	}
	defaults = trimAgentDefaultRoute(defaults)
	if defaults.empty() || ptrValue(input.Provider) != "" {
		return
	}
	if defaults.Provider != "" {
		input.Provider = &defaults.Provider
	}
	if defaults.Model != "" && ptrValue(input.Model) == "" {
		input.Model = &defaults.Model
	}
	if defaults.BaseURL != "" && ptrValue(input.BaseURL) == "" && ptrValue(input.BaseURLCamel) == "" {
		input.BaseURL = &defaults.BaseURL
		input.BaseURLCamel = &defaults.BaseURL
	}
}

// handleWorkerTool dispatches Worker* tool calls.
func (t *toolExecutor) handleWorkerTool(toolName string, input string) (string, error) {
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid %s input: %w", toolName, err)
	}

	workerID, _ := params["worker_id"].(string)

	switch toolName {
	case "WorkerCreate":
		cwd, _ := params["cwd"].(string)
		if cwd == "" {
			return "", fmt.Errorf("WorkerCreate requires cwd")
		}
		// Create a worker session.
		workerID = makeWorkerID()
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"status":    "created",
			"cwd":       cwd,
		})
	case "WorkerGet":
		if workerID == "" {
			return "", fmt.Errorf("WorkerGet requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"status":    "running",
		})
	case "WorkerObserve":
		if workerID == "" {
			return "", fmt.Errorf("WorkerObserve requires worker_id")
		}
		screenText, _ := params["screen_text"].(string)
		_ = screenText
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"observed":  true,
		})
	case "WorkerAwaitReady":
		if workerID == "" {
			return "", fmt.Errorf("WorkerAwaitReady requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"ready":     true,
		})
	case "WorkerResolveTrust":
		if workerID == "" {
			return "", fmt.Errorf("WorkerResolveTrust requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"resolved":  true,
		})
	case "WorkerSendPrompt":
		if workerID == "" {
			return "", fmt.Errorf("WorkerSendPrompt requires worker_id")
		}
		prompt, _ := params["prompt"].(string)
		_ = prompt
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"sent":      true,
		})
	case "WorkerRestart":
		if workerID == "" {
			return "", fmt.Errorf("WorkerRestart requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"restarted": true,
		})
	case "WorkerTerminate":
		if workerID == "" {
			return "", fmt.Errorf("WorkerTerminate requires worker_id")
		}
		return toJSON(map[string]interface{}{
			"worker_id":  workerID,
			"terminated": true,
		})
	case "WorkerObserveCompletion":
		if workerID == "" {
			return "", fmt.Errorf("WorkerObserveCompletion requires worker_id")
		}
		finishReason, _ := params["finish_reason"].(string)
		tokensOutput, _ := params["tokens_output"].(float64)
		_ = finishReason
		_ = tokensOutput
		return toJSON(map[string]interface{}{
			"worker_id": workerID,
			"observed":  true,
		})
	default:
		return "", fmt.Errorf("unknown worker tool: %s", toolName)
	}
}

// makeWorkerID generates a unique worker ID.
func makeWorkerID() string {
	return fmt.Sprintf("worker-%d", time.Now().UnixNano())
}

// detectREPLCommand returns the first runtime command found in PATH from the given list, or empty string if none found.
// Used by REPL and PowerShell handlers; delegates to repl.go's detectFirstCommand for consistency.
func detectREPLCommand(commands []string) string {
	return detectFirstCommand(commands)
}
