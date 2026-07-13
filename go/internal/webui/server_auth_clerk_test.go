// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	gatewaypkg "github.com/autobytaste-lab/tastecode-go/internal/gateway"
)

// TestAuthRequiredRejectsProtectedEndpointWithoutRuntimeSession verifies the behavior covered
// by auth required rejects protected endpoint without runtime session.
func TestAuthRequiredRejectsProtectedEndpointWithoutRuntimeSession(t *testing.T) {
	server := newTestServerWithClerkAuth(t, true, "http://127.0.0.1/jwks")
	server.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Required = true
	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	rr := httptest.NewRecorder()
	server.withPairingAuth(http.HandlerFunc(server.handleSession)).ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
}

// TestAuthRequiredAllowsBootstrapAuthEndpoints verifies the behavior covered by auth required
// allows bootstrap auth endpoints.
func TestAuthRequiredAllowsBootstrapAuthEndpoints(t *testing.T) {
	server := newTestServerWithClerkAuth(t, true, "http://127.0.0.1/jwks")
	server.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Required = true
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/health"},
		{http.MethodGet, "/api/auth/providers"},
		{http.MethodGet, "/api/auth/me"},
		{http.MethodPost, "/api/auth/logout"},
		{http.MethodPost, "/api/auth/clerk/exchange"},
	} {
		if !isPairingPath(tc.path) {
			t.Fatalf("%s %s should be bootstrap-reachable", tc.method, tc.path)
		}
	}
}

// TestAuthRequiredAllowsProtectedEndpointWithRuntimeSession verifies the behavior covered by
// auth required allows protected endpoint with runtime session.
func TestAuthRequiredAllowsProtectedEndpointWithRuntimeSession(t *testing.T) {
	server, runtimeToken := newTestServerWithRuntimeSession(t)
	server.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Required = true
	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.Header.Set("Authorization", "Bearer "+runtimeToken)
	rr := httptest.NewRecorder()
	server.withPairingAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })).ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
}

