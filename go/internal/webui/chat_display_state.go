// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
)

const (
	backendChatDisplayTailMessageCount = 80
	backendChatDisplayPreviewChars     = 12000
	defaultActiveTurnActivityPageSize  = 8
)

type chatDisplayStateResponse struct {
	ChatID            string                  `json:"chatId"`
	WorkspaceRoot     string                  `json:"workspaceRoot,omitempty"`
	Status            string                  `json:"status"`
	Running           bool                    `json:"running"`
	LoadedThroughSeq  int64                   `json:"loadedThroughSeq,omitempty"`
	Messages          []chatMessageDTO        `json:"messages"`
	ActiveTurn        *chatDisplayTurnState   `json:"activeTurn,omitempty"`
	RetainedByBackend bool                    `json:"retainedByBackend"`
	Truncated         bool                    `json:"truncated,omitempty"`
	OmittedMessages   int                     `json:"omittedMessages,omitempty"`
	ModelRoute        ChatModelRoute          `json:"modelRoute,omitempty"`
	Context           *contextDTO             `json:"context,omitempty"`
	Metrics           chatDisplayStateMetrics `json:"metrics"`
}

type chatDisplayTurnState struct {
	TurnID           uint64                 `json:"turnId,omitempty"`
	StartedAt        string                 `json:"startedAt,omitempty"`
	Closed           bool                   `json:"closed"`
	Seq              int64                  `json:"seq"`
	Text             string                 `json:"text,omitempty"`
	TextPreview      string                 `json:"textPreview,omitempty"`
	Reasoning        string                 `json:"reasoning,omitempty"`
	ReasoningPreview string                 `json:"reasoningPreview,omitempty"`
	Status           string                 `json:"status"`
	FinishReason     string                 `json:"finishReason,omitempty"`
	Error            string                 `json:"error,omitempty"`
	Tools            []toolDTO              `json:"tools,omitempty"`
	Asks             []askDTO               `json:"asks,omitempty"`
	Context          *contextDTO            `json:"context,omitempty"`
	Provider         *providerDTO           `json:"provider,omitempty"`
	TokenSpeed       *tokenSpeedDTO         `json:"tokenSpeed,omitempty"`
	Activity         []chatMessageDTO       `json:"activity,omitempty"`
	ActivityPaging   *chatActivityPagingDTO `json:"activityPaging,omitempty"`
	OutputTruncated  bool                   `json:"outputTruncated,omitempty"`
}

type chatDisplayStateMetrics struct {
	MessageCount       int `json:"messageCount"`
	RenderedMessages   int `json:"renderedMessages"`
	RetainedEventCount int `json:"retainedEventCount"`
	TextChars          int `json:"textChars"`
	ReasoningChars     int `json:"reasoningChars"`
	ToolCount          int `json:"toolCount"`
}

type activeTurnDisplayProjectionCache struct {
	mu         sync.Mutex
	lastSeq    int64
	eventCount int
	state      chatDisplayTurnState
	activity   []chatMessageDTO
}

func newActiveTurnDisplayProjectionCache() *activeTurnDisplayProjectionCache {
	return &activeTurnDisplayProjectionCache{}
}

type activeTurnDisplayProjection struct {
	state      chatDisplayTurnState
	activity   []chatMessageDTO
	eventCount int
}

func (c *activeTurnDisplayProjectionCache) project(turn activeTurn) activeTurnDisplayProjection {
	if c == nil || turn.Hub == nil {
		snapshot := []streamEvent(nil)
		if turn.Hub != nil {
			snapshot = turn.Hub.Snapshot()
		}
		return activeTurnDisplayProjection{
			state:      chatDisplayTurnStateFromEvents(turn, snapshot),
			activity:   chatActivityMessagesFromEvents(snapshot),
			eventCount: len(snapshot),
		}
	}
	lastSeq := turn.Hub.LastSeq()
	c.mu.Lock()
	if c.lastSeq == lastSeq {
		projection := activeTurnDisplayProjection{
			state:      cloneChatDisplayTurnState(c.state),
			activity:   append([]chatMessageDTO(nil), c.activity...),
			eventCount: c.eventCount,
		}
		c.mu.Unlock()
		return projection
	}
	c.mu.Unlock()

	snapshot := turn.Hub.Snapshot()
	state := chatDisplayTurnStateFromEvents(turn, snapshot)
	activity := chatActivityMessagesFromEvents(snapshot)
	eventCount := len(snapshot)

	c.mu.Lock()
	if c.lastSeq <= lastSeq {
		c.lastSeq = lastSeq
		c.eventCount = eventCount
		c.state = cloneChatDisplayTurnState(state)
		c.activity = append(c.activity[:0], activity...)
	}
	projection := activeTurnDisplayProjection{
		state:      cloneChatDisplayTurnState(c.state),
		activity:   append([]chatMessageDTO(nil), c.activity...),
		eventCount: c.eventCount,
	}
	c.mu.Unlock()
	return projection
}

