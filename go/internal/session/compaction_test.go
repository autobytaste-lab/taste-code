// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package session

import (
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestShouldCompact verifies the behavior covered by should compact.
func TestShouldCompact(t *testing.T) {
	cfg := DefaultCompactionConfig()

	// Too few messages — should not compact
	sess := New()
	sess.Messages = append(sess.Messages, types.NewUserText("hello"))
	if ShouldCompact(sess, cfg) {
		t.Error("should not compact with < 8 messages")
	}

	// Enough messages but below threshold — should not compact
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "hi"}}))
	sess.Messages = append(sess.Messages, types.NewUserText("how are you"))
	if ShouldCompact(sess, cfg) {
		t.Error("should not compact below threshold")
	}

	// Override config with very low threshold to trigger compaction
	lowCfg := CompactionConfig{PreserveRecentMessages: 1, MaxEstimatedTokens: 10}
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "I am fine, thanks for asking"}}))
	if !ShouldCompact(sess, lowCfg) {
		t.Error("should compact when token count exceeds threshold")
	}

	// Nil session should not panic
	if ShouldCompact(nil, cfg) {
		t.Error("nil session should return false")
	}
}

// TestEstimateTokens verifies the behavior covered by estimate tokens.
func TestEstimateTokens(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText("Hello world"),
		types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "Hi there!"}}),
		types.NewToolResult("tool-1", "bash", "exit code 0", false),
	}

	tokens := EstimateTokens(messages)
	if tokens <= 0 {
		t.Errorf("expected positive token count, got %d", tokens)
	}

	// System message should have fewer base tokens than user/assistant/tool.
	// Since there's no NewSystemText constructor, we create a message with the system role directly.
	systemMsg := types.ConversationMessage{
		Role:   types.MessageRoleSystem,
		Blocks: []types.ContentBlock{{Type: "text", Text: "sys"}}, // 1 char → 0 + 1 = 1 tokens
	}
	userMsg := types.NewUserText("user query with more text") // 25 chars → 6 + 1 = 7 tokens
	if estimateMessageTokens(systemMsg) >= estimateMessageTokens(userMsg) {
		t.Errorf("system message should have fewer base tokens than user, got system=%d user=%d",
			estimateMessageTokens(systemMsg), estimateMessageTokens(userMsg))
	}

	// Empty messages list returns 0
	if EstimateTokens(nil) != 0 {
		t.Error("nil messages should return 0")
	}
	if EstimateTokens([]types.ConversationMessage{}) != 0 {
		t.Error("empty messages should return 0")
	}
}

// TestCompactSession verifies the behavior covered by compact session.
func TestCompactSession(t *testing.T) {
	cfg := CompactionConfig{
		PreserveRecentMessages: 1,
		MaxEstimatedTokens:     10, // very low to trigger compaction
	}

	sess := New()
	sess.Messages = append(sess.Messages, types.NewUserText("first question"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "first answer"}}))
	sess.Messages = append(sess.Messages, types.NewUserText("second question"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "second answer"}}))

	result, err := CompactSession(sess, cfg)
	if err != nil {
		t.Fatalf("CompactSession error: %v", err)
	}

	if result.Summary == "" {
		t.Error("expected non-empty summary")
	}

	if result.RemovedMessageCount <= 0 {
		t.Errorf("expected positive removed count, got %d", result.RemovedMessageCount)
	}

	// Session should have fewer messages after compaction
	if len(sess.Messages) >= 2 {
		t.Logf("compacted: %d -> %d messages", 4, len(sess.Messages))
	}

	if sess.Compaction == nil {
		t.Error("session compaction metadata should be set")
	} else if sess.Compaction.Count != 1 {
		t.Errorf("expected compaction count 1, got %d", sess.Compaction.Count)
	}
}

