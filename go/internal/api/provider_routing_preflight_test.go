// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// --- PreflightMessageRequest ---

func TestPreflightMessageRequestUnknownModelSkips(t *testing.T) {
	request := &MessageRequest{
		Model:     "unknown-model",
		MaxTokens: 1000000,
		Messages:  []InputMessage{UserText("hello")},
	}
	err := PreflightMessageRequest(request)
	if err != nil {
		t.Fatalf("expected no error for unknown model, got %v", err)
	}
}

// TestPreflightMessageRequestWithinLimit verifies the behavior covered by preflight message
// request within limit.
func TestPreflightMessageRequestWithinLimit(t *testing.T) {
	request := &MessageRequest{
		Model:     "claude-sonnet-4-6",
		MaxTokens: 100,
		Messages:  []InputMessage{UserText("hello")},
	}
	err := PreflightMessageRequest(request)
	if err != nil {
		t.Fatalf("expected no error within limit, got %v", err)
	}
}

// TestPreflightMessageRequestExceedsLimit verifies the behavior covered by preflight message
// request exceeds limit.
func TestPreflightMessageRequestExceedsLimit(t *testing.T) {
	hugeContent := make([]byte, 800_000)
	for i := range hugeContent {
		hugeContent[i] = 'a'
	}
	request := &MessageRequest{
		Model:     "claude-sonnet-4-6",
		MaxTokens: 100_000,
		Messages:  []InputMessage{UserText(string(hugeContent))},
	}
	err := PreflightMessageRequest(request)
	if err == nil {
		t.Fatal("expected context window exceeded error")
	}
	var apiErr *ApiError
	if !asApiError(err, &apiErr) || apiErr.Kind != KindContextWindowExceeded {
		t.Fatalf("expected KindContextWindowExceeded, got %T: %v", err, err)
	}
}

// TestPreflightMessageRequestExceedsConfiguredEffectiveContextWindow verifies the behavior
// covered by preflight message request exceeds configured effective context window.
func TestPreflightMessageRequestExceedsConfiguredEffectiveContextWindow(t *testing.T) {
	request := &MessageRequest{
		Model:                  "claude-sonnet-4-6",
		MaxTokens:              100,
		EffectiveContextWindow: 10,
		Messages:               []InputMessage{UserText("hello world")},
	}
	err := PreflightMessageRequest(request)
	if err == nil {
		t.Fatal("expected configured effective context window error")
	}
	var apiErr *ApiError
	if !asApiError(err, &apiErr) || apiErr.Kind != KindContextWindowExceeded {
		t.Fatalf("expected KindContextWindowExceeded, got %T: %v", err, err)
	}
	if apiErr.ContextWindowTokens != 10 {
		t.Fatalf("expected context window 10, got %d", apiErr.ContextWindowTokens)
	}
}

// TestPreflightMessageRequestUsesConfiguredEffectiveContextWindowForUnknownModel verifies the
// behavior covered by preflight message request uses configured effective context window for
// unknown model.
func TestPreflightMessageRequestUsesConfiguredEffectiveContextWindowForUnknownModel(t *testing.T) {
	request := &MessageRequest{
		Model:                  "local/custom-model",
		MaxTokens:              100,
		EffectiveContextWindow: 10,
		Messages:               []InputMessage{UserText("hello world")},
	}
	err := PreflightMessageRequest(request)
	if err == nil {
		t.Fatal("expected configured effective context window error for unknown model")
	}
	var apiErr *ApiError
	if !asApiError(err, &apiErr) || apiErr.Kind != KindContextWindowExceeded {
		t.Fatalf("expected KindContextWindowExceeded, got %T: %v", err, err)
	}
	if apiErr.ContextWindowTokens != 10 {
		t.Fatalf("expected context window 10, got %d", apiErr.ContextWindowTokens)
	}
}

// TestEffectiveContextWindowTokens verifies the behavior covered by effective context window tokens.
func TestEffectiveContextWindowTokens(t *testing.T) {
	if got := EffectiveContextWindowTokens("claude-sonnet-4-6", 1234); got != 1234 {
		t.Fatalf("expected configured window 1234, got %d", got)
	}
	if got := EffectiveContextWindowTokens("claude-sonnet-4-6", 0); got != 200000 {
		t.Fatalf("expected known model default window 200000, got %d", got)
	}
	if got := EffectiveContextWindowTokens("unknown-model", 0); got != 0 {
		t.Fatalf("expected unknown model with no override to return 0, got %d", got)
	}
}

// --- estimateSerializedTokens ---

func TestEstimateSerializedTokensNil(t *testing.T) {
	if got := estimateSerializedTokens(nil); got != 0 {
		t.Fatalf("expected 0 for nil, got %d", got)
	}
}

