// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
	"github.com/zendev-sh/goai/provider"
	"github.com/zendev-sh/goai/provider/vllm"
)

// streamGoAIVLLMOrFallback streams a compatible vLLM request through goai, falling back to
// TasteCode's existing OpenAI-compatible vLLM path before any goai network side effects when
// goai cannot preserve the request shape.
func (c *Client) streamGoAIVLLMOrFallback(ctx context.Context, messages []types.ConversationMessage, opts SendOptions) (<-chan types.AssistantEvent, error) {
	if reason := c.goaiVLLMPreflightUnsupported(messages, opts); reason != "" {
		log.Printf("vllm-goai fallback: unsupported request feature %q; using existing vLLM OpenAI-compatible adapter", reason)
		return c.streamOpenAICompatibleFallback(ctx, messages, opts)
	}
	params, err := c.goaiVLLMGenerateParams(messages, opts)
	if err != nil {
		log.Printf("vllm-goai fallback: unsupported request feature %q; using existing vLLM OpenAI-compatible adapter", err.Error())
		return c.streamOpenAICompatibleFallback(ctx, messages, opts)
	}
	modelID := c.model
	if strings.TrimSpace(opts.Model) != "" {
		modelID = strings.TrimSpace(opts.Model)
	}
	lmOpts := []vllm.Option{vllm.WithBaseURL(c.baseURL), vllm.WithHTTPClient(c.httpClient)}
	if apiKey := strings.TrimSpace(c.providerAPIKey()); apiKey != "" {
		lmOpts = append(lmOpts, vllm.WithAPIKey(apiKey))
	}
	lm := vllm.Chat(modelID, lmOpts...)
	stream, err := lm.DoStream(ctx, params)
	if err != nil {
		return nil, err
	}
	out := make(chan types.AssistantEvent, 64)
	go c.forwardGoAIVLLMStream(ctx, stream.Stream, out)
	return out, nil
}

func (c *Client) goaiVLLMPreflightUnsupported(messages []types.ConversationMessage, opts SendOptions) string {
	_ = messages
	if c == nil || c.provider != config.ProviderOpenAI {
		return "non_openai_provider"
	}
	if c.usesOpenAIResponsesAPI() {
		return "responses_api"
	}
	if c.usesOpenAICodexBackend() {
		return "codex_backend"
	}
	if opts.ResponseFormat != "" && strings.TrimSpace(opts.ResponseFormat) != "json_object" && strings.TrimSpace(opts.ResponseFormat) != "json_schema" {
		return "response_format_" + opts.ResponseFormat
	}
	// goaiVLLMGenerateParams sets System="" and goaiVLLMBuildMessagesAndSystem
	// inserts system content as the first message in the Messages array, so the
	// empty System field does not produce a duplicate or misplaced system message.
	// The goai library's ConvertMessages only prepends System when non-empty.
	// This path now correctly handles streaming tool calls through structured
	// ChunkToolCallStreamStart/Delta/Final chunks, which is more reliable than
	// text-embedded XML extraction used by the OpenAI-compatible fallback path.
	return ""
}

func (c *Client) goaiVLLMGenerateParams(messages []types.ConversationMessage, opts SendOptions) (provider.GenerateParams, error) {
	// Build messages array with system content preserved inline, and
	// combine all system content (runtime opts + compaction summaries)
	// into a single system string.  The messages array is the critical
	// path: many vLLM chat templates only look at the messages array
	// and ignore the separate System field.
	msgs, _ := goaiVLLMBuildMessagesAndSystem(messages, opts)

	providerOpts := map[string]any{}
	// Only enable vLLM thinking when ReasoningEffort is explicitly requested,
	// matching the DeepSeek/Codex pattern.  Unconditional enable_thinking causes
	// non-reasoning models to get stuck in thinking loops where they consume all
	// tokens on reasoning without producing any text or tool calls.
	if effort := normalizeReasoningEffort(opts.ReasoningEffort); effort != "" {
		providerOpts["enable_thinking"] = true
	}

	params := provider.GenerateParams{
		Messages: msgs,
		// Keep vLLM system instructions only in Messages. Some goai/vLLM
		// serialization paths materialize GenerateParams.System as an additional
		// system message after the conversation, which vLLM rejects with
		// "System message must be at the beginning." goaiVLLMBuildMessagesAndSystem
		// already inserts the merged runtime + compaction system prompt as the first
		// message so chat templates that ignore a separate System field still see it.
		System:          "",
		MaxOutputTokens: effectiveMaxTokens(opts.MaxTokens),
		Temperature:     opts.Temperature,
		TopP:            opts.TopP,
		StopSequences:   append([]string(nil), opts.StopSequences...),
		Tools:           goaiVLLMTools(opts.Tools),
		ProviderOptions: providerOpts,
	}
	// Do not also set params.System; see the comment above for why vLLM keeps
	// system content exclusively as the first chat message.

	return params, nil
}

