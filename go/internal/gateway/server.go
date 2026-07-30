// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type ServerConfig struct {
	Repository          Repository
	Auth                *AuthService
	Audit               *AuditService
	Projects            *ProjectService
	Workers             *WorkerManager
	Sandbox             SandboxAdapter
	Runtime             RuntimeBridge
	AutoByTaste         *AutoByTasteervice
	GoogleTokenVerifier GoogleTokenVerifier
	BindAddress         string
	Version             string
}

type Server struct {
	cfg ServerConfig
}

// NewServer constructs and returns server.
func NewServer(cfg ServerConfig) *Server { return &Server{cfg: cfg} }

// Server.ServeHTTP handles an HTTP request and writes the corresponding response.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/gateway/health":
		s.handleHealth(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/api/auth/me":
		s.handleAuthMe(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/auth/logout":
		s.handleAuthLogout(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/api/auth/providers":
		s.handleAuthProviders(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/auth/tailscale/login":
		s.handleTailscaleLogin(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/auth/google/exchange":
		s.handleGoogleExchange(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/auth/dev/login":
		s.handleDevLogin(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/gateway/projects":
		s.withAuth(w, r, s.handleCreateProject)
	case r.Method == http.MethodGet && r.URL.Path == "/api/gateway/audit":
		s.withAuth(w, r, s.handleAudit)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/files"):
		s.withAuth(w, r, s.handleReadProjectFile)
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/files"):
		s.withAuth(w, r, s.handleWriteProjectFile)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/sessions"):
		s.withAuth(w, r, s.handleCreateRuntimeSession)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/sessions/") && strings.HasSuffix(r.URL.Path, "/tools"):
		s.withAuth(w, r, s.handleRuntimeTool)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/AutoByTaste"):
		s.withAuth(w, r, s.handleAutoByTastetate)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/AutoByTaste/start"):
		s.withAuth(w, r, s.handleAutoByTastetart)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/AutoByTaste/run"):
		s.withAuth(w, r, s.handleAutoByTasteRun)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/AutoByTaste/milestones"):
		s.withAuth(w, r, s.handleAutoByTasteMilestone)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/AutoByTaste/approve"):
		s.withAuth(w, r, s.handleAutoByTasteApprove)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/AutoByTaste/events"):
		s.withAuth(w, r, s.handleAutoByTasteEvents)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/sessions/") && strings.HasSuffix(r.URL.Path, "/messages"):
		s.withAuth(w, r, s.handleRuntimeMessage)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/gateway/sessions/") && strings.HasSuffix(r.URL.Path, "/events"):
		s.withAuth(w, r, s.handleRuntimeEvents)
	default:
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
	}
}

// Server.handleHealth implements the handle health operation for the Server receiver.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	status := map[string]any{"status": "ok", "version": s.cfg.Version, "bind_address": s.cfg.BindAddress}
	if s.cfg.Sandbox != nil {
		status["sandbox"] = s.cfg.Sandbox.Status()
	}
	writeJSON(w, http.StatusOK, status)
}

// Server.handleAuthProviders implements the handle auth providers operation for the Server receiver.
func (s *Server) handleAuthProviders(w http.ResponseWriter, r *http.Request) {
	googleEnabled := s.cfg.GoogleTokenVerifier != nil || os.Getenv("TASTECODE_GOOGLE_AUTH") == "1"
	providers := []map[string]any{
		{"id": AuthProviderTailscale, "label": "Tailscale", "type": "header", "login_url": "/api/auth/tailscale/login", "enabled": true},
		{"id": AuthProviderGoogle, "label": "Google", "type": "oidc", "login_url": "/api/auth/google/exchange", "enabled": googleEnabled},
		{"id": "google-sign-in", "label": "Google", "type": "oidc", "login_url": "/api/auth/google/exchange", "enabled": googleEnabled},
		{"id": AuthProviderApple, "label": "Apple", "type": "oidc", "enabled": false},
		{"id": AuthProviderGitHub, "label": "GitHub", "type": "oauth", "enabled": false},
	}
	if os.Getenv("TASTECODE_DEV_AUTH") == "1" {
		providers = append(providers, map[string]any{"id": AuthProviderDev, "label": "Development", "type": "local", "login_url": "/api/auth/dev/login", "enabled": true})
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": providers})
}

// Server.handleAuthMe implements the handle auth me operation for the Server receiver.
func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	token := runtimeSessionToken(r)
	if token == "" {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	session, ok, err := s.cfg.Auth.ValidateRuntimeAuthSession(r.Context(), token)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "auth_failed", Message: "session validation failed", RequestID: requestID(r)})
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	user, userOK, err := s.cfg.Repository.GetRuntimeUser(r.Context(), session.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "auth_failed", Message: "user lookup failed", RequestID: requestID(r)})
		return
	}
	identity, identityOK, err := s.cfg.Repository.GetRuntimeIdentity(r.Context(), session.IdentityID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "auth_failed", Message: "identity lookup failed", RequestID: requestID(r)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "session": session, "user": optionalRuntimeUser(user, userOK), "identity": optionalRuntimeIdentity(identity, identityOK)})
}

