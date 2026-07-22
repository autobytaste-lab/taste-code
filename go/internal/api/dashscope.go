// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

func (c *OpenAiCompatConfig) dashscope() OpenAiCompatConfig {
	return OpenAiCompatConfig{
		ProviderName:        "DashScope",
		APIKeyEnvironment:   "DASHSCOPE_API_KEY",
		BaseURLEnv:          "DASHSCOPE_BASE_URL",
		DefaultBaseURL:      DefaultDashScopeBaseURL,
		MaxRequestBodyBytes: DashScopeMaxRequestBodyBytes,
	}
}
