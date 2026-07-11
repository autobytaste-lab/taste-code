package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	goruntime "runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestBuildAssistantMessagePersistsReasoningBlock(t *testing.T) {
	events := make(chan types.AssistantEvent, 5)
	events <- types.NewMessageStartEvent()
	events <- types.NewReasoningDeltaEvent("think ")
	events <- types.NewReasoningDeltaEvent("carefully")
	events <- types.NewTextDeltaEvent("final")
	events <- types.NewMessageStopEvent()
	close(events)

	runtime := &ConversationRuntime{}
	message, _, _, err := runtime.buildAssistantMessage(events, nil)
	if err != nil {
		t.Fatalf("build assistant message: %v", err)
	}
	if len(message.Blocks) != 2 {
		t.Fatalf("blocks = %#v, want reasoning and text", message.Blocks)
	}
	if message.Blocks[0].Type != "reasoning" || message.Blocks[0].Text != "think carefully" {
		t.Fatalf("reasoning block = %#v", message.Blocks[0])
	}
	if message.Blocks[1].Type != "text" || message.Blocks[1].Text != "final" {
		t.Fatalf("text block = %#v", message.Blocks[1])
	}
}

func TestBuildAssistantMessageStreamsToolPlaceholderInOrder(t *testing.T) {
	events := make(chan types.AssistantEvent, 8)
	events <- types.NewMessageStartEvent()
	events <- types.NewReasoningDeltaEvent("thinking")
	events <- types.NewTextDeltaEvent("I will inspect.")
	events <- types.NewToolUseEvent("toolu_1", "read_file", `{"path":"README.md"}`)
	events <- types.NewTextDeltaEvent("Then I will summarize.")
	events <- types.NewMessageStopEvent()
	close(events)

	runtime := &ConversationRuntime{}
	var streamed []types.AssistantEvent
	message, _, _, err := runtime.buildAssistantMessage(events, func(event types.AssistantEvent) {
		switch event.Type {
		case types.EventReasoningDelta, types.EventTextDelta, types.EventToolUse:
			streamed = append(streamed, event)
		}
	})
	if err != nil {
		t.Fatalf("build assistant message: %v", err)
	}
	var gotOrder []types.EventType
	for _, event := range streamed {
		gotOrder = append(gotOrder, event.Type)
	}
	wantOrder := []types.EventType{
		types.EventReasoningDelta,
		types.EventTextDelta,
		types.EventToolUse,
		types.EventTextDelta,
	}
	if !reflect.DeepEqual(gotOrder, wantOrder) {
		t.Fatalf("stream order = %#v, want %#v", gotOrder, wantOrder)
	}
	if len(message.Blocks) != 4 {
		t.Fatalf("blocks = %#v, want reasoning/text/tool/text", message.Blocks)
	}
	if message.Blocks[0].Type != "reasoning" ||
		message.Blocks[1].Type != "text" ||
		message.Blocks[2].Type != "tool_use" ||
		message.Blocks[3].Type != "text" {
		t.Fatalf("block order = %#v, want reasoning/text/tool/text", message.Blocks)
	}
}

func TestBuildAssistantMessageDeduplicatesSameToolInputAcrossIDs(t *testing.T) {
	events := make(chan types.AssistantEvent, 5)
	events <- types.NewMessageStartEvent()
	events <- types.NewTextDeltaEvent("Checking status.")
	events <- types.NewToolUseEvent("call_status_a", "bash", `{"command":"git status --short"}`)
	events <- types.NewToolUseEvent("call_status_b", "bash", `{"command":"git status --short"}`)
	events <- types.NewMessageStopEvent()
	close(events)

	runtime := &ConversationRuntime{}
	message, _, _, err := runtime.buildAssistantMessage(events, nil)
	if err != nil {
		t.Fatalf("build assistant message: %v", err)
	}
	toolUses := message.ToolUses()
	if len(toolUses) != 1 {
		t.Fatalf("tool uses = %#v; want one deduplicated tool call", toolUses)
	}
	if toolUses[0].ToolUseID != "call_status_a" || toolUses[0].ToolName != "bash" || toolUses[0].ToolInput != `{"command":"git status --short"}` {
		t.Fatalf("tool use = %+v; want first status call retained", toolUses[0])
	}
}

func TestBuildAssistantMessageTreatsTerminalUnexpectedEOFErrorAsCleanEndAfterContent(t *testing.T) {
	events := make(chan types.AssistantEvent, 4)
	events <- types.NewMessageStartEvent()
	events <- types.NewTextDeltaEvent("hello from vllm")
	events <- types.AssistantEvent{Type: "error", TextDelta: "stream error: unexpected EOF"}
	close(events)

	runtime := &ConversationRuntime{}
	message, _, _, err := runtime.buildAssistantMessage(events, nil)
	if err != nil {
		t.Fatalf("build assistant message: %v", err)
	}
	if got := message.TextContent(); got != "hello from vllm" {
		t.Fatalf("text = %q, want streamed content", got)
	}
}

func TestBuildAssistantMessageTreatsTerminalEOFVariantsAsCleanEndAfterContent(t *testing.T) {
	for _, eofText := range []string{
		"stream error: EOF",
		"stream error: unexpected EOF while reading response body",
	} {
		t.Run(eofText, func(t *testing.T) {
			events := make(chan types.AssistantEvent, 4)
			events <- types.NewMessageStartEvent()
			events <- types.NewTextDeltaEvent("partial vllm content")
			events <- types.AssistantEvent{Type: "error", TextDelta: eofText}
			close(events)

			runtime := &ConversationRuntime{}
			message, _, _, err := runtime.buildAssistantMessage(events, nil)
			if err != nil {
				t.Fatalf("build assistant message: %v", err)
			}
			if got := message.TextContent(); got != "partial vllm content" {
				t.Fatalf("text = %q, want streamed content", got)
			}
		})
	}
}

func TestBuildAssistantMessageKeepsUnexpectedEOFFatalWithoutContent(t *testing.T) {
	events := make(chan types.AssistantEvent, 2)
	events <- types.NewMessageStartEvent()
	events <- types.AssistantEvent{Type: "error", TextDelta: "stream error: unexpected EOF"}
	close(events)

	runtime := &ConversationRuntime{}
	_, _, _, err := runtime.buildAssistantMessage(events, nil)
	if err == nil {
		t.Fatal("buildAssistantMessage returned nil error, want EOF fatal without content")
	}
	if !strings.Contains(err.Error(), "unexpected EOF") {
		t.Fatalf("error = %v, want unexpected EOF", err)
	}
}

func TestBuildAssistantMessageKeepsNonEOFStreamErrorFatalAfterContent(t *testing.T) {
	events := make(chan types.AssistantEvent, 4)
	events <- types.NewMessageStartEvent()
	events <- types.NewTextDeltaEvent("partial")
	events <- types.AssistantEvent{Type: "error", TextDelta: "provider stream error: rate limited"}
	close(events)

	runtime := &ConversationRuntime{}
	_, _, _, err := runtime.buildAssistantMessage(events, nil)
	if err == nil {
		t.Fatal("buildAssistantMessage returned nil error, want non-EOF stream error")
	}
	if !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("error = %v, want rate limited", err)
	}
}

func TestExecuteToolUsesEmitsToolUseBeforeToolResult(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "example.txt"), []byte("evidence"), 0644); err != nil {
		t.Fatal(err)
	}
	rt := &ConversationRuntime{
		session:      session.New(),
		toolExecutor: NewToolExecutor(tmp),
	}

	var events []types.AssistantEvent
	results, err := rt.executeToolUses(context.Background(), []types.AssistantEvent{
		types.NewToolUseEvent("toolu_1", "read_file", `{"path":"example.txt"}`),
	}, NewHookAbortSignal(), func(event types.AssistantEvent) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatalf("executeToolUses error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
	if len(events) != 2 {
		t.Fatalf("events = %#v, want tool use then tool result", events)
	}
	if events[0].Type != types.EventToolUse || events[0].ToolUseID != "toolu_1" || events[0].ToolName != "read_file" {
		t.Fatalf("first event = %#v, want tool_use start", events[0])
	}
	if events[1].Type != types.EventToolResult || events[1].ToolUseID != "toolu_1" || events[1].ToolName != "read_file" {
		t.Fatalf("second event = %#v, want tool_result", events[1])
	}
}

// newConversationTestClient implements the new conversation test client operation.
func newConversationTestClient(t *testing.T, baseURL string) *api.Client {
	t.Helper()

	model := "claude-sonnet-4-20250514"
	provider := config.ProviderAnthropic.String()
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	return client
}

// newConversationTestClientWithCompactWindow implements the new conversation test client with
// compact window operation.
func newConversationTestClientWithCompactWindow(t *testing.T, baseURL string, compactWindow uint32) *api.Client {
	t.Helper()

	model := "claude-sonnet-4-20250514"
	provider := config.ProviderAnthropic.String()
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
			Models: map[string]config.ModelRegistryEntryConfig{
				model: {
					Model:                model,
					Provider:             provider,
					ContextWindow:        200_000,
					CompactContextWindow: compactWindow,
				},
			},
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	return client
}

// newLocalResponsesConversationTestClient implements the new local responses conversation test
// client operation.
func newLocalResponsesConversationTestClient(t *testing.T, baseURL string) *api.Client {
	t.Helper()
	t.Setenv("OPENAI_BASE_URL", "")

	model := "qwopus3.6-35b-a3b-v1"
	provider := "local"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			Providers: map[string]config.ProviderEndpointConfig{
				provider: {
					Type:      "openai-compatible",
					BaseURL:   baseURL,
					Auth:      "none",
					Local:     true,
					OpenAIAPI: "responses",
				},
			},
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	return client
}

// newOpenAIResponsesConversationTestClient implements the new open ai responses conversation
// test client operation.
func newOpenAIResponsesConversationTestClient(t *testing.T, baseURL string) *api.Client {
	t.Helper()
	t.Setenv("OPENAI_API_KEY", "sk-test")
	t.Setenv("OPENAI_BASE_URL", "")

	model := "gpt-4.1"
	provider := config.ProviderOpenAI.String()
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
			OpenAIAPI:       "responses",
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	return client
}

// newOpenAICompatibleChatConversationTestClient implements the new open ai compatible chat
// conversation test client operation.
func newOpenAICompatibleChatConversationTestClient(t *testing.T, baseURL string) *api.Client {
	t.Helper()
	t.Setenv("OPENAI_API_KEY", "sk-test")
	t.Setenv("OPENAI_BASE_URL", "")

	model := "gpt-4o"
	provider := config.ProviderOpenAI.String()
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
			OpenAIAPI:       "chat_completions",
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	return client
}

// newLocalOpenAICompatibleChatConversationTestClient implements the new local open ai
// compatible chat conversation test client operation.
func newLocalOpenAICompatibleChatConversationTestClient(t *testing.T, baseURL string) *api.Client {
	t.Helper()
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")

	model := "local-chat-model"
	provider := "lmstudio"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			Providers: map[string]config.ProviderEndpointConfig{
				provider: {
					Type:      "openai-compatible",
					BaseURL:   baseURL,
					Auth:      "none",
					Local:     true,
					OpenAIAPI: "chat_completions",
				},
			},
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	return client
}

func newVLLMChatConversationTestClientWithCompactWindow(t *testing.T, baseURL string, compactWindow uint32) *api.Client {
	t.Helper()
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")

	model := "local"
	provider := "vllm"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			Providers: map[string]config.ProviderEndpointConfig{
				provider: {
					Type:      "vllm",
					BaseURL:   strings.TrimRight(baseURL, "/") + "/v1",
					Auth:      "none",
					Local:     true,
					OpenAIAPI: "chat_completions",
				},
			},
			Models: map[string]config.ModelRegistryEntryConfig{
				model: {
					Model:                model,
					Provider:             provider,
					ContextWindow:        200_000,
					CompactContextWindow: compactWindow,
				},
			},
		},
	}

	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	return client
}

// writeSSE implements the write sse operation.
func writeSSE(t *testing.T, w http.ResponseWriter, events ...string) {
	t.Helper()

	w.Header().Set("Content-Type", "text/event-stream")
	for _, event := range events {
		if _, err := fmt.Fprintf(w, "data: %s\n\n", event); err != nil {
			t.Fatalf("write SSE event: %v", err)
		}
	}
}

func TestRunTurnLocalChatAfterCompactionAppendsFreshUserPrompt(t *testing.T) {
	var requestBodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requestBodies = append(requestBodies, string(body))
		writeSSE(t, w,
			`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"local-chat-model","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}`,
			`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"local-chat-model","choices":[{"index":0,"delta":{"content":"ok"},"finish_reason":null}]}`,
			`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"local-chat-model","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
			`[DONE]`,
		)
	}))
	defer server.Close()

	sess := session.New()
	sess.Messages = []types.ConversationMessage{
		types.NewSystem([]types.ContentBlock{types.NewTextBlock("context compacted (24k -> 3k; removed 53 messages); continuing...")}),
		types.NewUserText("old prompt preserved by compaction"),
	}
	sess.RecordCompaction("old summary", 53)

	rt := New(sess, newLocalOpenAICompatibleChatConversationTestClient(t, server.URL), WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "off"}))
	if _, err := rt.RunTurn(context.Background(), "fresh prompt after compaction"); err != nil {
		t.Fatalf("RunTurn error: %v", err)
	}

	if len(requestBodies) != 1 {
		t.Fatalf("requests = %d, want 1", len(requestBodies))
	}
	var payload struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(requestBodies[0]), &payload); err != nil {
		t.Fatalf("unmarshal request: %v\n%s", err, requestBodies[0])
	}
	if len(payload.Messages) == 0 {
		t.Fatalf("request messages empty: %s", requestBodies[0])
	}
	last := payload.Messages[len(payload.Messages)-1]
	if last.Role != "user" || last.Content != "fresh prompt after compaction" {
		t.Fatalf("last request message = %#v, want fresh user prompt; full request: %s", last, requestBodies[0])
	}
}

func TestRunTurnTurnEconomyOffOmitsGuidance(t *testing.T) {
	var request string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		request = string(body)
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Done."}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL), WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "off"}))
	if _, err := rt.RunTurn(context.Background(), "hello"); err != nil {
		t.Fatalf("RunTurn error: %v", err)
	}
	if strings.Contains(request, "Turn economy guidance") || strings.Contains(request, "Gather evidence efficiently") {
		t.Fatalf("off mode request contains turn economy guidance:\n%s", request)
	}
}

func TestRunTurnAppliesBalancedTurnEconomyNudgeAfterReadOnlyToolRound(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, string(body))
		w.Header().Set("Content-Type", "text/event-stream")
		if len(requests) == 1 {
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"read_file","input":{"path":"example.txt"}}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":1}}`,
				`{"type":"message_stop"}`,
			)
			return
		}
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_2","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Final answer from evidence."}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "example.txt"), []byte("evidence"), 0644); err != nil {
		t.Fatal(err)
	}
	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL),
		WithToolExecutor(NewToolExecutor(tmp)),
		WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "balanced"}),
	)
	summary, err := rt.RunTurn(context.Background(), "inspect example")
	if err != nil {
		t.Fatalf("RunTurn error: %v", err)
	}
	if summary.Iterations != 2 {
		t.Fatalf("summary.Iterations = %d, want 2", summary.Iterations)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	if !strings.Contains(requests[0], "Gather evidence efficiently") {
		t.Fatalf("first request missing initial turn economy guidance:\n%s", requests[0])
	}
	if !strings.Contains(requests[1], "synthesize the final answer now") {
		t.Fatalf("second request missing final-answer nudge:\n%s", requests[1])
	}
}

