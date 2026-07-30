// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func decodeDeepSeekRequestForTest(t *testing.T, body []byte) map[string]interface{} {
	t.Helper()
	var got map[string]interface{}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("unmarshal request: %v\n%s", err, string(body))
	}
	return got
}

func collectAssistantEventsForTest(ch <-chan types.AssistantEvent) []types.AssistantEvent {
	var events []types.AssistantEvent
	for event := range ch {
		events = append(events, event)
	}
	return events
}

func TestDeepSeekBuildRequestDefaultsAndThinking(t *testing.T) {
	client := NewDeepSeekClient("test-key")
	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		types.NewUserText("hello"),
	}, SendOptions{MaxTokens: 123}, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	got := decodeDeepSeekRequestForTest(t, body)
	if got["model"] != DefaultDeepSeekModel {
		t.Fatalf("model = %v, want %q", got["model"], DefaultDeepSeekModel)
	}
	if got["stream"] != false {
		t.Fatalf("stream = %v, want false", got["stream"])
	}
	if got["max_tokens"] != float64(123) {
		t.Fatalf("max_tokens = %v, want 123", got["max_tokens"])
	}
	// Thinking should NOT be present when ReasoningEffort is not set
	// (matching Codex/OpenAI behavior where only reasoning models or
	// explicit opt-in enables thinking).
	if _, hasThinking := got["thinking"]; hasThinking {
		t.Fatalf("thinking should not be present without ReasoningEffort, got %#v", got["thinking"])
	}
	messages := got["messages"].([]interface{})
	first := messages[0].(map[string]interface{})
	if first["role"] != "user" || first["content"] != "hello" {
		t.Fatalf("messages[0] = %#v", first)
	}
}

func TestDeepSeekBuildRequestStreamingUsageAndOptions(t *testing.T) {
	temp := 0.2
	topP := 0.9
	description := "lookup a file"
	client := NewDeepSeekClient("test-key")
	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		types.NewUserText("return json"),
	}, SendOptions{
		Model:           "deepseek-chat",
		SystemPrompt:    "extra system",
		MaxTokens:       456,
		Temperature:     &temp,
		TopP:            &topP,
		StopSequences:   []string{"STOP"},
		ReasoningEffort: "high",
		Tools: []ToolDef{{
			Name:        "read_file",
			Description: &description,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
		}},
		ToolChoice: &ToolChoice{Type: "tool", Name: "read_file"},
	}, true)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	got := decodeDeepSeekRequestForTest(t, body)
	if got["model"] != "deepseek-chat" || got["stream"] != true {
		t.Fatalf("model/stream = %#v", got)
	}
	streamOptions := got["stream_options"].(map[string]interface{})
	if streamOptions["include_usage"] != true {
		t.Fatalf("stream_options.include_usage = %v", streamOptions["include_usage"])
	}
	thinking := got["thinking"].(map[string]interface{})
	if thinking["type"] != "enabled" {
		t.Fatalf("thinking.type = %v, want enabled", thinking["type"])
	}
	if thinking["budget_tokens"] != float64(16384) {
		t.Fatalf("budget_tokens = %v, want 16384 (for effort=high)", thinking["budget_tokens"])
	}
	if got["temperature"] != 0.2 || got["top_p"] != 0.9 || got["stop"] == nil {
		t.Fatalf("options missing: %#v", got)
	}
	tools := got["tools"].([]interface{})
	firstTool := tools[0].(map[string]interface{})
	if firstTool["type"] != "function" {
		t.Fatalf("tool type = %v", firstTool["type"])
	}
	choice := got["tool_choice"].(map[string]interface{})
	fn := choice["function"].(map[string]interface{})
	if choice["type"] != "function" || fn["name"] != "read_file" {
		t.Fatalf("tool_choice = %#v", choice)
	}
}

func TestDeepSeekBuildRequestJSONResponseFormat(t *testing.T) {
	client := NewDeepSeekClient("test-key")
	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{types.NewUserText("json")}, SendOptions{
		ResponseFormat: "json_object",
	}, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	got := decodeDeepSeekRequestForTest(t, body)
	format := got["response_format"].(map[string]interface{})
	if format["type"] != "json_object" {
		t.Fatalf("response_format.type = %v", format["type"])
	}
}

func TestDeepSeekBuildRequestReplaysPersistedAssistantReasoning(t *testing.T) {
	client := NewDeepSeekClient("test-key")
	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		types.NewUserText("question"),
		types.NewAssistant([]types.ContentBlock{
			types.NewReasoningBlock("step one. "),
			types.NewReasoningBlock("step two."),
			{Type: "text", Text: "answer"},
		}),
		types.NewUserText("follow up"),
	}, SendOptions{Model: "deepseek-chat"}, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	got := decodeDeepSeekRequestForTest(t, body)
	messages := got["messages"].([]interface{})
	if len(messages) != 3 {
		t.Fatalf("messages len = %d, want 3: %#v", len(messages), messages)
	}
	assistant := messages[1].(map[string]interface{})
	if assistant["role"] != "assistant" || assistant["content"] != "answer" {
		t.Fatalf("assistant message = %#v", assistant)
	}
	if assistant["reasoning_content"] != "step one. step two." {
		t.Fatalf("reasoning_content = %#v", assistant["reasoning_content"])
	}
}

