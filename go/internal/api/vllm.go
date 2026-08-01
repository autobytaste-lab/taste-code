// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"os"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

func valueLooksVLLM(value string) bool {
	normalized := strings.NewReplacer("_", "-", " ", "-").Replace(strings.ToLower(strings.TrimSpace(value)))
	for strings.Contains(normalized, "--") {
		normalized = strings.ReplaceAll(normalized, "--", "-")
	}
	normalized = strings.Trim(normalized, "-")
	switch {
	case normalized == "vllm", normalized == "vllm-local":
		return true
	case strings.HasPrefix(normalized, "vllm-"), strings.HasSuffix(normalized, "-vllm"), strings.Contains(normalized, "-vllm-"):
		return true
	default:
		return false
	}
}

func valueLooksVLLMGoAI(value string) bool {
	normalized := strings.NewReplacer("_", "-", " ", "-").Replace(strings.ToLower(strings.TrimSpace(value)))
	for strings.Contains(normalized, "--") {
		normalized = strings.ReplaceAll(normalized, "--", "-")
	}
	switch strings.Trim(normalized, "-") {
	case "vllm-goai", "goai-vllm":
		return true
	default:
		return false
	}
}

func shouldPreferGoAIVLLMAPI(cfg *config.RuntimeConfig, named *config.ProviderEndpointConfig) bool {
	if named != nil && valueLooksVLLMGoAI(named.Type) {
		return true
	}
	if cfg != nil && cfg.FeatureConfig.DefaultProvider != nil && valueLooksVLLMGoAI(*cfg.FeatureConfig.DefaultProvider) {
		return true
	}
	return false
}

func vllmBaseURLEnvValue() string {
	return strings.TrimSpace(os.Getenv("VLLM_BASE_URL"))
}

func OpenAiCompatConfigVLLM() OpenAiCompatConfig {
	return OpenAiCompatConfig{
		ProviderName:            "vLLM",
		APIKeyEnvironment:       "VLLM_API_KEY",
		BaseURLEnv:              "VLLM_BASE_URL",
		DefaultBaseURL:          "http://127.0.0.1:8000/v1",
		MaxRequestBodyBytes:     OpenAIMaxRequestBodyBytes,
		EnableThinking:          true,
		IncludeUsageInStreaming: true,
	}
}
