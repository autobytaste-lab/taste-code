# Chat History Rotated Family API Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make `/api/chat-history` return one stable row per logical chat family and make archive-by-canonical or archive-by-rotated ID hide the whole family.

**Architecture:** Add API-level regression tests around real JSONL session files, then add a small backend coalescing boundary in `go/internal/webui/chat_history_store.go` so the web API is protected even if a repository returns duplicate canonical/rotated summaries. Keep the existing JSONL repository/session-store family merging as the primary file-backed behavior and use webui coalescing as a final invariant before DTO conversion.

**Tech Stack:** Go standard library, `net/http/httptest`, existing `go/internal/session`, existing `go/internal/session/persist/jsonl`, existing `go/internal/webui` tests.

---

## File Structure

- Create: `go/internal/webui/chat_history_rotated_family_test.go`
  - Responsibility: API-level regression tests for grouped rotated family listing, canonical IDs, corrupt rotated tolerance, archive-by-rotated-ID, and active family dedupe.
- Modify: `go/internal/webui/chat_history_store.go`
  - Responsibility: final `/api/chat-history` summary coalescing, canonical logical ID normalization, representative selection, cache key consistency, and archive handle resolution safety.
- Test existing: `go/internal/session/persist/jsonl/repository_test.go`
  - Responsibility: lower-level JSONL repository merge/archive coverage already exists; run it as a guard after webui changes.
- No Flutter files should be modified for this backend-first API guarantee.

---

### Task 1: Add failing API regression tests for rotated history families

**Files:**
- Create: `go/internal/webui/chat_history_rotated_family_test.go`

- [ ] **Step 1: Create the test file with helpers and the grouped-listing test**

Create `/Users/dev/autobytaste/taste-code/go/internal/webui/chat_history_rotated_family_test.go` with this content:

```go
package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	jsonlrepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/jsonl"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestChatHistoryAPIGroupsRotatedSessionFamily(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUIJSONLRepository(t, workspace)
	logicalID := "chat-family-api"

	canonical := sessionpkg.New().WithWorkspaceRoot(workspace)
	canonical.SessionID = logicalID
	canonical.CreatedAtMS = 1000
	canonical.UpdatedAtMS = 3000
	canonical.Messages = []types.ConversationMessage{
		types.NewUserText("canonical first prompt"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("canonical reply")}),
	}
	canonicalHandle := repo.Store().CreateHandle(logicalID)
	saveWebUITestSession(t, canonical, canonicalHandle.Path)

	rotated := sessionpkg.New().WithWorkspaceRoot(workspace)
	rotated.SessionID = logicalID
	rotated.CreatedAtMS = 1000
	rotated.UpdatedAtMS = 4000
	rotated.Messages = []types.ConversationMessage{
		types.NewUserText("rotated latest prompt"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("rotated reply")}),
	}
	saveWebUITestSession(t, rotated, rotatedWebUITestPath(canonicalHandle.Path, 1778559248735))

	other := sessionpkg.New().WithWorkspaceRoot(workspace)
	other.SessionID = "other-chat"
	other.CreatedAtMS = 1100
	other.UpdatedAtMS = 2500
	other.Messages = []types.ConversationMessage{types.NewUserText("other prompt")}
	saveWebUITestSession(t, other, repo.Store().CreateHandle(other.SessionID).Path)

	body := getChatHistoryForWorkspace(t, workspace, Config{CWD: workspace})

	if got := countHistoryID(body.History, logicalID); got != 1 {
		t.Fatalf("history contains %d rows for %q, want 1: %#v", got, logicalID, body.History)
	}
	if countHistoryID(body.History, logicalID+".rot-1778559248735") != 0 {
		t.Fatalf("history exposed rotated id: %#v", body.History)
	}
	item := findHistoryItem(t, body.History, logicalID)
	if item.ChatID != logicalID {
		t.Fatalf("chatId = %q, want canonical %q", item.ChatID, logicalID)
	}
	if item.MessageCount != 4 || item.UserCount != 2 || item.AssistantCount != 2 {
		t.Fatalf("counts = messages:%d users:%d assistants:%d, want 4/2/2", item.MessageCount, item.UserCount, item.AssistantCount)
	}
	if item.Preview != "rotated latest prompt" {
		t.Fatalf("preview = %q, want latest merged user prompt", item.Preview)
	}
}
```

