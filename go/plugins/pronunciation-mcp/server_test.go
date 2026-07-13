// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestStatusDoesNotExposeToken(t *testing.T) {
	rt := testRuntime(t, nil)
	svc := NewPronunciationService(rt.cfg, rt.client)
	handler := mcpStatusHandler(svc)
	result, err := handler(context.Background(), call(nil))
	if err != nil {
		t.Fatalf("status handler returned error: %v", err)
	}
	text := resultText(t, result)
	if strings.Contains(text, "secret-hf-token") {
		t.Fatalf("status leaked token: %s", text)
	}
	var payload toolResponse
	decodeResult(t, result, &payload)
	for _, forbidden := range []string{"model", "model_url", "local_api_url", "model_dir", "workspace", "cwd", "has_hf_api_token"} {
		if _, ok := payload.Data[forbidden]; ok {
			t.Fatalf("status exposed internal field %q: %+v", forbidden, payload.Data)
		}
	}
}

func TestCheckHandlerPostsAudioAndReturnsAssessment(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/assess" {
			t.Fatalf("path = %s, want /assess", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret-hf-token" {
			t.Fatalf("Authorization header = %q", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("Content-Type = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"score":75,"recognized_text":"hello taste code","expected_text":"hello taste code today","missing_words":["today"]}`))
	}))
	defer api.Close()

	rt := testRuntime(t, api)
	rt.cfg.ModelURL = api.URL + "/transcribe"
	rt.cfg.AssessmentURL = api.URL + "/assess"
	rt.client = NewPronunciationClient(rt.cfg.ModelURL, rt.cfg.HFToken, api.Client())
	svc := NewPronunciationService(rt.cfg, rt.client)
	handler := mcpCheckHandler(svc)
	result, err := handler(context.Background(), call(map[string]any{
		"audio_base64":  base64.StdEncoding.EncodeToString([]byte("fake-wav")),
		"content_type":  "audio/wav",
		"expected_text": "hello taste code today",
	}))
	if err != nil {
		t.Fatalf("check handler returned error: %v", err)
	}
	if strings.Contains(resultText(t, result), "secret-hf-token") {
		t.Fatalf("check leaked token: %s", resultText(t, result))
	}
	var payload toolResponse
	decodeResult(t, result, &payload)
	if !payload.Success {
		t.Fatalf("expected success: %s", resultText(t, result))
	}
	assessment, ok := payload.Data["assessment"].(map[string]any)
	if !ok {
		t.Fatalf("assessment missing: %+v", payload.Data)
	}
	if got := int(assessment["score"].(float64)); got != 75 {
		t.Fatalf("score = %d, want 75", got)
	}
	missing := assessment["missing_words"].([]any)
	if len(missing) != 1 || missing[0] != "today" {
		t.Fatalf("missing_words = %#v", missing)
	}
}

