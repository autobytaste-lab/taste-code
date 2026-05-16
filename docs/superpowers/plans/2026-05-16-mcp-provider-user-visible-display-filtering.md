# MCP Provider User-Visible Display Filtering Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Hide TasteCode-owned built-in MCP providers from user-visible provider list responses while preserving their runtime/config behavior and direct detail/action access.

**Architecture:** Add a presentation-only visibility flag to compiled MCP provider DTOs, defaulting providers to visible except TasteCode-owned built-in providers. The web list endpoint filters hidden providers out, while detail lookup and lifecycle actions continue to compile the complete provider set. Marketplace, manual, MCP Connect, and third-party plugin providers remain visible.

**Tech Stack:** Go, `internal/mcpprovider` provider compilation, `internal/webui` HTTP handlers, standard `testing` + `httptest`.

---

## File Structure

- `go/internal/mcpprovider/provider.go`
  - Owns MCP provider DTOs and provider compilation.
  - Add `UserVisible bool` to `Provider` JSON as `userVisible`.
  - Set `UserVisible` during provider creation.
  - Add helper `providerUserVisible(provider Provider) bool` and `VisibleResponse(response Response) Response` to filter list responses without destroying hidden provider data.
  - Add helper `isTasteCodeOwnedBuiltinPluginProvider(plugin *plugin.RegisteredPlugin) bool` for the hidden-provider boundary.
- `go/internal/mcpprovider/provider_test.go`
  - New focused unit tests for visibility filtering semantics.
  - Tests do not require web server setup.
- `go/internal/webui/plugin_mcp_handlers.go`
  - Change only `handleMCPProviders` to return `mcpprovider.VisibleResponse(s.mcpProvidersResponse())`.
  - Leave `findMCPProvider`, detail, enable/disable, approval, secret, retry, and OAuth code paths on the complete response.
- `go/internal/webui/server_test.go`
  - Add API-level tests proving hidden TasteCode-owned built-in providers are omitted from `/api/mcp/providers` but still available through `/api/mcp/providers/{id}`.
  - Keep existing plugin, MCP Connect, marketplace, and manual tests unchanged.

---

### Task 1: Add Provider Visibility Metadata and Unit Filtering

**Files:**
- Modify: `go/internal/mcpprovider/provider.go`
- Create: `go/internal/mcpprovider/provider_test.go`

- [ ] **Step 1: Write failing unit tests for visibility defaults and filtering**

Create `go/internal/mcpprovider/provider_test.go` with this complete content:

```go
package mcpprovider

import "testing"

func TestVisibleResponseFiltersHiddenProvidersButPreservesFailures(t *testing.T) {
	input := Response{
		Providers: []Provider{
			{ID: "tastecode-builtin@builtin:status", DisplayName: "TasteCode: status", Origin: OriginBuiltinPlugin, UserVisible: false},
			{ID: "github@bundled:github", DisplayName: "GitHub", Origin: OriginBundledPlugin, UserVisible: true},
			{ID: "mcp:docs", DisplayName: "Docs", Origin: OriginManual},
		},
		Failures: []Failure{{Kind: "manifest", Error: "bad manifest"}},
	}

	out := VisibleResponse(input)

	if len(out.Providers) != 2 {
		t.Fatalf("visible providers len = %d: %+v", len(out.Providers), out.Providers)
	}
	if out.Providers[0].ID != "github@bundled:github" || out.Providers[1].ID != "mcp:docs" {
		t.Fatalf("unexpected visible provider order/content: %+v", out.Providers)
	}
	if len(out.Failures) != 1 || out.Failures[0].Error != "bad manifest" {
		t.Fatalf("failures should be preserved: %+v", out.Failures)
	}
}

func TestProviderUserVisibleDefaultsTrueForBackwardCompatibility(t *testing.T) {
	provider := Provider{ID: "legacy-provider", DisplayName: "Legacy"}
	if !providerUserVisible(provider) {
		t.Fatalf("providers without explicit visibility should remain visible: %+v", provider)
	}
}

func TestProviderUserVisibleHonorsExplicitHidden(t *testing.T) {
	provider := Provider{ID: "tastecode-builtin@builtin:status", DisplayName: "TasteCode: status", UserVisible: false}
	if providerUserVisible(provider) {
		t.Fatalf("explicitly hidden provider should not be visible: %+v", provider)
	}
}
```

