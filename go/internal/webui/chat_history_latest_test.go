// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	badgerrepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/badger"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestCanonicalChatHistoryIDStripsRotatedSuffixes(t *testing.T) {
	cases := map[string]string{
		"chat-a.jsonl":                   "chat-a",
		"chat-a.json":                    "chat-a",
		"chat-a.rot-1778559248735.jsonl": "chat-a",
		"chat-a.rot-1778559248735":       "chat-a",
		"chat-a.r0001.jsonl":             "chat-a",
		"chat-a.r0001":                   "chat-a",
		"chat-a.r12.jsonl":               "chat-a",
		" chat-a.r12.jsonl ":             "chat-a",
	}
	for input, want := range cases {
		if got := canonicalChatHistoryID(input); got != want {
			t.Fatalf("canonicalChatHistoryID(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestChatConversationDisplayWindowKeepsPromptBeforeLongAssistantTail(t *testing.T) {
	messages := make([]chatMessageDTO, 0, defaultChatConversationDisplayWindowMessages+2)
	messages = append(messages, chatMessageDTO{Role: "user", Text: "first prompt should stay visible", Seq: 1})
	for i := 0; i < defaultChatConversationDisplayWindowMessages; i++ {
		messages = append(messages, chatMessageDTO{Role: "assistant", Text: fmt.Sprintf("assistant work %d", i), Seq: int64(i + 2)})
	}

	window, from, to, hasMoreBefore := chatConversationDisplayWindow(
		messages,
		defaultChatConversationDisplayWindowMessages,
	)
	if len(window) != defaultChatConversationDisplayWindowMessages+1 {
		t.Fatalf("window len = %d, want %d", len(window), defaultChatConversationDisplayWindowMessages+1)
	}
	if from != 0 || to != len(messages) || hasMoreBefore {
		t.Fatalf("bounds = from %d to %d hasMoreBefore %v, want 0/%d/false", from, to, hasMoreBefore, len(messages))
	}
	if window[0].Role != "user" || window[0].Text != "first prompt should stay visible" {
		t.Fatalf("first window message = %+v, want original user prompt", window[0])
	}
	for i, message := range window[1:] {
		if message.Role != "assistant" {
			t.Fatalf("window[%d].Role = %q, want assistant", i+1, message.Role)
		}
	}
}

func TestChatConversationDisplayWindowKeepsNearestPromptWithEarlierHistory(t *testing.T) {
	messages := []chatMessageDTO{
		{Role: "user", Text: "older prompt", Seq: 1},
		{Role: "assistant", Text: "older answer", Seq: 2},
		{Role: "user", Text: "nearest prompt", Seq: 3},
	}
	for i := 0; i < defaultChatConversationDisplayWindowMessages; i++ {
		messages = append(messages, chatMessageDTO{Role: "assistant", Text: fmt.Sprintf("assistant work %d", i), Seq: int64(i + 4)})
	}

	window, from, to, hasMoreBefore := chatConversationDisplayWindow(
		messages,
		defaultChatConversationDisplayWindowMessages,
	)
	if len(window) != defaultChatConversationDisplayWindowMessages+1 {
		t.Fatalf("window len = %d, want %d", len(window), defaultChatConversationDisplayWindowMessages+1)
	}
	if from != 2 || to != len(messages) || !hasMoreBefore {
		t.Fatalf("bounds = from %d to %d hasMoreBefore %v, want 2/%d/true", from, to, hasMoreBefore, len(messages))
	}
	if window[0].Role != "user" || window[0].Text != "nearest prompt" {
		t.Fatalf("first window message = %+v, want nearest user prompt", window[0])
	}
}

func TestChatHistoryDTOFromSummaryRejectsEmptyAndAssistantOnlySummaries(t *testing.T) {
	cases := []persist.SessionSummary{
		{
			ID:          "empty-badger-session",
			Title:       "Empty title",
			Preview:     "",
			CreatedAtMS: 1000,
			UpdatedAtMS: 1000,
		},
		{
			ID:                    "assistant-only-badger-session",
			Title:                 "assistant generated title",
			Preview:               "assistant response should not appear as a prompt",
			MessageCount:          1,
			UserMessageCount:      0,
			AssistantMessageCount: 1,
			CreatedAtMS:           1000,
			UpdatedAtMS:           2000,
		},
	}
	for _, summary := range cases {
		if dto, ok := chatHistoryDTOFromSummary(summary); ok {
			t.Fatalf("summary %q produced dto %#v, want omitted", summary.ID, dto)
		}
	}
}

// TestChatHistoryDTOFromSessionUsesLatestUserMessagePreview verifies the behavior covered by
// chat history dto from session uses latest user message preview.
func TestChatHistoryDTOFromSessionUsesLatestUserMessagePreview(t *testing.T) {
	sess := sessionpkg.New()
	sess.SessionID = "chat-latest-preview"
	sess.CreatedAtMS = 1000
	sess.UpdatedAtMS = 3000
	if err := sess.PushMessage(types.NewUserText("first prompt should remain the title")); err != nil {
		t.Fatal(err)
	}
	if err := sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock("older assistant reply")})); err != nil {
		t.Fatal(err)
	}
	if err := sess.PushMessage(types.NewUserText("latest follow-up should be the preview")); err != nil {
		t.Fatal(err)
	}
	if err := sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock("newer assistant reply should not appear in sidebar")})); err != nil {
		t.Fatal(err)
	}

	dto, ok := chatHistoryDTOFromSession(persist.SessionSummary{ID: sess.SessionID}, sess)
	if !ok {
		t.Fatal("expected chat history dto")
	}
	if dto.Title != "first prompt should remain the title" {
		t.Fatalf("title = %q", dto.Title)
	}
	if dto.Preview != "latest follow-up should be the preview" {
		t.Fatalf("preview = %q, want latest user message", dto.Preview)
	}
}

