// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
//
// Google Workspace OAuth integration using PKCE flow with callback server.
// Supports standard Google OAuth 2.0 scopes for Drive, Gmail, Calendar, etc.

package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Google Workspace OAuth configuration constants.
const (
	googleOAuthAuthorizeURL = "https://accounts.google.com/o/oauth2/v2/auth"
	googleOAuthTokenURL     = "https://oauth2.googleapis.com/token"
	googleOAuthRevokeURL    = "https://oauth2.googleapis.com/revoke"
	googleOAuthUserInfoURL  = "https://www.googleapis.com/oauth2/v2/userinfo"

	// Default scopes for common Google Workspace features.
	googleOAuthScopeDrive        = "https://www.googleapis.com/auth/drive.readonly"
	googleOAuthScopeGmail        = "https://www.googleapis.com/auth/gmail.readonly"
	googleOAuthScopeCalendar     = "https://www.googleapis.com/auth/calendar.readonly"
	googleOAuthScopeDriveFull    = "https://www.googleapis.com/auth/drive"
	googleOAuthScopeGmailFull    = "https://www.googleapis.com/auth/gmail.modify"
	googleOAuthScopeCalendarFull = "https://www.googleapis.com/auth/calendar"
	googleOAuthScopeProfile      = "https://www.googleapis.com/auth/userinfo.profile"
	googleOAuthScopeEmail        = "https://www.googleapis.com/auth/userinfo.email"
)

// GoogleOAuthConfig holds the configuration for Google Workspace OAuth.
type GoogleOAuthConfig struct {
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret,omitempty"`
	RedirectURI  string   `json:"redirect_uri"`
	Scopes       []string `json:"scopes"`
	TokenPath    string   `json:"token_path,omitempty"`
}

// DefaultGoogleOAuthConfig returns a default configuration for Google Workspace OAuth.
func DefaultGoogleOAuthConfig() GoogleOAuthConfig {
	return GoogleOAuthConfig{
		ClientID:     "", // Must be set by user
		ClientSecret: "", // Required for server-side flow
		RedirectURI:  "http://localhost:1456/google-auth/callback",
		Scopes: []string{
			googleOAuthScopeProfile,
			googleOAuthScopeEmail,
		},
		TokenPath: GoogleWorkspaceOAuthDefaultTokenPath(),
	}
}

// GoogleWorkspaceOAuthDefaultTokenPath returns the default path for storing Google OAuth tokens.
func GoogleWorkspaceOAuthDefaultTokenPath() string {
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, ".tastecode", "google_workspace_oauth.json")
	}
	return filepath.Join(".tastecode", "google_workspace_oauth.json")
}

// GoogleOAuthToken represents an OAuth token response.
type GoogleOAuthToken struct {
	AccessToken  string    `json:"access_token"`
	TokenType    string    `json:"token_type"`
	ExpiresIn    int64     `json:"expires_in"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	Scope        string    `json:"scope,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// IsExpired reports whether the token is expired.
func (t *GoogleOAuthToken) IsExpired() bool {
	return t.ExpiresAt.IsZero() || time.Now().After(t.ExpiresAt.Add(-30*time.Second))
}

// GoogleOAuthUserInfo represents the user info response from Google.
type GoogleOAuthUserInfo struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	VerifiedEmail bool   `json:"verified_email"`
	Name          string `json:"name"`
	GivenName     string `json:"given_name"`
	FamilyName    string `json:"family_name"`
	Picture       string `json:"picture"`
	Locale        string `json:"locale"`
}

// GoogleOAuthStatus represents the current OAuth status.
type GoogleOAuthStatus struct {
	Configured    bool                 `json:"configured"`
	Authenticated bool                 `json:"authenticated"`
	Expired       bool                 `json:"expired"`
	HasRefresh    bool                 `json:"has_refresh_token"`
	TokenPath     string               `json:"token_path"`
	UserInfo      *GoogleOAuthUserInfo `json:"user_info,omitempty"`
	Scopes        []string             `json:"scopes,omitempty"`
	Error         string               `json:"error,omitempty"`
}

// GoogleOAuthInitiateRequest represents a request to initiate the OAuth flow.
type GoogleOAuthInitiateRequest struct {
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret,omitempty"`
	Scopes       []string `json:"scopes"`
	RedirectURI  string   `json:"redirect_uri,omitempty"`
	State        string   `json:"state,omitempty"`
}

