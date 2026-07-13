// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

const providerModelListLimit = 40

// Client.providerModelSelectionError implements the provider model selection error operation
// for the Client receiver.
func (c *Client) providerModelSelectionError(ctx context.Context, status int, body []byte, requestedModel string) string {
	bodyText := strings.TrimSpace(string(body))
	if !looksLikeProviderModelSelectionError(status, bodyText, requestedModel) {
		return fmt.Sprintf("HTTP %d: %s", status, bodyText)
	}

	message := providerErrorMessageFromBody(body)
	if message == "" {
		message = bodyText
	}
	if strings.TrimSpace(requestedModel) == "" {
		requestedModel = c.model
	}

	models, listErr := c.fetchProviderModels(ctx)
	var out strings.Builder
	fmt.Fprintf(&out, "Model %q is not available from %s.\n", requestedModel, c.providerDisplayName())
	if message != "" {
		fmt.Fprintf(&out, "Provider message: %s\n", message)
	}
	if listErr != nil {
		fmt.Fprintf(&out, "Could not fetch provider model list: %v", listErr)
		return strings.TrimSpace(out.String())
	}
	if len(models) == 0 {
		out.WriteString("Provider model list was empty.")
		return strings.TrimSpace(out.String())
	}

	display := bestProviderModelChoices(requestedModel, models, providerModelListLimit)
	fmt.Fprintf(&out, "Available models from %s", c.providerDisplayName())
	if len(display) < len(models) {
		fmt.Fprintf(&out, " (showing %d of %d)", len(display), len(models))
	}
	out.WriteString(":\n")
	for _, model := range display {
		fmt.Fprintf(&out, "  - %s\n", model)
	}
	out.WriteString("Update `model` in settings.json or run with `--model <one-of-these>`.")
	return strings.TrimRight(out.String(), "\n")
}