// TestEstimateSerializedTokensString verifies the behavior covered by estimate serialized
// tokens string.
func TestEstimateSerializedTokensString(t *testing.T) {
	// "hello" serializes as "\"hello\"" = 7 bytes → 7/4+1 = 2
	got := estimateSerializedTokens("hello")
	if got != 2 {
		t.Fatalf("expected 2, got %d", got)
	}
}

// TestEstimateSerializedTokensSlice verifies the behavior covered by estimate serialized tokens slice.
func TestEstimateSerializedTokensSlice(t *testing.T) {
	msg := []InputMessage{UserText("hi")}
	got := estimateSerializedTokens(msg)
	if got == 0 {
		t.Fatal("expected nonzero token estimate for message slice")
	}
}

// --- estimateMessageRequestInputTokens ---

func TestEstimateMessageRequestInputTokens(t *testing.T) {
	sys := "you are a helpful assistant"
	request := &MessageRequest{
		Model:     "claude-sonnet-4-6",
		MaxTokens: 100,
		Messages:  []InputMessage{UserText("hello world")},
		System:    &sys,
	}
	got := estimateMessageRequestInputTokens(request)
	if got == 0 {
		t.Fatal("expected nonzero token estimate")
	}
}

// TestEstimateMessageRequestInputTokensEmpty verifies the behavior covered by estimate message
// request input tokens empty.
func TestEstimateMessageRequestInputTokensEmpty(t *testing.T) {
	request := &MessageRequest{
		Model:     "claude-sonnet-4-6",
		MaxTokens: 100,
		Messages:  []InputMessage{},
	}
	got := estimateMessageRequestInputTokens(request)
	if got != 0 {
		t.Fatalf("expected no message tokens for empty request, got %d", got)
	}
}

func TestPreflightMessageRequestDoesNotCountAnthropicImageBase64AsText(t *testing.T) {
	largeBase64 := strings.Repeat("a", 800_000)
	source, err := json.Marshal(map[string]string{
		"type":       "base64",
		"media_type": "image/png",
		"data":       largeBase64,
	})
	if err != nil {
		t.Fatalf("marshal source: %v", err)
	}
	prompt := "What is in this image?"
	request := &MessageRequest{
		Model:     "claude-sonnet-4-6",
		MaxTokens: 64_000,
		Messages: []InputMessage{{
			Role: "user",
			Content: []InputContentBlock{
				{Type: "text", Text: &prompt},
				{Type: "image", Source: rawMessagePtr(source)},
			},
		}},
	}
	if got := estimateMessageRequestInputTokens(request); got > 10_000 {
		t.Fatalf("image base64 was counted like text; got estimate %d", got)
	}
	if err := PreflightMessageRequest(request); err != nil {
		t.Fatalf("expected large image attachment to pass preflight estimate, got %v", err)
	}
}

func TestPreflightMessageRequestDoesNotCountOpenAIDataURLAsText(t *testing.T) {
	largeDataURL := "data:image/png;base64," + strings.Repeat("a", 800_000)
	source, err := json.Marshal(map[string]string{
		"type": "image_url",
		"url":  largeDataURL,
	})
	if err != nil {
		t.Fatalf("marshal source: %v", err)
	}
	request := &MessageRequest{
		Model:                  "gpt-5.5",
		EffectiveContextWindow: 262_000,
		MaxTokens:              64_000,
		Messages: []InputMessage{{
			Role:    "user",
			Content: []InputContentBlock{{Type: "image", Source: rawMessagePtr(source)}},
		}},
	}
	if err := PreflightMessageRequest(request); err != nil {
		t.Fatalf("expected OpenAI-style data URL image to pass preflight estimate, got %v", err)
	}
}

func rawMessagePtr(raw []byte) *json.RawMessage {
	msg := json.RawMessage(raw)
	return &msg
}

// --- AnthropicMissingCredentialsHint ---

func TestAnthropicMissingCredentialsHintNoForeignCreds(t *testing.T) {
	os.Unsetenv("OPENAI_API_KEY")
	os.Unsetenv("XAI_API_KEY")
	os.Unsetenv("DASHSCOPE_API_KEY")

	hint := AnthropicMissingCredentialsHint()
	if hint != "" {
		t.Fatalf("expected empty hint, got %q", hint)
	}
}

// TestAnthropicMissingCredentialsHintOpenAIKey verifies the behavior covered by anthropic
// missing credentials hint open ai key.
func TestAnthropicMissingCredentialsHintOpenAIKey(t *testing.T) {
	os.Setenv("OPENAI_API_KEY", "sk-test123")
	defer os.Unsetenv("OPENAI_API_KEY")

	hint := AnthropicMissingCredentialsHint()
	if hint == "" {
		t.Fatal("expected hint for OPENAI_API_KEY")
	}
	if !strings.Contains(hint, "OPENAI_API_KEY") {
		t.Fatalf("hint should mention OPENAI_API_KEY, got %q", hint)
	}
	if !strings.Contains(hint, "openai/") {
		t.Fatalf("hint should suggest openai/ prefix, got %q", hint)
	}
}

