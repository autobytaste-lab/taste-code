// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

// TestClientBuildsLMStudioResponsesRequest verifies the behavior covered by client builds lm
// studio responses request.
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

// TestClientBuildsNativeLMStudioChatRequest verifies the behavior covered by client builds
// native lm studio chat request.
func TestClientBuildsNativeLMStudioChatRequest(t *testing.T) {
	client := newNativeLMStudioTestClient(t, "http://localhost:1234")
	if got := client.openAIAPI; got != "lmstudio" {
		t.Fatalf("openAIAPI = %q, want lmstudio", got)
	}

	temp := 0.2
	body, err := client.buildRequestWithStream([]types.ConversationMessage{
		types.NewUserText("Hello"),
	}, SendOptions{
		SystemPrompt:           "You are helpful",
		MaxTokens:              32,
		Temperature:            &temp,
		ReasoningEffort:        "medium",
		EffectiveContextWindow: 8192,
	}, true)
	if err != nil {
		t.Fatalf("buildRequestWithStream error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if req["model"] != "qwopus3.6-35b-a3b-v1" {
		t.Fatalf("model = %v; body=%s", req["model"], body)
	}
	input, ok := req["input"].([]interface{})
	if !ok || len(input) != 1 {
		t.Fatalf("input should be an array with one message item; body=%s", body)
	}
	item0, ok := input[0].(map[string]interface{})
	if !ok || item0["type"] != "message" || item0["content"] != "Hello" {
		t.Fatalf("first input item = %#v; body=%s", input[0], body)
	}
	systemPrompt, _ := req["system_prompt"].(string)
	if systemPrompt != "You are helpful" {
		t.Fatalf("system_prompt = %#v; body=%s", systemPrompt, body)
	}
	if req["stream"] != true || req["store"] != false {
		t.Fatalf("stream/store = %#v/%#v; body=%s", req["stream"], req["store"], body)
	}
	if req["max_output_tokens"] != float64(32) || req["temperature"] != temp || req["reasoning"] != "medium" || req["context_length"] != float64(8192) {
		t.Fatalf("unexpected LM Studio options: %#v", req)
	}
	for _, key := range []string{"messages", "instructions"} {
		if _, ok := req[key]; ok {
			t.Fatalf("native LM Studio chat request should not include %q: %s", key, body)
		}
	}
}

func TestClientBuildsNativeLMStudioChatRequestIncludesAllMessages(t *testing.T) {
	client := newNativeLMStudioTestClient(t, "http://localhost:1234")
	body, err := client.buildRequestWithStream([]types.ConversationMessage{
		types.NewUserText("first question"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("first answer")}),
		types.NewUserText("next question"),
	}, SendOptions{SystemPrompt: "You are helpful", MaxTokens: 32}, true)
	if err != nil {
		t.Fatalf("buildRequestWithStream error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	// Multi-turn conversations send only the latest user text as `input` so that native LM Studio
	// prompt templates can find "User:" lines. The prior transcript is placed in system_prompt.
	input, ok := req["input"].(string)
	if !ok || input != "next question" {
		t.Fatalf("input should be the latest user text; got %#v; body=%s", input, body)
	}
	systemPrompt, _ := req["system_prompt"].(string)
	wantSystemPrompt := "You are helpful\n\nPrior conversation context:\nUser: first question\n\nAssistant: first answer"
	if systemPrompt != wantSystemPrompt {
		t.Fatalf("system_prompt = %#v; want %#v; body=%s", systemPrompt, wantSystemPrompt, body)
	}
}

// TestClientBuildsNativeLMStudioChatRequestWithTools verifies the behavior covered by client
// builds native lm studio chat request with tools.
func TestClientBuildsNativeLMStudioChatRequestWithTools(t *testing.T) {
	client := newNativeLMStudioTestClient(t, "http://localhost:1234")
	body, err := client.buildRequestWithStream([]types.ConversationMessage{
		types.NewUserText("inspect"),
	}, lmStudioToolOptions("bash"), true)
	if err != nil {
		t.Fatalf("buildRequestWithStream error: %v", err)
	}
	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	tools, _ := req["tools"].([]interface{})
	if len(tools) != 1 {
		t.Fatalf("tools = %#v, want one native LM Studio tool", req["tools"])
	}
	tool := tools[0].(map[string]interface{})
	if tool["type"] != "function" {
		t.Fatalf("tool type = %#v", tool)
	}
	fn := tool["function"].(map[string]interface{})
	if fn["name"] != "bash" {
		t.Fatalf("function = %#v, want bash", fn)
	}
	params := fn["parameters"].(map[string]interface{})
	props := params["properties"].(map[string]interface{})
	if _, ok := props["command"]; !ok {
		t.Fatalf("parameters missing command property: %#v", params)
	}
	if _, ok := tool["strict"]; ok {
		t.Fatalf("native LM Studio chat tool should use chat-compatible schema, not strict Responses schema: %#v", tool)
	}
}

// TestClientStreamsNativeLMStudioToolCall verifies the behavior covered by client streams
// native lm studio tool call.
func TestClientStreamsNativeLMStudioToolCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/chat" {
			t.Fatalf("request path = %q, want /api/v1/chat", r.URL.Path)
		}
		var req map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if _, ok := req["tools"]; !ok {
			t.Fatalf("native LM Studio request missing tools: %#v", req)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: tool_call.start\n")
		fmt.Fprint(w, `data: {"id":"call_bash","name":"bash"}`+"\n\n")
		fmt.Fprint(w, "event: tool_call.arguments\n")
		fmt.Fprint(w, `data: {"id":"call_bash","delta":"{\"command\":"}`+"\n\n")
		fmt.Fprint(w, "event: tool_call.arguments\n")
		fmt.Fprint(w, `data: {"id":"call_bash","delta":"\"pwd\"}"}`+"\n\n")
		fmt.Fprint(w, "event: tool_call.success\n")
		fmt.Fprint(w, `data: {"id":"call_bash","name":"bash"}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newNativeLMStudioTestClient(t, server.URL+"/v1")
	events := collectNativeLMStudioEvents(t, client, lmStudioToolOptions("bash"))

	tools := toolUseEvents(events)
	if len(tools) != 1 {
		t.Fatalf("tool events = %#v, want one", tools)
	}
	if tools[0].ToolUseID != "call_bash" || tools[0].ToolName != "bash" || tools[0].ToolInput != `{"command":"pwd"}` {
		t.Fatalf("tool event = %#v, want call_bash bash pwd", tools[0])
	}
}

// TestClientStreamsNativeLMStudioChatEndToolCall verifies the behavior covered by client
// streams native lm studio chat end tool call.
func TestClientStreamsNativeLMStudioChatEndToolCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/chat" {
			t.Fatalf("request path = %q, want /api/v1/chat", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: chat.end\n")
		fmt.Fprint(w, `data: {"result":{"output":[{"type":"function_call","call_id":"call_read","name":"read_file","arguments":{"path":"README.md"}}],"stats":{"input_tokens":1,"total_output_tokens":1}}}`+"\n\n")
	}))
	defer server.Close()

	client := newNativeLMStudioTestClient(t, server.URL+"/v1")
	events := collectNativeLMStudioEvents(t, client, lmStudioToolOptions("read_file"))

	tools := toolUseEvents(events)
	if len(tools) != 1 {
		t.Fatalf("tool events = %#v, want one", tools)
	}
	if tools[0].ToolUseID != "call_read" || tools[0].ToolName != "read_file" || tools[0].ToolInput != `{"path":"README.md"}` {
		t.Fatalf("tool event = %#v, want call_read read_file README", tools[0])
	}
	if usage := usageEvent(events); usage == nil || usage.InputTokens != 1 || usage.OutputTokens != 1 {
		t.Fatalf("usage = %#v, want 1/1", usage)
	}
}

// TestClientStreamsNativeLMStudioChatEndPreservesOutputItemOrder verifies native LM Studio
// final payloads keep assistant/tool/assistant order even when output_text is also present.
func TestClientStreamsNativeLMStudioChatEndPreservesOutputItemOrder(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/chat" {
			t.Fatalf("request path = %q, want /api/v1/chat", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: chat.end\n")
		fmt.Fprint(w, `data: {"result":{"output_text":"I will inspect. Done.","output":[{"type":"message","content":"I will inspect."},{"type":"function_call","call_id":"call_read","name":"read_file","arguments":{"path":"README.md"}},{"type":"message","content":" Done."}],"stats":{"input_tokens":1,"total_output_tokens":2}}}`+"\n\n")
	}))
	defer server.Close()

	client := newNativeLMStudioTestClient(t, server.URL+"/v1")
	events := collectNativeLMStudioEvents(t, client, lmStudioToolOptions("read_file"))

	var ordered []string
	for _, event := range events {
		switch event.Type {
		case types.EventTextDelta:
			ordered = append(ordered, "text:"+event.TextDelta)
		case types.EventToolUse:
			ordered = append(ordered, "tool:"+event.ToolName+":"+event.ToolInput)
		}
	}
	want := []string{
		"text:I will inspect.",
		`tool:read_file:{"path":"README.md"}`,
		"text: Done.",
	}
	if len(ordered) != len(want) {
		t.Fatalf("ordered events = %#v, want %#v", ordered, want)
	}
	for i := range want {
		if ordered[i] != want[i] {
			t.Fatalf("ordered events = %#v, want %#v", ordered, want)
		}
	}
}

// TestClientStreamsNativeLMStudioChat verifies the behavior covered by client streams native
// lm studio chat.
func TestClientStreamsNativeLMStudioChat(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-should-not-be-used")
	t.Setenv(DefaultLMStudioAPIKeyEnv, "")
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.URL.Path != "/api/v1/chat" {
			t.Fatalf("request path = %q, want /api/v1/chat", r.URL.Path)
		}
		var req map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req["stream"] != true {
			t.Fatalf("unexpected request: %#v", req)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: prompt_processing.start\n")
		fmt.Fprint(w, "data: {}\n\n")
		fmt.Fprint(w, "event: reasoning.delta\n")
		fmt.Fprint(w, `data: {"content":"Thinking."}`+"\n\n")
		fmt.Fprint(w, "event: message.delta\n")
		fmt.Fprint(w, `data: {"content":"Hello "}`+"\n\n")
		fmt.Fprint(w, "event: chat.end\n")
		fmt.Fprint(w, `data: {"result":{"output":[{"type":"message","content":"Hello world"}],"stats":{"input_tokens":3,"total_output_tokens":2,"reasoning_output_tokens":1}}}`+"\n\n")
	}))
	defer server.Close()

	client := newNativeLMStudioTestClient(t, server.URL+"/v1")
	events := collectNativeLMStudioEvents(t, client, SendOptions{SystemPrompt: "You are helpful", MaxTokens: 32})

	if gotAuth != "" {
		t.Fatalf("Authorization = %q, want empty without LM_API_TOKEN", gotAuth)
	}
	var text strings.Builder
	var reasoning strings.Builder
	var promptProcessing bool
	var usage *types.TokenUsage
	var stopReason string
	for _, event := range events {
		switch event.Type {
		case types.EventTextDelta:
			text.WriteString(event.TextDelta)
		case types.EventReasoningDelta:
			reasoning.WriteString(event.TextDelta)
		case types.EventPromptProcessing:
			promptProcessing = true
		case types.EventUsage:
			usage = event.Usage
		case types.EventMessageDelta:
			stopReason = event.StopReason
		}
	}
	if !promptProcessing {
		t.Fatalf("expected prompt processing event")
	}
	if text.String() != "Hello world" {
		t.Fatalf("text = %q, want Hello world", text.String())
	}
	if reasoning.String() != "Thinking." {
		t.Fatalf("reasoning = %q, want Thinking.", reasoning.String())
	}
	if usage == nil || usage.InputTokens != 3 || usage.OutputTokens != 2 || usage.TotalTokens != 5 {
		t.Fatalf("usage = %#v, want 3/2/5", usage)
	}
	if stopReason != "end_turn" {
		t.Fatalf("stop reason = %q, want end_turn", stopReason)
	}
}

// TestClientStreamsNativeLMStudioChatNonSSEJSONFallback verifies the behavior covered by
// client streams native lm studio chat non ssejson fallback.
func TestClientStreamsNativeLMStudioChatNonSSEJSONFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/chat" {
			t.Fatalf("request path = %q, want /api/v1/chat", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"output":[{"type":"message","content":"Fallback"}],"stats":{"input_tokens":4,"total_output_tokens":6}}`)
	}))
	defer server.Close()

	client := newNativeLMStudioTestClient(t, server.URL)
	events := collectNativeLMStudioEvents(t, client, SendOptions{MaxTokens: 32})
	if got := textFromEvents(events); got != "Fallback" {
		t.Fatalf("text = %q, want Fallback", got)
	}
	usage := usageEvent(events)
	if usage == nil || usage.InputTokens != 4 || usage.OutputTokens != 6 {
		t.Fatalf("usage = %#v, want 4/6", usage)
	}
}

