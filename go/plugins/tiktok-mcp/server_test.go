// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestOAuthInitReturnsAuthURL(t *testing.T) {
	rt := testRuntime(t, nil)
	result, err := rt.oauthInitHandler(context.Background(), call(map[string]any{"state": "fixed-state", "scopes": []any{"user.info.basic", "video.list"}}))
	if err != nil {
		t.Fatalf("oauthInitHandler returned error: %v", err)
	}
	var payload toolResponse
	decodeResult(t, result, &payload)
	if !payload.Success {
		t.Fatalf("expected success: %+v", payload)
	}
	authURL, _ := payload.Data["authorization_url"].(string)
	for _, want := range []string{"client_key=test-client-key", "state=fixed-state", "code_challenge_method=S256", "scope=user.info.basic%2Cvideo.list"} {
		if !strings.Contains(authURL, want) {
			t.Fatalf("authorization_url missing %q: %s", want, authURL)
		}
	}
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse authorization_url: %v", err)
	}
	if got := parsed.Query().Get("redirect_uri"); got != rt.cfg.RedirectURI {
		t.Fatalf("redirect_uri = %q, want %q", got, rt.cfg.RedirectURI)
	}
	if payload.Data["redirect_uri"] != rt.cfg.RedirectURI {
		t.Fatalf("response redirect_uri = %#v, want %q", payload.Data["redirect_uri"], rt.cfg.RedirectURI)
	}
	if strings.Contains(resultText(t, result), "access_token") {
		t.Fatalf("oauth init should not include token material: %s", resultText(t, result))
	}
}

func TestTokenStatusWithoutTokens(t *testing.T) {
	rt := testRuntime(t, nil)
	result, err := rt.tokenStatusHandler(context.Background(), call(nil))
	if err != nil {
		t.Fatalf("tokenStatusHandler returned error: %v", err)
	}
	var payload toolResponse
	decodeResult(t, result, &payload)
	if !payload.Success || payload.Data["authenticated"] != false {
		t.Fatalf("expected unauthenticated success payload: %+v", payload)
	}
}

func TestExchangeCodeStoresTokensAndStatusRedactsValues(t *testing.T) {
	var sawVerifier bool
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/oauth/token/" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.Form.Get("code_verifier") == "" {
			t.Fatalf("expected code_verifier in exchange body: %+v", r.Form)
		}
		if r.Form.Get("grant_type") != "authorization_code" {
			t.Fatalf("grant_type = %q, want authorization_code", r.Form.Get("grant_type"))
		}
		if r.Form.Get("redirect_uri") != "http://127.0.0.1:8765/api/oauth/tiktok/callback" {
			t.Fatalf("redirect_uri = %q", r.Form.Get("redirect_uri"))
		}
		if r.Form.Get("client_secret") != "test-client-secret" {
			t.Fatalf("expected client_secret in exchange body")
		}
		sawVerifier = true
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"secret-access","refresh_token":"secret-refresh","expires_in":3600,"scope":"user.info.basic,video.list","open_id":"open123"}`))
	}))
	defer api.Close()

	rt := testRuntime(t, api)
	if _, err := rt.oauthInitHandler(context.Background(), call(map[string]any{"state": "state-1"})); err != nil {
		t.Fatalf("oauth init: %v", err)
	}
	result, err := rt.exchangeCodeHandler(context.Background(), call(map[string]any{"code": "code-1", "state": "state-1"}))
	if err != nil {
		t.Fatalf("exchangeCodeHandler returned error: %v", err)
	}
	if !sawVerifier {
		t.Fatal("test server did not observe PKCE verifier")
	}
	text := resultText(t, result)
	if strings.Contains(text, "secret-access") || strings.Contains(text, "secret-refresh") {
		t.Fatalf("exchange response leaked tokens: %s", text)
	}

	status, err := rt.tokenStatusHandler(context.Background(), call(nil))
	if err != nil {
		t.Fatalf("token status: %v", err)
	}
	statusText := resultText(t, status)
	if strings.Contains(statusText, "secret-access") || strings.Contains(statusText, "secret-refresh") {
		t.Fatalf("status response leaked tokens: %s", statusText)
	}
	if !strings.Contains(statusText, "open123") {
		t.Fatalf("status response missing open_id: %s", statusText)
	}
}

func TestExchangeCodeUsesPersistedPKCEVerifierAfterRestart(t *testing.T) {
	var sawVerifier bool
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/oauth/token/" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.Form.Get("code_verifier") == "" {
			t.Fatalf("expected persisted code_verifier in exchange body: %+v", r.Form)
		}
		sawVerifier = true
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"secret-access","refresh_token":"secret-refresh","expires_in":3600,"scope":"user.info.basic","open_id":"open123"}`))
	}))
	defer api.Close()

	rt := testRuntime(t, api)
	if _, err := rt.oauthInitHandler(context.Background(), call(map[string]any{"state": "state-restart"})); err != nil {
		t.Fatalf("oauth init: %v", err)
	}
	restarted := NewRuntime(rt.cfg, api.Client())
	result, err := restarted.exchangeCodeHandler(context.Background(), call(map[string]any{"code": "code-1", "state": "state-restart"}))
	if err != nil {
		t.Fatalf("exchange after restart returned error: %v", err)
	}
	if !sawVerifier {
		t.Fatal("test server did not observe persisted PKCE verifier")
	}
	if strings.Contains(resultText(t, result), "secret-access") {
		t.Fatalf("exchange response leaked tokens: %s", resultText(t, result))
	}
}

