package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestOpenAiCompatConfig(t *testing.T) {
	var cfg OpenAiCompatConfig
	tests := []struct {
		name     string
		config   OpenAiCompatConfig
		expected string
	}{
		{"xai", cfg.xai(), "xAI"},
		{"openai", cfg.openai(), "OpenAI"},
		{"dashscope", cfg.dashscope(), "DashScope"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.config.ProviderName != tt.expected {
				t.Errorf("ProviderName = %q, want %q", tt.config.ProviderName, tt.expected)
			}
		})
	}

	// Test xai config values
	xai := cfg.xai()
	if xai.APIKeyEnv != "XAI_API_KEY" {
		t.Errorf("expected XAI_API_KEY, got %s", xai.APIKeyEnv)
	}
	if xai.DefaultBaseURL != DefaultXAIBaseURL {
		t.Errorf("expected %s, got %s", DefaultXAIBaseURL, xai.DefaultBaseURL)
	}
	if xai.MaxRequestBodyBytes != XAIMaxRequestBodyBytes {
		t.Errorf("expected %d, got %d", XAIMaxRequestBodyBytes, xai.MaxRequestBodyBytes)
	}

	openai := cfg.openai()
	if openai.DefaultBaseURL != DefaultOpenAIBaseURL {
		t.Errorf("expected %s, got %s", DefaultOpenAIBaseURL, openai.DefaultBaseURL)
	}
	if openai.MaxRequestBodyBytes != OpenAIMaxRequestBodyBytes {
		t.Errorf("expected %d, got %d", OpenAIMaxRequestBodyBytes, openai.MaxRequestBodyBytes)
	}

	dashscope := cfg.dashscope()
	if dashscope.DefaultBaseURL != DefaultDashScopeBaseURL {
		t.Errorf("expected %s, got %s", DefaultDashScopeBaseURL, dashscope.DefaultBaseURL)
	}
	if dashscope.MaxRequestBodyBytes != DashScopeMaxRequestBodyBytes {
		t.Errorf("expected %d, got %d", DashScopeMaxRequestBodyBytes, dashscope.MaxRequestBodyBytes)
	}
}

func TestNewOpenAiCompatClient(t *testing.T) {
	config := OpenAiCompatConfig{
		ProviderName:   "test-provider",
		DefaultBaseURL: "https://test.api.com/v1",
		APIKeyEnv:      "TEST_API_KEY",
		BaseURLEnv:     "TEST_BASE_URL",
	}

	client := NewOpenAiCompatClient("test-api-key", config)
	if client == nil {
		t.Fatal("expected non-nil client")
	}
	if client.BaseURL() != "https://test.api.com/v1" {
		t.Errorf("BaseURL = %q, want %q", client.BaseURL(), "https://test.api.com/v1")
	}

	// Test WithBaseURL
	client2 := client.WithBaseURL("https://custom.api.com/v1")
	if client2.BaseURL() != "https://custom.api.com/v1" {
		t.Errorf("expected custom base URL, got %s", client2.BaseURL())
	}

	// Test WithRetryPolicy
	client3 := client.WithRetryPolicy(5, 500*time.Millisecond, 30*time.Second)
	if client3.maxRetries != 5 {
		t.Errorf("expected maxRetries 5, got %d", client3.maxRetries)
	}
}

func TestNewOpenAiCompatClientFromEnv(t *testing.T) {
	os.Setenv("TEST_API_KEY", "env-api-key")
	defer os.Unsetenv("TEST_API_KEY")

	config := OpenAiCompatConfig{
		ProviderName:   "test-provider",
		DefaultBaseURL: "https://test.api.com/v1",
		APIKeyEnv:      "TEST_API_KEY",
		BaseURLEnv:     "TEST_BASE_URL",
	}

	client, err := NewOpenAiCompatClientFromEnv(config)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client == nil {
		t.Fatal("expected non-nil client")
	}

	// Test missing credentials
	os.Unsetenv("TEST_API_KEY")
	_, err = NewOpenAiCompatClientFromEnv(config)
	if err == nil {
		t.Fatal("expected error for missing credentials")
	}
}

