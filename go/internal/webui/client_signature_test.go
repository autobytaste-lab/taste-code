// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func computeHmac(key, data string) string {
	h := hmac.New(sha256.New, []byte(key))
	_, _ = h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}

func signedClientRequest(method, path string, cfg ClientSignatureConfig, timestamp int64, nonce string) *http.Request {
	req := httptest.NewRequest(method, "http://localhost"+path, nil)
	signingInput := fmt.Sprintf("%s:%s:%d:%s", cfg.ClientID, req.URL.Path, timestamp, nonce)
	req.Header.Set(clientIDHeaderName, cfg.ClientID)
	req.Header.Set(clientSignatureHeaderName, computeHmac(cfg.ClientSecret, signingInput))
	req.Header.Set(clientTimestampHeaderName, fmt.Sprintf("%d", timestamp))
	req.Header.Set(clientNonceHeaderName, nonce)
	return req
}

func TestValidateClientSignature_Valid(t *testing.T) {
	cfg := ClientSignatureConfig{
		ClientID:                  "test-client",
		ClientSecret:              "super-secret-key",
		TimestampToleranceSeconds: 60,
	}

	req := signedClientRequest(http.MethodPost, "/api/turn", cfg, time.Now().Unix(), "abcdef1234567890")
	if !validateClientSignature(req, cfg) {
		t.Fatal("expected valid signature to pass")
	}
}

func TestValidateClientSignature_RejectsWrongClientID(t *testing.T) {
	cfg := ClientSignatureConfig{
		ClientID:                  "test-client",
		ClientSecret:              "super-secret-key",
		TimestampToleranceSeconds: 60,
	}

	req := signedClientRequest(http.MethodPost, "/api/turn", cfg, time.Now().Unix(), "abcdef1234567890")
	req.Header.Set(clientIDHeaderName, "wrong-client")
	if validateClientSignature(req, cfg) {
		t.Fatal("expected wrong client ID to be rejected")
	}
}

func TestValidateClientSignature_RejectsWrongSecret(t *testing.T) {
	cfg := ClientSignatureConfig{
		ClientID:                  "test-client",
		ClientSecret:              "correct-secret",
		TimestampToleranceSeconds: 60,
	}
	badCfg := cfg
	badCfg.ClientSecret = "wrong-secret"

	req := signedClientRequest(http.MethodPost, "/api/turn", badCfg, time.Now().Unix(), "abcdef1234567890")
	if validateClientSignature(req, cfg) {
		t.Fatal("expected wrong secret to be rejected")
	}
}

func TestValidateClientSignature_RejectsExpired(t *testing.T) {
	cfg := ClientSignatureConfig{
		ClientID:                  "test-client",
		ClientSecret:              "super-secret-key",
		TimestampToleranceSeconds: 60,
	}

	req := signedClientRequest(http.MethodPost, "/api/turn", cfg, time.Now().Add(-2*time.Minute).Unix(), "abcdef1234567890")
	if validateClientSignature(req, cfg) {
		t.Fatal("expected expired timestamp to be rejected")
	}
}

func TestValidateClientSignature_RejectsMissingFields(t *testing.T) {
	cfg := ClientSignatureConfig{
		ClientID:                  "test-client",
		ClientSecret:              "super-secret-key",
		TimestampToleranceSeconds: 60,
	}

	req := httptest.NewRequest(http.MethodPost, "http://localhost/api/turn", nil)
	req.Header.Set(clientIDHeaderName, "test-client")
	if validateClientSignature(req, cfg) {
		t.Fatal("expected missing headers to be rejected")
	}
}

func TestValidateClientSignature_UsesPathWithoutQuery(t *testing.T) {
	cfg := ClientSignatureConfig{
		ClientID:                  "test-client",
		ClientSecret:              "super-secret-key",
		TimestampToleranceSeconds: 60,
	}

	req := signedClientRequest(http.MethodPost, "/api/turn?param=value", cfg, time.Now().Unix(), "abcdef1234567890")
	if !validateClientSignature(req, cfg) {
		t.Fatal("expected signature over URL path to ignore query string")
	}
}

