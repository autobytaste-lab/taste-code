// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

func TestProviderAdapterSelection(t *testing.T) {
	t.Run("anthropic", func(t *testing.T) {
		client := &Client{provider: config.ProviderAnthropic}
		if got := client.providerAdapter().Name(); got != "anthropic" {
			t.Fatalf("adapter = %q, want anthropic", got)
		}
	})

	t.Run("lm studio", func(t *testing.T) {
		client := &Client{provider: config.ProviderOpenAI, openAIAPI: "lmstudio"}
		if got := client.providerAdapter().Name(); got != "lm-studio" {
			t.Fatalf("adapter = %q, want lm-studio", got)
		}
	})

	t.Run("goai vllm", func(t *testing.T) {
		client := &Client{provider: config.ProviderOpenAI, openAIAPI: "chat_completions", goaiVLLMAPI: true}
		if got := client.providerAdapter().Name(); got != "vllm-goai" {
			t.Fatalf("adapter = %q, want vllm-goai", got)
		}
		if _, ok := client.providerAdapter().(directStreamProviderAdapter); !ok {
			t.Fatal("goai vllm adapter should support direct streaming")
		}
	})

	t.Run("vllm openai compatible", func(t *testing.T) {
		client := &Client{provider: config.ProviderOpenAI, openAIAPI: "chat_completions", localOpenAICompatible: true, apiKeyEnvironment: "VLLM_API_KEY"}
		if got := client.providerAdapter().Name(); got != "vllm" {
			t.Fatalf("adapter = %q, want vllm", got)
		}
	})

	t.Run("openai compatible", func(t *testing.T) {
		client := &Client{provider: config.ProviderOpenAI, openAIAPI: "chat_completions"}
		if got := client.providerAdapter().Name(); got != "openai-compatible" {
			t.Fatalf("adapter = %q, want openai-compatible", got)
		}
	})
}

func TestProviderSpecificConfigFiles(t *testing.T) {
	if got := (&OpenAiCompatConfig{}).openai().ProviderName; got != "OpenAI" {
		t.Fatalf("openai provider name = %q, want OpenAI", got)
	}
	if got := (&OpenAiCompatConfig{}).xai().APIKeyEnvironment; got != "XAI_API_KEY" {
		t.Fatalf("xai api key env = %q, want XAI_API_KEY", got)
	}
	if got := (&OpenAiCompatConfig{}).dashscope().BaseURLEnv; got != "DASHSCOPE_BASE_URL" {
		t.Fatalf("dashscope base URL env = %q, want DASHSCOPE_BASE_URL", got)
	}
	if got := (&OpenAiCompatConfig{}).deepseek().ProviderName; got != "DeepSeek" {
		t.Fatalf("deepseek provider name = %q, want DeepSeek", got)
	}
	if got := (&OpenAiCompatConfig{}).zai().ProviderName; got != "Z.ai" {
		t.Fatalf("zai provider name = %q, want Z.ai", got)
	}
	if got := OpenAiCompatConfigVLLM().APIKeyEnvironment; got != "VLLM_API_KEY" {
		t.Fatalf("vllm api key env = %q, want VLLM_API_KEY", got)
	}
	if got := (&OpenAiCompatConfig{}).viettelai().APIKeyEnvironment; got != "VIETTELAI_API_KEY" {
		t.Fatalf("viettelai api key env = %q, want VIETTELAI_API_KEY", got)
	}
}

func TestViettelAIProviderAliasUsesOpenAICompatibleDefaults(t *testing.T) {
	providerID := "viettelai"
	baseURL := "https://viettel.example.test/v1"
	cfg := &config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{
		DefaultProvider: &providerID,
		Providers: map[string]config.ProviderEndpointConfig{
			providerID: {Type: "viettelai", BaseURL: baseURL},
		},
	}}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.Provider() != config.ProviderOpenAI {
		t.Fatalf("Provider = %v, want openai-compatible", client.Provider())
	}
	if client.BaseURL() != baseURL {
		t.Fatalf("BaseURL = %q, want %q", client.BaseURL(), baseURL)
	}
	if client.OpenAIAPI() != "chat_completions" {
		t.Fatalf("OpenAIAPI = %q, want chat_completions", client.OpenAIAPI())
	}
	if client.apiKeyEnvironment != "VIETTELAI_API_KEY" {
		t.Fatalf("apiKeyEnvironment = %q, want VIETTELAI_API_KEY", client.apiKeyEnvironment)
	}
}
