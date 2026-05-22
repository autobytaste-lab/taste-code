package espressif

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

const (
	ServerName    = "espressif-docs-mcp"
	ServerCommand = "./bin/tastecode-espressif-docs-mcp"
	StatsResource = "espressif://documents/stats"
	DefaultDBPath = ".tastecode/espressif-documents.sqlite"
)

var MCPToolNames = []string{"espressif_search_docs", "espressif_get_doc", "espressif_stats"}

type Store struct {
	DBPath string
}

type Document map[string]any

func NewStore(dbPath string) Store {
	if strings.TrimSpace(dbPath) == "" {
		dbPath = DiscoverDBPath()
	}
	return Store{DBPath: expandPath(dbPath)}
}

func DiscoverDBPath() string {
	if env := os.Getenv("ESPRESSIF_DB_PATH"); strings.TrimSpace(env) != "" {
		return env
	}
	if workspace := os.Getenv("TASTECODE_WORKSPACE"); strings.TrimSpace(workspace) != "" {
		return filepath.Join(workspace, DefaultDBPath)
	}
	if workspace := os.Getenv("TASTECODE_CWD"); strings.TrimSpace(workspace) != "" {
		return filepath.Join(workspace, DefaultDBPath)
	}
	wd, err := os.Getwd()
	if err == nil {
		return filepath.Join(wd, DefaultDBPath)
	}
	return DefaultDBPath
}

func (s Store) open() (*sql.DB, error) {
	if !isFile(s.DBPath) {
		return nil, fmt.Errorf("database not found: %s; run espressif_docs action=synthesize first", s.DBPath)
	}
	db, err := sql.Open("sqlite", s.DBPath)
	if err != nil {
		return nil, err
	}
	return db, nil
}

func (s Store) Search(query string, limit int) ([]Document, error) {
	q := compact(query)
	if q == "" {
		return nil, errors.New("query is required")
	}
	limit = clampLimit(limit, 10)
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(`SELECT d.*, bm25(documents_fts) AS rank
		FROM documents_fts f JOIN documents d ON d.id = f.rowid
		WHERE documents_fts MATCH ?
		ORDER BY rank LIMIT ?`, q, limit)
	if err != nil {
		rows, err = fallbackSearch(db, q, limit)
		if err != nil {
			return nil, err
		}
	}
	defer rows.Close()
	docs, err := rowsToDocuments(rows)
	if err != nil {
		return nil, err
	}
	if len(docs) == 0 {
		fallbackRows, err := fallbackSearch(db, q, limit)
		if err != nil {
			return nil, err
		}
		defer fallbackRows.Close()
		return rowsToDocuments(fallbackRows)
	}
	return docs, nil
}

func fallbackSearch(db *sql.DB, query string, limit int) (*sql.Rows, error) {
	like := "%" + query + "%"
	return db.Query(`SELECT *, 0.0 AS rank FROM documents
		WHERE search_text LIKE ? ORDER BY release_date DESC LIMIT ?`, like, limit)
}

func (s Store) Get(id int64) (Document, error) {
	if id < 1 {
		return nil, errors.New("id is required")
	}
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query("SELECT * FROM documents WHERE id = ?", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	docs, err := rowsToDocuments(rows)
	if err != nil {
		return nil, err
	}
	if len(docs) == 0 {
		return nil, nil
	}
	return docs[0], nil
}

func (s Store) Stats() (map[string]any, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var total int
	if err := db.QueryRow("SELECT COUNT(*) FROM documents").Scan(&total); err != nil {
		return nil, err
	}
	series, err := groupedCounts(db, "product_series")
	if err != nil {
		return nil, err
	}
	docTypes, err := groupedCounts(db, "document_type")
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"db_path":              s.DBPath,
		"document_count":       total,
		"by_product_series":    series,
		"by_document_type":     docTypes,
		"mcp_server":           ServerName,
		"mcp_tools":            MCPToolNames,
		"ready_for_mcp_client": true,
	}, nil
}

func (s Store) Status() map[string]any {
	ready := isFile(s.DBPath)
	recovery := []string{}
	if !ready {
		recovery = append(recovery, "run espressif_docs with action=synthesize to build the SQLite database")
	}
	return map[string]any{
		"type":                 "espressif_docs_mcp_status",
		"db_path":              s.DBPath,
		"db_present":           ready,
		"server":               ServerName,
		"mcp_transport":        "stdio",
		"mcp_command":          ServerCommand,
		"mcp_tools":            MCPToolNames,
		"ready_for_mcp_client": ready,
		"recovery":             recovery,
	}
}

func groupedCounts(db *sql.DB, column string) (map[string]int, error) {
	allowed := map[string]bool{"product_series": true, "document_type": true}
	if !allowed[column] {
		return nil, fmt.Errorf("unsupported grouping column: %s", column)
	}
	rows, err := db.Query(fmt.Sprintf("SELECT %s, COUNT(*) AS n FROM documents GROUP BY %s ORDER BY n DESC", column, column))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var key string
		var count int
		if err := rows.Scan(&key, &count); err != nil {
			return nil, err
		}
		out[key] = count
	}
	return out, rows.Err()
}

func rowsToDocuments(rows *sql.Rows) ([]Document, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	docs := []Document{}
	for rows.Next() {
		values := make([]any, len(columns))
		scans := make([]any, len(columns))
		for i := range values {
			scans[i] = &values[i]
		}
		if err := rows.Scan(scans...); err != nil {
			return nil, err
		}
		doc := Document{}
		for i, col := range columns {
			doc[col] = normalizeValue(values[i])
		}
		docs = append(docs, doc)
	}
	return docs, rows.Err()
}

func normalizeValue(value any) any {
	switch v := value.(type) {
	case []byte:
		return string(v)
	default:
		return v
	}
}

func clampLimit(value, fallback int) int {
	if value <= 0 {
		value = fallback
	}
	if value < 1 {
		return 1
	}
	if value > 100 {
		return 100
	}
	return value
}

func compact(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func expandPath(path string) string {
	path = strings.TrimSpace(path)
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
		}
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func SortedKeys(values map[string]int) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
