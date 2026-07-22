// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	clearRuntimeConfigEnvOverrides()
	os.Exit(m.Run())
}

func clearRuntimeConfigEnvOverrides() {
	keys := []string{
		"TASTECODE_PERMISSION_MODE",
		"TASTECODE_MAX_ITERATIONS",
		"TASTECODE_WEBUI_HOST",
		"TASTECODE_WEBUI_PORT",
		"TASTECODE_SESSION_PERSISTENCE_BACKEND",
		"TASTECODE_SESSION_PERSISTENCE_SQLITE_PATH",
		"TASTECODE_SESSION_PERSISTENCE_BADGER_PATH",
		"TASTECODE_SESSION_PERSISTENCE_POSTGRES_DSN_ENV",
		"TASTECODE_AGENT_MODEL_ROUTING_ENABLED",
		"TASTECODE_AGENT_MODEL_ROUTING_DEFAULT_PROFILE",
		"TASTECODE_AGENT_MODEL_ROUTING_LOCAL_FIRST",
		"TASTECODE_AGENT_MODEL_ROUTING_FALLBACK_POLICY",
		"TASTECODE_AGENT_MODEL_ROUTING_MAX_FALLBACKS",
		"TASTECODE_AGENT_MODEL_ROUTING_HEALTH_CACHE_TTL_SECONDS",
		"TASTECODE_MONITOR_ENABLED",
		"TASTECODE_MONITOR_COORDINATOR_URL",
		"TASTECODE_MONITOR_TOKEN",
		"TASTECODE_TAILSCALE_ENABLED",
		"TASTECODE_TAILSCALE_AUTHKEY",
		"TASTECODE_TAILSCALE_HOSTNAME",
		"TASTECODE_TAILSCALE_STATE_DIR",
		"TASTECODE_TAILSCALE_CLIENT_ID",
		"TASTECODE_TAILSCALE_CLIENT_SECRET",
		"TASTECODE_TAILSCALE_TAILNET",
		"TASTECODE_TAILSCALE_OAUTH_CLIENT_ID",
		"TASTECODE_TAILSCALE_OAUTH_CLIENT_SECRET",
		"TASTECODE_TAILSCALE_API_KEY",
		"TASTECODE_TAILSCALE_ALLOW_FUNNEL",
	}
	for _, item := range os.Environ() {
		parts := strings.SplitN(item, "=", 2)
		if len(parts) == 2 && strings.HasPrefix(parts[0], "TASTECODE_AGENT_MODEL_ROUTING_RESPONSIBILITY_") {
			keys = append(keys, parts[0])
		}
	}
	for _, key := range keys {
		_ = os.Unsetenv(key)
	}
}

func TestDefaultSettingsJSONRegistersVLLMProvider(t *testing.T) {
	var settings map[string]interface{}
	if err := json.Unmarshal([]byte(DefaultSettingsJSON), &settings); err != nil {
		t.Fatalf("DefaultSettingsJSON should be valid JSON: %v", err)
	}
	providers, ok := settings["providers"].(map[string]interface{})
	if !ok {
		t.Fatalf("DefaultSettingsJSON providers missing or invalid: %#v", settings["providers"])
	}
	provider, ok := providers["vllm"].(map[string]interface{})
	if !ok {
		t.Fatalf("DefaultSettingsJSON should register vllm provider: %#v", providers)
	}
	if provider["type"] != "vllm" || provider["baseURL"] != "http://localhost:8000/v1" || provider["openAIAPI"] != "chat_completions" {
		t.Fatalf("unexpected vllm provider defaults: %#v", provider)
	}
	if provider["conversationDisplay"] != "codex" {
		t.Fatalf("vllm provider should use codex conversation display by default: %#v", provider)
	}
	if provider["enabled"] != true || provider["local"] != true {
		t.Fatalf("vllm provider should be enabled local provider by default: %#v", provider)
	}

	models, ok := settings["models"].(map[string]interface{})
	if !ok {
		t.Fatalf("DefaultSettingsJSON models missing or invalid: %#v", settings["models"])
	}
	model, ok := models["vllm_local"].(map[string]interface{})
	if !ok {
		t.Fatalf("DefaultSettingsJSON should register vllm_local model: %#v", models)
	}
	if model["provider"] != "vllm" || model["model"] != "local" || model["enabled"] != true {
		t.Fatalf("unexpected vllm_local model defaults: %#v", model)
	}
}

func TestDefaultSettingsJSONConfiguresGitHubMCPRepositoryOAuth(t *testing.T) {
	var settings map[string]interface{}
	if err := json.Unmarshal([]byte(DefaultSettingsJSON), &settings); err != nil {
		t.Fatalf("DefaultSettingsJSON should be valid JSON: %v", err)
	}
	servers, ok := settings["mcpServers"].(map[string]interface{})
	if !ok {
		t.Fatalf("DefaultSettingsJSON mcpServers missing or invalid: %#v", settings["mcpServers"])
	}
	github, ok := servers["github"].(map[string]interface{})
	if !ok {
		t.Fatalf("DefaultSettingsJSON should register github MCP server: %#v", servers)
	}
	oauth, ok := github["oauth"].(map[string]interface{})
	if !ok {
		t.Fatalf("github MCP server oauth missing or invalid: %#v", github["oauth"])
	}
	if oauth["xaa"] != true {
		t.Fatalf("github MCP OAuth should use XAA discovery: %#v", oauth)
	}
	scopes, ok := oauth["scopes"].([]interface{})
	if !ok || len(scopes) != 1 || scopes[0] != "repo" {
		t.Fatalf("github MCP OAuth should request repository access scope repo: %#v", oauth["scopes"])
	}
}

// TestProviderString verifies the behavior covered by provider string.
func TestProviderString(t *testing.T) {
	tests := []struct {
		provider Provider
		want     string
	}{
		{ProviderAnthropic, "anthropic"},
		{ProviderOpenAI, "openai"},
		{ProviderXAI, "xai"},
		{ProviderDashScope, "dashscope"},
		{ProviderDeepSeek, "deepseek"},
		{ProviderZAI, "zai"},
	}

	for _, tt := range tests {
		if got := tt.provider.String(); got != tt.want {
			t.Errorf("Provider(%q).String() = %q, want %q", tt.provider, got, tt.want)
		}
	}
}

// TestParseProvider verifies the behavior covered by parse provider.
func TestParseProvider(t *testing.T) {
	tests := []struct {
		input string
		want  Provider
	}{
		{"anthropic", ProviderAnthropic},
		{"Anthropic", ProviderAnthropic},
		{"openai", ProviderOpenAI},
		{"openai-compatible", ProviderOpenAI},
		{"local", ProviderOpenAI},
		{"lmstudio", ProviderOpenAI},
		{"lm-studio", ProviderOpenAI},
		{"vmlx", ProviderOpenAI},
		{"mlx-studio", ProviderOpenAI},
		{"local-openai", ProviderOpenAI},
		{"chatgpt", ProviderOpenAI},
		{"codex", ProviderOpenAI},
		{"vllm", ProviderOpenAI},
		{"VLLM", ProviderOpenAI},
		{"xai", ProviderXAI},
		{"xAI", ProviderXAI},
		{"dashscope", ProviderDashScope},
		{"deepseek", ProviderDeepSeek},
		{"zai", ProviderZAI},
		{"z.ai", ProviderZAI},
		{"bigmodel", ProviderZAI},
		{"glm", ProviderZAI},
	}

	for _, tt := range tests {
		got, err := ParseProvider(tt.input)
		if err != nil {
			t.Errorf("ParseProvider(%q) error: %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseProvider(%q) = %d, want %d", tt.input, got, tt.want)
		}
	}

	_, err := ParseProvider("unknown")
	if err == nil {
		t.Error("expected error for unknown provider")
	}
}

// TestPermissionModeString verifies the behavior covered by permission mode string.
func TestPermissionModeString(t *testing.T) {
	tests := []struct {
		mode PermissionMode
		want string
	}{
		{PermissionReadOnly, "read-only"},
		{PermissionWorkspaceWrite, "workspace-write"},
		{PermissionDangerFullAccess, "danger-full-access"},
	}

	for _, tt := range tests {
		if got := tt.mode.String(); got != tt.want {
			t.Errorf("PermissionMode(%d).String() = %q, want %q", tt.mode, got, tt.want)
		}
	}
}

// TestParsePermissionMode verifies the behavior covered by parse permission mode.
func TestParsePermissionMode(t *testing.T) {
	tests := []struct {
		input string
		want  PermissionMode
	}{
		{"default", PermissionReadOnly},
		{"plan", PermissionReadOnly},
		{"read-only", PermissionReadOnly},
		{"readonly", PermissionReadOnly},
		{"read_only", PermissionReadOnly},
		{"acceptEdits", PermissionWorkspaceWrite},
		{"auto", PermissionWorkspaceWrite},
		{"workspace-write", PermissionWorkspaceWrite},
		{"workspace_write", PermissionWorkspaceWrite},
		{"dontAsk", PermissionDangerFullAccess},
		{"danger-full-access", PermissionDangerFullAccess},
		{"danger_full_access", PermissionDangerFullAccess},
	}

	for _, tt := range tests {
		got, err := ParsePermissionMode(tt.input)
		if err != nil {
			t.Errorf("ParsePermissionMode(%q) error: %v", tt.input, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParsePermissionMode(%q) = %d, want %d", tt.input, got, tt.want)
		}
	}

	_, err := ParsePermissionMode("invalid")
	if err == nil {
		t.Error("expected error for invalid permission mode")
	}
}

// TestMcpTransportString verifies the behavior covered by mcp transport string.
func TestMcpTransportString(t *testing.T) {
	tests := []struct {
		transport McpTransport
		want      string
	}{
		{McpTransportStdio, "stdio"},
		{McpTransportSse, "sse"},
		{McpTransportHttp, "http"},
		{McpTransportWs, "ws"},
		{McpTransportSdk, "sdk"},
		{McpTransportManagedProxy, "claudeai-proxy"},
	}

	for _, tt := range tests {
		if got := tt.transport.String(); got != tt.want {
			t.Errorf("McpTransport(%d).String() = %q, want %q", tt.transport, got, tt.want)
		}
	}
}

// TestConfigSourceString verifies the behavior covered by config source string.
func TestConfigSourceString(t *testing.T) {
	tests := []struct {
		source ConfigSource
		want   string
	}{
		{ConfigSourceUser, "user"},
		{ConfigSourceProject, "project"},
		{ConfigSourceLocal, "local"},
	}

	for _, tt := range tests {
		if got := tt.source.String(); got != tt.want {
			t.Errorf("ConfigSource(%d).String() = %q, want %q", tt.source, got, tt.want)
		}
	}
}

// TestMcpConfigCollectionGet verifies the behavior covered by mcp config collection get.
func TestMcpConfigCollectionGet(t *testing.T) {
	coll := &McpConfigCollection{
		Servers: map[string]ScopedMcpServerConfig{
			"server-a": {Scope: ConfigSourceUser},
		},
	}

	srv := coll.Get("server-a")
	if srv == nil || srv.Scope != ConfigSourceUser {
		t.Error("expected to find server-a")
	}

	if got := coll.Get("nonexistent"); got != nil {
		t.Error("expected nil for nonexistent server")
	}

	var nilColl *McpConfigCollection
	if got := nilColl.Get("anything"); got != nil {
		t.Error("expected nil from nil collection")
	}
}

// TestRuntimeHookConfigMerge verifies the behavior covered by runtime hook config merge.
func TestRuntimeHookConfigMerge(t *testing.T) {
	base := &RuntimeHookConfig{
		PreToolUse:  []string{"cmd1"},
		PostToolUse: []string{"cmd2"},
	}
	other := &RuntimeHookConfig{
		PreToolUse:         []string{"cmd1", "cmd3"}, // cmd1 is duplicate
		PostToolUse:        []string{"cmd4"},
		PostToolUseFailure: []string{"cmd5"},
	}

	base.Merge(other)

	if len(base.PreToolUse) != 2 {
		t.Errorf("expected 2 pre_tool_use, got %d", len(base.PreToolUse))
	}
	if !contains(base.PreToolUse, "cmd1") || !contains(base.PreToolUse, "cmd3") {
		t.Errorf("unexpected PreToolUse: %v", base.PreToolUse)
	}
	if len(base.PostToolUse) != 2 {
		t.Errorf("expected 2 post_tool_use, got %d", len(base.PostToolUse))
	}
	if !contains(base.PostToolUseFailure, "cmd5") {
		t.Error("expected cmd5 in PostToolUseFailure")
	}
}

// TestRuntimePluginConfig verifies the behavior covered by runtime plugin config.
func TestRuntimePluginConfig(t *testing.T) {
	cfg := &RuntimePluginConfig{
		EnabledPlugins: map[string]bool{
			"plugin-a": true,
			"plugin-b": false,
		},
	}

	if !cfg.StateFor("plugin-a", false) {
		t.Error("expected plugin-a to be enabled")
	}
	if cfg.StateFor("plugin-b", true) {
		t.Error("expected plugin-b to be disabled")
	}
	if !cfg.StateFor("plugin-c", true) {
		t.Error("expected default true for unknown plugin")
	}

	cfg.SetPluginState("plugin-a", false)
	if cfg.StateFor("plugin-a", true) {
		t.Error("expected plugin-a to be disabled after set")
	}
}

// TestRuntimeMCPProviderConfig verifies the behavior covered by runtime mcp provider config.
func TestRuntimeMCPProviderConfig(t *testing.T) {
	cfg := &RuntimeMCPProviderConfig{
		EnabledProviders: map[string]bool{
			"mcp:files": false,
		},
	}

	if cfg.StateFor("mcp:files", true) {
		t.Error("expected mcp:files to be disabled")
	}
	if !cfg.StateFor("mcp:git", true) {
		t.Error("expected default true for unknown provider")
	}

	cfg.SetProviderState("mcp:files", true)
	if !cfg.StateFor("mcp:files", false) {
		t.Error("expected mcp:files to be enabled after set")
	}
	cfg.SetInstalledProvider("mcp:docs", RuntimeMCPInstalledProvider{Origin: "marketplace", DisplayName: "Docs"})
	if cfg.InstalledProviders["mcp:docs"].DisplayName != "Docs" {
		t.Fatalf("installed provider metadata not stored: %+v", cfg.InstalledProviders)
	}
	cfg.SetApprovalPolicy("mcp:docs", "always")
	if got := cfg.ApprovalPolicyFor("mcp:docs"); got != MCPProviderApprovalAlways {
		t.Fatalf("approval policy = %q, want always", got)
	}
	if got := cfg.ApprovalPolicyFor("mcp:unknown"); got != MCPProviderApprovalNever {
		t.Fatalf("unknown approval policy = %q, want never", got)
	}
}

// TestSetPluginStateInSettings verifies the behavior covered by set plugin state in settings.
func TestSetPluginStateInSettings(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), ".tastecode")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "defaultProvider": "openai",
  "plugins": {
    "externalDirectories": ["./plugins"],
    "enabled": {
      "old@external": true
    }
  }
}`
	if err := os.WriteFile(filepath.Join(configDir, "settings.json"), []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	if err := SetPluginStateInSettings(configDir, "demo@external", true); err != nil {
		t.Fatalf("SetPluginStateInSettings enable: %v", err)
	}
	if err := SetPluginStateInSettings(configDir, "old@external", false); err != nil {
		t.Fatalf("SetPluginStateInSettings disable: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(configDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]interface{}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("settings should remain JSON: %v\n%s", err, data)
	}
	if settings["defaultProvider"] != "openai" {
		t.Fatalf("unrelated settings should be preserved: %+v", settings)
	}
	plugins := settings["plugins"].(map[string]interface{})
	enabled := plugins["enabled"].(map[string]interface{})
	if enabled["demo@external"] != true {
		t.Fatalf("demo@external should be true: %+v", enabled)
	}
	if enabled["old@external"] != false {
		t.Fatalf("old@external should be false: %+v", enabled)
	}
	if len(plugins["externalDirectories"].([]interface{})) != 1 {
		t.Fatalf("plugin directories should be preserved: %+v", plugins)
	}
}

// TestSetMCPProviderStateInSettings verifies the behavior covered by set mcp provider state in
// settings.
func TestSetMCPProviderStateInSettings(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), ".tastecode")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "defaultProvider": "openai",
  "mcpProviders": {
    "enabled": {
      "mcp:old": true
    }
  }
}`
	if err := os.WriteFile(filepath.Join(configDir, "settings.json"), []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	if err := SetMCPProviderStateInSettings(configDir, "mcp:filesystem", false); err != nil {
		t.Fatalf("SetMCPProviderStateInSettings disable: %v", err)
	}
	if err := SetMCPProviderStateInSettings(configDir, "mcp:old", false); err != nil {
		t.Fatalf("SetMCPProviderStateInSettings update: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(configDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]interface{}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("settings should remain JSON: %v\n%s", err, data)
	}
	if settings["defaultProvider"] != "openai" {
		t.Fatalf("unrelated settings should be preserved: %+v", settings)
	}
	providers := settings["mcpProviders"].(map[string]interface{})
	enabled := providers["enabled"].(map[string]interface{})
	if enabled["mcp:filesystem"] != false || enabled["mcp:old"] != false {
		t.Fatalf("provider enablement not persisted: %+v", enabled)
	}
}

// TestSetMCPProviderApprovalPolicyInSettings verifies the behavior covered by set mcp provider
// approval policy in settings.
func TestSetMCPProviderApprovalPolicyInSettings(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), ".tastecode")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatal(err)
	}
	initial := `{"defaultProvider":"openai","mcpProviders":{"enabled":{"mcp:docs":true}}}`
	if err := os.WriteFile(filepath.Join(configDir, "settings.json"), []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}
	if err := SetMCPProviderApprovalPolicyInSettings(configDir, "mcp:docs", "always"); err != nil {
		t.Fatalf("SetMCPProviderApprovalPolicyInSettings: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(configDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]interface{}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("settings should remain JSON: %v\n%s", err, data)
	}
	providers := settings["mcpProviders"].(map[string]interface{})
	policies := providers["approvalPolicies"].(map[string]interface{})
	if policies["mcp:docs"] != "always" {
		t.Fatalf("approval policy not persisted: %+v", policies)
	}
	enabled := providers["enabled"].(map[string]interface{})
	if enabled["mcp:docs"] != true {
		t.Fatalf("existing provider state should be preserved: %+v", enabled)
	}
}

