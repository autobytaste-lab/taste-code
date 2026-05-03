// Client abstraction: provider dispatch (Anthropic vs OpenAI-compatible), stream orchestration, model detection, and token tracking across requests.
package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const defaultMaxOutputTokens = 4096

// Client is the LLM API client abstraction. It handles provider-specific HTTP calls,
// streaming responses via SSE, and token usage tracking.
type Client struct {
	httpClient   *http.Client
	cfg          *config.RuntimeConfig
	provider     config.Provider
	baseURL      string
	apiKey       string
	model        string
	capabilities map[string]ModelCapabilityRegistration
}

// NewClient creates a new API client from the given runtime configuration.
func NewClient(cfg *config.RuntimeConfig) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	model := "claude-sonnet-4-20250514" // default
	if cfg.FeatureConfig.Model != nil && *cfg.FeatureConfig.Model != "" {
		model = *cfg.FeatureConfig.Model
	}

	provider := config.ProviderAnthropic
	if cfg.FeatureConfig.DefaultProvider != nil && *cfg.FeatureConfig.DefaultProvider != "" {
		p, err := config.ParseProvider(*cfg.FeatureConfig.DefaultProvider)
		if err == nil {
			provider = p
		}
	}

	baseURL := defaultBaseURL(provider)
	if cfg.FeatureConfig.BaseURL != nil && *cfg.FeatureConfig.BaseURL != "" {
		baseURL = *cfg.FeatureConfig.BaseURL
	}
	if envBaseURL := config.ProviderBaseURLEnvValue(provider); envBaseURL != "" {
		baseURL = envBaseURL
	}

	return &Client{
		httpClient:   newSharedHTTPClient(time.Duration(cfg.FeatureConfig.HTTPClient.TimeoutMS) * time.Millisecond),
		cfg:          cfg,
		provider:     provider,
		baseURL:      baseURL,
		apiKey:       "", // set via env or config
		model:        model,
		capabilities: modelCapabilityRegistrationsFromConfig(cfg.FeatureConfig.ModelCapabilities),
	}, nil
}

// Provider returns the configured provider.
func (c *Client) Provider() config.Provider { return c.provider }

// Model returns the configured model name.
func (c *Client) Model() string { return c.model }

// Capabilities returns the resolved capability profile for the configured model.
func (c *Client) Capabilities() ModelCapabilities {
	if c == nil {
		return CapabilitiesForModel("")
	}
	caps := CapabilitiesForModelWithOverrides(c.model, c.capabilities)
	caps.Provider = providerKindFromConfig(c.provider)
	return caps
}

// SupportsCapability reports whether the configured model supports a capability.
func (c *Client) SupportsCapability(capability ModelCapability) bool {
	return c.Capabilities().Has(capability)
}

// BaseURL returns the API base URL.
func (c *Client) BaseURL() string { return c.baseURL }

func modelCapabilityRegistrationsFromConfig(overrides map[string]config.ModelCapabilityOverride) map[string]ModelCapabilityRegistration {
	if len(overrides) == 0 {
		return nil
	}
	registrations := make(map[string]ModelCapabilityRegistration)
	for model, override := range overrides {
		key := modelCapabilityKey(model)
		if key == "" {
			continue
		}
		registration := ModelCapabilityRegistration{
			Provider:     providerKindFromString(override.Provider),
			Capabilities: modelCapabilitiesFromNames(override.Capabilities),
		}
		registrations[key] = registration
	}
	if len(registrations) == 0 {
		return nil
	}
	return registrations
}

func modelCapabilitiesFromNames(names []string) []ModelCapability {
	capabilities := make([]ModelCapability, 0, len(names))
	for _, name := range names {
		if capability, ok := ParseModelCapability(name); ok {
			capabilities = append(capabilities, capability)
		}
	}
	return capabilities
}

func providerKindFromString(provider string) ProviderKind {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "anthropic", "claude":
		return ProviderAnthropic
	case "xai", "grok":
		return ProviderXAI
	case "openai", "dashscope", "openai-compatible", "openai_compatible":
		return ProviderOpenAI
	default:
		return ProviderUnknown
	}
}

func providerKindFromConfig(provider config.Provider) ProviderKind {
	switch provider {
	case config.ProviderAnthropic:
		return ProviderAnthropic
	case config.ProviderXAI:
		return ProviderXAI
	case config.ProviderOpenAI, config.ProviderDashScope:
		return ProviderOpenAI
	default:
		return ProviderUnknown
	}
}

