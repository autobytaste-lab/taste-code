// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
)

func TestStorageMigrateAcceptanceOldWorkspaceFixture(t *testing.T) {
	t.Setenv("TASTECODE_TODO_STORE", "")
	workspace := t.TempDir()
	badgerPath := filepath.Join(t.TempDir(), "badger")
	sqlitePath := filepath.Join(workspace, ".tastecode", "runtime.sqlite")

	seedLegacyRuntimeValue(t, sqlitePath, "scope", "key", "legacy-value")
	legacyTodoPath, err := sessionpkg.TodoStorePath(workspace, "session-old", "")
	if err != nil {
		t.Fatalf("todo store path: %v", err)
	}
	if err := writePersistedTodos(legacyTodoPath, []todoItem{{Content: "Legacy todo", ActiveForm: "Migrating legacy todo", Status: "pending"}}); err != nil {
		t.Fatalf("write legacy todos: %v", err)
	}
	seedLegacyMCPStatusFile(t, filepath.Join(workspace, ".tastecode", "mcp-status.json"))

	t.Setenv(runtimeBadgerDisableEnv, "")
	t.Setenv(runtimeBadgerPathEnv, badgerPath)
	exec := NewToolExecutor(workspace)

	beforeRaw, err := exec.Execute(nil, "storage_status", `{"migrate":false}`)
	if err != nil {
		t.Fatalf("storage_status before migrate: %v", err)
	}
	var before RuntimeStorageStatus
	if err := json.Unmarshal([]byte(beforeRaw), &before); err != nil {
		t.Fatalf("decode pre-migration status: %v\n%s", err, beforeRaw)
	}
	if !before.BadgerAvailable || before.FallbackMode != "badger" {
		t.Fatalf("expected badger available before migration: %+v", before)
	}
	if before.RuntimeValuesLegacyCount != 1 || before.RuntimeValuesBadgerCount != 0 || before.RuntimeValuesMigrationMarked {
		t.Fatalf("runtime values should remain pending before explicit migration: %+v", before)
	}
	if !containsString(before.PendingLegacySources, "runtime_values") {
		t.Fatalf("expected pending runtime_values before explicit migration: %+v", before)
	}
	if before.TodosLegacyFileCount != 1 || before.TodosBadgerSessionCount != 0 {
		t.Fatalf("unexpected todo pre-migration status: %+v", before)
	}
	if !containsString(before.PendingLegacySources, "session_todos") {
		t.Fatalf("expected pending session_todos before todo write: %+v", before)
	}
	if before.MCPStatus.LegacyCount != 1 || before.MCPStatus.BadgerCount != 0 {
		t.Fatalf("unexpected MCP pre-migration status: %+v", before.MCPStatus)
	}

	migratedRaw, err := exec.Execute(nil, "storage_migrate", `{"migrate":true}`)
	if err != nil {
		t.Fatalf("storage_migrate: %v", err)
	}
	var migrated RuntimeStorageStatus
	if err := json.Unmarshal([]byte(migratedRaw), &migrated); err != nil {
		t.Fatalf("decode migration status: %v\n%s", err, migratedRaw)
	}
	if migrated.MCPStatus.BadgerCount != 1 || !migrated.MCPStatus.MigrationMarked {
		t.Fatalf("MCP status was not migrated: %+v", migrated.MCPStatus)
	}
	if containsString(migrated.PendingLegacySources, "mcp_status") {
		t.Fatalf("MCP should no longer be pending after storage_migrate: %+v", migrated)
	}

	todoExec := NewToolExecutor(workspace).(*toolExecutor)
	todoExec.BindTodoSession(workspace, "session-old", "")
	if _, err := todoExec.Execute(nil, "todo_write", `{"todos":[{"content":"Fresh todo","activeForm":"Writing fresh todo","status":"in_progress"}]}`); err != nil {
		t.Fatalf("todo_write migration: %v", err)
	}

	afterRaw, err := exec.Execute(nil, "storage_status", `{"migrate":true}`)
	if err != nil {
		t.Fatalf("storage_status after migrate: %v", err)
	}
	var after RuntimeStorageStatus
	if err := json.Unmarshal([]byte(afterRaw), &after); err != nil {
		t.Fatalf("decode post-migration status: %v\n%s", err, afterRaw)
	}
	if after.RuntimeValuesBadgerCount != 1 || !after.RuntimeValuesMigrationMarked {
		t.Fatalf("runtime values not present after migration: %+v", after)
	}
	if after.TodosBadgerSessionCount != 1 || after.TodosMigrationMarkerCount != 1 {
		t.Fatalf("todos not migrated after todo_write: %+v", after)
	}
	if len(after.PendingLegacySources) != 0 {
		t.Fatalf("unexpected pending legacy sources after full migration: %+v", after.PendingLegacySources)
	}
	if _, err := os.Stat(legacyTodoPath); err != nil {
		t.Fatalf("legacy todo file should remain for rollback: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workspace, ".tastecode", "mcp-status.json")); err != nil {
		t.Fatalf("legacy MCP status file should remain for rollback: %v", err)
	}

	runAgainRaw, err := exec.Execute(nil, "storage_migrate", `{"migrate":true}`)
	if err != nil {
		t.Fatalf("storage_migrate second run: %v", err)
	}
	var runAgain RuntimeStorageStatus
	if err := json.Unmarshal([]byte(runAgainRaw), &runAgain); err != nil {
		t.Fatalf("decode second migration status: %v\n%s", err, runAgainRaw)
	}
	if runAgain.RuntimeValuesBadgerCount != 1 || runAgain.MCPStatus.BadgerCount != 1 || runAgain.TodosBadgerSessionCount != 1 {
		t.Fatalf("second migration changed counts unexpectedly: %+v", runAgain)
	}

	kv, err := kvstore.Open(badgerPath)
	if err != nil {
		t.Fatalf("open badger for verification: %v", err)
	}
	defer kv.Close()
	if got, found, err := kv.GetString(runtimeValuesNamespace(sqlitePath), runtimeValueKey("scope", "key")); err != nil || !found || got != "legacy-value" {
		t.Fatalf("badger runtime value = %q found=%v err=%v", got, found, err)
	}
	if data, found, err := kv.Get(kvstore.SessionTodosNamespace(workspace), kvstore.SessionTodoKey("session-old")); err != nil || !found {
		t.Fatalf("badger session todos missing found=%v err=%v", found, err)
	} else {
		var todos []todoItem
		if err := json.Unmarshal(data, &todos); err != nil {
			t.Fatalf("decode badger todos: %v", err)
		}
		if len(todos) != 2 {
			t.Fatalf("badger todos count = %d, want 2: %+v", len(todos), todos)
		}
	}
}

func seedLegacyRuntimeValue(t *testing.T, sqlitePath, scope, key, value string) {
	t.Helper()
	t.Setenv(runtimeBadgerDisableEnv, "1")
	legacy, err := OpenRuntimeSQLiteStore(sqlitePath)
	if err != nil {
		t.Fatalf("open legacy runtime store: %v", err)
	}
	if err := legacy.PutValue(scope, key, value); err != nil {
		legacy.Close()
		t.Fatalf("put legacy runtime value: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy runtime store: %v", err)
	}
}

func seedLegacyMCPStatusFile(t *testing.T, path string) {
	t.Helper()
	store := struct {
		Version   int    `json:"version"`
		UpdatedAt string `json:"updated_at"`
		Servers   []struct {
			ServerName string `json:"server"`
			Transport  string `json:"transport"`
			State      string `json:"state"`
			Phase      string `json:"phase"`
			LastError  string `json:"last_error"`
			ToolCount  int    `json:"tool_count"`
		} `json:"servers"`
	}{
		Version:   1,
		UpdatedAt: "2026-05-30T00:00:00Z",
		Servers: []struct {
			ServerName string `json:"server"`
			Transport  string `json:"transport"`
			State      string `json:"state"`
			Phase      string `json:"phase"`
			LastError  string `json:"last_error"`
			ToolCount  int    `json:"tool_count"`
		}{{ServerName: "github", Transport: "stdio", State: "degraded", Phase: "initialize_handshake", LastError: "legacy", ToolCount: 3}},
	}
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		t.Fatalf("marshal legacy MCP status: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create MCP status dir: %v", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		t.Fatalf("write legacy MCP status: %v", err)
	}
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func TestStorageDoctorRepairOldWorkspaceFixture(t *testing.T) {
	workspace := t.TempDir()
	sqlitePath := filepath.Join(workspace, ".tastecode", "runtime.sqlite")
	kvPath := filepath.Join(t.TempDir(), "badger")

	t.Setenv(runtimeBadgerDisableEnv, "1")
	legacy, err := OpenRuntimeSQLiteStore(sqlitePath)
	if err != nil {
		t.Fatalf("open old sqlite store: %v", err)
	}
	if err := legacy.PutValue("agent", "last_model", "codex"); err != nil {
		t.Fatalf("put old runtime value: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close old sqlite store: %v", err)
	}

	t.Setenv(runtimeBadgerDisableEnv, "")
	t.Setenv(runtimeBadgerPathEnv, kvPath)
	exec := NewToolExecutor(workspace)

	beforeRaw, err := exec.Execute(context.Background(), "storage_doctor", `{"sqlite_path":"`+sqlitePath+`","badger_required":true}`)
	if err != nil {
		t.Fatalf("storage_doctor before: %v", err)
	}
	var before RuntimeStorageDoctorReport
	if err := json.Unmarshal([]byte(beforeRaw), &before); err != nil {
		t.Fatalf("decode before doctor: %v\n%s", err, beforeRaw)
	}
	if before.BadgerCanonicalReady {
		t.Fatalf("old workspace should not be canonical ready before repair: %+v", before)
	}

	repairRaw, err := exec.Execute(context.Background(), "storage_doctor", `{"action":"repair","sqlite_path":"`+sqlitePath+`","badger_required":true}`)
	if err != nil {
		t.Fatalf("storage_doctor repair: %v", err)
	}
	var repair RuntimeStorageRepairReport
	if err := json.Unmarshal([]byte(repairRaw), &repair); err != nil {
		t.Fatalf("decode repair: %v\n%s", err, repairRaw)
	}
	if !repair.After.BadgerCanonicalReady {
		t.Fatalf("workspace should be canonical ready after repair: %+v", repair)
	}

	store, err := OpenRuntimeSQLiteStore(sqlitePath)
	if err != nil {
		t.Fatalf("open repaired store: %v", err)
	}
	defer store.Close()
	value, found, err := store.GetValue("agent", "last_model")
	if err != nil {
		t.Fatalf("get migrated value: %v", err)
	}
	if !found || value != "codex" {
		t.Fatalf("migrated value = %q found=%v, want codex true", value, found)
	}

	t.Setenv(runtimeBadgerDisableEnv, "1")
	fallback, err := OpenRuntimeSQLiteStore(sqlitePath)
	if err != nil {
		t.Fatalf("open fallback sqlite store: %v", err)
	}
	defer fallback.Close()
	fallbackValue, fallbackFound, err := fallback.GetValue("agent", "last_model")
	if err != nil {
		t.Fatalf("get fallback value: %v", err)
	}
	if !fallbackFound || fallbackValue != "codex" {
		t.Fatalf("fallback value = %q found=%v, want codex true", fallbackValue, fallbackFound)
	}
}