func TestOpenAiCompatBuildChatCompletionRequestUsesOptionModel(t *testing.T) {
	config := OpenAiCompatConfig{
		ProviderName:        "OpenAI",
		DefaultBaseURL:      "https://api.example.com/v1",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}
	client := NewOpenAiCompatClient("test-api-key", config)

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{Model: "openai/gpt-4o", MaxTokens: 16}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if req["model"] != "gpt-4o" {
		t.Fatalf("model = %v, want gpt-4o; body=%s", req["model"], body)
	}
	messages := req["messages"].([]interface{})
	userMsg := messages[0].(map[string]interface{})
	if userMsg["content"] != "Hello" {
		t.Fatalf("user content = %v, want Hello", userMsg["content"])
	}
}

func TestOpenAiCompatBuildChatCompletionRequestDefaultsMaxTokens(t *testing.T) {
	config := OpenAiCompatConfig{
		ProviderName:        "OpenAI",
		DefaultBaseURL:      "https://api.example.com/v1",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}
	client := NewOpenAiCompatClient("test-api-key", config)

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{Model: "gpt-4o"}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if req["max_tokens"] != float64(4096) {
		t.Fatalf("max_tokens = %v, want 4096; body=%s", req["max_tokens"], body)
	}
}

func TestChatCompletionsEndpoint(t *testing.T) {
	tests := []struct {
		input  string
		output string
	}{
		{"https://api.openai.com/v1", "https://api.openai.com/v1/chat/completions"},
		{"https://api.openai.com/v1/", "https://api.openai.com/v1/chat/completions"},
		{"https://api.openai.com/v1/chat/completions", "https://api.openai.com/v1/chat/completions"},
		{"http://192.168.100.214:8000", "http://192.168.100.214:8000/v1/chat/completions"},
		{"http://192.168.100.214:8000/v1", "http://192.168.100.214:8000/v1/chat/completions"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := chatCompletionsEndpoint(tt.input)
			if got != tt.output {
				t.Errorf("chatCompletionsEndpoint(%q) = %q, want %q", tt.input, got, tt.output)
			}
		})
	}
}

func TestOpenAIResponsesEndpoint(t *testing.T) {
	tests := []struct {
		input  string
		output string
	}{
		{"https://api.openai.com/v1", "https://api.openai.com/v1/responses"},
		{"https://api.openai.com/v1/", "https://api.openai.com/v1/responses"},
		{"https://api.openai.com/v1/responses", "https://api.openai.com/v1/responses"},
		{"http://192.168.100.214:8000", "http://192.168.100.214:8000/v1/responses"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := openAIResponsesEndpoint(tt.input)
			if got != tt.output {
				t.Errorf("openAIResponsesEndpoint(%q) = %q, want %q", tt.input, got, tt.output)
			}
		})
	}
}

func TestOpenAICompatibleModelsEndpointAddsV1ForVLLM(t *testing.T) {
	got := openAICompatibleModelsEndpoint("http://192.168.100.214:8000")
	want := "http://192.168.100.214:8000/v1/models"
	if got != want {
		t.Fatalf("openAICompatibleModelsEndpoint = %q, want %q", got, want)
	}
}

func TestProviderFromEndpointTypeAcceptsVLLM(t *testing.T) {
	provider, ok := providerFromEndpointType("vllm")
	if !ok {
		t.Fatal("providerFromEndpointType(vllm) did not report an explicit match")
	}
	if provider.String() != "openai" {
		t.Fatalf("providerFromEndpointType(vllm) = %s, want openai", provider.String())
	}
}

