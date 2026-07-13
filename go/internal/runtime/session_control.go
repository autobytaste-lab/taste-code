// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// SessionControl helpers for runtime-level session management including compaction trigger, message count queries, and autosave path resolution within the conversation loop.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/session"
)

// SessionStore manages persistent session storage with per-worktree isolation.
//
// Sessions are namespaced by a stable hex fingerprint of the workspace root,
// so parallel tastecode instances never collide:
//
//	<tastecode_dir>/sessions/<workspace_hash>/<session_id>.jsonl
type SessionStore struct {
	sessionsRoot  string // resolved sessions directory
	workspaceRoot string // canonical workspace path bound to this store
}

// SessionHandle identifies a persisted session on disk.
type SessionHandle struct {
	ID   string
	Path string
}

// ManagedSessionSummary is a lightweight snapshot of a managed session.
type ManagedSessionSummary struct {
	ID                  string  `json:"id"`
	Path                string  `json:"path"`
	UpdatedAtMS         uint64  `json:"updated_at_ms"`
	ModifiedEpochMillis int64   `json:"modified_epoch_millis"`
	MessageCount        int     `json:"message_count"`
	ParentSessionID     *string `json:"parent_session_id,omitempty"`
	BranchName          *string `json:"branch_name,omitempty"`
}

// LoadedManagedSession wraps a resolved handle with the loaded session data.
type LoadedManagedSession struct {
	Handle  SessionHandle
	Session *session.Session
}

// ForkedManagedSession represents a forked session with lineage metadata.
type ForkedManagedSession struct {
	ParentSessionID string           `json:"parent_session_id"`
	Handle          SessionHandle    `json:"handle"`
	Session         *session.Session `json:"session"`
	BranchName      *string          `json:"branch_name,omitempty"`
}

// SessionControlError classifies session control errors.
type SessionControlError struct {
	Kind SessionErrorKind
	Wrap error
	Msg  string
	// WorkspaceMismatch fields are set when a legacy session references a different workspace.
	ExpectedWorkspace string
	ActualWorkspace   string
}

// SessionErrorKind classifies the type of session control error.
type SessionErrorKind int

const (
	_ SessionErrorKind = iota
	SessionControlErrorIO
	SessionControlErrorSession
	SessionControlErrorFormat
	SessionControlErrorWorkspaceMismatch
)

// SessionControlError.Error returns the error message for this error value.
func (e *SessionControlError) Error() string {
	if e.Wrap != nil {
		return fmt.Sprintf("%s: %v", e.Msg, e.Wrap)
	}
	return e.Msg
}

// IsWorkspaceMismatch reports whether this error is a workspace mismatch.
func (e *SessionControlError) IsWorkspaceMismatch() bool {
	return e.Kind == SessionControlErrorWorkspaceMismatch
}

const (
	primarySessionExtension       = "jsonl"
	legacySessionExtension        = "json"
	latestSessionReference        = "latest"
	defaultSessionHistoryRetained = 10
)

var sessionReferenceAliases = []string{latestSessionReference, "last", "recent"}

// --- Construction ---

// FromCwd creates a SessionStore rooted in the given working directory.
// The on-disk layout becomes <cwd>/.tastecode/sessions/<workspace_hash>/
func FromCwd(cwd string) (*SessionStore, error) {
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return nil, &SessionControlError{Kind: SessionControlErrorFormat, Msg: fmt.Sprintf("resolve cwd: %v", err)}
	}
	sessionsRoot := filepath.Join(abs, ".tastecode", "sessions", WorkspaceFingerprint(abs))
	if err := os.MkdirAll(sessionsRoot, 0755); err != nil {
		return nil, &SessionControlError{Kind: SessionControlErrorIO, Msg: "create sessions dir", Wrap: err}
	}
	return &SessionStore{
		sessionsRoot:  sessionsRoot,
		workspaceRoot: abs,
	}, nil
}

