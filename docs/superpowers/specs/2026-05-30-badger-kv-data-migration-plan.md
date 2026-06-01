# Badger Key-Value Data Migration Plan

Date: 2026-05-30
Status: Draft implementation plan
Related design: `docs/superpowers/specs/2026-05-30-badger-user-global-kvstore-design.md`

## Summary

Migrate TasteCode's key-value-style persistence onto the new Badger-backed `go/internal/kvstore` package in small, reversible phases. The migration should preserve compatibility with existing on-disk data, avoid changing append-only/session history stores that are not key-value data, and keep workspace-scoped data workspace-scoped even though the Badger database directory is user-global.

The recommended path is **adapter-first, dual-read, cut over by owner**:

1. Harden `kvstore` and add a thin migration/support layer.
2. Move generic runtime key-values from `RuntimeSQLiteStore.runtime_values` to Badger.
3. Move session todo JSON documents to Badger using session/workspace-qualified namespaces.
4. Move MCP status snapshots to Badger.
5. Optionally move user-global settings after adding a compatibility/export story.
6. Leave relational/queue-like or append-only data on their current stores unless a future design calls for a Badger data model.

## Current persistence inventory

### Already implemented Badger primitive

Package: `go/internal/kvstore`

- User-global path: `<UserConfigDir>/tastecode/badger-kv`
- Required namespace and key for each operation
- Bytes, strings, JSON helpers
- TTL support
- Namespace listing and namespace deletion

### Key-value candidates

#### Runtime generic key-values

Owner: `go/internal/runtime/RuntimeSQLiteStore`

Current backing:

- Workspace-local SQLite file: `<workspace>/.tastecode/runtime.sqlite`
- Table: `runtime_values(scope TEXT, key TEXT, value TEXT, updated_at TEXT, PRIMARY KEY(scope, key))`
- API:
  - `PutValue(scope, key, value string)`
  - `GetValue(scope, key string) (string, bool, error)`
  - `DeleteValue(scope, key string)`

Migration fit: high. This is already a namespaced key-value table.

#### Session todo state

Owner:

- `go/internal/session/todo_store.go`
- `go/internal/runtime/tool_executor.go` (`readPersistedTodos`, `writePersistedTodos`)

Current backing:

- Environment override: `TASTECODE_TODO_STORE`
- Preferred session file: `<workspace>/.tastecode/todos/<session-id>/tastecode-todos.json`
- Legacy workspace file: `<workspace>/.tastecode-todos.json`
- JSON value type: `[]todoItem`

Migration fit: high, with workspace and session identity included in keying.

#### MCP status snapshots

Owner: `go/internal/mcp/status_store.go`, wired through `McpServerManager.statusStorePath`

Current backing:

- JSON document with version, updated_at, and `[]McpServerStatusSnapshot`
- Path injected into manager with `SetStatusStorePath`/status persistence helpers

Migration fit: high. It is a small map keyed by server name.

#### User and workspace settings

Owner: `go/internal/config/settings_service.go`

Current backing:

- User settings: `<configHome>/settings.json`
- Workspace overrides: `<workspace>/.tastecode/settings.json`
- Loader preserves raw JSON and parse errors for diagnostics.

Migration fit: medium. This is key-value-ish but user-visible and editable. Keep JSON files canonical until there is a clear export/sync story. If moved, use Badger as a cache/overlay first, not as the only copy.

### Not recommended for this migration

#### UI errors in runtime SQLite

Owner: `RuntimeSQLiteStore.ui_errors`

Current behavior:

- Auto-increment IDs
- Ordered list and drain semantics
- `ListUIErrors(limit)` and `DrainUIErrors(limit)`

Do not migrate in this key-value pass. It is queue/log-like, not a simple key-value map. If moved later, it needs a separate ordered-record design.

#### Session conversation history and agent manifests

Owners include:

- `go/internal/session/persist/*`
- agent manifest/session files under user TasteCode data directories

