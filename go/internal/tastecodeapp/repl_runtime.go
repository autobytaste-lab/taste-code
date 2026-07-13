// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/lsp"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	"github.com/autobytaste-lab/tastecode-go/internal/mcpconnect"
	mcpproviderpkg "github.com/autobytaste-lab/tastecode-go/internal/mcpprovider"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/webui"
)

// toolErrorDiagnosticsRuntimeOption implements the tool error diagnostics runtime option operation.
func toolErrorDiagnosticsRuntimeOption(cwd string, sess *session.Session, monitor *logger.Logger) runtimepkg.Option {
	workspaceRoot := strings.TrimSpace(cwd)
	if sess != nil && strings.TrimSpace(sess.WorkspaceRoot()) != "" {
		workspaceRoot = sess.WorkspaceRoot()
	}
	if monitor == nil {
		monitor = logger.Default()
	}
	sessionID := ""
	if sess != nil {
		sessionID = sess.SessionID
	}
	return runtimepkg.WithToolErrorDiagnostics(runtimepkg.NewToolErrorDiagnosticsRecorder(runtimepkg.ToolErrorDiagnosticsOptions{
		WorkspaceRoot: workspaceRoot,
		SessionID:     sessionID,
		Logger:        monitor,
		Notify: func(notification runtimepkg.ToolErrorDiagnosticNotification) error {
			message := strings.TrimSpace(notification.Message)
			if message == "" {
				message = "TasteCode diagnostics noticed repeated tool errors. Run systematic debugging."
			}
			fmt.Fprintf(os.Stderr, "\n⚠️  %s\n", message)
			if err := notifyMacOS("TasteCode Diagnostics", "3 repeated tool errors", message); err != nil && monitor != nil {
				monitor.Error("tool.diagnostics_macos_notification_failed", err, "session_id", notification.SessionID)
			}
			return nil
		},
	}))
}

// replRuntimeOptions implements the repl runtime options operation.
func replRuntimeOptions(
	cwd string,
	agentDefaults runtimepkg.AgentDefaultRoute,
	mode config.PermissionMode,
	allowedTools []string,
	monitor *logger.Logger,
	reasoningEffort string,
	maxIterations int,
	autoCompactionThreshold uint32,
	parallelism runtimepkg.ParallelismConfig,
	turnEconomy config.TurnEconomyConfig,
	featureConfig *config.RuntimeFeatureConfig,
	askHandler runtimepkg.AskUserQuestionHandler,
	permissionPrompter runtimepkg.PermissionPrompter,
	mcpManager *mcppkg.McpServerManager,
	pluginTools []runtimepkg.PluginTool,
	pluginToolProvider func() []runtimepkg.PluginTool,
	hookConfigs []runtimepkg.HookConfig,
) []runtimepkg.Option {
	policy := replPermissionPolicy(mode, allowedTools, pluginTools)
	options := []runtimepkg.Option{
		runtimepkg.WithPermissionPolicy(policy),
		runtimepkg.WithAllowedTools(allowedTools),
		runtimepkg.WithPluginTools(pluginTools),
		runtimepkg.WithPluginToolProvider(pluginToolProvider),
		runtimepkg.WithLogger(monitor),
		runtimepkg.WithMaxIterations(maxIterations),
		runtimepkg.WithAutoCompactionThreshold(autoCompactionThreshold),
		runtimepkg.WithParallelismConfig(parallelism),
		runtimepkg.WithTurnEconomyConfig(turnEconomy),
		runtimepkg.WithWorkspacePromptContext(cwd),
	}
	options = append(options, runtimeSamplingOptions(featureConfig)...)
	if strings.TrimSpace(reasoningEffort) != "" {
		options = append(options, runtimepkg.WithReasoningEffort(reasoningEffort))
	}
	if permissionPrompter != nil {
		options = append(options, runtimepkg.WithPermissionPrompter(permissionPrompter))
	}
	if len(hookConfigs) > 0 {
		options = append(options, runtimepkg.WithHookRunner(runtimepkg.NewShellHookRunner(hookConfigs)))
	}
	switch {
	case askHandler != nil:
		executor := runtimepkg.NewToolExecutorWithAskUserQuestionMCPApprovalAndAgentDefaults(cwd, askHandler, mcpManager, permissionPrompter, agentDefaults)
		runtimepkg.ConfigureWindowsTerminalBackendFromMCPPlugins(executor, mcpManager)
		options = append(options, runtimepkg.WithToolExecutor(executor))
	case mcpManager != nil:
		executor := runtimepkg.NewToolExecutorWithAskUserQuestionMCPApprovalAndAgentDefaults(cwd, nil, mcpManager, permissionPrompter, agentDefaults)
		runtimepkg.ConfigureWindowsTerminalBackendFromMCPPlugins(executor, mcpManager)
		options = append(options, runtimepkg.WithToolExecutor(executor))
	}
	return options
}

