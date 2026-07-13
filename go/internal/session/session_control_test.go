// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// --- Test helpers ---

func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "session-control-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// persistSessionViaStore implements the persist session via store operation.
func persistSessionViaStore(t *testing.T, store *SessionStore, text string) *Session {
	t.Helper()
	sess := New().WithWorkspaceRoot(store.workspaceRoot)
	if err := sess.PushUserText(text); err != nil {
		t.Fatalf("push user text: %v", err)
	}
	handle := store.CreateHandle(sess.SessionID)
	sess = sess.WithPersistencePath(handle.Path)
	if err := sess.SaveToPath(handle.Path); err != nil {
		t.Fatalf("save session: %v", err)
	}
	return sess
}

// rotatedFixturePath implements the rotated fixture path operation.
func rotatedFixturePath(handle SessionHandle, timestamp uint64) string {
	ext := filepath.Ext(handle.Path)
	base := handle.Path[:len(handle.Path)-len(ext)]
	return fmt.Sprintf("%s.rot-%d.jsonl", base, timestamp)
}

// saveSessionFixture implements the save session fixture operation.
func saveSessionFixture(t *testing.T, sess *Session, path string) {
	t.Helper()
	previousPath := sess.PersistencePath()
	sess.WithPersistencePath(path)
	if err := sess.SaveToPath(path); err != nil {
		t.Fatalf("save fixture %s: %v", path, err)
	}
	sess.WithPersistencePath(previousPath)
}

// waitNextMillisecond implements the wait next millisecond operation.
func waitNextMillisecond() {
	start := time.Now().UnixMilli()
	for time.Now().UnixMilli() <= start {
		time.Sleep(time.Microsecond)
	}
}

