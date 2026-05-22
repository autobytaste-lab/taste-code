package jsonl

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestRepositoryCreateAppendSnapshotAndLoad verifies the behavior covered by repository create
// append snapshot and load.
func TestRepositoryCreateAppendSnapshotAndLoad(t *testing.T) {
	ctx := context.Background()
	repo := mustRepository(t, t.TempDir())

	created, err := repo.Create(ctx, persist.CreateSessionRequest{Title: "Initial title", Model: "test-model"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Handle.Backend != persist.BackendJSONL {
		t.Fatalf("backend = %q, want %q", created.Handle.Backend, persist.BackendJSONL)
	}
	if created.Handle.ID == "" || created.Handle.URI == "" {
		t.Fatalf("handle should include ID and URI: %#v", created.Handle)
	}
	if _, err := os.Stat(created.Handle.URI); err != nil {
		t.Fatalf("created session file missing: %v", err)
	}

	if err := repo.AppendMessage(ctx, created.Handle, types.NewUserText("hello from append")); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if err := repo.AppendPrompt(ctx, created.Handle, sessionpkg.SessionPromptEntry{TimestampMS: 42, Text: "hello prompt"}); err != nil {
		t.Fatalf("AppendPrompt: %v", err)
	}

	loaded, err := repo.Load(ctx, persist.SessionRef{ID: created.Handle.ID})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := len(loaded.Session.Messages); got != 1 {
		t.Fatalf("message count after append = %d, want 1", got)
	}
	if got := loaded.Session.Messages[0].TextContent(); got != "hello from append" {
		t.Fatalf("message text = %q", got)
	}
	if got := len(loaded.Session.PromptHistory); got != 1 {
		t.Fatalf("prompt history count = %d, want 1", got)
	}
	if loaded.Session.PromptHistory[0].TimestampMS != 42 {
		t.Fatalf("prompt timestamp = %d, want 42", loaded.Session.PromptHistory[0].TimestampMS)
	}

	loaded.Session.Title = "Renamed"
	loaded.Session.Messages = append(loaded.Session.Messages, types.NewAssistant([]types.ContentBlock{types.NewTextBlock("assistant reply")}))
	if err := repo.SaveSnapshot(ctx, loaded.Handle, loaded.Session); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}

	reloaded, err := repo.Load(ctx, persist.SessionRef{ID: created.Handle.ID})
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Session.Title != "Renamed" {
		t.Fatalf("title = %q, want Renamed", reloaded.Session.Title)
	}
	if got := len(reloaded.Session.Messages); got != 2 {
		t.Fatalf("message count after snapshot = %d, want 2", got)
	}
}

// TestRepositoryListIsWorkspaceScoped verifies the behavior covered by repository list is
// workspace scoped.
func TestRepositoryListIsWorkspaceScoped(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	workspaceA := filepath.Join(t.TempDir(), "repo-a")
	workspaceB := filepath.Join(t.TempDir(), "repo-b")
	if err := os.MkdirAll(workspaceA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workspaceB, 0o755); err != nil {
		t.Fatal(err)
	}
	repoA := mustRepositoryFromDataDir(t, dataDir, workspaceA)
	repoB := mustRepositoryFromDataDir(t, dataDir, workspaceB)

	sessionA, err := repoA.Create(ctx, persist.CreateSessionRequest{Title: "A"})
	if err != nil {
		t.Fatalf("Create A: %v", err)
	}
	if _, err := repoB.Create(ctx, persist.CreateSessionRequest{Title: "B"}); err != nil {
		t.Fatalf("Create B: %v", err)
	}

	summaries, err := repoA.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: workspaceA, ActiveSessionID: sessionA.Handle.ID})
	if err != nil {
		t.Fatalf("List A: %v", err)
	}
	if len(summaries) != 1 {
		t.Fatalf("repo A summaries = %d, want 1: %#v", len(summaries), summaries)
	}
	if summaries[0].ID != sessionA.Handle.ID || !summaries[0].Active || summaries[0].Status != "active" {
		t.Fatalf("unexpected summary: %#v", summaries[0])
	}

	foreign, err := repoA.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: workspaceB})
	if err != nil {
		t.Fatalf("List foreign: %v", err)
	}
	if len(foreign) != 0 {
		t.Fatalf("foreign workspace summaries = %d, want 0", len(foreign))
	}
}

