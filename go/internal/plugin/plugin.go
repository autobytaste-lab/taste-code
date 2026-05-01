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
)

// PluginKind identifies the source of a plugin.
type PluginKind string

const (
	Builtin  PluginKind = "builtin"
	Bundled  PluginKind = "bundled"
	External PluginKind = "external"
)

func (k PluginKind) String() string { return string(k) }

// PermissionLevel represents the permission required by a plugin.
type PermissionLevel string

const (
	ReadOnly         PermissionLevel = "read-only"
	WorkspaceWrite   PermissionLevel = "workspace-write"
	DangerFullAccess PermissionLevel = "danger-full-access"
)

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

func (h *PluginHooks) IsEmpty() bool {
	return len(h.PreToolUse) == 0 && len(h.PostToolUse) == 0 && len(h.PostToolUseFailure) == 0
}

// PluginLifecycle defines init/shutdown commands.
type PluginLifecycle struct {
	Init     []string `json:"init"`
	Shutdown []string `json:"shutdown"`
}

func (l *PluginLifecycle) IsEmpty() bool {
	return len(l.Init) == 0 && len(l.Shutdown) == 0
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

// PluginManifest is the plugin.json file format.
type PluginManifest struct {
	Name           string               `json:"name"`
	Version        string               `json:"version"`
	Description    string               `json:"description"`
	Permissions    []string             `json:"permissions"`
	DefaultEnabled bool                 `json:"defaultEnabled"`
	Hooks          PluginHooks          `json:"hooks"`
	Lifecycle      PluginLifecycle      `json:"lifecycle"`
	Tools          []PluginToolManifest `json:"tools"`
}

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
	Metadata  PluginMetadata
	Hooks     PluginHooks
	Lifecycle PluginLifecycle
	Tools     []*PluginTool
	Active    bool
}

func (p *RegisteredPlugin) Name() string        { return p.Metadata.ID }
func (p *RegisteredPlugin) Description() string { return p.Metadata.Description }
func (p *RegisteredPlugin) Version() string     { return p.Metadata.Version }
func (p *RegisteredPlugin) Enabled() bool       { return p.Active }

// OnHook is a no-op for registered plugins — they use hooks from the manifest instead.
func (p *RegisteredPlugin) OnHook(hook LifecycleHook, data map[string]interface{}) error {
	return nil
}

// Cleanup runs shutdown lifecycle commands for this plugin.
func (p *RegisteredPlugin) Cleanup() error {
	for _, cmd := range p.Lifecycle.Shutdown {
		if err := runLifecycleCommand(p.Metadata.Name, "shutdown", cmd, p.Metadata.Root); err != nil {
			return fmt.Errorf("plugin %s cleanup failed: %w", p.Metadata.ID, err)
		}
	}
	return nil
}

func (p *RegisteredPlugin) Summary() PluginSummary {
	return PluginSummary{Metadata: p.Metadata, Enabled: p.Active}
}

// PluginSummary is a lightweight view of a plugin.
type PluginSummary struct {
	Metadata PluginMetadata
	Enabled  bool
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
}

func (t *PluginTool) Execute(input map[string]interface{}) (string, error) {
	inputJSON, err := json.Marshal(input)
	if err != nil {
		return "", fmt.Errorf("plugin tool %s: marshal input: %w", t.Name, err)
	}
	return t.ExecuteJSON(string(inputJSON))
}

func (t *PluginTool) ExecuteJSON(inputJSON string) (string, error) {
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
	if t.Root != "" {
		cmd.Dir = t.Root
		cmd.Env = append(cmd.Env,
			fmt.Sprintf("CLAWD_PLUGIN_ROOT=%s", t.Root),
			fmt.Sprintf("TASTECODE_PLUGIN_ROOT=%s", t.Root),
		)
	}

	start := time.Now()
	err := cmd.Run()
	duration := time.Since(start)

	if err != nil {
		return "", fmt.Errorf(
			"plugin tool `%s` from `%s` failed for `%s`: %v (stderr: %s, duration: %s)",
			t.Name, t.PluginID, t.Command,
			err, strings.TrimSpace(stderr.String()), duration,
		)
	}

	return strings.TrimSpace(stdout.String()), nil
}

// PluginError represents a plugin system error.
type PluginError struct {
	Code    string
	Message string
}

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
		if p.Active {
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
		if !p.Active {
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
		if !p.Active {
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
		if !p.Active || len(p.Lifecycle.Init) == 0 {
			continue
		}
		for _, cmd := range p.Lifecycle.Init {
			if err := runLifecycleCommand(p.Metadata.Name, "init", cmd, p.Metadata.Root); err != nil {
				return fmt.Errorf("plugin %s init failed: %w", p.Metadata.ID, err)
			}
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
		if p.Active && len(p.Lifecycle.Shutdown) > 0 {
			plugins = append(plugins, p)
		}
	}

	// Reverse order for shutdown
	for i := len(plugins) - 1; i >= 0; i-- {
		p := plugins[i]
		for _, cmd := range p.Lifecycle.Shutdown {
			if err := runLifecycleCommand(p.Metadata.Name, "shutdown", cmd, p.Metadata.Root); err != nil {
				return fmt.Errorf("plugin %s shutdown failed: %w", p.Metadata.ID, err)
			}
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

func NewPluginManagerConfig(configHome string) *PluginManagerConfig {
	return &PluginManagerConfig{
		ConfigHome:     configHome,
		EnabledPlugins: make(map[string]bool),
		InstallRoot:    filepath.Join(configHome, "plugins", "installed"),
		BundledRoot:    "", // set by caller if bundled plugins exist
	}
}

// PluginManager discovers and manages plugins.
