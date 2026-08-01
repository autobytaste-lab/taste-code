// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// OpenAI-compatible API adapter supporting X.AI, DashScope, and custom endpoints. Handles auth, request construction, and SSE streaming with provider-specific quirks.
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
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
	DefaultDeepSeekBaseURL  = "https://api.deepseek.com"
	DefaultZAIBaseURL       = "https://api.z.ai/api/paas/v4"

	// Provider-specific request body size limits in bytes.
	XAIMaxRequestBodyBytes       = 52_428_800  // 50MB
	OpenAIMaxRequestBodyBytes    = 104_857_600 // 100MB
	DashScopeMaxRequestBodyBytes = 6_291_456   // 6MB (observed limit)
	DeepSeekMaxRequestBodyBytes  = 104_857_600 // no smaller provider-specific limit documented
	ZAIMaxRequestBodyBytes       = 104_857_600 // no smaller provider-specific limit documented

	DefaultInitialBackoff = time.Second
	DefaultMaxBackoff     = 128 * time.Second
	DefaultMaxRetries     = uint32(8)

	requestIDHeader    = "request-id"
	altRequestIDHeader = "x-request-id"

	vLLMDefaultFrequencyPenalty = 0.35
	vLLMDefaultPresencePenalty  = 0.20
	vLLMDefaultTemperature      = 0.70
	vLLMDefaultTopP             = 0.90
	vLLMRepeatBreakerLimit      = 4
)

// OpenAiCompatConfig holds configuration for an OpenAI-compatible provider.
type OpenAiCompatConfig struct {
	ProviderName        string
	APIKeyEnvironment   string
	BaseURLEnv          string
	DefaultBaseURL      string
	MaxRequestBodyBytes int
	ToolCallParser      ToolCallParserKind
	ChatTemplateKwargs  map[string]interface{}

	// TransformRequestBody is an optional function that transforms the request body
	// before sending it to the API. This is useful for proxy providers or vLLM
	// instances that require a different request format than the official OpenAI API.
	TransformRequestBody func(args map[string]interface{}) map[string]interface{}

	// IncludeUsageInStreaming enables usage information in streaming responses
	// (equivalent to stream_options: { include_usage: true } for all providers, not just OpenAI).
	IncludeUsageInStreaming bool

	// SupportsStructuredOutputs indicates whether the provider supports structured outputs
	// with json_schema response format. When enabled and a JSON schema is provided,
	// the request uses type: "json_schema" instead of type: "json_object".
	SupportsStructuredOutputs bool

	// EnableThinking controls the enable_thinking parameter for vLLM models that
	// support reasoning/thinking. When true, adds enable_thinking: true to the
	// request body for models that support it.
	EnableThinking bool
}

// OpenAiCompatConfig.xai implements the xai operation for the OpenAiCompatConfig receiver.
// OpenAiCompatConfig.openai implements the openai operation for the OpenAiCompatConfig receiver.
// OpenAiCompatConfig.dashscope implements the dashscope operation for the OpenAiCompatConfig receiver.
// OpenAiCompatConfig.deepseek implements the deepseek operation for the OpenAiCompatConfig receiver.
// OpenAiCompatConfig.zai implements the zai operation for the OpenAiCompatConfig receiver.
// OpenAiCompatConfig.vllm implements the vllm operation for the OpenAiCompatConfig receiver.
// vLLM is a local/self-hosted OpenAI-compatible server that supports chat-completions,
// reasoning/thinking via enable_thinking, and Qwen-style XML tool calls by default.
// OpenAiCompatClient is an LLM client for OpenAI-compatible APIs (OpenAI, xAI, DashScope, DeepSeek).
type OpenAiCompatClient struct {
	httpClient     *http.Client
	apiKey         string
	config         OpenAiCompatConfig
	baseURL        string
	maxRetries     uint32
	initialBackoff time.Duration
	maxBackoff     time.Duration
}

func normalizeOpenAICompatToolCallParser(config OpenAiCompatConfig) ToolCallParserKind {
	if config.ToolCallParser != ToolCallParserUnspecified {
		return config.ToolCallParser
	}
	name := strings.ToLower(strings.TrimSpace(config.ProviderName))
	baseURL := config.DefaultBaseURL
	if envURL := sanitizeBaseURL(os.Getenv(config.BaseURLEnv)); envURL != "" {
		baseURL = envURL
	}
	if strings.Contains(name, "vllm") {
		return ToolCallParserQwen3XML
	}
	if isLocalOpenAICompatibleBaseURL(baseURL) {
		return ToolCallParserAuto
	}
	return ToolCallParserDisabled
}

// NewOpenAiCompatClient creates a new OpenAI-compatible client.
func NewOpenAiCompatClient(apiKey string, config OpenAiCompatConfig) *OpenAiCompatClient {
	client := &OpenAiCompatClient{
		httpClient:     newSharedHTTPClient(),
		apiKey:         apiKey,
		config:         config,
		baseURL:        readBaseURLOrDefault(config),
		maxRetries:     DefaultMaxRetries,
		initialBackoff: DefaultInitialBackoff,
		maxBackoff:     DefaultMaxBackoff,
	}
	client.config.ToolCallParser = normalizeOpenAICompatToolCallParser(config)
	return client
}

// NewOpenAiCompatClientFromEnv creates a client reading credentials from environment.
func NewOpenAiCompatClientFromEnv(config OpenAiCompatConfig) (*OpenAiCompatClient, error) {
	apiKey := os.Getenv(config.APIKeyEnvironment)
	if apiKey == "" {
		val, err := DotEnvValue(config.APIKeyEnvironment)
		if err != nil || val == "" {
			return nil, MissingCredentials(
				config.ProviderName,
				[]string{config.APIKeyEnvironment},
			)
		}
		apiKey = val
	}
	return NewOpenAiCompatClient(apiKey, config), nil
}

