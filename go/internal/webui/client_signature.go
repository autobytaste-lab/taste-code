// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package webui provides Flutter client signature middleware for the TasteCode
// runtime API, restricting API interactions to the Flutter TasteCode UI only.
package webui

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ClientSignatureConfig holds configuration for Flutter client verification.
type ClientSignatureConfig struct {
	// ClientID is the accepted client ID from the Flutter build.
	ClientID string

	// ClientSecret is the shared secret for HMAC verification.
	ClientSecret string

	// RequireFlutterClient, when true, rejects requests that lack a
	// valid client signature. When false the middleware is opt-in and
	// existing clients (curl, scripts, browser) continue to work.
	RequireFlutterClient bool

	// TimestampToleranceSeconds is the maximum age (in seconds) of a signed
	// request before it is rejected as expired.
	TimestampToleranceSeconds int64
}

// DefaultClientSignatureConfig returns the default client signature config.
func DefaultClientSignatureConfig() ClientSignatureConfig {
	return ClientSignatureConfig{
		TimestampToleranceSeconds: 60,
	}
}

// ClientSignatureConfigFromEnv reads client signature configuration from
// environment variables.
func ClientSignatureConfigFromEnv() ClientSignatureConfig {
	cfg := DefaultClientSignatureConfig()

	cfg.ClientID = strings.TrimSpace(os.Getenv("TASTECODE_FLUTTER_CLIENT_ID"))
	cfg.ClientSecret = strings.TrimSpace(os.Getenv("TASTECODE_FLUTTER_CLIENT_SECRET"))

	if v := strings.TrimSpace(os.Getenv("TASTECODE_REQUIRE_FLUTTER_CLIENT")); v == "1" || v == "true" {
		cfg.RequireFlutterClient = true
	}

	if v := strings.TrimSpace(os.Getenv("TASTECODE_FLUTTER_TIMESTAMP_TOLERANCE_SECONDS")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			cfg.TimestampToleranceSeconds = n
		}
	}

	return cfg
}

// isFlutterClientConfigured reports whether the server has a Flutter client
// identity configured. Returns false when no client ID is set.
func isFlutterClientConfigured() bool {
	return ClientSignatureConfigFromEnv().ClientID != "" &&
		ClientSignatureConfigFromEnv().ClientSecret != ""
}

// clientSignatureHeaderName is the HTTP header that carries the HMAC-SHA256
// signature of each request.
const clientSignatureHeaderName = "X-TasteCode-Client-Signature"

// clientIDHeaderName is the HTTP header that carries the Flutter client ID.
const clientIDHeaderName = "X-TasteCode-Client-ID"

// clientTimestampHeaderName is the HTTP header that carries the Unix epoch
// timestamp of the request.
const clientTimestampHeaderName = "X-TasteCode-Client-Timestamp"

// clientNonceHeaderName is the HTTP header that carries a random nonce to
// prevent replay attacks from intercepted headers.
const clientNonceHeaderName = "X-TasteCode-Client-Nonce"

// validateClientSignature checks the client signature headers against the
// configured client ID and secret. Returns true when the signature is valid.
func validateClientSignature(r *http.Request, cfg ClientSignatureConfig) bool {
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return false
	}

	// Extract headers
	providedClientID := strings.TrimSpace(r.Header.Get(clientIDHeaderName))
	providedSignature := strings.TrimSpace(r.Header.Get(clientSignatureHeaderName))
	providedTimestampStr := strings.TrimSpace(r.Header.Get(clientTimestampHeaderName))
	providedNonce := strings.TrimSpace(r.Header.Get(clientNonceHeaderName))

	// All four fields must be present
	if providedClientID == "" || providedSignature == "" ||
		providedTimestampStr == "" || providedNonce == "" {
		return false
	}

	// Verify client ID matches
	if !secureCompare(providedClientID, cfg.ClientID) {
		return false
	}

	// Verify timestamp is within tolerance
	providedTimestamp, err := strconv.ParseInt(providedTimestampStr, 10, 64)
	if err != nil {
		return false
	}
	now := time.Now().Unix()
	diff := now - providedTimestamp
	if diff < 0 {
		diff = -diff
	}
	if diff > cfg.TimestampToleranceSeconds {
		return false
	}

	// Verify nonce is non-empty (random hex)
	if providedNonce == "" || len(providedNonce) < 8 {
		return false
	}

	// Compute the expected signature: HMAC-SHA256(clientSecret, clientID:path:timestamp:nonce)
	path := r.URL.Path
	signingInput := fmt.Sprintf("%s:%s:%d:%s", providedClientID, path, providedTimestamp, providedNonce)
	h := hmac.New(sha256.New, []byte(cfg.ClientSecret))
	h.Write([]byte(signingInput))
	expectedSignature := hex.EncodeToString(h.Sum(nil))

	return secureCompare(providedSignature, expectedSignature)
}

// withClientSignature returns middleware that validates the Flutter client
// signature header on every API request. When enforced, requests without a
// valid signature are rejected with 403. When not enforced the middleware is
// a no-op so existing clients continue to work.
//
// This middleware sits OUTSIDE withPairingAuth in the chain because client
// verification is a prerequisite — even a valid auth token is rejected when
// the client signature is missing/invalid and enforcement is enabled.
func (s *Server) withClientSignature(next http.Handler) http.Handler {
	cfg := ClientSignatureConfigFromEnv()
	if !cfg.RequireFlutterClient {
		// Not enforced — delegate to next middleware in the chain.
		return next
	}
	if !isFlutterClientConfigured() {
		// No client config — nothing to enforce, skip to next.
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only enforce on API routes.
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}

		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}

		if !validateClientSignature(r, cfg) {
			log.Println("[client-sig] rejected request: invalid client signature, IP:", requestIP(r))
			writeJSON(w, http.StatusForbidden, map[string]any{
				"error": "flutter_client_required",
				"message": "this endpoint requires the TasteCode Flutter client. " +
					"API access from other applications is disabled.",
			})
			return
		}

		next.ServeHTTP(w, r)
	})
}

// validClientSignatureAuth is used inside withPairingAuth to accept a valid
// client signature as an alternative auth method (when enforcement is NOT enabled).
// This allows the client signature headers to be used as an auth method in
// the non-enforced case, providing backwards compatibility.
func (s *Server) validClientSignatureAuth(r *http.Request) bool {
	cfg := ClientSignatureConfigFromEnv()
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return false
	}
	return validateClientSignature(r, cfg)
}

// recordClientSignature tracks the most recent successful client signatures
// for debugging and audit purposes.
type clientSignatureTracker struct {
	mu       sync.Mutex
	lastSeen time.Time
	clientID string
	IP       string
}

var clientSignatureAudit = &clientSignatureTracker{}

// recordClientSignatureRecord records a successful client signature for audit.
func recordClientSignatureRecord(clientID, ip string) {
	clientSignatureAudit.mu.Lock()
	defer clientSignatureAudit.mu.Unlock()
	clientSignatureAudit.lastSeen = time.Now()
	clientSignatureAudit.clientID = clientID
	clientSignatureAudit.IP = ip
}
