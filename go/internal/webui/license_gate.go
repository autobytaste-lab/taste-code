// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"net/http"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/license"
)

// premiumRoutePrefixes lists the API route prefixes that require an active
// license. Anything not in this list (and not in the license/auth allowlist)
// stays accessible even when unlicensed, so the UI can render settings,
// diagnostics, and the activation gate itself.
//
// The intent is "block the valuable stuff", not "brick everything": a user
// staring at the activation screen can still change theme, view logs, and
// inspect providers — they just can't run turns, agents, or workforce teams.
var premiumRoutePrefixes = []string{
	"/api/turn",
	"/api/workforce",
	"/api/ask/",
	"/api/voice/transcribe",
	"/api/inference/audio/",
	"/api/audio-inference/",
}

// licenseGateExempt reports whether a path must bypass the license gate. This
// mirrors isPairingPath + isLicensePath: the gate must not lock the user out
// of reading status, submitting an activation key, or signing in.
func licenseGateExempt(path string) bool {
	if isLicensePath(path) {
		return true
	}
	if path == "/api/health" || path == "/api/gateway/status" || path == "/api/session" {
		return true
	}
	if strings.HasPrefix(path, "/api/auth/") {
		return true
	}
	if strings.HasPrefix(path, "/api/settings") {
		return true
	}
	if strings.HasPrefix(path, "/api/providers") {
		// Provider configuration must remain editable so a user can set up
		// their API keys before activating. Actual inference (/api/turn) is
		// what gets gated.
		return true
	}
	return false
}

// isPremiumRoute reports whether path is one of the routes that requires an
// active license.
func isPremiumRoute(path string) bool {
	for _, p := range premiumRoutePrefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	// Exact matches for turn endpoints that share the /api/turn prefix but
	// are not sub-paths.
	if path == "/api/turn" || path == "/api/turn/stop" {
		return true
	}
	return false
}

// withLicenseGate blocks premium API routes when no valid license is present.
// It is a no-op when licensing is disabled (no LicenseManager wired, or
// TASTECODE_LICENSE_DISABLED=1), so development builds are unaffected.
//
// The gate sits INSIDE withPairingAuth in the middleware chain so that the
// pairing/auth allowlist still applies first. Exempt paths (license API,
// auth, settings, providers) pass through regardless of license state.
func (s *Server) withLicenseGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.licenseEnforcementDisabled() {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		if licenseGateExempt(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if !isPremiumRoute(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		// Premium route — require an active or grace license.
		mgr := s.cfg.LicenseManager
		state := mgr.Status().State
		switch state {
		case license.StateLicensed, license.StateGrace:
			next.ServeHTTP(w, r)
		default:
			// 402 Payment Required is the semantically correct status for
			// "this resource exists but you have not paid for it".
			w.Header().Set("X-TasteCode-License-Required", string(state))
			writeJSON(w, http.StatusPaymentRequired, map[string]any{
				"error": "license_required",
				"state": string(state),
				// Tell the client where to send the user.
				"activateUrl": "/api/license/activate",
				"statusUrl":   "/api/license/status",
			})
		}
	})
}
