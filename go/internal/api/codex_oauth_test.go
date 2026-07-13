// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// TestReadCodexOAuthAccessTokenFileReturnsValidTokenWithoutRefresh verifies the behavior
// covered by read codex o auth access token file returns valid token without refresh.
func TestReadCodexOAuthAccessTokenFileReturnsValidTokenWithoutRefresh(t *testing.T) {
	token := testCodexJWT(time.Now().Add(time.Hour), "acct_valid")
	path := filepath.Join(t.TempDir(), "auth.json")
	if err := os.WriteFile(path, []byte(fmt.Sprintf(`{"auth_mode":"chatgpt","tokens":{"access_token":%q,"refresh_token":"refresh"}}`, token)), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := readCodexOAuthAccessTokenFile(path); got != token {
		t.Fatalf("token = %q, want existing valid token", got)
	}
}

// TestReadCodexOAuthAccessTokenFileRefreshesExpiredTokenAndPersists verifies the behavior
// covered by read codex o auth access token file refreshes expired token and persists.
func TestReadCodexOAuthAccessTokenFileRefreshesExpiredTokenAndPersists(t *testing.T) {
	expired := testCodexJWT(time.Now().Add(-time.Hour), "acct_old")
	refreshed := testCodexJWT(time.Now().Add(time.Hour), "acct_new")
	path := filepath.Join(t.TempDir(), "auth.json")
	authJSON := fmt.Sprintf(`{
		"auth_mode": "chatgpt",
		"kept": true,
		"tokens": {
			"access_token": %q,
			"refresh_token": "refresh-old",
			"custom": "preserve"
		}
	}`, expired)
	if err := os.WriteFile(path, []byte(authJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		bodyBytes := readRequestBody(t, r)
		form, err := url.ParseQuery(string(bodyBytes))
		if err != nil {
			t.Fatalf("parse form: %v", err)
		}
		if form.Get("grant_type") != "refresh_token" || form.Get("refresh_token") != "refresh-old" || form.Get("client_id") != openAICodexOAuthClientID {
			t.Fatalf("unexpected refresh form: %s", string(bodyBytes))
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"access_token":%q,"refresh_token":"refresh-new","expires_in":3600}`, refreshed)
	}))
	defer tokenServer.Close()
	withCodexOAuthTokenServer(t, tokenServer)

	if got := readCodexOAuthAccessTokenFile(path); got != refreshed {
		t.Fatalf("token = %q, want refreshed token", got)
	}

	var root map[string]interface{}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatalf("unmarshal persisted auth: %v", err)
	}
	tokens := root["tokens"].(map[string]interface{})
	if tokens["access_token"] != refreshed || tokens["refresh_token"] != "refresh-new" {
		t.Fatalf("persisted tokens = %#v, want refreshed token pair", tokens)
	}
	if tokens["account_id"] != "acct_new" {
		t.Fatalf("account_id = %v, want acct_new", tokens["account_id"])
	}
	if tokens["custom"] != "preserve" || root["kept"] != true {
		t.Fatalf("refresh should preserve unrelated fields: %#v", root)
	}
}

// TestReadCodexOAuthAccessTokenFileReturnsEmptyWhenExpiredWithoutRefresh verifies the behavior
// covered by read codex o auth access token file returns empty when expired without refresh.
func TestReadCodexOAuthAccessTokenFileReturnsEmptyWhenExpiredWithoutRefresh(t *testing.T) {
	expired := testCodexJWT(time.Now().Add(-time.Hour), "acct_old")
	path := filepath.Join(t.TempDir(), "auth.json")
	if err := os.WriteFile(path, []byte(fmt.Sprintf(`{"tokens":{"access_token":%q}}`, expired)), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := readCodexOAuthAccessTokenFile(path); got != "" {
		t.Fatalf("token = %q, want empty for expired token without refresh", got)
	}
}

// TestBuildCodexOAuthAuthorizeURLIncludesReferenceParams verifies the behavior covered by
// build codex o auth authorize url includes reference params.
func TestBuildCodexOAuthAuthorizeURLIncludesReferenceParams(t *testing.T) {
	authURL := buildCodexOAuthAuthorizeURL("challenge", "state", "tastecode")
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse auth URL: %v", err)
	}
	values := parsed.Query()
	wants := map[string]string{
		"response_type":              "code",
		"client_id":                  openAICodexOAuthClientID,
		"redirect_uri":               openAICodexOAuthRedirectURI,
		"scope":                      openAICodexOAuthScope,
		"code_challenge":             "challenge",
		"code_challenge_method":      "S256",
		"state":                      "state",
		"id_token_add_organizations": "true",
		"codex_cli_simplified_flow":  "true",
		"originator":                 "tastecode",
	}
	for key, want := range wants {
		if got := values.Get(key); got != want {
			t.Fatalf("%s = %q, want %q in %s", key, got, want, authURL)
		}
	}
}

// TestLoginCodexOAuthManualFallbackSavesAuthFile verifies the behavior covered by login codex
// o auth manual fallback saves auth file.
func TestLoginCodexOAuthManualFallbackSavesAuthFile(t *testing.T) {
	access := testCodexJWT(time.Now().Add(time.Hour), "acct_login")
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes := readRequestBody(t, r)
		form, err := url.ParseQuery(string(bodyBytes))
		if err != nil {
			t.Fatalf("parse form: %v", err)
		}
		if form.Get("grant_type") != "authorization_code" || form.Get("code") != "code-login" || form.Get("client_id") != openAICodexOAuthClientID || form.Get("redirect_uri") != openAICodexOAuthRedirectURI || form.Get("code_verifier") == "" {
			t.Fatalf("unexpected exchange form: %s", string(bodyBytes))
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"access_token":%q,"refresh_token":"refresh-login","expires_in":3600}`, access)
	}))
	defer tokenServer.Close()
	withCodexOAuthTokenServer(t, tokenServer)

	path := filepath.Join(t.TempDir(), "auth.json")
	var authURL string
	result, err := LoginCodexOAuth(context.Background(), CodexOAuthLoginOptions{
		TokenPath:           path,
		Originator:          "tastecode-test",
		ManualFallbackDelay: time.Millisecond,
		OnAuthURL:           func(url string) { authURL = url },
		Prompt:              func(string) (string, error) { return "code-login", nil },
	})
	if err != nil {
		t.Fatalf("LoginCodexOAuth error: %v", err)
	}
	if result.TokenPath != path || result.AccountID != "acct_login" {
		t.Fatalf("result = %#v, want saved acct_login", result)
	}
	if !strings.Contains(authURL, "originator=tastecode-test") {
		t.Fatalf("auth URL missing originator: %s", authURL)
	}
	if got := readCodexOAuthAccessTokenFile(path); got != access {
		t.Fatalf("saved token = %q, want login access token", got)
	}
}

