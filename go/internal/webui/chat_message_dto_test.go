// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"sort"
	"strings"
	"testing"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestChatMessageDTOPopulatesIDAndSeq verifies that chatMessagesFromSessionWithBounds surfaces
// the message ID and Seq onto the wire DTO, and uses the real CreatedAt (not the synthetic
// interpolated timestamp) when the message carries one.
func TestChatMessageDTOPopulatesIDAndSeq(t *testing.T) {
	userMsg := types.NewUserText("hello")
	userMsg.Seq = 3
	asstMsg := types.NewAssistant([]types.ContentBlock{types.NewTextBlock("hi back")})
	asstMsg.Seq = 4

	sess := sessionpkg.New().WithWorkspaceRoot(t.TempDir())
	sess.SessionID = "dto-test"
	sess.Messages = []types.ConversationMessage{userMsg, asstMsg}

	dtos := chatMessagesFromSessionWithBounds(sess, 0, 0)
	if len(dtos) != 2 {
		t.Fatalf("dto count = %d, want 2", len(dtos))
	}

	if dtos[0].ID != userMsg.ID {
		t.Errorf("dto[0] ID = %q, want %q", dtos[0].ID, userMsg.ID)
	}
	if dtos[0].Seq != 3 {
		t.Errorf("dto[0] Seq = %d, want 3", dtos[0].Seq)
	}
	if dtos[1].ID != asstMsg.ID {
		t.Errorf("dto[1] ID = %q, want %q", dtos[1].ID, asstMsg.ID)
	}
	if dtos[1].Seq != 4 {
		t.Errorf("dto[1] Seq = %d, want 4", dtos[1].Seq)
	}

	// CreatedAt on the DTO must reflect the real message timestamp (non-empty RFC3339).
	if dtos[0].CreatedAt == "" {
		t.Error("dto[0] CreatedAt is empty, want a real timestamp")
	}
}

// TestChatMessageDTOSeqSortOrder verifies that chatMessagesFromSessionWithBounds
// uses Seq as the fallback ordering signal when messages have no real or
// synthetic CreatedAt timestamps.
func TestChatMessageDTOSeqSortOrder(t *testing.T) {
	late := types.NewUserText("third")
	late.Seq = 30
	mid := types.NewAssistant([]types.ContentBlock{types.NewTextBlock("second")})
	mid.Seq = 20
	early := types.NewUserText("first")
	early.Seq = 10

	messages := []chatMessageDTO{
		chatMessageDTOFromConversationMessage(late, "codex"),
		chatMessageDTOFromConversationMessage(mid, "codex"),
		chatMessageDTOFromConversationMessage(early, "codex"),
	}
	sort.SliceStable(messages, func(i, j int) bool {
		return chatMessageDTOLess(messages[i], messages[j])
	})

	gotTexts := []string{messages[0].Text, messages[1].Text, messages[2].Text}
	wantTexts := []string{"first", "second", "third"}
	for i := range wantTexts {
		if gotTexts[i] != wantTexts[i] {
			t.Errorf("message[%d] text = %q, want %q (seq order: %d %d %d)", i, gotTexts[i], wantTexts[i], messages[0].Seq, messages[1].Seq, messages[2].Seq)
		}
	}
}

func TestChatMessageDTOChronologicalOrderRespectsCreatedAtOverSeq(t *testing.T) {
	// CreatedAt is the primary sort when all messages carry real timestamps.
	// This matches the Flutter UI so the TUI and Flutter chat display the same
	// chronological order: a user prompt (sent before streaming) renders before
	// the assistant reply (stamped after streaming), even when backend seq
	// reflects append/write order that disagrees with the visible timeline.
	user := types.NewUserText("first prompt")
	user.Seq = 200
	user.CreatedAt = 1730000000000
	assistant := types.NewAssistant([]types.ContentBlock{types.NewTextBlock("first answer")})
	assistant.Seq = 100
	assistant.CreatedAt = 1730000001000
	followup := types.NewUserText("second prompt")
	followup.Seq = 300
	followup.CreatedAt = 1730000002000

	sess := sessionpkg.New().WithWorkspaceRoot(t.TempDir())
	sess.SessionID = "seq-order-test"
	sess.Messages = []types.ConversationMessage{assistant, followup, user}

	dtos := chatMessagesFromSessionWithBounds(sess, 0, 0)
	if len(dtos) != 3 {
		t.Fatalf("dto count = %d, want 3", len(dtos))
	}
	gotTexts := []string{dtos[0].Text, dtos[1].Text, dtos[2].Text}
	// Chronological order by CreatedAt: prompt → answer → followup.
	wantTexts := []string{"first prompt", "first answer", "second prompt"}
	for i := range wantTexts {
		if gotTexts[i] != wantTexts[i] {
			t.Fatalf("dto[%d] text = %q, want %q (createdAt: %q %q %q, seq: %d %d %d)", i, gotTexts[i], wantTexts[i], dtos[0].CreatedAt, dtos[1].CreatedAt, dtos[2].CreatedAt, dtos[0].Seq, dtos[1].Seq, dtos[2].Seq)
		}
	}
}

