# TasteCode Public Release Spine Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the first public-release onboarding spine so the macOS Flutter app can read one runtime readiness contract and guide users through runtime, provider/model, plugin/MCP, workspace, and first-chat readiness.

**Architecture:** Add a read-only `/api/onboarding/status` contract in `go/internal/webui` that aggregates existing session, provider, plugin, MCP, workspace, and diagnostics state without taking over existing write APIs. Add Flutter DTOs and an HTTP client method for that contract, then wire a small onboarding summary surface into the existing home startup flow while leaving provider/plugin/MCP writes on existing endpoints.

**Tech Stack:** Go HTTP handlers/tests under `go/internal/webui`; existing config/plugin/MCP/provider packages; Flutter/Dart models and HTTP client under `clients/flutter/tastecode_ui`; Flutter widget/model tests.

---

## Scope Check

This plan implements one vertical, testable release-spine slice:

1. backend onboarding status contract,
2. Flutter model/client support,
3. lightweight home UI integration and smoke checklist.

It intentionally does not implement native packaging, a full redesigned onboarding wizard, new credential write APIs, or a plugin marketplace. Those remain later slices per the design spec.

## File Structure

- Create: `go/internal/webui/onboarding_types.go`
  - Owns typed JSON response structs, readiness enums, diagnostic categories, and helpers for normalized status values.
- Create: `go/internal/webui/onboarding_status.go`
  - Owns the aggregation logic that reads existing `Config`, settings, provider response, plugin response, MCP response, and workspace state.
- Create: `go/internal/webui/onboarding_handlers.go`
  - Owns `GET /api/onboarding/status` method handling.
- Modify: `go/internal/webui/routes.go`
  - Registers onboarding routes.
- Create: `go/internal/webui/onboarding_status_test.go`
  - Tests no-provider, configured-provider, plugin/MCP, workspace, diagnostic, and HTTP method behavior.
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_onboarding.dart`
  - Owns Flutter DTOs and parsing helpers for onboarding status.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Adds a `part` for onboarding models.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`
  - Adds `fetchOnboardingStatus()` to the brain/config client interface.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart`
  - Implements `TasteCodeApi.fetchOnboardingStatus()` for HTTP.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_runtime.dart`
  - Fetches onboarding status after session load and stores it in home state.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
  - Adds `_onboardingStatus`, `_onboardingStatusLoading`, and `_onboardingStatusError` fields to `_TasteCodeHomeState`.
- Create: `clients/flutter/tastecode_ui/lib/src/components/onboarding_status_card.dart`
  - Displays a compact readiness card with recommended next step and diagnostics.
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart` or `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_shell.dart`
  - Places the readiness card near the existing welcome/empty-chat area, not as a blocking wizard.
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Adds onboarding DTO parsing tests.
- Modify: `clients/flutter/tastecode_ui/test/runtime_api_client_test.dart`
  - Adds HTTP client test for `GET /api/onboarding/status`.
- Create: `clients/flutter/tastecode_ui/test/onboarding_status_card_test.dart`
  - Adds widget tests for ready and action-needed states.
- Create: `docs/release/public-release-spine-smoke-test.md`
  - Documents the manual credential-gated release smoke path.

## Task 1: Backend onboarding status types and route shell

**Files:**
- Create: `go/internal/webui/onboarding_types.go`
- Create: `go/internal/webui/onboarding_handlers.go`
- Modify: `go/internal/webui/routes.go`
- Create: `go/internal/webui/onboarding_status_test.go`

- [ ] **Step 1: Write the failing route/method test**

Add this file:

```go
package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOnboardingStatusEndpointRequiresGET(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit})
	req := httptest.NewRequest(http.MethodPost, "/api/onboarding/status", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d body=%s, want 405", rec.Code, rec.Body.String())
	}
	if allow := rec.Header().Get("Allow"); allow != http.MethodGet {
		t.Fatalf("Allow = %q, want GET", allow)
	}
}

func TestOnboardingStatusEndpointReturnsRuntimeSection(t *testing.T) {
	handler := NewHandler(Config{
		Submit:          noopSubmit,
		Provider:        "deepseek",
		Model:           "deepseek-chat",
		ProviderHealth:  "ok",
		SessionID:       "session-123",
		CWD:             "/tmp/project",
		AutosavePath:    "/tmp/project/.tastecode/sessions/session-123.jsonl",
		SessionBackend:  "jsonl",
		PermissionMode:  "workspace-write",
		ContextUsed:     12,
		ContextMax:      256,
		ReasoningEffort: "medium",
	})
	req := httptest.NewRequest(http.MethodGet, "/api/onboarding/status", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s, want 200", rec.Code, rec.Body.String())
	}
	var body onboardingStatusResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Runtime.Status != "connected" || !body.Runtime.Ready {
		t.Fatalf("runtime = %+v, want connected ready", body.Runtime)
	}
	if body.Runtime.SessionID != "session-123" || body.Runtime.CWD != "/tmp/project" {
		t.Fatalf("runtime metadata = %+v", body.Runtime)
	}
	if body.Provider.Provider != "deepseek" || body.Provider.Model != "deepseek-chat" {
		t.Fatalf("provider = %+v", body.Provider)
	}
}
```

- [ ] **Step 2: Run the failing backend test**

Run:

```bash
go test ./internal/webui -run 'TestOnboardingStatusEndpoint' -count=1
```

Expected: FAIL with `onboardingStatusResponse` undefined and/or `404 page not found` for `/api/onboarding/status`.

- [ ] **Step 3: Add onboarding response types**

Create `go/internal/webui/onboarding_types.go`:

```go
package webui

type onboardingStatusResponse struct {
	Runtime         onboardingRuntimeStatus       `json:"runtime"`
	Provider        onboardingProviderStatus      `json:"provider"`
	Plugins         onboardingIntegrationStatus   `json:"plugins"`
	MCP             onboardingIntegrationStatus   `json:"mcp"`
	Workspace       onboardingWorkspaceStatus     `json:"workspace"`
	Diagnostics     []onboardingDiagnostic        `json:"diagnostics,omitempty"`
	RecommendedStep onboardingRecommendedNextStep `json:"recommendedStep"`
	Ready           bool                          `json:"ready"`
}

type onboardingRuntimeStatus struct {
	Ready          bool   `json:"ready"`
	Status         string `json:"status"`
	Version        string `json:"version,omitempty"`
	SessionID      string `json:"sessionId,omitempty"`
	CWD            string `json:"cwd,omitempty"`
	PermissionMode string `json:"permissionMode,omitempty"`
	SessionBackend string `json:"sessionBackend,omitempty"`
	SessionURI     string `json:"sessionUri,omitempty"`
	AutosavePath   string `json:"autosavePath,omitempty"`
	ContextUsed    uint32 `json:"contextUsed"`
	ContextMax     uint32 `json:"contextMax"`
}

