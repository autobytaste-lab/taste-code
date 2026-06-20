# Merged Rotated Session History Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make chat history show one logical chat for an active session file plus its rotated backups, and load a deduplicated union of messages from that family.

**Architecture:** Implement the behavior in `go/internal/session/session_control.go` so every consumer of `SessionStore` gets consistent grouped listing and merged loading. Add small internal helpers for rotated filename parsing, family discovery, metadata/message merging, and practical message deduplication. Keep saving pointed at the canonical active `.jsonl` file.

**Tech Stack:** Go standard library, existing `go/internal/session` package, existing `go/internal/types` message model, Go `testing` package.

---

## File Structure

- Modify: `go/internal/session/session_control.go`
  - Add internal `sessionFileFamily` and `sessionFileCandidate` helper types.
  - Add helpers to classify canonical vs rotated session files.
  - Update `collectSessionsFromDir` to group by logical session id and emit one `ManagedSessionSummary` per group.
  - Update `LoadSession` to merge the logical family for managed session references.
  - Keep path-based loading of explicit rotated files available for debugging.
  - Add message and prompt-history deduplication helpers.

- Modify: `go/internal/session/session_control_test.go`
  - Add tests for grouped listing, merged loading, canonical persistence path, corrupt rotated backup tolerance, and direct rotated path loading.
  - Add focused test helpers for writing rotated fixtures without relying on large file thresholds.

No Flutter file changes are planned unless Go tests reveal API payloads still duplicate session ids after backend grouping.

---

### Task 1: Add a failing test for grouped session listing

**Files:**
- Modify: `go/internal/session/session_control_test.go`

- [ ] **Step 1: Add test helpers for rotated filenames and fixture saves**

Append these helpers near the existing test helpers after `persistSessionViaStore`:

```go
func rotatedFixturePath(handle SessionHandle, timestamp uint64) string {
	ext := filepath.Ext(handle.Path)
	base := handle.Path[:len(handle.Path)-len(ext)]
	return fmt.Sprintf("%s.rot-%d.jsonl", base, timestamp)
}

func saveSessionFixture(t *testing.T, sess *Session, path string) {
	t.Helper()
	previousPath := sess.PersistencePath()
	sess.WithPersistencePath(path)
	if err := sess.SaveToPath(path); err != nil {
		t.Fatalf("save fixture %s: %v", path, err)
	}
	sess.WithPersistencePath(previousPath)
}
```

- [ ] **Step 2: Add the failing grouped-listing test**

Append this test after `TestCreatesAndListsManagedSessions`:

```go
func TestListSessionsGroupsRotatedBackupsWithCanonicalSession(t *testing.T) {
	root := tempDir(t)
	store := mustFromCwd(t, root)

	sess := New().WithWorkspaceRoot(root)
	if err := sess.PushUserText("message from rotated snapshot"); err != nil {
		t.Fatalf("push rotated message: %v", err)
	}
	handle := store.CreateHandle(sess.SessionID)
	sess.WithPersistencePath(handle.Path)
	rotatedPath := rotatedFixturePath(handle, 1778559248735)
	saveSessionFixture(t, sess, rotatedPath)

	if err := sess.PushUserText("message from active snapshot"); err != nil {
		t.Fatalf("push active message: %v", err)
	}
	if err := sess.SaveToPath(handle.Path); err != nil {
		t.Fatalf("save canonical session: %v", err)
	}

	summaries, err := store.ListSessions()
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}

	if len(summaries) != 1 {
		t.Fatalf("expected 1 logical session, got %d: %#v", len(summaries), summaries)
	}
	if summaries[0].ID != sess.SessionID {
		t.Fatalf("summary ID = %q, want %q", summaries[0].ID, sess.SessionID)
	}
	if summaries[0].Path != handle.Path {
		t.Fatalf("summary path = %q, want canonical path %q", summaries[0].Path, handle.Path)
	}
	if summaries[0].MessageCount != 2 {
		t.Fatalf("summary message count = %d, want merged count 2", summaries[0].MessageCount)
	}
}
```

- [ ] **Step 3: Run the focused test and confirm it fails**

Run:

```bash
go test ./internal/session -run TestListSessionsGroupsRotatedBackupsWithCanonicalSession -count=1
```

