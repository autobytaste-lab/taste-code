package runtime

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const runtimeSQLiteFileName = "runtime.sqlite"

// RuntimeSQLiteStore persists small runtime state that should survive process
// restarts instead of living only in in-memory maps.
type RuntimeSQLiteStore struct {
	db *sql.DB
}

type RuntimeUIErrorRecord struct {
	ID        string
	Kind      string
	Message   string
	Stack     string
	Library   string
	Context   string
	ChatID    string
	Route     string
	UserAgent string
	Timestamp string
}

// DefaultRuntimeSQLitePath implements the default runtime sq lite path operation.
func DefaultRuntimeSQLitePath(workspaceRoot string) string {
	root := strings.TrimSpace(workspaceRoot)
	if root == "" {
		if cwd, err := os.Getwd(); err == nil {
			root = cwd
		}
	}
	return filepath.Join(root, ".tastecode", runtimeSQLiteFileName)
}

// OpenRuntimeSQLiteStore opens runtime sq lite store.
func OpenRuntimeSQLiteStore(path string) (*RuntimeSQLiteStore, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("sqlite path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create runtime sqlite dir: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	store := &RuntimeSQLiteStore{db: db}
	if err := store.applySchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

// RuntimeSQLiteStore.Close closes resources used by close for the RuntimeSQLiteStore receiver.
func (s *RuntimeSQLiteStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// RuntimeSQLiteStore.PutValue implements the put value operation for the RuntimeSQLiteStore receiver.
func (s *RuntimeSQLiteStore) PutValue(scope, key, value string) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("runtime sqlite store is nil")
	}
	scope = strings.TrimSpace(scope)
	key = strings.TrimSpace(key)
	if scope == "" || key == "" {
		return fmt.Errorf("scope and key are required")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.Exec(`INSERT INTO runtime_values(scope, key, value, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(scope, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, scope, key, value, now)
	return err
}

// RuntimeSQLiteStore.GetValue returns value for the RuntimeSQLiteStore receiver.
func (s *RuntimeSQLiteStore) GetValue(scope, key string) (string, bool, error) {
	if s == nil || s.db == nil {
		return "", false, fmt.Errorf("runtime sqlite store is nil")
	}
	var value string
	err := s.db.QueryRow(`SELECT value FROM runtime_values WHERE scope = ? AND key = ?`, strings.TrimSpace(scope), strings.TrimSpace(key)).Scan(&value)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

// RuntimeSQLiteStore.DeleteValue deletes value for the RuntimeSQLiteStore receiver.
func (s *RuntimeSQLiteStore) DeleteValue(scope, key string) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("runtime sqlite store is nil")
	}
	_, err := s.db.Exec(`DELETE FROM runtime_values WHERE scope = ? AND key = ?`, strings.TrimSpace(scope), strings.TrimSpace(key))
	return err
}

// RuntimeSQLiteStore.InsertUIError implements the insert ui error operation for the
// RuntimeSQLiteStore receiver.
func (s *RuntimeSQLiteStore) InsertUIError(record RuntimeUIErrorRecord) (RuntimeUIErrorRecord, error) {
	if s == nil || s.db == nil {
		return RuntimeUIErrorRecord{}, fmt.Errorf("runtime sqlite store is nil")
	}
	if strings.TrimSpace(record.Message) == "" {
		return RuntimeUIErrorRecord{}, fmt.Errorf("message is required")
	}
	if strings.TrimSpace(record.Timestamp) == "" {
		record.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	result, err := s.db.Exec(`INSERT INTO ui_errors(kind, message, stack, library, context, chat_id, route, user_agent, timestamp)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		record.Kind,
		record.Message,
		record.Stack,
		record.Library,
		record.Context,
		record.ChatID,
		record.Route,
		record.UserAgent,
		record.Timestamp,
	)
	if err != nil {
		return RuntimeUIErrorRecord{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return RuntimeUIErrorRecord{}, err
	}
	record.ID = fmt.Sprintf("ui-error-%d", id)
	return record, nil
}

// RuntimeSQLiteStore.ListUIErrors lists ui errors for the RuntimeSQLiteStore receiver.
func (s *RuntimeSQLiteStore) ListUIErrors(limit int) ([]RuntimeUIErrorRecord, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("runtime sqlite store is nil")
	}
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT id, kind, message, stack, library, context, chat_id, route, user_agent, timestamp
FROM ui_errors ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := []RuntimeUIErrorRecord{}
	for rows.Next() {
		var rowID int64
		var record RuntimeUIErrorRecord
		if err := rows.Scan(&rowID, &record.Kind, &record.Message, &record.Stack, &record.Library, &record.Context, &record.ChatID, &record.Route, &record.UserAgent, &record.Timestamp); err != nil {
			return nil, err
		}
		record.ID = fmt.Sprintf("ui-error-%d", rowID)
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for left, right := 0, len(records)-1; left < right; left, right = left+1, right-1 {
		records[left], records[right] = records[right], records[left]
	}
	return records, nil
}

// RuntimeSQLiteStore.DrainUIErrors implements the drain ui errors operation for the
// RuntimeSQLiteStore receiver.
func (s *RuntimeSQLiteStore) DrainUIErrors(limit int) ([]RuntimeUIErrorRecord, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("runtime sqlite store is nil")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	records, ids, err := selectUIErrorsForDrain(tx, limit)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, err := tx.Exec(`DELETE FROM ui_errors WHERE id = ?`, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return records, nil
}

// RuntimeSQLiteStore.applySchema implements the apply schema operation for the
// RuntimeSQLiteStore receiver.
func (s *RuntimeSQLiteStore) applySchema() error {
	if _, err := s.db.Exec(`PRAGMA journal_mode = WAL`); err != nil {
		return err
	}
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS runtime_values (
	scope TEXT NOT NULL,
	key TEXT NOT NULL,
	value TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	PRIMARY KEY(scope, key)
)`); err != nil {
		return err
	}
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS ui_errors (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	kind TEXT NOT NULL DEFAULT '',
	message TEXT NOT NULL,
	stack TEXT NOT NULL DEFAULT '',
	library TEXT NOT NULL DEFAULT '',
	context TEXT NOT NULL DEFAULT '',
	chat_id TEXT NOT NULL DEFAULT '',
	route TEXT NOT NULL DEFAULT '',
	user_agent TEXT NOT NULL DEFAULT '',
	timestamp TEXT NOT NULL
)`); err != nil {
		return err
	}
	_, err := s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_ui_errors_timestamp ON ui_errors(timestamp)`)
	return err
}

// selectUIErrorsForDrain implements the select ui errors for drain operation.
func selectUIErrorsForDrain(tx *sql.Tx, limit int) ([]RuntimeUIErrorRecord, []int64, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := tx.Query(`SELECT id, kind, message, stack, library, context, chat_id, route, user_agent, timestamp
FROM ui_errors ORDER BY id ASC LIMIT ?`, limit)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	records := []RuntimeUIErrorRecord{}
	ids := []int64{}
	for rows.Next() {
		var rowID int64
		var record RuntimeUIErrorRecord
		if err := rows.Scan(&rowID, &record.Kind, &record.Message, &record.Stack, &record.Library, &record.Context, &record.ChatID, &record.Route, &record.UserAgent, &record.Timestamp); err != nil {
			return nil, nil, err
		}
		record.ID = fmt.Sprintf("ui-error-%d", rowID)
		records = append(records, record)
		ids = append(ids, rowID)
	}
	return records, ids, rows.Err()
}