type onboardingProviderStatus struct {
	Ready          bool   `json:"ready"`
	Status         string `json:"status"`
	Provider       string `json:"provider,omitempty"`
	ProviderID     string `json:"providerId,omitempty"`
	ProviderLabel  string `json:"providerLabel,omitempty"`
	Model          string `json:"model,omitempty"`
	ModelProfileID string `json:"modelProfileId,omitempty"`
	BaseURL        string `json:"baseUrl,omitempty"`
	Auth           string `json:"auth,omitempty"`
	Health         string `json:"health,omitempty"`
	Error          string `json:"error,omitempty"`
}

type onboardingIntegrationStatus struct {
	Ready       bool   `json:"ready"`
	Status      string `json:"status"`
	Total       int    `json:"total"`
	ReadyCount  int    `json:"readyCount"`
	NeedsAction int    `json:"needsAction"`
	Failed      int    `json:"failed"`
	Disabled    int    `json:"disabled"`
}

type onboardingWorkspaceStatus struct {
	Ready          bool   `json:"ready"`
	Status         string `json:"status"`
	CWD            string `json:"cwd,omitempty"`
	SessionID      string `json:"sessionId,omitempty"`
	SessionBackend string `json:"sessionBackend,omitempty"`
	SessionURI     string `json:"sessionUri,omitempty"`
}

type onboardingDiagnostic struct {
	Category string `json:"category"`
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Summary  string `json:"summary"`
	Action   string `json:"action"`
	Details  string `json:"details,omitempty"`
}

type onboardingRecommendedNextStep struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Message string `json:"message"`
	Action  string `json:"action,omitempty"`
}
```

- [ ] **Step 4: Add handler shell**

Create `go/internal/webui/onboarding_handlers.go`:

```go
package webui

import "net/http"

// handleOnboardingStatus returns the public-release first-run readiness read model.
func (s *Server) handleOnboardingStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, s.onboardingStatus())
}
```

- [ ] **Step 5: Register the route**

Modify `go/internal/webui/routes.go` inside `registerRuntimeRoutes` and add the route near `/api/logs`:

```go
	mux.HandleFunc("/api/onboarding/status", s.handleOnboardingStatus)
```

- [ ] **Step 6: Add minimal aggregator implementation**

Create `go/internal/webui/onboarding_status.go`:

```go
package webui

import "strings"

func (s *Server) onboardingStatus() onboardingStatusResponse {
	provider := s.onboardingProviderStatus()
	workspace := s.onboardingWorkspaceStatus()
	runtime := onboardingRuntimeStatus{
		Ready:          true,
		Status:         "connected",
		SessionID:      strings.TrimSpace(s.cfg.SessionID),
		CWD:            strings.TrimSpace(s.cfg.CWD),
		PermissionMode: strings.TrimSpace(s.cfg.PermissionMode),
		SessionBackend: defaultSessionBackend(firstNonEmpty(s.cfg.SessionURI, s.cfg.AutosavePath)),
		SessionURI:     firstNonEmpty(s.cfg.SessionURI, s.cfg.AutosavePath),
		AutosavePath:   strings.TrimSpace(s.cfg.AutosavePath),
		ContextUsed:    s.cfg.ContextUsed,
		ContextMax:     s.cfg.ContextMax,
	}
	if strings.TrimSpace(s.cfg.SessionBackend) != "" {
		runtime.SessionBackend = strings.TrimSpace(s.cfg.SessionBackend)
	}
	diagnostics := []onboardingDiagnostic{}
	if !provider.Ready {
		diagnostics = append(diagnostics, onboardingDiagnostic{
			Category: "provider",
			Code:     provider.Status,
			Severity: "warning",
			Summary:  "Provider/model setup is not complete.",
			Action:   "Open Settings and configure an active provider and model.",
			Details:  provider.Error,
		})
	}
	if !workspace.Ready {
		diagnostics = append(diagnostics, onboardingDiagnostic{
			Category: "workspace",
			Code:     workspace.Status,
			Severity: "warning",
			Summary:  "Workspace/session setup is not complete.",
			Action:   "Select a workspace before starting the first chat.",
		})
	}
	plugins := onboardingIntegrationStatus{Status: "not_checked"}
	mcp := onboardingIntegrationStatus{Status: "not_checked"}
	ready := runtime.Ready && provider.Ready && workspace.Ready
	return onboardingStatusResponse{
		Runtime:         runtime,
		Provider:        provider,
		Plugins:         plugins,
		MCP:             mcp,
		Workspace:       workspace,
		Diagnostics:     diagnostics,
		RecommendedStep: recommendedStepForOnboarding(provider, plugins, mcp, workspace),
		Ready:           ready,
	}
}

func (s *Server) onboardingProviderStatus() onboardingProviderStatus {
	active := s.currentProviderResult(s.providersResponse().Providers)
	provider := firstNonEmpty(active.Provider, active.ID, s.cfg.Provider)
	model := firstNonEmpty(active.Model, s.cfg.Model)
	status := "configured"
	ready := strings.TrimSpace(provider) != "" && strings.TrimSpace(model) != ""
	if !ready {
		status = "missing_configuration"
	}
	if strings.TrimSpace(s.cfg.ProviderError) != "" {
		status = "provider_error"
		ready = false
	}
	return onboardingProviderStatus{
		Ready:          ready,
		Status:         status,
		Provider:       provider,
		ProviderID:     active.ID,
		ProviderLabel:  active.Label,
		Model:          model,
		ModelProfileID: active.ModelProfileID,
		BaseURL:        active.BaseURL,
		Auth:           active.Auth,
		Health:         firstNonEmpty(s.cfg.ProviderHealth, active.Health),
		Error:          strings.TrimSpace(s.cfg.ProviderError),
	}
}

func (s *Server) onboardingWorkspaceStatus() onboardingWorkspaceStatus {
	cwd := strings.TrimSpace(s.cfg.CWD)
	sessionID := strings.TrimSpace(s.cfg.SessionID)
	status := "ready"
	ready := cwd != "" && sessionID != ""
	if cwd == "" {
		status = "missing_workspace"
	} else if sessionID == "" {
		status = "missing_session"
	}
	sessionURI := firstNonEmpty(s.cfg.SessionURI, s.cfg.AutosavePath)
	backend := strings.TrimSpace(s.cfg.SessionBackend)
	if backend == "" {
		backend = defaultSessionBackend(sessionURI)
	}
	return onboardingWorkspaceStatus{
		Ready:          ready,
		Status:         status,
		CWD:            cwd,
		SessionID:      sessionID,
		SessionBackend: backend,
		SessionURI:     sessionURI,
	}
}

