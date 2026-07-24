// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Provider enum, PermissionMode enum, RuntimeFeatureConfig with MCP/Git/Plugin compaction/tool config structs. Defines DefaultSettingsJSON as the baseline settings file created for new users/projects.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// DefaultSettingsJSON is the baseline settings file created for a new user or project config.
const DefaultSettingsJSON = `{
  "model": "",
  "baseURL": "",
  "modelCapabilities": {},
  "providers": {
    "vllm": {
      "type": "vllm",
      "label": "vLLM",
      "baseURL": "http://localhost:8000/v1",
      "auth": "none",
      "openAIAPI": "chat_completions",
      "toolCallParser": "qwen3_xml",
      "chatTemplateKwargs": {
        "enable_thinking": true
      },
      "conversationDisplay": "codex",
      "enabled": true,
      "local": true
    },
    "zai": {
      "type": "zai",
      "label": "Z.ai",
      "baseURL": "https://api.z.ai/api/paas/v4",
      "auth": "api_key",
      "openAIAPI": "chat_completions",
      "enabled": true
    }
  },
  "models": {
    "vllm_local": {
      "provider": "vllm",
      "model": "local",
      "label": "vLLM Local",
      "enabled": true
    },
    "zai_glm_4_5": {
      "provider": "zai",
      "model": "glm-4.5",
      "label": "GLM-4.5",
      "enabled": true,
      "contextWindow": 128000
    }
  },
  "teamAgent": {
    "laneCount": 3,
    "isolateWorkspace": true,
    "privacy": "allow_cloud",
    "timeoutSeconds": 600,
    "defaultProvider": "",
    "defaultModel": "",
    "defaultBaseURL": "",
    "defaultResponsibility": "",
    "defaultComplexity": "",
    "responsibilities": [
      {"name": "explore", "description": "Map the codebase and identify files, risks, and implementation entry points.", "subagentType": "Explore", "responsibility": "research"},
      {"name": "implement", "description": "Implement the requested change in the relevant files and keep edits scoped.", "subagentType": "general-purpose", "responsibility": "implement"},
      {"name": "verify", "description": "Run focused validation, inspect failures, and report remaining risks.", "subagentType": "verification", "responsibility": "qa"},
      {"name": "docs", "description": "Update documentation, usage notes, and migration status when behavior changes.", "subagentType": "general-purpose", "responsibility": "docs"},
      {"name": "review", "description": "Review final changes for regressions, missing tests, and integration issues.", "subagentType": "verification", "responsibility": "review"}
    ],
    "postMergeCommands": []
  },
  "compaction": {
    "input_token_threshold": 100000,
    "output_token_threshold": 32768,
    "max_tokens": 4096
  },
  "httpClient": {
    "timeoutMs": 0
  },
  "webUI": {
    "host": "127.0.0.1",
    "port": 8765,
    "readHeaderTimeoutMs": 15000,
    "fileTreeDefaultDepth": 2,
    "fileTreeMaxDepth": 5,
    "chatHistoryLimit": 80
  },
  "audioInference": {
    "enabled": true,
    "speakAloudTurnActivitySummary": false,
    "speakAloudVoice": "af_heart"
  },
  "sessionPersistence": {
    "backend": "jsonl",
    "sqlitePath": ".tastecode/sessions.sqlite",
    "badgerPath": "",
    "postgresDsnEnv": "TASTECODE_SESSION_DATABASE_URL"
  },
  "monitor": {
    "enabled": false,
    "coordinatorURL": "",
    "token": "",
    "runtimeID": "",
    "name": "",
    "labels": {},
    "snapshotIntervalMs": 5000,
    "queueSize": 128
  },
  "tailscale": {
    "enabled": false,
    "hostname": "",
    "stateDir": "",
    "authKey": "",
    "clientID": "",
    "clientSecret": "",
    "ephemeral": true,
    "tags": ["tag:tastecode-runtime"],
    "serveRuntimeAPI": true,
    "serveMonitor": false,
    "listenPort": 8765,
    "allowFunnel": false,
    "adminAPI": {
      "enabled": false,
      "tailnet": "",
      "oauthClientID": "",
      "oauthClientSecret": "",
      "apiKey": "",
      "scopes": ["all:read"]
    }
  },
  "performance": {
    "auto": true,
    "toolReadParallelism": 0,
    "toolWriteParallelism": 1,
    "searchParallelism": 0,
    "explorerParallelism": 0,
    "agentLaneParallelism": 0,
    "mcpParallelismPerServer": 0,
    "turnEconomy": {
      "mode": "off"
    }
  },
  "knowledgeGraph": {
    "enabled": true,
    "autoBuild": false,
    "autoUpdate": true,
    "storageDir": ".tastecode/graph",
    "maxImpactDepth": 2,
    "maxContextFiles": 20,
    "maxContextTokens": 4000,
    "languages": ["go", "typescript", "javascript", "python"],
    "embeddings": {
      "enabled": false,
      "provider": "local-hash",
      "model": "lexical-v1",
      "dimensions": 128
    }
  },
  "mcpServers": {
    "github": {
      "type": "http",
      "url": "https://api.githubcopilot.com/mcp/",
      "oauth": {
        "xaa": true,
        "scopes": ["repo"]
      }
    },
    "higgsfield": {
      "type": "http",
      "url": "https://mcp.higgsfield.ai/mcp",
      "oauth": {
        "auth_server_metadata_url": "https://mcp.higgsfield.ai/.well-known/oauth-authorization-server"
      }
    },
    "railway-mcp-server": {
      "type": "stdio",
      "command": "npx",
      "args": [
        "-y",
        "@railway/mcp-server"
      ]
    },
    "firecrawl-mcp": {
      "type": "http",
      "url": "https://mcp.firecrawl.dev/v2/mcp",
      "headers_helper": "key=\"${FIRECRAWL_API_KEY:-}\"; if [ -z \"$key\" ]; then echo \"FIRECRAWL_API_KEY is required\" >&2; exit 1; fi; printf '{\"Authorization\":\"Bearer %s\"}' \"$key\""
    },
    "cloudflare-docs": {
      "type": "http",
      "url": "https://docs.mcp.cloudflare.com/mcp"
    },
    "cloudflare-bindings": {
      "type": "http",
      "url": "https://bindings.mcp.cloudflare.com/mcp",
      "headers_helper": "printf '{\"Authorization\":\"Bearer %s\"}' \"$CLOUDFLARE_API_TOKEN\""
    },
    "cloudflare-observability": {
      "type": "http",
      "url": "https://observability.mcp.cloudflare.com/mcp",
      "headers_helper": "printf '{\"Authorization\":\"Bearer %s\"}' \"$CLOUDFLARE_API_TOKEN\""
    }
  },
  "planMode": {
    "enabled": false
  },
  "lspServers": {},
  "maxIterations": 2147483647,
  "permissionMode": "danger-full-access"
}`

// Provider identifies the LLM provider.
type Provider int

const (
	ProviderAnthropic Provider = iota
	ProviderOpenAI
	ProviderXAI
	ProviderDashScope
	ProviderDeepSeek
	ProviderZAI
)

// Provider.String returns the string representation used for display and logging.
func (p Provider) String() string {
	switch p {
	case ProviderAnthropic:
		return "anthropic"
	case ProviderOpenAI:
		return "openai"
	case ProviderXAI:
		return "xai"
	case ProviderDashScope:
		return "dashscope"
	case ProviderDeepSeek:
		return "deepseek"
	case ProviderZAI:
		return "zai"
	default:
		return "unknown"
	}
}

// ParseProvider parses a provider name string.
func ParseProvider(s string) (Provider, error) {
	switch strings.ToLower(s) {
	case "anthropic":
		return ProviderAnthropic, nil
	case "openai", "openai-compatible", "openai_compatible", "local", "lmstudio", "lm-studio", "lm_studio", "vmlx", "mlx-studio", "mlx_studio", "mlxstudio", "local-openai", "local_openai", "chatgpt", "codex", "vllm", "openclaw", "open-claw", "open_claw":
		return ProviderOpenAI, nil
	case "xai", "xAI":
		return ProviderXAI, nil
	case "dashscope":
		return ProviderDashScope, nil
	case "deepseek", "deep-seek", "deep_seek":
		return ProviderDeepSeek, nil
	case "zai", "z.ai", "z-ai", "z_ai", "bigmodel", "bigmodel.cn", "glm":
		return ProviderZAI, nil
	default:
		return 0, fmt.Errorf("unknown provider: %s", s)
	}
}

// ProviderBaseURLEnv returns the environment variable that overrides baseURL for a provider.
func ProviderBaseURLEnv(provider Provider) string {
	switch provider {
	case ProviderAnthropic:
		return "ANTHROPIC_BASE_URL"
	case ProviderOpenAI:
		return "OPENAI_BASE_URL"
	case ProviderXAI:
		return "XAI_BASE_URL"
	case ProviderDashScope:
		return "DASHSCOPE_BASE_URL"
	case ProviderDeepSeek:
		return "DEEPSEEK_BASE_URL"
	case ProviderZAI:
		return "ZAI_BASE_URL"
	default:
		return ""
	}
}

// ProviderBaseURLEnvValue reads the provider-specific base URL override from the process environment.
func ProviderBaseURLEnvValue(provider Provider) string {
	envName := ProviderBaseURLEnv(provider)
	if envName == "" {
		return ""
	}
	return strings.TrimSpace(os.Getenv(envName))
}

// PermissionMode represents the permission level.
type PermissionMode int

const (
	PermissionReadOnly PermissionMode = iota
	PermissionWorkspaceWrite
	PermissionDangerFullAccess
)

// PermissionMode.String returns the string representation used for display and logging.
func (m PermissionMode) String() string {
	switch m {
	case PermissionReadOnly:
		return "read-only"
	case PermissionWorkspaceWrite:
		return "workspace-write"
	case PermissionDangerFullAccess:
		return "danger-full-access"
	default:
		return "unknown"
	}
}

// ParsePermissionMode parses a permission mode string.
func ParsePermissionMode(s string) (PermissionMode, error) {
	switch strings.ToLower(s) {
	case "default", "plan", "read-only", "readonly", "read_only":
		return PermissionReadOnly, nil
	case "acceptedits", "auto", "workspace-write", "workspace_write":
		return PermissionWorkspaceWrite, nil
	case "dontask", "danger-full-access", "danger_full_access":
		return PermissionDangerFullAccess, nil
	default:
		return 0, fmt.Errorf("unknown permission mode: %s", s)
	}
}

// McpTransport represents the transport type for MCP servers.
type McpTransport int

const (
	McpTransportStdio McpTransport = iota
	McpTransportSse
	McpTransportHttp
	McpTransportWs
	McpTransportSdk
	McpTransportManagedProxy
)

// McpTransport.String returns the string representation used for display and logging.
func (t McpTransport) String() string {
	switch t {
	case McpTransportStdio:
		return "stdio"
	case McpTransportSse:
		return "sse"
	case McpTransportHttp:
		return "http"
	case McpTransportWs:
		return "ws"
	case McpTransportSdk:
		return "sdk"
	case McpTransportManagedProxy:
		return "claudeai-proxy"
	default:
		return "unknown"
	}
}

// ConfigSource identifies where a config file was loaded from.
type ConfigSource int

const (
	ConfigSourceUser ConfigSource = iota
	ConfigSourceProject
	ConfigSourceLocal
)

// ConfigSource.String returns the string representation used for display and logging.
func (s ConfigSource) String() string {
	switch s {
	case ConfigSourceUser:
		return "user"
	case ConfigSourceProject:
		return "project"
	case ConfigSourceLocal:
		return "local"
	default:
		return "unknown"
	}
}

// --- RuntimeConfig (the fully merged config consumed by the runtime) ---

// McpStdioServerConfig defines a stdio-based MCP server.
type McpStdioServerConfig struct {
	Command           string            `json:"command"`
	Args              []string          `json:"args,omitempty"`
	Env               map[string]string `json:"env,omitempty"`
	StdioFraming      string            `json:"stdio_framing,omitempty"`
	ToolCallTimeoutMs *uint64           `json:"tool_call_timeout_ms,omitempty"`
}

// McpOAuthConfig holds OAuth overrides for an MCP server.
type McpOAuthConfig struct {
	ClientID              *string  `json:"client_id,omitempty"`
	ClientSecret          *string  `json:"client_secret,omitempty"`
	CallbackPort          *uint16  `json:"callback_port,omitempty"`
	AuthServerMetadataURL *string  `json:"auth_server_metadata_url,omitempty"`
	Scopes                []string `json:"scopes,omitempty"`
	XAA                   *bool    `json:"xaa,omitempty"`
}

// McpRemoteServerConfig defines an HTTP/SSE-based MCP server.
type McpRemoteServerConfig struct {
	Transport     string            `json:"type,omitempty"`
	URL           string            `json:"url"`
	Headers       map[string]string `json:"headers,omitempty"`
	HeadersHelper *string           `json:"headers_helper,omitempty"`
	OAuth         *McpOAuthConfig   `json:"oauth,omitempty"`
}

// McpWebSocketServerConfig defines a WebSocket-based MCP server.
type McpWebSocketServerConfig struct {
	URL           string            `json:"url"`
	Headers       map[string]string `json:"headers,omitempty"`
	HeadersHelper *string           `json:"headers_helper,omitempty"`
}

// McpSdkServerConfig defines an SDK-based MCP server.
type McpSdkServerConfig struct {
	Name string `json:"name"`
}

// McpManagedProxyServerConfig defines a managed-proxy MCP server.
type McpManagedProxyServerConfig struct {
	URL string `json:"url"`
	ID  string `json:"id"`
}

// ScopedMcpServerConfig pairs an MCP config with its source scope.
type ScopedMcpServerConfig struct {
	Scope  ConfigSource    `json:"-"`
	Config McpServerConfig `json:"config"`
}

// McpServerConfig is a union type for all MCP server variants.
type McpServerConfig interface{}

// McpConfigCollection holds discovered MCP servers.
type McpConfigCollection struct {
	Servers map[string]ScopedMcpServerConfig
}

// McpConfigCollection.Get returns get for the McpConfigCollection receiver.
func (c *McpConfigCollection) Get(name string) *ScopedMcpServerConfig {
	if c == nil {
		return nil
	}
	s, ok := c.Servers[name]
	if !ok {
		return nil
	}
	return &s
}

// OAuthConfig holds OAuth client configuration.
type OAuthConfig struct {
	ClientID          string   `json:"client_id"`
	AuthorizeURL      string   `json:"authorize_url"`
	TokenURL          string   `json:"token_url"`
	CallbackPort      *uint16  `json:"callback_port,omitempty"`
	ManualRedirectURL *string  `json:"manual_redirect_url,omitempty"`
	Scopes            []string `json:"scopes,omitempty"`
}

// RuntimeHookConfig holds hook command lists.
type RuntimeHookConfig struct {
	PreToolUse         []string `json:"pre_tool_use,omitempty"`
	PostToolUse        []string `json:"post_tool_use,omitempty"`
	PostToolUseFailure []string `json:"post_tool_use_failure,omitempty"`
}

// Merge merges another hook config into this one, deduplicating.
func (h *RuntimeHookConfig) Merge(other *RuntimeHookConfig) {
	for _, cmd := range other.PreToolUse {
		if !contains(h.PreToolUse, cmd) {
			h.PreToolUse = append(h.PreToolUse, cmd)
		}
	}
	for _, cmd := range other.PostToolUse {
		if !contains(h.PostToolUse, cmd) {
			h.PostToolUse = append(h.PostToolUse, cmd)
		}
	}
	for _, cmd := range other.PostToolUseFailure {
		if !contains(h.PostToolUseFailure, cmd) {
			h.PostToolUseFailure = append(h.PostToolUseFailure, cmd)
		}
	}
}

