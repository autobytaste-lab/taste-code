// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestClientVMLXDefaultsToChatCompletionsWithoutAuth verifies the behavior covered by client
// vmlx defaults to chat completions without auth.
func TestClientVMLXDefaultsToChatCompletionsWithoutAuth(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-should-not-be-used")
	t.Setenv("OPENAI_BASE_URL", "http://127.0.0.1:9/v1")

	var gotPath string
	var gotAuth string
	var gotReq map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	t.Setenv("VMLX_BASE_URL", server.URL+"/v1")

	provider := "vmlx"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.Model() != DefaultVMLXModel {
		t.Fatalf("model = %q, want %q", client.Model(), DefaultVMLXModel)
	}
	if client.BaseURL() != server.URL+"/v1" {
		t.Fatalf("baseURL = %q, want vMLX env URL", client.BaseURL())
	}
	if client.openAIAPI != "chat_completions" {
		t.Fatalf("openAIAPI = %q, want chat_completions", client.openAIAPI)
	}
	if !client.UsesLocalOpenAICompatibleAPI() {
		t.Fatalf("expected vMLX to be treated as local OpenAI-compatible")
	}

	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("hello"),
	}, SendOptions{MaxTokens: 16})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	var events []types.AssistantEvent
	for event := range eventsCh {
		events = append(events, event)
	}

	if gotPath != "/v1/chat/completions" {
		t.Fatalf("request path = %q, want /v1/chat/completions", gotPath)
	}
	if gotAuth != "" {
		t.Fatalf("Authorization = %q, want no auth header", gotAuth)
	}
	if gotReq["model"] != DefaultVMLXModel {
		t.Fatalf("request model = %#v, want %q", gotReq["model"], DefaultVMLXModel)
	}
	if got := textFromEvents(events); got != "ok" {
		t.Fatalf("text = %q, want ok", got)
	}
}

// TestFetchProviderModelsForVMLXEndpoint verifies the behavior covered by fetch provider
// models for vmlx endpoint.
func TestFetchProviderModelsForVMLXEndpoint(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-should-not-be-used")
	var gotPath string
	var gotClientVersion string
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotClientVersion = r.URL.Query().Get("client_version")
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"local"},{"id":"mlx-community/Qwen3-8B-4bit"}]}`)
	}))
	defer server.Close()

	models, err := FetchProviderModelsForEndpoint(context.Background(), config.ProviderEndpointConfig{
		Type:    "vmlx",
		BaseURL: server.URL + "/v1",
	}, 0)
	if err != nil {
		t.Fatalf("FetchProviderModelsForEndpoint error: %v", err)
	}
	if gotPath != "/v1/models" {
		t.Fatalf("models path = %q, want /v1/models", gotPath)
	}
	if gotClientVersion != DefaultVMLXClientVersion {
		t.Fatalf("client_version = %q, want %q", gotClientVersion, DefaultVMLXClientVersion)
	}
	if gotAuth != "" {
		t.Fatalf("Authorization = %q, want no auth header", gotAuth)
	}
	if len(models) != 2 || models[0] != "local" || models[1] != "mlx-community/Qwen3-8B-4bit" {
		t.Fatalf("models = %#v", models)
	}
}

// TestFetchProviderModelsForCodexEndpointIncludesClientVersion verifies Codex model listing
// sends the client_version query parameter required by the backend on the first request.
func TestFetchProviderModelsForCodexEndpointIncludesClientVersion(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-should-not-be-used")
	t.Setenv("TASTECODE_TEST_CODEX_TOKEN", "codex-token")
	var gotPath string
	var gotClientVersion string
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotClientVersion = r.URL.Query().Get("client_version")
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		if gotClientVersion == "" {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":{"message":"[{'type': 'missing', 'loc': ('query', 'client_version'), 'msg': 'Field required', 'input': None}]"}}`)
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"gpt-5-codex"}]}`)
	}))
	defer server.Close()

	models, err := FetchProviderModelsForEndpoint(context.Background(), config.ProviderEndpointConfig{
		Type:          "codex",
		BaseURL:       server.URL + "/backend-api/codex",
		Auth:          "oauth",
		OAuthProvider: "codex",
		OAuthTokenEnv: "TASTECODE_TEST_CODEX_TOKEN",
	}, 0)
	if err != nil {
		t.Fatalf("FetchProviderModelsForEndpoint error: %v", err)
	}
	if gotPath != "/backend-api/codex/models" {
		t.Fatalf("models path = %q, want /backend-api/codex/models", gotPath)
	}
	if gotClientVersion != DefaultVMLXClientVersion {
		t.Fatalf("client_version = %q, want %q", gotClientVersion, DefaultVMLXClientVersion)
	}
	if gotAuth != "Bearer codex-token" {
		t.Fatalf("Authorization = %q, want Codex bearer token", gotAuth)
	}
	if len(models) != 1 || models[0] != "gpt-5-codex" {
		t.Fatalf("models = %#v", models)
	}
}

// TestCheckHealthForVMLXIncludesClientVersion verifies the behavior covered by check health
// for vmlx includes client version.
func TestCheckHealthForVMLXIncludesClientVersion(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-should-not-be-used")
	var gotPath string
	var gotClientVersion string
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotClientVersion = r.URL.Query().Get("client_version")
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"local"}]}`)
	}))
	defer server.Close()

	provider := "vmlx"
	baseURL := server.URL + "/v1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if err := client.CheckHealth(context.Background()); err != nil {
		t.Fatalf("CheckHealth error: %v", err)
	}
	if gotPath != "/v1/models" {
		t.Fatalf("models path = %q, want /v1/models", gotPath)
	}
	if gotClientVersion != DefaultVMLXClientVersion {
		t.Fatalf("client_version = %q, want %q", gotClientVersion, DefaultVMLXClientVersion)
	}
	if gotAuth != "" {
		t.Fatalf("Authorization = %q, want no auth header", gotAuth)
	}
}