func TestCheckHandlerUsesPythonAssessmentWhenAvailable(t *testing.T) {
	var sawAssess bool
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/assess" {
			t.Fatalf("path = %s, want /assess", r.URL.Path)
		}
		sawAssess = true
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("Content-Type = %q, want application/json", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"score":88,"score_percent":88,"recognized_text":"hello taste code","expected_text":"hello taste code","word_highlights":[{"expected_word":"hello","status":"correct"}],"model":"secret-model-path","raw_model_response":{"token":"nope"}}`))
	}))
	defer api.Close()

	rt := testRuntime(t, api)
	rt.cfg.ModelURL = api.URL + "/transcribe"
	rt.cfg.AssessmentURL = api.URL + "/assess"
	rt.client = NewPronunciationClient(rt.cfg.ModelURL, rt.cfg.HFToken, api.Client())
	svc := NewPronunciationService(rt.cfg, rt.client)
	handler := mcpCheckHandler(svc)
	result, err := handler(context.Background(), call(map[string]any{
		"audio_base64":  base64.StdEncoding.EncodeToString([]byte("fake-wav")),
		"content_type":  "audio/wav",
		"expected_text": "hello taste code",
	}))
	if err != nil {
		t.Fatalf("check handler returned error: %v", err)
	}
	if !sawAssess {
		t.Fatal("expected /assess to be called")
	}
	var payload toolResponse
	decodeResult(t, result, &payload)
	if !payload.Success || payload.Data["assessment_source"] != "python" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	assessment := payload.Data["assessment"].(map[string]any)
	if got := int(assessment["score"].(float64)); got != 88 {
		t.Fatalf("score = %d, want 88", got)
	}
	for _, forbidden := range []string{"model", "raw_model_response", "model_source"} {
		if _, ok := assessment[forbidden]; ok {
			t.Fatalf("python assessment exposed %s: %+v", forbidden, assessment)
		}
	}
}

func TestCheckHandlerFailsWhenPythonAssessmentUnavailable(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/assess" {
			t.Fatalf("path = %s, want /assess", r.URL.Path)
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not found"}`))
	}))
	defer api.Close()

	rt := testRuntime(t, api)
	rt.cfg.ModelURL = api.URL + "/transcribe"
	rt.cfg.AssessmentURL = api.URL + "/assess"
	rt.client = NewPronunciationClient(rt.cfg.ModelURL, rt.cfg.HFToken, api.Client())
	svc := NewPronunciationService(rt.cfg, rt.client)
	handler := mcpCheckHandler(svc)
	result, err := handler(context.Background(), call(map[string]any{
		"audio_base64":  base64.StdEncoding.EncodeToString([]byte("fake-wav")),
		"content_type":  "audio/wav",
		"expected_text": "hello taste code today",
	}))
	if err != nil {
		t.Fatalf("check handler returned transport error: %v", err)
	}
	var payload toolResponse
	decodeResult(t, result, &payload)
	if !result.IsError || payload.Success || payload.Error == nil || payload.Error.Code != "MODEL_ASSESSMENT_FAILED" {
		t.Fatalf("expected model assessment failure, got result=%+v payload=%+v", result, payload)
	}
}

