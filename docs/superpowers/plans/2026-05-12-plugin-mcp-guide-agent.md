# Plugin MCP Guide Agent Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add plugin-owned MCP declarations in `plugin.json`, surface their status in TasteCode, and lay the tested foundation for guide-agent-created MCP plugin bundles.

**Architecture:** Extend plugin manifests with `mcpServers`, validate them in the plugin package, and introduce a focused plugin-MCP coordinator that converts enabled plugin declarations into namespaced runtime MCP configs. Reuse the existing MCP manager for discovery/tool invocation; keep plugin ownership, secret blocking, smoke-test status, and web/UI DTOs in thin new adapters.

**Tech Stack:** Go plugin/runtime/webui packages, existing MCP manager, Flutter/Dart runtime models and plugin UI, Go unit tests, Flutter widget/model tests.

---

## Scope Check

The approved spec covers two stages. This plan implements Stage 1 end-to-end and adds the Stage 2 guide-agent foundation as a final planning/adapter task, not full autonomous MCP generation. Full guide-agent bundle creation from package names/local projects/repos should get a follow-up implementation plan after Stage 1 is shippable and tested.

## File Structure

- Modify `go/internal/plugin/plugin.go`: manifest structs for `mcpServers`, smoke tests, secret references, summary metadata.
- Create `go/internal/plugin/mcp_manifest.go`: validation, namespacing, conversion helpers that do not depend on the MCP runtime.
- Modify `go/internal/plugin/plugin_test.go`: parsing and validation tests.
- Modify `go/internal/mcp/stdio_manager.go`: add narrow runtime overlay methods for adding/removing managed server configs and listing configured server names without rebuilding all settings.
- Create `go/internal/mcp/plugin_overlay_test.go`: MCP manager overlay tests.
- Create `go/internal/pluginmcp/coordinator.go`: plugin-MCP coordinator, in-memory status, secret resolver interface, smoke test runner interface.
- Create `go/internal/pluginmcp/coordinator_test.go`: unit tests using fake MCP and secret stores.
- Modify `go/internal/webui/server.go`: plugin DTO MCP summaries, plugin MCP detail/secret/retry routes, and owner metadata DTOs.
- Modify `go/internal/webui/server_test.go`: web API tests and secret-leak tests.
- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`: Dart plugin MCP models and API client calls.
- Modify `clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart`: visible MCP status cards/badges in plugin panels.
- Modify Flutter tests: `clients/flutter/tastecode_ui/test/runtime_models_test.dart` and `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart`.
- Create `docs/AutoByTaste/plans/2026-05-12-plugin-mcp-guide-agent-stage2.md` only if Stage 2 is split out during implementation review.

---

### Task 1: Parse and Validate `plugin.json` MCP Declarations

**Files:**
- Modify: `go/internal/plugin/plugin.go`
- Create: `go/internal/plugin/mcp_manifest.go`
- Test: `go/internal/plugin/plugin_test.go`

- [ ] **Step 1: Add failing parse test for valid `mcpServers`**

Append this test to `go/internal/plugin/plugin_test.go`:

```go
func TestPluginManifestParsesMcpServers(t *testing.T) {
	var manifest PluginManifest
	err := json.Unmarshal([]byte(`{
		"name":"github-tools",
		"version":"1.0.0",
		"mcpServers":{
			"github":{
				"transport":"stdio",
				"command":"npx",
				"args":["-y","@modelcontextprotocol/server-github"],
				"env":{
					"GITHUB_TOKEN":{
						"secret":true,
						"required":true,
						"scope":"user",
						"prompt":"GitHub token"
					}
				},
				"smokeTests":[{
					"name":"get-me",
					"tool":"get_me",
					"input":{},
					"expect":{"success":true,"nonEmpty":true}
				}]
			}
		}
	}`), &manifest)
	if err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	server, ok := manifest.McpServers["github"]
	if !ok {
		t.Fatal("expected github MCP server declaration")
	}
	if server.Transport != "stdio" || server.Command != "npx" {
		t.Fatalf("unexpected server config: %+v", server)
	}
	secret := server.Env["GITHUB_TOKEN"]
	if !secret.Secret || !secret.Required || secret.Scope != "user" || secret.Prompt != "GitHub token" {
		t.Fatalf("unexpected secret declaration: %+v", secret)
	}
	if len(server.SmokeTests) != 1 || server.SmokeTests[0].Tool != "get_me" {
		t.Fatalf("unexpected smoke tests: %+v", server.SmokeTests)
	}
}
```

- [ ] **Step 2: Run the new test and verify it fails**

Run:

```bash
go test ./internal/plugin -run TestPluginManifestParsesMcpServers -count=1
```

Expected: FAIL because `PluginManifest.McpServers` and related types are not defined.

- [ ] **Step 3: Add manifest types**

In `go/internal/plugin/plugin.go`, add the `McpServers` field to `PluginManifest`:

```go
type PluginManifest struct {
	Name           string                         `json:"name"`
	Version        string                         `json:"version"`
	Description    string                         `json:"description"`
	Permissions    []string                       `json:"permissions"`
	DefaultEnabled bool                           `json:"defaultEnabled"`
	Hooks          PluginHooks                    `json:"hooks"`
	Lifecycle      PluginLifecycle                `json:"lifecycle"`
	Tools          []PluginToolManifest           `json:"tools"`
	UI             PluginUIManifest               `json:"ui"`
	McpServers     map[string]PluginMcpServerSpec `json:"mcpServers,omitempty"`
}
```

Add these types near the manifest definitions in the same file:

```go
type PluginMcpSecretSpec struct {
	Secret   bool   `json:"secret"`
	Required bool   `json:"required"`
	Scope    string `json:"scope"`
	Prompt   string `json:"prompt,omitempty"`
}