// FromDataDir creates a SessionStore from an explicit data directory.
// Sessions are namespaced by the fingerprint of workspaceRoot.
func FromDataDir(dataDir, workspaceRoot string) (*SessionStore, error) {
	wrAbs, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return nil, &SessionControlError{Kind: SessionControlErrorFormat, Msg: fmt.Sprintf("resolve workspace root: %v", err)}
	}
	sessionsRoot := filepath.Join(dataDir, "sessions", WorkspaceFingerprint(wrAbs))
	if err := os.MkdirAll(sessionsRoot, 0755); err != nil {
		return nil, &SessionControlError{Kind: SessionControlErrorIO, Msg: "create sessions dir", Wrap: err}
	}
	return &SessionStore{
		sessionsRoot:  sessionsRoot,
		workspaceRoot: wrAbs,
	}, nil
}

// --- Accessors ---

// SessionsDir returns the resolved sessions directory.
func (s *SessionStore) SessionsDir() string {
	return s.sessionsRoot
}

// WorkspaceRoot returns the workspace root this store is bound to.
func (s *SessionStore) WorkspaceRoot() string {
	return s.workspaceRoot
}

// --- Session operations ---

// CreateHandle creates a handle for a new session with the given ID.
func (s *SessionStore) CreateHandle(sessionID string) SessionHandle {
	path := filepath.Join(s.sessionsRoot, fmt.Sprintf("%s.%s", sessionID, primarySessionExtension))
	return SessionHandle{ID: sessionID, Path: path}
}

// ResolveReference resolves a session reference to a handle.
// Supports aliases (latest, last, recent) and managed session IDs.
func (s *SessionStore) ResolveReference(reference string) (SessionHandle, error) {
	if IsSessionReferenceAlias(reference) {
		latest, err := s.LatestSession()
		if err != nil {
			return SessionHandle{}, &SessionControlError{Kind: SessionControlErrorFormat, Msg: err.Error()}
		}
		return SessionHandle{ID: latest.ID, Path: latest.Path}, nil
	}

	direct := filepath.Clean(reference)
	candidate := direct
	if !filepath.IsAbs(direct) {
		candidate = filepath.Join(s.workspaceRoot, direct)
	}

	looksLikePath := hasExtension(direct) || strings.Count(direct, string(os.PathSeparator)) > 0

	if _, err := os.Stat(candidate); err == nil {
		return SessionHandle{
			ID:   sessionIDFromPath(candidate),
			Path: candidate,
		}, nil
	}

	if looksLikePath {
		return SessionHandle{}, &SessionControlError{
			Kind: SessionControlErrorFormat,
			Msg:  formatMissingSessionReference(reference),
		}
	}

	path, err := s.resolveManagedPath(reference)
	if err != nil {
		return SessionHandle{}, err
	}
	return SessionHandle{ID: sessionIDFromPath(path), Path: path}, nil
}

// ResolveManagedPath looks up a managed session by ID.
func (s *SessionStore) ResolveManagedPath(sessionID string) (string, error) {
	path, err := s.resolveManagedPath(sessionID)
	if err != nil {
		return "", err
	}
	return path, nil
}

// ListSessions returns all managed sessions sorted by recency.
func (s *SessionStore) ListSessions() ([]ManagedSessionSummary, error) {
	var sessions []ManagedSessionSummary
	if err := s.collectSessionsFromDir(s.sessionsRoot, &sessions); err != nil {
		return nil, err
	}
	if legacyRoot := s.legacySessionsRoot(); legacyRoot != "" {
		if err := s.collectSessionsFromDir(legacyRoot, &sessions); err != nil {
			return nil, err
		}
	}
	sortManagedSessions(sessions)
	return sessions, nil
}

// LatestSession returns the most recent managed session.
func (s *SessionStore) LatestSession() (*ManagedSessionSummary, error) {
	sessions, err := s.ListSessions()
	if err != nil {
		return nil, err
	}
	if len(sessions) == 0 {
		return nil, &SessionControlError{
			Kind: SessionControlErrorFormat,
			Msg:  formatNoManagedSessions(),
		}
	}
	return &sessions[0], nil
}

