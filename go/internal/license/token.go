// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package license

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// rawToken is the in-memory representation split into its three base64url
// segments plus the decoded signature. It is internal to parsing/signing.
type rawToken struct {
	headerSegment  string
	payloadSegment string
	signature      []byte
	signingInput   []byte // headerSegment + "." + payloadSegment
}

// Sign produces a compact token: base64url(header).base64url(payload).base64url(signature).
//
// The signature is computed over the ASCII bytes of "header.payload" (the JWS
// signing input). It uses Ed25519, which signs deterministically — there is no
// random nonce in the signature itself, so two signings of identical claims
// with identical headers produce identical tokens. Per-issuance uniqueness is
// provided by Claims.Nonce, which the verifier enforces via the replay cache.
func Sign(claims Claims, keyID string, privateKey ed25519.PrivateKey) (string, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return "", fmt.Errorf("license: invalid private key size %d", len(privateKey))
	}
	header := Header{Algorithm: Algorithm, KeyID: keyID, TokenType: TokenType}

	headerSegment, err := encodeJSON(header)
	if err != nil {
		return "", fmt.Errorf("license: encode header: %w", err)
	}
	payloadSegment, err := encodeJSON(claims)
	if err != nil {
		return "", fmt.Errorf("license: encode claims: %w", err)
	}

	signingInput := []byte(headerSegment + "." + payloadSegment)
	sig := ed25519.Sign(privateKey, signingInput)
	return headerSegment + "." + payloadSegment + "." + encodeSegment(sig), nil
}

// ParseAndVerify splits the token, looks up the public key by kid via the
// provided KeyResolver, and verifies the Ed25519 signature. It returns the
// decoded Header and Claims on success.
//
// ParseAndVerify only authenticates the token. Higher-level policy checks
// (audience, expiry, device binding, replay) live in Verifier.Verify.
func ParseAndVerify(token string, resolve KeyResolver) (Header, Claims, error) {
	raw, err := splitToken(token)
	if err != nil {
		return Header{}, Claims{}, &VerifyError{Reason: ErrMalformed, Err: err}
	}

	var header Header
	if err := decodeJSON(raw.headerSegment, &header); err != nil {
		return Header{}, Claims{}, &VerifyError{Reason: ErrMalformed, Err: fmt.Errorf("decode header: %w", err)}
	}
	if header.TokenType != TokenType {
		return Header{}, Claims{}, &VerifyError{Reason: ErrMalformed, Err: fmt.Errorf("unexpected typ %q", header.TokenType)}
	}
	if header.Algorithm != Algorithm {
		return Header{}, Claims{}, &VerifyError{Reason: ErrUnsupportedAlg, Err: fmt.Errorf("unsupported alg %q", header.Algorithm)}
	}

	publicKey, ok := resolve.PublicKey(header.KeyID)
	if !ok {
		return Header{}, Claims{}, &VerifyError{Reason: ErrUnknownKey, Err: fmt.Errorf("kid %q", header.KeyID)}
	}
	if len(publicKey) != ed25519.PublicKeySize {
		return Header{}, Claims{}, &VerifyError{Reason: ErrUnknownKey, Err: fmt.Errorf("public key size %d", len(publicKey))}
	}

	if !ed25519.Verify(publicKey, raw.signingInput, raw.signature) {
		return Header{}, Claims{}, &VerifyError{Reason: ErrBadSignature}
	}

	var claims Claims
	if err := decodeJSON(raw.payloadSegment, &claims); err != nil {
		return Header{}, Claims{}, &VerifyError{Reason: ErrMalformed, Err: fmt.Errorf("decode claims: %w", err)}
	}
	return header, claims, nil
}

// splitToken parses "h.p.s" into its parts. The signing input (h + "." + p)
// is preserved as raw bytes so the signature comparison is byte-exact against
// what the signer originally signed.
func splitToken(token string) (rawToken, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return rawToken{}, fmt.Errorf("expected 3 segments, got %d", len(parts))
	}
	raw := rawToken{
		headerSegment:  parts[0],
		payloadSegment: parts[1],
		signingInput:   []byte(parts[0] + "." + parts[1]),
	}
	sig, err := decodeSegment(parts[2])
	if err != nil {
		return rawToken{}, fmt.Errorf("decode signature: %w", err)
	}
	raw.signature = sig
	return raw, nil
}

// encodeSegment returns the unpadded base64url encoding of b.
func encodeSegment(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

// decodeSegment is the inverse of encodeSegment.
func decodeSegment(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(s)
}

// encodeJSON marshals v and returns its unpadded base64url encoding.
func encodeJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	// json.Marshal already produces canonical field ordering (struct order),
	// so identical structs encode to identical bytes.
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// decodeJSON is the inverse of encodeJSON.
func decodeJSON(segment string, v any) error {
	raw, err := base64.RawURLEncoding.DecodeString(segment)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// PubkeyThumbprint returns the SHA-256 thumbprint (base64url, unpadded) of a
// DER/ raw Ed25519 public key. This is the value embedded in
// Claims.DevicePubkeyThumbprint for device binding.
func PubkeyThumbprint(publicKey ed25519.PublicKey) string {
	sum := sha256.Sum256(publicKey)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