// summaryByID implements the summary by id operation.
func summaryByID(t *testing.T, summaries []ManagedSessionSummary, id string) ManagedSessionSummary {
	t.Helper()
	for _, s := range summaries {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("session summary not found for id %q", id)
	return ManagedSessionSummary{}
}

// --- workspaceFingerprint tests ---

func TestWorkspaceFingerprintDeterministic(t *testing.T) {
	path := "/tmp/worktree-alpha"
	fp1 := workspaceFingerprint(path)
	fp2 := workspaceFingerprint(path)
	if fp1 != fp2 {
		t.Errorf("same path produced different fingerprints: %q vs %q", fp1, fp2)
	}
}

// TestWorkspaceFingerprintDiffersPerPath verifies the behavior covered by workspace
// fingerprint differs per path.
func TestWorkspaceFingerprintDiffersPerPath(t *testing.T) {
	fpA := workspaceFingerprint("/tmp/worktree-alpha")
	fpB := workspaceFingerprint("/tmp/worktree-beta")
	if fpA == fpB {
		t.Errorf("different paths produced the same fingerprint: %q", fpA)
	}
}

// TestWorkspaceFingerprintLength verifies the behavior covered by workspace fingerprint length.
func TestWorkspaceFingerprintLength(t *testing.T) {
	fp := workspaceFingerprint("/tmp/test")
	if len(fp) != 16 {
		t.Errorf("expected 16-char hex fingerprint, got %d chars: %q", len(fp), fp)
	}
}

// --- SessionStore from_cwd isolation tests ---

func TestSessionStoreFromCwdIsolatesSessionsByWorkspace(t *testing.T) {
	base := tempDir(t)
	workspaceA := filepath.Join(base, "repo-alpha")
	workspaceB := filepath.Join(base, "repo-beta")
	os.MkdirAll(workspaceA, 0755)
	os.MkdirAll(workspaceB, 0755)

	storeA, err := FromCwd(workspaceA)
	if err != nil {
		t.Fatalf("FromCwd A: %v", err)
	}
	storeB, err := FromCwd(workspaceB)
	if err != nil {
		t.Fatalf("FromCwd B: %v", err)
	}

	sessionA := persistSessionViaStore(t, storeA, "alpha work")
	_ = persistSessionViaStore(t, storeB, "beta work")

	listA, err := storeA.ListSessions()
	if err != nil {
		t.Fatalf("list A: %v", err)
	}
	listB, err := storeB.ListSessions()
	if err != nil {
		t.Fatalf("list B: %v", err)
	}

	if len(listA) != 1 {
		t.Errorf("store A should see exactly 1 session, got %d", len(listA))
	}
	if len(listB) != 1 {
		t.Errorf("store B should see exactly 1 session, got %d", len(listB))
	}
	if listA[0].ID != sessionA.SessionID {
		t.Errorf("store A session ID mismatch: %q vs %q", listA[0].ID, sessionA.SessionID)
	}
	if storeA.SessionsDir() == storeB.SessionsDir() {
		t.Error("session directories must differ across workspaces")
	}
}

// TestSessionStoreFromDataDirNamespacesByWorkspace verifies the behavior covered by session
// store from data dir namespaces by workspace.
func TestSessionStoreFromDataDirNamespacesByWorkspace(t *testing.T) {
	base := tempDir(t)
	dataDir := filepath.Join(base, "global-data")
	workspaceA := filepath.Join(base, "project-one")
	workspaceB := filepath.Join(base, "project-two")
	os.MkdirAll(dataDir, 0755)
	os.MkdirAll(workspaceA, 0755)
	os.MkdirAll(workspaceB, 0755)

	storeA, err := FromDataDir(dataDir, workspaceA)
	if err != nil {
		t.Fatalf("FromDataDir A: %v", err)
	}
	storeB, err := FromDataDir(dataDir, workspaceB)
	if err != nil {
		t.Fatalf("FromDataDir B: %v", err)
	}

	_ = persistSessionViaStore(t, storeA, "work in project-one")
	_ = persistSessionViaStore(t, storeB, "work in project-two")

	if storeA.SessionsDir() == storeB.SessionsDir() {
		t.Error("data-dir stores must namespace by workspace")
	}
	sessA, _ := storeA.ListSessions()
	if len(sessA) != 1 {
		t.Errorf("store A should have 1 session")
	}
	sessB, _ := storeB.ListSessions()
	if len(sessB) != 1 {
		t.Errorf("store B should have 1 session")
	}
	if storeA.WorkspaceRoot() != workspaceA {
		t.Errorf("store A workspace root mismatch")
	}
	if storeB.WorkspaceRoot() != workspaceB {
		t.Errorf("store B workspace root mismatch")
	}
}

// --- Create and list ---

func TestCreatesAndListsManagedSessions(t *testing.T) {
	root := tempDir(t)

	older := persistSessionViaStore(t, mustFromCwd(t, root), "older session")
	waitNextMillisecond()
	newer := persistSessionViaStore(t, mustFromCwd(t, root), "newer session")

	sessions, err := mustFromCwd(t, root).ListSessions()
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}

	if len(sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(sessions))
	}
	if sessions[0].ID != newer.SessionID {
		t.Errorf("expected newer session first, got %q", sessions[0].ID)
	}
	if summaryByID(t, sessions, older.SessionID).MessageCount != 1 {
		t.Error("older session should have 1 message")
	}
	if summaryByID(t, sessions, newer.SessionID).MessageCount != 1 {
		t.Error("newer session should have 1 message")
	}
}

// TestListSessionsGroupsRotatedBackupsWithCanonicalSession verifies the behavior covered by
// list sessions groups rotated backups with canonical session.
func TestListSessionsGroupsRotatedBackupsWithCanonicalSession(t *testing.T) {
	root := tempDir(t)
	store := mustFromCwd(t, root)

	base := New().WithWorkspaceRoot(root)
	handle := store.CreateHandle(base.SessionID)

	rotated := New().WithWorkspaceRoot(root)
	rotated.SessionID = base.SessionID
	rotated.CreatedAtMS = base.CreatedAtMS
	rotated.UpdatedAtMS = base.UpdatedAtMS + 1
	rotated.Messages = []types.ConversationMessage{types.NewUserText("message from rotated snapshot")}
	saveSessionFixture(t, rotated, rotatedFixturePath(handle, 1778559248735))

	active := New().WithWorkspaceRoot(root)
	active.SessionID = base.SessionID
	active.CreatedAtMS = base.CreatedAtMS
	active.UpdatedAtMS = base.UpdatedAtMS + 2
	active.Messages = []types.ConversationMessage{types.NewUserText("message from active snapshot")}
	active.WithPersistencePath(handle.Path)
	if err := active.SaveToPath(handle.Path); err != nil {
		t.Fatalf("save canonical session: %v", err)
	}

	summaries, err := store.ListSessions()
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}

	if len(summaries) != 1 {
		t.Fatalf("expected 1 logical session, got %d: %#v", len(summaries), summaries)
	}
	if summaries[0].ID != base.SessionID {
		t.Fatalf("summary ID = %q, want %q", summaries[0].ID, base.SessionID)
	}
	if summaries[0].Path != handle.Path {
		t.Fatalf("summary path = %q, want canonical path %q", summaries[0].Path, handle.Path)
	}
	if summaries[0].MessageCount != 2 {
		t.Fatalf("summary message count = %d, want merged count 2", summaries[0].MessageCount)
	}
}