Do not migrate. These are append-only/event/document repositories with explicit persistence backends and larger compatibility implications.

#### Knowledge graph stores

Do not migrate in this pass. Treat graph persistence as its own storage design.

## Namespace and key scheme

Because the Badger DB is user-global, every migrated workspace-scoped value must include stable workspace identity in the namespace or key.

Recommended namespace patterns:

```text
runtime/workspace/<workspace-id>/values
todos/workspace/<workspace-id>/session/<session-id>
todos/workspace/<workspace-id>/legacy
mcp/workspace/<workspace-id>/status
settings/user
settings/workspace/<workspace-id>
migration
```

Where `<workspace-id>` is derived from an absolute cleaned workspace path. In v1, use a deterministic hash such as SHA-256 hex of the cleaned path rather than the raw path to avoid embedding local filesystem paths in Badger keys. If human-readable diagnostics are needed, store a metadata record separately:

```text
namespace: migration
key: workspace/<workspace-id>/path
value: absolute cleaned workspace path
```

Recommended keys:

- Runtime values: `<scope>\x1f<key>` or JSON object key encoded by helper. Because `kvstore` already separates namespace and key with private validation, keep user-provided `scope` inside the public key after validating/escaping it.
- Todos: `todos` inside the session-specific namespace, or key by logical list name if more todo lists are added later.
- MCP status: one key per server name, plus an optional `__store_meta__` record for version/updated_at.
- Settings: one key per top-level setting if settings become canonical in Badger; otherwise a single cached JSON document key.

## Shared migration support

Add a small internal support package or package-local helpers before moving data owners:

```text
go/internal/kvstore/migrate.go        // generic marker helpers, if kept in kvstore
go/internal/runtime/badger_values.go  // runtime-specific adapter/migration
go/internal/session/badger_todos.go   // todo-specific adapter/migration
go/internal/mcp/badger_status.go      // MCP-specific adapter/migration
```

Shared concepts:

- Migration markers in namespace `migration`:
  - `runtime-values/<workspace-id>`
  - `todos/<workspace-id>/<session-id>`
  - `todos-legacy/<workspace-id>`
  - `mcp-status/<workspace-id>`
- Marker payload:
  - source path
  - migration version
  - migrated at timestamp
  - number of records
  - checksum if cheap
- All migrations are idempotent.
- Never delete legacy source files/tables in the first cutover. Keep rollback possible.
- Prefer lazy migration on first access for small stores; add explicit eager migration only where startup already opens the source.

## Phase 0: Stabilize `kvstore`

Goal: make `kvstore` safe as a shared persistence primitive before adding callers.

Tasks:

1. Review TTL behavior. Current `PutWithTTL` has special handling for TTL below one second. Badger supports `WithTTL`; tests should either avoid sub-second assumptions or the implementation should document the behavior clearly.
2. Add stable workspace ID helper outside `kvstore`, likely near config/runtime startup, so all owners use the same workspace identity.
3. Add tests for reopening a store and reading values written before close.
4. Add tests for concurrent read/write behavior if adapters will share one store instance.
5. Decide lifecycle:
   - Open one process-wide Badger store and inject it, or
   - Let each owner open/close the default store on demand.

Recommendation: open one store during app/runtime initialization and inject narrow adapters. Badger permits one process to own the directory; multiple independent opens against the same path can fail due to locks.

