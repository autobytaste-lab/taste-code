// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Remote proxy integration wrapping internal/remote RemoteProxy for forwarding API requests to upstream servers with session token management and private-host bypass rules.
package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultRemoteBaseURL      = "https://api.anthropic.com"
	defaultSessionTokenPath   = "/run/ccr/session_token"
	defaultSystemCABundlePath = "/etc/ssl/certs/ca-certificates.crt"
)

var upstreamProxyEnvKeys = []string{
	"HTTPS_PROXY",
	"https_proxy",
	"NO_PROXY",
	"no_proxy",
	"SSL_CERT_FILE",
	"NODE_EXTRA_CA_CERTS",
	"REQUESTS_CA_BUNDLE",
	"CURL_CA_BUNDLE",
}

var noProxyHosts = []string{
	"localhost",
	"127.0.0.1",
	"::1",
	"169.254.0.0/16",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"anthropic.com",
	".anthropic.com",
	"*.anthropic.com",
	"github.com",
	"api.github.com",
	"*.github.com",
	"*.githubusercontent.com",
	"registry.npmjs.org",
	"index.crates.io",
}

// RemoteSessionContext describes the remote session state.
type RemoteSessionContext struct {
	Enabled   bool    `json:"enabled"`
	SessionID *string `json:"sessionId,omitempty"`
	BaseURL   string  `json:"baseUrl"`
}

// UpstreamProxyBootstrap holds all information needed to set up the upstream proxy.
type UpstreamProxyBootstrap struct {
	Remote               RemoteSessionContext `json:"remote"`
	UpstreamProxyEnabled bool                 `json:"upstreamProxyEnabled"`
	TokenPath            string               `json:"tokenPath"`
	CABundlePath         string               `json:"caBundlePath"`
	SystemCAPath         string               `json:"systemCaPath"`
	Token                *string              `json:"token,omitempty"`
}

// UpstreamProxyState represents the resolved upstream proxy state for a given port.
type UpstreamProxyState struct {
	Enabled      bool    `json:"enabled"`
	ProxyURL     *string `json:"proxyUrl,omitempty"`
	CABundlePath *string `json:"caBundlePath,omitempty"`
	NoProxy      string  `json:"noProxy"`
}

// FromEnvMap builds a RemoteSessionContext from an environment map.
func (r *RemoteSessionContext) FromEnvMap(envMap map[string]string) {
	r.Enabled = envTruthy(envMap["CLAUDE_CODE_REMOTE"])

	if sessionID, ok := envMap["CLAUDE_CODE_REMOTE_SESSION_ID"]; ok && strings.TrimSpace(sessionID) != "" {
		sid := strings.TrimSpace(sessionID)
		r.SessionID = &sid
	} else {
		r.SessionID = nil
	}

	if baseURL, ok := envMap["ANTHROPIC_BASE_URL"]; ok && strings.TrimSpace(baseURL) != "" {
		r.BaseURL = strings.TrimSpace(baseURL)
	} else {
		r.BaseURL = defaultRemoteBaseURL
	}
}

// FromEnv builds a RemoteSessionContext from os environment.
func (r *RemoteSessionContext) FromEnv() {
	envMap := make(map[string]string)
	for _, pair := range os.Environ() {
		idx := strings.Index(pair, "=")
		if idx == -1 {
			continue
		}
		envMap[pair[:idx]] = pair[idx+1:]
	}
	r.FromEnvMap(envMap)
}

// FromEnvMap builds an UpstreamProxyBootstrap from an environment map.
func (b *UpstreamProxyBootstrap) FromEnvMap(envMap map[string]string) {
	remote := RemoteSessionContext{}
	remote.FromEnvMap(envMap)
	b.Remote = remote

	b.UpstreamProxyEnabled = envTruthy(envMap["CCR_UPSTREAM_PROXY_ENABLED"])

	if tokenPath, ok := envMap["CCR_SESSION_TOKEN_PATH"]; ok && strings.TrimSpace(tokenPath) != "" {
		b.TokenPath = tokenPath
	} else {
		b.TokenPath = defaultSessionTokenPath
	}

	if sysCA, ok := envMap["CCR_SYSTEM_CA_BUNDLE"]; ok && strings.TrimSpace(sysCA) != "" {
		b.SystemCAPath = sysCA
	} else {
		b.SystemCAPath = defaultSystemCABundlePath
	}

	if caBundle, ok := envMap["CCR_CA_BUNDLE_PATH"]; ok && strings.TrimSpace(caBundle) != "" {
		b.CABundlePath = caBundle
	} else {
		b.CABundlePath = defaultCABundlePath()
	}

	// Read token.
	if data, err := os.ReadFile(b.TokenPath); err == nil {
		token := strings.TrimSpace(string(data))
		if token != "" {
			b.Token = &token
		} else {
			b.Token = nil
		}
	} else {
		b.Token = nil
	}
}