func TestCheckHandlerInfersM4AContentType(t *testing.T) {
	var gotAudioContentType string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/assess" {
			t.Fatalf("path = %s, want /assess", r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("Content-Type = %q, want application/json", got)
		}
		var body RichAssessmentRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode assessment request: %v", err)
		}
		gotAudioContentType = body.ContentType
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"score":100,"recognized_text":"short sentence","expected_text":"short sentence"}`))
	}))
	defer api.Close()

	rt := testRuntime(t, api)
	rt.cfg.ModelURL = api.URL + "/transcribe"
	rt.cfg.AssessmentURL = api.URL + "/assess"
	rt.client = NewPronunciationClient(rt.cfg.ModelURL, rt.cfg.HFToken, api.Client())
	svc := NewPronunciationService(rt.cfg, rt.client)
	handler := mcpCheckHandler(svc)
	audioPath := rt.cfg.CWD + "/practice.m4a"
	if err := os.WriteFile(audioPath, []byte("fake-m4a"), 0o600); err != nil {
		t.Fatalf("write m4a fixture: %v", err)
	}
	result, err := handler(context.Background(), call(map[string]any{
		"audio_path":    audioPath,
		"expected_text": "short sentence",
	}))
	if err != nil {
		t.Fatalf("check handler returned error: %v", err)
	}
	if result.IsError {
		t.Fatalf("expected success, got %s", resultText(t, result))
	}
	if gotAudioContentType != "audio/m4a" {
		t.Fatalf("assessment content_type = %q, want audio/m4a", gotAudioContentType)
	}
	var payload toolResponse
	decodeResult(t, result, &payload)
	if _, ok := payload.Data["content_type"]; ok {
		t.Fatalf("check exposed technical content_type: %+v", payload.Data)
	}
	if _, ok := payload.Data["model"]; ok {
		t.Fatalf("check exposed model: %+v", payload.Data)
	}
}

func TestCheckHandlerRejectsMultipleAudioSources(t *testing.T) {
	rt := testRuntime(t, nil)
	svc := NewPronunciationService(rt.cfg, rt.client)
	handler := mcpCheckHandler(svc)
	result, err := handler(context.Background(), call(map[string]any{
		"audio_path":   "a.wav",
		"audio_base64": "YQ==",
	}))
	if err != nil {
		t.Fatalf("check handler transport error: %v", err)
	}
	if !result.IsError || !strings.Contains(resultText(t, result), "provide only one") {
		t.Fatalf("expected validation error, got %s", resultText(t, result))
	}
}

func TestContentTypeForAudioSource(t *testing.T) {
	cases := map[string]string{
		"recording.wav":  "audio/wav",
		"recording.WAVE": "audio/wav",
		"recording.flac": "audio/flac",
		"recording.mp3":  "audio/mpeg",
		"recording.m4a":  "audio/m4a",
		"recording.aac":  "audio/aac",
		"recording.mp4":  "audio/mp4",
		"recording.bin":  "",
		"audio_base64":   "application/octet-stream",
	}
	for source, want := range cases {
		if got := contentTypeForAudioSource(source); got != want {
			t.Fatalf("contentTypeForAudioSource(%q) = %q, want %q", source, got, want)
		}
	}
}

func TestExtractTranscriptSupportsArrayResponses(t *testing.T) {
	raw := []any{map[string]any{"text": "first result"}}
	if got := extractTranscript(raw); got != "first result" {
		t.Fatalf("extractTranscript = %q", got)
	}
}

func testRuntime(t *testing.T, api *httptest.Server) *Runtime {
	t.Helper()
	modelURL := DefaultModelURL
	client := &http.Client{Timeout: time.Second}
	if api != nil {
		modelURL = api.URL
		client = api.Client()
	}
	cfg := Config{
		Version:            "test",
		ModelURL:           modelURL,
		HFToken:            "secret-hf-token",
		MaxAudioBytes:      DefaultMaxAudioBytes,
		HTTPTimeout:        time.Second,
		Workspace:          t.TempDir(),
		CWD:                t.TempDir(),
		AuthUsername:       "teacher",
		AuthPasswordSHA256: sha256Hex("secret-password"),
	}
	return NewRuntime(cfg, client)
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func call(args map[string]any) mcp.CallToolRequest {
	return mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: args}}
}

func decodeResult(t *testing.T, result *mcp.CallToolResult, target any) {
	t.Helper()
	if err := json.Unmarshal([]byte(resultText(t, result)), target); err != nil {
		t.Fatalf("decode result: %v\n%s", err, resultText(t, result))
	}
}

func resultText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if result == nil || len(result.Content) == 0 {
		t.Fatal("expected text result")
	}
	text, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("expected text content, got %T", result.Content[0])
	}
	return text.Text
}

func TestServiceStatus(t *testing.T) {
	rt := testRuntime(t, nil)
	svc := NewPronunciationService(rt.cfg, rt.client)
	data := svc.Status("stdio")
	if data["service"] != "pronunciation" {
		t.Fatalf("service = %q", data["service"])
	}
	if data["transport"] != "stdio" {
		t.Fatalf("transport = %q", data["transport"])
	}
	if data["status"] != "ready" {
		t.Fatalf("status = %q", data["status"])
	}
}

func TestServiceCheckNoAudio(t *testing.T) {
	rt := testRuntime(t, nil)
	svc := NewPronunciationService(rt.cfg, rt.client)
	result := svc.Check(context.Background(), PronunciationCheckRequest{})
	if result.Error == nil {
		t.Fatal("expected error for empty request")
	}
	if !strings.Contains(result.Error.Error(), "provide audio_path") {
		t.Fatalf("unexpected error: %v", result.Error)
	}
}

func TestServiceCheckBothAudioSources(t *testing.T) {
	rt := testRuntime(t, nil)
	svc := NewPronunciationService(rt.cfg, rt.client)
	result := svc.Check(context.Background(), PronunciationCheckRequest{
		AudioPath:   "a.wav",
		AudioBase64: "YQ==",
	})
	if result.Error == nil {
		t.Fatal("expected error for both sources")
	}
	if !strings.Contains(result.Error.Error(), "provide only one") {
		t.Fatalf("unexpected error: %v", result.Error)
	}
}

func TestServiceCheckAudioTooLarge(t *testing.T) {
	rt := testRuntime(t, nil)
	rt.cfg.MaxAudioBytes = 4
	svc := NewPronunciationService(rt.cfg, rt.client)
	result := svc.Check(context.Background(), PronunciationCheckRequest{
		AudioBase64: base64.StdEncoding.EncodeToString([]byte("this is too large for the limit")),
	})
	if result.Error == nil {
		t.Fatal("expected error for oversized audio")
	}
	if result.ErrorCode != "AUDIO_TOO_LARGE" {
		t.Fatalf("error_code = %q", result.ErrorCode)
	}
}

func TestServiceCheckNoAssessmentURL(t *testing.T) {
	rt := testRuntime(t, nil)
	// ModelURL not ending in /transcribe means assessmentURL() returns "".
	rt.cfg.ModelURL = "http://localhost:99999/transcribe-bogus"
	rt.cfg.AssessmentURL = ""
	svc := NewPronunciationService(rt.cfg, rt.client)
	result := svc.Check(context.Background(), PronunciationCheckRequest{
		AudioBase64:  base64.StdEncoding.EncodeToString([]byte("fake-wav")),
		ExpectedText: "hello",
	})
	if result.Error == nil {
		t.Fatal("expected error for missing assessment URL")
	}
	if !strings.Contains(result.Error.Error(), "ASSESSMENT_URL") {
		t.Fatalf("unexpected error: %v", result.Error)
	}
}

func TestHTTPStatusEndpoint(t *testing.T) {
	rt := testRuntime(t, nil)
	h := http.HandlerFunc(rt.httpStatusHandler)
	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	req.SetBasicAuth("teacher", "secret-password")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status code = %d, body = %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "secret-hf-token") {
		t.Fatalf("status leaked token: %s", w.Body.String())
	}
	var payload toolResponse
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !payload.Success || payload.Data["transport"] != "http" {
		t.Fatalf("unexpected status payload: %+v", payload)
	}
	for _, forbidden := range []string{"model", "model_url", "local_api_url", "model_dir", "workspace", "cwd", "has_hf_api_token", "http_host", "http_port", "endpoints"} {
		if _, ok := payload.Data[forbidden]; ok {
			t.Fatalf("HTTP status exposed internal field %q: %+v", forbidden, payload.Data)
		}
	}
}

func TestHTTPCheckEndpointPostsAudioAndReturnsAssessment(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/assess" {
			t.Fatalf("path = %s, want /assess", r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("Content-Type = %q, want application/json", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"score":75,"recognized_text":"hello taste code","expected_text":"hello taste code today"}`))
	}))
	defer api.Close()
	rt := testRuntime(t, api)
	rt.cfg.ModelURL = api.URL + "/transcribe"
	rt.cfg.AssessmentURL = api.URL + "/assess"
	rt.client = NewPronunciationClient(rt.cfg.ModelURL, rt.cfg.HFToken, api.Client())
	rt.svc = NewPronunciationService(rt.cfg, rt.client)
	body := strings.NewReader(`{"audio_base64":"` + base64.StdEncoding.EncodeToString([]byte("fake-wav")) + `","content_type":"audio/wav","expected_text":"hello taste code today"}`)
	req := httptest.NewRequest(http.MethodPost, "/check", body)
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth("teacher", "secret-password")
	w := httptest.NewRecorder()
	rt.httpCheckHandler(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status code = %d, body = %s", w.Code, w.Body.String())
	}
	var payload toolResponse
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode check: %v", err)
	}
	if !payload.Success {
		t.Fatalf("expected success: %+v body=%s", payload, w.Body.String())
	}
	assessment := payload.Data["assessment"].(map[string]any)
	if got := int(assessment["score"].(float64)); got != 75 {
		t.Fatalf("score = %d, want 75", got)
	}
}