// TestClientFetchesNativeLMStudioModels verifies the behavior covered by client fetches native
// lm studio models.
func TestClientFetchesNativeLMStudioModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/models" {
			t.Fatalf("request path = %q, want /api/v1/models", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"models":[{"key":"qwen/qwen3-coder","display_name":"Qwen Coder","loaded_instances":[{"id":"qwen/qwen3-coder"}]}]}`)
	}))
	defer server.Close()

	client := newNativeLMStudioTestClient(t, server.URL+"/api/v1")
	models, err := client.ProviderModels(context.Background())
	if err != nil {
		t.Fatalf("ProviderModels error: %v", err)
	}
	if len(models) != 1 || models[0] != "qwen/qwen3-coder" {
		t.Fatalf("models = %#v, want qwen/qwen3-coder", models)
	}
}

// TestFetchProviderModelsForNativeLMStudioEndpoint verifies the behavior covered by fetch
// provider models for native lm studio endpoint.
func TestFetchProviderModelsForNativeLMStudioEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/models" {
			t.Fatalf("request path = %q, want /api/v1/models", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"models":[{"key":"local/model-a"}]}`)
	}))
	defer server.Close()

	models, err := FetchProviderModelsForEndpoint(context.Background(), config.ProviderEndpointConfig{
		Type:    "lmstudio",
		BaseURL: server.URL + "/v1",
	}, 0)
	if err != nil {
		t.Fatalf("FetchProviderModelsForEndpoint error: %v", err)
	}
	if len(models) != 1 || models[0] != "local/model-a" {
		t.Fatalf("models = %#v, want local/model-a", models)
	}
}

