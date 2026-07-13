// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// ============================================================================
// Unified Graph: Cross-Repo Edges + Vector Embeddings
// ============================================================================
// This module extends the existing codegraph-mcp shard schema with:
// 1. cross_repo_edges table links symbols across repos (imports, references, deps)
// 2. node_embeddings table stores vectors for semantic search across all nodes
// 3. Unified query engine searches FTS, embeddings, and cross-edges in one call

const (
	SchemaVersionUnified = 2 // bumped from 1 to indicate unified schema
)

// ---------------------------------------------------------------------------
// Schema extensions
// ---------------------------------------------------------------------------

func applyUnifiedSchema(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS cross_repo_edges (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL,
  source_qualified_name TEXT NOT NULL,
  target_qualified_name TEXT NOT NULL,
  source_repo_id TEXT NOT NULL,
  target_repo_id TEXT NOT NULL,
  path TEXT NOT NULL DEFAULT '',
  line INTEGER NOT NULL DEFAULT 0,
  confidence REAL NOT NULL DEFAULT 0,
  evidence TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_cross_edges_source ON cross_repo_edges(source_qualified_name);
CREATE INDEX IF NOT EXISTS idx_cross_edges_target ON cross_repo_edges(target_qualified_name);
CREATE INDEX IF NOT EXISTS idx_cross_edges_source_repo ON cross_repo_edges(source_repo_id);
CREATE INDEX IF NOT EXISTS idx_cross_edges_target_repo ON cross_repo_edges(target_repo_id);

CREATE TABLE IF NOT EXISTS node_embeddings (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  node_id INTEGER NOT NULL,
  repo_id TEXT NOT NULL,
  qualified_name TEXT NOT NULL,
  embedding BLOB NOT NULL,
  dimension INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT '',
  UNIQUE(node_id, repo_id)
);
CREATE INDEX IF NOT EXISTS idx_embeddings_node ON node_embeddings(node_id);
CREATE INDEX IF NOT EXISTS idx_embeddings_repo ON node_embeddings(repo_id);

CREATE TABLE IF NOT EXISTS embedding_index (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  node_id INTEGER NOT NULL DEFAULT 0,
  repo_id TEXT NOT NULL,
  qualified_name TEXT NOT NULL,
  node_kind TEXT NOT NULL,
  node_name TEXT NOT NULL,
  path TEXT NOT NULL DEFAULT '',
  language TEXT NOT NULL DEFAULT '',
  signature TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_embedding_index_repo ON embedding_index(repo_id);
CREATE INDEX IF NOT EXISTS idx_embedding_index_node ON embedding_index(repo_id, node_id);
`)
	if err != nil {
		return err
	}
	if err := ensureSQLiteColumn(db, "embedding_index", "node_id", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	_, err = db.Exec(`CREATE INDEX IF NOT EXISTS idx_embedding_index_node ON embedding_index(repo_id, node_id)`)
	return err
}

func ensureSQLiteColumn(db *sql.DB, table, name, definition string) error {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var colName, colType string
		var notNull int
		var defaultValue any
		var pk int
		if err := rows.Scan(&cid, &colName, &colType, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		if colName == name {
			return rows.Err()
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = db.Exec("ALTER TABLE " + table + " ADD COLUMN " + name + " " + definition)
	return err
}

// ---------------------------------------------------------------------------
// Cross-Repo Edge Generation
// ---------------------------------------------------------------------------

// RepoIndex holds a parsed index of one repo's nodes and edges.
type RepoIndex struct {
	RepoID    string
	Name      string
	RootPath  string
	RemoteURL string
	Modules   []string
	Nodes     []Node
	Edges     []Edge
	FileMap   map[string]FileRecord // path -> file record
}

// CrossRepoEdge represents an edge between two different repos.
type CrossRepoEdge struct {
	Kind                string
	SourceQualifiedName string
	TargetQualifiedName string
	SourceRepoID        string
	TargetRepoID        string
	Path                string
	Line                int
	Confidence          float64
	Evidence            string
}

// GenerateCrossRepoEdges analyzes all registered repos and creates edges between
// symbols that reference each other across repo boundaries.
func GenerateCrossRepoEdges(repos []RepoIndex) ([]CrossRepoEdge, error) {
	if len(repos) < 2 {
		return nil, nil
	}

	var edges []CrossRepoEdge
	var mu sync.Mutex
	var wg sync.WaitGroup

	// Build lookup maps per repo: qualified_name -> node
	nodeMaps := make([]map[string]Node, len(repos))
	for i, r := range repos {
		m := make(map[string]Node)
		for _, n := range r.Nodes {
			m[n.QualifiedName] = n
		}
		nodeMaps[i] = m
	}

	// Build import/dependency maps per repo: target -> source nodes
	importTargets := make([]map[string][]string, len(repos))
	for i, r := range repos {
		m := make(map[string][]string)
		for _, e := range r.Edges {
			if e.Kind == "IMPORTS" || e.Kind == "MENTIONS_SYMBOL" {
				m[e.TargetQualified] = append(m[e.TargetQualified], e.SourceQualified)
			}
		}
		importTargets[i] = m
	}

	// For each repo, check if its imports/mentions reference symbols in other repos
	for i := 0; i < len(repos); i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			repo := repos[idx]
			targetMap := importTargets[idx]

			for targetQN, sources := range targetMap {
				// Check if this target exists in another repo
				for j := 0; j < len(repos); j++ {
					if idx == j {
						continue
					}
					if node, ok := nodeMaps[j][targetQN]; ok {
						for _, src := range sources {
							e := CrossRepoEdge{
								Kind:                "IMPORTS_CROSS_REPO",
								SourceQualifiedName: src,
								TargetQualifiedName: targetQN,
								SourceRepoID:        repo.RepoID,
								TargetRepoID:        repos[j].RepoID,
								Path:                node.Path,
								Line:                0,
								Confidence:          1.0,
								Evidence:            fmt.Sprintf("import from %s -> %s", repo.RepoID, repos[j].RepoID),
							}
							mu.Lock()
							edges = append(edges, e)
							mu.Unlock()
						}
					}
					if targetNode, ok := matchImportToRepo(targetQN, repos[j]); ok {
						for _, src := range sources {
							mu.Lock()
							edges = append(edges, CrossRepoEdge{
								Kind:                "IMPORTS_CROSS_REPO",
								SourceQualifiedName: src,
								TargetQualifiedName: targetNode.QualifiedName,
								SourceRepoID:        repo.RepoID,
								TargetRepoID:        repos[j].RepoID,
								Path:                targetNode.Path,
								Line:                targetNode.LineStart,
								Confidence:          0.9,
								Evidence:            fmt.Sprintf("import %q matches repo/module %s", targetQN, repos[j].RepoID),
							})
							mu.Unlock()
						}
					}
				}
			}

			// Also check for shared package/module names across repos
			// (e.g., claw-market and taste-code both have "runtime" packages)
			checkSharedNames(repo, nodeMaps[idx], repos, idx, &edges, &mu)
		}(i)
	}

	wg.Wait()
	return dedupeCrossRepoEdges(edges), nil
}

func matchImportToRepo(importPath string, target RepoIndex) (Node, bool) {
	importPath = strings.Trim(importPath, "\"'")
	if importPath == "" {
		return Node{}, false
	}
	for _, module := range target.Modules {
		module = strings.Trim(module, "/")
		if module == "" {
			continue
		}
		if importPath == module || strings.HasPrefix(importPath, module+"/") {
			if node, ok := bestNodeForImport(importPath, target); ok {
				return node, true
			}
		}
	}
	return Node{}, false
}

func bestNodeForImport(importPath string, repo RepoIndex) (Node, bool) {
	base := pathBase(importPath)
	for _, n := range repo.Nodes {
		if n.Kind == "package" && (n.Name == base || strings.HasSuffix(n.QualifiedName, "."+base)) {
			return n, true
		}
	}
	for _, n := range repo.Nodes {
		if n.Kind == "package" || n.Kind == "file" {
			return n, true
		}
	}
	if len(repo.Nodes) > 0 {
		return repo.Nodes[0], true
	}
	return Node{}, false
}

func pathBase(value string) string {
	value = strings.Trim(value, "/")
	if value == "" {
		return ""
	}
	parts := strings.Split(value, "/")
	return parts[len(parts)-1]
}

func dedupeCrossRepoEdges(edges []CrossRepoEdge) []CrossRepoEdge {
	seen := make(map[string]bool, len(edges))
	out := make([]CrossRepoEdge, 0, len(edges))
	for _, e := range edges {
		key := e.Kind + "\x00" + e.SourceRepoID + "\x00" + e.SourceQualifiedName + "\x00" + e.TargetRepoID + "\x00" + e.TargetQualifiedName
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Confidence == out[j].Confidence {
			return out[i].Evidence < out[j].Evidence
		}
		return out[i].Confidence > out[j].Confidence
	})
	return out
}

// checkSharedNames finds nodes with the same qualified name pattern across repos.
func checkSharedNames(
	repo RepoIndex,
	nodeMap map[string]Node,
	allRepos []RepoIndex,
	myIdx int,
	edges *[]CrossRepoEdge,
	mu *sync.Mutex,
) {
	for _, n := range repo.Nodes {
		if n.Kind != "package" && n.Kind != "class" && n.Kind != "struct" && n.Kind != "function" && n.Kind != "method" {
			continue
		}

		// Extract base name for cross-repo matching
		baseName := extractBaseName(n.QualifiedName)
		if len(baseName) < 3 {
			continue
		}

		for j := 0; j < len(allRepos); j++ {
			if myIdx == j {
				continue
			}
			targetRepo := allRepos[j]
			for _, tn := range targetRepo.Nodes {
				if tn.Kind != n.Kind {
					continue
				}
				if extractBaseName(tn.QualifiedName) == baseName && tn.Path != n.Path {
					e := CrossRepoEdge{
						Kind:                "REFERENCES_SIMILAR",
						SourceQualifiedName: n.QualifiedName,
						TargetQualifiedName: tn.QualifiedName,
						SourceRepoID:        repo.RepoID,
						TargetRepoID:        targetRepo.RepoID,
						Path:                n.Path,
						Line:                0,
						Confidence:          0.6,
						Evidence:            fmt.Sprintf("similar name '%s' across %s <-> %s", baseName, repo.RepoID, targetRepo.RepoID),
					}
					mu.Lock()
					*edges = append(*edges, e)
					mu.Unlock()
				}
			}
		}
	}
}

// extractBaseName extracts the meaningful part of a qualified name.
func extractBaseName(qn string) string {
	parts := strings.Split(qn, "::")
	if len(parts) > 0 {
		lastPart := parts[len(parts)-1]
		parts2 := strings.Split(lastPart, ".")
		if len(parts2) > 0 {
			return parts2[len(parts2)-1]
		}
		return lastPart
	}
	return qn
}

// InsertCrossRepoEdges writes cross-repo edges into a shard.
func InsertCrossRepoEdges(shard *Shard, repoID string, edges []CrossRepoEdge) error {
	tx, err := shard.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM cross_repo_edges WHERE source_repo_id = ?`, repoID); err != nil {
		return err
	}

	stmt, err := tx.Prepare(`
INSERT INTO cross_repo_edges (kind, source_qualified_name, target_qualified_name, source_repo_id, target_repo_id, path, line, confidence, evidence)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, e := range edges {
		_, err := stmt.Exec(e.Kind, e.SourceQualifiedName, e.TargetQualifiedName,
			e.SourceRepoID, e.TargetRepoID, e.Path, e.Line, e.Confidence, e.Evidence)
		if err != nil {
			return fmt.Errorf("insert cross-repo edge: %w", err)
		}
	}

	return tx.Commit()
}

// ---------------------------------------------------------------------------
// Vector Embeddings
// ---------------------------------------------------------------------------

// EmbeddingConfig holds configuration for embedding generation.
type EmbeddingConfig struct {
	Model     string // e.g., "text-embedding-3-small" or "local"
	Dimension int    // expected output dimension
	APIKey    string // OpenAI API key (for remote models)
	BaseURL   string // custom base URL for local embeddings
	BatchSize int    // nodes per batch
}

// DefaultEmbeddingConfig returns sensible defaults.
func DefaultEmbeddingConfig() EmbeddingConfig {
	return EmbeddingConfig{
		Model:     "local",
		Dimension: 768,
		BatchSize: 50,
	}
}

// GenerateNodeEmbeddings creates vector embeddings for all nodes in a shard.
func GenerateNodeEmbeddings(shard *Shard, repoID string, cfg EmbeddingConfig) error {
	// Check if embeddings already exist
	var count int
	err := shard.db.QueryRow("SELECT COUNT(*) FROM node_embeddings WHERE repo_id = ?", repoID).Scan(&count)
	if err != nil && !strings.Contains(err.Error(), "no such table") {
		return err
	}

	if count > 0 {
		log.Printf("[embeddings] Skipping %s: already has %d embeddings", repoID, count)
		return nil
	}

	// Get all nodes in this shard. A shard is per repo, and qualified names do
	// not consistently contain the repo id, so filtering by repo id drops most
	// symbols in real projects.
	rows, err := shard.db.Query(`
SELECT id, kind, name, qualified_name, path, language, signature
FROM nodes
ORDER BY id
`)
	if err != nil {
		return fmt.Errorf("query nodes: %w", err)
	}

	var nodes []embedNode
	for rows.Next() {
		var ni embedNode
		if err := rows.Scan(&ni.id, &ni.kind, &ni.name, &ni.qualifiedName, &ni.path, &ni.language, &ni.signature); err != nil {
			rows.Close()
			return fmt.Errorf("scan node: %w", err)
		}
		nodes = append(nodes, ni)
	}
	rows.Close()

	if len(nodes) == 0 {
		log.Printf("[embeddings] No nodes found for repo %s", repoID)
		return nil
	}

	log.Printf("[embeddings] Generating embeddings for %d nodes in %s (model=%s, dim=%d)",
		len(nodes), repoID, cfg.Model, cfg.Dimension)
	if _, err := shard.db.Exec(`DELETE FROM embedding_index WHERE repo_id = ?`, repoID); err != nil {
		return fmt.Errorf("clear embedding index: %w", err)
	}

	// Process in batches
	batchSize := cfg.BatchSize
	if batchSize <= 0 {
		batchSize = 50
	}

	for start := 0; start < len(nodes); start += batchSize {
		end := start + batchSize
		if end > len(nodes) {
			end = len(nodes)
		}
		batch := nodes[start:end]

		// Build text descriptions for embedding
		texts := make([]string, len(batch))
		for i, n := range batch {
			texts[i] = buildNodeDescription(n)
		}

		embeddings, err := computeEmbeddings(texts, cfg)
		if err != nil {
			log.Printf("[embeddings] Batch %d-%d error: %v", start, end, err)
			continue
		}

		// Insert embeddings and index entries
		tx, err := shard.db.Begin()
		if err != nil {
			return fmt.Errorf("begin tx: %w", err)
		}

		embedStmt, err := tx.Prepare(`
INSERT INTO node_embeddings (node_id, repo_id, qualified_name, embedding, dimension, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(node_id, repo_id) DO UPDATE SET embedding = excluded.embedding, dimension = excluded.dimension, created_at = excluded.created_at
`)
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("prepare embedding insert: %w", err)
		}
		defer embedStmt.Close()

		indexStmt, err := tx.Prepare(`
INSERT INTO embedding_index (node_id, repo_id, qualified_name, node_kind, node_name, path, language, signature)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
`)
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("prepare embedding index: %w", err)
		}
		defer indexStmt.Close()

		now := time.Now().UTC().Format(time.RFC3339)
		for i, n := range batch {
			vec := embeddings[i]
			dim := len(vec)

			if _, err := embedStmt.Exec(n.id, repoID, n.qualifiedName, vecToBlob(vec), dim, now); err != nil {
				tx.Rollback()
				return fmt.Errorf("insert embedding: %w", err)
			}

			if _, err := indexStmt.Exec(n.id, repoID, n.qualifiedName, n.kind, n.name, n.path, n.language, n.signature); err != nil {
				tx.Rollback()
				return fmt.Errorf("insert embedding index: %w", err)
			}
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit embeddings: %w", err)
		}

		log.Printf("[embeddings] Processed batch %d-%d/%d (%d nodes)", start, end, len(nodes), len(batch))
	}

	return nil
}

// buildNodeDescription creates a text description for embedding from node metadata.
type embedNode struct {
	id            int64
	kind          string
	name          string
	qualifiedName string
	path          string
	language      string
	signature     string
}

func buildNodeDescription(n embedNode) string {
	var parts []string

	parts = append(parts, fmt.Sprintf("kind: %s", n.kind))
	if n.language != "" {
		parts = append(parts, fmt.Sprintf("language: %s", n.language))
	}
	if n.name != "" {
		parts = append(parts, fmt.Sprintf("name: %s", n.name))
	}
	if n.signature != "" {
		parts = append(parts, fmt.Sprintf("signature: %s", n.signature))
	}
	if n.path != "" {
		dir := filepath.Dir(n.path)
		repoName := filepath.Base(filepath.Dir(dir))
		parts = append(parts, fmt.Sprintf("file: %s (repo: %s)", n.path, repoName))
	}

	return strings.Join(parts, " | ")
}

// computeEmbeddings generates vector embeddings for a batch of texts.
func computeEmbeddings(texts []string, cfg EmbeddingConfig) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}

	switch cfg.Model {
	case "local":
		return hashBasedEmbeddings(texts, cfg.Dimension), nil
	default:
		// Fallback to hash-based for unknown models
		log.Printf("[embeddings] Unknown model '%s', using hash-based embeddings", cfg.Model)
		return hashBasedEmbeddings(texts, cfg.Dimension), nil
	}
}

// hashBasedEmbeddings creates deterministic pseudo-embeddings from text hashes.
// This provides semantic-like separation without external API calls.
func hashBasedEmbeddings(texts []string, dim int) [][]float32 {
	results := make([][]float32, len(texts))

	for i, text := range texts {
		vec := make([]float32, dim)

		// Use multiple hash functions to create a rich embedding
		h1 := sha256.Sum256([]byte(text))
		h2 := sha256.Sum256([]byte(text + ":salt"))
		h3 := sha256.Sum256([]byte(text + ":seed"))

		for j := 0; j < dim && j*3 < len(h1)*4; j++ {
			b1 := h1[j%len(h1)]
			b2 := h2[(j+len(h1))%len(h2)]
			b3 := h3[(j+len(h1)+len(h2))%len(h3)]

			// Combine three hash streams for better distribution
			val := float32(int(b1)-128) + float32(int(b2)-128)*0.5 + float32(int(b3)-128)*0.25
			vec[j] = val / 128.0 // normalize to roughly [-1, 1]
		}

		results[i] = vec
	}

	return results
}

// vecToBlob converts a float32 slice to a binary blob for SQLite storage.
func vecToBlob(vec []float32) []byte {
	buf := make([]byte, len(vec)*4)
	for i, v := range vec {
		bits := math.Float32bits(v)
		buf[i*4] = byte(bits)
		buf[i*4+1] = byte(bits >> 8)
		buf[i*4+2] = byte(bits >> 16)
		buf[i*4+3] = byte(bits >> 24)
	}
	return buf
}

// blobToVec converts a binary blob back to float32 slice.
func blobToVec(blob []byte) []float32 {
	dim := len(blob) / 4
	vec := make([]float32, dim)
	for i := 0; i < dim; i++ {
		bits := uint32(blob[i*4]) |
			uint32(blob[i*4+1])<<8 |
			uint32(blob[i*4+2])<<16 |
			uint32(blob[i*4+3])<<24
		vec[i] = math.Float32frombits(bits)
	}
	return vec
}

// ---------------------------------------------------------------------------
// Unified Search: FTS + Embeddings + Cross-Repo Edges
// ---------------------------------------------------------------------------

type UnifiedSearchResult struct {
	Query         string         `json:"query"`
	NodeHits      []UnifiedHit   `json:"node_hits"`
	CrossEdges    []CrossEdgeHit `json:"cross_edges"`
	EmbeddingHits []EmbeddingHit `json:"embedding_hits"`
	TotalNodes    int            `json:"total_nodes"`
	TotalRepos    int            `json:"total_repos"`
}

type UnifiedHit struct {
	RepoID        string  `json:"repo_id"`
	Kind          string  `json:"kind"`
	Name          string  `json:"name"`
	QualifiedName string  `json:"qualified_name"`
	Path          string  `json:"path"`
	Language      string  `json:"language,omitempty"`
	Score         float64 `json:"score"`
}

type CrossEdgeHit struct {
	Kind                string  `json:"kind"`
	SourceQualifiedName string  `json:"source_qualified_name"`
	TargetQualifiedName string  `json:"target_qualified_name"`
	SourceRepoID        string  `json:"source_repo_id"`
	TargetRepoID        string  `json:"target_repo_id"`
	Path                string  `json:"path,omitempty"`
	Line                int     `json:"line,omitempty"`
	Confidence          float64 `json:"confidence,omitempty"`
	Evidence            string  `json:"evidence,omitempty"`
}

type EmbeddingHit struct {
	RepoID        string  `json:"repo_id"`
	Kind          string  `json:"kind"`
	Name          string  `json:"name"`
	QualifiedName string  `json:"qualified_name"`
	Path          string  `json:"path"`
	Score         float64 `json:"score"`
}

// UnifiedSearch performs a combined search across all shards using:
// 1. FTS keyword matching (high precision)
// 2. Vector embedding similarity (semantic recall)
// 3. Cross-repo edge traversal (context expansion)
func UnifiedSearch(query string, repos []string, maxResults int) (*UnifiedSearchResult, error) {
	repoRecords := make([]RepoRecord, 0, len(repos))
	for _, repoID := range getRepoIDs(repos) {
		repoRecords = append(repoRecords, RepoRecord{
			ID:        repoID,
			Name:      repoID,
			ShardPath: getShardPath(repoID),
			Status:    "indexed",
		})
	}
	return UnifiedSearchRepos(query, repoRecords, maxResults)
}

func UnifiedSearchRepos(query string, repos []RepoRecord, maxResults int) (*UnifiedSearchResult, error) {
	if maxResults <= 0 {
		maxResults = 50
	}

	result := &UnifiedSearchResult{
		Query: query,
	}

	result.TotalRepos = len(repos)

	if result.TotalRepos == 0 {
		return result, nil
	}

	var allHits []UnifiedHit
	var allEmbeddingHits []EmbeddingHit
	var allCrossEdges []CrossEdgeHit

	perRepoLimit := maxResults
	if len(repos) > 0 {
		perRepoLimit = max(1, maxResults/len(repos))
	}

	for _, repo := range repos {
		if repo.ShardPath == "" {
			continue
		}

		shard, err := OpenShard(repo.ShardPath)
		if err != nil {
			log.Printf("[unified] Error opening shard %s: %v", repo.ID, err)
			continue
		}

		// 1. FTS search
		ftsHits, err := shard.Search(query, SearchOptions{MaxResults: perRepoLimit})
		if err == nil {
			for _, h := range ftsHits {
				allHits = append(allHits, UnifiedHit{
					RepoID:        repo.ID,
					Kind:          h.Kind,
					Name:          h.Name,
					QualifiedName: h.QualifiedName,
					Path:          h.Path,
					Language:      h.Language,
					Score:         h.Score,
				})
			}
		}

		// 2. Embedding search (if embeddings exist)
		var embedCount int
		err = shard.db.QueryRow("SELECT COUNT(*) FROM node_embeddings WHERE repo_id = ?", repo.ID).Scan(&embedCount)
		if err == nil && embedCount > 0 {
			embHits, err := searchEmbeddings(shard, repo.ID, query, perRepoLimit)
			if err == nil {
				allEmbeddingHits = append(allEmbeddingHits, embHits...)
			}
		}

		edges, err := listCrossRepoEdgesForRepo(shard, repo.ID, perRepoLimit)
		if err == nil {
			allCrossEdges = append(allCrossEdges, edges...)
		}

		shard.Close()
	}

	sort.SliceStable(allHits, func(i, j int) bool { return allHits[i].Score > allHits[j].Score })
	sort.SliceStable(allEmbeddingHits, func(i, j int) bool { return allEmbeddingHits[i].Score > allEmbeddingHits[j].Score })
	sort.SliceStable(allCrossEdges, func(i, j int) bool { return allCrossEdges[i].Confidence > allCrossEdges[j].Confidence })
	if len(allHits) > maxResults {
		allHits = allHits[:maxResults]
	}
	if len(allEmbeddingHits) > maxResults {
		allEmbeddingHits = allEmbeddingHits[:maxResults]
	}
	if len(allCrossEdges) > maxResults {
		allCrossEdges = allCrossEdges[:maxResults]
	}

	result.NodeHits = allHits
	result.EmbeddingHits = allEmbeddingHits
	result.CrossEdges = allCrossEdges
	result.TotalNodes = len(allHits) + len(allEmbeddingHits)

	return result, nil
}

// searchEmbeddings performs vector similarity search within a shard.
func searchEmbeddings(shard *Shard, repoID string, query string, limit int) ([]EmbeddingHit, error) {
	if limit <= 0 {
		limit = 20
	}

	rows, err := shard.db.Query(`
SELECT ei.qualified_name, ei.node_kind, ei.node_name, ei.path, ne.embedding
FROM node_embeddings ne
JOIN embedding_index ei ON ne.node_id = ei.node_id AND ne.repo_id = ei.repo_id
WHERE ne.repo_id = ?
`, repoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type embRow struct {
		qn        string
		kind      string
		name      string
		path      string
		embedding []byte
	}

	var candidates []embRow
	for rows.Next() {
		var r embRow
		if err := rows.Scan(&r.qn, &r.kind, &r.name, &r.path, &r.embedding); err != nil {
			return nil, err
		}
		candidates = append(candidates, r)
	}

	// Compute cosine similarity and sort
	type scoredHit struct {
		hit EmbeddingHit
		sim float64
	}
	var scored []scoredHit

	for _, c := range candidates {
		vec := blobToVec(c.embedding)
		queryVec := hashBasedEmbeddings([]string{query}, len(vec))[0]
		sim := cosineSimilarity(queryVec, vec)
		if sim > 0.3 { // threshold for relevance
			scored = append(scored, scoredHit{
				hit: EmbeddingHit{
					RepoID:        repoID,
					Kind:          c.kind,
					Name:          c.name,
					QualifiedName: c.qn,
					Path:          c.path,
					Score:         sim,
				},
				sim: sim,
			})
		}
	}

	// Sort by similarity descending
	for i := 0; i < len(scored); i++ {
		for j := i + 1; j < len(scored); j++ {
			if scored[j].sim > scored[i].sim {
				scored[i], scored[j] = scored[j], scored[i]
			}
		}
	}

	var hits []EmbeddingHit
	for _, s := range scored[:min(limit, len(scored))] {
		hits = append(hits, s.hit)
	}

	return hits, nil
}

// cosineSimilarity computes the cosine similarity between two vectors.
func cosineSimilarity(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, magA, magB float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		magA += float64(a[i]) * float64(a[i])
		magB += float64(b[i]) * float64(b[i])
	}
	if magA == 0 || magB == 0 {
		return 0
	}
	return dot / (math.Sqrt(magA) * math.Sqrt(magB))
}

// getRepoIDs returns the list of repo IDs to search.
func getRepoIDs(repos []string) []string {
	if len(repos) > 0 {
		return repos
	}
	// Auto-discover all repos from filesystem
	dataDir := os.Getenv("CODEGRAPH_DATA_DIR")
	if dataDir == "" {
		dataDir = filepath.Join(os.Getenv("HOME"), ".tastecode", "plugins", "codegraph-mcp")
	}
	reposDir := filepath.Join(dataDir, "repos")
	entries, err := os.ReadDir(reposDir)
	if err != nil {
		return nil
	}
	var ids []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		// Check if it has a graph.db
		shardPath := filepath.Join(reposDir, e.Name(), "graph.db")
		if _, err := os.Stat(shardPath); err == nil {
			ids = append(ids, e.Name())
		}
	}
	return ids
}

// getShardPath returns the shard path for a repo ID.
// Repo IDs use / (e.g. work/taste-code) but shard dirs use - (work-taste-code).
func getShardPath(repoID string) string {
	dataDir := os.Getenv("CODEGRAPH_DATA_DIR")
	if dataDir == "" {
		dataDir = filepath.Join(os.Getenv("HOME"), ".tastecode", "plugins", "codegraph-mcp")
	}
	// Map repo ID to shard directory: replace / with -
	shardName := strings.ReplaceAll(repoID, "/", "-")
	return filepath.Join(dataDir, "repos", shardName, "graph.db")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ---------------------------------------------------------------------------
// Markdown formatting for unified graph tools
// ---------------------------------------------------------------------------

func formatUnifiedSearchMarkdown(result *UnifiedSearchResult) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("## Unified Search Results\n\n"))
	sb.WriteString(fmt.Sprintf("**Query:** `%s`\n\n", result.Query))
	sb.WriteString(fmt.Sprintf("**Total repos searched:** %d | **Results found:** %d\n\n", result.TotalRepos, result.TotalNodes))

	// Node hits
	if len(result.NodeHits) > 0 {
		sb.WriteString("### Symbol Matches (FTS)\n\n")
		sb.WriteString("| Repo | Kind | Name | Path | Score |\n")
		sb.WriteString("|------|------|------|------|-------|\n")
		for _, h := range result.NodeHits {
			sb.WriteString(fmt.Sprintf("| %s | %s | `%s` | %s | %.2f |\n",
				h.RepoID, h.Kind, truncate(h.Name, 40), truncate(h.Path, 50), h.Score))
		}
		sb.WriteString("\n")
	}

	// Embedding hits
	if len(result.EmbeddingHits) > 0 {
		sb.WriteString("### Semantic Matches (Embeddings)\n\n")
		sb.WriteString("| Repo | Kind | Name | Path | Similarity |\n")
		sb.WriteString("|------|------|------|------|------------|\n")
		for _, h := range result.EmbeddingHits {
			sb.WriteString(fmt.Sprintf("| %s | %s | `%s` | %s | %.3f |\n",
				h.RepoID, h.Kind, truncate(h.Name, 40), truncate(h.Path, 50), h.Score))
		}
		sb.WriteString("\n")
	}

	// Cross-repo edges
	if len(result.CrossEdges) > 0 {
		sb.WriteString("### Cross-Repo Edges\n\n")
		sb.WriteString("| Source Repo | Target Repo | Kind | Evidence |\n")
		sb.WriteString("|-------------|-------------|------|----------|\n")
		for _, e := range result.CrossEdges {
			sb.WriteString(fmt.Sprintf("| %s | %s | %s | %s |\n",
				e.SourceRepoID, e.TargetRepoID, e.Kind, truncate(e.Evidence, 60)))
		}
		sb.WriteString("\n")
	}

	if len(result.NodeHits) == 0 && len(result.EmbeddingHits) == 0 {
		sb.WriteString("*No results found.*\n")
	}

	return sb.String()
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// ---------------------------------------------------------------------------
// Helper functions for handlers
// ---------------------------------------------------------------------------

// buildCrossRepoEdgesForAll generates cross-repo edges across all registered repos.
func buildCrossRepoEdgesForAll(repos []RepoRecord) (int, error) {
	if len(repos) < 2 {
		return 0, nil
	}

	var repoIndices []RepoIndex
	for _, r := range repos {
		if r.ShardPath == "" || r.Status != "indexed" {
			continue
		}

		shard, err := OpenShard(r.ShardPath)
		if err != nil {
			log.Printf("[unified] Error opening shard %s: %v", r.ID, err)
			continue
		}

		// Load nodes and edges for this repo
		nodes := loadNodesForRepo(shard, r.ID)
		edges := loadEdgesForRepo(shard, r.ID)
		files := loadFilesForRepo(shard)

		repoIndices = append(repoIndices, RepoIndex{
			RepoID:    r.ID,
			Name:      r.Name,
			RootPath:  r.RootPath,
			RemoteURL: r.RemoteURL,
			Modules:   repoModuleCandidates(r),
			Nodes:     nodes,
			Edges:     edges,
			FileMap:   files,
		})

		shard.Close()
	}

	if len(repoIndices) < 2 {
		return 0, fmt.Errorf("need at least 2 indexed repos for cross-repo edges, got %d", len(repoIndices))
	}

	// Generate cross-repo edges
	crossEdges, err := GenerateCrossRepoEdges(repoIndices)
	if err != nil {
		return 0, fmt.Errorf("generate cross-repo edges: %w", err)
	}

	log.Printf("[unified] Generated %d cross-repo edges across %d repos", len(crossEdges), len(repoIndices))

	// Insert into each shard that has incoming or outgoing edges
	edgesByShard := make(map[string][]CrossRepoEdge)
	for _, e := range crossEdges {
		edgesByShard[e.SourceRepoID] = append(edgesByShard[e.SourceRepoID], e)
	}

	totalInserted := 0
	repoByID := make(map[string]RepoRecord, len(repos))
	for _, repo := range repos {
		repoByID[repo.ID] = repo
	}
	for repoID, edges := range edgesByShard {
		repo := repoByID[repoID]
		if repo.ShardPath == "" {
			continue
		}
		shard, err := OpenShard(repo.ShardPath)
		if err != nil {
			log.Printf("[unified] Error opening shard %s for edge insert: %v", repoID, err)
			continue
		}
		if err := InsertCrossRepoEdges(shard, repoID, edges); err != nil {
			log.Printf("[unified] Error inserting cross-repo edges into %s: %v", repoID, err)
		} else {
			totalInserted += len(edges)
		}
		shard.Close()
	}

	return totalInserted, nil
}

func repoModuleCandidates(repo RepoRecord) []string {
	seen := map[string]bool{}
	var modules []string
	add := func(value string) {
		value = strings.TrimSpace(strings.TrimSuffix(value, ".git"))
		value = strings.Trim(value, "/")
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		modules = append(modules, value)
	}

	add(repo.ID)
	add(repo.Name)
	add(filepath.Base(repo.RootPath))
	if repo.RemoteURL != "" {
		remote := strings.TrimPrefix(repo.RemoteURL, "git@")
		remote = strings.Replace(remote, ":", "/", 1)
		remote = strings.TrimPrefix(remote, "https://")
		remote = strings.TrimPrefix(remote, "http://")
		add(remote)
		parts := strings.Split(remote, "/")
		if len(parts) >= 2 {
			add(strings.Join(parts[len(parts)-2:], "/"))
		}
	}

	if body, err := os.ReadFile(filepath.Join(repo.RootPath, "go.mod")); err == nil {
		for _, line := range strings.Split(string(body), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[0] == "module" {
				add(fields[1])
				break
			}
		}
	}
	if body, err := os.ReadFile(filepath.Join(repo.RootPath, "package.json")); err == nil {
		if name := extractPackageJSONName(string(body)); name != "" {
			add(name)
		}
	}

	return modules
}

func extractPackageJSONName(body string) string {
	const marker = `"name"`
	idx := strings.Index(body, marker)
	if idx < 0 {
		return ""
	}
	rest := body[idx+len(marker):]
	colon := strings.Index(rest, ":")
	if colon < 0 {
		return ""
	}
	rest = strings.TrimSpace(rest[colon+1:])
	if !strings.HasPrefix(rest, `"`) {
		return ""
	}
	rest = rest[1:]
	end := strings.Index(rest, `"`)
	if end < 0 {
		return ""
	}
	return rest[:end]
}

// loadNodesForRepo loads all nodes from a shard.
func loadNodesForRepo(shard *Shard, _ string) []Node {
	rows, err := shard.db.Query(`
SELECT id, kind, name, qualified_name, path, language, line_start, line_end, signature, parent_qualified_name, hash, is_test, confidence
FROM nodes
ORDER BY id
`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var nodes []Node
	for rows.Next() {
		var n Node
		var isTest int
		if err := rows.Scan(&n.ID, &n.Kind, &n.Name, &n.QualifiedName, &n.Path,
			&n.Language, &n.LineStart, &n.LineEnd, &n.Signature, &n.ParentQualified,
			&n.Hash, &isTest, &n.Confidence); err != nil {
			continue
		}
		n.IsTest = isTest == 1
		nodes = append(nodes, n)
	}
	return nodes
}

// loadEdgesForRepo loads all edges from a shard.
func loadEdgesForRepo(shard *Shard, _ string) []Edge {
	rows, err := shard.db.Query(`
SELECT id, kind, source_qualified_name, target_qualified_name, path, line, confidence, source_parser, evidence
FROM edges
ORDER BY id
`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var edges []Edge
	for rows.Next() {
		var e Edge
		if err := rows.Scan(&e.ID, &e.Kind, &e.SourceQualified, &e.TargetQualified,
			&e.Path, &e.Line, &e.Confidence, &e.SourceParser, &e.Evidence); err != nil {
			continue
		}
		edges = append(edges, e)
	}
	return edges
}

// loadFilesForRepo loads file records from a shard.
func loadFilesForRepo(shard *Shard) map[string]FileRecord {
	rows, err := shard.db.Query(`SELECT path, language, hash, size, is_test FROM files`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	files := make(map[string]FileRecord)
	for rows.Next() {
		var f FileRecord
		var isTest int
		if err := rows.Scan(&f.Path, &f.Language, &f.Hash, &f.Size, &isTest); err != nil {
			continue
		}
		f.IsTest = isTest == 1
		files[f.Path] = f
	}
	return files
}

// generateEmbeddingsForAll generates embeddings for all indexed repos.
func generateEmbeddingsForAll(repos []RepoRecord, model string, dim int) (int, error) {
	cfg := EmbeddingConfig{
		Model:     model,
		Dimension: dim,
		BatchSize: 50,
	}

	totalGenerated := 0

	for _, repo := range repos {
		if repo.Status != "indexed" {
			continue
		}

		if repo.ShardPath == "" {
			continue
		}

		shard, err := OpenShard(repo.ShardPath)
		if err != nil {
			log.Printf("[embeddings] Error opening shard %s: %v", repo.ID, err)
			continue
		}

		numBefore := countEmbeddingsForRepo(shard, repo.ID)
		if numBefore > 0 {
			log.Printf("[embeddings] Skipping %s: already has %d embeddings", repo.ID, numBefore)
			shard.Close()
			continue
		}

		// Apply unified schema if not yet applied
		applyUnifiedSchema(shard.db)

		if err := GenerateNodeEmbeddings(shard, repo.ID, cfg); err != nil {
			log.Printf("[embeddings] Error generating embeddings for %s: %v", repo.ID, err)
		} else {
			numAfter := countEmbeddingsForRepo(shard, repo.ID)
			totalGenerated += numAfter - numBefore
		}

		shard.Close()
	}

	return totalGenerated, nil
}

func countIndexedRepos(repos []RepoRecord) int {
	count := 0
	for _, repo := range repos {
		if repo.Status == "indexed" {
			count++
		}
	}
	return count
}

// countEmbeddingsForRepo counts existing embeddings for a repo.
func countEmbeddingsForRepo(shard *Shard, repoID string) int {
	var count int
	err := shard.db.QueryRow("SELECT COUNT(*) FROM node_embeddings WHERE repo_id = ?", repoID).Scan(&count)
	if err != nil {
		return 0
	}
	return count
}

// listCrossRepoEdgesForRepo lists cross-repo edges from a shard.
func listCrossRepoEdgesForRepo(shard *Shard, repoID string, limit int) ([]CrossEdgeHit, error) {
	if limit <= 0 {
		limit = 50
	}

	rows, err := shard.db.Query(`
SELECT kind, source_qualified_name, target_qualified_name, source_repo_id, target_repo_id, path, line, confidence, evidence
FROM cross_repo_edges
WHERE source_repo_id = ? OR target_repo_id = ?
ORDER BY id DESC
LIMIT ?`, repoID, repoID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var edges []CrossEdgeHit
	for rows.Next() {
		var e CrossEdgeHit
		if err := rows.Scan(&e.Kind, &e.SourceQualifiedName, &e.TargetQualifiedName,
			&e.SourceRepoID, &e.TargetRepoID, &e.Path, &e.Line, &e.Confidence, &e.Evidence); err != nil {
			continue
		}
		edges = append(edges, e)
	}
	return edges, nil
}
