// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Conversation turn-economy behavior tests.
package runtime

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestRunTurnLocalChatAfterCompactionAppendsFreshUserPrompt(t *testing.T) {
	var requestBodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requestBodies = append(requestBodies, string(body))
		writeSSE(t, w,
			`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"local-chat-model","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}`,
			`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"local-chat-model","choices":[{"index":0,"delta":{"content":"ok"},"finish_reason":null}]}`,
			`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"local-chat-model","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
			`[DONE]`,
		)
	}))
	defer server.Close()

	sess := session.New()
	sess.Messages = []types.ConversationMessage{
		types.NewSystem([]types.ContentBlock{types.NewTextBlock("context compacted (24k -> 3k; removed 53 messages); continuing...")}),
		types.NewUserText("old prompt preserved by compaction"),
	}
	sess.RecordCompaction("old summary", 53)

	rt := New(sess, newLocalOpenAICompatibleChatConversationTestClient(t, server.URL), WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "off"}))
	if _, err := rt.RunTurn(context.Background(), "fresh prompt after compaction"); err != nil {
		t.Fatalf("RunTurn error: %v", err)
	}

	if len(requestBodies) != 1 {
		t.Fatalf("requests = %d, want 1", len(requestBodies))
	}
	var payload struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(requestBodies[0]), &payload); err != nil {
		t.Fatalf("unmarshal request: %v\n%s", err, requestBodies[0])
	}
	if len(payload.Messages) == 0 {
		t.Fatalf("request messages empty: %s", requestBodies[0])
	}
	last := payload.Messages[len(payload.Messages)-1]
	if last.Role != "user" || last.Content != "fresh prompt after compaction" {
		t.Fatalf("last request message = %#v, want fresh user prompt; full request: %s", last, requestBodies[0])
	}
}

func TestRunTurnTurnEconomyOffOmitsGuidance(t *testing.T) {
	var request string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		request = string(body)
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Done."}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL), WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "off"}))
	if _, err := rt.RunTurn(context.Background(), "hello"); err != nil {
		t.Fatalf("RunTurn error: %v", err)
	}
	if strings.Contains(request, "Turn economy guidance") || strings.Contains(request, "Gather evidence efficiently") {
		t.Fatalf("off mode request contains turn economy guidance:\n%s", request)
	}
}

func TestRunTurnAppliesBalancedTurnEconomyNudgeAfterReadOnlyToolRound(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, string(body))
		w.Header().Set("Content-Type", "text/event-stream")
		if len(requests) == 1 {
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"read_file","input":{"path":"example.txt"}}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":1}}`,
				`{"type":"message_stop"}`,
			)
			return
		}
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_2","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Final answer from evidence."}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "example.txt"), []byte("evidence"), 0644); err != nil {
		t.Fatal(err)
	}
	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL),
		WithToolExecutor(NewToolExecutor(tmp)),
		WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "balanced"}),
	)
	summary, err := rt.RunTurn(context.Background(), "inspect example")
	if err != nil {
		t.Fatalf("RunTurn error: %v", err)
	}
	if summary.Iterations != 2 {
		t.Fatalf("summary.Iterations = %d, want 2", summary.Iterations)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	if !strings.Contains(requests[0], "Gather evidence efficiently") {
		t.Fatalf("first request missing initial turn economy guidance:\n%s", requests[0])
	}
	if !strings.Contains(requests[1], "synthesize the final answer now") {
		t.Fatalf("second request missing final-answer nudge:\n%s", requests[1])
	}
}

func TestRunTurnUsesImplementationNudgeForCodeActionPrompt(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, string(body))
		w.Header().Set("Content-Type", "text/event-stream")
		if len(requests) == 1 {
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"read_file","input":{"path":"example.txt"}}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":1}}`,
				`{"type":"message_stop"}`,
			)
			return
		}
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_2","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Done."}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "example.txt"), []byte("evidence"), 0644); err != nil {
		t.Fatal(err)
	}
	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL),
		WithToolExecutor(NewToolExecutor(tmp)),
		WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "balanced"}),
	)
	if _, err := rt.RunTurn(context.Background(), "let fix it in tastecode"); err != nil {
		t.Fatalf("RunTurn error: %v", err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	if !strings.Contains(requests[1], "make the next appropriate code or tool change now") {
		t.Fatalf("second request missing implementation nudge:\n%s", requests[1])
	}
	if strings.Contains(requests[1], "synthesize the final answer now") {
		t.Fatalf("implementation prompt received final-answer synthesis nudge:\n%s", requests[1])
	}
}

func TestRunTurnTurnEconomyOffDoesNotInjectNudgeAfterToolRound(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, string(body))
		w.Header().Set("Content-Type", "text/event-stream")
		if len(requests) == 1 {
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"read_file","input":{"path":"example.txt"}}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":1}}`,
				`{"type":"message_stop"}`,
			)
			return
		}
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_2","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Done."}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "example.txt"), []byte("evidence"), 0644); err != nil {
		t.Fatal(err)
	}
	sink := NewMemoryTelemetrySink()
	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL),
		WithToolExecutor(NewToolExecutor(tmp)),
		WithSessionTracer(NewSessionTracer(sess.SessionID, sink)),
		WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "off"}),
	)
	if _, err := rt.RunTurn(context.Background(), "let fix it in tastecode"); err != nil {
		t.Fatalf("RunTurn error: %v", err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	for i, request := range requests {
		if strings.Contains(request, "Turn economy") ||
			strings.Contains(request, "make the next appropriate code or tool change now") ||
			strings.Contains(request, "synthesize the final answer now") {
			t.Fatalf("request %d contains turn economy guidance in off mode:\n%s", i+1, request)
		}
	}
	record := findTraceFeatureAction(sink.Events(), "turn_economy", "mode_selected")
	if record == nil {
		t.Fatal("missing turn_economy mode_selected trace")
	}
	if got := record.Attributes["mode"]; got != "off" {
		t.Fatalf("turn economy mode trace = %#v, want off", got)
	}
	if got := record.Attributes["enabled"]; got != false {
		t.Fatalf("turn economy enabled trace = %#v, want false", got)
	}
}
