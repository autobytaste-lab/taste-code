// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// GlobalToolRegistry with SearchableToolSpec and ToolManifestEntry: declarative tool catalog supporting search indexing by name/alias/description for dynamic tool discovery and /tools help output.
package runtime

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
)

var builtinAPIToolSchemaCache sync.Map

// SearchableToolSpec is a lightweight spec for tool search indexing.
type SearchableToolSpec struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ToolManifestEntry describes a single tool in the registry manifest.
type ToolManifestEntry struct {
	Name   string     `json:"name"`
	Source ToolSource `json:"source"`
}

// ToolSource indicates where a tool definition originates.
type ToolSource int

const (
	ToolSourceBase        ToolSource = iota // Built-in base tools
	ToolSourceConditional                   // Conditionally included tools
)

// ToolSource.String returns the string representation used for display and logging.
func (s ToolSource) String() string {
	switch s {
	case ToolSourceBase:
		return "base"
	case ToolSourceConditional:
		return "conditional"
	default:
		return "unknown"
	}
}

// ToolRegistry holds a list of tool manifest entries.
type ToolRegistry struct {
	entries []ToolManifestEntry
}

// NewToolRegistry constructs and returns tool registry.
func NewToolRegistry(entries []ToolManifestEntry) *ToolRegistry {
	return &ToolRegistry{entries: entries}
}

// ToolRegistry.Entries implements the entries operation for the ToolRegistry receiver.
func (r *ToolRegistry) Entries() []ToolManifestEntry {
	if r == nil {
		return nil
	}
	return r.entries
}

// --- Core tool spec types ---

// ToolSpec defines a single tool with its schema and permission requirements.
type ToolSpec struct {
	Name               string                 `json:"name"`
	Description        string                 `json:"description"`
	InputSchema        map[string]interface{} `json:"input_schema"`
	RequiredPermission PermissionMode         `json:"required_permission"`
}

// ToolDefinition is a standard tool definition used for API responses.
type ToolDefinition struct {
	Name        string                 `json:"name"`
	Description *string                `json:"description,omitempty"`
	InputSchema map[string]interface{} `json:"input_schema"`
}

// RuntimeToolDefinition is a dynamically registered tool definition (e.g., from plugins or runtime config).
type RuntimeToolDefinition struct {
	Name               string                 `json:"name"`
	Description        *string                `json:"description,omitempty"`
	InputSchema        map[string]interface{} `json:"input_schema"`
	RequiredPermission PermissionMode         `json:"required_permission"`
}

// PluginTool is the interface for plugin-provided tools.
type PluginTool interface {
	Definition() ToolDefinition
	Execute(input string) (string, error)
	RequiredPermission() string // e.g., "read-only", "workspace-write", "danger-full-access"
}

// GlobalToolRegistry manages all tools: built-in, runtime, and plugin.
type GlobalToolRegistry struct {
	pluginTools  []PluginTool
	runtimeTools []RuntimeToolDefinition
	enforcer     *PermissionEnforcer
}

// NewGlobalToolRegistry constructs and returns global tool registry.
func NewGlobalToolRegistry() *GlobalToolRegistry {
	return &GlobalToolRegistry{
		pluginTools:  nil,
		runtimeTools: nil,
		enforcer:     nil,
	}
}

// WithPluginTools creates a registry with plugin tools, validating no name conflicts.
func (r *GlobalToolRegistry) WithPluginTools(pluginTools []PluginTool) (*GlobalToolRegistry, error) {
	seenPluginNames := make(map[string]struct{})

	for _, tool := range pluginTools {
		name := tool.Definition().Name
		if isMVPToolName(name) {
			return nil, fmt.Errorf("plugin tool `%s` conflicts with a built-in tool name", name)
		}
		if _, seen := seenPluginNames[name]; seen {
			return nil, fmt.Errorf("duplicate plugin tool name `%s`", name)
		}
		seenPluginNames[name] = struct{}{}
	}

	reg := *r
	reg.pluginTools = pluginTools
	return &reg, nil
}

