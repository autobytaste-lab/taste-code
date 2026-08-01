// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	jsonlsession "github.com/autobytaste-lab/tastecode-go/internal/session/persist/jsonl"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// projectChatHistoryFromFile implements the project chat history from file operation.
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
			if value := timestampAnyToRFC3339(row["updated_at_ms"]); value != "" {
				updatedAt = value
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
		if role == "" || text == "" {
			continue
		}
		if role == "user" && persist.IsCompactionContinuationText(text) {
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

// Server.loadChatHistoryConversation implements the load chat history conversation operation
// for the Server receiver.
func (s *Server) loadChatHistoryConversation(chatID string, workspaceRoot string) (chatConversationResponse, bool, error) {
	return s.loadChatHistoryConversationFull(chatID, workspaceRoot, false)
}

func (s *Server) loadChatHistoryConversationFull(chatID string, workspaceRoot string, full bool) (chatConversationResponse, bool, error) {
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
	if selected, ok := selectChatHistoryConversationSummary(sessions, logicalID, s.activeChatHistorySessionID(workspaceRoot)); ok {
		summary = &selected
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
	messages := chatMessagesFromSessionWithBounds(loaded.Session, summary.CreatedAtMS, firstNonZeroUint64(summary.ModifiedEpochMillis, summary.UpdatedAtMS))
	var windowed []chatMessageDTO
	from, to, hasMoreBefore := 0, len(messages), false
	if full {
		windowed = append([]chatMessageDTO(nil), messages...)
	} else {
		windowed, from, to, hasMoreBefore = chatConversationDisplayWindow(messages, defaultChatConversationDisplayWindowMessages)
	}
	return chatConversationResponse{
		ChatID:            canonicalChatHistoryID(summary.ID),
		SessionGroupID:    canonicalChatHistoryID(summary.ID),
		Title:             title,
		Messages:          windowed,
		ModelRoute:        chatModelRouteFromSession(loaded.Session),
		LoadedThrough:     loadedThrough,
		DisplayWindowFrom: from,
		DisplayWindowTo:   to,
		TotalMessages:     len(messages),
		HasMoreBefore:     hasMoreBefore,
	}, true, nil
}

const defaultChatConversationDisplayWindowMessages = 120

func chatConversationDisplayWindow(messages []chatMessageDTO, limit int) ([]chatMessageDTO, int, int, bool) {
	total := len(messages)
	if total == 0 {
		return []chatMessageDTO{}, 0, 0, false
	}
	if limit <= 0 || total <= limit {
		out := append([]chatMessageDTO(nil), messages...)
		return out, 0, total, false
	}
	tailStart := total - limit
	for _, message := range messages[tailStart:] {
		if strings.EqualFold(strings.TrimSpace(message.Role), "user") {
			out := append([]chatMessageDTO(nil), messages[tailStart:]...)
			return out, tailStart, total, true
		}
	}
	// Keep the prompt that led to the visible tail. A long assistant/tool-heavy
	// turn can push the preceding user row just outside the default detail
	// window, making a reopened chat history conversation appear to start with
	// assistant work and "lose" the user's request. Include the nearest earlier
	// user message plus the normal tail; callers still see HasMoreBefore when
	// older messages exist before that prompt.
	for i := tailStart - 1; i >= 0; i-- {
		if strings.EqualFold(strings.TrimSpace(messages[i].Role), "user") {
			out := make([]chatMessageDTO, 0, limit+1)
			out = append(out, messages[i])
			out = append(out, messages[tailStart:]...)
			return out, i, total, i > 0
		}
	}
	out := append([]chatMessageDTO(nil), messages[tailStart:]...)
	return out, tailStart, total, true
}

// chatModelRouteFromSession implements the chat model route from session operation.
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

// canonicalChatHistoryID implements the canonical chat history id operation.
func canonicalChatHistoryID(chatID string) string {
	id := strings.TrimSpace(chatID)
	for _, ext := range []string{".jsonl", ".json"} {
		if strings.HasSuffix(id, ext) {
			id = strings.TrimSuffix(id, ext)
			break
		}
	}
	for _, marker := range []string{".rot-", ".r"} {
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
				break
			}
		}
	}
	return strings.TrimSpace(id)
}

// Server.createChatHistoryView creates an empty persisted chat session and returns
// the backend-authoritative history projection. The caller must use the returned
// ChatID for subsequent turns; clients should not mint their own chat ids.
func (s *Server) createChatHistoryView(ctx context.Context, workspaceRoot string, req chatHistoryCreateRequest) (chatHistoryDTO, error) {
	workspaceRoot = firstNonEmpty(strings.TrimSpace(req.WorkspaceRoot), workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	repo, err := s.chatHistoryRepository(ctx, workspaceRoot)
	if err != nil {
		return chatHistoryDTO{}, err
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "New chat"
	}
	loaded, err := repo.Create(ctx, persist.CreateSessionRequest{
		WorkspaceRoot: workspaceRoot,
		Title:         title,
		Model:         strings.TrimSpace(req.ModelRoute.Model),
	})
	if err != nil {
		return chatHistoryDTO{}, err
	}
	chatID := canonicalChatHistoryID(loaded.Handle.ID)
	if chatID == "" && loaded.Session != nil {
		chatID = canonicalChatHistoryID(loaded.Session.SessionID)
	}
	if chatID == "" {
		return chatHistoryDTO{}, fmt.Errorf("created chat session has no id")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if loaded.Session != nil {
		if created := timestampMSRFC3339(loaded.Session.CreatedAtMS); created != "" {
			now = created
		}
	}
	return chatHistoryDTO{
		ChatID:         chatID,
		SessionGroupID: chatID,
		Title:          title,
		Preview:        "No messages yet",
		CreatedAt:      now,
		Updated:        now,
		TurnCount:      0,
		UserCount:      0,
		AssistantCount: 0,
		MessageCount:   0,
		Active:         true,
		Running:        false,
		Status:         "ready",
		ModelRoute:     req.ModelRoute,
	}, nil
}

// chatHistoryTitleFromSession implements the chat history title from session operation.
func chatHistoryTitleFromSession(sess *sessionpkg.Session, sessionID string, fallback string) string {
	if title := firstUserPromptTitleFromSession(sess); title != "" {
		return title
	}
	if sess != nil {
		if title := chatHistorySummaryTitle(sess.Title, sessionID); title != "" {
			return title
		}
	}
	return strings.TrimSpace(fallback)
}

func firstUserPromptTitleFromSession(sess *sessionpkg.Session) string {
	if sess == nil {
		return ""
	}
	for _, message := range sess.Messages {
		if message.Role != types.MessageRoleUser {
			continue
		}
		if !persist.IsUserVisibleSummaryMessage(message) {
			continue
		}
		text := strings.TrimSpace(message.TextContent())
		if text == "" {
			continue
		}
		return compactHistoryText(text, 72)
	}
	return ""
}

// Server.chatHistoryRepository implements the chat history repository operation for the Server
// receiver.
func (s *Server) chatHistoryRepository(ctx context.Context, workspaceRoot string) (persist.Repository, error) {
	logger.Default().Info("webui.chat_history_repository_init",
		"workspace_root", workspaceRoot,
		"has_custom_repo", s.cfg.SessionRepository != nil,
	)
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	if s.cfg.SessionRepository != nil {
		repo, err := s.cfg.SessionRepository(ctx, workspaceRoot)
		if err != nil {
			logger.Default().Error("webui.chat_history_custom_repo_error", err,
				"workspace_root", workspaceRoot,
			)
			return nil, err
		}
		logger.Default().Info("webui.chat_history_custom_repo_loaded",
			"workspace_root", workspaceRoot,
		)
		return repo, nil
	}
	logger.Default().Info("webui.chat_history_default_repo_loading",
		"workspace_root", workspaceRoot,
	)
	repo, err := jsonlsession.FromCwd(workspaceRoot)
	if err != nil {
		logger.Default().Error("webui.chat_history_default_repo_error", err,
			"workspace_root", workspaceRoot,
		)
		return nil, err
	}
	logger.Default().Info("webui.chat_history_default_repo_loaded",
		"workspace_root", workspaceRoot,
	)
	return repo, nil
}

// Server.chatHistorySummaries implements the chat history summaries operation for the Server receiver.
func (s *Server) chatHistorySummaries(ctx context.Context, workspaceRoot string) ([]chatHistoryDTO, error) {
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	repo, err := s.chatHistoryRepository(ctx, workspaceRoot)
	if err != nil {
		return nil, err
	}
	activeSessionID := canonicalChatHistoryID(s.activeChatHistorySessionID(workspaceRoot))
	summaries, err := repo.List(ctx, persist.ListSessionsQuery{
		WorkspaceRoot:   workspaceRoot,
		ActiveSessionID: activeSessionID,
	})
	if err != nil {
		return nil, err
	}
	summaries = coalesceChatHistorySummaries(summaries, activeSessionID)
	history := make([]chatHistoryDTO, 0, len(summaries))
	for _, summary := range summaries {
		if item, ok := s.cachedChatHistoryDTO(workspaceRoot, summary); ok {
			history = append(history, s.chatHistoryDTOWithTurnState(workspaceRoot, item))
			continue
		}
		item, ok := chatHistoryDTOFromSummary(summary)
		if !ok || strings.TrimSpace(item.Preview) == "" || summary.MessageCount > 0 {
			loaded, loadErr := repo.Load(ctx, persist.SessionRef{ID: summary.ID})
			if loadErr != nil {
				if ok {
					s.storeCachedChatHistoryDTO(workspaceRoot, summary, item)
					history = append(history, s.chatHistoryDTOWithTurnState(workspaceRoot, item))
				}
				continue
			}
			loadedItem, loadedOK := chatHistoryDTOFromSession(summary, loaded.Session)
			if !loadedOK {
				if !ok {
					continue
				}
			} else {
				item = loadedItem
				ok = true
			}
		}
		s.storeCachedChatHistoryDTO(workspaceRoot, summary, item)
		history = append(history, s.chatHistoryDTOWithTurnState(workspaceRoot, item))
	}
	s.retainChatSummaryCache(workspaceRoot, summaries)
	sort.SliceStable(history, func(i, j int) bool {
		leftUpdated := history[i].updatedTime()
		rightUpdated := history[j].updatedTime()
		if !leftUpdated.Equal(rightUpdated) {
			return leftUpdated.After(rightUpdated)
		}
		leftCreated := history[i].createdTime()
		rightCreated := history[j].createdTime()
		if !leftCreated.Equal(rightCreated) {
			return leftCreated.After(rightCreated)
		}
		return history[i].ChatID > history[j].ChatID
	})
	return history, nil
}

// chatHistoryDTOWithTurnState overlays the backend-owned live turn state onto
// a persisted history summary. SessionSummary.Active means the session is the
// selected/current session; it does not mean that the session is executing.
func (s *Server) chatHistoryDTOWithTurnState(workspaceRoot string, item chatHistoryDTO) chatHistoryDTO {
	item.Running = false
	turn, ok := s.activeChatTurn(item.ChatID, workspaceRoot)
	if ok && turn.Hub != nil {
		state := chatDisplayTurnStateFromEvents(turn, turn.Hub.Snapshot())
		item.Running = !state.Closed
		if status := strings.TrimSpace(state.Status); status != "" {
			item.Status = status
		}
		return item
	}
	if chatHistoryStatusIsLive(item.Status) {
		item.Status = "ready"
	}
	return item
}

func chatHistoryStatusIsLive(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "active", "running", "in_progress", "in-progress", "streaming", "pending", "queued", "reasoning", "using tools", "waiting":
		return true
	default:
		return false
	}
}

// coalesceChatHistorySummaries enforces the /api/chat-history invariant that one logical
// session family appears at most once, even if a repository returns canonical and rotated
// summaries separately.
func coalesceChatHistorySummaries(summaries []persist.SessionSummary, activeSessionID string) []persist.SessionSummary {
	activeSessionID = canonicalChatHistoryID(activeSessionID)
	type familySummary struct {
		summary persist.SessionSummary
	}
	byID := make(map[string]*familySummary, len(summaries))
	for _, summary := range summaries {
		rawID := strings.TrimSpace(summary.ID)
		logicalID := canonicalChatHistoryID(rawID)
		if logicalID == "" {
			continue
		}
		summary.ID = logicalID
		summary.Active = summary.Active || (activeSessionID != "" && logicalID == activeSessionID)
		if summary.Active {
			summary.Status = "active"
		}
		family := byID[logicalID]
		if family == nil {
			family = &familySummary{summary: summary}
			byID[logicalID] = family
		} else {
			family.summary = mergeChatHistoryFamilySummary(family.summary, summary)
		}
	}
	out := make([]persist.SessionSummary, 0, len(byID))
	for _, family := range byID {
		family.summary.ID = canonicalChatHistoryID(family.summary.ID)
		out = append(out, family.summary)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return chatHistorySummarySortLess(out[i], out[j])
	})
	return out
}

func selectChatHistoryConversationSummary(summaries []persist.SessionSummary, chatID string, activeSessionID string) (persist.SessionSummary, bool) {
	logicalID := canonicalChatHistoryID(chatID)
	if logicalID == "" {
		return persist.SessionSummary{}, false
	}
	activeSessionID = canonicalChatHistoryID(activeSessionID)
	var selected persist.SessionSummary
	found := false
	for _, summary := range summaries {
		if canonicalChatHistoryID(summary.ID) != logicalID {
			continue
		}
		summary.Active = summary.Active || (activeSessionID != "" && logicalID == activeSessionID)
		if !found || chatHistorySummaryIsBetterForConversationLoad(summary, selected) {
			selected = summary
			found = true
		}
	}
	return selected, found
}

func chatHistorySummaryIsBetterForConversationLoad(candidate persist.SessionSummary, existing persist.SessionSummary) bool {
	if candidate.Active != existing.Active {
		return candidate.Active
	}
	if candidate.ModifiedEpochMillis != existing.ModifiedEpochMillis {
		return candidate.ModifiedEpochMillis > existing.ModifiedEpochMillis
	}
	if candidate.UpdatedAtMS != existing.UpdatedAtMS {
		return candidate.UpdatedAtMS > existing.UpdatedAtMS
	}
	if candidate.MessageCount != existing.MessageCount {
		return candidate.MessageCount > existing.MessageCount
	}
	candidateCanonical := summaryLooksCanonical(candidate)
	existingCanonical := summaryLooksCanonical(existing)
	if candidateCanonical != existingCanonical {
		return candidateCanonical
	}
	if strings.TrimSpace(candidate.Preview) != "" && strings.TrimSpace(existing.Preview) == "" {
		return true
	}
	if strings.TrimSpace(candidate.Title) != "" && strings.TrimSpace(existing.Title) == "" {
		return true
	}
	return strings.TrimSpace(candidate.ID) > strings.TrimSpace(existing.ID)
}

func mergeChatHistoryFamilySummary(existing persist.SessionSummary, candidate persist.SessionSummary) persist.SessionSummary {
	merged := existing
	display := existing
	if chatHistorySummaryIsBetter(candidate, existing) {
		display = candidate
	}
	merged.WorkspaceRoot = firstNonEmpty(display.WorkspaceRoot, existing.WorkspaceRoot, candidate.WorkspaceRoot)
	merged.Title = firstNonEmpty(display.Title, existing.Title, candidate.Title)
	merged.Preview = firstNonEmpty(display.Preview, existing.Preview, candidate.Preview)
	merged.ParentSessionID = display.ParentSessionID
	if merged.ParentSessionID == nil {
		merged.ParentSessionID = existing.ParentSessionID
	}
	if merged.ParentSessionID == nil {
		merged.ParentSessionID = candidate.ParentSessionID
	}
	merged.BranchName = display.BranchName
	if merged.BranchName == nil {
		merged.BranchName = existing.BranchName
	}
	if merged.BranchName == nil {
		merged.BranchName = candidate.BranchName
	}
	merged.Active = existing.Active || candidate.Active
	merged.Status = firstNonEmpty(display.Status, existing.Status, candidate.Status)
	if merged.Active {
		merged.Status = "active"
	}
	merged.CreatedAtMS = earliestNonZeroUint64(existing.CreatedAtMS, candidate.CreatedAtMS)
	merged.UpdatedAtMS = maxUint64(existing.UpdatedAtMS, candidate.UpdatedAtMS)
	merged.ModifiedEpochMillis = maxUint64(existing.ModifiedEpochMillis, candidate.ModifiedEpochMillis)
	merged.MessageCount = existing.MessageCount + candidate.MessageCount
	merged.UserMessageCount = existing.UserMessageCount + candidate.UserMessageCount
	merged.AssistantMessageCount = existing.AssistantMessageCount + candidate.AssistantMessageCount
	merged.ID = canonicalChatHistoryID(firstNonEmpty(existing.ID, candidate.ID))
	return merged
}

func chatHistorySummaryIsBetter(candidate persist.SessionSummary, existing persist.SessionSummary) bool {
	if candidate.Active != existing.Active {
		return candidate.Active
	}
	candidateCanonical := summaryLooksCanonical(candidate)
	existingCanonical := summaryLooksCanonical(existing)
	if candidateCanonical != existingCanonical && (candidate.Active || existing.Active) {
		return candidateCanonical
	}
	if candidate.ModifiedEpochMillis != existing.ModifiedEpochMillis {
		return candidate.ModifiedEpochMillis > existing.ModifiedEpochMillis
	}
	if candidate.UpdatedAtMS != existing.UpdatedAtMS {
		return candidate.UpdatedAtMS > existing.UpdatedAtMS
	}
	if candidate.MessageCount != existing.MessageCount {
		return candidate.MessageCount > existing.MessageCount
	}
	if strings.TrimSpace(candidate.Preview) != "" && strings.TrimSpace(existing.Preview) == "" {
		return true
	}
	if strings.TrimSpace(candidate.Title) != "" && strings.TrimSpace(existing.Title) == "" {
		return true
	}
	return candidate.ID > existing.ID
}

func chatHistorySummarySortLess(left persist.SessionSummary, right persist.SessionSummary) bool {
	leftUpdated := firstNonZeroUint64(left.ModifiedEpochMillis, left.UpdatedAtMS)
	rightUpdated := firstNonZeroUint64(right.ModifiedEpochMillis, right.UpdatedAtMS)
	if leftUpdated != rightUpdated {
		return leftUpdated > rightUpdated
	}
	if left.CreatedAtMS != right.CreatedAtMS {
		return left.CreatedAtMS > right.CreatedAtMS
	}
	return left.ID > right.ID
}

func summaryLooksCanonical(summary persist.SessionSummary) bool {
	id := strings.TrimSpace(summary.ID)
	return id != "" && id == canonicalChatHistoryID(id)
}

func earliestNonZeroUint64(left uint64, right uint64) uint64 {
	if left == 0 {
		return right
	}
	if right == 0 || left < right {
		return left
	}
	return right
}

func maxUint64(left uint64, right uint64) uint64 {
	if left > right {
		return left
	}
	return right
}

type chatSummaryCacheKey struct {
	workspaceRoot string
	sessionID     string
}

type cachedChatSummary struct {
	summary     chatHistoryDTO
	fingerprint string
	updatedAt   time.Time
}

// Server.cachedChatHistoryDTO implements the cached chat history dto operation for the Server
// receiver.
func (s *Server) cachedChatHistoryDTO(workspaceRoot string, summary persist.SessionSummary) (chatHistoryDTO, bool) {
	if s == nil {
		return chatHistoryDTO{}, false
	}
	key := chatSummaryCacheKeyFor(workspaceRoot, summary.ID)
	if key.workspaceRoot == "" || key.sessionID == "" {
		return chatHistoryDTO{}, false
	}
	fingerprint := chatSummaryCacheFingerprint(summary)
	s.chatSummaryMu.Lock()
	defer s.chatSummaryMu.Unlock()
	cached, ok := s.chatSummaryCache[key]
	if !ok || cached.fingerprint != fingerprint {
		return chatHistoryDTO{}, false
	}
	return cached.summary, true
}

// Server.storeCachedChatHistoryDTO implements the store cached chat history dto operation for
// the Server receiver.
func (s *Server) storeCachedChatHistoryDTO(workspaceRoot string, summary persist.SessionSummary, dto chatHistoryDTO) {
	if s == nil {
		return
	}
	key := chatSummaryCacheKeyFor(workspaceRoot, summary.ID)
	if key.workspaceRoot == "" || key.sessionID == "" {
		return
	}
	s.chatSummaryMu.Lock()
	defer s.chatSummaryMu.Unlock()
	if s.chatSummaryCache == nil {
		s.chatSummaryCache = make(map[chatSummaryCacheKey]cachedChatSummary)
	}
	s.chatSummaryCache[key] = cachedChatSummary{
		summary:     dto,
		fingerprint: chatSummaryCacheFingerprint(summary),
		updatedAt:   time.Now(),
	}
}

// Server.retainChatSummaryCache implements the retain chat summary cache operation for the
// Server receiver.
func (s *Server) retainChatSummaryCache(workspaceRoot string, summaries []persist.SessionSummary) {
	if s == nil {
		return
	}
	workspaceRoot = cleanChatSummaryWorkspaceRoot(workspaceRoot)
	if workspaceRoot == "" {
		return
	}
	keep := make(map[string]struct{}, len(summaries))
	for _, summary := range summaries {
		id := strings.TrimSpace(summary.ID)
		if id != "" {
			keep[id] = struct{}{}
		}
	}
	s.chatSummaryMu.Lock()
	defer s.chatSummaryMu.Unlock()
	for key := range s.chatSummaryCache {
		if key.workspaceRoot != workspaceRoot {
			continue
		}
		if _, ok := keep[key.sessionID]; !ok {
			delete(s.chatSummaryCache, key)
		}
	}
}

// Server.invalidateChatSummaryCache implements the invalidate chat summary cache operation for
// the Server receiver.
func (s *Server) invalidateChatSummaryCache(workspaceRoot string, sessionID string) {
	if s == nil {
		return
	}
	workspaceRoot = cleanChatSummaryWorkspaceRoot(workspaceRoot)
	sessionID = strings.TrimSpace(sessionID)
	s.chatSummaryMu.Lock()
	defer s.chatSummaryMu.Unlock()
	for key := range s.chatSummaryCache {
		if workspaceRoot != "" && key.workspaceRoot != workspaceRoot {
			continue
		}
		if sessionID != "" && key.sessionID != sessionID {
			continue
		}
		delete(s.chatSummaryCache, key)
	}
}

// chatSummaryCacheKeyFor implements the chat summary cache key for operation.
func chatSummaryCacheKeyFor(workspaceRoot string, sessionID string) chatSummaryCacheKey {
	return chatSummaryCacheKey{
		workspaceRoot: cleanChatSummaryWorkspaceRoot(workspaceRoot),
		sessionID:     strings.TrimSpace(sessionID),
	}
}

// cleanChatSummaryWorkspaceRoot implements the clean chat summary workspace root operation.
func cleanChatSummaryWorkspaceRoot(workspaceRoot string) string {
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if workspaceRoot == "" {
		return ""
	}
	return filepath.Clean(workspaceRoot)
}

// chatSummaryCacheFingerprint implements the chat summary cache fingerprint operation.
func chatSummaryCacheFingerprint(summary persist.SessionSummary) string {
	parent := ""
	if summary.ParentSessionID != nil {
		parent = *summary.ParentSessionID
	}
	branch := ""
	if summary.BranchName != nil {
		branch = *summary.BranchName
	}
	return strings.Join([]string{
		strings.TrimSpace(summary.ID),
		cleanChatSummaryWorkspaceRoot(summary.WorkspaceRoot),
		strconv.FormatUint(summary.CreatedAtMS, 10),
		strconv.FormatUint(summary.UpdatedAtMS, 10),
		strconv.FormatUint(summary.ModifiedEpochMillis, 10),
		strconv.Itoa(summary.MessageCount),
		strconv.Itoa(summary.UserMessageCount),
		strconv.Itoa(summary.AssistantMessageCount),
		strings.TrimSpace(summary.Title),
		strings.TrimSpace(summary.Preview),
		parent,
		branch,
		strconv.FormatBool(summary.Active),
		strings.TrimSpace(summary.Status),
	}, "\x00")
}

// chatHistoryDTOFromSummary implements the chat history dto from summary operation.
func chatHistoryDTOFromSummary(summary persist.SessionSummary) (chatHistoryDTO, bool) {
	if summary.UserMessageCount == 0 {
		return chatHistoryDTO{}, false
	}
	title := chatHistorySummaryTitle(summary.Title, summary.ID)
	if summary.MessageCount == 0 && strings.TrimSpace(title) == "" {
		return chatHistoryDTO{}, false
	}
	preview := strings.TrimSpace(summary.Preview)
	if title == "" {
		return chatHistoryDTO{}, false
	}
	createdAt := ""
	if summary.CreatedAtMS > 0 {
		createdAt = timestampMSRFC3339(summary.CreatedAtMS)
	}
	updatedAt := ""
	if summary.UpdatedAtMS > 0 {
		updatedAt = timestampMSRFC3339(summary.UpdatedAtMS)
	}
	if updatedAt == "" && summary.ModifiedEpochMillis > 0 {
		updatedAt = time.UnixMilli(int64(summary.ModifiedEpochMillis)).Format(time.RFC3339)
	}
	if createdAt == "" {
		createdAt = updatedAt
	}
	status := strings.TrimSpace(summary.Status)
	if status == "" {
		status = "saved"
	}
	return chatHistoryDTO{
		ChatID:         canonicalChatHistoryID(summary.ID),
		SessionGroupID: canonicalChatHistoryID(summary.ID),
		Title:          title,
		Preview:        preview,
		CreatedAt:      createdAt,
		Updated:        updatedAt,
		TurnCount:      summary.UserMessageCount,
		UserCount:      summary.UserMessageCount,
		AssistantCount: summary.AssistantMessageCount,
		MessageCount:   summary.MessageCount,
		Active:         summary.Active,
		Running:        false,
		Status:         status,
	}, true
}

// Server.activeChatHistorySessionID implements the active chat history session id operation
// for the Server receiver.
func (s *Server) activeChatHistorySessionID(workspaceRoot string) string {
	if filepath.Clean(workspaceRoot) != filepath.Clean(strings.TrimSpace(s.cfg.CWD)) {
		return ""
	}
	if id := strings.TrimSpace(s.cfg.SessionID); id != "" {
		return id
	}
	return sessionIDFromPath(strings.TrimSpace(s.cfg.AutosavePath))
}

// chatHistoryDTO.updatedTime implements the updated time operation for the chatHistoryDTO receiver.
func (dto chatHistoryDTO) updatedTime() time.Time {
	if parsed, ok := parseHistoryTimestamp(dto.Updated); ok {
		return parsed
	}
	if parsed, ok := parseHistoryTimestamp(dto.CreatedAt); ok {
		return parsed
	}
	return time.Time{}
}

// chatHistoryDTO.createdTime implements the created time operation for the chatHistoryDTO receiver.
func (dto chatHistoryDTO) createdTime() time.Time {
	if parsed, ok := parseHistoryTimestamp(dto.CreatedAt); ok {
		return parsed
	}
	if parsed, ok := parseHistoryTimestamp(dto.Updated); ok {
		return parsed
	}
	return time.Time{}
}

// parseHistoryTimestamp implements the parse history timestamp operation.
func parseHistoryTimestamp(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err == nil {
		return parsed, true
	}
	parsed, err = time.Parse(time.RFC3339, value)
	if err == nil {
		return parsed, true
	}
	return time.Time{}, false
}

// chatHistoryDTOFromSession implements the chat history dto from session operation.
func chatHistoryDTOFromSession(summary persist.SessionSummary, sess *sessionpkg.Session) (chatHistoryDTO, bool) {
	title := firstUserPromptTitleFromSession(sess)
	if title == "" {
		title = chatHistorySummaryTitle(summary.Title, summary.ID)
	}
	preview := strings.TrimSpace(summary.Preview)
	createdAt := ""
	updatedAt := ""
	userCount := 0
	assistantCount := 0
	if sess != nil {
		if title == "" {
			title = chatHistorySummaryTitle(sess.Title, summary.ID)
		}
		createdAtMS := firstNonZeroUint64(summary.CreatedAtMS, sess.CreatedAtMS)
		updatedAtMS := firstNonZeroUint64(summary.UpdatedAtMS, sess.UpdatedAtMS)
		createdAt = timestampMSRFC3339(createdAtMS)
		updatedAt = timestampMSRFC3339(updatedAtMS)
		for _, message := range chatHistoryVisibleMessages(sess.Messages) {
			text := strings.TrimSpace(message.TextContent())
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
			}
		}
	}
	if title == "" {
		return chatHistoryDTO{}, false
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
		ChatID:         canonicalChatHistoryID(summary.ID),
		SessionGroupID: canonicalChatHistoryID(summary.ID),
		Title:          title,
		Preview:        preview,
		CreatedAt:      createdAt,
		Updated:        updatedAt,
		TurnCount:      userCount,
		UserCount:      userCount,
		AssistantCount: assistantCount,
		MessageCount:   userCount + assistantCount,
		Active:         summary.Active,
		Running:        false,
		Status:         status,
	}, true
}