// RuntimePluginConfig holds plugin-related settings.
type RuntimePluginConfig struct {
	EnabledPlugins      map[string]bool `json:"enabled_plugins,omitempty"`
	ExternalDirectories []string        `json:"external_directories,omitempty"`
	InstallRoot         *string         `json:"install_root,omitempty"`
	RegistryPath        *string         `json:"registry_path,omitempty"`
	BundledRoot         *string         `json:"bundled_root,omitempty"`
	MaxOutputTokens     *uint32         `json:"max_output_tokens,omitempty"`
}

// RuntimeMCPProviderConfig holds provider-level MCP state for providers that
// are not already governed by plugin enablement.
type RuntimeMCPProviderConfig struct {
	EnabledProviders   map[string]bool                        `json:"enabled,omitempty"`
	InstalledProviders map[string]RuntimeMCPInstalledProvider `json:"installed,omitempty"`
	ApprovalPolicies   map[string]string                      `json:"approvalPolicies,omitempty"`
}

const (
	MCPProviderApprovalNever  = "never"
	MCPProviderApprovalOnce   = "once"
	MCPProviderApprovalAlways = "always"
)

type RuntimeMCPInstalledProvider struct {
	Origin      string `json:"origin,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	Description string `json:"description,omitempty"`
	SourceURL   string `json:"sourceUrl,omitempty"`
	Homepage    string `json:"homepage,omitempty"`
	ServerKey   string `json:"serverKey,omitempty"`
}

// NormalizeMCPProviderApprovalPolicy normalizes mcp provider approval policy.
func NormalizeMCPProviderApprovalPolicy(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case MCPProviderApprovalAlways:
		return MCPProviderApprovalAlways
	case MCPProviderApprovalOnce:
		return MCPProviderApprovalOnce
	default:
		return MCPProviderApprovalNever
	}
}

// StateFor returns the enabled state for a provider, falling back to defaultEnabled.
func (p *RuntimeMCPProviderConfig) StateFor(id string, defaultEnabled bool) bool {
	if p == nil {
		return defaultEnabled
	}
	if v, ok := p.EnabledProviders[id]; ok {
		return v
	}
	return defaultEnabled
}

// SetProviderState updates the enabled state for an MCP provider.
func (p *RuntimeMCPProviderConfig) SetProviderState(id string, enabled bool) {
	if p.EnabledProviders == nil {
		p.EnabledProviders = make(map[string]bool)
	}
	p.EnabledProviders[id] = enabled
}

// RuntimeMCPProviderConfig.ApprovalPolicyFor implements the approval policy for operation for
// the RuntimeMCPProviderConfig receiver.
func (p *RuntimeMCPProviderConfig) ApprovalPolicyFor(id string) string {
	if p == nil {
		return MCPProviderApprovalNever
	}
	return NormalizeMCPProviderApprovalPolicy(p.ApprovalPolicies[strings.TrimSpace(id)])
}

// RuntimeMCPProviderConfig.SetApprovalPolicy sets approval policy for the
// RuntimeMCPProviderConfig receiver.
func (p *RuntimeMCPProviderConfig) SetApprovalPolicy(id string, policy string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	if p.ApprovalPolicies == nil {
		p.ApprovalPolicies = make(map[string]string)
	}
	p.ApprovalPolicies[id] = NormalizeMCPProviderApprovalPolicy(policy)
}

// RuntimeMCPProviderConfig.SetInstalledProvider sets installed provider for the
// RuntimeMCPProviderConfig receiver.
func (p *RuntimeMCPProviderConfig) SetInstalledProvider(id string, metadata RuntimeMCPInstalledProvider) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	if p.InstalledProviders == nil {
		p.InstalledProviders = make(map[string]RuntimeMCPInstalledProvider)
	}
	p.InstalledProviders[id] = metadata
}

// StateFor returns the enabled state for a plugin, falling back to defaultEnabled.
func (p *RuntimePluginConfig) StateFor(id string, defaultEnabled bool) bool {
	if v, ok := p.EnabledPlugins[id]; ok {
		return v
	}
	return defaultEnabled
}

// SetPluginState updates the enabled state for a plugin.
func (p *RuntimePluginConfig) SetPluginState(id string, enabled bool) {
	if p.EnabledPlugins == nil {
		p.EnabledPlugins = make(map[string]bool)
	}
	p.EnabledPlugins[id] = enabled
}

// SetPluginStateInSettings persists plugin enablement to settings.json under
// plugins.enabled while preserving unrelated settings keys.
func SetPluginStateInSettings(configDir, id string, enabled bool) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("plugin id is required")
	}
	settings, settingsPath, err := readSettingsMap(configDir)
	if err != nil {
		return err
	}

	plugins, ok := settings["plugins"].(map[string]interface{})
	if !ok || plugins == nil {
		plugins = make(map[string]interface{})
		settings["plugins"] = plugins
	}
	enabledMap, ok := plugins["enabled"].(map[string]interface{})
	if !ok || enabledMap == nil {
		enabledMap = make(map[string]interface{})
		plugins["enabled"] = enabledMap
	}
	enabledMap[id] = enabled

	return writeSettingsMap(settingsPath, settings)
}

// SetMCPProviderStateInSettings persists provider enablement to settings.json
// under mcpProviders.enabled while preserving unrelated settings keys.
func SetMCPProviderStateInSettings(configDir, id string, enabled bool) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("MCP provider id is required")
	}
	settings, settingsPath, err := readSettingsMap(configDir)
	if err != nil {
		return err
	}
	providers, _ := settings["mcpProviders"].(map[string]interface{})
	if providers == nil {
		providers = make(map[string]interface{})
		settings["mcpProviders"] = providers
	}
	enabledMap, _ := providers["enabled"].(map[string]interface{})
	if enabledMap == nil {
		enabledMap = make(map[string]interface{})
		providers["enabled"] = enabledMap
	}
	enabledMap[id] = enabled
	return writeSettingsMap(settingsPath, settings)
}

// SetMCPProviderApprovalPolicyInSettings persists provider-level MCP tool
// approval policy under mcpProviders.approvalPolicies.
func SetMCPProviderApprovalPolicyInSettings(configDir, id string, policy string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("MCP provider id is required")
	}
	settings, settingsPath, err := readSettingsMap(configDir)
	if err != nil {
		return err
	}
	providers, _ := settings["mcpProviders"].(map[string]interface{})
	if providers == nil {
		providers = make(map[string]interface{})
		settings["mcpProviders"] = providers
	}
	policies, _ := providers["approvalPolicies"].(map[string]interface{})
	if policies == nil {
		policies = make(map[string]interface{})
		providers["approvalPolicies"] = policies
	}
	policies[id] = NormalizeMCPProviderApprovalPolicy(policy)
	return writeSettingsMap(settingsPath, settings)
}

// SetMCPInstalledProviderInSettings persists provider metadata for user-installed
// MCP providers while preserving unrelated settings keys.
func SetMCPInstalledProviderInSettings(configDir, id string, metadata RuntimeMCPInstalledProvider) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("MCP provider id is required")
	}
	settings, settingsPath, err := readSettingsMap(configDir)
	if err != nil {
		return err
	}
	providers, _ := settings["mcpProviders"].(map[string]interface{})
	if providers == nil {
		providers = make(map[string]interface{})
		settings["mcpProviders"] = providers
	}
	installed, _ := providers["installed"].(map[string]interface{})
	if installed == nil {
		installed = make(map[string]interface{})
		providers["installed"] = installed
	}
	item := map[string]interface{}{}
	if strings.TrimSpace(metadata.Origin) != "" {
		item["origin"] = strings.TrimSpace(metadata.Origin)
	}
	if strings.TrimSpace(metadata.DisplayName) != "" {
		item["displayName"] = strings.TrimSpace(metadata.DisplayName)
	}
	if strings.TrimSpace(metadata.Description) != "" {
		item["description"] = strings.TrimSpace(metadata.Description)
	}
	if strings.TrimSpace(metadata.SourceURL) != "" {
		item["sourceUrl"] = strings.TrimSpace(metadata.SourceURL)
	}
	if strings.TrimSpace(metadata.Homepage) != "" {
		item["homepage"] = strings.TrimSpace(metadata.Homepage)
	}
	if strings.TrimSpace(metadata.ServerKey) != "" {
		item["serverKey"] = strings.TrimSpace(metadata.ServerKey)
	}
	installed[id] = item
	return writeSettingsMap(settingsPath, settings)
}

// ProviderSelectionSettings is the persisted subset of a live provider switch.
type ProviderSelectionSettings struct {
	ID                  string
	Model               string
	BaseURL             string
	OpenAIAPI           string
	APIKey              string
	ConversationDisplay string
	Auth                string
	OAuthProvider       string
	OAuthTokenEnv       string
	OAuthTokenPath      string
	Endpoint            *ProviderEndpointConfig
}

// ProviderSelectionSettingsState describes the persisted provider selection.
type ProviderSelectionSettingsState struct {
	SettingsPath string
	Changed      bool
}

// SetProviderSelectionInSettings persists the active default provider and
// optional provider endpoint to settings.json while preserving unrelated keys.
func SetProviderSelectionInSettings(configDir string, selection ProviderSelectionSettings) (*ProviderSelectionSettingsState, error) {
	id := strings.TrimSpace(selection.ID)
	if id == "" {
		return nil, fmt.Errorf("provider id is required")
	}
	secretAPIKey := strings.TrimSpace(selection.APIKey)
	endpointForSettings := selection.Endpoint
	if selection.Endpoint != nil {
		endpoint := *selection.Endpoint
		if key := strings.TrimSpace(endpoint.APIKey); key != "" {
			secretAPIKey = key
		}
		endpoint.APIKey = ""
		endpointForSettings = &endpoint
	}

	settings, settingsPath, err := readSettingsMap(configDir)
	if err != nil {
		return nil, err
	}
	before, _ := json.Marshal(settings)
	userSettingsPath := filepath.Join(defaultConfigHome(), "settings.json")
	targetIsUserSettings := sameSettingsPath(settingsPath, userSettingsPath)

	delete(settings, "defaultProvider")
	delete(settings, "baseURL")
	delete(settings, "openAIAPI")
	delete(settings, "conversationDisplay")
	delete(settings, "auth")
	delete(settings, "oauthProvider")
	delete(settings, "oauthTokenEnv")
	delete(settings, "oauthTokenPath")
	setOrDeleteStringSetting(settings, "model", selection.Model)

	providers, _ := settings["providers"].(map[string]interface{})
	if providers == nil {
		providers = make(map[string]interface{})
		settings["providers"] = providers
	}
	if endpointForSettings != nil {
		providerSettings := providerEndpointSettingsMap(*endpointForSettings)
		if secretAPIKey != "" && targetIsUserSettings {
			providerSettings["apiKey"] = secretAPIKey
		}
		providerSettings["priority"] = nextProviderPriority(providers, id, providerSettings)
		providers[id] = providerSettings
	} else {
		providerSettings, _ := providers[id].(map[string]interface{})
		if providerSettings == nil {
			providerSettings = map[string]interface{}{}
		}
		if secretAPIKey != "" && targetIsUserSettings {
			providerSettings["apiKey"] = secretAPIKey
		}
		providerSettings["priority"] = nextProviderPriority(providers, id, providerSettings)
		providers[id] = providerSettings
	}

	if err := writeSettingsMap(settingsPath, settings); err != nil {
		return nil, err
	}
	if secretAPIKey != "" && !targetIsUserSettings {
		if err := saveProviderAPIKeyToUserSettings(id, secretAPIKey); err != nil {
			return nil, err
		}
	}
	after, _ := json.Marshal(settings)
	return &ProviderSelectionSettingsState{
		SettingsPath: settingsPath,
		Changed:      string(before) != string(after),
	}, nil
}

// nextProviderPriority returns a priority greater than every other provider so
// provider settings remain the single source of truth for the default: the
// highest-priority enabled provider is the first/default provider.
func nextProviderPriority(providers map[string]interface{}, selectedID string, selected map[string]interface{}) int {
	maxPriority := 0
	for id, raw := range providers {
		if strings.TrimSpace(id) == strings.TrimSpace(selectedID) {
			continue
		}
		if priority := providerSettingsMapPriority(raw); priority > maxPriority {
			maxPriority = priority
		}
	}
	if current := providerSettingsMapPriority(selected); current > maxPriority {
		return current
	}
	return maxPriority + 1
}

func providerSettingsMapPriority(raw interface{}) int {
	provider, ok := raw.(map[string]interface{})
	if !ok {
		return 0
	}
	for _, key := range []string{"priority", "order"} {
		switch value := provider[key].(type) {
		case int:
			return value
		case float64:
			return int(value)
		case string:
			if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
				return parsed
			}
		}
	}
	return 0
}

// setOrDeleteStringSetting implements the set or delete string setting operation.
func setOrDeleteStringSetting(settings map[string]interface{}, key string, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		delete(settings, key)
		return
	}
	settings[key] = value
}

// providerEndpointSettingsMap implements the provider endpoint settings map operation.
func providerEndpointSettingsMap(endpoint ProviderEndpointConfig) map[string]interface{} {
	out := make(map[string]interface{})
	if endpoint.Type != "" {
		out["type"] = endpoint.Type
	}
	if endpoint.BaseURL != "" {
		out["baseURL"] = endpoint.BaseURL
	}
	if endpoint.OpenAIAPI != "" {
		out["openAIAPI"] = endpoint.OpenAIAPI
	}
	if endpoint.ToolCallParser != "" {
		out["toolCallParser"] = endpoint.ToolCallParser
	}
	if len(endpoint.ChatTemplateKwargs) > 0 {
		out["chatTemplateKwargs"] = endpoint.ChatTemplateKwargs
	}
	if endpoint.ConversationDisplay != "" {
		out["conversationDisplay"] = endpoint.ConversationDisplay
	}
	if endpoint.Auth != "" {
		out["auth"] = endpoint.Auth
	}
	if endpoint.OAuthProvider != "" {
		out["oauthProvider"] = endpoint.OAuthProvider
	}
	if endpoint.OAuthTokenEnv != "" {
		out["oauthTokenEnv"] = endpoint.OAuthTokenEnv
	}
	if endpoint.OAuthTokenPath != "" {
		out["oauthTokenPath"] = endpoint.OAuthTokenPath
	}
	if endpoint.Enabled != nil {
		out["enabled"] = *endpoint.Enabled
	}
	if endpoint.Priority != 0 {
		out["priority"] = endpoint.Priority
	}
	if endpoint.Local {
		out["local"] = true
	}
	return out
}

// saveProviderAPIKeyToUserSettings stores provider secrets in the user settings file.
func saveProviderAPIKeyToUserSettings(providerID string, apiKey string) error {
	settingsPath := filepath.Join(defaultConfigHome(), "settings.json")
	if err := ensureDefaultSettings(settingsPath); err != nil {
		return err
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		return fmt.Errorf("read user settings: %w", err)
	}
	settings := make(map[string]interface{})
	if strings.TrimSpace(string(data)) != "" {
		if err := unmarshalJSON(data, &settings); err != nil {
			return fmt.Errorf("parse user settings: %w", err)
		}
	}
	setProviderAPIKeyInSettings(settings, providerID, apiKey)
	return writeSettingsMap(settingsPath, settings)
}

// setProviderAPIKeyInSettings updates providers.<id>.apiKey in a settings map.
func setProviderAPIKeyInSettings(settings map[string]interface{}, providerID string, apiKey string) {
	providerID = strings.TrimSpace(providerID)
	apiKey = strings.TrimSpace(apiKey)
	if providerID == "" || apiKey == "" {
		return
	}
	providers, _ := settings["providers"].(map[string]interface{})
	if providers == nil {
		providers = make(map[string]interface{})
		settings["providers"] = providers
	}
	provider, _ := providers[providerID].(map[string]interface{})
	if provider == nil {
		provider = make(map[string]interface{})
		providers[providerID] = provider
	}
	provider["apiKey"] = apiKey
}

func sameSettingsPath(a string, b string) bool {
	if abs, err := filepath.Abs(a); err == nil {
		a = abs
	}
	if abs, err := filepath.Abs(b); err == nil {
		b = abs
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// SetWebUIInSettings persists runtime API server settings to settings.json while preserving unrelated keys.
func SetWebUIInSettings(configDir string, web WebUIConfig) error {
	settings, settingsPath, err := readSettingsMap(configDir)
	if err != nil {
		return err
	}
	normalized := DefaultWebUIConfig()
	if strings.TrimSpace(web.Host) != "" {
		normalized.Host = strings.TrimSpace(web.Host)
	}
	if web.Port > 0 {
		normalized.Port = web.Port
	}
	if web.ReadHeaderTimeoutMS > 0 {
		normalized.ReadHeaderTimeoutMS = web.ReadHeaderTimeoutMS
	}
	if web.FileTreeDefaultDepth >= 0 {
		normalized.FileTreeDefaultDepth = web.FileTreeDefaultDepth
	}
	if web.FileTreeMaxDepth >= 0 {
		normalized.FileTreeMaxDepth = web.FileTreeMaxDepth
	}
	if normalized.FileTreeMaxDepth < normalized.FileTreeDefaultDepth {
		normalized.FileTreeMaxDepth = normalized.FileTreeDefaultDepth
	}
	if web.ChatHistoryLimit > 0 {
		normalized.ChatHistoryLimit = web.ChatHistoryLimit
	}
	normalized.AutoStartFirecrawlLocal = web.AutoStartFirecrawlLocal
	settings["webUI"] = map[string]interface{}{
		"host":                    normalized.Host,
		"port":                    normalized.Port,
		"readHeaderTimeoutMs":     normalized.ReadHeaderTimeoutMS,
		"fileTreeDefaultDepth":    normalized.FileTreeDefaultDepth,
		"fileTreeMaxDepth":        normalized.FileTreeMaxDepth,
		"chatHistoryLimit":        normalized.ChatHistoryLimit,
		"autoStartFirecrawlLocal": normalized.AutoStartFirecrawlLocal,
	}
	return writeSettingsMap(settingsPath, settings)
}

// SetPermissionModeInSettings persists the active permission mode to
// settings.json while preserving unrelated keys.
func SetPermissionModeInSettings(configDir string, mode PermissionMode) error {
	settings, settingsPath, err := readSettingsMap(configDir)
	if err != nil {
		return err
	}
	settings["permissionMode"] = mode.String()
	return writeSettingsMap(settingsPath, settings)
}

// PlanModeSettingsState describes the persisted and effective planning-mode state.
type PlanModeSettingsState struct {
	Enabled                bool
	PreviousPermissionMode *PermissionMode
	ActivePermissionMode   PermissionMode
	SettingsPath           string
	Changed                bool
}

// SetPlanModeInSettings persists planning mode to settings.json and updates
// permissionMode to read-only while planning is enabled. Disabling restores the
// permission mode that was active before EnterPlanMode.
func SetPlanModeInSettings(configDir string, enabled bool, current PermissionMode) (*PlanModeSettingsState, error) {
	settings, settingsPath, err := readSettingsMap(configDir)
	if err != nil {
		return nil, err
	}

	before, _ := json.Marshal(settings)
	planMode, _ := settings["planMode"].(map[string]interface{})
	if planMode == nil {
		planMode = make(map[string]interface{})
		settings["planMode"] = planMode
	}

	active := current
	var previous *PermissionMode
	if enabled {
		if prev, ok := parsePlanPreviousPermissionMode(planMode); ok {
			previous = &prev
		} else {
			prev := current
			if current == PermissionReadOnly {
				if existing, ok := settings["permissionMode"].(string); ok {
					if parsed, err := ParsePermissionMode(existing); err == nil && parsed != PermissionReadOnly {
						prev = parsed
					}
				}
			}
			previous = &prev
		}
		planMode["enabled"] = true
		planMode["previousPermissionMode"] = previous.String()
		active = PermissionReadOnly
		settings["permissionMode"] = active.String()
	} else {
		if prev, ok := parsePlanPreviousPermissionMode(planMode); ok {
			previous = &prev
			active = prev
		} else {
			active = PermissionDangerFullAccess
		}
		planMode["enabled"] = false
		delete(planMode, "previousPermissionMode")
		settings["permissionMode"] = active.String()
	}

	if err := writeSettingsMap(settingsPath, settings); err != nil {
		return nil, err
	}
	after, _ := json.Marshal(settings)
	return &PlanModeSettingsState{
		Enabled:                enabled,
		PreviousPermissionMode: previous,
		ActivePermissionMode:   active,
		SettingsPath:           settingsPath,
		Changed:                string(before) != string(after),
	}, nil
}

// ReadPlanModeFromSettings reads planning-mode state without mutating settings.
func ReadPlanModeFromSettings(configDir string) (*PlanModeSettingsState, error) {
	settings, settingsPath, err := readSettingsMap(configDir)
	if err != nil {
		return nil, err
	}
	active := PermissionDangerFullAccess
	if raw, ok := settings["permissionMode"].(string); ok {
		if parsed, err := ParsePermissionMode(raw); err == nil {
			active = parsed
		}
	}
	planMode, _ := settings["planMode"].(map[string]interface{})
	enabled, _ := planMode["enabled"].(bool)
	var previous *PermissionMode
	if prev, ok := parsePlanPreviousPermissionMode(planMode); ok {
		previous = &prev
	}
	return &PlanModeSettingsState{
		Enabled:                enabled,
		PreviousPermissionMode: previous,
		ActivePermissionMode:   active,
		SettingsPath:           settingsPath,
		Changed:                false,
	}, nil
}

// readSettingsMap implements the read settings map operation.
func readSettingsMap(configDir string) (map[string]interface{}, string, error) {
	if filepath.Base(configDir) != ".tastecode" {
		configDir = filepath.Join(configDir, ".tastecode")
	}
	settingsPath := filepath.Join(configDir, "settings.json")
	if err := ensureDefaultSettings(settingsPath); err != nil {
		return nil, "", err
	}
	settings := make(map[string]interface{})
	if data, err := os.ReadFile(settingsPath); err == nil && strings.TrimSpace(string(data)) != "" {
		if err := unmarshalJSON(data, &settings); err != nil {
			return nil, "", fmt.Errorf("parse settings: %w", err)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return nil, "", fmt.Errorf("read settings: %w", err)
	}
	return settings, settingsPath, nil
}

// ReadSettingsJSON returns the settings.json path and full formatted JSON,
// creating a default settings file when one does not exist.
func ReadSettingsJSON(configDir string) (string, string, error) {
	if filepath.Base(configDir) != ".tastecode" {
		configDir = filepath.Join(configDir, ".tastecode")
	}
	settingsPath := filepath.Join(configDir, "settings.json")
	if err := ensureDefaultSettings(settingsPath); err != nil {
		return "", "", err
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		return "", "", fmt.Errorf("read settings: %w", err)
	}
	if strings.TrimSpace(string(data)) == "" {
		data = []byte("{}")
	}
	formatted, err := formatSettingsJSON(data)
	if err != nil {
		return "", "", err
	}
	return settingsPath, string(formatted), nil
}

// WriteSettingsJSON validates and writes a complete settings.json document.
func WriteSettingsJSON(configDir string, raw string) (string, string, error) {
	if filepath.Base(configDir) != ".tastecode" {
		configDir = filepath.Join(configDir, ".tastecode")
	}
	settingsPath := filepath.Join(configDir, "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return "", "", fmt.Errorf("create settings dir: %w", err)
	}
	formatted, err := formatSettingsJSON([]byte(raw))
	if err != nil {
		return "", "", err
	}
	if err := os.WriteFile(settingsPath, formatted, 0644); err != nil {
		return "", "", fmt.Errorf("write settings: %w", err)
	}
	return settingsPath, string(formatted), nil
}

// formatSettingsJSON implements the format settings json operation.
func formatSettingsJSON(data []byte) ([]byte, error) {
	var raw interface{}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&raw); err != nil {
		return nil, fmt.Errorf("parse settings: %w", err)
	}
	var trailing interface{}
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("parse settings: multiple JSON values are not allowed")
	}
	if _, ok := raw.(map[string]interface{}); !ok {
		return nil, fmt.Errorf("settings.json must be a JSON object")
	}
	var formatted bytes.Buffer
	if err := json.Indent(&formatted, bytes.TrimSpace(data), "", "  "); err != nil {
		return nil, fmt.Errorf("format settings: %w", err)
	}
	formatted.WriteByte('\n')
	return formatted.Bytes(), nil
}

// writeSettingsMap implements the write settings map operation.
func writeSettingsMap(settingsPath string, settings map[string]interface{}) error {
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(settingsPath, data, 0644); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}
	return nil
}

// parsePlanPreviousPermissionMode implements the parse plan previous permission mode operation.
func parsePlanPreviousPermissionMode(planMode map[string]interface{}) (PermissionMode, bool) {
	if planMode == nil {
		return 0, false
	}
	raw, ok := planMode["previousPermissionMode"].(string)
	if !ok || strings.TrimSpace(raw) == "" {
		return 0, false
	}
	parsed, err := ParsePermissionMode(raw)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

// RuntimePermissionRuleConfig holds permission rule lists.
type RuntimePermissionRuleConfig struct {
	Allow []string `json:"allow,omitempty"`
	Deny  []string `json:"deny,omitempty"`
	Ask   []string `json:"ask,omitempty"`
}

// SandboxConfig holds sandbox settings.
type SandboxConfig struct {
	Enabled               *bool    `json:"enabled,omitempty"`
	NamespaceRestrictions *bool    `json:"namespace_restrictions,omitempty"`
	NetworkIsolation      *bool    `json:"network_isolation,omitempty"`
	FilesystemMode        *string  `json:"filesystem_mode,omitempty"`
	AllowedMounts         []string `json:"allowed_mounts,omitempty"`
}

// ProviderFallbackConfig holds the provider fallback chain.
type ProviderFallbackConfig struct {
	Primary   *string  `json:"primary,omitempty"`
	Fallbacks []string `json:"fallbacks,omitempty"`
}

// ProviderFallbackConfig.IsEmpty reports whether empty for the ProviderFallbackConfig receiver.
func (f *ProviderFallbackConfig) IsEmpty() bool {
	return f.Primary == nil && len(f.Fallbacks) == 0
}

// CompactionConfig holds compaction-related settings.
type CompactionConfig struct {
	InputTokenThreshold  int `json:"input_token_threshold,omitempty"`
	OutputTokenThreshold int `json:"output_token_threshold,omitempty"`
	MaxTokens            int `json:"max_tokens,omitempty"`
}

// CompactionConfig.IsEmpty reports whether empty for the CompactionConfig receiver.
func (c *CompactionConfig) IsEmpty() bool {
	return c.InputTokenThreshold == 0 && c.OutputTokenThreshold == 0 && c.MaxTokens == 0
}

// RuntimeLoopBreakerConfig configures the agent-loop circuit breaker that
// detects repeated actions and intervenes (steering prompt + sampling nudge)
// before hard-stopping a stuck turn. The breaker is enabled by default; a
// parsed config with no "loop_breaker" map (or an absent "enabled" key) yields
// Enabled=true. Set "enabled": false to opt out.
type RuntimeLoopBreakerConfig struct {
	Enabled          bool    `json:"enabled,omitempty"`
	RepeatThreshold  int     `json:"repeat_threshold,omitempty"`
	MaxInterventions int     `json:"max_interventions,omitempty"`
	TempBump         float64 `json:"temp_bump,omitempty"`
	TopPBump         float64 `json:"top_p_bump,omitempty"`
	// Present is true when a "loop_breaker" map was parsed from config. It lets
	// composition roots distinguish "no config" (fall back to the runtime's
	// default-on breaker) from an explicit "enabled": false opt-out.
	Present bool `json:"-"`
}

// HTTPClientConfig holds process-wide API HTTP client settings.
type HTTPClientConfig struct {
	// TimeoutMS maps to net/http Client.Timeout. A value <= 0 leaves streaming requests uncapped.
	TimeoutMS int `json:"timeoutMs,omitempty"`
}

const (
	DefaultWebUIHost                = "127.0.0.1"
	DefaultWebUIPort                = 8765
	DefaultWebUIReadHeaderTimeoutMS = 15000
	DefaultWebUIFileTreeDepth       = 2
	DefaultWebUIFileTreeMaxDepth    = 5
	DefaultWebUIChatHistoryLimit    = 80

	DefaultSessionPersistenceBackend        = "jsonl"
	DefaultSessionPersistenceSQLitePath     = ".tastecode/sessions.sqlite"
	DefaultSessionPersistenceBadgerPath     = ""
	DefaultSessionPersistencePostgresDsnEnv = "TASTECODE_SESSION_DATABASE_URL"

	DefaultMonitorSnapshotIntervalMS = 5000
	DefaultMonitorQueueSize          = 128

	DefaultTailscaleListenPort = DefaultWebUIPort
)

// WebUIConfig holds runtime API server and workspace panel settings.
type WebUIConfig struct {
	Host                    string `json:"host,omitempty"`
	Port                    int    `json:"port,omitempty"`
	ReadHeaderTimeoutMS     int    `json:"readHeaderTimeoutMs,omitempty"`
	FileTreeDefaultDepth    int    `json:"fileTreeDefaultDepth,omitempty"`
	FileTreeMaxDepth        int    `json:"fileTreeMaxDepth,omitempty"`
	ChatHistoryLimit        int    `json:"chatHistoryLimit,omitempty"`
	AutoStartFirecrawlLocal bool   `json:"autoStartFirecrawlLocal,omitempty"`
}

// DefaultWebUIConfig implements the default web ui config operation.
func DefaultWebUIConfig() WebUIConfig {
	return WebUIConfig{
		Host:                 DefaultWebUIHost,
		Port:                 DefaultWebUIPort,
		ReadHeaderTimeoutMS:  DefaultWebUIReadHeaderTimeoutMS,
		FileTreeDefaultDepth: DefaultWebUIFileTreeDepth,
		FileTreeMaxDepth:     DefaultWebUIFileTreeMaxDepth,
		ChatHistoryLimit:     DefaultWebUIChatHistoryLimit,
	}
}

// SessionPersistenceConfig selects the backend used for conversation sessions.
type SessionPersistenceConfig struct {
	Backend        string `json:"backend,omitempty"`
	SQLitePath     string `json:"sqlitePath,omitempty"`
	BadgerPath     string `json:"badgerPath,omitempty"`
	PostgresDsnEnv string `json:"postgresDsnEnv,omitempty"`
}

// DefaultSessionPersistenceConfig implements the default session persistence config operation.
func DefaultSessionPersistenceConfig() SessionPersistenceConfig {
	return SessionPersistenceConfig{
		Backend:        DefaultSessionPersistenceBackend,
		SQLitePath:     DefaultSessionPersistenceSQLitePath,
		BadgerPath:     DefaultSessionPersistenceBadgerPath,
		PostgresDsnEnv: DefaultSessionPersistencePostgresDsnEnv,
	}
}

// SessionPersistenceConfig.NormalizedBackend normalizes d backend for the
// SessionPersistenceConfig receiver.
func (c SessionPersistenceConfig) NormalizedBackend() string {
	backend := strings.ToLower(strings.TrimSpace(c.Backend))
	if backend == "" {
		return DefaultSessionPersistenceBackend
	}
	return backend
}

// MonitorConfig holds runtime-to-coordinator monitor client settings.
type MonitorConfig struct {
	Enabled            bool              `json:"enabled,omitempty"`
	CoordinatorURL     string            `json:"coordinatorURL,omitempty"`
	Token              string            `json:"token,omitempty"`
	RuntimeID          string            `json:"runtimeID,omitempty"`
	Name               string            `json:"name,omitempty"`
	Labels             map[string]string `json:"labels,omitempty"`
	SnapshotIntervalMS int               `json:"snapshotIntervalMs,omitempty"`
	QueueSize          int               `json:"queueSize,omitempty"`
}

// DefaultMonitorConfig implements the default monitor config operation.
func DefaultMonitorConfig() MonitorConfig {
	return MonitorConfig{
		SnapshotIntervalMS: DefaultMonitorSnapshotIntervalMS,
		QueueSize:          DefaultMonitorQueueSize,
	}
}

// TailscaleConfig holds optional embedded tailnet runtime access settings.
type TailscaleConfig struct {
	Enabled         bool                    `json:"enabled,omitempty"`
	Hostname        string                  `json:"hostname,omitempty"`
	StateDir        string                  `json:"stateDir,omitempty"`
	AuthKey         string                  `json:"authKey,omitempty"`
	ClientID        string                  `json:"clientID,omitempty"`
	ClientSecret    string                  `json:"clientSecret,omitempty"`
	Ephemeral       bool                    `json:"ephemeral,omitempty"`
	Tags            []string                `json:"tags,omitempty"`
	ServeRuntimeAPI bool                    `json:"serveRuntimeAPI,omitempty"`
	ServeMonitor    bool                    `json:"serveMonitor,omitempty"`
	ListenPort      int                     `json:"listenPort,omitempty"`
	AllowFunnel     bool                    `json:"allowFunnel,omitempty"`
	AdminAPI        TailscaleAdminAPIConfig `json:"adminAPI,omitempty"`
}

// TailscaleAdminAPIConfig holds optional Tailscale HTTP API credentials.
type TailscaleAdminAPIConfig struct {
	Enabled           bool     `json:"enabled,omitempty"`
	Tailnet           string   `json:"tailnet,omitempty"`
	OAuthClientID     string   `json:"oauthClientID,omitempty"`
	OAuthClientSecret string   `json:"oauthClientSecret,omitempty"`
	APIKey            string   `json:"apiKey,omitempty"`
	Scopes            []string `json:"scopes,omitempty"`
}

// DefaultTailscaleConfig implements the default tailscale config operation.
func DefaultTailscaleConfig() TailscaleConfig {
	return TailscaleConfig{
		Ephemeral:       true,
		Tags:            []string{"tag:tastecode-runtime"},
		ServeRuntimeAPI: true,
		ListenPort:      DefaultTailscaleListenPort,
		AdminAPI: TailscaleAdminAPIConfig{
			Scopes: []string{"all:read"},
		},
	}
}

// TurnEconomyConfig controls interactive chat model-turn reduction behavior.
type TurnEconomyConfig struct {
	Mode string `json:"mode,omitempty"`
}

// PerformanceConfig holds hardware-aware parallelism and runtime efficiency settings.
type PerformanceConfig struct {
	Auto                    *bool             `json:"auto,omitempty"`
	ToolReadParallelism     int               `json:"toolReadParallelism,omitempty"`
	ToolWriteParallelism    int               `json:"toolWriteParallelism,omitempty"`
	SearchParallelism       int               `json:"searchParallelism,omitempty"`
	ExplorerParallelism     int               `json:"explorerParallelism,omitempty"`
	AgentLaneParallelism    int               `json:"agentLaneParallelism,omitempty"`
	MCPParallelismPerServer int               `json:"mcpParallelismPerServer,omitempty"`
	TurnEconomy             TurnEconomyConfig `json:"turnEconomy,omitempty"`
}

// KnowledgeGraphEmbeddingConfig configures optional semantic embeddings for the local graph.
type KnowledgeGraphEmbeddingConfig struct {
	Enabled    bool
	Provider   string
	Model      string
	BaseURL    string
	Dimensions int
}

// KnowledgeGraphConfig holds code graph indexing and retrieval settings.
type KnowledgeGraphConfig struct {
	Enabled          *bool
	AutoBuild        bool
	AutoUpdate       bool
	StorageDir       string
	MaxImpactDepth   int
	MaxContextFiles  int
	MaxContextTokens int
	Languages        []string
	Embeddings       KnowledgeGraphEmbeddingConfig
}

// ModelCapabilityOverride configures provider/capability metadata for a custom model.
type ModelCapabilityOverride struct {
	Provider     string
	Capabilities []string
}

// ProviderEndpointConfig configures a named LLM provider endpoint used by
// multi-provider agent routing. Type accepts provider names such as
// anthropic, openai, openai-compatible, lmstudio, vmlx, vllm, chatgpt, codex, xai, and dashscope.
type ProviderEndpointConfig struct {
	Type                string
	BaseURL             string
	OpenAIAPI           string
	ToolCallParser      string
	APIKey              string
	ConversationDisplay string
	Auth                string
	OAuthProvider       string
	OAuthTokenEnv       string
	OAuthTokenPath      string
	Enabled             *bool
	Priority            int
	Local               bool

	// ChatTemplateKwargs is an optional map of chat_template_kwargs forwarded to
	// OpenAI-compatible providers (primarily vLLM) so the server-side Jinja2 chat
	// template renders correctly. Common keys include "enable_thinking" and
	// "force_nonempty_content". Keys with non-string values are dropped during
	// normalization so the field remains JSON-marshallable.
	ChatTemplateKwargs map[string]interface{}
}

// ModelRegistryEntryConfig configures one named model entry for agent routing.
type ModelRegistryEntryConfig struct {
	Provider             string
	Model                string
	Capabilities         []string
	Responsibilities     []string
	Quality              int
	Speed                int
	Cost                 int
	ContextWindow        uint32
	CompactContextWindow uint32
	MaxOutputTokens      uint32
	Enabled              *bool
}

// AgentModelRoutingConfig controls responsibility-aware model routing.
type AgentModelRoutingConfig struct {
	Enabled               bool
	DefaultProfile        string
	LocalFirst            bool
	FallbackPolicy        string
	MaxFallbacks          int
	HealthCacheTTLSeconds int
	Responsibilities      map[string][]string
}

// RuntimeAuthConfig configures server-side authentication enforced by managed services such as the Web UI.
type RuntimeAuthConfig struct {
	Required  bool                       `json:"required,omitempty"`
	Providers RuntimeAuthProvidersConfig `json:"providers,omitempty"`
}

// RuntimeAuthProvidersConfig groups supported managed authentication providers.
type RuntimeAuthProvidersConfig struct {
	Clerk ClerkAuthConfig `json:"clerk,omitempty"`
}

// ClerkAuthConfig configures Clerk JWT verification for managed auth.
type ClerkAuthConfig struct {
	Enabled                 bool     `json:"enabled,omitempty"`
	Issuer                  string   `json:"issuer,omitempty"`
	JWKSURL                 string   `json:"jwksURL,omitempty"`
	Audience                string   `json:"audience,omitempty"`
	ClientIDs               []string `json:"clientIDs,omitempty"`
	KeyCacheTTLSeconds      int      `json:"keyCacheTTLSeconds,omitempty"`
	AllowedClockSkewSeconds int      `json:"allowedClockSkewSeconds,omitempty"`
}

// RuntimeFeatureConfig holds parsed feature-specific views from the merged config.
type RuntimeFeatureConfig struct {
	Hooks               RuntimeHookConfig
	Plugins             RuntimePluginConfig
	MCPProviders        RuntimeMCPProviderConfig
	Mcp                 McpConfigCollection
	Lsp                 LspConfigCollection
	OAuth               *OAuthConfig
	Model               *string
	SystemPrompt        *string
	Temperature         *float64
	TopP                *float64
	FrequencyPenalty    *float64
	PresencePenalty     *float64
	StopSequences       []string
	LoopBreaker         RuntimeLoopBreakerConfig
	BaseURL             *string
	DefaultProvider     *string
	OpenAIAPI           string
	APIKey              string
	ConversationDisplay string
	Auth                string
	AuthConfig          RuntimeAuthConfig `json:"auth,omitempty"`
	OAuthProvider       string
	OAuthTokenEnv       string
	OAuthTokenPath      string
	ModelCapabilities   map[string]ModelCapabilityOverride
	Providers           map[string]ProviderEndpointConfig
	Models              map[string]ModelRegistryEntryConfig
	AgentModelRouting   AgentModelRoutingConfig
	Compaction          CompactionConfig
	HTTPClient          HTTPClientConfig
	WebUI               WebUIConfig
	SessionPersistence  SessionPersistenceConfig
	Monitor             MonitorConfig
	Tailscale           TailscaleConfig
	Performance         PerformanceConfig
	KnowledgeGraph      KnowledgeGraphConfig
	PlanMode            PlanModeConfig
	MaxIterations       int
	Aliases             map[string]string
	PermissionMode      *PermissionMode
	PermissionRules     RuntimePermissionRuleConfig
	Sandbox             SandboxConfig
	ProviderFallbacks   ProviderFallbackConfig
	TrustedRoots        []string
}

// PlanModeConfig stores the worktree-local planning mode override.
type PlanModeConfig struct {
	Enabled                bool
	PreviousPermissionMode *PermissionMode
}

// LspServerConfig configures a language server used by the lsp tool.
type LspServerConfig struct {
	Language     string   `json:"language"`
	Command      string   `json:"command"`
	Args         []string `json:"args,omitempty"`
	RootPath     string   `json:"rootPath,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
	Disabled     bool     `json:"disabled,omitempty"`
}

