// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/webui"
)

func TestNormalizeProviderChoiceIDDetectsDescriptiveVLLMLabel(t *testing.T) {
	if got := normalizeProviderChoiceID("vLLM Qwen3.6 35B A3B NVFP4"); got != "vllm" {
		t.Fatalf("normalizeProviderChoiceID descriptive vLLM label = %q, want vllm", got)
	}
}

func TestDefaultEndpointForProviderRouteVLLMUsesPromptToolDefaults(t *testing.T) {
	endpoint := defaultEndpointForProviderRoute("vLLM Qwen3.6 35B", webui.ChatModelRoute{})
	if endpoint.Type != "vllm" {
		t.Fatalf("endpoint type = %q, want vllm", endpoint.Type)
	}
	if endpoint.OpenAIAPI != "chat_completions" {
		t.Fatalf("endpoint OpenAIAPI = %q, want chat_completions", endpoint.OpenAIAPI)
	}
	if endpoint.ToolCallParser != "qwen3_xml" {
		t.Fatalf("endpoint ToolCallParser = %q, want qwen3_xml", endpoint.ToolCallParser)
	}
	if got, ok := endpoint.ChatTemplateKwargs["enable_thinking"].(bool); !ok || got {
		t.Fatalf("endpoint chatTemplateKwargs[enable_thinking] = %#v, want false", endpoint.ChatTemplateKwargs["enable_thinking"])
	}
}

func TestWebChatClientForRouteUsesConfiguredVLLMEndpointForDescriptiveLabel(t *testing.T) {
	providerID := "vllm"
	model := "nvidia/Qwen3.6-35B-A3B-NVFP4"
	baseURL := "http://192.168.100.103:8000/v1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &providerID,
			Providers: map[string]config.ProviderEndpointConfig{
				providerID: {
					Type:           "vllm",
					BaseURL:        baseURL,
					OpenAIAPI:      "chat_completions",
					Auth:           "none",
					Local:          true,
					ToolCallParser: "qwen3_xml",
					ChatTemplateKwargs: map[string]interface{}{
						"enable_thinking":   false,
						"preserve_thinking": true,
					},
				},
			},
		},
	}
	fallback, err := api.NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient fallback: %v", err)
	}
	manager := newWebChatManager(webChatManagerOptions{
		Config: cfg,
		Client: func() *api.Client {
			return fallback
		},
	})

	client, route := manager.clientForRoute(webui.ChatModelRoute{
		ProviderLabel: "vLLM Qwen3.6 35B A3B NVFP4",
		Model:         model,
	})
	if client == nil {
		t.Fatalf("clientForRoute returned nil client")
	}
	if route.ProviderID != "vllm" {
		t.Fatalf("normalized route providerID = %q, want vllm", route.ProviderID)
	}
	if client.BaseURL() != baseURL {
		t.Fatalf("client BaseURL = %q, want configured vLLM baseURL %q", client.BaseURL(), baseURL)
	}
	if client.OpenAIAPI() != "chat_completions" {
		t.Fatalf("client OpenAIAPI = %q, want chat_completions", client.OpenAIAPI())
	}
}
