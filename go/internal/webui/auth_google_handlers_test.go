// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gatewaypkg "github.com/autobytaste-lab/tastecode-go/internal/gateway"
)

// fakeGoogleVerifier is a stub gatewaypkg.GoogleTokenVerifier for tests. It
// mirrors gateway.fakeGoogleVerifier but lives in the webui package so it can be
// injected via Config.GoogleTokenVerifier.
type fakeGoogleVerifier struct {
	input gatewaypkg.ExternalIdentityInput
	err   error
}

func (f fakeGoogleVerifier) VerifyGoogleToken(_ context.Context, _, _ string) (gatewaypkg.ExternalIdentityInput, error) {
	return f.input, f.err
}

// newTestServerWithGoogleAuth builds a webui Server with a runtime auth service
// and an injected fake Google verifier, mirroring newTestServerWithClerkAuth.
func newTestServerWithGoogleAuth(t *testing.T) *Server {
	t.Helper()
	repo := gatewaypkg.NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	auth := gatewaypkg.NewAuthService(repo, func() time.Time { return now })
	return newServer(Config{
		Submit:              noopSubmit,
		GatewayRepository:   repo,
		GatewayAuth:         auth,
		GoogleTokenVerifier: fakeGoogleVerifier{input: gatewaypkg.ExternalIdentityInput{ProviderSubject: "google-subject-123", Email: "alice@example.com", EmailVerified: true, DisplayName: "Alice Example", AvatarURL: "https://example.com/avatar.png"}},
	})
}

// TestGoogleExchangeCreatesRuntimeSession verifies that the local runtime API's
// /api/auth/google/exchange endpoint verifies the posted token, creates a runtime
// auth session, and returns a tcsess_ token the desktop client stores.
func TestGoogleExchangeCreatesRuntimeSession(t *testing.T) {
	server := newTestServerWithGoogleAuth(t)
	handler := server.routes()

	// The Flutter desktop client (tastecode_ui) selects Google sign-in mode when
	// /api/auth/providers advertises id "google-sign-in" with enabled=true.
	providersReq := httptest.NewRequest(http.MethodGet, "/api/auth/providers", nil)
	providersRec := httptest.NewRecorder()
	handler.ServeHTTP(providersRec, providersReq)
	if providersRec.Code != http.StatusOK {
		t.Fatalf("providers status = %d body=%s", providersRec.Code, providersRec.Body.String())
	}
	body := providersRec.Body.String()
	if !strings.Contains(body, `"id":"google-sign-in"`) || !strings.Contains(body, `"enabled":true`) {
		t.Fatalf("google-sign-in provider not advertised as enabled: %s", body)
	}
	if !strings.Contains(body, `"loginUrl":"/api/auth/google/exchange"`) {
		t.Fatalf("google provider missing loginUrl: %s", body)
	}

	// Exchange the Google tokens exactly as exchangeGoogleToken() posts them.
	exchangeReq := httptest.NewRequest(http.MethodPost, "/api/auth/google/exchange", bytes.NewBufferString(`{"id_token":"id-token","access_token":"access-token"}`))
	exchangeRec := httptest.NewRecorder()
	handler.ServeHTTP(exchangeRec, exchangeReq)
	if exchangeRec.Code != http.StatusOK {
		t.Fatalf("google exchange status = %d body=%s", exchangeRec.Code, exchangeRec.Body.String())
	}
	var login gatewaypkg.RuntimeSessionResult
	if err := json.Unmarshal(exchangeRec.Body.Bytes(), &login); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	if login.Identity.Provider != gatewaypkg.AuthProviderGoogle ||
		login.Identity.ProviderSubject != "google-subject-123" ||
		login.User.PrimaryEmail != "alice@example.com" ||
		!strings.HasPrefix(login.Token, "tcsess_") {
		t.Fatalf("unexpected google login response: %#v", login)
	}
	// A session cookie must be set so subsequent browser-style requests are authed.
	if c := exchangeRec.Result().Header.Get("Set-Cookie"); !strings.Contains(c, "tastecode_session="+login.Token) {
		t.Fatalf("expected tastecode_session cookie set to login token, got: %q", c)
	}

	// /api/auth/me with the issued bearer token must report authenticated=true.
	meReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+login.Token)
	meRec := httptest.NewRecorder()
	handler.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("auth/me status = %d body=%s", meRec.Code, meRec.Body.String())
	}
	if !strings.Contains(meRec.Body.String(), `"authenticated":true`) {
		t.Fatalf("auth/me did not report authenticated: %s", meRec.Body.String())
	}
}