func TestDisplayRequiresAuthentication(t *testing.T) {
	rt := testRuntime(t, nil)
	result, err := rt.displayQueryVideosHandler(context.Background(), call(map[string]any{"video_ids": []any{"video-1"}}))
	if err != nil {
		t.Fatalf("displayQueryVideosHandler returned transport error: %v", err)
	}
	if !result.IsError || !strings.Contains(resultText(t, result), "NOT_AUTHENTICATED") {
		t.Fatalf("expected NOT_AUTHENTICATED tool error, got %s", resultText(t, result))
	}
}

func TestAuthedToolsUseStoredTokens(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/video/query/" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("fields"); !strings.Contains(got, "id") {
			t.Fatalf("fields query missing id: %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret-access" {
			t.Fatalf("Authorization header = %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		filters, _ := body["filters"].(map[string]any)
		videoIDs, _ := filters["video_ids"].([]any)
		if len(videoIDs) != 1 || videoIDs[0] != "video-1" {
			t.Fatalf("video_ids = %#v", filters["video_ids"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"videos":[]},"error":{"code":"ok","message":""}}`))
	}))
	defer api.Close()

	rt := testRuntime(t, api)
	if err := rt.store.Save(OAuthTokens{AccessToken: "secret-access", RefreshToken: "secret-refresh", ExpiresIn: 3600, Scope: []string{"video.list"}}, rt.cfg.ClientKey); err != nil {
		t.Fatalf("save tokens: %v", err)
	}
	result, err := rt.displayQueryVideosHandler(context.Background(), call(map[string]any{"video_ids": []any{"video-1"}}))
	if err != nil {
		t.Fatalf("displayQueryVideosHandler returned error: %v", err)
	}
	var payload toolResponse
	decodeResult(t, result, &payload)
	if !payload.Success {
		t.Fatalf("expected authenticated tool success: %s", resultText(t, result))
	}
}

func TestLoginGetUserInfoUsesGetWithFields(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/user/info/" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if got := r.URL.Query().Get("fields"); !strings.Contains(got, "open_id") || !strings.Contains(got, "display_name") {
			t.Fatalf("fields query = %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret-access" {
			t.Fatalf("Authorization header = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"user":{"open_id":"open123","display_name":"TasteCode"}},"error":{"code":"ok","message":""}}`))
	}))
	defer api.Close()

	rt := testRuntime(t, api)
	if err := rt.store.Save(OAuthTokens{AccessToken: "secret-access", RefreshToken: "secret-refresh", ExpiresIn: 3600, Scope: []string{"user.info.basic"}}, rt.cfg.ClientKey); err != nil {
		t.Fatalf("save tokens: %v", err)
	}
	result, err := rt.loginGetUserInfoHandler(context.Background(), call(map[string]any{"fields": []any{"open_id", "display_name"}}))
	if err != nil {
		t.Fatalf("loginGetUserInfoHandler returned error: %v", err)
	}
	var payload toolResponse
	decodeResult(t, result, &payload)
	if !payload.Success {
		t.Fatalf("expected user info success: %s", resultText(t, result))
	}
}

func TestDisplayListVideosSendsFieldsQuery(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/video/list/" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("fields"); !strings.Contains(got, "id") || !strings.Contains(got, "title") {
			t.Fatalf("fields query = %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if _, ok := body["open_id"]; ok {
			t.Fatalf("video/list body should not send open_id: %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"videos":[]},"error":{"code":"ok","message":""}}`))
	}))
	defer api.Close()

	rt := testRuntime(t, api)
	if err := rt.store.Save(OAuthTokens{AccessToken: "secret-access", RefreshToken: "secret-refresh", ExpiresIn: 3600, Scope: []string{"video.list"}}, rt.cfg.ClientKey); err != nil {
		t.Fatalf("save tokens: %v", err)
	}
	result, err := rt.displayListVideosHandler(context.Background(), call(map[string]any{"max_count": 1, "fields": []any{"id", "title"}}))
	if err != nil {
		t.Fatalf("displayListVideosHandler returned error: %v", err)
	}
	var payload toolResponse
	decodeResult(t, result, &payload)
	if !payload.Success {
		t.Fatalf("expected list videos success: %s", resultText(t, result))
	}
}

func testRuntime(t *testing.T, api *httptest.Server) *Runtime {
	t.Helper()
	apiBase := "https://open.tiktokapis.com"
	client := &http.Client{Timeout: time.Second}
	if api != nil {
		apiBase = api.URL
		client = api.Client()
	}
	cfg := Config{
		Version:      "test",
		ClientKey:    "test-client-key",
		ClientSecret: "test-client-secret",
		RedirectURI:  DefaultRedirectURI,
		AuthBaseURL:  DefaultAuthBaseURL,
		APIBaseURL:   apiBase,
		TokenDir:     t.TempDir(),
		HTTPTimeout:  time.Second,
	}
	return NewRuntime(cfg, client)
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
