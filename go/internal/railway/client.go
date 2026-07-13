// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package railway implements Login with Railway and Public API helpers.
package railway

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	AuthorizationURL = "https://backboard.railway.com/oauth/auth"
	TokenURL         = "https://backboard.railway.com/oauth/token"
	MeURL            = "https://backboard.railway.com/oauth/me"
	GraphQLEndpoint  = "https://backboard.railway.com/graphql/v2"
	DefaultRedirect  = "http://127.0.0.1:3000/callback"
)

var DefaultScopes = []string{"openid", "email", "profile", "offline_access", "workspace:member", "project:member"}

type Client struct {
	HTTPClient *http.Client
	StorePath  string
}

type AuthStartInput struct {
	ClientID    string   `json:"client_id,omitempty"`
	RedirectURI string   `json:"redirect_uri,omitempty"`
	Scopes      []string `json:"scopes,omitempty"`
	State       string   `json:"state,omitempty"`
	Prompt      string   `json:"prompt,omitempty"`
}

type AuthStartOutput struct {
	AuthURL       string   `json:"auth_url"`
	ClientID      string   `json:"client_id"`
	RedirectURI   string   `json:"redirect_uri"`
	Scopes        []string `json:"scopes"`
	State         string   `json:"state"`
	CodeVerifier  string   `json:"code_verifier,omitempty"`
	CodeChallenge string   `json:"code_challenge"`
	PendingPath   string   `json:"pending_path,omitempty"`
	NextStep      string   `json:"next_step"`
}

type PendingAuth struct {
	ClientID     string    `json:"client_id"`
	RedirectURI  string    `json:"redirect_uri"`
	Scopes       []string  `json:"scopes"`
	State        string    `json:"state"`
	CodeVerifier string    `json:"code_verifier"`
	CreatedAt    time.Time `json:"created_at"`
}

type Token struct {
	AccessToken  string    `json:"access_token"`
	TokenType    string    `json:"token_type"`
	ExpiresIn    int64     `json:"expires_in"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	Scope        string    `json:"scope,omitempty"`
	IDToken      string    `json:"id_token,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type ExchangeInput struct {
	Code         string `json:"code"`
	State        string `json:"state,omitempty"`
	ClientID     string `json:"client_id,omitempty"`
	ClientSecret string `json:"client_secret,omitempty"`
	RedirectURI  string `json:"redirect_uri,omitempty"`
	CodeVerifier string `json:"code_verifier,omitempty"`
}

type RefreshInput struct {
	ClientID     string `json:"client_id,omitempty"`
	ClientSecret string `json:"client_secret,omitempty"`
}

type StatusOutput struct {
	Connected    bool      `json:"connected"`
	Mode         string    `json:"mode"`
	TokenPath    string    `json:"token_path"`
	HasRefresh   bool      `json:"has_refresh"`
	Scope        string    `json:"scope,omitempty"`
	ExpiresAt    time.Time `json:"expires_at,omitempty"`
	Expired      bool      `json:"expired"`
	NeedsAuth    bool      `json:"needs_auth"`
	Instructions string    `json:"instructions,omitempty"`
}

type GraphQLInput struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables,omitempty"`
}

// NewClient constructs and returns client.
func NewClient(storePath string) *Client {
	return &Client{
		HTTPClient: http.DefaultClient,
		StorePath:  storePath,
	}
}

// DefaultStorePath implements the default store path operation.
func DefaultStorePath(cwd string) string {
	if strings.TrimSpace(cwd) == "" {
		cwd = "."
	}
	return filepath.Join(cwd, ".tastecode", "railway-auth.json")
}

// Client.BeginAuth implements the begin auth operation for the Client receiver.
func (c *Client) BeginAuth(in AuthStartInput) (*AuthStartOutput, error) {
	clientID := firstNonEmpty(in.ClientID, os.Getenv("RAILWAY_OAUTH_CLIENT_ID"))
	if clientID == "" {
		return nil, errors.New("railway OAuth client_id is required; set RAILWAY_OAUTH_CLIENT_ID or pass client_id")
	}
	redirectURI := firstNonEmpty(in.RedirectURI, os.Getenv("RAILWAY_OAUTH_REDIRECT_URI"), DefaultRedirect)
	scopes := in.Scopes
	if len(scopes) == 0 {
		scopes = DefaultScopes
	}
	state := in.State
	if state == "" {
		generated, err := randomString(32)
		if err != nil {
			return nil, err
		}
		state = generated
	}
	verifier, err := randomString(96)
	if err != nil {
		return nil, err
	}
	challenge := s256(verifier)
	prompt := firstNonEmpty(in.Prompt, "consent")

	params := url.Values{}
	params.Set("response_type", "code")
	params.Set("client_id", clientID)
	params.Set("redirect_uri", redirectURI)
	params.Set("scope", strings.Join(scopes, " "))
	params.Set("state", state)
	params.Set("code_challenge", challenge)
	params.Set("code_challenge_method", "S256")
	if prompt != "" {
		params.Set("prompt", prompt)
	}

	pending := PendingAuth{
		ClientID:     clientID,
		RedirectURI:  redirectURI,
		Scopes:       scopes,
		State:        state,
		CodeVerifier: verifier,
		CreatedAt:    time.Now().UTC(),
	}
	pendingPath := c.pendingPath()
	if err := writeJSON0600(pendingPath, pending); err != nil {
		return nil, err
	}

	return &AuthStartOutput{
		AuthURL:       AuthorizationURL + "?" + params.Encode(),
		ClientID:      clientID,
		RedirectURI:   redirectURI,
		Scopes:        scopes,
		State:         state,
		CodeVerifier:  verifier,
		CodeChallenge: challenge,
		PendingPath:   pendingPath,
		NextStep:      "Open auth_url, approve Railway access and billing in Railway, then call railway action exchange_code with the redirected code.",
	}, nil
}

