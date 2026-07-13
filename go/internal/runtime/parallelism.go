// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import goruntime "runtime"

const (
	defaultMaxReadToolParallelism  = 16
	defaultMaxSearchParallelism    = 32
	defaultMaxExplorerParallelism  = 16
	defaultMaxAgentLaneParallelism = 8
)

// ParallelismConfig controls bounded, hardware-aware parallel execution.
type ParallelismConfig struct {
	Enabled                 bool
	ToolReadParallelism     int
	ToolWriteParallelism    int
	SearchParallelism       int
	ExplorerParallelism     int
	AgentLaneParallelism    int
	MCPParallelismPerServer int
}

// DetectParallelism derives conservative defaults from the available Go scheduler
// capacity. It uses GOMAXPROCS so container or process CPU limits are respected.
func DetectParallelism() ParallelismConfig {
	cpu := goruntime.GOMAXPROCS(0)
	if cpu <= 0 {
		cpu = goruntime.NumCPU()
	}
	if cpu <= 0 {
		cpu = 1
	}

	return ParallelismConfig{
		Enabled:                 true,
		ToolReadParallelism:     clampInt(cpu, 1, defaultMaxReadToolParallelism),
		ToolWriteParallelism:    1,
		SearchParallelism:       clampInt(cpu*2, 1, defaultMaxSearchParallelism),
		ExplorerParallelism:     clampInt(cpu, 1, defaultMaxExplorerParallelism),
		AgentLaneParallelism:    clampInt(maxInt(3, cpu/4), 1, defaultMaxAgentLaneParallelism),
		MCPParallelismPerServer: clampInt(maxInt(2, cpu/8), 1, 4),
	}
}

// normalizeParallelismConfig implements the normalize parallelism config operation.
func normalizeParallelismConfig(cfg ParallelismConfig) ParallelismConfig {
	defaults := DetectParallelism()
	if !cfg.Enabled {
		defaults.Enabled = false
		return defaults
	}
	if cfg.ToolReadParallelism > 0 {
		defaults.ToolReadParallelism = cfg.ToolReadParallelism
	}
	if cfg.ToolWriteParallelism > 0 {
		defaults.ToolWriteParallelism = cfg.ToolWriteParallelism
	}
	if cfg.SearchParallelism > 0 {
		defaults.SearchParallelism = cfg.SearchParallelism
	}
	if cfg.ExplorerParallelism > 0 {
		defaults.ExplorerParallelism = cfg.ExplorerParallelism
	}
	if cfg.AgentLaneParallelism > 0 {
		defaults.AgentLaneParallelism = cfg.AgentLaneParallelism
	}
	if cfg.MCPParallelismPerServer > 0 {
		defaults.MCPParallelismPerServer = cfg.MCPParallelismPerServer
	}
	return defaults
}

// clampInt implements the clamp int operation.
func clampInt(value, minValue, maxValue int) int {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

// maxInt implements the max int operation.
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