// chatHistorySummaryTitle implements the chat history summary title operation.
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

// timestampMSRFC3339 implements the timestamp msrf 3339 operation.
func timestampMSRFC3339(ms uint64) string {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(int64(ms)).Format(time.RFC3339)
}

// Server.resolveChatHistoryHandle implements the resolve chat history handle operation for the
// Server receiver.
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
		if canonicalChatHistoryID(summary.ID) == logicalID {
			loaded, err := repo.Load(ctx, persist.SessionRef{ID: summary.ID})
			if err != nil {
				return persist.SessionHandle{}, false, err
			}
			return loaded.Handle, true, nil
		}
	}
	return persist.SessionHandle{}, false, nil
}

// Server.archiveProjectChatHistory implements the archive project chat history operation for
// the Server receiver.
func (s *Server) archiveProjectChatHistory(workspaceRoot string) (int, error) {
	workspaceRoot = firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	repo, err := s.chatHistoryRepository(context.Background(), workspaceRoot)
	if err != nil {
		return 0, err
	}
	activeSessionID := canonicalChatHistoryID(s.activeChatHistorySessionID(workspaceRoot))
	summaries, err := repo.List(context.Background(), persist.ListSessionsQuery{
		WorkspaceRoot:   workspaceRoot,
		ActiveSessionID: activeSessionID,
	})
	if err != nil {
		return 0, err
	}
	protectedLogicalIDs := make(map[string]struct{})
	for _, summary := range summaries {
		logicalID := canonicalChatHistoryID(summary.ID)
		if logicalID == "" {
			continue
		}
		if chatHistorySummaryIsRunning(summary) || (activeSessionID != "" && logicalID == activeSessionID) {
			protectedLogicalIDs[logicalID] = struct{}{}
		}
	}
	archived := 0
	for _, summary := range summaries {
		logicalID := canonicalChatHistoryID(summary.ID)
		if _, protected := protectedLogicalIDs[logicalID]; protected {
			continue
		}
		handle := persist.SessionHandle{ID: summary.ID, WorkspaceRoot: workspaceRoot, Backend: strings.TrimSpace(s.cfg.SessionBackend)}
		if archiveErr := repo.Archive(context.Background(), handle); archiveErr != nil {
			return archived, archiveErr
		}
		s.invalidateChatSummaryCache(workspaceRoot, summary.ID)
		archived++
	}
	return archived, nil
}

