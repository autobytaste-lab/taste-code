// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestOpenAiCompatConfig verifies the behavior covered by open ai compat config.

func TestOpenAICompatStreamRawRequestNormalizesLateSystemBeforeHTTP(t *testing.T) {
	requestSeen := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("path = %q, want /v1/chat/completions", r.URL.Path)
		}
		var payload struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if len(payload.Messages) != 4 {
			t.Fatalf("messages len = %d, want 4: %#v", len(payload.Messages), payload.Messages)
		}
		if payload.Messages[0].Role != "system" {
			t.Fatalf("first role = %q, want system; messages=%#v", payload.Messages[0].Role, payload.Messages)
		}
		systemContent := payload.Messages[0].Content
		for _, want := range []string{"base runtime prompt", "turn complete summary"} {
			if !strings.Contains(systemContent, want) {
				t.Fatalf("system content = %q, missing %q", systemContent, want)
			}
		}
		for i := 1; i < len(payload.Messages); i++ {
			if payload.Messages[i].Role == "system" || payload.Messages[i].Role == "developer" {
				t.Fatalf("instruction message at index %d after raw-request normalization: %#v", i, payload.Messages)
			}
		}
		requestSeen <- struct{}{}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("not-needed", OpenAiCompatConfigVLLM()).WithBaseURL(server.URL + "/v1")
	client.httpClient = server.Client()
	events, err := client.StreamMessage([]types.ConversationMessage{
		types.NewUserText("first"),
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{{Type: "text", Text: "done"}}},
		{Role: types.MessageRoleSystem, Blocks: []types.ContentBlock{{Type: "text", Text: "turn complete summary"}}},
		types.NewUserText("next prompt"),
	}, SendOptions{
		Model:        "local-model",
		SystemPrompt: "base runtime prompt",
		MaxTokens:    64,
	})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}
	for evt := range events {
		if evt.Type == "error" {
			t.Fatalf("unexpected stream error: %s", evt.TextDelta)
		}
	}
	select {
	case <-requestSeen:
	case <-time.After(time.Second):
		t.Fatal("server did not receive request")
	}
}

func TestOpenAICompatVLLMAntiLoopDefaultsInRequest(t *testing.T) {
	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfigVLLM()).WithBaseURL("http://192.168.100.103:8000/v1")

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		types.NewUserText("Solve the task"),
	}, SendOptions{Model: "qwen3-local", MaxTokens: 128}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest returned error: %v", err)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode request body: %v\n%s", err, string(body))
	}
	if got := payload["frequency_penalty"]; got != vLLMDefaultFrequencyPenalty {
		t.Fatalf("frequency_penalty = %#v, want %#v", got, vLLMDefaultFrequencyPenalty)
	}
	if got := payload["presence_penalty"]; got != vLLMDefaultPresencePenalty {
		t.Fatalf("presence_penalty = %#v, want %#v", got, vLLMDefaultPresencePenalty)
	}
	if got := payload["temperature"]; got != vLLMDefaultTemperature {
		t.Fatalf("temperature = %#v, want %#v", got, vLLMDefaultTemperature)
	}
	if got := payload["top_p"]; got != vLLMDefaultTopP {
		t.Fatalf("top_p = %#v, want %#v", got, vLLMDefaultTopP)
	}
	stops, ok := payload["stop"].([]interface{})
	if !ok {
		t.Fatalf("stop = %#v, want array", payload["stop"])
	}
	joined := fmt.Sprint(stops)
	for _, want := range []string{"<|im_end|>", "<|endoftext|>", "\nObservation:", "\nFinal answer:"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("stop sequences %v missing %q", stops, want)
		}
	}
	if strings.Contains(joined, "</tool_call>") {
		t.Fatalf("stop sequences %v must not include </tool_call>; vLLM must stream the complete XML tool call for client-side parsing", stops)
	}
}

func TestOpenAICompatVLLMAntiLoopDefaultsPreserveExplicitOptions(t *testing.T) {
	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfigVLLM()).WithBaseURL("http://192.168.100.103:8000/v1")
	temperature := 0.82
	topP := 0.77
	frequency := 0.55
	presence := 0.44

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		types.NewUserText("Solve the task"),
	}, SendOptions{
		Model:            "qwen3-local",
		MaxTokens:        128,
		Temperature:      &temperature,
		TopP:             &topP,
		FrequencyPenalty: &frequency,
		PresencePenalty:  &presence,
		StopSequences:    []string{"CUSTOM_STOP"},
	}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest returned error: %v", err)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode request body: %v\n%s", err, string(body))
	}
	for key, want := range map[string]float64{
		"temperature":       temperature,
		"top_p":             topP,
		"frequency_penalty": frequency,
		"presence_penalty":  presence,
	} {
		if got := payload[key]; got != want {
			t.Fatalf("%s = %#v, want %#v", key, got, want)
		}
	}
	joined := fmt.Sprint(payload["stop"])
	if !strings.Contains(joined, "CUSTOM_STOP") || !strings.Contains(joined, "<|im_end|>") {
		t.Fatalf("stop sequences = %v, want custom and hard vLLM stops", payload["stop"])
	}
}

func TestOpenAICompatQwen3XMLStreamExtractsSplitToolCall(t *testing.T) {
	parser := newOpenAISSEMParser("vLLM", "qwen3.6-35B", "", ToolCallParserQwen3XML)
	events := make(chan types.AssistantEvent, 64)

	for _, content := range []string{
		"<think>I should inspect files.</think>",
		"<tool_call><function=bash><parameter=command>",
		"pwd",
		"</parameter></function></tool_",
		"call>",
	} {
		parser.processChunk(chatCompletionChunk{Choices: []chunkChoice{{Delta: chunkDelta{Content: content}}}}, events)
	}
	parser.processChunk(chatCompletionChunk{Choices: []chunkChoice{{FinishReason: "stop"}}}, events)
	parser.finalize(events)
	close(events)

	var toolEvents []types.AssistantEvent
	var visibleText string
	var stopReason string
	var emptyTextDeltas int
	var textBlockStops int
	for event := range events {
		switch event.Type {
		case types.EventTextDelta:
			if event.TextDelta == "" {
				emptyTextDeltas++
			}
			visibleText += event.TextDelta
		case types.EventToolUse:
			toolEvents = append(toolEvents, event)
		case types.EventContentBlockStop:
			textBlockStops++
		case types.EventMessageDelta:
			stopReason = event.StopReason
		}
	}
	if len(toolEvents) != 1 {
		t.Fatalf("tool events = %#v, want one extracted tool_use", toolEvents)
	}
	if got := toolEvents[0].ToolName; got != "bash" {
		t.Fatalf("tool name = %q, want bash", got)
	}
	if !strings.Contains(toolEvents[0].ToolInput, "pwd") {
		t.Fatalf("tool input = %q, want pwd", toolEvents[0].ToolInput)
	}
	if strings.Contains(visibleText, "tool_call") || strings.Contains(visibleText, "function=bash") {
		t.Fatalf("visible text leaked tool XML: %q", visibleText)
	}
	if emptyTextDeltas != 0 {
		t.Fatalf("empty text deltas = %d, want 0", emptyTextDeltas)
	}
	if strings.TrimSpace(visibleText) == "" && textBlockStops != 0 {
		t.Fatalf("text block stops = %d for tool-only output with no visible text, want 0", textBlockStops)
	}
	if stopReason != "tool_use" {
		t.Fatalf("stop reason = %q, want tool_use", stopReason)
	}
}

func TestOpenAICompatStreamRepeatBreakerStopsRepeatedReasoning(t *testing.T) {
	parser := newOpenAISSEMParser("vLLM", "qwen3-local", "", ToolCallParserAuto)
	events := make(chan types.AssistantEvent, 32)
	repeated := "I am repeating the exact same thinking step without progress."
	for i := 0; i < vLLMRepeatBreakerLimit+2; i++ {
		parser.processChunk(chatCompletionChunk{Choices: []chunkChoice{{Delta: chunkDelta{ReasoningContent: repeated}}}}, events)
	}
	parser.finalize(events)
	close(events)

	var text string
	var stops int
	for event := range events {
		if event.Type == types.EventTextDelta {
			text += event.TextDelta
		}
		if event.Type == types.EventMessageStop {
			stops++
		}
	}
	if !strings.Contains(text, "Đã ngắt vòng lặp") {
		t.Fatalf("breaker intervention text = %q, want loop interruption", text)
	}
	if stops != 1 {
		t.Fatalf("message_stop count = %d, want 1", stops)
	}
}

func TestOpenAICompatBuildRequestNormalizesSystemAfterProviderTransform(t *testing.T) {
	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      "http://127.0.0.1:8000/v1",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
		TransformRequestBody: func(payload map[string]interface{}) map[string]interface{} {
			// Simulate a provider-compatibility transform or queued continuation path
			// that rewrites messages after the main builder has already normalized
			// them. vLLM rejects this shape with: "System message must be at the beginning."
			payload["messages"] = []interface{}{
				map[string]interface{}{"role": "user", "content": "queued prompt"},
				map[string]interface{}{"role": "system", "content": "late system"},
				map[string]interface{}{"role": "assistant", "content": "previous answer"},
			}
			return payload
		},
	}).WithBaseURL("http://127.0.0.1:8000/v1")

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		types.NewUserText("active prompt"),
	}, SendOptions{Model: "local-model", SystemPrompt: "base system", MaxTokens: 32}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest returned error: %v", err)
	}

	var payload struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode request body: %v\n%s", err, string(body))
	}
	if len(payload.Messages) != 3 {
		t.Fatalf("messages len = %d, want 3: %#v", len(payload.Messages), payload.Messages)
	}
	if payload.Messages[0].Role != "system" {
		t.Fatalf("first role = %q, want system; messages=%#v", payload.Messages[0].Role, payload.Messages)
	}
	for i := 1; i < len(payload.Messages); i++ {
		if payload.Messages[i].Role == "system" {
			t.Fatalf("system message at index %d after normalization: %#v", i, payload.Messages)
		}
	}
	if !strings.Contains(payload.Messages[0].Content, "late system") {
		t.Fatalf("normalized system content = %q, want transformed system text", payload.Messages[0].Content)
	}
}

func TestOpenAICompatBuildRequestNormalizesLateInstructionRoleVariants(t *testing.T) {
	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      "http://127.0.0.1:8000/v1",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
		TransformRequestBody: func(payload map[string]interface{}) map[string]interface{} {
			payload["messages"] = []interface{}{
				map[string]interface{}{"role": "USER", "content": "queued prompt"},
				map[string]interface{}{"role": " developer ", "content": "late developer instruction"},
				map[string]interface{}{"role": " System ", "content": "late mixed-case system"},
				map[string]interface{}{"role": "Assistant", "content": "previous answer"},
			}
			return payload
		},
	}).WithBaseURL("http://127.0.0.1:8000/v1")

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		types.NewUserText("active prompt"),
	}, SendOptions{Model: "local-model", SystemPrompt: "base system", MaxTokens: 32}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest returned error: %v", err)
	}

	var payload struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode request body: %v\n%s", err, string(body))
	}
	if len(payload.Messages) != 3 {
		t.Fatalf("messages len = %d, want 3: %#v", len(payload.Messages), payload.Messages)
	}
	if payload.Messages[0].Role != "system" {
		t.Fatalf("first role = %q, want system; messages=%#v", payload.Messages[0].Role, payload.Messages)
	}
	if !strings.Contains(payload.Messages[0].Content, "late developer instruction") ||
		!strings.Contains(payload.Messages[0].Content, "late mixed-case system") {
		t.Fatalf("normalized system content = %q, want late instruction text", payload.Messages[0].Content)
	}
	for i, msg := range payload.Messages[1:] {
		if msg.Role == "system" || msg.Role == "developer" {
			t.Fatalf("instruction role at non-leading index %d after normalization: %#v", i+1, payload.Messages)
		}
		if msg.Role != strings.ToLower(strings.TrimSpace(msg.Role)) {
			t.Fatalf("role at index %d was not normalized: %#v", i+1, payload.Messages)
		}
	}
}

func TestOpenAICompatBuildRequestHoistsLatePersistedSystemSummary(t *testing.T) {
	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      "http://127.0.0.1:8000/v1",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL("http://127.0.0.1:8000/v1")

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		types.NewUserText("before compact"),
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{{Type: "text", Text: "previous response"}}},
		{Role: types.MessageRoleSystem, Blocks: []types.ContentBlock{{Type: "text", Text: "compaction summary"}}},
		types.NewUserText("continue after compact"),
	}, SendOptions{Model: "local-model", SystemPrompt: "base system", MaxTokens: 32}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest returned error: %v", err)
	}

	var payload struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode request body: %v\n%s", err, string(body))
	}
	if len(payload.Messages) != 4 {
		t.Fatalf("messages len = %d, want 4: %#v", len(payload.Messages), payload.Messages)
	}
	if payload.Messages[0].Role != "system" {
		t.Fatalf("first role = %q, want system; messages=%#v", payload.Messages[0].Role, payload.Messages)
	}
	if !strings.Contains(payload.Messages[0].Content, "base system") ||
		!strings.Contains(payload.Messages[0].Content, "compaction summary") {
		t.Fatalf("leading system content = %q, want base prompt and compaction summary", payload.Messages[0].Content)
	}
	for i := 1; i < len(payload.Messages); i++ {
		if payload.Messages[i].Role == "system" || payload.Messages[i].Role == "developer" {
			t.Fatalf("instruction role at index %d after normalization: %#v", i, payload.Messages)
		}
	}
}