func recommendedStepForOnboarding(provider onboardingProviderStatus, plugins onboardingIntegrationStatus, mcp onboardingIntegrationStatus, workspace onboardingWorkspaceStatus) onboardingRecommendedNextStep {
	if !provider.Ready {
		return onboardingRecommendedNextStep{ID: "configure_provider", Title: "Configure provider", Message: "Choose a provider and model before starting your first chat.", Action: "open_settings"}
	}
	if !workspace.Ready {
		return onboardingRecommendedNextStep{ID: "select_workspace", Title: "Select workspace", Message: "Choose a workspace so TasteCode can save sessions and run tools safely.", Action: "open_workspace_picker"}
	}
	return onboardingRecommendedNextStep{ID: "start_chat", Title: "Start first chat", Message: "TasteCode is ready for your first workflow.", Action: "focus_composer"}
}
```

- [ ] **Step 7: Run backend route tests**

Run:

```bash
go test ./internal/webui -run 'TestOnboardingStatusEndpoint' -count=1
```

Expected: PASS.

- [ ] **Step 8: Commit backend route shell**

```bash
git add go/internal/webui/onboarding_types.go go/internal/webui/onboarding_handlers.go go/internal/webui/onboarding_status.go go/internal/webui/routes.go go/internal/webui/onboarding_status_test.go
git commit -m "feat: add onboarding status endpoint shell"
```

## Task 2: Backend provider and workspace diagnostics

**Files:**
- Modify: `go/internal/webui/onboarding_status.go`
- Modify: `go/internal/webui/onboarding_status_test.go`

- [ ] **Step 1: Add failing tests for missing provider, provider error, and missing workspace**

Append to `go/internal/webui/onboarding_status_test.go`:

```go
func TestOnboardingStatusReportsMissingProvider(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit, SessionID: "session-123", CWD: "/tmp/project"})
	req := httptest.NewRequest(http.MethodGet, "/api/onboarding/status", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body onboardingStatusResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Provider.Ready || body.Provider.Status != "missing_configuration" {
		t.Fatalf("provider = %+v, want missing_configuration not ready", body.Provider)
	}
	if body.Ready {
		t.Fatalf("overall ready = true, want false")
	}
	if body.RecommendedStep.ID != "configure_provider" {
		t.Fatalf("recommended step = %+v, want configure_provider", body.RecommendedStep)
	}
	assertOnboardingDiagnostic(t, body.Diagnostics, "provider", "missing_configuration")
}

func TestOnboardingStatusReportsProviderError(t *testing.T) {
	handler := NewHandler(Config{
		Submit:         noopSubmit,
		Provider:       "deepseek",
		Model:          "deepseek-chat",
		ProviderHealth: "error",
		ProviderError:  "401 unauthorized",
		SessionID:      "session-123",
		CWD:            "/tmp/project",
	})
	req := httptest.NewRequest(http.MethodGet, "/api/onboarding/status", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	var body onboardingStatusResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Provider.Ready || body.Provider.Status != "provider_error" || body.Provider.Error != "401 unauthorized" {
		t.Fatalf("provider = %+v, want provider_error", body.Provider)
	}
	assertOnboardingDiagnostic(t, body.Diagnostics, "provider", "provider_error")
}

func TestOnboardingStatusReportsMissingWorkspace(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit, Provider: "local", Model: "llama"})
	req := httptest.NewRequest(http.MethodGet, "/api/onboarding/status", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	var body onboardingStatusResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Workspace.Ready || body.Workspace.Status != "missing_workspace" {
		t.Fatalf("workspace = %+v, want missing_workspace", body.Workspace)
	}
	if body.RecommendedStep.ID != "select_workspace" {
		t.Fatalf("recommended step = %+v, want select_workspace", body.RecommendedStep)
	}
	assertOnboardingDiagnostic(t, body.Diagnostics, "workspace", "missing_workspace")
}

func assertOnboardingDiagnostic(t *testing.T, diagnostics []onboardingDiagnostic, category string, code string) {
	t.Helper()
	for _, diagnostic := range diagnostics {
		if diagnostic.Category == category && diagnostic.Code == code {
			if diagnostic.Summary == "" || diagnostic.Action == "" || diagnostic.Severity == "" {
				t.Fatalf("diagnostic lacks user-facing fields: %+v", diagnostic)
			}
			return
		}
	}
	t.Fatalf("diagnostic %s/%s missing from %+v", category, code, diagnostics)
}
```

- [ ] **Step 2: Run the diagnostic tests**

Run:

```bash
go test ./internal/webui -run 'TestOnboardingStatusReports|TestOnboardingStatusEndpoint' -count=1
```

Expected: PASS if Task 1 implementation already emits these diagnostics; otherwise FAIL showing the missing category/code.

- [ ] **Step 3: Tighten diagnostic classification if needed**

If the tests fail, update `go/internal/webui/onboarding_status.go` so provider/workspace diagnostics exactly use:

```go
Category: "provider", Code: provider.Status, Severity: "warning"
Category: "workspace", Code: workspace.Status, Severity: "warning"
```

and ensure `recommendedStepForOnboarding` checks provider before workspace.

- [ ] **Step 4: Run all onboarding backend tests**

Run:

```bash
go test ./internal/webui -run 'TestOnboardingStatus' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit diagnostics**

```bash
git add go/internal/webui/onboarding_status.go go/internal/webui/onboarding_status_test.go
git commit -m "feat: classify onboarding provider and workspace diagnostics"
```

## Task 3: Backend plugin and MCP readiness aggregation

**Files:**
- Modify: `go/internal/webui/onboarding_status.go`
- Modify: `go/internal/webui/onboarding_status_test.go`

- [ ] **Step 1: Add pure helper tests for integration summary classification**

Append to `go/internal/webui/onboarding_status_test.go`:

```go
func TestOnboardingIntegrationStatusFromPluginResponse(t *testing.T) {
	status := onboardingPluginIntegrationStatus(pluginsResponse{
		Plugins: []pluginDTO{
			{ID: "ready", Enabled: true, State: "ready"},
			{ID: "needs-credentials", Enabled: true, State: "needs_credentials"},
			{ID: "failed", Enabled: true, State: "error", LastError: "setup failed"},
			{ID: "disabled", Enabled: false, State: "disabled"},
		},
		Failures: []failureDTO{{PluginRoot: "/bad/plugin", Error: "manifest invalid"}},
	})

	if status.Total != 5 || status.ReadyCount != 1 || status.NeedsAction != 1 || status.Failed != 2 || status.Disabled != 1 {
		t.Fatalf("plugin integration status = %+v", status)
	}
	if !status.Ready || status.Status != "ready_with_warnings" {
		t.Fatalf("plugin readiness = %+v, want ready_with_warnings", status)
	}
}

func TestOnboardingIntegrationStatusFromEmptyPluginResponse(t *testing.T) {
	status := onboardingPluginIntegrationStatus(pluginsResponse{})
	if status.Ready || status.Status != "not_configured" || status.Total != 0 {
		t.Fatalf("empty plugin status = %+v, want not_configured", status)
	}
}
```

- [ ] **Step 2: Run the failing helper tests**

Run:

```bash
go test ./internal/webui -run 'TestOnboardingIntegrationStatus' -count=1
```

Expected: FAIL with `onboardingPluginIntegrationStatus` undefined.