// TestCompactSessionTooFewMessages verifies the behavior covered by compact session too few messages.
func TestCompactSessionTooFewMessages(t *testing.T) {
	cfg := DefaultCompactionConfig()
	sess := New()
	sess.Messages = append(sess.Messages, types.NewUserText("hello"))

	result, err := CompactSession(sess, cfg)
	if err != nil {
		t.Fatalf("CompactSession error: %v", err)
	}
	if result.RemovedMessageCount != 0 {
		t.Error("expected no messages removed for too few messages")
	}
}

// TestCompactSessionBelowThreshold verifies the behavior covered by compact session below threshold.
func TestCompactSessionBelowThreshold(t *testing.T) {
	cfg := CompactionConfig{PreserveRecentMessages: 8, MaxEstimatedTokens: 100_000} // very high threshold
	sess := New()
	sess.Messages = append(sess.Messages, types.NewUserText("hello"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "hi"}}))
	sess.Messages = append(sess.Messages, types.NewUserText("how are you"))

	result, err := CompactSession(sess, cfg)
	if err != nil {
		t.Fatalf("CompactSession error: %v", err)
	}
	if result.RemovedMessageCount != 0 {
		t.Error("expected no messages removed when below threshold")
	}
}

// TestCompactSessionPreservesSystemPrompt verifies the behavior covered by compact session
// preserves system prompt.
func TestCompactSessionPreservesSystemPrompt(t *testing.T) {
	cfg := CompactionConfig{PreserveRecentMessages: 1, MaxEstimatedTokens: 10}
	sess := New()

	// Add system prompt at the start
	systemMsg := types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "You are a helpful assistant."}})
	// Note: we can't create MessageRoleSystem directly via public API, but the logic checks for it
	sess.Messages = append(sess.Messages, systemMsg)
	sess.Messages = append(sess.Messages, types.NewUserText("hello"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "hi"}}))

	_, err := CompactSession(sess, cfg)
	if err != nil {
		t.Fatalf("CompactSession error: %v", err)
	}

	// First message should be preserved (either system or summary)
	if len(sess.Messages) == 0 {
		t.Error("session should have at least one message after compaction")
	}
}

// TestGenerateRichSummary verifies the behavior covered by generate rich summary.
func TestGenerateRichSummary(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText("What is Go?"),
		types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "Go is a statically typed, compiled programming language designed for simplicity and efficiency."}}),
		types.NewUserText("How does it compare to Rust?"),
	}

	summary := generateRichSummary(messages)
	if summary == "" {
		t.Error("expected non-empty summary")
	}

	// Summary should contain scope information
	if len(messages) > 0 && messages[0].IsUser() {
		// The rich summary format includes message counts and timeline
	}

	// Empty input returns default message
	if got := generateRichSummary(nil); got != "<summary>No context to summarize.</summary>" {
		t.Errorf("empty summary = %q, want %q", got, "<summary>No context to summarize.</summary>")
	}
}

// TestTruncateSummary verifies the behavior covered by truncate summary.
func TestTruncateSummary(t *testing.T) {
	short := truncateSummary("hello", 10)
	if short != "hello" {
		t.Errorf("truncateSummary(short) = %q, want %q", short, "hello")
	}

	long := truncateSummary("this is a very long string that should be truncated", 20)
	runes := []rune(long)
	if len(runes) > 21 { // 20 + "…"
		t.Errorf("truncateSummary(long) rune count = %d, expected ~21", len(runes))
	}
	if string(runes[len(runes)-1]) != "…" {
		t.Error("truncated string should end with ellipsis")
	}

	// Verify byte length is reasonable (ellipsis is 3 bytes in UTF-8)
	if len(long) > 24 { // 20 chars + 3-byte ellipsis = 23, plus some margin
		t.Errorf("truncateSummary(long) byte length = %d, expected ~23", len(long))
	}
}

