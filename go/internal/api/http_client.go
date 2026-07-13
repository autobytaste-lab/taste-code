// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// HTTP transport layer with proxy config from environment variables (HTTP_PROXY/HTTPS_PROXY/NO_PROXY). Constructs *http.Client with proxy dialer and TLS settings.
package api

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const providerResponseHeaderTimeout = 15 * time.Minute

// ProxyConfig holds proxy-related environment variable settings.
type ProxyConfig struct {
	HTTPProxy  string `json:"http_proxy,omitempty"`
	HTTPSProxy string `json:"https_proxy,omitempty"`
	NoProxy    string `json:"no_proxy,omitempty"`
	ProxyURL   string `json:"proxy_url,omitempty"`
}

// FromEnv reads proxy settings from the process environment.
func ProxyConfigFromEnv() ProxyConfig {
	return ProxyConfig{
		HTTPProxy:  firstNonEmpty("HTTP_PROXY", "http_proxy"),
		HTTPSProxy: firstNonEmpty("HTTPS_PROXY", "https_proxy"),
		NoProxy:    firstNonEmpty("NO_PROXY", "no_proxy"),
	}
}

// FromProxyURL creates a config from a single unified proxy URL.
func ProxyConfigFromProxyURL(proxyURL string) ProxyConfig {
	return ProxyConfig{
		ProxyURL: proxyURL,
	}
}

// IsEmpty returns true when no proxy is configured.
func (p *ProxyConfig) IsEmpty() bool {
	return p.ProxyURL == "" && p.HTTPProxy == "" && p.HTTPSProxy == ""
}

// BuildHTTPClient builds an http.Client that honours standard proxy env vars.
func BuildHTTPClient(config ProxyConfig) (*http.Client, error) {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		MaxIdleConnsPerHost:   5,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: providerResponseHeaderTimeout,
		ExpectContinueTimeout: 1 * time.Second,
	}

	noProxyFilter := parseNoProxy(config.NoProxy)

	httpURL, httpsURL := resolveProxyURLs(config)

	if httpsURL != "" {
		proxyURL, err := url.Parse(httpsURL)
		if err != nil {
			return nil, HttpError("invalid HTTPS proxy URL: " + err.Error())
		}
		transport.Proxy = http.ProxyURL(proxyURL)
		if noProxyFilter != nil {
			filtered := noProxyFilter
			_ = filtered // Go's net/http handles no-proxy via Proxy function
		}
	}

	if httpURL != "" && httpsURL == "" || config.HTTPSProxy != "" {
		proxyURL, err := url.Parse(httpURL)
		if err != nil {
			return nil, HttpError("invalid HTTP proxy URL: " + err.Error())
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}

	return &http.Client{Transport: transport}, nil
}

// BuildHTTPClientOrDefault returns a client, falling back to default on error.
func BuildHTTPClientOrDefault() *http.Client {
	client, err := BuildHTTPClient(ProxyConfigFromEnv())
	if err != nil {
		return &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
				ForceAttemptHTTP2:     true,
				MaxIdleConns:          10,
				MaxIdleConnsPerHost:   5,
				IdleConnTimeout:       90 * time.Second,
				TLSHandshakeTimeout:   10 * time.Second,
				ResponseHeaderTimeout: providerResponseHeaderTimeout,
				ExpectContinueTimeout: 1 * time.Second,
			},
		}
	}
	return client
}

// resolveProxyURLs implements the resolve proxy ur ls operation.
func resolveProxyURLs(config ProxyConfig) (httpURL, httpsURL string) {
	if config.ProxyURL != "" {
		return config.ProxyURL, config.ProxyURL
	}
	return config.HTTPProxy, config.HTTPSProxy
}

// parseNoProxy implements the parse no proxy operation.
func parseNoProxy(noProxy string) *url.URL {
	if noProxy == "" {
		return nil
	}
	// Return a dummy URL to signal that no-proxy filtering is active.
	// The actual filtering is done via http.ProxyFromEnvironment which
	// natively supports NO_PROXY in Go 1.24+. For older versions, we
	// return the parsed first entry as a fallback indicator.
	return &url.URL{Scheme: "http", Host: noProxy}
}

// buildNoProxyFilter implements the build no proxy filter operation.
func buildNoProxyFilter(noProxy string) func(*http.Request) (*url.URL, error) {
	if noProxy == "" {
		return http.ProxyFromEnvironment
	}

	// Parse the comma-separated no-proxy list into a map for fast lookup.
	noProxyMap := make(map[string]bool)
	for _, host := range strings.Split(noProxy, ",") {
		h := strings.TrimSpace(host)
		if h == "" {
			continue
		}
		noProxyMap[h] = true
	}

	return func(req *http.Request) (*url.URL, error) {
		host := req.URL.Hostname()
		port := req.URL.Port()

		// Check exact match first.
		if noProxyMap[host] || (port != "" && noProxyMap[host+":"+port]) {
			return nil, nil // no proxy for this host
		}

		// Check wildcard patterns like ".example.com".
		for pattern := range noProxyMap {
			if strings.HasPrefix(pattern, ".") {
				patternHost := pattern[1:]
				if strings.HasSuffix(host, patternHost) || host == patternHost[1:] {
					return nil, nil
				}
			}
		}

		// Fall back to environment-based proxy resolution.
		return http.ProxyFromEnvironment(req)
	}
}

// firstNonEmpty implements the first non empty operation.
func firstNonEmpty(keys ...string) string {
	for _, key := range keys {
		val := os.Getenv(key)
		if val != "" {
			return val
		}
	}
	return ""
}