- [ ] **Step 2: Add corrupt-rotated and archive-by-rotated-ID tests below the first test**

Append this code to the same file:

```go
func TestChatHistoryAPIToleratesCorruptRotatedBackup(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUIJSONLRepository(t, workspace)
	logicalID := "chat-corrupt-rotated"
	handle := repo.Store().CreateHandle(logicalID)

	canonical := sessionpkg.New().WithWorkspaceRoot(workspace)
	canonical.SessionID = logicalID
	canonical.CreatedAtMS = 1000
	canonical.UpdatedAtMS = 2000
	canonical.Messages = []types.ConversationMessage{types.NewUserText("valid canonical prompt")}
	saveWebUITestSession(t, canonical, handle.Path)

	corruptPath := rotatedWebUITestPath(handle.Path, 1778559248735)
	if err := os.WriteFile(corruptPath, []byte("{not valid jsonl\n"), 0o600); err != nil {
		t.Fatalf("write corrupt rotated fixture: %v", err)
	}

	body := getChatHistoryForWorkspace(t, workspace, Config{CWD: workspace})
	if len(body.History) != 1 {
		t.Fatalf("history length = %d, want 1: %#v", len(body.History), body.History)
	}
	item := body.History[0]
	if item.ChatID != logicalID || item.Title != "valid canonical prompt" {
		t.Fatalf("history item = %#v, want canonical item with valid title", item)
	}
}

func TestChatHistoryAPIArchiveByRotatedIDHidesWholeFamily(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUIJSONLRepository(t, workspace)
	logicalID := "chat-archive-rotated"
	handle := repo.Store().CreateHandle(logicalID)

	canonical := sessionpkg.New().WithWorkspaceRoot(workspace)
	canonical.SessionID = logicalID
	canonical.CreatedAtMS = 1000
	canonical.UpdatedAtMS = 2000
	canonical.Messages = []types.ConversationMessage{types.NewUserText("canonical prompt")}
	saveWebUITestSession(t, canonical, handle.Path)

	rotated := sessionpkg.New().WithWorkspaceRoot(workspace)
	rotated.SessionID = logicalID
	rotated.CreatedAtMS = 1000
	rotated.UpdatedAtMS = 3000
	rotated.Messages = []types.ConversationMessage{types.NewUserText("rotated prompt")}
	rotatedID := logicalID + ".rot-1778559248735"
	saveWebUITestSession(t, rotated, rotatedWebUITestPath(handle.Path, 1778559248735))

	handler := NewHandler(Config{Submit: noopSubmit, CWD: workspace})
	archiveURL := "/api/chat-history/" + url.PathEscape(rotatedID) + "?cwd=" + url.QueryEscape(workspace)
	req := httptest.NewRequest(http.MethodPost, archiveURL, strings.NewReader(`{"action":"archive"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("archive status = %d body=%s", rec.Code, rec.Body.String())
	}
	var mutation chatHistoryMutationResponse
	if err := json.NewDecoder(rec.Body).Decode(&mutation); err != nil {
		t.Fatalf("decode archive response: %v", err)
	}
	if mutation.Archived != 1 {
		t.Fatalf("archived = %d, want 1", mutation.Archived)
	}

	body := getChatHistoryForWorkspace(t, workspace, Config{CWD: workspace})
	if len(body.History) != 0 {
		t.Fatalf("history after archive = %#v, want empty", body.History)
	}
	if _, err := os.Stat(handle.Path); !os.IsNotExist(err) {
		t.Fatalf("canonical stat after archive = %v, want not exist", err)
	}
}
```

- [ ] **Step 3: Add active-family and helper functions at the bottom of the file**

Append this code to the same file:

```go
func TestChatHistoryAPIActiveRotatedFamilyAppearsOnce(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUIJSONLRepository(t, workspace)
	logicalID := "chat-active-family"
	handle := repo.Store().CreateHandle(logicalID)

	canonical := sessionpkg.New().WithWorkspaceRoot(workspace)
	canonical.SessionID = logicalID
	canonical.CreatedAtMS = 1000
	canonical.UpdatedAtMS = 3000
	canonical.Messages = []types.ConversationMessage{types.NewUserText("active canonical prompt")}
	saveWebUITestSession(t, canonical, handle.Path)

	rotated := sessionpkg.New().WithWorkspaceRoot(workspace)
	rotated.SessionID = logicalID
	rotated.CreatedAtMS = 1000
	rotated.UpdatedAtMS = 2000
	rotated.Messages = []types.ConversationMessage{types.NewUserText("older rotated prompt")}
	saveWebUITestSession(t, rotated, rotatedWebUITestPath(handle.Path, 1778559248735))

	body := getChatHistoryForWorkspace(t, workspace, Config{CWD: workspace, SessionID: logicalID})
	if len(body.History) != 1 {
		t.Fatalf("history length = %d, want 1: %#v", len(body.History), body.History)
	}
	item := body.History[0]
	if item.ChatID != logicalID || !item.Active || !item.Running || item.Status != "active" {
		t.Fatalf("active history item = %#v, want one active canonical row", item)
	}
}

