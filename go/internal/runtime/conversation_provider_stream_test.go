// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Provider stream projection, timeout, cancellation, and recovery tests.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestSendStreamMessageUsesProjectedSummaryTailPayload verifies the behavior covered by send
// stream message uses projected summary tail payload.
func TestSendStreamMessageUsesProjectedSummaryTailPayload(t *testing.T) {
	requestBody := make(chan map[string]interface{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		requestBody <- body
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"projected ok"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	veryOldBody := strings.Repeat("unique very old transcript detail that must not be sent verbatim ", 260)
	oldBody := strings.Repeat("very old transcript detail that should not be sent verbatim ", 260)
	for i := 0; i < 22; i++ {
		body := oldBody
		if i < 5 {
			body = veryOldBody
		}
		_ = sess.PushUserText(fmt.Sprintf("old request %02d %s", i, body))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old answer %02d %s", i, body))}))
	}
	latestUserText := "latest user request stays verbatim"
	_ = sess.PushUserText("recent request one")
	_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock("recent answer one")}))
	_ = sess.PushUserText(latestUserText)

	rt := New(sess, newConversationTestClientWithCompactWindow(t, server.URL, 8_000))
	rt.maxTokens = 256

	events, err := rt.sendStreamMessage(context.Background(), "", nil, nil, false, nil)
	if err != nil {
		t.Fatalf("sendStreamMessage: %v", err)
	}
	for range events {
	}

	var body map[string]interface{}
	select {
	case body = <-requestBody:
	case <-time.After(time.Second):
		t.Fatal("server did not receive provider request")
	}

	messages, ok := body["messages"].([]interface{})
	if !ok {
		t.Fatalf("messages = %#v, want array", body["messages"])
	}
	if len(messages) >= len(sess.Messages) {
		t.Fatalf("provider messages = %d, want fewer than session messages %d", len(messages), len(sess.Messages))
	}
	if len(sess.Messages) != 47 {
		t.Fatalf("session message count mutated to %d, want 47", len(sess.Messages))
	}
	first := messages[0].(map[string]interface{})
	if first["role"] != "system" {
		t.Fatalf("first provider message role = %#v, want system summary", first["role"])
	}
	wireText := providerRequestMessagesText(messages)
	if !strings.Contains(wireText, "bounded summary") {
		t.Fatalf("provider payload missing bounded summary marker: %q", wireText[:min(len(wireText), 500)])
	}
	if !strings.Contains(wireText, latestUserText) {
		t.Fatalf("provider payload missing latest user text")
	}
	if strings.Contains(wireText, veryOldBody) {
		t.Fatalf("provider payload included old transcript verbatim")
	}
}

