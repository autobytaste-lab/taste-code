// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package license

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	_ "embed"
)

// testSigner is a self-contained signer for tests. It uses an in-memory
// keypair and the StaticKeyResolver so tests don't depend on the embedded dev
// keyring.
type testSigner struct {
	kid    string
	priv   ed25519.PrivateKey
	pub    ed25519.PublicKey
}

func newTestSigner(t *testing.T, kid string) testSigner {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return testSigner{kid: kid, priv: priv, pub: pub}
}

func (s testSigner) resolver() KeyResolver { return StaticKeyResolver{KID: s.kid, Key: s.pub} }

func (s testSigner) sign(t *testing.T, claims Claims) string {
	t.Helper()
	tok, err := Sign(claims, s.kid, s.priv)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return tok
}

// baseClaims returns a Claims struct populated with valid defaults. Individual
// tests mutate the fields they care about.
func baseClaims(now time.Time) Claims {
	return Claims{
		Issuer:                 Issuer,
		Audience:               Audience,
		Subject:                "acc_test",
		LicenseID:              "lic_test",
		SeatID:                 "seat_test",
		DeviceID:               "dev_test",
		DevicePubkeyThumbprint: "DEVICETP",
		Plan:                   "team_5",
		SeatCount:              5,
		Features:               []FeatureFlag{FeatureLocalRuntime, FeatureAgents},
		Status:                 "active",
		IssuedAt:               now.Add(-time.Hour).Unix(),
		ExpiresAt:              now.Add(24 * time.Hour).Unix(),
		OfflineGraceUntil:      now.Add(14 * 24 * time.Hour).Unix(),
		AppMinVersion:          "1.0.0",
		AppMaxVersion:          "2.0.0",
		Nonce:                  "nonce-1",
	}
}

// fixedClock returns a Clock pinned to a constant time. Tests use this so
// expiry / grace math is deterministic and immune to wall-clock drift.
type fixedClock time.Time

func (f fixedClock) Now() time.Time { return time.Time(f) }

func newVerifierWith(signer testSigner, opts VerifyOpts) *Verifier {
	opts.KeyResolver = signer.resolver()
	if opts.Clock == nil {
		opts.Clock = fixedClock(testNow)
	}
	return NewVerifier(opts)
}

// testNow is the canonical "now" for tests. All baseClaims are computed
// relative to it.
var testNow = time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC)

func TestSignAndVerify_RoundTrip(t *testing.T) {
	signer := newTestSigner(t, "v1")
	claims := baseClaims(testNow)
	token := signer.sign(t, claims)

	v := newVerifierWith(signer, VerifyOpts{DevicePubkeyThumbprint: "DEVICETP", AppVersion: "1.5.0"})
	out, err := v.Verify(token)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if out.State != StateLicensed {
		t.Fatalf("state = %q, want licensed", out.State)
	}
	if out.Claims.LicenseID != claims.LicenseID {
		t.Fatalf("license id mismatch")
	}
}

func TestVerify_TamperedPayload_Rejected(t *testing.T) {
	signer := newTestSigner(t, "v1")
	token := signer.sign(t, baseClaims(testNow))

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3 parts")
	}
	// Decode payload, flip a byte, re-encode, reassemble. The signature no
	// longer matches and verification must fail with ErrBadSignature.
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	raw[0] ^= 0x01 // mutate
	parts[1] = base64.RawURLEncoding.EncodeToString(raw)
	tampered := strings.Join(parts, ".")

	v := newVerifierWith(signer, VerifyOpts{DevicePubkeyThumbprint: "DEVICETP"})
	_, err = v.Verify(tampered)
	if err == nil {
		t.Fatalf("expected error for tampered payload, got nil")
	}
	if !IsVerify(err, ErrBadSignature) && !IsVerify(err, ErrMalformed) {
		t.Fatalf("expected ErrBadSignature or ErrMalformed, got %v", err)
	}
}

func TestVerify_ForgedSignature_Rejected(t *testing.T) {
	// Attacker has a different keypair and tries to forge a license for our
	// public keyring. The embedded public key does not match their private
	// key, so the signature must not verify.
	attacker := newTestSigner(t, "v1") // same kid, different key
	token := attacker.sign(t, baseClaims(testNow))

	// Verifier trusts a DIFFERENT key under the same kid.
	realSigner := newTestSigner(t, "v1")
	v := newVerifierWith(realSigner, VerifyOpts{DevicePubkeyThumbprint: "DEVICETP"})
	_, err := v.Verify(token)
	if !IsVerify(err, ErrBadSignature) {
		t.Fatalf("expected ErrBadSignature for forged token, got %v", err)
	}
}

