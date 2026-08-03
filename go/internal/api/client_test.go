// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/toolparser"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// newTestClient creates a minimal client for testing without full config validation.
func newTestClient(t *testing.T, provider config.Provider, baseURL string) *Client {
	t.Helper()
	if envName := config.ProviderBaseURLEnv(provider); envName != "" {
		t.Setenv(envName, "")
	}
	model := "claude-sonnet-4-20250514"
	featureCfg := config.RuntimeFeatureConfig{
		Model:           &model,
		DefaultProvider: ptrString(provider.String()),
	}
	if provider == config.ProviderOpenAI {
		featureCfg.OpenAIAPI = "chat_completions"
	}
	if baseURL != "" {
		featureCfg.BaseURL = &baseURL
	}
	cfg := &config.RuntimeConfig{
		Merged:        make(map[string]interface{}),
		FeatureConfig: featureCfg,
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	return client
}

// newTestClientWithModel implements the new test client with model operation.
func newTestClientWithModel(t *testing.T, provider config.Provider, baseURL string, model string) *Client {
	t.Helper()
	if envName := config.ProviderBaseURLEnv(provider); envName != "" {
		t.Setenv(envName, "")
	}
	featureCfg := config.RuntimeFeatureConfig{
		Model:           &model,
		DefaultProvider: ptrString(provider.String()),
	}
	if provider == config.ProviderOpenAI {
		featureCfg.OpenAIAPI = "chat_completions"
	}
	if baseURL != "" {
		featureCfg.BaseURL = &baseURL
	}
	cfg := &config.RuntimeConfig{
		Merged:        make(map[string]interface{}),
		FeatureConfig: featureCfg,
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	return client
}

// TestDefaultBaseURL verifies the behavior covered by default base url.
func TestDefaultBaseURL(t *testing.T) {
	tests := []struct {
		provider config.Provider
		want     string
	}{
		{config.ProviderAnthropic, "https://api.anthropic.com"},
		{config.ProviderOpenAI, "https://api.openai.com/v1"},
		{config.ProviderXAI, "https://api.x.ai/v1"},
		{config.ProviderDashScope, "https://dashscope.aliyuncs.com/compatible-mode/v1"},
		{config.ProviderDeepSeek, "https://api.deepseek.com"},
		{config.ProviderZAI, DefaultZAIBaseURL},
	}

	for _, tt := range tests {
		t.Run(tt.provider.String(), func(t *testing.T) {
			got := defaultBaseURL(tt.provider)
			if got != tt.want {
				t.Errorf("defaultBaseURL(%q) = %q, want %q", tt.provider, got, tt.want)
			}
		})
	}

	// Unknown provider falls back to Anthropic
	if got := defaultBaseURL(config.Provider(99)); got != "https://api.anthropic.com" {
		t.Errorf("defaultBaseURL(unknown) = %q, want https://api.anthropic.com", got)
	}
}

func TestNewClientCodexDefaultsToGPT55(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: ptrString("codex"),
			Auth:            "oauth",
			OAuthProvider:   "codex",
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.Model() != DefaultCodexModel {
		t.Fatalf("Codex default model = %q, want %q", client.Model(), DefaultCodexModel)
	}
}

func TestSanitizeBaseURLRemovesControlCharacters(t *testing.T) {
	input := "\x00http://192.168.100.214:1234/v1\r\n"
	want := "http://192.168.100.214:1234/v1"
	if got := sanitizeBaseURL(input); got != want {
		t.Fatalf("sanitizeBaseURL(%q) = %q, want %q", input, got, want)
	}
}

func TestOpenAIResponsesEndpointSanitizesBaseURL(t *testing.T) {
	endpoint := openAIResponsesEndpoint("\x00http://192.168.100.214:1234/v1\r")
	want := "http://192.168.100.214:1234/v1/responses"
	if endpoint != want {
		t.Fatalf("openAIResponsesEndpoint sanitized endpoint = %q, want %q", endpoint, want)
	}
	if _, err := http.NewRequest("POST", endpoint, nil); err != nil {
		t.Fatalf("sanitized responses endpoint should be accepted by net/http: %v", err)
	}
}

func TestNewClientSanitizesConfiguredBaseURL(t *testing.T) {
	baseURL := "\x00http://192.168.100.214:1234/v1\r\n"
	provider := "openai"
	model := "qwen3.6-35b-a3b-uncensored-hauhaucs-aggressive"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			BaseURL:         &baseURL,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if got, want := client.BaseURL(), "http://192.168.100.214:1234/v1"; got != want {
		t.Fatalf("client.BaseURL() = %q, want %q", got, want)
	}
}

func TestClientBuildRequestNormalizesLateSystemMessageForVLLMQueuedInput(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "http://127.0.0.1:8000/v1", "local-model")

	body, err := client.buildRequest([]types.ConversationMessage{
		types.NewUserText("first prompt"),
		{Role: types.MessageRoleSystem, Blocks: []types.ContentBlock{{Type: "text", Text: "late queued system context"}}},
		types.NewUserText("queued prompt"),
	}, SendOptions{SystemPrompt: "base system", MaxTokens: 32})
	if err != nil {
		t.Fatalf("buildRequest returned error: %v", err)
	}

	var payload struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode request body: %v\n%s", err, string(body))
	}
	if len(payload.Messages) != 3 {
		t.Fatalf("messages len = %d, want 3: %#v", len(payload.Messages), payload.Messages)
	}
	if payload.Messages[0].Role != "system" {
		t.Fatalf("first role = %q, want system; messages=%#v", payload.Messages[0].Role, payload.Messages)
	}
	if !strings.Contains(payload.Messages[0].Content, "base system") || !strings.Contains(payload.Messages[0].Content, "late queued system context") {
		t.Fatalf("system content = %q, want merged base and late system prompts", payload.Messages[0].Content)
	}
	for i := 1; i < len(payload.Messages); i++ {
		if payload.Messages[i].Role == "system" {
			t.Fatalf("system message at index %d after normalization: %#v", i, payload.Messages)
		}
	}
	if payload.Messages[len(payload.Messages)-1].Role != "user" || payload.Messages[len(payload.Messages)-1].Content != "queued prompt" {
		t.Fatalf("last message = %#v, want queued user prompt", payload.Messages[len(payload.Messages)-1])
	}
}

func TestDoOpenAICompatibleRequestNormalizesLateSystemBeforeHTTP(t *testing.T) {
	requestSeen := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("path = %q, want /v1/chat/completions", r.URL.Path)
		}
		var payload struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if len(payload.Messages) != 3 {
			t.Fatalf("messages len = %d, want 3: %#v", len(payload.Messages), payload.Messages)
		}
		if payload.Messages[0].Role != "system" {
			t.Fatalf("first role = %q, want system; messages=%#v", payload.Messages[0].Role, payload.Messages)
		}
		if !strings.Contains(payload.Messages[0].Content, "base system") || !strings.Contains(payload.Messages[0].Content, "late system") {
			t.Fatalf("system content = %q, want merged system content", payload.Messages[0].Content)
		}
		for i := 1; i < len(payload.Messages); i++ {
			if payload.Messages[i].Role == "system" || payload.Messages[i].Role == "developer" {
				t.Fatalf("instruction message at index %d after send-time normalization: %#v", i, payload.Messages)
			}
		}
		requestSeen <- struct{}{}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer server.Close()

	client := newTestClientWithModel(t, config.ProviderOpenAI, server.URL+"/v1", "local-model")
	client.httpClient = server.Client()
	body := []byte(`{"model":"local-model","messages":[{"role":"user","content":"first"},{"role":"system","content":"late system"},{"role":"developer","content":"base system"},{"role":"user","content":"next"}],"stream":true}`)
	resp, err := client.doOpenAICompatibleRequest(context.Background(), body)
	if err != nil {
		t.Fatalf("doOpenAICompatibleRequest error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	select {
	case <-requestSeen:
	case <-time.After(time.Second):
		t.Fatal("server did not receive request")
	}
}

func TestClientBuildLocalResponsesRequestAddsNonEmptyUserQuery(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "http://127.0.0.1:8000/v1", "local-model")
	client.openAIAPI = "responses"
	client.localOpenAICompatible = true

	body, err := client.buildRequestWithStream([]types.ConversationMessage{
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{{Type: "text", Text: "previous answer"}}},
	}, SendOptions{SystemPrompt: "base system", MaxTokens: 32}, true)
	if err != nil {
		t.Fatalf("buildRequestWithStream returned error: %v", err)
	}

	var payload struct {
		Input []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"input"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode request body: %v\n%s", err, string(body))
	}
	if len(payload.Input) == 0 {
		t.Fatalf("input empty in request: %s", string(body))
	}
	last := payload.Input[len(payload.Input)-1]
	if last.Role != "user" || strings.TrimSpace(last.Content) == "" {
		t.Fatalf("last input = %#v, want non-empty user query; body=%s", last, string(body))
	}
}

func TestNewClientSanitizesEnvBaseURL(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	provider := "openai"
	model := "qwen3.6-35b-a3b-uncensored-hauhaucs-aggressive"
	baseURL := "\x00http://192.168.100.214:1234/v1\r\n"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			BaseURL:         &baseURL,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if got, want := client.BaseURL(), "http://192.168.100.214:1234/v1"; got != want {
		t.Fatalf("client.BaseURL() = %q, want %q", got, want)
	}
}

func TestNewClientDeepSeekProvider(t *testing.T) {
	t.Setenv("DEEPSEEK_BASE_URL", "")
	provider := "deepseek"
	model := "deepseek-chat"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.Provider() != config.ProviderDeepSeek {
		t.Fatalf("provider = %v, want %v", client.Provider(), config.ProviderDeepSeek)
	}
	if client.BaseURL() != "https://api.deepseek.com" {
		t.Fatalf("baseURL = %q, want DeepSeek default", client.BaseURL())
	}
	if client.openAIAPI != "chat_completions" {
		t.Fatalf("openAIAPI = %q, want chat_completions", client.openAIAPI)
	}
	if got := client.Capabilities().Provider; got != ProviderDeepSeek {
		t.Fatalf("capabilities provider = %v, want %v", got, ProviderDeepSeek)
	}
}

func TestNewClientZAIProvider(t *testing.T) {
	t.Setenv("ZAI_BASE_URL", "")
	provider := "zai"
	model := "glm-4.5"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.Provider() != config.ProviderZAI {
		t.Fatalf("provider = %v, want %v", client.Provider(), config.ProviderZAI)
	}
	if client.BaseURL() != DefaultZAIBaseURL {
		t.Fatalf("baseURL = %q, want %q", client.BaseURL(), DefaultZAIBaseURL)
	}
	if client.openAIAPI != "chat_completions" {
		t.Fatalf("openAIAPI = %q, want chat_completions", client.openAIAPI)
	}
	if got := client.Capabilities().Provider; got != ProviderZAI {
		t.Fatalf("capabilities provider = %v, want %v", got, ProviderZAI)
	}
}