func TestChatMessageDTOSeqTiebreaksEqualTimestamps(t *testing.T) {
	// When two messages share an identical CreatedAt (e.g. an assistant activity
	// row and its final text within one turn), seq is the deterministic
	// tie-breaker so equal-timestamp rows stay in backend append order.
	early := types.NewUserText("first")
	early.Seq = 10
	early.CreatedAt = 1730000000000
	activity := types.NewAssistant([]types.ContentBlock{types.NewTextBlock("activity")})
	activity.Seq = 20
	activity.CreatedAt = 1730000000000
	final := types.NewAssistant([]types.ContentBlock{types.NewTextBlock("final")})
	final.Seq = 30
	final.CreatedAt = 1730000000000

	messages := []chatMessageDTO{
		chatMessageDTOFromConversationMessage(final, "codex"),
		chatMessageDTOFromConversationMessage(early, "codex"),
		chatMessageDTOFromConversationMessage(activity, "codex"),
	}
	sort.SliceStable(messages, func(i, j int) bool {
		return chatMessageDTOLess(messages[i], messages[j])
	})

	gotTexts := []string{messages[0].Text, messages[1].Text, messages[2].Text}
	wantTexts := []string{"first", "activity", "final"}
	for i := range wantTexts {
		if gotTexts[i] != wantTexts[i] {
			t.Errorf("message[%d] text = %q, want %q (seq order: %d %d %d)", i, gotTexts[i], wantTexts[i], messages[0].Seq, messages[1].Seq, messages[2].Seq)
		}
	}
}
func TestChatMessageDTOAssignsOrderedElementTimestamps(t *testing.T) {
	createdAt := int64(1730000000123)
	assistant := types.NewAssistant([]types.ContentBlock{
		types.NewTextBlock("I'll inspect it."),
		types.NewToolUseBlock("toolu-ordered", "read_file", `{"path":"README.md"}`),
		types.NewTextBlock("The file is present."),
	})
	assistant.Seq = 2
	assistant.CreatedAt = createdAt

	sess := sessionpkg.New().WithWorkspaceRoot(t.TempDir())
	sess.SessionID = "ordered-elements-test"
	sess.Messages = []types.ConversationMessage{assistant}

	dtos := chatMessagesFromSessionWithBounds(sess, 0, 0)
	if len(dtos) != 1 {
		t.Fatalf("dto count = %d, want 1", len(dtos))
	}
	got := dtos[0]
	if len(got.Elements) != 3 {
		t.Fatalf("element count = %d, want 3", len(got.Elements))
	}
	wantTimes := []string{
		"2024-10-27T03:33:20.123Z",
		"2024-10-27T03:33:20.124Z",
		"2024-10-27T03:33:20.125Z",
	}
	for index, want := range wantTimes {
		if got.Elements[index].CreatedAt != want {
			t.Fatalf("element[%d].CreatedAt = %q, want %q", index, got.Elements[index].CreatedAt, want)
		}
	}
	if got.Elements[1].Tool == nil {
		t.Fatal("tool element has nil tool payload")
	}
	if got.Elements[1].Tool.CreatedAt != wantTimes[1] {
		t.Fatalf("tool element CreatedAt = %q, want %q", got.Elements[1].Tool.CreatedAt, wantTimes[1])
	}
}

