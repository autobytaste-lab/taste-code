// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import "strings"

// RuntimeStorageDoctorReport is the production-readiness view of runtime storage.
// It wraps RuntimeStorageStatus with an opinionated ready/can-read/can-write
// decision, actionable errors, and remediation recommendations.
type RuntimeStorageDoctorReport struct {
	Ready                bool                 `json:"ready"`
	BadgerCanonicalReady bool                 `json:"badger_canonical_ready"`
	Mode                 string               `json:"mode"`
	CanRead              bool                 `json:"can_read"`
	CanWrite             bool                 `json:"can_write"`
	Status               RuntimeStorageStatus `json:"status"`
	Errors               []string             `json:"errors,omitempty"`
	Warnings             []string             `json:"warnings,omitempty"`
	Recommendations      []string             `json:"recommendations,omitempty"`
}

// RuntimeStorageDoctorOptions controls storage doctor/readiness checks.
type RuntimeStorageDoctorOptions struct {
	WorkspaceRoot  string
	SQLitePath     string
	Migrate        bool
	BadgerRequired bool
}

// RuntimeStorageRepairOptions controls explicit storage repair/migration checks.
type RuntimeStorageRepairOptions struct {
	WorkspaceRoot  string
	SQLitePath     string
	BadgerRequired bool
}

// RuntimeStorageRepairReport is returned by storage_doctor action=repair.
// Repair is non-destructive: it copies legacy data into Badger and writes
// migration markers, but does not remove SQLite rows or legacy JSON files.
type RuntimeStorageRepairReport struct {
	Attempted             bool                       `json:"attempted"`
	Changed               bool                       `json:"changed"`
	Before                RuntimeStorageDoctorReport `json:"before"`
	After                 RuntimeStorageDoctorReport `json:"after"`
	RuntimeValuesMigrated int                        `json:"runtime_values_migrated"`
	MCPStatusMigrated     int                        `json:"mcp_status_migrated,omitempty"`
	RemainingErrors       []string                   `json:"remaining_errors,omitempty"`
	RemainingWarnings     []string                   `json:"remaining_warnings,omitempty"`
	Recommendations       []string                   `json:"recommendations,omitempty"`
}

// RuntimeStorageDoctorForWorkspace returns an operational readiness report for
// the runtime storage migration. It is intentionally conservative about Badger
// canonical readiness, while still treating legacy fallback as readable/writable
// when Badger is disabled or unavailable.
func RuntimeStorageDoctorForWorkspace(opts RuntimeStorageDoctorOptions) (RuntimeStorageDoctorReport, error) {
	status, err := RuntimeStorageStatusForWorkspace(RuntimeStorageStatusOptions{
		WorkspaceRoot: opts.WorkspaceRoot,
		SQLitePath:    opts.SQLitePath,
		Migrate:       opts.Migrate,
	})
	if err != nil {
		return RuntimeStorageDoctorReport{}, err
	}
	report := RuntimeStorageDoctorReport{
		Status:   status,
		Mode:     status.FallbackMode,
		CanRead:  true,
		CanWrite: true,
	}
	report.Warnings = append(report.Warnings, status.Warnings...)

	if status.BadgerEnabled && !status.BadgerAvailable {
		report.CanRead = true
		report.CanWrite = true
		report.Errors = append(report.Errors, "Badger is enabled but unavailable")
		if strings.TrimSpace(status.BadgerError) != "" {
			report.Errors = append(report.Errors, status.BadgerError)
		}
		report.Recommendations = append(report.Recommendations,
			"Fix the Badger path/lock/permissions or set TASTECODE_BADGER_KV_DISABLE=1 to intentionally use legacy SQLite/file fallback.",
		)
	}
	if !status.BadgerEnabled {
		report.Warnings = append(report.Warnings, "Badger is disabled; legacy SQLite/file fallback is active")
		report.Recommendations = append(report.Recommendations, "Unset TASTECODE_BADGER_KV_DISABLE to validate Badger production readiness.")
	}
	if status.BadgerEnabled && status.BadgerAvailable {
		if status.RuntimeValuesLegacyCount > 0 && status.RuntimeValuesBadgerCount < status.RuntimeValuesLegacyCount {
			report.Errors = append(report.Errors, "Badger runtime value count is lower than legacy SQLite runtime_values count")
			report.Recommendations = append(report.Recommendations, "Run storage_migrate or storage_doctor with migrate=true, then re-check storage_doctor.")
		}
		if status.RuntimeValuesLegacyCount > 0 && !status.RuntimeValuesMigrationMarked {
			report.Errors = append(report.Errors, "runtime_values migration marker is missing")
			report.Recommendations = append(report.Recommendations, "Run storage_migrate before enabling Badger as canonical storage.")
		}
		if status.MCPStatus.LegacyExists && !status.MCPStatus.BadgerFound && !status.MCPStatus.MigrationMarked {
			report.Errors = append(report.Errors, "MCP status has a legacy file that has not been migrated to Badger")
			report.Recommendations = append(report.Recommendations, "Run storage_migrate to copy MCP status into Badger.")
		}
	}
	if status.TodosLegacyFileCount > 0 && status.TodosMigrationMarkerCount < status.TodosLegacyFileCount {
		report.Warnings = append(report.Warnings, "session todo files remain pending lazy migration")
		report.Recommendations = append(report.Recommendations, "Session todos migrate lazily on todo_write; run representative todo_write flows before removing legacy files.")
	}
	if status.MCPStatus.Error != "" && status.BadgerEnabled {
		report.Errors = append(report.Errors, "MCP status storage error: "+status.MCPStatus.Error)
	}
	if opts.BadgerRequired && !status.BadgerAvailable {
		report.Errors = append(report.Errors, "Badger is required by this doctor check but is not available")
	}

	report.BadgerCanonicalReady = status.BadgerEnabled && status.BadgerAvailable && len(report.Errors) == 0
	report.Ready = len(report.Errors) == 0 && report.CanRead && report.CanWrite
	return report, nil
}

