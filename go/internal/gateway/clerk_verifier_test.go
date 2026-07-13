// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestClerkVerifierAcceptsValidToken verifies the behavior covered by clerk verifier accepts
// valid token.
func TestClerkVerifierAcceptsValidToken(t *testing.T) {
	fixture := newClerkVerifierFixture(t)
	claims := fixture.validClaims()
	token := fixture.signToken(t, "kid-1", "RS256", claims)

	got, err := fixture.verifier.Verify(context.Background(), token)
	if err != nil {
		t.Fatalf("Verify error: %v", err)
	}
	if got.Subject != "user_123" {
		t.Fatalf("subject = %q", got.Subject)
	}
	if got.Email != "person@example.com" {
		t.Fatalf("email = %q", got.Email)
	}
	if !got.EmailVerified {
		t.Fatal("email verified = false")
	}
	if got.DisplayName != "Person Example" {
		t.Fatalf("display name = %q", got.DisplayName)
	}
	if got.AvatarURL != "https://img.example.test/avatar.png" {
		t.Fatalf("avatar = %q", got.AvatarURL)
	}
}

// TestClerkVerifierRejectsExpiredToken verifies the behavior covered by clerk verifier rejects
// expired token.
func TestClerkVerifierRejectsExpiredToken(t *testing.T) {
	fixture := newClerkVerifierFixture(t)
	claims := fixture.validClaims()
	claims["exp"] = fixture.now.Add(-time.Hour).Unix()
	token := fixture.signToken(t, "kid-1", "RS256", claims)

	if _, err := fixture.verifier.Verify(context.Background(), token); err == nil {
		t.Fatal("expected expired token error")
	}
}

// TestClerkVerifierRejectsWrongIssuer verifies the behavior covered by clerk verifier rejects
// wrong issuer.
func TestClerkVerifierRejectsWrongIssuer(t *testing.T) {
	fixture := newClerkVerifierFixture(t)
	claims := fixture.validClaims()
	claims["iss"] = "https://wrong.example.test"
	token := fixture.signToken(t, "kid-1", "RS256", claims)

	if _, err := fixture.verifier.Verify(context.Background(), token); err == nil {
		t.Fatal("expected issuer error")
	}
}

// TestClerkVerifierRejectsWrongAudience verifies the behavior covered by clerk verifier
// rejects wrong audience.
func TestClerkVerifierRejectsWrongAudience(t *testing.T) {
	fixture := newClerkVerifierFixture(t)
	claims := fixture.validClaims()
	claims["aud"] = "wrong-audience"
	token := fixture.signToken(t, "kid-1", "RS256", claims)

	if _, err := fixture.verifier.Verify(context.Background(), token); err == nil {
		t.Fatal("expected audience error")
	}
}

// TestClerkVerifierRejectsWrongAuthorizedParty verifies the behavior covered by clerk verifier
// rejects wrong authorized party.
func TestClerkVerifierRejectsWrongAuthorizedParty(t *testing.T) {
	fixture := newClerkVerifierFixture(t)
	claims := fixture.validClaims()
	claims["azp"] = "wrong-client"
	token := fixture.signToken(t, "kid-1", "RS256", claims)

	if _, err := fixture.verifier.Verify(context.Background(), token); err == nil {
		t.Fatal("expected authorized party error")
	}
}

// TestClerkVerifierRejectsUnsupportedAlgorithm verifies the behavior covered by clerk verifier
// rejects unsupported algorithm.
func TestClerkVerifierRejectsUnsupportedAlgorithm(t *testing.T) {
	fixture := newClerkVerifierFixture(t)
	claims := fixture.validClaims()
	token := fixture.signToken(t, "kid-1", "HS256", claims)

	if _, err := fixture.verifier.Verify(context.Background(), token); err == nil {
		t.Fatal("expected algorithm error")
	}
}

