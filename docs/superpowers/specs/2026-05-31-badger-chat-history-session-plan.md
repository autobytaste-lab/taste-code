# Plan: Migrate Chat History Session Load/Save to Badger

Date: 2026-05-31
Status: Draft implementation plan
Related:
- `docs/AutoByTaste/specs/2026-05-30-badger-kv-data-migration-plan.md`
- `docs/AutoByTaste/specs/2026-05-30-badger-user-global-kvstore-design.md`

## Summary

Move TasteCode chat history/session persistence from the current `session/persist` backends toward Badger so all interactive chat history can be loaded from and saved to Badger by default.

This is a different migration from the runtime key-value Badger migration. Chat history is not simple key-value data: it contains ordered messages, prompt history, session metadata, fork metadata, summaries, archive/delete semantics, and compatibility with existing JSONL/SQLite/Postgres stores. The safest path is to add a first-class Badger implementation of `session/persist.Repository`, migrate existing JSONL/SQLite sessions into it, then switch the default configured backend to `badger` after compatibility and recovery tools exist.

Recommended strategy:

1. Add `persist.BackendBadger` and `go/internal/session/persist/badger`.
2. Store session metadata and ordered messages in Badger using explicit key prefixes.
3. Add import/migration from existing JSONL and SQLite session stores.
4. Wire `configured.Resolver` to open the Badger repository.
5. Make runtime chat save/load/list/fork/archive/delete work through the Badger repository.
6. Keep JSONL/SQLite export/restore commands for rollback.
7. After acceptance, make Badger the default session persistence backend.

## Goals

- All interactive chat session creation, load, list, save, append, fork, archive, delete, and prune operations should work with Badger.
- Chat history must survive process restart.
- Existing JSONL session files and SQLite session databases must be imported without data loss.
- Session message order must be stable and deterministic.
- Existing app/runtime code should continue to depend on `persist.Repository`, not Badger directly.
- Badger should become the default local session backend after migration is proven.

## Non-goals

- Remove JSONL/SQLite/Postgres backends immediately.
- Change provider message formats or `types.ConversationMessage` semantics.
- Move gateway, knowledge graph, UI error queues, or unrelated runtime state as part of this plan.
- Require users to manually delete old session files/databases.

## Current state

Current session repository interface:

```go
type Repository interface {
    Create(ctx context.Context, req CreateSessionRequest) (LoadedSession, error)
    Load(ctx context.Context, ref SessionRef) (LoadedSession, error)
    List(ctx context.Context, query ListSessionsQuery) ([]SessionSummary, error)
    SaveSnapshot(ctx context.Context, handle SessionHandle, sess *session.Session) error
    AppendMessage(ctx context.Context, handle SessionHandle, msg types.ConversationMessage) error
    AppendPrompt(ctx context.Context, handle SessionHandle, entry session.SessionPromptEntry) error
    Fork(ctx context.Context, handle SessionHandle, req ForkSessionRequest) (LoadedSession, error)
    Archive(ctx context.Context, handle SessionHandle) error
    Delete(ctx context.Context, handle SessionHandle) error
    Prune(ctx context.Context, query PruneSessionsQuery) error
}
```

Current backends:

- `jsonl`
- `sqlite`
- `postgres`

Current local interactive startup path:

- `tastecodeapp.newReplSessionSetup`
- `configured.NewResolver(cfg.FeatureConfig.SessionPersistence, cwd)`
- `resolver.Repository(ctx, cwd)`
- `repo.Create(...)`
- Runtime receives `runtime.WithSessionRepository(repo, handle)`
- Runtime saves via `AppendMessage` and `SaveSnapshot`

So the correct implementation point is a new repository backend, not direct Badger calls inside `ConversationRuntime`.

## Target architecture

Add:

```text
go/internal/session/persist/badger/repository.go
go/internal/session/persist/badger/repository_test.go
go/internal/session/persist/badger/migration.go
go/internal/session/persist/badger/migration_test.go
```

Add constant:

```go
const BackendBadger = "badger"
```

Wire it into:

```text
go/internal/session/persist/repository.go
go/internal/session/persist/configured/resolver.go
go/internal/config/types.go or related session persistence config defaults
```

The app/runtime should keep using `persist.Repository` unchanged.

## Badger storage model

Badger is ordered by byte key, so use lexicographic prefixes that make list/load efficient.

Because the Badger database is user-global, all workspace-scoped records must include a stable workspace ID.

Workspace ID:

```text
workspaceID = sha256(cleanAbsoluteWorkspaceRoot)
```

Store workspace path metadata separately for diagnostics.

### Key prefixes

Use byte keys with versioned prefixes:

```text
session/v1/workspace/<workspace-id>/meta/<session-id>
session/v1/workspace/<workspace-id>/message/<session-id>/<ordinal-20-digit>
session/v1/workspace/<workspace-id>/prompt/<session-id>/<ordinal-20-digit>
session/v1/workspace/<workspace-id>/summary/updated/<reverse-updated-ms>/<session-id>
session/v1/workspace/<workspace-id>/summary/id/<session-id>
session/v1/workspace/<workspace-id>/source/<session-id>/<source-hash>
session/v1/workspace/<workspace-id>/migration/<source-backend>/<source-hash>
session/v1/workspace/<workspace-id>/workspace-path
```

Why both `meta` and `summary` keys:

- `meta` is canonical full session metadata.
- `summary/updated/...` supports efficient list by newest first without scanning all message records.
- `summary/id/...` allows summary lookup/update/delete by session ID.

### Values

#### Metadata value

```go
type badgerSessionMeta struct {
    Version       uint32                    `json:"version"`
    SessionID     string                    `json:"session_id"`
    WorkspaceRoot string                    `json:"workspace_root"`
    CreatedAtMS   uint64                    `json:"created_at_ms"`
    UpdatedAtMS   uint64                    `json:"updated_at_ms"`
    Title         string                    `json:"title,omitempty"`
    Model         string                    `json:"model,omitempty"`
    Compaction    *session.SessionCompaction `json:"compaction,omitempty"`
    ForkInfo      *session.SessionFork       `json:"fork,omitempty"`
    AutoByTaste    *session.AutoByTastetate   `json:"AutoByTaste,omitempty"`
    Status        string                    `json:"status"` // saved|archived
    ArchivedAtMS  uint64                    `json:"archived_at_ms,omitempty"`
    MessageCount  int                       `json:"message_count"`
    PromptCount   int                       `json:"prompt_count"`
}
```

#### Message value

Store each `types.ConversationMessage` as JSON:

```go
type badgerMessageRecord struct {
    Ordinal     int                       `json:"ordinal"`
    CreatedAtMS uint64                    `json:"created_at_ms,omitempty"`
    Message     types.ConversationMessage `json:"message"`
}
```

#### Prompt value

Store each `session.SessionPromptEntry` as JSON:

```go
type badgerPromptRecord struct {
    Ordinal int                         `json:"ordinal"`
    Entry   session.SessionPromptEntry  `json:"entry"`
}
```

#### Summary value

Use existing `persist.SessionSummary` JSON with enough fields to render chat history lists without loading all messages.

## Atomicity model

Badger transactions should keep session updates atomic per operation.

Required operations:

- `Create`: one write transaction for meta + summary indexes.
- `AppendMessage`: one write transaction for message key + meta count/update + summary index update.
- `AppendPrompt`: one write transaction for prompt key + meta prompt count/update.
- `SaveSnapshot`: one write transaction that rewrites canonical meta, all message keys, all prompt keys, and summary indexes.
- `Fork`: load parent in read transaction, create child in write transaction.
- `Archive`: update meta status and summary active/archive fields.
- `Delete`: delete meta, messages, prompts, summaries, sources.
- `Prune`: list summaries, then delete oldest sessions except keep set.

For `SaveSnapshot`, avoid leaving orphaned old messages after a shorter snapshot:

1. Read current `MessageCount` and `PromptCount`.
2. Write new meta.
3. Write all new message/prompt records.
4. Delete old message keys above new count.
5. Delete old prompt keys above new count.
6. Replace summary indexes.

## Repository API behavior

### Create

- Create `session.New().WithWorkspaceRoot(workspaceRoot)`.
- Apply requested `SessionID`, `Title`, and `Model`.
- Save empty snapshot.
- Return `persist.LoadedSession` with handle:

```go
persist.SessionHandle{
    ID:            sess.SessionID,
    WorkspaceRoot: workspaceRoot,
    Backend:       persist.BackendBadger,
    URI:           badgerPath,
    Metadata: map[string]string{
        "workspace_id": workspaceID,
    },
}
```

### Load

Support:

- explicit `ID`
- alias `latest`, `last`, `recent`

Do not support arbitrary explicit file URI for Badger session refs. URI loading should remain JSONL-specific.

Load flow:

1. Resolve alias to latest active session ID using `summary/updated` index.
2. Read meta.
3. If archived and `Load` does not support archived refs, return not found.
4. Read messages by prefix in ordinal order.
5. Read prompt history by prefix in ordinal order.
6. Repair malformed messages with `session.RepairMalformedMessages`.
7. Return loaded session + handle.

### List

Use summary index, not message scans.

- Filter by workspace ID.
- By default exclude archived sessions.
- Respect active session ID.
- Respect `Limit`.
- Return newest first.

### AppendMessage

Use existing runtime path. This is critical because `ConversationRuntime.pushSessionMessage` already calls `repo.AppendMessage(...)` when a repository is present.

Implementation:

1. Load meta.
2. ordinal = `meta.MessageCount`.
3. Write message key.
4. Increment count.
5. Update `UpdatedAtMS`.
6. Update summaries.

Important: message appends must not require loading the full session.

### SaveSnapshot

Use for compaction, repair, title/model updates, or full state rewrites.

Implementation should fully replace the canonical session record.

### Fork

1. Load parent session.
2. Create child with `sess.Fork(branchName)`.
3. Save child snapshot.
4. Return child handle.

### Archive/Delete/Prune

Must match existing SQLite repository behavior so UI commands keep working.

## Migration plan

### Phase 0: Tests first

Add repository contract tests for Badger using the existing `session/persist/repository_contract_test.go` pattern.

Required tests:

- Create + Load round trip.
- SaveSnapshot persists metadata/messages/prompts.
- AppendMessage preserves order across reopen.
- AppendPrompt preserves prompt history.
- List returns newest first and excludes archived by default.
- Load latest alias works.
- Fork preserves parent metadata and messages.
- Archive hides session from default list/load.
- Delete removes all keys for the session.
- Prune deletes old sessions but keeps requested IDs.
- Reopen Badger database and load existing session.
- Corrupt/missing meta returns useful errors.