func TestDeepSeekBuildRequestDoesNotSendReasoningForOtherRoles(t *testing.T) {
	client := NewDeepSeekClient("test-key")
	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{
			Role: types.MessageRoleUser,
			Blocks: []types.ContentBlock{
				types.NewReasoningBlock("user-private"),
				{Type: "text", Text: "hello"},
			},
		},
	}, SendOptions{Model: "deepseek-chat"}, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	got := decodeDeepSeekRequestForTest(t, body)
	messages := got["messages"].([]interface{})
	user := messages[0].(map[string]interface{})
	if _, ok := user["reasoning_content"]; ok {
		t.Fatalf("user message unexpectedly included reasoning_content: %#v", user)
	}
}

func TestDeepSeekBuildRequestDropsUnpairedToolHistoryAfterProviderSwitch(t *testing.T) {
	client := NewDeepSeekClient("test-key")
	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		types.NewUserText("before switch"),
		{
			Role:   types.MessageRoleTool,
			Blocks: []types.ContentBlock{{Type: "tool_result", ToolUseID: "codex-tool-1", Output: "old codex tool output"}},
		},
		types.NewUserText("continue on deepseek"),
	}, SendOptions{Model: "deepseek-chat"}, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	got := decodeDeepSeekRequestForTest(t, body)
	messages := got["messages"].([]interface{})
	if len(messages) != 2 {
		t.Fatalf("messages len = %d, want 2 after dropping unpaired tool result: %#v", len(messages), messages)
	}
	for _, item := range messages {
		msg := item.(map[string]interface{})
		if msg["role"] == "tool" {
			t.Fatalf("unpaired tool message was sent to DeepSeek: %#v", messages)
		}
	}
}

func TestDeepSeekBuildRequestCollapsesSystemMessagesToLeading(t *testing.T) {
	// DeepSeek can be pointed at a local vLLM server via DEEPSEEK_BASE_URL.
	// vLLM chat templates reject any request where a system message is not at
	// index 0 ("System message must be at the beginning."). A compaction
	// summary or renewed system context can leave a system-role message
	// mid-history; the request builder must fold every system message into one
	// leading message.
	client := NewDeepSeekClient("test-key")
	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		types.NewSystem([]types.ContentBlock{types.NewTextBlock("compaction summary")}),
		types.NewUserText("first turn"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("first answer")}),
		// Mid-history system message: this is the shape vLLM rejects.
		types.NewSystem([]types.ContentBlock{types.NewTextBlock("renewed system context")}),
		types.NewUserText("follow up"),
	}, SendOptions{
		Model:        "deepseek-chat",
		SystemPrompt: "runtime system prompt",
		MaxTokens:    64,
	}, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	got := decodeDeepSeekRequestForTest(t, body)
	messages := got["messages"].([]interface{})

	// Exactly one system message, and it must be at index 0.
	systemCount := 0
	for i, item := range messages {
		msg := item.(map[string]interface{})
		if msg["role"] == "system" {
			systemCount++
			if i != 0 {
				t.Fatalf("system message found at index %d, want 0: %#v", i, messages)
			}
		}
	}
	if systemCount != 1 {
		t.Fatalf("system message count = %d, want 1: %#v", systemCount, messages)
	}

	// All system content (runtime prompt + both history system messages) is
	// merged into the leading system message, preserving order.
	leading := messages[0].(map[string]interface{})
	wantContent := "runtime system prompt\n\ncompaction summary\n\nrenewed system context"
	if leading["content"] != wantContent {
		t.Fatalf("leading system content = %q, want %q", leading["content"], wantContent)
	}

	// Non-system messages keep their original relative order.
	restRoles := make([]string, 0, len(messages)-1)
	for _, item := range messages[1:] {
		msg := item.(map[string]interface{})
		restRoles = append(restRoles, msg["role"].(string))
	}
	wantRoles := []string{"user", "assistant", "user"}
	if len(restRoles) != len(wantRoles) {
		t.Fatalf("non-system message count = %d, want %d: %#v", len(restRoles), len(wantRoles), messages)
	}
	for i, role := range restRoles {
		if role != wantRoles[i] {
			t.Fatalf("non-system role[%d] = %q, want %q: %#v", i, role, wantRoles[i], messages)
		}
	}
}

func TestDeepSeekClientFromEnvMissingCredentials(t *testing.T) {
	t.Setenv(DeepSeekAPIKeyEnv, "")
	_, err := NewDeepSeekClientFromEnv()
	if err == nil || !strings.Contains(err.Error(), "DEEPSEEK_API_KEY") {
		t.Fatalf("error = %v, want DEEPSEEK_API_KEY", err)
	}
}

