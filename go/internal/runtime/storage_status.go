// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
)

// RuntimeStorageStatus reports Badger rollout and migration state for a workspace.
type RuntimeStorageStatus struct {
	WorkspaceRoot                  string                     `json:"workspace_root"`
	SQLitePath                     string                     `json:"sqlite_path"`
	BadgerEnabled                  bool                       `json:"badger_enabled"`
	BadgerPath                     string                     `json:"badger_path,omitempty"`
	BadgerAvailable                bool                       `json:"badger_available"`
	BadgerError                    string                     `json:"badger_error,omitempty"`
	RuntimeValuesNamespace         string                     `json:"runtime_values_namespace"`
	RuntimeValuesLegacyCount       int                        `json:"runtime_values_legacy_count"`
	RuntimeValuesBadgerCount       int                        `json:"runtime_values_badger_count"`
	RuntimeValuesMigrationMarked   bool                       `json:"runtime_values_migration_marked"`
	RuntimeValuesMigratedThisCheck int                        `json:"runtime_values_migrated_this_check,omitempty"`
	TodosNamespace                 string                     `json:"todos_namespace,omitempty"`
	TodosLegacyFileCount           int                        `json:"todos_legacy_file_count,omitempty"`
	TodosBadgerSessionCount        int                        `json:"todos_badger_session_count,omitempty"`
	TodosMigrationMarkerCount      int                        `json:"todos_migration_marker_count,omitempty"`
	MCPStatus                      mcppkg.StatusStorageReport `json:"mcp_status"`
	PendingLegacySources           []string                   `json:"pending_legacy_sources,omitempty"`
	Warnings                       []string                   `json:"warnings,omitempty"`
	FallbackMode                   string                     `json:"fallback_mode"`
}

// RuntimeStorageStatusOptions controls storage status and explicit migration behavior.
type RuntimeStorageStatusOptions struct {
	WorkspaceRoot string
	SQLitePath    string
	Migrate       bool
}

// RuntimeStorageStatusForWorkspace returns storage status and optionally runs the idempotent
// SQLite runtime_values -> Badger migration for the workspace.
func RuntimeStorageStatusForWorkspace(opts RuntimeStorageStatusOptions) (RuntimeStorageStatus, error) {
	workspaceRoot := strings.TrimSpace(opts.WorkspaceRoot)
	if workspaceRoot == "" {
		if cwd, err := os.Getwd(); err == nil {
			workspaceRoot = cwd
		}
	}
	sqlitePath := strings.TrimSpace(opts.SQLitePath)
	if sqlitePath == "" {
		sqlitePath = DefaultRuntimeSQLitePath(workspaceRoot)
	}
	status := RuntimeStorageStatus{
		WorkspaceRoot:          workspaceRoot,
		SQLitePath:             sqlitePath,
		BadgerEnabled:          !badgerDisabled(),
		RuntimeValuesNamespace: runtimeValuesNamespace(sqlitePath),
		TodosNamespace:         kvstore.SessionTodosNamespace(workspaceRoot),
	}
	status.TodosLegacyFileCount = countLegacyTodoFiles(workspaceRoot)
	status.MCPStatus = mcppkg.InspectStatusStorage(mcppkg.StatusStorePathForWorkspace(workspaceRoot), opts.Migrate)
	if path, err := runtimeBadgerPathForWorkspace(workspaceRoot); err == nil {
		status.BadgerPath = path
	} else {
		status.BadgerError = err.Error()
	}
	if badgerDisabled() {
		status.FallbackMode = "sqlite_file"
		status.finalizeDiagnostics()
		return status, nil
	}
	if status.BadgerPath != "" {
		if err := kvstore.ProbeOpen(status.BadgerPath); err != nil {
			status.BadgerAvailable = false
			status.BadgerError = err.Error()
			status.FallbackMode = "sqlite_file"
			status.finalizeDiagnostics()
			return status, nil
		}
	}

	store, err := openRuntimeSQLiteStore(sqlitePath, false)
	if err != nil {
		return status, err
	}
	defer store.Close()
	legacyCount, err := store.CountLegacyRuntimeValues()
	if err != nil {
		return status, err
	}
	status.RuntimeValuesLegacyCount = legacyCount
	status.BadgerAvailable = store.BadgerAvailable()
	if !status.BadgerAvailable {
		status.FallbackMode = "sqlite_file"
		if status.BadgerError == "" {
			status.BadgerError = "runtime badger kv store is unavailable"
		}
		status.finalizeDiagnostics()
		return status, nil
	}
	status.FallbackMode = "badger"
	if opts.Migrate {
		migrated, err := store.MigrateRuntimeValuesToBadger()
		if err != nil {
			return status, err
		}
		status.RuntimeValuesMigratedThisCheck = migrated
	}
	badgerValues, err := store.CountBadgerRuntimeValues()
	if err != nil {
		return status, err
	}
	status.RuntimeValuesBadgerCount = badgerValues
	marked, err := store.RuntimeValuesMigrationMarked()
	if err != nil {
		return status, err
	}
	status.RuntimeValuesMigrationMarked = marked
	if count, err := store.CountBadgerEntries(status.TodosNamespace, ""); err == nil {
		status.TodosBadgerSessionCount = count
	}
	prefix := "session-todos/" + kvstore.WorkspaceID(workspaceRoot) + "/"
	if count, err := store.CountBadgerEntries(runtimeMigrationNamespace, prefix); err == nil {
		status.TodosMigrationMarkerCount = count
	}
	status.finalizeDiagnostics()
	return status, nil
}

