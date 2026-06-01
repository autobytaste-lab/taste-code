package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Registry struct {
	dataDir string
	db      *sql.DB
}

func OpenRegistry(dataDir string) (*Registry, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("dataDir is required")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(dataDir, "registry.db"))
	if err != nil {
		return nil, err
	}
	r := &Registry{dataDir: dataDir, db: db}
	if err := r.applySchema(); err != nil {
		db.Close()
		return nil, err
	}
	return r, nil
}

func (r *Registry) Close() error { return r.db.Close() }

func (r *Registry) applySchema() error {
	_, err := r.db.Exec(`
CREATE TABLE IF NOT EXISTS repos (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  root_path TEXT NOT NULL,
  remote_url TEXT NOT NULL DEFAULT '',
  default_branch TEXT NOT NULL DEFAULT '',
  shard_path TEXT NOT NULL,
  status TEXT NOT NULL,
  last_indexed_at TEXT NOT NULL DEFAULT '',
  last_commit TEXT NOT NULL DEFAULT '',
  last_error TEXT NOT NULL DEFAULT '',
  file_count INTEGER NOT NULL DEFAULT 0,
  node_count INTEGER NOT NULL DEFAULT 0,
  edge_count INTEGER NOT NULL DEFAULT 0,
  document_count INTEGER NOT NULL DEFAULT 0,
  section_count INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_repos_name ON repos(name);
CREATE INDEX IF NOT EXISTS idx_repos_status ON repos(status);
`)
	return err
}

func (r *Registry) AddRepo(input AddRepoInput) (RepoRecord, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return RepoRecord{}, errors.New("name is required")
	}
	root, err := filepath.Abs(strings.TrimSpace(input.Path))
	if err != nil {
		return RepoRecord{}, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return RepoRecord{}, fmt.Errorf("path_not_readable: %w", err)
	}
	if !info.IsDir() {
		return RepoRecord{}, fmt.Errorf("path_not_directory: %s", root)
	}
	id := slug(name)
	if id == "" {
		id = fmt.Sprintf("repo-%d", time.Now().UnixNano())
	}
	shardPath := filepath.Join(r.dataDir, "repos", id, "graph.db")
	now := time.Now().UTC().Format(time.RFC3339)
	repo := RepoRecord{ID: id, Name: name, RootPath: root, RemoteURL: strings.TrimSpace(input.RemoteURL), DefaultBranch: strings.TrimSpace(input.DefaultBranch), ShardPath: shardPath, Status: "new", CreatedAt: now, UpdatedAt: now}
	_, err = r.db.Exec(`INSERT INTO repos (id, name, root_path, remote_url, default_branch, shard_path, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, repo.ID, repo.Name, repo.RootPath, repo.RemoteURL, repo.DefaultBranch, repo.ShardPath, repo.Status, repo.CreatedAt, repo.UpdatedAt)
	if err != nil {
		return RepoRecord{}, err
	}
	return repo, nil
}

func (r *Registry) ListRepos() ([]RepoRecord, error) {
	rows, err := r.db.Query(`SELECT id, name, root_path, remote_url, default_branch, shard_path, status, last_indexed_at, last_commit, last_error, file_count, node_count, edge_count, document_count, section_count, created_at, updated_at FROM repos ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var repos []RepoRecord
	for rows.Next() {
		repo, err := scanRepo(rows)
		if err != nil {
			return nil, err
		}
		repos = append(repos, repo)
	}
	return repos, rows.Err()
}

func (r *Registry) FindRepo(idOrName string) (RepoRecord, error) {
	row := r.db.QueryRow(`SELECT id, name, root_path, remote_url, default_branch, shard_path, status, last_indexed_at, last_commit, last_error, file_count, node_count, edge_count, document_count, section_count, created_at, updated_at FROM repos WHERE id = ? OR name = ? LIMIT 1`, idOrName, idOrName)
	repo, err := scanRepo(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return RepoRecord{}, fmt.Errorf("repo_not_found: %s", idOrName)
		}
		return RepoRecord{}, err
	}
	return repo, nil
}

func (r *Registry) RemoveRepo(idOrName string, deleteShard bool) (RepoRecord, error) {
	repo, err := r.FindRepo(idOrName)
	if err != nil {
		return RepoRecord{}, err
	}
	if _, err := r.db.Exec(`DELETE FROM repos WHERE id = ?`, repo.ID); err != nil {
		return RepoRecord{}, err
	}
	if deleteShard {
		_ = os.Remove(repo.ShardPath)
	}
	return repo, nil
}

func (r *Registry) UpdateRepoStatus(repo RepoRecord) error {
	repo.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.Exec(`UPDATE repos SET status = ?, last_indexed_at = ?, last_commit = ?, last_error = ?, file_count = ?, node_count = ?, edge_count = ?, document_count = ?, section_count = ?, updated_at = ? WHERE id = ?`, repo.Status, repo.LastIndexedAt, repo.LastCommit, repo.LastError, repo.FileCount, repo.NodeCount, repo.EdgeCount, repo.DocumentCount, repo.SectionCount, repo.UpdatedAt, repo.ID)
	return err
}

type repoScanner interface{ Scan(dest ...any) error }

func scanRepo(row repoScanner) (RepoRecord, error) {
	var repo RepoRecord
	err := row.Scan(&repo.ID, &repo.Name, &repo.RootPath, &repo.RemoteURL, &repo.DefaultBranch, &repo.ShardPath, &repo.Status, &repo.LastIndexedAt, &repo.LastCommit, &repo.LastError, &repo.FileCount, &repo.NodeCount, &repo.EdgeCount, &repo.DocumentCount, &repo.SectionCount, &repo.CreatedAt, &repo.UpdatedAt)
	return repo, err
}

var slugInvalid = regexp.MustCompile(`[^a-z0-9._-]+`)

func slug(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = slugInvalid.ReplaceAllString(value, "-")
	value = strings.Trim(value, "-._")
	return value
}