func chatHistorySummaryIsRunning(summary persist.SessionSummary) bool {
	return !summary.Active && chatHistoryStatusIsLive(summary.Status)
}

// Server.archiveChatHistoryPath implements the archive chat history path operation for the
// Server receiver.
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

// archiveFile implements the archive file operation.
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

// uniqueArchivePath implements the unique archive path operation.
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

// copyFile implements the copy file operation.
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

// sessionIDFromPath implements the session id from path operation.
func sessionIDFromPath(path string) string {
	base := filepath.Base(strings.TrimSpace(path))
	ext := filepath.Ext(base)
	if ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	return strings.TrimSpace(base)
}

// chatMessagesFromSession implements the chat messages from session operation.
func chatMessagesFromSession(sess *sessionpkg.Session) []chatMessageDTO {
	return chatMessagesFromSessionWithBounds(sess, 0, 0)
}

func chatMessagesFromSessionWithBounds(sess *sessionpkg.Session, createdAtMS uint64, updatedAtMS uint64) []chatMessageDTO {
	if sess == nil {
		return []chatMessageDTO{}
	}
	displayMode := conversationDisplayModeFromSession(sess)
	visibleMessages := chatHistoryVisibleMessages(sess.Messages)
	// Synthesized times are only a fallback for legacy messages that lack a real CreatedAt
	// (older session files written before the createdAtMs field existed).
	messageTimes := syntheticChatMessageTimes(len(visibleMessages), createdAtMS, updatedAtMS)
	messages := make([]chatMessageDTO, 0, len(visibleMessages))
	legacyCount := 0
	minSeq, maxSeq := int64(-1), int64(-1)
	for index, message := range visibleMessages {
		role := string(message.Role)
		if role != "user" && role != "assistant" {
			continue
		}
		attachments := chatAttachmentsFromMessage(message)
		dto := chatMessageDTOFromConversationMessage(message, displayMode)
		// Prefer the message's authoritative creation time; synthesize only when missing.
		if message.CreatedAt != 0 {
			applyChatMessageTimestamp(&dto, time.UnixMilli(message.CreatedAt).UTC())
		} else if index < len(messageTimes) {
			legacyCount++
			applyChatMessageTimestamp(&dto, messageTimes[index])
		}
		// Surface the authoritative user prompt send time so the Flutter UI can
		// order user rows chronologically even when the persistence row write
		// time (CreatedAt) is later than the assistant reply. Assistant rows do
		// not need this; their CreatedAt is stamped post-stream and is already
		// authoritative.
		if role == "user" && message.CreatedAt != 0 && dto.PromptCreatedAt == "" {
			dto.PromptCreatedAt = dto.CreatedAt
		}
		dto.Attachments = attachments
		// Preserve user messages with content (text, attachments, elements) even if
		// the DTO representation is empty. This prevents the first user message from
		// being silently dropped when the session is rehydrated from disk — the first
		// user turn may contain only steer-prompt or tool-call blocks (no plain text),
		// or the backend may have stored it with empty text when the user sent an
		// attachment-only message. Without this guard the conversation would appear
		// to start with the assistant response, losing the user's initial prompt.
		if role == "user" && (strings.TrimSpace(message.TextContent()) != "" || len(attachments) > 0 || len(dto.Elements) > 0) {
			// Always include user messages with content, even when dto.Text is empty.
		} else if strings.TrimSpace(dto.Text) == "" &&
			strings.TrimSpace(dto.Reasoning) == "" &&
			len(dto.Elements) == 0 &&
			len(dto.Tools) == 0 &&
			len(attachments) == 0 {
			continue
		}
		if dto.Seq > 0 {
			if minSeq < 0 || dto.Seq < minSeq {
				minSeq = dto.Seq
			}
			if dto.Seq > maxSeq {
				maxSeq = dto.Seq
			}
		}
		messages = append(messages, dto)
	}
	seqMessages := 0
	for _, message := range messages {
		if message.Seq > 0 {
			seqMessages++
		}
	}
	// Stable sort chronologically by the authoritative CreatedAt timestamp first.
	// vLLM/OpenAI-compatible sessions can persist turn activity with backend seqs
	// that reflect write/merge order rather than the visible turn timeline. When
	// real CreatedAt values are available, prefer them so user prompts, assistant
	// text, and tool activity replay in the same order they happened. Seq remains
	// the deterministic tie-breaker/fallback for legacy rows without timestamps.
	if len(messages) > 0 {
		sort.SliceStable(messages, func(i, j int) bool {
			return chatMessageDTOLess(messages[i], messages[j])
		})
	}
	logger.Default().Debug("webui.chat_messages_built",
		"chat_id", sess.SessionID,
		"visible_count", len(visibleMessages),
		"returned_count", len(messages),
		"min_seq", minSeq,
		"max_seq", maxSeq,
		"legacy_count", legacyCount,
	)
	return messages
}

