// SessionStore / SessionHandle manages workspace-isolated session files using per-worktree fingerprinting (16-char hex digest of canonical root). Provides CreateHandle, ListSessions, and ManagedSessionSummary for listing/cleanup.
package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// SessionStore manages workspace-isolated session files with per-worktree
// fingerprinting so that parallel instances never collide.
//
// On-disk layout: <data_dir>/sessions/<workspace_hash>/
// where <workspace_hash> is a stable 16-char hex digest of the canonical
// workspace root.
type SessionStore struct {
	sessionsRoot  string
	workspaceRoot string
}

// SessionHandle identifies a managed session by ID and on-disk path.
type SessionHandle struct {
	ID   string
	Path string
}

// ManagedSessionSummary holds metadata about a managed session on disk.
type ManagedSessionSummary struct {
	ID                  string
	Path                string
	UpdatedAtMS         uint64
	ModifiedEpochMillis uint64
	MessageCount        int
	ParentSessionID     *string
	BranchName          *string
}

// LoadedManagedSession is a session loaded through the store with its handle.
type LoadedManagedSession struct {
	Handle  SessionHandle
	Session *Session
}

// ForkedManagedSession is the result of forking a session through the store.
type ForkedManagedSession struct {
	ParentSessionID string
	Handle          SessionHandle
	Session         *Session
	BranchName      *string
}

// SessionControlError classifies errors from session control operations.
type SessionControlError struct {
	Kind     SessionControlErrorKind
	Msg      string
	Wrap     error
	Expected string
	Actual   string
}

type SessionControlErrorKind int

const (
	_ SessionControlErrorKind = iota
	SessionControlErrorIO
	SessionControlErrorSession
	SessionControlErrorFormat
	SessionControlErrorWorkspaceMismatch
)

func (e *SessionControlError) Error() string {
	switch e.Kind {
	case SessionControlErrorWorkspaceMismatch:
		return fmt.Sprintf("session workspace mismatch: expected %s, found %s", e.Expected, e.Actual)
	case SessionControlErrorSession:
		if e.Wrap != nil {
			return fmt.Sprintf("%s: %v", e.Msg, e.Wrap)
		}
		return e.Msg
	default:
		if e.Wrap != nil {
			return fmt.Sprintf("%s: %v", e.Msg, e.Wrap)
		}
		return e.Msg
	}
}

const (
	primarySessionExtension       = "jsonl"
	legacySessionExtension        = "json"
	latestSessionReference        = "latest"
	defaultSessionHistoryRetained = 10
)

var sessionReferenceAliases = []string{latestSessionReference, "last", "recent"}

// FromCwd builds a store from the server's current working directory.
// On-disk layout: <cwd>/.tastecode/sessions/<workspace_hash>/
func FromCwd(cwd string) (*SessionStore, error) {
	fingerprint := workspaceFingerprint(cwd)
	sessionsRoot := filepath.Join(cwd, ".tastecode", "sessions", fingerprint)
	if err := os.MkdirAll(sessionsRoot, 0755); err != nil {
		return nil, &SessionControlError{Kind: SessionControlErrorIO, Msg: "create sessions dir", Wrap: err}
	}
	return &SessionStore{
		sessionsRoot:  sessionsRoot,
		workspaceRoot: cwd,
	}, nil
}

// FromDataDir builds a store from an explicit data-dir and workspace root.
// On-disk layout: <data_dir>/sessions/<workspace_hash>/
func FromDataDir(dataDir string, workspaceRoot string) (*SessionStore, error) {
	fingerprint := workspaceFingerprint(workspaceRoot)
	sessionsRoot := filepath.Join(dataDir, "sessions", fingerprint)
	if err := os.MkdirAll(sessionsRoot, 0755); err != nil {
		return nil, &SessionControlError{Kind: SessionControlErrorIO, Msg: "create sessions dir", Wrap: err}
	}
	return &SessionStore{
		sessionsRoot:  sessionsRoot,
		workspaceRoot: workspaceRoot,
	}, nil
}

// SessionsDir returns the fully resolved sessions directory.
func (s *SessionStore) SessionsDir() string {
	return s.sessionsRoot
}

// WorkspaceRoot returns the workspace root this store is bound to.
func (s *SessionStore) WorkspaceRoot() string {
	return s.workspaceRoot
}

// CreateHandle creates a session handle for the given session ID.
func (s *SessionStore) CreateHandle(sessionID string) SessionHandle {
	path := filepath.Join(s.sessionsRoot, fmt.Sprintf("%s.%s", sessionID, primarySessionExtension))
	return SessionHandle{ID: sessionID, Path: path}
}

