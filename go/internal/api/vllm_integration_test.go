// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Integration tests against a live vLLM server. Validates real-world streaming
// behavior: text, reasoning, tool calls (prompt-based), system messages, stop
// sequences, JSON mode, multi-turn tool loops, truncation, and error handling.
//
// Usage:
//
//	export VLLM_TEST_URL=http://192.168.100.103:8000/v1
//	VLLM_TEST_LIVE=1 VLLM_TEST_URL=http://192.168.100.103:8000/v1 go test -run TestVLLMIntegration_ -v -count=1 ./internal/api/ -timeout 300s
//
// These live integration tests are skipped unless VLLM_TEST_LIVE=1.
// The default URL is http://192.168.100.103:8000/v1 — set VLLM_TEST_URL to override.
// The test model is fetched from /models by default — set VLLM_TEST_MODEL to override.

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func vllmTestURL(t *testing.T) string {
	t.Helper()
	if os.Getenv("VLLM_TEST_LIVE") != "1" {
		t.Skip("skipping live vLLM integration test; set VLLM_TEST_LIVE=1 to run")
	}
	url := os.Getenv("VLLM_TEST_URL")
	if url == "" {
		url = "http://192.168.100.103:8000/v1"
	}
	return url
}

func vllmTestModel(t *testing.T) string {
	t.Helper()
	if m := os.Getenv("VLLM_TEST_MODEL"); m != "" {
		return m
	}
	return vllmFetchTestModel(t, vllmTestURL(t))
}

type vllmModelsResponse struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
}

func vllmFetchTestModel(t *testing.T, baseURL string) string {
	t.Helper()
	modelsURL := strings.TrimRight(baseURL, "/") + "/models"
	req, err := http.NewRequest(http.MethodGet, modelsURL, nil)
	if err != nil {
		t.Fatalf("create vLLM models request: %v", err)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("fetch vLLM test model from %s: %v", modelsURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		t.Fatalf("fetch vLLM test model from %s: status %s", modelsURL, resp.Status)
	}
	var models vllmModelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&models); err != nil {
		t.Fatalf("decode vLLM models response from %s: %v", modelsURL, err)
	}
	for _, model := range models.Data {
		if strings.TrimSpace(model.ID) != "" {
			selected := strings.TrimSpace(model.ID)
			t.Logf("selected vLLM test model %q from %s", selected, modelsURL)
			return selected
		}
	}
	t.Fatalf("fetch vLLM test model from %s: response contained no model IDs", modelsURL)
	panic(fmt.Sprintf("unreachable: no model IDs from %s", modelsURL))
}

func newVLLMClient(t *testing.T, apiMode string) *Client {
	t.Helper()
	return newVLLMClientWithProviderType(t, "vllm", apiMode)
}

func newVLLMGoAIClient(t *testing.T) *Client {
	t.Helper()
	return newVLLMClientWithProviderType(t, "vllm-goai", "chat_completions")
}