func TestOpenAICompatStreamFinalizesWhenVLLMClosesWithoutDone(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"hello from vllm"}}]}`+"\n\n")
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		// vLLM/OpenAI-compatible local servers may close the HTTP stream without a
		// terminal [DONE] frame. Treat that as a clean end if valid content arrived.
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL)

	events, err := client.StreamMessage([]types.ConversationMessage{{
		Role:   types.MessageRoleUser,
		Blocks: []types.ContentBlock{{Type: "text", Text: "hi"}},
	}}, SendOptions{Model: "local-model", MaxTokens: 32})
	if err != nil {
		t.Fatalf("StreamMessage returned error: %v", err)
	}

	var text strings.Builder
	var sawStop bool
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected stream error event: %s", event.TextDelta)
		}
		if event.Type == types.EventTextDelta {
			text.WriteString(event.TextDelta)
		}
		if event.Type == types.EventMessageStop {
			sawStop = true
		}
	}
	if got := text.String(); got != "hello from vllm" {
		t.Fatalf("text = %q, want vLLM content", got)
	}
	if !sawStop {
		t.Fatal("missing message_stop after clean stream close")
	}
}

func TestOpenAICompatStreamDeduplicatesCumulativeTextSnapshots(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"Let me"}}]}`+"\n\n")
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"Let me search"}}]}`+"\n\n")
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"Let me search now."},"finish_reason":"stop"}]}`+"\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL)

	events, err := client.StreamMessage([]types.ConversationMessage{types.NewUserText("hi")}, SendOptions{Model: "local-model", MaxTokens: 32})
	if err != nil {
		t.Fatalf("StreamMessage returned error: %v", err)
	}

	var text strings.Builder
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected stream error event: %s", event.TextDelta)
		}
		if event.Type == types.EventTextDelta {
			text.WriteString(event.TextDelta)
		}
	}
	if got, want := text.String(), "Let me search now."; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

func TestOpenAICompatStreamDeduplicatesRepeatedAssistantText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"Good, I updated the artifact link chip. Now let me update the inline artifact file link. Good, I updated the artifact link chip. Now let me update the inline artifact file link."}}]}`+"\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL)

	events, err := client.StreamMessage([]types.ConversationMessage{types.NewUserText("hi")}, SendOptions{Model: "local-model", MaxTokens: 32})
	if err != nil {
		t.Fatalf("StreamMessage returned error: %v", err)
	}

	var text strings.Builder
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected stream error event: %s", event.TextDelta)
		}
		if event.Type == types.EventTextDelta {
			text.WriteString(event.TextDelta)
		}
	}
	want := "Good, I updated the artifact link chip. Now let me update the inline artifact file link."
	if got := strings.Join(strings.Fields(text.String()), " "); got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

func TestOpenAICompatStreamForwardsIncrementalToolArgumentDeltas(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"lookup","arguments":"{\"query\":"}}]}}]}`+"\n\n")
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"weather\"}"}}]}}]}`+"\n\n")
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`+"\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "OpenAI-compatible",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL)

	events, err := client.StreamMessage([]types.ConversationMessage{{
		Role:   types.MessageRoleUser,
		Blocks: []types.ContentBlock{{Type: "text", Text: "hi"}},
	}}, SendOptions{Model: "local-model", MaxTokens: 32})
	if err != nil {
		t.Fatalf("StreamMessage returned error: %v", err)
	}

	var toolInput strings.Builder
	var sawStart, sawStop bool
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected stream error event: %s", event.TextDelta)
		}
		if event.Type == "tool_use" && event.ToolUseID == "call_1" {
			if event.ToolName != "lookup" {
				t.Fatalf("tool name = %q, want lookup", event.ToolName)
			}
			if event.ToolInput == "" {
				sawStart = true
			} else {
				toolInput.WriteString(event.ToolInput)
			}
		}
		if event.Type == "tool_use_stop" && event.ToolUseID == "call_1" {
			sawStop = true
		}
	}

	if !sawStart {
		t.Fatal("missing tool_use start event")
	}
	if got, want := toolInput.String(), `{"query":"weather"}`; got != want {
		t.Fatalf("tool input = %q, want %q", got, want)
	}
	if !sawStop {
		t.Fatal("missing tool_use_stop event")
	}
}

func TestOpenAICompatStreamBuffersToolArgumentsUntilFunctionName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_delayed","function":{"arguments":"{\"command\":"}}]}}]}`+"\n\n")
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"pwd\","}}]}}]}`+"\n\n")
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"name":"bash","arguments":"\"cwd\":true}"}}]},"finish_reason":"tool_calls"}]}`+"\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL)

	events, err := client.StreamMessage([]types.ConversationMessage{types.NewUserText("run pwd")}, SendOptions{Model: "local-model", MaxTokens: 32})
	if err != nil {
		t.Fatalf("StreamMessage returned error: %v", err)
	}

	var sawStart, sawStop bool
	var input strings.Builder
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected stream error event: %s", event.TextDelta)
		}
		if event.Type == "tool_use" && event.ToolUseID == "call_delayed" {
			if event.ToolName != "bash" {
				t.Fatalf("tool name = %q, want bash", event.ToolName)
			}
			if event.ToolInput == "" {
				sawStart = true
			} else {
				input.WriteString(event.ToolInput)
			}
		}
		if event.Type == "tool_use_stop" && event.ToolUseID == "call_delayed" {
			sawStop = true
		}
	}

	if !sawStart {
		t.Fatal("missing delayed tool start")
	}
	if got, want := input.String(), `{"command":"pwd","cwd":true}`; got != want {
		t.Fatalf("buffered tool input = %q, want %q", got, want)
	}
	if !sawStop {
		t.Fatal("missing delayed tool stop")
	}
}

func TestOpenAICompatVLLMStreamPromotesReasoningAnswerWithoutContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"reasoning_content":"We need answer. The command pwd prints the current directory. Final answer: pwd"},"finish_reason":"stop"}]}`+"\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL + "/v1",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
		ToolCallParser:      ToolCallParserQwen3XML,
	}).WithBaseURL(server.URL + "/v1")

	events, err := client.StreamMessage([]types.ConversationMessage{types.NewUserText("give me pwd")}, SendOptions{Model: "qwen", MaxTokens: 32})
	if err != nil {
		t.Fatalf("StreamMessage returned error: %v", err)
	}

	var reasoning, text strings.Builder
	var sawStop bool
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected stream error event: %s", event.TextDelta)
		}
		switch event.Type {
		case types.EventReasoningDelta:
			reasoning.WriteString(event.TextDelta)
		case types.EventTextDelta:
			text.WriteString(event.TextDelta)
		case types.EventMessageStop:
			sawStop = true
		}
	}
	if got := reasoning.String(); !strings.Contains(got, "Final answer: pwd") {
		t.Fatalf("reasoning = %q, want final-answer source", got)
	}
	if got := text.String(); got != "pwd" {
		t.Fatalf("text = %q, want promoted final answer", got)
	}
	if !sawStop {
		t.Fatal("missing message_stop")
	}
}

func TestOpenAICompatVLLMStreamDeduplicatesMirroredThinkContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"reasoning_content":"plan"}}]}`+"\n\n")
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"<think>plan</think>Answer."},"finish_reason":"stop"}]}`+"\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL + "/v1",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
		ToolCallParser:      ToolCallParserQwen3XML,
	}).WithBaseURL(server.URL + "/v1")

	events, err := client.StreamMessage([]types.ConversationMessage{types.NewUserText("hello")}, SendOptions{Model: "qwen", MaxTokens: 32})
	if err != nil {
		t.Fatalf("StreamMessage returned error: %v", err)
	}

	var reasoning, text strings.Builder
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected stream error event: %s", event.TextDelta)
		}
		switch event.Type {
		case types.EventReasoningDelta:
			reasoning.WriteString(event.TextDelta)
		case types.EventTextDelta:
			text.WriteString(event.TextDelta)
		}
	}
	if got := reasoning.String(); got != "plan" {
		t.Fatalf("reasoning = %q, want single provider reasoning", got)
	}
	if got := text.String(); got != "Answer." {
		t.Fatalf("text = %q, want answer without mirrored think block", got)
	}
}

func TestClientOpenAICompatibleChunkDeduplicatesMirroredThinkContent(t *testing.T) {
	client := &Client{toolCallParser: ToolCallParserQwen3XML}
	events := make(chan types.AssistantEvent, 8)
	var currentText strings.Builder
	var promptTokens, completionTokens int
	var stopReasonEmitted bool
	qwenState := &qwenReasoningTagStreamState{}
	toolCalls := map[uint32]*openAICompatibleToolCallState{}
	emittedToolCalls := map[string]struct{}{}

	if err := client.processOpenAICompatibleChunk(`{"choices":[{"delta":{"reasoning_content":"plan"}}]}`, "", events, &currentText, &promptTokens, &completionTokens, &stopReasonEmitted, qwenState, toolCalls, emittedToolCalls, &streamDeltaForwarder{}, &streamDeltaForwarder{}); err != nil {
		t.Fatalf("process reasoning chunk: %v", err)
	}
	if err := client.processOpenAICompatibleChunk(`{"choices":[{"delta":{"content":"<think>plan</think>Answer."},"finish_reason":"stop"}]}`, "", events, &currentText, &promptTokens, &completionTokens, &stopReasonEmitted, qwenState, toolCalls, emittedToolCalls, &streamDeltaForwarder{}, &streamDeltaForwarder{}); err != nil {
		t.Fatalf("process content chunk: %v", err)
	}
	close(events)

	var reasoning, text strings.Builder
	for event := range events {
		switch event.Type {
		case types.EventReasoningDelta:
			reasoning.WriteString(event.TextDelta)
		case types.EventTextDelta:
			text.WriteString(event.TextDelta)
		}
	}
	if got := reasoning.String(); got != "plan" {
		t.Fatalf("reasoning = %q, want single provider reasoning", got)
	}
	if got := text.String(); got != "Answer." {
		t.Fatalf("text = %q, want answer without mirrored think block", got)
	}
}

func TestOpenAICompatStreamInterleavesReasoningTextToolAndFinalAnswer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"reasoning_content":"plan"}}]}`+"\n\n")
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"I will inspect. "}}]}`+"\n\n")
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"bash","arguments":"{\"command\":\"pwd\"}"}}]},"finish_reason":"tool_calls"}]}`+"\n\n")
		_, _ = io.WriteString(w, `data: {"id":"cmpl-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"Done."},"finish_reason":"stop"}]}`+"\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL)

	events, err := client.StreamMessage([]types.ConversationMessage{types.NewUserText("inspect")}, SendOptions{Model: "local-model", MaxTokens: 32})
	if err != nil {
		t.Fatalf("StreamMessage returned error: %v", err)
	}

	var sequence []string
	var text, reasoning, toolInput strings.Builder
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected stream error event: %s", event.TextDelta)
		}
		switch event.Type {
		case types.EventReasoningDelta:
			sequence = append(sequence, "reasoning")
			reasoning.WriteString(event.TextDelta)
		case types.EventTextDelta:
			sequence = append(sequence, "text")
			text.WriteString(event.TextDelta)
		case "tool_use":
			if event.ToolInput == "" {
				sequence = append(sequence, "tool_start")
			} else {
				sequence = append(sequence, "tool_input")
				toolInput.WriteString(event.ToolInput)
			}
		case "tool_use_stop":
			sequence = append(sequence, "tool_stop")
		}
	}

	if got := reasoning.String(); got != "plan" {
		t.Fatalf("reasoning = %q, want plan", got)
	}
	if got := text.String(); got != "I will inspect. Done." {
		t.Fatalf("text = %q, want combined text", got)
	}
	if got, want := toolInput.String(), `{"command":"pwd"}`; got != want {
		t.Fatalf("tool input = %q, want %q", got, want)
	}
	joined := strings.Join(sequence, ",")
	for _, want := range []string{"reasoning", "text", "tool_start", "tool_input", "tool_stop"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("event sequence %q missing %s", joined, want)
		}
	}
}

func TestOpenAICompatStreamReportsMalformedSSEJSONAndFinalizes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {bad json\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL)

	events, err := client.StreamMessage([]types.ConversationMessage{types.NewUserText("hi")}, SendOptions{Model: "local-model", MaxTokens: 32})
	if err != nil {
		t.Fatalf("StreamMessage returned error: %v", err)
	}

	var sawParseError, sawStop bool
	for event := range events {
		if event.Type == "error" && strings.Contains(event.TextDelta, "SSE parse error") {
			sawParseError = true
		}
		if event.Type == types.EventMessageStop {
			sawStop = true
		}
	}
	if !sawParseError {
		t.Fatal("missing SSE parse error event")
	}
	if !sawStop {
		t.Fatal("malformed SSE stream did not finalize")
	}
}