// ResolveReference resolves a session reference (alias, path, or session ID).
func (s *SessionStore) ResolveReference(reference string) (SessionHandle, error) {
	if isSessionReferenceAlias(reference) {
		latest, err := s.LatestSession()
		if err != nil {
			return SessionHandle{}, err
		}
		return SessionHandle{ID: latest.ID, Path: latest.Path}, nil
	}

	// Try as a path
	candidate := reference
	if !filepath.IsAbs(reference) {
		candidate = filepath.Join(s.workspaceRoot, reference)
	}
	looksLikePath := filepath.Ext(reference) != "" || strings.Count(reference, "/") > 0 || strings.Contains(reference, string(os.PathSeparator))

	if fileExists(candidate) {
		id := sessionIDFromPath(candidate)
		if id == "" {
			id = reference
		}
		return SessionHandle{ID: id, Path: candidate}, nil
	}

	if looksLikePath {
		return SessionHandle{}, &SessionControlError{
			Kind: SessionControlErrorFormat,
			Msg:  formatMissingSessionReference(reference),
		}
	}

	// Try as a managed session ID
	path, err := s.ResolveManagedPath(reference)
	if err != nil {
		return SessionHandle{}, err
	}
	id := sessionIDFromPath(path)
	if id == "" {
		id = reference
	}
	return SessionHandle{ID: id, Path: path}, nil
}

// ResolveManagedPath resolves a session ID to a managed file path.
func (s *SessionStore) ResolveManagedPath(sessionID string) (string, error) {
	for _, ext := range []string{primarySessionExtension, legacySessionExtension} {
		path := filepath.Join(s.sessionsRoot, fmt.Sprintf("%s.%s", sessionID, ext))
		if fileExists(path) {
			return path, nil
		}
	}

	// Check legacy sessions root (parent of fingerprinted dir)
	if legacyRoot := s.legacySessionsRoot(); legacyRoot != "" {
		for _, ext := range []string{primarySessionExtension, legacySessionExtension} {
			path := filepath.Join(legacyRoot, fmt.Sprintf("%s.%s", sessionID, ext))
			if !fileExists(path) {
				continue
			}
			sess, err := LoadFromPath(path)
			if err != nil {
				continue
			}
			if err := s.validateLoadedSession(path, sess); err != nil {
				continue
			}
			return path, nil
		}
	}

	return "", &SessionControlError{
		Kind: SessionControlErrorFormat,
		Msg:  formatMissingSessionReference(sessionID),
	}
}

// ListSessions lists all managed sessions, sorted most-recent first.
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
	sortManagedSessions(&sessions)
	return sessions, nil
}

// LatestSession returns the most recently updated managed session.
func (s *SessionStore) LatestSession() (ManagedSessionSummary, error) {
	sessions, err := s.ListSessions()
	if err != nil {
		return ManagedSessionSummary{}, err
	}
	if len(sessions) == 0 {
		return ManagedSessionSummary{}, &SessionControlError{
			Kind: SessionControlErrorFormat,
			Msg:  formatNoManagedSessions(),
		}
	}
	return sessions[0], nil
}

// LoadSession resolves a reference, loads the session, and validates it.
func (s *SessionStore) LoadSession(reference string) (LoadedManagedSession, error) {
	handle, err := s.ResolveReference(reference)
	if err != nil {
		return LoadedManagedSession{}, err
	}
	sess, err := LoadFromPath(handle.Path)
	if err != nil {
		return LoadedManagedSession{}, &SessionControlError{
			Kind: SessionControlErrorSession, Msg: "load session", Wrap: err,
		}
	}
	if err := s.validateLoadedSession(handle.Path, sess); err != nil {
		return LoadedManagedSession{}, err
	}
	return LoadedManagedSession{
		Handle: SessionHandle{
			ID:   sess.SessionID,
			Path: handle.Path,
		},
		Session: sess,
	}, nil
}

// ForkSession forks a session into the store's namespace.
func (s *SessionStore) ForkSession(session *Session, branchName *string) (ForkedManagedSession, error) {
	parentID := session.SessionID
	forked := session.Fork(derefString(branchName))
	forked = forked.WithWorkspaceRoot(s.workspaceRoot)
	handle := s.CreateHandle(forked.SessionID)
	forked = forked.WithPersistencePath(handle.Path)
	if err := s.SaveSession(forked, handle); err != nil {
		return ForkedManagedSession{}, &SessionControlError{
			Kind: SessionControlErrorIO, Msg: "save forked session", Wrap: err,
		}
	}
	return ForkedManagedSession{
		ParentSessionID: parentID,
		Handle:          handle,
		Session:         forked,
		BranchName:      branchName,
	}, nil
}

