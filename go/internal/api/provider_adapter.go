// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	acpxpkg "github.com/autobytaste-lab/tastecode-go/internal/acpx"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// providerAdapter is the narrow boundary between the high-level Client orchestration
// code and provider-specific transports/payloads/parsers.
//
// The first migration step intentionally wraps the existing provider code paths so
// behavior remains stable. Provider-specific code can then be moved from Client into
// concrete adapters incrementally (Anthropic, OpenAI, LM Studio, vLLM, etc.).
type providerAdapter interface {
	Name() string
	BuildRequest(messages []types.ConversationMessage, opts SendOptions, stream bool) ([]byte, error)
	PreflightRequest(messages []types.ConversationMessage, opts SendOptions, model string) *MessageRequest
	DoRequest(ctx context.Context, body []byte) (*http.Response, error)
	StreamResponse(ctx context.Context, events chan<- types.AssistantEvent, body io.ReadCloser)
	TextFromResponse(body []byte, opts SendOptions) (string, error)
	CanFallbackTools() bool
}

type directStreamProviderAdapter interface {
	StreamMessage(ctx context.Context, messages []types.ConversationMessage, opts SendOptions) (<-chan types.AssistantEvent, error)
}

func (c *Client) providerAdapter() providerAdapter {
	if c == nil {
		return nil
	}
	if c.goaiVLLMAPI {
		return goaiVLLMProviderAdapter{client: c}
	}
	if c.usesOpenClawACPXBackend() {
		return openClawACPXProviderAdapter{client: c}
	}
	if c.provider == config.ProviderDeepSeek {
		return deepSeekProviderAdapter{client: c}
	}
	if c.provider == config.ProviderAnthropic {
		return anthropicProviderAdapter{client: c}
	}
	if c.usesLMStudioAPI() {
		return lmStudioProviderAdapter{client: c}
	}
	if c.isVLLMOpenAICompatibleAdapter() {
		return vLLMOpenAICompatibleProviderAdapter{openAICompatibleProviderAdapter{client: c}}
	}
	return openAICompatibleProviderAdapter{client: c}
}

func (c *Client) isVLLMOpenAICompatibleAdapter() bool {
	if c == nil || c.provider != config.ProviderOpenAI || c.usesOpenAICodexBackend() {
		return false
	}
	if c.goaiVLLMAPI {
		return true
	}
	if strings.Contains(strings.ToLower(strings.TrimSpace(c.oauthProvider)), "vllm") {
		return true
	}
	if strings.Contains(strings.ToLower(strings.TrimSpace(c.openAIAPI)), "vllm") {
		return true
	}
	if c.localOpenAICompatible && isEmbeddedOpenAICompatibleToolParser(c.toolCallParser) {
		return true
	}
	return c.localOpenAICompatible && strings.Contains(strings.ToLower(strings.TrimSpace(c.apiKeyEnvironment)), "vllm")
}

func effectiveModel(c *Client, opts SendOptions) string {
	if c == nil {
		return opts.Model
	}
	if strings.TrimSpace(opts.Model) != "" {
		return opts.Model
	}
	return c.model
}

func defaultPreflightRequest(c *Client, messages []types.ConversationMessage, opts SendOptions, model string) *MessageRequest {
	preflightReq := &MessageRequest{
		Model:                  model,
		MaxTokens:              uint32(effectiveMaxTokens(opts.MaxTokens)),
		EffectiveContextWindow: opts.EffectiveContextWindow,
	}
	switch {
	case c.usesLMStudioAPI(), c.provider == config.ProviderAnthropic:
		if opts.SystemPrompt != "" {
			preflightReq.System = &opts.SystemPrompt
		}
		preflightReq.Messages = messagesToInputMessages(messages)
	default:
		preflightSystemPrompt := mergeOpenAICompatibleSystemPrompts(opts.SystemPrompt, historySystemPromptFromMessages(messages))
		if preflightSystemPrompt != "" {
			sysMsg := InputMessage{
				Role:    "system",
				Content: []InputContentBlock{{Type: "text", Text: &preflightSystemPrompt}},
			}
			inputMessages := make([]InputMessage, 0, len(messages)+1)
			inputMessages = append(inputMessages, sysMsg)
			for _, msg := range messages {
				if msg.Role == types.MessageRoleSystem {
					continue
				}
				inputMessages = append(inputMessages, conversationToInputMessage(msg))
			}
			preflightReq.Messages = inputMessages
		} else {
			preflightReq.Messages = messagesToInputMessages(messages)
		}
	}
	return preflightReq
}

