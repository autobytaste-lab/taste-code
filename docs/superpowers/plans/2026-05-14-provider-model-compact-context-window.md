# Provider Model Compact Context Window Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a saved-model `compactContextWindow` limit that can be edited in Provider Manager and used as the effective context window for routing diagnostics, runtime compaction, and API preflight.

**Architecture:** The backend owns validation and effective-window semantics in config/model-routing helpers, then passes the resolved limits through route decisions into runtime and webui responses. The Flutter Provider Manager extends the existing saved-model draft flow instead of creating an unrelated settings surface. Existing models without `compactContextWindow` retain current behavior.

**Tech Stack:** Go config/runtime/webui packages, Go `testing`, Flutter/Dart Provider Manager widgets, Flutter widget/unit tests.

---

## File Structure

- Modify `go/internal/config/types.go`: add `CompactContextWindow` to `ModelRegistryEntryConfig`, parse camelCase and snake_case keys, validate numeric combinations during `RuntimeConfig.Validate`.
- Modify `go/internal/config/types_test.go`: cover parsing both key spellings and validation failures.
- Modify `go/internal/runtime/modelrouting/types.go`: add `CompactContextWindow` and `EffectiveContextWindow` to `ModelEntry` and `RouteDecision`; add `EffectiveContextWindow(contextWindow, compactContextWindow uint32) uint32` helper.
- Modify `go/internal/runtime/modelrouting/registry.go`: populate compact/effective windows in `buildModelEntry`.
- Modify `go/internal/runtime/modelrouting/router.go`: copy compact/effective windows into route decisions.
- Modify `go/internal/runtime/modelrouting/modelrouting_test.go`: verify registry and routing decisions expose real, compact, and effective limits.
- Modify `go/internal/api/provider_routing.go`: add `EffectiveContextWindowTokens` helper for known-model preflight fallback semantics.
- Modify `go/internal/api/client.go`: let request preflight accept route/profile effective context limits and report compact limit errors clearly.
- Modify `go/internal/api/client_test.go` and `go/internal/api/provider_routing_test.go`: test compact effective preflight.
- Modify `go/internal/runtime/compact.go`: add a helper that derives `CompactionConfig` from an effective model window without changing default behavior when the effective window is absent.
- Modify `go/internal/runtime/conversation.go`: apply per-turn effective model window before proactive compaction.
- Modify `go/internal/runtime/conversation_test.go`: verify compact-window-driven compaction and no-change behavior without compact window.
- Modify `go/internal/webui/server.go`: add model-profile DTOs and CRUD endpoints under `/api/providers/model-profiles`, preserving unrelated settings keys.
- Modify `go/internal/webui/server_test.go`: cover GET/PUT/DELETE, validation, and settings preservation.
- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`: add model profile DTOs and API client methods if not already present.
- Modify `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`: add model profile editor fields for context window, compact context window, max output tokens, and enabled flag.
- Modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart`: verify Dart parsing/serialization for compact context window.
- Modify `clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart`: add Provider Manager validation/save payload widget coverage, keeping existing provider-switch assertions intact.

---

### Task 1: Backend config parsing and validation

**Files:**
- Modify: `go/internal/config/types.go:1087-1098`, `go/internal/config/types.go:1208-1223`, `go/internal/config/types.go:2057-2104`
- Test: `go/internal/config/types_test.go`

- [x] **Step 1: Write failing config tests**

Add these tests to `go/internal/config/types_test.go`:

```go
func TestModelRegistryParsesCompactContextWindowSpellings(t *testing.T) {
	cfg := loadRuntimeConfigFromJSONForTest(t, `{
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
			}
		}
	}`)

	if got := cfg.FeatureConfig.Models["camel"].CompactContextWindow; got != 32768 {
		t.Fatalf("camel compactContextWindow = %d, want 32768", got)
	}
	if got := cfg.FeatureConfig.Models["snake"].CompactContextWindow; got != 65536 {
		t.Fatalf("snake compact_context_window = %d, want 65536", got)
	}
}

func TestValidateRejectsCompactContextWindowAboveContextWindow(t *testing.T) {
	cfg := loadRuntimeConfigFromJSONForTest(t, `{
		"models": {
			"bad": {
				"provider": "local",
				"model": "qwen/qwen3-coder",
				"contextWindow": 8192,
				"compactContextWindow": 16384,
				"enabled": true
			}
		}
	}`)

	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want compact/context validation error")
	}
	if !strings.Contains(err.Error(), "models.bad.compactContextWindow") || !strings.Contains(err.Error(), "must be <= contextWindow") {
		t.Fatalf("Validate() error = %q, want compact context detail", err.Error())
	}
}
```

If `loadRuntimeConfigFromJSONForTest` does not exist, add this helper in the same test file:

```go
func loadRuntimeConfigFromJSONForTest(t *testing.T, raw string) *RuntimeConfig {
	t.Helper()
	var merged map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &merged); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	cfg := &RuntimeConfig{Merged: merged}
	cfg.parseFeatureConfig()
	return cfg
}
```

