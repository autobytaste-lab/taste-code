// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"testing"
	"time"
)

// TestMemoryRepositoryOwnerDeviceProjectAudit verifies the behavior covered by memory
// repository owner device project audit.
func TestMemoryRepositoryOwnerDeviceProjectAudit(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()

	owner := LocalUser{ID: "owner-local", CreatedAt: now}
	if err := repo.SaveOwner(ctx, owner); err != nil {
		t.Fatalf("SaveOwner: %v", err)
	}
	gotOwner, ok, err := repo.GetOwner(ctx)
	if err != nil || !ok {
		t.Fatalf("GetOwner ok=%v err=%v", ok, err)
	}
	if gotOwner.ID != owner.ID {
		t.Fatalf("owner id = %q", gotOwner.ID)
	}

	device := PairedDevice{ID: "dev-1", OwnerID: owner.ID, Label: "Phone", CredentialHash: "hash", CreatedAt: now, LastSeenAt: now}
	if err := repo.SaveDevice(ctx, device); err != nil {
		t.Fatalf("SaveDevice: %v", err)
	}
	devices, err := repo.ListDevices(ctx)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	if len(devices) != 1 || devices[0].ID != "dev-1" {
		t.Fatalf("devices = %#v", devices)
	}

	project := Project{ID: "proj-1", WorkspacePath: "/tmp/project", DisplayName: "project", Trusted: true, SandboxProfile: SandboxProfileMacOS, CreatedAt: now, LastOpenedAt: now}
	if err := repo.SaveProject(ctx, project); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	gotProject, ok, err := repo.GetProject(ctx, "proj-1")
	if err != nil || !ok {
		t.Fatalf("GetProject ok=%v err=%v", ok, err)
	}
	if gotProject.WorkspacePath != "/tmp/project" {
		t.Fatalf("workspace = %q", gotProject.WorkspacePath)
	}

	event := AuditEvent{ID: "audit-1", Type: AuditProjectOpened, ActorID: owner.ID, ProjectID: project.ID, Target: "/tmp/project", Result: "success", RequestID: "req-1", CreatedAt: now}
	if err := repo.InsertAuditEvent(ctx, event); err != nil {
		t.Fatalf("InsertAuditEvent: %v", err)
	}
	events, err := repo.ListAuditEvents(ctx, 10)
	if err != nil {
		t.Fatalf("ListAuditEvents: %v", err)
	}
	if len(events) != 1 || events[0].ID != "audit-1" {
		t.Fatalf("events = %#v", events)
	}
}

// TestMemoryRepositorySavesProjectAutoByTastetate verifies the behavior covered by memory
// repository saves project AutoByTaste state.
func TestMemoryRepositorySavesProjectAutoByTastetate(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	state := AutoByTasteProjectState{
		ProjectID:    ProjectID("proj-1"),
		Active:       true,
		Skill:        "brainstorming",
		Status:       AutoByTastetatusActive,
		Blocked:      true,
		NextRequired: "context_explored",
		Milestones: map[string]bool{
			"context_explored": false,
		},
		UpdatedAt: time.Unix(1700000000, 0).UTC(),
	}

	if err := repo.SaveAutoByTastetate(ctx, state); err != nil {
		t.Fatalf("SaveAutoByTastetate: %v", err)
	}
	got, ok, err := repo.GetAutoByTastetate(ctx, ProjectID("proj-1"))
	if err != nil {
		t.Fatalf("GetAutoByTastetate: %v", err)
	}
	if !ok {
		t.Fatalf("expected state to be found")
	}
	if got.ProjectID != state.ProjectID || got.Skill != state.Skill || got.Status != state.Status || !got.Blocked {
		t.Fatalf("state mismatch: %#v", got)
	}
	if got.Milestones["context_explored"] {
		t.Fatalf("milestone should remain false: %#v", got.Milestones)
	}

	got.Milestones["context_explored"] = true
	gotAgain, _, err := repo.GetAutoByTastetate(ctx, ProjectID("proj-1"))
	if err != nil {
		t.Fatalf("GetAutoByTastetate again: %v", err)
	}
	if gotAgain.Milestones["context_explored"] {
		t.Fatalf("repository leaked mutable milestone map")
	}
}