func mustWebUIJSONLRepository(t *testing.T, workspace string) *jsonlrepo.Repository {
	t.Helper()
	repo, err := jsonlrepo.FromCwd(workspace)
	if err != nil {
		t.Fatalf("jsonl repo: %v", err)
	}
	return repo
}

func saveWebUITestSession(t *testing.T, sess *sessionpkg.Session, path string) {
	t.Helper()
	previousPath := sess.PersistencePath()
	sess.WithPersistencePath(path)
	if err := sess.SaveToPath(path); err != nil {
		t.Fatalf("save session fixture %s: %v", path, err)
	}
	sess.WithPersistencePath(previousPath)
}

func rotatedWebUITestPath(canonicalPath string, timestamp uint64) string {
	ext := filepath.Ext(canonicalPath)
	stem := strings.TrimSuffix(canonicalPath, ext)
	return fmt.Sprintf("%s.rot-%d.jsonl", stem, timestamp)
}

func getChatHistoryForWorkspace(t *testing.T, workspace string, cfg Config) chatHistoryResponse {
	t.Helper()
	if cfg.Submit == nil {
		cfg.Submit = noopSubmit
	}
	if strings.TrimSpace(cfg.CWD) == "" {
		cfg.CWD = workspace
	}
	handler := NewHandler(cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/chat-history?cwd="+url.QueryEscape(workspace), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("chat history status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body chatHistoryResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode chat history response: %v", err)
	}
	return body
}

func countHistoryID(history []chatHistoryDTO, id string) int {
	count := 0
	for _, item := range history {
		if item.ChatID == id {
			count++
		}
	}
	return count
}

func findHistoryItem(t *testing.T, history []chatHistoryDTO, id string) chatHistoryDTO {
	t.Helper()
	for _, item := range history {
		if item.ChatID == id {
			return item
		}
	}
	t.Fatalf("history item %q not found in %#v", id, history)
	return chatHistoryDTO{}
}

var _ persist.Repository = (*jsonlrepo.Repository)(nil)
var _ = context.Background
```

- [ ] **Step 4: Run the focused API tests and verify the current behavior**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'TestChatHistoryAPI(GroupsRotatedSessionFamily|ToleratesCorruptRotatedBackup|ArchiveByRotatedIDHidesWholeFamily|ActiveRotatedFamilyAppearsOnce)' -count=1
```

