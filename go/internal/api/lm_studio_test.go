package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestClientBuildsLMStudioResponsesRequest(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	provider := "local-lmstudio"
	baseURL := "http://localhost:1234/v1"
	model := "qwopus3.6-35b-a3b-v1"
	cfg := &config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{}}
	cfg.FeatureConfig.DefaultProvider = &provider
	cfg.FeatureConfig.Model = &model
	cfg.FeatureConfig.Providers = map[string]config.ProviderEndpointConfig{
		provider: {
			Type:    "openai-compatible",
			BaseURL: baseURL,
			Auth:    "none",
			Local:   true,
		},
	}

	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if got := client.BaseURL(); got != baseURL {
		t.Fatalf("BaseURL = %q, want %q", got, baseURL)
	}
	body, err := client.buildRequestWithStream([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{SystemPrompt: "You are helpful", MaxTokens: 32}, true)
	if err != nil {
		t.Fatalf("buildRequestWithStream error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if req["model"] != model {
		t.Fatalf("model = %v, want %s; body=%s", req["model"], model, body)
	}
	if _, ok := req["system_prompt"]; ok {
		t.Fatalf("request should use Responses instructions, not system_prompt: body=%s", body)
	}
	if req["stream"] != true {
		t.Fatalf("stream = %v, want true", req["stream"])
	}
	if req["instructions"] != "You are helpful" {
		t.Fatalf("instructions = %#v; body=%s", req["instructions"], body)
	}
	input, ok := req["input"].([]interface{})
	if !ok || len(input) != 1 {
		t.Fatalf("input = %#v; body=%s", req["input"], body)
	}
	user, _ := input[0].(map[string]interface{})
	if user["role"] != "user" || user["content"] != "Hello" {
		t.Fatalf("user input = %#v", user)
	}
}

func TestClientStreamsLMStudioResponses(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		var req map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req["stream"] != true {
			t.Fatalf("stream = %v, want true", req["stream"])
		}
		if _, ok := req["system_prompt"]; ok {
			t.Fatalf("request should not use local system_prompt: %#v", req)
		}
		if _, ok := req["messages"]; ok {
			t.Fatalf("request should not use chat-completions messages: %#v", req)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"Hello\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\" world\"}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	provider := "local-lmstudio"
	baseURL := server.URL + "/v1"
	model := "qwopus3.6-35b-a3b-v1"
	cfg := &config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{}}
	cfg.FeatureConfig.DefaultProvider = &provider
	cfg.FeatureConfig.Model = &model
	cfg.FeatureConfig.Providers = map[string]config.ProviderEndpointConfig{
		provider: {
			Type:    "openai-compatible",
			BaseURL: baseURL,
			Auth:    "none",
			Local:   true,
		},
	}

	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if got := client.BaseURL(); got != baseURL {
		t.Fatalf("BaseURL = %q, want %q", got, baseURL)
	}
	events, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("Hello"),
	}, SendOptions{SystemPrompt: "You are helpful", MaxTokens: 32})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var text strings.Builder
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected error event: %s", event.TextDelta)
		}
		if event.Type == types.EventTextDelta {
			text.WriteString(event.TextDelta)
		}
	}
	if text.String() != "Hello world" {
		t.Fatalf("text = %q", text.String())
	}
}

func TestClientStreamsLMStudioResponsesReasoningSeparately(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"response.reasoning_text.delta\",\"delta\":\"I compare options. \"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"Blue\"}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newLMStudioTestClient(t, server.URL+"/v1")
	events := collectLMStudioEvents(t, client, SendOptions{MaxTokens: 32})

	var reasoning strings.Builder
	var text strings.Builder
	for _, event := range events {
		switch event.Type {
		case types.EventReasoningDelta:
			reasoning.WriteString(event.TextDelta)
		case types.EventTextDelta:
			text.WriteString(event.TextDelta)
		}
	}
	if reasoning.String() != "I compare options. " {
		t.Fatalf("reasoning = %q, want LM Studio reasoning delta", reasoning.String())
	}
	if text.String() != "Blue" {
		t.Fatalf("text = %q, want Blue", text.String())
	}
}

