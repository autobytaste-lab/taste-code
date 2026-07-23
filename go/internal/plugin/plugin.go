// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Plugin struct with metadata (name, version, hooks) and hook registration. Defines PluginKind enum identifying the source of a plugin (builtin vs external).
package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// PluginKind identifies the source of a plugin.
type PluginKind string

const (
	Builtin  PluginKind = "builtin"
	Bundled  PluginKind = "bundled"
	External PluginKind = "external"
)

// PluginKind.String returns the string representation used for display and logging.
func (k PluginKind) String() string { return string(k) }

// PermissionLevel represents the permission required by a plugin.
type PermissionLevel string

const (
	ReadOnly         PermissionLevel = "read-only"
	WorkspaceWrite   PermissionLevel = "workspace-write"
	DangerFullAccess PermissionLevel = "danger-full-access"
)

// PermissionLevel.String returns the string representation used for display and logging.
func (p PermissionLevel) String() string { return string(p) }

// PluginMetadata holds plugin identification info.
type PluginMetadata struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Version        string     `json:"version"`
	Description    string     `json:"description"`
	Kind           PluginKind `json:"kind"`
	Source         string     `json:"source"`
	DefaultEnabled bool       `json:"defaultEnabled"`
	Root           string     `json:"-"`
}

// PluginHooks defines shell commands to run at lifecycle points.
type PluginHooks struct {
	PreToolUse         []string `json:"pre_tool_use"`
	PostToolUse        []string `json:"post_tool_use"`
	PostToolUseFailure []string `json:"post_tool_use_failure"`
}

