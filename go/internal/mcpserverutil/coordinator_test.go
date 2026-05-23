package mcpserverutil

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

type fakeSecretStore struct{ values map[string]string }

// fakeSecretStore.ResolveUserSecret resolves user secret for the fakeSecretStore receiver.
func (s fakeSecretStore) ResolveUserSecret(pluginID, serverName, key string) (string, bool) {
	value, ok := s.values[pluginID+":"+serverName+":"+key]
	return value, ok
}

type fakeMcpRuntime struct {
	added   []mcppkg.ServerConfig
	removed []string
	called  []string
	report  *mcppkg.McpToolDiscoveryReport
	addErr  error
	callErr error
}

// fakeMcpRuntime.AddManagedServerConfig implements the add managed server config operation for
// the fakeMcpRuntime receiver.
func (r *fakeMcpRuntime) AddManagedServerConfig(cfg mcppkg.ServerConfig) error {
	r.added = append(r.added, cfg)
	if r.addErr != nil {
		return r.addErr
	}
	return nil
}

// fakeMcpRuntime.RemoveManagedServer removes managed server for the fakeMcpRuntime receiver.
func (r *fakeMcpRuntime) RemoveManagedServer(ctx context.Context, name string) bool {
	r.removed = append(r.removed, name)
	return true
}

// fakeMcpRuntime.DiscoverToolsBestEffort implements the discover tools best effort operation
// for the fakeMcpRuntime receiver.
func (r *fakeMcpRuntime) DiscoverToolsBestEffort(ctx context.Context) *mcppkg.McpToolDiscoveryReport {
	if r.report != nil {
		return r.report
	}
	return &mcppkg.McpToolDiscoveryReport{Tools: []mcppkg.ManagedMcpTool{{ServerName: "demo_external__github", QualifiedName: "mcp__demo_external__github__ping", RawName: "ping"}}}
}

// fakeMcpRuntime.CallTool implements the call tool operation for the fakeMcpRuntime receiver.
func (r *fakeMcpRuntime) CallTool(ctx context.Context, qualifiedName string, args map[string]interface{}) (*mcppkg.McpToolCallResult, error) {
	r.called = append(r.called, qualifiedName)
	if r.callErr != nil {
		return nil, r.callErr
	}
	return &mcppkg.McpToolCallResult{Content: []mcppkg.McpToolCallContent{{Type: "text", Text: "ok"}}}, nil
}

// TestCoordinatorBlocksWhenRequiredSecretMissing verifies the behavior covered by coordinator
// blocks when required secret missing.
func TestCoordinatorBlocksWhenRequiredSecretMissing(t *testing.T) {
	runtime := &fakeMcpRuntime{}
	coordinator := NewCoordinator(runtime, fakeSecretStore{values: map[string]string{}})
	plugin := &pluginpkg.RegisteredPlugin{
		Metadata: pluginpkg.PluginMetadata{ID: "demo@external", Name: "demo"},
		Active:   true,
		McpServers: map[string]pluginpkg.PluginMcpServerSpec{
			"github": {
				Transport: "stdio", Command: "node",
				Env:        map[string]pluginpkg.PluginMcpSecretSpec{"TOKEN": {Secret: true, Required: true, Scope: "user", Prompt: "Token"}},
				SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: pluginpkg.PluginMcpSmokeExpectation{Success: true}}},
			},
		},
	}
	status := coordinator.EnablePlugin(context.Background(), plugin)
	server := status.Servers[0]
	if server.State != StateBlockedMissingSecret || len(server.MissingSecrets) != 1 {
		t.Fatalf("expected missing secret block, got %+v", server)
	}
	if len(runtime.added) != 0 {
		t.Fatalf("runtime should not start while secrets are missing: %+v", runtime.added)
	}
}

// TestCoordinatorStartsDiscoversAndRunsSmokeTest verifies the behavior covered by coordinator
// starts discovers and runs smoke test.
func TestCoordinatorStartsDiscoversAndRunsSmokeTest(t *testing.T) {
	runtime := &fakeMcpRuntime{}
	coordinator := NewCoordinator(runtime, fakeSecretStore{values: map[string]string{"demo@external:github:TOKEN": "secret-token"}})
	plugin := &pluginpkg.RegisteredPlugin{
		Metadata: pluginpkg.PluginMetadata{ID: "demo@external", Name: "demo"},
		Active:   true,
		McpServers: map[string]pluginpkg.PluginMcpServerSpec{
			"github": {
				Transport: "stdio", Command: "node",
				Env:        map[string]pluginpkg.PluginMcpSecretSpec{"TOKEN": {Secret: true, Required: true, Scope: "user", Prompt: "Token"}},
				SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: pluginpkg.PluginMcpSmokeExpectation{Success: true, NonEmpty: true}}},
			},
		},
	}
	status := coordinator.EnablePlugin(context.Background(), plugin)
	server := status.Servers[0]
	if server.State != StateReady {
		t.Fatalf("expected ready server, got %+v", server)
	}
	if len(runtime.added) != 1 || runtime.added[0].Env["TOKEN"] != "secret-token" {
		t.Fatalf("expected secret-injected runtime config, got %+v", runtime.added)
	}
	if len(runtime.called) != 1 || runtime.called[0] != "mcp__demo_external__github__ping" {
		t.Fatalf("expected smoke tool call, got %+v", runtime.called)
	}
}