func TestClientStreamsLMStudioResponsesIgnoresReasoningContentPartDone(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.reasoning_text.delta\n")
		fmt.Fprint(w, `data: {"type":"response.reasoning_text.delta","delta":"I compare options."}`+"\n\n")
		fmt.Fprint(w, "event: response.content_part.done\n")
		fmt.Fprint(w, `data: {"type":"response.content_part.done","part":{"type":"reasoning_text","text":"I compare options."}}`+"\n\n")
		fmt.Fprint(w, "event: response.output_text.delta\n")
		fmt.Fprint(w, `data: {"type":"response.output_text.delta","delta":"Blue"}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newLMStudioTestClient(t, server.URL+"/v1")
	events := collectLMStudioEvents(t, client, SendOptions{MaxTokens: 32})

	if got := textFromEvents(events); got != "Blue" {
		t.Fatalf("text = %q, want only final output Blue", got)
	}
	var reasoning strings.Builder
	for _, event := range events {
		if event.Type == types.EventReasoningDelta {
			reasoning.WriteString(event.TextDelta)
		}
	}
	if reasoning.String() != "I compare options." {
		t.Fatalf("reasoning = %q, want streamed reasoning only", reasoning.String())
	}
}

func TestClientStreamsLMStudioResponsesFiltersReasoningFromCompletedMessage(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.completed\n")
		fmt.Fprint(w, `data: {"type":"response.completed","response":{"output":[{"type":"message","content":[{"type":"reasoning_text","text":"hidden scratchpad"},{"type":"output_text","text":"Final answer"}]}]}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newLMStudioTestClient(t, server.URL+"/v1")
	events := collectLMStudioEvents(t, client, SendOptions{MaxTokens: 32})

	if got := textFromEvents(events); got != "Final answer" {
		t.Fatalf("text = %q, want completed output only", got)
	}
}

func TestClientDefaultsLocalOpenAIBaseURLToResponses(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	provider := "openai"
	model := "qwopus3.6-35b-a3b-v1"
	baseURL := server.URL + "/v1"
	cfg := &config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{
		DefaultProvider: &provider,
		Model:           &model,
		BaseURL:         &baseURL,
		Auth:            "none",
	}}

	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	events, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("Hello"),
	}, SendOptions{MaxTokens: 32})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	var text strings.Builder
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected error event: %s", event.TextDelta)
		}
		if event.Type == types.EventTextDelta {
			text.WriteString(event.TextDelta)
		}
	}
	if text.String() != "ok" {
		t.Fatalf("text = %q, want ok", text.String())
	}
}

