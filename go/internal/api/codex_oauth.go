// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	openAICodexOAuthClientID        = "app_EMoamEEZ73f0CkXaXp7hrann"
	openAICodexOAuthAuthorizeURL    = "https://auth.openai.com/oauth/authorize"
	openAICodexOAuthDefaultTokenURL = "https://auth.openai.com/oauth/token"
	openAICodexOAuthRedirectURI     = "http://localhost:1455/auth/callback"
	openAICodexOAuthScope           = "openid profile email offline_access"
	openAICodexOAuthJWTClaimPath    = "https://api.openai.com/auth"
)

var (
	openAICodexOAuthTokenURL   = openAICodexOAuthDefaultTokenURL
	openAICodexOAuthHTTPClient = newSharedHTTPClient()
)

type codexOAuthCredentials struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
	AccountID    string
}

type CodexOAuthLoginOptions struct {
	TokenPath           string
	Originator          string
	ManualFallbackDelay time.Duration
	OnAuthURL           func(string)
	OpenURL             func(string) error
	Prompt              func(string) (string, error)
}

type CodexOAuthLoginResult struct {
	TokenPath string
	AccountID string
	ExpiresAt time.Time
}

type CodexOAuthFileStatus struct {
	Path            string    `json:"path"`
	Exists          bool      `json:"exists"`
	Valid           bool      `json:"valid"`
	Expired         bool      `json:"expired"`
	HasRefreshToken bool      `json:"hasRefreshToken"`
	AccountID       string    `json:"accountId,omitempty"`
	ExpiresAt       time.Time `json:"expiresAt,omitempty"`
}

// CodexOAuthDefaultTokenPath implements the codex o auth default token path operation.
func CodexOAuthDefaultTokenPath() string {
	if codexHome := strings.TrimSpace(os.Getenv("CODEX_HOME")); codexHome != "" {
		return filepath.Join(expandHome(codexHome), "auth.json")
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, ".codex", "auth.json")
	}
	return filepath.Join(".codex", "auth.json")
}

// CodexOAuthStatus implements the codex o auth status operation.
func CodexOAuthStatus(path string) CodexOAuthFileStatus {
	path = resolveCodexOAuthTokenPath(path)
	status := CodexOAuthFileStatus{Path: path}
	if _, err := os.Stat(path); err != nil {
		return status
	}
	status.Exists = true
	creds, err := readCodexOAuthCredentialsFile(path)
	if err != nil {
		return status
	}
	status.Valid = validCodexOAuthCredentials(creds)
	status.HasRefreshToken = strings.TrimSpace(creds.RefreshToken) != ""
	status.AccountID = creds.AccountID
	status.ExpiresAt = codexOAuthExpiry(creds)
	if !status.ExpiresAt.IsZero() {
		status.Expired = time.Now().After(status.ExpiresAt.Add(-30 * time.Second))
	}
	return status
}

// RefreshCodexOAuthTokenFile implements the refresh codex o auth token file operation.
func RefreshCodexOAuthTokenFile(path string) (CodexOAuthFileStatus, error) {
	path = resolveCodexOAuthTokenPath(path)
	creds, err := readCodexOAuthCredentialsFile(path)
	if err != nil {
		return CodexOAuthFileStatus{Path: path}, err
	}
	if strings.TrimSpace(creds.RefreshToken) == "" {
		return CodexOAuthFileStatus{Path: path, Exists: true}, fmt.Errorf("Codex OAuth auth file has no refresh token")
	}
	refreshed, err := refreshCodexOAuthAccessToken(creds.RefreshToken)
	if err != nil {
		return CodexOAuthFileStatus{Path: path, Exists: true}, err
	}
	if refreshed.RefreshToken == "" {
		refreshed.RefreshToken = creds.RefreshToken
	}
	if refreshed.AccountID == "" {
		refreshed.AccountID = creds.AccountID
	}
	if err := writeCodexOAuthCredentialsFile(path, refreshed); err != nil {
		return CodexOAuthFileStatus{Path: path, Exists: true}, err
	}
	return CodexOAuthStatus(path), nil
}