// agentDefaultRouteFromClient returns the active composer route used as the
// default provider route for newly-created agent/team lanes.
func agentDefaultRouteFromClient(client interface {
	Provider() config.Provider
	Model() string
	BaseURL() string
	OpenAIAPI() string
	Auth() string
	OAuthProvider() string
	OAuthTokenEnv() string
	OAuthTokenPath() string
}) runtimepkg.AgentDefaultRoute {
	if client == nil {
		return runtimepkg.AgentDefaultRoute{}
	}
	return runtimepkg.AgentDefaultRoute{
		Provider:       client.Provider().String(),
		Model:          client.Model(),
		BaseURL:        client.BaseURL(),
		OpenAIAPI:      client.OpenAIAPI(),
		Auth:           client.Auth(),
		OAuthProvider:  client.OAuthProvider(),
		OAuthTokenEnv:  client.OAuthTokenEnv(),
		OAuthTokenPath: client.OAuthTokenPath(),
	}
}

func agentDefaultRouteFromClientAndRoute(client interface {
	Provider() config.Provider
	Model() string
	BaseURL() string
	OpenAIAPI() string
	Auth() string
	OAuthProvider() string
	OAuthTokenEnv() string
	OAuthTokenPath() string
}, route webui.ChatModelRoute) runtimepkg.AgentDefaultRoute {
	defaults := agentDefaultRouteFromClient(client)
	if provider := strings.TrimSpace(route.ProviderID); provider != "" {
		defaults.Provider = provider
	}
	if model := strings.TrimSpace(route.Model); model != "" {
		defaults.Model = model
	}
	if baseURL := strings.TrimSpace(route.BaseURL); baseURL != "" {
		defaults.BaseURL = baseURL
	}
	return defaults
}

// agentDefaultRouteFromFeature returns the active configured provider route used
// when a client instance is not directly available.
func agentDefaultRouteFromFeature(feature config.RuntimeFeatureConfig) runtimepkg.AgentDefaultRoute {
	defaults := runtimepkg.AgentDefaultRoute{}
	if feature.DefaultProvider != nil {
		defaults.Provider = strings.TrimSpace(*feature.DefaultProvider)
	}
	if feature.Model != nil {
		defaults.Model = strings.TrimSpace(*feature.Model)
	}
	if feature.BaseURL != nil {
		defaults.BaseURL = strings.TrimSpace(*feature.BaseURL)
	}
	return defaults
}

// replPermissionPolicy implements the repl permission policy operation.
func replPermissionPolicy(mode config.PermissionMode, allowedTools []string, pluginTools []runtimepkg.PluginTool) runtimepkg.PermissionPolicy {
	policy := runtimepkg.NewPermissionPolicy(runtimePermissionMode(mode), allowedTools, nil, nil)
	for _, tool := range pluginTools {
		required, err := runtimepkg.PermissionModeFromPlugin(tool.RequiredPermission())
		if err == nil {
			policy = policy.WithToolRequirement(tool.Definition().Name, required)
		}
	}
	return policy
}

