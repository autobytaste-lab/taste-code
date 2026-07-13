// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

const (
	DefaultLMStudioBaseURL   = "http://localhost:1234"
	DefaultLMStudioAPIKeyEnv = "LM_API_TOKEN"
)

// shouldPreferLMStudioNativeAPI implements the should prefer lm studio native api operation.
func shouldPreferLMStudioNativeAPI(cfg *config.RuntimeConfig, named *config.ProviderEndpointConfig) bool {
	if cfg == nil {
		return false
	}
	if explicit := normalizeOpenAIAPI(cfg.FeatureConfig.OpenAIAPI); explicit != "" {
		return explicit == "lmstudio"
	}
	if named != nil {
		if explicit := normalizeOpenAIAPI(named.OpenAIAPI); explicit != "" {
			return explicit == "lmstudio"
		}
		return valueLooksLMStudioNative(named.Type)
	}
	if cfg.FeatureConfig.DefaultProvider != nil && valueLooksLMStudioNative(*cfg.FeatureConfig.DefaultProvider) {
		return true
	}
	return false
}

// valueLooksLMStudioNative implements the value looks lm studio native operation.
func valueLooksLMStudioNative(value string) bool {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch normalized {
	case "lmstudio", "lm-studio", "lm_studio":
		return true
	default:
		return strings.Contains(normalized, "lmstudio") || strings.Contains(normalized, "lm-studio") || strings.Contains(normalized, "lm_studio")
	}
}

// lmStudioBaseURLEnvValue implements the lm studio base url env value operation.
func lmStudioBaseURLEnvValue() string {
	for _, env := range []string{"LMSTUDIO_BASE_URL", "LM_STUDIO_BASE_URL"} {
		if value := strings.TrimSpace(os.Getenv(env)); value != "" {
			return value
		}
	}
	return ""
}

// Client.buildLMStudioChatRequest implements the build lm studio chat request operation for
// the Client receiver.
func (c *Client) buildLMStudioChatRequest(messages []types.ConversationMessage, opts SendOptions, model string, maxTokens int, stream bool) ([]byte, error) {
	wireModel := stripRoutingPrefix(model)
	input := lmStudioChatInput(messages)

	// After context compaction or multi-turn conversations, native LM Studio prompt
	// templates expect `input` to be the latest user text so the jinja template can
	// find it.  Sending the full transcript as an array of {type:"message", content:...}
	// objects can cause "No user query found in messages" because each item has
	// type/content rather than role-based fields the template expects.
	//
	// Three cases:
	//  1. Last message is a User message  →  input = user text, system_prompt includes prior transcript
	//  2. A User message exists but is not last (after compaction / tool execution)
	//     →  input = user text, system_prompt includes transcript before the user message
	//  3. No User message exists at all (aggressive mid-turn compaction removed it)
	//     →  input = synthetic continuation, system_prompt includes full transcript
	var hasUserQuery bool
	if len(messages) > 1 {
		if latestText, ok := lmStudioLatestUserTextInput(messages); ok {
			input = latestText
			hasUserQuery = true
		}
	} else {
		// Single message: it is always the user query.
		_, _, hasUserQuery = lmStudioLatestUserTextIndex(messages)
	}
	// Ensure input is always a plain-text string when there are multiple messages,
	// so the jinja template can find a user query.  When compaction removes all user
	// messages (Case 3), supply a synthetic continuation so the jinja template does
	// not fail with "No user query found in messages".  The full transcript is placed
	// in system_prompt instead.
	if len(messages) > 1 {
		if _, isString := input.(string); !isString {
			if !hasUserQuery {
				input = lmStudioSyntheticContinueInput(messages)
			} else {
				input = lmStudioTranscript(messages)
			}
		}
	}

	payload := map[string]interface{}{
		"model":             wireModel,
		"input":             input,
		"stream":            stream,
		"store":             false,
		"max_output_tokens": maxTokens,
	}
	if strings.TrimSpace(opts.SystemPrompt) != "" || lmStudioInputIsLatestUserQuery(messages, input) {
		payload["system_prompt"] = lmStudioSystemPromptWithPriorTranscript(opts.SystemPrompt, messages, input, hasUserQuery)
	}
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
	if opts.EffectiveContextWindow > 0 {
		payload["context_length"] = opts.EffectiveContextWindow
	}
	if reasoning := normalizeLMStudioReasoning(opts.ReasoningEffort); reasoning != "" {
		payload["reasoning"] = reasoning
	}
	if len(opts.Tools) > 0 {
		payload["tools"] = openAICompatibleTools(opts.Tools)
	}
	if opts.ToolChoice != nil {
		payload["tool_choice"] = openAICompatibleToolChoice(opts.ToolChoice)
	}
	return json.Marshal(payload)
}

