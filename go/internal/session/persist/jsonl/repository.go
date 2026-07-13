// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package jsonl adapts the existing JSONL SessionStore to the persist.Repository
// interface.
package jsonl

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

var _ persist.Repository = (*Repository)(nil)

// Repository stores sessions as JSONL files through session.SessionStore.
type Repository struct {
	store *sessionpkg.SessionStore
}

// New wraps an existing JSONL session store.
func New(store *sessionpkg.SessionStore) *Repository {
	return &Repository{store: store}
}

// FromCwd creates a JSONL repository rooted at the workspace cwd.
func FromCwd(cwd string) (*Repository, error) {
	store, err := sessionpkg.FromCwd(cwd)
	if err != nil {
		return nil, err
	}
	return New(store), nil
}

// FromDataDir creates a JSONL repository using an explicit data directory.
func FromDataDir(dataDir string, workspaceRoot string) (*Repository, error) {
	store, err := sessionpkg.FromDataDir(dataDir, workspaceRoot)
	if err != nil {
		return nil, err
	}
	return New(store), nil
}

// Store returns the wrapped legacy store for compatibility call sites.
func (r *Repository) Store() *sessionpkg.SessionStore {
	if r == nil {
		return nil
	}
	return r.store
}

// Handle converts a legacy JSONL session handle into a backend-neutral handle.
func (r *Repository) Handle(handle sessionpkg.SessionHandle) persist.SessionHandle {
	workspaceRoot := ""
	if r != nil && r.store != nil {
		workspaceRoot = r.store.WorkspaceRoot()
	}
	return jsonlHandle(workspaceRoot, handle)
}

// Create creates and snapshots a new JSONL-backed session.
func (r *Repository) Create(ctx context.Context, req persist.CreateSessionRequest) (persist.LoadedSession, error) {
	if err := r.ready(ctx); err != nil {
		return persist.LoadedSession{}, err
	}
	if err := r.requireWorkspace(req.WorkspaceRoot); err != nil {
		return persist.LoadedSession{}, err
	}

	sess := sessionpkg.New().WithWorkspaceRoot(r.store.WorkspaceRoot())
	if id := strings.TrimSpace(req.SessionID); id != "" {
		sess.SessionID = id
	}
	sess.Title = strings.TrimSpace(req.Title)
	sess.Model = strings.TrimSpace(req.Model)

	handle := r.store.CreateHandle(sess.SessionID)
	sess.WithPersistencePath(handle.Path)
	if err := sess.SaveToPath(handle.Path); err != nil {
		return persist.LoadedSession{}, err
	}
	return persist.LoadedSession{
		Handle:  jsonlHandle(r.store.WorkspaceRoot(), handle),
		Session: sess,
	}, nil
}

// Load resolves and loads a logical JSONL session.
func (r *Repository) Load(ctx context.Context, ref persist.SessionRef) (persist.LoadedSession, error) {
	if err := r.ready(ctx); err != nil {
		return persist.LoadedSession{}, err
	}
	reference, err := referenceString(ref)
	if err != nil {
		return persist.LoadedSession{}, err
	}
	loaded, err := r.store.LoadSession(reference)
	if err != nil {
		return persist.LoadedSession{}, err
	}
	return persist.LoadedSession{
		Handle:  jsonlHandle(r.store.WorkspaceRoot(), loaded.Handle),
		Session: loaded.Session,
	}, nil
}

// List returns logical JSONL sessions, grouped across rotated files.
func (r *Repository) List(ctx context.Context, query persist.ListSessionsQuery) ([]persist.SessionSummary, error) {
	if err := r.ready(ctx); err != nil {
		return nil, err
	}
	if !workspaceMatches(query.WorkspaceRoot, r.store.WorkspaceRoot()) {
		return []persist.SessionSummary{}, nil
	}
	summaries, err := r.store.ListSessions()
	if err != nil {
		return nil, err
	}
	out := make([]persist.SessionSummary, 0, len(summaries))
	for _, summary := range summaries {
		item := persist.SessionSummary{
			ID:                  summary.ID,
			WorkspaceRoot:       r.store.WorkspaceRoot(),
			UpdatedAtMS:         summary.UpdatedAtMS,
			ModifiedEpochMillis: summary.ModifiedEpochMillis,
			MessageCount:        summary.MessageCount,
			ParentSessionID:     summary.ParentSessionID,
			BranchName:          summary.BranchName,
			Active:              query.ActiveSessionID != "" && summary.ID == query.ActiveSessionID,
			Status:              "saved",
		}
		if item.Active {
			item.Status = "active"
		}
		if loaded, loadErr := r.store.LoadSession(summary.ID); loadErr == nil {
			item.CreatedAtMS = loaded.Session.CreatedAtMS
			item.UpdatedAtMS = loaded.Session.UpdatedAtMS
			item.Title = sessionTitle(loaded.Session, summary.ID)
			item.Preview = sessionPreview(loaded.Session)
			item.UserMessageCount, item.AssistantMessageCount = sessionRoleCounts(loaded.Session)
		}
		out = append(out, item)
	}
	if query.Limit > 0 && len(out) > query.Limit {
		out = out[:query.Limit]
	}
	return out, nil
}

