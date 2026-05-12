# Session Persistence Interface Refactor Plan

Date: 2026-05-12

## Goal

Refactor session persistence behind an interface so TasteCode can persist conversations with interchangeable backends:

- JSONL files, preserving current behavior
- SQLite, for local indexed history and faster UI queries
- Postgres or another remote database, for shared/cloud runtimes
- future custom stores without changing the runtime conversation loop

The runtime should work with logical session ids and repository handles, not filesystem paths.

## Current Coupling

The current Go implementation is strongly file-oriented:

- `go/internal/session/session.go`
  - `Session` owns `persistencePath`.
  - `PushMessage` can append directly to JSONL.
  - `SaveToPath` and `LoadFromPath` are package-level JSONL persistence APIs.
- `go/internal/session/session_control.go`
  - `SessionStore`, `SessionHandle`, `ManagedSessionSummary`, and rotated-file merge logic are JSONL/file specific.
  - Handles expose `Path`.
- `go/internal/runtime/conversation.go`
  - saves by checking `session.PersistencePath()` and calling `SaveToPath`.
- `go/cmd/tastecode/main.go`, `go/internal/webui/server.go`, and TUI code
  - pass `AutosavePath`, resolve session references as paths, and use path-derived ids in several places.

This makes JSONL the storage model instead of one implementation of a storage model.

## Target Architecture

Introduce a session persistence boundary with three layers:

1. **Domain model**
   - `session.Session`
   - `types.ConversationMessage`
   - compaction, fork, prompt history, superpower metadata
   - no direct file or database writes from domain mutation methods

2. **Repository interface**
   - logical operations such as create, load, append message, save snapshot, list, fork, archive, delete
   - no required filesystem path in the public contract

3. **Backend adapters**
   - JSONL adapter wraps today’s file store and rotated-family behavior
   - SQLite adapter stores indexed local sessions in `.tastecode/runtime.sqlite` or a dedicated session DB
   - Postgres adapter uses the same interface with transactional SQL

Recommended package layout:

```text
go/internal/session/                 # domain types, JSONL codec helpers during migration
go/internal/session/persist/         # interfaces and backend-neutral DTOs
go/internal/session/persist/jsonl/   # current file implementation
go/internal/session/persist/sqlite/  # local SQL implementation
go/internal/session/persist/postgres/# remote SQL implementation later
```

If package churn is too risky for the first PR, define the interface in `go/internal/session` first, implement it with the existing `SessionStore`, then move adapters into subpackages after call sites are clean.

## Proposed Interface

Start with an interface shaped around runtime needs:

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

Backend-neutral DTOs:

```go
type SessionHandle struct {
	ID            string
	WorkspaceRoot string
	Backend       string
	URI           string
	Metadata      map[string]string
}

type SessionRef struct {
	ID               string
	Alias            string
	URI              string
	AllowExplicitURI bool
}

type LoadedSession struct {
	Handle  SessionHandle
	Session *session.Session
}

type SessionSummary struct {
	ID                  string
	WorkspaceRoot       string
	UpdatedAtMS         uint64
	ModifiedEpochMillis uint64
	MessageCount        int
	Title               string
	Preview             string
	ParentSessionID     *string
	BranchName          *string
	Active              bool
	Status              string
}
```

Important rule: `URI` is backend-owned diagnostic metadata. Runtime and UI flows should use `ID`, not `URI`, for normal session loading.

## Storage Semantics

The interface needs to support two persistence styles:

- **Append event:** add one message or prompt-history entry.
- **Snapshot:** write the full current session state after compaction, repair, metadata update, or turn completion.

JSONL can continue to serialize snapshots and append rows. SQL backends can implement both with transactions:

- `AppendMessage` inserts one row into `session_messages`.
- `SaveSnapshot` upserts `sessions`, replaces message rows for that session, and writes metadata in one transaction.

Every backend must preserve:

- stable logical session ids
- workspace scoping
- message order
- compaction metadata
- fork metadata
- prompt history
- superpower state
- model/provider metadata where present
- idempotent behavior for retries where practical

## SQLite/Postgres Schema Direction

Use the same logical schema for SQLite and Postgres:

```sql
sessions(
  workspace_root TEXT NOT NULL,
  session_id TEXT NOT NULL,
  created_at_ms INTEGER NOT NULL,
  updated_at_ms INTEGER NOT NULL,
  title TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  compaction_json TEXT NOT NULL DEFAULT '',
  fork_json TEXT NOT NULL DEFAULT '',
  superpower_json TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'saved',
  archived_at_ms INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(workspace_root, session_id)
);

session_messages(
  workspace_root TEXT NOT NULL,
  session_id TEXT NOT NULL,
  ordinal INTEGER NOT NULL,
  role TEXT NOT NULL,
  blocks_json TEXT NOT NULL,
  usage_json TEXT NOT NULL DEFAULT '',
  content_hash TEXT NOT NULL DEFAULT '',
  created_at_ms INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(workspace_root, session_id, ordinal)
);

session_prompt_history(
  workspace_root TEXT NOT NULL,
  session_id TEXT NOT NULL,
  ordinal INTEGER NOT NULL,
  timestamp_ms INTEGER NOT NULL,
  text TEXT NOT NULL,
  PRIMARY KEY(workspace_root, session_id, ordinal)
);
```

Optional JSONL compatibility table:

