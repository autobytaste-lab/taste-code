// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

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
	"net/http"
	"net/url"
	"strings"
)

type TikTokClient struct {
	apiBaseURL string
	httpClient *http.Client
}

func NewTikTokClient(apiBaseURL string, httpClient *http.Client) *TikTokClient {
	return &TikTokClient{apiBaseURL: strings.TrimRight(apiBaseURL, "/"), httpClient: httpClient}
}

func (c *TikTokClient) ExchangeCode(ctx context.Context, clientKey, clientSecret, code, redirectURI, codeVerifier string) (OAuthTokens, error) {
	body := url.Values{
		"client_key":    []string{clientKey},
		"client_secret": []string{clientSecret},
		"code":          []string{code},
		"grant_type":    []string{"authorization_code"},
		"redirect_uri":  []string{redirectURI},
	}
	if codeVerifier != "" {
		body.Set("code_verifier", codeVerifier)
	}
	var tokens OAuthTokens
	if err := c.postForm(ctx, "/v2/oauth/token/", body, &tokens); err != nil {
		return OAuthTokens{}, err
	}
	return tokens, nil
}

func (c *TikTokClient) RefreshToken(ctx context.Context, clientKey, clientSecret, refreshToken string) (OAuthTokens, error) {
	body := url.Values{
		"client_key":    []string{clientKey},
		"client_secret": []string{clientSecret},
		"grant_type":    []string{"refresh_token"},
		"refresh_token": []string{refreshToken},
	}
	var tokens OAuthTokens
	if err := c.postForm(ctx, "/v2/oauth/token/", body, &tokens); err != nil {
		return OAuthTokens{}, err
	}
	return tokens, nil
}

func (c *TikTokClient) RevokeToken(ctx context.Context, clientKey, clientSecret, token string) error {
	form := url.Values{
		"client_key":    []string{clientKey},
		"client_secret": []string{clientSecret},
		"token":         []string{token},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiBaseURL+"/v2/oauth/revoke/", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("TikTok revoke failed: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *TikTokClient) postForm(ctx context.Context, path string, form url.Values, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiBaseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("TikTok API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if len(data) == 0 {
		return nil
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return fmt.Errorf("decode TikTok API response: %w", err)
	}
	if err := tiktokPayloadError(payload); err != nil {
		return err
	}
	if target == nil {
		return nil
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("decode TikTok API response: %w", err)
	}
	return nil
}

func (c *TikTokClient) PostAPI(ctx context.Context, token, path string, body any) (map[string]any, error) {
	var payload map[string]any
	if err := c.postJSON(ctx, path, token, body, &payload); err != nil {
		return nil, err
	}
	if err := tiktokPayloadError(payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func (c *TikTokClient) GetAPI(ctx context.Context, token, path string, query url.Values) (map[string]any, error) {
	endpoint := c.apiBaseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("TikTok API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var payload map[string]any
	if len(data) > 0 {
		if err := json.Unmarshal(data, &payload); err != nil {
			return nil, fmt.Errorf("decode TikTok API response: %w", err)
		}
	}
	if err := tiktokPayloadError(payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func (c *TikTokClient) postJSON(ctx context.Context, path, bearerToken string, body any, target any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiBaseURL+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err = io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("TikTok API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("decode TikTok API response: %w", err)
	}
	return nil
}

func tiktokPayloadError(payload map[string]any) error {
	if raw, ok := payload["error"].(map[string]any); ok {
		code := fmt.Sprint(raw["code"])
		if code != "" && code != "<nil>" && code != "ok" {
			message := fmt.Sprint(raw["message"])
			return fmt.Errorf("TikTok API error [%s]: %s", code, message)
		}
	}
	if raw, ok := payload["error"].(string); ok && raw != "" && raw != "ok" {
		message := fmt.Sprint(payload["error_description"])
		if message == "" || message == "<nil>" {
			message = fmt.Sprint(payload["message"])
		}
		return fmt.Errorf("TikTok API error [%s]: %s", raw, message)
	}
	if code, ok := payload["code"]; ok {
		switch value := code.(type) {
		case float64:
			if value != 0 {
				return fmt.Errorf("TikTok API error [%v]: %s", value, fmt.Sprint(payload["msg"]))
			}
		case string:
			if value != "" && value != "0" && value != "ok" {
				return fmt.Errorf("TikTok API error [%s]: %s", value, fmt.Sprint(payload["msg"]))
			}
		}
	}
	return nil
}

func newState() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func newPKCE() (verifier, challenge string, err error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(b[:])
	sum := sha256.Sum256([]byte(verifier))
	challenge = hex.EncodeToString(sum[:])
	return verifier, challenge, nil
}