func chatMessageDTOLess(left chatMessageDTO, right chatMessageDTO) bool {
	// Prefer the authoritative CreatedAt timestamp as the primary ordering key
	// when both messages carry one. User messages are stamped with the actual
	// prompt send time and assistant messages with the post-stream completion
	// time, so ordering by CreatedAt replays the visible turn timeline (user
	// prompt before its assistant reply). This matches the Flutter UI's ordering
	// so the TUI and Flutter chat display the same chronological order.
	leftTime, leftHasTime := parseChatMessageDTOCreatedAt(left.CreatedAt)
	rightTime, rightHasTime := parseChatMessageDTOCreatedAt(right.CreatedAt)
	if leftHasTime && rightHasTime && !leftTime.Equal(rightTime) {
		return leftTime.Before(rightTime)
	}

	// When timestamps are unavailable, identical, or ambiguous, fall back to
	// seq. Seq reflects backend append order and keeps equal-timestamp turn
	// rows (e.g. assistant activity + final) in a deterministic order.
	if left.Seq > 0 && right.Seq > 0 && left.Seq != right.Seq {
		return left.Seq < right.Seq
	}

	// Final fallback: prefer rows that have a timestamp over rows that don't,
	// then preserve insertion order by returning false (stable sort).
	if leftHasTime != rightHasTime {
		return leftHasTime
	}
	return false
}

