# Badger Key-Value Data Migration Design

Date: 2026-05-30
Status: Ready for implementation planning

## Summary

Migrate TasteCode's simple key-value persistence to the new Badger-backed `go/internal/kvstore` package in controlled phases. The migration does not move every persistent data store blindly. It targets data that is semantically key-value: settings fragments, provider/auth metadata that is safe for this store, MCP status snapshots, todo state, runtime values, and other JSON documents currently stored as single files or `scope/key/value` rows.

Stores that need ordered append logs, relational queries, event history, or large analytical scans remain on their current backend until they receive a separate design. That means chat/session JSONL history, monitor event tables, gateway relational state, and knowledgegraph SQLite are not forced into Badger by this plan.

The final state is a user-global Badger database for user-scoped values plus explicit workspace/session prefixes for data that must remain scoped. Callers access it through small domain adapters instead of importing Badger directly.

## Goals

- Make Badger the default backend for simple key-value data in the Go codebase.
- Preserve compatibility with existing files and SQLite rows during rollout.
- Avoid data loss by using read-through migration and source backups rather than destructive conversion.
- Keep domain packages independent from Badger internals.
- Provide a clear inventory of what migrates now, what migrates later, and what must not migrate.
- Add tests that prove migration, fallback, idempotency, and rollback behavior.

## Non-goals

- Do not migrate append-only chat/session JSONL files in this phase.
- Do not migrate monitor events or gateway/knowledgegraph relational databases in this phase.
- Do not store API secrets in Badger unless the source already stores them unencrypted and the migration preserves existing security posture. A future encrypted secrets store can revisit this.
- Do not add user-facing database management UI in this phase.
- Do not require users to run a manual migration before TasteCode starts.

## Current persistence inventory

### Existing Badger package

`go/internal/kvstore` already provides a namespaced byte/string/JSON API backed by Badger at:

```text
<UserConfigDir>/tastecode/badger-kv
```

The package is intentionally small and currently has no runtime callers. It should remain the only package that imports `github.com/dgraph-io/badger/v4`.

### Migrate in this plan

1. **Runtime key-value rows**
   - Current source: `go/internal/runtime/sqlite_store.go`, table `runtime_values(scope, key, value, updated_at)` in workspace `.tastecode/runtime.sqlite`.
   - Badger target: namespace `runtime.values`; key `workspace/<workspace-id>/scope/<scope>/key/<key>`.
   - Reason: already a key-value table.

2. **MCP status snapshots**
   - Current source: `go/internal/mcp/status_store.go`, JSON document with server snapshots.
   - Badger target: namespace `mcp.status`; key `workspace/<workspace-id>/server/<server-name>` for each server snapshot and key `workspace/<workspace-id>/servers` for the sorted server-name index.
   - Reason: snapshots are keyed by server name and can be migrated without losing structure.

3. **Todo state documents**
   - Current source: `go/internal/session/todo_store.go`, per-session JSON files under `.tastecode/todos/<session>/tastecode-todos.json` with legacy workspace fallback `.tastecode-todos.json`.
   - Badger target: namespace `session.todos`; key `workspace/<workspace-id>/session/<session-id>`.
   - Reason: one JSON document per session is a natural key-value item.

4. **User settings document reads**
   - Current source: `go/internal/config/settings_service.go`, user settings at `<configHome>/settings.json` and workspace overrides at `<workspace>/.tastecode/settings.json`.
   - Badger target for user-global settings: namespace `config.user`; key `settings`.
   - Workspace overrides remain file-backed for repo-local shareability in this migration.
   - Reason: user settings are global key-value JSON; workspace settings are intentionally project-local files.

5. **Provider/OAuth metadata security review only**
   - Current examples include OAuth token files such as `oauth_anthropic.json` under the TasteCode config directory.
   - Badger target after approval in a separate security design: namespace `provider.oauth.security-inventory`; key `<provider>/metadata`.
   - Constraint: this migration inventories provider/OAuth files but does not move credentials. Moving credentials requires a separate security design because it changes recovery, backup, and deletion behavior.

### Do not migrate in this plan

1. **Chat/session JSONL history**
   - Current source: `go/internal/session/store.go`, `go/internal/webui/chat_history_store.go`, and session persistence repositories.
   - Reason: ordered append/read behavior and history parsing are not simple key-value operations.

2. **Runtime UI errors table**
   - Current source: `go/internal/runtime/sqlite_store.go`, table `ui_errors`.
   - Reason: uses ordered drain/list behavior with generated IDs. It can move later to an event-log design, not this key-value migration.

3. **Monitor runtime/event SQLite**
   - Current source: `go/internal/monitor/store.go`.
   - Reason: event filtering, metrics aggregation, counts, durations, and token totals rely on relational queries.