Verification:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore
```

## Phase 1: Runtime generic key-values

Goal: replace `RuntimeSQLiteStore.runtime_values` with Badger while leaving `ui_errors` on SQLite.

Implementation approach:

1. Introduce an interface for runtime values:

```go
type RuntimeValueStore interface {
    PutValue(scope, key, value string) error
    GetValue(scope, key string) (string, bool, error)
    DeleteValue(scope, key string) error
}
```

2. Keep `RuntimeSQLiteStore` implementing UI error methods and optionally the interface during transition.
3. Add `BadgerRuntimeValueStore` backed by `kvstore.Store`.
4. Namespace by workspace:

```text
runtime/workspace/<workspace-id>/values
```

5. Encode public key as a reversible combination of scope and key. Avoid raw separator collisions by JSON-encoding a small struct or by using length-prefix encoding.
6. Add migration from SQLite table:
   - Open old `runtime.sqlite` if it exists.
   - Select `scope, key, value, updated_at` from `runtime_values`.
   - Write each value to Badger.
   - Write a migration marker.
7. On read during the transition:
   - Try Badger first.
   - If not found and migration marker is absent, migrate and retry.
   - Do not write back to SQLite after cutover.
8. Keep `ui_errors` methods on SQLite untouched.

Tests:

- Existing runtime value tests pass against the Badger adapter.
- Migration copies multiple scopes and keys.
- Migration is idempotent.
- Missing old SQLite file is a no-op.
- Badger values win if both Badger and SQLite contain a value.
- UI error tests still use SQLite and pass unchanged.

Verification:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'RuntimeSQLite|RuntimeValue|UIError'
```

## Phase 2: Session todo state

Goal: persist `TodoWrite` state in Badger while preserving old todo JSON files.

Implementation approach:

1. Add a `TodoStateStore` interface in `session` or `runtime`:

```go
type TodoStateStore interface {
    Load(workspaceRoot, sessionID, persistencePath string) ([]todoItem, error)
    Save(workspaceRoot, sessionID, persistencePath string, todos []todoItem) error
}
```

If `todoItem` remains runtime-private, keep the interface in `runtime` and make the Badger adapter package-local.

2. Preserve `TASTECODE_TODO_STORE` behavior. If the env var is set, continue using that exact JSON file path and skip Badger. This protects tests and explicit integrations.
3. Compute todo identity with the existing logic:
   - session ID from explicit session ID
   - fallback from persistence path
   - legacy workspace-level identity when no session ID exists
4. Namespace examples:

```text
todos/workspace/<workspace-id>/session/<sanitized-session-id>
todos/workspace/<workspace-id>/legacy
```

5. Store key: `todos`; value: JSON `[]todoItem`.
6. Lazy migration:
   - On load, read Badger first.
   - If missing, check old JSON path from `session.TodoStorePath`.
   - If old file exists and parses, write it to Badger and return it.
   - If old file is corrupt, preserve current behavior: return empty/nil as applicable and do not overwrite Badger unless save is called.
7. On save, write only Badger unless env override is set.
8. Keep old files in place for rollback.

Tests:

- Session todos save/load through Badger.
- Existing session ID path rules map to stable Badger namespaces.
- Legacy `.tastecode-todos.json` migrates.
- Session-specific `.tastecode/todos/<session>/tastecode-todos.json` migrates.
- Env override still reads/writes the configured JSON file.
- Missing/corrupt old files do not crash.

Verification:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/session ./internal/runtime -run 'Todo|todo'
```

## Phase 3: MCP status snapshots

Goal: persist MCP lifecycle/status snapshots in Badger instead of a JSON status file.

Implementation approach:

1. Add an interface:

```go
type MCPStatusStore interface {
    Load() (map[string]McpServerStatusSnapshot, error)
    Save([]McpServerStatusSnapshot) error
}
```

2. Keep file-backed `loadMcpStatusStore` / `saveMcpStatusStore` as legacy migration helpers.
3. Add `BadgerMCPStatusStore`.
4. Namespace:

```text
mcp/workspace/<workspace-id>/status
```

5. Store one key per server name. Store metadata separately:

```text
key: __meta__
value: {"version":1,"updated_at":"..."}
```

6. Migration:
   - If Badger namespace is empty and the old status file exists, load it and write each server snapshot.
   - Mark migration complete.
   - Subsequent saves write Badger only.
7. Ensure unsupported/deferred transport snapshots survive round trip.

Tests:

- Load/save snapshots through Badger.
- Existing JSON status store migrates.
- Unknown/malformed JSON returns a clear error and does not partially overwrite Badger.
- Status rendering tests still pass.

Verification:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/mcp ./internal/commands -run 'Mcp|MCP|mcp'
```

