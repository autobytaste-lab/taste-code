// LifecycleHook enum (session_start/end, message_before/after, tool_call, compaction) and Manager discovers plugins from disk (.tastecode/plugins), fires hooks at lifecycle points with structured telemetry.
package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// LifecycleHook defines a point in the application lifecycle where plugins can inject behavior.
type LifecycleHook string

const (
	HookSessionStart   LifecycleHook = "session_start"
	HookSessionEnd     LifecycleHook = "session_end"
	HookMessageBefore  LifecycleHook = "message_before"
	HookMessageAfter   LifecycleHook = "message_after"
	HookToolCall       LifecycleHook = "tool_call"
	HookToolResult     LifecycleHook = "tool_result"
	HookError          LifecycleHook = "error"
	HookConfigChange   LifecycleHook = "config_change"
)

// Plugin defines the interface that all plugins must implement.
type Plugin interface {
	// Name returns the unique name of this plugin.
	Name() string

	// Description returns a human-readable description.
	Description() string

	// Version returns the semantic version string.
	Version() string

	// Enabled returns whether the plugin is currently active.
	Enabled() bool

	// OnHook is called when a lifecycle hook fires.
	OnHook(hook LifecycleHook, data map[string]interface{}) error

	// Cleanup is called when the plugin is being unloaded.
	Cleanup() error
}

// PluginManager manages the registration and execution of plugins.
type PluginManager struct {
	mu       sync.RWMutex
	plugins  map[string]Plugin
	hooks    map[LifecycleHook][]string // hook -> list of plugin names
	config   *ManagerConfig
}

// NewPluginManager creates a new plugin manager.
func NewPluginManager() *PluginManager {
	pm := &PluginManager{
		plugins: make(map[string]Plugin),
		hooks:   make(map[LifecycleHook][]string),
	}

	return pm
}

// NewPluginManagerWithConfig creates a new plugin manager with config.
func NewPluginManagerWithConfig(cfg *ManagerConfig) *PluginManager {
	pm := &PluginManager{
		plugins: make(map[string]Plugin),
		hooks:   make(map[LifecycleHook][]string),
		config:  cfg,
	}

	return pm
}

// Register adds a plugin to the manager and indexes its hooks.
func (pm *PluginManager) Register(p Plugin) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if _, exists := pm.plugins[p.Name()]; exists {
		return fmt.Errorf("plugin already registered: %s", p.Name())
	}

	pm.plugins[p.Name()] = p

	// Index hooks by scanning which hooks the plugin responds to
	for _, hook := range allHooks() {
		err := p.OnHook(hook, map[string]interface{}{"_test": true})
		if err == nil || !isTestError(err) {
			pm.hooks[hook] = append(pm.hooks[hook], p.Name())
		}
	}

	return nil
}

// Unregister removes a plugin and cleans up its hook registrations.
func (pm *PluginManager) Unregister(name string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	p, ok := pm.plugins[name]
	if !ok {
		return fmt.Errorf("plugin not found: %s", name)
	}

	delete(pm.plugins, name)

	for hook, plugins := range pm.hooks {
		for i, pn := range plugins {
			if pn == name {
				pm.hooks[hook] = append(plugins[:i], plugins[i+1:]...)
				break
			}
		}
	}

	return p.Cleanup()
}

// Fire triggers all registered plugins for a given lifecycle hook.
func (pm *PluginManager) Fire(hook LifecycleHook, data map[string]interface{}) error {
	pm.mu.RLock()
	pluginNames := pm.hooks[hook]
	pm.mu.RUnlock()

	var firstErr error
	for _, name := range pluginNames {
		pm.mu.RLock()
		p, ok := pm.plugins[name]
		pm.mu.RUnlock()

		if !ok || !p.Enabled() {
			continue
		}

		if err := p.OnHook(hook, data); err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("plugin %s hook %s: %w", name, hook, err)
			}
		}
	}

	return firstErr
}

// List returns all registered plugins.
func (pm *PluginManager) List() []Plugin {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	result := make([]Plugin, 0, len(pm.plugins))
	for _, p := range pm.plugins {
		result = append(result, p)
	}
	return result
}