// LoginCodexOAuth implements the login codex o auth operation.
func LoginCodexOAuth(ctx context.Context, opts CodexOAuthLoginOptions) (CodexOAuthLoginResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	tokenPath := resolveCodexOAuthTokenPath(opts.TokenPath)
	originator := strings.TrimSpace(opts.Originator)
	if originator == "" {
		originator = "tastecode"
	}
	delay := opts.ManualFallbackDelay
	if delay <= 0 {
		delay = 15 * time.Second
	}

	pkce, err := newCodexOAuthPKCE()
	if err != nil {
		return CodexOAuthLoginResult{}, err
	}
	state, err := newCodexOAuthState()
	if err != nil {
		return CodexOAuthLoginResult{}, err
	}
	callbackCh, closeCallback, callbackErr := startCodexOAuthCallbackServer(state)
	if closeCallback != nil {
		defer closeCallback()
	}

	authURL := buildCodexOAuthAuthorizeURL(pkce.Challenge, state, originator)
	if opts.OnAuthURL != nil {
		opts.OnAuthURL(authURL)
	}
	if opts.OpenURL != nil {
		_ = opts.OpenURL(authURL)
	}

	code, err := waitForCodexOAuthCode(ctx, callbackCh, callbackErr, delay, state, opts.Prompt)
	if err != nil {
		return CodexOAuthLoginResult{}, err
	}
	creds, err := exchangeCodexOAuthAuthorizationCode(code, pkce.Verifier)
	if err != nil {
		return CodexOAuthLoginResult{}, err
	}
	if creds.AccountID == "" {
		return CodexOAuthLoginResult{}, fmt.Errorf("Codex OAuth token did not include a ChatGPT account id")
	}
	if err := writeCodexOAuthCredentialsFile(tokenPath, creds); err != nil {
		return CodexOAuthLoginResult{}, err
	}
	return CodexOAuthLoginResult{TokenPath: tokenPath, AccountID: creds.AccountID, ExpiresAt: codexOAuthExpiry(creds)}, nil
}

// readCodexOAuthAccessTokenFile implements the read codex o auth access token file operation.
func readCodexOAuthAccessTokenFile(path string) string {
	creds, err := readCodexOAuthCredentialsFile(path)
	if err != nil {
		return ""
	}
	if validCodexOAuthCredentials(creds) {
		return creds.AccessToken
	}
	if strings.TrimSpace(creds.RefreshToken) == "" {
		return ""
	}
	refreshed, err := refreshCodexOAuthAccessToken(creds.RefreshToken)
	if err != nil || !validCodexOAuthCredentials(refreshed) {
		return ""
	}
	if refreshed.RefreshToken == "" {
		refreshed.RefreshToken = creds.RefreshToken
	}
	if refreshed.AccountID == "" {
		refreshed.AccountID = creds.AccountID
	}
	_ = writeCodexOAuthCredentialsFile(path, refreshed)
	return refreshed.AccessToken
}

// readCodexOAuthAccountIDFile implements the read codex o auth account id file operation.
func readCodexOAuthAccountIDFile(path string) string {
	creds, err := readCodexOAuthCredentialsFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(creds.AccountID)
}

// readCodexOAuthCredentialsFile implements the read codex o auth credentials file operation.
func readCodexOAuthCredentialsFile(path string) (codexOAuthCredentials, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return codexOAuthCredentials{}, fmt.Errorf("empty OAuth token path")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return codexOAuthCredentials{}, err
	}
	var root map[string]interface{}
	if err := json.Unmarshal(data, &root); err != nil {
		return codexOAuthCredentials{}, err
	}
	return codexOAuthCredentialsFromMap(root), nil
}

