// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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

func TestVietnameseTranscriberProxyPreservesM4AMultipartUpload(t *testing.T) {
	const audioPayload = "fake-m4a-payload-for-proxy-contract"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/conversation/transcriptions" {
			t.Fatalf("upstream path = %q, want transcription path", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Fatalf("method = %q, want POST", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer proxy-secret" {
			t.Fatalf("Authorization = %q, want bearer token injected", got)
		}
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			t.Fatalf("ParseMultipartForm: %v", err)
		}
		if got := r.FormValue("target_speakers"); got != "2" {
			t.Fatalf("target_speakers = %q, want 2", got)
		}
		if got := r.FormValue("response_format"); got != "json" {
			t.Fatalf("response_format = %q, want json", got)
		}
		files := r.MultipartForm.File["file"]
		if len(files) != 1 {
			t.Fatalf("file count = %d, want 1", len(files))
		}
		if files[0].Filename != "67036.m4a" {
			t.Fatalf("filename = %q, want 67036.m4a", files[0].Filename)
		}
		f, err := files[0].Open()
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		body, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != audioPayload {
			t.Fatalf("uploaded payload = %q, want %q", string(body), audioPayload)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "segments": []any{map[string]any{"text": "xin chào"}}})
	}))
	defer upstream.Close()
	t.Setenv("TASTECODE_VIETNAMESE_TRANSCRIBER_API_BASE", upstream.URL)
	t.Setenv("TASTECODE_VIETNAMESE_TRANSCRIBER_API_KEY", "proxy-secret")
	t.Setenv("TRANSCRIBE_API_KEY", "proxy-secret")

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("target_speakers", "2"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("response_format", "json"); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("file", "67036.m4a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(audioPayload)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), RequirePairingAuth: true})
	req := httptest.NewRequest(http.MethodPost, "/api/transcriber/v1/audio/conversation/transcriptions", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer runtime-session-token-that-upstream-must-not-see")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
	}
}