// normalizeLMStudioReasoning implements the normalize lm studio reasoning operation.
func normalizeLMStudioReasoning(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "none", "off":
		return "off"
	case "minimal", "low":
		return "low"
	case "medium":
		return "medium"
	case "high", "xhigh":
		return "high"
	case "on":
		return "on"
	default:
		return ""
	}
}

// lmStudioChatInput implements the lm studio chat input operation.
func lmStudioChatInput(messages []types.ConversationMessage) interface{} {
	items := make([]map[string]interface{}, 0, len(messages)+1)
	for _, msg := range messages {
		text := lmStudioTextForMessage(msg)
		if strings.TrimSpace(text) == "" {
			continue
		}
		items = append(items, map[string]interface{}{
			"type":    "message",
			"content": text,
		})
	}
	items = append(items, lmStudioImageInputs(messages)...)
	if len(items) == 0 {
		return ""
	}
	return items
}

// lmStudioLatestUserTextInput returns the latest user text as the provider's
// actual input. Native LM Studio prompt templates commonly derive the current
// query from the top-level input. Sending the whole transcript as input after a
// completed turn can make those templates fail with "No user query found in
// messages", even though the transcript contains User: lines.
//
// After context compaction (or provider context projection) the last message
// may not be a User message – the model may have tool-call and tool-result
// messages after the original query.  This function searches backwards through
// all messages to find the most recent User message.
func lmStudioLatestUserTextInput(messages []types.ConversationMessage) (string, bool) {
	text, _, ok := lmStudioLatestUserTextIndex(messages)
	return text, ok
}

// lmStudioLatestUserTextIndex searches backwards for the latest User message
// and returns its text, index in the slice, and whether one was found.
func lmStudioLatestUserTextIndex(messages []types.ConversationMessage) (string, int, bool) {
	for i := len(messages) - 1; i >= 0; i-- {
		msg := messages[i]
		if msg.Role != types.MessageRoleUser {
			continue
		}
		if blocksHaveAttachments(msg.Blocks) {
			return "", i, false
		}
		for _, block := range msg.Blocks {
			if block.Type != "text" {
				return "", i, false
			}
		}
		text := strings.TrimSpace(textFromBlocks(msg.Blocks))
		if text == "" {
			return "", i, false
		}
		return textFromBlocks(msg.Blocks), i, true
	}
	return "", -1, false
}

func lmStudioInputIsLatestUserQuery(messages []types.ConversationMessage, input interface{}) bool {
	if len(messages) <= 1 {
		return false
	}
	text, ok := input.(string)
	if !ok || strings.TrimSpace(text) == "" {
		return false
	}
	latest, ok := lmStudioLatestUserTextInput(messages)
	return ok && text == latest
}

