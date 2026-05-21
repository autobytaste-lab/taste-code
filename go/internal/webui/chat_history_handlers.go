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

	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
)

// Server.handleChatHistory implements the handle chat history operation for the Server receiver.
func (s *Server) handleChatHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodDelete && r.Method != http.MethodPost {
		methodNotAllowed(w, "GET, DELETE, POST")
		return
	}
	workspaceRoot, workspaceOK := s.requestChatHistoryWorkspaceRoot(r)
	if !workspaceOK {
		if r.Method == http.MethodGet {
			writeJSON(w, http.StatusOK, chatHistoryResponse{History: []chatHistoryDTO{}})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspace root is invalid"})
		return
	}
	if r.Method == http.MethodDelete || r.Method == http.MethodPost {
		if r.Method == http.MethodPost {
			action, err := parseChatHistoryMutationAction(r)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
				return
			}
			if action != "clear" && action != "delete" && action != "archive" && action != "archive_all" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "action must be archive"})
				return
			}
		}
		archived, err := s.archiveProjectChatHistory(workspaceRoot)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		s.invalidateChatSummaryCache(workspaceRoot, "")
		writeJSON(w, http.StatusOK, chatHistoryMutationResponse{Archived: archived, Removed: archived})
		return
	}
	history, err := s.chatHistorySummaries(r.Context(), workspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if limit := normalizeWebUISettings(s.cfg.Settings).ChatHistoryLimit; limit > 0 && len(history) > limit {
		history = history[:limit]
	}
	writeJSON(w, http.StatusOK, chatHistoryResponse{History: history})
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
		conversation, ok, err := s.loadChatHistoryConversation(chatID, workspaceRoot)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "chat history not found"})
			return
		}
		writeJSON(w, http.StatusOK, conversation)
		return
	}
	handle, ok, err := s.resolveChatHistoryHandle(r.Context(), chatID, workspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "chat history not found"})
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
		repo, err := s.chatHistoryRepository(r.Context(), workspaceRoot)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if err := repo.Archive(r.Context(), handle); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		s.invalidateChatSummaryCache(workspaceRoot, handle.ID)
		writeJSON(w, http.StatusOK, chatHistoryMutationResponse{Archived: 1, Removed: 1})
		return
	}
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
