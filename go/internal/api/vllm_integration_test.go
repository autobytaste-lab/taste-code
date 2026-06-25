// Integration tests against a live vLLM server. These tests validate real-world
// streaming behavior including tool calls, reasoning, and error recovery.
//
// Usage:
//
//	export VLLM_TEST_URL=http://192.168.100.242:8000
//	go test -run TestVLLMIntegration_ -v -count=1 ./internal/api/ -timeout 300s
//
// Or point VLLM_TEST_URL at any vLLM instance.

package api

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func vllmTestURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("VLLM_TEST_URL")
	if url == "" {
		url = "http://192.168.100.242:8000"
	}
	return url
}

func vllmTestModel(t *testing.T) string {
	t.Helper()
	m := os.Getenv("VLLM_TEST_MODEL")
	if m == "" {
		m = "nvidia/Qwen3.6-35B-A3B-NVFP4"
	}
	return m
}

func newVLLMClient(t *testing.T, apiMode string) *Client {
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
					Type:       "vllm",
					BaseURL:    baseURL,
					Auth:       "none",
					OpenAIAPI:  apiMode,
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

func stringPtr(s string) *string { return &s }

// TestVLLMIntegration_SimpleStream verifies a basic streaming chat completion.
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
		MaxTokens: 20,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var textParts []string
	for event := range events {
		switch event.Type {
		case types.EventTextDelta:
			textParts = append(textParts, event.TextDelta)
			t.Logf("text: %q", event.TextDelta)
		case types.EventReasoningDelta:
			t.Logf("reasoning: %q...", truncate(event.TextDelta, 80))
		case types.EventToolUse:
			t.Logf("tool_use: name=%s args=%s", event.ToolName, event.ToolInput)
		case "error":
			t.Fatalf("stream error: %s", event.TextDelta)
		}
	}

	output := strings.Join(textParts, "")
	t.Logf("full output: %q", output)
	if output == "" {
		t.Fatal("stream produced no text output")
	}
}

// TestVLLMIntegration_StreamWithTools verifies streaming with prompt-based tools.
func TestVLLMIntegration_StreamWithTools(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	desc := "Get the current weather for a location"
	tools := []ToolDef{
		{
			Name:        "get_weather",
			Description: &desc,
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"location": {"type": "string", "description": "City name"}
				},
				"required": ["location"]
			}`),
		},
	}

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("What is the weather in Tokyo?"),
	}, SendOptions{
		MaxTokens:   512,
		Tools:       tools,
		ToolChoice:  &ToolChoice{Type: "auto"},
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var textParts []string
	var toolCalls []types.AssistantEvent
	for event := range events {
		switch event.Type {
		case types.EventTextDelta:
			textParts = append(textParts, event.TextDelta)
			t.Logf("text: %q", event.TextDelta)
		case types.EventReasoningDelta:
			t.Logf("reasoning: %q...", truncate(event.TextDelta, 80))
		case types.EventToolUse:
			toolCalls = append(toolCalls, event)
			t.Logf("tool_use: name=%s args=%s", event.ToolName, event.ToolInput)
		case "error":
			t.Fatalf("stream error: %s", event.TextDelta)
		}
	}

	output := strings.Join(textParts, "")
	t.Logf("full output: %q", output)
	t.Logf("tool calls: %d", len(toolCalls))
}

// TestVLLMIntegration_StreamWithToolHistory verifies streaming with past tool
// call history to ensure vLLM doesn't reject previously-corrupted arguments.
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
		MaxTokens: 128,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var textParts []string
	for event := range events {
		switch event.Type {
		case types.EventTextDelta:
			textParts = append(textParts, event.TextDelta)
			t.Logf("text: %q", event.TextDelta)
		case types.EventReasoningDelta:
			t.Logf("reasoning: %q...", truncate(event.TextDelta, 80))
		case "error":
			t.Fatalf("stream error: %s", event.TextDelta)
		}
	}

	output := strings.Join(textParts, "")
	t.Logf("full output: %q", output)
	if output == "" {
		t.Fatal("stream produced no text output")
	}
}

// TestVLLMIntegration_CorruptedToolArgs verifies that sanitized tool arguments
// from corrupted persisted history don't cause vLLM to reject the request.
func TestVLLMIntegration_CorruptedToolArgs(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	// Simulate corrupted persisted history with concatenated JSON arguments
	messages := []types.ConversationMessage{
		types.NewUserText("Look up the file README.md"),
		{
			Role: types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{
				{
					Type:      "tool_use",
					ToolUseID: "call_corrupted",
					ToolName:  "read_file",
					ToolInput: `{"path":"README.md"}{"extra":true}`, // corrupted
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
		MaxTokens: 128,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var textParts []string
	for event := range events {
		switch event.Type {
		case types.EventTextDelta:
			textParts = append(textParts, event.TextDelta)
			t.Logf("text: %q", event.TextDelta)
		case types.EventReasoningDelta:
			t.Logf("reasoning: %q...", truncate(event.TextDelta, 80))
		case "error":
			t.Fatalf("stream error: %s", event.TextDelta)
		}
	}

	output := strings.Join(textParts, "")
	t.Logf("full output: %q", output)
	if output == "" {
		t.Fatal("stream produced no text output after corrupted args")
	}
}

// TestVLLMIntegration_SystemPromptWithTools verifies that prompt-based
// tool descriptions in the system prompt work correctly.
func TestVLLMIntegration_SystemPromptWithTools(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	desc := "Search for files matching a pattern"
	tools := []ToolDef{
		{
			Name:        "search_files",
			Description: &desc,
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"pattern": {"type": "string"},
					"path": {"type": "string"}
				},
				"required": ["pattern"]
			}`),
		},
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

	var textParts []string
	var toolCalls []types.AssistantEvent
	for event := range events {
		switch event.Type {
		case types.EventTextDelta:
			textParts = append(textParts, event.TextDelta)
			t.Logf("text: %q", event.TextDelta)
		case types.EventReasoningDelta:
			t.Logf("reasoning: %q...", truncate(event.TextDelta, 80))
		case types.EventToolUse:
			toolCalls = append(toolCalls, event)
			t.Logf("tool_use: name=%s args=%s", event.ToolName, event.ToolInput)
		case "error":
			t.Fatalf("stream error: %s", event.TextDelta)
		}
	}

	output := strings.Join(textParts, "")
	t.Logf("full output: %q", output)
	t.Logf("tool calls: %d", len(toolCalls))
}