// goaiVLLMBuildMessagesAndSystem constructs the messages array and combined
// system prompt for a vLLM request.  System messages (including compaction
// summaries) are placed at the front of the messages array so the vLLM chat
// template can always find them, even when the separate System field is
// ignored by some templates.
func goaiVLLMBuildMessagesAndSystem(messages []types.ConversationMessage, opts SendOptions) ([]provider.Message, string) {
	// Collect all system content: runtime opts.SystemPrompt + any system
	// messages from the conversation (compaction summaries, etc.).
	systemParts := make([]provider.Part, 0)
	if opts.SystemPrompt != "" {
		systemParts = append(systemParts, provider.Part{Type: provider.PartText, Text: opts.SystemPrompt})
	}

	// Also extract system messages from the conversation history (compaction)
	for _, msg := range messages {
		if msg.Role == types.MessageRoleSystem {
			for _, block := range msg.Blocks {
				if (block.Type == "text" || block.Type == "steer_prompt") && block.Text != "" {
					systemParts = append(systemParts, provider.Part{Type: provider.PartText, Text: block.Text})
				}
			}
		}
	}

	combinedSystem := ""
	if len(systemParts) > 0 {
		// Merge all system content
		var sb strings.Builder
		for i, part := range systemParts {
			if i > 0 {
				sb.WriteString("\n\n")
			}
			sb.WriteString(part.Text)
		}
		combinedSystem = sb.String()
	}

	// Build messages array, stripping system messages (they're in systemParts now)
	msgs := make([]provider.Message, 0, len(messages))
	for _, msg := range messages {
		if msg.Role == types.MessageRoleSystem {
			continue
		}
		parts := make([]provider.Part, 0, len(msg.Blocks))
		for _, block := range msg.Blocks {
			switch block.Type {
			case "text", "steer_prompt":
				if block.Text != "" {
					parts = append(parts, provider.Part{Type: provider.PartText, Text: block.Text})
				}
			case "reasoning":
				if block.Text != "" {
					parts = append(parts, provider.Part{Type: provider.PartReasoning, Text: block.Text})
				}
			case "tool_use":
				parts = append(parts, provider.Part{Type: provider.PartToolCall, ToolCallID: block.ToolUseID, ToolName: block.ToolName, ToolInput: json.RawMessage(block.ToolInput)})
			case "tool_result":
				parts = append(parts, provider.Part{Type: provider.PartToolResult, ToolCallID: block.ToolUseID, ToolName: block.ToolName, ToolOutput: block.Output})
			}
		}
		if len(parts) == 0 {
			continue
		}
		msgs = append(msgs, provider.Message{Role: goaiVLLMRole(msg.Role), Content: parts})
	}

	msgs = goaiVLLMEnsureUserQuery(msgs)

	// Re-insert the combined system content as a system message at the front
	// of the messages array.  Many vLLM chat templates only inspect the
	// messages array and completely ignore the separate System field, so
	// putting system content in both places guarantees it reaches the model.
	if combinedSystem != "" {
		// Only insert if the first message isn't already a system message
		// (e.g. after some provider-level projection).
		if len(msgs) == 0 || msgs[0].Role != provider.RoleSystem {
			msgs = append([]provider.Message{{
				Role:    provider.RoleSystem,
				Content: []provider.Part{{Type: provider.PartText, Text: combinedSystem}},
			}}, msgs...)
		}
	}

	return msgs, combinedSystem
}