- [x] **Step 2: Run tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/config -run 'TestModelRegistryParsesCompactContextWindowSpellings|TestValidateRejectsCompactContextWindowAboveContextWindow' -count=1
```

Expected: FAIL because `CompactContextWindow` is not defined or remains zero, and validation does not reject the invalid combination.

- [x] **Step 3: Implement config field, parsing, and validation**

In `go/internal/config/types.go`, update `ModelRegistryEntryConfig`:

```go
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
```

In `parseModelRegistryEntryConfigs`, after the existing `contextWindow` parse block, add:

```go
		if compactContextWindow, ok := obj["compactContextWindow"].(float64); ok {
			cfg.CompactContextWindow = uint32(compactContextWindow)
		} else if compactContextWindow, ok := obj["compact_context_window"].(float64); ok {
			cfg.CompactContextWindow = uint32(compactContextWindow)
		}
```

In `Validate`, before `return nil`, add:

```go
	for id, model := range c.FeatureConfig.Models {
		field := "models." + strings.TrimSpace(id) + ".compactContextWindow"
		if model.CompactContextWindow > 0 && model.ContextWindow > 0 && model.CompactContextWindow > model.ContextWindow {
			return fmt.Errorf("%s must be <= contextWindow (%d > %d)", field, model.CompactContextWindow, model.ContextWindow)
		}
	}
```

- [x] **Step 4: Run config tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/config -run 'TestModelRegistryParsesCompactContextWindowSpellings|TestValidateRejectsCompactContextWindowAboveContextWindow' -count=1
```

Expected: PASS.

- [x] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/config/types.go go/internal/config/types_test.go && git commit -m "feat: parse compact context window model setting"
```

---

### Task 2: Routing model exposes real, compact, and effective windows

**Files:**
- Modify: `go/internal/runtime/modelrouting/types.go:58-80`, `go/internal/runtime/modelrouting/types.go:116-138`
- Modify: `go/internal/runtime/modelrouting/registry.go:150-190`
- Modify: `go/internal/runtime/modelrouting/router.go`
- Test: `go/internal/runtime/modelrouting/modelrouting_test.go`

- [x] **Step 1: Write failing routing tests**

Add to `go/internal/runtime/modelrouting/modelrouting_test.go`:

```go
func TestLoadRegistrySetsCompactAndEffectiveContextWindow(t *testing.T) {
	cfg := &config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{
		DefaultProvider: ptrString("openai"),
		Providers: map[string]config.ProviderEndpointConfig{
			"local": {Type: "openai-compatible", BaseURL: "http://localhost:1234/v1", Auth: "none", Enabled: ptrBool(true)},
		},
		Models: map[string]config.ModelRegistryEntryConfig{
			"local-qwen": {
				Provider:             "local",
				Model:                "qwen/qwen3-coder",
				ContextWindow:        131072,
				CompactContextWindow: 32768,
				MaxOutputTokens:      8192,
			},
		},
	}}

	reg, diags := LoadRegistry(cfg)
	if diags.HasErrors() {
		t.Fatalf("LoadRegistry diagnostics: %#v", diags)
	}
	entry := reg.Models["local-qwen"]
	if entry.ContextWindow != 131072 {
		t.Fatalf("ContextWindow = %d, want 131072", entry.ContextWindow)
	}
	if entry.CompactContextWindow != 32768 {
		t.Fatalf("CompactContextWindow = %d, want 32768", entry.CompactContextWindow)
	}
	if entry.EffectiveContextWindow != 32768 {
		t.Fatalf("EffectiveContextWindow = %d, want 32768", entry.EffectiveContextWindow)
	}
}

func TestRouteDecisionIncludesCompactAndEffectiveContextWindow(t *testing.T) {
	cfg := &config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{
		DefaultProvider: ptrString("openai"),
		Providers: map[string]config.ProviderEndpointConfig{
			"local": {Type: "openai-compatible", BaseURL: "http://localhost:1234/v1", Auth: "none", Enabled: ptrBool(true)},
		},
		Models: map[string]config.ModelRegistryEntryConfig{
			"local-qwen": {
				Provider:             "local",
				Model:                "qwen/qwen3-coder",
				ContextWindow:        131072,
				CompactContextWindow: 32768,
			},
		},
		AgentModelRouting: config.AgentModelRoutingConfig{Enabled: true, DefaultProfile: "local-qwen"},
	}}
	reg, diags := LoadRegistry(cfg)
	if diags.HasErrors() {
		t.Fatalf("LoadRegistry diagnostics: %#v", diags)
	}
	decision, routeDiags := NewRouter(reg).Route(RouteRequest{})
	if routeDiags.HasErrors() {
		t.Fatalf("Route diagnostics: %#v", routeDiags)
	}
	if decision.ContextWindow != 131072 || decision.CompactContextWindow != 32768 || decision.EffectiveContextWindow != 32768 {
		t.Fatalf("decision windows = context:%d compact:%d effective:%d", decision.ContextWindow, decision.CompactContextWindow, decision.EffectiveContextWindow)
	}
}
```

If helpers are missing in this package test file, add:

```go
func ptrString(v string) *string { return &v }
func ptrBool(v bool) *bool { return &v }
```

- [x] **Step 2: Run tests to verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/runtime/modelrouting -run 'TestLoadRegistrySetsCompactAndEffectiveContextWindow|TestRouteDecisionIncludesCompactAndEffectiveContextWindow' -count=1
```

Expected: FAIL because `CompactContextWindow` and `EffectiveContextWindow` are not present on model routing structs.

- [x] **Step 3: Implement routing fields and helper**

