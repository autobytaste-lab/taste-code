package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// newTestClient creates a minimal client for testing without full config validation.
func newTestClient(t *testing.T, provider config.Provider, baseURL string) *Client {
	t.Helper()
	if envName := config.ProviderBaseURLEnv(provider); envName != "" {
		t.Setenv(envName, "")
	}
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
	if envName := config.ProviderBaseURLEnv(provider); envName != "" {
		t.Setenv(envName, "")
	}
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
		{config.ProviderOpenAI, "https://api.openai.com/v1"},
		{config.ProviderXAI, "https://api.x.ai/v1"},
		{config.ProviderDashScope, "https://dashscope.aliyuncs.com/compatible-mode/v1"},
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

func TestSharedHTTPClientDoesNotUseWholeRequestTimeout(t *testing.T) {
	client := newSharedHTTPClient()
	if client.Timeout != 0 {
		t.Fatalf("shared streaming client timeout = %v, want no whole-request timeout", client.Timeout)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T, want *http.Transport", client.Transport)
	}
	if transport.ResponseHeaderTimeout != 10*time.Minute {
		t.Fatalf("streaming client response-header timeout = %v, want 10m", transport.ResponseHeaderTimeout)
	}
}

func TestSharedHTTPClientUsesConfiguredWholeRequestTimeout(t *testing.T) {
	client := newSharedHTTPClient(2500 * time.Millisecond)
	if client.Timeout != 2500*time.Millisecond {
		t.Fatalf("shared streaming client timeout = %v, want 2500ms", client.Timeout)
	}
}

func TestClientCheckHealthUsesProviderModelsEndpoint(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-test")
	var gotPath string
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	if err := client.CheckHealth(context.Background()); err != nil {
		t.Fatalf("CheckHealth error: %v", err)
	}
	if gotPath != "/models" {
		t.Fatalf("health path = %q, want /models", gotPath)
	}
	if gotAuth != "Bearer sk-test" {
		t.Fatalf("Authorization = %q, want Bearer sk-test", gotAuth)
	}
}

func TestClientCheckHealthReportsHTTPFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad auth", http.StatusUnauthorized)
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	err := client.CheckHealth(context.Background())
	if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("CheckHealth error = %v, want HTTP 401", err)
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

func TestBuildRequestAnthropicIncludesTools(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderAnthropic, "", "claude-sonnet-4-20250514")
	desc := "Write a file"
	opts := SendOptions{
		Tools: []ToolDef{{
			Name:        "write_file",
			Description: &desc,
			InputSchema: json.RawMessage(`{"type":"object","required":["path","content"],"properties":{"path":{"type":"string"},"content":{"type":"string"}}}`),
		}},
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "write a file"}}},
	}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}
	tools, ok := req["tools"].([]interface{})
	if !ok || len(tools) != 1 {
		t.Fatalf("expected one Anthropic tool definition, got: %s", body)
	}
	tool := tools[0].(map[string]interface{})
	if tool["name"] != "write_file" {
		t.Fatalf("tool name = %v; want write_file", tool["name"])
	}
	if _, ok := tool["input_schema"]; !ok {
		t.Fatalf("tool missing input_schema: %v", tool)
	}
}

func TestBuildRequestOpenAIIncludesFunctionTools(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")
	desc := "Edit a file"
	opts := SendOptions{
		ToolChoice: &ToolChoice{Type: "auto"},
		Tools: []ToolDef{{
			Name:        "edit_file",
			Description: &desc,
			InputSchema: json.RawMessage(`{"type":"object","required":["path","old_string","new_string"],"properties":{"path":{"type":"string"}}}`),
		}},
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "edit a file"}}},
	}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}
	tools, ok := req["tools"].([]interface{})
	if !ok || len(tools) != 1 {
		t.Fatalf("expected one OpenAI tool definition, got: %s", body)
	}
	tool := tools[0].(map[string]interface{})
	if tool["type"] != "function" {
		t.Fatalf("tool type = %v; want function", tool["type"])
	}
	function := tool["function"].(map[string]interface{})
	if function["name"] != "edit_file" {
		t.Fatalf("function name = %v; want edit_file", function["name"])
	}
	if _, ok := function["parameters"]; !ok {
		t.Fatalf("function missing parameters: %v", function)
	}
	if req["tool_choice"] != "auto" {
		t.Fatalf("tool_choice = %v; want auto", req["tool_choice"])
	}
}