// Client.ExchangeCode implements the exchange code operation for the Client receiver.
func (c *Client) ExchangeCode(in ExchangeInput) (*Token, error) {
	if strings.TrimSpace(in.Code) == "" {
		return nil, errors.New("code is required")
	}
	pending, _ := c.readPending()
	clientID := firstNonEmpty(in.ClientID, pending.ClientID, os.Getenv("RAILWAY_OAUTH_CLIENT_ID"))
	redirectURI := firstNonEmpty(in.RedirectURI, pending.RedirectURI, os.Getenv("RAILWAY_OAUTH_REDIRECT_URI"), DefaultRedirect)
	verifier := firstNonEmpty(in.CodeVerifier, pending.CodeVerifier)
	if clientID == "" {
		return nil, errors.New("railway OAuth client_id is required; set RAILWAY_OAUTH_CLIENT_ID or pass client_id")
	}
	if pending.State != "" && in.State != "" && pending.State != in.State {
		return nil, fmt.Errorf("state mismatch: got %q, expected pending state %q", in.State, pending.State)
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", in.Code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", clientID)
	if verifier != "" {
		form.Set("code_verifier", verifier)
	}
	token, err := c.postToken(form, clientID, firstNonEmpty(in.ClientSecret, os.Getenv("RAILWAY_OAUTH_CLIENT_SECRET")))
	if err != nil {
		return nil, err
	}
	if err := c.SaveToken(token); err != nil {
		return nil, err
	}
	_ = os.Remove(c.pendingPath())
	return token, nil
}

