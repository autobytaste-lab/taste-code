# Clerk Native SSO Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add Clerk-backed native SSO for Flutter macOS/iOS and require a locally exchanged TasteCode runtime session before protected app/runtime functionality is available.

**Architecture:** Flutter owns the Clerk sign-in session and exchanges a fresh Clerk JWT with the local Go runtime. The Go runtime verifies Clerk JWTs with a focused verifier, maps verified claims into existing gateway runtime identity/session records, and enforces `tcsess_` runtime sessions for protected endpoints when configured. The auth shell is intentionally minimal: sign in, exchange, display current user, logout, and recoverable error states.

**Tech Stack:** Go `net/http`, existing `go/internal/config`, `go/internal/gateway`, and `go/internal/webui` packages; Clerk JWT verification via JWKS; Flutter/Dart models, API client, secure token storage adapter, and widget tests in `clients/flutter/tastecode_ui`.

---

## File Structure

### Go runtime

- Modify `go/internal/config/types.go`
  - Add typed auth config under `RuntimeFeatureConfig.AuthConfig` with JSON key `auth`.
  - Add `RuntimeAuthConfig`, `RuntimeAuthProvidersConfig`, and `ClerkAuthConfig`.
- Modify `go/internal/config/config_test.go`
  - Validate defaults and JSON parsing for Clerk auth settings.
- Modify `go/internal/config/validate.go`
  - Add schema validation support for `auth.required` and `auth.providers.clerk.*` if this file has explicit known-key/type validation.
- Modify `go/internal/gateway/types.go`
  - Add `AuthProviderClerk AuthProvider = "clerk"`.
- Create `go/internal/gateway/clerk_verifier.go`
  - Focused Clerk JWT verifier: JWKS fetch/cache, signature validation, claim validation, normalized claims.
- Create `go/internal/gateway/clerk_verifier_test.go`
  - Fake RSA JWKS server and signed JWT test coverage.
- Modify `go/internal/webui/server.go`
  - Register `POST /api/auth/clerk/exchange`.
  - Include Clerk in `GET /api/auth/providers` when configured.
  - Add runtime-auth-required enforcement for protected routes using existing `validRuntimeAuthToken`.
  - Keep bootstrap auth endpoints reachable.
- Modify `go/internal/webui/server_test.go` or create `go/internal/webui/server_auth_clerk_test.go`
  - Handler tests for exchange, provider discovery, enforcement, and auth bootstrap exceptions.

### Flutter client

- Modify `clients/flutter/tastecode_ui/pubspec.yaml`
  - Add secure storage dependency and Clerk/auth dependency chosen by implementation. If the selected Clerk SDK does not support macOS, add a browser/OAuth handoff adapter dependency only for macOS.
- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Extend `RuntimeAuthProvider` with `required` and `nativeProviders`.
  - Add `RuntimeAuthExchangeResult` parsing if current result models do not parse the exchange response shape.
- Modify `clients/flutter/tastecode_ui/lib/src/data/taste_code_api.dart` if it exists, otherwise the `TasteCodeApi` section in `runtime_models.dart`
  - Add `exchangeClerkToken(String token)`, `logoutRuntimeAuth()`, and no-token logging safeguards.
- Create `clients/flutter/tastecode_ui/lib/src/auth/auth_controller.dart`
  - State machine: `checkingAuth`, `signedOut`, `exchangingToken`, `authenticated`, `authError`.
- Create `clients/flutter/tastecode_ui/lib/src/auth/clerk_auth_client.dart`
  - Adapter interface plus production implementation/wrapper for Clerk session actions.
- Create `clients/flutter/tastecode_ui/lib/src/auth/runtime_token_store.dart`
  - Secure store wrapper for the TasteCode runtime token.
- Create `clients/flutter/tastecode_ui/lib/src/auth/auth_shell.dart`
  - Minimal loading, sign-in, error, account, logout UI shell.
- Modify `clients/flutter/tastecode_ui/lib/main.dart` and/or current root app widget files under `clients/flutter/tastecode_ui/lib/src/app/`
  - Gate normal TasteCode UI behind authenticated state.
- Add tests under `clients/flutter/tastecode_ui/test/`
  - Model tests, API tests with fake HTTP client/server, controller state-machine tests, and widget shell gating tests.

---

## Task 1: Add typed Clerk auth configuration

**Files:**
- Modify: `go/internal/config/types.go`
- Modify: `go/internal/config/config_test.go`
- Modify: `go/internal/config/validate.go` if it rejects unknown nested settings

- [x] **Step 1: Write failing config tests**

Add these tests to `go/internal/config/config_test.go` near `TestRuntimeConfigValidate`:

```go
func TestRuntimeConfigValidateDefaultsAuthConfig(t *testing.T) {
	cfg := &RuntimeConfig{FeatureConfig: RuntimeFeatureConfig{}}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate error: %v", err)
	}
	if cfg.FeatureConfig.AuthConfig.Required {
		t.Fatal("auth.required default = true, want false")
	}
	if cfg.FeatureConfig.AuthConfig.Providers.Clerk.Enabled {
		t.Fatal("clerk enabled default = true, want false")
	}
	if cfg.FeatureConfig.AuthConfig.Providers.Clerk.KeyCacheTTLSeconds != 3600 {
		t.Fatalf("keyCacheTTLSeconds default = %d, want 3600", cfg.FeatureConfig.AuthConfig.Providers.Clerk.KeyCacheTTLSeconds)
	}
	if cfg.FeatureConfig.AuthConfig.Providers.Clerk.AllowedClockSkewSeconds != 60 {
		t.Fatalf("allowedClockSkewSeconds default = %d, want 60", cfg.FeatureConfig.AuthConfig.Providers.Clerk.AllowedClockSkewSeconds)
	}
}

func TestRuntimeConfigParsesClerkAuthConfig(t *testing.T) {
	t.Setenv("TASTECODE_CONFIG_HOME", t.TempDir())
	settings := `{
	  "auth": {
	    "required": true,
	    "providers": {
	      "clerk": {
	        "enabled": true,
	        "issuer": "https://auth.example.test",
	        "jwksURL": "https://auth.example.test/.well-known/jwks.json",
	        "audience": "tastecode",
	        "clientIDs": ["macos-client", "ios-client"],
	        "keyCacheTTLSeconds": 120,
	        "allowedClockSkewSeconds": 30
	      }
	    }
	  }
	}`
	cfg, err := LoadFromJSON([]byte(settings))
	if err != nil {
		t.Fatalf("LoadFromJSON error: %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate error: %v", err)
	}
	got := cfg.FeatureConfig.AuthConfig
	if !got.Required {
		t.Fatal("auth.required = false, want true")
	}
	clerk := got.Providers.Clerk
	if !clerk.Enabled {
		t.Fatal("clerk.enabled = false, want true")
	}
	if clerk.Issuer != "https://auth.example.test" {
		t.Fatalf("issuer = %q", clerk.Issuer)
	}
	if clerk.JWKSURL != "https://auth.example.test/.well-known/jwks.json" {
		t.Fatalf("jwksURL = %q", clerk.JWKSURL)
	}
	if clerk.Audience != "tastecode" {
		t.Fatalf("audience = %q", clerk.Audience)
	}
	if strings.Join(clerk.ClientIDs, ",") != "macos-client,ios-client" {
		t.Fatalf("clientIDs = %#v", clerk.ClientIDs)
	}
	if clerk.KeyCacheTTLSeconds != 120 {
		t.Fatalf("keyCacheTTLSeconds = %d", clerk.KeyCacheTTLSeconds)
	}
	if clerk.AllowedClockSkewSeconds != 30 {
		t.Fatalf("allowedClockSkewSeconds = %d", clerk.AllowedClockSkewSeconds)
	}
}
```

If `LoadFromJSON` is not the actual helper in this package, use the existing JSON-load helper used by neighboring tests. Keep the assertions exactly the same.

- [x] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./go/internal/config -run 'TestRuntimeConfig.*AuthConfig|TestValidateSettingsJSONAcceptsDefaultSettings' -count=1
```

Expected: FAIL because `RuntimeFeatureConfig.AuthConfig`, `RuntimeAuthConfig`, or `LoadFromJSON` parsing support is missing.

- [x] **Step 3: Add config structs**

In `go/internal/config/types.go`, add these types near other runtime feature config structs:

```go
type RuntimeAuthConfig struct {
	Required  bool                       `json:"required,omitempty"`
	Providers RuntimeAuthProvidersConfig `json:"providers,omitempty"`
}

type RuntimeAuthProvidersConfig struct {
	Clerk ClerkAuthConfig `json:"clerk,omitempty"`
}

