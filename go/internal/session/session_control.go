// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// SessionStore / SessionHandle manages workspace-isolated session files using per-worktree fingerprinting (16-char hex digest of canonical root). Provides CreateHandle, ListSessions, and ManagedSessionSummary for listing/cleanup.
package session

import (
	"encoding/json"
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

// SessionControlError.Error returns the error message for this error value.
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
	family, canonicalPath, err := s.resolveManagedFamily(sessionID)
	if err != nil {
		return "", err
	}
	if family.Canonical != "" && fileExists(family.Canonical) {
		return family.Canonical, nil
	}
	return canonicalPath, nil
}

// SessionStore.resolveManagedFamily implements the resolve managed family operation for the
// SessionStore receiver.
func (s *SessionStore) resolveManagedFamily(sessionID string) (sessionFileFamily, string, error) {
	canonicalPath := filepath.Join(s.sessionsRoot, fmt.Sprintf("%s.%s", sessionID, primarySessionExtension))
	family := sessionFileFamily{ID: sessionID, Canonical: canonicalPath}
	if fileExists(canonicalPath) {
		family.Files = append(family.Files, sessionFileCandidate{ID: sessionID, Path: canonicalPath})
	}
	legacyPath := filepath.Join(s.sessionsRoot, fmt.Sprintf("%s.%s", sessionID, legacySessionExtension))
	if fileExists(legacyPath) {
		family.Files = append(family.Files, sessionFileCandidate{ID: sessionID, Path: legacyPath})
		if !fileExists(canonicalPath) {
			family.Canonical = legacyPath
		}
	}
	family.Files = append(family.Files, s.rotatedCandidatesForSessionID(s.sessionsRoot, sessionID)...)

	if legacyRoot := s.legacySessionsRoot(); legacyRoot != "" {
		legacyCanonical := filepath.Join(legacyRoot, fmt.Sprintf("%s.%s", sessionID, primarySessionExtension))
		if s.legacyCandidateMatchesWorkspace(legacyCanonical) {
			family.Files = append(family.Files, sessionFileCandidate{ID: sessionID, Path: legacyCanonical})
			if !fileExists(canonicalPath) {
				family.Canonical = legacyCanonical
			}
		}
		legacyJSON := filepath.Join(legacyRoot, fmt.Sprintf("%s.%s", sessionID, legacySessionExtension))
		if s.legacyCandidateMatchesWorkspace(legacyJSON) {
			family.Files = append(family.Files, sessionFileCandidate{ID: sessionID, Path: legacyJSON})
			if !fileExists(canonicalPath) && !fileExists(legacyCanonical) {
				family.Canonical = legacyJSON
			}
		}
		family.Files = append(family.Files, s.rotatedCandidatesForSessionID(legacyRoot, sessionID)...)
	}

	if len(family.Files) == 0 {
		return sessionFileFamily{}, "", &SessionControlError{
			Kind: SessionControlErrorFormat,
			Msg:  formatMissingSessionReference(sessionID),
		}
	}
	sortSessionFileCandidates(family.Files)
	return family, family.Canonical, nil
}

// SessionStore.rotatedCandidatesForSessionID implements the rotated candidates for session id
// operation for the SessionStore receiver.
func (s *SessionStore) rotatedCandidatesForSessionID(directory string, sessionID string) []sessionFileCandidate {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil
	}
	var out []sessionFileCandidate
	for _, entry := range entries {
		path := filepath.Join(directory, entry.Name())
		candidate, ok := classifySessionFile(path)
		if !ok || !candidate.Rotated || candidate.ID != sessionID {
			continue
		}
		out = append(out, candidate)
	}
	sortSessionFileCandidates(out)
	return out
}