- [ ] **Step 2: Run the new tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpprovider -run 'TestVisibleResponse|TestProviderUserVisible' -count=1
```

Expected: FAIL because `Provider.UserVisible`, `VisibleResponse`, and `providerUserVisible` do not exist yet.

- [ ] **Step 3: Add visibility field and filtering implementation**

In `go/internal/mcpprovider/provider.go`, update the `Provider` struct by adding `UserVisible` after `RuntimeName`:

```go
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
```

Still in `provider.go`, add these helpers after the `Response` type:

```go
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

func providerUserVisible(provider Provider) bool {
	if !provider.UserVisible && isTasteCodeOwnedProviderID(provider.ID) {
		return false
	}
	return true
}

func isTasteCodeOwnedProviderID(id string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	return strings.HasPrefix(id, "tastecode") || strings.Contains(id, "@builtin")
}
```

- [ ] **Step 4: Set `UserVisible` on compiled plugin providers**

In `pluginProviders(...)`, immediately before appending the `Provider`, add:

```go
		userVisible := !isTasteCodeOwnedBuiltinPluginProvider(plugin)
```

Then add the field to the `Provider{...}` literal:

```go
			UserVisible:       userVisible,
```

- [ ] **Step 5: Set `UserVisible` true on MCP Connect and manual providers**

In `mcpConnectProvider(...)`, add this field to the returned `Provider{...}` literal:

```go
		UserVisible:    true,
```

In `manualProviders(...)`, add this field to the `Provider{...}` literal:

```go
			UserVisible:    true,
```

- [ ] **Step 6: Add TasteCode-owned built-in helper**

In `go/internal/mcpprovider/provider.go`, add this helper near `originForPluginKind`:

```go
func isTasteCodeOwnedBuiltinPluginProvider(plugin *pluginpkg.RegisteredPlugin) bool {
	if plugin == nil || plugin.Metadata.Kind != pluginpkg.Builtin {
		return false
	}
	id := strings.ToLower(strings.TrimSpace(plugin.Metadata.ID))
	name := strings.ToLower(strings.TrimSpace(plugin.Metadata.Name))
	if strings.HasPrefix(id, "tastecode") || strings.Contains(id, "tastecode") {
		return true
	}
	return strings.HasPrefix(name, "tastecode") || strings.Contains(name, "tastecode")
}
```

- [ ] **Step 7: Run unit tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpprovider -run 'TestVisibleResponse|TestProviderUserVisible' -count=1
```

Expected: PASS.

- [ ] **Step 8: Run all provider package tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpprovider -count=1
```

Expected: PASS.

- [ ] **Step 9: Commit provider visibility metadata**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/mcpprovider/provider.go go/internal/mcpprovider/provider_test.go && git commit -m "feat: add mcp provider visibility filtering"
```

Expected: commit succeeds.

---

### Task 2: Filter Only the Web List Endpoint

**Files:**
- Modify: `go/internal/webui/plugin_mcp_handlers.go`
- Modify: `go/internal/webui/server_test.go`

- [ ] **Step 1: Write failing web handler test for list-hidden/detail-available**

Append this test near the existing MCP provider endpoint tests in `go/internal/webui/server_test.go`, immediately after `TestMCPProvidersEndpointListsPluginProviderWithoutSecrets`:

