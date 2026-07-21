// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTrellisProxyForwardsToConfiguredUpstream(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Fatalf("upstream path = %q, want /health", r.URL.Path)
		}
		if got := r.Host; got != r.URL.Host && got == "" {
			t.Fatalf("Host header was not set")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "cuda": true})
	}))
	defer upstream.Close()
	t.Setenv("TASTECODE_TRELLIS_API_BASE", upstream.URL)

	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), RequirePairingAuth: true})
	req := httptest.NewRequest(http.MethodGet, "/api/trellis/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
	}
	var decoded map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["ok"] != true || decoded["cuda"] != true {
		t.Fatalf("unexpected body: %#v", decoded)
	}
}

func TestTrellisProxyForwardsGeneratePathWithoutPairingToken(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/generate" {
			t.Fatalf("upstream path = %q, want /generate", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Fatalf("method = %q, want POST", r.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"glb_url": "/outputs/test.glb"})
	}))
	defer upstream.Close()
	t.Setenv("TASTECODE_TRELLIS_API_BASE", upstream.URL)

	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), RequirePairingAuth: true})
	req := httptest.NewRequest(http.MethodPost, "/api/trellis/generate", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
	}
}