func lmStudioSystemPromptWithPriorTranscript(systemPrompt string, messages []types.ConversationMessage, input interface{}, hasUserQuery bool) string {
	parts := make([]string, 0, 3)
	if trimmed := strings.TrimSpace(systemPrompt); trimmed != "" {
		parts = append(parts, trimmed)
	}
	_, userIdx, ok := lmStudioLatestUserTextIndex(messages)
	if ok && lmStudioInputIsLatestUserQuery(messages, input) && userIdx > 0 {
		prior := lmStudioTranscript(messages[:userIdx])
		if strings.TrimSpace(prior) != "" {
			parts = append(parts, "Prior conversation context:\n"+prior)
		}
	} else if !hasUserQuery && len(messages) > 0 {
		// Case 3: no User message exists in the message list (aggressive compaction
		// removed it).  Include the full transcript in system_prompt so the model
		// has context, while input is a synthetic continuation.
		full := lmStudioTranscript(messages)
		if strings.TrimSpace(full) != "" {
			parts = append(parts, "Conversation context (continue from where it left off):\n"+full)
		}
	}
	return strings.Join(parts, "\n\n")
}

// lmStudioSyntheticContinueInput returns a synthetic user input for Case 3
// where aggressive compaction removed all User messages.  Native LM Studio
// prompt templates require a user query in the top-level `input` field;
// this synthetic prompt tells the model to continue the task.
func lmStudioSyntheticContinueInput(messages []types.ConversationMessage) string {
	// Check the last message role to tailor the continuation.
	if len(messages) > 0 {
		last := messages[len(messages)-1]
		if last.Role == types.MessageRoleTool {
			return "Continue with the next step after the tool result above."
		}
	}
	return "Continue the task."
}

// lmStudioSingleUserTextInput implements the lm studio single user text input operation.
func lmStudioSingleUserTextInput(messages []types.ConversationMessage) (string, bool) {
	if len(messages) != 1 {
		return "", false
	}
	return lmStudioLatestUserTextInput(messages)
}

// lmStudioTranscript implements the lm studio transcript operation.
func lmStudioTranscript(messages []types.ConversationMessage) string {
	var out strings.Builder
	for _, msg := range messages {
		text := lmStudioTextForMessage(msg)
		if strings.TrimSpace(text) == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n\n")
		}
		out.WriteString(lmStudioRoleLabel(msg.Role))
		out.WriteString(": ")
		out.WriteString(text)
	}
	return out.String()
}

// lmStudioRoleLabel implements the lm studio role label operation.
func lmStudioRoleLabel(role types.MessageRole) string {
	switch role {
	case types.MessageRoleAssistant:
		return "Assistant"
	case types.MessageRoleSystem:
		return "System"
	case types.MessageRoleTool:
		return "Tool"
	default:
		return "User"
	}
}

// lmStudioTextForMessage implements the lm studio text for message operation.
func lmStudioTextForMessage(msg types.ConversationMessage) string {
	var parts []string
	for _, block := range msg.Blocks {
		switch block.Type {
		case "text":
			if strings.TrimSpace(block.Text) != "" {
				parts = append(parts, block.Text)
			}
		case "tool_use":
			name := strings.TrimSpace(block.ToolName)
			if name == "" {
				name = "tool"
			}
			parts = append(parts, fmt.Sprintf("[Tool call %s: %s]", name, defaultJSONString(block.ToolInput)))
		case "tool_result":
			name := strings.TrimSpace(block.ToolName)
			if name == "" {
				name = "tool"
			}
			parts = append(parts, fmt.Sprintf("[Tool result %s: %s]", name, block.Output))
		case "image":
			label := strings.TrimSpace(block.FileName)
			if label == "" {
				label = strings.TrimSpace(block.Path)
			}
			if label == "" {
				label = "image"
			}
			parts = append(parts, "[Attached image: "+label+"]")
		case "file":
			resolved, err := resolveAttachmentBlock(block)
			if err != nil {
				parts = append(parts, attachmentFallbackText(block, err))
				continue
			}
			parts = append(parts, fmt.Sprintf("Attached file %s (%s), base64 data URL:\n%s", resolved.FileName, resolved.MediaType, dataURL(resolved.MediaType, resolved.Data)))
		}
	}
	return strings.Join(parts, "\n")
}

