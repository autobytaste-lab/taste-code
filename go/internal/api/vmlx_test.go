package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