func TestChatHistoryVisibleMessagesKeepsToolSeparatedAssistantMessages(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText("inspect the workspace"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("I'll inspect")}),
		types.NewToolResult("toolu-1", "ls", "ok", false),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("I'll inspect the workspace now.")}),
	}

	visible := chatHistoryVisibleMessages(messages)
	if len(visible) != 3 {
		t.Fatalf("visible messages = %d, want 3: %#v", len(visible), visible)
	}
	if visible[1].TextContent() != "I'll inspect" || visible[2].TextContent() != "I'll inspect the workspace now." {
		t.Fatalf("assistant messages were collapsed unexpectedly: %#v", visible)
	}
}

func TestChatHistoryHidesCompactionContinuationMessages(t *testing.T) {
	continuation := "This session is being continued from a previous conversation that ran out of context. The summary below covers the earlier portion."
	sess := sessionpkg.New()
	sess.SessionID = "compacted-history"
	if err := sess.PushMessage(types.NewUserText(continuation)); err != nil {
		t.Fatal(err)
	}
	if err := sess.PushMessage(types.NewUserText("actual follow-up prompt")); err != nil {
		t.Fatal(err)
	}
	if err := sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock("actual answer")})); err != nil {
		t.Fatal(err)
	}

	dto, ok := chatHistoryDTOFromSession(persist.SessionSummary{ID: sess.SessionID}, sess)
	if !ok {
		t.Fatal("expected chat history dto")
	}
	if dto.Title != "actual follow-up prompt" || dto.Preview != "actual follow-up prompt" {
		t.Fatalf("dto title/preview = %q/%q, want actual follow-up prompt", dto.Title, dto.Preview)
	}
	if dto.UserCount != 1 || dto.MessageCount != 2 {
		t.Fatalf("counts = user %d messages %d, want 1/2", dto.UserCount, dto.MessageCount)
	}

	messages := chatMessagesFromSession(sess)
	if len(messages) != 2 {
		t.Fatalf("messages length = %d, want 2: %#v", len(messages), messages)
	}
	if messages[0].Role != "user" || messages[0].Text != "actual follow-up prompt" {
		t.Fatalf("first visible message = %#v, want actual user prompt", messages[0])
	}
}

