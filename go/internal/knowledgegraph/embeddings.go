// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package knowledgegraph

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

const (
	defaultEmbeddingProvider   = "local-hash"
	defaultEmbeddingModel      = "lexical-v1"
	defaultEmbeddingDimensions = 128
	openAICompatibleProvider   = "openai-compatible"
	defaultEmbeddingBaseURL    = "http://127.0.0.1:1234/v1"
	openAICompatibleBatchSize  = 16
	maxEmbeddingSnippetChars   = 2400
	maxEmbeddingSnippetLines   = 120
)

// BuildEmbeddings builds the data needed by embeddings.
func BuildEmbeddings(root, provider, model string, dimensions int) (EmbeddingBuildResult, error) {
	return BuildEmbeddingsWithOptions(root, provider, model, "", dimensions)
}

// BuildEmbeddingsWithOptions builds the data needed by embeddings with options.
func BuildEmbeddingsWithOptions(root, provider, model, baseURL string, dimensions int) (EmbeddingBuildResult, error) {
	root, err := ResolveRoot(root)
	if err != nil {
		return EmbeddingBuildResult{}, err
	}
	if provider = strings.TrimSpace(provider); provider == "" {
		provider = defaultEmbeddingProvider
	}
	if model = strings.TrimSpace(model); model == "" {
		model = defaultEmbeddingModel
	}
	if provider != defaultEmbeddingProvider && provider != openAICompatibleProvider {
		return EmbeddingBuildResult{}, fmt.Errorf("embedding provider %q is not configured; supported providers: %q, %q", provider, defaultEmbeddingProvider, openAICompatibleProvider)
	}
	if dimensions <= 0 {
		dimensions = defaultEmbeddingDimensions
	}
	if dimensions < 16 {
		dimensions = 16
	}
	if dimensions > 1024 {
		dimensions = 1024
	}
	graph, err := LoadGraphDefault(root)
	if err != nil {
		return EmbeddingBuildResult{}, err
	}
	db, err := openGraphDB(root)
	if err != nil {
		return EmbeddingBuildResult{}, err
	}
	defer db.Close()
	if err := applySchema(db); err != nil {
		return EmbeddingBuildResult{}, err
	}
	tx, err := db.Begin()
	if err != nil {
		return EmbeddingBuildResult{}, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM node_embeddings WHERE provider = ? AND model = ?`, provider, model); err != nil {
		return EmbeddingBuildResult{}, err
	}
	stmt, err := tx.Prepare(`INSERT OR REPLACE INTO node_embeddings(node_id, provider, model, dimensions, vector, updated_at) VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return EmbeddingBuildResult{}, err
	}
	defer stmt.Close()

	now := unixNow()
	count := 0
	actualDimensions := dimensions
	sourceCache := newEmbeddingSourceCache(root)
	switch provider {
	case defaultEmbeddingProvider:
		for _, node := range graph.Nodes {
			vector := localHashEmbedding(sourceCache.nodeText(node), dimensions)
			if err := insertEmbeddingVector(stmt, node.ID, provider, model, vector, now); err != nil {
				return EmbeddingBuildResult{}, err
			}
			count++
		}
	case openAICompatibleProvider:
		client := newOpenAIEmbeddingClient(baseURL)
		for start := 0; start < len(graph.Nodes); start += openAICompatibleBatchSize {
			end := start + openAICompatibleBatchSize
			if end > len(graph.Nodes) {
				end = len(graph.Nodes)
			}
			texts := make([]string, 0, end-start)
			for _, node := range graph.Nodes[start:end] {
				texts = append(texts, sourceCache.nodeText(node))
			}
			vectors, err := client.embed(texts, model)
			if err != nil {
				return EmbeddingBuildResult{}, err
			}
			if len(vectors) != len(texts) {
				return EmbeddingBuildResult{}, fmt.Errorf("embedding provider returned %d vectors for %d inputs", len(vectors), len(texts))
			}
			for i, vector := range vectors {
				if len(vector) == 0 {
					return EmbeddingBuildResult{}, fmt.Errorf("embedding provider returned an empty vector for node %s", graph.Nodes[start+i].QualifiedName)
				}
				if count == 0 {
					actualDimensions = len(vector)
				}
				if err := insertEmbeddingVector(stmt, graph.Nodes[start+i].ID, provider, model, vector, now); err != nil {
					return EmbeddingBuildResult{}, err
				}
				count++
			}
		}
	}
	if err := setMetadata(tx, "embeddings_provider", provider); err != nil {
		return EmbeddingBuildResult{}, err
	}
	if err := setMetadata(tx, "embeddings_model", model); err != nil {
		return EmbeddingBuildResult{}, err
	}
	if provider == openAICompatibleProvider {
		if err := setMetadata(tx, "embeddings_base_url", normalizedEmbeddingBaseURL(baseURL)); err != nil {
			return EmbeddingBuildResult{}, err
		}
	}
	if err := setMetadata(tx, "embeddings_built_at", nowRFC3339()); err != nil {
		return EmbeddingBuildResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return EmbeddingBuildResult{}, err
	}
	return EmbeddingBuildResult{
		Root:       root,
		DBPath:     DefaultDBPath(root),
		Provider:   provider,
		Model:      model,
		Dimensions: actualDimensions,
		NodeCount:  count,
		BuiltAt:    nowRFC3339(),
	}, nil
}

