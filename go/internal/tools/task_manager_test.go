// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tools

import (
	"path/filepath"
	"testing"
)

// TestTaskManagerPersistsLifecycleWithoutDeadlock verifies the behavior covered by task
// manager persists lifecycle without deadlock.
func TestTaskManagerPersistsLifecycleWithoutDeadlock(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "tasks.json")
	manager := NewManager(storePath)

	taskID, err := manager.CreateTask(TaskPacket{
		Objective:        "ship feature",
		Repo:             ".",
		Scope:            "runtime",
		BranchPolicy:     "none",
		CommitPolicy:     "none",
		EscalationPolicy: "ask",
		AcceptanceTests:  []string{"go test ./..."},
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := manager.UpdateStatus(taskID, TaskRunning); err != nil {
		t.Fatalf("update status: %v", err)
	}

	reloaded := NewManager(storePath)
	if err := reloaded.LoadTasks(); err != nil {
		t.Fatalf("load tasks: %v", err)
	}
	got, err := reloaded.GetTask(taskID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if got.Objective != "ship feature" || got.Status != TaskRunning {
		t.Fatalf("task state did not persist: %+v", got)
	}

	got.Objective = "mutated outside registry"
	again, err := reloaded.GetTask(taskID)
	if err != nil {
		t.Fatalf("get task again: %v", err)
	}
	if again.Objective != "ship feature" {
		t.Fatalf("manager returned mutable internal task pointer")
	}
}
