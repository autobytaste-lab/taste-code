// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpprovider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

// TestParseMarketplaceCatalogSupportsWrappedServers verifies the behavior covered by parse
// marketplace catalog supports wrapped servers.
func TestParseMarketplaceCatalogSupportsWrappedServers(t *testing.T) {
	catalog, err := ParseMarketplaceCatalog([]byte(`{
		"servers": [
			{"key":"github","name":"GitHub","command":"npx","args":["-y","server"]},
			{"key":"docs","name":"Docs","url":"https://docs.example.test/mcp"}
		]
	}`))
	if err != nil {
		t.Fatalf("ParseMarketplaceCatalog: %v", err)
	}
	if len(catalog.Templates) != 2 || catalog.Templates[0].Key != "docs" || catalog.Templates[1].Key != "github" {
		t.Fatalf("unexpected catalog ordering: %+v", catalog.Templates)
	}
}

// TestFetchMarketplaceCatalogUsesTTLCache verifies the behavior covered by fetch marketplace
// catalog uses ttl cache.
func TestFetchMarketplaceCatalogUsesTTLCache(t *testing.T) {
	var hits int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"key":"docs","name":"Docs","url":"https://docs.example.test/mcp"}]`))
	}))
	defer server.Close()
	cachePath := filepath.Join(t.TempDir(), "catalog.json")
	first, err := FetchMarketplaceCatalog(context.Background(), MarketplaceCatalogOptions{
		URL:       server.URL,
		CachePath: cachePath,
		TTL:       time.Hour,
	})
	if err != nil {
		t.Fatalf("first FetchMarketplaceCatalog: %v", err)
	}
	second, err := FetchMarketplaceCatalog(context.Background(), MarketplaceCatalogOptions{
		URL:       server.URL,
		CachePath: cachePath,
		TTL:       time.Hour,
	})
	if err != nil {
		t.Fatalf("second FetchMarketplaceCatalog: %v", err)
	}
	if hits != 1 {
		t.Fatalf("expected second fetch to use cache, hits=%d", hits)
	}
	if first.Templates[0].Key != "docs" || !second.Cached {
		t.Fatalf("unexpected catalog results: first=%+v second=%+v", first, second)
	}
}
