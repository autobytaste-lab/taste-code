// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const openClawControlKind = "tastecode.openclaw.control.v1"

type openClawControlRequest struct {
	Action string `json:"action"`
}

// Server.handleOpenClawManifest advertises the small control surface OpenClaw can use.
func (s *Server) handleOpenClawManifest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"kind":   openClawControlKind,
		"status": "available",
		"auth": map[string]any{
			"type":      "pairing_bearer",
			"pair":      "/api/pairing",
			"verify":    "/api/pairing/verify",
			"header":    "Authorization: Bearer <token>",
			"required":  s.requiresPairingAuth(r),
			"tokenTTL":  pairedRuntimeTokenTTL.String(),
			"tokenHint": "Use the same pairing token accepted by TasteCode runtime APIs.",
		},
		"endpoints": map[string]string{
			"control": "/api/openclaw/control",
			"turn":    "/api/turn",
			"stop":    "/api/turn/stop",
			"health":  "/api/health",
			"session": "/api/session",
		},
		"actions": []string{"status", "prompt", "stop"},
		"stream": map[string]string{
			"contentType": "application/x-ndjson",
			"eventShape":  "same as /api/turn",
		},
	})
}

// Server.handleOpenClawControl gives OpenClaw one stable endpoint for controlling TasteCode.
func (s *Server) handleOpenClawControl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("read request body: %v", err)})
		return
	}
	restore := func() {
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	var req openClawControlRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "status":
		s.writeOpenClawStatus(w, r)
	case "prompt", "submit", "turn":
		restore()
		s.handleTurn(w, r)
	case "stop", "cancel":
		restore()
		s.handleTurnStop(w, r)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "action must be one of: status, prompt, stop"})
	}
}

// Server.writeOpenClawStatus writes a compact machine-readable control status.
func (s *Server) writeOpenClawStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"kind":             openClawControlKind,
		"ok":               true,
		"status":           "ready",
		"sessionId":        s.cfg.SessionID,
		"provider":         s.cfg.Provider,
		"providerHealth":   s.cfg.ProviderHealth,
		"providerError":    s.cfg.ProviderError,
		"cwd":              firstNonEmpty(s.requestWorkspaceRoot(r), s.cfg.CWD),
		"permissionMode":   s.cfg.PermissionMode,
		"pairingRequired":  s.requiresPairingAuth(r),
		"pairingAvailable": true,
		"timestamp":        time.Now().UTC().Format(time.RFC3339),
	})
}