// looksLikeProviderModelSelectionError implements the looks like provider model selection
// error operation.
func looksLikeProviderModelSelectionError(status int, bodyText string, requestedModel string) bool {
	if status != http.StatusBadRequest && status != http.StatusNotFound && status != http.StatusUnprocessableEntity {
		return false
	}
	lower := strings.ToLower(bodyText)
	if !strings.Contains(lower, "model") {
		return false
	}
	for _, marker := range []string{
		"model_not_found",
		"model not found",
		"not found",
		"does not exist",
		"do not have access",
		"not available",
		"unknown model",
		"invalid model",
		"no such model",
		"unsupported model",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	if requested := strings.ToLower(strings.TrimSpace(requestedModel)); requested != "" {
		return strings.Contains(lower, requested)
	}
	return false
}

// Client.fetchProviderModels implements the fetch provider models operation for the Client receiver.
func (c *Client) fetchProviderModels(ctx context.Context) ([]string, error) {
	if c == nil {
		return nil, fmt.Errorf("api client is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	endpoint := c.providerModelsEndpoint()
	models, body, status, err := c.fetchProviderModelsFromEndpoint(ctx, endpoint)
	if err == nil {
		return models, nil
	}
	if shouldRetryProviderModelsWithClientVersion(status, body, endpoint) {
		models, _, _, retryErr := c.fetchProviderModelsFromEndpoint(ctx, endpointWithClientVersion(endpoint))
		if retryErr == nil {
			return models, nil
		}
	}
	return nil, err
}

// Client.fetchProviderModelsFromEndpoint implements the fetch provider models from endpoint
// operation for the Client receiver.
func (c *Client) fetchProviderModelsFromEndpoint(ctx context.Context, endpoint string) ([]string, []byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, nil, 0, err
	}
	c.applyProviderModelListHeaders(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, 0, err
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if readErr != nil {
		return nil, body, resp.StatusCode, readErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := strings.TrimSpace(string(body))
		if detail != "" {
			return nil, body, resp.StatusCode, fmt.Errorf("HTTP %d: %s", resp.StatusCode, detail)
		}
		return nil, body, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	models := parseProviderModelIDs(body)
	sort.Strings(models)
	return models, body, resp.StatusCode, nil
}

// ProviderModels returns model IDs advertised by the active provider's models endpoint.
func (c *Client) ProviderModels(ctx context.Context) ([]string, error) {
	return c.fetchProviderModels(ctx)
}

// FetchProviderModelsForEndpoint returns model IDs advertised by an explicit
// provider endpoint. It intentionally uses the endpoint base URL as-is instead
// of applying process-level provider base URL overrides.
func FetchProviderModelsForEndpoint(ctx context.Context, endpoint config.ProviderEndpointConfig, timeout time.Duration) ([]string, error) {
	baseURL := strings.TrimSpace(endpoint.BaseURL)
	provider, explicitProvider := providerFromEndpointType(endpoint.Type)
	if !explicitProvider {
		if inferred, ok := providerFromEndpointBaseURL(baseURL); ok {
			provider = inferred
		}
	}
	authSettings := clientAuthSettings{apiKeyEnvironment: defaultProviderAPIKeyEnvironment(provider, endpoint.OpenAIAPI)}
	authSettings.mergeProvider(endpoint)
	authSettings.inferOAuthFromAlias(endpoint.Type)
	authSettings.inferLMStudioFromAlias(endpoint.Type)
	authSettings.inferVMLXFromAlias(endpoint.Type)
	authSettings.finalizeProviderDefaults()
	authSettings.normalizeForProvider(provider)
	if shouldUseOpenAICodexBackend(provider, baseURL, authSettings, &endpoint, nil) {
		baseURL = openAICodexBackendBaseURL
	}
	if baseURL == "" {
		return nil, fmt.Errorf("provider base URL is required")
	}
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	client := &Client{
		httpClient:        newSharedHTTPClient(timeout),
		provider:          provider,
		baseURL:           baseURL,
		openAIAPI:         resolveOpenAIAPI(provider, baseURL, authSettings),
		apiKey:            authSettings.apiKey,
		apiKeyEnvironment: authSettings.apiKeyEnvironment,
		authMode:          authSettings.authMode,
		oauthProvider:     authSettings.oauthProvider,
		oauthTokenEnv:     authSettings.oauthTokenEnv,
		oauthTokenPath:    authSettings.oauthTokenPath,
		vmlxAPI:           authSettings.vmlxAPI,
	}
	return client.ProviderModels(ctx)
}

// Client.providerModelsEndpoint implements the provider models endpoint operation for the
// Client receiver.
func (c *Client) providerModelsEndpoint() string {
	base := providerModelListBaseURL(c.baseURL)
	if c.usesLMStudioAPI() {
		return lmStudioModelsEndpoint(base)
	}
	if c.usesVMLXAPI() {
		return endpointWithClientVersion(base + "/models")
	}
	if c.provider == config.ProviderAnthropic {
		if strings.HasSuffix(base, "/v1") {
			return base + "/models"
		}
		return base + "/v1/models"
	}
	return openAICompatibleModelsEndpoint(base)
}

func providerModelListBaseURL(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	lower := strings.ToLower(base)
	for _, suffix := range []string{"/chat/completions", "/completions", "/responses"} {
		if strings.HasSuffix(lower, suffix) {
			return strings.TrimRight(base[:len(base)-len(suffix)], "/")
		}
	}
	return base
}

// Client.usesVMLXAPI implements the uses vmlxapi operation for the Client receiver.
func (c *Client) usesVMLXAPI() bool {
	return c != nil && c.provider == config.ProviderOpenAI && c.vmlxAPI
}

// vmlxModelsEndpoint implements the vmlx models endpoint operation.
func vmlxModelsEndpoint(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = DefaultVMLXBaseURL
	}
	endpoint := base + "/models"
	parsed, err := url.Parse(endpoint)
	if err != nil {
		separator := "?"
		if strings.Contains(endpoint, "?") {
			separator = "&"
		}
		return endpoint + separator + "client_version=" + url.QueryEscape(DefaultVMLXClientVersion)
	}
	query := parsed.Query()
	if strings.TrimSpace(query.Get("client_version")) == "" {
		query.Set("client_version", DefaultVMLXClientVersion)
	}
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// endpointWithClientVersion returns endpoint with a default client_version query parameter.
func endpointWithClientVersion(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		separator := "?"
		if strings.Contains(endpoint, "?") {
			separator = "&"
		}
		return endpoint + separator + "client_version=" + url.QueryEscape(DefaultVMLXClientVersion)
	}
	query := parsed.Query()
	if strings.TrimSpace(query.Get("client_version")) == "" {
		query.Set("client_version", DefaultVMLXClientVersion)
	}
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// shouldRetryProviderModelsWithClientVersion detects vMLX-compatible model listing errors
// emitted by providers that require the client_version query parameter even when configured
// as a generic OpenAI-compatible endpoint.
func shouldRetryProviderModelsWithClientVersion(status int, body []byte, endpoint string) bool {
	if status < 400 || status >= 500 {
		return false
	}
	if strings.TrimSpace(endpoint) == "" || strings.TrimSpace(endpointWithClientVersion(endpoint)) == strings.TrimSpace(endpoint) {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(string(body)))
	return strings.Contains(lower, "client_version") && strings.Contains(lower, "missing")
}

// Client.applyProviderModelListHeaders implements the apply provider model list headers
// operation for the Client receiver.
func (c *Client) applyProviderModelListHeaders(req *http.Request) {
	switch c.provider {
	case config.ProviderAnthropic:
		req.Header.Set("anthropic-version", "2023-06-01")
		if apiKey := c.providerAPIKey(); apiKey != "" {
			req.Header.Set("x-api-key", apiKey)
		} else if auth, authErr := AuthSourceFromEnvOrSaved(); authErr == nil && auth != nil {
			auth.ApplyHeaders(req)
		}
	default:
		if bearer := c.providerBearerToken(); bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
	}
}

// parseProviderModelIDs implements the parse provider model i ds operation.
func parseProviderModelIDs(body []byte) []string {
	var raw interface{}
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.UseNumber()
	if err := decoder.Decode(&raw); err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		out = append(out, value)
	}
	var walk func(interface{})
	walk = func(value interface{}) {
		switch v := value.(type) {
		case []interface{}:
			for _, item := range v {
				walk(item)
			}
		case map[string]interface{}:
			for _, key := range []string{"id", "key", "model", "name"} {
				if text, ok := v[key].(string); ok {
					add(text)
					return
				}
			}
			for _, key := range []string{"data", "models", "loaded_instances"} {
				if nested, ok := v[key]; ok {
					walk(nested)
				}
			}
		case string:
			add(v)
		}
	}
	walk(raw)
	sort.Strings(out)
	return out
}

// bestProviderModelChoices implements the best provider model choices operation.
func bestProviderModelChoices(requested string, models []string, limit int) []string {
	models = uniqueSortedModels(models)
	if limit <= 0 || len(models) <= limit {
		return models
	}
	requested = strings.ToLower(strings.TrimSpace(requested))
	if requested == "" {
		return append([]string(nil), models[:limit]...)
	}
	type scoredModel struct {
		model string
		score int
	}
	scored := make([]scoredModel, 0, len(models))
	for _, model := range models {
		scored = append(scored, scoredModel{model: model, score: modelChoiceScore(requested, strings.ToLower(model))})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score < scored[j].score
		}
		return scored[i].model < scored[j].model
	})
	out := make([]string, 0, limit)
	for i := 0; i < len(scored) && len(out) < limit; i++ {
		out = append(out, scored[i].model)
	}
	return out
}

// uniqueSortedModels implements the unique sorted models operation.
func uniqueSortedModels(models []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(models))
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" || seen[model] {
			continue
		}
		seen[model] = true
		out = append(out, model)
	}
	sort.Strings(out)
	return out
}

