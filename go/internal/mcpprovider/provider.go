// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpprovider

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

type Origin string

const (
	OriginBundledPlugin  Origin = "bundled_plugin"
	OriginExternalPlugin Origin = "external_plugin"
	OriginBuiltinPlugin  Origin = "builtin_plugin"
	OriginMCPConnect     Origin = "mcp_connect"
	OriginMarketplace    Origin = "marketplace"
	OriginManual         Origin = "manual"
)

const (
	StatusDisabled             = "disabled"
	StatusConfigured           = "configured"
	StatusReady                = "ready"
	StatusBlockedMissingSecret = "blocked_missing_secret"
	StatusFailed               = "failed"
)

type Provider struct {
	ID                string          `json:"id"`
	DisplayName       string          `json:"displayName"`
	Description       string          `json:"description,omitempty"`
	Origin            Origin          `json:"origin"`
	ConfigScope       string          `json:"configScope,omitempty"`
	PluginID          string          `json:"pluginId,omitempty"`
	PluginName        string          `json:"pluginName,omitempty"`
	DeclaredName      string          `json:"declaredName,omitempty"`
	RuntimeName       string          `json:"runtimeName"`
	UserVisible       bool            `json:"userVisible"`
	SourceURL         string          `json:"sourceUrl,omitempty"`
	Transport         string          `json:"transport,omitempty"`
	Command           string          `json:"command,omitempty"`
	Args              []string        `json:"args,omitempty"`
	URL               string          `json:"url,omitempty"`
	Active            bool            `json:"active"`
	ApprovalPolicy    string          `json:"approvalPolicy"`
	Status            string          `json:"status"`
	Phase             string          `json:"phase,omitempty"`
	AuthType          string          `json:"authType,omitempty"`
	AuthRequired      bool            `json:"authRequired,omitempty"`
	ConfigKeys        []string        `json:"configKeys,omitempty"`
	MissingSecrets    []MissingSecret `json:"missingSecrets,omitempty"`
	ToolCount         int             `json:"toolCount"`
	Tools             []Tool          `json:"tools,omitempty"`
	DeclaredToolNames []string        `json:"declaredToolNames,omitempty"`
	PromptCount       int             `json:"promptCount,omitempty"`
	Prompts           []Prompt        `json:"prompts,omitempty"`
	ResourceCount     int             `json:"resourceCount,omitempty"`
	Resources         []Resource      `json:"resources,omitempty"`
	LastError         string          `json:"lastError,omitempty"`
	LastTestResult    string          `json:"lastTestResult,omitempty"`
}

type MissingSecret struct {
	Key    string `json:"key"`
	Prompt string `json:"prompt,omitempty"`
	Scope  string `json:"scope"`
}

type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	ServerName  string `json:"serverName,omitempty"`
}

type Prompt struct {
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Arguments   []PromptArgument `json:"arguments,omitempty"`
	ServerName  string           `json:"serverName,omitempty"`
}

type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

