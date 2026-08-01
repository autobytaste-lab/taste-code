// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
)

// Server.handleChatHistory implements the handle chat history operation for the Server receiver.
func (s *Server) handleChatHistory(w http.ResponseWriter, r *http.Request) {
	logger.Default().Info("webui.chat_history_handler_start",
		"method", r.Method,
		"remote_addr", r.RemoteAddr,
		"user_agent", r.UserAgent(),
	)

	if r.Method != http.MethodGet && r.Method != http.MethodDelete && r.Method != http.MethodPost {
		methodNotAllowed(w, "GET, DELETE, POST")
		return
	}
	workspaceRoot, workspaceOK := s.requestChatHistoryWorkspaceRoot(r)
	if !workspaceOK {
		logger.Default().Error("webui.chat_history_workspace_invalid", fmt.Errorf("invalid workspace root"),
			"method", r.Method,
			"remote_addr", r.RemoteAddr,
		)
		if r.Method == http.MethodGet {
			writeJSON(w, http.StatusOK, chatHistoryResponse{History: []chatHistoryDTO{}})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspace root is invalid"})
		return
	}
	if r.Method == http.MethodPost {
		req, action, err := parseChatHistoryPostRequest(r)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		if action == "create" || action == "new" {
			created, err := s.createChatHistoryView(r.Context(), workspaceRoot, req)
			if err != nil {
				logger.Default().Error("webui.chat_history_create_failed", err,
					"workspace_root", workspaceRoot,
				)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			logger.Default().Info("webui.chat_history_create_success",
				"workspace_root", workspaceRoot,
				"chat_id", created.ChatID,
			)
			writeJSON(w, http.StatusCreated, created)
			return
		}
		if action != "clear" && action != "delete" && action != "archive" && action != "archive_all" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "action must be create or archive"})
			return
		}
		logger.Default().Info("webui.chat_history_mutation",
			"action", action,
			"workspace_root", workspaceRoot,
		)
		result, err := s.archiveAllChatHistoryView(workspaceRoot)
		if err != nil {
			logger.Default().Error("webui.chat_history_archive_failed", err,
				"workspace_root", workspaceRoot,
			)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		logger.Default().Info("webui.chat_history_archive_success",
			"workspace_root", workspaceRoot,
			"archived_count", result.Archived,
		)
		writeJSON(w, http.StatusOK, result)
		return
	}
	if r.Method == http.MethodDelete {
		result, err := s.archiveAllChatHistoryView(workspaceRoot)
		if err != nil {
			logger.Default().Error("webui.chat_history_archive_failed", err,
				"workspace_root", workspaceRoot,
			)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		logger.Default().Info("webui.chat_history_archive_success",
			"workspace_root", workspaceRoot,
			"archived_count", result.Archived,
		)
		writeJSON(w, http.StatusOK, result)
		return
	}
	logger.Default().Info("webui.chat_history_list_start",
		"workspace_root", workspaceRoot,
		"limit", normalizeWebUISettings(s.cfg.Settings).ChatHistoryLimit,
	)
	view, err := s.listChatHistoryView(
		r.Context(),
		workspaceRoot,
		normalizeWebUISettings(s.cfg.Settings).ChatHistoryLimit,
	)
	if err != nil {
		logger.Default().Error("webui.chat_history_list_failed", err,
			"workspace_root", workspaceRoot,
		)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	logger.Default().Info("webui.chat_history_list_success",
		"workspace_root", workspaceRoot,
		"history_count", len(view.History),
	)
	writeJSON(w, http.StatusOK, chatHistoryResponse{History: view.History})
}

// Server.handleChatHistoryItem implements the handle chat history item operation for the
// Server receiver.
func (s *Server) handleChatHistoryItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodDelete && r.Method != http.MethodPost {
		methodNotAllowed(w, "GET, DELETE, POST")
		return
	}
	rawID := strings.TrimPrefix(r.URL.Path, "/api/chat-history/")
	if strings.TrimSpace(rawID) == "" || strings.Contains(rawID, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "chat id is required"})
		return
	}
	chatID, err := urlPathUnescape(rawID)
	if err != nil || strings.TrimSpace(chatID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid chat id"})
		return
	}
	workspaceRoot, workspaceOK := s.requestChatHistoryWorkspaceRoot(r)
	if !workspaceOK {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "chat history not found"})
		return
	}
	if r.Method == http.MethodGet {
		full := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("full"))) == "true"
		view, err := s.chatHistoryConversationViewFull(chatID, workspaceRoot, full)
		if err != nil {
			logger.Default().Error("webui.chat_history_detail_failed", err,
				"chat_id", chatID,
				"workspace_root", workspaceRoot,
				"full", full,
			)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !view.Found {
			logger.Default().Debug("webui.chat_history_detail_not_found",
				"chat_id", chatID,
				"workspace_root", workspaceRoot,
				"full", full,
			)
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "chat history not found"})
			return
		}
		messageCount := len(view.Conversation.Messages)
		var minSeq, maxSeq int64
		for _, msg := range view.Conversation.Messages {
			if msg.Seq > 0 {
				if minSeq == 0 || msg.Seq < minSeq {
					minSeq = msg.Seq
				}
				if msg.Seq > maxSeq {
					maxSeq = msg.Seq
				}
			}
		}
		logger.Default().Info("webui.chat_history_detail_success",
			"chat_id", chatID,
			"workspace_root", workspaceRoot,
			"full", full,
			"message_count", messageCount,
			"min_seq", minSeq,
			"max_seq", maxSeq,
			"loaded_through_seq", view.Conversation.LoadedThroughSeq,
		)
		writeJSON(w, http.StatusOK, view.Conversation)
		return
	}
	if r.Method == http.MethodDelete || r.Method == http.MethodPost {
		if r.Method == http.MethodPost {
			action, err := parseChatHistoryMutationAction(r)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
				return
			}
			if action != "delete" && action != "remove" && action != "archive" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "action must be archive"})
				return
			}
		}
		result, ok, err := s.archiveChatHistoryView(r.Context(), chatID, workspaceRoot)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "chat history not found"})
			return
		}
		writeJSON(w, http.StatusOK, result)
		return
	}
}

