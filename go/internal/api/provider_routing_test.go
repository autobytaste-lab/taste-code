// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"os"
	"testing"
)

// TestProviderKindString verifies the behavior covered by provider kind string.
func TestProviderKindString(t *testing.T) {
	tests := []struct {
		kind ProviderKind
		want string
	}{
		{ProviderUnknown, "unknown"},
		{ProviderAnthropic, "anthropic"},
		{ProviderXAI, "xai"},
		{ProviderOpenAI, "openai"},
		{ProviderDeepSeek, "deepseek"},
		{ProviderZAI, "zai"},
		{ProviderKind(99), "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := tt.kind.String(); got != tt.want {
				t.Errorf("ProviderKind(%d).String() = %q, want %q", tt.kind, got, tt.want)
			}
		})
	}
}

// TestResolveModelAliasRouting verifies the behavior covered by resolve model alias routing.
func TestResolveModelAliasRouting(t *testing.T) {
	tests := []struct {
		input  string
		output string
	}{
		{"opus", "claude-opus-4-6"},
		{"OPUS", "claude-opus-4-6"}, // case insensitive
		{"sonnet", "claude-sonnet-4-6"},
		{"haiku", "claude-haiku-4-5-20251213"},
		{"grok", "grok-3"},
		{"grok-3", "grok-3"},
		{"grok-mini", "grok-3-mini"},
		{"grok-3-mini", "grok-3-mini"},
		{"grok-2", "grok-2"},
		{"kimi", "kimi-k2.5"},
		{"deepseek", "deepseek-chat"},
		{"zai", "glm-4.5"},
		{"glm", "glm-4.5"},
		// No alias — returns trimmed input
		{"claude-opus-4-6", "claude-opus-4-6"},
		{"  gpt-4  ", "gpt-4"}, // trims whitespace
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := ResolveModelAlias(tt.input)
			if got != tt.output {
				t.Errorf("ResolveModelAlias(%q) = %q, want %q", tt.input, got, tt.output)
			}
		})
	}
}

// TestMetadataForModel verifies the behavior covered by metadata for model.
func TestMetadataForModel(t *testing.T) {
	tests := []struct {
		name     string
		model    string
		provider ProviderKind
	}{
		{"claude model", "claude-3-opus", ProviderAnthropic},
		{"claude sonnet", "claude-sonnet-4-6", ProviderAnthropic},
		{"grok model", "grok-3", ProviderXAI},
		{"grok-mini", "grok-3-mini", ProviderXAI},
		{"openai prefix", "openai/gpt-4", ProviderOpenAI},
		{"gpt model", "gpt-4-turbo", ProviderOpenAI},
		{"qwen prefix", "qwen/qwq-32b", ProviderOpenAI},
		{"kimi prefix", "kimi/k2.5", ProviderOpenAI},
		{"deepseek v4 pro", "deepseek-chat", ProviderDeepSeek},
		{"deepseek prefix", "deepseek/reasoner", ProviderDeepSeek},
		{"zai alias", "zai", ProviderZAI},
		{"zai prefix", "zai/glm-4.5", ProviderZAI},
		{"glm model", "glm-4.5", ProviderZAI},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta := MetadataForModel(tt.model)
			if meta == nil {
				t.Fatalf("expected non-nil metadata for %q", tt.model)
			}
			if meta.Provider != tt.provider {
				t.Errorf("provider = %v, want %v", meta.Provider, tt.provider)
			}
		})
	}

	t.Run("unknown model returns nil", func(t *testing.T) {
		meta := MetadataForModel("unknown-model-xyz")
		if meta != nil {
			t.Error("expected nil for unknown model")
		}
	})
}

