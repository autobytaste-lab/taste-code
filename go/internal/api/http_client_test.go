// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"net/http"
	"os"
	"testing"
	"time"
)

// TestProxyConfigFromEnv verifies the behavior covered by proxy config from env.
func TestProxyConfigFromEnv(t *testing.T) {
	os.Setenv("HTTP_PROXY", "http://proxy:8080")
	os.Setenv("HTTPS_PROXY", "https://secure-proxy:8443")
	os.Setenv("NO_PROXY", "localhost,127.0.0.1")
	defer func() {
		os.Unsetenv("HTTP_PROXY")
		os.Unsetenv("HTTPS_PROXY")
		os.Unsetenv("NO_PROXY")
	}()

	cfg := ProxyConfigFromEnv()
	if cfg.HTTPProxy != "http://proxy:8080" {
		t.Errorf("expected HTTPProxy 'http://proxy:8080', got '%s'", cfg.HTTPProxy)
	}
	if cfg.HTTPSProxy != "https://secure-proxy:8443" {
		t.Errorf("expected HTTPSProxy 'https://secure-proxy:8443', got '%s'", cfg.HTTPSProxy)
	}
	if cfg.NoProxy != "localhost,127.0.0.1" {
		t.Errorf("expected NoProxy 'localhost,127.0.0.1', got '%s'", cfg.NoProxy)
	}
}

// TestProxyConfigFromEnvLowercase verifies the behavior covered by proxy config from env lowercase.
func TestProxyConfigFromEnvLowercase(t *testing.T) {
	os.Setenv("http_proxy", "http://lower:3128")
	defer os.Unsetenv("http_proxy")

	cfg := ProxyConfigFromEnv()
	if cfg.HTTPProxy != "http://lower:3128" {
		t.Errorf("expected lowercase http_proxy, got '%s'", cfg.HTTPProxy)
	}
}

// TestProxyConfigFromProxyURL verifies the behavior covered by proxy config from proxy url.
func TestProxyConfigFromProxyURL(t *testing.T) {
	cfg := ProxyConfigFromProxyURL("http://unified-proxy:9090")
	if cfg.ProxyURL != "http://unified-proxy:9090" {
		t.Errorf("expected ProxyURL 'http://unified-proxy:9090', got '%s'", cfg.ProxyURL)
	}
	if cfg.HTTPProxy != "" || cfg.HTTPSProxy != "" {
		t.Error("expected empty HTTP/HTTPS proxy for unified config")
	}
}

