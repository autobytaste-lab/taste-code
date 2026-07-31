// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package badger

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

var _ persist.Repository = (*Repository)(nil)

const (
	schemaVersion            = 1
	defaultOperationDeadline = 30 * time.Second
	statusSaved              = "saved"
	statusArchived           = "archived"
)

// Repository stores sessions in Badger for one workspace.
type Repository struct {
	store         *kvstore.Store
	workspaceRoot string
	workspaceID   string
	uri           string
	ownedStore    bool
	locks         sessionLockSet
}

type sessionLockSet struct {
	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

func (s *sessionLockSet) lock(sessionID string) func() {
	key := strings.TrimSpace(sessionID)
	if key == "" {
		key = "__repository__"
	}
	s.mu.Lock()
	if s.locks == nil {
		s.locks = map[string]*sync.Mutex{}
	}
	lock := s.locks[key]
	if lock == nil {
		lock = &sync.Mutex{}
		s.locks[key] = lock
	}
	s.mu.Unlock()

	lock.Lock()
	return lock.Unlock
}

type sessionMeta struct {
	Version        uint32                             `json:"version"`
	SessionID      string                             `json:"session_id"`
	WorkspaceRoot  string                             `json:"workspace_root"`
	CreatedAtMS    uint64                             `json:"created_at_ms"`
	UpdatedAtMS    uint64                             `json:"updated_at_ms"`
	Title          string                             `json:"title,omitempty"`
	Model          string                             `json:"model,omitempty"`
	Compaction     *sessionpkg.SessionCompaction      `json:"compaction,omitempty"`
	Fork           *sessionpkg.SessionFork            `json:"fork,omitempty"`
	AutoByTaste    *sessionpkg.AutoByTastetate        `json:"AutoByTaste,omitempty"`
	WorkflowPrompt *sessionpkg.WorkflowPromptMetadata `json:"workflow_prompt,omitempty"`
	Status         string                             `json:"status"`
	ArchivedAtMS   uint64                             `json:"archived_at_ms,omitempty"`
	MessageCount   int                                `json:"message_count"`
	PromptCount    int                                `json:"prompt_count"`
}

type messageRecord struct {
	Role        string               `json:"role"`
	Blocks      []types.ContentBlock `json:"blocks"`
	Usage       *types.TokenUsage    `json:"usage,omitempty"`
	CreatedAtMS uint64               `json:"created_at_ms,omitempty"`
	ID          string               `json:"id,omitempty"`
	Seq         int64                `json:"seq,omitempty"`
}

type promptRecord struct {
	TimestampMS uint64 `json:"timestamp_ms"`
	Text        string `json:"text"`
}

type sourceRecord struct {
	WorkspaceRoot   string `json:"workspace_root"`
	SessionID       string `json:"session_id"`
	Backend         string `json:"backend"`
	URI             string `json:"uri"`
	ModifiedEpochMS uint64 `json:"modified_epoch_ms"`
	Rotated         bool   `json:"rotated"`
}

// ImportResult summarizes an import from another repository into Badger.
type ImportResult struct {
	Imported int
	Skipped  int
	Sources  int
}

// SourceRecord records the source location used to import a logical session.
type SourceRecord = sourceRecord

// Open opens or creates a Badger session repository at path for workspaceRoot.
func Open(path string, workspaceRoot string) (*Repository, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("badger session path is required")
	}
	store, err := kvstore.Open(path)
	if err != nil {
		return nil, err
	}
	repo, err := New(store, workspaceRoot, path)
	if err != nil {
		_ = store.Close()
		return nil, err
	}
	repo.ownedStore = true
	return repo, nil
}

// OpenDefault opens the default user-global Badger session repository.
func OpenDefault(workspaceRoot string) (*Repository, error) {
	path, err := DefaultPath()
	if err != nil {
		return nil, err
	}
	return Open(path, workspaceRoot)
}

