# DeepSeek Dedicated Chat Completions Client Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a dedicated DeepSeek chat-completions client that supports streaming, non-streaming, thinking/reasoning content, tool calls, JSON output, streamed usage chunks, and app-level provider dispatch.

**Architecture:** Add `go/internal/api/deepseek.go` as a provider-specific adapter with DeepSeek wire types, request building, HTTP/retry handling, response parsing, and SSE parsing. Wire `config.ProviderDeepSeek` in `go/internal/api/client.go` so the existing runtime `Client` uses the dedicated adapter for request construction, execution, streaming, and text generation while preserving existing OpenAI-compatible providers.

**Tech Stack:** Go standard library (`net/http`, `encoding/json`, `bufio`/existing `forEachStreamLine`), existing `go/internal/api` helpers, existing `go/internal/types` event/usage types, Go unit tests with `httptest`.

---

## File structure

- Create: `go/internal/api/deepseek.go`
  - Responsibility: DeepSeek constants, wire request/response structs, client constructor/env loading, request builder, raw HTTP request, retry loop, non-streaming parser, streaming SSE parser, usage conversion.
- Create: `go/internal/api/deepseek_test.go`
  - Responsibility: Dedicated DeepSeek unit tests for request body construction, response parsing, stream parsing, env/base URL behavior, retry behavior, and errors.
- Modify: `go/internal/api/client.go`
  - Responsibility: Route `config.ProviderDeepSeek` to the new dedicated request builder/HTTP path/parser in `SendMessage` and `GenerateText`; default DeepSeek model to `deepseek-v4-pro` when not explicitly configured.
- Modify: `go/internal/api/client_test.go`
  - Responsibility: App-level dispatch tests proving DeepSeek uses the dedicated `/chat/completions` route and keeps custom base URL behavior.
- Modify: `go/internal/api/model_suggestions.go`
  - Responsibility: Keep model-list endpoint behavior compatible if current in-flight changes require DeepSeek-specific model endpoint behavior.
- Existing shared files to read, not restructure:
  - `go/internal/api/openai_compat.go` for request/message translation patterns, error parsing, retry behavior, `chatCompletionsEndpoint`, `translateMessage`, tool conversion helpers, and SSE state-machine behavior.
  - `go/internal/api/request_types.go` for `SendOptions`, `ToolDef`, `ToolChoice`, `MessageRequest`.
  - `go/internal/types/event.go` for `types.NewReasoningDeltaEvent`, `types.NewTextDeltaEvent`, `types.NewUsageEvent`, `types.NewMessageDeltaEvent`, and stop/tool events.
  - `go/internal/types/usage.go` for `types.TokenUsage` fields.

## Task 1: Dedicated DeepSeek request construction

**Files:**
- Create: `go/internal/api/deepseek.go`
- Create: `go/internal/api/deepseek_test.go`

- [ ] **Step 1: Write failing request-construction tests**

Add `go/internal/api/deepseek_test.go` with these tests:

```go
package api

import (
	"encoding/json"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func decodeDeepSeekRequestForTest(t *testing.T, body []byte) map[string]interface{} {
	t.Helper()
	var got map[string]interface{}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("unmarshal request: %v\n%s", err, string(body))
	}
	return got
}

func TestDeepSeekBuildRequestDefaultsAndThinking(t *testing.T) {
	client := NewDeepSeekClient("test-key")
	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		types.NewUserText("hello"),
	}, SendOptions{MaxTokens: 123}, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	got := decodeDeepSeekRequestForTest(t, body)
	if got["model"] != DefaultDeepSeekModel {
		t.Fatalf("model = %v, want %q", got["model"], DefaultDeepSeekModel)
	}
	if got["stream"] != false {
		t.Fatalf("stream = %v, want false", got["stream"])
	}
	if got["max_tokens"] != float64(123) {
		t.Fatalf("max_tokens = %v, want 123", got["max_tokens"])
	}
	thinking, ok := got["thinking"].(map[string]interface{})
	if !ok {
		t.Fatalf("thinking missing or wrong type: %#v", got["thinking"])
	}
	if thinking["type"] != "enabled" {
		t.Fatalf("thinking.type = %v, want enabled", thinking["type"])
	}
	messages := got["messages"].([]interface{})
	first := messages[0].(map[string]interface{})
	if first["role"] != "user" || first["content"] != "hello" {
		t.Fatalf("messages[0] = %#v", first)
	}
}

func TestDeepSeekBuildRequestStreamingUsageAndOptions(t *testing.T) {
	temp := 0.2
	topP := 0.9
	description := "lookup a file"
	client := NewDeepSeekClient("test-key")
	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{
		types.NewSystem([]types.ContentBlock{types.NewTextBlock("system")}),
		types.NewUserText("return json"),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("call_1", "read_file", `{"path":"README.md"}`)}),
		types.NewToolResult("call_1", "read_file", "contents", false),
	}, SendOptions{
		Model:           "deepseek-chat",
		SystemPrompt:    "extra system",
		MaxTokens:       456,
		Temperature:     &temp,
		TopP:            &topP,
		StopSequences:   []string{"STOP"},
		ReasoningEffort: "max",
		Tools: []ToolDef{{
			Name:        "read_file",
			Description: &description,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
		}},
		ToolChoice: &ToolChoice{Type: "tool", Name: "read_file"},
	}, true)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	got := decodeDeepSeekRequestForTest(t, body)
	if got["model"] != "deepseek-chat" {
		t.Fatalf("model = %v", got["model"])
	}
	if got["stream"] != true {
		t.Fatalf("stream = %v, want true", got["stream"])
	}
	streamOptions := got["stream_options"].(map[string]interface{})
	if streamOptions["include_usage"] != true {
		t.Fatalf("stream_options.include_usage = %v", streamOptions["include_usage"])
	}
	thinking := got["thinking"].(map[string]interface{})
	if thinking["reasoning_effort"] != "max" {
		t.Fatalf("reasoning_effort = %v, want max", thinking["reasoning_effort"])
	}
	if got["temperature"] != 0.2 || got["top_p"] != 0.9 {
		t.Fatalf("sampling fields missing: %#v", got)
	}
	if got["stop"] == nil {
		t.Fatalf("stop missing: %#v", got)
	}
	tools := got["tools"].([]interface{})
	firstTool := tools[0].(map[string]interface{})
	if firstTool["type"] != "function" {
		t.Fatalf("tool type = %v", firstTool["type"])
	}
	choice := got["tool_choice"].(map[string]interface{})
	fn := choice["function"].(map[string]interface{})
	if choice["type"] != "function" || fn["name"] != "read_file" {
		t.Fatalf("tool_choice = %#v", choice)
	}
}

func TestDeepSeekBuildRequestJSONResponseFormat(t *testing.T) {
	client := NewDeepSeekClient("test-key")
	body, err := client.buildChatCompletionRequest([]types.ConversationMessage{types.NewUserText("json")}, SendOptions{
		ResponseFormat: "json_object",
	}, false)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	got := decodeDeepSeekRequestForTest(t, body)
	format := got["response_format"].(map[string]interface{})
	if format["type"] != "json_object" {
		t.Fatalf("response_format.type = %v", format["type"])
	}
}
```