// LoadSession loads a session by reference.
func (s *SessionStore) LoadSession(reference string) (*LoadedManagedSession, error) {
	handle, err := s.ResolveReference(reference)
	if err != nil {
		return nil, err
	}
	sess, err := session.LoadFromPath(handle.Path)
	if err != nil {
		return nil, &SessionControlError{Kind: SessionControlErrorSession, Msg: "load session", Wrap: err}
	}
	if err := s.validateLoadedSession(handle.Path, sess); err != nil {
		return nil, err
	}
	return &LoadedManagedSession{
		Handle:  handle,
		Session: sess,
	}, nil
}

// ForkSession forks a session into managed storage with lineage metadata.
func (s *SessionStore) ForkSession(sess *session.Session, branchName string) (*ForkedManagedSession, error) {
	forked := sess.Fork(branchName).WithWorkspaceRoot(s.workspaceRoot)
	handle := s.CreateHandle(forked.SessionID)
	if err := s.SaveSession(forked, handle); err != nil {
		return nil, &SessionControlError{Kind: SessionControlErrorIO, Msg: "save forked session", Wrap: err}
	}

	var bn *string
	if branchName != "" {
		bn = &branchName
	}
	return &ForkedManagedSession{
		ParentSessionID: sess.SessionID,
		Handle:          handle,
		Session:         forked,
		BranchName:      bn,
	}, nil
}

// SaveSession writes a managed session and prunes old managed session history.
// The current workspace keeps only the most recent 10 sessions on disk.
func (s *SessionStore) SaveSession(sess *session.Session, handle SessionHandle) error {
	if sess == nil {
		return &SessionControlError{Kind: SessionControlErrorFormat, Msg: "session is nil"}
	}
	if handle.Path == "" {
		handle = s.CreateHandle(sess.SessionID)
	}
	if err := sess.SaveToPath(handle.Path); err != nil {
		return err
	}
	return s.PruneSessionHistory(defaultSessionHistoryRetained, handle.ID)
}

// PruneSessionHistory removes older managed session files, keeping the newest limit sessions.
// keepSessionIDs are never removed, even if they are outside the newest limit.
func (s *SessionStore) PruneSessionHistory(limit int, keepSessionIDs ...string) error {
	if limit <= 0 {
		return nil
	}
	sessions, err := s.ListSessions()
	if err != nil {
		return err
	}
	keep := make(map[string]bool, len(keepSessionIDs)+limit)
	for _, id := range keepSessionIDs {
		if id != "" {
			keep[id] = true
		}
	}
	var firstErr error
	for _, summary := range sessions {
		if keep[summary.ID] {
			continue
		}
		if len(keep) < limit {
			keep[summary.ID] = true
			continue
		}
		if err := os.Remove(summary.Path); err != nil && !os.IsNotExist(err) && firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil {
		return &SessionControlError{Kind: SessionControlErrorIO, Msg: "prune old sessions", Wrap: firstErr}
	}
	return nil
}

// --- Internal helpers ---

func (s *SessionStore) resolveManagedPath(sessionID string) (string, error) {
	for _, ext := range []string{primarySessionExtension, legacySessionExtension} {
		path := filepath.Join(s.sessionsRoot, fmt.Sprintf("%s.%s", sessionID, ext))
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}

	if legacyRoot := s.legacySessionsRoot(); legacyRoot != "" {
		for _, ext := range []string{primarySessionExtension, legacySessionExtension} {
			path := filepath.Join(legacyRoot, fmt.Sprintf("%s.%s", sessionID, ext))
			if _, err := os.Stat(path); err != nil {
				continue
			}
			sess, err := session.LoadFromPath(path)
			if err != nil {
				continue
			}
			if err := s.validateLoadedSession(path, sess); err == nil {
				return path, nil
			}
		}
	}

	return "", &SessionControlError{
		Kind: SessionControlErrorFormat,
		Msg:  formatMissingSessionReference(sessionID),
	}
}

// SessionStore.legacySessionsRoot implements the legacy sessions root operation for the
// SessionStore receiver.
func (s *SessionStore) legacySessionsRoot() string {
	dir := filepath.Dir(s.sessionsRoot)
	if base := filepath.Base(dir); base == "sessions" {
		return dir
	}
	return ""
}

// SessionStore.validateLoadedSession implements the validate loaded session operation for the
// SessionStore receiver.
func (s *SessionStore) validateLoadedSession(sessionPath string, sess *session.Session) error {
	actualWS := sess.WorkspaceRoot()
	if actualWS == "" {
		// Unbound legacy session — allow if path is within workspace
		if pathIsWithinWorkspace(sessionPath, s.workspaceRoot) {
			return nil
		}
		return &SessionControlError{
			Kind: SessionControlErrorFormat,
			Msg:  formatLegacySessionMissingWorkspaceRoot(sessionPath, s.workspaceRoot),
		}
	}
	if workspaceRootsMatch(actualWS, s.workspaceRoot) {
		return nil
	}
	return &SessionControlError{
		Kind:              SessionControlErrorWorkspaceMismatch,
		Msg:               fmt.Sprintf("session workspace mismatch: expected %s, found %s", s.workspaceRoot, actualWS),
		ExpectedWorkspace: s.workspaceRoot,
		ActualWorkspace:   actualWS,
	}
}

// SessionStore.collectSessionsFromDir implements the collect sessions from dir operation for
// the SessionStore receiver.
func (s *SessionStore) collectSessionsFromDir(directory string, sessions *[]ManagedSessionSummary) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return &SessionControlError{Kind: SessionControlErrorIO, Msg: "read session dir", Wrap: err}
	}

	for _, entry := range entries {
		path := filepath.Join(directory, entry.Name())
		if !IsManagedSessionFile(path) {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			continue
		}

		modTime := info.ModTime().UnixMilli()

		summary, loadErr := s.summarizeSession(path, modTime)
		if loadErr != nil {
			// If loading failed, create a summary from the filename
			*sessions = append(*sessions, ManagedSessionSummary{
				ID:                  sessionIDFromPath(path),
				Path:                path,
				UpdatedAtMS:         0,
				ModifiedEpochMillis: modTime,
				MessageCount:        0,
			})
		} else {
			*sessions = append(*sessions, *summary)
		}
	}

	return nil
}