func parseChatMessageDTOCreatedAt(value string) (time.Time, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, trimmed)
	if err != nil {
		return time.Time{}, false
	}
	return parsed.UTC(), true
}

func syntheticChatMessageTimes(count int, createdAtMS uint64, updatedAtMS uint64) []time.Time {
	if count <= 0 {
		return nil
	}
	startMS := firstNonZeroUint64(createdAtMS, updatedAtMS)
	endMS := firstNonZeroUint64(updatedAtMS, createdAtMS)
	if startMS == 0 {
		return nil
	}
	if endMS < startMS {
		endMS = startMS
	}
	out := make([]time.Time, count)
	if count == 1 || endMS == startMS {
		base := time.UnixMilli(int64(startMS)).UTC()
		for i := range out {
			out[i] = base.Add(time.Duration(i) * time.Millisecond)
		}
		return out
	}
	span := endMS - startMS
	denom := uint64(count - 1)
	for i := range out {
		millis := startMS + (span*uint64(i))/denom
		out[i] = time.UnixMilli(int64(millis)).UTC()
	}
	return out
}

func applyChatMessageTimestamp(dto *chatMessageDTO, at time.Time) {
	if dto == nil || at.IsZero() {
		return
	}
	formatted := at.UTC().Format(time.RFC3339Nano)
	dto.CreatedAt = formatted
	for index := range dto.Tools {
		if strings.TrimSpace(dto.Tools[index].CreatedAt) == "" {
			dto.Tools[index].CreatedAt = formatted
		}
	}
	for index := range dto.Elements {
		// Persisted session messages have a single message CreatedAt, not per-block
		// timestamps. If every assistant text/tool block is rehydrated with the exact
		// same CreatedAt, the Flutter UI cannot keep the worked transcript in the
		// original stream order when a running background chat is reopened. Give each
		// element a deterministic sub-message timestamp that preserves block order
		// while staying within the parent message time bucket.
		elementFormatted := formatted
		if strings.TrimSpace(dto.Elements[index].CreatedAt) == "" {
			elementFormatted = at.UTC().Add(time.Duration(index) * time.Millisecond).Format(time.RFC3339Nano)
			dto.Elements[index].CreatedAt = elementFormatted
		} else {
			elementFormatted = strings.TrimSpace(dto.Elements[index].CreatedAt)
		}
		if dto.Elements[index].Tool != nil && strings.TrimSpace(dto.Elements[index].Tool.CreatedAt) == "" {
			dto.Elements[index].Tool.CreatedAt = elementFormatted
		}
	}
}

