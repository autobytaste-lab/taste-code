// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

func TestSettingsEndpointSavesAndLoadsLLMProviderAndAgentBrainConfig(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(t.TempDir(), "tastecode-config")
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        workspace,
		ConfigHome: configHome,
	})

	payload := map[string]any{
		"settings": map[string]any{
			"teamAgent": map[string]any{
				"laneCount":             3,
				"isolateWorkspace":      true,
				"privacy":               "allow_cloud",
				"timeoutSeconds":        600,
				"postMergeCommands":     []string{},
				"defaultProvider":       "",
				"defaultModel":          "",
				"defaultBaseURL":        "",
				"defaultResponsibility": "",
				"defaultComplexity":     "",
			},
			"monitor": map[string]any{
				"enabled":            false,
				"coordinatorURL":     "",
				"runtimeID":          "",
				"name":               "",
				"labels":             map[string]string{},
				"snapshotIntervalMs": 5000,
				"queueSize":          128,
			},
			"activeRuntime": map[string]any{
				"defaultProvider": "deepseek",
				"model":           "deepseek-chat",
				"baseURL":         "https://api.deepseek.com/v1",
				"openAIAPI":       "chat_completions",
				"apiKey":          "deepseek-secret",
				"auth":            "api_key",
			},
			"providers": map[string]any{
				"deepseek": map[string]any{
					"label":     "DeepSeek",
					"type":      "openai-compatible",
					"enabled":   true,
					"baseURL":   "https://api.deepseek.com/v1",
					"openAIAPI": "chat_completions",
					"apiKey":    "deepseek-secret",
					"auth":      "api_key",
				},
			},
			"models": map[string]any{
				"deepseek_chat": map[string]any{
					"provider": "deepseek",
					"model":    "deepseek-chat",
					"enabled":  true,
				},
			},
			"agentModelRouting": map[string]any{
				"enabled": true,
				"roles": map[string]any{
					"implement": map[string]any{
						"provider":       "deepseek",
						"model":          "deepseek-chat",
						"complexity":     "medium",
						"responsibility": "implement",
					},
				},
			},
			"performance": map[string]any{},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}

	postReq := httptest.NewRequest(http.MethodPost, "/api/settings", bytes.NewReader(body))
	postReq.Header.Set("Content-Type", "application/json")
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST /api/settings status = %d body=%s", postRec.Code, postRec.Body.String())
	}

	var postResp settingsResponse
	if err := json.NewDecoder(postRec.Body).Decode(&postResp); err != nil {
		t.Fatalf("decode POST response: %v", err)
	}
	assertLLMProviderAndAgentBrainConfig(t, postResp.Settings)

	settingsPath := filepath.Join(webUIConfigHome(configHome), "settings.json")
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read user settings: %v", err)
	}
	var saved map[string]any
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("saved settings are invalid JSON: %v\n%s", err, data)
	}
	if _, ok := saved["providers"].(map[string]any)["deepseek"]; !ok {
		t.Fatalf("saved providers missing deepseek: %s", data)
	}
	if savedProvider, ok := saved["providers"].(map[string]any)["deepseek"].(map[string]any); !ok || savedProvider["apiKey"] != "deepseek-secret" {
		t.Fatalf("saved providers missing deepseek apiKey: %s", data)
	}
	if _, ok := saved["models"].(map[string]any)["deepseek_chat"]; !ok {
		t.Fatalf("saved models missing deepseek_chat: %s", data)
	}
	if enabled, _ := saved["agentModelRouting"].(map[string]any)["enabled"].(bool); !enabled {
		t.Fatalf("saved agentModelRouting.enabled = %v, want true: %s", enabled, data)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET /api/settings status = %d body=%s", getRec.Code, getRec.Body.String())
	}
	var getResp settingsResponse
	if err := json.NewDecoder(getRec.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode GET response: %v", err)
	}
	assertLLMProviderAndAgentBrainConfig(t, getResp.Settings)

	providersReq := httptest.NewRequest(http.MethodGet, "/api/providers", nil)
	providersRec := httptest.NewRecorder()
	handler.ServeHTTP(providersRec, providersReq)
	if providersRec.Code != http.StatusOK {
		t.Fatalf("GET /api/providers status = %d body=%s", providersRec.Code, providersRec.Body.String())
	}
	var providersResp providersResponse
	if err := json.NewDecoder(providersRec.Body).Decode(&providersResp); err != nil {
		t.Fatalf("decode providers response: %v", err)
	}
	var deepseekChoice *ProviderChoice
	for i := range providersResp.Providers {
		if providersResp.Providers[i].ID == "deepseek" {
			deepseekChoice = &providersResp.Providers[i]
			break
		}
	}
	if deepseekChoice == nil {
		t.Fatalf("saved deepseek provider missing from /api/providers: %+v", providersResp.Providers)
	}
	if deepseekChoice.BaseURL != "https://api.deepseek.com/v1" || !deepseekChoice.Enabled || !deepseekChoice.Available {
		t.Fatalf("saved deepseek provider not exposed for switching: %+v", *deepseekChoice)
	}
	if !deepseekChoice.Active || deepseekChoice.Model != "deepseek-chat" || deepseekChoice.Auth != "api_key" || deepseekChoice.OpenAIAPI != "chat_completions" {
		t.Fatalf("saved active runtime not reflected in deepseek provider: %+v", *deepseekChoice)
	}
	if providersResp.Active.ID != "deepseek" || providersResp.Active.Model != "deepseek-chat" || providersResp.Active.BaseURL != "https://api.deepseek.com/v1" || providersResp.Active.Auth != "api_key" {
		t.Fatalf("saved active runtime not reflected in /api/providers active: %+v", providersResp.Active)
	}
}

