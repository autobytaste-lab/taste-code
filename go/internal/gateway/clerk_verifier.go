// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

type ClerkVerifierConfig struct {
	Issuer           string
	JWKSURL          string
	Audience         string
	ClientIDs        []string
	KeyCacheTTL      time.Duration
	AllowedClockSkew time.Duration
}

type ClerkClaims struct {
	Subject       string
	Email         string
	EmailVerified bool
	DisplayName   string
	AvatarURL     string
	Groups        []string
}

type ClerkVerifier struct {
	cfg        ClerkVerifierConfig
	httpClient *http.Client
	clock      Clock
	mu         sync.Mutex
	keys       map[string]*rsa.PublicKey
	fetchedAt  time.Time
}

// NewClerkVerifier constructs and returns clerk verifier.
func NewClerkVerifier(cfg ClerkVerifierConfig, client *http.Client, clock Clock) *ClerkVerifier {
	if client == nil {
		client = http.DefaultClient
	}
	if clock == nil {
		clock = time.Now
	}
	if cfg.KeyCacheTTL <= 0 {
		cfg.KeyCacheTTL = time.Hour
	}
	if cfg.AllowedClockSkew <= 0 {
		cfg.AllowedClockSkew = time.Minute
	}
	return &ClerkVerifier{cfg: cfg, httpClient: client, clock: clock, keys: map[string]*rsa.PublicKey{}}
}

// ClerkVerifier.Verify implements the verify operation for the ClerkVerifier receiver.
func (v *ClerkVerifier) Verify(ctx context.Context, token string) (ClerkClaims, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return ClerkClaims{}, errors.New("clerk token missing")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ClerkClaims{}, errors.New("clerk token format invalid")
	}
	var header struct {
		Algorithm string `json:"alg"`
		KeyID     string `json:"kid"`
	}
	if err := decodeJWTPart(parts[0], &header); err != nil {
		return ClerkClaims{}, fmt.Errorf("clerk token header invalid: %w", err)
	}
	if header.Algorithm != "RS256" {
		return ClerkClaims{}, fmt.Errorf("clerk token algorithm %q is not supported", header.Algorithm)
	}
	if strings.TrimSpace(header.KeyID) == "" {
		return ClerkClaims{}, errors.New("clerk token key id missing")
	}
	key, err := v.keyForID(ctx, header.KeyID)
	if err != nil {
		return ClerkClaims{}, err
	}
	if err := verifyRS256(parts[0]+"."+parts[1], parts[2], key); err != nil {
		return ClerkClaims{}, errors.New("clerk token signature invalid")
	}
	var payload clerkJWTPayload
	if err := decodeJWTPart(parts[1], &payload); err != nil {
		return ClerkClaims{}, fmt.Errorf("clerk token payload invalid: %w", err)
	}
	if err := v.validatePayload(payload); err != nil {
		return ClerkClaims{}, err
	}
	return payload.normalizedClaims(), nil
}

// decodeJWTPart implements the decode jwt part operation.
func decodeJWTPart(part string, out any) error {
	data, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

// verifyRS256 implements the verify r 256 operation.
func verifyRS256(signingInput, signature string, key *rsa.PublicKey) error {
	sig, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return err
	}
	hash := sha256.Sum256([]byte(signingInput))
	return rsa.VerifyPKCS1v15(key, crypto.SHA256, hash[:], sig)
}

// ClerkVerifier.keyForID implements the key for id operation for the ClerkVerifier receiver.
func (v *ClerkVerifier) keyForID(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	now := v.clock().UTC()
	if len(v.keys) == 0 || now.Sub(v.fetchedAt) > v.cfg.KeyCacheTTL {
		if err := v.refreshKeysLocked(ctx); err != nil {
			return nil, err
		}
	}
	if key, ok := v.keys[kid]; ok {
		return key, nil
	}
	if err := v.refreshKeysLocked(ctx); err != nil {
		return nil, err
	}
	if key, ok := v.keys[kid]; ok {
		return key, nil
	}
	return nil, fmt.Errorf("clerk jwks key %q not found", kid)
}