func TestChatMessageDTOMergesToolResultIntoAssistantToolUse(t *testing.T) {
	assistant := types.NewAssistant([]types.ContentBlock{
		types.NewTextBlock("I'll inspect the files."),
		types.NewToolUseBlock("toolu-1", "bash", `{"command":"ls"}`),
	})
	assistant.Seq = 2
	toolResult := types.NewToolResult("toolu-1", "bash", "README.md\n", false)
	toolResult.Seq = 3

	sess := sessionpkg.New().WithWorkspaceRoot(t.TempDir())
	sess.SessionID = "tool-result-test"
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("list files"),
		assistant,
		toolResult,
	}

	dtos := chatMessagesFromSessionWithBounds(sess, 0, 0)
	if len(dtos) != 2 {
		t.Fatalf("dto count = %d, want 2 (tool result should hydrate onto assistant, not display separately)", len(dtos))
	}
	assistantDTO := dtos[1]
	if len(assistantDTO.Tools) != 1 {
		t.Fatalf("assistant tool count = %d, want 1", len(assistantDTO.Tools))
	}
	tool := assistantDTO.Tools[0]
	if tool.ID != "toolu-1" || tool.Name != "bash" {
		t.Fatalf("tool identity = (%q, %q), want (toolu-1, bash)", tool.ID, tool.Name)
	}
	if tool.Input != `{"command":"ls"}` {
		t.Fatalf("tool input = %q", tool.Input)
	}
	if tool.Output != "README.md\n" {
		t.Fatalf("tool output = %q, want persisted result output", tool.Output)
	}
	if tool.IsError {
		t.Fatal("tool IsError = true, want false")
	}
	if len(assistantDTO.Elements) != 2 {
		t.Fatalf("assistant element count = %d, want text + tool", len(assistantDTO.Elements))
	}
	if assistantDTO.Elements[1].Tool == nil {
		t.Fatal("tool element has nil tool payload")
	}
	if assistantDTO.Elements[1].Tool.Output != "README.md\n" {
		t.Fatalf("tool element output = %q, want persisted result output", assistantDTO.Elements[1].Tool.Output)
	}
}

func TestChatMessageDTORedactsPersistedSteerPromptFromUserHistory(t *testing.T) {
	user := types.NewUserBlocks([]types.ContentBlock{
		types.NewTextBlock("please fix the visible bug"),
		types.NewSteerPromptBlock("__SYSTEM_PROMPT_DYNAMIC_BOUNDARY__\ninternal workflow prompt must stay hidden"),
	})
	user.Seq = 1

	sess := sessionpkg.New().WithWorkspaceRoot(t.TempDir())
	sess.SessionID = "steer-prompt-redaction-test"
	sess.Messages = []types.ConversationMessage{user}

	dtos := chatMessagesFromSessionWithBounds(sess, 0, 0)
	if len(dtos) != 1 {
		t.Fatalf("dto count = %d, want 1", len(dtos))
	}
	if dtos[0].Text != "please fix the visible bug" {
		t.Fatalf("user text = %q, want only visible prompt", dtos[0].Text)
	}
	for _, element := range dtos[0].Elements {
		if element.Kind == "steer_prompt" || strings.Contains(element.Text, "__SYSTEM_PROMPT_DYNAMIC_BOUNDARY__") || strings.Contains(element.Text, "internal workflow prompt") {
			t.Fatalf("hidden steer prompt leaked in element: kind=%q text=%q", element.Kind, element.Text)
		}
	}
}

func TestChatMessageDTOOmitsSteerPromptOnlyUserMessage(t *testing.T) {
	user := types.NewUserBlocks([]types.ContentBlock{
		types.NewSteerPromptBlock("hidden attach workflow prompt"),
	})
	user.Seq = 1

	sess := sessionpkg.New().WithWorkspaceRoot(t.TempDir())
	sess.SessionID = "steer-prompt-only-redaction-test"
	sess.Messages = []types.ConversationMessage{user}

	dtos := chatMessagesFromSessionWithBounds(sess, 0, 0)
	if len(dtos) != 0 {
		t.Fatalf("dto count = %d, want 0 hidden-only messages: %#v", len(dtos), dtos)
	}
}