Expected: FAIL. Current code either ignores the rotated file entirely or reports the active file only, so `MessageCount` is `2` only if the active snapshot happens to include both messages; if this passes because the active snapshot includes both messages, change the test setup so the active file is a separate session object with only the second message before continuing:

```go
active := New().WithWorkspaceRoot(root)
active.SessionID = sess.SessionID
active.CreatedAtMS = sess.CreatedAtMS
active.UpdatedAtMS = sess.UpdatedAtMS + 1
active.Messages = []types.ConversationMessage{types.NewUserText("message from active snapshot")}
active.WithPersistencePath(handle.Path)
if err := active.SaveToPath(handle.Path); err != nil {
	t.Fatalf("save canonical session: %v", err)
}
```

Also add `github.com/autobytaste-lab/tastecode-go/internal/types` to the test imports if using the fallback setup.

- [ ] **Step 4: Commit the failing test**

```bash
git add /Users/dev/autobytaste/taste-code/go/internal/session/session_control_test.go
git commit -m "test: cover grouped rotated session listing"
```

---

### Task 2: Implement rotated family discovery and grouped listing

**Files:**
- Modify: `go/internal/session/session_control.go`
- Test: `go/internal/session/session_control_test.go`

- [ ] **Step 1: Add helper types and filename classification**

In `go/internal/session/session_control.go`, add these types near `// --- Internal helpers ---`:

```go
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
```

Replace `isRotatedSessionFileName` with this implementation and add the new helpers below it:

```go
func isRotatedSessionFileName(name string) bool {
	_, ok := rotatedSessionBaseAndTimestamp(name)
	return ok
}

func rotatedSessionBaseAndTimestamp(name string) (string, bool) {
	base, _, ok := rotatedSessionBaseTimestampParts(name)
	return base, ok
}

func rotatedSessionBaseTimestampParts(name string) (string, uint64, bool) {
	name = strings.TrimSpace(filepath.Base(name))
	if !strings.HasSuffix(name, "."+primarySessionExtension) {
		return "", 0, false
	}
	stem := strings.TrimSuffix(name, "."+primarySessionExtension)
	marker := ".rot-"
	idx := strings.LastIndex(stem, marker)
	if idx < 0 || idx+len(marker) >= len(stem) {
		return "", 0, false
	}
	rawTimestamp := stem[idx+len(marker):]
	var ts uint64
	for _, r := range rawTimestamp {
		if r < '0' || r > '9' {
			return "", 0, false
		}
		ts = ts*10 + uint64(r-'0')
	}
	return stem[:idx], ts, true
}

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
```

- [ ] **Step 2: Add family ordering helpers**

Add these helpers below `classifySessionFile`:

```go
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

func sessionFileCandidateLessOrEqual(a, b sessionFileCandidate) bool {
	if a.Rotated != b.Rotated {
		return a.Rotated
	}
	if a.RotatedAtMS != b.RotatedAtMS {
		return a.RotatedAtMS < b.RotatedAtMS
	}
	return a.Path <= b.Path
}
```

Add `sort` is not needed because the helpers use insertion sort. Do not add a new import for sorting.

- [ ] **Step 3: Replace `collectSessionsFromDir` with grouped logic**

Replace the body of `collectSessionsFromDir` with:

```go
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
```

- [ ] **Step 4: Add `summaryForSessionFileFamily`**

Add this helper below `collectSessionsFromDir`:

```go
func (s *SessionStore) summaryForSessionFileFamily(family sessionFileFamily) (ManagedSessionSummary, bool) {
	canonicalPath := family.Canonical
	if canonicalPath == "" {
		canonicalPath = filepath.Join(filepath.Dir(family.Files[len(family.Files)-1].Path), fmt.Sprintf("%s.%s", family.ID, primarySessionExtension))
	}

	merged, modifiedMillis, err := s.loadMergedSessionFamily(family, canonicalPath)
	if err != nil {
		info, statErr := os.Stat(canonicalPath)
		if statErr != nil && len(family.Files) > 0 {
			info, statErr = os.Stat(family.Files[len(family.Files)-1].Path)
		}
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
```

- [ ] **Step 5: Add a temporary minimal merge loader to satisfy listing**