// TestAnthropicMissingCredentialsHintXAIKey verifies the behavior covered by anthropic missing
// credentials hint xai key.
func TestAnthropicMissingCredentialsHintXAIKey(t *testing.T) {
	os.Unsetenv("OPENAI_API_KEY")
	os.Setenv("XAI_API_KEY", "x-ai-key")
	defer os.Unsetenv("XAI_API_KEY")

	hint := AnthropicMissingCredentialsHint()
	if hint == "" {
		t.Fatal("expected hint for XAI_API_KEY")
	}
	if !strings.Contains(hint, "XAI_API_KEY") {
		t.Fatalf("hint should mention XAI_API_KEY, got %q", hint)
	}
}

// TestAnthropicMissingCredentialsHintDashScopeKey verifies the behavior covered by anthropic
// missing credentials hint dash scope key.
func TestAnthropicMissingCredentialsHintDashScopeKey(t *testing.T) {
	os.Unsetenv("OPENAI_API_KEY")
	os.Unsetenv("XAI_API_KEY")
	os.Setenv("DASHSCOPE_API_KEY", "dash-key")
	defer os.Unsetenv("DASHSCOPE_API_KEY")

	hint := AnthropicMissingCredentialsHint()
	if hint == "" {
		t.Fatal("expected hint for DASHSCOPE_API_KEY")
	}
	if !strings.Contains(hint, "DASHSCOPE_API_KEY") {
		t.Fatalf("hint should mention DASHSCOPE_API_KEY, got %q", hint)
	}
	if !strings.Contains(hint, "qwen/") {
		t.Fatalf("hint should suggest qwen/ prefix, got %q", hint)
	}
}

// TestAnthropicMissingCredentialsHintPriority verifies the behavior covered by anthropic
// missing credentials hint priority.
func TestAnthropicMissingCredentialsHintPriority(t *testing.T) {
	os.Setenv("OPENAI_API_KEY", "sk-test")
	os.Setenv("XAI_API_KEY", "x-ai-key")
	defer func() {
		os.Unsetenv("OPENAI_API_KEY")
		os.Unsetenv("XAI_API_KEY")
	}()

	hint := AnthropicMissingCredentialsHint()
	if !strings.Contains(hint, "OPENAI_API_KEY") {
		t.Fatalf("expected OPENAI_API_KEY hint (priority), got %q", hint)
	}
	if strings.Contains(hint, "XAI_API_KEY") {
		t.Fatalf("should not mention XAI_API_KEY when OPENAI_API_KEY is present, got %q", hint)
	}
}

// --- AnthropicMissingCredentials ---

func TestAnthropicMissingCredentialsNoHint(t *testing.T) {
	os.Unsetenv("OPENAI_API_KEY")
	os.Unsetenv("XAI_API_KEY")
	os.Unsetenv("DASHSCOPE_API_KEY")

	err := AnthropicMissingCredentials()
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *ApiError
	if !asApiError(err, &apiErr) || apiErr.Kind != KindMissingCredentials {
		t.Fatalf("expected KindMissingCredentials, got %T: %v", err, err)
	}
	if apiErr.MissingCredsHint != "" {
		t.Fatalf("expected no hint, got %q", apiErr.MissingCredsHint)
	}
}

// TestAnthropicMissingCredentialsWithHint verifies the behavior covered by anthropic missing
// credentials with hint.
func TestAnthropicMissingCredentialsWithHint(t *testing.T) {
	os.Setenv("OPENAI_API_KEY", "sk-test")
	defer os.Unsetenv("OPENAI_API_KEY")

	err := AnthropicMissingCredentials()
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *ApiError
	if !asApiError(err, &apiErr) || apiErr.Kind != KindMissingCredentials {
		t.Fatalf("expected KindMissingCredentials, got %T: %v", err, err)
	}
	if apiErr.MissingCredsHint == "" {
		t.Fatal("expected hint when OPENAI_API_KEY is set")
	}
	if !strings.Contains(apiErr.MissingCredsHint, "OPENAI_API_KEY") {
		t.Fatalf("hint should mention OPENAI_API_KEY, got %q", apiErr.MissingCredsHint)
	}
}

// asApiError implements the as api error operation.
func asApiError(err error, target **ApiError) bool {
	if apiErr, ok := err.(*ApiError); ok {
		*target = apiErr
		return true
	}
	return false
}
