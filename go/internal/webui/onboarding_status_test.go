// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	mcpproviderpkg "github.com/autobytaste-lab/tastecode-go/internal/mcpprovider"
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

func TestOnboardingIntegrationStatusFromMCPResponse(t *testing.T) {
	status := onboardingMCPIntegrationStatus(mcpproviderpkg.Response{
		Providers: []mcpproviderpkg.Provider{
			{ID: "ready", Active: true, Status: "ready"},
			{ID: "needs-auth", Active: true, Status: "needs_auth"},
			{ID: "failed", Active: true, Status: "error", LastError: "health failed"},
			{ID: "disabled", Active: false, Status: "disabled"},
		},
		Failures: []mcpproviderpkg.Failure{{PluginRoot: "/bad/provider", Error: "compile failed"}},
	})

	if status.Total != 5 || status.ReadyCount != 1 || status.NeedsAction != 1 || status.Failed != 2 || status.Disabled != 1 {
		t.Fatalf("mcp integration status = %+v", status)
	}
	if !status.Ready || status.Status != "ready_with_warnings" {
		t.Fatalf("mcp readiness = %+v, want ready_with_warnings", status)
	}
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