Add this temporary implementation below `summaryForSessionFileFamily`; later tasks will expand it:

```go
func (s *SessionStore) loadMergedSessionFamily(family sessionFileFamily, canonicalPath string) (*Session, uint64, error) {
	var loaded *Session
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
		loaded = sess
	}
	if loaded == nil {
		if firstErr == nil {
			firstErr = fmt.Errorf("no readable session files for %s", family.ID)
		}
		return nil, modifiedMillis, firstErr
	}
	loaded.SessionID = family.ID
	loaded.WithWorkspaceRoot(s.workspaceRoot).WithPersistencePath(canonicalPath)
	return loaded, modifiedMillis, nil
}
```

- [ ] **Step 6: Run the focused grouped-listing test**

Run:

```bash
go test ./internal/session -run TestListSessionsGroupsRotatedBackupsWithCanonicalSession -count=1
```

Expected: PASS.

- [ ] **Step 7: Run the full session package tests**

Run:

```bash
go test ./internal/session -count=1
```

Expected: PASS.

- [ ] **Step 8: Commit grouped listing implementation**

```bash
git add /Users/dev/autobytaste/taste-code/go/internal/session/session_control.go /Users/dev/autobytaste/taste-code/go/internal/session/session_control_test.go
git commit -m "feat: group rotated session backups in history"
```

---

### Task 3: Add failing tests for merged load and canonical persistence path

**Files:**
- Modify: `go/internal/session/session_control_test.go`

- [ ] **Step 1: Add imports needed for explicit message fixtures**

If not already present, add this import to `go/internal/session/session_control_test.go`:

```go
"github.com/autobytaste-lab/tastecode-go/internal/types"
```

The import block should include both standard library imports and the project import:

```go
import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)
```

- [ ] **Step 2: Add the merged-load test**

Append this test near the grouped-listing test:

```go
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
```

- [ ] **Step 3: Run the focused test and confirm it fails**

Run:

```bash
go test ./internal/session -run TestLoadSessionMergesRotatedAndActiveMessages -count=1
```

Expected: FAIL because `LoadSession` still loads only the canonical active file.

- [ ] **Step 4: Commit the failing test**

```bash
git add /Users/dev/autobytaste/taste-code/go/internal/session/session_control_test.go
git commit -m "test: cover merged rotated session load"
```

---

### Task 4: Implement merged family loading and message deduplication

**Files:**
- Modify: `go/internal/session/session_control.go`
- Test: `go/internal/session/session_control_test.go`

- [ ] **Step 1: Add logical-family resolution helpers**

Add these helpers below `ResolveManagedPath`:

```go
func (s *SessionStore) resolveManagedFamily(sessionID string) (sessionFileFamily, string, error) {
	canonicalPath := filepath.Join(s.sessionsRoot, fmt.Sprintf("%s.%s", sessionID, primarySessionExtension))
	family := sessionFileFamily{ID: sessionID, Canonical: canonicalPath}
	if fileExists(canonicalPath) {
		family.Files = append(family.Files, sessionFileCandidate{ID: sessionID, Path: canonicalPath})
	}
	legacyPath := filepath.Join(s.sessionsRoot, fmt.Sprintf("%s.%s", sessionID, legacySessionExtension))
	if fileExists(legacyPath) {
		family.Files = append(family.Files, sessionFileCandidate{ID: sessionID, Path: legacyPath})
		if family.Canonical == canonicalPath && !fileExists(canonicalPath) {
			family.Canonical = legacyPath
		}
	}
	for _, candidate := range s.rotatedCandidatesForSessionID(s.sessionsRoot, sessionID) {
		family.Files = append(family.Files, candidate)
	}

	if legacyRoot := s.legacySessionsRoot(); legacyRoot != "" {
		legacyCanonical := filepath.Join(legacyRoot, fmt.Sprintf("%s.%s", sessionID, primarySessionExtension))
		if fileExists(legacyCanonical) {
			family.Files = append(family.Files, sessionFileCandidate{ID: sessionID, Path: legacyCanonical})
			if !fileExists(canonicalPath) {
				family.Canonical = legacyCanonical
			}
		}
		for _, candidate := range s.rotatedCandidatesForSessionID(legacyRoot, sessionID) {
			family.Files = append(family.Files, candidate)
		}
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
```

