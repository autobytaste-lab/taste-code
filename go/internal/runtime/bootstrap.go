// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// BootstrapPhase enum (ConfigLoaded → SessionCreated → MCPInitialized → RuntimeReady) and BootstrapPlan / BootstrapResult track phased startup diagnostics with per-phase status reporting.
package runtime

import (
	"fmt"
	"os"
	"path/filepath"
)

// BootstrapPhase represents a stage in the initialization sequence.
type BootstrapPhase string

const (
	PhaseConfigLoaded   BootstrapPhase = "config_loaded"
	PhaseSessionCreated BootstrapPhase = "session_created"
	PhaseMCPInitialized BootstrapPhase = "mcp_initialized"
	PhaseRuntimeReady   BootstrapPhase = "runtime_ready"
)

// BootstrapPlan describes the initialization steps.
type BootstrapPlan struct {
	ConfigPath string
	SessionDir string
	MCPServers []string // MCP server command paths or IDs
	BaseDir    string
}

// BootstrapResult holds the outcome of a bootstrap attempt.
type BootstrapResult struct {
	Phase       BootstrapPhase
	Status      string // "ok", "warning", "error"
	Description string
}

// Bootstrap orchestrates the full initialization sequence: config → session → MCP → runtime.
func Bootstrap(plan *BootstrapPlan) ([]*BootstrapResult, error) {
	var results []*BootstrapResult

	// Phase 1: Config loading
	result := bootstrapConfig(plan)
	results = append(results, result)
	if result.Status == "error" {
		return results, fmt.Errorf("bootstrap failed at config phase: %s", result.Description)
	}

	// Phase 2: Session creation
	result = bootstrapSession(plan)
	results = append(results, result)
	if result.Status == "error" {
		return results, fmt.Errorf("bootstrap failed at session phase: %s", result.Description)
	}

	// Phase 3: MCP initialization (best-effort)
	result = bootstrapMCP(plan)
	results = append(results, result)
	// MCP failure is a warning, not fatal

	// Phase 4: Runtime ready
	results = append(results, &BootstrapResult{
		Phase:       PhaseRuntimeReady,
		Status:      "ok",
		Description: "runtime initialized successfully",
	})

	return results, nil
}

// bootstrapConfig implements the bootstrap config operation.
func bootstrapConfig(plan *BootstrapPlan) *BootstrapResult {
	if plan.ConfigPath == "" {
		// Try default config locations
		for _, loc := range []string{
			filepath.Join(homeDir(), ".tastecode", "settings.json"),
			filepath.Join(plan.BaseDir, ".tastecode", "settings.json"),
		} {
			if _, err := os.Stat(loc); err == nil {
				plan.ConfigPath = loc
				break
			}
		}
	}

	if plan.ConfigPath != "" {
		return &BootstrapResult{
			Phase:       PhaseConfigLoaded,
			Status:      "ok",
			Description: fmt.Sprintf("config loaded from %s", plan.ConfigPath),
		}
	}

	return &BootstrapResult{
		Phase:       PhaseConfigLoaded,
		Status:      "warning",
		Description: "no config file found, using defaults",
	}
}

// bootstrapSession implements the bootstrap session operation.
func bootstrapSession(plan *BootstrapPlan) *BootstrapResult {
	if plan.SessionDir == "" {
		plan.SessionDir = filepath.Join(homeDir(), ".tastecode", "sessions")
	}

	if err := os.MkdirAll(plan.SessionDir, 0o755); err != nil {
		return &BootstrapResult{
			Phase:       PhaseSessionCreated,
			Status:      "error",
			Description: fmt.Sprintf("failed to create session directory: %v", err),
		}
	}

	return &BootstrapResult{
		Phase:       PhaseSessionCreated,
		Status:      "ok",
		Description: fmt.Sprintf("session directory ready at %s", plan.SessionDir),
	}
}

// bootstrapMCP implements the bootstrap mcp operation.
func bootstrapMCP(plan *BootstrapPlan) *BootstrapResult {
	if len(plan.MCPServers) == 0 {
		return &BootstrapResult{
			Phase:       PhaseMCPInitialized,
			Status:      "ok",
			Description: "no MCP servers configured",
		}
	}

	for _, server := range plan.MCPServers {
		if _, err := os.Stat(server); err != nil {
			return &BootstrapResult{
				Phase:       PhaseMCPInitialized,
				Status:      "warning",
				Description: fmt.Sprintf("MCP server not found: %s (will be loaded later)", server),
			}
		}
	}

	return &BootstrapResult{
		Phase:       PhaseMCPInitialized,
		Status:      "ok",
		Description: fmt.Sprintf("%d MCP servers configured and verified", len(plan.MCPServers)),
	}
}

// homeDir implements the home dir operation.
func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return home
}
