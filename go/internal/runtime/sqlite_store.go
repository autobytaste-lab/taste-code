package runtime

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"

	_ "modernc.org/sqlite"
)

const runtimeSQLiteFileName = "runtime.sqlite"

const (
	runtimeBadgerDisableEnv = "TASTECODE_BADGER_KV_DISABLE"
	runtimeBadgerPathEnv    = "TASTECODE_BADGER_KV_PATH"
)

const (
	runtimeMigrationNamespace = "migration"
	runtimeMigrationVersion   = 1
)

type runtimeMigrationMarker struct {
	SourcePath string `json:"source_path"`
	Version    int    `json:"version"`
	MigratedAt string `json:"migrated_at"`
	Records    int    `json:"records"`
}

// RuntimeSQLiteStore persists small runtime state that should survive process
// restarts instead of living only in in-memory maps.
type RuntimeSQLiteStore struct {
	db          *sql.DB
	kv          *kvstore.Store
	kvNamespace string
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
	return openRuntimeSQLiteStore(path, true)
}

func openRuntimeSQLiteStore(path string, autoMigrate bool) (*RuntimeSQLiteStore, error) {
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
	store := &RuntimeSQLiteStore{db: db, kvNamespace: runtimeValuesNamespace(path)}
	if err := store.applySchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if kv, err := openRuntimeBadgerStoreForSQLitePath(path); err == nil {
		store.kv = kv
		if markerFound, markerErr := store.runtimeValuesMigrationMarkerExists(); autoMigrate && markerErr == nil && !markerFound {
			if _, migrateErr := store.MigrateRuntimeValuesToBadger(); migrateErr != nil {
				_ = kv.Close()
				store.kv = nil
			}
		}
	}
	return store, nil
}

// RuntimeSQLiteStore.Close closes resources used by close for the RuntimeSQLiteStore receiver.
func (s *RuntimeSQLiteStore) Close() error {
	if s == nil {
		return nil
	}
	var firstErr error
	if s.kv != nil {
		if err := s.kv.Close(); err != nil {
			firstErr = err
		}
		s.kv = nil
	}
	if s.db != nil {
		if err := s.db.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		s.db = nil
	}
	return firstErr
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
	if s.kv != nil {
		if err := s.kv.PutString(s.kvNamespace, runtimeValueKey(scope, key), value); err != nil {
			return fmt.Errorf("put runtime value in badger: %w", err)
		}
		return nil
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
	scope = strings.TrimSpace(scope)
	key = strings.TrimSpace(key)
	if scope == "" || key == "" {
		return "", false, fmt.Errorf("scope and key are required")
	}
	if s.kv != nil {
		value, found, err := s.kv.GetString(s.kvNamespace, runtimeValueKey(scope, key))
		if err != nil {
			return "", false, fmt.Errorf("get runtime value from badger: %w", err)
		}
		if found {
			return value, true, nil
		}
		markerFound, err := s.runtimeValuesMigrationMarkerExists()
		if err != nil {
			return "", false, err
		}
		if !markerFound {
			if _, err := s.MigrateRuntimeValuesToBadger(); err != nil {
				return "", false, err
			}
			value, found, err = s.kv.GetString(s.kvNamespace, runtimeValueKey(scope, key))
			if err != nil {
				return "", false, fmt.Errorf("get migrated runtime value from badger: %w", err)
			}
			return value, found, nil
		}
		return "", false, nil
	}
	return s.getSQLiteValue(scope, key)
}

// RuntimeSQLiteStore.DeleteValue deletes value for the RuntimeSQLiteStore receiver.
func (s *RuntimeSQLiteStore) DeleteValue(scope, key string) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("runtime sqlite store is nil")
	}
	scope = strings.TrimSpace(scope)
	key = strings.TrimSpace(key)
	if scope == "" || key == "" {
		return fmt.Errorf("scope and key are required")
	}
	if s.kv != nil {
		if err := s.kv.Delete(s.kvNamespace, runtimeValueKey(scope, key)); err != nil {
			return fmt.Errorf("delete runtime value from badger: %w", err)
		}
		return nil
	}
	_, err := s.db.Exec(`DELETE FROM runtime_values WHERE scope = ? AND key = ?`, scope, key)
	return err
}