func TestZAIModelFetchInfersProviderFromBaseURLAndIgnoresOAuth(t *testing.T) {
	settings := clientAuthSettings{
		authMode:       "oauth",
		oauthProvider:  "codex",
		oauthTokenPath: strings.Repeat("x", 9000),
		apiKey:         "zai-key",
	}
	settings.normalizeForProvider(config.ProviderZAI)
	client := &Client{
		provider:       config.ProviderZAI,
		baseURL:        "https://api.z.ai/api/paas/v4",
		apiKey:         settings.apiKey,
		authMode:       settings.authMode,
		oauthProvider:  settings.oauthProvider,
		oauthTokenPath: settings.oauthTokenPath,
	}
	req, err := http.NewRequest(http.MethodGet, "https://api.z.ai/api/paas/v4/models", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	client.applyProviderModelListHeaders(req)
	if got := req.Header.Get("Authorization"); got != "Bearer zai-key" {
		t.Fatalf("Authorization = %q, want API key bearer", got)
	}
	if len(req.Header.Get("Authorization")) > 128 {
		t.Fatalf("Authorization header too large: %d", len(req.Header.Get("Authorization")))
	}
	if inferred, ok := providerFromEndpointBaseURL("https://api.z.ai/api/paas/v4"); !ok || inferred != config.ProviderZAI {
		t.Fatalf("providerFromEndpointBaseURL(z.ai) = %v, %v; want ZAI, true", inferred, ok)
	}
}

// TestClientOfficialOpenAIDefaultsToResponsesAPI verifies the behavior covered by client
// official open ai defaults to responses api.
func TestClientOfficialOpenAIDefaultsToResponsesAPI(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	provider := config.ProviderOpenAI.String()
	model := "gpt-5.5"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if !client.usesOpenAIResponsesAPI() {
		t.Fatalf("OpenAI API mode = %q, want responses", client.openAIAPI)
	}
}

// TestClientVLLMDefaultsToChatCompletionsAPI verifies vLLM OpenAI-compatible providers use
// chat/completions API mode by default (not Responses API, which vLLM does not support).
func TestClientVLLMDefaultsToChatCompletionsAPI(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	provider := "vllm"
	model := "qwen3-coder"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				"vllm": {
					Type:    "openai-compatible",
					BaseURL: "http://localhost:8000/v1",
					Auth:    "none",
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	// vLLM must use chat/completions because vLLM does not implement the
	// Responses API. The old default of "responses" caused HTTP 400 errors
	// with Python JSON parse failures ("Extra data") when the request was
	// sent to /v1/responses.
	if got, want := client.OpenAIAPI(), "chat_completions"; got != want {
		t.Fatalf("OpenAI API mode = %q, want %q", got, want)
	}
	if client.UsesLocalOpenAIResponsesAPI() {
		t.Fatalf("client should NOT report local OpenAI Responses API for vLLM")
	}
	if !client.UsesLocalOpenAICompatibleAPI() {
		t.Fatalf("client should report local OpenAI-compatible API for vLLM")
	}

	toolDesc := "search docs"
	tool := ToolDef{
		Name:        "search",
		Description: &toolDesc,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`),
	}
	body, err := client.buildRequestWithStream([]types.ConversationMessage{types.NewUserText("hello")}, SendOptions{
		MaxTokens:  256,
		Tools:      []ToolDef{tool},
		ToolChoice: &ToolChoice{Type: "auto"},
	}, true)
	if err != nil {
		t.Fatalf("buildRequestWithStream error: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("request body is not JSON: %v", err)
	}
	if _, ok := payload["messages"]; !ok {
		t.Fatalf("vLLM default request should use chat-completions messages shape: %s", string(body))
	}
	if _, ok := payload["input"]; ok {
		t.Fatalf("vLLM default request should not use Responses API input shape: %s", string(body))
	}
	tools, _ := payload["tools"].([]interface{})
	if len(tools) == 0 {
		t.Fatalf("vLLM qwen3xml request should send native tools for server-side parsing: %s", string(body))
	}
	encodedTools, _ := json.Marshal(tools)
	if !strings.Contains(string(encodedTools), "search") {
		t.Fatalf("vLLM native tools missing search schema: %s", string(encodedTools))
	}
	if got := payload["tool_choice"]; got != "auto" {
		t.Fatalf("tool_choice = %#v, want auto for native vLLM tools; body=%s", got, string(body))
	}
	kwargs, _ := payload["chat_template_kwargs"].(map[string]interface{})
	if kwargs == nil {
		t.Fatalf("expected chat_template_kwargs in vLLM tool request: %s", string(body))
	}
	if got := kwargs["enable_thinking"]; got != false {
		t.Fatalf("enable_thinking = %#v, want false for vLLM tool request; body=%s", got, string(body))
	}
	messages, _ := payload["messages"].([]interface{})
	if len(messages) == 0 {
		t.Fatalf("chat request missing messages: %s", string(body))
	}
	encodedMessages, _ := json.Marshal(messages)
	if strings.Contains(string(encodedMessages), "qwen3xml") || strings.Contains(string(encodedMessages), "<tool_call>") {
		t.Fatalf("vLLM native tool request should not inject prompt XML schema: %s", string(encodedMessages))
	}
}

func TestBuildOpenAIChatCompletionsRequestVLLMExplicitQwenXMLUsesNativeToolsWithThinkingOff(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	provider := "vllm"
	model := "nvidia/Qwen3.6-35B-A3B-NVFP4"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				"vllm": {
					Type:           "vllm",
					BaseURL:        "http://localhost:8000/v1",
					Auth:           "none",
					OpenAIAPI:      "chat_completions",
					ToolCallParser: "qwen3_xml",
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	toolDesc := "Search the web for current information and return cited results."
	webSearch := ToolDef{
		Name:        "web_search",
		Description: &toolDesc,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`),
	}
	body, err := client.buildRequestWithStream([]types.ConversationMessage{types.NewUserText("web search latest vLLM tool parser docs")}, SendOptions{
		MaxTokens:  256,
		Tools:      []ToolDef{webSearch},
		ToolChoice: &ToolChoice{Type: "auto"},
	}, true)
	if err != nil {
		t.Fatalf("buildRequestWithStream error: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("request body is not JSON: %v", err)
	}
	tools, _ := payload["tools"].([]interface{})
	if len(tools) == 0 {
		t.Fatalf("explicit qwen3-xml vLLM request should send native tools: %s", string(body))
	}
	encodedTools, _ := json.Marshal(tools)
	if !strings.Contains(string(encodedTools), "web_search") {
		t.Fatalf("native tools missing web_search schema: %s", string(encodedTools))
	}
	if got := payload["tool_choice"]; got != "auto" {
		t.Fatalf("tool_choice = %#v, want auto for native vLLM tools; body=%s", got, string(body))
	}
	kwargs, _ := payload["chat_template_kwargs"].(map[string]interface{})
	if kwargs == nil {
		t.Fatalf("expected chat_template_kwargs in request: %s", string(body))
	}
	if got := kwargs["enable_thinking"]; got != false {
		t.Fatalf("enable_thinking = %#v, want false for vLLM tool request; body=%s", got, string(body))
	}
	messages, _ := payload["messages"].([]interface{})
	if len(messages) == 0 {
		t.Fatalf("chat request missing messages: %s", string(body))
	}
	encodedMessages, _ := json.Marshal(messages)
	if strings.Contains(string(encodedMessages), "qwen3xml") || strings.Contains(string(encodedMessages), "<tool_call>") {
		t.Fatalf("vLLM native tool request should not inject prompt XML schema: %s", string(encodedMessages))
	}
}

func TestBuildOpenAIChatCompletionsRequestVLLMReasoningQwenXMLUsesNativeToolsWithThinkingOff(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	provider := "vllm"
	model := "nvidia/Qwen3.6-35B-A3B-NVFP4"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				"vllm": {
					Type:           "vllm",
					BaseURL:        "http://localhost:8000/v1",
					Auth:           "none",
					OpenAIAPI:      "chat_completions",
					ToolCallParser: "qwen3_xml",
					ChatTemplateKwargs: map[string]interface{}{
						"enable_thinking": true,
					},
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	desc := "Execute a shell command."
	bashTool := ToolDef{
		Name:        "bash",
		Description: &desc,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"command":{"type":"string"}},"required":["command"]}`),
	}
	body, err := client.buildRequestWithStream([]types.ConversationMessage{types.NewUserText("Run pwd with the bash tool")}, SendOptions{
		MaxTokens:       256,
		ReasoningEffort: "medium",
		Tools:           []ToolDef{bashTool},
		ToolChoice:      &ToolChoice{Type: "auto"},
	}, true)
	if err != nil {
		t.Fatalf("buildRequestWithStream error: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("request body is not JSON: %v", err)
	}
	tools, _ := payload["tools"].([]interface{})
	if len(tools) == 0 {
		t.Fatalf("reasoning qwen3-xml vLLM tool turn should send native tools: %s", string(body))
	}
	encodedTools, _ := json.Marshal(tools)
	if !strings.Contains(string(encodedTools), "bash") {
		t.Fatalf("native tools missing bash schema: %s", string(encodedTools))
	}
	if got := payload["tool_choice"]; got != "auto" {
		t.Fatalf("tool_choice = %#v, want auto for native vLLM tools; body=%s", got, string(body))
	}
	if _, ok := payload["reasoning_effort"]; ok {
		t.Fatalf("reasoning_effort should be suppressed for qwen XML tool turn so vLLM emits tool_calls: %s", string(body))
	}
	if got := payload["enable_thinking"]; got != nil {
		t.Fatalf("top-level enable_thinking = %#v, want omitted for qwen XML tool turn; body=%s", got, string(body))
	}
	kwargs, _ := payload["chat_template_kwargs"].(map[string]interface{})
	if kwargs == nil {
		t.Fatalf("expected chat_template_kwargs in request: %s", string(body))
	}
	if got := kwargs["enable_thinking"]; got != false {
		t.Fatalf("chat_template_kwargs.enable_thinking = %#v, want false for qwen XML tool turn; body=%s", got, string(body))
	}
	messages, _ := payload["messages"].([]interface{})
	if len(messages) == 0 {
		t.Fatalf("chat request missing messages: %s", string(body))
	}
	encodedMessages, _ := json.Marshal(messages)
	if strings.Contains(string(encodedMessages), "qwen3xml") || strings.Contains(string(encodedMessages), "<tool_call>") {
		t.Fatalf("vLLM native tool request should not inject prompt XML schema: %s", string(encodedMessages))
	}
}

func TestBuildOpenAIResponsesRequestVLLMUsesPromptBasedTools(t *testing.T) {
	client := &Client{
		provider:              config.ProviderOpenAI,
		baseURL:               "http://localhost:8000/v1",
		openAIAPI:             "responses",
		localOpenAICompatible: true,
		toolCallParser:        ToolCallParserQwen3XML,
	}
	desc := "search docs"
	tool := ToolDef{
		Name:        "search",
		Description: &desc,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`),
	}
	body, err := client.buildOpenAIResponsesRequest(nil, SendOptions{
		SystemPrompt: "You are helpful.",
		Tools:        []ToolDef{tool},
		ToolChoice:   &ToolChoice{Type: "auto"},
	}, "qwen3-coder", 1024, true)
	if err != nil {
		t.Fatalf("buildOpenAIResponsesRequest error: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("request body is not JSON: %v", err)
	}
	if _, ok := payload["tools"]; ok {
		t.Fatalf("vLLM Responses request should not send structured tools: %s", string(body))
	}
	if _, ok := payload["tool_choice"]; ok {
		t.Fatalf("vLLM Responses request should not send tool_choice: %s", string(body))
	}
	if _, ok := payload["instructions"]; ok {
		t.Fatalf("vLLM Responses request should fold instructions into leading input system message: %s", string(body))
	}
	input, _ := payload["input"].([]interface{})
	if len(input) == 0 {
		t.Fatalf("vLLM Responses request missing input: %s", string(body))
	}
	system, _ := input[0].(map[string]interface{})
	if system["role"] != "system" {
		t.Fatalf("first vLLM Responses input role = %v, want system; body=%s", system["role"], string(body))
	}
	instructions, _ := system["content"].(string)
	if !strings.Contains(instructions, "qwen3xml") || !strings.Contains(instructions, "search") {
		t.Fatalf("leading input system message missing prompt-based tool schema: %q", instructions)
	}
}

func TestBuildOpenAIChatCompletionsRequestRemoteEmbeddedParserUsesPromptBasedTools(t *testing.T) {
	client := &Client{
		provider:       config.ProviderOpenAI,
		baseURL:        "https://vllm.example.test/v1",
		openAIAPI:      "chat_completions",
		toolCallParser: ToolCallParserQwen3XML,
	}
	desc := "search docs"
	tool := ToolDef{
		Name:        "search",
		Description: &desc,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`),
	}
	body, err := client.buildRequestWithStream([]types.ConversationMessage{types.NewUserText("hello")}, SendOptions{
		SystemPrompt: "You are helpful.",
		Tools:        []ToolDef{tool},
		ToolChoice:   &ToolChoice{Type: "auto"},
		MaxTokens:    1024,
	}, true)
	if err != nil {
		t.Fatalf("buildRequestWithStream error: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("request body is not JSON: %v", err)
	}
	if _, ok := payload["tools"]; ok {
		t.Fatalf("remote embedded-parser chat request should not send structured tools: %s", string(body))
	}
	if _, ok := payload["tool_choice"]; ok {
		t.Fatalf("remote embedded-parser chat request should not send tool_choice: %s", string(body))
	}
	messages, _ := payload["messages"].([]interface{})
	if len(messages) == 0 {
		t.Fatalf("chat request missing messages: %s", string(body))
	}
	system, _ := messages[0].(map[string]interface{})
	if system["role"] != "system" {
		t.Fatalf("first chat message role = %v, want system; body=%s", system["role"], string(body))
	}
	content, _ := system["content"].(string)
	if !strings.Contains(content, "qwen3xml") || !strings.Contains(content, "search") {
		t.Fatalf("system prompt missing prompt-based tool schema: %q", content)
	}
}

func TestBuildOpenAIChatCompletionsRequestLocalAutoParserUsesPromptBasedTools(t *testing.T) {
	client := &Client{
		provider:              config.ProviderOpenAI,
		baseURL:               "http://localhost:8000/v1",
		openAIAPI:             "chat_completions",
		localOpenAICompatible: true,
		toolCallParser:        ToolCallParserAuto,
	}
	desc := "search docs"
	tool := ToolDef{
		Name:        "search",
		Description: &desc,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`),
	}
	body, err := client.buildRequestWithStream([]types.ConversationMessage{types.NewUserText("hello")}, SendOptions{
		SystemPrompt: "You are helpful.",
		Tools:        []ToolDef{tool},
		ToolChoice:   &ToolChoice{Type: "auto"},
		MaxTokens:    1024,
	}, true)
	if err != nil {
		t.Fatalf("buildRequestWithStream error: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("request body is not JSON: %v", err)
	}
	if _, ok := payload["tools"]; ok {
		t.Fatalf("local auto-parser chat request should not send structured tools: %s", string(body))
	}
	if _, ok := payload["tool_choice"]; ok {
		t.Fatalf("local auto-parser chat request should not send tool_choice: %s", string(body))
	}
	messages, _ := payload["messages"].([]interface{})
	if len(messages) == 0 {
		t.Fatalf("chat request missing messages: %s", string(body))
	}
	system, _ := messages[0].(map[string]interface{})
	if system["role"] != "system" {
		t.Fatalf("first chat message role = %v, want system; body=%s", system["role"], string(body))
	}
	content, _ := system["content"].(string)
	if !strings.Contains(content, "qwen3xml") || !strings.Contains(content, "search") {
		t.Fatalf("system prompt missing prompt-based tool schema: %q", content)
	}
}

func TestBuildOpenAIResponsesRequestRemoteEmbeddedParserUsesPromptBasedTools(t *testing.T) {
	client := &Client{
		provider:       config.ProviderOpenAI,
		baseURL:        "https://vllm.example.test/v1",
		openAIAPI:      "responses",
		toolCallParser: ToolCallParserQwen3XML,
	}
	desc := "search docs"
	tool := ToolDef{
		Name:        "search",
		Description: &desc,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`),
	}
	body, err := client.buildOpenAIResponsesRequest(nil, SendOptions{
		SystemPrompt: "You are helpful.",
		Tools:        []ToolDef{tool},
		ToolChoice:   &ToolChoice{Type: "auto"},
	}, "qwen3-coder", 1024, true)
	if err != nil {
		t.Fatalf("buildOpenAIResponsesRequest error: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("request body is not JSON: %v", err)
	}
	if _, ok := payload["tools"]; ok {
		t.Fatalf("remote embedded-parser Responses request should not send structured tools: %s", string(body))
	}
	if _, ok := payload["tool_choice"]; ok {
		t.Fatalf("remote embedded-parser Responses request should not send tool_choice: %s", string(body))
	}
	if _, ok := payload["instructions"]; ok {
		t.Fatalf("remote embedded-parser Responses request should fold instructions into leading input system message: %s", string(body))
	}
	input, _ := payload["input"].([]interface{})
	if len(input) == 0 {
		t.Fatalf("remote embedded-parser Responses request missing input: %s", string(body))
	}
	system, _ := input[0].(map[string]interface{})
	if system["role"] != "system" {
		t.Fatalf("first remote embedded-parser Responses input role = %v, want system; body=%s", system["role"], string(body))
	}
	instructions, _ := system["content"].(string)
	if !strings.Contains(instructions, "qwen3xml") || !strings.Contains(instructions, "search") {
		t.Fatalf("leading input system message missing prompt-based tool schema: %q", instructions)
	}
}

// TestBuildOpenAIResponsesRequestVLLMThinkingSendsNativeTools guards against the
// "thinking-only / no output" regression for vLLM with enable_thinking: when
// thinking is active (via request-level reasoning), the Responses path must send
// native OpenAI tools, NOT prompt-based Qwen3XML instructions. Prompt-based
// tools are invisible to the thinking chat template's tool-calling logic, so the
// model reasons about calling a tool but never emits one — leaving the
func TestDefaultJSONStringRejectsConcatenatedAndNonObjectArgumentsForVLLM(t *testing.T) {
	cases := map[string]string{
		`{"path":"README.md"}`:            `{"path":"README.md"}`,
		" {\"path\":\"README.md\"} \n\t ": `{"path":"README.md"}`,
		`{"a":1}{"b":2}`:                  `{}`,
		`[]`:                              `{}`,
		`"not-object"`:                    `{}`,
		`{bad json`:                       `{}`,
		``:                                `{}`,
	}
	for input, want := range cases {
		if got := defaultJSONString(input); got != want {
			t.Fatalf("defaultJSONString(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestOpenAIResponsesInputSanitizesReplayedToolArgumentsForVLLM(t *testing.T) {
	messages := []types.ConversationMessage{
		{
			Role: types.MessageRoleAssistant,
			Blocks: []types.ContentBlock{{
				Type:      "tool_use",
				ToolUseID: "call_bad",
				ToolName:  "read_file",
				ToolInput: `{"path":"README.md"}{"extra":true}`,
			}},
		},
		{
			Role: types.MessageRoleTool,
			Blocks: []types.ContentBlock{{
				Type:      "tool_result",
				ToolUseID: "call_bad",
				Output:    "ok",
			}},
		},
	}
	input := openAIResponsesInput(messages)
	if len(input) == 0 {
		t.Fatal("openAIResponsesInput returned no input")
	}
	call, ok := input[0]["arguments"].(string)
	if !ok {
		t.Fatalf("first input item = %#v, want function_call arguments", input[0])
	}
	if call != `{}` {
		t.Fatalf("function_call arguments = %q, want sanitized {}", call)
	}
}

func TestPromptBasedToolInstructionsSurviveMalformedToolSchema(t *testing.T) {
	desc := "broken schema should not erase all vLLM prompt tools"
	instructions := promptBasedToolInstructions([]ToolDef{{
		Name:        "broken_tool",
		Description: &desc,
		InputSchema: json.RawMessage(`{"type":"object"}{"extra":true}`),
	}})
	if strings.Contains(instructions, "Tool schemas:\n[]") {
		t.Fatalf("prompt-based tool instructions degraded to empty schema list: %q", instructions)
	}
	if !strings.Contains(instructions, "broken_tool") || !strings.Contains(instructions, `"type": "object"`) {
		t.Fatalf("prompt-based tool instructions missing normalized fallback schema: %q", instructions)
	}
}

// TestClientExplicitOpenAIChatCompletionsOverridesResponsesDefault verifies the behavior
// covered by client explicit open ai chat completions overrides responses default.
func TestClientExplicitOpenAIChatCompletionsOverridesResponsesDefault(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	provider := config.ProviderOpenAI.String()
	model := "gpt-4o"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			OpenAIAPI:       "chat_completions",
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.usesOpenAIResponsesAPI() {
		t.Fatalf("OpenAI API mode = %q, want chat_completions", client.openAIAPI)
	}
}

// TestClientExplicitConfigBaseURLOverridesGlobalOpenAIBaseURLEnv verifies the behavior covered
// by client explicit config base url overrides global open ai base url env.
func TestClientExplicitConfigBaseURLOverridesGlobalOpenAIBaseURLEnv(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "http://localhost:1234/v1")
	provider := "codex"
	model := "gpt-5.5"
	baseURL := CodexBackendBaseURL()
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			BaseURL:         &baseURL,
			Auth:            "oauth",
			OAuthProvider:   "codex",
		},
	}

	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if got := client.BaseURL(); got != CodexBackendBaseURL() {
		t.Fatalf("BaseURL = %q, want configured Codex backend; OPENAI_BASE_URL must not win", got)
	}
	if !client.usesOpenAICodexBackend() {
		t.Fatalf("client should use Codex backend, got baseURL %q", client.BaseURL())
	}
}

// TestClientNamedProviderBaseURLOverridesGlobalOpenAIBaseURLEnv verifies the behavior covered
// by client named provider base url overrides global open ai base url env.
func TestClientNamedProviderBaseURLOverridesGlobalOpenAIBaseURLEnv(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "http://localhost:1234/v1")
	provider := "codex"
	model := "gpt-5.5"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				"codex": {
					Type:          "codex",
					BaseURL:       CodexBackendBaseURL(),
					Auth:          "oauth",
					OAuthProvider: "codex",
				},
			},
		},
	}

	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if got := client.BaseURL(); got != CodexBackendBaseURL() {
		t.Fatalf("BaseURL = %q, want named provider Codex backend; OPENAI_BASE_URL must not win", got)
	}
	if !client.usesOpenAICodexBackend() {
		t.Fatalf("client should use Codex backend, got baseURL %q", client.BaseURL())
	}
}

// TestSharedHTTPClientDoesNotUseWholeRequestTimeout verifies the behavior covered by shared
// http client does not use whole request timeout.
func TestSharedHTTPClientDoesNotUseWholeRequestTimeout(t *testing.T) {
	client := newSharedHTTPClient()
	if client.Timeout != 0 {
		t.Fatalf("shared streaming client timeout = %v, want no whole-request timeout", client.Timeout)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T, want *http.Transport", client.Transport)
	}
	if transport.ResponseHeaderTimeout != 15*time.Minute {
		t.Fatalf("streaming client response-header timeout = %v, want 15m", transport.ResponseHeaderTimeout)
	}
}

// TestSharedHTTPClientIgnoresConfiguredWholeRequestTimeoutForStreaming verifies the behavior
// covered by shared http client ignoring configured whole request timeout.
func TestSharedHTTPClientIgnoresConfiguredWholeRequestTimeoutForStreaming(t *testing.T) {
	client := newSharedHTTPClient(2500 * time.Millisecond)
	if client.Timeout != 0 {
		t.Fatalf("shared streaming client timeout = %v, want no whole-request timeout", client.Timeout)
	}
}

// TestClientCheckHealthUsesProviderModelsEndpoint verifies the behavior covered by client
// check health uses provider models endpoint.
func TestClientCheckHealthUsesProviderModelsEndpoint(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-test")
	var gotPath string
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	if err := client.CheckHealth(context.Background()); err != nil {
		t.Fatalf("CheckHealth error: %v", err)
	}
	if gotPath != "/models" {
		t.Fatalf("health path = %q, want /models", gotPath)
	}
	if gotAuth != "Bearer sk-test" {
		t.Fatalf("Authorization = %q, want Bearer sk-test", gotAuth)
	}
}

func TestClientVLLMSupportUsesOpenAICompatibleChatCompletions(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")

	providerName := "local-vllm"
	model := "Qwen/Qwen2.5-Coder-7B-Instruct"
	var healthAuth string
	var chatAuth string
	var chatRequest map[string]interface{}
	var paths []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/v1/models":
			healthAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"object":"list","data":[{"id":"Qwen/Qwen2.5-Coder-7B-Instruct","object":"model"}]}`))
		case "/v1/chat/completions":
			chatAuth = r.Header.Get("Authorization")
			if err := json.NewDecoder(r.Body).Decode(&chatRequest); err != nil {
				t.Fatalf("decode chat request: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"vllm ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":2}}`))
		default:
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	baseURL := server.URL + "/v1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerName,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				providerName: {
					Type:    "vllm",
					BaseURL: baseURL,
					Auth:    "none",
					Enabled: boolPtr(true),
				},
			},
		},
	}

	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.Provider() != config.ProviderOpenAI {
		t.Fatalf("vLLM client provider = %s, want openai-compatible provider", client.Provider())
	}
	if client.BaseURL() != baseURL {
		t.Fatalf("vLLM client baseURL = %q, want %q", client.BaseURL(), baseURL)
	}
	if client.openAIAPI != "chat_completions" {
		t.Fatalf("vLLM openAIAPI = %q, want chat_completions", client.openAIAPI)
	}
	if client.authMode != "none" {
		t.Fatalf("vLLM auth mode = %q, want none", client.authMode)
	}

	if err := client.CheckHealth(context.Background()); err != nil {
		t.Fatalf("CheckHealth error: %v", err)
	}
	text, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "hello vllm"}}},
	}, SendOptions{MaxTokens: 32})
	if err != nil {
		t.Fatalf("GenerateText error: %v", err)
	}
	if text != "vllm ok" {
		t.Fatalf("GenerateText = %q, want vllm ok", text)
	}
	if strings.Join(paths, ",") != "/v1/models,/v1/chat/completions" {
		t.Fatalf("request paths = %v, want [/v1/models /v1/chat/completions]", paths)
	}
	if healthAuth != "" || chatAuth != "" {
		t.Fatalf("vLLM auth headers = health %q chat %q, want no Authorization for auth none", healthAuth, chatAuth)
	}
	if chatRequest["model"] != model {
		t.Fatalf("chat request model = %v, want %s; request=%v", chatRequest["model"], model, chatRequest)
	}
	if _, ok := chatRequest["stream_options"]; ok {
		t.Fatalf("non-streaming vLLM chat request must not include stream_options: %v", chatRequest)
	}
	if _, ok := chatRequest["prompt_cache_key"]; ok {
		t.Fatalf("vLLM chat request must not include OpenAI prompt_cache_key: %v", chatRequest)
	}
}

func TestClientVLLMQwen3Defaults(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")

	providerName := "local-vllm"
	model := "nvidia/Qwen3.6-35B-A3B-NVFP4"
	baseURL := "http://localhost:8000/v1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerName,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				providerName: {
					Type:    "vllm",
					BaseURL: baseURL,
					Auth:    "none",
					Enabled: boolPtr(true),
				},
			},
		},
	}

	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.openAIAPI != "chat_completions" {
		t.Fatalf("vLLM openAIAPI = %q, want chat_completions", client.openAIAPI)
	}
	if client.authMode != "none" {
		t.Fatalf("vLLM auth mode = %q, want none", client.authMode)
	}
	if client.toolCallParser != ToolCallParserQwen3XML {
		t.Fatalf("vLLM toolCallParser = %q, want qwen3 XML", client.toolCallParser)
	}
	if got := ParseToolCallParserKind("qwen3_xml"); got != ToolCallParserQwen3XML {
		t.Fatalf("ParseToolCallParserKind(qwen3_xml) = %q, want qwen3 XML", got)
	}
	if got := ParseToolCallParserKind("vllm"); got != ToolCallParserQwen3XML {
		t.Fatalf("ParseToolCallParserKind(vllm) = %q, want qwen3 XML", got)
	}
}

func TestClientVLLMQwen3ChatCompletionsToolRequest(t *testing.T) {
	providerName := "local-vllm"
	model := "nvidia/Qwen3.6-35B-A3B-NVFP4"
	baseURL := "http://localhost:8000/v1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerName,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				providerName: {
					Type:    "vllm",
					BaseURL: baseURL,
					Auth:    "none",
					Enabled: boolPtr(true),
					ChatTemplateKwargs: map[string]interface{}{
						"enable_thinking": true,
					},
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}

	desc := "Read a file"
	body, err := client.buildRequest([]types.ConversationMessage{
		types.NewUserText("read README"),
	}, SendOptions{
		Tools: []ToolDef{{
			Name:        "read_file",
			Description: &desc,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
		}},
		ToolChoice:      &ToolChoice{Type: "auto"},
		MaxTokens:       64,
		ReasoningEffort: "medium",
	})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}
	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	if req["model"] != "nvidia/Qwen3.6-35B-A3B-NVFP4" {
		t.Fatalf("model = %v, want nvidia/Qwen3.6-35B-A3B-NVFP4; request=%v", req["model"], req)
	}
	streamOptions, ok := req["stream_options"].(map[string]interface{})
	if !ok || streamOptions["include_usage"] != true {
		t.Fatalf("vLLM request stream_options = %#v, want include_usage=true; request=%v", req["stream_options"], req)
	}
	if _, ok := req["prompt_cache_key"]; ok {
		t.Fatalf("vLLM request must not include prompt_cache_key: %v", req)
	}
	tools, _ := req["tools"].([]interface{})
	if len(tools) == 0 {
		t.Fatalf("qwen3 XML vLLM tool turn must send native OpenAI tools: %v", req)
	}
	encodedTools, _ := json.Marshal(tools)
	if !strings.Contains(string(encodedTools), "read_file") {
		t.Fatalf("native tools missing read_file schema: %s", string(encodedTools))
	}
	if got := req["tool_choice"]; got != "auto" {
		t.Fatalf("tool_choice = %#v, want auto for native vLLM tools: %v", got, req)
	}
	if _, ok := req["reasoning_effort"]; ok {
		t.Fatalf("qwen3 XML vLLM tool turn must suppress request reasoning so tool_calls are emitted: %v", req)
	}
	if _, ok := req["enable_thinking"]; ok {
		t.Fatalf("qwen3 XML vLLM tool turn must not enable top-level thinking: %v", req)
	}
	if _, ok := req["reasoning_parser"]; ok {
		t.Fatalf("reasoning_parser is a vLLM server flag, not a chat request field: %v", req)
	}
	if _, ok := req["tool_call_parser"]; ok {
		t.Fatalf("tool_call_parser is a vLLM server flag, not a chat request field: %v", req)
	}
	kwargs, ok := req["chat_template_kwargs"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected chat_template_kwargs with enable_thinking=false for vLLM tool turn: %v", req)
	}
	if got := kwargs["enable_thinking"]; got != false {
		t.Fatalf("chat_template_kwargs.enable_thinking = %#v, want false: %v", got, req)
	}
	messages, ok := req["messages"].([]interface{})
	if !ok || len(messages) == 0 {
		t.Fatalf("messages = %#v, want user message", req["messages"])
	}
	encodedMessages, _ := json.Marshal(messages)
	if strings.Contains(string(encodedMessages), "<tool_call><function=TOOL_NAME>") || strings.Contains(string(encodedMessages), "qwen3xml") {
		t.Fatalf("native vLLM tool request should not inject prompt XML schema: %s", string(encodedMessages))
	}
}

func TestClientLocalOpenAICompatibleWithToolParserUsesNativeTools(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")

	providerName := "rack-vllm"
	model := "nvidia/Qwen3.6-35B-A3B-NVFP4"
	baseURL := "http://192.168.100.242:8000"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerName,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				providerName: {
					Type:           "openai-compatible",
					BaseURL:        baseURL,
					Auth:           "none",
					ToolCallParser: "qwen3_xml",
					Enabled:        boolPtr(true),
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.toolCallParser != ToolCallParserQwen3XML {
		t.Fatalf("toolCallParser = %q, want qwen3 XML", client.toolCallParser)
	}
	if !client.UsesLocalOpenAICompatibleAPI() {
		t.Fatalf("client should detect RFC1918 vLLM endpoint as local OpenAI-compatible")
	}

	desc := "Read a file"
	body, err := client.buildRequest([]types.ConversationMessage{types.NewUserText("read README.md")}, SendOptions{
		Tools: []ToolDef{{
			Name:        "read_file",
			Description: &desc,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
		}},
		ToolChoice: &ToolChoice{Type: "auto"},
		MaxTokens:  64,
	})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}
	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	tools, _ := req["tools"].([]interface{})
	if len(tools) == 0 {
		t.Fatalf("local vLLM-compatible request with qwen parser must send native tools: %v", req)
	}
	encodedTools, _ := json.Marshal(tools)
	if !strings.Contains(string(encodedTools), "read_file") {
		t.Fatalf("native tools missing read_file schema: %s", string(encodedTools))
	}
	if got := req["tool_choice"]; got != "auto" {
		t.Fatalf("tool_choice = %#v, want auto for native vLLM tools: %v", got, req)
	}
	messages, ok := req["messages"].([]interface{})
	if !ok || len(messages) == 0 {
		t.Fatalf("messages = %#v, want user message", req["messages"])
	}
	encodedMessages, _ := json.Marshal(messages)
	if strings.Contains(string(encodedMessages), "<tool_call><function=TOOL_NAME>") || strings.Contains(string(encodedMessages), "qwen3xml") {
		t.Fatalf("native vLLM-compatible tool request should not inject prompt XML schema: %s", string(encodedMessages))
	}
}

func TestClientVLLMChatCompletionsMergesSystemHistoryIntoLeadingSystem(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")

	providerName := "local-vllm"
	model := "Qwen/Qwen2.5-Coder-7B-Instruct"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerName,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				providerName: {
					Type:    "vllm",
					BaseURL: "http://127.0.0.1:8000",
					Auth:    "none",
					Enabled: boolPtr(true),
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		types.NewUserText("first"),
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{{Type: "text", Text: "done"}}},
		{Role: types.MessageRoleSystem, Blocks: []types.ContentBlock{{Type: "text", Text: "bounded summary for queued turn"}}},
		types.NewUserText("queued follow-up"),
	}, SendOptions{
		SystemPrompt: "base runtime prompt",
		MaxTokens:    64,
	})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}
	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	messages, ok := req["messages"].([]interface{})
	if !ok || len(messages) != 4 {
		t.Fatalf("messages = %#v", req["messages"])
	}
	systemCount := 0
	for i, raw := range messages {
		msg := raw.(map[string]interface{})
		if msg["role"] != "system" {
			continue
		}
		systemCount++
		if i != 0 {
			t.Fatalf("system message at index %d: %#v", i, msg)
		}
		content, _ := msg["content"].(string)
		if !strings.Contains(content, "base runtime prompt") || !strings.Contains(content, "bounded summary for queued turn") {
			t.Fatalf("system content = %q, want runtime prompt plus summary", content)
		}
	}
	if systemCount != 1 {
		t.Fatalf("systemCount = %d, want 1: %#v", systemCount, messages)
	}
}

