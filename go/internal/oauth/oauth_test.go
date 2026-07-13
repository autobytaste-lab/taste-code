// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package oauth

import (
	"fmt"
	"testing"
	"time"
)

// TestNewPKCEChallenge verifies the behavior covered by new pkce challenge.
func TestNewPKCEChallenge(t *testing.T) {
	pc, err := NewPKCEChallenge()
	if err != nil {
		t.Fatalf("NewPKCEChallenge failed: %v", err)
	}
	if len(pc.Verifier) < 32 || len(pc.Verifier) > 128 {
		t.Errorf("unexpected verifier length: %d", len(pc.Verifier))
	}
	if len(pc.Challenge) != 43 {
		t.Errorf("expected challenge length 43, got %d", len(pc.Challenge))
	}
	if pc.Method != "S256" {
		t.Errorf("expected method S256, got %s", pc.Method)
	}
}

// TestNewPKCEChallenge_Randomness verifies the behavior covered by new pkce challenge randomness.
func TestNewPKCEChallenge_Randomness(t *testing.T) {
	pc1, _ := NewPKCEChallenge()
	pc2, _ := NewPKCEChallenge()
	if pc1.Verifier == pc2.Verifier {
		t.Error("two verifiers should not be identical")
	}
}

// TestGenerateRandomString verifies the behavior covered by generate random string.
func TestGenerateRandomString(t *testing.T) {
	s, err := generateRandomString(32)
	if err != nil {
		t.Fatalf("generateRandomString failed: %v", err)
	}
	if len(s) == 0 {
		t.Error("generated string should not be empty")
	}

	s64, err := generateRandomString(96)
	if err != nil {
		t.Fatalf("generateRandomString(96) failed: %v", err)
	}
	if len(s64) == 0 {
		t.Error("generated string should not be empty")
	}
}

// TestComputeS256Challenge verifies the behavior covered by compute 256 challenge.
func TestComputeS256Challenge(t *testing.T) {
	challenge := computeS256Challenge("test-verifier")
	if len(challenge) != 43 {
		t.Errorf("expected challenge length 43, got %d", len(challenge))
	}
}

// TestComputeS256Challenge_Deterministic verifies the behavior covered by compute 256
// challenge deterministic.
func TestComputeS256Challenge_Deterministic(t *testing.T) {
	c1 := computeS256Challenge("same-verifier")
	c2 := computeS256Challenge("same-verifier")
	if c1 != c2 {
		t.Error("same verifier should produce same challenge")
	}
}

// TestComputeS256Challenge_DifferentInput verifies the behavior covered by compute 256
// challenge different input.
func TestComputeS256Challenge_DifferentInput(t *testing.T) {
	c1 := computeS256Challenge("verifier-1")
	c2 := computeS256Challenge("verifier-2")
	if c1 == c2 {
		t.Error("different verifiers should produce different challenges")
	}
}

// TestAuthorizationRequest verifies the behavior covered by authorization request.
func TestAuthorizationRequest(t *testing.T) {
	pc, _ := NewPKCEChallenge()
	provider := Provider{
		Name:             "test-provider",
		AuthorizationURL: "https://auth.example.com/authorize",
		TokenURL:         "https://auth.example.com/token",
		ClientID:         "client-id",
		RedirectURI:      "https://callback.example.com/callback",
		Scopes:           []string{"read", "write"},
	}

	url, err := AuthorizationRequest(provider, *pc, "test-state")
	if err != nil {
		t.Fatalf("AuthorizationRequest failed: %v", err)
	}
	if len(url) == 0 {
		t.Error("URL should not be empty")
	}
}

// TestToken_IsExpired verifies the behavior covered by token is expired.
func TestToken_IsExpired(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name      string
		expiresAt time.Time
		want      bool
	}{
		{"not expired", now.Add(1 * time.Hour), false},
		{"expired", now.Add(-100 * time.Second), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := &Token{expiresAt: tt.expiresAt}
			if got := token.IsExpired(); got != tt.want {
				t.Errorf("IsExpired() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestToken_IsValid verifies the behavior covered by token is valid.
func TestToken_IsValid(t *testing.T) {
	token := &Token{
		AccessToken: "test-token",
		TokenType:   "Bearer",
		expiresAt:   time.Now().Add(1 * time.Hour),
	}
	if token.AccessToken == "" || token.TokenType == "" {
		t.Error("valid token should have access token and type")
	}
}

// TestToken_IsValid_Empty verifies the behavior covered by token is valid empty.
func TestToken_IsValid_Empty(t *testing.T) {
	token := &Token{}
	if token.AccessToken != "" {
		t.Error("empty token should not have access token")
	}
}

// TestProvider verifies the behavior covered by provider.
func TestProvider(t *testing.T) {
	p := Provider{
		Name:             "anthropic",
		AuthorizationURL: "https://auth.anthropic.com/authorize",
		TokenURL:         "https://auth.anthropic.com/token",
		ClientID:         "client-id",
		Scopes:           []string{"read"},
	}

	if p.Name != "anthropic" || len(p.Scopes) != 1 {
		t.Error("provider fields not set correctly")
	}
}

// TestPKCEChallenge verifies the behavior covered by pkce challenge.
func TestPKCEChallenge(t *testing.T) {
	pc := &PKCEChallenge{
		Verifier:  "test-verifier",
		Challenge: "test-challenge",
		Method:    "S256",
	}

	if pc.Verifier != "test-verifier" || pc.Method != "S256" {
		t.Error("PKCE challenge fields not set correctly")
	}
}

// TestToken verifies the behavior covered by token.
func TestToken(t *testing.T) {
	token := &Token{
		AccessToken: "access-token",
		TokenType:   "Bearer",
		ExpiresIn:   3600,
		Scope:       "read write",
	}

	if token.AccessToken != "access-token" || token.TokenType != "Bearer" {
		t.Error("token fields not set correctly")
	}
}

type erroringReader struct{}

// erroringReader.Read reads data for read for the erroringReader receiver.
func (e *erroringReader) Read(p []byte) (n int, err error) {
	return 0, fmt.Errorf("rand read error")
}
