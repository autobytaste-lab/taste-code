// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package licensedomain

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Clock abstracts wall time so tests can drive expiry/seat-limit scenarios
// deterministically. Mirrors internal/gateway.Clock.
type Clock func() time.Time

// nowClock is the default Clock.
func nowClock() time.Time { return time.Now() }

// ServiceConfig tunes license issuance parameters.
type ServiceConfig struct {
	// TokenTTL is how long an issued license is valid before requiring a
	// refresh. Defaults to 3 days (matches LICENSE_MANAGEMENT_PLAN.md §16).
	TokenTTL time.Duration
	// RefreshAfter is how soon the client should attempt its next refresh,
	// returned in the activation response. Defaults to TokenTTL / 2.
	RefreshAfter time.Duration
}

// Service owns the licensing business logic: activation, refresh,
// deactivation, seat/device enforcement, and audit. It mirrors the shape of
// internal/gateway.AuthService — constructor takes the Repository interface,
// a Clock, and the collaborators it needs.
type Service struct {
	repo   Repository
	signer *Signer
	clock  Clock
	config ServiceConfig
}

// NewService constructs a Service. repo and signer are required; a nil clock
// defaults to time.Now and a zero config applies sensible defaults.
func NewService(repo Repository, signer *Signer, clock Clock, config ServiceConfig) (*Service, error) {
	if repo == nil {
		return nil, errors.New("licensedomain: nil Repository")
	}
	if signer == nil {
		return nil, errors.New("licensedomain: nil Signer")
	}
	if clock == nil {
		clock = nowClock
	}
	if config.TokenTTL <= 0 {
		config.TokenTTL = 3 * 24 * time.Hour
	}
	if config.RefreshAfter <= 0 {
		config.RefreshAfter = config.TokenTTL / 2
	}
	return &Service{repo: repo, signer: signer, clock: clock, config: config}, nil
}

// ActivateRequest is the input to Service.Activate. It mirrors what the local
// runtime's HTTPActivationClient sends.
type ActivateRequest struct {
	// ActivationKey is either:
	//  - a seat's assigned activation code (matched to a Seat.AssignedEmail
	//    or a pre-generated code), OR
	//  - an account/subscription lookup token issued out-of-band.
	// In the MVP, an activation key IS the seat id (seat-<rand>), which the
	// admin assigns to a user out-of-band. Phase 4 will replace this with
	// checkout-session-derived keys.
	ActivationKey string

	DevicePublicKey      string // base64url ed25519 public key
	DevicePubkeyThumbprint string
	DeviceFingerprintHash string
	DeviceName           string
	Platform             string
	AppVersion           string

	// RemoteAddr / UserAgent are recorded for fraud signals and audit.
	RemoteAddr string
	UserAgent  string
}

// ActivateResult is returned by a successful activation.
type ActivateResult struct {
	LicenseToken string
	RefreshAfter time.Time
	ServerTime   time.Time
	DeviceID     DeviceID
	LicenseID    string
}