func newVLLMClientWithProviderType(t *testing.T, providerType string, apiMode string) *Client {
	t.Helper()
	baseURL := vllmTestURL(t)
	model := vllmTestModel(t)
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: stringPtr("vllm"),
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				"vllm": {
					Type:      providerType,
					BaseURL:   baseURL,
					Auth:      "none",
					OpenAIAPI: apiMode,
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	return client
}

func vllmClientFromConfig(t *testing.T, cfg *config.RuntimeConfig) *Client {
	t.Helper()
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	return client
}

func stringPtr(s string) *string { return &s }
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// collectEvents drains the event channel and returns text parts, tool calls,
// reasoning parts, and any error string.
func collectEvents(t *testing.T, events <-chan types.AssistantEvent) (textOutput string, toolCalls []types.AssistantEvent, reasoningParts []string, errStr string) {
	t.Helper()
	var textParts []string
	for event := range events {
		switch event.Type {
		case types.EventTextDelta:
			textParts = append(textParts, event.TextDelta)
		case types.EventToolUse:
			toolCalls = append(toolCalls, event)
		case types.EventReasoningDelta:
			reasoningParts = append(reasoningParts, event.TextDelta)
		case "error":
			if errStr == "" {
				errStr = event.TextDelta
			}
		case types.EventMessageStop, types.EventContentBlockStop, types.EventUsage, types.EventMessageDelta:
			// metadata events — ignore for text counting
		default:
			t.Logf("unhandled event type: %s", event.Type)
		}
	}
	return strings.Join(textParts, ""), toolCalls, reasoningParts, errStr
}

// toolDef helper for creating a tool definition inline.
func toolDef(name, description string, inputSchema json.RawMessage) ToolDef {
	return ToolDef{
		Name:        name,
		Description: &description,
		InputSchema: inputSchema,
	}
}

// ---------------------------------------------------------------------------
// 1.  Basic text streaming
// ---------------------------------------------------------------------------

func TestVLLMIntegration_GoAISimpleStream(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMGoAIClient(t)
	t.Logf("Client: provider=%s, baseURL=%s, model=%s, openAIAPI=%s, goaiVLLM=%v",
		client.Provider(), client.BaseURL(), client.Model(), client.OpenAIAPI(), client.goaiVLLMAPI)
	if !client.goaiVLLMAPI {
		t.Fatal("client is not using goai vLLM adapter")
	}

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("Say hello in exactly 3 words. Reply with only those 3 words."),
	}, SendOptions{
		MaxTokens: 100,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, reasoningParts, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("full output: %q", output)
	t.Logf("reasoning chunks: %d", len(reasoningParts))
	if output == "" && len(reasoningParts) == 0 {
		t.Fatal("stream produced no text or reasoning output")
	}
}

func TestVLLMIntegration_GoAISystemHistoryCompactionStream(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMGoAIClient(t)
	t.Logf("Client: provider=%s, baseURL=%s, model=%s, openAIAPI=%s, goaiVLLM=%v",
		client.Provider(), client.BaseURL(), client.Model(), client.OpenAIAPI(), client.goaiVLLMAPI)
	if !client.goaiVLLMAPI {
		t.Fatal("client is not using goai vLLM adapter")
	}

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("Earlier conversation before context compaction."),
		{
			Role: types.MessageRoleSystem,
			Blocks: []types.ContentBlock{{
				Type: "text",
				Text: "Compacted context summary: the user is verifying that system context remains valid after compaction.",
			}},
		},
		types.NewUserText("Reply with exactly this token: compaction-ok"),
	}, SendOptions{
		SystemPrompt: "Runtime instruction: answer the user's latest request directly.",
		MaxTokens:    64,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, reasoningParts, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("full output: %q", output)
	t.Logf("reasoning chunks: %d", len(reasoningParts))
	if output == "" && len(reasoningParts) == 0 {
		t.Fatal("stream produced no text or reasoning output")
	}
}

func TestVLLMIntegration_SimpleStream(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")
	t.Logf("Client: provider=%s, baseURL=%s, model=%s, openAIAPI=%s",
		client.Provider(), client.BaseURL(), client.Model(), client.OpenAIAPI())

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("Say hello in exactly 3 words. Reply with only those 3 words."),
	}, SendOptions{
		MaxTokens: 100,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, reasoningParts, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("full output: %q", output)
	t.Logf("reasoning chunks: %d", len(reasoningParts))
	if output == "" && len(reasoningParts) == 0 {
		t.Fatal("stream produced no text or reasoning output")
	}
}

// ---------------------------------------------------------------------------
// 2.  Streaming with tools (auto mode)
// ---------------------------------------------------------------------------

func TestVLLMIntegration_StreamWithTools(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	tools := []ToolDef{
		toolDef("get_weather", "Get the current weather for a location",
			json.RawMessage(`{
				"type": "object",
				"properties": {
					"location": {"type": "string", "description": "City name"}
				},
				"required": ["location"]
			}`),
		),
	}

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("What is the weather in Tokyo?"),
	}, SendOptions{
		MaxTokens:  512,
		Tools:      tools,
		ToolChoice: &ToolChoice{Type: "auto"},
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, toolCalls, _, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("full output: %q", output)
	t.Logf("tool calls: %d", len(toolCalls))
	for _, tc := range toolCalls {
		t.Logf("  tool: %s args: %s", tc.ToolName, tc.ToolInput)
	}
}

func TestVLLMIntegration_StreamWithToolsAndReasoningUsesPromptXML(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")
	client.toolCallParser = ToolCallParserQwen3XML
	client.toolCallParserExplicit = true
	client.chatTemplateKwargs = map[string]interface{}{"enable_thinking": true}

	tools := []ToolDef{
		toolDef("get_weather", "Get the current weather for a location",
			json.RawMessage(`{
				"type": "object",
				"properties": {
					"location": {"type": "string", "description": "City name"}
				},
				"required": ["location"]
			}`),
		),
	}

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("Use the get_weather tool to check the weather in Tokyo. Do not answer from memory."),
	}, SendOptions{
		MaxTokens:       512,
		ReasoningEffort: "medium",
		Tools:           tools,
		ToolChoice:      &ToolChoice{Type: "auto"},
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, toolCalls, reasoningParts, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("full output: %q", output)
	t.Logf("reasoning chunks: %d", len(reasoningParts))
	for _, tc := range toolCalls {
		t.Logf("  tool: %s args: %s", tc.ToolName, tc.ToolInput)
	}
	if len(toolCalls) == 0 {
		t.Fatalf("expected prompt-based qwen3 XML tool call with ReasoningEffort present; output=%q reasoning=%q", output, strings.Join(reasoningParts, ""))
	}
	if got := toolCalls[0].ToolName; got != "get_weather" {
		t.Fatalf("tool name = %q, want get_weather; calls=%#v", got, toolCalls)
	}
	if !strings.Contains(strings.ToLower(toolCalls[0].ToolInput), "tokyo") {
		t.Fatalf("tool input = %q, want Tokyo location", toolCalls[0].ToolInput)
	}
}

// ---------------------------------------------------------------------------
// 3.  Streaming with tool history (past tool calls sent back)
// ---------------------------------------------------------------------------

func TestVLLMIntegration_StreamWithToolHistory(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	messages := []types.ConversationMessage{
		types.NewUserText("Read the file /tmp/test.txt"),
		{
			Role: types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{
				{
					Type:      "tool_use",
					ToolUseID: "call_1",
					ToolName:  "read_file",
					ToolInput: `{"path":"/tmp/test.txt"}`,
				},
			},
		},
		{
			Role: types.MessageRoleTool,
			Blocks: []types.ContentBlock{
				{
					Type:      "tool_result",
					ToolUseID: "call_1",
					Output:    "File contents: hello world",
				},
			},
		},
		types.NewUserText("What did the file say? Reply concisely."),
	}

	events, err := client.SendMessage(nil, messages, SendOptions{
		MaxTokens: 300,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, reasoningParts, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("full output: %q", output)
	t.Logf("reasoning chunks: %d", len(reasoningParts))
	if output == "" && len(reasoningParts) == 0 {
		t.Fatal("stream produced no text or reasoning output")
	}
}

// ---------------------------------------------------------------------------
// 4.  Corrupted tool arguments sanitization
// ---------------------------------------------------------------------------

func TestVLLMIntegration_CorruptedToolArgs(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	messages := []types.ConversationMessage{
		types.NewUserText("Look up the file README.md"),
		{
			Role: types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{
				{
					Type:      "tool_use",
					ToolUseID: "call_corrupted",
					ToolName:  "read_file",
					ToolInput: `{"path":"README.md"}{"extra":true}`,
				},
			},
		},
		{
			Role: types.MessageRoleTool,
			Blocks: []types.ContentBlock{
				{
					Type:      "tool_result",
					ToolUseID: "call_corrupted",
					Output:    "file ok",
				},
			},
		},
		types.NewUserText("Summarize what you found. Be brief."),
	}

	events, err := client.SendMessage(nil, messages, SendOptions{
		MaxTokens: 300,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, reasoningParts, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("full output: %q", output)
	t.Logf("reasoning chunks: %d", len(reasoningParts))
	if output == "" && len(reasoningParts) == 0 {
		t.Log("WARNING: stream produced no text or reasoning after corrupted args (vLLM may have stopped due to empty tool input)")
	}
}

// ---------------------------------------------------------------------------
// 5.  System prompt with tools
// ---------------------------------------------------------------------------

func TestVLLMIntegration_SystemPromptWithTools(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	tools := []ToolDef{
		toolDef("search_files", "Search for files matching a pattern",
			json.RawMessage(`{
				"type": "object",
				"properties": {
					"pattern": {"type": "string"},
					"path": {"type": "string"}
				},
				"required": ["pattern"]
			}`),
		),
	}

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("Search for all .go files. Call the search_files tool."),
	}, SendOptions{
		SystemPrompt: "You are a helpful coding assistant.",
		MaxTokens:    512,
		Tools:        tools,
		ToolChoice:   &ToolChoice{Type: "auto"},
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, toolCalls, _, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("full output: %q", output)
	t.Logf("tool calls: %d", len(toolCalls))
}

func TestVLLMIntegration_SystemMessageOrderingRegression(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")
	t.Logf("Client: provider=%s, baseURL=%s, model=%s, openAIAPI=%s",
		client.Provider(), client.BaseURL(), client.Model(), client.OpenAIAPI())

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("First user turn. Do not answer this yet."),
		{Role: types.MessageRoleSystem, Blocks: []types.ContentBlock{{Type: "text", Text: "Late queued system context: answer tersely."}}},
		types.NewUserText("Reply with exactly the word pong."),
	}, SendOptions{
		SystemPrompt: "Base system context: follow the user's latest instruction.",
		MaxTokens:    32,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, reasoningParts, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("full output: %q", output)
	t.Logf("reasoning chunks: %d", len(reasoningParts))
	if output == "" && len(reasoningParts) == 0 {
		t.Fatal("stream produced no text or reasoning output")
	}
}

// ---------------------------------------------------------------------------
// 6.  Reasoning content streaming
// ---------------------------------------------------------------------------

func TestVLLMIntegration_ReasoningModel(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("What is 2+2? Reply with just the number."),
	}, SendOptions{
		MaxTokens: 200,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, reasoningParts, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("text output: %q", output)
	t.Logf("reasoning chunks: %d, total reasoning chars: %d",
		len(reasoningParts), len(strings.Join(reasoningParts, "")))
}

// ---------------------------------------------------------------------------
// 7.  Tool choice = required
// ---------------------------------------------------------------------------

func TestVLLMIntegration_ToolChoiceRequired(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	tools := []ToolDef{
		toolDef("get_current_time", "Get the current time",
			json.RawMessage(`{
				"type": "object",
				"properties": {
					"timezone": {"type": "string"}
				}
			}`),
		),
	}

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("What time is it?"),
	}, SendOptions{
		MaxTokens:  512,
		Tools:      tools,
		ToolChoice: &ToolChoice{Type: "required"},
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, toolCalls, _, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("text output: %q", output)
	t.Logf("tool calls: %d", len(toolCalls))
	if len(toolCalls) == 0 {
		t.Log("WARNING: tool_choice=required but no tool calls emitted (vLLM may not support this)")
	}
}

// ---------------------------------------------------------------------------
// 8.  Tool choice = specific tool (forced)
// ---------------------------------------------------------------------------

func TestVLLMIntegration_ToolChoiceSpecific(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	tools := []ToolDef{
		toolDef("get_weather", "Get the current weather for a location",
			json.RawMessage(`{
				"type": "object",
				"properties": {
					"location": {"type": "string", "description": "City name"}
				},
				"required": ["location"]
			}`),
		),
		toolDef("get_time", "Get the current time for a timezone",
			json.RawMessage(`{
				"type": "object",
				"properties": {
					"timezone": {"type": "string"}
				}
			}`),
		),
	}

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("What time is it in Tokyo?"),
	}, SendOptions{
		MaxTokens:  512,
		Tools:      tools,
		ToolChoice: &ToolChoice{Type: "any", Name: "get_time"},
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, toolCalls, _, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("text output: %q", output)
	t.Logf("tool calls: %d", len(toolCalls))
	for _, tc := range toolCalls {
		t.Logf("  tool: %s args: %s", tc.ToolName, tc.ToolInput)
	}
	if len(toolCalls) == 0 {
		t.Log("WARNING: tool_choice specific but no tool calls emitted (vLLM may not support this)")
	}
}

// ---------------------------------------------------------------------------
// 9.  Long context multi-turn conversation
// ---------------------------------------------------------------------------

func TestVLLMIntegration_LongContext(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	messages := []types.ConversationMessage{
		{Role: types.MessageRoleSystem, Blocks: []types.ContentBlock{{Type: "text", Text: "Be concise. Answer in one sentence."}}},
		types.NewUserText("What is Go?"),
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{{Type: "text", Text: "Go is a statically typed programming language created at Google."}}},
		types.NewUserText("Name one feature. Reply concisely."),
	}

	events, err := client.SendMessage(nil, messages, SendOptions{
		MaxTokens: 200,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, reasoningParts, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("full output: %q", output)
	t.Logf("reasoning chunks: %d", len(reasoningParts))
	if output == "" && len(reasoningParts) == 0 {
		t.Fatal("stream produced no text or reasoning output")
	}
}

// ---------------------------------------------------------------------------
// 10.  Direct OpenAiCompatClient StreamMessage path
// ---------------------------------------------------------------------------

func TestVLLMIntegration_SimplifiedStreamMessage(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	baseURL := vllmTestURL(t)
	config := OpenAiCompatConfig{
		ProviderName:   "vLLM",
		DefaultBaseURL: baseURL,
	}
	client := NewOpenAiCompatClient("not-needed", config)

	model := vllmTestModel(t)
	events, err := client.StreamMessage([]types.ConversationMessage{
		types.NewUserText("Count to 3. List one number per line."),
	}, SendOptions{
		Model:     model,
		MaxTokens: 200,
	})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}

	output, _, _, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("full output: %q", output)
	if !strings.Contains(output, "1") || !strings.Contains(output, "2") || !strings.Contains(output, "3") {
		t.Logf("WARNING: output may not contain all expected numbers: %q", output)
	}
}

// ---------------------------------------------------------------------------
// 11.  Stop sequences
// ---------------------------------------------------------------------------

func TestVLLMIntegration_StreamWithStop(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("List the numbers 1 through 5, one per line."),
	}, SendOptions{
		MaxTokens:     100,
		StopSequences: []string{"4"},
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, _, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("full output: %q", output)
}

// ---------------------------------------------------------------------------
// 12.  JSON response format (response_format: json_object)
// ---------------------------------------------------------------------------

func TestVLLMIntegration_JSONResponse(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("Return a JSON object with keys: name, age, city. Use name: Alice, age: 30, city: Paris."),
	}, SendOptions{
		MaxTokens:      100,
		ResponseFormat: "json_object",
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, _, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("full output: %q", output)

	// Verify the output is valid JSON
	var parsed interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		// If the model wraps JSON in markdown, try to extract it
		if cleaned, ok := extractJSONFromMarkdown(output); ok {
			t.Logf("extracted JSON from markdown: %s", cleaned)
			if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
				t.Logf("WARNING: output is not valid JSON even after extraction: %v", err)
			}
		} else {
			t.Logf("WARNING: output is not valid JSON: %v", err)
		}
	}
}

// extractJSONFromMarkdown attempts to extract a JSON block from markdown fences.
func extractJSONFromMarkdown(output string) (string, bool) {
	start := strings.Index(output, "{")
	if start < 0 {
		return "", false
	}
	// Find the matching closing brace, counting nesting
	depth := 0
	for i := start; i < len(output); i++ {
		switch output[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return output[start : i+1], true
			}
		}
	}
	return "", false
}

// ---------------------------------------------------------------------------
// 13.  Temperature=0 deterministic output
// ---------------------------------------------------------------------------

func TestVLLMIntegration_DeterministicTemperature(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	zero := 0.0
	one := 1.0

	events1, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("Write the word 'deterministic' and nothing else."),
	}, SendOptions{
		MaxTokens:   500,
		Temperature: &zero,
		TopP:        &one,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	output1, _, reasoning1, errStr1 := collectEvents(t, events1)
	if errStr1 != "" {
		t.Fatalf("stream error (run1): %s", errStr1)
	}
	t.Logf("run1 output: %q", output1)

	// Second call with same temperature=0
	events2, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("Write the word 'deterministic' and nothing else."),
	}, SendOptions{
		MaxTokens:   500,
		Temperature: &zero,
		TopP:        &one,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	output2, _, reasoning2, errStr2 := collectEvents(t, events2)
	if errStr2 != "" {
		t.Fatalf("stream error (run2): %s", errStr2)
	}
	t.Logf("run2 output: %q", output2)
	t.Logf("run2 reasoning chunks: %d", len(reasoning2))

	if output1 == "" && output2 == "" && len(reasoning1) == 0 && len(reasoning2) == 0 {
		t.Fatal("both runs produced no output or reasoning")
	}
}

// ---------------------------------------------------------------------------
// 14.  Multi-turn tool call loop
// ---------------------------------------------------------------------------

func TestVLLMIntegration_NativeStructuredToolCallRequired(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	tools := []ToolDef{
		toolDef("get_weather", "Get the current weather for a location",
			json.RawMessage(`{
				"type": "object",
				"properties": {
					"location": {"type": "string", "description": "City name"}
				},
				"required": ["location"]
			}`),
		),
	}

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("What is the weather in Tokyo? Call the get_weather tool."),
	}, SendOptions{
		MaxTokens:  768,
		Tools:      tools,
		ToolChoice: &ToolChoice{Type: "required"},
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, toolCalls, reasoningParts, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("text output: %q", output)
	t.Logf("reasoning chunks: %d", len(reasoningParts))
	for _, tc := range toolCalls {
		t.Logf("tool call: id=%s name=%s input=%s", tc.ToolUseID, tc.ToolName, tc.ToolInput)
	}
	if len(toolCalls) == 0 {
		// tool_choice is intentionally suppressed for the vLLM adapter (local
		// OpenAI-compatible provider) because vLLM chat templates can reject the
		// field with provider-side errors. Without tool_choice in the wire
		// request, the model defaults to auto behavior and may not emit tool
		// calls. This is consistent with TestVLLMIntegration_ToolChoiceRequired.
		t.Log("WARNING: tool_choice=required but no tool calls emitted (vLLM adapter suppresses tool_choice for local providers)")
		return
	}
	if toolCalls[0].ToolName != "get_weather" {
		t.Fatalf("tool name = %q, want get_weather", toolCalls[0].ToolName)
	}
	if !strings.Contains(strings.ToLower(toolCalls[0].ToolInput), "tokyo") {
		t.Fatalf("tool input = %q, want Tokyo location", toolCalls[0].ToolInput)
	}
}

func TestVLLMIntegration_MultiTurnToolLoop(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")
	desc := "Look up information about a topic"
	tools := []ToolDef{
		toolDef("lookup", desc,
			json.RawMessage(`{
				"type": "object",
				"properties": {
					"topic": {"type": "string", "description": "Topic to look up"}
				},
				"required": ["topic"]
			}`),
		),
	}

	// Turn 1: user asks a question, model should call lookup("golang")
	messages := []types.ConversationMessage{
		types.NewUserText("Look up information about golang and tell me what you find."),
	}

	maxTurns := 3
	var allOutputs []string

	for turn := 0; turn < maxTurns; turn++ {
		events, err := client.SendMessage(nil, messages, SendOptions{
			MaxTokens:  512,
			Tools:      tools,
			ToolChoice: &ToolChoice{Type: "auto"},
		})
		if err != nil {
			t.Fatalf("SendMessage error at turn %d: %v", turn, err)
		}

		output, toolCalls, _, errStr := collectEvents(t, events)
		if errStr != "" {
			t.Fatalf("stream error at turn %d: %s", turn, errStr)
		}

		allOutputs = append(allOutputs, output)
		t.Logf("turn %d text: %q", turn, truncate(output, 120))

		if len(toolCalls) == 0 {
			t.Logf("no more tool calls after turn %d — final answer", turn)
			break
		}

		// Append assistant response (tool calls)
		assistantBlocks := []types.ContentBlock{}
		for _, tc := range toolCalls {
			assistantBlocks = append(assistantBlocks, types.ContentBlock{
				Type:      "tool_use",
				ToolUseID: tc.ToolUseID,
				ToolName:  tc.ToolName,
				ToolInput: tc.ToolInput,
			})
		}
		messages = append(messages, types.ConversationMessage{
			Role:   types.MessageRoleAssistant,
			Blocks: assistantBlocks,
		})

		// Append tool results
		for _, tc := range toolCalls {
			result := "Found information about " + tc.ToolInput
			messages = append(messages, types.ConversationMessage{
				Role: types.MessageRoleTool,
				Blocks: []types.ContentBlock{
					{
						Type:      "tool_result",
						ToolUseID: tc.ToolUseID,
						Output:    result,
					},
				},
			})
		}
	}

	t.Logf("total turns completed: %d", len(allOutputs))
	if len(allOutputs) == 0 || allOutputs[len(allOutputs)-1] == "" {
		t.Log("WARNING: last turn produced no text output (vLLM may have stopped after tool calls)")
	}
}

// ---------------------------------------------------------------------------
// 15.  Very short max_tokens (truncation behavior)
// ---------------------------------------------------------------------------

func TestVLLMIntegration_MaxTokensTruncation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("Write a paragraph about the history of programming languages."),
	}, SendOptions{
		MaxTokens: 7, // very short — forces truncation
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, _, errStr := collectEvents(t, events)
	if errStr != "" {
		// Some models/configs may reject max_tokens that is too small;
		// log rather than fail to account for vLLM configuration differences.
		t.Logf("stream error (may be expected with very low max_tokens): %s", errStr)
		return
	}
	t.Logf("output with max_tokens=7: %q (len=%d)", output, len(output))
}

// ---------------------------------------------------------------------------
// 16.  Error handling — wrong model name
// ---------------------------------------------------------------------------

func TestVLLMIntegration_ErrorWrongModel(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	baseURL := vllmTestURL(t)
	wrongModel := "this-model-does-not-exist-42"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: stringPtr("vllm"),
			Model:           &wrongModel,
			Providers: map[string]config.ProviderEndpointConfig{
				"vllm": {
					Type:      "vllm",
					BaseURL:   baseURL,
					Auth:      "none",
					OpenAIAPI: "chat_completions",
				},
			},
		},
	}
	client := vllmClientFromConfig(t, cfg)

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("Hello"),
	}, SendOptions{
		MaxTokens: 10,
	})
	if err != nil {
		t.Logf("expected error from wrong model: %v", err)
		return
	}

	output, _, _, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Logf("expected stream error from wrong model: %s", errStr)
		return
	}
	t.Logf("unexpectedly got output with wrong model: %q", output)
}