// CheckHealth verifies that the configured provider endpoint is reachable.
// It uses the provider's models endpoint so startup health checks do not spend
// generation tokens.
func (c *Client) CheckHealth(ctx context.Context) error {
	if c == nil {
		return fmt.Errorf("api client is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(c.baseURL, "/")+"/models", nil)
	if err != nil {
		return err
	}

	switch c.provider {
	case config.ProviderAnthropic:
		req.Header.Set("anthropic-version", "2023-06-01")
		if auth, authErr := AuthSourceFromEnvOrSaved(); authErr == nil && auth != nil {
			auth.ApplyHeaders(req)
		} else if c.apiKey != "" {
			req.Header.Set("x-api-key", c.apiKey)
		}
	default:
		if key := c.providerAPIKey(); key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}

	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	body := strings.TrimSpace(string(bodyBytes))
	if body != "" {
		return fmt.Errorf("provider health check failed: HTTP %d: %s", resp.StatusCode, body)
	}
	return fmt.Errorf("provider health check failed: HTTP %d", resp.StatusCode)
}

func (c *Client) providerAPIKey() string {
	if c == nil {
		return ""
	}
	if strings.TrimSpace(c.apiKey) != "" {
		return strings.TrimSpace(c.apiKey)
	}
	var envName string
	switch c.provider {
	case config.ProviderAnthropic:
		envName = "ANTHROPIC_API_KEY"
	case config.ProviderOpenAI:
		envName = "OPENAI_API_KEY"
	case config.ProviderXAI:
		envName = "XAI_API_KEY"
	case config.ProviderDashScope:
		envName = "DASHSCOPE_API_KEY"
	default:
		return ""
	}
	return strings.TrimSpace(os.Getenv(envName))
}

// SendMessage sends a message to the LLM and streams back events via the provided channel.
// The caller must drain the channel until it is closed.
func (c *Client) SendMessage(ctx context.Context, messages []types.ConversationMessage, opts SendOptions) (<-chan types.AssistantEvent, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	events := make(chan types.AssistantEvent, 64)

	go func() {
		defer close(events)

		model := c.model
		if opts.Model != "" {
			model = opts.Model
		}

		reqBody, err := c.buildRequest(messages, opts)
		if err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("build request: %v", err)}
			return
		}

		// Preflight check: estimate input tokens and reject if context window would be exceeded.
		// This mirrors Rust's provider-level preflight_message_request() call inside
		// AnthropicClient::send_message / stream_message before the HTTP request.
		preflightReq := &MessageRequest{
			Model:     model,
			MaxTokens: uint32(effectiveMaxTokens(opts.MaxTokens)),
		}
		switch c.provider {
		case config.ProviderAnthropic:
			if opts.SystemPrompt != "" {
				preflightReq.System = &opts.SystemPrompt
			}
			preflightReq.Messages = messagesToInputMessages(messages)
		default:
			// For OpenAI-compatible providers, prepend system message if present.
			if opts.SystemPrompt != "" {
				sysMsg := InputMessage{
					Role:    "system",
					Content: []InputContentBlock{{Type: "text", Text: &opts.SystemPrompt}},
				}
				inputMessages := make([]InputMessage, 0, len(messages)+1)
				inputMessages = append(inputMessages, sysMsg)
				for _, msg := range messages {
					inputMessages = append(inputMessages, conversationToInputMessage(msg))
				}
				preflightReq.Messages = inputMessages
			} else {
				preflightReq.Messages = messagesToInputMessages(messages)
			}
		}

		if err := PreflightMessageRequest(preflightReq); err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("preflight check failed: %v", err)}
			return
		}

		var resp *http.Response
		switch c.provider {
		case config.ProviderAnthropic:
			resp, err = c.doAnthropicRequest(ctx, reqBody)
		default:
			resp, err = c.doOpenAICompatibleRequest(ctx, reqBody)
		}

		if err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("API error: %v", err)}
			return
		}
		if resp.StatusCode >= 500 && c.provider != config.ProviderAnthropic && len(opts.Tools) > 0 {
			originalStatus := resp.StatusCode
			bodyBytes, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			for _, fallbackTools := range openAICompatibleFallbackToolSets(messages, opts.Tools) {
				if len(fallbackTools) == 0 || len(fallbackTools) >= len(opts.Tools) {
					continue
				}
				fallbackOpts := opts
				fallbackOpts.Tools = fallbackTools
				for _, fallbackStream := range []bool{true, false} {
					reqBody, err = c.buildRequestWithStream(messages, fallbackOpts, fallbackStream)
					if err != nil {
						continue
					}
					fallbackResp, fallbackErr := c.doOpenAICompatibleRequest(ctx, reqBody)
					if fallbackErr == nil && fallbackResp != nil && fallbackResp.StatusCode < 500 {
						resp = fallbackResp
						goto handleResponse
					}
					if fallbackResp != nil {
						fallbackResp.Body.Close()
					}
				}
			}
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("HTTP %d: %s", originalStatus, string(bodyBytes))}
			return
		}

	handleResponse:
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			bodyBytes, _ := io.ReadAll(resp.Body)
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(bodyBytes))}
			return
		}

		switch c.provider {
		case config.ProviderAnthropic:
			c.streamAnthropicResponse(ctx, events, resp.Body)
		default:
			c.streamOpenAICompatibleResponse(ctx, events, resp.Body)
		}

		events <- types.NewMessageStopEvent()
	}()

	return events, nil
}

