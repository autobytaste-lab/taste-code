// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package sqlite stores sessions in a local SQLite database.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/types"

	_ "modernc.org/sqlite"
)

var _ persist.Repository = (*Repository)(nil)

const (
	schemaVersion            = 2
	defaultOperationDeadline = 30 * time.Second
)

// Repository stores sessions in SQLite for one workspace.
type Repository struct {
	db            *sql.DB
	workspaceRoot string
	uri           string
	writeMu       sync.Mutex
}

// SourceRecord records the source location used to import a logical session.
type SourceRecord struct {
	WorkspaceRoot   string
	SessionID       string
	Backend         string
	URI             string
	ModifiedEpochMS uint64
	Rotated         bool
}

// ImportResult summarizes an import from another repository into SQLite.
type ImportResult struct {
	Imported int
	Skipped  int
	Sources  int
}

// Open opens or creates a SQLite repository for workspaceRoot.
func Open(path string, workspaceRoot string) (*Repository, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("sqlite path is required")
	}
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	repo := &Repository{db: db, workspaceRoot: strings.TrimSpace(workspaceRoot), uri: path}
	if err := repo.applyPragmas(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := repo.applySchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return repo, nil
}

// Close closes the underlying database.
func (r *Repository) Close() error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.Close()
}

// Repository.applySchema implements the apply schema operation for the Repository receiver.
func (r *Repository) applySchema() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS session_schema_migrations(
			version INTEGER PRIMARY KEY,
			applied_at_ms INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS sessions(
			workspace_root TEXT NOT NULL,
			session_id TEXT NOT NULL,
			created_at_ms INTEGER NOT NULL,
			updated_at_ms INTEGER NOT NULL,
			title TEXT NOT NULL DEFAULT '',
			model TEXT NOT NULL DEFAULT '',
			compaction_json TEXT NOT NULL DEFAULT '',
			fork_json TEXT NOT NULL DEFAULT '',
			AutoByTaste_json TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'saved',
			archived_at_ms INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY(workspace_root, session_id)
		)`,
		`CREATE TABLE IF NOT EXISTS session_messages(
			workspace_root TEXT NOT NULL,
			session_id TEXT NOT NULL,
			ordinal INTEGER NOT NULL,
			role TEXT NOT NULL,
			blocks_json TEXT NOT NULL,
			usage_json TEXT NOT NULL DEFAULT '',
			content_hash TEXT NOT NULL DEFAULT '',
			created_at_ms INTEGER NOT NULL DEFAULT 0,
			id TEXT NOT NULL DEFAULT '',
			seq INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY(workspace_root, session_id, ordinal)
		)`,
		`CREATE TABLE IF NOT EXISTS session_prompt_history(
			workspace_root TEXT NOT NULL,
			session_id TEXT NOT NULL,
			ordinal INTEGER NOT NULL,
			timestamp_ms INTEGER NOT NULL,
			text TEXT NOT NULL,
			PRIMARY KEY(workspace_root, session_id, ordinal)
		)`,
		`CREATE TABLE IF NOT EXISTS session_sources(
			workspace_root TEXT NOT NULL,
			session_id TEXT NOT NULL,
			backend TEXT NOT NULL,
			uri TEXT NOT NULL,
			modified_epoch_ms INTEGER NOT NULL,
			rotated INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY(workspace_root, session_id, uri)
		)`,
		`CREATE INDEX IF NOT EXISTS sessions_workspace_updated_idx ON sessions(workspace_root, archived_at_ms, updated_at_ms DESC)`,
	}
	for _, stmt := range stmts {
		if _, err := r.db.Exec(stmt); err != nil {
			return err
		}
	}
	// v2 migration: add `id` and `seq` columns to session_messages for pre-existing databases
	// (fresh DBs already have them from the CREATE TABLE above). SQLite has no ADD COLUMN IF NOT
	// EXISTS, so guard each ALTER with a PRAGMA table_info check.
	if err := migrateSessionMessagesV2(context.Background(), r.db); err != nil {
		return err
	}
	if _, err := r.db.Exec(`INSERT INTO session_schema_migrations(version, applied_at_ms) VALUES(?, ?) ON CONFLICT(version) DO NOTHING`, schemaVersion, nowMS()); err != nil {
		return err
	}
	return nil
}

// migrateSessionMessagesV2 adds the `id` and `seq` columns to session_messages when missing.
// It is idempotent: columns already present are left untouched. Existing rows get the column
// defaults (empty id, 0 seq); callers backfill real values via backfillLegacyMessageIDs on load.
func migrateSessionMessagesV2(ctx context.Context, db *sql.DB) error {
	cols, err := sqliteTableColumns(ctx, db, "session_messages")
	if err != nil {
		return err
	}
	hasID := false
	hasSeq := false
	for _, c := range cols {
		if c == "id" {
			hasID = true
		}
		if c == "seq" {
			hasSeq = true
		}
	}
	if !hasID {
		if _, err := db.ExecContext(ctx, `ALTER TABLE session_messages ADD COLUMN id TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	if !hasSeq {
		if _, err := db.ExecContext(ctx, `ALTER TABLE session_messages ADD COLUMN seq INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}
	return nil
}

// sqliteTableColumns returns the column names of the given table via PRAGMA table_info.
func sqliteTableColumns(ctx context.Context, db *sql.DB, table string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dfltValue sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dfltValue, &pk); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// Repository.applyPragmas implements the apply pragmas operation for the Repository receiver.
func (r *Repository) applyPragmas() error {
	stmts := []string{
		`PRAGMA busy_timeout = 5000`,
		`PRAGMA foreign_keys = ON`,
		`PRAGMA journal_mode = WAL`,
	}
	for _, stmt := range stmts {
		if _, err := r.db.Exec(stmt); err != nil {
			if strings.Contains(stmt, "journal_mode") && r.uri == ":memory:" {
				continue
			}
			return err
		}
	}
	return nil
}

// Create creates and snapshots a new SQLite-backed session.
func (r *Repository) Create(ctx context.Context, req persist.CreateSessionRequest) (persist.LoadedSession, error) {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return persist.LoadedSession{}, err
	}
	workspaceRoot := r.queryWorkspace(req.WorkspaceRoot)
	sess := sessionpkg.New().WithWorkspaceRoot(workspaceRoot)
	if id := strings.TrimSpace(req.SessionID); id != "" {
		sess.SessionID = id
	}
	sess.Title = strings.TrimSpace(req.Title)
	sess.Model = strings.TrimSpace(req.Model)
	handle := r.handle(workspaceRoot, sess.SessionID)
	if err := r.SaveSnapshot(ctx, handle, sess); err != nil {
		return persist.LoadedSession{}, err
	}
	return persist.LoadedSession{Handle: handle, Session: sess}, nil
}

// Load loads an active session by ID or alias.
func (r *Repository) Load(ctx context.Context, ref persist.SessionRef) (persist.LoadedSession, error) {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return persist.LoadedSession{}, err
	}
	id := strings.TrimSpace(ref.ID)
	if id == "" {
		alias := strings.TrimSpace(ref.Alias)
		if isLatestAlias(alias) {
			latestID, err := r.latestSessionID(ctx, r.workspaceRoot)
			if err != nil {
				return persist.LoadedSession{}, err
			}
			id = latestID
		} else {
			id = alias
		}
	}
	if id == "" {
		return persist.LoadedSession{}, fmt.Errorf("session reference must include an id or alias")
	}
	workspaceRoot := r.workspaceRoot
	sess, err := r.loadByID(ctx, workspaceRoot, id, false)
	if err != nil {
		return persist.LoadedSession{}, err
	}
	return persist.LoadedSession{Handle: r.handle(workspaceRoot, sess.SessionID), Session: sess}, nil
}

// List lists sessions for the requested workspace.
func (r *Repository) List(ctx context.Context, query persist.ListSessionsQuery) ([]persist.SessionSummary, error) {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return nil, err
	}
	workspaceRoot := r.queryWorkspace(query.WorkspaceRoot)
	rows, err := r.db.QueryContext(ctx, `SELECT session_id, created_at_ms, updated_at_ms, title, fork_json, status, archived_at_ms FROM sessions WHERE workspace_root = ? AND (? != 0 OR archived_at_ms = 0) ORDER BY updated_at_ms DESC, session_id DESC`, workspaceRoot, boolInt(query.IncludeArchived))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []persist.SessionSummary{}
	for rows.Next() {
		var id, title, forkJSON, status string
		var createdAt, updatedAt, archivedAt uint64
		if err := rows.Scan(&id, &createdAt, &updatedAt, &title, &forkJSON, &status, &archivedAt); err != nil {
			return nil, err
		}
		count, err := r.messageCount(ctx, workspaceRoot, id)
		if err != nil {
			return nil, err
		}
		var parentID *string
		var branchName *string
		if forkJSON != "" {
			var fork sessionpkg.SessionFork
			if json.Unmarshal([]byte(forkJSON), &fork) == nil && fork.ParentSessionID != "" {
				parentID = &fork.ParentSessionID
				branchName = fork.BranchName
			}
		}
		summary := persist.SessionSummary{
			ID:                  id,
			WorkspaceRoot:       workspaceRoot,
			CreatedAtMS:         createdAt,
			UpdatedAtMS:         updatedAt,
			ModifiedEpochMillis: updatedAt,
			MessageCount:        count,
			Title:               title,
			ParentSessionID:     parentID,
			BranchName:          branchName,
			Active:              query.ActiveSessionID != "" && query.ActiveSessionID == id,
			Status:              status,
		}
		if archivedAt > 0 {
			summary.Status = "archived"
		} else if summary.Active {
			summary.Status = "active"
		} else if summary.Status == "" {
			summary.Status = "saved"
		}
		if sess, loadErr := r.loadByID(ctx, workspaceRoot, id, query.IncludeArchived); loadErr == nil {
			summary.Preview = sessionPreview(sess)
			summary.UserMessageCount, summary.AssistantMessageCount = sessionRoleCounts(sess)
			if summary.Title == "" {
				summary.Title = sessionTitle(sess, id)
			}
		}
		out = append(out, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if query.Limit > 0 && len(out) > query.Limit {
		out = out[:query.Limit]
	}
	return out, nil
}

// SaveSnapshot replaces the full session state transactionally.
func (r *Repository) SaveSnapshot(ctx context.Context, handle persist.SessionHandle, sess *sessionpkg.Session) error {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return err
	}
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	if sess == nil {
		return fmt.Errorf("session is nil")
	}
	workspaceRoot := r.handleWorkspace(handle)
	if workspaceRoot == "" {
		workspaceRoot = sess.WorkspaceRoot()
	}
	workspaceRoot = r.queryWorkspace(workspaceRoot)
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	compactionJSON, err := marshalOptional(sess.Compaction)
	if err != nil {
		return err
	}
	forkJSON, err := marshalOptional(sess.ForkInfo)
	if err != nil {
		return err
	}
	AutoByTasteJSON, err := marshalOptional(sess.AutoByTaste)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO sessions(workspace_root, session_id, created_at_ms, updated_at_ms, title, model, compaction_json, fork_json, AutoByTaste_json, status, archived_at_ms)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, 'saved', 0)
		ON CONFLICT(workspace_root, session_id) DO UPDATE SET
			created_at_ms=excluded.created_at_ms,
			updated_at_ms=excluded.updated_at_ms,
			title=excluded.title,
			model=excluded.model,
			compaction_json=excluded.compaction_json,
			fork_json=excluded.fork_json,
			AutoByTaste_json=excluded.AutoByTaste_json,
			status='saved',
			archived_at_ms=0`,
		workspaceRoot, sess.SessionID, sess.CreatedAtMS, sess.UpdatedAtMS, strings.TrimSpace(sess.Title), strings.TrimSpace(sess.Model), compactionJSON, forkJSON, AutoByTasteJSON); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM session_messages WHERE workspace_root = ? AND session_id = ?`, workspaceRoot, sess.SessionID); err != nil {
		return err
	}
	for i, msg := range sess.Messages {
		if err := insertMessage(ctx, tx, workspaceRoot, sess.SessionID, i, msg, sess.UpdatedAtMS); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM session_prompt_history WHERE workspace_root = ? AND session_id = ?`, workspaceRoot, sess.SessionID); err != nil {
		return err
	}
	for i, entry := range sess.PromptHistory {
		if _, err := tx.ExecContext(ctx, `INSERT INTO session_prompt_history(workspace_root, session_id, ordinal, timestamp_ms, text) VALUES(?, ?, ?, ?, ?)`, workspaceRoot, sess.SessionID, i, entry.TimestampMS, entry.Text); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	sess.WithWorkspaceRoot(workspaceRoot)
	return nil
}

// AppendMessage appends a single message row transactionally.
func (r *Repository) AppendMessage(ctx context.Context, handle persist.SessionHandle, msg types.ConversationMessage) error {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return err
	}
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	workspaceRoot := r.handleWorkspace(handle)
	id := strings.TrimSpace(handle.ID)
	if id == "" {
		return fmt.Errorf("session handle must include an id")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := ensureSessionRow(ctx, tx, workspaceRoot, id); err != nil {
		return err
	}
	ordinal, err := nextMessageOrdinal(ctx, tx, workspaceRoot, id)
	if err != nil {
		return err
	}
	now := nowMS()
	if err := insertMessage(ctx, tx, workspaceRoot, id, ordinal, msg, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sessions SET updated_at_ms = ?, status = 'saved', archived_at_ms = 0 WHERE workspace_root = ? AND session_id = ?`, now, workspaceRoot, id); err != nil {
		return err
	}
	return tx.Commit()
}

// AppendPrompt appends a prompt-history row transactionally.
func (r *Repository) AppendPrompt(ctx context.Context, handle persist.SessionHandle, entry sessionpkg.SessionPromptEntry) error {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return err
	}
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	workspaceRoot := r.handleWorkspace(handle)
	id := strings.TrimSpace(handle.ID)
	if id == "" {
		return fmt.Errorf("session handle must include an id")
	}
	if entry.TimestampMS == 0 {
		entry.TimestampMS = nowMS()
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := ensureSessionRow(ctx, tx, workspaceRoot, id); err != nil {
		return err
	}
	ordinal, err := nextPromptOrdinal(ctx, tx, workspaceRoot, id)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO session_prompt_history(workspace_root, session_id, ordinal, timestamp_ms, text) VALUES(?, ?, ?, ?, ?)`, workspaceRoot, id, ordinal, entry.TimestampMS, entry.Text); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sessions SET updated_at_ms = ?, status = 'saved', archived_at_ms = 0 WHERE workspace_root = ? AND session_id = ?`, entry.TimestampMS, workspaceRoot, id); err != nil {
		return err
	}
	return tx.Commit()
}

// Fork creates a new session fork.
func (r *Repository) Fork(ctx context.Context, handle persist.SessionHandle, req persist.ForkSessionRequest) (persist.LoadedSession, error) {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	loaded, err := r.Load(ctx, persist.SessionRef{ID: handle.ID})
	if err != nil {
		return persist.LoadedSession{}, err
	}
	forked := loaded.Session.Fork(req.BranchName)
	forked.WithWorkspaceRoot(r.handleWorkspace(handle))
	forkHandle := r.handle(forked.WorkspaceRoot(), forked.SessionID)
	if err := r.SaveSnapshot(ctx, forkHandle, forked); err != nil {
		return persist.LoadedSession{}, err
	}
	return persist.LoadedSession{Handle: forkHandle, Session: forked}, nil
}

// Archive marks a session archived.
func (r *Repository) Archive(ctx context.Context, handle persist.SessionHandle) error {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return err
	}
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	_, err := r.db.ExecContext(ctx, `UPDATE sessions SET status = 'archived', archived_at_ms = ? WHERE workspace_root = ? AND session_id = ?`, nowMS(), r.handleWorkspace(handle), strings.TrimSpace(handle.ID))
	return err
}

// Delete removes a session and its rows.
func (r *Repository) Delete(ctx context.Context, handle persist.SessionHandle) error {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return err
	}
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	workspaceRoot := r.handleWorkspace(handle)
	id := strings.TrimSpace(handle.ID)
	if _, err := r.db.ExecContext(ctx, `DELETE FROM session_messages WHERE workspace_root = ? AND session_id = ?`, workspaceRoot, id); err != nil {
		return err
	}
	if _, err := r.db.ExecContext(ctx, `DELETE FROM session_prompt_history WHERE workspace_root = ? AND session_id = ?`, workspaceRoot, id); err != nil {
		return err
	}
	if _, err := r.db.ExecContext(ctx, `DELETE FROM session_sources WHERE workspace_root = ? AND session_id = ?`, workspaceRoot, id); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE workspace_root = ? AND session_id = ?`, workspaceRoot, id)
	return err
}