func TestRunTurnUsesImplementationNudgeForCodeActionPrompt(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, string(body))
		w.Header().Set("Content-Type", "text/event-stream")
		if len(requests) == 1 {
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"read_file","input":{"path":"example.txt"}}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":1}}`,
				`{"type":"message_stop"}`,
			)
			return
		}
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_2","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Done."}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "example.txt"), []byte("evidence"), 0644); err != nil {
		t.Fatal(err)
	}
	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL),
		WithToolExecutor(NewToolExecutor(tmp)),
		WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "balanced"}),
	)
	if _, err := rt.RunTurn(context.Background(), "let fix it in tastecode"); err != nil {
		t.Fatalf("RunTurn error: %v", err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	if !strings.Contains(requests[1], "make the next appropriate code or tool change now") {
		t.Fatalf("second request missing implementation nudge:\n%s", requests[1])
	}
	if strings.Contains(requests[1], "synthesize the final answer now") {
		t.Fatalf("implementation prompt received final-answer synthesis nudge:\n%s", requests[1])
	}
}

func TestRunTurnTurnEconomyOffDoesNotInjectNudgeAfterToolRound(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, string(body))
		w.Header().Set("Content-Type", "text/event-stream")
		if len(requests) == 1 {
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"read_file","input":{"path":"example.txt"}}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":1}}`,
				`{"type":"message_stop"}`,
			)
			return
		}
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_2","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Done."}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "example.txt"), []byte("evidence"), 0644); err != nil {
		t.Fatal(err)
	}
	sink := NewMemoryTelemetrySink()
	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL),
		WithToolExecutor(NewToolExecutor(tmp)),
		WithSessionTracer(NewSessionTracer(sess.SessionID, sink)),
		WithTurnEconomyConfig(config.TurnEconomyConfig{Mode: "off"}),
	)
	if _, err := rt.RunTurn(context.Background(), "let fix it in tastecode"); err != nil {
		t.Fatalf("RunTurn error: %v", err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	for i, request := range requests {
		if strings.Contains(request, "Turn economy") ||
			strings.Contains(request, "make the next appropriate code or tool change now") ||
			strings.Contains(request, "synthesize the final answer now") {
			t.Fatalf("request %d contains turn economy guidance in off mode:\n%s", i+1, request)
		}
	}
	record := findTraceFeatureAction(sink.Events(), "turn_economy", "mode_selected")
	if record == nil {
		t.Fatal("missing turn_economy mode_selected trace")
	}
	if got := record.Attributes["mode"]; got != "off" {
		t.Fatalf("turn economy mode trace = %#v, want off", got)
	}
	if got := record.Attributes["enabled"]; got != false {
		t.Fatalf("turn economy enabled trace = %#v, want false", got)
	}
}

type recordingSessionRepository struct {
	appended         []types.ConversationMessage
	snapshots        int
	snapshotMessages [][]types.ConversationMessage
}

// recordingSessionRepository.Create creates create for the recordingSessionRepository receiver.
func (r *recordingSessionRepository) Create(context.Context, persist.CreateSessionRequest) (persist.LoadedSession, error) {
	return persist.LoadedSession{}, nil
}

// recordingSessionRepository.Load loads data for load for the recordingSessionRepository receiver.
func (r *recordingSessionRepository) Load(context.Context, persist.SessionRef) (persist.LoadedSession, error) {
	return persist.LoadedSession{}, nil
}

// recordingSessionRepository.List lists list for the recordingSessionRepository receiver.
func (r *recordingSessionRepository) List(context.Context, persist.ListSessionsQuery) ([]persist.SessionSummary, error) {
	return nil, nil
}

// recordingSessionRepository.SaveSnapshot persists data for snapshot for the
// recordingSessionRepository receiver.
func (r *recordingSessionRepository) SaveSnapshot(_ context.Context, _ persist.SessionHandle, sess *session.Session) error {
	r.snapshots++
	r.snapshotMessages = append(r.snapshotMessages, cloneTestMessages(sess.Messages))
	return nil
}

// recordingSessionRepository.AppendMessage appends message for the recordingSessionRepository
// receiver.
func (r *recordingSessionRepository) AppendMessage(_ context.Context, _ persist.SessionHandle, msg types.ConversationMessage) error {
	r.appended = append(r.appended, msg)
	return nil
}

// recordingSessionRepository.AppendPrompt appends prompt for the recordingSessionRepository receiver.
func (r *recordingSessionRepository) AppendPrompt(context.Context, persist.SessionHandle, session.SessionPromptEntry) error {
	return nil
}

// recordingSessionRepository.Fork implements the fork operation for the
// recordingSessionRepository receiver.
func (r *recordingSessionRepository) Fork(context.Context, persist.SessionHandle, persist.ForkSessionRequest) (persist.LoadedSession, error) {
	return persist.LoadedSession{}, nil
}

// recordingSessionRepository.Archive implements the archive operation for the
// recordingSessionRepository receiver.
func (r *recordingSessionRepository) Archive(context.Context, persist.SessionHandle) error {
	return nil
}

// recordingSessionRepository.Delete deletes delete for the recordingSessionRepository receiver.
func (r *recordingSessionRepository) Delete(context.Context, persist.SessionHandle) error {
	return nil
}

// recordingSessionRepository.Prune implements the prune operation for the
// recordingSessionRepository receiver.
func (r *recordingSessionRepository) Prune(context.Context, persist.PruneSessionsQuery) error {
	return nil
}

func cloneTestMessages(messages []types.ConversationMessage) []types.ConversationMessage {
	if len(messages) == 0 {
		return nil
	}
	cloned := make([]types.ConversationMessage, len(messages))
	for i, msg := range messages {
		cloned[i] = msg
		if len(msg.Blocks) > 0 {
			cloned[i].Blocks = append([]types.ContentBlock(nil), msg.Blocks...)
		}
	}
	return cloned
}

// TestRunTurnPreservesFirstTextDelta verifies the behavior covered by run turn preserves first
// text delta.
func TestRunTurnPreservesFirstTextDelta(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		wantMaxTokens := float64(api.MaxTokensForModel("claude-sonnet-4-20250514"))
		if body["max_tokens"] != wantMaxTokens {
			t.Fatalf("max_tokens = %v, want %.0f", body["max_tokens"], wantMaxTokens)
		}
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":" world"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL))

	summary, err := rt.RunTurn(context.Background(), "say hello")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}

	if summary.Iterations != 1 {
		t.Fatalf("iterations = %d; want 1", summary.Iterations)
	}
	if len(summary.AssistantMessages) != 1 {
		t.Fatalf("assistant messages = %d; want 1", len(summary.AssistantMessages))
	}
	if got := summary.AssistantMessages[0].TextContent(); got != "Hello world" {
		t.Fatalf("assistant text = %q; want first delta preserved", got)
	}
	if len(sess.Messages) != 2 {
		t.Fatalf("session messages = %d; want user + assistant", len(sess.Messages))
	}
	if got := sess.Messages[1].TextContent(); got != "Hello world" {
		t.Fatalf("persisted assistant text = %q; want Hello world", got)
	}
}

// TestRunTurnAutoContinuesProgressOnlyLocalChatAfterSessionAutoCompaction verifies the
// behavior covered by run turn auto continues progress only local chat after session auto
// compaction.
func TestRunTurnAutoContinuesProgressOnlyLocalChatAfterSessionAutoCompaction(t *testing.T) {
	t.Setenv(llmContextCapsulesEnvVar, "0")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idx := requests.Add(1)
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if idx == 1 {
			encoded, _ := json.Marshal(body["messages"])
			encodedText := string(encoded)
			if !strings.Contains(encodedText, "This session is being continued from a previous conversation that ran out of context") &&
				!strings.Contains(encodedText, "This provider request is using a bounded summary for older conversation messages") &&
				!strings.Contains(encodedText, "[message text compacted for provider context]") {
				t.Fatalf("first request did not use compacted session/provider context; messages=%s", encodedText)
			}
			writeSSE(t, w,
				`{"choices":[{"delta":{"content":"I'll inspect the code and run tests now."},"finish_reason":"stop"}],"usage":{"prompt_tokens":120,"completion_tokens":9,"total_tokens":129}}`,
				`[DONE]`,
			)
			return
		}
		if idx == 2 {
			encoded, _ := json.Marshal(body["messages"])
			if !strings.Contains(string(encoded), progressOnlyContinuationPrompt) {
				t.Fatalf("second request missing progress-only continuation prompt; messages=%s", string(encoded))
			}
			writeSSE(t, w,
				`{"choices":[{"delta":{"content":"Final answer after continuing."},"finish_reason":"stop"}],"usage":{"prompt_tokens":130,"completion_tokens":5,"total_tokens":135}}`,
				`[DONE]`,
			)
			return
		}
		t.Fatalf("unexpected provider request %d", idx)
	}))
	defer server.Close()

	sess := session.New()
	priorContextChunk := strings.Repeat("large local transcript context line\n", 10_000)
	for i := 0; i < 12; i++ {
		if err := sess.PushMessage(types.NewUserText(fmt.Sprintf("prior request %d", i))); err != nil {
			t.Fatalf("seed user message: %v", err)
		}
		if err := sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(priorContextChunk)})); err != nil {
			t.Fatalf("seed assistant message: %v", err)
		}
	}
	rt := New(sess, newLocalOpenAICompatibleChatConversationTestClient(t, server.URL), WithMaxIterations(3))

	var streamedEvents []types.AssistantEvent
	summary, err := rt.RunTurn(context.Background(), "continue the local-provider task", WithStreamCallback(func(event types.AssistantEvent) {
		streamedEvents = append(streamedEvents, event)
	}))
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("provider requests = %d; want 2", got)
	}
	if summary.Iterations != 2 {
		t.Fatalf("iterations = %d; want 2", summary.Iterations)
	}
	if summary.AutoCompaction == nil {
		t.Fatal("summary.AutoCompaction = nil, want active-turn compaction recorded")
	}
	compactionIdx, textIdx := -1, -1
	for i, event := range streamedEvents {
		switch event.Type {
		case types.EventAutoCompaction:
			if compactionIdx == -1 {
				compactionIdx = i
			}
		case types.EventTextDelta:
			if textIdx == -1 {
				textIdx = i
			}
		}
	}
	if compactionIdx == -1 {
		t.Fatalf("streamed events missing auto compaction event: %+v", streamedEvents)
	}
	if textIdx == -1 || compactionIdx > textIdx {
		t.Fatalf("streamed compaction index = %d, first text index = %d, want compaction before provider text", compactionIdx, textIdx)
	}
	if len(summary.AssistantMessages) != 2 {
		t.Fatalf("assistant messages = %d; want progress + final", len(summary.AssistantMessages))
	}
	if got := summary.AssistantMessages[1].TextContent(); got != "Final answer after continuing." {
		t.Fatalf("final assistant text = %q", got)
	}
}

// TestRunTurnPersistsMessagesThroughRepository verifies the behavior covered by run turn
// persists messages through repository.
func TestRunTurnPersistsMessagesThroughRepository(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"stored reply"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New().WithWorkspaceRoot(t.TempDir())
	repo := &recordingSessionRepository{}
	rt := New(sess, newConversationTestClient(t, server.URL), WithSessionRepository(repo, persist.SessionHandle{
		ID:            sess.SessionID,
		WorkspaceRoot: sess.WorkspaceRoot(),
		Backend:       persist.BackendJSONL,
		URI:           filepath.Join(sess.WorkspaceRoot(), sess.SessionID+".jsonl"),
	}))

	if _, err := rt.RunTurn(context.Background(), "store this"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}

	if got := len(repo.appended); got != 2 {
		t.Fatalf("repository appends = %d, want user + assistant", got)
	}
	if repo.appended[0].Role != types.MessageRoleUser || repo.appended[0].TextContent() != "store this" {
		t.Fatalf("unexpected user append: %#v", repo.appended[0])
	}
	if repo.appended[1].Role != types.MessageRoleAssistant || repo.appended[1].TextContent() != "stored reply" {
		t.Fatalf("unexpected assistant append: %#v", repo.appended[1])
	}
	if repo.snapshots != 1 {
		t.Fatalf("repository snapshots = %d, want 1", repo.snapshots)
	}
}

func TestRunTurnBackfillsCompactedSessionHistoryBeforeProviderRequest(t *testing.T) {
	largeInput := strings.Repeat("input-head-", 4000) + "OLD_INPUT_MIDDLE_SENTINEL" + strings.Repeat("input-tail-", 4000)
	largeOutput := strings.Repeat("output-head-", 6000) + "OLD_OUTPUT_MIDDLE_SENTINEL" + strings.Repeat("output-tail-", 6000)
	toolInput := fmt.Sprintf(`{"path":"old-large.txt","content":%q}`, largeInput)
	var firstRequestBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		firstRequestBody = string(data)
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"new answer"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New().WithWorkspaceRoot(t.TempDir())
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("old request"),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_old", "write_file", toolInput)}),
		types.NewToolResult("toolu_old", "write_file", largeOutput, false),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("old answer")}),
	}
	repo := &recordingSessionRepository{}
	rt := New(sess, newConversationTestClient(t, server.URL), WithSessionRepository(repo, persist.SessionHandle{
		ID:            sess.SessionID,
		WorkspaceRoot: sess.WorkspaceRoot(),
		Backend:       persist.BackendJSONL,
		URI:           filepath.Join(sess.WorkspaceRoot(), sess.SessionID+".jsonl"),
	}))

	if _, err := rt.RunTurn(context.Background(), "new request"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if repo.snapshots != 2 {
		t.Fatalf("repository snapshots = %d, want backfill + final snapshots", repo.snapshots)
	}
	if len(repo.snapshotMessages) == 0 || len(repo.snapshotMessages[0]) < 3 {
		t.Fatalf("missing backfill snapshot messages: %#v", repo.snapshotMessages)
	}
	backfilledInput := repo.snapshotMessages[0][1].ToolUses()[0].ToolInput
	if !strings.Contains(backfilledInput, "_compacted_for_session_history") || strings.Contains(backfilledInput, "OLD_INPUT_MIDDLE_SENTINEL") {
		t.Fatalf("backfilled tool input was not compacted correctly: %s", backfilledInput[:min(len(backfilledInput), 500)])
	}
	backfilledOutput := repo.snapshotMessages[0][2].ToolResults()[0].Output
	if !strings.Contains(backfilledOutput, "[tool output compacted for provider context]") || strings.Contains(backfilledOutput, "OLD_OUTPUT_MIDDLE_SENTINEL") {
		t.Fatalf("backfilled tool output was not compacted correctly: %s", backfilledOutput[:min(len(backfilledOutput), 500)])
	}
	if strings.Contains(firstRequestBody, "OLD_INPUT_MIDDLE_SENTINEL") || strings.Contains(firstRequestBody, "OLD_OUTPUT_MIDDLE_SENTINEL") {
		t.Fatalf("provider request replayed oversized historical middle content:\n%s", firstRequestBody)
	}
}

func TestCompactPersistedSessionHistoryMessagesIsIdempotent(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_old", "write_file", `{"_compacted_for_session_history":true,"content":"[tool input compacted for session history: original 9000 chars]"}`)}),
		types.NewToolResult("toolu_old", "write_file", "[tool output compacted for provider context]\nalready compact\n[compact tool output end]\n", false),
	}
	projected, changed := compactPersistedSessionHistoryMessages(messages)
	if changed {
		t.Fatal("compactPersistedSessionHistoryMessages changed already-compacted messages")
	}
	if &projected[0] != &messages[0] {
		t.Fatal("compactPersistedSessionHistoryMessages should return the original slice when unchanged")
	}
}

// TestRuntimeTodoBindingUsesLogicalSessionID verifies the behavior covered by runtime todo
// binding uses logical session id.
func TestRuntimeTodoBindingUsesLogicalSessionID(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv(runtimeBadgerPathEnv, filepath.Join(t.TempDir(), "badger"))
	sess := session.New().WithWorkspaceRoot(baseDir)
	sess.WithPersistencePath(filepath.Join(baseDir, ".tastecode", "sessions", "hash", "path-derived.jsonl"))
	exec := NewToolExecutor(baseDir).(*toolExecutor)
	rt := &ConversationRuntime{session: sess, toolExecutor: exec}

	rt.bindSessionTodoStore()

	if exec.todoSessionPath != "" {
		t.Fatalf("todo session path = %q, want empty path when session id is present", exec.todoSessionPath)
	}
	got, err := exec.todoStorePath()
	if err != nil {
		t.Fatalf("todoStorePath: %v", err)
	}
	want, err := session.TodoStorePath(baseDir, sess.SessionID, "")
	if err != nil {
		t.Fatalf("want todo path: %v", err)
	}
	if got != want {
		t.Fatalf("todo path = %q, want %q", got, want)
	}
}

// TestRunTurnStreamsTextDeltasToCallback verifies the behavior covered by run turn streams
// text deltas to callback.
func TestRunTurnStreamsTextDeltasToCallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":" live"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL))
	var streamed string
	var eventTypes []types.EventType
	summary, err := rt.RunTurn(context.Background(), "say hello", WithStreamCallback(func(event types.AssistantEvent) {
		eventTypes = append(eventTypes, event.Type)
		if event.IsText() {
			streamed += event.TextDelta
		}
	}))
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if streamed != "Hello live" {
		t.Fatalf("streamed = %q, want Hello live", streamed)
	}
	if got := summary.AssistantMessages[0].TextContent(); got != streamed {
		t.Fatalf("summary text = %q, streamed = %q", got, streamed)
	}
	if len(eventTypes) == 0 || eventTypes[0] != types.EventMessageStart {
		t.Fatalf("first stream event = %v, want message_start before text", eventTypes)
	}
}

// TestConversationRuntimeRepairsDanglingToolUseBeforeProviderReplay verifies the behavior
// covered by conversation runtime repairs dangling tool use before provider replay.
func TestConversationRuntimeRepairsDanglingToolUseBeforeProviderReplay(t *testing.T) {
	sess := session.New()
	sess.Messages = append(sess.Messages, types.NewUserText("first"))
	sess.Messages = append(sess.Messages, types.NewAssistant([]types.ContentBlock{
		types.NewTextBlock("I will inspect that."),
		types.NewToolUseBlock("call_missing", "bash", `{"command":"rg bug"}`),
	}))
	sess.Messages = append(sess.Messages, types.NewUserText("fresh prompt"))
	rt := &ConversationRuntime{session: sess}

	rt.repairSessionMessagesForProviderReplay()

	if len(sess.Messages) != 3 {
		t.Fatalf("message count = %d, want 3: %#v", len(sess.Messages), sess.Messages)
	}
	if got := sess.Messages[1].TextContent(); got != "I will inspect that." {
		t.Fatalf("assistant text = %q, want preserved text", got)
	}
	if uses := sess.Messages[1].ToolUses(); len(uses) != 0 {
		t.Fatalf("tool uses = %#v, want repaired away", uses)
	}
	if got := sess.Messages[2].TextContent(); got != "fresh prompt" {
		t.Fatalf("last user text = %q, want fresh prompt", got)
	}
}

// TestRunTurnEnrichesSystemPromptWithWorkspaceContext verifies the behavior covered by run
// turn enriches system prompt with workspace context.
func TestRunTurnEnrichesSystemPromptWithWorkspaceContext(t *testing.T) {
	var systemPrompt string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		systemPrompt, _ = body["system"].(string)
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	provider := staticPromptContextProvider{
		branch: "feature/context",
		status: " M internal/runtime/conversation.go",
		info:   "Root directory: /repo\nPath guidance: Every tool-call argument that names a workspace file or directory must use an absolute path, including read_file.path.\nRecent commits:\nabc123 initial",
	}
	rt := New(session.New(), newConversationTestClient(t, server.URL), WithPromptContextProvider(provider))
	if _, err := rt.RunTurn(context.Background(), "hello", WithSystemPrompt("base instructions")); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	for _, want := range []string{
		"base instructions",
		"## Context",
		"Current git branch: feature/context",
		"Working directory status:",
		"Workspace context:",
		"Recent commits:",
		"Every tool-call argument",
		"read_file.path",
		"## Assistant Visibility",
		"Before calling one or more tools",
		"# Search policy",
		"Choose grep_search/rg output_mode from the task",
		"## Host Environment",
		"Operating system:",
		"Tool selection: ",
	} {
		if !strings.Contains(systemPrompt, want) {
			t.Fatalf("system prompt missing %q:\n%s", want, systemPrompt)
		}
	}
}