// GenerateText sends a non-streaming request and returns the concatenated text.
// Use this for short internal planning prompts where an empty or malformed SSE
// stream should not prevent providers that support normal chat completions from
// answering.
func (c *Client) GenerateText(ctx context.Context, messages []types.ConversationMessage, opts SendOptions) (string, error) {
	if c == nil {
		return "", fmt.Errorf("api client is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	model := c.model
	if opts.Model != "" {
		model = opts.Model
	}
	reqBody, err := c.buildRequestWithStream(messages, opts, false)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	preflightReq := &MessageRequest{
		Model:     model,
		MaxTokens: uint32(effectiveMaxTokens(opts.MaxTokens)),
	}
	switch c.provider {
	case config.ProviderAnthropic:
		if opts.SystemPrompt != "" {
			preflightReq.System = &opts.SystemPrompt
		}
		preflightReq.Messages = messagesToInputMessages(messages)
	default:
		if opts.SystemPrompt != "" {
			sysMsg := InputMessage{
				Role:    "system",
				Content: []InputContentBlock{{Type: "text", Text: &opts.SystemPrompt}},
			}
			inputMessages := make([]InputMessage, 0, len(messages)+1)
			inputMessages = append(inputMessages, sysMsg)
			for _, msg := range messages {
				inputMessages = append(inputMessages, conversationToInputMessage(msg))
			}
			preflightReq.Messages = inputMessages
		} else {
			preflightReq.Messages = messagesToInputMessages(messages)
		}
	}
	if err := PreflightMessageRequest(preflightReq); err != nil {
		return "", fmt.Errorf("preflight check failed: %w", err)
	}

	var resp *http.Response
	switch c.provider {
	case config.ProviderAnthropic:
		resp, err = c.doAnthropicRequest(ctx, reqBody)
	default:
		resp, err = c.doOpenAICompatibleRequest(ctx, reqBody)
	}
	if err != nil {
		return "", fmt.Errorf("API error: %w", err)
	}
	defer resp.Body.Close()
	bodyBytes, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return "", readErr
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(bodyBytes))
	}
	if isSSEPayload(resp.Header.Get("Content-Type"), bodyBytes) {
		return textFromStreamingPayload(bodyBytes)
	}
	switch c.provider {
	case config.ProviderAnthropic:
		return textFromAnthropicMessageResponse(bodyBytes)
	default:
		events, err := parseChatCompletionResponse(string(bodyBytes), opts.MaxTokens)
		if err != nil {
			return "", err
		}
		return textFromAssistantEvents(events), nil
	}
}

func isSSEPayload(contentType string, body []byte) bool {
	if strings.Contains(strings.ToLower(contentType), "text/event-stream") {
		return true
	}
	return strings.HasPrefix(strings.TrimSpace(string(body)), "data:")
}

func textFromStreamingPayload(body []byte) (string, error) {
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)

	var out strings.Builder
	var dataLines []string
	flush := func() error {
		if len(dataLines) == 0 {
			return nil
		}
		payload := strings.TrimSpace(strings.Join(dataLines, "\n"))
		dataLines = nil
		if payload == "" || payload == "[DONE]" {
			return nil
		}
		text, err := textFromStreamingJSONFrame(payload)
		if err != nil {
			return err
		}
		out.WriteString(text)
		return nil
	}

	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			if err := flush(); err != nil {
				return "", err
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("stream error: %w", err)
	}
	if err := flush(); err != nil {
		return "", err
	}
	return out.String(), nil
}