func TestProjectChatHistoryFromFileSkipsCompactionContinuationPrompt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "compacted.jsonl")
	content := `{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"This session is being continued from a previous conversation that ran out of context. The summary below covers the earlier portion."}]}}
{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"real prompt"}]}}
{"type":"message","message":{"role":"assistant","blocks":[{"type":"text","text":"real answer"}]}}
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	dto, ok := projectChatHistoryFromFile(path)
	if !ok {
		t.Fatal("expected project history from file")
	}
	if dto.Title != "real prompt" || dto.Preview != "real prompt" {
		t.Fatalf("dto title/preview = %q/%q, want real prompt", dto.Title, dto.Preview)
	}
	if dto.UserCount != 1 || dto.MessageCount != 2 {
		t.Fatalf("counts = user %d messages %d, want 1/2", dto.UserCount, dto.MessageCount)
	}
}

// TestChatHistoryDTOFromSummaryRejectsAssistantOnlyPreview verifies the behavior covered by chat
// history dto from summary rejects assistant only preview.
func TestChatHistoryDTOFromSummaryRejectsAssistantOnlyPreview(t *testing.T) {
	_, ok := chatHistoryDTOFromSummary(persist.SessionSummary{
		ID:      "assistant-only-summary",
		Preview: "assistant response should not become sidebar title",
	})
	if ok {
		t.Fatal("expected summary without a user title to require loading full session")
	}
}

// TestChatHistoryDTOFromSessionRejectsAssistantOnlyPreview verifies the behavior covered by chat
// history dto from session rejects assistant only preview.
func TestChatHistoryDTOFromSessionRejectsAssistantOnlyPreview(t *testing.T) {
	sess := sessionpkg.New()
	sess.SessionID = "assistant-only"
	if err := sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock("assistant response should not appear in sidebar")})); err != nil {
		t.Fatal(err)
	}

	_, ok := chatHistoryDTOFromSession(persist.SessionSummary{
		ID:      sess.SessionID,
		Preview: "assistant response should not become sidebar title",
	}, sess)
	if ok {
		t.Fatal("expected assistant-only session to be omitted from chat history")
	}
}

// TestChatHistoryDTOSortPrefersNewestSavedTimestamp verifies that the API history contract is
// newest saved/updated session first. Badger KV exposes its persisted save time as Updated/
// ModifiedEpochMillis, so chronological history order must follow that timestamp before creation time.
func TestChatHistoryDTOSortPrefersNewestSavedTimestamp(t *testing.T) {
	history := []chatHistoryDTO{
		{
			ChatID:    "older-created-newer-saved-time",
			CreatedAt: "2026-05-01T00:00:00Z",
			Updated:   "2026-05-18T00:00:00Z",
		},
		{
			ChatID:    "newer-created-older-saved-time",
			CreatedAt: "2026-05-17T00:00:00Z",
			Updated:   "2026-05-17T00:00:00Z",
		},
	}
	if !history[0].updatedTime().After(history[1].updatedTime()) {
		t.Fatal("test setup should make older-created row have newer saved timestamp")
	}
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
	if got := history[0].ChatID; got != "older-created-newer-saved-time" {
		t.Fatalf("first chat id = %q, want older-created-newer-saved-time", got)
	}
}

// TestProjectChatHistoryFromFileScansPastInitialMessages verifies the behavior covered by
// project chat history from file scans past initial messages.
func TestProjectChatHistoryFromFileScansPastInitialMessages(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chat.jsonl")
	content := `{"type":"session_meta","created_at_ms":1000,"updated_at_ms":2000}
{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"first prompt"}]}}
{"type":"message","message":{"role":"assistant","blocks":[{"type":"text","text":"older reply"}]}}
{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"latest message"}]}}
{"type":"message","message":{"role":"assistant","blocks":[{"type":"text","text":"newer assistant reply should not appear"}]}}
{"type":"session_meta","updated_at_ms":3000}
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	dto, ok := projectChatHistoryFromFile(path)
	if !ok {
		t.Fatal("expected project history from file")
	}
	if dto.Preview != "latest message" {
		t.Fatalf("preview = %q, want latest message", dto.Preview)
	}
	if dto.Updated != "1970-01-01T00:00:03Z" {
		t.Fatalf("updated = %q, want latest metadata timestamp", dto.Updated)
	}
}