// TestFetchProviderModelsRetriesWithClientVersionWhenRequired verifies that generic
// OpenAI-compatible model listing recovers when a vMLX-compatible endpoint reports a missing
// client_version query parameter.
func TestFetchProviderModelsRetriesWithClientVersionWhenRequired(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-should-not-be-used")
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("client_version") == "" {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":{"message":"[{'type': 'missing', 'loc': ('query', 'client_version'), 'msg': 'Field required', 'input': None}]","type":"invalid_request_error"}}`)
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"local"}]}`)
	}))
	defer server.Close()

	models, err := FetchProviderModelsForEndpoint(context.Background(), config.ProviderEndpointConfig{
		Type:    "openai-compatible",
		BaseURL: server.URL + "/v1",
	}, 0)
	if err != nil {
		t.Fatalf("FetchProviderModelsForEndpoint error: %v", err)
	}
	if len(models) != 1 || models[0] != "local" {
		t.Fatalf("models = %#v", models)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %#v, want initial request and client_version retry", requests)
	}
	if requests[0] != "/v1/models" {
		t.Fatalf("initial request = %q, want /v1/models", requests[0])
	}
	if !strings.Contains(requests[1], "/v1/models?") || !strings.Contains(requests[1], "client_version=") {
		t.Fatalf("retry request = %q, want client_version query", requests[1])
	}
}

// TestCheckHealthRetriesWithClientVersionWhenRequired verifies that provider connectivity checks
// recover when the models endpoint requires client_version.
func TestCheckHealthRetriesWithClientVersionWhenRequired(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-should-not-be-used")
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("client_version") == "" {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":{"message":"[{'type': 'missing', 'loc': ('query', 'client_version'), 'msg': 'Field required', 'input': None}]"}}`)
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"local"}]}`)
	}))
	defer server.Close()

	provider := config.ProviderOpenAI.String()
	baseURL := server.URL + "/v1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			BaseURL:         &baseURL,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if err := client.CheckHealth(context.Background()); err != nil {
		t.Fatalf("CheckHealth error: %v", err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %#v, want initial request and client_version retry", requests)
	}
	if requests[0] != "/v1/models" {
		t.Fatalf("initial request = %q, want /v1/models", requests[0])
	}
	if !strings.Contains(requests[1], "client_version=") {
		t.Fatalf("retry request = %q, want client_version query", requests[1])
	}
}