// TestEnrichedSystemPromptIncludesHostEnvironmentWithoutWorkspaceContext verifies the behavior
// covered by enriched system prompt includes host environment without workspace context.
func TestEnrichedSystemPromptIncludesHostEnvironmentWithoutWorkspaceContext(t *testing.T) {
	rt := New(session.New(), nil)
	got := rt.enrichedSystemPrompt("base instructions", "")
	for _, want := range []string{
		"base instructions",
		"## Assistant Visibility",
		"Before calling one or more tools",
		"# Search policy",
		"Choose grep_search/rg output_mode from the task",
		"## Host Environment",
		"Operating system: " + hostOSDisplayName(goruntime.GOOS) + " (" + goruntime.GOOS + ")",
		"Default shell:",
		"Tool selection: ",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("system prompt missing %q:\n%s", want, got)
		}
	}
}

// TestEnrichedSystemPromptIncludesTaskContext verifies the behavior covered by enriched system
// prompt includes task context.
func TestEnrichedSystemPromptIncludesTaskContext(t *testing.T) {
	provider := staticPromptContextProvider{
		info:        "Root directory: /repo",
		taskContext: "Knowledge graph task context for: update Run\nGraph suggested reads:\n- main.go",
	}
	rt := New(session.New(), nil, WithPromptContextProvider(provider))
	got := rt.enrichedSystemPrompt("base instructions", "update Run")
	for _, want := range []string{"## Task Context", "Knowledge graph task context for: update Run", "Graph suggested reads:", "main.go"} {
		if !strings.Contains(got, want) {
			t.Fatalf("system prompt missing %q:\n%s", want, got)
		}
	}
}

// TestEnrichedSystemPromptPlacesVolatileContextAfterDynamicBoundary verifies the behavior
// covered by enriched system prompt places volatile context after dynamic boundary.
func TestEnrichedSystemPromptPlacesVolatileContextAfterDynamicBoundary(t *testing.T) {
	provider := staticPromptContextProvider{
		branch:      "feature/cache",
		status:      " M volatile.go",
		info:        "Root directory: /repo\nRecent volatile workspace context.",
		taskContext: "Knowledge graph task context for: update cache\nGraph suggested reads:\n- volatile.go",
	}
	rt := New(session.New(), nil, WithPromptContextProvider(provider))

	got := rt.enrichedSystemPrompt("stable base instructions", "update cache")
	boundary := strings.Index(got, SYSTEM_PROMPT_DYNAMIC_BOUNDARY)
	if boundary < 0 {
		t.Fatalf("system prompt missing dynamic boundary:\n%s", got)
	}
	for _, stable := range []string{"stable base instructions"} {
		if idx := strings.Index(got, stable); idx < 0 || idx > boundary {
			t.Fatalf("stable section %q should be before dynamic boundary; idx=%d boundary=%d\n%s", stable, idx, boundary, got)
		}
	}
	for _, dynamic := range []string{"## Context", "Current git branch: feature/cache", "Working directory status:", "## Task Context", "Knowledge graph task context", "## Host Environment"} {
		if idx := strings.Index(got, dynamic); idx < boundary {
			t.Fatalf("dynamic section %q should be after dynamic boundary; idx=%d boundary=%d\n%s", dynamic, idx, boundary, got)
		}
	}
	if strings.Count(got, SYSTEM_PROMPT_DYNAMIC_BOUNDARY) != 1 {
		t.Fatalf("system prompt should contain one dynamic boundary:\n%s", got)
	}
}

// TestRunTurnAdvertisesAllowedToolsOnly verifies the behavior covered by run turn advertises
// allowed tools only.
func TestRunTurnAdvertisesAllowedToolsOnly(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		tools, ok := body["tools"].([]interface{})
		if !ok || len(tools) != 1 {
			t.Fatalf("tools = %#v; want one allowed tool", body["tools"])
		}
		tool := tools[0].(map[string]interface{})
		if tool["name"] != "write_file" {
			t.Fatalf("tool name = %v; want write_file", tool["name"])
		}
		choice := body["tool_choice"].(map[string]interface{})
		if choice["type"] != "auto" {
			t.Fatalf("tool_choice = %#v; want auto", choice)
		}
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL), WithAllowedTools([]string{"write_file"}))

	if _, err := rt.RunTurn(context.Background(), "create a file"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
}

func TestRuntimeDefaultToolDefinitionsUseCompactCoreSet(t *testing.T) {
	rt := New(session.New(), newConversationTestClient(t, "http://127.0.0.1"))
	tools, err := rt.apiToolDefinitionsForSend()
	if err != nil {
		t.Fatalf("apiToolDefinitionsForSend: %v", err)
	}
	names := make(map[string]bool, len(tools))
	for _, tool := range tools {
		names[tool.Name] = true
	}
	for _, expected := range []string{
		"bash",
		"read_file",
		"write_file",
		"edit_file",
		"grep_search",
		"rg",
		"todo_write",
		"tool_search",
		"mcp",
		"list_mcp_resources",
		"read_mcp_resource",
		"mcp_auth",
		"codebase_explore",
		"autonomous",
		"team_create",
		"team_get",
		"team_list",
		"team_orchestrate",
		"team_cleanup",
		"team_delete",
	} {
		if !names[expected] {
			t.Fatalf("default tool set missing %q; names=%v", expected, names)
		}
	}
	if names["video"] || names["voice"] || names["browser_start"] {
		t.Fatalf("default tool set should omit unrelated bulky specialized tools; names=%v", names)
	}
	if len(tools) >= len(mvpToolSpecs()) {
		t.Fatalf("default tool set size = %d, want smaller than all built-ins %d", len(tools), len(mvpToolSpecs()))
	}
}

func TestRuntimeDefaultToolDefinitionsRefreshRuntimeTools(t *testing.T) {
	desc := "dynamic MCP tool"
	executor := &refreshingRuntimeDefinitionToolExecutor{
		definitions: [][]RuntimeToolDefinition{
			{{
				Name:               "mcp_first_tool",
				Description:        &desc,
				InputSchema:        map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
				RequiredPermission: PermissionReadOnly,
			}},
			{{
				Name:               "mcp_second_tool",
				Description:        &desc,
				InputSchema:        map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
				RequiredPermission: PermissionReadOnly,
			}},
		},
	}
	rt := New(session.New(), newConversationTestClient(t, "http://127.0.0.1"), WithToolExecutor(executor))

	first, err := rt.apiToolDefinitionsForSend()
	if err != nil {
		t.Fatalf("first apiToolDefinitionsForSend: %v", err)
	}
	if !apiToolDefinitionsContain(first, "mcp_first_tool") {
		t.Fatalf("first default tool set missing first runtime tool; tools=%v", first)
	}

	second, err := rt.apiToolDefinitionsForSend()
	if err != nil {
		t.Fatalf("second apiToolDefinitionsForSend: %v", err)
	}
	if !apiToolDefinitionsContain(second, "mcp_second_tool") {
		t.Fatalf("second default tool set missing refreshed runtime tool; tools=%v", second)
	}
}

func apiToolDefinitionsContain(tools []api.ToolDef, name string) bool {
	for _, tool := range tools {
		if tool.Name == name {
			return true
		}
	}
	return false
}

// TestRunTurnFiltersHostIncompatibleTools verifies the behavior covered by run turn filters
// host incompatible tools.
func TestRunTurnFiltersHostIncompatibleTools(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		tools, ok := body["tools"].([]interface{})
		if !ok {
			t.Fatalf("tools = %#v; want advertised tools", body["tools"])
		}
		names := make(map[string]bool)
		for _, raw := range tools {
			tool := raw.(map[string]interface{})
			names[tool["name"].(string)] = true
		}
		if goruntime.GOOS == "windows" {
			if names["bash"] {
				t.Fatalf("tools = %#v; bash must not be advertised on Windows", body["tools"])
			}
			if !names["powershell"] {
				t.Fatalf("tools = %#v; want powershell advertised on Windows", body["tools"])
			}
			if !names["cmd"] {
				t.Fatalf("tools = %#v; want cmd advertised on Windows", body["tools"])
			}
		} else {
			if !names["bash"] {
				t.Fatalf("tools = %#v; want bash advertised on %s", body["tools"], goruntime.GOOS)
			}
			if names["powershell"] {
				t.Fatalf("tools = %#v; powershell must not be advertised on %s", body["tools"], goruntime.GOOS)
			}
			if names["cmd"] {
				t.Fatalf("tools = %#v; cmd must not be advertised on %s", body["tools"], goruntime.GOOS)
			}
		}
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	rt := New(session.New(), newConversationTestClient(t, server.URL), WithAllowedTools([]string{"bash", "powershell", "cmd"}))
	if _, err := rt.RunTurn(context.Background(), "run the right shell"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
}

// TestRunTurnExecutesFirstToolUseAndContinuesLoop verifies the behavior covered by run turn
// executes first tool use and continues loop.
func TestRunTurnExecutesFirstToolUseAndContinuesLoop(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch requests.Add(1) {
		case 1:
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"StructuredOutput","input":{}}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\u0022answer\u0022:\u0022ok\u0022}"}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_stop"}`,
			)
		default:
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_2","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":7,"output_tokens":0}}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"done"}}`,
				`{"type":"message_stop"}`,
			)
		}
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL), WithMaxIterations(3))
	var streamedToolUses []types.AssistantEvent
	var streamedToolResults []types.AssistantEvent

	summary, err := rt.RunTurn(context.Background(), "use a tool", WithStreamCallback(func(event types.AssistantEvent) {
		if event.Type == types.EventToolUse {
			streamedToolUses = append(streamedToolUses, event)
		}
		if event.Type == types.EventToolResult {
			streamedToolResults = append(streamedToolResults, event)
		}
	}))
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}

	if summary.Iterations != 2 {
		t.Fatalf("iterations = %d; want tool iteration + final assistant iteration", summary.Iterations)
	}
	if len(summary.ToolResults) != 1 {
		t.Fatalf("tool results = %d; want 1", len(summary.ToolResults))
	}
	if len(summary.AssistantMessages) != 2 {
		t.Fatalf("assistant messages = %d; want 2", len(summary.AssistantMessages))
	}

	firstAssistant := summary.AssistantMessages[0]
	toolUses := firstAssistant.ToolUses()
	if len(toolUses) != 1 {
		t.Fatalf("first assistant tool uses = %d; want 1", len(toolUses))
	}
	if toolUses[0].ToolUseID != "toolu_1" || toolUses[0].ToolName != "StructuredOutput" {
		t.Fatalf("unexpected tool use: %+v", toolUses[0])
	}

	resultBlocks := summary.ToolResults[0].ToolResults()
	if len(resultBlocks) != 1 {
		t.Fatalf("tool result blocks = %d; want 1", len(resultBlocks))
	}
	if resultBlocks[0].IsError {
		t.Fatalf("tool result unexpectedly marked error: %+v", resultBlocks[0])
	}
	if len(streamedToolUses) != 1 {
		t.Fatalf("streamed tool uses = %d; want 1 canonical execution start, got %#v", len(streamedToolUses), streamedToolUses)
	}
	if streamedToolUses[0].ToolUseID != "toolu_1" || streamedToolUses[0].ToolName != "StructuredOutput" {
		t.Fatalf("unexpected streamed tool use: %+v", streamedToolUses[0])
	}
	if len(streamedToolResults) != 1 {
		t.Fatalf("streamed tool results = %d; want 1", len(streamedToolResults))
	}
	if streamedToolResults[0].ToolUseID != "toolu_1" || streamedToolResults[0].ToolName != "StructuredOutput" || streamedToolResults[0].IsError {
		t.Fatalf("unexpected streamed tool result: %+v", streamedToolResults[0])
	}
	if strings.TrimSpace(streamedToolResults[0].ToolOutput) == "" {
		t.Fatalf("streamed tool result output should not be empty: %+v", streamedToolResults[0])
	}
	if got := summary.AssistantMessages[1].TextContent(); got != "done" {
		t.Fatalf("final assistant text = %q; want done", got)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("request count = %d; want 2", got)
	}
	if len(sess.Messages) != 4 {
		t.Fatalf("session messages = %d; want user, assistant tool use, tool result, assistant text", len(sess.Messages))
	}
	if sess.Messages[0].Role != types.MessageRoleUser ||
		sess.Messages[1].Role != types.MessageRoleAssistant ||
		sess.Messages[2].Role != types.MessageRoleTool ||
		sess.Messages[3].Role != types.MessageRoleAssistant {
		t.Fatalf("unexpected session roles: %+v", []types.MessageRole{
			sess.Messages[0].Role,
			sess.Messages[1].Role,
			sess.Messages[2].Role,
			sess.Messages[3].Role,
		})
	}
}

// TestRunTurnAutoContinuesLocalProgressOnlyAssistant verifies the behavior covered by run turn
// auto continues local progress only assistant.
func TestRunTurnAutoContinuesLocalProgressOnlyAssistant(t *testing.T) {
	var requests atomic.Int32
	var secondRequest map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		switch requests.Add(1) {
		case 1:
			writeSSE(t, w,
				`{"type":"response.output_text.delta","delta":"I'll inspect the files first."}`,
			)
		case 2:
			if err := json.NewDecoder(r.Body).Decode(&secondRequest); err != nil {
				t.Fatalf("decode second request: %v", err)
			}
			if choice, ok := secondRequest["tool_choice"]; ok && choice != "required" {
				t.Fatalf("second request tool_choice = %#v, want required or omitted for prompt-based tools", choice)
			}
			input := secondRequest["input"].([]interface{})
			last := input[len(input)-1].(map[string]interface{})
			if last["role"] != "user" || !strings.Contains(fmt.Sprint(last["content"]), "previous response only described intended work") {
				t.Fatalf("second request missing hidden continuation nudge: %#v", input)
			}
			writeSSE(t, w,
				`{"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","call_id":"call_read","name":"read_file","arguments":{"path":"README.md"}}}`,
			)
		default:
			writeSSE(t, w,
				`{"type":"response.output_text.delta","delta":"Done after reading."}`,
			)
		}
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess,
		newLocalResponsesConversationTestClient(t, server.URL+"/v1"),
		WithToolExecutor(fakeToolExecutor{output: "readme contents"}),
		WithAllowedTools([]string{"read_file"}),
	)

	summary, err := rt.RunTurn(context.Background(), "inspect the README")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if got := requests.Load(); got != 3 {
		t.Fatalf("request count = %d, want progress retry + tool + final", got)
	}
	if summary.Iterations != 3 || len(summary.ToolResults) != 1 {
		t.Fatalf("summary iterations/tool results = %d/%d, want 3/1", summary.Iterations, len(summary.ToolResults))
	}
	userMessages := 0
	for _, msg := range sess.Messages {
		if msg.Role == types.MessageRoleUser {
			userMessages++
			if strings.Contains(msg.TextContent(), "previous response only described intended work") {
				t.Fatalf("hidden continuation nudge was persisted in session: %#v", sess.Messages)
			}
		}
	}
	if userMessages != 1 {
		t.Fatalf("persisted user messages = %d, want only the original user prompt", userMessages)
	}
	if got := sess.Messages[len(sess.Messages)-1].TextContent(); got != "Done after reading." {
		t.Fatalf("final assistant text = %q", got)
	}
}

// TestRunTurnRecordsOpenAIResponsesCacheUsageTelemetryWithoutPromptContent verifies the
// behavior covered by run turn records open ai responses cache usage telemetry without prompt
// content.
func TestRunTurnRecordsOpenAIResponsesCacheUsageTelemetryWithoutPromptContent(t *testing.T) {
	const userPrompt = "sensitive user prompt should not appear in llm usage telemetry"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		writeSSE(t, w,
			`{"type":"response.output_text.delta","delta":"cached usage ok"}`,
			`{"type":"response.completed","response":{"usage":{"input_tokens":11,"input_tokens_details":{"cached_tokens":7},"output_tokens":5,"total_tokens":16}}}`,
			`[DONE]`,
		)
	}))
	defer server.Close()

	sink := NewMemoryTelemetrySink()
	tracer := NewSessionTracer("session-cache-usage", sink)
	rt := New(
		session.New(),
		newOpenAIResponsesConversationTestClient(t, server.URL+"/v1"),
		WithSessionTracer(tracer),
	)

	summary, err := rt.RunTurn(context.Background(), userPrompt)
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if summary.Usage.InputTokens != 4 || summary.Usage.CacheReadInput != 7 || summary.Usage.OutputTokens != 5 || summary.Usage.TotalTokens != 16 {
		t.Fatalf("summary usage = %#v, want input=4 cache_read=7 output=5 total=16", summary.Usage)
	}

	var usageRecord *SessionTraceRecord
	for _, event := range sink.Events() {
		if event.SessionTraceRecord != nil && event.SessionTraceRecord.Name == "llm_usage" {
			record := *event.SessionTraceRecord
			usageRecord = &record
			break
		}
	}
	if usageRecord == nil {
		t.Fatal("missing llm_usage telemetry record")
	}
	wantAttrs := map[string]interface{}{
		"input_tokens":            uint32(4),
		"cache_read_input_tokens": uint32(7),
		"output_tokens":           uint32(5),
		"total_tokens":            uint32(16),
		"provider":                "openai",
		"model":                   "gpt-4.1",
	}
	for key, want := range wantAttrs {
		if got := usageRecord.Attributes[key]; got != want {
			t.Fatalf("usage attr %s = %#v, want %#v; attrs=%#v", key, got, want, usageRecord.Attributes)
		}
	}
	for key, value := range usageRecord.Attributes {
		if strings.Contains(strings.ToLower(key), "prompt") || strings.Contains(strings.ToLower(key), "message") || strings.Contains(fmt.Sprint(value), userPrompt) {
			t.Fatalf("llm_usage telemetry leaked prompt/message content in %s=%#v", key, value)
		}
	}
}