func TestChatMessagesFromSessionPreservesOrderWhenSeqIsMixed(t *testing.T) {
	sess := sessionpkg.New()
	sess.SessionID = "mixed-seq-history"

	legacyAssistant := types.NewAssistant([]types.ContentBlock{types.NewTextBlock("legacy assistant answer")})
	legacyAssistant.Seq = 0
	legacyAssistant.CreatedAt = 1000
	prompt := types.NewUserText("follow-up prompt")
	prompt.Seq = 2
	prompt.CreatedAt = 2000
	answer := types.NewAssistant([]types.ContentBlock{types.NewTextBlock("follow-up answer")})
	answer.Seq = 3
	answer.CreatedAt = 3000
	sess.Messages = []types.ConversationMessage{legacyAssistant, prompt, answer}

	messages := chatMessagesFromSession(sess)
	if len(messages) != 3 {
		t.Fatalf("messages length = %d, want 3: %#v", len(messages), messages)
	}
	if got := messages[0].Text; got != "legacy assistant answer" {
		t.Fatalf("message[0] = %q, want legacy assistant answer", got)
	}
	if got := messages[1].Text; got != "follow-up prompt" {
		t.Fatalf("message[1] = %q, want follow-up prompt", got)
	}
	if got := messages[2].Text; got != "follow-up answer" {
		t.Fatalf("message[2] = %q, want follow-up answer", got)
	}
}

func TestChatMessagesFromSessionSortsWhenAllSeqPresent(t *testing.T) {
	sess := sessionpkg.New()
	sess.SessionID = "all-seq-history"

	answer := types.NewAssistant([]types.ContentBlock{types.NewTextBlock("answer")})
	answer.Seq = 2
	prompt := types.NewUserText("prompt")
	prompt.Seq = 1
	sess.Messages = []types.ConversationMessage{answer, prompt}

	messages := chatMessagesFromSession(sess)
	if len(messages) != 2 {
		t.Fatalf("messages length = %d, want 2: %#v", len(messages), messages)
	}
	if messages[0].Text != "prompt" || messages[1].Text != "answer" {
		t.Fatalf("messages order = %q then %q, want prompt then answer", messages[0].Text, messages[1].Text)
	}
}

func TestChatHistoryAPIListsBadgerBackedSessions(t *testing.T) {
	workspace := t.TempDir()
	badgerPath := filepath.Join(t.TempDir(), "badger-sessions")
	repo, err := badgerrepo.Open(badgerPath, workspace)
	if err != nil {
		t.Fatalf("open badger repo: %v", err)
	}
	defer repo.Close()

	created, err := repo.Create(context.Background(), persist.CreateSessionRequest{
		WorkspaceRoot: workspace,
		SessionID:     "badger-sidebar-chat",
	})
	if err != nil {
		t.Fatalf("create badger session: %v", err)
	}
	if err := repo.AppendMessage(context.Background(), created.Handle, types.NewUserText("badger prompt appears in sidebar")); err != nil {
		t.Fatalf("append badger message: %v", err)
	}

	handler := NewHandler(Config{
		Submit: noopSubmit,
		CWD:    workspace,
		SessionRepository: func(context.Context, string) (persist.Repository, error) {
			return repo, nil
		},
	})
	req := httptest.NewRequest(http.MethodGet, "/api/chat-history?cwd="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body chatHistoryResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.History) != 1 {
		t.Fatalf("history length = %d, want 1: %#v", len(body.History), body.History)
	}
	item := body.History[0]
	if item.ChatID != "badger-sidebar-chat" || item.Title != "badger prompt appears in sidebar" || item.Preview != "badger prompt appears in sidebar" {
		t.Fatalf("history item = %#v, want badger sidebar chat", item)
	}
}

