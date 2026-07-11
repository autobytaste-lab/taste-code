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
	return ""
}

func (c *Client) goaiVLLMGenerateParams(messages []types.ConversationMessage, opts SendOptions) (provider.GenerateParams, error) {
	model := c.model
	if strings.TrimSpace(opts.Model) != "" {
		model = strings.TrimSpace(opts.Model)
	}
	params := provider.GenerateParams{
		Messages:        goaiVLLMMessages(messages),
		System:          strings.TrimSpace(opts.SystemPrompt),
		MaxOutputTokens: effectiveMaxTokens(opts.MaxTokens),
		Temperature:     opts.Temperature,
		TopP:            opts.TopP,
		StopSequences:   append([]string(nil), opts.StopSequences...),
		Tools:           goaiVLLMTools(opts.Tools),
		ProviderOptions: map[string]any{"enable_thinking": true},
	}
	if historySystem := historySystemPromptFromMessages(messages); historySystem != "" {
		params.System = mergeOpenAICompatibleSystemPrompts(params.System, historySystem)
	}
	if opts.ToolChoice != nil {
		params.ToolChoice = goaiVLLMToolChoice(*opts.ToolChoice)
	}
	if strings.TrimSpace(opts.ReasoningEffort) != "" {
		params.ProviderOptions["reasoning_effort"] = strings.TrimSpace(opts.ReasoningEffort)
	}
	if isNemotronModel(model) {
		params.ProviderOptions["chat_template_kwargs"] = map[string]any{"enable_thinking": true, "force_nonempty_content": true}
	}
	if strings.TrimSpace(opts.ResponseFormat) != "" {
		params.ProviderOptions["response_format"] = map[string]any{"type": strings.TrimSpace(opts.ResponseFormat)}
	}
	return params, nil
}

func goaiVLLMMessages(messages []types.ConversationMessage) []provider.Message {
	out := make([]provider.Message, 0, len(messages))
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
		out = append(out, provider.Message{Role: goaiVLLMRole(msg.Role), Content: parts})
	}
	return out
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
		case provider.ChunkReasoning:
			if delta := reasoningForwarder.delta(chunk.Text); delta != "" {
				out <- types.NewReasoningDeltaEvent(delta)
			}
		case provider.ChunkToolCall, provider.ChunkToolCallDelta, provider.ChunkToolCallStreamStart:
			out <- types.NewToolUseEvent(chunk.ToolCallID, chunk.ToolName, chunk.ToolInput)
		case provider.ChunkFinish, provider.ChunkStepFinish:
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
}

type streamDeltaForwarder struct {
	accumulated string
	mode        streamDeltaMode
}

type streamDeltaMode int

const (
	streamDeltaModeUnknown streamDeltaMode = iota
	streamDeltaModeDelta
	streamDeltaModeCumulative
)

func (f *streamDeltaForwarder) delta(text string) string {
	if text == "" {
		return ""
	}
	// Some provider adapters surface cumulative snapshots instead of true
	// token deltas (for example "Hello", then "Hello world"). Flutter appends
	// every TextDelta it receives, so forwarding cumulative chunks verbatim
	// duplicates assistant text. Convert cumulative snapshots back into deltas,
	// but only after the stream shape proves itself cumulative; true deltas can
	// coincidentally start with earlier output.
	if f.accumulated == "" {
		f.accumulated = text
		return text
	}
	if text == f.accumulated && f.mode == streamDeltaModeCumulative {
		return ""
	}
	if strings.HasPrefix(text, f.accumulated) && len(text) > len(f.accumulated) {
		if f.mode == streamDeltaModeUnknown {
			f.mode = streamDeltaModeCumulative
		}
		if f.mode == streamDeltaModeCumulative {
			delta := strings.TrimPrefix(text, f.accumulated)
			f.accumulated = text
			return delta
		}
	}
	f.mode = streamDeltaModeDelta
	f.accumulated += text
	return text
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