func cloneChatDisplayTurnState(state chatDisplayTurnState) chatDisplayTurnState {
	state.Tools = append([]toolDTO(nil), state.Tools...)
	state.Asks = append([]askDTO(nil), state.Asks...)
	state.Activity = append([]chatMessageDTO(nil), state.Activity...)
	return state
}

// Server.handleChatDisplayState returns the backend-owned conversation display projection for
// a chat.  The UI should treat this as the source of truth for long-running turns: the backend
// retains full turn events and exposes bounded display text/previews for rendering.
func (s *Server) handleChatDisplayState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	rawID := strings.TrimPrefix(r.URL.Path, "/api/chat-state/")
	if strings.TrimSpace(rawID) == "" || strings.Contains(rawID, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "chat id is required"})
		return
	}
	chatID, err := url.PathUnescape(rawID)
	if err != nil || strings.TrimSpace(chatID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid chat id"})
		return
	}
	workspaceRoot, workspaceOK := s.requestChatHistoryWorkspaceRoot(r)
	if !workspaceOK {
		workspaceRoot = firstNonEmpty(s.requestWorkspaceRoot(r), strings.TrimSpace(s.cfg.CWD))
	}
	writeJSON(w, http.StatusOK, s.chatDisplayState(chatID, workspaceRoot))
}

func (s *Server) chatDisplayState(chatID string, workspaceRoot string) chatDisplayStateResponse {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		chatID = "default"
	}
	workspaceRoot = firstNonEmpty(strings.TrimSpace(workspaceRoot), strings.TrimSpace(s.cfg.CWD))
	response := chatDisplayStateResponse{
		ChatID:            canonicalChatHistoryID(chatID),
		WorkspaceRoot:     workspaceRoot,
		Status:            "ready",
		Messages:          []chatMessageDTO{},
		RetainedByBackend: true,
	}
	if response.ChatID == "" {
		response.ChatID = chatID
	}
	if conversation, ok, err := s.loadChatHistoryConversation(chatID, workspaceRoot); err == nil && ok {
		response.ChatID = firstNonEmpty(conversation.ChatID, response.ChatID)
		response.Messages = boundedChatDisplayMessages(conversation.Messages)
		response.Truncated = len(response.Messages) < len(conversation.Messages)
		response.OmittedMessages = len(conversation.Messages) - len(response.Messages)
		response.ModelRoute = conversation.ModelRoute
		response.LoadedThroughSeq = conversation.LoadedThroughSeq
	} else if err != nil {
		response.Status = "chat load failed"
	}
	if turn, ok := s.activeChatTurn(chatID, workspaceRoot); ok && turn.Hub != nil {
		projection := turn.Projector.project(turn)
		state := projection.state
		activityWindow := activityPageBeforeSeq(projection.activity, 0, defaultActiveTurnActivityPageSize)
		activityWindow.ChatID = response.ChatID
		activityWindow.TurnID = turn.ID
		state.Activity = activityWindow.Items
		state.ActivityPaging = &chatActivityPagingDTO{
			HasOlderActivity:    activityWindow.HasOlderActivity,
			OlderActivityCursor: activityWindow.OlderActivityCursor,
			ActivityPageSize:    activityWindow.ActivityPageSize,
		}
		response.ActiveTurn = &state
		response.Running = !state.Closed
		response.Status = state.Status
		response.LoadedThroughSeq = state.Seq
		response.Context = state.Context
		response.Metrics.RetainedEventCount = projection.eventCount
	}
	response.Metrics.MessageCount = response.OmittedMessages + len(response.Messages)
	response.Metrics.RenderedMessages = len(response.Messages)
	for _, message := range response.Messages {
		response.Metrics.TextChars += len(message.Text)
		response.Metrics.ReasoningChars += len(message.Reasoning)
		response.Metrics.ToolCount += len(message.Tools)
	}
	if response.ActiveTurn != nil {
		response.Metrics.TextChars += len(response.ActiveTurn.Text)
		response.Metrics.ReasoningChars += len(response.ActiveTurn.Reasoning)
		response.Metrics.ToolCount += len(response.ActiveTurn.Tools)
	}
	logger.Default().Debug("webui.display_state_projected",
		"chat_id", response.ChatID,
		"status", response.Status,
		"message_count", response.Metrics.MessageCount,
		"rendered_messages", response.Metrics.RenderedMessages,
		"truncated", response.Truncated,
		"omitted_messages", response.OmittedMessages,
		"loaded_through_seq", response.LoadedThroughSeq,
		"running", response.Running,
	)
	return response
}