// TestProxyConfigIsEmpty verifies the behavior covered by proxy config is empty.
func TestProxyConfigIsEmpty(t *testing.T) {
	tests := []struct {
		name     string
		cfg      ProxyConfig
		expected bool
	}{
		{"empty", ProxyConfig{}, true},
		{"proxy url set", ProxyConfig{ProxyURL: "http://proxy:8080"}, false},
		{"http proxy set", ProxyConfig{HTTPProxy: "http://proxy:8080"}, false},
		{"https proxy set", ProxyConfig{HTTPSProxy: "https://proxy:8443"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.cfg.IsEmpty()
			if got != tt.expected {
				t.Errorf("IsEmpty() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestBuildHTTPClient verifies the behavior covered by build http client.
func TestBuildHTTPClient(t *testing.T) {
	cfg := ProxyConfig{ProxyURL: "http://test-proxy:8080"}
	client, err := BuildHTTPClient(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client == nil {
		t.Fatal("expected non-nil client")
	}
	if client.Timeout != 0 {
		t.Errorf("expected no whole-request timeout for streaming, got %v", client.Timeout)
	}
}

// TestBuildHTTPClientInvalidProxy verifies the behavior covered by build http client invalid proxy.
func TestBuildHTTPClientInvalidProxy(t *testing.T) {
	cfg := ProxyConfig{ProxyURL: "://invalid-url"}
	_, err := BuildHTTPClient(cfg)
	if err == nil {
		t.Fatal("expected error for invalid proxy URL")
	}
}

// TestBuildHTTPClientOrDefault verifies the behavior covered by build http client or default.
func TestBuildHTTPClientOrDefault(t *testing.T) {
	client := BuildHTTPClientOrDefault()
	if client == nil {
		t.Fatal("expected non-nil default client")
	}
	if client.Timeout != 0 {
		t.Errorf("expected no whole-request timeout for streaming, got %v", client.Timeout)
	}

	// Test fallback with invalid proxy URL in env
	os.Setenv("HTTP_PROXY", "://invalid-url")
	defer os.Unsetenv("HTTP_PROXY")

	client2 := BuildHTTPClientOrDefault()
	if client2 == nil {
		t.Fatal("expected fallback client for invalid proxy")
	}
}

// TestFirstNonEmpty verifies the behavior covered by first non empty.
func TestFirstNonEmpty(t *testing.T) {
	os.Setenv("TEST_KEY1", "value1")
	os.Setenv("TEST_KEY2", "value2")
	defer func() {
		os.Unsetenv("TEST_KEY1")
		os.Unsetenv("TEST_KEY2")
	}()

	if got := firstNonEmpty("TEST_KEY1"); got != "value1" {
		t.Errorf("expected 'value1', got '%s'", got)
	}
	if got := firstNonEmpty("NONEXISTENT", "TEST_KEY1"); got != "value1" {
		t.Errorf("expected fallback to TEST_KEY1, got '%s'", got)
	}
	if got := firstNonEmpty("NONEXISTENT1", "NONEXISTENT2"); got != "" {
		t.Errorf("expected empty string, got '%s'", got)
	}
}

// TestResolveProxyURLs verifies the behavior covered by resolve proxy ur ls.
func TestResolveProxyURLs(t *testing.T) {
	tests := []struct {
		name          string
		config        ProxyConfig
		expectedHTTP  string
		expectedHTTPS string
	}{
		{
			name:          "unified proxy URL",
			config:        ProxyConfig{ProxyURL: "http://unified:8080"},
			expectedHTTP:  "http://unified:8080",
			expectedHTTPS: "http://unified:8080",
		},
		{
			name:          "separate proxies",
			config:        ProxyConfig{HTTPProxy: "http://http-proxy:8080", HTTPSProxy: "https://https-proxy:8443"},
			expectedHTTP:  "http://http-proxy:8080",
			expectedHTTPS: "https://https-proxy:8443",
		},
		{
			name:          "empty config",
			config:        ProxyConfig{},
			expectedHTTP:  "",
			expectedHTTPS: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			httpURL, httpsURL := resolveProxyURLs(tt.config)
			if httpURL != tt.expectedHTTP {
				t.Errorf("httpURL = %q, want %q", httpURL, tt.expectedHTTP)
			}
			if httpsURL != tt.expectedHTTPS {
				t.Errorf("httpsURL = %q, want %q", httpsURL, tt.expectedHTTPS)
			}
		})
	}
}

// TestParseNoProxy verifies the behavior covered by parse no proxy.
func TestParseNoProxy(t *testing.T) {
	if parseNoProxy("") != nil {
		t.Error("expected nil for empty no-proxy")
	}
	// For non-empty, it returns a URL (Go's http.Transport handles no-proxy natively)
	result := parseNoProxy("localhost,127.0.0.1")
	if result == nil {
		t.Error("expected non-nil for non-empty no-proxy")
	}
}

// TestBuildHTTPClientWithHTTPSOnly verifies the behavior covered by build http client with https only.
func TestBuildHTTPClientWithHTTPSOnly(t *testing.T) {
	cfg := ProxyConfig{HTTPSProxy: "https://secure:8443"}
	client, err := BuildHTTPClient(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

// TestBuildHTTPClientWithHTTPOnly verifies the behavior covered by build http client with http only.
func TestBuildHTTPClientWithHTTPOnly(t *testing.T) {
	cfg := ProxyConfig{HTTPProxy: "http://http-only:8080"}
	client, err := BuildHTTPClient(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

// TestBuildHTTPClientTransportSettings verifies the behavior covered by build http client
// transport settings.
func TestBuildHTTPClientTransportSettings(t *testing.T) {
	cfg := ProxyConfig{}
	client, err := BuildHTTPClient(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("expected *http.Transport")
	}
	if transport.MaxIdleConns != 10 {
		t.Errorf("expected MaxIdleConns 10, got %d", transport.MaxIdleConns)
	}
	if transport.MaxIdleConnsPerHost != 5 {
		t.Errorf("expected MaxIdleConnsPerHost 5, got %d", transport.MaxIdleConnsPerHost)
	}
	if transport.IdleConnTimeout != 90*time.Second {
		t.Errorf("expected IdleConnTimeout 90s, got %v", transport.IdleConnTimeout)
	}
	if transport.ResponseHeaderTimeout != 15*time.Minute {
		t.Errorf("expected ResponseHeaderTimeout 15m, got %v", transport.ResponseHeaderTimeout)
	}
}
