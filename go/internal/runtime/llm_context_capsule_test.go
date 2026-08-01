// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestLLMContextCapsuleUnitDisabledSkipsProvider verifies the behavior covered by llm context
// capsule unit disabled skips provider.
func TestLLMContextCapsuleUnitDisabledSkipsProvider(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		http.Error(w, "should not be called", http.StatusInternalServerError)
	}))
	defer server.Close()

	rt := New(session.New(), newConversationTestClient(t, server.URL))
	capsule := rt.generateLLMContextCapsule(context.Background(),
		BuildContextTaskSignal("debug route failure"),
		ContextCompactionDecision{Reason: "test", TaskKind: ContextTaskDebug},
		"budget=1000",
		[]types.ConversationMessage{types.NewUserText("route failure details")},
	)

	if capsule != "" {
		t.Fatalf("capsule = %q, want empty when feature flag is disabled", capsule)
	}
	if requests != 0 {
		t.Fatalf("provider requests = %d, want 0 when feature flag is disabled", requests)
	}
}

// TestLLMContextCapsuleUnitRejectsInvalidProviderResponse verifies the behavior covered by llm
// context capsule unit rejects invalid provider response.
func TestLLMContextCapsuleUnitRejectsInvalidProviderResponse(t *testing.T) {
	t.Setenv(llmContextCapsulesEnvVar, "1")
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_capsule","type":"message","role":"assistant","content":[{"type":"text","text":"This is not a valid capsule."}],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":10,"output_tokens":4}}`))
	}))
	defer server.Close()

	rt := New(session.New(), newConversationTestClient(t, server.URL))
	capsule := rt.generateLLMContextCapsule(context.Background(),
		BuildContextTaskSignal("debug route failure"),
		ContextCompactionDecision{Reason: "test", TaskKind: ContextTaskDebug},
		"budget=1000",
		[]types.ConversationMessage{types.NewUserText("route failure details")},
	)

	if requests != 1 {
		t.Fatalf("provider requests = %d, want 1", requests)
	}
	if capsule != "" {
		t.Fatalf("capsule = %q, want invalid provider response to fall back", capsule)
	}
}

// TestLLMContextCapsuleUnitCompactedMessagesExcludePreservedRanges verifies the behavior
// covered by llm context capsule unit compacted messages exclude preserved ranges.
func TestLLMContextCapsuleUnitCompactedMessagesExcludePreservedRanges(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText("compact-a"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("preserve-b")}),
		types.NewUserText("compact-c"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("preserve-d")}),
		types.NewUserText("compact-e"),
	}

	compacted := compactedMessagesForCapsule(messages, 0, len(messages), []session.MessageRange{
		{Start: 1, End: 2},
		{Start: 3, End: 4},
	})

	text := messagesRelevanceText(compacted)
	for _, want := range []string{"compact-a", "compact-c", "compact-e"} {
		if !strings.Contains(text, want) {
			t.Fatalf("compacted messages missing %q: %s", want, text)
		}
	}
	for _, omitted := range []string{"preserve-b", "preserve-d"} {
		if strings.Contains(text, omitted) {
			t.Fatalf("compacted messages included preserved range %q: %s", omitted, text)
		}
	}
}

// TestRunTurnIntegrationLLMContextCapsuleCompactsThenStreams verifies the behavior covered by
// run turn integration llm context capsule compacts then streams.
func TestRunTurnIntegrationLLMContextCapsuleCompactsThenStreams(t *testing.T) {
	t.Setenv(llmContextCapsulesEnvVar, "1")

	type requestRecord struct {
		stream bool
		body   string
	}
	var requests []requestRecord
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		var payload map[string]interface{}
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode request: %v\n%s", err, string(body))
		}
		stream, _ := payload["stream"].(bool)
		requests = append(requests, requestRecord{stream: stream, body: string(body)})

		if !stream {
			if _, ok := payload["tools"]; ok {
				t.Fatalf("capsule request should not include tools: %s", string(body))
			}
			if !strings.Contains(string(body), "Transcript excerpt") {
				t.Fatalf("capsule request missing transcript excerpt: %s", string(body))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"msg_capsule","type":"message","role":"assistant","content":[{"type":"text","text":"Context capsule:
- Active task: debug home page route failure.
- User constraints: keep backup and fallback behavior intact.
- Decisions made: RUN-TURN-LLM-CAPSULE marker retained.
- Current implementation state: proactive compaction is active before the provider turn.
- Files and symbols: route handler.
- Tool evidence: old billing history is unrelated.
- Failed attempts: none recorded.
- Pending work: inspect router after compaction.
- Risks: do not drop recent route context safely."}],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":10,"output_tokens":20}}`))
			return
		}

		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"finished after capsule"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := newLLMContextCapsuleCompactionSession(t)
	rt := New(sess, newConversationTestClient(t, server.URL))
	summary, err := rt.RunTurn(context.Background(), "debug root cause why home page route returns 404")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}

	if len(requests) != 2 {
		t.Fatalf("provider request count = %d, want 2; requests=%+v", len(requests), requests)
	}
	if requests[0].stream {
		t.Fatalf("first request should be non-streaming capsule request: %+v", requests[0])
	}
	if !requests[1].stream {
		t.Fatalf("second request should be streaming conversation request: %+v", requests[1])
	}
	if summary.AutoCompaction == nil || summary.AutoCompaction.RemovedMessageCount == 0 {
		t.Fatalf("AutoCompaction = %#v, want proactive compaction event", summary.AutoCompaction)
	}
	if sess.Compaction == nil || !strings.Contains(sess.Compaction.Summary, "RUN-TURN-LLM-CAPSULE") {
		t.Fatalf("session compaction did not retain LLM capsule: %#v", sess.Compaction)
	}
	if len(summary.AssistantMessages) == 0 || !strings.Contains(messagesRelevanceText(summary.AssistantMessages), "finished after capsule") {
		t.Fatalf("assistant summary did not include streamed response: %#v", summary.AssistantMessages)
	}
}

// newLLMContextCapsuleCompactionSession implements the new llm context capsule compaction
// session operation.
func newLLMContextCapsuleCompactionSession(t *testing.T) *session.Session {
	t.Helper()
	sess := session.New().WithWorkspaceRoot(t.TempDir())
	oldBody := strings.Repeat("stripe checkout payment webhook invoice subscription billing ", 180)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("payment task %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("payment answer %d %s", i, oldBody))}))
	}
	recentBody := strings.Repeat("router route handler status page frontend ", 4)
	for i := 0; i < proactivePreserveRecentMessages(ContextTaskSignal{TaskKind: ContextTaskDebug})/2; i++ {
		_ = sess.PushUserText(fmt.Sprintf("recent route %d %s", i, recentBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("recent route answer %d %s", i, recentBody))}))
	}
	return sess
}