type anthropicProviderAdapter struct{ client *Client }

func (a anthropicProviderAdapter) Name() string { return "anthropic" }
func (a anthropicProviderAdapter) BuildRequest(messages []types.ConversationMessage, opts SendOptions, stream bool) ([]byte, error) {
	return a.client.buildRequestWithStream(messages, opts, stream)
}
func (a anthropicProviderAdapter) PreflightRequest(messages []types.ConversationMessage, opts SendOptions, model string) *MessageRequest {
	return defaultPreflightRequest(a.client, messages, opts, model)
}
func (a anthropicProviderAdapter) DoRequest(ctx context.Context, body []byte) (*http.Response, error) {
	return a.client.doAnthropicRequest(ctx, body)
}
func (a anthropicProviderAdapter) StreamResponse(ctx context.Context, events chan<- types.AssistantEvent, body io.ReadCloser) {
	a.client.streamAnthropicResponse(ctx, events, body)
}
func (a anthropicProviderAdapter) TextFromResponse(body []byte, opts SendOptions) (string, error) {
	return textFromAnthropicMessageResponse(body)
}
func (a anthropicProviderAdapter) CanFallbackTools() bool { return false }

type openAICompatibleProviderAdapter struct{ client *Client }

func (a openAICompatibleProviderAdapter) Name() string { return "openai-compatible" }
func (a openAICompatibleProviderAdapter) BuildRequest(messages []types.ConversationMessage, opts SendOptions, stream bool) ([]byte, error) {
	return a.client.buildRequestWithStream(messages, opts, stream)
}
func (a openAICompatibleProviderAdapter) PreflightRequest(messages []types.ConversationMessage, opts SendOptions, model string) *MessageRequest {
	return defaultPreflightRequest(a.client, messages, opts, model)
}
func (a openAICompatibleProviderAdapter) DoRequest(ctx context.Context, body []byte) (*http.Response, error) {
	if a.client.usesOpenAICodexBackend() {
		return a.client.doOpenAICodexBackendRequestWithNoResponseRetry(ctx, body)
	}
	return a.client.doOpenAICompatibleRequest(ctx, body)
}
func (a openAICompatibleProviderAdapter) StreamResponse(ctx context.Context, events chan<- types.AssistantEvent, body io.ReadCloser) {
	a.client.streamOpenAICompatibleResponse(ctx, events, body)
}
func (a openAICompatibleProviderAdapter) TextFromResponse(body []byte, opts SendOptions) (string, error) {
	if a.client.usesOpenAIResponsesAPI() {
		return textFromOpenAIResponsesResponse(body)
	}
	events, err := parseChatCompletionResponse(string(body), opts.MaxTokens)
	if err != nil {
		return "", err
	}
	return textFromAssistantEvents(events), nil
}
func (a openAICompatibleProviderAdapter) CanFallbackTools() bool { return true }

// vLLMOpenAICompatibleProviderAdapter is separated from generic OpenAI-compatible
// so vLLM-specific payload defaults, parser behavior, streaming guards, and future
// goai/native routing can evolve without more provider-name checks in Client.
type vLLMOpenAICompatibleProviderAdapter struct {
	openAICompatibleProviderAdapter
}

func (a vLLMOpenAICompatibleProviderAdapter) Name() string { return "vllm" }

type lmStudioProviderAdapter struct{ client *Client }

