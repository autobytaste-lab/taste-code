// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
)

// Server.handleHealth implements the handle health operation for the Server receiver.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	status := "ready"
	if strings.TrimSpace(s.cfg.ProviderError) != "" {
		status = "degraded"
	}
	writeJSON(w, http.StatusOK, healthResponse{
		OK:             true,
		Status:         status,
		RuntimeReady:   s.cfg.Submit != nil,
		DesktopBundled: strings.TrimSpace(os.Getenv("TASTECODE_DESKTOP_BUNDLED")) == "1",
		SessionID:      s.cfg.SessionID,
		Provider:       s.cfg.Provider,
		ProviderHealth: s.cfg.ProviderHealth,
		ProviderError:  s.cfg.ProviderError,
		CWD:            s.cfg.CWD,
		Timestamp:      time.Now().UTC().Format(time.RFC3339),
	})
}

// Server.handleGatewayStatus implements the handle gateway status operation for the Server receiver.
func (s *Server) handleGatewayStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, s.currentGatewayStatus(r))
}

// Server.handleGatewayProjectAction implements the handle gateway project action operation for
// the Server receiver.
func (s *Server) handleGatewayProjectAction(w http.ResponseWriter, r *http.Request) {
	projectID, suffix, ok := parseGatewayProjectPath(r.URL.Path)
	if !ok || !strings.HasPrefix(suffix, "AutoByTaste") {
		http.NotFound(w, r)
		return
	}
	switch suffix {
	case "AutoByTaste":
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		chatID, workspaceRoot := AutoByTasteRequestScope(r, "", "")
		writeJSON(w, http.StatusOK, s.currentProjectAutoByTastetate(projectID, chatID, workspaceRoot))
	case "AutoByTaste/start":
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		s.handleGatewayAutoByTastetart(w, r, projectID)
	case "AutoByTaste/events":
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		s.handleGatewayAutoByTasteEvents(w, r, projectID)
	default:
		http.NotFound(w, r)
	}
}

// parseGatewayProjectPath implements the parse gateway project path operation.
func parseGatewayProjectPath(path string) (string, string, bool) {
	trimmed := strings.TrimPrefix(path, "/api/gateway/projects/")
	parts := strings.SplitN(trimmed, "/", 2)
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return "", "", false
	}
	projectID, err := url.PathUnescape(parts[0])
	if err != nil {
		projectID = parts[0]
	}
	return projectID, strings.Trim(parts[1], "/"), true
}

type gatewayAutoByTastetartRequest struct {
	Skill         string `json:"skill"`
	Args          string `json:"args,omitempty"`
	Mode          string `json:"mode,omitempty"`
	ChatID        string `json:"chatId,omitempty"`
	WorkspaceRoot string `json:"workspaceRoot,omitempty"`
}