// codexOAuthCredentialsFromMap implements the codex o auth credentials from map operation.
func codexOAuthCredentialsFromMap(root map[string]interface{}) codexOAuthCredentials {
	access := firstStringAtPath(root,
		[]string{"tokens", "access_token"},
		[]string{"tokens", "accessToken"},
		[]string{"tokens", "access"},
		[]string{"oauth", "access_token"},
		[]string{"oauth", "accessToken"},
		[]string{"oauth", "access"},
		[]string{"access_token"},
		[]string{"accessToken"},
		[]string{"access"},
	)
	refresh := firstStringAtPath(root,
		[]string{"tokens", "refresh_token"},
		[]string{"tokens", "refreshToken"},
		[]string{"tokens", "refresh"},
		[]string{"oauth", "refresh_token"},
		[]string{"oauth", "refreshToken"},
		[]string{"oauth", "refresh"},
		[]string{"refresh_token"},
		[]string{"refreshToken"},
		[]string{"refresh"},
	)
	accountID := firstStringAtPath(root,
		[]string{"tokens", "account_id"},
		[]string{"tokens", "accountId"},
		[]string{"tokens", "account"},
		[]string{"oauth", "account_id"},
		[]string{"oauth", "accountId"},
		[]string{"account_id"},
		[]string{"accountId"},
		[]string{"account"},
	)
	if accountID == "" {
		accountID = codexOAuthAccountID(access)
	}
	return codexOAuthCredentials{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresAt: firstTimeAtPath(root,
			[]string{"tokens", "expires_at"},
			[]string{"tokens", "expiresAt"},
			[]string{"tokens", "expires"},
			[]string{"oauth", "expires_at"},
			[]string{"oauth", "expiresAt"},
			[]string{"oauth", "expires"},
			[]string{"expires_at"},
			[]string{"expiresAt"},
			[]string{"expires"},
		),
		AccountID: accountID,
	}
}

// validCodexOAuthCredentials implements the valid codex o auth credentials operation.
func validCodexOAuthCredentials(creds codexOAuthCredentials) bool {
	token := strings.TrimSpace(creds.AccessToken)
	if token == "" {
		return false
	}
	if exp, ok := jwtExpiry(token); ok {
		return time.Now().Before(exp.Add(-30 * time.Second))
	}
	if !creds.ExpiresAt.IsZero() {
		return time.Now().Before(creds.ExpiresAt.Add(-30 * time.Second))
	}
	return true
}

// refreshCodexOAuthAccessToken implements the refresh codex o auth access token operation.
func refreshCodexOAuthAccessToken(refreshToken string) (codexOAuthCredentials, error) {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return codexOAuthCredentials{}, fmt.Errorf("empty refresh token")
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	form.Set("client_id", openAICodexOAuthClientID)

	req, err := http.NewRequest(http.MethodPost, openAICodexOAuthTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return codexOAuthCredentials{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := openAICodexOAuthHTTPClient.Do(req)
	if err != nil {
		return codexOAuthCredentials{}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return codexOAuthCredentials{}, fmt.Errorf("Codex OAuth refresh failed: HTTP %d", resp.StatusCode)
	}
	var payload struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return codexOAuthCredentials{}, err
	}
	access := strings.TrimSpace(payload.AccessToken)
	if access == "" {
		return codexOAuthCredentials{}, fmt.Errorf("Codex OAuth refresh response missing access_token")
	}
	newRefresh := strings.TrimSpace(payload.RefreshToken)
	if newRefresh == "" {
		newRefresh = refreshToken
	}
	var expiresAt time.Time
	if payload.ExpiresIn > 0 {
		expiresAt = time.Now().Add(time.Duration(payload.ExpiresIn) * time.Second)
	}
	return codexOAuthCredentials{
		AccessToken:  access,
		RefreshToken: newRefresh,
		ExpiresAt:    expiresAt,
		AccountID:    codexOAuthAccountID(access),
	}, nil
}

// writeCodexOAuthCredentialsFile implements the write codex o auth credentials file operation.
func writeCodexOAuthCredentialsFile(path string, creds codexOAuthCredentials) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("empty OAuth token path")
	}
	data, err := os.ReadFile(path)
	root := map[string]interface{}{}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &root); err != nil {
			return err
		}
	}
	mergeCodexOAuthCredentials(root, creds)
	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	mode := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, encoded, mode)
}