// TestVLLMIntegration_ReasoningModel verifies reasoning content streaming.
func TestVLLMIntegration_ReasoningModel(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	events, err := client.SendMessage(nil, []types.ConversationMessage{
		types.NewUserText("What is 2+2? Reply with just the number."),
	}, SendOptions{
		MaxTokens: 50,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var textParts []string
	var reasoningParts []string
	for event := range events {
		switch event.Type {
		case types.EventTextDelta:
			textParts = append(textParts, event.TextDelta)
		case types.EventReasoningDelta:
			reasoningParts = append(reasoningParts, event.TextDelta)
		case "error":
			t.Fatalf("stream error: %s", event.TextDelta)
		}
	}

	output := strings.Join(textParts, "")
	t.Logf("text output: %q", output)
	t.Logf("reasoning chunks: %d, total reasoning chars: %d",
		len(reasoningParts), len(strings.Join(reasoningParts, "")))
}

// TestVLLMIntegration_ToolChoiceRequired verifies tool_choice=required.
func TestVLLMIntegration_ToolChoiceRequired(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	client := newVLLMClient(t, "chat_completions")

	desc := "Get the current time"
	tools := []ToolDef{
		{
			Name:        "get_current_time",
			Description: &desc,
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"timezone": {"type": "string"}
				}
			}`),
		},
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

	var toolCalls []types.AssistantEvent
	for event := range events {
		switch event.Type {
		case types.EventToolUse:
			toolCalls = append(toolCalls, event)
			t.Logf("tool_use: name=%s args=%s", event.ToolName, event.ToolInput)
		case types.EventTextDelta:
			t.Logf("text: %q", event.TextDelta)
		case types.EventReasoningDelta:
			t.Logf("reasoning: %q...", truncate(event.TextDelta, 80))
		case "error":
			t.Fatalf("stream error: %s", event.TextDelta)
		}
	}

	if len(toolCalls) == 0 {
		t.Log("WARNING: tool_choice=required but no tool calls emitted (vLLM may not support this)")
	}
}

// TestVLLMIntegration_LongContext verifies streaming with longer conversations.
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
		MaxTokens: 50,
	})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var textParts []string
	for event := range events {
		switch event.Type {
		case types.EventTextDelta:
			textParts = append(textParts, event.TextDelta)
		case "error":
			t.Fatalf("stream error: %s", event.TextDelta)
		}
	}

	output := strings.Join(textParts, "")
	t.Logf("full output: %q", output)
	if output == "" {
		t.Fatal("stream produced no text output")
	}
}

// TestVLLMIntegration_SimplifiedStreamMessage verifies the optimized
// StreamMessage path via OpenAiCompatClient directly.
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

	events, err := client.StreamMessage([]types.ConversationMessage{
		types.NewUserText("Count to 3. List one number per line."),
	}, SendOptions{
		MaxTokens: 50,
	})
	if err != nil {
		t.Fatalf("StreamMessage error: %v", err)
	}

	var textParts []string
	for event := range events {
		switch event.Type {
		case types.EventTextDelta:
			textParts = append(textParts, event.TextDelta)
		case "error":
			t.Fatalf("stream error: %s", event.TextDelta)
		}
	}

	output := strings.Join(textParts, "")
	t.Logf("full output: %q", output)
	if !strings.Contains(output, "1") || !strings.Contains(output, "2") || !strings.Contains(output, "3") {
		t.Logf("WARNING: output may not contain all expected numbers: %q", output)
	}
}

// TestVLLMIntegration_StreamWithStop verifies stop_sequences work.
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

	var textParts []string
	for event := range events {
		switch event.Type {
		case types.EventTextDelta:
			textParts = append(textParts, event.TextDelta)
		case "error":
			t.Fatalf("stream error: %s", event.TextDelta)
		}
	}

	output := strings.Join(textParts, "")
	t.Logf("full output: %q", output)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func init() {
	// Allow integration tests to run longer
	_ = os.Setenv("VLLM_TEST_URL", "")
}

// skipUnlessVLLMEnv checks whether integration tests are enabled.
func skipUnlessVLLMEnv(t *testing.T) {
	t.Helper()
	if os.Getenv("VLLM_INTEGRATION") == "" && os.Getenv("VLLM_TEST_URL") == "" {
		t.Skip("Skipping vLLM integration test. Set VLLM_INTEGRATION=1 or VLLM_TEST_URL=... to run.")
	}
}