// lmStudioImageInputs implements the lm studio image inputs operation.
func lmStudioImageInputs(messages []types.ConversationMessage) []map[string]interface{} {
	var out []map[string]interface{}
	for _, msg := range messages {
		for _, block := range msg.Blocks {
			if block.Type != "image" {
				continue
			}
			resolved, err := resolveAttachmentBlock(block)
			if err != nil {
				continue
			}
			out = append(out, map[string]interface{}{
				"type":     "image",
				"data_url": dataURL(resolved.MediaType, resolved.Data),
			})
		}
	}
	return out
}

// Client.doLMStudioChatRequest implements the do lm studio chat request operation for the
// Client receiver.
func (c *Client) doLMStudioChatRequest(ctx context.Context, bodyBytes []byte) (*http.Response, error) {
	return c.doRequestWithRetry(ctx, func(ctx context.Context) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, lmStudioChatEndpoint(c.baseURL), bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		if bearer := c.providerBearerToken(); bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		return c.httpClient.Do(req)
	})
}

// lmStudioChatEndpoint implements the lm studio chat endpoint operation.
func lmStudioChatEndpoint(baseURL string) string {
	base := lmStudioAPIBaseURL(baseURL)
	if strings.HasSuffix(base, "/api/v1/chat") {
		return base
	}
	return strings.TrimRight(base, "/") + "/api/v1/chat"
}

// lmStudioModelsEndpoint implements the lm studio models endpoint operation.
func lmStudioModelsEndpoint(baseURL string) string {
	base := lmStudioAPIBaseURL(baseURL)
	if strings.HasSuffix(base, "/api/v1/models") {
		return base
	}
	return strings.TrimRight(base, "/") + "/api/v1/models"
}

// lmStudioAPIBaseURL implements the lm studio api base url operation.
func lmStudioAPIBaseURL(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = DefaultLMStudioBaseURL
	}
	lower := strings.ToLower(base)
	for _, suffix := range []string{"/api/v1/chat", "/api/v1/models", "/api/v1", "/v1/responses", "/v1/chat/completions", "/v1"} {
		if strings.HasSuffix(lower, suffix) {
			return strings.TrimRight(base[:len(base)-len(suffix)], "/")
		}
	}
	return base
}