- [ ] **Step 2: Run tests and verify the expected compile failures**

Run:

```bash
go test ./internal/api -run 'TestDeepSeekBuildRequest' -count=1
```

Expected: FAIL with undefined symbols such as `NewDeepSeekClient`, `DefaultDeepSeekModel`, and `SendOptions.ResponseFormat` if the option field does not exist yet.

- [ ] **Step 3: Add minimal provider-neutral options required by tests**

If `SendOptions` in `go/internal/api/request_types.go` does not already contain a JSON response format field, add this field to the existing struct:

```go
	ResponseFormat string `json:"response_format,omitempty"`
```

If `TopP` or `StopSequences` already exist in `SendOptions`, do not duplicate them. If `TopP` does not exist, add:

```go
	TopP *float64 `json:"top_p,omitempty"`
```

- [ ] **Step 4: Implement DeepSeek constants, client shell, and request builder**

Create `go/internal/api/deepseek.go` with this initial content:

```go
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const (
	DefaultDeepSeekBaseURL = "https://api.deepseek.com"
	DefaultDeepSeekModel   = "deepseek-v4-pro"
	DeepSeekAPIKeyEnv      = "DEEPSEEK_API_KEY"
	DeepSeekBaseURLEnv     = "DEEPSEEK_BASE_URL"
)

type DeepSeekClient struct {
	httpClient     *http.Client
	apiKey         string
	baseURL        string
	maxRetries     uint32
	initialBackoff time.Duration
	maxBackoff     time.Duration
}

type deepSeekChatCompletionRequest struct {
	Model          string                 `json:"model"`
	Messages       []map[string]interface{} `json:"messages"`
	MaxTokens      int                    `json:"max_tokens,omitempty"`
	Stream         bool                   `json:"stream"`
	StreamOptions  map[string]bool        `json:"stream_options,omitempty"`
	Temperature    *float64               `json:"temperature,omitempty"`
	TopP           *float64               `json:"top_p,omitempty"`
	Stop           []string               `json:"stop,omitempty"`
	Thinking       map[string]string      `json:"thinking,omitempty"`
	ResponseFormat map[string]string      `json:"response_format,omitempty"`
	Tools          []map[string]interface{} `json:"tools,omitempty"`
	ToolChoice     interface{}            `json:"tool_choice,omitempty"`
}

func NewDeepSeekClient(apiKey string) *DeepSeekClient {
	return &DeepSeekClient{
		httpClient:     newSharedHTTPClient(),
		apiKey:         strings.TrimSpace(apiKey),
		baseURL:        readDeepSeekBaseURLOrDefault(),
		maxRetries:     DefaultMaxRetries,
		initialBackoff: DefaultInitialBackoff,
		maxBackoff:     DefaultMaxBackoff,
	}
}

func NewDeepSeekClientFromEnv() (*DeepSeekClient, error) {
	apiKey := os.Getenv(DeepSeekAPIKeyEnv)
	if apiKey == "" {
		val, err := DotEnvValue(DeepSeekAPIKeyEnv)
		if err != nil || val == "" {
			return nil, MissingCredentials("DeepSeek", []string{DeepSeekAPIKeyEnv})
		}
		apiKey = val
	}
	return NewDeepSeekClient(apiKey), nil
}

func readDeepSeekBaseURLOrDefault() string {
	if value := strings.TrimSpace(os.Getenv(DeepSeekBaseURLEnv)); value != "" {
		return value
	}
	if value, err := DotEnvValue(DeepSeekBaseURLEnv); err == nil && strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return DefaultDeepSeekBaseURL
}

func (c *DeepSeekClient) WithBaseURL(baseURL string) *DeepSeekClient {
	if trimmed := strings.TrimSpace(baseURL); trimmed != "" {
		c.baseURL = trimmed
	}
	return c
}

func (c *DeepSeekClient) WithRetryPolicy(maxRetries uint32, initialBackoff, maxBackoff time.Duration) *DeepSeekClient {
	c.maxRetries = maxRetries
	c.initialBackoff = initialBackoff
	c.maxBackoff = maxBackoff
	return c
}

func (c *DeepSeekClient) BaseURL() string { return c.baseURL }

func (c *DeepSeekClient) buildChatCompletionRequest(messages []types.ConversationMessage, opts SendOptions, stream bool) ([]byte, error) {
	model := strings.TrimSpace(opts.Model)
	if model == "" {
		model = DefaultDeepSeekModel
	}
	wireModel := stripRoutingPrefix(model)
	msgArray := make([]map[string]interface{}, 0, len(messages)+1)
	if strings.TrimSpace(opts.SystemPrompt) != "" {
		msgArray = append(msgArray, map[string]interface{}{"role": "system", "content": opts.SystemPrompt})
	}
	for _, msg := range messages {
		msgArray = append(msgArray, translateMessage(&msg, wireModel)...)
	}
	msgArray = sanitizeToolMessagePairing(msgArray)
	if len(msgArray) == 0 {
		msgArray = append(msgArray, map[string]interface{}{"role": "user", "content": ""})
	}

	payload := deepSeekChatCompletionRequest{
		Model:     wireModel,
		Messages:  msgArray,
		MaxTokens: effectiveMaxTokens(opts.MaxTokens),
		Stream:    stream,
		Thinking:  map[string]string{"type": "enabled"},
	}
	if stream {
		payload.StreamOptions = map[string]bool{"include_usage": true}
	}
	if opts.Temperature != nil {
		payload.Temperature = opts.Temperature
	}
	if opts.TopP != nil {
		payload.TopP = opts.TopP
	}
	if len(opts.StopSequences) > 0 {
		payload.Stop = opts.StopSequences
	}
	if effort := normalizeReasoningEffort(opts.ReasoningEffort); effort != "" {
		payload.Thinking["reasoning_effort"] = effort
	}
	if strings.TrimSpace(opts.ResponseFormat) == "json_object" {
		payload.ResponseFormat = map[string]string{"type": "json_object"}
	}
	if len(opts.Tools) > 0 {
		payload.Tools = openAICompatibleTools(opts.Tools)
	}
	if opts.ToolChoice != nil {
		payload.ToolChoice = openAICompatibleToolChoice(opts.ToolChoice)
	}
	return json.Marshal(payload)
}
```

