package tastecodeapp

import (
	"context"
	"fmt"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
)

func formatConnectedLine(model, provider string) string {
	return fmt.Sprintf("Connected: %s via %s", model, provider)
}
func checkProviderHealth(parent context.Context, client *api.Client) (string, string) {
	if client == nil {
		return "unavailable", "api client is nil"
	}
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	if err := client.CheckHealth(ctx); err != nil {
		return "unavailable", err.Error()
	}
	return "connected", ""
}
func runtimePermissionMode(mode config.PermissionMode) runtimepkg.PermissionMode {
	switch mode {
	case config.PermissionReadOnly:
		return runtimepkg.PermissionReadOnly
	case config.PermissionWorkspaceWrite:
		return runtimepkg.PermissionWorkspaceWrite
	case config.PermissionDangerFullAccess:
		return runtimepkg.PermissionDangerFull
	default:
		return runtimepkg.PermissionDangerFull
	}
}
func configPermissionModeFromRuntime(mode runtimepkg.PermissionMode) config.PermissionMode {
	switch mode {
	case runtimepkg.PermissionReadOnly:
		return config.PermissionReadOnly
	case runtimepkg.PermissionDangerFull:
		return config.PermissionDangerFullAccess
	default:
		return config.PermissionDangerFullAccess
	}
}
func runtimeMaxIterations(cfg *config.RuntimeFeatureConfig) int {
	if cfg != nil && cfg.MaxIterations > 0 {
		return cfg.MaxIterations
	}
	return runtimepkg.DefaultMaxIterations()
}
func runtimeAutoCompactionThreshold(cfg *config.RuntimeFeatureConfig) uint32 {
	if cfg != nil && cfg.Compaction.InputTokenThreshold > 0 {
		return uint32(cfg.Compaction.InputTokenThreshold)
	}
	return runtimepkg.DefaultAutoCompactionThreshold()
}
func runtimeParallelismConfig(cfg *config.RuntimeFeatureConfig) runtimepkg.ParallelismConfig {
	if cfg == nil {
		return runtimepkg.DetectParallelism()
	}
	perf := cfg.Performance
	enabled := true
	if perf.Auto != nil {
		enabled = *perf.Auto
	}
	return runtimepkg.ParallelismConfig{
		Enabled:                 enabled,
		ToolReadParallelism:     perf.ToolReadParallelism,
		ToolWriteParallelism:    perf.ToolWriteParallelism,
		SearchParallelism:       perf.SearchParallelism,
		ExplorerParallelism:     perf.ExplorerParallelism,
		AgentLaneParallelism:    perf.AgentLaneParallelism,
		MCPParallelismPerServer: perf.MCPParallelismPerServer,
	}
}

const defaultMCPShutdownTimeout = 2 * time.Second