// firstNonEmptyAutoByTastecope implements the first non empty AutoByTaste scope operation.
func firstNonEmptyAutoByTastecope(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// AutoByTasteRequestScope implements the AutoByTaste request scope operation.
func AutoByTasteRequestScope(r *http.Request, bodyChatID, bodyWorkspaceRoot string) (string, string) {
	query := r.URL.Query()
	chatID := strings.TrimSpace(firstNonEmptyAutoByTastecope(bodyChatID, query.Get("chatId"), query.Get("chat_id"), r.Header.Get("X-TasteCode-Chat-ID")))
	workspaceRoot := strings.TrimSpace(firstNonEmptyAutoByTastecope(bodyWorkspaceRoot, query.Get("workspaceRoot"), query.Get("workspace_root"), r.Header.Get("X-TasteCode-Workspace-Root")))
	return chatID, workspaceRoot
}

// Server.AutoByTastetatusForScope implements the AutoByTaste status for scope operation for the
// Server receiver.
func (s *Server) AutoByTastetatusForScope(chatID, workspaceRoot string) runtimepkg.AutoByTastePublicStatus {
	if s.cfg.AutoByTastetatusForChat != nil {
		return s.cfg.AutoByTastetatusForChat(chatID, workspaceRoot)
	}
	if s.cfg.AutoByTastetatus != nil {
		return s.cfg.AutoByTastetatus()
	}
	return runtimepkg.AutoByTastetate{}.PublicStatus()
}

// Server.setAutoByTasteForScope implements the set AutoByTaste for scope operation for the
// Server receiver.
func (s *Server) setAutoByTasteForScope(chatID, workspaceRoot string, state runtimepkg.AutoByTastetate) bool {
	if s.cfg.SetAutoByTasteForChat != nil {
		s.cfg.SetAutoByTasteForChat(chatID, workspaceRoot, state)
		return true
	}
	if s.cfg.SetAutoByTaste != nil {
		s.cfg.SetAutoByTaste(state)
		return true
	}
	return false
}

// Server.handleGatewayAutoByTastetart implements the handle gateway AutoByTaste start operation
// for the Server receiver.
func (s *Server) handleGatewayAutoByTastetart(w http.ResponseWriter, r *http.Request, projectID string) {
	if s.cfg.SetAutoByTaste == nil && s.cfg.SetAutoByTasteForChat == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"code":       "AutoByTaste_unavailable",
			"message":    "AutoByTaste runtime state is not writable in this server",
			"request_id": r.Header.Get("X-Request-ID"),
		})
		return
	}
	var input gatewayAutoByTastetartRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"code":       "bad_json",
			"message":    "request body must be valid JSON",
			"request_id": r.Header.Get("X-Request-ID"),
		})
		return
	}
	mode := strings.ToLower(strings.TrimSpace(input.Mode))
	skill := strings.ToLower(strings.TrimSpace(input.Skill))
	if skill == "" {
		skill = "brainstorming"
	}
	if skill == "transformer" || skill == "transform" || skill == "auto" || mode == "transform" || mode == "auto" {
		mode = string(runtimepkg.AutoByTasteModeTransformer)
		skill = "brainstorming"
	}
	var state runtimepkg.AutoByTastetate
	switch {
	case mode == string(runtimepkg.AutoByTasteModeTransformer):
		state = runtimepkg.NewTransformerAutoByTastetate(input.Args)
	case skill == "brainstorming":
		state = runtimepkg.NewBundledBrainstormingAutoByTastetate()
		state.Requirement = strings.TrimSpace(input.Args)
	default:
		writeJSON(w, http.StatusConflict, map[string]any{
			"code":       "AutoByTaste_skill_unsupported",
			"message":    "requested AutoByTaste skill is not bundled or supported in v1",
			"request_id": r.Header.Get("X-Request-ID"),
		})
		return
	}
	chatID, workspaceRoot := AutoByTasteRequestScope(r, input.ChatID, input.WorkspaceRoot)
	s.setAutoByTasteForScope(chatID, workspaceRoot, state)
	s.publishProjectAutoByTastetatus(projectID, state.PublicStatus())
	writeJSON(w, http.StatusCreated, projectAutoByTasteResponse(projectID, state.PublicStatus()))
}

// Server.handleGatewayAutoByTasteEvents implements the handle gateway AutoByTaste events
// operation for the Server receiver.
func (s *Server) handleGatewayAutoByTasteEvents(w http.ResponseWriter, r *http.Request, projectID string) {
	if _, ok := w.(http.Flusher); !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming is not supported"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Accel-Buffering", "no")

	updates, unsubscribe := s.AutoByTasteHub.Subscribe(projectID)
	defer unsubscribe()
	writeSSEEvent(w, "ready", map[string]any{"project_id": projectID})
	for {
		select {
		case event, ok := <-updates:
			if !ok {
				return
			}
			writeSSEEvent(w, event.Type, event)
		case <-r.Context().Done():
			return
		}
	}
}

// Server.currentProjectAutoByTastetate implements the current project AutoByTaste state
// operation for the Server receiver.
func (s *Server) currentProjectAutoByTastetate(projectID string, chatID string, workspaceRoot string) map[string]any {
	state := s.AutoByTastetatusForScope(chatID, workspaceRoot)
	return projectAutoByTasteResponse(projectID, state)
}

// projectAutoByTasteResponse implements the project AutoByTaste response operation.
func projectAutoByTasteResponse(projectID string, state runtimepkg.AutoByTastePublicStatus) map[string]any {
	body := map[string]any{}
	data, err := json.Marshal(state)
	if err == nil {
		_ = json.Unmarshal(data, &body)
	}
	body["project_id"] = projectID
	if _, ok := body["status"]; !ok || strings.TrimSpace(fmt.Sprint(body["status"])) == "" {
		body["status"] = string(runtimepkg.AutoByTastetatusInactive)
	}
	if _, ok := body["milestones"]; !ok || body["milestones"] == nil {
		body["milestones"] = map[string]bool{}
	}
	if _, ok := body["available_actions"]; !ok || body["available_actions"] == nil {
		body["available_actions"] = []any{}
	}
	return body
}

