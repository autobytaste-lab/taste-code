package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	jsonlsession "github.com/autobytaste-lab/tastecode-go/internal/session/persist/jsonl"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func projectChatHistoryFromFile(path string) (chatHistoryDTO, bool) {
	data, err := os.Open(path)
	if err != nil {
		return chatHistoryDTO{}, false
	}
	defer data.Close()

	decoder := json.NewDecoder(data)
	title := ""
	preview := ""
	createdAt := ""
	updatedAt := ""
	userCount := 0
	assistantCount := 0
	for {
		var row map[string]interface{}
		if err := decoder.Decode(&row); err == io.EOF {
			break
		} else if err != nil {
			break
		}
		rowType := _stringFromAny(row["type"])
		if rowType == "session_meta" || rowType == "" {
			if createdAt == "" {
				createdAt = timestampAnyToRFC3339(row["created_at_ms"])
			}
			if updatedAt == "" {
				updatedAt = timestampAnyToRFC3339(row["updated_at_ms"])
			}
		}
		if rowType != "message" {
			continue
		}
		message, ok := row["message"].(map[string]interface{})
		if !ok {
			continue
		}
		role := _stringFromAny(message["role"])
		text := strings.TrimSpace(messageTextContent(message))
		if role == "" {
			continue
		}
		switch role {
		case "user":
			userCount++
			if text != "" {
				if title == "" {
					title = compactHistoryText(text, 72)
				}
				preview = compactHistoryText(text, 140)
			}
		case "assistant":
			assistantCount++
			if text != "" {
				preview = compactHistoryText(text, 140)
			}
		}
		if userCount+assistantCount >= 400 {
			break
		}
	}
	if title == "" {
		return chatHistoryDTO{}, false
	}
	chatID := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return chatHistoryDTO{
		ChatID:         chatID,
		Title:          title,
		Preview:        preview,
		CreatedAt:      createdAt,
		Updated:        updatedAt,
		TurnCount:      userCount,
		UserCount:      userCount,
		AssistantCount: assistantCount,
		MessageCount:   userCount + assistantCount,
	}, true
}

func (s *Server) loadChatHistoryConversation(chatID string, workspaceRoot string) (chatConversationResponse, bool, error) {
	logicalID := canonicalChatHistoryID(chatID)
	if logicalID == "" {
		return chatConversationResponse{}, false, nil
	}
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	repo, err := s.chatHistoryRepository(context.Background(), workspaceRoot)
	if err != nil {
		return chatConversationResponse{}, false, err
	}
	sessions, err := repo.List(context.Background(), persist.ListSessionsQuery{WorkspaceRoot: workspaceRoot})
	if err != nil {
		return chatConversationResponse{}, false, err
	}
	var summary *persist.SessionSummary
	for i := range sessions {
		if sessions[i].ID == logicalID {
			summary = &sessions[i]
			break
		}
	}
	if summary == nil {
		return chatConversationResponse{}, false, nil
	}
	loaded, err := repo.Load(context.Background(), persist.SessionRef{ID: summary.ID})
	if err != nil {
		return chatConversationResponse{}, false, err
	}
	loadedThrough := ""
	if summary.ModifiedEpochMillis > 0 {
		loadedThrough = time.UnixMilli(int64(summary.ModifiedEpochMillis)).UTC().Format(time.RFC3339Nano)
	} else if info, statErr := os.Stat(loaded.Handle.URI); statErr == nil {
		loadedThrough = info.ModTime().UTC().Format(time.RFC3339Nano)
	}
	title := chatHistoryTitleFromSession(loaded.Session, summary.ID, "")
	if title == "" {
		title = "Chat history"
	}
	return chatConversationResponse{
		ChatID:        summary.ID,
		Title:         title,
		Messages:      chatMessagesFromSession(loaded.Session),
		ModelRoute:    chatModelRouteFromSession(loaded.Session),
		LoadedThrough: loadedThrough,
	}, true, nil
}