// TestGoogleExchangeAcceptsAccessTokenOnly verifies the endpoint tolerates an
// absent id_token (the macOS google_sign_in case where serverClientId is unset),
// since the runtime verifier accepts an access token on its own.
func TestGoogleExchangeAcceptsAccessTokenOnly(t *testing.T) {
	server := newTestServerWithGoogleAuth(t)
	handler := server.routes()

	req := httptest.NewRequest(http.MethodPost, "/api/auth/google/exchange", bytes.NewBufferString(`{"access_token":"access-token"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("access-token-only exchange status = %d body=%s", rec.Code, rec.Body.String())
	}
}

// TestGoogleExchangeRejectsInvalidToken verifies a verifier failure surfaces as
// 401 without creating a session.
func TestGoogleExchangeRejectsInvalidToken(t *testing.T) {
	repo := gatewaypkg.NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	auth := gatewaypkg.NewAuthService(repo, func() time.Time { return now })
	server := newServer(Config{
		Submit:              noopSubmit,
		GatewayRepository:   repo,
		GatewayAuth:         auth,
		GoogleTokenVerifier: fakeGoogleVerifier{err: errInvalidGoogleToken},
	})
	handler := server.routes()

	req := httptest.NewRequest(http.MethodPost, "/api/auth/google/exchange", bytes.NewBufferString(`{"id_token":"bad"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("invalid token status = %d body=%s", rec.Code, rec.Body.String())
	}
}

// TestGoogleExchangeDisabledWhenUnconfigured verifies the endpoint is hidden
// (404) and the provider is not advertised when no verifier is configured.
func TestGoogleExchangeDisabledWhenUnconfigured(t *testing.T) {
	repo := gatewaypkg.NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	auth := gatewaypkg.NewAuthService(repo, func() time.Time { return now })
	server := newServer(Config{Submit: noopSubmit, GatewayRepository: repo, GatewayAuth: auth})
	handler := server.routes()

	providersReq := httptest.NewRequest(http.MethodGet, "/api/auth/providers", nil)
	providersRec := httptest.NewRecorder()
	handler.ServeHTTP(providersRec, providersReq)
	if strings.Contains(providersRec.Body.String(), `"id":"google-sign-in","label":"Google","type":"oidc","loginUrl":"/api/auth/google/exchange","enabled":true`) {
		t.Fatalf("google-sign-in should be disabled when unconfigured: %s", providersRec.Body.String())
	}

	req := httptest.NewRequest(http.MethodPost, "/api/auth/google/exchange", bytes.NewBufferString(`{"id_token":"id-token"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled google exchange status = %d body=%s", rec.Code, rec.Body.String())
	}
}

// TestGoogleExchangeRequiresPost verifies non-POST methods are rejected.
func TestGoogleExchangeRequiresPost(t *testing.T) {
	server := newTestServerWithGoogleAuth(t)
	handler := server.routes()

	req := httptest.NewRequest(http.MethodGet, "/api/auth/google/exchange", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", rec.Code)
	}
}

// errInvalidGoogleToken is a sentinel used by the fake verifier error path.
var errInvalidGoogleToken = gatewayVerifyError("google token is invalid")

type gatewayVerifyError string

func (e gatewayVerifyError) Error() string { return string(e) }