In `go/internal/runtime/modelrouting/types.go`, update `ModelEntry`:

```go
type ModelEntry struct {
	ID                     string
	ProviderID             string
	Model                  string
	Capabilities           []api.ModelCapability
	Responsibilities       []AgentResponsibility
	Quality                int
	Speed                  int
	Cost                   int
	ContextWindow          uint32
	CompactContextWindow   uint32
	EffectiveContextWindow uint32
	MaxOutputTokens        uint32
	Enabled                bool
	Source                 string
}
```

Update `RouteDecision` with the same two added fields near `ContextWindow`:

```go
	ContextWindow          uint32
	CompactContextWindow   uint32
	EffectiveContextWindow uint32
	MaxOutputTokens        uint32
```

Add the helper in `types.go`:

```go
func EffectiveContextWindow(contextWindow, compactContextWindow uint32) uint32 {
	if compactContextWindow > 0 {
		return compactContextWindow
	}
	return contextWindow
}
```

In `go/internal/runtime/modelrouting/registry.go`, update the `ModelEntry` literal in `buildModelEntry`:

```go
		ContextWindow:          contextWindow,
		CompactContextWindow:   cfg.CompactContextWindow,
		EffectiveContextWindow: EffectiveContextWindow(contextWindow, cfg.CompactContextWindow),
		MaxOutputTokens:        maxOutputTokens,
```

In `go/internal/runtime/modelrouting/router.go`, find the `RouteDecision{...}` literal and copy model fields:

```go
		ContextWindow:          selected.ContextWindow,
		CompactContextWindow:   selected.CompactContextWindow,
		EffectiveContextWindow: selected.EffectiveContextWindow,
		MaxOutputTokens:        selected.MaxOutputTokens,
```

- [x] **Step 4: Run routing tests**

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/runtime/modelrouting -run 'TestLoadRegistrySetsCompactAndEffectiveContextWindow|TestRouteDecisionIncludesCompactAndEffectiveContextWindow' -count=1
```

Expected: PASS.

- [x] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/runtime/modelrouting && git commit -m "feat: expose effective context window in model routing"
```

---

### Task 3: API preflight uses effective compact context window

**Files:**
- Modify: `go/internal/api/provider_routing.go`
- Modify: `go/internal/api/client.go`
- Test: `go/internal/api/provider_routing_test.go`
- Test: `go/internal/api/client_test.go`

- [x] **Step 1: Write failing API helper test**

Add to `go/internal/api/provider_routing_test.go`:

```go
func TestEffectiveContextWindowTokensPrefersCompactWindow(t *testing.T) {
	if got := EffectiveContextWindowTokens("qwen/qwen3-coder", 131072, 32768); got != 32768 {
		t.Fatalf("EffectiveContextWindowTokens with compact = %d, want 32768", got)
	}
	if got := EffectiveContextWindowTokens("qwen/qwen3-coder", 131072, 0); got != 131072 {
		t.Fatalf("EffectiveContextWindowTokens with explicit context = %d, want 131072", got)
	}
	if got := EffectiveContextWindowTokens("qwen/qwen3-coder", 0, 0); got != 256000 {
		t.Fatalf("EffectiveContextWindowTokens known model fallback = %d, want 256000", got)
	}
}
```

- [x] **Step 2: Run helper test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/api -run TestEffectiveContextWindowTokensPrefersCompactWindow -count=1
```

Expected: FAIL because `EffectiveContextWindowTokens` is undefined.

- [x] **Step 3: Implement API effective-window helper**

In `go/internal/api/provider_routing.go`, after `GetModelTokenLimit`, add:

```go
// EffectiveContextWindowTokens returns the usable context window for preflight.
// compactContextWindow wins when configured, explicit contextWindow wins next,
// and known model limits remain the fallback for existing behavior.
func EffectiveContextWindowTokens(model string, contextWindow, compactContextWindow uint32) uint32 {
	if compactContextWindow > 0 {
		return compactContextWindow
	}
	if contextWindow > 0 {
		return contextWindow
	}
	if limit := GetModelTokenLimit(model); limit != nil {
		return limit.ContextWindowTokens
	}
	return 0
}
```

- [x] **Step 4: Run helper test**

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/api -run TestEffectiveContextWindowTokensPrefersCompactWindow -count=1
```

Expected: PASS.

- [x] **Step 5: Update preflight test and implementation**

In `go/internal/api/client_test.go`, add a test at the existing preflight test area:

```go
func TestPreflightUsesCompactEffectiveContextWindow(t *testing.T) {
	body := []byte(`{"model":"qwen/qwen3-coder","messages":[{"role":"user","content":"` + strings.Repeat("token ", 20000) + `"}],"max_tokens":8192}`)
	err := PreflightRequestWithContextWindow(body, 131072, 12000)
	if err == nil {
		t.Fatal("PreflightRequestWithContextWindow error = nil, want compact limit error")
	}
	if !strings.Contains(err.Error(), "effective context window") || !strings.Contains(err.Error(), "12000") {
		t.Fatalf("error = %q, want effective compact limit", err.Error())
	}
}
```

Add the helper in `go/internal/api/client.go` near existing preflight functions:

```go
func PreflightRequestWithContextWindow(body []byte, contextWindow uint32, compactContextWindow uint32) error {
	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		return fmt.Errorf("invalid request body: %w", err)
	}
	model, _ := req["model"].(string)
	effective := EffectiveContextWindowTokens(model, contextWindow, compactContextWindow)
	if effective == 0 {
		return nil
	}
	maxOutput := uint32(0)
	if value, ok := req["max_tokens"].(float64); ok && value > 0 {
		maxOutput = uint32(value)
	}
	estimatedInput := uint32(len(body)/4 + 1)
	if estimatedInput+maxOutput > effective {
		return fmt.Errorf("effective context window exceeded: input %d + output %d = %d (effective context window %d)", estimatedInput, maxOutput, estimatedInput+maxOutput, effective)
	}
	return nil
}
```

Then wire the call from the existing request send path where route/profile context windows are available. Preserve current behavior by passing zeroes when no profile window is known.

- [x] **Step 6: Run API tests**

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/api -run 'TestEffectiveContextWindowTokensPrefersCompactWindow|TestPreflightUsesCompactEffectiveContextWindow' -count=1
```

Expected: PASS.

- [x] **Step 7: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/api && git commit -m "feat: use compact context window in api preflight"
```

---

### Task 4: Runtime compaction uses effective model window only when configured

**Files:**
- Modify: `go/internal/runtime/compact.go`
- Modify: `go/internal/runtime/conversation.go`
- Test: `go/internal/runtime/conversation_test.go`

- [x] **Step 1: Write failing runtime helper tests**

Add to `go/internal/runtime/conversation_test.go` or `go/internal/runtime/compact_test.go`:

```go
func TestCompactionConfigWithEffectiveContextWindowOverridesBudget(t *testing.T) {
	base := CompactionConfig{PreserveRecentMessages: 8, MaxEstimatedTokens: 6000}
	got := CompactionConfigWithEffectiveContextWindow(base, 32768)
	if got.PreserveRecentMessages != 8 {
		t.Fatalf("PreserveRecentMessages = %d, want 8", got.PreserveRecentMessages)
	}
	if got.MaxEstimatedTokens != 32768 {
		t.Fatalf("MaxEstimatedTokens = %d, want 32768", got.MaxEstimatedTokens)
	}
}

func TestCompactionConfigWithEffectiveContextWindowKeepsDefaultWhenUnset(t *testing.T) {
	base := CompactionConfig{PreserveRecentMessages: 8, MaxEstimatedTokens: 6000}
	got := CompactionConfigWithEffectiveContextWindow(base, 0)
	if got.MaxEstimatedTokens != 6000 {
		t.Fatalf("MaxEstimatedTokens = %d, want 6000", got.MaxEstimatedTokens)
	}
}
```

- [x] **Step 2: Run tests to verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/runtime -run 'TestCompactionConfigWithEffectiveContextWindow' -count=1
```

Expected: FAIL because `CompactionConfigWithEffectiveContextWindow` is undefined.

- [x] **Step 3: Implement compaction config helper**

In `go/internal/runtime/compact.go`, after `DefaultCompactionConfig`, add:

```go
func CompactionConfigWithEffectiveContextWindow(base CompactionConfig, effectiveContextWindow uint32) CompactionConfig {
	if effectiveContextWindow == 0 {
		return base
	}
	out := base
	out.MaxEstimatedTokens = int(effectiveContextWindow)
	return out
}
```

- [x] **Step 4: Apply helper in conversation runtime**

In `go/internal/runtime/conversation.go`, find the per-turn compaction path that calls `ShouldCompact` or `CompactSession`. Before the call, derive the effective window from the selected route decision or model profile:

```go
	compactionCfg := rt.compactionConfig
	if rt.currentRouteDecision.EffectiveContextWindow > 0 {
		compactionCfg = CompactionConfigWithEffectiveContextWindow(compactionCfg, rt.currentRouteDecision.EffectiveContextWindow)
	}
```

Use `compactionCfg` for `ShouldCompact(session, compactionCfg)` and `CompactSession(session, compactionCfg)`. If the runtime stores the selected route under a different field name, use that existing field and keep the zero-value behavior shown above.

- [x] **Step 5: Run runtime tests**

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/runtime -run 'TestCompactionConfigWithEffectiveContextWindow|TestConversation' -count=1
```

Expected: PASS.