type ClerkAuthConfig struct {
	Enabled                 bool     `json:"enabled,omitempty"`
	Issuer                  string   `json:"issuer,omitempty"`
	JWKSURL                 string   `json:"jwksURL,omitempty"`
	Audience                string   `json:"audience,omitempty"`
	ClientIDs               []string `json:"clientIDs,omitempty"`
	KeyCacheTTLSeconds      int      `json:"keyCacheTTLSeconds,omitempty"`
	AllowedClockSkewSeconds int      `json:"allowedClockSkewSeconds,omitempty"`
}
```

Add this field to `RuntimeFeatureConfig` with the exact JSON name:

```go
AuthConfig RuntimeAuthConfig `json:"auth,omitempty"`
```

- [x] **Step 4: Default TTL/skew in validation**

In `(*RuntimeConfig).Validate()`, after existing defaulting code, add:

```go
if cfg.FeatureConfig.AuthConfig.Providers.Clerk.KeyCacheTTLSeconds <= 0 {
	cfg.FeatureConfig.AuthConfig.Providers.Clerk.KeyCacheTTLSeconds = 3600
}
if cfg.FeatureConfig.AuthConfig.Providers.Clerk.AllowedClockSkewSeconds <= 0 {
	cfg.FeatureConfig.AuthConfig.Providers.Clerk.AllowedClockSkewSeconds = 60
}
```

Do not enable Clerk by default. Do not set `Required` by default.

- [x] **Step 5: Update settings validation if needed**

If `go/internal/config/validate.go` has an allow-list of top-level keys, add `auth` with nested known keys:

```go
"auth": {
	"required": boolKind,
	"providers": mapKind,
},
```

If it has explicit provider schemas, add the Clerk keys with these expected types:

```go
"enabled": boolKind,
"issuer": stringKind,
"jwksURL": stringKind,
"audience": stringKind,
"clientIDs": arrayKind,
"keyCacheTTLSeconds": numberKind,
"allowedClockSkewSeconds": numberKind,
```

Keep validation permissive enough that omitted Clerk config is valid.

- [x] **Step 6: Run config tests**

Run:

```bash
go test ./go/internal/config -run 'TestRuntimeConfig.*AuthConfig|TestValidateSettingsJSONAcceptsDefaultSettings' -count=1
```

Expected: PASS.

- [x] **Step 7: Commit**

```bash
git add go/internal/config/types.go go/internal/config/config_test.go go/internal/config/validate.go
git commit -m "feat: add clerk auth config"
```

---

## Task 2: Add Clerk provider constant and verifier

**Files:**
- Modify: `go/internal/gateway/types.go`
- Create: `go/internal/gateway/clerk_verifier.go`
- Create: `go/internal/gateway/clerk_verifier_test.go`

- [x] **Step 1: Add failing provider constant test**

In `go/internal/gateway/types_test.go`, add:

```go
func TestAuthProviderClerkConstant(t *testing.T) {
	if AuthProviderClerk != AuthProvider("clerk") {
		t.Fatalf("AuthProviderClerk = %q, want clerk", AuthProviderClerk)
	}
}
```

- [x] **Step 2: Add failing verifier tests**

Create `go/internal/gateway/clerk_verifier_test.go` with tests using an RSA key, `httptest.Server`, and signed JWTs. The tests must cover:

```go
func TestClerkVerifierAcceptsValidToken(t *testing.T) { /* signed RS256 token, expected claims */ }
func TestClerkVerifierRejectsExpiredToken(t *testing.T) { /* exp before clock */ }
func TestClerkVerifierRejectsWrongIssuer(t *testing.T) { /* iss mismatch */ }
func TestClerkVerifierRejectsWrongAudience(t *testing.T) { /* aud mismatch */ }
func TestClerkVerifierRejectsWrongAuthorizedParty(t *testing.T) { /* azp not in clientIDs */ }
func TestClerkVerifierRejectsUnsupportedAlgorithm(t *testing.T) { /* HS256 or none header */ }
func TestClerkVerifierRefreshesJWKSForUnknownKID(t *testing.T) { /* first JWKS lacks kid, second includes it */ }
```

Use these expected normalized claim fields in the valid-token assertion:

```go
if claims.Subject != "user_123" { t.Fatalf("subject = %q", claims.Subject) }
if claims.Email != "person@example.com" { t.Fatalf("email = %q", claims.Email) }
if !claims.EmailVerified { t.Fatal("email verified = false") }
if claims.DisplayName != "Person Example" { t.Fatalf("display name = %q", claims.DisplayName) }
if claims.AvatarURL != "https://img.example.test/avatar.png" { t.Fatalf("avatar = %q", claims.AvatarURL) }
```

Use JWT payload keys: `sub`, `iss`, `aud`, `azp`, `exp`, `nbf`, `iat`, `email`, `email_verified`, `name`, `picture`, and optional `org_id`.

- [x] **Step 3: Run verifier tests to verify they fail**

Run:

```bash
go test ./go/internal/gateway -run 'TestAuthProviderClerkConstant|TestClerkVerifier' -count=1
```

Expected: FAIL because `AuthProviderClerk`, `NewClerkVerifier`, and `ClerkVerifier.Verify` do not exist.

- [x] **Step 4: Add Clerk provider constant**

In `go/internal/gateway/types.go`, add to the existing provider const block:

```go
AuthProviderClerk AuthProvider = "clerk"
```

- [x] **Step 5: Implement verifier types and constructor**

Create `go/internal/gateway/clerk_verifier.go` with:

```go
package gateway

import (
	"context"
	"crypto/rsa"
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
	Issuer            string
	JWKSURL           string
	Audience          string
	ClientIDs         []string
	KeyCacheTTL       time.Duration
	AllowedClockSkew  time.Duration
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
```

- [x] **Step 6: Implement `Verify` with explicit checks**

In the same file, implement:

```go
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
```

Also implement helpers `decodeJWTPart`, `verifyRS256`, `keyForID`, `refreshKeysLocked`, `validatePayload`, `containsString`, and a `clerkJWTPayload` struct. `verifyRS256` must hash `signingInput` with SHA-256 and call `rsa.VerifyPKCS1v15`. `keyForID` must refresh JWKS once when the cached keys do not contain `kid`.

- [x] **Step 7: Implement claim normalization**

Use this payload type and normalization logic:

```go
type stringList []string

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
```

- [x] **Step 8: Run verifier tests**

Run:

```bash
go test ./go/internal/gateway -run 'TestAuthProviderClerkConstant|TestClerkVerifier' -count=1
```

Expected: PASS.

- [x] **Step 9: Commit**

```bash
git add go/internal/gateway/types.go go/internal/gateway/types_test.go go/internal/gateway/clerk_verifier.go go/internal/gateway/clerk_verifier_test.go
git commit -m "feat: verify clerk jwt tokens"
```

---

## Task 3: Add Clerk exchange endpoint and provider discovery

**Files:**
- Modify: `go/internal/webui/server.go`
- Create: `go/internal/webui/server_auth_clerk_test.go`

- [x] **Step 1: Write failing exchange/provider tests**

Create `go/internal/webui/server_auth_clerk_test.go` with tests that use an in-memory gateway repository and fake Clerk verifier/JWKS:

```go
func TestAuthProvidersIncludesClerkWhenEnabled(t *testing.T) {
	server := newTestServerWithClerkAuth(t, true)
	req := httptest.NewRequest(http.MethodGet, "/api/auth/providers", nil)
	rr := httptest.NewRecorder()
	server.handleAuthProviders(rr, req)
	if rr.Code != http.StatusOK { t.Fatalf("status = %d", rr.Code) }
	body := rr.Body.String()
	for _, want := range []string{`"id":"clerk"`, `"type":"managed_auth"`, `"required":true`, `"google"`, `"apple"`, `"microsoft"`, `"github"`} {
		if !strings.Contains(body, want) { t.Fatalf("providers body missing %s: %s", want, body) }
	}
}

func TestClerkExchangeCreatesRuntimeSession(t *testing.T) {
	server, token := newTestServerWithValidClerkToken(t)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/clerk/exchange", strings.NewReader(`{"token":`+strconv.Quote(token)+`}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "TasteCodeTest/1")
	rr := httptest.NewRecorder()
	server.handleClerkExchange(rr, req)
	if rr.Code != http.StatusOK { t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String()) }
	var got gateway.RuntimeSessionResult
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil { t.Fatal(err) }
	if !strings.HasPrefix(got.Token, "tcsess_") { t.Fatalf("token = %q", got.Token) }
	if got.Session.Provider != gateway.AuthProviderClerk { t.Fatalf("provider = %q", got.Session.Provider) }
	if got.Identity.ProviderSubject != "user_123" { t.Fatalf("subject = %q", got.Identity.ProviderSubject) }
}