// SessionStore.legacyCandidateMatchesWorkspace implements the legacy candidate matches
// workspace operation for the SessionStore receiver.
func (s *SessionStore) legacyCandidateMatchesWorkspace(path string) bool {
	if !fileExists(path) {
		return false
	}
	sess, err := LoadFromPath(path)
	if err != nil {
		return false
	}
	return s.validateLoadedSession(path, sess) == nil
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

	if referenceResolvesToExistingPath(reference, s.workspaceRoot) {
		return s.loadSessionFileOnly(handle)
	}

	family, canonicalPath, err := s.resolveManagedFamily(handle.ID)
	if err == nil && shouldLoadSessionFamilyFileOnly(family, handle.Path, s.sessionsRoot) {
		return s.loadSessionFileOnly(handle)
	}
	if err != nil {
		return s.loadSessionFileOnly(handle)
	}
	merged, _, err := s.loadMergedSessionFamily(family, canonicalPath)
	if err != nil {
		return LoadedManagedSession{}, &SessionControlError{
			Kind: SessionControlErrorSession, Msg: "load session", Wrap: err,
		}
	}
	return LoadedManagedSession{
		Handle:  SessionHandle{ID: merged.SessionID, Path: canonicalPath},
		Session: merged,
	}, nil
}

// SessionStore.loadSessionFileOnly implements the load session file only operation for the
// SessionStore receiver.
func (s *SessionStore) loadSessionFileOnly(handle SessionHandle) (LoadedManagedSession, error) {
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
		Handle:  SessionHandle{ID: sess.SessionID, Path: handle.Path},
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

type sessionFileCandidate struct {
	ID          string
	Path        string
	Rotated     bool
	RotatedAtMS uint64
}

type sessionFileFamily struct {
	ID        string
	Canonical string
	Files     []sessionFileCandidate
}

// SessionStore.legacySessionsRoot implements the legacy sessions root operation for the
// SessionStore receiver.
func (s *SessionStore) legacySessionsRoot() string {
	parent := filepath.Dir(s.sessionsRoot)
	if filepath.Base(parent) != "sessions" {
		return ""
	}
	return parent
}

// SessionStore.validateLoadedSession implements the validate loaded session operation for the
// SessionStore receiver.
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

	familyByID := make(map[string]*sessionFileFamily)
	for _, entry := range entries {
		path := filepath.Join(directory, entry.Name())
		candidate, ok := classifySessionFile(path)
		if !ok {
			continue
		}
		appendCandidateToFamilies(familyByID, candidate)
	}

	families := make([]*sessionFileFamily, 0, len(familyByID))
	for _, family := range familyByID {
		families = append(families, family)
	}
	sortSessionFileFamilies(families)

	for _, family := range families {
		summary, ok := s.summaryForSessionFileFamily(*family)
		if !ok {
			continue
		}
		*sessions = append(*sessions, summary)
	}

	return nil
}

// SessionStore.summaryForSessionFileFamily implements the summary for session file family
// operation for the SessionStore receiver.
func (s *SessionStore) summaryForSessionFileFamily(family sessionFileFamily) (ManagedSessionSummary, bool) {
	if len(family.Files) == 0 {
		return ManagedSessionSummary{}, false
	}
	canonicalPath := family.Canonical
	if canonicalPath == "" {
		canonicalPath = filepath.Join(filepath.Dir(family.Files[len(family.Files)-1].Path), fmt.Sprintf("%s.%s", family.ID, primarySessionExtension))
	}

	merged, modifiedMillis, err := s.loadMergedSessionFamily(family, canonicalPath)
	if err != nil {
		fallbackPath := canonicalPath
		if !fileExists(fallbackPath) && len(family.Files) > 0 {
			fallbackPath = family.Files[len(family.Files)-1].Path
		}
		info, statErr := os.Stat(fallbackPath)
		if statErr != nil {
			return ManagedSessionSummary{}, false
		}
		return ManagedSessionSummary{
			ID:                  family.ID,
			Path:                canonicalPath,
			UpdatedAtMS:         0,
			ModifiedEpochMillis: uint64(info.ModTime().UnixMilli()),
			MessageCount:        0,
		}, true
	}

	parentID := (*string)(nil)
	branchName := (*string)(nil)
	if merged.ForkInfo != nil {
		parentID = &merged.ForkInfo.ParentSessionID
		branchName = merged.ForkInfo.BranchName
	}
	return ManagedSessionSummary{
		ID:                  merged.SessionID,
		Path:                canonicalPath,
		UpdatedAtMS:         merged.UpdatedAtMS,
		ModifiedEpochMillis: modifiedMillis,
		MessageCount:        len(merged.Messages),
		ParentSessionID:     parentID,
		BranchName:          branchName,
	}, true
}