// SaveSnapshot writes the full session state through the JSONL store.
func (r *Repository) SaveSnapshot(ctx context.Context, handle persist.SessionHandle, sess *sessionpkg.Session) error {
	if err := r.ready(ctx); err != nil {
		return err
	}
	if sess == nil {
		return fmt.Errorf("session is nil")
	}
	managed := r.managedHandle(handle, sess.SessionID)
	if managed.ID == "" {
		managed.ID = sess.SessionID
	}
	if managed.Path == "" {
		managed = r.store.CreateHandle(managed.ID)
	}
	sess.WithWorkspaceRoot(r.store.WorkspaceRoot()).WithPersistencePath(managed.Path)
	return sess.SaveToPath(managed.Path)
}

// AppendMessage appends a single message to JSONL storage.
func (r *Repository) AppendMessage(ctx context.Context, handle persist.SessionHandle, msg types.ConversationMessage) error {
	sess, managed, err := r.sessionForAppend(ctx, handle)
	if err != nil {
		return err
	}
	if err := sess.PushMessage(msg); err != nil {
		return err
	}
	return sess.SaveToPath(managed.Path)
}

// AppendPrompt appends one prompt history entry. JSONL currently persists this
// by snapshot so caller-supplied timestamps are preserved.
func (r *Repository) AppendPrompt(ctx context.Context, handle persist.SessionHandle, entry sessionpkg.SessionPromptEntry) error {
	sess, managed, err := r.sessionForAppend(ctx, handle)
	if err != nil {
		return err
	}
	if entry.TimestampMS == 0 {
		entry.TimestampMS = uint64(time.Now().UnixMilli())
	}
	sess.PromptHistory = append(sess.PromptHistory, entry)
	if entry.TimestampMS > sess.UpdatedAtMS {
		sess.UpdatedAtMS = entry.TimestampMS
	}
	return sess.SaveToPath(managed.Path)
}

// Fork creates a new JSONL session fork in the same workspace namespace.
func (r *Repository) Fork(ctx context.Context, handle persist.SessionHandle, req persist.ForkSessionRequest) (persist.LoadedSession, error) {
	if err := r.ready(ctx); err != nil {
		return persist.LoadedSession{}, err
	}
	loaded, err := r.loadForHandle(ctx, handle)
	if err != nil {
		return persist.LoadedSession{}, err
	}
	branchName := strings.TrimSpace(req.BranchName)
	var branch *string
	if branchName != "" {
		branch = &branchName
	}
	forked, err := r.store.ForkSession(loaded.Session, branch)
	if err != nil {
		return persist.LoadedSession{}, err
	}
	return persist.LoadedSession{
		Handle:  jsonlHandle(r.store.WorkspaceRoot(), forked.Handle),
		Session: forked.Session,
	}, nil
}

// Archive moves all known JSONL files for a session into the repository archive.
func (r *Repository) Archive(ctx context.Context, handle persist.SessionHandle) error {
	if err := r.ready(ctx); err != nil {
		return err
	}
	paths, err := r.familyPaths(handle)
	if err != nil {
		return err
	}
	for _, path := range paths {
		if err := checkContext(ctx); err != nil {
			return err
		}
		target := r.archivePath(path)
		if _, err := archiveFile(path, target); err != nil {
			return err
		}
	}
	return nil
}