func textFromStreamingJSONFrame(payload string) (string, error) {
	var frame map[string]interface{}
	if err := json.Unmarshal([]byte(payload), &frame); err != nil {
		return "", fmt.Errorf("SSE parse error: %w", err)
	}
	if message := providerErrorMessage(frame["error"]); message != "" {
		return "", fmt.Errorf("provider stream error: %s", message)
	}

	eventType, _ := frame["type"].(string)
	switch eventType {
	case "content_block_delta":
		if delta, ok := frame["delta"].(map[string]interface{}); ok {
			return textFromUntypedProviderContent(delta["text"]), nil
		}
	case "response.output_text.delta", "response.text.delta":
		return textFromUntypedProviderContent(frame["delta"]), nil
	}

	var out strings.Builder
	if choices, ok := frame["choices"].([]interface{}); ok {
		for _, item := range choices {
			choice, _ := item.(map[string]interface{})
			if delta, ok := choice["delta"].(map[string]interface{}); ok {
				out.WriteString(textFromUntypedProviderContent(delta["content"]))
				out.WriteString(textFromUntypedProviderContent(delta["text"]))
			}
			if message, ok := choice["message"].(map[string]interface{}); ok {
				content := textFromUntypedProviderContent(message["content"])
				if content == "" {
					content = questionFromReasoningContent(textFromUntypedProviderContent(message["reasoning_content"]))
				}
				out.WriteString(content)
			}
		}
	}
	if delta, ok := frame["delta"].(map[string]interface{}); ok {
		out.WriteString(textFromUntypedProviderContent(delta["text"]))
		out.WriteString(textFromUntypedProviderContent(delta["content"]))
	}
	out.WriteString(textFromUntypedProviderContent(frame["delta"]))
	out.WriteString(textFromUntypedProviderContent(frame["text"]))
	out.WriteString(textFromUntypedProviderContent(frame["content"]))
	return out.String(), nil
}

func providerErrorMessage(value interface{}) string {
	switch errValue := value.(type) {
	case string:
		return strings.TrimSpace(errValue)
	case map[string]interface{}:
		for _, key := range []string{"message", "error", "detail"} {
			if text := textFromUntypedProviderContent(errValue[key]); text != "" {
				return text
			}
		}
	}
	return ""
}

func textFromUntypedProviderContent(value interface{}) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case []interface{}:
		var out strings.Builder
		for _, item := range v {
			out.WriteString(textFromUntypedProviderContent(item))
		}
		return out.String()
	case map[string]interface{}:
		for _, key := range []string{"text", "content", "delta"} {
			if text := textFromUntypedProviderContent(v[key]); text != "" {
				return text
			}
		}
	}
	return ""
}

func questionFromReasoningContent(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	lines := strings.Split(value, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := cleanReasoningQuestionLine(lines[i])
		if line != "" {
			return line
		}
	}
	return ""
}

func cleanReasoningQuestionLine(line string) string {
	line = strings.TrimSpace(line)
	if line == "" || !strings.Contains(line, "?") {
		return ""
	}
	line = strings.TrimPrefix(line, "*")
	line = strings.TrimSpace(line)
	if idx := strings.LastIndex(line, ":"); idx >= 0 && strings.Contains(line[idx+1:], "?") {
		line = strings.TrimSpace(line[idx+1:])
	}
	line = strings.Trim(line, "\"'`*_ ")
	if idx := strings.Index(line, "?"); idx >= 0 {
		line = strings.TrimSpace(line[:idx+1])
	}
	if len([]rune(line)) < 8 {
		return ""
	}
	return line
}

func textFromAnthropicMessageResponse(body []byte) (string, error) {
	var resp MessageResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}
	var out strings.Builder
	for _, block := range resp.Content {
		if block.Text != nil {
			out.WriteString(*block.Text)
		}
	}
	return out.String(), nil
}

func textFromAssistantEvents(events []types.AssistantEvent) string {
	var out strings.Builder
	for _, event := range events {
		if event.TextDelta != "" {
			out.WriteString(event.TextDelta)
		}
	}
	return out.String()
}

// buildRequest constructs the JSON request body for the configured provider.
func (c *Client) buildRequest(messages []types.ConversationMessage, opts SendOptions) ([]byte, error) {
	return c.buildRequestWithStream(messages, opts, true)
}

