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
	"reflect"
	"strings"
	"testing"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	jsonlrepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/jsonl"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestChatHistoryAPIGroupsNumberedRotatedSessionFamily(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUIJSONLRepository(t, workspace)
	logicalID := "chat-numbered-family"

	canonical := sessionpkg.New().WithWorkspaceRoot(workspace)
	canonical.SessionID = logicalID
	canonical.CreatedAtMS = 1000
	canonical.UpdatedAtMS = 3000
	canonical.Messages = []types.ConversationMessage{types.NewUserText("canonical prompt")}
	handle := repo.Store().CreateHandle(logicalID)
	saveWebUITestSession(t, canonical, handle.Path)

	firstRotated := sessionpkg.New().WithWorkspaceRoot(workspace)
	firstRotated.SessionID = logicalID
	firstRotated.CreatedAtMS = 1000
	firstRotated.UpdatedAtMS = 4000
	firstRotated.Messages = []types.ConversationMessage{types.NewUserText("numbered rotated first prompt")}
	saveWebUITestSession(t, firstRotated, numberedRotatedWebUITestPath(handle.Path, 1))

	secondRotated := sessionpkg.New().WithWorkspaceRoot(workspace)
	secondRotated.SessionID = logicalID
	secondRotated.CreatedAtMS = 1000
	secondRotated.UpdatedAtMS = 5000
	secondRotated.Messages = []types.ConversationMessage{types.NewUserText("numbered rotated latest prompt")}
	saveWebUITestSession(t, secondRotated, numberedRotatedWebUITestPath(handle.Path, 2))

	body := getChatHistoryForWorkspace(t, workspace, Config{CWD: workspace})

	if got := countHistoryID(body.History, logicalID); got != 1 {
		t.Fatalf("history contains %d rows for %q, want 1: %#v", got, logicalID, body.History)
	}
	if countHistoryID(body.History, logicalID+".r0001") != 0 || countHistoryID(body.History, logicalID+".r0002") != 0 {
		t.Fatalf("history exposed numbered rotated id: %#v", body.History)
	}
	item := findHistoryItem(t, body.History, logicalID)
	if item.ChatID != logicalID {
		t.Fatalf("chatId = %q, want canonical %q", item.ChatID, logicalID)
	}
	if item.SessionGroupID != logicalID {
		t.Fatalf("sessionGroupId = %q, want canonical %q", item.SessionGroupID, logicalID)
	}
	if item.Preview != "numbered rotated latest prompt" {
		t.Fatalf("preview = %q, want latest numbered rotated prompt", item.Preview)
	}
}

func TestChatHistoryAPIGroupsRotatedSessionFamily(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUIJSONLRepository(t, workspace)
	logicalID := "chat-family-api"

	canonical := sessionpkg.New().WithWorkspaceRoot(workspace)
	canonical.SessionID = logicalID
	canonical.CreatedAtMS = 1000
	canonical.UpdatedAtMS = 3000
	canonical.Messages = []types.ConversationMessage{
		types.NewUserText("canonical first prompt"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("canonical reply")}),
	}
	canonicalHandle := repo.Store().CreateHandle(logicalID)
	saveWebUITestSession(t, canonical, canonicalHandle.Path)

	rotated := sessionpkg.New().WithWorkspaceRoot(workspace)
	rotated.SessionID = logicalID
	rotated.CreatedAtMS = 1000
	rotated.UpdatedAtMS = 4000
	rotated.Messages = []types.ConversationMessage{
		types.NewUserText("rotated latest prompt"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("rotated reply")}),
	}
	saveWebUITestSession(t, rotated, rotatedWebUITestPath(canonicalHandle.Path, 1778559248735))

	other := sessionpkg.New().WithWorkspaceRoot(workspace)
	other.SessionID = "other-chat"
	other.CreatedAtMS = 1100
	other.UpdatedAtMS = 2500
	other.Messages = []types.ConversationMessage{types.NewUserText("other prompt")}
	saveWebUITestSession(t, other, repo.Store().CreateHandle(other.SessionID).Path)

	body := getChatHistoryForWorkspace(t, workspace, Config{CWD: workspace})

	if got := countHistoryID(body.History, logicalID); got != 1 {
		t.Fatalf("history contains %d rows for %q, want 1: %#v", got, logicalID, body.History)
	}
	if countHistoryID(body.History, logicalID+".rot-1778559248735") != 0 {
		t.Fatalf("history exposed rotated id: %#v", body.History)
	}
	item := findHistoryItem(t, body.History, logicalID)
	if item.ChatID != logicalID {
		t.Fatalf("chatId = %q, want canonical %q", item.ChatID, logicalID)
	}
	if item.SessionGroupID != logicalID {
		t.Fatalf("sessionGroupId = %q, want canonical %q", item.SessionGroupID, logicalID)
	}
	if item.MessageCount != 4 || item.UserCount != 2 || item.AssistantCount != 2 {
		t.Fatalf("counts = messages:%d users:%d assistants:%d, want 4/2/2", item.MessageCount, item.UserCount, item.AssistantCount)
	}
	if item.Preview != "rotated latest prompt" {
		t.Fatalf("preview = %q, want latest merged user prompt", item.Preview)
	}
}