func chatModelRouteFromSession(sess *sessionpkg.Session) ChatModelRoute {
	if sess == nil {
		return ChatModelRoute{}
	}
	model := strings.TrimSpace(sess.Model)
	if model == "" {
		return ChatModelRoute{}
	}
	return ChatModelRoute{Model: model}
}

func canonicalChatHistoryID(chatID string) string {
	id := strings.TrimSpace(chatID)
	for _, ext := range []string{".jsonl", ".json"} {
		if strings.HasSuffix(id, ext) {
			id = strings.TrimSuffix(id, ext)
			break
		}
	}
	const marker = ".rot-"
	idx := strings.LastIndex(id, marker)
	if idx > 0 && idx+len(marker) < len(id) {
		suffix := id[idx+len(marker):]
		allDigits := true
		for _, r := range suffix {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			id = id[:idx]
		}
	}
	return strings.TrimSpace(id)
}

func chatHistoryTitleFromSession(sess *sessionpkg.Session, sessionID string, fallback string) string {
	if sess == nil {
		return strings.TrimSpace(fallback)
	}
	if title := chatHistorySummaryTitle(sess.Title, sessionID); title != "" {
		return title
	}
	firstMessage := ""
	for _, message := range sess.Messages {
		text := strings.TrimSpace(message.TextContent())
		if text == "" {
			continue
		}
		if firstMessage == "" {
			firstMessage = text
		}
		if message.Role == types.MessageRoleUser {
			return compactHistoryText(text, 72)
		}
	}
	if firstMessage != "" {
		return compactHistoryText(firstMessage, 72)
	}
	return strings.TrimSpace(fallback)
}

func (s *Server) chatHistoryRepository(ctx context.Context, workspaceRoot string) (persist.Repository, error) {
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	if s.cfg.SessionRepository != nil {
		return s.cfg.SessionRepository(ctx, workspaceRoot)
	}
	return jsonlsession.FromCwd(workspaceRoot)
}

func (s *Server) chatHistorySummaries(ctx context.Context, workspaceRoot string) ([]chatHistoryDTO, error) {
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	repo, err := s.chatHistoryRepository(ctx, workspaceRoot)
	if err != nil {
		return nil, err
	}
	summaries, err := repo.List(ctx, persist.ListSessionsQuery{
		WorkspaceRoot:   workspaceRoot,
		ActiveSessionID: s.activeChatHistorySessionID(workspaceRoot),
	})
	if err != nil {
		return nil, err
	}
	history := make([]chatHistoryDTO, 0, len(summaries))
	for _, summary := range summaries {
		loaded, loadErr := repo.Load(ctx, persist.SessionRef{ID: summary.ID})
		if loadErr != nil {
			continue
		}
		item, ok := chatHistoryDTOFromSession(summary, loaded.Session)
		if !ok {
			continue
		}
		history = append(history, item)
	}
	sort.SliceStable(history, func(i, j int) bool {
		left := strings.TrimSpace(history[i].CreatedAt)
		right := strings.TrimSpace(history[j].CreatedAt)
		if left != right {
			return left > right
		}
		return history[i].ChatID > history[j].ChatID
	})
	return history, nil
}

func (s *Server) activeChatHistorySessionID(workspaceRoot string) string {
	if filepath.Clean(workspaceRoot) != filepath.Clean(strings.TrimSpace(s.cfg.CWD)) {
		return ""
	}
	if id := strings.TrimSpace(s.cfg.SessionID); id != "" {
		return id
	}
	return sessionIDFromPath(strings.TrimSpace(s.cfg.AutosavePath))
}