4. **Gateway and knowledgegraph SQLite stores**
   - Current sources: `go/internal/gateway/sqlite_store.go`, `go/internal/knowledgegraph/sqlite_store.go`.
   - Reason: relational/project/graph data is not key-value data.

## Recommended approach: read-through adapter migration

Option B is a read-through migration with domain adapters.

Each migrating subsystem gets an adapter that implements its existing package-level behavior while using Badger as primary storage. On read, the adapter checks Badger first. If the key is missing, it reads the legacy source, writes the value to Badger, and returns the legacy value. On write, it writes Badger first and optionally writes the legacy source during a compatibility window. Once the migration is stable, compatibility writes can be disabled.

This approach is recommended because it avoids a hard one-time migration step, works for users who skip versions, and lets each subsystem migrate independently.

## Architecture

### Core package responsibilities

`go/internal/kvstore` remains the low-level primitive. Add one generic capability needed by multiple adapters:

- `Count(namespace string) (int, error)` for diagnostics and migration tests.

Do not add backup/export APIs in this migration. Remove the current in-memory TTL expiration map and rely on Badger's native TTL behavior so expiry semantics survive process restarts.

No domain-specific namespaces, key formats, or migration logic belongs in `kvstore`.

### New migration/adapters package

Create small adapters near their owning domains rather than one giant migration package:

- `go/internal/runtime/runtime_kv_store.go`
- `go/internal/mcp/status_kv_store.go`
- `go/internal/session/todo_kv_store.go`
- `go/internal/config/user_settings_kv_store.go`

Each adapter owns:

- namespace constants,
- key construction,
- legacy read path,
- optional legacy write path,
- migration marker keys,
- tests for its data shape.

Adapters receive a `*kvstore.Store` or a tiny domain interface in constructors. Domain packages do not import Badger.

### Workspace identity

Because the Badger database is user-global, workspace-scoped data must include a stable workspace identity in the key. Use a normalized absolute workspace root hash, not the raw path.

Key format example:

```text
workspace/<sha256(abs-clean-workspace-root)>/session/<session-id>
```

The raw workspace path may be stored inside the JSON payload when useful for diagnostics, but it should not be part of the Badger key. This avoids long keys, separators, and accidental path disclosure through keys.

### Namespace conventions

Use explicit namespaces and versioned payloads:

```text
runtime.values
mcp.status
session.todos
config.user
provider.oauth.security-inventory
migration.markers
```

JSON payloads that are not already versioned should be wrapped:

```json
{
  "version": 1,
  "migratedAt": "2026-05-30T00:00:00Z",
  "source": "legacy-file-or-sqlite",
  "value": {}
}
```

For simple string runtime values, the adapter can store the string directly and keep migration metadata in `migration.markers`.

## Data flow

### Reads

1. Build namespace and key from domain inputs.
2. Read from Badger.
3. If found, decode and return.
4. If missing, read from the legacy file or SQLite source.
5. If legacy value exists, write it to Badger and record a migration marker.
6. Return the value.

Legacy read failures are handled as follows:

- not found: return normal empty/missing result,
- parse failure: return the parse error and do not write Badger,
- SQLite/file IO failure: return wrapped error and do not write Badger.

### Writes

During the compatibility window:

1. Validate and encode value.
2. Write Badger.
3. Write legacy source if compatibility writes are enabled.
4. If legacy write fails after Badger succeeds, return a partial-write error that includes enough context for logs. Do not roll back Badger unless the domain already requires all-or-nothing semantics.

After compatibility writes are disabled:

1. Write Badger only.
2. Keep legacy read-through for at least one release so old data can still be discovered.

### Deletion

Deletes write a tombstone marker during compatibility. This avoids resurrecting deleted legacy data during later read-through.

Example marker key:

```text
migration.markers: deleted/<namespace>/<domain-key-hash>
```

Read-through must check the tombstone before reading legacy storage.

## Rollout phases

### Phase 0: harden `kvstore`

- Run and stabilize `go test ./internal/kvstore`.
- Remove the in-memory TTL expiration map from production code and rely on Badger native expiry.
- Keep TTL tests deterministic by using Badger-supported expiry behavior and polling with bounded timeouts.
- Add package docs that state it is the only Badger import boundary.

### Phase 1: inventory and feature flags

- Add a small migration config with defaults:
  - Badger enabled for adapters: true.
  - Legacy compatibility writes: true initially.
  - Legacy read-through: true initially.
- Add logging/diagnostics counters for read hits, legacy fallbacks, migrations, and failures.
- Add tests that legacy storage remains untouched until an adapter is explicitly used.

### Phase 2: runtime key-value migration