// WithBaseURL sets a custom base URL.
func (c *OpenAiCompatClient) WithBaseURL(baseURL string) *OpenAiCompatClient {
	c.baseURL = sanitizeBaseURL(baseURL)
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

	for attempt := uint32(0); attempt <= c.maxRetries; attempt++ {
		resp, err := c.doRawRequest(body)
		if err == nil {
			if resp.StatusCode >= 400 {
				bodyBytes, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				apiErr := parseErrorResponse(resp.StatusCode, string(bodyBytes), c.config.ProviderName)
				log.Printf("[openai_compat] SendMessage HTTP %d for provider %q, url=%s: %s; request body preview (len=%d): %s",
					resp.StatusCode, c.config.ProviderName, c.baseURL, apiErr.Error(), len(body), truncateLogArg(string(body), 400))
				if apiErr.IsRetryable() && attempt < c.maxRetries {
					lastErr = apiErr
					time.Sleep(c.jitteredBackoff(attempt + 1))
					continue
				}
				return nil, apiErr
			}

			bodyBytes, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			events, err := parseChatCompletionResponse(string(bodyBytes), opts.MaxTokens)
			if err != nil {
				return nil, JsonError(c.config.ProviderName, c.baseURL, string(bodyBytes[:min(len(bodyBytes), 200)]), err)
			}

			// Extract request ID from headers
			reqID := resp.Header.Get(requestIDHeader)
			if reqID == "" {
				reqID = resp.Header.Get(altRequestIDHeader)
			}
			if reqID != "" {
				attached := false
				for i := range events {
					if events[i].Type == "message_start" {
						events[i].RequestID = &reqID
						attached = true
					}
				}
				if !attached && len(events) > 0 {
					events[0].RequestID = &reqID
				}
			}
			return events, nil
		}

		if apiErr, ok := err.(*ApiError); ok && apiErr.IsRetryable() && attempt < c.maxRetries {
			lastErr = apiErr
			time.Sleep(c.jitteredBackoff(attempt + 1))
			continue
		}
		return nil, err
	}

	return nil, RetriesExhausted(c.maxRetries+1, lastErr)
}

// StreamMessage streams a chat completion request with retry logic for connection failures.
func (c *OpenAiCompatClient) StreamMessage(messages []types.ConversationMessage, opts SendOptions) (<-chan types.AssistantEvent, error) {
	body, err := c.buildChatCompletionRequest(messages, opts, true)
	if err != nil {
		events := make(chan types.AssistantEvent, 1)
		events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("build request: %v", err)}
		close(events)
		return events, nil
	}

	var lastErr error
	for attempt := uint32(0); attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			time.Sleep(c.jitteredBackoff(attempt))
		}

		resp, err := c.doRawRequest(body)
		if err != nil {
			if apiErr, ok := err.(*ApiError); ok && apiErr.IsRetryable() && attempt < c.maxRetries {
				lastErr = apiErr
				continue
			}
			events := make(chan types.AssistantEvent, 1)
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("request failed: %v", err)}
			close(events)
			return events, nil
		}

		if resp.StatusCode >= 400 {
			bodyBytes, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			apiErr := parseErrorResponse(resp.StatusCode, string(bodyBytes), c.config.ProviderName)
			log.Printf("[openai_compat] StreamMessage HTTP %d for provider %q, url=%s: %s; request body preview (len=%d): %s",
				resp.StatusCode, c.config.ProviderName, c.baseURL, apiErr.Error(), len(body), truncateLogArg(string(body), 400))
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
			streamer := newOpenAISSEMParser(c.config.ProviderName, c.baseURL, requestID, c.config.ToolCallParser)
			err := streamer.parseStream(resp.Body, events)
			if err != nil {
				events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("stream error: %v", err)}
			}
		}()

		return events, nil
	}

	// All retries exhausted - return a channel with the last error
	events := make(chan types.AssistantEvent, 1)
	if lastErr != nil {
		events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("request failed after %d attempts: %v", c.maxRetries+1, lastErr)}
	} else {
		events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("request failed after %d attempts", c.maxRetries+1)}
	}
	close(events)
	return events, nil
}

