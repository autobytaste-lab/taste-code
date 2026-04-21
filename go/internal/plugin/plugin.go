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
	ReadOnly        PermissionLevel = "read-only"
	WorkspaceWrite  PermissionLevel = "workspace-write"
	DangerFullAccess PermissionLevel = "danger-full-access"
)

func (p PermissionLevel) String() string { return string(p) }

// PluginMetadata holds plugin identification info.
type PluginMetadata struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Version         string    `json:"version"`
	Description     string    `json:"description"`
	Kind            PluginKind `json:"kind"`
	Source          string    `json:"source"`
	DefaultEnabled  bool      `json:"default_enabled"`
	Root            string    `json:"-"`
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
	Name              string          `json:"name"`
	Description       string          `json:"description"`
	InputSchema       json.RawMessage `json:"input_schema"`
	Command           string          `json:"command"`
	Args              []string        `json:"args"`
	RequiredPermission PermissionLevel `json:"required_permission"`
}

// PluginManifest is the plugin.json file format.
type PluginManifest struct {
	Name            string               `json:"name"`
	Version         string               `json:"version"`
	Description     string               `json:"description"`
	Permissions     []string             `json:"permissions"`
	DefaultEnabled  bool                 `json:"default_enabled"`
	Hooks           PluginHooks          `json:"hooks"`
	Lifecycle       PluginLifecycle      `json:"lifecycle"`
	Tools           []PluginToolManifest `json:"tools"`
}

// RegisteredPlugin is a loaded plugin with enabled state.
type RegisteredPlugin struct {
	Metadata  PluginMetadata
	Hooks     PluginHooks
	Lifecycle PluginLifecycle
	Tools     []*PluginTool
	Enabled   bool
}

func (p *RegisteredPlugin) Summary() PluginSummary {
	return PluginSummary{Metadata: p.Metadata, Enabled: p.Enabled}
}

// PluginSummary is a lightweight view of a plugin.
type PluginSummary struct {
	Metadata PluginMetadata
	Enabled  bool
}

// PluginTool wraps a manifest tool with execution capability.
type PluginTool struct {
	PluginID   string
	PluginName string
	Name       string
	Description string
	InputSchema json.RawMessage
	Command    string
	Args       []string
	Permission PermissionLevel
	Root       string
}

func (t *PluginTool) Execute(input map[string]interface{}) (string, error) {
	inputJSON, err := json.Marshal(input)
	if err != nil {
		return "", fmt.Errorf("plugin tool %s: marshal input: %w", t.Name, err)
	}

	cmd := exec.Command(t.Command, t.Args...)
	cmd.Stdin = strings.NewReader(string(inputJSON))
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	cmd.Env = append(os.Environ(),
		fmt.Sprintf("TASTECODE_PLUGIN_ID=%s", t.PluginID),
		fmt.Sprintf("TASTECODE_PLUGIN_NAME=%s", t.PluginName),
		fmt.Sprintf("TASTECODE_TOOL_NAME=%s", t.Name),
		fmt.Sprintf("TASTECODE_TOOL_INPUT=%s", string(inputJSON)),
	)
	if t.Root != "" {
		cmd.Dir = t.Root
		cmd.Env = append(cmd.Env, fmt.Sprintf("TASTECODE_PLUGIN_ROOT=%s", t.Root))
	}

	start := time.Now()
	err = cmd.Run()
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
		if p.Enabled {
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
		if !p.Enabled {
			continue
		}
		hooks.PreToolUse = append(hooks.PreToolUse, p.Hooks.PreToolUse...)
		hooks.PostToolUse = append(hooks.PostToolUse, p.Hooks.PostToolUse...)
		hooks.PostToolUseFailure = append(hooks.PostToolUseFailure, p.Hooks.PostToolUseFailure...)
	}

	return hooks, nil
}