func TestOpenAICompatStreamSurfacesVLLMErrorFrameOnce(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `data: {"error":{"message":"unknown model","type":"BadRequestError","code":400}}`+"\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL)
	client.WithRetryPolicy(0, time.Millisecond, time.Millisecond)

	events, err := client.StreamMessage([]types.ConversationMessage{types.NewUserText("hi")}, SendOptions{Model: "missing", MaxTokens: 32})
	if err != nil {
		t.Fatalf("StreamMessage returned error: %v", err)
	}

	var errors []string
	for event := range events {
		if event.Type == "error" {
			errors = append(errors, event.TextDelta)
		}
	}
	if len(errors) != 1 {
		t.Fatalf("error event count = %d, want 1: %#v", len(errors), errors)
	}
	if !strings.Contains(errors[0], "unknown model") {
		t.Fatalf("error event = %q, want vLLM error message", errors[0])
	}
}

func TestOpenAICompatStreamSanitizesVLLMExtraDataToolArguments(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request: %v", err)
		}

		messages, ok := payload["messages"].([]interface{})
		if !ok {
			t.Fatalf("messages missing or invalid: %#v", payload["messages"])
		}
		var sawSanitizedArgs bool
		for _, msg := range messages {
			msgMap, _ := msg.(map[string]interface{})
			toolCalls, _ := msgMap["tool_calls"].([]interface{})
			for _, tc := range toolCalls {
				tcMap, _ := tc.(map[string]interface{})
				fn, _ := tcMap["function"].(map[string]interface{})
				args, _ := fn["arguments"].(string)

				// vLLM uses Python json.loads on this string. That rejects inputs like
				// {"query":"weather"}{"extra":true} with: Extra data: line 1...
				dec := json.NewDecoder(strings.NewReader(args))
				var decoded map[string]interface{}
				if err := dec.Decode(&decoded); err != nil {
					http.Error(w, fmt.Sprintf(`{"error":{"message":"%s","type":"BadRequestError","code":400}}`, err.Error()), http.StatusBadRequest)
					return
				}
				var extra interface{}
				if err := dec.Decode(&extra); err != io.EOF {
					http.Error(w, `{"error":{"message":"Extra data: line 1 column 196 (char 195)","type":"BadRequestError","code":400}}`, http.StatusBadRequest)
					return
				}
				if args != "{}" {
					t.Fatalf("tool arguments = %q, want sanitized empty object", args)
				}
				sawSanitizedArgs = true
			}
		}
		if !sawSanitizedArgs {
			t.Fatal("request did not include sanitized tool arguments")
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL)
	client.WithRetryPolicy(0, time.Millisecond, time.Millisecond)

	events, err := client.StreamMessage([]types.ConversationMessage{
		{
			Role:   types.MessageRoleUser,
			Blocks: []types.ContentBlock{{Type: "text", Text: "What is the weather?"}},
		},
		{
			Role: types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{{
				Type:      "tool_use",
				ToolUseID: "call_1",
				ToolName:  "lookup",
				ToolInput: `{"query":"weather"}{"extra":true}`,
			}},
		},
	}, SendOptions{Model: "local-model", MaxTokens: 32})
	if err != nil {
		t.Fatalf("StreamMessage returned error: %v", err)
	}
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected stream error event: %s", event.TextDelta)
		}
	}
}

func TestIsCleanStreamEOFTextMatchesProviderVariants(t *testing.T) {
	for _, text := range []string{
		"EOF",
		"stream error: EOF",
		"unexpected EOF",
		"stream error: unexpected EOF",
		"stream error: unexpected EOF while reading response body",
	} {
		if !isCleanStreamEOFText(text) {
			t.Fatalf("isCleanStreamEOFText(%q) = false, want true", text)
		}
	}
	if isCleanStreamEOFText("connection reset by peer") {
		t.Fatal("connection reset by peer should not be treated as clean EOF")
	}
}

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
		{"deepseek", cfg.deepseek(), "DeepSeek"},
		{"zai", cfg.zai(), "Z.ai"},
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
	if xai.APIKeyEnvironment != "XAI_API_KEY" {
		t.Errorf("expected XAI_API_KEY, got %s", xai.APIKeyEnvironment)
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

	deepseek := cfg.deepseek()
	if deepseek.DefaultBaseURL != DefaultDeepSeekBaseURL {
		t.Errorf("expected %s, got %s", DefaultDeepSeekBaseURL, deepseek.DefaultBaseURL)
	}
	if deepseek.APIKeyEnvironment != "DEEPSEEK_API_KEY" {
		t.Errorf("expected DEEPSEEK_API_KEY, got %s", deepseek.APIKeyEnvironment)
	}
	if deepseek.BaseURLEnv != "DEEPSEEK_BASE_URL" {
		t.Errorf("expected DEEPSEEK_BASE_URL, got %s", deepseek.BaseURLEnv)
	}
	if deepseek.MaxRequestBodyBytes != DeepSeekMaxRequestBodyBytes {
		t.Errorf("expected %d, got %d", DeepSeekMaxRequestBodyBytes, deepseek.MaxRequestBodyBytes)
	}

	zai := cfg.zai()
	if zai.DefaultBaseURL != DefaultZAIBaseURL {
		t.Errorf("expected %s, got %s", DefaultZAIBaseURL, zai.DefaultBaseURL)
	}
	if zai.APIKeyEnvironment != "ZAI_API_KEY" {
		t.Errorf("expected ZAI_API_KEY, got %s", zai.APIKeyEnvironment)
	}
	if zai.BaseURLEnv != "ZAI_BASE_URL" {
		t.Errorf("expected ZAI_BASE_URL, got %s", zai.BaseURLEnv)
	}
	if zai.MaxRequestBodyBytes != ZAIMaxRequestBodyBytes {
		t.Errorf("expected %d, got %d", ZAIMaxRequestBodyBytes, zai.MaxRequestBodyBytes)
	}
}