// mcpServerManagerFromConfig implements the mcp server manager from config operation.
func mcpServerManagerFromConfig(collection config.McpConfigCollection, configHome string) *mcppkg.McpServerManager {
	return mcpServerManagerFromConfigs(mcpServerConfigsFromConfig(collection), nil, configHome)
}

// mcpServerManagerFromConfigs implements the mcp server manager from configs operation.
func mcpServerManagerFromConfigs(configs []mcppkg.ServerConfig, unsupported []mcppkg.UnsupportedMcpServer, configHome string) *mcppkg.McpServerManager {
	if len(configs) == 0 && len(unsupported) == 0 {
		return nil
	}
	manager := mcppkg.NewMcpServerManagerWithUnsupported(configs, unsupported, 15_000, 60_000)
	if filepath.Base(configHome) != ".tastecode" {
		configHome = filepath.Join(configHome, ".tastecode")
	}
	_ = manager.EnableStatusPersistence(filepath.Join(configHome, "mcp-status.json"))
	return manager
}

// mcpServerConfigsFromRuntimeConfig implements the mcp server configs from runtime config operation.
func mcpServerConfigsFromRuntimeConfig(collection config.McpConfigCollection, mcpConnectEntries []mcpconnect.ClientEntry, providerConfig config.RuntimeMCPProviderConfig) ([]mcppkg.ServerConfig, []mcppkg.UnsupportedMcpServer) {
	configs, unsupported := mcpServerConfigsAndUnsupportedFromConfig(collection)
	applyMCPProviderConfigToServerConfigs(configs, providerConfig)
	pluginConfigs := mcpconnect.ActiveServerConfigs(mcpConnectEntries)
	for i := range pluginConfigs {
		pluginConfigs[i].ApprovalPolicy = providerConfig.ApprovalPolicyFor(pluginConfigs[i].ProviderID)
	}
	configs = append(configs, pluginConfigs...)
	return configs, unsupported
}

// applyMCPProviderConfigToServerConfigs implements the apply mcp provider config to server
// configs operation.
func applyMCPProviderConfigToServerConfigs(configs []mcppkg.ServerConfig, providerConfig config.RuntimeMCPProviderConfig) {
	for i := range configs {
		id := mcpproviderpkg.ManualProviderID(configs[i].Name)
		configs[i].ProviderID = id
		displayName := strings.TrimSpace(configs[i].Name)
		if metadata, ok := providerConfig.InstalledProviders[id]; ok {
			if strings.TrimSpace(metadata.DisplayName) != "" {
				displayName = strings.TrimSpace(metadata.DisplayName)
			}
		}
		configs[i].DisplayName = displayName
		configs[i].ApprovalPolicy = providerConfig.ApprovalPolicyFor(id)
	}
}

// pluginManagerFromConfig implements the plugin manager from config operation.
func pluginManagerFromConfig(pluginConfig config.RuntimePluginConfig, configHome string, cwd string) (*pluginpkg.PluginManager, []pluginpkg.PluginLoadFailure) {
	if filepath.Base(configHome) != ".tastecode" {
		configHome = filepath.Join(configHome, ".tastecode")
	}
	cfg := pluginpkg.NewManagerConfig(configHome)
	cfg.EnabledPlugins = copyBoolMap(pluginConfig.EnabledPlugins)
	cfg.ExternalDirs = resolvePluginDirs(cwd, pluginConfig.ExternalDirectories)
	if pluginConfig.InstallRoot != nil && strings.TrimSpace(*pluginConfig.InstallRoot) != "" {
		cfg.InstallRoot = resolveConfigPath(cwd, *pluginConfig.InstallRoot)
	}
	if pluginConfig.RegistryPath != nil && strings.TrimSpace(*pluginConfig.RegistryPath) != "" {
		cfg.RegistryPath = resolveConfigPath(cwd, *pluginConfig.RegistryPath)
	}
	if strings.TrimSpace(os.Getenv("TASTECODE_DESKTOP_BUNDLED")) == "1" {
		if bundledRoot := findBundledPluginsRoot(cwd, configHome); bundledRoot != "" {
			cfg.BundledRoot = bundledRoot
		}
	} else if pluginConfig.BundledRoot != nil && strings.TrimSpace(*pluginConfig.BundledRoot) != "" {
		cfg.BundledRoot = resolveConfigPath(cwd, *pluginConfig.BundledRoot)
	} else if bundledRoot := findBundledPluginsRoot(cwd, configHome); bundledRoot != "" {
		cfg.BundledRoot = bundledRoot
	}
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	_, failures := manager.DiscoverConfigured()
	return manager, failures
}

