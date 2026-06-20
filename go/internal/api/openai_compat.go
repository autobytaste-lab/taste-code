// OpenAI-compatible API adapter supporting X.AI, DashScope, and custom endpoints. Handles auth, request construction, and SSE streaming with provider-specific quirks.
package api

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// OpenAI-compatible provider configuration constants.
const (
	DefaultXAIBaseURL       = "https://api.x.ai/v1"
	DefaultOpenAIBaseURL    = "https://api.openai.com/v1"
	DefaultDashScopeBaseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"

	// Provider-specific request body size limits in bytes.
	XAIMaxRequestBodyBytes       = 52_428_800  // 50MB
	OpenAIMaxRequestBodyBytes    = 104_857_600 // 100MB
	DashScopeMaxRequestBodyBytes = 6_291_456   // 6MB (observed limit)

	DefaultInitialBackoff = time.Second
	DefaultMaxBackoff     = 128 * time.Second
	DefaultMaxRetries     = uint32(8)

	requestIDHeader    = "request-id"
	altRequestIDHeader = "x-request-id"
)

// OpenAiCompatConfig holds configuration for an OpenAI-compatible provider.
type OpenAiCompatConfig struct {
	ProviderName        string
	APIKeyEnv           string
	BaseURLEnv          string
	DefaultBaseURL      string
	MaxRequestBodyBytes int
}

func (c *OpenAiCompatConfig) xai() OpenAiCompatConfig {
	return OpenAiCompatConfig{
		ProviderName:        "xAI",
		APIKeyEnv:           "XAI_API_KEY",
		BaseURLEnv:          "XAI_BASE_URL",
		DefaultBaseURL:      DefaultXAIBaseURL,
		MaxRequestBodyBytes: XAIMaxRequestBodyBytes,
	}
}

func (c *OpenAiCompatConfig) openai() OpenAiCompatConfig {
	return OpenAiCompatConfig{
		ProviderName:        "OpenAI",
		APIKeyEnv:           "OPENAI_API_KEY",
		BaseURLEnv:          "OPENAI_BASE_URL",
		DefaultBaseURL:      DefaultOpenAIBaseURL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}
}

func (c *OpenAiCompatConfig) dashscope() OpenAiCompatConfig {
	return OpenAiCompatConfig{
		ProviderName:        "DashScope",
		APIKeyEnv:           "DASHSCOPE_API_KEY",
		BaseURLEnv:          "DASHSCOPE_BASE_URL",
		DefaultBaseURL:      DefaultDashScopeBaseURL,
		MaxRequestBodyBytes: DashScopeMaxRequestBodyBytes,
	}
}

// OpenAiCompatClient is an LLM client for OpenAI-compatible APIs (OpenAI, xAI, DashScope).
type OpenAiCompatClient struct {
	httpClient     *http.Client
	apiKey         string
	config         OpenAiCompatConfig
	baseURL        string
	maxRetries     uint32
	initialBackoff time.Duration
	maxBackoff     time.Duration
}

// NewOpenAiCompatClient creates a new OpenAI-compatible client.
func NewOpenAiCompatClient(apiKey string, config OpenAiCompatConfig) *OpenAiCompatClient {
	return &OpenAiCompatClient{
		httpClient:     newSharedHTTPClient(),
		apiKey:         apiKey,
		config:         config,
		baseURL:        readBaseURLOrDefault(config),
		maxRetries:     DefaultMaxRetries,
		initialBackoff: DefaultInitialBackoff,
		maxBackoff:     DefaultMaxBackoff,
	}
}

// NewOpenAiCompatClientFromEnv creates a client reading credentials from environment.
func NewOpenAiCompatClientFromEnv(config OpenAiCompatConfig) (*OpenAiCompatClient, error) {
	apiKey := os.Getenv(config.APIKeyEnv)
	if apiKey == "" {
		val, err := DotEnvValue(config.APIKeyEnv)
		if err != nil || val == "" {
			return nil, MissingCredentials(
				config.ProviderName,
				[]string{config.APIKeyEnv},
			)
		}
		apiKey = val
	}
	return NewOpenAiCompatClient(apiKey, config), nil
}