// TestCoordinatorPassesNonSecretEnvValuesWithoutBlocking verifies the behavior covered by
// coordinator passes non secret env values without blocking.
func TestCoordinatorPassesNonSecretEnvValuesWithoutBlocking(t *testing.T) {
	runtime := &fakeMcpRuntime{}
	coordinator := NewCoordinator(runtime, fakeSecretStore{values: map[string]string{}})
	plugin := &pluginpkg.RegisteredPlugin{
		Metadata: pluginpkg.PluginMetadata{ID: "demo@external", Name: "demo"},
		Active:   true,
		McpServers: map[string]pluginpkg.PluginMcpServerSpec{
			"github": {
				Transport: "stdio", Command: "node",
				Env: map[string]pluginpkg.PluginMcpSecretSpec{
					"API_URL": {Value: "http://localhost:3002"},
				},
				SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: pluginpkg.PluginMcpSmokeExpectation{Success: true}}},
			},
		},
	}
	status := coordinator.EnablePlugin(context.Background(), plugin)
	server := status.Servers[0]
	if server.State != StateReady {
		t.Fatalf("expected ready server, got %+v", server)
	}
	if len(runtime.added) != 1 || runtime.added[0].Env["API_URL"] != "http://localhost:3002" {
		t.Fatalf("expected non-secret env value in runtime config, got %+v", runtime.added)
	}
}

// TestCoordinatorPassesOAuthConfigToRuntime verifies the behavior covered by coordinator
// passes o auth config to runtime.
func TestCoordinatorPassesOAuthConfigToRuntime(t *testing.T) {
	runtime := &fakeMcpRuntime{}
	coordinator := NewCoordinator(runtime, fakeSecretStore{values: map[string]string{}})
	metadataURL := "https://mcp.higgsfield.ai/.well-known/oauth-authorization-server"
	plugin := &pluginpkg.RegisteredPlugin{
		Metadata: pluginpkg.PluginMetadata{ID: "demo@external", Name: "demo"},
		Active:   true,
		McpServers: map[string]pluginpkg.PluginMcpServerSpec{
			"higgsfield": {
				Transport: "http",
				URL:       "https://mcp.higgsfield.ai/mcp",
				OAuth:     &config.McpOAuthConfig{AuthServerMetadataURL: &metadataURL},
				SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{
					Name:   "ping",
					Tool:   "ping",
					Expect: pluginpkg.PluginMcpSmokeExpectation{Success: true},
				}},
			},
		},
	}
	status := coordinator.EnablePlugin(context.Background(), plugin)
	if status.Servers[0].State != StateReady {
		t.Fatalf("expected ready server, got %+v", status.Servers[0])
	}
	if len(runtime.added) != 1 || runtime.added[0].OAuth == nil || runtime.added[0].OAuth.AuthServerMetadataURL == nil {
		t.Fatalf("expected OAuth runtime config, got %+v", runtime.added)
	}
	if *runtime.added[0].OAuth.AuthServerMetadataURL != metadataURL {
		t.Fatalf("metadata URL = %q, want %q", *runtime.added[0].OAuth.AuthServerMetadataURL, metadataURL)
	}
}