// DefaultPath returns the default user-global Badger sessions directory.
func DefaultPath() (string, error) {
	if path := strings.TrimSpace(os.Getenv("TASTECODE_SESSION_PERSISTENCE_BADGER_PATH")); path != "" {
		return expandHome(path), nil
	}
	if stateDir := strings.TrimSpace(os.Getenv("TASTECODE_STATE_DIR")); stateDir != "" {
		return filepath.Join(expandHome(stateDir), "badger-sessions-web"), nil
	}
	if configHome := strings.TrimSpace(os.Getenv("TASTECODE_CONFIG_HOME")); configHome != "" {
		return filepath.Join(expandHome(configHome), "badger-sessions-web"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(".tastecode", "badger-sessions-web"), nil
	}
	return filepath.Join(home, ".tastecode", "badger-sessions-web"), nil
}

func expandHome(path string) string {
	path = strings.TrimSpace(path)
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			return home
		}
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			return filepath.Join(home, strings.TrimPrefix(path, "~/"))
		}
	}
	return path
}

// New wraps an existing kvstore.Store as a session repository.
func New(store *kvstore.Store, workspaceRoot string, uri string) (*Repository, error) {
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if workspaceRoot == "" {
		return nil, fmt.Errorf("workspace root is required")
	}
	workspaceID := workspaceID(workspaceRoot)
	repo := &Repository{store: store, workspaceRoot: workspaceRoot, workspaceID: workspaceID, uri: strings.TrimSpace(uri)}
	if err := repo.ready(context.Background()); err != nil {
		return nil, err
	}
	_ = repo.store.Put(repo.namespace("meta"), "workspace-path", []byte(workspaceRoot))
	return repo, nil
}

// Close closes the underlying store only when this repository opened it.
func (r *Repository) Close() error {
	if r == nil || !r.ownedStore || r.store == nil {
		return nil
	}
	return r.store.Close()
}

// Create creates and snapshots a new Badger-backed session.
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
			latestID, err := r.latestSessionID(ctx)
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
	sess, err := r.loadByID(ctx, r.workspaceRoot, id, false)
	if err != nil {
		return persist.LoadedSession{}, err
	}
	return persist.LoadedSession{Handle: r.handle(r.workspaceRoot, sess.SessionID), Session: sess}, nil
}

// List lists sessions for the requested workspace.
func (r *Repository) List(ctx context.Context, query persist.ListSessionsQuery) ([]persist.SessionSummary, error) {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return nil, err
	}
	if !workspaceMatches(query.WorkspaceRoot, r.workspaceRoot) {
		return []persist.SessionSummary{}, nil
	}
	metas, err := r.listMetas()
	if err != nil {
		return nil, err
	}
	out := make([]persist.SessionSummary, 0, len(metas))
	for _, meta := range metas {
		if meta.ArchivedAtMS > 0 && !query.IncludeArchived {
			continue
		}
		summary := persist.SessionSummary{
			ID:                  meta.SessionID,
			WorkspaceRoot:       r.workspaceRoot,
			CreatedAtMS:         meta.CreatedAtMS,
			UpdatedAtMS:         meta.UpdatedAtMS,
			ModifiedEpochMillis: meta.UpdatedAtMS,
			MessageCount:        meta.MessageCount,
			Title:               meta.Title,
			Active:              query.ActiveSessionID != "" && query.ActiveSessionID == meta.SessionID,
			Status:              meta.Status,
		}
		if meta.Fork != nil && meta.Fork.ParentSessionID != "" {
			summary.ParentSessionID = &meta.Fork.ParentSessionID
			summary.BranchName = meta.Fork.BranchName
		}
		if meta.ArchivedAtMS > 0 {
			summary.Status = statusArchived
		} else if summary.Active {
			summary.Status = "active"
		} else if summary.Status == "" {
			summary.Status = statusSaved
		}
		if sess, loadErr := r.loadByID(ctx, r.workspaceRoot, meta.SessionID, query.IncludeArchived); loadErr == nil {
			summary.Preview = sessionPreview(sess)
			summary.UserMessageCount, summary.AssistantMessageCount = sessionRoleCounts(sess)
			if summary.Title == "" {
				summary.Title = sessionTitle(sess, meta.SessionID)
			}
		}
		out = append(out, summary)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].UpdatedAtMS == out[j].UpdatedAtMS {
			return out[i].ID > out[j].ID
		}
		return out[i].UpdatedAtMS > out[j].UpdatedAtMS
	})
	if query.Limit > 0 && len(out) > query.Limit {
		out = out[:query.Limit]
	}
	return out, nil
}