// WithBaseURL sets a custom base URL.
func (c *OpenAiCompatClient) WithBaseURL(baseURL string) *OpenAiCompatClient {
	c.baseURL = baseURL
	return c
}

// WithRetryPolicy sets retry parameters.
func (c *OpenAiCompatClient) WithRetryPolicy(maxRetries uint32, initialBackoff, maxBackoff time.Duration) *OpenAiCompatClient {
	c.maxRetries = maxRetries
	c.initialBackoff = initialBackoff
	c.maxBackoff = maxBackoff
	return c
}

// BaseURL returns the configured base URL.
func (c *OpenAiCompatClient) BaseURL() string { return c.baseURL }

// SendMessage sends a non-streaming request with retry logic.
func (c *OpenAiCompatClient) SendMessage(messages []types.ConversationMessage, opts SendOptions) ([]types.AssistantEvent, error) {
	body, err := c.buildChatCompletionRequest(messages, opts, false)
	if err != nil {
		return nil, err
	}

	var lastErr *ApiError
	attempts := uint32(0)

	for attempts <= c.maxRetries+1 {
		attempts++
		resp, err := c.doRawRequest(body)
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode >= 400 {
				bodyBytes, _ := io.ReadAll(resp.Body)
				apiErr := parseErrorResponse(resp.StatusCode, string(bodyBytes), c.config.ProviderName)
				if apiErr.IsRetryable() && attempts <= c.maxRetries+1 {
					lastErr = apiErr
					time.Sleep(c.jitteredBackoff(attempts))
					continue
				}
				return nil, apiErr
			}

			bodyBytes, _ := io.ReadAll(resp.Body)
			events, err := parseChatCompletionResponse(string(bodyBytes), opts.MaxTokens)
			if err != nil {
				return nil, JsonError(c.config.ProviderName, c.baseURL, string(bodyBytes[:min(len(bodyBytes), 200)]), err)
			}

			// Extract request ID from headers
			reqID := resp.Header.Get(requestIDHeader)
			if reqID == "" {
				reqID = resp.Header.Get(altRequestIDHeader)
			}
			for _, e := range events {
				if e.Type == "message_start" && reqID != "" {
					e.RequestID = &reqID
				}
			}
			return events, nil
		}

		apiErr := HttpError(err.Error())
		if apiErr.IsRetryable() && attempts <= c.maxRetries+1 {
			lastErr = apiErr
			time.Sleep(c.jitteredBackoff(attempts))
			continue
		}
		return nil, apiErr
	}

	return nil, RetriesExhausted(attempts, lastErr)
}

// StreamMessage streams a chat completion request with retry logic.
func (c *OpenAiCompatClient) StreamMessage(messages []types.ConversationMessage, opts SendOptions) (<-chan types.AssistantEvent, error) {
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
		apiErr := parseErrorResponse(resp.StatusCode, string(bodyBytes), c.config.ProviderName)
		events := make(chan types.AssistantEvent, 1)
		events <- types.AssistantEvent{Type: "error", TextDelta: apiErr.Error()}
		close(events)
		return events, nil
	}

	requestID := resp.Header.Get(requestIDHeader)
	if requestID == "" {
		requestID = resp.Header.Get(altRequestIDHeader)
	}

	events := make(chan types.AssistantEvent, 64)
	go func() {
		defer close(events)
		defer resp.Body.Close()
		streamer := newOpenAISSEMParser(c.config.ProviderName, c.baseURL, requestID)
		err := streamer.parseStream(resp.Body, events)
		if err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("stream error: %v", err)}
		}
	}()

	return events, nil
}

// doRawRequest performs a single HTTP POST with retry-aware body size check.
func (c *OpenAiCompatClient) doRawRequest(body []byte) (*http.Response, error) {
	// Pre-flight: check request body size against provider limits
	if len(body) > c.config.MaxRequestBodyBytes {
		return nil, RequestBodySizeExceeded(len(body), c.config.MaxRequestBodyBytes, c.config.ProviderName)
	}

	url := chatCompletionsEndpoint(c.baseURL)
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, HttpError(err.Error())
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, IoError(err)
	}
	return resp, nil
}

