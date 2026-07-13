// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// LifecycleHook enum (session_start/end, message_before/after, tool_call, compaction) and Manager discovers plugins from disk (.tastecode/plugins), fires hooks at lifecycle points with structured telemetry.
package plugin

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/autobytaste-lab/tastecode-go/internal/mcp"
	"github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
)

// LifecycleHook defines a point in the application lifecycle where plugins can inject behavior.
type LifecycleHook string

const (
	HookSessionStart  LifecycleHook = "session_start"
	HookSessionEnd    LifecycleHook = "session_end"
	HookMessageBefore LifecycleHook = "message_before"
	HookMessageAfter  LifecycleHook = "message_after"
	HookToolCall      LifecycleHook = "tool_call"
	HookToolResult    LifecycleHook = "tool_result"
	HookError         LifecycleHook = "error"
	HookConfigChange  LifecycleHook = "config_change"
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
	mu                 sync.RWMutex
	plugins            map[string]Plugin
	hooks              map[LifecycleHook][]string // hook -> list of plugin names
	config             *ManagerConfig
	mcpConnectRegistry *mcpconnect.Registry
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

// SetMCPConnectRegistry attaches the generated MCP Connect client registry to plugin summaries.
func (pm *PluginManager) SetMCPConnectRegistry(registry *mcpconnect.Registry) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.mcpConnectRegistry = registry
}

// Register adds a plugin to the manager and indexes its hooks.
func (pm *PluginManager) Register(p Plugin) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return pm.registerLocked(p)
}