Expected before implementation: at least one test may fail if `/api/chat-history` leaks duplicate summaries, returns a rotated `chatId`, fails on corrupt rotated files, or does not archive the family for a rotated ID. If all tests pass, continue anyway: the tests document the API guarantee and protect against regression.

- [ ] **Step 5: Commit the API regression tests**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/webui/chat_history_rotated_family_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover rotated chat history API families"
```

---

### Task 2: Add final web API summary coalescing

**Files:**
- Modify: `go/internal/webui/chat_history_store.go`
- Test: `go/internal/webui/chat_history_rotated_family_test.go`

- [ ] **Step 1: Add summary coalescing in `chatHistorySummaries` before DTO conversion**

In `/Users/dev/autobytaste/taste-code/go/internal/webui/chat_history_store.go`, find this block in `chatHistorySummaries`:

```go
	summaries, err := repo.List(ctx, persist.ListSessionsQuery{
		WorkspaceRoot:   workspaceRoot,
		ActiveSessionID: s.activeChatHistorySessionID(workspaceRoot),
	})
	if err != nil {
		return nil, err
	}
	history := make([]chatHistoryDTO, 0, len(summaries))
```

Replace it with:

```go
	activeSessionID := canonicalChatHistoryID(s.activeChatHistorySessionID(workspaceRoot))
	summaries, err := repo.List(ctx, persist.ListSessionsQuery{
		WorkspaceRoot:   workspaceRoot,
		ActiveSessionID: activeSessionID,
	})
	if err != nil {
		return nil, err
	}
	summaries = coalesceChatHistorySummaries(summaries, activeSessionID)
	history := make([]chatHistoryDTO, 0, len(summaries))
```

- [ ] **Step 2: Add coalescing helpers below `chatHistorySummaries`**

In the same file, immediately after `chatHistorySummaries`, add:

```go
// coalesceChatHistorySummaries enforces the /api/chat-history invariant that one logical
// session family appears at most once, even if a repository returns canonical and rotated
// summaries separately.
func coalesceChatHistorySummaries(summaries []persist.SessionSummary, activeSessionID string) []persist.SessionSummary {
	activeSessionID = canonicalChatHistoryID(activeSessionID)
	byID := make(map[string]persist.SessionSummary, len(summaries))
	for _, summary := range summaries {
		logicalID := canonicalChatHistoryID(summary.ID)
		if logicalID == "" {
			continue
		}
		summary.ID = logicalID
		summary.Active = summary.Active || (activeSessionID != "" && logicalID == activeSessionID)
		if summary.Active {
			summary.Status = "active"
		}
		existing, ok := byID[logicalID]
		if !ok || chatHistorySummaryIsBetter(summary, existing) {
			byID[logicalID] = summary
		}
	}
	out := make([]persist.SessionSummary, 0, len(byID))
	for _, summary := range byID {
		out = append(out, summary)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return chatHistorySummarySortLess(out[i], out[j])
	})
	return out
}

func chatHistorySummaryIsBetter(candidate persist.SessionSummary, existing persist.SessionSummary) bool {
	if candidate.Active != existing.Active {
		return candidate.Active
	}
	candidateCanonical := summaryLooksCanonical(candidate)
	existingCanonical := summaryLooksCanonical(existing)
	if candidateCanonical != existingCanonical && (candidate.Active || existing.Active) {
		return candidateCanonical
	}
	if candidate.ModifiedEpochMillis != existing.ModifiedEpochMillis {
		return candidate.ModifiedEpochMillis > existing.ModifiedEpochMillis
	}
	if candidate.UpdatedAtMS != existing.UpdatedAtMS {
		return candidate.UpdatedAtMS > existing.UpdatedAtMS
	}
	if candidate.MessageCount != existing.MessageCount {
		return candidate.MessageCount > existing.MessageCount
	}
	if strings.TrimSpace(candidate.Preview) != "" && strings.TrimSpace(existing.Preview) == "" {
		return true
	}
	if strings.TrimSpace(candidate.Title) != "" && strings.TrimSpace(existing.Title) == "" {
		return true
	}
	return candidate.ID > existing.ID
}