// SaveSnapshot replaces the full session state.
func (r *Repository) SaveSnapshot(ctx context.Context, handle persist.SessionHandle, sess *sessionpkg.Session) error {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return err
	}
	if sess == nil {
		return fmt.Errorf("session is nil")
	}
	id := strings.TrimSpace(sess.SessionID)
	if id == "" {
		return fmt.Errorf("session id is required")
	}
	unlock := r.locks.lock(id)
	defer unlock()
	workspaceRoot := r.queryWorkspace(handle.WorkspaceRoot)
	if workspaceRoot == "" {
		workspaceRoot = sess.WorkspaceRoot()
	}
	workspaceRoot = r.queryWorkspace(workspaceRoot)
	meta := sessionMeta{
		Version:        schemaVersion,
		SessionID:      id,
		WorkspaceRoot:  workspaceRoot,
		CreatedAtMS:    sess.CreatedAtMS,
		UpdatedAtMS:    sess.UpdatedAtMS,
		Title:          strings.TrimSpace(sess.Title),
		Model:          strings.TrimSpace(sess.Model),
		Compaction:     sess.Compaction,
		Fork:           sess.ForkInfo,
		AutoByTaste:    sess.AutoByTaste,
		WorkflowPrompt: sess.WorkflowPrompt,
		Status:         statusSaved,
		MessageCount:   len(sess.Messages),
		PromptCount:    len(sess.PromptHistory),
	}
	if meta.CreatedAtMS == 0 {
		meta.CreatedAtMS = nowMS()
	}
	if meta.UpdatedAtMS == 0 {
		meta.UpdatedAtMS = meta.CreatedAtMS
	}
	if err := r.deleteSessionChildren(id); err != nil {
		return err
	}
	for i, msg := range sess.Messages {
		rec := messageRecord{Role: string(msg.Role), Blocks: msg.Blocks, Usage: msg.Usage, CreatedAtMS: meta.UpdatedAtMS, ID: msg.ID, Seq: msg.Seq}
		if err := r.putJSON(r.namespace("messages"), ordinalKey(id, i), rec); err != nil {
			return err
		}
	}
	for i, entry := range sess.PromptHistory {
		rec := promptRecord{TimestampMS: entry.TimestampMS, Text: entry.Text}
		if err := r.putJSON(r.namespace("prompts"), ordinalKey(id, i), rec); err != nil {
			return err
		}
	}
	if err := r.putMeta(meta); err != nil {
		return err
	}
	sess.WithWorkspaceRoot(workspaceRoot)
	return nil
}

// AppendMessage appends a single message.
func (r *Repository) AppendMessage(ctx context.Context, handle persist.SessionHandle, msg types.ConversationMessage) error {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return err
	}
	workspaceRoot := r.handleWorkspace(handle)
	id := strings.TrimSpace(handle.ID)
	if id == "" {
		return fmt.Errorf("session handle must include an id")
	}
	unlock := r.locks.lock(id)
	defer unlock()
	meta, err := r.getOrCreateMeta(workspaceRoot, id)
	if err != nil {
		return err
	}
	now := nowMS()
	rec := messageRecord{Role: string(msg.Role), Blocks: msg.Blocks, Usage: msg.Usage, CreatedAtMS: now, ID: msg.ID, Seq: msg.Seq}
	if err := r.putJSON(r.namespace("messages"), ordinalKey(id, meta.MessageCount), rec); err != nil {
		return err
	}
	meta.MessageCount++
	meta.UpdatedAtMS = now
	meta.Status = statusSaved
	meta.ArchivedAtMS = 0
	return r.putMeta(meta)
}

// AppendPrompt appends a prompt-history entry.
func (r *Repository) AppendPrompt(ctx context.Context, handle persist.SessionHandle, entry sessionpkg.SessionPromptEntry) error {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return err
	}
	workspaceRoot := r.handleWorkspace(handle)
	id := strings.TrimSpace(handle.ID)
	if id == "" {
		return fmt.Errorf("session handle must include an id")
	}
	unlock := r.locks.lock(id)
	defer unlock()
	if entry.TimestampMS == 0 {
		entry.TimestampMS = nowMS()
	}
	meta, err := r.getOrCreateMeta(workspaceRoot, id)
	if err != nil {
		return err
	}
	rec := promptRecord{TimestampMS: entry.TimestampMS, Text: entry.Text}
	if err := r.putJSON(r.namespace("prompts"), ordinalKey(id, meta.PromptCount), rec); err != nil {
		return err
	}
	meta.PromptCount++
	meta.UpdatedAtMS = entry.TimestampMS
	meta.Status = statusSaved
	meta.ArchivedAtMS = 0
	return r.putMeta(meta)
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
	id := strings.TrimSpace(handle.ID)
	unlock := r.locks.lock(id)
	defer unlock()
	meta, found, err := r.getMeta(id)
	if err != nil || !found {
		return err
	}
	meta.Status = statusArchived
	meta.ArchivedAtMS = nowMS()
	return r.putMeta(meta)
}