// PluginManager.registerLocked implements the register locked operation for the PluginManager
// receiver.
func (pm *PluginManager) registerLocked(p Plugin) error {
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

// SetRegisteredPluginActive updates the in-memory active state for an already
// discovered plugin. This keeps live tool/MCP lookups in sync with settings
// changes made while the runtime is running.
func (pm *PluginManager) SetRegisteredPluginActive(id string, active bool) bool {
	if pm == nil {
		return false
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()
	p, ok := pm.plugins[id]
	if !ok {
		return false
	}
	rp, ok := p.(*RegisteredPlugin)
	if !ok {
		return false
	}
	rp.Active = active
	if active {
		if rp.State == "" || rp.State == PluginStateStopped || rp.State == PluginStateShuttingDown {
			rp.markState(PluginStateValidated, "")
		}
	} else {
		rp.markState(PluginStateStopped, "")
	}
	return true
}

// DiscoverConfigured loads plugins from install, bundled, and external roots.
func (pm *PluginManager) DiscoverConfigured() ([]*RegisteredPlugin, []PluginLoadFailure) {
	if pm == nil || pm.config == nil {
		return nil, nil
	}
	var plugins []*RegisteredPlugin
	var failures []PluginLoadFailure
	scan := func(dir string, kind PluginKind) {
		if strings.TrimSpace(dir) == "" {
			return
		}
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			return
		}
		discovered, failed := pm.discoverDirectory(dir, kind)
		plugins = append(plugins, discovered...)
		failures = append(failures, failed...)
	}
	scan(pm.config.InstallRoot, External)
	scan(pm.config.BundledRoot, Bundled)
	for _, dir := range pm.config.ExternalDirs {
		scan(dir, External)
	}
	return plugins, failures
}

// Summaries returns installed plugin summaries.
func (pm *PluginManager) Summaries() []PluginSummary {
	pm.mu.RLock()
	registry := pm.mcpConnectRegistry
	summaries := make([]PluginSummary, 0, len(pm.plugins))
	for _, p := range pm.plugins {
		if rp, ok := p.(*RegisteredPlugin); ok {
			summary := rp.Summary()
			summary.ToolCount = len(rp.Tools)
			summaries = append(summaries, summary)
		}
	}
	pm.mu.RUnlock()
	if registry != nil {
		entries, err := registry.List()
		if err == nil {
			for _, entry := range entries {
				summaries = append(summaries, PluginSummary{
					Metadata:    PluginMetadata{ID: entry.ID, Name: entry.DisplayName, Version: "mcp-connect", Description: "MCP client generated by MCP Connect", Kind: External},
					ID:          entry.ID,
					Name:        entry.DisplayName,
					Version:     "mcp-connect",
					Description: "MCP client generated by MCP Connect",
					Kind:        External,
					Enabled:     true,
					State:       PluginStateUnconfigured,
					LastError:   entry.LastError,
					ToolCount:   entry.DiscoveredToolCount,
					MCPClient: PluginMCPClientSummary{
						ClientKind:              "mcp-connect",
						Origin:                  string(entry.Origin),
						PluginID:                entry.PluginID,
						PluginName:              entry.PluginName,
						DeclaredName:            entry.DeclaredName,
						ModuleRoot:              entry.ModuleRoot,
						Active:                  entry.Active,
						SourceURL:               entry.SourceURL,
						Intent:                  string(entry.Intent),
						ServerKey:               entry.ServerKey,
						TransportSummary:        entry.TransportSummary,
						AuthStatus:              entry.AuthStatus,
						Status:                  string(entry.Status),
						LastTestResult:          entry.LastTestResult,
						DiscoveredToolCount:     entry.DiscoveredToolCount,
						DiscoveredResourceCount: entry.DiscoveredResourceCount,
					},
				})
			}
		}
	}
	return summaries
}

// EnabledTools returns all tools from enabled registered plugins.
func (pm *PluginManager) EnabledTools() []*PluginTool {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	var tools []*PluginTool
	for _, p := range pm.plugins {
		rp, ok := p.(*RegisteredPlugin)
		if !ok || !rp.Runnable() {
			continue
		}
		tools = append(tools, rp.Tools...)
	}
	return tools
}

type MCPDescriptorImport struct {
	PluginID     string
	PluginName   string
	DeclaredName string
	ModuleRoot   string
	SourceURL    string
	ServerConfig map[string]any
	AuthStatus   string
	Active       bool
}

// MCPDescriptorImports returns plugin.json MCP server descriptors for MCP Connect import.
// It preserves descriptor commands exactly as declared and includes inactive plugins so MCP
// Connect can own activation state and UI projection.
func (pm *PluginManager) MCPDescriptorImports() []MCPDescriptorImport {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	var pluginIDs []string
	byID := map[string]*RegisteredPlugin{}
	for _, p := range pm.plugins {
		rp, ok := p.(*RegisteredPlugin)
		if !ok || len(rp.McpServers) == 0 {
			continue
		}
		pluginIDs = append(pluginIDs, rp.Metadata.ID)
		byID[rp.Metadata.ID] = rp
	}
	sort.Strings(pluginIDs)

	var imports []MCPDescriptorImport
	for _, pluginID := range pluginIDs {
		rp := byID[pluginID]
		names := make([]string, 0, len(rp.McpServers))
		for name := range rp.McpServers {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			cfg := MCPServerConfigFromPluginSpec(PluginMcpRuntimeServerName(rp.Metadata.ID, name), rp.McpServers[name])
			resolvePluginEnvPlaceholders(&cfg, rp.Metadata.Root)
			imports = append(imports, MCPDescriptorImport{
				PluginID:     rp.Metadata.ID,
				PluginName:   rp.Metadata.Name,
				DeclaredName: name,
				ModuleRoot:   rp.Metadata.Root,
				SourceURL:    rp.Metadata.Source,
				ServerConfig: mcpServerConfigMap(cfg),
				AuthStatus:   pluginMCPAuthStatus(rp.McpServers[name]),
				Active:       rp.Runnable(),
			})
		}
	}
	return imports
}

// EnabledMCPServerConfigs returns model-facing MCP server declarations from
// enabled registered plugins only. Disabled plugins remain visible in UI
// summaries, but their MCP servers must not be started or exposed to the model.
// Deprecated: plugin MCP activation is moving to internal/mcpconnect; use
// MCPDescriptorImports plus mcpconnect runtime config generation instead.
func (pm *PluginManager) EnabledMCPServerConfigs() []mcp.ServerConfig {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	var pluginIDs []string
	byID := map[string]*RegisteredPlugin{}
	for _, p := range pm.plugins {
		rp, ok := p.(*RegisteredPlugin)
		if !ok || !rp.Runnable() || len(rp.McpServers) == 0 {
			continue
		}
		pluginIDs = append(pluginIDs, rp.Metadata.ID)
		byID[rp.Metadata.ID] = rp
	}
	sort.Strings(pluginIDs)

	var configs []mcp.ServerConfig
	for _, pluginID := range pluginIDs {
		rp := byID[pluginID]
		names := make([]string, 0, len(rp.McpServers))
		for name := range rp.McpServers {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			cfg := MCPServerConfigFromPluginSpec(PluginMcpRuntimeServerName(rp.Metadata.ID, name), rp.McpServers[name])
			pm.resolvePluginRelativeMCPServerConfigForKind(&cfg, rp.Metadata.Root, rp.Metadata.Kind)
			cfg.ProviderID = rp.Metadata.ID + ":" + name
			cfg.DisplayName = pluginProviderDisplayName(rp.Metadata.Name, name)
			configs = append(configs, cfg)
		}
	}
	return configs
}

// pluginProviderDisplayName implements the plugin provider display name operation.
func pluginProviderDisplayName(pluginName, declaredName string) string {
	pluginName = strings.TrimSpace(pluginName)
	declaredName = strings.TrimSpace(declaredName)
	if pluginName == "" {
		return declaredName
	}
	if declaredName == "" || strings.EqualFold(pluginName, declaredName) {
		return pluginName
	}
	return fmt.Sprintf("%s: %s", pluginName, declaredName)
}

// MCPServerConfigFromPluginSpec implements the mcp server config from plugin spec operation.
func MCPServerConfigFromPluginSpec(name string, spec PluginMcpServerSpec) mcp.ServerConfig {
	return mcp.ServerConfig{
		Name:          name,
		Transport:     strings.TrimSpace(spec.Transport),
		Command:       strings.TrimSpace(spec.Command),
		Args:          append([]string(nil), spec.Args...),
		Env:           mcpStringValuesFromSecretSpecs(spec.Env),
		StdioFraming:  strings.TrimSpace(spec.StdioFraming),
		URL:           strings.TrimSpace(spec.URL),
		Headers:       mcpStringValuesFromSecretSpecs(spec.Headers),
		HeadersHelper: strings.TrimSpace(spec.HeadersHelper),
		OAuth:         spec.OAuth,
	}
}

func mcpServerConfigMap(cfg mcp.ServerConfig) map[string]any {
	out := map[string]any{}
	if strings.TrimSpace(cfg.Transport) != "" {
		out["type"] = strings.TrimSpace(cfg.Transport)
	}
	if strings.TrimSpace(cfg.Command) != "" {
		out["command"] = strings.TrimSpace(cfg.Command)
	}
	if len(cfg.Args) > 0 {
		out["args"] = append([]string(nil), cfg.Args...)
	}
	if len(cfg.Env) > 0 {
		out["env"] = copyStringMap(cfg.Env)
	}
	if strings.TrimSpace(cfg.StdioFraming) != "" {
		out["stdio_framing"] = strings.TrimSpace(cfg.StdioFraming)
	}
	if strings.TrimSpace(cfg.URL) != "" {
		out["url"] = strings.TrimSpace(cfg.URL)
	}
	if len(cfg.Headers) > 0 {
		out["headers"] = copyStringMap(cfg.Headers)
	}
	if strings.TrimSpace(cfg.HeadersHelper) != "" {
		out["headersHelper"] = strings.TrimSpace(cfg.HeadersHelper)
	}
	if cfg.OAuth != nil {
		out["oauth"] = cfg.OAuth
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func copyStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func pluginMCPAuthStatus(spec PluginMcpServerSpec) string {
	var required []string
	for key, env := range spec.Env {
		if env.Required && env.Secret {
			required = append(required, key)
		}
	}
	for key, header := range spec.Headers {
		if header.Required && header.Secret {
			required = append(required, key)
		}
	}
	sort.Strings(required)
	if len(required) == 0 {
		return "no credentials required"
	}
	return "requires credentials: " + strings.Join(required, ", ")
}

func resolvePluginEnvPlaceholders(cfg *mcp.ServerConfig, pluginRoot string) {
	if cfg == nil || len(cfg.Env) == 0 || strings.TrimSpace(pluginRoot) == "" {
		return
	}
	for key, value := range cfg.Env {
		cfg.Env[key] = resolvePluginEnvValue(pluginRoot, value)
	}
}

func resolvePluginEnvValue(pluginRoot, value string) string {
	pluginRoot = strings.TrimSpace(pluginRoot)
	if pluginRoot == "" || !strings.Contains(value, "${PLUGIN_DIR}") {
		return value
	}
	return strings.ReplaceAll(value, "${PLUGIN_DIR}", pluginRoot)
}

// resolvePluginRelativeMCPServerConfig implements the resolve plugin relative mcp server
// config operation.
func (pm *PluginManager) resolvePluginRelativeMCPServerConfig(cfg *mcp.ServerConfig, pluginRoot string) {
	pm.resolvePluginRelativeMCPServerConfigForKind(cfg, pluginRoot, External)
}

func (pm *PluginManager) resolvePluginRelativeMCPServerConfigForKind(cfg *mcp.ServerConfig, pluginRoot string, kind PluginKind) {
	if cfg == nil || strings.TrimSpace(pluginRoot) == "" {
		return
	}
	cfg.Command = resolvePluginRelativePathEntryWithBinRoot(pluginRoot, cfg.Command, pm.pluginBinRootForKind(kind))
	cfg.HeadersHelper = resolvePluginRelativeShellCommand(pluginRoot, cfg.HeadersHelper)
}

// resolvePluginRelativePathEntry implements the resolve plugin relative path entry operation.
func resolvePluginRelativePathEntry(pluginRoot, entry string) string {
	return resolvePluginRelativePathEntryWithBinRoot(pluginRoot, entry, "")
}

func resolvePluginRelativePathEntryWithBinRoot(pluginRoot, entry, binRoot string) string {
	entry = ExpandPluginCommandPlaceholders(strings.TrimSpace(entry))
	if entry == "" || isLiteralPluginCommand(entry) {
		return entry
	}
	if filepath.IsAbs(entry) {
		return entry
	}
	if pluginBinRel, ok := pluginBinManagedRelativePath(entry); ok {
		if strings.TrimSpace(binRoot) != "" {
			managedPath := filepath.Join(binRoot, pluginBinRel)
			if _, err := os.Stat(managedPath); err == nil {
				return managedPath
			}
			sourceRel, _ := pluginBinSourceRelativePath(entry)
			return resolvePluginSourceBinPath(pluginRoot, sourceRel)
		}
	}
	return filepath.Join(pluginRoot, entry)
}

func resolvePluginSourceBinPath(pluginRoot, sourceRel string) string {
	sourcePath := filepath.Join(pluginRoot, "bin", sourceRel)
	if _, err := os.Stat(sourcePath); err == nil {
		return sourcePath
	}
	for _, candidateRel := range compatiblePluginSourceBinRelativePaths(sourceRel) {
		candidate := filepath.Join(pluginRoot, "bin", candidateRel)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return sourcePath
}

func compatiblePluginSourceBinRelativePaths(sourceRel string) []string {
	platform := PluginCommandPlatform()
	slashRel := filepath.ToSlash(sourceRel)
	prefix := platform + "/"
	if !strings.HasPrefix(slashRel, prefix) {
		return nil
	}
	name := strings.TrimPrefix(slashRel, prefix)
	legacyNames := map[string]string{
		"AutoByTaste-tool":                 "superpower-tool",
		"tastecode-AutoByTaste-skills-mcp": "tastecode-superpower-skills-mcp",
	}
	legacyName, ok := legacyNames[name]
	if !ok {
		return nil
	}
	return []string{filepath.FromSlash(prefix + legacyName)}
}

// resolvePluginRelativeShellCommand implements the resolve plugin relative shell command operation.
func resolvePluginRelativeShellCommand(pluginRoot, command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return command
	}
	resolved := resolvePluginRelativePathEntry(pluginRoot, fields[0])
	if resolved == fields[0] {
		return command
	}
	fields[0] = shellQuote(resolved)
	return strings.Join(fields, " ")
}

// shellQuote implements the shell quote operation.
func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	if !strings.ContainsAny(value, " \t\n'\"\\$`!&|;()<>*?[]{}") {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

// mcpStringValuesFromSecretSpecs implements the mcp string values from secret specs operation.
func mcpStringValuesFromSecretSpecs(values map[string]PluginMcpSecretSpec) map[string]string {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]string, len(values))
	for key, spec := range values {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if spec.Secret {
			out[key] = "${" + key + "}"
			continue
		}
		out[key] = spec.Value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// AggregatedHooks returns hooks from enabled registered plugins.
func (pm *PluginManager) AggregatedHooks() PluginHooks {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	var hooks PluginHooks
	for _, p := range pm.plugins {
		rp, ok := p.(*RegisteredPlugin)
		if !ok || !rp.Runnable() {
			continue
		}
		hooks.PreToolUse = append(hooks.PreToolUse, rp.Hooks.PreToolUse...)
		hooks.PostToolUse = append(hooks.PostToolUse, rp.Hooks.PostToolUse...)
		hooks.PostToolUseFailure = append(hooks.PostToolUseFailure, rp.Hooks.PostToolUseFailure...)
	}
	return hooks
}

// Enable marks a discovered plugin active by id or display name.
func (pm *PluginManager) Enable(target string) (*RegisteredPlugin, error) {
	return pm.setEnabled(target, true)
}

// Disable marks a discovered plugin inactive by id or display name.
func (pm *PluginManager) Disable(target string) (*RegisteredPlugin, error) {
	return pm.setEnabled(target, false)
}

// InstallFromPath installs a local plugin directory into the configured install
// root and registers it with the manager.
func (pm *PluginManager) InstallFromPath(source string) (*RegisteredPlugin, error) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return pm.installFromPathLocked(source, false)
}

// PluginManager.installFromPathLocked implements the install from path locked operation for
// the PluginManager receiver.
func (pm *PluginManager) installFromPathLocked(source string, replace bool) (*RegisteredPlugin, error) {
	if pm.config == nil {
		return nil, fmt.Errorf("plugin manager config is required")
	}
	source = strings.TrimSpace(source)
	if source == "" {
		return nil, fmt.Errorf("plugin path is required")
	}
	sourceAbs, err := filepath.Abs(source)
	if err != nil {
		return nil, fmt.Errorf("resolve plugin path: %w", err)
	}
	info, err := os.Stat(sourceAbs)
	if err != nil {
		return nil, fmt.Errorf("stat plugin path: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("plugin path must be a directory: %s", sourceAbs)
	}
	manifest, err := readPluginManifest(sourceAbs)
	if err != nil {
		return nil, err
	}
	if manifest.Name == "" {
		return nil, fmt.Errorf("plugin name is required")
	}
	id := fmt.Sprintf("%s@%s", manifest.Name, External)
	if _, exists := pm.plugins[id]; exists {
		return nil, fmt.Errorf("plugin already installed or registered: %s", id)
	}

	installRoot := pm.config.InstallRoot
	if strings.TrimSpace(installRoot) == "" {
		installRoot = filepath.Join(pm.config.ConfigHome, "plugins", "installed")
	}
	target := filepath.Join(installRoot, safePluginDirName(manifest.Name))
	if _, err := os.Stat(target); err == nil {
		if !replace {
			return nil, fmt.Errorf("plugin install target already exists: %s", target)
		}
		if err := os.RemoveAll(target); err != nil {
			return nil, fmt.Errorf("replace plugin install target: %w", err)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("stat plugin install target: %w", err)
	}
	if err := copyPluginDirectory(sourceAbs, target); err != nil {
		return nil, err
	}
	if err := pm.copyPluginBinariesToManagedRoot(manifest, sourceAbs); err != nil {
		_ = os.RemoveAll(target)
		return nil, err
	}

	plugin, failure := pm.loadPluginDirectoryLocked(target, External)
	if failure != nil {
		_ = os.RemoveAll(target)
		return nil, failure.Err
	}
	if plugin == nil {
		_ = os.RemoveAll(target)
		return nil, fmt.Errorf("installed plugin could not be loaded")
	}
	return plugin, nil
}

// UpdateFromRegistry refreshes a plugin from the configured registry metadata.
// The first production registry shape supports local path entries:
// {"plugins":[{"id":"demo@external","path":"../plugins/demo"}]}.
func (pm *PluginManager) UpdateFromRegistry(target string) (*RegisteredPlugin, error) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if pm.config == nil {
		return nil, fmt.Errorf("plugin manager config is required")
	}
	if strings.TrimSpace(pm.config.RegistryPath) == "" {
		return nil, fmt.Errorf("plugin registryPath is not configured")
	}
	entries, err := readPluginRegistry(pm.config.RegistryPath)
	if err != nil {
		return nil, err
	}
	entry, ok := findPluginRegistryEntry(entries, target)
	if !ok {
		return nil, fmt.Errorf("plugin %s not found in registry", target)
	}
	source := strings.TrimSpace(entry.Path)
	if source == "" {
		source = strings.TrimSpace(entry.Source)
	}
	if source == "" {
		return nil, fmt.Errorf("registry entry %s does not include a local path", entry.DisplayName())
	}
	if !filepath.IsAbs(source) {
		source = filepath.Join(filepath.Dir(pm.config.RegistryPath), source)
	}
	manifest, err := readPluginManifest(source)
	if err != nil {
		return nil, err
	}
	pluginID := fmt.Sprintf("%s@%s", manifest.Name, External)

	enabled := false
	if current, err := pm.findRegisteredPluginLocked(pluginID); err == nil {
		installRoot := pm.config.InstallRoot
		if strings.TrimSpace(installRoot) == "" {
			installRoot = filepath.Join(pm.config.ConfigHome, "plugins", "installed")
		}
		if !pathWithin(installRoot, current.Metadata.Root) {
			return nil, fmt.Errorf("plugin %s is not installed under %s", current.Metadata.ID, installRoot)
		}
		enabled = current.Active
		if err := pm.removeInstalledPluginLocked(current); err != nil {
			return nil, err
		}
	} else if pm.config.EnabledPlugins != nil {
		if value, ok := pm.config.EnabledPlugins[pluginID]; ok {
			enabled = value
		}
	}
	if pm.config.EnabledPlugins == nil {
		pm.config.EnabledPlugins = make(map[string]bool)
	}
	pm.config.EnabledPlugins[pluginID] = enabled

	plugin, err := pm.installFromPathLocked(source, true)
	if err != nil {
		return nil, err
	}
	plugin.Active = enabled
	pm.config.EnabledPlugins[plugin.Metadata.ID] = enabled
	return plugin, nil
}

// Uninstall removes an installed plugin from the install root. External plugin
// directories outside the install root must be removed by editing settings.
func (pm *PluginManager) Uninstall(target string) (*RegisteredPlugin, error) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	rp, err := pm.findRegisteredPluginLocked(target)
	if err != nil {
		return nil, err
	}
	if pm.config == nil {
		return nil, fmt.Errorf("plugin manager config is required")
	}
	installRoot := pm.config.InstallRoot
	if strings.TrimSpace(installRoot) == "" {
		installRoot = filepath.Join(pm.config.ConfigHome, "plugins", "installed")
	}
	if !pathWithin(installRoot, rp.Metadata.Root) {
		return nil, fmt.Errorf("plugin %s is not installed under %s", rp.Metadata.ID, installRoot)
	}
	if err := pm.removeInstalledPluginLocked(rp); err != nil {
		return nil, err
	}
	if pm.config.EnabledPlugins != nil {
		delete(pm.config.EnabledPlugins, rp.Metadata.ID)
	}
	return rp, nil
}

// PluginManager.removeInstalledPluginLocked implements the remove installed plugin locked
// operation for the PluginManager receiver.
func (pm *PluginManager) removeInstalledPluginLocked(rp *RegisteredPlugin) error {
	if err := rp.Cleanup(); err != nil {
		return err
	}
	delete(pm.plugins, rp.Metadata.ID)
	for hook, plugins := range pm.hooks {
		pm.hooks[hook] = removeString(plugins, rp.Metadata.ID)
	}
	if err := os.RemoveAll(rp.Metadata.Root); err != nil {
		return fmt.Errorf("remove plugin directory: %w", err)
	}
	if err := pm.removeManagedPluginBinaries(rp); err != nil {
		return err
	}
	return nil
}

// PluginManager.setEnabled implements the set enabled operation for the PluginManager receiver.
func (pm *PluginManager) setEnabled(target string, enabled bool) (*RegisteredPlugin, error) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	rp, err := pm.findRegisteredPluginLocked(target)
	if err != nil {
		return nil, err
	}
	rp.Active = enabled
	if enabled {
		rp.markState(PluginStateValidated, "")
	} else {
		rp.markState(PluginStateStopped, "")
	}
	if pm.config != nil {
		if pm.config.EnabledPlugins == nil {
			pm.config.EnabledPlugins = make(map[string]bool)
		}
		pm.config.EnabledPlugins[rp.Metadata.ID] = enabled
	}
	return rp, nil
}

// PluginManager.findRegisteredPluginLocked implements the find registered plugin locked
// operation for the PluginManager receiver.
func (pm *PluginManager) findRegisteredPluginLocked(target string) (*RegisteredPlugin, error) {
	target = strings.TrimSpace(target)
	for id, p := range pm.plugins {
		rp, ok := p.(*RegisteredPlugin)
		if !ok {
			continue
		}
		if id == target || rp.Metadata.ID == target || rp.Metadata.Name == target {
			return rp, nil
		}
	}
	return nil, fmt.Errorf("plugin not found: %s", target)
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
	pm.mu.Lock()
	defer pm.mu.Unlock()

	var firstErr error
	for _, p := range pm.plugins {
		if err := p.Cleanup(); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("plugin %s cleanup: %w", p.Name(), err)
		}
	}

	return firstErr
}

// Initialize runs init lifecycle commands for active registered plugins and
// records per-plugin health. Failed plugins remain registered but no longer
// expose tools/hooks until re-enabled or rediscovered.
func (pm *PluginManager) Initialize() error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	var firstErr error
	for _, p := range pm.plugins {
		rp, ok := p.(*RegisteredPlugin)
		if !ok {
			continue
		}
		if err := rp.Initialize(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Health returns runtime lifecycle summaries for all registered plugins.
func (pm *PluginManager) Health() []PluginSummary {
	return pm.Summaries()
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

// LogPlugin.Name implements the name operation for the LogPlugin receiver.
func (p *LogPlugin) Name() string { return p.name }

// LogPlugin.Description implements the description operation for the LogPlugin receiver.
func (p *LogPlugin) Description() string { return "Logs all lifecycle events" }

// LogPlugin.Version implements the version operation for the LogPlugin receiver.
func (p *LogPlugin) Version() string { return "1.0.0" }

// LogPlugin.Enabled implements the enabled operation for the LogPlugin receiver.
func (p *LogPlugin) Enabled() bool { return p.enabled }

// LogPlugin.OnHook implements the on hook operation for the LogPlugin receiver.
func (p *LogPlugin) OnHook(hook LifecycleHook, data map[string]interface{}) error {
	msg := fmt.Sprintf("[hook:%s] %v", hook, data)
	p.logger.Log(msg)
	return nil
}

// LogPlugin.Cleanup implements the cleanup operation for the LogPlugin receiver.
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

// MetricsPlugin.Name implements the name operation for the MetricsPlugin receiver.
func (p *MetricsPlugin) Name() string { return p.name }

// MetricsPlugin.Description implements the description operation for the MetricsPlugin receiver.
func (p *MetricsPlugin) Description() string { return "Collects plugin activity metrics" }

// MetricsPlugin.Version implements the version operation for the MetricsPlugin receiver.
func (p *MetricsPlugin) Version() string { return "1.0.0" }

// MetricsPlugin.Enabled implements the enabled operation for the MetricsPlugin receiver.
func (p *MetricsPlugin) Enabled() bool { return p.enabled }

// MetricsPlugin.OnHook implements the on hook operation for the MetricsPlugin receiver.
func (p *MetricsPlugin) OnHook(hook LifecycleHook, data map[string]interface{}) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.hookCounts[hook]++
	if name, ok := data["plugin_name"].(string); ok {
		p.callCount[name]++
	}
	return nil
}

// MetricsPlugin.Cleanup implements the cleanup operation for the MetricsPlugin receiver.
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

// isTestError implements the is test error operation.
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
	return resolveEntryWithBinRoot(root, entry, "")
}

func resolveEntryWithBinRoot(root, entry, binRoot string) string {
	entry = ExpandPluginCommandPlaceholders(strings.TrimSpace(entry))
	if filepath.IsAbs(entry) {
		return entry
	}
	if pluginBinRel, ok := pluginBinManagedRelativePath(entry); ok {
		if strings.TrimSpace(binRoot) != "" {
			managedPath := filepath.Join(binRoot, pluginBinRel)
			if _, err := os.Stat(managedPath); err == nil {
				return managedPath
			}
			sourceRel, _ := pluginBinSourceRelativePath(entry)
			return resolvePluginSourceBinPath(root, sourceRel)
		}
		sourceRel, _ := pluginBinSourceRelativePath(entry)
		return resolvePluginSourceBinPath(root, sourceRel)
	}
	if strings.HasPrefix(entry, "./") {
		return entry
	}
	return filepath.Join(root, entry)
}

// readPluginManifest implements the read plugin manifest operation.
func readPluginManifest(dir string) (PluginManifest, error) {
	result := ValidateBundle(dir)
	if err := result.Error(); err != nil {
		return PluginManifest{}, err
	}
	return result.Manifest, nil
}

// readPluginManifestForKind reads and validates a plugin manifest for discovery.
// External plugins use the strict bundle contract. Bundled plugins are loaded
// from the source tree during development, where generated command binaries may
// not exist yet; those missing-command diagnostics are non-fatal for discovery
// so built-in plugin metadata remains visible while local installs stay strict.
func readPluginManifestForKind(dir string, kind PluginKind) (PluginManifest, error) {
	result := ValidateBundle(dir)
	if kind == Bundled {
		filtered := result.Diagnostics[:0]
		for _, diagnostic := range result.Diagnostics {
			if diagnostic.Severity == DiagnosticError && bundledDiscoveryAllowsDiagnostic(diagnostic.Code) {
				diagnostic.Severity = DiagnosticWarning
			}
			filtered = append(filtered, diagnostic)
		}
		result.Diagnostics = filtered
	}
	if err := result.Error(); err != nil {
		return PluginManifest{}, err
	}
	return result.Manifest, nil
}

// bundledDiscoveryAllowsDiagnostic returns true for diagnostics that should not
// hide first-party source-tree plugin metadata in development. Local external
// installs still use readPluginManifest and fail on these same diagnostics.
func bundledDiscoveryAllowsDiagnostic(code string) bool {
	switch code {
	case "command_missing", "ui_tool_unknown", "manifest_name_invalid":
		return true
	default:
		return false
	}
}

// validatePluginManifest implements the validate plugin manifest operation.
func validatePluginManifest(root string, manifest PluginManifest) error {
	seenPermissions := make(map[string]struct{}, len(manifest.Permissions))
	for _, permission := range manifest.Permissions {
		permission = strings.TrimSpace(permission)
		if permission == "" {
			return fmt.Errorf("plugin manifest permission must not be empty")
		}
		if _, seen := seenPermissions[permission]; seen {
			return fmt.Errorf("plugin manifest permission `%s` is duplicated", permission)
		}
		seenPermissions[permission] = struct{}{}
		switch permission {
		case "read", "write", "execute":
		default:
			return fmt.Errorf("plugin manifest permission `%s` must be one of read, write, or execute", permission)
		}
	}
	for _, entry := range manifest.Hooks.PreToolUse {
		if err := validatePluginCommandEntry(root, entry, "hook"); err != nil {
			return err
		}
	}
	for _, entry := range manifest.Hooks.PostToolUse {
		if err := validatePluginCommandEntry(root, entry, "hook"); err != nil {
			return err
		}
	}
	for _, entry := range manifest.Hooks.PostToolUseFailure {
		if err := validatePluginCommandEntry(root, entry, "hook"); err != nil {
			return err
		}
	}
	for _, entry := range manifest.Lifecycle.Init {
		if err := validatePluginCommandEntry(root, entry, "lifecycle command"); err != nil {
			return err
		}
	}
	for _, entry := range manifest.Lifecycle.Shutdown {
		if err := validatePluginCommandEntry(root, entry, "lifecycle command"); err != nil {
			return err
		}
	}
	for _, tool := range manifest.Tools {
		switch tool.RequiredPermission {
		case ReadOnly, WorkspaceWrite, DangerFullAccess:
		default:
			return fmt.Errorf("plugin tool `%s` requiredPermission `%s` must be read-only, workspace-write, or danger-full-access", tool.Name, tool.RequiredPermission)
		}
		if err := validatePluginCommandEntry(root, tool.Command, "tool"); err != nil {
			return err
		}
	}
	if err := ValidatePluginMcpServers(manifest.Name, manifest.McpServers); err != nil {
		return err
	}
	return nil
}

// validatePluginCommandEntry implements the validate plugin command entry operation.
func validatePluginCommandEntry(root, entry, kind string) error {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		return fmt.Errorf("%s command must not be empty", kind)
	}
	if isLiteralPluginCommand(entry) {
		return nil
	}
	path := entry
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s path `%s` does not exist", kind, path)
		}
		return fmt.Errorf("stat %s path `%s`: %w", kind, path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("%s path `%s` must point to a file", kind, path)
	}
	return nil
}