```sql
session_sources(
  workspace_root TEXT NOT NULL,
  session_id TEXT NOT NULL,
  backend TEXT NOT NULL,
  uri TEXT NOT NULL,
  modified_epoch_ms INTEGER NOT NULL,
  rotated INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(workspace_root, session_id, uri)
);
```

This lets SQLite index JSONL-derived sessions without turning rotated files into separate logical chats.

## Migration Strategy

### Phase 1: Characterization Tests

Add tests before refactoring:

- JSONL create, append, save snapshot, load.
- `ListSessions` workspace isolation.
- rotated `.rot-*` grouping and merged loading.
- explicit file-path load remains available only for JSONL debug/import flows.
- runtime turn persists user, assistant, and tool-result messages.
- web UI chat history uses logical ids and never loads one rotated file as a standalone chat.

### Phase 2: Introduce Interfaces Without Behavior Change

- Add repository interface and DTOs.
- Implement `jsonl.Repository` by wrapping existing `session.SessionStore`.
- Keep `SessionHandle.Path` compatibility through `Handle.URI` and adapter metadata.
- Add adapter tests proving `jsonl.Repository` matches current `SessionStore` behavior.
- Do not remove `SaveToPath`, `LoadFromPath`, or `PersistencePath` yet.

### Phase 3: Remove Runtime Writes From `Session`

- Stop relying on `Session.PushMessage` to write to storage.
- Make `PushMessage` mutate memory only.
- Add a runtime `SessionRecorder` or repository-backed wrapper that appends messages through `Repository.AppendMessage`.
- Change `ConversationRuntime` to receive `Repository` plus `SessionHandle`.
- Replace this pattern:

```go
if r.session.PersistencePath() != "" {
	err := r.session.SaveToPath(r.session.PersistencePath())
}
```

with:

```go
if r.sessionRepo != nil {
	err := r.sessionRepo.SaveSnapshot(ctx, r.sessionHandle, r.session)
}
```

- Keep JSONL adapter behavior identical for existing sessions.

### Phase 4: Update CLI, TUI, Web UI Boundaries

- Replace `AutosavePath` as the primary identity with `SessionHandle` or logical `sessionId`.
- Keep path in diagnostics only when the active backend has one.
- Update `/api/session` payloads to include:
  - `sessionId`
  - `sessionBackend`
  - optional `sessionUri`
  - deprecated `autosavePath` for JSONL compatibility
- Update `/api/chat-history` and `/api/chat-history/{chatId}` to read from `Repository.List` and `Repository.Load`.
- Update todo/log helpers that currently infer session ids from persistence paths.

### Phase 5: SQLite Adapter

- Extend or create a SQLite store for session persistence.
- Add schema migrations with explicit versions.
- Implement repository methods transactionally.
- Add tests that run the same repository contract suite against JSONL and SQLite.
- Add a one-shot importer:
  - scans JSONL workspace sessions
  - loads logical families through JSONL repository
  - writes snapshots into SQLite
  - records source files in `session_sources`

### Phase 6: Backend Selection Config

Add config such as:

```json
{
  "sessionPersistence": {
    "backend": "jsonl",
    "sqlitePath": ".tastecode/sessions.sqlite",
    "postgresDsnEnv": "TASTECODE_SESSION_DATABASE_URL"
  }
}
```

Default remains `jsonl`.

Backend selection should happen once during runtime startup and then be injected into CLI/TUI/Web UI code paths.

### Phase 7: Postgres Adapter

- Reuse the SQL repository contract and schema shape.
- Add connection pooling and context deadlines.
- Use transactions for snapshot replacement.
- Add advisory or row locks if concurrent runtimes can write the same session.
- Add integration tests behind an env var, for example `TASTECODE_POSTGRES_TEST_DSN`.

### Phase 8: Deprecate Direct Path APIs

After call sites use `Repository`:

- Mark `Session.SaveToPath`, `LoadFromPath`, and `PersistencePath` as JSONL codec/adapter internals.
- Move JSONL encoding/decoding behind the JSONL backend where practical.
- Keep export/import commands that explicitly operate on JSONL files.
- Keep explicit path loading only as an import/debug feature, not as normal session identity.

## Compatibility Rules

- Existing JSONL sessions must continue to load.
- Existing `.rot-*` backups must be merged under one logical session id.
- Existing CLI resume commands that pass a path should still work for JSONL import/debug.
- UI and runtime APIs should prefer logical ids over paths.
- Database backends must support export to JSONL for portability.

## Risks

- Runtime currently persists during `PushMessage`; removing that can lose crash recovery unless the repository wrapper appends as messages are added.
- Some helper code infers identity from `PersistencePath`; these call sites need explicit session ids.
- JSONL rotation and SQL snapshot semantics can diverge unless covered by contract tests.
- Postgres concurrency needs a clear locking story before shared runtimes use it.

## Acceptance Criteria

- A repository contract test suite passes for the JSONL backend.
- Runtime turns persist through the repository interface without direct `SaveToPath` calls in the conversation loop.
- Web UI chat history lists and loads by logical session id through the repository interface.
- JSONL remains the default backend and existing sessions keep working.
- SQLite backend can create, list, load, append, snapshot, fork, archive, and delete sessions.
- A backend switch does not require changes to `ConversationRuntime`.
- Path-based session loading is isolated to JSONL import/debug paths and no longer drives normal chat history behavior.