func TestTranslateMessage(t *testing.T) {
	model := "gpt-4"

	t.Run("assistant text only", func(t *testing.T) {
		msg := types.ConversationMessage{
			Role:   types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{{Type: "text", Text: "Hello world"}},
		}
		result := translateMessage(&msg, model)
		if len(result) != 1 {
			t.Fatalf("expected 1 result, got %d", len(result))
		}
		if result[0]["role"] != "assistant" {
			t.Errorf("expected role 'assistant', got %v", result[0]["role"])
		}
		if result[0]["content"] != "Hello world" {
			t.Errorf("expected content 'Hello world', got %v", result[0]["content"])
		}
	})

	t.Run("assistant with tool calls", func(t *testing.T) {
		msg := types.ConversationMessage{
			Role: types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{
				{Type: "text", Text: "Let me check"},
				{Type: "tool_use", ToolName: "bash", ToolInput: `{"command":"ls"}`, ToolUseID: "tool-123"},
			},
		}
		result := translateMessage(&msg, model)
		if len(result) != 1 {
			t.Fatalf("expected 1 result, got %d", len(result))
		}
		tcArr, ok := result[0]["tool_calls"].([]interface{})
		if !ok || len(tcArr) != 1 {
			t.Fatal("expected tool_calls array with 1 element")
		}
		tcMap := tcArr[0].(map[string]interface{})
		if tcMap["id"] != "tool-123" {
			t.Errorf("expected tool id 'tool-123', got %v", tcMap["id"])
		}
		if tcMap["function"].(map[string]interface{})["name"] != "bash" {
			t.Error("expected function name 'bash'")
		}
	})

	t.Run("tool result", func(t *testing.T) {
		msg := types.ConversationMessage{
			Role:   types.MessageRoleTool,
			Blocks: []types.ContentBlock{{Type: "tool_result", Output: "file1\nfile2", ToolUseID: "tool-123"}},
		}
		result := translateMessage(&msg, model)
		if len(result) != 1 {
			t.Fatalf("expected 1 result, got %d", len(result))
		}
		if result[0]["role"] != "tool" {
			t.Errorf("expected role 'tool', got %v", result[0]["role"])
		}
	})

	t.Run("user message", func(t *testing.T) {
		msg := types.ConversationMessage{
			Role:   types.MessageRoleUser,
			Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}},
		}
		result := translateMessage(&msg, model)
		if len(result) != 1 {
			t.Fatalf("expected 1 result, got %d", len(result))
		}
	})

	t.Run("empty assistant returns nil", func(t *testing.T) {
		msg := types.ConversationMessage{
			Role:   types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{},
		}
		result := translateMessage(&msg, model)
		if result != nil {
			t.Error("expected nil for empty assistant message")
		}
	})

	// Test kimi model rejects is_error field
	kimiModel := "kimi-k2.5"
	msg := types.ConversationMessage{
		Role:   types.MessageRoleTool,
		Blocks: []types.ContentBlock{{Type: "tool_result", Output: "result", ToolUseID: "tool-123"}},
	}
	result := translateMessage(&msg, kimiModel)
	if _, ok := result[0]["is_error"]; ok {
		t.Error("kimi model should not have is_error field")
	}

	// Test non-kimi model includes is_error field
	msg2 := types.ConversationMessage{
		Role:   types.MessageRoleTool,
		Blocks: []types.ContentBlock{{Type: "tool_result", Output: "result", ToolUseID: "tool-123"}},
	}
	result2 := translateMessage(&msg2, model)
	if _, ok := result2[0]["is_error"]; !ok {
		t.Error("non-kimi model should have is_error field")
	}
}

func TestSanitizeToolMessagePairing(t *testing.T) {
	tests := []struct {
		name     string
		input    []map[string]interface{}
		expected int // expected length of output
	}{
		{
			name: "valid pairing",
			input: []map[string]interface{}{
				{"role": "assistant", "tool_calls": []interface{}{map[string]interface{}{"id": "tool-1"}}},
				{"role": "tool", "tool_call_id": "tool-1"},
			},
			expected: 2,
		},
		{
			name: "orphaned tool message dropped",
			input: []map[string]interface{}{
				{"role": "assistant"}, // no tool_calls
				{"role": "tool", "tool_call_id": "tool-1"},
			},
			expected: 1,
		},
		{
			name: "tool message without preceding assistant kept (not sanitized)",
			input: []map[string]interface{}{
				{"role": "user"},
				{"role": "tool", "tool_call_id": "tool-1"},
			},
			expected: 2, // not dropped because preceding is user, not assistant
		},
		{
			name: "multiple tool calls paired correctly",
			input: []map[string]interface{}{
				{"role": "assistant", "tool_calls": []interface{}{
					map[string]interface{}{"id": "tool-1"},
					map[string]interface{}{"id": "tool-2"},
				}},
				{"role": "tool", "tool_call_id": "tool-1"},
				{"role": "tool", "tool_call_id": "tool-2"},
			},
			expected: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := sanitizeToolMessagePairing(tt.input)
			if len(result) != tt.expected {
				t.Errorf("expected %d messages, got %d", tt.expected, len(result))
			}
		})
	}

	// Test empty input
	result := sanitizeToolMessagePairing([]map[string]interface{}{})
	if len(result) != 0 {
		t.Error("expected empty result for empty input")
	}
}

