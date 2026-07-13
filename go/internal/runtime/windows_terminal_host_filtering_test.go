// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import "testing"

func TestConversationFiltersWindowsTerminalToolsOnNonWindows(t *testing.T) {
	defs := []ToolDefinition{
		{Name: "read_file"},
		{Name: "windows_terminal.snapshot"},
		{Name: "windows_terminal.send_command"},
	}
	filtered := filterHostCompatibleToolDefinitionsForGOOSForTest(defs, "darwin")
	names := make(map[string]struct{}, len(filtered))
	for _, def := range filtered {
		names[def.Name] = struct{}{}
	}
	if _, ok := names["read_file"]; !ok {
		t.Fatal("read_file should remain")
	}
	if _, ok := names["windows_terminal.snapshot"]; ok {
		t.Fatal("windows_terminal.snapshot should be filtered on darwin")
	}
}

func filterHostCompatibleToolDefinitionsForGOOSForTest(defs []ToolDefinition, goos string) []ToolDefinition {
	filtered := make([]ToolDefinition, 0, len(defs))
	for _, def := range defs {
		if isHostCompatibleToolNameForGOOS(def.Name, goos) {
			filtered = append(filtered, def)
		}
	}
	return filtered
}