// doRawRequest performs a single HTTP POST with retry-aware body size check.
func (c *OpenAiCompatClient) doRawRequest(body []byte) (*http.Response, error) {
	body = normalizeOpenAICompatibleRequestBodySystemMessageOrdering(body)

	// Pre-flight: check request body size against provider limits (0 = no limit)
	if c.config.MaxRequestBodyBytes > 0 && len(body) > c.config.MaxRequestBodyBytes {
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
	if strings.TrimSpace(wireModel) == "" {
		if stream {
			// Preserve legacy StreamMessage behavior for callers/tests that used a
			// model-less OpenAiCompatClient directly. Non-streaming requests still
			// reject an empty model instead of silently sending DefaultBaseURL as model.
			wireModel = "gpt-4o"
		} else {
			return nil, fmt.Errorf("%s chat completion request requires model", c.config.ProviderName)
		}
	}
	wireModel = stripRoutingPrefix(wireModel)
	isVLLMProvider := strings.Contains(strings.ToLower(strings.TrimSpace(c.config.ProviderName)), "vllm")
	isLocalCompat := isLocalOpenAICompatibleBaseURL(c.baseURL)

	// Build messages array
	var msgArray []map[string]interface{}
	promptBasedTools := c.shouldUsePromptBasedOpenAICompatTools()
	requestTools := opts.Tools
	if !promptBasedTools && strings.Contains(strings.ToLower(strings.TrimSpace(c.config.ProviderName)), "vllm") && len(opts.Tools) > 0 {
		requestTools = inferredNativeToolsForVLLM(messages, opts.Tools)
	}
	embeddedToolTurn := len(requestTools) > 0 && isEmbeddedOpenAICompatibleToolParser(c.config.ToolCallParser)
	suppressToolTurnThinking := promptBasedTools && len(opts.Tools) > 0
	if isVLLMProvider && embeddedToolTurn {
		suppressToolTurnThinking = true
	}
	baseSystemPrompt := mergeOpenAICompatibleSystemPrompts(opts.SystemPrompt, historySystemPromptFromMessages(messages))
	systemPrompt := openAICompatibleSystemPrompt(baseSystemPrompt, requestTools, promptBasedTools)

	// System prompt
	if systemPrompt != "" {
		msgArray = append(msgArray, map[string]interface{}{
			"role":    "system",
			"content": systemPrompt,
		})
	}

	for _, msg := range messages {
		if msg.Role == types.MessageRoleSystem {
			continue
		}
		msgArray = append(msgArray, translateMessage(&msg, wireModel)...)
	}

	// Keep this as a final defense for direct callers that may pass
	// already-translated message maps in future extensions.
	msgArray = normalizeOpenAIChatSystemMessageOrdering(msgArray)

	// DEBUG: Print the first message role before sending
	if len(msgArray) > 0 {
		firstRole, _ := msgArray[0]["role"].(string)
		if strings.ToLower(strings.TrimSpace(c.config.ProviderName)) == "vllm" {
			log.Printf("[openai_compat] vLLM buildChatCompletionRequest: first message role=%q, total messages=%d", firstRole, len(msgArray))
		}
	}

	// Sanitize: drop orphaned tool messages
	msgArray = sanitizeToolMessagePairing(msgArray)
	if isVLLMProvider || isLocalCompat {
		msgArray = ensureOpenAICompatibleUserQuery(msgArray)
	}
	// Keep this as the final message-array safety pass. Compatibility rewrites
	// above (especially local/vLLM user-query insertion) can mutate the array after
	// the first normalization. vLLM validates the final serialized payload and
	// rejects any system/developer message that is not the first item.
	msgArray = normalizeOpenAIChatSystemMessageOrdering(msgArray)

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
	if len(requestTools) > 0 && !promptBasedTools {
		payload["tools"] = openAICompatibleTools(requestTools)
	}
	if opts.ToolChoice != nil && !promptBasedTools {
		payload["tool_choice"] = openAICompatibleToolChoice(opts.ToolChoice)
	}

	// Add tuning parameters. For vLLM/local OpenAI-compatible servers, apply
	// conservative anti-repetition defaults when the caller did not specify
	// values. This directly mitigates thinking/text loops observed on real
	// vLLM providers while preserving explicit user/model-profile settings.
	if isVLLMProvider {
		applyVLLMAntiLoopDefaults(payload, opts)
	} else if !isReasoningModel(wireModel) {
		if opts.Temperature != nil {
			payload["temperature"] = *opts.Temperature
		}
		if opts.TopP != nil {
			payload["top_p"] = *opts.TopP
		}
		if opts.FrequencyPenalty != nil {
			payload["frequency_penalty"] = *opts.FrequencyPenalty
		}
		if opts.PresencePenalty != nil {
			payload["presence_penalty"] = *opts.PresencePenalty
		}
	}
	if !isVLLMProvider && len(opts.StopSequences) > 0 {
		payload["stop"] = append([]string(nil), opts.StopSequences...)
	}

	// Add reasoning_effort for reasoning models (matching @ai-sdk/openai-compatible
	// behavior), except for Qwen XML tool turns. On vLLM these should surface as
	// structured delta.tool_calls; template thinking can otherwise consume the turn
	// without emitting a tool call.
	effort := normalizeReasoningEffort(opts.ReasoningEffort)
	if isReasoningModel(wireModel) && effort != "" && !suppressToolTurnThinking {
		payload["reasoning_effort"] = effort
	}

	// Add stream_options: include_usage for all providers when enabled, or for OpenAI by default
	if stream {
		includeUsage := c.config.IncludeUsageInStreaming ||
			(c.config.ProviderName == "OpenAI" && !isLocalOpenAICompatibleBaseURL(c.baseURL))
		if includeUsage {
			payload["stream_options"] = map[string]interface{}{"include_usage": true}
		}
	}

	// --- vLLM-specific thinking/reasoning handling ---
	// Inspired by openclaw's vLLM extension which supports enable_thinking and
	// chat_template_kwargs for reasoning models. vLLM models (especially Qwen-based)
	// support thinking via the enable_thinking parameter or via chat_template_kwargs.
	// See: https://github.com/openclaw/openclaw/tree/main/extensions/vllm
	//
	var chatTemplateKwargs map[string]interface{}
	if len(c.config.ChatTemplateKwargs) > 0 {
		chatTemplateKwargs = make(map[string]interface{}, len(c.config.ChatTemplateKwargs))
		for key, value := range c.config.ChatTemplateKwargs {
			chatTemplateKwargs[key] = value
		}
	}
	//
	// Only enable thinking when ReasoningEffort is explicitly requested, matching
	// the DeepSeek/Codex pattern.  Unconditional enable_thinking causes non-reasoning
	// models to get stuck in thinking loops where they consume all tokens on thinking
	// without producing any text or tool calls.
	if c.config.EnableThinking && effort != "" && !suppressToolTurnThinking {
		// Check if this looks like a Nemotron model (requires special handling)
		if isNemotronModel(wireModel) {
			// Nemotron models in vLLM use chat_template_kwargs for thinking config.
			if chatTemplateKwargs == nil {
				chatTemplateKwargs = make(map[string]interface{})
			}
			// Nemotron uses enable_thinking and force_nonempty_content in chat_template_kwargs.
			if existing, ok := chatTemplateKwargs["enable_thinking"]; !ok || existing != true {
				chatTemplateKwargs["enable_thinking"] = true
			}
			if _, ok := chatTemplateKwargs["force_nonempty_content"]; !ok {
				chatTemplateKwargs["force_nonempty_content"] = true
			}
		} else {
			// For Qwen and other vLLM models, use enable_thinking at top level
			// or via chat_template_kwargs depending on model type.
			payload["enable_thinking"] = true
		}
	}

	// Prompt-embedded tools rely on the model emitting literal tool-call markup
	// into assistant content. Qwen-style thinking templates can hide that markup
	// behind reasoning sections or spend the turn budget thinking, so force
	// template-level thinking off for only these prompt-based tool requests. This
	// leaves ordinary no-tool turns and native structured tool requests unchanged.
	if suppressToolTurnThinking {
		if chatTemplateKwargs == nil {
			chatTemplateKwargs = make(map[string]interface{})
		}
		chatTemplateKwargs["enable_thinking"] = false
	}

	// Add chat_template_kwargs if configured or adjusted for this request (used by
	// some vLLM models).
	if len(chatTemplateKwargs) > 0 {
		payload["chat_template_kwargs"] = chatTemplateKwargs
	}

	// Add response_format for structured outputs (matching @ai-sdk/openai-compatible behavior)
	if opts.ResponseFormat != "" {
		if c.config.SupportsStructuredOutputs && strings.TrimSpace(opts.ResponseFormat) == "json_schema" {
			payload["response_format"] = map[string]interface{}{
				"type": "json_schema",
				"json_schema": map[string]interface{}{
					"name":        "response",
					"description": "A JSON response",
					"schema":      nil, // Will be set by caller if needed
					"strict":      true,
				},
			}
		} else {
			payload["response_format"] = map[string]interface{}{"type": opts.ResponseFormat}
		}
	}

	// Apply provider-specific request body transformation (matching @ai-sdk/openai-compatible transformRequestBody hook)
	if c.config.TransformRequestBody != nil {
		payload = c.config.TransformRequestBody(payload)
	}

	// Some OpenAI-compatible servers, especially vLLM chat templates, reject any
	// request where a system message appears after a user/assistant/tool message
	// ("System message must be at the beginning."). Keep this as a final safety
	// pass after provider transforms because transforms may prepend fallback user
	// prompts or otherwise rewrite the messages array.
	payload = normalizeOpenAIChatPayloadSystemMessageOrdering(payload)

	return json.Marshal(payload)
}

func applyVLLMAntiLoopDefaults(payload map[string]interface{}, opts SendOptions) {
	if opts.Temperature != nil {
		payload["temperature"] = *opts.Temperature
	} else {
		payload["temperature"] = vLLMDefaultTemperature
	}
	if opts.TopP != nil {
		payload["top_p"] = *opts.TopP
	} else {
		payload["top_p"] = vLLMDefaultTopP
	}
	if opts.FrequencyPenalty != nil {
		payload["frequency_penalty"] = *opts.FrequencyPenalty
	} else {
		payload["frequency_penalty"] = vLLMDefaultFrequencyPenalty
	}
	if opts.PresencePenalty != nil {
		payload["presence_penalty"] = *opts.PresencePenalty
	} else {
		payload["presence_penalty"] = vLLMDefaultPresencePenalty
	}

	stop := append([]string(nil), opts.StopSequences...)
	stop = appendUniqueStopSequences(stop,
		"<|im_end|>",
		"<|endoftext|>",
		"\nObservation:",
		"\nFinal answer:",
	)
	if len(stop) > 0 {
		payload["stop"] = stop
	}
}

func appendUniqueStopSequences(existing []string, candidates ...string) []string {
	seen := make(map[string]bool, len(existing)+len(candidates))
	out := make([]string, 0, len(existing)+len(candidates))
	for _, seq := range existing {
		if seq == "" || seen[seq] {
			continue
		}
		seen[seq] = true
		out = append(out, seq)
	}
	for _, seq := range candidates {
		if seq == "" || seen[seq] {
			continue
		}
		seen[seq] = true
		out = append(out, seq)
	}
	return out
}

func (c *OpenAiCompatClient) shouldUsePromptBasedOpenAICompatTools() bool {
	if c == nil {
		return false
	}
	if strings.Contains(strings.ToLower(strings.TrimSpace(c.config.ProviderName)), "vllm") {
		return false
	}
	parser := c.config.ToolCallParser
	if parser == ToolCallParserUnspecified {
		parser = normalizeOpenAICompatToolCallParser(c.config)
	}
	if parser == ToolCallParserDisabled || parser == ToolCallParserAuto || parser == ToolCallParserUnspecified {
		return false
	}
	// Non-vLLM embedded-call parsers describe tools in the system prompt and
	// recover text-embedded calls locally. vLLM is handled above because its Qwen
	// parser expects native OpenAI tools and streams delta.tool_calls.
	return isEmbeddedOpenAICompatibleToolParser(parser)
}

// chatCompletionsEndpoint implements the chat completions endpoint operation.
func chatCompletionsEndpoint(baseURL string) string {
	return openAICompatibleEndpoint(baseURL, "chat/completions")
}

// openAIResponsesEndpoint implements the open ai responses endpoint operation.
func openAIResponsesEndpoint(baseURL string) string {
	return openAICompatibleEndpoint(baseURL, "responses")
}

func openAICompatibleModelsEndpoint(baseURL string) string {
	return openAICompatibleEndpoint(baseURL, "models")
}

func openAICompatibleEndpoint(baseURL string, endpoint string) string {
	trimmed := strings.TrimRight(sanitizeBaseURL(baseURL), "/")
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
		var reasoningContent strings.Builder

		for _, block := range msg.Blocks {
			switch block.Type {
			case "text":
				text.WriteString(block.Text)
			case "reasoning":
				reasoningContent.WriteString(block.Text)
			case "tool_use":
				if block.ToolUseID == "" || block.ToolName == "" {
					continue
				}
				arguments := OpenAICompatibleToolArguments(block.ToolInput)
				if arguments == "{}" && strings.TrimSpace(block.ToolInput) != "" && strings.TrimSpace(block.ToolInput) != "{}" {
					log.Printf("[openai_compat] Tool %q (id=%s): arguments sanitized to empty object; original len=%d, preview: %s",
						block.ToolName, block.ToolUseID, len(block.ToolInput), truncateLogArg(block.ToolInput, 200))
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

		if text.Len() == 0 && len(toolCalls) == 0 && reasoningContent.Len() == 0 {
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
		if reasoningContent.Len() > 0 {
			result["reasoning_content"] = reasoningContent.String()
		}
		return []map[string]interface{}{result}

	case types.MessageRoleTool:
		var content strings.Builder
		var firstResult *types.ContentBlock
		for i := range msg.Blocks {
			block := &msg.Blocks[i]
			if block.Type != "tool_result" || block.ToolUseID == "" {
				continue
			}
			if firstResult == nil {
				firstResult = block
			}
			if content.Len() > 0 {
				content.WriteString("\n")
			}
			content.WriteString(block.Output)
		}
		if firstResult == nil {
			return nil
		}

		result := map[string]interface{}{
			"role":         "tool",
			"tool_call_id": firstResult.ToolUseID,
			"content":      content.String(),
		}
		if supportsIsError {
			result["is_error"] = firstResult.IsError
		}
		return []map[string]interface{}{result}

	default: // user, system
		return []map[string]interface{}{{
			"role":    string(msg.Role),
			"content": openAIChatContentFromBlocks(msg.Blocks),
		}}
	}
}

func normalizeOpenAIChatPayloadSystemMessageOrdering(payload map[string]interface{}) map[string]interface{} {
	if payload == nil {
		return payload
	}
	rawMessages, ok := payload["messages"]
	if !ok || rawMessages == nil {
		return payload
	}

	messages, ok := rawMessages.([]map[string]interface{})
	if !ok {
		asInterfaces, ok := rawMessages.([]interface{})
		if !ok {
			return payload
		}
		messages = make([]map[string]interface{}, 0, len(asInterfaces))
		for _, raw := range asInterfaces {
			msg, ok := raw.(map[string]interface{})
			if !ok {
				return payload
			}
			messages = append(messages, msg)
		}
	}

	payload["messages"] = normalizeOpenAIChatSystemMessageOrdering(messages)
	return payload
}

func normalizeOpenAICompatibleRequestBodySystemMessageOrdering(body []byte) []byte {
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return body
	}
	payload = normalizeOpenAIChatPayloadSystemMessageOrdering(payload)
	normalized, err := json.Marshal(payload)
	if err != nil {
		return body
	}
	return normalized
}

func normalizeOpenAIChatSystemMessageOrdering(messages []map[string]interface{}) []map[string]interface{} {
	if len(messages) == 0 {
		return messages
	}
	var systemParts []string
	rest := make([]map[string]interface{}, 0, len(messages))
	for _, msg := range messages {
		role, _ := msg["role"].(string)
		role = strings.ToLower(strings.TrimSpace(role))
		if !isOpenAIInstructionRole(role) {
			// Normalize benign role casing/spacing while preserving the original map.
			// Some local OpenAI-compatible servers are stricter than OpenAI and treat
			// role strings literally when validating chat-template ordering.
			if role != "" {
				msg["role"] = role
			}
			rest = append(rest, msg)
			continue
		}
		if text := openAIMessageContentText(msg["content"]); strings.TrimSpace(text) != "" {
			systemParts = append(systemParts, text)
		}
	}
	if len(systemParts) == 0 {
		return rest
	}
	normalized := make([]map[string]interface{}, 0, len(rest)+1)
	normalized = append(normalized, map[string]interface{}{"role": "system", "content": strings.Join(systemParts, "\n\n")})
	normalized = append(normalized, rest...)
	return normalized
}

func isOpenAIInstructionRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "system", "developer":
		return true
	default:
		return false
	}
}

func historySystemPromptFromMessages(messages []types.ConversationMessage) string {
	var parts []string
	for _, msg := range messages {
		if msg.Role != types.MessageRoleSystem {
			continue
		}
		if text := strings.TrimSpace(msg.TextContent()); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n\n")
}

func mergeOpenAICompatibleSystemPrompts(primary, history string) string {
	primary = strings.TrimSpace(primary)
	history = strings.TrimSpace(history)
	switch {
	case primary == "":
		return history
	case history == "":
		return primary
	default:
		return primary + "\n\n" + history
	}
}

func openAIMessageContentText(content interface{}) string {
	switch v := content.(type) {
	case string:
		return v
	case []map[string]interface{}:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			if text, ok := item["text"].(string); ok && strings.TrimSpace(text) != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, "\n")
	case []interface{}:
		parts := make([]string, 0, len(v))
		for _, raw := range v {
			if item, ok := raw.(map[string]interface{}); ok {
				if text, ok := item["text"].(string); ok && strings.TrimSpace(text) != "" {
					parts = append(parts, text)
				}
			}
		}
		return strings.Join(parts, "\n")
	default:
		return ""
	}
}

// OpenAICompatibleToolArguments returns a single JSON object/array string for
// chat-completions tool call arguments. Some local OpenAI-compatible servers
// (including vLLM/vllm-mlx) parse this field with json.loads; passing a
// concatenated stream fragment such as `{"a":1}{"b":2}` triggers
// `Extra data: line 1 ...`. When persisted/corrupted history contains malformed
// arguments, replay an empty object rather than sending a request the provider
// will reject before generation starts.
func OpenAICompatibleToolArguments(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "{}"
	}
	// Function-call arguments are a JSON-encoded object string. Verify the
	// entire input is exactly one JSON object before forwarding it to
	// OpenAI-compatible servers. Go's json.Unmarshal into json.RawMessage can
	// silently accept extra data after the first value in some call patterns,
	// but Python's json.loads (used by vLLM) rejects malformed or empty
	// arguments with errors such as "Expecting value" or "Extra data".
	dec := json.NewDecoder(strings.NewReader(trimmed))
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		log.Printf("[openai_compat] Sanitizing tool arguments: json decode error: %v; input len=%d, preview: %s", err, len(trimmed), truncateLogArg(trimmed, 200))
		return "{}"
	}
	if len(raw) == 0 || raw[0] != '{' {
		log.Printf("[openai_compat] Sanitizing tool arguments: not a JSON object (starts with %q); input len=%d, preview: %s", rune(raw[0]), len(trimmed), truncateLogArg(trimmed, 200))
		return "{}"
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		log.Printf("[openai_compat] Sanitizing tool arguments: extra data after JSON object (err=%v); input len=%d, preview: %s", err, len(trimmed), truncateLogArg(trimmed, 200))
		return "{}"
	}
	return string(raw)
}