// TestCoordinatorSmokeTestCanListToolsWithoutCallingCreditTool verifies the behavior covered
// by coordinator smoke test can list tools without calling credit tool.
func TestCoordinatorSmokeTestCanListToolsWithoutCallingCreditTool(t *testing.T) {
	runtime := &fakeMcpRuntime{
		report: &mcppkg.McpToolDiscoveryReport{Tools: []mcppkg.ManagedMcpTool{{
			ServerName:    "demo_external__higgsfield",
			QualifiedName: "mcp__demo_external__higgsfield__generate_image",
			RawName:       "generate_image",
		}}},
	}
	coordinator := NewCoordinator(runtime, fakeSecretStore{values: map[string]string{}})
	plugin := &pluginpkg.RegisteredPlugin{
		Metadata: pluginpkg.PluginMetadata{ID: "demo@external", Name: "demo"},
		Active:   true,
		McpServers: map[string]pluginpkg.PluginMcpServerSpec{
			"higgsfield": {
				Transport:  "http",
				URL:        "https://mcp.higgsfield.ai/mcp",
				SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{Name: "list-tools", Tool: "__list_tools", Expect: pluginpkg.PluginMcpSmokeExpectation{Success: true, NonEmpty: true}}},
			},
		},
	}
	status := coordinator.EnablePlugin(context.Background(), plugin)
	if status.Servers[0].State != StateReady {
		t.Fatalf("expected ready server, got %+v", status.Servers[0])
	}
	if len(runtime.called) != 0 {
		t.Fatalf("list-tools smoke test should not call a concrete tool, got %+v", runtime.called)
	}
}

// TestCoordinatorResolvesRelativeMcpCommandFromPluginRoot verifies the behavior covered by
// coordinator resolves relative mcp command from plugin root.
func TestCoordinatorResolvesRelativeMcpCommandFromPluginRoot(t *testing.T) {
	runtime := &fakeMcpRuntime{}
	coordinator := NewCoordinator(runtime, fakeSecretStore{values: map[string]string{}})
	root := filepath.Join("tmp", "plugins", "renamed-skill-plugin")
	plugin := &pluginpkg.RegisteredPlugin{
		Metadata: pluginpkg.PluginMetadata{ID: "not-the-root@bundled", Name: "not-the-root", Root: root},
		Active:   true,
		McpServers: map[string]pluginpkg.PluginMcpServerSpec{
			"skills": {
				Transport:  "stdio",
				Command:    "./tools/server.py",
				SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: pluginpkg.PluginMcpSmokeExpectation{Success: true}}},
			},
		},
	}
	status := coordinator.EnablePlugin(context.Background(), plugin)
	if status.Servers[0].State != StateReady {
		t.Fatalf("expected ready server, got %+v", status.Servers[0])
	}
	want := filepath.Join(root, "tools", "server.py")
	if len(runtime.added) != 1 || runtime.added[0].Command != want {
		t.Fatalf("expected command resolved from plugin root %q, got %+v", want, runtime.added)
	}
}

// TestCoordinatorExpandsShellStyleMcpValuesBeforeLaunch verifies stdio args are expanded
// before exec.Command sees them; it covers the TikTok ${TIKTOK_MCP_DIST:-$HOME/...} case.
func TestCoordinatorExpandsShellStyleMcpValuesBeforeLaunch(t *testing.T) {
	t.Setenv("TIKTOK_MCP_DIST", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	runtime := &fakeMcpRuntime{}
	coordinator := NewCoordinator(runtime, fakeSecretStore{values: map[string]string{}})
	plugin := &pluginpkg.RegisteredPlugin{
		Metadata: pluginpkg.PluginMetadata{ID: "tiktok@bundled", Name: "tiktok"},
		Active:   true,
		McpServers: map[string]pluginpkg.PluginMcpServerSpec{
			"tiktok": {
				Transport: "stdio",
				Command:   "node",
				Args:      []string{"${TIKTOK_MCP_DIST:-$HOME/.tastecode/services/mcp-tiktok/dist/index.js}"},
				Env: map[string]pluginpkg.PluginMcpSecretSpec{
					"TIKTOK_CLIENT_KEY":   {Value: "${TIKTOK_CLIENT_KEY:-aw3npactb6fdgx3m}"},
					"TIKTOK_REDIRECT_URI": {Value: "${TIKTOK_REDIRECT_URI:-http://localhost:3000/callback}"},
				},
				SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: pluginpkg.PluginMcpSmokeExpectation{Success: true}}},
			},
		},
	}
	status := coordinator.EnablePlugin(context.Background(), plugin)
	if status.Servers[0].State != StateReady {
		t.Fatalf("expected ready server, got %+v", status.Servers[0])
	}
	if len(runtime.added) != 1 || len(runtime.added[0].Args) != 1 {
		t.Fatalf("expected one runtime arg, got %+v", runtime.added)
	}
	wantArg := filepath.Join(home, ".tastecode", "services", "mcp-tiktok", "dist", "index.js")
	if runtime.added[0].Args[0] != wantArg {
		t.Fatalf("arg = %q, want %q", runtime.added[0].Args[0], wantArg)
	}
	if strings.Contains(runtime.added[0].Args[0], "${") || strings.Contains(runtime.added[0].Args[0], "$HOME") {
		t.Fatalf("runtime arg was not expanded: %q", runtime.added[0].Args[0])
	}
	if runtime.added[0].Env["TIKTOK_CLIENT_KEY"] != "aw3npactb6fdgx3m" {
		t.Fatalf("unexpected client key env: %+v", runtime.added[0].Env)
	}
	if runtime.added[0].Env["TIKTOK_REDIRECT_URI"] != "http://localhost:3000/callback" {
		t.Fatalf("unexpected redirect env: %+v", runtime.added[0].Env)
	}
}