// LspConfigCollection holds configured LSP servers keyed by language.
type LspConfigCollection struct {
	Servers map[string]LspServerConfig
}

// ConfigEntry represents a discovered config file.
type ConfigEntry struct {
	Source ConfigSource `json:"-"`
	Path   string       `json:"path"`
}

// RuntimeConfig is the fully merged runtime configuration.
type RuntimeConfig struct {
	Merged        map[string]interface{}
	LoadedEntries []ConfigEntry
	FeatureConfig RuntimeFeatureConfig
}

// Validate checks that the config has required fields.
func (c *RuntimeConfig) Validate() error {
	if c.FeatureConfig.PermissionMode == nil {
		// Default to full access unless the user explicitly selects a stricter mode.
		mode := PermissionDangerFullAccess
		c.FeatureConfig.PermissionMode = &mode
	}
	if c.FeatureConfig.AuthConfig.Providers.Clerk.KeyCacheTTLSeconds <= 0 {
		c.FeatureConfig.AuthConfig.Providers.Clerk.KeyCacheTTLSeconds = 3600
	}
	if c.FeatureConfig.AuthConfig.Providers.Clerk.AllowedClockSkewSeconds <= 0 {
		c.FeatureConfig.AuthConfig.Providers.Clerk.AllowedClockSkewSeconds = 60
	}
	mode := strings.ToLower(strings.TrimSpace(c.FeatureConfig.Performance.TurnEconomy.Mode))
	if mode != "" {
		switch mode {
		case "off", "conservative", "balanced", "aggressive":
			c.FeatureConfig.Performance.TurnEconomy.Mode = mode
		default:
			return fmt.Errorf("performance.turnEconomy.mode must be one of: off, conservative, balanced, aggressive")
		}
	}
	for id, model := range c.FeatureConfig.Models {
		field := "models." + strings.TrimSpace(id) + ".compactContextWindow"
		if model.CompactContextWindow > 0 && model.ContextWindow > 0 && model.CompactContextWindow > model.ContextWindow {
			return fmt.Errorf("%s must be <= contextWindow (%d > %d)", field, model.CompactContextWindow, model.ContextWindow)
		}
	}
	return nil
}