func TestClientVLLMChatCompletionsAddsSyntheticUserAfterToolContinuation(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")

	providerName := "local-vllm"
	model := "Qwen/Qwen2.5-Coder-7B-Instruct"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerName,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				providerName: {
					Type:    "vllm",
					BaseURL: "http://127.0.0.1:8000",
					Auth:    "none",
					Enabled: boolPtr(true),
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{types.NewToolUseBlock("toolu_1", "read_file", `{"path":"README.md"}`)}},
		types.NewToolResult("toolu_1", "read_file", "file contents", false),
	}, SendOptions{
		SystemPrompt: "base runtime prompt",
		MaxTokens:    64,
	})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}
	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	messages, ok := req["messages"].([]interface{})
	if !ok || len(messages) == 0 {
		t.Fatalf("messages = %#v", req["messages"])
	}
	last, ok := messages[len(messages)-1].(map[string]interface{})
	if !ok || last["role"] != "user" || last["content"] != "Continue." {
		t.Fatalf("last message = %#v, want synthetic user continuation", last)
	}
}
func TestClientVLLMProviderAliases(t *testing.T) {
	provider, named := resolveConfiguredProvider(&config.RuntimeConfig{FeatureConfig: config.RuntimeFeatureConfig{DefaultProvider: ptrString("vllm")}})
	if provider != config.ProviderOpenAI || named != nil {
		t.Fatalf("resolveConfiguredProvider(default vllm) = %s, %v; want openai nil", provider, named)
	}
	provider, ok := providerFromEndpointType("vllm")
	if !ok || provider != config.ProviderOpenAI {
		t.Fatalf("providerFromEndpointType(vllm) = %s, %v; want openai true", provider, ok)
	}
	if got := providerKindFromString("vllm"); got != ProviderOpenAI {
		t.Fatalf("providerKindFromString(vllm) = %v, want ProviderOpenAI", got)
	}
	if got := resolveOpenAIAPI(config.ProviderOpenAI, "http://192.168.100.214:8000", clientAuthSettings{}); got != "chat_completions" {
		t.Fatalf("resolveOpenAIAPI(vllm-like baseURL) = %q, want chat_completions", got)
	}
}

func TestClientVLLMExactEndpointConfiguration(t *testing.T) {
	providerName := "local-vllm"
	model := "Qwen/Qwen2.5-Coder-7B-Instruct"
	baseURL := "http://192.168.100.214:8000"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerName,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				providerName: {
					Type:    "vllm",
					BaseURL: baseURL,
					Auth:    "none",
					Enabled: boolPtr(true),
				},
			},
		},
	}

	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.Provider() != config.ProviderOpenAI {
		t.Fatalf("provider = %s, want openai", client.Provider())
	}
	if client.BaseURL() != baseURL {
		t.Fatalf("baseURL = %q, want %q", client.BaseURL(), baseURL)
	}
	if client.authMode != "none" {
		t.Fatalf("authMode = %q, want none", client.authMode)
	}
	if client.openAIAPI != "chat_completions" {
		t.Fatalf("openAIAPI = %q, want chat_completions", client.openAIAPI)
	}
	if got, want := openAICompatibleModelsEndpoint(client.BaseURL()), "http://192.168.100.214:8000/v1/models"; got != want {
		t.Fatalf("models endpoint = %q, want %q", got, want)
	}
	if got, want := chatCompletionsEndpoint(client.BaseURL()), "http://192.168.100.214:8000/v1/chat/completions"; got != want {
		t.Fatalf("chat completions endpoint = %q, want %q", got, want)
	}
}

func TestFetchProviderModelsForEndpointAcceptsHyphenatedAPIKeyAuth(t *testing.T) {
	var gotPath string
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"data":[{"id":"model-a"}]}`))
	}))
	defer server.Close()

	models, err := FetchProviderModelsForEndpoint(context.Background(), config.ProviderEndpointConfig{
		Type:    "openai-compatible",
		BaseURL: server.URL,
		Auth:    "api-key",
		APIKey:  "sk-live-test",
	}, time.Second)
	if err != nil {
		t.Fatalf("FetchProviderModelsForEndpoint error: %v", err)
	}
	if gotPath != "/models" {
		t.Fatalf("path = %q, want /models", gotPath)
	}
	if gotAuth != "Bearer sk-live-test" {
		t.Fatalf("Authorization = %q, want Bearer sk-live-test", gotAuth)
	}
	if len(models) != 1 || models[0] != "model-a" {
		t.Fatalf("models = %#v, want [model-a]", models)
	}
}

func TestFetchProviderModelsForEndpointCodexDoesNotSendVMLXClientVersion(t *testing.T) {
	var gotPath string
	var gotClientVersion string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotClientVersion = r.URL.Query().Get("client_version")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"data":[{"id":"gpt-5.1-codex"}]}`))
	}))
	defer server.Close()

	models, err := FetchProviderModelsForEndpoint(context.Background(), config.ProviderEndpointConfig{
		Type:          "codex",
		BaseURL:       server.URL,
		Auth:          "oauth",
		OAuthProvider: "codex",
	}, time.Second)
	if err != nil {
		t.Fatalf("FetchProviderModelsForEndpoint error: %v", err)
	}
	if gotPath != "/models" {
		t.Fatalf("path = %q, want /models", gotPath)
	}
	if gotClientVersion != "" {
		t.Fatalf("client_version = %q, want empty for Codex model list", gotClientVersion)
	}
	if len(models) != 1 || models[0] != "gpt-5.1-codex" {
		t.Fatalf("models = %#v, want [gpt-5.1-codex]", models)
	}
}

func TestFetchProviderModelsForEndpointNormalizesChatCompletionsBaseURL(t *testing.T) {
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"data":[{"id":"glm-4.5"}]}`))
	}))
	defer server.Close()

	models, err := FetchProviderModelsForEndpoint(context.Background(), config.ProviderEndpointConfig{
		Type:    "zai",
		BaseURL: server.URL + "/api/paas/v4/chat/completions",
		Auth:    "api-key",
		APIKey:  "sk-live-test",
	}, time.Second)
	if err != nil {
		t.Fatalf("FetchProviderModelsForEndpoint error: %v", err)
	}
	if gotPath != "/api/paas/v4/models" {
		t.Fatalf("path = %q, want /api/paas/v4/models", gotPath)
	}
	if len(models) != 1 || models[0] != "glm-4.5" {
		t.Fatalf("models = %#v, want [glm-4.5]", models)
	}
}

// TestClientCheckHealthUsesCodexChatGPTOAuthTokenWhenOpenAIKeyMissing verifies the behavior
// covered by client check health uses codex chat gpto auth token when open ai key missing.
func TestClientCheckHealthUsesCodexChatGPTOAuthTokenWhenOpenAIKeyMissing(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_AUTH_TOKEN", "")
	t.Setenv("OPENAI_BASE_URL", "")
	codexHome := filepath.Join(t.TempDir(), ".codex")
	t.Setenv("CODEX_HOME", codexHome)
	if err := os.MkdirAll(codexHome, 0o755); err != nil {
		t.Fatal(err)
	}
	token := testJWT(time.Now().Add(time.Hour))
	authJSON := fmt.Sprintf(`{"auth_mode":"chatgpt","tokens":{"access_token":%q,"refresh_token":"refresh"}}`, token)
	if err := os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(authJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()

	provider := config.ProviderOpenAI.String()
	model := "gpt-5.4"
	baseURL := server.URL
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			BaseURL:         &baseURL,
			Auth:            "oauth",
			OAuthProvider:   "codex",
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if err := client.CheckHealth(context.Background()); err != nil {
		t.Fatalf("CheckHealth error: %v", err)
	}
	if gotAuth != "Bearer "+token {
		t.Fatalf("Authorization = %q, want codex OAuth bearer", gotAuth)
	}
}

// TestClientDoesNotSendCodexOAuthToCustomOpenAIBaseURLByDefault verifies the behavior covered
// by client does not send codex o auth to custom open ai base url by default.
func TestClientDoesNotSendCodexOAuthToCustomOpenAIBaseURLByDefault(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_AUTH_TOKEN", "")
	t.Setenv("OPENAI_BASE_URL", "")
	codexHome := filepath.Join(t.TempDir(), ".codex")
	t.Setenv("CODEX_HOME", codexHome)
	if err := os.MkdirAll(codexHome, 0o755); err != nil {
		t.Fatal(err)
	}
	token := testJWT(time.Now().Add(time.Hour))
	if err := os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(fmt.Sprintf(`{"auth_mode":"chatgpt","tokens":{"access_token":%q}}`, token)), 0o600); err != nil {
		t.Fatal(err)
	}
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	if err := client.CheckHealth(context.Background()); err != nil {
		t.Fatalf("CheckHealth error: %v", err)
	}
	if gotAuth != "" {
		t.Fatalf("Authorization = %q, want no automatic OAuth bearer for custom baseURL", gotAuth)
	}
}

// TestClientNamedOpenAIProviderCanRequireOAuthTokenEnv verifies the behavior covered by client
// named open ai provider can require o auth token env.
func TestClientNamedOpenAIProviderCanRequireOAuthTokenEnv(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-should-not-be-used")
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("TASTECODE_TEST_OPENAI_OAUTH", "oauth-from-env")
	providerName := "openai-chatgpt"
	model := "gpt-5.4"
	baseURL := ""
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`))
	}))
	defer server.Close()
	baseURL = server.URL
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerName,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				providerName: {
					Type:          "openai",
					BaseURL:       baseURL,
					OpenAIAPI:     "chat_completions",
					Auth:          "oauth",
					OAuthProvider: "chatgpt",
					OAuthTokenEnv: "TASTECODE_TEST_OPENAI_OAUTH",
					Enabled:       boolPtr(true),
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.Provider() != config.ProviderOpenAI || client.BaseURL() != baseURL {
		t.Fatalf("client provider/baseURL = %s %s", client.Provider(), client.BaseURL())
	}
	text, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "hi"}}},
	}, SendOptions{MaxTokens: 16})
	if err != nil {
		t.Fatalf("GenerateText error: %v", err)
	}
	if text != "ok" {
		t.Fatalf("text = %q, want ok", text)
	}
	if gotAuth != "Bearer oauth-from-env" {
		t.Fatalf("Authorization = %q, want OAuth env bearer", gotAuth)
	}
}

// TestClientChatGPTAliasUsesResponsesAPIWithOAuthBearer verifies the behavior covered by
// client chat gpt alias uses responses api with o auth bearer.
func TestClientChatGPTAliasUsesResponsesAPIWithOAuthBearer(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-should-not-be-used")
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("TASTECODE_TEST_OPENAI_OAUTH", "oauth-from-env")
	providerName := "openai-chatgpt"
	model := "gpt-5.5"
	var gotPath string
	var gotAuth string
	var gotBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"resp_test","object":"response","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`))
	}))
	defer server.Close()

	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerName,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				providerName: {
					Type:          "chatgpt",
					BaseURL:       server.URL + "/v1",
					Auth:          "oauth",
					OAuthProvider: "chatgpt",
					OAuthTokenEnv: "TASTECODE_TEST_OPENAI_OAUTH",
					Enabled:       boolPtr(true),
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	text, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("write a haiku about ai"),
	}, SendOptions{MaxTokens: 16})
	if err != nil {
		t.Fatalf("GenerateText error: %v", err)
	}
	if text != "ok" {
		t.Fatalf("text = %q, want ok", text)
	}
	if gotPath != "/v1/responses" {
		t.Fatalf("request path = %q, want /v1/responses", gotPath)
	}
	if gotAuth != "Bearer oauth-from-env" {
		t.Fatalf("Authorization = %q, want OAuth bearer", gotAuth)
	}
	if gotBody["model"] != "gpt-5.5" || gotBody["max_output_tokens"] != float64(16) || gotBody["store"] != true {
		t.Fatalf("unexpected Responses body: %#v", gotBody)
	}
	if _, ok := gotBody["input"].([]interface{}); !ok {
		t.Fatalf("Responses body should use input array: %#v", gotBody)
	}
	if _, exists := gotBody["messages"]; exists {
		t.Fatalf("Responses body should not use chat messages: %#v", gotBody)
	}
}

// TestClientCodexOAuthRoutesOfficialBaseURLToCodexBackend verifies the behavior covered by
// client codex o auth routes official base url to codex backend.
func TestClientCodexOAuthRoutesOfficialBaseURLToCodexBackend(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-should-not-be-used")
	t.Setenv("OPENAI_BASE_URL", "")
	tokenPath := filepath.Join(t.TempDir(), "auth.json")
	token := testJWT(time.Now().Add(time.Hour))
	if err := os.WriteFile(tokenPath, []byte(fmt.Sprintf(`{"auth_mode":"chatgpt","tokens":{"access_token":%q,"account_id":"acct_test"}}`, token)), 0o600); err != nil {
		t.Fatal(err)
	}
	if accountID := readCodexOAuthAccountIDFile(tokenPath); accountID != "acct_test" {
		t.Fatalf("test auth account id = %q, want acct_test", accountID)
	}

	var gotPath string
	var gotAuth string
	var gotAccount string
	var gotOrigin string
	var gotBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotAccount = r.Header.Get("ChatGPT-Account-Id")
		gotOrigin = r.Header.Get("Origin")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"resp_test","object":"response","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`))
	}))
	defer server.Close()
	oldCodexBaseURL := openAICodexBackendBaseURL
	openAICodexBackendBaseURL = server.URL + "/backend-api/codex"
	t.Cleanup(func() {
		openAICodexBackendBaseURL = oldCodexBaseURL
	})

	provider := "codex"
	model := "gpt-5.5"
	officialOpenAIBaseURL := "https://api.openai.com/v1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			BaseURL:         &officialOpenAIBaseURL,
			Auth:            "oauth",
			OAuthProvider:   "codex",
			OAuthTokenPath:  tokenPath,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.BaseURL() != server.URL+"/backend-api/codex" {
		t.Fatalf("base URL = %q, want Codex backend", client.BaseURL())
	}
	text, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("hello"),
	}, SendOptions{MaxTokens: 16})
	if err != nil {
		t.Fatalf("GenerateText error: %v", err)
	}
	if text != "ok" {
		t.Fatalf("text = %q, want ok", text)
	}
	if gotPath != "/backend-api/codex/responses" {
		t.Fatalf("request path = %q, want Codex backend responses path", gotPath)
	}
	if gotAuth != "Bearer "+token {
		t.Fatalf("Authorization = %q, want Codex OAuth bearer", gotAuth)
	}
	if gotAccount != "acct_test" {
		t.Fatalf("ChatGPT-Account-Id = %q, want acct_test", gotAccount)
	}
	if gotOrigin != "https://chatgpt.com" {
		t.Fatalf("Origin = %q, want chatgpt origin", gotOrigin)
	}
	if gotBody["model"] != "gpt-5.5" {
		t.Fatalf("request body = %#v, want model gpt-5.5", gotBody)
	}
	if gotBody["store"] != false {
		t.Fatalf("Codex backend request store = %#v, want false", gotBody["store"])
	}
	if _, ok := gotBody["max_output_tokens"]; ok {
		t.Fatalf("Codex backend request should omit max_output_tokens: %#v", gotBody)
	}
	if _, ok := gotBody["max_tokens"]; ok {
		t.Fatalf("Codex backend request should omit max_tokens: %#v", gotBody)
	}
	if _, ok := gotBody["temperature"]; ok {
		t.Fatalf("Codex backend request should omit temperature: %#v", gotBody)
	}
}

// TestClientCodexDefaultProviderIgnoresStaleLocalOpenAIBaseURL verifies the behavior covered
// by client codex default provider ignores stale local open ai base url.
func TestClientCodexDefaultProviderIgnoresStaleLocalOpenAIBaseURL(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "http://127.0.0.1:1234/v1")
	oldCodexBaseURL := openAICodexBackendBaseURL
	openAICodexBackendBaseURL = "https://chatgpt.com/backend-api/codex"
	t.Cleanup(func() {
		openAICodexBackendBaseURL = oldCodexBaseURL
	})

	provider := "codex"
	model := "gpt-5.5"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			Auth:            "oauth",
			OAuthProvider:   "codex",
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.BaseURL() != "https://chatgpt.com/backend-api/codex" {
		t.Fatalf("base URL = %q, want Codex backend despite stale local OPENAI_BASE_URL", client.BaseURL())
	}
}

// TestClientSendMessageDisplaysResponsesAPIStreamingTextAndToolCalls verifies the behavior
// covered by client send message displays responses api streaming text and tool calls.

// TestClientSendMessageCodexFirstByteWatchdogDoesNotCancelActiveStream verifies that the
// Codex no-response watchdog only covers the pre-stream phase. Once the first response byte
// arrives, a long-running assistant stream must not later fail with context deadline exceeded.
func TestClientSendMessageCodexFirstByteWatchdogDoesNotCancelActiveStream(t *testing.T) {
	oldCodexBackendBaseURL := openAICodexBackendBaseURL
	oldTimeout := getCodexNoResponseTimeout()
	oldMaxRetries := getCodexNoResponseMaxRetries()
	oldBackoff := getCodexNoResponseRetryBackoff()
	defer func() {
		openAICodexBackendBaseURL = oldCodexBackendBaseURL
		setCodexNoResponseTimeout(oldTimeout)
		setCodexNoResponseMaxRetries(oldMaxRetries)
		setCodexNoResponseRetryBackoff(oldBackoff)
	}()

	setCodexNoResponseTimeout(50 * time.Millisecond)
	setCodexNoResponseMaxRetries(0)
	setCodexNoResponseRetryBackoff(0)

	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("streaming not supported")
		}
		fmt.Fprint(w, "event: response.output_text.delta\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"first \"}\n\n")
		flusher.Flush()

		// This delay exceeds the first-byte watchdog. The watchdog should already be stopped,
		// so the second delta should still reach the caller instead of surfacing as an error.
		time.Sleep(3 * getCodexNoResponseTimeout())
		fmt.Fprint(w, "event: response.output_text.delta\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"second\"}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
	defer server.Close()

	openAICodexBackendBaseURL = server.URL + "/v1"
	client := &Client{
		httpClient: newSharedHTTPClient(),
		provider:   config.ProviderOpenAI,
		baseURL:    openAICodexBackendBaseURL,
		openAIAPI:  "responses",
		model:      "gpt-5.5",
	}
	if !client.usesOpenAICodexBackend() {
		t.Fatalf("test client should use Codex backend for %q", client.baseURL)
	}

	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("stream slowly"),
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var text strings.Builder
	for evt := range eventsCh {
		switch evt.Type {
		case types.EventTextDelta:
			text.WriteString(evt.TextDelta)
		case "error":
			t.Fatalf("unexpected error event after stream started: %s", evt.TextDelta)
		}
	}
	if gotPath != "/v1/responses" {
		t.Fatalf("request path = %q, want /v1/responses", gotPath)
	}
	if text.String() != "first second" {
		t.Fatalf("text = %q, want first second", text.String())
	}
}

func TestClientSendMessageDisplaysResponsesAPIStreamingTextAndToolCalls(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")
	model := "gpt-5.5"
	provider := config.ProviderOpenAI.String()
	apiMode := "responses"
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.output_text.delta\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"Working\"}\n\n")
		fmt.Fprint(w, "event: response.function_call_arguments.done\n")
		fmt.Fprint(w, "data: {\"type\":\"response.function_call_arguments.done\",\"output_index\":1,\"call_id\":\"call_read\",\"name\":\"read_file\",\"arguments\":\"{\\\"path\\\":\\\"README.md\\\"}\"}\n\n")
		fmt.Fprint(w, "event: response.completed\n")
		fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":7,\"input_tokens_details\":{\"cached_tokens\":5},\"output_tokens\":3,\"total_tokens\":10}}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			BaseURL:         ptrString(server.URL + "/v1"),
			OpenAIAPI:       apiMode,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	desc := "Read a file"
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("read README"),
	}, SendOptions{Tools: []ToolDef{{Name: "read_file", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`)}}})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	var text strings.Builder
	var toolUse *types.AssistantEvent
	var usage *types.TokenUsage
	for evt := range eventsCh {
		switch evt.Type {
		case types.EventTextDelta:
			text.WriteString(evt.TextDelta)
		case types.EventToolUse:
			copyEvt := evt
			toolUse = &copyEvt
		case types.EventUsage:
			usage = evt.Usage
		case "error":
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
	}
	if gotPath != "/v1/responses" {
		t.Fatalf("request path = %q, want /v1/responses", gotPath)
	}
	if text.String() != "Working" {
		t.Fatalf("text = %q, want Working", text.String())
	}
	if toolUse == nil || toolUse.ToolUseID != "call_read" || toolUse.ToolName != "read_file" || toolUse.ToolInput != `{"path":"README.md"}` {
		t.Fatalf("tool use = %#v, want read_file call", toolUse)
	}
	if usage == nil || usage.InputTokens != 2 || usage.CacheReadInput != 5 || usage.OutputTokens != 3 || usage.TotalTokens != 10 {
		t.Fatalf("usage = %#v, want input=2 cache_read=5 output=3 total=10", usage)
	}
}

// TestClientSendMessageResponsesAPILargeStreamingToolArguments verifies the behavior covered
// by client send message responses api large streaming tool arguments.
func TestClientSendMessageResponsesAPILargeStreamingToolArguments(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")
	model := "gpt-5.5"
	provider := config.ProviderOpenAI.String()
	apiMode := "responses"
	largePayload := strings.Repeat("x", 1024*1024+4096)
	arguments := fmt.Sprintf(`{"payload":%q}`, largePayload)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.function_call_arguments.done\n")
		frame, err := json.Marshal(map[string]interface{}{
			"type":         "response.function_call_arguments.done",
			"output_index": 0,
			"call_id":      "call_large",
			"name":         "bash",
			"arguments":    arguments,
		})
		if err != nil {
			t.Fatalf("marshal frame: %v", err)
		}
		fmt.Fprintf(w, "data: %s\n\n", frame)
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			BaseURL:         ptrString(server.URL + "/v1"),
			OpenAIAPI:       apiMode,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	desc := "Run a command"
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("run large tool"),
	}, SendOptions{Tools: []ToolDef{{Name: "bash", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"payload":{"type":"string"}}}`)}}})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var toolUse *types.AssistantEvent
	for evt := range eventsCh {
		switch evt.Type {
		case types.EventToolUse:
			copyEvt := evt
			toolUse = &copyEvt
		case "error":
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
	}
	if toolUse == nil {
		t.Fatal("expected tool_use event")
	}
	if toolUse.ToolUseID != "call_large" || toolUse.ToolName != "bash" {
		t.Fatalf("tool use identity = %#v, want call_large/bash", toolUse)
	}
	if toolUse.ToolInput != arguments {
		t.Fatalf("tool input length = %d, want %d", len(toolUse.ToolInput), len(arguments))
	}
}