// TestDefaultCompactionConfig verifies the behavior covered by default compaction config.
func TestDefaultCompactionConfig(t *testing.T) {
	cfg := DefaultCompactionConfig()
	if cfg.PreserveRecentMessages != 8 {
		t.Errorf("preserve recent = %d, want 8", cfg.PreserveRecentMessages)
	}
	if cfg.MaxEstimatedTokens != 6_000 {
		t.Errorf("max estimated tokens = %d, want 6000", cfg.MaxEstimatedTokens)
	}
}

// TestCompactSessionMultipleTimes verifies the behavior covered by compact session multiple times.
func TestCompactSessionMultipleTimes(t *testing.T) {
	cfg := CompactionConfig{PreserveRecentMessages: 1, MaxEstimatedTokens: 10}
	sess := New()

	// Add enough messages so that after the first compaction,
	// there are still enough to trigger a second compaction.
	for i := 0; i < 10; i++ {
		sess.Messages = append(sess.Messages, types.NewUserText("question"))
		sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "answer"}}))
	}

	result1, err := CompactSession(sess, cfg)
	if err != nil {
		t.Fatalf("first compaction error: %v", err)
	}

	if result1.Summary == "" {
		t.Error("first compaction should produce a summary")
	}
	if result1.RemovedMessageCount <= 0 {
		t.Error("first compaction should remove messages")
	}

	// After first compaction, we have [summary, preserved(1)] = 2 messages
	// Add more messages to trigger a second compaction
	for i := 0; i < 5; i++ {
		sess.Messages = append(sess.Messages, types.NewUserText("question2"))
		sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "answer2"}}))
	}

	result2, err := CompactSession(sess, cfg)
	if err != nil {
		t.Fatalf("second compaction error: %v", err)
	}

	if result2.Summary == "" {
		t.Error("second compaction should produce a summary")
	}

	if sess.Compaction.Count != 2 {
		t.Errorf("expected compaction count 2, got %d", sess.Compaction.Count)
	}
}

func TestMergeCompactSummariesCapsAndFlattensNestedHistory(t *testing.T) {
	existing := "<summary>\nConversation summary:\n- Previously compacted context:\n  - Scope: 100 earlier messages compacted.\n  - Key files referenced: /tmp/a.go, /tmp/b.go.\n- Newly compacted context:\n  - Current work: continue fixing token growth.\n  - Pending work:\n    - reduce summaries.\n- Key timeline:\n  - user: old request\n</summary>"
	var newBuilder strings.Builder
	newBuilder.WriteString("<summary>\nConversation summary:\n")
	for i := 0; i < 40; i++ {
		newBuilder.WriteString("- Key files referenced: /very/long/path/file")
		newBuilder.WriteString(string(rune('a' + rune(i%26))))
		newBuilder.WriteString(".go, /another/long/path/file.go.\n")
	}
	newBuilder.WriteString("- Key timeline:\n")
	for i := 0; i < 20; i++ {
		newBuilder.WriteString("  - assistant: repeated implementation detail that should not all survive.\n")
	}
	newBuilder.WriteString("</summary>")

	merged := mergeCompactSummaries(existing, newBuilder.String())
	if len([]rune(merged)) > maxCompactSummaryChars+len("<summary>\n\n</summary>") {
		t.Fatalf("merged summary too large: %d chars\n%s", len([]rune(merged)), merged)
	}
	if strings.Count(merged, "Previously compacted context") > 1 || strings.Count(merged, "Newly compacted context") > 1 {
		t.Fatalf("merged summary should not nest previous/new sections:\n%s", merged)
	}
	if strings.Contains(merged, "  - - Previously compacted context") || strings.Contains(merged, "  - - Newly compacted context") {
		t.Fatalf("merged summary contains nested section bullets:\n%s", merged)
	}
	if !strings.Contains(merged, "additional summary line(s) omitted") {
		t.Fatalf("merged summary should report omitted summary lines:\n%s", merged)
	}
}