func TestOpenAICompatIsReasoningModel(t *testing.T) {
	tests := []struct {
		model  string
		expect bool
	}{
		{"o1-preview", true},
		{"o3-mini", true},
		{"o4-standard", true},
		{"grok-3-mini", true},
		{"qwen-qwq-32b", true},
		{"qwq-32b", true},
		{"deepseek-thinking-v3", true},
		// Not reasoning models
		{"claude-opus-4", false},
		{"gpt-4-turbo", false},
		{"grok-3", false},
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			got := isReasoningModel(tt.model)
			if got != tt.expect {
				t.Errorf("isReasoningModel(%q) = %v, want %v", tt.model, got, tt.expect)
			}
		})
	}

	// Test with provider prefix
	t.Run("with openai prefix", func(t *testing.T) {
		if !isReasoningModel("openai/o3-mini") {
			t.Error("expected true for openai/o3-mini")
		}
	})
}

func TestModelRejectsIsErrorField(t *testing.T) {
	tests := []struct {
		model  string
		expect bool
	}{
		{"kimi-k2.5", true},
		{"kimi/k1.5", true},
		{"KIMI-TEST", true}, // case insensitive
		{"claude-opus", false},
		{"gpt-4", false},
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			got := modelRejectsIsErrorField(tt.model)
			if got != tt.expect {
				t.Errorf("modelRejectsIsErrorField(%q) = %v, want %v", tt.model, got, tt.expect)
			}
		})
	}
}

func TestStripRoutingPrefixOpenAICompat(t *testing.T) {
	tests := []struct {
		input  string
		output string
	}{
		{"openai/gpt-4", "gpt-4"},
		{"xai/grok-3", "grok-3"},
		{"qwen/qwq-32b", "qwq-32b"},
		{"kimi/k2.5", "k2.5"},
		{"claude-opus-4", "claude-opus-4"}, // no prefix to strip
		{"unknown/model", "unknown/model"}, // unknown prefix not stripped
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := stripRoutingPrefix(tt.input)
			if got != tt.output {
				t.Errorf("stripRoutingPrefix(%q) = %q, want %q", tt.input, got, tt.output)
			}
		})
	}
}

func TestReadBaseURLOrDefault(t *testing.T) {
	os.Setenv("TEST_BASE_URL", "https://custom.api.com/v1")
	defer os.Unsetenv("TEST_BASE_URL")

	config := OpenAiCompatConfig{
		BaseURLEnv:     "TEST_BASE_URL",
		DefaultBaseURL: "https://default.api.com/v1",
	}

	got := readBaseURLOrDefault(config)
	if got != "https://custom.api.com/v1" {
		t.Errorf("expected custom URL, got %s", got)
	}

	os.Unsetenv("TEST_BASE_URL")
	got2 := readBaseURLOrDefault(config)
	if got2 != "https://default.api.com/v1" {
		t.Errorf("expected default URL, got %s", got2)
	}
}

func TestNormalizeFinishReason(t *testing.T) {
	tests := []struct {
		input  string
		output string
	}{
		{"stop", "end_turn"},
		{"tool_calls", "tool_use"},
		{"length", "length"}, // passthrough
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := normalizeFinishReason(tt.input)
			if got != tt.output {
				t.Errorf("normalizeFinishReason(%q) = %q, want %q", tt.input, got, tt.output)
			}
		})
	}
}

func TestParseToolArguments(t *testing.T) {
	tests := []struct {
		input    string
		expected interface{}
	}{
		{`{"path": "test.txt"}`, map[string]interface{}{"path": "test.txt"}},
		{`not json`, map[string]interface{}{"raw": "not json"}},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := parseToolArguments(tt.input)
			if !equalInterface(result, tt.expected) {
				t.Errorf("parseToolArguments(%q) = %v, want %v", tt.input, result, tt.expected)
			}
		})
	}
}