- [ ] **Step 3: Implement plugin summary helper**

Add to `go/internal/webui/onboarding_status.go`:

```go
func onboardingPluginIntegrationStatus(response pluginsResponse) onboardingIntegrationStatus {
	status := onboardingIntegrationStatus{Total: len(response.Plugins) + len(response.Failures)}
	for _, plugin := range response.Plugins {
		state := strings.ToLower(strings.TrimSpace(plugin.State))
		if !plugin.Enabled || state == "disabled" {
			status.Disabled++
			continue
		}
		if strings.TrimSpace(plugin.LastError) != "" || state == "error" || state == "failed" {
			status.Failed++
			continue
		}
		if state == "needs_credentials" || state == "needs-credentials" || state == "needs_setup" || state == "setup_required" {
			status.NeedsAction++
			continue
		}
		if state == "ready" || state == "running" || state == "loaded" || state == "" {
			status.ReadyCount++
			continue
		}
		status.NeedsAction++
	}
	status.Failed += len(response.Failures)
	status.Ready = status.ReadyCount > 0
	switch {
	case status.Total == 0:
		status.Status = "not_configured"
	case status.Ready && (status.Failed > 0 || status.NeedsAction > 0 || status.Disabled > 0):
		status.Status = "ready_with_warnings"
	case status.Ready:
		status.Status = "ready"
	case status.Failed > 0:
		status.Status = "failed"
	case status.NeedsAction > 0:
		status.Status = "needs_action"
	case status.Disabled > 0:
		status.Status = "disabled"
	default:
		status.Status = "not_configured"
	}
	return status
}
```

- [ ] **Step 4: Add MCP summary helper tests after checking provider type fields**

Run this inspection command before editing so the worker sees the real provider fields:

```bash
grep -R "type Provider struct" -n /Users/dev/autobytaste/taste-code/go/internal/mcpprovider
```

Then append a test using the actual `mcpprovider.Provider` fields. If the provider has `Enabled`, `Status`, `Health`, or `NeedsAuth` fields, classify them with the same counters. If those names differ, write the test around the existing fields and keep the JSON response unchanged.

- [ ] **Step 5: Wire plugin/MCP summaries into `onboardingStatus()`**

Replace the temporary `not_checked` plugin/MCP assignments in `go/internal/webui/onboarding_status.go` with:

```go
	plugins := onboardingPluginIntegrationStatus(s.pluginsResponse())
	mcp := onboardingMCPIntegrationStatus(s.mcpProvidersResponse())
```

Implement `onboardingMCPIntegrationStatus` beside the plugin helper. Use `mcpproviderpkg.Response` as the input type and classify conservatively:

```go
func onboardingMCPIntegrationStatus(response mcpproviderpkg.Response) onboardingIntegrationStatus {
	status := onboardingIntegrationStatus{Total: len(response.Providers)}
	for _, provider := range response.Providers {
		state := strings.ToLower(strings.TrimSpace(firstNonEmpty(provider.Status, provider.State, provider.Health)))
		if !provider.Enabled || state == "disabled" {
			status.Disabled++
			continue
		}
		if strings.TrimSpace(provider.LastError) != "" || state == "error" || state == "failed" || state == "unhealthy" {
			status.Failed++
			continue
		}
		if provider.NeedsAuth || provider.NeedsConfiguration || state == "needs_auth" || state == "needs_configuration" || state == "needs_action" {
			status.NeedsAction++
			continue
		}
		if state == "ready" || state == "running" || state == "healthy" || state == "" {
			status.ReadyCount++
			continue
		}
		status.NeedsAction++
	}
	status.Ready = status.ReadyCount > 0
	switch {
	case status.Total == 0:
		status.Status = "not_configured"
	case status.Ready && (status.Failed > 0 || status.NeedsAction > 0 || status.Disabled > 0):
		status.Status = "ready_with_warnings"
	case status.Ready:
		status.Status = "ready"
	case status.Failed > 0:
		status.Status = "failed"
	case status.NeedsAction > 0:
		status.Status = "needs_action"
	case status.Disabled > 0:
		status.Status = "disabled"
	default:
		status.Status = "not_configured"
	}
	return status
}
```

If the exact MCP provider field names differ, adapt only this helper and its test to the actual struct fields; keep output JSON fields unchanged.

- [ ] **Step 6: Add diagnostics for plugin/MCP failed or needs-action states**

In `onboardingStatus()`, append diagnostics:

```go
	if plugins.Failed > 0 {
		diagnostics = append(diagnostics, onboardingDiagnostic{Category: "plugin", Code: "failed", Severity: "warning", Summary: "One or more plugins failed to load or set up.", Action: "Open Plugins and review setup details."})
	} else if plugins.NeedsAction > 0 {
		diagnostics = append(diagnostics, onboardingDiagnostic{Category: "plugin", Code: "needs_action", Severity: "info", Summary: "One or more plugins need setup.", Action: "Open Plugins and complete required configuration."})
	}
	if mcp.Failed > 0 {
		diagnostics = append(diagnostics, onboardingDiagnostic{Category: "mcp", Code: "failed", Severity: "warning", Summary: "One or more MCP providers failed health checks.", Action: "Open MCP provider settings and review setup details."})
	} else if mcp.NeedsAction > 0 {
		diagnostics = append(diagnostics, onboardingDiagnostic{Category: "mcp", Code: "needs_action", Severity: "info", Summary: "One or more MCP providers need setup.", Action: "Open MCP provider settings and complete required configuration."})
	}
```

- [ ] **Step 7: Update recommended step to require one plugin or MCP path after provider/workspace**

Modify `recommendedStepForOnboarding` so that after provider/workspace are ready:

```go
	if !plugins.Ready && !mcp.Ready {
		return onboardingRecommendedNextStep{ID: "configure_integration", Title: "Enable an integration", Message: "Enable a bundled plugin or MCP provider to complete the release smoke path.", Action: "open_plugins"}
	}
```

Update overall readiness:

```go
	ready := runtime.Ready && provider.Ready && workspace.Ready && (plugins.Ready || mcp.Ready)
```

- [ ] **Step 8: Run backend onboarding tests**

Run:

```bash
go test ./internal/webui -run 'TestOnboarding' -count=1
```

Expected: PASS.

- [ ] **Step 9: Run focused package tests**

Run:

```bash
go test ./internal/webui -count=1
```

Expected: PASS.

- [ ] **Step 10: Commit integration aggregation**

```bash
git add go/internal/webui/onboarding_status.go go/internal/webui/onboarding_status_test.go
git commit -m "feat: aggregate onboarding plugin and mcp readiness"
```

## Task 4: Flutter onboarding DTOs

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_onboarding.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add failing DTO parsing tests**