type Resource struct {
	URI         string `json:"uri"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	MIMEType    string `json:"mimeType,omitempty"`
	ServerName  string `json:"serverName,omitempty"`
}

type Failure struct {
	PluginRoot string `json:"pluginRoot,omitempty"`
	Kind       string `json:"kind,omitempty"`
	Source     string `json:"source,omitempty"`
	Error      string `json:"error,omitempty"`
}

type Response struct {
	Providers []Provider `json:"providers"`
	Failures  []Failure  `json:"failures,omitempty"`
}

// VisibleResponse implements the visible response operation.
func VisibleResponse(response Response) Response {
	if len(response.Providers) == 0 {
		return response
	}
	visible := make([]Provider, 0, len(response.Providers))
	for _, provider := range response.Providers {
		if providerUserVisible(provider) {
			visible = append(visible, provider)
		}
	}
	response.Providers = visible
	return response
}

// providerUserVisible implements the provider user visible operation.
func providerUserVisible(provider Provider) bool {
	if provider.UserVisible {
		return true
	}
	return !isTasteCodeOwnedProviderID(provider.ID)
}

// isTasteCodeOwnedProviderID implements the is taste code owned provider id operation.
func isTasteCodeOwnedProviderID(id string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	return strings.HasPrefix(id, "tastecode") || strings.Contains(id, "@builtin")
}

type CompileInput struct {
	PluginManager  *pluginpkg.PluginManager
	PluginFailures []pluginpkg.PluginLoadFailure
	RuntimeConfig  config.RuntimeConfig
	MCPManager     *mcppkg.McpServerManager
	SecretPresent  func(pluginID, serverName, key string) bool
}

// Compile implements the compile operation.
func Compile(input CompileInput) Response {
	snapshots := snapshotMap(input.MCPManager)
	seenRuntime := map[string]struct{}{}
	mcpConnectRuntime := map[string]struct{}{}
	var providers []Provider
	if input.PluginManager != nil {
		summaries := input.PluginManager.Summaries()
		for _, summary := range summaries {
			if summary.MCPClient.ClientKind != "mcp-connect" || !mcpConnectSummaryVisibleAsProvider(summary) {
				continue
			}
			provider := mcpConnectProvider(summary, input.RuntimeConfig.FeatureConfig.MCPProviders, input.MCPManager, snapshots)
			providers = append(providers, provider)
			if provider.RuntimeName != "" {
				seenRuntime[provider.RuntimeName] = struct{}{}
				mcpConnectRuntime[provider.RuntimeName] = struct{}{}
			}
			if provider.PluginID != "" && provider.DeclaredName != "" {
				pluginRuntimeName := pluginpkg.PluginMcpRuntimeServerName(provider.PluginID, provider.DeclaredName)
				seenRuntime[pluginRuntimeName] = struct{}{}
				mcpConnectRuntime[pluginRuntimeName] = struct{}{}
			}
		}
		for _, registered := range input.PluginManager.List() {
			if rp, ok := registered.(*pluginpkg.RegisteredPlugin); ok {
				for _, provider := range pluginProviders(rp, input.RuntimeConfig.FeatureConfig.MCPProviders, input.MCPManager, snapshots, input.SecretPresent) {
					if _, ownedByMCPConnect := mcpConnectRuntime[provider.RuntimeName]; ownedByMCPConnect {
						continue
					}
					providers = append(providers, provider)
					if provider.RuntimeName != "" {
						seenRuntime[provider.RuntimeName] = struct{}{}
					}
				}
			}
		}
	}
	for _, provider := range manualProviders(input.RuntimeConfig.FeatureConfig.Mcp, input.RuntimeConfig.FeatureConfig.MCPProviders, input.MCPManager, snapshots, seenRuntime) {
		providers = append(providers, provider)
	}
	sort.SliceStable(providers, func(i, j int) bool {
		if providers[i].Active != providers[j].Active {
			return providers[i].Active
		}
		if providers[i].Origin != providers[j].Origin {
			return providers[i].Origin < providers[j].Origin
		}
		return strings.ToLower(providers[i].DisplayName) < strings.ToLower(providers[j].DisplayName)
	})
	return Response{Providers: providers, Failures: failureDTOs(input.PluginFailures)}
}

// pluginProviders implements the plugin providers operation.
func pluginProviders(plugin *pluginpkg.RegisteredPlugin, providerConfig config.RuntimeMCPProviderConfig, manager *mcppkg.McpServerManager, snapshots map[string]mcppkg.McpServerStatusSnapshot, secretPresent func(string, string, string) bool) []Provider {
	if plugin == nil || len(plugin.McpServers) == 0 {
		return nil
	}
	names := make([]string, 0, len(plugin.McpServers))
	for name := range plugin.McpServers {
		names = append(names, name)
	}
	sort.Strings(names)
	providers := make([]Provider, 0, len(names))
	for _, declaredName := range names {
		spec := plugin.McpServers[declaredName]
		runtimeName := pluginpkg.PluginMcpRuntimeServerName(plugin.Metadata.ID, declaredName)
		missing := pluginMissingSecrets(plugin.Metadata.ID, declaredName, spec, secretPresent)
		active := plugin.Enabled()
		status := StatusReady
		if !active {
			status = StatusDisabled
		} else if len(missing) > 0 {
			status = StatusBlockedMissingSecret
		} else if plugin.State == pluginpkg.PluginStateFailed {
			status = StatusFailed
		} else if snapshot, ok := firstSnapshot(snapshots, runtimeName, declaredName); ok && strings.TrimSpace(snapshot.State) != "" {
			status = snapshot.State
		}
		tools := []Tool(nil)
		prompts := []Prompt(nil)
		resources := []Resource(nil)
		if active && len(missing) == 0 {
			tools = providerTools(cachedTools(manager, runtimeName, declaredName), declaredName)
			prompts = providerPrompts(cachedPrompts(manager, runtimeName, declaredName), declaredName)
			resources = providerResources(cachedResources(manager, runtimeName, declaredName), declaredName)
		}
		snapshot, _ := firstSnapshot(snapshots, runtimeName, declaredName)
		id := plugin.Metadata.ID + ":" + declaredName
		userVisible := !isTasteCodeOwnedBuiltinPluginProvider(plugin)
		providers = append(providers, Provider{
			ID:                id,
			DisplayName:       providerDisplayName(plugin.Metadata.Name, declaredName),
			Description:       plugin.Metadata.Description,
			Origin:            originForPluginKind(plugin.Metadata.Kind),
			PluginID:          plugin.Metadata.ID,
			PluginName:        plugin.Metadata.Name,
			DeclaredName:      declaredName,
			RuntimeName:       runtimeName,
			UserVisible:       userVisible,
			Transport:         pluginTransport(spec),
			Command:           strings.TrimSpace(spec.Command),
			Args:              append([]string(nil), spec.Args...),
			URL:               strings.TrimSpace(spec.URL),
			Active:            active,
			ApprovalPolicy:    providerConfig.ApprovalPolicyFor(id),
			Status:            status,
			Phase:             snapshot.Phase,
			AuthType:          pluginAuthType(spec),
			AuthRequired:      pluginAuthRequired(spec),
			ConfigKeys:        pluginConfigKeys(spec),
			MissingSecrets:    missing,
			ToolCount:         len(tools),
			Tools:             tools,
			DeclaredToolNames: pluginDeclaredToolNames(spec),
			PromptCount:       activeResourceCount(active && len(missing) == 0, firstNonZero(len(prompts), snapshot.PromptCount)),
			Prompts:           prompts,
			ResourceCount:     activeResourceCount(active && len(missing) == 0, firstNonZero(len(resources), snapshot.ResourceCount)),
			Resources:         resources,
			LastError:         firstNonEmpty(snapshot.LastError, plugin.LastError),
		})
	}
	return providers
}

// mcpConnectSummaryVisibleAsProvider reports whether an MCP Connect registry entry should be
// projected as a provider instead of the legacy plugin declaration. Plugin-origin MCP Connect
// entries are only the source of truth for external plugins during the migration window; bundled
// plugin tests and UI still expect the plugin declaration provider shape.
func mcpConnectSummaryVisibleAsProvider(summary pluginpkg.PluginSummary) bool {
	pluginID := strings.TrimSpace(summary.MCPClient.PluginID)
	if pluginID == "" {
		return true
	}
	if summary.MCPClient.Origin == "tastecode_mcp_module" && !strings.HasSuffix(pluginID, "@external") {
		return false
	}
	kind := summary.Kind
	if kind == "" {
		kind = summary.Metadata.Kind
	}
	return kind == pluginpkg.External || strings.HasSuffix(pluginID, "@external")
}

// mcpConnectProvider implements the mcp connect provider operation.
func mcpConnectProvider(summary pluginpkg.PluginSummary, providerConfig config.RuntimeMCPProviderConfig, manager *mcppkg.McpServerManager, snapshots map[string]mcppkg.McpServerStatusSnapshot) Provider {
	runtimeName := strings.TrimSpace(summary.MCPClient.ServerKey)
	id := firstNonEmpty(summary.ID, summary.Metadata.ID)
	active := summary.MCPClient.Active
	if strings.TrimSpace(summary.MCPClient.PluginID) == "" {
		active = true
	}
	active = providerConfig.StateFor(id, active)
	tools := []Tool(nil)
	prompts := []Prompt(nil)
	resources := []Resource(nil)
	if active {
		tools = providerTools(cachedTools(manager, runtimeName), runtimeName)
		prompts = providerPrompts(cachedPrompts(manager, runtimeName), runtimeName)
		resources = providerResources(cachedResources(manager, runtimeName), runtimeName)
	}
	toolCount := len(tools)
	if active && toolCount == 0 {
		toolCount = summary.MCPClient.DiscoveredToolCount
	}
	snapshot, _ := firstSnapshot(snapshots, runtimeName)
	status := normalizeStatus(firstNonEmpty(snapshot.State, summary.MCPClient.Status, "not_connected"))
	if !active {
		status = StatusDisabled
	}
	return Provider{
		ID:             id,
		DisplayName:    firstNonEmpty(summary.MCPClient.PluginName, summary.Name, summary.Metadata.Name),
		Description:    firstNonEmpty(summary.Description, summary.Metadata.Description),
		Origin:         OriginMCPConnect,
		PluginID:       summary.MCPClient.PluginID,
		PluginName:     summary.MCPClient.PluginName,
		DeclaredName:   summary.MCPClient.DeclaredName,
		RuntimeName:    runtimeName,
		UserVisible:    true,
		SourceURL:      summary.MCPClient.SourceURL,
		Transport:      transportFromSummary(summary.MCPClient.TransportSummary),
		Active:         active,
		ApprovalPolicy: providerConfig.ApprovalPolicyFor(id),
		Status:         status,
		Phase:          snapshot.Phase,
		AuthType:       authTypeFromSummary(summary.MCPClient.AuthStatus),
		AuthRequired:   strings.TrimSpace(summary.MCPClient.AuthStatus) != "",
		ToolCount:      toolCount,
		Tools:          tools,
		PromptCount:    activeResourceCount(active, firstNonZero(len(prompts), snapshot.PromptCount)),
		Prompts:        prompts,
		ResourceCount:  activeResourceCount(active, firstNonZero(len(resources), snapshot.ResourceCount, summary.MCPClient.DiscoveredResourceCount)),
		Resources:      resources,
		LastError:      firstNonEmpty(snapshot.LastError, summary.LastError),
		LastTestResult: summary.MCPClient.LastTestResult,
	}
}

// manualProviders implements the manual providers operation.
func manualProviders(collection config.McpConfigCollection, providerConfig config.RuntimeMCPProviderConfig, manager *mcppkg.McpServerManager, snapshots map[string]mcppkg.McpServerStatusSnapshot, seenRuntime map[string]struct{}) []Provider {
	if len(collection.Servers) == 0 {
		return nil
	}
	names := make([]string, 0, len(collection.Servers))
	for name := range collection.Servers {
		if _, seen := seenRuntime[name]; !seen {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	providers := make([]Provider, 0, len(names))
	for _, name := range names {
		scoped := collection.Servers[name]
		transport, command, args, url, authType, authRequired, configKeys := mcpConfigSummary(scoped.Config)
		id := ManualProviderID(name)
		metadata := providerConfig.InstalledProviders[id]
		origin := OriginManual
		if strings.TrimSpace(metadata.Origin) == string(OriginMarketplace) {
			origin = OriginMarketplace
		}
		displayName := name
		if strings.TrimSpace(metadata.DisplayName) != "" {
			displayName = strings.TrimSpace(metadata.DisplayName)
		}
		active := providerConfig.StateFor(id, true)
		tools := []Tool(nil)
		prompts := []Prompt(nil)
		resources := []Resource(nil)
		if active {
			tools = providerTools(cachedTools(manager, name), name)
			prompts = providerPrompts(cachedPrompts(manager, name), name)
			resources = providerResources(cachedResources(manager, name), name)
		}
		snapshot, _ := firstSnapshot(snapshots, name)
		status := firstNonEmpty(snapshot.State, StatusConfigured)
		if !active {
			status = StatusDisabled
		}
		providers = append(providers, Provider{
			ID:             id,
			DisplayName:    displayName,
			Description:    strings.TrimSpace(metadata.Description),
			Origin:         origin,
			ConfigScope:    scoped.Scope.String(),
			RuntimeName:    name,
			UserVisible:    true,
			SourceURL:      firstNonEmpty(metadata.Homepage, metadata.SourceURL),
			Transport:      transport,
			Command:        command,
			Args:           args,
			URL:            url,
			Active:         active,
			ApprovalPolicy: providerConfig.ApprovalPolicyFor(id),
			Status:         status,
			Phase:          snapshot.Phase,
			AuthType:       authType,
			AuthRequired:   authRequired,
			ConfigKeys:     configKeys,
			ToolCount:      len(tools),
			Tools:          tools,
			PromptCount:    activeResourceCount(active, firstNonZero(len(prompts), snapshot.PromptCount, 0)),
			Prompts:        prompts,
			ResourceCount:  activeResourceCount(active, firstNonZero(len(resources), snapshot.ResourceCount, 0)),
			Resources:      resources,
			LastError:      snapshot.LastError,
		})
	}
	return providers
}

// pluginMissingSecrets implements the plugin missing secrets operation.
func pluginMissingSecrets(pluginID, declaredName string, spec pluginpkg.PluginMcpServerSpec, present func(string, string, string) bool) []MissingSecret {
	var missing []MissingSecret
	add := func(key string, secret pluginpkg.PluginMcpSecretSpec) {
		key = strings.TrimSpace(key)
		if key == "" || !secret.Required {
			return
		}
		if secret.Secret && (present == nil || !present(pluginID, declaredName, key)) {
			scope := strings.TrimSpace(secret.Scope)
			if scope == "" {
				scope = "user"
			}
			missing = append(missing, MissingSecret{Key: key, Prompt: strings.TrimSpace(secret.Prompt), Scope: scope})
		}
	}
	for key, secret := range spec.Env {
		add(key, secret)
	}
	for key, secret := range spec.Headers {
		add(key, secret)
	}
	sort.SliceStable(missing, func(i, j int) bool { return missing[i].Key < missing[j].Key })
	return missing
}

// pluginDeclaredToolNames implements the plugin declared tool names operation.
func pluginDeclaredToolNames(spec pluginpkg.PluginMcpServerSpec) []string {
	set := map[string]struct{}{}
	for _, smoke := range spec.SmokeTests {
		tool := strings.TrimSpace(smoke.Tool)
		if tool == "" || tool == "__list_tools" || tool == "list_tools" {
			continue
		}
		set[tool] = struct{}{}
	}
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// providerTools implements the provider tools operation.
func providerTools(cached []mcppkg.ManagedMcpTool, serverName string) []Tool {
	if len(cached) == 0 {
		return nil
	}
	tools := make([]Tool, 0, len(cached))
	seen := map[string]struct{}{}
	for _, tool := range cached {
		name := strings.TrimSpace(tool.RawName)
		if name == "" {
			continue
		}
		key := tool.ServerName + "\x00" + name
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		if serverName == "" {
			serverName = tool.ServerName
		}
		tools = append(tools, Tool{Name: name, Description: strings.TrimSpace(tool.Tool.Description), ServerName: serverName})
	}
	sort.SliceStable(tools, func(i, j int) bool {
		if tools[i].ServerName != tools[j].ServerName {
			return tools[i].ServerName < tools[j].ServerName
		}
		return tools[i].Name < tools[j].Name
	})
	return tools
}

// cachedTools implements the cached tools operation.
func cachedTools(manager *mcppkg.McpServerManager, names ...string) []mcppkg.ManagedMcpTool {
	if manager == nil {
		return nil
	}
	for _, name := range names {
		if tools := manager.CachedToolsForServer(name); len(tools) > 0 {
			return tools
		}
	}
	return nil
}

// providerPrompts implements the provider prompts operation.
func providerPrompts(cached []mcppkg.McpPrompt, serverName string) []Prompt {
	if len(cached) == 0 {
		return nil
	}
	prompts := make([]Prompt, 0, len(cached))
	seen := map[string]struct{}{}
	for _, prompt := range cached {
		name := strings.TrimSpace(prompt.Name)
		if name == "" {
			continue
		}
		key := serverName + "\x00" + name
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		arguments := make([]PromptArgument, 0, len(prompt.Arguments))
		for _, argument := range prompt.Arguments {
			argName := strings.TrimSpace(argument.Name)
			if argName == "" {
				continue
			}
			arguments = append(arguments, PromptArgument{
				Name:        argName,
				Description: strings.TrimSpace(argument.Description),
				Required:    argument.Required,
			})
		}
		sort.SliceStable(arguments, func(i, j int) bool { return arguments[i].Name < arguments[j].Name })
		prompts = append(prompts, Prompt{
			Name:        name,
			Description: strings.TrimSpace(prompt.Description),
			Arguments:   arguments,
			ServerName:  serverName,
		})
	}
	sort.SliceStable(prompts, func(i, j int) bool {
		if prompts[i].ServerName != prompts[j].ServerName {
			return prompts[i].ServerName < prompts[j].ServerName
		}
		return prompts[i].Name < prompts[j].Name
	})
	return prompts
}

// cachedPrompts implements the cached prompts operation.
func cachedPrompts(manager *mcppkg.McpServerManager, names ...string) []mcppkg.McpPrompt {
	if manager == nil {
		return nil
	}
	for _, name := range names {
		if prompts := manager.CachedPromptsForServer(name); len(prompts) > 0 {
			return prompts
		}
	}
	return nil
}

// providerResources implements the provider resources operation.
func providerResources(cached []mcppkg.McpResource, serverName string) []Resource {
	if len(cached) == 0 {
		return nil
	}
	resources := make([]Resource, 0, len(cached))
	seen := map[string]struct{}{}
	for _, resource := range cached {
		uri := strings.TrimSpace(resource.URI)
		if uri == "" {
			continue
		}
		key := serverName + "\x00" + uri
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		resources = append(resources, Resource{
			URI:         uri,
			Name:        strings.TrimSpace(resource.Name),
			Description: strings.TrimSpace(resource.Description),
			MIMEType:    strings.TrimSpace(resource.MIMEType),
			ServerName:  serverName,
		})
	}
	sort.SliceStable(resources, func(i, j int) bool {
		if resources[i].Name != resources[j].Name {
			return resources[i].Name < resources[j].Name
		}
		return resources[i].URI < resources[j].URI
	})
	return resources
}

// cachedResources implements the cached resources operation.
func cachedResources(manager *mcppkg.McpServerManager, names ...string) []mcppkg.McpResource {
	if manager == nil {
		return nil
	}
	for _, name := range names {
		if resources := manager.CachedResourcesForServer(name); len(resources) > 0 {
			return resources
		}
	}
	return nil
}

// snapshotMap implements the snapshot map operation.
func snapshotMap(manager *mcppkg.McpServerManager) map[string]mcppkg.McpServerStatusSnapshot {
	out := map[string]mcppkg.McpServerStatusSnapshot{}
	if manager == nil {
		return out
	}
	for _, snapshot := range manager.StatusSnapshots() {
		out[snapshot.ServerName] = snapshot
	}
	return out
}

// firstSnapshot implements the first snapshot operation.
func firstSnapshot(snapshots map[string]mcppkg.McpServerStatusSnapshot, names ...string) (mcppkg.McpServerStatusSnapshot, bool) {
	for _, name := range names {
		if snapshot, ok := snapshots[name]; ok {
			return snapshot, true
		}
	}
	return mcppkg.McpServerStatusSnapshot{}, false
}

// pluginTransport implements the plugin transport operation.
func pluginTransport(spec pluginpkg.PluginMcpServerSpec) string {
	transport := strings.TrimSpace(spec.Transport)
	if transport == "" {
		return "stdio"
	}
	return transport
}

// pluginAuthType implements the plugin auth type operation.
func pluginAuthType(spec pluginpkg.PluginMcpServerSpec) string {
	if spec.OAuth != nil {
		return "oauth"
	}
	if strings.TrimSpace(spec.HeadersHelper) != "" || len(spec.Headers) > 0 {
		return "headers"
	}
	if len(spec.Env) > 0 {
		return "env"
	}
	return "none"
}

// pluginAuthRequired implements the plugin auth required operation.
func pluginAuthRequired(spec pluginpkg.PluginMcpServerSpec) bool {
	if spec.OAuth != nil || strings.TrimSpace(spec.HeadersHelper) != "" {
		return true
	}
	for _, secret := range spec.Env {
		if secret.Required && secret.Secret {
			return true
		}
	}
	for _, secret := range spec.Headers {
		if secret.Required && secret.Secret {
			return true
		}
	}
	return false
}

// pluginConfigKeys implements the plugin config keys operation.
func pluginConfigKeys(spec pluginpkg.PluginMcpServerSpec) []string {
	set := map[string]struct{}{}
	for key := range spec.Env {
		if strings.TrimSpace(key) != "" {
			set[key] = struct{}{}
		}
	}
	for key := range spec.Headers {
		if strings.TrimSpace(key) != "" {
			set[key] = struct{}{}
		}
	}
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// mcpConfigSummary implements the mcp config summary operation.
func mcpConfigSummary(cfg config.McpServerConfig) (transport, command string, args []string, url, authType string, authRequired bool, configKeys []string) {
	switch c := cfg.(type) {
	case config.McpStdioServerConfig:
		return "stdio", strings.TrimSpace(c.Command), append([]string(nil), c.Args...), "", "env", len(c.Env) > 0, sortedStringMapKeys(c.Env)
	case config.McpRemoteServerConfig:
		authType = "none"
		authRequired = false
		if c.OAuth != nil {
			authType = "oauth"
			authRequired = true
		} else if c.HeadersHelper != nil || len(c.Headers) > 0 {
			authType = "headers"
			authRequired = true
		}
		return firstNonEmpty(c.Transport, "http"), "", nil, strings.TrimSpace(c.URL), authType, authRequired, sortedStringMapKeys(c.Headers)
	case config.McpWebSocketServerConfig:
		authType = "none"
		authRequired = false
		if c.HeadersHelper != nil || len(c.Headers) > 0 {
			authType = "headers"
			authRequired = true
		}
		return "ws", "", nil, strings.TrimSpace(c.URL), authType, authRequired, sortedStringMapKeys(c.Headers)
	case config.McpSdkServerConfig:
		return "sdk", "", nil, "", "none", false, nil
	case config.McpManagedProxyServerConfig:
		return "claudeai-proxy", "", nil, strings.TrimSpace(c.URL), "none", false, nil
	default:
		return "unknown", "", nil, "", "none", false, nil
	}
}

// failureDTOs implements the failure dt os operation.
func failureDTOs(failures []pluginpkg.PluginLoadFailure) []Failure {
	if len(failures) == 0 {
		return nil
	}
	out := make([]Failure, 0, len(failures))
	for _, failure := range failures {
		item := Failure{PluginRoot: filepath.ToSlash(failure.PluginRoot), Kind: failure.Kind.String(), Source: filepath.ToSlash(failure.Source)}
		if failure.Err != nil {
			item.Error = failure.Err.Error()
		}
		out = append(out, item)
	}
	return out
}

// originForPluginKind implements the origin for plugin kind operation.
func originForPluginKind(kind pluginpkg.PluginKind) Origin {
	switch kind {
	case pluginpkg.Builtin:
		return OriginBuiltinPlugin
	case pluginpkg.Bundled:
		return OriginBundledPlugin
	default:
		return OriginExternalPlugin
	}
}

// isTasteCodeOwnedBuiltinPluginProvider implements the is taste code owned builtin plugin
// provider operation.
func isTasteCodeOwnedBuiltinPluginProvider(plugin *pluginpkg.RegisteredPlugin) bool {
	if plugin == nil {
		return false
	}
	if plugin.Metadata.Kind != pluginpkg.Builtin && plugin.Metadata.Kind != pluginpkg.Bundled {
		return false
	}
	id := strings.ToLower(strings.TrimSpace(plugin.Metadata.ID))
	name := strings.ToLower(strings.TrimSpace(plugin.Metadata.Name))
	if strings.HasPrefix(id, "tastecode") || strings.Contains(id, "tastecode") {
		return true
	}
	return strings.HasPrefix(name, "tastecode") || strings.Contains(name, "tastecode")
}

// providerDisplayName implements the provider display name operation.
func providerDisplayName(pluginName, declaredName string) string {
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

// transportFromSummary implements the transport from summary operation.
func transportFromSummary(summary string) string {
	fields := strings.Fields(strings.TrimSpace(summary))
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// authTypeFromSummary implements the auth type from summary operation.
func authTypeFromSummary(summary string) string {
	if strings.TrimSpace(summary) == "" {
		return "none"
	}
	return "credentials"
}

// normalizeStatus implements the normalize status operation.
func normalizeStatus(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return StatusConfigured
	}
	var b strings.Builder
	lastUnderscore := false
	for _, r := range strings.ToLower(value) {
		valid := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if valid {
			b.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}

// sortedStringMapKeys implements the sorted string map keys operation.
func sortedStringMapKeys(values map[string]string) []string {
	if len(values) == 0 {
		return nil
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		if strings.TrimSpace(key) != "" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

// sanitizeID implements the sanitize id operation.
func sanitizeID(value string) string {
	value = strings.TrimSpace(value)
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(value) {
		valid := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if valid {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	cleaned := strings.Trim(b.String(), "-")
	if cleaned == "" {
		return "server"
	}
	return cleaned
}

// ManualProviderID implements the manual provider id operation.
func ManualProviderID(runtimeName string) string {
	return "mcp:" + sanitizeID(runtimeName)
}

// firstNonEmpty implements the first non empty operation.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// firstNonZero implements the first non zero operation.
func firstNonZero(values ...int) int {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}
	return 0
}

// activeResourceCount implements the active resource count operation.
func activeResourceCount(active bool, value int) int {
	if !active {
		return 0
	}
	return value
}
