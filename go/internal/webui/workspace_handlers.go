// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// Server.handleWorkspaces implements the handle workspaces operation for the Server receiver.
func (s *Server) handleWorkspaces(w http.ResponseWriter, r *http.Request) {
	registry := newWorkspaceRegistry(s.userSettingsDir())
	switch r.Method {
	case http.MethodGet:
		workspaces, err := registry.List()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, workspacesResponse{Workspaces: workspaces})
	case http.MethodPost:
		var req workspaceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		entry, workspaces, err := registry.Upsert(req.Name, req.Path)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, workspacesResponse{Workspace: entry, Workspaces: workspaces})
	case http.MethodDelete:
		var req workspaceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		entry, workspaces, removed, err := registry.Remove(req.Path)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if !removed {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "workspace not found"})
			return
		}
		writeJSON(w, http.StatusOK, workspacesResponse{Workspace: entry, Workspaces: workspaces})
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost+", "+http.MethodDelete)
	}
}
