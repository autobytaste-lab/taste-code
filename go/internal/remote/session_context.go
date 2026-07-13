// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// DefaultRemoteBaseURL constant, NoProxyHosts for private-host bypass rules, UpstreamProxyEnvKeys for proxy environment variable detection matching Rust defaults.
package remote

import (
	"net/http"
	"os"
	"strings"
	"time"
)

// Remote configuration constants matching Rust defaults.
const (
	DefaultRemoteBaseURL      = "https://api.anthropic.com"
	DefaultSessionTokenPath   = "/run/ccr/session_token"
	DefaultSystemCACertBundle = "/etc/ssl/certs/ca-certificates.crt"
)

// UpstreamProxyEnvKeys lists environment variables checked for proxy configuration.
var UpstreamProxyEnvKeys = []string{
	"HTTPS_PROXY", "https_proxy",
	"NO_PROXY", "no_proxy",
	"SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS",
	"REQUESTS_CA_BUNDLE", "CURL_CA_BUNDLE",
}

// NoProxyHosts lists hosts that should bypass proxy.
var NoProxyHosts = []string{
	"localhost", "127.0.0.1", "::1",
	"169.254.0.0/16",
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
	"anthropic.com", ".anthropic.com", "*.anthropic.com",
	"github.com", "api.github.com", "*.github.com", "*.githubusercontent.com",
	"registry.npmjs.org", "index.crates.io",
}

// RemoteSessionContext holds remote session configuration from environment.
type RemoteSessionContext struct {
	Enabled   bool
	SessionID *string
	BaseURL   string
}

// FromEnv creates a RemoteSessionContext from current process environment variables.
func (c *RemoteSessionContext) FromEnv() {
	c.Enabled = envTruthy("CLAUDE_CODE_REMOTE")
	if sid := os.Getenv("CLAUDE_CODE_REMOTE_SESSION_ID"); sid != "" {
		c.SessionID = &sid
	}
	c.BaseURL = getEnvOrDefault("ANTHROPIC_BASE_URL", DefaultRemoteBaseURL)
}

// UpstreamProxyBootstrap holds configuration for upstream proxy setup.
type UpstreamProxyBootstrap struct {
	Remote               RemoteSessionContext
	UpstreamProxyEnabled bool
	TokenPath            string
	CABundlePath         string
	SystemCAPath         string
	Token                *string
}

// FromEnv creates an UpstreamProxyBootstrap from environment variables.
func (b *UpstreamProxyBootstrap) FromEnv() {
	b.Remote.FromEnv()

	tokenPath := getEnvOrDefault("CCR_SESSION_TOKEN_PATH", DefaultSessionTokenPath)
	b.TokenPath = tokenPath

	caBundlePath := getEnvOrDefault("CCR_CA_BUNDLE_PATH", "")
	if caBundlePath == "" {
		for _, p := range []string{"/etc/ssl/certs/ca-certificates.crt", "/etc/pki/tls/certs/ca-bundle.crt"} {
			if _, err := os.Stat(p); err == nil {
				caBundlePath = p
				break
			}
		}
	}
	b.CABundlePath = caBundlePath

	b.SystemCAPath = getEnvOrDefault("SSL_CERT_FILE", DefaultSystemCACertBundle)

	if b.TokenPath != "" {
		token, err := os.ReadFile(b.TokenPath)
		if err == nil && len(token) > 0 {
			t := string(token)
			b.Token = &t
		}
	}

	b.UpstreamProxyEnabled = b.Remote.Enabled || getEnvTruthy("CCR_UPSTREAM_PROXY_ENABLED")
}

// UpstreamProxyState holds the resolved proxy configuration.
type UpstreamProxyState struct {
	Enabled      bool
	ProxyURL     *string
	CABundlePath *string
	NoProxy      string
}

// Resolve computes the upstream proxy state from environment variables.
func (s *UpstreamProxyState) Resolve() {
	s.Enabled = false

	for _, key := range UpstreamProxyEnvKeys {
		if val := os.Getenv(key); val != "" {
			if key == "NO_PROXY" || key == "no_proxy" {
				s.NoProxy = val
				continue
			}
			s.ProxyURL = &val
			s.Enabled = true
			break
		}
	}

	if caPath := os.Getenv("SSL_CERT_FILE"); caPath != "" {
		s.CABundlePath = &caPath
	} else if _, err := os.Stat(DefaultSystemCACertBundle); err == nil {
		p := DefaultSystemCACertBundle
		s.CABundlePath = &p
	}

	if s.NoProxy != "" {
		s.NoProxy += ","
	}
	for _, host := range NoProxyHosts {
		s.NoProxy += host + ","
	}
	s.NoProxy += "localhost,127.0.0.1"
}

// BuildHTTPClientWithProxy creates an HTTP client configured with proxy settings.
func (s *UpstreamProxyState) BuildHTTPClient() *http.Client {
	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	if !s.Enabled || s.ProxyURL == nil {
		return client
	}

	transport := &http.Transport{}
	if proxyURL := *s.ProxyURL; proxyURL != "" && proxyURL != "direct://" {
		transport.Proxy = http.ProxyFromEnvironment
	}

	client.Transport = transport
	return client
}

// Helper functions.
func envTruthy(key string) bool {
	val := os.Getenv(key)
	if val == "" {
		return false
	}
	lower := strings.ToLower(val)
	return lower == "1" || lower == "true" || lower == "yes" || lower == "on"
}

// getEnvOrDefault implements the get env or default operation.
func getEnvOrDefault(key, def string) string {
	val := os.Getenv(key)
	if val == "" {
		return def
	}
	return val
}

// getEnvTruthy implements the get env truthy operation.
func getEnvTruthy(key string) bool {
	return envTruthy(key)
}
