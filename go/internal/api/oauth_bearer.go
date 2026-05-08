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

func (c *Client) providerAPIKey() string {
	if c == nil {
		return ""
	}
	if strings.TrimSpace(c.apiKey) != "" {
		return strings.TrimSpace(c.apiKey)
	}
	if envName := strings.TrimSpace(c.apiKeyEnv); envName != "" {
		return strings.TrimSpace(os.Getenv(envName))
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
	default:
		return ""
	}
	return strings.TrimSpace(os.Getenv(envName))
}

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

func (c *Client) shouldUseOpenAIOAuth() bool {
	if strings.TrimSpace(c.authMode) != "" ||
		strings.TrimSpace(c.oauthProvider) != "" ||
		strings.TrimSpace(c.oauthTokenEnv) != "" ||
		strings.TrimSpace(c.oauthTokenPath) != "" {
		return true
	}
	return isOfficialOpenAIBaseURL(c.baseURL)
}

func isOfficialOpenAIBaseURL(baseURL string) bool {
	baseURL = strings.TrimRight(strings.ToLower(strings.TrimSpace(baseURL)), "/")
	return baseURL == "https://api.openai.com" || baseURL == "https://api.openai.com/v1"
}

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

func looksLikeCodexAuthPath(path string) bool {
	path = filepath.ToSlash(strings.ToLower(strings.TrimSpace(path)))
	return strings.HasSuffix(path, "/auth.json") &&
		(strings.Contains(path, "/.codex/") || strings.Contains(path, "/codex/"))
}

func (c *Client) oauthTokenEnvCandidates() []string {
	envs := []string{}
	if env := strings.TrimSpace(c.oauthTokenEnv); env != "" {
		envs = append(envs, env)
	}
	envs = append(envs,
		"TASTECODE_OPENAI_OAUTH_TOKEN",
		"OPENAI_AUTH_TOKEN",
		"OPENAI_ACCESS_TOKEN",
		"CODEX_OAUTH_TOKEN",
		"CHATGPT_AUTH_TOKEN",
	)
	return uniqueNonEmptyStrings(envs)
}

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

func normalizedAuthMode(value string) string {
	mode := strings.ToLower(strings.TrimSpace(value))
	switch mode {
	case "oauth2", "oauth_pkce", "openai", "chatgpt", "codex":
		return mode
	default:
		return mode
	}
}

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
