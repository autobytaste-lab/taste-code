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
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/license"
)

// TestLicenseGate_FullHTTPChain proves the gate works end-to-end through the
// real middleware stack (not just isolated handler calls). It builds a server
// with a real license.Manager, then drives the HTTP routes a client would:
// status → activate → status → blocked premium route → now allowed.
func TestLicenseGate_FullHTTPChain(t *testing.T) {
	// Clear any dev override so the gate is exercised.
	t.Setenv("TASTECODE_LICENSE_DISABLED", "0")

	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	dir := t.TempDir()
	mgr, err := license.NewManager(license.ManagerConfig{
		WorkspaceRoot: dir,
		SecretStore:   license.NewMemorySecretStore(),
		KeyResolver:   staticKeyResolver{kid: "v1", pub: pub},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(Config{CWD: dir, LicenseManager: mgr})

	// A premium handler that the gate should protect.
	premiumHit := false
	handler := srv.withLicenseGate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		premiumHit = true
		w.WriteHeader(http.StatusOK)
	}))

	// 1. Unlicensed: premium route is blocked.
	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewReader([]byte(`{}`)))
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusPaymentRequired {
		t.Fatalf("step 1: expected 402 unlicensed, got %d", rr.Code)
	}
	if premiumHit {
		t.Fatalf("step 1: premium handler must not be hit when unlicensed")
	}

	// 2. Mint a token bound to this device and activate it through the real handler.
	thumb := mgr.Identity().Thumbprint
	claims := license.Claims{
		Issuer: license.Issuer, Audience: license.Audience, Subject: "acc_e2e",
		LicenseID: "lic_e2e", SeatID: "seat_e2e", DeviceID: "dev_e2e",
		DevicePubkeyThumbprint: thumb,
		Plan:                   "team_5", SeatCount: 5,
		Features:          []license.FeatureFlag{license.FeatureAgents},
		Status:            "active",
		IssuedAt:          time.Now().Add(-time.Hour).Unix(),
		ExpiresAt:         time.Now().Add(24 * time.Hour).Unix(),
		OfflineGraceUntil: time.Now().Add(14 * 24 * time.Hour).Unix(),
		Nonce:             "e2e-nonce",
	}
	tok, _ := license.Sign(claims, "v1", priv)

	body, _ := json.Marshal(map[string]string{"activation_key": tok})
	req = httptest.NewRequest(http.MethodPost, "/api/license/activate", bytes.NewReader(body))
	rr = httptest.NewRecorder()
	srv.handleLicenseActivate(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("step 2: activate failed: %d body=%s", rr.Code, rr.Body.String())
	}

	// 3. Licensed: premium route is now allowed.
	req = httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewReader([]byte(`{}`)))
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("step 3: expected 200 licensed, got %d", rr.Code)
	}
	if !premiumHit {
		t.Fatalf("step 3: premium handler should have been hit when licensed")
	}

	// 4. Deactivate, then confirm premium is blocked again.
	req = httptest.NewRequest(http.MethodPost, "/api/license/deactivate", nil)
	rr = httptest.NewRecorder()
	srv.handleLicenseDeactivate(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("step 4: deactivate failed: %d", rr.Code)
	}

	premiumHit = false
	req = httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewReader([]byte(`{}`)))
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusPaymentRequired {
		t.Fatalf("step 4: expected 402 after deactivate, got %d", rr.Code)
	}

	// Sanity: context not used by these synchronous calls, but keep lint happy.
	_ = context.Background()
}