// truncateLogArg returns a truncated preview of a diagnostic value suitable for logging.
// It limits the preview to at most n bytes and appends "..." when truncated.
func truncateLogArg(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// sanitizeToolMessagePairing removes tool messages that cannot be replayed as
// valid OpenAI-compatible chat-completions history. Chat-completions providers
// require each role=tool message to follow an assistant message whose
// tool_calls[].id contains the same tool_call_id. This matters when a persisted
// conversation is resumed after switching providers: histories produced by
// another provider may contain tool-result records that are no longer paired in
// the wire format accepted by DeepSeek/OpenAI-compatible APIs.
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

		// Find the nearest preceding non-tool message and its index. Consecutive
		// tool messages are valid only as responses to the same preceding assistant
		// tool_calls batch.
		var assistantIdx = -1
		for j := i - 1; j >= 0; j-- {
			r, _ := messages[j]["role"].(string)
			if r == "tool" {
				continue
			}
			if r == "assistant" {
				assistantIdx = j
			}
			break
		}
		if assistantIdx < 0 {
			dropIndices[i] = true
			continue
		}

		// Check if the preceding assistant has a matching tool_calls entry.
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

func ensureOpenAICompatibleUserQuery(messages []map[string]interface{}) []map[string]interface{} {
	if len(messages) == 0 {
		return []map[string]interface{}{{"role": "user", "content": "Continue."}}
	}
	lastRole, _ := messages[len(messages)-1]["role"].(string)
	if lastRole == "user" || lastRole == "assistant" {
		return messages
	}
	out := append([]map[string]interface{}(nil), messages...)
	out = append(out, map[string]interface{}{"role": "user", "content": "Continue."})
	return out
}

// --- Model detection helpers ---

// isReasoningModel returns true for models that reject tuning parameters.
func isReasoningModel(model string) bool {
	return IsReasoningModel(model)
}

// isNemotronModel returns true if the model looks like an NVIDIA Nemotron model.
// Nemotron models require special vLLM handling (chat_template_kwargs with
// enable_thinking and force_nonempty_content).
// See: https://github.com/openclaw/openclaw/blob/main/extensions/vllm/stream.ts
func isNemotronModel(model string) bool {
	if model == "" {
		return false
	}
	lower := strings.ToLower(model)
	return strings.Contains(lower, "nemotron") &&
		(strings.Contains(lower, "nano") ||
			strings.Contains(lower, "super") ||
			strings.Contains(lower, "ultra") ||
			!strings.Contains(lower, "nano") &&
				!strings.Contains(lower, "super") &&
				!strings.Contains(lower, "ultra"))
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
	if url := sanitizeBaseURL(os.Getenv(config.BaseURLEnv)); url != "" {
		return url
	}
	return sanitizeBaseURL(config.DefaultBaseURL)
}

// --- SSE Streaming Parser ---

type openAISSEMParser struct {
	provider       string
	model          string
	requestID      string
	toolCallParser ToolCallParserKind
	state          streamState
}

type streamState struct {
	messageStarted bool
	textStarted    bool
	textFinished   bool
	finished       bool
	stopReason     *string
	usage          *types.TokenUsage
	toolCalls      map[uint32]toolCallState
	// pendingToolCalls buffers tool call deltas when function.name is missing from the first chunk.
	// This matches @ai-sdk/openai-compatible behavior for providers (including vLLM) that send
	// the first delta without function.name, which would otherwise cause parsing errors.
	pendingToolCalls map[uint32]pendingToolCall
	embeddedText     strings.Builder
	qwenReasoning    qwenReasoningTagStreamState
	// textForwarder strips cumulative-snapshot prefixes from delta.content
	// so assistant text doesn't display stacked supersets.
	textForwarder streamDeltaForwarder
	// reasoningForwarder strips cumulative-snapshot prefixes from reasoning_content
	// so the thinking block doesn't display stacked supersets.
	reasoningForwarder streamDeltaForwarder
	// reasoningText buffers reasoning deltas so vLLM/OpenAI-compatible streams
	// that misclassify the final answer as reasoning_content still leave a
	// visible assistant response instead of a completed turn with only a
	// transient thinking block.
	reasoningText strings.Builder
	repeatBreaker streamRepeatBreaker
}

type streamRepeatBreaker struct {
	lastKind string
	lastText string
	count    int
	tripped  bool
}

func (b *streamRepeatBreaker) shouldTrip(kind, text string) bool {
	if b == nil || b.tripped {
		return b != nil && b.tripped
	}
	normalized := normalizeStreamRepeatSegment(text)
	if normalized == "" || len([]rune(normalized)) < 24 {
		return false
	}
	if b.lastKind == kind && b.lastText == normalized {
		b.count++
	} else {
		b.lastKind = kind
		b.lastText = normalized
		b.count = 1
	}
	if b.count >= vLLMRepeatBreakerLimit {
		b.tripped = true
		return true
	}
	return false
}

func normalizeStreamRepeatSegment(text string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
}

func emitVLLMRepeatBreakerIntervention(events chan<- types.AssistantEvent, kind string) {
	events <- types.NewTextDeltaEvent("\n\n[Đã ngắt vòng lặp suy nghĩ/nội dung lặp lại từ vLLM. Bỏ qua bước bị lặp và kết luận dựa trên dữ kiện hiện có.]\n")
}

type pendingToolCall struct {
	id                string
	bufferedArguments string
	extraContent      json.RawMessage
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

// newOpenAISSEMParser implements the new open aissem parser operation.
func newOpenAISSEMParser(provider, model, requestID string, parserKinds ...ToolCallParserKind) *openAISSEMParser {
	parserKind := ToolCallParserAuto
	if len(parserKinds) > 0 {
		parserKind = parserKinds[0]
	}
	return &openAISSEMParser{
		provider:       provider,
		model:          model,
		requestID:      requestID,
		toolCallParser: parserKind,
		state: streamState{
			toolCalls:        make(map[uint32]toolCallState),
			pendingToolCalls: make(map[uint32]pendingToolCall),
		},
	}
}

// openAISSEMParser.parseStream implements the parse stream operation for the openAISSEMParser
// receiver.
func (p *openAISSEMParser) parseStream(body io.ReadCloser, events chan<- types.AssistantEvent) error {
	var currentEvent string
	var promptProcessingEndEmitted bool
	var streamErr error
	if err := forEachStreamLine(body, func(line string) (bool, error) {
		if line == "" {
			currentEvent = ""
			return true, nil
		}

		if strings.HasPrefix(line, "event:") {
			currentEvent = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			promptProcessingEndEmitted = false
			if currentEvent == "prompt_processing.end" {
				events <- types.AssistantEvent{Type: types.EventPromptProcessingDone}
				promptProcessingEndEmitted = true
			}
			return true, nil
		}

		if !strings.HasPrefix(line, "data:") {
			return true, nil
		}

		dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if currentEvent == "prompt_processing.progress" || currentEvent == "prompt_processing.start" || currentEvent == "prompt_processing.end" {
			if currentEvent == "prompt_processing.end" && !promptProcessingEndEmitted {
				events <- types.AssistantEvent{Type: types.EventPromptProcessingDone}
				promptProcessingEndEmitted = true
			}
			return true, nil
		}
		if dataStr == "[DONE]" {
			return false, nil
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
			streamErr = parseErrorResponse(status, dataStr, p.provider)
			return false, nil
		}

		var chunk chatCompletionChunk
		if err := json.Unmarshal([]byte(dataStr), &chunk); err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("SSE parse error: %v", err)}
			return true, nil
		}

		p.processChunk(chunk, events)
		if p.state.repeatBreaker.tripped {
			return false, nil
		}
		return true, nil
	}); err != nil {
		return err
	}
	if streamErr != nil {
		return streamErr
	}

	// Finalize stream
	p.finalize(events)
	return nil
}

