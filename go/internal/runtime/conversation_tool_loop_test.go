// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Conversation provider continuation, tool loop, and tool-result persistence tests.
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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestRunTurnExecutesFirstToolUseAndContinuesLoop verifies the behavior covered by run turn
// executes first tool use and continues loop.

type recordingToolExecutor struct {
	output string
	err    error
	calls  []recordingToolCall
}

type recordingToolCall struct {
	name  string
	input string
}

func (e *recordingToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	e.calls = append(e.calls, recordingToolCall{name: toolName, input: input})
	return e.output, e.err
}

func TestRunTurnVLLMQwenXMLCanCallBuiltInWebSearch(t *testing.T) {
	var requests atomic.Int32
	var firstRequest map[string]interface{}
	var secondRequest map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("request path = %q, want /v1/chat/completions", r.URL.Path)
		}
		switch requests.Add(1) {
		case 1:
			if err := json.NewDecoder(r.Body).Decode(&firstRequest); err != nil {
				t.Fatalf("decode first request: %v", err)
			}
			tools, _ := firstRequest["tools"].([]interface{})
			if len(tools) == 0 {
				t.Fatalf("vLLM qwen XML request should send native tools for server-side parsing: %#v", firstRequest)
			}
			encodedTools, _ := json.Marshal(tools)
			if !strings.Contains(string(encodedTools), "web_search") {
				t.Fatalf("first request native tools missing web_search: %s", string(encodedTools))
			}
			writeSSE(t, w,
				`{"id":"chatcmpl-web-1","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}`,
				`{"id":"chatcmpl-web-1","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"tool_calls":[{"id":"call_web_search_1","type":"function","index":0,"function":{"name":"web_search"}}]},"finish_reason":null}]}`,
				`{"id":"chatcmpl-web-1","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"query\":\"latest vLLM qwen3_xml"}}]},"finish_reason":null}]}`,
				`{"id":"chatcmpl-web-1","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":" tool parser docs\"}"}}]},"finish_reason":null}]}`,
				`{"id":"chatcmpl-web-1","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
				`[DONE]`,
			)
		case 2:
			if err := json.NewDecoder(r.Body).Decode(&secondRequest); err != nil {
				t.Fatalf("decode second request: %v", err)
			}
			encoded, _ := json.Marshal(secondRequest["messages"])
			if !strings.Contains(string(encoded), "mock web search result") || !strings.Contains(string(encoded), "web_search") {
				t.Fatalf("second vLLM request missing web_search tool result: %s", string(encoded))
			}
			writeSSE(t, w,
				`{"id":"chatcmpl-web-2","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}`,
				`{"id":"chatcmpl-web-2","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{"content":"I found the mocked web result."},"finish_reason":null}]}`,
				`{"id":"chatcmpl-web-2","object":"chat.completion.chunk","created":1,"model":"local","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
				`[DONE]`,
			)
		default:
			t.Fatalf("unexpected provider request %d", requests.Load())
		}
	}))
	defer server.Close()

	exec := &recordingToolExecutor{output: "mock web search result with citations"}
	sess := session.New()
	rt := New(sess,
		newVLLMChatConversationTestClientWithCompactWindow(t, server.URL, 32_000),
		WithToolExecutor(exec),
		WithAllowedTools([]string{"web_search"}),
		WithMaxIterations(3),
	)

	var streamedToolUses []types.AssistantEvent
	var streamedToolResults []types.AssistantEvent
	summary, err := rt.RunTurn(context.Background(), "use web_search to find latest vLLM qwen3_xml tool parser docs", WithStreamCallback(func(event types.AssistantEvent) {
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
	if got := requests.Load(); got != 2 {
		t.Fatalf("provider requests = %d; want tool call plus final response", got)
	}
	if len(exec.calls) != 1 {
		t.Fatalf("web_search executor calls = %d, want 1: %#v", len(exec.calls), exec.calls)
	}
	if exec.calls[0].name != "web_search" {
		t.Fatalf("executed tool = %q, want web_search", exec.calls[0].name)
	}
	if !strings.Contains(exec.calls[0].input, "latest vLLM qwen3_xml") {
		t.Fatalf("web_search input missing query: %q", exec.calls[0].input)
	}
	if len(streamedToolUses) != 1 || streamedToolUses[0].ToolName != "web_search" {
		t.Fatalf("streamed tool uses = %#v, want one web_search", streamedToolUses)
	}
	if len(streamedToolResults) != 1 || streamedToolResults[0].ToolName != "web_search" || streamedToolResults[0].IsError {
		t.Fatalf("streamed tool results = %#v, want successful web_search", streamedToolResults)
	}
	if len(summary.ToolResults) != 1 || summary.ToolResults[0].ToolResults()[0].ToolName != "web_search" {
		t.Fatalf("summary tool results = %#v, want web_search", summary.ToolResults)
	}
	if got := summary.AssistantMessages[len(summary.AssistantMessages)-1].TextContent(); got != "I found the mocked web result." {
		t.Fatalf("final assistant text = %q", got)
	}
}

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
	if summary == nil || len(summary.AssistantMessages) != maxProgressOnlyAutoContinuations+2 {
		got := 0
		if summary != nil {
			got = len(summary.AssistantMessages)
		}
		t.Fatalf("assistant messages = %d, want %d", got, maxProgressOnlyAutoContinuations+2)
	}
	if got := requests.Load(); got != int32(maxProgressOnlyAutoContinuations+2) {
		t.Fatalf("provider requests = %d, want %d", got, maxProgressOnlyAutoContinuations+2)
	}
}

func TestRunTurnProgressOnlyContinuationFinalAnswerFallbackSucceeds(t *testing.T) {
	var requests atomic.Int32
	var finalRequest map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idx := requests.Add(1)
		if idx == int32(maxProgressOnlyAutoContinuations+2) {
			if err := json.NewDecoder(r.Body).Decode(&finalRequest); err != nil {
				t.Fatalf("decode final fallback request: %v", err)
			}
			writeSSE(t, w,
				`{"choices":[{"delta":{"content":"Final answer with limitations noted."},"finish_reason":"stop"}]}`,
				`[DONE]`,
			)
			return
		}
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
	rt := New(sess, newLocalOpenAICompatibleChatConversationTestClient(t, server.URL), WithMaxIterations(6))

	summary, err := rt.RunTurn(context.Background(), "continue after compaction")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if got := requests.Load(); got != int32(maxProgressOnlyAutoContinuations+2) {
		t.Fatalf("provider requests = %d, want %d", got, maxProgressOnlyAutoContinuations+2)
	}
	wireText := providerRequestMessagesText(finalRequest["messages"].([]interface{}))
	if !strings.Contains(wireText, progressOnlyFinalAnswerPrompt) {
		t.Fatalf("final fallback request missing final-answer prompt:\n%s", wireText)
	}
	if choice, ok := finalRequest["tool_choice"]; ok && choice != "auto" {
		t.Fatalf("final fallback tool_choice = %#v, want auto/omitted", choice)
	}
	if got := summary.AssistantMessages[len(summary.AssistantMessages)-1].TextContent(); got != "Final answer with limitations noted." {
		t.Fatalf("final assistant text = %q", got)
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

func TestRunTurnVLLMQwenProgressOnlyCurlyApostropheAutoContinues(t *testing.T) {
	var requests atomic.Int32
	var secondRequest map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("request path = %q, want /v1/chat/completions", r.URL.Path)
		}
		switch requests.Add(1) {
		case 1:
			writeSSE(t, w,
				`{"choices":[{"delta":{"role":"assistant","content":"I’ll inspect the repository first to find the failing turn loop."},"finish_reason":"stop"}]}`,
				`[DONE]`,
			)
		case 2:
			if err := json.NewDecoder(r.Body).Decode(&secondRequest); err != nil {
				t.Fatalf("decode second request: %v", err)
			}
			messages := secondRequest["messages"].([]interface{})
			last := messages[len(messages)-1].(map[string]interface{})
			if last["role"] != "user" || !strings.Contains(fmt.Sprint(last["content"]), "previous response only described intended work") {
				t.Fatalf("second request missing hidden continuation nudge: %#v", messages)
			}
			writeSSE(t, w,
				`{"choices":[{"delta":{"role":"assistant","content":"<tool_call><function=read_file><parameter=path>README.md</parameter></function></tool_call>"},"finish_reason":"stop"}]}`,
				`[DONE]`,
			)
		default:
			writeSSE(t, w,
				`{"choices":[{"delta":{"role":"assistant","content":"Done after reading the file."},"finish_reason":"stop"}]}`,
				`[DONE]`,
			)
		}
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess,
		newVLLMChatConversationTestClientWithCompactWindow(t, server.URL, 64_000),
		WithToolExecutor(fakeToolExecutor{output: "readme contents"}),
		WithAllowedTools([]string{"read_file"}),
	)

	summary, err := rt.RunTurn(context.Background(), "debug why vllm qwen turn loop exits before task complete")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if got := requests.Load(); got != 3 {
		t.Fatalf("request count = %d, want progress retry + qwen XML tool + final", got)
	}
	if summary.Iterations != 3 || len(summary.ToolResults) != 1 {
		t.Fatalf("summary iterations/tool results = %d/%d, want 3/1", summary.Iterations, len(summary.ToolResults))
	}
	if got := sess.Messages[len(sess.Messages)-1].TextContent(); got != "Done after reading the file." {
		t.Fatalf("final assistant text = %q", got)
	}
}

// TestInjectTurnMessageAddsTransientUserMessageToNextProviderRequest verifies
// steer-chat guidance submitted while a turn is in its tool loop is included in
// the next provider request without being persisted as a separate user turn.
func TestInjectTurnMessageAddsTransientUserMessageToNextProviderRequest(t *testing.T) {
	var requests atomic.Int32
	firstRequestSeen := make(chan struct{})
	allowFirstResponse := make(chan struct{})
	var secondRequest map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("request path = %q, want /v1/responses", r.URL.Path)
		}
		switch requests.Add(1) {
		case 1:
			close(firstRequestSeen)
			select {
			case <-allowFirstResponse:
			case <-r.Context().Done():
				return
			}
			writeSSE(t, w,
				`{"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","call_id":"call_read","name":"read_file","arguments":{"path":"README.md"}}}`,
			)
		case 2:
			if err := json.NewDecoder(r.Body).Decode(&secondRequest); err != nil {
				t.Fatalf("decode second request: %v", err)
			}
			writeSSE(t, w,
				`{"type":"response.output_text.delta","delta":"Adjusted plan."}`,
			)
		default:
			t.Fatalf("unexpected provider request %d", requests.Load())
		}
	}))
	defer server.Close()

	sess := session.New()
	rt := New(sess,
		newLocalResponsesConversationTestClient(t, server.URL+"/v1"),
		WithToolExecutor(fakeToolExecutor{output: "readme contents"}),
		WithAllowedTools([]string{"read_file"}),
	)

	done := make(chan error, 1)
	go func() {
		_, err := rt.RunTurn(context.Background(), "inspect the README")
		done <- err
	}()

	select {
	case <-firstRequestSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("first provider request was not observed")
	}
	if !rt.InjectTurnMessage("prioritize tests before refactors") {
		t.Fatal("InjectTurnMessage returned false for non-empty steer prompt")
	}
	close(allowFirstResponse)

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RunTurn: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("RunTurn did not complete")
	}

	if got := requests.Load(); got != 2 {
		t.Fatalf("request count = %d, want 2", got)
	}
	input, ok := secondRequest["input"].([]interface{})
	if !ok || len(input) == 0 {
		t.Fatalf("second request input missing: %#v", secondRequest)
	}
	last := input[len(input)-1].(map[string]interface{})
	if last["role"] != "user" || !strings.Contains(fmt.Sprint(last["content"]), "prioritize tests before refactors") {
		t.Fatalf("second request missing injected steer prompt as trailing user message: %#v", input)
	}
	userMessages := 0
	for _, msg := range sess.Messages {
		if msg.Role == types.MessageRoleUser {
			userMessages++
			if strings.Contains(msg.TextContent(), "prioritize tests before refactors") {
				t.Fatalf("injected steer prompt was persisted in session history: %+v", msg)
			}
		}
	}
	if userMessages != 1 {
		t.Fatalf("persisted user messages = %d, want only original user turn", userMessages)
	}
}