// PluginHooks.UnmarshalJSON unmarshals json for the PluginHooks receiver.
func (h *PluginHooks) UnmarshalJSON(data []byte) error {
	var raw struct {
		PreToolUseSnake         []string `json:"pre_tool_use"`
		PostToolUseSnake        []string `json:"post_tool_use"`
		PostToolUseFailureSnake []string `json:"post_tool_use_failure"`
		PreToolUseRust          []string `json:"PreToolUse"`
		PostToolUseRust         []string `json:"PostToolUse"`
		PostToolUseFailureRust  []string `json:"PostToolUseFailure"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	h.PreToolUse = append(append([]string{}, raw.PreToolUseSnake...), raw.PreToolUseRust...)
	h.PostToolUse = append(append([]string{}, raw.PostToolUseSnake...), raw.PostToolUseRust...)
	h.PostToolUseFailure = append(append([]string{}, raw.PostToolUseFailureSnake...), raw.PostToolUseFailureRust...)
	return nil
}

// PluginHooks.IsEmpty reports whether empty for the PluginHooks receiver.
func (h *PluginHooks) IsEmpty() bool {
	return len(h.PreToolUse) == 0 && len(h.PostToolUse) == 0 && len(h.PostToolUseFailure) == 0
}

// PluginLifecycle defines init/shutdown commands.
type PluginLifecycle struct {
	Init     []string `json:"init"`
	Shutdown []string `json:"shutdown"`
}

// PluginLifecycle.UnmarshalJSON unmarshals json for the PluginLifecycle receiver.
func (l *PluginLifecycle) UnmarshalJSON(data []byte) error {
	var raw struct {
		InitLower     []string `json:"init"`
		ShutdownLower []string `json:"shutdown"`
		InitRust      []string `json:"Init"`
		ShutdownRust  []string `json:"Shutdown"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	l.Init = append(append([]string{}, raw.InitLower...), raw.InitRust...)
	l.Shutdown = append(append([]string{}, raw.ShutdownLower...), raw.ShutdownRust...)
	return nil
}

// PluginLifecycle.IsEmpty reports whether empty for the PluginLifecycle receiver.
func (l *PluginLifecycle) IsEmpty() bool {
	return len(l.Init) == 0 && len(l.Shutdown) == 0
}

// PluginState tracks the runtime health of a discovered plugin.
type PluginState string

const (
	PluginStateUnconfigured PluginState = "unconfigured"
	PluginStateValidated    PluginState = "validated"
	PluginStateStarting     PluginState = "starting"
	PluginStateHealthy      PluginState = "healthy"
	PluginStateFailed       PluginState = "failed"
	PluginStateShuttingDown PluginState = "shutting_down"
	PluginStateStopped      PluginState = "stopped"
)

// PluginState.String returns the string representation used for display and logging.
func (s PluginState) String() string {
	if s == "" {
		return string(PluginStateUnconfigured)
	}
	return string(s)
}

// PluginToolManifest defines a tool provided by a plugin.
type PluginToolManifest struct {
	Name               string          `json:"name"`
	Description        string          `json:"description"`
	InputSchema        json.RawMessage `json:"inputSchema"`
	Command            string          `json:"command"`
	Args               []string        `json:"args"`
	RequiredPermission PermissionLevel `json:"requiredPermission"`
}

// PluginUIManifest declares host-rendered UI surfaces a plugin wants to expose.
type PluginUIManifest struct {
	Icon             string                          `json:"icon,omitempty"`
	Setup            *PluginUISetupManifest          `json:"setup,omitempty"`
	RightSidebarTabs []PluginRightSidebarTabManifest `json:"rightSidebarTabs,omitempty"`
}

type PluginUISetupManifest struct {
	Title              string   `json:"title,omitempty"`
	Description        string   `json:"description,omitempty"`
	Requirements       []string `json:"requirements,omitempty"`
	Scopes             []string `json:"scopes,omitempty"`
	PrimaryActionLabel string   `json:"primaryActionLabel,omitempty"`
	PrimaryPrompt      string   `json:"primaryPrompt,omitempty"`
	HelpURL            string   `json:"helpUrl,omitempty"`
}

// PluginUIManifest.IsEmpty reports whether empty for the PluginUIManifest receiver.
func (ui PluginUIManifest) IsEmpty() bool {
	return ui.Icon == "" && ui.Setup == nil && len(ui.RightSidebarTabs) == 0
}

type PluginRightSidebarTabManifest struct {
	ID          string                         `json:"id"`
	Title       string                         `json:"title"`
	Icon        string                         `json:"icon,omitempty"`
	Description string                         `json:"description,omitempty"`
	Renderer    string                         `json:"renderer,omitempty"`
	Tool        string                         `json:"tool,omitempty"`
	InputLabel  string                         `json:"inputLabel,omitempty"`
	InputHint   string                         `json:"inputHint,omitempty"`
	DefaultOpen bool                           `json:"defaultOpen,omitempty"`
	Actions     []PluginRightSidebarActionSpec `json:"actions,omitempty"`
}

type PluginRightSidebarActionSpec struct {
	ID             string `json:"id,omitempty"`
	Label          string `json:"label"`
	Description    string `json:"description,omitempty"`
	Tool           string `json:"tool,omitempty"`
	Action         string `json:"action,omitempty"`
	Execution      string `json:"execution,omitempty"`
	PromptTemplate string `json:"promptTemplate,omitempty"`
	Primary        bool   `json:"primary,omitempty"`
}

// PluginManifest is the plugin.json file format.
type PluginManifest struct {
	ManifestVersion int                            `json:"manifestVersion,omitempty"`
	Name            string                         `json:"name"`
	DisplayName     string                         `json:"displayName,omitempty"`
	Version         string                         `json:"version"`
	Description     string                         `json:"description"`
	TasteCode       TasteCodeCompatibility         `json:"tastecode,omitempty"`
	Permissions     []string                       `json:"permissions"`
	DefaultEnabled  bool                           `json:"defaultEnabled"`
	Hooks           PluginHooks                    `json:"hooks"`
	Lifecycle       PluginLifecycle                `json:"lifecycle"`
	Tools           []PluginToolManifest           `json:"tools"`
	UI              PluginUIManifest               `json:"ui"`
	McpServers      map[string]PluginMcpServerSpec `json:"mcpServers,omitempty"`
}

type PluginMcpSecretSpec struct {
	Secret   bool   `json:"secret"`
	Required bool   `json:"required"`
	Scope    string `json:"scope"`
	Prompt   string `json:"prompt,omitempty"`
	Value    string `json:"value,omitempty"`
}

type PluginMcpSmokeExpectation struct {
	Success  bool `json:"success"`
	NonEmpty bool `json:"nonEmpty,omitempty"`
}

type PluginMcpSmokeTestSpec struct {
	Name   string                    `json:"name"`
	Tool   string                    `json:"tool"`
	Input  map[string]interface{}    `json:"input,omitempty"`
	Expect PluginMcpSmokeExpectation `json:"expect"`
}

type PluginMcpToolsetSpec struct {
	Name         string   `json:"name"`
	Description  string   `json:"description,omitempty"`
	Availability string   `json:"availability,omitempty"`
	URL          string   `json:"url,omitempty"`
	ReadOnlyURL  string   `json:"readOnlyUrl,omitempty"`
	Default      bool     `json:"default,omitempty"`
	Special      bool     `json:"special,omitempty"`
	Tools        []string `json:"tools,omitempty"`
}

type PluginMcpToolSpec struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

type PluginMcpServerSpec struct {
	Transport       string                         `json:"transport,omitempty"`
	Command         string                         `json:"command,omitempty"`
	Args            []string                       `json:"args,omitempty"`
	StdioFraming    string                         `json:"stdio_framing,omitempty"`
	Env             map[string]PluginMcpSecretSpec `json:"env,omitempty"`
	URL             string                         `json:"url,omitempty"`
	Headers         map[string]PluginMcpSecretSpec `json:"headers,omitempty"`
	HeadersHelper   string                         `json:"headersHelper,omitempty"`
	OAuth           *config.McpOAuthConfig         `json:"oauth,omitempty"`
	SmokeTests      []PluginMcpSmokeTestSpec       `json:"smokeTests,omitempty"`
	Tools           []PluginMcpToolSpec            `json:"tools,omitempty"`
	Toolsets        []PluginMcpToolsetSpec         `json:"toolsets,omitempty"`
	DefaultToolsets []string                       `json:"defaultToolsets,omitempty"`
	ToolsetsSource  string                         `json:"toolsetsSource,omitempty"`
	ToolsetsHeader  string                         `json:"toolsetsHeader,omitempty"`
	ToolsHeader     string                         `json:"toolsHeader,omitempty"`
	ReadOnlyHeader  string                         `json:"readOnlyHeader,omitempty"`
	LockdownHeader  string                         `json:"lockdownHeader,omitempty"`
	InsidersHeader  string                         `json:"insidersHeader,omitempty"`
}

// PluginManifest.UnmarshalJSON unmarshals json for the PluginManifest receiver.
func (m *PluginManifest) UnmarshalJSON(data []byte) error {
	type alias PluginManifest
	var raw struct {
		alias
		DefaultEnabledSnake *bool `json:"default_enabled"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*m = PluginManifest(raw.alias)
	if raw.DefaultEnabledSnake != nil {
		m.DefaultEnabled = *raw.DefaultEnabledSnake
	}
	return nil
}

// PluginToolManifest.UnmarshalJSON unmarshals json for the PluginToolManifest receiver.
func (m *PluginToolManifest) UnmarshalJSON(data []byte) error {
	type alias PluginToolManifest
	var raw struct {
		alias
		InputSchemaSnake        json.RawMessage `json:"input_schema"`
		RequiredPermissionSnake PermissionLevel `json:"required_permission"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*m = PluginToolManifest(raw.alias)
	if len(raw.InputSchemaSnake) > 0 {
		m.InputSchema = raw.InputSchemaSnake
	}
	if raw.RequiredPermissionSnake != "" {
		m.RequiredPermission = raw.RequiredPermissionSnake
	}
	if m.RequiredPermission == "" {
		m.RequiredPermission = DangerFullAccess
	}
	return nil
}

// RegisteredPlugin is a loaded plugin with enabled state.
type RegisteredPlugin struct {
	Metadata   PluginMetadata
	Hooks      PluginHooks
	Lifecycle  PluginLifecycle
	Tools      []*PluginTool
	UI         PluginUIManifest
	McpServers map[string]PluginMcpServerSpec
	Active     bool

	State          PluginState
	LastError      string
	LastTransition int64
}

// RegisteredPlugin.Name implements the name operation for the RegisteredPlugin receiver.
func (p *RegisteredPlugin) Name() string { return p.Metadata.ID }

// RegisteredPlugin.Description implements the description operation for the RegisteredPlugin receiver.
func (p *RegisteredPlugin) Description() string { return p.Metadata.Description }

// RegisteredPlugin.Version implements the version operation for the RegisteredPlugin receiver.
func (p *RegisteredPlugin) Version() string { return p.Metadata.Version }

// RegisteredPlugin.Enabled implements the enabled operation for the RegisteredPlugin receiver.
func (p *RegisteredPlugin) Enabled() bool { return p.Active }

// OnHook is a no-op for registered plugins — they use hooks from the manifest instead.
func (p *RegisteredPlugin) OnHook(hook LifecycleHook, data map[string]interface{}) error {
	return nil
}

// Initialize runs init lifecycle commands and records Rust-style health state.
func (p *RegisteredPlugin) Initialize() error {
	if !p.Active {
		p.markState(PluginStateValidated, "")
		return nil
	}
	p.markState(PluginStateStarting, "")
	for _, cmd := range p.Lifecycle.Init {
		if err := runLifecycleCommand(p.Metadata.Name, "init", cmd, p.Metadata.Root); err != nil {
			p.markState(PluginStateFailed, err.Error())
			return fmt.Errorf("plugin %s init failed: %w", p.Metadata.ID, err)
		}
	}
	p.markState(PluginStateHealthy, "")
	return nil
}

// Cleanup runs shutdown lifecycle commands for this plugin.
func (p *RegisteredPlugin) Cleanup() error {
	if !p.Active {
		p.markState(PluginStateStopped, "")
		return nil
	}
	p.markState(PluginStateShuttingDown, "")
	for _, cmd := range p.Lifecycle.Shutdown {
		if err := runLifecycleCommand(p.Metadata.Name, "shutdown", cmd, p.Metadata.Root); err != nil {
			p.markState(PluginStateFailed, err.Error())
			return fmt.Errorf("plugin %s cleanup failed: %w", p.Metadata.ID, err)
		}
	}
	p.markState(PluginStateStopped, "")
	return nil
}

// RegisteredPlugin.Summary implements the summary operation for the RegisteredPlugin receiver.
func (p *RegisteredPlugin) Summary() PluginSummary {
	return PluginSummary{Metadata: p.Metadata, ID: p.Metadata.ID, Name: p.Metadata.Name, Version: p.Metadata.Version, Description: p.Metadata.Description, Kind: p.Metadata.Kind, Root: p.Metadata.Root, Enabled: p.Active, State: p.state(), LastError: p.LastError, LastTransition: p.LastTransition, UI: p.UI}
}

// RegisteredPlugin.Runnable runs nable for the RegisteredPlugin receiver.
func (p *RegisteredPlugin) Runnable() bool {
	if !p.Active {
		return false
	}
	switch p.state() {
	case PluginStateFailed, PluginStateShuttingDown, PluginStateStopped:
		return false
	default:
		return true
	}
}

// RegisteredPlugin.state implements the state operation for the RegisteredPlugin receiver.
func (p *RegisteredPlugin) state() PluginState {
	if p.State == "" {
		return PluginStateUnconfigured
	}
	return p.State
}

// RegisteredPlugin.markState implements the mark state operation for the RegisteredPlugin receiver.
func (p *RegisteredPlugin) markState(state PluginState, err string) {
	p.State = state
	p.LastError = err
	p.LastTransition = time.Now().Unix()
}

type PluginMCPClientSummary struct {
	ClientKind              string `json:"clientKind,omitempty"`
	Origin                  string `json:"origin,omitempty"`
	PluginID                string `json:"pluginId,omitempty"`
	PluginName              string `json:"pluginName,omitempty"`
	DeclaredName            string `json:"declaredName,omitempty"`
	ModuleRoot              string `json:"moduleRoot,omitempty"`
	Active                  bool   `json:"active,omitempty"`
	SourceURL               string `json:"sourceUrl,omitempty"`
	Intent                  string `json:"intent,omitempty"`
	ServerKey               string `json:"serverKey,omitempty"`
	TransportSummary        string `json:"transportSummary,omitempty"`
	AuthStatus              string `json:"authStatus,omitempty"`
	Status                  string `json:"status,omitempty"`
	LastTestResult          string `json:"lastTestResult,omitempty"`
	DiscoveredToolCount     int    `json:"discoveredToolCount,omitempty"`
	DiscoveredResourceCount int    `json:"discoveredResourceCount,omitempty"`
}

// PluginSummary is a lightweight view of a plugin.
type PluginSummary struct {
	Metadata       PluginMetadata         `json:"metadata"`
	ID             string                 `json:"id,omitempty"`
	Name           string                 `json:"name,omitempty"`
	Version        string                 `json:"version,omitempty"`
	Description    string                 `json:"description,omitempty"`
	Kind           PluginKind             `json:"kind,omitempty"`
	Root           string                 `json:"root,omitempty"`
	Enabled        bool                   `json:"enabled"`
	State          PluginState            `json:"state"`
	LastError      string                 `json:"lastError,omitempty"`
	LastTransition int64                  `json:"lastTransition,omitempty"`
	ToolCount      int                    `json:"toolCount,omitempty"`
	UI             PluginUIManifest       `json:"ui,omitempty"`
	MCPClient      PluginMCPClientSummary `json:"mcpClient,omitempty"`
}

// PluginTool wraps a manifest tool with execution capability.
type PluginTool struct {
	PluginID    string
	PluginName  string
	Name        string
	Description string
	InputSchema json.RawMessage
	Command     string
	Args        []string
	Permission  PermissionLevel
	Root        string
	BinRoot     string
}

// PluginTool.Execute implements the execute operation for the PluginTool receiver.
func (t *PluginTool) Execute(input map[string]interface{}) (string, error) {
	inputJSON, err := json.Marshal(input)
	if err != nil {
		return "", fmt.Errorf("plugin tool %s: marshal input: %w", t.Name, err)
	}
	return t.ExecuteJSON(string(inputJSON))
}

// PluginTool.ExecuteJSON implements the execute json operation for the PluginTool receiver.
func (t *PluginTool) ExecuteJSON(inputJSON string) (string, error) {
	return t.ExecuteJSONWithWorkspace(inputJSON, "")
}

// PluginTool.ExecuteJSONWithWorkspace implements the execute json with workspace operation for
// the PluginTool receiver.
func (t *PluginTool) ExecuteJSONWithWorkspace(inputJSON string, workspace string) (string, error) {
	inputJSON = strings.TrimSpace(inputJSON)
	if inputJSON == "" {
		inputJSON = "{}"
	}
	if !json.Valid([]byte(inputJSON)) {
		return "", fmt.Errorf("plugin tool %s: invalid JSON input", t.Name)
	}

	cmd := exec.Command(t.Command, t.Args...)
	cmd.Stdin = strings.NewReader(inputJSON)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	cmd.Env = append(os.Environ(),
		fmt.Sprintf("CLAWD_PLUGIN_ID=%s", t.PluginID),
		fmt.Sprintf("CLAWD_PLUGIN_NAME=%s", t.PluginName),
		fmt.Sprintf("CLAWD_TOOL_NAME=%s", t.Name),
		fmt.Sprintf("CLAWD_TOOL_INPUT=%s", inputJSON),
		fmt.Sprintf("TASTECODE_PLUGIN_ID=%s", t.PluginID),
		fmt.Sprintf("TASTECODE_PLUGIN_NAME=%s", t.PluginName),
		fmt.Sprintf("TASTECODE_TOOL_NAME=%s", t.Name),
		fmt.Sprintf("TASTECODE_TOOL_INPUT=%s", inputJSON),
	)
	if workspace != "" {
		cmd.Env = append(cmd.Env,
			fmt.Sprintf("CLAWD_WORKSPACE=%s", workspace),
			fmt.Sprintf("CLAWD_CWD=%s", workspace),
			fmt.Sprintf("TASTECODE_WORKSPACE=%s", workspace),
			fmt.Sprintf("TASTECODE_CWD=%s", workspace),
		)
	}
	if t.Root != "" {
		cmd.Dir = t.Root
		cmd.Env = append(cmd.Env,
			fmt.Sprintf("CLAWD_PLUGIN_ROOT=%s", t.Root),
			fmt.Sprintf("TASTECODE_PLUGIN_ROOT=%s", t.Root),
		)
	}
	if t.BinRoot != "" {
		cmd.Env = append(cmd.Env, fmt.Sprintf("TASTECODE_PLUGIN_BIN_ROOT=%s", t.BinRoot))
	}

	start := time.Now()
	err := cmd.Run()
	duration := time.Since(start)

	if err != nil {
		stderrText := strings.TrimSpace(stderr.String())
		stdoutText := strings.TrimSpace(stdout.String())
		outputText := stderrText
		if outputText == "" {
			outputText = stdoutText
		}
		return "", fmt.Errorf(
			"plugin tool `%s` from `%s` failed for `%s`: %v (output: %s, duration: %s)",
			t.Name, t.PluginID, t.Command,
			err, outputText, duration,
		)
	}

	return strings.TrimSpace(stdout.String()), nil
}

// PluginError represents a plugin system error.
type PluginError struct {
	Code    string
	Message string
}

// PluginError.Error returns the error message for this error value.
func (e *PluginError) Error() string { return e.Message }

var (
	ErrNotFound        = &PluginError{Code: "not_found", Message: "plugin not found"}
	ErrInvalidManifest = &PluginError{Code: "invalid_manifest", Message: "invalid plugin manifest"}
	ErrCommandFailed   = &PluginError{Code: "command_failed", Message: "plugin command failed"}
)

// PluginRegistry manages all loaded plugins.
type PluginRegistry struct {
	mu       sync.RWMutex
	plugins  map[string]*RegisteredPlugin
	failures []PluginLoadFailure
}

// NewPluginRegistry constructs and returns plugin registry.
func NewPluginRegistry() *PluginRegistry {
	return &PluginRegistry{
		plugins: make(map[string]*RegisteredPlugin),
	}
}

// Add registers a plugin. Returns error if tool name conflicts.
func (r *PluginRegistry) Add(p *RegisteredPlugin) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.plugins[p.Metadata.ID]; exists {
		return fmt.Errorf("plugin %s: already registered", p.Metadata.ID)
	}

	// Check for tool name conflicts
	for _, existing := range r.plugins {
		for _, et := range existing.Tools {
			for _, nt := range p.Tools {
				if et.Name == nt.Name && et.PluginID != nt.PluginID {
					return fmt.Errorf(
						"plugin tool `%s` is defined by both `%s` and `%s`",
						nt.Name, existing.Metadata.ID, p.Metadata.ID,
					)
				}
			}
		}
	}

	r.plugins[p.Metadata.ID] = p
	return nil
}

// Remove unregisters a plugin.
func (r *PluginRegistry) Remove(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.plugins, id)
}