// Client.streamLMStudioChatResponse implements the stream lm studio chat response operation
// for the Client receiver.
func (c *Client) streamLMStudioChatResponse(ctx context.Context, events chan<- types.AssistantEvent, body io.ReadCloser) {
	var currentText strings.Builder
	var currentReasoning strings.Builder
	var rawBody strings.Builder
	var sawDataFrame bool
	var currentEvent string
	var promptProcessingEndEmitted bool
	var stopReasonEmitted bool
	var resultEmitted bool
	toolCalls := make(map[uint32]*openAICompatibleToolCallState)
	emittedToolCalls := make(map[string]struct{})

	err := forEachStreamLine(body, func(line string) (bool, error) {
		if ctx.Err() != nil {
			return false, nil
		}
		if line == "" {
			currentEvent = ""
			return true, nil
		}
		if strings.HasPrefix(line, "event:") {
			currentEvent = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			promptProcessingEndEmitted = false
			switch currentEvent {
			case "prompt_processing.start", "prompt_processing.progress":
				events <- types.AssistantEvent{Type: types.EventPromptProcessing}
			case "prompt_processing.end":
				events <- types.AssistantEvent{Type: types.EventPromptProcessingDone}
				promptProcessingEndEmitted = true
			}
			return true, nil
		}
		if !strings.HasPrefix(line, "data:") {
			rawBody.WriteString(line)
			rawBody.WriteByte('\n')
			return true, nil
		}
		sawDataFrame = true
		dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if currentEvent == "prompt_processing.start" || currentEvent == "prompt_processing.progress" || currentEvent == "prompt_processing.end" {
			if currentEvent == "prompt_processing.end" && !promptProcessingEndEmitted {
				events <- types.AssistantEvent{Type: types.EventPromptProcessingDone}
				promptProcessingEndEmitted = true
			}
			return true, nil
		}
		if dataStr == "[DONE]" {
			return false, nil
		}
		if err := processLMStudioChatFrame(dataStr, currentEvent, events, &currentText, &currentReasoning, &stopReasonEmitted, &resultEmitted, toolCalls, emittedToolCalls); err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("SSE parse error: %v", err)}
			return true, nil
		}
		return true, nil
	})
	if err != nil {
		events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("stream error: %v", err)}
		return
	}
	if !sawDataFrame && strings.TrimSpace(rawBody.String()) != "" {
		payload, err := lmStudioChatPayloadFromBody([]byte(rawBody.String()))
		if err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("non-SSE response parse error: %v", err)}
			return
		}
		emitLMStudioChatResult(events, &currentText, &currentReasoning, payload, &stopReasonEmitted, &resultEmitted, toolCalls, emittedToolCalls)
		return
	}
	if sawDataFrame {
		// Always check for text-embedded tool calls, even when
		// stopReasonEmitted is true. Some local providers embed tool
		// call markers (e.g. <tool_call>) in content/reasoning text
		// instead of using structured tool call events.
		// Include both text and reasoning content so markers hidden
		// inside thinking/reasoning blocks are found.
		combinedText := currentText.String()
		if reasoning := currentReasoning.String(); reasoning != "" {
			combinedText = combinedText + reasoning
		}
		extracted := maybeExtractToolCallsFromText(events, combinedText, ToolCallParserAuto, toolCalls, emittedToolCalls)
		// Always flush remaining tool calls and emit end_turn when the
		// stream ends naturally.  When tool calls are extracted from text
		// (common with local providers) the extraction helper already
		// flushed them, but we still need to send end_turn so the UI
		// knows the turn has finished.
		if !extracted {
			flushOpenAICompatibleToolCalls(events, toolCalls, emittedToolCalls)
		}
		if !stopReasonEmitted {
			events <- types.NewMessageDeltaEvent("end_turn", types.TokenUsage{})
		}
	}
}

// processLMStudioChatFrame implements the process lm studio chat frame operation.
func processLMStudioChatFrame(dataStr, eventName string, events chan<- types.AssistantEvent, currentText, currentReasoning *strings.Builder, stopReasonEmitted *bool, resultEmitted *bool, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) error {
	var frame map[string]interface{}
	if err := json.Unmarshal([]byte(dataStr), &frame); err != nil {
		return err
	}
	eventType := strings.TrimSpace(textFromUntypedProviderContent(frame["type"]))
	if eventType == "" {
		eventType = strings.TrimSpace(eventName)
		if eventType != "" {
			frame["type"] = eventType
		}
	}
	switch eventType {
	case "chat.start", "message.start", "reasoning.start", "reasoning.end", "model_load.start", "model_load.progress", "model_load.end":
		return nil
	case "message.end":
		if reason := finishReasonFromProviderPayload(frame); reason != "" {
			events <- types.NewMessageDeltaEvent(reason, types.TokenUsage{})
			*stopReasonEmitted = true
		}
		return nil
	case "tool_call.start", "tool_call.arguments", "tool_call.delta", "tool_call.success", "tool_call.end":
		processLMStudioNativeToolCallFrame(eventType, frame, events, toolCalls, emittedToolCalls)
		return nil
	case "message.delta":
		text := textFromUntypedProviderContent(frame["content"])
		if text == "" {
			text = textFromUntypedProviderContent(frame["delta"])
		}
		if delta := incrementalLMStudioStreamText(currentText.String(), text); delta != "" {
			events <- types.NewTextDeltaEvent(delta)
			currentText.WriteString(delta)
		}
	case "reasoning.delta":
		text := textFromUntypedProviderContent(frame["content"])
		if text == "" {
			text = textFromUntypedProviderContent(frame["delta"])
		}
		if delta := incrementalLMStudioStreamText(currentReasoning.String(), text); delta != "" {
			events <- types.NewReasoningDeltaEvent(delta)
			currentReasoning.WriteString(delta)
		}
	case "prompt_processing.start", "prompt_processing.progress":
		events <- types.AssistantEvent{Type: types.EventPromptProcessing}
	case "prompt_processing.end":
		events <- types.AssistantEvent{Type: types.EventPromptProcessingDone}
	case "tool_call.failure", "invalid_tool_call":
		if message := providerErrorMessage(frame["error"]); message != "" {
			return fmt.Errorf("provider stream error: %s", message)
		}
		if reason := textFromUntypedProviderContent(frame["reason"]); reason != "" {
			return fmt.Errorf("provider tool call error: %s", reason)
		}
	case "chat.end":
		if *resultEmitted {
			return nil
		}
		result, _ := frame["result"].(map[string]interface{})
		if len(result) == 0 {
			result = frame
		}
		emitLMStudioChatResult(events, currentText, currentReasoning, result, stopReasonEmitted, resultEmitted, toolCalls, emittedToolCalls)
	case "error":
		if message := providerErrorMessage(frame["error"]); message != "" {
			return fmt.Errorf("provider stream error: %s", message)
		}
		if message := providerErrorMessage(frame); message != "" {
			return fmt.Errorf("provider stream error: %s", message)
		}
		return fmt.Errorf("provider stream error")
	}
	return nil
}

