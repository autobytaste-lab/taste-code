// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

// Package licensedomain implements the hosted licensing server's domain
// layer: accounts, plans, subscriptions, seats, devices, license issuance,
// and audit. It is the server-side counterpart to the local
// internal/license package: the server SIGNS licenses here, and the desktop
// runtime VERIFIES them there.
//
// The package follows the same patterns as internal/gateway: typed string
// IDs, a Repository interface composed from role-oriented sub-interfaces,
// an in-memory implementation for tests, a SQLite implementation for
// dev/single-tenant deployments, and a Service that owns business logic
// plus a Clock for deterministic time in tests.
package licensedomain

import "time"

// --- Typed IDs ---
//
// IDs are opaque prefixed strings (e.g. "acc-<rand>", "lic-<rand>"). The
// prefix makes logs and database rows self-describing without revealing
// anything about the underlying random bytes. Mirrors gateway's convention.

// AccountID identifies a paying customer or organization.
type AccountID string

// PlanID identifies a purchasable plan/package (e.g. "individual", "team_5").
type PlanID string

// SubscriptionID identifies a billing subscription tied to a payment provider.
type SubscriptionID string

// SeatID identifies an assignable entitlement within a subscription.
type SeatID string

// DeviceID identifies a registered TasteCode installation.
type DeviceID string

// IssuanceID identifies one signed license token issuance.
type IssuanceID string

// KeyID identifies a license-signing key (the "kid" in the token header).
type KeyID string

// AuditID identifies an audit log row.
type AuditID string

// AccountStatus enumerates account lifecycle states.
type AccountStatus string

const (
	AccountStatusActive   AccountStatus = "active"
	AccountStatusTrialing AccountStatus = "trialing"
	AccountStatusPastDue  AccountStatus = "past_due"
	AccountStatusCanceled AccountStatus = "canceled"
	AccountStatusBanned   AccountStatus = "banned"
)

// SubscriptionStatus enumerates subscription lifecycle states. Mirrors the
// payment provider's notion of subscription status.
type SubscriptionStatus string

const (
	SubscriptionStatusActive   SubscriptionStatus = "active"
	SubscriptionStatusTrialing SubscriptionStatus = "trialing"
	SubscriptionStatusPastDue  SubscriptionStatus = "past_due"
	SubscriptionStatusCanceled SubscriptionStatus = "canceled"
	SubscriptionStatusEnded    SubscriptionStatus = "ended"
)

// SeatStatus enumerates whether a seat is assignable.
type SeatStatus string

const (
	SeatStatusAvailable SeatStatus = "available"
	SeatStatusAssigned  SeatStatus = "assigned"
	SeatStatusSuspended SeatStatus = "suspended"
)

// DeviceStatus enumerates device lifecycle states.
type DeviceStatus string

const (
	DeviceStatusActive      DeviceStatus = "active"
	DeviceStatusDeactivated DeviceStatus = "deactivated"
	DeviceStatusBlocked     DeviceStatus = "blocked"
	DeviceStatusSuspicious  DeviceStatus = "suspicious"
)

// Account represents a paying customer or organization.
type Account struct {
	ID               AccountID `json:"id"`
	Email            string    `json:"email"`
	BillingCustomerID string   `json:"billing_customer_id"` // Stripe/Paddle customer id
	Status           AccountStatus `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// Plan describes a purchasable package. Plans are configured out-of-band
// (env or seed data); they are not created via the public API.
type Plan struct {
	ID              PlanID    `json:"id"`
	Name            string    `json:"name"`
	SeatCount       int       `json:"seat_count"`
	MaxDevicesPerSeat int     `json:"max_devices_per_seat"`
	Features        []string  `json:"features"`
	MonthlyPriceID  string    `json:"monthly_price_id"`  // payment-provider price id
	AnnualPriceID   string    `json:"annual_price_id"`
	TrialDays       int       `json:"trial_days"`
	OfflineGraceDays int      `json:"offline_grace_days"`
}

// Subscription ties an account to a plan and carries payment-provider state.
type Subscription struct {
	ID                 SubscriptionID `json:"id"`
	AccountID          AccountID      `json:"account_id"`
	BillingSubscriptionID string       `json:"billing_subscription_id"` // Stripe/Paddle subscription id
	PlanID             PlanID         `json:"plan_id"`
	Status             SubscriptionStatus `json:"status"`
	SeatCount          int            `json:"seat_count"`
	CurrentPeriodEnd   *time.Time     `json:"current_period_end"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
}

// Seat is an assignable entitlement within a subscription. A seat may be
// assigned to a user email (invited) and then claimed by a device whose
// activation key matches.
type Seat struct {
	ID            SeatID     `json:"id"`
	AccountID     AccountID  `json:"account_id"`
	SubscriptionID SubscriptionID `json:"subscription_id"`
	AssignedEmail string     `json:"assigned_email"`
	Status        SeatStatus `json:"status"`
	DeviceLimit   int        `json:"device_limit"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// Device is a registered TasteCode installation. Bound to a seat and
// identified by its Ed25519 public-key thumbprint.
type Device struct {
	ID                   DeviceID     `json:"id"`
	AccountID            AccountID    `json:"account_id"`
	SeatID               SeatID       `json:"seat_id"`
	PublicKey            string       `json:"public_key"` // base64url ed25519 public key
	PublicKeyThumbprint  string       `json:"public_key_thumbprint"`
	FingerprintHash      string       `json:"fingerprint_hash"`
	DeviceName           string       `json:"device_name"`
	Platform             string       `json:"platform"`
	AppVersion           string       `json:"app_version"`
	Status               DeviceStatus `json:"status"`
	ActivatedAt          time.Time    `json:"activated_at"`
	LastSeenAt           time.Time    `json:"last_seen_at"`
	DeactivatedAt        *time.Time   `json:"deactivated_at"`
}

// Issuance records one signed license token. Every Activate/Refresh produces
// an issuance row; revoking an issuance invalidates its token at the next
// refresh (the local runtime re-checks via the server).
type Issuance struct {
	ID        IssuanceID `json:"id"`
	AccountID AccountID  `json:"account_id"`
	SeatID    SeatID     `json:"seat_id"`
	DeviceID  DeviceID   `json:"device_id"`
	KeyID     KeyID      `json:"key_id"`
	TokenHash string     `json:"token_hash"` // SHA-256 of the signed token, for lookup/revocation
	Nonce     string     `json:"nonce"`
	IssuedAt  time.Time  `json:"issued_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at"`
}

// AuditEvent is an append-only record of a significant licensing action.
type AuditEvent struct {
	ID        AuditID   `json:"id"`
	AccountID AccountID `json:"account_id"`
	ActorID   string    `json:"actor_id"` // who/what performed the action (device id, admin id, "system")
	EventType string    `json:"event_type"`
	Metadata  string    `json:"metadata"` // JSON blob; '' when none
	CreatedAt time.Time `json:"created_at"`
}

// Common audit event types.
const (
	AuditEventActivate    = "license.activate"
	AuditEventRefresh     = "license.refresh"
	AuditEventDeactivate  = "license.deactivate"
	AuditEventBlockDevice = "license.device.block"
	AuditEventSeatAssign  = "license.seat.assign"
	AuditEventWebhook     = "billing.webhook"
)