func chatMessageDTOFromConversationMessage(message types.ConversationMessage, displayMode string) chatMessageDTO {
	dto := chatMessageDTO{
		ID:                      message.ID,
		Seq:                     message.Seq,
		Role:                    string(message.Role),
		Text:                    strings.TrimSpace(message.TextContent()),
		ConversationDisplayMode: displayMode,
	}
	var reasoning strings.Builder
	for _, block := range message.Blocks {
		switch block.Type {
		case "text":
			if strings.TrimSpace(block.Text) != "" {
				dto.Elements = append(dto.Elements, chatMessageElementDTO{
					Kind: "text",
					Text: strings.TrimSpace(block.Text),
				})
			}
		case "reasoning":
			if strings.TrimSpace(block.Text) != "" {
				if reasoning.Len() > 0 {
					reasoning.WriteString("\n")
				}
				reasoning.WriteString(strings.TrimSpace(block.Text))
				dto.Elements = append(dto.Elements, chatMessageElementDTO{
					Kind: "reasoning",
					Text: strings.TrimSpace(block.Text),
				})
			}
		case "steer_prompt":
			// Turn-scoped steering instructions are persisted on the user message so
			// backend/debug paths can reconstruct what affected a turn, but they are
			// not user-authored chat content. Never serialize them into the WebUI
			// display projection, otherwise hidden system/prompt-attachment workflow
			// text leaks into Flutter history hydration.
			continue
		case "tool_use":
			tool := toolDTOFromContentBlock(block)
			dto.Tools = append(dto.Tools, tool)
			dto.Elements = append(dto.Elements, chatMessageElementDTO{
				Kind: "tool",
				Tool: &tool,
			})
		}
	}
	dto.Reasoning = reasoning.String()
	return dto
}

