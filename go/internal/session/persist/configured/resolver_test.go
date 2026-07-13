// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package configured

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestResolverDefaultsToJSONL verifies the behavior covered by resolver defaults to jsonl.
func TestResolverDefaultsToJSONL(t *testing.T) {
	workspace := t.TempDir()
	resolver := NewResolver(config.SessionPersistenceConfig{}, workspace)
	defer resolver.Close()

	repo, err := resolver.Repository(context.Background(), workspace)
	if err != nil {
		t.Fatalf("Repository: %v", err)
	}
	created, err := repo.Create(context.Background(), persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "jsonl-default"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Handle.Backend != persist.BackendJSONL || created.Handle.URI == "" {
		t.Fatalf("handle = %#v, want JSONL handle with URI", created.Handle)
	}
}

// TestResolverSelectsSQLiteAndImportsJSONL verifies SQLite imports existing JSONL history.
func TestResolverSelectsSQLiteAndImportsJSONL(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	jsonlResolver := NewResolver(config.SessionPersistenceConfig{}, workspace)
	jsonlRepo, err := jsonlResolver.Repository(ctx, workspace)
	if err != nil {
		t.Fatalf("jsonl Repository: %v", err)
	}
	source, err := jsonlRepo.Create(ctx, persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "source-session"})
	if err != nil {
		t.Fatalf("jsonl Create: %v", err)
	}
	if err := jsonlResolver.Close(); err != nil {
		t.Fatalf("jsonl Close: %v", err)
	}

	resolver := NewResolver(config.SessionPersistenceConfig{
		Backend:    persist.BackendSQLite,
		SQLitePath: filepath.Join(".tastecode", "test-sessions.sqlite"),
	}, workspace)
	defer resolver.Close()
	repo, err := resolver.Repository(ctx, workspace)
	if err != nil {
		t.Fatalf("sqlite Repository: %v", err)
	}
	loaded, err := repo.Load(ctx, persist.SessionRef{ID: source.Handle.ID})
	if err != nil {
		t.Fatalf("Load imported JSONL session: %v", err)
	}
	if loaded.Handle.Backend != persist.BackendSQLite || loaded.Session.SessionID != source.Handle.ID {
		t.Fatalf("loaded = %#v session=%s", loaded.Handle, loaded.Session.SessionID)
	}
}

// TestResolverSelectsBadgerAndImportsJSONL verifies Badger imports existing JSONL history.
func TestResolverSelectsBadgerAndImportsJSONL(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	jsonlResolver := NewResolver(config.SessionPersistenceConfig{}, workspace)
	jsonlRepo, err := jsonlResolver.Repository(ctx, workspace)
	if err != nil {
		t.Fatalf("jsonl Repository: %v", err)
	}
	source, err := jsonlRepo.Create(ctx, persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "badger-source"})
	if err != nil {
		t.Fatalf("jsonl Create: %v", err)
	}
	if err := jsonlRepo.AppendMessage(ctx, source.Handle, types.NewUserText("import me")); err != nil {
		t.Fatalf("jsonl AppendMessage: %v", err)
	}
	if err := jsonlResolver.Close(); err != nil {
		t.Fatalf("jsonl Close: %v", err)
	}

	badgerPath := filepath.Join(t.TempDir(), "badger-sessions")
	resolver := NewResolver(config.SessionPersistenceConfig{
		Backend:    persist.BackendBadger,
		BadgerPath: badgerPath,
	}, workspace)
	repo, err := resolver.Repository(ctx, workspace)
	if err != nil {
		t.Fatalf("badger Repository: %v", err)
	}
	loaded, err := repo.Load(ctx, persist.SessionRef{ID: source.Handle.ID})
	if err != nil {
		t.Fatalf("Load imported JSONL session: %v", err)
	}
	if loaded.Handle.Backend != persist.BackendBadger || loaded.Session.SessionID != source.Handle.ID {
		t.Fatalf("loaded = %#v session=%s", loaded.Handle, loaded.Session.SessionID)
	}
	if got := loaded.Session.Messages[0].TextContent(); got != "import me" {
		t.Fatalf("imported message = %q", got)
	}
	if err := resolver.Close(); err != nil {
		t.Fatalf("badger Close: %v", err)
	}

	reopen := NewResolver(config.SessionPersistenceConfig{Backend: persist.BackendBadger, BadgerPath: badgerPath}, workspace)
	defer reopen.Close()
	reopenedRepo, err := reopen.Repository(ctx, workspace)
	if err != nil {
		t.Fatalf("reopen badger Repository: %v", err)
	}
	reopened, err := reopenedRepo.Load(ctx, persist.SessionRef{ID: source.Handle.ID})
	if err != nil {
		t.Fatalf("Load reopened Badger session: %v", err)
	}
	if got := reopened.Session.Messages[0].TextContent(); got != "import me" {
		t.Fatalf("reopened message = %q", got)
	}
}

// TestResolverSelectsBadgerAndImportsSQLite verifies Badger imports existing SQLite history.
func TestResolverSelectsBadgerAndImportsSQLite(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	sqlitePath := filepath.Join(workspace, ".tastecode", "sessions.sqlite")
	sqliteResolver := NewResolver(config.SessionPersistenceConfig{Backend: persist.BackendSQLite, SQLitePath: sqlitePath}, workspace)
	sqliteRepo, err := sqliteResolver.Repository(ctx, workspace)
	if err != nil {
		t.Fatalf("sqlite Repository: %v", err)
	}
	source, err := sqliteRepo.Create(ctx, persist.CreateSessionRequest{WorkspaceRoot: workspace, SessionID: "sqlite-source"})
	if err != nil {
		t.Fatalf("sqlite Create: %v", err)
	}
	if err := sqliteRepo.AppendMessage(ctx, source.Handle, types.NewUserText("from sqlite")); err != nil {
		t.Fatalf("sqlite AppendMessage: %v", err)
	}
	if err := sqliteResolver.Close(); err != nil {
		t.Fatalf("sqlite Close: %v", err)
	}

	badgerPath := filepath.Join(t.TempDir(), "badger-sessions")
	resolver := NewResolver(config.SessionPersistenceConfig{
		Backend:    persist.BackendBadger,
		BadgerPath: badgerPath,
		SQLitePath: sqlitePath,
	}, workspace)
	defer resolver.Close()
	repo, err := resolver.Repository(ctx, workspace)
	if err != nil {
		t.Fatalf("badger Repository: %v", err)
	}
	loaded, err := repo.Load(ctx, persist.SessionRef{ID: source.Handle.ID})
	if err != nil {
		t.Fatalf("Load imported SQLite session: %v", err)
	}
	if loaded.Handle.Backend != persist.BackendBadger {
		t.Fatalf("loaded handle = %#v, want badger", loaded.Handle)
	}
	if got := loaded.Session.Messages[0].TextContent(); got != "from sqlite" {
		t.Fatalf("imported message = %q", got)
	}
}

// TestResolverPostgresRequiresDSNEnv verifies the behavior covered by resolver postgres
// requires dsn env.
func TestResolverPostgresRequiresDSNEnv(t *testing.T) {
	t.Setenv(config.DefaultSessionPersistencePostgresDsnEnv, "")
	resolver := NewResolver(config.SessionPersistenceConfig{Backend: persist.BackendPostgres}, t.TempDir())
	_, err := resolver.Repository(context.Background(), "")
	if err == nil {
		t.Fatal("Repository succeeded without postgres DSN")
	}
}