// TestRunTurnAutoContinuesProgressOnlyAssistantAfterCompactedSessionResume verifies the
// behavior covered by run turn auto continues progress only assistant after compacted session
// resume.
func TestRunTurnAutoContinuesProgressOnlyAssistantAfterCompactedSessionResume(t *testing.T) {
	var requests atomic.Int32
	var secondRequest map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("request path = %q, want /v1/chat/completions", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		switch requests.Add(1) {
		case 1:
			fmt.Fprint(w, `data: {"choices":[{"delta":{"role":"assistant","content":"Now let me inspect the remaining files."},"finish_reason":"stop"}]}`+"\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		case 2:
			if err := json.NewDecoder(r.Body).Decode(&secondRequest); err != nil {
				t.Fatalf("decode second request: %v", err)
			}
			if choice, ok := secondRequest["tool_choice"]; ok && choice != "required" {
				t.Fatalf("second request tool_choice = %#v, want required or omitted for prompt-based tools", choice)
			}
			messages := secondRequest["messages"].([]interface{})
			last := messages[len(messages)-1].(map[string]interface{})
			if last["role"] != "user" || !strings.Contains(fmt.Sprint(last["content"]), "previous response only described intended work") {
				t.Fatalf("second request missing hidden continuation nudge: %#v", messages)
			}
			fmt.Fprint(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_read","function":{"name":"read_file","arguments":"{\\\"path\\\":\\\"README.md\\\"}"}}]},"finish_reason":"tool_calls"}]}`+"\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		default:
			fmt.Fprint(w, `data: {"choices":[{"delta":{"role":"assistant","content":"Done after compacted resume."},"finish_reason":"stop"}]}`+"\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		}
	}))
	defer server.Close()

	sess := session.New()
	sess.Compaction = &session.SessionCompaction{Count: 1, RemovedMessageCount: 3, Summary: "Previous session hit the provider context limit and was compacted."}
	rt := New(sess,
		newOpenAICompatibleChatConversationTestClient(t, server.URL+"/v1"),
		WithToolExecutor(fakeToolExecutor{output: "readme contents"}),
		WithAllowedTools([]string{"read_file"}),
	)

	summary, err := rt.RunTurn(context.Background(), "continue")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if got := requests.Load(); got != 3 {
		t.Fatalf("request count = %d, want progress retry + tool + final", got)
	}
	if summary.Iterations != 3 || len(summary.ToolResults) != 1 {
		t.Fatalf("summary iterations/tool results = %d/%d, want 3/1", summary.Iterations, len(summary.ToolResults))
	}
	for _, msg := range sess.Messages {
		if msg.Role == types.MessageRoleUser && strings.Contains(msg.TextContent(), "previous response only described intended work") {
			t.Fatalf("hidden continuation nudge was persisted in session: %#v", sess.Messages)
		}
	}
	if got := sess.Messages[len(sess.Messages)-1].TextContent(); got != "Done after compacted resume." {
		t.Fatalf("final assistant text = %q", got)
	}
}

func TestRunTurnVLLMDeduplicatesProviderToolCallsBeforeStreaming(t *testing.T) {
	var requests atomic.Int32
	var secondRequestBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("request path = %q, want /v1/chat/completions", r.URL.Path)
		}
		switch requests.Add(1) {
		case 1:
			writeSSE(t, w,
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_read_a","function":{"name":"read_file","arguments":"{\"path\":\"README.md\"}"}},{"index":1,"id":"call_read_b","function":{"name":"read_file","arguments":"{\"path\":\"README.md\"}"}}]},"finish_reason":"tool_calls"}]}`,
				`[DONE]`,
			)
		default:
			body, _ := io.ReadAll(r.Body)
			secondRequestBody = string(body)
			writeSSE(t, w,
				`{"choices":[{"delta":{"role":"assistant","content":"Read once."},"finish_reason":"stop"}]}`,
				`[DONE]`,
			)
		}
	}))
	defer server.Close()

	rt := New(
		session.New(),
		newVLLMChatConversationTestClientWithCompactWindow(t, server.URL, 0),
		WithToolExecutor(fakeToolExecutor{output: "readme contents"}),
		WithAllowedTools([]string{"read_file"}),
		WithMaxIterations(3),
	)

	var streamedToolUses []types.AssistantEvent
	summary, err := rt.RunTurn(context.Background(), "read README", WithStreamCallback(func(event types.AssistantEvent) {
		if event.Type == types.EventToolUse {
			streamedToolUses = append(streamedToolUses, event)
		}
	}))
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}

	if got := requests.Load(); got != 2 {
		t.Fatalf("request count = %d, want tool request + final request", got)
	}
	if len(summary.ToolResults) != 1 {
		t.Fatalf("tool results = %d; want 1 after provider duplicate dedupe", len(summary.ToolResults))
	}
	if len(summary.AssistantMessages) != 2 {
		t.Fatalf("assistant messages = %d; want 2", len(summary.AssistantMessages))
	}
	toolUses := summary.AssistantMessages[0].ToolUses()
	if len(toolUses) != 1 {
		t.Fatalf("persisted assistant tool uses = %d; want 1: %#v", len(toolUses), toolUses)
	}
	if toolUses[0].ToolUseID != "call_read_a" || toolUses[0].ToolName != "read_file" || toolUses[0].ToolInput != `{"path":"README.md"}` {
		t.Fatalf("unexpected persisted tool use: %+v", toolUses[0])
	}
	if len(streamedToolUses) != 1 {
		t.Fatalf("streamed tool uses = %d; want 1 canonical runtime event: %#v", len(streamedToolUses), streamedToolUses)
	}
	if streamedToolUses[0].ToolUseID != "call_read_a" || streamedToolUses[0].ToolName != "read_file" {
		t.Fatalf("unexpected streamed tool use: %+v", streamedToolUses[0])
	}
	if !strings.Contains(secondRequestBody, "call_read_a") {
		t.Fatalf("second provider request missing retained tool call id: %s", secondRequestBody)
	}
	if strings.Contains(secondRequestBody, "call_read_b") {
		t.Fatalf("second provider request still contains deduplicated tool call id: %s", secondRequestBody)
	}
	if got := strings.Count(secondRequestBody, `"role":"tool"`); got != 1 {
		t.Fatalf("second provider request tool-result messages = %d, want 1: %s", got, secondRequestBody)
	}
}

func TestRunTurnVLLMRetriesEmptyDeltaThenUnexpectedEOF(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("request path = %q, want /v1/chat/completions", r.URL.Path)
		}
		switch requests.Add(1) {
		case 1:
			writeSSE(t, w,
				`{"id":"chatcmpl-empty","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"role":"assistant","content":""},"finish_reason":null}]}`,
			)
		default:
			writeSSE(t, w,
				`{"id":"chatcmpl-ok","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"role":"assistant","content":"Recovered after retry."},"finish_reason":null}]}`,
				`{"id":"chatcmpl-ok","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
				`[DONE]`,
			)
		}
	}))
	defer server.Close()

	rt := New(
		session.New(),
		newVLLMChatConversationTestClientWithCompactWindow(t, server.URL, 0),
		WithMaxIterations(1),
	)

	summary, err := rt.RunTurn(context.Background(), "recover from empty eof")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("request count = %d, want empty EOF retry then success", got)
	}
	if len(summary.AssistantMessages) != 1 {
		t.Fatalf("assistant messages = %d, want 1", len(summary.AssistantMessages))
	}
	if got := summary.AssistantMessages[0].TextContent(); got != "Recovered after retry." {
		t.Fatalf("assistant text = %q, want retry response", got)
	}
}

// TestRunTurnProgressOnlyContinuationLimitReturnsExplicitCompactionDiagnostic verifies the
// behavior covered by run turn progress only continuation limit returns explicit compaction
// diagnostic.
func TestRunTurnProgressOnlyContinuationLimitReturnsExplicitCompactionDiagnostic(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		writeSSE(t, w,
			`{"choices":[{"delta":{"content":"I'll inspect the code now."},"finish_reason":"stop"}]}`,
			`[DONE]`,
		)
	}))
	defer server.Close()

	sess := session.New()
	priorContextChunk := strings.Repeat("large local transcript context line\n", 10_000)
	for i := 0; i < 12; i++ {
		if err := sess.PushMessage(types.NewUserText(fmt.Sprintf("prior request %d", i))); err != nil {
			t.Fatalf("seed user message: %v", err)
		}
		if err := sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(priorContextChunk)})); err != nil {
			t.Fatalf("seed assistant message: %v", err)
		}
	}
	rt := New(sess, newLocalOpenAICompatibleChatConversationTestClient(t, server.URL), WithMaxIterations(5))

	summary, err := rt.RunTurn(context.Background(), "continue after compaction")
	if err == nil {
		t.Fatal("RunTurn error = nil, want explicit continuation-limit diagnostic")
	}
	if !strings.Contains(err.Error(), "Context was compacted") || !strings.Contains(err.Error(), "retry attempts") {
		t.Fatalf("RunTurn error = %q, want context compaction continuation diagnostic", err.Error())
	}
	if summary == nil || len(summary.AssistantMessages) != maxProgressOnlyAutoContinuations+1 {
		got := 0
		if summary != nil {
			got = len(summary.AssistantMessages)
		}
		t.Fatalf("assistant messages = %d, want %d", got, maxProgressOnlyAutoContinuations+1)
	}
	if got := requests.Load(); got != int32(maxProgressOnlyAutoContinuations+1) {
		t.Fatalf("provider requests = %d, want %d", got, maxProgressOnlyAutoContinuations+1)
	}
}

// TestRunTurnErrorsWhenMaxIterationsReachedBeforeFinalAssistant verifies the behavior covered
// by run turn errors when max iterations reached before final assistant.
func TestRunTurnErrorsWhenMaxIterationsReachedBeforeFinalAssistant(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"read_file","input":{"path":"README.md"}}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	rt := New(session.New(),
		newConversationTestClient(t, server.URL),
		WithToolExecutor(fakeToolExecutor{output: "readme contents"}),
		WithAllowedTools([]string{"read_file"}),
		WithMaxIterations(1),
	)

	_, err := rt.RunTurn(context.Background(), "read then finish")
	if err == nil || !strings.Contains(err.Error(), "maximum assistant/tool iterations") {
		t.Fatalf("RunTurn err = %v, want max iterations error", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("request count = %d, want one capped iteration", got)
	}
}

func TestRunTurnAllowsModelToStopAfterZeroMatchSearch(t *testing.T) {
	var requests atomic.Int32
	var secondRequest map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch requests.Add(1) {
		case 1:
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_search","name":"grep_search","input":{"pattern":"doesNotExist","glob":"**/*.go"}}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_stop"}`,
			)
		default:
			if err := json.NewDecoder(r.Body).Decode(&secondRequest); err != nil {
				t.Fatalf("decode second request: %v", err)
			}
			choice := secondRequest["tool_choice"].(map[string]interface{})
			if choice["type"] != "auto" {
				t.Fatalf("second request tool_choice = %#v, want auto", choice)
			}
			messages := secondRequest["messages"].([]interface{})
			wireText := providerRequestMessagesText(messages)
			if strings.Contains(wireText, "different search strategy") {
				t.Fatalf("second request should not include forced zero-match recovery prompt:\n%s", wireText)
			}
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_2","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":4}}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"No matches found; I can proceed from that result."}}`,
				`{"type":"message_stop"}`,
			)
		}
	}))
	defer server.Close()

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	sess := session.New().WithWorkspaceRoot(root)
	rt := New(sess,
		newConversationTestClient(t, server.URL),
		WithToolExecutor(NewToolExecutor(root)),
		WithAllowedTools([]string{"grep_search"}),
		WithMaxIterations(3),
	)

	summary, err := rt.RunTurn(context.Background(), "find missing symbol")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("request count = %d; want tool request and model decision", got)
	}
	if len(summary.ToolResults) != 1 {
		t.Fatalf("tool results = %d; want zero-match search result", len(summary.ToolResults))
	}
	blocks := summary.ToolResults[0].ToolResults()
	if len(blocks) != 1 || !strings.Contains(blocks[0].Output, "No matches found") {
		t.Fatalf("zero-match search output missing guidance: %+v", blocks)
	}
	if got := summary.AssistantMessages[len(summary.AssistantMessages)-1].TextContent(); !strings.Contains(got, "No matches found") {
		t.Fatalf("final assistant text = %q, want model stop after zero-match result", got)
	}
}

func TestRunTurnAllowsModelToContinueWithAlternateSearchAfterZeroMatches(t *testing.T) {
	var requests atomic.Int32
	var secondRequest map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("request path = %q, want /v1/chat/completions", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		switch requests.Add(1) {
		case 1:
			fmt.Fprint(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_search_1","function":{"name":"grep_search","arguments":"{\\\"pattern\\\":\\\"doesNotExist\\\",\\\"glob\\\":\\\"**/*.go\\\"}"}}]},"finish_reason":"tool_calls"}]}`+"\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		case 2:
			if err := json.NewDecoder(r.Body).Decode(&secondRequest); err != nil {
				t.Fatalf("decode second request: %v", err)
			}
			if choice, ok := secondRequest["tool_choice"]; ok && choice != "auto" {
				t.Fatalf("second request tool_choice = %#v, want auto or omitted for prompt-based tools", choice)
			}
			messages := secondRequest["messages"].([]interface{})
			if wireText := providerRequestMessagesText(messages); strings.Contains(wireText, "different search strategy") {
				t.Fatalf("second request should not include forced zero-match recovery prompt:\n%s", wireText)
			}
			fmt.Fprint(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_search_2","function":{"name":"grep_search","arguments":"{\\\"pattern\\\":\\\"relatedSymbol\\\",\\\"glob\\\":\\\"**/*.go\\\",\\\"output_mode\\\":\\\"content\\\"}"}}]},"finish_reason":"tool_calls"}]}`+"\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		default:
			fmt.Fprint(w, `data: {"choices":[{"delta":{"role":"assistant","content":"Found the related implementation."},"finish_reason":"stop"}]}`+"\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		}
	}))
	defer server.Close()

	rt := New(session.New(),
		newOpenAICompatibleChatConversationTestClient(t, server.URL+"/v1"),
		WithToolExecutor(&sequenceToolExecutor{outputs: []string{
			`{"mode":"files_with_matches","numFiles":0,"numMatches":0,"numLines":0,"note":"No matches found."}`,
			`{"mode":"content","content":"src/main.go:10: func relatedSymbol() {}","numFiles":1,"numMatches":1,"numLines":1}`,
		}}),
		WithAllowedTools([]string{"grep_search"}),
		WithMaxIterations(4),
	)

	summary, err := rt.RunTurn(context.Background(), "find missing symbol")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if got := requests.Load(); got != 3 {
		t.Fatalf("request count = %d; want initial search, alternate search, final", got)
	}
	if len(summary.ToolResults) != 2 {
		t.Fatalf("tool results = %d; want zero-match and alternate search result", len(summary.ToolResults))
	}
	if got := summary.AssistantMessages[len(summary.AssistantMessages)-1].TextContent(); got != "Found the related implementation." {
		t.Fatalf("final assistant text = %q", got)
	}
}

// TestRunTurnMarksFailedShellToolResultAndAsksAssistantToRepair verifies the behavior covered
// by run turn marks failed shell tool result and asks assistant to repair.
func TestRunTurnMarksFailedShellToolResultAndAsksAssistantToRepair(t *testing.T) {
	var requests atomic.Int32
	var secondRequestBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch requests.Add(1) {
		case 1:
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_fail","name":"bash","input":{"command":"printf 'stdout-line\\n'; printf 'stderr-line\\n' >&2; exit 7"}}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_stop"}`,
			)
		default:
			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("read second request body: %v", err)
			}
			secondRequestBody = string(data)
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_2","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":7,"output_tokens":0}}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"I saw the failure and fixed the command."}}`,
				`{"type":"message_stop"}`,
			)
		}
	}))
	defer server.Close()

	sess := session.New().WithWorkspaceRoot(t.TempDir())
	rt := New(sess, newConversationTestClient(t, server.URL), WithToolExecutor(NewToolExecutor(sess.WorkspaceRoot())), WithMaxIterations(3))

	summary, err := rt.RunTurn(context.Background(), "run the command")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("request count = %d; want 2", got)
	}
	if summary.Iterations != 2 {
		t.Fatalf("iterations = %d; want failed tool iteration + repair assistant iteration", summary.Iterations)
	}
	if len(summary.ToolResults) != 1 {
		t.Fatalf("tool results = %d; want 1", len(summary.ToolResults))
	}
	resultBlocks := summary.ToolResults[0].ToolResults()
	if len(resultBlocks) != 1 || !resultBlocks[0].IsError {
		t.Fatalf("tool result should be marked error: %+v", resultBlocks)
	}
	for _, want := range []string{
		"Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.",
		"stdout-line",
		"stderr-line",
		"exit_code:7",
		"bash command failed with exit_code:7",
	} {
		if !strings.Contains(resultBlocks[0].Output, want) {
			t.Fatalf("tool result output missing %q:\n%s", want, resultBlocks[0].Output)
		}
		if !strings.Contains(secondRequestBody, want) {
			t.Fatalf("second provider request missing %q:\n%s", want, secondRequestBody)
		}
	}
	if !strings.Contains(secondRequestBody, `"is_error":true`) {
		t.Fatalf("second provider request should mark failed tool result as is_error:\n%s", secondRequestBody)
	}
	if got := summary.AssistantMessages[len(summary.AssistantMessages)-1].TextContent(); !strings.Contains(got, "fixed") {
		t.Fatalf("final assistant text = %q; want repair response", got)
	}
}

