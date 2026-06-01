package webui

import (
	"os"
	"path/filepath"
	"testing"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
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

// TestChatHistorySummariesSortsByLatestActivity verifies the behavior covered by chat history
// summaries sorts by latest activity.
func TestChatHistorySummariesSortsByLatestActivity(t *testing.T) {
	olderCreatedNewerActivity := chatHistoryDTO{
		ChatID:    "older-created-newer-activity",
		CreatedAt: "2026-05-01T00:00:00Z",
		Updated:   "2026-05-18T00:00:00Z",
	}
	newerCreatedOlderActivity := chatHistoryDTO{
		ChatID:    "newer-created-older-activity",
		CreatedAt: "2026-05-17T00:00:00Z",
		Updated:   "2026-05-17T00:00:00Z",
	}
	if !olderCreatedNewerActivity.updatedTime().After(newerCreatedOlderActivity.updatedTime()) {
		t.Fatal("updatedTime should prefer latest activity over creation time")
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
