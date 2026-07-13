// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"sort"
	"time"
)

type WorkerManager struct {
	repo  Repository
	clock Clock
}

// NewWorkerManager constructs and returns worker manager.
func NewWorkerManager(repo Repository, clock Clock) *WorkerManager {
	if clock == nil {
		clock = time.Now
	}
	return &WorkerManager{repo: repo, clock: clock}
}

// WorkerManager.EnsureWorker implements the ensure worker operation for the WorkerManager receiver.
func (m *WorkerManager) EnsureWorker(ctx context.Context, projectID ProjectID) (WorkerRecord, error) {
	workers, err := m.repo.ListWorkers(ctx)
	if err != nil {
		return WorkerRecord{}, err
	}
	now := m.clock().UTC()
	for _, worker := range workers {
		if worker.ProjectID == projectID && worker.State == WorkerStateReady {
			worker.LastUsedAt = now
			return worker, m.repo.SaveWorker(ctx, worker)
		}
	}
	worker := WorkerRecord{ID: WorkerID("worker-" + randomToken(9)), ProjectID: projectID, State: WorkerStateReady, StartedAt: now, LastUsedAt: now}
	return worker, m.repo.SaveWorker(ctx, worker)
}

// WorkerManager.StopIdleForMemoryPressure stops idle for memory pressure for the WorkerManager
// receiver.
func (m *WorkerManager) StopIdleForMemoryPressure(ctx context.Context, maxStops int) (int, error) {
	if maxStops <= 0 {
		return 0, nil
	}
	workers, err := m.repo.ListWorkers(ctx)
	if err != nil {
		return 0, err
	}
	ready := []WorkerRecord{}
	for _, worker := range workers {
		if worker.State == WorkerStateReady {
			ready = append(ready, worker)
		}
	}
	sort.Slice(ready, func(i, j int) bool { return ready[i].LastUsedAt.Before(ready[j].LastUsedAt) })
	stopped := 0
	for _, worker := range ready {
		if stopped >= maxStops {
			break
		}
		worker.State = WorkerStateStopped
		worker.ResourceNote = "stopped due to memory pressure"
		if err := m.repo.SaveWorker(ctx, worker); err != nil {
			return stopped, err
		}
		stopped++
	}
	return stopped, nil
}
