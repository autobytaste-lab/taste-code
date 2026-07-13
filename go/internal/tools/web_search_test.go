// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tools

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestSearchWebExtractsAndFiltersResults verifies the behavior covered by search web extracts
// and filters results.
func TestSearchWebExtractsAndFiltersResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" || r.URL.Query().Get("q") != "rust web search" {
			t.Fatalf("unexpected search request: %s", r.URL.String())
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`
			<html><body>
				<a class="result__a" href="https://docs.rs/reqwest">Reqwest docs</a>
				<a class="result__snippet">HTTP &amp; async client documentation</a>
				<a class="result__a" href="https://example.com/blocked">Blocked result</a>
				<a class="result__snippet">Blocked snippet</a>
			</body></html>
		`))
	}))
	defer server.Close()

	t.Setenv("TASTECODE_WEB_SEARCH_BASE_URL", server.URL+"/search")
	results, err := SearchWeb(WebSearchInput{
		Query:          "rust web search",
		AllowedDomains: []string{"https://DOCS.rs/"},
		BlockedDomains: []string{"HTTPS://EXAMPLE.COM"},
	})
	if err != nil {
		t.Fatalf("SearchWeb failed: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("results len = %d, want 1: %+v", len(results), results)
	}
	if results[0].Title != "Reqwest docs" || results[0].URL != "https://docs.rs/reqwest" {
		t.Fatalf("unexpected result: %+v", results[0])
	}
	if results[0].Snippet != "HTTP & async client documentation" {
		t.Fatalf("snippet = %q, want decoded snippet", results[0].Snippet)
	}
}

// TestSearchWebGenericLinksDedupeAndInvalidBaseURL verifies the behavior covered by search web
// generic links dedupe and invalid base url.
func TestSearchWebGenericLinksDedupeAndInvalidBaseURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fallback" || r.URL.Query().Get("q") != "generic links" {
			t.Fatalf("unexpected search request: %s", r.URL.String())
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`
			<html><body>
				<a href="https://example.com/one">Example One</a>
				<a href="https://example.com/one">Duplicate Example One</a>
				<a href="https://docs.rs/tokio">Tokio Docs</a>
			</body></html>
		`))
	}))
	defer server.Close()

	t.Setenv("TASTECODE_WEB_SEARCH_BASE_URL", server.URL+"/fallback")
	results, err := SearchWeb(WebSearchInput{Query: "generic links"})
	if err != nil {
		t.Fatalf("SearchWeb failed: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("results len = %d, want 2: %+v", len(results), results)
	}
	if results[0].URL != "https://example.com/one" || results[1].URL != "https://docs.rs/tokio" {
		t.Fatalf("unexpected result order: %+v", results)
	}

	t.Setenv("TASTECODE_WEB_SEARCH_BASE_URL", "://bad-base-url")
	if _, err := SearchWeb(WebSearchInput{Query: "generic links"}); err == nil {
		t.Fatal("expected invalid base URL to fail")
	}
}

// TestFetchURLLimitsResponseBody verifies the behavior covered by fetch url limits response body.
func TestFetchURLLimitsResponseBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", maxWebResponseBytes+1024)))
	}))
	defer server.Close()

	result, err := FetchURL(server.URL, 5*time.Second)
	if err != nil {
		t.Fatalf("FetchURL error: %v", err)
	}
	if result.Error != nil {
		t.Fatalf("FetchURL result error: %v", result.Error)
	}
	if len(result.Content) != maxWebResponseBytes {
		t.Fatalf("content length = %d, want %d", len(result.Content), maxWebResponseBytes)
	}
}