// mergeCodexOAuthCredentials implements the merge codex o auth credentials operation.
func mergeCodexOAuthCredentials(root map[string]interface{}, creds codexOAuthCredentials) {
	if root == nil {
		return
	}
	targetKey := "tokens"
	target, _ := root[targetKey].(map[string]interface{})
	if target == nil {
		if oauth, ok := root["oauth"].(map[string]interface{}); ok {
			targetKey = "oauth"
			target = oauth
		}
	}
	if target == nil {
		target = map[string]interface{}{}
		root[targetKey] = target
	}

	setPreferredString(target, creds.AccessToken, []string{"access_token", "accessToken", "access"}, "access_token")
	setPreferredString(target, creds.RefreshToken, []string{"refresh_token", "refreshToken", "refresh"}, "refresh_token")
	if !creds.ExpiresAt.IsZero() {
		setPreferredNumber(target, float64(creds.ExpiresAt.UnixMilli()), []string{"expires", "expiresAt", "expires_at"}, "expires")
	}
	if creds.AccountID != "" {
		setPreferredString(target, creds.AccountID, []string{"account_id", "accountId", "account"}, "account_id")
	}
	if authMode, _ := root["auth_mode"].(string); strings.TrimSpace(authMode) == "" {
		root["auth_mode"] = "chatgpt"
	}
}

// firstStringAtPath implements the first string at path operation.
func firstStringAtPath(root map[string]interface{}, paths ...[]string) string {
	for _, path := range paths {
		if value := stringAtPath(root, path...); value != "" {
			return value
		}
	}
	return ""
}

// firstTimeAtPath implements the first time at path operation.
func firstTimeAtPath(root map[string]interface{}, paths ...[]string) time.Time {
	for _, path := range paths {
		if value, ok := valueAtPath(root, path...); ok {
			if parsed, ok := timeFromOAuthValue(value); ok {
				return parsed
			}
		}
	}
	return time.Time{}
}

// valueAtPath implements the value at path operation.
func valueAtPath(root map[string]interface{}, path ...string) (interface{}, bool) {
	var current interface{} = root
	for _, key := range path {
		obj, ok := current.(map[string]interface{})
		if !ok {
			return nil, false
		}
		current, ok = obj[key]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

// timeFromOAuthValue implements the time from o auth value operation.
func timeFromOAuthValue(value interface{}) (time.Time, bool) {
	switch v := value.(type) {
	case float64:
		return timeFromOAuthNumber(v)
	case int64:
		return timeFromOAuthNumber(float64(v))
	case json.Number:
		n, err := v.Float64()
		if err != nil {
			return time.Time{}, false
		}
		return timeFromOAuthNumber(n)
	case string:
		text := strings.TrimSpace(v)
		if text == "" {
			return time.Time{}, false
		}
		if parsed, err := time.Parse(time.RFC3339, text); err == nil {
			return parsed, true
		}
		var n json.Number = json.Number(text)
		f, err := n.Float64()
		if err != nil {
			return time.Time{}, false
		}
		return timeFromOAuthNumber(f)
	default:
		return time.Time{}, false
	}
}

// timeFromOAuthNumber implements the time from o auth number operation.
func timeFromOAuthNumber(value float64) (time.Time, bool) {
	if value <= 0 {
		return time.Time{}, false
	}
	if value > 10_000_000_000 {
		return time.UnixMilli(int64(value)), true
	}
	return time.Unix(int64(value), 0), true
}

// setPreferredString implements the set preferred string operation.
func setPreferredString(target map[string]interface{}, value string, candidates []string, fallback string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	key := fallback
	for _, candidate := range candidates {
		if _, ok := target[candidate]; ok {
			key = candidate
			break
		}
	}
	target[key] = value
}

// setPreferredNumber implements the set preferred number operation.
func setPreferredNumber(target map[string]interface{}, value float64, candidates []string, fallback string) {
	if value <= 0 {
		return
	}
	key := fallback
	for _, candidate := range candidates {
		if _, ok := target[candidate]; ok {
			key = candidate
			break
		}
	}
	target[key] = value
}

// codexOAuthAccountID implements the codex o auth account id operation.
func codexOAuthAccountID(accessToken string) string {
	payload, ok := decodeJWTMap(accessToken)
	if !ok {
		return ""
	}
	auth, _ := payload[openAICodexOAuthJWTClaimPath].(map[string]interface{})
	if auth == nil {
		return ""
	}
	accountID, _ := auth["chatgpt_account_id"].(string)
	return strings.TrimSpace(accountID)
}

// decodeJWTMap implements the decode jwt map operation.
func decodeJWTMap(token string) (map[string]interface{}, bool) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) < 2 {
		return nil, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		if decoded, decodeErr := base64.RawStdEncoding.DecodeString(parts[1]); decodeErr == nil {
			payload = decoded
		} else {
			return nil, false
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var out map[string]interface{}
	if err := decoder.Decode(&out); err != nil {
		return nil, false
	}
	return out, true
}

type codexOAuthPKCE struct {
	Verifier  string
	Challenge string
}

type codexOAuthCallbackResult struct {
	Code string
	Err  error
}

// resolveCodexOAuthTokenPath implements the resolve codex o auth token path operation.
func resolveCodexOAuthTokenPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return CodexOAuthDefaultTokenPath()
	}
	return expandHome(path)
}

