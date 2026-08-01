// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Core conversation RunTurn, persistence, prompt, and tool-advertisement tests.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestRunTurnPreservesFirstTextDelta verifies the behavior covered by run turn preserves first
// text delta.
func TestRunTurnPreservesFirstTextDelta(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		wantMaxTokens := float64(api.MaxTokensForModel("claude-sonnet-4-20250514"))
		if body["max_tokens"] != wantMaxTokens {
			t.Fatalf("max_tokens = %v, want %.0f", body["max_tokens"], wantMaxTokens)
		}
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":" world"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL))

	summary, err := rt.RunTurn(context.Background(), "say hello")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}

	if summary.Iterations != 1 {
		t.Fatalf("iterations = %d; want 1", summary.Iterations)
	}
	if len(summary.AssistantMessages) != 1 {
		t.Fatalf("assistant messages = %d; want 1", len(summary.AssistantMessages))
	}
	if got := summary.AssistantMessages[0].TextContent(); got != "Hello world" {
		t.Fatalf("assistant text = %q; want first delta preserved", got)
	}
	if len(sess.Messages) != 2 {
		t.Fatalf("session messages = %d; want user + assistant", len(sess.Messages))
	}
	if got := sess.Messages[1].TextContent(); got != "Hello world" {
		t.Fatalf("persisted assistant text = %q; want Hello world", got)
	}
}