func (c *Client) buildRequestWithStream(messages []types.ConversationMessage, opts SendOptions, stream bool) ([]byte, error) {
	model := c.model
	if opts.Model != "" {
		model = opts.Model
	}
	maxTokens := effectiveMaxTokens(opts.MaxTokens)
	reqBody := map[string]interface{}{
		"model":      model,
		"max_tokens": maxTokens,
		"stream":     stream,
	}

	if opts.Temperature != nil {
		reqBody["temperature"] = *opts.Temperature
	}

	if len(opts.StopSequences) > 0 {
		reqBody["stop_sequences"] = opts.StopSequences
	}

	switch c.provider {
	case config.ProviderAnthropic:
		reqBody["system"] = opts.SystemPrompt
		reqBody["messages"] = messages
		if len(opts.Tools) > 0 {
			reqBody["tools"] = opts.Tools
		}
		if opts.ToolChoice != nil {
			reqBody["tool_choice"] = opts.ToolChoice
		}
	default:
		// OpenAI-compatible APIs expect chat-completions messages, not the
		// internal session shape.
		wireModel := stripRoutingPrefix(model)
		delete(reqBody, "max_tokens")
		maxTokensKey := "max_tokens"
		if strings.HasPrefix(wireModel, "gpt-5") {
			maxTokensKey = "max_completion_tokens"
		}
		reqBody["model"] = wireModel
		reqBody[maxTokensKey] = maxTokens
		var msgArray []map[string]interface{}
		if opts.SystemPrompt != "" {
			msgArray = append(msgArray, map[string]interface{}{
				"role":    "system",
				"content": opts.SystemPrompt,
			})
		}
		for _, msg := range messages {
			msgArray = append(msgArray, translateMessage(&msg, wireModel)...)
		}
		reqBody["messages"] = sanitizeToolMessagePairing(msgArray)
		if len(opts.Tools) > 0 {
			reqBody["tools"] = openAICompatibleTools(opts.Tools)
		}
		if opts.ToolChoice != nil {
			reqBody["tool_choice"] = openAICompatibleToolChoice(opts.ToolChoice)
		}
		if stream && c.provider == config.ProviderOpenAI {
			reqBody["stream_options"] = map[string]interface{}{"include_usage": true}
		}
	}

	return json.Marshal(reqBody)
}

func openAICompatibleTools(tools []ToolDef) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(tools))
	for _, tool := range tools {
		function := map[string]interface{}{
			"name":       tool.Name,
			"parameters": normalizeOpenAIParameters(tool.InputSchema),
		}
		if tool.Description != nil {
			function["description"] = *tool.Description
		}
		result = append(result, map[string]interface{}{
			"type":     "function",
			"function": function,
		})
	}
	return result
}

func openAICompatibleFallbackTools(tools []ToolDef) []ToolDef {
	base := map[string]struct{}{
		"bash":        {},
		"read_file":   {},
		"write_file":  {},
		"edit_file":   {},
		"glob_search": {},
		"grep_search": {},
		"tool_search": {},
	}
	filtered := make([]ToolDef, 0, len(base))
	for _, tool := range tools {
		if _, ok := base[tool.Name]; ok {
			filtered = append(filtered, tool)
		}
	}
	if len(filtered) == 0 {
		return tools
	}
	return filtered
}

func openAICompatibleFallbackToolSets(messages []types.ConversationMessage, tools []ToolDef) [][]ToolDef {
	var result [][]ToolDef
	if inferred := inferOpenAICompatibleTools(messages, tools); len(inferred) > 0 {
		result = append(result, inferred)
	}
	result = append(result, openAICompatibleFallbackTools(tools))
	return result
}

func inferOpenAICompatibleTools(messages []types.ConversationMessage, tools []ToolDef) []ToolDef {
	text := latestUserText(messages)
	if text == "" {
		return nil
	}
	lower := strings.ToLower(text)
	var wanted []string
	switch {
	case strings.Contains(lower, "create") && strings.Contains(lower, "file"),
		strings.Contains(lower, "write") && strings.Contains(lower, "file"):
		wanted = []string{"write_file"}
	case strings.Contains(lower, "edit") && strings.Contains(lower, "file"):
		wanted = []string{"edit_file", "read_file"}
	case strings.Contains(lower, "read") && strings.Contains(lower, "file"):
		wanted = []string{"read_file"}
	case strings.Contains(lower, "grep") || strings.Contains(lower, "search"):
		wanted = []string{"grep_search", "glob_search", "read_file"}
	case strings.Contains(lower, "run") || strings.Contains(lower, "command") || strings.Contains(lower, "shell"):
		wanted = []string{"bash"}
	default:
		return nil
	}
	return filterToolsByName(tools, wanted)
}

func latestUserText(messages []types.ConversationMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == types.MessageRoleUser {
			return messages[i].TextContent()
		}
	}
	return ""
}