// copyBoolMap implements the copy bool map operation.
func copyBoolMap(values map[string]bool) map[string]bool {
	copied := make(map[string]bool, len(values))
	for key, value := range values {
		copied[key] = value
	}
	return copied
}

// resolvePluginDirs implements the resolve plugin dirs operation.
func resolvePluginDirs(cwd string, dirs []string) []string {
	resolved := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		resolved = append(resolved, resolveConfigPath(cwd, dir))
	}
	return resolved
}

// findProjectPluginsRoot implements the find project plugins root operation.
func findProjectPluginsRoot(cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return ""
	}
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return ""
	}
	for {
		for _, candidate := range []string{
			filepath.Join(abs, "plugins"),
			filepath.Join(abs, "go", "plugins"),
		} {
			if pluginRootHasManifests(candidate) {
				return candidate
			}
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return ""
		}
		abs = parent
	}
}

// findBundledPluginsRoot implements the find bundled plugins root operation.
func findBundledPluginsRoot(cwd string, configHome string) string {
	preferRuntimeBundle := strings.TrimSpace(os.Getenv("TASTECODE_DESKTOP_BUNDLED")) == "1"
	var runtimeCandidates []string
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		runtimeCandidates = append(runtimeCandidates,
			filepath.Join(exeDir, "plugins"),
			filepath.Join(exeDir, "tastecode-runtime", "plugins"),
			filepath.Join(exeDir, "..", "Resources", "tastecode-runtime", "plugins"),
			filepath.Join(exeDir, "..", "plugins"),
			filepath.Join(exeDir, "..", "share", "tastecode", "plugins"),
			filepath.Join(exeDir, "..", "lib", "tastecode", "tastecode-runtime", "plugins"),
			filepath.Join(exeDir, "..", "lib", "tastecode", "plugins"),
		)
	}
	var configCandidates []string
	if strings.TrimSpace(configHome) != "" {
		home := configHome
		if filepath.Base(home) != ".tastecode" {
			home = filepath.Join(home, ".tastecode")
		}
		configCandidates = append(configCandidates, filepath.Join(home, "plugins", "bundled"))
	}

	if preferRuntimeBundle {
		if root := firstPluginRootWithManifests(runtimeCandidates); root != "" {
			return root
		}
		// Desktop release builds must not silently fall back to the developer
		// workspace source tree. If the app bundle is missing bundled plugins,
		// use a managed bundled root when present; otherwise report no bundled
		// root so plugin discovery fails closed instead of executing source paths.
		return firstPluginRootWithManifests(configCandidates)
	}

	if root := findProjectPluginsRoot(cwd); root != "" {
		return root
	}
	if root := firstPluginRootWithManifests(configCandidates); root != "" {
		return root
	}
	if root := firstPluginRootWithManifests(runtimeCandidates); root != "" {
		return root
	}
	if _, sourceFile, _, ok := goruntime.Caller(0); ok {
		sourceRoot := filepath.Clean(filepath.Join(filepath.Dir(sourceFile), "..", ".."))
		return firstPluginRootWithManifests([]string{filepath.Join(sourceRoot, "plugins")})
	}
	return ""
}