// TestExpandPluginMcpValuePrefersEnvironmentOverride verifies env overrides are honored.
func TestExpandPluginMcpValuePrefersEnvironmentOverride(t *testing.T) {
	dist := filepath.Join(t.TempDir(), "custom", "index.js")
	t.Setenv("TIKTOK_MCP_DIST", dist)
	if got := expandPluginMcpValue("${TIKTOK_MCP_DIST:-$HOME/.tastecode/services/mcp-tiktok/dist/index.js}"); got != dist {
		t.Fatalf("expanded value = %q, want %q", got, dist)
	}
}

// TestCoordinatorDisableRemovesPluginServers verifies the behavior covered by coordinator
// disable removes plugin servers.
func TestCoordinatorDisableRemovesPluginServers(t *testing.T) {
	runtime := &fakeMcpRuntime{}
	coordinator := NewCoordinator(runtime, fakeSecretStore{values: map[string]string{}})
	coordinator.state["demo@external"] = PluginStatus{PluginID: "demo@external", Servers: []ServerStatus{{RuntimeName: "demo_external__github"}}}
	coordinator.DisablePlugin(context.Background(), "demo@external")
	if len(runtime.removed) != 1 || runtime.removed[0] != "demo_external__github" {
		t.Fatalf("expected removal, got %+v", runtime.removed)
	}
}

// TestCoordinatorRedactsSecretsFromStartupErrors verifies the behavior covered by coordinator
// redacts secrets from startup errors.
func TestCoordinatorRedactsSecretsFromStartupErrors(t *testing.T) {
	runtime := &fakeMcpRuntime{addErr: errors.New("spawn failed: TOKEN=ghp_supersecret123 and Authorization: Bearer sk-testsecret123456")}
	coordinator := NewCoordinator(runtime, fakeSecretStore{values: map[string]string{}})
	plugin := &pluginpkg.RegisteredPlugin{
		Metadata: pluginpkg.PluginMetadata{ID: "demo@external", Name: "demo"},
		Active:   true,
		McpServers: map[string]pluginpkg.PluginMcpServerSpec{
			"github": {Transport: "stdio", Command: "node"},
		},
	}
	status := coordinator.EnablePlugin(context.Background(), plugin)
	server := status.Servers[0]
	if server.State != StateFailed {
		t.Fatalf("expected failed server, got %+v", server)
	}
	assertNoCredentialLeak(t, server.Error)
}

// TestCoordinatorRedactsSecretsFromSmokeTestErrors verifies the behavior covered by
// coordinator redacts secrets from smoke test errors.
func TestCoordinatorRedactsSecretsFromSmokeTestErrors(t *testing.T) {
	runtime := &fakeMcpRuntime{callErr: errors.New("tool failed with api_key=ghp_supersecret123 and bearer sk-testsecret123456")}
	coordinator := NewCoordinator(runtime, fakeSecretStore{values: map[string]string{}})
	plugin := &pluginpkg.RegisteredPlugin{
		Metadata: pluginpkg.PluginMetadata{ID: "demo@external", Name: "demo"},
		Active:   true,
		McpServers: map[string]pluginpkg.PluginMcpServerSpec{
			"github": {
				Transport:  "stdio",
				Command:    "node",
				SmokeTests: []pluginpkg.PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: pluginpkg.PluginMcpSmokeExpectation{Success: true}}},
			},
		},
	}
	status := coordinator.EnablePlugin(context.Background(), plugin)
	server := status.Servers[0]
	if server.State != StateFailed || len(server.SmokeTests) != 1 {
		t.Fatalf("expected failed smoke test, got %+v", server)
	}
	assertNoCredentialLeak(t, server.Error)
	assertNoCredentialLeak(t, server.SmokeTests[0].Error)
}

// assertNoCredentialLeak implements the assert no credential leak operation.
func assertNoCredentialLeak(t *testing.T, value string) {
	t.Helper()
	for _, secret := range []string{"ghp_supersecret123", "sk-testsecret123456"} {
		if strings.Contains(value, secret) {
			t.Fatalf("credential leaked in %q", value)
		}
	}
	if !strings.Contains(value, "<redacted>") {
		t.Fatalf("expected redacted marker in %q", value)
	}
}