// Get returns a value from the merged config by key.
func (c *RuntimeConfig) Get(key string) interface{} {
	if c.Merged == nil {
		return nil
	}
	return c.Merged[key]
}

// AsJSON returns the full merged config as an interface{}.
func (c *RuntimeConfig) AsJSON() map[string]interface{} {
	if c.Merged == nil {
		return make(map[string]interface{})
	}
	return c.Merged
}

// --- ConfigLoader ---

// ConfigLoader discovers and merges configuration files.
type ConfigLoader struct {
	Cwd        string
	ConfigHome string
}

// NewConfigLoader creates a loader for the given working directory and config home.
func NewConfigLoader(cwd, configHome string) *ConfigLoader {
	return &ConfigLoader{
		Cwd:        cwd,
		ConfigHome: configHome,
	}
}

// DefaultFor returns a ConfigLoader with default paths based on cwd.
func (l *ConfigLoader) DefaultFor(cwd string) *ConfigLoader {
	l.Cwd = cwd
	l.ConfigHome = defaultConfigHome()
	return l
}

// Discover returns the list of config file entries to load, in precedence order.
func (l *ConfigLoader) Discover() []ConfigEntry {
	entries := []ConfigEntry{
		{Source: ConfigSourceUser, Path: filepath.Join(filepath.Dir(l.ConfigHome), ".tastecode.json")},
		{Source: ConfigSourceUser, Path: filepath.Join(l.ConfigHome, "settings.json")},
		{Source: ConfigSourceProject, Path: filepath.Join(l.Cwd, ".tastecode.json")},
		{Source: ConfigSourceProject, Path: goRuntimeConfigPath(l.Cwd)},
		{Source: ConfigSourceProject, Path: filepath.Join(l.Cwd, ".tastecode", "settings.json")},
		{Source: ConfigSourceLocal, Path: filepath.Join(l.Cwd, ".tastecode", "settings.local.json")},
	}

	var result []ConfigEntry
	for _, e := range entries {
		if _, err := os.Stat(e.Path); err == nil {
			result = append(result, e)
		}
	}
	return result
}