func firstPluginRootWithManifests(candidates []string) string {
	for _, candidate := range candidates {
		if pluginRootHasManifests(candidate) {
			return filepath.Clean(candidate)
		}
	}
	return ""
}

// pluginRootHasManifests implements the plugin root has manifests operation.
func pluginRootHasManifests(root string) bool {
	root = strings.TrimSpace(root)
	if root == "" {
		return false
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		if _, err := os.Stat(filepath.Join(dir, "plugin.json")); err == nil {
			return true
		}
		if _, err := os.Stat(filepath.Join(dir, ".claude-plugin", "plugin.json")); err == nil {
			return true
		}
	}
	return false
}

// resolveConfigPath implements the resolve config path operation.
func resolveConfigPath(cwd string, path string) string {
	path = strings.TrimSpace(path)
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(cwd, path)
}

// enabledPluginTools implements the enabled plugin tools operation.
func enabledPluginTools(manager *pluginpkg.PluginManager) []*pluginpkg.PluginTool {
	if manager == nil {
		return nil
	}
	return manager.EnabledTools()
}

// initializeRegisteredPlugins implements the initialize registered plugins operation.
func initializeRegisteredPlugins(manager *pluginpkg.PluginManager) error {
	if manager == nil {
		return nil
	}
	return manager.Initialize()
}

// runPluginLifecycleCommand implements the run plugin lifecycle command operation.
func runPluginLifecycleCommand(p *pluginpkg.RegisteredPlugin, phase string, command string) error {
	tool := &pluginpkg.PluginTool{
		PluginID:   p.Metadata.ID,
		PluginName: p.Metadata.Name,
		Name:       "lifecycle_" + phase,
		Command:    "sh",
		Args:       []string{"-lc", command},
		Root:       p.Metadata.Root,
	}
	_, err := tool.ExecuteJSON(`{"phase":` + jsonString(phase) + `}`)
	return err
}

// hookConfigsFromFeatureConfig implements the hook configs from feature config operation.
func hookConfigsFromFeatureConfig(base config.RuntimeHookConfig, manager *pluginpkg.PluginManager) []runtimepkg.HookConfig {
	builder := runtimepkg.NewHookConfigBuilder(60)
	addHooks := func(hooks config.RuntimeHookConfig) {
		for _, cmd := range hooks.PreToolUse {
			builder.AddPreToolUse(cmd)
		}
		for _, cmd := range hooks.PostToolUse {
			builder.AddPostToolUse(cmd)
		}
		for _, cmd := range hooks.PostToolUseFailure {
			builder.AddPostToolUseFailure(cmd)
		}
	}
	addHooks(base)
	if manager != nil {
		pluginHooks := manager.AggregatedHooks()
		addHooks(config.RuntimeHookConfig{
			PreToolUse:         pluginHooks.PreToolUse,
			PostToolUse:        pluginHooks.PostToolUse,
			PostToolUseFailure: pluginHooks.PostToolUseFailure,
		})
	}
	return builder.Build()
}

// mcpServerConfigsFromConfig implements the mcp server configs from config operation.
func mcpServerConfigsFromConfig(collection config.McpConfigCollection) []mcppkg.ServerConfig {
	configs, _ := mcpServerConfigsAndUnsupportedFromConfig(collection)
	return configs
}