func TestSendStreamMessageVLLMProjectedPayloadKeepsUserQuery(t *testing.T) {
	requestBody := make(chan map[string]interface{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("request path = %s, want /v1/chat/completions", r.URL.Path)
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		requestBody <- body
		writeSSE(t, w,
			`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}`,
			`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"content":"ok"},"finish_reason":null}]}`,
			`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
			`[DONE]`,
		)
	}))
	defer server.Close()

	sess := session.New()
	for i := 0; i < 16; i++ {
		_ = sess.PushUserText(fmt.Sprintf("old request %02d %s", i, strings.Repeat("history ", 120)))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old answer %02d %s", i, strings.Repeat("details ", 120)))}))
	}
	latestUserText := "latest vLLM query must stay as role user"
	_ = sess.PushUserText(latestUserText)
	_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_recent", "read_file", `{"path":"README.md"}`)}))
	_ = sess.PushMessage(types.NewToolResult("toolu_recent", "read_file", strings.Repeat("recent file output ", 200), false))

	rt := New(sess, newVLLMChatConversationTestClientWithCompactWindow(t, server.URL, 2_000))
	rt.maxTokens = 64

	events, err := rt.sendStreamMessage(context.Background(), "", nil, nil, false, nil)
	if err != nil {
		t.Fatalf("sendStreamMessage: %v", err)
	}
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("provider stream error: %s", event.TextDelta)
		}
	}

	var body map[string]interface{}
	select {
	case body = <-requestBody:
	case <-time.After(time.Second):
		t.Fatal("server did not receive provider request")
	}
	messages, ok := body["messages"].([]interface{})
	if !ok {
		t.Fatalf("messages = %#v, want array", body["messages"])
	}
	foundLatestUser := false
	for _, raw := range messages {
		msg, ok := raw.(map[string]interface{})
		if !ok || msg["role"] != "user" {
			continue
		}
		if msg["content"] == latestUserText {
			foundLatestUser = true
			break
		}
	}
	if !foundLatestUser {
		t.Fatalf("vLLM payload dropped latest user query; messages=%#v", messages)
	}
}

func TestSendStreamMessageRecordsProviderContextTokenAttribution(t *testing.T) {
	largeOutput := strings.Repeat("ATTR-HEAD", 8000) + "ATTRIBUTION_CONTENT_SENTINEL" + strings.Repeat("ATTR-TAIL", 8000)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"done"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	_ = sess.PushUserText("inspect large output")
	_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_attr", "grep_search", `{"pattern":"ATTR"}`)}))
	_ = sess.PushMessage(types.NewToolResult("toolu_attr", "grep_search", largeOutput, false))
	sink := NewMemoryTelemetrySink()
	rt := New(sess, newConversationTestClientWithCompactWindow(t, server.URL, 8_000),
		WithSessionTracer(NewSessionTracer(sess.SessionID, sink)),
	)
	rt.maxTokens = 256

	events, err := rt.sendStreamMessage(context.Background(), "", nil, nil, false, nil)
	if err != nil {
		t.Fatalf("sendStreamMessage: %v", err)
	}
	for range events {
	}

	record := findTraceFeatureAction(sink.Events(), "turn_loop", "provider_context_attribution")
	if record == nil {
		t.Fatal("missing provider_context_attribution trace")
	}
	if got := record.Attributes["context_compacted"]; got != true {
		t.Fatalf("context_compacted = %v, want true", got)
	}
	rawTokens, ok := record.Attributes["raw_total_tokens"].(int)
	if !ok || rawTokens <= 0 {
		t.Fatalf("raw_total_tokens = %#v, want positive int", record.Attributes["raw_total_tokens"])
	}
	projectedTokens, ok := record.Attributes["projected_total_tokens"].(int)
	if !ok || projectedTokens <= 0 || projectedTokens >= rawTokens {
		t.Fatalf("projected_total_tokens = %#v, raw_total_tokens = %d", record.Attributes["projected_total_tokens"], rawTokens)
	}
	projected, ok := record.Attributes["projected"].(map[string]interface{})
	if !ok {
		t.Fatalf("projected attribution = %#v, want map", record.Attributes["projected"])
	}
	byBlock, ok := projected["tokens_by_block_type"].(map[string]int)
	if !ok || byBlock["tool_result"] <= 0 {
		t.Fatalf("projected tokens_by_block_type = %#v", projected["tokens_by_block_type"])
	}
	byTool, ok := projected["tool_result_tokens_by_tool"].(map[string]int)
	if !ok || byTool["grep_search"] <= 0 {
		t.Fatalf("projected tool_result_tokens_by_tool = %#v", projected["tool_result_tokens_by_tool"])
	}
	topBlocks, ok := projected["top_blocks"].([]map[string]interface{})
	if !ok || len(topBlocks) == 0 || len(topBlocks) > maxTokenAttributionTopBlocks {
		t.Fatalf("projected top_blocks = %#v", projected["top_blocks"])
	}
	if strings.Contains(fmt.Sprint(record.Attributes), "ATTRIBUTION_CONTENT_SENTINEL") {
		t.Fatal("token attribution trace must not include raw message content")
	}
	if got := record.Attributes["projected_request_total_estimated_tokens"]; got == nil {
		t.Fatal("missing projected request total including system prompt and tool schemas")
	}
}

func TestSendStreamMessageTimesOutWhenProjectedProviderStreamStalls(t *testing.T) {
	requestBody := make(chan map[string]interface{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		requestBody <- body
		w.Header().Set("Content-Type", "text/event-stream")
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		<-r.Context().Done()
	}))
	defer server.Close()

	sess := session.New()
	oldBody := strings.Repeat("old transcript detail that should be projected ", 260)
	for i := 0; i < 20; i++ {
		_ = sess.PushUserText(fmt.Sprintf("old request %02d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old answer %02d %s", i, oldBody))}))
	}
	_ = sess.PushUserText("latest user request stays verbatim")

	rt := New(sess, newConversationTestClientWithCompactWindow(t, server.URL, 8_000))
	rt.maxTokens = 256
	rt.emptyStreamRetries = 0
	rt.providerNoContentTimeout = 10 * time.Millisecond

	start := time.Now()
	events, err := rt.sendStreamMessage(context.Background(), "", nil, nil, false, nil)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("stalled provider stream took %s, want bounded timeout", elapsed)
	}
	if err == nil {
		if events != nil {
			for range events {
			}
		}
		t.Fatal("sendStreamMessage error = nil, want no-content timeout")
	}
	if !strings.Contains(err.Error(), "no assistant content") {
		t.Fatalf("sendStreamMessage error = %q, want no-content timeout", err.Error())
	}

	var body map[string]interface{}
	select {
	case body = <-requestBody:
	case <-time.After(time.Second):
		t.Fatal("server did not receive provider request")
	}
	messages := body["messages"].([]interface{})
	if len(messages) >= len(sess.Messages) {
		t.Fatalf("provider messages = %d, want projected transcript shorter than %d", len(messages), len(sess.Messages))
	}
}

func TestProviderNoContentTimeoutDefaultsToWaitForOpenedStream(t *testing.T) {
	t.Setenv(providerNoContentTimeoutEnvVar, "")

	if got := providerNoContentTimeoutFromEnv(); got != 0 {
		t.Fatalf("providerNoContentTimeoutFromEnv default = %s, want disabled", got)
	}
}

func TestProviderNoContentTimeoutFromEnvOptIn(t *testing.T) {
	t.Setenv(providerNoContentTimeoutEnvVar, "7")

	if got := providerNoContentTimeoutFromEnv(); got != 7*time.Second {
		t.Fatalf("providerNoContentTimeoutFromEnv = %s, want 7s", got)
	}
}

func TestProviderNoContentTimeoutLocalCompatibleRequiresEnvOptIn(t *testing.T) {
	localProvider := newVLLMChatConversationTestClientWithCompactWindow(t, "http://127.0.0.1:1", 2_000)

	t.Setenv(providerNoContentTimeoutEnvVar, "")
	if got := effectiveProviderNoContentTimeoutFromProvider(localProvider, 10*time.Millisecond); got != 0 {
		t.Fatalf("local-compatible timeout without env = %s, want disabled", got)
	}

	t.Setenv(providerNoContentTimeoutEnvVar, "7")
	if got := effectiveProviderNoContentTimeoutFromProvider(localProvider, 10*time.Millisecond); got != 10*time.Millisecond {
		t.Fatalf("local-compatible timeout with env opt-in = %s, want configured timeout", got)
	}

	remoteProvider := newConversationTestClient(t, "http://127.0.0.1:1")
	t.Setenv(providerNoContentTimeoutEnvVar, "")
	if got := effectiveProviderNoContentTimeoutFromProvider(remoteProvider, 10*time.Millisecond); got != 10*time.Millisecond {
		t.Fatalf("remote provider timeout = %s, want configured timeout", got)
	}
}

func TestSendStreamMessageRecordsProviderNoContentTimeoutTrace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		<-r.Context().Done()
	}))
	defer server.Close()

	sess := session.New()
	_ = sess.PushUserText("wait for a silent provider")
	sink := NewMemoryTelemetrySink()
	rt := New(sess, newConversationTestClient(t, server.URL), WithSessionTracer(NewSessionTracer(sess.SessionID, sink)))
	rt.emptyStreamRetries = 0
	rt.providerNoContentTimeout = 10 * time.Millisecond

	_, err := rt.sendStreamMessage(context.Background(), "", nil, nil, false, nil)
	if err == nil {
		t.Fatal("sendStreamMessage error = nil, want no-content timeout")
	}

	if !traceHasFeatureAction(sink.Events(), "provider_stream", "opened") {
		t.Fatal("missing provider_stream opened trace")
	}
	if !traceHasFeatureAction(sink.Events(), "provider_stream", "no_content_timeout") {
		t.Fatal("missing provider_stream no_content_timeout trace")
	}
	if !traceHasFeatureAction(sink.Events(), "provider_stream", "no_content_stop") {
		t.Fatal("missing provider_stream no_content_stop trace")
	}
}

func TestSendStreamMessageRecordsProviderContextCanceledTrace(t *testing.T) {
	requestSeen := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		close(requestSeen)
		<-r.Context().Done()
	}))
	defer server.Close()

	sess := session.New()
	_ = sess.PushUserText("wait then cancel")
	sink := NewMemoryTelemetrySink()
	rt := New(sess, newConversationTestClient(t, server.URL), WithSessionTracer(NewSessionTracer(sess.SessionID, sink)))
	rt.emptyStreamRetries = 0
	rt.providerNoContentTimeout = time.Minute

	ctx, cancel := context.WithCancelCause(context.Background())
	errCh := make(chan error, 1)
	go func() {
		_, err := rt.sendStreamMessage(ctx, "", nil, nil, false, nil)
		errCh <- err
	}()
	select {
	case <-requestSeen:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for provider request")
	}
	cancel(fmt.Errorf("test cancel source"))
	select {
	case err := <-errCh:
		if err != context.Canceled {
			t.Fatalf("sendStreamMessage error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for sendStreamMessage to return")
	}

	record := findTraceFeatureAction(sink.Events(), "provider_stream", "context_canceled")
	if record == nil {
		t.Fatal("missing provider_stream context_canceled trace")
	}
	if got := record.Attributes["cause"]; got != "test cancel source" {
		t.Fatalf("cancel cause = %#v, want test cancel source", got)
	}
}

func TestSendStreamMessageProviderNoContentRecoveryContinuesSameAttempt(t *testing.T) {
	var requests atomic.Int32
	keepWaiting := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		<-keepWaiting
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"continued"}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	_ = sess.PushUserText("retry stalled stream")
	rt := New(sess, newConversationTestClient(t, server.URL))
	rt.emptyStreamRetries = 0
	rt.providerNoContentTimeout = 10 * time.Millisecond

	var recoveryAttempts []int
	events, err := rt.sendStreamMessage(context.Background(), "", nil, nil, false, func(ctx context.Context, req ProviderNoContentRecoveryRequest) (bool, error) {
		recoveryAttempts = append(recoveryAttempts, req.Attempt)
		select {
		case keepWaiting <- struct{}{}:
		default:
		}
		return true, nil
	})
	if err != nil {
		t.Fatalf("sendStreamMessage error = %v", err)
	}
	var text strings.Builder
	for event := range events {
		if event.IsText() {
			text.WriteString(event.TextDelta)
		}
	}
	if got := text.String(); got != "continued" {
		t.Fatalf("stream text = %q, want continued", got)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("provider request count = %d, want 1", got)
	}
	if len(recoveryAttempts) != 1 || recoveryAttempts[0] != 1 {
		t.Fatalf("recovery attempts = %#v, want [1]", recoveryAttempts)
	}
}