// Load discovers and merges all config files into a RuntimeConfig.
func (l *ConfigLoader) Load() (*RuntimeConfig, error) {
	merged := make(map[string]interface{})
	var entries []ConfigEntry
	mcpServers := make(map[string]ScopedMcpServerConfig)
	lspServers := make(map[string]LspServerConfig)

	for _, entry := range l.Discover() {
		data, err := os.ReadFile(entry.Path)
		if err != nil {
			continue
		}
		if len(data) == 0 || strings.TrimSpace(string(data)) == "" {
			entries = append(entries, entry)
			continue
		}

		var parsed map[string]interface{}
		if err := unmarshalJSON(data, &parsed); err != nil {
			return nil, fmt.Errorf("parse %s: %w", entry.Path, err)
		}

		deepMerge(merged, parsed)

		// Merge MCP servers from this scope
		if serversRaw, ok := parsed["mcpServers"]; ok {
			if servers, ok := serversRaw.(map[string]interface{}); ok {
				for name, val := range servers {
					cfg := parseMcpServerConfig(name, val, entry.Path)
					mcpServers[name] = ScopedMcpServerConfig{
						Scope:  entry.Source,
						Config: cfg,
					}
				}
			}
		}

		if serversRaw, ok := parsed["lspServers"]; ok {
			if servers, ok := serversRaw.(map[string]interface{}); ok {
				for language, val := range servers {
					lspServers[language] = parseLspServerConfig(language, val)
				}
			}
		}

		entries = append(entries, entry)
	}

	if err := applyUserLLMSettings(merged, filepath.Join(l.ConfigHome, "settings.json")); err != nil {
		return nil, err
	}

	if envParsed, err := runtimeConfigFromProcessEnv(); err != nil {
		return nil, err
	} else {
		deepMerge(merged, envParsed)
	}

	featureConfig := RuntimeFeatureConfig{
		Mcp: McpConfigCollection{Servers: mcpServers},
		Lsp: LspConfigCollection{Servers: lspServers},
	}

	// Parse model from merged config
	if modelRaw, ok := merged["model"]; ok {
		if s, ok := modelRaw.(string); ok && s != "" {
			featureConfig.Model = &s
		}
	}

	// Parse aliases
	if aliasesRaw, ok := merged["aliases"]; ok {
		if aliases, ok := aliasesRaw.(map[string]interface{}); ok {
			featureConfig.Aliases = make(map[string]string)
			for k, v := range aliases {
				if s, ok := v.(string); ok {
					featureConfig.Aliases[k] = s
				}
			}
		}
	}

	// Parse system prompt
	if sysPromptRaw, ok := merged["systemPrompt"]; ok {
		if s, ok := sysPromptRaw.(string); ok && s != "" {
			featureConfig.SystemPrompt = &s
		}
	}

	// Parse temperature
	if tempRaw, ok := merged["temperature"]; ok {
		if f, ok := tempRaw.(float64); ok {
			featureConfig.Temperature = &f
		}
	}

	// Parse sampling parameters that counteract repetition.
	if topPRaw, ok := merged["top_p"]; ok {
		if f, ok := topPRaw.(float64); ok {
			featureConfig.TopP = &f
		}
	}
	if freqRaw, ok := merged["frequency_penalty"]; ok {
		if f, ok := freqRaw.(float64); ok {
			featureConfig.FrequencyPenalty = &f
		}
	}
	if presRaw, ok := merged["presence_penalty"]; ok {
		if f, ok := presRaw.(float64); ok {
			featureConfig.PresencePenalty = &f
		}
	}
	if stopRaw, ok := merged["stop_sequences"]; ok {
		if arr, ok := stopRaw.([]interface{}); ok {
			seqs := make([]string, 0, len(arr))
			for _, v := range arr {
				if s, ok := v.(string); ok && s != "" {
					seqs = append(seqs, s)
				}
			}
			if len(seqs) > 0 {
				featureConfig.StopSequences = seqs
			}
		}
	}
	if lbRaw, ok := merged["loop_breaker"]; ok {
		if lbMap, ok := lbRaw.(map[string]interface{}); ok {
			featureConfig.LoopBreaker = parseRuntimeLoopBreakerConfig(lbMap)
		}
	}

	// Parse base URL
	if baseURLRaw, ok := merged["baseURL"]; ok {
		if s, ok := baseURLRaw.(string); ok && s != "" {
			featureConfig.BaseURL = &s
		}
	}

	// Parse default provider
	if dpRaw, ok := merged["defaultProvider"]; ok {
		if s, ok := dpRaw.(string); ok && s != "" {
			featureConfig.DefaultProvider = &s
		}
	}
	featureConfig.OpenAIAPI = firstStringValue(merged, "openAIAPI", "openaiAPI", "openai_api", "api")
	featureConfig.APIKey = firstStringValue(merged, "apiKey", "api_key")
	featureConfig.ConversationDisplay = firstStringValue(merged, "conversationDisplay", "conversation_display", "chatDisplay", "chat_display")
	if auth, ok := merged["auth"].(string); ok {
		featureConfig.Auth = strings.TrimSpace(auth)
	} else if authConfig, ok := merged["auth"].(map[string]interface{}); ok {
		featureConfig.AuthConfig = parseRuntimeAuthConfig(authConfig)
	} else if auth, ok := merged["authMode"].(string); ok {
		featureConfig.Auth = strings.TrimSpace(auth)
	} else if auth, ok := merged["auth_mode"].(string); ok {
		featureConfig.Auth = strings.TrimSpace(auth)
	}
	if oauthProvider, ok := merged["oauthProvider"].(string); ok {
		featureConfig.OAuthProvider = strings.TrimSpace(oauthProvider)
	} else if oauthProvider, ok := merged["oauth_provider"].(string); ok {
		featureConfig.OAuthProvider = strings.TrimSpace(oauthProvider)
	}
	if oauthTokenEnv, ok := merged["oauthTokenEnv"].(string); ok {
		featureConfig.OAuthTokenEnv = strings.TrimSpace(oauthTokenEnv)
	} else if oauthTokenEnv, ok := merged["oauth_token_env"].(string); ok {
		featureConfig.OAuthTokenEnv = strings.TrimSpace(oauthTokenEnv)
	}
	if oauthTokenPath, ok := merged["oauthTokenPath"].(string); ok {
		featureConfig.OAuthTokenPath = strings.TrimSpace(oauthTokenPath)
	} else if oauthTokenPath, ok := merged["oauth_token_path"].(string); ok {
		featureConfig.OAuthTokenPath = strings.TrimSpace(oauthTokenPath)
	}

	if capsRaw, ok := merged["modelCapabilities"]; ok {
		featureConfig.ModelCapabilities = parseModelCapabilityOverrides(capsRaw)
	}
	if providersRaw, ok := merged["providers"]; ok {
		if providers, ok := providersRaw.(map[string]interface{}); ok {
			featureConfig.Providers = parseProviderEndpointConfigs(providers)
		}
	}
	if modelsRaw, ok := merged["models"]; ok {
		if models, ok := modelsRaw.(map[string]interface{}); ok {
			featureConfig.Models = parseModelRegistryEntryConfigs(models)
		}
	}
	if routingRaw, ok := merged["agentModelRouting"]; ok {
		if routing, ok := routingRaw.(map[string]interface{}); ok {
			featureConfig.AgentModelRouting = parseAgentModelRoutingConfig(routing)
		}
	}

	// Parse runtime iteration cap. A missing or non-positive value means the runtime default maximum.
	if maxIterationsRaw, ok := merged["maxIterations"]; ok {
		if n, ok := maxIterationsRaw.(float64); ok {
			featureConfig.MaxIterations = int(n)
		}
	}

	// Parse compaction settings
	if compRaw, ok := merged["compaction"]; ok {
		if comp, ok := compRaw.(map[string]interface{}); ok {
			var cfg CompactionConfig
			if it, ok := comp["input_token_threshold"].(float64); ok {
				cfg.InputTokenThreshold = int(it)
			}
			if ot, ok := comp["output_token_threshold"].(float64); ok {
				cfg.OutputTokenThreshold = int(ot)
			}
			if mt, ok := comp["max_tokens"].(float64); ok {
				cfg.MaxTokens = int(mt)
			}
			featureConfig.Compaction = cfg
		}
	}

	// Parse HTTP client settings. timeoutMs maps directly to http.Client.Timeout;
	// 0 or missing means no whole-request timeout so SSE streams can run to completion.
	if httpClientRaw, ok := merged["httpClient"]; ok {
		if httpClient, ok := httpClientRaw.(map[string]interface{}); ok {
			var cfg HTTPClientConfig
			if timeoutMs, ok := httpClient["timeoutMs"].(float64); ok {
				cfg.TimeoutMS = int(timeoutMs)
			} else if timeoutMs, ok := httpClient["timeout_ms"].(float64); ok {
				cfg.TimeoutMS = int(timeoutMs)
			}
			featureConfig.HTTPClient = cfg
		}
	}

	featureConfig.WebUI = DefaultWebUIConfig()
	featureConfig.SessionPersistence = DefaultSessionPersistenceConfig()
	featureConfig.Monitor = DefaultMonitorConfig()
	featureConfig.Tailscale = DefaultTailscaleConfig()
	if webRaw, ok := merged["webUI"]; ok {
		if web, ok := webRaw.(map[string]interface{}); ok {
			cfg := featureConfig.WebUI
			if host, ok := web["host"].(string); ok && strings.TrimSpace(host) != "" {
				cfg.Host = strings.TrimSpace(host)
			}
			if n, ok := web["port"].(float64); ok && n > 0 {
				cfg.Port = int(n)
			}
			if n, ok := web["readHeaderTimeoutMs"].(float64); ok && n > 0 {
				cfg.ReadHeaderTimeoutMS = int(n)
			}
			if n, ok := web["read_header_timeout_ms"].(float64); ok && n > 0 {
				cfg.ReadHeaderTimeoutMS = int(n)
			}
			if n, ok := web["fileTreeDefaultDepth"].(float64); ok && n >= 0 {
				cfg.FileTreeDefaultDepth = int(n)
			}
			if n, ok := web["fileTreeMaxDepth"].(float64); ok && n >= 0 {
				cfg.FileTreeMaxDepth = int(n)
			}
			if n, ok := web["chatHistoryLimit"].(float64); ok && n > 0 {
				cfg.ChatHistoryLimit = int(n)
			}
			if enabled, ok := web["autoStartFirecrawlLocal"].(bool); ok {
				cfg.AutoStartFirecrawlLocal = enabled
			}
			if cfg.FileTreeMaxDepth < cfg.FileTreeDefaultDepth {
				cfg.FileTreeMaxDepth = cfg.FileTreeDefaultDepth
			}
			featureConfig.WebUI = cfg
		}
	}
	if persistenceRaw, ok := merged["sessionPersistence"]; ok {
		if persistence, ok := persistenceRaw.(map[string]interface{}); ok {
			cfg := featureConfig.SessionPersistence
			if backend := firstStringValue(persistence, "backend"); backend != "" {
				cfg.Backend = strings.ToLower(backend)
			}
			if path := firstStringValue(persistence, "sqlitePath", "sqlite_path"); path != "" {
				cfg.SQLitePath = path
			}
			if path := firstStringValue(persistence, "badgerPath", "badger_path"); path != "" {
				cfg.BadgerPath = path
			}
			if env := firstStringValue(persistence, "postgresDsnEnv", "postgresDSNEnv", "postgres_dsn_env"); env != "" {
				cfg.PostgresDsnEnv = env
			}
			featureConfig.SessionPersistence = cfg
		}
	}

	if monitorRaw, ok := merged["monitor"]; ok {
		if monitor, ok := monitorRaw.(map[string]interface{}); ok {
			cfg := featureConfig.Monitor
			if enabled, ok := monitor["enabled"].(bool); ok {
				cfg.Enabled = enabled
			}
			if coordinatorURL := firstStringValue(monitor, "coordinatorURL", "coordinator_url"); coordinatorURL != "" {
				cfg.CoordinatorURL = coordinatorURL
			}
			if token := firstStringValue(monitor, "token"); token != "" {
				cfg.Token = token
			}
			if runtimeID := firstStringValue(monitor, "runtimeID", "runtime_id"); runtimeID != "" {
				cfg.RuntimeID = runtimeID
			}
			if name := firstStringValue(monitor, "name"); name != "" {
				cfg.Name = name
			}
			if labelsRaw, ok := monitor["labels"].(map[string]interface{}); ok {
				cfg.Labels = map[string]string{}
				for key, value := range labelsRaw {
					if s, ok := value.(string); ok {
						cfg.Labels[key] = s
					}
				}
			}
			if n, ok := firstNumberMapValue(monitor, "snapshotIntervalMs", "snapshot_interval_ms"); ok && n > 0 {
				cfg.SnapshotIntervalMS = int(n)
			}
			if n, ok := firstNumberMapValue(monitor, "queueSize", "queue_size"); ok && n > 0 {
				cfg.QueueSize = int(n)
			}
			featureConfig.Monitor = cfg
		}
	}
	if tailscaleRaw, ok := merged["tailscale"]; ok {
		if tailscale, ok := tailscaleRaw.(map[string]interface{}); ok {
			featureConfig.Tailscale = parseTailscaleConfig(tailscale)
		}
	}
	applyTailscaleEnvOverrides(&featureConfig.Tailscale)

	// Parse performance settings. A zero parallelism value delegates to
	// hardware-aware defaults computed by the runtime.
	if perfRaw, ok := merged["performance"]; ok {
		if perf, ok := perfRaw.(map[string]interface{}); ok {
			cfg := featureConfig.Performance
			if auto, ok := perf["auto"].(bool); ok {
				cfg.Auto = &auto
			}
			if n, ok := perf["toolReadParallelism"].(float64); ok {
				cfg.ToolReadParallelism = int(n)
			}
			if n, ok := perf["toolWriteParallelism"].(float64); ok {
				cfg.ToolWriteParallelism = int(n)
			}
			if n, ok := perf["searchParallelism"].(float64); ok {
				cfg.SearchParallelism = int(n)
			}
			if n, ok := perf["explorerParallelism"].(float64); ok {
				cfg.ExplorerParallelism = int(n)
			}
			if n, ok := perf["agentLaneParallelism"].(float64); ok {
				cfg.AgentLaneParallelism = int(n)
			}
			if n, ok := perf["mcpParallelismPerServer"].(float64); ok {
				cfg.MCPParallelismPerServer = int(n)
			}
			if turnEconomyRaw, ok := perf["turnEconomy"]; ok {
				if turnEconomy, ok := turnEconomyRaw.(map[string]interface{}); ok {
					if mode, ok := turnEconomy["mode"].(string); ok {
						cfg.TurnEconomy.Mode = strings.TrimSpace(mode)
					}
				}
			}
			featureConfig.Performance = cfg
		}
	}

	if kgRaw, ok := merged["knowledgeGraph"]; ok {
		if kg, ok := kgRaw.(map[string]interface{}); ok {
			featureConfig.KnowledgeGraph = parseKnowledgeGraphConfig(kg)
		}
	}

	// Parse permission mode
	if permModeRaw, ok := merged["permissionMode"]; ok {
		if s, ok := permModeRaw.(string); ok {
			mode, err := ParsePermissionMode(s)
			if err == nil {
				featureConfig.PermissionMode = &mode
			}
		}
	} else if permsRaw, ok := merged["permissions"]; ok {
		if perms, ok := permsRaw.(map[string]interface{}); ok {
			if defaultModeRaw, ok := perms["defaultMode"]; ok {
				if s, ok := defaultModeRaw.(string); ok {
					mode, err := ParsePermissionMode(s)
					if err == nil {
						featureConfig.PermissionMode = &mode
					}
				}
			}
		}
	}

	if planRaw, ok := merged["planMode"]; ok {
		if plan, ok := planRaw.(map[string]interface{}); ok {
			var planMode PlanModeConfig
			if enabled, ok := plan["enabled"].(bool); ok {
				planMode.Enabled = enabled
			}
			if previousRaw, ok := plan["previousPermissionMode"].(string); ok {
				if previous, err := ParsePermissionMode(previousRaw); err == nil {
					planMode.PreviousPermissionMode = &previous
				}
			}
			featureConfig.PlanMode = planMode
		}
	}

	// Parse permission rules
	if permsRaw, ok := merged["permissions"]; ok {
		if perms, ok := permsRaw.(map[string]interface{}); ok {
			featureConfig.PermissionRules = parsePermissionRules(perms)
		}
	}

	// Parse hooks
	if hooksRaw, ok := merged["hooks"]; ok {
		if hooks, ok := hooksRaw.(map[string]interface{}); ok {
			featureConfig.Hooks = parseHooks(hooks)
		}
	}

	// Parse plugins
	if pluginsRaw, ok := merged["plugins"]; ok {
		if plugins, ok := pluginsRaw.(map[string]interface{}); ok {
			featureConfig.Plugins = parsePluginConfig(plugins)
		}
	} else if enabledPluginsRaw, ok := merged["enabledPlugins"]; ok {
		if ep, ok := enabledPluginsRaw.(map[string]interface{}); ok {
			enabled := make(map[string]bool)
			for k, v := range ep {
				if b, ok := v.(bool); ok {
					enabled[k] = b
				}
			}
			featureConfig.Plugins.EnabledPlugins = enabled
		}
	}

	// Parse MCP provider state
	if providersRaw, ok := merged["mcpProviders"]; ok {
		if providers, ok := providersRaw.(map[string]interface{}); ok {
			featureConfig.MCPProviders = parseMCPProviderConfig(providers)
		}
	}

	// Parse sandbox
	if sandboxRaw, ok := merged["sandbox"]; ok {
		if sb, ok := sandboxRaw.(map[string]interface{}); ok {
			featureConfig.Sandbox = parseSandboxConfig(sb)
		}
	}

	// Parse provider fallbacks
	if pfRaw, ok := merged["providerFallbacks"]; ok {
		if pf, ok := pfRaw.(map[string]interface{}); ok {
			featureConfig.ProviderFallbacks = parseProviderFallbacks(pf)
		}
	}

	// Parse trusted roots
	if trRaw, ok := merged["trustedRoots"]; ok {
		if tr, ok := trRaw.([]interface{}); ok {
			for _, v := range tr {
				if s, ok := v.(string); ok {
					featureConfig.TrustedRoots = append(featureConfig.TrustedRoots, s)
				}
			}
		}
	}

	return &RuntimeConfig{
		Merged:        merged,
		LoadedEntries: entries,
		FeatureConfig: featureConfig,
	}, nil
}

// --- Helper parsing functions ---

func goRuntimeConfigPath(cwd string) string {
	if filepath.Base(cwd) == "go" {
		return filepath.Join(cwd, "config.json")
	}
	return filepath.Join(cwd, "go", "config.json")
}

