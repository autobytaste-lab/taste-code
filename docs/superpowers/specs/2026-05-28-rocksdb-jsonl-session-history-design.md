# RocksDB + JSONL Chat History Persistence Design

## Goal

Add a RocksDB-backed conversation history store while preserving the current `.jsonl` session files as a durable compatibility mirror. Existing sessions must migrate safely into RocksDB without losing the ability to load, inspect, export, restore, or recover from JSONL.

The user-facing result:

- Existing `.tastecode/sessions/**/*.jsonl` history continues to exist and stays readable.
- New and resumed chats can be saved into RocksDB for faster indexed history access.
- The Web UI and TUI still use logical session IDs, not storage paths.
- Migration is idempotent and resumable.
- JSONL remains the safety net until RocksDB parity is verified.

## Current Fit

The repo already has the right persistence boundary:

- `go/internal/session/persist.Repository` is the backend-neutral contract.
- `go/internal/session/persist/jsonl` wraps the current JSONL `SessionStore`.
- `go/internal/session/persist/sqlite` and `postgres` prove that non-file backends can support the same runtime and Web UI flows.
- `go/internal/session/persist/configured.Resolver` selects the configured backend and already imports JSONL into non-JSONL stores.
- `/api/chat-history`, `/api/sessions`, runtime turn persistence, and slash session commands already work through `persist.Repository`.

RocksDB should therefore be another repository adapter, plus a mirror wrapper for keeping JSONL writes alive.

## Non-Goals

- Do not remove JSONL persistence.
- Do not change the JSONL file format.
- Do not make RocksDB the only recovery format.
- Do not require a one-shot destructive migration.
- Do not change chat IDs, rotation canonicalization, or archive semantics.

## Package Layout

```text
go/internal/session/persist/rocksdb/
  repository.go          # persist.Repository implementation
  schema.go              # key layout and schema version
  import.go              # JSONL import and source tracking
  mirror.go              # optional local helpers if not placed in persist/
  repository_test.go

go/internal/session/persist/mirror/
  repository.go          # dual-write decorator shared by RocksDB or future stores
  repository_test.go
```

`persist/mirror.Repository` should wrap:

- `Primary`: RocksDB repository.
- `Mirror`: JSONL repository.
- `ReadFallback`: JSONL fallback enabled during migration and early rollout.
- `StrictMirror`: optional development/test mode that fails writes if JSONL mirroring fails.

Production should default to non-strict JSONL mirror writes so a transient JSONL mirror error is reported but does not corrupt the primary RocksDB commit.

## Configuration

Extend `sessionPersistence`:

```json
{
  "sessionPersistence": {
    "backend": "rocksdb",
    "rocksdbPath": ".tastecode/sessions.rocksdb",
    "jsonlMirror": true,
    "jsonlReadFallback": true,
    "migrationMode": "shadow"
  }
}
```

Recommended modes:

| Mode | Reads | Writes | Use |
| --- | --- | --- | --- |
| `jsonl` | JSONL | JSONL | Current default |
| `rocksdb-shadow` | JSONL | JSONL + best-effort RocksDB import/check | Zero-risk warmup |
| `rocksdb-dual` | RocksDB, fallback JSONL | RocksDB + JSONL mirror | Main migration mode |
| `rocksdb` | RocksDB, optional fallback JSONL | RocksDB + JSONL mirror | Final local default |

Even in `rocksdb`, `jsonlMirror` should remain enabled by default unless the user explicitly turns it off.

## RocksDB Key Model

RocksDB is a sorted key-value store, so use explicit prefixes and stable binary-safe separators.

```text
schema/version                                      -> uint32 json/binary
workspace/<workspaceHash>/root                      -> workspace root string

session/<workspaceHash>/<sessionID>/meta            -> session metadata JSON
session/<workspaceHash>/<sessionID>/message/<ord>   -> types.ConversationMessage JSON
session/<workspaceHash>/<sessionID>/prompt/<ord>    -> SessionPromptEntry JSON

index/updated/<workspaceHash>/<reverseUpdated>/<id> -> empty
index/title/<workspaceHash>/<normalizedTitle>/<id>  -> empty, optional

source/<workspaceHash>/<sessionID>/<sourceHash>     -> source metadata JSON
archive/<workspaceHash>/<sessionID>                 -> archived timestamp
```