func filterToolsByName(tools []ToolDef, names []string) []ToolDef {
	wanted := make(map[string]struct{}, len(names))
	for _, name := range names {
		wanted[name] = struct{}{}
	}
	filtered := make([]ToolDef, 0, len(names))
	for _, tool := range tools {
		if _, ok := wanted[tool.Name]; ok {
			filtered = append(filtered, tool)
		}
	}
	return filtered
}

func openAICompatibleToolChoice(choice *ToolChoice) interface{} {
	if choice == nil {
		return nil
	}
	switch choice.Type {
	case "auto":
		return "auto"
	case "any", "required":
		return "required"
	case "tool":
		return map[string]interface{}{
			"type": "function",
			"function": map[string]interface{}{
				"name": choice.Name,
			},
		}
	default:
		return choice.Type
	}
}

func normalizeOpenAIParameters(schema json.RawMessage) map[string]interface{} {
	params := map[string]interface{}{}
	if len(schema) > 0 {
		_ = json.Unmarshal(schema, &params)
	}
	normalizeOpenAIObjectSchema(params)
	if params["type"] == nil {
		params["type"] = "object"
	}
	normalizeOpenAIObjectSchema(params)
	return params
}

func normalizeOpenAIObjectSchema(value interface{}) {
	obj, ok := value.(map[string]interface{})
	if !ok {
		return
	}
	if obj["type"] == "object" {
		if _, ok := obj["properties"].(map[string]interface{}); !ok {
			obj["properties"] = map[string]interface{}{}
		}
		if _, ok := obj["additionalProperties"]; !ok {
			obj["additionalProperties"] = false
		}
	}
	if props, ok := obj["properties"].(map[string]interface{}); ok {
		for _, prop := range props {
			normalizeOpenAIObjectSchema(prop)
		}
	}
	if items, ok := obj["items"]; ok {
		normalizeOpenAIObjectSchema(items)
	}
}

// --- Conversation-to-InputMessage conversion helpers for preflight ---

// messagesToInputMessages converts types.ConversationMessage to api.InputMessage,
// used by the preflight check so PreflightMessageRequest can estimate serialized tokens.
func messagesToInputMessages(messages []types.ConversationMessage) []InputMessage {
	if len(messages) == 0 {
		return nil
	}
	result := make([]InputMessage, len(messages))
	for i, m := range messages {
		result[i] = conversationToInputMessage(m)
	}
	return result
}

// conversationToInputMessage converts a single types.ConversationMessage to an api.InputMessage.
func conversationToInputMessage(msg types.ConversationMessage) InputMessage {
	blocks := make([]InputContentBlock, 0, len(msg.Blocks))
	for _, b := range msg.Blocks {
		switch b.Type {
		case "text":
			t := b.Text
			blocks = append(blocks, InputContentBlock{Type: "text", Text: &t})
		case "tool_use":
			var input *json.RawMessage
			if b.ToolInput != "" {
				rj := json.RawMessage(b.ToolInput)
				input = &rj
			}
			blocks = append(blocks, InputContentBlock{
				Type: "tool_use", ID: &b.ToolUseID, Name: &b.ToolName, Input: input,
			})
		case "tool_result":
			content := []ToolResultContent{{Type: "text", Text: b.Output}}
			blocks = append(blocks, InputContentBlock{
				Type:       "tool_result",
				ToolUseID:  &b.ToolUseID,
				ToolResult: &content,
				IsError:    &b.IsError,
			})
		}
	}
	return InputMessage{
		Role:    string(msg.Role),
		Content: blocks,
	}
}

// EstimateTokens estimates the number of tokens in a set of messages using a simple heuristic.
func (c *Client) EstimateTokens(messages []types.ConversationMessage) int {
	total := 0
	for _, msg := range messages {
		contentLen := len(msg.TextContent())
		// Rough estimate: ~4 chars per token for English text
		total += contentLen / 4
		if msg.Role == types.MessageRoleUser || msg.Role == types.MessageRoleAssistant {
			total += 3 // role prefix overhead
		} else if msg.Role == types.MessageRoleTool {
			total += 5 // tool result overhead
		}
	}
	return total
}

// --- SSE Streaming: Anthropic ---