Verification:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/session/persist/...
```

### Phase 1: Add Badger repository backend

Tasks:

1. Add `persist.BackendBadger`.
2. Implement `badger.Open(path, workspaceRoot string) (*Repository, error)`.
3. Implement key helpers and JSON encoding helpers.
4. Implement all `persist.Repository` methods.
5. Ensure one process opens the Badger DB once through resolver caching.
6. Add `Close()` and make resolver close it.

Path recommendation:

```text
<user-config-dir>/tastecode/badger-kv
```

or, if session data should be separated from generic runtime KV:

```text
<user-config-dir>/tastecode/badger-sessions
```

Recommendation: use a separate Badger DB for sessions at first:

```text
<user-config-dir>/tastecode/badger-sessions
```

Rationale: chat history can become large and has different backup/compaction characteristics than small runtime KV data.

### Phase 2: Wire resolver and config

Add config support:

```json
{
  "sessionPersistence": {
    "backend": "badger",
    "badgerPath": "... optional ..."
  }
}
```

Update `configured.Resolver.Repository`:

```go
switch r.Backend() {
case persist.BackendJSONL:
    return r.jsonlRepository(workspaceRoot)
case persist.BackendSQLite:
    return r.sqliteRepository(ctx, workspaceRoot)
case persist.BackendPostgres:
    return r.postgresRepository(ctx, workspaceRoot)
case persist.BackendBadger:
    return r.badgerRepository(ctx, workspaceRoot)
}
```

Do not make Badger default yet. First allow opt-in with config/env.

### Phase 3: Import from JSONL and SQLite

Add importer functions:

```go
func ImportFrom(ctx context.Context, target *badger.Repository, source persist.Repository, workspaceRoot string) (ImportResult, error)
```

Or method:

```go
func (r *Repository) ImportFrom(ctx context.Context, source persist.Repository, workspaceRoot string) (ImportResult, error)
```

Import behavior:

- List source sessions including archived if source supports it.
- For each source session:
  - Load full session.
  - If target does not have session ID, save snapshot.
  - If target has session ID with same or newer `UpdatedAtMS`, skip.
  - If target has older `UpdatedAtMS`, update snapshot.
- Record migration marker/source records.
- Idempotent: running twice should not duplicate messages.

Migration markers:

```text
session/v1/workspace/<workspace-id>/migration/jsonl/<source-hash>
session/v1/workspace/<workspace-id>/migration/sqlite/<source-hash>
```

Source records:

```go
type badgerSourceRecord struct {
    WorkspaceRoot   string `json:"workspace_root"`
    SessionID       string `json:"session_id"`
    Backend         string `json:"backend"`
    URI             string `json:"uri"`
    ModifiedEpochMS uint64 `json:"modified_epoch_ms"`
    ImportedAtMS    uint64 `json:"imported_at_ms"`
}
```

### Phase 4: Auto-import during resolver open

Mirror existing SQLite resolver behavior, which imports JSONL on first open.

For Badger resolver:

1. Open Badger repository.
2. Import JSONL sessions from workspace `.tastecode` if not already imported.
3. If an existing SQLite session DB exists, import SQLite sessions too.
4. Mark imports complete per source path and workspace.

Potential source paths:

```text
<workspace>/.tastecode/session-*.jsonl
<workspace>/.tastecode/sessions.sqlite or configured sqlite path
<workspace>/.tastecode/session.sqlite depending current config
```

Use the existing configured SQLite path resolver to find the SQLite source.

### Phase 5: CLI commands

Extend current session persistence command:

```bash
tastecode session status
tastecode session migrate --to badger
tastecode session import-jsonl --to badger
tastecode session import-sqlite --to badger
tastecode session export-jsonl --session latest --output session.jsonl
tastecode session restore-jsonl --from badger
tastecode session sources <session-id>
```

Minimum additions:

- `tastecode session status` prints backend `badger`, Badger path, and session count.
- `tastecode session migrate --to badger` imports JSONL + SQLite.
- `tastecode session export-jsonl` works from Badger using repository abstraction.

Keep export to JSONL as rollback and support/debug path.

### Phase 6: Runtime integration acceptance

Once `configured.Resolver` supports Badger, most runtime integration should already work because interactive chat uses repository abstraction.

Acceptance tests should cover:

- Start session with Badger backend.
- Run a turn with user + assistant messages using a fake API client.
- Close resolver/database.
- Reopen resolver/database.
- Load latest session.
- Verify messages are present and ordered.
- Verify prompt history is present if prompts were recorded.
- Verify `/sessions` list uses Badger summaries.
- Verify `/session load latest` or equivalent command loads from Badger.

### Phase 7: Switch default backend

Only after the Badger repository passes contract, migration, and runtime tests:

1. Change default `SessionPersistenceConfig.Backend` from current default to `badger`.
2. Keep JSONL/SQLite import-on-open enabled for at least one release cycle.
3. Keep JSONL export/restore commands indefinitely.
4. Add release notes explaining rollback:

```json
{
  "sessionPersistence": {
    "backend": "sqlite"
  }
}
```

or:

```json
{
  "sessionPersistence": {
    "backend": "jsonl"
  }
}
```

## Config design

Add fields:

```go
type SessionPersistenceConfig struct {
    Backend       string `json:"backend,omitempty"`
    SQLitePath    string `json:"sqlitePath,omitempty"`
    PostgresDsnEnv string `json:"postgresDsnEnv,omitempty"`
    BadgerPath    string `json:"badgerPath,omitempty"`
}
```

Defaults:

```go
const DefaultSessionPersistenceBackend = "badger" // after final cutover
const DefaultSessionPersistenceBadgerPath = ""    // empty means user config dir
```

During opt-in phase, keep the old default and document:

```json
{
  "sessionPersistence": {
    "backend": "badger"
  }
}
```

Environment override may be useful for tests:

```text
TASTECODE_SESSION_BACKEND=badger
TASTECODE_SESSION_BADGER_PATH=/tmp/tastecode-badger-sessions
```

## Error handling and recovery

Required failure behavior:

- If Badger cannot open due to lock, show a clear message that another TasteCode process may be using the same session DB.
- If a message value cannot be decoded, loading the session should return a contextual error including session ID and ordinal.
- If summary index is missing but meta exists, add a doctor/repair path to rebuild summaries.
- If meta count is wrong, load should scan prefixes and optionally repair counts.
- Migration must never delete source JSONL/SQLite data.

Add doctor/repair support:

```bash
tastecode session doctor
tastecode session doctor --repair
```

Repair actions:

- Rebuild summary indexes from meta records.
- Recompute message/prompt counts from prefixes.
- Remove orphan message keys for sessions with no meta only with `--repair --prune-orphans`.
- Validate JSON decode of all message records.

## Backup and export

Badger is less human-editable than JSONL, so export matters.

Must keep:

```bash
tastecode session export-jsonl --session <id|latest> --output <file>
tastecode session restore-jsonl --output-dir <dir>
```

Add optional bulk export:

```bash
tastecode session export-all-jsonl --output-dir .tastecode/session-backup
```

## Performance considerations

- `AppendMessage` should be O(1) plus summary update.
- `Load` should scan only one session's message/prompt prefixes.
- `List` should scan only summary index keys.
- Avoid loading all messages during `List`.
- Use zero-padded ordinals so lexicographic order equals message order.
- Consider Badger value log GC in long-running processes after many deletes/prunes.

Suggested ordinal format:

```go
fmt.Sprintf("%020d", ordinal)
```

Suggested reverse timestamp for newest-first scan:

```go
maxUint64 - updatedAtMS
fmt.Sprintf("%020d", reversed)
```

## Security and privacy

- Do not put raw workspace paths directly in primary keys.
- Store workspace path only in a diagnostic metadata value.
- Preserve existing file permissions for the Badger directory as much as possible.
- Keep provider/API credentials out of session records.
- Ensure exported JSONL follows existing export behavior and does not add new secrets.

## Rollout checklist

### Before coding

- Confirm Badger DB path for sessions: shared `badger-kv` vs separate `badger-sessions`.
- Decide whether Badger default cutover happens immediately or after opt-in release.
- Confirm whether Postgres remains supported for remote/team deployments.

### Implementation checklist

- [ ] Add `persist.BackendBadger`.
- [ ] Add Badger repository package.
- [ ] Implement key builder helpers.
- [ ] Implement meta/message/prompt/summary encoding.
- [ ] Implement `Create`.
- [ ] Implement `Load`.
- [ ] Implement `List`.
- [ ] Implement `SaveSnapshot`.
- [ ] Implement `AppendMessage`.
- [ ] Implement `AppendPrompt`.
- [ ] Implement `Fork`.
- [ ] Implement `Archive`.
- [ ] Implement `Delete`.
- [ ] Implement `Prune`.
- [ ] Add repository contract tests.
- [ ] Add reopen persistence tests.
- [ ] Add migration from JSONL.
- [ ] Add migration from SQLite.
- [ ] Wire `configured.Resolver`.
- [ ] Add config fields and defaults.
- [ ] Add CLI status/migrate/export support.
- [ ] Add session doctor/repair support.
- [ ] Add runtime acceptance test.
- [ ] Switch default backend to Badger after acceptance.

## Acceptance criteria

The migration is complete when:

1. With `sessionPersistence.backend = "badger"`, new chat sessions are saved only through the Badger repository.
2. Restarting TasteCode and loading `latest` loads the session from Badger with all messages intact.
3. `/sessions` or equivalent session list command reads from Badger summaries.
4. Existing JSONL sessions are visible after first Badger startup/import.
5. Existing SQLite sessions are visible after first Badger startup/import.
6. Fork/archive/delete/prune work with Badger.
7. Export to JSONL works from a Badger-backed session.
8. Badger repository passes the shared repository contract tests.
9. Runtime conversation tests pass with Badger backend enabled.
10. No legacy source data is deleted during migration.

## Suggested test commands

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/session/persist/...
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/tastecodeapp ./internal/runtime
cd /Users/dev/autobytaste/taste-code/go && go test ./...
```

