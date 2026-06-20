# Runtime/App KV Badger Completion Design

Date: 2026-05-31
Status: Approved design

## Summary

Complete the Badger migration for TasteCode runtime/app state that has simple key-value or small-document semantics. This pass is intentionally narrow: it finishes runtime/app KV persistence without moving tool-owned metadata, append-only logs, queue-like data, user-editable config, or full chat/session history.

The Badger KV store should become canonical for these runtime/app domains:

1. Runtime generic key-values.
2. Session todo JSON documents.
3. MCP status snapshots.
4. Optional WebUI pairing/auth ephemeral state, only when the values are short-lived restart-safe app state and not permanent credentials.

Legacy files and SQLite tables remain in place for rollback during this pass. Migration is idempotent and observable through storage status/doctor tooling.

## Goals

- Identify the remaining runtime/app key-value data that should be saved in Badger.
- Keep the migration focused on simple key-value and small JSON document data.
- Preserve compatibility with existing workspace data.
- Avoid deleting legacy storage in the first cutover.
- Provide clear diagnostics for migrated, pending, and failed domains.
- Keep workspace-scoped data isolated even when Badger storage is shared or user-global.

## Non-goals

- Move tool-owned metadata such as task-manager files, browser metadata, or agent manifests.
- Move full chat/session history as part of the generic KV pass; that belongs to the `session/persist` Badger repository work.
- Move UI errors, work ledgers, traces, or other ordered queue/log data.
- Make settings JSON canonical in Badger; settings remain user-editable JSON for now.
- Move knowledge graph persistence.
- Delete legacy files or SQLite tables during the initial migration.

## Data classification

### Move in this pass

#### Runtime generic key-values

Current owner: `go/internal/runtime/RuntimeSQLiteStore`.

Current shape: SQLite table keyed by `(scope, key)` with a string value.

Target: Badger KV.

Reason: This is already a key-value table and is the safest, clearest candidate.

#### Session todo JSON

Current owners include runtime todo handling and session todo path helpers.

Current shape: one JSON document per session, with a legacy workspace-level JSON file.

Target: Badger KV document per workspace/session.

Reason: Todo state is small, document-shaped runtime/app state and should survive restarts without relying on scattered JSON files.

#### MCP status snapshots

Current owner: `go/internal/mcp/status_store.go` and related runtime wiring.

Current shape: JSON status snapshot containing per-server status records and metadata.

Target: Badger KV, preferably one server status per key plus store metadata.

Reason: MCP status is small runtime/app state and benefits from per-server updates and centralized diagnostics.

#### Optional WebUI pairing/auth ephemeral state

Current owner: WebUI pairing/auth handlers.

Target: Badger KV with TTL, only for short-lived pairing codes or restart-safe tokens.

Reason: Pairing state is naturally TTL-based. It should be included only if persistence across process restart is desired and the data is not a long-lived secret or credential store.

### Do not move in this pass

- UI errors: ordered queue/drain semantics are not simple KV.
- Settings JSON: user-editable config should remain visible and editable as JSON until an export/sync story exists.
- Chat/session history: use the dedicated `session/persist` Badger repository path, not the generic runtime KV store.
- Work ledger and traces: append-only log/event data should stay file/log backed unless separately redesigned.
- Tool-owned metadata: excluded by scope, including task manager JSON, browser session metadata, and agent manifests.
- Knowledge graph stores: separate persistence model.

## Architecture

Keep `go/internal/kvstore.Store` as the low-level Badger primitive. Runtime and app code should not scatter raw Badger namespace/key strings across unrelated call sites. Each owner gets a narrow adapter that exposes the existing domain behavior and owns its namespace/key mapping.

Recommended adapters:

```text
runtime values adapter       -> runtime/workspace/<workspace-id>/values
session todo adapter         -> runtime/workspace/<workspace-id>/session-todos
MCP status adapter           -> runtime/workspace/<workspace-id>/mcp-status
WebUI pairing TTL adapter    -> runtime/workspace/<workspace-id>/webui-pairing
migration markers            -> migration
```