// Server.handleAuthLogout implements the handle auth logout operation for the Server receiver.
func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if token := runtimeSessionToken(r); token != "" {
		if err := s.cfg.Auth.RevokeRuntimeAuthSession(r.Context(), token); err != nil {
			writeError(w, http.StatusInternalServerError, GatewayError{Code: "logout_failed", Message: "session could not be revoked", RequestID: requestID(r)})
			return
		}
	}
	clearRuntimeSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Server.handleTailscaleLogin implements the handle tailscale login operation for the Server receiver.
func (s *Server) handleTailscaleLogin(w http.ResponseWriter, r *http.Request) {
	input := tailscaleIdentityFromRequest(r)
	if input.ProviderSubject == "" {
		writeError(w, http.StatusUnauthorized, GatewayError{Code: "tailscale_identity_missing", Message: "Tailscale identity headers were not present", RequestID: requestID(r), Details: map[string]any{"hint": "run behind tailscale serve/funnel or a proxy that forwards authenticated identity headers"}})
		return
	}
	s.issueRuntimeLogin(w, r, input)
}

// Server.handleGoogleExchange implements Google OAuth token exchange for runtime web access.
func (s *Server) handleGoogleExchange(w http.ResponseWriter, r *http.Request) {
	verifier := s.cfg.GoogleTokenVerifier
	if verifier == nil && os.Getenv("TASTECODE_GOOGLE_AUTH") == "1" {
		verifier = GoogleHTTPTokenVerifier{Audience: strings.TrimSpace(os.Getenv("TASTECODE_GOOGLE_CLIENT_ID"))}
	}
	if verifier == nil {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	var input struct {
		IDToken     string `json:"id_token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_json", Message: "request body must be valid JSON", RequestID: requestID(r)})
		return
	}
	identity, err := verifier.VerifyGoogleToken(r.Context(), input.IDToken, input.AccessToken)
	if err != nil {
		writeError(w, http.StatusUnauthorized, GatewayError{Code: "google_token_invalid", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	identity.Provider = AuthProviderGoogle
	s.issueRuntimeLogin(w, r, identity)
}

// Server.handleDevLogin implements the handle dev login operation for the Server receiver.
func (s *Server) handleDevLogin(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("TASTECODE_DEV_AUTH") != "1" {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	var input struct {
		Email       string `json:"email"`
		Name        string `json:"name"`
		Subject     string `json:"subject"`
		DisplayName string `json:"display_name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if email == "" {
		email = "dev@localhost"
	}
	name := strings.TrimSpace(input.DisplayName)
	if name == "" {
		name = strings.TrimSpace(input.Name)
	}
	if name == "" {
		name = "TasteCode Developer"
	}
	subject := strings.TrimSpace(input.Subject)
	if subject == "" {
		subject = email
	}
	s.issueRuntimeLogin(w, r, ExternalIdentityInput{Provider: AuthProviderDev, ProviderSubject: subject, Email: email, EmailVerified: true, DisplayName: name})
}

// Server.issueRuntimeLogin implements the issue runtime login operation for the Server receiver.
func (s *Server) issueRuntimeLogin(w http.ResponseWriter, r *http.Request, input ExternalIdentityInput) {
	user, identity, err := s.cfg.Auth.UpsertExternalIdentity(r.Context(), input)
	if err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "login_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	result, err := s.cfg.Auth.CreateRuntimeAuthSession(r.Context(), user, identity, r.UserAgent(), r.RemoteAddr, 30*24*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "session_create_failed", Message: "session could not be created", RequestID: requestID(r)})
		return
	}
	setRuntimeSessionCookie(w, result.Token, result.Session.ExpiresAt)
	writeJSON(w, http.StatusOK, result)
}