// SessionStore.loadMergedSessionFamily implements the load merged session family operation for
// the SessionStore receiver.
func (s *SessionStore) loadMergedSessionFamily(family sessionFileFamily, canonicalPath string) (*Session, uint64, error) {
	loaded := make([]loadedSessionFileCandidate, 0, len(family.Files))
	var modifiedMillis uint64
	var firstErr error
	for _, candidate := range family.Files {
		info, statErr := os.Stat(candidate.Path)
		if statErr == nil && uint64(info.ModTime().UnixMilli()) > modifiedMillis {
			modifiedMillis = uint64(info.ModTime().UnixMilli())
		}
		sess, err := LoadFromPath(candidate.Path)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := s.validateLoadedSession(candidate.Path, sess); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		loaded = append(loaded, loadedSessionFileCandidate{candidate: candidate, session: sess})
	}
	if len(loaded) == 0 {
		if firstErr == nil {
			firstErr = fmt.Errorf("no readable session files for %s", family.ID)
		}
		return nil, modifiedMillis, firstErr
	}
	sortLoadedSessionFileCandidates(loaded)

	var merged *Session
	for _, item := range loaded {
		sess := item.session
		if merged == nil {
			copy := *sess
			copy.Messages = nil
			copy.PromptHistory = nil
			merged = &copy
		} else {
			mergeSessionMetadata(merged, sess)
		}
		merged.Messages = mergeConversationMessages(merged.Messages, sess.Messages)
		merged.PromptHistory = mergePromptHistory(merged.PromptHistory, sess.PromptHistory)
	}
	merged.SessionID = family.ID
	merged.WithWorkspaceRoot(s.workspaceRoot).WithPersistencePath(canonicalPath)
	return merged, modifiedMillis, nil
}

type loadedSessionFileCandidate struct {
	candidate sessionFileCandidate
	session   *Session
}

func sortLoadedSessionFileCandidates(files []loadedSessionFileCandidate) {
	for i := 1; i < len(files); i++ {
		for j := i; j > 0 && loadedSessionFileCandidateLess(files[j], files[j-1]); j-- {
			files[j-1], files[j] = files[j], files[j-1]
		}
	}
}