// TestClientSendMessageAnthropicLargeInputJSONDelta verifies the behavior covered by client
// send message anthropic large input json delta.
func TestClientSendMessageAnthropicLargeInputJSONDelta(t *testing.T) {
	largePayload := strings.Repeat("y", 1024*1024+4096)
	arguments := fmt.Sprintf(`{"payload":%q}`, largePayload)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"type":"message_start","usage":{"input_tokens":1,"output_tokens":0}}`+"\n\n")
		fmt.Fprint(w, `data: {"type":"content_block_start","content_block":{"type":"tool_use","id":"tool_large","name":"bash","input":{}}}`+"\n\n")
		frame, err := json.Marshal(map[string]interface{}{
			"type":  "content_block_delta",
			"index": 0,
			"delta": map[string]interface{}{
				"type":         "input_json_delta",
				"partial_json": arguments,
			},
		})
		if err != nil {
			t.Fatalf("marshal frame: %v", err)
		}
		fmt.Fprintf(w, "data: %s\n\n", frame)
		fmt.Fprint(w, `data: {"type":"content_block_stop","index":0}`+"\n\n")
		fmt.Fprint(w, `data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":1}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderAnthropic, server.URL)
	desc := "Run a command"
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("run large tool"),
	}, SendOptions{Tools: []ToolDef{{Name: "bash", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"payload":{"type":"string"}}}`)}}})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var toolUse *types.AssistantEvent
	for evt := range eventsCh {
		switch evt.Type {
		case types.EventToolUse:
			copyEvt := evt
			toolUse = &copyEvt
		case "error":
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
	}
	if toolUse == nil {
		t.Fatal("expected tool_use event")
	}
	if toolUse.ToolUseID != "tool_large" || toolUse.ToolName != "bash" {
		t.Fatalf("tool use identity = %#v, want tool_large/bash", toolUse)
	}
	if toolUse.ToolInput != arguments {
		t.Fatalf("tool input length = %d, want %d", len(toolUse.ToolInput), len(arguments))
	}
}

// TestClientSendMessageResponsesAPIOutputTextDoneEmitsShortText verifies the behavior covered
// by client send message responses api output text done emits short text.
func TestClientSendMessageResponsesAPIOutputTextDoneEmitsShortText(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")
	model := "gpt-5.5"
	provider := config.ProviderOpenAI.String()
	apiMode := "responses"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.output_text.done\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.done\",\"text\":\"ok\"}\n\n")
		fmt.Fprint(w, "event: response.completed\n")
		fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":3,\"output_tokens\":1,\"total_tokens\":4}}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			BaseURL:         ptrString(server.URL + "/v1"),
			OpenAIAPI:       apiMode,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("reply briefly"),
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	var text strings.Builder
	for evt := range eventsCh {
		if evt.Type == types.EventTextDelta {
			text.WriteString(evt.TextDelta)
		}
		if evt.Type == "error" {
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
	}
	if text.String() != "ok" {
		t.Fatalf("text = %q, want ok", text.String())
	}
}

// TestClientSendMessageResponsesAPIOutputTextDoneDoesNotDuplicateDelta verifies the behavior
// covered by client send message responses api output text done does not duplicate delta.
func TestClientSendMessageResponsesAPIOutputTextDoneDoesNotDuplicateDelta(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")
	model := "gpt-5.5"
	provider := config.ProviderOpenAI.String()
	apiMode := "responses"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.output_text.delta\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n")
		fmt.Fprint(w, "event: response.output_text.done\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.done\",\"text\":\"ok\"}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			BaseURL:         ptrString(server.URL + "/v1"),
			OpenAIAPI:       apiMode,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("reply briefly"),
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	var text strings.Builder
	for evt := range eventsCh {
		if evt.Type == types.EventTextDelta {
			text.WriteString(evt.TextDelta)
		}
		if evt.Type == "error" {
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
	}
	if text.String() != "ok" {
		t.Fatalf("text = %q, want one ok", text.String())
	}
}

// TestClientSendMessageResponsesAPIStreamsRefusal verifies the behavior covered by client send
// message responses api streams refusal.
func TestClientSendMessageResponsesAPIStreamsRefusal(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")
	model := "gpt-5.5"
	provider := config.ProviderOpenAI.String()
	apiMode := "responses"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.refusal.delta\n")
		fmt.Fprint(w, "data: {\"type\":\"response.refusal.delta\",\"delta\":\"I can't\"}\n\n")
		fmt.Fprint(w, "event: response.refusal.done\n")
		fmt.Fprint(w, "data: {\"type\":\"response.refusal.done\",\"refusal\":\"I can't help with that.\"}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			BaseURL:         ptrString(server.URL + "/v1"),
			OpenAIAPI:       apiMode,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("reply briefly"),
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	var text strings.Builder
	for evt := range eventsCh {
		if evt.Type == types.EventTextDelta {
			text.WriteString(evt.TextDelta)
		}
		if evt.Type == "error" {
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
	}
	if text.String() != "I can't help with that." {
		t.Fatalf("text = %q, want refusal", text.String())
	}
}

// TestClientSendMessageResponsesAPIStreamsReasoningSummary verifies the behavior covered by
// client send message responses api streams reasoning summary.
func TestClientSendMessageResponsesAPIStreamsReasoningSummary(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")
	model := "gpt-5.5"
	provider := config.ProviderOpenAI.String()
	apiMode := "responses"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.reasoning_summary_text.delta\n")
		fmt.Fprint(w, "data: {\"type\":\"response.reasoning_summary_text.delta\",\"delta\":\"Checking constraints.\"}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			BaseURL:         ptrString(server.URL + "/v1"),
			OpenAIAPI:       apiMode,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("reply briefly"),
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	var reasoning strings.Builder
	for evt := range eventsCh {
		if evt.Type == types.EventReasoningDelta {
			reasoning.WriteString(evt.TextDelta)
		}
		if evt.Type == "error" {
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
	}
	if reasoning.String() != "Checking constraints." {
		t.Fatalf("reasoning = %q, want summary delta", reasoning.String())
	}
}

// TestClientSendMessageResponsesAPIIncompleteReturnsError verifies the behavior covered by
// client send message responses api incomplete returns error.
func TestClientSendMessageResponsesAPIIncompleteReturnsError(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")
	model := "gpt-5.5"
	provider := config.ProviderOpenAI.String()
	apiMode := "responses"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.incomplete\n")
		fmt.Fprint(w, "data: {\"type\":\"response.incomplete\",\"response\":{\"status\":\"incomplete\",\"incomplete_details\":{\"reason\":\"max_output_tokens\"}}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			BaseURL:         ptrString(server.URL + "/v1"),
			OpenAIAPI:       apiMode,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("reply briefly"),
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	var gotErr string
	for evt := range eventsCh {
		if evt.Type == "error" {
			gotErr = evt.TextDelta
		}
	}
	if !strings.Contains(gotErr, "response incomplete: max_output_tokens") {
		t.Fatalf("error = %q, want incomplete reason", gotErr)
	}
}

// TestTextFromOpenAIResponsesResponseRefusal verifies the behavior covered by text from open
// ai responses response refusal.
func TestTextFromOpenAIResponsesResponseRefusal(t *testing.T) {
	text, err := textFromOpenAIResponsesResponse([]byte(`{
		"output":[{"type":"message","content":[{"type":"refusal","refusal":"I can't help with that."}]}]
	}`))
	if err != nil {
		t.Fatalf("textFromOpenAIResponsesResponse error: %v", err)
	}
	if text != "I can't help with that." {
		t.Fatalf("text = %q, want refusal", text)
	}
}

// TestBuildOpenAIResponsesRequestUsesCreateResponseShape verifies the behavior covered by
// build open ai responses request uses create response shape.
func TestBuildOpenAIResponsesRequestUsesCreateResponseShape(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4.1")
	temp := 0.2
	desc := "Get current weather"
	opts := SendOptions{
		SystemPrompt: "You are helpful.",
		MaxTokens:    64,
		Temperature:  &temp,
		ToolChoice:   &ToolChoice{Type: "auto"},
		Tools: []ToolDef{{
			Name:        "get_current_weather",
			Description: &desc,
			InputSchema: json.RawMessage(`{
				"type":"object",
				"properties":{
					"location":{"type":"string"},
					"unit":{"type":"string","enum":["celsius","fahrenheit"]}
				},
				"required":["location","unit"],
				"additionalProperties":false
			}`),
		}},
	}

	body, err := client.buildOpenAIResponsesRequest([]types.ConversationMessage{
		types.NewUserText("What is the weather like in Boston today?"),
	}, opts, "gpt-4.1", 64, true)
	if err != nil {
		t.Fatalf("buildOpenAIResponsesRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}
	if req["model"] != "gpt-4.1" || req["max_output_tokens"] != float64(64) || req["stream"] != true || req["store"] != true {
		t.Fatalf("unexpected create response body: %#v", req)
	}
	if req["instructions"] != "You are helpful." || req["temperature"] != temp || req["tool_choice"] != "auto" {
		t.Fatalf("unexpected optional fields in body: %#v", req)
	}
	if key, ok := req["prompt_cache_key"].(string); !ok || key == "" {
		t.Fatalf("prompt_cache_key = %#v, want non-empty string", req["prompt_cache_key"])
	}
	if _, ok := req["input"].([]interface{}); !ok {
		t.Fatalf("input = %#v, want Responses input array", req["input"])
	}
	tools := req["tools"].([]interface{})
	tool := tools[0].(map[string]interface{})
	if tool["type"] != "function" || tool["name"] != "get_current_weather" || tool["strict"] != true {
		t.Fatalf("unexpected Responses function tool shape: %#v", tool)
	}
	params := tool["parameters"].(map[string]interface{})
	requireStringSet(t, params["required"], []string{"location", "unit"})
	if params["additionalProperties"] != false {
		t.Fatalf("parameters.additionalProperties = %v, want false", params["additionalProperties"])
	}
}

// TestBuildOpenAIResponsesPromptCacheKeyIgnoresNewestUserInput verifies the behavior covered
// by build open ai responses prompt cache key ignores newest user input.
func TestBuildOpenAIResponsesPromptCacheKeyIgnoresNewestUserInput(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4.1")
	opts := SendOptions{
		SystemPrompt: "stable instructions\n" + systemPromptDynamicBoundary + "\nbranch status changes often",
		MaxTokens:    64,
	}

	firstBody, err := client.buildOpenAIResponsesRequest([]types.ConversationMessage{
		types.NewUserText("first user request"),
	}, opts, "gpt-4.1", 64, true)
	if err != nil {
		t.Fatalf("buildOpenAIResponsesRequest first error: %v", err)
	}
	secondBody, err := client.buildOpenAIResponsesRequest([]types.ConversationMessage{
		types.NewUserText("second user request"),
	}, opts, "gpt-4.1", 64, true)
	if err != nil {
		t.Fatalf("buildOpenAIResponsesRequest second error: %v", err)
	}

	first := map[string]interface{}{}
	second := map[string]interface{}{}
	if err := json.Unmarshal(firstBody, &first); err != nil {
		t.Fatalf("failed to unmarshal first request: %v", err)
	}
	if err := json.Unmarshal(secondBody, &second); err != nil {
		t.Fatalf("failed to unmarshal second request: %v", err)
	}
	if first["prompt_cache_key"] == "" || first["prompt_cache_key"] != second["prompt_cache_key"] {
		t.Fatalf("prompt_cache_key changed with newest user input: first=%#v second=%#v", first["prompt_cache_key"], second["prompt_cache_key"])
	}

	changedDynamicOpts := opts
	changedDynamicOpts.SystemPrompt = "stable instructions\n" + systemPromptDynamicBoundary + "\ndifferent volatile task context"
	dynamicBody, err := client.buildOpenAIResponsesRequest([]types.ConversationMessage{
		types.NewUserText("second user request"),
	}, changedDynamicOpts, "gpt-4.1", 64, true)
	if err != nil {
		t.Fatalf("buildOpenAIResponsesRequest dynamic error: %v", err)
	}
	dynamic := map[string]interface{}{}
	if err := json.Unmarshal(dynamicBody, &dynamic); err != nil {
		t.Fatalf("failed to unmarshal dynamic request: %v", err)
	}
	if first["prompt_cache_key"] != dynamic["prompt_cache_key"] {
		t.Fatalf("prompt_cache_key changed with dynamic suffix: first=%#v dynamic=%#v", first["prompt_cache_key"], dynamic["prompt_cache_key"])
	}

	changedStableOpts := opts
	changedStableOpts.SystemPrompt = "different stable instructions\n" + systemPromptDynamicBoundary + "\nbranch status changes often"
	thirdBody, err := client.buildOpenAIResponsesRequest([]types.ConversationMessage{
		types.NewUserText("second user request"),
	}, changedStableOpts, "gpt-4.1", 64, true)
	if err != nil {
		t.Fatalf("buildOpenAIResponsesRequest third error: %v", err)
	}
	third := map[string]interface{}{}
	if err := json.Unmarshal(thirdBody, &third); err != nil {
		t.Fatalf("failed to unmarshal third request: %v", err)
	}
	if first["prompt_cache_key"] == third["prompt_cache_key"] {
		t.Fatalf("prompt_cache_key did not change with stable prefix: key=%#v", first["prompt_cache_key"])
	}
}

// TestBuildOpenAIResponsesRequestIncludesReasoningEffort verifies the behavior covered by
// build open ai responses request includes reasoning effort.
func TestBuildOpenAIResponsesRequestIncludesReasoningEffort(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-5.5")
	body, err := client.buildOpenAIResponsesRequest([]types.ConversationMessage{
		types.NewUserText("Solve carefully."),
	}, SendOptions{MaxTokens: 64, ReasoningEffort: "high"}, "gpt-5.5", 64, true)
	if err != nil {
		t.Fatalf("buildOpenAIResponsesRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}
	reasoning, ok := req["reasoning"].(map[string]interface{})
	if !ok {
		t.Fatalf("reasoning = %#v, want object", req["reasoning"])
	}
	if reasoning["effort"] != "high" {
		t.Fatalf("reasoning.effort = %#v, want high", reasoning["effort"])
	}
}

// TestBuildOpenAIResponsesRequestIncludesImageVideoAndFileInputs verifies the behavior covered by
// build open ai responses request includes image, video, and file inputs.
func TestBuildOpenAIResponsesRequestIncludesImageVideoAndFileInputs(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4.1")
	imagePath := writeTempAttachment(t, "screen.png", []byte("pngdata"))
	videoPath := writeTempAttachment(t, "demo.webm", []byte("webmdata"))
	filePath := writeTempAttachment(t, "notes.txt", []byte("hello file"))

	body, err := client.buildOpenAIResponsesRequest([]types.ConversationMessage{
		types.NewUserText("Review these\n\nAttached image: " + imagePath + "\nAttached video: " + videoPath + "\nAttached file: " + filePath),
	}, SendOptions{MaxTokens: 64}, "gpt-4.1", 64, true)
	if err != nil {
		t.Fatalf("buildOpenAIResponsesRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}
	input := req["input"].([]interface{})
	content := input[0].(map[string]interface{})["content"].([]interface{})
	if len(content) != 4 {
		t.Fatalf("content len = %d, want text + image + video + file: %#v", len(content), content)
	}
	if content[0].(map[string]interface{})["type"] != "input_text" {
		t.Fatalf("text content = %#v", content[0])
	}
	if got := content[1].(map[string]interface{})["type"]; got != "input_image" {
		t.Fatalf("second content type = %v, want input_image", got)
	}
	video := content[2].(map[string]interface{})
	if video["type"] != "input_video" {
		t.Fatalf("third content type = %v, want input_video", video["type"])
	}
	if !strings.HasPrefix(video["video_url"].(string), "data:video/webm") {
		t.Fatalf("video_url = %q", video["video_url"])
	}
	file := content[3].(map[string]interface{})
	if file["type"] != "input_file" || file["filename"] != "notes.txt" {
		t.Fatalf("file content = %#v", file)
	}
	if !strings.HasPrefix(file["file_data"].(string), "data:text/plain") {
		t.Fatalf("file_data = %q", file["file_data"])
	}
}

// TestBuildOpenAIResponsesRequestReplaysFunctionCallWithCallIDOnly verifies the behavior
// covered by build open ai responses request replays function call with call id only.
func TestBuildOpenAIResponsesRequestReplaysFunctionCallWithCallIDOnly(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4.1")
	body, err := client.buildOpenAIResponsesRequest([]types.ConversationMessage{
		types.NewUserText("Run ls"),
		types.NewAssistant([]types.ContentBlock{
			types.NewToolUseBlock("call_MAu7EurXbjyHjAD5podUo80v", "bash", `{"command":"ls"}`),
		}),
		types.NewToolResult("call_MAu7EurXbjyHjAD5podUo80v", "bash", "file1\nfile2", false),
	}, SendOptions{MaxTokens: 64}, "gpt-4.1", 64, true)
	if err != nil {
		t.Fatalf("buildOpenAIResponsesRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}
	input := req["input"].([]interface{})
	functionCall := input[1].(map[string]interface{})
	if functionCall["type"] != "function_call" || functionCall["call_id"] != "call_MAu7EurXbjyHjAD5podUo80v" {
		t.Fatalf("unexpected function call input: %#v", functionCall)
	}
	if _, ok := functionCall["id"]; ok {
		t.Fatalf("Responses function_call replay must omit id unless an fc_ item id is available: %#v", functionCall)
	}
	output := input[2].(map[string]interface{})
	if output["type"] != "function_call_output" || output["call_id"] != "call_MAu7EurXbjyHjAD5podUo80v" {
		t.Fatalf("unexpected function call output: %#v", output)
	}
}

// TestBuildOpenAIResponsesRequestDropsFunctionCallsWithoutOutputs verifies the behavior
// covered by build open ai responses request drops function calls without outputs.
func TestBuildOpenAIResponsesRequestDropsFunctionCallsWithoutOutputs(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4.1")
	body, err := client.buildOpenAIResponsesRequest([]types.ConversationMessage{
		types.NewUserText("Run search"),
		types.NewAssistant([]types.ContentBlock{
			types.NewTextBlock("I will search."),
			types.NewToolUseBlock("call_missing", "bash", `{"command":"rg bug"}`),
		}),
		types.NewUserText("start a fresh question"),
	}, SendOptions{MaxTokens: 64}, "gpt-4.1", 64, true)
	if err != nil {
		t.Fatalf("buildOpenAIResponsesRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}
	input := req["input"].([]interface{})
	for _, raw := range input {
		item := raw.(map[string]interface{})
		if item["type"] == "function_call" || item["type"] == "function_call_output" {
			t.Fatalf("unpaired function call item should be dropped: %#v", input)
		}
	}
	if len(input) != 3 {
		t.Fatalf("input len = %d, want user + assistant text + user: %#v", len(input), input)
	}
}

// TestOpenAIResponsesToolsRequireAllPropertiesForStrictSchemas verifies the behavior covered
// by open ai responses tools require all properties for strict schemas.
func TestOpenAIResponsesToolsRequireAllPropertiesForStrictSchemas(t *testing.T) {
	desc := "Execute a shell command"
	tools := openAIResponsesTools([]ToolDef{{
		Name:        "bash",
		Description: &desc,
		InputSchema: json.RawMessage(`{
			"type":"object",
			"required":["command"],
			"properties":{
				"command":{"type":"string"},
				"timeout":{"type":"integer","minimum":1},
				"filesystemMode":{"type":"string","enum":["off","workspace-only","allow-list"]},
				"allowedMounts":{"type":"array","items":{"type":"string"}}
			},
			"additionalProperties":false
		}`),
	}})
	if len(tools) != 1 {
		t.Fatalf("tools len = %d, want 1", len(tools))
	}
	params := tools[0]["parameters"].(map[string]interface{})
	requireStringSet(t, params["required"], []string{"allowedMounts", "command", "filesystemMode", "timeout"})
	if params["additionalProperties"] != false {
		t.Fatalf("additionalProperties = %v, want false", params["additionalProperties"])
	}

	props := params["properties"].(map[string]interface{})
	command := props["command"].(map[string]interface{})
	if command["type"] != "string" {
		t.Fatalf("required command type = %v, want string", command["type"])
	}
	timeout := props["timeout"].(map[string]interface{})
	if !schemaTypeContains(timeout, "integer") || !schemaTypeContains(timeout, "null") {
		t.Fatalf("optional timeout type = %v, want integer|null", timeout["type"])
	}
	allowedMounts := props["allowedMounts"].(map[string]interface{})
	if !schemaTypeContains(allowedMounts, "array") || schemaTypeContains(allowedMounts, "null") {
		t.Fatalf("optional allowedMounts type = %v, want array without null", allowedMounts["type"])
	}
	filesystemMode := props["filesystemMode"].(map[string]interface{})
	if !schemaTypeContains(filesystemMode, "string") || !schemaTypeContains(filesystemMode, "null") {
		t.Fatalf("optional filesystemMode type = %v, want string|null", filesystemMode["type"])
	}
	if !enumContainsNull(filesystemMode["enum"]) {
		t.Fatalf("optional filesystemMode enum = %v, want null allowed", filesystemMode["enum"])
	}
}

// TestOpenAIResponsesToolsStripUnsupportedFormatKeyword verifies the behavior covered by open
// ai responses tools strip unsupported format keyword.
func TestOpenAIResponsesToolsStripUnsupportedFormatKeyword(t *testing.T) {
	desc := "Fetch a URL"
	tools := openAIResponsesTools([]ToolDef{{
		Name:        "web_fetch",
		Description: &desc,
		InputSchema: json.RawMessage(`{
			"type":"object",
			"required":["url","prompt"],
			"properties":{
				"url":{"type":"string","format":"uri"},
				"prompt":{"type":"string"}
			},
			"additionalProperties":false
		}`),
	}})
	params := tools[0]["parameters"].(map[string]interface{})
	props := params["properties"].(map[string]interface{})
	urlSchema := props["url"].(map[string]interface{})
	if _, ok := urlSchema["format"]; ok {
		t.Fatalf("Responses tool schema must not include unsupported format keyword: %v", urlSchema)
	}
	requireStringSet(t, params["required"], []string{"prompt", "url"})
}

// TestClientCheckHealthReportsHTTPFailure verifies the behavior covered by client check health
// reports http failure.
func TestClientCheckHealthReportsHTTPFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad auth", http.StatusUnauthorized)
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	err := client.CheckHealth(context.Background())
	if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("CheckHealth error = %v, want HTTP 401", err)
	}
}

// TestClientSendMessageInvalidModelShowsProviderModelList verifies the behavior covered by
// client send message invalid model shows provider model list.
func TestClientSendMessageInvalidModelShowsProviderModelList(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-test")
	var sawModelsRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":{"message":"The model bad-model does not exist or you do not have access to it.","code":"model_not_found","param":"model"}}`))
		case "/v1/models":
			sawModelsRequest = true
			if got := r.Header.Get("Authorization"); got != "Bearer sk-test" {
				t.Fatalf("models Authorization = %q, want bearer", got)
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"data":[{"id":"gpt-5.5"},{"id":"gpt-5.4"},{"id":"gpt-4.1-mini"}]}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := newTestClientWithModel(t, config.ProviderOpenAI, server.URL+"/v1", "bad-model")
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		types.NewUserText("hello"),
	}, SendOptions{MaxTokens: 16})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	var errText string
	for event := range eventsCh {
		if event.Type == "error" {
			errText = event.TextDelta
		}
	}
	if !sawModelsRequest {
		t.Fatalf("expected client to fetch provider model list")
	}
	for _, want := range []string{`Model "bad-model" is not available`, "Available models", "gpt-5.5", "gpt-5.4", "gpt-4.1-mini", "--model"} {
		if !strings.Contains(errText, want) {
			t.Fatalf("error text missing %q:\n%s", want, errText)
		}
	}
	if strings.Contains(errText, "HTTP 404") {
		t.Fatalf("expected model guidance instead of raw HTTP error:\n%s", errText)
	}
}