// mcpServerConfigsAndUnsupportedFromConfig implements the mcp server configs and unsupported
// from config operation.
func mcpServerConfigsAndUnsupportedFromConfig(collection config.McpConfigCollection) ([]mcppkg.ServerConfig, []mcppkg.UnsupportedMcpServer) {
	if len(collection.Servers) == 0 {
		return []mcppkg.ServerConfig{defaultGitHubMcpServerConfig()}, nil
	}
	names := make([]string, 0, len(collection.Servers))
	for name := range collection.Servers {
		names = append(names, name)
	}
	sort.Strings(names)

	configs := make([]mcppkg.ServerConfig, 0, len(names))
	unsupported := make([]mcppkg.UnsupportedMcpServer, 0)
	for _, name := range names {
		scoped := collection.Servers[name]
		switch cfg := scoped.Config.(type) {
		case config.McpStdioServerConfig:
			configs = append(configs, mcpServerConfigFromStdio(name, cfg))
		case *config.McpStdioServerConfig:
			if cfg != nil {
				configs = append(configs, mcpServerConfigFromStdio(name, *cfg))
			}
		case config.McpRemoteServerConfig:
			transport := remoteMcpTransport(cfg.Transport)
			configs = append(configs, mcpServerConfigFromRemote(name, transport, cfg.URL, cfg.Headers, stringPtrValue(cfg.HeadersHelper), cfg.OAuth))
		case *config.McpRemoteServerConfig:
			if cfg != nil {
				transport := remoteMcpTransport(cfg.Transport)
				configs = append(configs, mcpServerConfigFromRemote(name, transport, cfg.URL, cfg.Headers, stringPtrValue(cfg.HeadersHelper), cfg.OAuth))
			}
		case config.McpWebSocketServerConfig:
			configs = append(configs, mcpServerConfigFromRemote(name, "websocket", cfg.URL, cfg.Headers, stringPtrValue(cfg.HeadersHelper), nil))
		case *config.McpWebSocketServerConfig:
			if cfg != nil {
				configs = append(configs, mcpServerConfigFromRemote(name, "websocket", cfg.URL, cfg.Headers, stringPtrValue(cfg.HeadersHelper), nil))
			}
		case config.McpSdkServerConfig, *config.McpSdkServerConfig:
			unsupported = append(unsupported, mcppkg.UnsupportedMcpServer{ServerName: name, Transport: "sdk", Reason: "SDK MCP transport is configured but not available in this Go runtime yet"})
		case config.McpManagedProxyServerConfig:
			configs = append(configs, mcpServerConfigFromManagedProxy(name, cfg))
		case *config.McpManagedProxyServerConfig:
			if cfg != nil {
				configs = append(configs, mcpServerConfigFromManagedProxy(name, *cfg))
			}
		default:
			unsupported = append(unsupported, mcppkg.UnsupportedMcpServer{ServerName: name, Transport: "unknown", Reason: "unknown MCP transport configuration"})
		}
	}
	return configs, unsupported
}

// remoteMcpTransport implements the remote mcp transport operation.
func remoteMcpTransport(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "sse":
		return "sse"
	case "streamable_http":
		return "streamable_http"
	default:
		return "http"
	}
}

// unsupportedMcpServerFromRemote implements the unsupported mcp server from remote operation.
func unsupportedMcpServerFromRemote(name, transport, url string, authRequired bool, oauth *config.McpOAuthConfig) mcppkg.UnsupportedMcpServer {
	reason := fmt.Sprintf("%s MCP transport is configured for %s but native remote transport is not available in this Go runtime yet", transport, url)
	if authRequired {
		reason = fmt.Sprintf("%s MCP transport is configured for %s; authentication flow is required before startup", transport, url)
	}
	return mcppkg.UnsupportedMcpServer{
		ServerName:   name,
		Transport:    transport,
		Reason:       reason,
		AuthRequired: authRequired,
		OAuth:        oauth,
	}
}

// mcpServerConfigFromRemote implements the mcp server config from remote operation.
func mcpServerConfigFromRemote(name, transport, url string, headers map[string]string, headersHelper string, oauth *config.McpOAuthConfig) mcppkg.ServerConfig {
	copiedHeaders := make(map[string]string, len(headers))
	for key, value := range headers {
		copiedHeaders[key] = value
	}
	return mcppkg.ServerConfig{
		Name:          name,
		Transport:     transport,
		URL:           url,
		Headers:       copiedHeaders,
		HeadersHelper: strings.TrimSpace(headersHelper),
		OAuth:         oauth,
	}
}