func TestWithClientSignatureEnforced(t *testing.T) {
	t.Setenv("TASTECODE_FLUTTER_CLIENT_ID", "test-client")
	t.Setenv("TASTECODE_FLUTTER_CLIENT_SECRET", "test-secret")
	t.Setenv("TASTECODE_REQUIRE_FLUTTER_CLIENT", "1")

	server := &Server{}
	handler := server.withClientSignature(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "http://localhost/api/turn", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without signature, got %d", rec.Code)
	}

	cfg := ClientSignatureConfigFromEnv()
	req = signedClientRequest(http.MethodPost, "/api/turn", cfg, time.Now().Unix(), "abcdef1234567890")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid signature, got %d", rec.Code)
	}
}

func TestWithClientSignatureNotEnforced(t *testing.T) {
	t.Setenv("TASTECODE_FLUTTER_CLIENT_ID", "")
	t.Setenv("TASTECODE_FLUTTER_CLIENT_SECRET", "")
	t.Setenv("TASTECODE_REQUIRE_FLUTTER_CLIENT", "")

	server := &Server{}
	handler := server.withClientSignature(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "http://localhost/api/turn", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 when not enforced, got %d", rec.Code)
	}
}

func TestWithClientSignatureSkipsOptionsAndNonAPIPaths(t *testing.T) {
	t.Setenv("TASTECODE_FLUTTER_CLIENT_ID", "test-client")
	t.Setenv("TASTECODE_FLUTTER_CLIENT_SECRET", "test-secret")
	t.Setenv("TASTECODE_REQUIRE_FLUTTER_CLIENT", "1")

	server := &Server{}
	handler := server.withClientSignature(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodOptions, "http://localhost/api/turn", nil),
		httptest.NewRequest(http.MethodGet, "http://localhost/index.html", nil),
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: expected 200, got %d", req.Method, req.URL.Path, rec.Code)
		}
	}
}

func TestClientSignatureConfigFromEnv(t *testing.T) {
	t.Setenv("TASTECODE_FLUTTER_CLIENT_ID", "")
	t.Setenv("TASTECODE_FLUTTER_CLIENT_SECRET", "")
	t.Setenv("TASTECODE_REQUIRE_FLUTTER_CLIENT", "")

	cfg := ClientSignatureConfigFromEnv()
	if cfg.ClientID != "" || cfg.ClientSecret != "" {
		t.Fatalf("expected empty config without env vars: %+v", cfg)
	}

	t.Setenv("TASTECODE_FLUTTER_CLIENT_ID", "my-client")
	t.Setenv("TASTECODE_FLUTTER_CLIENT_SECRET", "my-secret")
	t.Setenv("TASTECODE_REQUIRE_FLUTTER_CLIENT", "true")

	cfg = ClientSignatureConfigFromEnv()
	if cfg.ClientID != "my-client" || cfg.ClientSecret != "my-secret" || !cfg.RequireFlutterClient {
		t.Fatalf("unexpected config from env: %+v", cfg)
	}
}

func TestIsFlutterClientConfigured(t *testing.T) {
	t.Setenv("TASTECODE_FLUTTER_CLIENT_ID", "test")
	t.Setenv("TASTECODE_FLUTTER_CLIENT_SECRET", "secret")
	if !isFlutterClientConfigured() {
		t.Fatal("expected client to be configured")
	}

	t.Setenv("TASTECODE_FLUTTER_CLIENT_SECRET", "")
	if isFlutterClientConfigured() {
		t.Fatal("expected client to be unconfigured")
	}
}

func TestSecureCompareConsistency(t *testing.T) {
	if !secureCompare("test", "test") {
		t.Fatal("same strings should be equal")
	}
	if secureCompare("test", "other") {
		t.Fatal("different strings should not be equal")
	}
}
