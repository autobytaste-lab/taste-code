// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// TestServerDevRuntimeAuthFlow verifies the behavior covered by server dev runtime auth flow.
func TestServerDevRuntimeAuthFlow(t *testing.T) {
	t.Setenv("TASTECODE_DEV_AUTH", "1")
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	clock := func() time.Time { return now }
	server := NewServer(ServerConfig{
		Repository: repo,
		Auth:       NewAuthService(repo, clock),
		Audit:      NewAuditService(repo, clock, 7*24*time.Hour),
		Projects:   NewProjectService(repo, clock),
		Workers:    NewWorkerManager(repo, clock),
		Sandbox:    NewDefaultSandboxAdapter(),
		Version:    "test-version",
	})

	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/dev/login", bytes.NewBufferString(`{"email":"dev@example.com","display_name":"Dev User"}`))
	loginRec := httptest.NewRecorder()
	server.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", loginRec.Code, loginRec.Body.String())
	}
	if cookie := loginRec.Result().Cookies()[0]; cookie.Name != "tastecode_session" || !strings.HasPrefix(cookie.Value, "tcsess_") {
		t.Fatalf("session cookie = %#v", cookie)
	}
	var login RuntimeSessionResult
	if err := json.Unmarshal(loginRec.Body.Bytes(), &login); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	if login.User.PrimaryEmail != "dev@example.com" || login.Identity.Provider != AuthProviderDev || !strings.HasPrefix(login.Token, "tcsess_") {
		t.Fatalf("unexpected login response: %#v", login)
	}

	meReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+login.Token)
	meRec := httptest.NewRecorder()
	server.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK || !strings.Contains(meRec.Body.String(), `"authenticated":true`) {
		t.Fatalf("me status = %d body=%s", meRec.Code, meRec.Body.String())
	}

	projectReq := httptest.NewRequest(http.MethodPost, "/api/gateway/projects", bytes.NewBufferString(`{"workspace_path":"`+t.TempDir()+`","display_name":"Demo"}`))
	projectReq.Header.Set("Authorization", "Bearer "+login.Token)
	projectRec := httptest.NewRecorder()
	server.ServeHTTP(projectRec, projectReq)
	if projectRec.Code != http.StatusCreated {
		t.Fatalf("project status = %d body=%s", projectRec.Code, projectRec.Body.String())
	}

	logoutReq := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	logoutReq.Header.Set("Authorization", "Bearer "+login.Token)
	logoutRec := httptest.NewRecorder()
	server.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("logout status = %d body=%s", logoutRec.Code, logoutRec.Body.String())
	}

	projectReq = httptest.NewRequest(http.MethodPost, "/api/gateway/projects", bytes.NewBufferString(`{"workspace_path":"`+t.TempDir()+`","display_name":"Demo"}`))
	projectReq.Header.Set("Authorization", "Bearer "+login.Token)
	projectRec = httptest.NewRecorder()
	server.ServeHTTP(projectRec, projectReq)
	if projectRec.Code != http.StatusUnauthorized {
		t.Fatalf("project after logout status = %d body=%s", projectRec.Code, projectRec.Body.String())
	}
}

// TestServerTailscaleRuntimeAuthFlow verifies the behavior covered by server tailscale runtime
// auth flow.
func TestServerTailscaleRuntimeAuthFlow(t *testing.T) {
	_ = os.Unsetenv("TASTECODE_DEV_AUTH")
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	clock := func() time.Time { return now }
	server := NewServer(ServerConfig{Repository: repo, Auth: NewAuthService(repo, clock), Audit: NewAuditService(repo, clock, 7*24*time.Hour), Projects: NewProjectService(repo, clock), Workers: NewWorkerManager(repo, clock), Sandbox: NewDefaultSandboxAdapter()})

	req := httptest.NewRequest(http.MethodPost, "/api/auth/tailscale/login", nil)
	req.Header.Set("Tailscale-User-Login", "alice@example.com")
	req.Header.Set("Tailscale-User-Name", "Alice")
	req.Header.Set("Tailscale-Node-ID", "node-123")
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("tailscale login status = %d body=%s", rec.Code, rec.Body.String())
	}
	var login RuntimeSessionResult
	if err := json.Unmarshal(rec.Body.Bytes(), &login); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	if login.Identity.Provider != AuthProviderTailscale || login.Identity.ProviderSubject != "node-123" || login.Identity.TailnetUser != "alice@example.com" {
		t.Fatalf("unexpected tailscale identity: %#v", login.Identity)
	}
}

type fakeGoogleVerifier struct {
	input ExternalIdentityInput
	err   error
}

func (f fakeGoogleVerifier) VerifyGoogleToken(_ context.Context, _, _ string) (ExternalIdentityInput, error) {
	return f.input, f.err
}

// TestServerGoogleRuntimeAuthFlow verifies Google OAuth token exchange creates a runtime session.
func TestServerGoogleRuntimeAuthFlow(t *testing.T) {
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	clock := func() time.Time { return now }
	server := NewServer(ServerConfig{
		Repository: repo,
		Auth:       NewAuthService(repo, clock),
		Audit:      NewAuditService(repo, clock, 7*24*time.Hour),
		Projects:   NewProjectService(repo, clock),
		Workers:    NewWorkerManager(repo, clock),
		Sandbox:    NewDefaultSandboxAdapter(),
		GoogleTokenVerifier: fakeGoogleVerifier{input: ExternalIdentityInput{
			ProviderSubject: "google-subject-123",
			Email:           "alice@example.com",
			EmailVerified:   true,
			DisplayName:     "Alice Example",
			AvatarURL:       "https://example.com/avatar.png",
		}},
	})

	providersReq := httptest.NewRequest(http.MethodGet, "/api/auth/providers", nil)
	providersRec := httptest.NewRecorder()
	server.ServeHTTP(providersRec, providersReq)
	if providersRec.Code != http.StatusOK || !strings.Contains(providersRec.Body.String(), `"id":"google-sign-in"`) || !strings.Contains(providersRec.Body.String(), `"enabled":true`) {
		t.Fatalf("providers status = %d body=%s", providersRec.Code, providersRec.Body.String())
	}

	req := httptest.NewRequest(http.MethodPost, "/api/auth/google/exchange", bytes.NewBufferString(`{"id_token":"id-token","access_token":"access-token"}`))
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("google exchange status = %d body=%s", rec.Code, rec.Body.String())
	}
	var login RuntimeSessionResult
	if err := json.Unmarshal(rec.Body.Bytes(), &login); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	if login.Identity.Provider != AuthProviderGoogle || login.Identity.ProviderSubject != "google-subject-123" || login.User.PrimaryEmail != "alice@example.com" || !strings.HasPrefix(login.Token, "tcsess_") {
		t.Fatalf("unexpected google login response: %#v", login)
	}
}

// TestServerGoogleExchangeDisabled verifies Google exchange is hidden unless configured.
func TestServerGoogleExchangeDisabled(t *testing.T) {
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	server := NewServer(ServerConfig{Repository: repo, Auth: NewAuthService(repo, func() time.Time { return now }), Audit: NewAuditService(repo, func() time.Time { return now }, 7*24*time.Hour), Projects: NewProjectService(repo, func() time.Time { return now }), Workers: NewWorkerManager(repo, func() time.Time { return now }), Sandbox: NewDefaultSandboxAdapter()})

	req := httptest.NewRequest(http.MethodPost, "/api/auth/google/exchange", bytes.NewBufferString(`{"id_token":"id-token"}`))
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled google exchange status = %d body=%s", rec.Code, rec.Body.String())
	}
}
