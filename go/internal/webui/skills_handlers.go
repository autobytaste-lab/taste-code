// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	skillspkg "github.com/autobytaste-lab/tastecode-go/internal/skills"
)

type skillsResponse struct {
	Skills []skillspkg.CatalogEntry `json:"skills"`
}

type skillResponse struct {
	Skill skillspkg.CatalogEntry `json:"skill"`
}

type skillDetailResponse struct {
	Skill skillspkg.CatalogDetail `json:"skill"`
}

type skillsDoctorResponse struct {
	Doctor skillspkg.DoctorResult `json:"doctor"`
}

type skillsMarketplaceCatalogResponse struct {
	Catalog skillspkg.MarketplaceCatalog `json:"catalog"`
}

type skillsMarketplaceInstallResponse struct {
	Result skillspkg.MarketplaceInstallResult `json:"result"`
}

// Server.handleSkills implements the handle skills operation for the Server receiver.
func (s *Server) handleSkills(w http.ResponseWriter, r *http.Request) {
	svc := skillspkg.NewService(s.requestWorkspaceRoot(r))
	switch r.Method {
	case http.MethodGet:
		entries, err := svc.List()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, skillsResponse{Skills: entries})
	case http.MethodPost:
		var req skillspkg.CreateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		entry, err := svc.Create(req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, skillResponse{Skill: entry})
	default:
		w.Header().Set("Allow", "GET, POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// Server.handleSkillsDoctor implements the handle skills doctor operation for the Server receiver.
func (s *Server) handleSkillsDoctor(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	doctor := skillspkg.NewManager(s.requestWorkspaceRoot(r)).Doctor()
	writeJSON(w, http.StatusOK, skillsDoctorResponse{Doctor: doctor})
}

// Server.handleSkillsMarketplaceCatalog implements the handle skills marketplace catalog
// operation for the Server receiver.
func (s *Server) handleSkillsMarketplaceCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req skillspkg.MarketplaceCatalogRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	catalog, err := skillspkg.NewMarketplaceService(s.requestWorkspaceRoot(r)).Catalog(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, skillsMarketplaceCatalogResponse{Catalog: catalog})
}

// Server.handleSkillsMarketplaceInstall implements the handle skills marketplace install
// operation for the Server receiver.
func (s *Server) handleSkillsMarketplaceInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req skillspkg.MarketplaceInstallRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	result, err := skillspkg.NewMarketplaceService(s.requestWorkspaceRoot(r)).Install(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, skillsMarketplaceInstallResponse{Result: result})
}

// Server.handleSkillAction implements the handle skill action operation for the Server receiver.
func (s *Server) handleSkillAction(w http.ResponseWriter, r *http.Request) {
	svc := skillspkg.NewService(s.requestWorkspaceRoot(r))
	path := strings.TrimPrefix(r.URL.Path, "/api/skills/")
	path = strings.Trim(path, "/")
	if path == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "missing skill id"})
		return
	}

	copyAction := strings.HasSuffix(path, "/copy")
	id := path
	if copyAction {
		id = strings.TrimSuffix(path, "/copy")
		id = strings.TrimSuffix(id, "/")
	}
	id, err := urlPathUnescape(id)
	if err != nil || strings.TrimSpace(id) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "skill id is required"})
		return
	}

	if copyAction {
		s.handleSkillCopy(w, r, svc, id)
		return
	}

	switch r.Method {
	case http.MethodGet:
		detail, err := svc.Get(id)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, skillDetailResponse{Skill: detail})
	case http.MethodPut, http.MethodPatch:
		var req skillspkg.UpdateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		detail, err := svc.Update(id, req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, skillDetailResponse{Skill: detail})
	case http.MethodDelete:
		if err := svc.Delete(id); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, PUT, PATCH, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// Server.handleSkillCopy implements the handle skill copy operation for the Server receiver.
func (s *Server) handleSkillCopy(w http.ResponseWriter, r *http.Request, svc skillspkg.Service, id string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req skillspkg.CopyRequest
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
	}
	entry, err := svc.Copy(id, req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, skillResponse{Skill: entry})
}