func TestHTTPProtectedEndpointsRequireAuth(t *testing.T) {
	rt := testRuntime(t, nil)
	for _, tc := range []struct {
		name   string
		h      http.HandlerFunc
		method string
		path   string
		body   string
	}{
		{name: "status", h: rt.httpStatusHandler, method: http.MethodGet, path: "/status"},
		{name: "check", h: rt.httpCheckHandler, method: http.MethodPost, path: "/check", body: `{"audio_base64":"YQ=="}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			w := httptest.NewRecorder()
			tc.h.ServeHTTP(w, req)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status code = %d, body = %s", w.Code, w.Body.String())
			}
			if strings.Contains(strings.ToLower(w.Body.String()), "secret-password") || strings.Contains(w.Body.String(), rt.cfg.AuthPasswordSHA256) {
				t.Fatalf("auth response leaked credential material: %s", w.Body.String())
			}
		})
	}
}

func TestHTTPProtectedEndpointsRequireConfiguredAuth(t *testing.T) {
	rt := testRuntime(t, nil)
	rt.cfg.AuthPasswordSHA256 = ""
	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	req.SetBasicAuth("teacher", "secret-password")
	w := httptest.NewRecorder()
	rt.httpStatusHandler(w, req)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status code = %d, body = %s", w.Code, w.Body.String())
	}
}

func TestHTTPCheckRejectsAudioPathByDefault(t *testing.T) {
	rt := testRuntime(t, nil)
	body := strings.NewReader(`{"audio_path":"/etc/passwd","expected_text":"hello"}`)
	req := httptest.NewRequest(http.MethodPost, "/check", body)
	req.SetBasicAuth("teacher", "secret-password")
	w := httptest.NewRecorder()
	rt.httpCheckHandler(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status code = %d, body = %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "AUDIO_PATH_DISABLED") {
		t.Fatalf("expected disabled audio path error, got %s", w.Body.String())
	}
}

func TestHTTPGuardRejectsHostileOrigin(t *testing.T) {
	rt := testRuntime(t, nil)
	rt.cfg.HTTPAllowedOrigins = []string{"https://teacher.example"}
	h := rt.withHTTPGuards(http.HandlerFunc(rt.httpStatusHandler), true)
	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.SetBasicAuth("teacher", "secret-password")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status code = %d, body = %s", w.Code, w.Body.String())
	}
}

func TestHTTPGuardSetsSecurityHeaders(t *testing.T) {
	rt := testRuntime(t, nil)
	h := rt.withHTTPGuards(http.HandlerFunc(rt.httpStatusHandler), true)
	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	req.SetBasicAuth("teacher", "secret-password")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status code = %d, body = %s", w.Code, w.Body.String())
	}
	for name, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "no-referrer",
	} {
		if got := w.Header().Get(name); got != want {
			t.Fatalf("%s = %q, want %q", name, got, want)
		}
	}
	if got := w.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") {
		t.Fatalf("missing strict CSP, got %q", got)
	}
}

func TestHTTPUIRequiresAuthAndBlocksTraversal(t *testing.T) {
	rt := testRuntime(t, nil)
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/index.html", []byte("ok"), 0o600); err != nil {
		t.Fatalf("write index: %v", err)
	}
	rt.cfg.HTTPUIDir = dir
	h := rt.withHTTPGuards(rt.httpUIHandler(), false)

	unauth := httptest.NewRequest(http.MethodGet, "/", nil)
	unauthW := httptest.NewRecorder()
	h.ServeHTTP(unauthW, unauth)
	if unauthW.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status code = %d, body = %s", unauthW.Code, unauthW.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/../../../../etc/passwd", nil)
	req.SetBasicAuth("teacher", "secret-password")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Body.String() != "ok" {
		t.Fatalf("traversal request should fall back safely to SPA index; code=%d body=%q", w.Code, w.Body.String())
	}
}
