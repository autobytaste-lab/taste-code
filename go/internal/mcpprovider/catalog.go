// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpprovider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type CatalogError struct {
	Code       string
	Message    string
	Detail     string
	Field      string
	Stage      string
	Retryable  bool
	Suggestion string
	Metadata   map[string]string
}

// CatalogError.Error returns the error message for this error value.
func (e CatalogError) Error() string {
	if strings.TrimSpace(e.Message) != "" {
		return e.Message
	}
	if strings.TrimSpace(e.Detail) != "" {
		return e.Detail
	}
	if strings.TrimSpace(e.Code) != "" {
		return e.Code
	}
	return "marketplace catalog error"
}

// newCatalogError implements the new catalog error operation.
func newCatalogError(code, message, stage string, err error) CatalogError {
	out := CatalogError{Code: code, Message: message, Stage: stage}
	if err != nil {
		out.Detail = err.Error()
	}
	return out
}

const DefaultMarketplaceCatalogURL = "https://mcpsvr.com/servers.json"

type MarketplaceCatalogOptions struct {
	URL       string
	CachePath string
	TTL       time.Duration
	Client    *http.Client
}

type MarketplaceCatalog struct {
	Templates []MarketplaceTemplate `json:"templates"`
	SourceURL string                `json:"sourceUrl"`
	FetchedAt string                `json:"fetchedAt,omitempty"`
	Cached    bool                  `json:"cached,omitempty"`
}

// FetchMarketplaceCatalog implements the fetch marketplace catalog operation.
func FetchMarketplaceCatalog(ctx context.Context, options MarketplaceCatalogOptions) (MarketplaceCatalog, error) {
	sourceURL := strings.TrimSpace(options.URL)
	if sourceURL == "" {
		sourceURL = DefaultMarketplaceCatalogURL
	}
	ttl := options.TTL
	if ttl <= 0 {
		ttl = time.Hour
	}
	if strings.TrimSpace(options.CachePath) != "" {
		if catalog, ok := cachedMarketplaceCatalog(options.CachePath, sourceURL, ttl); ok {
			return catalog, nil
		}
	}
	client := options.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		apiErr := newCatalogError("catalog_invalid_url", "Marketplace catalog URL is invalid.", "catalog_fetch", err)
		apiErr.Field = "url"
		apiErr.Suggestion = "Check the catalog URL or reset to the default marketplace catalog."
		return MarketplaceCatalog{}, apiErr
	}
	resp, err := client.Do(req)
	if err != nil {
		if strings.TrimSpace(options.CachePath) != "" {
			if catalog, ok := cachedMarketplaceCatalog(options.CachePath, sourceURL, 0); ok {
				catalog.Cached = true
				return catalog, nil
			}
		}
		apiErr := newCatalogError("catalog_unreachable", "Could not reach marketplace catalog.", "catalog_fetch", err)
		apiErr.Retryable = true
		apiErr.Suggestion = "Check your network connection and retry, or use a cached/default catalog if available."
		return MarketplaceCatalog{}, apiErr
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := newCatalogError("catalog_unreachable", "Marketplace catalog returned an error.", "catalog_fetch", fmt.Errorf("HTTP %d", resp.StatusCode))
		apiErr.Retryable = resp.StatusCode >= 500
		apiErr.Metadata = map[string]string{"status": fmt.Sprintf("%d", resp.StatusCode)}
		return MarketplaceCatalog{}, apiErr
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return MarketplaceCatalog{}, newCatalogError("catalog_unreachable", "Could not read marketplace catalog response.", "catalog_fetch", err)
	}
	catalog, err := ParseMarketplaceCatalog(data)
	if err != nil {
		return MarketplaceCatalog{}, err
	}
	catalog.SourceURL = sourceURL
	catalog.FetchedAt = time.Now().UTC().Format(time.RFC3339)
	if strings.TrimSpace(options.CachePath) != "" {
		_ = writeMarketplaceCatalogCache(options.CachePath, catalog)
	}
	return catalog, nil
}

// ParseMarketplaceCatalog parses input for marketplace catalog.
func ParseMarketplaceCatalog(data []byte) (MarketplaceCatalog, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return MarketplaceCatalog{}, newCatalogError("catalog_invalid_shape", "Marketplace catalog is empty.", "catalog_parse", nil)
	}
	var templates []MarketplaceTemplate
	if len(data) > 0 && data[0] == '[' {
		if err := json.Unmarshal(data, &templates); err != nil {
			return MarketplaceCatalog{}, newCatalogError("catalog_invalid_json", "Marketplace catalog JSON is invalid.", "catalog_parse", err)
		}
	} else {
		var wrapped struct {
			Servers   []MarketplaceTemplate `json:"servers"`
			Templates []MarketplaceTemplate `json:"templates"`
		}
		if err := json.Unmarshal(data, &wrapped); err != nil {
			return MarketplaceCatalog{}, newCatalogError("catalog_invalid_json", "Marketplace catalog JSON is invalid.", "catalog_parse", err)
		}
		if len(wrapped.Servers) > 0 {
			templates = wrapped.Servers
		} else {
			templates = wrapped.Templates
		}
	}
	out := make([]MarketplaceTemplate, 0, len(templates))
	for _, template := range templates {
		template = normalizeMarketplaceTemplate(template)
		if strings.TrimSpace(template.Key) == "" && strings.TrimSpace(template.Name) == "" {
			continue
		}
		out = append(out, template)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(firstNonEmpty(out[i].Name, out[i].Key)) < strings.ToLower(firstNonEmpty(out[j].Name, out[j].Key))
	})
	return MarketplaceCatalog{Templates: out}, nil
}

// cachedMarketplaceCatalog implements the cached marketplace catalog operation.
func cachedMarketplaceCatalog(path, sourceURL string, ttl time.Duration) (MarketplaceCatalog, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return MarketplaceCatalog{}, false
	}
	if ttl > 0 && time.Since(info.ModTime()) > ttl {
		return MarketplaceCatalog{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return MarketplaceCatalog{}, false
	}
	var catalog MarketplaceCatalog
	if err := json.Unmarshal(data, &catalog); err != nil {
		return MarketplaceCatalog{}, false
	}
	if strings.TrimSpace(catalog.SourceURL) != "" && catalog.SourceURL != sourceURL {
		return MarketplaceCatalog{}, false
	}
	catalog.Cached = true
	return catalog, true
}

// writeMarketplaceCatalogCache implements the write marketplace catalog cache operation.
func writeMarketplaceCatalogCache(path string, catalog MarketplaceCatalog) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(catalog, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0644)
}
