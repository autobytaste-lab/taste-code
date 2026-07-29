// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/license"
)

// licenseTestEnv bundles a Server wired with a real license.Manager plus the
// signer used to mint test licenses.
type licenseTestEnv struct {
	server *Server
	signer testSignerStub
	mgr    *license.Manager
}

// testSignerStub mirrors the test signer in the license package's own tests,
// but lives here so these tests are self-contained.
type testSignerStub struct {
	kid  string
	priv ed25519.PrivateKey
	pub  ed25519.PublicKey
}

func newLicenseTestEnv(t *testing.T) licenseTestEnv {
	t.Helper()
	// Ensure the license gate is actually exercised in tests by clearing
	// any CI/development override that would skip enforcement.
	t.Setenv("TASTECODE_LICENSE_DISABLED", "0")
	signer := newTestSignerStub(t, "v1")
	dir := t.TempDir()
	store := license.NewMemorySecretStore()
	mgr, err := license.NewManager(license.ManagerConfig{
		WorkspaceRoot: dir,
		SecretStore:   store,
		KeyResolver:   staticKeyResolver{kid: "v1", pub: signer.pub},
		Clock:         fixedClockStub(testNowStub),
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	cfg := Config{
		CWD:            dir,
		LicenseManager: mgr,
	}
	srv := newServer(cfg)
	return licenseTestEnv{server: srv, signer: signer, mgr: mgr}
}

func (e licenseTestEnv) signTokenForDevice(t *testing.T, thumbprint string) string {
	t.Helper()
	claims := license.Claims{
		Issuer:                 license.Issuer,
		Audience:               license.Audience,
		Subject:                "acc_test",
		LicenseID:              "lic_test",
		SeatID:                 "seat_test",
		DeviceID:               "dev_test",
		DevicePubkeyThumbprint: thumbprint,
		Plan:                   "team_5",
		SeatCount:              5,
		Features:               []license.FeatureFlag{license.FeatureAgents, license.FeatureLocalRuntime},
		Status:                 "active",
		IssuedAt:               testNowStub.Add(-time.Hour).Unix(),
		ExpiresAt:              testNowStub.Add(24 * time.Hour).Unix(),
		OfflineGraceUntil:      testNowStub.Add(14 * 24 * time.Hour).Unix(),
		Nonce:                  "n-test-1",
	}
	tok, err := license.Sign(claims, e.signer.kid, e.signer.priv)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return tok
}

// --- helpers ---

var testNowStub = time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC)

type fixedClockStub time.Time

func (f fixedClockStub) Now() time.Time { return time.Time(f) }

type staticKeyResolver struct {
	kid string
	pub ed25519.PublicKey
}

func (r staticKeyResolver) PublicKey(kid string) (ed25519.PublicKey, bool) {
	if kid == r.kid {
		return r.pub, true
	}
	return nil, false
}

func newTestSignerStub(t *testing.T, kid string) testSignerStub {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return testSignerStub{kid: kid, priv: priv, pub: pub}
}

// --- tests ---

func TestLicenseGate_NoOpWhenManagerNil(t *testing.T) {
	// When LicenseManager is nil (development build), every route passes,
	// including premium ones. This proves the escape hatch works.
	cfg := Config{CWD: t.TempDir()} // LicenseManager intentionally nil
	srv := newServer(cfg)

	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Authorization", "Bearer test")
	rr := httptest.NewRecorder()

	srv.withLicenseGate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 when license disabled, got %d", rr.Code)
	}
}