func TestBuildRequestOpenAINormalizesToolParametersProperties(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")
	desc := "Return structured output"
	opts := SendOptions{
		Tools: []ToolDef{{
			Name:        "structured_output",
			Description: &desc,
			InputSchema: json.RawMessage(`{"type":"object","additionalProperties":true}`),
		}},
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "return json"}}},
	}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}
	tool := req["tools"].([]interface{})[0].(map[string]interface{})
	function := tool["function"].(map[string]interface{})
	parameters := function["parameters"].(map[string]interface{})
	if parameters["type"] != "object" {
		t.Fatalf("parameters.type = %v; want object", parameters["type"])
	}
	if _, ok := parameters["properties"].(map[string]interface{}); !ok {
		t.Fatalf("parameters.properties missing or wrong type: %v", parameters)
	}
}

func TestBuildRequestOpenAINormalizesNestedObjectSchemas(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")
	desc := "Update todos"
	opts := SendOptions{
		Tools: []ToolDef{{
			Name:        "todo_write",
			Description: &desc,
			InputSchema: json.RawMessage(`{
				"type":"object",
				"properties":{
					"todos":{
						"type":"array",
						"items":{
							"type":"object",
							"properties":{"content":{"type":"string"}}
						}
					}
				}
			}`),
		}},
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "update todos"}}},
	}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}
	tool := req["tools"].([]interface{})[0].(map[string]interface{})
	function := tool["function"].(map[string]interface{})
	parameters := function["parameters"].(map[string]interface{})
	todos := parameters["properties"].(map[string]interface{})["todos"].(map[string]interface{})
	itemSchema := todos["items"].(map[string]interface{})
	if _, ok := itemSchema["properties"].(map[string]interface{}); !ok {
		t.Fatalf("nested item properties missing: %v", itemSchema)
	}
	if itemSchema["additionalProperties"] != false {
		t.Fatalf("nested item additionalProperties = %v; want false", itemSchema["additionalProperties"])
	}
}

func TestClientOpenAICompatibleEndpointAcceptsFullChatCompletionsBaseURL(t *testing.T) {
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte(`data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}` + "\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	client := newTestClientWithModel(t, config.ProviderOpenAI, server.URL+"/v1/chat/completions", "gpt-4o")
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	for range eventsCh {
	}

	if gotPath != "/v1/chat/completions" {
		t.Fatalf("request path = %q; want /v1/chat/completions", gotPath)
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

func TestClientGenerateTextOpenAICompatibleUsesNonStreamingAPI(t *testing.T) {
	var sawStream bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		sawStream, _ = body["stream"].(bool)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Which users should use the CLI first?"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":8}}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if sawStream {
		t.Fatal("GenerateText should send stream=false")
	}
	if got != "Which users should use the CLI first?" {
		t.Fatalf("text = %q", got)
	}
}

func TestClientGenerateTextOpenAICompatibleAcceptsArrayContentWithoutUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":[{"type":"text","text":"Which workflow should v1 prove first?"}]},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if got != "Which workflow should v1 prove first?" {
		t.Fatalf("text = %q", got)
	}
}

func TestClientGenerateTextOpenAICompatibleExtractsQuestionFromReasoningOnlyResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"","reasoning_content":"1. Analyze\n2. Final Selection:\n\"What single friction point should the CLI notes app remove first?\""},"finish_reason":"length"}],"usage":{"prompt_tokens":5,"completion_tokens":256}}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if got != "What single friction point should the CLI notes app remove first?" {
		t.Fatalf("text = %q", got)
	}
}