- [ ] **Step 2: Update `LoadSession` to merge managed session-id references**

Replace `LoadSession` with:

```go
// LoadSession resolves a reference, loads the session, and validates it.
func (s *SessionStore) LoadSession(reference string) (LoadedManagedSession, error) {
	handle, err := s.ResolveReference(reference)
	if err != nil {
		return LoadedManagedSession{}, err
	}

	if !isRotatedSessionFileName(filepath.Base(handle.Path)) {
		if family, canonicalPath, familyErr := s.resolveManagedFamily(handle.ID); familyErr == nil {
			merged, _, mergeErr := s.loadMergedSessionFamily(family, canonicalPath)
			if mergeErr != nil {
				return LoadedManagedSession{}, &SessionControlError{
					Kind: SessionControlErrorSession, Msg: "load session", Wrap: mergeErr,
				}
			}
			return LoadedManagedSession{
				Handle:  SessionHandle{ID: merged.SessionID, Path: canonicalPath},
				Session: merged,
			}, nil
		}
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
```

- [ ] **Step 3: Replace `loadMergedSessionFamily` with full merge logic**

Replace the temporary `loadMergedSessionFamily` with:

```go
func (s *SessionStore) loadMergedSessionFamily(family sessionFileFamily, canonicalPath string) (*Session, uint64, error) {
	var merged *Session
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
		if merged == nil {
			merged = cloneSessionForMerge(sess)
			merged.SessionID = family.ID
			continue
		}
		mergeSessionInto(merged, sess)
	}
	if merged == nil {
		if firstErr == nil {
			firstErr = fmt.Errorf("no readable session files for %s", family.ID)
		}
		return nil, modifiedMillis, firstErr
	}
	merged.SessionID = family.ID
	merged.Messages = dedupeMergedMessages(merged.Messages)
	merged.PromptHistory = dedupePromptHistory(merged.PromptHistory)
	merged.WithWorkspaceRoot(s.workspaceRoot).WithPersistencePath(canonicalPath)
	return merged, modifiedMillis, nil
}
```

- [ ] **Step 4: Add metadata merge helpers**

Add these helpers below `loadMergedSessionFamily`:

```go
func cloneSessionForMerge(sess *Session) *Session {
	out := *sess
	out.Messages = copyMessages(sess.Messages)
	out.PromptHistory = copySlice(sess.PromptHistory)
	if sess.Compaction != nil {
		compaction := *sess.Compaction
		out.Compaction = &compaction
	}
	if sess.ForkInfo != nil {
		forkInfo := *sess.ForkInfo
		if sess.ForkInfo.BranchName != nil {
			branch := *sess.ForkInfo.BranchName
			forkInfo.BranchName = &branch
		}
		out.ForkInfo = &forkInfo
	}
	out.AutoByTaste = copyAutoByTastetate(sess.AutoByTaste)
	out.WithWorkspaceRoot(sess.WorkspaceRoot()).WithPersistencePath(sess.PersistencePath())
	return &out
}

func mergeSessionInto(target *Session, source *Session) {
	if source.CreatedAtMS != 0 && (target.CreatedAtMS == 0 || source.CreatedAtMS < target.CreatedAtMS) {
		target.CreatedAtMS = source.CreatedAtMS
	}
	if source.UpdatedAtMS > target.UpdatedAtMS {
		target.UpdatedAtMS = source.UpdatedAtMS
	}
	if strings.TrimSpace(source.Title) != "" {
		target.Title = source.Title
	}
	if strings.TrimSpace(source.Model) != "" {
		target.Model = source.Model
	}
	if source.Compaction != nil {
		compaction := *source.Compaction
		target.Compaction = &compaction
	}
	if source.ForkInfo != nil {
		forkInfo := *source.ForkInfo
		if source.ForkInfo.BranchName != nil {
			branch := *source.ForkInfo.BranchName
			forkInfo.BranchName = &branch
		}
		target.ForkInfo = &forkInfo
	}
	if source.AutoByTaste != nil {
		target.AutoByTaste = copyAutoByTastetate(source.AutoByTaste)
	}
	target.Messages = append(target.Messages, source.Messages...)
	target.PromptHistory = append(target.PromptHistory, source.PromptHistory...)
}
```