func applyUserLLMSettings(merged map[string]interface{}, settingsPath string) error {
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read user LLM settings: %w", err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return nil
	}
	if strings.TrimSpace(string(data)) == strings.TrimSpace(DefaultSettingsJSON) {
		return nil
	}
	userSettings := map[string]interface{}{}
	if err := unmarshalJSON(data, &userSettings); err != nil {
		return fmt.Errorf("parse user LLM settings: %w", err)
	}
	for _, key := range []string{"defaultProvider", "model", "baseURL", "openAIAPI", "conversationDisplay", "apiKey", "auth", "oauthProvider", "oauthTokenEnv", "oauthTokenPath"} {
		if value, ok := userSettings[key].(string); ok && strings.TrimSpace(value) != "" {
			merged[key] = strings.TrimSpace(value)
		}
	}
	for _, key := range []string{"providers", "models", "agentModelRouting"} {
		if section, ok := userSettings[key].(map[string]interface{}); ok && len(section) > 0 {
			merged[key] = cloneInterfaceMap(section)
		}
	}
	return nil
}

func cloneInterfaceMap(input map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(input))
	for key, value := range input {
		if nested, ok := value.(map[string]interface{}); ok {
			out[key] = cloneInterfaceMap(nested)
			continue
		}
		out[key] = value
	}
	return out
}

func parseMcpServerConfig(name string, val interface{}, path string) McpServerConfig {
	obj, ok := val.(map[string]interface{})
	if !ok {
		return nil
	}

	serverType, _ := obj["type"].(string)
	if serverType == "" {
		if _, hasURL := obj["url"]; hasURL {
			serverType = "http"
		} else {
			serverType = "stdio"
		}
	}

	switch serverType {
	case "stdio":
		cmd, _ := obj["command"].(string)
		argsRaw, _ := obj["args"].([]interface{})
		var args []string
		for _, a := range argsRaw {
			if s, ok := a.(string); ok {
				args = append(args, s)
			}
		}
		envRaw, _ := obj["env"].(map[string]interface{})
		env := make(map[string]string)
		for k, v := range envRaw {
			if s, ok := v.(string); ok {
				env[k] = s
			}
		}
		return McpStdioServerConfig{
			Command: cmd,
			Args:    args,
			Env:     env,
		}

	case "sse", "http":
		url, _ := obj["url"].(string)
		headersRaw, _ := obj["headers"].(map[string]interface{})
		headers := make(map[string]string)
		for k, v := range headersRaw {
			if s, ok := v.(string); ok {
				headers[k] = s
			}
		}
		var helper *string
		if h, ok := obj["headers_helper"].(string); ok && h != "" {
			helper = &h
		}
		return McpRemoteServerConfig{
			Transport:     serverType,
			URL:           url,
			Headers:       headers,
			HeadersHelper: helper,
			OAuth:         parseMcpOAuthConfig(obj["oauth"]),
		}

	case "ws":
		url, _ := obj["url"].(string)
		headersRaw, _ := obj["headers"].(map[string]interface{})
		headers := make(map[string]string)
		for k, v := range headersRaw {
			if s, ok := v.(string); ok {
				headers[k] = s
			}
		}
		var helper *string
		if h, ok := obj["headers_helper"].(string); ok && h != "" {
			helper = &h
		}
		return McpWebSocketServerConfig{
			URL:           url,
			Headers:       headers,
			HeadersHelper: helper,
		}

	case "sdk":
		n, _ := obj["name"].(string)
		return McpSdkServerConfig{Name: n}

	case "claudeai-proxy":
		u, _ := obj["url"].(string)
		id, _ := obj["id"].(string)
		return McpManagedProxyServerConfig{URL: u, ID: id}

	default:
		return nil
	}
}

// parseMcpOAuthConfig implements the parse mcp o auth config operation.
func parseMcpOAuthConfig(raw interface{}) *McpOAuthConfig {
	obj, ok := raw.(map[string]interface{})
	if !ok {
		return nil
	}
	cfg := &McpOAuthConfig{}
	if clientID, ok := firstMcpStringValue(obj, "client_id", "clientId"); ok {
		cfg.ClientID = &clientID
	}
	if clientSecret, ok := firstMcpStringValue(obj, "client_secret", "clientSecret"); ok {
		cfg.ClientSecret = &clientSecret
	}
	if port, ok := firstMcpUint16Value(obj, "callback_port", "callbackPort"); ok {
		cfg.CallbackPort = &port
	}
	if metadataURL, ok := firstMcpStringValue(obj, "auth_server_metadata_url", "authServerMetadataUrl", "authServerMetadataURL"); ok {
		cfg.AuthServerMetadataURL = &metadataURL
	}
	if xaa, ok := firstMcpBoolValue(obj, "xaa", "XAA"); ok {
		cfg.XAA = &xaa
	}
	if cfg.ClientID == nil && cfg.ClientSecret == nil && cfg.CallbackPort == nil && cfg.AuthServerMetadataURL == nil && cfg.XAA == nil {
		return nil
	}
	return cfg
}

// firstMcpStringValue implements the first mcp string value operation.
func firstMcpStringValue(obj map[string]interface{}, keys ...string) (string, bool) {
	for _, key := range keys {
		if value, ok := obj[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value), true
		}
	}
	return "", false
}

// firstMcpUint16Value implements the first mcp uint 16 value operation.
func firstMcpUint16Value(obj map[string]interface{}, keys ...string) (uint16, bool) {
	for _, key := range keys {
		switch value := obj[key].(type) {
		case float64:
			if value > 0 && value <= 65535 {
				return uint16(value), true
			}
		case int:
			if value > 0 && value <= 65535 {
				return uint16(value), true
			}
		}
	}
	return 0, false
}

// firstMcpBoolValue implements the first mcp bool value operation.
func firstMcpBoolValue(obj map[string]interface{}, keys ...string) (bool, bool) {
	for _, key := range keys {
		if value, ok := obj[key].(bool); ok {
			return value, true
		}
	}
	return false, false
}

// parseLspServerConfig implements the parse lsp server config operation.
func parseLspServerConfig(language string, val interface{}) LspServerConfig {
	cfg := LspServerConfig{Language: language}
	obj, ok := val.(map[string]interface{})
	if !ok {
		return cfg
	}

	if lang, ok := obj["language"].(string); ok && lang != "" {
		cfg.Language = lang
	}
	if command, ok := obj["command"].(string); ok {
		cfg.Command = command
	}
	if rootPath, ok := obj["rootPath"].(string); ok {
		cfg.RootPath = rootPath
	} else if rootPath, ok := obj["root_path"].(string); ok {
		cfg.RootPath = rootPath
	}
	if disabled, ok := obj["disabled"].(bool); ok {
		cfg.Disabled = disabled
	}
	if args, ok := obj["args"].([]interface{}); ok {
		for _, arg := range args {
			if s, ok := arg.(string); ok {
				cfg.Args = append(cfg.Args, s)
			}
		}
	}
	if capabilities, ok := obj["capabilities"].([]interface{}); ok {
		for _, capability := range capabilities {
			if s, ok := capability.(string); ok {
				cfg.Capabilities = append(cfg.Capabilities, s)
			}
		}
	}
	return cfg
}

// parseKnowledgeGraphConfig implements the parse knowledge graph config operation.
func parseKnowledgeGraphConfig(kg map[string]interface{}) KnowledgeGraphConfig {
	var cfg KnowledgeGraphConfig
	if enabled, ok := kg["enabled"].(bool); ok {
		cfg.Enabled = &enabled
	}
	if autoBuild, ok := kg["autoBuild"].(bool); ok {
		cfg.AutoBuild = autoBuild
	}
	if autoUpdate, ok := kg["autoUpdate"].(bool); ok {
		cfg.AutoUpdate = autoUpdate
	}
	if storageDir, ok := kg["storageDir"].(string); ok {
		cfg.StorageDir = strings.TrimSpace(storageDir)
	}
	if n, ok := kg["maxImpactDepth"].(float64); ok {
		cfg.MaxImpactDepth = int(n)
	}
	if n, ok := kg["maxContextFiles"].(float64); ok {
		cfg.MaxContextFiles = int(n)
	}
	if n, ok := kg["maxContextTokens"].(float64); ok {
		cfg.MaxContextTokens = int(n)
	}
	if raw, ok := kg["languages"].([]interface{}); ok {
		cfg.Languages = parseStringList(raw)
	}
	if raw, ok := kg["embeddings"].(map[string]interface{}); ok {
		cfg.Embeddings = parseKnowledgeGraphEmbeddingConfig(raw)
	}
	return cfg
}

// parseKnowledgeGraphEmbeddingConfig implements the parse knowledge graph embedding config operation.
func parseKnowledgeGraphEmbeddingConfig(raw map[string]interface{}) KnowledgeGraphEmbeddingConfig {
	var cfg KnowledgeGraphEmbeddingConfig
	if enabled, ok := raw["enabled"].(bool); ok {
		cfg.Enabled = enabled
	}
	if provider, ok := raw["provider"].(string); ok {
		cfg.Provider = strings.TrimSpace(provider)
	}
	if model, ok := raw["model"].(string); ok {
		cfg.Model = strings.TrimSpace(model)
	}
	if baseURL, ok := raw["base_url"].(string); ok {
		cfg.BaseURL = strings.TrimSpace(baseURL)
	}
	if baseURL, ok := raw["baseUrl"].(string); ok {
		cfg.BaseURL = strings.TrimSpace(baseURL)
	}
	if cfg.BaseURL == "" {
		if baseURL, ok := raw["baseURL"].(string); ok {
			cfg.BaseURL = strings.TrimSpace(baseURL)
		}
	}
	if n, ok := raw["dimensions"].(float64); ok {
		cfg.Dimensions = int(n)
	}
	return cfg
}

// parseRuntimeLoopBreakerConfig implements the parse runtime loop breaker config operation.
// The breaker is enabled by default: when the "enabled" key is absent the parsed
// config reports Enabled=true, matching the default-on behaviour of the runtime
// constructor. Callers opt out by setting "enabled": false explicitly.
func parseRuntimeLoopBreakerConfig(raw map[string]interface{}) RuntimeLoopBreakerConfig {
	var cfg RuntimeLoopBreakerConfig
	cfg.Present = true
	if enabled, ok := raw["enabled"].(bool); ok {
		cfg.Enabled = enabled
	} else {
		// Absent key → default on (consistent with NewWithDependencies).
		cfg.Enabled = true
	}
	if n, ok := raw["repeat_threshold"].(float64); ok {
		cfg.RepeatThreshold = int(n)
	}
	if n, ok := raw["max_interventions"].(float64); ok {
		cfg.MaxInterventions = int(n)
	}
	if f, ok := raw["temp_bump"].(float64); ok {
		cfg.TempBump = f
	}
	if f, ok := raw["top_p_bump"].(float64); ok {
		cfg.TopPBump = f
	}
	return cfg
}

// parseModelCapabilityOverrides implements the parse model capability overrides operation.
func parseModelCapabilityOverrides(raw interface{}) map[string]ModelCapabilityOverride {
	models, ok := raw.(map[string]interface{})
	if !ok {
		return nil
	}
	overrides := make(map[string]ModelCapabilityOverride)
	for model, value := range models {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		var override ModelCapabilityOverride
		switch typed := value.(type) {
		case []interface{}:
			override.Capabilities = parseStringList(typed)
		case string:
			override.Capabilities = []string{strings.TrimSpace(typed)}
		case map[string]interface{}:
			if provider, ok := typed["provider"].(string); ok {
				override.Provider = strings.TrimSpace(provider)
			}
			if caps, ok := typed["capabilities"].([]interface{}); ok {
				override.Capabilities = parseStringList(caps)
			} else if cap, ok := typed["capability"].(string); ok {
				override.Capabilities = []string{strings.TrimSpace(cap)}
			}
		}
		if override.Provider == "" && len(override.Capabilities) == 0 {
			continue
		}
		overrides[model] = override
	}
	if len(overrides) == 0 {
		return nil
	}
	return overrides
}

// parseProviderEndpointConfigs implements the parse provider endpoint configs operation.
func parseProviderEndpointConfigs(raw map[string]interface{}) map[string]ProviderEndpointConfig {
	providers := make(map[string]ProviderEndpointConfig)
	for id, value := range raw {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		obj, ok := value.(map[string]interface{})
		if !ok {
			continue
		}
		var cfg ProviderEndpointConfig
		if typ, ok := obj["type"].(string); ok {
			cfg.Type = strings.TrimSpace(typ)
		}
		if baseURL, ok := obj["baseURL"].(string); ok {
			cfg.BaseURL = strings.TrimSpace(baseURL)
		} else if baseURL, ok := obj["baseUrl"].(string); ok {
			cfg.BaseURL = strings.TrimSpace(baseURL)
		} else if baseURL, ok := obj["base_url"].(string); ok {
			cfg.BaseURL = strings.TrimSpace(baseURL)
		}
		cfg.OpenAIAPI = firstStringValue(obj, "openAIAPI", "openaiAPI", "openai_api", "api")
		cfg.ToolCallParser = firstStringValue(obj, "toolCallParser", "tool_call_parser")
		if kwargs, ok := firstStringKeyedMapValue(obj, "chatTemplateKwargs", "chat_template_kwargs"); ok && len(kwargs) > 0 {
			cfg.ChatTemplateKwargs = kwargs
		}
		cfg.APIKey = firstStringValue(obj, "apiKey", "api_key")
		cfg.ConversationDisplay = firstStringValue(obj, "conversationDisplay", "conversation_display", "chatDisplay", "chat_display")
		if auth, ok := obj["auth"].(string); ok {
			cfg.Auth = strings.TrimSpace(auth)
		} else if auth, ok := obj["authMode"].(string); ok {
			cfg.Auth = strings.TrimSpace(auth)
		} else if auth, ok := obj["auth_mode"].(string); ok {
			cfg.Auth = strings.TrimSpace(auth)
		}
		if oauthProvider, ok := obj["oauthProvider"].(string); ok {
			cfg.OAuthProvider = strings.TrimSpace(oauthProvider)
		} else if oauthProvider, ok := obj["oauth_provider"].(string); ok {
			cfg.OAuthProvider = strings.TrimSpace(oauthProvider)
		}
		if oauthTokenEnv, ok := obj["oauthTokenEnv"].(string); ok {
			cfg.OAuthTokenEnv = strings.TrimSpace(oauthTokenEnv)
		} else if oauthTokenEnv, ok := obj["oauth_token_env"].(string); ok {
			cfg.OAuthTokenEnv = strings.TrimSpace(oauthTokenEnv)
		}
		if oauthTokenPath, ok := obj["oauthTokenPath"].(string); ok {
			cfg.OAuthTokenPath = strings.TrimSpace(oauthTokenPath)
		} else if oauthTokenPath, ok := obj["oauth_token_path"].(string); ok {
			cfg.OAuthTokenPath = strings.TrimSpace(oauthTokenPath)
		}
		if enabled, ok := obj["enabled"].(bool); ok {
			cfg.Enabled = &enabled
		}
		if priority, ok := obj["priority"].(float64); ok {
			cfg.Priority = int(priority)
		}
		if local, ok := obj["local"].(bool); ok {
			cfg.Local = local
		}
		providers[id] = cfg
	}
	if len(providers) == 0 {
		return nil
	}
	return providers
}