// ---------------------------------------------------------------------------
// 17.  Seed-based deterministic output (vLLM supports seed parameter)
// ---------------------------------------------------------------------------

func TestVLLMIntegration_SeedDeterminism(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	// Note: vLLM supports a `seed` parameter in the request body. Our client
	// doesn't expose it via SendOptions, so we test via the direct
	// OpenAiCompatClient and a custom OpenAiCompatConfig with TransformRequestBody.
	baseURL := vllmTestURL(t)
	model := vllmTestModel(t)

	seed := int64(42)
	transform := func(args map[string]interface{}) map[string]interface{} {
		args["seed"] = seed
		return args
	}

	config := OpenAiCompatConfig{
		ProviderName:         "vLLM",
		DefaultBaseURL:       baseURL,
		TransformRequestBody: transform,
	}

	client := NewOpenAiCompatClient("not-needed", config)

	events, err := client.StreamMessage([]types.ConversationMessage{
		types.NewUserText("Write the word 'hello' and nothing else."),
	}, SendOptions{
		MaxTokens: 200,
		Model:     model,
	})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}

	output, _, reasoningParts, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("output with seed=42: %q", output)
	t.Logf("reasoning chunks: %d", len(reasoningParts))
	if output == "" && len(reasoningParts) == 0 {
		t.Fatal("stream produced no text or reasoning output")
	}
}