func loadedSessionFileCandidateLess(a, b loadedSessionFileCandidate) bool {
	if a.session != nil && b.session != nil {
		if a.session.UpdatedAtMS != b.session.UpdatedAtMS {
			return a.session.UpdatedAtMS < b.session.UpdatedAtMS
		}
		if a.session.CreatedAtMS != b.session.CreatedAtMS {
			return a.session.CreatedAtMS < b.session.CreatedAtMS
		}
	}
	return sessionFileCandidateLessOrEqual(a.candidate, b.candidate) && !sessionFileCandidateLessOrEqual(b.candidate, a.candidate)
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

// sortManagedSessions implements the sort managed sessions operation.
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

// isSessionReferenceAlias implements the is session reference alias operation.
func isSessionReferenceAlias(reference string) bool {
	lower := strings.ToLower(reference)
	for _, alias := range sessionReferenceAliases {
		if lower == alias {
			return true
		}
	}
	return false
}

// isManagedSessionFile implements the is managed session file operation.
func isManagedSessionFile(path string) bool {
	_, ok := classifySessionFile(path)
	if !ok {
		return false
	}
	return !isRotatedSessionFileName(filepath.Base(path))
}

// isRotatedSessionFileName implements the is rotated session file name operation.
func isRotatedSessionFileName(name string) bool {
	_, _, ok := rotatedSessionBaseTimestampParts(name)
	return ok
}

// rotatedSessionBaseAndTimestamp implements the rotated session base and timestamp operation.
func rotatedSessionBaseAndTimestamp(name string) (string, bool) {
	base, _, ok := rotatedSessionBaseTimestampParts(name)
	return base, ok
}

// rotatedSessionBaseTimestampParts implements the rotated session base timestamp parts operation.
func rotatedSessionBaseTimestampParts(name string) (string, uint64, bool) {
	name = strings.TrimSpace(filepath.Base(name))
	ext := filepath.Ext(name)
	if ext != "."+primarySessionExtension && ext != "."+legacySessionExtension {
		return "", 0, false
	}
	stem := strings.TrimSuffix(name, ext)
	for _, marker := range []string{".rot-", ".r"} {
		idx := strings.LastIndex(stem, marker)
		if idx < 0 || idx+len(marker) >= len(stem) {
			continue
		}
		rawSequence := stem[idx+len(marker):]
		var sequence uint64
		for _, r := range rawSequence {
			if r < '0' || r > '9' {
				sequence = 0
				rawSequence = ""
				break
			}
			sequence = sequence*10 + uint64(r-'0')
		}
		if rawSequence == "" {
			continue
		}
		return stem[:idx], sequence, true
	}
	return "", 0, false
}

// classifySessionFile implements the classify session file operation.
func classifySessionFile(path string) (sessionFileCandidate, bool) {
	name := filepath.Base(path)
	if baseID, rotatedAt, ok := rotatedSessionBaseTimestampParts(name); ok {
		return sessionFileCandidate{ID: baseID, Path: path, Rotated: true, RotatedAtMS: rotatedAt}, true
	}
	ext := filepath.Ext(name)
	if ext != "."+primarySessionExtension && ext != "."+legacySessionExtension {
		return sessionFileCandidate{}, false
	}
	id := strings.TrimSuffix(strings.TrimSuffix(name, "."+primarySessionExtension), "."+legacySessionExtension)
	if strings.TrimSpace(id) == "" {
		return sessionFileCandidate{}, false
	}
	return sessionFileCandidate{ID: id, Path: path}, true
}

// appendCandidateToFamilies implements the append candidate to families operation.
func appendCandidateToFamilies(families map[string]*sessionFileFamily, candidate sessionFileCandidate) {
	family := families[candidate.ID]
	if family == nil {
		family = &sessionFileFamily{ID: candidate.ID}
		families[candidate.ID] = family
	}
	if !candidate.Rotated {
		family.Canonical = candidate.Path
	}
	family.Files = append(family.Files, candidate)
}

// sortSessionFileFamilies implements the sort session file families operation.
func sortSessionFileFamilies(families []*sessionFileFamily) {
	for _, family := range families {
		sortSessionFileCandidates(family.Files)
	}
	for i := 1; i < len(families); i++ {
		for j := i; j > 0 && families[j-1].ID > families[j].ID; j-- {
			families[j-1], families[j] = families[j], families[j-1]
		}
	}
}

// sortSessionFileCandidates implements the sort session file candidates operation.
func sortSessionFileCandidates(files []sessionFileCandidate) {
	for i := 1; i < len(files); i++ {
		for j := i; j > 0; j-- {
			a, b := files[j-1], files[j]
			if sessionFileCandidateLessOrEqual(a, b) {
				break
			}
			files[j-1], files[j] = files[j], files[j-1]
		}
	}
}

// sessionFileCandidateLessOrEqual implements the session file candidate less or equal operation.
func sessionFileCandidateLessOrEqual(a, b sessionFileCandidate) bool {
	if a.Rotated != b.Rotated {
		return a.Rotated
	}
	if a.RotatedAtMS != b.RotatedAtMS {
		return a.RotatedAtMS < b.RotatedAtMS
	}
	return a.Path <= b.Path
}

// referenceResolvesToExistingPath implements the reference resolves to existing path operation.
func referenceResolvesToExistingPath(reference string, workspaceRoot string) bool {
	candidate := reference
	if !filepath.IsAbs(reference) {
		candidate = filepath.Join(workspaceRoot, reference)
	}
	looksLikePath := filepath.Ext(reference) != "" || strings.Count(reference, "/") > 0 || strings.Contains(reference, string(os.PathSeparator))
	return looksLikePath && fileExists(candidate)
}

// shouldLoadSessionFamilyFileOnly implements the should load session family file only operation.
func shouldLoadSessionFamilyFileOnly(family sessionFileFamily, handlePath string, sessionsRoot string) bool {
	if len(family.Files) != 1 {
		return false
	}
	candidate := family.Files[0]
	if candidate.Rotated {
		return false
	}
	if filepath.Dir(candidate.Path) != sessionsRoot {
		return true
	}
	return filepath.Ext(handlePath) == "."+legacySessionExtension
}

// mergeSessionMetadata implements the merge session metadata operation.
func mergeSessionMetadata(target *Session, source *Session) {
	if source.Version > target.Version {
		target.Version = source.Version
	}
	if source.CreatedAtMS != 0 && (target.CreatedAtMS == 0 || source.CreatedAtMS < target.CreatedAtMS) {
		target.CreatedAtMS = source.CreatedAtMS
	}
	if source.UpdatedAtMS > target.UpdatedAtMS {
		target.UpdatedAtMS = source.UpdatedAtMS
	}
	if source.Title != "" {
		target.Title = source.Title
	}
	if source.Compaction != nil {
		target.Compaction = source.Compaction
	}
	if source.ForkInfo != nil {
		target.ForkInfo = source.ForkInfo
	}
	if source.AutoByTaste != nil {
		target.AutoByTaste = source.AutoByTaste
	}
	if source.Model != "" {
		target.Model = source.Model
	}
}

// mergeConversationMessages implements the merge conversation messages operation.
func mergeConversationMessages(existing []types.ConversationMessage, next []types.ConversationMessage) []types.ConversationMessage {
	seen := make(map[string]bool, len(existing)+len(next))
	out := make([]types.ConversationMessage, 0, len(existing)+len(next))
	for _, msg := range existing {
		key := conversationMessageKey(msg)
		seen[key] = true
		out = append(out, msg)
	}
	for _, msg := range next {
		key := conversationMessageKey(msg)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, msg)
	}
	return out
}