// GoogleOAuthInitiateResponse represents the response from initiating OAuth.
type GoogleOAuthInitiateResponse struct {
	AuthorizationURL string   `json:"authorization_url"`
	State            string   `json:"state"`
	CodeVerifier     string   `json:"code_verifier"`
	RedirectURI      string   `json:"redirect_uri"`
	Scopes           []string `json:"scopes"`
	ClientID         string   `json:"client_id"`
}

// GoogleOAuthExchangeRequest represents a request to exchange the authorization code.
type GoogleOAuthExchangeRequest struct {
	Code         string `json:"code"`
	State        string `json:"state"`
	CodeVerifier string `json:"code_verifier"`
	RedirectURI  string `json:"redirect_uri"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret,omitempty"`
}

// GoogleOAuthExchangeResult represents the result of exchanging an authorization code.
type GoogleOAuthExchangeResult struct {
	Authenticated bool                 `json:"authenticated"`
	TokenPath     string               `json:"token_path"`
	ExpiresAt     string               `json:"expires_at,omitempty"`
	Scopes        []string             `json:"scopes,omitempty"`
	UserInfo      *GoogleOAuthUserInfo `json:"user_info,omitempty"`
	Error         string               `json:"error,omitempty"`
}

// GoogleOAuthClearRequest represents a request to clear OAuth tokens.
type GoogleOAuthClearRequest struct {
	TokenPath string `json:"token_path,omitempty"`
}

// GoogleOAuthClearResult represents the result of clearing OAuth tokens.
type GoogleOAuthClearResult struct {
	Cleared   bool   `json:"cleared"`
	TokenPath string `json:"token_path"`
	Error     string `json:"error,omitempty"`
}

// GoogleOAuthRefreshResult represents the result of refreshing a token.
type GoogleOAuthRefreshResult struct {
	Authenticated bool     `json:"authenticated"`
	ExpiresAt     string   `json:"expires_at,omitempty"`
	Scopes        []string `json:"scopes,omitempty"`
	Error         string   `json:"error,omitempty"`
}

// GoogleOAuthRefreshRequest represents a request to refresh a token.
type GoogleOAuthRefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret,omitempty"`
}