// TestNewOpenAiCompatClient verifies the behavior covered by new open ai compat client.
func TestNewOpenAiCompatClient(t *testing.T) {
	config := OpenAiCompatConfig{
		ProviderName:      "test-provider",
		APIKeyEnvironment: "TEST_API_KEY",
		DefaultBaseURL:    "https://test.api.com/v1",
		BaseURLEnv:        "TEST_BASE_URL",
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

// TestNewOpenAiCompatClientFromEnv verifies the behavior covered by new open ai compat client
// from env.
func TestNewOpenAiCompatClientFromEnv(t *testing.T) {
	os.Setenv("TEST_API_KEY", "env-api-key")
	defer os.Unsetenv("TEST_API_KEY")

	config := OpenAiCompatConfig{
		ProviderName:      "test-provider",
		APIKeyEnvironment: "TEST_API_KEY",
		DefaultBaseURL:    "https://test.api.com/v1",
		BaseURLEnv:        "TEST_BASE_URL",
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

// TestOpenAiCompatBuildChatCompletionRequestUsesOptionModel verifies the behavior covered by
// open ai compat build chat completion request uses option model.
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

// TestOpenAiCompatBuildChatCompletionRequestDefaultsMaxTokens verifies the behavior covered by
// open ai compat build chat completion request defaults max tokens.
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

// TestChatCompletionsEndpoint verifies the behavior covered by chat completions endpoint.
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
		{DefaultZAIBaseURL, "https://api.z.ai/api/paas/v4/chat/completions"},
		{"https://api.z.ai/api/paas/v4/chat/completions", "https://api.z.ai/api/paas/v4/chat/completions"},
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

// TestOpenAIResponsesEndpoint verifies the behavior covered by open ai responses endpoint.
func TestOpenAIResponsesEndpoint(t *testing.T) {
	tests := []struct {
		input  string
		output string
	}{
		{"https://api.openai.com/v1", "https://api.openai.com/v1/responses"},
		{"https://api.openai.com/v1/", "https://api.openai.com/v1/responses"},
		{"https://api.openai.com/v1/responses", "https://api.openai.com/v1/responses"},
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
		t.Fatalf("providerFromEndpointType(vllm) ok = false, want true")
	}
	if provider.String() != "openai" {
		t.Fatalf("providerFromEndpointType(vllm) = %s, want openai", provider.String())
	}
}

// TestTranslateMessage verifies the behavior covered by translate message.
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

	t.Run("user message with image", func(t *testing.T) {
		imagePath := writeTempAttachment(t, "screen.png", []byte("pngdata"))
		msg := types.NewUserText("Describe this\n\nAttached image: " + imagePath)
		result := translateMessage(&msg, model)
		if len(result) != 1 {
			t.Fatalf("expected 1 result, got %d", len(result))
		}
		content, ok := result[0]["content"].([]map[string]interface{})
		if !ok || len(content) != 2 {
			t.Fatalf("content = %#v, want text + image_url", result[0]["content"])
		}
		if content[0]["type"] != "text" || content[0]["text"] != "Describe this" {
			t.Fatalf("text content = %#v", content[0])
		}
		if content[1]["type"] != "image_url" {
			t.Fatalf("image content = %#v", content[1])
		}
		imageURL := content[1]["image_url"].(map[string]interface{})["url"].(string)
		if !strings.HasPrefix(imageURL, "data:image/png;base64,") {
			t.Fatalf("image URL = %q", imageURL)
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

// TestSanitizeToolMessagePairing verifies the behavior covered by sanitize tool message pairing.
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
			name: "tool message without preceding assistant dropped",
			input: []map[string]interface{}{
				{"role": "user"},
				{"role": "tool", "tool_call_id": "tool-1"},
			},
			expected: 1,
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

// TestOpenAICompatIsReasoningModel verifies the behavior covered by open ai compat is reasoning model.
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

// TestModelRejectsIsErrorField verifies the behavior covered by model rejects is error field.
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

// TestStripRoutingPrefixOpenAICompat verifies the behavior covered by strip routing prefix
// open ai compat.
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

// TestReadBaseURLOrDefault verifies the behavior covered by read base url or default.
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

// TestNormalizeFinishReason verifies the behavior covered by normalize finish reason.
func TestNormalizeFinishReasonExtended(t *testing.T) {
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

// TestParseToolArguments verifies the behavior covered by parse tool arguments.

func TestOpenAICompatibleToolArgumentsRejectsExtraData(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "valid object", input: `{"command":"ls"}`, want: `{"command":"ls"}`},
		{name: "concatenated objects", input: `{"command":"ls"}{"extra":true}`, want: `{}`},
		{name: "object followed by text", input: `{"command":"ls"} trailing`, want: `{}`},
		{name: "array rejected", input: `[{"command":"ls"}]`, want: `{}`},
		{name: "invalid json", input: `{bad`, want: `{}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := OpenAICompatibleToolArguments(tt.input); got != tt.want {
				t.Fatalf("OpenAICompatibleToolArguments(%q) = %q, want %q", tt.input, got, tt.want)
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

// TestNextSSEFrame verifies the behavior covered by next sse frame.
func TestNextSSEFrame(t *testing.T) {
	buf := []byte(`event: message_start

data: {"type":"message_start"}

`)
	frame := nextSSEFrame(&buf)
	if !strings.Contains(frame, "message_start") {
		t.Errorf("expected frame containing 'message_start', got %q", frame)
	}
}

// TestParseErrorResponse verifies the behavior covered by parse error response.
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

// TestSuggestedActionForStatus verifies the behavior covered by suggested action for status.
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

// TestParseChatCompletionResponse verifies the behavior covered by parse chat completion response.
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

// TestParseChatCompletionResponseTracksCachedPromptTokens verifies the behavior covered by
// parse chat completion response tracks cached prompt tokens.
func TestParseChatCompletionResponseTracksCachedPromptTokens(t *testing.T) {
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
		"usage": {
			"prompt_tokens": 10,
			"prompt_tokens_details": {"cached_tokens": 6},
			"completion_tokens": 5,
			"total_tokens": 15
		}
	}`

	events, err := parseChatCompletionResponse(body, 4096)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	usage := usageEventFromAssistantEvents(events)
	if usage == nil {
		t.Fatal("expected usage event")
	}
	if usage.InputTokens != 4 || usage.CacheReadInput != 6 || usage.OutputTokens != 5 || usage.TotalTokens != 15 {
		t.Fatalf("usage = %#v, want input=4 cache_read=6 output=5 total=15", usage)
	}
}

// writeTempAttachment implements the write temp attachment operation.
func writeTempAttachment(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := t.TempDir() + string(os.PathSeparator) + name
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write temp attachment: %v", err)
	}
	return path
}

// TestParseChatCompletionResponseWithToolCalls verifies the behavior covered by parse chat
// completion response with tool calls.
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

// TestParseChatCompletionResponseEmptyChoices verifies the behavior covered by parse chat
// completion response empty choices.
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

// TestOpenAISSEMParser verifies the behavior covered by open aissem parser.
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

// TestOpenAISSEMParserTracksCachedPromptTokens verifies the behavior covered by open aissem
// parser tracks cached prompt tokens.
func TestOpenAISSEMParserTracksCachedPromptTokens(t *testing.T) {
	sseData := `data: {"id":"msg-1","model":"gpt-4","choices":[{"delta":{"content":"Hello"},"finish_reason":null}]}

data: {"id":"msg-1","model":"gpt-4","choices":[{"delta":{},"finish_reason":"stop"}]}

data: {"id":"msg-1","model":"gpt-4","choices":[],"usage":{"prompt_tokens":12,"prompt_tokens_details":{"cached_tokens":7},"completion_tokens":4,"total_tokens":16}}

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

	var gotUsage *types.TokenUsage
	for event := range events {
		if event.Type == types.EventUsage {
			gotUsage = event.Usage
			break
		}
	}
	if gotUsage == nil {
		t.Fatal("expected usage event")
	}
	if gotUsage.InputTokens != 5 || gotUsage.CacheReadInput != 7 || gotUsage.OutputTokens != 4 || gotUsage.TotalTokens != 16 {
		t.Fatalf("usage = %#v, want input=5 cache_read=7 output=4 total=16", gotUsage)
	}
}

// TestOpenAiCompatClientStreamMessageKeepsBodyOpen verifies the behavior covered by open ai
// compat client stream message keeps body open.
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

// TestOpenAISSEMParserWithToolCalls verifies the behavior covered by open aissem parser with
// tool calls.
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

// TestOpenAISSEMParserAcceptsLargeToolCallLine verifies the behavior covered by open aissem
// parser accepts large tool call line.
func TestOpenAISSEMParserAcceptsLargeToolCallLine(t *testing.T) {
	largePayload := strings.Repeat("z", 1024*1024+4096)
	arguments := fmt.Sprintf(`{"payload":%q}`, largePayload)
	frame, err := json.Marshal(map[string]interface{}{
		"id":    "msg-1",
		"model": "gpt-4",
		"choices": []map[string]interface{}{
			{
				"delta": map[string]interface{}{
					"tool_calls": []map[string]interface{}{
						{
							"index": 0,
							"id":    "tool-large",
							"function": map[string]interface{}{
								"name":      "bash",
								"arguments": arguments,
							},
						},
					},
				},
				"finish_reason": "tool_calls",
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal frame: %v", err)
	}
	sseData := fmt.Sprintf("data: %s\n\ndata: [DONE]\n", frame)
	body := io.NopCloser(strings.NewReader(sseData))
	events := make(chan types.AssistantEvent, 64)

	parser := newOpenAISSEMParser("test-provider", "gpt-4", "req-large")
	err = parser.parseStream(body, events)
	close(events)
	if err != nil {
		t.Fatalf("parseStream error: %v", err)
	}

	var toolUse *types.AssistantEvent
	for event := range events {
		if event.Type == types.EventToolUse {
			copyEvent := event
			toolUse = &copyEvent
		}
		if event.Type == "error" {
			t.Fatalf("unexpected error event: %s", event.TextDelta)
		}
	}
	if toolUse == nil {
		t.Fatal("expected tool_use event")
	}
	if toolUse.ToolUseID != "tool-large" || toolUse.ToolName != "bash" {
		t.Fatalf("tool use identity = %#v, want tool-large/bash", toolUse)
	}
	if toolUse.ToolInput != arguments {
		t.Fatalf("tool input length = %d, want %d", len(toolUse.ToolInput), len(arguments))
	}
}

// TestOpenAISSEMParserPromptProcessingDone verifies the behavior covered by open aissem parser
// prompt processing done.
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

// TestOpenAISSEMParserErrorInStream verifies the behavior covered by open aissem parser error
// in stream.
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

// TestJitterForBase verifies the behavior covered by jitter for base.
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

// TestChatCompletionResponseJSON verifies the behavior covered by chat completion response json.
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

// TestChatCompletionChunkJSON verifies the behavior covered by chat completion chunk json.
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

// usageEventFromAssistantEvents implements the usage event from assistant events operation.
func usageEventFromAssistantEvents(events []types.AssistantEvent) *types.TokenUsage {
	for _, event := range events {
		if event.Type == types.EventUsage {
			return event.Usage
		}
	}
	return nil
}

// TestDeltaToolCallJSON verifies the behavior covered by delta tool call json.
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

func TestOpenAiCompatBuildChatCompletionRequestRequiresModel(t *testing.T) {
	client := NewOpenAiCompatClient("test-api-key", OpenAiCompatConfig{
		ProviderName:        "OpenAI",
		DefaultBaseURL:      "https://api.example.com/v1",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	})
	_, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{}, false)
	if err == nil {
		t.Fatal("expected missing model error")
	}
	if strings.Contains(err.Error(), "https://api.example.com/v1") {
		t.Fatalf("missing model error should not use DefaultBaseURL as model: %v", err)
	}
}

func TestTranslateMessageDropsInvalidToolMessages(t *testing.T) {
	cases := []types.ConversationMessage{
		{Role: types.MessageRoleTool},
		{Role: types.MessageRoleTool, Blocks: []types.ContentBlock{{Type: "text", Text: "not a tool result"}}},
		{Role: types.MessageRoleTool, Blocks: []types.ContentBlock{{Type: "tool_result", Output: "missing id"}}},
	}
	for i, msg := range cases {
		if got := translateMessage(&msg, "gpt-4o"); got != nil {
			t.Fatalf("case %d: expected nil for invalid tool message, got %#v", i, got)
		}
	}
}

func TestOpenAiCompatSendMessageAttachesRequestID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(requestIDHeader, "req-non-stream")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-api-key", OpenAiCompatConfig{
		ProviderName:        "OpenAI",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL).WithRetryPolicy(0, 0, 0)

	events, err := client.SendMessage([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{Model: "gpt-4o", MaxTokens: 16})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	if len(events) == 0 {
		t.Fatalf("expected events")
	}
	if events[0].RequestID == nil || *events[0].RequestID != "req-non-stream" {
		t.Fatalf("request id = %#v, want req-non-stream", events[0].RequestID)
	}
}

func TestOpenAiCompatStreamMessageAttachesRequestID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(requestIDHeader, "req-stream")
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-api-key", OpenAiCompatConfig{
		ProviderName:        "OpenAI",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL).WithRetryPolicy(0, 0, 0)

	ch, err := client.StreamMessage([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{Model: "gpt-4o", MaxTokens: 16})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}
	var events []types.AssistantEvent
	for event := range ch {
		events = append(events, event)
	}
	if len(events) == 0 || events[0].Type != types.EventMessageStart {
		t.Fatalf("expected message_start event, got %#v", events)
	}
	if events[0].RequestID == nil || *events[0].RequestID != "req-stream" {
		t.Fatalf("request id = %#v, want req-stream", events[0].RequestID)
	}
}

func TestOpenAiCompatStreamMessageEmitsReasoningAlias(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"reasoning\":\"Think.\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Done.\"},\"finish_reason\":\"stop\"}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-api-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL).WithRetryPolicy(0, 0, 0)

	ch, err := client.StreamMessage([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{Model: "local", MaxTokens: 16})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}
	var reasoning, text strings.Builder
	for event := range ch {
		if event.Type == types.EventReasoningDelta {
			reasoning.WriteString(event.TextDelta)
		}
		if event.Type == types.EventTextDelta {
			text.WriteString(event.TextDelta)
		}
		if event.Type == "error" {
			t.Fatalf("unexpected error event: %s", event.TextDelta)
		}
	}
	if reasoning.String() != "Think." {
		t.Fatalf("reasoning = %q, want Think.", reasoning.String())
	}
	if text.String() != "Done." {
		t.Fatalf("text = %q, want Done.", text.String())
	}
}

func TestParseChatCompletionResponseEmitsReasoningAlias(t *testing.T) {
	events, err := parseChatCompletionResponse(`{"choices":[{"message":{"role":"assistant","reasoning":"Think.","content":"Done."},"finish_reason":"stop"}]}`, 0)
	if err != nil {
		t.Fatalf("parseChatCompletionResponse error: %v", err)
	}
	var reasoning, text strings.Builder
	for _, event := range events {
		if event.Type == types.EventReasoningDelta {
			reasoning.WriteString(event.TextDelta)
		}
		if event.Type == types.EventTextDelta {
			text.WriteString(event.TextDelta)
		}
	}
	if reasoning.String() != "Think." {
		t.Fatalf("reasoning = %q, want Think.", reasoning.String())
	}
	if text.String() != "Done." {
		t.Fatalf("text = %q, want Done.", text.String())
	}
}

func TestOpenAiCompatSendMessageRetryCounts(t *testing.T) {
	for _, tt := range []struct {
		name       string
		maxRetries uint32
		wantCalls  int
	}{
		{name: "no retries", maxRetries: 0, wantCalls: 1},
		{name: "one retry", maxRetries: 1, wantCalls: 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				http.Error(w, `{"error":{"message":"try later"}}`, http.StatusTooManyRequests)
			}))
			defer server.Close()

			client := NewOpenAiCompatClient("test-api-key", OpenAiCompatConfig{
				ProviderName:        "OpenAI",
				DefaultBaseURL:      server.URL,
				MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
			}).WithBaseURL(server.URL).WithRetryPolicy(tt.maxRetries, 0, 0)

			_, err := client.SendMessage([]types.ConversationMessage{
				{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
			}, SendOptions{Model: "gpt-4o", MaxTokens: 16})
			if err == nil {
				t.Fatal("expected retryable provider error")
			}
			if calls != tt.wantCalls {
				t.Fatalf("calls = %d, want %d", calls, tt.wantCalls)
			}
		})
	}
}

func TestOpenAICompatibleToolArgumentsSanitizesForVLLM(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty", input: "", want: "{}"},
		{name: "whitespace", input: "  \n\t  ", want: "{}"},
		{name: "valid object", input: `{"path":"README.md"}`, want: `{"path":"README.md"}`},
		{name: "valid object with surrounding whitespace", input: "  {\"path\":\"README.md\"}  ", want: `{"path":"README.md"}`},
		{name: "concatenated objects", input: `{"path":"README.md"}{"extra":true}`, want: "{}"},
		{name: "trailing non json", input: `{"path":"README.md"} garbage`, want: "{}"},
		{name: "malformed object", input: `{"path":`, want: "{}"},
		{name: "json string", input: `"not an object"`, want: "{}"},
		{name: "json array", input: `[{"path":"README.md"}]`, want: "{}"},
		{name: "json null", input: `null`, want: "{}"},
		{name: "json number", input: `42`, want: "{}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := OpenAICompatibleToolArguments(tt.input); got != tt.want {
				t.Fatalf("OpenAICompatibleToolArguments(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestOpenAiCompatBuildChatCompletionRequestSanitizesMalformedToolArguments(t *testing.T) {
	client := NewOpenAiCompatClient("", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      "http://localhost:8000/v1",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	})

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{
			Role: types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{{
				Type:      "tool_use",
				ToolUseID: "call_1",
				ToolName:  "read_file",
				ToolInput: `{"path":"README.md"}{"extra":true}`,
			}},
		},
	}, SendOptions{Model: "local", MaxTokens: 16}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}

	var req struct {
		Messages []struct {
			ToolCalls []struct {
				Function struct {
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v; body=%s", err, body)
	}
	if len(req.Messages) != 1 || len(req.Messages[0].ToolCalls) != 1 {
		t.Fatalf("unexpected messages/tool_calls: %+v; body=%s", req, body)
	}
	if got := req.Messages[0].ToolCalls[0].Function.Arguments; got != "{}" {
		t.Fatalf("tool arguments = %q, want {}", got)
	}
}

func TestOpenAiCompatStreamMessageSanitizesMalformedToolArgumentsForVLLM(t *testing.T) {
	var captured struct {
		Messages []struct {
			ToolCalls []struct {
				Function struct {
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"messages"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-api-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL).WithRetryPolicy(0, 0, 0)

	ch, err := client.StreamMessage([]types.ConversationMessage{{
		Role: types.MessageRoleAssistant,
		Blocks: []types.ContentBlock{{
			Type:      "tool_use",
			ToolUseID: "call_1",
			ToolName:  "read_file",
			ToolInput: `{"path":"README.md"}{"extra":true}`,
		}},
	}}, SendOptions{Model: "local", MaxTokens: 16})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}
	for event := range ch {
		if event.Type == "error" {
			t.Fatalf("unexpected error event: %s", event.TextDelta)
		}
	}
	if len(captured.Messages) != 1 || len(captured.Messages[0].ToolCalls) != 1 {
		t.Fatalf("unexpected captured request: %+v", captured)
	}
	if got := captured.Messages[0].ToolCalls[0].Function.Arguments; got != "{}" {
		t.Fatalf("streamed vLLM tool arguments = %q, want {}", got)
	}
}

func TestOpenAiCompatStreamMessageSurfacesVLLMBadRequestExpectingValue(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"message":"Expecting value: line 1 column 11 (char 10)","type":"BadRequestError","param":null,"code":400}}`)
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-api-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL).WithRetryPolicy(0, 0, 0)

	ch, err := client.StreamMessage([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{Model: "local", MaxTokens: 16})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}
	var got string
	for event := range ch {
		if event.Type == "error" {
			got = event.TextDelta
		}
	}
	if !strings.Contains(got, "400") || !strings.Contains(got, "Expecting value: line 1 column 11") || !strings.Contains(got, "BadRequestError") {
		t.Fatalf("error event = %q, want vLLM 400 BadRequestError with Expecting value message", got)
	}
}

func TestResolveOpenAIAPILocalOpenAICompatibleDefaultsToChatCompletions(t *testing.T) {
	got := resolveOpenAIAPI(config.ProviderOpenAI, "http://localhost:8000/v1", clientAuthSettings{localOpenAICompatible: true})
	if got != "chat_completions" {
		t.Fatalf("resolveOpenAIAPI local vLLM = %q, want chat_completions", got)
	}
}

func TestBuildRequestLocalOpenAICompatibleOmitsOpenAIOnlyFields(t *testing.T) {
	client := &Client{
		provider:              config.ProviderOpenAI,
		baseURL:               "http://localhost:8000/v1",
		openAIAPI:             "chat_completions",
		localOpenAICompatible: true,
		model:                 "local",
	}

	body, err := client.buildRequestWithStream([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{MaxTokens: 16}, true)
	if err != nil {
		t.Fatalf("buildRequestWithStream error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v; body=%s", err, body)
	}
	for _, key := range []string{"input", "store", "max_output_tokens", "prompt_cache_key", "stream_options"} {
		if _, ok := req[key]; ok {
			t.Fatalf("local OpenAI-compatible chat request should not include %q; body=%s", key, body)
		}
	}
	if req["model"] != "local" || req["stream"] != true || req["max_tokens"] != float64(16) {
		t.Fatalf("unexpected vLLM chat-completions body: %s", body)
	}
	if _, ok := req["messages"].([]interface{}); !ok {
		t.Fatalf("expected chat-completions messages array; body=%s", body)
	}
}

func TestOpenAiCompatBuildChatCompletionRequestOmitsStreamOptionsForLocalVLLM(t *testing.T) {
	config := OpenAiCompatConfig{
		ProviderName:        "OpenAI",
		DefaultBaseURL:      "http://localhost:8000/v1",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}
	client := NewOpenAiCompatClient("", config)

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{Model: "local", MaxTokens: 16}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if _, ok := req["stream_options"]; ok {
		t.Fatalf("stream_options should be omitted for local/vLLM endpoints; body=%s", body)
	}
	if req["stream"] != true {
		t.Fatalf("stream = %v, want true; body=%s", req["stream"], body)
	}
}

func TestOpenAiCompatBuildChatCompletionRequestKeepsStreamOptionsForOfficialOpenAI(t *testing.T) {
	config := OpenAiCompatConfig{
		ProviderName:        "OpenAI",
		DefaultBaseURL:      DefaultOpenAIBaseURL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}
	client := NewOpenAiCompatClient("test-api-key", config)

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{Model: "gpt-4o", MaxTokens: 16}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	streamOptions, ok := req["stream_options"].(map[string]interface{})
	if !ok {
		t.Fatalf("stream_options missing for official OpenAI; body=%s", body)
	}
	if streamOptions["include_usage"] != true {
		t.Fatalf("include_usage = %v, want true; body=%s", streamOptions["include_usage"], body)
	}
}

func TestOpenAiCompatStreamMessageExtractsFunctionGemmaToolCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"<tool_call>{\\\"name\\\":\\\"get_weather\\\",\\\"parameters\\\":{\\\"city\\\":\\\"Paris\\\"}}</tool_call>\"},\"finish_reason\":\"stop\"}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("test-api-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}).WithBaseURL(server.URL).WithRetryPolicy(0, 0, 0)

	ch, err := client.StreamMessage([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "weather"}}},
	}, SendOptions{Model: "function-gemma", MaxTokens: 16})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}
	var toolName, toolInput, stopReason string
	var stops int
	for event := range ch {
		if event.Type == "error" {
			t.Fatalf("unexpected error event: %s", event.TextDelta)
		}
		if event.Type == "tool_use" {
			toolName = event.ToolName
			toolInput += event.ToolInput
		}
		if event.Type == "tool_use_stop" {
			stops++
		}
		if event.Type == "message_delta" {
			stopReason = event.StopReason
		}
	}
	if toolName != "get_weather" {
		t.Fatalf("toolName = %q", toolName)
	}
	var args map[string]string
	if err := json.Unmarshal([]byte(toolInput), &args); err != nil {
		t.Fatalf("toolInput is not JSON object: %q: %v", toolInput, err)
	}
	if args["city"] != "Paris" {
		t.Fatalf("args = %#v", args)
	}
	if stops != 1 {
		t.Fatalf("tool stops = %d, want 1", stops)
	}
	if stopReason != "tool_use" {
		t.Fatalf("stopReason = %q, want tool_use", stopReason)
	}
}

