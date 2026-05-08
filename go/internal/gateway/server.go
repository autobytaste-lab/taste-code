package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

type ServerConfig struct {
	Repository  Repository
	Auth        *AuthService
	Audit       *AuditService
	Projects    *ProjectService
	Workers     *WorkerManager
	Sandbox     SandboxAdapter
	BindAddress string
	Version     string
}

type Server struct {
	cfg ServerConfig
}

func NewServer(cfg ServerConfig) *Server { return &Server{cfg: cfg} }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/gateway/health":
		s.handleHealth(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/gateway/projects":
		s.withAuth(w, r, s.handleCreateProject)
	case r.Method == http.MethodGet && r.URL.Path == "/api/gateway/audit":
		s.withAuth(w, r, s.handleAudit)
	default:
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	status := map[string]any{"status": "ok", "version": s.cfg.Version, "bind_address": s.cfg.BindAddress}
	if s.cfg.Sandbox != nil {
		status["sandbox"] = s.cfg.Sandbox.Status()
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) withAuth(w http.ResponseWriter, r *http.Request, next func(http.ResponseWriter, *http.Request, PairedDevice)) {
	credential := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	device, ok, err := s.cfg.Auth.ValidateCredential(r.Context(), credential)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "auth_failed", Message: "credential validation failed", RequestID: requestID(r)})
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, GatewayError{Code: "unauthenticated", Message: "pair a device before using this endpoint", RequestID: requestID(r), Details: map[string]any{"auth": "required"}})
		return
	}
	next(w, r, device)
}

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

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	events, err := s.cfg.Audit.ListRecent(r.Context(), 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "audit_list_failed", Message: "audit events could not be loaded", RequestID: requestID(r)})
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err GatewayError) { writeJSON(w, status, err) }

func requestID(r *http.Request) string {
	if v := r.Header.Get("X-Request-ID"); v != "" {
		return v
	}
	return "req-" + randomToken(6)
}

func contextWithDevice(ctx context.Context, device PairedDevice) context.Context {
	return context.WithValue(ctx, deviceContextKey{}, device)
}

type deviceContextKey struct{}