// incrementalLMStudioStreamText normalizes native LM Studio text stream frames.
// Some LM Studio builds emit true token deltas, while others emit cumulative
// content snapshots in message.delta/reasoning.delta frames. A few builds can
// also replay a small amount of already-emitted text at chunk boundaries (for
// example, emitted="Let me grab " incoming="grab the rest"). The UI appends
// every AssistantEvent text delta it receives, so each provider frame must be
// reduced to only the not-yet-emitted suffix to avoid duplicated assistant text.
func incrementalLMStudioStreamText(emitted, incoming string) string {
	if strings.TrimSpace(incoming) == "" {
		return ""
	}
	if emitted == "" {
		return incoming
	}
	if incoming == emitted {
		return ""
	}
	if strings.HasPrefix(incoming, emitted) {
		return strings.TrimPrefix(incoming, emitted)
	}
	if len(incoming) >= 8 && strings.Contains(emitted, incoming) {
		return ""
	}
	if overlap := lmStudioTextOverlapSuffixPrefix(emitted, incoming); overlap >= 8 {
		return incoming[overlap:]
	}
	return incoming
}

// lmStudioTextOverlapSuffixPrefix returns the longest byte length for which the suffix of left
// is the prefix of right. LM Studio stream text is UTF-8, and overlap candidates are advanced by
// range indexes so we only return valid rune boundaries.
func lmStudioTextOverlapSuffixPrefix(left, right string) int {
	maxLen := len(left)
	if len(right) < maxLen {
		maxLen = len(right)
	}
	best := 0
	for i := range right {
		if i == 0 || i > maxLen {
			continue
		}
		if strings.HasSuffix(left, right[:i]) {
			best = i
		}
	}
	if maxLen == len(right) || maxLen == len(left) {
		if strings.HasSuffix(left, right[:maxLen]) {
			best = maxLen
		}
	}
	return best
}

// processLMStudioNativeToolCallFrame implements the process lm studio native tool call frame
// operation.
func processLMStudioNativeToolCallFrame(eventType string, frame map[string]interface{}, events chan<- types.AssistantEvent, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) {
	index := uint32FromInterface(firstLMStudioNativeToolCallValue(frame, "index", "tool_call_index", "output_index"))
	state := toolCalls[index]
	if state == nil {
		state = &openAICompatibleToolCallState{}
		toolCalls[index] = state
	}
	mergeLMStudioNativeToolCallFrame(state, frame)
	if eventType == "tool_call.success" || eventType == "tool_call.end" {
		flushOpenAICompatibleToolCallIndex(events, toolCalls, index, emittedToolCalls)
	}
}