// AggregatedTools returns all tools from enabled plugins.
func (r *PluginRegistry) AggregatedTools() ([]*PluginTool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var tools []*PluginTool
	for _, p := range r.plugins {
		if !p.Enabled {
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
		if !p.Enabled || len(p.Lifecycle.Init) == 0 {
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
		if p.Enabled && len(p.Lifecycle.Shutdown) > 0 {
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
	ConfigHome      string
	EnabledPlugins  map[string]bool
	ExternalDirs    []string
	InstallRoot     string
	BundledRoot     string
	RegistryPath    string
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
type PluginManager struct {
	config *PluginManagerConfig
	registry *PluginRegistry
}

func NewPluginManager(config *PluginManagerConfig) *PluginManager {
	return &PluginManager{
		config:   config,
		registry: NewPluginRegistry(),
	}
}

// DiscoverPlugins scans all plugin directories and loads manifests.
func (m *PluginManager) DiscoverPlugins() ([]*RegisteredPlugin, []error) {
	var plugins []*RegisteredPlugin
	var failures []error

	// Load from install root
	if m.config.InstallRoot != "" {
		dirPlugins, dirFailures := m.discoverDirectory(m.config.InstallRoot, External)
		plugins = append(plugins, dirPlugins...)
		for _, f := range dirFailures {
			failures = append(failures, fmt.Errorf("install root: %w", f))
		}
	}

	// Load from bundled root
	if m.config.BundledRoot != "" {
		dirPlugins, dirFailures := m.discoverDirectory(m.config.BundledRoot, Bundled)
		plugins = append(plugins, dirPlugins...)
		for _, f := range dirFailures {
			failures = append(failures, fmt.Errorf("bundled root: %w", f))
		}
	}

	// Load from external directories
	for _, dir := range m.config.ExternalDirs {
		dirPlugins, dirFailures := m.discoverDirectory(dir, External)
		plugins = append(plugins, dirPlugins...)
		for _, f := range dirFailures {
			failures = append(failures, fmt.Errorf("external dir %s: %w", dir, f))
		}
	}

	return plugins, failures
}

// discoverDirectory scans a directory for plugin manifests.
func (m *PluginManager) discoverDirectory(dir string, kind PluginKind) ([]*RegisteredPlugin, []error) {
	var plugins []*RegisteredPlugin
	var failures []error

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, []error{fmt.Errorf("read dir %s: %w", dir, err)}
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		root := filepath.Join(dir, entry.Name())
		manifestPath := findManifestPath(root)
		if manifestPath == "" {
			continue // not a plugin directory
		}

		plugin, err := m.loadPluginFromDirectory(root, kind, entry.Name(), manifestPath)
		if err != nil {
			failures = append(failures, &PluginLoadFailure{
				PluginRoot: root,
				Kind:       kind,
				Source:     dir,
				Err:        err,
			})
			continue
		}

		plugins = append(plugins, plugin)
	}

	return plugins, failures
}

// findManifestPath looks for plugin.json in a directory.
func findManifestPath(root string) string {
	direct := filepath.Join(root, "plugin.json")
	if _, err := os.Stat(direct); err == nil {
		return direct
	}

	packaged := filepath.Join(root, ".claude-plugin", "plugin.json")
	if _, err := os.Stat(packaged); err == nil {
		return packaged
	}

	return ""
}

// loadPluginFromDirectory loads a plugin from its root directory.
func (m *PluginManager) loadPluginFromDirectory(
	root string,
	kind PluginKind,
	source string,
	manifestPath string,
) (*RegisteredPlugin, error) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}

	var manifest PluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}

	// Validate required fields
	if strings.TrimSpace(manifest.Name) == "" {
		return nil, &PluginError{Code: "invalid_manifest", Message: "plugin name cannot be empty"}
	}
	if strings.TrimSpace(manifest.Version) == "" {
		return nil, &PluginError{Code: "invalid_manifest", Message: "plugin version cannot be empty"}
	}

	id := fmt.Sprintf("%s@%s", manifest.Name, kind)

	// Resolve hook paths relative to root
	hooks := resolveHooks(root, manifest.Hooks)
	lifecycle := resolveLifecycle(root, manifest.Lifecycle)

	// Build tools
	var tools []*PluginTool
	for _, toolManifest := range manifest.Tools {
		cmd := toolManifest.Command
		if !filepath.IsAbs(cmd) && !strings.HasPrefix(cmd, "./") && !strings.HasPrefix(cmd, "../") {
			cmd = filepath.Join(root, cmd)
		}

		tools = append(tools, &PluginTool{
			PluginID:   id,
			PluginName: manifest.Name,
			Name:       toolManifest.Name,
			Description: toolManifest.Description,
			InputSchema: toolManifest.InputSchema,
			Command:    cmd,
			Args:       toolManifest.Args,
			Permission: toolManifest.RequiredPermission,
			Root:       root,
		})
	}

	enabled := m.config.EnabledPlugins[id]
	if !m.config.EnabledPlugins[id] {
		switch kind {
		case Builtin, Bundled:
			enabled = manifest.DefaultEnabled
		case External:
			enabled = false // external plugins default to disabled
		}
	}

	return &RegisteredPlugin{
		Metadata: PluginMetadata{
			ID:             id,
			Name:           manifest.Name,
			Version:        manifest.Version,
			Description:    manifest.Description,
			Kind:           kind,
			Source:         source,
			DefaultEnabled: manifest.DefaultEnabled,
			Root:           root,
		},
		Hooks:     hooks,
		Lifecycle: lifecycle,
		Tools:     tools,
		Enabled:   enabled,
	}, nil
}

// resolveHooks resolves relative paths in hook entries.
func resolveHooks(root string, hooks PluginHooks) PluginHooks {
	resolved := hooks
	for i, cmd := range resolved.PreToolUse {
		resolved.PreToolUse[i] = resolveEntry(root, cmd)
	}
	for i, cmd := range resolved.PostToolUse {
		resolved.PostToolUse[i] = resolveEntry(root, cmd)
	}
	for i, cmd := range resolved.PostToolUseFailure {
		resolved.PostToolUseFailure[i] = resolveEntry(root, cmd)
	}
	return resolved
}

// resolveLifecycle resolves relative paths in lifecycle entries.
func resolveLifecycle(root string, lifecycle PluginLifecycle) PluginLifecycle {
	resolved := lifecycle
	for i, cmd := range resolved.Init {
		resolved.Init[i] = resolveEntry(root, cmd)
	}
	for i, cmd := range resolved.Shutdown {
		resolved.Shutdown[i] = resolveEntry(root, cmd)
	}
	return resolved
}

// resolveEntry resolves a command entry to an absolute path if it's relative.
func resolveEntry(root, entry string) string {
	if filepath.IsAbs(entry) || strings.HasPrefix(entry, "./") || strings.HasPrefix(entry, "../") {
		return entry
	}
	return filepath.Join(root, entry)
}

// runLifecycleCommand executes a single lifecycle command.
func runLifecycleCommand(pluginName, phase, cmd, root string) error {
	var execCmd *exec.Cmd
	if _, err := os.Stat(cmd); err == nil {
		// It's a file path — execute directly
		execCmd = exec.Command("sh", "-c", cmd)
	} else {
		// Treat as shell command
		execCmd = exec.Command("sh", "-lc", cmd)
	}

	if root != "" {
		execCmd.Dir = root
	}
	execCmd.Env = append(os.Environ(), fmt.Sprintf("TASTECODE_PLUGIN_PHASE=%s", phase))

	output, err := execCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf(
			"plugin `%s` %s failed for `%s`: exit status %v (output: %s)",
			pluginName, phase, cmd, err, strings.TrimSpace(string(output)),
		)
	}
	return nil
}

// ListPlugins returns all discovered plugins with their summaries.
func (m *PluginManager) ListPlugins() ([]PluginSummary, []error) {
	plugins, failures := m.DiscoverPlugins()

	for _, p := range plugins {
		if err := m.registry.Add(p); err != nil {
			failures = append(failures, fmt.Errorf("add plugin %s: %w", p.Metadata.ID, err))
		}
	}

	summaries := make([]PluginSummary, 0, len(plugins))
	for _, p := range plugins {
		summaries = append(summaries, p.Summary())
	}

	return summaries, failures
}

// GetRegistry returns the current plugin registry.
func (m *PluginManager) GetRegistry() *PluginRegistry {
	return m.registry
}