// googleOAuthPending stores pending OAuth state.
type googleOAuthPending struct {
	State        string    `json:"state"`
	CodeVerifier string    `json:"code_verifier"`
	ClientID     string    `json:"client_id"`
	ClientSecret string    `json:"client_secret,omitempty"`
	RedirectURI  string    `json:"redirect_uri"`
	Scopes       []string  `json:"scopes"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// googleOAuthTokenStore stores OAuth tokens.
type googleOAuthTokenStore struct {
	AccessToken  string               `json:"access_token"`
	RefreshToken string               `json:"refresh_token,omitempty"`
	TokenType    string               `json:"token_type"`
	ExpiresAt    string               `json:"expires_at"`
	Expiry       string               `json:"expiry"`
	Scope        string               `json:"scope,omitempty"`
	UserInfo     *GoogleOAuthUserInfo `json:"user_info,omitempty"`
}

// Global pending OAuth state (in-memory for callback coordination).
var (
	oauthPendingState  = make(map[string]*googleOAuthPending)
	oauthPendingMutex  sync.Mutex
	oauthPendingExpiry = 5 * time.Minute
)

// generateRandomString generates a random string for OAuth state.
func generateRandomString(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := io.ReadFull(rand.Reader, bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

// computePKCEChallenge computes the S256 PKCE challenge.
func computePKCEChallenge(verifier string) string {
	hash := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(hash[:])
}

// buildAuthorizationURL builds the Google OAuth authorization URL.
func buildAuthorizationURL(config GoogleOAuthConfig, state string, codeChallenge string) (string, error) {
	params := url.Values{}
	params.Set("response_type", "code")
	params.Set("client_id", config.ClientID)
	params.Set("redirect_uri", config.RedirectURI)
	params.Set("scope", strings.Join(config.Scopes, " "))
	params.Set("state", state)
	params.Set("code_challenge", codeChallenge)
	params.Set("code_challenge_method", "S256")
	params.Set("access_type", "offline")
	params.Set("prompt", "consent")

	return googleOAuthAuthorizeURL + "?" + params.Encode(), nil
}

// exchangeAuthorizationCode exchanges an authorization code for tokens.
func exchangeAuthorizationCode(req GoogleOAuthExchangeRequest) (*GoogleOAuthToken, error) {
	if req.Code == "" {
		return nil, fmt.Errorf("authorization code is required")
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", req.Code)
	form.Set("redirect_uri", req.RedirectURI)
	form.Set("client_id", req.ClientID)
	if req.ClientSecret != "" {
		form.Set("client_secret", req.ClientSecret)
	}
	form.Set("code_verifier", req.CodeVerifier)

	resp, err := http.PostForm(googleOAuthTokenURL, form)
	if err != nil {
		return nil, fmt.Errorf("failed to exchange token: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("token exchange failed (HTTP %d): %s", resp.StatusCode, string(body))
	}

	var tokenResp struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int64  `json:"expires_in"`
		RefreshToken string `json:"refresh_token"`
		Scope        string `json:"scope"`
	}

	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("failed to parse token response: %w", err)
	}

	if tokenResp.AccessToken == "" {
		return nil, fmt.Errorf("token response missing access_token")
	}

	expiresAt := time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)

	token := &GoogleOAuthToken{
		AccessToken:  tokenResp.AccessToken,
		TokenType:    tokenResp.TokenType,
		ExpiresIn:    tokenResp.ExpiresIn,
		RefreshToken: tokenResp.RefreshToken,
		Scope:        tokenResp.Scope,
		ExpiresAt:    expiresAt,
	}

	return token, nil
}

// refreshToken exchanges a refresh token for a new access token.
func refreshGoogleOAuthToken(req GoogleOAuthRefreshRequest) (*GoogleOAuthToken, error) {
	if req.RefreshToken == "" {
		return nil, fmt.Errorf("refresh token is required")
	}

	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", req.RefreshToken)
	form.Set("client_id", req.ClientID)
	if req.ClientSecret != "" {
		form.Set("client_secret", req.ClientSecret)
	}

	resp, err := http.PostForm(googleOAuthTokenURL, form)
	if err != nil {
		return nil, fmt.Errorf("failed to refresh token: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("token refresh failed (HTTP %d): %s", resp.StatusCode, string(body))
	}

	var tokenResp struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int64  `json:"expires_in"`
		RefreshToken string `json:"refresh_token"`
		Scope        string `json:"scope"`
	}

	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("failed to parse token response: %w", err)
	}

	if tokenResp.AccessToken == "" {
		return nil, fmt.Errorf("token response missing access_token")
	}

	expiresAt := time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)

	token := &GoogleOAuthToken{
		AccessToken:  tokenResp.AccessToken,
		TokenType:    tokenResp.TokenType,
		ExpiresIn:    tokenResp.ExpiresIn,
		RefreshToken: tokenResp.RefreshToken,
		Scope:        tokenResp.Scope,
		ExpiresAt:    expiresAt,
	}

	return token, nil
}

// getUserInfo fetches user information using an access token.
func getUserInfo(ctx context.Context, accessToken string) (*GoogleOAuthUserInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, googleOAuthUserInfoURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user info: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("user info request failed (HTTP %d): %s", resp.StatusCode, string(body))
	}

	var userInfo GoogleOAuthUserInfo
	if err := json.NewDecoder(resp.Body).Decode(&userInfo); err != nil {
		return nil, fmt.Errorf("failed to parse user info: %w", err)
	}

	return &userInfo, nil
}

// revokeToken revokes an access token.
func revokeToken(accessToken string) error {
	form := url.Values{}
	form.Set("token", accessToken)

	resp, err := http.PostForm(googleOAuthRevokeURL, form)
	if err != nil {
		return fmt.Errorf("failed to revoke token: %w", err)
	}
	defer resp.Body.Close()

	// Google returns 200 on success, anything else is best-effort.
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("revoke request returned status %d", resp.StatusCode)
	}

	return nil
}

// loadOAuthToken loads the OAuth token from disk.
func loadOAuthToken(path string) (*googleOAuthTokenStore, error) {
	if path == "" {
		path = GoogleWorkspaceOAuthDefaultTokenPath()
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read token file: %w", err)
	}

	var store googleOAuthTokenStore
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, fmt.Errorf("failed to parse token file: %w", err)
	}

	return &store, nil
}

// saveOAuthToken saves the OAuth token to disk.
func saveOAuthToken(path string, store *googleOAuthTokenStore, userInfo *GoogleOAuthUserInfo) error {
	if path == "" {
		path = GoogleWorkspaceOAuthDefaultTokenPath()
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("failed to create token directory: %w", err)
	}

	// Store current user info if provided
	if userInfo != nil && store.UserInfo == nil {
		store.UserInfo = userInfo
	}

	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal token: %w", err)
	}

	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("failed to write token file: %w", err)
	}

	return nil
}

// clearOAuthToken removes the OAuth token from disk.
func clearOAuthToken(path string) error {
	if path == "" {
		path = GoogleWorkspaceOAuthDefaultTokenPath()
	}

	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove token file: %w", err)
	}

	return nil
}

// GoogleOAuthInitiate starts a new Google Workspace OAuth flow.
func GoogleOAuthInitiate(ctx context.Context, req GoogleOAuthInitiateRequest) (*GoogleOAuthInitiateResponse, error) {
	config := DefaultGoogleOAuthConfig()

	// Override with provided values
	if req.ClientID != "" {
		config.ClientID = req.ClientID
	}
	if req.ClientSecret != "" {
		config.ClientSecret = req.ClientSecret
	}
	if len(req.Scopes) > 0 {
		config.Scopes = req.Scopes
	}
	if req.RedirectURI != "" {
		config.RedirectURI = req.RedirectURI
	}
	if config.ClientID == "" {
		return nil, fmt.Errorf("client_id is required; register an OAuth client at https://console.cloud.google.com/apis/credentials")
	}

	// Generate PKCE challenge
	codeVerifier, err := generateRandomString(96)
	if err != nil {
		return nil, fmt.Errorf("failed to generate code verifier: %w", err)
	}
	codeChallenge := computePKCEChallenge(codeVerifier)

	// Generate state
	state := req.State
	if state == "" {
		state, err = generateRandomString(32)
		if err != nil {
			return nil, fmt.Errorf("failed to generate state: %w", err)
		}
	}

	// Store pending state
	pending := &googleOAuthPending{
		State:        state,
		CodeVerifier: codeVerifier,
		ClientID:     config.ClientID,
		ClientSecret: config.ClientSecret,
		RedirectURI:  config.RedirectURI,
		Scopes:       config.Scopes,
		ExpiresAt:    time.Now().Add(oauthPendingExpiry),
	}

	oauthPendingMutex.Lock()
	oauthPendingState[state] = pending
	oauthPendingMutex.Unlock()

	// Build authorization URL
	authURL, err := buildAuthorizationURL(config, state, codeChallenge)
	if err != nil {
		return nil, fmt.Errorf("failed to build authorization URL: %w", err)
	}

	return &GoogleOAuthInitiateResponse{
		AuthorizationURL: authURL,
		State:            state,
		CodeVerifier:     codeVerifier,
		RedirectURI:      config.RedirectURI,
		Scopes:           config.Scopes,
		ClientID:         config.ClientID,
	}, nil
}

// GoogleOAuthExchange exchanges an authorization code for tokens.
func GoogleOAuthExchange(ctx context.Context, req GoogleOAuthExchangeRequest) (*GoogleOAuthExchangeResult, error) {
	if req.Code == "" {
		return &GoogleOAuthExchangeResult{Error: "authorization code is required"}, nil
	}

	// Validate state
	pending := getPendingOAuthState(req.State)
	if pending == nil {
		return &GoogleOAuthExchangeResult{Error: "invalid or expired state parameter"}, nil
	}

	// Validate state matches
	if pending.State != req.State {
		return &GoogleOAuthExchangeResult{Error: "state mismatch"}, nil
	}

	// Exchange code for tokens
	token, err := exchangeAuthorizationCode(req)
	if err != nil {
		return &GoogleOAuthExchangeResult{Error: err.Error()}, nil
	}

	// Fetch user info
	userInfo, err := getUserInfo(ctx, token.AccessToken)
	if err != nil {
		// Don't fail the whole flow if user info fetch fails
		// Token is still valid
		_ = err
	}

	// Save token
	store := &googleOAuthTokenStore{
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		TokenType:    token.TokenType,
		ExpiresAt:    token.ExpiresAt.Format(time.RFC3339),
		Expiry:       token.ExpiresAt.Format(time.RFC3339),
		Scope:        token.Scope,
	}

	if userInfo != nil {
		store.UserInfo = userInfo
	}

	tokenPath := GoogleWorkspaceOAuthDefaultTokenPath()
	if err := saveOAuthToken(tokenPath, store, userInfo); err != nil {
		return &GoogleOAuthExchangeResult{
			Authenticated: true,
			Error:         fmt.Sprintf("token saved but failed to persist: %v", err),
		}, nil
	}

	// Clean up pending state
	clearPendingOAuthState(req.State)

	// Revoke old token if any
	if oldStore, _ := loadOAuthToken(tokenPath); oldStore != nil && oldStore.AccessToken != "" {
		_ = revokeToken(oldStore.AccessToken)
	}

	scopes := pending.Scopes
	if token.Scope != "" {
		scopes = strings.Fields(token.Scope)
	}
	return &GoogleOAuthExchangeResult{
		Authenticated: true,
		TokenPath:     tokenPath,
		ExpiresAt:     token.ExpiresAt.Format(time.RFC3339),
		Scopes:        scopes,
		UserInfo:      userInfo,
	}, nil
}

// GoogleOAuthStatus returns the current OAuth status.
func GetGoogleOAuthStatus() *GoogleOAuthStatus {
	status := &GoogleOAuthStatus{
		TokenPath: GoogleWorkspaceOAuthDefaultTokenPath(),
	}

	store, err := loadOAuthToken("")
	if err != nil {
		status.Error = err.Error()
		return status
	}

	if store == nil {
		return status
	}

	status.Configured = true
	status.TokenPath = GoogleWorkspaceOAuthDefaultTokenPath()

	if store.AccessToken == "" {
		return status
	}

	status.Authenticated = true
	status.HasRefresh = store.RefreshToken != ""

	if store.Scope != "" {
		status.Scopes = strings.Fields(store.Scope)
	}

	if store.UserInfo != nil {
		status.UserInfo = store.UserInfo
	}

	// Check expiry
	expiry, err := time.Parse(time.RFC3339, store.Expiry)
	if err == nil {
		status.Expired = time.Now().After(expiry.Add(-30 * time.Second))
	}

	return status
}

// GoogleOAuthClear clears the OAuth tokens.
func GoogleOAuthClear(_ context.Context, req GoogleOAuthClearRequest) (*GoogleOAuthClearResult, error) {
	tokenPath := GoogleWorkspaceOAuthDefaultTokenPath()
	if req.TokenPath != "" {
		tokenPath = req.TokenPath
	}

	if err := clearOAuthToken(tokenPath); err != nil {
		return &GoogleOAuthClearResult{
			TokenPath: tokenPath,
			Error:     err.Error(),
		}, nil
	}

	return &GoogleOAuthClearResult{
		Cleared:   true,
		TokenPath: tokenPath,
	}, nil
}

// GoogleOAuthRefresh refreshes an expired access token.
func GoogleOAuthRefresh(ctx context.Context, req GoogleOAuthRefreshRequest) (*GoogleOAuthRefreshResult, error) {
	if req.RefreshToken == "" {
		return &GoogleOAuthRefreshResult{Error: "refresh_token is required"}, nil
	}

	token, err := refreshGoogleOAuthToken(req)
	if err != nil {
		return &GoogleOAuthRefreshResult{Error: err.Error()}, nil
	}

	// Save updated token
	store, _ := loadOAuthToken("")
	if store == nil {
		store = &googleOAuthTokenStore{}
	}
	store.AccessToken = token.AccessToken
	store.RefreshToken = token.RefreshToken
	store.TokenType = token.TokenType
	store.ExpiresAt = token.ExpiresAt.Format(time.RFC3339)
	store.Expiry = token.ExpiresAt.Format(time.RFC3339)
	store.Scope = token.Scope

	tokenPath := GoogleWorkspaceOAuthDefaultTokenPath()
	if err := saveOAuthToken(tokenPath, store, nil); err != nil {
		return &GoogleOAuthRefreshResult{
			Error: fmt.Sprintf("token refreshed but failed to save: %v", err),
		}, nil
	}

	refreshScopes := []string(nil)
	if token.Scope != "" {
		refreshScopes = strings.Fields(token.Scope)
	}
	return &GoogleOAuthRefreshResult{
		Authenticated: true,
		ExpiresAt:     token.ExpiresAt.Format(time.RFC3339),
		Scopes:        refreshScopes,
	}, nil
}

// GetGoogleOAuthCallbackHandler returns an HTTP handler for OAuth callbacks.
func GetGoogleOAuthCallbackHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		state := r.URL.Query().Get("state")
		errParam := r.URL.Query().Get("error")

		if errParam != "" {
			http.ServeFile(w, r, filepath.Join("assets", "oauth_error.html"))
			return
		}

		if code == "" {
			http.ServeFile(w, r, filepath.Join("assets", "oauth_error.html"))
			return
		}

		// Verify state
		pending := getPendingOAuthState(state)
		if pending == nil {
			http.ServeFile(w, r, filepath.Join("assets", "oauth_error.html"))
			return
		}

		// Build exchange request
		exchangeReq := GoogleOAuthExchangeRequest{
			Code:         code,
			State:        state,
			CodeVerifier: pending.CodeVerifier,
			RedirectURI:  pending.RedirectURI,
			ClientID:     pending.ClientID,
			ClientSecret: pending.ClientSecret,
		}

		result, err := GoogleOAuthExchange(r.Context(), exchangeReq)
		if err != nil {
			http.ServeFile(w, r, filepath.Join("assets", "oauth_error.html"))
			return
		}

		if result.Authenticated {
			// Show success page
			message := "Google Workspace OAuth authentication successful!"
			if result.UserInfo != nil {
				message = fmt.Sprintf("Authenticated as %s (%s)", result.UserInfo.Name, result.UserInfo.Email)
			}
			successHTML := fmt.Sprintf(`
<!DOCTYPE html>
<html>
<head>
    <title>Authentication Success - TasteCode</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; 
               display: flex; justify-content: center; align-items: center; min-height: 100vh; 
               margin: 0; background: #f5f5f5; }
        .container { background: white; padding: 40px; border-radius: 12px; box-shadow: 0 2px 8px rgba(0,0,0,0.1); 
                     text-align: center; max-width: 400px; }
        h1 { color: #34a853; margin-bottom: 16px; }
        p { color: #555; line-height: 1.6; }
        .btn { display: inline-block; margin-top: 20px; padding: 10px 20px; background: #4285f4; 
               color: white; text-decoration: none; border-radius: 6px; }
    </style>
</head>
<body>
    <div class="container">
        <h1>✓ Authentication Successful</h1>
        <p>%s</p>
        <p>You can close this window and return to TasteCode.</p>
    </div>
</body>
</html>
			`, message)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(successHTML))
		} else {
			errorHTML := fmt.Sprintf(`
<!DOCTYPE html>
<html>
<head>
    <title>Authentication Failed - TasteCode</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; 
               display: flex; justify-content: center; align-items: center; min-height: 100vh; 
               margin: 0; background: #f5f5f5; }
        .container { background: white; padding: 40px; border-radius: 12px; box-shadow: 0 2px 8px rgba(0,0,0,0.1); 
                     text-align: center; max-width: 400px; }
        h1 { color: #ea4335; margin-bottom: 16px; }
        p { color: #555; line-height: 1.6; }
    </style>
</head>
<body>
    <div class="container">
        <h1>✗ Authentication Failed</h1>
        <p>%s</p>
        <p>Please try again.</p>
    </div>
</body>
</html>
			`, result.Error)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(errorHTML))
		}
	}
}

// StartGoogleOAuthCallbackServer starts a local HTTP server for OAuth callbacks.
func StartGoogleOAuthCallbackServer(ctx context.Context) (string, func(), error) {
	// Find an available port
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, fmt.Errorf("failed to create listener: %w", err)
	}

	addr := listener.Addr().(*net.TCPAddr)
	redirectURI := fmt.Sprintf("http://localhost:%d/google-auth/callback", addr.Port)

	// Create server
	server := &http.Server{
		Handler: GetGoogleOAuthCallbackHandler(),
	}

	// Start server in goroutine
	go func() {
		<-ctx.Done()
		server.Shutdown(ctx)
	}()

	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		return "", nil, fmt.Errorf("server error: %w", err)
	}

	closeFunc := func() {
		server.Shutdown(context.Background())
	}

	return redirectURI, closeFunc, nil
}

// Helper functions for managing pending OAuth state.
func getPendingOAuthState(state string) *googleOAuthPending {
	oauthPendingMutex.Lock()
	defer oauthPendingMutex.Unlock()

	pending, exists := oauthPendingState[state]
	if !exists {
		return nil
	}

	// Check if expired
	if time.Now().After(pending.ExpiresAt) {
		delete(oauthPendingState, state)
		return nil
	}

	return pending
}

func clearPendingOAuthState(state string) {
	oauthPendingMutex.Lock()
	defer oauthPendingMutex.Unlock()
	delete(oauthPendingState, state)
}

func init() {
	// Clean up expired pending states periodically
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			oauthPendingMutex.Lock()
			now := time.Now()
			for state, pending := range oauthPendingState {
				if now.After(pending.ExpiresAt) {
					delete(oauthPendingState, state)
				}
			}
			oauthPendingMutex.Unlock()
		}
	}()
}