func TestVerify_UnknownKeyID_Rejected(t *testing.T) {
	signer := newTestSigner(t, "v1")
	token := signer.sign(t, baseClaims(testNow))

	// Verifier configured with a different kid entirely.
	otherSigner := newTestSigner(t, "v2")
	v := newVerifierWith(otherSigner, VerifyOpts{DevicePubkeyThumbprint: "DEVICETP"})
	_, err := v.Verify(token)
	if !IsVerify(err, ErrUnknownKey) {
		t.Fatalf("expected ErrUnknownKey, got %v", err)
	}
}

func TestVerify_WrongDevice_Rejected(t *testing.T) {
	signer := newTestSigner(t, "v1")
	claims := baseClaims(testNow)
	claims.DevicePubkeyThumbprint = "DEVICE_A"
	token := signer.sign(t, claims)

	// This device's thumbprint is DEVICE_B — license must not transfer.
	v := newVerifierWith(signer, VerifyOpts{DevicePubkeyThumbprint: "DEVICE_B"})
	_, err := v.Verify(token)
	if !IsVerify(err, ErrWrongDevice) {
		t.Fatalf("expected ErrWrongDevice, got %v", err)
	}
}

func TestVerify_Expired_WithinGrace_EntersGraceState(t *testing.T) {
	signer := newTestSigner(t, "v1")
	claims := baseClaims(testNow)
	// Expired 1 hour ago; grace lasts 14 more days.
	claims.ExpiresAt = testNow.Add(-time.Hour).Unix()
	claims.OfflineGraceUntil = testNow.Add(14 * 24 * time.Hour).Unix()
	token := signer.sign(t, claims)

	v := newVerifierWith(signer, VerifyOpts{DevicePubkeyThumbprint: "DEVICETP"})
	out, err := v.Verify(token)
	if err != nil {
		t.Fatalf("expected grace, got %v", err)
	}
	if out.State != StateGrace {
		t.Fatalf("state = %q, want grace", out.State)
	}
}

func TestVerify_Expired_BeyondGrace_Rejected(t *testing.T) {
	signer := newTestSigner(t, "v1")
	claims := baseClaims(testNow)
	claims.ExpiresAt = testNow.Add(-30 * 24 * time.Hour).Unix()
	claims.OfflineGraceUntil = testNow.Add(-7 * 24 * time.Hour).Unix()
	token := signer.sign(t, claims)

	v := newVerifierWith(signer, VerifyOpts{DevicePubkeyThumbprint: "DEVICETP"})
	_, err := v.Verify(token)
	if !IsVerify(err, ErrExpired) {
		t.Fatalf("expected ErrExpired, got %v", err)
	}
}

func TestVerify_NotYetValid_Rejected(t *testing.T) {
	signer := newTestSigner(t, "v1")
	claims := baseClaims(testNow)
	// Issued 1 hour in the future.
	claims.IssuedAt = testNow.Add(time.Hour).Unix()
	token := signer.sign(t, claims)

	v := newVerifierWith(signer, VerifyOpts{DevicePubkeyThumbprint: "DEVICETP"})
	_, err := v.Verify(token)
	if !IsVerify(err, ErrNotYetValid) {
		t.Fatalf("expected ErrNotYetValid, got %v", err)
	}
}

func TestVerify_VersionOutOfRange_Rejected(t *testing.T) {
	signer := newTestSigner(t, "v1")
	token := signer.sign(t, baseClaims(testNow))

	cases := []struct {
		name    string
		version string
		want    VerifyErrorReason
	}{
		{"too old", "0.9.0", ErrVersionRange},
		{"too new", "2.0.1", ErrVersionRange},
		{"in range low", "1.0.0", ""},
		{"in range high", "2.0.0", ""},
		{"in range mid", "1.5.0", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := newVerifierWith(signer, VerifyOpts{DevicePubkeyThumbprint: "DEVICETP", AppVersion: c.version})
			_, err := v.Verify(token)
			if c.want == "" {
				if err != nil {
					t.Fatalf("expected success, got %v", err)
				}
			} else {
				if !IsVerify(err, c.want) {
					t.Fatalf("expected %s, got %v", c.want, err)
				}
			}
		})
	}
}

func TestVerify_NonceNotCheckedAtVerifyLevel(t *testing.T) {
	// Replay protection moved out of Verifier (it would lock users out on
	// every restart, since loading our own cached license would look like a
	// replay). The verifier accepts a token with any nonce; the Manager
	// enforces replay at the network boundary instead.
	signer := newTestSigner(t, "v1")
	claims := baseClaims(testNow)
	token := signer.sign(t, claims)

	v := newVerifierWith(signer, VerifyOpts{DevicePubkeyThumbprint: "DEVICETP"})
	if _, err := v.Verify(token); err != nil {
		t.Fatalf("first verify: %v", err)
	}
	if _, err := v.Verify(token); err != nil {
		t.Fatalf("second verify should still pass at verifier level: %v", err)
	}
}