// backoffForAttempt returns the base exponential backoff for an attempt.
func (c *OpenAiCompatClient) backoffForAttempt(attempt uint32) time.Duration {
	multiplier := uint32(1) << max(0, attempt-1)
	delay := c.initialBackoff * time.Duration(multiplier)
	if delay > c.maxBackoff {
		return c.maxBackoff
	}
	return delay
}

// jitteredBackoff returns the backoff with added jitter.
func (c *OpenAiCompatClient) jitteredBackoff(attempt uint32) time.Duration {
	base := c.backoffForAttempt(attempt)
	if base == 0 {
		return 0
	}
	jitter := time.Duration(rand.Int63n(int64(base)))
	return base + jitter
}

// --- Request building ---

func (c *OpenAiCompatClient) buildChatCompletionRequest(messages []types.ConversationMessage, opts SendOptions, stream bool) ([]byte, error) {
	wireModel := opts.Model
	if wireModel == "" {
		wireModel = c.config.DefaultBaseURL
	}
	wireModel = stripRoutingPrefix(wireModel)

	// Build messages array
	var msgArray []map[string]interface{}

	// System prompt
	if opts.SystemPrompt != "" {
		msgArray = append(msgArray, map[string]interface{}{
			"role":    "system",
			"content": opts.SystemPrompt,
		})
	}

	for _, msg := range messages {
		msgArray = append(msgArray, translateMessage(&msg, wireModel)...)
	}

	// Sanitize: drop orphaned tool messages
	msgArray = sanitizeToolMessagePairing(msgArray)

	// Determine max_tokens key based on model name
	maxTokensKey := "max_tokens"
	if strings.HasPrefix(wireModel, "gpt-5") {
		maxTokensKey = "max_completion_tokens"
	}
	maxTokens := effectiveMaxTokens(opts.MaxTokens)

	payload := map[string]interface{}{
		"model":      wireModel,
		maxTokensKey: maxTokens,
		"messages":   msgArray,
		"stream":     stream,
	}
	if len(opts.Tools) > 0 {
		payload["tools"] = openAICompatibleTools(opts.Tools)
	}
	if opts.ToolChoice != nil {
		payload["tool_choice"] = openAICompatibleToolChoice(opts.ToolChoice)
	}

	// Add tuning parameters only for non-reasoning models
	if !isReasoningModel(wireModel) {
		if opts.Temperature != nil {
			payload["temperature"] = *opts.Temperature
		}
	}

	// OpenAI-specific: include stream usage opt-in
	if stream && c.config.ProviderName == "OpenAI" {
		payload["stream_options"] = map[string]interface{}{"include_usage": true}
	}

	return json.Marshal(payload)
}

func chatCompletionsEndpoint(baseURL string) string {
	return openAICompatibleEndpoint(baseURL, "chat/completions")
}

func openAIResponsesEndpoint(baseURL string) string {
	return openAICompatibleEndpoint(baseURL, "responses")
}

func openAICompatibleModelsEndpoint(baseURL string) string {
	return openAICompatibleEndpoint(baseURL, "models")
}

func openAICompatibleEndpoint(baseURL string, endpoint string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	endpoint = strings.Trim(endpoint, "/")
	if trimmed == "" {
		return "/" + endpoint
	}
	if strings.HasSuffix(trimmed, "/"+endpoint) {
		return trimmed
	}
	if openAICompatibleBaseURLNeedsV1(trimmed) {
		return trimmed + "/v1/" + endpoint
	}
	return trimmed + "/" + endpoint
}

func openAICompatibleBaseURLNeedsV1(baseURL string) bool {
	trimmed := strings.TrimRight(strings.ToLower(strings.TrimSpace(baseURL)), "/")
	if trimmed == "" {
		return false
	}
	if strings.HasSuffix(trimmed, "/v1") || strings.Contains(trimmed, "/v1/") {
		return false
	}
	host := normalizedURLHost(trimmed)
	if strings.HasPrefix(host, "10.") || strings.HasPrefix(host, "192.168.") {
		return true
	}
	for i := 16; i <= 31; i++ {
		if strings.HasPrefix(host, fmt.Sprintf("172.%d.", i)) {
			return true
		}
	}
	return false
}