// TestClientGenerateTextInvalidModelShowsProviderModelList verifies the behavior covered by
// client generate text invalid model shows provider model list.
func TestClientGenerateTextInvalidModelShowsProviderModelList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"error":{"message":"unknown model local-bad","code":"invalid_model"}}`))
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"models":["local-good","local-fast"]}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := newTestClientWithModel(t, config.ProviderOpenAI, server.URL+"/v1", "local-bad")
	_, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("hello"),
	}, SendOptions{MaxTokens: 16})
	if err == nil {
		t.Fatal("GenerateText error = nil, want model guidance")
	}
	for _, want := range []string{`Model "local-bad" is not available`, "local-good", "local-fast"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error missing %q:\n%s", want, err.Error())
		}
	}
}

// TestEstimateTokens verifies the behavior covered by estimate tokens.
func TestEstimateTokens(t *testing.T) {
	client := newTestClient(t, config.ProviderAnthropic, "")

	messages := []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello world"}}},
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{{Type: "text", Text: "Hi there!"}}},
	}

	tokens := client.EstimateTokens(messages)
	if tokens <= 0 {
		t.Errorf("estimated tokens = %d, want > 0", tokens)
	}

	// Rough check: "Hello world" is ~3 tokens, "Hi there!" is ~2 tokens + role overheads
	expectedMin := (len("Hello world")/4 + 3) + (len("Hi there!")/4 + 3)
	if tokens < expectedMin {
		t.Errorf("estimated tokens = %d, want at least %d", tokens, expectedMin)
	}
}

// TestBuildRequestAnthropic verifies the behavior covered by build request anthropic.
func TestBuildRequestAnthropic(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderAnthropic, "", "claude-sonnet-4-20250514")

	opts := SendOptions{
		SystemPrompt: "You are helpful.",
		MaxTokens:    1024,
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}

	if req["model"] != "claude-sonnet-4-20250514" {
		t.Errorf("model = %v, want claude-sonnet-4-20250514", req["model"])
	}

	if req["max_tokens"].(float64) != 1024 {
		t.Errorf("max_tokens = %v, want 1024", req["max_tokens"])
	}

	if !req["stream"].(bool) {
		t.Error("stream should be true")
	}

	if req["system"] != "You are helpful." {
		t.Errorf("system prompt = %v, want 'You are helpful.'", req["system"])
	}

	messages := req["messages"].([]interface{})
	if len(messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(messages))
	}

	msg := messages[0].(map[string]interface{})
	if msg["role"] != "user" {
		t.Errorf("message role = %v, want user", msg["role"])
	}
}

// TestBuildRequestOpenAI verifies the behavior covered by build request open ai.
func TestBuildRequestOpenAI(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")

	opts := SendOptions{
		SystemPrompt: "You are helpful.",
		MaxTokens:    512,
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	json.Unmarshal(body, &req)

	messages := req["messages"].([]interface{})
	if len(messages) != 2 {
		t.Fatalf("expected 2 messages (system + user), got %d", len(messages))
	}

	sysMsg := messages[0].(map[string]interface{})
	if sysMsg["role"] != "system" {
		t.Errorf("system message role = %v, want system", sysMsg["role"])
	}

	userMsg := messages[1].(map[string]interface{})
	if userMsg["role"] != "user" {
		t.Errorf("user message role = %v, want user", userMsg["role"])
	}
	if userMsg["content"] != "Hello" {
		t.Errorf("user message content = %v, want Hello", userMsg["content"])
	}
	if _, ok := userMsg["blocks"]; ok {
		t.Fatalf("OpenAI wire message must not include internal blocks field: %+v", userMsg)
	}
	if key, ok := req["prompt_cache_key"].(string); !ok || key == "" {
		t.Fatalf("prompt_cache_key = %#v, want non-empty string", req["prompt_cache_key"])
	}
}

// TestBuildRequestAnthropicIncludesTools verifies the behavior covered by build request
// anthropic includes tools.
func TestBuildRequestAnthropicIncludesTools(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderAnthropic, "", "claude-sonnet-4-20250514")
	desc := "Write a file"
	opts := SendOptions{
		Tools: []ToolDef{{
			Name:        "write_file",
			Description: &desc,
			InputSchema: json.RawMessage(`{"type":"object","required":["path","content"],"properties":{"path":{"type":"string"},"content":{"type":"string"}}}`),
		}},
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "write a file"}}},
	}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}
	tools, ok := req["tools"].([]interface{})
	if !ok || len(tools) != 1 {
		t.Fatalf("expected one Anthropic tool definition, got: %s", body)
	}
	tool := tools[0].(map[string]interface{})
	if tool["name"] != "write_file" {
		t.Fatalf("tool name = %v; want write_file", tool["name"])
	}
	if _, ok := tool["input_schema"]; !ok {
		t.Fatalf("tool missing input_schema: %v", tool)
	}
}

// TestBuildRequestOpenAIIncludesFunctionTools verifies the behavior covered by build request
// open ai includes function tools.
func TestBuildRequestOpenAIIncludesFunctionTools(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")
	desc := "Edit a file"
	opts := SendOptions{
		ToolChoice: &ToolChoice{Type: "auto"},
		Tools: []ToolDef{{
			Name:        "edit_file",
			Description: &desc,
			InputSchema: json.RawMessage(`{"type":"object","required":["path","old_string","new_string"],"properties":{"path":{"type":"string"}}}`),
		}},
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "edit a file"}}},
	}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}
	tools, ok := req["tools"].([]interface{})
	if !ok || len(tools) != 1 {
		t.Fatalf("expected one OpenAI tool definition, got: %s", body)
	}
	tool := tools[0].(map[string]interface{})
	if tool["type"] != "function" {
		t.Fatalf("tool type = %v; want function", tool["type"])
	}
	function := tool["function"].(map[string]interface{})
	if function["name"] != "edit_file" {
		t.Fatalf("function name = %v; want edit_file", function["name"])
	}
	if _, ok := function["parameters"]; !ok {
		t.Fatalf("function missing parameters: %v", function)
	}
	if req["tool_choice"] != "auto" {
		t.Fatalf("tool_choice = %v; want auto", req["tool_choice"])
	}
}

// TestBuildRequestOpenAINormalizesToolParametersProperties verifies the behavior covered by
// build request open ai normalizes tool parameters properties.
func TestBuildRequestOpenAINormalizesToolParametersProperties(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")
	desc := "Return structured output"
	opts := SendOptions{
		Tools: []ToolDef{{
			Name:        "structured_output",
			Description: &desc,
			InputSchema: json.RawMessage(`{"type":"object","additionalProperties":true}`),
		}},
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "return json"}}},
	}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}
	tool := req["tools"].([]interface{})[0].(map[string]interface{})
	function := tool["function"].(map[string]interface{})
	parameters := function["parameters"].(map[string]interface{})
	if parameters["type"] != "object" {
		t.Fatalf("parameters.type = %v; want object", parameters["type"])
	}
	if _, ok := parameters["properties"].(map[string]interface{}); !ok {
		t.Fatalf("parameters.properties missing or wrong type: %v", parameters)
	}
}

// TestBuildRequestOpenAINormalizesNestedObjectSchemas verifies the behavior covered by build
// request open ai normalizes nested object schemas.
func TestBuildRequestOpenAINormalizesNestedObjectSchemas(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")
	desc := "Update todos"
	opts := SendOptions{
		Tools: []ToolDef{{
			Name:        "todo_write",
			Description: &desc,
			InputSchema: json.RawMessage(`{
				"type":"object",
				"properties":{
					"todos":{
						"type":"array",
						"items":{
							"type":"object",
							"properties":{"content":{"type":"string"}}
						}
					}
				}
			}`),
		}},
	}

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "update todos"}}},
	}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("failed to unmarshal request body: %v", err)
	}
	tool := req["tools"].([]interface{})[0].(map[string]interface{})
	function := tool["function"].(map[string]interface{})
	parameters := function["parameters"].(map[string]interface{})
	todos := parameters["properties"].(map[string]interface{})["todos"].(map[string]interface{})
	itemSchema := todos["items"].(map[string]interface{})
	if _, ok := itemSchema["properties"].(map[string]interface{}); !ok {
		t.Fatalf("nested item properties missing: %v", itemSchema)
	}
	if itemSchema["additionalProperties"] != false {
		t.Fatalf("nested item additionalProperties = %v; want false", itemSchema["additionalProperties"])
	}
}

// TestClientOpenAICompatibleEndpointAcceptsFullChatCompletionsBaseURL verifies the behavior
// covered by client open ai compatible endpoint accepts full chat completions base url.
func TestClientOpenAICompatibleEndpointAcceptsFullChatCompletionsBaseURL(t *testing.T) {
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte(`data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}` + "\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	client := newTestClientWithModel(t, config.ProviderOpenAI, server.URL+"/v1/chat/completions", "gpt-4o")
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	for range eventsCh {
	}

	if gotPath != "/v1/chat/completions" {
		t.Fatalf("request path = %q; want /v1/chat/completions", gotPath)
	}
}

// TestBuildRequestDefaultsMaxTokensWhenUnset verifies the behavior covered by build request
// defaults max tokens when unset.
func TestBuildRequestDefaultsMaxTokensWhenUnset(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if req["max_tokens"] != float64(4096) {
		t.Fatalf("max_tokens = %v, want 4096; body=%s", req["max_tokens"], body)
	}
}

// TestBuildRequestOpenAITranslatesToolConversation verifies the behavior covered by build
// request open ai translates tool conversation.
func TestBuildRequestOpenAITranslatesToolConversation(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")

	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Run ls"}}},
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{
			{Type: "tool_use", ToolUseID: "call_1", ToolName: "bash", ToolInput: `{"command":"ls"}`},
		}},
		types.NewToolResult("call_1", "bash", "file1\nfile2", false),
	}, SendOptions{MaxTokens: 512})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	messages := req["messages"].([]interface{})
	if len(messages) != 3 {
		t.Fatalf("messages len = %d, want 3: %s", len(messages), body)
	}

	userMsg := messages[0].(map[string]interface{})
	if userMsg["role"] != "user" || userMsg["content"] != "Run ls" {
		t.Fatalf("bad user message: %+v", userMsg)
	}
	if _, ok := userMsg["blocks"]; ok {
		t.Fatalf("user message leaked internal blocks: %+v", userMsg)
	}

	assistantMsg := messages[1].(map[string]interface{})
	if assistantMsg["role"] != "assistant" {
		t.Fatalf("assistant role = %v", assistantMsg["role"])
	}
	toolCalls, ok := assistantMsg["tool_calls"].([]interface{})
	if !ok || len(toolCalls) != 1 {
		t.Fatalf("assistant tool_calls = %#v, want one call", assistantMsg["tool_calls"])
	}
	if assistantMsg["content"] != "" {
		t.Fatalf("assistant content = %#v, want empty string", assistantMsg["content"])
	}

	toolMsg := messages[2].(map[string]interface{})
	if toolMsg["role"] != "tool" || toolMsg["tool_call_id"] != "call_1" || toolMsg["content"] != "file1\nfile2" {
		t.Fatalf("bad tool message: %+v", toolMsg)
	}
}

// TestBuildRequestWithTemperature verifies the behavior covered by build request with temperature.
func TestBuildRequestWithTemperature(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderAnthropic, "", "claude-sonnet-4-20250514")

	temp := 0.7
	opts := SendOptions{
		Temperature: &temp,
	}

	body, err := client.buildRequest([]types.ConversationMessage{}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	json.Unmarshal(body, &req)

	if gotTemp, ok := req["temperature"].(float64); !ok || gotTemp != 0.7 {
		t.Errorf("temperature = %v, want 0.7", req["temperature"])
	}
}

// TestBuildRequestWithStopSequences verifies the behavior covered by build request with stop
// sequences.
func TestBuildRequestWithStopSequences(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderAnthropic, "", "claude-sonnet-4-20250514")

	opts := SendOptions{
		StopSequences: []string{"\n\n", "END"},
	}

	body, err := client.buildRequest([]types.ConversationMessage{}, opts)
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	json.Unmarshal(body, &req)

	stopSeqs := req["stop_sequences"].([]interface{})
	if len(stopSeqs) != 2 {
		t.Fatalf("expected 2 stop sequences, got %d", len(stopSeqs))
	}
}

// Test SSE parsing with a mock HTTP server
func TestClientStreaming(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")

		if r.Header.Get("x-api-key") != "" {
			// API key present (from config)
		}
		if r.Header.Get("anthropic-version") != "2023-06-01" {
			t.Errorf("wrong anthropic version: %s", r.Header.Get("anthropic-version"))
		}

		events := []string{
			`data: {"type":"message_start","message":{"id":"msg_123","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":10,"output_tokens":1}}}`,
			`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello"}}`,
			`data: {"type":"message_stop"}`,
		}

		for _, event := range events {
			w.Write([]byte(event + "\n\n"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderAnthropic, server.URL)

	ctx := context.Background()
	eventsCh, err := client.SendMessage(ctx, []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var eventTypes []string
	for evt := range eventsCh {
		eventTypes = append(eventTypes, string(evt.Type))
	}

	if len(eventTypes) < 2 {
		t.Errorf("expected at least 2 events, got %d: %v", len(eventTypes), eventTypes)
	}

	if len(eventTypes) > 0 && eventTypes[0] != "text_delta" {
		t.Errorf("first event type = %q, want text_delta", eventTypes[0])
	}

	if len(eventTypes) > 0 && eventTypes[len(eventTypes)-1] != "message_stop" {
		t.Errorf("last event type = %q, want message_stop", eventTypes[len(eventTypes)-1])
	}
}

// TestClientStreamingOpenAI verifies the behavior covered by client streaming open ai.
func TestClientStreamingOpenAI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")

		events := []string{
			`data: {"choices":[{"delta":{"role":"assistant","content":"Hi"},"finish_reason":null}]}`,
			`data: {"choices":[{"delta":{"content":" there"},"finish_reason":null}]}`,
			`data: {"choices":[{"delta":{},"finish_reason":"stop"}]}`,
			`data: {"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}}`,
			`data: [DONE]`,
		}

		for _, event := range events {
			w.Write([]byte(event + "\n\n"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)

	ctx := context.Background()
	eventsCh, err := client.SendMessage(ctx, []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var textDeltas []string
	var stopReason string
	for evt := range eventsCh {
		if evt.Type == "text_delta" {
			textDeltas = append(textDeltas, evt.TextDelta)
		}
		if evt.Type == types.EventMessageDelta {
			stopReason = evt.StopReason
		}
	}

	expected := []string{"Hi", " there"}
	if len(textDeltas) != len(expected) {
		t.Errorf("got %d text deltas: %v, want %d: %v", len(textDeltas), textDeltas, len(expected), expected)
	} else {
		for i, got := range textDeltas {
			if got != expected[i] {
				t.Errorf("delta[%d] = %q, want %q", i, got, expected[i])
			}
		}
	}
	if stopReason != "end_turn" {
		t.Fatalf("stop reason = %q, want end_turn", stopReason)
	}
}

// TestClientGenerateTextOpenAICompatibleUsesNonStreamingAPI verifies the behavior covered by
// client generate text open ai compatible uses non streaming api.
func TestClientGenerateTextOpenAICompatibleUsesNonStreamingAPI(t *testing.T) {
	var sawStream bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		sawStream, _ = body["stream"].(bool)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Which users should use the CLI first?"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":8}}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if sawStream {
		t.Fatal("GenerateText should send stream=false")
	}
	if got != "Which users should use the CLI first?" {
		t.Fatalf("text = %q", got)
	}
}

// TestClientGenerateTextOpenAICompatibleAcceptsArrayContentWithoutUsage verifies the behavior
// covered by client generate text open ai compatible accepts array content without usage.
func TestClientGenerateTextOpenAICompatibleAcceptsArrayContentWithoutUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":[{"type":"text","text":"Which workflow should v1 prove first?"}]},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if got != "Which workflow should v1 prove first?" {
		t.Fatalf("text = %q", got)
	}
}

// TestClientGenerateTextOpenAICompatibleExtractsQuestionFromReasoningOnlyResponse verifies the
// behavior covered by client generate text open ai compatible extracts question from reasoning
// only response.
func TestClientGenerateTextOpenAICompatibleExtractsQuestionFromReasoningOnlyResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"","reasoning_content":"1. Analyze\n2. Final Selection:\n\"What single friction point should the CLI notes app remove first?\""},"finish_reason":"length"}],"usage":{"prompt_tokens":5,"completion_tokens":256}}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if got != "What single friction point should the CLI notes app remove first?" {
		t.Fatalf("text = %q", got)
	}
}

// TestClientGenerateTextOpenAICompatibleConsumesStreamingResponse verifies the behavior
// covered by client generate text open ai compatible consumes streaming response.
func TestClientGenerateTextOpenAICompatibleConsumesStreamingResponse(t *testing.T) {
	var sawStream bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		sawStream, _ = body["stream"].(bool)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Which users\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\" should v1 serve?\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":6,\"total_tokens\":11}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if sawStream {
		t.Fatal("GenerateText should request stream=false")
	}
	if got != "Which users should v1 serve?" {
		t.Fatalf("text = %q", got)
	}
}

// TestClientGenerateTextConsumesResponsesAPIStreamingResponse verifies the behavior covered by
// client generate text consumes responses api streaming response.
func TestClientGenerateTextConsumesResponsesAPIStreamingResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.output_text.delta\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"Which workflow\"}\n\n")
		fmt.Fprint(w, "event: response.output_text.delta\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\" should GSD plan first?\"}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if got != "Which workflow should GSD plan first?" {
		t.Fatalf("text = %q", got)
	}
}

// TestClientGenerateTextConsumesAnthropicStyleStreamingResponseFromCompatProvider verifies the
// behavior covered by client generate text consumes anthropic style streaming response from
// compat provider.
func TestClientGenerateTextConsumesAnthropicStyleStreamingResponseFromCompatProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: message_start\n")
		fmt.Fprint(w, "data: {\"type\":\"message_start\"}\n\n")
		fmt.Fprint(w, "event: content_block_delta\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Who should\"}}\n\n")
		fmt.Fprint(w, "event: content_block_delta\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\" use v1 first?\"}}\n\n")
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if got != "Who should use v1 first?" {
		t.Fatalf("text = %q", got)
	}
}

// TestClientGenerateTextAnthropicUsesNonStreamingAPI verifies the behavior covered by client
// generate text anthropic uses non streaming api.
func TestClientGenerateTextAnthropicUsesNonStreamingAPI(t *testing.T) {
	var sawStream bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		sawStream, _ = body["stream"].(bool)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","content":[{"type":"text","text":"What should v1 prove?"}],"model":"claude-test","usage":{"input_tokens":5,"output_tokens":6}}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderAnthropic, server.URL)
	got, err := client.GenerateText(context.Background(), []types.ConversationMessage{
		types.NewUserText("generate one question"),
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("GenerateText: %v", err)
	}
	if sawStream {
		t.Fatal("GenerateText should send stream=false")
	}
	if got != "What should v1 prove?" {
		t.Fatalf("text = %q", got)
	}
}

// TestOpenAICompatibleFallbackToolsIncludeWebAndRg verifies the compatibility fallback keeps
// commonly needed lightweight search/fetch tools for OpenAI-compatible providers that reject the
// full TasteCode tool catalog.
func TestOpenAICompatibleFallbackToolsIncludeWebAndRg(t *testing.T) {
	desc := "tool"
	tools := []ToolDef{
		{Name: "bash", Description: &desc},
		{Name: "read_file", Description: &desc},
		{Name: "write_file", Description: &desc},
		{Name: "edit_file", Description: &desc},
		{Name: "glob_search", Description: &desc},
		{Name: "grep_search", Description: &desc},
		{Name: "rg", Description: &desc},
		{Name: "web_fetch", Description: &desc},
		{Name: "web_search", Description: &desc},
		{Name: "tool_search", Description: &desc},
		{Name: "structured_output", Description: &desc},
	}

	got := openAICompatibleFallbackTools(tools)
	gotNames := make(map[string]bool, len(got))
	for _, tool := range got {
		gotNames[tool.Name] = true
	}
	for _, name := range []string{"rg", "web_fetch", "web_search"} {
		if !gotNames[name] {
			t.Fatalf("fallback tools missing %s: got %#v", name, gotNames)
		}
	}
	if gotNames["structured_output"] {
		t.Fatalf("fallback tools should not include structured_output: got %#v", gotNames)
	}
}

// TestInferOpenAICompatibleToolsForWebSearchPrefersWebTools verifies that a user request to
// search the web does not get narrowed to repository grep/glob tools during adaptive fallback.
func TestInferOpenAICompatibleToolsForWebSearchPrefersWebTools(t *testing.T) {
	desc := "tool"
	tools := []ToolDef{
		{Name: "grep_search", Description: &desc},
		{Name: "glob_search", Description: &desc},
		{Name: "rg", Description: &desc},
		{Name: "read_file", Description: &desc},
		{Name: "web_search", Description: &desc},
		{Name: "web_fetch", Description: &desc},
	}

	for _, prompt := range []string{
		"Please search the web for the latest vLLM OpenAI-compatible tool calling behavior",
		`Use the web_search tool to search for "vLLM Qwen tool parser".`,
	} {
		got := inferOpenAICompatibleTools([]types.ConversationMessage{
			types.NewUserText(prompt),
		}, tools)
		var names []string
		for _, tool := range got {
			names = append(names, tool.Name)
		}
		want := []string{"web_search", "web_fetch"}
		if !reflect.DeepEqual(names, want) {
			t.Fatalf("prompt %q inferred tools = %#v; want %#v", prompt, names, want)
		}
	}
}

// TestClientStreamingOpenAIRetriesWithBaseToolsAfterGateway500 verifies the behavior covered
// by client streaming open ai retries with base tools after gateway 500.

func TestInferOpenAICompatibleToolsForCheckAndFixKeepsSearchAndEdit(t *testing.T) {
	desc := "tool"
	tools := []ToolDef{
		{Name: "bash", Description: &desc},
		{Name: "read_file", Description: &desc},
		{Name: "write_file", Description: &desc},
		{Name: "edit_file", Description: &desc},
		{Name: "glob_search", Description: &desc},
		{Name: "grep_search", Description: &desc},
		{Name: "rg", Description: &desc},
		{Name: "web_search", Description: &desc},
	}

	got := inferOpenAICompatibleTools([]types.ConversationMessage{
		types.NewUserText("check and fix issue why search tool and edit file tool often error using vllm provider"),
	}, tools)
	gotNames := make(map[string]bool, len(got))
	for _, tool := range got {
		gotNames[tool.Name] = true
	}
	for _, name := range []string{"grep_search", "glob_search", "rg", "read_file", "edit_file", "write_file"} {
		if !gotNames[name] {
			t.Fatalf("inferred tools missing %s: got %#v", name, gotNames)
		}
	}
	if gotNames["web_search"] || gotNames["bash"] {
		t.Fatalf("inferred coding tools should not include unrelated tools: got %#v", gotNames)
	}
}

func TestOpenAICompatibleSearchToolSchemaOmitsDashAliases(t *testing.T) {
	desc := "tool"
	tools := openAICompatibleTools([]ToolDef{{
		Name:        "grep_search",
		Description: &desc,
		InputSchema: json.RawMessage(`{"type":"object","required":["pattern"],"properties":{"pattern":{"type":"string"},"-A":{"type":"integer"},"-B":{"type":"integer"},"-C":{"type":"integer"},"-n":{"type":"boolean"},"-i":{"type":"boolean"},"context":{"type":"integer"}},"additionalProperties":false}`),
	}})
	if len(tools) != 1 {
		t.Fatalf("tools len = %d; want 1", len(tools))
	}
	function := tools[0]["function"].(map[string]interface{})
	params := function["parameters"].(map[string]interface{})
	props := params["properties"].(map[string]interface{})
	for _, key := range []string{"-A", "-B", "-C", "-n", "-i"} {
		if _, ok := props[key]; ok {
			t.Fatalf("OpenAI-compatible grep schema still exposes dash alias %s: %#v", key, props)
		}
	}
	if _, ok := props["context"]; !ok {
		t.Fatalf("OpenAI-compatible grep schema should keep non-dash context property: %#v", props)
	}
}

func TestClientStreamingOpenAIRetriesWithBaseToolsAfterGateway500(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		var req map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		tools, _ := req["tools"].([]interface{})
		stream, _ := req["stream"].(bool)
		if requestCount == 1 {
			if len(tools) <= 7 {
				t.Fatalf("first request should contain the full tool list, got %d", len(tools))
			}
			if !stream {
				t.Fatal("first request should be streamed")
			}
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte("<html>Internal Server Error</html>"))
			return
		}

		if len(tools) != 1 {
			t.Fatalf("adaptive fallback request should contain only inferred write_file tool, got %d", len(tools))
		}
		tool := tools[0].(map[string]interface{})
		function := tool["function"].(map[string]interface{})
		if function["name"] != "write_file" {
			t.Fatalf("adaptive fallback tool = %v; want write_file", function["name"])
		}
		if requestCount == 2 {
			if !stream {
				t.Fatal("first fallback request should still be streamed")
			}
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte("<html>Internal Server Error</html>"))
			return
		}
		if stream {
			t.Fatal("second fallback request should disable streaming")
		}

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"chatcmpl_retry","choices":[{"message":{"role":"assistant","tool_calls":[{"id":"call_write","type":"function","function":{"name":"write_file","arguments":"{\"path\":\"readme.txt\",\"content\":\"hello\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	desc := "tool"
	opts := SendOptions{
		Tools: []ToolDef{
			{Name: "bash", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"command":{"type":"string"}}}`)},
			{Name: "read_file", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`)},
			{Name: "write_file", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"}}}`)},
			{Name: "edit_file", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"},"old_string":{"type":"string"},"new_string":{"type":"string"}}}`)},
			{Name: "glob_search", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"pattern":{"type":"string"}}}`)},
			{Name: "grep_search", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"pattern":{"type":"string"}}}`)},
			{Name: "tool_search", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}}}`)},
			{Name: "structured_output", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","additionalProperties":true}`)},
		},
	}

	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "create file"}}},
	}, opts)
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var got strings.Builder
	for evt := range eventsCh {
		if evt.Type == types.EventTextDelta {
			got.WriteString(evt.TextDelta)
		}
		if evt.Type == "error" {
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
	}
	if requestCount != 3 {
		t.Fatalf("request count = %d; want streamed and non-stream fallback retries", requestCount)
	}
	if got.String() != "" {
		t.Fatalf("streamed text = %q; want empty text for tool call response", got.String())
	}
}

