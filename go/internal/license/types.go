// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

// Package license implements TasteCode local license verification.
//
// A license is an Ed25519-signed compact token (header.payload.signature).
// The application embeds only the verifying public key; it never contains the
// signing private key. As a result, a license cannot be forged without access
// to the operator's private key, which is held out-of-band by the licensing
// server (or, in development, by the licensegen tool).
//
// Each license is bound to a specific device via the device's public-key
// thumbprint, so a license issued to one machine cannot be copied to another.
// Licenses also carry an expiry and an offline-grace deadline so that a leaked
// license ages out and forces a refresh.
package license

import (
	"errors"
	"time"
)

// Algorithm is the signature algorithm identifier carried in the token header.
// Only Ed25519 is supported.
const Algorithm = "Ed25519"

// TokenType is the JWT-style "typ" value carried in the token header.
const TokenType = "tclc" // TasteCode License Claims

// Audience is the audience value every license must target.
const Audience = "tastecode-app"

// Issuer is the expected license issuer.
const Issuer = "tastecode-license-server"

// FeatureFlag is a feature entitlement carried in the license payload.
//
// Examples: "local_runtime", "agents", "plugins", "mobile_pairing".
type FeatureFlag string

// Default feature flags.
const (
	FeatureLocalRuntime FeatureFlag = "local_runtime"
	FeatureAgents       FeatureFlag = "agents"
	FeaturePlugins      FeatureFlag = "plugins"
	FeatureMobilePair   FeatureFlag = "mobile_pairing"
	FeatureTeamAdmin    FeatureFlag = "team_admin"
)

// Header is the JWS-like token header.
type Header struct {
	Algorithm string `json:"alg"`
	KeyID     string `json:"kid"`
	TokenType string `json:"typ"`
}

// Claims is the signed license payload. Field names mirror the contract in
// LICENSE_MANAGEMENT_PLAN.md §4.5.
type Claims struct {
	// Identity / issuer fields.
	Issuer    string `json:"iss"`
	Audience  string `json:"aud"`
	Subject   string `json:"sub"` // account_id
	LicenseID string `json:"license_id"`
	SeatID    string `json:"seat_id"`
	DeviceID  string `json:"device_id"`

	// Device binding. DevicePubkeyThumbprint is the SHA-256 thumbprint (base64url)
	// of the DER-encoded device public key. The license only validates on the
	// device whose local keypair matches this thumbprint.
	DevicePubkeyThumbprint string `json:"device_pubkey_thumbprint"`
	DeviceFingerprintHash  string `json:"device_fingerprint_hash,omitempty"`

	// Entitlements.
	Plan       string       `json:"plan"`
	SeatCount  int          `json:"seat_count"`
	Features   []FeatureFlag `json:"features"`
	Status     string       `json:"status"` // active, trialing, past_due, canceled, suspended
	MaxDevices int          `json:"max_devices,omitempty"`

	// Time bounds (Unix seconds, UTC).
	IssuedAt          int64 `json:"issued_at"`
	NotBefore         int64 `json:"nbf,omitempty"`
	ExpiresAt         int64 `json:"expires_at"`
	OfflineGraceUntil int64 `json:"offline_grace_until"`

	// Version range the license is valid for.
	AppMinVersion string `json:"app_min_version,omitempty"`
	AppMaxVersion string `json:"app_max_version,omitempty"`

	// Nonce is a per-issuance random value used for replay protection.
	Nonce string `json:"nonce"`
}

// HasFeature reports whether the claims grant the named feature.
func (c *Claims) HasFeature(f FeatureFlag) bool {
	if c == nil {
		return false
	}
	for _, g := range c.Features {
		if g == f {
			return true
		}
	}
	return false
}

// LicenseStateKind describes the high-level verification outcome for a license.
type LicenseStateKind string

const (
	// StateLicensed means the license verifies and is currently in force.
	StateLicensed LicenseStateKind = "licensed"
	// StateGrace means the hard expiry has passed but offline grace is still in
	// effect. Premium features are degraded; the UI prompts to reconnect.
	StateGrace LicenseStateKind = "grace"
	// StateExpired means both expiry and offline grace have passed.
	StateExpired LicenseStateKind = "expired"
	// StateUnlicensed means no license is present.
	StateUnlicensed LicenseStateKind = "unlicensed"
)

// VerifyOutcome bundles the parsed claims with the resulting state. It lets
// callers distinguish "license verified but in grace" from "license verified
// and active" without re-deriving the policy.
type VerifyOutcome struct {
	State  LicenseStateKind
	Claims *Claims
}

// VerifyError carries a typed reason so handlers can map failures to specific
// HTTP responses and user-visible messages without parsing strings.
type VerifyError struct {
	Reason VerifyErrorReason
	Err    error
}

func (e *VerifyError) Error() string {
	if e.Err != nil {
		return string(e.Reason) + ": " + e.Err.Error()
	}
	return string(e.Reason)
}

func (e *VerifyError) Unwrap() error { return e.Err }

// VerifyErrorReason enumerates the distinct failure modes.
type VerifyErrorReason string

const (
	ErrMalformed       VerifyErrorReason = "malformed_token"
	ErrUnsupportedAlg  VerifyErrorReason = "unsupported_algorithm"
	ErrUnknownKey      VerifyErrorReason = "unknown_signing_key"
	ErrBadSignature    VerifyErrorReason = "bad_signature"
	ErrWrongAudience   VerifyErrorReason = "wrong_audience"
	ErrWrongIssuer     VerifyErrorReason = "wrong_issuer"
	ErrNotYetValid     VerifyErrorReason = "not_yet_valid"
	ErrExpired         VerifyErrorReason = "expired"
	ErrGraceExpired    VerifyErrorReason = "grace_expired"
	ErrWrongDevice     VerifyErrorReason = "wrong_device"
	ErrVersionRange    VerifyErrorReason = "version_out_of_range"
	ErrReplayNonce     VerifyErrorReason = "replayed_nonce"
	ErrRevoked         VerifyErrorReason = "revoked"
)

// IsVerify reports whether err is a *VerifyError with the given reason.
func IsVerify(err error, reason VerifyErrorReason) bool {
	var ve *VerifyError
	if errors.As(err, &ve) {
		return ve.Reason == reason
	}
	return false
}

// StatusResponse is the shape returned by GET /api/license/status.
type StatusResponse struct {
	State         LicenseStateKind `json:"state"`
	HasLicense    bool             `json:"has_license"`
	Plan          string           `json:"plan,omitempty"`
	SeatID        string           `json:"seat_id,omitempty"`
	DeviceID      string           `json:"device_id,omitempty"`
	Features      []FeatureFlag    `json:"features,omitempty"`
	ExpiresAt     *time.Time       `json:"expires_at,omitempty"`
	GraceUntil    *time.Time       `json:"grace_until,omitempty"`
	RefreshAfter  *time.Time       `json:"refresh_after,omitempty"`
	ServerTime    *time.Time       `json:"server_time,omitempty"`
	Error         string           `json:"error,omitempty"`
}

// ActivationResponse mirrors the licensing-server activation reply.
type ActivationResponse struct {
	LicenseToken string     `json:"license_token"`
	RefreshAfter time.Time  `json:"refresh_after"`
	ServerTime   time.Time  `json:"server_time"`
}
