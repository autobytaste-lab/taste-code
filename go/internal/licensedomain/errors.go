// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package licensedomain

import "errors"

// Sentinel errors for the service layer. Handlers map these to HTTP status
// codes (see cmd/tastecode-license-server). Using sentinels rather than typed
// errors keeps the API simple and matches the gateway package's style.
var (
	// ErrMissingActivationKey is returned when an activate request omits the
	// activation key. Maps to HTTP 400.
	ErrMissingActivationKey = errors.New("licensedomain: activation key is required")
	// ErrMissingDeviceThumbprint is returned when an activate request omits
	// the device public-key thumbprint. Maps to HTTP 400.
	ErrMissingDeviceThumbprint = errors.New("licensedomain: device public key thumbprint is required")
	// ErrMissingDevicePublicKey is returned when an activate request omits
	// the device public key. Maps to HTTP 400.
	ErrMissingDevicePublicKey = errors.New("licensedomain: device public key is required")

	// ErrActivationKeyNotFound is returned when the activation key does not
	// map to a seat. Maps to HTTP 404.
	ErrActivationKeyNotFound = errors.New("licensedomain: activation key not found")
	// ErrSeatSuspended is returned when the seat exists but is suspended.
	// Maps to HTTP 403.
	ErrSeatSuspended = errors.New("licensedomain: seat is suspended")
	// ErrSeatNotFound is returned when the referenced seat does not exist.
	// Maps to HTTP 404.
	ErrSeatNotFound = errors.New("licensedomain: seat not found")

	// ErrSubscriptionNotFound is returned when the seat's subscription is
	// missing. Maps to HTTP 404.
	ErrSubscriptionNotFound = errors.New("licensedomain: subscription not found")
	// ErrSubscriptionNotActive is returned when the subscription is in a
	// non-activating status (canceled/ended). Maps to HTTP 402.
	ErrSubscriptionNotActive = errors.New("licensedomain: subscription is not active")

	// ErrPlanNotFound is returned when the plan referenced by the
	// subscription is missing. Maps to HTTP 500 (configuration error).
	ErrPlanNotFound = errors.New("licensedomain: plan not found")

	// ErrDeviceLimitReached is returned when the seat already has its
	// maximum number of active devices. Maps to HTTP 409.
	ErrDeviceLimitReached = errors.New("licensedomain: device limit reached for seat")
	// ErrDeviceBlocked is returned when the device's public key has been
	// blocked server-side. Maps to HTTP 403.
	ErrDeviceBlocked = errors.New("licensedomain: device is blocked")
	// ErrDeviceBoundElsewhere is returned when a device's public key is
	// already bound to a different seat/account. Maps to HTTP 409.
	ErrDeviceBoundElsewhere = errors.New("licensedomain: device is bound to a different seat")
	// ErrDeviceNotFound is returned by Refresh/Deactivate when the device id
	// is unknown. Maps to HTTP 404.
	ErrDeviceNotFound = errors.New("licensedomain: device not found")
	// ErrDeviceThumbprintMismatch is returned when the request's device
	// thumbprint does not match the stored device. Maps to HTTP 403.
	ErrDeviceThumbprintMismatch = errors.New("licensedomain: device thumbprint does not match")
)

// Is reports whether err matches target across the sentinel set. Provided as
// a convenience for callers that prefer not to import errors directly.
func Is(err, target error) bool { return errors.Is(err, target) }