// TestClientCheckHealthRefreshesCodexOAuthFromCodexHome verifies the behavior covered by
// client check health refreshes codex o auth from codex home.
func TestClientCheckHealthRefreshesCodexOAuthFromCodexHome(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_AUTH_TOKEN", "")
	t.Setenv("OPENAI_BASE_URL", "")
	codexHome := filepath.Join(t.TempDir(), ".codex")
	t.Setenv("CODEX_HOME", codexHome)
	if err := os.MkdirAll(codexHome, 0o755); err != nil {
		t.Fatal(err)
	}
	expired := testCodexJWT(time.Now().Add(-time.Hour), "acct_old")
	refreshed := testCodexJWT(time.Now().Add(time.Hour), "acct_new")
	if err := os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(fmt.Sprintf(`{"auth_mode":"chatgpt","tokens":{"access_token":%q,"refresh_token":"refresh-old"}}`, expired)), 0o600); err != nil {
		t.Fatal(err)
	}

	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"access_token":%q,"refresh_token":"refresh-new","expires_in":3600}`, refreshed)
	}))
	defer tokenServer.Close()
	withCodexOAuthTokenServer(t, tokenServer)

	var gotAuth string
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"data":[]}`))
	}))
	defer apiServer.Close()

	provider := config.ProviderOpenAI.String()
	model := "gpt-5.5"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			BaseURL:         &apiServer.URL,
			Auth:            "oauth",
			OAuthProvider:   "codex",
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if err := client.CheckHealth(nil); err != nil {
		t.Fatalf("CheckHealth error: %v", err)
	}
	if gotAuth != "Bearer "+refreshed {
		t.Fatalf("Authorization = %q, want refreshed Codex bearer", gotAuth)
	}
}

// withCodexOAuthTokenServer implements the with codex o auth token server operation.
func withCodexOAuthTokenServer(t *testing.T, server *httptest.Server) {
	t.Helper()
	oldURL := openAICodexOAuthTokenURL
	oldClient := openAICodexOAuthHTTPClient
	openAICodexOAuthTokenURL = server.URL
	openAICodexOAuthHTTPClient = server.Client()
	t.Cleanup(func() {
		openAICodexOAuthTokenURL = oldURL
		openAICodexOAuthHTTPClient = oldClient
	})
}

// readRequestBody implements the read request body operation.
func readRequestBody(t *testing.T, r *http.Request) []byte {
	t.Helper()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("read request body: %v", err)
	}
	return body
}

// testCodexJWT implements the test codex jwt operation.
func testCodexJWT(exp time.Time, accountID string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	claims, _ := json.Marshal(map[string]interface{}{
		"exp": exp.Unix(),
		openAICodexOAuthJWTClaimPath: map[string]string{
			"chatgpt_account_id": accountID,
		},
	})
	payload := base64.RawURLEncoding.EncodeToString(claims)
	return strings.Join([]string{header, payload, "sig"}, ".")
}
