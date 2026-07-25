// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package licensedomain

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/autobytaste-lab/tastecode-go/internal/license"
)

// LicenseClaims is the server-side alias for license.Claims. The server
// constructs these, the signer signs them, and the desktop runtime parses
// them back into license.Claims. Defining an alias (rather than re-using the
// type directly) keeps the server's public API self-documenting and lets the
// two packages evolve independently if their wire-format needs diverge.
type LicenseClaims = license.Claims

// LicenseFeature is the server-side alias for license.FeatureFlag.
type LicenseFeature = license.FeatureFlag

// Re-export common feature constants so server code does not need to import
// internal/license directly just to reference them.
var (
	FeatureLocalRuntime = license.FeatureLocalRuntime
	FeatureAgents       = license.FeatureAgents
	FeaturePlugins      = license.FeaturePlugins
	FeatureMobilePair   = license.FeatureMobilePair
	FeatureTeamAdmin    = license.FeatureTeamAdmin
)

// SignLicenseToken signs claims with privateKey under the given kid, returning
// the compact token. It delegates to license.Sign so the server and client
// agree byte-for-byte on the token format.
func SignLicenseToken(claims LicenseClaims, kid string, privateKey ed25519.PrivateKey) (string, error) {
	return license.Sign(claims, kid, privateKey)
}

// HashToken returns the base64url SHA-256 of a signed token. Stored on the
// Issuance row so the server can look up and revoke tokens by hash without
// storing the token itself (which would let a DB reader redeem it).
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// errEmptyClaims is returned when the service attempts to sign claims that
// lack required identity fields. Used internally; surfaced to the caller as a
// 500 via the HTTP layer.
var errEmptyClaims = errors.New("licensedomain: claims missing required fields")

// claimsSanityCheck enforces the minimum fields a license needs to be useful
// on the client: a license id, device id, device thumbprint, and expiry.
func claimsSanityCheck(c LicenseClaims) error {
	if c.LicenseID == "" || c.DeviceID == "" || c.DevicePubkeyThumbprint == "" {
		return fmt.Errorf("%w: license_id/device_id/device_pubkey_thumbprint required", errEmptyClaims)
	}
	if c.ExpiresAt == 0 {
		return fmt.Errorf("%w: expires_at required", errEmptyClaims)
	}
	return nil
}