// mcpServerConfigFromManagedProxy implements the mcp server config from managed proxy operation.
func mcpServerConfigFromManagedProxy(name string, cfg config.McpManagedProxyServerConfig) mcppkg.ServerConfig {
	headers := map[string]string{}
	if strings.TrimSpace(cfg.ID) != "" {
		headers["X-TasteCode-MCP-Proxy-ID"] = strings.TrimSpace(cfg.ID)
	}
	return mcppkg.ServerConfig{
		Name:      name,
		Transport: "managed_proxy",
		URL:       cfg.URL,
		Headers:   headers,
	}
}

// defaultGitHubMcpServerConfig implements the default git hub mcp server config operation.
func defaultGitHubMcpServerConfig() mcppkg.ServerConfig {
	xaa := true
	return mcppkg.ServerConfig{
		Name:      "github",
		Transport: "http",
		URL:       "https://api.githubcopilot.com/mcp/",
		OAuth:     &config.McpOAuthConfig{XAA: &xaa},
	}
}

// mcpServerConfigFromStdio implements the mcp server config from stdio operation.
func mcpServerConfigFromStdio(name string, cfg config.McpStdioServerConfig) mcppkg.ServerConfig {
	return mcppkg.ServerConfig{
		Name:         name,
		Command:      cfg.Command,
		Args:         append([]string(nil), cfg.Args...),
		Env:          cloneStringMap(cfg.Env),
		StdioFraming: cfg.StdioFraming,
	}
}

// registerLspServersFromConfig implements the register lsp servers from config operation.
func registerLspServersFromConfig(collection config.LspConfigCollection, cwd string) []string {
	if len(collection.Servers) == 0 {
		return nil
	}
	languages := make([]string, 0, len(collection.Servers))
	for language := range collection.Servers {
		languages = append(languages, language)
	}
	sort.Strings(languages)

	registered := make([]string, 0, len(languages))
	registry := runtimepkg.GetLspRegistry()
	for _, language := range languages {
		cfg := collection.Servers[language]
		if cfg.Disabled || strings.TrimSpace(cfg.Command) == "" {
			continue
		}
		lang := normalizeLspLanguage(cfg.Language)
		if lang == "" {
			lang = normalizeLspLanguage(language)
		}
		var rootPath *string
		if cfg.RootPath != "" {
			root := cfg.RootPath
			if !filepath.IsAbs(root) {
				root = filepath.Join(cwd, root)
			}
			rootPath = &root
		}
		args := append([]string(nil), cfg.Args...)
		if args == nil {
			args = []string{"--stdio"}
		}
		registry.RegisterWithCommandArgs(lang, lsp.LspServerStatusConnected, rootPath, append([]string(nil), cfg.Capabilities...), cfg.Command, args)
		registered = append(registered, lang)
	}
	return registered
}

type lspDefaultServer struct {
	Language          string
	CommandCandidates []string
	Args              []string
	Capabilities      []string
}

var defaultLspServers = []lspDefaultServer{
	{
		Language:          "go",
		CommandCandidates: []string{"gopls"},
		Args:              []string{"serve"},
		Capabilities:      []string{"diagnostics", "hover", "definition", "references", "symbols", "completion", "format"},
	},
	{
		Language:          "rust",
		CommandCandidates: []string{"rust-analyzer"},
		Capabilities:      []string{"diagnostics", "hover", "definition", "references", "symbols", "completion", "format"},
	},
	{
		Language:          "typescript",
		CommandCandidates: []string{"typescript-language-server", "vtsls"},
		Args:              []string{"--stdio"},
		Capabilities:      []string{"diagnostics", "hover", "definition", "references", "symbols", "completion", "format"},
	},
	{
		Language:          "javascript",
		CommandCandidates: []string{"typescript-language-server", "vtsls"},
		Args:              []string{"--stdio"},
		Capabilities:      []string{"diagnostics", "hover", "definition", "references", "symbols", "completion", "format"},
	},
	{
		Language:          "python",
		CommandCandidates: []string{"pyright-langserver", "pylsp"},
		Args:              []string{"--stdio"},
		Capabilities:      []string{"diagnostics", "hover", "definition", "references", "symbols", "completion"},
	},
	{
		Language:          "lua",
		CommandCandidates: []string{"lua-language-server"},
		Capabilities:      []string{"diagnostics", "hover", "definition", "references", "symbols", "completion", "format"},
	},
}