// TestLoadSessionMergesRotatedAndActiveMessages verifies the behavior covered by load session
// merges rotated and active messages.
func TestLoadSessionMergesRotatedAndActiveMessages(t *testing.T) {
	root := tempDir(t)
	store := mustFromCwd(t, root)

	base := New().WithWorkspaceRoot(root)
	handle := store.CreateHandle(base.SessionID)

	rotated := New().WithWorkspaceRoot(root)
	rotated.SessionID = base.SessionID
	rotated.CreatedAtMS = base.CreatedAtMS
	rotated.UpdatedAtMS = base.UpdatedAtMS + 1
	rotated.Messages = []types.ConversationMessage{
		types.NewUserText("A from rotated"),
		types.NewUserText("B shared"),
	}
	saveSessionFixture(t, rotated, rotatedFixturePath(handle, 1778559248735))

	active := New().WithWorkspaceRoot(root)
	active.SessionID = base.SessionID
	active.CreatedAtMS = base.CreatedAtMS
	active.UpdatedAtMS = base.UpdatedAtMS + 2
	active.Messages = []types.ConversationMessage{
		types.NewUserText("B shared"),
		types.NewUserText("C from active"),
	}
	active.WithPersistencePath(handle.Path)
	if err := active.SaveToPath(handle.Path); err != nil {
		t.Fatalf("save active fixture: %v", err)
	}

	loaded, err := store.LoadSession(base.SessionID)
	if err != nil {
		t.Fatalf("load session: %v", err)
	}

	if loaded.Handle.ID != base.SessionID {
		t.Fatalf("handle ID = %q, want %q", loaded.Handle.ID, base.SessionID)
	}
	if loaded.Handle.Path != handle.Path {
		t.Fatalf("handle path = %q, want canonical %q", loaded.Handle.Path, handle.Path)
	}
	if loaded.Session.PersistencePath() != handle.Path {
		t.Fatalf("persistence path = %q, want canonical %q", loaded.Session.PersistencePath(), handle.Path)
	}

	got := make([]string, 0, len(loaded.Session.Messages))
	for _, msg := range loaded.Session.Messages {
		if len(msg.Blocks) > 0 {
			got = append(got, msg.Blocks[0].Text)
		}
	}
	want := []string{"A from rotated", "B shared", "C from active"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("merged messages = %v, want %v", got, want)
	}
}

// --- Resolve reference / latest alias ---

func TestResolvesLatestAliasAndLoadsSession(t *testing.T) {
	root := tempDir(t)

	_ = persistSessionViaStore(t, mustFromCwd(t, root), "older session")
	waitNextMillisecond()
	newer := persistSessionViaStore(t, mustFromCwd(t, root), "newer session")

	store := mustFromCwd(t, root)

	handle, err := store.ResolveReference("latest")
	if err != nil {
		t.Fatalf("resolve latest: %v", err)
	}
	if handle.ID != newer.SessionID {
		t.Errorf("latest should resolve to newer session, got %q", handle.ID)
	}

	loaded, err := store.LoadSession("recent")
	if err != nil {
		t.Fatalf("load recent: %v", err)
	}
	if loaded.Handle.ID != newer.SessionID {
		t.Errorf("recent should load newer session, got %q", loaded.Handle.ID)
	}
	if len(loaded.Session.Messages) != 1 {
		t.Errorf("loaded session should have 1 message, got %d", len(loaded.Session.Messages))
	}

	if !isSessionReferenceAlias("last") {
		t.Error("'last' should be a session reference alias")
	}
}