// Prune deletes older unarchived sessions for this repository workspace.
func (r *Repository) Prune(ctx context.Context, query persist.PruneSessionsQuery) error {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return err
	}
	if query.Limit <= 0 {
		return nil
	}
	summaries, err := r.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: r.workspaceRoot})
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, id := range query.KeepSessionIDs {
		if strings.TrimSpace(id) != "" {
			keep[id] = true
		}
	}
	for _, summary := range summaries {
		if keep[summary.ID] {
			continue
		}
		if len(keep) < query.Limit {
			keep[summary.ID] = true
			continue
		}
		if err := r.Delete(ctx, persist.SessionHandle{ID: summary.ID, WorkspaceRoot: summary.WorkspaceRoot, Backend: persist.BackendSQLite}); err != nil {
			return err
		}
	}
	return nil
}

// SchemaVersion returns the latest applied session schema version.
func (r *Repository) SchemaVersion(ctx context.Context) (int, error) {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return 0, err
	}
	var version int
	if err := r.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM session_schema_migrations`).Scan(&version); err != nil {
		return 0, err
	}
	return version, nil
}

// RecordSource upserts source metadata for an imported session.
func (r *Repository) RecordSource(ctx context.Context, record SourceRecord) error {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return err
	}
	workspaceRoot := r.queryWorkspace(record.WorkspaceRoot)
	id := strings.TrimSpace(record.SessionID)
	backend := strings.TrimSpace(record.Backend)
	uri := strings.TrimSpace(record.URI)
	if id == "" || backend == "" || uri == "" {
		return nil
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO session_sources(workspace_root, session_id, backend, uri, modified_epoch_ms, rotated)
		VALUES(?, ?, ?, ?, ?, ?)
		ON CONFLICT(workspace_root, session_id, uri) DO UPDATE SET
			backend=excluded.backend,
			modified_epoch_ms=excluded.modified_epoch_ms,
			rotated=excluded.rotated`,
		workspaceRoot, id, backend, uri, record.ModifiedEpochMS, boolInt(record.Rotated))
	return err
}