type chatActiveTurnBoundary struct {
	Running  bool
	StartSeq int64
	LastSeq  int64
}

func (s *Server) activeTurnBoundaryForChat(chatID string, workspaceRoot string) chatActiveTurnBoundary {
	if s == nil {
		return chatActiveTurnBoundary{}
	}
	key := turnContextKey(chatID, workspaceRoot)
	s.turnCancelMu.Lock()
	active, ok := s.activeTurns[key]
	s.turnCancelMu.Unlock()
	if !ok || active.Hub == nil || active.Hub.Closed() {
		return chatActiveTurnBoundary{}
	}
	lastSeq := active.Hub.LastSeq()
	if lastSeq <= 0 {
		lastSeq = 1
	}
	return chatActiveTurnBoundary{
		Running:  true,
		StartSeq: 1,
		LastSeq:  lastSeq,
	}
}

// parseChatHistoryPostRequest implements create/archive parsing for the chat-history collection.
func parseChatHistoryPostRequest(r *http.Request) (chatHistoryCreateRequest, string, error) {
	action := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("action")))
	if r.Body == nil {
		return chatHistoryCreateRequest{}, action, nil
	}
	var req chatHistoryCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		if err == io.EOF {
			return req, action, nil
		}
		return req, "", err
	}
	if action == "" {
		action = strings.ToLower(strings.TrimSpace(req.Action))
	}
	return req, action, nil
}

// parseChatHistoryMutationAction implements the parse chat history mutation action operation.
func parseChatHistoryMutationAction(r *http.Request) (string, error) {
	action := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("action")))
	if action != "" || r.Body == nil {
		return action, nil
	}
	var req chatHistoryMutationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		if err == io.EOF {
			return "", nil
		}
		return "", err
	}
	return strings.ToLower(strings.TrimSpace(req.Action)), nil
}