func TestClerkExchangeRejectsMissingToken(t *testing.T) {
	server := newTestServerWithClerkAuth(t, true)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/clerk/exchange", strings.NewReader(`{}`))
	rr := httptest.NewRecorder()
	server.handleClerkExchange(rr, req)
	if rr.Code != http.StatusUnauthorized { t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String()) }
	if strings.Contains(rr.Body.String(), "eyJ") { t.Fatal("response leaked token-like data") }
}

func TestClerkExchangeRejectsWhenDisabled(t *testing.T) {
	server := newTestServerWithClerkAuth(t, false)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/clerk/exchange", strings.NewReader(`{"token":"abc.def.ghi"}`))
	rr := httptest.NewRecorder()
	server.handleClerkExchange(rr, req)
	if rr.Code != http.StatusServiceUnavailable { t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String()) }
}
```

Use local helper names that match existing `webui` test setup patterns. If no helper exists, create one in the test file that constructs `Server{cfg: ...}` with a temp sqlite gateway repository and `gateway.NewAuthService(repo, fixedClock)`.

- [x] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./go/internal/webui -run 'TestAuthProvidersIncludesClerk|TestClerkExchange' -count=1
```

Expected: FAIL because the route handler and provider output do not exist.

- [x] **Step 3: Register the route**

In `go/internal/webui/server.go`, near existing auth route registrations, add:

```go
mux.HandleFunc("/api/auth/clerk/exchange", server.handleClerkExchange)
```

- [x] **Step 4: Add Clerk to provider discovery**

In `handleAuthProviders`, append Clerk metadata before dev provider when configured:

```go
clerk := s.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Providers.Clerk
if clerk.Enabled {
	providers = append(providers, map[string]any{
		"id":              gatewaypkg.AuthProviderClerk,
		"label":           "Clerk",
		"type":            "managed_auth",
		"enabled":         true,
		"required":        s.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Required,
		"nativeProviders": []string{"google", "apple", "microsoft", "github"},
	})
}
```

If `ServerConfig` does not expose `RuntimeConfig` at `s.cfg.RuntimeConfig`, use the existing config field used by settings/session handlers. Keep the JSON keys exactly as shown.

- [x] **Step 5: Implement exchange handler**

Add to `server.go` near other auth handlers:

```go
func (s *Server) handleClerkExchange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.cfg.GatewayAuth == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "runtime auth is not configured"})
		return
	}
	clerkCfg := s.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Providers.Clerk
	if !clerkCfg.Enabled {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "clerk auth is disabled"})
		return
	}
	var req struct { Token string `json:"token"` }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if strings.TrimSpace(req.Token) == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "clerk token is required"})
		return
	}
	verifier := gatewaypkg.NewClerkVerifier(gatewaypkg.ClerkVerifierConfig{
		Issuer:           clerkCfg.Issuer,
		JWKSURL:          clerkCfg.JWKSURL,
		Audience:         clerkCfg.Audience,
		ClientIDs:        clerkCfg.ClientIDs,
		KeyCacheTTL:      time.Duration(clerkCfg.KeyCacheTTLSeconds) * time.Second,
		AllowedClockSkew: time.Duration(clerkCfg.AllowedClockSkewSeconds) * time.Second,
	}, nil, time.Now)
	claims, err := verifier.Verify(r.Context(), req.Token)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "clerk token is invalid"})
		return
	}
	result, err := s.issueRuntimeLoginResult(w, r, gatewaypkg.ExternalIdentityInput{
		Provider:        gatewaypkg.AuthProviderClerk,
		ProviderSubject: claims.Subject,
		Email:           claims.Email,
		EmailVerified:   claims.EmailVerified,
		DisplayName:     claims.DisplayName,
		AvatarURL:       claims.AvatarURL,
		Groups:          claims.Groups,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "runtime session could not be created"})
		return
	}
	writeJSON(w, http.StatusOK, result)
}
```

If current `issueRuntimeLogin` writes directly to `ResponseWriter`, refactor it into a helper:

```go
func (s *Server) issueRuntimeLoginResult(w http.ResponseWriter, r *http.Request, input gatewaypkg.ExternalIdentityInput) (gatewaypkg.RuntimeSessionResult, error) {
	user, identity, err := s.cfg.GatewayAuth.UpsertExternalIdentity(r.Context(), input)
	if err != nil { return gatewaypkg.RuntimeSessionResult{}, err }
	return s.cfg.GatewayAuth.IssueRuntimeAuthSession(r.Context(), user, identity, r.UserAgent(), r.RemoteAddr)
}
```

Then have existing Tailscale/dev login call this helper and write JSON exactly as before.

- [x] **Step 6: Run exchange/provider tests**

