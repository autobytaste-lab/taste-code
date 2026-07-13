// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package persist_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	badgerrepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/badger"
	jsonlrepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/jsonl"
	sqliterepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/sqlite"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestRepositoryContract verifies the behavior covered by repository contract.
func TestRepositoryContract(t *testing.T) {
	type factory struct {
		name string
		open func(t *testing.T, workspace string) (persist.Repository, func())
	}
	factories := []factory{
		{
			name: "jsonl",
			open: func(t *testing.T, workspace string) (persist.Repository, func()) {
				t.Helper()
				repo, err := jsonlrepo.FromCwd(workspace)
				if err != nil {
					t.Fatalf("jsonl FromCwd: %v", err)
				}
				return repo, func() {}
			},
		},
		{
			name: "sqlite",
			open: func(t *testing.T, workspace string) (persist.Repository, func()) {
				t.Helper()
				repo, err := sqliterepo.Open(filepath.Join(t.TempDir(), "sessions.sqlite"), workspace)
				if err != nil {
					t.Fatalf("sqlite Open: %v", err)
				}
				return repo, func() { _ = repo.Close() }
			},
		},
		{
			name: "badger",
			open: func(t *testing.T, workspace string) (persist.Repository, func()) {
				t.Helper()
				repo, err := badgerrepo.Open(filepath.Join(t.TempDir(), "badger-sessions"), workspace)
				if err != nil {
					t.Fatalf("badger Open: %v", err)
				}
				return repo, func() { _ = repo.Close() }
			},
		},
	}
	for _, factory := range factories {
		t.Run(factory.name, func(t *testing.T) {
			runRepositoryContract(t, factory.open)
		})
	}
}