The workspace ID is the stable SHA-256 hex of the cleaned absolute workspace path. Do not embed raw filesystem paths in normal data keys. If diagnostics need path visibility, store workspace path metadata separately.

## Namespace and key scheme

### Runtime values

Namespace:

```text
runtime/workspace/<workspace-id>/values
```

Key:

```text
encoded-composite(scope, key)
```

The composite key must be reversible or collision-safe. Base64-url-encoding each part and joining with a delimiter is acceptable because the current `kvstore` helper already follows that pattern.

### Session todos

Namespace:

```text
runtime/workspace/<workspace-id>/session-todos
```

Key:

```text
encoded-composite(session-id)
```

For legacy workspace-level todos, use the logical session id `legacy-workspace`.

Value: existing todo JSON document format. The migration should not change todo item semantics.

### MCP status

Namespace:

```text
runtime/workspace/<workspace-id>/mcp-status
```

Keys:

```text
server/<encoded-server-name>
__store_meta__
```

Values: existing MCP status snapshot/server status JSON shapes, normalized into per-server records where possible.

### WebUI pairing/auth ephemeral state

Namespace:

```text
runtime/workspace/<workspace-id>/webui-pairing
```

Keys:

```text
code/<encoded-code-id>
token/<encoded-token-id>
```

Values: minimal pairing metadata. Use Badger TTL for expiry. Diagnostics must expose counts and expiry metadata only, not token contents.

## Migration flow

1. `storage_status` reports canonical Badger readiness and per-domain migration state.
2. `storage_doctor` detects legacy runtime/app KV data and missing migration markers.
3. `storage_doctor` with `action:"repair"` imports legacy data into Badger idempotently.
4. Normal reads prefer Badger once the domain is enabled.
5. During transition, reads may fall back to legacy data where safe.
6. Writes go to Badger as canonical storage once the domain is migrated/enabled.
7. Legacy source files and SQLite tables are retained for rollback.

Migration markers should be stored under the `migration` namespace and include:

- domain name,
- workspace ID,
- source path or source identifier,
- migration version,
- migrated timestamp,
- imported record count,
- checksum when cheap to compute.

Re-running migration must not duplicate data or change successful records unexpectedly.

## Data flow

At startup or first access, each adapter resolves the workspace root, computes the workspace ID, and uses the configured runtime Badger path. Reads query Badger first. If a value is missing and a legacy source exists, the adapter either performs a narrow lazy migration or reports the legacy source to `storage_doctor` for explicit repair.

Runtime values are addressed by `(scope, key)`. Session todos are addressed by workspace and logical session ID. MCP status is addressed by workspace and server name. Pairing/auth ephemeral state is addressed by workspace and pairing/token IDs with TTL.

## Error handling

Badger unavailability must not corrupt or delete legacy data. If Badger cannot be opened because of a lock or filesystem error, the affected domain should either fall back to legacy storage where safe or return a clear diagnostic when Badger is required.

A failure in one domain should not hide the status of other domains. Doctor/repair output should include per-domain errors and a top-level readiness result.

Sensitive values must not appear in diagnostic output. Pairing/auth diagnostics report status, counts, and expiry summaries only.

## Testing

Required tests:

- Runtime values migrate from SQLite and survive reopening Badger.
- Runtime value keys are workspace-isolated and collision-safe.
- Session todo JSON migrates from session-specific and legacy workspace paths.
- MCP status JSON migrates into per-server Badger records and preserves status fields.
- Repair mode is idempotent and reports stable counts on repeated runs.
- Badger lock/unavailable cases report diagnostics and preserve fallback/legacy data.
- Legacy data is not deleted by migration.
- Optional pairing/auth TTL records expire and never leak secrets in reports.

## Acceptance criteria

- The remaining runtime/app KV data to move is explicitly limited to runtime values, session todos, MCP status, and optional ephemeral pairing/auth state.
- `storage_status` and `storage_doctor` can show per-domain migration readiness.
- `storage_doctor action:"repair"` can safely import supported legacy sources into Badger.
- Running repair multiple times is safe.
- Tests cover successful migration, workspace isolation, unavailable Badger, and no legacy deletion.
- Out-of-scope stores remain untouched by this pass.