// TestRepositoryListAndLoadMergeRotatedFamily verifies the behavior covered by repository list
// and load merge rotated family.
func TestRepositoryListAndLoadMergeRotatedFamily(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	repo := mustRepository(t, workspace)

	base := sessionpkg.New().WithWorkspaceRoot(workspace)
	handle := repo.store.CreateHandle(base.SessionID)

	rotated := sessionpkg.New().WithWorkspaceRoot(workspace)
	rotated.SessionID = base.SessionID
	rotated.CreatedAtMS = base.CreatedAtMS
	rotated.UpdatedAtMS = base.UpdatedAtMS + 1
	rotated.Messages = []types.ConversationMessage{types.NewUserText("message from rotated")}
	rotatedPath := rotatedFixturePath(handle, 1778559248735)
	saveSessionFixture(t, rotated, rotatedPath)

	active := sessionpkg.New().WithWorkspaceRoot(workspace)
	active.SessionID = base.SessionID
	active.CreatedAtMS = base.CreatedAtMS
	active.UpdatedAtMS = base.UpdatedAtMS + 2
	active.Messages = []types.ConversationMessage{types.NewUserText("message from active")}
	saveSessionFixture(t, active, handle.Path)

	summaries, err := repo.List(ctx, persist.ListSessionsQuery{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(summaries) != 1 {
		t.Fatalf("summaries = %d, want 1: %#v", len(summaries), summaries)
	}
	if summaries[0].ID != base.SessionID {
		t.Fatalf("summary ID = %q, want %q", summaries[0].ID, base.SessionID)
	}
	if summaries[0].MessageCount != 2 {
		t.Fatalf("summary message count = %d, want 2", summaries[0].MessageCount)
	}

	loaded, err := repo.Load(ctx, persist.SessionRef{ID: base.SessionID})
	if err != nil {
		t.Fatalf("Load logical: %v", err)
	}
	got := messageTexts(loaded.Session.Messages)
	want := []string{"message from rotated", "message from active"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("merged messages = %v, want %v", got, want)
	}

	explicit, err := repo.Load(ctx, persist.SessionRef{URI: rotatedPath, AllowExplicitURI: true})
	if err != nil {
		t.Fatalf("Load explicit rotated URI: %v", err)
	}
	if got := messageTexts(explicit.Session.Messages); fmt.Sprint(got) != fmt.Sprint([]string{"message from rotated"}) {
		t.Fatalf("explicit rotated load = %v", got)
	}
}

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

// TestRepositoryForkArchiveDeleteAndPrune verifies the behavior covered by repository fork
// archive delete and prune.
func TestRepositoryForkArchiveDeleteAndPrune(t *testing.T) {
	ctx := context.Background()
	repo := mustRepository(t, t.TempDir())

	created, err := repo.Create(ctx, persist.CreateSessionRequest{SessionID: "keep-me", Title: "Keep"})
	if err != nil {
		t.Fatalf("Create keep: %v", err)
	}
	if err := repo.AppendMessage(ctx, created.Handle, types.NewUserText("base message")); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	forked, err := repo.Fork(ctx, created.Handle, persist.ForkSessionRequest{BranchName: "branch-a"})
	if err != nil {
		t.Fatalf("Fork: %v", err)
	}
	if forked.Session.ForkInfo == nil || forked.Session.ForkInfo.ParentSessionID != created.Handle.ID {
		t.Fatalf("fork info = %#v, want parent %q", forked.Session.ForkInfo, created.Handle.ID)
	}
	if forked.Session.ForkInfo.BranchName == nil || *forked.Session.ForkInfo.BranchName != "branch-a" {
		t.Fatalf("branch name = %#v, want branch-a", forked.Session.ForkInfo.BranchName)
	}

	archiveMe, err := repo.Create(ctx, persist.CreateSessionRequest{SessionID: "archive-me"})
	if err != nil {
		t.Fatalf("Create archive: %v", err)
	}
	if err := repo.Archive(ctx, archiveMe.Handle); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if _, err := repo.Load(ctx, persist.SessionRef{ID: archiveMe.Handle.ID}); err == nil {
		t.Fatalf("archived session still loads")
	}

	deleteMe, err := repo.Create(ctx, persist.CreateSessionRequest{SessionID: "delete-me"})
	if err != nil {
		t.Fatalf("Create delete: %v", err)
	}
	if err := repo.Delete(ctx, deleteMe.Handle); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(deleteMe.Handle.URI); !os.IsNotExist(err) {
		t.Fatalf("deleted file stat error = %v, want not exist", err)
	}

	for i := 0; i < 2; i++ {
		extra, err := repo.Create(ctx, persist.CreateSessionRequest{SessionID: fmt.Sprintf("extra-%d", i)})
		if err != nil {
			t.Fatalf("Create extra %d: %v", i, err)
		}
		extra.Session.UpdatedAtMS = uint64(100 + i)
		if err := repo.SaveSnapshot(ctx, extra.Handle, extra.Session); err != nil {
			t.Fatalf("Save extra %d: %v", i, err)
		}
	}
	if err := repo.Prune(ctx, persist.PruneSessionsQuery{Limit: 1, KeepSessionIDs: []string{created.Handle.ID}}); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	afterPrune, err := repo.List(ctx, persist.ListSessionsQuery{})
	if err != nil {
		t.Fatalf("List after prune: %v", err)
	}
	if len(afterPrune) != 1 || afterPrune[0].ID != created.Handle.ID {
		t.Fatalf("after prune = %#v, want only %q", afterPrune, created.Handle.ID)
	}
}

// mustRepository implements the must repository operation.
func mustRepository(t *testing.T, workspace string) *Repository {
	t.Helper()
	repo, err := FromCwd(workspace)
	if err != nil {
		t.Fatalf("FromCwd: %v", err)
	}
	return repo
}

// mustRepositoryFromDataDir implements the must repository from data dir operation.
func mustRepositoryFromDataDir(t *testing.T, dataDir string, workspace string) *Repository {
	t.Helper()
	repo, err := FromDataDir(dataDir, workspace)
	if err != nil {
		t.Fatalf("FromDataDir: %v", err)
	}
	return repo
}

// rotatedFixturePath implements the rotated fixture path operation.
func rotatedFixturePath(handle sessionpkg.SessionHandle, timestamp uint64) string {
	ext := filepath.Ext(handle.Path)
	base := strings.TrimSuffix(handle.Path, ext)
	return fmt.Sprintf("%s.rot-%d.jsonl", base, timestamp)
}

// saveSessionFixture implements the save session fixture operation.
func saveSessionFixture(t *testing.T, sess *sessionpkg.Session, path string) {
	t.Helper()
	previousPath := sess.PersistencePath()
	sess.WithPersistencePath(path)
	if err := sess.SaveToPath(path); err != nil {
		t.Fatalf("SaveToPath(%s): %v", path, err)
	}
	sess.WithPersistencePath(previousPath)
}

// messageTexts implements the message texts operation.
func messageTexts(messages []types.ConversationMessage) []string {
	out := make([]string, 0, len(messages))
	for _, msg := range messages {
		out = append(out, msg.TextContent())
	}
	return out
}