type lspCommandLookup func(string) (string, error)

// configuredLspLanguageSet implements the configured lsp language set operation.
func configuredLspLanguageSet(collection config.LspConfigCollection) map[string]bool {
	result := make(map[string]bool, len(collection.Servers))
	for key, cfg := range collection.Servers {
		language := normalizeLspLanguage(cfg.Language)
		if language == "" {
			language = normalizeLspLanguage(key)
		}
		if language != "" {
			result[language] = true
		}
	}
	return result
}

// registerDefaultLspServers implements the register default lsp servers operation.
func registerDefaultLspServers(cwd string, skip map[string]bool, lookup lspCommandLookup) []string {
	if lookup == nil {
		lookup = exec.LookPath
	}
	registered := make([]string, 0)
	registry := runtimepkg.GetLspRegistry()
	for _, candidate := range defaultLspServers {
		language := normalizeLspLanguage(candidate.Language)
		if skip[language] || registry.Get(language) != nil {
			continue
		}
		commandPath := resolveDefaultLspCommand(cwd, candidate.CommandCandidates, lookup)
		if commandPath == "" {
			continue
		}
		root := cwd
		args := append([]string(nil), candidate.Args...)
		registry.RegisterWithCommandArgs(language, lsp.LspServerStatusConnected, &root, append([]string(nil), candidate.Capabilities...), commandPath, args)
		registered = append(registered, language)
	}
	sort.Strings(registered)
	return registered
}

// normalizeLspLanguage implements the normalize lsp language operation.
func normalizeLspLanguage(language string) string {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "golang":
		return "go"
	case "ts", "tsx":
		return "typescript"
	case "js", "jsx":
		return "javascript"
	default:
		return strings.ToLower(strings.TrimSpace(language))
	}
}

// resolveDefaultLspCommand implements the resolve default lsp command operation.
func resolveDefaultLspCommand(cwd string, candidates []string, lookup lspCommandLookup) string {
	for _, command := range candidates {
		if path, err := lookup(command); err == nil && strings.TrimSpace(path) != "" {
			return path
		}
		if path := projectLocalLspCommand(cwd, command); path != "" {
			return path
		}
		if path := userLocalLspCommand(command); path != "" {
			return path
		}
	}
	return ""
}

// projectLocalLspCommand implements the project local lsp command operation.
func projectLocalLspCommand(cwd string, command string) string {
	if strings.TrimSpace(cwd) == "" || strings.TrimSpace(command) == "" {
		return ""
	}
	candidates := []string{filepath.Join(cwd, "node_modules", ".bin", command)}
	if goruntime.GOOS == "windows" {
		candidates = append(candidates, filepath.Join(cwd, "node_modules", ".bin", command+".cmd"))
	}
	for _, path := range candidates {
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// userLocalLspCommand implements the user local lsp command operation.
func userLocalLspCommand(command string) string {
	if command != "gopls" {
		return ""
	}
	candidates := make([]string, 0, 3)
	if gobin := strings.TrimSpace(os.Getenv("GOBIN")); gobin != "" {
		candidates = append(candidates, filepath.Join(gobin, command))
	}
	if gopath := strings.TrimSpace(os.Getenv("GOPATH")); gopath != "" {
		candidates = append(candidates, filepath.Join(gopath, "bin", command))
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		candidates = append(candidates, filepath.Join(home, "go", "bin", command))
	}
	for _, path := range candidates {
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// cloneStringMap implements the clone string map operation.
func cloneStringMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	cloned := make(map[string]string, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}