func TestSettingsEndpointPreservesExistingProviderAPIKeyWhenOmitted(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(t.TempDir(), "tastecode-config")
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        workspace,
		ConfigHome: configHome,
	})

	postSettingsPayload(t, handler, map[string]any{
		"settings": map[string]any{
			"providers": map[string]any{
				"deepseek": map[string]any{
					"label":     "DeepSeek",
					"type":      "openai-compatible",
					"enabled":   true,
					"baseURL":   "https://api.deepseek.com/v1",
					"openAIAPI": "chat_completions",
					"auth":      "api_key",
					"apiKey":    "deepseek-secret",
				},
			},
		},
	})

	postSettingsPayload(t, handler, map[string]any{
		"settings": map[string]any{
			"providers": map[string]any{
				"deepseek": map[string]any{
					"label":     "DeepSeek",
					"type":      "openai-compatible",
					"enabled":   true,
					"baseURL":   "https://api.deepseek.com/v1",
					"openAIAPI": "chat_completions",
					"auth":      "api_key",
				},
			},
		},
	})

	settingsPath := filepath.Join(webUIConfigHome(configHome), "settings.json")
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read user settings: %v", err)
	}
	var saved map[string]any
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("saved settings are invalid JSON: %v\n%s", err, data)
	}
	provider, ok := saved["providers"].(map[string]any)["deepseek"].(map[string]any)
	if !ok {
		t.Fatalf("saved providers missing deepseek: %s", data)
	}
	if got := provider["apiKey"]; got != "deepseek-secret" {
		t.Fatalf("saved apiKey = %v, want existing secret preserved when omitted: %s", got, data)
	}
}