// Sources returns recorded import sources for a logical session.
func (r *Repository) Sources(ctx context.Context, workspaceRoot string, sessionID string) ([]SourceRecord, error) {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return nil, err
	}
	workspaceRoot = r.queryWorkspace(workspaceRoot)
	sessionID = strings.TrimSpace(sessionID)
	rows, err := r.db.QueryContext(ctx, `SELECT backend, uri, modified_epoch_ms, rotated FROM session_sources WHERE workspace_root = ? AND session_id = ? ORDER BY uri ASC`, workspaceRoot, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SourceRecord
	for rows.Next() {
		var record SourceRecord
		var rotated int
		record.WorkspaceRoot = workspaceRoot
		record.SessionID = sessionID
		if err := rows.Scan(&record.Backend, &record.URI, &record.ModifiedEpochMS, &rotated); err != nil {
			return nil, err
		}
		record.Rotated = rotated != 0
		out = append(out, record)
	}
	return out, rows.Err()
}

// ImportFrom snapshots all active sessions from source into this SQLite
// repository and records the source handle URI when available.
func (r *Repository) ImportFrom(ctx context.Context, source persist.Repository, workspaceRoot string) (ImportResult, error) {
	var result ImportResult
	ctx = contextOrBackground(ctx)
	if err := r.ready(ctx); err != nil {
		return result, err
	}
	if source == nil {
		return result, fmt.Errorf("source repository is nil")
	}
	workspaceRoot = r.queryWorkspace(workspaceRoot)
	summaries, err := source.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: workspaceRoot})
	if err != nil {
		return result, err
	}
	for _, summary := range summaries {
		if strings.TrimSpace(summary.ID) == "" {
			result.Skipped++
			continue
		}
		loaded, err := source.Load(ctx, persist.SessionRef{ID: summary.ID})
		if err != nil {
			result.Skipped++
			continue
		}
		handle := r.handle(workspaceRoot, loaded.Session.SessionID)
		if err := r.SaveSnapshot(ctx, handle, loaded.Session); err != nil {
			return result, err
		}
		result.Imported++
		if uri := strings.TrimSpace(loaded.Handle.URI); uri != "" {
			record := SourceRecord{
				WorkspaceRoot:   workspaceRoot,
				SessionID:       loaded.Session.SessionID,
				Backend:         loaded.Handle.Backend,
				URI:             uri,
				ModifiedEpochMS: sourceModifiedEpochMS(uri),
				Rotated:         strings.Contains(filepath.Base(uri), ".rot-"),
			}
			if record.Backend == "" {
				record.Backend = "unknown"
			}
			if err := r.RecordSource(ctx, record); err != nil {
				return result, err
			}
			result.Sources++
		}
	}
	return result, nil
}