func (s *Server) activeChatTurn(chatID string, workspaceRoot string) (activeTurn, bool) {
	key := turnContextKey(chatID, workspaceRoot)
	s.turnCancelMu.Lock()
	defer s.turnCancelMu.Unlock()
	turn, ok := s.activeTurns[key]
	return turn, ok
}

func boundedChatDisplayMessages(messages []chatMessageDTO) []chatMessageDTO {
	if len(messages) <= backendChatDisplayTailMessageCount {
		return messages
	}
	tailStart := len(messages) - backendChatDisplayTailMessageCount
	for _, message := range messages[tailStart:] {
		if strings.EqualFold(strings.TrimSpace(message.Role), "user") {
			out := make([]chatMessageDTO, backendChatDisplayTailMessageCount)
			copy(out, messages[tailStart:])
			return out
		}
	}
	// Keep the prompt that led to the visible tail. A long assistant/tool-heavy
	// response can push the preceding user row just outside the bounded display
	// window, which makes reopened/running chat history appear to have no user
	// message. Include only that nearest user plus the normal tail so the window
	// remains bounded while retaining the request context.
	for i := tailStart - 1; i >= 0; i-- {
		if strings.EqualFold(strings.TrimSpace(messages[i].Role), "user") {
			out := make([]chatMessageDTO, 0, backendChatDisplayTailMessageCount+1)
			out = append(out, messages[i])
			out = append(out, messages[tailStart:]...)
			return out
		}
	}
	out := make([]chatMessageDTO, backendChatDisplayTailMessageCount)
	copy(out, messages[tailStart:])
	return out
}

func activeTurnActivityWindow(events []streamEvent, limit int) chatActivityPageResponse {
	activity := chatActivityMessagesFromEvents(events)
	return activityPageBeforeSeq(activity, 0, limit)
}

func activeTurnOlderActivityPage(events []streamEvent, cursor string, limit int) (chatActivityPageResponse, error) {
	activity := chatActivityMessagesFromEvents(events)
	return activeTurnOlderActivityPageFromActivity(activity, cursor, limit)
}

func activeTurnOlderActivityPageFromActivity(activity []chatMessageDTO, cursor string, limit int) (chatActivityPageResponse, error) {
	beforeSeq, err := parseActivityCursor(cursor)
	if err != nil {
		return chatActivityPageResponse{Items: []chatMessageDTO{}, ActivityPageSize: normalizeActivityPageSize(limit)}, err
	}
	return activityPageBeforeSeq(activity, beforeSeq, limit), nil
}

func normalizeActivityPageSize(limit int) int {
	if limit <= 0 {
		return defaultActiveTurnActivityPageSize
	}
	return limit
}

func parseActivityCursor(cursor string) (int64, error) {
	trimmed := strings.TrimSpace(cursor)
	if !strings.HasPrefix(trimmed, "before:") {
		return 0, fmt.Errorf("invalid activity cursor")
	}
	seq, err := strconv.ParseInt(strings.TrimPrefix(trimmed, "before:"), 10, 64)
	if err != nil || seq <= 0 {
		return 0, fmt.Errorf("invalid activity cursor")
	}
	return seq, nil
}

func activityCursorBefore(seq int64) string {
	if seq <= 0 {
		return ""
	}
	return fmt.Sprintf("before:%d", seq)
}

func activityPageBeforeSeq(activity []chatMessageDTO, beforeSeq int64, limit int) chatActivityPageResponse {
	limit = normalizeActivityPageSize(limit)
	end := len(activity)
	if beforeSeq > 0 {
		end = 0
		for i, item := range activity {
			if item.Seq >= beforeSeq {
				end = i
				break
			}
			end = i + 1
		}
	}
	if end < 0 {
		end = 0
	}
	start := end - limit
	if start < 0 {
		start = 0
	}
	items := append([]chatMessageDTO(nil), activity[start:end]...)
	cursor := ""
	hasOlder := start > 0
	if hasOlder && len(items) > 0 {
		cursor = activityCursorBefore(items[0].Seq)
	}
	return chatActivityPageResponse{
		Items:               items,
		HasOlderActivity:    hasOlder,
		OlderActivityCursor: cursor,
		ActivityPageSize:    limit,
	}
}