func TestSettingsEndpointLiveApplyUsesPreservedProviderAPIKey(t *testing.T) {
	workspace := t.TempDir()
	configHome := filepath.Join(t.TempDir(), "tastecode-config")
	var switched ProviderSwitchRequest
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        workspace,
		ConfigHome: configHome,
		SwitchProvider: func(req ProviderSwitchRequest) (ProviderSwitchResult, error) {
			switched = req
			return ProviderSwitchResult{
				ID:        req.ID,
				Label:     req.ID,
				Type:      req.Endpoint.Type,
				Provider:  req.ID,
				Model:     req.Model,
				BaseURL:   req.BaseURL,
				OpenAIAPI: req.Endpoint.OpenAIAPI,
				Auth:      req.Endpoint.Auth,
			}, nil
		},
	})

	postSettingsPayload(t, handler, map[string]any{
		"settings": map[string]any{
			"providers": map[string]any{
				"deepseek": map[string]any{
					"label":     "DeepSeek",
					"type":      "openai-compatible",
					"enabled":   true,
					"baseURL":   "https://api.deepseek.com/v1",
					"openAIAPI": "chat_completions",
					"auth":      "api_key",
					"apiKey":    "deepseek-secret",
				},
			},
		},
	})

	postSettingsPayload(t, handler, map[string]any{
		"settings": map[string]any{
			"activeRuntime": map[string]any{
				"defaultProvider": "deepseek",
				"model":           "deepseek-chat",
				"baseURL":         "https://api.deepseek.com/v1",
				"openAIAPI":       "chat_completions",
				"auth":            "api_key",
			},
			"providers": map[string]any{
				"deepseek": map[string]any{
					"label":     "DeepSeek",
					"type":      "openai-compatible",
					"enabled":   true,
					"baseURL":   "https://api.deepseek.com/v1",
					"openAIAPI": "chat_completions",
					"auth":      "api_key",
				},
			},
		},
	})

	if switched.Endpoint == nil {
		t.Fatalf("live provider switch was not given an endpoint")
	}
	if got := switched.Endpoint.APIKey; got != "deepseek-secret" {
		t.Fatalf("live switch endpoint APIKey = %q, want preserved secret", got)
	}
}

func postSettingsPayload(t *testing.T, handler http.Handler, payload map[string]any) {
	t.Helper()
	if settings, ok := payload["settings"].(map[string]any); ok {
		settings["teamAgent"] = map[string]any{
			"laneCount":             3,
			"isolateWorkspace":      true,
			"privacy":               "allow_cloud",
			"timeoutSeconds":        600,
			"postMergeCommands":     []string{},
			"defaultProvider":       "",
			"defaultModel":          "",
			"defaultBaseURL":        "",
			"defaultResponsibility": "",
			"defaultComplexity":     "",
		}
		settings["monitor"] = map[string]any{
			"enabled":            false,
			"coordinatorURL":     "",
			"runtimeID":          "",
			"name":               "",
			"labels":             map[string]string{},
			"snapshotIntervalMs": 5000,
			"queueSize":          128,
		}
		settings["performance"] = map[string]any{}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/settings", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/settings status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func assertLLMProviderAndAgentBrainConfig(t *testing.T, settings config.WorkspaceSettingsBody) {
	t.Helper()
	active := settings.ActiveRuntime
	if active.DefaultProvider != "deepseek" || active.Model != "deepseek-chat" {
		t.Fatalf("active runtime not round-tripped: %+v", active)
	}
	if active.BaseURL != "https://api.deepseek.com/v1" || active.OpenAIAPI != "chat_completions" || active.Auth != "api_key" {
		t.Fatalf("active runtime metadata not round-tripped: %+v", active)
	}
	provider, ok := settings.Providers["deepseek"].(map[string]any)
	if !ok {
		t.Fatalf("provider deepseek missing: %+v", settings.Providers)
	}
	if provider["baseURL"] != "https://api.deepseek.com/v1" || provider["enabled"] != true {
		t.Fatalf("provider deepseek not round-tripped: %+v", provider)
	}
	model, ok := settings.Models["deepseek_chat"].(map[string]any)
	if !ok {
		t.Fatalf("model deepseek_chat missing: %+v", settings.Models)
	}
	if model["provider"] != "deepseek" || model["model"] != "deepseek-chat" || model["enabled"] != true {
		t.Fatalf("model deepseek_chat not round-tripped: %+v", model)
	}
	routing := settings.AgentModelRouting
	if enabled, _ := routing["enabled"].(bool); !enabled {
		t.Fatalf("agentModelRouting.enabled = %v, want true: %+v", enabled, routing)
	}
	roles, ok := routing["roles"].(map[string]any)
	if !ok {
		t.Fatalf("agentModelRouting.roles missing: %+v", routing)
	}
	implement, ok := roles["implement"].(map[string]any)
	if !ok {
		t.Fatalf("agentModelRouting.roles.implement missing: %+v", roles)
	}
	if implement["provider"] != "deepseek" || implement["model"] != "deepseek-chat" || implement["responsibility"] != "implement" {
		t.Fatalf("agent brain implement route not round-tripped: %+v", implement)
	}
}
