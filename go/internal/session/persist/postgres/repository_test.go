// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package postgres

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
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

// TestRepositoryIntegration verifies the behavior covered by repository integration.
func TestRepositoryIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv(config.DefaultSessionPersistencePostgresDsnEnv))
	if dsn == "" {
		t.Skipf("%s is not set", config.DefaultSessionPersistencePostgresDsnEnv)
	}
	ctx := context.Background()
	workspace := t.TempDir()
	repo, err := Open(ctx, dsn, workspace)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		_ = repo.Delete(context.Background(), persist.SessionHandle{ID: "postgres-contract", WorkspaceRoot: workspace, Backend: persist.BackendPostgres})
		_ = repo.Close()
	})

	created, err := repo.Create(ctx, persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "postgres-contract", Title: "Postgres", Model: "test-model"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Handle.Backend != persist.BackendPostgres {
		t.Fatalf("backend = %q, want postgres", created.Handle.Backend)
	}
	if err := repo.AppendMessage(ctx, created.Handle, types.NewUserText("hello postgres")); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if err := repo.AppendPrompt(ctx, created.Handle, sessionpkg.SessionPromptEntry{TimestampMS: 42, Text: "prompt"}); err != nil {
		t.Fatalf("AppendPrompt: %v", err)
	}
	loaded, err := repo.Load(ctx, persist.SessionRef{ID: "postgres-contract"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := loaded.Session.Messages[0].TextContent(); got != "hello postgres" {
		t.Fatalf("message text = %q", got)
	}
	if len(loaded.Session.PromptHistory) != 1 || loaded.Session.PromptHistory[0].Text != "prompt" {
		t.Fatalf("prompt history = %+v", loaded.Session.PromptHistory)
	}

	loaded.Session.Messages = append(loaded.Session.Messages, types.NewAssistant([]types.ContentBlock{types.NewTextBlock("reply")}))
	if err := repo.SaveSnapshot(ctx, loaded.Handle, loaded.Session); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	summaries, err := repo.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: workspace, ActiveSessionID: loaded.Handle.ID})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(summaries) != 1 || !summaries[0].Active || summaries[0].MessageCount != 2 {
		t.Fatalf("summaries = %+v", summaries)
	}
	if err := repo.Archive(ctx, loaded.Handle); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if _, err := repo.Load(ctx, persist.SessionRef{ID: loaded.Handle.ID}); err == nil {
		t.Fatal("archived session still loads")
	}
}

// TestRepositoryConcurrentAppendsAcrossConnections verifies the behavior covered by repository
// concurrent appends across connections.
func TestRepositoryConcurrentAppendsAcrossConnections(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv(config.DefaultSessionPersistencePostgresDsnEnv))
	if dsn == "" {
		t.Skipf("%s is not set", config.DefaultSessionPersistencePostgresDsnEnv)
	}
	ctx := context.Background()
	workspace := t.TempDir()
	owner, err := Open(ctx, dsn, workspace)
	if err != nil {
		t.Fatalf("Open owner: %v", err)
	}
	t.Cleanup(func() {
		_ = owner.Delete(context.Background(), persist.SessionHandle{ID: "postgres-concurrent", WorkspaceRoot: workspace, Backend: persist.BackendPostgres})
		_ = owner.Close()
	})
	created, err := owner.Create(ctx, persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "postgres-concurrent", Title: "Postgres concurrent"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	repos := make([]*Repository, 4)
	for i := range repos {
		repo, err := Open(ctx, dsn, workspace)
		if err != nil {
			t.Fatalf("Open repo %d: %v", i, err)
		}
		repos[i] = repo
		defer repo.Close()
	}
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 32; i++ {
		i := i
		repo := repos[i%len(repos)]
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- repo.AppendMessage(ctx, created.Handle, types.NewUserText(fmt.Sprintf("postgres-cross-%02d", i)))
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
		text := fmt.Sprintf("postgres-cross-%02d", i)
		if !seen[text] {
			t.Fatalf("missing message %q", text)
		}
	}
}
