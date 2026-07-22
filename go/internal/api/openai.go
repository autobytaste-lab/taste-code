// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

func (c *OpenAiCompatConfig) openai() OpenAiCompatConfig {
	return OpenAiCompatConfig{
		ProviderName:        "OpenAI",
		APIKeyEnvironment:   "OPENAI_API_KEY",
		BaseURLEnv:          "OPENAI_BASE_URL",
		DefaultBaseURL:      DefaultOpenAIBaseURL,
		MaxRequestBodyBytes: OpenAIMaxRequestBodyBytes,
	}
}