// ClerkVerifier.refreshKeysLocked implements the refresh keys locked operation for the
// ClerkVerifier receiver.
func (v *ClerkVerifier) refreshKeysLocked(ctx context.Context) error {
	jwksURL := strings.TrimSpace(v.cfg.JWKSURL)
	if jwksURL == "" {
		return errors.New("clerk jwks url missing")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURL, nil)
	if err != nil {
		return fmt.Errorf("clerk jwks request invalid: %w", err)
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("clerk jwks fetch failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("clerk jwks fetch failed: status %d", resp.StatusCode)
	}
	var jwks struct {
		Keys []struct {
			Kty string `json:"kty"`
			Use string `json:"use"`
			Kid string `json:"kid"`
			Alg string `json:"alg"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&jwks); err != nil {
		return fmt.Errorf("clerk jwks decode failed: %w", err)
	}
	keys := make(map[string]*rsa.PublicKey, len(jwks.Keys))
	for _, jwk := range jwks.Keys {
		if jwk.Kty != "RSA" || strings.TrimSpace(jwk.Kid) == "" || strings.TrimSpace(jwk.N) == "" || strings.TrimSpace(jwk.E) == "" {
			continue
		}
		if jwk.Use != "" && jwk.Use != "sig" {
			continue
		}
		if jwk.Alg != "" && jwk.Alg != "RS256" {
			continue
		}
		nBytes, err := base64.RawURLEncoding.DecodeString(jwk.N)
		if err != nil {
			continue
		}
		eBytes, err := base64.RawURLEncoding.DecodeString(jwk.E)
		if err != nil {
			continue
		}
		e := new(big.Int).SetBytes(eBytes).Int64()
		if e <= 0 || e > int64(^uint(0)>>1) {
			continue
		}
		keys[jwk.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: int(e)}
	}
	v.keys = keys
	v.fetchedAt = v.clock().UTC()
	return nil
}

// ClerkVerifier.validatePayload implements the validate payload operation for the
// ClerkVerifier receiver.
func (v *ClerkVerifier) validatePayload(payload clerkJWTPayload) error {
	if strings.TrimSpace(payload.Subject) == "" {
		return errors.New("clerk token subject missing")
	}
	if issuer := strings.TrimSpace(v.cfg.Issuer); issuer != "" && payload.Issuer != issuer {
		return errors.New("clerk token issuer invalid")
	}
	if audience := strings.TrimSpace(v.cfg.Audience); audience != "" && !payload.Audience.contains(audience) {
		return errors.New("clerk token audience invalid")
	}
	if len(v.cfg.ClientIDs) > 0 && !containsString(v.cfg.ClientIDs, payload.AuthorizedPTY) {
		return errors.New("clerk token authorized party invalid")
	}
	now := v.clock().UTC()
	skew := v.cfg.AllowedClockSkew
	if payload.ExpiresAt > 0 && now.After(time.Unix(payload.ExpiresAt, 0).Add(skew)) {
		return errors.New("clerk token expired")
	}
	if payload.NotBefore > 0 && now.Add(skew).Before(time.Unix(payload.NotBefore, 0)) {
		return errors.New("clerk token not yet valid")
	}
	if payload.IssuedAt > 0 && now.Add(skew).Before(time.Unix(payload.IssuedAt, 0)) {
		return errors.New("clerk token issued in the future")
	}
	return nil
}

// containsString implements the contains string operation.
func containsString(values []string, needle string) bool {
	needle = strings.TrimSpace(needle)
	for _, value := range values {
		if strings.TrimSpace(value) == needle {
			return true
		}
	}
	return false
}

type stringList []string

// stringList.UnmarshalJSON unmarshals json for the stringList receiver.
func (s *stringList) UnmarshalJSON(data []byte) error {
	var one string
	if err := json.Unmarshal(data, &one); err == nil {
		*s = stringList{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return err
	}
	*s = stringList(many)
	return nil
}

// stringList.contains implements the contains operation for the stringList receiver.
func (s stringList) contains(value string) bool {
	for _, item := range s {
		if strings.TrimSpace(item) == value {
			return true
		}
	}
	return false
}

type clerkJWTPayload struct {
	Subject       string     `json:"sub"`
	Issuer        string     `json:"iss"`
	Audience      stringList `json:"aud"`
	AuthorizedPTY string     `json:"azp"`
	ExpiresAt     int64      `json:"exp"`
	NotBefore     int64      `json:"nbf"`
	IssuedAt      int64      `json:"iat"`
	Email         string     `json:"email"`
	EmailVerified bool       `json:"email_verified"`
	Name          string     `json:"name"`
	GivenName     string     `json:"given_name"`
	FamilyName    string     `json:"family_name"`
	Username      string     `json:"username"`
	Picture       string     `json:"picture"`
	OrgID         string     `json:"org_id"`
	OrgSlug       string     `json:"org_slug"`
}

// clerkJWTPayload.normalizedClaims implements the normalized claims operation for the
// clerkJWTPayload receiver.
func (p clerkJWTPayload) normalizedClaims() ClerkClaims {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = strings.TrimSpace(strings.TrimSpace(p.GivenName + " " + p.FamilyName))
	}
	if name == "" {
		name = strings.TrimSpace(p.Username)
	}
	if name == "" {
		name = strings.TrimSpace(p.Email)
	}
	groups := make([]string, 0, 2)
	if strings.TrimSpace(p.OrgID) != "" {
		groups = append(groups, strings.TrimSpace(p.OrgID))
	}
	if strings.TrimSpace(p.OrgSlug) != "" {
		groups = append(groups, strings.TrimSpace(p.OrgSlug))
	}
	return ClerkClaims{
		Subject:       strings.TrimSpace(p.Subject),
		Email:         strings.ToLower(strings.TrimSpace(p.Email)),
		EmailVerified: p.EmailVerified,
		DisplayName:   name,
		AvatarURL:     strings.TrimSpace(p.Picture),
		Groups:        groups,
	}
}
