// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"testing"
	"time"
)

// TestWorkerManagerStartsOneWorkerPerProjectAndStopsForMemoryPressure verifies the behavior
// covered by worker manager starts one worker per project and stops for memory pressure.
func TestWorkerManagerStartsOneWorkerPerProjectAndStopsForMemoryPressure(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	manager := NewWorkerManager(repo, func() time.Time { return now })

	first, err := manager.EnsureWorker(ctx, "proj-1")
	if err != nil {
		t.Fatalf("EnsureWorker first: %v", err)
	}
	second, err := manager.EnsureWorker(ctx, "proj-1")
	if err != nil {
		t.Fatalf("EnsureWorker second: %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("expected worker reuse, got %q and %q", first.ID, second.ID)
	}

	stopped, err := manager.StopIdleForMemoryPressure(ctx, 1)
	if err != nil {
		t.Fatalf("StopIdleForMemoryPressure: %v", err)
	}
	if stopped != 1 {
		t.Fatalf("stopped = %d", stopped)
	}
}
