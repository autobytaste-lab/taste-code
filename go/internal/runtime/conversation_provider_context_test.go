// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Provider-context projection and compaction tests.
package runtime

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestMessagesForProviderContextCompactsWithoutMutatingSessionMessages verifies the behavior
// covered by messages for provider context compacts without mutating session messages.
func TestMessagesForProviderContextCompactsWithoutMutatingSessionMessages(t *testing.T) {
	longToolOutput := strings.Repeat("tool-line\n", defaultToolResultContextBudgetTokens*5)
	longUserText := "USER-HEAD\n" + strings.Repeat("user-middle\n", defaultTextContextBudgetTokens*5) + "\nUSER-TAIL"
	longToolInput := `{"path":"/tmp/large.txt","old_string":"` + strings.Repeat("OLD", writeToolInputContextBudgetTokens*3) + `","new_string":"` + strings.Repeat("NEW", writeToolInputContextBudgetTokens*3) + `"}`
	messages := []types.ConversationMessage{
		types.NewUserText(longUserText),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_1", "edit_file", longToolInput)}),
		types.NewToolResult("toolu_1", "grep_search", longToolOutput, false),
	}

	projected, changed := messagesForProviderContext(messages)
	if !changed {
		t.Fatal("messagesForProviderContext changed = false, want true")
	}
	if len(projected) != len(messages) {
		t.Fatalf("projected messages = %d, want %d", len(projected), len(messages))
	}
	if got := messages[0].Blocks[0].Text; got != longUserText {
		t.Fatal("original user text was mutated")
	}
	if got := messages[1].Blocks[0].ToolInput; got != longToolInput {
		t.Fatal("original tool input was mutated")
	}
	if got := messages[2].Blocks[0].Output; got != longToolOutput {
		t.Fatal("original tool output was mutated")
	}
	if got := projected[0].Blocks[0].Text; !strings.Contains(got, "[message text compacted for provider context]") || !strings.Contains(got, "USER-HEAD") || !strings.Contains(got, "USER-TAIL") {
		t.Fatalf("projected user text missing compaction markers/head/tail: %q", got[:min(len(got), 500)])
	}
	if got := projected[1].Blocks[0].ToolInput; !strings.Contains(got, "_compacted_for_provider_context") || !strings.Contains(got, "tool input compacted for provider context") {
		t.Fatalf("projected tool input missing compaction marker: %q", got[:min(len(got), 500)])
	}
	if got := projected[2].Blocks[0].Output; !strings.Contains(got, "[tool output compacted for provider context]") || !strings.Contains(got, "grep_search") {
		t.Fatalf("projected tool output missing compaction marker/tool: %q", got[:min(len(got), 500)])
	}
	if len(projected[0].Blocks[0].Text) >= len(longUserText) {
		t.Fatalf("projected user text length = %d, want less than %d", len(projected[0].Blocks[0].Text), len(longUserText))
	}
	if len(projected[1].Blocks[0].ToolInput) >= len(longToolInput) {
		t.Fatalf("projected tool input length = %d, want less than %d", len(projected[1].Blocks[0].ToolInput), len(longToolInput))
	}
	if len(projected[2].Blocks[0].Output) >= len(longToolOutput) {
		t.Fatalf("projected tool output length = %d, want less than %d", len(projected[2].Blocks[0].Output), len(longToolOutput))
	}
}

// TestMessagesForProviderContextReturnsOriginalWhenWithinBudget verifies the behavior covered
// by messages for provider context returns original when within budget.
func TestMessagesForProviderContextReturnsOriginalWhenWithinBudget(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText("small request"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("small answer")}),
	}
	projected, changed := messagesForProviderContext(messages)
	if changed {
		t.Fatal("messagesForProviderContext changed = true, want false")
	}
	if len(projected) != len(messages) || projected[0].TextContent() != "small request" || projected[1].TextContent() != "small answer" {
		t.Fatalf("unexpected projected messages: %#v", projected)
	}
}

