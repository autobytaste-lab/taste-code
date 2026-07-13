// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package configured opens session repositories from runtime configuration.
package configured

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	badgerrepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/badger"
	jsonlrepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/jsonl"
	postgresrepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/postgres"
	sqliterepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/sqlite"
)

// Resolver opens and caches repositories for a configured backend.
type Resolver struct {
	cfg              config.SessionPersistenceConfig
	defaultWorkspace string

	mu       sync.Mutex
	repos    map[string]persist.Repository
	closers  []io.Closer
	imported map[string]bool
}

// NewResolver creates a backend resolver using cfg defaults where fields are empty.
func NewResolver(cfg config.SessionPersistenceConfig, defaultWorkspace string) *Resolver {
	defaults := config.DefaultSessionPersistenceConfig()
	if strings.TrimSpace(cfg.Backend) == "" {
		cfg.Backend = defaults.Backend
	}
	if strings.TrimSpace(cfg.SQLitePath) == "" {
		cfg.SQLitePath = defaults.SQLitePath
	}
	if strings.TrimSpace(cfg.BadgerPath) == "" {
		cfg.BadgerPath = defaults.BadgerPath
	}
	if strings.TrimSpace(cfg.PostgresDsnEnv) == "" {
		cfg.PostgresDsnEnv = defaults.PostgresDsnEnv
	}
	return &Resolver{
		cfg:              cfg,
		defaultWorkspace: strings.TrimSpace(defaultWorkspace),
		repos:            map[string]persist.Repository{},
		imported:         map[string]bool{},
	}
}

// Backend returns the normalized configured backend.
func (r *Resolver) Backend() string {
	if r == nil {
		return config.DefaultSessionPersistenceBackend
	}
	return r.cfg.NormalizedBackend()
}

// SQLitePath resolves the configured SQLite path for workspaceRoot.
func (r *Resolver) SQLitePath(workspaceRoot string) string {
	if r == nil {
		return ""
	}
	workspaceRoot = r.workspace(workspaceRoot)
	path := strings.TrimSpace(r.cfg.SQLitePath)
	if path == "" {
		path = config.DefaultSessionPersistenceSQLitePath
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(workspaceRoot, path)
}

// BadgerPath resolves the configured Badger path for workspaceRoot.
func (r *Resolver) BadgerPath(workspaceRoot string) string {
	if r == nil {
		return ""
	}
	if strings.TrimSpace(r.cfg.BadgerPath) != "" {
		path := strings.TrimSpace(r.cfg.BadgerPath)
		if filepath.IsAbs(path) {
			return filepath.Clean(path)
		}
		return filepath.Join(r.workspace(workspaceRoot), path)
	}
	path, err := badgerrepo.DefaultPath()
	if err != nil {
		return filepath.Join(r.workspace(workspaceRoot), ".tastecode", "badger-sessions")
	}
	return path
}

// Repository opens or returns the repository for workspaceRoot.
func (r *Resolver) Repository(ctx context.Context, workspaceRoot string) (persist.Repository, error) {
	if r == nil {
		return nil, fmt.Errorf("session persistence resolver is nil")
	}
	workspaceRoot = r.workspace(workspaceRoot)
	switch r.Backend() {
	case persist.BackendJSONL:
		return r.jsonlRepository(workspaceRoot)
	case persist.BackendSQLite:
		return r.sqliteRepository(ctx, workspaceRoot)
	case persist.BackendPostgres:
		return r.postgresRepository(ctx, workspaceRoot)
	case persist.BackendBadger:
		return r.badgerRepository(ctx, workspaceRoot)
	default:
		return nil, fmt.Errorf("unsupported session persistence backend %q", r.cfg.Backend)
	}
}

// Close closes cached repository resources.
func (r *Resolver) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var joined error
	for _, closer := range r.closers {
		if closer == nil {
			continue
		}
		if err := closer.Close(); err != nil {
			joined = errors.Join(joined, err)
		}
	}
	r.closers = nil
	r.repos = map[string]persist.Repository{}
	r.imported = map[string]bool{}
	return joined
}

// Resolver.jsonlRepository implements the jsonl repository operation for the Resolver receiver.
func (r *Resolver) jsonlRepository(workspaceRoot string) (persist.Repository, error) {
	key := "jsonl\x00" + filepath.Clean(workspaceRoot)
	r.mu.Lock()
	if repo := r.repos[key]; repo != nil {
		r.mu.Unlock()
		return repo, nil
	}
	r.mu.Unlock()

	repo, err := jsonlrepo.FromCwd(workspaceRoot)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing := r.repos[key]; existing != nil {
		return existing, nil
	}
	r.repos[key] = repo
	return repo, nil
}

// Resolver.sqliteRepository implements the sqlite repository operation for the Resolver receiver.
func (r *Resolver) sqliteRepository(ctx context.Context, workspaceRoot string) (persist.Repository, error) {
	path := r.SQLitePath(workspaceRoot)
	key := "sqlite\x00" + filepath.Clean(workspaceRoot) + "\x00" + path
	r.mu.Lock()
	if repo := r.repos[key]; repo != nil {
		r.mu.Unlock()
		return repo, nil
	}
	r.mu.Unlock()

	repo, err := sqliterepo.Open(path, workspaceRoot)
	if err != nil {
		return nil, err
	}
	if err := r.importJSONL(ctx, workspaceRoot, repo, key); err != nil {
		_ = repo.Close()
		return nil, err
	}
	r.mu.Lock()
	if existing := r.repos[key]; existing != nil {
		r.mu.Unlock()
		_ = repo.Close()
		return existing, nil
	}
	r.repos[key] = repo
	r.closers = append(r.closers, repo)
	r.mu.Unlock()
	return repo, nil
}