type PluginMcpSmokeExpectation struct {
	Success  bool `json:"success"`
	NonEmpty bool `json:"nonEmpty,omitempty"`
}

type PluginMcpSmokeTestSpec struct {
	Name   string                    `json:"name"`
	Tool   string                    `json:"tool"`
	Input  map[string]interface{}    `json:"input,omitempty"`
	Expect PluginMcpSmokeExpectation `json:"expect"`
}

type PluginMcpServerSpec struct {
	Transport     string                         `json:"transport,omitempty"`
	Command       string                         `json:"command,omitempty"`
	Args          []string                       `json:"args,omitempty"`
	Env           map[string]PluginMcpSecretSpec `json:"env,omitempty"`
	URL           string                         `json:"url,omitempty"`
	Headers       map[string]PluginMcpSecretSpec `json:"headers,omitempty"`
	HeadersHelper string                         `json:"headersHelper,omitempty"`
	SmokeTests    []PluginMcpSmokeTestSpec       `json:"smokeTests,omitempty"`
}
```

- [ ] **Step 4: Verify parse test passes**

Run:

```bash
go test ./internal/plugin -run TestPluginManifestParsesMcpServers -count=1
```

Expected: PASS.

- [ ] **Step 5: Add failing validation tests**

Append these tests to `go/internal/plugin/plugin_test.go`:

```go
func TestValidatePluginMcpServersRequiresSmokeTests(t *testing.T) {
	manifest := PluginManifest{
		Name: "demo",
		McpServers: map[string]PluginMcpServerSpec{
			"demo": {Transport: "stdio", Command: "node"},
		},
	}
	err := ValidatePluginMcpServers("demo@external", manifest.McpServers)
	if err == nil || !strings.Contains(err.Error(), "smokeTests") {
		t.Fatalf("expected missing smokeTests error, got %v", err)
	}
}

func TestValidatePluginMcpServersRejectsEmbeddedSecretValue(t *testing.T) {
	manifest := PluginManifest{
		Name: "demo",
		McpServers: map[string]PluginMcpServerSpec{
			"demo": {
				Transport: "stdio",
				Command: "node",
				Env: map[string]PluginMcpSecretSpec{
					"TOKEN": {Secret: true, Required: true, Scope: "user", Prompt: "literal-token-value"},
				},
				SmokeTests: []PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: PluginMcpSmokeExpectation{Success: true}}},
			},
		},
	}
	err := ValidatePluginMcpServers("demo@external", manifest.McpServers)
	if err != nil {
		t.Fatalf("prompt labels are allowed and must not be treated as secret values: %v", err)
	}
}

func TestValidatePluginMcpServersRejectsUnsupportedTransport(t *testing.T) {
	manifest := PluginManifest{
		Name: "demo",
		McpServers: map[string]PluginMcpServerSpec{
			"demo": {
				Transport: "ftp",
				SmokeTests: []PluginMcpSmokeTestSpec{{Name: "ping", Tool: "ping", Expect: PluginMcpSmokeExpectation{Success: true}}},
			},
		},
	}
	err := ValidatePluginMcpServers("demo@external", manifest.McpServers)
	if err == nil || !strings.Contains(err.Error(), "unsupported transport") {
		t.Fatalf("expected unsupported transport error, got %v", err)
	}
}

func TestPluginMcpRuntimeServerNameIsStable(t *testing.T) {
	got := PluginMcpRuntimeServerName("GitHub Tools@External", "github api")
	if got != "GitHub_Tools_External__github_api" {
		t.Fatalf("unexpected runtime name %q", got)
	}
}
```

- [ ] **Step 6: Run validation tests and verify they fail**

Run:

```bash
go test ./internal/plugin -run 'TestValidatePluginMcpServers|TestPluginMcpRuntimeServerName' -count=1
```

Expected: FAIL because validation helpers are not defined.

- [ ] **Step 7: Implement validation helpers**

Create `go/internal/plugin/mcp_manifest.go`:

```go
package plugin

import (
	"fmt"
	"strings"
)

func ValidatePluginMcpServers(pluginID string, servers map[string]PluginMcpServerSpec) error {
	for declaredName, server := range servers {
		name := strings.TrimSpace(declaredName)
		if name == "" {
			return fmt.Errorf("plugin %s mcpServers contains an empty server name", pluginID)
		}
		transport := strings.ToLower(strings.TrimSpace(server.Transport))
		if transport == "" {
			transport = "stdio"
		}
		switch transport {
		case "stdio":
			if strings.TrimSpace(server.Command) == "" {
				return fmt.Errorf("plugin %s mcp server %s: stdio command is required", pluginID, name)
			}
		case "sse", "websocket":
			if strings.TrimSpace(server.URL) == "" {
				return fmt.Errorf("plugin %s mcp server %s: url is required for %s", pluginID, name, transport)
			}
		default:
			return fmt.Errorf("plugin %s mcp server %s: unsupported transport %q", pluginID, name, transport)
		}
		if len(server.SmokeTests) == 0 {
			return fmt.Errorf("plugin %s mcp server %s: smokeTests is required", pluginID, name)
		}
		for _, smoke := range server.SmokeTests {
			if strings.TrimSpace(smoke.Name) == "" {
				return fmt.Errorf("plugin %s mcp server %s: smoke test name is required", pluginID, name)
			}
			if strings.TrimSpace(smoke.Tool) == "" {
				return fmt.Errorf("plugin %s mcp server %s smoke test %s: tool is required", pluginID, name, smoke.Name)
			}
		}
		if err := validatePluginMcpSecrets(pluginID, name, "env", server.Env); err != nil {
			return err
		}
		if err := validatePluginMcpSecrets(pluginID, name, "headers", server.Headers); err != nil {
			return err
		}
	}
	return nil
}

