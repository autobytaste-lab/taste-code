// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Provider and Token structs with Initiate / ExchangeToken / VerifyCode implementing the full OAuth 2.0 PKCE flow for LLM provider authentication (Anthropic). Handles code challenge generation, state parameter, callback server lifecycle.
package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Provider defines OAuth configuration for an LLM provider.
type Provider struct {
	Name             string   `json:"name"`
	AuthorizationURL string   `json:"authorization_url"`
	TokenURL         string   `json:"token_url"`
	ClientID         string   `json:"client_id"`
	ClientSecret     string   `json:"client_secret,omitempty"`
	RedirectURI      string   `json:"redirect_uri"`
	Scopes           []string `json:"scopes"`
}

// Token represents an OAuth access token response.
type Token struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope,omitempty"`
	expiresAt    time.Time
}

// Token.IsExpired reports whether expired for the Token receiver.
func (t *Token) IsExpired() bool {
	return t.expiresAt.Before(time.Now())
}

// PKCEChallenge holds the code verifier and challenge for PKCE.
type PKCEChallenge struct {
	Verifier  string
	Challenge string
	Method    string // "S256" or "plain"
}

// NewPKCEChallenge constructs and returns pkce challenge.
func NewPKCEChallenge() (*PKCEChallenge, error) {
	verifier, err := generateRandomString(96)
	if err != nil {
		return nil, fmt.Errorf("generate PKCE verifier: %w", err)
	}

	challenge := computeS256Challenge(verifier)

	return &PKCEChallenge{
		Verifier:  verifier,
		Challenge: challenge,
		Method:    "S256",
	}, nil
}

// generateRandomString implements the generate random string operation.
func generateRandomString(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := io.ReadFull(rand.Reader, bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

// computeS256Challenge implements the compute 256 challenge operation.
func computeS256Challenge(verifier string) string {
	hash := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(hash[:])
}

// AuthorizationRequest builds the OAuth authorization URL.
func AuthorizationRequest(provider Provider, challenge PKCEChallenge, state string) (string, error) {
	params := url.Values{}
	params.Set("response_type", "code")
	params.Set("client_id", provider.ClientID)
	params.Set("redirect_uri", provider.RedirectURI)
	params.Set("scope", strings.Join(provider.Scopes, " "))
	params.Set("state", state)
	params.Set("code_challenge", challenge.Challenge)
	params.Set("code_challenge_method", challenge.Method)

	authURL := provider.AuthorizationURL + "?" + params.Encode()
	return authURL, nil
}

// ExchangeCode exchanges an authorization code for tokens.
func ExchangeCode(provider Provider, code string, verifier PKCEChallenge) (*Token, error) {
	formData := url.Values{}
	formData.Set("grant_type", "authorization_code")
	formData.Set("code", code)
	formData.Set("redirect_uri", provider.RedirectURI)
	formData.Set("client_id", provider.ClientID)
	formData.Set("code_verifier", verifier.Verifier)

	resp, err := http.PostForm(provider.TokenURL, formData)
	if err != nil {
		return nil, fmt.Errorf("token exchange request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token exchange failed with status %d", resp.StatusCode)
	}

	var tokenResp struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int64  `json:"expires_in"`
		RefreshToken string `json:"refresh_token,omitempty"`
		Scope        string `json:"scope,omitempty"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("parse token response: %w", err)
	}

	token := &Token{
		AccessToken:  tokenResp.AccessToken,
		TokenType:    tokenResp.TokenType,
		ExpiresIn:    tokenResp.ExpiresIn,
		RefreshToken: tokenResp.RefreshToken,
		Scope:        tokenResp.Scope,
		expiresAt:    time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second),
	}

	return token, nil
}

// RefreshToken refreshes an expired access token.
func RefreshToken(provider Provider, refreshToken string) (*Token, error) {
	formData := url.Values{}
	formData.Set("grant_type", "refresh_token")
	formData.Set("client_id", provider.ClientID)
	if provider.ClientSecret != "" {
		formData.Set("client_secret", provider.ClientSecret)
	}
	formData.Set("refresh_token", refreshToken)

	resp, err := http.PostForm(provider.TokenURL, formData)
	if err != nil {
		return nil, fmt.Errorf("token refresh request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token refresh failed with status %d", resp.StatusCode)
	}

	var tokenResp struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int64  `json:"expires_in"`
		RefreshToken string `json:"refresh_token,omitempty"`
		Scope        string `json:"scope,omitempty"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("parse refresh token response: %w", err)
	}

	token := &Token{
		AccessToken:  tokenResp.AccessToken,
		TokenType:    tokenResp.TokenType,
		ExpiresIn:    tokenResp.ExpiresIn,
		RefreshToken: tokenResp.RefreshToken,
		Scope:        tokenResp.Scope,
		expiresAt:    time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second),
	}

	return token, nil
}