// Resolver.postgresRepository implements the postgres repository operation for the Resolver receiver.
func (r *Resolver) postgresRepository(ctx context.Context, workspaceRoot string) (persist.Repository, error) {
	envName := strings.TrimSpace(r.cfg.PostgresDsnEnv)
	if envName == "" {
		envName = config.DefaultSessionPersistencePostgresDsnEnv
	}
	dsn := strings.TrimSpace(os.Getenv(envName))
	if dsn == "" {
		return nil, fmt.Errorf("postgres session persistence requires %s to be set", envName)
	}
	key := "postgres\x00" + filepath.Clean(workspaceRoot) + "\x00" + envName
	r.mu.Lock()
	if repo := r.repos[key]; repo != nil {
		r.mu.Unlock()
		return repo, nil
	}
	r.mu.Unlock()

	repo, err := postgresrepo.Open(ctx, dsn, workspaceRoot)
	if err != nil {
		return nil, err
	}
	if err := r.importJSONLToPostgres(ctx, workspaceRoot, repo, key); err != nil {
		_ = repo.Close()
		return nil, err
	}
	r.mu.Lock()
	if existing := r.repos[key]; existing != nil {
		r.mu.Unlock()
		_ = repo.Close()
		return existing, nil
	}
	r.repos[key] = repo
	r.closers = append(r.closers, repo)
	r.mu.Unlock()
	return repo, nil
}

// Resolver.badgerRepository implements the badger repository operation for the Resolver receiver.
func (r *Resolver) badgerRepository(ctx context.Context, workspaceRoot string) (persist.Repository, error) {
	path := r.BadgerPath(workspaceRoot)
	key := "badger\x00" + filepath.Clean(workspaceRoot) + "\x00" + path
	r.mu.Lock()
	if repo := r.repos[key]; repo != nil {
		r.mu.Unlock()
		return repo, nil
	}
	r.mu.Unlock()

	repo, err := badgerrepo.Open(path, workspaceRoot)
	if err != nil {
		return nil, err
	}
	if err := r.importLegacyToBadger(ctx, workspaceRoot, repo, key); err != nil {
		_ = repo.Close()
		return nil, err
	}
	r.mu.Lock()
	if existing := r.repos[key]; existing != nil {
		r.mu.Unlock()
		_ = repo.Close()
		return existing, nil
	}
	r.repos[key] = repo
	r.closers = append(r.closers, repo)
	r.mu.Unlock()
	return repo, nil
}

// Resolver.importJSONL implements the import jsonl operation for the Resolver receiver.
func (r *Resolver) importJSONL(ctx context.Context, workspaceRoot string, sqliteRepo *sqliterepo.Repository, key string) error {
	r.mu.Lock()
	if r.imported[key] {
		r.mu.Unlock()
		return nil
	}
	r.mu.Unlock()

	jsonlRepo, err := jsonlrepo.FromCwd(workspaceRoot)
	if err != nil {
		return err
	}
	if _, err := sqliteRepo.ImportFrom(ctx, jsonlRepo, workspaceRoot); err != nil {
		return err
	}
	r.mu.Lock()
	r.imported[key] = true
	r.mu.Unlock()
	return nil
}

// Resolver.importJSONLToPostgres implements the import jsonl to postgres operation for the
// Resolver receiver.
func (r *Resolver) importJSONLToPostgres(ctx context.Context, workspaceRoot string, postgresRepo *postgresrepo.Repository, key string) error {
	r.mu.Lock()
	if r.imported[key] {
		r.mu.Unlock()
		return nil
	}
	r.mu.Unlock()

	jsonlRepo, err := jsonlrepo.FromCwd(workspaceRoot)
	if err != nil {
		return err
	}
	if _, err := postgresRepo.ImportFrom(ctx, jsonlRepo, workspaceRoot); err != nil {
		return err
	}
	r.mu.Lock()
	r.imported[key] = true
	r.mu.Unlock()
	return nil
}

// Resolver.importLegacyToBadger imports JSONL and existing SQLite history into Badger once per resolver key.
func (r *Resolver) importLegacyToBadger(ctx context.Context, workspaceRoot string, badgerRepo *badgerrepo.Repository, key string) error {
	r.mu.Lock()
	if r.imported[key] {
		r.mu.Unlock()
		return nil
	}
	r.mu.Unlock()

	jsonlRepo, err := jsonlrepo.FromCwd(workspaceRoot)
	if err != nil {
		return err
	}
	if _, err := badgerRepo.ImportFrom(ctx, jsonlRepo, workspaceRoot); err != nil {
		return err
	}

	sqlitePath := r.SQLitePath(workspaceRoot)
	if sqlitePath != "" {
		if info, statErr := os.Stat(sqlitePath); statErr == nil && !info.IsDir() {
			sqliteRepo, openErr := sqliterepo.Open(sqlitePath, workspaceRoot)
			if openErr != nil {
				return openErr
			}
			if _, importErr := badgerRepo.ImportFrom(ctx, sqliteRepo, workspaceRoot); importErr != nil {
				_ = sqliteRepo.Close()
				return importErr
			}
			if closeErr := sqliteRepo.Close(); closeErr != nil {
				return closeErr
			}
		} else if statErr != nil && !os.IsNotExist(statErr) {
			return statErr
		}
	}

	r.mu.Lock()
	r.imported[key] = true
	r.mu.Unlock()
	return nil
}

// Resolver.workspace implements the workspace operation for the Resolver receiver.
func (r *Resolver) workspace(workspaceRoot string) string {
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if workspaceRoot == "" {
		workspaceRoot = r.defaultWorkspace
	}
	if abs, err := filepath.Abs(workspaceRoot); err == nil {
		workspaceRoot = abs
	}
	return filepath.Clean(workspaceRoot)
}