// Client.Refresh implements the refresh operation for the Client receiver.
func (c *Client) Refresh(in RefreshInput) (*Token, error) {
	current, err := c.LoadToken()
	if err != nil {
		return nil, err
	}
	if current.RefreshToken == "" {
		return nil, errors.New("no Railway refresh token stored; reconnect with offline_access and prompt=consent")
	}
	clientID := firstNonEmpty(in.ClientID, os.Getenv("RAILWAY_OAUTH_CLIENT_ID"))
	if clientID == "" {
		return nil, errors.New("railway OAuth client_id is required; set RAILWAY_OAUTH_CLIENT_ID or pass client_id")
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("client_id", clientID)
	form.Set("refresh_token", current.RefreshToken)
	token, err := c.postToken(form, clientID, firstNonEmpty(in.ClientSecret, os.Getenv("RAILWAY_OAUTH_CLIENT_SECRET")))
	if err != nil {
		return nil, err
	}
	if token.RefreshToken == "" {
		token.RefreshToken = current.RefreshToken
	}
	if err := c.SaveToken(token); err != nil {
		return nil, err
	}
	return token, nil
}

// Client.Status implements the status operation for the Client receiver.
func (c *Client) Status() StatusOutput {
	out := StatusOutput{
		TokenPath:    c.StorePath,
		NeedsAuth:    true,
		Instructions: "Call railway action begin_auth, have the user approve Railway access, then call exchange_code.",
	}
	if envToken := strings.TrimSpace(os.Getenv("RAILWAY_API_TOKEN")); envToken != "" {
		out.Connected = true
		out.Mode = "tastecode_managed"
		out.NeedsAuth = false
		out.Instructions = ""
		return out
	}
	token, err := c.LoadToken()
	if err != nil {
		return out
	}
	out.Mode = "user_oauth"
	out.Connected = token.AccessToken != ""
	out.NeedsAuth = !out.Connected
	out.HasRefresh = token.RefreshToken != ""
	out.Scope = token.Scope
	out.ExpiresAt = token.ExpiresAt
	out.Expired = token.IsExpired()
	if out.Connected {
		out.Instructions = ""
	}
	return out
}

// Client.Me implements the me operation for the Client receiver.
func (c *Client) Me() (map[string]interface{}, error) {
	token, err := c.validToken()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodGet, MeURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("railway me failed with status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// Client.GraphQL implements the graph ql operation for the Client receiver.
func (c *Client) GraphQL(in GraphQLInput) (map[string]interface{}, error) {
	return c.graphQLToURL(GraphQLEndpoint, in)
}

// Client.graphQLToURL implements the graph ql to url operation for the Client receiver.
func (c *Client) graphQLToURL(endpoint string, in GraphQLInput) (map[string]interface{}, error) {
	if strings.TrimSpace(in.Query) == "" {
		return nil, errors.New("query is required")
	}
	token, err := c.validToken()
	if err != nil {
		return nil, err
	}
	payload := map[string]interface{}{"query": in.Query}
	if in.Variables != nil {
		payload["variables"] = in.Variables
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out map[string]interface{}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parse railway graphql response: %w: %s", err, strings.TrimSpace(string(data)))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, fmt.Errorf("railway graphql failed with status %d", resp.StatusCode)
	}
	return out, nil
}

// Client.ClearAuth implements the clear auth operation for the Client receiver.
func (c *Client) ClearAuth() error {
	if err := os.Remove(c.StorePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Remove(c.pendingPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Client.SaveToken persists data for token for the Client receiver.
func (c *Client) SaveToken(token *Token) error {
	if token == nil {
		return errors.New("token is nil")
	}
	now := time.Now().UTC()
	token.UpdatedAt = now
	if token.ExpiresAt.IsZero() && token.ExpiresIn > 0 {
		token.ExpiresAt = now.Add(time.Duration(token.ExpiresIn) * time.Second)
	}
	return writeJSON0600(c.StorePath, token)
}

// Client.LoadToken loads data for token for the Client receiver.
func (c *Client) LoadToken() (*Token, error) {
	data, err := os.ReadFile(c.StorePath)
	if err != nil {
		return nil, err
	}
	var token Token
	if err := json.Unmarshal(data, &token); err != nil {
		return nil, err
	}
	if token.ExpiresAt.IsZero() && token.ExpiresIn > 0 && !token.UpdatedAt.IsZero() {
		token.ExpiresAt = token.UpdatedAt.Add(time.Duration(token.ExpiresIn) * time.Second)
	}
	return &token, nil
}

// Token.IsExpired reports whether expired for the Token receiver.
func (t *Token) IsExpired() bool {
	if t == nil || t.AccessToken == "" {
		return true
	}
	if t.ExpiresAt.IsZero() {
		return false
	}
	return time.Now().After(t.ExpiresAt.Add(-30 * time.Second))
}

// Client.validToken implements the valid token operation for the Client receiver.
func (c *Client) validToken() (*Token, error) {
	if envToken := strings.TrimSpace(os.Getenv("RAILWAY_API_TOKEN")); envToken != "" {
		return &Token{
			AccessToken: envToken,
			TokenType:   "Bearer",
			UpdatedAt:   time.Now().UTC(),
		}, nil
	}
	token, err := c.LoadToken()
	if err != nil {
		return nil, errors.New("Railway is not connected; set RAILWAY_API_TOKEN for TasteCode-managed infrastructure or call railway action begin_auth for BYO Railway")
	}
	if token.IsExpired() {
		if token.RefreshToken == "" {
			return nil, errors.New("Railway token expired and no refresh token is stored; reconnect with offline_access")
		}
		refreshed, err := c.Refresh(RefreshInput{})
		if err != nil {
			return nil, err
		}
		return refreshed, nil
	}
	return token, nil
}

// Client.postToken implements the post token operation for the Client receiver.
func (c *Client) postToken(form url.Values, clientID, clientSecret string) (*Token, error) {
	req, err := http.NewRequest(http.MethodPost, TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if clientSecret != "" {
		req.SetBasicAuth(clientID, clientSecret)
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("railway token request failed with status %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var token Token
	if err := json.Unmarshal(data, &token); err != nil {
		return nil, err
	}
	if token.AccessToken == "" {
		return nil, errors.New("railway token response did not include access_token")
	}
	return &token, nil
}

// Client.readPending implements the read pending operation for the Client receiver.
func (c *Client) readPending() (PendingAuth, error) {
	var pending PendingAuth
	data, err := os.ReadFile(c.pendingPath())
	if err != nil {
		return pending, err
	}
	err = json.Unmarshal(data, &pending)
	return pending, err
}

// Client.pendingPath implements the pending path operation for the Client receiver.
func (c *Client) pendingPath() string {
	if c.StorePath == "" {
		return ".tastecode/railway-oauth-pending.json"
	}
	return filepath.Join(filepath.Dir(c.StorePath), "railway-oauth-pending.json")
}

// Client.http implements the http operation for the Client receiver.
func (c *Client) http() *http.Client {
	if c != nil && c.HTTPClient != nil {
		return c.HTTPClient
	}
	return http.DefaultClient
}

// writeJSON0600 implements the write jso 0600 operation.
func writeJSON0600(path string, v interface{}) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o600)
}

// randomString implements the random string operation.
func randomString(byteLen int) (string, error) {
	buf := make([]byte, byteLen)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// s256 implements the s 256 operation.
func s256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// firstNonEmpty implements the first non empty operation.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