func (c *Client) streamAnthropicResponse(ctx context.Context, events chan<- types.AssistantEvent, body io.ReadCloser) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)

	var currentText strings.Builder
	var currentToolUseID string
	var currentToolName string
	var currentToolInput strings.Builder
	var totalInputTokens int
	var totalOutputTokens int
	var cacheReadInput int
	var cacheCreation int

	for scanner.Scan() {
		if ctx.Err() != nil {
			return
		}

		line := scanner.Text()
		if line == "" || !strings.HasPrefix(line, "data: ") {
			continue
		}

		dataStr := strings.TrimPrefix(line, "data: ")
		if dataStr == "[DONE]" {
			break
		}

		var event SSEEvent
		if err := json.Unmarshal([]byte(dataStr), &event); err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("SSE parse error: %v", err)}
			continue
		}

		switch event.Type {
		case "message_start":
			if event.Usage != nil {
				totalInputTokens = int(event.Usage.InputTokens)
				totalOutputTokens = int(event.Usage.OutputTokens)
				cacheReadInput = int(event.Usage.CacheReadInput)
				cacheCreation = int(event.Usage.CacheCreation)
			}

		case "content_block_start":
			if event.ContentBlock != nil {
				currentToolUseID = event.ContentBlock.ID
				currentToolName = event.ContentBlock.Name
				currentToolInput.Reset()
				if initialInput := initialToolInputJSON(event.ContentBlock.Input); initialInput != "" {
					currentToolInput.WriteString(initialInput)
				}
			}

		case "content_block_delta":
			if event.Delta == nil {
				continue
			}
			switch event.Delta.Type {
			case "text_delta":
				if event.Delta.Text != "" {
					events <- types.NewTextDeltaEvent(event.Delta.Text)
					currentText.WriteString(event.Delta.Text)
				}
			case "input_json_delta":
				if event.Delta.PartialJSON != "" {
					currentToolInput.WriteString(event.Delta.PartialJSON)
				}
			}

		case "content_block_stop":
			if currentToolUseID != "" && currentToolName != "" {
				inputStr := currentToolInput.String()
				events <- types.NewToolUseEvent(currentToolUseID, currentToolName, inputStr)
			}
			currentToolUseID = ""
			currentToolName = ""

		case "message_delta":
			if event.Delta == nil {
				continue
			}
			if event.Usage != nil {
				totalOutputTokens += int(event.Usage.OutputTokens)
				cacheReadInput += int(event.Usage.CacheReadInput)
				cacheCreation += int(event.Usage.CacheCreation)

				usage := types.TokenUsage{
					InputTokens:    uint32(totalInputTokens),
					OutputTokens:   uint32(totalOutputTokens),
					CacheReadInput: uint32(cacheReadInput),
					CacheCreation:  uint32(cacheCreation),
				}
				events <- types.NewUsageEvent(usage)
			}

		case "ping":
			// Anthropic sends periodic ping events; ignore them
		}
	}

	if err := scanner.Err(); err != nil {
		events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("stream error: %v", err)}
	}
}

func initialToolInputJSON(input any) string {
	if input == nil {
		return ""
	}
	if object, ok := input.(map[string]interface{}); ok && len(object) == 0 {
		return ""
	}
	data, err := json.Marshal(input)
	if err != nil || string(data) == "null" || string(data) == "{}" {
		return ""
	}
	return string(data)
}

// --- SSE Streaming: OpenAI-compatible ---

func (c *Client) streamOpenAICompatibleResponse(ctx context.Context, events chan<- types.AssistantEvent, body io.ReadCloser) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)

	var currentText strings.Builder
	var rawBody strings.Builder
	var totalPromptTokens int
	var totalCompletionTokens int
	var sawDataFrame bool
	toolCalls := make(map[uint32]*openAICompatibleToolCallState)

	for scanner.Scan() {
		if ctx.Err() != nil {
			return
		}

		line := scanner.Text()
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			rawBody.WriteString(line)
			rawBody.WriteByte('\n')
			continue
		}
		sawDataFrame = true

		dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if dataStr == "[DONE]" {
			break
		}

		if err := c.processOpenAICompatibleChunk(dataStr, events, &currentText, &totalPromptTokens, &totalCompletionTokens, toolCalls); err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("SSE parse error: %v", err)}
			continue
		}
	}

	if err := scanner.Err(); err != nil {
		events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("stream error: %v", err)}
		return
	}

	if !sawDataFrame && strings.TrimSpace(rawBody.String()) != "" {
		parsed, err := parseChatCompletionResponse(rawBody.String(), 0)
		if err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("non-SSE response parse error: %v", err)}
			return
		}
		for _, event := range parsed {
			events <- event
		}
	}
}