// TestRunTurnVLLMContinuesAfterReasoningOnlyBlock verifies that a local vLLM stream that
// closes after a thinking/reasoning block is not treated as a completed turn when there is no
// visible answer or tool call yet.
func TestRunTurnVLLMContinuesAfterReasoningOnlyBlock(t *testing.T) {
	var requests atomic.Int32
	secondRequestMessages := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idx := requests.Add(1)
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if idx == 1 {
			writeSSE(t, w,
				`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}`,
				`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"reasoning_content":"I need to inspect the project before answering."},"finish_reason":null}]}`,
				`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
				`[DONE]`,
			)
			return
		}
		if idx == 2 {
			encoded, _ := json.Marshal(body["messages"])
			secondRequestMessages <- string(encoded)
			writeSSE(t, w,
				`{"id":"chatcmpl-2","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}`,
				`{"id":"chatcmpl-2","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"content":"Here is the visible answer."},"finish_reason":null}]}`,
				`{"id":"chatcmpl-2","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
				`[DONE]`,
			)
			return
		}
		t.Fatalf("unexpected provider request %d", idx)
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess, newVLLMChatConversationTestClientWithCompactWindow(t, server.URL, 32_000), WithMaxIterations(3))

	summary, err := rt.RunTurn(context.Background(), "fix the vLLM turn loop")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("provider requests = %d; want reasoning-only continuation request", got)
	}
	if summary.Iterations != 2 {
		t.Fatalf("iterations = %d; want 2", summary.Iterations)
	}
	if len(summary.AssistantMessages) != 2 {
		t.Fatalf("assistant messages = %d; want reasoning-only + visible answer", len(summary.AssistantMessages))
	}
	if got := summary.AssistantMessages[1].TextContent(); got != "Here is the visible answer." {
		t.Fatalf("final assistant text = %q", got)
	}
	select {
	case messages := <-secondRequestMessages:
		if !strings.Contains(messages, "ended after an internal thinking/reasoning block") {
			t.Fatalf("second request missing reasoning-only continuation prompt: %s", messages)
		}
	case <-time.After(time.Second):
		t.Fatal("missing second provider request payload")
	}
}

func TestRunTurnAssignsOneBasedSeqAndMessageTimestamps(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"done"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL))

	if _, err := rt.RunTurn(context.Background(), "first prompt"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if len(sess.Messages) != 2 {
		t.Fatalf("session messages = %d; want 2", len(sess.Messages))
	}
	if sess.Messages[0].Seq != 1 || sess.Messages[1].Seq != 2 {
		t.Fatalf("message seqs = %d/%d; want 1/2", sess.Messages[0].Seq, sess.Messages[1].Seq)
	}
	if sess.Messages[0].CreatedAt == 0 || sess.Messages[1].CreatedAt == 0 {
		t.Fatalf("message timestamps = %d/%d; want non-zero", sess.Messages[0].CreatedAt, sess.Messages[1].CreatedAt)
	}
}

// TestRunTurnAutoContinuesProgressOnlyLocalChatAfterSessionAutoCompaction verifies the
// behavior covered by run turn auto continues progress only local chat after session auto
// compaction.
func TestRunTurnAutoContinuesProgressOnlyLocalChatAfterSessionAutoCompaction(t *testing.T) {
	t.Setenv(llmContextCapsulesEnvVar, "0")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idx := requests.Add(1)
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if idx == 1 {
			encoded, _ := json.Marshal(body["messages"])
			encodedText := string(encoded)
			if !strings.Contains(encodedText, "This session is being continued from a previous conversation that ran out of context") &&
				!strings.Contains(encodedText, "This provider request is using a bounded summary for older conversation messages") &&
				!strings.Contains(encodedText, "[message text compacted for provider context]") {
				t.Fatalf("first request did not use compacted session/provider context; messages=%s", encodedText)
			}
			writeSSE(t, w,
				`{"choices":[{"delta":{"content":"I'll inspect the code and run tests now."},"finish_reason":"stop"}],"usage":{"prompt_tokens":120,"completion_tokens":9,"total_tokens":129}}`,
				`[DONE]`,
			)
			return
		}
		if idx == 2 {
			encoded, _ := json.Marshal(body["messages"])
			encodedText := string(encoded)
			if !strings.Contains(encodedText, "previous response only described intended work") || !strings.Contains(encodedText, "Qwen XML tool calling") {
				t.Fatalf("second request missing progress-only continuation prompt; messages=%s", encodedText)
			}
			writeSSE(t, w,
				`{"choices":[{"delta":{"content":"Final answer after continuing."},"finish_reason":"stop"}],"usage":{"prompt_tokens":130,"completion_tokens":5,"total_tokens":135}}`,
				`[DONE]`,
			)
			return
		}
		t.Fatalf("unexpected provider request %d", idx)
	}))
	defer server.Close()

	sess := session.New()
	priorContextChunk := strings.Repeat("large local transcript context line\n", 10_000)
	for i := 0; i < 12; i++ {
		if err := sess.PushMessage(types.NewUserText(fmt.Sprintf("prior request %d", i))); err != nil {
			t.Fatalf("seed user message: %v", err)
		}
		if err := sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(priorContextChunk)})); err != nil {
			t.Fatalf("seed assistant message: %v", err)
		}
	}
	rt := New(sess, newLocalOpenAICompatibleChatConversationTestClient(t, server.URL), WithMaxIterations(3))

	var streamedEvents []types.AssistantEvent
	summary, err := rt.RunTurn(context.Background(), "continue the local-provider task", WithStreamCallback(func(event types.AssistantEvent) {
		streamedEvents = append(streamedEvents, event)
	}))
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("provider requests = %d; want 2", got)
	}
	if summary.Iterations != 2 {
		t.Fatalf("iterations = %d; want 2", summary.Iterations)
	}
	if summary.AutoCompaction == nil {
		t.Fatal("summary.AutoCompaction = nil, want active-turn compaction recorded")
	}
	compactionIdx, textIdx := -1, -1
	for i, event := range streamedEvents {
		switch event.Type {
		case types.EventAutoCompaction:
			if compactionIdx == -1 {
				compactionIdx = i
			}
		case types.EventTextDelta:
			if textIdx == -1 {
				textIdx = i
			}
		}
	}
	if compactionIdx == -1 {
		t.Fatalf("streamed events missing auto compaction event: %+v", streamedEvents)
	}
	if textIdx == -1 || compactionIdx > textIdx {
		t.Fatalf("streamed compaction index = %d, first text index = %d, want compaction before provider text", compactionIdx, textIdx)
	}
	if len(summary.AssistantMessages) != 2 {
		t.Fatalf("assistant messages = %d; want progress + final", len(summary.AssistantMessages))
	}
	if got := summary.AssistantMessages[1].TextContent(); got != "Final answer after continuing." {
		t.Fatalf("final assistant text = %q", got)
	}
}

// TestRunTurnPersistsMessagesThroughRepository verifies the behavior covered by run turn
// persists messages through repository.
func TestRunTurnPersistsMessagesThroughRepository(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"stored reply"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New().WithWorkspaceRoot(t.TempDir())
	repo := &recordingSessionRepository{}
	rt := New(sess, newConversationTestClient(t, server.URL), WithSessionRepository(repo, persist.SessionHandle{
		ID:            sess.SessionID,
		WorkspaceRoot: sess.WorkspaceRoot(),
		Backend:       persist.BackendJSONL,
		URI:           filepath.Join(sess.WorkspaceRoot(), sess.SessionID+".jsonl"),
	}))

	if _, err := rt.RunTurn(context.Background(), "store this"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}

	if got := len(repo.appended); got != 2 {
		t.Fatalf("repository appends = %d, want user + assistant", got)
	}
	if repo.appended[0].Role != types.MessageRoleUser || repo.appended[0].TextContent() != "store this" {
		t.Fatalf("unexpected user append: %#v", repo.appended[0])
	}
	if repo.appended[1].Role != types.MessageRoleAssistant || repo.appended[1].TextContent() != "stored reply" {
		t.Fatalf("unexpected assistant append: %#v", repo.appended[1])
	}
	if repo.snapshots != 1 {
		t.Fatalf("repository snapshots = %d, want 1", repo.snapshots)
	}
}

func TestRunTurnBackfillsCompactedSessionHistoryBeforeProviderRequest(t *testing.T) {
	largeInput := strings.Repeat("input-head-", 4000) + "OLD_INPUT_MIDDLE_SENTINEL" + strings.Repeat("input-tail-", 4000)
	largeOutput := strings.Repeat("output-head-", 6000) + "OLD_OUTPUT_MIDDLE_SENTINEL" + strings.Repeat("output-tail-", 6000)
	toolInput := fmt.Sprintf(`{"path":"old-large.txt","content":%q}`, largeInput)
	var firstRequestBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		firstRequestBody = string(data)
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"new answer"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New().WithWorkspaceRoot(t.TempDir())
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("old request"),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_old", "write_file", toolInput)}),
		types.NewToolResult("toolu_old", "write_file", largeOutput, false),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("old answer")}),
	}
	repo := &recordingSessionRepository{}
	rt := New(sess, newConversationTestClient(t, server.URL), WithSessionRepository(repo, persist.SessionHandle{
		ID:            sess.SessionID,
		WorkspaceRoot: sess.WorkspaceRoot(),
		Backend:       persist.BackendJSONL,
		URI:           filepath.Join(sess.WorkspaceRoot(), sess.SessionID+".jsonl"),
	}))

	if _, err := rt.RunTurn(context.Background(), "new request"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if repo.snapshots != 2 {
		t.Fatalf("repository snapshots = %d, want backfill + final snapshots", repo.snapshots)
	}
	if len(repo.snapshotMessages) == 0 || len(repo.snapshotMessages[0]) < 3 {
		t.Fatalf("missing backfill snapshot messages: %#v", repo.snapshotMessages)
	}
	backfilledInput := repo.snapshotMessages[0][1].ToolUses()[0].ToolInput
	if !strings.Contains(backfilledInput, "_compacted_for_session_history") || strings.Contains(backfilledInput, "OLD_INPUT_MIDDLE_SENTINEL") {
		t.Fatalf("backfilled tool input was not compacted correctly: %s", backfilledInput[:min(len(backfilledInput), 500)])
	}
	backfilledOutput := repo.snapshotMessages[0][2].ToolResults()[0].Output
	if !strings.Contains(backfilledOutput, "[tool output compacted for provider context]") || strings.Contains(backfilledOutput, "OLD_OUTPUT_MIDDLE_SENTINEL") {
		t.Fatalf("backfilled tool output was not compacted correctly: %s", backfilledOutput[:min(len(backfilledOutput), 500)])
	}
	if strings.Contains(firstRequestBody, "OLD_INPUT_MIDDLE_SENTINEL") || strings.Contains(firstRequestBody, "OLD_OUTPUT_MIDDLE_SENTINEL") {
		t.Fatalf("provider request replayed oversized historical middle content:\n%s", firstRequestBody)
	}
}

func TestCompactPersistedSessionHistoryMessagesIsIdempotent(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_old", "write_file", `{"_compacted_for_session_history":true,"content":"[tool input compacted for session history: original 9000 chars]"}`)}),
		types.NewToolResult("toolu_old", "write_file", "[tool output compacted for provider context]\nalready compact\n[compact tool output end]\n", false),
	}
	projected, changed := compactPersistedSessionHistoryMessages(messages)
	if changed {
		t.Fatal("compactPersistedSessionHistoryMessages changed already-compacted messages")
	}
	if &projected[0] != &messages[0] {
		t.Fatal("compactPersistedSessionHistoryMessages should return the original slice when unchanged")
	}
}

// TestRuntimeTodoBindingUsesLogicalSessionID verifies the behavior covered by runtime todo
// binding uses logical session id.
func TestRuntimeTodoBindingUsesLogicalSessionID(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv(runtimeBadgerPathEnv, filepath.Join(t.TempDir(), "badger"))
	sess := session.New().WithWorkspaceRoot(baseDir)
	sess.WithPersistencePath(filepath.Join(baseDir, ".tastecode", "sessions", "hash", "path-derived.jsonl"))
	exec := NewToolExecutor(baseDir).(*toolExecutor)
	rt := &ConversationRuntime{session: sess, toolExecutor: exec}

	rt.bindSessionTodoStore()

	if exec.todoSessionPath != "" {
		t.Fatalf("todo session path = %q, want empty path when session id is present", exec.todoSessionPath)
	}
	got, err := exec.todoStorePath()
	if err != nil {
		t.Fatalf("todoStorePath: %v", err)
	}
	want, err := session.TodoStorePath(baseDir, sess.SessionID, "")
	if err != nil {
		t.Fatalf("want todo path: %v", err)
	}
	if got != want {
		t.Fatalf("todo path = %q, want %q", got, want)
	}
}

// TestRunTurnStreamsTextDeltasToCallback verifies the behavior covered by run turn streams
// text deltas to callback.
func TestRunTurnStreamsTextDeltasToCallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":" live"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL))
	var streamed string
	var eventTypes []types.EventType
	summary, err := rt.RunTurn(context.Background(), "say hello", WithStreamCallback(func(event types.AssistantEvent) {
		eventTypes = append(eventTypes, event.Type)
		if event.IsText() {
			streamed += event.TextDelta
		}
	}))
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if streamed != "Hello live" {
		t.Fatalf("streamed = %q, want Hello live", streamed)
	}
	if got := summary.AssistantMessages[0].TextContent(); got != streamed {
		t.Fatalf("summary text = %q, streamed = %q", got, streamed)
	}
	if len(eventTypes) == 0 || eventTypes[0] != types.EventMessageStart {
		t.Fatalf("first stream event = %v, want message_start before text", eventTypes)
	}
}

// TestConversationRuntimeRepairsDanglingToolUseBeforeProviderReplay verifies the behavior
// covered by conversation runtime repairs dangling tool use before provider replay.
func TestConversationRuntimeRepairsDanglingToolUseBeforeProviderReplay(t *testing.T) {
	sess := session.New()
	sess.Messages = append(sess.Messages, types.NewUserText("first"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{
		types.NewTextBlock("I will inspect that."),
		types.NewToolUseBlock("call_missing", "bash", `{"command":"rg bug"}`),
	}))
	sess.Messages = append(sess.Messages, types.NewUserText("fresh prompt"))
	rt := &ConversationRuntime{session: sess}

	rt.repairSessionMessagesForProviderReplay()

	if len(sess.Messages) != 3 {
		t.Fatalf("message count = %d, want 3: %#v", len(sess.Messages), sess.Messages)
	}
	if got := sess.Messages[1].TextContent(); got != "I will inspect that." {
		t.Fatalf("assistant text = %q, want preserved text", got)
	}
	if uses := sess.Messages[1].ToolUses(); len(uses) != 0 {
		t.Fatalf("tool uses = %#v, want repaired away", uses)
	}
	if got := sess.Messages[2].TextContent(); got != "fresh prompt" {
		t.Fatalf("last user text = %q, want fresh prompt", got)
	}
}

// TestRunTurnEnrichesSystemPromptWithWorkspaceContext verifies the behavior covered by run
// turn enriches system prompt with workspace context.
func TestRunTurnEnrichesSystemPromptWithWorkspaceContext(t *testing.T) {
	var systemPrompt string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		systemPrompt, _ = body["system"].(string)
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	provider := staticPromptContextProvider{
		branch: "feature/context",
		status: " M internal/runtime/conversation.go",
		info:   "Root directory: /repo\nPath guidance: Every tool-call argument that names a workspace file or directory must use an absolute path, including read_file.path.\nRecent commits:\nabc123 initial",
	}
	rt := New(session.New(), newConversationTestClient(t, server.URL), WithPromptContextProvider(provider))
	if _, err := rt.RunTurn(context.Background(), "hello", WithSystemPrompt("base instructions")); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	for _, want := range []string{
		"base instructions",
		"## Context",
		"Current git branch: feature/context",
		"Working directory status:",
		"Workspace context:",
		"Recent commits:",
		"Every tool-call argument",
		"read_file.path",
		"## Assistant Visibility",
		"Before calling one or more tools",
		"# Search policy",
		"Choose grep_search/rg output_mode from the task",
		"## Host Environment",
		"Operating system:",
		"Tool selection: ",
	} {
		if !strings.Contains(systemPrompt, want) {
			t.Fatalf("system prompt missing %q:\n%s", want, systemPrompt)
		}
	}
}

// TestEnrichedSystemPromptIncludesHostEnvironmentWithoutWorkspaceContext verifies the behavior
// covered by enriched system prompt includes host environment without workspace context.
func TestEnrichedSystemPromptIncludesHostEnvironmentWithoutWorkspaceContext(t *testing.T) {
	rt := New(session.New(), nil)
	got := rt.enrichedSystemPrompt("base instructions", "")
	for _, want := range []string{
		"base instructions",
		"## Assistant Visibility",
		"Before calling one or more tools",
		"# Search policy",
		"Choose grep_search/rg output_mode from the task",
		"## Host Environment",
		"Operating system: " + hostOSDisplayName(goruntime.GOOS) + " (" + goruntime.GOOS + ")",
		"Default shell:",
		"Tool selection: ",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("system prompt missing %q:\n%s", want, got)
		}
	}
}

// TestEnrichedSystemPromptIncludesTaskContext verifies the behavior covered by enriched system
// prompt includes task context.
func TestEnrichedSystemPromptIncludesTaskContext(t *testing.T) {
	provider := staticPromptContextProvider{
		info:        "Root directory: /repo",
		taskContext: "Knowledge graph task context for: update Run\nGraph suggested reads:\n- main.go",
	}
	rt := New(session.New(), nil, WithPromptContextProvider(provider))
	got := rt.enrichedSystemPrompt("base instructions", "update Run")
	for _, want := range []string{"## Task Context", "Knowledge graph task context for: update Run", "Graph suggested reads:", "main.go"} {
		if !strings.Contains(got, want) {
			t.Fatalf("system prompt missing %q:\n%s", want, got)
		}
	}
}

// TestEnrichedSystemPromptPlacesVolatileContextAfterDynamicBoundary verifies the behavior
// covered by enriched system prompt places volatile context after dynamic boundary.
func TestEnrichedSystemPromptPlacesVolatileContextAfterDynamicBoundary(t *testing.T) {
	provider := staticPromptContextProvider{
		branch:      "feature/cache",
		status:      " M volatile.go",
		info:        "Root directory: /repo\nRecent volatile workspace context.",
		taskContext: "Knowledge graph task context for: update cache\nGraph suggested reads:\n- volatile.go",
	}
	rt := New(session.New(), nil, WithPromptContextProvider(provider))

	got := rt.enrichedSystemPrompt("stable base instructions", "update cache")
	boundary := strings.Index(got, SYSTEM_PROMPT_DYNAMIC_BOUNDARY)
	if boundary < 0 {
		t.Fatalf("system prompt missing dynamic boundary:\n%s", got)
	}
	for _, stable := range []string{"stable base instructions"} {
		if idx := strings.Index(got, stable); idx < 0 || idx > boundary {
			t.Fatalf("stable section %q should be before dynamic boundary; idx=%d boundary=%d\n%s", stable, idx, boundary, got)
		}
	}
	for _, dynamic := range []string{"## Context", "Current git branch: feature/cache", "Working directory status:", "## Task Context", "Knowledge graph task context", "## Host Environment"} {
		if idx := strings.Index(got, dynamic); idx < boundary {
			t.Fatalf("dynamic section %q should be after dynamic boundary; idx=%d boundary=%d\n%s", dynamic, idx, boundary, got)
		}
	}
	if strings.Count(got, SYSTEM_PROMPT_DYNAMIC_BOUNDARY) != 1 {
		t.Fatalf("system prompt should contain one dynamic boundary:\n%s", got)
	}
}

// TestRunTurnAdvertisesAllowedToolsOnly verifies the behavior covered by run turn advertises
// allowed tools only.
func TestRunTurnAdvertisesAllowedToolsOnly(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		tools, ok := body["tools"].([]interface{})
		if !ok || len(tools) != 1 {
			t.Fatalf("tools = %#v; want one allowed tool", body["tools"])
		}
		tool := tools[0].(map[string]interface{})
		if tool["name"] != "write_file" {
			t.Fatalf("tool name = %v; want write_file", tool["name"])
		}
		choice := body["tool_choice"].(map[string]interface{})
		if choice["type"] != "auto" {
			t.Fatalf("tool_choice = %#v; want auto", choice)
		}
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL), WithAllowedTools([]string{"write_file"}))

	if _, err := rt.RunTurn(context.Background(), "create a file"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
}

func TestRuntimeDefaultToolDefinitionsUseCompactCoreSet(t *testing.T) {
	rt := New(session.New(), newConversationTestClient(t, "http://127.0.0.1"))
	tools, err := rt.apiToolDefinitionsForSend()
	if err != nil {
		t.Fatalf("apiToolDefinitionsForSend: %v", err)
	}
	names := make(map[string]bool, len(tools))
	for _, tool := range tools {
		names[tool.Name] = true
	}
	for _, expected := range []string{
		"bash",
		"read_file",
		"write_file",
		"edit_file",
		"grep_search",
		"rg",
		"web_fetch",
		"web_search",
		"todo_write",
		"tool_search",
		"mcp",
		"list_mcp_resources",
		"read_mcp_resource",
		"mcp_auth",
		"codebase_explore",
		"autonomous",
		"team_create",
		"team_get",
		"team_list",
		"team_orchestrate",
		"team_cleanup",
		"team_delete",
	} {
		if !names[expected] {
			t.Fatalf("default tool set missing %q; names=%v", expected, names)
		}
	}
	if names["video"] || names["voice"] || names["browser_start"] {
		t.Fatalf("default tool set should omit unrelated bulky specialized tools; names=%v", names)
	}
	if len(tools) >= len(mvpToolSpecs()) {
		t.Fatalf("default tool set size = %d, want smaller than all built-ins %d", len(tools), len(mvpToolSpecs()))
	}
}

func TestRuntimeDefaultToolDefinitionsRefreshRuntimeTools(t *testing.T) {
	desc := "dynamic MCP tool"
	executor := &refreshingRuntimeDefinitionToolExecutor{
		definitions: [][]RuntimeToolDefinition{
			{{
				Name:               "mcp_first_tool",
				Description:        &desc,
				InputSchema:        map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
				RequiredPermission: PermissionReadOnly,
			}},
			{{
				Name:               "mcp_second_tool",
				Description:        &desc,
				InputSchema:        map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
				RequiredPermission: PermissionReadOnly,
			}},
		},
	}
	rt := New(session.New(), newConversationTestClient(t, "http://127.0.0.1"), WithToolExecutor(executor))

	first, err := rt.apiToolDefinitionsForSend()
	if err != nil {
		t.Fatalf("first apiToolDefinitionsForSend: %v", err)
	}
	if !apiToolDefinitionsContain(first, "mcp_first_tool") {
		t.Fatalf("first default tool set missing first runtime tool; tools=%v", first)
	}

	second, err := rt.apiToolDefinitionsForSend()
	if err != nil {
		t.Fatalf("second apiToolDefinitionsForSend: %v", err)
	}
	if !apiToolDefinitionsContain(second, "mcp_second_tool") {
		t.Fatalf("second default tool set missing refreshed runtime tool; tools=%v", second)
	}
}

func apiToolDefinitionsContain(tools []api.ToolDef, name string) bool {
	for _, tool := range tools {
		if tool.Name == name {
			return true
		}
	}
	return false
}

// TestRunTurnFiltersHostIncompatibleTools verifies the behavior covered by run turn filters
// host incompatible tools.
func TestRunTurnFiltersHostIncompatibleTools(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		tools, ok := body["tools"].([]interface{})
		if !ok {
			t.Fatalf("tools = %#v; want advertised tools", body["tools"])
		}
		names := make(map[string]bool)
		for _, raw := range tools {
			tool := raw.(map[string]interface{})
			names[tool["name"].(string)] = true
		}
		if goruntime.GOOS == "windows" {
			if names["bash"] {
				t.Fatalf("tools = %#v; bash must not be advertised on Windows", body["tools"])
			}
			if !names["powershell"] {
				t.Fatalf("tools = %#v; want powershell advertised on Windows", body["tools"])
			}
			if !names["cmd"] {
				t.Fatalf("tools = %#v; want cmd advertised on Windows", body["tools"])
			}
		} else {
			if !names["bash"] {
				t.Fatalf("tools = %#v; want bash advertised on %s", body["tools"], goruntime.GOOS)
			}
			if names["powershell"] {
				t.Fatalf("tools = %#v; powershell must not be advertised on %s", body["tools"], goruntime.GOOS)
			}
			if names["cmd"] {
				t.Fatalf("tools = %#v; cmd must not be advertised on %s", body["tools"], goruntime.GOOS)
			}
		}
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	rt := New(session.New(), newConversationTestClient(t, server.URL), WithAllowedTools([]string{"bash", "powershell", "cmd"}))
	if _, err := rt.RunTurn(context.Background(), "run the right shell"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
}