// TestSetMCPInstalledProviderInSettings verifies the behavior covered by set mcp installed
// provider in settings.
func TestSetMCPInstalledProviderInSettings(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), ".tastecode")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := SetMCPInstalledProviderInSettings(configDir, "mcp:docs", RuntimeMCPInstalledProvider{
		Origin:      "marketplace",
		DisplayName: "Docs",
		Description: "Docs server",
		Homepage:    "https://docs.example.test",
		ServerKey:   "docs",
	}); err != nil {
		t.Fatalf("SetMCPInstalledProviderInSettings: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(configDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]interface{}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("settings should remain JSON: %v\n%s", err, data)
	}
	providers := settings["mcpProviders"].(map[string]interface{})
	installed := providers["installed"].(map[string]interface{})
	item := installed["mcp:docs"].(map[string]interface{})
	if item["origin"] != "marketplace" || item["displayName"] != "Docs" || item["serverKey"] != "docs" {
		t.Fatalf("installed provider metadata not persisted: %+v", item)
	}
}

// TestSetProviderSelectionInSettings verifies the behavior covered by set provider selection
// in settings.
func TestSetProviderSelectionInSettings(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), ".tastecode")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "defaultProvider": "local",
  "permissionMode": "danger-full-access",
  "providers": {
    "local": {"type": "openai-compatible", "baseURL": "http://127.0.0.1:1234/v1"}
  }
}`
	if err := os.WriteFile(filepath.Join(configDir, "settings.json"), []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	enabled := true
	state, err := SetProviderSelectionInSettings(configDir, ProviderSelectionSettings{
		ID:                  "codex",
		Model:               "gpt-5.5",
		BaseURL:             "https://api.openai.com/v1",
		OpenAIAPI:           "responses",
		ConversationDisplay: "codex",
		Auth:                "oauth",
		OAuthProvider:       "codex",
		OAuthTokenPath:      "/tmp/auth.json",
		Endpoint: &ProviderEndpointConfig{
			Type:                "codex",
			BaseURL:             "https://api.openai.com/v1",
			OpenAIAPI:           "responses",
			ConversationDisplay: "codex",
			Auth:                "oauth",
			OAuthProvider:       "codex",
			OAuthTokenPath:      "/tmp/auth.json",
			Enabled:             &enabled,
			Priority:            100,
		},
	})
	if err != nil {
		t.Fatalf("SetProviderSelectionInSettings: %v", err)
	}
	if state == nil || !state.Changed {
		t.Fatalf("state should report changed: %#v", state)
	}

	data, err := os.ReadFile(filepath.Join(configDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]interface{}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("settings should remain JSON: %v\n%s", err, data)
	}
	for key, want := range map[string]string{
		"model":          "gpt-5.5",
		"permissionMode": "danger-full-access",
	} {
		if got, _ := settings[key].(string); got != want {
			t.Fatalf("%s = %q, want %q in %+v", key, got, want, settings)
		}
	}
	for _, key := range []string{"defaultProvider", "baseURL", "openAIAPI", "conversationDisplay", "auth", "oauthProvider", "oauthTokenPath"} {
		if _, ok := settings[key]; ok {
			t.Fatalf("%s should be provider-scoped, not top-level, in %+v", key, settings)
		}
	}
	providers := settings["providers"].(map[string]interface{})
	if _, ok := providers["local"]; !ok {
		t.Fatalf("existing provider should be preserved: %+v", providers)
	}
	codex := providers["codex"].(map[string]interface{})
	if codex["type"] != "codex" || codex["auth"] != "oauth" || codex["enabled"] != true {
		t.Fatalf("codex provider not persisted correctly: %+v", codex)
	}
}

func TestSetProviderSelectionInSettingsMovesAPIKeyToUserSettings(t *testing.T) {
	projectConfigDir := filepath.Join(t.TempDir(), ".tastecode")
	if err := os.MkdirAll(projectConfigDir, 0755); err != nil {
		t.Fatal(err)
	}
	userConfigDir := filepath.Join(t.TempDir(), ".tastecode")
	t.Setenv("TASTECODE_CONFIG_HOME", userConfigDir)
	if err := os.WriteFile(filepath.Join(projectConfigDir, "settings.json"), []byte(`{"providers":{"deepseek":{"type":"deepseek"}}}`), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := SetProviderSelectionInSettings(projectConfigDir, ProviderSelectionSettings{
		ID:    "deepseek",
		Model: "deepseek-chat",
		Endpoint: &ProviderEndpointConfig{
			Type:    "deepseek",
			BaseURL: "https://api.deepseek.com/v1",
			APIKey:  "sk-user-provider-secret",
		},
	})
	if err != nil {
		t.Fatalf("SetProviderSelectionInSettings: %v", err)
	}

	projectData, err := os.ReadFile(filepath.Join(projectConfigDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(projectData), "sk-user-provider-secret") || strings.Contains(string(projectData), `"apiKey"`) {
		t.Fatalf("project settings should not contain provider apiKey: %s", projectData)
	}

	userData, err := os.ReadFile(filepath.Join(userConfigDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var userSettings map[string]interface{}
	if err := json.Unmarshal(userData, &userSettings); err != nil {
		t.Fatalf("user settings should remain JSON: %v\n%s", err, userData)
	}
	providers := userSettings["providers"].(map[string]interface{})
	deepseek := providers["deepseek"].(map[string]interface{})
	if deepseek["apiKey"] != "sk-user-provider-secret" {
		t.Fatalf("provider apiKey should be saved in user settings: %+v", deepseek)
	}
}

func TestSetProviderSelectionInSettingsKeepsAPIKeyWhenTargetIsUserSettings(t *testing.T) {
	userConfigDir := filepath.Join(t.TempDir(), ".tastecode")
	t.Setenv("TASTECODE_CONFIG_HOME", userConfigDir)

	_, err := SetProviderSelectionInSettings(userConfigDir, ProviderSelectionSettings{
		ID: "openai",
		Endpoint: &ProviderEndpointConfig{
			Type:   "openai",
			APIKey: "sk-user-settings-secret",
		},
	})
	if err != nil {
		t.Fatalf("SetProviderSelectionInSettings: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(userConfigDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]interface{}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("user settings should remain JSON: %v\n%s", err, data)
	}
	providers := settings["providers"].(map[string]interface{})
	openai := providers["openai"].(map[string]interface{})
	if openai["apiKey"] != "sk-user-settings-secret" {
		t.Fatalf("provider apiKey should stay in user settings: %+v", openai)
	}
}

// TestSetPlanModeInSettingsRestoresPreviousPermissionMode verifies the behavior covered by set
// plan mode in settings restores previous permission mode.
func TestSetPlanModeInSettingsRestoresPreviousPermissionMode(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), ".tastecode")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "defaultProvider": "openai",
  "permissionMode": "danger-full-access"
}`
	if err := os.WriteFile(filepath.Join(configDir, "settings.json"), []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	enabled, err := SetPlanModeInSettings(configDir, true, PermissionDangerFullAccess)
	if err != nil {
		t.Fatalf("SetPlanModeInSettings on: %v", err)
	}
	if !enabled.Enabled || enabled.ActivePermissionMode != PermissionReadOnly {
		t.Fatalf("enabled state = %+v, want plan enabled/read-only", enabled)
	}
	if enabled.PreviousPermissionMode == nil || *enabled.PreviousPermissionMode != PermissionDangerFullAccess {
		t.Fatalf("previous mode = %v, want danger-full-access", enabled.PreviousPermissionMode)
	}

	cfg, err := LoadFromDir(filepath.Dir(configDir))
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	if !cfg.FeatureConfig.PlanMode.Enabled {
		t.Fatalf("loaded config should have plan mode enabled")
	}
	if cfg.FeatureConfig.PermissionMode == nil || *cfg.FeatureConfig.PermissionMode != PermissionReadOnly {
		t.Fatalf("permission mode = %v, want read-only", cfg.FeatureConfig.PermissionMode)
	}

	disabled, err := SetPlanModeInSettings(configDir, false, PermissionReadOnly)
	if err != nil {
		t.Fatalf("SetPlanModeInSettings off: %v", err)
	}
	if disabled.Enabled || disabled.ActivePermissionMode != PermissionDangerFullAccess {
		t.Fatalf("disabled state = %+v, want plan disabled/danger-full-access", disabled)
	}
	data, err := os.ReadFile(filepath.Join(configDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]interface{}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("settings should remain JSON: %v\n%s", err, data)
	}
	if settings["defaultProvider"] != "openai" {
		t.Fatalf("unrelated setting should be preserved: %+v", settings)
	}
	if settings["permissionMode"] != "danger-full-access" {
		t.Fatalf("permissionMode = %v, want danger-full-access", settings["permissionMode"])
	}
	plan := settings["planMode"].(map[string]interface{})
	if plan["enabled"] != false {
		t.Fatalf("planMode.enabled = %v, want false", plan["enabled"])
	}
	if _, ok := plan["previousPermissionMode"]; ok {
		t.Fatalf("previousPermissionMode should be cleared when disabled: %+v", plan)
	}
}