// mergeLMStudioNativeToolCallFrame implements the merge lm studio native tool call frame operation.
func mergeLMStudioNativeToolCallFrame(state *openAICompatibleToolCallState, frame map[string]interface{}) {
	if state == nil {
		return
	}
	if id := textFromUntypedProviderContent(firstLMStudioNativeToolCallValue(frame, "call_id", "tool_call_id", "id")); id != "" {
		state.id = id
	}
	if name := textFromUntypedProviderContent(firstLMStudioNativeToolCallValue(frame, "name")); name != "" {
		state.name = name
	}
	if fn, ok := frame["function"].(map[string]interface{}); ok {
		if name := textFromUntypedProviderContent(fn["name"]); name != "" {
			state.name = name
		}
		if arguments := jsonStringFromUntypedProviderContent(fn["arguments"]); arguments != "" {
			if isLMStudioToolArgumentDelta(frame) {
				state.arguments.WriteString(arguments)
			} else {
				state.arguments.Reset()
				state.arguments.WriteString(arguments)
			}
		}
	}
	if arguments := jsonStringFromUntypedProviderContent(firstLMStudioNativeToolCallValue(frame, "arguments", "args", "input")); arguments != "" {
		if isLMStudioToolArgumentDelta(frame) {
			state.arguments.WriteString(arguments)
		} else {
			state.arguments.Reset()
			state.arguments.WriteString(arguments)
		}
	}
	if delta := textFromUntypedProviderContent(firstLMStudioNativeToolCallValue(frame, "arguments_delta", "delta")); delta != "" {
		state.arguments.WriteString(delta)
	}
}

// firstLMStudioNativeToolCallValue implements the first lm studio native tool call value operation.
func firstLMStudioNativeToolCallValue(frame map[string]interface{}, keys ...string) interface{} {
	for _, key := range keys {
		if value, ok := frame[key]; ok && value != nil {
			return value
		}
	}
	for _, containerKey := range []string{"tool_call", "toolCall", "call"} {
		if nested, ok := frame[containerKey].(map[string]interface{}); ok {
			for _, key := range keys {
				if value, ok := nested[key]; ok && value != nil {
					return value
				}
			}
			if fn, ok := nested["function"].(map[string]interface{}); ok {
				for _, key := range keys {
					if value, ok := fn[key]; ok && value != nil {
						return value
					}
				}
			}
		}
	}
	return nil
}

// isLMStudioToolArgumentDelta implements the is lm studio tool argument delta operation.
func isLMStudioToolArgumentDelta(frame map[string]interface{}) bool {
	eventType := strings.TrimSpace(textFromUntypedProviderContent(frame["type"]))
	return eventType == "tool_call.arguments" || eventType == "tool_call.delta"
}

// textFromLMStudioChatResponse implements the text from lm studio chat response operation.
func textFromLMStudioChatResponse(body []byte) (string, error) {
	payload, err := lmStudioChatPayloadFromBody(body)
	if err != nil {
		return "", err
	}
	return textFromLMStudioChatResult(payload), nil
}

// textFromLMStudioChatResult implements the text from lm studio chat result operation.
func textFromLMStudioChatResult(raw interface{}) string {
	payload, ok := raw.(map[string]interface{})
	if !ok {
		return ""
	}
	if result, ok := payload["result"].(map[string]interface{}); ok {
		payload = result
	}
	if text := textFromUntypedProviderContent(payload["output_text"]); text != "" {
		return text
	}
	var out strings.Builder
	if items, ok := payload["output"].([]interface{}); ok {
		for _, rawItem := range items {
			item, _ := rawItem.(map[string]interface{})
			if text := lmStudioOutputItemText(item); text != "" {
				out.WriteString(text)
			}
		}
	}
	return out.String()
}

// lmStudioChatPayloadFromBody implements the lm studio chat payload from body operation.
func lmStudioChatPayloadFromBody(body []byte) (map[string]interface{}, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	if message := providerErrorMessage(payload["error"]); message != "" {
		return nil, fmt.Errorf("provider response error: %s", message)
	}
	if result, ok := payload["result"].(map[string]interface{}); ok {
		payload = result
		if message := providerErrorMessage(payload["error"]); message != "" {
			return nil, fmt.Errorf("provider response error: %s", message)
		}
	}
	return payload, nil
}