// TestCompactToolResultMessageEnforcesSerializedByteBudget verifies many individually
// small tool-result blocks are globally capped before they are persisted into provider
// context for the next turn.
func TestCompactToolResultMessageEnforcesSerializedByteBudget(t *testing.T) {
	blocks := make([]types.ContentBlock, 0, 40)
	for i := 0; i < 40; i++ {
		blocks = append(blocks, types.NewToolResultBlock(
			fmt.Sprintf("toolu_%02d", i),
			"team_get",
			fmt.Sprintf("RESULT-%02d-HEAD\n%s\nRESULT-%02d-TAIL", i, strings.Repeat("payload ", 900), i),
			false,
		))
	}
	msg := types.ConversationMessage{Role: types.MessageRoleTool, Blocks: blocks}
	original, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal original: %v", err)
	}
	if len(original) <= defaultToolResultSerializedMaxBytes {
		t.Fatalf("test setup original bytes = %d, want > %d", len(original), defaultToolResultSerializedMaxBytes)
	}

	compacted, changed := compactToolResultMessageForContext(msg)
	if !changed {
		t.Fatal("compactToolResultMessageForContext changed = false, want true")
	}
	data, err := json.Marshal(compacted)
	if err != nil {
		t.Fatalf("marshal compacted: %v", err)
	}
	if len(data) > defaultToolResultSerializedMaxBytes {
		t.Fatalf("compacted bytes = %d, want <= %d", len(data), defaultToolResultSerializedMaxBytes)
	}
	if got := msg.Blocks[0].Output; !strings.Contains(got, "RESULT-00-HEAD") || strings.Contains(got, "serialized context budget") {
		t.Fatalf("original message mutated: %q", got[:min(len(got), 200)])
	}
	foundMarker := false
	for _, block := range compacted.Blocks {
		if strings.Contains(block.Output, "serialized context budget") {
			foundMarker = true
			break
		}
	}
	if !foundMarker {
		t.Fatalf("compacted outputs missing serialized budget marker")
	}
}

// TestProjectMessagesForProviderContextAdaptivelyCompactsRecentReadFile verifies recent
// read_file output can shrink below the normal fixed file budget when the provider window is
// small and there is no older history to summarize away.
func TestProjectMessagesForProviderContextAdaptivelyCompactsRecentReadFile(t *testing.T) {
	largeOutput := "READ-HEAD\n" + strings.Repeat("read-middle\n", fileToolResultContextBudgetTokens*4) + "\nREAD-TAIL"
	messages := []types.ConversationMessage{
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_read", "read_file", `{"path":"large.txt"}`)}),
		types.NewToolResult("toolu_read", "read_file", largeOutput, false),
	}
	estimate := providerContextTestEstimate

	projected, changed := projectMessagesForProviderContext(messages, 1500, estimate)
	if !changed {
		t.Fatal("projectMessagesForProviderContext changed = false, want adaptive compaction")
	}
	if got := estimate(projected); got > 1500 {
		t.Fatalf("projected estimate = %d, want <= 1500", got)
	}
	if got := messages[1].ToolResults()[0].Output; got != largeOutput {
		t.Fatal("original read_file tool result was mutated")
	}
	output := projected[1].ToolResults()[0].Output
	if !strings.Contains(output, "[tool output compacted for provider context]") || !strings.Contains(output, "read_file") {
		t.Fatalf("projected read_file output missing compaction marker/tool: %q", output[:min(len(output), 500)])
	}
	if len(output) >= fileToolResultContextBudgetTokens*4 {
		t.Fatalf("projected read_file output length = %d, want below fixed file budget chars", len(output))
	}
}

// TestProjectMessagesForProviderContextAdaptivelyCompactsRecentSearchResult verifies search
// tool output can shrink below the normal fixed search budget before the next provider call.
func TestProjectMessagesForProviderContextAdaptivelyCompactsRecentSearchResult(t *testing.T) {
	largeOutput := "SEARCH-HEAD\n" + strings.Repeat("match line with context\n", searchToolResultContextBudgetTokens*4) + "\nSEARCH-TAIL"
	messages := []types.ConversationMessage{
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_search", "grep_search", `{"pattern":"foo","output_mode":"implementation"}`)}),
		types.NewToolResult("toolu_search", "grep_search", largeOutput, false),
	}
	estimate := providerContextTestEstimate

	projected, changed := projectMessagesForProviderContext(messages, 1200, estimate)
	if !changed {
		t.Fatal("projectMessagesForProviderContext changed = false, want adaptive compaction")
	}
	if got := estimate(projected); got > 1200 {
		t.Fatalf("projected estimate = %d, want <= 1200", got)
	}
	output := projected[1].ToolResults()[0].Output
	if !strings.Contains(output, "[tool output compacted for provider context]") || !strings.Contains(output, "grep_search") {
		t.Fatalf("projected search output missing compaction marker/tool: %q", output[:min(len(output), 500)])
	}
	if len(output) >= searchToolResultContextBudgetTokens*4 {
		t.Fatalf("projected search output length = %d, want below fixed search budget chars", len(output))
	}
}