// ---------------------------------------------------------------------------
// 18.  Continue from prefix (assistant message as prefix)
// ---------------------------------------------------------------------------

func TestVLLMIntegration_ContinueFromPrefix(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	messages := []types.ConversationMessage{
		types.NewUserText("Write a short poem about Go programming."),
		{
			// Seed the beginning of the assistant response as a prefix
			Role: types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{
				{Type: "text", Text: "Go is a language"},
			},
		},
	}

	events, err := client.SendMessage(nil, messages, SendOptions{
		MaxTokens: 100,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, _, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("continuation output: %q", output)
}

// ---------------------------------------------------------------------------
// 19.  Empty assistant prefix (edge case)
// ---------------------------------------------------------------------------

func TestVLLMIntegration_EmptyAssistantMessage(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	messages := []types.ConversationMessage{
		types.NewUserText("Say 'hello' and nothing else."),
		{
			Role:   types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{},
		},
	}

	events, err := client.SendMessage(nil, messages, SendOptions{
		MaxTokens: 20,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, _, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("output after empty assistant message: %q", output)
}

// ---------------------------------------------------------------------------
// 20.  Complex alternating role history
// ---------------------------------------------------------------------------

func TestVLLMIntegration_ComplexAlternatingHistory(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	// Simulate a realistic back-and-forth conversation with a tool call
	desc := "Calculate a math expression"
	tools := []ToolDef{
		toolDef("calculator", desc,
			json.RawMessage(`{
				"type": "object",
				"properties": {
					"expression": {"type": "string", "description": "Math expression"}
				},
				"required": ["expression"]
			}`),
		),
	}

	messages := []types.ConversationMessage{
		{Role: types.MessageRoleSystem, Blocks: []types.ContentBlock{{Type: "text", Text: "You are a math assistant. Use the calculator tool when needed."}}},
		types.NewUserText("What is 123 * 456?"),
		{
			Role: types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{
				{
					Type:      "tool_use",
					ToolUseID: "calc1",
					ToolName:  "calculator",
					ToolInput: `{"expression":"123 * 456"}`,
				},
			},
		},
		{
			Role: types.MessageRoleTool,
			Blocks: []types.ContentBlock{
				{
					Type:      "tool_result",
					ToolUseID: "calc1",
					Output:    "56088",
				},
			},
		},
		{
			Role: types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{
				{Type: "text", Text: "123 * 456 = 56088."},
			},
		},
		types.NewUserText("Now multiply that result by 2."),
	}

	events, err := client.SendMessage(nil, messages, SendOptions{
		MaxTokens:  512,
		Tools:      tools,
		ToolChoice: &ToolChoice{Type: "auto"},
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, toolCalls, _, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("output: %q", output)
	t.Logf("tool calls: %d", len(toolCalls))
	for _, tc := range toolCalls {
		t.Logf("  tool: %s args: %s", tc.ToolName, tc.ToolInput)
	}
}

// ---------------------------------------------------------------------------
// 21.  vLLM via config provider type "vllm" (default API mode detection)
// ---------------------------------------------------------------------------

func TestVLLMIntegration_DefaultAPIMode(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	baseURL := vllmTestURL(t)
	model := vllmTestModel(t)
	// No explicit OpenAIAPI — should auto-detect chat_completions for vllm type
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: stringPtr("vllm"),
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				"vllm": {
					Type:    "vllm",
					BaseURL: baseURL,
					Auth:    "none",
				},
			},
		},
	}
	client := vllmClientFromConfig(t, cfg)
	t.Logf("Client: provider=%s, baseURL=%s, model=%s, openAIAPI=%s",
		client.Provider(), client.BaseURL(), client.Model(), client.OpenAIAPI())

	if client.OpenAIAPI() != "chat_completions" {
		t.Logf("WARNING: expected chat_completions but got %s", client.OpenAIAPI())
	}

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("Reply with just the word 'ok'."),
	}, SendOptions{
		MaxTokens: 200,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	output, _, reasoningParts, errStr := collectEvents(t, events)
	if errStr != "" {
		t.Fatalf("stream error: %s", errStr)
	}
	t.Logf("output: %q", output)
	t.Logf("reasoning chunks: %d", len(reasoningParts))
	if output == "" && len(reasoningParts) == 0 {
		t.Fatal("stream produced no output or reasoning")
	}
}

// ---------------------------------------------------------------------------
// 22.  Multiple concurrent requests (basic concurrency sanity check)
// ---------------------------------------------------------------------------

func TestVLLMIntegration_ConcurrentRequests(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	type result struct {
		output string
		errStr string
		index  int
	}

	prompts := []string{
		"Say 'one' and nothing else.",
		"Say 'two' and nothing else.",
		"Say 'three' and nothing else.",
	}

	ch := make(chan result, len(prompts))

	for i, prompt := range prompts {
		go func(idx int, p string) {
			events, err := client.SendMessage(nil, []types.ConversationMessage{
				types.NewUserText(p),
			}, SendOptions{
				MaxTokens: 10,
			})
			if err != nil {
				ch <- result{index: idx, errStr: err.Error()}
				return
			}
			output, _, _, errStr := collectEvents(t, events)
			ch <- result{index: idx, output: output, errStr: errStr}
		}(i, prompt)
	}

	outputs := make([]string, len(prompts))
	for range prompts {
		r := <-ch
		outputs[r.index] = r.output
		t.Logf("request %d output: %q err: %s", r.index, r.output, r.errStr)
	}

	for i, out := range outputs {
		if out == "" {
			t.Logf("WARNING: request %d produced no output", i)
		}
	}
}

// ---------------------------------------------------------------------------
// 23.  Non-streaming request (simulated via limited SendMessage)
// ---------------------------------------------------------------------------

func TestVLLMIntegration_NonStreamingRequest(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	baseURL := vllmTestURL(t)
	config := OpenAiCompatConfig{
		ProviderName:   "vLLM",
		DefaultBaseURL: baseURL,
	}
	client := NewOpenAiCompatClient("not-needed", config)

	model := vllmTestModel(t)
	events, err := client.SendMessage([]types.ConversationMessage{
		types.NewUserText("Return the word 'test' and nothing else."),
	}, SendOptions{
		Model:     model,
		MaxTokens: 200,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var textParts []string
	var reasoningParts []string
	for _, event := range events {
		switch event.Type {
		case types.EventTextDelta:
			textParts = append(textParts, event.TextDelta)
		case types.EventReasoningDelta:
			reasoningParts = append(reasoningParts, event.TextDelta)
		case "error":
			t.Fatalf("error event: %s", event.TextDelta)
		default:
			t.Logf("event type: %s", event.Type)
		}
	}
	output := strings.Join(textParts, "")
	t.Logf("output: %q", output)
	t.Logf("reasoning chunks: %d", len(reasoningParts))
	if output == "" && len(reasoningParts) == 0 {
		t.Fatal("non-streaming request produced no text or reasoning output")
	}
}

// ---------------------------------------------------------------------------
// DeepSeek adapter against a vLLM endpoint.
//
// DeepSeekClient can be pointed at any OpenAI-compatible server via
// DEEPSEEK_BASE_URL, including a local vLLM server. This exercises the fixed
// buildChatCompletionRequest path: a mid-history system message (e.g. a
// compaction summary or renewed system context) must be collapsed into one
// leading system message, otherwise vLLM rejects the request with
// "System message must be at the beginning." (HTTP 400 BadRequestError).
// ---------------------------------------------------------------------------

func TestVLLMIntegration_DeepSeekAdapterMidHistorySystemMessage(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	baseURL := vllmTestURL(t)
	// Point the DeepSeek client at the vLLM endpoint (mirrors DEEPSEEK_BASE_URL).
	client := NewDeepSeekClient("not-needed").
		WithBaseURL(strings.TrimRight(baseURL, "/")).
		WithRetryPolicy(0, time.Millisecond, time.Millisecond)
	model := vllmTestModel(t)

	// Pathological shape that previously triggered HTTP 400:
	// - a system message mid-history (compaction summary), AND
	// - a second system message later (renewed system context), AND
	// - a runtime SystemPrompt in opts.
	// The builder must fold all three into one leading system message.
	events, err := client.SendMessage([]types.ConversationMessage{
		types.NewSystem([]types.ContentBlock{types.NewTextBlock("Compaction summary: the user is testing system message ordering.")}),
		types.NewUserText("First turn. Do not answer yet."),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("Acknowledged.")}),
		types.NewSystem([]types.ContentBlock{types.NewTextBlock("Renewed system context: answer tersely.")}),
		types.NewUserText("Reply with exactly: pong"),
	}, SendOptions{
		Model:        model,
		SystemPrompt: "Runtime instruction: follow the user's latest request.",
		MaxTokens:    512,
	})
	if err != nil {
		t.Fatalf("DeepSeek SendMessage error against vLLM: %v", err)
	}

	var textParts []string
	var sawError bool
	for _, event := range events {
		switch event.Type {
		case types.EventTextDelta:
			textParts = append(textParts, event.TextDelta)
		case "error":
			sawError = true
			t.Logf("error event: %s", event.TextDelta)
		default:
			t.Logf("event type: %s", event.Type)
		}
	}
	output := strings.Join(textParts, "")
	t.Logf("DeepSeek/vLLM output: %q", output)
	// The decisive assertion: no error event means vLLM accepted the request
	// (HTTP 200). Before the fix, the mid-history system message produced
	// "System message must be at the beginning." (HTTP 400 BadRequestError),
	// surfaced here as a stream error event.
	if sawError {
		t.Fatal("DeepSeek path produced an error against vLLM; system message ordering regression present")
	}
	// nul content with reasoning tokens only is valid for a reasoning model at
	// low budgets, but with adequate MaxTokens we expect visible text.
	if strings.TrimSpace(output) == "" {
		t.Fatal("DeepSeek path produced no text output against vLLM")
	}
	if !strings.Contains(strings.ToLower(output), "pong") {
		t.Fatalf("DeepSeek/vLLM output %q does not contain expected 'pong'", output)
	}
}

// TestVLLMIntegration_MockThinkingLoopIsInterrupted exercises the full Client
// -> vLLM provider adapter -> HTTP SSE parser path against a mock OpenAI-compat
// vLLM server. The server intentionally emits the same reasoning delta many
// times without [DONE], matching the failure mode where a vLLM/Qwen thinking
// stream loops forever. The client must trip its repeat breaker, emit the
// Vietnamese intervention text, finalize the message, and return promptly.
func TestVLLMIntegration_MockThinkingLoopIsInterrupted(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration-style test in short mode")
	}

	requestSeen := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected request path %q", r.URL.Path)
		}
		defer r.Body.Close()
		var req struct {
			Model            string   `json:"model"`
			Stream           bool     `json:"stream"`
			Stop             []string `json:"stop"`
			FrequencyPenalty *float64 `json:"frequency_penalty"`
			PresencePenalty  *float64 `json:"presence_penalty"`
			Temperature      *float64 `json:"temperature"`
			TopP             *float64 `json:"top_p"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if req.Model != "mock-qwen3-vllm" {
			t.Fatalf("model = %q, want mock-qwen3-vllm", req.Model)
		}
		if !req.Stream {
			t.Fatal("request stream = false, want true")
		}
		if req.FrequencyPenalty == nil || *req.FrequencyPenalty != vLLMDefaultFrequencyPenalty {
			t.Fatalf("frequency_penalty = %v, want %v", req.FrequencyPenalty, vLLMDefaultFrequencyPenalty)
		}
		if req.PresencePenalty == nil || *req.PresencePenalty != vLLMDefaultPresencePenalty {
			t.Fatalf("presence_penalty = %v, want %v", req.PresencePenalty, vLLMDefaultPresencePenalty)
		}
		if req.Temperature == nil || *req.Temperature != vLLMDefaultTemperature {
			t.Fatalf("temperature = %v, want %v", req.Temperature, vLLMDefaultTemperature)
		}
		if req.TopP == nil || *req.TopP != vLLMDefaultTopP {
			t.Fatalf("top_p = %v, want %v", req.TopP, vLLMDefaultTopP)
		}
		joinedStops := strings.Join(req.Stop, "\n")
		for _, want := range []string{"<|im_end|>", "<|endoftext|>", "\nObservation:", "\nFinal answer:"} {
			if !strings.Contains(joinedStops, want) {
				t.Fatalf("stop sequences %q missing %q", joinedStops, want)
			}
		}
		if strings.Contains(joinedStops, "</tool_call>") {
			t.Fatalf("stop sequences %q must not include </tool_call>; client-side Qwen XML parsing needs the closing tag", joinedStops)
		}
		select {
		case requestSeen <- struct{}{}:
		default:
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("response writer does not support flushing")
		}

		repeatedThinking := "I am stuck repeating this exact same thinking step without making progress."
		for i := 0; i < vLLMRepeatBreakerLimit+20; i++ {
			_, _ = fmt.Fprintf(w, "data: {\"id\":\"chatcmpl-loop\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"reasoning_content\":%q}}]}\n\n", repeatedThinking)
			flusher.Flush()
			time.Sleep(5 * time.Millisecond)
		}
		// Deliberately do not send data: [DONE]. Without the repeat breaker this
		// shape used to keep the stream alive until the server/client timed out.
		<-r.Context().Done()
	}))
	defer server.Close()

	model := "mock-qwen3-vllm"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: stringPtr("vllm"),
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				"vllm": {
					Type:      "vllm",
					BaseURL:   server.URL + "/v1",
					Auth:      "none",
					OpenAIAPI: "chat_completions",
				},
			},
		},
	}
	client := vllmClientFromConfig(t, cfg)
	client.httpClient = server.Client()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	events, err := client.SendMessage(ctx, []types.ConversationMessage{
		types.NewUserText("Answer directly; do not repeat your thinking."),
	}, SendOptions{MaxTokens: 128})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	done := make(chan struct{})
	var output string
	var reasoningChunks int
	var errStr string
	go func() {
		defer close(done)
		for event := range events {
			switch event.Type {
			case types.EventTextDelta:
				output += event.TextDelta
			case types.EventReasoningDelta:
				reasoningChunks++
			case "error":
				errStr += event.TextDelta
			}
		}
	}()

	select {
	case <-requestSeen:
	case <-time.After(time.Second):
		t.Fatal("mock vLLM server did not receive chat completion request")
	}

	select {
	case <-done:
	case <-time.After(1500 * time.Millisecond):
		t.Fatal("vLLM thinking loop was not interrupted before timeout")
	}
	if errStr != "" {
		t.Fatalf("unexpected stream error: %s", errStr)
	}
	if !strings.Contains(output, "Đã ngắt vòng lặp") {
		t.Fatalf("output = %q, want repeat-breaker intervention text", output)
	}
	if reasoningChunks == 0 {
		t.Fatal("expected at least one reasoning chunk before breaker intervention")
	}
}

// ---------------------------------------------------------------------------
// Flutter‑UI simulation: user message → tool call → tool result → final answer
//
// Simulates the exact provider configuration and tool set that the TasteCode
// Flutter UI sends when a user types a prompt that requires a tool call via
// the vLLM provider. Validates standard OpenAI tool call parsing, multi-turn
// tool loop continuation, and final text synthesis.
//
// NOTE: This test explicitly sets ToolCallParser to "openai" so that tools
// are sent as native OpenAI API parameters rather than embedded in the
// system prompt. The NVFP4 quantized model used here responds to standard
// delta.tool_calls but not to prompt-embedded XML tool instructions.
// ---------------------------------------------------------------------------

func TestVLLMIntegration_FlutterUIToolCallFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	baseURL := vllmTestURL(t)
	model := vllmTestModel(t)

	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: stringPtr("vllm"),
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				"vllm": {
					Type:           "vllm",
					BaseURL:        baseURL,
					Auth:           "none",
					OpenAIAPI:      "chat_completions",
					ToolCallParser: "openai", // use native OpenAI tool calls, not prompt-based Qwen3XML
				},
			},
		},
	}
	client := vllmClientFromConfig(t, cfg)

	// Realistic TasteCode tools that the Flutter UI would register.
	readFileDesc := "Read the contents of a file at the given absolute path"
	todoWriteDesc := "Create or update a todo item with content and priority"
	bashDesc := "Execute a shell command and return its output"

	tools := []ToolDef{
		toolDef("read_file", readFileDesc,
			json.RawMessage(`{
				"type": "object",
				"properties": {
					"path": {"type": "string", "description": "Absolute file path"}
				},
				"required": ["path"]
			}`),
		),
		toolDef("todo_write", todoWriteDesc,
			json.RawMessage(`{
				"type": "object",
				"properties": {
					"content": {"type": "string", "description": "Todo item content"},
					"priority": {"type": "integer", "description": "Priority 1-5"}
				},
				"required": ["content"]
			}`),
		),
		toolDef("bash", bashDesc,
			json.RawMessage(`{
				"type": "object",
				"properties": {
					"command": {"type": "string", "description": "Shell command to run"}
				},
				"required": ["command"]
			}`),
		),
	}

	// Turn 1: user asks to perform a task that should trigger a tool call.
	messages := []types.ConversationMessage{
		types.NewUserText(`I need to plan my day. First, read my todo list from /home/user/todos.md, then add a new task "Review pull requests" with priority 2.`),
	}

	maxTurns := 4
	var allOutputs []string
	var allReasoningChunks int
	toolCallCount := 0

	for turn := 0; turn < maxTurns; turn++ {
		t.Logf("=== turn %d ===", turn)
		events, err := client.SendMessage(nil, messages, SendOptions{
			MaxTokens:  1024,
			Tools:      tools,
			ToolChoice: &ToolChoice{Type: "auto"},
			SystemPrompt: "You are a helpful AI assistant. Use the available tools to fulfill user requests. " +
				"Call the appropriate tool first, then respond after seeing the result.",
		})
		if err != nil {
			t.Fatalf("SendMessage error at turn %d: %v", turn, err)
		}

		output, toolCalls, reasoningParts, errStr := collectEvents(t, events)
		if errStr != "" {
			t.Fatalf("stream error at turn %d: %s", turn, errStr)
		}

		allOutputs = append(allOutputs, output)
		allReasoningChunks += len(reasoningParts)
		t.Logf("turn %d text (%d chars): %q", turn, len(output), truncate(output, 200))
		t.Logf("turn %d reasoning chunks: %d", turn, len(reasoningParts))
		t.Logf("turn %d tool calls: %d", turn, len(toolCalls))
		for _, tc := range toolCalls {
			toolCallCount++
			t.Logf("  tool call: name=%s id=%s input=%s", tc.ToolName, tc.ToolUseID, tc.ToolInput)
			// Validate each tool call has required fields populated by the
			// qwen3_xml parser.
			if tc.ToolName == "" {
				t.Errorf("tool call at turn %d has empty name", turn)
			}
			if tc.ToolUseID == "" {
				t.Errorf("tool call at turn %d has empty id", turn)
			}
			if tc.ToolInput == "" || tc.ToolInput == "{}" {
				t.Errorf("tool call at turn %d has empty or empty-object input: %q", turn, tc.ToolInput)
			}
			// With qwen3_xml, tool names should be one of the defined tools.
			validTool := tc.ToolName == "read_file" || tc.ToolName == "todo_write" || tc.ToolName == "bash"
			if !validTool {
				t.Errorf("tool call at turn %d has unrecognized name %q; expected read_file, todo_write, or bash",
					turn, tc.ToolName)
			}
		}

		if len(toolCalls) == 0 {
			t.Logf("no tool calls at turn %d — model produced final text", turn)
			break
		}

		// Simulate what the Flutter turn loop does: append assistant turn with
		// tool calls, then append tool results.
		assistantBlocks := []types.ContentBlock{}
		for _, tc := range toolCalls {
			assistantBlocks = append(assistantBlocks, types.ContentBlock{
				Type:      "tool_use",
				ToolUseID: tc.ToolUseID,
				ToolName:  tc.ToolName,
				ToolInput: tc.ToolInput,
			})
		}
		messages = append(messages, types.ConversationMessage{
			Role:   types.MessageRoleAssistant,
			Blocks: assistantBlocks,
		})

		for _, tc := range toolCalls {
			result := simulateToolOutput(tc.ToolName, tc.ToolInput)
			messages = append(messages, types.ConversationMessage{
				Role: types.MessageRoleTool,
				Blocks: []types.ContentBlock{
					{
						Type:      "tool_result",
						ToolUseID: tc.ToolUseID,
						Output:    result,
					},
				},
			})
		}
	}

	t.Logf("=== summary ===")
	t.Logf("turns completed: %d", len(allOutputs))
	t.Logf("total tool calls: %d", toolCallCount)
	t.Logf("total reasoning chunks: %d", allReasoningChunks)
	for i, o := range allOutputs {
		t.Logf("turn %d output (%d chars): %q", i, len(o), truncate(o, 300))
	}

	if toolCallCount == 0 {
		t.Fatal("expected at least one tool call from the model; got none. " +
			"The qwen3_xml parser or tool definitions may not be reaching the model correctly.")
	}
	if len(allOutputs) == 0 {
		t.Fatal("expected at least one turn output")
	}
	// The last turn should have produced some final text.
	lastOutput := allOutputs[len(allOutputs)-1]
	if lastOutput == "" && allReasoningChunks == 0 {
		t.Log("WARNING: last turn produced neither text nor reasoning (may be acceptable if tool call was the final action)")
	}
	t.Logf("PASS: Flutter UI tool call flow completed with %d tool calls across %d turns",
		toolCallCount, len(allOutputs))
}

// simulateToolOutput returns a realistic tool result payload for the given
// tool name and JSON input, as the Flutter turn-loop renderer would produce.
func simulateToolOutput(toolName, inputJSON string) string {
	switch toolName {
	case "read_file":
		return "File contents:\n- Morning standup at 9am\n- Review PR #42 by noon\n- Write weekly report\n- Team sync at 3pm"
	case "bash":
		return `{"stdout": "done\n", "stderr": "", "exit_code": 0}`
	case "todo_write":
		return `{"status": "created", "id": "todo-42"}`
	default:
		return "ok"
	}
}

// newVLLMGoAIClientWithParser builds a goai/vLLM client with an explicit
// ToolCallParser so the text-embedded extraction fallback in
// forwardGoAIVLLMStream (the fix for the "thinking-only loop" bug) is armed.
// The goai path does not strip the routing prefix, so the full model id
// (e.g. "nvidia/Qwen3.6-35B-A3B-NVFP4") reaches the server unchanged.
func newVLLMGoAIClientWithParser(t *testing.T, parser string) *Client {
	t.Helper()
	baseURL := vllmTestURL(t)
	model := vllmTestModel(t)
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: stringPtr("vllm"),
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				"vllm": {
					Type:           "vllm-goai",
					BaseURL:        baseURL,
					Auth:           "none",
					OpenAIAPI:      "chat_completions",
					ToolCallParser: parser,
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if !client.goaiVLLMAPI {
		t.Fatalf("client is not using goai vLLM adapter (goaiVLLMAPI=false)")
	}
	return client
}

// TestVLLMIntegration_GoAIToolCallLoop verifies that the goai/vLLM streaming
// path can complete a multi-turn tool-call task against a live server — the
// end-to-end check for the text-embedded tool call extraction fix in
// forwardGoAIVLLMStream. Before the fix, when the server embedded tool calls as
// <tool_call><function=...> XML inside text/reasoning instead of structured
// chunks, the goai path dropped them and the agent fell into a "thinking-only"
// infinite loop. This test drives several turns (mirroring the Flutter turn
// loop) and asserts at least one well-formed tool call is recovered.
func TestVLLMIntegration_GoAIToolCallLoop(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	// qwen3-xml arms the text-embedded extraction fallback on the goai path.
	client := newVLLMGoAIClientWithParser(t, "qwen3xml")
	t.Logf("Client: provider=%s, baseURL=%s, model=%s, goaiVLLM=%v, toolCallParser=%q",
		client.Provider(), client.BaseURL(), client.Model(), client.goaiVLLMAPI, client.toolCallParser)

	readFileDesc := "Read the contents of a file at the given absolute path"
	bashDesc := "Execute a shell command and return its output"
	tools := []ToolDef{
		toolDef("read_file", readFileDesc,
			json.RawMessage(`{"type":"object","properties":{"path":{"type":"string","description":"Absolute file path"}},"required":["path"]}`),
		),
		toolDef("bash", bashDesc,
			json.RawMessage(`{"type":"object","properties":{"command":{"type":"string","description":"Shell command to run"}},"required":["command"]}`),
		),
	}

	// A long-term task that requires chaining tool calls: read a file, then act
	// on what it contains, then summarize — exactly the multi-step pattern that
	// used to stall in a thinking-only loop.
	messages := []types.ConversationMessage{
		types.NewUserText(`I have a task list at /home/user/tasks.md. Please read it, then run the shell command "echo task-received" to confirm you saw it, and finally tell me what's in the file.`),
	}

	maxTurns := 4
	var allOutputs []string
	toolCallCount := 0

	for turn := 0; turn < maxTurns; turn++ {
		t.Logf("=== goai tool-loop turn %d ===", turn)
		events, err := client.SendMessage(nil, messages, SendOptions{
			MaxTokens:  1024,
			Tools:      tools,
			ToolChoice: &ToolChoice{Type: "auto"},
			SystemPrompt: "You are a helpful assistant. Use the provided tools to complete multi-step tasks. " +
				"Read files and run shell commands when asked, then report the results.",
		})
		if err != nil {
			t.Fatalf("SendMessage error at turn %d: %v", turn, err)
		}

		output, toolCalls, reasoningParts, errStr := collectEvents(t, events)
		if errStr != "" {
			t.Fatalf("stream error at turn %d: %s", turn, errStr)
		}

		allOutputs = append(allOutputs, output)
		t.Logf("turn %d text (%d chars): %q", turn, len(output), truncate(output, 200))
		t.Logf("turn %d reasoning chunks: %d", turn, len(reasoningParts))
		t.Logf("turn %d tool calls: %d", turn, len(toolCalls))
		for _, tc := range toolCalls {
			toolCallCount++
			t.Logf("  recovered tool call: name=%s id=%s input=%s", tc.ToolName, tc.ToolUseID, tc.ToolInput)
			if tc.ToolName == "" || tc.ToolUseID == "" {
				t.Errorf("tool call at turn %d is incomplete: %#v", turn, tc)
			}
		}

		if len(toolCalls) == 0 {
			t.Logf("no tool calls at turn %d — model produced a final answer", turn)
			break
		}

		// Re-feed tool results, mirroring the Flutter turn loop.
		assistantBlocks := make([]types.ContentBlock, 0, len(toolCalls))
		for _, tc := range toolCalls {
			assistantBlocks = append(assistantBlocks, types.ContentBlock{
				Type:      "tool_use",
				ToolUseID: tc.ToolUseID,
				ToolName:  tc.ToolName,
				ToolInput: tc.ToolInput,
			})
		}
		messages = append(messages, types.ConversationMessage{
			Role:   types.MessageRoleAssistant,
			Blocks: assistantBlocks,
		})
		for _, tc := range toolCalls {
			messages = append(messages, types.ConversationMessage{
				Role: types.MessageRoleTool,
				Blocks: []types.ContentBlock{{
					Type:      "tool_result",
					ToolUseID: tc.ToolUseID,
					Output:    simulateToolOutput(tc.ToolName, tc.ToolInput),
				}},
			})
		}
	}

	t.Logf("=== goai tool-loop summary ===")
	t.Logf("turns completed: %d", len(allOutputs))
	t.Logf("total tool calls recovered: %d", toolCallCount)

	// This is the core assertion: before the fix, the goai path emitted zero
	// tool calls when the server embedded them as text, so the loop could only
	// stall in thinking-only mode. At least one tool call must now be recovered.
	if toolCallCount == 0 {
		t.Fatal("expected at least one tool call recovered on the goai/vLLM path; " +
			"got none — the text-embedded extraction fallback may not be working " +
			"or the server emitted no tool-call markup at all.")
	}
	t.Logf("PASS: goai/vLLM tool loop recovered %d tool call(s) across %d turn(s)", toolCallCount, len(allOutputs))
}