// SessionStore.summarizeSession implements the summarize session operation for the
// SessionStore receiver.
func (s *SessionStore) summarizeSession(path string, modTime int64) (*ManagedSessionSummary, error) {
	sess, err := session.LoadFromPath(path)
	if err != nil {
		return nil, err
	}
	if err := s.validateLoadedSession(path, sess); err != nil {
		return nil, err
	}

	var parentID *string
	var branchName *string
	forkInfo := sess.ForkInfo
	if forkInfo != nil {
		pid := forkInfo.ParentSessionID
		parentID = &pid
		if forkInfo.BranchName != nil && *forkInfo.BranchName != "" {
			bn := *forkInfo.BranchName
			branchName = &bn
		}
	}

	return &ManagedSessionSummary{
		ID:                  sess.SessionID,
		Path:                path,
		UpdatedAtMS:         sess.UpdatedAtMS,
		ModifiedEpochMillis: modTime,
		MessageCount:        sess.MessageCount(),
		ParentSessionID:     parentID,
		BranchName:          branchName,
	}, nil
}

// --- Top-level convenience functions ---

// SessionsDir returns the sessions directory for the current working directory.
func SessionsDir() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	store, err := FromCwd(cwd)
	if err != nil {
		return "", err
	}
	return store.SessionsDir(), nil
}

// ManagedSessionsDirFor returns the sessions directory for a given base directory.
func ManagedSessionsDirFor(baseDir string) (string, error) {
	store, err := FromCwd(baseDir)
	if err != nil {
		return "", err
	}
	return store.SessionsDir(), nil
}

// CreateManagedSessionHandle creates a handle for a session in the given base directory.
// DefaultSessionHistoryRetained returns the default number of managed sessions retained per workspace.
func DefaultSessionHistoryRetained() int {
	return defaultSessionHistoryRetained
}

// CreateManagedSessionHandle creates managed session handle.
func CreateManagedSessionHandle(baseDir, sessionID string) (SessionHandle, error) {
	store, err := FromCwd(baseDir)
	if err != nil {
		return SessionHandle{}, err
	}
	return store.CreateHandle(sessionID), nil
}