Use fixed-width ordinals, for example `%020d`, so lexicographic iteration preserves message order.

`session meta` should include:

- `session_id`
- `workspace_root`
- `created_at_ms`
- `updated_at_ms`
- `title`
- `model`
- `compaction_json`
- `fork_json`
- `AutoByTaste_json`
- `message_count`
- `prompt_count`
- `status`
- `archived_at_ms`
- `snapshot_generation`

For `SaveSnapshot`, avoid unsafe partial replacement by writing a new `snapshot_generation` in one batch and deleting/replacing rows for the previous generation. If RocksDB delete range is available in the selected binding, use it for old message and prompt ranges after the new generation is committed. If delete range is not available, include generation in the message/prompt keys and compact old generations later.

## Repository Semantics

The RocksDB adapter must satisfy `persist.Repository` exactly:

- `Create`: create empty session metadata and return a RocksDB handle.
- `Load`: load metadata, ordered messages, prompt history, and optional metadata into `session.Session`.
- `List`: use `index/updated` instead of scanning all sessions.
- `SaveSnapshot`: atomic write batch for session metadata, message rows, prompt rows, and indexes.
- `AppendMessage`: atomic write batch for one new message, count, updated timestamp, and indexes.
- `AppendPrompt`: atomic write batch for one prompt entry and updated timestamp.
- `Fork`: load source, fork domain object, save new snapshot.
- `Archive`: mark archived and remove active updated index entry.
- `Delete`: remove metadata, messages, prompts, source rows, archive marker, and indexes.
- `Prune`: list by updated index, delete older sessions outside keep set.

Every operation remains workspace-scoped.

## JSONL Mirror Behavior

`persist/mirror.Repository` should apply writes in this order:

1. Write primary RocksDB.
2. Write JSONL mirror using the same logical session ID.
3. Return success if RocksDB succeeded and JSONL succeeded, or if RocksDB succeeded and JSONL failed in non-strict mode.
4. Record mirror errors in logs/status so the UI can show degraded safety.

Reads in migration modes:

1. Try RocksDB.
2. If not found or unreadable and `jsonlReadFallback` is enabled, load JSONL.
3. If JSONL fallback succeeds, schedule or perform repair import into RocksDB.

`List` during migration should merge summaries from both repositories by canonical session ID:

- Prefer RocksDB when present and at least as new as JSONL.
- Prefer JSONL if RocksDB is missing, corrupt, or older.
- Return one row per logical chat.

This preserves the current rotated-family dedupe behavior.

## Safe Migration Flow

### Phase 1: Shadow import

When `rocksdb-shadow` is enabled:

1. Open JSONL repository as canonical.
2. Open RocksDB repository.
3. Import JSONL sessions into RocksDB idempotently.
4. Keep normal runtime reads and writes on JSONL.
5. Compare counts and selected checksums in the status endpoint.

No user data depends on RocksDB in this phase.

### Phase 2: Dual write

When `rocksdb-dual` is enabled:

1. Startup imports JSONL into RocksDB.
2. Runtime uses mirror repository with RocksDB primary and JSONL mirror.
3. Loads prefer RocksDB and fallback to JSONL.
4. If fallback happens, repair RocksDB from JSONL.

This is the main safe migration mode.

### Phase 3: RocksDB primary with JSONL mirror

When migration parity is healthy:

1. Runtime reads RocksDB by default.
2. Runtime still writes JSONL mirror.
3. JSONL remains exportable and restorable.
4. Users can switch back to `jsonl` without data loss by running restore/export from RocksDB into JSONL first, or by relying on the live mirror.

### Never delete JSONL automatically

Migration should never remove existing JSONL history. Cleanup can be a separate explicit command after backup/export, but it should not be part of enabling RocksDB.

## Migration Idempotency

Add source tracking records in RocksDB:

```json
{
  "workspaceRoot": "/repo",
  "sessionID": "session-123",
  "backend": "jsonl",
  "uri": "/repo/.tastecode/sessions/<hash>/session-123.jsonl",
  "modifiedEpochMS": 1770000000000,
  "contentHash": "sha256:...",
  "rotated": false,
  "importedAtMS": 1770000001000
}
```