// --- Message translation ---

func translateMessage(msg *types.ConversationMessage, model string) []map[string]interface{} {
	supportsIsError := !modelRejectsIsErrorField(model)

	switch msg.Role {
	case types.MessageRoleAssistant:
		var text strings.Builder
		var toolCalls []map[string]interface{}

		for _, block := range msg.Blocks {
			switch block.Type {
			case "text":
				text.WriteString(block.Text)
			case "tool_use":
				if block.ToolUseID == "" || block.ToolName == "" {
					continue
				}
				arguments := block.ToolInput
				if strings.TrimSpace(arguments) == "" {
					arguments = "{}"
				}
				toolCalls = append(toolCalls, map[string]interface{}{
					"id":   block.ToolUseID,
					"type": "function",
					"function": map[string]interface{}{
						"name":      block.ToolName,
						"arguments": arguments,
					},
				})
			case "tool_result":
				// Tool results are handled separately
			}
		}

		if text.Len() == 0 && len(toolCalls) == 0 {
			return nil
		}

		result := map[string]interface{}{
			"role":    "assistant",
			"content": text.String(),
		}
		if len(toolCalls) > 0 {
			tcArr := make([]interface{}, len(toolCalls))
			for i, tc := range toolCalls {
				tcArr[i] = tc
			}
			result["tool_calls"] = tcArr
		}
		return []map[string]interface{}{result}

	case types.MessageRoleTool:
		var content strings.Builder
		for _, block := range msg.Blocks {
			if block.Type == "tool_result" {
				if content.Len() > 0 {
					content.WriteString("\n")
				}
				content.WriteString(block.Output)
			}
		}

		result := map[string]interface{}{
			"role":         "tool",
			"tool_call_id": msg.Blocks[0].ToolUseID,
			"content":      content.String(),
		}
		if supportsIsError && len(msg.Blocks) > 0 {
			result["is_error"] = msg.Blocks[0].IsError
		}
		return []map[string]interface{}{result}

	default: // user, system
		var content strings.Builder
		for _, block := range msg.Blocks {
			if block.Type == "text" {
				content.WriteString(block.Text)
			}
		}
		return []map[string]interface{}{{
			"role":    string(msg.Role),
			"content": content.String(),
		}}
	}
}

// sanitizeToolMessagePairing removes orphaned tool messages that have no valid
// preceding assistant message with a matching tool_calls[].id.
func sanitizeToolMessagePairing(messages []map[string]interface{}) []map[string]interface{} {
	dropIndices := make(map[int]bool)

	for i, msg := range messages {
		if role, _ := msg["role"].(string); role != "tool" {
			continue
		}

		toolCallID, _ := msg["tool_call_id"].(string)
		if toolCallID == "" {
			dropIndices[i] = true
			continue
		}

		// Find the nearest preceding non-tool message and its index
		var precedingRole string
		var assistantIdx int = i - 1
		for j := i - 1; j >= 0; j-- {
			r, _ := messages[j]["role"].(string)
			if r != "tool" {
				precedingRole = r
				assistantIdx = j
				break
			}
		}

		// Only apply sanitization when preceding is assistant
		if precedingRole != "assistant" {
			continue
		}

		// Check if the preceding assistant has a matching tool_calls entry
		paired := false
		if tcArr, ok := messages[assistantIdx]["tool_calls"].([]interface{}); ok {
			for _, tc := range tcArr {
				if tcMap, ok := tc.(map[string]interface{}); ok {
					if id, _ := tcMap["id"].(string); id == toolCallID {
						paired = true
						break
					}
				}
			}
		}

		if !paired {
			dropIndices[i] = true
		}
	}

	if len(dropIndices) == 0 {
		return messages
	}

	result := make([]map[string]interface{}, 0, len(messages))
	for i, msg := range messages {
		if !dropIndices[i] {
			result = append(result, msg)
		}
	}
	return result
}

// --- Model detection helpers ---