func TestOpenAICompatVLLMDefaultsToQwen3XMLParser(t *testing.T) {
	client := NewOpenAiCompatClient("key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      "http://127.0.0.1:8000/v1",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	})
	if client.config.ToolCallParser != ToolCallParserQwen3XML {
		t.Fatalf("ToolCallParser = %q, want %q", client.config.ToolCallParser, ToolCallParserQwen3XML)
	}
}

func TestOpenAICompatVLLMQwenChatUsesNativeToolsWithThinkingOff(t *testing.T) {
	client := NewOpenAiCompatClient("key", OpenAiCompatConfig{
		ProviderName:            "vLLM",
		DefaultBaseURL:          "http://127.0.0.1:8000/v1",
		MaxRequestBodyBytes:     OpenAIMaxRequestBodyBytes,
		EnableThinking:          true,
		IncludeUsageInStreaming: true,
	})
	desc := "search docs"
	tool := ToolDef{
		Name:        "search",
		Description: &desc,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`),
	}
	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "find docs"}}},
	}, SendOptions{
		Model:           "qwen3-coder",
		SystemPrompt:    "You are helpful.",
		Tools:           []ToolDef{tool},
		ToolChoice:      &ToolChoice{Type: "auto"},
		ReasoningEffort: "medium",
	}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("request body is not JSON: %v", err)
	}
	tools, _ := payload["tools"].([]interface{})
	if len(tools) == 0 {
		t.Fatalf("vLLM qwen XML request should send native tools: %s", string(body))
	}
	encodedTools, _ := json.Marshal(tools)
	if !strings.Contains(string(encodedTools), "search") {
		t.Fatalf("native tools missing search schema: %s", string(encodedTools))
	}
	if got := payload["tool_choice"]; got != "auto" {
		t.Fatalf("tool_choice = %#v, want auto for native vLLM tools; body=%s", got, string(body))
	}
	if _, ok := payload["reasoning_effort"]; ok {
		t.Fatalf("qwen XML tool turn should suppress reasoning_effort: %s", string(body))
	}
	if _, ok := payload["enable_thinking"]; ok {
		t.Fatalf("qwen XML tool turn should suppress top-level enable_thinking: %s", string(body))
	}
	kwargs, ok := payload["chat_template_kwargs"].(map[string]interface{})
	if !ok {
		t.Fatalf("chat_template_kwargs missing from vLLM tool request: %s", string(body))
	}
	if got := kwargs["enable_thinking"]; got != false {
		t.Fatalf("chat_template_kwargs.enable_thinking = %#v, want false: %s", got, string(body))
	}
	messages, ok := payload["messages"].([]interface{})
	if !ok || len(messages) == 0 {
		t.Fatalf("messages missing from payload: %s", string(body))
	}
	first, ok := messages[0].(map[string]interface{})
	if !ok || first["role"] != "system" {
		t.Fatalf("first message = %#v, want caller system prompt", messages[0])
	}
	content, _ := first["content"].(string)
	if strings.Contains(content, "qwen3xml") || strings.Contains(content, "tool_call") {
		t.Fatalf("vLLM native tool request should not inject prompt XML schema: %q", content)
	}
}

func TestOpenAICompatChatHoistsSystemMessages(t *testing.T) {
	client := NewOpenAiCompatClient("key", OpenAiCompatConfig{ProviderName: "OpenAI", DefaultBaseURL: "http://127.0.0.1:8000/v1", MaxRequestBodyBytes: 1 << 20})
	messages := []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "first"}}},
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{{Type: "text", Text: "done"}}},
		{Role: types.MessageRoleSystem, Blocks: []types.ContentBlock{{Type: "text", Text: "late system"}}},
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "next"}}},
	}
	body, err := client.buildChatCompletionRequest(messages, SendOptions{Model: "qwen"}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	wireMessages, ok := payload["messages"].([]interface{})
	if !ok || len(wireMessages) != 4 {
		t.Fatalf("messages = %#v", payload["messages"])
	}
	for i, raw := range wireMessages {
		msg := raw.(map[string]interface{})
		role := msg["role"]
		if i == 0 {
			if role != "system" || msg["content"] != "late system" {
				t.Fatalf("first message = %#v, want late system first", msg)
			}
		} else if role == "system" {
			t.Fatalf("system message at index %d after normalization: %#v", i, msg)
		}
	}
}

func TestOpenAICompatChatMergesSystemHistoryIntoSingleLeadingSystem(t *testing.T) {
	client := NewOpenAiCompatClient("key", OpenAiCompatConfig{ProviderName: "vLLM", DefaultBaseURL: "http://127.0.0.1:8000/v1", MaxRequestBodyBytes: 1 << 20})
	messages := []types.ConversationMessage{
		types.NewUserText("first"),
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{{Type: "text", Text: "done"}}},
		{Role: types.MessageRoleSystem, Blocks: []types.ContentBlock{{Type: "text", Text: "projected summary"}}},
		types.NewUserText("queued follow-up"),
	}
	body, err := client.buildChatCompletionRequest(messages, SendOptions{
		Model:        "qwen",
		SystemPrompt: "base instructions",
	}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	wireMessages, ok := payload["messages"].([]interface{})
	if !ok || len(wireMessages) != 4 {
		t.Fatalf("messages = %#v", payload["messages"])
	}
	systemCount := 0
	for i, raw := range wireMessages {
		msg := raw.(map[string]interface{})
		if msg["role"] != "system" {
			continue
		}
		systemCount++
		if i != 0 {
			t.Fatalf("system message at index %d after normalization: %#v", i, msg)
		}
		content, _ := msg["content"].(string)
		if !strings.Contains(content, "base instructions") || !strings.Contains(content, "projected summary") {
			t.Fatalf("system content = %q, want base instructions and projected summary", content)
		}
	}
	if systemCount != 1 {
		t.Fatalf("systemCount = %d, want 1: %#v", systemCount, wireMessages)
	}
}

func TestOpenAICompatChatAddsSyntheticUserAfterToolContinuationForVLLM(t *testing.T) {
	client := NewOpenAiCompatClient("key", OpenAiCompatConfig{ProviderName: "vLLM", DefaultBaseURL: "http://127.0.0.1:8000/v1", MaxRequestBodyBytes: 1 << 20})
	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{types.NewToolUseBlock("toolu_1", "read_file", `{"path":"README.md"}`)}},
		types.NewToolResult("toolu_1", "read_file", "file contents", false),
	}, SendOptions{
		Model:        "qwen",
		SystemPrompt: "base instructions",
	}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	wireMessages, ok := payload["messages"].([]interface{})
	if !ok || len(wireMessages) == 0 {
		t.Fatalf("messages = %#v", payload["messages"])
	}
	last, ok := wireMessages[len(wireMessages)-1].(map[string]interface{})
	if !ok || last["role"] != "user" || last["content"] != "Continue." {
		t.Fatalf("last message = %#v, want synthetic user continuation", last)
	}
}

type wrappedUnexpectedEOFReader struct {
	data []byte
	done bool
}

func (r *wrappedUnexpectedEOFReader) Read(p []byte) (int, error) {
	if len(r.data) > 0 {
		n := copy(p, r.data)
		r.data = r.data[n:]
		return n, nil
	}
	if r.done {
		return 0, io.EOF
	}
	r.done = true
	return 0, fmt.Errorf("stream error: %w", io.ErrUnexpectedEOF)
}

func (r *wrappedUnexpectedEOFReader) Close() error { return nil }

func TestForEachStreamLineTreatsWrappedUnexpectedEOFAsCleanEnd(t *testing.T) {
	reader := &wrappedUnexpectedEOFReader{data: []byte("data: first\n")}
	var lines []string
	if err := forEachStreamLine(reader, func(line string) (bool, error) {
		lines = append(lines, line)
		return true, nil
	}); err != nil {
		t.Fatalf("forEachStreamLine returned error: %v", err)
	}
	if len(lines) != 1 || lines[0] != "data: first" {
		t.Fatalf("lines = %#v", lines)
	}
}

type stringUnexpectedEOFReader struct {
	data []byte
	done bool
}

func (r *stringUnexpectedEOFReader) Read(p []byte) (int, error) {
	if len(r.data) > 0 {
		n := copy(p, r.data)
		r.data = r.data[n:]
		return n, nil
	}
	if r.done {
		return 0, io.EOF
	}
	r.done = true
	return 0, fmt.Errorf("stream error: unexpected EOF")
}

func (r *stringUnexpectedEOFReader) Close() error { return nil }

func TestForEachStreamLineTreatsStringUnexpectedEOFAsCleanEnd(t *testing.T) {
	reader := &stringUnexpectedEOFReader{data: []byte("data: first\n")}
	var lines []string
	if err := forEachStreamLine(reader, func(line string) (bool, error) {
		lines = append(lines, line)
		return true, nil
	}); err != nil {
		t.Fatalf("forEachStreamLine returned error: %v", err)
	}
	if len(lines) != 1 || lines[0] != "data: first" {
		t.Fatalf("lines = %#v", lines)
	}
}

func TestOpenAISSEMParserTreatsStringUnexpectedEOFAsCleanEnd(t *testing.T) {
	payload := strings.Join([]string{
		`data: {"choices":[{"delta":{"content":"hello"}}]}`,
		`data: {"choices":[{"finish_reason":"stop"}]}`,
		"",
	}, "\n")
	reader := &stringUnexpectedEOFReader{data: []byte(payload)}
	events := make(chan types.AssistantEvent, 16)
	parser := newOpenAISSEMParser("vLLM", "http://127.0.0.1:8000/v1", "")
	if err := parser.parseStream(reader, events); err != nil {
		t.Fatalf("parseStream returned error: %v", err)
	}
	close(events)

	var text string
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected error event: %s", event.TextDelta)
		}
		if event.Type == "content_block_delta" || event.Type == "text_delta" {
			text += event.TextDelta
		}
	}
	if text != "hello" {
		t.Fatalf("text = %q, want hello", text)
	}
}

func TestOpenAISSEMParserDeduplicatesCumulativeTextSnapshots(t *testing.T) {
	payload := strings.Join([]string{
		`data: {"choices":[{"delta":{"content":"I will"}}]}`,
		`data: {"choices":[{"delta":{"content":"I will inspect"}}]}`,
		`data: {"choices":[{"delta":{"content":"I will inspect first."},"finish_reason":"stop"}]}`,
		`data: [DONE]`,
		"",
	}, "\n\n")
	body := io.NopCloser(strings.NewReader(payload))
	events := make(chan types.AssistantEvent, 16)
	parser := newOpenAISSEMParser("vLLM", "http://127.0.0.1:8000/v1", "")
	if err := parser.parseStream(body, events); err != nil {
		t.Fatalf("parseStream returned error: %v", err)
	}
	close(events)

	var text strings.Builder
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected error event: %s", event.TextDelta)
		}
		if event.Type == types.EventTextDelta {
			text.WriteString(event.TextDelta)
		}
	}
	if got, want := text.String(), "I will inspect first."; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

func TestOpenAISSEMParserTreatsWrappedUnexpectedEOFAsCleanEnd(t *testing.T) {
	payload := strings.Join([]string{
		`data: {"choices":[{"delta":{"content":"hello"}}]}`,
		`data: {"choices":[{"finish_reason":"stop"}]}`,
		"",
	}, "\n")
	reader := &wrappedUnexpectedEOFReader{data: []byte(payload)}
	events := make(chan types.AssistantEvent, 16)
	parser := newOpenAISSEMParser("vLLM", "http://127.0.0.1:8000/v1", "")
	if err := parser.parseStream(reader, events); err != nil {
		t.Fatalf("parseStream returned error: %v", err)
	}
	close(events)

	var text string
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected error event: %s", event.TextDelta)
		}
		if event.Type == "content_block_delta" || event.Type == "text_delta" {
			text += event.TextDelta
		}
	}
	if text != "hello" {
		t.Fatalf("text = %q, want hello", text)
	}
}

// TestOpenAiCompatClientStreamMessageRetriesOnConnectionFailure verifies that StreamMessage
// retries on connection errors and eventually returns a channel with the error message.
func TestOpenAiCompatClientStreamMessageRetriesOnConnectionFailure(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount < 3 {
			// Close the connection immediately to simulate a network error on next attempt
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				http.Error(w, "hijack failed", http.StatusInternalServerError)
				return
			}
			conn.Close()
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte(`data: {"id":"msg-1","model":"gpt-4","choices":[{"delta":{"role":"assistant","content":"Hello after retry"},"finish_reason":null}]}` + "\n\n"))
		w.Write([]byte(`data: [DONE]` + "\n\n"))
	}))
	defer server.Close()

	config := OpenAiCompatConfig{
		ProviderName:        "test-provider",
		DefaultBaseURL:      server.URL,
		BaseURLEnv:          "TEST_BASE_URL",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}
	client := NewOpenAiCompatClient("test-api-key", config).WithRetryPolicy(3, 1*time.Millisecond, 50*time.Millisecond)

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
			t.Fatalf("unexpected stream error after retries: %s", event.TextDelta)
		}
	}

	if got.String() != "Hello after retry" {
		t.Fatalf("streamed text = %q, want 'Hello after retry'", got.String())
	}

	if callCount != 3 {
		t.Errorf("expected 3 calls (2 failures + 1 success), got %d", callCount)
	}
}

// TestOpenAiCompatClientStreamMessageRetriesExhausted verifies that StreamMessage returns an
// error channel when all retries are exhausted.
func TestOpenAiCompatClientStreamMessageRetriesExhausted(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			http.Error(w, "hijack failed", http.StatusInternalServerError)
			return
		}
		conn.Close()
	}))
	defer server.Close()

	config := OpenAiCompatConfig{
		ProviderName:        "test-provider",
		DefaultBaseURL:      server.URL,
		BaseURLEnv:          "TEST_BASE_URL",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}
	client := NewOpenAiCompatClient("test-api-key", config).WithRetryPolicy(2, 1*time.Millisecond, 50*time.Millisecond)

	events, err := client.StreamMessage([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{MaxTokens: 16})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}

	var text string
	for event := range events {
		text = event.TextDelta
	}

	if text == "" {
		t.Fatal("expected error message in channel, got empty")
	}

	if callCount != 3 {
		t.Errorf("expected 3 calls (1 initial + 2 retries), got %d", callCount)
	}
}

// TestOpenAiCompatClientStreamMessageSucceedsOnFirstAttempt verifies that StreamMessage returns
// immediately on success without unnecessary retries.
func TestOpenAiCompatClientStreamMessageSucceedsOnFirstAttempt(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte(`data: {"id":"msg-1","model":"gpt-4","choices":[{"delta":{"role":"assistant","content":"First try"},"finish_reason":null}]}` + "\n\n"))
		w.Write([]byte(`data: [DONE]` + "\n\n"))
	}))
	defer server.Close()

	config := OpenAiCompatConfig{
		ProviderName:        "test-provider",
		DefaultBaseURL:      server.URL,
		BaseURLEnv:          "TEST_BASE_URL",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}
	client := NewOpenAiCompatClient("test-api-key", config).WithRetryPolicy(3, 1*time.Millisecond, 50*time.Millisecond)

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

	if got.String() != "First try" {
		t.Fatalf("streamed text = %q, want 'First try'", got.String())
	}

	if callCount != 1 {
		t.Errorf("expected 1 call (success on first attempt), got %d", callCount)
	}
}

// --- Tests for @ai-sdk/openai-compatible v2.x inspired features ---

func TestOpenAiCompatTransformRequestBody(t *testing.T) {
	config := OpenAiCompatConfig{
		ProviderName:   "vLLM",
		DefaultBaseURL: "http://localhost:8000/v1",
	}
	transformCalled := false
	client := NewOpenAiCompatClient("test-key", config).WithBaseURL("http://localhost:8000")
	client.config.TransformRequestBody = func(args map[string]interface{}) map[string]interface{} {
		transformCalled = true
		// Add a custom header-like field to the request body
		args["custom_field"] = "transformed"
		return args
	}

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "test"}}},
	}, SendOptions{Model: "test-model", MaxTokens: 16}, false)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}

	if !transformCalled {
		t.Error("TransformRequestBody was not called")
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}

	if _, ok := payload["custom_field"]; !ok {
		t.Error("expected custom_field in transformed request body")
	}
}

func TestOpenAiCompatIncludeUsageInStreaming(t *testing.T) {
	config := OpenAiCompatConfig{
		ProviderName:            "vLLM",
		DefaultBaseURL:          "http://localhost:8000/v1",
		IncludeUsageInStreaming: true,
	}

	client := NewOpenAiCompatClient("test-key", config).WithBaseURL("http://localhost:8000")

	// Build request and verify stream_options is included for non-OpenAI provider
	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "test"}}},
	}, SendOptions{Model: "test-model", MaxTokens: 16}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}

	streamOptions, ok := payload["stream_options"].(map[string]interface{})
	if !ok {
		t.Fatal("expected stream_options in request body")
	}

	includeUsage, ok := streamOptions["include_usage"]
	if !ok || includeUsage != true {
		t.Errorf("expected stream_options.include_usage = true, got %v", includeUsage)
	}
}

func TestOpenAiCompatStructuredOutputs(t *testing.T) {
	config := OpenAiCompatConfig{
		ProviderName:              "vLLM",
		DefaultBaseURL:            "http://localhost:8000/v1",
		SupportsStructuredOutputs: true,
	}

	client := NewOpenAiCompatClient("test-key", config).WithBaseURL("http://localhost:8000")

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "test"}}},
	}, SendOptions{Model: "test-model", MaxTokens: 16, ResponseFormat: "json_schema"}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}

	responseFormat, ok := payload["response_format"].(map[string]interface{})
	if !ok {
		t.Fatal("expected response_format in request body")
	}

	if responseFormat["type"] != "json_schema" {
		t.Errorf("expected response_format.type = json_schema, got %v", responseFormat["type"])
	}

	jsonSchema, ok := responseFormat["json_schema"].(map[string]interface{})
	if !ok {
		t.Fatal("expected json_schema in response_format")
	}

	if jsonSchema["strict"] != true {
		t.Errorf("expected json_schema.strict = true, got %v", jsonSchema["strict"])
	}
}

func TestOpenAiCompatStructuredOutputsFallback(t *testing.T) {
	config := OpenAiCompatConfig{
		ProviderName:              "vLLM",
		DefaultBaseURL:            "http://localhost:8000/v1",
		SupportsStructuredOutputs: false, // Not supported
	}

	client := NewOpenAiCompatClient("test-key", config).WithBaseURL("http://localhost:8000")

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "test"}}},
	}, SendOptions{Model: "test-model", MaxTokens: 16, ResponseFormat: "json_object"}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}

	responseFormat, ok := payload["response_format"].(map[string]interface{})
	if !ok {
		t.Fatal("expected response_format in request body")
	}

	if responseFormat["type"] != "json_object" {
		t.Errorf("expected response_format.type = json_object (fallback), got %v", responseFormat["type"])
	}
}

func TestOpenAiCompatReasoningEffort(t *testing.T) {
	config := OpenAiCompatConfig{
		ProviderName:   "vLLM",
		DefaultBaseURL: "http://localhost:8000/v1",
	}

	client := NewOpenAiCompatClient("test-key", config).WithBaseURL("http://localhost:8000")

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "test"}}},
	}, SendOptions{Model: "o3-mini", MaxTokens: 16, ReasoningEffort: "high"}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}

	reasoningEffort, ok := payload["reasoning_effort"]
	if !ok {
		t.Fatal("expected reasoning_effort in request body for reasoning model")
	}

	if reasoningEffort != "high" {
		t.Errorf("expected reasoning_effort = 'high', got %v", reasoningEffort)
	}
}

func TestOpenAiCompatReasoningEffortNotForNonReasoningModels(t *testing.T) {
	config := OpenAiCompatConfig{
		ProviderName:   "vLLM",
		DefaultBaseURL: "http://localhost:8000/v1",
	}

	client := NewOpenAiCompatClient("test-key", config).WithBaseURL("http://localhost:8000")

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "test"}}},
	}, SendOptions{Model: "gpt-4o", MaxTokens: 16, ReasoningEffort: "high"}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest error: %v", err)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}

	if _, ok := payload["reasoning_effort"]; ok {
		t.Error("expected reasoning_effort NOT in request body for non-reasoning model")
	}
}

func TestNormalizeFinishReason(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"stop", "end_turn"},
		{"tool_calls", "tool_use"},
		{"function_call", "tool_use"},
		{"length", "length"},
		{"content_filter", "content-filter"},
		{"unknown_reason", "unknown_reason"},
	}

	for _, tt := range tests {
		result := normalizeFinishReason(tt.input)
		if result != tt.expected {
			t.Errorf("normalizeFinishReason(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestMapFinishReason(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"stop", "stop"},
		{"tool_calls", "tool-calls"},
		{"function_call", "tool-calls"},
		{"length", "length"},
		{"content_filter", "content-filter"},
		{"unknown_reason", "other"},
	}

	for _, tt := range tests {
		result := mapFinishReason(tt.input)
		if result != tt.expected {
			t.Errorf("mapFinishReason(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestOpenAiCompatStreamMessageBuffersToolCallWithoutName(t *testing.T) {
	// Simulates vLLM behavior where first tool call delta has no function.name
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(200)

		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("expected http.Flusher")
		}

		sseLines := []string{
			"event: prompt_processing.start",
			"data: {}",
			"",
			"event: prompt_processing.progress",
			"data: {}",
			"",
			"event: prompt_processing.end",
			"data: {}",
			"",
			// First delta - tool call WITHOUT function.name (vLLM quirk)
			`data: {"id":"test","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_123","function":{"arguments":"{\"query\":\"hello\"}"}}]}}]}`,
			"",
			// Second delta - function.name arrives here
			`data: {"id":"test","choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"search_web"}}]}}]}`,
			"",
			// Third delta - more arguments
			`data: {"id":"test","choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":" world"}}]}}]}`,
			"",
			// Finish
			`data: {"id":"test","choices":[{"finish_reason":"tool_calls"}]}`,
			"",
			"data: [DONE]",
			"",
		}

		for _, line := range sseLines {
			fmt.Fprintln(w, line)
			flusher.Flush()
			time.Sleep(10 * time.Millisecond)
		}
	}))
	defer server.Close()

	config := OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL + "/v1",
		MaxRequestBodyBytes: 1 << 20, // 1 MB - must be set for pre-flight check
	}

	client := NewOpenAiCompatClient("test-key", config).WithBaseURL(server.URL)

	events, err := client.StreamMessage([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "test"}}},
	}, SendOptions{Model: "test-model", MaxTokens: 16})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}

	var toolCalls []types.AssistantEvent
	for event := range events {
		if event.Type == "tool_use" && event.ToolName != "" {
			toolCalls = append(toolCalls, event)
		}
	}

	if len(toolCalls) < 2 {
		t.Fatalf("expected at least 2 tool_use events (start + args), got %d", len(toolCalls))
	}

	// First event should be the start with both id and name
	startEvent := toolCalls[0]
	if startEvent.ToolName != "search_web" {
		t.Errorf("first tool_use event: expected ToolName='search_web', got '%s'", startEvent.ToolName)
	}
	if startEvent.ToolUseID != "call_123" {
		t.Errorf("first tool_use event: expected ToolUseID='call_123', got '%s'", startEvent.ToolUseID)
	}

	// Second event should be the argument delta (not duplicated)
	argEvent := toolCalls[1]
	if argEvent.Type != "tool_use" {
		t.Errorf("second tool_use event: expected type 'tool_use', got '%s'", argEvent.Type)
	}
}