```go
func TestMCPProvidersEndpointHidesTasteCodeOwnedBuiltinFromListButKeepsDetail(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := filepath.Join(dir, "go", "plugins", "tastecode-internal")
	if err := os.MkdirAll(pluginRoot, 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	manifest := `{
		"name":"TasteCode Internal",
		"version":"1.0.0",
		"description":"TasteCode-owned runtime MCP bridge",
		"kind":"builtin",
		"defaultEnabled":true,
		"mcpServers":{
			"status":{
				"transport":"stdio",
				"command":"node",
				"args":["status.js"],
				"smokeTests":[{"name":"status","tool":"tastecode_status","expect":{"success":true}}]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin manifest: %v", err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, ConfigHome: filepath.Join(dir, ".tastecode")})

	listReq := httptest.NewRequest(http.MethodGet, "/api/mcp/providers", nil)
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET providers = %d: %s", listRec.Code, listRec.Body.String())
	}
	var listBody mcpproviderpkg.Response
	if err := json.NewDecoder(listRec.Body).Decode(&listBody); err != nil {
		t.Fatalf("decode provider list: %v", err)
	}
	if len(listBody.Providers) != 0 {
		t.Fatalf("TasteCode-owned built-in provider should be hidden from list: %+v", listBody.Providers)
	}
	if strings.Contains(listRec.Body.String(), "tastecode-internal@builtin:status") || strings.Contains(listRec.Body.String(), "TasteCode Internal") {
		t.Fatalf("list response leaked hidden built-in provider: %s", listRec.Body.String())
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/mcp/providers/"+url.PathEscape("tastecode-internal@builtin:status"), nil)
	detailRec := httptest.NewRecorder()
	handler.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("GET hidden provider detail = %d: %s", detailRec.Code, detailRec.Body.String())
	}
	var detail mcpProviderDetailResponse
	if err := json.NewDecoder(detailRec.Body).Decode(&detail); err != nil {
		t.Fatalf("decode hidden provider detail: %v", err)
	}
	if detail.Provider.ID != "tastecode-internal@builtin:status" || detail.Provider.UserVisible {
		t.Fatalf("unexpected hidden provider detail: %+v", detail.Provider)
	}
	if detail.Provider.Origin != mcpproviderpkg.OriginBuiltinPlugin || !detail.Provider.Active {
		t.Fatalf("hidden provider should retain runtime metadata: %+v", detail.Provider)
	}
}
```

- [ ] **Step 2: Run the new web handler test and verify it fails before endpoint filtering**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run TestMCPProvidersEndpointHidesTasteCodeOwnedBuiltinFromListButKeepsDetail -count=1
```

Expected before the handler change: FAIL because `/api/mcp/providers` still returns the hidden provider.

- [ ] **Step 3: Filter the list endpoint only**

In `go/internal/webui/plugin_mcp_handlers.go`, replace `handleMCPProviders` with:

```go
func (s *Server) handleMCPProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, mcpproviderpkg.VisibleResponse(s.mcpProvidersResponse()))
}
```

Do not change `findMCPProvider`; it must keep using the unfiltered `s.mcpProvidersResponse()` so details/actions continue to work for hidden providers.

- [ ] **Step 4: Run the hidden-list/detail test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run TestMCPProvidersEndpointHidesTasteCodeOwnedBuiltinFromListButKeepsDetail -count=1
```

Expected: PASS.

- [ ] **Step 5: Run existing MCP provider web tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestMCPProvidersEndpoint|TestMCPProvider' -count=1
```

Expected: PASS. Existing visible plugin, MCP Connect, marketplace, and lifecycle tests still pass.

- [ ] **Step 6: Commit web endpoint filtering**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui/plugin_mcp_handlers.go go/internal/webui/server_test.go && git commit -m "fix: hide built-in tastecode mcp providers from list"
```

Expected: commit succeeds.

---

### Task 3: Regression Coverage for Non-Hidden Provider Classes

**Files:**
- Modify: `go/internal/mcpprovider/provider_test.go`

- [ ] **Step 1: Add regression tests for provider class visibility**

Append these tests to `go/internal/mcpprovider/provider_test.go`:

```go
func TestProviderVisibilityLeavesNonTasteCodeProviderClassesVisible(t *testing.T) {
	providers := []Provider{
		{ID: "github@bundled:github", Origin: OriginBundledPlugin, UserVisible: true},
		{ID: "mcp-client-docs", Origin: OriginMCPConnect, UserVisible: true},
		{ID: "mcp:docs", Origin: OriginManual, UserVisible: true},
		{ID: "mcp:github", Origin: OriginMarketplace, UserVisible: true},
		{ID: "custom-plugin@external:server", Origin: OriginExternalPlugin, UserVisible: true},
	}
	response := VisibleResponse(Response{Providers: providers})
	if len(response.Providers) != len(providers) {
		t.Fatalf("non-hidden provider classes should remain visible: %+v", response.Providers)
	}
	for i, provider := range response.Providers {
		if provider.ID != providers[i].ID {
			t.Fatalf("provider order changed at %d: got %q want %q", i, provider.ID, providers[i].ID)
		}
	}
}

func TestProviderVisibilityDoesNotHideThirdPartyBuiltinWithoutTasteCodeIdentity(t *testing.T) {
	provider := Provider{ID: "acme@builtin:server", DisplayName: "Acme", Origin: OriginBuiltinPlugin, UserVisible: true}
	response := VisibleResponse(Response{Providers: []Provider{provider}})
	if len(response.Providers) != 1 || response.Providers[0].ID != "acme@builtin:server" {
		t.Fatalf("third-party built-in provider with explicit visibility should remain visible: %+v", response.Providers)
	}
}
```

- [ ] **Step 2: Run provider regression tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpprovider -run 'TestProviderVisibility|TestVisibleResponse|TestProviderUserVisible' -count=1
```

Expected: PASS.

- [ ] **Step 3: If `TestProviderVisibilityDoesNotHideThirdPartyBuiltinWithoutTasteCodeIdentity` fails, tighten filtering**

If the test fails because `providerUserVisible` hides all `@builtin` IDs, replace `providerUserVisible` and `isTasteCodeOwnedProviderID` in `go/internal/mcpprovider/provider.go` with this stricter implementation:

```go
func providerUserVisible(provider Provider) bool {
	if provider.UserVisible {
		return true
	}
	id := strings.ToLower(strings.TrimSpace(provider.ID))
	name := strings.ToLower(strings.TrimSpace(provider.DisplayName))
	pluginID := strings.ToLower(strings.TrimSpace(provider.PluginID))
	pluginName := strings.ToLower(strings.TrimSpace(provider.PluginName))
	return !(strings.Contains(id, "tastecode") || strings.Contains(name, "tastecode") || strings.Contains(pluginID, "tastecode") || strings.Contains(pluginName, "tastecode"))
}
```

Remove the now-unused `isTasteCodeOwnedProviderID` helper if no other code references it.

- [ ] **Step 4: Re-run provider regression tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpprovider -run 'TestProviderVisibility|TestVisibleResponse|TestProviderUserVisible' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit regression coverage**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/mcpprovider/provider.go go/internal/mcpprovider/provider_test.go && git commit -m "test: cover mcp provider visibility classes"
```

Expected: commit succeeds. If Task 3 Step 3 made no code change, only `provider_test.go` is staged.

---

### Task 4: Full Validation and Cleanup

**Files:**
- Verify: `go/internal/mcpprovider/provider.go`
- Verify: `go/internal/mcpprovider/provider_test.go`
- Verify: `go/internal/webui/plugin_mcp_handlers.go`
- Verify: `go/internal/webui/server_test.go`

- [ ] **Step 1: Format modified Go files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && gofmt -w internal/mcpprovider/provider.go internal/mcpprovider/provider_test.go internal/webui/plugin_mcp_handlers.go internal/webui/server_test.go
```

Expected: command exits 0.

- [ ] **Step 2: Run targeted package tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcpprovider ./internal/webui -count=1
```

Expected: PASS.

- [ ] **Step 3: Run broader Go tests if time permits**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./... -count=1
```

Expected: PASS. If an unrelated package fails, capture the exact package/test/error in the final implementation report and verify the targeted packages still pass.

- [ ] **Step 4: Inspect final diff for non-destructive behavior**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git diff -- go/internal/mcpprovider/provider.go go/internal/mcpprovider/provider_test.go go/internal/webui/plugin_mcp_handlers.go go/internal/webui/server_test.go
```

Expected diff properties:
- `handleMCPProviders` is the only web path that calls `VisibleResponse`.
- `findMCPProvider` and lifecycle action handlers still use the complete provider response.
- No settings write path removes or mutates hidden providers.
- No runtime manager path stops hidden providers just because they are hidden from the list.

- [ ] **Step 5: Commit final cleanup if needed**

If Step 1 or review created changes after prior commits, run:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/mcpprovider/provider.go go/internal/mcpprovider/provider_test.go go/internal/webui/plugin_mcp_handlers.go go/internal/webui/server_test.go && git commit -m "chore: validate mcp provider display filtering"
```

Expected: commit succeeds or there are no changes to commit.

---

## Self-Review Notes

- Spec coverage:
  - Hidden boundary: Task 1 sets `UserVisible=false` only for TasteCode-owned built-in plugin providers.
  - Non-destructive behavior: Task 2 filters only the list endpoint; detail/actions still use complete compile response.
  - Visible provider classes: Task 3 covers plugin, MCP Connect, manual, marketplace, and external providers.
  - Errors/failures: Task 1 keeps `Failures` in `VisibleResponse`.
  - Regression validation: Task 4 runs targeted and broad tests.
- Scan result: no placeholder markers, no undefined test names, and every command includes expected outcome.
- Type consistency:
  - Field name is `UserVisible` with JSON `userVisible`.
  - Filter helper is `VisibleResponse(response Response) Response`.
  - Detail response type remains `mcpProviderDetailResponse` from `internal/webui` tests.
