// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import "strings"

const (
	// DefaultViettelAIBaseURL is intentionally empty because ViettelAI deployments
	// may be tenant-specific. Configure via VIETTELAI_BASE_URL or provider.baseURL.
	DefaultViettelAIBaseURL      = ""
	ViettelAIMaxRequestBodyBytes = OpenAIMaxRequestBodyBytes
)

// viettelai returns configuration for ViettelAI OpenAI-compatible endpoints.
func (c *OpenAiCompatConfig) viettelai() OpenAiCompatConfig {
	return OpenAiCompatConfig{
		ProviderName:        "ViettelAI",
		APIKeyEnvironment:   "VIETTELAI_API_KEY",
		BaseURLEnv:          "VIETTELAI_BASE_URL",
		DefaultBaseURL:      DefaultViettelAIBaseURL,
		MaxRequestBodyBytes: ViettelAIMaxRequestBodyBytes,
	}
}

func (s *clientAuthSettings) inferViettelAIFromAlias(value string) {
	if !valueLooksViettelAI(value) {
		return
	}
	s.localOpenAICompatible = true
	if strings.TrimSpace(s.apiKeyEnvironment) == "" || s.apiKeyEnvironment == "OPENAI_API_KEY" {
		s.apiKeyEnvironment = "VIETTELAI_API_KEY"
	}
	if strings.TrimSpace(s.openAIAPI) == "" {
		s.openAIAPI = "chat_completions"
	}
}

func valueLooksViettelAI(value string) bool {
	switch normalizeProviderAlias(value) {
	case "viettelai", "viettel-ai", "viettel_ai":
		return true
	default:
		return false
	}
}