- [ ] **Step 5: Run request tests and fix compile errors**

Run:

```bash
go test ./internal/api -run 'TestDeepSeekBuildRequest' -count=1
```

Expected: PASS after fixing imports/field names to match the repository.

- [ ] **Step 6: Commit Task 1**

Run:

```bash
git add go/internal/api/deepseek.go go/internal/api/deepseek_test.go /Users/dev/autobytaste/taste-code/go/internal/api/request_types.go
git commit -m "feat(api): add deepseek request builder"
```

Expected: commit succeeds. If `request_types.go` was not changed, omit it from `git add`.

## Task 2: DeepSeek HTTP, env loading, retry, and non-streaming send

**Files:**
- Modify: `go/internal/api/deepseek.go`
- Modify: `go/internal/api/deepseek_test.go`

- [ ] **Step 1: Write failing HTTP/env/retry tests**

Append these tests to `go/internal/api/deepseek_test.go`:

```go
func TestDeepSeekClientFromEnvMissingCredentials(t *testing.T) {
	t.Setenv(DeepSeekAPIKeyEnv, "")
	_, err := NewDeepSeekClientFromEnv()
	if err == nil {
		t.Fatal("expected missing credentials error")
	}
	if !strings.Contains(err.Error(), "DEEPSEEK_API_KEY") {
		t.Fatalf("error = %v, want DEEPSEEK_API_KEY", err)
	}
}

func TestDeepSeekSendMessagePostsChatCompletions(t *testing.T) {
	var requestPath string
	var authHeader string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestPath = r.URL.Path
		authHeader = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`))
	}))
	defer server.Close()

	client := NewDeepSeekClient("secret").WithBaseURL(server.URL).WithRetryPolicy(0, time.Millisecond, time.Millisecond)
	events, err := client.SendMessage([]types.ConversationMessage{types.NewUserText("hi")}, SendOptions{MaxTokens: 10})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if requestPath != "/chat/completions" {
		t.Fatalf("path = %q, want /chat/completions", requestPath)
	}
	if authHeader != "Bearer secret" {
		t.Fatalf("authorization = %q", authHeader)
	}
	if textFromAssistantEvents(events) != "ok" {
		t.Fatalf("events = %#v", events)
	}
}

func TestDeepSeekSendMessageRetriesRetryableStatus(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"slow down","type":"rate_limit"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()

	client := NewDeepSeekClient("secret").WithBaseURL(server.URL).WithRetryPolicy(1, time.Millisecond, time.Millisecond)
	_, err := client.SendMessage([]types.ConversationMessage{types.NewUserText("hi")}, SendOptions{})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}
```

Add these imports if missing:

```go
import (
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)
```

- [ ] **Step 2: Run tests and verify expected failures**

Run:

```bash
go test ./internal/api -run 'TestDeepSeek(ClientFromEnv|SendMessage)' -count=1
```

Expected: FAIL because `DeepSeekClient.SendMessage` and raw HTTP request methods are not implemented.

- [ ] **Step 3: Implement raw HTTP and non-streaming send**

Add these methods to `go/internal/api/deepseek.go`:

```go
func (c *DeepSeekClient) SendMessage(messages []types.ConversationMessage, opts SendOptions) ([]types.AssistantEvent, error) {
	body, err := c.buildChatCompletionRequest(messages, opts, false)
	if err != nil {
		return nil, err
	}
	var lastErr *ApiError
	attempts := uint32(0)
	for attempts <= c.maxRetries+1 {
		attempts++
		resp, err := c.doRawRequest(body)
		if err != nil {
			apiErr := HttpError(err.Error())
			if apiErr.IsRetryable() && attempts <= c.maxRetries+1 {
				lastErr = apiErr
				time.Sleep(c.jitteredBackoff(attempts))
				continue
			}
			return nil, apiErr
		}
		defer resp.Body.Close()
		bodyBytes, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 400 {
			apiErr := parseErrorResponse(resp.StatusCode, string(bodyBytes), "DeepSeek")
			if apiErr.IsRetryable() && attempts <= c.maxRetries+1 {
				lastErr = apiErr
				time.Sleep(c.jitteredBackoff(attempts))
				continue
			}
			return nil, apiErr
		}
		events, err := parseDeepSeekChatCompletionResponse(bodyBytes)
		if err != nil {
			return nil, JsonError("DeepSeek", c.baseURL, string(bodyBytes[:min(len(bodyBytes), 200)]), err)
		}
		return events, nil
	}
	return nil, RetriesExhausted(attempts, lastErr)
}