// withDefaultOperationDeadline implements the with default operation deadline operation.
func withDefaultOperationDeadline(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx = contextOrBackground(ctx)
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, defaultOperationDeadline)
}

// contextOrBackground implements the context or background operation.
func contextOrBackground(ctx context.Context) context.Context {
	if ctx != nil {
		return ctx
	}
	return context.Background()
}

// Repository.ready implements the ready operation for the Repository receiver.
func (r *Repository) ready(ctx context.Context) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("sqlite session repository is not configured")
	}
	if ctx == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

// Repository.queryWorkspace implements the query workspace operation for the Repository receiver.
func (r *Repository) queryWorkspace(workspaceRoot string) string {
	if strings.TrimSpace(workspaceRoot) != "" {
		return strings.TrimSpace(workspaceRoot)
	}
	return strings.TrimSpace(r.workspaceRoot)
}

// Repository.handleWorkspace implements the handle workspace operation for the Repository receiver.
func (r *Repository) handleWorkspace(handle persist.SessionHandle) string {
	return r.queryWorkspace(handle.WorkspaceRoot)
}

// Repository.handle implements the handle operation for the Repository receiver.
func (r *Repository) handle(workspaceRoot string, id string) persist.SessionHandle {
	return persist.SessionHandle{
		ID:            id,
		WorkspaceRoot: workspaceRoot,
		Backend:       persist.BackendSQLite,
		URI:           r.uri,
	}
}