// isLiteralPluginCommand implements the is literal plugin command operation.
func isLiteralPluginCommand(entry string) bool {
	return !strings.HasPrefix(entry, "./") && !strings.HasPrefix(entry, "../") && !filepath.IsAbs(entry)
}

// safePluginDirName implements the safe plugin dir name operation.
func safePluginDirName(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	cleaned := strings.Trim(b.String(), ".-")
	if cleaned == "" {
		return "plugin"
	}
	return cleaned
}

func (pm *PluginManager) pluginBinRoot() string {
	if pm == nil || pm.config == nil {
		return ""
	}
	if strings.TrimSpace(pm.config.BinRoot) != "" {
		return pm.config.BinRoot
	}
	if strings.TrimSpace(pm.config.ConfigHome) != "" {
		return filepath.Join(pm.config.ConfigHome, "bin")
	}
	return ""
}

func (pm *PluginManager) pluginBinRootForKind(kind PluginKind) string {
	return pm.pluginBinRoot()
}

func pluginBinRelativePath(entry string) (string, bool) {
	return pluginBinSourceRelativePath(entry)
}

func pluginBinSourceRelativePath(entry string) (string, bool) {
	entry = filepath.ToSlash(ExpandPluginCommandPlaceholders(strings.TrimSpace(entry)))
	for strings.HasPrefix(entry, "./") {
		entry = strings.TrimPrefix(entry, "./")
	}
	if entry == "bin" || strings.HasPrefix(entry, "../") || filepath.IsAbs(entry) {
		return "", false
	}
	if !strings.HasPrefix(entry, "bin/") {
		return "", false
	}
	rel := strings.TrimPrefix(entry, "bin/")
	if rel == "" || strings.HasPrefix(rel, "../") || strings.Contains(rel, "/../") {
		return "", false
	}
	return filepath.FromSlash(rel), true
}

