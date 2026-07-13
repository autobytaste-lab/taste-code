// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

func TestRuntimeStorageDoctorReadyAfterMigrate(t *testing.T) {
	workspace := t.TempDir()
	sqlitePath := filepath.Join(workspace, ".tastecode", "runtime.sqlite")
	kvPath := filepath.Join(t.TempDir(), "badger")

	t.Setenv(runtimeBadgerDisableEnv, "1")
	legacy, err := OpenRuntimeSQLiteStore(sqlitePath)
	if err != nil {
		t.Fatalf("open legacy store: %v", err)
	}
	if err := legacy.PutValue("scope", "key", "value"); err != nil {
		t.Fatalf("put legacy value: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy store: %v", err)
	}

	t.Setenv(runtimeBadgerDisableEnv, "")
	t.Setenv(runtimeBadgerPathEnv, kvPath)
	report, err := RuntimeStorageDoctorForWorkspace(RuntimeStorageDoctorOptions{WorkspaceRoot: workspace, SQLitePath: sqlitePath, Migrate: true})
	if err != nil {
		t.Fatalf("doctor: %v", err)
	}
	if !report.Ready || !report.BadgerCanonicalReady || report.Mode != "badger" || !report.CanRead || !report.CanWrite {
		t.Fatalf("unexpected ready report: %+v", report)
	}
	if len(report.Errors) != 0 {
		t.Fatalf("ready report errors = %v", report.Errors)
	}
	if report.Status.RuntimeValuesBadgerCount != 1 || !report.Status.RuntimeValuesMigrationMarked {
		t.Fatalf("unexpected migration status: %+v", report.Status)
	}
}

func TestRuntimeStorageDoctorReportsPendingMigrationWithoutMigrate(t *testing.T) {
	workspace := t.TempDir()
	sqlitePath := filepath.Join(workspace, ".tastecode", "runtime.sqlite")
	kvPath := filepath.Join(t.TempDir(), "badger")

	t.Setenv(runtimeBadgerDisableEnv, "1")
	legacy, err := OpenRuntimeSQLiteStore(sqlitePath)
	if err != nil {
		t.Fatalf("open legacy store: %v", err)
	}
	if err := legacy.PutValue("scope", "key", "value"); err != nil {
		t.Fatalf("put legacy value: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy store: %v", err)
	}

	// Hold the Badger DB open directly so OpenRuntimeSQLiteStore cannot auto-migrate
	// while the doctor is checking the workspace. This exercises the production
	// readiness error path instead of the happy auto-migration path.
	t.Setenv(runtimeBadgerDisableEnv, "")
	t.Setenv(runtimeBadgerPathEnv, kvPath)
	kv, err := kvstore.Open(kvPath)
	if err != nil {
		t.Fatalf("open lock holder kvstore: %v", err)
	}
	defer kv.Close()

	report, err := RuntimeStorageDoctorForWorkspace(RuntimeStorageDoctorOptions{WorkspaceRoot: workspace, SQLitePath: sqlitePath, BadgerRequired: true})
	if err != nil {
		t.Fatalf("doctor: %v", err)
	}
	if report.Ready || report.BadgerCanonicalReady {
		t.Fatalf("doctor should not be production ready while badger is locked: %+v", report)
	}
	joined := strings.Join(append(report.Errors, report.Warnings...), "\n")
	if !strings.Contains(joined, "Badger") && !strings.Contains(joined, "badger") {
		t.Fatalf("expected Badger diagnostic, got report: %+v", report)
	}
	if !report.CanRead || !report.CanWrite {
		t.Fatalf("fallback should remain readable/writable: %+v", report)
	}
}

func TestRuntimeStorageDoctorReportsDisabledFallback(t *testing.T) {
	t.Setenv(runtimeBadgerDisableEnv, "1")
	workspace := t.TempDir()
	report, err := RuntimeStorageDoctorForWorkspace(RuntimeStorageDoctorOptions{WorkspaceRoot: workspace})
	if err != nil {
		t.Fatalf("doctor: %v", err)
	}
	if !report.Ready || report.BadgerCanonicalReady || report.Mode != "sqlite_file" {
		t.Fatalf("unexpected disabled fallback report: %+v", report)
	}
	joined := strings.Join(report.Warnings, "\n")
	if !strings.Contains(joined, "Badger is disabled") {
		t.Fatalf("expected disabled warning, got %v", report.Warnings)
	}
}