// Repository.loadByID implements the load by id operation for the Repository receiver.
func (r *Repository) loadByID(ctx context.Context, workspaceRoot string, id string, includeArchived bool) (*sessionpkg.Session, error) {
	var title, model, compactionJSON, forkJSON, AutoByTasteJSON string
	var createdAt, updatedAt uint64
	var archivedAt uint64
	err := r.db.QueryRowContext(ctx, `SELECT created_at_ms, updated_at_ms, title, model, compaction_json, fork_json, AutoByTaste_json, archived_at_ms FROM sessions WHERE workspace_root = ? AND session_id = ?`, workspaceRoot, id).Scan(&createdAt, &updatedAt, &title, &model, &compactionJSON, &forkJSON, &AutoByTasteJSON, &archivedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("session not found: %s", id)
		}
		return nil, err
	}
	if archivedAt > 0 && !includeArchived {
		return nil, fmt.Errorf("session not found: %s", id)
	}
	sess := &sessionpkg.Session{
		Version:     1,
		SessionID:   id,
		CreatedAtMS: createdAt,
		UpdatedAtMS: updatedAt,
		Title:       title,
		Model:       model,
		Messages:    []types.ConversationMessage{},
	}
	sess.WithWorkspaceRoot(workspaceRoot)
	if compactionJSON != "" {
		var compaction sessionpkg.SessionCompaction
		if err := json.Unmarshal([]byte(compactionJSON), &compaction); err != nil {
			return nil, err
		}
		sess.Compaction = &compaction
	}
	if forkJSON != "" {
		var fork sessionpkg.SessionFork
		if err := json.Unmarshal([]byte(forkJSON), &fork); err != nil {
			return nil, err
		}
		sess.ForkInfo = &fork
	}
	if AutoByTasteJSON != "" {
		var AutoByTaste sessionpkg.AutoByTastetate
		if err := json.Unmarshal([]byte(AutoByTasteJSON), &AutoByTaste); err != nil {
			return nil, err
		}
		sess.AutoByTaste = &AutoByTaste
	}
	messages, err := r.loadMessages(ctx, workspaceRoot, id)
	if err != nil {
		return nil, err
	}
	sess.Messages = sessionpkg.RepairMalformedMessages(messages)
	prompts, err := r.loadPrompts(ctx, workspaceRoot, id)
	if err != nil {
		return nil, err
	}
	sess.PromptHistory = prompts
	return sess, nil
}