// CountLegacyRuntimeValues returns the number of legacy SQLite runtime_values rows.
func (s *RuntimeSQLiteStore) CountLegacyRuntimeValues() (int, error) {
	if s == nil || s.db == nil {
		return 0, fmt.Errorf("runtime sqlite store is nil")
	}
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM runtime_values`).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

// CountBadgerRuntimeValues returns the number of runtime values currently stored in Badger.
func (s *RuntimeSQLiteStore) CountBadgerRuntimeValues() (int, error) {
	if s == nil || s.db == nil {
		return 0, fmt.Errorf("runtime sqlite store is nil")
	}
	if s.kv == nil {
		return 0, fmt.Errorf("runtime badger kv store is unavailable")
	}
	entries, err := s.kv.List(s.kvNamespace)
	if err != nil {
		return 0, err
	}
	return len(entries), nil
}

// MigrateRuntimeValuesToBadger copies all legacy SQLite runtime_values rows into
// the configured Badger runtime-values namespace. It is idempotent and leaves the
// SQLite table intact for compatibility and rollback.
func (s *RuntimeSQLiteStore) MigrateRuntimeValuesToBadger() (int, error) {
	if s == nil || s.db == nil {
		return 0, fmt.Errorf("runtime sqlite store is nil")
	}
	if s.kv == nil {
		return 0, fmt.Errorf("runtime badger kv store is unavailable")
	}
	rows, err := s.db.Query(`SELECT scope, key, value FROM runtime_values ORDER BY scope, key`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	migrated := 0
	for rows.Next() {
		var scope, key, value string
		if err := rows.Scan(&scope, &key, &value); err != nil {
			return migrated, err
		}
		runtimeKey, err := kvstore.EncodeCompositeKey(scope, key)
		if err != nil {
			return migrated, fmt.Errorf("encode runtime value key scope=%q key=%q: %w", scope, key, err)
		}
		if err := s.kv.PutString(s.kvNamespace, runtimeKey, value); err != nil {
			return migrated, fmt.Errorf("migrate runtime value scope=%q key=%q: %w", scope, key, err)
		}
		migrated++
	}
	if err := rows.Err(); err != nil {
		return migrated, err
	}
	if err := s.writeRuntimeValuesMigrationMarker(migrated); err != nil {
		return migrated, err
	}
	return migrated, nil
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

func (s *RuntimeSQLiteStore) getSQLiteValue(scope, key string) (string, bool, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM runtime_values WHERE scope = ? AND key = ?`, scope, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

func (s *RuntimeSQLiteStore) runtimeValuesMigrationMarkerExists() (bool, error) {
	if s == nil || s.kv == nil {
		return false, nil
	}
	_, found, err := s.kv.Get(runtimeMigrationNamespace, s.runtimeValuesMigrationMarkerKey())
	if err != nil {
		return false, fmt.Errorf("get runtime values migration marker: %w", err)
	}
	return found, nil
}

func (s *RuntimeSQLiteStore) writeRuntimeValuesMigrationMarker(records int) error {
	if s == nil || s.kv == nil {
		return fmt.Errorf("runtime badger kv store is unavailable")
	}
	marker := runtimeMigrationMarker{
		SourcePath: s.sqliteSourcePath(),
		Version:    runtimeMigrationVersion,
		MigratedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Records:    records,
	}
	encoded, err := json.Marshal(marker)
	if err != nil {
		return fmt.Errorf("marshal runtime values migration marker: %w", err)
	}
	if err := s.kv.Put(runtimeMigrationNamespace, s.runtimeValuesMigrationMarkerKey(), encoded); err != nil {
		return fmt.Errorf("write runtime values migration marker: %w", err)
	}
	return nil
}

func (s *RuntimeSQLiteStore) runtimeValuesMigrationMarkerKey() string {
	workspaceID := strings.TrimSuffix(strings.TrimPrefix(s.kvNamespace, "runtime/workspace/"), "/values")
	return "runtime-values/" + workspaceID
}

func (s *RuntimeSQLiteStore) sqliteSourcePath() string {
	if s == nil || s.db == nil {
		return ""
	}
	var seq int
	var name, file string
	rows, err := s.db.Query(`PRAGMA database_list`)
	if err != nil {
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		if err := rows.Scan(&seq, &name, &file); err != nil {
			return ""
		}
		if name == "main" {
			return file
		}
	}
	return ""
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

func openRuntimeBadgerStore() (*kvstore.Store, error) {
	return openRuntimeBadgerStoreForWorkspace("")
}

func openRuntimeBadgerStoreForSQLitePath(sqlitePath string) (*kvstore.Store, error) {
	return openRuntimeBadgerStoreForWorkspace(kvstore.WorkspaceForRuntimeSQLitePath(sqlitePath))
}

func openRuntimeBadgerStoreForWorkspace(workspaceRoot string) (*kvstore.Store, error) {
	if badgerDisabled() {
		return nil, fmt.Errorf("badger kv disabled")
	}
	if path := strings.TrimSpace(os.Getenv(runtimeBadgerPathEnv)); path != "" {
		return kvstore.Open(path)
	}
	return kvstore.Open(kvstore.RuntimeBadgerPath(workspaceRoot))
}

func badgerDisabled() bool {
	value := strings.TrimSpace(strings.ToLower(os.Getenv(runtimeBadgerDisableEnv)))
	return value == "1" || value == "true" || value == "yes" || value == "on"
}

func runtimeValuesNamespace(sqlitePath string) string {
	return kvstore.RuntimeValuesNamespaceForSQLitePath(sqlitePath)
}

func runtimeValueKey(scope, key string) string {
	return kvstore.MustEncodeCompositeKey(scope, key)
}
