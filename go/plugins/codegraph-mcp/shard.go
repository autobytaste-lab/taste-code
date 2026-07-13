// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

type Shard struct {
	path string
	db   *sql.DB
}

func OpenShard(path string) (*Shard, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("shard path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	shard := &Shard{path: path, db: db}
	if err := shard.applySchema(); err != nil {
		db.Close()
		return nil, err
	}
	return shard, nil
}

func (s *Shard) Close() error { return s.db.Close() }

func (s *Shard) applySchema() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS metadata (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS files (
  path TEXT PRIMARY KEY,
  language TEXT NOT NULL DEFAULT '',
  hash TEXT NOT NULL DEFAULT '',
  size INTEGER NOT NULL DEFAULT 0,
  is_test INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS nodes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL,
  name TEXT NOT NULL,
  qualified_name TEXT NOT NULL,
  path TEXT NOT NULL,
  language TEXT NOT NULL DEFAULT '',
  line_start INTEGER NOT NULL DEFAULT 0,
  line_end INTEGER NOT NULL DEFAULT 0,
  signature TEXT NOT NULL DEFAULT '',
  parent_qualified_name TEXT NOT NULL DEFAULT '',
  hash TEXT NOT NULL DEFAULT '',
  is_test INTEGER NOT NULL DEFAULT 0,
  confidence REAL NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_nodes_qualified_name ON nodes(qualified_name);
CREATE INDEX IF NOT EXISTS idx_nodes_path ON nodes(path);
CREATE INDEX IF NOT EXISTS idx_nodes_kind ON nodes(kind);
CREATE TABLE IF NOT EXISTS edges (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL,
  source_qualified_name TEXT NOT NULL,
  target_qualified_name TEXT NOT NULL,
  path TEXT NOT NULL DEFAULT '',
  line INTEGER NOT NULL DEFAULT 0,
  confidence REAL NOT NULL DEFAULT 0,
  source_parser TEXT NOT NULL DEFAULT '',
  evidence TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_edges_source ON edges(source_qualified_name);
CREATE INDEX IF NOT EXISTS idx_edges_target ON edges(target_qualified_name);
CREATE TABLE IF NOT EXISTS documents (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL,
  title TEXT NOT NULL,
  qualified_name TEXT NOT NULL,
  path TEXT NOT NULL,
  line_start INTEGER NOT NULL DEFAULT 0,
  line_end INTEGER NOT NULL DEFAULT 0,
  anchor TEXT NOT NULL DEFAULT '',
  text_excerpt TEXT NOT NULL DEFAULT '',
  doc_type TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_documents_qualified_name ON documents(qualified_name);
CREATE INDEX IF NOT EXISTS idx_documents_path ON documents(path);
CREATE TABLE IF NOT EXISTS parser_diagnostics (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  path TEXT NOT NULL,
  code TEXT NOT NULL,
  message TEXT NOT NULL,
  line INTEGER NOT NULL DEFAULT 0
);
CREATE VIRTUAL TABLE IF NOT EXISTS nodes_fts USING fts5(kind, name, qualified_name, path, language, signature);
CREATE VIRTUAL TABLE IF NOT EXISTS docs_fts USING fts5(kind, title, qualified_name, path, text_excerpt, doc_type);
`)
	if err != nil {
		return err
	}
	return applyUnifiedSchema(s.db)
}

func (s *Shard) Replace(graph GraphData) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, stmt := range []string{
		`DELETE FROM metadata`,
		`DELETE FROM files`,
		`DELETE FROM nodes`,
		`DELETE FROM edges`,
		`DELETE FROM documents`,
		`DELETE FROM parser_diagnostics`,
		`DELETE FROM nodes_fts`,
		`DELETE FROM docs_fts`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(`INSERT INTO metadata (key, value) VALUES ('schema_version', ?)`, fmt.Sprint(SchemaVersion)); err != nil {
		return err
	}
	for _, file := range graph.Files {
		if _, err := tx.Exec(`INSERT INTO files (path, language, hash, size, is_test) VALUES (?, ?, ?, ?, ?)`, file.Path, file.Language, file.Hash, file.Size, boolInt(file.IsTest)); err != nil {
			return err
		}
	}
	for _, node := range graph.Nodes {
		insertResult, err := tx.Exec(`INSERT INTO nodes (kind, name, qualified_name, path, language, line_start, line_end, signature, parent_qualified_name, hash, is_test, confidence) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, node.Kind, node.Name, node.QualifiedName, node.Path, node.Language, node.LineStart, node.LineEnd, node.Signature, node.ParentQualified, node.Hash, boolInt(node.IsTest), node.Confidence)
		if err != nil {
			return err
		}
		nodeID, err := insertResult.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO nodes_fts (rowid, kind, name, qualified_name, path, language, signature) VALUES (?, ?, ?, ?, ?, ?, ?)`, nodeID, node.Kind, node.Name, node.QualifiedName, node.Path, node.Language, node.Signature); err != nil {
			return err
		}
	}
	for _, edge := range graph.Edges {
		if _, err := tx.Exec(`INSERT INTO edges (kind, source_qualified_name, target_qualified_name, path, line, confidence, source_parser, evidence) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, edge.Kind, edge.SourceQualified, edge.TargetQualified, edge.Path, edge.Line, edge.Confidence, edge.SourceParser, edge.Evidence); err != nil {
			return err
		}
	}
	for _, doc := range graph.Documents {
		if _, err := tx.Exec(`INSERT INTO documents (kind, title, qualified_name, path, line_start, line_end, anchor, text_excerpt, doc_type) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, doc.Kind, doc.Title, doc.QualifiedName, doc.Path, doc.LineStart, doc.LineEnd, doc.Anchor, doc.TextExcerpt, doc.DocType); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO docs_fts (kind, title, qualified_name, path, text_excerpt, doc_type) VALUES (?, ?, ?, ?, ?, ?)`, doc.Kind, doc.Title, doc.QualifiedName, doc.Path, doc.TextExcerpt, doc.DocType); err != nil {
			return err
		}
	}
	for _, diagnostic := range graph.Diagnostics {
		if _, err := tx.Exec(`INSERT INTO parser_diagnostics (path, code, message, line) VALUES (?, ?, ?, ?)`, diagnostic.Path, diagnostic.Code, diagnostic.Message, diagnostic.Line); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Shard) Stats() (ShardStats, error) {
	var stats ShardStats
	for _, item := range []struct {
		query string
		dest  *int
	}{
		{`SELECT COUNT(*) FROM files`, &stats.FileCount},
		{`SELECT COUNT(*) FROM nodes`, &stats.NodeCount},
		{`SELECT COUNT(*) FROM edges`, &stats.EdgeCount},
		{`SELECT COUNT(*) FROM documents`, &stats.DocumentCount},
	} {
		if err := s.db.QueryRow(item.query).Scan(item.dest); err != nil {
			return ShardStats{}, err
		}
	}
	return stats, nil
}

func (s *Shard) Search(query string, opts SearchOptions) ([]SearchHit, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	limit := opts.MaxResults
	if limit <= 0 {
		limit = 20
	}

	ftsQuery := normalizeFTSQuery(query)
	hits := make([]SearchHit, 0, limit)
	nodeWhere, nodeArgs := searchNodeFilters(opts)
	nodeArgs = append([]any{ftsQuery, limit}, nodeArgs...)
	nodeRows, err := s.db.Query(`
SELECT kind, name, qualified_name, path, language, line_start, line_end, signature, score
FROM nodes
INNER JOIN (
	SELECT rowid AS id, bm25(nodes_fts) AS score FROM nodes_fts WHERE nodes_fts MATCH ? ORDER BY score LIMIT ?
) fts ON nodes.id = fts.id
`+nodeWhere+`
ORDER BY score`, nodeArgs...)
	if err != nil {
		return nil, err
	}
	defer nodeRows.Close()
	for nodeRows.Next() {
		var hit SearchHit
		if err := nodeRows.Scan(&hit.Kind, &hit.Name, &hit.QualifiedName, &hit.Path, &hit.Language, &hit.LineStart, &hit.LineEnd, &hit.Excerpt, &hit.Score); err != nil {
			return nil, err
		}
		hit.Code = s.readSourceSnippet(hit.Path, hit.LineStart, hit.LineEnd)
		hits = append(hits, hit)
	}
	if err := nodeRows.Err(); err != nil {
		return nil, err
	}
	if len(hits) >= limit || len(opts.Kinds) > 0 || len(opts.Languages) > 0 {
		if len(hits) > limit {
			return hits[:limit], nil
		}
		return hits, nil
	}

	docRows, err := s.db.Query(`
SELECT kind, title, qualified_name, path, '', line_start, line_end, text_excerpt, score
FROM documents
INNER JOIN (
	SELECT rowid AS id, bm25(docs_fts) AS score FROM docs_fts WHERE docs_fts MATCH ? ORDER BY score LIMIT ?
) fts ON documents.id = fts.id
ORDER BY score`, ftsQuery, limit-len(hits))
	if err != nil {
		return nil, err
	}
	defer docRows.Close()
	for docRows.Next() {
		var hit SearchHit
		if err := docRows.Scan(&hit.Kind, &hit.Name, &hit.QualifiedName, &hit.Path, &hit.Language, &hit.LineStart, &hit.LineEnd, &hit.Excerpt, &hit.Score); err != nil {
			return nil, err
		}
		hit.Code = s.readSourceSnippet(hit.Path, hit.LineStart, hit.LineEnd)
		hits = append(hits, hit)
	}
	if err := docRows.Err(); err != nil {
		return nil, err
	}
	return hits, nil
}

func searchNodeFilters(opts SearchOptions) (string, []any) {
	var clauses []string
	var args []any
	if len(opts.Kinds) > 0 {
		placeholders := make([]string, 0, len(opts.Kinds))
		for _, kind := range opts.Kinds {
			kind = strings.ToLower(strings.TrimSpace(kind))
			if kind == "" {
				continue
			}
			placeholders = append(placeholders, "?")
			args = append(args, kind)
		}
		if len(placeholders) > 0 {
			clauses = append(clauses, "lower(nodes.kind) IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if len(opts.Languages) > 0 {
		placeholders := make([]string, 0, len(opts.Languages))
		for _, language := range opts.Languages {
			language = strings.ToLower(strings.TrimSpace(language))
			if language == "" {
				continue
			}
			placeholders = append(placeholders, "?")
			args = append(args, language)
		}
		if len(placeholders) > 0 {
			clauses = append(clauses, "lower(nodes.language) IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return "WHERE " + strings.Join(clauses, " AND "), args
}

func (s *Shard) readSourceSnippet(path string, lineStart, lineEnd int) string {
	path = strings.TrimSpace(path)
	if path == "" || lineStart <= 0 {
		return ""
	}
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return ""
	}
	lines := strings.Split(string(data), "\n")
	start := lineStart - 1
	end := lineEnd
	if end <= start {
		end = start + 5
	}
	if start >= len(lines) {
		return ""
	}
	if end > len(lines) {
		end = len(lines)
	}
	snippet := strings.Join(lines[start:end], "\n")
	const maxSnippetLen = 2048
	if len(snippet) > maxSnippetLen {
		snippet = snippet[:maxSnippetLen] + "..."
	}
	return snippet
}

func normalizeFTSQuery(query string) string {
	fields := strings.Fields(query)
	if len(fields) == 1 && !strings.ContainsAny(fields[0], "*\"()") {
		return fields[0] + "*"
	}
	return query
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
