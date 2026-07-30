// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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
	DefaultDeepSeekModel = "deepseek-v4-pro"
	DeepSeekAPIKeyEnv    = "DEEPSEEK_API_KEY"
	DeepSeekBaseURLEnv   = "DEEPSEEK_BASE_URL"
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
	Model            string                   `json:"model"`
	Messages         []map[string]interface{} `json:"messages"`
	MaxTokens        int                      `json:"max_tokens,omitempty"`
	Stream           bool                     `json:"stream"`
	StreamOptions    map[string]bool          `json:"stream_options,omitempty"`
	Temperature      *float64                 `json:"temperature,omitempty"`
	TopP             *float64                 `json:"top_p,omitempty"`
	FrequencyPenalty *float64                 `json:"frequency_penalty,omitempty"`
	PresencePenalty  *float64                 `json:"presence_penalty,omitempty"`
	Stop             []string                 `json:"stop,omitempty"`
	Thinking         map[string]interface{}   `json:"thinking,omitempty"`
	ResponseFormat   map[string]string        `json:"response_format,omitempty"`
	Tools            []map[string]interface{} `json:"tools,omitempty"`
	ToolChoice       interface{}              `json:"tool_choice,omitempty"`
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
	apiKey := strings.TrimSpace(os.Getenv(DeepSeekAPIKeyEnv))
	if apiKey == "" {
		val, err := DotEnvValue(DeepSeekAPIKeyEnv)
		if err != nil || strings.TrimSpace(val) == "" {
			return nil, MissingCredentials("DeepSeek", []string{DeepSeekAPIKeyEnv})
		}
		apiKey = strings.TrimSpace(val)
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

func (c *DeepSeekClient) WithHTTPClient(httpClient *http.Client) *DeepSeekClient {
	if httpClient != nil {
		c.httpClient = httpClient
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

func translateDeepSeekMessage(msg *types.ConversationMessage, model string) []map[string]interface{} {
	translated := translateMessage(msg, model)
	if msg == nil || msg.Role != types.MessageRoleAssistant || len(translated) == 0 {
		return translated
	}
	var reasoning strings.Builder
	for _, block := range msg.Blocks {
		if block.Type == "reasoning" && block.Text != "" {
			reasoning.WriteString(block.Text)
		}
	}
	if reasoning.Len() == 0 {
		return translated
	}
	for _, wire := range translated {
		if wire["role"] == "assistant" {
			wire["reasoning_content"] = reasoning.String()
			break
		}
	}
	return translated
}

func (c *DeepSeekClient) buildChatCompletionRequest(messages []types.ConversationMessage, opts SendOptions, stream bool) ([]byte, error) {
	model := strings.TrimSpace(opts.Model)
	if model == "" {
		model = DefaultDeepSeekModel
	}
	wireModel := stripRoutingPrefix(model)
	msgArray := make([]map[string]interface{}, 0, len(messages)+1)
	// Merge the runtime system prompt with any system messages already present
	// in the conversation history (e.g. compaction summaries) into a single
	// leading system message. DeepSeek can be pointed at a local vLLM server
	// via DEEPSEEK_BASE_URL, and vLLM chat templates reject any request where a
	// system message is not at index 0 ("System message must be at the beginning.").
	systemPrompt := mergeOpenAICompatibleSystemPrompts(opts.SystemPrompt, historySystemPromptFromMessages(messages))
	if strings.TrimSpace(systemPrompt) != "" {
		msgArray = append(msgArray, map[string]interface{}{"role": "system", "content": systemPrompt})
	}
	for _, msg := range messages {
		// System messages from history are folded into systemPrompt above.
		// Re-emitting them here would place a second system message mid-array,
		// which vLLM rejects.
		if msg.Role == types.MessageRoleSystem {
			continue
		}
		msgArray = append(msgArray, translateDeepSeekMessage(&msg, wireModel)...)
	}
	msgArray = sanitizeToolMessagePairing(msgArray)
	// Final safety pass: queued continuations and compatibility rewrites can
	// leave a system message after the latest user prompt. Collapse every
	// system/developer message into one leading system message, matching the
	// OpenAI-compatible and OpenAiCompatClient request builders.
	msgArray = normalizeOpenAIChatSystemMessageOrdering(msgArray)
	if len(msgArray) == 0 {
		msgArray = append(msgArray, map[string]interface{}{"role": "user", "content": ""})
	}

	payload := deepSeekChatCompletionRequest{
		Model:     wireModel,
		Messages:  msgArray,
		MaxTokens: effectiveMaxTokens(opts.MaxTokens),
		Stream:    stream,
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
	if opts.FrequencyPenalty != nil {
		payload.FrequencyPenalty = opts.FrequencyPenalty
	}
	if opts.PresencePenalty != nil {
		payload.PresencePenalty = opts.PresencePenalty
	}
	if len(opts.StopSequences) > 0 {
		payload.Stop = opts.StopSequences
	}
	// Only enable DeepSeek thinking when ReasoningEffort is explicitly
	// requested (matching Codex/OpenAI behavior where reasoning is only
	// enabled for reasoning models or when the user opts in).  Without
	// reasoning_effort the conversation displays cleanly without
	// thinking blocks, matching the Codex provider experience.
	if effort := normalizeReasoningEffort(opts.ReasoningEffort); effort != "" {
		payload.Thinking = map[string]interface{}{
			"type":          "enabled",
			"budget_tokens": deepSeekThinkingBudget(effort),
		}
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

func (c *DeepSeekClient) SendMessage(messages []types.ConversationMessage, opts SendOptions) ([]types.AssistantEvent, error) {
	body, err := c.buildChatCompletionRequest(messages, opts, false)
	if err != nil {
		return nil, err
	}
	var lastErr *ApiError
	attempts := uint32(0)
	for attempts <= c.maxRetries {
		attempts++
		resp, err := c.doRawRequest(body)
		if err != nil {
			apiErr := HttpError(err.Error())
			if apiErr.IsRetryable() && attempts <= c.maxRetries {
				lastErr = apiErr
				time.Sleep(c.jitteredBackoff(attempts))
				continue
			}
			return nil, apiErr
		}
		bodyBytes, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, IoError(readErr)
		}
		if resp.StatusCode >= 400 {
			apiErr := parseErrorResponse(resp.StatusCode, string(bodyBytes), "DeepSeek")
			if apiErr.IsRetryable() && attempts <= c.maxRetries {
				lastErr = apiErr
				time.Sleep(c.jitteredBackoff(attempts))
				continue
			}
			return nil, apiErr
		}
		events, err := parseDeepSeekChatCompletionResponse(bodyBytes)
		if err != nil {
			return nil, JsonError("DeepSeek", c.baseURL, string(bodyBytes), err)
		}
		return events, nil
	}
	return nil, RetriesExhausted(attempts, lastErr)
}

func (c *DeepSeekClient) StreamMessage(messages []types.ConversationMessage, opts SendOptions) (<-chan types.AssistantEvent, error) {
	body, err := c.buildChatCompletionRequest(messages, opts, true)
	if err != nil {
		return singleDeepSeekErrorEvent(fmt.Sprintf("build request: %v", err)), nil
	}
	resp, err := c.doRawRequest(body)
	if err != nil {
		return singleDeepSeekErrorEvent(fmt.Sprintf("request failed: %v", err)), nil
	}
	if resp.StatusCode >= 400 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return singleDeepSeekErrorEvent(parseErrorResponse(resp.StatusCode, string(bodyBytes), "DeepSeek").Error()), nil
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

func singleDeepSeekErrorEvent(text string) <-chan types.AssistantEvent {
	events := make(chan types.AssistantEvent, 1)
	events <- types.AssistantEvent{Type: "error", TextDelta: text}
	close(events)
	return events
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
	if c.initialBackoff <= 0 {
		return 0
	}
	delay := c.initialBackoff
	for i := uint32(1); i < attempt; i++ {
		delay *= 2
		if c.maxBackoff > 0 && delay > c.maxBackoff {
			delay = c.maxBackoff
			break
		}
	}
	return delay
}

type deepSeekChatCompletionResponse struct {
	ID      string               `json:"id"`
	Model   string               `json:"model"`
	Choices []deepSeekChatChoice `json:"choices"`
	Usage   *deepSeekUsage       `json:"usage,omitempty"`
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
	PromptTokens            int `json:"prompt_tokens"`
	CompletionTokens        int `json:"completion_tokens"`
	TotalTokens             int `json:"total_tokens"`
	PromptCacheHitTokens    int `json:"prompt_cache_hit_tokens,omitempty"`
	PromptCacheMissTokens   int `json:"prompt_cache_miss_tokens,omitempty"`
	CompletionTokensDetails struct {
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
		arguments := tc.Function.Arguments
		if strings.TrimSpace(arguments) == "" {
			arguments = "{}"
		}
		events = append(events, types.NewToolUseEvent(tc.ID, tc.Function.Name, arguments))
	}
	if content := textFromOpenAIContent(choice.Message.Content); content != "" {
		events = append(events, types.NewTextDeltaEvent(content))
	}
	usage := deepSeekUsageToTokenUsage(resp.Usage)
	stopReason := normalizeFinishReason(choice.FinishReason)
	events = append(events, types.NewMessageDeltaEvent(stopReason, usage))
	if resp.Usage != nil {
		events = append(events, types.NewUsageEvent(usage))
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

// deepSeekThinkingBudget maps a normalized reasoning-effort value to the
// DeepSeek thinking budget_tokens value.  This mirrors the OpenAI reasoning
// effort levels with sensible token budgets for the DeepSeek API.
func deepSeekThinkingBudget(effort string) int {
	switch effort {
	case "none":
		return 0
	case "minimal":
		return 1024
	case "low":
		return 4096
	case "medium":
		return 8192
	case "high":
		return 16384
	case "xhigh":
		return 32768
	default:
		return 8192
	}
}

func parseDeepSeekStream(r io.Reader, events chan<- types.AssistantEvent) error {
	messageStarted := false
	textStarted := false
	stopReason := "end_turn"
	usage := types.TokenUsage{}
	toolCalls := map[uint32]*openAICompatibleToolCallState{}
	emittedToolCalls := map[string]struct{}{}
	finished := false
	// Guard against adapters that surface reasoning_content as a cumulative
	// snapshot instead of a true delta.
	var reasoningForwarder streamDeltaForwarder
	err := forEachStreamLine(r, func(line string) (bool, error) {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "data:") {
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
				if delta := reasoningForwarder.delta(choice.Delta.ReasoningContent); delta != "" {
					events <- types.NewReasoningDeltaEvent(delta)
				}
			}
			if choice.Delta.Content != "" {
				textStarted = true
				events <- types.NewTextDeltaEvent(choice.Delta.Content)
			}
			for _, tc := range choice.Delta.ToolCalls {
				state := toolCalls[tc.Index]
				if state == nil {
					state = &openAICompatibleToolCallState{}
					toolCalls[tc.Index] = state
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
			}
			if choice.FinishReason == "tool_calls" {
				for index := range toolCalls {
					flushOpenAICompatibleToolCallIndex(events, toolCalls, index, emittedToolCalls)
				}
			}
			if choice.FinishReason != "" {
				stopReason = normalizeFinishReason(choice.FinishReason)
			}
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	if !finished && !messageStarted {
		return InvalidSseFrame("deepseek stream ended before any message event")
	}
	if textStarted {
		events <- types.NewContentBlockStopEvent(0)
	}
	for index := range toolCalls {
		flushOpenAICompatibleToolCallIndex(events, toolCalls, index, emittedToolCalls)
	}
	if messageStarted || finished {
		events <- types.NewMessageDeltaEvent(stopReason, usage)
		events <- types.NewMessageStopEvent()
	}
	return nil
}

func (c *OpenAiCompatConfig) deepseek() OpenAiCompatConfig {
	return OpenAiCompatConfig{
		ProviderName:        "DeepSeek",
		APIKeyEnvironment:   "DEEPSEEK_API_KEY",
		BaseURLEnv:          "DEEPSEEK_BASE_URL",
		DefaultBaseURL:      DefaultDeepSeekBaseURL,
		MaxRequestBodyBytes: DeepSeekMaxRequestBodyBytes,
	}
}