Run:

```bash
go test ./go/internal/webui -run 'TestAuthProvidersIncludesClerk|TestClerkExchange' -count=1
```

Expected: PASS.

- [x] **Step 7: Commit**

```bash
git add go/internal/webui/server.go go/internal/webui/server_auth_clerk_test.go
git commit -m "feat: exchange clerk tokens for runtime sessions"
```

---

## Task 4: Enforce runtime auth for protected routes when required

**Files:**
- Modify: `go/internal/webui/server.go`
- Modify: `go/internal/webui/server_auth_clerk_test.go`

- [x] **Step 1: Write failing enforcement tests**

Add tests:

```go
func TestAuthRequiredRejectsProtectedEndpointWithoutRuntimeSession(t *testing.T) {
	server := newTestServerWithClerkAuth(t, true)
	server.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Required = true
	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	rr := httptest.NewRecorder()
	server.withPairingAuth(http.HandlerFunc(server.handleSession)).ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
}

func TestAuthRequiredAllowsBootstrapAuthEndpoints(t *testing.T) {
	server := newTestServerWithClerkAuth(t, true)
	server.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Required = true
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/health"},
		{http.MethodGet, "/api/auth/providers"},
		{http.MethodGet, "/api/auth/me"},
		{http.MethodPost, "/api/auth/logout"},
		{http.MethodPost, "/api/auth/clerk/exchange"},
	} {
		if !isPairingPath(tc.path) {
			t.Fatalf("%s should be bootstrap-reachable", tc.path)
		}
	}
}

func TestAuthRequiredAllowsProtectedEndpointWithRuntimeSession(t *testing.T) {
	server, runtimeToken := newTestServerWithRuntimeSession(t)
	server.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Required = true
	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.Header.Set("Authorization", "Bearer "+runtimeToken)
	rr := httptest.NewRecorder()
	server.withPairingAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })).ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
}
```

- [x] **Step 2: Run enforcement tests to verify they fail**

Run:

```bash
go test ./go/internal/webui -run 'TestAuthRequired' -count=1
```

Expected: FAIL if `auth.required` is not yet wired into route protection.

- [x] **Step 3: Wire `auth.required` into `requiresPairingAuth`**

In `requiresPairingAuth`, add the config check before environment/public URL checks:

```go
if s.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Required {
	return true
}
```

Keep existing explicit pairing/public URL behavior intact.

- [x] **Step 4: Ensure bootstrap auth paths include Clerk exchange**

Update `isPairingPath` to keep auth endpoints public:

```go
return path == "/api/pairing" ||
	path == "/api/pairing/verify" ||
	path == "/api/health" ||
	path == "/api/gateway/status" ||
	strings.HasPrefix(path, "/api/auth/")
```

If this already exists, confirm `/api/auth/clerk/exchange` is covered by the prefix and do not change it.

- [x] **Step 5: Run webui auth tests**

Run:

```bash
go test ./go/internal/webui -run 'TestAuthRequired|TestClerkExchange|TestAuthProvidersIncludesClerk' -count=1
```

Expected: PASS.

- [x] **Step 6: Commit**

```bash
git add go/internal/webui/server.go go/internal/webui/server_auth_clerk_test.go
git commit -m "feat: require runtime auth when configured"
```

---

## Task 5: Extend Flutter auth models and API client

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart` or create it
- Modify: `clients/flutter/tastecode_ui/test/taste_code_api_test.dart` or create it

- [ ] **Step 1: Write failing model tests**

Add tests:

```dart
test('RuntimeAuthProvider parses Clerk metadata', () {
  final provider = RuntimeAuthProvider.fromJson({
    'id': 'clerk',
    'label': 'Clerk',
    'type': 'managed_auth',
    'enabled': true,
    'required': true,
    'nativeProviders': ['google', 'apple', 'microsoft', 'github'],
  });

  expect(provider.id, 'clerk');
  expect(provider.label, 'Clerk');
  expect(provider.type, 'managed_auth');
  expect(provider.enabled, isTrue);
  expect(provider.required, isTrue);
  expect(provider.nativeProviders, ['google', 'apple', 'microsoft', 'github']);
});
```

Add exchange result parsing test using a response with `token`, `session`, `user`, and `identity`; assert `token == 'tcsess_test'` and `identity.provider == 'clerk'`.

- [ ] **Step 2: Write failing API exchange/logout tests**

Using the existing fake HTTP/test pattern for `TasteCodeApi`, add:

```dart
test('exchangeClerkToken posts token and returns runtime session result', () async {
  final api = TasteCodeApi(baseUrl: serverUrl);
  server.enqueueJson({
    'token': 'tcsess_test',
    'session': {'id': 'sess_1', 'user_id': 'user_1', 'identity_id': 'ident_1', 'provider': 'clerk', 'created_at': now, 'last_seen_at': now, 'expires_at': later},
    'user': {'id': 'user_1', 'primary_email': 'person@example.com', 'display_name': 'Person', 'created_at': now, 'last_seen_at': now},
    'identity': {'id': 'ident_1', 'user_id': 'user_1', 'provider': 'clerk', 'provider_subject': 'user_123', 'email': 'person@example.com', 'email_verified': true, 'display_name': 'Person', 'created_at': now, 'last_seen_at': now}
  });

  final result = await api.exchangeClerkToken('clerk.jwt.value');

  expect(server.lastRequest.path, '/api/auth/clerk/exchange');
  expect(server.lastRequest.method, 'POST');
  expect(server.lastRequest.body, contains('clerk.jwt.value'));
  expect(result.token, 'tcsess_test');
  expect(result.identity.provider, 'clerk');
});

