// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type OAuthTokens struct {
	AccessToken      string   `json:"access_token"`
	RefreshToken     string   `json:"refresh_token,omitempty"`
	ExpiresIn        int64    `json:"expires_in"`
	Scope            []string `json:"scope"`
	TokenType        string   `json:"token_type,omitempty"`
	OpenID           string   `json:"open_id,omitempty"`
	RefreshExpiresIn int64    `json:"refresh_expires_in,omitempty"`
}

func (t *OAuthTokens) UnmarshalJSON(data []byte) error {
	var raw struct {
		AccessToken      string          `json:"access_token"`
		RefreshToken     string          `json:"refresh_token,omitempty"`
		ExpiresIn        int64           `json:"expires_in"`
		Scope            json.RawMessage `json:"scope"`
		TokenType        string          `json:"token_type,omitempty"`
		OpenID           string          `json:"open_id,omitempty"`
		RefreshExpiresIn int64           `json:"refresh_expires_in,omitempty"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*t = OAuthTokens{
		AccessToken:      raw.AccessToken,
		RefreshToken:     raw.RefreshToken,
		ExpiresIn:        raw.ExpiresIn,
		TokenType:        raw.TokenType,
		OpenID:           raw.OpenID,
		RefreshExpiresIn: raw.RefreshExpiresIn,
	}
	if len(raw.Scope) == 0 || string(raw.Scope) == "null" {
		return nil
	}
	var scopes []string
	if err := json.Unmarshal(raw.Scope, &scopes); err == nil {
		t.Scope = scopes
		return nil
	}
	var scope string
	if err := json.Unmarshal(raw.Scope, &scope); err != nil {
		return err
	}
	for _, part := range strings.Split(scope, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			t.Scope = append(t.Scope, trimmed)
		}
	}
	return nil
}

type StoredTokens struct {
	OAuthTokens
	ClientKey string `json:"client_key,omitempty"`
	ExpiresAt int64  `json:"expires_at"`
	CreatedAt int64  `json:"created_at"`
}

func (t *StoredTokens) UnmarshalJSON(data []byte) error {
	var tokens OAuthTokens
	if err := json.Unmarshal(data, &tokens); err != nil {
		return err
	}
	var meta struct {
		ClientKey string `json:"client_key,omitempty"`
		ExpiresAt int64  `json:"expires_at"`
		CreatedAt int64  `json:"created_at"`
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return err
	}
	*t = StoredTokens{
		OAuthTokens: tokens,
		ClientKey:   meta.ClientKey,
		ExpiresAt:   meta.ExpiresAt,
		CreatedAt:   meta.CreatedAt,
	}
	return nil
}

type TokenStore struct {
	dir  string
	path string
}

func NewTokenStore(dir string) TokenStore {
	return TokenStore{dir: dir, path: filepath.Join(dir, "tokens.json")}
}

func (s TokenStore) Path() string {
	return s.path
}

type PendingPKCE struct {
	Verifier  string `json:"verifier"`
	CreatedAt int64  `json:"created_at"`
}

func (s TokenStore) pkcePath() string {
	return filepath.Join(s.dir, "pending_pkce.json")
}

func (s TokenStore) SavePKCE(state, verifier string) error {
	state = strings.TrimSpace(state)
	verifier = strings.TrimSpace(verifier)
	if state == "" || verifier == "" {
		return nil
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	pending, _ := s.loadPKCE()
	pending[state] = PendingPKCE{Verifier: verifier, CreatedAt: time.Now().Unix()}
	return s.writePKCE(pending)
}

func (s TokenStore) TakePKCE(state string) (string, error) {
	state = strings.TrimSpace(state)
	if state == "" {
		return "", nil
	}
	pending, err := s.loadPKCE()
	if err != nil {
		return "", err
	}
	entry, ok := pending[state]
	if !ok {
		return "", nil
	}
	delete(pending, state)
	if err := s.writePKCE(pending); err != nil {
		return "", err
	}
	if entry.CreatedAt > 0 && time.Since(time.Unix(entry.CreatedAt, 0)) > 10*time.Minute {
		return "", nil
	}
	return entry.Verifier, nil
}

func (s TokenStore) loadPKCE() (map[string]PendingPKCE, error) {
	data, err := os.ReadFile(s.pkcePath())
	if errors.Is(err, os.ErrNotExist) {
		return map[string]PendingPKCE{}, nil
	}
	if err != nil {
		return nil, err
	}
	var pending map[string]PendingPKCE
	if err := json.Unmarshal(data, &pending); err != nil {
		return nil, err
	}
	if pending == nil {
		pending = map[string]PendingPKCE{}
	}
	return pending, nil
}

func (s TokenStore) writePKCE(pending map[string]PendingPKCE) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	for state, entry := range pending {
		if state == "" || entry.Verifier == "" || (entry.CreatedAt > 0 && time.Since(time.Unix(entry.CreatedAt, 0)) > 10*time.Minute) {
			delete(pending, state)
		}
	}
	data, err := json.MarshalIndent(pending, "", "  ")
	if err != nil {
		return err
	}
	path := s.pkcePath()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func (s TokenStore) Load() (*StoredTokens, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var tokens StoredTokens
	if err := json.Unmarshal(data, &tokens); err != nil {
		return nil, err
	}
	tokens.ClientKey = ""
	return &tokens, nil
}

func (s TokenStore) Save(tokens OAuthTokens, clientKey string) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	now := time.Now().Unix()
	expiresIn := tokens.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	stored := StoredTokens{
		OAuthTokens: tokens,
		ClientKey:   clientKey,
		ExpiresAt:   now + expiresIn,
		CreatedAt:   now,
	}
	data, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.path, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(s.path, 0o600)
}

func (s TokenStore) Delete() error {
	err := os.Remove(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (t StoredTokens) Expired(now time.Time) bool {
	if t.AccessToken == "" || t.ExpiresAt == 0 {
		return true
	}
	return now.Unix() > t.ExpiresAt-60
}