// tailscaleIdentityFromRequest implements the tailscale identity from request operation.
func tailscaleIdentityFromRequest(r *http.Request) ExternalIdentityInput {
	loginName := firstHeader(r, "Tailscale-User-Login", "X-Tailscale-User-Login", "Tailscale-Login", "X-Webauth-User")
	name := firstHeader(r, "Tailscale-User-Name", "X-Tailscale-User-Name", "Tailscale-Name", "X-Webauth-Name")
	email := firstHeader(r, "Tailscale-User-Email", "X-Tailscale-User-Email", "Tailscale-Email", "X-Webauth-Email")
	nodeID := firstHeader(r, "Tailscale-Node-ID", "X-Tailscale-Node-ID")
	device := firstHeader(r, "Tailscale-Device-Name", "X-Tailscale-Device-Name", "Tailscale-Hostname", "X-Tailscale-Hostname")
	if email == "" && strings.Contains(loginName, "@") {
		email = loginName
	}
	subject := firstNonEmpty(nodeID, loginName, email, device)
	return ExternalIdentityInput{Provider: AuthProviderTailscale, ProviderSubject: subject, Email: strings.ToLower(strings.TrimSpace(email)), EmailVerified: email != "", DisplayName: firstNonEmpty(name, loginName, email, device), TailnetUser: loginName, TailnetDevice: device, TailnetNodeID: nodeID}
}