// Delete removes a session and its records.
func (r *Repository) Delete(ctx context.Context, handle persist.SessionHandle) error {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return err
	}
	id := strings.TrimSpace(handle.ID)
	unlock := r.locks.lock(id)
	defer unlock()
	return r.deleteSession(id)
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
		if err := r.Delete(ctx, persist.SessionHandle{ID: summary.ID, WorkspaceRoot: summary.WorkspaceRoot, Backend: persist.BackendBadger}); err != nil {
			return err
		}
	}
	return nil
}

// ImportFrom snapshots all active sessions from source into this repository.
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
		sessionID := strings.TrimSpace(loaded.Session.SessionID)
		if sessionID == "" {
			result.Skipped++
			continue
		}
		if existing, found, err := r.getMeta(sessionID); err != nil {
			return result, err
		} else if found && !importSnapshotIsNewer(existing, loaded.Session) {
			result.Skipped++
			continue
		}
		handle := r.handle(workspaceRoot, sessionID)
		if err := r.SaveSnapshot(ctx, handle, loaded.Session); err != nil {
			return result, err
		}
		result.Imported++
		if uri := strings.TrimSpace(loaded.Handle.URI); uri != "" {
			record := sourceRecord{WorkspaceRoot: workspaceRoot, SessionID: loaded.Session.SessionID, Backend: loaded.Handle.Backend, URI: uri, ModifiedEpochMS: sourceModifiedEpochMS(uri), Rotated: strings.Contains(filepath.Base(uri), ".rot-")}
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

// RecordSource upserts source metadata for an imported session.
func (r *Repository) RecordSource(ctx context.Context, record sourceRecord) error {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return err
	}
	id := strings.TrimSpace(record.SessionID)
	uri := strings.TrimSpace(record.URI)
	backend := strings.TrimSpace(record.Backend)
	if id == "" || uri == "" || backend == "" {
		return nil
	}
	unlock := r.locks.lock(id)
	defer unlock()
	record.WorkspaceRoot = r.queryWorkspace(record.WorkspaceRoot)
	return r.putJSON(r.namespace("sources"), id+"/"+hashString(uri), record)
}

// Sources returns recorded import sources for a logical session.
func (r *Repository) Sources(ctx context.Context, workspaceRoot string, sessionID string) ([]sourceRecord, error) {
	ctx, cancel := withDefaultOperationDeadline(ctx)
	defer cancel()
	if err := r.ready(ctx); err != nil {
		return nil, err
	}
	if !workspaceMatches(workspaceRoot, r.workspaceRoot) {
		return []sourceRecord{}, nil
	}
	entries, err := r.store.List(r.namespace("sources"))
	if err != nil {
		return nil, err
	}
	prefix := strings.TrimSpace(sessionID) + "/"
	var out []sourceRecord
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Key, prefix) {
			continue
		}
		var record sourceRecord
		if err := json.Unmarshal(entry.Value, &record); err != nil {
			return nil, err
		}
		out = append(out, record)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].URI < out[j].URI })
	return out, nil
}

func (r *Repository) loadByID(ctx context.Context, workspaceRoot string, id string, includeArchived bool) (*sessionpkg.Session, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	meta, found, err := r.getMeta(id)
	if err != nil {
		return nil, err
	}
	if !found || !workspaceMatches(workspaceRoot, meta.WorkspaceRoot) {
		return nil, fmt.Errorf("session not found: %s", id)
	}
	if meta.ArchivedAtMS > 0 && !includeArchived {
		return nil, fmt.Errorf("session not found: %s", id)
	}
	sess := &sessionpkg.Session{Version: 1, SessionID: id, CreatedAtMS: meta.CreatedAtMS, UpdatedAtMS: meta.UpdatedAtMS, Title: meta.Title, Model: meta.Model, Compaction: meta.Compaction, ForkInfo: meta.Fork, AutoByTaste: meta.AutoByTaste, WorkflowPrompt: meta.WorkflowPrompt, Messages: []types.ConversationMessage{}}
	sess.WithWorkspaceRoot(r.workspaceRoot)
	messages, err := r.loadMessages(id)
	if err != nil {
		return nil, err
	}
	sess.Messages = sessionpkg.RepairMalformedMessages(messages)
	prompts, err := r.loadPrompts(id)
	if err != nil {
		return nil, err
	}
	sess.PromptHistory = prompts
	return sess, nil
}