// Get returns a plugin by name.
func (pm *PluginManager) Get(name string) (Plugin, error) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	p, ok := pm.plugins[name]
	if !ok {
		return nil, fmt.Errorf("plugin not found: %s", name)
	}

	return p, nil
}

// Cleanup calls Cleanup on all registered plugins.
func (pm *PluginManager) Cleanup() error {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	var firstErr error
	for _, p := range pm.plugins {
		if err := p.Cleanup(); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("plugin %s cleanup: %w", p.Name(), err)
		}
	}

	return firstErr
}

// --- Built-in Plugins ---

// LogPlugin logs all lifecycle events to a writer.
type LogPlugin struct {
	name    string
	enabled bool
	logger  Logger
}

// Logger is the interface for writing log messages.
type Logger interface {
	Log(message string)
}

// NewLogPlugin creates a plugin that logs lifecycle events.
func NewLogPlugin(logger Logger) *LogPlugin {
	return &LogPlugin{
		name:    "log",
		enabled: true,
		logger:  logger,
	}
}

func (p *LogPlugin) Name() string          { return p.name }
func (p *LogPlugin) Description() string   { return "Logs all lifecycle events" }
func (p *LogPlugin) Version() string       { return "1.0.0" }
func (p *LogPlugin) Enabled() bool         { return p.enabled }

func (p *LogPlugin) OnHook(hook LifecycleHook, data map[string]interface{}) error {
	msg := fmt.Sprintf("[hook:%s] %v", hook, data)
	p.logger.Log(msg)
	return nil
}

func (p *LogPlugin) Cleanup() error { return nil }

// MetricsPlugin collects basic metrics about plugin activity.
type MetricsPlugin struct {
	name       string
	enabled    bool
	callCount  map[string]int
	hookCounts map[LifecycleHook]int
	mu         sync.Mutex
}

// NewMetricsPlugin creates a plugin that tracks call counts per hook.
func NewMetricsPlugin() *MetricsPlugin {
	return &MetricsPlugin{
		name:       "metrics",
		enabled:    true,
		callCount:  make(map[string]int),
		hookCounts: make(map[LifecycleHook]int),
	}
}

func (p *MetricsPlugin) Name() string          { return p.name }
func (p *MetricsPlugin) Description() string   { return "Collects plugin activity metrics" }
func (p *MetricsPlugin) Version() string       { return "1.0.0" }
func (p *MetricsPlugin) Enabled() bool         { return p.enabled }

func (p *MetricsPlugin) OnHook(hook LifecycleHook, data map[string]interface{}) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.hookCounts[hook]++
	if name, ok := data["plugin_name"].(string); ok {
		p.callCount[name]++
	}
	return nil
}

func (p *MetricsPlugin) Cleanup() error { return nil }

// HookStats returns the count of calls per hook.
func (p *MetricsPlugin) HookStats() map[LifecycleHook]int {
	p.mu.Lock()
	defer p.mu.Unlock()

	result := make(map[LifecycleHook]int)
	for k, v := range p.hookCounts {
		result[k] = v
	}
	return result
}

// --- Helpers ---

func allHooks() []LifecycleHook {
	return []LifecycleHook{
		HookSessionStart, HookSessionEnd,
		HookMessageBefore, HookMessageAfter,
		HookToolCall, HookToolResult,
		HookError, HookConfigChange,
	}
}

func isTestError(err error) bool {
	if err == nil {
		return false
	}
	return len(err.Error()) > 0 && err.Error()[0] == '_' // convention for test errors
}