func handleRuntimeStorageStatusTool(baseDir, input string) (string, error) {
	var params struct {
		WorkspaceRoot string `json:"workspace_root,omitempty"`
		WorkspaceDir  string `json:"workspace_dir,omitempty"`
		SQLitePath    string `json:"sqlite_path,omitempty"`
		Migrate       bool   `json:"migrate,omitempty"`
		Action        string `json:"action,omitempty"`
	}
	if strings.TrimSpace(input) != "" {
		if err := json.Unmarshal([]byte(input), &params); err != nil {
			return "", fmt.Errorf("invalid storage_status input: %w", err)
		}
	}
	workspaceRoot := firstNonEmpty(params.WorkspaceRoot, params.WorkspaceDir, baseDir)
	migrate := params.Migrate || strings.EqualFold(strings.TrimSpace(params.Action), "migrate")
	status, err := RuntimeStorageStatusForWorkspace(RuntimeStorageStatusOptions{WorkspaceRoot: workspaceRoot, SQLitePath: params.SQLitePath, Migrate: migrate})
	if err != nil {
		return "", err
	}
	return toJSON(status)
}

func handleRuntimeStorageDoctorTool(baseDir, input string) (string, error) {
	var params struct {
		WorkspaceRoot  string `json:"workspace_root,omitempty"`
		WorkspaceDir   string `json:"workspace_dir,omitempty"`
		SQLitePath     string `json:"sqlite_path,omitempty"`
		Migrate        bool   `json:"migrate,omitempty"`
		BadgerRequired bool   `json:"badger_required,omitempty"`
		Action         string `json:"action,omitempty"`
	}
	if strings.TrimSpace(input) != "" {
		if err := json.Unmarshal([]byte(input), &params); err != nil {
			return "", fmt.Errorf("invalid storage_doctor input: %w", err)
		}
	}
	workspaceRoot := firstNonEmpty(params.WorkspaceRoot, params.WorkspaceDir, baseDir)
	action := strings.TrimSpace(params.Action)
	if strings.EqualFold(action, "repair") {
		report, err := RuntimeStorageRepairForWorkspace(RuntimeStorageRepairOptions{
			WorkspaceRoot:  workspaceRoot,
			SQLitePath:     params.SQLitePath,
			BadgerRequired: params.BadgerRequired,
		})
		if err != nil {
			return "", err
		}
		return toJSON(report)
	}
	migrate := params.Migrate || strings.EqualFold(action, "migrate")
	report, err := RuntimeStorageDoctorForWorkspace(RuntimeStorageDoctorOptions{WorkspaceRoot: workspaceRoot, SQLitePath: params.SQLitePath, Migrate: migrate, BadgerRequired: params.BadgerRequired})
	if err != nil {
		return "", err
	}
	return toJSON(report)
}

func runtimeBadgerPathForWorkspace(workspaceRoot string) (string, error) {
	if path := strings.TrimSpace(os.Getenv(runtimeBadgerPathEnv)); path != "" {
		return path, nil
	}
	return kvstore.RuntimeBadgerPath(workspaceRoot), nil
}

func runtimeBadgerPath() (string, error) {
	return runtimeBadgerPathForWorkspace("")
}

func kvstoreDefaultPath() (string, error) {
	return kvstore.RuntimeBadgerPath(""), nil
}

func (s *RuntimeStorageStatus) finalizeDiagnostics() {
	if s == nil {
		return
	}
	if s.RuntimeValuesLegacyCount > 0 && !s.RuntimeValuesMigrationMarked {
		s.PendingLegacySources = append(s.PendingLegacySources, "runtime_values")
	}
	if s.TodosLegacyFileCount > 0 && s.TodosMigrationMarkerCount < s.TodosLegacyFileCount {
		s.PendingLegacySources = append(s.PendingLegacySources, "session_todos")
	}
	if s.MCPStatus.LegacyExists && !s.MCPStatus.MigrationMarked && !s.MCPStatus.BadgerFound {
		s.PendingLegacySources = append(s.PendingLegacySources, "mcp_status")
	}
	if s.FallbackMode == "sqlite_file" && s.BadgerEnabled {
		s.Warnings = append(s.Warnings, "Badger is enabled but unavailable; runtime is using legacy SQLite/file fallback")
	}
	if s.MCPStatus.Error != "" && s.BadgerEnabled {
		s.Warnings = append(s.Warnings, "MCP status storage check failed: "+s.MCPStatus.Error)
	}
}

func countLegacyTodoFiles(workspaceRoot string) int {
	root := strings.TrimSpace(workspaceRoot)
	if root == "" {
		return 0
	}
	count := 0
	legacyRootFile := filepath.Join(root, ".tastecode-todos.json")
	if info, err := os.Stat(legacyRootFile); err == nil && !info.IsDir() {
		count++
	}
	todosDir := filepath.Join(root, ".tastecode", "todos")
	_ = filepath.WalkDir(todosDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		if strings.EqualFold(filepath.Base(path), "todos.json") || strings.HasSuffix(path, ".json") {
			count++
		}
		return nil
	})
	return count
}