// TestLatestAliasIgnoresRotatedBackupAsSeparateSession verifies the behavior covered by latest
// alias ignores rotated backup as separate session.
func TestLatestAliasIgnoresRotatedBackupAsSeparateSession(t *testing.T) {
	root := tempDir(t)
	store := mustFromCwd(t, root)

	older := New().WithWorkspaceRoot(root)
	olderHandle := store.CreateHandle(older.SessionID)
	older.Messages = []types.ConversationMessage{types.NewUserText("older rotated backup")}
	saveSessionFixture(t, older, rotatedFixturePath(olderHandle, 1778559248735))

	waitNextMillisecond()
	newer := New().WithWorkspaceRoot(root)
	newer.Messages = []types.ConversationMessage{types.NewUserText("newer active session")}
	newerHandle := store.CreateHandle(newer.SessionID)
	newer.WithPersistencePath(newerHandle.Path)
	if err := newer.SaveToPath(newerHandle.Path); err != nil {
		t.Fatalf("save newer active session: %v", err)
	}

	latest, err := store.ResolveReference("latest")
	if err != nil {
		t.Fatalf("resolve latest: %v", err)
	}
	if latest.ID != newer.SessionID {
		t.Fatalf("latest ID = %q, want newer active session %q", latest.ID, newer.SessionID)
	}
}

// --- Fork ---

func TestForksSessionIntoManagedStorageWithLineage(t *testing.T) {
	root := tempDir(t)
	store := mustFromCwd(t, root)
	source := persistSessionViaStore(t, store, "parent session")

	branchName := "incident-review"
	forked, err := store.ForkSession(source, &branchName)
	if err != nil {
		t.Fatalf("fork session: %v", err)
	}

	if forked.ParentSessionID != source.SessionID {
		t.Errorf("fork parent ID mismatch: %q vs %q", forked.ParentSessionID, source.SessionID)
	}
	if forked.BranchName == nil || *forked.BranchName != branchName {
		t.Errorf("fork branch name mismatch: %v", forked.BranchName)
	}

	sessions, err := store.ListSessions()
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	summary := summaryByID(t, sessions, forked.Handle.ID)

	if summary.ParentSessionID == nil || *summary.ParentSessionID != source.SessionID {
		t.Errorf("forked session summary should reference parent")
	}
	if summary.BranchName == nil || *summary.BranchName != branchName {
		t.Errorf("forked session summary branch name mismatch")
	}
}

// --- Session store round-trip ---

func TestSessionStoreCreateAndLoadRoundTrip(t *testing.T) {
	root := tempDir(t)
	store := mustFromCwd(t, root)
	session := persistSessionViaStore(t, store, "round-trip message")

	loaded, err := store.LoadSession(session.SessionID)
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	if loaded.Handle.ID != session.SessionID {
		t.Errorf("handle ID mismatch: %q vs %q", loaded.Handle.ID, session.SessionID)
	}
	if len(loaded.Session.Messages) != 1 {
		t.Errorf("loaded session should have 1 message, got %d", len(loaded.Session.Messages))
	}
}

// --- Workspace mismatch ---

func TestSessionStoreRejectsLegacySessionFromOtherWorkspace(t *testing.T) {
	base := tempDir(t)
	workspaceA := filepath.Join(base, "repo-alpha")
	workspaceB := filepath.Join(base, "repo-beta")
	os.MkdirAll(workspaceA, 0755)
	os.MkdirAll(workspaceB, 0755)

	storeB := mustFromCwd(t, workspaceB)
	legacyRoot := filepath.Join(workspaceB, ".tastecode", "sessions")
	os.MkdirAll(legacyRoot, 0755)
	legacyPath := filepath.Join(legacyRoot, "legacy-cross.jsonl")

	session := New().WithWorkspaceRoot(workspaceA).WithPersistencePath(legacyPath)
	if err := session.SaveToPath(legacyPath); err != nil {
		t.Fatalf("save legacy: %v", err)
	}

	_, err := storeB.LoadSession("legacy-cross")
	if err == nil {
		t.Fatal("expected error when loading cross-workspace legacy session")
	}
	// ResolveManagedPath skips the legacy file on workspace mismatch,
	// so the error is "session not found" rather than workspace mismatch.
	ctrlErr, ok := err.(*SessionControlError)
	if !ok {
		t.Fatalf("expected SessionControlError, got %T: %v", err, err)
	}
	if ctrlErr.Kind != SessionControlErrorFormat {
		t.Errorf("expected format (not found) error, got kind %d", ctrlErr.Kind)
	}
}