func chatActivityMessagesFromEvents(events []streamEvent) []chatMessageDTO {
	items := make([]chatMessageDTO, 0, len(events))
	for _, event := range events {
		if event.Seq <= 0 {
			continue
		}
		text := strings.TrimSpace(firstNonEmpty(event.Status, event.Text, event.Reasoning, event.FinishReason, event.Error))
		if text == "" && event.Tool == nil && event.Ask == nil {
			continue
		}
		item := chatMessageDTO{
			ID:   fmt.Sprintf("activity-%d", event.Seq),
			Seq:  event.Seq,
			Role: "assistant",
			Text: text,
		}
		if event.Tool != nil {
			item.Tools = []toolDTO{*event.Tool}
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Seq < items[j].Seq })
	return items
}

func chatDisplayTurnStateFromEvents(turn activeTurn, events []streamEvent) chatDisplayTurnState {
	state := chatDisplayTurnState{
		TurnID:    turn.ID,
		StartedAt: turn.StartedAt.UTC().Format(time.RFC3339Nano),
		Status:    "running",
	}
	terminal := false
	var text strings.Builder
	var reasoning strings.Builder
	toolsByKey := map[string]int{}
	for _, event := range events {
		if event.Seq > state.Seq {
			state.Seq = event.Seq
		}
		switch event.Type {
		case "start", "queued", "heartbeat":
			if state.Status == "" {
				state.Status = "running"
			}
		case "text":
			text.WriteString(event.Text)
		case "reasoning":
			reasoning.WriteString(firstNonEmpty(event.Reasoning, event.Text))
		case "status":
			if strings.TrimSpace(event.Status) != "" {
				state.Status = strings.TrimSpace(event.Status)
			}
		case "tool":
			if event.Tool != nil {
				upsertDisplayTool(&state, *event.Tool, toolsByKey)
			}
		case "ask":
			if event.Ask != nil {
				state.Asks = append(state.Asks, *event.Ask)
				state.Status = "waiting"
			}
		case "context":
			state.Context = event.Context
		case "provider":
			state.Provider = event.Provider
		case "token_speed":
			state.TokenSpeed = event.TokenSpeed
		case "finish":
			state.FinishReason = event.FinishReason
		case "error":
			terminal = true
			state.Error = event.Error
			state.Status = "error"
			if event.Result != nil {
				text.WriteString(event.Result.Output)
				ctx := event.Result.Context
				state.Context = &ctx
				for _, tool := range event.Result.Tools {
					upsertDisplayTool(&state, tool, toolsByKey)
				}
			}
		case "done":
			terminal = true
			state.Status = "ready"
			if event.Result != nil {
				if strings.TrimSpace(event.Result.Output) != "" {
					text.Reset()
					text.WriteString(event.Result.Output)
				}
				ctx := event.Result.Context
				state.Context = &ctx
				for _, tool := range event.Result.Tools {
					upsertDisplayTool(&state, tool, toolsByKey)
				}
			}
		}
	}
	// A terminal protocol event is authoritative even during the short window
	// before runChatTurn unwinds, clears Cancel, and closes the hub/transport.
	// Otherwise display-state and chat-history requests can briefly (or, behind
	// a transport that stays open, indefinitely) report a completed turn as
	// running.
	state.Closed = terminal || turn.Cancel == nil || (turn.Hub != nil && turn.Hub.Closed())
	state.Text, state.TextPreview, state.OutputTruncated = boundedDisplayText(text.String(), backendChatDisplayPreviewChars)
	state.Reasoning, state.ReasoningPreview, _ = boundedDisplayText(reasoning.String(), backendChatDisplayPreviewChars)
	if state.Closed && state.Status == "running" {
		state.Status = "ready"
	}
	return state
}

func upsertDisplayTool(state *chatDisplayTurnState, tool toolDTO, byKey map[string]int) {
	if displayToolIsEmptyExtractedXML(tool) {
		return
	}
	key := strings.TrimSpace(firstNonEmpty(tool.ID, tool.Name))
	if key == "" {
		key = tool.Name
	}
	if index, ok := byKey[key]; ok {
		state.Tools[index] = tool
		return
	}
	byKey[key] = len(state.Tools)
	state.Tools = append(state.Tools, tool)
}

func displayToolIsEmptyExtractedXML(tool toolDTO) bool {
	if !strings.HasPrefix(strings.TrimSpace(tool.ID), "extracted_xml_") {
		return false
	}
	return strings.TrimSpace(tool.Input) == ""
}

func boundedDisplayText(value string, limit int) (full string, preview string, truncated bool) {
	if limit <= 0 || len(value) <= limit {
		return value, value, false
	}
	head := limit / 2
	tail := limit - head
	return value, value[:head] + "\n\n… backend retained full output; showing bounded preview …\n\n" + value[len(value)-tail:], true
}
