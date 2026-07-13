// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcpprovider

import (
	"context"
	"testing"

	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
)

// TestLifecycleManagerApplyStateStartsAndRemovesProvider verifies the behavior covered by
// lifecycle manager apply state starts and removes provider.
func TestLifecycleManagerApplyStateStartsAndRemovesProvider(t *testing.T) {
	manager := mcppkg.NewMcpServerManager(nil, 0, 0)
	lifecycle := LifecycleManager{
		MCPManager: manager,
		ResolveServerConfig: func(provider Provider) (mcppkg.ServerConfig, bool) {
			return mcppkg.ServerConfig{
				Name:      provider.RuntimeName,
				Transport: "stdio",
				Command:   "tastecode-test-mcp",
			}, true
		},
	}
	provider := Provider{ID: "manual:docs", RuntimeName: "docs"}

	result, err := lifecycle.ApplyState(context.Background(), provider, true)
	if err != nil {
		t.Fatalf("ApplyState enable failed: %v", err)
	}
	if result.Action != LifecycleActionStarted || !result.Changed {
		t.Fatalf("expected started result, got %+v", result)
	}
	if _, exists := manager.ResolveServerName("docs"); !exists {
		t.Fatalf("expected docs server to be registered")
	}

	result, err = lifecycle.ApplyState(context.Background(), provider, true)
	if err != nil {
		t.Fatalf("ApplyState repeated enable failed: %v", err)
	}
	if result.Action != LifecycleActionAlreadyRunning || result.Changed {
		t.Fatalf("expected already-running result, got %+v", result)
	}

	result, err = lifecycle.ApplyState(context.Background(), provider, false)
	if err != nil {
		t.Fatalf("ApplyState disable failed: %v", err)
	}
	if result.Action != LifecycleActionRemoved || !result.Changed {
		t.Fatalf("expected removed result, got %+v", result)
	}
	if _, exists := manager.ResolveServerName("docs"); exists {
		t.Fatalf("expected docs server to be removed")
	}
}

// TestLifecycleManagerApplyStateSkipsMissingSecrets verifies the behavior covered by lifecycle
// manager apply state skips missing secrets.
func TestLifecycleManagerApplyStateSkipsMissingSecrets(t *testing.T) {
	manager := mcppkg.NewMcpServerManager(nil, 0, 0)
	calledResolver := false
	lifecycle := LifecycleManager{
		MCPManager: manager,
		ResolveServerConfig: func(provider Provider) (mcppkg.ServerConfig, bool) {
			calledResolver = true
			return mcppkg.ServerConfig{Name: provider.RuntimeName, Transport: "stdio", Command: "tastecode-test-mcp"}, true
		},
	}
	provider := Provider{
		ID:          "plugin:docs",
		RuntimeName: "plugin.docs",
		MissingSecrets: []MissingSecret{
			{Key: "TOKEN", Scope: "env"},
		},
	}

	result, err := lifecycle.ApplyState(context.Background(), provider, true)
	if err != nil {
		t.Fatalf("ApplyState failed: %v", err)
	}
	if result.SkippedReason != LifecycleSkipMissingSecrets || result.Changed {
		t.Fatalf("expected missing-secret skip, got %+v", result)
	}
	if calledResolver {
		t.Fatalf("resolver should not be called for providers with missing secrets")
	}
	if _, exists := manager.ResolveServerName("plugin.docs"); exists {
		t.Fatalf("provider with missing secrets should not be registered")
	}
}

// TestLifecycleManagerRetryStartsActiveUnregisteredProvider verifies the behavior covered by
// lifecycle manager retry starts active unregistered provider.
func TestLifecycleManagerRetryStartsActiveUnregisteredProvider(t *testing.T) {
	manager := mcppkg.NewMcpServerManager(nil, 0, 0)
	lifecycle := LifecycleManager{
		MCPManager: manager,
		ResolveServerConfig: func(provider Provider) (mcppkg.ServerConfig, bool) {
			return mcppkg.ServerConfig{Name: provider.RuntimeName, Transport: "stdio", Command: "tastecode-test-mcp"}, true
		},
	}
	provider := Provider{ID: "manual:search", RuntimeName: "search", Active: true}

	result, err := lifecycle.Retry(context.Background(), provider)
	if err != nil {
		t.Fatalf("Retry failed: %v", err)
	}
	if result.Action != LifecycleActionStarted || !result.Changed {
		t.Fatalf("expected retry to start missing active provider, got %+v", result)
	}
	if _, exists := manager.ResolveServerName("search"); !exists {
		t.Fatalf("expected search server to be registered")
	}
}

// TestLifecycleManagerRetrySkipsDisabledUnregisteredProvider verifies the behavior covered by
// lifecycle manager retry skips disabled unregistered provider.
func TestLifecycleManagerRetrySkipsDisabledUnregisteredProvider(t *testing.T) {
	manager := mcppkg.NewMcpServerManager(nil, 0, 0)
	lifecycle := LifecycleManager{
		MCPManager: manager,
		ResolveServerConfig: func(provider Provider) (mcppkg.ServerConfig, bool) {
			return mcppkg.ServerConfig{Name: provider.RuntimeName, Transport: "stdio", Command: "tastecode-test-mcp"}, true
		},
	}
	provider := Provider{ID: "manual:search", RuntimeName: "search", Active: false}

	result, err := lifecycle.Retry(context.Background(), provider)
	if err != nil {
		t.Fatalf("Retry failed: %v", err)
	}
	if result.SkippedReason != LifecycleSkipDisabled || result.Changed {
		t.Fatalf("expected disabled skip, got %+v", result)
	}
	if _, exists := manager.ResolveServerName("search"); exists {
		t.Fatalf("disabled provider should not be registered")
	}
}