// Server.handleChatActivityPage returns one older cursor page of retained active-turn activity.
func (s *Server) handleChatActivityPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/chat-state/")
	path = strings.TrimSuffix(path, "/activity")
	if strings.TrimSpace(path) == "" || strings.Contains(path, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "chat id is required"})
		return
	}
	chatID, err := url.PathUnescape(path)
	if err != nil || strings.TrimSpace(chatID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid chat id"})
		return
	}
	cursor := strings.TrimSpace(r.URL.Query().Get("cursor"))
	if cursor == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cursor is required"})
		return
	}
	workspaceRoot, workspaceOK := s.requestChatHistoryWorkspaceRoot(r)
	if !workspaceOK {
		workspaceRoot = firstNonEmpty(s.requestWorkspaceRoot(r), strings.TrimSpace(s.cfg.CWD))
	}
	turn, ok := s.activeChatTurn(chatID, workspaceRoot)
	if !ok || turn.Hub == nil {
		writeJSON(w, http.StatusOK, chatActivityPageResponse{
			ChatID:           canonicalChatHistoryID(chatID),
			Items:            []chatMessageDTO{},
			ActivityPageSize: defaultActiveTurnActivityPageSize,
			Error:            "", // graceful when turn gone or no activity
		})
		return
	}
	projection := turn.Projector.project(turn)
	page, err := activeTurnOlderActivityPageFromActivity(projection.activity, cursor, defaultActiveTurnActivityPageSize)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, chatActivityPageResponse{
			ChatID:           canonicalChatHistoryID(chatID),
			TurnID:           turn.ID,
			Items:            []chatMessageDTO{},
			ActivityPageSize: defaultActiveTurnActivityPageSize,
			Error:            err.Error(),
		})
		return
	}
	page.ChatID = canonicalChatHistoryID(chatID)
	page.TurnID = turn.ID
	writeJSON(w, http.StatusOK, page)
}

// Server.handleSessions implements the handle sessions operation for the Server receiver.
func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	workspaceRoot, workspaceOK := s.requestChatHistoryWorkspaceRoot(r)
	if !workspaceOK {
		writeJSON(w, http.StatusOK, sessionListResponse{Sessions: []sessionDTO{}})
		return
	}
	repo, err := s.chatHistoryRepository(r.Context(), workspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	summaries, err := repo.List(r.Context(), persist.ListSessionsQuery{
		WorkspaceRoot:   workspaceRoot,
		ActiveSessionID: s.activeChatHistorySessionID(workspaceRoot),
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	sessions := make([]sessionDTO, 0, len(summaries))
	for _, summary := range summaries {
		var handle persist.SessionHandle
		if loaded, loadErr := repo.Load(r.Context(), persist.SessionRef{ID: summary.ID}); loadErr == nil {
			handle = loaded.Handle
		}
		sessions = append(sessions, sessionDTOFromSummary(workspaceRoot, summary, handle))
	}
	sort.SliceStable(sessions, func(i, j int) bool {
		if sessions[i].Active != sessions[j].Active {
			return sessions[i].Active
		}
		return sessions[i].Modified > sessions[j].Modified
	})
	writeJSON(w, http.StatusOK, sessionListResponse{Sessions: sessions})
}

// sessionDTOFromSummary implements the session dto from summary operation.
func sessionDTOFromSummary(workspaceRoot string, summary persist.SessionSummary, handle persist.SessionHandle) sessionDTO {
	backend := strings.TrimSpace(handle.Backend)
	uri := strings.TrimSpace(handle.URI)
	dto := sessionDTO{
		ID:       summary.ID,
		Backend:  backend,
		URI:      uri,
		Status:   summary.Status,
		Active:   summary.Active,
		Modified: timestampMSRFC3339(firstNonZeroUint64(summary.ModifiedEpochMillis, summary.UpdatedAtMS)),
	}
	if backend == persist.BackendJSONL {
		path := localSessionURIPath(uri)
		if path == "" {
			return dto
		}
		if rel, err := filepath.Rel(strings.TrimSpace(workspaceRoot), path); err == nil && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
			dto.Path = filepath.ToSlash(rel)
		} else {
			dto.Path = filepath.ToSlash(path)
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			dto.Size = info.Size()
			dto.Modified = info.ModTime().Format(time.RFC3339)
		}
	}
	return dto
}

// localSessionURIPath implements the local session uri path operation.
func localSessionURIPath(uri string) string {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return ""
	}
	if filepath.IsAbs(uri) {
		return filepath.Clean(uri)
	}
	if strings.HasPrefix(uri, "file://") {
		if parsed, err := url.Parse(uri); err == nil {
			return filepath.Clean(parsed.Path)
		}
	}
	return ""
}

// firstNonZeroUint64 implements the first non zero uint 64 operation.
func firstNonZeroUint64(values ...uint64) uint64 {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}
	return 0
}
