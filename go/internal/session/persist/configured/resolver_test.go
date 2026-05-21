package configured

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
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

// TestResolverSelectsSQLiteAndImportsJSONL verifies the behavior covered by resolver selects
// sq lite and imports jsonl.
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
