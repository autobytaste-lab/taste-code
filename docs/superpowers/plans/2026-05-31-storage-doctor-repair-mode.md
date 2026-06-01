# Storage Doctor Repair Mode Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a safe `storage_doctor` repair mode that performs idempotent Badger migrations, returns before/after diagnostics, and clearly reports remaining blockers without deleting legacy rollback data.

**Architecture:** Add a focused repair layer on top of the existing status/doctor APIs. `RuntimeStorageRepairForWorkspace` will capture a pre-repair doctor report, run idempotent migration through existing `RuntimeStorageDoctorForWorkspace(... Migrate:true ...)`, then capture a post-repair doctor report and summarize whether anything changed. The tool executor will return this richer repair report only when `storage_doctor` is called with `action:"repair"`; normal doctor/status behavior remains unchanged.

**Tech Stack:** Go, existing `internal/runtime` storage status/doctor APIs, existing `internal/mcp` status migration helpers, Badger-backed `internal/kvstore`, Go unit/acceptance tests.

---

## File Structure

- Modify `go/internal/runtime/storage_doctor.go`
  - Keep existing readiness report unchanged.
  - Add repair option/result types.
  - Add `RuntimeStorageRepairForWorkspace` implementation.
  - Add small helpers for comparing before/after status.

- Modify `go/internal/runtime/storage_status.go`
  - Update `handleRuntimeStorageDoctorTool` so `action:"repair"` returns a repair report instead of the plain doctor report.
  - Keep `action:"migrate"` and `migrate:true` returning the existing doctor report.

- Modify `go/internal/runtime/storage_doctor_test.go`
  - Add focused tests for repair report shape, before/after diagnostics, idempotence, and unavailable Badger behavior.

- Modify `go/internal/runtime/storage_migration_acceptance_test.go`
  - Add one old-workspace flow that uses `storage_doctor` repair mode as the public migration command.

- Create `docs/superpowers/plans/2026-05-31-storage-doctor-repair-mode.md`
  - This plan.

---

### Task 1: Add repair report tests first

**Files:**
- Modify: `go/internal/runtime/storage_doctor_test.go`

- [ ] **Step 1: Add `TestRuntimeStorageDoctorRepairMigratesAndReturnsBeforeAfter`**

Append this test to `go/internal/runtime/storage_doctor_test.go`:

```go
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
```

- [ ] **Step 2: Add `TestRuntimeStorageDoctorRepairIsIdempotent`**

Append this test:

```go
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
```

- [ ] **Step 3: Add `TestRuntimeStorageDoctorRepairReportsUnavailableBadger`**

Append this test:

```go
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
```

- [ ] **Step 4: Add tool JSON repair test**

Append this test:

```go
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
```

- [ ] **Step 5: Run tests and verify they fail for missing types/functions**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestRuntimeStorageDoctorRepair'
```

Expected: FAIL with compile errors mentioning undefined `RuntimeStorageRepairForWorkspace`, `RuntimeStorageRepairOptions`, or `RuntimeStorageRepairReport`.

---

### Task 2: Implement repair report types and core repair function

**Files:**
- Modify: `go/internal/runtime/storage_doctor.go`

- [ ] **Step 1: Add repair types below `RuntimeStorageDoctorOptions`**

Insert this code in `go/internal/runtime/storage_doctor.go` after `RuntimeStorageDoctorOptions`:

```go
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
```

- [ ] **Step 2: Add `RuntimeStorageRepairForWorkspace` below `RuntimeStorageDoctorForWorkspace`**

Add this function:

```go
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
```

- [ ] **Step 3: Add comparison helper below the repair function**

Add this helper:

```go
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
```

- [ ] **Step 4: Run focused repair tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestRuntimeStorageDoctorRepair'
```

Expected: Tests still fail only for the tool JSON path because `handleRuntimeStorageDoctorTool` does not yet return `RuntimeStorageRepairReport` for `action:"repair"`.

---

### Task 3: Wire `storage_doctor` `action:"repair"` to the repair report

**Files:**
- Modify: `go/internal/runtime/storage_status.go`

- [ ] **Step 1: Update `handleRuntimeStorageDoctorTool` action handling**

Replace this block in `handleRuntimeStorageDoctorTool`:

```go
workspaceRoot := firstNonEmpty(params.WorkspaceRoot, params.WorkspaceDir, baseDir)
migrate := params.Migrate || strings.EqualFold(strings.TrimSpace(params.Action), "migrate") || strings.EqualFold(strings.TrimSpace(params.Action), "repair")
report, err := RuntimeStorageDoctorForWorkspace(RuntimeStorageDoctorOptions{WorkspaceRoot: workspaceRoot, SQLitePath: params.SQLitePath, Migrate: migrate, BadgerRequired: params.BadgerRequired})
if err != nil {
	return "", err
}
return toJSON(report)
```

with:

```go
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
```

- [ ] **Step 2: Run focused repair tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestRuntimeStorageDoctorRepair'
```

Expected: PASS.

- [ ] **Step 3: Run existing doctor tests to prevent behavior regression**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestRuntimeStorageDoctor'
```

Expected: PASS, including existing `TestRuntimeStorageDoctorToolJSON` that expects plain doctor output when `action` is omitted.

---

### Task 4: Add public old-workspace acceptance coverage through repair mode

**Files:**
- Modify: `go/internal/runtime/storage_migration_acceptance_test.go`

- [ ] **Step 1: Add acceptance test for repair command**

Append this test to `go/internal/runtime/storage_migration_acceptance_test.go`:

```go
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

	t.Setenv(runtimeBadgerDisableEnv, "1")	fallback, err := OpenRuntimeSQLiteStore(sqlitePath)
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
```