## Phase 4: Settings strategy

Goal: decide whether settings should actually become Badger-canonical.

Recommendation for now: **do not make settings Badger-canonical in the same migration**.

Reasons:

- Users and support workflows expect editable JSON files.
- `SettingsService` preserves raw JSON and parse errors.
- Workspace settings are naturally workspace-local and often belong in versionable/project-visible files.
- A Badger-only settings store would need CLI/editor/export tooling first.

Safe intermediate option:

1. Keep `settings.json` files canonical.
2. Add optional Badger cache records after successful parse:

```text
settings/user key=document
settings/workspace/<workspace-id> key=document
```

3. Cache must be invalidated by file mtime/hash, not treated as authoritative.
4. Do not read from cache if the JSON file exists and is readable.

Only promote settings to Badger-canonical after adding:

- `tastecode config export`
- `tastecode config import`
- pretty-print/edit command
- migration rollback command
- docs for users

## Phase 5: Cleanup and deprecation

Only after at least one release with successful dual-read migration:

1. Stop reading migrated SQLite `runtime_values` by default, behind an emergency fallback flag.
2. Keep old todo files untouched but no longer read them unless Badger is empty and fallback is enabled.
3. Stop writing MCP JSON status file entirely.
4. Add an optional cleanup command or doctor hint:
   - shows old files/tables that are no longer used
   - never deletes without explicit user confirmation
5. Document Badger store location and backup guidance.

## Rollback plan

During phases 1-3:

- Legacy source data remains in place.
- Badger writes do not delete old JSON files or SQLite rows.
- A feature flag can disable Badger-backed owners and restore legacy reads.

Suggested environment flags for development/emergency rollback:

```text
TASTECODE_BADGER_KV_DISABLE=1
TASTECODE_BADGER_KV_MIGRATION_DISABLE=1
```

If `TASTECODE_BADGER_KV_DISABLE=1`:

- Runtime values use SQLite.
- Todos use JSON files.
- MCP status uses JSON status file.

If only migration is disabled:

- Existing Badger values can still be read/written.
- Legacy sources are not imported automatically.

## Data compatibility rules

- Migration must be idempotent.
- Badger value wins over legacy value once present.
- Legacy source is never deleted by automatic migration.
- Workspace-scoped values must include workspace identity.
- User-global values must not accidentally merge across workspaces.
- Missing legacy source means empty store, not error.
- Corrupt legacy source should surface diagnostics where current behavior surfaces diagnostics; it should not poison Badger.

## Observability and diagnostics

Add `/doctor` or startup diagnostics later to report:

- Badger default path.
- Whether Badger opened successfully.
- Migration marker status by owner.
- Count of migrated runtime values, todo documents, MCP status snapshots.
- Legacy files still present.

Avoid logging every Badger operation.

## Suggested implementation order

1. `kvstore` hardening tests and workspace ID helper.
2. Runtime value adapter and migration.
3. Todo adapter and migration.
4. MCP status adapter and migration.
5. Optional settings cache experiment.
6. Cleanup/deprecation docs and flags.

## Acceptance criteria

- `go test ./internal/kvstore` passes.
- Runtime value tests pass with Badger enabled and with Badger disabled.
- Todo tests pass with Badger enabled, with env override, and from legacy JSON files.
- MCP status tests pass with Badger enabled and legacy JSON migration.
- `go test ./...` passes.
- Existing user data remains readable after upgrade.
- Deleting or disabling Badger before cleanup allows fallback to legacy data.
- No workspace-scoped data from one workspace appears in another workspace.

## Commands for final verification

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime ./internal/session ./internal/mcp ./internal/commands
cd /Users/dev/autobytaste/taste-code/go && go test ./...
```