// isReasoningModel returns true for models that reject tuning parameters.
func isReasoningModel(model string) bool {
	return IsReasoningModel(model)
}

// modelRejectsIsErrorField returns true for models that don't support is_error in tool results.
func modelRejectsIsErrorField(model string) bool {
	return ModelRejectsIsErrorField(model)
}

// stripRoutingPrefix removes provider prefix (e.g., "openai/gpt-4" → "gpt-4").
func stripRoutingPrefix(model string) string {
	return StripRoutingPrefix(model)
}

// readBaseURLOrDefault reads the base URL from env or returns the default.
func readBaseURLOrDefault(config OpenAiCompatConfig) string {
	if url := os.Getenv(config.BaseURLEnv); url != "" {
		return url
	}
	return config.DefaultBaseURL
}

// --- SSE Streaming Parser ---

type openAISSEMParser struct {
	provider  string
	model     string
	requestID string
	buffer    []byte
	state     streamState
}

type streamState struct {
	messageStarted bool
	textStarted    bool
	textFinished   bool
	finished       bool
	stopReason     *string
	usage          *types.TokenUsage
	toolCalls      map[uint32]toolCallState
}

type toolCallState struct {
	index      uint32
	id         string
	name       string
	arguments  strings.Builder
	emittedLen int
	started    bool
	stopped    bool
}

func newOpenAISSEMParser(provider, model, requestID string) *openAISSEMParser {
	return &openAISSEMParser{
		provider:  provider,
		model:     model,
		requestID: requestID,
		buffer:    make([]byte, 0, 1024*1024),
		state: streamState{
			toolCalls: make(map[uint32]toolCallState),
		},
	}
}

