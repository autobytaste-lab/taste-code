// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tools

import (
	"encoding/json"
	"fmt"
	"testing"
)

// TestSearchWebAutoByTaste is an integration test that calls the real search engine.
func TestSearchWebAutoByTaste(t *testing.T) {
	t.Log("Testing web_search for query: 'auto by taste'")

	input := WebSearchInput{
		Query: "auto by taste",
	}

	output, err := SearchWebOutput(input)
	if err != nil {
		t.Fatalf("SearchWebOutput failed: %v", err)
	}

	// Print the full output
	data, _ := json.MarshalIndent(output, "", "  ")
	fmt.Printf("\n=== Web Search Results ===\n%s\n========================\n", string(data))

	if len(output.Results) == 0 {
		t.Fatal("expected at least one result")
	}

	// Check structured results (the second element is the structured content)
	if len(output.Results) < 2 {
		t.Fatalf("expected at least 2 result elements, got %d", len(output.Results))
	}

	// contentMap contains the structured results
	contentMap := output.Results[1].(map[string]interface{})
	contentRaw := contentMap["content"]
	
	var contents []SearchResult
	var ok bool
	
	// Try direct []SearchResult assertion first
	if contents, ok = contentRaw.([]SearchResult); !ok {
		// Try []interface{} fallback
		if rawSlice, ok := contentRaw.([]interface{}); ok {
			contents = make([]SearchResult, len(rawSlice))
			for i, item := range rawSlice {
				if m, ok := item.(map[string]interface{}); ok {
					contents[i] = SearchResult{
						Title:   m["title"].(string),
						URL:     m["url"].(string),
						Snippet: m["snippet"].(string),
					}
				}
			}
		}
	}

	if !ok || len(contents) == 0 {
		t.Fatalf("expected at least one structured search result, got %d (type: %T)", len(contents), contentRaw)
	}

	t.Logf("Found %d results", len(contents))
	t.Logf("Summary: %v", output.Results[0])
}