func TestChatHistoryAPIToleratesCorruptRotatedBackup(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUIJSONLRepository(t, workspace)
	logicalID := "chat-corrupt-rotated"
	handle := repo.Store().CreateHandle(logicalID)

	canonical := sessionpkg.New().WithWorkspaceRoot(workspace)
	canonical.SessionID = logicalID
	canonical.CreatedAtMS = 1000
	canonical.UpdatedAtMS = 2000
	canonical.Messages = []types.ConversationMessage{types.NewUserText("valid canonical prompt")}
	saveWebUITestSession(t, canonical, handle.Path)

	corruptPath := rotatedWebUITestPath(handle.Path, 1778559248735)
	if err := os.WriteFile(corruptPath, []byte("{not valid jsonl\n"), 0o600); err != nil {
		t.Fatalf("write corrupt rotated fixture: %v", err)
	}

	body := getChatHistoryForWorkspace(t, workspace, Config{CWD: workspace})
	if len(body.History) != 1 {
		t.Fatalf("history length = %d, want 1: %#v", len(body.History), body.History)
	}
	item := body.History[0]
	if item.ChatID != logicalID || item.Title != "valid canonical prompt" {
		t.Fatalf("history item = %#v, want canonical item with valid title", item)
	}
}

func TestChatHistoryAPIArchiveByRotatedIDHidesWholeFamily(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUIJSONLRepository(t, workspace)
	logicalID := "chat-archive-rotated"
	handle := repo.Store().CreateHandle(logicalID)

	canonical := sessionpkg.New().WithWorkspaceRoot(workspace)
	canonical.SessionID = logicalID
	canonical.CreatedAtMS = 1000
	canonical.UpdatedAtMS = 2000
	canonical.Messages = []types.ConversationMessage{types.NewUserText("canonical prompt")}
	saveWebUITestSession(t, canonical, handle.Path)

	rotated := sessionpkg.New().WithWorkspaceRoot(workspace)
	rotated.SessionID = logicalID
	rotated.CreatedAtMS = 1000
	rotated.UpdatedAtMS = 3000
	rotated.Messages = []types.ConversationMessage{types.NewUserText("rotated prompt")}
	rotatedID := logicalID + ".rot-1778559248735"
	saveWebUITestSession(t, rotated, rotatedWebUITestPath(handle.Path, 1778559248735))

	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	archiveURL := "/api/chat-history/" + url.PathEscape(rotatedID) + "?cwd=" + url.QueryEscape(workspace)
	req := httptest.NewRequest(http.MethodPost, archiveURL, strings.NewReader(`{"action":"archive"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("archive status = %d body=%s", rec.Code, rec.Body.String())
	}
	var mutation chatHistoryMutationResponse
	if err := json.NewDecoder(rec.Body).Decode(&mutation); err != nil {
		t.Fatalf("decode archive response: %v", err)
	}
	if mutation.Archived != 1 {
		t.Fatalf("archived = %d, want 1", mutation.Archived)
	}

	body := getChatHistoryForWorkspace(t, workspace, Config{CWD: workspace})
	if len(body.History) != 0 {
		t.Fatalf("history after archive = %#v, want empty", body.History)
	}
	if _, err := os.Stat(handle.Path); !os.IsNotExist(err) {
		t.Fatalf("canonical stat after archive = %v, want not exist", err)
	}
}

func TestChatHistoryAPIActiveRotatedFamilyAppearsOnce(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUIJSONLRepository(t, workspace)
	logicalID := "chat-active-family"
	handle := repo.Store().CreateHandle(logicalID)

	canonical := sessionpkg.New().WithWorkspaceRoot(workspace)
	canonical.SessionID = logicalID
	canonical.CreatedAtMS = 1000
	canonical.UpdatedAtMS = 3000
	canonical.Messages = []types.ConversationMessage{types.NewUserText("active canonical prompt")}
	saveWebUITestSession(t, canonical, handle.Path)

	rotated := sessionpkg.New().WithWorkspaceRoot(workspace)
	rotated.SessionID = logicalID
	rotated.CreatedAtMS = 1000
	rotated.UpdatedAtMS = 2000
	rotated.Messages = []types.ConversationMessage{types.NewUserText("older rotated prompt")}
	saveWebUITestSession(t, rotated, rotatedWebUITestPath(handle.Path, 1778559248735))

	body := getChatHistoryForWorkspace(t, workspace, Config{CWD: workspace, SessionID: logicalID})
	if len(body.History) != 1 {
		t.Fatalf("history length = %d, want 1: %#v", len(body.History), body.History)
	}
	item := body.History[0]
	if item.ChatID != logicalID || !item.Active || item.Running || item.Status != "ready" {
		t.Fatalf("active history item = %#v, want one selected idle canonical row", item)
	}
}

func TestChatHistoryAPIArchiveAllSkipsActiveSelectedChat(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUIJSONLRepository(t, workspace)
	activeID := "chat-active-archive-all"
	oldID := "chat-old-archive-all"

	active := sessionpkg.New().WithWorkspaceRoot(workspace)
	active.SessionID = activeID
	active.CreatedAtMS = 1000
	active.UpdatedAtMS = 3000
	active.Messages = []types.ConversationMessage{types.NewUserText("active running prompt")}
	activeHandle := repo.Store().CreateHandle(activeID)
	saveWebUITestSession(t, active, activeHandle.Path)

	old := sessionpkg.New().WithWorkspaceRoot(workspace)
	old.SessionID = oldID
	old.CreatedAtMS = 500
	old.UpdatedAtMS = 1500
	old.Messages = []types.ConversationMessage{types.NewUserText("old prompt")}
	oldHandle := repo.Store().CreateHandle(oldID)
	saveWebUITestSession(t, old, oldHandle.Path)

	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace, SessionID: activeID})
	req := httptest.NewRequest(http.MethodPost, "/api/chat-history?cwd="+url.QueryEscape(workspace), strings.NewReader(`{"action":"archive_all"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("archive all status = %d body=%s", rec.Code, rec.Body.String())
	}
	var mutation chatHistoryMutationResponse
	if err := json.NewDecoder(rec.Body).Decode(&mutation); err != nil {
		t.Fatalf("decode archive all response: %v", err)
	}
	if mutation.Archived != 1 || mutation.Removed != 1 {
		t.Fatalf("mutation = archived:%d removed:%d, want 1/1", mutation.Archived, mutation.Removed)
	}
	if _, err := os.Stat(activeHandle.Path); err != nil {
		t.Fatalf("active chat stat after archive all = %v, want still present", err)
	}
	if _, err := os.Stat(oldHandle.Path); !os.IsNotExist(err) {
		t.Fatalf("old chat stat after archive all = %v, want archived/not exist", err)
	}

	body := getChatHistoryForWorkspace(t, workspace, Config{CWD: workspace, SessionID: activeID})
	if len(body.History) != 1 {
		t.Fatalf("history length after archive all = %d, want only active chat: %#v", len(body.History), body.History)
	}
	item := findHistoryItem(t, body.History, activeID)
	if !item.Active || item.Running || item.Status != "ready" {
		t.Fatalf("active history item after archive all = %#v, want selected/idle/ready", item)
	}
}

func TestCoalesceChatHistorySummariesMergesDuplicateLogicalFamilies(t *testing.T) {
	activeID := "duplicate-family"
	summaries := []persist.SessionSummary{
		{
			ID:                    activeID,
			WorkspaceRoot:         "/workspace",
			CreatedAtMS:           1000,
			UpdatedAtMS:           2000,
			ModifiedEpochMillis:   2000,
			MessageCount:          2,
			UserMessageCount:      1,
			AssistantMessageCount: 1,
			Title:                 "canonical prompt",
			Preview:               "canonical prompt",
			Status:                "saved",
		},
		{
			ID:                    activeID + ".rot-1778559248735",
			WorkspaceRoot:         "/workspace",
			CreatedAtMS:           1000,
			UpdatedAtMS:           3000,
			ModifiedEpochMillis:   3000,
			MessageCount:          2,
			UserMessageCount:      1,
			AssistantMessageCount: 1,
			Title:                 "rotated prompt",
			Preview:               "rotated latest prompt",
			Status:                "saved",
		},
		{
			ID:                  "other-family.r0001",
			WorkspaceRoot:       "/workspace",
			CreatedAtMS:         1500,
			UpdatedAtMS:         2500,
			ModifiedEpochMillis: 2500,
			MessageCount:        1,
			UserMessageCount:    1,
			Title:               "other prompt",
			Preview:             "other prompt",
			Status:              "saved",
		},
	}

	coalesced := coalesceChatHistorySummaries(summaries, activeID+".rot-1778559248735")

	if len(coalesced) != 2 {
		t.Fatalf("coalesced length = %d, want 2: %#v", len(coalesced), coalesced)
	}
	var item persist.SessionSummary
	foundActiveFamily := false
	for _, summary := range coalesced {
		if summary.ID == activeID {
			item = summary
			foundActiveFamily = true
			break
		}
	}
	if !foundActiveFamily {
		t.Fatalf("coalesced summaries missing canonical active family %q: %#v", activeID, coalesced)
	}
	if !item.Active || item.Status != "active" {
		t.Fatalf("coalesced active state = active:%v status:%q, want active/active", item.Active, item.Status)
	}
	if item.Preview != "rotated latest prompt" {
		t.Fatalf("preview = %q, want latest rotated preview", item.Preview)
	}
	if item.MessageCount != 4 || item.UserMessageCount != 2 || item.AssistantMessageCount != 2 {
		t.Fatalf("counts = messages:%d users:%d assistants:%d, want 4/2/2", item.MessageCount, item.UserMessageCount, item.AssistantMessageCount)
	}
	for _, summary := range coalesced {
		if strings.Contains(summary.ID, ".rot-") || strings.Contains(summary.ID, ".r0001") {
			t.Fatalf("coalesced summary exposed rotated id: %#v", coalesced)
		}
	}
}

func TestChatHistoryAPILoadByRotatedIDReturnsCanonicalMergedConversation(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUIJSONLRepository(t, workspace)
	logicalID := "chat-load-rotated"
	handle := repo.Store().CreateHandle(logicalID)

	canonical := sessionpkg.New().WithWorkspaceRoot(workspace)
	canonical.SessionID = logicalID
	canonical.CreatedAtMS = 1000
	canonical.UpdatedAtMS = 2000
	canonical.Messages = []types.ConversationMessage{types.NewUserText("canonical load prompt")}
	saveWebUITestSession(t, canonical, handle.Path)

	olderRotated := sessionpkg.New().WithWorkspaceRoot(workspace)
	olderRotated.SessionID = logicalID
	olderRotated.CreatedAtMS = 1000
	olderRotated.UpdatedAtMS = 2500
	olderRotated.Messages = []types.ConversationMessage{types.NewUserText("older rotated load prompt")}
	saveWebUITestSession(t, olderRotated, rotatedWebUITestPath(handle.Path, 1778559000000))

	rotated := sessionpkg.New().WithWorkspaceRoot(workspace)
	rotated.SessionID = logicalID
	rotated.CreatedAtMS = 1000
	rotated.UpdatedAtMS = 3000
	rotated.Messages = []types.ConversationMessage{types.NewUserText("rotated load prompt")}
	rotatedID := logicalID + ".rot-1778559248735"
	saveWebUITestSession(t, rotated, rotatedWebUITestPath(handle.Path, 1778559248735))

	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	req := httptest.NewRequest(http.MethodGet, "/api/chat-history/"+url.PathEscape(rotatedID)+"?cwd="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("load status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body chatConversationResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode load response: %v", err)
	}
	if body.ChatID != logicalID || body.SessionGroupID != logicalID {
		t.Fatalf("loaded ids = %q/%q, want canonical %q", body.ChatID, body.SessionGroupID, logicalID)
	}
	if len(body.Messages) != 3 {
		t.Fatalf("loaded messages = %d, want merged canonical+all rotated messages: %#v", len(body.Messages), body.Messages)
	}
	gotTexts := make([]string, 0, len(body.Messages))
	for _, msg := range body.Messages {
		gotTexts = append(gotTexts, msg.Text)
	}
	wantTexts := []string{"canonical load prompt", "older rotated load prompt", "rotated load prompt"}
	if !reflect.DeepEqual(gotTexts, wantTexts) {
		t.Fatalf("loaded message texts = %#v, want %#v", gotTexts, wantTexts)
	}
}

func TestChatHistoryAPILoadSuppressesRotatedPartialAssistantChunk(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUIJSONLRepository(t, workspace)
	logicalID := "chat-load-partial-assistant"
	handle := repo.Store().CreateHandle(logicalID)

	rotated := sessionpkg.New().WithWorkspaceRoot(workspace)
	rotated.SessionID = logicalID
	rotated.CreatedAtMS = 1000
	rotated.UpdatedAtMS = 2000
	rotated.Messages = []types.ConversationMessage{
		types.NewUserText("please explain the failure"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("The failure happens because")}),
	}
	saveWebUITestSession(t, rotated, rotatedWebUITestPath(handle.Path, 1778559248735))

	canonical := sessionpkg.New().WithWorkspaceRoot(workspace)
	canonical.SessionID = logicalID
	canonical.CreatedAtMS = 1000
	canonical.UpdatedAtMS = 3000
	canonical.Messages = []types.ConversationMessage{
		types.NewUserText("please explain the failure"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("The failure happens because the rotated snapshot kept an incomplete streamed assistant chunk.")}),
	}
	saveWebUITestSession(t, canonical, handle.Path)

	history := getChatHistoryForWorkspace(t, workspace, Config{CWD: workspace})
	item := findHistoryItem(t, history.History, logicalID)
	if item.MessageCount != 2 || item.UserCount != 1 || item.AssistantCount != 1 {
		t.Fatalf("history counts = messages:%d users:%d assistants:%d, want 2/1/1", item.MessageCount, item.UserCount, item.AssistantCount)
	}

	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	req := httptest.NewRequest(http.MethodGet, "/api/chat-history/"+url.PathEscape(logicalID)+"?cwd="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("load status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body chatConversationResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode load response: %v", err)
	}
	gotTexts := make([]string, 0, len(body.Messages))
	for _, msg := range body.Messages {
		gotTexts = append(gotTexts, msg.Text)
	}
	wantTexts := []string{
		"please explain the failure",
		"The failure happens because the rotated snapshot kept an incomplete streamed assistant chunk.",
	}
	if !reflect.DeepEqual(gotTexts, wantTexts) {
		t.Fatalf("loaded message texts = %#v, want %#v", gotTexts, wantTexts)
	}
}