// TestGetModelTokenLimitForLMStudioLocalModels verifies the behavior covered by get model
// token limit for lm studio local models.
func TestGetModelTokenLimitForLMStudioLocalModels(t *testing.T) {
	tests := []struct {
		name  string
		model string
	}{
		{name: "configured qwopus preview", model: "qwopus3.6-27b-v1-preview"},
		{name: "LM Studio qwopus local variant", model: "qwopus3.6-35b-a3b-v1"},
		{name: "provider-prefixed LM Studio qwopus variant", model: "openai/qwopus3.6-35b-a3b-v1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			limit := GetModelTokenLimit(tt.model)
			if limit == nil {
				t.Fatalf("GetModelTokenLimit(%q) returned nil", tt.model)
			}
			if limit.ContextWindowTokens != 256000 {
				t.Fatalf("ContextWindowTokens = %d, want 256000", limit.ContextWindowTokens)
			}
			if limit.MaxOutputTokens != 16000 {
				t.Fatalf("MaxOutputTokens = %d, want 16000", limit.MaxOutputTokens)
			}
		})
	}
}

// TestDetectProviderKind verifies the behavior covered by detect provider kind.
func TestDetectProviderKind(t *testing.T) {
	os.Unsetenv("OPENAI_BASE_URL")
	os.Unsetenv("ANTHROPIC_API_KEY")
	os.Unsetenv("ANTHROPIC_AUTH_TOKEN")
	os.Unsetenv("OPENAI_API_KEY")
	os.Unsetenv("XAI_API_KEY")
	os.Unsetenv("VMLX_BASE_URL")
	os.Unsetenv("MLX_STUDIO_BASE_URL")

	t.Run("claude model defaults to anthropic", func(t *testing.T) {
		if got := DetectProviderKind("claude-3-opus"); got != ProviderAnthropic {
			t.Errorf("expected ProviderAnthropic, got %v", got)
		}
	})

	t.Run("grok model defaults to xai", func(t *testing.T) {
		if got := DetectProviderKind("grok-3"); got != ProviderXAI {
			t.Errorf("expected ProviderXAI, got %v", got)
		}
	})

	t.Run("openai prefix defaults to openai", func(t *testing.T) {
		if got := DetectProviderKind("openai/gpt-4"); got != ProviderOpenAI {
			t.Errorf("expected ProviderOpenAI, got %v", got)
		}
	})

	t.Run("deepseek model defaults to deepseek", func(t *testing.T) {
		if got := DetectProviderKind("deepseek-chat"); got != ProviderDeepSeek {
			t.Errorf("expected ProviderDeepSeek, got %v", got)
		}
	})

	t.Run("OPENAI_BASE_URL hints openai for unknown models", func(t *testing.T) {
		os.Setenv("OPENAI_BASE_URL", "http://localhost:8080")
		defer os.Unsetenv("OPENAI_BASE_URL")
		if got := DetectProviderKind("unknown-model"); got != ProviderOpenAI {
			t.Errorf("expected ProviderOpenAI for unknown model with OPENAI_BASE_URL, got %v", got)
		}
	})

	t.Run("VMLX_BASE_URL hints openai for unknown models", func(t *testing.T) {
		os.Setenv("VMLX_BASE_URL", "http://localhost:8000/v1")
		defer os.Unsetenv("VMLX_BASE_URL")
		if got := DetectProviderKind("unknown-model"); got != ProviderOpenAI {
			t.Errorf("expected ProviderOpenAI for unknown model with VMLX_BASE_URL, got %v", got)
		}
	})

	t.Run("anthropic auth fallback", func(t *testing.T) {
		os.Setenv("ANTHROPIC_API_KEY", "sk-test")
		defer os.Unsetenv("ANTHROPIC_API_KEY")
		if got := DetectProviderKind("unknown-model"); got != ProviderAnthropic {
			t.Errorf("expected ProviderAnthropic with ANTHROPIC_API_KEY, got %v", got)
		}
	})

	t.Run("openai auth fallback", func(t *testing.T) {
		os.Unsetenv("ANTHROPIC_API_KEY")
		os.Setenv("OPENAI_API_KEY", "sk-test")
		defer os.Unsetenv("OPENAI_API_KEY")
		if got := DetectProviderKind("unknown-model"); got != ProviderOpenAI {
			t.Errorf("expected ProviderOpenAI with OPENAI_API_KEY, got %v", got)
		}
	})

	t.Run("xai auth fallback", func(t *testing.T) {
		os.Unsetenv("OPENAI_API_KEY")
		os.Setenv("XAI_API_KEY", "sk-test")
		defer os.Unsetenv("XAI_API_KEY")
		if got := DetectProviderKind("unknown-model"); got != ProviderXAI {
			t.Errorf("expected ProviderXAI with XAI_API_KEY, got %v", got)
		}
	})
}

