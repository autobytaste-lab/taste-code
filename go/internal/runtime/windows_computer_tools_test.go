// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import "testing"

func TestWindowsComputerUseToolSurfaceComplete(t *testing.T) {
	want := map[string]string{
		"windows_computer.app":          "App",
		"windows_computer.powershell":   "PowerShell",
		"windows_computer.screenshot":   "Screenshot",
		"windows_computer.snapshot":     "Snapshot",
		"windows_computer.click":        "Click",
		"windows_computer.type":         "Type",
		"windows_computer.scroll":       "Scroll",
		"windows_computer.move":         "Move",
		"windows_computer.shortcut":     "Shortcut",
		"windows_computer.wait":         "Wait",
		"windows_computer.wait_for":     "WaitFor",
		"windows_computer.multi_select": "MultiSelect",
		"windows_computer.multi_edit":   "MultiEdit",
		"windows_computer.clipboard":    "Clipboard",
		"windows_computer.process":      "Process",
		"windows_computer.notification": "Notification",
		"windows_computer.filesystem":   "FileSystem",
		"windows_computer.registry":     "Registry",
		"windows_computer.scrape":       "Scrape",
	}
	if len(windowsComputerUseAliasToProviderTool) != len(want) {
		t.Fatalf("alias count = %d; want %d", len(windowsComputerUseAliasToProviderTool), len(want))
	}
	for alias, providerTool := range want {
		if got := windowsComputerUseAliasToProviderTool[alias]; got != providerTool {
			t.Fatalf("%s maps to %q; want %q", alias, got, providerTool)
		}
		if !isWindowsComputerUseToolName(alias) {
			t.Fatalf("%s not recognized as Windows computer-use tool", alias)
		}
	}
}

func TestNormalizeWindowsComputerUseProviderToolAliases(t *testing.T) {
	cases := map[string]string{
		"PowerShell":   "PowerShell",
		"powershell":   "PowerShell",
		"shell":        "PowerShell",
		"wait-for":     "WaitFor",
		"wait_for":     "WaitFor",
		"multi-select": "MultiSelect",
		"multi_edit":   "MultiEdit",
		"file-system":  "FileSystem",
		"registry":     "Registry",
	}
	for input, want := range cases {
		if got := normalizeWindowsComputerUseProviderTool(input); got != want {
			t.Fatalf("normalizeWindowsComputerUseProviderTool(%q) = %q; want %q", input, got, want)
		}
	}
}
