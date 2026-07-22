// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"strings"
	"sync/atomic"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

var codexNoResponseTimeoutNS int64 = int64(60 * time.Second)
var codexNoResponseMaxRetries uint32 = 2
var codexNoResponseRetryBackoffNS int64 = int64(250 * time.Millisecond)

func getCodexNoResponseTimeout() time.Duration {
	return time.Duration(atomic.LoadInt64(&codexNoResponseTimeoutNS))
}

func setCodexNoResponseTimeout(timeout time.Duration) {
	atomic.StoreInt64(&codexNoResponseTimeoutNS, int64(timeout))
}

func getCodexNoResponseMaxRetries() uint32 {
	return atomic.LoadUint32(&codexNoResponseMaxRetries)
}

func setCodexNoResponseMaxRetries(retries uint32) {
	atomic.StoreUint32(&codexNoResponseMaxRetries, retries)
}

func getCodexNoResponseRetryBackoff() time.Duration {
	return time.Duration(atomic.LoadInt64(&codexNoResponseRetryBackoffNS))
}

func setCodexNoResponseRetryBackoff(backoff time.Duration) {
	atomic.StoreInt64(&codexNoResponseRetryBackoffNS, int64(backoff))
}

const DefaultCodexModel = "gpt-5.5"

func shouldDefaultToCodexModel(cfg *config.RuntimeConfig, provider config.Provider, named *config.ProviderEndpointConfig) bool {
	if provider != config.ProviderOpenAI {
		return false
	}
	if named != nil && (valueLooksCodexOAuth(named.Type) || valueLooksCodexOAuth(named.Auth) || valueLooksCodexOAuth(named.OAuthProvider)) {
		return true
	}
	if cfg == nil {
		return false
	}
	feature := cfg.FeatureConfig
	if feature.DefaultProvider != nil && valueLooksCodexOAuth(*feature.DefaultProvider) {
		return true
	}
	return valueLooksCodexOAuth(feature.Auth) || valueLooksCodexOAuth(feature.OAuthProvider)
}

var openAICodexBackendBaseURL = "https://chatgpt.com/backend-api/codex"

func CodexBackendBaseURL() string {
	return openAICodexBackendBaseURL
}

func shouldUseOpenAICodexBackend(provider config.Provider, baseURL string, settings clientAuthSettings, named *config.ProviderEndpointConfig, defaultProvider *string) bool {
	if provider != config.ProviderOpenAI || !codexOAuthAuthSettings(settings, named, defaultProvider) {
		return false
	}
	if isLocalOpenAICompatibleBaseURL(baseURL) && (valueLooksCodexOAuth(settings.authMode) || (defaultProvider != nil && valueLooksCodexOAuth(*defaultProvider))) {
		return true
	}
	if strings.TrimSpace(baseURL) == "" || isOfficialOpenAIBaseURL(baseURL) {
		return true
	}
	return isOpenAICodexBackendBaseURL(baseURL)
}

func codexOAuthAuthSettings(settings clientAuthSettings, named *config.ProviderEndpointConfig, defaultProvider *string) bool {
	for _, value := range []string{
		settings.authMode,
		settings.oauthProvider,
		settings.oauthTokenEnv,
		settings.oauthTokenPath,
	} {
		if valueLooksCodexOAuth(value) {
			return true
		}
	}
	if named != nil {
		for _, value := range []string{named.Type, named.Auth, named.OAuthProvider, named.OAuthTokenEnv, named.OAuthTokenPath} {
			if valueLooksCodexOAuth(value) {
				return true
			}
		}
	}
	if defaultProvider != nil && valueLooksCodexOAuth(*defaultProvider) {
		return true
	}
	return false
}

func valueLooksCodexOAuth(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "codex", "chatgpt", "openai-codex", "openai_codex":
		return true
	default:
		return false
	}
}

func isOpenAICodexBackendBaseURL(baseURL string) bool {
	normalized := strings.TrimRight(strings.ToLower(strings.TrimSpace(baseURL)), "/")
	if normalized != "" && normalized == strings.TrimRight(strings.ToLower(strings.TrimSpace(openAICodexBackendBaseURL)), "/") {
		return true
	}
	return normalized == "https://chatgpt.com/backend-api" ||
		normalized == "https://chatgpt.com/backend-api/codex" ||
		normalized == "https://chat.openai.com/backend-api" ||
		normalized == "https://chat.openai.com/backend-api/codex"
}
