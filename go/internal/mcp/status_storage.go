// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"os"
	"path/filepath"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

// StatusStorageReport summarizes persisted MCP status migration state for a workspace.
type StatusStorageReport struct {
	Path            string `json:"path"`
	Namespace       string `json:"namespace"`
	LegacyExists    bool   `json:"legacy_exists"`
	LegacyCount     int    `json:"legacy_count"`
	BadgerFound     bool   `json:"badger_found"`
	BadgerCount     int    `json:"badger_count"`
	MigrationMarked bool   `json:"migration_marked"`
	MigratedThisRun int    `json:"migrated_this_run,omitempty"`
	Error           string `json:"error,omitempty"`
}

// StatusStorePathForWorkspace returns the legacy MCP status file path for a workspace.
func StatusStorePathForWorkspace(workspaceRoot string) string {
	return filepath.Join(workspaceRoot, ".tastecode", "mcp-status.json")
}

// InspectStatusStorage reports and optionally migrates the MCP status store for path.
// Legacy files are left in place for rollback.
func InspectStatusStorage(path string, migrate bool) StatusStorageReport {
	report := StatusStorageReport{Path: path, Namespace: mcpStatusNamespace(path)}
	if path == "" {
		return report
	}
	if _, err := os.Stat(path); err == nil {
		report.LegacyExists = true
		if legacy, loadErr := loadMcpStatusStoreFromFile(path); loadErr == nil {
			report.LegacyCount = len(legacy)
		} else {
			report.Error = loadErr.Error()
			return report
		}
	} else if err != nil && !os.IsNotExist(err) {
		report.Error = err.Error()
		return report
	}
	if report.Path != "" {
		badgerPath := kvstore.RuntimeBadgerPath(mcpStatusWorkspaceRoot(path))
		if envPath := os.Getenv(mcpBadgerPathEnv); envPath != "" {
			badgerPath = envPath
		}
		if err := kvstore.ProbeOpen(badgerPath); err != nil {
			report.Error = err.Error()
			return report
		}
	}
	kv, err := openMcpBadgerStoreForStatusPath(path)
	if err != nil || kv == nil {
		if err != nil {
			report.Error = err.Error()
		}
		return report
	}
	defer kv.Close()
	loaded, found, err := loadMcpStatusStoreFromBadger(path, kv)
	if err != nil {
		report.Error = err.Error()
		return report
	}
	report.BadgerFound = found
	if found {
		report.BadgerCount = len(loaded)
	}
	if _, found, err := kv.Get(mcpMigrationNS, mcpStatusMigrationMarkerKey(path)); err == nil {
		report.MigrationMarked = found
	} else {
		report.Error = err.Error()
		return report
	}
	if migrate && !report.BadgerFound {
		legacy, err := loadMcpStatusStoreFromFile(path)
		if err != nil {
			report.Error = err.Error()
			return report
		}
		if err := saveMcpStatusStoreToBadger(path, snapshotsFromMcpStatusMap(legacy), kv); err != nil {
			report.Error = err.Error()
			return report
		}
		if err := writeMcpStatusMigrationMarker(path, kv, len(legacy)); err != nil {
			report.Error = err.Error()
			return report
		}
		report.BadgerFound = true
		report.BadgerCount = len(legacy)
		report.MigrationMarked = true
		report.MigratedThisRun = len(legacy)
	}
	return report
}
