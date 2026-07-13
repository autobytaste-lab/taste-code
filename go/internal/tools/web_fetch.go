// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// FetchURL fetches a URL via http.Client with configurable timeout, strips HTML tags to return plain text content as WebFetchResult matching Rust's web_fetch tool behavior.
package tools

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const maxWebResponseBytes = 5 * 1024 * 1024

// WebFetchResult holds the result of a web fetch operation.
type WebFetchResult struct {
	URL     string
	Status  int
	Content string // Extracted text content (not raw HTML)
	Error   error
}

// FetchURL fetches a URL and returns its content as plain text.
func FetchURL(url string, timeout time.Duration) (*WebFetchResult, error) {
	client := &http.Client{
		Timeout: timeout,
	}

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", "tastecode/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return &WebFetchResult{URL: url, Error: err}, nil
	}
	defer resp.Body.Close()

	body, err := readLimitedWebBody(resp.Body)
	if err != nil {
		return &WebFetchResult{URL: url, Status: resp.StatusCode, Error: err}, nil
	}

	content := extractText(string(body))

	return &WebFetchResult{
		URL:     url,
		Status:  resp.StatusCode,
		Content: content,
	}, nil
}

// WebSearchInput holds parameters for a web search operation.
type WebSearchInput struct {
	Query          string   `json:"query"`
	AllowedDomains []string `json:"allowed_domains,omitempty"`
	BlockedDomains []string `json:"blocked_domains,omitempty"`
}

// SearchWeb performs a web search and returns results.
func SearchWeb(input WebSearchInput) ([]SearchResult, error) {
	results, _, err := searchWebResults(input)
	return results, err
}

// WebSearchOutput is the Rust-compatible structured search response.
type WebSearchOutput struct {
	Query           string        `json:"query"`
	Results         []interface{} `json:"results"`
	DurationSeconds float64       `json:"duration_seconds"`
}

// SearchWebOutput performs a web search and returns the structured tool output.
func SearchWebOutput(input WebSearchInput) (*WebSearchOutput, error) {
	results, duration, err := searchWebResults(input)
	if err != nil {
		return nil, err
	}
	summary := webSearchSummary(input.Query, results)
	return &WebSearchOutput{
		Query: input.Query,
		Results: []interface{}{
			summary,
			map[string]interface{}{
				"tool_use_id": "web_search_1",
				"content":     results,
			},
		},
		DurationSeconds: duration.Seconds(),
	}, nil
}

// searchWebResults implements the search web results operation.
func searchWebResults(input WebSearchInput) ([]SearchResult, time.Duration, error) {
	started := time.Now()
	searchURL, err := buildSearchURL(input.Query)
	if err != nil {
		return nil, 0, err
	}
	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest(http.MethodGet, searchURL, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("create search request: %w", err)
	}
	req.Header.Set("User-Agent", "tastecode-go-tools/0.1")
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := readLimitedWebBody(resp.Body)
	if err != nil {
		return nil, 0, err
	}

	results := extractSearchHits(string(body))
	if len(results) == 0 {
		results = extractGenericSearchLinks(string(body))
	}
	results = filterSearchResultsByDomain(results, input.AllowedDomains, input.BlockedDomains)
	results = dedupeSearchResults(results)
	if len(results) > 8 {
		results = results[:8]
	}
	return results, time.Since(started), nil
}

// readLimitedWebBody implements the read limited web body operation.
func readLimitedWebBody(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxWebResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxWebResponseBytes {
		body = body[:maxWebResponseBytes]
	}
	return body, nil
}

// SearchResult represents a single search result.
type SearchResult struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

// webSearchSummary implements the web search summary operation.
func webSearchSummary(query string, results []SearchResult) string {
	if len(results) == 0 {
		return fmt.Sprintf("No web search results matched the query %q.", query)
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Search results for %q. Include a Sources section in the final answer.", query))
	for _, result := range results {
		b.WriteString("\n- [")
		b.WriteString(result.Title)
		b.WriteString("](")
		b.WriteString(result.URL)
		b.WriteString(")")
	}
	return b.String()
}

// buildSearchURL implements the build search url operation.
func buildSearchURL(query string) (string, error) {
	base := os.Getenv("TASTECODE_WEB_SEARCH_BASE_URL")
	if base == "" {
		base = "https://html.duckduckgo.com/html/"
	}
	parsed, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid web search base URL: %s", base)
	}
	values := parsed.Query()
	values.Set("q", query)
	parsed.RawQuery = values.Encode()
	return parsed.String(), nil
}