func (c *Client) processOpenAICompatibleChunk(dataStr string, events chan<- types.AssistantEvent, currentText *strings.Builder, totalPromptTokens, totalCompletionTokens *int, toolCalls map[uint32]*openAICompatibleToolCallState) error {
	var event openAICompatibleStreamChunk
	if err := json.Unmarshal([]byte(dataStr), &event); err != nil {
		return err
	}

	if event.Error.Message != "" {
		return fmt.Errorf("provider stream error: %s", event.Error.Message)
	}

	for _, choice := range event.Choices {
		if content := textFromOpenAIContent(choice.Delta.Content); content != "" {
			events <- types.NewTextDeltaEvent(content)
			currentText.WriteString(content)
		}

		// Handle tool calls (OpenAI function calling format)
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
			flushOpenAICompatibleToolCalls(events, toolCalls)
		}
	}

	if event.Usage.TotalTokens > 0 {
		*totalPromptTokens = event.Usage.PromptTokens
		*totalCompletionTokens = event.Usage.CompletionTokens

		usage := types.TokenUsage{
			InputTokens:  uint32(*totalPromptTokens),
			OutputTokens: uint32(*totalCompletionTokens),
		}
		events <- types.NewUsageEvent(usage)
	}
	return nil
}

type openAICompatibleToolCallState struct {
	id        string
	name      string
	arguments strings.Builder
}

func flushOpenAICompatibleToolCalls(events chan<- types.AssistantEvent, toolCalls map[uint32]*openAICompatibleToolCallState) {
	indices := make([]int, 0, len(toolCalls))
	for index := range toolCalls {
		indices = append(indices, int(index))
	}
	sort.Ints(indices)
	for _, rawIndex := range indices {
		index := uint32(rawIndex)
		state := toolCalls[index]
		if state == nil || state.id == "" || state.name == "" {
			delete(toolCalls, index)
			continue
		}
		events <- types.NewToolUseEvent(state.id, state.name, state.arguments.String())
		delete(toolCalls, index)
	}
}

type openAICompatibleStreamChunk struct {
	Choices []struct {
		Delta struct {
			Role      string          `json:"role,omitempty"`
			Content   json.RawMessage `json:"content,omitempty"`
			ToolCalls []struct {
				Index    uint32 `json:"index,omitempty"`
				ID       string `json:"id,omitempty"`
				Type     string `json:"type,omitempty"`
				Function struct {
					Name      string `json:"name,omitempty"`
					Arguments string `json:"arguments,omitempty"`
				} `json:"function,omitempty"`
			} `json:"tool_calls,omitempty"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason,omitempty"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

func textFromOpenAIContent(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &blocks); err == nil {
		var b strings.Builder
		for _, block := range blocks {
			if block.Text != "" && (block.Type == "" || block.Type == "text" || block.Type == "output_text") {
				b.WriteString(block.Text)
			}
		}
		return b.String()
	}
	return ""
}

// --- HTTP request helpers ---

func (c *Client) doAnthropicRequest(ctx context.Context, bodyBytes []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/v1/messages", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	return c.httpClient.Do(req)
}

func (c *Client) doOpenAICompatibleRequest(ctx context.Context, bodyBytes []byte) (*http.Response, error) {
	url := chatCompletionsEndpoint(c.baseURL)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	return c.httpClient.Do(req)
}

// --- HTTP client ---

func newSharedHTTPClient(timeout ...time.Duration) *http.Client {
	client := &http.Client{Transport: newStreamingTransport()}
	if len(timeout) > 0 && timeout[0] > 0 {
		client.Timeout = timeout[0]
	}
	return client
}

func newStreamingTransport() *http.Transport {
	return &http.Transport{
		Proxy:                  http.ProxyFromEnvironment,
		DialContext:            (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:      true,
		MaxIdleConns:           10,
		MaxIdleConnsPerHost:    5,
		IdleConnTimeout:        90 * time.Second,
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  providerResponseHeaderTimeout,
		ExpectContinueTimeout:  1 * time.Second,
		MaxResponseHeaderBytes: 1 << 20,
	}
}

func defaultBaseURL(p config.Provider) string {
	switch p {
	case config.ProviderAnthropic:
		return "https://api.anthropic.com"
	case config.ProviderOpenAI:
		return "https://api.openai.com/v1"
	case config.ProviderXAI:
		return "https://api.x.ai/v1"
	case config.ProviderDashScope:
		return "https://dashscope.aliyuncs.com/compatible-mode/v1"
	default:
		return "https://api.anthropic.com"
	}
}

// SendOptions holds optional parameters for API calls.
type SendOptions struct {
	Model         string
	SystemPrompt  string
	Tools         []ToolDef
	ToolChoice    *ToolChoice
	Temperature   *float64
	MaxTokens     int
	StopSequences []string
}

func effectiveMaxTokens(requested int) int {
	if requested > 0 {
		return requested
	}
	return defaultMaxOutputTokens
}
