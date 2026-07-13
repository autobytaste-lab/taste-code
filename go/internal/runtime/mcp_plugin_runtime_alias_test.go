// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"testing"
)

func TestMcpToolRegistryResolveServerNameAcceptsPluginRuntimeAliases(t *testing.T) {
	registry := NewMcpToolRegistry()
	registry.RegisterServer(
		"pronunciation-mcp_bundled__pronunciation",
		McpConnected,
		[]McpToolInfo{{Name: "analyze_pronunciation"}},
		nil,
		nil,
	)

	for _, name := range []string{
		"pronunciation",
		"pronunciation-mcp_bundled",
		"pronunciation-mcp",
		"tastecode-plugin-pronunciation-mcp-pronunciation",
	} {
		resolved, ok := registry.ResolveServerName(name)
		if !ok {
			t.Fatalf("ResolveServerName(%q) ok=false", name)
		}
		if resolved != "pronunciation-mcp_bundled__pronunciation" {
			t.Fatalf("ResolveServerName(%q) = %q", name, resolved)
		}
	}
}

func TestHandleMcpToolBuiltinListToolsAcceptsPluginRuntimeAlias(t *testing.T) {
	oldRegistry := defaultMcpRegistry
	defaultMcpRegistry = NewMcpToolRegistry()
	t.Cleanup(func() { defaultMcpRegistry = oldRegistry })

	defaultMcpRegistry.RegisterServer(
		"pronunciation-mcp_bundled__pronunciation",
		McpConnected,
		[]McpToolInfo{{Name: "analyze_pronunciation"}},
		nil,
		nil,
	)

	raw, err := handleMcpToolBuiltin(`{"server":"pronunciation","tool":"__list_tools"}`)
	if err != nil {
		t.Fatalf("handleMcpToolBuiltin list tools: %v", err)
	}
	var got struct {
		Server string        `json:"server"`
		Tools  []McpToolInfo `json:"tools"`
		Count  int           `json:"count"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("decode output: %v; raw=%s", err, raw)
	}
	if got.Server != "pronunciation-mcp_bundled__pronunciation" {
		t.Fatalf("server = %q", got.Server)
	}
	if got.Count != 1 || len(got.Tools) != 1 || got.Tools[0].Name != "analyze_pronunciation" {
		t.Fatalf("unexpected tools: %+v", got)
	}
}