// Activate exchanges an activation key for a signed license, registering the
// device and consuming a seat if needed. It enforces:
//   - the activation key maps to a real, available seat
//   - the seat's subscription is active/trialing (not canceled/past_due)
//   - the device limit for the seat is not exceeded
//   - the device public key is not blocked
//
// Re-activating an already-known device (same thumbprint) refreshes its
// license without consuming a new seat — this is the common case when a user
// re-launches the app after the previous token expired.
func (s *Service) Activate(ctx context.Context, req ActivateRequest) (ActivateResult, error) {
	if err := validateActivateRequest(req); err != nil {
		return ActivateResult{}, err
	}

	// Look up the seat by activation key. MVP convention: the activation key
	// IS the seat id. A future revision will add a dedicated activation_codes
	// table so keys can be single-use and email-bound.
	seatID := SeatID(strings.TrimSpace(req.ActivationKey))
	seat, ok, err := s.repo.GetSeat(ctx, seatID)
	if err != nil {
		return ActivateResult{}, fmt.Errorf("licensedomain: lookup seat: %w", err)
	}
	if !ok {
		return ActivateResult{}, ErrActivationKeyNotFound
	}
	if seat.Status == SeatStatusSuspended {
		return ActivateResult{}, ErrSeatSuspended
	}

	// Verify the owning subscription is in good standing.
	sub, ok, err := s.repo.GetSubscription(ctx, seat.SubscriptionID)
	if err != nil {
		return ActivateResult{}, fmt.Errorf("licensedomain: lookup subscription: %w", err)
	}
	if !ok {
		return ActivateResult{}, ErrSubscriptionNotFound
	}
	if !subscriptionAllowsActivation(sub.Status) {
		return ActivateResult{}, fmt.Errorf("%w: subscription status %s", ErrSubscriptionNotActive, sub.Status)
	}

	plan, ok, err := s.repo.GetPlan(ctx, sub.PlanID)
	if err != nil {
		return ActivateResult{}, fmt.Errorf("licensedomain: lookup plan: %w", err)
	}
	if !ok {
		return ActivateResult{}, ErrPlanNotFound
	}

	// Is this a device we already know? Re-activation refreshes in place.
	device, deviceFound, err := s.repo.GetDeviceByPubkeyThumbprint(ctx, req.DevicePubkeyThumbprint)
	if err != nil {
		return ActivateResult{}, fmt.Errorf("licensedomain: lookup device: %w", err)
	}
	now := s.clock().UTC()

	if deviceFound {
		if device.Status == DeviceStatusBlocked {
			return ActivateResult{}, ErrDeviceBlocked
		}
		if device.SeatID != seat.ID || device.AccountID != seat.AccountID {
			// The pubkey is bound to a different seat/account. This is
			// suspicious — refuse rather than silently re-homing.
			return ActivateResult{}, ErrDeviceBoundElsewhere
		}
		// Reactivation: bump last_seen, keep status active.
		device.LastSeenAt = now
		device.Status = DeviceStatusActive
		device.AppVersion = req.AppVersion
		if err := s.repo.SaveDevice(ctx, device); err != nil {
			return ActivateResult{}, fmt.Errorf("licensedomain: touch device: %w", err)
		}
	} else {
		// New device: enforce the seat's device limit.
		count, err := s.repo.CountActiveDevices(ctx, seat.ID)
		if err != nil {
			return ActivateResult{}, fmt.Errorf("licensedomain: count devices: %w", err)
		}
		limit := seat.DeviceLimit
		if limit <= 0 {
			limit = plan.MaxDevicesPerSeat
		}
		if limit <= 0 {
			limit = 1
		}
		if count >= limit {
			return ActivateResult{}, fmt.Errorf("%w: %d/%d devices on seat", ErrDeviceLimitReached, count, limit)
		}
		device = Device{
			ID:                  DeviceID("dev-" + randomToken(9)),
			AccountID:           seat.AccountID,
			SeatID:              seat.ID,
			PublicKey:           req.DevicePublicKey,
			PublicKeyThumbprint: req.DevicePubkeyThumbprint,
			FingerprintHash:     req.DeviceFingerprintHash,
			DeviceName:          req.DeviceName,
			Platform:            req.Platform,
			AppVersion:          req.AppVersion,
			Status:              DeviceStatusActive,
			ActivatedAt:         now,
			LastSeenAt:          now,
		}
		if err := s.repo.SaveDevice(ctx, device); err != nil {
			return ActivateResult{}, fmt.Errorf("licensedomain: save device: %w", err)
		}
	}

	// If the seat was available, mark it assigned to this activation.
	if seat.Status == SeatStatusAvailable {
		seat.Status = SeatStatusAssigned
		seat.UpdatedAt = now
		if err := s.repo.SaveSeat(ctx, seat); err != nil {
			return ActivateResult{}, fmt.Errorf("licensedomain: assign seat: %w", err)
		}
	}

	token, issuance, err := s.issue(ctx, IssueInput{
		AccountID: seat.AccountID,
		SeatID:    seat.ID,
		DeviceID:  device.ID,
		Plan:      plan,
		SubscriptionStatus: string(sub.Status),
	})
	if err != nil {
		return ActivateResult{}, err
	}

	s.audit(ctx, AuditEvent{
		AccountID: seat.AccountID,
		ActorID:   string(device.ID),
		EventType: AuditEventActivate,
		Metadata:  encodeJSONMap(map[string]any{"seat_id": seat.ID, "issuance_id": issuance.ID, "remote_addr": req.RemoteAddr}),
	})

	return ActivateResult{
		LicenseToken: token,
		RefreshAfter: now.Add(s.config.RefreshAfter),
		ServerTime:   now,
		DeviceID:     device.ID,
		LicenseID:    string(issuance.ID),
	}, nil
}