Append to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
group('onboarding status models', () {
  test('parses ready onboarding status response', () {
    final status = RuntimeOnboardingStatus.fromJson({
      'ready': true,
      'runtime': {
        'ready': true,
        'status': 'connected',
        'sessionId': 'session-123',
        'cwd': '/tmp/project',
        'permissionMode': 'workspace-write',
        'sessionBackend': 'jsonl',
        'contextUsed': 12,
        'contextMax': 256,
      },
      'provider': {
        'ready': true,
        'status': 'configured',
        'provider': 'deepseek',
        'providerId': 'deepseek',
        'providerLabel': 'DeepSeek',
        'model': 'deepseek-chat',
        'baseUrl': 'https://api.deepseek.com/v1',
        'auth': 'api_key',
        'health': 'ok',
      },
      'plugins': {
        'ready': true,
        'status': 'ready',
        'total': 1,
        'readyCount': 1,
        'needsAction': 0,
        'failed': 0,
        'disabled': 0,
      },
      'mcp': {
        'ready': false,
        'status': 'not_configured',
        'total': 0,
        'readyCount': 0,
        'needsAction': 0,
        'failed': 0,
        'disabled': 0,
      },
      'workspace': {
        'ready': true,
        'status': 'ready',
        'cwd': '/tmp/project',
        'sessionId': 'session-123',
        'sessionBackend': 'jsonl',
        'sessionUri': '/tmp/project/.tastecode/sessions/session-123.jsonl',
      },
      'diagnostics': [],
      'recommendedStep': {
        'id': 'start_chat',
        'title': 'Start first chat',
        'message': 'TasteCode is ready for your first workflow.',
        'action': 'focus_composer',
      },
    });

    expect(status.ready, isTrue);
    expect(status.runtime.status, 'connected');
    expect(status.provider.provider, 'deepseek');
    expect(status.provider.model, 'deepseek-chat');
    expect(status.plugins.readyCount, 1);
    expect(status.workspace.cwd, '/tmp/project');
    expect(status.recommendedStep.id, 'start_chat');
  });

  test('parses diagnostics and defaults missing sections safely', () {
    final status = RuntimeOnboardingStatus.fromJson({
      'diagnostics': [
        {
          'category': 'provider',
          'code': 'missing_configuration',
          'severity': 'warning',
          'summary': 'Provider/model setup is not complete.',
          'action': 'Open Settings.',
          'details': 'No provider selected',
        }
      ],
      'recommendedStep': {
        'id': 'configure_provider',
        'title': 'Configure provider',
        'message': 'Choose a provider and model.',
        'action': 'open_settings',
      },
    });

    expect(status.ready, isFalse);
    expect(status.runtime.status, 'unknown');
    expect(status.provider.status, 'missing_configuration');
    expect(status.diagnostics.single.category, 'provider');
    expect(status.diagnostics.single.code, 'missing_configuration');
    expect(status.recommendedStep.action, 'open_settings');
  });
});
```

- [ ] **Step 2: Run failing Flutter model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'onboarding status models'
```

Expected: FAIL with `RuntimeOnboardingStatus` undefined.

- [ ] **Step 3: Add the onboarding models part**

Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` and add:

```dart
part 'runtime_models_onboarding.dart';
```

near the other `part` declarations.

- [ ] **Step 4: Implement DTOs**

Create `clients/flutter/tastecode_ui/lib/src/data/runtime_models_onboarding.dart`:

```dart
part of 'runtime_models.dart';

class RuntimeOnboardingStatus {
  const RuntimeOnboardingStatus({
    required this.ready,
    required this.runtime,
    required this.provider,
    required this.plugins,
    required this.mcp,
    required this.workspace,
    required this.diagnostics,
    required this.recommendedStep,
  });

  factory RuntimeOnboardingStatus.fromJson(Map<String, dynamic> json) {
    return RuntimeOnboardingStatus(
      ready: _bool(json['ready']),
      runtime: RuntimeOnboardingRuntimeStatus.fromJson(
        _jsonMap(json['runtime']),
      ),
      provider: RuntimeOnboardingProviderStatus.fromJson(
        _jsonMap(json['provider']),
      ),
      plugins: RuntimeOnboardingIntegrationStatus.fromJson(
        _jsonMap(json['plugins']),
      ),
      mcp: RuntimeOnboardingIntegrationStatus.fromJson(
        _jsonMap(json['mcp']),
      ),
      workspace: RuntimeOnboardingWorkspaceStatus.fromJson(
        _jsonMap(json['workspace']),
      ),
      diagnostics: _list(json['diagnostics'])
          .map((item) => RuntimeOnboardingDiagnostic.fromJson(_jsonMap(item)))
          .toList(growable: false),
      recommendedStep: RuntimeOnboardingRecommendedStep.fromJson(
        _jsonMap(json['recommendedStep']),
      ),
    );
  }

  final bool ready;
  final RuntimeOnboardingRuntimeStatus runtime;
  final RuntimeOnboardingProviderStatus provider;
  final RuntimeOnboardingIntegrationStatus plugins;
  final RuntimeOnboardingIntegrationStatus mcp;
  final RuntimeOnboardingWorkspaceStatus workspace;
  final List<RuntimeOnboardingDiagnostic> diagnostics;
  final RuntimeOnboardingRecommendedStep recommendedStep;
}

class RuntimeOnboardingRuntimeStatus {
  const RuntimeOnboardingRuntimeStatus({
    required this.ready,
    required this.status,
    required this.version,
    required this.sessionId,
    required this.cwd,
    required this.permissionMode,
    required this.sessionBackend,
    required this.sessionUri,
    required this.autosavePath,
    required this.contextUsed,
    required this.contextMax,
  });

  factory RuntimeOnboardingRuntimeStatus.fromJson(Map<String, dynamic> json) {
    return RuntimeOnboardingRuntimeStatus(
      ready: _bool(json['ready']),
      status: firstNonEmpty([_string(json['status']), 'unknown']),
      version: _string(json['version']),
      sessionId: _string(json['sessionId']),
      cwd: _string(json['cwd']),
      permissionMode: _string(json['permissionMode']),
      sessionBackend: _string(json['sessionBackend']),
      sessionUri: _string(json['sessionUri']),
      autosavePath: _string(json['autosavePath']),
      contextUsed: _int(json['contextUsed']),
      contextMax: _int(json['contextMax']),
    );
  }

  final bool ready;
  final String status;
  final String version;
  final String sessionId;
  final String cwd;
  final String permissionMode;
  final String sessionBackend;
  final String sessionUri;
  final String autosavePath;
  final int contextUsed;
  final int contextMax;
}

class RuntimeOnboardingProviderStatus {
  const RuntimeOnboardingProviderStatus({
    required this.ready,
    required this.status,
    required this.provider,
    required this.providerId,
    required this.providerLabel,
    required this.model,
    required this.modelProfileId,
    required this.baseUrl,
    required this.auth,
    required this.health,
    required this.error,
  });