Import skips a source when the recorded `modifiedEpochMS` and `contentHash` match. If the JSONL file changed, re-import and replace the RocksDB snapshot for that session only.

For rotated JSONL families, import through the JSONL repository `Load` path so merged family semantics stay centralized.

## API and CLI Additions

Extend `tastecode session`:

```bash
tastecode session status
tastecode session migrate-jsonl-to-rocksdb --rocksdb-path .tastecode/sessions.rocksdb
tastecode session restore-rocksdb-to-jsonl --rocksdb-path .tastecode/sessions.rocksdb
tastecode session sources <session-id>
```

Extend `/api/session-persistence`:

- Include `rocksdbPath`, `rocksdbSessions`, `rocksdbError`.
- Add actions:
  - `migrate-jsonl-to-rocksdb`
  - `restore-rocksdb-to-jsonl`
  - `verify-rocksdb-jsonl`

Verification response should include:

- JSONL session count.
- RocksDB session count.
- imported/skipped/error counts.
- newest mismatch examples, capped to a small number.
- mirror health status.

## Dependency Strategy

Hide the actual RocksDB binding behind a tiny local storage interface inside `persist/rocksdb`. This limits cgo and packaging blast radius.

If the selected RocksDB binding requires native libraries, gate it behind build tags and make unsupported builds return a clear configuration error:

```text
rocksdb session persistence is not available in this build
```

The repository interface and mirror code should compile without RocksDB-specific native dependencies.

## Failure Handling

| Failure | Behavior |
| --- | --- |
| RocksDB open fails in shadow mode | Continue JSONL, report RocksDB error |
| RocksDB open fails in rocksdb-dual/rocksdb mode | Fail startup unless fallback mode is explicitly configured |
| RocksDB write succeeds, JSONL mirror write fails | Return success in non-strict mode, record mirror degraded |
| RocksDB write fails | Return error; do not write JSONL as if the turn succeeded |
| RocksDB load misses session | Fallback to JSONL if enabled, then repair RocksDB |
| Import sees corrupt JSONL | Skip that session/family and report count, preserving current JSONL behavior |
| Verification mismatch | Keep fallback enabled and surface status; do not delete either copy |

## Testing

Backend tests:

- Repository contract tests for RocksDB matching JSONL/SQLite behavior.
- Create, load, list, append message, append prompt, snapshot, fork, archive, delete, prune.
- Workspace isolation.
- Concurrent append within one process.
- JSONL import idempotency.
- Rotated JSONL family import produces one RocksDB session.
- Corrupt JSONL source is skipped without blocking valid sessions.
- Mirror repository dual-write success.
- Mirror degraded behavior when JSONL write fails.
- Read fallback from JSONL repairs RocksDB.
- Restore RocksDB to JSONL preserves messages, prompt history, compaction, fork, AutoByTaste, title, and model.

Web/API tests:

- `/api/chat-history` lists RocksDB-backed sessions.
- `/api/chat-history/{id}` loads RocksDB-backed conversation.
- `/api/sessions` reports backend `rocksdb`.
- `/api/session-persistence` reports JSONL and RocksDB counts.
- Migration action imports JSONL into RocksDB.
- Restore action writes RocksDB sessions back to JSONL.

Manual verification:

1. Start with existing JSONL sessions.
2. Run shadow migration and confirm JSONL remains canonical.
3. Switch to dual mode and send new messages.
4. Confirm RocksDB and JSONL both contain the new session.
5. Temporarily disable RocksDB or move the DB path and confirm JSONL fallback/restore works.
6. Archive a chat and confirm history shows one logical row per session family.

## Acceptance Criteria

- Existing JSONL sessions load before and after enabling RocksDB.
- RocksDB can become the primary chat history backend through `persist.Repository`.
- JSONL files continue to be written for new sessions by default.
- Migration is idempotent, resumable, and non-destructive.
- Read fallback can recover from missing RocksDB data by loading JSONL.
- Restore from RocksDB to JSONL works.
- `/api/chat-history` and `/api/sessions` do not need RocksDB-specific UI logic.
- Users can switch back to `jsonl` without losing conversations created during RocksDB mode.