func (r *Repository) loadMessages(id string) ([]types.ConversationMessage, error) {
	entries, err := r.store.List(r.namespace("messages"))
	if err != nil {
		return nil, err
	}
	prefix := strings.TrimSpace(id) + "/"
	filtered := make([]kvstore.Entry, 0)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Key, prefix) {
			filtered = append(filtered, entry)
		}
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].Key < filtered[j].Key })
	messages := make([]types.ConversationMessage, 0, len(filtered))
	for _, entry := range filtered {
		var rec messageRecord
		if err := json.Unmarshal(entry.Value, &rec); err != nil {
			return nil, err
		}
		msg := types.ConversationMessage{ID: rec.ID, Seq: rec.Seq, CreatedAt: int64(rec.CreatedAtMS), Role: types.MessageRole(rec.Role), Blocks: rec.Blocks, Usage: rec.Usage}
		messages = append(messages, msg)
	}
	return messages, nil
}

func (r *Repository) loadPrompts(id string) ([]sessionpkg.SessionPromptEntry, error) {
	entries, err := r.store.List(r.namespace("prompts"))
	if err != nil {
		return nil, err
	}
	prefix := strings.TrimSpace(id) + "/"
	filtered := make([]kvstore.Entry, 0)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Key, prefix) {
			filtered = append(filtered, entry)
		}
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].Key < filtered[j].Key })
	prompts := make([]sessionpkg.SessionPromptEntry, 0, len(filtered))
	for _, entry := range filtered {
		var rec promptRecord
		if err := json.Unmarshal(entry.Value, &rec); err != nil {
			return nil, err
		}
		prompts = append(prompts, sessionpkg.SessionPromptEntry{TimestampMS: rec.TimestampMS, Text: rec.Text})
	}
	return prompts, nil
}

func (r *Repository) getOrCreateMeta(workspaceRoot string, id string) (sessionMeta, error) {
	meta, found, err := r.getMeta(id)
	if err != nil {
		return sessionMeta{}, err
	}
	if found {
		return meta, nil
	}
	now := nowMS()
	return sessionMeta{Version: schemaVersion, SessionID: id, WorkspaceRoot: r.queryWorkspace(workspaceRoot), CreatedAtMS: now, UpdatedAtMS: now, Status: statusSaved}, nil
}

func (r *Repository) getMeta(id string) (sessionMeta, bool, error) {
	data, found, err := r.store.Get(r.namespace("sessions"), strings.TrimSpace(id))
	if err != nil || !found {
		return sessionMeta{}, false, err
	}
	var meta sessionMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return sessionMeta{}, false, err
	}
	if meta.Status == "" {
		meta.Status = statusSaved
	}
	return meta, true, nil
}

func (r *Repository) putMeta(meta sessionMeta) error {
	if meta.Status == "" {
		meta.Status = statusSaved
	}
	return r.putJSON(r.namespace("sessions"), meta.SessionID, meta)
}

func (r *Repository) listMetas() ([]sessionMeta, error) {
	entries, err := r.store.List(r.namespace("sessions"))
	if err != nil {
		return nil, err
	}
	metas := make([]sessionMeta, 0, len(entries))
	for _, entry := range entries {
		if entry.Key == "workspace-path" {
			continue
		}
		var meta sessionMeta
		if err := json.Unmarshal(entry.Value, &meta); err != nil {
			return nil, err
		}
		if meta.Status == "" {
			meta.Status = statusSaved
		}
		metas = append(metas, meta)
	}
	return metas, nil
}