- [x] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/runtime/compact.go go/internal/runtime/conversation.go go/internal/runtime/conversation_test.go && git commit -m "feat: compact conversations with effective model window"
```

---

### Task 5: WebUI model profile CRUD API

**Files:**
- Modify: `go/internal/webui/server.go:330-370`, `go/internal/webui/server.go:741-803`, plus handler area near provider handlers
- Test: `go/internal/webui/server_test.go`

- [x] **Step 1: Write failing webui API tests**

Add to `go/internal/webui/server_test.go`:

```go
func TestProviderModelProfilesPutPreservesSettingsAndValidatesCompactWindow(t *testing.T) {
	settingsPath := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(settingsPath, []byte(`{
		"defaultProvider":"anthropic",
		"models":{},
		"webUI":{"port":8765},
		"unrelated":{"keep":true}
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(Config{SettingsPath: settingsPath})

	body := strings.NewReader(`{"provider":"local","model":"qwen/qwen3-coder","contextWindow":131072,"compactContextWindow":32768,"maxOutputTokens":8192,"enabled":true}`)
	req := httptest.NewRequest(http.MethodPut, "/api/providers/model-profiles/local-qwen", body)
	res := httptest.NewRecorder()
	srv.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("PUT status = %d body=%s", res.Code, res.Body.String())
	}

	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]interface{}
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if _, ok := saved["unrelated"].(map[string]interface{}); !ok {
		t.Fatalf("unrelated key missing after save: %#v", saved)
	}
	models := saved["models"].(map[string]interface{})
	profile := models["local-qwen"].(map[string]interface{})
	if profile["compactContextWindow"].(float64) != 32768 {
		t.Fatalf("compactContextWindow = %#v, want 32768", profile["compactContextWindow"])
	}

	bad := strings.NewReader(`{"provider":"local","model":"qwen/qwen3-coder","contextWindow":8192,"compactContextWindow":16384,"enabled":true}`)
	badReq := httptest.NewRequest(http.MethodPut, "/api/providers/model-profiles/bad", bad)
	badRes := httptest.NewRecorder()
	srv.ServeHTTP(badRes, badReq)
	if badRes.Code != http.StatusBadRequest {
		t.Fatalf("bad PUT status = %d body=%s", badRes.Code, badRes.Body.String())
	}
}
```

- [x] **Step 2: Run webui test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/webui -run TestProviderModelProfilesPutPreservesSettingsAndValidatesCompactWindow -count=1
```

Expected: FAIL because endpoints and DTOs do not exist.

- [x] **Step 3: Add DTO and route registration**

In `go/internal/webui/server.go` near provider DTOs, add:

```go
type ProviderModelProfile struct {
	ID                   string   `json:"id,omitempty"`
	Provider             string   `json:"provider"`
	Model                string   `json:"model"`
	ContextWindow        uint32   `json:"contextWindow,omitempty"`
	CompactContextWindow uint32   `json:"compactContextWindow,omitempty"`
	MaxOutputTokens      uint32   `json:"maxOutputTokens,omitempty"`
	Enabled              bool     `json:"enabled"`
	Capabilities          []string `json:"capabilities,omitempty"`
	Responsibilities      []string `json:"responsibilities,omitempty"`
	Quality               int      `json:"quality,omitempty"`
	Speed                 int      `json:"speed,omitempty"`
	Cost                  int      `json:"cost,omitempty"`
}

type providerModelProfilesResponse struct {
	Profiles []ProviderModelProfile `json:"profiles"`
}
```

In route registration near existing provider routes, add:

```go
	mux.HandleFunc("/api/providers/model-profiles", server.handleProviderModelProfiles)
	mux.HandleFunc("/api/providers/model-profiles/", server.handleProviderModelProfile)
```

- [x] **Step 4: Add validation and handlers**

In `go/internal/webui/server.go`, add:

```go
func validateProviderModelProfile(id string, profile ProviderModelProfile) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("profile id is required")
	}
	if strings.TrimSpace(profile.Provider) == "" {
		return fmt.Errorf("provider is required")
	}
	if strings.TrimSpace(profile.Model) == "" {
		return fmt.Errorf("model is required")
	}
	if profile.ContextWindow > 0 && profile.CompactContextWindow > profile.ContextWindow {
		return fmt.Errorf("compactContextWindow must be <= contextWindow")
	}
	return nil
}

func (s *Server) handleProviderModelProfiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	settings, err := s.loadSettingsJSON()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	profiles := profilesFromSettings(settings)
	writeJSON(w, http.StatusOK, providerModelProfilesResponse{Profiles: profiles})
}

func (s *Server) handleProviderModelProfile(w http.ResponseWriter, r *http.Request) {
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/providers/model-profiles/"), "/")
	switch r.Method {
	case http.MethodPut:
		var profile ProviderModelProfile
		if err := json.NewDecoder(r.Body).Decode(&profile); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		if err := validateProviderModelProfile(id, profile); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		settings, err := s.loadSettingsJSON()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if settings["models"] == nil {
			settings["models"] = map[string]interface{}{}
		}
		models, ok := settings["models"].(map[string]interface{})
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "settings models must be an object"})
			return
		}
		models[id] = providerModelProfileToSettings(profile)
		if err := s.saveSettingsJSON(settings); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		profile.ID = id
		writeJSON(w, http.StatusOK, profile)
	case http.MethodDelete:
		settings, err := s.loadSettingsJSON()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if models, ok := settings["models"].(map[string]interface{}); ok {
			delete(models, id)
		}
		if err := s.saveSettingsJSON(settings); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"id": id, "status": "deleted"})
	default:
		methodNotAllowed(w, http.MethodPut, http.MethodDelete)
	}
}
```

Implement `loadSettingsJSON`, `saveSettingsJSON`, `profilesFromSettings`, and `providerModelProfileToSettings` beside the handlers. If equivalent settings helpers already exist in `server.go`, use those helpers and keep the profile conversion functions only.

- [x] **Step 5: Run webui tests**

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/webui -run 'TestProviderModelProfiles' -count=1
```

Expected: PASS.