func TestBadgerRepositoryConcurrentSessionWrites(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	repo, err := badgerrepo.Open(filepath.Join(t.TempDir(), "badger-sessions"), workspace)
	if err != nil {
		t.Fatalf("badger Open: %v", err)
	}
	defer func() { _ = repo.Close() }()

	const sessionCount = 8
	const messagesPerSession = 25
	handles := make([]persist.SessionHandle, sessionCount)
	for i := 0; i < sessionCount; i++ {
		created, err := repo.Create(ctx, persist.CreateSessionRequest{SessionID: fmt.Sprintf("concurrent-%02d", i), WorkspaceRoot: workspace})
		if err != nil {
			t.Fatalf("Create session %d: %v", i, err)
		}
		handles[i] = created.Handle
	}

	var wg sync.WaitGroup
	errCh := make(chan error, sessionCount*messagesPerSession)
	for i := 0; i < sessionCount; i++ {
		handle := handles[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < messagesPerSession; j++ {
				if err := repo.AppendMessage(ctx, handle, types.NewUserText(fmt.Sprintf("%s message %02d", handle.ID, j))); err != nil {
					errCh <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("AppendMessage: %v", err)
		}
	}

	for _, handle := range handles {
		loaded, err := repo.Load(ctx, persist.SessionRef{ID: handle.ID})
		if err != nil {
			t.Fatalf("Load %s: %v", handle.ID, err)
		}
		if got := len(loaded.Session.Messages); got != messagesPerSession {
			t.Fatalf("%s message count = %d, want %d", handle.ID, got, messagesPerSession)
		}
	}
}

// runRepositoryContract implements the run repository contract operation.
func runRepositoryContract(t *testing.T, open func(*testing.T, string) (persist.Repository, func())) {
	t.Helper()
	ctx := context.Background()
	workspace := t.TempDir()
	repo, cleanup := open(t, workspace)
	defer cleanup()

	created, err := repo.Create(ctx, persist.CreateSessionRequest{SessionID: "contract-session", WorkspaceRoot: workspace, Title: "Contract", Model: "test-model"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Handle.ID != "contract-session" || created.Handle.WorkspaceRoot != workspace {
		t.Fatalf("unexpected handle: %#v", created.Handle)
	}
	if err := repo.AppendMessage(ctx, created.Handle, types.NewUserText("first message")); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if err := repo.AppendPrompt(ctx, created.Handle, sessionpkg.SessionPromptEntry{TimestampMS: 123, Text: "first prompt"}); err != nil {
		t.Fatalf("AppendPrompt: %v", err)
	}

	loaded, err := repo.Load(ctx, persist.SessionRef{ID: created.Handle.ID})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := len(loaded.Session.Messages); got != 1 {
		t.Fatalf("message count = %d, want 1", got)
	}
	if got := loaded.Session.Messages[0].TextContent(); got != "first message" {
		t.Fatalf("message text = %q", got)
	}
	if got := len(loaded.Session.PromptHistory); got != 1 {
		t.Fatalf("prompt count = %d, want 1", got)
	}

	loaded.Session.Messages = append(loaded.Session.Messages, types.NewAssistant([]types.ContentBlock{types.NewTextBlock("reply")}))
	if err := repo.SaveSnapshot(ctx, loaded.Handle, loaded.Session); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	summaries, err := repo.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: workspace, ActiveSessionID: created.Handle.ID})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(summaries) != 1 || summaries[0].ID != created.Handle.ID || !summaries[0].Active || summaries[0].MessageCount != 2 {
		t.Fatalf("unexpected summaries: %#v", summaries)
	}

	compacted, err := repo.Create(ctx, persist.CreateSessionRequest{SessionID: "compacted-session", WorkspaceRoot: workspace})
	if err != nil {
		t.Fatalf("Create compacted: %v", err)
	}
	continuation := "This session is being continued from a previous conversation that ran out of context. The summary below covers the earlier portion of the conversation.\n\nEarlier summary"
	if err := repo.AppendMessage(ctx, compacted.Handle, types.NewUserText(continuation)); err != nil {
		t.Fatalf("Append continuation: %v", err)
	}
	if err := repo.AppendMessage(ctx, compacted.Handle, types.NewUserText("real visible request")); err != nil {
		t.Fatalf("Append visible request: %v", err)
	}
	compactedSummaries, err := repo.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: workspace})
	if err != nil {
		t.Fatalf("List compacted: %v", err)
	}
	var compactedSummary *persist.SessionSummary
	for i := range compactedSummaries {
		if compactedSummaries[i].ID == compacted.Handle.ID {
			compactedSummary = &compactedSummaries[i]
			break
		}
	}
	if compactedSummary == nil {
		t.Fatalf("missing compacted summary in %#v", compactedSummaries)
	}
	if got := compactedSummary.Title; got != "real visible request" {
		t.Fatalf("compacted title = %q, want visible user message", got)
	}
	if got := compactedSummary.Preview; got != "real visible request" {
		t.Fatalf("compacted preview = %q, want visible user message", got)
	}
	if got := compactedSummary.UserMessageCount; got != 1 {
		t.Fatalf("compacted user count = %d, want 1", got)
	}
	if strings.Contains(compactedSummary.Title, "This session is being continued") || strings.Contains(compactedSummary.Preview, "This session is being continued") {
		t.Fatalf("compacted summary leaked continuation notice: %#v", compactedSummary)
	}
	if err := repo.Delete(ctx, compacted.Handle); err != nil {
		t.Fatalf("Delete compacted: %v", err)
	}
	latest, err := repo.Load(ctx, persist.SessionRef{Alias: "latest"})
	if err != nil {
		t.Fatalf("Load latest alias: %v", err)
	}
	if latest.Handle.ID != created.Handle.ID {
		t.Fatalf("latest alias ID = %q, want %q", latest.Handle.ID, created.Handle.ID)
	}

	forked, err := repo.Fork(ctx, loaded.Handle, persist.ForkSessionRequest{BranchName: "branch"})
	if err != nil {
		t.Fatalf("Fork: %v", err)
	}
	if forked.Session.ForkInfo == nil || forked.Session.ForkInfo.ParentSessionID != created.Handle.ID {
		t.Fatalf("missing fork info: %#v", forked.Session.ForkInfo)
	}
	if err := repo.Archive(ctx, forked.Handle); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if _, err := repo.Load(ctx, persist.SessionRef{ID: forked.Handle.ID}); err == nil {
		t.Fatalf("archived fork still loads as active")
	}
	if err := repo.Delete(ctx, created.Handle); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Load(ctx, persist.SessionRef{ID: created.Handle.ID}); err == nil {
		t.Fatalf("deleted session still loads")
	}
}
