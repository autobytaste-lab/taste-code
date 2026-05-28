package api

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// Client.providerBearerToken implements the provider bearer token operation for the Client receiver.
func (c *Client) providerBearerToken() string {
	if c == nil {
		return ""
	}
	mode := normalizedAuthMode(c.authMode)
	if mode == "" && strings.TrimSpace(c.oauthProvider) != "" {
		mode = "oauth"
	}
	switch mode {
	case "none", "disabled", "off":
		return ""
	case "api_key", "apikey":
		return c.providerAPIKey()
	case "oauth", "chatgpt", "codex":
		if token := c.providerOAuthToken(); token != "" {
			return token
		}
		return ""
	default:
		if key := c.providerAPIKey(); key != "" {
			return key
		}
		return c.providerOAuthToken()
	}
}

// Client.providerAPIKey implements the provider api key operation for the Client receiver.
func (c *Client) providerAPIKey() string {
	if c == nil {
		return ""
	}
	if strings.TrimSpace(c.apiKey) != "" {
		return strings.TrimSpace(c.apiKey)
	}
	if envName := strings.TrimSpace(c.apiKeyEnv); envName != "" {
		return providerAPIKeyFromEnv(envName)
	}
	var envName string
	switch c.provider {
	case config.ProviderAnthropic:
		envName = "ANTHROPIC_API_KEY"
	case config.ProviderOpenAI:
		envName = "OPENAI_API_KEY"
	case config.ProviderXAI:
		envName = "XAI_API_KEY"
	case config.ProviderDashScope:
		envName = "DASHSCOPE_API_KEY"
	case config.ProviderDeepSeek:
		envName = "DEEPSEEK_API_KEY"
	case config.ProviderZAI:
		envName = "ZAI_API_KEY"
	default:
		return ""
	}
	return providerAPIKeyFromEnv(envName)
}

// providerAPIKeyFromEnv resolves an API key from the process environment or nearest .env file.
func providerAPIKeyFromEnv(envName string) string {
	envName = strings.TrimSpace(envName)
	if envName == "" {
		return ""
	}
	if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
		return value
	}
	if value, err := DotEnvValue(envName); err == nil {
		return strings.TrimSpace(value)
	}
	return ""
}

// Client.providerOAuthToken implements the provider o auth token operation for the Client receiver.
func (c *Client) providerOAuthToken() string {
	if c == nil || c.provider != config.ProviderOpenAI {
		return ""
	}
	if !c.shouldUseOpenAIOAuth() {
		return ""
	}
	for _, envName := range c.oauthTokenEnvCandidates() {
		if token := strings.TrimSpace(os.Getenv(envName)); validOAuthBearerToken(token) {
			return token
		}
	}
	for _, path := range c.oauthTokenPathCandidates() {
		if c.shouldUseCodexOAuthTokenFile(path) {
			if token := readCodexOAuthAccessTokenFile(path); validOAuthBearerToken(token) {
				return token
			}
			continue
		}
		if token := readOAuthAccessTokenFile(path); validOAuthBearerToken(token) {
			return token
		}
	}
	return ""
}

// Client.shouldUseOpenAIOAuth implements the should use open aio auth operation for the Client
// receiver.
func (c *Client) shouldUseOpenAIOAuth() bool {
	if strings.TrimSpace(c.authMode) != "" ||
		strings.TrimSpace(c.oauthProvider) != "" ||
		strings.TrimSpace(c.oauthTokenEnv) != "" ||
		strings.TrimSpace(c.oauthTokenPath) != "" {
		return true
	}
	return isOfficialOpenAIBaseURL(c.baseURL)
}

// isOfficialOpenAIBaseURL implements the is official open ai base url operation.
func isOfficialOpenAIBaseURL(baseURL string) bool {
	baseURL = strings.TrimRight(strings.ToLower(strings.TrimSpace(baseURL)), "/")
	return baseURL == "https://api.openai.com" || baseURL == "https://api.openai.com/v1"
}