// RefreshInput is the input to Service.Refresh.
type RefreshInput struct {
	DeviceID               DeviceID
	DevicePubkeyThumbprint string
	RemoteAddr             string
}

// Refresh re-issues a license for an already-active device, revoking the
// previous issuance. Honors server-side revocation/blocks: a blocked device
// or a canceled subscription is rejected here, so the client loses access at
// its next refresh.
func (s *Service) Refresh(ctx context.Context, in RefreshInput) (ActivateResult, error) {
	device, ok, err := s.repo.GetDevice(ctx, in.DeviceID)
	if err != nil {
		return ActivateResult{}, fmt.Errorf("licensedomain: lookup device: %w", err)
	}
	if !ok {
		return ActivateResult{}, ErrDeviceNotFound
	}
	if device.PublicKeyThumbprint != in.DevicePubkeyThumbprint {
		return ActivateResult{}, ErrDeviceThumbprintMismatch
	}
	if device.Status == DeviceStatusBlocked {
		return ActivateResult{}, ErrDeviceBlocked
	}

	seat, ok, err := s.repo.GetSeat(ctx, device.SeatID)
	if err != nil {
		return ActivateResult{}, fmt.Errorf("licensedomain: lookup seat: %w", err)
	}
	if !ok {
		return ActivateResult{}, ErrSeatNotFound
	}
	sub, ok, err := s.repo.GetSubscription(ctx, seat.SubscriptionID)
	if err != nil {
		return ActivateResult{}, fmt.Errorf("licensedomain: lookup subscription: %w", err)
	}
	if !ok {
		return ActivateResult{}, ErrSubscriptionNotFound
	}
	if !subscriptionAllowsActivation(sub.Status) {
		// A canceled subscription is honored at refresh time: the device
		// loses access as soon as it next checks in.
		return ActivateResult{}, fmt.Errorf("%w: subscription status %s", ErrSubscriptionNotActive, sub.Status)
	}
	plan, ok, err := s.repo.GetPlan(ctx, sub.PlanID)
	if err != nil {
		return ActivateResult{}, fmt.Errorf("licensedomain: lookup plan: %w", err)
	}
	if !ok {
		return ActivateResult{}, ErrPlanNotFound
	}

	// Revoke the prior issuance so its nonce can no longer be replayed.
	now := s.clock().UTC()
	if err := s.repo.RevokeIssuancesForDevice(ctx, device.ID, now); err != nil {
		return ActivateResult{}, fmt.Errorf("licensedomain: revoke prior issuance: %w", err)
	}

	token, issuance, err := s.issue(ctx, IssueInput{
		AccountID: seat.AccountID,
		SeatID:    seat.ID,
		DeviceID:  device.ID,
		Plan:      plan,
		SubscriptionStatus: string(sub.Status),
	})
	if err != nil {
		return ActivateResult{}, err
	}

	device.LastSeenAt = now
	_ = s.repo.SaveDevice(ctx, device)

	s.audit(ctx, AuditEvent{
		AccountID: seat.AccountID,
		ActorID:   string(device.ID),
		EventType: AuditEventRefresh,
		Metadata:  encodeJSONMap(map[string]any{"issuance_id": issuance.ID, "remote_addr": in.RemoteAddr}),
	})

	return ActivateResult{
		LicenseToken: token,
		RefreshAfter: now.Add(s.config.RefreshAfter),
		ServerTime:   now,
		DeviceID:     device.ID,
		LicenseID:    string(issuance.ID),
	}, nil
}