func pluginBinManagedRelativePath(entry string) (string, bool) {
	rel, ok := pluginBinSourceRelativePath(entry)
	if !ok {
		return "", false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) == 2 && parts[0] == PluginCommandPlatform() {
		return filepath.FromSlash(parts[1]), true
	}
	return rel, true
}

func (pm *PluginManager) copyPluginBinariesToManagedRoot(manifest PluginManifest, sourceRoot string) error {
	binRoot := pm.pluginBinRoot()
	if strings.TrimSpace(binRoot) == "" {
		return nil
	}
	seen := map[string]struct{}{}
	add := func(command string) error {
		sourceRel, ok := pluginBinSourceRelativePath(command)
		if !ok {
			return nil
		}
		managedRel, _ := pluginBinManagedRelativePath(command)
		if _, ok := seen[managedRel]; ok {
			return nil
		}
		seen[managedRel] = struct{}{}
		source := filepath.Join(sourceRoot, "bin", sourceRel)
		info, err := os.Stat(source)
		if err != nil {
			return fmt.Errorf("stat plugin binary %s: %w", source, err)
		}
		if info.IsDir() || !info.Mode().IsRegular() {
			return fmt.Errorf("plugin binary must be a regular file: %s", source)
		}
		target := filepath.Join(binRoot, managedRel)
		if err := os.RemoveAll(target); err != nil {
			return fmt.Errorf("replace managed plugin binary: %w", err)
		}
		if err := copyRegularFile(source, target, info.Mode().Perm()); err != nil {
			return fmt.Errorf("copy plugin binary to %s: %w", target, err)
		}
		return nil
	}
	for _, tool := range manifest.Tools {
		if err := add(tool.Command); err != nil {
			return err
		}
	}
	for _, server := range manifest.McpServers {
		if err := add(server.Command); err != nil {
			return err
		}
	}
	return nil
}