// openAISSEMParser.processChunk implements the process chunk operation for the
// openAISSEMParser receiver.
func (p *openAISSEMParser) processChunk(chunk chatCompletionChunk, events chan<- types.AssistantEvent) {
	if p.state.repeatBreaker.tripped {
		return
	}

	// Start message if not started
	if !p.state.messageStarted {
		p.state.messageStarted = true
		event := types.NewMessageStartEvent()
		if p.requestID != "" {
			event.RequestID = &p.requestID
		}
		events <- event
	}

	// Track usage
	if openAIUsageHasTokens(chunk.Usage) {
		usage := openAIUsageToTokenUsage(chunk.Usage)
		p.state.usage = &usage
	}

	for _, choice := range chunk.Choices {
		delta := choice.Delta

		// Handle reasoning content (provider thinking/reasoning). Some
		// OpenAI-compatible adapters send reasoning_content as a cumulative
		// snapshot; the forwarder strips already-emitted prefixes so the
		// thinking block doesn't display stacked supersets.
		if reasoningContent := openAIReasoningText(delta.ReasoningContent, delta.Reasoning, delta.ReasoningText); reasoningContent != "" {
			if p.state.repeatBreaker.shouldTrip("reasoning", reasoningContent) {
				emitVLLMRepeatBreakerIntervention(events, "reasoning")
				reason := "stop"
				p.state.stopReason = &reason
				return
			}
			if deduped := p.state.reasoningForwarder.delta(reasoningContent); deduped != "" {
				events <- types.NewReasoningDeltaEvent(deduped)
				p.state.reasoningText.WriteString(deduped)
				if p.toolCallParser == ToolCallParserQwen3XML {
					p.state.qwenReasoning.providerReasoning += deduped
				}
				p.state.embeddedText.WriteString(deduped)
			}
		}

		// Handle text content. Some OpenAI-compatible vLLM adapters send
		// delta.content as a cumulative snapshot instead of a true delta.
		if delta.Content != "" {
			if p.state.repeatBreaker.shouldTrip("text", delta.Content) {
				emitVLLMRepeatBreakerIntervention(events, "text")
				reason := "stop"
				p.state.stopReason = &reason
				return
			}
			content := p.state.textForwarder.delta(delta.Content)
			if content == "" {
				continue
			}
			if p.toolCallParser == ToolCallParserQwen3XML {
				if emitQwenReasoningTaggedContent(events, &p.state.embeddedText, &p.state.qwenReasoning, content) {
					p.state.textStarted = true
				}
			} else {
				events <- types.NewTextDeltaEvent(content)
				p.state.embeddedText.WriteString(content)
				p.state.textStarted = true
			}
		}

		// Handle tool calls - buffer deltas when function.name is missing from first chunk
		// (matching @ai-sdk/openai-compatible behavior for vLLM and similar providers)
		for _, tc := range delta.ToolCalls {
			index := tc.Index

			// Check if this is a pending call waiting for function.name
			pending, hasPending := p.state.pendingToolCalls[index]
			if hasPending && tc.Function.Name == "" {
				// Still buffering - accumulate arguments and update id if available
				if tc.ID != "" {
					pending.id = tc.ID
				}
				if tc.Function.Arguments != "" {
					pending.bufferedArguments += tc.Function.Arguments
				}
				p.state.pendingToolCalls[index] = pending
				continue
			}

			// Remove from pending if we have function.name now
			if hasPending && tc.Function.Name != "" {
				delete(p.state.pendingToolCalls, index)
			}

			state, ok := p.state.toolCalls[index]
			if !ok {
				state.index = index
				p.state.toolCalls[index] = state
			}

			// If this was a pending call, use the buffered data
			if hasPending && tc.Function.Name != "" {
				state.id = pending.id
				state.arguments.WriteString(pending.bufferedArguments)
				state.name = tc.Function.Name
			} else {
				// Normal case: update from current delta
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

			// Emit start event if not started and we have both id and name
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

			p.state.toolCalls[index] = state
		}

		// Handle finish reason
		if choice.FinishReason != "" {
			reason := normalizeFinishReason(choice.FinishReason)
			p.state.stopReason = &reason

			if choice.FinishReason == "tool_calls" {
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
	if openAIUsageHasTokens(chunk.Usage) {
		events <- types.NewUsageEvent(*p.state.usage)
	}
}

// openAISSEMParser.finalize implements the finalize operation for the openAISSEMParser receiver.
func (p *openAISSEMParser) finalize(events chan<- types.AssistantEvent) {
	if p.state.finished {
		return
	}
	p.state.finished = true

	if p.toolCallParser == ToolCallParserQwen3XML {
		if flushQwenReasoningTaggedContent(events, &p.state.embeddedText, &p.state.qwenReasoning) {
			p.state.textStarted = true
		}
	}

	// Close text block if open
	if p.state.textStarted && !p.state.textFinished {
		p.state.textFinished = true
		events <- types.NewContentBlockStopEvent(0)
	}

	if len(p.state.toolCalls) == 0 {
		p.emitEmbeddedToolCalls(events)
	}

	// Some vLLM reasoning models emit only reasoning_content for simple
	// answer-style prompts (for example "give me pwd") and never send a
	// delta.content frame. Without a visible text event, the UI briefly shows the
	// thinking block while the turn is running, then the completed conversation
	// appears blank after the running-only thinking affordance is removed. Match
	// the non-streaming parser's behavior by promoting a clean answer-like line
	// from the reasoning transcript only when no text content was streamed.
	if !p.state.textStarted {
		if content := questionFromReasoningContent(p.state.reasoningText.String()); content != "" {
			p.state.textStarted = true
			events <- types.NewTextDeltaEvent(content)
		}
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

func (p *openAISSEMParser) emitEmbeddedToolCalls(events chan<- types.AssistantEvent) {
	extracted := parseTextToolCalls(p.state.embeddedText.String(), p.toolCallParser)
	for _, tc := range extracted {
		index := uint32(len(p.state.toolCalls))
		state := toolCallState{
			index:   index,
			id:      tc.id,
			name:    tc.name,
			started: true,
		}
		state.arguments.WriteString(tc.args)
		p.state.toolCalls[index] = state
		events <- types.AssistantEvent{
			Type:      "tool_use",
			ToolUseID: state.id,
			ToolName:  state.name,
			ToolInput: tc.args,
		}
		reason := "tool_use"
		p.state.stopReason = &reason
	}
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
		input := parseToolArguments(tc.Function.Arguments)
		var inputStr string
		if s, ok := input.(string); ok {
			inputStr = s
		} else if b, err := json.Marshal(input); err == nil {
			inputStr = string(b)
		} else {
			inputStr = tc.Function.Arguments
		}
		events = append(events, types.AssistantEvent{
			Type:      "tool_use",
			ToolUseID: tc.ID,
			ToolName:  tc.Function.Name,
			ToolInput: inputStr,
		})
	}

	reasoningContent := openAIReasoningText(choice.Message.ReasoningContent, choice.Message.Reasoning, choice.Message.ReasoningText)
	if reasoningContent != "" {
		events = append(events, types.NewReasoningDeltaEvent(reasoningContent))
	}

	if content := textFromOpenAIContent(choice.Message.Content); content != "" {
		events = append(events, types.AssistantEvent{Type: "text_delta", TextDelta: content})
	} else if content := questionFromReasoningContent(reasoningContent); content != "" {
		events = append(events, types.AssistantEvent{Type: "text_delta", TextDelta: content})
	}

	stopReason := normalizeFinishReason(choice.FinishReason)
	var usage types.TokenUsage
	if resp.Usage != nil {
		usage = openAIUsageToTokenUsage(resp.Usage)
	}

	events = append(events, types.AssistantEvent{Type: "message_delta", StopReason: stopReason})
	events = append(events, types.NewUsageEvent(usage))
	events = append(events, types.AssistantEvent{Type: "message_stop"})

	return events, nil
}

// parseToolArguments implements the parse tool arguments operation.
func parseToolArguments(arguments string) interface{} {
	var parsed interface{}
	if err := json.Unmarshal([]byte(arguments), &parsed); err != nil {
		return map[string]interface{}{"raw": arguments}
	}
	return parsed
}

// --- SSE frame parsing (lower-level, for raw chunk processing) ---

func nextSSEFrame(buffer *[]byte) string {
	sep := bytes.Index(*buffer, []byte("\n\n"))
	if sep < 0 {
		sep = bytes.Index(*buffer, []byte("\r\n\r\n"))
		if sep < 0 {
			return ""
		}
		sep += 2 // skip \r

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

// suggestedActionForStatus implements the suggested action for status operation.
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

// normalizeFinishReason implements the normalize finish reason operation.
// Matches @ai-sdk/openai-compatible behavior for comprehensive finish reason handling.
func normalizeFinishReason(reason string) string {
	switch reason {
	case "stop":
		return "end_turn"
	case "tool_calls", "function_call":
		return "tool_use"
	case "length":
		return "length"
	case "content_filter":
		return "content-filter"
	default:
		return reason
	}
}

// mapFinishReason maps OpenAI-compatible finish reasons to unified format.
// Matches @ai-sdk/openai-compatible/map-openai-compatible-finish-reason.ts behavior.
func mapFinishReason(finishReason string) string {
	switch finishReason {
	case "stop":
		return "stop"
	case "length":
		return "length"
	case "content_filter":
		return "content-filter"
	case "function_call", "tool_calls":
		return "tool-calls"
	default:
		return "other"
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
	Role             string             `json:"role"`
	Content          json.RawMessage    `json:"content,omitempty"`
	ReasoningContent string             `json:"reasoning_content,omitempty"`
	Reasoning        string             `json:"reasoning,omitempty"`
	ReasoningText    string             `json:"reasoning_text,omitempty"`
	ToolCalls        []responseToolCall `json:"tool_calls,omitempty"`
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
	PromptTokens        int                    `json:"prompt_tokens"`
	CompletionTokens    int                    `json:"completion_tokens"`
	TotalTokens         int                    `json:"total_tokens"`
	PromptTokensDetails openAiPromptTokenStats `json:"prompt_tokens_details,omitempty"`
	// CompletionTokensDetails tracks reasoning tokens separately (matching @ai-sdk/openai-compatible behavior).
	// Some providers like OpenAI send this field for models that support reasoning.
	CompletionTokensDetails *openAiCompletionTokenStats `json:"completion_tokens_details,omitempty"`
}

type openAiPromptTokenStats struct {
	CachedTokens int `json:"cached_tokens,omitempty"`
}

type openAiCompletionTokenStats struct {
	ReasoningTokens          int `json:"reasoning_tokens,omitempty"`
	AcceptedPredictionTokens int `json:"accepted_prediction_tokens,omitempty"`
	RejectedPredictionTokens int `json:"rejected_prediction_tokens,omitempty"`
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
	Role             string          `json:"role,omitempty"`
	Content          string          `json:"content,omitempty"`
	ReasoningContent string          `json:"reasoning_content,omitempty"`
	Reasoning        string          `json:"reasoning,omitempty"`
	ReasoningText    string          `json:"reasoning_text,omitempty"`
	ToolCalls        []deltaToolCall `json:"tool_calls"`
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

func openAIReasoningText(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// openAIUsageToTokenUsage implements the open ai usage to token usage operation.
func openAIUsageToTokenUsage(usage *openAiUsage) types.TokenUsage {
	if usage == nil {
		return types.TokenUsage{}
	}
	cacheRead := usage.PromptTokensDetails.CachedTokens
	if cacheRead < 0 {
		cacheRead = 0
	}
	inputTokens := usage.PromptTokens - cacheRead
	if inputTokens < 0 {
		inputTokens = 0
	}
	totalTokens := usage.TotalTokens
	if totalTokens <= 0 {
		totalTokens = inputTokens + cacheRead + usage.CompletionTokens
	}
	return types.TokenUsage{
		InputTokens:    uint32FromNonNegativeInt(inputTokens),
		OutputTokens:   uint32FromNonNegativeInt(usage.CompletionTokens),
		CacheReadInput: uint32FromNonNegativeInt(cacheRead),
		TotalTokens:    uint32FromNonNegativeInt(totalTokens),
	}
}

// openAIUsageHasTokens implements the open ai usage has tokens operation.
func openAIUsageHasTokens(usage *openAiUsage) bool {
	if usage == nil {
		return false
	}
	return usage.PromptTokens > 0 ||
		usage.CompletionTokens > 0 ||
		usage.TotalTokens > 0 ||
		usage.PromptTokensDetails.CachedTokens > 0
}

// --- Jitter counter for retry decorrelation ---

var jitterCounter atomic.Uint64

// jitterForBase implements the jitter for base operation.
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
