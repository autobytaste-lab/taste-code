// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Server.handleDiff implements the handle diff operation for the Server receiver.
func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	workspaceRoot := s.requestWorkspaceRoot(r)
	summary, diff, truncated, err := workspaceGitDiff(r.Context(), workspaceRoot)
	resp := diffResponse{
		Diff:          diff,
		HasChanges:    strings.TrimSpace(diff) != "" || len(summary.Files) > 0,
		Truncated:     truncated,
		BaseRef:       summary.BaseRef,
		HeadRef:       summary.HeadRef,
		DefaultBranch: summary.DefaultBranch,
		Warning:       summary.Warning,
	}
	if err != nil {
		resp.Error = err.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

// Server.handleGitStatus implements the handle git status operation for the Server receiver.
func (s *Server) handleGitStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	status, err := workspaceGitStatus(r.Context(), s.requestWorkspaceRoot(r))
	if err != nil {
		status.Error = err.Error()
	}
	writeJSON(w, http.StatusOK, status)
}

// Server.handleGitCheckout implements the handle git checkout operation for the Server receiver.
func (s *Server) handleGitCheckout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req gitCheckoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	branch := strings.TrimSpace(req.Branch)
	workspaceRoot := s.requestWorkspaceRoot(r)
	if err := validateGitBranchName(r.Context(), workspaceRoot, branch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := checkoutGitBranch(r.Context(), workspaceRoot, branch); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	status, err := workspaceGitStatus(r.Context(), workspaceRoot)
	if err != nil {
		status.Error = err.Error()
	}
	writeJSON(w, http.StatusOK, status)
}

// Server.handleGitAction implements the handle git action operation for the Server receiver.
func (s *Server) handleGitAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req gitActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	workspaceRoot := s.requestWorkspaceRoot(r)
	message, output, err := runWorkspaceGitAction(r.Context(), workspaceRoot, req)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	status, statusErr := workspaceGitStatus(r.Context(), workspaceRoot)
	if statusErr != nil {
		status.Error = statusErr.Error()
	}
	writeJSON(w, http.StatusOK, gitActionResponse{
		Action:  strings.TrimSpace(req.Action),
		Message: message,
		Output:  output,
		Status:  status,
	})
}

// Server.handleGitApplyPatch implements the handle git apply patch operation for the Server receiver.
func (s *Server) handleGitApplyPatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req gitApplyPatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	workspaceRoot := s.requestWorkspaceRoot(r)
	output, err := applyWorkspaceGitPatch(r.Context(), workspaceRoot, req.Patch, req.Reverse)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "output": output})
		return
	}
	status, statusErr := workspaceGitStatus(r.Context(), workspaceRoot)
	if statusErr != nil {
		status.Error = statusErr.Error()
	}
	action := "reapply_turn"
	message := "Latest turn changes reapplied"
	if req.Reverse {
		action = "undo_turn"
		message = "Latest turn changes undone"
	}
	writeJSON(w, http.StatusOK, gitActionResponse{
		Action:  action,
		Message: message,
		Output:  output,
		Status:  status,
	})
}

// Server.handleGitComments implements the handle git comments operation for the Server receiver.
func (s *Server) handleGitComments(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		comments, err := readGitReviewComments(s.requestWorkspaceRoot(r))
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]interface{}{"comments": []gitReviewComment{}, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"comments": comments})
	case http.MethodPost:
		var req gitReviewCommentRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		comment := gitReviewComment{
			ID:        fmt.Sprintf("comment-%d", time.Now().UnixNano()),
			File:      strings.TrimSpace(req.File),
			Line:      max(0, req.Line),
			Body:      strings.TrimSpace(req.Body),
			Author:    strings.TrimSpace(req.Author),
			State:     "open",
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
		}
		if comment.Body == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "comment body is required"})
			return
		}
		comments, err := appendGitReviewComment(s.requestWorkspaceRoot(r), comment)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]interface{}{"comments": comments})
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
	}
}