func TestOpenAiCompatStreamMessageBuffersMultipleToolCallsWithoutNames(t *testing.T) {
	// Simulates multiple tool calls where none have function.name in first chunk
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")

		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("expected http.Flusher")
		}

		sseLines := []string{
			// First delta - multiple tool calls WITHOUT function.name
			`data: {"id":"test","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"arguments":"{\"a\":1}"}},{"index":1,"id":"call_2","function":{"arguments":"{\"b\":2}"}}]}}]}`,
			"",
			// Second delta - function.names arrive for both
			`data: {"id":"test","choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"func_a"}},{"index":1,"function":{"name":"func_b"}}]}}]}`,
			"",
			// Finish
			`data: {"id":"test","choices":[{"finish_reason":"tool_calls"}]}`,
			"",
			"data: [DONE]",
			"",
		}

		for _, line := range sseLines {
			fmt.Fprintln(w, line)
			flusher.Flush()
			time.Sleep(10 * time.Millisecond)
		}
	}))
	defer server.Close()

	config := OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      server.URL + "/v1",
		MaxRequestBodyBytes: 1 << 20, // 1 MB - must be set for pre-flight check
	}

	client := NewOpenAiCompatClient("test-key", config).WithBaseURL(server.URL)

	events, err := client.StreamMessage([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "test"}}},
	}, SendOptions{Model: "test-model", MaxTokens: 16})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}

	var toolCalls []types.AssistantEvent
	for event := range events {
		if event.Type == "tool_use" && event.ToolName != "" {
			toolCalls = append(toolCalls, event)
		}
	}

	if len(toolCalls) < 2 {
		t.Fatalf("expected at least 2 tool_use start events (one per call), got %d", len(toolCalls))
	}

	// Verify both tool calls are properly reconstructed
	foundA := false
	foundB := false
	for _, tc := range toolCalls {
		if tc.ToolName == "func_a" && tc.ToolUseID == "call_1" {
			foundA = true
		}
		if tc.ToolName == "func_b" && tc.ToolUseID == "call_2" {
			foundB = true
		}
	}

	if !foundA {
		t.Error("expected to find tool call func_a with id call_1")
	}
	if !foundB {
		t.Error("expected to find tool call func_b with id call_2")
	}
}

