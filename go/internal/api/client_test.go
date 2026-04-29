package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// newTestClient creates a minimal client for testing without full config validation.
func newTestClient(t *testing.T, provider config.Provider, baseURL string) *Client {
	t.Helper()
	model := "claude-sonnet-4-20250514"
	featureCfg := config.RuntimeFeatureConfig{
		Model:           &model,
		DefaultProvider: ptrString(provider.String()),
	}
	if baseURL != "" {
		featureCfg.BaseURL = &baseURL
	}
	cfg := &config.RuntimeConfig{
		Merged:        make(map[string]interface{}),
		FeatureConfig: featureCfg,
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	return client
}

func newTestClientWithModel(t *testing.T, provider config.Provider, baseURL string, model string) *Client {
	t.Helper()
	featureCfg := config.RuntimeFeatureConfig{
		Model:           &model,
		DefaultProvider: ptrString(provider.String()),
	}
	if baseURL != "" {
		featureCfg.BaseURL = &baseURL
	}
	cfg := &config.RuntimeConfig{
		Merged:        make(map[string]interface{}),
		FeatureConfig: featureCfg,
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	return client
}

func TestDefaultBaseURL(t *testing.T) {
	tests := []struct {
		provider config.Provider
		want     string
	}{
		{config.ProviderAnthropic, "https://api.anthropic.com"},
		{config.ProviderOpenAI, "https://api.openai.com"},
		{config.ProviderXAI, "https://api.x.ai"},
		{config.ProviderDashScope, "https://dashscope.aliyuncs.com/compatible-mode"},
	}

	for _, tt := range tests {
		t.Run(tt.provider.String(), func(t *testing.T) {
			got := defaultBaseURL(tt.provider)
			if got != tt.want {
				t.Errorf("defaultBaseURL(%q) = %q, want %q", tt.provider, got, tt.want)
			}
		})
	}

	// Unknown provider falls back to Anthropic
	if got := defaultBaseURL(config.Provider(99)); got != "https://api.anthropic.com" {
		t.Errorf("defaultBaseURL(unknown) = %q, want https://api.anthropic.com", got)
	}
}

func TestEstimateTokens(t *testing.T) {
	client := newTestClient(t, config.ProviderAnthropic, "")

	messages := []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello world"}}},
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{{Type: "text", Text: "Hi there!"}}},
	}

	tokens := client.EstimateTokens(messages)
	if tokens <= 0 {
		t.Errorf("estimated tokens = %d, want > 0", tokens)
	}

	// Rough check: "Hello world" is ~3 tokens, "Hi there!" is ~2 tokens + role overheads
	expectedMin := (len("Hello world")/4 + 3) + (len("Hi there!")/4 + 3)
	if tokens < expectedMin {
		t.Errorf("estimated tokens = %d, want at least %d", tokens, expectedMin)
	}
}

func TestBuildRequestAnthropic(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderAnthropic, "", "claude-sonnet-4-20250514")

	opts := SendOptions{
		SystemPrompt: "You are helpful.",
		MaxTokens:    1024,
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}

	if req["model"] != "claude-sonnet-4-20250514" {
		t.Errorf("model = %v, want claude-sonnet-4-20250514", req["model"])
	}

	if req["max_tokens"].(float64) != 1024 {
		t.Errorf("max_tokens = %v, want 1024", req["max_tokens"])
	}

	if !req["stream"].(bool) {
		t.Error("stream should be true")
	}

	if req["system"] != "You are helpful." {
		t.Errorf("system prompt = %v, want 'You are helpful.'", req["system"])
	}

	messages := req["messages"].([]interface{})
	if len(messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(messages))
	}

	msg := messages[0].(map[string]interface{})
	if msg["role"] != "user" {
		t.Errorf("message role = %v, want user", msg["role"])
	}
}