func (c *DeepSeekClient) doRawRequest(body []byte) (*http.Response, error) {
	if len(body) > DeepSeekMaxRequestBodyBytes {
		return nil, RequestBodySizeExceeded(len(body), DeepSeekMaxRequestBodyBytes, "DeepSeek")
	}
	req, err := http.NewRequest(http.MethodPost, chatCompletionsEndpoint(c.baseURL), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	return c.httpClient.Do(req)
}

func (c *DeepSeekClient) jitteredBackoff(attempt uint32) time.Duration {
	return calculateJitteredBackoff(attempt, c.initialBackoff, c.maxBackoff)
}
```

If `calculateJitteredBackoff` does not exist as a shared helper, copy the same calculation pattern used by `OpenAiCompatClient.jitteredBackoff` into a private DeepSeek method.

- [ ] **Step 4: Add a temporary response parser that passes HTTP tests**

Add this parser in `go/internal/api/deepseek.go`; Task 3 will expand it for reasoning and DeepSeek usage details:

```go
func parseDeepSeekChatCompletionResponse(body []byte) ([]types.AssistantEvent, error) {
	events, err := parseChatCompletionResponse(string(body), 0)
	if err != nil {
		return nil, err
	}
	return events, nil
}
```

- [ ] **Step 5: Run Task 2 tests**

Run:

```bash
go test ./internal/api -run 'TestDeepSeek(ClientFromEnv|SendMessage)' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit Task 2**

Run:

```bash
git add go/internal/api/deepseek.go go/internal/api/deepseek_test.go
git commit -m "feat(api): add deepseek nonstreaming client"
```

Expected: commit succeeds.

## Task 3: DeepSeek non-streaming reasoning, tool calls, and usage parsing

**Files:**
- Modify: `go/internal/api/deepseek.go`
- Modify: `go/internal/api/deepseek_test.go`

- [ ] **Step 1: Write failing non-streaming parser tests**

Append these tests:

```go
func TestParseDeepSeekChatCompletionResponseReasoningAndUsage(t *testing.T) {
	body := []byte(`{
		"choices":[{"message":{"role":"assistant","reasoning_content":"I should answer directly.","content":"final answer"},"finish_reason":"stop"}],
		"usage":{"prompt_tokens":10,"completion_tokens":7,"total_tokens":17,"prompt_cache_hit_tokens":4,"prompt_cache_miss_tokens":6,"completion_tokens_details":{"reasoning_tokens":3}}
	}`)
	events, err := parseDeepSeekChatCompletionResponse(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if events[0].Type != types.EventReasoningDelta || events[0].TextDelta != "I should answer directly." {
		t.Fatalf("first event = %#v", events[0])
	}
	if textFromAssistantEvents(events) != "final answer" {
		t.Fatalf("text = %q", textFromAssistantEvents(events))
	}
	var usage *types.TokenUsage
	for _, event := range events {
		if event.Type == types.EventUsage {
			usage = event.Usage
		}
	}
	if usage == nil {
		t.Fatal("usage event missing")
	}
	if usage.InputTokens != 6 || usage.CacheReadInput != 4 || usage.OutputTokens != 7 || usage.TotalTokens != 17 {
		t.Fatalf("usage = %#v", *usage)
	}
}

func TestParseDeepSeekChatCompletionResponseToolCalls(t *testing.T) {
	body := []byte(`{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"README.md\"}"}}]},"finish_reason":"tool_calls"}]}`)
	events, err := parseDeepSeekChatCompletionResponse(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if events[0].Type != types.EventToolUse || events[0].ToolUseID != "call_1" || events[0].ToolName != "read_file" {
		t.Fatalf("tool event = %#v", events[0])
	}
	if events[0].ToolInput != `{"path":"README.md"}` {
		t.Fatalf("tool input = %q", events[0].ToolInput)
	}
	lastDelta := ""
	for _, event := range events {
		if event.Type == types.EventMessageDelta {
			lastDelta = event.StopReason
		}
	}
	if lastDelta != "tool_use" {
		t.Fatalf("stop reason = %q", lastDelta)
	}
}
```

- [ ] **Step 2: Run parser tests and verify reasoning failure**

Run:

```bash
go test ./internal/api -run 'TestParseDeepSeekChatCompletionResponse' -count=1
```

Expected: FAIL because the temporary parser does not emit `EventReasoningDelta` and does not parse DeepSeek cache hit/miss usage fields.

- [ ] **Step 3: Implement DeepSeek-specific response structs and parser**

Replace the temporary parser with these types/functions in `go/internal/api/deepseek.go`:

```go
type deepSeekChatCompletionResponse struct {
	ID      string                 `json:"id"`
	Model   string                 `json:"model"`
	Choices []deepSeekChatChoice   `json:"choices"`
	Usage   *deepSeekUsage         `json:"usage,omitempty"`
}

type deepSeekChatChoice struct {
	Message      deepSeekChatMessage `json:"message"`
	FinishReason string              `json:"finish_reason,omitempty"`
}

type deepSeekChatMessage struct {
	Role             string             `json:"role"`
	Content          json.RawMessage    `json:"content,omitempty"`
	ReasoningContent string             `json:"reasoning_content,omitempty"`
	ToolCalls        []responseToolCall `json:"tool_calls,omitempty"`
}

type deepSeekUsage struct {
	PromptTokens             int `json:"prompt_tokens"`
	CompletionTokens         int `json:"completion_tokens"`
	TotalTokens              int `json:"total_tokens"`
	PromptCacheHitTokens     int `json:"prompt_cache_hit_tokens,omitempty"`
	PromptCacheMissTokens    int `json:"prompt_cache_miss_tokens,omitempty"`
	CompletionTokensDetails  struct {
		ReasoningTokens int `json:"reasoning_tokens,omitempty"`
	} `json:"completion_tokens_details,omitempty"`
}

func parseDeepSeekChatCompletionResponse(body []byte) ([]types.AssistantEvent, error) {
	var resp deepSeekChatCompletionResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	if len(resp.Choices) == 0 {
		return nil, InvalidSseFrame("deepseek chat completion response missing choices")
	}
	choice := resp.Choices[0]
	events := []types.AssistantEvent{types.NewMessageStartEvent()}
	if strings.TrimSpace(choice.Message.ReasoningContent) != "" {
		events = append(events, types.NewReasoningDeltaEvent(choice.Message.ReasoningContent))
	}
	for _, tc := range choice.Message.ToolCalls {
		input := parseToolArguments(tc.Function.Arguments)
		inputStr := tc.Function.Arguments
		if s, ok := input.(string); ok {
			inputStr = s
		} else if b, err := json.Marshal(input); err == nil {
			inputStr = string(b)
		}
		events = append(events, types.NewToolUseEvent(tc.ID, tc.Function.Name, inputStr))
	}
	if content := textFromOpenAIContent(choice.Message.Content); content != "" {
		events = append(events, types.NewTextDeltaEvent(content))
	}
	stopReason := normalizeFinishReason(choice.FinishReason)
	events = append(events, types.NewMessageDeltaEvent(stopReason, deepSeekUsageToTokenUsage(resp.Usage)))
	if resp.Usage != nil {
		events = append(events, types.NewUsageEvent(deepSeekUsageToTokenUsage(resp.Usage)))
	}
	events = append(events, types.NewMessageStopEvent())
	return events, nil
}

func deepSeekUsageToTokenUsage(usage *deepSeekUsage) types.TokenUsage {
	if usage == nil {
		return types.TokenUsage{}
	}
	inputTokens := usage.PromptTokens
	if usage.PromptCacheMissTokens > 0 {
		inputTokens = usage.PromptCacheMissTokens
	} else if usage.PromptCacheHitTokens > 0 {
		inputTokens = usage.PromptTokens - usage.PromptCacheHitTokens
	}
	if inputTokens < 0 {
		inputTokens = 0
	}
	totalTokens := usage.TotalTokens
	if totalTokens <= 0 {
		totalTokens = inputTokens + usage.PromptCacheHitTokens + usage.CompletionTokens
	}
	return types.TokenUsage{
		InputTokens:    uint32FromNonNegativeInt(inputTokens),
		OutputTokens:   uint32FromNonNegativeInt(usage.CompletionTokens),
		CacheReadInput: uint32FromNonNegativeInt(usage.PromptCacheHitTokens),
		TotalTokens:    uint32FromNonNegativeInt(totalTokens),
	}
}
```

- [ ] **Step 4: Run parser tests**

Run:

```bash
go test ./internal/api -run 'TestParseDeepSeekChatCompletionResponse' -count=1
```

Expected: PASS.

- [ ] **Step 5: Run all DeepSeek tests so far**

Run:

```bash
go test ./internal/api -run 'TestDeepSeek|TestParseDeepSeek' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit Task 3**

Run:

```bash
git add go/internal/api/deepseek.go go/internal/api/deepseek_test.go
git commit -m "feat(api): parse deepseek reasoning and usage"
```

Expected: commit succeeds.

## Task 4: DeepSeek streaming parser and `StreamMessage`

**Files:**
- Modify: `go/internal/api/deepseek.go`
- Modify: `go/internal/api/deepseek_test.go`

- [ ] **Step 1: Write failing streaming tests**

Append these tests:

```go
func collectAssistantEventsForTest(ch <-chan types.AssistantEvent) []types.AssistantEvent {
	var events []types.AssistantEvent
	for event := range ch {
		events = append(events, event)
	}
	return events
}

func TestDeepSeekStreamMessageReasoningContentAndUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"think\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"answer\"},\"finish_reason\":\"stop\"}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":4,\"total_tokens\":9,\"prompt_cache_hit_tokens\":2,\"prompt_cache_miss_tokens\":3}}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	client := NewDeepSeekClient("secret").WithBaseURL(server.URL)
	ch, err := client.StreamMessage([]types.ConversationMessage{types.NewUserText("hi")}, SendOptions{})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	events := collectAssistantEventsForTest(ch)
	if events[0].Type != types.EventMessageStart {
		t.Fatalf("first event = %#v", events[0])
	}
	foundReasoning := false
	foundUsage := false
	for _, event := range events {
		if event.Type == types.EventReasoningDelta && event.TextDelta == "think" {
			foundReasoning = true
		}
		if event.Type == types.EventUsage && event.Usage != nil && event.Usage.TotalTokens == 9 {
			foundUsage = true
		}
	}
	if !foundReasoning {
		t.Fatalf("reasoning event missing: %#v", events)
	}
	if !foundUsage {
		t.Fatalf("usage event missing: %#v", events)
	}
	if textFromAssistantEvents(events) != "answer" {
		t.Fatalf("text = %q", textFromAssistantEvents(events))
	}
}

func TestDeepSeekStreamMessageMalformedSSEEmitsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {not-json}\n\n"))
	}))
	defer server.Close()
	client := NewDeepSeekClient("secret").WithBaseURL(server.URL)
	ch, err := client.StreamMessage([]types.ConversationMessage{types.NewUserText("hi")}, SendOptions{})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	events := collectAssistantEventsForTest(ch)
	if len(events) == 0 || events[len(events)-1].Type != "error" {
		t.Fatalf("events = %#v, want final error", events)
	}
}
```

- [ ] **Step 2: Run streaming tests and verify failure**

Run:

```bash
go test ./internal/api -run 'TestDeepSeekStreamMessage' -count=1
```

Expected: FAIL because `StreamMessage` is not implemented.

- [ ] **Step 3: Implement streaming structs and `StreamMessage`**

Add these definitions and methods to `go/internal/api/deepseek.go`:

```go
type deepSeekChatCompletionChunk struct {
	ID      string                `json:"id"`
	Choices []deepSeekChunkChoice `json:"choices"`
	Usage   *deepSeekUsage        `json:"usage,omitempty"`
}