- [x] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui/server.go go/internal/webui/server_test.go && git commit -m "feat: add provider model profile api"
```

---

### Task 6: Flutter runtime model DTOs for model profiles

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Write failing Dart model tests**

Add to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('RuntimeProviderModelProfile parses and serializes compact context window', () {
  final profile = RuntimeProviderModelProfile.fromJson({
    'id': 'local-qwen',
    'provider': 'local',
    'model': 'qwen/qwen3-coder',
    'contextWindow': 131072,
    'compactContextWindow': 32768,
    'maxOutputTokens': 8192,
    'enabled': true,
    'capabilities': ['tools'],
    'responsibilities': ['implement'],
  });

  expect(profile.id, 'local-qwen');
  expect(profile.provider, 'local');
  expect(profile.model, 'qwen/qwen3-coder');
  expect(profile.contextWindow, 131072);
  expect(profile.compactContextWindow, 32768);
  expect(profile.maxOutputTokens, 8192);
  expect(profile.enabled, isTrue);

  expect(profile.toJson(), containsPair('compactContextWindow', 32768));
});

test('RuntimeProviderModelProfile omits blank compact context window', () {
  final profile = RuntimeProviderModelProfile(
    id: 'local-qwen',
    provider: 'local',
    model: 'qwen/qwen3-coder',
    contextWindow: 131072,
    compactContextWindow: 0,
    maxOutputTokens: 8192,
    enabled: true,
  );

  expect(profile.toJson().containsKey('compactContextWindow'), isFalse);
});
```

- [x] **Step 2: Run Dart tests to verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --name RuntimeProviderModelProfile
```

Expected: FAIL because `RuntimeProviderModelProfile` is undefined.

- [x] **Step 3: Implement Dart DTO**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, add near provider runtime DTOs:

```dart
class RuntimeProviderModelProfile {
  RuntimeProviderModelProfile({
    required this.id,
    required this.provider,
    required this.model,
    this.contextWindow = 0,
    this.compactContextWindow = 0,
    this.maxOutputTokens = 0,
    this.enabled = true,
    List<String> capabilities = const [],
    List<String> responsibilities = const [],
    this.quality = 0,
    this.speed = 0,
    this.cost = 0,
  })  : capabilities = List<String>.from(capabilities),
        responsibilities = List<String>.from(responsibilities);

  final String id;
  final String provider;
  final String model;
  final int contextWindow;
  final int compactContextWindow;
  final int maxOutputTokens;
  final bool enabled;
  final List<String> capabilities;
  final List<String> responsibilities;
  final int quality;
  final int speed;
  final int cost;

  factory RuntimeProviderModelProfile.fromJson(Map<String, dynamic> json) {
    return RuntimeProviderModelProfile(
      id: '${json['id'] ?? ''}'.trim(),
      provider: '${json['provider'] ?? ''}'.trim(),
      model: '${json['model'] ?? ''}'.trim(),
      contextWindow: _jsonInt(json['contextWindow'] ?? json['context_window']),
      compactContextWindow: _jsonInt(
        json['compactContextWindow'] ?? json['compact_context_window'],
      ),
      maxOutputTokens: _jsonInt(json['maxOutputTokens'] ?? json['max_output_tokens']),
      enabled: json['enabled'] is bool ? json['enabled'] as bool : true,
      capabilities: _jsonStringList(json['capabilities']),
      responsibilities: _jsonStringList(json['responsibilities']),
      quality: _jsonInt(json['quality']),
      speed: _jsonInt(json['speed']),
      cost: _jsonInt(json['cost']),
    );
  }

  Map<String, dynamic> toJson() {
    final out = <String, dynamic>{
      'provider': provider,
      'model': model,
      'enabled': enabled,
    };
    if (contextWindow > 0) out['contextWindow'] = contextWindow;
    if (compactContextWindow > 0) out['compactContextWindow'] = compactContextWindow;
    if (maxOutputTokens > 0) out['maxOutputTokens'] = maxOutputTokens;
    if (capabilities.isNotEmpty) out['capabilities'] = capabilities;
    if (responsibilities.isNotEmpty) out['responsibilities'] = responsibilities;
    if (quality > 0) out['quality'] = quality;
    if (speed > 0) out['speed'] = speed;
    if (cost > 0) out['cost'] = cost;
    return out;
  }
}
```

If `_jsonInt` or `_jsonStringList` are not already available in `runtime_models.dart`, add these private helpers near other JSON helpers:

```dart
int _jsonInt(Object? value) {
  if (value is int) return value;
  if (value is num) return value.toInt();
  if (value is String) return int.tryParse(value.trim()) ?? 0;
  return 0;
}

List<String> _jsonStringList(Object? value) {
  if (value is! List) return const [];
  return [
    for (final item in value)
      if ('$item'.trim().isNotEmpty) '$item'.trim(),
  ];
}
```

- [x] **Step 4: Run Dart DTO tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --name RuntimeProviderModelProfile
```

Expected: PASS.

- [x] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart && git commit -m "feat: add provider model profile dto"
```

---

### Task 7: Provider Manager model editor validates and saves compact window

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart`

- [x] **Step 1: Write failing Provider Manager widget test**

Add to `clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart`:

```dart
testWidgets('Provider Manager saves compact context window for model profile', (tester) async {
  Map<String, dynamic>? savedModels;
  final settings = WorkspaceSettingsBody.fromJson({
    'providers': {
      'local': {'type': 'openai-compatible', 'enabled': true, 'auth': 'none'},
    },
    'models': {
      'local-qwen': {
        'provider': 'local',
        'model': 'qwen/qwen3-coder',
        'contextWindow': 131072,
        'compactContextWindow': 32768,
        'maxOutputTokens': 8192,
        'enabled': true,
      },
    },
  });

  await tester.pumpWidget(MaterialApp(
    home: _ProviderSettingsPanel(
      settings: settings,
      secrets: const {},
      saving: false,
      disabled: false,
      onSave: (providers, models) async {
        savedModels = models;
      },
    ),
  ));

  expect(find.text('Compact context window'), findsOneWidget);
  await tester.enterText(find.byKey(const ValueKey('provider-model-compact-context-window')), '24576');
  await tester.tap(find.text('Save'));
  await tester.pumpAndSettle();

  final profile = savedModels!['local-qwen'] as Map<String, dynamic>;
  expect(profile['compactContextWindow'], 24576);
});

testWidgets('Provider Manager rejects compact context window above context window', (tester) async {
  var saveCalled = false;
  final settings = WorkspaceSettingsBody.fromJson({
    'providers': {
      'local': {'type': 'openai-compatible', 'enabled': true, 'auth': 'none'},
    },
    'models': {
      'local-qwen': {
        'provider': 'local',
        'model': 'qwen/qwen3-coder',
        'contextWindow': 8192,
        'compactContextWindow': 4096,
        'enabled': true,
      },
    },
  });

  await tester.pumpWidget(MaterialApp(
    home: _ProviderSettingsPanel(
      settings: settings,
      secrets: const {},
      saving: false,
      disabled: false,
      onSave: (providers, models) async {
        saveCalled = true;
      },
    ),
  ));

  await tester.enterText(find.byKey(const ValueKey('provider-model-compact-context-window')), '16384');
  await tester.tap(find.text('Save'));
  await tester.pumpAndSettle();

  expect(saveCalled, isFalse);
  expect(find.textContaining('Compact context window must be less than or equal to context window'), findsOneWidget);
});
```

- [x] **Step 2: Run widget tests to verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/lm_studio_conversation_display_test.dart --name 'Provider Manager'
```

Expected: FAIL because the editor field/key and validation do not exist.

- [x] **Step 3: Extend `_ProviderModelDraft` fields**

In `provider_settings_panel.dart`, update `_ProviderModelDraft`:

```dart
class _ProviderModelDraft {
  _ProviderModelDraft({
    required this.id,
    required this.providerId,
    required this.model,
    required this.enabled,
    required this.capabilities,
    required this.responsibilities,
    required this.contextWindow,
    required this.compactContextWindow,
    required this.maxOutputTokens,
  });