func mustWebUIJSONLRepository(t *testing.T, workspace string) *jsonlrepo.Repository {
	t.Helper()
	repo, err := jsonlrepo.FromCwd(workspace)
	if err != nil {
		t.Fatalf("jsonl repo: %v", err)
	}
	return repo
}

func saveWebUITestSession(t *testing.T, sess *sessionpkg.Session, path string) {
	t.Helper()
	previousPath := sess.PersistencePath()
	sess.WithPersistencePath(path)
	if err := sess.SaveToPath(path); err != nil {
		t.Fatalf("save session fixture %s: %v", path, err)
	}
	sess.WithPersistencePath(previousPath)
}

func rotatedWebUITestPath(canonicalPath string, timestamp uint64) string {
	ext := filepath.Ext(canonicalPath)
	stem := strings.TrimSuffix(canonicalPath, ext)
	return fmt.Sprintf("%s.rot-%d.jsonl", stem, timestamp)
}

func numberedRotatedWebUITestPath(canonicalPath string, index int) string {
	ext := filepath.Ext(canonicalPath)
	stem := strings.TrimSuffix(canonicalPath, ext)
	return fmt.Sprintf("%s.r%04d.jsonl", stem, index)
}

func getChatHistoryForWorkspace(t *testing.T, workspace string, cfg Config) chatHistoryResponse {
	t.Helper()
	if cfg.Submit == nil {
		cfg.Submit = noopSubmit
	}
	if strings.TrimSpace(cfg.CWD) == "" {
		cfg.CWD = workspace
	}
	handler := NewHandler(cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/chat-history?cwd="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("chat history status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body chatHistoryResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode chat history response: %v", err)
	}
	return body
}

func countHistoryID(history []chatHistoryDTO, id string) int {
	count := 0
	for _, item := range history {
		if item.ChatID == id {
			count++
		}
	}
	return count
}

func findHistoryItem(t *testing.T, history []chatHistoryDTO, id string) chatHistoryDTO {
	t.Helper()
	for _, item := range history {
		if item.ChatID == id {
			return item
		}
	}
	t.Fatalf("history item %q not found in %#v", id, history)
	return chatHistoryDTO{}
}

var _ persist.Repository = (*jsonlrepo.Repository)(nil)
var _ = context.Background