// parseModelRegistryEntryConfigs implements the parse model registry entry configs operation.
func parseModelRegistryEntryConfigs(raw map[string]interface{}) map[string]ModelRegistryEntryConfig {
	models := make(map[string]ModelRegistryEntryConfig)
	for id, value := range raw {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		obj, ok := value.(map[string]interface{})
		if !ok {
			continue
		}
		var cfg ModelRegistryEntryConfig
		if provider, ok := obj["provider"].(string); ok {
			cfg.Provider = strings.TrimSpace(provider)
		}
		if model, ok := obj["model"].(string); ok {
			cfg.Model = strings.TrimSpace(model)
		}
		if caps, ok := obj["capabilities"].([]interface{}); ok {
			cfg.Capabilities = parseStringList(caps)
		}
		if responsibilities, ok := obj["responsibilities"].([]interface{}); ok {
			cfg.Responsibilities = parseStringList(responsibilities)
		}
		if quality, ok := obj["quality"].(float64); ok {
			cfg.Quality = int(quality)
		}
		if speed, ok := obj["speed"].(float64); ok {
			cfg.Speed = int(speed)
		}
		if cost, ok := obj["cost"].(float64); ok {
			cfg.Cost = int(cost)
		}
		if contextWindow, ok := firstNumberMapValue(obj,
			"contextWindow",
			"context_window",
			"maxContextWindow",
			"max_context_window",
			"maximumContextWindow",
			"maximum_context_window",
			"maximumContextSize",
			"maximum_context_size",
		); ok {
			cfg.ContextWindow = uint32(contextWindow)
		}
		if compactContextWindow, ok := firstNumberMapValue(obj,
			"compactContextWindow",
			"compact_context_window",
			"effectiveContextWindow",
			"effective_context_window",
		); ok {
			cfg.CompactContextWindow = uint32(compactContextWindow)
		}
		if maxOutputTokens, ok := firstNumberMapValue(obj, "maxOutputTokens", "max_output_tokens"); ok {
			cfg.MaxOutputTokens = uint32(maxOutputTokens)
		}
		if enabled, ok := obj["enabled"].(bool); ok {
			cfg.Enabled = &enabled
		}
		models[id] = cfg
	}
	if len(models) == 0 {
		return nil
	}
	return models
}

// parseAgentModelRoutingConfig implements the parse agent model routing config operation.
func parseAgentModelRoutingConfig(raw map[string]interface{}) AgentModelRoutingConfig {
	var cfg AgentModelRoutingConfig
	if enabled, ok := raw["enabled"].(bool); ok {
		cfg.Enabled = enabled
	}
	if defaultProfile, ok := raw["defaultProfile"].(string); ok {
		cfg.DefaultProfile = strings.TrimSpace(defaultProfile)
	} else if defaultProfile, ok := raw["default_profile"].(string); ok {
		cfg.DefaultProfile = strings.TrimSpace(defaultProfile)
	}
	if localFirst, ok := raw["localFirst"].(bool); ok {
		cfg.LocalFirst = localFirst
	} else if localFirst, ok := raw["local_first"].(bool); ok {
		cfg.LocalFirst = localFirst
	}
	if fallbackPolicy, ok := raw["fallbackPolicy"].(string); ok {
		cfg.FallbackPolicy = strings.TrimSpace(fallbackPolicy)
	} else if fallbackPolicy, ok := raw["fallback_policy"].(string); ok {
		cfg.FallbackPolicy = strings.TrimSpace(fallbackPolicy)
	}
	if maxFallbacks, ok := raw["maxFallbacks"].(float64); ok {
		cfg.MaxFallbacks = int(maxFallbacks)
	} else if maxFallbacks, ok := raw["max_fallbacks"].(float64); ok {
		cfg.MaxFallbacks = int(maxFallbacks)
	}
	if ttl, ok := raw["healthCacheTTLSeconds"].(float64); ok {
		cfg.HealthCacheTTLSeconds = int(ttl)
	} else if ttl, ok := raw["health_cache_ttl_seconds"].(float64); ok {
		cfg.HealthCacheTTLSeconds = int(ttl)
	}
	if responsibilities, ok := raw["responsibilities"].(map[string]interface{}); ok {
		cfg.Responsibilities = make(map[string][]string)
		for responsibility, value := range responsibilities {
			responsibility = strings.TrimSpace(responsibility)
			if responsibility == "" {
				continue
			}
			switch typed := value.(type) {
			case []interface{}:
				cfg.Responsibilities[responsibility] = parseStringList(typed)
			case string:
				if model := strings.TrimSpace(typed); model != "" {
					cfg.Responsibilities[responsibility] = []string{model}
				}
			}
		}
		if len(cfg.Responsibilities) == 0 {
			cfg.Responsibilities = nil
		}
	}
	return cfg
}

// runtimeConfigFromProcessEnv maps process environment variables onto runtime config keys.
func runtimeConfigFromProcessEnv() (map[string]interface{}, error) {
	values := make(map[string]string)
	for _, item := range os.Environ() {
		parts := strings.SplitN(item, "=", 2)
		if len(parts) == 2 {
			values[parts[0]] = parts[1]
		}
	}
	return runtimeConfigFromEnvMap(values)
}

// runtimeConfigFromEnvMap maps process variables to the JSON config schema.
func runtimeConfigFromEnvMap(values map[string]string) (map[string]interface{}, error) {
	out := make(map[string]interface{})
	setStringEnv(out, values, "permissionMode", "TASTECODE_PERMISSION_MODE")
	setIntEnv(out, values, "maxIterations", "TASTECODE_MAX_ITERATIONS")
	setNestedStringEnv(out, values, []string{"webUI", "host"}, "TASTECODE_WEBUI_HOST")
	setNestedIntEnv(out, values, []string{"webUI", "port"}, "TASTECODE_WEBUI_PORT")
	setNestedStringEnv(out, values, []string{"sessionPersistence", "backend"}, "TASTECODE_SESSION_PERSISTENCE_BACKEND")
	setNestedStringEnv(out, values, []string{"sessionPersistence", "sqlitePath"}, "TASTECODE_SESSION_PERSISTENCE_SQLITE_PATH")
	setNestedStringEnv(out, values, []string{"sessionPersistence", "badgerPath"}, "TASTECODE_SESSION_PERSISTENCE_BADGER_PATH")
	setNestedStringEnv(out, values, []string{"sessionPersistence", "postgresDsnEnv"}, "TASTECODE_SESSION_PERSISTENCE_POSTGRES_DSN_ENV")
	setNestedBoolEnv(out, values, []string{"agentModelRouting", "enabled"}, "TASTECODE_AGENT_MODEL_ROUTING_ENABLED")
	setNestedStringEnv(out, values, []string{"agentModelRouting", "defaultProfile"}, "TASTECODE_AGENT_MODEL_ROUTING_DEFAULT_PROFILE")
	setNestedBoolEnv(out, values, []string{"agentModelRouting", "localFirst"}, "TASTECODE_AGENT_MODEL_ROUTING_LOCAL_FIRST")
	setNestedStringEnv(out, values, []string{"agentModelRouting", "fallbackPolicy"}, "TASTECODE_AGENT_MODEL_ROUTING_FALLBACK_POLICY")
	setNestedIntEnv(out, values, []string{"agentModelRouting", "maxFallbacks"}, "TASTECODE_AGENT_MODEL_ROUTING_MAX_FALLBACKS")
	setNestedIntEnv(out, values, []string{"agentModelRouting", "healthCacheTTLSeconds"}, "TASTECODE_AGENT_MODEL_ROUTING_HEALTH_CACHE_TTL_SECONDS")
	setAgentModelRoutingResponsibilitiesEnv(out, values)
	setNestedBoolEnv(out, values, []string{"monitor", "enabled"}, "TASTECODE_MONITOR_ENABLED")
	setNestedStringEnv(out, values, []string{"monitor", "coordinatorURL"}, "TASTECODE_MONITOR_COORDINATOR_URL")
	setNestedStringEnv(out, values, []string{"monitor", "token"}, "TASTECODE_MONITOR_TOKEN")
	setNestedBoolEnv(out, values, []string{"tailscale", "enabled"}, "TASTECODE_TAILSCALE_ENABLED")
	setNestedStringEnv(out, values, []string{"tailscale", "authKey"}, "TASTECODE_TAILSCALE_AUTHKEY")
	return out, nil
}

func setStringEnv(target map[string]interface{}, values map[string]string, key, envKey string) {
	if value := strings.TrimSpace(values[envKey]); value != "" {
		target[key] = value
	}
}

func setIntEnv(target map[string]interface{}, values map[string]string, key, envKey string) {
	if value := strings.TrimSpace(values[envKey]); value != "" {
		if n, err := strconv.Atoi(value); err == nil {
			target[key] = float64(n)
		}
	}
}

func setNestedStringEnv(target map[string]interface{}, values map[string]string, path []string, envKey string) {
	if value := strings.TrimSpace(values[envKey]); value != "" {
		setNestedValue(target, path, value)
	}
}

func setNestedIntEnv(target map[string]interface{}, values map[string]string, path []string, envKey string) {
	if value := strings.TrimSpace(values[envKey]); value != "" {
		if n, err := strconv.Atoi(value); err == nil {
			setNestedValue(target, path, float64(n))
		}
	}
}

func setNestedBoolEnv(target map[string]interface{}, values map[string]string, path []string, envKey string) {
	if value := strings.TrimSpace(values[envKey]); value != "" {
		switch strings.ToLower(value) {
		case "1", "true", "yes", "on":
			setNestedValue(target, path, true)
		case "0", "false", "no", "off":
			setNestedValue(target, path, false)
		}
	}
}

func setNestedValue(target map[string]interface{}, path []string, value interface{}) {
	if len(path) == 0 {
		return
	}
	current := target
	for _, part := range path[:len(path)-1] {
		next, ok := current[part].(map[string]interface{})
		if !ok {
			next = make(map[string]interface{})
			current[part] = next
		}
		current = next
	}
	current[path[len(path)-1]] = value
}

func setAgentModelRoutingResponsibilitiesEnv(target map[string]interface{}, values map[string]string) {
	for envKey, raw := range values {
		if !strings.HasPrefix(envKey, "TASTECODE_AGENT_MODEL_ROUTING_RESPONSIBILITY_") {
			continue
		}
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		responsibility := strings.TrimPrefix(envKey, "TASTECODE_AGENT_MODEL_ROUTING_RESPONSIBILITY_")
		responsibility = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(responsibility), "_", "-"))
		if responsibility == "" {
			continue
		}
		models := splitEnvList(value)
		if len(models) == 0 {
			continue
		}
		path := []string{"agentModelRouting", "responsibilities", responsibility}
		items := make([]interface{}, 0, len(models))
		for _, model := range models {
			items = append(items, model)
		}
		setNestedValue(target, path, items)
	}
}

func splitEnvList(value string) []string {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == ' '
	})
	seen := map[string]bool{}
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field == "" || seen[field] {
			continue
		}
		seen[field] = true
		out = append(out, field)
	}
	return out
}

// parseTailscaleConfig implements the parse tailscale config operation.
func parseTailscaleConfig(raw map[string]interface{}) TailscaleConfig {
	cfg := DefaultTailscaleConfig()
	if enabled, ok := firstBoolMapValue(raw, "enabled"); ok {
		cfg.Enabled = enabled
	}
	if hostname := firstStringValue(raw, "hostname", "hostName", "host_name"); hostname != "" {
		cfg.Hostname = hostname
	}
	if stateDir := firstStringValue(raw, "stateDir", "state_dir"); stateDir != "" {
		cfg.StateDir = stateDir
	}
	if authKey := firstStringValue(raw, "authKey", "auth_key"); authKey != "" {
		cfg.AuthKey = authKey
	}
	if clientID := firstStringValue(raw, "clientID", "clientId", "client_id"); clientID != "" {
		cfg.ClientID = clientID
	}
	if clientSecret := firstStringValue(raw, "clientSecret", "client_secret"); clientSecret != "" {
		cfg.ClientSecret = clientSecret
	}
	if ephemeral, ok := firstBoolMapValue(raw, "ephemeral"); ok {
		cfg.Ephemeral = ephemeral
	}
	if tags, ok := firstStringSliceMapValue(raw, "tags", "advertiseTags", "advertise_tags"); ok {
		cfg.Tags = cleanStringSlice(tags)
	}
	if serveRuntimeAPI, ok := firstBoolMapValue(raw, "serveRuntimeAPI", "serveRuntimeApi", "serve_runtime_api"); ok {
		cfg.ServeRuntimeAPI = serveRuntimeAPI
	}
	if serveMonitor, ok := firstBoolMapValue(raw, "serveMonitor", "serve_monitor"); ok {
		cfg.ServeMonitor = serveMonitor
	}
	if n, ok := firstNumberMapValue(raw, "listenPort", "listen_port", "port"); ok && n > 0 {
		cfg.ListenPort = int(n)
	}
	if allowFunnel, ok := firstBoolMapValue(raw, "allowFunnel", "allow_funnel"); ok {
		cfg.AllowFunnel = allowFunnel
	}
	if adminRaw, ok := raw["adminAPI"].(map[string]interface{}); ok {
		cfg.AdminAPI = parseTailscaleAdminAPIConfig(adminRaw, cfg.AdminAPI)
	} else if adminRaw, ok := raw["adminApi"].(map[string]interface{}); ok {
		cfg.AdminAPI = parseTailscaleAdminAPIConfig(adminRaw, cfg.AdminAPI)
	} else if adminRaw, ok := raw["admin_api"].(map[string]interface{}); ok {
		cfg.AdminAPI = parseTailscaleAdminAPIConfig(adminRaw, cfg.AdminAPI)
	}
	return cfg
}

// parseTailscaleAdminAPIConfig implements the parse tailscale admin api config operation.
func parseTailscaleAdminAPIConfig(raw map[string]interface{}, cfg TailscaleAdminAPIConfig) TailscaleAdminAPIConfig {
	if enabled, ok := firstBoolMapValue(raw, "enabled"); ok {
		cfg.Enabled = enabled
	}
	if tailnet := firstStringValue(raw, "tailnet"); tailnet != "" {
		cfg.Tailnet = tailnet
	}
	if clientID := firstStringValue(raw, "oauthClientID", "oauthClientId", "oauth_client_id"); clientID != "" {
		cfg.OAuthClientID = clientID
	}
	if clientSecret := firstStringValue(raw, "oauthClientSecret", "oauth_client_secret"); clientSecret != "" {
		cfg.OAuthClientSecret = clientSecret
	}
	if apiKey := firstStringValue(raw, "apiKey", "api_key"); apiKey != "" {
		cfg.APIKey = apiKey
	}
	if scopes, ok := firstStringSliceMapValue(raw, "scopes"); ok {
		cfg.Scopes = cleanStringSlice(scopes)
	}
	return cfg
}

// applyTailscaleEnvOverrides implements the apply tailscale env overrides operation.
func applyTailscaleEnvOverrides(cfg *TailscaleConfig) {
	if cfg == nil {
		return
	}
	if enabled, ok := envBool("TASTECODE_TAILSCALE_ENABLED"); ok {
		cfg.Enabled = enabled
	}
	if value := strings.TrimSpace(os.Getenv("TASTECODE_TAILSCALE_HOSTNAME")); value != "" {
		cfg.Hostname = value
	}
	if value := strings.TrimSpace(os.Getenv("TASTECODE_TAILSCALE_STATE_DIR")); value != "" {
		cfg.StateDir = value
	}
	if value := strings.TrimSpace(os.Getenv("TASTECODE_TAILSCALE_AUTHKEY")); value != "" {
		cfg.AuthKey = value
	}
	if value := strings.TrimSpace(os.Getenv("TASTECODE_TAILSCALE_CLIENT_ID")); value != "" {
		cfg.ClientID = value
	}
	if value := strings.TrimSpace(os.Getenv("TASTECODE_TAILSCALE_CLIENT_SECRET")); value != "" {
		cfg.ClientSecret = value
	}
	if value := strings.TrimSpace(os.Getenv("TASTECODE_TAILSCALE_TAILNET")); value != "" {
		cfg.AdminAPI.Tailnet = value
	}
	if value := strings.TrimSpace(os.Getenv("TASTECODE_TAILSCALE_OAUTH_CLIENT_ID")); value != "" {
		cfg.AdminAPI.OAuthClientID = value
	}
	if value := strings.TrimSpace(os.Getenv("TASTECODE_TAILSCALE_OAUTH_CLIENT_SECRET")); value != "" {
		cfg.AdminAPI.OAuthClientSecret = value
	}
	if value := strings.TrimSpace(os.Getenv("TASTECODE_TAILSCALE_API_KEY")); value != "" {
		cfg.AdminAPI.APIKey = value
	}
	if enabled, ok := envBool("TASTECODE_TAILSCALE_ALLOW_FUNNEL"); ok {
		cfg.AllowFunnel = enabled
	}
}