func TestClientGenerateTextOpenAICompatibleConsumesStreamingResponse(t *testing.T) {
	var sawStream bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		sawStream, _ = body["stream"].(bool)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Which users\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\" should v1 serve?\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":6,\"total_tokens\":11}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if sawStream {
		t.Fatal("GenerateText should request stream=false")
	}
	if got != "Which users should v1 serve?" {
		t.Fatalf("text = %q", got)
	}
}

func TestClientGenerateTextConsumesResponsesAPIStreamingResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.output_text.delta\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"Which workflow\"}\n\n")
		fmt.Fprint(w, "event: response.output_text.delta\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\" should GSD plan first?\"}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if got != "Which workflow should GSD plan first?" {
		t.Fatalf("text = %q", got)
	}
}

func TestClientGenerateTextConsumesAnthropicStyleStreamingResponseFromCompatProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: message_start\n")
		fmt.Fprint(w, "data: {\"type\":\"message_start\"}\n\n")
		fmt.Fprint(w, "event: content_block_delta\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Who should\"}}\n\n")
		fmt.Fprint(w, "event: content_block_delta\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\" use v1 first?\"}}\n\n")
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if got != "Who should use v1 first?" {
		t.Fatalf("text = %q", got)
	}
}

func TestClientGenerateTextAnthropicUsesNonStreamingAPI(t *testing.T) {
	var sawStream bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		sawStream, _ = body["stream"].(bool)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","content":[{"type":"text","text":"What should v1 prove?"}],"model":"claude-test","usage":{"input_tokens":5,"output_tokens":6}}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderAnthropic, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if sawStream {
		t.Fatal("GenerateText should send stream=false")
	}
	if got != "What should v1 prove?" {
		t.Fatalf("text = %q", got)
	}
}

