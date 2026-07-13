// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package knowledgegraph

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	_ "modernc.org/sqlite"
)

// LoadGraphDefault loads data for graph default.
func LoadGraphDefault(root string) (*Graph, error) {
	root, err := ResolveRoot(root)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(DefaultDBPath(root)); err == nil {
		return LoadGraphDB(root)
	}
	return LoadGraph(DefaultIndexPath(root))
}

// SaveGraphDB persists data for graph db.
func SaveGraphDB(root string, graph *Graph) error {
	if graph == nil {
		return fmt.Errorf("graph is nil")
	}
	db, err := openGraphDB(root)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := applySchema(db); err != nil {
		return err
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, stmt := range []string{
		"DELETE FROM nodes_fts",
		"DELETE FROM node_embeddings",
		"DELETE FROM edges",
		"DELETE FROM nodes",
		"DELETE FROM metadata",
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}

	nodeStmt, err := tx.Prepare(`INSERT INTO nodes (
		id, kind, name, qualified_name, file_path, line_start, line_end, language,
		parent_name, signature, is_test, file_hash, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer nodeStmt.Close()

	ftsStmt, err := tx.Prepare(`INSERT INTO nodes_fts(rowid, name, qualified_name, file_path, signature) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer ftsStmt.Close()

	now := unixNow()
	for _, node := range graph.Nodes {
		if _, err := nodeStmt.Exec(
			node.ID,
			node.Kind,
			node.Name,
			node.QualifiedName,
			node.FilePath,
			node.LineStart,
			node.LineEnd,
			node.Language,
			node.ParentName,
			node.Signature,
			boolToInt(node.IsTest),
			node.FileHash,
			now,
		); err != nil {
			return err
		}
		if _, err := ftsStmt.Exec(node.ID, node.Name, node.QualifiedName, node.FilePath, node.Signature); err != nil {
			return err
		}
	}

	edgeStmt, err := tx.Prepare(`INSERT INTO edges (
		id, kind, source_qualified, target_qualified, file_path, line,
		confidence, confidence_tier, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer edgeStmt.Close()
	for _, edge := range graph.Edges {
		if _, err := edgeStmt.Exec(
			edge.ID,
			edge.Kind,
			edge.SourceQualified,
			edge.TargetQualified,
			edge.FilePath,
			edge.Line,
			edge.Confidence,
			edge.ConfidenceTier,
			now,
		); err != nil {
			return err
		}
	}

	if err := setMetadata(tx, "schema_version", strconv.Itoa(graph.SchemaVersion)); err != nil {
		return err
	}
	if err := setMetadata(tx, "root", graph.Root); err != nil {
		return err
	}
	if err := setMetadata(tx, "built_at", graph.BuiltAt); err != nil {
		return err
	}
	if err := setMetadataJSON(tx, "languages", graph.Languages); err != nil {
		return err
	}
	if err := setMetadataJSON(tx, "file_hashes", graph.FileHashes); err != nil {
		return err
	}

	return tx.Commit()
}

// LoadGraphDB loads data for graph db.
func LoadGraphDB(root string) (*Graph, error) {
	root, err := ResolveRoot(root)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", DefaultDBPath(root))
	if err != nil {
		return nil, err
	}
	defer db.Close()

	graph := &Graph{
		SchemaVersion: SchemaVersion,
		Root:          root,
		Languages:     map[string]int{},
		FileHashes:    map[string]string{},
	}
	if value, ok, err := getMetadata(db, "schema_version"); err != nil {
		return nil, err
	} else if ok {
		if parsed, err := strconv.Atoi(value); err == nil {
			graph.SchemaVersion = parsed
		}
	}
	if value, ok, err := getMetadata(db, "root"); err != nil {
		return nil, err
	} else if ok {
		graph.Root = value
	}
	if value, ok, err := getMetadata(db, "built_at"); err != nil {
		return nil, err
	} else if ok {
		graph.BuiltAt = value
	}
	if err := getMetadataJSON(db, "languages", &graph.Languages); err != nil {
		return nil, err
	}
	if err := getMetadataJSON(db, "file_hashes", &graph.FileHashes); err != nil {
		return nil, err
	}

	nodeRows, err := db.Query(`SELECT id, kind, name, qualified_name, file_path, line_start, line_end, language, parent_name, signature, is_test, file_hash FROM nodes ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer nodeRows.Close()
	for nodeRows.Next() {
		var node Node
		var isTest int
		if err := nodeRows.Scan(
			&node.ID,
			&node.Kind,
			&node.Name,
			&node.QualifiedName,
			&node.FilePath,
			&node.LineStart,
			&node.LineEnd,
			&node.Language,
			&node.ParentName,
			&node.Signature,
			&isTest,
			&node.FileHash,
		); err != nil {
			return nil, err
		}
		node.IsTest = isTest != 0
		graph.Nodes = append(graph.Nodes, node)
	}
	if err := nodeRows.Err(); err != nil {
		return nil, err
	}

	edgeRows, err := db.Query(`SELECT id, kind, source_qualified, target_qualified, file_path, line, confidence, confidence_tier FROM edges ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer edgeRows.Close()
	for edgeRows.Next() {
		var edge Edge
		if err := edgeRows.Scan(
			&edge.ID,
			&edge.Kind,
			&edge.SourceQualified,
			&edge.TargetQualified,
			&edge.FilePath,
			&edge.Line,
			&edge.Confidence,
			&edge.ConfidenceTier,
		); err != nil {
			return nil, err
		}
		graph.Edges = append(graph.Edges, edge)
	}
	return graph, edgeRows.Err()
}

// SearchDB searches for db.
func SearchDB(root, query string, limit int) ([]SearchResult, error) {
	root, err := ResolveRoot(root)
	if err != nil {
		return nil, err
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("query is required")
	}
	if limit <= 0 {
		limit = 20
	}
	db, err := sql.Open("sqlite", DefaultDBPath(root))
	if err != nil {
		return nil, err
	}
	defer db.Close()

	ftsQuery := buildFTSQuery(query)
	if ftsQuery != "" {
		results, err := searchDBFTS(db, ftsQuery, strings.ToLower(query), limit)
		if err == nil && len(results) > 0 {
			return results, nil
		}
	}
	graph, err := LoadGraphDB(root)
	if err != nil {
		return nil, err
	}
	return searchGraphNodes(graph.Nodes, query, limit), nil
}

// searchDBFTS implements the search dbfts operation.
func searchDBFTS(db *sql.DB, ftsQuery, loweredQuery string, limit int) ([]SearchResult, error) {
	rows, err := db.Query(`SELECT
		n.id, n.kind, n.name, n.qualified_name, n.file_path, n.line_start, n.line_end,
		n.language, n.parent_name, n.signature, n.is_test, n.file_hash
	FROM nodes_fts
	JOIN nodes n ON n.id = nodes_fts.rowid
	WHERE nodes_fts MATCH ?
	ORDER BY rank
	LIMIT ?`, ftsQuery, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := []SearchResult{}
	for rows.Next() {
		var node Node
		var isTest int
		if err := rows.Scan(
			&node.ID,
			&node.Kind,
			&node.Name,
			&node.QualifiedName,
			&node.FilePath,
			&node.LineStart,
			&node.LineEnd,
			&node.Language,
			&node.ParentName,
			&node.Signature,
			&isTest,
			&node.FileHash,
		); err != nil {
			return nil, err
		}
		node.IsTest = isTest != 0
		score, match := scoreNode(node, loweredQuery)
		if score <= 0 {
			score = 25
			match = "fts"
		}
		results = append(results, SearchResult{Node: node, Score: score, Match: match})
	}
	return results, rows.Err()
}

// searchGraphNodes implements the search graph nodes operation.
func searchGraphNodes(nodes []Node, query string, limit int) []SearchResult {
	query = strings.ToLower(strings.TrimSpace(query))
	if limit <= 0 {
		limit = 20
	}
	results := make([]SearchResult, 0)
	for _, node := range nodes {
		score, match := scoreNode(node, query)
		if score <= 0 {
			continue
		}
		results = append(results, SearchResult{Node: node, Score: score, Match: match})
	}
	sortSearchResults(results)
	if len(results) > limit {
		results = results[:limit]
	}
	return results
}

// buildFTSQuery implements the build fts query operation.
func buildFTSQuery(query string) string {
	terms := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_')
	})
	unique := make([]string, 0, len(terms))
	seen := map[string]bool{}
	for _, term := range terms {
		if term == "" || seen[term] {
			continue
		}
		seen[term] = true
		unique = append(unique, term)
	}
	return strings.Join(unique, " OR ")
}

// openGraphDB implements the open graph db operation.
func openGraphDB(root string) (*sql.DB, error) {
	root, err := ResolveRoot(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(DefaultDBPath(root)), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", DefaultDBPath(root))
	if err != nil {
		return nil, err
	}
	for _, stmt := range []string{
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
		"PRAGMA foreign_keys = ON",
	} {
		if _, err := db.Exec(stmt); err != nil {
			db.Close()
			return nil, err
		}
	}
	return db, nil
}

// applySchema implements the apply schema operation.
func applySchema(db *sql.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS nodes (
			id INTEGER PRIMARY KEY,
			kind TEXT NOT NULL,
			name TEXT NOT NULL,
			qualified_name TEXT NOT NULL UNIQUE,
			file_path TEXT NOT NULL,
			line_start INTEGER DEFAULT 0,
			line_end INTEGER DEFAULT 0,
			language TEXT DEFAULT '',
			parent_name TEXT DEFAULT '',
			signature TEXT DEFAULT '',
			is_test INTEGER DEFAULT 0,
			file_hash TEXT DEFAULT '',
			extra TEXT DEFAULT '{}',
			updated_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS edges (
			id INTEGER PRIMARY KEY,
			kind TEXT NOT NULL,
			source_qualified TEXT NOT NULL,
			target_qualified TEXT NOT NULL,
			file_path TEXT NOT NULL,
			line INTEGER DEFAULT 0,
			confidence REAL DEFAULT 1.0,
			confidence_tier TEXT DEFAULT 'extracted',
			extra TEXT DEFAULT '{}',
			updated_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS metadata (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS node_embeddings (
			node_id INTEGER NOT NULL,
			provider TEXT NOT NULL,
			model TEXT NOT NULL,
			dimensions INTEGER NOT NULL,
			vector TEXT NOT NULL,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY(node_id, provider, model),
			FOREIGN KEY(node_id) REFERENCES nodes(id) ON DELETE CASCADE
		)`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS nodes_fts USING fts5(
			name,
			qualified_name,
			file_path,
			signature,
			tokenize='porter unicode61'
		)`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_file_path ON nodes(file_path)`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_kind ON nodes(kind)`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_qualified_name ON nodes(qualified_name)`,
		`CREATE INDEX IF NOT EXISTS idx_edges_source ON edges(source_qualified)`,
		`CREATE INDEX IF NOT EXISTS idx_edges_target ON edges(target_qualified)`,
		`CREATE INDEX IF NOT EXISTS idx_edges_kind ON edges(kind)`,
		`CREATE INDEX IF NOT EXISTS idx_edges_source_kind ON edges(source_qualified, kind)`,
		`CREATE INDEX IF NOT EXISTS idx_edges_target_kind ON edges(target_qualified, kind)`,
		`CREATE INDEX IF NOT EXISTS idx_node_embeddings_provider_model ON node_embeddings(provider, model)`,
	}
	for _, stmt := range statements {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	if err := migrateNodeEmbeddingsCompositeKey(db); err != nil {
		return err
	}
	return nil
}

// migrateNodeEmbeddingsCompositeKey implements the migrate node embeddings composite key operation.
func migrateNodeEmbeddingsCompositeKey(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(node_embeddings)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	nodeIDPrimaryKey := false
	primaryKeyColumns := 0
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull int
		var defaultValue interface{}
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		if pk > 0 {
			primaryKeyColumns++
			if name == "node_id" {
				nodeIDPrimaryKey = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !nodeIDPrimaryKey || primaryKeyColumns != 1 {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		`ALTER TABLE node_embeddings RENAME TO node_embeddings_old`,
		`CREATE TABLE node_embeddings (
			node_id INTEGER NOT NULL,
			provider TEXT NOT NULL,
			model TEXT NOT NULL,
			dimensions INTEGER NOT NULL,
			vector TEXT NOT NULL,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY(node_id, provider, model),
			FOREIGN KEY(node_id) REFERENCES nodes(id) ON DELETE CASCADE
			)`,
		`INSERT OR REPLACE INTO node_embeddings(node_id, provider, model, dimensions, vector, updated_at)
			 SELECT node_id, provider, model, dimensions, vector, updated_at FROM node_embeddings_old`,
		`DROP TABLE node_embeddings_old`,
		`CREATE INDEX IF NOT EXISTS idx_node_embeddings_provider_model ON node_embeddings(provider, model)`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// setMetadata implements the set metadata operation.
func setMetadata(tx *sql.Tx, key, value string) error {
	_, err := tx.Exec(`INSERT INTO metadata(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// setMetadataJSON implements the set metadata json operation.
func setMetadataJSON(tx *sql.Tx, key string, value interface{}) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return setMetadata(tx, key, string(data))
}

// getMetadata implements the get metadata operation.
func getMetadata(db *sql.DB, key string) (string, bool, error) {
	var value string
	err := db.QueryRow(`SELECT value FROM metadata WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

// getMetadataJSON implements the get metadata json operation.
func getMetadataJSON(db *sql.DB, key string, out interface{}) error {
	value, ok, err := getMetadata(db, key)
	if err != nil || !ok {
		return err
	}
	return json.Unmarshal([]byte(value), out)
}

// boolToInt implements the bool to int operation.
func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