// TestRunTurnCompactsLargeToolResultBeforeNextProviderRequest verifies the behavior covered by
// run turn compacts large tool result before next provider request.
func TestRunTurnCompactsLargeToolResultBeforeNextProviderRequest(t *testing.T) {
	largeOutput := strings.Repeat("head-", 18000) + "MIDDLE_SENTINEL_SHOULD_NOT_REPEAT" + strings.Repeat("tail-", 18000)
	var requests atomic.Int32
	var secondRequestBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch requests.Add(1) {
		case 1:
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_large","name":"read_file","input":{"path":"big.txt"}}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_stop"}`,
			)
		default:
			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("read second request body: %v", err)
			}
			secondRequestBody = string(data)
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_2","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":7,"output_tokens":0}}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"done"}}`,
				`{"type":"message_stop"}`,
			)
		}
	}))
	defer server.Close()

	sess := session.New()
	sink := NewMemoryTelemetrySink()
	tracer := NewSessionTracer(sess.SessionID, sink)
	rt := New(sess, newConversationTestClient(t, server.URL),
		WithToolExecutor(fakeToolExecutor{output: largeOutput}),
		WithAllowedTools([]string{"read_file"}),
		WithMaxIterations(3),
		WithSessionTracer(tracer),
	)
	var streamedToolOutput string
	summary, err := rt.RunTurn(context.Background(), "read big file", WithStreamCallback(func(event types.AssistantEvent) {
		if event.Type == types.EventToolResult {
			streamedToolOutput = event.ToolOutput
		}
	}))
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if !strings.Contains(streamedToolOutput, "MIDDLE_SENTINEL_SHOULD_NOT_REPEAT") {
		t.Fatal("streamed tool output should remain full for the TUI")
	}
	if !strings.Contains(summary.ToolResults[0].ToolResults()[0].Output, "MIDDLE_SENTINEL_SHOULD_NOT_REPEAT") {
		t.Fatal("turn summary should keep the full tool result")
	}
	if strings.Contains(secondRequestBody, "MIDDLE_SENTINEL_SHOULD_NOT_REPEAT") {
		t.Fatal("second provider request repeated omitted middle of oversized tool output")
	}
	if !strings.Contains(secondRequestBody, "tool output compacted for provider context") {
		t.Fatalf("second provider request missing compaction marker: %s", secondRequestBody)
	}
	if strings.Contains(sess.Messages[2].ToolResults()[0].Output, "MIDDLE_SENTINEL_SHOULD_NOT_REPEAT") {
		t.Fatal("persisted session should store compacted provider-facing tool output")
	}
	record := findSessionTraceRecord(sink.Events(), "tool_result_context")
	if record == nil {
		t.Fatal("missing tool_result_context trace")
	}
	if got := record.Attributes["tool_name"]; got != "read_file" {
		t.Fatalf("tool_result_context tool_name = %v, want read_file", got)
	}
	if got := record.Attributes["compacted"]; got != true {
		t.Fatalf("tool_result_context compacted = %v, want true", got)
	}
	if got := record.Attributes["saved_output_tokens"]; got == nil || got == 0 {
		t.Fatalf("tool_result_context saved_output_tokens = %v, want nonzero", got)
	}
	roundRecord := findTraceFeatureAction(sink.Events(), "turn_loop", "tool_results_appended")
	if roundRecord == nil {
		t.Fatal("missing tool_results_appended trace")
	}
	if got := roundRecord.Attributes["tool_context_pressure_tool"]; got != "read_file" {
		t.Fatalf("tool_context_pressure_tool = %v, want read_file", got)
	}
	if got := roundRecord.Attributes["tool_context_compacted_results"]; got != 1 {
		t.Fatalf("tool_context_compacted_results = %v, want 1", got)
	}
	if got := roundRecord.Attributes["tool_context_saved_output_tokens"]; got == nil || got == 0 {
		t.Fatalf("tool_context_saved_output_tokens = %v, want nonzero", got)
	}
}

func TestRunTurnCompactsPersistedAssistantToolInputAfterExecution(t *testing.T) {
	largeContent := strings.Repeat("head-", 5000) + "MIDDLE_SENTINEL_SHOULD_WRITE" + strings.Repeat("tail-", 5000)
	toolInput := fmt.Sprintf(`{"path":"large.txt","content":%q}`, largeContent)
	var requests atomic.Int32
	var secondRequestBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch requests.Add(1) {
		case 1:
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
				fmt.Sprintf(`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_write","name":"write_file","input":%s}}`, toolInput),
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_stop"}`,
			)
		default:
			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("read second request body: %v", err)
			}
			secondRequestBody = string(data)
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_2","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":7,"output_tokens":0}}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"done"}}`,
				`{"type":"message_stop"}`,
			)
		}
	}))
	defer server.Close()

	baseDir := t.TempDir()
	sess := session.New()
	rt := New(sess, newConversationTestClient(t, server.URL),
		WithToolExecutor(NewToolExecutor(baseDir)),
		WithAllowedTools([]string{"write_file"}),
		WithMaxIterations(3),
	)
	summary, err := rt.RunTurn(context.Background(), "write a big file")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	written, err := os.ReadFile(filepath.Join(baseDir, "large.txt"))
	if err != nil {
		t.Fatalf("read written file: %v", err)
	}
	if string(written) != largeContent {
		t.Fatal("write_file should execute with the full original content")
	}
	summaryInput := summary.AssistantMessages[0].ToolUses()[0].ToolInput
	if !strings.Contains(summaryInput, "MIDDLE_SENTINEL_SHOULD_WRITE") || strings.Contains(summaryInput, "_compacted_for_session_history") {
		t.Fatal("turn summary should keep the full assistant tool input")
	}
	if len(sess.Messages) < 2 {
		t.Fatalf("session messages = %d, want assistant message persisted", len(sess.Messages))
	}
	persistedInput := sess.Messages[1].ToolUses()[0].ToolInput
	if !strings.Contains(persistedInput, "_compacted_for_session_history") || !strings.Contains(persistedInput, "tool input compacted for session history") {
		t.Fatalf("persisted tool input missing session compaction marker: %s", persistedInput[:min(len(persistedInput), 500)])
	}
	if strings.Contains(persistedInput, "MIDDLE_SENTINEL_SHOULD_WRITE") {
		t.Fatal("persisted tool input should omit the middle of oversized content")
	}
	if len(persistedInput) >= len(toolInput) {
		t.Fatalf("persisted tool input length = %d, want less than %d", len(persistedInput), len(toolInput))
	}
	if strings.Contains(secondRequestBody, "MIDDLE_SENTINEL_SHOULD_WRITE") {
		t.Fatal("second provider request should not replay the middle of oversized write_file input")
	}
}