// TestMaxTokensForModel verifies the behavior covered by max tokens for model.
func TestMaxTokensForModel(t *testing.T) {
	tests := []struct {
		model  string
		expect uint32
	}{
		{"claude-opus-4-6", 32000},
		{"opus", 32000}, // alias resolves to opus
		{"claude-sonnet-4-6", 64000},
		{"claude-haiku-4-5-20251213", 64000},
		{"grok-3", 64000},
		{"qwopus3.6-27B-v1-preview", 16000},
		{"deepseek-chat", 64000},
		{"glm-4.5", 64000},
		{"unknown-model", 64000}, // default
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			got := MaxTokensForModel(tt.model)
			if got != tt.expect {
				t.Errorf("MaxTokensForModel(%q) = %d, want %d", tt.model, got, tt.expect)
			}
		})
	}
}

// TestMaxTokensForModelWithOverride verifies the behavior covered by max tokens for model with
// override.
func TestMaxTokensForModelWithOverride(t *testing.T) {
	override := uint32(10000)
	if got := MaxTokensForModelWithOverride("claude-sonnet", &override); got != 10000 {
		t.Errorf("expected override value 10000, got %d", got)
	}

	var nilOverride *uint32
	got := MaxTokensForModelWithOverride("claude-opus-4-6", nilOverride)
	if got != 32000 {
		t.Errorf("expected default 32000 for opus, got %d", got)
	}
}

// TestGetModelTokenLimit verifies the behavior covered by get model token limit.
func TestGetModelTokenLimit(t *testing.T) {
	tests := []struct {
		model         string
		expectOutput  uint32
		expectContext uint32
		hasLimit      bool
	}{
		{"claude-opus-4-6", 32000, 200000, true},
		{"claude-sonnet-4-6", 64000, 200000, true},
		{"grok-3", 64000, 131072, true},
		{"kimi-k2.5", 16384, 256000, true},
		{"qwopus3.6-27B-v1-preview", 16000, 256000, true},
		{"openai/qwopus3.6-27b-v1-preview", 16000, 256000, true},
		{"vmlx/qwopus3.6-27b-v1-preview", 16000, 256000, true},
		{"glm-4.5", 64000, 128000, true},
		{"nvidia/qwen3.6-35b-a3b-nvfp4", 16384, 131072, true},
		{"qwen3.6-35b-a3b-nvfp4", 16384, 131072, true},
		{"unknown-model", 0, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			limit := GetModelTokenLimit(tt.model)
			if tt.hasLimit && limit == nil {
				t.Fatalf("expected non-nil limit for %q", tt.model)
			}
			if !tt.hasLimit && limit != nil {
				t.Errorf("expected nil limit for %q, got %+v", tt.model, limit)
				return
			}
			if tt.hasLimit {
				if limit.MaxOutputTokens != tt.expectOutput {
					t.Errorf("MaxOutputTokens = %d, want %d", limit.MaxOutputTokens, tt.expectOutput)
				}
				if limit.ContextWindowTokens != tt.expectContext {
					t.Errorf("ContextWindowTokens = %d, want %d", limit.ContextWindowTokens, tt.expectContext)
				}
			}
		})
	}
}