test('logoutRuntimeAuth clears server session without logging token', () async {
  final api = TasteCodeApi(baseUrl: serverUrl, runtimeAuthToken: 'tcsess_secret');
  server.enqueueJson({'ok': true});
  await api.logoutRuntimeAuth();
  expect(server.lastRequest.path, '/api/auth/logout');
  expect(server.lastRequest.headers['authorization'], 'Bearer tcsess_secret');
});
```

Adapt `server.enqueueJson` to the existing fake server helper in this test suite.

- [ ] **Step 3: Run Flutter model/API tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/taste_code_api_test.dart
```

Expected: FAIL because fields/methods do not exist.

- [ ] **Step 4: Extend `RuntimeAuthProvider`**

In `runtime_models.dart`, add fields:

```dart
final bool required;
final List<String> nativeProviders;
```

Update constructor defaults:

```dart
this.required = false,
this.nativeProviders = const [],
```

Update `fromJson`:

```dart
required: json['required'] == true,
nativeProviders: (json['nativeProviders'] as List<dynamic>? ?? const [])
    .map((value) => value.toString())
    .where((value) => value.trim().isNotEmpty)
    .toList(growable: false),
```

- [ ] **Step 5: Add exchange result model if missing**

Add:

```dart
class RuntimeAuthExchangeResult {
  const RuntimeAuthExchangeResult({
    required this.token,
    required this.session,
    required this.user,
    required this.identity,
  });

  final String token;
  final RuntimeSession session;
  final RuntimeUser user;
  final RuntimeIdentity identity;

  factory RuntimeAuthExchangeResult.fromJson(Map<String, dynamic> json) {
    return RuntimeAuthExchangeResult(
      token: json['token']?.toString() ?? '',
      session: RuntimeSession.fromJson(json['session'] as Map<String, dynamic>? ?? const {}),
      user: RuntimeUser.fromJson(json['user'] as Map<String, dynamic>? ?? const {}),
      identity: RuntimeIdentity.fromJson(json['identity'] as Map<String, dynamic>? ?? const {}),
    );
  }
}
```

Use the actual existing model class names for runtime session/user/identity if they differ; do not duplicate equivalent classes.

- [ ] **Step 6: Add API methods**

In `TasteCodeApi`, add:

```dart
Future<RuntimeAuthExchangeResult> exchangeClerkToken(String token) async {
  final response = await _postJson('/api/auth/clerk/exchange', {'token': token});
  return RuntimeAuthExchangeResult.fromJson(response);
}

Future<void> logoutRuntimeAuth() async {
  await _postJson('/api/auth/logout', const <String, Object?>{});
}
```

Use the existing private request helper names. Ensure request logging, exceptions, and debug messages never include `token` or `runtimeAuthToken` values.

- [ ] **Step 7: Run Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/taste_code_api_test.dart
```

Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/taste_code_api_test.dart
git commit -m "feat: add flutter clerk auth exchange models"
```

---

## Task 6: Add Flutter auth controller and token storage

**Files:**
- Modify: `clients/flutter/tastecode_ui/pubspec.yaml`
- Create: `clients/flutter/tastecode_ui/lib/src/auth/runtime_token_store.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/auth/clerk_auth_client.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/auth/auth_controller.dart`
- Create: `clients/flutter/tastecode_ui/test/auth_controller_test.dart`

- [ ] **Step 1: Add dependencies**

In `pubspec.yaml`, add secure storage:

```yaml
dependencies:
  flutter_secure_storage: ^9.2.2
```

Add the Clerk SDK selected for Flutter support. If the SDK supports iOS but not macOS, keep the Clerk production implementation behind `ClerkAuthClient` and add a macOS browser handoff implementation in the same adapter boundary. Do not import SDK types outside `clerk_auth_client.dart`.

- [ ] **Step 2: Write failing controller tests**

Create `test/auth_controller_test.dart` with fake Clerk client, fake token store, and fake API. Cover:

```dart
test('starts signedOut when Clerk has no session', () async { ... expect(controller.state.kind, AuthStateKind.signedOut); });
test('exchanges Clerk JWT and becomes authenticated', () async { ... expect(controller.state.kind, AuthStateKind.authenticated); expect(store.savedToken, 'tcsess_test'); });
test('expired runtime token triggers re-exchange', () async { ... api.authMeReturnsAuthenticated = false; expect(api.exchangeCount, 1); });
test('logout clears runtime token and signs out Clerk', () async { ... expect(store.savedToken, isNull); expect(clerk.signedOut, isTrue); });
test('exchange error enters authError without token text', () async { ... expect(controller.state.message, isNot(contains('clerk.jwt'))); });
```

Use the exact enum names from Step 4.

- [ ] **Step 3: Run controller tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/auth_controller_test.dart
```

Expected: FAIL because auth classes do not exist.

- [ ] **Step 4: Implement token store**

Create `runtime_token_store.dart`:

```dart
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

class RuntimeTokenStore {
  RuntimeTokenStore({FlutterSecureStorage? storage})
      : _storage = storage ?? const FlutterSecureStorage();

  static const _key = 'tastecode.runtimeAuthToken';
  final FlutterSecureStorage _storage;

  Future<String?> read() async {
    final value = await _storage.read(key: _key);
    final trimmed = value?.trim() ?? '';
    return trimmed.isEmpty ? null : trimmed;
  }

  Future<void> write(String token) async {
    final trimmed = token.trim();
    if (trimmed.isEmpty) {
      await clear();
      return;
    }
    await _storage.write(key: _key, value: trimmed);
  }

