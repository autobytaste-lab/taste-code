# Chat History Stable ID JSONL Rotation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make rotated JSONL chat files resolve to one stable canonical chat ID across Go persistence, WebUI chat-history APIs, and Flutter sidebar state.

**Architecture:** Backend canonicalization owns logical chat identity. The JSONL repository groups physical files by canonical ID, WebUI coalesces summaries defensively before returning DTOs, and Flutter mirrors canonicalization only as a defensive UI/state layer. Mutations operate on whole file families so archived or deleted rotated files cannot reappear.

**Tech Stack:** Go (`internal/session/persist/jsonl`, `internal/webui`), Flutter/Dart (`clients/flutter/tastecode_ui`), Go tests, Flutter widget/model tests.

---

## File Structure

- Modify `go/internal/session/persist/jsonl/repository.go`
  - Responsibility: canonicalize JSONL session IDs from filenames and group matching physical session files for load/list/archive/delete.
- Modify `go/internal/session/persist/jsonl/repository_test.go`
  - Responsibility: repository-level canonical ID, list, load, archive, and delete tests for `.rot-<digits>` and `.r<digits>` families.
- Modify `go/internal/webui/chat_history_store.go`
  - Responsibility: canonicalize chat-history IDs, coalesce summaries, expose canonical DTO IDs, and load canonical family conversations.
- Modify `go/internal/webui/chat_history_handlers.go`
  - Responsibility: route archive/delete/load requests through canonical handles and invalidate canonical cache keys.
- Modify `go/internal/webui/chat_history_latest_test.go` and `go/internal/webui/chat_history_rotated_family_test.go`
  - Responsibility: API-level canonicalization, grouping, rotated-ID mutation, and loading regression tests.
- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart`
  - Responsibility: add Dart canonical chat ID helper and use canonical IDs in `ProjectChatHistoryItem`, `ConversationSummary`, and `ConversationStore` methods.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Responsibility: use canonical IDs when opening, hydrating, archiving, removing, and filtering project chat history.
- Modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart` and/or `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Responsibility: Flutter canonicalization, dedupe, archived filtering, and active matching tests.

---

### Task 1: JSONL repository canonical ID rules

**Files:**
- Modify: `go/internal/session/persist/jsonl/repository.go`
- Test: `go/internal/session/persist/jsonl/repository_test.go`

- [x] **Step 1: Add failing canonicalization tests**

Append this test to `go/internal/session/persist/jsonl/repository_test.go`:

```go
func TestSessionIDFromPathCanonicalizesRotatedFiles(t *testing.T) {
	cases := map[string]string{
		"chat-a.jsonl":                         "chat-a",
		"chat-a.json":                          "chat-a",
		"chat-a.rot-1778559248735.jsonl":       "chat-a",
		"chat-a.rot-1778559248735":             "chat-a",
		"chat-a.r0001.jsonl":                   "chat-a",
		"chat-a.r0001":                         "chat-a",
		"chat-a.r12.jsonl":                     "chat-a",
		" chat-a.r12.jsonl ":                   "chat-a",
		"chat.r0001.notes.jsonl":               "chat.r0001.notes",
		"chat.rot-1778559248735.notes.jsonl":   "chat.rot-1778559248735.notes",
		"chat-a.rnotdigits.jsonl":              "chat-a.rnotdigits",
		"chat-a.rot-notdigits.jsonl":           "chat-a.rot-notdigits",
	}
	for input, want := range cases {
		if got := sessionIDFromPath(input); got != want {
			t.Fatalf("sessionIDFromPath(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestMatchesSessionFileNameMatchesCanonicalFamily(t *testing.T) {
	cases := []struct {
		name string
		id   string
		want bool
	}{
		{name: "chat-a.jsonl", id: "chat-a", want: true},
		{name: "chat-a.r0001.jsonl", id: "chat-a", want: true},
		{name: "chat-a.r0002.jsonl", id: "chat-a.r0001", want: true},
		{name: "chat-a.rot-1778559248735.jsonl", id: "chat-a", want: true},
		{name: "chat-a.r0001.notes.jsonl", id: "chat-a", want: false},
		{name: "other.r0001.jsonl", id: "chat-a", want: false},
	}
	for _, tc := range cases {
		if got := matchesSessionFileName(tc.name, tc.id); got != tc.want {
			t.Fatalf("matchesSessionFileName(%q, %q) = %v, want %v", tc.name, tc.id, got, tc.want)
		}
	}
}
```

- [x] **Step 2: Run tests and verify they fail if helper is incomplete**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session/persist/jsonl -run 'TestSessionIDFromPathCanonicalizesRotatedFiles|TestMatchesSessionFileNameMatchesCanonicalFamily' -count=1
```

Expected before implementation: failure for `.r<digits>` or non-terminal suffix cases if not already implemented.

- [x] **Step 3: Implement terminal-only canonicalization**

In `go/internal/session/persist/jsonl/repository.go`, make `sessionIDFromPath`, `matchesSessionFileName`, and `allDigits` match this behavior:

```go
func sessionIDFromPath(path string) string {
	name := filepath.Base(strings.TrimSpace(path))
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

func matchesSessionFileName(name string, id string) bool {
	canonicalID := sessionIDFromPath(id)
	if canonicalID == "" {
		canonicalID = strings.TrimSpace(id)
	}
	return sessionIDFromPath(name) == canonicalID
}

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
```

- [x] **Step 4: Run focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session/persist/jsonl -run 'TestSessionIDFromPathCanonicalizesRotatedFiles|TestMatchesSessionFileNameMatchesCanonicalFamily' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit repository canonicalization**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/session/persist/jsonl/repository.go go/internal/session/persist/jsonl/repository_test.go
git commit -m "fix(jsonl): canonicalize rotated chat session ids"
```

---

### Task 2: JSONL repository family list/load/archive/delete

**Files:**
- Modify: `go/internal/session/persist/jsonl/repository.go`
- Test: `go/internal/session/persist/jsonl/repository_test.go`

- [x] **Step 1: Add failing family behavior tests**

Append these tests to `go/internal/session/persist/jsonl/repository_test.go`:

```go
func TestRepositoryListCoalescesNumberedRotatedFamily(t *testing.T) {
	ctx := context.Background()
	repo := mustRepository(t, t.TempDir())
	writeRepositorySession(t, repo, "chat-numbered-family", 1000, "base prompt")
	writeRepositorySession(t, repo, "chat-numbered-family.r0001", 2000, "rotated prompt one")
	writeRepositorySession(t, repo, "chat-numbered-family.r0002", 3000, "rotated prompt two")

	summaries, err := repo.List(ctx, persist.ListSessionsQuery{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var count int
	for _, summary := range summaries {
		if strings.HasPrefix(summary.ID, "chat-numbered-family") {
			count++
			if summary.ID != "chat-numbered-family" {
				t.Fatalf("summary ID = %q, want canonical chat-numbered-family", summary.ID)
			}
		}
	}
	if count != 1 {
		t.Fatalf("family summary count = %d, want 1", count)
	}
}

func TestRepositoryLoadArchiveDeleteResolveNumberedRotatedFamily(t *testing.T) {
	ctx := context.Background()
	repo := mustRepository(t, t.TempDir())
	base := writeRepositorySession(t, repo, "chat-numbered-family", 1000, "base prompt")
	rot1 := writeRepositorySession(t, repo, "chat-numbered-family.r0001", 2000, "rotated prompt one")
	rot2 := writeRepositorySession(t, repo, "chat-numbered-family.r0002", 3000, "rotated prompt two")

	loaded, err := repo.Load(ctx, persist.SessionRef{ID: "chat-numbered-family.r0001"})
	if err != nil {
		t.Fatalf("Load rotated ref: %v", err)
	}
	if loaded.Session.SessionID == "" {
		t.Fatal("loaded session should include a session id")
	}

	if err := repo.Archive(ctx, persist.SessionHandle{ID: "chat-numbered-family.r0001", URI: rot1}); err != nil {
		t.Fatalf("Archive rotated ref: %v", err)
	}
	for _, path := range []string{base, rot1, rot2} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s should be archived away, stat err=%v", path, err)
		}
	}

	base = writeRepositorySession(t, repo, "chat-numbered-family", 1000, "base prompt")
	rot1 = writeRepositorySession(t, repo, "chat-numbered-family.r0001", 2000, "rotated prompt one")
	rot2 = writeRepositorySession(t, repo, "chat-numbered-family.r0002", 3000, "rotated prompt two")
	if err := repo.Delete(ctx, persist.SessionHandle{ID: "chat-numbered-family", URI: base}); err != nil {
		t.Fatalf("Delete canonical ref: %v", err)
	}
	for _, path := range []string{base, rot1, rot2} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s should be deleted, stat err=%v", path, err)
		}
	}
}
```

Also add this helper near existing test helpers in the same file:

```go
func writeRepositorySession(t *testing.T, repo *Repository, id string, updatedAt uint64, prompt string) string {
	t.Helper()
	handle := repo.store.CreateHandle(id)
	sess := sessionpkg.New().WithWorkspaceRoot(repo.store.WorkspaceRoot()).WithPersistencePath(handle.Path)
	sess.SessionID = id
	sess.CreatedAtMS = updatedAt
	sess.UpdatedAtMS = updatedAt
	if err := sess.PushMessage(types.NewUserText(prompt)); err != nil {
		t.Fatalf("PushMessage(%s): %v", id, err)
	}
	if err := sess.SaveToPath(handle.Path); err != nil {
		t.Fatalf("SaveToPath(%s): %v", id, err)
	}
	return handle.Path
}
```

- [x] **Step 2: Run tests and verify failure**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session/persist/jsonl -run 'TestRepositoryListCoalescesNumberedRotatedFamily|TestRepositoryLoadArchiveDeleteResolveNumberedRotatedFamily' -count=1
```

Expected before implementation: duplicate list rows or mutation misses rotated files if family grouping is incomplete.

- [x] **Step 3: Implement family-aware list and mutations**

In `Repository.List`, coalesce `r.store.ListSessions()` output by `sessionIDFromPath(summary.ID)` before appending `persist.SessionSummary`. Keep the best physical summary by newest `ModifiedEpochMillis`, then `UpdatedAtMS`, then higher `MessageCount`. Ensure `item.ID` is canonical.

Use this helper in `repository.go`:

```go
func betterSessionSummary(candidate sessionpkg.SessionSummary, existing sessionpkg.SessionSummary) bool {
	if candidate.ModifiedEpochMillis != existing.ModifiedEpochMillis {
		return candidate.ModifiedEpochMillis > existing.ModifiedEpochMillis
	}
	if candidate.UpdatedAtMS != existing.UpdatedAtMS {
		return candidate.UpdatedAtMS > existing.UpdatedAtMS
	}
	return candidate.MessageCount > existing.MessageCount
}
```

Replace the direct `for _, summary := range summaries` loop with:

```go
byID := make(map[string]sessionpkg.SessionSummary, len(summaries))
for _, summary := range summaries {
	canonicalID := sessionIDFromPath(summary.ID)
	if canonicalID == "" {
		continue
	}
	summary.ID = canonicalID
	if existing, ok := byID[canonicalID]; !ok || betterSessionSummary(summary, existing) {
		byID[canonicalID] = summary
	}
}
coalesced := make([]sessionpkg.SessionSummary, 0, len(byID))
for _, summary := range byID {
	coalesced = append(coalesced, summary)
}
sort.SliceStable(coalesced, func(i, j int) bool {
	if coalesced[i].ModifiedEpochMillis != coalesced[j].ModifiedEpochMillis {
		return coalesced[i].ModifiedEpochMillis > coalesced[j].ModifiedEpochMillis
	}
	return coalesced[i].ID > coalesced[j].ID
})
```

Then build `persist.SessionSummary` from `coalesced`, using `summary.ID` as the canonical ID.

In `familyPaths`, keep the existing `matchingSessionFiles(id, path)` strategy, but make sure `id` is canonicalized through `sessionIDFromPath` before matching. The mutation methods should continue iterating every returned path.

- [x] **Step 4: Run focused repository tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session/persist/jsonl -run 'TestRepository.*NumberedRotatedFamily|TestSessionIDFromPathCanonicalizesRotatedFiles|TestMatchesSessionFileNameMatchesCanonicalFamily' -count=1
```

Expected: PASS.

- [x] **Step 5: Run full JSONL repository tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session/persist/jsonl -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit repository family behavior**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/session/persist/jsonl/repository.go go/internal/session/persist/jsonl/repository_test.go
git commit -m "fix(jsonl): group rotated chat session families"
```

---

### Task 3: WebUI canonical chat-history API

**Files:**
- Modify: `go/internal/webui/chat_history_store.go`
- Modify: `go/internal/webui/chat_history_handlers.go`
- Test: `go/internal/webui/chat_history_latest_test.go`
- Test: `go/internal/webui/chat_history_rotated_family_test.go`

- [x] **Step 1: Add failing WebUI canonicalization tests**

In `go/internal/webui/chat_history_latest_test.go`, extend `TestCanonicalChatHistoryIDStripsRotatedSuffixes` to include non-terminal cases:

```go
"chat.r0001.notes.jsonl":             "chat.r0001.notes",
"chat.rot-1778559248735.notes.jsonl": "chat.rot-1778559248735.notes",
"chat-a.rnotdigits.jsonl":            "chat-a.rnotdigits",
"chat-a.rot-notdigits.jsonl":         "chat-a.rot-notdigits",
```

Add this test to the same file:

```go
func TestCoalesceChatHistorySummariesReturnsOneCanonicalItem(t *testing.T) {
	summaries := []persist.SessionSummary{
		{ID: "chat-numbered-family", UpdatedAtMS: 1000, ModifiedEpochMillis: 1000, MessageCount: 1},
		{ID: "chat-numbered-family.r0001", UpdatedAtMS: 2000, ModifiedEpochMillis: 2000, MessageCount: 2},
		{ID: "chat-numbered-family.r0002", UpdatedAtMS: 3000, ModifiedEpochMillis: 3000, MessageCount: 3},
	}
	coalesced := coalesceChatHistorySummaries(summaries, "chat-numbered-family.r0002")
	if len(coalesced) != 1 {
		t.Fatalf("coalesced count = %d, want 1", len(coalesced))
	}
	if coalesced[0].ID != "chat-numbered-family" {
		t.Fatalf("coalesced ID = %q, want chat-numbered-family", coalesced[0].ID)
	}
	if !coalesced[0].Active {
		t.Fatal("coalesced summary should be active when active id is a rotated variant")
	}
}
```

- [x] **Step 2: Run WebUI unit tests and verify failure if incomplete**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'TestCanonicalChatHistoryIDStripsRotatedSuffixes|TestCoalesceChatHistorySummariesReturnsOneCanonicalItem' -count=1
```

Expected before implementation: failure when `.r<digits>` or coalescing is missing.

- [x] **Step 3: Implement canonical WebUI summary coalescing**

In `go/internal/webui/chat_history_store.go`, ensure `canonicalChatHistoryID` matches the repository helper and `coalesceChatHistorySummaries` sets `summary.ID = logicalID` before returning. Use this invariant inside `chatHistorySummaries`:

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
```

Keep `chatHistoryDTOFromSummary` and `chatHistoryDTOFromSession` returning `summary.ID`, which is now canonical.

- [x] **Step 4: Canonicalize mutation cache invalidation**

In `go/internal/webui/chat_history_handlers.go`, after resolving a handle for item mutation, invalidate using the canonical family ID:

```go
s.invalidateChatSummaryCache(workspaceRoot, canonicalChatHistoryID(handle.ID))
```

If the mutation is all-history archive/delete, keep broad invalidation:

```go
s.invalidateChatSummaryCache(workspaceRoot, "")
```

- [x] **Step 5: Add HTTP/API rotated family regression tests**

In `go/internal/webui/chat_history_rotated_family_test.go`, add a test that creates `chat-numbered-family.jsonl`, `chat-numbered-family.r0001.jsonl`, and `chat-numbered-family.r0002.jsonl`, calls `GET /api/chat-history`, and asserts one canonical item:

```go
func TestChatHistoryAPIListsNumberedRotatedFamilyOnce(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUITestRepository(t, workspace)
	writeWebUITestSession(t, repo, "chat-numbered-family", 1000, "base prompt")
	writeWebUITestSession(t, repo, "chat-numbered-family.r0001", 2000, "rotated prompt one")
	writeWebUITestSession(t, repo, "chat-numbered-family.r0002", 3000, "rotated prompt two")

	server := httptest.NewServer(NewHandler(Config{CWD: workspace, Submit: func(context.Context, string, tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		return tui.BubbleREPLSubmitResult{}, nil
	}}))
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/chat-history?cwd=" + url.QueryEscape(workspace))
	if err != nil {
		t.Fatalf("GET chat-history: %v", err)
	}
	defer resp.Body.Close()
	var body chatHistoryResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	var matches int
	for _, item := range body.History {
		if strings.HasPrefix(item.ChatID, "chat-numbered-family") {
			matches++
			if item.ChatID != "chat-numbered-family" {
				t.Fatalf("ChatID = %q, want canonical chat-numbered-family", item.ChatID)
			}
		}
	}
	if matches != 1 {
		t.Fatalf("numbered family matches = %d, want 1", matches)
	}
}
```

Use existing helper names if `chat_history_rotated_family_test.go` already defines equivalents; otherwise add helpers mirroring the repository helper from Task 2.

- [x] **Step 6: Run focused WebUI tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'ChatHistory|CanonicalChatHistoryID|CoalesceChatHistorySummaries' -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit WebUI API canonicalization**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/webui/chat_history_store.go go/internal/webui/chat_history_handlers.go go/internal/webui/chat_history_latest_test.go go/internal/webui/chat_history_rotated_family_test.go
git commit -m "fix(webui): expose canonical chat history ids"
```

---

### Task 4: WebUI load and mutation by rotated IDs

**Files:**
- Modify: `go/internal/webui/chat_history_store.go`
- Modify: `go/internal/webui/chat_history_handlers.go`
- Test: `go/internal/webui/chat_history_rotated_family_test.go`

- [x] **Step 1: Add failing tests for rotated load and archive**

Add tests that request a rotated ID and expect canonical behavior:

```go
func TestChatHistoryAPILoadsNumberedRotatedIDAsCanonicalConversation(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUITestRepository(t, workspace)
	writeWebUITestSession(t, repo, "chat-numbered-family", 1000, "base prompt")
	writeWebUITestSession(t, repo, "chat-numbered-family.r0001", 2000, "rotated prompt one")

	server := httptest.NewServer(NewHandler(Config{CWD: workspace, Submit: func(context.Context, string, tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		return tui.BubbleREPLSubmitResult{}, nil
	}}))
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/chat-history/" + url.PathEscape("chat-numbered-family.r0001") + "?cwd=" + url.QueryEscape(workspace))
	if err != nil {
		t.Fatalf("GET rotated chat: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body chatConversationResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.ChatID != "chat-numbered-family" {
		t.Fatalf("ChatID = %q, want canonical chat-numbered-family", body.ChatID)
	}
}

func TestChatHistoryAPIArchivesNumberedRotatedFamilyByRotatedID(t *testing.T) {
	workspace := t.TempDir()
	repo := mustWebUITestRepository(t, workspace)
	base := writeWebUITestSession(t, repo, "chat-numbered-family", 1000, "base prompt")
	rot1 := writeWebUITestSession(t, repo, "chat-numbered-family.r0001", 2000, "rotated prompt one")
	rot2 := writeWebUITestSession(t, repo, "chat-numbered-family.r0002", 3000, "rotated prompt two")

	server := httptest.NewServer(NewHandler(Config{CWD: workspace, Submit: func(context.Context, string, tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		return tui.BubbleREPLSubmitResult{}, nil
	}}))
	defer server.Close()

	req, err := http.NewRequest(http.MethodPost, server.URL+"/api/chat-history/"+url.PathEscape("chat-numbered-family.r0001")+"?cwd="+url.QueryEscape(workspace)+"&action=archive", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST archive rotated chat: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	for _, path := range []string{base, rot1, rot2} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s should be archived away, stat err=%v", path, err)
		}
	}
}
```

- [x] **Step 2: Run tests and verify failure if incomplete**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'TestChatHistoryAPI(LoadsNumberedRotatedIDAsCanonicalConversation|ArchivesNumberedRotatedFamilyByRotatedID)' -count=1
```

Expected before implementation: 404, rotated `chatId`, or missed family files if load/mutation resolution is incomplete.

- [x] **Step 3: Implement canonical load resolution**

In `loadChatHistoryConversation`, canonicalize the request ID and compare against canonical summary IDs:

```go
logicalID := canonicalChatHistoryID(chatID)
if logicalID == "" {
	return chatConversationResponse{}, false, nil
}
...
for i := range sessions {
	if canonicalChatHistoryID(sessions[i].ID) == logicalID {
		sessions[i].ID = logicalID
		summary = &sessions[i]
		break
	}
}
```

Load by `summary.ID`, and set response `ChatID: summary.ID`.

- [x] **Step 4: Implement canonical mutation resolution**

In `handleChatHistoryItem`, keep accepting the raw path ID, but ensure `resolveChatHistoryHandle` can match either canonical or rotated IDs by comparing canonical forms. If `resolveChatHistoryHandle` loops through summaries, it should use:

```go
requested := canonicalChatHistoryID(chatID)
if canonicalChatHistoryID(summary.ID) == requested {
	return persist.SessionHandle{ID: requested, WorkspaceRoot: workspaceRoot, Backend: summary.Backend}, true, nil
}
```

If it loads a repository handle, preserve the URI from the loaded session when available so `Repository.Archive` can discover sibling files from that directory.

- [x] **Step 5: Run focused WebUI tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'ChatHistory|CanonicalChatHistoryID' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit WebUI rotated ID load/mutation support**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/webui/chat_history_store.go go/internal/webui/chat_history_handlers.go go/internal/webui/chat_history_rotated_family_test.go
git commit -m "fix(webui): resolve rotated chat history ids"
```

---

### Task 5: Flutter canonical ID helper and model/store dedupe

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Add failing Dart canonicalization tests**

Append to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('canonicalChatHistoryId strips terminal rotation suffixes', () {
  final cases = <String, String>{
    'chat-a.jsonl': 'chat-a',
    'chat-a.json': 'chat-a',
    'chat-a.rot-1778559248735.jsonl': 'chat-a',
    'chat-a.rot-1778559248735': 'chat-a',
    'chat-a.r0001.jsonl': 'chat-a',
    'chat-a.r0001': 'chat-a',
    'chat-a.r12.jsonl': 'chat-a',
    ' chat-a.r12.jsonl ': 'chat-a',
    'chat.r0001.notes.jsonl': 'chat.r0001.notes',
    'chat.rot-1778559248735.notes.jsonl': 'chat.rot-1778559248735.notes',
    'chat-a.rnotdigits.jsonl': 'chat-a.rnotdigits',
  };
  for (final entry in cases.entries) {
    expect(canonicalChatHistoryId(entry.key), entry.value, reason: entry.key);
  }
});

test('mergeProjectChatHistory dedupes rotated ids by canonical id', () {
  final saved = [
    ProjectChatHistoryItem(chatId: 'chat-a', title: 'Base', createdAt: DateTime.fromMillisecondsSinceEpoch(1000), updatedAt: DateTime.fromMillisecondsSinceEpoch(1000)),
    ProjectChatHistoryItem(chatId: 'chat-a.r0001', title: 'Rotated one', createdAt: DateTime.fromMillisecondsSinceEpoch(1000), updatedAt: DateTime.fromMillisecondsSinceEpoch(2000)),
    ProjectChatHistoryItem(chatId: 'chat-a.rot-1778559248735', title: 'Rotated old', createdAt: DateTime.fromMillisecondsSinceEpoch(1000), updatedAt: DateTime.fromMillisecondsSinceEpoch(1500)),
  ];
  final merged = mergeProjectChatHistory(local: const [], saved: saved, archivedIds: const {});
  expect(merged.map((item) => item.chatId), ['chat-a']);
  expect(merged.single.title, 'Rotated one');
});

test('filterArchivedChatHistory matches rotated ids by canonical id', () {
  final history = [
    ProjectChatHistoryItem(chatId: 'chat-a.r0001', title: 'Rotated', createdAt: DateTime.fromMillisecondsSinceEpoch(1000)),
    ProjectChatHistoryItem(chatId: 'chat-b', title: 'Other', createdAt: DateTime.fromMillisecondsSinceEpoch(1000)),
  ];
  final visible = filterArchivedChatHistory(history, {'chat-a'});
  expect(visible.map((item) => item.chatId), ['chat-b']);
});
```

If the constructor requires more fields in the current code, pass the existing defaultable fields exactly as defined in `ProjectChatHistoryItem`.

- [x] **Step 2: Run Flutter model tests and verify failure if incomplete**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'canonicalChatHistoryId strips terminal rotation suffixes'
flutter test test/runtime_models_test.dart --plain-name 'mergeProjectChatHistory dedupes rotated ids by canonical id'
flutter test test/runtime_models_test.dart --plain-name 'filterArchivedChatHistory matches rotated ids by canonical id'
```

Expected before implementation: undefined helper or duplicate/archived filtering failures.

- [x] **Step 3: Add Dart canonical helper**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart`, add this top-level helper near `previewText`:

```dart
String canonicalChatHistoryId(String value) {
  var id = value.trim();
  for (final extension in const ['.jsonl', '.json']) {
    if (id.endsWith(extension)) {
      id = id.substring(0, id.length - extension.length);
      break;
    }
  }
  for (final marker in const ['.rot-', '.r']) {
    final index = id.lastIndexOf(marker);
    if (index > 0 && index + marker.length < id.length) {
      final suffix = id.substring(index + marker.length);
      if (RegExp(r'^\d+$').hasMatch(suffix)) {
        id = id.substring(0, index);
        break;
      }
    }
  }
  return id.trim();
}
```

- [x] **Step 4: Canonicalize `ProjectChatHistoryItem` IDs and merge keys**

In `ProjectChatHistoryItem.fromJson`, `ProjectChatHistoryItem.fromSummary`, and `ProjectChatHistoryItem.fromChat`, set `chatId` to `canonicalChatHistoryId(rawId)`.

In `mergeProjectChatHistory`, use canonical keys:

```dart
final byId = <String, ProjectChatHistoryItem>{};
void add(ProjectChatHistoryItem item) {
  final canonical = canonicalChatHistoryId(item.chatId);
  if (canonical.isEmpty || archivedCanonicalIds.contains(canonical)) {
    return;
  }
  final normalized = item.copyWith(chatId: canonical);
  final existing = byId[canonical];
  if (existing == null || normalized.updatedAt.isAfter(existing.updatedAt)) {
    byId[canonical] = normalized;
  }
}
```

If `ProjectChatHistoryItem` lacks `copyWith`, add:

```dart
ProjectChatHistoryItem copyWith({
  String? chatId,
  String? title,
  String? preview,
  DateTime? createdAt,
  DateTime? updatedAt,
  int? turnCount,
  int? messageCount,
  int? userCount,
  int? assistantCount,
  bool? active,
  bool? running,
  String? status,
}) {
  return ProjectChatHistoryItem(
    chatId: chatId ?? this.chatId,
    title: title ?? this.title,
    preview: preview ?? this.preview,
    createdAt: createdAt ?? this.createdAt,
    updatedAt: updatedAt ?? this.updatedAt,
    turnCount: turnCount ?? this.turnCount,
    messageCount: messageCount ?? this.messageCount,
    userCount: userCount ?? this.userCount,
    assistantCount: assistantCount ?? this.assistantCount,
    active: active ?? this.active,
    running: running ?? this.running,
    status: status ?? this.status,
  );
}
```

- [x] **Step 5: Canonicalize archived filtering**

Update `filterArchivedChatHistory` to canonicalize both sides:

```dart
final archivedCanonicalIds = archivedIds
    .map(canonicalChatHistoryId)
    .where((id) => id.isNotEmpty)
    .toSet();
return history
    .where((item) => !archivedCanonicalIds.contains(canonicalChatHistoryId(item.chatId)))
    .map((item) => item.copyWith(chatId: canonicalChatHistoryId(item.chatId)))
    .toList();
```

- [x] **Step 6: Run Flutter model tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'canonicalChatHistoryId strips terminal rotation suffixes'
flutter test test/runtime_models_test.dart --plain-name 'mergeProjectChatHistory dedupes rotated ids by canonical id'
flutter test test/runtime_models_test.dart --plain-name 'filterArchivedChatHistory matches rotated ids by canonical id'
```

Expected: PASS.

- [ ] **Step 7: Commit Flutter model/store canonicalization**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "fix(flutter): canonicalize chat history ids"
```

---

### Task 6: Flutter sidebar state uses canonical IDs

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart` or `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Add failing state helper tests**

Add these model-level tests to `runtime_models_test.dart` if widget setup is too expensive:

```dart
test('projectArchiveNextActiveChatId compares canonical rotated ids', () {
  final next = projectArchiveNextActiveChatId(
    archivedChatId: 'chat-a.r0001',
    activeChatBeforeArchive: 'chat-a',
    activeChatStillExists: false,
  );
  expect(next, isNull);
});

test('ConversationStore detail lookup works with canonical rotated id', () {
  final store = ConversationStore();
  final chat = ChatConversation(
    id: 'chat-a',
    title: 'Canonical chat',
    workspacePath: '/tmp/project',
  )..messages.add(ChatMessage.user('hello'));
  final detail = ConversationDetail(chat: chat, hydratedThroughSeq: 0);
  store.cacheHydratedDetail(detail);
  expect(store.detailFor('chat-a.r0001')?.chat.id, 'chat-a');
});
```

Adjust the `ConversationDetail` constructor arguments to match the exact class definition in `runtime_models_chat.dart`.

- [x] **Step 2: Run tests and verify failure if incomplete**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'projectArchiveNextActiveChatId compares canonical rotated ids'
flutter test test/runtime_models_test.dart --plain-name 'ConversationStore detail lookup works with canonical rotated id'
```

Expected before implementation: active archive comparison or detail lookup misses rotated variants.

- [x] **Step 3: Canonicalize local chat lookup and hydration keys**

In `taste_code_home_chat_history.dart`, use `canonicalChatHistoryId` at the start of methods that take `chatId` from history/API:

```dart
final chatId = canonicalChatHistoryId(item.chatId);
```

Apply to:

- `_openProjectHistory`
- `_openStandaloneChat`
- `_ensureHistoryPlaceholder`
- `_hydrateProjectChat`
- `_archiveProjectChatHistory`
- `_finishProjectChatHistoryArchive`
- `_removeLocalChatHistoryById`
- `_markChatHistoryArchived`

Update `_chatById` and `_chatByIdAnyScope` comparisons:

```dart
final target = canonicalChatHistoryId(id);
...
if (canonicalChatHistoryId(chat.id) == target && _chatBelongsToActiveWorkspace(chat)) {
  return chat;
}
```

- [x] **Step 4: Canonicalize `ConversationStore` keys**

In `runtime_models_chat.dart`, update `ConversationStore` methods that take chat IDs:

```dart
ChatConversation? chatFor(String id) => _details[canonicalChatHistoryId(id)]?.chat;
ConversationDetail? detailFor(String id) => _details[canonicalChatHistoryId(id)];
void remove(String id) {
  final canonical = canonicalChatHistoryId(id);
  _details.remove(canonical);
  _summaries.remove(canonical);
  if (canonicalChatHistoryId(activeChatId) == canonical) {
    activeChatId = '';
  }
}
```

When storing summaries/details, use canonical keys:

```dart
final canonical = canonicalChatHistoryId(summary.chatId);
_summaries[canonical] = summary.copyWith(chatId: canonical);
```

- [x] **Step 5: Canonicalize archive next-active helper**

Update `projectArchiveNextActiveChatId` to compare canonical IDs:

```dart
final archived = canonicalChatHistoryId(archivedChatId);
final activeBefore = canonicalChatHistoryId(activeChatBeforeArchive);
if (activeBefore.isEmpty || archived == activeBefore) {
  return null;
}
return activeChatStillExists ? activeBefore : null;
```

- [x] **Step 6: Run focused Flutter state tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'projectArchiveNextActiveChatId compares canonical rotated ids'
flutter test test/runtime_models_test.dart --plain-name 'ConversationStore detail lookup works with canonical rotated id'
```

Expected: PASS.

- [ ] **Step 7: Commit Flutter sidebar state canonicalization**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "fix(flutter): track chat history state by canonical id"
```

---

### Task 7: End-to-end verification and cleanup

**Files:**
- Potentially modify any files from Tasks 1-6 only if verification exposes failures.

- [x] **Step 1: Run backend chat-history tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'ChatHistory|CanonicalChatHistoryID|CoalesceChatHistorySummaries' -count=1
```

Expected: PASS.

- [x] **Step 2: Run JSONL repository tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session/persist/jsonl -count=1
```

Expected: PASS.

- [x] **Step 3: Run broader Go persistence/webui tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session/persist/... ./internal/webui -count=1
```

Expected: PASS.

- [x] **Step 4: Run focused Flutter tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [x] **Step 5: Run broader Flutter tests if time permits**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: PASS. If unrelated pre-existing failures occur, record the failing test names and rerun the focused tests from Step 4 to confirm this feature is covered.

- [x] **Step 6: Inspect changed files**

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
git diff --stat
git diff -- go/internal/session/persist/jsonl/repository.go go/internal/webui/chat_history_store.go go/internal/webui/chat_history_handlers.go clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
```

Expected: only files from this plan changed; diffs show canonical IDs for rotated families and no unrelated refactors.

- [ ] **Step 7: Final commit if verification required fixes**

If Step 1-6 required additional fixes after prior task commits:

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/session/persist/jsonl/repository.go go/internal/session/persist/jsonl/repository_test.go go/internal/webui/chat_history_store.go go/internal/webui/chat_history_handlers.go go/internal/webui/chat_history_latest_test.go go/internal/webui/chat_history_rotated_family_test.go clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "test: verify chat history rotation canonicalization"
```

Expected: commit succeeds, or Git reports nothing to commit because all task commits already included the fixes.

---

## Self-Review

**Spec coverage:**
- Canonical ID rules: Tasks 1, 3, and 5.
- JSONL repository family grouping: Tasks 1 and 2.
- WebUI API one canonical item and canonical DTO `chatId`: Task 3.
- Load/archive/delete compatibility for canonical and rotated IDs: Tasks 2 and 4.
- Cache invalidation by canonical family/broad invalidation: Task 3.
- Flutter defensive canonicalization, dedupe, archived tracking, active matching, hydration/store keys: Tasks 5 and 6.
- Verification commands: Task 7.

**Placeholder scan:** No `TBD`, `TODO`, or unspecified implementation steps remain. Each task includes exact files, code snippets, commands, and expected outcomes.

**Type consistency:** Go helpers use `sessionIDFromPath`, `matchesSessionFileName`, `canonicalChatHistoryID`, `coalesceChatHistorySummaries`, and existing `persist.SessionSummary`/`persist.SessionHandle` types. Dart helpers use `canonicalChatHistoryId`, `ProjectChatHistoryItem`, `ConversationStore`, and existing chat-history merge/filter helpers.