// Server.publishProjectAutoByTastetatus implements the publish project AutoByTaste status
// operation for the Server receiver.
func (s *Server) publishProjectAutoByTastetatus(projectID string, state runtimepkg.AutoByTastePublicStatus) {
	if s.AutoByTasteHub == nil {
		return
	}
	s.AutoByTasteHub.Publish(projectID, projectAutoByTasteResponse(projectID, state))
}

// Server.publishAutoByTastetatusToSubscribers implements the publish AutoByTaste status to
// subscribers operation for the Server receiver.
func (s *Server) publishAutoByTastetatusToSubscribers(state runtimepkg.AutoByTastePublicStatus) {
	if s.AutoByTasteHub == nil {
		return
	}
	s.AutoByTasteHub.PublishAll(func(projectID string) map[string]any {
		return projectAutoByTasteResponse(projectID, state)
	})
}

// Server.currentGatewayStatus implements the current gateway status operation for the Server receiver.
func (s *Server) currentGatewayStatus(r *http.Request) gatewayStatusResponse {
	pairing := s.currentPairingResponse(r, false)
	publicURL := strings.TrimSpace(pairing.PublicURL)
	tunnelConfigured := publicURL != "" || strings.TrimSpace(os.Getenv("TASTECODE_CLOUDFLARE_URL")) != "" || strings.TrimSpace(os.Getenv("TASTECODE_PUBLIC_BASE_URL")) != ""
	status := "ready"
	message := "TasteCode desktop gateway is running on this Mac. Pair the mobile app with the current code to connect."
	if strings.TrimSpace(s.cfg.ProviderError) != "" {
		status = "degraded"
		message = "TasteCode desktop gateway is running, but the selected model provider reported a problem."
	}
	tunnelHint := ""
	if tunnelConfigured {
		tunnelHint = "Public tunnel detected; mobile clients can use the public URL after pairing."
	} else {
		tunnelHint = "No public tunnel detected; use a LAN URL or start with --cloudflare-tunnel for remote access."
	}
	return gatewayStatusResponse{
		OK:                  true,
		Status:              status,
		RuntimeReady:        s.cfg.Submit != nil,
		SessionID:           s.cfg.SessionID,
		BaseURL:             pairing.BaseURL,
		PublicURL:           publicURL,
		LANURLs:             pairing.LANURLs,
		PairingAvailable:    pairing.Code != "",
		PairingCodeExpires:  pairing.ExpiresAt,
		PairingAuthRequired: s.requiresPairingAuth(r),
		CloudflareRequest:   isCloudflareForwardedRequest(r),
		TunnelConfigured:    tunnelConfigured,
		TunnelHint:          tunnelHint,
		PermissionMode:      s.currentPermissionMode(),
		CWD:                 s.cfg.CWD,
		Message:             message,
	}
}

// Server.handleSession implements the handle session operation for the Server receiver.
func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	AutoByTaste := runtimepkg.AutoByTastetate{}.PublicStatus()
	if s.cfg.AutoByTastetatus != nil {
		AutoByTaste = s.cfg.AutoByTastetatus()
	}
	writeJSON(w, http.StatusOK, sessionResponse{
		Model:           s.cfg.Model,
		Provider:        s.cfg.Provider,
		ProviderHealth:  s.cfg.ProviderHealth,
		ProviderError:   s.cfg.ProviderError,
		SessionID:       s.cfg.SessionID,
		SessionBackend:  firstNonEmpty(s.cfg.SessionBackend, defaultSessionBackend(s.cfg.AutosavePath)),
		SessionURI:      firstNonEmpty(s.cfg.SessionURI, s.cfg.AutosavePath),
		AutosavePath:    s.cfg.AutosavePath,
		PermissionMode:  s.currentPermissionMode(),
		Theme:           s.cfg.Theme,
		CWD:             s.cfg.CWD,
		BaseCommit:      s.cfg.BaseCommit,
		ReasoningEffort: s.cfg.ReasoningEffort,
		BroadCWDAllowed: s.cfg.BroadCWDAllowed,
		ContextUsed:     s.cfg.ContextUsed,
		ContextMax:      s.cfg.ContextMax,
		AutoByTaste:     AutoByTaste,
	})
}