// Repository.loadMessages implements the load messages operation for the Repository receiver.
func (r *Repository) loadMessages(ctx context.Context, workspaceRoot string, id string) ([]types.ConversationMessage, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT role, blocks_json, usage_json, id, seq, created_at_ms FROM session_messages WHERE workspace_root = ? AND session_id = ? ORDER BY ordinal ASC`, workspaceRoot, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var messages []types.ConversationMessage
	for rows.Next() {
		var role string
		var blocksJSON string
		var usageJSON string
		var msgID string
		var seq int64
		var createdAtMS int64
		if err := rows.Scan(&role, &blocksJSON, &usageJSON, &msgID, &seq, &createdAtMS); err != nil {
			return nil, err
		}
		var blocks []types.ContentBlock
		if err := json.Unmarshal([]byte(blocksJSON), &blocks); err != nil {
			return nil, err
		}
		msg := types.ConversationMessage{ID: msgID, Seq: seq, CreatedAt: createdAtMS, Role: types.MessageRole(role), Blocks: blocks}
		if usageJSON != "" {
			var usage types.TokenUsage
			if err := json.Unmarshal([]byte(usageJSON), &usage); err != nil {
				return nil, err
			}
			msg.Usage = &usage
		}
		messages = append(messages, msg)
	}
	return messages, rows.Err()
}

// Repository.loadPrompts implements the load prompts operation for the Repository receiver.
func (r *Repository) loadPrompts(ctx context.Context, workspaceRoot string, id string) ([]sessionpkg.SessionPromptEntry, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT timestamp_ms, text FROM session_prompt_history WHERE workspace_root = ? AND session_id = ? ORDER BY ordinal ASC`, workspaceRoot, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var prompts []sessionpkg.SessionPromptEntry
	for rows.Next() {
		var entry sessionpkg.SessionPromptEntry
		if err := rows.Scan(&entry.TimestampMS, &entry.Text); err != nil {
			return nil, err
		}
		prompts = append(prompts, entry)
	}
	return prompts, rows.Err()
}