func TestNextSSEFrame(t *testing.T) {
	buf := []byte(`event: message_start

data: {"type":"message_start"}

`)
	frame := nextSSEFrame(&buf)
	if !strings.Contains(frame, "message_start") {
		t.Errorf("expected frame containing 'message_start', got %q", frame)
	}
}

func TestParseErrorResponse(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		expected string
	}{
		{
			name:     "structured error",
			status:   400,
			body:     `{"error": {"message": "bad request"}}`,
			expected: "bad request",
		},
		{
			name:     "unstructured error",
			status:   500,
			body:     `Internal Server Error`,
			expected: "Internal Server Error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := parseErrorResponse(tt.status, tt.body, "test-provider")
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.expected) {
				t.Errorf("error message should contain %q, got: %s", tt.expected, err.Error())
			}
		})
	}
}

func TestSuggestedActionForStatus(t *testing.T) {
	tests := []struct {
		status   int
		expected string
	}{
		{401, "Check API key is set correctly and has not expired"},
		{403, "Verify API key has required permissions for this operation"},
		{413, "Reduce prompt size or context window before retrying"},
		{429, "Wait a moment before retrying; consider reducing request rate"},
		{500, "Provider server error - retry after a brief wait"},
		{502, "Provider gateway error - retry after a brief wait"},
		{503, "Provider gateway error - retry after a brief wait"},
		{504, "Provider gateway error - retry after a brief wait"},
		{200, ""}, // no action for success
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			action := suggestedActionForStatus(tt.status)
			if tt.expected == "" {
				if action != nil {
					t.Errorf("expected nil action for status %d", tt.status)
				}
			} else {
				if action == nil || *action != tt.expected {
					t.Errorf("status %d: expected %q, got %v", tt.status, tt.expected, action)
				}
			}
		})
	}
}

func TestParseChatCompletionResponse(t *testing.T) {
	body := `{
		"id": "msg-123",
		"model": "gpt-4",
		"choices": [{
			"message": {
				"role": "assistant",
				"content": "Hello world"
			},
			"finish_reason": "stop"
		}],
		"usage": {"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}
	}`

	events, err := parseChatCompletionResponse(body, 4096)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should have text_delta, message_delta, usage, message_stop
	foundText := false
	foundUsage := false
	for _, e := range events {
		if e.Type == "text_delta" && strings.Contains(e.TextDelta, "Hello world") {
			foundText = true
		}
		if e.Type == "usage" {
			foundUsage = true
		}
	}

	if !foundText {
		t.Error("expected text_delta event with 'Hello world'")
	}
	if !foundUsage {
		t.Error("expected usage event")
	}
}

func TestParseChatCompletionResponseWithToolCalls(t *testing.T) {
	body := `{
		"id": "msg-123",
		"model": "gpt-4",
		"choices": [{
			"message": {
				"role": "assistant",
				"content": "",
				"tool_calls": [{
					"id": "tool-123",
					"function": {"name": "bash", "arguments": "{\"command\":\"ls\"}"}
				}]
			},
			"finish_reason": "tool_calls"
		}],
		"usage": {"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}
	}`

	events, err := parseChatCompletionResponse(body, 4096)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	foundToolUse := false
	for _, e := range events {
		if e.Type == "tool_use" && e.ToolName == "bash" && e.ToolUseID == "tool-123" {
			foundToolUse = true
		}
	}

	if !foundToolUse {
		t.Error("expected tool_use event")
	}
}

func TestParseChatCompletionResponseEmptyChoices(t *testing.T) {
	body := `{
		"id": "msg-123",
		"model": "gpt-4",
		"choices": [],
		"usage": {"prompt_tokens": 0, "completion_tokens": 0, "total_tokens": 0}
	}`

	_, err := parseChatCompletionResponse(body, 4096)
	if err == nil {
		t.Fatal("expected error for empty choices")
	}
}