func (a lmStudioProviderAdapter) Name() string { return "lm-studio" }
func (a lmStudioProviderAdapter) BuildRequest(messages []types.ConversationMessage, opts SendOptions, stream bool) ([]byte, error) {
	return a.client.buildRequestWithStream(messages, opts, stream)
}
func (a lmStudioProviderAdapter) PreflightRequest(messages []types.ConversationMessage, opts SendOptions, model string) *MessageRequest {
	return defaultPreflightRequest(a.client, messages, opts, model)
}
func (a lmStudioProviderAdapter) DoRequest(ctx context.Context, body []byte) (*http.Response, error) {
	return a.client.doLMStudioChatRequest(ctx, body)
}
func (a lmStudioProviderAdapter) StreamResponse(ctx context.Context, events chan<- types.AssistantEvent, body io.ReadCloser) {
	a.client.streamLMStudioChatResponse(ctx, events, body)
}
func (a lmStudioProviderAdapter) TextFromResponse(body []byte, opts SendOptions) (string, error) {
	return textFromLMStudioChatResponse(body)
}
func (a lmStudioProviderAdapter) CanFallbackTools() bool { return false }

type deepSeekProviderAdapter struct{ client *Client }

func (a deepSeekProviderAdapter) Name() string { return "deepseek" }
func (a deepSeekProviderAdapter) BuildRequest(messages []types.ConversationMessage, opts SendOptions, stream bool) ([]byte, error) {
	return a.client.deepSeekClient().buildChatCompletionRequest(messages, opts, stream)
}
func (a deepSeekProviderAdapter) PreflightRequest(messages []types.ConversationMessage, opts SendOptions, model string) *MessageRequest {
	if opts.SystemPrompt != "" {
		return &MessageRequest{Model: model, MaxTokens: uint32(effectiveMaxTokens(opts.MaxTokens)), Messages: messagesToInputMessages(messages), System: &opts.SystemPrompt, EffectiveContextWindow: opts.EffectiveContextWindow}
	}
	return &MessageRequest{Model: model, MaxTokens: uint32(effectiveMaxTokens(opts.MaxTokens)), Messages: messagesToInputMessages(messages), EffectiveContextWindow: opts.EffectiveContextWindow}
}
func (a deepSeekProviderAdapter) DoRequest(ctx context.Context, body []byte) (*http.Response, error) {
	return nil, fmt.Errorf("deepseek adapter streams through DeepSeekClient")
}
func (a deepSeekProviderAdapter) StreamResponse(ctx context.Context, events chan<- types.AssistantEvent, body io.ReadCloser) {
}
func (a deepSeekProviderAdapter) TextFromResponse(body []byte, opts SendOptions) (string, error) {
	events, err := parseChatCompletionResponse(string(body), opts.MaxTokens)
	if err != nil {
		return "", err
	}
	return textFromAssistantEvents(events), nil
}
func (a deepSeekProviderAdapter) CanFallbackTools() bool { return false }
func (a deepSeekProviderAdapter) StreamMessage(ctx context.Context, messages []types.ConversationMessage, opts SendOptions) (<-chan types.AssistantEvent, error) {
	_ = ctx
	return a.client.deepSeekClient().StreamMessage(messages, opts)
}

type goaiVLLMProviderAdapter struct{ client *Client }

func (a goaiVLLMProviderAdapter) Name() string { return "vllm-goai" }
func (a goaiVLLMProviderAdapter) BuildRequest(messages []types.ConversationMessage, opts SendOptions, stream bool) ([]byte, error) {
	return a.client.buildRequestWithStream(messages, opts, stream)
}
func (a goaiVLLMProviderAdapter) PreflightRequest(messages []types.ConversationMessage, opts SendOptions, model string) *MessageRequest {
	return defaultPreflightRequest(a.client, messages, opts, model)
}
func (a goaiVLLMProviderAdapter) DoRequest(ctx context.Context, body []byte) (*http.Response, error) {
	return nil, fmt.Errorf("goai vllm adapter streams through goai")
}
func (a goaiVLLMProviderAdapter) StreamResponse(ctx context.Context, events chan<- types.AssistantEvent, body io.ReadCloser) {
}
func (a goaiVLLMProviderAdapter) TextFromResponse(body []byte, opts SendOptions) (string, error) {
	events, err := parseChatCompletionResponse(string(body), opts.MaxTokens)
	if err != nil {
		return "", err
	}
	return textFromAssistantEvents(events), nil
}
func (a goaiVLLMProviderAdapter) CanFallbackTools() bool { return false }
func (a goaiVLLMProviderAdapter) StreamMessage(ctx context.Context, messages []types.ConversationMessage, opts SendOptions) (<-chan types.AssistantEvent, error) {
	return a.client.streamGoAIVLLMOrFallback(ctx, messages, opts)
}