// TestSessionStoreLoadsSafeLegacySessionFromSameWorkspace verifies the behavior covered by
// session store loads safe legacy session from same workspace.
func TestSessionStoreLoadsSafeLegacySessionFromSameWorkspace(t *testing.T) {
	base := tempDir(t)
	store := mustFromCwd(t, base)
	legacyRoot := filepath.Join(base, ".tastecode", "sessions")
	legacyPath := filepath.Join(legacyRoot, "legacy-safe.jsonl")
	os.MkdirAll(legacyRoot, 0755)

	session := New().WithWorkspaceRoot(base).WithPersistencePath(legacyPath)
	if err := session.SaveToPath(legacyPath); err != nil {
		t.Fatalf("save legacy: %v", err)
	}

	loaded, err := store.LoadSession("legacy-safe")
	if err != nil {
		t.Fatalf("load legacy: %v", err)
	}
	if loaded.Handle.Path != legacyPath {
		t.Errorf("handle path mismatch: %q vs %q", loaded.Handle.Path, legacyPath)
	}
	if loaded.Session.WorkspaceRoot() != base {
		t.Errorf("workspace root mismatch")
	}
}

// TestSessionStoreLoadsUnboundLegacySessionFromSameWorkspace verifies the behavior covered by
// session store loads unbound legacy session from same workspace.
func TestSessionStoreLoadsUnboundLegacySessionFromSameWorkspace(t *testing.T) {
	base := tempDir(t)
	store := mustFromCwd(t, base)
	legacyRoot := filepath.Join(base, ".tastecode", "sessions")
	legacyPath := filepath.Join(legacyRoot, "legacy-unbound.json")
	os.MkdirAll(legacyRoot, 0755)

	session := New().WithPersistencePath(legacyPath)
	if err := session.SaveToPath(legacyPath); err != nil {
		t.Fatalf("save legacy: %v", err)
	}

	loaded, err := store.LoadSession("legacy-unbound")
	if err != nil {
		t.Fatalf("load unbound legacy: %v", err)
	}
	if loaded.Handle.Path != legacyPath {
		t.Errorf("handle path mismatch")
	}
	if loaded.Session.WorkspaceRoot() != "" {
		t.Errorf("unbound session should have no workspace root")
	}
}

// --- Latest and resolve reference ---

func TestSessionStoreLatestAndResolveReference(t *testing.T) {
	base := tempDir(t)
	store := mustFromCwd(t, base)
	_ = persistSessionViaStore(t, store, "older")
	waitNextMillisecond()
	newer := persistSessionViaStore(t, store, "newer")

	latest, err := store.LatestSession()
	if err != nil {
		t.Fatalf("latest session: %v", err)
	}
	if latest.ID != newer.SessionID {
		t.Errorf("latest should be newer session, got %q", latest.ID)
	}

	handle, err := store.ResolveReference("latest")
	if err != nil {
		t.Fatalf("resolve latest: %v", err)
	}
	if handle.ID != newer.SessionID {
		t.Errorf("resolve latest mismatch: %q", handle.ID)
	}
}

// --- Fork stays in same namespace ---