func TestClientStreamingOpenAIRetriesWithBaseToolsAfterGateway500(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		var req map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		tools, _ := req["tools"].([]interface{})
		stream, _ := req["stream"].(bool)
		if requestCount == 1 {
			if len(tools) <= 7 {
				t.Fatalf("first request should contain the full tool list, got %d", len(tools))
			}
			if !stream {
				t.Fatal("first request should be streamed")
			}
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte("<html>Internal Server Error</html>"))
			return
		}

		if len(tools) != 1 {
			t.Fatalf("adaptive fallback request should contain only inferred write_file tool, got %d", len(tools))
		}
		tool := tools[0].(map[string]interface{})
		function := tool["function"].(map[string]interface{})
		if function["name"] != "write_file" {
			t.Fatalf("adaptive fallback tool = %v; want write_file", function["name"])
		}
		if requestCount == 2 {
			if !stream {
				t.Fatal("first fallback request should still be streamed")
			}
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte("<html>Internal Server Error</html>"))
			return
		}
		if stream {
			t.Fatal("second fallback request should disable streaming")
		}

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"chatcmpl_retry","choices":[{"message":{"role":"assistant","tool_calls":[{"id":"call_write","type":"function","function":{"name":"write_file","arguments":"{\"path\":\"readme.txt\",\"content\":\"hello\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	desc := "tool"
	opts := SendOptions{
		Tools: []ToolDef{
			{Name: "bash", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"command":{"type":"string"}}}`)},
			{Name: "read_file", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`)},
			{Name: "write_file", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"}}}`)},
			{Name: "edit_file", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"},"old_string":{"type":"string"},"new_string":{"type":"string"}}}`)},
			{Name: "glob_search", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"pattern":{"type":"string"}}}`)},
			{Name: "grep_search", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"pattern":{"type":"string"}}}`)},
			{Name: "tool_search", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}}}`)},
			{Name: "structured_output", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","additionalProperties":true}`)},
		},
	}

	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "create file"}}},
	}, opts)
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var got strings.Builder
	for evt := range eventsCh {
		if evt.Type == types.EventTextDelta {
			got.WriteString(evt.TextDelta)
		}
		if evt.Type == "error" {
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
	}
	if requestCount != 3 {
		t.Fatalf("request count = %d; want streamed and non-stream fallback retries", requestCount)
	}
	if got.String() != "" {
		t.Fatalf("streamed text = %q; want empty text for tool call response", got.String())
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

func TestClientStreamingOpenAIAccumulatesToolCallArgumentChunks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		events := []string{
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"bash","arguments":""}}]},"finish_reason":null}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\""}}]},"finish_reason":null}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"command"}}]},"finish_reason":null}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\":\"ls -la\"}"}}]},"finish_reason":"tool_calls"}]}`,
			`data: [DONE]`,
		}
		for _, event := range events {
			w.Write([]byte(event + "\n\n"))
		}
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "list files"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var toolEvents []types.AssistantEvent
	for evt := range eventsCh {
		if evt.Type == types.EventToolUse {
			toolEvents = append(toolEvents, evt)
		}
		if evt.Type == "error" {
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
	}
	if len(toolEvents) != 1 {
		t.Fatalf("tool events = %#v; want one accumulated tool call", toolEvents)
	}
	got := toolEvents[0]
	if got.ToolUseID != "call_1" || got.ToolName != "bash" || got.ToolInput != `{"command":"ls -la"}` {
		t.Fatalf("tool event = %+v; want accumulated bash call", got)
	}
}

func TestBuildRequestOpenAIDropsMalformedFragmentedToolCalls(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")
	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "create file"}}},
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{
			{Type: "tool_use", ToolUseID: "828590822", ToolName: "bash", ToolInput: ""},
			{Type: "tool_use", ToolInput: `{"`},
			{Type: "tool_use", ToolInput: `command`},
		}},
		types.NewToolResult("828590822", "bash", "Error: bash requires a command", true),
	}, SendOptions{})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	messages := req["messages"].([]interface{})
	assistant := messages[1].(map[string]interface{})
	toolCalls := assistant["tool_calls"].([]interface{})
	if len(toolCalls) != 1 {
		t.Fatalf("tool_calls = %#v; want only valid original call", toolCalls)
	}
	call := toolCalls[0].(map[string]interface{})
	function := call["function"].(map[string]interface{})
	if call["id"] != "828590822" || function["name"] != "bash" || function["arguments"] != "{}" {
		t.Fatalf("sanitized call = %#v", call)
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

func TestClientCapabilitiesFromConfigOverride(t *testing.T) {
	model := "local-multimodal"
	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: ptrString("openai"),
			ModelCapabilities: map[string]config.ModelCapabilityOverride{
				"local-multimodal": {
					Provider:     "openai",
					Capabilities: []string{"tool all", "reasoning", "text to image", "image to text", "text to audio"},
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	caps := client.Capabilities()
	for _, cap := range []ModelCapability{CapabilityToolCall, CapabilityReasoning, CapabilityTextToImage, CapabilityImageOutput, CapabilityImageToText, CapabilityVision, CapabilityTextToAudio, CapabilityAudioOutput} {
		if !caps.Has(cap) {
			t.Fatalf("client capabilities missing %s: %+v", cap, caps.Capabilities)
		}
	}
}

func TestClientOpenAIBaseURLEnvOverridesConfig(t *testing.T) {
	configURL := "https://settings.example.com/v1"
	envURL := "http://localhost:12345/v1"
	model := "gpt-4o"
	t.Setenv("OPENAI_BASE_URL", envURL)

	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: ptrString("openai"),
			BaseURL:         &configURL,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.BaseURL() != envURL {
		t.Fatalf("base URL = %q, want OPENAI_BASE_URL %q", client.BaseURL(), envURL)
	}
}

func TestNewClientHTTPClientTimeoutFromConfig(t *testing.T) {
	model := "gpt-4o"
	timeoutURL := "http://localhost:8080/v1"
	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: ptrString("openai"),
			BaseURL:         &timeoutURL,
			HTTPClient:      config.HTTPClientConfig{TimeoutMS: 12_345},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.httpClient.Timeout != 12345*time.Millisecond {
		t.Fatalf("http client timeout = %v, want 12345ms", client.httpClient.Timeout)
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