// codexOAuthExpiry implements the codex o auth expiry operation.
func codexOAuthExpiry(creds codexOAuthCredentials) time.Time {
	if exp, ok := jwtExpiry(creds.AccessToken); ok {
		return exp
	}
	return creds.ExpiresAt
}

// newCodexOAuthPKCE implements the new codex o auth pkce operation.
func newCodexOAuthPKCE() (codexOAuthPKCE, error) {
	randomBytes := make([]byte, 32)
	if _, err := rand.Read(randomBytes); err != nil {
		return codexOAuthPKCE{}, err
	}
	verifier := base64.RawURLEncoding.EncodeToString(randomBytes)
	hash := sha256.Sum256([]byte(verifier))
	return codexOAuthPKCE{
		Verifier:  verifier,
		Challenge: base64.RawURLEncoding.EncodeToString(hash[:]),
	}, nil
}

// newCodexOAuthState implements the new codex o auth state operation.
func newCodexOAuthState() (string, error) {
	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(randomBytes), nil
}

// buildCodexOAuthAuthorizeURL implements the build codex o auth authorize url operation.
func buildCodexOAuthAuthorizeURL(challenge, state, originator string) string {
	values := url.Values{}
	values.Set("response_type", "code")
	values.Set("client_id", openAICodexOAuthClientID)
	values.Set("redirect_uri", openAICodexOAuthRedirectURI)
	values.Set("scope", openAICodexOAuthScope)
	values.Set("code_challenge", challenge)
	values.Set("code_challenge_method", "S256")
	values.Set("state", state)
	values.Set("id_token_add_organizations", "true")
	values.Set("codex_cli_simplified_flow", "true")
	values.Set("originator", strings.TrimSpace(originator))
	return openAICodexOAuthAuthorizeURL + "?" + values.Encode()
}

// startCodexOAuthCallbackServer implements the start codex o auth callback server operation.
func startCodexOAuthCallbackServer(state string) (<-chan codexOAuthCallbackResult, func(), error) {
	listener, err := net.Listen("tcp", "127.0.0.1:1455")
	if err != nil {
		return nil, nil, err
	}
	results := make(chan codexOAuthCallbackResult, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/auth/callback", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != state {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("<html><body>State mismatch. Return to TasteCode and retry login.</body></html>"))
			select {
			case results <- codexOAuthCallbackResult{Err: fmt.Errorf("state mismatch")}:
			default:
			}
			return
		}
		code := strings.TrimSpace(r.URL.Query().Get("code"))
		if code == "" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("<html><body>Missing authorization code. Return to TasteCode and retry login.</body></html>"))
			select {
			case results <- codexOAuthCallbackResult{Err: fmt.Errorf("missing authorization code")}:
			default:
			}
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><body>OpenAI authentication completed. You can close this window.</body></html>"))
		select {
		case results <- codexOAuthCallbackResult{Code: code}:
		default:
		}
	})
	server := &http.Server{Handler: mux}
	go func() {
		_ = server.Serve(listener)
	}()
	closeFn := func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}
	return results, closeFn, nil
}