// conversationMessageKey returns a dedup key for merging messages across rotated session files.
//
// It keys on the stable content fields (role + blocks + usage) and intentionally excludes the
// ID/CreatedAt/Seq identity fields. This preserves the pre-existing dedup semantics: two
// snapshots of the same logical message — even when constructed separately with different IDs and
// timestamps, as happens in rotated-family fixtures and some recovery paths — still merge. The
// ID field remains valuable for UI rendering and stable React keys; it simply does not
// participate in cross-file merge dedup.
func conversationMessageKey(msg types.ConversationMessage) string {
	legacy := struct {
		Role   types.MessageRole    `json:"role"`
		Blocks []types.ContentBlock `json:"blocks"`
		Usage  *types.TokenUsage    `json:"usage,omitempty"`
	}{Role: msg.Role, Blocks: msg.Blocks, Usage: msg.Usage}
	data, err := json.Marshal(legacy)
	if err != nil {
		return fmt.Sprintf("%#v", legacy)
	}
	return "content:" + string(data)
}

// backfillLegacyMessageIDs ensures every legacy message in the session carries a position-based
// Seq and a real CreatedAt. Messages loaded from older session files (written before the
// ID/CreatedAt/Seq fields existed) deserialize with zero values; this function fills in Seq and
// CreatedAt so the web UI has a reliable ordering key and timestamp from first load.
//
// It is idempotent: messages that already have a Seq/CreatedAt are left untouched. CreatedAt is
// derived from the session bounds when missing (falling back to evenly distributed times within
// the span, preserving the prior synthetic behavior as a last resort).
//
// Note: ID is intentionally NOT backfilled here. Legacy messages rely on the content-based
// fallback in conversationMessageKey to dedup identical snapshots across rotated session files;
// assigning fresh unique IDs would defeat that merge. New messages minted via constructors carry
// real IDs and use the id-based key. Mixing both is safe because the two key namespaces
// ("id:..." vs "content:...") never collide.
func backfillLegacyMessageIDs(sess *Session) {
	if sess == nil || len(sess.Messages) == 0 {
		return
	}
	span := legacyMessageTimes(len(sess.Messages), sess.CreatedAtMS, sess.UpdatedAtMS)
	for i := range sess.Messages {
		msg := &sess.Messages[i]
		if msg.Seq == 0 {
			msg.Seq = int64(i)
		}
		if msg.CreatedAt == 0 {
			if i < len(span) {
				msg.CreatedAt = span[i].UnixMilli()
			} else {
				msg.CreatedAt = time.Now().UTC().UnixMilli()
			}
		}
	}
}

