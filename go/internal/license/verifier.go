// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package license

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"time"
)

// Clock abstracts time so tests can simulate expiry, grace, and clock rollback.
type Clock interface {
	Now() time.Time
}

// SystemClock returns the wall clock.
type SystemClock struct{}

// Now implements Clock.
func (SystemClock) Now() time.Time { return time.Now() }

// ReplayCache records nonces that have already been observed for a given
// license, so a captured token cannot be replayed after its issuing session
// ends. Implementations must be persistent across restarts to be effective.
type ReplayCache interface {
	// Seen reports whether nonce has been observed. If not, it records it
	// together with its owning licenseID and the observed expiry and returns
	// (false, nil). A subsequent call with the same nonce returns true.
	Seen(licenseID, nonce string, expiresAt time.Time) (bool, error)
}

// NoopReplayCache disables replay protection. It is the default used when no
// persistent cache is wired (e.g. ephemeral tests). Production deployments
// should always supply a persistent cache.
type NoopReplayCache struct{}

// Seen implements ReplayCache by always returning "not seen".
func (NoopReplayCache) Seen(string, string, time.Time) (bool, error) { return false, nil }

// VerifyOpts configures Verifier.Verify. Fields with zero values use sensible
// defaults (system clock, embedded keyring).
//
// Replay protection is intentionally NOT part of Verify: a cached license
// loaded from disk is, by construction, the same token that was previously
// accepted, so treating re-verification as a "replay" would lock users out
// after every restart. Replay detection belongs at the network boundary in the
// Manager (see Manager.recordFreshNonce), where a token received from the
// licensing server can be checked once before it is ever cached.
type VerifyOpts struct {
	// KeyResolver supplies the public key for the token's kid. Defaults to
	// DefaultKeyring (build-time embedded keys) when nil.
	KeyResolver KeyResolver
	// Clock supplies the current time. Defaults to the system clock when nil.
	Clock Clock

	// DevicePubkeyThumbprint is the local device's public-key thumbprint. When
	// non-empty, the verifier rejects any license whose
	// Claims.DevicePubkeyThumbprint differs. This is what binds a license to a
	// specific machine.
	DevicePubkeyThumbprint string

	// AppVersion is the running application's semantic version (e.g. "1.2.3").
	// When non-empty, the verifier enforces Claims.AppMin/AppMaxVersion range.
	AppVersion string

	// MaxClockSkew is tolerated drift between the signer's clock and the local
	// clock for nbf/iat checks. Defaults to 5 minutes.
	MaxClockSkew time.Duration
}

// Verifier authenticates and policy-checks license tokens.
//
// Verifier is safe for concurrent use: it holds no mutable state of its own.
type Verifier struct {
	opts VerifyOpts
}

// NewVerifier returns a Verifier with the given options. Nil fields are
// replaced with defaults.
func NewVerifier(opts VerifyOpts) *Verifier {
	if opts.KeyResolver == nil {
		opts.KeyResolver = DefaultKeyring
	}
	if opts.Clock == nil {
		opts.Clock = SystemClock{}
	}
	if opts.MaxClockSkew <= 0 {
		opts.MaxClockSkew = 5 * time.Minute
	}
	return &Verifier{opts: opts}
}