func chatHistoryDTOFromSession(summary persist.SessionSummary, sess *sessionpkg.Session) (chatHistoryDTO, bool) {
	title := chatHistorySummaryTitle(summary.Title, summary.ID)
	preview := strings.TrimSpace(summary.Preview)
	createdAt := ""
	updatedAt := ""
	userCount := 0
	assistantCount := 0
	firstMessage := ""
	if sess != nil {
		if title == "" {
			title = chatHistorySummaryTitle(sess.Title, summary.ID)
		}
		createdAt = timestampMSRFC3339(sess.CreatedAtMS)
		updatedAt = timestampMSRFC3339(sess.UpdatedAtMS)
		for _, message := range sess.Messages {
			text := strings.TrimSpace(message.TextContent())
			if text != "" && firstMessage == "" {
				firstMessage = text
			}
			switch message.Role {
			case types.MessageRoleUser:
				userCount++
				if text != "" {
					if title == "" {
						title = compactHistoryText(text, 72)
					}
					preview = compactHistoryText(text, 140)
				}
			case types.MessageRoleAssistant:
				assistantCount++
				if text != "" {
					preview = compactHistoryText(text, 140)
				}
			}
		}
	}
	if title == "" && firstMessage != "" {
		title = compactHistoryText(firstMessage, 72)
	}
	if title == "" && preview != "" {
		title = compactHistoryText(preview, 72)
	}
	if updatedAt == "" && summary.UpdatedAtMS > 0 {
		updatedAt = timestampMSRFC3339(summary.UpdatedAtMS)
	}
	if updatedAt == "" && summary.ModifiedEpochMillis > 0 {
		updatedAt = time.UnixMilli(int64(summary.ModifiedEpochMillis)).Format(time.RFC3339)
	}
	if createdAt == "" {
		createdAt = updatedAt
	}
	if title == "" {
		return chatHistoryDTO{}, false
	}
	status := strings.TrimSpace(summary.Status)
	if status == "" {
		status = "saved"
	}
	return chatHistoryDTO{
		ChatID:         summary.ID,
		Title:          title,
		Preview:        preview,
		CreatedAt:      createdAt,
		Updated:        updatedAt,
		TurnCount:      userCount,
		UserCount:      userCount,
		AssistantCount: assistantCount,
		MessageCount:   userCount + assistantCount,
		Active:         summary.Active,
		Running:        summary.Active,
		Status:         status,
	}, true
}

func chatHistorySummaryTitle(title string, sessionID string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return ""
	}
	if strings.TrimSpace(sessionID) != "" && title == strings.TrimSpace(sessionID) {
		return ""
	}
	return title
}

func timestampMSRFC3339(ms uint64) string {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(int64(ms)).Format(time.RFC3339)
}

func (s *Server) resolveChatHistoryHandle(ctx context.Context, chatID string, workspaceRoot string) (persist.SessionHandle, bool, error) {
	logicalID := canonicalChatHistoryID(chatID)
	if logicalID == "" {
		return persist.SessionHandle{}, false, nil
	}
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	repo, err := s.chatHistoryRepository(ctx, workspaceRoot)
	if err != nil {
		return persist.SessionHandle{}, false, err
	}
	summaries, err := repo.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: workspaceRoot})
	if err != nil {
		return persist.SessionHandle{}, false, err
	}
	for _, summary := range summaries {
		if summary.ID == logicalID {
			loaded, err := repo.Load(ctx, persist.SessionRef{ID: summary.ID})
			if err != nil {
				return persist.SessionHandle{}, false, err
			}
			return loaded.Handle, true, nil
		}
	}
	return persist.SessionHandle{}, false, nil
}

func (s *Server) archiveProjectChatHistory(workspaceRoot string) (int, error) {
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	repo, err := s.chatHistoryRepository(context.Background(), workspaceRoot)
	if err != nil {
		return 0, err
	}
	summaries, err := repo.List(context.Background(), persist.ListSessionsQuery{WorkspaceRoot: workspaceRoot})
	if err != nil {
		return 0, err
	}
	archived := 0
	for _, summary := range summaries {
		handle := persist.SessionHandle{ID: summary.ID, WorkspaceRoot: workspaceRoot, Backend: strings.TrimSpace(s.cfg.SessionBackend)}
		if archiveErr := repo.Archive(context.Background(), handle); archiveErr != nil {
			return archived, archiveErr
		}
		archived++
	}
	return archived, nil
}

