// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

func (c *OpenAiCompatConfig) zai() OpenAiCompatConfig {
	return OpenAiCompatConfig{
		ProviderName:        "Z.ai",
		APIKeyEnvironment:   "ZAI_API_KEY",
		BaseURLEnv:          "ZAI_BASE_URL",
		DefaultBaseURL:      DefaultZAIBaseURL,
		MaxRequestBodyBytes: ZAIMaxRequestBodyBytes,
	}
}