// TestIsReasoningModel verifies the behavior covered by is reasoning model.
func TestIsReasoningModel(t *testing.T) {
	tests := []struct {
		model  string
		expect bool
	}{
		{"o1-preview", true},
		{"o3-mini", true},
		{"o4-standard", true},
		{"gpt-5", true},
		{"grok-3-mini", true},
		{"qwen-qwq-32b", true},
		{"qwq-32b", true},
		{"qwen-3-thinking", true},
		{"qwen-3.6-32b", true},
		{"Qwen/Qwen3.6-Next-80B-A3B-Instruct", true},
		{"qwopus3.6-27b-v1-preview", true},
		{"openai/qwopus3.6-35b-a3b-v1", true},
		// Not reasoning models
		{"claude-opus-4", false},
		{"gpt-4-turbo", false},
		{"grok-3", false},
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			got := IsReasoningModel(tt.model)
			if got != tt.expect {
				t.Errorf("IsReasoningModel(%q) = %v, want %v", tt.model, got, tt.expect)
			}
		})
	}

	// Test with provider prefix
	t.Run("with openai prefix", func(t *testing.T) {
		if !IsReasoningModel("openai/o3-mini") {
			t.Error("expected true for openai/o3-mini")
		}
	})
}

// TestModelCapabilitiesForKnownModels verifies the behavior covered by model capabilities for
// known models.
func TestModelCapabilitiesForKnownModels(t *testing.T) {
	claude := CapabilitiesForModel("claude-sonnet-4-6")
	for _, cap := range []ModelCapability{CapabilityTextInput, CapabilityTextOutput, CapabilityToolCall, CapabilityVision, CapabilityImageToText} {
		if !claude.Has(cap) {
			t.Fatalf("claude capabilities missing %s: %+v", cap, claude.Capabilities)
		}
	}
	if claude.Provider != ProviderAnthropic {
		t.Fatalf("claude provider = %s, want anthropic", claude.Provider)
	}

	reasoning := CapabilitiesForModel("openai/o3-mini")
	if !reasoning.Has(CapabilityReasoning) || !reasoning.Has(CapabilityToolCall) {
		t.Fatalf("reasoning model capabilities missing expected values: %+v", reasoning.Capabilities)
	}

	image := CapabilitiesForModel("gpt-image-1")
	if !image.Has(CapabilityTextToImage) || !image.Has(CapabilityImageOutput) {
		t.Fatalf("image model capabilities missing expected values: %+v", image.Capabilities)
	}
}

// TestRegisterModelCapabilities verifies the behavior covered by register model capabilities.
func TestRegisterModelCapabilities(t *testing.T) {
	restore := RegisterModelCapabilities("local-video-model", ProviderOpenAI, CapabilityTextToVideo, CapabilityToolCall)
	defer restore()

	caps := CapabilitiesForModel("local-video-model")
	if caps.Provider != ProviderOpenAI {
		t.Fatalf("provider = %s, want openai", caps.Provider)
	}
	if !caps.Has(CapabilityTextToVideo) || !caps.Has(CapabilityVideoOutput) || !caps.Has(CapabilityToolCall) {
		t.Fatalf("registered capabilities missing expected values: %+v", caps.Capabilities)
	}
}

// TestParseModelCapabilityAliases verifies the behavior covered by parse model capability aliases.
func TestParseModelCapabilityAliases(t *testing.T) {
	tests := map[string]ModelCapability{
		"tool all":      CapabilityToolCall,
		"tool_use":      CapabilityToolCall,
		"image to text": CapabilityImageToText,
		"text-to-audio": CapabilityTextToAudio,
		"transcription": CapabilityAudioToText,
	}
	for input, want := range tests {
		got, ok := ParseModelCapability(input)
		if !ok || got != want {
			t.Fatalf("ParseModelCapability(%q) = %q/%v, want %q/true", input, got, ok, want)
		}
	}
}

// TestProviderRouting_ModelRejectsIsErrorField verifies the behavior covered by provider
// routing model rejects is error field.
func TestProviderRouting_ModelRejectsIsErrorField(t *testing.T) {
	tests := []struct {
		model  string
		expect bool
	}{
		{"kimi-k2.5", true},
		{"kimi-k2.5", true},
		{"kimi-k1.5", true},
		{"KIMI-TEST", true}, // case insensitive
		{"claude-opus", false},
		{"gpt-4", false},
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			got := ModelRejectsIsErrorField(tt.model)
			if got != tt.expect {
				t.Errorf("ModelRejectsIsErrorField(%q) = %v, want %v", tt.model, got, tt.expect)
			}
		})
	}
}