// emitLMStudioChatResult implements the emit lm studio chat result operation.
func emitLMStudioChatResult(events chan<- types.AssistantEvent, currentText, currentReasoning *strings.Builder, result map[string]interface{}, stopReasonEmitted *bool, resultEmitted *bool, toolCalls map[uint32]*openAICompatibleToolCallState, emittedToolCalls map[string]struct{}) {
	if len(result) == 0 {
		return
	}
	*resultEmitted = true
	emittedOrderedText := false
	if items, ok := result["output"].([]interface{}); ok {
		for _, rawItem := range items {
			item, _ := rawItem.(map[string]interface{})
			switch strings.TrimSpace(textFromUntypedProviderContent(item["type"])) {
			case "message", "":
				text := lmStudioOutputItemText(item)
				if strings.TrimSpace(text) != "" {
					emitOpenAIResponsesCompletedText(events, currentText, text)
					emittedOrderedText = true
				}
			case "reasoning":
				if currentReasoning.Len() == 0 {
					if text := lmStudioOutputItemText(item); text != "" {
						events <- types.NewReasoningDeltaEvent(text)
						currentReasoning.WriteString(text)
					}
				}
			case "function_call", "tool_call":
				emitOpenAIResponsesFunctionCallItem(events, uint32(len(toolCalls)), item, toolCalls, emittedToolCalls)
			}
		}
	}
	if !emittedOrderedText {
		// Native LM Studio may include both an aggregate output_text and an ordered output
		// item list. When tools are interleaved with assistant messages, output_text flattens
		// the assistant text and loses the provider's item order, which makes the TUI render
		// assistant text before/after the wrong tool block. Only use it as a fallback when no
		// ordered message item supplied text.
		if text := textFromUntypedProviderContent(result["output_text"]); text != "" {
			emitOpenAIResponsesCompletedText(events, currentText, text)
		}
	}
	flushOpenAICompatibleToolCalls(events, toolCalls, emittedToolCalls)
	if usage, ok := lmStudioUsageFromStats(result["stats"]); ok {
		events <- types.NewUsageEvent(usage)
	}
	events <- types.NewMessageDeltaEvent(lmStudioFinishReason(result), types.TokenUsage{})
	*stopReasonEmitted = true
}

// lmStudioFinishReason implements the lm studio finish reason operation.
func lmStudioFinishReason(result map[string]interface{}) string {
	if reason := finishReasonFromProviderPayload(result); reason != "" {
		return reason
	}
	return "end_turn"
}

// lmStudioOutputItemText implements the lm studio output item text operation.
func lmStudioOutputItemText(item map[string]interface{}) string {
	if len(item) == 0 {
		return ""
	}
	typ := strings.TrimSpace(textFromUntypedProviderContent(item["type"]))
	switch typ {
	case "", "message", "reasoning":
		return textFromUntypedProviderContent(item["content"])
	default:
		return ""
	}
}

// lmStudioUsageFromStats implements the lm studio usage from stats operation.
func lmStudioUsageFromStats(raw interface{}) (types.TokenUsage, bool) {
	stats, ok := raw.(map[string]interface{})
	if !ok {
		return types.TokenUsage{}, false
	}
	inputTokens := intFromInterface(stats["input_tokens"])
	outputTokens := intFromInterface(stats["total_output_tokens"])
	if outputTokens == 0 {
		outputTokens = intFromInterface(stats["output_tokens"])
	}
	totalTokens := inputTokens + outputTokens
	if inputTokens == 0 && outputTokens == 0 {
		return types.TokenUsage{}, false
	}
	return types.TokenUsage{
		InputTokens:  uint32(inputTokens),
		OutputTokens: uint32(outputTokens),
		TotalTokens:  uint32(totalTokens),
	}, true
}