func TestOpenAISSEMParser(t *testing.T) {
	// Create a mock body with SSE events
	sseData := `data: {"id":"msg-1","model":"gpt-4","choices":[{"delta":{"role":"assistant","content":""},"finish_reason":null}]}

data: {"id":"msg-1","model":"gpt-4","choices":[{"delta":{"content":"Hello"},"finish_reason":null}]}

data: {"id":"msg-1","model":"gpt-4","choices":[{"delta":{"content":" world"},"finish_reason":"stop"}]}

data: {"id":"msg-1","model":"gpt-4","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5}}

data: [DONE]
`

	body := io.NopCloser(strings.NewReader(sseData))
	events := make(chan types.AssistantEvent, 64)

	parser := newOpenAISSEMParser("test-provider", "gpt-4", "req-123")
	err := parser.parseStream(body, events)
	close(events)

	if err != nil {
		t.Fatalf("parseStream error: %v", err)
	}

	foundText := false
	for e := range events {
		if e.Type == "text_delta" && strings.Contains(e.TextDelta, "Hello") {
			foundText = true
		}
	}

	if !foundText {
		t.Error("expected text_delta event with 'Hello'")
	}
}

func TestOpenAiCompatClientStreamMessageKeepsBodyOpen(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte(`data: {"id":"msg-1","model":"gpt-4","choices":[{"delta":{"role":"assistant","content":"Hello"},"finish_reason":null}]}` + "\n\n"))
		w.Write([]byte(`data: [DONE]` + "\n\n"))
	}))
	defer server.Close()

	config := OpenAiCompatConfig{
		ProviderName:        "test-provider",
		DefaultBaseURL:      server.URL,
		APIKeyEnv:           "TEST_API_KEY",
		BaseURLEnv:          "TEST_BASE_URL",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}
	client := NewOpenAiCompatClient("test-api-key", config)
	events, err := client.StreamMessage([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{MaxTokens: 16})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}

	var got strings.Builder
	for event := range events {
		if event.Type == types.EventTextDelta {
			got.WriteString(event.TextDelta)
		}
		if event.Type == "error" {
			t.Fatalf("unexpected stream error: %s", event.TextDelta)
		}
	}
	if got.String() != "Hello" {
		t.Fatalf("streamed text = %q, want Hello", got.String())
	}
}

func TestOpenAISSEMParserWithToolCalls(t *testing.T) {
	sseData := `data: {"id":"msg-1","model":"gpt-4","choices":[{"delta":{"role":"assistant"},"finish_reason":null}]}

data: {"id":"msg-1","model":"gpt-4","choices":[{"delta":{"tool_calls":[{"index":0,"id":"tool-123","function":{"name":"bash"}}]},"finish_reason":null}]}

data: {"id":"msg-1","model":"gpt-4","choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"command\":\"ls\"}"}}]},"finish_reason":"tool_calls"}]}

data: [DONE]
`

	body := io.NopCloser(strings.NewReader(sseData))
	events := make(chan types.AssistantEvent, 64)

	parser := newOpenAISSEMParser("test-provider", "gpt-4", "req-123")
	err := parser.parseStream(body, events)
	close(events)

	if err != nil {
		t.Fatalf("parseStream error: %v", err)
	}

	foundToolUse := false
	for e := range events {
		if e.Type == "tool_use" && e.ToolName == "bash" && e.ToolUseID == "tool-123" {
			foundToolUse = true
		}
	}

	if !foundToolUse {
		t.Error("expected tool_use event")
	}
}

func TestOpenAISSEMParserPromptProcessingDone(t *testing.T) {
	sseData := `event: prompt_processing.start

event: prompt_processing.progress
data: {"progress":0.5}

event: prompt_processing.end

data: [DONE]
`

	body := io.NopCloser(strings.NewReader(sseData))
	events := make(chan types.AssistantEvent, 64)

	parser := newOpenAISSEMParser("test-provider", "gpt-4", "req-123")
	err := parser.parseStream(body, events)
	close(events)

	if err != nil {
		t.Fatalf("parseStream error: %v", err)
	}

	foundDone := false
	for e := range events {
		if e.Type == types.EventPromptProcessingDone {
			foundDone = true
			break
		}
	}
	if !foundDone {
		t.Error("expected prompt_processing_done event")
	}
}

func TestOpenAISSEMParserErrorInStream(t *testing.T) {
	sseData := `data: {"error":{"message":"stream error","type":"api_error"}}

`

	body := io.NopCloser(strings.NewReader(sseData))
	events := make(chan types.AssistantEvent, 64)

	parser := newOpenAISSEMParser("test-provider", "gpt-4", "req-123")
	err := parser.parseStream(body, events)
	close(events)

	if err == nil {
		t.Fatal("expected error for stream error event")
	}
}

