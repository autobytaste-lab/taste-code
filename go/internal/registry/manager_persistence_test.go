// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package registry

import (
	"path/filepath"
	"testing"
	"time"
)

// TestTeamManagerPersistsLifecycleWithoutDeadlock verifies the behavior covered by team
// manager persists lifecycle without deadlock.
func TestTeamManagerPersistsLifecycleWithoutDeadlock(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "teams.json")
	manager := NewTeamManager(storePath)

	team, err := manager.CreateTeam("ship", []string{"research", "implement"})
	if err != nil {
		t.Fatalf("create team: %v", err)
	}
	if err := manager.AssignTaskToMember(team.ID, "member-1", "task-1"); err != nil {
		t.Fatalf("assign task: %v", err)
	}
	if err := manager.UpdateMemberStatus(team.ID, "member-1", MemberCompleted); err != nil {
		t.Fatalf("update member status: %v", err)
	}

	reloaded := NewTeamManager(storePath)
	if err := reloaded.LoadTeams(); err != nil {
		t.Fatalf("load teams: %v", err)
	}
	got, err := reloaded.GetTeam(team.ID)
	if err != nil {
		t.Fatalf("get reloaded team: %v", err)
	}
	if got.Name != "ship" || len(got.Members) != 2 {
		t.Fatalf("unexpected reloaded team: %+v", got)
	}
	if got.Members[0].TaskID != "task-1" || got.Members[0].Status != MemberCompleted {
		t.Fatalf("member state did not persist: %+v", got.Members[0])
	}

	got.Name = "mutated outside registry"
	again, err := reloaded.GetTeam(team.ID)
	if err != nil {
		t.Fatalf("get team again: %v", err)
	}
	if again.Name != "ship" {
		t.Fatalf("registry returned mutable internal team pointer")
	}
}

// TestCronManagerPersistsRunsAndStopsIdempotently verifies the behavior covered by cron
// manager persists runs and stops idempotently.
func TestCronManagerPersistsRunsAndStopsIdempotently(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "crons.json")
	var manager *CronManager
	manager = NewCronManager(storePath, func(entry *CronEntry) error {
		_, err := manager.GetCron(entry.ID)
		return err
	})

	entry, err := manager.CreateCron("@every 1m", "check status")
	if err != nil {
		t.Fatalf("create cron: %v", err)
	}
	manager.mu.Lock()
	manager.entries[entry.ID].NextRun = time.Now().Add(-time.Second)
	manager.mu.Unlock()

	manager.checkAndFire()

	reloaded := NewCronManager(storePath, nil)
	if err := reloaded.LoadCrons(); err != nil {
		t.Fatalf("load crons: %v", err)
	}
	got, err := reloaded.GetCron(entry.ID)
	if err != nil {
		t.Fatalf("get reloaded cron: %v", err)
	}
	if got.RunCount != 1 || got.LastRun == nil {
		t.Fatalf("cron run state did not persist: %+v", got)
	}

	reloaded.Start(time.Millisecond)
	reloaded.Stop()
	reloaded.Stop()
	reloaded.Start(time.Millisecond)
	reloaded.Stop()
}