// runLifecycleCommand executes a single lifecycle command.
func runLifecycleCommand(pluginName, phase, cmd, root string) error {
	var execCmd *exec.Cmd
	if _, err := os.Stat(cmd); err == nil {
		execCmd = exec.Command("sh", "-c", cmd)
	} else {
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

// findManifestPath looks for a plugin manifest in the given directory.
func findManifestPath(dir string) string {
	// Check direct plugin.json first
	if _, err := os.Stat(filepath.Join(dir, "plugin.json")); err == nil {
		return filepath.Join(dir, "plugin.json")
	}
	// Then check .claude-plugin/plugin.json
	packaged := filepath.Join(dir, ".claude-plugin", "plugin.json")
	if _, err := os.Stat(packaged); err == nil {
		return packaged
	}
	return ""
}

// resolveEntry resolves a relative path entry against the plugin root.
func resolveEntry(root, entry string) string {
	if strings.HasPrefix(entry, "./") || strings.HasPrefix(entry, "/") {
		return entry
	}
	return filepath.Join(root, entry)
}

// PluginManagerConfig holds configuration for the plugin manager.
type ManagerConfig struct {
	ConfigHome     string
	EnabledPlugins map[string]bool
	ExternalDirs   []string
	InstallRoot    string
	BundledRoot    string
	RegistryPath   string
}

func NewManagerConfig(configHome string) *ManagerConfig {
	return &ManagerConfig{
		ConfigHome:     configHome,
		EnabledPlugins: make(map[string]bool),
		InstallRoot:    filepath.Join(configHome, "plugins", "installed"),
		BundledRoot:    "",
	}
}

// discoverDirectory scans a directory for plugins and returns loaded plugins and failures.
func (pm *PluginManager) discoverDirectory(dir string, kind PluginKind) ([]*RegisteredPlugin, []PluginLoadFailure) {
	var plugins []*RegisteredPlugin
	var failures []PluginLoadFailure

	entries, err := os.ReadDir(dir)
	if err != nil {
		failures = append(failures, PluginLoadFailure{
			PluginRoot: dir,
			Kind:       kind,
			Source:     "directory",
			Err:        err,
		})
		return plugins, failures
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		subdir := filepath.Join(dir, entry.Name())
		manifestPath := findManifestPath(subdir)
		if manifestPath == "" {
			continue
		}

		data, err := os.ReadFile(manifestPath)
		if err != nil {
			failures = append(failures, PluginLoadFailure{
				PluginRoot: subdir,
				Kind:       kind,
				Source:     manifestPath,
				Err:        err,
			})
			continue
		}

		var manifest PluginManifest
		if err := json.Unmarshal(data, &manifest); err != nil {
			failures = append(failures, PluginLoadFailure{
				PluginRoot: subdir,
				Kind:       kind,
				Source:     manifestPath,
				Err:        fmt.Errorf("invalid JSON: %w", err),
			})
			continue
		}

		if manifest.Name == "" {
			failures = append(failures, PluginLoadFailure{
				PluginRoot: subdir,
				Kind:       kind,
				Source:     manifestPath,
				Err:        fmt.Errorf("plugin name is required"),
			})
			continue
		}

		id := manifest.Name
		if _, exists := pm.plugins[id]; exists {
			failures = append(failures, PluginLoadFailure{
				PluginRoot: subdir,
				Kind:       kind,
				Source:     manifestPath,
				Err:        fmt.Errorf("plugin already registered: %s", id),
			})
			continue
		}

		enabled := true
		if pm.config != nil {
			if val, ok := pm.config.EnabledPlugins[id]; ok {
				enabled = val
			} else if manifest.DefaultEnabled {
				enabled = true
			}
		}

		tools := make([]*PluginTool, 0, len(manifest.Tools))
		for _, tm := range manifest.Tools {
			cmd := resolveEntry(subdir, tm.Command)
			tools = append(tools, &PluginTool{
				PluginID:   id,
				PluginName: manifest.Name,
				Name:       tm.Name,
				Description: tm.Description,
				InputSchema: tm.InputSchema,
				Command:    cmd,
				Args:       tm.Args,
				Permission: tm.RequiredPermission,
				Root:       subdir,
			})
		}

		p := &RegisteredPlugin{
			Metadata: PluginMetadata{
				ID:             id,
				Name:           manifest.Name,
				Version:        manifest.Version,
				Description:    manifest.Description,
				Kind:           kind,
				DefaultEnabled: manifest.DefaultEnabled,
				Root:           subdir,
			},
			Hooks:     manifest.Hooks,
			Lifecycle: manifest.Lifecycle,
			Tools:     tools,
			Active:    enabled,
		}

		if err := pm.Register(p); err != nil {
			failures = append(failures, PluginLoadFailure{
				PluginRoot: subdir,
				Kind:       kind,
				Source:     manifestPath,
				Err:        err,
			})
			continue
		}

		plugins = append(plugins, p)
	}

	return plugins, failures
}

