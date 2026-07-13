// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// TestSQLiteRepositoryPersistsOwnerDeviceProjectWorkerAudit verifies the behavior covered by
// sq lite repository persists owner device project worker audit.
func TestSQLiteRepositoryPersistsOwnerDeviceProjectWorkerAudit(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "gateway.sqlite")
	repo, err := OpenSQLiteRepository(path)
	if err != nil {
		t.Fatalf("OpenSQLiteRepository: %v", err)
	}
	defer repo.Close()

	now := time.Unix(1700000000, 0).UTC()
	owner := LocalUser{ID: "owner", CreatedAt: now}
	if err := repo.SaveOwner(ctx, owner); err != nil {
		t.Fatalf("SaveOwner: %v", err)
	}
	device := PairedDevice{ID: "dev", OwnerID: owner.ID, Label: "Phone", CredentialHash: "hash", CreatedAt: now, LastSeenAt: now}
	if err := repo.SaveDevice(ctx, device); err != nil {
		t.Fatalf("SaveDevice: %v", err)
	}
	project := Project{ID: "proj", WorkspacePath: "/tmp/project", DisplayName: "Project", Trusted: true, SandboxProfile: SandboxProfileMacOS, CreatedAt: now, LastOpenedAt: now}
	if err := repo.SaveProject(ctx, project); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	worker := WorkerRecord{ID: "worker", ProjectID: project.ID, State: WorkerStateReady, StartedAt: now, LastUsedAt: now}
	if err := repo.SaveWorker(ctx, worker); err != nil {
		t.Fatalf("SaveWorker: %v", err)
	}
	if err := repo.InsertAuditEvent(ctx, AuditEvent{ID: "audit", Type: AuditProjectOpened, ActorID: owner.ID, ProjectID: project.ID, Target: project.WorkspacePath, Result: "success", RequestID: "req", CreatedAt: now}); err != nil {
		t.Fatalf("InsertAuditEvent: %v", err)
	}

	gotOwner, ok, err := repo.GetOwner(ctx)
	if err != nil || !ok || gotOwner.ID != owner.ID {
		t.Fatalf("GetOwner owner=%#v ok=%v err=%v", gotOwner, ok, err)
	}
	devices, err := repo.ListDevices(ctx)
	if err != nil || len(devices) != 1 || devices[0].ID != "dev" {
		t.Fatalf("devices=%#v err=%v", devices, err)
	}
	projects, err := repo.ListProjects(ctx)
	if err != nil || len(projects) != 1 || projects[0].ID != "proj" {
		t.Fatalf("projects=%#v err=%v", projects, err)
	}
	workers, err := repo.ListWorkers(ctx)
	if err != nil || len(workers) != 1 || workers[0].ID != "worker" {
		t.Fatalf("workers=%#v err=%v", workers, err)
	}
	events, err := repo.ListAuditEvents(ctx, 10)
	if err != nil || len(events) != 1 || events[0].ID != "audit" {
		t.Fatalf("events=%#v err=%v", events, err)
	}
}

// TestSQLiteRepositoryPersistsProjectAutoByTastetate verifies the behavior covered by sq lite
// repository persists project AutoByTaste state.
func TestSQLiteRepositoryPersistsProjectAutoByTastetate(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "gateway.sqlite")
	repo, err := OpenSQLiteRepository(path)
	if err != nil {
		t.Fatalf("OpenSQLiteRepository: %v", err)
	}
	defer repo.Close()

	now := time.Unix(1700000000, 0).UTC()
	state := AutoByTasteProjectState{
		ProjectID:         ProjectID("proj-1"),
		Active:            true,
		Skill:             "brainstorming",
		Mode:              "transformer",
		Requirement:       "build pairing recovery",
		AutoClearSpecGate: true,
		WorkflowStage:     "spec",
		SelectedSkills:    []string{"using-AutoByTaste", "brainstorming", "writing-plans"},
		Status:            AutoByTastetatusActive,
		Blocked:           true,
		NextRequired:      "context_explored",
		Milestones: map[string]bool{
			"context_explored": true,
			"spec_written":     false,
		},
		AvailableActions: []AutoByTasteAction{{ID: "mark_context", Label: "Mark context explored", Skill: "brainstorming"}},
		SpecPath:         "docs/AutoByTaste/specs/example.md",
		SpecCommit:       "abc123",
		UpdatedAt:        now,
	}

	if err := repo.SaveAutoByTastetate(ctx, state); err != nil {
		t.Fatalf("SaveAutoByTastetate: %v", err)
	}

	got, ok, err := repo.GetAutoByTastetate(ctx, ProjectID("proj-1"))
	if err != nil {
		t.Fatalf("GetAutoByTastetate: %v", err)
	}
	if !ok {
		t.Fatalf("expected saved state")
	}
	if got.ProjectID != state.ProjectID || got.Skill != state.Skill || got.Status != state.Status || got.SpecPath != state.SpecPath || got.SpecCommit != state.SpecCommit {
		t.Fatalf("state mismatch: %#v", got)
	}
	if got.Mode != state.Mode || got.Requirement != state.Requirement || got.AutoClearSpecGate != state.AutoClearSpecGate || got.WorkflowStage != state.WorkflowStage {
		t.Fatalf("transformer metadata mismatch: %#v", got)
	}
	if len(got.SelectedSkills) != len(state.SelectedSkills) {
		t.Fatalf("selected skills mismatch: %#v", got.SelectedSkills)
	}
	for i, skill := range state.SelectedSkills {
		if got.SelectedSkills[i] != skill {
			t.Fatalf("selected skills mismatch: %#v", got.SelectedSkills)
		}
	}
	if !got.Milestones["context_explored"] || got.Milestones["spec_written"] {
		t.Fatalf("milestones mismatch: %#v", got.Milestones)
	}
	if len(got.AvailableActions) != 1 || got.AvailableActions[0].ID != "mark_context" {
		t.Fatalf("actions mismatch: %#v", got.AvailableActions)
	}
}