func TestChatHistoryAPIFullDetailLoadsAllBadgerBackedSessionMessages(t *testing.T) {
	workspace := t.TempDir()
	badgerPath := filepath.Join(t.TempDir(), "badger-sessions")
	repo, err := badgerrepo.Open(badgerPath, workspace)
	if err != nil {
		t.Fatalf("open badger repo: %v", err)
	}
	defer repo.Close()

	created, err := repo.Create(context.Background(), persist.CreateSessionRequest{
		WorkspaceRoot: workspace,
		SessionID:     "badger-long-running-chat",
	})
	if err != nil {
		t.Fatalf("create badger session: %v", err)
	}
	for i := 0; i < defaultChatConversationDisplayWindowMessages+15; i++ {
		msg := types.NewUserText(fmt.Sprintf("badger prompt %03d", i))
		msg.Seq = int64(i + 1)
		if err := repo.AppendMessage(context.Background(), created.Handle, msg); err != nil {
			t.Fatalf("append badger message %d: %v", i, err)
		}
	}

	handler := NewHandler(Config{
		Submit: noopSubmit,
		CWD:    workspace,
		SessionRepository: func(context.Context, string) (persist.Repository, error) {
			return repo, nil
		},
	})

	windowReq := httptest.NewRequest(http.MethodGet, "/api/chat-history/badger-long-running-chat?cwd="+url.QueryEscape(workspace), nil)
	windowRec := httptest.NewRecorder()
	handler.ServeHTTP(windowRec, windowReq)
	if windowRec.Code != http.StatusOK {
		t.Fatalf("window status = %d body=%s", windowRec.Code, windowRec.Body.String())
	}
	var windowed chatConversationResponse
	if err := json.NewDecoder(windowRec.Body).Decode(&windowed); err != nil {
		t.Fatalf("decode windowed response: %v", err)
	}
	if len(windowed.Messages) != defaultChatConversationDisplayWindowMessages || !windowed.HasMoreBefore {
		t.Fatalf("windowed messages = %d hasMoreBefore=%v, want %d/true", len(windowed.Messages), windowed.HasMoreBefore, defaultChatConversationDisplayWindowMessages)
	}
	if windowed.TotalMessages != defaultChatConversationDisplayWindowMessages+15 {
		t.Fatalf("windowed total = %d", windowed.TotalMessages)
	}

	fullReq := httptest.NewRequest(http.MethodGet, "/api/chat-history/badger-long-running-chat?cwd="+url.QueryEscape(workspace)+"&full=true", nil)
	fullRec := httptest.NewRecorder()
	handler.ServeHTTP(fullRec, fullReq)
	if fullRec.Code != http.StatusOK {
		t.Fatalf("full status = %d body=%s", fullRec.Code, fullRec.Body.String())
	}
	var full chatConversationResponse
	if err := json.NewDecoder(fullRec.Body).Decode(&full); err != nil {
		t.Fatalf("decode full response: %v", err)
	}
	if len(full.Messages) != defaultChatConversationDisplayWindowMessages+15 || full.HasMoreBefore {
		t.Fatalf("full messages = %d hasMoreBefore=%v, want %d/false", len(full.Messages), full.HasMoreBefore, defaultChatConversationDisplayWindowMessages+15)
	}
	if full.Messages[0].Text != "badger prompt 000" || full.Messages[len(full.Messages)-1].Text != "badger prompt 134" {
		t.Fatalf("full first/last = %q/%q", full.Messages[0].Text, full.Messages[len(full.Messages)-1].Text)
	}
}