func (pm *PluginManager) removeManagedPluginBinaries(rp *RegisteredPlugin) error {
	binRoot := pm.pluginBinRoot()
	if strings.TrimSpace(binRoot) == "" || rp == nil {
		return nil
	}
	seen := map[string]struct{}{}
	remove := func(command string) error {
		rel, ok := managedPluginBinaryRelativePath(binRoot, command)
		if !ok {
			return nil
		}
		if _, ok := seen[rel]; ok {
			return nil
		}
		seen[rel] = struct{}{}
		if err := os.Remove(filepath.Join(binRoot, rel)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove managed plugin binary: %w", err)
		}
		return nil
	}
	for _, tool := range rp.Tools {
		if err := remove(tool.Command); err != nil {
			return err
		}
	}
	for _, server := range rp.McpServers {
		command := resolveEntryWithBinRoot(rp.Metadata.Root, server.Command, binRoot)
		if err := remove(command); err != nil {
			return err
		}
	}
	return nil
}

func managedPluginBinaryRelativePath(binRoot, command string) (string, bool) {
	if strings.TrimSpace(binRoot) == "" || strings.TrimSpace(command) == "" {
		return "", false
	}
	rootAbs, err := filepath.Abs(binRoot)
	if err != nil {
		return "", false
	}
	commandAbs, err := filepath.Abs(command)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(rootAbs, commandAbs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", false
	}
	return rel, true
}