// TestProjectMessagesForProviderContextReducesLongHistoryUnderBudget verifies the behavior
// covered by project messages for provider context reduces long history under budget.
func TestProjectMessagesForProviderContextReducesLongHistoryUnderBudget(t *testing.T) {
	var messages []types.ConversationMessage
	for i := 0; i < 18; i++ {
		messages = append(messages,
			types.NewUserText(fmt.Sprintf("older request %02d %s", i, strings.Repeat("context ", 80))),
			types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("older answer %02d %s", i, strings.Repeat("details ", 80)))}),
		)
	}
	messages = append(messages,
		types.NewUserText("recent request one"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("recent answer one")}),
		types.NewUserText("newest user request must stay verbatim"),
	)
	estimate := func(ms []types.ConversationMessage) int {
		total := 0
		for _, msg := range ms {
			total += len(msg.TextContent()) / 4
			for _, block := range msg.Blocks {
				total += len(block.Output) / 4
				total += len(block.ToolInput) / 4
			}
		}
		return total
	}

	projected, changed := projectMessagesForProviderContext(messages, 650, estimate)
	if !changed {
		t.Fatal("projectMessagesForProviderContext changed = false, want true")
	}
	if got := estimate(projected); got > 650 {
		t.Fatalf("projected estimate = %d, want <= 650", got)
	}
	if len(projected) >= len(messages) {
		t.Fatalf("projected messages = %d, want fewer than %d", len(projected), len(messages))
	}
	if projected[0].Role != types.MessageRoleSystem || !strings.Contains(projected[0].TextContent(), "bounded summary") || !strings.Contains(projected[0].TextContent(), "older request") {
		t.Fatalf("first projected message should be provider summary, got %#v", projected[0])
	}
	if got := projected[len(projected)-1].TextContent(); got != "newest user request must stay verbatim" {
		t.Fatalf("latest user text = %q, want verbatim newest request", got)
	}
	if got := messages[len(messages)-1].TextContent(); got != "newest user request must stay verbatim" {
		t.Fatal("original messages were mutated")
	}
}

// TestProjectMessagesForProviderContextKeepsRecentToolPairTogether verifies the behavior
// covered by project messages for provider context keeps recent tool pair together.
func TestProjectMessagesForProviderContextKeepsRecentToolPairTogether(t *testing.T) {
	var messages []types.ConversationMessage
	for i := 0; i < 12; i++ {
		messages = append(messages, types.NewUserText(fmt.Sprintf("old task %d %s", i, strings.Repeat("history ", 40))))
	}
	messages = append(messages,
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_recent", "read_file", `{"path":"README.md"}`)}),
		types.NewToolResult("toolu_recent", "read_file", "recent file output", false),
		types.NewUserText("continue after tool"),
	)
	estimate := func(ms []types.ConversationMessage) int {
		return len(ms) * 100
	}

	projected, changed := projectMessagesForProviderContext(messages, 1000, estimate)
	if !changed {
		t.Fatal("projectMessagesForProviderContext changed = false, want true")
	}
	foundUse := false
	foundResult := false
	for _, msg := range projected {
		for _, block := range msg.Blocks {
			if block.Type == "tool_use" && block.ToolUseID == "toolu_recent" {
				foundUse = true
			}
			if block.Type == "tool_result" && block.ToolUseID == "toolu_recent" {
				foundResult = true
			}
		}
	}
	if !foundUse || !foundResult {
		t.Fatalf("recent tool pair not preserved together: foundUse=%v foundResult=%v projected=%#v", foundUse, foundResult, projected)
	}
	for i, msg := range projected {
		if i > 0 && startsWithToolResult(msg) && !messageHasToolUse(projected[i-1]) {
			t.Fatalf("projected message %d starts with orphan tool result: %#v", i, msg)
		}
	}
}

func TestProjectMessagesForProviderContextPreservesLatestUserQuery(t *testing.T) {
	var messages []types.ConversationMessage
	for i := 0; i < 12; i++ {
		messages = append(messages,
			types.NewUserText(fmt.Sprintf("old request %02d", i)),
			types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old answer %02d", i))}),
		)
	}
	latestUserText := "latest user request must remain a user message"
	messages = append(messages,
		types.NewUserText(latestUserText),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_recent", "read_file", `{"path":"README.md"}`)}),
		types.NewToolResult("toolu_recent", "read_file", "recent file output", false),
	)
	estimate := func(ms []types.ConversationMessage) int {
		return len(ms) * 100
	}

	projected, changed := projectMessagesForProviderContext(messages, 250, estimate)
	if !changed {
		t.Fatal("projectMessagesForProviderContext changed = false, want true")
	}
	foundLatestUser := false
	for _, msg := range projected {
		if msg.Role == types.MessageRoleUser && msg.TextContent() == latestUserText {
			foundLatestUser = true
			break
		}
	}
	if !foundLatestUser {
		t.Fatalf("projected messages dropped latest user query: %#v", projected)
	}
	if got := messages[len(messages)-3].TextContent(); got != latestUserText {
		t.Fatal("original latest user message was mutated")
	}
}

func providerContextTestEstimate(messages []types.ConversationMessage) int {
	total := 0
	for _, msg := range messages {
		total += len(msg.TextContent()) / 4
		for _, block := range msg.Blocks {
			total += len(block.Output) / 4
			total += len(block.ToolInput) / 4
		}
	}
	return total
}