// legacyMessageTimes distributes count timestamps evenly across [startMS, endMS], mirroring the
// synthetic interpolation historically used by the web UI for messages lacking a real CreatedAt.
// Used only as a fallback when backfilling legacy sessions.
func legacyMessageTimes(count int, createdAtMS, updatedAtMS uint64) []time.Time {
	if count <= 0 {
		return nil
	}
	startMS := createdAtMS
	if startMS == 0 {
		startMS = updatedAtMS
	}
	endMS := updatedAtMS
	if endMS == 0 {
		endMS = startMS
	}
	if startMS == 0 {
		return nil
	}
	if endMS < startMS {
		endMS = startMS
	}
	out := make([]time.Time, count)
	if count == 1 || endMS == startMS {
		base := time.UnixMilli(int64(startMS)).UTC()
		for i := range out {
			out[i] = base.Add(time.Duration(i) * time.Millisecond)
		}
		return out
	}
	span := endMS - startMS
	denom := uint64(count - 1)
	for i := range out {
		millis := startMS + (span*uint64(i))/denom
		out[i] = time.UnixMilli(int64(millis)).UTC()
	}
	return out
}

// mergePromptHistory implements the merge prompt history operation.
func mergePromptHistory(existing []SessionPromptEntry, next []SessionPromptEntry) []SessionPromptEntry {
	seen := make(map[string]bool, len(existing)+len(next))
	out := make([]SessionPromptEntry, 0, len(existing)+len(next))
	for _, entry := range existing {
		key := promptHistoryKey(entry)
		seen[key] = true
		out = append(out, entry)
	}
	for _, entry := range next {
		key := promptHistoryKey(entry)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, entry)
	}
	return out
}

// promptHistoryKey implements the prompt history key operation.
func promptHistoryKey(entry SessionPromptEntry) string {
	data, err := json.Marshal(entry)
	if err != nil {
		return fmt.Sprintf("%#v", entry)
	}
	return string(data)
}

// sessionIDFromPath implements the session id from path operation.
func sessionIDFromPath(path string) string {
	name := filepath.Base(path)
	for _, ext := range []string{"." + primarySessionExtension, "." + legacySessionExtension} {
		if strings.HasSuffix(name, ext) {
			return strings.TrimSuffix(name, ext)
		}
	}
	return ""
}

// formatMissingSessionReference implements the format missing session reference operation.
func formatMissingSessionReference(reference string) string {
	return fmt.Sprintf(
		"session not found: %s\nHint: managed sessions live in .tastecode/sessions/. Try `%s` for the most recent session or `/session list` in the REPL.",
		reference, latestSessionReference,
	)
}

// formatNoManagedSessions implements the format no managed sessions operation.
func formatNoManagedSessions() string {
	return fmt.Sprintf(
		"no managed sessions found in .tastecode/sessions/\nStart `claw` to create a session, then rerun with `--resume %s`.",
		latestSessionReference,
	)
}

// workspaceRootsMatch implements the workspace roots match operation.
func workspaceRootsMatch(left, right string) bool {
	canonicalLeft := canonicalizeForCompare(left)
	canonicalRight := canonicalizeForCompare(right)
	return canonicalLeft == canonicalRight
}

// canonicalizeForCompare implements the canonicalize for compare operation.
func canonicalizeForCompare(path string) string {
	c, err := filepath.EvalSymlinks(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return c
}

// pathIsWithinWorkspace implements the path is within workspace operation.
func pathIsWithinWorkspace(path, workspaceRoot string) bool {
	cPath := canonicalizeForCompare(path)
	cRoot := canonicalizeForCompare(workspaceRoot)
	return strings.HasPrefix(cPath, cRoot+string(os.PathSeparator)) || cPath == cRoot
}

// derefString implements the deref string operation.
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