// copyPluginDirectory implements the copy plugin directory operation.
func copyPluginDirectory(source, target string) error {
	sourceInfo, err := os.Lstat(source)
	if err != nil {
		return fmt.Errorf("stat plugin source: %w", err)
	}
	if !sourceInfo.IsDir() || sourceInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("plugin source must be a real directory: %s", source)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return fmt.Errorf("create plugin install root: %w", err)
	}
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("plugin install does not copy symlinks: %s", path)
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(dest, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return copyRegularFile(path, dest, info.Mode().Perm())
	})
}

// copyRegularFile implements the copy regular file operation.
func copyRegularFile(source, target string, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// pathWithin implements the path within operation.
func pathWithin(root, child string) bool {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	childAbs, err := filepath.Abs(child)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, childAbs)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)))
}

// removeString implements the remove string operation.
func removeString(values []string, target string) []string {
	filtered := values[:0]
	for _, value := range values {
		if value != target {
			filtered = append(filtered, value)
		}
	}
	return filtered
}

// PluginManagerConfig holds configuration for the plugin manager.
type ManagerConfig struct {
	ConfigHome     string
	EnabledPlugins map[string]bool
	ExternalDirs   []string
	InstallRoot    string
	BundledRoot    string
	BinRoot        string
	RegistryPath   string
}