type openClawACPXProviderAdapter struct{ client *Client }

func (a openClawACPXProviderAdapter) Name() string { return "openclaw-acpx" }
func (a openClawACPXProviderAdapter) BuildRequest(messages []types.ConversationMessage, opts SendOptions, stream bool) ([]byte, error) {
	return nil, fmt.Errorf("openclaw adapter streams through acpx")
}
func (a openClawACPXProviderAdapter) PreflightRequest(messages []types.ConversationMessage, opts SendOptions, model string) *MessageRequest {
	return defaultPreflightRequest(a.client, messages, opts, model)
}
func (a openClawACPXProviderAdapter) DoRequest(ctx context.Context, body []byte) (*http.Response, error) {
	return nil, fmt.Errorf("openclaw adapter streams through acpx")
}
func (a openClawACPXProviderAdapter) StreamResponse(ctx context.Context, events chan<- types.AssistantEvent, body io.ReadCloser) {
}
func (a openClawACPXProviderAdapter) TextFromResponse(body []byte, opts SendOptions) (string, error) {
	return strings.TrimSpace(string(body)), nil
}
func (a openClawACPXProviderAdapter) CanFallbackTools() bool { return false }
func (a openClawACPXProviderAdapter) StreamMessage(ctx context.Context, messages []types.ConversationMessage, opts SendOptions) (<-chan types.AssistantEvent, error) {
	events := make(chan types.AssistantEvent, 64)
	go func() {
		defer close(events)
		prompt := strings.TrimSpace(openClawPromptFromMessages(messages, opts))
		if prompt == "" {
			events <- types.AssistantEvent{Type: "error", TextDelta: "OpenClaw prompt is empty"}
			return
		}
		plan, err := acpxpkg.BuildReplPlan([]string{"openclaw"})
		if err != nil {
			events <- types.AssistantEvent{Type: "error", TextDelta: "OpenClaw ACPX setup failed: " + err.Error()}
			return
		}
		cwd, _ := os.Getwd()
		result, err := acpxpkg.RunCapture(ctx, acpxpkg.CaptureOptions{
			Args: plan.PromptArgs(prompt),
			Cwd:  cwd,
			Stream: func(chunk string) {
				if chunk != "" {
					events <- types.AssistantEvent{Type: "text_delta", TextDelta: chunk}
				}
			},
		})
		if err != nil {
			detail := strings.TrimSpace(result.Stderr)
			if detail == "" {
				detail = err.Error()
			}
			events <- types.AssistantEvent{Type: "error", TextDelta: "OpenClaw ACPX error: " + detail}
			return
		}
		if strings.TrimSpace(result.Stdout) != "" {
			events <- types.AssistantEvent{Type: "text_delta", TextDelta: result.Stdout}
		}
	}()
	return events, nil
}

func openClawPromptFromMessages(messages []types.ConversationMessage, opts SendOptions) string {
	var b strings.Builder
	if strings.TrimSpace(opts.SystemPrompt) != "" {
		b.WriteString("System:\n")
		b.WriteString(strings.TrimSpace(opts.SystemPrompt))
		b.WriteString("\n\n")
	}
	for _, msg := range messages {
		text := strings.TrimSpace(openClawMessageText(msg))
		if text == "" {
			continue
		}
		role := strings.TrimSpace(string(msg.Role))
		if role == "" {
			role = "user"
		}
		b.WriteString(strings.Title(role))
		b.WriteString(":\n")
		b.WriteString(text)
		b.WriteString("\n\n")
	}
	return strings.TrimSpace(b.String())
}

func openClawMessageText(msg types.ConversationMessage) string {
	var parts []string
	for _, block := range msg.Blocks {
		switch block.Type {
		case "text", "reasoning", "steer_prompt":
			if strings.TrimSpace(block.Text) != "" {
				parts = append(parts, block.Text)
			}
		case "tool_result":
			if strings.TrimSpace(block.Output) != "" {
				parts = append(parts, block.Output)
			}
		}
	}
	return strings.Join(parts, "\n")
}