  factory RuntimeOnboardingProviderStatus.fromJson(Map<String, dynamic> json) {
    return RuntimeOnboardingProviderStatus(
      ready: _bool(json['ready']),
      status: firstNonEmpty([_string(json['status']), 'missing_configuration']),
      provider: _string(json['provider']),
      providerId: _string(json['providerId']),
      providerLabel: _string(json['providerLabel']),
      model: _string(json['model']),
      modelProfileId: _string(json['modelProfileId']),
      baseUrl: _string(json['baseUrl']),
      auth: _string(json['auth']),
      health: _string(json['health']),
      error: _string(json['error']),
    );
  }

  final bool ready;
  final String status;
  final String provider;
  final String providerId;
  final String providerLabel;
  final String model;
  final String modelProfileId;
  final String baseUrl;
  final String auth;
  final String health;
  final String error;
}

class RuntimeOnboardingIntegrationStatus {
  const RuntimeOnboardingIntegrationStatus({
    required this.ready,
    required this.status,
    required this.total,
    required this.readyCount,
    required this.needsAction,
    required this.failed,
    required this.disabled,
  });

  factory RuntimeOnboardingIntegrationStatus.fromJson(Map<String, dynamic> json) {
    return RuntimeOnboardingIntegrationStatus(
      ready: _bool(json['ready']),
      status: firstNonEmpty([_string(json['status']), 'not_configured']),
      total: _int(json['total']),
      readyCount: _int(json['readyCount']),
      needsAction: _int(json['needsAction']),
      failed: _int(json['failed']),
      disabled: _int(json['disabled']),
    );
  }

  final bool ready;
  final String status;
  final int total;
  final int readyCount;
  final int needsAction;
  final int failed;
  final int disabled;
}

class RuntimeOnboardingWorkspaceStatus {
  const RuntimeOnboardingWorkspaceStatus({
    required this.ready,
    required this.status,
    required this.cwd,
    required this.sessionId,
    required this.sessionBackend,
    required this.sessionUri,
  });

  factory RuntimeOnboardingWorkspaceStatus.fromJson(Map<String, dynamic> json) {
    return RuntimeOnboardingWorkspaceStatus(
      ready: _bool(json['ready']),
      status: firstNonEmpty([_string(json['status']), 'missing_workspace']),
      cwd: _string(json['cwd']),
      sessionId: _string(json['sessionId']),
      sessionBackend: _string(json['sessionBackend']),
      sessionUri: _string(json['sessionUri']),
    );
  }

  final bool ready;
  final String status;
  final String cwd;
  final String sessionId;
  final String sessionBackend;
  final String sessionUri;
}

class RuntimeOnboardingDiagnostic {
  const RuntimeOnboardingDiagnostic({
    required this.category,
    required this.code,
    required this.severity,
    required this.summary,
    required this.action,
    required this.details,
  });

  factory RuntimeOnboardingDiagnostic.fromJson(Map<String, dynamic> json) {
    return RuntimeOnboardingDiagnostic(
      category: _string(json['category']),
      code: _string(json['code']),
      severity: _string(json['severity']),
      summary: _string(json['summary']),
      action: _string(json['action']),
      details: _string(json['details']),
    );
  }

  final String category;
  final String code;
  final String severity;
  final String summary;
  final String action;
  final String details;
}

class RuntimeOnboardingRecommendedStep {
  const RuntimeOnboardingRecommendedStep({
    required this.id,
    required this.title,
    required this.message,
    required this.action,
  });

  factory RuntimeOnboardingRecommendedStep.fromJson(Map<String, dynamic> json) {
    return RuntimeOnboardingRecommendedStep(
      id: firstNonEmpty([_string(json['id']), 'configure_provider']),
      title: _string(json['title']),
      message: _string(json['message']),
      action: _string(json['action']),
    );
  }

  final String id;
  final String title;
  final String message;
  final String action;
}
```

- [ ] **Step 5: Run model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'onboarding status models'
```

Expected: PASS.

- [ ] **Step 6: Commit Flutter DTOs**

```bash
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/lib/src/data/runtime_models_onboarding.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: add Flutter onboarding status models"
```

## Task 5: Flutter API client support

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_api_client_test.dart`

- [ ] **Step 1: Add failing HTTP client test**

Append to `clients/flutter/tastecode_ui/test/runtime_api_client_test.dart`:

```dart
group('onboarding status API', () {
  test('fetchOnboardingStatus reads /api/onboarding/status', () async {
    final client = _SingleResponseClient((request) async {
      expect(request.method, 'GET');
      expect(request.url.path, '/api/onboarding/status');
      return Response(
        jsonEncode({
          'ready': false,
          'runtime': {'ready': true, 'status': 'connected'},
          'provider': {'ready': false, 'status': 'missing_configuration'},
          'plugins': {'ready': false, 'status': 'not_configured'},
          'mcp': {'ready': false, 'status': 'not_configured'},
          'workspace': {'ready': true, 'status': 'ready'},
          'recommendedStep': {
            'id': 'configure_provider',
            'title': 'Configure provider',
            'message': 'Choose a provider and model.',
            'action': 'open_settings',
          },
        }),
        200,
        headers: {'content-type': 'application/json'},
      );
    });
    final api = TasteCodeApi(baseUrl: 'http://127.0.0.1:8765', client: client);

    final status = await api.fetchOnboardingStatus();

    expect(status.ready, isFalse);
    expect(status.provider.status, 'missing_configuration');
    expect(status.recommendedStep.id, 'configure_provider');

    api.dispose();
  });
});
```

If `Response` or `_SingleResponseClient` is not available in this file, add imports/helpers at the bottom:

```dart
import 'dart:convert';
import 'package:http/http.dart';

class _SingleResponseClient extends BaseClient {
  _SingleResponseClient(this.handler);
  final Future<Response> Function(BaseRequest request) handler;

  @override
  Future<StreamedResponse> send(BaseRequest request) async {
    final response = await handler(request);
    return StreamedResponse(
      Stream<List<int>>.value(response.bodyBytes),
      response.statusCode,
      headers: response.headers,
      request: request,
    );
  }
}
```

Do not duplicate helper names if the file already defines them; reuse the existing helper.

- [ ] **Step 2: Run failing API client test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_api_client_test.dart --plain-name 'fetchOnboardingStatus reads /api/onboarding/status'
```

Expected: FAIL with `fetchOnboardingStatus` undefined.

- [ ] **Step 3: Add interface method**

Modify `RuntimeBrainConfigApiClient` in `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`:

```dart
  Future<RuntimeOnboardingStatus> fetchOnboardingStatus();
```

- [ ] **Step 4: Implement HTTP method**

Add to `TasteCodeApi` in `clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart` near other fetch methods:

```dart
  @override
  Future<RuntimeOnboardingStatus> fetchOnboardingStatus() async {
    final response = await _client
        .get(_uri('/api/onboarding/status'))
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeOnboardingStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }
```

- [ ] **Step 5: Add gRPC fallback implementation**

Because `TasteCodeGrpcApi` implements `RuntimeApiClient`, add this method in `TasteCodeGrpcApi`:

```dart
  @override
  Future<RuntimeOnboardingStatus> fetchOnboardingStatus() {
    throw UnsupportedError(
      'Onboarding status is currently available over the HTTP runtime API only.',
    );
  }
```

- [ ] **Step 6: Run API client tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_api_client_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit API client support**

```bash
git add clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart clients/flutter/tastecode_ui/test/runtime_api_client_test.dart
git commit -m "feat: fetch onboarding status from Flutter client"
```

## Task 6: Flutter readiness card widget

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/components/onboarding_status_card.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart` if needed for exports/parts
- Create: `clients/flutter/tastecode_ui/test/onboarding_status_card_test.dart`

- [ ] **Step 1: Add failing widget tests**

Create `clients/flutter/tastecode_ui/test/onboarding_status_card_test.dart`:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('OnboardingStatusCard shows ready state', (tester) async {
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: OnboardingStatusCard(
          status: _readyStatus(),
          onAction: (_) {},
        ),
      ),
    ));

    expect(find.text('Ready for your first workflow'), findsOneWidget);
    expect(find.text('Start first chat'), findsOneWidget);
    expect(find.textContaining('DeepSeek'), findsOneWidget);
  });

  testWidgets('OnboardingStatusCard shows diagnostics and action', (tester) async {
    var action = '';
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: OnboardingStatusCard(
          status: _needsProviderStatus(),
          onAction: (value) => action = value,
        ),
      ),
    ));

    expect(find.text('Configure provider'), findsOneWidget);
    expect(find.text('Provider/model setup is not complete.'), findsOneWidget);
    await tester.tap(find.text('Open Settings'));
    expect(action, 'open_settings');
  });
}

RuntimeOnboardingStatus _readyStatus() {
  return RuntimeOnboardingStatus.fromJson({
    'ready': true,
    'runtime': {'ready': true, 'status': 'connected', 'sessionId': 'session-123'},
    'provider': {
      'ready': true,
      'status': 'configured',
      'providerLabel': 'DeepSeek',
      'model': 'deepseek-chat',
    },
    'plugins': {'ready': true, 'status': 'ready', 'total': 1, 'readyCount': 1},
    'mcp': {'ready': false, 'status': 'not_configured'},
    'workspace': {'ready': true, 'status': 'ready', 'cwd': '/tmp/project'},
    'recommendedStep': {
      'id': 'start_chat',
      'title': 'Start first chat',
      'message': 'TasteCode is ready for your first workflow.',
      'action': 'focus_composer',
    },
  });
}

RuntimeOnboardingStatus _needsProviderStatus() {
  return RuntimeOnboardingStatus.fromJson({
    'ready': false,
    'runtime': {'ready': true, 'status': 'connected'},
    'provider': {'ready': false, 'status': 'missing_configuration'},
    'plugins': {'ready': false, 'status': 'not_configured'},
    'mcp': {'ready': false, 'status': 'not_configured'},
    'workspace': {'ready': true, 'status': 'ready'},
    'diagnostics': [
      {
        'category': 'provider',
        'code': 'missing_configuration',
        'severity': 'warning',
        'summary': 'Provider/model setup is not complete.',
        'action': 'Open Settings and configure an active provider and model.',
      }
    ],
    'recommendedStep': {
      'id': 'configure_provider',
      'title': 'Configure provider',
      'message': 'Choose a provider and model before starting your first chat.',
      'action': 'open_settings',
    },
  });
}
```

- [ ] **Step 2: Run failing widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/onboarding_status_card_test.dart
```

Expected: FAIL with `OnboardingStatusCard` undefined.

- [ ] **Step 3: Implement widget**

Create `clients/flutter/tastecode_ui/lib/src/components/onboarding_status_card.dart`:

```dart
import 'package:flutter/material.dart';

import '../data/runtime_models.dart';

class OnboardingStatusCard extends StatelessWidget {
  const OnboardingStatusCard({
    super.key,
    required this.status,
    required this.onAction,
  });

  final RuntimeOnboardingStatus status;
  final ValueChanged<String> onAction;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final providerLabel = firstNonEmpty([
      status.provider.providerLabel,
      status.provider.provider,
      status.provider.providerId,
      'No provider configured',
    ]);
    final providerText = status.provider.model.trim().isEmpty
        ? providerLabel
        : '$providerLabel · ${status.provider.model}';
    final title = status.ready
        ? 'Ready for your first workflow'
        : status.recommendedStep.title;
    final action = status.recommendedStep.action.trim();