// TestCompactionConfigIsEmpty verifies the behavior covered by compaction config is empty.
func TestCompactionConfigIsEmpty(t *testing.T) {
	tests := []struct {
		name string
		cfg  CompactionConfig
		want bool
	}{
		{"empty", CompactionConfig{}, true},
		{"zero values", CompactionConfig{InputTokenThreshold: 0, OutputTokenThreshold: 0, MaxTokens: 0}, true},
		{"has input threshold", CompactionConfig{InputTokenThreshold: 100000}, false},
		{"has output threshold", CompactionConfig{OutputTokenThreshold: 32768}, false},
		{"has max tokens", CompactionConfig{MaxTokens: 4096}, false},
	}

	for _, tt := range tests {
		got := tt.cfg.IsEmpty()
		if got != tt.want {
			t.Errorf("CompactionConfig{%s}.IsEmpty() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestProviderFallbackConfigIsEmpty verifies the behavior covered by provider fallback config
// is empty.
func TestProviderFallbackConfigIsEmpty(t *testing.T) {
	tests := []struct {
		name string
		cfg  ProviderFallbackConfig
		want bool
	}{
		{"empty", ProviderFallbackConfig{}, true},
		{"has primary only", ProviderFallbackConfig{Primary: strPtr("claude-3-opus")}, false},
		{"has fallbacks", ProviderFallbackConfig{Fallbacks: []string{"gpt-4"}}, false},
	}

	for _, tt := range tests {
		got := tt.cfg.IsEmpty()
		if got != tt.want {
			t.Errorf("ProviderFallbackConfig{%s}.IsEmpty() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestSetPlanModeInSettingsDefaultsToDangerFullAccessWhenNoPreviousMode verifies the behavior
// covered by set plan mode in settings defaults to danger full access when no previous mode.
func TestSetPlanModeInSettingsDefaultsToDangerFullAccessWhenNoPreviousMode(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), ".tastecode")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "planMode": {
    "enabled": true
  },
  "permissionMode": "read-only"
}`
	if err := os.WriteFile(filepath.Join(configDir, "settings.json"), []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	disabled, err := SetPlanModeInSettings(configDir, false, PermissionReadOnly)
	if err != nil {
		t.Fatalf("SetPlanModeInSettings off: %v", err)
	}
	if disabled.Enabled || disabled.ActivePermissionMode != PermissionDangerFullAccess {
		t.Fatalf("disabled state = %+v, want plan disabled/danger-full-access", disabled)
	}

	state, err := ReadPlanModeFromSettings(configDir)
	if err != nil {
		t.Fatalf("ReadPlanModeFromSettings: %v", err)
	}
	if state.ActivePermissionMode != PermissionDangerFullAccess {
		t.Fatalf("active mode = %v, want danger-full-access", state.ActivePermissionMode)
	}
}

// TestRuntimeConfigValidate verifies the behavior covered by runtime config validate.
func TestRuntimeConfigValidate(t *testing.T) {
	cfg := &RuntimeConfig{
		FeatureConfig: RuntimeFeatureConfig{},
	}

	err := cfg.Validate()
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
	if cfg.FeatureConfig.PermissionMode == nil {
		t.Error("Validate should set default permission mode")
	} else if *cfg.FeatureConfig.PermissionMode != PermissionDangerFullAccess {
		t.Errorf("expected default permission mode danger-full-access, got %v", *cfg.FeatureConfig.PermissionMode)
	}

	// Test with explicit permission mode
	cfg2 := &RuntimeConfig{
		FeatureConfig: RuntimeFeatureConfig{
			PermissionMode: ptrPerm(PermissionReadOnly),
		},
	}
	err = cfg2.Validate()
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
	if *cfg2.FeatureConfig.PermissionMode != PermissionReadOnly {
		t.Error("should not override explicit permission mode")
	}
}

// TestRuntimeConfigGet verifies the behavior covered by runtime config get.
func TestRuntimeConfigGet(t *testing.T) {
	cfg := &RuntimeConfig{
		Merged: map[string]interface{}{
			"key1": "value1",
			"key2": 42,
		},
	}

	if got := cfg.Get("key1"); got != "value1" {
		t.Errorf("Get(key1) = %v, want 'value1'", got)
	}
	if got := cfg.Get("key2"); got != 42 {
		t.Errorf("Get(key2) = %v, want 42", got)
	}
	if got := cfg.Get("nonexistent"); got != nil {
		t.Error("expected nil for nonexistent key")
	}

	cfgNil := &RuntimeConfig{}
	if got := cfgNil.Get("anything"); got != nil {
		t.Error("expected nil from config with no merged map")
	}
}

// TestRuntimeConfigAsJSON verifies the behavior covered by runtime config as json.
func TestRuntimeConfigAsJSON(t *testing.T) {
	cfg := &RuntimeConfig{
		Merged: map[string]interface{}{"key": "value"},
	}
	got := cfg.AsJSON()
	if got["key"] != "value" {
		t.Errorf("expected key=value, got %v", got)
	}

	cfgNil := &RuntimeConfig{}
	got = cfgNil.AsJSON()
	if len(got) != 0 {
		t.Error("expected empty map for nil merged")
	}
}

// TestModelRegistryParsesCompactContextWindowSpellings verifies the behavior covered by model
// registry parses compact context window spellings.
func TestModelRegistryParsesCompactContextWindowSpellings(t *testing.T) {
	tmpDir := t.TempDir()
	isolateConfigHome(t)
	content := `{
		"models": {
			"camel": {
				"provider": "local",
				"model": "qwen/qwen3-coder",
				"contextWindow": 131072,
				"compactContextWindow": 32768,
				"maxOutputTokens": 8192,
				"enabled": true
			},
			"snake": {
				"provider": "local",
				"model": "qwen/qwen3-coder",
				"context_window": 131072,
				"compact_context_window": 65536,
				"max_output_tokens": 4096,
				"enabled": true
			},
			"maximum": {
				"provider": "local",
				"model": "qwen/qwen3-coder",
				"maximum_context_window": 262144,
				"effective_context_window": 98304,
				"enabled": true
			},
			"maximumSize": {
				"provider": "local",
				"model": "qwen/qwen3-coder",
				"maximumContextSize": 196608,
				"enabled": true
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".tastecode.json"), []byte(content), 0644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}
	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir error: %v", err)
	}

	if got := cfg.FeatureConfig.Models["camel"].CompactContextWindow; got != 32768 {
		t.Fatalf("camel compactContextWindow = %d, want 32768", got)
	}
	if got := cfg.FeatureConfig.Models["snake"].CompactContextWindow; got != 65536 {
		t.Fatalf("snake compact_context_window = %d, want 65536", got)
	}
	if got := cfg.FeatureConfig.Models["maximum"].ContextWindow; got != 262144 {
		t.Fatalf("maximum maximum_context_window = %d, want 262144", got)
	}
	if got := cfg.FeatureConfig.Models["maximum"].CompactContextWindow; got != 98304 {
		t.Fatalf("maximum effective_context_window = %d, want 98304", got)
	}
	if got := cfg.FeatureConfig.Models["maximumSize"].ContextWindow; got != 196608 {
		t.Fatalf("maximumSize maximumContextSize = %d, want 196608", got)
	}
}

// TestValidateRejectsCompactContextWindowAboveContextWindow verifies the behavior covered by
// validate rejects compact context window above context window.
func TestValidateRejectsCompactContextWindowAboveContextWindow(t *testing.T) {
	enabled := true
	cfg := &RuntimeConfig{FeatureConfig: RuntimeFeatureConfig{
		Models: map[string]ModelRegistryEntryConfig{
			"bad": {
				Provider:             "local",
				Model:                "qwen/qwen3-coder",
				ContextWindow:        8192,
				CompactContextWindow: 16384,
				Enabled:              &enabled,
			},
		},
	}}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want compact/context validation error")
	}
	if !strings.Contains(err.Error(), "models.bad.compactContextWindow") || !strings.Contains(err.Error(), "must be <= contextWindow") {
		t.Fatalf("Validate() error = %q, want compact context detail", err.Error())
	}
}

// TestLoadFromDir verifies the behavior covered by load from dir.
func TestLoadFromDir(t *testing.T) {
	tmpDir := t.TempDir()
	isolateConfigHome(t)

	// Create a tastecode.json file
	content := `{
		"defaultProvider": "openai",
		"model": "gpt-4o",
			"modelCapabilities": {
				"local-multimodal": {
					"provider": "openai",
					"capabilities": ["tool all", "vision", "text to image"]
				}
			},
			"providers": {
				"local-lmstudio": {
					"type": "openai-compatible",
					"baseURL": "http://127.0.0.1:1234/v1",
					"api": "responses",
					"auth": "none",
					"enabled": true,
					"priority": 80,
					"local": true
				},
				"openai-chatgpt": {
					"type": "openai",
					"baseURL": "https://api.openai.com/v1",
					"api": "responses",
					"auth": "oauth",
					"oauthProvider": "chatgpt",
					"oauthTokenEnv": "OPENAI_AUTH_TOKEN",
					"oauthTokenPath": "~/.codex/auth.json",
					"enabled": true,
					"priority": 70
				}
			},
			"models": {
				"local-qwopus": {
					"provider": "local-lmstudio",
					"model": "qwopus3.6-27b-v1-preview",
					"capabilities": ["tool_call", "reasoning", "vision"],
					"responsibilities": ["implement", "qa", "review"],
					"quality": 8,
					"speed": 6,
					"cost": 1,
					"contextWindow": 256000,
					"maxOutputTokens": 16000,
					"enabled": true
				}
			},
			"agentModelRouting": {
				"enabled": true,
				"defaultProfile": "balanced",
				"localFirst": true,
				"fallbackPolicy": "same_responsibility_then_default",
				"maxFallbacks": 3,
				"healthCacheTTLSeconds": 300,
				"responsibilities": {
					"implement": ["local-qwopus"],
					"qa": "local-qwopus"
				}
			},
			"compaction": {"input_token_threshold": 100000},
			"httpClient": {"timeoutMs": 45000},
			"performance": {"auto": true, "toolReadParallelism": 4, "searchParallelism": 12, "turnEconomy": {"mode": "aggressive"}},
			"knowledgeGraph": {
				"enabled": true,
				"autoUpdate": true,
				"storageDir": ".tastecode/custom-graph",
				"maxImpactDepth": 3,
				"maxContextFiles": 12,
				"maxContextTokens": 6000,
				"languages": ["go", "typescript"],
				"embeddings": {
					"enabled": true,
					"provider": "openai-compatible",
					"baseURL": "http://127.0.0.1:1234/v1",
					"model": "text-embedding-test",
					"dimensions": 384
				}
			},
			"maxIterations": 7,
			"systemPrompt": "You are helpful."
		}`
	configPath := filepath.Join(tmpDir, ".tastecode.json")
	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir error: %v", err)
	}

	if cfg.FeatureConfig.DefaultProvider == nil || *cfg.FeatureConfig.DefaultProvider != "openai" {
		t.Errorf("expected default provider 'openai', got %v", cfg.FeatureConfig.DefaultProvider)
	}
	if cfg.FeatureConfig.Model == nil || *cfg.FeatureConfig.Model != "gpt-4o" {
		t.Errorf("expected model 'gpt-4o', got %v", cfg.FeatureConfig.Model)
	}
	if cfg.FeatureConfig.Compaction.InputTokenThreshold != 100000 {
		t.Errorf("expected threshold 100000, got %d", cfg.FeatureConfig.Compaction.InputTokenThreshold)
	}
	if cfg.FeatureConfig.MaxIterations != 7 {
		t.Errorf("expected maxIterations 7, got %d", cfg.FeatureConfig.MaxIterations)
	}
	if cfg.FeatureConfig.HTTPClient.TimeoutMS != 45000 {
		t.Errorf("expected httpClient.timeoutMs 45000, got %d", cfg.FeatureConfig.HTTPClient.TimeoutMS)
	}
	if cfg.FeatureConfig.Performance.Auto == nil || !*cfg.FeatureConfig.Performance.Auto {
		t.Errorf("expected performance.auto true, got %v", cfg.FeatureConfig.Performance.Auto)
	}
	if cfg.FeatureConfig.Performance.ToolReadParallelism != 4 || cfg.FeatureConfig.Performance.SearchParallelism != 12 {
		t.Errorf("unexpected performance config: %+v", cfg.FeatureConfig.Performance)
	}
	if cfg.FeatureConfig.Performance.TurnEconomy.Mode != "aggressive" {
		t.Errorf("expected performance.turnEconomy.mode aggressive, got %q", cfg.FeatureConfig.Performance.TurnEconomy.Mode)
	}
	if cfg.FeatureConfig.SystemPrompt == nil || *cfg.FeatureConfig.SystemPrompt != "You are helpful." {
		t.Errorf("unexpected system prompt: %v", cfg.FeatureConfig.SystemPrompt)
	}
	if got := cfg.FeatureConfig.ModelCapabilities["local-multimodal"]; got.Provider != "openai" || len(got.Capabilities) != 3 || got.Capabilities[0] != "tool all" {
		t.Errorf("unexpected model capabilities override: %+v", got)
	}
	provider := cfg.FeatureConfig.Providers["local-lmstudio"]
	if provider.Type != "openai-compatible" || provider.BaseURL != "http://127.0.0.1:1234/v1" || provider.OpenAIAPI != "responses" || provider.Auth != "none" || provider.Enabled == nil || !*provider.Enabled || !provider.Local || provider.Priority != 80 {
		t.Errorf("unexpected provider routing config: %+v", provider)
	}
	chatgptProvider := cfg.FeatureConfig.Providers["openai-chatgpt"]
	if chatgptProvider.OpenAIAPI != "responses" || chatgptProvider.Auth != "oauth" || chatgptProvider.OAuthProvider != "chatgpt" || chatgptProvider.OAuthTokenEnv != "OPENAI_AUTH_TOKEN" || chatgptProvider.OAuthTokenPath != "~/.codex/auth.json" {
		t.Errorf("unexpected provider OAuth config: %+v", chatgptProvider)
	}
	modelEntry := cfg.FeatureConfig.Models["local-qwopus"]
	if modelEntry.Provider != "local-lmstudio" || modelEntry.Model != "qwopus3.6-27b-v1-preview" || modelEntry.ContextWindow != 256000 || modelEntry.MaxOutputTokens != 16000 {
		t.Errorf("unexpected model routing entry: %+v", modelEntry)
	}
	if len(modelEntry.Capabilities) != 3 || modelEntry.Capabilities[0] != "tool_call" || len(modelEntry.Responsibilities) != 3 || modelEntry.Responsibilities[0] != "implement" {
		t.Errorf("unexpected model route metadata: %+v", modelEntry)
	}
	if modelEntry.Enabled == nil || !*modelEntry.Enabled || modelEntry.Quality != 8 || modelEntry.Speed != 6 || modelEntry.Cost != 1 {
		t.Errorf("unexpected model route scores: %+v", modelEntry)
	}
	routing := cfg.FeatureConfig.AgentModelRouting
	if !routing.Enabled || routing.DefaultProfile != "balanced" || !routing.LocalFirst || routing.FallbackPolicy != "same_responsibility_then_default" || routing.MaxFallbacks != 3 || routing.HealthCacheTTLSeconds != 300 {
		t.Errorf("unexpected agent routing policy: %+v", routing)
	}
	if got := routing.Responsibilities["implement"]; len(got) != 1 || got[0] != "local-qwopus" {
		t.Errorf("unexpected implement route preference: %+v", got)
	}
	if got := routing.Responsibilities["qa"]; len(got) != 1 || got[0] != "local-qwopus" {
		t.Errorf("unexpected qa route preference: %+v", got)
	}
	if cfg.FeatureConfig.KnowledgeGraph.Enabled == nil || !*cfg.FeatureConfig.KnowledgeGraph.Enabled {
		t.Fatalf("expected knowledge graph enabled, got %+v", cfg.FeatureConfig.KnowledgeGraph)
	}
	if !cfg.FeatureConfig.KnowledgeGraph.AutoUpdate || cfg.FeatureConfig.KnowledgeGraph.StorageDir != ".tastecode/custom-graph" {
		t.Errorf("unexpected knowledge graph config: %+v", cfg.FeatureConfig.KnowledgeGraph)
	}
	if cfg.FeatureConfig.KnowledgeGraph.MaxImpactDepth != 3 || cfg.FeatureConfig.KnowledgeGraph.MaxContextFiles != 12 || cfg.FeatureConfig.KnowledgeGraph.MaxContextTokens != 6000 {
		t.Errorf("unexpected knowledge graph limits: %+v", cfg.FeatureConfig.KnowledgeGraph)
	}
	if len(cfg.FeatureConfig.KnowledgeGraph.Languages) != 2 || cfg.FeatureConfig.KnowledgeGraph.Languages[1] != "typescript" {
		t.Errorf("unexpected knowledge graph languages: %+v", cfg.FeatureConfig.KnowledgeGraph.Languages)
	}
	embeddings := cfg.FeatureConfig.KnowledgeGraph.Embeddings
	if !embeddings.Enabled || embeddings.Provider != "openai-compatible" || embeddings.Model != "text-embedding-test" || embeddings.BaseURL == "" || embeddings.Dimensions != 384 {
		t.Errorf("unexpected knowledge graph embeddings: %+v", embeddings)
	}
}

// TestParseConfigFileWithValidationAcceptsAgentModelRoutingSchema verifies the behavior
// covered by parse config file with validation accepts agent model routing schema.
func TestParseConfigFileWithValidationAcceptsAgentModelRoutingSchema(t *testing.T) {
	_, result, err := ParseConfigFileWithValidation([]byte(`{
		"defaultProvider": "openai",
		"baseURL": "http://127.0.0.1:1234/v1",
		"providers": {
			"local-lmstudio": {
				"type": "openai-compatible",
				"baseURL": "http://127.0.0.1:1234/v1",
				"api": "responses",
				"enabled": true,
				"priority": 80,
				"local": true
			}
		},
		"models": {
			"local-qwopus": {
				"provider": "local-lmstudio",
				"model": "qwopus3.6-27b-v1-preview",
				"capabilities": ["tool_call"],
				"responsibilities": ["implement"],
				"quality": 8,
				"speed": 6,
				"cost": 1
			}
		},
		"agentModelRouting": {
			"enabled": true,
			"defaultProfile": "balanced",
			"localFirst": true,
			"fallbackPolicy": "same_responsibility_then_default",
			"maxFallbacks": 2,
			"healthCacheTTLSeconds": 300,
			"responsibilities": {"implement": ["local-qwopus"]}
		}
	}`))
	if err != nil {
		t.Fatalf("ParseConfigFileWithValidation failed: %v", err)
	}
	if len(result.Errors) != 0 {
		t.Fatalf("routing schema should not produce validation errors: %+v", result.Errors)
	}
}

// TestRuntimeConfigValidateDefaultsAuthConfig verifies the behavior covered by runtime config
// validate defaults auth config.
func TestRuntimeConfigValidateDefaultsAuthConfig(t *testing.T) {
	cfg := &RuntimeConfig{FeatureConfig: RuntimeFeatureConfig{}}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate error: %v", err)
	}
	if cfg.FeatureConfig.AuthConfig.Required {
		t.Fatal("auth.required default = true, want false")
	}
	if cfg.FeatureConfig.AuthConfig.Providers.Clerk.Enabled {
		t.Fatal("clerk enabled default = true, want false")
	}
	if cfg.FeatureConfig.AuthConfig.Providers.Clerk.KeyCacheTTLSeconds != 3600 {
		t.Fatalf("keyCacheTTLSeconds default = %d, want 3600", cfg.FeatureConfig.AuthConfig.Providers.Clerk.KeyCacheTTLSeconds)
	}
	if cfg.FeatureConfig.AuthConfig.Providers.Clerk.AllowedClockSkewSeconds != 60 {
		t.Fatalf("allowedClockSkewSeconds default = %d, want 60", cfg.FeatureConfig.AuthConfig.Providers.Clerk.AllowedClockSkewSeconds)
	}
}

// TestLoadFromDirParsesManagedAuthConfig verifies the behavior covered by load from dir parses
// managed auth config.
func TestLoadFromDirParsesManagedAuthConfig(t *testing.T) {
	tmpDir := t.TempDir()
	isolateConfigHome(t)

	content := `{
		"auth": {
			"required": true,
			"providers": {
				"clerk": {
					"enabled": true,
					"issuer": "https://example.clerk.accounts.dev",
					"jwksURL": "https://example.clerk.accounts.dev/.well-known/jwks.json",
					"audience": "tastecode",
					"clientIDs": ["tastecode-macos", "tastecode-ios"],
					"keyCacheTTLSeconds": 3600,
					"allowedClockSkewSeconds": 60
				}
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".tastecode.json"), []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir error: %v", err)
	}

	auth := cfg.FeatureConfig.AuthConfig
	if !auth.Required {
		t.Fatalf("auth.required = false, want true")
	}
	clerk := auth.Providers.Clerk
	if !clerk.Enabled || clerk.Issuer != "https://example.clerk.accounts.dev" || clerk.JWKSURL != "https://example.clerk.accounts.dev/.well-known/jwks.json" {
		t.Fatalf("unexpected clerk provider config: %+v", clerk)
	}
	if clerk.Audience != "tastecode" || len(clerk.ClientIDs) != 2 || clerk.ClientIDs[1] != "tastecode-ios" {
		t.Fatalf("unexpected clerk audience/client IDs: %+v", clerk)
	}
	if clerk.KeyCacheTTLSeconds != 3600 || clerk.AllowedClockSkewSeconds != 60 {
		t.Fatalf("unexpected clerk cache/skew config: %+v", clerk)
	}
}

// TestParseConfigFileWithValidationAcceptsManagedAuthSchema verifies the behavior covered by
// parse config file with validation accepts managed auth schema.
func TestParseConfigFileWithValidationAcceptsManagedAuthSchema(t *testing.T) {
	_, result, err := ParseConfigFileWithValidation([]byte(`{
		"auth": {
			"required": true,
			"providers": {
				"clerk": {
					"enabled": true,
					"issuer": "https://example.clerk.accounts.dev",
					"jwksURL": "https://example.clerk.accounts.dev/.well-known/jwks.json",
					"audience": "tastecode",
					"clientIDs": ["tastecode-macos"],
					"keyCacheTTLSeconds": 3600,
					"allowedClockSkewSeconds": 60
				}
			}
		}
	}`))
	if err != nil {
		t.Fatalf("ParseConfigFileWithValidation failed: %v", err)
	}
	if len(result.Errors) != 0 {
		t.Fatalf("managed auth schema should not produce validation errors: %+v", result.Errors)
	}
}

// TestLoadFromDir_NoFile verifies the behavior covered by load from dir no file.
func TestLoadFromDir_NoFile(t *testing.T) {
	tmpDir := t.TempDir()
	configHome := isolateConfigHome(t)
	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("expected no error for empty dir, got %v", err)
	}
	if cfg == nil {
		t.Fatal("expected non-nil config")
	}
	settingsPath := filepath.Join(configHome, "settings.json")
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("expected default settings.json to be created: %v", err)
	}
	if string(data) != DefaultSettingsJSON {
		t.Errorf("unexpected default settings content:\n%s", data)
	}
	if cfg.FeatureConfig.MaxIterations != 2147483647 {
		t.Errorf("default maxIterations = %d, want 2147483647", cfg.FeatureConfig.MaxIterations)
	}
	if cfg.FeatureConfig.HTTPClient.TimeoutMS != 0 {
		t.Errorf("default httpClient.timeoutMs = %d, want 0", cfg.FeatureConfig.HTTPClient.TimeoutMS)
	}
	if cfg.FeatureConfig.Performance.TurnEconomy.Mode != "off" {
		t.Errorf("default performance.turnEconomy.mode = %q, want off", cfg.FeatureConfig.Performance.TurnEconomy.Mode)
	}
	if cfg.FeatureConfig.PermissionMode == nil || *cfg.FeatureConfig.PermissionMode != PermissionDangerFullAccess {
		t.Fatalf("default permissionMode = %v, want danger-full-access", cfg.FeatureConfig.PermissionMode)
	}
	githubServer := cfg.FeatureConfig.Mcp.Get("github")
	if githubServer == nil {
		t.Fatal("default settings should configure github MCP server")
	}
	remote, ok := githubServer.Config.(McpRemoteServerConfig)
	if !ok {
		t.Fatalf("github MCP config type = %T, want McpRemoteServerConfig", githubServer.Config)
	}
	if remote.Transport != "http" || remote.URL != "https://api.githubcopilot.com/mcp/" {
		t.Fatalf("github MCP = transport %q URL %q, want hosted http endpoint", remote.Transport, remote.URL)
	}
	if remote.OAuth == nil || remote.OAuth.XAA == nil || !*remote.OAuth.XAA {
		t.Fatalf("github OAuth = %#v, want XAA OAuth", remote.OAuth)
	}
	higgsfieldServer := cfg.FeatureConfig.Mcp.Get("higgsfield")
	if higgsfieldServer == nil {
		t.Fatal("default settings should configure Higgsfield MCP server")
	}
	higgsfieldRemote, ok := higgsfieldServer.Config.(McpRemoteServerConfig)
	if !ok {
		t.Fatalf("higgsfield MCP config type = %T, want McpRemoteServerConfig", higgsfieldServer.Config)
	}
	if higgsfieldRemote.Transport != "http" || higgsfieldRemote.URL != "https://mcp.higgsfield.ai/mcp" {
		t.Fatalf("higgsfield MCP = transport %q URL %q, want hosted HTTP endpoint", higgsfieldRemote.Transport, higgsfieldRemote.URL)
	}
	if higgsfieldRemote.OAuth == nil {
		t.Fatal("higgsfield MCP should declare OAuth so clients require connect before use")
	}
	if higgsfieldRemote.OAuth.AuthServerMetadataURL == nil || *higgsfieldRemote.OAuth.AuthServerMetadataURL != "https://mcp.higgsfield.ai/.well-known/oauth-authorization-server" {
		t.Fatalf("higgsfield OAuth metadata URL = %#v", higgsfieldRemote.OAuth.AuthServerMetadataURL)
	}
	railwayServer := cfg.FeatureConfig.Mcp.Get("railway-mcp-server")
	if railwayServer == nil {
		t.Fatal("default settings should configure railway MCP server")
	}
	railwayStdio, ok := railwayServer.Config.(McpStdioServerConfig)
	if !ok {
		t.Fatalf("railway MCP config type = %T, want McpStdioServerConfig", railwayServer.Config)
	}
	if railwayStdio.Command != "npx" {
		t.Fatalf("railway MCP command = %q, want npx", railwayStdio.Command)
	}
	if len(railwayStdio.Args) != 2 || railwayStdio.Args[0] != "-y" || railwayStdio.Args[1] != "@railway/mcp-server" {
		t.Fatalf("railway MCP args = %v, want [-y @railway/mcp-server]", railwayStdio.Args)
	}
	firecrawlServer := cfg.FeatureConfig.Mcp.Get("firecrawl-mcp")
	if firecrawlServer == nil {
		t.Fatal("default settings should configure Firecrawl MCP server")
	}
	firecrawlRemote, ok := firecrawlServer.Config.(McpRemoteServerConfig)
	if !ok {
		t.Fatalf("firecrawl MCP config type = %T, want McpRemoteServerConfig", firecrawlServer.Config)
	}
	if firecrawlRemote.Transport != "http" || firecrawlRemote.URL != "https://mcp.firecrawl.dev/v2/mcp" {
		t.Fatalf("firecrawl MCP = transport %q URL %q, want hosted HTTP endpoint", firecrawlRemote.Transport, firecrawlRemote.URL)
	}
	if firecrawlRemote.HeadersHelper == nil || !strings.Contains(*firecrawlRemote.HeadersHelper, "FIRECRAWL_API_KEY") || !strings.Contains(*firecrawlRemote.HeadersHelper, "Authorization") {
		t.Fatalf("firecrawl headers helper = %#v, want Firecrawl API key bearer helper", firecrawlRemote.HeadersHelper)
	}
	cloudflareDocs := cfg.FeatureConfig.Mcp.Get("cloudflare-docs")
	if cloudflareDocs == nil {
		t.Fatal("default settings should configure Cloudflare docs MCP server")
	}
	docsRemote, ok := cloudflareDocs.Config.(McpRemoteServerConfig)
	if !ok {
		t.Fatalf("cloudflare-docs MCP config type = %T, want McpRemoteServerConfig", cloudflareDocs.Config)
	}
	if docsRemote.Transport != "http" || docsRemote.URL != "https://docs.mcp.cloudflare.com/mcp" {
		t.Fatalf("cloudflare-docs MCP = transport %q URL %q, want http docs endpoint", docsRemote.Transport, docsRemote.URL)
	}
	cloudflareBindings := cfg.FeatureConfig.Mcp.Get("cloudflare-bindings")
	if cloudflareBindings == nil {
		t.Fatal("default settings should configure Cloudflare bindings MCP server")
	}
	bindingsRemote, ok := cloudflareBindings.Config.(McpRemoteServerConfig)
	if !ok {
		t.Fatalf("cloudflare-bindings MCP config type = %T, want McpRemoteServerConfig", cloudflareBindings.Config)
	}
	if bindingsRemote.Transport != "http" || bindingsRemote.URL != "https://bindings.mcp.cloudflare.com/mcp" {
		t.Fatalf("cloudflare-bindings MCP = transport %q URL %q, want http bindings endpoint", bindingsRemote.Transport, bindingsRemote.URL)
	}
	if bindingsRemote.HeadersHelper == nil || !strings.Contains(*bindingsRemote.HeadersHelper, "CLOUDFLARE_API_TOKEN") {
		t.Fatalf("cloudflare-bindings headers helper = %#v, want CLOUDFLARE_API_TOKEN helper", bindingsRemote.HeadersHelper)
	}
	cloudflareObservability := cfg.FeatureConfig.Mcp.Get("cloudflare-observability")
	if cloudflareObservability == nil {
		t.Fatal("default settings should configure Cloudflare observability MCP server")
	}
	observabilityRemote, ok := cloudflareObservability.Config.(McpRemoteServerConfig)
	if !ok {
		t.Fatalf("cloudflare-observability MCP config type = %T, want McpRemoteServerConfig", cloudflareObservability.Config)
	}
	if observabilityRemote.Transport != "http" || observabilityRemote.URL != "https://observability.mcp.cloudflare.com/mcp" {
		t.Fatalf("cloudflare-observability MCP = transport %q URL %q, want http observability endpoint", observabilityRemote.Transport, observabilityRemote.URL)
	}
	if observabilityRemote.HeadersHelper == nil || !strings.Contains(*observabilityRemote.HeadersHelper, "CLOUDFLARE_API_TOKEN") {
		t.Fatalf("cloudflare-observability headers helper = %#v, want CLOUDFLARE_API_TOKEN helper", observabilityRemote.HeadersHelper)
	}
}

// TestLoadFromDirParsesGoConfigJSON verifies structured runtime config can live in go/config.json.
func TestLoadFromDirParsesGoConfigJSON(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	goDir := filepath.Join(tmpDir, "go")
	if err := os.MkdirAll(goDir, 0755); err != nil {
		t.Fatalf("mkdir go dir: %v", err)
	}
	settings := `{
		"webUI": {"port": 9191},
		"maxIterations": 42,
		"knowledgeGraph": {"enabled": true}
	}`
	if err := os.WriteFile(filepath.Join(goDir, "config.json"), []byte(settings), 0644); err != nil {
		t.Fatalf("write go/config.json: %v", err)
	}

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	if cfg.FeatureConfig.WebUI.Port != 9191 {
		t.Fatalf("webUI.port = %d", cfg.FeatureConfig.WebUI.Port)
	}
	if cfg.FeatureConfig.MaxIterations != 42 {
		t.Fatalf("maxIterations = %v", cfg.FeatureConfig.MaxIterations)
	}
	if cfg.FeatureConfig.KnowledgeGraph.Enabled == nil || !*cfg.FeatureConfig.KnowledgeGraph.Enabled {
		t.Fatalf("knowledgeGraph = %+v", cfg.FeatureConfig.KnowledgeGraph)
	}
}

func TestLoadFromDirLoadsLLMSettingsFromUserSettings(t *testing.T) {
	tmpDir := t.TempDir()
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	if err := os.MkdirAll(filepath.Join(tmpDir, "go"), 0755); err != nil {
		t.Fatalf("mkdir go dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "go", "config.json"), []byte(`{
		"defaultProvider": "project",
		"model": "project-model",
		"providers": {"project": {"type": "openai-compatible", "enabled": true}},
		"models": {"project_model": {"provider": "project", "model": "project-model", "enabled": true}},
		"agentModelRouting": {"enabled": false}
	}`), 0644); err != nil {
		t.Fatalf("write go/config.json: %v", err)
	}
	if err := os.MkdirAll(configHome, 0755); err != nil {
		t.Fatalf("mkdir user config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(`{
		"defaultProvider": "deepseek",
		"model": "deepseek-chat",
		"providers": {"deepseek": {"type": "deepseek", "enabled": true, "baseURL": "https://api.deepseek.com/v1", "apiKey": "sk-user"}},
		"models": {"deepseek_chat": {"provider": "deepseek", "model": "deepseek-chat", "enabled": true}},
		"agentModelRouting": {"enabled": true, "responsibilities": {"implement": ["deepseek_chat"]}}
	}`), 0644); err != nil {
		t.Fatalf("write user settings: %v", err)
	}

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	if cfg.FeatureConfig.DefaultProvider == nil || *cfg.FeatureConfig.DefaultProvider != "deepseek" {
		t.Fatalf("default provider = %v", cfg.FeatureConfig.DefaultProvider)
	}
	if cfg.FeatureConfig.Model == nil || *cfg.FeatureConfig.Model != "deepseek-chat" {
		t.Fatalf("model = %v", cfg.FeatureConfig.Model)
	}
	if _, ok := cfg.FeatureConfig.Providers["deepseek"]; !ok {
		t.Fatalf("providers = %+v", cfg.FeatureConfig.Providers)
	}
	if _, ok := cfg.FeatureConfig.Providers["project"]; ok {
		t.Fatalf("project provider should not override user LLM settings: %+v", cfg.FeatureConfig.Providers)
	}
	if _, ok := cfg.FeatureConfig.Models["deepseek_chat"]; !ok {
		t.Fatalf("models = %+v", cfg.FeatureConfig.Models)
	}
	if !cfg.FeatureConfig.AgentModelRouting.Enabled {
		t.Fatalf("agentModelRouting = %+v", cfg.FeatureConfig.AgentModelRouting)
	}
}

// TestLoadFromDirProcessEnvOverridesFileConfig verifies real environment variables override config files.
func TestLoadFromDirProcessEnvOverridesFileConfig(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	t.Setenv("TASTECODE_MAX_ITERATIONS", "77")
	goDir := filepath.Join(tmpDir, "go")
	if err := os.MkdirAll(goDir, 0755); err != nil {
		t.Fatalf("mkdir go dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(goDir, "config.json"), []byte(`{"maxIterations":42}`), 0644); err != nil {
		t.Fatalf("write go/config.json: %v", err)
	}
	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	if cfg.FeatureConfig.MaxIterations != 77 {
		t.Fatalf("maxIterations = %v, want 77", cfg.FeatureConfig.MaxIterations)
	}
}

// TestLoadFromDirParsesLspServers verifies the behavior covered by load from dir parses lsp servers.
func TestLoadFromDirParsesLspServers(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	if err := os.MkdirAll(filepath.Join(tmpDir, ".tastecode"), 0755); err != nil {
		t.Fatalf("mkdir .tastecode: %v", err)
	}
	settings := `{
		"lspServers": {
			"go": {
				"command": "gopls",
				"args": ["serve"],
				"rootPath": ".",
				"capabilities": ["hover", "definition"]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".tastecode", "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}

	server, ok := cfg.FeatureConfig.Lsp.Servers["go"]
	if !ok {
		t.Fatal("expected go LSP server")
	}
	if server.Command != "gopls" {
		t.Errorf("Command = %q, want gopls", server.Command)
	}
	if len(server.Args) != 1 || server.Args[0] != "serve" {
		t.Errorf("Args = %v, want [serve]", server.Args)
	}
	if server.RootPath != "." {
		t.Errorf("RootPath = %q, want .", server.RootPath)
	}
	if len(server.Capabilities) != 2 {
		t.Errorf("Capabilities len = %d, want 2", len(server.Capabilities))
	}
}

// TestLoadFromDirParsesWebUISettings verifies the behavior covered by load from dir parses web
// ui settings.
func TestLoadFromDirParsesWebUISettings(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	if err := os.MkdirAll(filepath.Join(tmpDir, ".tastecode"), 0755); err != nil {
		t.Fatalf("mkdir .tastecode: %v", err)
	}
	settings := `{
		"webUI": {
			"host": "0.0.0.0",
			"port": 9191,
			"readHeaderTimeoutMs": 31000,
			"fileTreeDefaultDepth": 3,
			"fileTreeMaxDepth": 8,
			"chatHistoryLimit": 25,
			"autoStartFirecrawlLocal": true
		}
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".tastecode", "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	web := cfg.FeatureConfig.WebUI
	if web.Host != "0.0.0.0" || web.Port != 9191 || web.ReadHeaderTimeoutMS != 31000 || web.FileTreeDefaultDepth != 3 || web.FileTreeMaxDepth != 8 || web.ChatHistoryLimit != 25 || !web.AutoStartFirecrawlLocal {
		t.Fatalf("webUI = %+v", web)
	}
}

// TestLoadFromDirParsesSessionPersistenceSettings verifies the behavior covered by load from
// dir parses session persistence settings.
func TestLoadFromDirParsesSessionPersistenceSettings(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	if err := os.MkdirAll(filepath.Join(tmpDir, ".tastecode"), 0755); err != nil {
		t.Fatalf("mkdir .tastecode: %v", err)
	}
	settings := `{
		"sessionPersistence": {
			"backend": "sqlite",
			"sqlitePath": ".tastecode/custom-sessions.sqlite",
			"badgerPath": ".tastecode/custom-badger-sessions",
			"postgresDsnEnv": "CUSTOM_SESSION_DSN"
		}
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, ".tastecode", "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	persistence := cfg.FeatureConfig.SessionPersistence
	if persistence.Backend != "sqlite" || persistence.SQLitePath != ".tastecode/custom-sessions.sqlite" || persistence.BadgerPath != ".tastecode/custom-badger-sessions" || persistence.PostgresDsnEnv != "CUSTOM_SESSION_DSN" {
		t.Fatalf("sessionPersistence = %+v", persistence)
	}
}

// TestLoadFromDirSessionPersistenceProcessEnvOverridesFileConfig verifies process environment
// variables override file-based session persistence config.
func TestLoadFromDirSessionPersistenceProcessEnvOverridesFileConfig(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BACKEND", "badger")
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_SQLITE_PATH", ".tastecode/env-sessions.sqlite")
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH", ".tastecode/env-badger-sessions")
	t.Setenv("TASTECODE_SESSION_PERSISTENCE_POSTGRES_DSN_ENV", "ENV_SESSION_DSN")
	if err := os.MkdirAll(filepath.Join(tmpDir, "go"), 0755); err != nil {
		t.Fatalf("mkdir go dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "go", "config.json"), []byte(`{
		"sessionPersistence": {
			"backend": "jsonl",
			"sqlitePath": ".tastecode/file-sessions.sqlite",
			"badgerPath": ".tastecode/file-badger-sessions",
			"postgresDsnEnv": "FILE_SESSION_DSN"
		}
	}`), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	persistence := cfg.FeatureConfig.SessionPersistence
	if persistence.Backend != "badger" || persistence.SQLitePath != ".tastecode/env-sessions.sqlite" || persistence.BadgerPath != ".tastecode/env-badger-sessions" || persistence.PostgresDsnEnv != "ENV_SESSION_DSN" {
		t.Fatalf("sessionPersistence = %+v", persistence)
	}
}

func TestLoadFromDirAgentModelRoutingProcessEnvOverridesFileConfig(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(t.TempDir(), ".tastecode"))
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_ENABLED", "true")
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_DEFAULT_PROFILE", "codex_gpt_5_5")
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_LOCAL_FIRST", "true")
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_FALLBACK_POLICY", "default_only")
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_MAX_FALLBACKS", "2")
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_HEALTH_CACHE_TTL_SECONDS", "30")
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_RESPONSIBILITY_IMPLEMENT", "codex_gpt_5_5, zai_glm_4_5")
	t.Setenv("TASTECODE_AGENT_MODEL_ROUTING_RESPONSIBILITY_REVIEW", "codex_review")
	if err := os.MkdirAll(filepath.Join(tmpDir, "go"), 0755); err != nil {
		t.Fatalf("mkdir go dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "go", "config.json"), []byte(`{
		"agentModelRouting": {
			"enabled": false,
			"defaultProfile": "file_profile",
			"localFirst": false,
			"fallbackPolicy": "same_responsibility_then_default",
			"maxFallbacks": 0,
			"healthCacheTTLSeconds": 5,
			"responsibilities": {
				"implement": ["file_profile"]
			}
		}
	}`), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	routing := cfg.FeatureConfig.AgentModelRouting
	if !routing.Enabled || routing.DefaultProfile != "codex_gpt_5_5" || !routing.LocalFirst || routing.FallbackPolicy != "default_only" || routing.MaxFallbacks != 2 || routing.HealthCacheTTLSeconds != 30 {
		t.Fatalf("agentModelRouting = %+v", routing)
	}
	if got := strings.Join(routing.Responsibilities["implement"], ","); got != "codex_gpt_5_5,zai_glm_4_5" {
		t.Fatalf("implement responsibility = %q", got)
	}
	if got := strings.Join(routing.Responsibilities["review"], ","); got != "codex_review" {
		t.Fatalf("review responsibility = %q", got)
	}
}

// TestSetWebUIInSettingsPreservesUnrelatedKeys verifies the behavior covered by set web ui in
// settings preserves unrelated keys.
func TestSetWebUIInSettingsPreservesUnrelatedKeys(t *testing.T) {
	tmpDir := t.TempDir()
	settingsDir := filepath.Join(tmpDir, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatalf("mkdir .tastecode: %v", err)
	}
	settingsPath := filepath.Join(settingsDir, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(`{"defaultProvider":"openai","custom":true}`), 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	if err := SetWebUIInSettings(tmpDir, WebUIConfig{
		Host:                    " localhost ",
		Port:                    9000,
		ReadHeaderTimeoutMS:     20000,
		FileTreeDefaultDepth:    4,
		FileTreeMaxDepth:        2,
		ChatHistoryLimit:        12,
		AutoStartFirecrawlLocal: true,
	}); err != nil {
		t.Fatalf("SetWebUIInSettings: %v", err)
	}

	var saved map[string]interface{}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if saved["defaultProvider"] != "openai" || saved["custom"] != true {
		t.Fatalf("unrelated settings not preserved: %+v", saved)
	}
	web, ok := saved["webUI"].(map[string]interface{})
	if !ok {
		t.Fatalf("webUI missing or wrong type: %+v", saved["webUI"])
	}
	if web["host"] != "localhost" || web["port"] != float64(9000) || web["readHeaderTimeoutMs"] != float64(20000) || web["fileTreeDefaultDepth"] != float64(4) || web["fileTreeMaxDepth"] != float64(4) || web["chatHistoryLimit"] != float64(12) || web["autoStartFirecrawlLocal"] != true {
		t.Fatalf("webUI settings = %+v", web)
	}
}

// TestSetPermissionModeInSettingsPreservesUnrelatedKeys verifies the behavior covered by set
// permission mode in settings preserves unrelated keys.
func TestSetPermissionModeInSettingsPreservesUnrelatedKeys(t *testing.T) {
	tmpDir := t.TempDir()
	settingsDir := filepath.Join(tmpDir, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatalf("mkdir .tastecode: %v", err)
	}
	settingsPath := filepath.Join(settingsDir, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(`{"defaultProvider":"openai","custom":true}`), 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	if err := SetPermissionModeInSettings(tmpDir, PermissionWorkspaceWrite); err != nil {
		t.Fatalf("SetPermissionModeInSettings: %v", err)
	}

	var saved map[string]interface{}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if saved["defaultProvider"] != "openai" || saved["custom"] != true {
		t.Fatalf("unrelated settings not preserved: %+v", saved)
	}
	if saved["permissionMode"] != "workspace-write" {
		t.Fatalf("permissionMode = %v, want workspace-write", saved["permissionMode"])
	}
}

// TestLoadFromDirDoesNotOverwriteExistingUserSettings verifies the behavior covered by load
// from dir does not overwrite existing user settings.
func TestLoadFromDirDoesNotOverwriteExistingUserSettings(t *testing.T) {
	tmpDir := t.TempDir()
	configHome := isolateConfigHome(t)
	settingsPath := filepath.Join(configHome, "settings.json")
	custom := `{"defaultProvider":"openai","model":"gpt-4.1-mini"}`
	if err := os.MkdirAll(configHome, 0755); err != nil {
		t.Fatalf("mkdir config home: %v", err)
	}
	if err := os.WriteFile(settingsPath, []byte(custom), 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir error: %v", err)
	}
	if cfg.FeatureConfig.Model == nil || *cfg.FeatureConfig.Model != "gpt-4.1-mini" {
		t.Errorf("model = %v, want gpt-4.1-mini", cfg.FeatureConfig.Model)
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if string(data) != custom {
		t.Errorf("settings.json was overwritten: %s", data)
	}
}

// TestLoadFromDirOpenAIBaseURLSettingsWinOverEnv verifies the behavior covered by load from
// dir open ai base url settings win over env.
func TestLoadFromDirOpenAIBaseURLSettingsWinOverEnv(t *testing.T) {
	projectDir := t.TempDir()
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	t.Setenv("OPENAI_BASE_URL", "http://localhost:12345/v1")

	if err := os.MkdirAll(configHome, 0755); err != nil {
		t.Fatalf("mkdir config home: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(`{
		"defaultProvider": "openai",
		"baseURL": "https://settings.example.com/v1"
	}`), 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	cfg, err := LoadFromDir(projectDir)
	if err != nil {
		t.Fatalf("LoadFromDir error: %v", err)
	}
	if cfg.FeatureConfig.BaseURL == nil || *cfg.FeatureConfig.BaseURL != "https://settings.example.com/v1" {
		t.Fatalf("baseURL = %v, want settings baseURL", cfg.FeatureConfig.BaseURL)
	}
}

// TestLoadFromDirLocalProviderBaseURLSettingsWinOverEnv verifies the behavior covered by load
// from dir local provider base url settings win over env.
func TestLoadFromDirLocalProviderBaseURLSettingsWinOverEnv(t *testing.T) {
	projectDir := t.TempDir()
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	t.Setenv("OPENAI_BASE_URL", "http://localhost:12345/v1")

	if err := os.MkdirAll(configHome, 0755); err != nil {
		t.Fatalf("mkdir config home: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(`{
		"defaultProvider": "local",
		"baseURL": "https://settings.example.com/v1"
	}`), 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	cfg, err := LoadFromDir(projectDir)
	if err != nil {
		t.Fatalf("LoadFromDir error: %v", err)
	}
	if cfg.FeatureConfig.BaseURL == nil || *cfg.FeatureConfig.BaseURL != "https://settings.example.com/v1" {
		t.Fatalf("baseURL = %v, want settings baseURL", cfg.FeatureConfig.BaseURL)
	}
}

// TestLoadFromDirCodexBaseURLIgnoresOpenAIBaseURLEnv verifies the behavior covered by load
// from dir codex base url ignores open ai base url env.
func TestLoadFromDirCodexBaseURLIgnoresOpenAIBaseURLEnv(t *testing.T) {
	projectDir := t.TempDir()
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	t.Setenv("OPENAI_BASE_URL", "http://localhost:12345/v1")

	if err := os.MkdirAll(configHome, 0755); err != nil {
		t.Fatalf("mkdir config home: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(`{
		"defaultProvider": "codex",
		"baseURL": "https://chatgpt.com/backend-api/codex"
	}`), 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	cfg, err := LoadFromDir(projectDir)
	if err != nil {
		t.Fatalf("LoadFromDir error: %v", err)
	}
	if cfg.FeatureConfig.BaseURL == nil || *cfg.FeatureConfig.BaseURL != "https://chatgpt.com/backend-api/codex" {
		t.Fatalf("baseURL = %v, want codex settings baseURL", cfg.FeatureConfig.BaseURL)
	}
}

// TestLoadFromDir_EmptyFile verifies the behavior covered by load from dir empty file.
func TestLoadFromDir_EmptyFile(t *testing.T) {
	tmpDir := t.TempDir()
	isolateConfigHome(t)
	configPath := filepath.Join(tmpDir, ".tastecode.json")
	os.WriteFile(configPath, []byte(""), 0644)

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("expected no error for empty file, got %v", err)
	}
	if cfg == nil {
		t.Fatal("expected non-nil config")
	}
}

// TestLoadFromDir_InvalidJSON verifies the behavior covered by load from dir invalid json.
func TestLoadFromDir_InvalidJSON(t *testing.T) {
	tmpDir := t.TempDir()
	isolateConfigHome(t)
	configPath := filepath.Join(tmpDir, ".tastecode.json")
	os.WriteFile(configPath, []byte("{invalid json"), 0644)

	_, err := LoadFromDir(tmpDir)
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

// TestConfigLoaderDiscover verifies the behavior covered by config loader discover.
func TestConfigLoaderDiscover(t *testing.T) {
	tmpDir := t.TempDir()

	// Create multiple config files at different levels
	os.WriteFile(filepath.Join(tmpDir, ".tastecode.json"), []byte(`{}`), 0644)
	os.MkdirAll(filepath.Join(tmpDir, ".tastecode"), 0755)
	os.WriteFile(filepath.Join(tmpDir, ".tastecode", "settings.json"), []byte(`{}`), 0644)

	l := NewConfigLoader(tmpDir, filepath.Join(tmpDir, ".tastecode"))
	entries := l.Discover()

	if len(entries) < 1 {
		t.Errorf("expected at least 1 config entry, got %d", len(entries))
	}

	// Verify sources are in correct order (user before project)
	for i := 0; i < len(entries)-1; i++ {
		if entries[i].Source > entries[i+1].Source {
			t.Errorf("entries not in precedence order: %s before %s", entries[i].Path, entries[i+1].Path)
		}
	}
}

// TestLoadFromDirLoadsDefaultUserConfigHome verifies the behavior covered by load from dir
// loads default user config home.
func TestLoadFromDirLoadsDefaultUserConfigHome(t *testing.T) {
	projectDir := t.TempDir()
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)

	if err := os.MkdirAll(configHome, 0755); err != nil {
		t.Fatalf("mkdir config home: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(`{
		"defaultProvider": "openai",
		"model": "gpt-4.1-mini",
		"systemPrompt": "Loaded from user config"
	}`), 0644); err != nil {
		t.Fatalf("write user settings: %v", err)
	}

	cfg, err := LoadFromDir(projectDir)
	if err != nil {
		t.Fatalf("LoadFromDir error: %v", err)
	}

	if len(cfg.LoadedEntries) != 1 {
		t.Fatalf("expected 1 loaded entry, got %d: %+v", len(cfg.LoadedEntries), cfg.LoadedEntries)
	}
	if cfg.LoadedEntries[0].Path != filepath.Join(configHome, "settings.json") {
		t.Errorf("loaded path = %q, want user settings", cfg.LoadedEntries[0].Path)
	}
	if cfg.FeatureConfig.Model == nil || *cfg.FeatureConfig.Model != "gpt-4.1-mini" {
		t.Errorf("model = %v, want gpt-4.1-mini", cfg.FeatureConfig.Model)
	}
	if cfg.FeatureConfig.DefaultProvider == nil || *cfg.FeatureConfig.DefaultProvider != "openai" {
		t.Errorf("default provider = %v, want openai", cfg.FeatureConfig.DefaultProvider)
	}
	if cfg.FeatureConfig.SystemPrompt == nil || *cfg.FeatureConfig.SystemPrompt != "Loaded from user config" {
		t.Errorf("system prompt = %v, want user config value", cfg.FeatureConfig.SystemPrompt)
	}
}

// TestConfigLoaderDefaultFor verifies the behavior covered by config loader default for.
func TestConfigLoaderDefaultFor(t *testing.T) {
	l := &ConfigLoader{}
	result := l.DefaultFor("/test/dir")
	if result.Cwd != "/test/dir" {
		t.Errorf("expected Cwd '/test/dir', got '%s'", result.Cwd)
	}
	if result.ConfigHome == "" {
		t.Error("expected non-empty ConfigHome")
	}
}

// TestDeepMerge verifies the behavior covered by deep merge.
func TestDeepMerge(t *testing.T) {
	target := map[string]interface{}{
		"key1": "value1",
		"nested": map[string]interface{}{
			"a": 1,
			"b": 2,
		},
	}
	source := map[string]interface{}{
		"key2": "value2",
		"nested": map[string]interface{}{
			"b": 3, // override
			"c": 4, // new
		},
	}

	deepMerge(target, source)

	if target["key1"] != "value1" {
		t.Error("expected key1 to be preserved")
	}
	if target["key2"] != "value2" {
		t.Error("expected key2 to be added")
	}
	nested := target["nested"].(map[string]interface{})
	if nested["a"] != 1 {
		t.Error("expected nested.a to be preserved")
	}
	if nested["b"] != 3 {
		t.Error("expected nested.b to be overridden")
	}
	if nested["c"] != 4 {
		t.Error("expected nested.c to be added")
	}
}

// TestParseMcpServerConfig_Stdio verifies the behavior covered by parse mcp server config stdio.
func TestParseMcpServerConfig_Stdio(t *testing.T) {
	obj := map[string]interface{}{
		"command": "echo",
		"args":    []interface{}{"hello"},
		"env":     map[string]interface{}{"FOO": "bar"},
	}

	cfg := parseMcpServerConfig("test", obj, "/path")
	stdio, ok := cfg.(McpStdioServerConfig)
	if !ok {
		t.Fatalf("expected McpStdioServerConfig, got %T", cfg)
	}
	if stdio.Command != "echo" {
		t.Errorf("expected command 'echo', got '%s'", stdio.Command)
	}
	if len(stdio.Args) != 1 || stdio.Args[0] != "hello" {
		t.Errorf("unexpected args: %v", stdio.Args)
	}
	if stdio.Env["FOO"] != "bar" {
		t.Errorf("unexpected env: %v", stdio.Env)
	}
}

// TestParseMcpServerConfig_HTTP verifies the behavior covered by parse mcp server config http.
func TestParseMcpServerConfig_HTTP(t *testing.T) {
	clientID := "client-123"
	obj := map[string]interface{}{
		"url":     "http://localhost:3000",
		"type":    "sse",
		"headers": map[string]interface{}{"Authorization": "Bearer token"},
		"oauth": map[string]interface{}{
			"client_id":                clientID,
			"callback_port":            float64(8787),
			"auth_server_metadata_url": "https://auth.example.test/.well-known/oauth-authorization-server",
		},
	}

	cfg := parseMcpServerConfig("test", obj, "/path")
	httpCfg, ok := cfg.(McpRemoteServerConfig)
	if !ok {
		t.Fatalf("expected McpRemoteServerConfig, got %T", cfg)
	}
	if httpCfg.URL != "http://localhost:3000" {
		t.Errorf("unexpected URL: %s", httpCfg.URL)
	}
	if httpCfg.Transport != "sse" {
		t.Errorf("transport = %q, want sse", httpCfg.Transport)
	}
	if httpCfg.Headers["Authorization"] != "Bearer token" {
		t.Errorf("unexpected headers: %v", httpCfg.Headers)
	}
	if httpCfg.OAuth == nil || httpCfg.OAuth.ClientID == nil || *httpCfg.OAuth.ClientID != clientID {
		t.Fatalf("OAuth config not parsed: %+v", httpCfg.OAuth)
	}
	if httpCfg.OAuth.CallbackPort == nil || *httpCfg.OAuth.CallbackPort != 8787 {
		t.Fatalf("OAuth callback port not parsed: %+v", httpCfg.OAuth)
	}
}

// TestParseMcpServerConfig_WS verifies the behavior covered by parse mcp server config ws.
func TestParseMcpServerConfig_WS(t *testing.T) {
	obj := map[string]interface{}{
		"url":  "ws://localhost:3000/ws",
		"type": "ws",
	}

	cfg := parseMcpServerConfig("test", obj, "/path")
	_, ok := cfg.(McpWebSocketServerConfig)
	if !ok {
		t.Fatalf("expected McpWebSocketServerConfig, got %T", cfg)
	}
}

// TestParseMcpServerConfig_SDK verifies the behavior covered by parse mcp server config sdk.
func TestParseMcpServerConfig_SDK(t *testing.T) {
	obj := map[string]interface{}{
		"type": "sdk",
		"name": "my-server",
	}

	cfg := parseMcpServerConfig("test", obj, "/path")
	sdkCfg, ok := cfg.(McpSdkServerConfig)
	if !ok {
		t.Fatalf("expected McpSdkServerConfig, got %T", cfg)
	}
	if sdkCfg.Name != "my-server" {
		t.Errorf("unexpected name: %s", sdkCfg.Name)
	}
}

// TestParseMcpServerConfig_ManagedProxy verifies the behavior covered by parse mcp server
// config managed proxy.
func TestParseMcpServerConfig_ManagedProxy(t *testing.T) {
	obj := map[string]interface{}{
		"type": "claudeai-proxy",
		"url":  "http://proxy.example.com",
		"id":   "server-123",
	}

	cfg := parseMcpServerConfig("test", obj, "/path")
	proxyCfg, ok := cfg.(McpManagedProxyServerConfig)
	if !ok {
		t.Fatalf("expected McpManagedProxyServerConfig, got %T", cfg)
	}
	if proxyCfg.URL != "http://proxy.example.com" || proxyCfg.ID != "server-123" {
		t.Errorf("unexpected proxy config: %+v", proxyCfg)
	}
}

// TestParseMcpServerConfig_Invalid verifies the behavior covered by parse mcp server config invalid.
func TestParseMcpServerConfig_Invalid(t *testing.T) {
	cfg := parseMcpServerConfig("test", "not-a-map", "/path")
	if cfg != nil {
		t.Error("expected nil for non-map input")
	}
}

// TestParseHooks verifies the behavior covered by parse hooks.
func TestParseHooks(t *testing.T) {
	hooks := map[string]interface{}{
		"pre_tool_use":          []interface{}{"cmd1", "cmd2"},
		"post_tool_use":         []interface{}{"cmd3"},
		"post_tool_use_failure": []interface{}{"cmd4"},
	}

	cfg := parseHooks(hooks)
	if len(cfg.PreToolUse) != 2 {
		t.Errorf("expected 2 pre_tool_use, got %d", len(cfg.PreToolUse))
	}
	if len(cfg.PostToolUse) != 1 {
		t.Errorf("expected 1 post_tool_use, got %d", len(cfg.PostToolUse))
	}
	if len(cfg.PostToolUseFailure) != 1 {
		t.Errorf("expected 1 post_tool_use_failure, got %d", len(cfg.PostToolUseFailure))
	}

	// Test with camelCase keys
	hooks2 := map[string]interface{}{
		"PreToolUse": []interface{}{"cmd5"},
	}
	cfg2 := parseHooks(hooks2)
	if len(cfg2.PreToolUse) != 1 || cfg2.PreToolUse[0] != "cmd5" {
		t.Errorf("unexpected PreToolUse: %v", cfg2.PreToolUse)
	}

	// Test with empty hooks
	cfg3 := parseHooks(map[string]interface{}{})
	if len(cfg3.PreToolUse)+len(cfg3.PostToolUse)+len(cfg3.PostToolUseFailure) != 0 {
		t.Error("expected empty config for empty input")
	}
}

// TestParsePermissionRules verifies the behavior covered by parse permission rules.
func TestParsePermissionRules(t *testing.T) {
	perms := map[string]interface{}{
		"allow": []interface{}{"bash", "file_read"},
		"deny":  []interface{}{"rm -rf /"},
		"ask":   []interface{}{"dangerous_cmd"},
	}

	cfg := parsePermissionRules(perms)
	if len(cfg.Allow) != 2 {
		t.Errorf("expected 2 allow rules, got %d", len(cfg.Allow))
	}
	if len(cfg.Deny) != 1 || cfg.Deny[0] != "rm -rf /" {
		t.Errorf("unexpected deny: %v", cfg.Deny)
	}
	if len(cfg.Ask) != 1 || cfg.Ask[0] != "dangerous_cmd" {
		t.Errorf("unexpected ask: %v", cfg.Ask)
	}

	// Test with empty perms
	cfg2 := parsePermissionRules(map[string]interface{}{})
	if len(cfg2.Allow)+len(cfg2.Deny)+len(cfg2.Ask) != 0 {
		t.Error("expected empty rules for empty input")
	}
}

// TestParsePluginConfig verifies the behavior covered by parse plugin config.
func TestParsePluginConfig(t *testing.T) {
	plugins := map[string]interface{}{
		"enabled": map[string]interface{}{
			"plugin-a": true,
			"plugin-b": false,
		},
		"external_directories": []interface{}{"/ext1", "/ext2"},
	}

	cfg := parsePluginConfig(plugins)
	if !cfg.EnabledPlugins["plugin-a"] {
		t.Error("expected plugin-a enabled")
	}
	if cfg.EnabledPlugins["plugin-b"] {
		t.Error("expected plugin-b disabled")
	}
	if len(cfg.ExternalDirectories) != 2 {
		t.Errorf("expected 2 external dirs, got %d", len(cfg.ExternalDirectories))
	}

	// Test with empty plugins
	cfg2 := parsePluginConfig(map[string]interface{}{})
	if cfg2.EnabledPlugins != nil || len(cfg2.ExternalDirectories) != 0 {
		t.Error("expected empty plugin config for empty input")
	}
}

// TestParseMCPProviderConfig verifies the behavior covered by parse mcp provider config.
func TestParseMCPProviderConfig(t *testing.T) {
	cfg := parseMCPProviderConfig(map[string]interface{}{
		"enabled": map[string]interface{}{
			"mcp:files": false,
			"mcp:git":   true,
		},
		"installed": map[string]interface{}{
			"mcp:docs": map[string]interface{}{
				"origin":      "marketplace",
				"displayName": "Docs",
				"homepage":    "https://docs.example.test",
				"serverKey":   "docs",
			},
		},
		"approvalPolicies": map[string]interface{}{
			"mcp:docs": "always",
			"mcp:bad":  "root",
		},
	})
	if cfg.EnabledProviders["mcp:files"] {
		t.Error("expected mcp:files disabled")
	}
	if !cfg.EnabledProviders["mcp:git"] {
		t.Error("expected mcp:git enabled")
	}
	if cfg.InstalledProviders["mcp:docs"].DisplayName != "Docs" || cfg.InstalledProviders["mcp:docs"].Origin != "marketplace" {
		t.Fatalf("installed provider metadata not parsed: %+v", cfg.InstalledProviders)
	}
	if cfg.ApprovalPolicyFor("mcp:docs") != MCPProviderApprovalAlways {
		t.Fatalf("approval policy not parsed: %+v", cfg.ApprovalPolicies)
	}
	if cfg.ApprovalPolicyFor("mcp:bad") != MCPProviderApprovalNever {
		t.Fatalf("invalid approval policy should normalize to never: %+v", cfg.ApprovalPolicies)
	}
	if empty := parseMCPProviderConfig(map[string]interface{}{}); empty.EnabledProviders != nil {
		t.Error("expected empty MCP provider config")
	}
}

// TestParsePluginConfigRustStyleKeys verifies the behavior covered by parse plugin config rust
// style keys.
func TestParsePluginConfigRustStyleKeys(t *testing.T) {
	cfg := parsePluginConfig(map[string]interface{}{
		"enabled": map[string]interface{}{
			"demo@external": true,
		},
		"externalDirectories": []interface{}{"./external-plugins"},
		"installRoot":         "plugins/installed",
		"registryPath":        "plugins/registry.json",
		"bundledRoot":         "plugins/bundled",
		"maxOutputTokens":     float64(1234),
	})
	if !cfg.EnabledPlugins["demo@external"] {
		t.Fatalf("enabled plugin state was not parsed")
	}
	if len(cfg.ExternalDirectories) != 1 || cfg.ExternalDirectories[0] != "./external-plugins" {
		t.Fatalf("externalDirectories = %#v", cfg.ExternalDirectories)
	}
	if cfg.InstallRoot == nil || *cfg.InstallRoot != "plugins/installed" {
		t.Fatalf("installRoot = %#v", cfg.InstallRoot)
	}
	if cfg.RegistryPath == nil || *cfg.RegistryPath != "plugins/registry.json" {
		t.Fatalf("registryPath = %#v", cfg.RegistryPath)
	}
	if cfg.BundledRoot == nil || *cfg.BundledRoot != "plugins/bundled" {
		t.Fatalf("bundledRoot = %#v", cfg.BundledRoot)
	}
	if cfg.MaxOutputTokens == nil || *cfg.MaxOutputTokens != 1234 {
		t.Fatalf("maxOutputTokens = %#v", cfg.MaxOutputTokens)
	}
}

// TestParseSandboxConfig verifies the behavior covered by parse sandbox config.
func TestParseSandboxConfig(t *testing.T) {
	sb := map[string]interface{}{
		"enabled":                true,
		"namespace_restrictions": false,
		"network_isolation":      true,
		"filesystem_mode":        "workspace-only",
		"allowed_mounts":         []interface{}{"/mnt/data"},
	}

	cfg := parseSandboxConfig(sb)
	if cfg.Enabled == nil || !*cfg.Enabled {
		t.Error("expected enabled=true")
	}
	if cfg.NamespaceRestrictions == nil || *cfg.NamespaceRestrictions {
		t.Error("expected namespace_restrictions=false")
	}
	if cfg.NetworkIsolation == nil || !*cfg.NetworkIsolation {
		t.Error("expected network_isolation=true")
	}
	if cfg.FilesystemMode == nil || *cfg.FilesystemMode != "workspace-only" {
		t.Errorf("unexpected filesystem_mode: %v", cfg.FilesystemMode)
	}
	if len(cfg.AllowedMounts) != 1 || cfg.AllowedMounts[0] != "/mnt/data" {
		t.Errorf("unexpected allowed_mounts: %v", cfg.AllowedMounts)
	}

	// Test with empty sandbox config
	cfg2 := parseSandboxConfig(map[string]interface{}{})
	if cfg2.Enabled != nil || cfg2.NamespaceRestrictions != nil {
		t.Error("expected all nil for empty input")
	}
}

// TestParseSandboxConfigCamelCaseKeys verifies the behavior covered by parse sandbox config
// camel case keys.
func TestParseSandboxConfigCamelCaseKeys(t *testing.T) {
	sb := map[string]interface{}{
		"enabled":               true,
		"namespaceRestrictions": true,
		"networkIsolation":      true,
		"filesystemMode":        "allow-list",
		"allowedMounts":         []interface{}{"logs", "/tmp/cache"},
	}

	cfg := parseSandboxConfig(sb)
	if cfg.Enabled == nil || !*cfg.Enabled {
		t.Fatal("expected enabled=true")
	}
	if cfg.NamespaceRestrictions == nil || !*cfg.NamespaceRestrictions {
		t.Fatal("expected namespaceRestrictions=true")
	}
	if cfg.NetworkIsolation == nil || !*cfg.NetworkIsolation {
		t.Fatal("expected networkIsolation=true")
	}
	if cfg.FilesystemMode == nil || *cfg.FilesystemMode != "allow-list" {
		t.Fatalf("filesystemMode = %#v, want allow-list", cfg.FilesystemMode)
	}
	if len(cfg.AllowedMounts) != 2 || cfg.AllowedMounts[0] != "logs" || cfg.AllowedMounts[1] != "/tmp/cache" {
		t.Fatalf("allowedMounts = %#v", cfg.AllowedMounts)
	}
}

// TestParseProviderFallbacks verifies the behavior covered by parse provider fallbacks.
func TestParseProviderFallbacks(t *testing.T) {
	pf := map[string]interface{}{
		"primary":   "claude-3-opus",
		"fallbacks": []interface{}{"gpt-4", "claude-sonnet"},
	}

	cfg := parseProviderFallbacks(pf)
	if cfg.Primary == nil || *cfg.Primary != "claude-3-opus" {
		t.Errorf("unexpected primary: %v", cfg.Primary)
	}
	if len(cfg.Fallbacks) != 2 {
		t.Errorf("expected 2 fallbacks, got %d", len(cfg.Fallbacks))
	}

	// Test with empty fallback config
	cfg2 := parseProviderFallbacks(map[string]interface{}{})
	if cfg2.Primary != nil || len(cfg2.Fallbacks) != 0 {
		t.Error("expected empty fallback config for empty input")
	}
}

// TestContains verifies the behavior covered by contains.
func TestContains(t *testing.T) {
	slice := []string{"a", "b", "c"}
	if !contains(slice, "b") {
		t.Error("expected 'b' to be found")
	}
	if contains(slice, "d") {
		t.Error("expected 'd' not to be found")
	}
	if contains([]string{}, "anything") {
		t.Error("expected empty slice to return false")
	}
}

// TestDefaultConfigHome verifies the behavior covered by default config home.
func TestDefaultConfigHome(t *testing.T) {
	// Test with custom config home
	os.Setenv("TASTECODE_CONFIG_HOME", "/custom/config")
	defer os.Unsetenv("TASTECODE_CONFIG_HOME")

	if got := defaultConfigHome(); got != "/custom/config" {
		t.Errorf("expected '/custom/config', got '%s'", got)
	}

	// Test with user home (when env var is not set, this depends on the system)
	os.Unsetenv("TASTECODE_CONFIG_HOME")
	got := defaultConfigHome()
	if got == "" {
		t.Error("expected non-empty config home")
	}
}

// Helper functions
func isolateConfigHome(t *testing.T) string {
	t.Helper()
	configHome := filepath.Join(t.TempDir(), ".tastecode")
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	return configHome
}

// strPtr implements the str ptr operation.
func strPtr(s string) *string { return &s }

// ptrPerm implements the ptr perm operation.
func ptrPerm(p PermissionMode) *PermissionMode { return &p }

// TestLoadFromDirParsesMonitorSettings verifies the behavior covered by load from dir parses
// monitor settings.
func TestLoadFromDirParsesMonitorSettings(t *testing.T) {
	tmpDir := t.TempDir()
	configHome := filepath.Join(tmpDir, "home")
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	settingsDir := filepath.Join(tmpDir, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatalf("mkdir settings: %v", err)
	}
	settings := `{
		"monitor": {
			"enabled": true,
			"coordinatorURL": "ws://127.0.0.1:8775/admin/monitor/v1/runtime-stream",
			"token": "secret",
			"runtimeID": "runtime-a",
			"name": "Runtime A",
			"labels": {"team": "ops"},
			"snapshotIntervalMs": 2500,
			"queueSize": 16
		}
	}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	monitor := cfg.FeatureConfig.Monitor
	if !monitor.Enabled || monitor.CoordinatorURL != "ws://127.0.0.1:8775/admin/monitor/v1/runtime-stream" || monitor.Token != "secret" {
		t.Fatalf("monitor config = %+v", monitor)
	}
	if monitor.RuntimeID != "runtime-a" || monitor.Name != "Runtime A" || monitor.Labels["team"] != "ops" {
		t.Fatalf("monitor config = %+v", monitor)
	}
	if monitor.SnapshotIntervalMS != 2500 || monitor.QueueSize != 16 {
		t.Fatalf("monitor config = %+v", monitor)
	}
}

// TestLoadFromDirParsesTailscaleSettings verifies the behavior covered by load from dir parses
// tailscale settings.
func TestLoadFromDirParsesTailscaleSettings(t *testing.T) {
	tmpDir := t.TempDir()
	configHome := filepath.Join(tmpDir, "home")
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	settingsDir := filepath.Join(tmpDir, ".tastecode")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		t.Fatalf("mkdir settings: %v", err)
	}
	settings := `{
		"tailscale": {
			"enabled": true,
			"hostname": "tastecode-dev",
			"stateDir": ".tastecode/tailscale/tastecode-dev",
			"authKey": "tskey-auth-secret",
			"clientID": "runtime-client",
			"clientSecret": "runtime-client-secret",
			"ephemeral": false,
			"tags": ["tag:tastecode-runtime", "tag:tastecode-agent"],
			"serveRuntimeAPI": true,
			"serveMonitor": true,
			"listenPort": 9876,
			"allowFunnel": false,
			"adminAPI": {
				"enabled": true,
				"tailnet": "example.com",
				"oauthClientID": "oauth-client",
				"oauthClientSecret": "oauth-secret",
				"apiKey": "ts-api-key",
				"scopes": ["devices:core", "users:read"]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	ts := cfg.FeatureConfig.Tailscale
	if !ts.Enabled || ts.Hostname != "tastecode-dev" || ts.StateDir != ".tastecode/tailscale/tastecode-dev" {
		t.Fatalf("tailscale config = %+v", ts)
	}
	if ts.AuthKey != "tskey-auth-secret" || ts.ClientID != "runtime-client" || ts.ClientSecret != "runtime-client-secret" {
		t.Fatalf("tailscale credentials not parsed: %+v", ts)
	}
	if ts.Ephemeral || !ts.ServeRuntimeAPI || !ts.ServeMonitor || ts.ListenPort != 9876 || ts.AllowFunnel {
		t.Fatalf("tailscale flags = %+v", ts)
	}
	if len(ts.Tags) != 2 || ts.Tags[1] != "tag:tastecode-agent" {
		t.Fatalf("tailscale tags = %+v", ts.Tags)
	}
	if !ts.AdminAPI.Enabled || ts.AdminAPI.Tailnet != "example.com" || ts.AdminAPI.OAuthClientID != "oauth-client" || ts.AdminAPI.OAuthClientSecret != "oauth-secret" || ts.AdminAPI.APIKey != "ts-api-key" {
		t.Fatalf("tailscale admin config = %+v", ts.AdminAPI)
	}
	if len(ts.AdminAPI.Scopes) != 2 || ts.AdminAPI.Scopes[1] != "users:read" {
		t.Fatalf("tailscale scopes = %+v", ts.AdminAPI.Scopes)
	}
}

// TestLoadFromDirAppliesTailscaleEnvOverrides verifies the behavior covered by load from dir
// applies tailscale env overrides.
func TestLoadFromDirAppliesTailscaleEnvOverrides(t *testing.T) {
	tmpDir := t.TempDir()
	configHome := filepath.Join(tmpDir, "home")
	t.Setenv("TASTECODE_CONFIG_HOME", configHome)
	t.Setenv("TASTECODE_TAILSCALE_ENABLED", "true")
	t.Setenv("TASTECODE_TAILSCALE_HOSTNAME", "env-runtime")
	t.Setenv("TASTECODE_TAILSCALE_STATE_DIR", ".tastecode/tailscale/env-runtime")
	t.Setenv("TASTECODE_TAILSCALE_AUTHKEY", "env-auth")
	t.Setenv("TASTECODE_TAILSCALE_CLIENT_ID", "env-client")
	t.Setenv("TASTECODE_TAILSCALE_CLIENT_SECRET", "env-client-secret")
	t.Setenv("TASTECODE_TAILSCALE_TAILNET", "env-tailnet")
	t.Setenv("TASTECODE_TAILSCALE_OAUTH_CLIENT_ID", "env-oauth-client")
	t.Setenv("TASTECODE_TAILSCALE_OAUTH_CLIENT_SECRET", "env-oauth-secret")
	t.Setenv("TASTECODE_TAILSCALE_ALLOW_FUNNEL", "true")

	cfg, err := LoadFromDir(tmpDir)
	if err != nil {
		t.Fatalf("LoadFromDir: %v", err)
	}
	ts := cfg.FeatureConfig.Tailscale
	if !ts.Enabled || ts.Hostname != "env-runtime" || ts.StateDir != ".tastecode/tailscale/env-runtime" || ts.AuthKey != "env-auth" || ts.ClientID != "env-client" || ts.ClientSecret != "env-client-secret" || !ts.AllowFunnel {
		t.Fatalf("tailscale env config = %+v", ts)
	}
	if ts.AdminAPI.Tailnet != "env-tailnet" || ts.AdminAPI.OAuthClientID != "env-oauth-client" || ts.AdminAPI.OAuthClientSecret != "env-oauth-secret" {
		t.Fatalf("tailscale admin env config = %+v", ts.AdminAPI)
	}
}

func TestValidateSettingsJSONAcceptsTurnEconomyMode(t *testing.T) {
	result := ValidateSettingsJSON(`{
		"performance": {
			"turnEconomy": {"mode": "balanced"}
		}
	}`)
	if len(result) != 0 {
		t.Fatalf("ValidateSettingsJSON errors = %+v, want none", result)
	}
}

func TestRuntimeConfigValidateRejectsInvalidTurnEconomyMode(t *testing.T) {
	cfg := &RuntimeConfig{FeatureConfig: RuntimeFeatureConfig{
		Performance: PerformanceConfig{TurnEconomy: TurnEconomyConfig{Mode: "reckless"}},
	}}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want turn economy mode error")
	}
	if !strings.Contains(err.Error(), "performance.turnEconomy.mode") || !strings.Contains(err.Error(), "off, conservative, balanced, aggressive") {
		t.Fatalf("Validate() error = %q, want turn economy mode detail", err.Error())
	}
}

// TestValidateSettingsJSONSemanticErrors verifies the behavior covered by validate settings
// json semantic errors.
func TestValidateSettingsJSONSemanticErrors(t *testing.T) {
	errors := ValidateSettingsJSON(`{
		"permissionMode": "invalid",
		"maxIterations": 0,
		"webUI": {
			"host": "",
			"port": 70000,
			"readHeaderTimeoutMs": 10,
			"chatHistoryLimit": 5000
		},
		"performance": {
			"toolReadParallelism": -1
		},
		"sessionPersistence": {
			"backend": "bad",
			"sqlitePath": "",
			"badgerPath": 12,
			"postgresDsnEnv": "BAD ENV"
		},
		"knowledgeGraph": {
			"maxImpactDepth": 9,
			"embeddings": {"dimensions": 2}
		},
		"tailscale": {
			"hostname": "bad host",
			"listenPort": 70000,
			"allowFunnel": "yes",
			"tags": ["tastecode-runtime"]
		}
	}`)
	fields := map[string]bool{}
	for _, err := range errors {
		fields[err.Field] = true
	}
	for _, field := range []string{
		"permissionMode",
		"maxIterations",
		"webUI.host",
		"webUI.port",
		"webUI.readHeaderTimeoutMs",
		"webUI.chatHistoryLimit",
		"performance.toolReadParallelism",
		"sessionPersistence.backend",
		"sessionPersistence.sqlitePath",
		"sessionPersistence.badgerPath",
		"sessionPersistence.postgresDsnEnv",
		"knowledgeGraph.maxImpactDepth",
		"knowledgeGraph.embeddings.dimensions",
		"tailscale.hostname",
		"tailscale.listenPort",
		"tailscale.allowFunnel",
		"tailscale.tags.0",
	} {
		if !fields[field] {
			t.Fatalf("missing validation error for %s in %+v", field, errors)
		}
	}
}

// TestValidateSettingsJSONAcceptsDefaultSettings verifies the behavior covered by validate
// settings json accepts default settings.
func TestValidateSettingsJSONAcceptsDefaultSettings(t *testing.T) {
	if errors := ValidateSettingsJSON(DefaultSettingsJSON); len(errors) != 0 {
		t.Fatalf("default settings validation errors: %+v", errors)
	}
}

// TestUpsertGlobalMCPServerPreservesUnrelatedSettings verifies the behavior covered by upsert
// global mcp server preserves unrelated settings.
func TestUpsertGlobalMCPServerPreservesUnrelatedSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	initial := []byte(`{
	  "defaultProvider": "anthropic",
	  "webUI": {"port": 9999},
	  "mcpServers": {
	    "github": {"type": "http", "url": "https://old.example/mcp"}
	  }
	}`)
	if err := os.WriteFile(path, initial, 0644); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	changed, err := UpsertGlobalMCPServer(path, "remote-example", map[string]any{
		"type": "http",
		"url":  "https://mcp.example.com/mcp",
	})
	if err != nil {
		t.Fatalf("UpsertGlobalMCPServer: %v", err)
	}
	if !changed {
		t.Fatal("changed = false, want true")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal settings: %v", err)
	}
	if decoded["defaultProvider"] != "anthropic" {
		t.Fatalf("defaultProvider not preserved: %#v", decoded["defaultProvider"])
	}
	webUI := decoded["webUI"].(map[string]any)
	if webUI["port"].(float64) != 9999 {
		t.Fatalf("webUI.port not preserved: %#v", webUI["port"])
	}
	servers := decoded["mcpServers"].(map[string]any)
	if _, ok := servers["github"]; !ok {
		t.Fatal("existing github server removed")
	}
	remote := servers["remote-example"].(map[string]any)
	if remote["url"] != "https://mcp.example.com/mcp" {
		t.Fatalf("remote url = %#v", remote["url"])
	}
}

func TestConfigLoaderLoadsProviderScopedToolCallParserFromUserSettings(t *testing.T) {
	root := t.TempDir()
	cwd := filepath.Join(root, "project")
	configHome := filepath.Join(root, ".tastecode")
	if err := os.MkdirAll(cwd, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(configHome, 0755); err != nil {
		t.Fatal(err)
	}
	settings := `{
  "defaultProvider": "vllm",
  "model": "local",
  "providers": {
    "vllm": {
      "type": "vllm",
      "baseURL": "http://localhost:8000/v1",
      "openAIAPI": "chat_completions",
      "toolCallParser": "function-gemma"
    }
  }
}`
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := NewConfigLoader(cwd, configHome).Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	provider := cfg.FeatureConfig.Providers["vllm"]
	if got := provider.ToolCallParser; got != "function-gemma" {
		t.Fatalf("provider toolCallParser = %q, want function-gemma", got)
	}
	if len(cfg.LoadedEntries) != 1 || cfg.LoadedEntries[0].Path != filepath.Join(configHome, "settings.json") {
		t.Fatalf("loaded entries = %#v, want user settings.json", cfg.LoadedEntries)
	}
}

func TestProviderEndpointSettingsMapPersistsToolCallParser(t *testing.T) {
	settings := providerEndpointSettingsMap(ProviderEndpointConfig{
		Type:           "vllm",
		OpenAIAPI:      "chat_completions",
		ToolCallParser: "function-gemma",
	})
	if got := settings["toolCallParser"]; got != "function-gemma" {
		t.Fatalf("toolCallParser = %#v, want function-gemma in %#v", got, settings)
	}
}

func TestConfigLoaderLoadsProviderScopedChatTemplateKwargsFromUserSettings(t *testing.T) {
	root := t.TempDir()
	cwd := filepath.Join(root, "project")
	configHome := filepath.Join(root, ".tastecode")
	if err := os.MkdirAll(cwd, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(configHome, 0755); err != nil {
		t.Fatal(err)
	}
	settings := `{
  "defaultProvider": "vllm",
  "model": "local",
  "providers": {
    "vllm": {
      "type": "vllm",
      "baseURL": "http://localhost:8000/v1",
      "openAIAPI": "chat_completions",
      "toolCallParser": "qwen3_xml",
      "chatTemplateKwargs": {
        "enable_thinking": true,
        "force_nonempty_content": true
      }
    }
  }
}`
	if err := os.WriteFile(filepath.Join(configHome, "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := NewConfigLoader(cwd, configHome).Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	provider := cfg.FeatureConfig.Providers["vllm"]
	if provider.ChatTemplateKwargs == nil {
		t.Fatalf("provider chatTemplateKwargs = nil, want populated map")
	}
	if got, ok := provider.ChatTemplateKwargs["enable_thinking"].(bool); !ok || !got {
		t.Fatalf("provider chatTemplateKwargs[enable_thinking] = %#v, want true", provider.ChatTemplateKwargs["enable_thinking"])
	}
	if got, ok := provider.ChatTemplateKwargs["force_nonempty_content"].(bool); !ok || !got {
		t.Fatalf("provider chatTemplateKwargs[force_nonempty_content] = %#v, want true", provider.ChatTemplateKwargs["force_nonempty_content"])
	}
}

func TestProviderEndpointSettingsMapPersistsChatTemplateKwargs(t *testing.T) {
	settings := providerEndpointSettingsMap(ProviderEndpointConfig{
		Type:      "vllm",
		OpenAIAPI: "chat_completions",
		ChatTemplateKwargs: map[string]interface{}{
			"enable_thinking": true,
		},
	})
	raw, ok := settings["chatTemplateKwargs"]
	if !ok {
		t.Fatalf("chatTemplateKwargs missing from %#v", settings)
	}
	kwargs, ok := raw.(map[string]interface{})
	if !ok {
		t.Fatalf("chatTemplateKwargs = %#v, want map[string]interface{}", raw)
	}
	if got, ok := kwargs["enable_thinking"].(bool); !ok || !got {
		t.Fatalf("chatTemplateKwargs[enable_thinking] = %#v, want true", kwargs["enable_thinking"])
	}
}