// Client.shouldUseCodexOAuthTokenFile implements the should use codex o auth token file
// operation for the Client receiver.
func (c *Client) shouldUseCodexOAuthTokenFile(path string) bool {
	provider := strings.ToLower(strings.TrimSpace(c.oauthProvider))
	switch provider {
	case "codex", "chatgpt", "openai-codex", "openai_codex":
		return true
	}
	if strings.TrimSpace(c.oauthTokenPath) == "" {
		if codexHome := strings.TrimSpace(os.Getenv("CODEX_HOME")); codexHome != "" {
			codexPath := filepath.Clean(filepath.Join(expandHome(codexHome), "auth.json"))
			if filepath.Clean(path) == codexPath {
				return true
			}
		}
	}
	if strings.TrimSpace(c.oauthTokenPath) != "" {
		return false
	}
	return looksLikeCodexAuthPath(path)
}

// looksLikeCodexAuthPath implements the looks like codex auth path operation.
func looksLikeCodexAuthPath(path string) bool {
	path = filepath.ToSlash(strings.ToLower(strings.TrimSpace(path)))
	return strings.HasSuffix(path, "/auth.json") &&
		(strings.Contains(path, "/.codex/") || strings.Contains(path, "/codex/"))
}

// Client.oauthTokenEnvCandidates implements the oauth token env candidates operation for the
// Client receiver.
func (c *Client) oauthTokenEnvCandidates() []string {
	envs := []string{}
	if env := strings.TrimSpace(c.oauthTokenEnv); env != "" {
		envs = append(envs, env)
	}
	envs = append(envs,
		"TASTECODE_OPENAI_OAUTH_TOKEN",
		"CODEX_AUTH_TOKEN",
		"CODEX_OAUTH_TOKEN",
		"CHATGPT_AUTH_TOKEN",
		"OPENAI_AUTH_TOKEN",
		"OPENAI_ACCESS_TOKEN",
	)
	return uniqueNonEmptyStrings(envs)
}

// Client.oauthTokenPathCandidates implements the oauth token path candidates operation for the
// Client receiver.
func (c *Client) oauthTokenPathCandidates() []string {
	paths := []string{}
	if path := strings.TrimSpace(c.oauthTokenPath); path != "" {
		paths = append(paths, expandHome(path))
	}
	if codexHome := strings.TrimSpace(os.Getenv("CODEX_HOME")); codexHome != "" {
		paths = append(paths, filepath.Join(expandHome(codexHome), "auth.json"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		paths = append(paths,
			filepath.Join(home, ".codex", "auth.json"),
			filepath.Join(home, ".config", "codex", "auth.json"),
		)
	}
	return uniqueNonEmptyStrings(paths)
}

// readOAuthAccessTokenFile implements the read o auth access token file operation.
func readOAuthAccessTokenFile(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var root map[string]interface{}
	if err := json.Unmarshal(data, &root); err != nil {
		return ""
	}
	for _, keyPath := range [][]string{
		{"tokens", "access_token"},
		{"tokens", "accessToken"},
		{"oauth", "accessToken"},
		{"oauth", "access_token"},
		{"access_token"},
		{"accessToken"},
	} {
		if token := stringAtPath(root, keyPath...); token != "" {
			return token
		}
	}
	return ""
}

// stringAtPath implements the string at path operation.
func stringAtPath(root map[string]interface{}, path ...string) string {
	var current interface{} = root
	for _, key := range path {
		obj, ok := current.(map[string]interface{})
		if !ok {
			return ""
		}
		current = obj[key]
	}
	value, _ := current.(string)
	return strings.TrimSpace(value)
}

// validOAuthBearerToken implements the valid o auth bearer token operation.
func validOAuthBearerToken(token string) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}
	exp, ok := jwtExpiry(token)
	if !ok {
		return true
	}
	return time.Now().Before(exp.Add(-30 * time.Second))
}

// jwtExpiry implements the jwt expiry operation.
func jwtExpiry(token string) (time.Time, bool) {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return time.Time{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, false
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Exp <= 0 {
		return time.Time{}, false
	}
	return time.Unix(claims.Exp, 0), true
}

// normalizedAuthMode implements the normalized auth mode operation.
func normalizedAuthMode(value string) string {
	mode := strings.ToLower(strings.TrimSpace(value))
	switch mode {
	case "api_key", "api-key", "apikey", "bearer", "bearer_token", "bearer-token":
		return "api_key"
	case "oauth", "oauth2", "oauth_pkce", "oauth-pkce", "openai", "chatgpt", "codex":
		return mode
	default:
		return mode
	}
}

// expandHome implements the expand home operation.
func expandHome(path string) string {
	path = strings.TrimSpace(path)
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// uniqueNonEmptyStrings implements the unique non empty strings operation.
func uniqueNonEmptyStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