// Get returns a registered plugin by ID.
func (r *PluginRegistry) Get(id string) (*RegisteredPlugin, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.plugins[id]
	return p, ok
}

// Contains checks if a plugin is registered.
func (r *PluginRegistry) Contains(id string) bool {
	_, ok := r.Get(id)
	return ok
}

// Plugins returns all registered plugins.
func (r *PluginRegistry) Plugins() []*RegisteredPlugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]*RegisteredPlugin, 0, len(r.plugins))
	for _, p := range r.plugins {
		result = append(result, p)
	}
	return result
}

// Summaries returns summaries for all plugins.
func (r *PluginRegistry) Summaries() []PluginSummary {
	r.mu.RLock()
	defer r.mu.RUnlock()
	summaries := make([]PluginSummary, 0, len(r.plugins))
	for _, p := range r.plugins {
		summaries = append(summaries, p.Summary())
	}
	return summaries
}

// EnabledPlugins returns only enabled plugins.
func (r *PluginRegistry) EnabledPlugins() []*RegisteredPlugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []*RegisteredPlugin
	for _, p := range r.plugins {
		if p.Runnable() {
			result = append(result, p)
		}
	}
	return result
}

// AggregatedHooks merges hooks from all enabled plugins.
func (r *PluginRegistry) AggregatedHooks() (*PluginHooks, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	hooks := &PluginHooks{}
	for _, p := range r.plugins {
		if !p.Runnable() {
			continue
		}
		if len(p.Hooks.PreToolUse) > 0 {
			hooks.PreToolUse = append(hooks.PreToolUse, p.Hooks.PreToolUse...)
		}
		if len(p.Hooks.PostToolUse) > 0 {
			hooks.PostToolUse = append(hooks.PostToolUse, p.Hooks.PostToolUse...)
		}
		if len(p.Hooks.PostToolUseFailure) > 0 {
			hooks.PostToolUseFailure = append(hooks.PostToolUseFailure, p.Hooks.PostToolUseFailure...)
		}
	}

	return hooks, nil
}