func chatHistorySummarySortLess(left persist.SessionSummary, right persist.SessionSummary) bool {
	if left.Active != right.Active {
		return left.Active
	}
	leftUpdated := firstNonZeroUint64(left.ModifiedEpochMillis, left.UpdatedAtMS)
	rightUpdated := firstNonZeroUint64(right.ModifiedEpochMillis, right.UpdatedAtMS)
	if leftUpdated != rightUpdated {
		return leftUpdated > rightUpdated
	}
	if left.CreatedAtMS != right.CreatedAtMS {
		return left.CreatedAtMS > right.CreatedAtMS
	}
	return left.ID > right.ID
}

func summaryLooksCanonical(summary persist.SessionSummary) bool {
	id := strings.TrimSpace(summary.ID)
	return id != "" && id == canonicalChatHistoryID(id)
}
```

- [ ] **Step 3: Run the focused webui tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'TestChatHistoryAPI(GroupsRotatedSessionFamily|ToleratesCorruptRotatedBackup|ArchiveByRotatedIDHidesWholeFamily|ActiveRotatedFamilyAppearsOnce)' -count=1
```

Expected: PASS.

- [ ] **Step 4: Run the existing chat history DTO tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'Test(ChatHistoryDTO|ChatHistorySummaries|ProjectChatHistory)' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit the webui coalescing implementation**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/webui/chat_history_store.go
git -C /Users/dev/autobytaste/taste-code commit -m "fix: coalesce rotated chat history API families"
```

---

### Task 3: Harden JSONL repository archive/list behavior for rotated IDs

**Files:**
- Modify: `go/internal/session/persist/jsonl/repository_test.go`
- Modify: `go/internal/session/persist/jsonl/repository.go`
- Test: `go/internal/session/persist/jsonl/repository_test.go`

- [ ] **Step 1: Add a JSONL repository test for archive by rotated logical ID**

In `/Users/dev/autobytaste/taste-code/go/internal/session/persist/jsonl/repository_test.go`, append this test after `TestRepositoryListAndLoadMergeRotatedFamily`:

```go
func TestRepositoryArchiveByRotatedIDArchivesWholeFamily(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	repo := mustRepository(t, workspace)

	sess := sessionpkg.New().WithWorkspaceRoot(workspace)
	sess.SessionID = "jsonl-archive-rotated"
	handle := repo.store.CreateHandle(sess.SessionID)
	sess.Messages = []types.ConversationMessage{types.NewUserText("canonical message")}
	saveSessionFixture(t, sess, handle.Path)

	rotated := sessionpkg.New().WithWorkspaceRoot(workspace)
	rotated.SessionID = sess.SessionID
	rotated.Messages = []types.ConversationMessage{types.NewUserText("rotated message")}
	rotatedPath := rotatedFixturePath(handle, 1778559248735)
	saveSessionFixture(t, rotated, rotatedPath)

	if err := repo.Archive(ctx, persist.SessionHandle{ID: sess.SessionID + ".rot-1778559248735", WorkspaceRoot: workspace}); err != nil {
		t.Fatalf("Archive rotated ID: %v", err)
	}
	if _, err := os.Stat(handle.Path); !os.IsNotExist(err) {
		t.Fatalf("canonical stat after archive = %v, want not exist", err)
	}
	if _, err := os.Stat(rotatedPath); !os.IsNotExist(err) {
		t.Fatalf("rotated stat after archive = %v, want not exist", err)
	}
	summaries, err := repo.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: workspace})
	if err != nil {
		t.Fatalf("List after archive: %v", err)
	}
	if len(summaries) != 0 {
		t.Fatalf("summaries after archive = %#v, want empty", summaries)
	}
}
```

- [ ] **Step 2: Run the new repository test and verify current behavior**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session/persist/jsonl -run TestRepositoryArchiveByRotatedIDArchivesWholeFamily -count=1
```

