// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package AutoByTaste

import (
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestRequestForMapsMcpGoToolArguments(t *testing.T) {
	req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{
		"name":        "mcp-go",
		"args":        "build wrapper",
		"max_results": 7,
	}}}

	got := requestFor("AutoByTaste_run", req)
	if got.Action != "run" {
		t.Fatalf("action = %q", got.Action)
	}
	if got.Name != "mcp-go" {
		t.Fatalf("name = %q", got.Name)
	}
	if got.Args != "build wrapper" {
		t.Fatalf("args = %q", got.Args)
	}
	if got.MaxResults != 7 {
		t.Fatalf("max_results = %d", got.MaxResults)
	}
}

func TestRequestForMapsPluginMcpBuilderArguments(t *testing.T) {
	req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{
		"repo_url":   "https://github.com/example/demo",
		"output_dir": "/tmp/out",
		"run_id":     "run-1",
		"live":       true,
		"bundle":     true,
	}}}

	got := requestFor("AutoByTaste_plugin_mcp_build", req)
	if got.Action != "plugin_mcp_build" {
		t.Fatalf("action = %q", got.Action)
	}
	if got.RepoURL != "https://github.com/example/demo" || got.OutputDir != "/tmp/out" || got.RunID != "run-1" {
		t.Fatalf("builder args not mapped: %#v", got)
	}
	if !got.Live || !got.Bundle {
		t.Fatalf("live/bundle not mapped: %#v", got)
	}
}
