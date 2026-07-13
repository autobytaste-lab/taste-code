// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
)

func TestTodoWriteMigratesLegacySessionFileToBadger(t *testing.T) {
	baseDir := t.TempDir()
	badgerPath := filepath.Join(t.TempDir(), "badger")
	t.Setenv(runtimeBadgerPathEnv, badgerPath)

	legacyPath, err := sessionpkg.TodoStorePath(baseDir, "session-legacy", "")
	if err != nil {
		t.Fatalf("todo store path: %v", err)
	}
	legacyTodos := []todoItem{{Content: "Legacy todo", ActiveForm: "Migrating legacy todo", Status: "in_progress"}}
	if err := writePersistedTodos(legacyPath, legacyTodos); err != nil {
		t.Fatalf("write legacy todos: %v", err)
	}

	exec := NewToolExecutor(baseDir).(*toolExecutor)
	exec.BindTodoSession(baseDir, "session-legacy", "")
	output, err := exec.Execute(nil, "todo_write", `{"todos":[{"content":"New todo","activeForm":"Writing new todo","status":"pending"}]}`)
	if err != nil {
		t.Fatalf("todo_write: %v", err)
	}
	if !jsonContainsTodoCount(t, output, "oldTodos", 1) {
		t.Fatalf("expected oldTodos to include migrated legacy todo: %s", output)
	}

	store, err := kvstore.Open(badgerPath)
	if err != nil {
		t.Fatalf("open badger: %v", err)
	}
	defer store.Close()
	data, found, err := store.Get(kvstore.SessionTodosNamespace(baseDir), kvstore.SessionTodoKey("session-legacy"))
	if err != nil || !found {
		t.Fatalf("migrated todos missing found=%v err=%v", found, err)
	}
	var persisted []todoItem
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatalf("decode migrated todos: %v data=%s", err, data)
	}
	if len(persisted) != 2 || persisted[0].Content != "New todo" || persisted[1].Content != "Legacy todo" {
		t.Fatalf("persisted todos = %+v, want new todo plus legacy todo", persisted)
	}
	markerData, found, err := store.Get(runtimeMigrationNamespace, kvstore.SessionTodosMigrationMarkerKey(baseDir, "session-legacy"))
	if err != nil || !found {
		t.Fatalf("migration marker missing found=%v err=%v", found, err)
	}
	var marker runtimeMigrationMarker
	if err := json.Unmarshal(markerData, &marker); err != nil {
		t.Fatalf("decode migration marker: %v data=%s", err, markerData)
	}
	if marker.SourcePath != legacyPath || marker.Records != 1 || marker.Version != runtimeMigrationVersion {
		t.Fatalf("marker = %+v, want source path %q records=1 version=%d", marker, legacyPath, runtimeMigrationVersion)
	}
}

func jsonContainsTodoCount(t *testing.T, output, key string, want int) bool {
	t.Helper()
	var parsed map[string][]todoItem
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("decode output: %v output=%s", err, output)
	}
	return len(parsed[key]) == want
}

func TestTodoWriteWithMigrationMarkerDoesNotReadLegacyFile(t *testing.T) {
	baseDir := t.TempDir()
	badgerPath := filepath.Join(t.TempDir(), "badger")
	t.Setenv(runtimeBadgerPathEnv, badgerPath)

	legacyPath, err := sessionpkg.TodoStorePath(baseDir, "session-marked", "")
	if err != nil {
		t.Fatalf("todo store path: %v", err)
	}
	if err := writePersistedTodos(legacyPath, []todoItem{{Content: "Ignored legacy", ActiveForm: "Ignoring legacy", Status: "pending"}}); err != nil {
		t.Fatalf("write legacy todos: %v", err)
	}
	store, err := kvstore.Open(badgerPath)
	if err != nil {
		t.Fatalf("open badger: %v", err)
	}
	if err := writeSessionTodosMigrationMarker(legacyPath, baseDir, "session-marked", store, 1); err != nil {
		t.Fatalf("write migration marker: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close badger: %v", err)
	}

	exec := NewToolExecutor(baseDir).(*toolExecutor)
	exec.BindTodoSession(baseDir, "session-marked", "")
	output, err := exec.Execute(nil, "todo_write", `{"todos":[{"content":"Fresh todo","activeForm":"Writing fresh todo","status":"pending"}]}`)
	if err != nil {
		t.Fatalf("todo_write: %v", err)
	}
	if !jsonContainsTodoCount(t, output, "oldTodos", 0) {
		t.Fatalf("expected marker to suppress legacy reread: %s", output)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("legacy file should remain for rollback: %v", err)
	}
}