- Implement a Badger-backed replacement for `RuntimeSQLiteStore` value operations only: `PutValue`, `GetValue`, and `DeleteValue`.
- Keep `ui_errors` on SQLite.
- If keeping one public type is cleaner, split runtime storage internally into `RuntimeValueStore` and `RuntimeUIErrorStore`.
- Add read-through from `runtime_values` rows.
- Add tests for existing rows migrating to Badger and for deletes not resurrecting old SQLite rows.

### Phase 3: MCP status migration

- Replace `loadMcpStatusStore` and `saveMcpStatusStore` internals with Badger-backed operations while preserving function behavior.
- Read old JSON file on miss and populate per-server keys.
- Keep writing the old JSON file during the compatibility window.
- Add malformed JSON tests to ensure Badger is not populated from bad data.

### Phase 4: todo state migration

- Add a `TodoStateStore` abstraction so callers stop depending on raw paths from `TodoStorePath`.
- Implement Badger-backed per-session todo documents.
- Read legacy session JSON file and legacy workspace `.tastecode-todos.json` on miss.
- Write tombstones on delete/clear so old files do not resurrect todos.
- Preserve `TASTECODE_TODO_STORE` as an override for tests and explicit integrations until those tests are migrated.

### Phase 5: user settings migration

- Add Badger-backed user settings for `SettingsService.LoadUserSettings` while keeping workspace overrides file-backed.
- Preserve the existing settings JSON file during compatibility writes so users can inspect and recover settings manually.
- Do not migrate project `.tastecode/settings.json` because it belongs with the workspace.

### Phase 6: provider/OAuth metadata security inventory

- Inventory token and provider metadata files.
- Do not migrate provider/OAuth credentials in this plan.
- Record which files are credentials, which are non-secret metadata, and which package owns each item.
- Leave credential movement for a separate encrypted secret-store design.

### Phase 7: disable compatibility writes and clean up

- After at least one stable release with read-through migration, disable legacy writes by default.
- Keep legacy read-through for one additional release.
- Add an internal cleanup command or maintenance function only after telemetry/tests show migration is stable.
- Remove legacy code paths only after users have had a safe upgrade window.

## Error handling and compatibility

- Badger open failure should not corrupt legacy data. Adapters may fall back to legacy read-only behavior only when the domain can tolerate degraded persistence.
- Migration writes must be idempotent. Re-reading the same legacy source should produce the same Badger value.
- Parse errors in legacy files should be reported and should not overwrite existing valid Badger values.
- Deletes must use tombstones to prevent legacy resurrection.
- Workspace hash/key construction must be deterministic and covered by tests.
- Badger key format remains private to each adapter; exported APIs keep existing domain names.

## Testing plan

### Unit tests

- `kvstore`: round trips, namespace isolation, TTL, close behavior, list/delete namespace.
- Runtime adapter: Badger hit, SQLite fallback, read-through write, delete tombstone, UI errors still SQLite.
- MCP adapter: JSON fallback, per-server key migration, malformed JSON handling, compatibility write.
- Todo adapter: per-session migration, legacy workspace fallback, environment override preservation, delete tombstone.
- Settings adapter: user settings migration, workspace override remains file-backed, malformed settings document handling.
- Workspace key helper: stable hashes for equivalent paths and different hashes for different paths.

### Integration tests

- Start with only legacy files/SQLite present, run normal load operations, verify Badger receives equivalent data.
- Restart with legacy files removed, verify Badger data is sufficient.
- Simulate Badger unavailable and verify clear errors or documented fallback behavior.
- Run mixed-version compatibility tests where legacy writes are enabled.

### Verification commands

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime ./internal/mcp ./internal/session ./internal/config
cd /Users/dev/autobytaste/taste-code/go && go test ./...
```

## Risks and mitigations

- **Data loss during migration:** use read-through migration, compatibility writes, and no destructive cleanup in early phases.
- **Global Badger key collisions:** require namespaces and hashed workspace prefixes.
- **Credential handling regression:** do not migrate provider/OAuth credentials in this plan; record only an inventory and require a separate encrypted secret-store design.
- **Badger single-process locking surprises:** document that one process owns the user-global Badger DB; add clear errors when open fails.
- **Legacy data resurrection after delete:** write tombstones and check them before fallback reads.
- **Over-migrating relational data:** explicitly keep relational/event stores on SQLite until separate designs exist.
- **Silent adapter drift:** add tests that compare legacy and Badger behavior for each migrated domain.

## Definition of done

- All simple key-value data identified in this spec has Badger-backed adapters.
- Legacy read-through works for users with existing files and SQLite rows.
- Compatibility write behavior is configurable and covered by tests.
- Non-key-value stores are documented as intentionally out of scope.
- Full Go test suite passes or known unrelated failures are documented.
- A follow-up cleanup plan exists before removing legacy storage paths.