// embeddingStatusForConfig implements the embedding status for config operation.
func embeddingStatusForConfig(root string, cfg Config, graphNodeCount int, graphStale bool) (EmbeddingStats, error) {
	embeddings := cfg.Embeddings
	provider := strings.TrimSpace(embeddings.Provider)
	if provider == "" {
		provider = defaultEmbeddingProvider
	}
	model := strings.TrimSpace(embeddings.Model)
	if model == "" {
		model = defaultEmbeddingModel
	}
	status := EmbeddingStats{
		Enabled:  embeddings.Enabled,
		Provider: provider,
		Model:    model,
	}
	if provider == openAICompatibleProvider {
		status.BaseURL = normalizedEmbeddingBaseURL(embeddings.BaseURL)
	}
	if !embeddings.Enabled {
		return status, nil
	}
	if _, err := os.Stat(DefaultDBPath(root)); err != nil {
		if os.IsNotExist(err) {
			status.Stale = true
			status.Reason = "missing"
			return status, nil
		}
		return status, err
	}
	db, err := sql.Open("sqlite", DefaultDBPath(root))
	if err != nil {
		return status, err
	}
	defer db.Close()
	var maxUpdated int64
	if err := db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(dimensions), 0), COALESCE(MAX(updated_at), 0)
		FROM node_embeddings
		WHERE provider = ? AND model = ?`, provider, model).Scan(&status.NodeCount, &status.Dimensions, &maxUpdated); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			status.Stale = true
			status.Reason = "missing"
			return status, nil
		}
		return status, err
	}
	status.Exists = status.NodeCount > 0
	if maxUpdated > 0 {
		status.BuiltAt = time.Unix(maxUpdated, 0).UTC().Format(time.RFC3339)
	}
	switch {
	case !status.Exists:
		status.Stale = true
		status.Reason = "missing"
	case graphStale:
		status.Stale = true
		status.Reason = "graph_stale"
	case graphNodeCount > 0 && status.NodeCount != graphNodeCount:
		status.Stale = true
		status.Reason = "partial"
	default:
		status.Stale = false
	}
	return status, nil
}

// SearchEmbeddings searches for embeddings.
func SearchEmbeddings(root, query, provider, model string, limit int) (EmbeddingSearchResult, error) {
	return SearchEmbeddingsWithOptions(root, query, provider, model, "", limit)
}

// SearchEmbeddingsWithOptions searches for embeddings with options.
func SearchEmbeddingsWithOptions(root, query, provider, model, baseURL string, limit int) (EmbeddingSearchResult, error) {
	root, err := ResolveRoot(root)
	if err != nil {
		return EmbeddingSearchResult{}, err
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return EmbeddingSearchResult{}, fmt.Errorf("query is required")
	}
	if provider = strings.TrimSpace(provider); provider == "" {
		provider = defaultEmbeddingProvider
	}
	if model = strings.TrimSpace(model); model == "" {
		model = defaultEmbeddingModel
	}
	if provider != defaultEmbeddingProvider && provider != openAICompatibleProvider {
		return EmbeddingSearchResult{}, fmt.Errorf("embedding provider %q is not configured; supported providers: %q, %q", provider, defaultEmbeddingProvider, openAICompatibleProvider)
	}
	if limit <= 0 {
		limit = 20
	}
	db, err := sql.Open("sqlite", DefaultDBPath(root))
	if err != nil {
		return EmbeddingSearchResult{}, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT
		n.id, n.kind, n.name, n.qualified_name, n.file_path, n.line_start, n.line_end,
		n.language, n.parent_name, n.signature, n.is_test, n.file_hash,
		e.dimensions, e.vector
	FROM node_embeddings e
	JOIN nodes n ON n.id = e.node_id
	WHERE e.provider = ? AND e.model = ?`, provider, model)
	if err != nil {
		return EmbeddingSearchResult{}, err
	}
	defer rows.Close()

	type scored struct {
		result SearchResult
		dim    int
	}
	scoredResults := []scored{}
	dimensions := 0
	var queryVector []float64
	for rows.Next() {
		var node Node
		var isTest int
		var vectorJSON string
		var dim int
		if err := rows.Scan(&node.ID, &node.Kind, &node.Name, &node.QualifiedName, &node.FilePath, &node.LineStart, &node.LineEnd, &node.Language, &node.ParentName, &node.Signature, &isTest, &node.FileHash, &dim, &vectorJSON); err != nil {
			return EmbeddingSearchResult{}, err
		}
		node.IsTest = isTest != 0
		var vector []float64
		if err := json.Unmarshal([]byte(vectorJSON), &vector); err != nil {
			continue
		}
		if dimensions == 0 {
			dimensions = dim
		}
		if queryVector == nil {
			queryVector, err = embeddingQueryVector(provider, model, baseURL, query, len(vector))
			if err != nil {
				return EmbeddingSearchResult{}, err
			}
		}
		score := cosineSimilarity(queryVector, vector)
		if lexicalScore, match := scoreNode(node, strings.ToLower(query)); lexicalScore > 0 {
			score += lexicalScore / 200
			scoredResults = append(scoredResults, scored{result: SearchResult{Node: node, Score: score, Match: "embedding+" + match}, dim: dim})
		} else {
			scoredResults = append(scoredResults, scored{result: SearchResult{Node: node, Score: score, Match: "embedding"}, dim: dim})
		}
	}
	if err := rows.Err(); err != nil {
		return EmbeddingSearchResult{}, err
	}
	sort.Slice(scoredResults, func(i, j int) bool {
		if scoredResults[i].result.Score == scoredResults[j].result.Score {
			return scoredResults[i].result.Node.QualifiedName < scoredResults[j].result.Node.QualifiedName
		}
		return scoredResults[i].result.Score > scoredResults[j].result.Score
	})
	if len(scoredResults) > limit {
		scoredResults = scoredResults[:limit]
	}
	results := make([]SearchResult, 0, len(scoredResults))
	for _, scored := range scoredResults {
		results = append(results, scored.result)
	}
	return EmbeddingSearchResult{
		Query:      query,
		Provider:   provider,
		Model:      model,
		Dimensions: dimensions,
		Results:    results,
		Count:      len(results),
	}, nil
}