type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// insertMessage implements the insert message operation.
func insertMessage(ctx context.Context, exec execer, workspaceRoot string, id string, ordinal int, msg types.ConversationMessage, createdAt uint64) error {
	blocksJSON, err := json.Marshal(msg.Blocks)
	if err != nil {
		return err
	}
	usageJSON := ""
	if msg.Usage != nil {
		data, err := json.Marshal(msg.Usage)
		if err != nil {
			return err
		}
		usageJSON = string(data)
	}
	// Prefer the message's real CreatedAt when available; fall back to the caller-supplied
	// session-level timestamp for legacy messages without one.
	createdMS := int64(msg.CreatedAt)
	if createdMS == 0 {
		createdMS = int64(createdAt)
	}
	// Persist the message's stable ID and Seq alongside the existing ordinal/created_at_ms so the
	// web UI gets a durable ordering key and identity on reload.
	_, err = exec.ExecContext(ctx, `INSERT INTO session_messages(workspace_root, session_id, ordinal, role, blocks_json, usage_json, created_at_ms, id, seq) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`, workspaceRoot, id, ordinal, string(msg.Role), string(blocksJSON), usageJSON, createdMS, msg.ID, msg.Seq)
	return err
}

// ensureSessionRow implements the ensure session row operation.
func ensureSessionRow(ctx context.Context, exec execer, workspaceRoot string, id string) error {
	now := nowMS()
	_, err := exec.ExecContext(ctx, `INSERT INTO sessions(workspace_root, session_id, created_at_ms, updated_at_ms, status) VALUES(?, ?, ?, ?, 'saved') ON CONFLICT(workspace_root, session_id) DO NOTHING`, workspaceRoot, id, now, now)
	return err
}

