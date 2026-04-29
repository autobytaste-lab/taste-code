// HookType enum defines the set of lifecycle hook points plugins may subscribe to (SessionStart, SessionEnd, MessageBefore, MessageAfter, ToolCall, Compaction). Thin abstraction layer for circular-import avoidance.
package plugins

import (
	"fmt"
	"strings"
	"sync"
)

// HookType identifies a plugin hook point.
type HookType string

const (
	HookBeforeMessage  HookType = "before_message"
	HookAfterMessage   HookType = "after_message"
	HookBeforeTool     HookType = "before_tool"
	HookAfterTool      HookType = "after_tool"
	HookBeforeSession  HookType = "before_session"
	HookAfterSession   HookType = "after_session"
	HookOnConfigChange HookType = "on_config_change"
)

// Plugin defines the lifecycle interface for all plugins.
type Plugin interface {
	Name() string
	Version() string
	Enabled() bool
	Initialize(config map[string]interface{}) error
	Start() error
	Stop() error
}

// HookCallback is a function registered to a hook point.
type HookCallback func(ctx HookContext) (HookResult, bool)

// HookContext carries data through a plugin hook invocation.
type HookContext struct {
	HookType  HookType
	SessionID string
	Data      map[string]interface{}
}

// HookResult is returned by a hook callback.
type HookResult struct {
	ShouldStop   bool // if true, stop processing further hooks
	ModifiedData map[string]interface{}
}

// HookRegistry manages plugin hook points and callbacks.
type HookRegistry struct {
	hooks    map[HookType][]HookCallback
	mu       sync.RWMutex
}

// NewHookRegistry creates a new hook registry.
func NewHookRegistry() *HookRegistry {
	return &HookRegistry{
		hooks: make(map[HookType][]HookCallback),
	}
}

// Register adds a callback to a hook point.
func (hr *HookRegistry) Register(hook HookType, cb HookCallback) {
	hr.mu.Lock()
	defer hr.mu.Unlock()
	hr.hooks[hook] = append(hr.hooks[hook], cb)
}

// Fire invokes all callbacks for a given hook type in order.
func (hr *HookRegistry) Fire(ctx HookContext) HookResult {
	hr.mu.RLock()
	callbacks, ok := hr.hooks[ctx.HookType]
	hr.mu.RUnlock()

	if !ok || len(callbacks) == 0 {
		return HookResult{}
	}

	var result HookResult
	for _, cb := range callbacks {
		res, shouldStop := cb(ctx)
		if shouldStop {
			result = res
			result.ShouldStop = true
			break
		}
		if len(res.ModifiedData) > 0 && result.ModifiedData == nil {
			result.ModifiedData = make(map[string]interface{})
		}
		for k, v := range res.ModifiedData {
			result.ModifiedData[k] = v
		}
		ctx.Data = mergeContext(ctx.Data, res.ModifiedData)
	}

	return result
}

// PluginManager manages the lifecycle of all registered plugins.
type PluginManager struct {
	plugins  map[string]Plugin
	hooks    *HookRegistry
	mu       sync.RWMutex
}

// NewPluginManager creates a new plugin manager with an empty hook registry.
func NewPluginManager() *PluginManager {
	return &PluginManager{
		plugins: make(map[string]Plugin),
		hooks:   NewHookRegistry(),
	}
}

// Register adds a plugin and wires its hooks.
func (pm *PluginManager) Register(p Plugin, config map[string]interface{}) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if _, exists := pm.plugins[p.Name()]; exists {
		return fmt.Errorf("plugin %s already registered", p.Name())
	}

	if err := p.Initialize(config); err != nil {
		return fmt.Errorf("initialize plugin %s: %w", p.Name(), err)
	}

	pm.plugins[p.Name()] = p
	return nil
}

// Start initializes and starts all enabled plugins.
func (pm *PluginManager) Start() error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	for name, p := range pm.plugins {
		if !p.Enabled() {
			continue
		}
		if err := p.Start(); err != nil {
			return fmt.Errorf("start plugin %s: %w", name, err)
		}
	}

	return nil
}

// Stop gracefully stops all plugins.
func (pm *PluginManager) Stop() error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	var lastErr error
	for _, p := range pm.plugins {
		if err := p.Stop(); err != nil {
			lastErr = fmt.Errorf("stop plugin %s: %w", p.Name(), err)
		}
	}

	return lastErr
}

// Hooks returns the hook registry for registering callbacks.
func (pm *PluginManager) Hooks() *HookRegistry {
	return pm.hooks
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

// Helper functions.

func mergeContext(base, extra map[string]interface{}) map[string]interface{} {
	if base == nil {
		return extra
	}
	for k, v := range extra {
		base[k] = v
	}
	return base
}

// BuiltinPlugin is a simple plugin implementation for built-in features.
type BuiltinPlugin struct {
	name    string
	version string
	enabled bool
	hooks   *HookRegistry
}

// NewBuiltinPlugin creates a new builtin plugin.
func NewBuiltinPlugin(name, version string, hooks *HookRegistry) *BuiltinPlugin {
	return &BuiltinPlugin{
		name:    name,
		version: version,
		enabled: true,
		hooks:   hooks,
	}
}

// Name returns the plugin name.
func (p *BuiltinPlugin) Name() string { return p.name }

// Version returns the plugin version.
func (p *BuiltinPlugin) Version() string { return p.version }

// Enabled returns whether the plugin is enabled.
func (p *BuiltinPlugin) Enabled() bool { return p.enabled }

// Initialize initializes the builtin plugin.
func (p *BuiltinPlugin) Initialize(config map[string]interface{}) error {
	return nil
}

// Start starts the builtin plugin.
func (p *BuiltinPlugin) Start() error {
	// Register default hooks for this plugin
	if p.name == "auto-compact" {
		p.hooks.Register(HookAfterMessage, func(ctx HookContext) (HookResult, bool) {
			msgLen := 0
			if ml, ok := ctx.Data["message_length"].(int); ok {
				msgLen = ml
			}
			if msgLen > 50000 {
				return HookResult{ShouldStop: true}, false
			}
			return HookResult{}, false
		})
	}

	if p.name == "git-sync" {
		p.hooks.Register(HookAfterTool, func(ctx HookContext) (HookResult, bool) {
			if toolName, ok := ctx.Data["tool_name"].(string); ok && strings.HasPrefix(toolName, "write_file") {
				return HookResult{ModifiedData: map[string]interface{}{"auto_git_stage": true}}, false
			}
			return HookResult{}, false
		})
	}

	return nil
}

// Stop stops the builtin plugin.
func (p *BuiltinPlugin) Stop() error { return nil }