func TestJitterForBase(t *testing.T) {
	base := time.Second
	jitter := jitterForBase(base)
	if jitter < 0 || jitter > base {
		t.Errorf("jitter %v out of range [0, %v]", jitter, base)
	}

	// Zero base should return zero
	if jitterForBase(0) != 0 {
		t.Error("expected zero jitter for zero base")
	}

	// Multiple calls should produce different values (decorrelation)
	j1 := jitterForBase(time.Second)
	j2 := jitterForBase(time.Second)
	if j1 == j2 {
		t.Log("warning: same jitter value twice (may happen rarely)")
	}
}

func TestChatCompletionResponseJSON(t *testing.T) {
	body := `{
		"id": "msg-123",
		"model": "gpt-4",
		"choices": [{
			"message": {"role": "assistant", "content": "test"},
			"finish_reason": "stop"
		}],
		"usage": {"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}
	}`

	var resp chatCompletionResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if resp.ID != "msg-123" {
		t.Errorf("ID = %q, want %q", resp.ID, "msg-123")
	}
	if len(resp.Choices) != 1 {
		t.Fatalf("expected 1 choice, got %d", len(resp.Choices))
	}
	if resp.Usage.PromptTokens != 10 || resp.Usage.CompletionTokens != 5 {
		t.Errorf("unexpected usage: %+v", resp.Usage)
	}
}

func TestChatCompletionChunkJSON(t *testing.T) {
	body := `{
		"id": "msg-123",
		"choices": [{
			"delta": {"content": "Hello"},
			"finish_reason": null
		}],
		"usage": {"prompt_tokens": 10, "completion_tokens": 5}
	}`

	var chunk chatCompletionChunk
	if err := json.Unmarshal([]byte(body), &chunk); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if len(chunk.Choices) != 1 {
		t.Fatalf("expected 1 choice, got %d", len(chunk.Choices))
	}
	if chunk.Choices[0].Delta.Content != "Hello" {
		t.Errorf("content = %q, want %q", chunk.Choices[0].Delta.Content, "Hello")
	}
}

func TestDeltaToolCallJSON(t *testing.T) {
	body := `{
		"id": "msg-123",
		"choices": [{
			"delta": {"tool_calls": [{"index": 0, "id": "tool-123", "function": {"name": "bash", "arguments": "{\"cmd\":\"ls\"}"}}]}
		}]
	}`

	var chunk chatCompletionChunk
	if err := json.Unmarshal([]byte(body), &chunk); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if len(chunk.Choices[0].Delta.ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(chunk.Choices[0].Delta.ToolCalls))
	}
	tc := chunk.Choices[0].Delta.ToolCalls[0]
	if tc.ID != "tool-123" || tc.Function.Name != "bash" {
		t.Errorf("unexpected tool call: %+v", tc)
	}
}

func TestParseChatCompletionResponseToolCallsAndFunctionCall(t *testing.T) {
	t.Run("modern tool_calls", func(t *testing.T) {
		body := `{
			"choices": [{
				"message": {
					"role": "assistant",
					"tool_calls": [{
						"id": "call_abc",
						"type": "function",
						"function": {"name": "lookup", "arguments": "{\"query\":\"tastecode\"}"}
					}]
				},
				"finish_reason": "tool_calls"
			}],
			"usage": {"prompt_tokens": 3, "completion_tokens": 4, "total_tokens": 7}
		}`
		events, err := parseChatCompletionResponse(body, 0)
		if err != nil {
			t.Fatalf("parseChatCompletionResponse error: %v", err)
		}
		tool := firstEventOfType(t, events, "tool_use")
		if tool.ToolUseID != "call_abc" || tool.ToolName != "lookup" || tool.ToolInput != `{"query":"tastecode"}` {
			t.Fatalf("tool event = %+v", tool)
		}
		delta := firstEventOfType(t, events, "message_delta")
		if delta.StopReason != "tool_use" {
			t.Fatalf("stop reason = %q, want tool_use", delta.StopReason)
		}
	})

	t.Run("legacy function_call", func(t *testing.T) {
		body := `{
			"choices": [{
				"message": {
					"role": "assistant",
					"function_call": {"name": "lookup", "arguments": "{\"query\":\"tastecode\"}"}
				},
				"finish_reason": "function_call"
			}]
		}`
		events, err := parseChatCompletionResponse(body, 0)
		if err != nil {
			t.Fatalf("parseChatCompletionResponse error: %v", err)
		}
		tool := firstEventOfType(t, events, "tool_use")
		if tool.ToolUseID != "function_call_0" || tool.ToolName != "lookup" || tool.ToolInput != `{"query":"tastecode"}` {
			t.Fatalf("legacy function_call event = %+v", tool)
		}
		delta := firstEventOfType(t, events, "message_delta")
		if delta.StopReason != "tool_use" {
			t.Fatalf("stop reason = %q, want tool_use", delta.StopReason)
		}
	})
}