- [ ] **Step 5: Add message and prompt dedupe helpers**

Add these helpers below `mergeSessionInto`:

```go
func dedupeMergedMessages(messages []types.ConversationMessage) []types.ConversationMessage {
	out := make([]types.ConversationMessage, 0, len(messages))
	indexByKey := make(map[string]int, len(messages))
	for _, msg := range messages {
		key := mergedMessageKey(msg)
		if existingIndex, ok := indexByKey[key]; ok {
			if messageCompletenessScore(msg) > messageCompletenessScore(out[existingIndex]) {
				out[existingIndex] = msg
			}
			continue
		}
		indexByKey[key] = len(out)
		out = append(out, msg)
	}
	return out
}

func mergedMessageKey(msg types.ConversationMessage) string {
	blocks, err := json.Marshal(msg.Blocks)
	if err != nil {
		blocks = []byte(fmt.Sprintf("%#v", msg.Blocks))
	}
	return string(msg.Role) + ":" + string(blocks)
}

func messageCompletenessScore(msg types.ConversationMessage) int {
	score := len(msg.Blocks)
	for _, block := range msg.Blocks {
		if strings.TrimSpace(block.Text) != "" || strings.TrimSpace(block.Output) != "" {
			score += 10
		}
		if block.Type == "tool_use" || block.Type == "tool_result" {
			score += 20
		}
		if strings.TrimSpace(block.ToolUseID) != "" {
			score += 5
		}
	}
	if msg.Usage != nil {
		score++
	}
	return score
}

func dedupePromptHistory(entries []SessionPromptEntry) []SessionPromptEntry {
	out := make([]SessionPromptEntry, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		key := fmt.Sprintf("%d:%s", entry.TimestampMS, entry.Text)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, entry)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			a, b := out[j-1], out[j]
			if a.TimestampMS < b.TimestampMS || (a.TimestampMS == b.TimestampMS && a.Text <= b.Text) {
				break
			}
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
	return out
}
```

Confirm `session_control.go` import block includes `encoding/json`. It should become:

```go
import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)
```

- [ ] **Step 6: Run merged-load test**

Run:

```bash
go test ./internal/session -run TestLoadSessionMergesRotatedAndActiveMessages -count=1
```

Expected: PASS.

- [ ] **Step 7: Run grouped-listing test again**

Run:

```bash
go test ./internal/session -run 'Test(ListSessionsGroupsRotatedBackupsWithCanonicalSession|LoadSessionMergesRotatedAndActiveMessages)' -count=1
```

Expected: PASS.

- [ ] **Step 8: Run full session package tests**

Run:

```bash
go test ./internal/session -count=1
```

Expected: PASS.

- [ ] **Step 9: Commit merged loading implementation**

```bash
git add /Users/dev/autobytaste/taste-code/go/internal/session/session_control.go /Users/dev/autobytaste/taste-code/go/internal/session/session_control_test.go
git commit -m "feat: merge rotated session family on load"
```

---

### Task 5: Add tests for corrupt rotated backup tolerance and rotated path debug loading

**Files:**
- Modify: `go/internal/session/session_control_test.go`

- [ ] **Step 1: Add corrupt rotated backup test**

Append this test near the other rotated-family tests:

```go
func TestLoadSessionSkipsCorruptRotatedBackup(t *testing.T) {
	root := tempDir(t)
	store := mustFromCwd(t, root)

	active := New().WithWorkspaceRoot(root)
	handle := store.CreateHandle(active.SessionID)
	active.Messages = []types.ConversationMessage{types.NewUserText("active survives corrupt backup")}
	active.WithPersistencePath(handle.Path)
	if err := active.SaveToPath(handle.Path); err != nil {
		t.Fatalf("save active session: %v", err)
	}
	corruptPath := rotatedFixturePath(handle, 1778559248735)
	if err := os.WriteFile(corruptPath, []byte("{not valid jsonl\n"), 0600); err != nil {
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
```

- [ ] **Step 2: Add direct rotated path loading test**

Append this test after the corrupt backup test:

```go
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
```