func TestSessionStoreForkStaysInSameNamespace(t *testing.T) {
	base := tempDir(t)
	store := mustFromCwd(t, base)
	source := persistSessionViaStore(t, store, "parent work")

	branchName := "bugfix"
	forked, err := store.ForkSession(source, &branchName)
	if err != nil {
		t.Fatalf("fork: %v", err)
	}

	sessions, err := store.ListSessions()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(sessions) != 2 {
		t.Errorf("forked session must land in the same namespace, got %d sessions", len(sessions))
	}
	if forked.ParentSessionID != source.SessionID {
		t.Errorf("fork parent ID mismatch")
	}
	if !strings.HasPrefix(forked.Handle.Path, store.SessionsDir()) {
		t.Errorf("forked session path must be inside the store namespace")
	}
}

// --- Sorting ---

func TestSortManagedSessionsPrefersSemanticUpdatedAt(t *testing.T) {
	sessions := []ManagedSessionSummary{
		{ID: "older-file-newer-session", UpdatedAtMS: 200, ModifiedEpochMillis: 100},
		{ID: "newer-file-older-session", UpdatedAtMS: 100, ModifiedEpochMillis: 200},
	}
	sortManagedSessions(&sessions)

	if sessions[0].ID != "older-file-newer-session" {
		t.Errorf("expected older-file-newer-session first, got %q", sessions[0].ID)
	}
}

// --- isSessionReferenceAlias ---

func TestIsSessionReferenceAlias(t *testing.T) {
	aliases := []string{"latest", "last", "recent"}
	for _, alias := range aliases {
		if !isSessionReferenceAlias(alias) {
			t.Errorf("%q should be a session reference alias", alias)
		}
	}
	// Case-insensitive
	if !isSessionReferenceAlias("LATEST") {
		t.Error("'LATEST' should be a session reference alias (case-insensitive)")
	}
	if isSessionReferenceAlias("other") {
		t.Error("'other' should not be a session reference alias")
	}
}

// --- isManagedSessionFile ---

func TestIsManagedSessionFile(t *testing.T) {
	if !isManagedSessionFile("/tmp/test.jsonl") {
		t.Error(".jsonl should be a managed session file")
	}
	if !isManagedSessionFile("/tmp/test.json") {
		t.Error(".json should be a managed session file")
	}
	if isManagedSessionFile("/tmp/test.txt") {
		t.Error(".txt should not be a managed session file")
	}
	if isManagedSessionFile("/tmp/test") {
		t.Error("no extension should not be a managed session file")
	}
}

// --- sessionIDFromPath ---

func TestSessionIDFromPath(t *testing.T) {
	tests := []struct {
		path     string
		expected string
	}{
		{"/tmp/session-123.jsonl", "session-123"},
		{"/tmp/session-456.json", "session-456"},
		{"/tmp/other.txt", ""},
	}
	for _, tc := range tests {
		result := sessionIDFromPath(tc.path)
		if result != tc.expected {
			t.Errorf("sessionIDFromPath(%q) = %q, want %q", tc.path, result, tc.expected)
		}
	}
}

// --- SessionControlError ---

func TestSessionControlErrorWorkspaceMismatch(t *testing.T) {
	err := &SessionControlError{
		Kind:     SessionControlErrorWorkspaceMismatch,
		Expected: "/expected",
		Actual:   "/actual",
	}
	msg := err.Error()
	if !strings.Contains(msg, "session workspace mismatch") {
		t.Errorf("error message should mention workspace mismatch: %s", msg)
	}
	if !strings.Contains(msg, "/expected") {
		t.Errorf("error message should contain expected: %s", msg)
	}
	if !strings.Contains(msg, "/actual") {
		t.Errorf("error message should contain actual: %s", msg)
	}
}

// TestSessionControlErrorWithWrap verifies the behavior covered by session control error with wrap.
func TestSessionControlErrorWithWrap(t *testing.T) {
	err := &SessionControlError{
		Kind: SessionControlErrorIO,
		Msg:  "create sessions dir",
		Wrap: &os.PathError{Op: "mkdir", Path: "/no/such", Err: os.ErrPermission},
	}
	msg := err.Error()
	if !strings.Contains(msg, "create sessions dir") {
		t.Errorf("error message should contain context: %s", msg)
	}
}

// --- formatMissingSessionReference ---