// Delete removes all known JSONL files for a session.
func (r *Repository) Delete(ctx context.Context, handle persist.SessionHandle) error {
	if err := r.ready(ctx); err != nil {
		return err
	}
	paths, err := r.familyPaths(handle)
	if err != nil {
		return err
	}
	for _, path := range paths {
		if err := checkContext(ctx); err != nil {
			return err
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// Prune removes older JSONL sessions using the existing retention semantics.
func (r *Repository) Prune(ctx context.Context, query persist.PruneSessionsQuery) error {
	if err := r.ready(ctx); err != nil {
		return err
	}
	return r.store.PruneSessionHistory(query.Limit, query.KeepSessionIDs...)
}

// Repository.ready implements the ready operation for the Repository receiver.
func (r *Repository) ready(ctx context.Context) error {
	if r == nil || r.store == nil {
		return fmt.Errorf("jsonl session repository is not configured")
	}
	return checkContext(ctx)
}

// checkContext implements the check context operation.
func checkContext(ctx context.Context) error {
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

// Repository.requireWorkspace implements the require workspace operation for the Repository receiver.
func (r *Repository) requireWorkspace(workspaceRoot string) error {
	if workspaceRoot == "" || workspaceMatches(workspaceRoot, r.store.WorkspaceRoot()) {
		return nil
	}
	return fmt.Errorf("workspace mismatch: repository %q, request %q", r.store.WorkspaceRoot(), workspaceRoot)
}

// Repository.managedHandle implements the managed handle operation for the Repository receiver.
func (r *Repository) managedHandle(handle persist.SessionHandle, fallbackID string) sessionpkg.SessionHandle {
	id := sessionIDFromPath(strings.TrimSpace(handle.ID))
	if id == "" {
		id = sessionIDFromPath(strings.TrimSpace(fallbackID))
	}
	if id == "" {
		id = strings.TrimSpace(handle.ID)
	}
	if id == "" {
		id = strings.TrimSpace(fallbackID)
	}
	return sessionpkg.SessionHandle{ID: id, Path: handlePath(handle)}
}

// Repository.loadForHandle implements the load for handle operation for the Repository receiver.
func (r *Repository) loadForHandle(ctx context.Context, handle persist.SessionHandle) (persist.LoadedSession, error) {
	if err := r.ready(ctx); err != nil {
		return persist.LoadedSession{}, err
	}
	ref := persist.SessionRef{ID: strings.TrimSpace(handle.ID)}
	if ref.ID == "" {
		ref.URI = handlePath(handle)
		ref.AllowExplicitURI = ref.URI != ""
	}
	return r.Load(ctx, ref)
}

// Repository.sessionForAppend implements the session for append operation for the Repository receiver.
func (r *Repository) sessionForAppend(ctx context.Context, handle persist.SessionHandle) (*sessionpkg.Session, sessionpkg.SessionHandle, error) {
	if err := r.ready(ctx); err != nil {
		return nil, sessionpkg.SessionHandle{}, err
	}
	managed := r.managedHandle(handle, "")
	if managed.ID == "" && managed.Path != "" {
		managed.ID = sessionIDFromPath(managed.Path)
	}
	if managed.ID == "" {
		return nil, sessionpkg.SessionHandle{}, fmt.Errorf("session handle must include an id or URI")
	}
	if managed.Path == "" {
		managed = r.store.CreateHandle(managed.ID)
	}
	if fileExists(managed.Path) {
		loaded, err := r.Load(ctx, persist.SessionRef{ID: managed.ID})
		if err != nil {
			return nil, sessionpkg.SessionHandle{}, err
		}
		loaded.Session.WithWorkspaceRoot(r.store.WorkspaceRoot()).WithPersistencePath(managed.Path)
		return loaded.Session, managed, nil
	}
	sess := sessionpkg.New().WithWorkspaceRoot(r.store.WorkspaceRoot()).WithPersistencePath(managed.Path)
	sess.SessionID = managed.ID
	return sess, managed, nil
}

// Repository.familyPaths implements the family paths operation for the Repository receiver.
func (r *Repository) familyPaths(handle persist.SessionHandle) ([]string, error) {
	id := sessionIDFromPath(strings.TrimSpace(handle.ID))
	if id == "" {
		id = strings.TrimSpace(handle.ID)
	}
	path := handlePath(handle)
	if id == "" && path != "" {
		id = sessionIDFromPath(path)
	}
	if id != "" {
		summaries, err := r.store.ListSessions()
		if err != nil {
			return nil, err
		}
		for _, summary := range summaries {
			if summary.ID == id {
				path = summary.Path
				break
			}
		}
	}
	if id == "" || path == "" {
		return nil, fmt.Errorf("session handle must include an id or URI")
	}
	paths := r.matchingSessionFiles(id, path)
	if len(paths) == 0 {
		return nil, fmt.Errorf("session not found: %s", id)
	}
	return paths, nil
}

// fileExists implements the file exists operation.
func fileExists(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// Repository.matchingSessionFiles implements the matching session files operation for the
// Repository receiver.
func (r *Repository) matchingSessionFiles(id string, canonicalPath string) []string {
	dirs := []string{filepath.Dir(canonicalPath), r.store.SessionsDir()}
	if legacy := legacySessionsRoot(r.store.SessionsDir()); legacy != "" {
		dirs = append(dirs, legacy)
	}
	seenDirs := make(map[string]bool, len(dirs))
	seenPaths := map[string]bool{}
	var out []string
	for _, dir := range dirs {
		dir = filepath.Clean(dir)
		if seenDirs[dir] {
			continue
		}
		seenDirs[dir] = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !matchesSessionFileName(entry.Name(), id) {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			if seenPaths[path] {
				continue
			}
			seenPaths[path] = true
			out = append(out, path)
		}
	}
	sort.Strings(out)
	return out
}

// Repository.archivePath implements the archive path operation for the Repository receiver.
func (r *Repository) archivePath(path string) string {
	dataRoot := filepath.Dir(filepath.Dir(r.store.SessionsDir()))
	sessionsRoot := filepath.Join(dataRoot, "sessions")
	rel, err := filepath.Rel(sessionsRoot, path)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		rel = filepath.Base(path)
	}
	return filepath.Join(dataRoot, "archive", "sessions", rel)
}

// jsonlHandle implements the jsonl handle operation.
func jsonlHandle(workspaceRoot string, handle sessionpkg.SessionHandle) persist.SessionHandle {
	metadata := map[string]string{}
	if handle.Path != "" {
		metadata["path"] = handle.Path
	}
	return persist.SessionHandle{
		ID:            handle.ID,
		WorkspaceRoot: workspaceRoot,
		Backend:       persist.BackendJSONL,
		URI:           handle.Path,
		Metadata:      metadata,
	}
}

// referenceString implements the reference string operation.
func referenceString(ref persist.SessionRef) (string, error) {
	if id := strings.TrimSpace(ref.ID); id != "" {
		if canonicalID := sessionIDFromPath(id); canonicalID != "" {
			return canonicalID, nil
		}
		return id, nil
	}
	if alias := strings.TrimSpace(ref.Alias); alias != "" {
		return alias, nil
	}
	if ref.AllowExplicitURI {
		if uri := handleURIToPath(ref.URI); uri != "" {
			return uri, nil
		}
	}
	return "", fmt.Errorf("session reference must include an id, alias, or allowed explicit URI")
}

// handlePath implements the handle path operation.
func handlePath(handle persist.SessionHandle) string {
	if path := handleURIToPath(handle.URI); path != "" {
		return path
	}
	if handle.Metadata != nil {
		return strings.TrimSpace(handle.Metadata["path"])
	}
	return ""
}

// handleURIToPath implements the handle uri to path operation.
func handleURIToPath(uri string) string {
	uri = strings.TrimSpace(uri)
	if strings.HasPrefix(uri, "file://") {
		return strings.TrimPrefix(uri, "file://")
	}
	return uri
}

// workspaceMatches implements the workspace matches operation.
func workspaceMatches(left string, right string) bool {
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	if left == "" || right == "" {
		return true
	}
	return filepath.Clean(left) == filepath.Clean(right)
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

// legacySessionsRoot implements the legacy sessions root operation.
func legacySessionsRoot(sessionsDir string) string {
	parent := filepath.Dir(sessionsDir)
	if filepath.Base(parent) != "sessions" {
		return ""
	}
	return parent
}

// sessionIDFromPath implements the session id from path operation.
func sessionIDFromPath(path string) string {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return ""
	}
	name := filepath.Base(trimmed)
	for _, ext := range []string{".jsonl", ".json"} {
		if strings.HasSuffix(name, ext) {
			name = strings.TrimSuffix(name, ext)
			break
		}
	}
	for _, marker := range []string{".rot-", ".r"} {
		if idx := strings.LastIndex(name, marker); idx > 0 {
			suffix := name[idx+len(marker):]
			if allDigits(suffix) {
				name = name[:idx]
				break
			}
		}
	}
	return strings.TrimSpace(name)
}

// matchesSessionFileName implements the matches session file name operation.
func matchesSessionFileName(name string, id string) bool {
	canonicalID := sessionIDFromPath(id)
	if canonicalID == "" {
		canonicalID = strings.TrimSpace(id)
	}
	return sessionIDFromPath(name) == canonicalID
}

// allDigits implements the all digits operation.
func allDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// archiveFile implements the archive file operation.
func archiveFile(source string, target string) (string, error) {
	target = uniqueArchivePath(target)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(source, target); err == nil {
		return target, nil
	}
	if err := copyFile(source, target); err != nil {
		return "", err
	}
	if err := os.Remove(source); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return target, nil
}

// copyFile implements the copy file operation.
func copyFile(source string, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// uniqueArchivePath implements the unique archive path operation.
func uniqueArchivePath(path string) string {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return path
	}
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	suffix := strconv.FormatInt(time.Now().UnixNano(), 10)
	for i := 0; ; i++ {
		candidate := fmt.Sprintf("%s-%s%s", stem, suffix, ext)
		if i > 0 {
			candidate = fmt.Sprintf("%s-%s-%d%s", stem, suffix, i, ext)
		}
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}