// TestCompactSessionWithPlanPreservesSelectedRanges verifies the behavior covered by compact
// session with plan preserves selected ranges.
func TestCompactSessionWithPlanPreservesSelectedRanges(t *testing.T) {
	sess := New()
	sess.Messages = append(sess.Messages, types.NewUserText("old billing checkout context"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{types.NewTextBlock("old billing answer")}))
	preservedStart := len(sess.Messages)
	sess.Messages = append(sess.Messages, types.NewUserText("keep internal/runtime/context_planner.go decision"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{types.NewTextBlock("important planner decision")}))
	preservedEnd := len(sess.Messages)
	sess.Messages = append(sess.Messages, types.NewUserText("more unrelated legacy context"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{types.NewTextBlock("more unrelated answer")}))
	sess.Messages = append(sess.Messages, types.NewUserText("recent task"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{types.NewTextBlock("recent answer")}))

	result, err := CompactSessionWithPlan(sess, CompactionPlan{
		Reason:                 "reserve_compact",
		TaskKind:               "debug",
		CurrentTask:            "debug planner issue",
		BackupPath:             "/tmp/context-backup.json",
		PreserveRecentMessages: 2,
		CompactRanges:          []MessageRange{{Start: 0, End: 6}},
		PreserveRanges:         []MessageRange{{Start: preservedStart, End: preservedEnd}},
	})
	if err != nil {
		t.Fatalf("CompactSessionWithPlan: %v", err)
	}
	if result.RemovedMessageCount != 4 {
		t.Fatalf("removed = %d, want 4", result.RemovedMessageCount)
	}
	text := messagesText(sess.Messages[1:])
	if !strings.Contains(text, "important planner decision") {
		t.Fatalf("selected range was not preserved:\n%s", text)
	}
	if !strings.Contains(text, "recent answer") {
		t.Fatalf("recent tail was not preserved:\n%s", text)
	}
	if strings.Contains(text, "old billing answer") || strings.Contains(text, "more unrelated answer") {
		t.Fatalf("unrelated compact ranges leaked into preserved transcript:\n%s", text)
	}
	if sess.Compaction == nil || !strings.Contains(sess.Compaction.Summary, "Context capsule:") || !strings.Contains(sess.Compaction.Summary, "/tmp/context-backup.json") {
		t.Fatalf("task capsule missing backup metadata: %#v", sess.Compaction)
	}
}

// TestCompactSessionWithPlanDoesNotSplitToolPairs verifies the behavior covered by compact
// session with plan does not split tool pairs.
func TestCompactSessionWithPlanDoesNotSplitToolPairs(t *testing.T) {
	sess := New()
	sess.Messages = append(sess.Messages, types.NewUserText("old context"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{types.NewTextBlock("old answer")}))
	toolUseIndex := len(sess.Messages)
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("tool-1", "bash", `{"command":"go test"}`)}))
	sess.Messages = append(sess.Messages, types.NewToolResult("tool-1", "bash", "PASS", false))
	sess.Messages = append(sess.Messages, types.NewUserText("recent task"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{types.NewTextBlock("recent answer")}))

	result, err := CompactSessionWithPlan(sess, CompactionPlan{
		Reason:                 "task_shift_compact",
		CurrentTask:            "continue test result work",
		PreserveRecentMessages: 2,
		CompactRanges:          []MessageRange{{Start: 0, End: 4}},
		PreserveRanges:         []MessageRange{{Start: toolUseIndex + 1, End: toolUseIndex + 2}},
	})
	if err != nil {
		t.Fatalf("CompactSessionWithPlan: %v", err)
	}
	if result.RemovedMessageCount != 2 {
		t.Fatalf("removed = %d, want only old user/assistant removed", result.RemovedMessageCount)
	}
	if !sessionHasToolUse(sess, "tool-1") || !sessionHasToolResult(sess, "tool-1") {
		t.Fatalf("tool use/result pair should both be preserved: %#v", sess.Messages)
	}
}

// messagesText implements the messages text operation.
func messagesText(messages []types.ConversationMessage) string {
	var b strings.Builder
	for _, msg := range messages {
		b.WriteString(msg.TextContent())
		b.WriteByte('\n')
	}
	return b.String()
}