// SaveManagedSession persists a session in managed storage and prunes old managed session history.
func SaveManagedSession(baseDir string, sess *session.Session, handle SessionHandle) error {
	store, err := FromCwd(baseDir)
	if err != nil {
		return err
	}
	return store.SaveSession(sess, handle)
}

// ResolveSessionReference resolves a session reference in the given base directory.
func ResolveSessionReference(baseDir, reference string) (SessionHandle, error) {
	store, err := FromCwd(baseDir)
	if err != nil {
		return SessionHandle{}, err
	}
	return store.ResolveReference(reference)
}

// ResolveManagedSessionPath resolves a managed session path in the given base directory.
func ResolveManagedSessionPath(baseDir, sessionID string) (string, error) {
	store, err := FromCwd(baseDir)
	if err != nil {
		return "", err
	}
	return store.ResolveManagedPath(sessionID)
}

// ListManagedSessions lists sessions in the given base directory.
func ListManagedSessions(baseDir string) ([]ManagedSessionSummary, error) {
	store, err := FromCwd(baseDir)
	if err != nil {
		return nil, err
	}
	return store.ListSessions()
}

// LatestManagedSession returns the latest session in the given base directory.
func LatestManagedSession(baseDir string) (*ManagedSessionSummary, error) {
	store, err := FromCwd(baseDir)
	if err != nil {
		return nil, err
	}
	return store.LatestSession()
}

// LoadManagedSession loads a session by reference in the given base directory.
func LoadManagedSession(baseDir, reference string) (*LoadedManagedSession, error) {
	store, err := FromCwd(baseDir)
	if err != nil {
		return nil, err
	}
	return store.LoadSession(reference)
}

// ForkManagedSession forks a session in the given base directory.
func ForkManagedSession(baseDir string, sess *session.Session, branchName string) (*ForkedManagedSession, error) {
	store, err := FromCwd(baseDir)
	if err != nil {
		return nil, err
	}
	return store.ForkSession(sess, branchName)
}

// --- Utility functions ---

// WorkspaceFingerprint returns a stable 16-char hex fingerprint of a workspace path using FNV-1a.
func WorkspaceFingerprint(workspaceRoot string) string {
	hash := uint64(0xcbf29ce484222325)
	for _, b := range []byte(workspaceRoot) {
		hash ^= uint64(b)
		hash *= 0x0100000001b3
	}
	return fmt.Sprintf("%016x", hash)
}

// IsManagedSessionFile reports whether the path looks like a managed session file.
func IsManagedSessionFile(path string) bool {
	ext := filepath.Ext(path)
	return ext == ".jsonl" || ext == ".json"
}

// IsSessionReferenceAlias reports whether reference is an alias for "latest".
func IsSessionReferenceAlias(reference string) bool {
	lower := strings.ToLower(reference)
	for _, alias := range sessionReferenceAliases {
		if lower == alias {
			return true
		}
	}
	return false
}

// --- Sorting ---

func sortManagedSessions(sessions []ManagedSessionSummary) {
	sort.SliceStable(sessions, func(i, j int) bool {
		// Prefer semantic updated_at_ms over file mtime
		if sessions[i].UpdatedAtMS != sessions[j].UpdatedAtMS {
			return sessions[i].UpdatedAtMS > sessions[j].UpdatedAtMS
		}
		if sessions[i].ModifiedEpochMillis != sessions[j].ModifiedEpochMillis {
			return sessions[i].ModifiedEpochMillis > sessions[j].ModifiedEpochMillis
		}
		return sessions[i].ID > sessions[j].ID
	})
}

// --- Format helpers ---

func formatMissingSessionReference(reference string) string {
	return fmt.Sprintf(
		"session not found: %s\nHint: managed sessions live in .tastecode/sessions/. Try `%s` for the most recent session or `/session list` in the REPL.",
		reference, latestSessionReference,
	)
}

// formatNoManagedSessions implements the format no managed sessions operation.
func formatNoManagedSessions() string {
	return fmt.Sprintf(
		"no managed sessions found in .tastecode/sessions/\nStart `tastecode` to create a session, then rerun with `--resume %s`.",
		latestSessionReference,
	)
}