// DeactivateInput is the input to Service.Deactivate.
type DeactivateInput struct {
	DeviceID               DeviceID
	DevicePubkeyThumbprint string
}

// Deactivate marks a device deactivated and revokes its active issuances. The
// seat is returned to Available so it can be re-issued to another device.
//
// The thumbprint check is enforced only when in.DevicePubkeyThumbprint is
// non-empty. The desktop client's best-effort deactivate sends just the
// device id (which it proved ownership of by verifying a signed license
// containing it), so requiring the thumbprint would strand users offline.
// The admin portal supplies the thumbprint to get the stronger check.
func (s *Service) Deactivate(ctx context.Context, in DeactivateInput) error {
	device, ok, err := s.repo.GetDevice(ctx, in.DeviceID)
	if err != nil {
		return fmt.Errorf("licensedomain: lookup device: %w", err)
	}
	if !ok {
		return ErrDeviceNotFound
	}
	if in.DevicePubkeyThumbprint != "" && device.PublicKeyThumbprint != in.DevicePubkeyThumbprint {
		return ErrDeviceThumbprintMismatch
	}
	now := s.clock().UTC()

	if err := s.repo.RevokeIssuancesForDevice(ctx, device.ID, now); err != nil {
		return fmt.Errorf("licensedomain: revoke issuances: %w", err)
	}
	deactivated := now
	device.Status = DeviceStatusDeactivated
	device.DeactivatedAt = &deactivated
	if err := s.repo.SaveDevice(ctx, device); err != nil {
		return fmt.Errorf("licensedomain: save device: %w", err)
	}

	// Release the seat.
	if seat, ok, err := s.repo.GetSeat(ctx, device.SeatID); err == nil && ok {
		// Only release if no other active device is using it.
		count, _ := s.repo.CountActiveDevices(ctx, seat.ID)
		if count == 0 {
			seat.Status = SeatStatusAvailable
			seat.UpdatedAt = now
			_ = s.repo.SaveSeat(ctx, seat)
		}
	}

	s.audit(ctx, AuditEvent{
		AccountID: device.AccountID,
		ActorID:   string(device.ID),
		EventType: AuditEventDeactivate,
	})
	return nil
}

// IssueInput parameterizes issue().
type IssueInput struct {
	AccountID           AccountID
	SeatID              SeatID
	DeviceID            DeviceID
	Plan                Plan
	SubscriptionStatus  string
}