func TestRuntimeStorageDoctorToolJSON(t *testing.T) {
	workspace := t.TempDir()
	kvPath := filepath.Join(t.TempDir(), "badger")
	t.Setenv(runtimeBadgerDisableEnv, "")
	t.Setenv(runtimeBadgerPathEnv, kvPath)

	exec := NewToolExecutor(workspace)
	raw, err := exec.Execute(context.Background(), "storage_doctor", `{"migrate":true}`)
	if err != nil {
		t.Fatalf("storage_doctor: %v", err)
	}
	var report RuntimeStorageDoctorReport
	if err := json.Unmarshal([]byte(raw), &report); err != nil {
		t.Fatalf("decode doctor report: %v\n%s", err, raw)
	}
	if !report.Ready || report.Mode != "badger" {
		t.Fatalf("unexpected tool report: %+v", report)
	}
}

func TestRuntimeStorageDoctorRepairMigratesAndReturnsBeforeAfter(t *testing.T) {
	workspace := t.TempDir()
	sqlitePath := filepath.Join(workspace, ".tastecode", "runtime.sqlite")
	kvPath := filepath.Join(t.TempDir(), "badger")

	t.Setenv(runtimeBadgerDisableEnv, "1")
	legacy, err := OpenRuntimeSQLiteStore(sqlitePath)
	if err != nil {
		t.Fatalf("open legacy store: %v", err)
	}
	if err := legacy.PutValue("scope", "key", "value"); err != nil {
		t.Fatalf("put legacy value: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy store: %v", err)
	}

	t.Setenv(runtimeBadgerDisableEnv, "")
	t.Setenv(runtimeBadgerPathEnv, kvPath)
	repair, err := RuntimeStorageRepairForWorkspace(RuntimeStorageRepairOptions{
		WorkspaceRoot:  workspace,
		SQLitePath:     sqlitePath,
		BadgerRequired: true,
	})
	if err != nil {
		t.Fatalf("repair: %v", err)
	}
	if !repair.Attempted || !repair.Changed {
		t.Fatalf("expected attempted changed repair: %+v", repair)
	}
	if repair.Before.BadgerCanonicalReady {
		t.Fatalf("before should not be canonical ready: %+v", repair.Before)
	}
	if !repair.After.Ready || !repair.After.BadgerCanonicalReady {
		t.Fatalf("after should be canonical ready: %+v", repair.After)
	}
	if repair.RuntimeValuesMigrated != 1 {
		t.Fatalf("runtime migrated count = %d, want 1", repair.RuntimeValuesMigrated)
	}
	if len(repair.RemainingErrors) != 0 {
		t.Fatalf("remaining errors = %v", repair.RemainingErrors)
	}
}

func TestRuntimeStorageDoctorRepairIsIdempotent(t *testing.T) {
	workspace := t.TempDir()
	sqlitePath := filepath.Join(workspace, ".tastecode", "runtime.sqlite")
	kvPath := filepath.Join(t.TempDir(), "badger")

	t.Setenv(runtimeBadgerDisableEnv, "1")
	legacy, err := OpenRuntimeSQLiteStore(sqlitePath)
	if err != nil {
		t.Fatalf("open legacy store: %v", err)
	}
	if err := legacy.PutValue("scope", "key", "value"); err != nil {
		t.Fatalf("put legacy value: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy store: %v", err)
	}

	t.Setenv(runtimeBadgerDisableEnv, "")
	t.Setenv(runtimeBadgerPathEnv, kvPath)
	first, err := RuntimeStorageRepairForWorkspace(RuntimeStorageRepairOptions{WorkspaceRoot: workspace, SQLitePath: sqlitePath})
	if err != nil {
		t.Fatalf("first repair: %v", err)
	}
	second, err := RuntimeStorageRepairForWorkspace(RuntimeStorageRepairOptions{WorkspaceRoot: workspace, SQLitePath: sqlitePath})
	if err != nil {
		t.Fatalf("second repair: %v", err)
	}
	if !first.Changed {
		t.Fatalf("first repair should change storage: %+v", first)
	}
	if second.Changed {
		t.Fatalf("second repair should be idempotent: %+v", second)
	}
	if second.RuntimeValuesMigrated != 1 {
		t.Fatalf("second repair should report stable migrated count 1, got %d", second.RuntimeValuesMigrated)
	}
	if !second.After.BadgerCanonicalReady {
		t.Fatalf("second after should remain ready: %+v", second.After)
	}
}