func goaiVLLMEnsureUserQuery(messages []provider.Message) []provider.Message {
	if len(messages) == 0 {
		return []provider.Message{goaiVLLMContinueMessage()}
	}
	lastRole := messages[len(messages)-1].Role
	if lastRole == provider.RoleUser || lastRole == provider.RoleAssistant {
		return messages
	}
	out := append([]provider.Message(nil), messages...)
	out = append(out, goaiVLLMContinueMessage())
	return out
}

func goaiVLLMContinueMessage() provider.Message {
	return provider.Message{
		Role:    provider.RoleUser,
		Content: []provider.Part{{Type: provider.PartText, Text: "Continue."}},
	}
}

func goaiVLLMRole(role types.MessageRole) provider.Role {
	switch role {
	case types.MessageRoleAssistant:
		return provider.RoleAssistant
	case types.MessageRoleTool:
		return provider.RoleTool
	default:
		return provider.RoleUser
	}
}

func goaiVLLMTools(tools []ToolDef) []provider.ToolDefinition {
	out := make([]provider.ToolDefinition, 0, len(tools))
	for _, tool := range tools {
		desc := ""
		if tool.Description != nil {
			desc = *tool.Description
		}
		out = append(out, provider.ToolDefinition{Name: tool.Name, Description: desc, InputSchema: tool.InputSchema})
	}
	return out
}

func goaiVLLMToolChoice(choice ToolChoice) string {
	switch strings.ToLower(strings.TrimSpace(choice.Type)) {
	case "auto", "none", "required":
		return strings.ToLower(strings.TrimSpace(choice.Type))
	case "tool":
		return strings.TrimSpace(choice.Name)
	default:
		if strings.TrimSpace(choice.Name) != "" {
			return strings.TrimSpace(choice.Name)
		}
		return strings.TrimSpace(choice.Type)
	}
}

