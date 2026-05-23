package espressif

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	_ "modernc.org/sqlite"
)

func TestStoreSearchStatsAndGet(t *testing.T) {
	dbPath := createTestDB(t)
	store := NewStore(dbPath)

	results, err := store.Search("datasheet", 1)
	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}
	if len(results) != 1 || results[0]["title"] != "ESP32-C3 Datasheet" {
		t.Fatalf("unexpected search results: %#v", results)
	}

	doc, err := store.Get(1)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if doc["product_series"] != "ESP32-C3" {
		t.Fatalf("unexpected document: %#v", doc)
	}

	stats, err := store.Stats()
	if err != nil {
		t.Fatalf("Stats returned error: %v", err)
	}
	if stats["document_count"] != 2 {
		t.Fatalf("unexpected stats: %#v", stats)
	}
}

func TestSearchHandlerReturnsJSON(t *testing.T) {
	store := NewStore(createTestDB(t))
	result, err := searchHandler(store)(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{"query": "ESP32-C3", "limit": float64(2)}}})
	if err != nil {
		t.Fatalf("searchHandler returned transport error: %v", err)
	}
	if result.IsError {
		t.Fatalf("searchHandler returned tool error: %#v", result)
	}
	payload := resultPayload(t, result)
	if payload["ok"] != true {
		t.Fatalf("unexpected payload: %#v", payload)
	}
	if len(payload["results"].([]any)) == 0 {
		t.Fatalf("expected search results: %#v", payload)
	}
}

func TestStatsResourceHandler(t *testing.T) {
	store := NewStore(createTestDB(t))
	contents, err := statsResourceHandler(store)(context.Background(), mcp.ReadResourceRequest{Params: mcp.ReadResourceParams{URI: StatsResource}})
	if err != nil {
		t.Fatalf("statsResourceHandler returned error: %v", err)
	}
	text, ok := contents[0].(mcp.TextResourceContents)
	if !ok {
		t.Fatalf("expected text resource, got %#v", contents[0])
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(text.Text), &payload); err != nil {
		t.Fatalf("invalid resource json: %v", err)
	}
	if payload["ok"] != true {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}

func createTestDB(t *testing.T) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "espressif-documents.sqlite")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()
	_, err = db.Exec(`
		CREATE TABLE documents (
		  id INTEGER PRIMARY KEY,
		  title TEXT NOT NULL,
		  body TEXT NOT NULL,
		  version TEXT NOT NULL,
		  release_date TEXT NOT NULL,
		  url TEXT NOT NULL,
		  product_series TEXT NOT NULL,
		  part_number TEXT NOT NULL,
		  document_type TEXT NOT NULL,
		  source_host TEXT NOT NULL,
		  search_text TEXT NOT NULL
		);
		CREATE VIRTUAL TABLE documents_fts USING fts5(
		  title, body, version, release_date, url, product_series, part_number, document_type,
		  content='documents', content_rowid='id'
		);
		INSERT INTO documents(id, title, body, version, release_date, url, product_series, part_number, document_type, source_host, search_text)
		VALUES
		(1, 'ESP32-C3 Datasheet', 'Specifications of ESP32-C3 chip series.', 'v2.4', '2026.05.08', 'https://example.com/esp32-c3.pdf', 'ESP32-C3', 'ESP32-C3', 'Datasheet & Errata', 'example.com', 'ESP32-C3 Datasheet Specifications datasheet'),
		(2, 'ESP-IDF User Guide for ESP32-C3', 'Programming guide for ESP32-C3 development.', 'latest', '2026.05.15', 'https://example.com/guide', 'ESP32-C3', 'ESP32-C3', 'Guide', 'example.com', 'ESP-IDF User Guide ESP32-C3 programming');
		INSERT INTO documents_fts(rowid, title, body, version, release_date, url, product_series, part_number, document_type)
		SELECT id, title, body, version, release_date, url, product_series, part_number, document_type FROM documents;
	`)
	if err != nil {
		t.Fatalf("seed sqlite: %v", err)
	}
	return dbPath
}

func resultPayload(t *testing.T, result *mcp.CallToolResult) map[string]any {
	t.Helper()
	if len(result.Content) == 0 {
		t.Fatal("empty result content")
	}
	text, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("expected text content, got %#v", result.Content[0])
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(text.Text), &payload); err != nil {
		t.Fatalf("invalid result json: %v", err)
	}
	return payload
}