type deepSeekChunkChoice struct {
	Delta        deepSeekChunkDelta `json:"delta"`
	FinishReason string             `json:"finish_reason,omitempty"`
}

type deepSeekChunkDelta struct {
	Role             string          `json:"role,omitempty"`
	Content          string          `json:"content,omitempty"`
	ReasoningContent string          `json:"reasoning_content,omitempty"`
	ToolCalls        []deltaToolCall `json:"tool_calls,omitempty"`
}

type deepSeekStreamToolState struct {
	id          string
	name        string
	arguments   strings.Builder
	started     bool
	stopped     bool
	emittedLen  int
}

func (c *DeepSeekClient) StreamMessage(messages []types.ConversationMessage, opts SendOptions) (<-chan types.AssistantEvent, error) {
	body, err := c.buildChatCompletionRequest(messages, opts, true)
	if err != nil {
		events := make(chan types.AssistantEvent, 1)
		events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("build request: %v", err)}
		close(events)
		return events, nil
	}
	resp, err := c.doRawRequest(body)
	if err != nil {
		events := make(chan types.AssistantEvent, 1)
		events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("request failed: %v", err)}
		close(events)
		return events, nil
	}
	if resp.StatusCode >= 400 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		events := make(chan types.AssistantEvent, 1)
		events <- types.AssistantEvent{Type: "error", TextDelta: parseErrorResponse(resp.StatusCode, string(bodyBytes), "DeepSeek").Error()}
		close(events)
		return events, nil
	}
	events := make(chan types.AssistantEvent, 64)
	go func() {
		defer close(events)
		defer resp.Body.Close()
		if err := parseDeepSeekStream(resp.Body, events); err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("stream error: %v", err)}
		}
	}()
	return events, nil
}

