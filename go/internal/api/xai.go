// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

func (c *OpenAiCompatConfig) xai() OpenAiCompatConfig {
	return OpenAiCompatConfig{
		ProviderName:        "xAI",
		APIKeyEnvironment:   "XAI_API_KEY",
		BaseURLEnv:          "XAI_BASE_URL",
		DefaultBaseURL:      DefaultXAIBaseURL,
		MaxRequestBodyBytes: XAIMaxRequestBodyBytes,
	}
}