// TestIncrementalLMStudioStreamTextHandlesCumulativeAndOverlappingFrames verifies LM Studio
// native streams only emit not-yet-rendered text when the provider sends cumulative snapshots or
// replays an overlap at chunk boundaries.
func TestIncrementalLMStudioStreamTextHandlesCumulativeAndOverlappingFrames(t *testing.T) {
	tests := []struct {
		name     string
		emitted  string
		incoming string
		want     string
	}{
		{"true delta first chunk", "", "Let me grab ", "Let me grab "},
		{"cumulative snapshot suffix", "Let me grab ", "Let me grab the rest", "the rest"},
		{"duplicate cumulative snapshot", "Let me grab the rest", "Let me grab the rest", ""},
		{"contained replayed phrase", "Let me grab the rest of the truncated files:\n", "the truncated files:", ""},
		{"overlapping replayed prefix", "Let me grab the rest of ", "the rest of the truncated files:", "the truncated files:"},
		{"normal short repeated word delta remains", "hello ", "the ", "the "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := incrementalLMStudioStreamText(tt.emitted, tt.incoming); got != tt.want {
				t.Fatalf("delta = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestClientStreamsNativeLMStudioChatDedupesOverlappingMessageDeltas verifies a native LM
// Studio stream that replays text at message.delta boundaries does not duplicate assistant lines.
func TestClientStreamsNativeLMStudioChatDedupesOverlappingMessageDeltas(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/chat" {
			t.Fatalf("request path = %q, want /api/v1/chat", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: message.delta\n")
		fmt.Fprint(w, `data: {"content":"Let me grab the rest of "}`+"\n\n")
		fmt.Fprint(w, "event: message.delta\n")
		fmt.Fprint(w, `data: {"content":"the rest of the truncated files:\n"}`+"\n\n")
		fmt.Fprint(w, "event: message.delta\n")
		fmt.Fprint(w, `data: {"content":"the truncated files:\n"}`+"\n\n")
		fmt.Fprint(w, "event: chat.end\n")
		fmt.Fprint(w, `data: {"result":{"output":[{"type":"message","content":"Let me grab the rest of the truncated files:\n"}]}}`+"\n\n")
	}))
	defer server.Close()

	client := newNativeLMStudioTestClient(t, server.URL+"/v1")
	events := collectNativeLMStudioEvents(t, client, SendOptions{MaxTokens: 32})

	want := "Let me grab the rest of the truncated files:\n"
	if got := textFromEvents(events); got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

// TestClientStreamsNativeLMStudioChatDedupesCumulativeSnapshots verifies cumulative native LM
// Studio message.delta frames append only their new suffix.
func TestClientStreamsNativeLMStudioChatDedupesCumulativeSnapshots(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/chat" {
			t.Fatalf("request path = %q, want /api/v1/chat", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: message.delta\n")
		fmt.Fprint(w, `data: {"content":"Let me grab "}`+"\n\n")
		fmt.Fprint(w, "event: message.delta\n")
		fmt.Fprint(w, `data: {"content":"Let me grab the rest"}`+"\n\n")
		fmt.Fprint(w, "event: message.delta\n")
		fmt.Fprint(w, `data: {"content":"Let me grab the rest"}`+"\n\n")
		fmt.Fprint(w, "event: chat.end\n")
		fmt.Fprint(w, `data: {"result":{"output":[{"type":"message","content":"Let me grab the rest"}]}}`+"\n\n")
	}))
	defer server.Close()

	client := newNativeLMStudioTestClient(t, server.URL+"/v1")
	events := collectNativeLMStudioEvents(t, client, SendOptions{MaxTokens: 32})

	want := "Let me grab the rest"
	if got := textFromEvents(events); got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

// TestClientStreamsLMStudioResponses verifies the behavior covered by client streams lm studio
// responses.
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

// TestClientStreamsLMStudioResponsesReasoningSeparately verifies the behavior covered by
// client streams lm studio responses reasoning separately.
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

// TestClientStreamsLMStudioResponsesIgnoresReasoningContentPartDone verifies the behavior
// covered by client streams lm studio responses ignores reasoning content part done.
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

// TestClientStreamsLMStudioResponsesFiltersReasoningFromCompletedMessage verifies the behavior
// covered by client streams lm studio responses filters reasoning from completed message.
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

// TestClientDefaultsLocalOpenAIBaseURLToChatCompletions verifies the behavior covered by client
// defaults local open ai base url to chat completions.
func TestClientDefaultsLocalOpenAIBaseURLToChatCompletions(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("request path = %q, want /v1/chat/completions", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n")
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

// TestClientBuildsLMStudioResponsesToolsWithoutStrictRequiredBashOptionalFields verifies the
// behavior covered by client builds lm studio responses tools without strict required bash
// optional fields.
func TestClientBuildsLMStudioResponsesToolsWithoutStrictRequiredBashOptionalFields(t *testing.T) {
	client := newLMStudioTestClient(t, "http://127.0.0.1:1234/v1")
	desc := "Execute a shell command"
	body, err := client.buildRequest([]types.ConversationMessage{
		types.NewUserText("inspect"),
	}, SendOptions{
		MaxTokens: 32,
		Tools: []ToolDef{{
			Name:        "bash",
			Description: &desc,
			InputSchema: json.RawMessage(`{
				"type":"object",
				"required":["command"],
				"properties":{
					"allowedMounts":{"type":"array","items":{"type":"string"}},
					"autoInstallMissingTools":{"type":"boolean"},
					"command":{"type":"string"},
					"dangerouslyDisableSandbox":{"type":"boolean"},
					"description":{"type":"string"},
					"filesystemMode":{"type":"string","enum":["off","workspace-only","allow-list"]},
					"isolateNetwork":{"type":"boolean"},
					"namespaceRestrictions":{"type":"boolean"},
					"run_in_background":{"type":"boolean"},
					"stdin":{"type":"string"}
				},
				"additionalProperties":false
			}`),
		}},
	})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}
	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("request JSON error: %v", err)
	}
	tools, _ := req["tools"].([]interface{})
	if len(tools) != 1 {
		t.Fatalf("tools len = %d, want 1: %#v", len(tools), req["tools"])
	}
	tool := tools[0].(map[string]interface{})
	if _, ok := tool["strict"]; ok {
		t.Fatalf("LM Studio local Responses tool should not use OpenAI strict mode: %#v", tool)
	}
	params := tool["parameters"].(map[string]interface{})
	requireStringSet(t, params["required"], []string{"command"})
	props := params["properties"].(map[string]interface{})
	for _, key := range []string{"allowedMounts", "autoInstallMissingTools", "dangerouslyDisableSandbox", "description", "filesystemMode", "isolateNetwork", "namespaceRestrictions", "run_in_background", "stdin"} {
		prop := props[key].(map[string]interface{})
		if schemaTypeContains(prop, "null") {
			t.Fatalf("LM Studio local schema property %s = %#v, should not be nullable-for-strict-required", key, prop)
		}
	}
}

// TestClientStreamsLMStudioResponsesOutputItemDoneToolCall verifies the behavior covered by
// client streams lm studio responses output item done tool call.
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

// TestClientStreamsLMStudioResponsesUsesSSEEventNameWhenTypeMissing verifies the behavior
// covered by client streams lm studio responses uses sse event name when type missing.
func TestClientStreamsLMStudioResponsesUsesSSEEventNameWhenTypeMissing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.output_text.delta\n")
		fmt.Fprint(w, `data: {"delta":"I will inspect the workspace."}`+"\n\n")
		fmt.Fprint(w, "event: response.output_item.done\n")
		fmt.Fprint(w, `data: {"output_index":1,"item":{"type":"function_call","call_id":"call_read","name":"read_file","arguments":{"path":"README.md"}}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newLMStudioTestClient(t, server.URL+"/v1")
	events := collectLMStudioEvents(t, client, lmStudioToolOptions("read_file"))

	if got := textFromEvents(events); got != "I will inspect the workspace." {
		t.Fatalf("text = %q, want streamed assistant text", got)
	}
	tools := toolUseEvents(events)
	if len(tools) != 1 {
		t.Fatalf("tool events = %#v, want one", tools)
	}
	if tools[0].ToolUseID != "call_read" || tools[0].ToolName != "read_file" || tools[0].ToolInput != `{"path":"README.md"}` {
		t.Fatalf("tool event = %#v, want call_read read_file README", tools[0])
	}
}

// TestClientStreamsLMStudioResponsesConvertsNullAllowedMountsToEmptyArray verifies the
// behavior covered by client streams lm studio responses converts null allowed mounts to empty
// array.
func TestClientStreamsLMStudioResponsesConvertsNullAllowedMountsToEmptyArray(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.output_item.done\n")
		fmt.Fprint(w, `data: {"output_index":0,"item":{"type":"function_call","call_id":"call_bash","name":"bash","arguments":{"allowedMounts":null,"autoInstallMissingTools":false,"command":"pwd","stdin":null}}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newLMStudioTestClient(t, server.URL+"/v1")
	events := collectLMStudioEvents(t, client, lmStudioToolOptions("bash"))

	tools := toolUseEvents(events)
	if len(tools) != 1 {
		t.Fatalf("tool events = %#v, want one", tools)
	}
	if tools[0].ToolInput != `{"allowedMounts":[],"autoInstallMissingTools":false,"command":"pwd"}` {
		t.Fatalf("tool input = %q, want allowedMounts null converted to empty array", tools[0].ToolInput)
	}
}

// TestClientStreamsLMStudioResponsesCompletedOutputPayload verifies the behavior covered by
// client streams lm studio responses completed output payload.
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
	if reason := stopReasonEvent(events); reason != "end_turn" {
		t.Fatalf("stop reason = %q, want end_turn", reason)
	}
}

// TestClientStreamsLMStudioResponsesNonSSEJSONFallback verifies the behavior covered by client
// streams lm studio responses non ssejson fallback.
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

// TestClientStreamsLMStudioResponsesDoesNotDuplicateCompletedToolCall verifies the behavior
// covered by client streams lm studio responses does not duplicate completed tool call.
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

// newLMStudioTestClient implements the new lm studio test client operation.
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

// newNativeLMStudioTestClient implements the new native lm studio test client operation.
func newNativeLMStudioTestClient(t *testing.T, baseURL string) *Client {
	t.Helper()
	t.Setenv("OPENAI_BASE_URL", "")
	provider := "local-lmstudio"
	model := "qwopus3.6-35b-a3b-v1"
	cfg := &config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{}}
	cfg.FeatureConfig.DefaultProvider = &provider
	cfg.FeatureConfig.Model = &model
	cfg.FeatureConfig.Providers = map[string]config.ProviderEndpointConfig{
		provider: {
			Type:    "lmstudio",
			BaseURL: baseURL,
			Local:   true,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	return client
}

// lmStudioToolOptions implements the lm studio tool options operation.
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

// collectLMStudioEvents implements the collect lm studio events operation.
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

// collectNativeLMStudioEvents implements the collect native lm studio events operation.
func collectNativeLMStudioEvents(t *testing.T, client *Client, opts SendOptions) []types.AssistantEvent {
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

// textFromEvents implements the text from events operation.
func textFromEvents(events []types.AssistantEvent) string {
	var text strings.Builder
	for _, event := range events {
		if event.Type == types.EventTextDelta {
			text.WriteString(event.TextDelta)
		}
	}
	return text.String()
}

// toolUseEvents implements the tool use events operation.
func toolUseEvents(events []types.AssistantEvent) []types.AssistantEvent {
	var tools []types.AssistantEvent
	for _, event := range events {
		if event.Type == types.EventToolUse {
			tools = append(tools, event)
		}
	}
	return tools
}

// usageEvent implements the usage event operation.
func usageEvent(events []types.AssistantEvent) *types.TokenUsage {
	for _, event := range events {
		if event.Type == types.EventUsage {
			return event.Usage
		}
	}
	return nil
}

// stopReasonEvent implements the stop reason event operation.
func stopReasonEvent(events []types.AssistantEvent) string {
	for _, event := range events {
		if event.Type == types.EventMessageDelta && event.StopReason != "" {
			return event.StopReason
		}
	}
	return ""
}

// TestProcessLMStudioChatFrameCumulativeMessageDeltas verifies that native LM Studio
// streams that send cumulative message.delta content snapshots are normalized to
// append-only deltas before reaching the UI.
func TestProcessLMStudioChatFrameCumulativeMessageDeltas(t *testing.T) {
	events := make(chan types.AssistantEvent, 8)
	var currentText strings.Builder
	var currentReasoning strings.Builder
	stopReasonEmitted := false
	resultEmitted := false
	toolCalls := make(map[uint32]*openAICompatibleToolCallState)
	emittedToolCalls := make(map[string]struct{})

	frames := []string{
		`{"type":"message.delta","content":"Hel"}`,
		`{"type":"message.delta","content":"Hello"}`,
		`{"type":"message.delta","content":"Hello"}`,
		`{"type":"message.delta","content":"Hello world"}`,
	}
	for _, frame := range frames {
		if err := processLMStudioChatFrame(frame, "test", events, &currentText, &currentReasoning, &stopReasonEmitted, &resultEmitted, toolCalls, emittedToolCalls); err != nil {
			t.Fatalf("processLMStudioChatFrame error: %v", err)
		}
	}
	close(events)

	var got strings.Builder
	for event := range events {
		if event.Type == types.EventTextDelta {
			got.WriteString(event.TextDelta)
		}
	}
	if got.String() != "Hello world" {
		t.Fatalf("streamed text = %q, want %q", got.String(), "Hello world")
	}
	if currentText.String() != "Hello world" {
		t.Fatalf("currentText = %q, want %q", currentText.String(), "Hello world")
	}
}

// TestProcessLMStudioChatFrameTokenMessageDeltas verifies true token deltas still
// pass through unchanged.
func TestProcessLMStudioChatFrameTokenMessageDeltas(t *testing.T) {
	events := make(chan types.AssistantEvent, 8)
	var currentText strings.Builder
	var currentReasoning strings.Builder
	stopReasonEmitted := false
	resultEmitted := false
	toolCalls := make(map[uint32]*openAICompatibleToolCallState)
	emittedToolCalls := make(map[string]struct{})

	frames := []string{
		`{"type":"message.delta","content":"Hel"}`,
		`{"type":"message.delta","content":"lo"}`,
		`{"type":"message.delta","content":" world"}`,
	}
	for _, frame := range frames {
		if err := processLMStudioChatFrame(frame, "", events, &currentText, &currentReasoning, &stopReasonEmitted, &resultEmitted, toolCalls, emittedToolCalls); err != nil {
			t.Fatalf("processLMStudioChatFrame error: %v", err)
		}
	}
	close(events)

	var got strings.Builder
	for event := range events {
		if event.Type == types.EventTextDelta {
			got.WriteString(event.TextDelta)
		}
	}
	if got.String() != "Hello world" {
		t.Fatalf("streamed text = %q, want %q", got.String(), "Hello world")
	}
}