  Future<void> clear() => _storage.delete(key: _key);
}
```

- [ ] **Step 5: Implement Clerk adapter interface**

Create `clerk_auth_client.dart`:

```dart
class ClerkAccount {
  const ClerkAccount({required this.id, this.email = '', this.displayName = '', this.avatarUrl = ''});
  final String id;
  final String email;
  final String displayName;
  final String avatarUrl;
}

abstract class ClerkAuthClient {
  Future<bool> hasActiveSession();
  Future<String?> currentSessionToken();
  Future<ClerkAccount?> currentAccount();
  Future<void> signInWithProvider(String provider);
  Future<void> signOut();
}
```

Add production implementation below the interface using the selected Clerk SDK. Keep constructor configuration public-key/issuer-only; no secrets in Flutter.

- [ ] **Step 6: Implement auth state and controller**

Create `auth_controller.dart`:

```dart
enum AuthStateKind { checkingAuth, signedOut, exchangingToken, authenticated, authError }

class TasteCodeAuthState {
  const TasteCodeAuthState(this.kind, {this.account, this.message = ''});
  final AuthStateKind kind;
  final ClerkAccount? account;
  final String message;
}

class TasteCodeAuthController extends ChangeNotifier {
  TasteCodeAuthController({required this.clerk, required this.apiFactory, required this.tokenStore});

  final ClerkAuthClient clerk;
  final TasteCodeApi Function(String? runtimeToken) apiFactory;
  final RuntimeTokenStore tokenStore;

  TasteCodeAuthState _state = const TasteCodeAuthState(AuthStateKind.checkingAuth);
  TasteCodeAuthState get state => _state;

  Future<void> start() async {
    _set(const TasteCodeAuthState(AuthStateKind.checkingAuth));
    final hasSession = await clerk.hasActiveSession();
    if (!hasSession) {
      await tokenStore.clear();
      _set(const TasteCodeAuthState(AuthStateKind.signedOut));
      return;
    }
    await _exchangeCurrentClerkToken();
  }

  Future<void> signIn(String provider) async {
    await clerk.signInWithProvider(provider);
    await _exchangeCurrentClerkToken();
  }

  Future<void> retryExchange() => _exchangeCurrentClerkToken();

  Future<void> logout() async {
    final token = await tokenStore.read();
    if (token != null) {
      try { await apiFactory(token).logoutRuntimeAuth(); } catch (_) {}
    }
    await tokenStore.clear();
    await clerk.signOut();
    _set(const TasteCodeAuthState(AuthStateKind.signedOut));
  }

  Future<void> _exchangeCurrentClerkToken() async {
    _set(const TasteCodeAuthState(AuthStateKind.exchangingToken));
    try {
      final clerkToken = await clerk.currentSessionToken();
      if (clerkToken == null || clerkToken.trim().isEmpty) {
        await tokenStore.clear();
        _set(const TasteCodeAuthState(AuthStateKind.signedOut));
        return;
      }
      final result = await apiFactory(null).exchangeClerkToken(clerkToken);
      await tokenStore.write(result.token);
      _set(TasteCodeAuthState(AuthStateKind.authenticated, account: await clerk.currentAccount()));
    } catch (_) {
      await tokenStore.clear();
      _set(const TasteCodeAuthState(AuthStateKind.authError, message: 'Could not sign in to the local TasteCode runtime. Please retry.'));
    }
  }

  void _set(TasteCodeAuthState next) {
    _state = next;
    notifyListeners();
  }
}
```

Import the actual `TasteCodeApi` file. If `TasteCodeApi` is in `runtime_models.dart`, import that file.

- [ ] **Step 7: Run controller tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/auth_controller_test.dart
```

Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add clients/flutter/tastecode_ui/pubspec.yaml clients/flutter/tastecode_ui/pubspec.lock clients/flutter/tastecode_ui/lib/src/auth clients/flutter/tastecode_ui/test/auth_controller_test.dart
git commit -m "feat: add flutter auth controller"
```

---

## Task 7: Add Flutter auth shell UI and gate app startup

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/auth/auth_shell.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: root app/home files under `clients/flutter/tastecode_ui/lib/src/app/`
- Create: `clients/flutter/tastecode_ui/test/auth_shell_test.dart`

- [ ] **Step 1: Write failing widget tests**

Create tests:

```dart
testWidgets('signed out shows auth shell instead of runtime UI', (tester) async {
  final controller = FakeAuthController(const TasteCodeAuthState(AuthStateKind.signedOut));
  await tester.pumpWidget(MaterialApp(home: AuthGate(controller: controller, child: const Text('Runtime UI'))));
  expect(find.text('Sign in to TasteCode'), findsOneWidget);
  expect(find.text('Runtime UI'), findsNothing);
});

testWidgets('authenticated shows runtime UI', (tester) async {
  final controller = FakeAuthController(const TasteCodeAuthState(AuthStateKind.authenticated));
  await tester.pumpWidget(MaterialApp(home: AuthGate(controller: controller, child: const Text('Runtime UI'))));
  expect(find.text('Runtime UI'), findsOneWidget);
});

testWidgets('auth error offers retry', (tester) async {
  final controller = FakeAuthController(const TasteCodeAuthState(AuthStateKind.authError, message: 'Could not sign in'));
  await tester.pumpWidget(MaterialApp(home: AuthGate(controller: controller, child: const Text('Runtime UI'))));
  expect(find.text('Could not sign in'), findsOneWidget);
  await tester.tap(find.text('Retry'));
  expect(controller.retryCount, 1);
});
```

- [ ] **Step 2: Run widget tests to verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/auth_shell_test.dart
```