func parseDeepSeekStream(r io.Reader, events chan<- types.AssistantEvent) error {
	messageStarted := false
	textStarted := false
	stopReason := "end_turn"
	usage := types.TokenUsage{}
	toolStates := map[uint32]deepSeekStreamToolState{}
	finished := false
	err := forEachStreamLine(r, func(line string) (bool, error) {
		line = strings.TrimSpace(line)
		if line == "" {
			return true, nil
		}
		if !strings.HasPrefix(line, "data:") {
			return true, nil
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			finished = true
			return false, nil
		}
		var chunk deepSeekChatCompletionChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return false, fmt.Errorf("SSE parse error: %w", err)
		}
		if !messageStarted {
			messageStarted = true
			events <- types.NewMessageStartEvent()
		}
		if chunk.Usage != nil {
			usage = deepSeekUsageToTokenUsage(chunk.Usage)
			events <- types.NewUsageEvent(usage)
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.ReasoningContent != "" {
				events <- types.NewReasoningDeltaEvent(choice.Delta.ReasoningContent)
			}
			if choice.Delta.Content != "" {
				textStarted = true
				events <- types.NewTextDeltaEvent(choice.Delta.Content)
			}
			processDeepSeekDeltaToolCalls(choice.Delta.ToolCalls, choice.FinishReason, toolStates, events)
			if choice.FinishReason != "" {
				stopReason = normalizeFinishReason(choice.FinishReason)
			}
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	if messageStarted && textStarted {
		events <- types.NewContentBlockStopEvent(0)
	}
	for _, state := range toolStates {
		if state.started && !state.stopped {
			events <- types.AssistantEvent{Type: types.EventToolUseStop, ToolUseID: state.id}
		}
	}
	if messageStarted || finished {
		events <- types.NewMessageDeltaEvent(stopReason, usage)
		events <- types.NewMessageStopEvent()
	}
	return nil
}

func processDeepSeekDeltaToolCalls(calls []deltaToolCall, finishReason string, states map[uint32]deepSeekStreamToolState, events chan<- types.AssistantEvent) {
	for _, tc := range calls {
		state := states[tc.Index]
		if tc.ID != "" {
			state.id = tc.ID
		}
		if tc.Function.Name != "" {
			state.name = tc.Function.Name
		}
		if tc.Function.Arguments != "" {
			state.arguments.WriteString(tc.Function.Arguments)
		}
		if !state.started && state.id != "" && state.name != "" {
			state.started = true
			events <- types.NewToolUseEvent(state.id, state.name, "")
		}
		if state.started {
			args := state.arguments.String()
			if len(args) > state.emittedLen {
				events <- types.NewToolUseEvent(state.id, state.name, args[state.emittedLen:])
				state.emittedLen = len(args)
			}
		}
		if finishReason == "tool_calls" && state.started && !state.stopped {
			state.stopped = true
			events <- types.AssistantEvent{Type: types.EventToolUseStop, ToolUseID: state.id}
		}
		states[tc.Index] = state
	}
}
```

- [ ] **Step 4: Run streaming tests**

Run:

```bash
go test ./internal/api -run 'TestDeepSeekStreamMessage' -count=1
```

Expected: PASS.

- [ ] **Step 5: Run all dedicated DeepSeek tests**

Run:

```bash
go test ./internal/api -run 'TestDeepSeek|TestParseDeepSeek' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit Task 4**

Run:

```bash
git add go/internal/api/deepseek.go go/internal/api/deepseek_test.go
git commit -m "feat(api): stream deepseek chat completions"
```

Expected: commit succeeds.

## Task 5: Wire app-level `Client` dispatch to `DeepSeekClient`

**Files:**
- Modify: `go/internal/api/client.go`
- Modify: `go/internal/api/client_test.go`

- [ ] **Step 1: Write failing app-level dispatch test**

Add this test to `go/internal/api/client_test.go`:

```go
func TestClientDeepSeekProviderUsesDedicatedChatCompletionsClient(t *testing.T) {
	var path string
	var body map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"think\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"done\"},\"finish_reason\":\"stop\"}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	provider := "deepseek"
	cfg := minimalRuntimeConfigForTest(t)
	cfg.FeatureConfig.DefaultProvider = &provider
	cfg.FeatureConfig.APIKey = "secret"
	cfg.FeatureConfig.BaseURL = &server.URL
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{types.NewUserText("hi")}, SendOptions{MaxTokens: 10})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	events := collectAssistantEventsForTest(eventsCh)
	if path != "/chat/completions" {
		t.Fatalf("path = %q, want /chat/completions", path)
	}
	if body["model"] != DefaultDeepSeekModel {
		t.Fatalf("model = %v, want %q", body["model"], DefaultDeepSeekModel)
	}
	thinking := body["thinking"].(map[string]interface{})
	if thinking["type"] != "enabled" {
		t.Fatalf("thinking = %#v", thinking)
	}
	if textFromAssistantEvents(events) != "done" {
		t.Fatalf("events = %#v", events)
	}
	foundReasoning := false
	for _, event := range events {
		if event.Type == types.EventReasoningDelta && event.TextDelta == "think" {
			foundReasoning = true
		}
	}
	if !foundReasoning {
		t.Fatalf("reasoning event missing: %#v", events)
	}
}
```

If `minimalRuntimeConfigForTest` does not exist in `client_test.go`, add this helper using the same minimal config fields used by neighboring tests instead of introducing a duplicate incompatible helper.

- [ ] **Step 2: Run dispatch test and verify failure**

Run:

```bash
go test ./internal/api -run TestClientDeepSeekProviderUsesDedicatedChatCompletionsClient -count=1
```

Expected: FAIL because `Client.SendMessage` still routes DeepSeek through the generic OpenAI-compatible path and does not use dedicated DeepSeek parsing.

- [ ] **Step 3: Default DeepSeek model in `NewClient`**

In `go/internal/api/client.go`, update model default selection after provider resolution:

```go
	model := "claude-sonnet-4-20250514" // default
	if provider == config.ProviderDeepSeek {
		model = DefaultDeepSeekModel
	}
	if preferVMLX {
		model = DefaultVMLXModel
	}
```

Keep the existing explicit `cfg.FeatureConfig.Model` override after this block.

- [ ] **Step 4: Add a DeepSeek adapter constructor helper**

Add this helper near other client helper methods in `client.go`:

```go
func (c *Client) deepSeekClient() *DeepSeekClient {
	apiKey := c.apiKey
	if strings.TrimSpace(apiKey) == "" && strings.TrimSpace(c.apiKeyEnv) != "" {
		apiKey = os.Getenv(c.apiKeyEnv)
	}
	return NewDeepSeekClient(apiKey).WithBaseURL(c.baseURL).WithRetryPolicy(DefaultMaxRetries, DefaultInitialBackoff, DefaultMaxBackoff)
}
```

If `os` is not already imported in `client.go`, add it.

- [ ] **Step 5: Route `SendMessage` streaming through DeepSeek**

In `Client.SendMessage`, before `reqBody, err := c.buildRequest(messages, opts)`, add a branch:

```go
		if c.provider == config.ProviderDeepSeek {
			deepSeekOpts := opts
			if deepSeekOpts.Model == "" {
				deepSeekOpts.Model = model
			}
			if err := PreflightMessageRequest(&MessageRequest{
				Model:                  model,
				MaxTokens:              uint32(effectiveMaxTokens(opts.MaxTokens)),
				Messages:               messagesToInputMessages(messages),
				EffectiveContextWindow: opts.EffectiveContextWindow,
			}); err != nil {
				events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("preflight check failed: %v", err)}
				return
			}
			ch, err := c.deepSeekClient().StreamMessage(messages, deepSeekOpts)
			if err != nil {
				events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("API error: %v", err)}
				return
			}
			for event := range ch {
				events <- event
			}
			return
		}
```

This branch returns after forwarding DeepSeek events because `DeepSeekClient.StreamMessage` emits its own `message_stop`.

- [ ] **Step 6: Route `GenerateText` through DeepSeek non-streaming**

In `Client.GenerateText`, after model resolution and before building the generic request, add:

```go
	if c.provider == config.ProviderDeepSeek {
		deepSeekOpts := opts
		if deepSeekOpts.Model == "" {
			deepSeekOpts.Model = model
		}
		events, err := c.deepSeekClient().SendMessage(messages, deepSeekOpts)
		if err != nil {
			return "", err
		}
		return textFromAssistantEvents(events), nil
	}
```

- [ ] **Step 7: Run app-level dispatch test**

Run:

```bash
go test ./internal/api -run TestClientDeepSeekProviderUsesDedicatedChatCompletionsClient -count=1
```

Expected: PASS.

- [ ] **Step 8: Run focused provider routing tests**

Run:

```bash
go test ./internal/api -run 'TestClientDeepSeek|TestProvider|TestResolveConfiguredProvider|TestProviderFromEndpointType' -count=1
```

Expected: PASS. If a named test pattern does not match any tests, Go will still report package success.

- [ ] **Step 9: Commit Task 5**

Run:

```bash
git add go/internal/api/client.go go/internal/api/client_test.go
git commit -m "feat(api): route deepseek through dedicated client"
```

Expected: commit succeeds.

## Task 6: Compatibility cleanup and model-list behavior

**Files:**
- Modify: `go/internal/api/client.go`
- Modify: `go/internal/api/client_test.go`
- Modify: `go/internal/api/model_suggestions.go`
- Modify only if required: `go/internal/api/openai_compat.go`

- [ ] **Step 1: Write compatibility tests for aliases and env base URL**

Add tests to `go/internal/api/client_test.go`:

```go
func TestDeepSeekDefaultModelWhenProviderSelected(t *testing.T) {
	provider := "deepseek"
	cfg := minimalRuntimeConfigForTest(t)
	cfg.FeatureConfig.DefaultProvider = &provider
	cfg.FeatureConfig.APIKey = "secret"
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client.Model() != DefaultDeepSeekModel {
		t.Fatalf("model = %q, want %q", client.Model(), DefaultDeepSeekModel)
	}
}

func TestDeepSeekBaseURLFromEnv(t *testing.T) {
	provider := "deepseek"
	t.Setenv("DEEPSEEK_BASE_URL", "https://deepseek.example.test")
	cfg := minimalRuntimeConfigForTest(t)
	cfg.FeatureConfig.DefaultProvider = &provider
	cfg.FeatureConfig.APIKey = "secret"
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client.BaseURL() != "https://deepseek.example.test" {
		t.Fatalf("base URL = %q", client.BaseURL())
	}
}
```

- [ ] **Step 2: Run compatibility tests**

Run:

```bash
go test ./internal/api -run 'TestDeepSeek(DefaultModel|BaseURLFromEnv)' -count=1
```

Expected: PASS if earlier wiring handled defaults correctly; otherwise FAIL with exact mismatch.

- [ ] **Step 3: Keep OpenAI-compatible DeepSeek constants unless tests require removal**

Do not remove this existing `openai_compat.go` function in this pass:

```go
func (c *OpenAiCompatConfig) deepseek() OpenAiCompatConfig {
	return OpenAiCompatConfig{
		ProviderName:        "DeepSeek",
		APIKeyEnv:           "DEEPSEEK_API_KEY",
		BaseURLEnv:          "DEEPSEEK_BASE_URL",
		DefaultBaseURL:      DefaultDeepSeekBaseURL,
		MaxRequestBodyBytes: DeepSeekMaxRequestBodyBytes,
	}
}
```

This preserves backward compatibility for tests or utility paths that instantiate the generic OpenAI-compatible client directly.

- [ ] **Step 4: Verify model-list endpoint behavior**

Run:

```bash
go test ./internal/api -run 'TestProviderModels|TestFetchProviderModels|TestProviderModelSelectionError|TestDeepSeek' -count=1
```

Expected: PASS. If a current in-flight change in `model_suggestions.go` changes DeepSeek models endpoint behavior, keep the endpoint as `strings.TrimRight(baseURL, "/") + "/models"` unless a failing test proves DeepSeek requires a different endpoint.

- [ ] **Step 5: Commit Task 6**

Run:

```bash
git add go/internal/api/client.go go/internal/api/client_test.go go/internal/api/model_suggestions.go go/internal/api/openai_compat.go
git commit -m "test(api): cover deepseek provider compatibility"
```

Expected: commit succeeds. If `model_suggestions.go` or `openai_compat.go` was not changed, omit it from `git add`.

## Task 7: Final verification and regression pass

**Files:**
- Modify only if required by failures: `go/internal/api/deepseek.go`, `go/internal/api/client.go`, tests touched above

- [ ] **Step 1: Run gofmt**

Run:

```bash
gofmt -w go/internal/api/deepseek.go go/internal/api/deepseek_test.go go/internal/api/client.go go/internal/api/client_test.go go/internal/api/request_types.go go/internal/api/model_suggestions.go
```

Expected: command exits 0. If a file listed here does not exist or was not changed, remove it from the command and rerun.

- [ ] **Step 2: Run all API tests**

Run:

```bash
go test ./internal/api -count=1
```

Expected: PASS.

- [ ] **Step 3: Run all Go tests if API tests pass**

Run:

```bash
go test ./... -count=1
```

Expected: PASS. If unrelated packages fail because of local environment services or known flaky integration tests, capture the exact failure output and still ensure `go test ./internal/api -count=1` passes.

- [ ] **Step 4: Inspect changed files**

Run:

```bash
git status --short
git diff -- go/internal/api/deepseek.go go/internal/api/deepseek_test.go go/internal/api/client.go go/internal/api/client_test.go go/internal/api/request_types.go go/internal/api/model_suggestions.go
```

Expected: only intended implementation/test files are modified, and diff contains no secrets or debug prints.

- [ ] **Step 5: Final commit**

If Step 2 passes and all intended changes are committed except final formatting/fixes, run:

```bash
git add go/internal/api/deepseek.go go/internal/api/deepseek_test.go go/internal/api/client.go go/internal/api/client_test.go go/internal/api/request_types.go go/internal/api/model_suggestions.go
git commit -m "test(api): verify deepseek dedicated client"
```

Expected: commit succeeds. If there are no uncommitted changes after previous task commits, do not create an empty commit.

## Self-review checklist

- Spec coverage:
  - Dedicated `go/internal/api/deepseek.go`: Tasks 1-4.
  - Streaming and non-streaming chat completions: Tasks 2 and 4.
  - DeepSeek defaults and env variables: Tasks 1, 2, and 6.
  - Thinking mode and reasoning content: Tasks 1, 3, and 4.
  - Tool calls and tool choice: Tasks 1, 3, and 4.
  - JSON output: Task 1.
  - Streamed usage chunks: Task 4.
  - App-level provider dispatch: Task 5.
  - Compatibility and regression tests: Tasks 6 and 7.
- Placeholder scan: This plan contains no `TBD`, no empty implementation instructions, and no unexpanded test-writing steps.
- Type consistency:
  - Events use existing `types.EventReasoningDelta`, `types.NewReasoningDeltaEvent`, `types.NewTextDeltaEvent`, `types.NewUsageEvent`, `types.NewMessageDeltaEvent`, and `types.NewMessageStopEvent`.
  - Usage maps to existing `types.TokenUsage` fields: `InputTokens`, `OutputTokens`, `CacheReadInput`, and `TotalTokens`.
  - Tools use existing `ToolDef`, `ToolChoice`, `openAICompatibleTools`, `openAICompatibleToolChoice`, `translateMessage`, and `sanitizeToolMessagePairing`.