func TestFormatMissingSessionReference(t *testing.T) {
	msg := formatMissingSessionReference("my-session-123")
	if !strings.Contains(msg, "session not found: my-session-123") {
		t.Errorf("missing session reference message: %s", msg)
	}
	if !strings.Contains(msg, "latest") {
		t.Errorf("missing session reference should suggest 'latest': %s", msg)
	}
}

// --- workspaceRootsMatch ---

func TestWorkspaceRootsMatch(t *testing.T) {
	if !workspaceRootsMatch("/tmp/test", "/tmp/test") {
		t.Error("same paths should match")
	}
	if workspaceRootsMatch("/tmp/test-a", "/tmp/test-b") {
		t.Error("different paths should not match")
	}
}

// --- pathIsWithinWorkspace ---

func TestPathIsWithinWorkspace(t *testing.T) {
	if !pathIsWithinWorkspace("/tmp/workspace/file.json", "/tmp/workspace") {
		t.Error("file within workspace should be detected")
	}
	if pathIsWithinWorkspace("/tmp/other/file.json", "/tmp/workspace") {
		t.Error("file outside workspace should not be detected")
	}
	if !pathIsWithinWorkspace("/tmp/workspace", "/tmp/workspace") {
		t.Error("same path should be within workspace")
	}
}

// --- No sessions found ---

func TestLatestSessionNoSessions(t *testing.T) {
	root := tempDir(t)
	store := mustFromCwd(t, root)
	_, err := store.LatestSession()
	if err == nil {
		t.Fatal("expected error when no sessions exist")
	}
	if !strings.Contains(err.Error(), "no managed sessions") {
		t.Errorf("expected 'no managed sessions' error, got: %v", err)
	}
}

// TestLoadSessionSkipsCorruptRotatedBackup verifies the behavior covered by load session skips
// corrupt rotated backup.
func TestLoadSessionSkipsCorruptRotatedBackup(t *testing.T) {
	root := tempDir(t)
	store := mustFromCwd(t, root)

	active := New().WithWorkspaceRoot(root)
	active.Messages = []types.ConversationMessage{types.NewUserText("active survives corrupt backup")}
	handle := store.CreateHandle(active.SessionID)
	active.WithPersistencePath(handle.Path)
	if err := active.SaveToPath(handle.Path); err != nil {
		t.Fatalf("save active fixture: %v", err)
	}

	rotatedPath := rotatedFixturePath(handle, 1778559248735)
	if err := os.WriteFile(rotatedPath, []byte("not valid jsonl\n"), 0600); err != nil {
		t.Fatalf("write corrupt rotated backup: %v", err)
	}

	loaded, err := store.LoadSession(active.SessionID)
	if err != nil {
		t.Fatalf("load session with corrupt backup: %v", err)
	}
	if len(loaded.Session.Messages) != 1 {
		t.Fatalf("message count = %d, want 1", len(loaded.Session.Messages))
	}
	if loaded.Session.Messages[0].Blocks[0].Text != "active survives corrupt backup" {
		t.Fatalf("loaded wrong message: %#v", loaded.Session.Messages[0])
	}

	summaries, err := store.ListSessions()
	if err != nil {
		t.Fatalf("list sessions with corrupt backup: %v", err)
	}
	if len(summaries) != 1 {
		t.Fatalf("summary count = %d, want 1", len(summaries))
	}
	if summaries[0].MessageCount != 1 {
		t.Fatalf("summary message count = %d, want 1", summaries[0].MessageCount)
	}
}