// insertEmbeddingVector implements the insert embedding vector operation.
func insertEmbeddingVector(stmt *sql.Stmt, nodeID int, provider, model string, vector []float64, updatedAt int64) error {
	data, err := json.Marshal(vector)
	if err != nil {
		return err
	}
	_, err = stmt.Exec(nodeID, provider, model, len(vector), string(data), updatedAt)
	return err
}

// embeddingQueryVector implements the embedding query vector operation.
func embeddingQueryVector(provider, model, baseURL, query string, dimensions int) ([]float64, error) {
	switch provider {
	case defaultEmbeddingProvider:
		return localHashEmbedding(query, dimensions), nil
	case openAICompatibleProvider:
		vectors, err := newOpenAIEmbeddingClient(baseURL).embed([]string{query}, model)
		if err != nil {
			return nil, err
		}
		if len(vectors) != 1 || len(vectors[0]) == 0 {
			return nil, fmt.Errorf("embedding provider returned no query vector")
		}
		return vectors[0], nil
	default:
		return nil, fmt.Errorf("unsupported embedding provider %q", provider)
	}
}

type embeddingSourceCache struct {
	root  string
	files map[string][]string
}

// newEmbeddingSourceCache implements the new embedding source cache operation.
func newEmbeddingSourceCache(root string) *embeddingSourceCache {
	return &embeddingSourceCache{root: root, files: map[string][]string{}}
}

// embeddingSourceCache.nodeText implements the node text operation for the
// embeddingSourceCache receiver.
func (c *embeddingSourceCache) nodeText(node Node) string {
	parts := []string{
		"kind: " + node.Kind,
		"name: " + node.Name,
		"qualified_name: " + node.QualifiedName,
		"file_path: " + displayPath(c.root, node.FilePath),
		"language: " + node.Language,
	}
	if strings.TrimSpace(node.Signature) != "" {
		parts = append(parts, "signature: "+node.Signature)
	}
	if snippet := c.nodeSnippet(node); snippet != "" {
		parts = append(parts, "source:\n"+snippet)
	}
	return strings.Join(parts, "\n")
}

// embeddingSourceCache.nodeSnippet implements the node snippet operation for the
// embeddingSourceCache receiver.
func (c *embeddingSourceCache) nodeSnippet(node Node) string {
	if c == nil || strings.TrimSpace(node.FilePath) == "" {
		return ""
	}
	lines, ok := c.fileLines(node.FilePath)
	if !ok || len(lines) == 0 {
		return ""
	}
	start := 1
	end := len(lines)
	if node.LineStart > 0 {
		start = node.LineStart - 3
		if start < 1 {
			start = 1
		}
		end = node.LineEnd + 3
		if node.LineEnd < node.LineStart {
			end = node.LineStart + maxEmbeddingSnippetLines - 1
		}
	} else if len(lines) > maxEmbeddingSnippetLines {
		end = maxEmbeddingSnippetLines
	}
	if end > len(lines) {
		end = len(lines)
	}
	if end-start+1 > maxEmbeddingSnippetLines {
		end = start + maxEmbeddingSnippetLines - 1
	}
	if start > end || start > len(lines) {
		return ""
	}
	text := strings.TrimSpace(strings.Join(lines[start-1:end], "\n"))
	return truncateRunes(text, maxEmbeddingSnippetChars)
}