func TestClientStreamsLMStudioResponsesOutputItemDoneToolCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.output_item.done\n")
		fmt.Fprint(w, `data: {"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","call_id":"call_bash","name":"bash","arguments":{"command":"pwd"}}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newLMStudioTestClient(t, server.URL+"/v1")
	events := collectLMStudioEvents(t, client, lmStudioToolOptions("bash"))

	tools := toolUseEvents(events)
	if len(tools) != 1 {
		t.Fatalf("tool events = %#v, want one", tools)
	}
	if tools[0].ToolUseID != "call_bash" || tools[0].ToolName != "bash" || tools[0].ToolInput != `{"command":"pwd"}` {
		t.Fatalf("tool event = %#v, want call_bash bash pwd", tools[0])
	}
}

func TestClientStreamsLMStudioResponsesCompletedOutputPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.completed\n")
		fmt.Fprint(w, `data: {"type":"response.completed","response":{"output":[{"type":"message","content":[{"type":"output_text","text":"Done"}]},{"type":"function_call","call_id":"call_read","name":"read_file","arguments":"{\"path\":\"README.md\"}"}],"usage":{"input_tokens":2,"output_tokens":3,"total_tokens":5}}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newLMStudioTestClient(t, server.URL+"/v1")
	events := collectLMStudioEvents(t, client, lmStudioToolOptions("read_file"))

	if got := textFromEvents(events); got != "Done" {
		t.Fatalf("text = %q, want Done", got)
	}
	tools := toolUseEvents(events)
	if len(tools) != 1 {
		t.Fatalf("tool events = %#v, want one", tools)
	}
	if tools[0].ToolUseID != "call_read" || tools[0].ToolName != "read_file" || tools[0].ToolInput != `{"path":"README.md"}` {
		t.Fatalf("tool event = %#v, want call_read read_file README", tools[0])
	}
	usage := usageEvent(events)
	if usage == nil || usage.InputTokens != 2 || usage.OutputTokens != 3 {
		t.Fatalf("usage = %#v, want 2/3", usage)
	}
}

func TestClientStreamsLMStudioResponsesNonSSEJSONFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"output":[{"type":"message","content":[{"type":"output_text","text":"Fallback"}]},{"type":"function_call","call_id":"call_read","name":"read_file","arguments":{"path":"README.md"}}],"usage":{"input_tokens":4,"output_tokens":6,"total_tokens":10}}`)
	}))
	defer server.Close()

	client := newLMStudioTestClient(t, server.URL+"/v1")
	events := collectLMStudioEvents(t, client, lmStudioToolOptions("read_file"))

	if got := textFromEvents(events); got != "Fallback" {
		t.Fatalf("text = %q, want Fallback", got)
	}
	tools := toolUseEvents(events)
	if len(tools) != 1 {
		t.Fatalf("tool events = %#v, want one", tools)
	}
	if tools[0].ToolUseID != "call_read" || tools[0].ToolName != "read_file" || tools[0].ToolInput != `{"path":"README.md"}` {
		t.Fatalf("tool event = %#v, want call_read read_file README", tools[0])
	}
	usage := usageEvent(events)
	if usage == nil || usage.InputTokens != 4 || usage.OutputTokens != 6 {
		t.Fatalf("usage = %#v, want 4/6", usage)
	}
}

func TestClientStreamsLMStudioResponsesDoesNotDuplicateCompletedToolCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.output_item.added\n")
		fmt.Fprint(w, `data: {"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","call_id":"call_bash","name":"bash"}}`+"\n\n")
		fmt.Fprint(w, "event: response.function_call_arguments.done\n")
		fmt.Fprint(w, `data: {"type":"response.function_call_arguments.done","output_index":0,"call_id":"call_bash","arguments":{"command":"pwd"}}`+"\n\n")
		fmt.Fprint(w, "event: response.completed\n")
		fmt.Fprint(w, `data: {"type":"response.completed","response":{"output":[{"type":"function_call","call_id":"call_bash","name":"bash","arguments":"{\"command\":\"pwd\"}"}]}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newLMStudioTestClient(t, server.URL+"/v1")
	events := collectLMStudioEvents(t, client, lmStudioToolOptions("bash"))

	tools := toolUseEvents(events)
	if len(tools) != 1 {
		t.Fatalf("tool events = %#v, want exactly one", tools)
	}
	if tools[0].ToolUseID != "call_bash" || tools[0].ToolName != "bash" || tools[0].ToolInput != `{"command":"pwd"}` {
		t.Fatalf("tool event = %#v, want call_bash bash pwd", tools[0])
	}
}

func newLMStudioTestClient(t *testing.T, baseURL string) *Client {
	t.Helper()
	t.Setenv("OPENAI_BASE_URL", "")
	provider := "local-lmstudio"
	model := "qwopus3.6-35b-a3b-v1"
	cfg := &config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{}}
	cfg.FeatureConfig.DefaultProvider = &provider
	cfg.FeatureConfig.Model = &model
	cfg.FeatureConfig.Providers = map[string]config.ProviderEndpointConfig{
		provider: {
			Type:    "openai-compatible",
			BaseURL: baseURL,
			Auth:    "none",
			Local:   true,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	return client
}

func lmStudioToolOptions(name string) SendOptions {
	desc := "Test tool"
	return SendOptions{
		MaxTokens: 32,
		Tools: []ToolDef{{
			Name:        name,
			Description: &desc,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"command":{"type":"string"},"path":{"type":"string"}}}`),
		}},
	}
}

func collectLMStudioEvents(t *testing.T, client *Client, opts SendOptions) []types.AssistantEvent {
	t.Helper()
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("Hello"),
	}, opts)
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	var events []types.AssistantEvent
	for event := range eventsCh {
		if event.Type == "error" {
			t.Fatalf("unexpected error event: %s", event.TextDelta)
		}
		events = append(events, event)
	}
	return events
}

func textFromEvents(events []types.AssistantEvent) string {
	var text strings.Builder
	for _, event := range events {
		if event.Type == types.EventTextDelta {
			text.WriteString(event.TextDelta)
		}
	}
	return text.String()
}

func toolUseEvents(events []types.AssistantEvent) []types.AssistantEvent {
	var tools []types.AssistantEvent
	for _, event := range events {
		if event.Type == types.EventToolUse {
			tools = append(tools, event)
		}
	}
	return tools
}

func usageEvent(events []types.AssistantEvent) *types.TokenUsage {
	for _, event := range events {
		if event.Type == types.EventUsage {
			return event.Usage
		}
	}
	return nil
}
