// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"fmt"
	"sort"
	"strings"
)

const (
	WindowsComputerUseProviderKind      = "windows_computer_use"
	WindowsComputerUseBackendWindowsMCP = "windows-mcp"
	DefaultWindowsComputerUseProviderID = "windows-mcp-local"
)

var requiredWindowsMCPTools = []string{"Snapshot", "Click", "Type", "Shortcut", "WaitFor"}

type WindowsComputerUseProviderConfig struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Backend   string   `json:"backend"`
	Transport string   `json:"transport"`
	Command   string   `json:"command,omitempty"`
	Args      []string `json:"args,omitempty"`
	Host      string   `json:"host,omitempty"`
	Port      int      `json:"port,omitempty"`
	AuthMode  string   `json:"authMode,omitempty"`
	Enabled   bool     `json:"enabled"`
}

type WindowsComputerUseStatus struct {
	Configured      bool     `json:"configured"`
	Healthy         bool     `json:"healthy"`
	Phase           string   `json:"phase"`
	HostOS          string   `json:"hostOS"`
	ProviderID      string   `json:"providerId"`
	Backend         string   `json:"backend"`
	Transport       string   `json:"transport"`
	Endpoint        string   `json:"endpoint,omitempty"`
	AvailableTools  []string `json:"availableTools,omitempty"`
	MissingTools    []string `json:"missingTools,omitempty"`
	SecurityWarning string   `json:"securityWarning,omitempty"`
	Error           string   `json:"error,omitempty"`
}

func NormalizeWindowsComputerUseProviderConfig(cfg WindowsComputerUseProviderConfig) WindowsComputerUseProviderConfig {
	cfg.ID = strings.TrimSpace(cfg.ID)
	if cfg.ID == "" {
		cfg.ID = DefaultWindowsComputerUseProviderID
	}
	cfg.Kind = strings.TrimSpace(cfg.Kind)
	if cfg.Kind == "" {
		cfg.Kind = WindowsComputerUseProviderKind
	}
	cfg.Backend = strings.TrimSpace(cfg.Backend)
	if cfg.Backend == "" {
		cfg.Backend = WindowsComputerUseBackendWindowsMCP
	}
	cfg.Transport = strings.TrimSpace(cfg.Transport)
	if cfg.Transport == "" {
		cfg.Transport = "stdio"
	}
	cfg.Command = strings.TrimSpace(cfg.Command)
	if cfg.Command == "" && cfg.Transport == "stdio" {
		cfg.Command = "uvx"
	}
	if len(cfg.Args) == 0 && cfg.Transport == "stdio" {
		cfg.Args = []string{"windows-mcp", "serve"}
	}
	cfg.Host = strings.TrimSpace(cfg.Host)
	if cfg.Host == "" && cfg.Transport != "stdio" {
		cfg.Host = "127.0.0.1"
	}
	cfg.AuthMode = strings.TrimSpace(cfg.AuthMode)
	if cfg.AuthMode == "" {
		cfg.AuthMode = "none"
	}
	return cfg
}

func ValidateWindowsMCPTools(tools []string) WindowsComputerUseStatus {
	seen := make(map[string]struct{}, len(tools))
	available := make([]string, 0, len(tools))
	for _, tool := range tools {
		name := strings.TrimSpace(tool)
		if name == "" {
			continue
		}
		seen[strings.ToLower(name)] = struct{}{}
		available = append(available, name)
	}
	sort.Strings(available)
	missing := make([]string, 0)
	for _, required := range requiredWindowsMCPTools {
		if _, ok := seen[strings.ToLower(required)]; !ok {
			missing = append(missing, required)
		}
	}
	status := WindowsComputerUseStatus{AvailableTools: available, MissingTools: missing}
	if len(missing) == 0 {
		status.Healthy = true
		status.Phase = "healthy"
		return status
	}
	status.Phase = "missing_tools"
	status.Error = fmt.Sprintf("Windows-MCP provider is missing required tools: %s", strings.Join(missing, ", "))
	return status
}

func WindowsComputerUseStatusFromConfig(cfg WindowsComputerUseProviderConfig, hostOS string, tools []string) WindowsComputerUseStatus {
	cfg = NormalizeWindowsComputerUseProviderConfig(cfg)
	status := ValidateWindowsMCPTools(tools)
	status.Configured = cfg.Enabled
	status.HostOS = strings.TrimSpace(hostOS)
	status.ProviderID = cfg.ID
	status.Backend = cfg.Backend
	status.Transport = cfg.Transport
	if cfg.Transport != "stdio" && cfg.Host != "" && cfg.Port > 0 {
		status.Endpoint = fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	}
	if status.HostOS != "windows" {
		status.Healthy = false
		status.Phase = "unavailable_host"
		status.Error = "Windows computer-use provider requires a Windows host or explicitly configured trusted Windows endpoint"
	}
	if warning := windowsProviderSecurityWarning(cfg); warning != "" {
		status.SecurityWarning = warning
		status.Healthy = false
		status.Phase = "unsafe_transport"
		status.Error = warning
	}
	return status
}

func windowsProviderSecurityWarning(cfg WindowsComputerUseProviderConfig) string {
	transport := strings.ToLower(strings.TrimSpace(cfg.Transport))
	if transport == "" || transport == "stdio" {
		return ""
	}
	host := strings.ToLower(strings.TrimSpace(cfg.Host))
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if !local && strings.EqualFold(cfg.AuthMode, "none") {
		return "Windows computer-use HTTP/SSE provider must bind to localhost or require authentication"
	}
	return ""
}