// TestClientStreamingOpenAIDataWithoutSpace verifies the behavior covered by client streaming
// open ai data without space.
func TestClientStreamingOpenAIDataWithoutSpace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		events := []string{
			`data:{"choices":[{"delta":{"role":"assistant","content":"Hi"},"finish_reason":null}]}`,
			`data:{"choices":[{"delta":{"content":" there"},"finish_reason":null}]}`,
			`data:[DONE]`,
		}
		for _, event := range events {
			w.Write([]byte(event + "\n\n"))
		}
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var got strings.Builder
	for evt := range eventsCh {
		if evt.Type == types.EventTextDelta {
			got.WriteString(evt.TextDelta)
		}
	}
	if got.String() != "Hi there" {
		t.Fatalf("streamed text = %q, want Hi there", got.String())
	}
}

// TestClientStreamingOpenAIForwardsPromptProcessingEvents verifies the behavior covered by
// client streaming open ai forwards prompt processing events.
func TestClientStreamingOpenAIForwardsPromptProcessingEvents(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("event: prompt_processing.start\n\n"))
		w.Write([]byte("event: prompt_processing.progress\n"))
		w.Write([]byte("data: {\"progress\":0.5}\n\n"))
		w.Write([]byte("event: prompt_processing.end\n\n"))
		w.Write([]byte(`data: {"choices":[{"delta":{"content":"Hi"},"finish_reason":"stop"}]}` + "\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var eventTypes []types.EventType
	for evt := range eventsCh {
		eventTypes = append(eventTypes, evt.Type)
		if evt.Type == "error" {
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
	}

	wantOrder := []types.EventType{types.EventPromptProcessing, types.EventPromptProcessing, types.EventPromptProcessingDone, types.EventTextDelta}
	if len(eventTypes) < len(wantOrder) {
		t.Fatalf("events = %v, want at least %v", eventTypes, wantOrder)
	}
	for i, want := range wantOrder {
		if eventTypes[i] != want {
			t.Fatalf("event[%d] = %s, want %s; all events: %v", i, eventTypes[i], want, eventTypes)
		}
	}
}

// TestClientStreamingOpenAIAccumulatesToolCallArgumentChunks verifies the behavior covered by
// client streaming open ai accumulates tool call argument chunks.
func TestClientStreamingOpenAIAccumulatesToolCallArgumentChunks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		events := []string{
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"bash","arguments":""}}]},"finish_reason":null}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\""}}]},"finish_reason":null}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"command"}}]},"finish_reason":null}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\":\"ls -la\"}"}}]},"finish_reason":"tool_calls"}]}`,
			`data: [DONE]`,
		}
		for _, event := range events {
			w.Write([]byte(event + "\n\n"))
		}
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "list files"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var toolEvents []types.AssistantEvent
	for evt := range eventsCh {
		if evt.Type == types.EventToolUse {
			toolEvents = append(toolEvents, evt)
		}
		if evt.Type == "error" {
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
	}
	if len(toolEvents) != 1 {
		t.Fatalf("tool events = %#v; want one accumulated tool call", toolEvents)
	}
	got := toolEvents[0]
	if got.ToolUseID != "call_1" || got.ToolName != "bash" || got.ToolInput != `{"command":"ls -la"}` {
		t.Fatalf("tool event = %+v; want accumulated bash call", got)
	}
}

func TestOpenAICompatibleToolCallEmissionDeduplicatesSameCallWithDifferentIDs(t *testing.T) {
	events := make(chan types.AssistantEvent, 4)
	emitted := make(map[string]struct{})

	first := &openAICompatibleToolCallState{id: "call_structured", name: "read_file"}
	first.arguments.WriteString(`{"path":"README.md"}`)
	second := &openAICompatibleToolCallState{id: "call_extracted", name: "read_file"}
	second.arguments.WriteString(`{"path":"README.md"}`)

	if !emitOpenAICompatibleToolUse(events, first, emitted) {
		t.Fatal("first tool call was not emitted")
	}
	if emitOpenAICompatibleToolUse(events, second, emitted) {
		t.Fatal("duplicate tool call with different id was emitted")
	}
	close(events)

	var got []types.AssistantEvent
	for event := range events {
		got = append(got, event)
	}
	if len(got) != 1 {
		t.Fatalf("events = %#v; want one deduplicated tool call", got)
	}
	if got[0].ToolUseID != "call_structured" || got[0].ToolInput != `{"path":"README.md"}` {
		t.Fatalf("event = %#v; want first structured call", got[0])
	}
}

// TestBuildRequestOpenAIDropsMalformedFragmentedToolCalls verifies the behavior covered by
// build request open ai drops malformed fragmented tool calls.
func TestBuildRequestOpenAIDropsMalformedFragmentedToolCalls(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")
	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "create file"}}},
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{
			{Type: "tool_use", ToolUseID: "828590822", ToolName: "bash", ToolInput: ""},
			{Type: "tool_use", ToolInput: `{"`},
			{Type: "tool_use", ToolInput: `command`},
		}},
		types.NewToolResult("828590822", "bash", "Error: bash requires a command", true),
	}, SendOptions{})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}

	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	messages := req["messages"].([]interface{})
	assistant := messages[1].(map[string]interface{})
	toolCalls := assistant["tool_calls"].([]interface{})
	if len(toolCalls) != 1 {
		t.Fatalf("tool_calls = %#v; want only valid original call", toolCalls)
	}
	call := toolCalls[0].(map[string]interface{})
	function := call["function"].(map[string]interface{})
	if call["id"] != "828590822" || function["name"] != "bash" || function["arguments"] != "{}" {
		t.Fatalf("sanitized call = %#v", call)
	}
}

// TestClientStreamingOpenAINonSSEJSONFallback verifies the behavior covered by client
// streaming open ai non ssejson fallback.
func TestClientStreamingOpenAINonSSEJSONFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"id": "msg-123",
			"model": "gpt-4",
			"choices": [{"message": {"role": "assistant", "content": "fallback text"}, "finish_reason": "stop"}],
			"usage": {"prompt_tokens": 3, "completion_tokens": 2, "total_tokens": 5}
		}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderOpenAI, server.URL)
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var got strings.Builder
	for evt := range eventsCh {
		if evt.Type == types.EventTextDelta {
			got.WriteString(evt.TextDelta)
		}
	}
	if got.String() != "fallback text" {
		t.Fatalf("fallback text = %q, want fallback text", got.String())
	}
}

// TestClientHTTPError verifies the behavior covered by client http error.
func TestClientHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		w.Write([]byte(`{"error":{"message":"Invalid API key"}}`))
	}))
	defer server.Close()

	client := newTestClient(t, config.ProviderAnthropic, server.URL)

	ctx := context.Background()
	eventsCh, err := client.SendMessage(ctx, []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}

	var foundError bool
	for evt := range eventsCh {
		if evt.Type == "error" && strings.Contains(evt.TextDelta, "HTTP 401") {
			foundError = true
		}
	}
	if !foundError {
		t.Error("expected error event with HTTP 401 in text delta")
	}
}

// TestClientModelFromConfig verifies the behavior covered by client model from config.
func TestClientModelFromConfig(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderAnthropic, "", "claude-3-opus-20240229")

	if client.Model() != "claude-3-opus-20240229" {
		t.Errorf("model = %q, want claude-3-opus-20240229", client.Model())
	}

	if client.Provider() != config.ProviderAnthropic {
		t.Errorf("provider = %v, want ProviderAnthropic", client.Provider())
	}
}

// TestClientBaseURLFromConfig verifies the behavior covered by client base url from config.
func TestClientBaseURLFromConfig(t *testing.T) {
	customURL := "http://localhost:8080"
	client := newTestClientWithModel(t, config.ProviderAnthropic, customURL, "model")

	if client.BaseURL() != customURL {
		t.Errorf("base URL = %q, want %q", client.BaseURL(), customURL)
	}
}

// TestClientCapabilitiesFromConfigOverride verifies the behavior covered by client
// capabilities from config override.
func TestClientCapabilitiesFromConfigOverride(t *testing.T) {
	model := "local-multimodal"
	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: ptrString("openai"),
			ModelCapabilities: map[string]config.ModelCapabilityOverride{
				"local-multimodal": {
					Provider:     "openai",
					Capabilities: []string{"tool all", "reasoning", "text to image", "image to text", "text to audio"},
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	caps := client.Capabilities()
	for _, cap := range []ModelCapability{CapabilityToolCall, CapabilityReasoning, CapabilityTextToImage, CapabilityImageOutput, CapabilityImageToText, CapabilityVision, CapabilityTextToAudio, CapabilityAudioOutput} {
		if !caps.Has(cap) {
			t.Fatalf("client capabilities missing %s: %+v", cap, caps.Capabilities)
		}
	}
}

// TestClientOpenAIBaseURLConfigOverridesEnv verifies the behavior covered by client open ai
// base url config overrides env.
func TestClientOpenAIBaseURLConfigOverridesEnv(t *testing.T) {
	configURL := "https://settings.example.com/v1"
	envURL := "http://localhost:12345/v1"
	model := "gpt-4o"
	t.Setenv("OPENAI_BASE_URL", envURL)

	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: ptrString("openai"),
			BaseURL:         &configURL,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.BaseURL() != configURL {
		t.Fatalf("base URL = %q, want configured baseURL %q", client.BaseURL(), configURL)
	}
}

// TestClientAPIKeyConfigOverridesEnv verifies the behavior covered by client api key config
// overrides env.
func TestClientAPIKeyConfigOverridesEnv(t *testing.T) {
	model := "gpt-4o"
	configKey := "sk-settings"
	t.Setenv("OPENAI_API_KEY", "sk-env")

	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: ptrString("openai"),
			APIKey:          configKey,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if got := client.providerAPIKey(); got != configKey {
		t.Fatalf("provider API key = %q, want configured settings key", got)
	}
}

// TestNewClientHTTPClientTimeoutFromConfigDoesNotSetWholeRequestTimeout verifies that the
// configured HTTP timeout does not become http.Client.Timeout for streaming provider requests.
func TestNewClientHTTPClientTimeoutFromConfigDoesNotSetWholeRequestTimeout(t *testing.T) {
	model := "gpt-4o"
	timeoutURL := "http://localhost:8080/v1"
	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: ptrString("openai"),
			BaseURL:         &timeoutURL,
			HTTPClient:      config.HTTPClientConfig{TimeoutMS: 12_345},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.httpClient.Timeout != 0 {
		t.Fatalf("http client timeout = %v, want no whole-request timeout", client.httpClient.Timeout)
	}
}

// TestNewClientValidConfig verifies the behavior covered by new client valid config.
func TestNewClientValidConfig(t *testing.T) {
	model := "claude-sonnet-4"
	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: ptrString("anthropic"),
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

// TestNewTextDeltaEvent verifies the behavior covered by new text delta event.
func TestNewTextDeltaEvent(t *testing.T) {
	evt := types.NewTextDeltaEvent("Hello world")
	if evt.Type != "text_delta" {
		t.Errorf("type = %q, want text_delta", evt.Type)
	}
	if evt.TextDelta != "Hello world" {
		t.Errorf("text_delta = %q, want 'Hello world'", evt.TextDelta)
	}
}

// TestNewToolUseEvent verifies the behavior covered by new tool use event.
func TestNewToolUseEvent(t *testing.T) {
	evt := types.NewToolUseEvent("tool_1", "bash", `{"cmd":"ls"}`)
	if evt.Type != "tool_use" {
		t.Errorf("type = %q, want tool_use", evt.Type)
	}
	if evt.ToolName != "bash" {
		t.Errorf("tool_name = %q, want bash", evt.ToolName)
	}
	if evt.ToolInput != `{"cmd":"ls"}` {
		t.Errorf("tool_input = %q, want '{\"cmd\":\"ls\"}'", evt.ToolInput)
	}
}

// TestNewUsageEvent verifies the behavior covered by new usage event.
func TestNewUsageEvent(t *testing.T) {
	usage := types.TokenUsage{
		InputTokens:    10,
		OutputTokens:   20,
		CacheReadInput: 5,
		CacheCreation:  3,
	}
	evt := types.NewUsageEvent(usage)
	if evt.Type != "usage" {
		t.Errorf("type = %q, want usage", evt.Type)
	}
	if evt.Usage.InputTokens != 10 {
		t.Errorf("input_tokens = %d, want 10", evt.Usage.InputTokens)
	}
	if evt.Usage.OutputTokens != 20 {
		t.Errorf("output_tokens = %d, want 20", evt.Usage.OutputTokens)
	}
}

// TestNewMessageStopEvent verifies the behavior covered by new message stop event.
func TestNewMessageStopEvent(t *testing.T) {
	evt := types.NewMessageStopEvent()
	if evt.Type != "message_stop" {
		t.Errorf("type = %q, want message_stop", evt.Type)
	}
}

// boolPtr implements the bool ptr operation.
func boolPtr(value bool) *bool {
	return &value
}

// requireStringSet implements the require string set operation.
func requireStringSet(t *testing.T, value interface{}, want []string) {
	t.Helper()
	got := map[string]bool{}
	switch values := value.(type) {
	case []string:
		for _, item := range values {
			got[item] = true
		}
	case []interface{}:
		for _, item := range values {
			text, ok := item.(string)
			if !ok {
				t.Fatalf("required contains non-string item %T", item)
			}
			got[text] = true
		}
	default:
		t.Fatalf("required type = %T, want string array", value)
	}
	if len(got) != len(want) {
		t.Fatalf("required = %v, want %v", value, want)
	}
	for _, item := range want {
		if !got[item] {
			t.Fatalf("required = %v, missing %q", value, item)
		}
	}
}

// schemaTypeContains implements the schema type contains operation.
func schemaTypeContains(schema map[string]interface{}, want string) bool {
	switch values := schema["type"].(type) {
	case string:
		return values == want
	case []string:
		for _, value := range values {
			if value == want {
				return true
			}
		}
	case []interface{}:
		for _, value := range values {
			if text, ok := value.(string); ok && text == want {
				return true
			}
		}
	}
	return false
}

// enumContainsNull implements the enum contains null operation.
func enumContainsNull(value interface{}) bool {
	switch values := value.(type) {
	case []interface{}:
		for _, item := range values {
			if item == nil {
				return true
			}
		}
	}
	return false
}

// testJWT implements the test jwt operation.
func testJWT(exp time.Time) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	claims, _ := json.Marshal(map[string]int64{"exp": exp.Unix()})
	payload := base64.RawURLEncoding.EncodeToString(claims)
	return header + "." + payload + ".sig"
}

// TestClientEstimateTokensIncludesToolResultOutput verifies the behavior covered by client
// estimate tokens includes tool result output.
func TestClientEstimateTokensIncludesToolResultOutput(t *testing.T) {
	client := newTestClient(t, config.ProviderAnthropic, "")
	messages := []types.ConversationMessage{
		types.NewToolResult("toolu_1", "grep_search", strings.Repeat("x", 4000), false),
	}
	if got := client.EstimateTokens(messages); got < 900 {
		t.Fatalf("EstimateTokens for tool output = %d, want to include tool_result output", got)
	}
}

// TestFetchProviderModelsForDeepSeekEndpointUsesConfiguredAPIKey verifies explicit DeepSeek
// model listing preserves endpoint API key settings instead of sending an unauthenticated
// request that providers reject as HTTP 401.
func TestFetchProviderModelsForDeepSeekEndpointUsesConfiguredAPIKey(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "")
	var gotPath string
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if gotAuth != "Bearer sk-deepseek-test" {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":{"message":"Authentication Fails"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"deepseek-chat"},{"id":"deepseek-reasoner"}]}`)
	}))
	defer server.Close()

	models, err := FetchProviderModelsForEndpoint(context.Background(), config.ProviderEndpointConfig{
		Type:    "deepkseek",
		BaseURL: server.URL,
		APIKey:  "sk-deepseek-test",
	}, 0)
	if err != nil {
		t.Fatalf("FetchProviderModelsForEndpoint error: %v", err)
	}
	if gotPath != "/models" {
		t.Fatalf("models path = %q, want /models", gotPath)
	}
	if gotAuth != "Bearer sk-deepseek-test" {
		t.Fatalf("Authorization = %q, want configured DeepSeek bearer token", gotAuth)
	}
	if len(models) != 2 || models[0] != "deepseek-chat" || models[1] != "deepseek-reasoner" {
		t.Fatalf("models = %#v", models)
	}
}

// TestFetchProviderModelsForDeepSeekEndpointUsesAPIKeyEnv verifies explicit DeepSeek model
// listing falls back to the provider default DEEPSEEK_API_KEY env when no endpoint key is set.
func TestFetchProviderModelsForDeepSeekEndpointUsesAPIKeyEnv(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "sk-deepseek-env")
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"deepseek-chat"}]}`)
	}))
	defer server.Close()

	_, err := FetchProviderModelsForEndpoint(context.Background(), config.ProviderEndpointConfig{
		Type:    "deepseek",
		BaseURL: server.URL,
	}, 0)
	if err != nil {
		t.Fatalf("FetchProviderModelsForEndpoint error: %v", err)
	}
	if gotAuth != "Bearer sk-deepseek-env" {
		t.Fatalf("Authorization = %q, want DEEPSEEK_API_KEY bearer token", gotAuth)
	}
}

func TestClientDeepSeekProviderUsesDedicatedChatCompletionsClient(t *testing.T) {
	var path string
	var body map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"think\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"done\"},\"finish_reason\":\"stop\"}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()

	provider := "deepseek"
	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			APIKey:          "secret",
			BaseURL:         &server.URL,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{types.NewUserText("hi")}, SendOptions{MaxTokens: 10})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	events := collectAssistantEventsForTest(eventsCh)
	if path != "/chat/completions" {
		t.Fatalf("path = %q, want /chat/completions", path)
	}
	if body["model"] != DefaultDeepSeekModel {
		t.Fatalf("model = %v, want %q", body["model"], DefaultDeepSeekModel)
	}
	// Without ReasoningEffort thinking is not enabled, matching Codex behavior.
	if thinking, ok := body["thinking"]; ok {
		t.Fatalf("thinking should not be present without ReasoningEffort, got %#v", thinking)
	}
	if textFromAssistantEvents(events) != "done" {
		t.Fatalf("events = %#v", events)
	}
	foundReasoning := false
	for _, event := range events {
		if event.Type == types.EventReasoningDelta && event.TextDelta == "think" {
			foundReasoning = true
		}
	}
	if !foundReasoning {
		t.Fatalf("reasoning event missing: %#v", events)
	}
}

func TestDeepSeekDefaultModelWhenProviderSelected(t *testing.T) {
	provider := "deepseek"
	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			APIKey:          "secret",
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client.Model() != DefaultDeepSeekModel {
		t.Fatalf("model = %q, want %q", client.Model(), DefaultDeepSeekModel)
	}
}

func TestDeepSeekBaseURLFromEnv(t *testing.T) {
	provider := "deepseek"
	t.Setenv("DEEPSEEK_BASE_URL", "https://deepseek.example.test")
	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			APIKey:          "secret",
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client.BaseURL() != "https://deepseek.example.test" {
		t.Fatalf("base URL = %q", client.BaseURL())
	}
}

func TestClientCodexNoResponseTimeoutRetriesBeforeStreaming(t *testing.T) {
	oldBaseURL := openAICodexBackendBaseURL
	oldTimeout := getCodexNoResponseTimeout()
	oldRetries := getCodexNoResponseMaxRetries()
	oldBackoff := getCodexNoResponseRetryBackoff()
	defer func() {
		openAICodexBackendBaseURL = oldBaseURL
		setCodexNoResponseTimeout(oldTimeout)
		setCodexNoResponseMaxRetries(oldRetries)
		setCodexNoResponseRetryBackoff(oldBackoff)
	}()
	setCodexNoResponseTimeout(40 * time.Millisecond)
	setCodexNoResponseMaxRetries(1)
	setCodexNoResponseRetryBackoff(0)

	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if r.Header.Get("Origin") != "https://chatgpt.com" {
			t.Errorf("Origin header = %q, want Codex backend header", r.Header.Get("Origin"))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		if flusher != nil {
			flusher.Flush()
		}
		if attempts == 1 {
			<-r.Context().Done()
			return
		}
		fmt.Fprint(w, "event: response.output_text.delta\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"retried\"}\n\n")
		fmt.Fprint(w, "event: response.completed\n")
		fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	openAICodexBackendBaseURL = server.URL + "/backend-api/codex"

	provider := config.ProviderOpenAI.String()
	model := "gpt-5.1-codex"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			Auth:            "codex",
			APIKey:          "token",
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{types.NewUserText("hello")}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	var text strings.Builder
	for evt := range eventsCh {
		if evt.Type == "error" {
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
		if evt.Type == types.EventTextDelta {
			text.WriteString(evt.TextDelta)
		}
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if text.String() != "retried" {
		t.Fatalf("text = %q, want retried", text.String())
	}
}

func TestClientCodexNoResponseTimeoutDoesNotRetryAfterFirstByte(t *testing.T) {
	oldBaseURL := openAICodexBackendBaseURL
	oldTimeout := getCodexNoResponseTimeout()
	oldRetries := getCodexNoResponseMaxRetries()
	oldBackoff := getCodexNoResponseRetryBackoff()
	defer func() {
		openAICodexBackendBaseURL = oldBaseURL
		setCodexNoResponseTimeout(oldTimeout)
		setCodexNoResponseMaxRetries(oldRetries)
		setCodexNoResponseRetryBackoff(oldBackoff)
	}()
	setCodexNoResponseTimeout(40 * time.Millisecond)
	setCodexNoResponseMaxRetries(1)
	setCodexNoResponseRetryBackoff(0)

	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.output_text.delta\n")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"first\"}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	openAICodexBackendBaseURL = server.URL + "/backend-api/codex"

	provider := config.ProviderOpenAI.String()
	model := "gpt-5.1-codex"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &provider,
			Model:           &model,
			Auth:            "codex",
			APIKey:          "token",
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	eventsCh, err := client.SendMessage(context.Background(), []types.ConversationMessage{types.NewUserText("hello")}, SendOptions{})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	var text strings.Builder
	for evt := range eventsCh {
		if evt.Type == "error" {
			t.Fatalf("unexpected error event: %s", evt.TextDelta)
		}
		if evt.Type == types.EventTextDelta {
			text.WriteString(evt.TextDelta)
		}
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
	if text.String() != "first" {
		t.Fatalf("text = %q, want first", text.String())
	}
}

func TestFetchProviderModelsForEndpointCodexUsesCodexBackendEvenWithOpenAIBaseURL(t *testing.T) {
	oldBackend := openAICodexBackendBaseURL
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Fatalf("path = %q, want /models", r.URL.Path)
		}
		if got := r.URL.Query().Get("client_version"); got != "" {
			t.Fatalf("client_version = %q, want empty for Codex model request", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer codex-token" {
			t.Fatalf("Authorization = %q, want Codex bearer token", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-5.1-codex"}]}`))
	}))
	defer server.Close()
	openAICodexBackendBaseURL = server.URL
	t.Cleanup(func() { openAICodexBackendBaseURL = oldBackend })
	t.Setenv("OPENAI_BASE_URL", "https://api.openai.com/v1")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_AUTH_TOKEN", "")
	t.Setenv("CODEX_AUTH_TOKEN", "codex-token")

	models, err := FetchProviderModelsForEndpoint(context.Background(), config.ProviderEndpointConfig{
		Type:          "codex",
		BaseURL:       "https://api.openai.com/v1",
		Auth:          "oauth",
		OAuthProvider: "codex",
	}, time.Second)
	if err != nil {
		t.Fatalf("FetchProviderModelsForEndpoint error: %v", err)
	}
	if len(models) != 1 || models[0] != "gpt-5.1-codex" {
		t.Fatalf("models = %#v, want gpt-5.1-codex", models)
	}
}