- [ ] **Step 3: Run the new focused tests**

Run:

```bash
go test ./internal/session -run 'TestLoadSession(SkipsCorruptRotatedBackup|ByExplicitRotatedPathLoadsThatFileOnly)' -count=1
```

Expected: PASS. If the explicit rotated path test fails because `ResolveReference` returns `ID` as `session-...rot-...`, update `LoadSession` fallback path to keep path-based loading exactly as the old behavior after it detects `isRotatedSessionFileName(filepath.Base(handle.Path))`.

- [ ] **Step 4: Run all rotated-family tests**

Run:

```bash
go test ./internal/session -run 'Test(ListSessionsGroupsRotatedBackupsWithCanonicalSession|LoadSessionMergesRotatedAndActiveMessages|LoadSessionSkipsCorruptRotatedBackup|LoadSessionByExplicitRotatedPathLoadsThatFileOnly)' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit tolerance and debug-path tests**

```bash
git add /Users/dev/autobytaste/taste-code/go/internal/session/session_control_test.go /Users/dev/autobytaste/taste-code/go/internal/session/session_control.go
git commit -m "test: cover rotated session recovery cases"
```

---

### Task 6: Validate pruning, latest alias, and full Go session behavior

**Files:**
- Modify: `go/internal/session/session_control.go`
- Test: `go/internal/session/session_control_test.go`

- [ ] **Step 1: Add test that latest alias resolves grouped summaries correctly**

Append this test near `TestResolvesLatestAliasAndLoadsSession`:

```go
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
```

- [ ] **Step 2: Run latest alias test**

Run:

```bash
go test ./internal/session -run TestLatestAliasIgnoresRotatedBackupAsSeparateSession -count=1
```

Expected: PASS.

- [ ] **Step 3: Run full session tests**

Run:

```bash
go test ./internal/session -count=1
```

Expected: PASS.

- [ ] **Step 4: Run all Go tests**

Run:

```bash
go test ./... -count=1
```

Expected: PASS. If unrelated packages fail because of local environment dependencies, record the failing package and rerun `go test ./internal/session -count=1` to confirm the targeted package still passes.

- [ ] **Step 5: Commit validation test and any final fixes**

```bash
git add /Users/dev/autobytaste/taste-code/go/internal/session/session_control.go /Users/dev/autobytaste/taste-code/go/internal/session/session_control_test.go
git commit -m "test: ensure latest ignores rotated backups"
```

---

### Task 7: Final review and documentation check

**Files:**
- Read: `docs/AutoByTaste/specs/2026-05-12-merged-rotated-session-history-design.md`
- Read: `docs/AutoByTaste/plans/2026-05-12-merged-rotated-session-history.md`
- Verify: `go/internal/session/session_control.go`
- Verify: `go/internal/session/session_control_test.go`

- [ ] **Step 1: Review the changed Go diff**

Run:

```bash
git diff -- /Users/dev/autobytaste/taste-code/go/internal/session/session_control.go /Users/dev/autobytaste/taste-code/go/internal/session/session_control_test.go
```

Expected: Diff only contains session-family grouping, merge helpers, and tests described in this plan. No unrelated formatting or UI changes.

- [ ] **Step 2: Run targeted tests one final time**

Run:

```bash
go test ./internal/session -count=1
```

Expected: PASS.

- [ ] **Step 3: Check working tree status**

Run:

```bash
git status --short
```

Expected: Only intentional pre-existing files or no changes. If `go/internal/session/session_control.go` or `go/internal/session/session_control_test.go` remain modified after tests pass, commit them with:

```bash
git add /Users/dev/autobytaste/taste-code/go/internal/session/session_control.go /Users/dev/autobytaste/taste-code/go/internal/session/session_control_test.go
git commit -m "fix: merge rotated session history entries"
```

- [ ] **Step 4: Summarize implementation result**

Prepare a short handoff note with:

```text
Implemented backend logical session families for rotated JSONL backups.
Validated with: go test ./internal/session -count=1
Full suite: go test ./... -count=1 [PASS or list environment-related failures]
Key behavior: sidebar/API listing now receives one summary per base session id; LoadSession(base id) returns deduplicated merged messages; explicit rotated path loading remains available.
```