- [ ] **Step 2: Run acceptance test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestStorageDoctorRepairOldWorkspaceFixture'
```

Expected: PASS.

---

### Task 5: Harden disabled Badger semantics for repair

**Files:**
- Modify: `go/internal/runtime/storage_doctor_test.go`
- Possibly modify: `go/internal/runtime/storage_doctor.go`

- [ ] **Step 1: Add disabled Badger repair test**

Append this test to `go/internal/runtime/storage_doctor_test.go`:

```go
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
```

- [ ] **Step 2: Run this test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestRuntimeStorageDoctorRepairWithBadgerDisabledIsNotCanonicalReady'
```

Expected: If it fails because disabled Badger with `BadgerRequired:true` still reports `Ready:true`, proceed to Step 3.

- [ ] **Step 3: Tighten doctor readiness when Badger is required but disabled**

In `go/internal/runtime/storage_doctor.go`, find this block:

```go
if opts.BadgerRequired && !status.BadgerAvailable {
	report.Errors = append(report.Errors, "Badger is required by this doctor check but is not available")
}
```

Replace it with:

```go
if opts.BadgerRequired && !status.BadgerAvailable {
	report.Errors = append(report.Errors, "Badger is required by this doctor check but is not available")
}
if opts.BadgerRequired && !status.BadgerEnabled {
	report.Errors = append(report.Errors, "Badger is required by this doctor check but is disabled")
}
```

- [ ] **Step 4: Run disabled repair test again**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestRuntimeStorageDoctorRepairWithBadgerDisabledIsNotCanonicalReady'
```

Expected: PASS.

---

### Task 6: Run full focused validation and gofmt

**Files:**
- Modify only if gofmt changes files:
  - `go/internal/runtime/storage_doctor.go`
  - `go/internal/runtime/storage_status.go`
  - `go/internal/runtime/storage_doctor_test.go`
  - `go/internal/runtime/storage_migration_acceptance_test.go`

- [ ] **Step 1: Format changed Go files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && gofmt -w internal/runtime/storage_doctor.go internal/runtime/storage_status.go internal/runtime/storage_doctor_test.go internal/runtime/storage_migration_acceptance_test.go
```

Expected: Command exits 0.

- [ ] **Step 2: Run focused runtime tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'TestRuntimeStorageDoctor|TestStorageDoctorRepairOldWorkspaceFixture|TestRuntimeStorageStatus|TestStorageMigrateAcceptanceOldWorkspaceFixture|TestOpenRuntimeSQLiteStoreAutomaticallyMigratesRuntimeValues|TestTodoWrite'
```

Expected: PASS.

- [ ] **Step 3: Run related package tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore ./internal/mcp ./internal/runtime -run 'Test(StorageDoctorRepairOldWorkspaceFixture|RuntimeStorageDoctor|RuntimeStorageStatus|StorageMigrateAcceptanceOldWorkspaceFixture|OpenRuntimeSQLiteStoreAutomaticallyMigratesRuntimeValues|TodoWriteWithMigrationMarkerDoesNotReadLegacyFile|TodoWriteMigratesLegacySessionFileToBadger|McpStatusStore|RuntimeValuesNamespace|SessionTodos)'
```

Expected: PASS.

- [ ] **Step 4: Check diff**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff -- go/internal/runtime/storage_doctor.go go/internal/runtime/storage_status.go go/internal/runtime/storage_doctor_test.go go/internal/runtime/storage_migration_acceptance_test.go
```

Expected: Diff shows only repair report/API, tool routing, and tests. No legacy cleanup/deletion logic should appear.

---

### Task 7: Commit the repair mode

**Files:**
- Commit:
  - `go/internal/runtime/storage_doctor.go`
  - `go/internal/runtime/storage_status.go`
  - `go/internal/runtime/storage_doctor_test.go`
  - `go/internal/runtime/storage_migration_acceptance_test.go`
  - `docs/superpowers/plans/2026-05-31-storage-doctor-repair-mode.md`

- [ ] **Step 1: Inspect status**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: Shows the changed runtime files and this plan. Existing unrelated Badger migration work may also be present; include only files for this task if committing separately.

- [ ] **Step 2: Stage repair-mode files only**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  go/internal/runtime/storage_doctor.go \
  go/internal/runtime/storage_status.go \
  go/internal/runtime/storage_doctor_test.go \
  go/internal/runtime/storage_migration_acceptance_test.go \
  docs/superpowers/plans/2026-05-31-storage-doctor-repair-mode.md
```

Expected: Command exits 0.

- [ ] **Step 3: Commit**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code commit -m "feat(runtime): add storage doctor repair mode"
```

Expected: Commit succeeds.

---

## Out of Scope for This Plan

Do not implement these in this repair-mode plan:

- Deleting SQLite `runtime_values` rows.
- Deleting legacy todo files.
- Deleting legacy MCP status JSON.
- A `storage_cleanup` tool.
- Startup auto-repair policy changes.
- Operator documentation beyond this implementation plan.

Those should be separate follow-up plans after repair mode is merged and tested.

---

## Self-Review

**Spec coverage:** This plan implements the recommended next build: real `storage_doctor` repair mode with before/after report, idempotent migration, remaining diagnostics, and old-workspace acceptance coverage. It explicitly leaves cleanup/deletion and startup policy for later.

**Placeholder scan:** No placeholders such as TBD/TODO/fill-in-later remain. Every code-changing step includes concrete code and every validation step includes exact commands and expected results.

**Type consistency:** The plan consistently uses `RuntimeStorageRepairOptions`, `RuntimeStorageRepairReport`, `RuntimeStorageRepairForWorkspace`, `RuntimeStorageDoctorReport`, `RuntimeStorageStatus`, and `storage_doctor` `action:"repair"` throughout.