func TestRuntimeStorageDoctorRepairReportsUnavailableBadger(t *testing.T) {
	workspace := t.TempDir()
	sqlitePath := filepath.Join(workspace, ".tastecode", "runtime.sqlite")
	kvPath := filepath.Join(t.TempDir(), "badger")

	t.Setenv(runtimeBadgerDisableEnv, "1")
	legacy, err := OpenRuntimeSQLiteStore(sqlitePath)
	if err != nil {
		t.Fatalf("open legacy store: %v", err)
	}
	if err := legacy.PutValue("scope", "key", "value"); err != nil {
		t.Fatalf("put legacy value: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy store: %v", err)
	}

	t.Setenv(runtimeBadgerDisableEnv, "")
	t.Setenv(runtimeBadgerPathEnv, kvPath)
	lockHolder, err := kvstore.Open(kvPath)
	if err != nil {
		t.Fatalf("open lock holder: %v", err)
	}
	defer lockHolder.Close()

	repair, err := RuntimeStorageRepairForWorkspace(RuntimeStorageRepairOptions{
		WorkspaceRoot:  workspace,
		SQLitePath:     sqlitePath,
		BadgerRequired: true,
	})
	if err != nil {
		t.Fatalf("repair should return diagnostic report, not error: %v", err)
	}
	if !repair.Attempted {
		t.Fatalf("repair should be attempted: %+v", repair)
	}
	if repair.Changed || repair.After.BadgerCanonicalReady {
		t.Fatalf("repair should not change locked badger state: %+v", repair)
	}
	joined := strings.Join(repair.RemainingErrors, "\n")
	if !strings.Contains(strings.ToLower(joined), "badger") {
		t.Fatalf("expected badger remaining error, got %+v", repair)
	}
	if !repair.After.CanRead || !repair.After.CanWrite {
		t.Fatalf("legacy fallback should remain usable: %+v", repair.After)
	}
}

func TestRuntimeStorageDoctorRepairToolJSON(t *testing.T) {
	workspace := t.TempDir()
	sqlitePath := filepath.Join(workspace, ".tastecode", "runtime.sqlite")
	kvPath := filepath.Join(t.TempDir(), "badger")

	t.Setenv(runtimeBadgerDisableEnv, "1")
	legacy, err := OpenRuntimeSQLiteStore(sqlitePath)
	if err != nil {
		t.Fatalf("open legacy store: %v", err)
	}
	if err := legacy.PutValue("scope", "key", "value"); err != nil {
		t.Fatalf("put legacy value: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy store: %v", err)
	}

	t.Setenv(runtimeBadgerDisableEnv, "")
	t.Setenv(runtimeBadgerPathEnv, kvPath)
	exec := NewToolExecutor(workspace)
	raw, err := exec.Execute(context.Background(), "storage_doctor", `{"action":"repair","sqlite_path":"`+sqlitePath+`","badger_required":true}`)
	if err != nil {
		t.Fatalf("storage_doctor repair: %v", err)
	}
	var repair RuntimeStorageRepairReport
	if err := json.Unmarshal([]byte(raw), &repair); err != nil {
		t.Fatalf("decode repair report: %v\n%s", err, raw)
	}
	if !repair.Attempted || !repair.Changed || !repair.After.BadgerCanonicalReady {
		t.Fatalf("unexpected repair report: %+v", repair)
	}
}

func TestRuntimeStorageDoctorRepairWithBadgerDisabledIsNotCanonicalReady(t *testing.T) {
	t.Setenv(runtimeBadgerDisableEnv, "1")
	workspace := t.TempDir()
	repair, err := RuntimeStorageRepairForWorkspace(RuntimeStorageRepairOptions{
		WorkspaceRoot:  workspace,
		BadgerRequired: true,
	})
	if err != nil {
		t.Fatalf("repair: %v", err)
	}
	if !repair.Attempted {
		t.Fatalf("repair should be attempted: %+v", repair)
	}
	if repair.After.BadgerCanonicalReady || repair.After.Ready {
		t.Fatalf("badger-required disabled repair should not be ready: %+v", repair)
	}
	joined := strings.Join(repair.RemainingErrors, "\n")
	if !strings.Contains(strings.ToLower(joined), "badger") {
		t.Fatalf("expected badger error, got %+v", repair)
	}
}