func TestChatHistoryAPICreatesBadgerBackedSession(t *testing.T) {
	workspace := t.TempDir()
	badgerPath := filepath.Join(t.TempDir(), "badger-sessions")
	repo, err := badgerrepo.Open(badgerPath, workspace)
	if err != nil {
		t.Fatalf("open badger repo: %v", err)
	}
	defer repo.Close()

	handler := NewHandler(Config{
		Submit: noopSubmit,
		CWD:    workspace,
		SessionRepository: func(context.Context, string) (persist.Repository, error) {
			return repo, nil
		},
	})
	body := strings.NewReader(`{"action":"create","title":"first prompt title","modelRoute":{"providerId":"anthropic","model":"claude-3-5-sonnet"}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/chat-history?cwd="+url.QueryEscape(workspace), body)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var item chatHistoryDTO
	if err := json.NewDecoder(rec.Body).Decode(&item); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if item.ChatID == "" {
		t.Fatalf("created item has empty chat id: %#v", item)
	}
	if item.Title != "first prompt title" || item.Preview != "No messages yet" || item.MessageCount != 0 {
		t.Fatalf("created item = %#v, want empty titled history item", item)
	}
	if item.ModelRoute.ProviderID != "anthropic" || item.ModelRoute.Model != "claude-3-5-sonnet" {
		t.Fatalf("model route = %#v", item.ModelRoute)
	}

	loaded, err := repo.Load(context.Background(), persist.SessionRef{ID: item.ChatID})
	if err != nil {
		t.Fatalf("load created session: %v", err)
	}
	if loaded.Session == nil || loaded.Session.Title != "first prompt title" {
		t.Fatalf("loaded session = %#v", loaded.Session)
	}
}

func TestChatConversationDisplayWindowLimitsRecentMessages(t *testing.T) {
	messages := make([]chatMessageDTO, 0, 5)
	for i := 0; i < 5; i++ {
		messages = append(messages, chatMessageDTO{Role: "assistant", Text: fmt.Sprintf("message-%d", i)})
	}
	windowed, from, to, hasMoreBefore := chatConversationDisplayWindow(messages, 3)
	if !hasMoreBefore {
		t.Fatal("expected hasMoreBefore")
	}
	if from != 2 || to != 5 {
		t.Fatalf("window = [%d,%d), want [2,5)", from, to)
	}
	if len(windowed) != 3 {
		t.Fatalf("window length = %d, want 3", len(windowed))
	}
	if windowed[0].Text != "message-2" || windowed[2].Text != "message-4" {
		t.Fatalf("windowed messages = %#v, want latest three", windowed)
	}
	windowed[0].Text = "mutated"
	if messages[2].Text != "message-2" {
		t.Fatal("window should be copied, not alias original slice")
	}
}

func TestChatHistoryTitleUsesFirstUserPromptNotLaterSessionTitle(t *testing.T) {
	sess := sessionpkg.New().WithWorkspaceRoot(t.TempDir())
	sess.SessionID = "first-user-title"
	sess.Title = "second prompt should not become title"
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("first prompt should stay title"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("first answer")}),
		types.NewUserText("second prompt should not become title"),
	}

	got := chatHistoryTitleFromSession(sess, sess.SessionID, "fallback")
	if got != "first prompt should stay title" {
		t.Fatalf("chatHistoryTitleFromSession = %q, want first user prompt", got)
	}
}

func TestChatHistoryDTOFromSessionUsesFirstUserPromptForSidebarTitle(t *testing.T) {
	sess := sessionpkg.New().WithWorkspaceRoot(t.TempDir())
	sess.SessionID = "sidebar-first-user-title"
	sess.Title = "latest prompt title"
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("original prompt title"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("answer")}),
		types.NewUserText("latest prompt title"),
	}
	summary := persist.SessionSummary{
		ID:                    sess.SessionID,
		Title:                 "latest prompt title",
		Preview:               "latest prompt title",
		MessageCount:          len(sess.Messages),
		UserMessageCount:      2,
		AssistantMessageCount: 1,
	}

	item, ok := chatHistoryDTOFromSession(summary, sess)
	if !ok {
		t.Fatal("chatHistoryDTOFromSession returned ok=false")
	}
	if item.Title != "original prompt title" {
		t.Fatalf("sidebar title = %q, want first user prompt", item.Title)
	}
	if item.Preview != "latest prompt title" {
		t.Fatalf("preview = %q, want latest prompt preview", item.Preview)
	}
}