func toolDTOFromContentBlock(block types.ContentBlock) toolDTO {
	name := strings.TrimSpace(block.ToolName)
	if name == "" {
		name = "tool"
	}
	return toolDTO{
		ID:      strings.TrimSpace(block.ToolUseID),
		Name:    name,
		Input:   block.ToolInput,
		Output:  block.Output,
		IsError: block.IsError,
		Running: false,
	}
}

func conversationDisplayModeFromSession(sess *sessionpkg.Session) string {
	route := chatModelRouteFromSession(sess)
	values := []string{
		route.ProviderID,
		route.ProviderLabel,
		route.Model,
		route.BaseURL,
	}
	for _, value := range values {
		if strings.Contains(strings.ToLower(strings.TrimSpace(value)), "vllm") {
			return "codex"
		}
	}
	return ""
}

// chatHistoryVisibleMessages removes older assistant text chunks that can appear when the
// JSONL repository merges rotated full-session snapshots for history loading.
func chatHistoryVisibleMessages(messages []types.ConversationMessage) []types.ConversationMessage {
	out := make([]types.ConversationMessage, 0, len(messages))
	canSupersedeLast := false
	for _, message := range messages {
		if message.Role == types.MessageRoleTool {
			chatHistoryAttachToolResults(out, message)
			canSupersedeLast = false
			continue
		}
		if message.Role != types.MessageRoleUser && message.Role != types.MessageRoleAssistant {
			canSupersedeLast = false
			continue
		}
		if !persist.IsUserVisibleSummaryMessage(message) && !chatHistoryMessageHasToolUse(message) {
			canSupersedeLast = false
			continue
		}
		if canSupersedeLast && len(out) > 0 && chatHistoryMessageSupersedes(out[len(out)-1], message) {
			out[len(out)-1] = message
			continue
		}
		out = append(out, message)
		canSupersedeLast = true
	}
	return out
}