// TestRunTurnTodoWritePersistsInputFromContentBlockStart verifies the behavior covered by run
// turn todo write persists input from content block start.
func TestRunTurnTodoWritePersistsInputFromContentBlockStart(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch requests.Add(1) {
		case 1:
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_todo","name":"todo_write","input":{"todos":[{"content":"Display todos in TUI","activeForm":"Displaying todos in TUI","status":"in_progress"},{"content":"Persist todo store","active_form":"Persisting todo store","status":"pending"}]}}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_stop"}`,
			)
		default:
			writeSSE(t, w,
				`{"type":"message_start","message":{"id":"msg_2","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":7,"output_tokens":0}}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"done"}}`,
				`{"type":"message_stop"}`,
			)
		}
	}))
	defer server.Close()

	baseDir := t.TempDir()
	t.Setenv(runtimeBadgerPathEnv, filepath.Join(t.TempDir(), "badger"))
	sess := session.New().WithWorkspaceRoot(baseDir)
	rt := New(sess, newConversationTestClient(t, server.URL), WithToolExecutor(NewToolExecutor(baseDir)), WithMaxIterations(3))
	var streamedToolResults []types.AssistantEvent

	summary, err := rt.RunTurn(context.Background(), "update todos", WithStreamCallback(func(event types.AssistantEvent) {
		if event.Type == types.EventToolResult {
			streamedToolResults = append(streamedToolResults, event)
		}
	}))
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if len(summary.ToolResults) != 1 {
		t.Fatalf("tool results = %d, want 1", len(summary.ToolResults))
	}
	if len(streamedToolResults) != 1 || !strings.Contains(streamedToolResults[0].ToolOutput, `"newTodos"`) {
		t.Fatalf("streamed todo result missing formatted output: %+v", streamedToolResults)
	}

	store, err := kvstore.Open(os.Getenv(runtimeBadgerPathEnv))
	if err != nil {
		t.Fatalf("open test kvstore: %v", err)
	}
	defer store.Close()
	data, found, err := store.Get(kvstore.SessionTodosNamespace(baseDir), kvstore.SessionTodoKey(sess.SessionID))
	if err != nil || !found {
		t.Fatalf("expected persisted todo store in badger found=%v err=%v", found, err)
	}
	if !strings.Contains(string(data), "Display todos in TUI") || !strings.Contains(string(data), "Persist todo store") {
		t.Fatalf("persisted todo store missing expected todos: %s", data)
	}
}

// TestConversationRuntimeDefaultMaxIterationsIsMaximum verifies the behavior covered by
// conversation runtime default max iterations is maximum.
func TestConversationRuntimeDefaultMaxIterationsIsMaximum(t *testing.T) {
	sess := session.New()
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"))
	if rt.maxIterations != DefaultMaxIterations() {
		t.Fatalf("maxIterations = %d, want %d", rt.maxIterations, DefaultMaxIterations())
	}

	rt = New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithMaxIterations(0))
	if rt.maxIterations != DefaultMaxIterations() {
		t.Fatalf("zero maxIterations = %d, want %d", rt.maxIterations, DefaultMaxIterations())
	}
}

// TestConversationRuntimeAutoCompactionThresholdOption verifies the behavior covered by
// conversation runtime auto compaction threshold option.
func TestConversationRuntimeAutoCompactionThresholdOption(t *testing.T) {
	rt := New(session.New(), newConversationTestClient(t, "http://127.0.0.1"), WithAutoCompactionThreshold(42))
	if rt.autoCompactionThreshold != 42 {
		t.Fatalf("autoCompactionThreshold = %d, want 42", rt.autoCompactionThreshold)
	}

	rt = New(session.New(), newConversationTestClient(t, "http://127.0.0.1"), WithAutoCompactionThreshold(0))
	if rt.autoCompactionThreshold != DefaultAutoCompactionThreshold() {
		t.Fatalf("zero autoCompactionThreshold = %d, want %d", rt.autoCompactionThreshold, DefaultAutoCompactionThreshold())
	}

	rt.SetAutoCompactionThreshold(UnlimitedAutoCompactionThreshold)
	if got := rt.AutoCompactionThreshold(); got != UnlimitedAutoCompactionThreshold {
		t.Fatalf("AutoCompactionThreshold = %d, want %d", got, UnlimitedAutoCompactionThreshold)
	}

	rt.SetAutoCompactionThreshold(0)
	if got := rt.AutoCompactionThreshold(); got != DefaultAutoCompactionThreshold() {
		t.Fatalf("zero SetAutoCompactionThreshold = %d, want %d", got, DefaultAutoCompactionThreshold())
	}
}

// TestMaybePreflightCompactionCompactsBeforeRequest verifies the behavior covered by maybe
// preflight compaction compacts before request.
func TestMaybePreflightCompactionCompactsBeforeRequest(t *testing.T) {
	sess := session.New()
	appendCompactableConversation(sess, 10)
	before := len(sess.Messages)

	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithAutoCompactionThreshold(50))
	if shouldBreak := rt.maybePreflightCompaction(context.Background()); shouldBreak {
		t.Fatal("maybePreflightCompaction returned break=true for compactable session")
	}
	if len(sess.Messages) >= before {
		t.Fatalf("message count = %d, want fewer than %d after compaction", len(sess.Messages), before)
	}
	if sess.Compaction == nil || sess.Compaction.RemovedMessageCount == 0 {
		t.Fatalf("session compaction metadata missing after preflight compaction: %#v", sess.Compaction)
	}
}

// TestMaybePreflightCompactionProtectsProviderWindowWhenThresholdUnlimited verifies the
// behavior covered by maybe preflight compaction protects provider window when threshold
// unlimited.
func TestMaybePreflightCompactionProtectsProviderWindowWhenThresholdUnlimited(t *testing.T) {
	sess := session.New()
	body := strings.Repeat("provider window pressure compactable history ", 8000)
	for i := 0; i < 8; i++ {
		_ = sess.PushUserText(fmt.Sprintf("old context %d %s", i, body))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old answer %d %s", i, body))}))
	}
	before := len(sess.Messages)

	model := "qwopus3.6-27b-v1-preview"
	provider := config.ProviderOpenAI.String()
	baseURL := "http://127.0.0.1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}
	rt := New(sess, client, WithAutoCompactionThreshold(UnlimitedAutoCompactionThreshold))
	if threshold := rt.effectiveAutoCompactionThreshold(); threshold <= 0 || rt.EstimatedTokens() < threshold {
		t.Fatalf("test setup did not exceed provider safety threshold: estimated=%d threshold=%d", rt.EstimatedTokens(), threshold)
	}

	if shouldBreak := rt.maybePreflightCompaction(context.Background()); shouldBreak {
		t.Fatal("maybePreflightCompaction returned break=true for provider-window compaction")
	}
	if len(sess.Messages) >= before {
		t.Fatalf("message count = %d, want fewer than %d after provider-window compaction", len(sess.Messages), before)
	}
	if sess.Compaction == nil || sess.Compaction.RemovedMessageCount == 0 {
		t.Fatalf("session compaction metadata missing after provider-window compaction: %#v", sess.Compaction)
	}
}

// TestProviderContextEstimatedTokensUsesProviderProjection verifies the behavior covered by
// provider context estimated tokens uses provider projection.
func TestProviderContextEstimatedTokensUsesProviderProjection(t *testing.T) {
	sess := session.New()
	largeOutput := strings.Repeat("large tool output line\n", 80_000)
	_ = sess.PushMessage(types.NewToolResult("toolu_big", "grep_search", largeOutput, false))
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"))

	stored := rt.EstimatedTokens()
	projected := rt.ProviderContextEstimatedTokens()
	if projected <= 0 {
		t.Fatalf("projected tokens = %d, want > 0", projected)
	}
	if projected >= stored {
		t.Fatalf("provider context estimate should use compacted projection, stored=%d projected=%d", stored, projected)
	}
}

// TestProviderContextEstimatedTokensForInputProjectsPendingInput verifies pending composer
// input is estimated after provider-context projection, not added raw on top of an already
// projected transcript.
func TestProviderContextEstimatedTokensForInputProjectsPendingInput(t *testing.T) {
	sess := session.New()
	body := strings.Repeat("provider preview context pressure ", 3000)
	for i := 0; i < 12; i++ {
		_ = sess.PushUserText(fmt.Sprintf("old request %d %s", i, body))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{
			types.NewTextBlock(fmt.Sprintf("old answer %d %s", i, body)),
		}))
	}
	before := sess.MessageCount()
	rt := New(
		sess,
		newConversationTestClientWithCompactWindow(t, "http://127.0.0.1", 64_000),
	)

	got := rt.ProviderContextEstimatedTokensForInput("latest composer request")
	threshold := rt.providerWindowCompactionThreshold()
	if got > threshold {
		t.Fatalf("preview provider estimate = %d, want <= provider threshold %d", got, threshold)
	}
	if sess.MessageCount() != before {
		t.Fatalf("preview estimate mutated session messages: got %d want %d", sess.MessageCount(), before)
	}
}

func TestTokenAttributionForMessagesBreaksDownRolesBlocksAndTools(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText(strings.Repeat("u", 80)),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_1", "write_file", `{"content":"`+strings.Repeat("x", 400)+`"}`)}),
		types.NewToolResult("toolu_1", "write_file", strings.Repeat("result", 200), false),
	}
	attribution := tokenAttributionForMessages(messages, providerContextTestEstimate(messages))

	if attribution.TotalTokens <= 0 {
		t.Fatalf("TotalTokens = %d, want > 0", attribution.TotalTokens)
	}
	if attribution.ByRole[string(types.MessageRoleUser)] <= 0 || attribution.ByRole[string(types.MessageRoleAssistant)] <= 0 || attribution.ByRole[string(types.MessageRoleTool)] <= 0 {
		t.Fatalf("missing role attribution: %#v", attribution.ByRole)
	}
	if attribution.ByBlockType["text"] <= 0 || attribution.ByBlockType["tool_use"] <= 0 || attribution.ByBlockType["tool_result"] <= 0 {
		t.Fatalf("missing block attribution: %#v", attribution.ByBlockType)
	}
	if attribution.ToolUseTokensByTool["write_file"] <= 0 || attribution.ToolResultTokensByTool["write_file"] <= 0 {
		t.Fatalf("missing tool attribution: uses=%#v results=%#v", attribution.ToolUseTokensByTool, attribution.ToolResultTokensByTool)
	}
	if len(attribution.TopBlocks) == 0 || len(attribution.TopBlocks) > maxTokenAttributionTopBlocks {
		t.Fatalf("top blocks length = %d", len(attribution.TopBlocks))
	}
	if attribution.TopBlocks[0].Tokens < attribution.TopBlocks[len(attribution.TopBlocks)-1].Tokens {
		t.Fatalf("top blocks are not sorted descending: %#v", attribution.TopBlocks)
	}
}

// TestRunTurnContinuesAfterRelevanceCompactedContextCannotShrinkFurther verifies the behavior
// covered by run turn continues after relevance compacted context cannot shrink further.
func TestRunTurnContinuesAfterRelevanceCompactedContextCannotShrinkFurther(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":0,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"continuing task"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New().WithWorkspaceRoot(t.TempDir())
	appendCompactableConversation(sess, 6)
	result, err := session.CompactSession(sess, session.CompactionConfig{
		PreserveRecentMessages: 3,
		MaxEstimatedTokens:     0,
		Reason:                 string(ContextCompactionRelevance),
		CurrentTask:            "continue compacted task",
	})
	if err != nil {
		t.Fatalf("CompactSession: %v", err)
	}
	if result.RemovedMessageCount == 0 || sess.Compaction == nil {
		t.Fatalf("expected prepared compacted session, result=%+v compaction=%+v", result, sess.Compaction)
	}

	rt := New(sess, newConversationTestClient(t, server.URL),
		WithToolExecutor(NewToolExecutor(sess.WorkspaceRoot())),
		WithAutoCompactionThreshold(1),
	)
	summary, err := rt.RunTurn(context.Background(), "continue the compacted task")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if requests.Load() != 1 {
		t.Fatalf("provider requests = %d, want 1; relevance-compacted context must not stop the turn", requests.Load())
	}
	if len(summary.AssistantMessages) != 1 || summary.AssistantMessages[0].TextContent() != "continuing task" {
		t.Fatalf("assistant messages = %+v, want continuing task", summary.AssistantMessages)
	}
}

// TestRunTurnContinuesWhenCompactionHealthProbeFails verifies the behavior covered by run turn
// continues when compaction health probe fails.
func TestRunTurnContinuesWhenCompactionHealthProbeFails(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":0,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"still running"}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock("previous compacted answer")}))
	sess.RecordCompaction("summary", 3)
	rt := New(sess, newConversationTestClient(t, server.URL),
		WithToolExecutor(fakeToolExecutor{err: fmt.Errorf("glob unavailable")}),
	)

	summary, err := rt.RunTurn(context.Background(), "continue after compaction")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if requests.Load() != 1 {
		t.Fatalf("provider requests = %d, want 1; health probe failure must not stop the turn", requests.Load())
	}
	if len(summary.AssistantMessages) != 1 || summary.AssistantMessages[0].TextContent() != "still running" {
		t.Fatalf("assistant messages = %+v, want still running", summary.AssistantMessages)
	}
}

// TestMaybePostTurnCompactionRecordsSingleAutoEvent verifies the behavior covered by maybe
// post turn compaction records single auto event.
func TestMaybePostTurnCompactionRecordsSingleAutoEvent(t *testing.T) {
	sess := session.New()
	appendCompactableConversation(sess, 10)
	before := len(sess.Messages)

	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithAutoCompactionThreshold(50))
	rt.cumulativeUsage = types.CumulativeUsage{InputTokens: 50, TotalTokens: 50, TurnCount: 1}

	event := rt.maybePostTurnCompaction()
	if event == nil {
		t.Fatal("maybePostTurnCompaction returned nil, want auto compaction event")
	}
	if event.RemovedMessageCount == 0 {
		t.Fatalf("removed message count = %d, want > 0", event.RemovedMessageCount)
	}
	if len(sess.Messages) >= before {
		t.Fatalf("message count = %d, want fewer than %d after compaction", len(sess.Messages), before)
	}
	if sess.Compaction == nil {
		t.Fatal("session compaction metadata missing")
	}
	if sess.Compaction.Count != 1 {
		t.Fatalf("compaction count = %d, want exactly 1 record", sess.Compaction.Count)
	}
	if sess.Compaction.RemovedMessageCount != event.RemovedMessageCount {
		t.Fatalf("metadata removed = %d, event removed = %d", sess.Compaction.RemovedMessageCount, event.RemovedMessageCount)
	}
}

// TestMaybePostTurnCompactionBelowThresholdNoops verifies the behavior covered by maybe post
// turn compaction below threshold noops.
func TestMaybePostTurnCompactionBelowThresholdNoops(t *testing.T) {
	sess := session.New()
	appendCompactableConversation(sess, 10)
	before := len(sess.Messages)

	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithAutoCompactionThreshold(1_000))
	rt.cumulativeUsage = types.CumulativeUsage{InputTokens: 999, TotalTokens: 999, TurnCount: 1}

	if event := rt.maybePostTurnCompaction(); event != nil {
		t.Fatalf("maybePostTurnCompaction event = %#v, want nil below threshold", event)
	}
	if len(sess.Messages) != before {
		t.Fatalf("message count changed below threshold: got %d, want %d", len(sess.Messages), before)
	}
	if sess.Compaction != nil {
		t.Fatalf("unexpected compaction metadata below threshold: %#v", sess.Compaction)
	}
}

// TestMaybeRelevanceCompactionCompactsUnrelatedOldContext verifies the behavior covered by
// maybe relevance compaction compacts unrelated old context.
func TestMaybeRelevanceCompactionCompactsUnrelatedOldContext(t *testing.T) {
	sess := session.New()
	oldBody := strings.Repeat("stripe checkout payment webhook invoice subscription billing ", 18)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("payment task %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("payment answer %d %s", i, oldBody))}))
	}
	recentBody := strings.Repeat("lsp typescript diagnostics language server hover symbols ", 4)
	for i := 0; i < relevanceCompactionPreserveRecentMessages/2; i++ {
		_ = sess.PushUserText(fmt.Sprintf("typescript recent %d %s", i, recentBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("typescript response %d %s", i, recentBody))}))
	}
	before := sess.MessageCount()
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"))

	if !rt.maybeRelevanceCompaction("continue the TypeScript LSP diagnostics and hover symbol work") {
		t.Fatal("expected relevance compaction for unrelated old payment context")
	}
	if sess.MessageCount() >= before {
		t.Fatalf("message count = %d, want less than %d", sess.MessageCount(), before)
	}
	if sess.Compaction == nil || sess.Compaction.RemovedMessageCount == 0 {
		t.Fatalf("missing compaction metadata: %#v", sess.Compaction)
	}
}

// TestMaybeRelevanceCompactionKeepsRelatedOldContext verifies the behavior covered by maybe
// relevance compaction keeps related old context.
func TestMaybeRelevanceCompactionKeepsRelatedOldContext(t *testing.T) {
	sess := session.New()
	body := strings.Repeat("typescript lsp diagnostics language server hover symbols ", 18)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("lsp task %d %s", i, body))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("lsp answer %d %s", i, body))}))
	}
	recentBody := strings.Repeat("typescript diagnostics hover ", 4)
	for i := 0; i < relevanceCompactionPreserveRecentMessages/2; i++ {
		_ = sess.PushUserText(fmt.Sprintf("recent lsp %d %s", i, recentBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("recent answer %d %s", i, recentBody))}))
	}
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"))

	if rt.maybeRelevanceCompaction("continue TypeScript LSP diagnostics hover symbol implementation") {
		t.Fatal("did not expect relevance compaction for related old context")
	}
	if sess.Compaction != nil {
		t.Fatalf("unexpected compaction metadata: %#v", sess.Compaction)
	}
}

// TestMaybeRelevanceCompactionUsesGraphTaskContext verifies the behavior covered by maybe
// relevance compaction uses graph task context.
func TestMaybeRelevanceCompactionUsesGraphTaskContext(t *testing.T) {
	sess := session.New()
	oldBody := strings.Repeat("service run main go handler orchestration graph symbol ", 18)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("old implementation %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old answer %d %s", i, oldBody))}))
	}
	recentBody := strings.Repeat("unrelated checkout payment webhook billing ", 4)
	for i := 0; i < relevanceCompactionPreserveRecentMessages/2; i++ {
		_ = sess.PushUserText(fmt.Sprintf("recent unrelated %d %s", i, recentBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("recent answer %d %s", i, recentBody))}))
	}
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithPromptContextProvider(staticPromptContextProvider{
		taskContext: "Knowledge graph task context\nMatched symbols:\n- Method Service.Run (main.go:5)\nGraph suggested reads:\n- main.go",
	}))

	if rt.maybeRelevanceCompaction("update Run behavior") {
		t.Fatal("graph task context should keep older related implementation context")
	}
	if sess.Compaction != nil {
		t.Fatalf("unexpected compaction metadata: %#v", sess.Compaction)
	}
}

// TestMaybeRelevanceCompactionDisabledForUnlimitedThreshold verifies the behavior covered by
// maybe relevance compaction disabled for unlimited threshold.
func TestMaybeRelevanceCompactionDisabledForUnlimitedThreshold(t *testing.T) {
	sess := session.New()
	oldBody := strings.Repeat("legacy payment checkout billing ", 18)
	for i := 0; i < 10; i++ {
		_ = sess.PushUserText(fmt.Sprintf("old %d %s", i, oldBody))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old answer %d %s", i, oldBody))}))
	}
	for i := 0; i < relevanceCompactionPreserveRecentMessages/2; i++ {
		_ = sess.PushUserText("recent lsp diagnostics")
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock("recent lsp diagnostics")}))
	}
	rt := New(sess, newConversationTestClient(t, "http://127.0.0.1"), WithAutoCompactionThreshold(UnlimitedAutoCompactionThreshold))

	if rt.maybeRelevanceCompaction("new task: improve TypeScript LSP diagnostics") {
		t.Fatal("relevance compaction should be disabled for unlimited threshold")
	}
}

// TestConversationRuntimeMaxTokensUsesProviderRouting verifies the behavior covered by
// conversation runtime max tokens uses provider routing.
func TestConversationRuntimeMaxTokensUsesProviderRouting(t *testing.T) {
	qwopus := "qwopus3.6-27b-v1-preview"
	provider := config.ProviderOpenAI.String()
	baseURL := "http://127.0.0.1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &qwopus,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}

	rt := New(session.New(), client)
	if rt.maxTokens != 16_000 {
		t.Fatalf("maxTokens = %d, want 16000 for qwopus", rt.maxTokens)
	}
}

// TestConversationRuntimeMaxTokensUnknownModelUsesProviderFallback verifies the behavior
// covered by conversation runtime max tokens unknown model uses provider fallback.
func TestConversationRuntimeMaxTokensUnknownModelUsesProviderFallback(t *testing.T) {
	model := "custom-openai-model"
	provider := config.ProviderOpenAI.String()
	baseURL := "http://127.0.0.1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}

	rt := New(session.New(), client)
	if rt.maxTokens != int(api.MaxTokensForModel(model)) {
		t.Fatalf("maxTokens = %d, want provider fallback %d", rt.maxTokens, api.MaxTokensForModel(model))
	}
}

func TestConversationRuntimeMaxTokensClampedToCompactContextWindow(t *testing.T) {
	model := "claude-sonnet-4-20250514"
	provider := config.ProviderAnthropic.String()
	baseURL := "http://127.0.0.1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
			Models: map[string]config.ModelRegistryEntryConfig{
				model: {
					Model:                model,
					Provider:             provider,
					ContextWindow:        200_000,
					CompactContextWindow: 64_000,
				},
			},
		},
	}
	client, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("api.NewClient: %v", err)
	}

	rt := New(session.New(), client)
	if rt.maxTokens != 28_800 {
		t.Fatalf("maxTokens = %d, want compact-window-safe 28800", rt.maxTokens)
	}
	threshold := rt.providerWindowCompactionThreshold()
	if threshold <= 0 {
		t.Fatalf("providerWindowCompactionThreshold = %d, want positive", threshold)
	}
	if total := threshold + rt.maxTokens; total >= int(client.EffectiveContextWindow()) {
		t.Fatalf("threshold + maxTokens = %d, want below effective context window %d", total, client.EffectiveContextWindow())
	}
}

func TestClampMaxOutputTokensForSmallContextWindow(t *testing.T) {
	if got := clampMaxOutputTokensForContextWindow(64_000, 8_192); got != 2_096 {
		t.Fatalf("clamped small-window maxTokens = %d, want 2096", got)
	}
	if got := clampMaxOutputTokensForContextWindow(16_000, 256_000); got != 16_000 {
		t.Fatalf("large-window maxTokens = %d, want unchanged 16000", got)
	}
}

func TestProviderRequestOverheadTokensCountsSystemAndTools(t *testing.T) {
	description := strings.Repeat("tool schema overhead ", 200)
	overhead := providerRequestOverheadTokens(api.SendOptions{
		SystemPrompt: strings.Repeat("system overhead ", 200),
		Tools: []api.ToolDef{{
			Name:        "large_tool",
			Description: &description,
			InputSchema: json.RawMessage(
				`{"type":"object","properties":{"path":{"type":"string"}}}`,
			),
		}},
		ToolChoice:      &api.ToolChoice{Type: "auto"},
		ReasoningEffort: "medium",
	})
	if overhead <= 0 {
		t.Fatalf("provider request overhead = %d, want positive", overhead)
	}
	if providerRequestOverheadTokens(api.SendOptions{}) != 0 {
		t.Fatal("empty send options should have no overhead")
	}
}

// TestConversationRuntimeReconstructsCumulativeUsageFromSession verifies the behavior covered
// by conversation runtime reconstructs cumulative usage from session.
func TestConversationRuntimeReconstructsCumulativeUsageFromSession(t *testing.T) {
	sess := session.New()
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("first"),
		types.NewAssistantWithUsage(
			[]types.ContentBlock{types.NewTextBlock("first response")},
			&types.TokenUsage{InputTokens: 100, OutputTokens: 40, TotalTokens: 140},
		),
		types.NewUserText("second"),
		types.NewAssistantWithUsage(
			[]types.ContentBlock{types.NewTextBlock("second response")},
			&types.TokenUsage{InputTokens: 50, OutputTokens: 25},
		),
	}

	rt := New(sess, nil)
	cumulative := rt.CumulativeUsage()
	if cumulative.InputTokens != 150 {
		t.Fatalf("input tokens = %d, want 150", cumulative.InputTokens)
	}
	if cumulative.OutputTokens != 65 {
		t.Fatalf("output tokens = %d, want 65", cumulative.OutputTokens)
	}
	if cumulative.TotalTokens != 215 {
		t.Fatalf("total tokens = %d, want 215", cumulative.TotalTokens)
	}
	if cumulative.TurnCount != 2 {
		t.Fatalf("turn count = %d, want 2", cumulative.TurnCount)
	}
	if rt.UsageTracker().Turns() != 2 {
		t.Fatalf("tracker turns = %d, want 2", rt.UsageTracker().Turns())
	}
}

// appendCompactableConversation implements the append compactable conversation operation.
func appendCompactableConversation(sess *session.Session, pairs int) {
	body := strings.Repeat("compactable conversation history ", 20)
	for i := 0; i < pairs; i++ {
		_ = sess.PushUserText(fmt.Sprintf("user %d %s", i, body))
		_ = sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("assistant %d %s", i, body))}))
	}
}

type staticPromptContextProvider struct {
	branch      string
	status      string
	info        string
	taskContext string
}

// staticPromptContextProvider.GetGitBranch returns git branch for the
// staticPromptContextProvider receiver.
func (p staticPromptContextProvider) GetGitBranch() (string, error) {
	return p.branch, nil
}

// staticPromptContextProvider.GetGitStatus returns git status for the
// staticPromptContextProvider receiver.
func (p staticPromptContextProvider) GetGitStatus() (string, error) {
	return p.status, nil
}

// staticPromptContextProvider.GetFileTree returns file tree for the
// staticPromptContextProvider receiver.
func (p staticPromptContextProvider) GetFileTree(root string) (string, error) {
	return "", nil
}

// staticPromptContextProvider.GetRecentFiles returns recent files for the
// staticPromptContextProvider receiver.
func (p staticPromptContextProvider) GetRecentFiles(limit int) ([]string, error) {
	return nil, nil
}

// staticPromptContextProvider.GetWorkspaceInfo returns workspace info for the
// staticPromptContextProvider receiver.
func (p staticPromptContextProvider) GetWorkspaceInfo() (string, error) {
	return p.info, nil
}

// staticPromptContextProvider.GetTaskContext returns task context for the
// staticPromptContextProvider receiver.
func (p staticPromptContextProvider) GetTaskContext(query string) (string, error) {
	return p.taskContext, nil
}

type invalidatingPromptContextProvider struct {
	staticPromptContextProvider
	invalidations int32
}

// invalidatingPromptContextProvider.Invalidate implements the invalidate operation for the
// invalidatingPromptContextProvider receiver.
func (p *invalidatingPromptContextProvider) Invalidate() {
	atomic.AddInt32(&p.invalidations, 1)
}

type fakeToolExecutor struct {
	output string
	err    error
}

// fakeToolExecutor.Execute implements the execute operation for the fakeToolExecutor receiver.
func (e fakeToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	return e.output, e.err
}

type refreshingRuntimeDefinitionToolExecutor struct {
	fakeToolExecutor
	definitions [][]RuntimeToolDefinition
	index       atomic.Int32
}

func (e *refreshingRuntimeDefinitionToolExecutor) RuntimeToolDefinitions(ctx context.Context) ([]RuntimeToolDefinition, error) {
	i := int(e.index.Add(1)) - 1
	if i < 0 {
		i = 0
	}
	if i >= len(e.definitions) {
		i = len(e.definitions) - 1
	}
	if i < 0 {
		return nil, nil
	}
	return e.definitions[i], nil
}

type sequenceToolExecutor struct {
	outputs []string
	err     error
	index   atomic.Int32
}

func (e *sequenceToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	if e.err != nil {
		return "", e.err
	}
	i := int(e.index.Add(1)) - 1
	if i < 0 || i >= len(e.outputs) {
		return "", fmt.Errorf("unexpected tool execution %d for %s", i+1, toolName)
	}
	return e.outputs[i], nil
}

type blockingToolExecutor struct {
	started chan<- string
	release <-chan struct{}
}

// blockingToolExecutor.Execute implements the execute operation for the blockingToolExecutor receiver.
func (e blockingToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	select {
	case e.started <- toolName:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	select {
	case <-e.release:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	return "ok " + toolName, nil
}

type releaseByToolExecutor struct {
	started  chan<- string
	releases map[string]<-chan struct{}
}

// releaseByToolExecutor.Execute implements the execute operation for the releaseByToolExecutor
// receiver.
func (e releaseByToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	select {
	case e.started <- toolName:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if release := e.releases[toolName]; release != nil {
		select {
		case <-release:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return "ok " + toolName, nil
}

type failingToolDiagnosticsRecorder struct{}

// failingToolDiagnosticsRecorder.RecordToolFailure implements the record tool failure
// operation for the failingToolDiagnosticsRecorder receiver.
func (f failingToolDiagnosticsRecorder) RecordToolFailure(ToolErrorDiagnosticEvent) error {
	return fmt.Errorf("diagnostics write failed")
}

type staticHookRunner struct {
	pre *HookResult
}

// staticHookRunner.RunPreToolUse runs pre tool use for the staticHookRunner receiver.
func (h staticHookRunner) RunPreToolUse(toolName, input string, abortSignal *HookAbortSignal) *HookResult {
	if h.pre == nil {
		return &HookResult{}
	}
	return h.pre
}

// staticHookRunner.RunPostToolUse runs post tool use for the staticHookRunner receiver.
func (h staticHookRunner) RunPostToolUse(toolName, input, output string, abortSignal *HookAbortSignal) *HookResult {
	return &HookResult{}
}

// staticHookRunner.RunPostToolUseFailure runs post tool use failure for the staticHookRunner receiver.
func (h staticHookRunner) RunPostToolUseFailure(toolName, input, errorOutput string, abortSignal *HookAbortSignal) *HookResult {
	return &HookResult{}
}

// staticHookRunner.RunPreToolUseWithContext runs pre tool use with context for the
// staticHookRunner receiver.
func (h staticHookRunner) RunPreToolUseWithContext(toolName, input string, abortSignal *HookAbortSignal, reporter HookProgressReporter) *HookResult {
	return h.RunPreToolUse(toolName, input, abortSignal)
}

// staticHookRunner.RunPostToolUseWithContext runs post tool use with context for the
// staticHookRunner receiver.
func (h staticHookRunner) RunPostToolUseWithContext(toolName, input, output string, abortSignal *HookAbortSignal, reporter HookProgressReporter) *HookResult {
	return h.RunPostToolUse(toolName, input, output, abortSignal)
}

// staticHookRunner.RunPostToolUseFailureWithContext runs post tool use failure with context
// for the staticHookRunner receiver.
func (h staticHookRunner) RunPostToolUseFailureWithContext(toolName, input, errorOutput string, abortSignal *HookAbortSignal, reporter HookProgressReporter) *HookResult {
	return h.RunPostToolUseFailure(toolName, input, errorOutput, abortSignal)
}

// diagnosticsIssuesPath implements the diagnostics issues path operation.
func diagnosticsIssuesPath(root, sessionID string) string {
	return filepath.Join(root, ".tastecode", "doctor", sessionID, "issues.json")
}

// assertNoDiagnosticsSummary implements the assert no diagnostics summary operation.
func assertNoDiagnosticsSummary(t *testing.T, root, sessionID string) {
	t.Helper()
	path := diagnosticsIssuesPath(root, sessionID)
	if _, err := os.Stat(path); err == nil {
		t.Fatalf("diagnostics summary exists at %s", path)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat diagnostics summary: %v", err)
	}
}

// waitForToolStart implements the wait for tool start operation.
func waitForToolStart(t *testing.T, started <-chan string) {
	t.Helper()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for parallel tool start")
	}
}

// waitForToolResult implements the wait for tool result operation.
func waitForToolResult(t *testing.T, results <-chan string) string {
	t.Helper()
	select {
	case result := <-results:
		return result
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for streamed tool result")
		return ""
	}
}

// TestConversationRuntimeRecordsToolErrorDiagnostics verifies the behavior covered by
// conversation runtime records tool error diagnostics.
func TestConversationRuntimeRecordsToolErrorDiagnostics(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	sess := session.New().WithWorkspaceRoot(root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{
		WorkspaceRoot: root,
		SessionID:     sess.SessionID,
	})
	rt := New(sess, nil,
		WithToolExecutor(fakeToolExecutor{output: "partial output", err: fmt.Errorf("exit status 1")}),
		WithToolErrorDiagnostics(recorder),
	)

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		Type:      types.EventToolUse,
		ToolUseID: "toolu_diag",
		ToolName:  "bash",
		ToolInput: `{"command":"false"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool returned error: %v", err)
	}
	blocks := result.ToolResults()
	if len(blocks) != 1 || !blocks[0].IsError {
		t.Fatalf("expected model-visible tool error, got %#v", result)
	}

	issues := readToolDiagnosticsSummaryForTest(t, root, sess.SessionID)
	if issues.TotalEvents != 1 || len(issues.Issues) != 1 {
		t.Fatalf("unexpected diagnostics: %#v", issues)
	}
	if issues.Issues[0].ToolName != "bash" || issues.Issues[0].LatestOutput == "" {
		t.Fatalf("unexpected issue: %#v", issues.Issues[0])
	}
}