// embeddingSourceCache.fileLines implements the file lines operation for the
// embeddingSourceCache receiver.
func (c *embeddingSourceCache) fileLines(path string) ([]string, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, false
	}
	if c.root != "" {
		rel, relErr := filepath.Rel(c.root, abs)
		if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return nil, false
		}
	}
	if lines, ok := c.files[abs]; ok {
		return lines, len(lines) > 0
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		c.files[abs] = nil
		return nil, false
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	c.files[abs] = lines
	return lines, true
}

// localHashEmbedding implements the local hash embedding operation.
func localHashEmbedding(text string, dimensions int) []float64 {
	vector := make([]float64, dimensions)
	for _, token := range embeddingTokens(text) {
		hash := fnv.New64a()
		_, _ = hash.Write([]byte(token))
		sum := hash.Sum64()
		idx := int(sum % uint64(dimensions))
		sign := 1.0
		if (sum>>63)&1 == 1 {
			sign = -1
		}
		vector[idx] += sign
	}
	normalizeVector(vector)
	return vector
}

// embeddingTokens implements the embedding tokens operation.
func embeddingTokens(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$')
	})
}

// normalizeVector implements the normalize vector operation.
func normalizeVector(vector []float64) {
	sum := 0.0
	for _, v := range vector {
		sum += v * v
	}
	if sum == 0 {
		return
	}
	scale := 1 / math.Sqrt(sum)
	for i := range vector {
		vector[i] *= scale
	}
}

// cosineSimilarity implements the cosine similarity operation.
func cosineSimilarity(a, b []float64) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	total := 0.0
	for i := 0; i < n; i++ {
		total += a[i] * b[i]
	}
	return total
}

type openAIEmbeddingClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

type openAIEmbeddingRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type openAIEmbeddingResponse struct {
	Data  []openAIEmbeddingData `json:"data"`
	Error interface{}           `json:"error,omitempty"`
}

type openAIEmbeddingData struct {
	Index     int       `json:"index"`
	Embedding []float64 `json:"embedding"`
}

// newOpenAIEmbeddingClient implements the new open ai embedding client operation.
func newOpenAIEmbeddingClient(baseURL string) openAIEmbeddingClient {
	return openAIEmbeddingClient{
		baseURL: normalizedEmbeddingBaseURL(baseURL),
		apiKey:  firstNonEmptyEnv("TASTECODE_EMBEDDINGS_API_KEY", "OPENAI_API_KEY"),
		httpClient: &http.Client{
			Timeout: 10 * time.Minute,
		},
	}
}

// openAIEmbeddingClient.embed implements the embed operation for the openAIEmbeddingClient receiver.
func (c openAIEmbeddingClient) embed(inputs []string, model string) ([][]float64, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, fmt.Errorf("embedding model is required for %s", openAICompatibleProvider)
	}
	body, err := json.Marshal(openAIEmbeddingRequest{Model: model, Input: inputs})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(c.baseURL, "/")+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(c.apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(c.apiKey))
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("embedding provider returned HTTP %d: %s", resp.StatusCode, truncateString(string(data), 500))
	}
	var parsed openAIEmbeddingResponse
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, err
	}
	if parsed.Error != nil {
		errorData, _ := json.Marshal(parsed.Error)
		return nil, fmt.Errorf("embedding provider error: %s", truncateString(string(errorData), 500))
	}
	vectors := make([][]float64, len(inputs))
	for sequential, item := range parsed.Data {
		index := item.Index
		if index < 0 || index >= len(vectors) {
			index = sequential
		}
		if index >= 0 && index < len(vectors) {
			vectors[index] = item.Embedding
		}
	}
	return vectors, nil
}

// normalizedEmbeddingBaseURL implements the normalized embedding base url operation.
func normalizedEmbeddingBaseURL(baseURL string) string {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = firstNonEmptyEnv("TASTECODE_EMBEDDINGS_BASE_URL", "OPENAI_BASE_URL")
	}
	if baseURL == "" {
		baseURL = defaultEmbeddingBaseURL
	}
	return strings.TrimRight(baseURL, "/")
}

// firstNonEmptyEnv implements the first non empty env operation.
func firstNonEmptyEnv(names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			return value
		}
	}
	return ""
}

// truncateString implements the truncate string operation.
func truncateString(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

// truncateRunes implements the truncate runes operation.
func truncateRunes(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