// Verify authenticates the token and applies all policy checks. On success it
// returns a VerifyOutcome whose State is one of StateLicensed, StateGrace.
// On failure it returns a *VerifyError describing which check failed.
func (v *Verifier) Verify(token string) (VerifyOutcome, error) {
	_, claims, err := ParseAndVerify(token, v.opts.KeyResolver)
	if err != nil {
		return VerifyOutcome{}, err
	}

	now := v.opts.Clock.Now().UTC()

	if claims.Audience != "" && claims.Audience != Audience {
		return VerifyOutcome{}, &VerifyError{Reason: ErrWrongAudience, Err: fmt.Errorf("aud=%q", claims.Audience)}
	}
	if claims.Issuer != "" && claims.Issuer != Issuer {
		return VerifyOutcome{}, &VerifyError{Reason: ErrWrongIssuer, Err: fmt.Errorf("iss=%q", claims.Issuer)}
	}

	// Not-before / issued-at with skew tolerance.
	if claims.NotBefore > 0 && now.Add(v.opts.MaxClockSkew).Unix() < claims.NotBefore {
		return VerifyOutcome{}, &VerifyError{Reason: ErrNotYetValid, Err: fmt.Errorf("nbf=%d", claims.NotBefore)}
	}
	if claims.IssuedAt > 0 && now.Add(v.opts.MaxClockSkew).Unix() < claims.IssuedAt {
		return VerifyOutcome{}, &VerifyError{Reason: ErrNotYetValid, Err: fmt.Errorf("iat=%d", claims.IssuedAt)}
	}

	// Expiry vs. grace. Hard expiry ends "licensed"; offline-grace extends the
	// window during which the app continues in degraded mode.
	if claims.ExpiresAt > 0 && now.Unix() > claims.ExpiresAt {
		if claims.OfflineGraceUntil > 0 && now.Unix() <= claims.OfflineGraceUntil {
			return VerifyOutcome{State: StateGrace, Claims: &claims}, nil
		}
		return VerifyOutcome{}, &VerifyError{Reason: ErrExpired, Err: fmt.Errorf("exp=%d", claims.ExpiresAt)}
	}

	// Device binding.
	if v.opts.DevicePubkeyThumbprint != "" && claims.DevicePubkeyThumbprint != v.opts.DevicePubkeyThumbprint {
		return VerifyOutcome{}, &VerifyError{Reason: ErrWrongDevice}
	}

	// App version range.
	if err := v.checkVersion(&claims); err != nil {
		return VerifyOutcome{}, err
	}

	return VerifyOutcome{State: StateLicensed, Claims: &claims}, nil
}

func (v *Verifier) checkVersion(claims *Claims) error {
	if v.opts.AppVersion == "" {
		return nil
	}
	if claims.AppMinVersion != "" && compareVersions(v.opts.AppVersion, claims.AppMinVersion) < 0 {
		return &VerifyError{Reason: ErrVersionRange, Err: fmt.Errorf("app %s < min %s", v.opts.AppVersion, claims.AppMinVersion)}
	}
	if claims.AppMaxVersion != "" && compareVersions(v.opts.AppVersion, claims.AppMaxVersion) > 0 {
		return &VerifyError{Reason: ErrVersionRange, Err: fmt.Errorf("app %s > max %s", v.opts.AppVersion, claims.AppMaxVersion)}
	}
	return nil
}

// compareVersions compares two dotted version strings semantically. Returns
// -1, 0, or +1. Non-numeric segments compare lexically; missing segments are
// treated as 0.
func compareVersions(a, b string) int {
	pa := splitVersion(a)
	pb := splitVersion(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		sa, sb := segAt(pa, i), segAt(pb, i)
		// Prefer numeric comparison; fall back to lexical for suffixes like "1.0.0-rc1".
		ai, aErr := parseInt(sa)
		bi, bErr := parseInt(sb)
		if aErr == nil && bErr == nil {
			if ai < bi {
				return -1
			}
			if ai > bi {
				return 1
			}
			continue
		}
		if sa < sb {
			return -1
		}
		if sa > sb {
			return 1
		}
	}
	return 0
}

func splitVersion(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start <= len(s) {
		out = append(out, s[start:])
	}
	return out
}

func segAt(v []string, i int) string {
	if i < len(v) {
		return v[i]
	}
	return "0"
}

func parseInt(s string) (int, error) {
	if s == "" {
		return 0, errors.New("empty")
	}
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, errors.New("not numeric")
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}

// VerifyToken is a package-level convenience that verifies a token against the
// default keyring, system clock, and the given device thumbprint. It is a thin
// wrapper around NewVerifier for callers that don't need custom options.
func VerifyToken(token, devicePubkeyThumbprint, appVersion string) (VerifyOutcome, error) {
	v := NewVerifier(VerifyOpts{
		DevicePubkeyThumbprint: devicePubkeyThumbprint,
		AppVersion:             appVersion,
	})
	return v.Verify(token)
}

// StaticKeyResolver adapts a single (kid, public key) pair to the KeyResolver
// interface. Handy for tests.
type StaticKeyResolver struct {
	KID string
	Key ed25519.PublicKey
}

// PublicKey implements KeyResolver.
func (s StaticKeyResolver) PublicKey(kid string) (ed25519.PublicKey, bool) {
	if kid == s.KID {
		return s.Key, true
	}
	return nil, false
}

// Compile-time interface checks.
var (
	_ KeyResolver    = (*Keyring)(nil)
	_ KeyResolver    = StaticKeyResolver{}
	_ ReplayCache    = NoopReplayCache{}
	_ Clock          = SystemClock{}
	_ error          = (*VerifyError)(nil)
)