// formatLegacySessionMissingWorkspaceRoot implements the format legacy session missing
// workspace root operation.
func formatLegacySessionMissingWorkspaceRoot(sessionPath, workspaceRoot string) string {
	return fmt.Sprintf(
		"legacy session is missing workspace binding: %s\nOpen it from its original workspace or re-save it from %s.",
		sessionPath, workspaceRoot,
	)
}

// --- Internal helpers (continued) ---

func hasExtension(path string) bool {
	return filepath.Ext(path) != ""
}

// sessionIDFromPath implements the session id from path operation.
func sessionIDFromPath(path string) string {
	base := filepath.Base(path)
	exts := []string{".jsonl", ".json"}
	for _, ext := range exts {
		if strings.HasSuffix(base, ext) {
			return base[:len(base)-len(ext)]
		}
	}
	return base
}

// workspaceRootsMatch implements the workspace roots match operation.
func workspaceRootsMatch(left, right string) bool {
	return canonicalizeForCompare(left) == canonicalizeForCompare(right)
}

// canonicalizeForCompare implements the canonicalize for compare operation.
func canonicalizeForCompare(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return abs
}

// pathIsWithinWorkspace implements the path is within workspace operation.
func pathIsWithinWorkspace(path, workspaceRoot string) bool {
	canonPath := canonicalizeForCompare(path)
	canonWS := canonicalizeForCompare(workspaceRoot)
	return strings.HasPrefix(canonPath, canonWS+string(os.PathSeparator)) || canonPath == canonWS
}

// --- SessionControl (legacy wrapper for backward compatibility) ---

// SessionData represents a single session's persisted data.
type SessionData struct {
	ID              string           `json:"id"`
	Title           string           `json:"title"`
	CreatedAt       string           `json:"createdAt"`
	UpdatedAt       string           `json:"updatedAt"`
	Messages        []SessionMessage `json:"messages,omitempty"`
	TokenUsage      *TokenUsage      `json:"tokenUsage,omitempty"`
	CumulativeUsage *CumulativeUsage `json:"cumulativeUsage,omitempty"`
}

// SessionMessage represents a single message in a session.
type SessionMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// TokenUsage holds token usage statistics for a turn or session.
type TokenUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

// CumulativeUsage tracks cumulative token usage across multiple turns.
type CumulativeUsage struct {
	InputTokens              uint64 `json:"input_tokens"`
	OutputTokens             uint64 `json:"output_tokens"`
	CacheCreationInputTokens uint64 `json:"cache_creation_input_tokens,omitempty"`
	CacheReadInputTokens     uint64 `json:"cache_read_input_tokens,omitempty"`
	TotalTokens              uint64 `json:"total_tokens"`
}

// SessionStoreLegacy manages persistent session storage (legacy API).
type SessionStoreLegacy struct {
	mu       sync.RWMutex
	basePath string
	sessions map[string]*SessionData
}

// NewSessionStore creates a new session store backed by the given directory.
func NewSessionStore(basePath string) (*SessionStoreLegacy, error) {
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, fmt.Errorf("create session store dir: %w", err)
	}
	store := &SessionStoreLegacy{
		basePath: basePath,
		sessions: make(map[string]*SessionData),
	}
	if err := store.loadAll(); err != nil {
		return nil, fmt.Errorf("load sessions: %w", err)
	}
	return store, nil
}

// Save persists a single session to disk.
func (s *SessionStoreLegacy) Save(session *SessionData) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}

	if err := os.WriteFile(filepath.Join(s.basePath, session.ID+".json"), data, 0644); err != nil {
		return fmt.Errorf("write session file: %w", err)
	}

	s.sessions[session.ID] = session
	return nil
}

// Load retrieves a single session from disk.
func (s *SessionStoreLegacy) Load(id string) (*SessionData, error) {
	s.mu.RLock()
	if sess, ok := s.sessions[id]; ok {
		s.mu.RUnlock()
		return sess, nil
	}
	s.mu.RUnlock()

	data, err := os.ReadFile(filepath.Join(s.basePath, id+".json"))
	if err != nil {
		return nil, fmt.Errorf("read session file: %w", err)
	}

	var session SessionData
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, fmt.Errorf("unmarshal session: %w", err)
	}

	s.mu.Lock()
	s.sessions[id] = &session
	s.mu.Unlock()

	return &session, nil
}