// TestStripRoutingPrefix verifies the behavior covered by strip routing prefix.
func TestStripRoutingPrefix(t *testing.T) {
	tests := []struct {
		input  string
		output string
	}{
		{"openai/gpt-4", "gpt-4"},
		{"xai/grok-3", "grok-3"},
		{"qwen/qwq-32b", "qwq-32b"},
		{"kimi/k2.5", "k2.5"},
		{"claude-opus-4", "claude-opus-4"}, // no prefix to strip
		{"unknown/model", "unknown/model"}, // unknown prefix not stripped
		// HuggingFace org namespaces are part of the real vLLM model id and must
		// NOT be stripped, otherwise the server rejects the bare repo name.
		{"nvidia/Qwen3.6-35B-A3B-NVFP4", "nvidia/Qwen3.6-35B-A3B-NVFP4"},
		{"meta/llama-3.1", "meta/llama-3.1"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := StripRoutingPrefix(tt.input)
			if got != tt.output {
				t.Errorf("StripRoutingPrefix(%q) = %q, want %q", tt.input, got, tt.output)
			}
		})
	}
}

// TestHasAPIKey verifies the behavior covered by has api key.
func TestHasAPIKey(t *testing.T) {
	os.Unsetenv("TEST_API_KEY")
	if hasAPIKey("TEST_API_KEY") {
		t.Error("expected false with no env var")
	}

	os.Setenv("TEST_API_KEY", "sk-test")
	defer os.Unsetenv("TEST_API_KEY")
	if !hasAPIKey("TEST_API_KEY") {
		t.Error("expected true with API key set")
	}
}

// TestHasAnthropicAuth verifies the behavior covered by has anthropic auth.
func TestHasAnthropicAuth(t *testing.T) {
	os.Unsetenv("ANTHROPIC_API_KEY")
	os.Unsetenv("ANTHROPIC_AUTH_TOKEN")
	if hasAnthropicAuth() {
		t.Error("expected false with no auth")
	}

	os.Setenv("ANTHROPIC_API_KEY", "sk-test")
	defer os.Unsetenv("ANTHROPIC_API_KEY")
	if !hasAnthropicAuth() {
		t.Error("expected true with ANTHROPIC_API_KEY")
	}

	os.Unsetenv("ANTHROPIC_API_KEY")
	os.Setenv("ANTHROPIC_AUTH_TOKEN", "bearer-test")
	defer os.Unsetenv("ANTHROPIC_AUTH_TOKEN")
	if !hasAnthropicAuth() {
		t.Error("expected true with ANTHROPIC_AUTH_TOKEN")
	}
}

// TestDefaultBaseURLs verifies the behavior covered by default base ur ls.
func TestDefaultBaseURLs(t *testing.T) {
	if AnthropicDefaultBaseURL != "https://api.anthropic.com" {
		t.Errorf("unexpected AnthropicDefaultBaseURL: %s", AnthropicDefaultBaseURL)
	}
	if XAIDefaultBaseURL != "https://api.x.ai/v1" {
		t.Errorf("unexpected XAIDefaultBaseURL: %s", XAIDefaultBaseURL)
	}
	if OpenAIDefaultBaseURL != "https://api.openai.com/v1" {
		t.Errorf("unexpected OpenAIDefaultBaseURL: %s", OpenAIDefaultBaseURL)
	}
	if DashScopeDefaultBaseURL != "https://dashscope.aliyuncs.com/compatible-mode/v1" {
		t.Errorf("unexpected DashScopeDefaultBaseURL: %s", DashScopeDefaultBaseURL)
	}
}

// Test that ProviderKind is comparable with http.StatusText for documentation
func TestProviderKindValues(t *testing.T) {
	if ProviderAnthropic != 0 {
		t.Error("expected ProviderAnthropic to be 0")
	}
	if ProviderXAI != 1 {
		t.Error("expected ProviderXAI to be 1")
	}
	if ProviderOpenAI != 2 {
		t.Error("expected ProviderOpenAI to be 2")
	}
}