// TestConversationRuntimeDoesNotRecordSuccessfulToolDiagnostics verifies the behavior covered
// by conversation runtime does not record successful tool diagnostics.
func TestConversationRuntimeDoesNotRecordSuccessfulToolDiagnostics(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	sess := session.New().WithWorkspaceRoot(root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{WorkspaceRoot: root, SessionID: sess.SessionID})
	rt := New(sess, nil,
		WithToolExecutor(fakeToolExecutor{output: "ok"}),
		WithToolErrorDiagnostics(recorder),
	)

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "read_file",
		ToolInput: `{"path":"a.txt"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	if blocks := result.ToolResults(); len(blocks) != 1 || blocks[0].IsError {
		t.Fatalf("expected successful tool result, got %#v", result)
	}
	assertNoDiagnosticsSummary(t, root, sess.SessionID)
}

// TestConversationRuntimeDoesNotRecordPermissionDeniedDiagnostics verifies the behavior
// covered by conversation runtime does not record permission denied diagnostics.
func TestConversationRuntimeDoesNotRecordPermissionDeniedDiagnostics(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	sess := session.New().WithWorkspaceRoot(root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{WorkspaceRoot: root, SessionID: sess.SessionID})
	rt := New(sess, nil,
		WithPermissionPolicy(NewPermissionPolicy(PermissionReadOnly, nil, nil, nil)),
		WithToolExecutor(fakeToolExecutor{output: "should not run", err: fmt.Errorf("should not record")}),
		WithToolErrorDiagnostics(recorder),
	)

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "write_file",
		ToolInput: `{"path":"a.txt","content":"x"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	if blocks := result.ToolResults(); len(blocks) != 1 || !blocks[0].IsError {
		t.Fatalf("expected permission error tool result, got %#v", result)
	}
	assertNoDiagnosticsSummary(t, root, sess.SessionID)
}

// TestConversationRuntimeDoesNotRecordHookDeniedDiagnostics verifies the behavior covered by
// conversation runtime does not record hook denied diagnostics.
func TestConversationRuntimeDoesNotRecordHookDeniedDiagnostics(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	sess := session.New().WithWorkspaceRoot(root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{WorkspaceRoot: root, SessionID: sess.SessionID})
	rt := New(sess, nil,
		WithHookRunner(staticHookRunner{pre: &HookResult{Deny: true, Messages: []string{"blocked by hook"}}}),
		WithToolExecutor(fakeToolExecutor{output: "should not run", err: fmt.Errorf("should not record")}),
		WithToolErrorDiagnostics(recorder),
	)

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "bash",
		ToolInput: `{"command":"false"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	if blocks := result.ToolResults(); len(blocks) != 1 || !blocks[0].IsError {
		t.Fatalf("expected hook denied tool result, got %#v", result)
	}
	assertNoDiagnosticsSummary(t, root, sess.SessionID)
}

// TestConversationRuntimeDoesNotRecordAutoByTasteGateDiagnostics verifies the behavior covered
// by conversation runtime does not record AutoByTaste gate diagnostics.
func TestConversationRuntimeDoesNotRecordAutoByTasteGateDiagnostics(t *testing.T) {
	root := t.TempDir()
	sess := session.New().WithWorkspaceRoot(root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{WorkspaceRoot: root, SessionID: sess.SessionID})
	rt := New(sess, nil,
		WithPermissionPolicy(NewPermissionPolicy(PermissionReadOnly, nil, nil, nil)),
		WithToolExecutor(fakeToolExecutor{output: "should not run", err: fmt.Errorf("should not record")}),
		WithToolErrorDiagnostics(recorder),
	)
	rt.SetAutoByTastetate(NewBundledBrainstormingAutoByTastetate())

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "write_file",
		ToolInput: `{"path":"docs/AutoByTaste/plans/demo.md","content":"x"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	if blocks := result.ToolResults(); len(blocks) != 1 || !blocks[0].IsError {
		t.Fatalf("expected AutoByTaste gate tool result, got %#v", result)
	}
	assertNoDiagnosticsSummary(t, root, sess.SessionID)
}

// TestConversationRuntimeDiagnosticsFailureDoesNotChangeToolResult verifies the behavior
// covered by conversation runtime diagnostics failure does not change tool result.
func TestConversationRuntimeDiagnosticsFailureDoesNotChangeToolResult(t *testing.T) {
	rt := New(session.New(), nil,
		WithToolExecutor(fakeToolExecutor{output: "partial output", err: fmt.Errorf("exit status 1")}),
		WithToolErrorDiagnostics(failingToolDiagnosticsRecorder{}),
	)

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "bash",
		ToolInput: `{"command":"false"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	blocks := result.ToolResults()
	if len(blocks) != 1 || !blocks[0].IsError {
		t.Fatalf("expected failed tool result, got %#v", result)
	}
	if !strings.Contains(blocks[0].Output, "exit status 1") {
		t.Fatalf("tool output changed after diagnostics failure: %q", blocks[0].Output)
	}
}

// TestExecuteToolInvalidatesPromptContextAfterMutatingTool verifies the behavior covered by
// execute tool invalidates prompt context after mutating tool.
func TestExecuteToolInvalidatesPromptContextAfterMutatingTool(t *testing.T) {
	provider := &invalidatingPromptContextProvider{}
	rt := New(session.New(), nil,
		WithPromptContextProvider(provider),
		WithToolExecutor(fakeToolExecutor{output: "ok"}),
	)
	_, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "write_file",
		ToolInput: `{"path":"a.txt","content":"x"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	if got := atomic.LoadInt32(&provider.invalidations); got != 1 {
		t.Fatalf("expected one invalidation, got %d", got)
	}
}

// TestExecuteToolAllowsAutoByTasteImplementationToolInDangerFullAccess verifies the behavior
// covered by execute tool allows AutoByTaste implementation tool in danger full access.
func TestExecuteToolAllowsAutoByTasteImplementationToolInDangerFullAccess(t *testing.T) {
	rt := New(session.New(), nil,
		WithPermissionPolicy(NewPermissionPolicy(PermissionDangerFull, nil, nil, nil)),
		WithToolExecutor(fakeToolExecutor{output: "ok"}),
	)
	rt.SetAutoByTastetate(NewBundledBrainstormingAutoByTastetate())

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "write_file",
		ToolInput: `{"path":"internal/runtime/foo.go","content":"package runtime"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	blocks := result.ToolResults()
	if len(blocks) != 1 {
		t.Fatalf("tool result blocks = %d, want 1", len(blocks))
	}
	if blocks[0].IsError {
		t.Fatalf("tool result should be allowed in danger full access: %+v", blocks[0])
	}
}

// TestExecuteToolDoesNotInvalidatePromptContextAfterReadOnlyTool verifies the behavior covered
// by execute tool does not invalidate prompt context after read only tool.
func TestExecuteToolDoesNotInvalidatePromptContextAfterReadOnlyTool(t *testing.T) {
	provider := &invalidatingPromptContextProvider{}
	rt := New(session.New(), nil,
		WithPromptContextProvider(provider),
		WithToolExecutor(fakeToolExecutor{output: "ok"}),
	)
	_, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "read_file",
		ToolInput: `{"path":"a.txt"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	if got := atomic.LoadInt32(&provider.invalidations); got != 0 {
		t.Fatalf("expected no invalidation, got %d", got)
	}
}

// TestExecuteToolUsesRunsReadOnlyBatchInParallel verifies the behavior covered by execute tool
// uses runs read only batch in parallel.
func TestExecuteToolUsesRunsReadOnlyBatchInParallel(t *testing.T) {
	started := make(chan string, 2)
	release := make(chan struct{})
	rt := New(session.New(), nil,
		WithToolExecutor(blockingToolExecutor{started: started, release: release}),
		WithParallelismConfig(ParallelismConfig{Enabled: true, ToolReadParallelism: 2}),
	)

	done := make(chan []types.ConversationMessage, 1)
	errs := make(chan error, 1)
	go func() {
		results, err := rt.executeToolUses(context.Background(), []types.AssistantEvent{
			{Type: types.EventToolUse, ToolUseID: "tool-1", ToolName: "read_file", ToolInput: `{"path":"a.txt"}`},
			{Type: types.EventToolUse, ToolUseID: "tool-2", ToolName: "grep_search", ToolInput: `{"pattern":"x"}`},
		}, NewHookAbortSignal(), nil)
		if err != nil {
			errs <- err
			return
		}
		done <- results
	}()

	waitForToolStart(t, started)
	waitForToolStart(t, started)
	close(release)

	select {
	case err := <-errs:
		t.Fatalf("executeToolUses: %v", err)
	case results := <-done:
		if len(results) != 2 {
			t.Fatalf("results = %d, want 2", len(results))
		}
		if got := results[0].ToolResults()[0].ToolUseID; got != "tool-1" {
			t.Fatalf("first result ID = %q, want original order tool-1", got)
		}
		if got := results[1].ToolResults()[0].ToolUseID; got != "tool-2" {
			t.Fatalf("second result ID = %q, want original order tool-2", got)
		}
	case <-time.After(time.Second):
		t.Fatal("executeToolUses did not finish after release")
	}
}

func TestExecuteToolUsesDeduplicatesSameToolInputAcrossIDs(t *testing.T) {
	started := make(chan string, 2)
	release := make(chan struct{})
	rt := New(session.New(), nil,
		WithToolExecutor(blockingToolExecutor{started: started, release: release}),
	)

	var streamedToolUses []types.AssistantEvent
	done := make(chan []types.ConversationMessage, 1)
	errs := make(chan error, 1)
	go func() {
		results, err := rt.executeToolUses(context.Background(), []types.AssistantEvent{
			{Type: types.EventToolUse, ToolUseID: "call_a", ToolName: "bash", ToolInput: `{"command":"git status --short"}`},
			{Type: types.EventToolUse, ToolUseID: "call_b", ToolName: "bash", ToolInput: `{ "command" : "git status --short" }`},
		}, NewHookAbortSignal(), func(event types.AssistantEvent) {
			if event.Type == types.EventToolUse {
				streamedToolUses = append(streamedToolUses, event)
			}
		})
		if err != nil {
			errs <- err
			return
		}
		done <- results
	}()

	waitForToolStart(t, started)
	select {
	case extra := <-started:
		t.Fatalf("unexpected second executed tool start: %s", extra)
	default:
	}
	close(release)

	select {
	case err := <-errs:
		t.Fatalf("executeToolUses: %v", err)
	case results := <-done:
		if len(results) != 1 {
			t.Fatalf("results = %d, want one deduplicated tool result", len(results))
		}
		if got := results[0].ToolResults()[0].ToolUseID; got != "call_a" {
			t.Fatalf("result id = %q, want first duplicate id call_a", got)
		}
		if len(streamedToolUses) != 1 {
			t.Fatalf("streamed tool uses = %#v; want one start event", streamedToolUses)
		}
	case <-time.After(time.Second):
		t.Fatal("executeToolUses did not finish")
	}
}

// TestExecuteToolUsesStreamsParallelResultsAsTheyComplete verifies the behavior covered by
// execute tool uses streams parallel results as they complete.
func TestExecuteToolUsesStreamsParallelResultsAsTheyComplete(t *testing.T) {
	started := make(chan string, 2)
	readRelease := make(chan struct{})
	grepRelease := make(chan struct{})
	rt := New(session.New(), nil,
		WithToolExecutor(releaseByToolExecutor{
			started: started,
			releases: map[string]<-chan struct{}{
				"read_file":   readRelease,
				"grep_search": grepRelease,
			},
		}),
		WithParallelismConfig(ParallelismConfig{Enabled: true, ToolReadParallelism: 2}),
	)

	streamed := make(chan string, 2)
	done := make(chan []types.ConversationMessage, 1)
	errs := make(chan error, 1)
	go func() {
		results, err := rt.executeToolUses(context.Background(), []types.AssistantEvent{
			{Type: types.EventToolUse, ToolUseID: "tool-1", ToolName: "read_file", ToolInput: `{"path":"a.txt"}`},
			{Type: types.EventToolUse, ToolUseID: "tool-2", ToolName: "grep_search", ToolInput: `{"pattern":"x"}`},
		}, NewHookAbortSignal(), func(event types.AssistantEvent) {
			if event.Type == types.EventToolResult {
				streamed <- event.ToolUseID
			}
		})
		if err != nil {
			errs <- err
			return
		}
		done <- results
	}()

	waitForToolStart(t, started)
	waitForToolStart(t, started)
	close(grepRelease)
	if got := waitForToolResult(t, streamed); got != "tool-2" {
		t.Fatalf("first streamed result = %q, want completed grep result tool-2", got)
	}

	select {
	case <-done:
		t.Fatal("executeToolUses finished before slower parallel tool completed")
	default:
	}

	close(readRelease)
	if got := waitForToolResult(t, streamed); got != "tool-1" {
		t.Fatalf("second streamed result = %q, want slower read result tool-1", got)
	}

	select {
	case err := <-errs:
		t.Fatalf("executeToolUses: %v", err)
	case results := <-done:
		if len(results) != 2 {
			t.Fatalf("results = %d, want 2", len(results))
		}
		if got := results[0].ToolResults()[0].ToolUseID; got != "tool-1" {
			t.Fatalf("first result ID = %q, want original order tool-1", got)
		}
		if got := results[1].ToolResults()[0].ToolUseID; got != "tool-2" {
			t.Fatalf("second result ID = %q, want original order tool-2", got)
		}
	case <-time.After(time.Second):
		t.Fatal("executeToolUses did not finish after all releases")
	}
}

// TestMessagesForProviderContextCompactsWithoutMutatingSessionMessages verifies the behavior
// covered by messages for provider context compacts without mutating session messages.
func TestMessagesForProviderContextCompactsWithoutMutatingSessionMessages(t *testing.T) {
	longToolOutput := strings.Repeat("tool-line\n", defaultToolResultContextBudgetTokens*5)
	longUserText := "USER-HEAD\n" + strings.Repeat("user-middle\n", defaultTextContextBudgetTokens*5) + "\nUSER-TAIL"
	longToolInput := `{"path":"/tmp/large.txt","old_string":"` + strings.Repeat("OLD", writeToolInputContextBudgetTokens*3) + `","new_string":"` + strings.Repeat("NEW", writeToolInputContextBudgetTokens*3) + `"}`
	messages := []types.ConversationMessage{
		types.NewUserText(longUserText),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_1", "edit_file", longToolInput)}),
		types.NewToolResult("toolu_1", "grep_search", longToolOutput, false),
	}

	projected, changed := messagesForProviderContext(messages)
	if !changed {
		t.Fatal("messagesForProviderContext changed = false, want true")
	}
	if len(projected) != len(messages) {
		t.Fatalf("projected messages = %d, want %d", len(projected), len(messages))
	}
	if got := messages[0].Blocks[0].Text; got != longUserText {
		t.Fatal("original user text was mutated")
	}
	if got := messages[1].Blocks[0].ToolInput; got != longToolInput {
		t.Fatal("original tool input was mutated")
	}
	if got := messages[2].Blocks[0].Output; got != longToolOutput {
		t.Fatal("original tool output was mutated")
	}
	if got := projected[0].Blocks[0].Text; !strings.Contains(got, "[message text compacted for provider context]") || !strings.Contains(got, "USER-HEAD") || !strings.Contains(got, "USER-TAIL") {
		t.Fatalf("projected user text missing compaction markers/head/tail: %q", got[:min(len(got), 500)])
	}
	if got := projected[1].Blocks[0].ToolInput; !strings.Contains(got, "_compacted_for_provider_context") || !strings.Contains(got, "tool input compacted for provider context") {
		t.Fatalf("projected tool input missing compaction marker: %q", got[:min(len(got), 500)])
	}
	if got := projected[2].Blocks[0].Output; !strings.Contains(got, "[tool output compacted for provider context]") || !strings.Contains(got, "grep_search") {
		t.Fatalf("projected tool output missing compaction marker/tool: %q", got[:min(len(got), 500)])
	}
	if len(projected[0].Blocks[0].Text) >= len(longUserText) {
		t.Fatalf("projected user text length = %d, want less than %d", len(projected[0].Blocks[0].Text), len(longUserText))
	}
	if len(projected[1].Blocks[0].ToolInput) >= len(longToolInput) {
		t.Fatalf("projected tool input length = %d, want less than %d", len(projected[1].Blocks[0].ToolInput), len(longToolInput))
	}
	if len(projected[2].Blocks[0].Output) >= len(longToolOutput) {
		t.Fatalf("projected tool output length = %d, want less than %d", len(projected[2].Blocks[0].Output), len(longToolOutput))
	}
}

// TestMessagesForProviderContextReturnsOriginalWhenWithinBudget verifies the behavior covered
// by messages for provider context returns original when within budget.
func TestMessagesForProviderContextReturnsOriginalWhenWithinBudget(t *testing.T) {
	messages := []types.ConversationMessage{
		types.NewUserText("small request"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("small answer")}),
	}
	projected, changed := messagesForProviderContext(messages)
	if changed {
		t.Fatal("messagesForProviderContext changed = true, want false")
	}
	if len(projected) != len(messages) || projected[0].TextContent() != "small request" || projected[1].TextContent() != "small answer" {
		t.Fatalf("unexpected projected messages: %#v", projected)
	}
}

// TestCompactToolResultMessageEnforcesSerializedByteBudget verifies many individually
// small tool-result blocks are globally capped before they are persisted into provider
// context for the next turn.
func TestCompactToolResultMessageEnforcesSerializedByteBudget(t *testing.T) {
	blocks := make([]types.ContentBlock, 0, 40)
	for i := 0; i < 40; i++ {
		blocks = append(blocks, types.NewToolResultBlock(
			fmt.Sprintf("toolu_%02d", i),
			"team_get",
			fmt.Sprintf("RESULT-%02d-HEAD\n%s\nRESULT-%02d-TAIL", i, strings.Repeat("payload ", 900), i),
			false,
		))
	}
	msg := types.ConversationMessage{Role: types.MessageRoleTool, Blocks: blocks}
	original, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal original: %v", err)
	}
	if len(original) <= defaultToolResultSerializedMaxBytes {
		t.Fatalf("test setup original bytes = %d, want > %d", len(original), defaultToolResultSerializedMaxBytes)
	}

	compacted, changed := compactToolResultMessageForContext(msg)
	if !changed {
		t.Fatal("compactToolResultMessageForContext changed = false, want true")
	}
	data, err := json.Marshal(compacted)
	if err != nil {
		t.Fatalf("marshal compacted: %v", err)
	}
	if len(data) > defaultToolResultSerializedMaxBytes {
		t.Fatalf("compacted bytes = %d, want <= %d", len(data), defaultToolResultSerializedMaxBytes)
	}
	if got := msg.Blocks[0].Output; !strings.Contains(got, "RESULT-00-HEAD") || strings.Contains(got, "serialized context budget") {
		t.Fatalf("original message mutated: %q", got[:min(len(got), 200)])
	}
	foundMarker := false
	for _, block := range compacted.Blocks {
		if strings.Contains(block.Output, "serialized context budget") {
			foundMarker = true
			break
		}
	}
	if !foundMarker {
		t.Fatalf("compacted outputs missing serialized budget marker")
	}
}

// TestProjectMessagesForProviderContextAdaptivelyCompactsRecentReadFile verifies recent
// read_file output can shrink below the normal fixed file budget when the provider window is
// small and there is no older history to summarize away.
func TestProjectMessagesForProviderContextAdaptivelyCompactsRecentReadFile(t *testing.T) {
	largeOutput := "READ-HEAD\n" + strings.Repeat("read-middle\n", fileToolResultContextBudgetTokens*4) + "\nREAD-TAIL"
	messages := []types.ConversationMessage{
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_read", "read_file", `{"path":"large.txt"}`)}),
		types.NewToolResult("toolu_read", "read_file", largeOutput, false),
	}
	estimate := providerContextTestEstimate

	projected, changed := projectMessagesForProviderContext(messages, 1500, estimate)
	if !changed {
		t.Fatal("projectMessagesForProviderContext changed = false, want adaptive compaction")
	}
	if got := estimate(projected); got > 1500 {
		t.Fatalf("projected estimate = %d, want <= 1500", got)
	}
	if got := messages[1].ToolResults()[0].Output; got != largeOutput {
		t.Fatal("original read_file tool result was mutated")
	}
	output := projected[1].ToolResults()[0].Output
	if !strings.Contains(output, "[tool output compacted for provider context]") || !strings.Contains(output, "read_file") {
		t.Fatalf("projected read_file output missing compaction marker/tool: %q", output[:min(len(output), 500)])
	}
	if len(output) >= fileToolResultContextBudgetTokens*4 {
		t.Fatalf("projected read_file output length = %d, want below fixed file budget chars", len(output))
	}
}

// TestProjectMessagesForProviderContextAdaptivelyCompactsRecentSearchResult verifies search
// tool output can shrink below the normal fixed search budget before the next provider call.
func TestProjectMessagesForProviderContextAdaptivelyCompactsRecentSearchResult(t *testing.T) {
	largeOutput := "SEARCH-HEAD\n" + strings.Repeat("match line with context\n", searchToolResultContextBudgetTokens*4) + "\nSEARCH-TAIL"
	messages := []types.ConversationMessage{
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_search", "grep_search", `{"pattern":"foo","output_mode":"implementation"}`)}),
		types.NewToolResult("toolu_search", "grep_search", largeOutput, false),
	}
	estimate := providerContextTestEstimate

	projected, changed := projectMessagesForProviderContext(messages, 1200, estimate)
	if !changed {
		t.Fatal("projectMessagesForProviderContext changed = false, want adaptive compaction")
	}
	if got := estimate(projected); got > 1200 {
		t.Fatalf("projected estimate = %d, want <= 1200", got)
	}
	output := projected[1].ToolResults()[0].Output
	if !strings.Contains(output, "[tool output compacted for provider context]") || !strings.Contains(output, "grep_search") {
		t.Fatalf("projected search output missing compaction marker/tool: %q", output[:min(len(output), 500)])
	}
	if len(output) >= searchToolResultContextBudgetTokens*4 {
		t.Fatalf("projected search output length = %d, want below fixed search budget chars", len(output))
	}
}

// TestProjectMessagesForProviderContextReducesLongHistoryUnderBudget verifies the behavior
// covered by project messages for provider context reduces long history under budget.
func TestProjectMessagesForProviderContextReducesLongHistoryUnderBudget(t *testing.T) {
	var messages []types.ConversationMessage
	for i := 0; i < 18; i++ {
		messages = append(messages,
			types.NewUserText(fmt.Sprintf("older request %02d %s", i, strings.Repeat("context ", 80))),
			types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("older answer %02d %s", i, strings.Repeat("details ", 80)))}),
		)
	}
	messages = append(messages,
		types.NewUserText("recent request one"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("recent answer one")}),
		types.NewUserText("newest user request must stay verbatim"),
	)
	estimate := func(ms []types.ConversationMessage) int {
		total := 0
		for _, msg := range ms {
			total += len(msg.TextContent()) / 4
			for _, block := range msg.Blocks {
				total += len(block.Output) / 4
				total += len(block.ToolInput) / 4
			}
		}
		return total
	}

	projected, changed := projectMessagesForProviderContext(messages, 650, estimate)
	if !changed {
		t.Fatal("projectMessagesForProviderContext changed = false, want true")
	}
	if got := estimate(projected); got > 650 {
		t.Fatalf("projected estimate = %d, want <= 650", got)
	}
	if len(projected) >= len(messages) {
		t.Fatalf("projected messages = %d, want fewer than %d", len(projected), len(messages))
	}
	if projected[0].Role != types.MessageRoleSystem || !strings.Contains(projected[0].TextContent(), "bounded summary") || !strings.Contains(projected[0].TextContent(), "older request") {
		t.Fatalf("first projected message should be provider summary, got %#v", projected[0])
	}
	if got := projected[len(projected)-1].TextContent(); got != "newest user request must stay verbatim" {
		t.Fatalf("latest user text = %q, want verbatim newest request", got)
	}
	if got := messages[len(messages)-1].TextContent(); got != "newest user request must stay verbatim" {
		t.Fatal("original messages were mutated")
	}
}