func TestFetchProviderModelsForEndpointCodexDefaultsBackendWithoutBaseURL(t *testing.T) {
	oldBackend := openAICodexBackendBaseURL
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Fatalf("path = %q, want /models", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-5.1-codex"}]}`))
	}))
	defer server.Close()
	openAICodexBackendBaseURL = server.URL
	t.Cleanup(func() { openAICodexBackendBaseURL = oldBackend })
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_AUTH_TOKEN", "")
	t.Setenv("CODEX_AUTH_TOKEN", "codex-token")

	models, err := FetchProviderModelsForEndpoint(context.Background(), config.ProviderEndpointConfig{
		Type: "codex",
		Auth: "oauth",
	}, time.Second)
	if err != nil {
		t.Fatalf("FetchProviderModelsForEndpoint error: %v", err)
	}
	if len(models) != 1 || models[0] != "gpt-5.1-codex" {
		t.Fatalf("models = %#v, want gpt-5.1-codex", models)
	}
}

func TestOpenAIResponsesToolsPreserveOpenEndedArgumentSchemas(t *testing.T) {
	desc := "Proxy MCP tool"
	tools := openAIResponsesTools([]ToolDef{{
		Name:        "mcp",
		Description: &desc,
		InputSchema: json.RawMessage(`{
			"type":"object",
			"required":["server","tool"],
			"properties":{
				"server":{"type":"string"},
				"tool":{"type":"string"},
				"arguments":{"type":"object","additionalProperties":true}
			},
			"additionalProperties":false
		}`),
	}})
	if len(tools) != 1 {
		t.Fatalf("tools len = %d, want 1", len(tools))
	}
	tool := tools[0]
	if _, strict := tool["strict"]; strict {
		t.Fatalf("open-ended schema must not be sent as OpenAI Responses strict tool: %#v", tool)
	}
	params := tool["parameters"].(map[string]interface{})
	props := params["properties"].(map[string]interface{})
	arguments := props["arguments"].(map[string]interface{})
	if arguments["additionalProperties"] != true {
		t.Fatalf("arguments.additionalProperties = %#v, want true; params=%#v", arguments["additionalProperties"], params)
	}
}

func TestOpenAIResponsesToolsKeepStrictForClosedSchemas(t *testing.T) {
	tools := openAIResponsesTools([]ToolDef{{
		Name: "closed_tool",
		InputSchema: json.RawMessage(`{
			"type":"object",
			"properties":{"name":{"type":"string"}},
			"required":["name"],
			"additionalProperties":false
		}`),
	}})
	tool := tools[0]
	if tool["strict"] != true {
		t.Fatalf("closed schema should keep strict=true: %#v", tool)
	}
	params := tool["parameters"].(map[string]interface{})
	if params["additionalProperties"] != false {
		t.Fatalf("parameters.additionalProperties = %#v, want false", params["additionalProperties"])
	}
}

func TestExtractEmbeddedToolCallsFunctionGemmaParameters(t *testing.T) {
	text := `<tool_call>{"name":"get_current_weather","parameters":{"city":"San Francisco","unit":"celsius"}}</tool_call>`
	calls := extractEmbeddedToolCalls(text)
	if len(calls) != 1 {
		t.Fatalf("len(calls) = %d, want 1: %#v", len(calls), calls)
	}
	if calls[0].name != "get_current_weather" {
		t.Fatalf("name = %q", calls[0].name)
	}
	var args map[string]string
	if err := json.Unmarshal([]byte(calls[0].args), &args); err != nil {
		t.Fatalf("args is not JSON object: %q: %v", calls[0].args, err)
	}
	if args["city"] != "San Francisco" || args["unit"] != "celsius" {
		t.Fatalf("args = %#v", args)
	}
}

func TestExtractEmbeddedToolCallsOpenAIWrapperObjectArguments(t *testing.T) {
	text := `prefix {"tool_calls":[{"id":"call_1","type":"function","function":{"name":"lookup","arguments":{"query":"pizza"}}}]} suffix`
	calls := extractEmbeddedToolCalls(text)
	if len(calls) != 1 {
		t.Fatalf("len(calls) = %d, want 1: %#v", len(calls), calls)
	}
	if calls[0].id != "call_1" || calls[0].name != "lookup" {
		t.Fatalf("call = %#v", calls[0])
	}
	var args map[string]string
	if err := json.Unmarshal([]byte(calls[0].args), &args); err != nil {
		t.Fatalf("args is not JSON object: %q: %v", calls[0].args, err)
	}
	if args["query"] != "pizza" {
		t.Fatalf("args = %#v", args)
	}
}

func TestParseTextToolCallsHonorsParserKind(t *testing.T) {
	text := `<tool_call>{"name":"get_weather","parameters":{"city":"Paris"}}</tool_call>`
	if got := parseTextToolCalls(text, ToolCallParserDisabled); len(got) != 0 {
		t.Fatalf("disabled parser extracted calls: %+v", got)
	}
	got := parseTextToolCalls(text, ToolCallParserFunctionGemma)
	if len(got) != 1 || got[0].name != "get_weather" || got[0].args != `{"city":"Paris"}` {
		t.Fatalf("function-gemma parser = %+v", got)
	}
	if got := parseTextToolCalls(text, ToolCallParserOpenAI); len(got) != 0 {
		t.Fatalf("openai wrapper parser should ignore function-gemma payload: %+v", got)
	}
}

func TestNewClientUsesProviderToolCallParserConfig(t *testing.T) {
	providerID := "local-vllm"
	model := "local"
	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &providerID,
			Providers: map[string]config.ProviderEndpointConfig{
				providerID: {
					Type:           "vllm",
					BaseURL:        "http://localhost:8000/v1",
					OpenAIAPI:      "chat_completions",
					Auth:           "none",
					ToolCallParser: "disabled",
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client.toolCallParser != ToolCallParserDisabled {
		t.Fatalf("toolCallParser = %q, want disabled", client.toolCallParser)
	}
}

func TestNewClientOmitsVLLMDefaultEnableThinking(t *testing.T) {
	providerID := "local-vllm"
	model := "local"
	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &providerID,
			Providers: map[string]config.ProviderEndpointConfig{
				providerID: {
					Type:      "vllm",
					BaseURL:   "http://localhost:8000/v1",
					OpenAIAPI: "chat_completions",
					Auth:      "none",
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client.chatTemplateKwargs != nil {
		if got, ok := client.chatTemplateKwargs["enable_thinking"].(bool); ok && got {
			t.Fatalf("chatTemplateKwargs[enable_thinking] = true, want absent or false (no auto-default)")
		}
	}
}

func TestNewClientRespectsExplicitChatTemplateKwargs(t *testing.T) {
	providerID := "local-vllm"
	model := "local"
	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &providerID,
			Providers: map[string]config.ProviderEndpointConfig{
				providerID: {
					Type:      "vllm",
					BaseURL:   "http://localhost:8000/v1",
					OpenAIAPI: "chat_completions",
					Auth:      "none",
					ChatTemplateKwargs: map[string]interface{}{
						"force_nonempty_content": true,
						"custom_flag":            "kept",
					},
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if got, ok := client.chatTemplateKwargs["force_nonempty_content"].(bool); !ok || !got {
		t.Fatalf("chatTemplateKwargs[force_nonempty_content] = %#v, want true", client.chatTemplateKwargs["force_nonempty_content"])
	}
	if got := client.chatTemplateKwargs["custom_flag"]; got != "kept" {
		t.Fatalf("chatTemplateKwargs[custom_flag] = %#v, want kept", got)
	}
}

func TestBuildRequestVLLMExplicitThinkingDisabledForNativeTools(t *testing.T) {
	providerID := "local-vllm"
	model := "local"
	cfg := &config.RuntimeConfig{
		Merged: make(map[string]interface{}),
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &providerID,
			Providers: map[string]config.ProviderEndpointConfig{
				providerID: {
					Type:           "vllm",
					BaseURL:        "http://localhost:8000/v1",
					OpenAIAPI:      "chat_completions",
					Auth:           "none",
					ToolCallParser: "qwen3_xml",
					ChatTemplateKwargs: map[string]interface{}{
						"enable_thinking":        true,
						"force_nonempty_content": true,
					},
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	desc := "run command"
	tool := ToolDef{Name: "bash", Description: &desc, InputSchema: json.RawMessage(`{"type":"object","properties":{"command":{"type":"string"}}}`)}
	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "list files"}}},
	}, SendOptions{MaxTokens: 64, Tools: []ToolDef{tool}, ToolChoice: &ToolChoice{Type: "auto"}})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}
	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	kwargs, ok := req["chat_template_kwargs"].(map[string]interface{})
	if !ok {
		t.Fatalf("chat_template_kwargs missing: %s", string(body))
	}
	if got, ok := kwargs["enable_thinking"].(bool); !ok || got {
		t.Fatalf("chat_template_kwargs[enable_thinking] = %#v, want false for vLLM tool request", kwargs["enable_thinking"])
	}
	if got, ok := kwargs["force_nonempty_content"].(bool); !ok || !got {
		t.Fatalf("chat_template_kwargs[force_nonempty_content] = %#v, want preserved true", kwargs["force_nonempty_content"])
	}
	tools, _ := req["tools"].([]interface{})
	if len(tools) == 0 {
		t.Fatalf("qwen3_xml vLLM request should send native tools: %s", string(body))
	}
	encodedTools, _ := json.Marshal(tools)
	if !strings.Contains(string(encodedTools), "bash") {
		t.Fatalf("native tools missing bash schema: %s", string(encodedTools))
	}
}

func TestBuildRequestOmitsChatTemplateKwargsForHostedOpenAI(t *testing.T) {
	client := newTestClientWithModel(t, config.ProviderOpenAI, "", "gpt-4o")
	client.chatTemplateKwargs = map[string]interface{}{"enable_thinking": true}
	body, err := client.buildRequest([]types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "Hello"}}},
	}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}
	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, ok := req["chat_template_kwargs"]; ok {
		t.Fatalf("chat_template_kwargs must not be present for hosted OpenAI: %#v", req)
	}
}

