// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/license"
)

// licenseEnforcementDisabled reports whether licensing is effectively off for
// this server. When no LicenseManager is wired (development builds, or when
// TASTECODE_LICENSE_DISABLED=1), every request is allowed through and the
// gate middleware is a no-op.
func (s *Server) licenseEnforcementDisabled() bool {
	if s.cfg.LicenseManager == nil {
		return true
	}
	if envBool("TASTECODE_LICENSE_DISABLED") {
		return true
	}
	return false
}

// Server.registerLicenseRoutes registers the license status / activation API.
// These routes are reachable while the app is unlicensed, so they must be in
// the pairing-auth allowlist (see isLicensePath) and never behind the license
// gate.
func (s *Server) registerLicenseRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/license/status", s.handleLicenseStatus)
	mux.HandleFunc("/api/license/activate", s.handleLicenseActivate)
	mux.HandleFunc("/api/license/refresh", s.handleLicenseRefresh)
	mux.HandleFunc("/api/license/deactivate", s.handleLicenseDeactivate)
	mux.HandleFunc("/api/license/features", s.handleLicenseFeatures)
}

// isLicensePath reports whether path is part of the license API. These paths
// are exempt from both pairing auth and the license gate so that an unlicensed
// client can read status and submit an activation key.
func isLicensePath(path string) bool {
	return path == "/api/license/status" ||
		path == "/api/license/activate" ||
		path == "/api/license/refresh" ||
		path == "/api/license/deactivate" ||
		path == "/api/license/features"
}

// handleLicenseStatus returns the current license state plus device identity
// for the activation UI.
func (s *Server) handleLicenseStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	resp := s.licenseStatusResponse()
	writeJSON(w, http.StatusOK, resp)
}

// licenseStatusResponse builds the status DTO. When licensing is disabled the
// response reports an explicit "disabled" state so the UI can hide the gate.
func (s *Server) licenseStatusResponse() map[string]any {
	if s.licenseEnforcementDisabled() {
		return map[string]any{
			"state":       "disabled",
			"hasLicense":  false,
			"enforcement": false,
			"serverTime":  time.Now().UTC().Format(time.RFC3339),
		}
	}
	mgr := s.cfg.LicenseManager
	status := mgr.Status()
	identity := mgr.Identity()
	return map[string]any{
		"state":                 string(status.State),
		"hasLicense":            status.HasLicense,
		"enforcement":           true,
		"plan":                  status.Plan,
		"seatId":                status.SeatID,
		"deviceId":              status.DeviceID,
		"features":              featureFlagsToStrings(status.Features),
		"expiresAt":             formatRFC3339(status.ExpiresAt),
		"graceUntil":            formatRFC3339(status.GraceUntil),
		"refreshAfter":          formatRFC3339(status.RefreshAfter),
		"serverTime":            formatRFC3339(status.ServerTime),
		"deviceThumbprint":      identity.Thumbprint,
		"deviceFingerprintHash": identity.Fingerprint.Hash,
		"error":                 status.Error,
	}
}

// handleLicenseActivate accepts an activation key (either a directly-pasted
// signed license token for local-only mode, or a server-exchangeable code when
// a licensing server is configured) and installs it.
func (s *Server) handleLicenseActivate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.licenseEnforcementDisabled() {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "license enforcement is disabled on this runtime",
		})
		return
	}
	var req struct {
		ActivationKey string `json:"activation_key"`
	}
	req.ActivationKey = strings.TrimSpace(req.ActivationKey)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.ActivationKey == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "activation_key is required"})
		return
	}

	if err := s.cfg.LicenseManager.Activate(r.Context(), req.ActivationKey); err != nil {
		writeLicenseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.licenseStatusResponse())
}

// handleLicenseRefresh forces a refresh against the licensing server.
func (s *Server) handleLicenseRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.licenseEnforcementDisabled() {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "license enforcement is disabled on this runtime",
		})
		return
	}
	if err := s.cfg.LicenseManager.Refresh(r.Context()); err != nil {
		writeLicenseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.licenseStatusResponse())
}

// handleLicenseDeactivate wipes the local license cache and device identity,
// returning the app to the unlicensed activation gate.
func (s *Server) handleLicenseDeactivate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.licenseEnforcementDisabled() {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "license enforcement is disabled on this runtime",
		})
		return
	}
	if err := s.cfg.LicenseManager.Deactivate(r.Context()); err != nil {
		writeLicenseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.licenseStatusResponse())
}

// handleLicenseFeatures returns the effective feature flags for the current
// license. Useful for the UI to decide which controls to show.
func (s *Server) handleLicenseFeatures(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if s.licenseEnforcementDisabled() {
		writeJSON(w, http.StatusOK, map[string]any{"features": []string{}, "enforcement": false})
		return
	}
	status := s.cfg.LicenseManager.Status()
	writeJSON(w, http.StatusOK, map[string]any{
		"features":    featureFlagsToStrings(status.Features),
		"enforcement": true,
		"state":       string(status.State),
	})
}

// writeLicenseError maps a license package error to an HTTP response. Unknown
// signature / wrong-device / version errors are 422 (the token is
// well-formed but unacceptable); expired is 402 (payment required to renew);
// server/network errors are 502.
func writeLicenseError(w http.ResponseWriter, err error) {
	switch {
	case license.IsVerify(err, license.ErrBadSignature),
		license.IsVerify(err, license.ErrUnknownKey),
		license.IsVerify(err, license.ErrUnsupportedAlg),
		license.IsVerify(err, license.ErrMalformed):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"error":  "invalid license",
			"reason": licenseErrorReason(err),
		})
	case license.IsVerify(err, license.ErrWrongDevice):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"error":  "license is not bound to this device",
			"reason": string(license.ErrWrongDevice),
		})
	case license.IsVerify(err, license.ErrVersionRange):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"error":  "license does not cover this app version",
			"reason": string(license.ErrVersionRange),
		})
	case license.IsVerify(err, license.ErrReplayNonce):
		writeJSON(w, http.StatusConflict, map[string]string{
			"error":  "license has already been used",
			"reason": string(license.ErrReplayNonce),
		})
	case license.IsVerify(err, license.ErrExpired),
		license.IsVerify(err, license.ErrGraceExpired):
		writeJSON(w, http.StatusPaymentRequired, map[string]string{
			"error":  "license expired",
			"reason": licenseErrorReason(err),
		})
	case errors.Is(err, errLicenseServerUnreachable):
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"error":  "could not reach licensing server",
			"reason": "server_unreachable",
		})
	default:
		// Includes the noop-client "no licensing server configured" case.
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"error":  err.Error(),
			"reason": "activation_failed",
		})
	}
}

// licenseErrorReason extracts the VerifyErrorReason string if present, else
// returns a generic label.
func licenseErrorReason(err error) string {
	var ve *license.VerifyError
	if errors.As(err, &ve) {
		return string(ve.Reason)
	}
	return "activation_failed"
}

// featureFlagsToStrings converts a slice of FeatureFlag to plain strings for
// JSON serialization. nil returns an empty (non-null) slice.
func featureFlagsToStrings(flags []license.FeatureFlag) []string {
	out := make([]string, 0, len(flags))
	for _, f := range flags {
		out = append(out, string(f))
	}
	return out
}

// formatRFC3339 returns the RFC3339 string of t, or "" if t is nil.
func formatRFC3339(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// errLicenseServerUnreachable is returned by an ActivationClient wrapper when
// the underlying HTTP call fails (as opposed to returning a non-2xx). It lets
// writeLicenseError distinguish network failures from server rejections.
var errLicenseServerUnreachable = errors.New("license: licensing server unreachable")