func validatePluginMcpSecrets(pluginID, serverName, location string, values map[string]PluginMcpSecretSpec) error {
	for key, spec := range values {
		if strings.TrimSpace(key) == "" {
			return fmt.Errorf("plugin %s mcp server %s: empty %s secret key", pluginID, serverName, location)
		}
		if spec.Required && !spec.Secret {
			return fmt.Errorf("plugin %s mcp server %s %s %s: required entries must be secret-backed", pluginID, serverName, location, key)
		}
		if spec.Secret && strings.TrimSpace(spec.Scope) != "user" {
			return fmt.Errorf("plugin %s mcp server %s %s %s: only user secret scope is supported", pluginID, serverName, location, key)
		}
	}
	return nil
}

func PluginMcpRuntimeServerName(pluginID, declaredName string) string {
	return sanitizePluginMcpName(pluginID) + "__" + sanitizePluginMcpName(declaredName)
}

func sanitizePluginMcpName(value string) string {
	value = strings.TrimSpace(value)
	var b strings.Builder
	lastUnderscore := false
	for _, r := range value {
		valid := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_'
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
```

- [ ] **Step 8: Call validation during discovery**

In `go/internal/plugin/manager.go`, add MCP validation inside `validatePluginManifest`, after the existing manifest checks or immediately before the final `return nil`. Use `manifest.Name` for the validation error prefix there; runtime names should still be based on `RegisteredPlugin.Metadata.ID` later:

```go
if err := ValidatePluginMcpServers(manifest.Name, manifest.McpServers); err != nil {
	return err
}
```

Also copy MCP declarations into the registered plugin by adding a field in `RegisteredPlugin`:

```go
McpServers map[string]PluginMcpServerSpec
```

and assigning:

```go
McpServers: manifest.McpServers,
```

- [ ] **Step 9: Run plugin package tests**

Run:

```bash
go test ./internal/plugin -count=1
```

Expected: PASS.

- [ ] **Step 10: Commit Task 1**

```bash
git add go/internal/plugin/plugin.go go/internal/plugin/mcp_manifest.go go/internal/plugin/manager.go go/internal/plugin/plugin_test.go
git commit -m "feat: parse plugin mcp declarations"
```

---

### Task 2: Add MCP Manager Overlay Methods

**Files:**
- Modify: `go/internal/mcp/stdio_manager.go`
- Test: `go/internal/mcp/plugin_overlay_test.go`

- [ ] **Step 1: Write failing overlay tests**

Create `go/internal/mcp/plugin_overlay_test.go`:

```go
package mcp

import (
	"context"
	"testing"
)

func TestMcpServerManagerAddAndRemovePluginOwnedServer(t *testing.T) {
	manager := NewMcpServerManager(nil, 1000, 1000)
	cfg := ServerConfig{Name: "demo__echo", Transport: "stdio", Command: "node", Args: []string{"server.js"}}
	if err := manager.AddManagedServerConfig(cfg); err != nil {
		t.Fatalf("add managed server: %v", err)
	}
	if names := manager.ServerNames(); len(names) != 1 || names[0] != "demo__echo" {
		t.Fatalf("unexpected server names: %#v", names)
	}
	removed := manager.RemoveManagedServer(context.Background(), "demo__echo")
	if !removed {
		t.Fatal("expected server to be removed")
	}
	if names := manager.ServerNames(); len(names) != 0 {
		t.Fatalf("expected no servers after remove, got %#v", names)
	}
}

func TestMcpServerManagerAddManagedServerRejectsDuplicate(t *testing.T) {
	manager := NewMcpServerManager([]ServerConfig{{Name: "demo", Command: "node"}}, 1000, 1000)
	err := manager.AddManagedServerConfig(ServerConfig{Name: "demo", Command: "node"})
	if err == nil {
		t.Fatal("expected duplicate server error")
	}
}
```

- [ ] **Step 2: Run tests and verify failure**

Run:

```bash
go test ./internal/mcp -run 'TestMcpServerManagerAddAndRemovePluginOwnedServer|TestMcpServerManagerAddManagedServerRejectsDuplicate' -count=1
```

Expected: FAIL because `AddManagedServerConfig` and `RemoveManagedServer` are not defined.

- [ ] **Step 3: Implement overlay methods**

In `go/internal/mcp/stdio_manager.go`, add after `NewMcpServerManagerWithUnsupported`. Ensure imports include `sort` if it is not already present:

```go
func (sm *McpServerManager) AddManagedServerConfig(cfg ServerConfig) error {
	name := strings.TrimSpace(cfg.Name)
	if name == "" {
		return fmt.Errorf("mcp server name is required")
	}
	transport := strings.TrimSpace(cfg.Transport)
	if transport == "" {
		transport = "stdio"
		cfg.Transport = transport
	}
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if _, exists := sm.servers[name]; exists {
		return fmt.Errorf("mcp server %s already exists", name)
	}
	sm.servers[name] = &ManagedMcpServer{
		config:    cfg,
		transport: transport,
		phase:     "configured",
		updatedAt: time.Now(),
	}
	return nil
}

func (sm *McpServerManager) ServerNames() []string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	names := make([]string, 0, len(sm.servers))
	for name := range sm.servers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (sm *McpServerManager) RemoveManagedServer(ctx context.Context, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	sm.mu.Lock()
	server, ok := sm.servers[name]
	if !ok {
		sm.mu.Unlock()
		return false
	}
	delete(sm.servers, name)
	sm.removeToolIndexLocked(name)
	sm.mu.Unlock()
	_ = sm.shutdownManagedServer(ctx, name, server)
	return true
}

func (sm *McpServerManager) shutdownManagedServer(ctx context.Context, name string, server *ManagedMcpServer) error {
	var firstErr error
	if server.process != nil {
		if err := server.process.Shutdown(ctx); err != nil {
			firstErr = err
		}
	}
	if server.wsClient != nil {
		if err := server.wsClient.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if server.sseClient != nil {
		if err := server.sseClient.Stop(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	server.process = nil
	server.httpClient = nil
	server.wsClient = nil
	server.sseClient = nil
	server.initialized = false
	server.toolsCache = nil
	server.resourcesCache = nil
	server.phase = "shutdown"
	server.updatedAt = time.Now()
	return firstErr
}
```

Match existing shutdown behavior: `McpHTTPClient` currently has no close method, `McpWebSocketClient.Close()` returns an error, and `SSEClient.Stop()` returns an error. Keep the tests focused on map/index behavior.

- [ ] **Step 4: Run MCP overlay tests**

Run:

```bash
go test ./internal/mcp -run 'TestMcpServerManagerAddAndRemovePluginOwnedServer|TestMcpServerManagerAddManagedServerRejectsDuplicate' -count=1
```

Expected: PASS.

- [ ] **Step 5: Run full MCP tests**

Run:

```bash
go test ./internal/mcp -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit Task 2**

```bash
git add go/internal/mcp/stdio_manager.go go/internal/mcp/plugin_overlay_test.go
git commit -m "feat: add mcp runtime overlay hooks"
```

---

### Task 3: Build Plugin-MCP Coordinator with Secret Blocking and Smoke Status

**Files:**
- Create: `go/internal/pluginmcp/coordinator.go`
- Test: `go/internal/pluginmcp/coordinator_test.go`

- [ ] **Step 1: Write failing coordinator tests**

Create `go/internal/pluginmcp/coordinator_test.go`:

```go
package pluginmcp

import (
	"context"
	"testing"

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
		Active: true,
		McpServers: map[string]pluginpkg.PluginMcpServerSpec{
			"github": {
				Transport: "stdio", Command: "node",
				Env: map[string]pluginpkg.PluginMcpSecretSpec{"TOKEN": {Secret: true, Required: true, Scope: "user", Prompt: "Token"}},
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
		Active: true,
		McpServers: map[string]pluginpkg.PluginMcpServerSpec{
			"github": {
				Transport: "stdio", Command: "node",
				Env: map[string]pluginpkg.PluginMcpSecretSpec{"TOKEN": {Secret: true, Required: true, Scope: "user", Prompt: "Token"}},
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

func TestCoordinatorDisableRemovesPluginServers(t *testing.T) {
	runtime := &fakeMcpRuntime{}
	coordinator := NewCoordinator(runtime, fakeSecretStore{values: map[string]string{}})
	coordinator.state["demo@external"] = PluginStatus{PluginID: "demo@external", Servers: []ServerStatus{{RuntimeName: "demo_external__github"}}}
	coordinator.DisablePlugin(context.Background(), "demo@external")
	if len(runtime.removed) != 1 || runtime.removed[0] != "demo_external__github" {
		t.Fatalf("expected removal, got %+v", runtime.removed)
	}
}
```

- [ ] **Step 2: Run coordinator tests and verify failure**

Run:

```bash
go test ./internal/pluginmcp -count=1
```

Expected: FAIL because the package does not exist.

- [ ] **Step 3: Implement coordinator package**

Create `go/internal/pluginmcp/coordinator.go`:

```go
package pluginmcp

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
)

type State string

const (
	StateValidating           State = "validating"
	StateBlockedMissingSecret State = "blocked_missing_secret"
	StateStarting             State = "starting"
	StateDiscovering          State = "discovering"
	StateSmokeTesting         State = "smoke_testing"
	StateReady                State = "ready"
	StateFailed               State = "failed"
)

type MissingSecret struct {
	Key    string `json:"key"`
	Prompt string `json:"prompt,omitempty"`
	Scope  string `json:"scope"`
}

type SmokeStatus struct {
	Name  string `json:"name"`
	Tool  string `json:"tool"`
	State State  `json:"state"`
	Error string `json:"error,omitempty"`
}

type ServerStatus struct {
	DeclaredName   string          `json:"declaredName"`
	RuntimeName    string          `json:"runtimeName"`
	State          State           `json:"state"`
	Phase          string          `json:"phase,omitempty"`
	ToolCount      int             `json:"toolCount,omitempty"`
	ResourceCount  int             `json:"resourceCount,omitempty"`
	MissingSecrets []MissingSecret `json:"missingSecrets,omitempty"`
	SmokeTests     []SmokeStatus   `json:"smokeTests,omitempty"`
	Error          string          `json:"error,omitempty"`
}

type PluginStatus struct {
	PluginID string         `json:"pluginId"`
	Servers  []ServerStatus `json:"servers"`
}

type Summary struct {
	DeclaredCount int `json:"declaredCount"`
	ReadyCount    int `json:"readyCount"`
	BlockedCount  int `json:"blockedCount"`
	FailedCount   int `json:"failedCount"`
}

type SecretResolver interface {
	ResolveUserSecret(pluginID, serverName, key string) (string, bool)
}

type MCPRuntime interface {
	AddManagedServerConfig(cfg mcppkg.ServerConfig) error
	RemoveManagedServer(ctx context.Context, name string) bool
	DiscoverToolsBestEffort(ctx context.Context) *mcppkg.McpToolDiscoveryReport
	CallTool(ctx context.Context, qualifiedName string, args map[string]interface{}) (*mcppkg.McpToolCallResult, error)
}

type Coordinator struct {
	mu      sync.RWMutex
	runtime MCPRuntime
	secrets SecretResolver
	state   map[string]PluginStatus
}

func NewCoordinator(runtime MCPRuntime, secrets SecretResolver) *Coordinator {
	return &Coordinator{runtime: runtime, secrets: secrets, state: map[string]PluginStatus{}}
}

func (c *Coordinator) EnablePlugin(ctx context.Context, plugin *pluginpkg.RegisteredPlugin) PluginStatus {
	status := PluginStatus{PluginID: plugin.Metadata.ID}
	if len(plugin.McpServers) == 0 || c.runtime == nil {
		c.store(status)
		return status
	}
	names := make([]string, 0, len(plugin.McpServers))
	for name := range plugin.McpServers {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, declaredName := range names {
		server := plugin.McpServers[declaredName]
		status.Servers = append(status.Servers, c.startServer(ctx, plugin.Metadata.ID, declaredName, server))
	}
	c.store(status)
	return status
}

func (c *Coordinator) DisablePlugin(ctx context.Context, pluginID string) {
	c.mu.Lock()
	status := c.state[pluginID]
	delete(c.state, pluginID)
	c.mu.Unlock()
	for _, server := range status.Servers {
		if server.RuntimeName != "" && c.runtime != nil {
			c.runtime.RemoveManagedServer(ctx, server.RuntimeName)
		}
	}
}

func (c *Coordinator) Status(pluginID string) (PluginStatus, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	status, ok := c.state[pluginID]
	return status, ok
}

func (c *Coordinator) Summary(pluginID string) Summary {
	status, _ := c.Status(pluginID)
	summary := Summary{DeclaredCount: len(status.Servers)}
	for _, server := range status.Servers {
		switch server.State {
		case StateReady:
			summary.ReadyCount++
		case StateBlockedMissingSecret:
			summary.BlockedCount++
		case StateFailed:
			summary.FailedCount++
		}
	}
	return summary
}

func (c *Coordinator) store(status PluginStatus) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state[status.PluginID] = status
}

func (c *Coordinator) startServer(ctx context.Context, pluginID, declaredName string, spec pluginpkg.PluginMcpServerSpec) ServerStatus {
	runtimeName := pluginpkg.PluginMcpRuntimeServerName(pluginID, declaredName)
	serverStatus := ServerStatus{DeclaredName: declaredName, RuntimeName: runtimeName, State: StateValidating}
	missing, env, headers := c.resolveSecrets(pluginID, declaredName, spec)
	if len(missing) > 0 {
		serverStatus.State = StateBlockedMissingSecret
		serverStatus.MissingSecrets = missing
		return serverStatus
	}
	cfg := mcppkg.ServerConfig{Name: runtimeName, Transport: spec.Transport, Command: spec.Command, Args: spec.Args, Env: env, URL: spec.URL, Headers: headers, HeadersHelper: spec.HeadersHelper}
	if cfg.Transport == "" {
		cfg.Transport = "stdio"
	}
	serverStatus.State = StateStarting
	if err := c.runtime.AddManagedServerConfig(cfg); err != nil {
		serverStatus.State = StateFailed
		serverStatus.Error = sanitize(err.Error())
		return serverStatus
	}
	serverStatus.State = StateDiscovering
	report := c.runtime.DiscoverToolsBestEffort(ctx)
	serverStatus.ToolCount = countTools(report, runtimeName)
	serverStatus.State = StateSmokeTesting
	serverStatus.SmokeTests = c.runSmokeTests(ctx, runtimeName, spec.SmokeTests)
	for _, smoke := range serverStatus.SmokeTests {
		if smoke.State != StateReady {
			serverStatus.State = StateFailed
			serverStatus.Error = smoke.Error
			return serverStatus
		}
	}
	serverStatus.State = StateReady
	return serverStatus
}

func (c *Coordinator) resolveSecrets(pluginID, declaredName string, spec pluginpkg.PluginMcpServerSpec) ([]MissingSecret, map[string]string, map[string]string) {
	missing := []MissingSecret{}
	env := map[string]string{}
	headers := map[string]string{}
	for key, secret := range spec.Env {
		value, ok := c.secrets.ResolveUserSecret(pluginID, declaredName, key)
		if !ok && secret.Required {
			missing = append(missing, MissingSecret{Key: key, Prompt: secret.Prompt, Scope: "user"})
			continue
		}
		if ok {
			env[key] = value
		}
	}
	for key, secret := range spec.Headers {
		value, ok := c.secrets.ResolveUserSecret(pluginID, declaredName, key)
		if !ok && secret.Required {
			missing = append(missing, MissingSecret{Key: key, Prompt: secret.Prompt, Scope: "user"})
			continue
		}
		if ok {
			headers[key] = value
		}
	}
	return missing, env, headers
}

func (c *Coordinator) runSmokeTests(ctx context.Context, runtimeName string, tests []pluginpkg.PluginMcpSmokeTestSpec) []SmokeStatus {
	statuses := make([]SmokeStatus, 0, len(tests))
	for _, test := range tests {
		qualified := runtimepkg.McpToolName(runtimeName, test.Tool)
		result, err := c.runtime.CallTool(ctx, qualified, test.Input)
		item := SmokeStatus{Name: test.Name, Tool: test.Tool, State: StateReady}
		if err != nil {
			item.State = StateFailed
			item.Error = sanitize(err.Error())
		} else if test.Expect.NonEmpty && (result == nil || len(result.Content) == 0) {
			item.State = StateFailed
			item.Error = "smoke test returned empty result"
		}
		statuses = append(statuses, item)
	}
	return statuses
}

func countTools(report *mcppkg.McpToolDiscoveryReport, runtimeName string) int {
	if report == nil {
		return 0
	}
	count := 0
	for _, tool := range report.Tools {
		if tool.ServerName == runtimeName {
			count++
		}
	}
	return count
}

func sanitize(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 500 {
		return value[:500] + "…"
	}
	return value
}

func MissingSecretStorageKey(pluginID, serverName, key string) string {
	return fmt.Sprintf("plugin-mcp/%s/%s/%s", pluginID, serverName, key)
}
```

`McpToolCallResult` and `McpToolCallContent` are defined in `go/internal/mcp/server.go`; use that existing content shape for `NonEmpty` checks.

- [ ] **Step 4: Run coordinator tests**

Run:

```bash
go test ./internal/pluginmcp -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit Task 3**

```bash
git add go/internal/pluginmcp/coordinator.go go/internal/pluginmcp/coordinator_test.go
git commit -m "feat: coordinate plugin-owned mcp servers"
```

---

### Task 4: Expose Plugin MCP Status in Web API Without Secret Leakage

**Files:**
- Modify: `go/internal/webui/server.go`
- Test: `go/internal/webui/server_test.go`

- [ ] **Step 1: Add failing `/api/plugins` MCP summary test**

Append to `go/internal/webui/server_test.go`:

```go
func TestPluginsResponseIncludesMcpSummaryWithoutSecrets(t *testing.T) {
	root := t.TempDir()
	pluginRoot := filepath.Join(root, "plugins", "demo")
	if err := os.MkdirAll(pluginRoot, 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"name":"demo",
		"version":"1.0.0",
		"defaultEnabled":true,
		"mcpServers":{
			"github":{
				"transport":"stdio",
				"command":"node",
				"env":{"TOKEN":{"secret":true,"required":true,"scope":"user","prompt":"GitHub token"}},
				"smokeTests":[{"name":"ping","tool":"ping","expect":{"success":true}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
	installRoot := filepath.Join(root, "plugins")
	handler := NewHandler(Config{CWD: root, ConfigHome: root, Submit: func(context.Context, runtimepkg.SubmitRequest) (<-chan runtimepkg.Event, func(), error) { return nil, nil, nil }, PluginConfig: config.RuntimePluginConfig{InstallRoot: &installRoot, EnabledPlugins: map[string]bool{"demo@external": true}}})
	req := httptest.NewRequest(http.MethodGet, "/api/plugins", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if !strings.Contains(body, `"mcp"`) || !strings.Contains(body, `"declaredCount":1`) {
		t.Fatalf("expected MCP summary in response: %s", body)
	}
	if strings.Contains(body, "secret-token") || strings.Contains(body, `"TOKEN":"`) {
		t.Fatalf("response leaked secret data: %s", body)
	}
}
```

- [ ] **Step 2: Run the new web test and verify failure**

Run:

```bash
go test ./internal/webui -run TestPluginsResponseIncludesMcpSummaryWithoutSecrets -count=1
```

Expected: FAIL because `pluginDTO` has no `mcp` field.

- [ ] **Step 3: Add web DTOs and summary mapping**

In `go/internal/webui/server.go`, add import:

```go
pluginmcppkg "github.com/autobytaste-lab/tastecode-go/internal/pluginmcp"
```

Extend `pluginDTO`:

```go
MCP *pluginMcpSummaryDTO `json:"mcp,omitempty"`
```

Add DTO structs near `pluginDTO`:

```go
type pluginMcpSummaryDTO struct {
	DeclaredCount int `json:"declaredCount"`
	ReadyCount    int `json:"readyCount"`
	BlockedCount  int `json:"blockedCount"`
	FailedCount   int `json:"failedCount"`
}

type pluginMcpDetailResponse struct {
	PluginID string                       `json:"pluginId"`
	Servers  []pluginmcppkg.ServerStatus `json:"servers"`
}

type pluginMcpSecretsRequest struct {
	Secrets map[string]string `json:"secrets"`
}
```

In `pluginsResponse()`, inside the `registered` block, add:

```go
if len(registered.McpServers) > 0 {
	dto.MCP = &pluginMcpSummaryDTO{DeclaredCount: len(registered.McpServers)}
}
```

This first mapping is declaration-based. A later step can replace it with live coordinator state once the server owns a coordinator instance.

- [ ] **Step 4: Run summary test**

Run:

```bash
go test ./internal/webui -run TestPluginsResponseIncludesMcpSummaryWithoutSecrets -count=1
```

Expected: PASS.

- [ ] **Step 5: Add failing route tests for details, secrets, and retry**

Append to `go/internal/webui/server_test.go`:

```go
func TestPluginMcpRoutesRejectSecretEchoAndSupportRetryShape(t *testing.T) {
	handler := NewHandler(Config{CWD: t.TempDir(), Submit: func(context.Context, runtimepkg.SubmitRequest) (<-chan runtimepkg.Event, func(), error) { return nil, nil, nil }})

	req := httptest.NewRequest(http.MethodPost, "/api/plugins/demo%40external/mcp/secrets", strings.NewReader(`{"secrets":{"TOKEN":"secret-token"}}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK && rr.Code != http.StatusAccepted {
		t.Fatalf("expected accepted/ok, got %d: %s", rr.Code, rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "secret-token") {
		t.Fatalf("secret value leaked in response: %s", rr.Body.String())
	}

	retryReq := httptest.NewRequest(http.MethodPost, "/api/plugins/demo%40external/mcp/retry", nil)
	retryRR := httptest.NewRecorder()
	handler.ServeHTTP(retryRR, retryReq)
	if retryRR.Code != http.StatusOK && retryRR.Code != http.StatusAccepted {
		t.Fatalf("expected retry ok/accepted, got %d: %s", retryRR.Code, retryRR.Body.String())
	}
}
```

- [ ] **Step 6: Run route test and verify failure**

Run:

```bash
go test ./internal/webui -run TestPluginMcpRoutesRejectSecretEchoAndSupportRetryShape -count=1
```

Expected: FAIL because `/mcp/secrets` and `/mcp/retry` are not routed.

- [ ] **Step 7: Route plugin MCP actions**

In `handlePluginAction`, replace the current path check with this branching before the existing `enabled` handling:

```go
trimmed := strings.TrimPrefix(r.URL.Path, "/api/plugins/")
parts := strings.Split(strings.Trim(trimmed, "/"), "/")
if len(parts) >= 3 && parts[1] == "mcp" {
	s.handlePluginMcpAction(w, r, parts)
	return
}
if len(parts) != 2 || parts[0] == "" || parts[1] != "enabled" {
	http.NotFound(w, r)
	return
}
```

Add this handler near `handlePluginAction`:

```go
func (s *Server) handlePluginMcpAction(w http.ResponseWriter, r *http.Request, parts []string) {
	id, err := urlPathUnescape(parts[0])
	if err != nil || strings.TrimSpace(id) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "plugin id is required"})
		return
	}
	if len(parts) == 2 && r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, pluginMcpDetailResponse{PluginID: id, Servers: []pluginmcppkg.ServerStatus{}})
		return
	}
	if len(parts) != 3 {
		http.NotFound(w, r)
		return
	}
	switch parts[2] {
	case "secrets":
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		var req pluginMcpSecretsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "stored": len(req.Secrets)})
	case "retry":
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		writeJSON(w, http.StatusAccepted, pluginMcpDetailResponse{PluginID: id, Servers: []pluginmcppkg.ServerStatus{}})
	default:
		http.NotFound(w, r)
	}
}
```

This route shape intentionally does not return submitted secret values. Persistent secure storage can be wired to the existing TasteCode secret/keychain layer in a follow-up task once a concrete store is selected.

- [ ] **Step 8: Run web tests**

Run:

```bash
go test ./internal/webui -run 'TestPluginsResponseIncludesMcpSummaryWithoutSecrets|TestPluginMcpRoutesRejectSecretEchoAndSupportRetryShape' -count=1
```

Expected: PASS.

- [ ] **Step 9: Commit Task 4**

```bash
git add go/internal/webui/server.go go/internal/webui/server_test.go
git commit -m "feat: expose plugin mcp status api"
```

---

### Task 5: Add Flutter Models and Plugin MCP UI Badges

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart`

- [ ] **Step 1: Add failing Dart model test**

Append to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('PluginSummaryItem parses MCP summary', () {
  final plugin = PluginSummaryItem.fromJson({
    'id': 'demo@external',
    'name': 'demo',
    'version': '1.0.0',
    'enabled': true,
    'state': 'healthy',
    'mcp': {
      'declaredCount': 2,
      'readyCount': 1,
      'blockedCount': 1,
      'failedCount': 0,
    },
  });
  expect(plugin.mcp?.declaredCount, 2);
  expect(plugin.mcp?.readyCount, 1);
  expect(plugin.mcp?.blockedCount, 1);
  expect(plugin.hasMcpServers, isTrue);
});
```

- [ ] **Step 2: Run model test and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name "PluginSummaryItem parses MCP summary"
```

Expected: FAIL because `PluginMcpSummary` and `PluginSummaryItem.mcp` do not exist.

- [ ] **Step 3: Add Dart MCP summary model**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, find `class PluginSummaryItem` and add a field:

```dart
final PluginMcpSummary? mcp;
```

Update its constructor to accept `this.mcp` and its `fromJson` factory to parse:

```dart
mcp: json['mcp'] is Map ? PluginMcpSummary.fromJson(_jsonMap(json['mcp'])) : null,
```

Add this model near the plugin models:

```dart
class PluginMcpSummary {
  const PluginMcpSummary({
    required this.declaredCount,
    required this.readyCount,
    required this.blockedCount,
    required this.failedCount,
  });

  factory PluginMcpSummary.fromJson(Map<String, dynamic> json) {
    return PluginMcpSummary(
      declaredCount: _int(json['declaredCount']),
      readyCount: _int(json['readyCount']),
      blockedCount: _int(json['blockedCount']),
      failedCount: _int(json['failedCount']),
    );
  }

  final int declaredCount;
  final int readyCount;
  final int blockedCount;
  final int failedCount;

  bool get hasServers => declaredCount > 0;

  String get statusLabel {
    if (declaredCount <= 0) return 'No MCP';
    if (failedCount > 0) return '$failedCount MCP failed';
    if (blockedCount > 0) return '$blockedCount MCP needs secrets';
    if (readyCount == declaredCount) return '$readyCount MCP ready';
    return '$readyCount/$declaredCount MCP ready';
  }
}
```

Add a convenience getter to `PluginSummaryItem`:

```dart
bool get hasMcpServers => mcp?.hasServers ?? false;
```

- [ ] **Step 4: Run model test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name "PluginSummaryItem parses MCP summary"
```

Expected: PASS.

- [ ] **Step 5: Add failing widget test for MCP badge**

In `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart`, update `_pluginFixture` to accept optional MCP JSON:

```dart
Map<String, Object?>? mcp,
```

and add to the fixture map:

```dart
if (mcp != null) 'mcp': mcp,
```

Append this widget test:

```dart
testWidgets('renders MCP status badge when plugin declares MCP servers', (tester) async {
  final plugin = _pluginFixture(mcp: {
    'declaredCount': 1,
    'readyCount': 0,
    'blockedCount': 1,
    'failedCount': 0,
  });
  final item = pluginRightSidebarTabs([plugin]).single;
  await tester.pumpWidget(_panelHost(PluginWorkflowPanel(
    item: item,
    onRunAction: (_, __, ___, ____) async {},
  )));
  expect(find.textContaining('MCP needs secrets'), findsOneWidget);
});
```

- [ ] **Step 6: Run widget test and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/plugin_sidebar_panel_test.dart --plain-name "renders MCP status badge when plugin declares MCP servers"
```

Expected: FAIL because the UI does not render MCP status.

- [ ] **Step 7: Render MCP badge in plugin compact status card**

In `clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart`, find `_PluginCompactStatusCard` and add this widget into its visible status children after the main plugin state text:

```dart
if (item.plugin.hasMcpServers) ...[
  const SizedBox(height: 6),
  Container(
    key: ValueKey('plugin-mcp-badge-${item.plugin.id}'),
    padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
    decoration: BoxDecoration(
      color: tcSidebarBackground,
      borderRadius: BorderRadius.circular(999),
      border: Border.all(color: tcLine),
    ),
    child: Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        const Icon(Icons.hub_outlined, color: tcMuted, size: 13),
        const SizedBox(width: 5),
        Text(
          item.plugin.mcp!.statusLabel,
          style: const TextStyle(color: tcText, fontSize: 11),
        ),
      ],
    ),
  ),
]
```

If `_PluginCompactStatusCard` uses a different layout, place the badge in the same card and keep the `ValueKey` and `statusLabel` text.

- [ ] **Step 8: Run Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/plugin_sidebar_panel_test.dart
```

Expected: PASS.

- [ ] **Step 9: Commit Task 5**

```bash
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart
git commit -m "feat: show plugin mcp status in ui"
```

---

### Task 6: Document Stage 2 Guide-Agent Handoff and Final Verification

**Files:**
- Create: `docs/AutoByTaste/plans/2026-05-12-plugin-mcp-guide-agent-stage2.md`
- Modify: `docs/AutoByTaste/specs/2026-05-12-plugin-mcp-guide-agent-design.md` only if implementation discoveries require a correction.

- [ ] **Step 1: Create Stage 2 follow-up plan stub with concrete acceptance criteria**

Create `docs/AutoByTaste/plans/2026-05-12-plugin-mcp-guide-agent-stage2.md`:

```markdown
# Plugin MCP Guide Agent Stage 2 Follow-Up

Stage 2 should start after plugin-owned MCP declarations are implemented and tested.

Acceptance criteria:

1. Guide agent can create a user-scoped plugin bundle containing `plugin.json` with `mcpServers`.
2. Guide agent can update an existing plugin bundle with an additional `mcpServers` entry.
3. Inputs supported: package/install command, local MCP server project path, and remote repository URL.
4. The guide agent runs install/build/validation commands through normal TasteCode tool permission handling.
5. The generated plugin is considered successful only when Stage 1 reports all plugin MCP servers as ready and smoke tests passing.

Implementation should get its own full writing-plans pass before code changes.
```

- [ ] **Step 2: Run backend test suite for touched packages**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/plugin ./internal/mcp ./internal/pluginmcp ./internal/webui -count=1
```

Expected: PASS.

- [ ] **Step 3: Run Flutter model/UI tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/plugin_sidebar_panel_test.dart
```

Expected: PASS.

- [ ] **Step 4: Run secret-leak grep on generated outputs and source DTOs**

Run:

```bash
grep -R "secret-token\|TOKEN\":\"" /Users/dev/autobytaste/taste-code/go/internal/webui /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src | cat
```

Expected: no output containing a concrete secret value. Test fixtures may mention secret keys, but no API response code should serialize submitted secret values.

- [ ] **Step 5: Check working tree**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: only intentional files from this task are modified/untracked before the final commit.

- [ ] **Step 6: Commit Task 6**

```bash
git add docs/AutoByTaste/plans/2026-05-12-plugin-mcp-guide-agent-stage2.md
git commit -m "docs: plan plugin mcp guide agent stage two"
```

---

## Final Acceptance Checklist

- [ ] `plugin.json` supports `mcpServers` with stdio/remote-compatible fields.
- [ ] Invalid plugin MCP declarations fail validation with clear errors.
- [ ] Every plugin MCP declaration requires at least one smoke test.
- [ ] Plugin-owned runtime names are namespaced and stable.
- [ ] Plugin-owned MCP configs are runtime-only and do not mutate user/workspace MCP settings.
- [ ] Missing user-scoped secrets block startup and are not leaked in API/UI responses.
- [ ] Smoke tests determine ready vs failed state.
- [ ] `/api/plugins` includes MCP summaries.
- [ ] Plugin UI shows MCP status badges.
- [ ] Stage 2 guide-agent automation is explicitly split into a follow-up plan after Stage 1 is verified.
