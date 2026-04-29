package tools

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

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

	body, err := io.ReadAll(resp.Body)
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
	// Placeholder for web search implementation.
	// In the full version, this would integrate with a search API (e.g., DuckDuckGo, Google).
	_ = input.AllowedDomains
	_ = input.BlockedDomains
	return nil, fmt.Errorf("web search not yet implemented")
}

// SearchResult represents a single search result.
type SearchResult struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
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

func findTagStart(s, tag string) int {
	idx := strings.Index(s, "<"+tag)
	if idx < 0 {
		return -1
	}
	return idx
}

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