// TestLoadSessionByExplicitRotatedPathLoadsThatFileOnly verifies the behavior covered by load
// session by explicit rotated path loads that file only.
func TestLoadSessionByExplicitRotatedPathLoadsThatFileOnly(t *testing.T) {
	root := tempDir(t)
	store := mustFromCwd(t, root)

	base := New().WithWorkspaceRoot(root)
	handle := store.CreateHandle(base.SessionID)

	rotated := New().WithWorkspaceRoot(root)
	rotated.SessionID = base.SessionID
	rotated.Messages = []types.ConversationMessage{types.NewUserText("rotated only")}
	rotatedPath := rotatedFixturePath(handle, 1778559248735)
	saveSessionFixture(t, rotated, rotatedPath)

	active := New().WithWorkspaceRoot(root)
	active.SessionID = base.SessionID
	active.Messages = []types.ConversationMessage{types.NewUserText("active only")}
	active.WithPersistencePath(handle.Path)
	if err := active.SaveToPath(handle.Path); err != nil {
		t.Fatalf("save active fixture: %v", err)
	}

	loaded, err := store.LoadSession(rotatedPath)
	if err != nil {
		t.Fatalf("load explicit rotated path: %v", err)
	}
	if loaded.Handle.Path != rotatedPath {
		t.Fatalf("handle path = %q, want explicit rotated path %q", loaded.Handle.Path, rotatedPath)
	}
	if len(loaded.Session.Messages) != 1 || loaded.Session.Messages[0].Blocks[0].Text != "rotated only" {
		t.Fatalf("explicit rotated load should not merge active file: %#v", loaded.Session.Messages)
	}
}

// --- mustFromCwd helper ---

func mustFromCwd(t *testing.T, cwd string) *SessionStore {
	t.Helper()
	store, err := FromCwd(cwd)
	if err != nil {
		t.Fatalf("FromCwd(%q): %v", cwd, err)
	}
	return store
}

// TestSessionStoreListSessionsSkipsRotatedFiles verifies the behavior covered by session store
// list sessions skips rotated files.
func TestSessionStoreListSessionsSkipsRotatedFiles(t *testing.T) {
	workspace := tempDir(t)
	store, err := FromCwd(workspace)
	if err != nil {
		t.Fatalf("FromCwd: %v", err)
	}

	sess := New().WithWorkspaceRoot(workspace)
	sess.SessionID = "session-1778558774797-4"
	sess.CreatedAtMS = 1778558774797
	sess.UpdatedAtMS = 1778558868060
	handle := store.CreateHandle(sess.SessionID)
	if err := store.SaveSession(sess, handle); err != nil {
		t.Fatalf("SaveSession: %v", err)
	}
	rotatedPath := filepath.Join(
		store.SessionsDir(),
		"session-1778558774797-4.rot-1778558868060.jsonl",
	)
	if err := os.WriteFile(rotatedPath, []byte("not a primary session\n"), 0o600); err != nil {
		t.Fatalf("write rotated session file: %v", err)
	}

	summaries, err := store.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if got, want := len(summaries), 1; got != want {
		t.Fatalf("ListSessions returned %d sessions, want %d: %#v", got, want, summaries)
	}
	if summaries[0].ID != sess.SessionID {
		t.Fatalf("summary ID = %q, want %q", summaries[0].ID, sess.SessionID)
	}
}

// TestSessionStoreSaveSessionPrunesOldHistory verifies the behavior covered by session store
// save session prunes old history.
func TestSessionStoreSaveSessionPrunesOldHistory(t *testing.T) {
	workspace := tempDir(t)
	store, err := FromCwd(workspace)
	if err != nil {
		t.Fatalf("FromCwd: %v", err)
	}

	for i := 0; i < DefaultSessionHistoryRetained()+2; i++ {
		sess := New().WithWorkspaceRoot(workspace)
		sess.SessionID = fmt.Sprintf("session-%02d", i)
		sess.CreatedAtMS = uint64(i + 1)
		sess.UpdatedAtMS = uint64(i + 1)
		handle := store.CreateHandle(sess.SessionID)
		if err := store.SaveSession(sess, handle); err != nil {
			t.Fatalf("SaveSession(%d): %v", i, err)
		}
	}

	summaries, err := store.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if got, want := len(summaries), DefaultSessionHistoryRetained(); got != want {
		t.Fatalf("expected %d retained sessions, got %d: %#v", want, got, summaries)
	}
	for i, summary := range summaries {
		want := fmt.Sprintf("session-%02d", DefaultSessionHistoryRetained()+1-i)
		if summary.ID != want {
			t.Fatalf("summary[%d] ID = %q, want %q", i, summary.ID, want)
		}
	}
	for _, oldID := range []string{"session-00", "session-01"} {
		if _, err := store.ResolveManagedPath(oldID); err == nil {
			t.Fatalf("old session %s should have been pruned", oldID)
		}
	}
}