// extractSearchHits implements the extract search hits operation.
func extractSearchHits(html string) []SearchResult {
	var hits []SearchResult
	remaining := html
	for {
		idx := strings.Index(remaining, "result__a")
		if idx < 0 {
			break
		}
		afterClass := remaining[idx:]
		hrefIdx := strings.Index(afterClass, "href=")
		if hrefIdx < 0 {
			remaining = afterClass[1:]
			continue
		}
		hrefSlice := afterClass[hrefIdx+5:]
		rawURL, rest, ok := extractQuotedValue(hrefSlice)
		if !ok {
			remaining = afterClass[1:]
			continue
		}
		closeIdx := strings.IndexByte(rest, '>')
		if closeIdx < 0 {
			remaining = afterClass[1:]
			continue
		}
		afterTag := rest[closeIdx+1:]
		endIdx := strings.Index(afterTag, "</a>")
		if endIdx < 0 {
			remaining = afterTag
			continue
		}
		if decodedURL, ok := decodeDuckDuckGoRedirect(rawURL); ok {
			hits = append(hits, SearchResult{
				Title:   strings.TrimSpace(extractText(afterTag[:endIdx])),
				URL:     decodedURL,
				Snippet: extractDuckDuckGoSnippet(afterTag[endIdx+4:]),
			})
		}
		remaining = afterTag[endIdx+4:]
	}
	return hits
}

// extractDuckDuckGoSnippet implements the extract duck duck go snippet operation.
func extractDuckDuckGoSnippet(afterAnchor string) string {
	nextResultIdx := strings.Index(afterAnchor, "result__a")
	searchArea := afterAnchor
	if nextResultIdx >= 0 {
		searchArea = afterAnchor[:nextResultIdx]
	}

	snippetIdx := strings.Index(searchArea, "result__snippet")
	if snippetIdx < 0 {
		return ""
	}
	afterClass := searchArea[snippetIdx:]
	closeIdx := strings.IndexByte(afterClass, '>')
	if closeIdx < 0 {
		return ""
	}
	afterTag := afterClass[closeIdx+1:]
	endIdx := strings.Index(afterTag, "</")
	if endIdx < 0 {
		return ""
	}
	return strings.TrimSpace(extractText(afterTag[:endIdx]))
}

// extractGenericSearchLinks implements the extract generic search links operation.
func extractGenericSearchLinks(html string) []SearchResult {
	var hits []SearchResult
	remaining := html
	for {
		idx := strings.Index(remaining, "<a")
		if idx < 0 {
			break
		}
		afterAnchor := remaining[idx:]
		hrefIdx := strings.Index(afterAnchor, "href=")
		if hrefIdx < 0 {
			remaining = afterAnchor[2:]
			continue
		}
		hrefSlice := afterAnchor[hrefIdx+5:]
		rawURL, rest, ok := extractQuotedValue(hrefSlice)
		if !ok {
			remaining = afterAnchor[2:]
			continue
		}
		closeIdx := strings.IndexByte(rest, '>')
		if closeIdx < 0 {
			remaining = afterAnchor[2:]
			continue
		}
		afterTag := rest[closeIdx+1:]
		endIdx := strings.Index(afterTag, "</a>")
		if endIdx < 0 {
			remaining = afterAnchor[2:]
			continue
		}
		title := strings.TrimSpace(extractText(afterTag[:endIdx]))
		if title == "" {
			remaining = afterTag[endIdx+4:]
			continue
		}
		decodedURL, ok := decodeDuckDuckGoRedirect(rawURL)
		if ok && (strings.HasPrefix(decodedURL, "http://") || strings.HasPrefix(decodedURL, "https://")) {
			hits = append(hits, SearchResult{Title: title, URL: decodedURL})
		}
		remaining = afterTag[endIdx+4:]
	}
	return hits
}

// extractQuotedValue implements the extract quoted value operation.
func extractQuotedValue(input string) (string, string, bool) {
	if input == "" {
		return "", "", false
	}
	quote := input[0]
	if quote != '"' && quote != '\'' {
		return "", "", false
	}
	rest := input[1:]
	end := strings.IndexByte(rest, quote)
	if end < 0 {
		return "", "", false
	}
	return rest[:end], rest[end+1:], true
}

// decodeDuckDuckGoRedirect implements the decode duck duck go redirect operation.
func decodeDuckDuckGoRedirect(raw string) (string, bool) {
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return decodeHTMLEntities(raw), true
	}
	joined := raw
	if strings.HasPrefix(raw, "//") {
		joined = "https:" + raw
	} else if strings.HasPrefix(raw, "/") {
		joined = "https://duckduckgo.com" + raw
	} else {
		return "", false
	}
	parsed, err := url.Parse(joined)
	if err != nil {
		return "", false
	}
	if parsed.Path == "/l/" || parsed.Path == "/l" {
		if redirected := parsed.Query().Get("uddg"); redirected != "" {
			return decodeHTMLEntities(redirected), true
		}
	}
	return joined, true
}