// nextMessageOrdinal implements the next message ordinal operation.
func nextMessageOrdinal(ctx context.Context, q queryRower, workspaceRoot string, id string) (int, error) {
	var ordinal sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT MAX(ordinal) + 1 FROM session_messages WHERE workspace_root = ? AND session_id = ?`, workspaceRoot, id).Scan(&ordinal); err != nil {
		return 0, err
	}
	if !ordinal.Valid {
		return 0, nil
	}
	return int(ordinal.Int64), nil
}

// nextPromptOrdinal implements the next prompt ordinal operation.
func nextPromptOrdinal(ctx context.Context, q queryRower, workspaceRoot string, id string) (int, error) {
	var ordinal sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT MAX(ordinal) + 1 FROM session_prompt_history WHERE workspace_root = ? AND session_id = ?`, workspaceRoot, id).Scan(&ordinal); err != nil {
		return 0, err
	}
	if !ordinal.Valid {
		return 0, nil
	}
	return int(ordinal.Int64), nil
}

// Repository.messageCount implements the message count operation for the Repository receiver.
func (r *Repository) messageCount(ctx context.Context, workspaceRoot string, id string) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM session_messages WHERE workspace_root = ? AND session_id = ?`, workspaceRoot, id).Scan(&count)
	return count, err
}

// Repository.latestSessionID implements the latest session id operation for the Repository receiver.
func (r *Repository) latestSessionID(ctx context.Context, workspaceRoot string) (string, error) {
	var id string
	err := r.db.QueryRowContext(ctx, `SELECT session_id FROM sessions WHERE workspace_root = ? AND archived_at_ms = 0 ORDER BY updated_at_ms DESC, session_id DESC LIMIT 1`, workspaceRoot).Scan(&id)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("no sessions found")
	}
	return id, err
}

// marshalOptional implements the marshal optional operation.
func marshalOptional(value any) (string, error) {
	if value == nil {
		return "", nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// sessionTitle implements the session title operation.
func sessionTitle(sess *sessionpkg.Session, fallback string) string {
	if sess == nil {
		return fallback
	}
	if title := strings.TrimSpace(sess.Title); title != "" {
		return title
	}
	for _, msg := range sess.Messages {
		if msg.Role == types.MessageRoleUser && persist.IsUserVisibleSummaryMessage(msg) {
			return compactText(strings.TrimSpace(msg.TextContent()), 72)
		}
	}
	for _, msg := range sess.Messages {
		if persist.IsUserVisibleSummaryMessage(msg) {
			return compactText(strings.TrimSpace(msg.TextContent()), 72)
		}
	}
	return fallback
}

// sessionPreview implements the session preview operation.
func sessionPreview(sess *sessionpkg.Session) string {
	if sess == nil {
		return ""
	}
	for i := len(sess.Messages) - 1; i >= 0; i-- {
		msg := sess.Messages[i]
		if msg.Role != types.MessageRoleUser {
			continue
		}
		if persist.IsUserVisibleSummaryMessage(msg) {
			return compactText(strings.TrimSpace(msg.TextContent()), 160)
		}
	}
	return ""
}

// sessionRoleCounts implements the session role counts operation.
func sessionRoleCounts(sess *sessionpkg.Session) (int, int) {
	if sess == nil {
		return 0, 0
	}
	userCount := 0
	assistantCount := 0
	for _, message := range sess.Messages {
		if !persist.IsUserVisibleSummaryMessage(message) {
			continue
		}
		switch message.Role {
		case types.MessageRoleUser:
			userCount++
		case types.MessageRoleAssistant:
			assistantCount++
		}
	}
	return userCount, assistantCount
}

// compactText implements the compact text operation.
func compactText(text string, max int) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if max <= 0 || len(runes) <= max {
		return text
	}
	if max <= 3 {
		return string(runes[:max])
	}
	return strings.TrimSpace(string(runes[:max-3])) + "..."
}

// nowMS implements the now ms operation.
func nowMS() uint64 {
	return uint64(time.Now().UnixMilli())
}

// sourceModifiedEpochMS implements the source modified epoch ms operation.
func sourceModifiedEpochMS(uri string) uint64 {
	path := strings.TrimSpace(uri)
	path = strings.TrimPrefix(path, "file://")
	if path == "" {
		return 0
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return uint64(info.ModTime().UnixMilli())
}

// boolInt implements the bool int operation.
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// isLatestAlias implements the is latest alias operation.
func isLatestAlias(alias string) bool {
	switch strings.ToLower(strings.TrimSpace(alias)) {
	case "latest", "last", "recent":
		return true
	default:
		return false
	}
}
