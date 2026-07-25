// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package license

import "errors"

// RequireFeatureError is returned by RequireFeature when the current license
// does not grant the requested feature. Handlers map it to HTTP 402.
type RequireFeatureError struct {
	Feature FeatureFlag
	State   LicenseStateKind
}

// Error implements error.
func (e *RequireFeatureError) Error() string {
	return "license: feature " + string(e.Feature) + " not available (state=" + string(e.State) + ")"
}

// IsRequireFeature reports whether err is a *RequireFeatureError.
func IsRequireFeature(err error) bool {
	var rfe *RequireFeatureError
	return errors.As(err, &rfe)
}

// Gate is the feature-entitlement check used by premium call sites. A nil Gate
// (e.g. when licensing is disabled in development) always grants access.
//
// Call sites should prefer this over Manager.HasFeature so they get a typed
// error they can map to a 402 response without re-checking state.
type Gate struct {
	mgr *Manager
}

// NewGate returns a Gate backed by mgr.
func NewGate(mgr *Manager) *Gate { return &Gate{mgr: mgr} }

// RequireFeature returns a *RequireFeatureError if the current license does
// not grant f. A nil Gate (or nil Manager) always passes — this is the escape
// hatch for development builds where licensing is not initialized.
func (g *Gate) RequireFeature(f FeatureFlag) error {
	if g == nil || g.mgr == nil {
		return nil
	}
	if g.mgr.HasFeature(f) {
		return nil
	}
	return &RequireFeatureError{Feature: f, State: g.mgr.Status().State}
}

// defaultGate is the process-wide gate used by RequireFeatureOr. It is set by
// the runtime on startup via SetDefaultGate; call sites that did not receive a
// *Gate through dependency injection fall back to it.
var defaultGate *Gate

// SetDefaultGate installs the process-wide gate used by RequireFeatureOr.
func SetDefaultGate(g *Gate) { defaultGate = g }

// RequireFeatureOr uses the default gate (set via SetDefaultGate). It is a
// convenience for call sites that did not receive a *Gate through dependency
// injection. If no default gate is set, the check passes (development mode).
func RequireFeatureOr(f FeatureFlag) error {
	if defaultGate == nil {
		return nil
	}
	return defaultGate.RequireFeature(f)
}