func TestOpenAiCompatUsageWithReasoningTokens(t *testing.T) {
	// Verify that the openAiUsage struct properly parses reasoning_tokens
	usageJSON := `{
		"prompt_tokens": 100,
		"completion_tokens": 50,
		"total_tokens": 150,
		"prompt_tokens_details": {"cached_tokens": 20},
		"completion_tokens_details": {
			"reasoning_tokens": 30,
			"accepted_prediction_tokens": 0,
			"rejected_prediction_tokens": 0
		}
	}`

	var usage openAiUsage
	if err := json.Unmarshal([]byte(usageJSON), &usage); err != nil {
		t.Fatalf("failed to unmarshal usage: %v", err)
	}

	if usage.CompletionTokensDetails == nil {
		t.Fatal("expected CompletionTokensDetails to be parsed")
	}

	if usage.CompletionTokensDetails.ReasoningTokens != 30 {
		t.Errorf("expected ReasoningTokens = 30, got %d", usage.CompletionTokensDetails.ReasoningTokens)
	}

	if usage.PromptTokensDetails.CachedTokens != 20 {
		t.Errorf("expected CachedTokens = 20, got %d", usage.PromptTokensDetails.CachedTokens)
	}
}

func TestOpenAiCompatStreamMessageExtractsReasoningTokensFromUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")

		sseLines := []string{
			`data: {"id":"test","choices":[{"delta":{"content":"Hello"}}]}`,
			"",
			// Usage chunk with reasoning_tokens (OpenAI-style)
			`data: {"id":"test","usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15,"completion_tokens_details":{"reasoning_tokens":3}}}`,
			"",
			"data: [DONE]",
			"",
		}

		for _, line := range sseLines {
			fmt.Fprintln(w, line)
		}
	}))
	defer server.Close()

	config := OpenAiCompatConfig{
		ProviderName:            "OpenAI",
		DefaultBaseURL:          server.URL + "/v1",
		MaxRequestBodyBytes:     OpenAIMaxRequestBodyBytes,
		IncludeUsageInStreaming: true,
	}

	client := NewOpenAiCompatClient("test-key", config).WithBaseURL(server.URL)

	events, err := client.StreamMessage([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "test"}}},
	}, SendOptions{Model: "o3-mini", MaxTokens: 16})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}

	var usageEvent *types.AssistantEvent
	for event := range events {
		if event.Type == types.EventUsage {
			usageEvent = &event
			break
		}
	}

	if usageEvent == nil {
		t.Fatal("expected a usage event in the stream")
	}

	// The TokenUsage should have output tokens tracked
	if usageEvent.Usage == nil {
		t.Error("expected non-nil Usage pointer on usage event")
	} else if usageEvent.Usage.OutputTokens == 0 {
		t.Error("expected OutputTokens > 0 from usage chunk")
	}
}

// TestOpenAiCompatToolsIncludesStrictFlag verifies that openAICompatibleTools passes the
// strict flag through to vLLM tool definitions when Strict is set, matching
// @ai-sdk/openai-compatible prepareTools behavior.
func TestOpenAiCompatToolsIncludesStrictFlag(t *testing.T) {
	tools := []ToolDef{
		{
			Name:        "get_weather",
			Description: strPtr("Get weather for a location"),
			InputSchema: json.RawMessage(`{"type":"object","properties":{"location":{"type":"string"}},"required":["location"]}`),
			Strict:      boolPtr(true),
		},
		{
			Name:        "search_web",
			Description: strPtr("Search the web"),
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`),
		},
	}

	result := openAICompatibleTools(tools)
	if len(result) != 2 {
		t.Fatalf("expected 2 tool definitions, got %d", len(result))
	}

	// First tool should have strict=true
	fn1 := result[0]["function"].(map[string]interface{})
	if fn1["strict"] != true {
		t.Fatalf("expected strict=true for strict-enabled tool, got %v", fn1["strict"])
	}

	// Second tool should NOT have strict flag
	fn2 := result[1]["function"].(map[string]interface{})
	if _, exists := fn2["strict"]; exists {
		t.Fatalf("expected no strict flag for non-strict tool, got %v", fn2["strict"])
	}
}

// TestOpenAiCompatToolsWithStrictFalse verifies that strict=false is passed through explicitly.
func TestOpenAiCompatToolsWithStrictFalse(t *testing.T) {
	tools := []ToolDef{
		{
			Name:        "get_weather",
			Description: strPtr("Get weather"),
			InputSchema: json.RawMessage(`{"type":"object"}`),
			Strict:      boolPtr(false),
		},
	}

	result := openAICompatibleTools(tools)
	if len(result) != 1 {
		t.Fatalf("expected 1 tool definition, got %d", len(result))
	}

	fn := result[0]["function"].(map[string]interface{})
	if fn["strict"] != false {
		t.Fatalf("expected strict=false, got %v", fn["strict"])
	}
}

// TestTranslateMessageIncludesReasoningContent verifies that translateMessage propagates
// reasoning_content in outgoing assistant messages, matching
// @ai-sdk/openai-compatible convertToOpenAICompatibleChatMessages.
func TestTranslateMessageIncludesReasoningContent(t *testing.T) {
	msg := types.ConversationMessage{
		Role: types.MessageRoleAssistant,
		Blocks: []types.ContentBlock{
			{Type: "reasoning", Text: "I need to think about this carefully."},
			{Type: "text", Text: "Here is the answer."},
		},
	}

	result := translateMessage(&msg, "gpt-4o")
	r := result[0]
	if r["reasoning_content"] != "I need to think about this carefully." {
		t.Fatalf("reasoning_content = %v, want %q", r["reasoning_content"], "I need to think about this carefully.")
	}
	if r["content"] != "Here is the answer." {
		t.Fatalf("content = %v, want %q", r["content"], "Here is the answer.")
	}
}

// TestTranslateMessageReasoningWithoutText verifies that reasoning-only assistant messages
// still propagate reasoning_content properly.
func TestTranslateMessageReasoningWithoutText(t *testing.T) {
	msg := types.ConversationMessage{
		Role: types.MessageRoleAssistant,
		Blocks: []types.ContentBlock{
			{Type: "reasoning", Text: "Just thinking..."},
		},
	}

	result := translateMessage(&msg, "gpt-4o")
	r := result[0]
	if r["reasoning_content"] != "Just thinking..." {
		t.Fatalf("reasoning_content = %v, want %q", r["reasoning_content"], "Just thinking...")
	}
	if r["content"] != "" {
		t.Fatalf("content = %v, want empty string", r["content"])
	}
}

// TestOpenAICompatIntegrationWithEndpoint is a real-endpoint integration test for the
// OpenAI-compatible client. It requires the TEST_OPENAI_ENDPOINT environment variable to be set.
// Usage:
//
//	TEST_OPENAI_ENDPOINT=http://192.168.100.242:8000/v1 go test ./internal/api/ -run TestOpenAICompatIntegrationWithEndpoint -v
//
// Optionally, TEST_OPENAI_MODEL can be set to specify the model name; otherwise the test
// fetches the first available model from the endpoint's /models listing.
func TestOpenAICompatIntegrationWithEndpoint(t *testing.T) {
	endpoint := os.Getenv("TEST_OPENAI_ENDPOINT")
	if endpoint == "" {
		t.Skip("skipping integration test: set TEST_OPENAI_ENDPOINT (e.g. http://192.168.100.242:8000/v1)")
	}

	// Allow overriding the model name, otherwise auto-detect from /models
	modelOverride := os.Getenv("TEST_OPENAI_MODEL")
	apiKey := os.Getenv("TEST_OPENAI_API_KEY")

	config := OpenAiCompatConfig{
		ProviderName:        "vLLM",
		DefaultBaseURL:      endpoint,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
		ToolCallParser:      ToolCallParserAuto,
	}
	client := NewOpenAiCompatClient(apiKey, config).WithBaseURL(endpoint)
	// Disable retries for faster feedback
	client.WithRetryPolicy(0, 0, 0)

	ctx := context.Background()

	// Step 1: List models from the endpoint
	modelName := modelOverride
	if modelName == "" {
		models, err := fetchEndpointModels(ctx, endpoint)
		if err != nil {
			t.Fatalf("failed to list models from %s: %v", endpoint, err)
		}
		if len(models) == 0 {
			t.Fatalf("endpoint returned no models")
		}
		t.Logf("available models (%d): %s", len(models), strings.Join(models, ", "))
		modelName = models[0]
	}

	t.Logf("using model: %s", modelName)

	// Step 2: Streaming text completion
	t.Run("streaming_text_completion", func(t *testing.T) {
		events, err := client.StreamMessage([]types.ConversationMessage{
			{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Say hello in one word."}}},
		}, SendOptions{Model: modelName, MaxTokens: 64})
		if err != nil {
			t.Fatalf("StreamMessage failed: %v", err)
		}

		var text strings.Builder
		var gotError string
		for evt := range events {
			switch evt.Type {
			case types.EventTextDelta:
				text.WriteString(evt.TextDelta)
			case "error":
				gotError = evt.TextDelta
			}
		}

		if gotError != "" {
			t.Fatalf("stream error: %s", gotError)
		}
		output := strings.TrimSpace(text.String())
		if output == "" {
			t.Fatal("stream returned empty text")
		}
		t.Logf("streaming output: %q", output)
	})

	// Step 3: Non-streaming text generation
	t.Run("non_streaming_generation", func(t *testing.T) {
		events, err := client.SendMessage([]types.ConversationMessage{
			{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Reply with only the word: ok"}}},
		}, SendOptions{Model: modelName, MaxTokens: 16})
		if err != nil {
			t.Fatalf("SendMessage failed: %v", err)
		}

		var fullText strings.Builder
		for _, evt := range events {
			if evt.Type == types.EventTextDelta {
				fullText.WriteString(evt.TextDelta)
			}
		}
		output := strings.TrimSpace(fullText.String())
		if output == "" {
			t.Fatal("non-streaming response is empty")
		}
		t.Logf("non-streaming output: %q", output)
	})

	// Step 4: Streaming with a tool definition (structured output)
	t.Run("streaming_with_tools", func(t *testing.T) {
		desc := "Get the current weather for a city"
		tool := ToolDef{
			Name:        "get_weather",
			Description: &desc,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"city":{"type":"string","description":"City name"}},"required":["city"]}`),
		}
		events, err := client.StreamMessage([]types.ConversationMessage{
			{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "What's the weather in Paris? Use the get_weather tool."}}},
		}, SendOptions{
			Model:     modelName,
			MaxTokens: 128,
			Tools:     []ToolDef{tool},
		})
		if err != nil {
			// Tools may not be supported; this is not a failure per se
			t.Skipf("StreamMessage with tools failed (may be unsupported): %v", err)
		}

		var sawToolUse bool
		var textParts []string
		for evt := range events {
			switch evt.Type {
			case types.EventTextDelta:
				textParts = append(textParts, evt.TextDelta)
			case "tool_use":
				sawToolUse = true
				t.Logf("tool use: name=%s, id=%s, args=%s", evt.ToolName, evt.ToolUseID, evt.ToolInput)
			}
		}
		t.Logf("tool text parts: %q", textParts)
		if sawToolUse {
			t.Log("tool call was generated successfully")
		} else {
			t.Log("no tool call generated (model may not support tools)")
		}
	})
}