func (c *Client) forwardGoAIVLLMStream(ctx context.Context, chunks <-chan provider.StreamChunk, out chan<- types.AssistantEvent) {
	defer close(out)
	var textForwarder streamDeltaForwarder
	var reasoningForwarder streamDeltaForwarder
	toolCalls := newGoAIVLLMToolCallAccumulator()
	// currentText accumulates the full content + reasoning so that tool call
	// markers the server embedded as text/XML (e.g. <tool_call><function=...>)
	// can be recovered at the end of the stream. Mirrors the OpenAI-compatible
	// path (client.go processOpenAICompatibleChunk / maybeExtractToolCallsFromText),
	// where reasoning text is also written into the parse buffer because Qwen3/GLM
	// sometimes place tool call markup inside the thinking block rather than as
	// structured chunks.
	var currentText strings.Builder
	for chunk := range chunks {
		select {
		case <-ctx.Done():
			return
		default:
		}
		switch chunk.Type {
		case provider.ChunkText:
			if delta := textForwarder.delta(chunk.Text); delta != "" {
				out <- types.NewTextDeltaEvent(delta)
			}
			if chunk.Text != "" {
				currentText.WriteString(chunk.Text)
			}
		case provider.ChunkReasoning:
			if delta := reasoningForwarder.delta(chunk.Text); delta != "" {
				out <- types.NewReasoningDeltaEvent(delta)
			}
			// Reasoning text may contain the only copy of the tool call markup;
			// accumulate it so the fallback extractor below can find it.
			if chunk.Text != "" {
				currentText.WriteString(chunk.Text)
			}
		case provider.ChunkToolCallStreamStart:
			if vllmToolTraceEnabled() {
				log.Printf("vllm-tool-trace layer=api.goai phase=chunk_start id=%q name=%q input_bytes=%d",
					chunk.ToolCallID, chunk.ToolName, len(chunk.ToolInput))
			}
			toolCalls.recordStart(chunk)
		case provider.ChunkToolCallDelta:
			if vllmToolTraceEnabled() {
				log.Printf("vllm-tool-trace layer=api.goai phase=chunk_delta id=%q name=%q input_bytes=%d fp=%s",
					chunk.ToolCallID, chunk.ToolName, len(chunk.ToolInput), toolTraceInputFingerprint(chunk.ToolName, chunk.ToolInput))
			}
			toolCalls.recordDelta(chunk)
		case provider.ChunkToolCall:
			if vllmToolTraceEnabled() {
				log.Printf("vllm-tool-trace layer=api.goai phase=chunk_final id=%q name=%q input_bytes=%d fp=%s",
					chunk.ToolCallID, chunk.ToolName, len(chunk.ToolInput), toolTraceInputFingerprint(chunk.ToolName, chunk.ToolInput))
			}
			toolCalls.recordFinal(chunk)
			toolCalls.flushID(out, chunk.ToolCallID)
		case provider.ChunkFinish, provider.ChunkStepFinish:
			if vllmToolTraceEnabled() {
				log.Printf("vllm-tool-trace layer=api.goai phase=chunk_finish type=%q finish_reason=%q",
					string(chunk.Type), string(chunk.FinishReason))
			}
			toolCalls.flushAll(out)
			if usage := goaiVLLMUsage(chunk.Usage); usage.TotalTokens > 0 || usage.InputTokens > 0 || usage.OutputTokens > 0 {
				out <- types.NewUsageEvent(usage)
			}
			if chunk.FinishReason != "" {
				out <- types.NewMessageDeltaEvent(string(chunk.FinishReason), types.TokenUsage{})
			}
			if chunk.Type == provider.ChunkFinish {
				out <- types.NewMessageStopEvent()
			}
		case provider.ChunkError:
			if chunk.Error != nil {
				out <- types.AssistantEvent{Type: "error", TextDelta: fmt.Sprintf("stream error: %v", chunk.Error)}
			}
		}
	}
	toolCalls.flushAll(out)
	// Fallback: recover tool calls the server embedded as text/XML in
	// content/reasoning instead of as structured chunks. This is the same
	// recovery the OpenAI-compatible path performs (client.go
	// maybeExtractToolCallsFromText). It only runs when no structured tool
	// calls were emitted, so a server that emits both formats does not get
	// double-extracted; the shared emitted set (id + fingerprint keys) also
	// dedupes against any structured call that was flushed just above.
	if len(toolCalls.emitted) == 0 {
		maybeExtractToolCallsFromText(out, currentText.String(), c.toolCallParser, map[uint32]*openAICompatibleToolCallState{}, toolCalls.emitted)
	}
}

type goaiVLLMToolCallAccumulator struct {
	calls   map[string]*openAICompatibleToolCallState
	order   []string
	emitted map[string]struct{}
}

func newGoAIVLLMToolCallAccumulator() *goaiVLLMToolCallAccumulator {
	return &goaiVLLMToolCallAccumulator{
		calls:   make(map[string]*openAICompatibleToolCallState),
		emitted: make(map[string]struct{}),
	}
}

func (a *goaiVLLMToolCallAccumulator) recordStart(chunk provider.StreamChunk) {
	state := a.stateFor(chunk)
	state.requireArguments = true
	if chunk.ToolCallID != "" {
		state.id = chunk.ToolCallID
	}
	if chunk.ToolName != "" {
		state.name = chunk.ToolName
	}
}

func (a *goaiVLLMToolCallAccumulator) recordDelta(chunk provider.StreamChunk) {
	state := a.stateFor(chunk)
	state.requireArguments = true
	if chunk.ToolCallID != "" {
		state.id = chunk.ToolCallID
	}
	if chunk.ToolName != "" {
		state.name = chunk.ToolName
	}
	if chunk.ToolInput != "" {
		state.hasArguments = true
		appendGoAIVLLMToolInputDelta(state, chunk.ToolInput)
	}
}

