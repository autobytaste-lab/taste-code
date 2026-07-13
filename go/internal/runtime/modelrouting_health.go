// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/modelrouting"
)

type modelProviderHealthCacheEntry struct {
	result    map[string]interface{}
	expiresAt time.Time
}

var modelProviderHealthCache = struct {
	sync.Mutex
	values map[string]modelProviderHealthCacheEntry
}{
	values: map[string]modelProviderHealthCacheEntry{},
}

// firstModelByProvider implements the first model by provider operation.
func firstModelByProvider(models map[string]modelrouting.ModelEntry) map[string]string {
	result := map[string]string{}
	for _, model := range models {
		if model.ProviderID == "" || model.Model == "" {
			continue
		}
		if _, exists := result[model.ProviderID]; !exists {
			result[model.ProviderID] = model.Model
		}
	}
	return result
}

// cachedModelProviderHealth implements the cached model provider health operation.
func cachedModelProviderHealth(cfg *config.RuntimeConfig, provider modelrouting.ProviderEndpoint, model string, timeoutMS int, ttlSeconds int) map[string]interface{} {
	if ttlSeconds <= 0 {
		ttlSeconds = 300
	}
	if timeoutMS <= 0 {
		timeoutMS = 2000
	}
	cacheKey := strings.Join([]string{provider.ID, provider.Type, provider.Provider.String(), provider.BaseURL, provider.OpenAIAPI}, "\x00")
	now := time.Now()
	modelProviderHealthCache.Lock()
	if cached, ok := modelProviderHealthCache.values[cacheKey]; ok && now.Before(cached.expiresAt) {
		out := cloneHealthMap(cached.result)
		out["cached"] = true
		modelProviderHealthCache.Unlock()
		return out
	}
	modelProviderHealthCache.Unlock()

	result := checkModelProviderHealth(cfg, provider, model, time.Duration(timeoutMS)*time.Millisecond, ttlSeconds)
	modelProviderHealthCache.Lock()
	modelProviderHealthCache.values[cacheKey] = modelProviderHealthCacheEntry{
		result:    cloneHealthMap(result),
		expiresAt: now.Add(time.Duration(ttlSeconds) * time.Second),
	}
	modelProviderHealthCache.Unlock()
	return result
}

// checkModelProviderHealth implements the check model provider health operation.
func checkModelProviderHealth(cfg *config.RuntimeConfig, provider modelrouting.ProviderEndpoint, model string, timeout time.Duration, ttlSeconds int) map[string]interface{} {
	result := map[string]interface{}{
		"status":      "unknown",
		"checked_at":  time.Now().UTC().Format(time.RFC3339),
		"cached":      false,
		"ttl_seconds": ttlSeconds,
	}
	if !provider.Enabled {
		result["status"] = "skipped"
		result["error"] = "provider disabled"
		return result
	}
	if provider.ID == "default" && strings.TrimSpace(provider.BaseURL) == "" {
		result["status"] = "skipped"
		result["error"] = "implicit default provider has no configured base_url"
		return result
	}
	if strings.TrimSpace(model) == "" {
		model = "health-check"
	}
	providerName := modelrouting.ProviderConfigName(provider)
	if providerName == "" {
		providerName = provider.Provider.String()
	}
	baseURL := strings.TrimSpace(provider.BaseURL)
	if cfg == nil {
		cfg = &config.RuntimeConfig{}
	}
	cfgCopy := *cfg
	feature := cfg.FeatureConfig
	feature.DefaultProvider = &providerName
	feature.Model = &model
	if baseURL != "" {
		feature.BaseURL = &baseURL
	}
	feature.OpenAIAPI = strings.TrimSpace(provider.OpenAIAPI)
	feature.Auth = strings.TrimSpace(provider.Auth)
	feature.OAuthProvider = strings.TrimSpace(provider.OAuthProvider)
	feature.OAuthTokenEnv = strings.TrimSpace(provider.OAuthTokenEnv)
	feature.OAuthTokenPath = strings.TrimSpace(provider.OAuthTokenPath)
	if providerName != "" && providerName != provider.Provider.String() {
		if feature.Providers == nil {
			feature.Providers = map[string]config.ProviderEndpointConfig{}
		}
		if _, ok := feature.Providers[providerName]; !ok {
			feature.Providers[providerName] = config.ProviderEndpointConfig{
				Type:           strings.TrimSpace(provider.Type),
				BaseURL:        baseURL,
				OpenAIAPI:      strings.TrimSpace(provider.OpenAIAPI),
				Auth:           strings.TrimSpace(provider.Auth),
				OAuthProvider:  strings.TrimSpace(provider.OAuthProvider),
				OAuthTokenEnv:  strings.TrimSpace(provider.OAuthTokenEnv),
				OAuthTokenPath: strings.TrimSpace(provider.OAuthTokenPath),
			}
		}
	}
	if feature.HTTPClient.TimeoutMS <= 0 || timeout > 0 {
		feature.HTTPClient.TimeoutMS = int(timeout / time.Millisecond)
	}
	cfgCopy.FeatureConfig = feature
	client, err := api.NewClient(&cfgCopy)
	if err != nil {
		result["status"] = "failed"
		result["error"] = fmt.Sprintf("create client: %v", err)
		return result
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := client.CheckHealth(ctx); err != nil {
		result["status"] = "failed"
		result["error"] = err.Error()
		return result
	}
	result["status"] = "ok"
	return result
}

// cloneHealthMap implements the clone health map operation.
func cloneHealthMap(value map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(value))
	for key, item := range value {
		out[key] = item
	}
	return out
}
