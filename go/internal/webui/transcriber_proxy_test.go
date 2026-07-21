// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVietnameseTranscriberProxyForwardsToConfiguredUpstream(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Fatalf("upstream path = %q, want /health", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer proxy-secret" {
			t.Fatalf("Authorization = %q, want bearer token injected", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "loaded": true})
	}))
	defer upstream.Close()
	t.Setenv("TASTECODE_VIETNAMESE_TRANSCRIBER_API_BASE", upstream.URL)
	t.Setenv("TASTECODE_VIETNAMESE_TRANSCRIBER_API_KEY", "proxy-secret")
	t.Setenv("TRANSCRIBE_API_KEY", "proxy-secret")

	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), RequirePairingAuth: true})
	req := httptest.NewRequest(http.MethodGet, "/api/transcriber/health", nil)
	req.Header.Set("Authorization", "Bearer runtime-session-token-that-upstream-must-not-see")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
	}
	var decoded map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["ok"] != true {
		t.Fatalf("unexpected body: %#v", decoded)
	}
}


func TestVietnameseTranscriberProxyForwardsStaffSpeakerEnrollmentPath(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/speakers/staff/enroll" {
			t.Fatalf("upstream path = %q, want /v1/speakers/staff/enroll", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Fatalf("method = %q, want POST", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer proxy-secret" {
			t.Fatalf("Authorization = %q, want bearer token injected", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "staff_id": "hanh"})
	}))
	defer upstream.Close()
	t.Setenv("TASTECODE_VIETNAMESE_TRANSCRIBER_API_BASE", upstream.URL)
	t.Setenv("TASTECODE_VIETNAMESE_TRANSCRIBER_API_KEY", "proxy-secret")
	t.Setenv("TRANSCRIBE_API_KEY", "proxy-secret")

	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), RequirePairingAuth: true})
	req := httptest.NewRequest(http.MethodPost, "/api/transcriber/v1/speakers/staff/enroll", nil)
	req.Header.Set("Authorization", "Bearer runtime-session-token-that-upstream-must-not-see")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
	}
}