func TestLicenseGate_BlocksPremiumRouteWhenUnlicensed(t *testing.T) {
	env := newLicenseTestEnv(t)
	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewReader([]byte(`{}`)))
	rr := httptest.NewRecorder()

	env.server.withLicenseGate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatalf("premium handler must not be called when unlicensed")
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusPaymentRequired {
		t.Fatalf("expected 402, got %d (body=%s)", rr.Code, rr.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["error"] != "license_required" {
		t.Fatalf("error = %v, want license_required", body["error"])
	}
	if body["state"] != string(license.StateUnlicensed) {
		t.Fatalf("state = %v, want unlicensed", body["state"])
	}
}

func TestLicenseGate_AllowsPremiumRouteWhenLicensed(t *testing.T) {
	env := newLicenseTestEnv(t)
	// Activate with a token bound to this device.
	token := env.signTokenForDevice(t, env.mgr.Identity().Thumbprint)
	if err := env.mgr.Activate(context.Background(), token); err != nil {
		t.Fatalf("activate: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewReader([]byte(`{}`)))
	rr := httptest.NewRecorder()
	called := false
	env.server.withLicenseGate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rr, req)

	if !called {
		t.Fatalf("premium handler should be called when licensed")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestLicenseGate_OptionsBypasses(t *testing.T) {
	// CORS preflight (OPTIONS) must always pass even when unlicensed.
	env := newLicenseTestEnv(t)
	req := httptest.NewRequest(http.MethodOptions, "/api/turn", nil)
	rr := httptest.NewRecorder()
	env.server.withLicenseGate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS should bypass gate, got %d", rr.Code)
	}
}

func TestLicenseGate_ExemptRoutesPassWhenUnlicensed(t *testing.T) {
	env := newLicenseTestEnv(t)
	for _, path := range []string{
		"/api/license/status",
		"/api/license/activate",
		"/api/health",
		"/api/auth/me",
		"/api/settings",
		"/api/providers",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rr := httptest.NewRecorder()
		env.server.withLicenseGate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Errorf("exempt route %s blocked: got %d", path, rr.Code)
		}
	}
}

func TestHandleLicenseStatus_WhenUnlicensed(t *testing.T) {
	env := newLicenseTestEnv(t)
	rr := handleLicense(t, env.server, http.MethodGet, "/api/license/status", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("status: got %d", rr.Code)
	}
	var body map[string]any
	json.Unmarshal(rr.Body.Bytes(), &body)
	if body["state"] != string(license.StateUnlicensed) {
		t.Fatalf("state = %v, want unlicensed", body["state"])
	}
	if body["enforcement"] != true {
		t.Fatalf("enforcement should be true when manager is wired")
	}
	// Device identity must be present so the UI can show what to bind a license to.
	if body["deviceThumbprint"] == nil || body["deviceThumbprint"] == "" {
		t.Fatalf("deviceThumbprint missing")
	}
}

func TestHandleLicenseStatus_DisabledWhenManagerNil(t *testing.T) {
	cfg := Config{CWD: t.TempDir()}
	srv := newServer(cfg)
	rr := handleLicense(t, srv, http.MethodGet, "/api/license/status", nil)
	var body map[string]any
	json.Unmarshal(rr.Body.Bytes(), &body)
	if body["state"] != "disabled" {
		t.Fatalf("state = %v, want disabled", body["state"])
	}
	if body["enforcement"] != false {
		t.Fatalf("enforcement should be false when manager nil")
	}
}

func TestHandleLicenseActivate_Success(t *testing.T) {
	env := newLicenseTestEnv(t)
	token := env.signTokenForDevice(t, env.mgr.Identity().Thumbprint)

	body := map[string]string{"activation_key": token}
	rr := handleLicense(t, env.server, http.MethodPost, "/api/license/activate", body)
	if rr.Code != http.StatusOK {
		t.Fatalf("activate: got %d body=%s", rr.Code, rr.Body.String())
	}
	if env.mgr.Status().State != license.StateLicensed {
		t.Fatalf("manager state = %q, want licensed", env.mgr.Status().State)
	}
}

func TestHandleLicenseActivate_WrongDeviceReturns422(t *testing.T) {
	env := newLicenseTestEnv(t)
	token := env.signTokenForDevice(t, "SOMEONE_ELSE")

	body := map[string]string{"activation_key": token}
	rr := handleLicense(t, env.server, http.MethodPost, "/api/license/activate", body)
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for wrong-device token, got %d body=%s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "not bound to this device") {
		t.Fatalf("expected device-binding message, got %s", rr.Body.String())
	}
}

func TestHandleLicenseActivate_TamperedTokenReturns422(t *testing.T) {
	env := newLicenseTestEnv(t)
	token := env.signTokenForDevice(t, env.mgr.Identity().Thumbprint)
	// Flip one character in the signature segment.
	parts := strings.Split(token, ".")
	parts[2] = parts[2] + "x"
	tampered := strings.Join(parts, ".")

	body := map[string]string{"activation_key": tampered}
	rr := handleLicense(t, env.server, http.MethodPost, "/api/license/activate", body)
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for tampered token, got %d", rr.Code)
	}
}