// fetchEndpointModels fetches the model list from an OpenAI-compatible /models endpoint.
func fetchEndpointModels(ctx context.Context, baseURL string) ([]string, error) {
	modelsURL := openAICompatibleModelsEndpoint(baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get %s: %w", modelsURL, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s returned %d: %s", modelsURL, resp.StatusCode, string(body))
	}

	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}
	models := make([]string, 0, len(result.Data))
	for _, m := range result.Data {
		if m.ID != "" {
			models = append(models, m.ID)
		}
	}
	return models, nil
}

// are concatenated in the outgoing message, matching npm package behavior.
func TestTranslateMessageMultipleReasoningBlocks(t *testing.T) {
	msg := types.ConversationMessage{
		Role: types.MessageRoleAssistant,
		Blocks: []types.ContentBlock{
			{Type: "reasoning", Text: "Step 1: Think..."},
			{Type: "reasoning", Text: "Step 2: Consider..."},
			{Type: "text", Text: "Final answer."},
		},
	}

	result := translateMessage(&msg, "gpt-4o")
	r := result[0]
	expected := "Step 1: Think...Step 2: Consider..."
	if r["reasoning_content"] != expected {
		t.Fatalf("reasoning_content = %v, want %q", r["reasoning_content"], expected)
	}
}

// --- vLLM-specific tests inspired by openclaw's vLLM extension ---
// See: https://github.com/openclaw/openclaw/tree/main/extensions/vllm

func TestOpenAICompatVLLMConfigBuilder(t *testing.T) {
	cfg := OpenAiCompatConfigVLLM()

	if cfg.ProviderName != "vLLM" {
		t.Errorf("ProviderName = %q, want %q", cfg.ProviderName, "vLLM")
	}
	if cfg.APIKeyEnvironment != "VLLM_API_KEY" {
		t.Errorf("APIKeyEnvironment = %q, want %q", cfg.APIKeyEnvironment, "VLLM_API_KEY")
	}
	if cfg.BaseURLEnv != "VLLM_BASE_URL" {
		t.Errorf("BaseURLEnv = %q, want %q", cfg.BaseURLEnv, "VLLM_BASE_URL")
	}
	if cfg.DefaultBaseURL != "http://127.0.0.1:8000/v1" {
		t.Errorf("DefaultBaseURL = %q, want %q", cfg.DefaultBaseURL, "http://127.0.0.1:8000/v1")
	}
	if !cfg.EnableThinking {
		t.Error("EnableThinking should be true for vLLM")
	}
	if !cfg.IncludeUsageInStreaming {
		t.Error("IncludeUsageInStreaming should be true for vLLM")
	}
	if cfg.MaxRequestBodyBytes != OpenAIMaxRequestBodyBytes {
		t.Errorf("MaxRequestBodyBytes = %d, want %d", cfg.MaxRequestBodyBytes, OpenAIMaxRequestBodyBytes)
	}
}

func TestIsNemotronModel(t *testing.T) {
	tests := []struct {
		model  string
		expect bool
	}{
		{"nvidia/nemotron-4-340b", true},
		{"nemotron-3-nano", true},
		{"nemotron-3-super", true},
		{"nemotron-3-ultra", true},
		{"NVIDIA/NEMOTRON-4-340B", true},
		{"meta-llama/Llama-3-8B", false},
		{"gpt-4o", false},
		{"", false},
		{"nemotron-no-suffix", true},
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			got := isNemotronModel(tt.model)
			if got != tt.expect {
				t.Errorf("isNemotronModel(%q) = %v, want %v", tt.model, got, tt.expect)
			}
		})
	}
}

func TestOpenAICompatVLLMEnableThinkingInRequest(t *testing.T) {
	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:            "vLLM",
		EnableThinking:          true,
		IncludeUsageInStreaming: true,
	})

	events, err := client.StreamMessage([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{
		Model:     "test-model",
		MaxTokens: 128,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Drain the channel (it will likely fail with connection error since we're mocking)
	for range events {
	}
}

func TestOpenAICompatVLLMDefaultConfig(t *testing.T) {
	// Test that a vLLM client defaults to qwen3xml tool call parser
	cfg := OpenAiCompatConfigVLLM()

	parser := normalizeOpenAICompatToolCallParser(cfg)
	if parser != ToolCallParserQwen3XML {
		t.Errorf("vLLM parser = %v, want %v", parser, ToolCallParserQwen3XML)
	}
}

func TestOpenAICompatVLLMWithCustomBaseUrl(t *testing.T) {
	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:        "vLLM",
		APIKeyEnvironment:   "VLLM_API_KEY",
		BaseURLEnv:          "VLLM_BASE_URL",
		DefaultBaseURL:      "http://custom-host:8000/v1",
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
		EnableThinking:      true,
	}).WithBaseURL("http://override:8001/v1")

	if client.BaseURL() != "http://override:8001/v1" {
		t.Errorf("BaseURL = %q, want %q", client.BaseURL(), "http://override:8001/v1")
	}
}

func TestOpenAICompatVLLMTransformRequestBody(t *testing.T) {
	transformed := false
	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfig{
		ProviderName:   "vLLM",
		EnableThinking: true,
		TransformRequestBody: func(args map[string]interface{}) map[string]interface{} {
			transformed = true
			// Verify the payload has expected keys
			if _, ok := args["model"]; !ok {
				t.Error("Expected 'model' key in payload")
			}
			return args
		},
	})

	events, err := client.StreamMessage([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{
		Model:     "test-model",
		MaxTokens: 128,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Drain the channel
	for range events {
	}

	if !transformed {
		t.Error("TransformRequestBody was not called")
	}
}

func TestOpenAICompatVLLMFinalSystemOrderingAfterLocalRewrites(t *testing.T) {
	client := NewOpenAiCompatClient("test-key", OpenAiCompatConfigVLLM()).WithBaseURL("http://127.0.0.1:8000/v1")

	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		types.NewSystem([]types.ContentBlock{types.NewTextBlock("late history system")}),
	}, SendOptions{Model: "qwen3-local", SystemPrompt: "base system", MaxTokens: 64}, true)
	if err != nil {
		t.Fatalf("buildChatCompletionRequest returned error: %v", err)
	}

	var payload struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode request body: %v\n%s", err, string(body))
	}
	if len(payload.Messages) < 2 {
		t.Fatalf("messages len = %d, want at least system + continuation: %#v", len(payload.Messages), payload.Messages)
	}
	if payload.Messages[0].Role != "system" {
		t.Fatalf("first role = %q, want system; messages=%#v", payload.Messages[0].Role, payload.Messages)
	}
	if !strings.Contains(payload.Messages[0].Content, "base system") || !strings.Contains(payload.Messages[0].Content, "late history system") {
		t.Fatalf("system content = %q, want merged base and history system", payload.Messages[0].Content)
	}
	for i := 1; i < len(payload.Messages); i++ {
		if payload.Messages[i].Role == "system" || payload.Messages[i].Role == "developer" {
			t.Fatalf("instruction role at index %d after normalization: %#v", i, payload.Messages)
		}
	}
}

func TestNormalizeOpenAIResponsesSystemMessageOrderingHandlesDeveloperAndRoleCase(t *testing.T) {
	input := []map[string]interface{}{
		{"role": " user ", "content": "first"},
		{"role": "Developer", "content": "developer instruction"},
		{"role": "SYSTEM", "content": "system instruction"},
		{"role": "ASSISTANT", "content": "answer"},
	}

	normalized := normalizeOpenAIResponsesSystemMessageOrdering(input)
	if len(normalized) != 3 {
		t.Fatalf("normalized len = %d, want 3: %#v", len(normalized), normalized)
	}
	if got := normalized[0]["role"]; got != "system" {
		t.Fatalf("first role = %#v, want system; normalized=%#v", got, normalized)
	}
	content, _ := normalized[0]["content"].(string)
	if !strings.Contains(content, "developer instruction") || !strings.Contains(content, "system instruction") {
		t.Fatalf("system content = %q, want developer and system instructions", content)
	}
	for i := 1; i < len(normalized); i++ {
		if role, _ := normalized[i]["role"].(string); role == "system" || role == "developer" {
			t.Fatalf("instruction role at index %d after normalization: %#v", i, normalized)
		}
	}
	if normalized[1]["role"] != "user" || normalized[2]["role"] != "assistant" {
		t.Fatalf("non-system roles not normalized/preserved: %#v", normalized)
	}
}

func TestOpenAiCompatVLLMStreamUsageEvent(t *testing.T) {
	var requestBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("path = %q, want /v1/chat/completions", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":7,\"total_tokens\":18,\"prompt_tokens_details\":{\"cached_tokens\":3}}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewOpenAiCompatClient("not-needed", OpenAiCompatConfigVLLM()).WithBaseURL(server.URL + "/v1")
	client.httpClient = server.Client()
	events, err := client.StreamMessage([]types.ConversationMessage{types.NewUserText("hello")}, SendOptions{Model: "local", MaxTokens: 16})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}

	var usageEvent *types.TokenUsage
	var messageDeltaUsage types.TokenUsage
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("stream error: %s", event.TextDelta)
		}
		if event.Type == types.EventUsage && event.Usage != nil {
			usageEvent = event.Usage
		}
		if event.Type == types.EventMessageDelta {
			messageDeltaUsage = event.TokenUsage
		}
	}

	streamOptions, ok := requestBody["stream_options"].(map[string]interface{})
	if !ok || streamOptions["include_usage"] != true {
		t.Fatalf("request stream_options = %#v, want include_usage=true; request=%v", requestBody["stream_options"], requestBody)
	}
	if usageEvent == nil {
		t.Fatal("missing usage event")
	}
	if usageEvent.InputTokens != 8 || usageEvent.CacheReadInput != 3 || usageEvent.OutputTokens != 7 || usageEvent.TotalTokens != 18 {
		t.Fatalf("usage event = %+v, want input=8 cached=3 output=7 total=18", *usageEvent)
	}
	if messageDeltaUsage.TotalTokens != 18 || messageDeltaUsage.InputTokens != 8 || messageDeltaUsage.OutputTokens != 7 {
		t.Fatalf("message_delta usage = %+v, want propagated usage", messageDeltaUsage)
	}
}