// modelChoiceScore implements the model choice score operation.
func modelChoiceScore(requested, candidate string) int {
	if candidate == requested {
		return 0
	}
	if strings.Contains(candidate, requested) || strings.Contains(requested, candidate) {
		return 1
	}
	requestFamily := modelFamily(requested)
	candidateFamily := modelFamily(candidate)
	if requestFamily != "" && requestFamily == candidateFamily {
		return 2
	}
	return 10 + levenshteinDistanceBounded(requested, candidate, 64)
}

// modelFamily implements the model family operation.
func modelFamily(model string) string {
	model = strings.TrimLeft(strings.ToLower(strings.TrimSpace(model)), "-_/ ")
	if model == "" {
		return ""
	}
	for _, sep := range []string{"-", "_", "/", ":"} {
		if idx := strings.Index(model, sep); idx > 0 {
			return model[:idx]
		}
	}
	return model
}

// levenshteinDistanceBounded implements the levenshtein distance bounded operation.
func levenshteinDistanceBounded(a, b string, maxLen int) int {
	ar := []rune(a)
	br := []rune(b)
	if maxLen > 0 {
		if len(ar) > maxLen {
			ar = ar[:maxLen]
		}
		if len(br) > maxLen {
			br = br[:maxLen]
		}
	}
	if len(ar) == 0 {
		return len(br)
	}
	if len(br) == 0 {
		return len(ar)
	}
	prev := make([]int, len(br)+1)
	curr := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		curr[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 0
			if ar[i-1] != br[j-1] {
				cost = 1
			}
			curr[j] = minInt(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(br)]
}

// minInt implements the min int operation.
func minInt(first int, rest ...int) int {
	min := first
	for _, value := range rest {
		if value < min {
			min = value
		}
	}
	return min
}

// Client.providerDisplayName implements the provider display name operation for the Client receiver.
func (c *Client) providerDisplayName() string {
	if c == nil {
		return "provider"
	}
	switch c.provider {
	case config.ProviderAnthropic:
		return "Anthropic"
	case config.ProviderOpenAI:
		if c.usesLMStudioAPI() {
			return "LM Studio"
		}
		if strings.TrimSpace(c.oauthProvider) != "" {
			return "OpenAI/" + strings.TrimSpace(c.oauthProvider)
		}
		return "OpenAI-compatible provider"
	case config.ProviderXAI:
		return "xAI"
	case config.ProviderDashScope:
		return "DashScope"
	case config.ProviderDeepSeek:
		return "DeepSeek"
	case config.ProviderZAI:
		return "Z.ai"
	default:
		return c.provider.String()
	}
}

// providerErrorMessageFromBody implements the provider error message from body operation.
func providerErrorMessageFromBody(body []byte) string {
	var root map[string]interface{}
	if err := json.Unmarshal(body, &root); err != nil {
		return ""
	}
	if message := providerErrorMessage(root["error"]); message != "" {
		return message
	}
	for _, key := range []string{"message", "detail"} {
		if message := textFromUntypedProviderContent(root[key]); message != "" {
			return message
		}
	}
	return ""
}