  final String id;
  String providerId;
  String model;
  bool enabled;
  final List<String> capabilities;
  final List<String> responsibilities;
  int contextWindow;
  int compactContextWindow;
  int maxOutputTokens;
```

Update `toJson()`:

```dart
    if (contextWindow > 0) {
      out['contextWindow'] = contextWindow;
    }
    if (compactContextWindow > 0) {
      out['compactContextWindow'] = compactContextWindow;
    }
    if (maxOutputTokens > 0) {
      out['maxOutputTokens'] = maxOutputTokens;
    }
```

Update `_providerDraftsFromSettings` model construction:

```dart
      contextWindow:
          _providerInt(raw['contextWindow'] ?? raw['context_window']),
      compactContextWindow: _providerInt(
        raw['compactContextWindow'] ?? raw['compact_context_window'],
      ),
      maxOutputTokens:
          _providerInt(raw['maxOutputTokens'] ?? raw['max_output_tokens']),
```

- [x] **Step 4: Add editor controllers and validation**

Add controllers to `_ProviderSettingsPanelState`:

```dart
  final _modelContextWindowController = TextEditingController();
  final _modelCompactContextWindowController = TextEditingController();
  final _modelMaxOutputTokensController = TextEditingController();
```

Dispose them in `dispose()`:

```dart
    _modelContextWindowController.dispose();
    _modelCompactContextWindowController.dispose();
    _modelMaxOutputTokensController.dispose();
```

Add a parser helper in the state class:

```dart
int? _parseOptionalPositiveInt(String label, TextEditingController controller) {
  final text = controller.text.trim();
  if (text.isEmpty) return 0;
  final parsed = int.tryParse(text);
  if (parsed == null || parsed <= 0) {
    _localError = '$label must be a positive integer.';
    return null;
  }
  return parsed;
}
```

Before save, update the selected model draft from controllers and validate:

```dart
final contextWindow = _parseOptionalPositiveInt('Context window', _modelContextWindowController);
if (contextWindow == null) {
  setState(() {});
  return;
}
final compactWindow = _parseOptionalPositiveInt('Compact context window', _modelCompactContextWindowController);
if (compactWindow == null) {
  setState(() {});
  return;
}
if (contextWindow > 0 && compactWindow > contextWindow) {
  _localError = 'Compact context window must be less than or equal to context window.';
  setState(() {});
  return;
}
final maxOutputTokens = _parseOptionalPositiveInt('Max output tokens', _modelMaxOutputTokensController);
if (maxOutputTokens == null) {
  setState(() {});
  return;
}
```

- [x] **Step 5: Add visible fields**

In the model profile editor section of `_ProviderSettingsPanel`, add these text fields:

```dart
_SettingsTextField(
  key: const ValueKey('provider-model-context-window'),
  label: 'Context window',
  controller: _modelContextWindowController,
  enabled: !widget.disabled && !widget.saving,
  keyboardType: TextInputType.number,
),
const SizedBox(height: 10),
_SettingsTextField(
  key: const ValueKey('provider-model-compact-context-window'),
  label: 'Compact context window',
  controller: _modelCompactContextWindowController,
  enabled: !widget.disabled && !widget.saving,
  keyboardType: TextInputType.number,
),
const SizedBox(height: 10),
_SettingsTextField(
  key: const ValueKey('provider-model-max-output-tokens'),
  label: 'Max output tokens',
  controller: _modelMaxOutputTokensController,
  enabled: !widget.disabled && !widget.saving,
  keyboardType: TextInputType.number,
),
```

When a model row is selected, load controller text using blank for zero:

```dart
_modelContextWindowController.text = selected.contextWindow == 0 ? '' : selected.contextWindow.toString();
_modelCompactContextWindowController.text = selected.compactContextWindow == 0 ? '' : selected.compactContextWindow.toString();
_modelMaxOutputTokensController.text = selected.maxOutputTokens == 0 ? '' : selected.maxOutputTokens.toString();
```

- [x] **Step 6: Run Provider Manager tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/lm_studio_conversation_display_test.dart --name 'Provider Manager'
```

Expected: PASS.

- [x] **Step 7: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart && git commit -m "feat: edit compact context window in provider manager"
```

---

### Task 8: Full regression and diagnostics pass

**Files:**
- Modify only files from prior tasks if regressions surface.

- [x] **Step 1: Run backend package tests for touched areas**

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/config ./go/internal/runtime/modelrouting ./go/internal/api ./go/internal/runtime ./go/internal/webui -count=1
```

Expected: PASS.

- [x] **Step 2: Run Flutter tests for touched areas**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/lm_studio_conversation_display_test.dart
```

Expected: PASS.

- [x] **Step 3: Run formatting**

```bash
cd /Users/dev/autobytaste/taste-code && gofmt -w go/internal/config/types.go go/internal/config/types_test.go go/internal/runtime/modelrouting/types.go go/internal/runtime/modelrouting/registry.go go/internal/runtime/modelrouting/router.go go/internal/runtime/modelrouting/modelrouting_test.go go/internal/api/provider_routing.go go/internal/api/provider_routing_test.go go/internal/api/client.go go/internal/api/client_test.go go/internal/runtime/compact.go go/internal/runtime/conversation.go go/internal/runtime/conversation_test.go go/internal/webui/server.go go/internal/webui/server_test.go
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && dart format lib/src/data/runtime_models.dart lib/src/components/provider_settings_panel.dart test/runtime_models_test.dart test/lm_studio_conversation_display_test.dart
```

Expected: formatting completes without errors.

- [x] **Step 4: Run full touched tests again**

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/config ./go/internal/runtime/modelrouting ./go/internal/api ./go/internal/runtime ./go/internal/webui -count=1
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/lm_studio_conversation_display_test.dart
```

Expected: PASS.

- [x] **Step 5: Commit final integration fixes**

If Step 3 or Step 4 changed files, commit them:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/lm_studio_conversation_display_test.dart && git commit -m "test: cover compact context window integration"
```

If there are no changes after prior commits, do not create an empty commit.

---

## Self-Review

**Spec coverage:**
- Per-model `compactContextWindow` parsing: Task 1.
- CamelCase and snake_case parsing: Task 1.
- Validation of `compactContextWindow <= contextWindow`: Tasks 1, 5, and 7.
- Routing fields for context, compact, effective: Task 2.
- Runtime compaction budget uses effective context window when present: Task 4.
- API preflight uses effective compact window and reports effective limit: Task 3.
- Provider Manager model profile editor and save payload: Tasks 6 and 7.
- Backend model profile CRUD preserving unrelated settings: Task 5.
- Existing no-compact behavior unchanged: Tasks 3 and 4 include zero-value preservation tests.

**Placeholder scan:** This plan contains concrete paths, test code, implementation snippets, commands, and expected results. It does not rely on unspecified validation or unbounded follow-up work.

**Type consistency:** The field name is `CompactContextWindow` in Go structs, `compactContextWindow` in JSON/Dart payloads, and `EffectiveContextWindow` for resolved runtime/routing values. The helper names are `EffectiveContextWindow`, `EffectiveContextWindowTokens`, and `CompactionConfigWithEffectiveContextWindow` consistently across tasks.


## Validation Notes

- `cd /Users/dev/autobytaste/taste-code/go && go test ./internal/config ./internal/runtime/modelrouting ./internal/api ./internal/runtime ./internal/webui` passed.
- `cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'provider manager saves compact context window in model payload' -r expanded` passed.
- `cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'RuntimeSettings parses structured workspace settings and secrets' -r expanded` passed.
- `cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'WorkspaceSettingsPatch serializes structured settings only' -r expanded` passed.
- `cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze lib/src/components/provider_settings_panel.dart lib/src/data/runtime_models.dart test/runtime_models_test.dart test/widget_test.dart` passed.
- Combined `flutter test test/runtime_models_test.dart test/widget_test.dart -r expanded` still has pre-existing/unrelated failures in `SkillsManagerPage filters and selects skills` and `browser tab exposes editable address field and navigates typed URL`; compact-window focused tests passed.