func chatHistoryMessageHasToolUse(message types.ConversationMessage) bool {
	for _, block := range message.Blocks {
		if block.Type == "tool_use" {
			return true
		}
	}
	return false
}

func chatHistoryAttachToolResults(messages []types.ConversationMessage, toolMessage types.ConversationMessage) {
	if len(messages) == 0 {
		return
	}
	for _, result := range toolMessage.Blocks {
		if result.Type != "tool_result" || strings.TrimSpace(result.ToolUseID) == "" {
			continue
		}
		for index := len(messages) - 1; index >= 0; index-- {
			if messages[index].Role != types.MessageRoleAssistant {
				continue
			}
			if chatHistoryAttachToolResultToAssistant(&messages[index], result) {
				break
			}
		}
	}
}

func chatHistoryAttachToolResultToAssistant(message *types.ConversationMessage, result types.ContentBlock) bool {
	if message == nil || len(message.Blocks) == 0 {
		return false
	}
	toolUseID := strings.TrimSpace(result.ToolUseID)
	for index := range message.Blocks {
		block := &message.Blocks[index]
		if block.Type != "tool_use" || strings.TrimSpace(block.ToolUseID) != toolUseID {
			continue
		}
		block.Output = result.Output
		block.IsError = result.IsError
		return true
	}
	return false
}

func chatHistoryMessageSupersedes(existing types.ConversationMessage, next types.ConversationMessage) bool {
	if existing.Role != types.MessageRoleAssistant || next.Role != types.MessageRoleAssistant {
		return false
	}
	if !chatHistoryTextOnlyMessage(existing) || !chatHistoryTextOnlyMessage(next) {
		return false
	}
	existingText := strings.TrimSpace(existing.TextContent())
	nextText := strings.TrimSpace(next.TextContent())
	if existingText == "" || nextText == "" || existingText == nextText {
		return false
	}
	return strings.HasPrefix(nextText, existingText)
}

func chatHistoryTextOnlyMessage(message types.ConversationMessage) bool {
	if len(message.Blocks) == 0 {
		return false
	}
	for _, block := range message.Blocks {
		if block.Type != "text" {
			return false
		}
	}
	return true
}

// chatAttachmentsFromMessage implements the chat attachments from message operation.
func chatAttachmentsFromMessage(message types.ConversationMessage) []ChatAttachment {
	attachments := make([]ChatAttachment, 0)
	for _, block := range message.Blocks {
		switch block.Type {
		case "image", "file":
			path := strings.TrimSpace(block.Path)
			if path == "" {
				continue
			}
			name := strings.TrimSpace(block.FileName)
			if name == "" {
				name = filepath.Base(path)
			}
			attachments = append(attachments, ChatAttachment{
				Type:    block.Type,
				Path:    path,
				Name:    name,
				IsImage: block.Type == "image",
			})
		case "plugin":
			id := strings.TrimSpace(block.ID)
			if id == "" {
				continue
			}
			attachments = append(attachments, ChatAttachment{
				Type:        "plugin",
				ID:          id,
				Name:        strings.TrimSpace(block.Name),
				Version:     strings.TrimSpace(block.Version),
				Kind:        strings.TrimSpace(block.Kind),
				Description: strings.TrimSpace(block.Description),
				Icon:        strings.TrimSpace(block.Icon),
				Enabled:     block.Enabled,
			})
		}
	}
	return attachments
}

// timestampAnyToRFC3339 implements the timestamp any to rf 3339 operation.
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

// messageTextContent implements the message text content operation.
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

// compactHistoryText implements the compact history text operation.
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

// _stringFromAny implements the string from any operation.
func _stringFromAny(value interface{}) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

// urlPathUnescape implements the url path unescape operation.
func urlPathUnescape(value string) (string, error) {
	return url.PathUnescape(value)
}