// WithRuntimeTools adds runtime-registered tools, validating no name conflicts.
func (r *GlobalToolRegistry) WithRuntimeTools(runtimeTools []RuntimeToolDefinition) (*GlobalToolRegistry, error) {
	builtinNames := mvpToolSpecsByName()
	seenNames := make(map[string]struct{})
	for n := range builtinNames {
		seenNames[n] = struct{}{}
	}
	for _, tool := range r.pluginTools {
		seenNames[tool.Definition().Name] = struct{}{}
	}

	for _, tool := range runtimeTools {
		if _, seen := seenNames[tool.Name]; seen {
			return nil, fmt.Errorf("runtime tool `%s` conflicts with an existing tool name", tool.Name)
		}
	}

	reg := *r
	reg.runtimeTools = runtimeTools
	return &reg, nil
}

// WithEnforcer attaches a permission enforcer to the registry.
func (r *GlobalToolRegistry) WithEnforcer(enforcer *PermissionEnforcer) *GlobalToolRegistry {
	reg := *r
	reg.enforcer = enforcer
	return &reg
}

// SetEnforcer sets the permission enforcer in place.
func (r *GlobalToolRegistry) SetEnforcer(enforcer *PermissionEnforcer) {
	r.enforcer = enforcer
}

// NormalizeAllowedTools parses and normalizes a list of tool names into canonical form.
func (r *GlobalToolRegistry) NormalizeAllowedTools(values []string) (*map[string]struct{}, error) {
	if len(values) == 0 {
		return nil, nil
	}

	builtinSpecs := mvpToolSpecs()
	canonicalNames := make([]string, 0, len(builtinSpecs)+len(r.pluginTools)+len(r.runtimeTools))
	for _, spec := range builtinSpecs {
		canonicalNames = append(canonicalNames, spec.Name)
	}
	for _, tool := range r.pluginTools {
		canonicalNames = append(canonicalNames, tool.Definition().Name)
	}
	for _, tool := range r.runtimeTools {
		canonicalNames = append(canonicalNames, tool.Name)
	}

	nameMap := make(map[string]string)
	for _, name := range canonicalNames {
		normalized := NormalizeToolName(name)
		nameMap[normalized] = name
	}

	// Add aliases
	aliases := map[string]string{
		"read":            "read_file",
		"write":           "write_file",
		"edit":            "edit_file",
		"glob":            "glob_search",
		"grep":            "grep_search",
		"ripgrep":         "rg",
		"explore":         "codebase_explore",
		"codebaseexplore": "codebase_explore",
	}
	for alias, canonical := range aliases {
		nameMap[alias] = canonical
	}

	allowed := make(map[string]struct{})
	for _, value := range values {
		tokens := strings.FieldsFunc(value, func(ch rune) bool { return ch == ',' || ch == ' ' })
		for _, token := range tokens {
			if token == "" {
				continue
			}
			normalized := NormalizeToolName(token)
			canonical, ok := nameMap[normalized]
			if !ok {
				return nil, fmt.Errorf("unsupported tool in --allowedTools: %s (expected one of: %s)", token, strings.Join(canonicalNames, ", "))
			}
			allowed[canonical] = struct{}{}
		}
	}

	return &allowed, nil
}

// Definitions returns all tool definitions, optionally filtered by allowed_tools.
func (r *GlobalToolRegistry) Definitions(allowedTools *map[string]struct{}) []ToolDefinition {
	var result []ToolDefinition

	for _, spec := range mvpToolSpecs() {
		if allowedTools != nil && !hasKey(*allowedTools, spec.Name) {
			continue
		}
		result = append(result, ToolDefinition{
			Name:        spec.Name,
			Description: &spec.Description,
			InputSchema: spec.InputSchema,
		})
	}

	for _, tool := range r.runtimeTools {
		if allowedTools != nil && !hasKey(*allowedTools, tool.Name) {
			continue
		}
		desc := tool.Description
		result = append(result, ToolDefinition{
			Name:        tool.Name,
			Description: desc,
			InputSchema: tool.InputSchema,
		})
	}

	for _, tool := range r.pluginTools {
		if allowedTools != nil && !hasKey(*allowedTools, tool.Definition().Name) {
			continue
		}
		result = append(result, ToolDefinition{
			Name:        tool.Definition().Name,
			Description: tool.Definition().Description,
			InputSchema: tool.Definition().InputSchema,
		})
	}

	return result
}

