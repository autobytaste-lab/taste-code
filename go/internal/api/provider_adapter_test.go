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