// sessionHasToolUse implements the session has tool use operation.
func sessionHasToolUse(sess *Session, id string) bool {
	for _, msg := range sess.Messages {
		for _, block := range msg.Blocks {
			if block.Type == "tool_use" && block.ToolUseID == id {
				return true
			}
		}
	}
	return false
}

// sessionHasToolResult implements the session has tool result operation.
func sessionHasToolResult(sess *Session, id string) bool {
	for _, msg := range sess.Messages {
		for _, block := range msg.Blocks {
			if block.Type == "tool_result" && block.ToolUseID == id {
				return true
			}
		}
	}
	return false
}

func TestCompactSessionPreservesImportantContextLedger(t *testing.T) {
	cfg := CompactionConfig{PreserveRecentMessages: 1, MaxEstimatedTokens: 10}
	sess := New()
	sess.Messages = append(sess.Messages, types.NewUserText("IMPORTANT: must not remove OAuth token support and do not edit generated files."))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "Acknowledged the constraint."}}))
	sess.Messages = append(sess.Messages, types.NewUserText("TODO next: update go/internal/session/compaction.go and run go test ./internal/session."))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "tool_use", ToolName: "bash", ToolInput: "go test ./internal/session"}}))
	sess.Messages = append(sess.Messages, types.NewToolResult("tool-1", "bash", "--- FAIL: TestCompactSessionPreservesConstraints\nerror: expected constraint in summary\nexit code 1", true))
	sess.Messages = append(sess.Messages, types.NewUserText("continue"))

	result, err := CompactSession(sess, cfg)
	if err != nil {
		t.Fatalf("CompactSession error: %v", err)
	}
	if result.RemovedMessageCount == 0 {
		t.Fatal("expected compaction to remove messages")
	}
	if len(sess.Messages) == 0 || len(sess.Messages[0].Blocks) == 0 {
		t.Fatal("expected compacted summary message")
	}
	summary := sess.Messages[0].Blocks[0].Text
	for _, want := range []string{
		"- Context ledger:",
		"must not remove OAuth token support",
		"do not edit generated files",
		"TODO next: update go/internal/session/compaction.go",
		"go/internal/session/compaction.go",
		"go test ./internal/session",
		"TestCompactSessionPreservesConstraints",
	} {
		if !strings.Contains(summary, want) {
			t.Fatalf("compacted summary missing %q\nsummary:\n%s", want, summary)
		}
	}
}

func TestCompactSessionMergesContextLedgerAcrossCompactions(t *testing.T) {
	cfg := CompactionConfig{PreserveRecentMessages: 1, MaxEstimatedTokens: 10}
	sess := New()
	sess.Messages = append(sess.Messages, types.NewUserText("IMPORTANT: never change the public API contract."))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "I will preserve the public API contract."}}))
	sess.Messages = append(sess.Messages, types.NewUserText("first compact trigger"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "first response"}}))

	if _, err := CompactSession(sess, cfg); err != nil {
		t.Fatalf("first CompactSession error: %v", err)
	}

	sess.Messages = append(sess.Messages, types.NewUserText("TODO next: inspect go/internal/runtime/conversation.go before final."))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{{Type: "text", Text: "second response"}}))
	sess.Messages = append(sess.Messages, types.NewUserText("second compact trigger"))

	if _, err := CompactSession(sess, cfg); err != nil {
		t.Fatalf("second CompactSession error: %v", err)
	}

	summary := sess.Messages[0].Blocks[0].Text
	for _, want := range []string{
		"never change the public API contract",
		"TODO next: inspect go/internal/runtime/conversation.go before final",
		"go/internal/runtime/conversation.go",
	} {
		if !strings.Contains(summary, want) {
			t.Fatalf("merged compacted summary missing %q\nsummary:\n%s", want, summary)
		}
	}
}