Expected: FAIL because `AuthGate`/shell widgets do not exist.

- [ ] **Step 3: Implement `AuthGate`**

Create `auth_shell.dart`:

```dart
class AuthGate extends StatelessWidget {
  const AuthGate({super.key, required this.controller, required this.child});

  final TasteCodeAuthController controller;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: controller,
      builder: (context, _) {
        final state = controller.state;
        switch (state.kind) {
          case AuthStateKind.checkingAuth:
          case AuthStateKind.exchangingToken:
            return const _AuthLoadingView();
          case AuthStateKind.signedOut:
            return _SignInView(onSignIn: controller.signIn);
          case AuthStateKind.authError:
            return _AuthErrorView(message: state.message, onRetry: controller.retryExchange);
          case AuthStateKind.authenticated:
            return child;
        }
      },
    );
  }
}
```

Implement `_AuthLoadingView`, `_SignInView`, and `_AuthErrorView` in the same file. `_SignInView` must render buttons with labels:

- `Continue with Google`
- `Continue with Apple`
- `Continue with Microsoft`
- `Continue with GitHub`

Each calls `onSignIn` with `google`, `apple`, `microsoft`, or `github`.

- [ ] **Step 4: Gate app root**

In `main.dart` or the current root app widget, instantiate:

```dart
final authController = TasteCodeAuthController(
  clerk: productionClerkAuthClient,
  tokenStore: RuntimeTokenStore(),
  apiFactory: (runtimeToken) => TasteCodeApi(baseUrl: runtimeBaseUrl, runtimeAuthToken: runtimeToken ?? ''),
);
unawaited(authController.start());
```

Wrap the existing home/runtime UI:

```dart
AuthGate(
  controller: authController,
  child: ExistingTasteCodeHome(...),
)
```

Do not initialize protected runtime fetches before the authenticated child is built. Pass the stored runtime token into the `TasteCodeApi` used by the existing home once authenticated.

- [ ] **Step 5: Add account display/logout entry point**

In the app bar/sidebar component that already shows server/runtime controls, add a compact signed-in display when `AuthStateKind.authenticated`:

```dart
Text(controller.state.account?.email ?? controller.state.account?.displayName ?? 'Signed in')
TextButton(onPressed: controller.logout, child: const Text('Sign out'))
```

- [ ] **Step 6: Run widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/auth_shell_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/app clients/flutter/tastecode_ui/lib/src/auth/auth_shell.dart clients/flutter/tastecode_ui/test/auth_shell_test.dart
git commit -m "feat: gate flutter app with auth shell"
```

---

## Task 8: Full integration, security checks, and docs

**Files:**
- Modify: `docs/superpowers/specs/2026-05-12-clerk-native-sso-design.md` only if implementation decisions need a short note
- Modify: README/config docs if this repo has a user-facing settings reference for `.tastecode/settings.json`

- [ ] **Step 1: Run Go auth test suite**

Run:

```bash
go test ./go/internal/config ./go/internal/gateway ./go/internal/webui -count=1
```

Expected: PASS.

- [ ] **Step 2: Run Flutter auth tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/taste_code_api_test.dart test/auth_controller_test.dart test/auth_shell_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run token leak scan**

Run:

```bash
rg -n "clerk\.jwt|tcsess_secret|fmt\.Print.*token|debugPrint\(.*token|print\(.*token|log\..*token" /Users/dev/autobytaste/taste-code/go /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib
```

Expected: no production code prints tokens. Test fixtures may include static fake tokens only in test files.

- [ ] **Step 4: Run broader package tests**

Run:

```bash
go test ./go/internal/... -count=1
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: PASS. If unrelated existing tests fail, capture exact failing package/test names in the final handoff.

- [ ] **Step 5: Document config example**

Add this JSON example to the existing settings/config documentation:

```json
{
  "auth": {
    "required": true,
    "providers": {
      "clerk": {
        "enabled": true,
        "issuer": "https://your-clerk-instance.clerk.accounts.dev",
        "jwksURL": "https://your-clerk-instance.clerk.accounts.dev/.well-known/jwks.json",
        "audience": "tastecode",
        "clientIDs": ["tastecode-macos", "tastecode-ios"],
        "keyCacheTTLSeconds": 3600,
        "allowedClockSkewSeconds": 60
      }
    }
  }
}
```

State that Clerk is disabled by default and that `auth.required=true` makes local protected runtime endpoints require a valid TasteCode `tcsess_` session.

- [ ] **Step 6: Commit**

```bash
git add docs README.md go/internal/config go/internal/gateway go/internal/webui clients/flutter/tastecode_ui
git commit -m "docs: describe clerk runtime auth setup"
```

---

## Self-Review Notes

- Spec coverage: Tasks cover config, Clerk verifier, exchange endpoint, runtime enforcement, provider discovery, Flutter startup state machine, secure runtime token storage, auth shell UI, logout, current account display, and tests for Go/Flutter requirements.
- Intentional v1 limits preserved: no TasteCode org roles, no team project sharing, no billing, no hosted auth broker.
- Security coverage: verifier rejects invalid token classes, JWKS cache refresh is tested, Clerk token only exchanges for local `tcsess_`, protected APIs validate runtime sessions, and token leak scan is included.
- Placeholder scan: no unresolved placeholder markers or vague deferred-work instructions; SDK selection is constrained behind `ClerkAuthClient` because actual macOS Clerk SDK support must be confirmed at implementation time without leaking SDK types across the app.