// TestProjectMessagesForProviderContextKeepsRecentToolPairTogether verifies the behavior
// covered by project messages for provider context keeps recent tool pair together.
func TestProjectMessagesForProviderContextKeepsRecentToolPairTogether(t *testing.T) {
	var messages []types.ConversationMessage
	for i := 0; i < 12; i++ {
		messages = append(messages, types.NewUserText(fmt.Sprintf("old task %d %s", i, strings.Repeat("history ", 40))))
	}
	messages = append(messages,
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_recent", "read_file", `{"path":"README.md"}`)}),
		types.NewToolResult("toolu_recent", "read_file", "recent file output", false),
		types.NewUserText("continue after tool"),
	)
	estimate := func(ms []types.ConversationMessage) int {
		return len(ms) * 100
	}

	projected, changed := projectMessagesForProviderContext(messages, 1000, estimate)
	if !changed {
		t.Fatal("projectMessagesForProviderContext changed = false, want true")
	}
	foundUse := false
	foundResult := false
	for _, msg := range projected {
		for _, block := range msg.Blocks {
			if block.Type == "tool_use" && block.ToolUseID == "toolu_recent" {
				foundUse = true
			}
			if block.Type == "tool_result" && block.ToolUseID == "toolu_recent" {
				foundResult = true
			}
		}
	}
	if !foundUse || !foundResult {
		t.Fatalf("recent tool pair not preserved together: foundUse=%v foundResult=%v projected=%#v", foundUse, foundResult, projected)
	}
	for i, msg := range projected {
		if i > 0 && startsWithToolResult(msg) && !messageHasToolUse(projected[i-1]) {
			t.Fatalf("projected message %d starts with orphan tool result: %#v", i, msg)
		}
	}
}

func TestProjectMessagesForProviderContextPreservesLatestUserQuery(t *testing.T) {
	var messages []types.ConversationMessage
	for i := 0; i < 12; i++ {
		messages = append(messages,
			types.NewUserText(fmt.Sprintf("old request %02d", i)),
			types.NewAssistant([]types.ContentBlock{types.NewTextBlock(fmt.Sprintf("old answer %02d", i))}),
		)
	}
	latestUserText := "latest user request must remain a user message"
	messages = append(messages,
		types.NewUserText(latestUserText),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("toolu_recent", "read_file", `{"path":"README.md"}`)}),
		types.NewToolResult("toolu_recent", "read_file", "recent file output", false),
	)
	estimate := func(ms []types.ConversationMessage) int {
		return len(ms) * 100
	}

	projected, changed := projectMessagesForProviderContext(messages, 250, estimate)
	if !changed {
		t.Fatal("projectMessagesForProviderContext changed = false, want true")
	}
	foundLatestUser := false
	for _, msg := range projected {
		if msg.Role == types.MessageRoleUser && msg.TextContent() == latestUserText {
			foundLatestUser = true
			break
		}
	}
	if !foundLatestUser {
		t.Fatalf("projected messages dropped latest user query: %#v", projected)
	}
	if got := messages[len(messages)-3].TextContent(); got != latestUserText {
		t.Fatal("original latest user message was mutated")
	}
}

func providerContextTestEstimate(messages []types.ConversationMessage) int {
	total := 0
	for _, msg := range messages {
		total += len(msg.TextContent()) / 4
		for _, block := range msg.Blocks {
			total += len(block.Output) / 4
			total += len(block.ToolInput) / 4
		}
	}
	return total
}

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

func traceHasFeatureAction(events []TelemetryEvent, namespace string, action string) bool {
	return findTraceFeatureAction(events, namespace, action) != nil
}

func findSessionTraceRecord(events []TelemetryEvent, name string) *SessionTraceRecord {
	for _, event := range events {
		record := event.SessionTraceRecord
		if record != nil && record.Name == name {
			return record
		}
	}
	return nil
}

func findTraceFeatureAction(events []TelemetryEvent, namespace string, action string) *SessionTraceRecord {
	for _, event := range events {
		record := event.SessionTraceRecord
		if record == nil || record.Name != "feature_event" {
			continue
		}
		if record.Attributes["namespace"] == namespace && record.Attributes["action"] == action {
			return record
		}
	}
	return nil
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

// providerRequestMessagesText implements the provider request messages text operation.
func providerRequestMessagesText(messages []interface{}) string {
	var out strings.Builder
	for _, raw := range messages {
		msg, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		switch content := msg["content"].(type) {
		case string:
			out.WriteString(content)
			out.WriteByte('\n')
		case []interface{}:
			for _, rawBlock := range content {
				block, ok := rawBlock.(map[string]interface{})
				if !ok {
					continue
				}
				if text, _ := block["text"].(string); text != "" {
					out.WriteString(text)
					out.WriteByte('\n')
				}
			}
		}
	}
	return out.String()
}

// TestAutoByTasteAssistantPreflightBlocksImplementation verifies the behavior covered by
// AutoByTaste assistant preflight blocks implementation.
func TestAutoByTasteAssistantPreflightBlocksImplementation(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	blocked := state.CheckAssistantText("I will implement this by editing the runtime now.")
	if !blocked.Blocked {
		t.Fatalf("assistant implementation text should be blocked")
	}
}

// TestRuntimeInfersAutoByTastepecFromToolResult verifies the behavior covered by runtime
// infers AutoByTaste spec from tool result.
func TestRuntimeInfersAutoByTastepecFromToolResult(t *testing.T) {
	sess := session.New()
	r := New(sess, newConversationTestClient(t, "http://127.0.0.1:9"))
	r.SetAutoByTastetate(NewBundledBrainstormingAutoByTastetate())

	state := r.InferAutoByTasteFromToolResult("write_file", `{"path":"docs/AutoByTaste/specs/2026-05-08-demo-design.md"}`, "wrote file")
	if !state.MilestoneComplete(MilestoneSpecWritten) {
		t.Fatalf("spec_written not inferred")
	}
	if got := r.AutoByTastetate().SpecPath; got != "docs/AutoByTaste/specs/2026-05-08-demo-design.md" {
		t.Fatalf("persisted spec path = %q", got)
	}
}

// TestRuntimeInfersAutoByTasteApprovalFromUserTurn verifies the behavior covered by runtime
// infers AutoByTaste approval from user turn.
func TestRuntimeInfersAutoByTasteApprovalFromUserTurn(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSSE(t, w,
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Ready for writing-plans."}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer server.Close()

	sess := session.New()
	r := New(sess, newConversationTestClient(t, server.URL))
	state := NewBundledBrainstormingAutoByTastetate()
	state.MarkMilestone(MilestoneSpecWritten)
	state.MarkMilestone(MilestoneSpecCommitted)
	state.MarkMilestone(MilestoneSpecSelfReviewed)
	r.SetAutoByTastetate(state)

	if _, err := r.RunTurn(context.Background(), "approved, proceed"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	got := r.AutoByTastetate()
	if got.Status != AutoByTastetatusCleared || got.Blocked {
		t.Fatalf("state not cleared: status=%q blocked=%v", got.Status, got.Blocked)
	}
	if !got.MilestoneComplete(MilestoneWritingPlansReady) {
		t.Fatalf("writing_plans_ready not inferred")
	}
}