func TestVerify_MalformedToken_Rejected(t *testing.T) {
	signer := newTestSigner(t, "v1")
	v := newVerifierWith(signer, VerifyOpts{})

	cases := []string{
		"",
		"not-a-token",
		"only.two",
		"a.b.c.d",
		"!!!.b.c", // invalid base64
	}
	for _, c := range cases {
		_, err := v.Verify(c)
		if !IsVerify(err, ErrMalformed) {
			t.Fatalf("expected ErrMalformed for %q, got %v", c, err)
		}
	}
}

func TestVerify_WrongAudience_Rejected(t *testing.T) {
	signer := newTestSigner(t, "v1")
	claims := baseClaims(testNow)
	claims.Audience = "somebody-else"
	token := signer.sign(t, claims)
	v := newVerifierWith(signer, VerifyOpts{DevicePubkeyThumbprint: "DEVICETP"})
	_, err := v.Verify(token)
	if !IsVerify(err, ErrWrongAudience) {
		t.Fatalf("expected ErrWrongAudience, got %v", err)
	}
}

func TestPubkeyThumbprint_Stable(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a := PubkeyThumbprint(pub)
	b := PubkeyThumbprint(pub)
	if a != b {
		t.Fatalf("thumbprint not stable: %q vs %q", a, b)
	}
	// Different key → different thumbprint.
	pub2, _, _ := ed25519.GenerateKey(rand.Reader)
	if PubkeyThumbprint(pub2) == a {
		t.Fatalf("thumbprint collision across keys")
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"1.0.0", "1.0.1", -1},
		{"1.0.1", "1.0.0", 1},
		{"1.0", "1.0.0", 0},
		{"2.0.0", "1.9.9", 1},
		{"1.10.0", "1.9.0", 1},
	}
	for _, c := range cases {
		got := compareVersions(c.a, c.b)
		if got != c.want {
			t.Errorf("compareVersions(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// TestEmbeddedDevKeyringLoads confirms the shipped dev pubkey file parses and
// the v1 key is registered. This guards against breaking the build via a
// malformed testdata/trusted_pubkeys.hex.
func TestEmbeddedDevKeyringLoads(t *testing.T) {
	kr, ok := DefaultKeyring.(*Keyring)
	if !ok {
		// DefaultKeyring is a KeyResolver interface; the concrete type is
		// *Keyring. If that ever changes, update this test.
		t.Fatalf("DefaultKeyring concrete type = %T", DefaultKeyring)
	}
	kids := kr.Kids()
	if len(kids) == 0 {
		t.Fatalf("expected at least one embedded trusted key")
	}
	pub, ok := DefaultKeyring.PublicKey("v1")
	if !ok {
		t.Fatalf("expected v1 key to be present; kids=%v", kids)
	}
	if len(pub) != ed25519.PublicKeySize {
		t.Fatalf("v1 public key wrong size: %d", len(pub))
	}
}

// TestEmbeddedDevKeypairSigns confirms the dev private key in
// testdata/dev_signing_key.hex matches the v1 public key, so the dev generator
// can mint licenses the embedded keyring accepts.
func TestEmbeddedDevKeypairSigns(t *testing.T) {
	priv, err := loadDevSigningKey()
	if err != nil {
		t.Fatalf("load dev key: %v", err)
	}
	// The embedded private key's public half must equal the embedded public.
	pub, ok := DefaultKeyring.PublicKey("v1")
	if !ok {
		t.Fatal("no v1 public key embedded")
	}
	derived := priv.Public().(ed25519.PublicKey)
	if !equalBytes(derived, pub) {
		t.Fatalf("dev private key does not match embedded public key")
	}

	// Round-trip: sign with dev private, verify with embedded keyring.
	claims := baseClaims(testNow)
	tok, err := Sign(claims, "v1", priv)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	v := NewVerifier(VerifyOpts{
		Clock:                 fixedClock(testNow),
		DevicePubkeyThumbprint: "DEVICETP",
	})
	out, err := v.Verify(tok)
	if err != nil {
		t.Fatalf("verify with embedded keyring: %v", err)
	}
	if out.State != StateLicensed {
		t.Fatalf("state = %q, want licensed", out.State)
	}
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// loadDevSigningKey reads testdata/dev_signing_key.hex, stripping comment
// (lines beginning with '#') and whitespace. It is also used by the
// licensegen dev tool (cmd/tastecode-licensegen) — kept here so tests and the
// tool share one loader.
func loadDevSigningKey() (ed25519.PrivateKey, error) {
	hexStr := stripComments(string(devSigningKeyHex))
	raw, err := hex.DecodeString(hexStr)
	if err != nil {
		return nil, err
	}
	if len(raw) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("dev signing key wrong size: %d", len(raw))
	}
	return ed25519.PrivateKey(raw), nil
}

// stripComments returns the input with comment lines (starting with '#') and
// whitespace removed. Used to tolerate the human-readable header in the dev
// signing key file.
func stripComments(s string) string {
	var out strings.Builder
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out.WriteString(line)
	}
	return out.String()
}

//go:embed testdata/dev_signing_key.hex
var devSigningKeyHex []byte