// TestAuthProvidersIncludesClerkWhenEnabled verifies the behavior covered by auth providers
// includes clerk when enabled.
func TestAuthProvidersIncludesClerkWhenEnabled(t *testing.T) {
	server := newTestServerWithClerkAuth(t, true, "http://127.0.0.1/jwks")
	req := httptest.NewRequest(http.MethodGet, "/api/auth/providers", nil)
	rr := httptest.NewRecorder()
	server.handleAuthProviders(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	for _, want := range []string{`"id":"clerk"`, `"type":"managed_auth"`, `"required":true`, `"google"`, `"apple"`, `"microsoft"`, `"github"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("providers body missing %s: %s", want, body)
		}
	}
}

// TestClerkExchangeCreatesRuntimeSession verifies the behavior covered by clerk exchange
// creates runtime session.
func TestClerkExchangeCreatesRuntimeSession(t *testing.T) {
	fixture := newWebUIClerkFixture(t)
	server := newTestServerWithClerkAuth(t, true, fixture.server.URL)
	token := fixture.signToken(t, fixture.validClaims())
	req := httptest.NewRequest(http.MethodPost, "/api/auth/clerk/exchange", strings.NewReader(`{"token":`+strconv.Quote(token)+`}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "TasteCodeTest/1")
	rr := httptest.NewRecorder()
	server.handleClerkExchange(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	var got gatewaypkg.RuntimeSessionResult
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got.Token, "tcsess_") {
		t.Fatalf("token = %q", got.Token)
	}
	if got.Session.Provider != gatewaypkg.AuthProviderClerk {
		t.Fatalf("provider = %q", got.Session.Provider)
	}
	if got.Identity.ProviderSubject != "user_123" {
		t.Fatalf("subject = %q", got.Identity.ProviderSubject)
	}
	if got.Identity.Email != "person@example.com" || !got.Identity.EmailVerified {
		t.Fatalf("email identity = %#v", got.Identity)
	}
	if len(got.Identity.Groups) != 1 || got.Identity.Groups[0] != "org_123" {
		t.Fatalf("groups = %#v", got.Identity.Groups)
	}
}

// TestClerkExchangeRejectsMissingToken verifies the behavior covered by clerk exchange rejects
// missing token.
func TestClerkExchangeRejectsMissingToken(t *testing.T) {
	server := newTestServerWithClerkAuth(t, true, "http://127.0.0.1/jwks")
	req := httptest.NewRequest(http.MethodPost, "/api/auth/clerk/exchange", strings.NewReader(`{}`))
	rr := httptest.NewRecorder()
	server.handleClerkExchange(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "eyJ") {
		t.Fatal("response leaked token-like data")
	}
}

// TestClerkExchangeRejectsWhenDisabled verifies the behavior covered by clerk exchange rejects
// when disabled.
func TestClerkExchangeRejectsWhenDisabled(t *testing.T) {
	server := newTestServerWithClerkAuth(t, false, "http://127.0.0.1/jwks")
	req := httptest.NewRequest(http.MethodPost, "/api/auth/clerk/exchange", strings.NewReader(`{"token":"abc.def.ghi"}`))
	rr := httptest.NewRecorder()
	server.handleClerkExchange(rr, req)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
}

// newTestServerWithClerkAuth implements the new test server with clerk auth operation.
func newTestServerWithClerkAuth(t *testing.T, enabled bool, jwksURL string) *Server {
	t.Helper()
	repo := gatewaypkg.NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	auth := gatewaypkg.NewAuthService(repo, func() time.Time { return now })
	runtimeCfg := config.RuntimeConfig{}
	runtimeCfg.FeatureConfig.AuthConfig = config.RuntimeAuthConfig{
		Required: true,
		Providers: config.RuntimeAuthProvidersConfig{
			Clerk: config.ClerkAuthConfig{
				Enabled:                 enabled,
				Issuer:                  "https://clerk.example.test",
				JWKSURL:                 jwksURL,
				Audience:                "tastecode-webui",
				ClientIDs:               []string{"client_123"},
				KeyCacheTTLSeconds:      3600,
				AllowedClockSkewSeconds: 60,
			},
		},
	}
	return newServer(Config{Submit: noopSubmit, RuntimeConfig: runtimeCfg, GatewayRepository: repo, GatewayAuth: auth})
}

// newTestServerWithRuntimeSession implements the new test server with runtime session operation.
func newTestServerWithRuntimeSession(t *testing.T) (*Server, string) {
	t.Helper()
	repo := gatewaypkg.NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	auth := gatewaypkg.NewAuthService(repo, func() time.Time { return now })
	user, identity, err := auth.UpsertExternalIdentity(t.Context(), gatewaypkg.ExternalIdentityInput{
		Provider:        gatewaypkg.AuthProviderClerk,
		ProviderSubject: "user_123",
		Email:           "person@example.com",
		EmailVerified:   true,
		DisplayName:     "Person Example",
	})
	if err != nil {
		t.Fatalf("upsert identity: %v", err)
	}
	result, err := auth.CreateRuntimeAuthSession(t.Context(), user, identity, "TasteCodeTest/1", "127.0.0.1:1234", time.Hour)
	if err != nil {
		t.Fatalf("create runtime session: %v", err)
	}
	return newServer(Config{Submit: noopSubmit, GatewayRepository: repo, GatewayAuth: auth}), result.Token
}

type webUIClerkFixture struct {
	now    time.Time
	key    *rsa.PrivateKey
	server *httptest.Server
}

// newWebUIClerkFixture implements the new web ui clerk fixture operation.
func newWebUIClerkFixture(t *testing.T) *webUIClerkFixture {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	f := &webUIClerkFixture{now: time.Now().UTC(), key: key}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{f.jwk("kid-1")}})
	}))
	t.Cleanup(f.server.Close)
	return f
}

// webUIClerkFixture.validClaims implements the valid claims operation for the
// webUIClerkFixture receiver.
func (f *webUIClerkFixture) validClaims() map[string]any {
	return map[string]any{
		"sub":            "user_123",
		"iss":            "https://clerk.example.test",
		"aud":            []string{"tastecode-webui"},
		"azp":            "client_123",
		"exp":            f.now.Add(time.Hour).Unix(),
		"nbf":            f.now.Add(-time.Minute).Unix(),
		"iat":            f.now.Add(-time.Minute).Unix(),
		"email":          "Person@Example.com",
		"email_verified": true,
		"name":           "Person Example",
		"picture":        "https://img.example.test/avatar.png",
		"org_id":         "org_123",
	}
}

// webUIClerkFixture.jwk implements the jwk operation for the webUIClerkFixture receiver.
func (f *webUIClerkFixture) jwk(kid string) map[string]any {
	pub := f.key.PublicKey
	return map[string]any{
		"kty": "RSA",
		"use": "sig",
		"kid": kid,
		"alg": "RS256",
		"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}
}

// webUIClerkFixture.signToken implements the sign token operation for the webUIClerkFixture receiver.
func (f *webUIClerkFixture) signToken(t *testing.T, claims map[string]any) string {
	t.Helper()
	header := map[string]any{"typ": "JWT", "alg": "RS256", "kid": "kid-1"}
	headerJSON, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	hash := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, hash[:])
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return signingInput + "." + strings.TrimRight(base64.RawURLEncoding.EncodeToString(sig), "=")
}