// envBool implements the env bool operation.
func envBool(key string) (bool, bool) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return false, false
	}
	switch strings.ToLower(value) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return false, false
	}
}

// cleanStringSlice implements the clean string slice operation.
func cleanStringSlice(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}

// parseStringList implements the parse string list operation.
func parseStringList(raw []interface{}) []string {
	seen := map[string]bool{}
	var values []string
	for _, item := range raw {
		value, ok := item.(string)
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		values = append(values, value)
	}
	return values
}

// parseHooks implements the parse hooks operation.
func parseHooks(hooks map[string]interface{}) RuntimeHookConfig {
	var cfg RuntimeHookConfig
	for _, key := range []string{"pre_tool_use", "PreToolUse"} {
		if raw, ok := hooks[key]; ok {
			if arr, ok := raw.([]interface{}); ok {
				for _, v := range arr {
					if s, ok := v.(string); ok {
						cfg.PreToolUse = append(cfg.PreToolUse, s)
					}
				}
			}
		}
	}
	for _, key := range []string{"post_tool_use", "PostToolUse"} {
		if raw, ok := hooks[key]; ok {
			if arr, ok := raw.([]interface{}); ok {
				for _, v := range arr {
					if s, ok := v.(string); ok {
						cfg.PostToolUse = append(cfg.PostToolUse, s)
					}
				}
			}
		}
	}
	for _, key := range []string{"post_tool_use_failure", "PostToolUseFailure"} {
		if raw, ok := hooks[key]; ok {
			if arr, ok := raw.([]interface{}); ok {
				for _, v := range arr {
					if s, ok := v.(string); ok {
						cfg.PostToolUseFailure = append(cfg.PostToolUseFailure, s)
					}
				}
			}
		}
	}
	return cfg
}

// parsePermissionRules implements the parse permission rules operation.
func parsePermissionRules(perms map[string]interface{}) RuntimePermissionRuleConfig {
	var cfg RuntimePermissionRuleConfig
	for _, key := range []string{"allow"} {
		if raw, ok := perms[key]; ok {
			if arr, ok := raw.([]interface{}); ok {
				for _, v := range arr {
					if s, ok := v.(string); ok {
						cfg.Allow = append(cfg.Allow, s)
					}
				}
			}
		}
	}
	for _, key := range []string{"deny"} {
		if raw, ok := perms[key]; ok {
			if arr, ok := raw.([]interface{}); ok {
				for _, v := range arr {
					if s, ok := v.(string); ok {
						cfg.Deny = append(cfg.Deny, s)
					}
				}
			}
		}
	}
	for _, key := range []string{"ask"} {
		if raw, ok := perms[key]; ok {
			if arr, ok := raw.([]interface{}); ok {
				for _, v := range arr {
					if s, ok := v.(string); ok {
						cfg.Ask = append(cfg.Ask, s)
					}
				}
			}
		}
	}
	return cfg
}

// parsePluginConfig implements the parse plugin config operation.
func parsePluginConfig(plugins map[string]interface{}) RuntimePluginConfig {
	var cfg RuntimePluginConfig
	if enabledRaw, ok := plugins["enabled"]; ok {
		if ep, ok := enabledRaw.(map[string]interface{}); ok {
			cfg.EnabledPlugins = make(map[string]bool)
			for k, v := range ep {
				if b, ok := v.(bool); ok {
					cfg.EnabledPlugins[k] = b
				}
			}
		}
	}
	if extRaw, ok := firstMapValue(plugins, "externalDirectories", "external_directories"); ok {
		if arr, ok := extRaw.([]interface{}); ok {
			for _, v := range arr {
				if s, ok := v.(string); ok {
					cfg.ExternalDirectories = append(cfg.ExternalDirectories, s)
				}
			}
		}
	}
	if ir, ok := firstStringMapValue(plugins, "installRoot", "install_root"); ok && ir != "" {
		cfg.InstallRoot = &ir
	}
	if rp, ok := firstStringMapValue(plugins, "registryPath", "registry_path"); ok && rp != "" {
		cfg.RegistryPath = &rp
	}
	if br, ok := firstStringMapValue(plugins, "bundledRoot", "bundled_root"); ok && br != "" {
		cfg.BundledRoot = &br
	}
	if mot, ok := firstMapValue(plugins, "maxOutputTokens", "max_output_tokens"); ok {
		switch v := mot.(type) {
		case float64:
			if v > 0 {
				n := uint32(v)
				cfg.MaxOutputTokens = &n
			}
		case int:
			if v > 0 {
				n := uint32(v)
				cfg.MaxOutputTokens = &n
			}
		}
	}
	return cfg
}

// parseMCPProviderConfig implements the parse mcp provider config operation.
func parseMCPProviderConfig(providers map[string]interface{}) RuntimeMCPProviderConfig {
	var cfg RuntimeMCPProviderConfig
	if enabledRaw, ok := firstMapValue(providers, "enabled", "state"); ok {
		if ep, ok := enabledRaw.(map[string]interface{}); ok {
			cfg.EnabledProviders = make(map[string]bool)
			for k, v := range ep {
				if b, ok := v.(bool); ok {
					cfg.EnabledProviders[k] = b
				}
			}
		}
	}
	if installedRaw, ok := providers["installed"]; ok {
		if installed, ok := installedRaw.(map[string]interface{}); ok {
			cfg.InstalledProviders = make(map[string]RuntimeMCPInstalledProvider)
			for id, raw := range installed {
				item, ok := raw.(map[string]interface{})
				if !ok {
					continue
				}
				cfg.InstalledProviders[id] = RuntimeMCPInstalledProvider{
					Origin:      firstStringValue(item, "origin"),
					DisplayName: firstStringValue(item, "displayName", "display_name"),
					Description: firstStringValue(item, "description"),
					SourceURL:   firstStringValue(item, "sourceUrl", "source_url"),
					Homepage:    firstStringValue(item, "homepage"),
					ServerKey:   firstStringValue(item, "serverKey", "server_key"),
				}
			}
		}
	}
	if approvalRaw, ok := providers["approvalPolicies"]; ok {
		if policies, ok := approvalRaw.(map[string]interface{}); ok {
			cfg.ApprovalPolicies = make(map[string]string)
			for id, raw := range policies {
				if value, ok := raw.(string); ok {
					cfg.ApprovalPolicies[id] = NormalizeMCPProviderApprovalPolicy(value)
				}
			}
		}
	}
	return cfg
}

// firstMapValue implements the first map value operation.
func firstMapValue(values map[string]interface{}, keys ...string) (interface{}, bool) {
	for _, key := range keys {
		if value, ok := values[key]; ok {
			return value, true
		}
	}
	return nil, false
}

// firstNumberMapValue implements the first number map value operation.
func firstNumberMapValue(values map[string]interface{}, keys ...string) (float64, bool) {
	value, ok := firstMapValue(values, keys...)
	if !ok {
		return 0, false
	}
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint64:
		return float64(v), true
	default:
		return 0, false
	}
}

// firstStringMapValue implements the first string map value operation.
func firstStringMapValue(values map[string]interface{}, keys ...string) (string, bool) {
	value, ok := firstMapValue(values, keys...)
	if !ok {
		return "", false
	}
	s, ok := value.(string)
	return s, ok
}

// firstStringValue implements the first string value operation.
func firstStringValue(values map[string]interface{}, keys ...string) string {
	value, ok := firstStringMapValue(values, keys...)
	if !ok {
		return ""
	}
	return strings.TrimSpace(value)
}

// firstBoolMapValue implements the first bool map value operation.
func firstBoolMapValue(values map[string]interface{}, keys ...string) (bool, bool) {
	value, ok := firstMapValue(values, keys...)
	if !ok {
		return false, false
	}
	b, ok := value.(bool)
	return b, ok
}

// firstStringSliceMapValue implements the first string slice map value operation.
func firstStringSliceMapValue(values map[string]interface{}, keys ...string) ([]string, bool) {
	value, ok := firstMapValue(values, keys...)
	if !ok {
		return nil, false
	}
	switch v := value.(type) {
	case []string:
		return append([]string{}, v...), true
	case []interface{}:
		result := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				result = append(result, s)
			}
		}
		return result, true
	default:
		return nil, false
	}
}

// firstStringKeyedMapValue returns the first non-nil map value for the given keys,
// coerced to map[string]interface{}. This is used for chat_template_kwargs, which
// vLLM expects as a flat JSON object with string keys (e.g. {"enable_thinking": true}).
// Nested non-string-keyed maps are normalized; values that cannot be represented as
// map[string]interface{} (including deeply nested non-string-keyed entries) are dropped.
func firstStringKeyedMapValue(values map[string]interface{}, keys ...string) (map[string]interface{}, bool) {
	value, ok := firstMapValue(values, keys...)
	if !ok {
		return nil, false
	}
	coerced, ok := normalizeStringKeyedMap(value)
	if !ok {
		return nil, false
	}
	return coerced, true
}

// normalizeStringKeyedMap recursively coerces a map to map[string]interface{},
// so the result stays JSON-marshallable when round-tripped through settings.json.
func normalizeStringKeyedMap(value interface{}) (map[string]interface{}, bool) {
	switch v := value.(type) {
	case map[string]interface{}: // also covers map[string]any (type alias)
		out := make(map[string]interface{}, len(v))
		for k, val := range v {
			out[k] = normalizeStringKeyedValue(val)
		}
		return out, true
	default:
		// JSON decodes objects as map[string]interface{}; scalars/arrays are not a
		// valid chat_template_kwargs shape, so reject them.
		return nil, false
	}
}

// normalizeStringKeyedValue recursively normalizes nested map values so the whole
// chat_template_kwargs object is JSON-marshallable.
func normalizeStringKeyedValue(value interface{}) interface{} {
	if m, ok := normalizeStringKeyedMap(value); ok {
		return m
	}
	return value
}

// parseRuntimeAuthConfig implements the parse runtime auth config operation.
func parseRuntimeAuthConfig(auth map[string]interface{}) RuntimeAuthConfig {
	var cfg RuntimeAuthConfig
	if required, ok := firstBoolMapValue(auth, "required"); ok {
		cfg.Required = required
	}
	providersRaw, ok := auth["providers"].(map[string]interface{})
	if !ok || providersRaw == nil {
		return cfg
	}
	if clerkRaw, ok := providersRaw["clerk"]; ok {
		if clerkMap, ok := clerkRaw.(map[string]interface{}); ok {
			cfg.Providers.Clerk = parseClerkAuthConfig(clerkMap)
		}
	}
	return cfg
}

// parseClerkAuthConfig implements the parse clerk auth config operation.
func parseClerkAuthConfig(provider map[string]interface{}) ClerkAuthConfig {
	var cfg ClerkAuthConfig
	if enabled, ok := firstBoolMapValue(provider, "enabled"); ok {
		cfg.Enabled = enabled
	}
	cfg.Issuer = firstStringValue(provider, "issuer")
	cfg.JWKSURL = firstStringValue(provider, "jwksURL", "jwksUrl", "jwks_url")
	cfg.Audience = firstStringValue(provider, "audience")
	if clientIDs, ok := firstStringSliceMapValue(provider, "clientIDs", "client_ids"); ok {
		cfg.ClientIDs = trimStringSlice(clientIDs)
	}
	if n, ok := firstNumberMapValue(provider, "keyCacheTTLSeconds", "key_cache_ttl_seconds"); ok {
		cfg.KeyCacheTTLSeconds = int(n)
	}
	if n, ok := firstNumberMapValue(provider, "allowedClockSkewSeconds", "allowed_clock_skew_seconds"); ok {
		cfg.AllowedClockSkewSeconds = int(n)
	}
	return cfg
}

// trimStringSlice implements the trim string slice operation.
func trimStringSlice(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// parseSandboxConfig implements the parse sandbox config operation.
func parseSandboxConfig(sb map[string]interface{}) SandboxConfig {
	var cfg SandboxConfig
	if e, ok := sb["enabled"].(bool); ok {
		cfg.Enabled = &e
	}
	if nr, ok := firstBoolMapValue(sb, "namespace_restrictions", "namespaceRestrictions"); ok {
		cfg.NamespaceRestrictions = &nr
	}
	if ni, ok := firstBoolMapValue(sb, "network_isolation", "networkIsolation"); ok {
		cfg.NetworkIsolation = &ni
	}
	if fm := firstStringValue(sb, "filesystem_mode", "filesystemMode"); fm != "" {
		cfg.FilesystemMode = &fm
	}
	if amRaw, ok := firstStringSliceMapValue(sb, "allowed_mounts", "allowedMounts"); ok {
		for _, v := range amRaw {
			if s := strings.TrimSpace(v); s != "" {
				cfg.AllowedMounts = append(cfg.AllowedMounts, s)
			}
		}
	}
	return cfg
}

// parseProviderFallbacks implements the parse provider fallbacks operation.
func parseProviderFallbacks(pf map[string]interface{}) ProviderFallbackConfig {
	var cfg ProviderFallbackConfig
	if p, ok := pf["primary"].(string); ok && p != "" {
		cfg.Primary = &p
	}
	if fbRaw, ok := pf["fallbacks"].([]interface{}); ok {
		for _, v := range fbRaw {
			if s, ok := v.(string); ok {
				cfg.Fallbacks = append(cfg.Fallbacks, s)
			}
		}
	}
	return cfg
}

// deepMerge merges source into target recursively.
func deepMerge(target, source map[string]interface{}) {
	for k, v := range source {
		if tv, ok := target[k].(map[string]interface{}); ok {
			if sv, ok := v.(map[string]interface{}); ok {
				deepMerge(tv, sv)
				continue
			}
		}
		target[k] = v
	}
}

// contains implements the contains operation.
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// LoadFromDir discovers config files in the given directory and loads them into a RuntimeConfig.
func LoadFromDir(dir string) (*RuntimeConfig, error) {
	configHome := defaultConfigHome()
	if err := ensureDefaultSettings(filepath.Join(configHome, "settings.json")); err != nil {
		return nil, err
	}
	l := NewConfigLoader(dir, configHome)
	return l.Load()
}

// ensureDefaultSettings implements the ensure default settings operation.
func ensureDefaultSettings(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat default settings: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create default settings dir: %w", err)
	}
	if err := os.WriteFile(path, []byte(DefaultSettingsJSON), 0644); err != nil {
		return fmt.Errorf("write default settings: %w", err)
	}
	return nil
}

// defaultConfigHome returns the default per-user config directory.
func defaultConfigHome() string {
	if home := os.Getenv("TASTECODE_CONFIG_HOME"); home != "" {
		return home
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, ".tastecode")
	}
	return ".tastecode"
}

// UpsertGlobalMCPServer adds or replaces a top-level mcpServers entry while preserving unrelated settings.
func UpsertGlobalMCPServer(settingsPath, serverKey string, serverConfig map[string]any) (bool, error) {
	serverKey = strings.TrimSpace(serverKey)
	if serverKey == "" {
		return false, fmt.Errorf("mcp server key is required")
	}
	if len(serverConfig) == 0 {
		return false, fmt.Errorf("mcp server config is required")
	}
	raw, err := os.ReadFile(settingsPath)
	if os.IsNotExist(err) {
		raw = []byte(DefaultSettingsJSON)
	} else if err != nil {
		return false, fmt.Errorf("read settings: %w", err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return false, fmt.Errorf("parse settings: %w", err)
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	previous, existed := servers[serverKey]
	servers[serverKey] = serverConfig
	root["mcpServers"] = servers
	changed := !existed || !jsonEqual(previous, serverConfig)
	if !changed {
		return false, nil
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return false, fmt.Errorf("marshal settings: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return false, fmt.Errorf("create settings dir: %w", err)
	}
	if err := os.WriteFile(settingsPath, append(out, '\n'), 0644); err != nil {
		return false, fmt.Errorf("write settings: %w", err)
	}
	return true, nil
}

// jsonEqual implements the json equal operation.
func jsonEqual(a, b any) bool {
	aj, _ := json.Marshal(a)
	bj, _ := json.Marshal(b)
	return bytes.Equal(aj, bj)
}