// filterSearchResultsByDomain implements the filter search results by domain operation.
func filterSearchResultsByDomain(results []SearchResult, allowedDomains, blockedDomains []string) []SearchResult {
	if len(allowedDomains) == 0 && len(blockedDomains) == 0 {
		return results
	}
	filtered := make([]SearchResult, 0, len(results))
	for _, result := range results {
		host := searchResultHost(result.URL)
		if host == "" {
			continue
		}
		if matchesDomainList(host, blockedDomains) {
			continue
		}
		if len(allowedDomains) > 0 && !matchesDomainList(host, allowedDomains) {
			continue
		}
		filtered = append(filtered, result)
	}
	return filtered
}

// searchResultHost implements the search result host operation.
func searchResultHost(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}

// matchesDomainList implements the matches domain list operation.
func matchesDomainList(host string, domains []string) bool {
	for _, domain := range domains {
		normalized := normalizeSearchDomain(domain)
		if normalized != "" && (host == normalized || strings.HasSuffix(host, "."+normalized)) {
			return true
		}
	}
	return false
}

// normalizeSearchDomain implements the normalize search domain operation.
func normalizeSearchDomain(domain string) string {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return ""
	}
	if parsed, err := url.Parse(domain); err == nil && parsed.Hostname() != "" {
		domain = parsed.Hostname()
	}
	domain = strings.TrimPrefix(domain, ".")
	domain = strings.TrimSuffix(domain, "/")
	return strings.ToLower(domain)
}

// dedupeSearchResults implements the dedupe search results operation.
func dedupeSearchResults(results []SearchResult) []SearchResult {
	seen := make(map[string]bool, len(results))
	deduped := make([]SearchResult, 0, len(results))
	for _, result := range results {
		if result.URL == "" || seen[result.URL] {
			continue
		}
		seen[result.URL] = true
		deduped = append(deduped, result)
	}
	return deduped
}

// decodeHTMLEntities implements the decode html entities operation.
func decodeHTMLEntities(input string) string {
	input = strings.ReplaceAll(input, "&amp;", "&")
	input = strings.ReplaceAll(input, "&lt;", "<")
	input = strings.ReplaceAll(input, "&gt;", ">")
	input = strings.ReplaceAll(input, "&quot;", "\"")
	input = strings.ReplaceAll(input, "&#39;", "'")
	input = strings.ReplaceAll(input, "&nbsp;", " ")
	return input
}

// extractText attempts to extract readable text from HTML content.
func extractText(html string) string {
	// Simple extraction: remove common HTML tags and normalize whitespace.
	result := html
	// Remove script and style elements first
	for _, tag := range []string{"script", "style"} {
		result = stripTag(result, tag)
	}
	// Remove remaining HTML tags
	result = stripTags(result)
	// Decode common entities
	result = strings.ReplaceAll(result, "&nbsp;", " ")
	result = strings.ReplaceAll(result, "&amp;", "&")
	result = strings.ReplaceAll(result, "&lt;", "<")
	result = strings.ReplaceAll(result, "&gt;", ">")
	result = strings.ReplaceAll(result, "&quot;", "\"")
	// Normalize whitespace
	result = normalizeWhitespace(result)
	return result
}

// stripTag implements the strip tag operation.
func stripTag(s, tag string) string {
	start := 0
	for {
		idx := findTagStart(s[start:], tag)
		if idx < 0 {
			break
		}
		endIdx := strings.Index(s[start:], "</"+tag+">")
		if endIdx >= 0 {
			before := s[:start+idx]
			after := s[start+endIdx+len(tag)+3:]
			s = before + after
		} else {
			break
		}
		start += idx
	}
	return s
}

// findTagStart implements the find tag start operation.
func findTagStart(s, tag string) int {
	idx := strings.Index(s, "<"+tag)
	if idx < 0 {
		return -1
	}
	return idx
}

// stripTags implements the strip tags operation.
func stripTags(s string) string {
	var result []byte
	inTag := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '<':
			inTag = true
		case '>':
			if inTag {
				inTag = false
				result = append(result, ' ')
			}
		default:
			if !inTag {
				result = append(result, s[i])
			}
		}
	}
	return string(result)
}

// normalizeWhitespace implements the normalize whitespace operation.
func normalizeWhitespace(s string) string {
	var result []rune
	lastWasSpace := false
	for _, r := range s {
		switch {
		case r == ' ' || r == '\t':
			if !lastWasSpace {
				result = append(result, ' ')
				lastWasSpace = true
			}
		case r == '\n' || r == '\r':
			result = append(result, '\n')
			lastWasSpace = false
		default:
			result = append(result, r)
			lastWasSpace = false
		}
	}
	return string(result)
}