type PluginRegistryEntry struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	Version     string `json:"version,omitempty"`
	Description string `json:"description,omitempty"`
	Path        string `json:"path,omitempty"`
	Source      string `json:"source,omitempty"`
}

// PluginRegistryEntry.DisplayName implements the display name operation for the
// PluginRegistryEntry receiver.
func (e PluginRegistryEntry) DisplayName() string {
	if strings.TrimSpace(e.ID) != "" {
		return e.ID
	}
	return e.Name
}

type pluginRegistryFile struct {
	Plugins []PluginRegistryEntry `json:"plugins"`
}

// NewManagerConfig constructs and returns manager config.
func NewManagerConfig(configHome string) *ManagerConfig {
	return &ManagerConfig{
		ConfigHome:     configHome,
		EnabledPlugins: make(map[string]bool),
		InstallRoot:    filepath.Join(configHome, "plugins", "installed"),
		BundledRoot:    "",
		BinRoot:        filepath.Join(configHome, "bin"),
	}
}

// readPluginRegistry implements the read plugin registry operation.
func readPluginRegistry(path string) ([]PluginRegistryEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read plugin registry: %w", err)
	}
	var file pluginRegistryFile
	if err := json.Unmarshal(data, &file); err == nil && len(file.Plugins) > 0 {
		return file.Plugins, nil
	}
	var byName map[string]PluginRegistryEntry
	if err := json.Unmarshal(data, &byName); err != nil {
		return nil, fmt.Errorf("parse plugin registry: %w", err)
	}
	entries := make([]PluginRegistryEntry, 0, len(byName))
	for name, entry := range byName {
		if entry.Name == "" && entry.ID == "" {
			entry.Name = name
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// findPluginRegistryEntry implements the find plugin registry entry operation.
func findPluginRegistryEntry(entries []PluginRegistryEntry, target string) (PluginRegistryEntry, bool) {
	target = strings.TrimSpace(target)
	for _, entry := range entries {
		if entry.ID == target || entry.Name == target {
			return entry, true
		}
		if entry.ID != "" {
			name, _, _ := strings.Cut(entry.ID, "@")
			if name == target {
				return entry, true
			}
		}
		if entry.ID == "" && entry.Name != "" && fmt.Sprintf("%s@%s", entry.Name, External) == target {
			return entry, true
		}
	}
	return PluginRegistryEntry{}, false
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
		if findManifestPath(subdir) == "" {
			continue
		}
		plugin, failed := pm.loadPluginDirectoryLocked(subdir, kind)
		if failed != nil {
			failures = append(failures, *failed)
			continue
		}
		plugins = append(plugins, plugin)
	}

	return plugins, failures
}

// PluginManager.loadPluginDirectoryLocked implements the load plugin directory locked
// operation for the PluginManager receiver.
func (pm *PluginManager) loadPluginDirectoryLocked(dir string, kind PluginKind) (*RegisteredPlugin, *PluginLoadFailure) {
	manifestPath := findManifestPath(dir)
	if manifestPath == "" {
		return nil, &PluginLoadFailure{
			PluginRoot: dir,
			Kind:       kind,
			Source:     dir,
			Err:        fmt.Errorf("plugin manifest not found"),
		}
	}
	manifest, err := readPluginManifestForKind(dir, kind)
	if err != nil {
		return nil, &PluginLoadFailure{
			PluginRoot: dir,
			Kind:       kind,
			Source:     manifestPath,
			Err:        err,
		}
	}
	if manifest.Name == "" {
		return nil, &PluginLoadFailure{
			PluginRoot: dir,
			Kind:       kind,
			Source:     manifestPath,
			Err:        fmt.Errorf("plugin name is required"),
		}
	}

	id := fmt.Sprintf("%s@%s", manifest.Name, kind)
	if _, exists := pm.plugins[id]; exists {
		return nil, &PluginLoadFailure{
			PluginRoot: dir,
			Kind:       kind,
			Source:     manifestPath,
			Err:        fmt.Errorf("plugin already registered: %s", id),
		}
	}

	enabled := kind != External && manifest.DefaultEnabled
	if pm.config != nil {
		if val, ok := pm.config.EnabledPlugins[id]; ok {
			enabled = val
		} else if val, ok := pm.config.EnabledPlugins[manifest.Name]; ok {
			enabled = val
		}
	}

	displayName := strings.TrimSpace(manifest.DisplayName)
	if displayName == "" {
		displayName = manifest.Name
	}

	tools := make([]*PluginTool, 0, len(manifest.Tools))
	binRoot := pm.pluginBinRootForKind(kind)
	for _, tm := range manifest.Tools {
		cmd := resolveEntryWithBinRoot(dir, tm.Command, binRoot)
		tools = append(tools, &PluginTool{
			PluginID:    id,
			PluginName:  manifest.Name,
			Name:        tm.Name,
			Description: tm.Description,
			InputSchema: tm.InputSchema,
			Command:     cmd,
			Args:        tm.Args,
			Permission:  tm.RequiredPermission,
			Root:        dir,
			BinRoot:     binRoot,
		})
	}

	p := &RegisteredPlugin{
		Metadata: PluginMetadata{
			ID:             id,
			Name:           displayName,
			Version:        manifest.Version,
			Description:    manifest.Description,
			Kind:           kind,
			DefaultEnabled: manifest.DefaultEnabled,
			Root:           dir,
		},
		Hooks:      manifest.Hooks,
		Lifecycle:  manifest.Lifecycle,
		Tools:      tools,
		UI:         manifest.UI,
		McpServers: manifest.McpServers,
		Active:     enabled,
		State:      PluginStateValidated,
	}

	if err := pm.registerLocked(p); err != nil {
		return nil, &PluginLoadFailure{
			PluginRoot: dir,
			Kind:       kind,
			Source:     manifestPath,
			Err:        err,
		}
	}
	return p, nil
}