// FromEnv builds an UpstreamProxyBootstrap from os environment.
func (b *UpstreamProxyBootstrap) FromEnv() {
	envMap := make(map[string]string)
	for _, pair := range os.Environ() {
		idx := strings.Index(pair, "=")
		if idx == -1 {
			continue
		}
		envMap[pair[:idx]] = pair[idx+1:]
	}
	b.FromEnvMap(envMap)
}

// ShouldEnable returns true if the upstream proxy should be enabled.
func (b *UpstreamProxyBootstrap) ShouldEnable() bool {
	return b.Remote.Enabled &&
		b.UpstreamProxyEnabled &&
		b.Remote.SessionID != nil &&
		b.Token != nil
}

// WSURL returns the WebSocket URL for the upstream proxy.
func (b *UpstreamProxyBootstrap) WSURL() string {
	return upstreamProxyWSURL(b.Remote.BaseURL)
}

// StateForPort returns the UpstreamProxyState for a given port.
func (b *UpstreamProxyBootstrap) StateForPort(port uint16) UpstreamProxyState {
	if !b.ShouldEnable() {
		return UpstreamProxyState{
			Enabled: false,
			NoProxy: noProxyList(),
		}
	}

	proxyURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	caBundlePath := b.CABundlePath
	return UpstreamProxyState{
		Enabled:      true,
		ProxyURL:     &proxyURL,
		CABundlePath: &caBundlePath,
		NoProxy:      noProxyList(),
	}
}

// SubprocessEnv returns environment variables for subprocesses.
func (s *UpstreamProxyState) SubprocessEnv() map[string]string {
	if !s.Enabled || s.ProxyURL == nil || s.CABundlePath == nil {
		return make(map[string]string)
	}

	env := make(map[string]string)
	env["HTTPS_PROXY"] = *s.ProxyURL
	env["https_proxy"] = *s.ProxyURL
	env["NO_PROXY"] = s.NoProxy
	env["no_proxy"] = s.NoProxy
	env["SSL_CERT_FILE"] = *s.CABundlePath
	env["NODE_EXTRA_CA_CERTS"] = *s.CABundlePath
	env["REQUESTS_CA_BUNDLE"] = *s.CABundlePath
	env["CURL_CA_BUNDLE"] = *s.CABundlePath
	return env
}

// ReadToken reads a token from the given file path.
func readToken(path string) (*string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return nil, nil
	}
	return &token, nil
}

// upstreamProxyWSURL converts a base URL to a WebSocket proxy URL.
func upstreamProxyWSURL(baseURL string) string {
	base := strings.TrimRight(baseURL, "/")
	var wsBase string
	if stripped, ok := strings.CutPrefix(base, "https://"); ok {
		wsBase = fmt.Sprintf("wss://%s", stripped)
	} else if stripped, ok := strings.CutPrefix(base, "http://"); ok {
		wsBase = fmt.Sprintf("ws://%s", stripped)
	} else {
		wsBase = fmt.Sprintf("wss://%s", base)
	}
	return fmt.Sprintf("%s/v1/code/upstreamproxy/ws", wsBase)
}

// noProxyList returns a comma-separated list of no-proxy hosts.
func noProxyList() string {
	hosts := make([]string, len(noProxyHosts))
	copy(hosts, noProxyHosts)
	hosts = append(hosts, "pypi.org", "files.pythonhosted.org", "proxy.golang.org")
	return strings.Join(hosts, ",")
}

// inheritedUpstreamProxyEnv returns upstream proxy env vars from the given map,
// only if both HTTPS_PROXY and SSL_CERT_FILE are present.
func inheritedUpstreamProxyEnv(envMap map[string]string) map[string]string {
	if _, hasHTTPS := envMap["HTTPS_PROXY"]; !hasHTTPS {
		return nil
	}
	if _, hasSSL := envMap["SSL_CERT_FILE"]; !hasSSL {
		return nil
	}

	result := make(map[string]string)
	for _, key := range upstreamProxyEnvKeys {
		if value, ok := envMap[key]; ok {
			result[key] = value
		}
	}
	return result
}

// defaultCABundlePath implements the default ca bundle path operation.
func defaultCABundlePath() string {
	home := os.Getenv("HOME")
	if home == "" {
		home = "."
	}
	return filepath.Join(home, ".ccr", "ca-bundle.crt")
}

// envTruthy returns true if the environment variable value is truthy.
func envTruthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
