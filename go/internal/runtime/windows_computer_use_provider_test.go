// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import "testing"

func TestNormalizeWindowsComputerUseProviderConfigDefaults(t *testing.T) {
	cfg := NormalizeWindowsComputerUseProviderConfig(WindowsComputerUseProviderConfig{})

	if cfg.ID != "windows-mcp-local" {
		t.Fatalf("ID = %q; want windows-mcp-local", cfg.ID)
	}
	if cfg.Kind != "windows_computer_use" {
		t.Fatalf("Kind = %q; want windows_computer_use", cfg.Kind)
	}
	if cfg.Backend != "windows-mcp" {
		t.Fatalf("Backend = %q; want windows-mcp", cfg.Backend)
	}
	if cfg.Transport != "stdio" {
		t.Fatalf("Transport = %q; want stdio", cfg.Transport)
	}
	if cfg.Command != "uvx" {
		t.Fatalf("Command = %q; want uvx", cfg.Command)
	}
	if len(cfg.Args) != 2 || cfg.Args[0] != "windows-mcp" || cfg.Args[1] != "serve" {
		t.Fatalf("Args = %#v; want [windows-mcp serve]", cfg.Args)
	}
}

func TestValidateWindowsMCPTools(t *testing.T) {
	status := ValidateWindowsMCPTools([]string{"Snapshot", "Screenshot", "Click", "Type", "Shortcut", "WaitFor"})
	if !status.Healthy {
		t.Fatalf("Healthy = false; missing=%v error=%q", status.MissingTools, status.Error)
	}
	if status.Phase != "healthy" {
		t.Fatalf("Phase = %q; want healthy", status.Phase)
	}

	missing := ValidateWindowsMCPTools([]string{"Snapshot", "Type"})
	if missing.Healthy {
		t.Fatal("Healthy = true; want false for missing tools")
	}
	if len(missing.MissingTools) != 3 {
		t.Fatalf("MissingTools = %#v; want Click, Shortcut, WaitFor", missing.MissingTools)
	}
	if missing.Phase != "missing_tools" {
		t.Fatalf("Phase = %q; want missing_tools", missing.Phase)
	}
}

func TestWindowsProviderStatusSecurityWarning(t *testing.T) {
	cfg := NormalizeWindowsComputerUseProviderConfig(WindowsComputerUseProviderConfig{
		Transport: "streamable-http",
		Host:      "0.0.0.0",
		Port:      8000,
		AuthMode:  "none",
	})
	status := WindowsComputerUseStatusFromConfig(cfg, "windows", []string{"Snapshot", "Click", "Type", "Shortcut", "WaitFor"})
	if status.SecurityWarning == "" {
		t.Fatal("expected security warning for unauthenticated non-localhost HTTP provider")
	}
	if status.Healthy {
		t.Fatal("expected unsafe provider to be unhealthy")
	}
}