func TestParseToolCallParserKindSupportsVLLMDocumentedNames(t *testing.T) {
	cases := map[string]ToolCallParserKind{
		"apertus":              ToolCallParserApertus,
		"cohere_command3":      ToolCallParserHermes,
		"deepseek_v3":          ToolCallParserDeepSeekV3,
		"deepseek_v31":         ToolCallParserDeepSeekV31,
		"functiongemma":        ToolCallParserFunctionGemma,
		"gigachat3":            ToolCallParserGigaChat3,
		"glm45":                ToolCallParserHermes,
		"glm47":                ToolCallParserHermes,
		"granite":              ToolCallParserGranite,
		"granite-20b-fc":       ToolCallParserGranite20BFC,
		"granite4":             ToolCallParserGranite4,
		"hermes":               ToolCallParserHermes,
		"hunyuan_a13b":         ToolCallParserHermes,
		"internlm":             ToolCallParserInternLM,
		"jamba":                ToolCallParserJamba,
		"kimi_k2":              ToolCallParserKimiK2,
		"llama3_json":          ToolCallParserLlama3JSON,
		"llama4_pythonic":      ToolCallParserPythonic,
		"longcat":              ToolCallParserLongCat,
		"minimax":              ToolCallParserMiniMax,
		"mistral":              ToolCallParserMistral,
		"olmo3":                ToolCallParserOlmo3,
		"openai":               ToolCallParserOpenAI,
		"pythonic":             ToolCallParserPythonic,
		"qwen3_xml":            ToolCallParserQwen3XML,
		"qwen3xml":             ToolCallParserQwen3XML,
		"qwen3xml_tool_parser": ToolCallParserQwen3XML,
		"qwen3xml-tool-parser": ToolCallParserQwen3XML,
		"qwen3xml_parser":      ToolCallParserQwen3XML,
		"qwen_tool_parser":     ToolCallParserQwenTool,
		"pi-qwen-tool-parser":  ToolCallParserQwenTool,
		"xlam":                 ToolCallParserXLAM,
	}
	for name, want := range cases {
		if got := ParseToolCallParserKind(name); got != want {
			t.Fatalf("ParseToolCallParserKind(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestParseTextToolCallsVLLMJSONParserSupportsArrays(t *testing.T) {
	text := `noise [{"name":"first","arguments":{"a":1}},{"name":"second","parameters":{"b":"two"}}] done`
	got := parseTextToolCalls(text, ParseToolCallParserKind("xlam"))
	if len(got) != 2 {
		t.Fatalf("got %d calls: %+v", len(got), got)
	}
	if got[0].name != "first" || got[0].args != `{"a":1}` {
		t.Fatalf("first call = %+v", got[0])
	}
	if got[1].name != "second" || got[1].args != `{"b":"two"}` {
		t.Fatalf("second call = %+v", got[1])
	}
}

func TestParseTextToolCallsQwenToolParserSupportsPiDelimiterXML(t *testing.T) {
	start := toolparser.QwenToolCallStartDelimiter
	end := toolparser.QwenToolCallEndDelimiter
	text := `before ` + start + `<function_name>execute_command</function_name><parameters>{"command":"ls -la"}</parameters>` + end + ` after`
	got := parseTextToolCalls(text, ParseToolCallParserKind("pi-qwen-tool-parser"))
	if len(got) != 1 {
		t.Fatalf("got %d calls: %+v", len(got), got)
	}
	if got[0].name != "execute_command" || got[0].args != `{"command":"ls -la"}` {
		t.Fatalf("call = %+v", got[0])
	}
	stripped := stripAllToolCallMarkup(text)
	if strings.Contains(stripped, "function_name") || strings.Contains(stripped, start) || strings.Contains(stripped, end) {
		t.Fatalf("strip leaked markup: %q", stripped)
	}
	if strings.TrimSpace(stripped) != "before  after" {
		t.Fatalf("stripped = %q", stripped)
	}
}

func TestParseTextToolCallsVLLMXMLParserSupportsQwen3XML(t *testing.T) {
	text := `<tool_call><function=search><parameter=query>weather</parameter><parameter=limit>3</parameter></function></tool_call>`
	got := parseTextToolCalls(text, ParseToolCallParserKind("qwen3xml_tool_parser"))
	if len(got) != 1 {
		t.Fatalf("got %d calls: %+v", len(got), got)
	}
	if got[0].name != "search" {
		t.Fatalf("name = %q", got[0].name)
	}
	var args map[string]string
	if err := json.Unmarshal([]byte(got[0].args), &args); err != nil {
		t.Fatalf("args not JSON: %q: %v", got[0].args, err)
	}
	if args["query"] != "weather" || args["limit"] != "3" {
		t.Fatalf("args = %#v", args)
	}
}

func TestParseTextToolCallsVLLMXMLParserSkipsEmptyFunctionBlock(t *testing.T) {
	text := `<tool_call><function=read_file></function></tool_call>`
	got := parseTextToolCalls(text, ParseToolCallParserKind("qwen3xml_tool_parser"))
	if len(got) != 0 {
		t.Fatalf("got %+v; want no tool calls for empty XML function block", got)
	}
}

func TestParseTextToolCallsVLLMXMLParserSupportsLegacyNamedClosers(t *testing.T) {
	text := `<tool_call><function=search><parameter=query>weather</parameter=query><parameter=limit>3</parameter=limit></function=search></tool_call>`
	got := parseTextToolCalls(text, ParseToolCallParserKind("qwen3_xml"))
	if len(got) != 1 {
		t.Fatalf("got %d calls: %+v", len(got), got)
	}
	if got[0].name != "search" {
		t.Fatalf("name = %q", got[0].name)
	}
	var args map[string]string
	if err := json.Unmarshal([]byte(got[0].args), &args); err != nil {
		t.Fatalf("args not JSON: %q: %v", got[0].args, err)
	}
	if args["query"] != "weather" || args["limit"] != "3" {
		t.Fatalf("args = %#v", args)
	}
}

func TestParseTextToolCallsVLLMXMLParserSupportsLooseQwen3XML(t *testing.T) {
	text := `<TOOL_CALL>
  <function="search">
    <parameter="query">weather &amp; forecast</parameter>
    <parameter='limit'>3</parameter=LIMIT>
    <parameter=filters>{"unit":"celsius","days":2}</parameter>
  </FUNCTION=SEARCH>
</tool_call>`
	got := parseTextToolCalls(text, ParseToolCallParserKind("qwen3xml"))
	if len(got) != 1 {
		t.Fatalf("got %d calls: %+v", len(got), got)
	}
	if got[0].name != "search" {
		t.Fatalf("name = %q", got[0].name)
	}
	var args map[string]interface{}
	if err := json.Unmarshal([]byte(got[0].args), &args); err != nil {
		t.Fatalf("args not JSON: %q: %v", got[0].args, err)
	}
	if args["query"] != "weather & forecast" || args["limit"] != "3" {
		t.Fatalf("scalar args = %#v", args)
	}
	filters, ok := args["filters"].(map[string]interface{})
	if !ok || filters["unit"] != "celsius" || filters["days"] != float64(2) {
		t.Fatalf("filters arg = %#v", args["filters"])
	}
}

func TestParseTextToolCallsVLLMXMLParserSupportsMaskedProtocolFallback(t *testing.T) {
	text := `<|mask_start|>commentary<|mask_end|>
I will run the command.
<|mask_start|>bash<|mask_end|>
<|mask_start|>thinking<|mask_end|>
{"command":"cd /tmp && npm run web","description":"Launch web version","run_in_background":true}`
	got := parseTextToolCalls(text, ParseToolCallParserKind("qwen3xml"))
	if len(got) != 1 {
		t.Fatalf("got %d calls: %+v", len(got), got)
	}
	if got[0].name != "bash" {
		t.Fatalf("name = %q", got[0].name)
	}
	var args map[string]interface{}
	if err := json.Unmarshal([]byte(got[0].args), &args); err != nil {
		t.Fatalf("args not JSON: %q: %v", got[0].args, err)
	}
	if args["command"] != "cd /tmp && npm run web" || args["description"] != "Launch web version" || args["run_in_background"] != true {
		t.Fatalf("args = %#v", args)
	}
}

func TestParseTextToolCallsAutoSupportsMaskedProtocolFallback(t *testing.T) {
	text := `<|mask_start|>bash<|mask_end|>{"command":"pwd"}`
	got := parseTextToolCalls(text, ToolCallParserAuto)
	if len(got) != 1 || got[0].name != "bash" || got[0].args != `{"command":"pwd"}` {
		t.Fatalf("got %+v", got)
	}
}

func TestParseTextToolCallsVLLMPythonicParser(t *testing.T) {
	text := `assistant to=lookup_weather(city='Paris', units="metric", days=3, include_alerts=True)`
	got := parseTextToolCalls(text, ParseToolCallParserKind("llama4_pythonic"))
	if len(got) != 1 {
		t.Fatalf("got %d calls: %+v", len(got), got)
	}
	if got[0].name != "lookup_weather" {
		t.Fatalf("name = %q", got[0].name)
	}
	var args map[string]interface{}
	if err := json.Unmarshal([]byte(got[0].args), &args); err != nil {
		t.Fatalf("args not JSON: %q: %v", got[0].args, err)
	}
	if args["city"] != "Paris" || args["units"] != "metric" || args["days"] != float64(3) || args["include_alerts"] != true {
		t.Fatalf("args = %#v", args)
	}
}

func TestParseTextToolCallsVLLMTaggedParserFormats(t *testing.T) {
	cases := []struct {
		name     string
		parser   string
		text     string
		wantName string
		wantArgs string
	}{
		{"hermes", "hermes", `<tool_call>{"name":"weather","arguments":{"city":"Paris"}}</tool_call>`, "weather", `{"city":"Paris"}`},
		{"apertus", "apertus", `<|tools_prefix|>[{"weather":{"city":"Paris"}}]<|tools_suffix|>`, "weather", `{"city":"Paris"}`},
		{"mistral-v11", "mistral", `[TOOL_CALLS]weather{"city":"Paris"}`, "weather", `{"city":"Paris"}`},
		{"internlm", "internlm", `<|action_start|><|plugin|>{"name":"weather","parameters":{"city":"Paris"}}<|action_end|>`, "weather", `{"city":"Paris"}`},
		{"jamba", "jamba", `<tool_calls>[{"name":"weather","arguments":{"city":"Paris"}}]</tool_calls>`, "weather", `{"city":"Paris"}`},
		{"minimax", "minimax", `<tool_calls>{"name":"weather","arguments":{"city":"Paris"}}</tool_calls>`, "weather", `{"city":"Paris"}`},
		{"deepseek-v31", "deepseek_v31", `<｜tool▁calls▁begin｜><｜tool▁call▁begin｜>weather<｜tool▁sep｜>{"city":"Paris"}<｜tool▁call▁end｜><｜tool▁calls▁end｜>`, "weather", `{"city":"Paris"}`},
		{"kimi", "kimi_k2", `<|tool_calls_section_begin|><|tool_call_begin|>functions.weather:0<|tool_call_argument_begin|>{"city":"Paris"}<|tool_call_end|>`, "weather", `{"city":"Paris"}`},
		{"functiongemma", "functiongemma", `<start_function_call>call:weather{city:<escape>Paris<escape>}<end_function_call>`, "weather", `{"city":"Paris"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseTextToolCalls(tc.text, ParseToolCallParserKind(tc.parser))
			if len(got) != 1 {
				t.Fatalf("got %d calls: %+v", len(got), got)
			}
			if got[0].name != tc.wantName || got[0].args != tc.wantArgs {
				t.Fatalf("call = %+v, want %s %s", got[0], tc.wantName, tc.wantArgs)
			}
		})
	}
}

func TestQwenReasoningTaggedContentSplitsAcrossStreamingChunks(t *testing.T) {
	client := &Client{toolCallParser: ToolCallParserQwen3XML}
	events := make(chan types.AssistantEvent, 32)
	var currentText strings.Builder
	var promptTokens int
	var completionTokens int
	var stopReasonEmitted bool
	var qwenState qwenReasoningTagStreamState
	toolCalls := map[uint32]*openAICompatibleToolCallState{}
	emitted := map[string]struct{}{}

	chunks := []string{
		`{"choices":[{"delta":{"content":"<thi"}}]}`,
		`{"choices":[{"delta":{"content":"nk>plan"}}]}`,
		`{"choices":[{"delta":{"content":"ning</thi"}}]}`,
		`{"choices":[{"delta":{"content":"nk>answer"},"finish_reason":"stop"}]}`,
	}
	var textForwarder streamDeltaForwarder
	var reasoningForwarder streamDeltaForwarder
	for _, chunk := range chunks {
		if err := client.processOpenAICompatibleChunk(chunk, "", events, &currentText, &promptTokens, &completionTokens, &stopReasonEmitted, &qwenState, toolCalls, emitted, &textForwarder, &reasoningForwarder); err != nil {
			t.Fatalf("processOpenAICompatibleChunk(%s): %v", chunk, err)
		}
	}
	flushQwenReasoningTaggedContent(events, &currentText, &qwenState)
	close(events)

	var reasoning strings.Builder
	var text strings.Builder
	for event := range events {
		switch event.Type {
		case types.EventReasoningDelta:
			reasoning.WriteString(event.TextDelta)
		case types.EventTextDelta:
			text.WriteString(event.TextDelta)
		}
	}
	if got := reasoning.String(); got != "planning" {
		t.Fatalf("reasoning = %q, want planning", got)
	}
	if got := text.String(); got != "answer" {
		t.Fatalf("text = %q, want answer", got)
	}
	if got := currentText.String(); got != "planninganswer" {
		t.Fatalf("currentText = %q, want planninganswer", got)
	}
}

func TestQwenToolCallFunctionBlocksSplitAcrossStreamingChunks(t *testing.T) {
	client := &Client{toolCallParser: ToolCallParserQwen3XML}
	events := make(chan types.AssistantEvent, 32)
	var currentText strings.Builder
	var promptTokens int
	var completionTokens int
	var stopReasonEmitted bool
	var qwenState qwenReasoningTagStreamState
	toolCalls := map[uint32]*openAICompatibleToolCallState{}
	emitted := map[string]struct{}{}

	chunks := []string{
		`{"choices":[{"delta":{"content":"Before <func"}}]}`,
		`{"choices":[{"delta":{"content":"tion=bash><parameter=command>git status"}}]}`,
		`{"choices":[{"delta":{"content":"</parameter=command></function=bash> after"},"finish_reason":"stop"}]}`,
	}
	var textForwarder streamDeltaForwarder
	var reasoningForwarder streamDeltaForwarder
	for _, chunk := range chunks {
		if err := client.processOpenAICompatibleChunk(chunk, "", events, &currentText, &promptTokens, &completionTokens, &stopReasonEmitted, &qwenState, toolCalls, emitted, &textForwarder, &reasoningForwarder); err != nil {
			t.Fatalf("processOpenAICompatibleChunk(%s): %v", chunk, err)
		}
	}
	flushQwenReasoningTaggedContent(events, &currentText, &qwenState)
	maybeExtractToolCallsFromText(events, currentText.String(), client.toolCallParser, toolCalls, emitted)
	close(events)

	var text strings.Builder
	var toolEvents []types.AssistantEvent
	for event := range events {
		switch event.Type {
		case types.EventTextDelta:
			text.WriteString(event.TextDelta)
		case types.EventToolUse:
			toolEvents = append(toolEvents, event)
		case "error":
			t.Fatalf("unexpected error event: %s", event.TextDelta)
		}
	}
	if got := text.String(); got != "Before  after" {
		t.Fatalf("text = %q, want %q", got, "Before  after")
	}
	if strings.Contains(text.String(), "<func") || strings.Contains(text.String(), "function=bash") || strings.Contains(text.String(), "git status") {
		t.Fatalf("visible text leaked raw tool call XML: %q", text.String())
	}
	if got := currentText.String(); got != "Before <function=bash><parameter=command>git status</parameter=command></function=bash> after" {
		t.Fatalf("currentText = %q", got)
	}
	if len(toolEvents) != 1 {
		t.Fatalf("tool events = %#v; want one extracted tool call", toolEvents)
	}
	if got := toolEvents[0]; got.ToolName != "bash" || got.ToolInput != `{"command":"git status"}` {
		t.Fatalf("tool event = %+v; want bash git status", got)
	}
}

func TestQwenReasoningTaggedContentLeavesOtherParsersUntouched(t *testing.T) {
	client := &Client{toolCallParser: ToolCallParserAuto}
	events := make(chan types.AssistantEvent, 8)
	var currentText strings.Builder
	var promptTokens int
	var completionTokens int
	var stopReasonEmitted bool
	var qwenState qwenReasoningTagStreamState
	toolCalls := map[uint32]*openAICompatibleToolCallState{}
	emitted := map[string]struct{}{}

	chunk := `{"choices":[{"delta":{"content":"<think>planning</think>answer"},"finish_reason":"stop"}]}`
	var textForwarder streamDeltaForwarder
	var reasoningForwarder streamDeltaForwarder
	if err := client.processOpenAICompatibleChunk(chunk, "", events, &currentText, &promptTokens, &completionTokens, &stopReasonEmitted, &qwenState, toolCalls, emitted, &textForwarder, &reasoningForwarder); err != nil {
		t.Fatalf("processOpenAICompatibleChunk: %v", err)
	}
	close(events)

	var text strings.Builder
	var reasoning strings.Builder
	for event := range events {
		switch event.Type {
		case types.EventTextDelta:
			text.WriteString(event.TextDelta)
		case types.EventReasoningDelta:
			reasoning.WriteString(event.TextDelta)
		}
	}
	if got := text.String(); got != "<think>planning</think>answer" {
		t.Fatalf("text = %q, want raw tagged content", got)
	}
	if got := reasoning.String(); got != "" {
		t.Fatalf("reasoning = %q, want empty", got)
	}
}

// TestProcessOpenAICompatibleChunkDeduplicatesCumulativeReasoningSnapshots
// guards against the thinking-block duplication bug where an OpenAI-compatible
// adapter sends reasoning_content as a cumulative snapshot on every chunk.
// Without dedup, Flutter appends each snapshot and the thinking block displays
// stacked supersets ("Now" / "Now I can see" / "Now I can see the").
func TestProcessOpenAICompatibleChunkDeduplicatesCumulativeReasoningSnapshots(t *testing.T) {
	client := &Client{}
	events := make(chan types.AssistantEvent, 16)
	var currentText strings.Builder
	var promptTokens, completionTokens int
	var stopReasonEmitted bool
	qwenState := &qwenReasoningTagStreamState{}
	toolCalls := map[uint32]*openAICompatibleToolCallState{}
	emitted := map[string]struct{}{}
	var textForwarder streamDeltaForwarder
	var reasoningForwarder streamDeltaForwarder

	// Each chunk carries a cumulative snapshot of the reasoning so far, exactly
	// like the reported bug: "Now", "Now I can see the", "Now I can see the structure".
	chunks := []string{
		`{"choices":[{"delta":{"reasoning_content":"Now"}}]}`,
		`{"choices":[{"delta":{"reasoning_content":"Now I can see the"}}]}`,
		`{"choices":[{"delta":{"reasoning_content":"Now I can see the structure"}}]}`,
		`{"choices":[{"delta":{"reasoning_content":"Now I can see the structure."},"finish_reason":"stop"}]}`,
	}
	for _, chunk := range chunks {
		if err := client.processOpenAICompatibleChunk(chunk, "", events, &currentText, &promptTokens, &completionTokens, &stopReasonEmitted, qwenState, toolCalls, emitted, &textForwarder, &reasoningForwarder); err != nil {
			t.Fatalf("processOpenAICompatibleChunk(%s): %v", chunk, err)
		}
	}
	close(events)

	var reasoning strings.Builder
	for event := range events {
		if event.Type == types.EventReasoningDelta {
			reasoning.WriteString(event.TextDelta)
		}
	}
	want := "Now I can see the structure."
	if got := reasoning.String(); got != want {
		t.Fatalf("reasoning = %q, want %q (no stacked supersets)", got, want)
	}
}

// TestProcessOpenAICompatibleChunkDeduplicatesCumulativeTextSnapshots guards
// against vLLM/OpenAI-compatible adapters that send delta.content as the full
// text-so-far on every chunk instead of only the new suffix.
func TestProcessOpenAICompatibleChunkDeduplicatesCumulativeTextSnapshots(t *testing.T) {
	client := &Client{}
	events := make(chan types.AssistantEvent, 16)
	var currentText strings.Builder
	var promptTokens, completionTokens int
	var stopReasonEmitted bool
	qwenState := &qwenReasoningTagStreamState{}
	toolCalls := map[uint32]*openAICompatibleToolCallState{}
	emitted := map[string]struct{}{}
	var textForwarder streamDeltaForwarder
	var reasoningForwarder streamDeltaForwarder

	chunks := []string{
		`{"choices":[{"delta":{"content":"Let me"}}]}`,
		`{"choices":[{"delta":{"content":"Let me search"}}]}`,
		`{"choices":[{"delta":{"content":"Let me search now."},"finish_reason":"stop"}]}`,
	}
	for _, chunk := range chunks {
		if err := client.processOpenAICompatibleChunk(chunk, "", events, &currentText, &promptTokens, &completionTokens, &stopReasonEmitted, qwenState, toolCalls, emitted, &textForwarder, &reasoningForwarder); err != nil {
			t.Fatalf("processOpenAICompatibleChunk(%s): %v", chunk, err)
		}
	}
	close(events)

	var text strings.Builder
	for event := range events {
		if event.Type == types.EventTextDelta {
			text.WriteString(event.TextDelta)
		}
	}
	if got, want := text.String(), "Let me search now."; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	if got, want := currentText.String(), "Let me search now."; got != want {
		t.Fatalf("currentText = %q, want %q", got, want)
	}
}

func TestProcessOpenAICompatibleChunkDeduplicatesRepeatedAssistantText(t *testing.T) {
	client := &Client{}
	events := make(chan types.AssistantEvent, 16)
	var currentText strings.Builder
	var promptTokens, completionTokens int
	var stopReasonEmitted bool
	qwenState := &qwenReasoningTagStreamState{}
	toolCalls := map[uint32]*openAICompatibleToolCallState{}
	emitted := map[string]struct{}{}
	var textForwarder streamDeltaForwarder
	var reasoningForwarder streamDeltaForwarder

	chunks := []string{
		`{"choices":[{"delta":{"content":"Let me look at the file icon mapping domain and how icons are rendered in the UI for tool calls. Let me look at the file icon mapping domain and how icons are rendered in the UI for tool calls."}}]}`,
		`{"choices":[{"delta":{"content":" Now let me update the inline artifact file link to include an icon: Now let me update the inline artifact file link to include an icon:"},"finish_reason":"stop"}]}`,
	}
	for _, chunk := range chunks {
		if err := client.processOpenAICompatibleChunk(chunk, "", events, &currentText, &promptTokens, &completionTokens, &stopReasonEmitted, qwenState, toolCalls, emitted, &textForwarder, &reasoningForwarder); err != nil {
			t.Fatalf("processOpenAICompatibleChunk(%s): %v", chunk, err)
		}
	}
	close(events)

	var text strings.Builder
	for event := range events {
		if event.Type == types.EventTextDelta {
			text.WriteString(event.TextDelta)
		}
	}
	want := "Let me look at the file icon mapping domain and how icons are rendered in the UI for tool calls. Now let me update the inline artifact file link to include an icon:"
	if got := strings.Join(strings.Fields(text.String()), " "); got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	if got := strings.Join(strings.Fields(currentText.String()), " "); got != want {
		t.Fatalf("currentText = %q, want %q", got, want)
	}
}

// TestProcessOpenAICompatibleChunkPreservesTrueReasoningDeltas verifies the
// forwarder does not corrupt streams that already send true incremental deltas.
func TestProcessOpenAICompatibleChunkPreservesTrueReasoningDeltas(t *testing.T) {
	client := &Client{}
	events := make(chan types.AssistantEvent, 16)
	var currentText strings.Builder
	var promptTokens, completionTokens int
	var stopReasonEmitted bool
	qwenState := &qwenReasoningTagStreamState{}
	toolCalls := map[uint32]*openAICompatibleToolCallState{}
	emitted := map[string]struct{}{}
	var textForwarder streamDeltaForwarder
	var reasoningForwarder streamDeltaForwarder

	chunks := []string{
		`{"choices":[{"delta":{"reasoning_content":"Now "}}]}`,
		`{"choices":[{"delta":{"reasoning_content":"I can "}}]}`,
		`{"choices":[{"delta":{"reasoning_content":"see the structure."},"finish_reason":"stop"}]}`,
	}
	for _, chunk := range chunks {
		if err := client.processOpenAICompatibleChunk(chunk, "", events, &currentText, &promptTokens, &completionTokens, &stopReasonEmitted, qwenState, toolCalls, emitted, &textForwarder, &reasoningForwarder); err != nil {
			t.Fatalf("processOpenAICompatibleChunk(%s): %v", chunk, err)
		}
	}
	close(events)

	var reasoning strings.Builder
	for event := range events {
		if event.Type == types.EventReasoningDelta {
			reasoning.WriteString(event.TextDelta)
		}
	}
	want := "Now I can see the structure."
	if got := reasoning.String(); got != want {
		t.Fatalf("reasoning = %q, want %q", got, want)
	}
}

func TestOpenAIResponsesInputHoistsSystemMessages(t *testing.T) {
	messages := []types.ConversationMessage{
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "first"}}},
		{Role: types.MessageRoleAssistant, Blocks: []types.ContentBlock{{Type: "text", Text: "done"}}},
		{Role: types.MessageRoleSystem, Blocks: []types.ContentBlock{{Type: "text", Text: "late system"}}},
		{Role: types.MessageRoleUser, Blocks: []types.ContentBlock{{Type: "text", Text: "next"}}},
	}
	input := openAIResponsesInput(messages)
	if len(input) != 4 {
		t.Fatalf("len(input) = %d, want 4: %#v", len(input), input)
	}
	for i, item := range input {
		role, _ := item["role"].(string)
		if i == 0 {
			if role != "system" || item["content"] != "late system" {
				t.Fatalf("first input item = %#v, want late system first", item)
			}
		} else if role == "system" {
			t.Fatalf("system message at index %d after normalization: %#v", i, item)
		}
	}
}

func TestValueLooksVLLMGoAI(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"vllm-goai", true},
		{"vllm_goai", true},
		{"goai-vllm", true},
		{" GoAI VLLM ", true},
		{"vllm", false},
		{"openai-compatible", false},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			if got := valueLooksVLLMGoAI(tt.value); got != tt.want {
				t.Fatalf("valueLooksVLLMGoAI(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestValueLooksVLLMDetectsDescriptiveLabels(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"vllm", true},
		{"vllm-local", true},
		{"vLLM Qwen3.6 35B A3B NVFP4", true},
		{"Local vLLM Provider", true},
		{"openai-compatible", false},
		{"lmstudio", false},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			if got := valueLooksVLLM(tt.value); got != tt.want {
				t.Fatalf("valueLooksVLLM(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestNewClientTreatsDescriptiveVLLMEndpointTypeAsOpenAICompatible(t *testing.T) {
	providerID := "local-qwen"
	model := "nvidia/Qwen3.6-35B-A3B-NVFP4"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &providerID,
			Providers: map[string]config.ProviderEndpointConfig{
				providerID: {
					Type:    "vLLM Qwen3.6 35B A3B NVFP4",
					BaseURL: "http://192.168.100.103:8000/v1",
					Auth:    "none",
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.Provider() != config.ProviderOpenAI {
		t.Fatalf("Provider = %v, want openai", client.Provider())
	}
	if client.OpenAIAPI() != "chat_completions" {
		t.Fatalf("OpenAIAPI = %q, want chat_completions", client.OpenAIAPI())
	}
	if client.toolCallParser != ToolCallParserQwen3XML {
		t.Fatalf("toolCallParser = %q, want qwen3 XML", client.toolCallParser)
	}
}

func TestVLLMConfiguredNoToolStreamSendsTemplateThinkingOffAndEmitsText(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	var requestBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("request path = %q, want /v1/chat/completions", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"role":"assistant","content":""},"finish_reason":null}]}`+"\n\n")
		_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"vllm smoke ok"},"finish_reason":null}]}`+"\n\n")
		_, _ = io.WriteString(w, `data: {"choices":[{"delta":{},"finish_reason":"stop"}]}`+"\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	providerID := "vllm"
	model := "nvidia/Qwen3.6-35B-A3B-NVFP4"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			Model:           &model,
			DefaultProvider: &providerID,
			Providers: map[string]config.ProviderEndpointConfig{
				providerID: {
					Type:           "vllm",
					BaseURL:        server.URL + "/v1",
					OpenAIAPI:      "chat_completions",
					Auth:           "none",
					Local:          true,
					ToolCallParser: "qwen3_xml",
					ChatTemplateKwargs: map[string]interface{}{
						"enable_thinking": false,
					},
				},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	events, err := client.SendMessage(context.Background(), []types.ConversationMessage{types.NewUserText("say hello")}, SendOptions{MaxTokens: 64})
	if err != nil {
		t.Fatalf("SendMessage error: %v", err)
	}
	var text strings.Builder
	for event := range events {
		if event.Type == "error" {
			t.Fatalf("unexpected stream error: %s", event.TextDelta)
		}
		if event.IsText() {
			text.WriteString(event.TextDelta)
		}
	}
	if got := text.String(); got != "vllm smoke ok" {
		t.Fatalf("streamed text = %q, want vllm smoke ok", got)
	}
	kwargs, _ := requestBody["chat_template_kwargs"].(map[string]interface{})
	if kwargs == nil {
		t.Fatalf("chat_template_kwargs missing from vLLM stream request: %#v", requestBody)
	}
	if got := kwargs["enable_thinking"]; got != false {
		t.Fatalf("chat_template_kwargs.enable_thinking = %#v, want false; request=%#v", got, requestBody)
	}
}

func TestClientVLLMGoAIProviderRouting(t *testing.T) {
	t.Setenv("VLLM_BASE_URL", "")
	t.Setenv("VLLM_API_KEY", "")
	providerID := "local-goai"
	model := "nvidia/Qwen3.6-35B-A3B-NVFP4"
	baseURL := "http://provider.example.test/v1"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerID,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				providerID: {Type: "vllm-goai", BaseURL: baseURL},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if client.Provider() != config.ProviderOpenAI {
		t.Fatalf("Provider = %v, want openai", client.Provider())
	}
	if !client.goaiVLLMAPI {
		t.Fatal("goaiVLLMAPI = false, want true")
	}
	if !client.UsesLocalOpenAICompatibleAPI() {
		t.Fatal("UsesLocalOpenAICompatibleAPI = false, want true")
	}
	if client.OpenAIAPI() != "chat_completions" {
		t.Fatalf("OpenAIAPI = %q, want chat_completions", client.OpenAIAPI())
	}
	if client.BaseURL() != baseURL {
		t.Fatalf("BaseURL = %q, want provider base URL %q", client.BaseURL(), baseURL)
	}
}

func TestClientVLLMGoAIEnvBaseURLWhenNoExplicitBaseURL(t *testing.T) {
	t.Setenv("VLLM_BASE_URL", "http://env-vllm.example.test/v1")
	providerID := "local-goai"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerID,
			Providers: map[string]config.ProviderEndpointConfig{
				providerID: {Type: "goai-vllm"},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if !client.goaiVLLMAPI {
		t.Fatal("goaiVLLMAPI = false, want true")
	}
	if client.BaseURL() != "http://env-vllm.example.test/v1" {
		t.Fatalf("BaseURL = %q, want VLLM_BASE_URL", client.BaseURL())
	}
}

func TestClientVLLMGoAIEmptyAPIKeyOmitted(t *testing.T) {
	t.Setenv("VLLM_API_KEY", "")
	providerID := "vllm_goai"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerID,
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	if !client.goaiVLLMAPI {
		t.Fatal("goaiVLLMAPI = false, want true")
	}
	if got := client.providerBearerToken(); got != "" {
		t.Fatalf("providerBearerToken = %q, want empty", got)
	}
}

func TestClientVLLMStreamingRequestIncludesUsageOptions(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")
	providerName := "local-vllm"
	model := "Qwen/Qwen2.5-Coder-7B-Instruct"
	cfg := &config.RuntimeConfig{
		Merged: map[string]interface{}{},
		FeatureConfig: config.RuntimeFeatureConfig{
			DefaultProvider: &providerName,
			Model:           &model,
			Providers: map[string]config.ProviderEndpointConfig{
				providerName: {Type: "vllm", BaseURL: "http://127.0.0.1:8000/v1", Auth: "none", Enabled: boolPtr(true)},
			},
		},
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	body, err := client.buildRequest([]types.ConversationMessage{types.NewUserText("hello")}, SendOptions{MaxTokens: 16})
	if err != nil {
		t.Fatalf("buildRequest error: %v", err)
	}
	var req map[string]interface{}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	streamOptions, ok := req["stream_options"].(map[string]interface{})
	if !ok || streamOptions["include_usage"] != true {
		t.Fatalf("stream_options = %#v, want include_usage=true; body=%s", req["stream_options"], body)
	}
	if _, ok := req["prompt_cache_key"]; ok {
		t.Fatalf("vLLM streaming request must not include prompt_cache_key: %v", req)
	}
}

func TestSetChatTemplateKwargPreservesExistingKwargs(t *testing.T) {
	body := map[string]interface{}{
		"chat_template_kwargs": map[string]interface{}{
			"add_generation_prompt": true,
		},
	}
	setChatTemplateKwarg(body, "enable_thinking", false)
	kwargs, _ := body["chat_template_kwargs"].(map[string]interface{})
	if kwargs == nil {
		t.Fatalf("chat_template_kwargs missing after set: %#v", body)
	}
	if got := kwargs["add_generation_prompt"]; got != true {
		t.Fatalf("existing kwarg add_generation_prompt = %#v, want true", got)
	}
	if got := kwargs["enable_thinking"]; got != false {
		t.Fatalf("enable_thinking = %#v, want false", got)
	}
}

func TestSetChatTemplateKwargCreatesKwargs(t *testing.T) {
	body := map[string]interface{}{}
	setChatTemplateKwarg(body, "enable_thinking", false)
	kwargs, _ := body["chat_template_kwargs"].(map[string]interface{})
	if kwargs == nil {
		t.Fatalf("chat_template_kwargs missing after set: %#v", body)
	}
	if got := kwargs["enable_thinking"]; got != false {
		t.Fatalf("enable_thinking = %#v, want false", got)
	}
}
