package pluginmcp

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
)

type fakeSecretStore struct{ values map[string]string }

func (s fakeSecretStore) ResolveUserSecret(pluginID, serverName, key string) (string, bool) {
	value, ok := s.values[pluginID+":"+serverName+":"+key]
	return value, ok
}

type fakeMcpRuntime struct {
	added   []mcppkg.ServerConfig
	removed []string
	called  []string
	report  *mcppkg.McpToolDiscoveryReport
}

func (r *fakeMcpRuntime) AddManagedServerConfig(cfg mcppkg.ServerConfig) error {
	r.added = append(r.added, cfg)
	return nil
}

func (r *fakeMcpRuntime) RemoveManagedServer(ctx context.Context, name string) bool {
	r.removed = append(r.removed, name)
	return true
}

func (r *fakeMcpRuntime) DiscoverToolsBestEffort(ctx context.Context) *mcppkg.McpToolDiscoveryReport {
	if r.report != nil {
		return r.report
	}
	return &mcppkg.McpToolDiscoveryReport{Tools: []mcppkg.ManagedMcpTool{{ServerName: "demo_external__github", QualifiedName: "mcp__demo_external__github__ping", RawName: "ping"}}}
}

func (r *fakeMcpRuntime) CallTool(ctx context.Context, qualifiedName string, args map[string]interface{}) (*mcppkg.McpToolCallResult, error) {
	r.called = append(r.called, qualifiedName)
	return &mcppkg.McpToolCallResult{Content: []mcppkg.McpToolCallContent{{Type: "text", Text: "ok"}}}, nil
}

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

func TestCoordinatorDisableRemovesPluginServers(t *testing.T) {
	runtime := &fakeMcpRuntime{}
	coordinator := NewCoordinator(runtime, fakeSecretStore{values: map[string]string{}})
	coordinator.state["demo@external"] = PluginStatus{PluginID: "demo@external", Servers: []ServerStatus{{RuntimeName: "demo_external__github"}}}
	coordinator.DisablePlugin(context.Background(), "demo@external")
	if len(runtime.removed) != 1 || runtime.removed[0] != "demo_external__github" {
		t.Fatalf("expected removal, got %+v", runtime.removed)
	}
}