func TestBuildRequestOpenAI(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")

	opts := SendOptions{
		SystemPrompt: "You are helpful.",
		MaxTokens:    512,
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	json.Unmarshal(body, &req)

	messages := req["messages"].([]interface{})
	if len(messages) != 2 {
		t.Fatalf("expected 2 messages (system + user), got %d", len(messages))
	}

	sysMsg := messages[0].(map[string]interface{})
	if sysMsg["role"] != "system" {
		t.Errorf("system message role = %v, want system", sysMsg["role"])
	}

	userMsg := messages[1].(map[string]interface{})
	if userMsg["role"] != "user" {
		t.Errorf("user message role = %v, want user", userMsg["role"])
	}
	if userMsg["content"] != "Hello" {
		t.Errorf("user message content = %v, want Hello", userMsg["content"])
	}
	if _, ok := userMsg["blocks"]; ok {
		t.Fatalf("OpenAI wire message must not include internal blocks field: %+v", userMsg)
	}
}

func TestBuildRequestDefaultsMaxTokensWhenUnset(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if req["max_tokens"] != float64(4096) {
		t.Fatalf("max_tokens = %v, want 4096; body=%s", req["max_tokens"], body)
	}
}

func TestBuildRequestOpenAITranslatesToolConversation(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Run ls"}}},
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{
			{Type: "tool_use", ToolUseID: "call_1", ToolName: "bash", ToolInput: `{"command":"ls"}`},
		}},
		types.NewToolResult("call_1", "bash", "file1\nfile2", false),
	}, SendOptions{MaxTokens: 512})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	messages := req["messages"].([]interface{})
	if len(messages) != 3 {
		t.Fatalf("messages len = %d, want 3: %s", len(messages), body)
	}

	userMsg := messages[0].(map[string]interface{})
	if userMsg["role"] != "user" || userMsg["content"] != "Run ls" {
		t.Fatalf("bad user message: %+v", userMsg)
	}
	if _, ok := userMsg["blocks"]; ok {
		t.Fatalf("user message leaked internal blocks: %+v", userMsg)
	}

	assistantMsg := messages[1].(map[string]interface{})
	if assistantMsg["role"] != "assistant" {
		t.Fatalf("assistant role = %v", assistantMsg["role"])
	}
	toolCalls, ok := assistantMsg["tool_calls"].([]interface{})
	if !ok || len(toolCalls) != 1 {
		t.Fatalf("assistant tool_calls = %#v, want one call", assistantMsg["tool_calls"])
	}
	if assistantMsg["content"] != "" {
		t.Fatalf("assistant content = %#v, want empty string", assistantMsg["content"])
	}

	toolMsg := messages[2].(map[string]interface{})
	if toolMsg["role"] != "tool" || toolMsg["tool_call_id"] != "call_1" || toolMsg["content"] != "file1\nfile2" {
		t.Fatalf("bad tool message: %+v", toolMsg)
	}
}

func TestBuildRequestWithTemperature(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderAnthropic, "", "claude-sonnet-4-20250514")

	temp := 0.7
	opts := SendOptions{
		Temperature: &temp,
	}

	body, err := client.buildRequest([]types.ConversationMessage{}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	json.Unmarshal(body, &req)

	if gotTemp, ok := req["temperature"].(float64); !ok || gotTemp != 0.7 {
		t.Errorf("temperature = %v, want 0.7", req["temperature"])
	}
}

func TestBuildRequestWithStopSequences(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderAnthropic, "", "claude-sonnet-4-20250514")

	opts := SendOptions{
		StopSequences: []string{"\n\n", "END"},
	}

	body, err := client.buildRequest([]types.ConversationMessage{}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	json.Unmarshal(body, &req)

	stopSeqs := req["stop_sequences"].([]interface{})
	if len(stopSeqs) != 2 {
		t.Fatalf("expected 2 stop sequences, got %d", len(stopSeqs))
	}
}