// firstHeader implements the first header operation.
func firstHeader(r *http.Request, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(r.Header.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

// firstNonEmpty implements the first non empty operation.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// optionalRuntimeUser implements the optional runtime user operation.
func optionalRuntimeUser(user RuntimeUser, ok bool) any {
	if !ok {
		return nil
	}
	return user
}

// optionalRuntimeIdentity implements the optional runtime identity operation.
func optionalRuntimeIdentity(identity RuntimeIdentity, ok bool) any {
	if !ok {
		return nil
	}
	return identity
}

// setRuntimeSessionCookie implements the set runtime session cookie operation.
func setRuntimeSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: "tastecode_session", Value: token, Path: "/", Expires: expires, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// clearRuntimeSessionCookie implements the clear runtime session cookie operation.
func clearRuntimeSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: "tastecode_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// Server.withAuth implements the with auth operation for the Server receiver.
func (s *Server) withAuth(w http.ResponseWriter, r *http.Request, next func(http.ResponseWriter, *http.Request, PairedDevice)) {
	credential := bearerToken(r)
	if credential != "" && !strings.HasPrefix(credential, "tcsess_") {
		device, ok, err := s.cfg.Auth.ValidateCredential(r.Context(), credential)
		if err != nil {
			writeError(w, http.StatusInternalServerError, GatewayError{Code: "auth_failed", Message: "credential validation failed", RequestID: requestID(r)})
			return
		}
		if ok {
			next(w, r, device)
			return
		}
	}
	if token := runtimeSessionToken(r); token != "" {
		session, ok, err := s.cfg.Auth.ValidateRuntimeAuthSession(r.Context(), token)
		if err != nil {
			writeError(w, http.StatusInternalServerError, GatewayError{Code: "auth_failed", Message: "session validation failed", RequestID: requestID(r)})
			return
		}
		if ok {
			next(w, r, virtualDeviceFromRuntimeSession(session))
			return
		}
	}
	writeError(w, http.StatusUnauthorized, GatewayError{Code: "unauthenticated", Message: "sign in or pair a device before using this endpoint", RequestID: requestID(r), Details: map[string]any{"auth": "required"}})
}

// bearerToken implements the bearer token operation.
func bearerToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(auth, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
}

// runtimeSessionToken implements the runtime session token operation.
func runtimeSessionToken(r *http.Request) string {
	if token := bearerToken(r); strings.HasPrefix(token, "tcsess_") {
		return token
	}
	if cookie, err := r.Cookie("tastecode_session"); err == nil {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}

// virtualDeviceFromRuntimeSession implements the virtual device from runtime session operation.
func virtualDeviceFromRuntimeSession(session RuntimeAuthSession) PairedDevice {
	return PairedDevice{ID: DeviceID("session-" + string(session.ID)), OwnerID: OwnerID(session.UserID), Label: string(session.Provider) + " session", CreatedAt: session.CreatedAt, LastSeenAt: session.LastSeenAt}
}

// Server.handleCreateProject implements the handle create project operation for the Server receiver.
func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request, device PairedDevice) {
	var input struct {
		WorkspacePath string `json:"workspace_path"`
		DisplayName   string `json:"display_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_json", Message: "request body must be valid JSON", RequestID: requestID(r)})
		return
	}
	project, err := s.cfg.Projects.OpenProject(r.Context(), input.WorkspacePath, input.DisplayName)
	if err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "project_open_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	worker, err := s.cfg.Workers.EnsureWorker(r.Context(), project.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "worker_start_failed", Message: "project worker could not start", RequestID: requestID(r)})
		return
	}
	project.ActiveWorkerID = worker.ID
	_ = s.cfg.Repository.SaveProject(r.Context(), project)
	_, _ = s.cfg.Audit.Record(r.Context(), AuditEvent{Type: AuditProjectOpened, ActorID: device.OwnerID, DeviceID: device.ID, ProjectID: project.ID, Target: project.WorkspacePath, Result: "success", RequestID: requestID(r)})
	writeJSON(w, http.StatusCreated, project)
}

// Server.handleAudit implements the handle audit operation for the Server receiver.
func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	events, err := s.cfg.Audit.ListRecent(r.Context(), 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "audit_list_failed", Message: "audit events could not be loaded", RequestID: requestID(r)})
		return
	}
	writeJSON(w, http.StatusOK, events)
}

// projectIDFromFilesPath implements the project id from files path operation.
func projectIDFromFilesPath(path string) (ProjectID, bool) {
	trimmed := strings.TrimPrefix(path, "/api/gateway/projects/")
	parts := strings.Split(trimmed, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] != "files" {
		return "", false
	}
	return ProjectID(parts[0]), true
}

// Server.handleReadProjectFile implements the handle read project file operation for the
// Server receiver.
func (s *Server) handleReadProjectFile(w http.ResponseWriter, r *http.Request, device PairedDevice) {
	projectID, ok := projectIDFromFilesPath(r.URL.Path)
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	relativePath := r.URL.Query().Get("path")
	absolutePath, err := s.cfg.Projects.ResolveProjectPath(r.Context(), projectID, relativePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "file_path_invalid", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	data, err := os.ReadFile(absolutePath)
	if err != nil {
		writeError(w, http.StatusNotFound, GatewayError{Code: "file_read_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	_, _ = s.cfg.Audit.Record(r.Context(), AuditEvent{Type: AuditFileOperation, ActorID: device.OwnerID, DeviceID: device.ID, ProjectID: projectID, Target: relativePath, Result: "read", RequestID: requestID(r)})
	writeJSON(w, http.StatusOK, map[string]string{"path": relativePath, "content": string(data)})
}

// Server.handleWriteProjectFile implements the handle write project file operation for the
// Server receiver.
func (s *Server) handleWriteProjectFile(w http.ResponseWriter, r *http.Request, device PairedDevice) {
	projectID, ok := projectIDFromFilesPath(r.URL.Path)
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	var input struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_json", Message: "request body must be valid JSON", RequestID: requestID(r)})
		return
	}
	absolutePath, err := s.cfg.Projects.ResolveProjectPath(r.Context(), projectID, input.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "file_path_invalid", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	if err := os.MkdirAll(filepath.Dir(absolutePath), 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "file_write_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	if err := os.WriteFile(absolutePath, []byte(input.Content), 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "file_write_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	_, _ = s.cfg.Audit.Record(r.Context(), AuditEvent{Type: AuditFileOperation, ActorID: device.OwnerID, DeviceID: device.ID, ProjectID: projectID, Target: input.Path, Result: "write", RequestID: requestID(r)})
	writeJSON(w, http.StatusOK, map[string]string{"path": input.Path, "status": "written"})
}

// projectIDFromSessionPath implements the project id from session path operation.
func projectIDFromSessionPath(path string) (ProjectID, bool) {
	trimmed := strings.TrimPrefix(path, "/api/gateway/projects/")
	parts := strings.Split(trimmed, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] != "sessions" {
		return "", false
	}
	return ProjectID(parts[0]), true
}

// sessionIDFromNestedPath implements the session id from nested path operation.
func sessionIDFromNestedPath(path, suffix string) (SessionID, bool) {
	trimmed := strings.TrimPrefix(path, "/api/gateway/sessions/")
	trimmed = strings.TrimSuffix(trimmed, suffix)
	trimmed = strings.TrimSuffix(trimmed, "/")
	if trimmed == "" || strings.Contains(trimmed, "/") {
		return "", false
	}
	return SessionID(trimmed), true
}

// Server.handleCreateRuntimeSession implements the handle create runtime session operation for
// the Server receiver.
func (s *Server) handleCreateRuntimeSession(w http.ResponseWriter, r *http.Request, device PairedDevice) {
	projectID, ok := projectIDFromSessionPath(r.URL.Path)
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	if s.cfg.Runtime == nil {
		writeError(w, http.StatusServiceUnavailable, GatewayError{Code: "runtime_unavailable", Message: "runtime bridge is not configured", RequestID: requestID(r)})
		return
	}
	if _, found, err := s.cfg.Repository.GetProject(r.Context(), projectID); err != nil || !found {
		writeError(w, http.StatusNotFound, GatewayError{Code: "project_not_found", Message: "project not found", RequestID: requestID(r)})
		return
	}
	var input struct {
		Prompt string `json:"prompt"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_json", Message: "request body must be valid JSON", RequestID: requestID(r)})
		return
	}
	session, err := s.cfg.Runtime.StartSession(r.Context(), projectID, input.Prompt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "session_start_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	_, _ = s.cfg.Audit.Record(r.Context(), AuditEvent{Type: AuditWorkerStarted, ActorID: device.OwnerID, DeviceID: device.ID, ProjectID: projectID, SessionID: session.ID, Target: "runtime_session", Result: "success", RequestID: requestID(r)})
	writeJSON(w, http.StatusCreated, session)
}

// Server.handleRuntimeTool implements the handle runtime tool operation for the Server receiver.
func (s *Server) handleRuntimeTool(w http.ResponseWriter, r *http.Request, device PairedDevice) {
	sessionID, ok := sessionIDFromNestedPath(r.URL.Path, "/tools")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	if s.cfg.Runtime == nil {
		writeError(w, http.StatusServiceUnavailable, GatewayError{Code: "runtime_unavailable", Message: "runtime bridge is not configured", RequestID: requestID(r)})
		return
	}
	var input struct {
		ToolName string `json:"tool_name"`
		Input    string `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || strings.TrimSpace(input.ToolName) == "" {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_tool_request", Message: "tool_name is required", RequestID: requestID(r)})
		return
	}
	result, err := s.cfg.Runtime.ExecuteTool(r.Context(), sessionID, input.ToolName, input.Input)
	if err != nil {
		writeError(w, http.StatusNotFound, GatewayError{Code: "tool_execution_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	_, _ = s.cfg.Audit.Record(r.Context(), AuditEvent{Type: AuditToolOperation, ActorID: device.OwnerID, DeviceID: device.ID, SessionID: sessionID, Target: input.ToolName, Result: "success", RequestID: requestID(r), Details: map[string]any{"tool_id": result.ID}})
	writeJSON(w, http.StatusOK, result)
}

// Server.handleRuntimeMessage implements the handle runtime message operation for the Server receiver.
func (s *Server) handleRuntimeMessage(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	sessionID, ok := sessionIDFromNestedPath(r.URL.Path, "/messages")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	var input struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || strings.TrimSpace(input.Text) == "" {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_message", Message: "text is required", RequestID: requestID(r)})
		return
	}
	event, err := s.cfg.Runtime.SendMessage(r.Context(), sessionID, input.Text)
	if err != nil {
		writeError(w, http.StatusNotFound, GatewayError{Code: "session_not_found", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	writeJSON(w, http.StatusAccepted, event)
}

// Server.handleRuntimeEvents implements the handle runtime events operation for the Server receiver.
func (s *Server) handleRuntimeEvents(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	sessionID, ok := sessionIDFromNestedPath(r.URL.Path, "/events")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	if r.URL.Query().Get("once") == "1" {
		_ = WriteSSE(w, "ready", map[string]any{"session_id": sessionID})
		return
	}
	events, cancel := s.cfg.Runtime.Subscribe(r.Context(), sessionID)
	defer cancel()
	for event := range events {
		if err := WriteSSE(w, string(event.Event), event); err != nil {
			return
		}
	}
}

// projectIDFromAutoByTastePath implements the project id from AutoByTaste path operation.
func projectIDFromAutoByTastePath(path, suffix string) (ProjectID, bool) {
	trimmed := strings.TrimPrefix(path, "/api/gateway/projects/")
	trimmed = strings.TrimSuffix(trimmed, suffix)
	trimmed = strings.TrimSuffix(trimmed, "/")
	if trimmed == "" || strings.Contains(trimmed, "/") {
		return "", false
	}
	return ProjectID(trimmed), true
}

// Server.requireAutoByTaste implements the require AutoByTaste operation for the Server receiver.
func (s *Server) requireAutoByTaste(w http.ResponseWriter, r *http.Request) (*AutoByTasteervice, bool) {
	if s.cfg.AutoByTaste == nil {
		writeError(w, http.StatusServiceUnavailable, GatewayError{Code: "AutoByTaste_not_configured", Message: "AutoByTaste service is not configured", RequestID: requestID(r)})
		return nil, false
	}
	return s.cfg.AutoByTaste, true
}

// Server.ensureProjectExists implements the ensure project exists operation for the Server receiver.
func (s *Server) ensureProjectExists(w http.ResponseWriter, r *http.Request, projectID ProjectID) bool {
	if _, found, err := s.cfg.Repository.GetProject(r.Context(), projectID); err != nil || !found {
		writeError(w, http.StatusNotFound, GatewayError{Code: "project_not_found", Message: "project not found", RequestID: requestID(r)})
		return false
	}
	return true
}

// Server.handleAutoByTastetate implements the handle AutoByTaste state operation for the Server
// receiver.
func (s *Server) handleAutoByTastetate(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	projectID, ok := projectIDFromAutoByTastePath(r.URL.Path, "/AutoByTaste")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	service, ok := s.requireAutoByTaste(w, r)
	if !ok || !s.ensureProjectExists(w, r, projectID) {
		return
	}
	state, err := service.GetProjectState(r.Context(), projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "AutoByTaste_state_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	writeJSON(w, http.StatusOK, state)
}

// Server.handleAutoByTastetart implements the handle AutoByTaste start operation for the Server
// receiver.
func (s *Server) handleAutoByTastetart(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	projectID, ok := projectIDFromAutoByTastePath(r.URL.Path, "/AutoByTaste/start")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	service, ok := s.requireAutoByTaste(w, r)
	if !ok || !s.ensureProjectExists(w, r, projectID) {
		return
	}
	var input AutoByTasteRunRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_json", Message: "request body must be valid JSON", RequestID: requestID(r)})
		return
	}
	state, err := service.StartProjectWorkflowWithMode(r.Context(), projectID, input.Skill, input.Args, input.Mode)
	if err != nil {
		s.writeAutoByTasteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, state)
}

// Server.handleAutoByTasteRun implements the handle AutoByTaste run operation for the Server receiver.
func (s *Server) handleAutoByTasteRun(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	projectID, ok := projectIDFromAutoByTastePath(r.URL.Path, "/AutoByTaste/run")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	service, ok := s.requireAutoByTaste(w, r)
	if !ok || !s.ensureProjectExists(w, r, projectID) {
		return
	}
	var input AutoByTasteRunRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_json", Message: "request body must be valid JSON", RequestID: requestID(r)})
		return
	}
	state, err := service.RunProjectSkill(r.Context(), projectID, input.Skill, input.Args)
	if err != nil {
		s.writeAutoByTasteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

// Server.handleAutoByTasteMilestone implements the handle AutoByTaste milestone operation for
// the Server receiver.
func (s *Server) handleAutoByTasteMilestone(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	projectID, ok := projectIDFromAutoByTastePath(r.URL.Path, "/AutoByTaste/milestones")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	service, ok := s.requireAutoByTaste(w, r)
	if !ok || !s.ensureProjectExists(w, r, projectID) {
		return
	}
	var input AutoByTasteMilestoneRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_json", Message: "request body must be valid JSON", RequestID: requestID(r)})
		return
	}
	state, err := service.RequestMilestone(r.Context(), projectID, input)
	if err != nil {
		s.writeAutoByTasteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

// Server.handleAutoByTasteApprove implements the handle AutoByTaste approve operation for the
// Server receiver.
func (s *Server) handleAutoByTasteApprove(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	projectID, ok := projectIDFromAutoByTastePath(r.URL.Path, "/AutoByTaste/approve")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	service, ok := s.requireAutoByTaste(w, r)
	if !ok || !s.ensureProjectExists(w, r, projectID) {
		return
	}
	var input struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)
	state, err := service.ApproveUserReview(r.Context(), projectID, input.Note)
	if err != nil {
		s.writeAutoByTasteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

// Server.handleAutoByTasteEvents implements the handle AutoByTaste events operation for the
// Server receiver.
func (s *Server) handleAutoByTasteEvents(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	projectID, ok := projectIDFromAutoByTastePath(r.URL.Path, "/AutoByTaste/events")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	service, ok := s.requireAutoByTaste(w, r)
	if !ok || !s.ensureProjectExists(w, r, projectID) {
		return
	}
	if r.URL.Query().Get("once") == "1" {
		_ = WriteSSE(w, "ready", map[string]any{"project_id": projectID})
		return
	}
	events, cancel := service.SubscribeProject(r.Context(), projectID)
	defer cancel()
	_ = WriteSSE(w, "ready", map[string]any{"project_id": projectID})
	for event := range events {
		if err := WriteSSE(w, event.Type, event); err != nil {
			return
		}
	}
}

// Server.writeAutoByTasteError implements the write AutoByTaste error operation for the Server receiver.
func (s *Server) writeAutoByTasteError(w http.ResponseWriter, r *http.Request, err error) {
	if validation, ok := err.(AutoByTasteValidationError); ok {
		writeError(w, http.StatusConflict, validation.GatewayError(requestID(r)))
		return
	}
	writeError(w, http.StatusInternalServerError, GatewayError{Code: "AutoByTaste_operation_failed", Message: err.Error(), RequestID: requestID(r)})
}

// writeJSON implements the write json operation.
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// writeError implements the write error operation.
func writeError(w http.ResponseWriter, status int, err GatewayError) { writeJSON(w, status, err) }

// requestID implements the request id operation.
func requestID(r *http.Request) string {
	if v := r.Header.Get("X-Request-ID"); v != "" {
		return v
	}
	return "req-" + randomToken(6)
}

// contextWithDevice implements the context with device operation.
func contextWithDevice(ctx context.Context, device PairedDevice) context.Context {
	return context.WithValue(ctx, deviceContextKey{}, device)
}

type deviceContextKey struct{}
