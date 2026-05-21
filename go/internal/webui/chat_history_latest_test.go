package webui

import (
	"os"
	"path/filepath"
	"testing"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestChatHistoryDTOFromSessionUsesLatestMessagePreview(t *testing.T) {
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
		t.Fatalf("preview = %q, want latest message", dto.Preview)
	}
}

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
