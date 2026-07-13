// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"fmt"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
)

// formatConnectedLine implements the format connected line operation.
func formatConnectedLine(model, provider string) string {
	return fmt.Sprintf("Connected: %s via %s", model, provider)
}

// checkProviderHealth implements the check provider health operation.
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

// runtimePermissionMode implements the runtime permission mode operation.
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

// configPermissionModeFromRuntime implements the config permission mode from runtime operation.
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

// runtimeMaxIterations implements the runtime max iterations operation.
func runtimeMaxIterations(cfg *config.RuntimeFeatureConfig) int {
	if cfg != nil && cfg.MaxIterations > 0 {
		return cfg.MaxIterations
	}
	return runtimepkg.DefaultMaxIterations()
}

// runtimeAutoCompactionThreshold implements the runtime auto compaction threshold operation.
func runtimeAutoCompactionThreshold(cfg *config.RuntimeFeatureConfig) uint32 {
	if cfg != nil && cfg.Compaction.InputTokenThreshold > 0 {
		return uint32(cfg.Compaction.InputTokenThreshold)
	}
	return runtimepkg.DefaultAutoCompactionThreshold()
}

// runtimeParallelismConfig implements the runtime parallelism config operation.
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

// runtimeSamplingOptions translates the parsed feature-config sampling
// parameters (temperature, top_p, frequency/presence penalty, stop sequences)
// and the loop-breaker settings into runtime Options. Returns nil when cfg is
// nil so callers can spread the result unconditionally.
func runtimeSamplingOptions(cfg *config.RuntimeFeatureConfig) []runtimepkg.Option {
	if cfg == nil {
		return nil
	}
	opts := make([]runtimepkg.Option, 0, 7)
	if cfg.Temperature != nil {
		opts = append(opts, runtimepkg.WithTemperature(cfg.Temperature))
	}
	if cfg.TopP != nil {
		opts = append(opts, runtimepkg.WithTopP(cfg.TopP))
	}
	if cfg.FrequencyPenalty != nil {
		opts = append(opts, runtimepkg.WithFrequencyPenalty(cfg.FrequencyPenalty))
	}
	if cfg.PresencePenalty != nil {
		opts = append(opts, runtimepkg.WithPresencePenalty(cfg.PresencePenalty))
	}
	if len(cfg.StopSequences) > 0 {
		opts = append(opts, runtimepkg.WithStopSequences(cfg.StopSequences))
	}
	if cfg.LoopBreaker.Present {
		// An explicit "loop_breaker" block was parsed: honour it verbatim,
		// including an explicit "enabled": false opt-out. This takes
		// precedence over the constructor's default-on breaker. When no block
		// is present, fall through and let the constructor attach the default.
		opts = append(opts, runtimepkg.WithLoopBreakerConfig(runtimepkg.LoopBreakerConfig{
			Enabled:          cfg.LoopBreaker.Enabled,
			RepeatThreshold:  cfg.LoopBreaker.RepeatThreshold,
			MaxInterventions: cfg.LoopBreaker.MaxInterventions,
			TempBump:         cfg.LoopBreaker.TempBump,
			TopPBump:         cfg.LoopBreaker.TopPBump,
		}))
	}
	return opts
}

const defaultMCPShutdownTimeout = 2 * time.Second