func appendGoAIVLLMToolInputDelta(state *openAICompatibleToolCallState, input string) {
	if state == nil || input == "" {
		return
	}
	current := state.arguments.String()
	if current == "" {
		state.arguments.WriteString(input)
		return
	}
	// goai/vLLM can surface tool-call arguments as either true deltas or as
	// cumulative snapshots of the JSON arguments decoded so far. Appending a
	// cumulative snapshot verbatim corrupts paths for write/read tools, e.g.
	// {"path":"lib/a.dart"}{"path":"lib/a.dart","content":...}, which can
	// make downstream file tools see duplicated or malformed filenames. Treat a
	// strict superset of the accumulated argument string as a snapshot and append
	// only its suffix; suppress exact repeated snapshots.
	if input == current {
		return
	}
	if strings.HasPrefix(input, current) && len(input) > len(current) {
		state.arguments.WriteString(strings.TrimPrefix(input, current))
		return
	}
	state.arguments.WriteString(input)
}

func (a *goaiVLLMToolCallAccumulator) recordFinal(chunk provider.StreamChunk) {
	state := a.stateFor(chunk)
	state.requireArguments = true
	if chunk.ToolCallID != "" {
		state.id = chunk.ToolCallID
	}
	if chunk.ToolName != "" {
		state.name = chunk.ToolName
	}
	if chunk.ToolInput != "" {
		state.hasArguments = true
		state.arguments.Reset()
		state.arguments.WriteString(chunk.ToolInput)
	}
}

func (a *goaiVLLMToolCallAccumulator) flushID(out chan<- types.AssistantEvent, id string) {
	if id == "" {
		return
	}
	state := a.calls[id]
	if state == nil {
		return
	}
	if emitted := emitOpenAICompatibleToolUse(out, state, a.emitted); emitted {
		if vllmToolTraceEnabled() {
			input := normalizeOpenAICompatibleToolInput(state.name, state.arguments.String())
			log.Printf("vllm-tool-trace layer=api.goai phase=flush_emit id=%q name=%q fp=%s input_bytes=%d",
				state.id, state.name, toolTraceInputFingerprint(state.name, input), len(input))
		}
		delete(a.calls, id)
	} else if vllmToolTraceEnabled() {
		input := normalizeOpenAICompatibleToolInput(state.name, state.arguments.String())
		log.Printf("vllm-tool-trace layer=api.goai phase=flush_suppress id=%q name=%q fp=%s input_bytes=%d",
			state.id, state.name, toolTraceInputFingerprint(state.name, input), len(input))
	}
}

func (a *goaiVLLMToolCallAccumulator) flushAll(out chan<- types.AssistantEvent) {
	for _, id := range a.order {
		a.flushID(out, id)
	}
}

func (a *goaiVLLMToolCallAccumulator) stateFor(chunk provider.StreamChunk) *openAICompatibleToolCallState {
	id := strings.TrimSpace(chunk.ToolCallID)
	name := strings.TrimSpace(chunk.ToolName)
	if id == "" {
		id = name
	}
	if id == "" {
		id = fmt.Sprintf("call_%d", len(a.order)+1)
	}
	state := a.calls[id]
	if state == nil && chunk.ToolCallID != "" && name != "" && name != id {
		if pending := a.calls[name]; pending != nil {
			delete(a.calls, name)
			a.calls[id] = pending
			for i, orderedID := range a.order {
				if orderedID == name {
					a.order[i] = id
					break
				}
			}
			state = pending
		}
	}
	if state == nil {
		state = &openAICompatibleToolCallState{id: id}
		a.calls[id] = state
		a.order = append(a.order, id)
	}
	return state
}

func goaiVLLMUsage(usage provider.Usage) types.TokenUsage {
	return types.TokenUsage{
		InputTokens:    uint32(usage.InputTokens),
		OutputTokens:   uint32(usage.OutputTokens),
		CacheReadInput: uint32(usage.CacheReadTokens),
		CacheCreation:  uint32(usage.CacheWriteTokens),
		TotalTokens:    uint32(usage.TotalTokens),
	}
}