func TestHandleLicenseActivate_MissingKeyReturns400(t *testing.T) {
	env := newLicenseTestEnv(t)
	rr := handleLicense(t, env.server, http.MethodPost, "/api/license/activate", map[string]string{})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing activation_key, got %d", rr.Code)
	}
}

func TestHandleLicenseDeactivate_ReturnsToUnlicensed(t *testing.T) {
	env := newLicenseTestEnv(t)
	token := env.signTokenForDevice(t, env.mgr.Identity().Thumbprint)
	if err := env.mgr.Activate(context.Background(), token); err != nil {
		t.Fatalf("activate: %v", err)
	}

	rr := handleLicense(t, env.server, http.MethodPost, "/api/license/deactivate", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("deactivate: got %d", rr.Code)
	}
	if env.mgr.Status().State != license.StateUnlicensed {
		t.Fatalf("state = %q, want unlicensed after deactivate", env.mgr.Status().State)
	}
}

func TestHandleLicenseFeatures(t *testing.T) {
	env := newLicenseTestEnv(t)
	// Unlicensed → empty feature list.
	rr := handleLicense(t, env.server, http.MethodGet, "/api/license/features", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("features: got %d", rr.Code)
	}

	// Licensed → populated feature list.
	token := env.signTokenForDevice(t, env.mgr.Identity().Thumbprint)
	if err := env.mgr.Activate(context.Background(), token); err != nil {
		t.Fatalf("activate: %v", err)
	}
	rr = handleLicense(t, env.server, http.MethodGet, "/api/license/features", nil)
	var body map[string]any
	json.Unmarshal(rr.Body.Bytes(), &body)
	features, _ := body["features"].([]any)
	if len(features) == 0 {
		t.Fatalf("expected non-empty features after licensing, got %v", features)
	}
}

func TestIsPremiumRoute(t *testing.T) {
	cases := map[string]bool{
		"/api/turn":                 true,
		"/api/turn/stop":            true,
		"/api/turn/views/assistant": true,
		"/api/workforce":            true,
		"/api/workforce/snapshot":   true,
		"/api/ask/foo":              true,
		"/api/voice/transcribe":     true,
		"/api/license/status":       false, // exempt
		"/api/health":               false, // exempt
		"/api/providers":            false, // exempt (config)
		"/api/settings":             false, // exempt
		"/api/auth/me":              false, // exempt
		"/api/sessions":             false, // not premium
		"/api/diff":                 false, // not premium
	}
	for path, want := range cases {
		if got := isPremiumRoute(path); got != want {
			t.Errorf("isPremiumRoute(%q) = %v, want %v", path, got, want)
		}
	}
}

// --- HTTP helpers ---

func handleLicense(t *testing.T, srv *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
	}
	var req *http.Request
	if payload != nil {
		req = httptest.NewRequest(method, path, bytes.NewReader(payload))
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	rr := httptest.NewRecorder()
	switch path {
	case "/api/license/status":
		srv.handleLicenseStatus(rr, req)
	case "/api/license/activate":
		srv.handleLicenseActivate(rr, req)
	case "/api/license/refresh":
		srv.handleLicenseRefresh(rr, req)
	case "/api/license/deactivate":
		srv.handleLicenseDeactivate(rr, req)
	case "/api/license/features":
		srv.handleLicenseFeatures(rr, req)
	default:
		t.Fatalf("no handler mapped for %s", path)
	}
	return rr
}