## Risks

### Badger single-process lock

Badger normally expects one writer process per DB directory. If multiple TasteCode processes run concurrently, opening the same user-global session DB can fail.

Mitigation:

- Use one resolver-managed open per process.
- Show clear lock errors.
- Consider a gateway/session service later if multi-process writes are required.

### Loss of human-editable history files

JSONL is easy to inspect; Badger is not.

Mitigation:

- Keep JSONL export commands.
- Add `session doctor` and `session export-all-jsonl`.
- Do not delete old JSONL/SQLite sources during migration.

### Index corruption or partial writes

Badger transactions should protect operation-level atomicity, but bugs may create stale summaries.

Mitigation:

- Keep canonical meta/message records separate from summary indexes.
- Add doctor repair to rebuild summaries.
- Add contract tests around archive/delete/prune/list.

### Large session snapshots

`SaveSnapshot` rewriting all messages can be expensive for very large sessions.

Mitigation:

- Keep normal turn persistence on `AppendMessage`.
- Use `SaveSnapshot` only for full rewrites such as compaction/repair/fork.
- Optimize later with batch writes if needed.

## Open implementation decision

Use a separate Badger DB for sessions unless there is a strong reason to share the runtime KV Badger DB:

```text
<user-config-dir>/tastecode/badger-sessions
```

This keeps large append-heavy chat history separate from small key-value runtime state and makes backup/doctor/GC simpler.