func (p *openAISSEMParser) parseStream(body io.ReadCloser, events chan<- types.AssistantEvent) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(p.buffer, len(p.buffer)*2)

	var currentEvent string
	var promptProcessingEndEmitted bool
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			currentEvent = ""
			continue
		}

		if strings.HasPrefix(line, "event:") {
			currentEvent = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			promptProcessingEndEmitted = false
			if currentEvent == "prompt_processing.end" {
				events <- types.AssistantEvent{Type: types.EventPromptProcessingDone}
				promptProcessingEndEmitted = true
			}
			continue
		}

		if !strings.HasPrefix(line, "data:") {
			continue
		}

		dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if currentEvent == "prompt_processing.progress" || currentEvent == "prompt_processing.start" || currentEvent == "prompt_processing.end" {
			if currentEvent == "prompt_processing.end" && !promptProcessingEndEmitted {
				events <- types.AssistantEvent{Type: types.EventPromptProcessingDone}
				promptProcessingEndEmitted = true
			}
			continue
		}
		if dataStr == "[DONE]" {
			break
		}

		// Check for error in stream
		var rawErr struct {
			Error struct {
				Message string  `json:"message"`
				Type    string  `json:"type,omitempty"`
				Code    *uint16 `json:"code,omitempty"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(dataStr), &rawErr); err == nil && rawErr.Error.Message != "" {
			status := 400
			if rawErr.Error.Code != nil {
				status = int(*rawErr.Error.Code)
			}
			return parseErrorResponse(status, dataStr, p.provider)
		}

		var chunk chatCompletionChunk
		if err := json.Unmarshal([]byte(dataStr), &chunk); err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("SSE parse error: %v", err)}
			continue
		}

		p.processChunk(chunk, events)
	}

	if scanner.Err() != nil {
		return scanner.Err()
	}

	// Finalize stream
	p.finalize(events)
	return nil
}

func (p *openAISSEMParser) processChunk(chunk chatCompletionChunk, events chan<- types.AssistantEvent) {
	// Start message if not started
	if !p.state.messageStarted {
		p.state.messageStarted = true
		events <- types.NewMessageStartEvent()
	}

	// Track usage
	if chunk.Usage != nil && (chunk.Usage.PromptTokens > 0 || chunk.Usage.CompletionTokens > 0) {
		p.state.usage = &types.TokenUsage{
			InputTokens:  uint32(chunk.Usage.PromptTokens),
			OutputTokens: uint32(chunk.Usage.CompletionTokens),
		}
	}

	for _, choice := range chunk.Choices {
		delta := choice.Delta

		// Handle text content
		if delta.Content != "" {
			if !p.state.textStarted {
				p.state.textStarted = true
			}
			events <- types.NewTextDeltaEvent(delta.Content)
		}

		// Handle legacy streaming function_call deltas.
		if delta.FunctionCall != nil {
			state, ok := p.state.toolCalls[0]
			if !ok {
				state.index = 0
				state.id = "function_call_0"
				p.state.toolCalls[0] = state
			}
			if delta.FunctionCall.Name != "" {
				state.name = delta.FunctionCall.Name
			}
			if delta.FunctionCall.Arguments != "" {
				state.arguments.WriteString(delta.FunctionCall.Arguments)
			}
			if !state.started && state.id != "" && state.name != "" {
				state.started = true
				events <- types.AssistantEvent{
					Type:      "tool_use",
					ToolUseID: state.id,
					ToolName:  state.name,
					ToolInput: "",
				}
			}
			if state.started && !state.stopped {
				argsStr := state.arguments.String()
				if len(argsStr) > state.emittedLen {
					events <- types.AssistantEvent{
						Type:      "tool_use",
						ToolUseID: state.id,
						ToolName:  state.name,
						ToolInput: argsStr[state.emittedLen:],
					}
					state.emittedLen = len(argsStr)
				}
			}
			if choice.FinishReason == "function_call" && !state.stopped {
				state.stopped = true
				events <- types.AssistantEvent{Type: "tool_use_stop", ToolUseID: state.id}
			}
			p.state.toolCalls[0] = state
		}

		// Handle tool calls
		for _, tc := range delta.ToolCalls {
			state, ok := p.state.toolCalls[tc.Index]
			if !ok {
				state.index = tc.Index
				p.state.toolCalls[tc.Index] = state
			}

			if tc.ID != "" {
				state.id = tc.ID
			}
			if tc.Function.Name != "" {
				state.name = tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				state.arguments.WriteString(tc.Function.Arguments)
			}

			// Emit start event if not started
			if !state.started && state.id != "" && state.name != "" {
				state.started = true
				events <- types.AssistantEvent{
					Type:      "tool_use",
					ToolUseID: state.id,
					ToolName:  state.name,
					ToolInput: "",
				}
			}

			// Emit argument delta if not fully emitted
			if state.started && !state.stopped {
				argsStr := state.arguments.String()
				if len(argsStr) > state.emittedLen {
					events <- types.AssistantEvent{
						Type:      "tool_use",
						ToolUseID: state.id,
						ToolName:  state.name,
						ToolInput: argsStr[state.emittedLen:],
					}
					state.emittedLen = len(argsStr)
				}
			}

			// Emit stop if finish_reason is tool_calls
			if choice.FinishReason == "tool_calls" && !state.stopped {
				state.stopped = true
				events <- types.AssistantEvent{Type: "tool_use_stop", ToolUseID: state.id}
			}

			p.state.toolCalls[tc.Index] = state
		}

		// Handle finish reason
		if choice.FinishReason != "" {
			reason := normalizeFinishReason(choice.FinishReason)
			p.state.stopReason = &reason

			if choice.FinishReason == "tool_calls" || choice.FinishReason == "function_call" {
				for _, state := range p.state.toolCalls {
					if state.started && !state.stopped {
						state.stopped = true
						events <- types.AssistantEvent{Type: "tool_use_stop", ToolUseID: state.id}
					}
				}
			}
		}
	}

	// Emit usage if present in chunk (OpenAI sends it per-chunk with stream_options)
	if chunk.Usage != nil && chunk.Usage.CompletionTokens > 0 {
		events <- types.NewUsageEvent(*p.state.usage)
	}
}

func (p *openAISSEMParser) finalize(events chan<- types.AssistantEvent) {
	if p.state.finished {
		return
	}
	p.state.finished = true

	// Close text block if open
	if p.state.textStarted && !p.state.textFinished {
		p.state.textFinished = true
		events <- types.NewContentBlockStopEvent(0)
	}

	// Close any remaining tool calls
	for _, state := range p.state.toolCalls {
		if !state.started {
			continue
		}
		if !state.stopped {
			state.stopped = true
			events <- types.AssistantEvent{Type: "tool_use_stop", ToolUseID: state.id}
		}
	}

	// Emit message delta with stop reason and usage
	stopReason := "end_turn"
	if p.state.stopReason != nil {
		stopReason = *p.state.stopReason
	}

	usage := types.TokenUsage{InputTokens: 0, OutputTokens: 0}
	if p.state.usage != nil {
		usage = *p.state.usage
	}

	events <- types.NewMessageDeltaEvent(stopReason, usage)
	events <- types.NewMessageStopEvent()
}

// --- Response parsing (non-streaming) ---

func parseChatCompletionResponse(body string, maxTokens int) ([]types.AssistantEvent, error) {
	var resp chatCompletionResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if len(resp.Choices) == 0 {
		return nil, InvalidSseFrame("chat completion response missing choices")
	}

	choice := resp.Choices[0]
	var events []types.AssistantEvent

	// Build content blocks
	for _, tc := range choice.Message.ToolCalls {
		events = append(events, toolUseEventFromResponseToolCall(tc))
	}
	if choice.Message.FunctionCall != nil && strings.TrimSpace(choice.Message.FunctionCall.Name) != "" {
		events = append(events, toolUseEventFromResponseToolCall(responseToolCall{
			ID:       "function_call_0",
			Function: *choice.Message.FunctionCall,
		}))
	}

	if content := textFromOpenAIContent(choice.Message.Content); content != "" {
		events = append(events, types.AssistantEvent{Type: "text_delta", TextDelta: content})
	} else if content := questionFromReasoningContent(choice.Message.ReasoningContent); content != "" {
		events = append(events, types.AssistantEvent{Type: "text_delta", TextDelta: content})
	}

	stopReason := normalizeFinishReason(choice.FinishReason)
	var usage types.TokenUsage
	if resp.Usage != nil {
		usage = types.TokenUsage{
			InputTokens:  uint32(resp.Usage.PromptTokens),
			OutputTokens: uint32(resp.Usage.CompletionTokens),
		}
	}

	events = append(events, types.AssistantEvent{Type: "message_delta", StopReason: stopReason})
	events = append(events, types.AssistantEvent{Type: "usage", TokenUsage: usage})
	events = append(events, types.AssistantEvent{Type: "message_stop"})

	return events, nil
}

func parseToolArguments(arguments string) interface{} {
	var parsed interface{}
	if err := json.Unmarshal([]byte(arguments), &parsed); err != nil {
		return map[string]interface{}{"raw": arguments}
	}
	return parsed
}

func toolUseEventFromResponseToolCall(tc responseToolCall) types.AssistantEvent {
	input := parseToolArguments(tc.Function.Arguments)
	var inputStr string
	if s, ok := input.(string); ok {
		inputStr = s
	} else if b, err := json.Marshal(input); err == nil {
		inputStr = string(b)
	} else {
		inputStr = tc.Function.Arguments
	}
	return types.AssistantEvent{
		Type:      "tool_use",
		ToolUseID: tc.ID,
		ToolName:  tc.Function.Name,
		ToolInput: inputStr,
	}
}

// --- SSE frame parsing (lower-level, for raw chunk processing) ---

func nextSSEFrame(buffer *[]byte) string {
	sep := bytes.Index(*buffer, []byte("\n\n"))
	if sep < 0 {
		sep = bytes.Index(*buffer, []byte("\r\n\r\n"))
		if sep < 0 {
			return ""
		}
		sep += 2 // skip \r\n
	}

	frame := string((*buffer)[:sep])
	*buffer = (*buffer)[sep+2:]
	return frame
}

// --- HTTP error parsing ---

func parseErrorResponse(status int, body string, provider string) *ApiError {
	var parsedErr struct {
		Error struct {
			Message string  `json:"message"`
			Type    string  `json:"type,omitempty"`
			Code    *uint16 `json:"code,omitempty"`
		} `json:"error"`
	}

	if err := json.Unmarshal([]byte(body), &parsedErr); err == nil && parsedErr.Error.Message != "" {
		statusCode := status
		if parsedErr.Error.Code != nil {
			statusCode = int(*parsedErr.Error.Code)
		}
		retryable := isRetryableStatus(statusCode)
		return Api(
			statusCode,
			"",
			parsedErr.Error.Type,
			parsedErr.Error.Message,
			body,
			retryable,
			suggestedActionForStatus(statusCode),
		)
	}

	msg := http.StatusText(status)
	if msg == "" || status >= 500 {
		msg = body
	}
	return Api(status, "", "", msg, body, isRetryableStatus(status), suggestedActionForStatus(status))
}

func suggestedActionForStatus(status int) *string {
	var action string
	switch status {
	case 401:
		action = "Check API key is set correctly and has not expired"
	case 403:
		action = "Verify API key has required permissions for this operation"
	case 413:
		action = "Reduce prompt size or context window before retrying"
	case 429:
		action = "Wait a moment before retrying; consider reducing request rate"
	case 500:
		action = "Provider server error - retry after a brief wait"
	default:
		if status >= 502 && status <= 504 {
			action = "Provider gateway error - retry after a brief wait"
		}
	}
	if action != "" {
		return &action
	}
	return nil
}

func normalizeFinishReason(reason string) string {
	switch reason {
	case "stop":
		return "end_turn"
	case "tool_calls", "function_call":
		return "tool_use"
	default:
		return reason
	}
}

// --- JSON types for OpenAI-compatible API ---

type chatCompletionResponse struct {
	ID      string       `json:"id"`
	Model   string       `json:"model"`
	Choices []chatChoice `json:"choices"`
	Usage   *openAiUsage `json:"usage,omitempty"`
}

type chatChoice struct {
	Message      chatMessage `json:"message"`
	FinishReason string      `json:"finish_reason,omitempty"`
}

type chatMessage struct {
	Role             string                `json:"role"`
	Content          json.RawMessage       `json:"content,omitempty"`
	ReasoningContent string                `json:"reasoning_content,omitempty"`
	ToolCalls        []responseToolCall    `json:"tool_calls,omitempty"`
	FunctionCall     *responseToolFunction `json:"function_call,omitempty"`
}

type responseToolCall struct {
	ID       string               `json:"id"`
	Function responseToolFunction `json:"function"`
}

type responseToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type openAiUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type chatCompletionChunk struct {
	ID      string        `json:"id"`
	Model   *string       `json:"model,omitempty"`
	Choices []chunkChoice `json:"choices"`
	Usage   *openAiUsage  `json:"usage,omitempty"`
}

type chunkChoice struct {
	Delta        chunkDelta `json:"delta"`
	FinishReason string     `json:"finish_reason,omitempty"`
}

type chunkDelta struct {
	Role         string          `json:"role,omitempty"`
	Content      string          `json:"content,omitempty"`
	ToolCalls    []deltaToolCall `json:"tool_calls"`
	FunctionCall *deltaFunction  `json:"function_call,omitempty"`
}

type deltaToolCall struct {
	Index    uint32        `json:"index"`
	ID       string        `json:"id,omitempty"`
	Function deltaFunction `json:"function"`
}

type deltaFunction struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

// --- Jitter counter for retry decorrelation ---

var jitterCounter atomic.Uint64

func jitterForBase(base time.Duration) time.Duration {
	baseNanos := uint64(base.Nanoseconds())
	if baseNanos == 0 {
		return 0
	}

	rawNanos := uint64(time.Now().UnixNano())
	tick := jitterCounter.Add(1) - 1
	mixed := rawNanos + tick + 0x9E37_79B9_7F4A_7C15
	mixed ^= mixed >> 30
	mixed *= 0xBF58_476D_1CE4_E5B9
	mixed ^= mixed >> 27
	mixed *= 0x94D0_49BB_1331_11EB
	mixed ^= mixed >> 31

	jitterNanos := mixed % (baseNanos + 1)
	return time.Duration(jitterNanos)
}