// waitForCodexOAuthCode implements the wait for codex o auth code operation.
func waitForCodexOAuthCode(ctx context.Context, callbackCh <-chan codexOAuthCallbackResult, callbackErr error, delay time.Duration, state string, prompt func(string) (string, error)) (string, error) {
	if callbackCh != nil {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case result := <-callbackCh:
			if result.Err != nil {
				return "", result.Err
			}
			if result.Code != "" {
				return result.Code, nil
			}
		case <-timer.C:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	if prompt == nil {
		if callbackErr != nil {
			return "", fmt.Errorf("Codex OAuth callback unavailable and no manual prompt configured: %w", callbackErr)
		}
		return "", fmt.Errorf("Codex OAuth callback timed out and no manual prompt configured")
	}
	input, err := prompt("Paste the authorization code or full redirect URL: ")
	if err != nil {
		return "", err
	}
	code, returnedState := parseCodexOAuthAuthorizationInput(input)
	if returnedState != "" && returnedState != state {
		return "", fmt.Errorf("state mismatch")
	}
	if code == "" {
		return "", fmt.Errorf("missing authorization code")
	}
	return code, nil
}

// parseCodexOAuthAuthorizationInput implements the parse codex o auth authorization input operation.
func parseCodexOAuthAuthorizationInput(input string) (code string, state string) {
	value := strings.TrimSpace(input)
	if value == "" {
		return "", ""
	}
	if parsed, err := url.Parse(value); err == nil && parsed.Scheme != "" {
		return strings.TrimSpace(parsed.Query().Get("code")), strings.TrimSpace(parsed.Query().Get("state"))
	}
	if strings.Contains(value, "#") {
		parts := strings.SplitN(value, "#", 2)
		return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	}
	if strings.Contains(value, "code=") {
		values, err := url.ParseQuery(value)
		if err == nil {
			return strings.TrimSpace(values.Get("code")), strings.TrimSpace(values.Get("state"))
		}
	}
	return value, ""
}

// exchangeCodexOAuthAuthorizationCode implements the exchange codex o auth authorization code
// operation.
func exchangeCodexOAuthAuthorizationCode(code, verifier string) (codexOAuthCredentials, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", openAICodexOAuthClientID)
	form.Set("code", strings.TrimSpace(code))
	form.Set("code_verifier", verifier)
	form.Set("redirect_uri", openAICodexOAuthRedirectURI)

	req, err := http.NewRequest(http.MethodPost, openAICodexOAuthTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return codexOAuthCredentials{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := openAICodexOAuthHTTPClient.Do(req)
	if err != nil {
		return codexOAuthCredentials{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return codexOAuthCredentials{}, fmt.Errorf("Codex OAuth token exchange failed: HTTP %d", resp.StatusCode)
	}
	var payload struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return codexOAuthCredentials{}, err
	}
	access := strings.TrimSpace(payload.AccessToken)
	refresh := strings.TrimSpace(payload.RefreshToken)
	if access == "" || refresh == "" {
		return codexOAuthCredentials{}, fmt.Errorf("Codex OAuth token exchange response missing token fields")
	}
	var expiresAt time.Time
	if payload.ExpiresIn > 0 {
		expiresAt = time.Now().Add(time.Duration(payload.ExpiresIn) * time.Second)
	}
	return codexOAuthCredentials{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresAt:    expiresAt,
		AccountID:    codexOAuthAccountID(access),
	}, nil
}
