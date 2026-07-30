// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const googleUserInfoURL = "https://www.googleapis.com/oauth2/v3/userinfo"

type GoogleTokenVerifier interface {
	VerifyGoogleToken(ctx context.Context, idToken, accessToken string) (ExternalIdentityInput, error)
}

type GoogleHTTPTokenVerifier struct {
	Client      *http.Client
	Audience    string
	UserInfoURL string
}

func (v GoogleHTTPTokenVerifier) VerifyGoogleToken(ctx context.Context, idToken, accessToken string) (ExternalIdentityInput, error) {
	idToken = strings.TrimSpace(idToken)
	accessToken = strings.TrimSpace(accessToken)
	if idToken == "" && accessToken == "" {
		return ExternalIdentityInput{}, fmt.Errorf("google id_token or access_token is required")
	}
	if idToken != "" {
		if input, err := v.verifyIDToken(ctx, idToken); err == nil {
			return input, nil
		} else if accessToken == "" {
			return ExternalIdentityInput{}, err
		}
	}
	return v.verifyAccessToken(ctx, accessToken)
}

func (v GoogleHTTPTokenVerifier) verifyIDToken(ctx context.Context, idToken string) (ExternalIdentityInput, error) {
	endpoint := "https://oauth2.googleapis.com/tokeninfo?id_token=" + url.QueryEscape(idToken)
	var payload struct {
		Audience      string `json:"aud"`
		Subject       string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified any    `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}
	if err := v.getJSON(ctx, endpoint, "", &payload); err != nil {
		return ExternalIdentityInput{}, fmt.Errorf("google id token verification failed: %w", err)
	}
	if strings.TrimSpace(payload.Subject) == "" {
		return ExternalIdentityInput{}, fmt.Errorf("google id token did not contain a subject")
	}
	if v.Audience != "" && payload.Audience != v.Audience {
		return ExternalIdentityInput{}, fmt.Errorf("google id token audience mismatch")
	}
	return ExternalIdentityInput{Provider: AuthProviderGoogle, ProviderSubject: strings.TrimSpace(payload.Subject), Email: strings.ToLower(strings.TrimSpace(payload.Email)), EmailVerified: googleBool(payload.EmailVerified), DisplayName: strings.TrimSpace(payload.Name), AvatarURL: strings.TrimSpace(payload.Picture)}, nil
}

func (v GoogleHTTPTokenVerifier) verifyAccessToken(ctx context.Context, accessToken string) (ExternalIdentityInput, error) {
	if accessToken == "" {
		return ExternalIdentityInput{}, fmt.Errorf("google access_token is required")
	}
	endpoint := strings.TrimSpace(v.UserInfoURL)
	if endpoint == "" {
		endpoint = googleUserInfoURL
	}
	var payload struct {
		Subject       string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}
	if err := v.getJSON(ctx, endpoint, "Bearer "+accessToken, &payload); err != nil {
		return ExternalIdentityInput{}, fmt.Errorf("google access token verification failed: %w", err)
	}
	if strings.TrimSpace(payload.Subject) == "" {
		return ExternalIdentityInput{}, fmt.Errorf("google access token did not return a subject")
	}
	return ExternalIdentityInput{Provider: AuthProviderGoogle, ProviderSubject: strings.TrimSpace(payload.Subject), Email: strings.ToLower(strings.TrimSpace(payload.Email)), EmailVerified: payload.EmailVerified, DisplayName: strings.TrimSpace(payload.Name), AvatarURL: strings.TrimSpace(payload.Picture)}, nil
}

func (v GoogleHTTPTokenVerifier) getJSON(ctx context.Context, endpoint, authorization string, out any) error {
	client := v.Client
	if client == nil {
		client = http.DefaultClient
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("google returned status %d", res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func googleBool(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(strings.TrimSpace(typed), "true")
	default:
		return false
	}
}