Expected before implementation: FAIL if `Repository.Archive` treats the rotated suffix as a literal ID and cannot find the family. PASS is also acceptable if existing code already canonicalizes this path.

- [ ] **Step 3: Canonicalize IDs in JSONL family path resolution**

In `/Users/dev/autobytaste/taste-code/go/internal/session/persist/jsonl/repository.go`, find `familyPaths` and replace the initial ID assignment:

```go
	id := strings.TrimSpace(handle.ID)
```

with:

```go
	id := sessionIDFromPath(strings.TrimSpace(handle.ID))
	if id == "" {
		id = strings.TrimSpace(handle.ID)
	}
```

Then find `managedHandle` and replace:

```go
	id := strings.TrimSpace(handle.ID)
	if id == "" {
		id = strings.TrimSpace(fallbackID)
	}
```

with:

```go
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
```

- [ ] **Step 4: Run JSONL repository tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session/persist/jsonl -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit the JSONL archive hardening**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/session/persist/jsonl/repository.go /Users/dev/autobytaste/taste-code/go/internal/session/persist/jsonl/repository_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "fix: archive jsonl rotated session families"
```

---

### Task 4: Run integration guards and document verification

**Files:**
- Modify: `docs/superpowers/plans/2026-05-22-chat-history-rotated-family-api.md`

- [ ] **Step 1: Run focused backend package tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui ./internal/session ./internal/session/persist/jsonl -count=1
```

Expected: PASS.

- [ ] **Step 2: Run related Flutter defensive tests without modifying Flutter code**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name "project chat history"
```

Expected: PASS. These tests confirm the Flutter sidebar still defensively canonicalizes/dedupes local and saved chat history while the backend provides clean saved history.

- [ ] **Step 3: Append verification results to this plan**

After the task list in `/Users/dev/autobytaste/taste-code/docs/superpowers/plans/2026-05-22-chat-history-rotated-family-api.md`, append this section with the actual command results:

```markdown
---

## Verification Results

- `go test ./internal/webui ./internal/session ./internal/session/persist/jsonl -count=1`: PASS
- `flutter test test/runtime_models_test.dart --plain-name "project chat history"`: PASS
```

If a command fails, record the failing command and failure summary instead of marking PASS, then fix the failure before final review.

- [ ] **Step 4: Commit verification notes**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/docs/superpowers/plans/2026-05-22-chat-history-rotated-family-api.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: record chat history rotated family verification"
```

---

## Manual Smoke Check

After all tasks pass, manually verify the user scenario:

1. Open TasteCode UI for a workspace with saved chat history.
2. Start a new chat and leave it running.
3. Archive a different saved chat history item.
4. Confirm `/api/chat-history?cwd=<workspace>` returns no `*.rot-*` duplicate rows.
5. Confirm the sidebar keeps the running chat active and visible.
6. Confirm only the archived chat disappears.

---

## Verification Results

- `go test ./internal/webui -run 'TestChatHistoryAPI(GroupsRotatedSessionFamily|ToleratesCorruptRotatedBackup|ArchiveByRotatedIDHidesWholeFamily|ActiveRotatedFamilyAppearsOnce)' -count=1`: PASS
- `go test ./internal/webui -run 'Test(ChatHistoryDTO|ChatHistorySummaries|ProjectChatHistory)' -count=1`: PASS
- `go test ./internal/session/persist/jsonl -run TestRepositoryArchiveByRotatedIDArchivesWholeFamily -count=1`: PASS
- `go test ./internal/session/persist/jsonl -count=1`: PASS
- `go test ./internal/webui ./internal/session ./internal/session/persist/jsonl -count=1`: PASS
- `flutter test test/runtime_models_test.dart --plain-name "project chat history"`: PASS