// apiToolDefinitions implements the api tool definitions operation.
func apiToolDefinitions(defs []ToolDefinition) []api.ToolDef {
	result := make([]api.ToolDef, 0, len(defs))
	for _, def := range defs {
		schema, err := marshaledAPIToolSchema(def)
		if err != nil {
			continue
		}
		result = append(result, api.ToolDef{
			Name:        def.Name,
			Description: def.Description,
			InputSchema: json.RawMessage(schema),
		})
	}
	return result
}

// marshaledAPIToolSchema implements the marshaled api tool schema operation.
func marshaledAPIToolSchema(def ToolDefinition) (json.RawMessage, error) {
	if isMVPToolName(def.Name) {
		if cached, ok := builtinAPIToolSchemaCache.Load(def.Name); ok {
			raw := cached.(json.RawMessage)
			return append(json.RawMessage(nil), raw...), nil
		}
	}
	schema, err := json.Marshal(def.InputSchema)
	if err != nil {
		return nil, err
	}
	raw := json.RawMessage(schema)
	if isMVPToolName(def.Name) {
		builtinAPIToolSchemaCache.Store(def.Name, append(json.RawMessage(nil), raw...))
	}
	return raw, nil
}

// PermissionSpecs returns (name, required_permission) pairs for all tools.
func (r *GlobalToolRegistry) PermissionSpecs(allowedTools *map[string]struct{}) ([]struct {
	Name string         `json:"name"`
	Mode PermissionMode `json:"mode"`
}, error) {
	var result []struct {
		Name string         `json:"name"`
		Mode PermissionMode `json:"mode"`
	}

	for _, spec := range mvpToolSpecs() {
		if allowedTools != nil && !hasKey(*allowedTools, spec.Name) {
			continue
		}
		result = append(result, struct {
			Name string         `json:"name"`
			Mode PermissionMode `json:"mode"`
		}{spec.Name, spec.RequiredPermission})
	}

	for _, tool := range r.runtimeTools {
		if allowedTools != nil && !hasKey(*allowedTools, tool.Name) {
			continue
		}
		result = append(result, struct {
			Name string         `json:"name"`
			Mode PermissionMode `json:"mode"`
		}{tool.Name, tool.RequiredPermission})
	}

	for _, tool := range r.pluginTools {
		if allowedTools != nil && !hasKey(*allowedTools, tool.Definition().Name) {
			continue
		}
		mode, err := PermissionModeFromPlugin(tool.RequiredPermission())
		if err != nil {
			return nil, err
		}
		result = append(result, struct {
			Name string         `json:"name"`
			Mode PermissionMode `json:"mode"`
		}{tool.Definition().Name, mode})
	}

	return result, nil
}

// HasRuntimeTool checks if a runtime tool with the given name exists.
func (r *GlobalToolRegistry) HasRuntimeTool(name string) bool {
	for _, tool := range r.runtimeTools {
		if tool.Name == name {
			return true
		}
	}
	return false
}

// Execute dispatches a tool call to the appropriate handler with optional permission enforcement.
func (r *GlobalToolRegistry) Execute(name string, input string) (string, error) {
	_, isBuiltin := mvpToolSpecsByName()[name]
	if isBuiltin {
		return executeToolWithEnforcer(r.enforcer, name, input)
	}

	for _, tool := range r.pluginTools {
		if tool.Definition().Name == name {
			result, err := tool.Execute(input)
			if err != nil {
				return "", err
			}
			return result, nil
		}
	}

	return "", fmt.Errorf("unsupported tool: %s", name)
}

// Search searches for tools matching the query using keyword scoring.
func (r *GlobalToolRegistry) Search(query string, maxResults int) ToolSearchOutput {
	if maxResults < 1 {
		maxResults = 5
	}
	normalizedQuery := NormalizeToolSearchQuery(query)
	specs := r.searchableToolSpecs()
	matches := searchToolSpecs(query, maxResults, specs)

	return ToolSearchOutput{
		Matches:            matches,
		Query:              strings.TrimSpace(query),
		NormalizedQuery:    normalizedQuery,
		TotalDeferredTools: len(specs),
	}
}