// Test SSE parsing with a mock HTTP server
func TestClientStreaming(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")

		if r.Header.Get("x-api-key") != "" {
			// API key present (from config)
		}
		if r.Header.Get("anthropic-version") != "2023-06-01" {
			t.Errorf("wrong anthropic version: %s", r.Header.Get("anthropic-version"))
		}

		events := []string{
			`data: {"type":"message_start","message":{"id":"msg_123","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":10,"output_tokens":1}}}`,
			`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello"}}`,
			`data: {"type":"message_stop"}`,
		}

		for _, event := range events {
			w.Write([]byte(event + "\n\n"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderAnthropic, server.URL)

	ctx := context.Background()
	eventsCh, err := client.SendMessage(ctx, []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var eventTypes []string
	for evt := range eventsCh {
		eventTypes = append(eventTypes, string(evt.Type))
	}

	if len(eventTypes) < 2 {
		t.Errorf("expected at least 2 events, got %d: %v", len(eventTypes), eventTypes)
	}

	if len(eventTypes) > 0 && eventTypes[0] != "text_delta" {
		t.Errorf("first event type = %q, want text_delta", eventTypes[0])
	}

	if len(eventTypes) > 0 && eventTypes[len(eventTypes)-1] != "message_stop" {
		t.Errorf("last event type = %q, want message_stop", eventTypes[len(eventTypes)-1])
	}
}

func TestClientStreamingOpenAI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")

		events := []string{
			`data: {"choices":[{"delta":{"role":"assistant","content":"Hi"},"finish_reason":null}]}`,
			`data: {"choices":[{"delta":{"content":" there"},"finish_reason":null}]}`,
			`data: {"choices":[{"delta":{},"finish_reason":"stop"}]}`,
			`data: {"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}}`,
			`data: [DONE]`,
		}

		for _, event := range events {
			w.Write([]byte(event + "\n\n"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)

	ctx := context.Background()
	eventsCh, err := client.SendMessage(ctx, []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var textDeltas []string
	for evt := range eventsCh {
		if evt.Type == "text_delta" {
			textDeltas = append(textDeltas, evt.TextDelta)
		}
	}

	expected := []string{"Hi", " there"}
	if len(textDeltas) != len(expected) {
		t.Errorf("got %d text deltas: %v, want %d: %v", len(textDeltas), textDeltas, len(expected), expected)
	} else {
		for i, got := range textDeltas {
			if got != expected[i] {
				t.Errorf("delta[%d] = %q, want %q", i, got, expected[i])
			}
		}
	}
}

func TestClientStreamingOpenAIDataWithoutSpace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		events := []string{
			`data:{"choices":[{"delta":{"role":"assistant","content":"Hi"},"finish_reason":null}]}`,
			`data:{"choices":[{"delta":{"content":" there"},"finish_reason":null}]}`,
			`data:[DONE]`,
		}
		for _, event := range events {
			w.Write([]byte(event + "\n\n"))
		}
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var got strings.Builder
	for evt := range eventsCh {
		if evt.Type == types.EventTextDelta {
			got.WriteString(evt.TextDelta)
		}
	}
	if got.String() != "Hi there" {
		t.Fatalf("streamed text = %q, want Hi there", got.String())
	}
}

func TestClientStreamingOpenAINonSSEJSONFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"id": "msg-123",
			"model": "gpt-4",
			"choices": [{"message": {"role": "assistant", "content": "fallback text"}, "finish_reason": "stop"}],
			"usage": {"prompt_tokens": 3, "completion_tokens": 2, "total_tokens": 5}
		}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var got strings.Builder
	for evt := range eventsCh {
		if evt.Type == types.EventTextDelta {
			got.WriteString(evt.TextDelta)
		}
	}
	if got.String() != "fallback text" {
		t.Fatalf("fallback text = %q, want fallback text", got.String())
	}
}

func TestClientHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		w.Write([]byte(`{"error":{"message":"Invalid API key"}}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderAnthropic, server.URL)

	ctx := context.Background()
	eventsCh, err := client.SendMessage(ctx, []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var foundError bool
	for evt := range eventsCh {
		if evt.Type == "error" && strings.Contains(evt.TextDelta, "HTTP 401") {
			foundError = true
		}
	}
	if !foundError {
		t.Error("expected error event with HTTP 401 in text delta")
	}
}

func TestClientModelFromConfig(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderAnthropic, "", "claude-3-opus-20240229")

	if client.Model() != "claude-3-opus-20240229" {
		t.Errorf("model = %q, want claude-3-opus-20240229", client.Model())
	}

	if client.Provider() != config.ProviderAnthropic {
		t.Errorf("provider = %v, want ProviderAnthropic", client.Provider())
	}
}

func TestClientBaseURLFromConfig(t *testing.T) {
	customURL := "http://localhost:8080"
	client := newTestClientWithModel(t, config.ProviderAnthropic, customURL, "model")

	if client.BaseURL() != customURL {
		t.Errorf("base URL = %q, want %q", client.BaseURL(), customURL)
	}
}

func TestNewClientValidConfig(t *testing.T) {
	model := "claude-sonnet-4"
	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: ptrString("anthropic"),
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

func TestNewTextDeltaEvent(t *testing.T) {
	evt := types.NewTextDeltaEvent("Hello world")
	if evt.Type != "text_delta" {
		t.Errorf("type = %q, want text_delta", evt.Type)
	}
	if evt.TextDelta != "Hello world" {
		t.Errorf("text_delta = %q, want 'Hello world'", evt.TextDelta)
	}
}

func TestNewToolUseEvent(t *testing.T) {
	evt := types.NewToolUseEvent("tool_1", "bash", `{"cmd":"ls"}`)
	if evt.Type != "tool_use" {
		t.Errorf("type = %q, want tool_use", evt.Type)
	}
	if evt.ToolName != "bash" {
		t.Errorf("tool_name = %q, want bash", evt.ToolName)
	}
	if evt.ToolInput != `{"cmd":"ls"}` {
		t.Errorf("tool_input = %q, want '{\"cmd\":\"ls\"}'", evt.ToolInput)
	}
}

func TestNewUsageEvent(t *testing.T) {
	usage := types.TokenUsage{
		InputTokens:    10,
		OutputTokens:   20,
		CacheReadInput: 5,
		CacheCreation:  3,
	}
	evt := types.NewUsageEvent(usage)
	if evt.Type != "usage" {
		t.Errorf("type = %q, want usage", evt.Type)
	}
	if evt.Usage.InputTokens != 10 {
		t.Errorf("input_tokens = %d, want 10", evt.Usage.InputTokens)
	}
	if evt.Usage.OutputTokens != 20 {
		t.Errorf("output_tokens = %d, want 20", evt.Usage.OutputTokens)
	}
}

func TestNewMessageStopEvent(t *testing.T) {
	evt := types.NewMessageStopEvent()
	if evt.Type != "message_stop" {
		t.Errorf("type = %q, want message_stop", evt.Type)
	}
}