// RuntimeStorageRepairForWorkspace runs the safe, idempotent repair path used by
// storage_doctor action=repair. It intentionally leaves legacy data in place for
// rollback and relies on RuntimeStorageStatusForWorkspace(... Migrate:true ...) to
// perform copy-only migrations.
func RuntimeStorageRepairForWorkspace(opts RuntimeStorageRepairOptions) (RuntimeStorageRepairReport, error) {
	before, err := RuntimeStorageDoctorForWorkspace(RuntimeStorageDoctorOptions{
		WorkspaceRoot:  opts.WorkspaceRoot,
		SQLitePath:     opts.SQLitePath,
		Migrate:        false,
		BadgerRequired: opts.BadgerRequired,
	})
	if err != nil {
		return RuntimeStorageRepairReport{}, err
	}

	after, err := RuntimeStorageDoctorForWorkspace(RuntimeStorageDoctorOptions{
		WorkspaceRoot:  opts.WorkspaceRoot,
		SQLitePath:     opts.SQLitePath,
		Migrate:        true,
		BadgerRequired: opts.BadgerRequired,
	})
	if err != nil {
		return RuntimeStorageRepairReport{}, err
	}

	report := RuntimeStorageRepairReport{
		Attempted:             true,
		Before:                before,
		After:                 after,
		RuntimeValuesMigrated: after.Status.RuntimeValuesBadgerCount,
		MCPStatusMigrated:     after.Status.MCPStatus.MigratedThisRun,
		RemainingErrors:       append([]string(nil), after.Errors...),
		RemainingWarnings:     append([]string(nil), after.Warnings...),
		Recommendations:       append([]string(nil), after.Recommendations...),
	}
	report.Changed = runtimeStorageRepairChanged(before.Status, after.Status)
	return report, nil
}

func runtimeStorageRepairChanged(before, after RuntimeStorageStatus) bool {
	if after.RuntimeValuesBadgerCount > before.RuntimeValuesBadgerCount {
		return true
	}
	if after.RuntimeValuesMigrationMarked != before.RuntimeValuesMigrationMarked {
		return true
	}
	if after.MCPStatus.BadgerFound != before.MCPStatus.BadgerFound {
		return true
	}
	if after.MCPStatus.MigrationMarked != before.MCPStatus.MigrationMarked {
		return true
	}
	if after.MCPStatus.BadgerCount > before.MCPStatus.BadgerCount {
		return true
	}
	if after.MCPStatus.MigratedThisRun > 0 {
		return true
	}
	return false
}
