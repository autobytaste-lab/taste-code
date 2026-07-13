// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import "context"

// Supervisor manages the lifecycle of the Python API process.
// Phase 1: stub interface. Phase 2+ will add full lifecycle management.
type Supervisor interface {
	// Start launches the Python API process and waits for readiness.
	Start(ctx context.Context) error
	// Stop gracefully terminates the Python API process.
	Stop(ctx context.Context) error
	// Ready returns true if the Python API is ready to accept requests.
	Ready(ctx context.Context) bool
}

// supervisorStub is a no-op implementation used in Phase 1.
// In Phase 2+ this will be replaced with a real process supervisor.
type supervisorStub struct{}

func NewSupervisor(cfg SupervisorConfig) Supervisor {
	return &supervisorStub{}
}

func (s *supervisorStub) Start(ctx context.Context) error {
	return nil
}

func (s *supervisorStub) Stop(ctx context.Context) error {
	return nil
}

func (s *supervisorStub) Ready(ctx context.Context) bool {
	return true
}