    return Card(
      elevation: 0,
      margin: const EdgeInsets.all(12),
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            Row(
              children: [
                Icon(
                  status.ready ? Icons.check_circle_outline : Icons.info_outline,
                  color: status.ready ? Colors.green : theme.colorScheme.primary,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    title,
                    style: theme.textTheme.titleMedium,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(status.recommendedStep.message),
            const SizedBox(height: 12),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                Chip(label: Text('Runtime: ${status.runtime.status}')),
                Chip(label: Text('Provider: $providerText')),
                Chip(label: Text('Plugins: ${status.plugins.status}')),
                Chip(label: Text('MCP: ${status.mcp.status}')),
                Chip(label: Text('Workspace: ${status.workspace.status}')),
              ],
            ),
            if (status.diagnostics.isNotEmpty) ...[
              const SizedBox(height: 12),
              ...status.diagnostics.take(3).map((diagnostic) => Padding(
                    padding: const EdgeInsets.only(bottom: 6),
                    child: Text(
                      diagnostic.summary,
                      style: theme.textTheme.bodySmall,
                    ),
                  )),
            ],
            if (action.isNotEmpty) ...[
              const SizedBox(height: 12),
              OutlinedButton(
                onPressed: () => onAction(action),
                child: Text(_labelForAction(action)),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

String _labelForAction(String action) {
  switch (action) {
    case 'open_settings':
      return 'Open Settings';
    case 'open_workspace_picker':
      return 'Choose Workspace';
    case 'open_plugins':
      return 'Open Plugins';
    case 'focus_composer':
      return 'Start first chat';
    default:
      return 'Continue';
  }
}
```

- [ ] **Step 4: Export widget through `main.dart` path**

If `package:tastecode_ui/main.dart` does not export `src/components/onboarding_status_card.dart`, add the same export/import pattern used for other components. First inspect `clients/flutter/tastecode_ui/lib/main.dart` and `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`, then add:

```dart
export 'src/components/onboarding_status_card.dart';
```

or an import in `src/tastecode_ui.dart` if the project centralizes component visibility there.

- [ ] **Step 5: Run widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/onboarding_status_card_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit widget**

```bash
git add clients/flutter/tastecode_ui/lib/src/components/onboarding_status_card.dart clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart clients/flutter/tastecode_ui/test/onboarding_status_card_test.dart
git commit -m "feat: add onboarding readiness card"
```

If `main.dart` or `src/tastecode_ui.dart` did not change, omit it from `git add`.

## Task 7: Flutter home integration

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_runtime.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart` or `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_shell.dart`
- Modify/Create tests according to existing home widget test location if present

- [ ] **Step 1: Locate the current empty/welcome content insertion point**

Run:

```bash
grep -R "Welcome\|ComposerWelcome\|_messages.isEmpty\|empty" -n /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components | head -60
```

Expected: output points to the home content area where non-blocking cards can be added.

- [ ] **Step 2: Add state fields**

In `_TasteCodeHomeState` in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`, add fields near other runtime/session state:

```dart
RuntimeOnboardingStatus? _onboardingStatus;
bool _onboardingLoading = false;
String _onboardingError = '';
```

- [ ] **Step 3: Add loader method**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_runtime.dart`, add this extension method:

```dart
  Future<void> _loadOnboardingStatus() async {
    _setHomeState(() {
      _onboardingLoading = true;
      _onboardingError = '';
    });
    try {
      final status = await _api.fetchOnboardingStatus();
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _onboardingStatus = status;
        _onboardingLoading = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _onboardingLoading = false;
        _onboardingError = 'Failed to load onboarding status: $error';
      });
    }
  }
```

Then in `_loadSession()`, after `_loadProviders()` scheduling, add:

```dart
      unawaited(_loadOnboardingStatus());
```

- [ ] **Step 4: Add action handler**

In the same extension, add:

```dart
  void _handleOnboardingAction(String action) {
    switch (action) {
      case 'open_settings':
        _openSettingsPanel();
        break;
      case 'open_plugins':
        _selectRightPanelTab(RightPanelTab.plugins);
        break;
      case 'open_workspace_picker':
        unawaited(_chooseWorkspace());
        break;
      case 'focus_composer':
        _inputFocusNode.requestFocus();
        break;
      default:
        _inputFocusNode.requestFocus();
        break;
    }
  }
```

Before committing, verify actual method/enum names with grep. If `_openSettingsPanel`, `_selectRightPanelTab`, `RightPanelTab.plugins`, `_chooseWorkspace`, or `_inputFocusNode` differ, use the existing project names and keep behavior equivalent: settings action opens settings, plugins action opens plugin/MCP area, workspace action opens workspace picker, composer action focuses input.

- [ ] **Step 5: Render readiness card non-blockingly**

At the empty/welcome content insertion point found in Step 1, add:

```dart
if (_onboardingStatus != null)
  OnboardingStatusCard(
    status: _onboardingStatus!,
    onAction: _handleOnboardingAction,
  )
else if (_onboardingLoading)
  const Padding(
    padding: EdgeInsets.all(16),
    child: LinearProgressIndicator(),
  )
else if (_onboardingError.isNotEmpty)
  Padding(
    padding: const EdgeInsets.all(16),
    child: Text(_onboardingError),
  )
```

Keep the normal chat workspace visible; the card must not block chat if the user is already ready.

- [ ] **Step 6: Run analyzer on touched Flutter files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze lib/src/app/taste_code_home.dart lib/src/app/taste_code_home_runtime.dart lib/src/app/taste_code_home_content.dart lib/src/app/taste_code_home_shell.dart lib/src/components/onboarding_status_card.dart
```

Expected: PASS. If one of the listed content/shell files was not touched or does not exist, remove it from the command and rerun.

- [ ] **Step 7: Run related Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/runtime_api_client_test.dart test/onboarding_status_card_test.dart
```

Expected: PASS.

- [ ] **Step 8: Commit home integration**

```bash
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_runtime.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_shell.dart
git commit -m "feat: show onboarding readiness in desktop app"
```

Only add the content/shell file that actually changed.

## Task 8: Release smoke checklist and final verification

**Files:**
- Create: `docs/release/public-release-spine-smoke-test.md`

- [ ] **Step 1: Create the smoke checklist doc**

Create `docs/release/public-release-spine-smoke-test.md`:

```markdown
# Public Release Spine Smoke Test

Use this checklist for the first macOS public-release path. Do not paste API keys or secrets into this file, screenshots, logs, or commits.

## Clean-machine path

- [ ] Install the macOS app artifact.
- [ ] Install or verify the `tastecode` CLI/runtime artifact.
- [ ] Start the macOS app.
- [ ] Confirm the app starts or discovers `tastecode web`.
- [ ] Confirm `/api/onboarding/status` returns `runtime.status=connected`.
- [ ] Configure one provider/model through existing Settings UI.
- [ ] Confirm `/api/onboarding/status` returns `provider.ready=true`.
- [ ] Enable or configure one bundled plugin or MCP provider.
- [ ] Confirm `/api/onboarding/status` returns either `plugins.ready=true` or `mcp.ready=true`.
- [ ] Select or confirm a workspace.
- [ ] Start a chat from the normal composer.
- [ ] Verify the configured provider/model is used.
- [ ] Invoke or verify at least one plugin/MCP-backed capability.
- [ ] Confirm the session is saved and visible after app restart.

## Error recovery checks

- [ ] Missing provider shows `recommendedStep.id=configure_provider` and an actionable warning.
- [ ] Invalid provider credentials show `provider.status=provider_error` and copyable details.
- [ ] Missing workspace shows `recommendedStep.id=select_workspace`.
- [ ] Failed plugin setup shows a plugin diagnostic with an action pointing to plugin setup.
- [ ] Failed MCP provider setup shows an MCP diagnostic with an action pointing to MCP provider settings.

## Command checks

```bash
go test ./internal/webui -run 'TestOnboarding' -count=1
go test ./internal/webui -count=1
go build ./cmd/tastecode
cd clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/runtime_api_client_test.dart test/onboarding_status_card_test.dart
```
```

- [ ] **Step 2: Run backend verification**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestOnboarding' -count=1 && go test ./internal/webui -count=1 && go build ./cmd/tastecode
```

Expected: PASS and `go build` exits 0.

- [ ] **Step 3: Run Flutter verification**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/runtime_api_client_test.dart test/onboarding_status_card_test.dart
```

Expected: PASS.

- [ ] **Step 4: Confirm no secrets and no unrelated files are staged**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code diff --cached --name-only
```

Expected: only release-spine implementation files are staged. Pre-existing unrelated modified/untracked files, such as chat composer thinking-mode files, are not staged for this slice.

- [ ] **Step 5: Commit smoke checklist**

```bash
git add docs/release/public-release-spine-smoke-test.md
git commit -m "docs: add public release spine smoke test"
```

## Self-Review Notes

- Spec coverage: runtime status, provider/model readiness, plugin/MCP readiness, workspace/session readiness, diagnostics, recommended next step, Flutter DTO/client support, non-blocking desktop UI surface, and smoke verification are all mapped to tasks above.
- Writes remain on existing settings/plugin/MCP APIs; this plan only adds a read model and client fetch method.
- Deferred scope remains deferred: native packaging, mobile pairing, custom plugin manifests, marketplace publishing, portable profiles, broad runtime policy/telemetry, and deep package decomposition.