// SaveSession writes a managed session and prunes old managed session history.
// Each workspace keeps only the most recent 10 managed sessions on disk.
func (s *SessionStore) SaveSession(sess *Session, handle SessionHandle) error {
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
// keepSessionIDs are never removed, even if they would otherwise be pruned.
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

// DefaultSessionHistoryRetained returns the number of managed sessions retained per workspace.
func DefaultSessionHistoryRetained() int {
	return defaultSessionHistoryRetained
}

// --- Internal helpers ---

func (s *SessionStore) legacySessionsRoot() string {
	parent := filepath.Dir(s.sessionsRoot)
	if filepath.Base(parent) != "sessions" {
		return ""
	}
	return parent
}

func (s *SessionStore) validateLoadedSession(sessionPath string, session *Session) error {
	wr := session.WorkspaceRoot()
	if wr == "" {
		// Unbound legacy session — allow if path is within workspace
		if pathIsWithinWorkspace(sessionPath, s.workspaceRoot) {
			return nil
		}
		return &SessionControlError{
			Kind: SessionControlErrorFormat,
			Msg:  fmt.Sprintf("legacy session is missing workspace binding: %s\nOpen it from its original workspace or re-save it from %s.", sessionPath, s.workspaceRoot),
		}
	}
	if workspaceRootsMatch(wr, s.workspaceRoot) {
		return nil
	}
	return &SessionControlError{
		Kind:     SessionControlErrorWorkspaceMismatch,
		Expected: s.workspaceRoot,
		Actual:   wr,
	}
}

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
		if !isManagedSessionFile(path) {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			continue
		}

		modifiedMillis := uint64(info.ModTime().UnixMilli())

		sess, err := LoadFromPath(path)
		if err != nil {
			// Unreadable session — still include it with minimal metadata
			id := filepath.Base(path)
			id = strings.TrimSuffix(id, ".jsonl")
			id = strings.TrimSuffix(id, ".json")
			*sessions = append(*sessions, ManagedSessionSummary{
				ID:                  id,
				Path:                path,
				UpdatedAtMS:         0,
				ModifiedEpochMillis: modifiedMillis,
				MessageCount:        0,
			})
			continue
		}

		if err := s.validateLoadedSession(path, sess); err != nil {
			continue // Skip sessions from other workspaces
		}

		parentID := (*string)(nil)
		branchName := (*string)(nil)
		if sess.ForkInfo != nil {
			parentID = &sess.ForkInfo.ParentSessionID
			branchName = sess.ForkInfo.BranchName
		}

		*sessions = append(*sessions, ManagedSessionSummary{
			ID:                  sess.SessionID,
			Path:                path,
			UpdatedAtMS:         sess.UpdatedAtMS,
			ModifiedEpochMillis: modifiedMillis,
			MessageCount:        len(sess.Messages),
			ParentSessionID:     parentID,
			BranchName:          branchName,
		})
	}

	return nil
}

// workspaceFingerprint produces a stable 16-char hex digest using FNV-1a 64-bit.
func workspaceFingerprint(workspaceRoot string) string {
	var hash uint64 = 0xcbf29ce484222325
	for i := 0; i < len(workspaceRoot); i++ {
		hash ^= uint64(workspaceRoot[i])
		hash *= 0x0100000001b3
	}
	return fmt.Sprintf("%016x", hash)
}