func TestDeepSeekSendMessagePostsChatCompletions(t *testing.T) {
	var requestPath string
	var authHeader string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestPath = r.URL.Path
		authHeader = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`))
	}))
	defer server.Close()

	client := NewDeepSeekClient("secret").WithBaseURL(server.URL).WithRetryPolicy(0, time.Millisecond, time.Millisecond)
	events, err := client.SendMessage([]types.ConversationMessage{types.NewUserText("hi")}, SendOptions{MaxTokens: 10})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if requestPath != "/chat/completions" || authHeader != "Bearer secret" {
		t.Fatalf("path/auth = %q/%q", requestPath, authHeader)
	}
	if textFromAssistantEvents(events) != "ok" {
		t.Fatalf("events = %#v", events)
	}
}

func TestDeepSeekSendMessageRetriesRetryableStatus(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"slow down","type":"rate_limit"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()

	client := NewDeepSeekClient("secret").WithBaseURL(server.URL).WithRetryPolicy(1, time.Millisecond, time.Millisecond)
	_, err := client.SendMessage([]types.ConversationMessage{types.NewUserText("hi")}, SendOptions{})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}

func TestParseDeepSeekChatCompletionResponseReasoningAndUsage(t *testing.T) {
	body := []byte(`{
		"choices":[{"message":{"role":"assistant","reasoning_content":"I should answer directly.","content":"final answer"},"finish_reason":"stop"}],
		"usage":{"prompt_tokens":10,"completion_tokens":7,"total_tokens":17,"prompt_cache_hit_tokens":4,"prompt_cache_miss_tokens":6,"completion_tokens_details":{"reasoning_tokens":3}}
	}`)
	events, err := parseDeepSeekChatCompletionResponse(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if events[0].Type != types.EventMessageStart || events[1].Type != types.EventReasoningDelta {
		t.Fatalf("first events = %#v", events[:2])
	}
	if textFromAssistantEvents(events) != "final answer" {
		t.Fatalf("text = %q", textFromAssistantEvents(events))
	}
	var usage *types.TokenUsage
	for _, event := range events {
		if event.Type == types.EventUsage {
			usage = event.Usage
		}
	}
	if usage == nil || usage.InputTokens != 6 || usage.CacheReadInput != 4 || usage.OutputTokens != 7 || usage.TotalTokens != 17 {
		t.Fatalf("usage = %#v", usage)
	}
}

func TestParseDeepSeekChatCompletionResponseToolCalls(t *testing.T) {
	body := []byte(`{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"README.md\"}"}}]},"finish_reason":"tool_calls"}]}`)
	events, err := parseDeepSeekChatCompletionResponse(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if events[1].Type != types.EventToolUse || events[1].ToolUseID != "call_1" || events[1].ToolName != "read_file" {
		t.Fatalf("tool event = %#v", events[1])
	}
	if events[1].ToolInput != `{"path":"README.md"}` {
		t.Fatalf("tool input = %q", events[1].ToolInput)
	}
	lastDelta := ""
	for _, event := range events {
		if event.Type == types.EventMessageDelta {
			lastDelta = event.StopReason
		}
	}
	if lastDelta != "tool_use" {
		t.Fatalf("stop reason = %q", lastDelta)
	}
}

func TestDeepSeekStreamMessageReasoningContentAndUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"think\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"answer\"},\"finish_reason\":\"stop\"}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":4,\"total_tokens\":9,\"prompt_cache_hit_tokens\":2,\"prompt_cache_miss_tokens\":3}}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	client := NewDeepSeekClient("secret").WithBaseURL(server.URL)
	ch, err := client.StreamMessage([]types.ConversationMessage{types.NewUserText("hi")}, SendOptions{})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	events := collectAssistantEventsForTest(ch)
	foundReasoning := false
	foundUsage := false
	for _, event := range events {
		if event.Type == types.EventReasoningDelta && event.TextDelta == "think" {
			foundReasoning = true
		}
		if event.Type == types.EventUsage && event.Usage != nil && event.Usage.TotalTokens == 9 {
			foundUsage = true
		}
	}
	if !foundReasoning || !foundUsage || textFromAssistantEvents(events) != "answer" {
		t.Fatalf("events = %#v", events)
	}
}

func TestDeepSeekStreamMessageMalformedSSEEmitsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {not-json}\n\n"))
	}))
	defer server.Close()
	client := NewDeepSeekClient("secret").WithBaseURL(server.URL)
	ch, err := client.StreamMessage([]types.ConversationMessage{types.NewUserText("hi")}, SendOptions{})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	events := collectAssistantEventsForTest(ch)
	if len(events) == 0 || events[len(events)-1].Type != "error" {
		t.Fatalf("events = %#v, want final error", events)
	}
}
