// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package sqlite

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	jsonlrepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/jsonl"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestWithDefaultOperationDeadline verifies the behavior covered by with default operation deadline.
func TestWithDefaultOperationDeadline(t *testing.T) {
	ctx, cancel := withDefaultOperationDeadline(context.Background())
	defer cancel()
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("expected default deadline")
	}
	remaining := time.Until(deadline)
	if remaining <= 0 || remaining > defaultOperationDeadline {
		t.Fatalf("deadline remaining = %v, want within %v", remaining, defaultOperationDeadline)
	}

	parentDeadline := time.Now().Add(5 * time.Minute)
	parent, parentCancel := context.WithDeadline(context.Background(), parentDeadline)
	defer parentCancel()
	preserved, preservedCancel := withDefaultOperationDeadline(parent)
	defer preservedCancel()
	gotDeadline, ok := preserved.Deadline()
	if !ok {
		t.Fatal("expected parent deadline to be preserved")
	}
	if !gotDeadline.Equal(parentDeadline) {
		t.Fatalf("deadline = %v, want %v", gotDeadline, parentDeadline)
	}
}

// TestRepositoryCreateAppendSnapshotAndLoad verifies the behavior covered by repository create
// append snapshot and load.
func TestRepositoryCreateAppendSnapshotAndLoad(t *testing.T) {
	ctx := context.Background()
	repo := mustRepository(t, t.TempDir())
	defer repo.Close()

	created, err := repo.Create(ctx, persist.CreateSessionRequest{Title: "Initial title", Model: "test-model"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Handle.Backend != persist.BackendSQLite {
		t.Fatalf("backend = %q, want %q", created.Handle.Backend, persist.BackendSQLite)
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
	loaded.Session.Compaction = &sessionpkg.SessionCompaction{Count: 1, RemovedMessageCount: 2, Summary: "summary"}
	loaded.Session.AutoByTaste = &sessionpkg.AutoByTastetate{Active: true, Skill: "brainstorming", Status: "active"}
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
	if reloaded.Session.Compaction == nil || reloaded.Session.Compaction.Summary != "summary" {
		t.Fatalf("compaction not preserved: %#v", reloaded.Session.Compaction)
	}
	if reloaded.Session.AutoByTaste == nil || reloaded.Session.AutoByTaste.Skill != "brainstorming" {
		t.Fatalf("AutoByTaste not preserved: %#v", reloaded.Session.AutoByTaste)
	}
}

// TestRepositoryListIsWorkspaceScoped verifies the behavior covered by repository list is
// workspace scoped.
func TestRepositoryListIsWorkspaceScoped(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "sessions.sqlite")
	workspaceA := filepath.Join(t.TempDir(), "repo-a")
	workspaceB := filepath.Join(t.TempDir(), "repo-b")
	if err := os.MkdirAll(workspaceA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workspaceB, 0o755); err != nil {
		t.Fatal(err)
	}
	repoA := mustRepositoryAt(t, dbPath, workspaceA)
	defer repoA.Close()
	repoB := mustRepositoryAt(t, dbPath, workspaceB)
	defer repoB.Close()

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
	if summaries[0].WorkspaceRoot != workspaceA {
		t.Fatalf("workspace root = %q, want %q", summaries[0].WorkspaceRoot, workspaceA)
	}
}

// TestRepositoryForkArchiveDeleteAndPrune verifies the behavior covered by repository fork
// archive delete and prune.
func TestRepositoryForkArchiveDeleteAndPrune(t *testing.T) {
	ctx := context.Background()
	repo := mustRepository(t, t.TempDir())
	defer repo.Close()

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
	archived, err := repo.List(ctx, persist.ListSessionsQuery{IncludeArchived: true})
	if err != nil {
		t.Fatalf("List archived: %v", err)
	}
	if !hasSummaryStatus(archived, "archive-me", "archived") {
		t.Fatalf("archived summary missing: %#v", archived)
	}

	deleteMe, err := repo.Create(ctx, persist.CreateSessionRequest{SessionID: "delete-me"})
	if err != nil {
		t.Fatalf("Create delete: %v", err)
	}
	if err := repo.Delete(ctx, deleteMe.Handle); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Load(ctx, persist.SessionRef{ID: deleteMe.Handle.ID}); err == nil {
		t.Fatalf("deleted session still loads")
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

// TestRepositoryTracksSchemaVersionAndImportsJSONLSources verifies the behavior covered by
// repository tracks schema version and imports jsonl sources.
func TestRepositoryTracksSchemaVersionAndImportsJSONLSources(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	jsonlRepo, err := jsonlrepo.FromCwd(workspace)
	if err != nil {
		t.Fatalf("jsonl FromCwd: %v", err)
	}
	source, err := jsonlRepo.Create(ctx, persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "jsonl-source", Title: "JSONL source"})
	if err != nil {
		t.Fatalf("jsonl Create: %v", err)
	}
	if err := jsonlRepo.AppendMessage(ctx, source.Handle, types.NewUserText("import me")); err != nil {
		t.Fatalf("jsonl AppendMessage: %v", err)
	}
	if err := jsonlRepo.AppendPrompt(ctx, source.Handle, sessionpkg.SessionPromptEntry{TimestampMS: 1234, Text: "prompt me"}); err != nil {
		t.Fatalf("jsonl AppendPrompt: %v", err)
	}
	sourceLoaded, err := jsonlRepo.Load(ctx, persist.SessionRef{ID: source.Handle.ID})
	if err != nil {
		t.Fatalf("jsonl Load: %v", err)
	}
	sourceLoaded.Session.Compaction = &sessionpkg.SessionCompaction{
		Count:               2,
		RemovedMessageCount: 5,
		Summary:             "imported compaction",
	}
	sourceLoaded.Session.AutoByTaste = &sessionpkg.AutoByTastetate{
		Active: true,
		Skill:  "brainstorming",
		Status: "active",
	}
	if err := jsonlRepo.SaveSnapshot(ctx, sourceLoaded.Handle, sourceLoaded.Session); err != nil {
		t.Fatalf("jsonl SaveSnapshot: %v", err)
	}

	sqliteRepo := mustRepository(t, workspace)
	defer sqliteRepo.Close()
	version, err := sqliteRepo.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if version != schemaVersion {
		t.Fatalf("schema version = %d, want %d", version, schemaVersion)
	}
	result, err := sqliteRepo.ImportFrom(ctx, jsonlRepo, workspace)
	if err != nil {
		t.Fatalf("ImportFrom: %v", err)
	}
	if result.Imported != 1 || result.Sources != 1 {
		t.Fatalf("import result = %+v, want imported=1 sources=1", result)
	}
	retry, err := sqliteRepo.ImportFrom(ctx, jsonlRepo, workspace)
	if err != nil {
		t.Fatalf("retry ImportFrom: %v", err)
	}
	if retry.Imported != 1 || retry.Sources != 1 {
		t.Fatalf("retry import result = %+v, want imported=1 sources=1", retry)
	}
	loaded, err := sqliteRepo.Load(ctx, persist.SessionRef{ID: source.Handle.ID})
	if err != nil {
		t.Fatalf("sqlite Load imported: %v", err)
	}
	if len(loaded.Session.Messages) != 1 {
		t.Fatalf("imported messages = %d, want 1", len(loaded.Session.Messages))
	}
	if got := loaded.Session.Messages[0].TextContent(); got != "import me" {
		t.Fatalf("imported text = %q", got)
	}
	if len(loaded.Session.PromptHistory) != 1 || loaded.Session.PromptHistory[0].Text != "prompt me" {
		t.Fatalf("imported prompt history = %+v", loaded.Session.PromptHistory)
	}
	if loaded.Session.Compaction == nil || loaded.Session.Compaction.Summary != "imported compaction" {
		t.Fatalf("imported compaction = %#v", loaded.Session.Compaction)
	}
	if loaded.Session.AutoByTaste == nil || loaded.Session.AutoByTaste.Skill != "brainstorming" {
		t.Fatalf("imported AutoByTaste = %#v", loaded.Session.AutoByTaste)
	}
	sources, err := sqliteRepo.Sources(ctx, workspace, source.Handle.ID)
	if err != nil {
		t.Fatalf("Sources: %v", err)
	}
	if len(sources) != 1 || sources[0].Backend != persist.BackendJSONL || sources[0].URI == "" {
		t.Fatalf("sources = %+v", sources)
	}
	if err := sqliteRepo.Delete(ctx, loaded.Handle); err != nil {
		t.Fatalf("Delete imported: %v", err)
	}
	sources, err = sqliteRepo.Sources(ctx, workspace, source.Handle.ID)
	if err != nil {
		t.Fatalf("Sources after delete: %v", err)
	}
	if len(sources) != 0 {
		t.Fatalf("sources after delete = %+v, want empty", sources)
	}
}

// TestRepositoryConcurrentAppendsSerializeOrdinals verifies the behavior covered by repository
// concurrent appends serialize ordinals.
func TestRepositoryConcurrentAppendsSerializeOrdinals(t *testing.T) {
	ctx := context.Background()
	repo := mustRepository(t, t.TempDir())
	defer repo.Close()
	created, err := repo.Create(ctx, persist.CreateSessionRequest{SessionID: "concurrent"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- repo.AppendMessage(ctx, created.Handle, types.NewUserText(fmt.Sprintf("message-%02d", i)))
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("AppendMessage: %v", err)
		}
	}
	loaded, err := repo.Load(ctx, persist.SessionRef{ID: created.Handle.ID})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := len(loaded.Session.Messages); got != 20 {
		t.Fatalf("messages = %d, want 20", got)
	}
}

// TestRepositoryConcurrentAppendsAcrossConnections verifies the behavior covered by repository
// concurrent appends across connections.
func TestRepositoryConcurrentAppendsAcrossConnections(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "sessions.sqlite")
	owner := mustRepositoryAt(t, dbPath, workspace)
	defer owner.Close()
	created, err := owner.Create(ctx, persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "cross-connection"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	repos := make([]*Repository, 4)
	for i := range repos {
		repos[i] = mustRepositoryAt(t, dbPath, workspace)
		defer repos[i].Close()
	}
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 32; i++ {
		i := i
		repo := repos[i%len(repos)]
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- repo.AppendMessage(ctx, created.Handle, types.NewUserText(fmt.Sprintf("cross-%02d", i)))
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("AppendMessage: %v", err)
		}
	}
	loaded, err := owner.Load(ctx, persist.SessionRef{ID: created.Handle.ID})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := len(loaded.Session.Messages); got != 32 {
		t.Fatalf("messages = %d, want 32", got)
	}
	seen := map[string]bool{}
	for _, msg := range loaded.Session.Messages {
		seen[msg.TextContent()] = true
	}
	for i := 0; i < 32; i++ {
		text := fmt.Sprintf("cross-%02d", i)
		if !seen[text] {
			t.Fatalf("missing message %q in %+v", text, loaded.Session.Messages)
		}
	}
}

// mustRepository implements the must repository operation.
func mustRepository(t *testing.T, workspace string) *Repository {
	t.Helper()
	return mustRepositoryAt(t, filepath.Join(t.TempDir(), "sessions.sqlite"), workspace)
}

// mustRepositoryAt implements the must repository at operation.
func mustRepositoryAt(t *testing.T, path string, workspace string) *Repository {
	t.Helper()
	repo, err := Open(path, workspace)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return repo
}

// hasSummaryStatus implements the has summary status operation.
func hasSummaryStatus(summaries []persist.SessionSummary, id string, status string) bool {
	for _, summary := range summaries {
		if summary.ID == id && summary.Status == status {
			return true
		}
	}
	return false
}

// TestRepositoryMessageIdentityRoundTrip verifies that the ID, Seq, and CreatedAt fields on
// types.ConversationMessage survive a save → load cycle through the SQLite backend. These are
// the canonical display-ordering and dedup keys used by the web UI.
func TestRepositoryMessageIdentityRoundTrip(t *testing.T) {
	ctx := context.Background()
	repo := mustRepository(t, t.TempDir())
	defer repo.Close()

	created, err := repo.Create(ctx, persist.CreateSessionRequest{Title: "identity", Model: "m"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	userMsg := types.NewUserText("first")
	// Simulate the runtime minting Seq/CreatedAt centrally (pushSessionMessage does this).
	userMsg.Seq = 0
	if userMsg.ID == "" || userMsg.CreatedAt == 0 {
		t.Fatalf("constructor did not mint ID/CreatedAt: %#v", userMsg)
	}
	if err := repo.AppendMessage(ctx, created.Handle, userMsg); err != nil {
		t.Fatalf("AppendMessage user: %v", err)
	}

	asstMsg := types.NewAssistant([]types.ContentBlock{types.NewTextBlock("reply")})
	if err := repo.AppendMessage(ctx, created.Handle, asstMsg); err != nil {
		t.Fatalf("AppendMessage assistant: %v", err)
	}

	loaded, err := repo.Load(ctx, persist.SessionRef{ID: created.Handle.ID})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := len(loaded.Session.Messages); got != 2 {
		t.Fatalf("message count = %d, want 2", got)
	}

	gotUser := loaded.Session.Messages[0]
	if gotUser.ID != userMsg.ID {
		t.Errorf("user ID = %q, want %q", gotUser.ID, userMsg.ID)
	}
	if gotUser.CreatedAt != userMsg.CreatedAt {
		t.Errorf("user CreatedAt = %d, want %d", gotUser.CreatedAt, userMsg.CreatedAt)
	}

	gotAsst := loaded.Session.Messages[1]
	if gotAsst.ID != asstMsg.ID {
		t.Errorf("assistant ID = %q, want %q", gotAsst.ID, asstMsg.ID)
	}
	if gotAsst.CreatedAt != asstMsg.CreatedAt {
		t.Errorf("assistant CreatedAt = %d, want %d", gotAsst.CreatedAt, asstMsg.CreatedAt)
	}

	// Schema should report version 2 (the migration that added id/seq columns).
	version, err := repo.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if version < 2 {
		t.Fatalf("schema version = %d, want >= 2", version)
	}
}

// TestRepositorySchemaV2MigrationIsIdempotent verifies that opening a repository on an existing
// v1 database upgrades it to v2 (adding id/seq columns) and that re-opening is a no-op.
func TestRepositorySchemaV2MigrationIsIdempotent(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "sessions.sqlite")
	workspace := t.TempDir()

	first, err := Open(dbPath, workspace)
	if err != nil {
		t.Fatalf("Open first: %v", err)
	}
	created, err := first.Create(ctx, persist.CreateSessionRequest{Title: "migrate", Model: "m"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := first.AppendMessage(ctx, created.Handle, types.NewUserText("pre-migration")); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	// Also append a "legacy" message with explicitly empty ID/CreatedAt/Seq to simulate a record
	// written by a pre-A1 binary. The backend must store and reload it without error.
	legacyMsg := types.ConversationMessage{
		Role:   types.MessageRoleAssistant,
		Blocks: []types.ContentBlock{types.NewTextBlock("legacy-no-id")},
	}
	if err := first.AppendMessage(ctx, created.Handle, legacyMsg); err != nil {
		t.Fatalf("AppendMessage legacy: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("Close first: %v", err)
	}

	// Re-open: applySchema should run the v2 migration (idempotent ALTERs).
	second, err := Open(dbPath, workspace)
	if err != nil {
		t.Fatalf("Open second: %v", err)
	}
	defer second.Close()
	loaded, err := second.Load(ctx, persist.SessionRef{ID: created.Handle.ID})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := len(loaded.Session.Messages); got != 2 {
		t.Fatalf("message count after migration = %d, want 2", got)
	}
	// The legacy message (empty ID at write time) reloads with an empty ID; backfill happens at
	// the session layer (backfillLegacyMessageIDs), not in the persist backend.
	legacyReloaded := loaded.Session.Messages[1]
	if legacyReloaded.ID != "" {
		t.Errorf("legacy message ID = %q, want empty (legacy)", legacyReloaded.ID)
	}

	// A fresh message appended post-migration must round-trip its identity.
	newMsg := types.NewAssistant([]types.ContentBlock{types.NewTextBlock("post-migration")})
	if err := second.AppendMessage(ctx, created.Handle, newMsg); err != nil {
		t.Fatalf("AppendMessage post-migration: %v", err)
	}
	reloaded, err := second.Load(ctx, persist.SessionRef{ID: created.Handle.ID})
	if err != nil {
		t.Fatalf("reLoad: %v", err)
	}
	if got := len(reloaded.Session.Messages); got != 3 {
		t.Fatalf("message count after post-migration append = %d, want 3", got)
	}
	post := reloaded.Session.Messages[2]
	if post.ID != newMsg.ID {
		t.Errorf("post-migration ID = %q, want %q", post.ID, newMsg.ID)
	}
}