// Delete removes a session from disk and memory.
func (s *SessionStoreLegacy) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.Remove(filepath.Join(s.basePath, id+".json")); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove session file: %w", err)
	}

	delete(s.sessions, id)
	return nil
}

// List returns all session IDs.
func (s *SessionStoreLegacy) List() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ids := make([]string, 0, len(s.sessions))
	for id := range s.sessions {
		ids = append(ids, id)
	}
	return ids
}

// SessionStoreLegacy.loadAll implements the load all operation for the SessionStoreLegacy receiver.
func (s *SessionStoreLegacy) loadAll() error {
	entries, err := os.ReadDir(s.basePath)
	if err != nil {
		return fmt.Errorf("read session dir: %w", err)
	}

	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".json" {
			data, err := os.ReadFile(filepath.Join(s.basePath, entry.Name()))
			if err != nil {
				continue
			}
			var session SessionData
			if err := json.Unmarshal(data, &session); err != nil {
				continue
			}
			s.sessions[session.ID] = &session
		}
	}

	return nil
}

// SessionControl manages the lifecycle of sessions (legacy API).
type SessionControl struct {
	store *SessionStoreLegacy
}

// NewSessionControl creates a new session control instance.
func NewSessionControl(store *SessionStoreLegacy) *SessionControl {
	return &SessionControl{store: store}
}

// CreateSession creates a new session with the given title.
func (sc *SessionControl) CreateSession(title string) (*SessionData, error) {
	session := &SessionData{
		ID:        generateSessionID(),
		Title:     title,
		CreatedAt: currentTime(),
		UpdatedAt: currentTime(),
	}

	if err := sc.store.Save(session); err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	return session, nil
}

// AddMessage adds a message to an existing session.
func (sc *SessionControl) AddMessage(sessionID string, role, content string) error {
	session, err := sc.store.Load(sessionID)
	if err != nil {
		return fmt.Errorf("load session: %w", err)
	}

	session.Messages = append(session.Messages, SessionMessage{Role: role, Content: content})
	session.UpdatedAt = currentTime()

	return sc.store.Save(session)
}

// GetMessages returns all messages for a session.
func (sc *SessionControl) GetMessages(sessionID string) ([]SessionMessage, error) {
	session, err := sc.store.Load(sessionID)
	if err != nil {
		return nil, fmt.Errorf("load session: %w", err)
	}

	return session.Messages, nil
}

// UpdateTokenUsage updates the token usage for a session.
func (sc *SessionControl) UpdateTokenUsage(sessionID string, usage *TokenUsage) error {
	session, err := sc.store.Load(sessionID)
	if err != nil {
		return fmt.Errorf("load session: %w", err)
	}

	session.TokenUsage = usage
	session.UpdatedAt = currentTime()

	return sc.store.Save(session)
}

// UpdateCumulativeUsage updates the cumulative usage for a session.
func (sc *SessionControl) UpdateCumulativeUsage(sessionID string, usage *CumulativeUsage) error {
	session, err := sc.store.Load(sessionID)
	if err != nil {
		return fmt.Errorf("load session: %w", err)
	}

	session.CumulativeUsage = usage
	session.UpdatedAt = currentTime()

	return sc.store.Save(session)
}

// DeleteSession deletes a session and all its data.
func (sc *SessionControl) DeleteSession(sessionID string) error {
	return sc.store.Delete(sessionID)
}

// LoadSession retrieves a single session from disk.
func (sc *SessionControl) LoadSession(id string) (*SessionData, error) {
	return sc.store.Load(id)
}

// ListSessions returns all session IDs.
func (sc *SessionControl) ListSessions() []string {
	return sc.store.List()
}

// generateSessionID creates a unique session ID.
func generateSessionID() string {
	return fmt.Sprintf("sess_%d", time.Now().UnixMilli())
}

// currentTime returns the current time as a millisecond timestamp string.
func currentTime() string {
	return fmt.Sprintf("%d", time.Now().UnixMilli())
}