func (r *Repository) latestSessionID(ctx context.Context) (string, error) {
	if err := contextErr(ctx); err != nil {
		return "", err
	}
	summaries, err := r.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: r.workspaceRoot})
	if err != nil {
		return "", err
	}
	if len(summaries) == 0 {
		return "", fmt.Errorf("no sessions found")
	}
	return summaries[0].ID, nil
}

func (r *Repository) deleteSession(id string) error {
	if id == "" {
		return nil
	}
	if err := r.deleteSessionChildren(id); err != nil {
		return err
	}
	if err := r.deleteSources(id); err != nil {
		return err
	}
	return r.store.Delete(r.namespace("sessions"), id)
}

func (r *Repository) deleteSessionChildren(id string) error {
	if err := r.deleteWithPrefix(r.namespace("messages"), id+"/"); err != nil {
		return err
	}
	return r.deleteWithPrefix(r.namespace("prompts"), id+"/")
}

func (r *Repository) deleteSources(id string) error {
	return r.deleteWithPrefix(r.namespace("sources"), id+"/")
}

func (r *Repository) deleteWithPrefix(namespace string, prefix string) error {
	entries, err := r.store.List(namespace)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Key, prefix) {
			if err := r.store.Delete(namespace, entry.Key); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Repository) putJSON(namespace string, key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return r.store.Put(namespace, key, data)
}

func (r *Repository) namespace(part string) string {
	return "session/v1/workspace/" + r.workspaceID + "/" + strings.Trim(part, "/")
}

func (r *Repository) queryWorkspace(workspaceRoot string) string {
	if strings.TrimSpace(workspaceRoot) != "" {
		return strings.TrimSpace(workspaceRoot)
	}
	return strings.TrimSpace(r.workspaceRoot)
}

func (r *Repository) handleWorkspace(handle persist.SessionHandle) string {
	return r.queryWorkspace(handle.WorkspaceRoot)
}

func (r *Repository) handle(workspaceRoot string, id string) persist.SessionHandle {
	return persist.SessionHandle{ID: id, WorkspaceRoot: workspaceRoot, Backend: persist.BackendBadger, URI: r.uri}
}

func (r *Repository) ready(ctx context.Context) error {
	if r == nil || r.store == nil {
		return fmt.Errorf("badger session repository is not configured")
	}
	return contextErr(ctx)
}

func withDefaultOperationDeadline(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx = contextOrBackground(ctx)
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, defaultOperationDeadline)
}

func contextOrBackground(ctx context.Context) context.Context {
	if ctx != nil {
		return ctx
	}
	return context.Background()
}

func contextErr(ctx context.Context) error {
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

func workspaceID(workspaceRoot string) string {
	cleaned := filepath.Clean(strings.TrimSpace(workspaceRoot))
	sum := sha256.Sum256([]byte(cleaned))
	return hex.EncodeToString(sum[:])
}

func workspaceMatches(requested string, repoWorkspace string) bool {
	return strings.TrimSpace(requested) == "" || filepath.Clean(strings.TrimSpace(requested)) == filepath.Clean(strings.TrimSpace(repoWorkspace))
}

func importSnapshotIsNewer(existing sessionMeta, incoming *sessionpkg.Session) bool {
	if incoming == nil {
		return false
	}
	incomingUpdated := incoming.UpdatedAtMS
	if incomingUpdated == 0 {
		incomingUpdated = incoming.CreatedAtMS
	}
	if incomingUpdated > existing.UpdatedAtMS {
		return true
	}
	if incomingUpdated < existing.UpdatedAtMS {
		return false
	}
	if len(incoming.Messages) > existing.MessageCount {
		return true
	}
	if len(incoming.Messages) < existing.MessageCount {
		return false
	}
	return len(incoming.PromptHistory) > existing.PromptCount
}

func ordinalKey(id string, ordinal int) string {
	return fmt.Sprintf("%s/%020d", strings.TrimSpace(id), ordinal)
}

func hashString(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func nowMS() uint64 {
	return uint64(time.Now().UnixMilli())
}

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

func isLatestAlias(alias string) bool {
	switch strings.ToLower(strings.TrimSpace(alias)) {
	case "latest", "last", "recent":
		return true
	default:
		return false
	}
}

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

func compactText(text string, max int) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if max <= 0 || len(runes) <= max {
		return text
	}
	if max < 3 {
		return string(runes[:max])
	}
	return strings.TrimSpace(string(runes[:max-3])) + "..."
}