// issue signs a fresh license and records the issuance. The prior issuance
// for this device is NOT revoked here — callers decide that (Activate doesn't,
// because the device may be reactivating with an already-revoked previous
// issuance; Refresh does).
func (s *Service) issue(ctx context.Context, in IssueInput) (string, Issuance, error) {
	now := s.clock().UTC()
	expiresAt := now.Add(s.config.TokenTTL)
	graceDays := in.Plan.OfflineGraceDays
	if graceDays <= 0 {
		graceDays = 14
	}
	graceUntil := expiresAt.Add(time.Duration(graceDays) * 24 * time.Hour)
	nonce := randomToken(16)

	claims := LicenseClaims{
		Issuer:                 "tastecode-license-server",
		Audience:               "tastecode-app",
		Subject:                string(in.AccountID),
		LicenseID:              "lic_" + randomToken(12),
		SeatID:                 string(in.SeatID),
		DeviceID:               string(in.DeviceID),
		DevicePubkeyThumbprint: "", // set below from device lookup-free path
		Plan:                   string(in.Plan.ID),
		SeatCount:              in.Plan.SeatCount,
		Features:               toFeatureFlags(in.Plan.Features),
		Status:                 in.SubscriptionStatus,
		IssuedAt:               now.Unix(),
		ExpiresAt:              expiresAt.Unix(),
		OfflineGraceUntil:      graceUntil.Unix(),
		AppMinVersion:          "",
		AppMaxVersion:          "",
		Nonce:                  nonce,
	}
	// Pull the device to stamp its thumbprint into the claims (device binding).
	device, ok, err := s.repo.GetDevice(ctx, in.DeviceID)
	if err != nil || !ok {
		return "", Issuance{}, fmt.Errorf("licensedomain: lookup device for issuance: %w", err)
	}
	claims.DevicePubkeyThumbprint = device.PublicKeyThumbprint
	claims.DeviceFingerprintHash = device.FingerprintHash

	if err := claimsSanityCheck(claims); err != nil {
		return "", Issuance{}, err
	}
	token, err := s.signer.SignLicense(claims)
	if err != nil {
		return "", Issuance{}, fmt.Errorf("licensedomain: sign license: %w", err)
	}

	issuance := Issuance{
		ID:        IssuanceID("iss-" + randomToken(9)),
		AccountID: in.AccountID,
		SeatID:    in.SeatID,
		DeviceID:  in.DeviceID,
		KeyID:     KeyID(s.signer.KeyID()),
		TokenHash: HashToken(token),
		Nonce:     nonce,
		IssuedAt:  now,
		ExpiresAt: expiresAt,
	}
	if err := s.repo.SaveIssuance(ctx, issuance); err != nil {
		return "", Issuance{}, fmt.Errorf("licensedomain: save issuance: %w", err)
	}
	return token, issuance, nil
}

// audit writes an audit event with a generated id and timestamp. Errors are
// logged-and-swallowed: an audit failure must never block a license operation.
func (s *Service) audit(ctx context.Context, e AuditEvent) {
	if e.CreatedAt.IsZero() {
		e.CreatedAt = s.clock().UTC()
	}
	if e.ID == "" {
		e.ID = AuditID("aud-" + randomToken(9))
	}
	_ = s.repo.SaveAuditEvent(ctx, e)
}

// --- helpers ---

func validateActivateRequest(req ActivateRequest) error {
	if strings.TrimSpace(req.ActivationKey) == "" {
		return ErrMissingActivationKey
	}
	if strings.TrimSpace(req.DevicePubkeyThumbprint) == "" {
		return ErrMissingDeviceThumbprint
	}
	if strings.TrimSpace(req.DevicePublicKey) == "" {
		return ErrMissingDevicePublicKey
	}
	return nil
}

// subscriptionAllowsActivation reports whether a subscription in the given
// status may activate or refresh devices. Active and trialing may; past_due
// gets a short grace (treated as allowed so users aren't locked out during a
// transient payment failure); canceled and ended may not.
func subscriptionAllowsActivation(status SubscriptionStatus) bool {
	switch status {
	case SubscriptionStatusActive, SubscriptionStatusTrialing, SubscriptionStatusPastDue:
		return true
	default:
		return false
	}
}

// toFeatureFlags converts plain strings to FeatureFlag values.
func toFeatureFlags(features []string) []LicenseFeature {
	out := make([]LicenseFeature, 0, len(features))
	for _, f := range features {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, LicenseFeature(f))
		}
	}
	return out
}

// encodeJSONMap marshals m to a compact JSON string for the audit metadata
// column. Returns "" for empty input.
func encodeJSONMap(m map[string]any) string {
	if len(m) == 0 {
		return ""
	}
	b, err := json.Marshal(m)
	if err != nil {
		return ""
	}
	return string(b)
}

// randomToken returns the unpadded base64url encoding of n random bytes.
// Mirrors internal/license and internal/gateway conventions.
func randomToken(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}