func sortManagedSessions(sessions *[]ManagedSessionSummary) {
	s := *sessions
	for i := 1; i < len(s); i++ {
		for j := i; j > 0; j-- {
			a, b := s[j-1], s[j]
			// Sort descending by updated_at_ms, then modified_epoch_millis, then id
			if a.UpdatedAtMS > b.UpdatedAtMS {
				break
			}
			if a.UpdatedAtMS == b.UpdatedAtMS && a.ModifiedEpochMillis > b.ModifiedEpochMillis {
				break
			}
			if a.UpdatedAtMS == b.UpdatedAtMS && a.ModifiedEpochMillis == b.ModifiedEpochMillis && a.ID >= b.ID {
				break
			}
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

func isSessionReferenceAlias(reference string) bool {
	lower := strings.ToLower(reference)
	for _, alias := range sessionReferenceAliases {
		if lower == alias {
			return true
		}
	}
	return false
}

func isManagedSessionFile(path string) bool {
	ext := filepath.Ext(path)
	return ext == "."+primarySessionExtension || ext == "."+legacySessionExtension
}

func sessionIDFromPath(path string) string {
	name := filepath.Base(path)
	for _, ext := range []string{"." + primarySessionExtension, "." + legacySessionExtension} {
		if strings.HasSuffix(name, ext) {
			return strings.TrimSuffix(name, ext)
		}
	}
	return ""
}

func formatMissingSessionReference(reference string) string {
	return fmt.Sprintf(
		"session not found: %s\nHint: managed sessions live in .tastecode/sessions/. Try `%s` for the most recent session or `/session list` in the REPL.",
		reference, latestSessionReference,
	)
}

func formatNoManagedSessions() string {
	return fmt.Sprintf(
		"no managed sessions found in .tastecode/sessions/\nStart `claw` to create a session, then rerun with `--resume %s`.",
		latestSessionReference,
	)
}

func workspaceRootsMatch(left, right string) bool {
	canonicalLeft := canonicalizeForCompare(left)
	canonicalRight := canonicalizeForCompare(right)
	return canonicalLeft == canonicalRight
}

func canonicalizeForCompare(path string) string {
	c, err := filepath.EvalSymlinks(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return c
}

func pathIsWithinWorkspace(path, workspaceRoot string) bool {
	cPath := canonicalizeForCompare(path)
	cRoot := canonicalizeForCompare(workspaceRoot)
	return strings.HasPrefix(cPath, cRoot+string(os.PathSeparator)) || cPath == cRoot
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// --- Top-level convenience functions ---

// SessionsDir returns the managed sessions directory for the current working directory.
func SessionsDir() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", &SessionControlError{Kind: SessionControlErrorIO, Msg: "get working directory", Wrap: err}
	}
	store, err := FromCwd(cwd)
	if err != nil {
		return "", err
	}
	return store.SessionsDir(), nil
}

// CreateManagedSessionHandle creates a handle for the given session ID in the current workspace.
func CreateManagedSessionHandle(sessionID string) (SessionHandle, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return SessionHandle{}, &SessionControlError{Kind: SessionControlErrorIO, Msg: "get working directory", Wrap: err}
	}
	store, err := FromCwd(cwd)
	if err != nil {
		return SessionHandle{}, err
	}
	return store.CreateHandle(sessionID), nil
}

// ResolveSessionReference resolves a reference using the current workspace.
func ResolveSessionReference(reference string) (SessionHandle, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return SessionHandle{}, &SessionControlError{Kind: SessionControlErrorIO, Msg: "get working directory", Wrap: err}
	}
	store, err := FromCwd(cwd)
	if err != nil {
		return SessionHandle{}, err
	}
	return store.ResolveReference(reference)
}

// ResolveManagedSessionPath resolves a session ID to a file path in the current workspace.
func ResolveManagedSessionPath(sessionID string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", &SessionControlError{Kind: SessionControlErrorIO, Msg: "get working directory", Wrap: err}
	}
	store, err := FromCwd(cwd)
	if err != nil {
		return "", err
	}
	return store.ResolveManagedPath(sessionID)
}

// ListManagedSessions lists sessions in the current workspace.
func ListManagedSessions() ([]ManagedSessionSummary, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, &SessionControlError{Kind: SessionControlErrorIO, Msg: "get working directory", Wrap: err}
	}
	store, err := FromCwd(cwd)
	if err != nil {
		return nil, err
	}
	return store.ListSessions()
}

// LatestManagedSession returns the most recent session in the current workspace.
func LatestManagedSession() (ManagedSessionSummary, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return ManagedSessionSummary{}, &SessionControlError{Kind: SessionControlErrorIO, Msg: "get working directory", Wrap: err}
	}
	store, err := FromCwd(cwd)
	if err != nil {
		return ManagedSessionSummary{}, err
	}
	return store.LatestSession()
}

// LoadManagedSession loads a session by reference in the current workspace.
func LoadManagedSession(reference string) (LoadedManagedSession, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return LoadedManagedSession{}, &SessionControlError{Kind: SessionControlErrorIO, Msg: "get working directory", Wrap: err}
	}
	store, err := FromCwd(cwd)
	if err != nil {
		return LoadedManagedSession{}, err
	}
	return store.LoadSession(reference)
}

// ForkManagedSession forks a session in the current workspace.
func ForkManagedSession(session *Session, branchName *string) (ForkedManagedSession, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return ForkedManagedSession{}, &SessionControlError{Kind: SessionControlErrorIO, Msg: "get working directory", Wrap: err}
	}
	store, err := FromCwd(cwd)
	if err != nil {
		return ForkedManagedSession{}, err
	}
	return store.ForkSession(session, branchName)
}

// --- Unused imports guard ---
var _ = types.MessageRoleUser // ensure types import is used
var _ = time.Now              // ensure time import is used