// TestClerkVerifierRefreshesJWKSForUnknownKID verifies the behavior covered by clerk verifier
// refreshes jwks for unknown kid.
func TestClerkVerifierRefreshesJWKSForUnknownKID(t *testing.T) {
	fixture := newClerkVerifierFixture(t)
	var requests atomic.Int32
	fixture.jwksHandler.Store(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{fixture.jwk("kid-1")}})
	}))
	token := fixture.signToken(t, "kid-1", "RS256", fixture.validClaims())

	if _, err := fixture.verifier.Verify(context.Background(), token); err != nil {
		t.Fatalf("Verify error after refresh: %v", err)
	}
	if requests.Load() != 2 {
		t.Fatalf("jwks requests = %d, want 2", requests.Load())
	}
}

type clerkVerifierFixture struct {
	now         time.Time
	key         *rsa.PrivateKey
	server      *httptest.Server
	verifier    *ClerkVerifier
	jwksHandler atomic.Value
}

// newClerkVerifierFixture implements the new clerk verifier fixture operation.
func newClerkVerifierFixture(t *testing.T) *clerkVerifierFixture {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	f := &clerkVerifierFixture{now: time.Unix(1700000000, 0).UTC(), key: key}
	f.jwksHandler.Store(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{f.jwk("kid-1")}})
	}))
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.jwksHandler.Load().(http.Handler).ServeHTTP(w, r)
	}))
	t.Cleanup(f.server.Close)
	f.verifier = NewClerkVerifier(ClerkVerifierConfig{
		Issuer:           "https://clerk.example.test",
		JWKSURL:          f.server.URL,
		Audience:         "tastecode-webui",
		ClientIDs:        []string{"client_123"},
		KeyCacheTTL:      time.Hour,
		AllowedClockSkew: time.Minute,
	}, f.server.Client(), func() time.Time { return f.now })
	return f
}

// clerkVerifierFixture.validClaims implements the valid claims operation for the
// clerkVerifierFixture receiver.
func (f *clerkVerifierFixture) validClaims() map[string]any {
	return map[string]any{
		"sub":            "user_123",
		"iss":            "https://clerk.example.test",
		"aud":            []string{"tastecode-webui"},
		"azp":            "client_123",
		"exp":            f.now.Add(time.Hour).Unix(),
		"nbf":            f.now.Add(-time.Minute).Unix(),
		"iat":            f.now.Add(-time.Minute).Unix(),
		"email":          "Person@Example.com",
		"email_verified": true,
		"name":           "Person Example",
		"picture":        "https://img.example.test/avatar.png",
		"org_id":         "org_123",
	}
}

// clerkVerifierFixture.jwk implements the jwk operation for the clerkVerifierFixture receiver.
func (f *clerkVerifierFixture) jwk(kid string) map[string]any {
	pub := f.key.PublicKey
	return map[string]any{
		"kty": "RSA",
		"use": "sig",
		"kid": kid,
		"alg": "RS256",
		"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}
}

// clerkVerifierFixture.signToken implements the sign token operation for the
// clerkVerifierFixture receiver.
func (f *clerkVerifierFixture) signToken(t *testing.T, kid, alg string, claims map[string]any) string {
	t.Helper()
	header := map[string]any{"typ": "JWT", "alg": alg, "kid": kid}
	headerJSON, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	if alg != "RS256" {
		return signingInput + "." + base64.RawURLEncoding.EncodeToString([]byte("unsupported-signature"))
	}
	hash := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, hash[:])
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return signingInput + "." + strings.TrimRight(base64.RawURLEncoding.EncodeToString(sig), "=")
}

// TestClerkVerifierJWKThumbprintParseKeepsKeyValid verifies the behavior covered by clerk
// verifier jwk thumbprint parse keeps key valid.
func TestClerkVerifierJWKThumbprintParseKeepsKeyValid(t *testing.T) {
	// Guard that test fixture keys are standard PKIX-compatible RSA keys; useful when refactoring JWK helpers.
	fixture := newClerkVerifierFixture(t)
	if _, err := x509.MarshalPKIXPublicKey(&fixture.key.PublicKey); err != nil {
		t.Fatalf("fixture public key invalid: %v", err)
	}
}
