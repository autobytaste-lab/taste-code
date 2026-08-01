// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"

	gatewaypkg "github.com/autobytaste-lab/tastecode-go/internal/gateway"
)

// Server.googleAuthEnabled reports whether Google OAuth login is available on this
// runtime. It mirrors handleGoogleExchange's verifier resolution: an injected
// verifier (tests/config) or the TASTECODE_GOOGLE_AUTH=1 env opt-in.
func (s *Server) googleAuthEnabled() bool {
	return s.cfg.GoogleTokenVerifier != nil || os.Getenv("TASTECODE_GOOGLE_AUTH") == "1"
}

// Server.handleGoogleExchange implements Google OAuth token exchange for the local
// runtime API. It mirrors gateway.Server.handleGoogleExchange: the Flutter desktop
// client posts the id_token/access_token obtained from google_sign_in, the verifier
// resolves the Google identity, and issueRuntimeLogin creates a runtime auth session
// (token + tastecode_session cookie) exactly like the Clerk/Tailscale/dev flows.
func (s *Server) handleGoogleExchange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	// Resolve a verifier: prefer the injected one (tests/config), then fall back to
	// the env-driven GoogleHTTPTokenVerifier when TASTECODE_GOOGLE_AUTH=1.
	verifier := s.cfg.GoogleTokenVerifier
	if verifier == nil && os.Getenv("TASTECODE_GOOGLE_AUTH") == "1" {
		verifier = gatewaypkg.GoogleHTTPTokenVerifier{Audience: strings.TrimSpace(os.Getenv("TASTECODE_GOOGLE_CLIENT_ID"))}
	}
	if verifier == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	var input struct {
		IDToken     string `json:"id_token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	identity, err := verifier.VerifyGoogleToken(r.Context(), strings.TrimSpace(input.IDToken), strings.TrimSpace(input.AccessToken))
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "google token is invalid"})
		return
	}
	identity.Provider = gatewaypkg.AuthProviderGoogle
	s.issueRuntimeLogin(w, r, identity)
}