func TestOpenAISSEMParserStreamsToolCallsAndFunctionCall(t *testing.T) {
	t.Run("modern streaming tool_calls", func(t *testing.T) {
		stream := strings.Join([]string{
			`data: {"choices":[{"delta":{"role":"assistant"}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_abc","type":"function","function":{"name":"lookup","arguments":"{\"query\":"}}]}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"tastecode\"}"}}]},"finish_reason":"tool_calls"}]}`,
			`data: [DONE]`,
			``,
		}, "\n\n")
		events := parseOpenAISSEForTest(t, stream)
		assertToolStream(t, events, "call_abc", "lookup", []string{"", `{"query":`, `"tastecode"}`}, "tool_use")
	})

	t.Run("legacy streaming function_call", func(t *testing.T) {
		stream := strings.Join([]string{
			`data: {"choices":[{"delta":{"role":"assistant"}}]}`,
			`data: {"choices":[{"delta":{"function_call":{"name":"lookup","arguments":"{\"query\":"}}}]}`,
			`data: {"choices":[{"delta":{"function_call":{"arguments":"\"tastecode\"}"}},"finish_reason":"function_call"}]}`,
			`data: [DONE]`,
			``,
		}, "\n\n")
		events := parseOpenAISSEForTest(t, stream)
		assertToolStream(t, events, "function_call_0", "lookup", []string{"", `{"query":`, `"tastecode"}`}, "tool_use")
	})
}

func parseOpenAISSEForTest(t *testing.T, stream string) []types.AssistantEvent {
	t.Helper()
	parser := newOpenAISSEMParser("vLLM", "http://192.168.100.214:8000", "")
	ch := make(chan types.AssistantEvent, 32)
	if err := parser.parseStream(io.NopCloser(strings.NewReader(stream)), ch); err != nil {
		t.Fatalf("parseStream error: %v", err)
	}
	close(ch)
	var events []types.AssistantEvent
	for event := range ch {
		events = append(events, event)
	}
	return events
}

func firstEventOfType(t *testing.T, events []types.AssistantEvent, eventType types.EventType) types.AssistantEvent {
	t.Helper()
	for _, event := range events {
		if event.Type == eventType {
			return event
		}
	}
	t.Fatalf("missing event type %q in %+v", eventType, events)
	return types.AssistantEvent{}
}

func assertToolStream(t *testing.T, events []types.AssistantEvent, id, name string, inputs []string, stopReason string) {
	t.Helper()
	var gotInputs []string
	var sawStop bool
	var gotStopReason string
	for _, event := range events {
		switch event.Type {
		case "tool_use":
			if event.ToolUseID != id || event.ToolName != name {
				t.Fatalf("tool event = %+v, want id=%s name=%s", event, id, name)
			}
			gotInputs = append(gotInputs, event.ToolInput)
		case "tool_use_stop":
			if event.ToolUseID == id {
				sawStop = true
			}
		case "message_delta":
			gotStopReason = event.StopReason
		}
	}
	if strings.Join(gotInputs, "|") != strings.Join(inputs, "|") {
		t.Fatalf("tool input deltas = %#v, want %#v; events=%+v", gotInputs, inputs, events)
	}
	if !sawStop {
		t.Fatalf("missing tool_use_stop for %s in %+v", id, events)
	}
	if gotStopReason != stopReason {
		t.Fatalf("stop reason = %q, want %q; events=%+v", gotStopReason, stopReason, events)
	}
}