// AggregatedTools returns all tools from enabled plugins.
func (r *PluginRegistry) AggregatedTools() ([]*PluginTool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var tools []*PluginTool
	for _, p := range r.plugins {
		if !p.Runnable() {
			continue
		}
		tools = append(tools, p.Tools...)
	}
	return tools, nil
}

// Initialize runs init lifecycle commands for all enabled plugins.
func (r *PluginRegistry) Initialize() error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, p := range r.plugins {
		if !p.Active {
			continue
		}
		if err := p.Initialize(); err != nil {
			return err
		}
	}
	return nil
}

// Shutdown runs shutdown lifecycle commands for all enabled plugins (reverse order).
func (r *PluginRegistry) Shutdown() error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	plugins := make([]*RegisteredPlugin, 0, len(r.plugins))
	for _, p := range r.plugins {
		if p.Active {
			plugins = append(plugins, p)
		}
	}

	// Reverse order for shutdown
	for i := len(plugins) - 1; i >= 0; i-- {
		p := plugins[i]
		if err := p.Cleanup(); err != nil {
			return fmt.Errorf("plugin %s shutdown failed: %w", p.Metadata.ID, err)
		}
	}
	return nil
}

// PluginLoadFailure records a plugin that failed to load.
type PluginLoadFailure struct {
	PluginRoot string
	Kind       PluginKind
	Source     string
	Err        error
}

// PluginLoadFailure.Error returns the error message for this error value.
func (f *PluginLoadFailure) Error() string {
	return fmt.Sprintf("failed to load %s plugin from `%s` (source: %s): %v", f.Kind, f.PluginRoot, f.Source, f.Err)
}

// PluginManagerConfig holds configuration for the plugin manager.
type PluginManagerConfig struct {
	ConfigHome     string
	EnabledPlugins map[string]bool
	ExternalDirs   []string
	InstallRoot    string
	BundledRoot    string
	RegistryPath   string
}

// NewPluginManagerConfig constructs and returns plugin manager config.
func NewPluginManagerConfig(configHome string) *PluginManagerConfig {
	return &PluginManagerConfig{
		ConfigHome:     configHome,
		EnabledPlugins: make(map[string]bool),
		InstallRoot:    filepath.Join(configHome, "plugins", "installed"),
		BundledRoot:    "", // set by caller if bundled plugins exist
	}
}

// PluginManager discovers and manages plugins.
