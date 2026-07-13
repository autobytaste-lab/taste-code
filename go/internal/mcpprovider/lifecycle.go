// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpprovider

import (
	"context"
	"strings"

	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
)

type LifecycleAction string

const (
	LifecycleActionSkipped        LifecycleAction = "skipped"
	LifecycleActionStarted        LifecycleAction = "started"
	LifecycleActionRemoved        LifecycleAction = "removed"
	LifecycleActionAlreadyRunning LifecycleAction = "already_running"
	LifecycleActionRestarted      LifecycleAction = "restarted"
)

const (
	LifecycleSkipNoManager      = "mcp_manager_unavailable"
	LifecycleSkipNoRuntimeName  = "missing_runtime_name"
	LifecycleSkipMissingSecrets = "missing_secrets"
	LifecycleSkipNoConfig       = "missing_runtime_config"
	LifecycleSkipDisabled       = "provider_disabled"
)

type LifecycleServerConfigResolver func(provider Provider) (mcppkg.ServerConfig, bool)

type LifecycleManager struct {
	MCPManager          *mcppkg.McpServerManager
	ResolveServerConfig LifecycleServerConfigResolver
}

type LifecycleResult struct {
	Action        LifecycleAction `json:"action"`
	RuntimeName   string          `json:"runtimeName,omitempty"`
	Changed       bool            `json:"changed"`
	SkippedReason string          `json:"skippedReason,omitempty"`
}

// LifecycleManager.ApplyState implements the apply state operation for the LifecycleManager receiver.
func (m LifecycleManager) ApplyState(ctx context.Context, provider Provider, enabled bool) (LifecycleResult, error) {
	result := LifecycleResult{
		Action:      LifecycleActionSkipped,
		RuntimeName: strings.TrimSpace(provider.RuntimeName),
	}
	if m.MCPManager == nil {
		result.SkippedReason = LifecycleSkipNoManager
		return result, nil
	}
	if result.RuntimeName == "" {
		result.SkippedReason = LifecycleSkipNoRuntimeName
		return result, nil
	}
	if !enabled {
		removed := m.MCPManager.RemoveManagedServer(ctx, result.RuntimeName)
		result.Action = LifecycleActionRemoved
		result.Changed = removed
		return result, nil
	}
	if len(provider.MissingSecrets) > 0 {
		result.SkippedReason = LifecycleSkipMissingSecrets
		return result, nil
	}
	if _, exists := m.MCPManager.ResolveServerName(result.RuntimeName); exists {
		result.Action = LifecycleActionAlreadyRunning
		return result, nil
	}
	if m.ResolveServerConfig == nil {
		result.SkippedReason = LifecycleSkipNoConfig
		return result, nil
	}
	cfg, ok := m.ResolveServerConfig(provider)
	if !ok {
		result.SkippedReason = LifecycleSkipNoConfig
		return result, nil
	}
	if strings.TrimSpace(cfg.Name) == "" {
		cfg.Name = result.RuntimeName
	}
	if err := m.MCPManager.AddManagedServerConfig(cfg); err != nil {
		return result, err
	}
	result.Action = LifecycleActionStarted
	result.Changed = true
	return result, nil
}

// LifecycleManager.Retry implements the retry operation for the LifecycleManager receiver.
func (m LifecycleManager) Retry(ctx context.Context, provider Provider) (LifecycleResult, error) {
	result := LifecycleResult{
		Action:      LifecycleActionSkipped,
		RuntimeName: strings.TrimSpace(provider.RuntimeName),
	}
	if m.MCPManager == nil {
		result.SkippedReason = LifecycleSkipNoManager
		return result, nil
	}
	if result.RuntimeName == "" {
		result.SkippedReason = LifecycleSkipNoRuntimeName
		return result, nil
	}
	if _, exists := m.MCPManager.ResolveServerName(result.RuntimeName); exists {
		if _, err := m.MCPManager.RestartServer(ctx, result.RuntimeName); err != nil {
			return result, err
		}
		result.Action = LifecycleActionRestarted
		result.Changed = true
		return result, nil
	}
	if !provider.Active {
		result.SkippedReason = LifecycleSkipDisabled
		return result, nil
	}
	return m.ApplyState(ctx, provider, true)
}
