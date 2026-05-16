package webui

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

func (s *Server) emitPushEvent(ctx context.Context, event pushEvent) {
	s.pushMu.Lock()
	registered := s.pushStatus.Registered && strings.TrimSpace(s.pushDeviceToken) != ""
	s.pushMu.Unlock()
	if !registered {
		return
	}
	if event.RuntimeID == "" {
		event.RuntimeID = s.cfg.SessionID
	}
	if event.SessionID == "" {
		event.SessionID = s.cfg.SessionID
	}
	if event.ProjectID == "" {
		event.ProjectID = s.cfg.CWD
	}
	if err := s.pushRelay.SendEvent(ctx, event); err != nil {
		s.setPushError(err)
		return
	}
	s.pushMu.Lock()
	s.pushStatus.LastError = ""
	s.pushStatus.LastEvent = string(event.Type)
	s.pushMu.Unlock()
}

func (s *Server) handlePushRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req pushDeviceRegistration
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid push registration request"})
		return
	}
	req.DeviceToken = strings.TrimSpace(req.DeviceToken)
	req.Platform = strings.ToLower(strings.TrimSpace(req.Platform))
	if req.DeviceToken == "" || req.Platform != "ios" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ios deviceToken is required"})
		return
	}
	if err := s.pushRelay.RegisterDevice(r.Context(), req); err != nil {
		s.setPushError(err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	s.pushMu.Lock()
	s.pushDeviceToken = req.DeviceToken
	s.pushStatus.Enabled = true
	s.pushStatus.Registered = true
	s.pushStatus.LastError = ""
	s.pushStatus.RegisteredAt = time.Now().UTC().Format(time.RFC3339)
	status := s.pushStatus
	s.pushMu.Unlock()
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handlePushStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	s.pushMu.Lock()
	status := s.pushStatus
	s.pushMu.Unlock()
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) setPushError(err error) {
	s.pushMu.Lock()
	defer s.pushMu.Unlock()
	s.pushStatus.Enabled = true
	s.pushStatus.LastError = err.Error()
}