// GlobalToolRegistry.searchableToolSpecs implements the searchable tool specs operation for
// the GlobalToolRegistry receiver.
func (r *GlobalToolRegistry) searchableToolSpecs() []SearchableToolSpec {
	var specs []SearchableToolSpec

	// Deferred tools (non-base builtins)
	for _, spec := range mvpToolSpecs() {
		switch spec.Name {
		case "bash", "read_file", "write_file", "edit_file", "glob_search", "grep_search", "rg":
			continue
		}
		specs = append(specs, SearchableToolSpec{
			Name:        spec.Name,
			Description: spec.Description,
		})
	}

	// Runtime tools
	for _, tool := range r.runtimeTools {
		desc := ""
		if tool.Description != nil {
			desc = *tool.Description
		}
		specs = append(specs, SearchableToolSpec{
			Name:        tool.Name,
			Description: desc,
		})
	}

	// Plugin tools
	for _, tool := range r.pluginTools {
		desc := ""
		if tool.Definition().Description != nil {
			desc = *tool.Definition().Description
		}
		specs = append(specs, SearchableToolSpec{
			Name:        tool.Definition().Name,
			Description: desc,
		})
	}

	return specs
}

// --- Permission mode conversion from plugin strings ---

func PermissionModeFromPlugin(value string) (PermissionMode, error) {
	switch value {
	case "read-only":
		return PermissionReadOnly, nil
	case "workspace-write":
		return PermissionWorkspaceWrite, nil
	case "danger-full-access":
		return PermissionDangerFull, nil
	default:
		return "", fmt.Errorf("unsupported plugin permission: %s", value)
	}
}

// --- Tool name normalization helpers ---

func NormalizeToolName(value string) string {
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, "-", "_")
	return strings.ToLower(value)
}

// hasKey implements the has key operation.
func hasKey(m map[string]struct{}, key string) bool {
	_, ok := m[key]
	return ok
}

// --- Permission enforcement for built-in tools ---