func (s *Server) archiveChatHistoryPath(workspaceRoot string, path string) (string, error) {
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	root := filepath.Join(workspaceRoot, ".tastecode", "sessions")
	rel, err := filepath.Rel(root, path)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		rel = filepath.Base(path)
	}
	target := filepath.Join(workspaceRoot, ".tastecode", "archive", "sessions", rel)
	return archiveFile(path, target)
}

func archiveFile(source string, target string) (string, error) {
	target = uniqueArchivePath(target)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(source, target); err == nil {
		return target, nil
	}
	if err := copyFile(source, target); err != nil {
		return "", err
	}
	if err := os.Remove(source); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return target, nil
}

func uniqueArchivePath(path string) string {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return path
	}
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	suffix := strconv.FormatInt(time.Now().UnixNano(), 10)
	for i := 0; ; i++ {
		candidate := fmt.Sprintf("%s-%s%s", stem, suffix, ext)
		if i > 0 {
			candidate = fmt.Sprintf("%s-%s-%d%s", stem, suffix, i, ext)
		}
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}

func copyFile(source string, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(target)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(target)
		return closeErr
	}
	return nil
}

func sessionIDFromPath(path string) string {
	base := filepath.Base(strings.TrimSpace(path))
	ext := filepath.Ext(base)
	if ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	return strings.TrimSpace(base)
}

func chatMessagesFromSession(sess *sessionpkg.Session) []chatMessageDTO {
	if sess == nil {
		return []chatMessageDTO{}
	}
	messages := make([]chatMessageDTO, 0, len(sess.Messages))
	for _, message := range sess.Messages {
		role := string(message.Role)
		if role != "user" && role != "assistant" {
			continue
		}
		text := strings.TrimSpace(message.TextContent())
		if text == "" {
			continue
		}
		messages = append(messages, chatMessageDTO{
			Role: role,
			Text: text,
		})
	}
	return messages
}

func timestampAnyToRFC3339(value interface{}) string {
	millis := uint64(0)
	switch typed := value.(type) {
	case uint64:
		millis = typed
	case uint32:
		millis = uint64(typed)
	case int64:
		if typed > 0 {
			millis = uint64(typed)
		}
	case int:
		if typed > 0 {
			millis = uint64(typed)
		}
	case float64:
		if typed > 0 {
			millis = uint64(typed)
		}
	case json.Number:
		if parsed, err := typed.Int64(); err == nil && parsed > 0 {
			millis = uint64(parsed)
		}
	case string:
		if parsed, err := strconv.ParseUint(strings.TrimSpace(typed), 10, 64); err == nil {
			millis = parsed
		}
	}
	if millis == 0 {
		return ""
	}
	return time.UnixMilli(int64(millis)).UTC().Format(time.RFC3339Nano)
}

func messageTextContent(message map[string]interface{}) string {
	blocks, ok := message["blocks"].([]interface{})
	if !ok {
		return ""
	}
	var out strings.Builder
	for _, raw := range blocks {
		block, ok := raw.(map[string]interface{})
		if !ok || _stringFromAny(block["type"]) != "text" {
			continue
		}
		text := _stringFromAny(block["text"])
		if strings.TrimSpace(text) == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		out.WriteString(text)
	}
	return out.String()
}

func compactHistoryText(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if limit <= 0 || len(text) <= limit {
		return text
	}
	if limit <= 3 {
		return text[:limit]
	}
	return strings.TrimSpace(text[:limit-3]) + "..."
}

func _stringFromAny(value interface{}) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

func urlPathUnescape(value string) (string, error) {
	return url.PathUnescape(value)
}
