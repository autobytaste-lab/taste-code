// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package licensedomain

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Signer signs license tokens using the licensing server's Ed25519 private
// key. The matching public key is embedded in the desktop runtime's trusted
// keyring (internal/license/embedded_pubkeys.go).
//
// The private key MUST NOT live in source control or in the binary. It is
// loaded from the TASTECODE_LICENSE_SIGNING_KEY environment variable (or a
// KMS-backed loader wired by the operator) at server startup. A server that
// fails to load a key refuses to start — issuing unsigned licenses would
// silently break every client.
type Signer struct {
	keyID     string
	private   ed25519.PrivateKey
	public    ed25519.PublicKey
	thumbprint string
}

// KeyID returns the kid this signer stamps into issued tokens.
func (s *Signer) KeyID() string { return s.keyID }

// PublicKey returns the verifying public key, for diagnostics or rotation.
func (s *Signer) PublicKey() ed25519.PublicKey { return s.public }

// Thumbprint returns the base64url SHA-256 of the public key.
func (s *Signer) Thumbprint() string { return s.thumbprint }

// SignLicense builds the Claims payload and returns a signed compact token
// using internal/license.Sign. The caller supplies the claims; Signer adds
// nothing beyond the signature and key id.
func (s *Signer) SignLicense(claims LicenseClaims) (string, error) {
	return SignLicenseToken(claims, s.keyID, s.private)
}

// NewSignerFromHex constructs a Signer from a hex-encoded Ed25519 private key.
// keyID is the kid stamped into issued token headers; it must match a kid the
// desktop runtime's embedded keyring trusts.
func NewSignerFromHex(keyID, hexPrivateKey string) (*Signer, error) {
	keyID = strings.TrimSpace(keyID)
	if keyID == "" {
		return nil, errors.New("licensedomain: empty key id")
	}
	raw, err := hex.DecodeString(strings.TrimSpace(hexPrivateKey))
	if err != nil {
		return nil, fmt.Errorf("licensedomain: decode signing key: %w", err)
	}
	if len(raw) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("licensedomain: signing key wrong size: %d (want %d)", len(raw), ed25519.PrivateKeySize)
	}
	priv := ed25519.PrivateKey(raw)
	pub := priv.Public().(ed25519.PublicKey)
	return &Signer{
		keyID:      keyID,
		private:    priv,
		public:     pub,
		thumbprint: pubkeyThumbprint(pub),
	}, nil
}

// NewSignerFromEnv loads the signing key from TASTECODE_LICENSE_SIGNING_KEY
// (hex) and the kid from TASTECODE_LICENSE_SIGNING_KEY_ID (defaulting to
// "v1"). Returns an error if the key is missing or malformed — the caller
// must treat this as fatal.
func NewSignerFromEnv() (*Signer, error) {
	hexKey := strings.TrimSpace(os.Getenv("TASTECODE_LICENSE_SIGNING_KEY"))
	if hexKey == "" {
		return nil, errors.New("licensedomain: TASTECODE_LICENSE_SIGNING_KEY is not set; refusing to start without a signing key")
	}
	kid := strings.TrimSpace(os.Getenv("TASTECODE_LICENSE_SIGNING_KEY_ID"))
	if kid == "" {
		kid = "v1"
	}
	return NewSignerFromHex(kid, hexKey)
}

// pubkeyThumbprint mirrors internal/license.PubkeyThumbprint so the server
// and client agree on the thumbprint format without an import cycle
// (internal/license already imports nothing from licensedomain).
func pubkeyThumbprint(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