// executeBuiltinTool dispatches a built-in tool name to its handler.
func executeBuiltinTool(name string, input string) (string, error) {
	switch name {
	// Base tools
	case "bash":
		return handleBashBuiltin(input)
	case "read_file":
		return handleReadFileBuiltin(input)
	case "write_file":
		return handleWriteFileBuiltin(input)
	case "edit_file":
		return handleEditFileBuiltin(input)
	case "glob_search":
		return handleGlobSearchBuiltin(input)
	case "grep_search":
		return handleGrepSearchBuiltin(input)
	case "rg":
		return handleRgBuiltin(input)

	// Web tools
	case "web_fetch":
		return handleWebFetchBuiltin(input)
	case "web_search":
		return handleWebSearchBuiltin(input)

	// Planning / session
	case "todo_write":
		return handleTodoWriteBuiltin(input)
	case "skill":
		return handleSkillBuiltin(input)
	case "agent":
		return handleAgentBuiltin(input)
	case "autonomous":
		return handleAutonomousBuiltin(input)
	case "automation":
		return handleAutomationBuiltin(input)
	case "railway":
		return handleRailwayBuiltin(input)
	case "video":
		return handleVideoBuiltin(input)
	case "tool_search":
		return handleToolSearchBuiltin(input)
	case "codebase_explore":
		return handleCodebaseExploreBuiltin(input)
	case "model_registry_status":
		return handleModelRegistryStatusBuiltin(input)
	case "model_route_preview":
		return handleModelRoutePreviewBuiltin(input)
	case "knowledge_graph_build":
		return handleKnowledgeGraphBuildBuiltin(input)
	case "knowledge_graph_update":
		return handleKnowledgeGraphUpdateBuiltin(input)
	case "knowledge_graph_status":
		return handleKnowledgeGraphStatusBuiltin(input)
	case "knowledge_graph_search":
		return handleKnowledgeGraphSearchBuiltin(input)
	case "knowledge_graph_query":
		return handleKnowledgeGraphQueryBuiltin(input)
	case "knowledge_graph_impact":
		return handleKnowledgeGraphImpactBuiltin(input)
	case "knowledge_graph_review_context":
		return handleKnowledgeGraphReviewContextBuiltin(input)
	case "knowledge_graph_related_context":
		return handleKnowledgeGraphRelatedContextBuiltin(input)
	case "knowledge_graph_architecture":
		return handleKnowledgeGraphArchitectureBuiltin(input)
	case "knowledge_graph_embed":
		return handleKnowledgeGraphEmbedBuiltin(input)
	case "knowledge_graph_semantic_search":
		return handleKnowledgeGraphSemanticSearchBuiltin(input)
	case "knowledge_graph_export":
		return handleKnowledgeGraphExportBuiltin(input)
	case "knowledge_graph_multi_search":
		return handleKnowledgeGraphMultiSearchBuiltin(input)
	case "knowledge_graph_mcp_manifest":
		return handleKnowledgeGraphMCPManifestBuiltin(input)
	case "notebook_edit":
		return handleNotebookEditBuiltin(input)
	case "sleep":
		return handleSleepBuiltin(input)
	case "send_user_message":
		return handleSendUserMessageBuiltin(input)

	// Config / plan mode
	case "config":
		return handleConfigBuiltin(input)
	case "enter_plan_mode":
		return handleEnterPlanModeBuiltin(input)
	case "exit_plan_mode":
		return handleExitPlanModeBuiltin(input)
	case "structured_output":
		return handleStructuredOutputBuiltin(input)

	// Code execution
	case "repl":
		return handleReplBuiltin(input)
	case "powershell":
		return handlePowershellBuiltin(input)
	case "cmd":
		return handleCmdBuiltin(input)
	case "windows_status":
		return handleWindowsStatusBuiltin(input)
	case "macos_system_profiler":
		return handleMacOSSystemProfilerBuiltin(input)
	case "macos_spotlight_search":
		return handleMacOSSpotlightSearchBuiltin(input)
	case "macos_app_list":
		return handleMacOSAppListBuiltin(input)
	case "macos_open":
		return handleMacOSOpenBuiltin(input)
	case "macos_screen_record":
		return handleMacOSScreenRecordBuiltin(input)
	case "macos_vm_service_screenshot":
		return handleMacOSVMServiceScreenshotBuiltin(input)

	// User interaction
	case "ask_user_question":
		return handleAskUserQuestionBuiltin(input)

	// Tasks (subprocess)
	case "task_create":
		return handleTaskCreateBuiltin(input)
	case "run_task_packet":
		return handleRunTaskPacketBuiltin(input)
	case "task_get":
		return handleTaskGetBuiltin(input)
	case "task_list":
		return handleTaskListBuiltin()
	case "task_stop":
		return handleTaskStopBuiltin(input)
	case "task_update":
		return handleTaskUpdateBuiltin(input)
	case "task_output":
		return handleTaskOutputBuiltin(input)

	// Workers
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

	// Teams / work ledger
	case "work_ledger":
		return handleWorkLedgerBuiltin(input)
	case "work_ledger_prune":
		return handleWorkLedgerPruneBuiltin(input)
	case "team_create":
		return handleTeamCreateBuiltin(input)
	case "team_list":
		return handleTeamListBuiltin()
	case "team_get":
		return handleTeamGetBuiltin(input)
	case "team_delete":
		return handleTeamDeleteBuiltin(input)
	case "team_orchestrate":
		return handleTeamOrchestrateBuiltin(input)
	case "team_cleanup":
		return handleTeamCleanupBuiltin(input)

	// Cron
	case "cron_create":
		return handleCronCreateBuiltin(input)
	case "cron_delete":
		return handleCronDeleteBuiltin(input)
	case "cron_list":
		return handleCronListBuiltin()

	// LSP
	case "lsp":
		return handleLSP(input)

	// MCP
	case "list_mcp_resources":
		return handleListMcpResourcesBuiltin(input)
	case "read_mcp_resource":
		return handleReadMcpResourceBuiltin(input)
	case "mcp_auth":
		return handleMcpAuthBuiltin(input)
	case "remote_trigger":
		return handleRemoteTriggerBuiltin(input)
	case "mcp":
		return handleMcpToolBuiltin(input)

	// Testing
	case "testing_permission":
		return handleTestingPermissionBuiltin(input)

	default:
		return "", fmt.Errorf("unknown builtin tool: %s", name)
	}
}

// executeToolWithEnforcer enforces permission check then dispatches to a builtin tool handler.
func executeToolWithEnforcer(enforcer *PermissionEnforcer, name string, input string) (string, error) {
	if enforcer != nil {
		result := enforcer.Check(name, input)
		if !result.IsAllowed() {
			return "", fmt.Errorf("permission denied for tool %s: %s", name, result.Reason)
		}
	}
	return executeBuiltinTool(name, input)
}
