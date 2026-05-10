package monitor

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	RuntimeStatusOnline  = "online"
	RuntimeStatusStale   = "stale"
	RuntimeStatusOffline = "offline"
)

type Store struct{ db *sql.DB }

type RuntimeRecord struct {
	RuntimeID      string                 `json:"runtimeId"`
	Name           string                 `json:"name,omitempty"`
	Version        string                 `json:"version,omitempty"`
	Host           string                 `json:"host,omitempty"`
	Workspace      string                 `json:"workspace,omitempty"`
	Labels         map[string]string      `json:"labels,omitempty"`
	Status         string                 `json:"status"`
	LastSeenAt     string                 `json:"lastSeenAt"`
	LatestSnapshot RuntimeSnapshotPayload `json:"latestSnapshot,omitempty"`
}

type EventRecord struct {
	ID        int64           `json:"id"`
	RuntimeID string          `json:"runtimeId"`
	Sequence  uint64          `json:"sequence"`
	SentAt    string          `json:"sentAt"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type EventTypeCount struct {
	RuntimeID string `json:"runtimeId"`
	Type      string `json:"type"`
	Count     int64  `json:"count"`
}

type EventDurationMeasurement struct {
	RuntimeID  string
	Type       string
	Kind       string
	ToolName   string
	Status     string
	DurationMS float64
}

type EventFilter struct {
	RuntimeID string
	Type      string
	Limit     int
}

func DefaultStorePath(root string) string {
	if strings.TrimSpace(root) == "" {
		root = "."
	}
	return filepath.Join(root, ".tastecode", "monitor.sqlite")
}

func OpenStore(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("monitor sqlite path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	store := &Store{db: db}
	if err := store.applySchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) applySchema() error {
	stmts := []string{
		`PRAGMA journal_mode = WAL`,
		`CREATE TABLE IF NOT EXISTS monitor_runtimes (runtime_id TEXT PRIMARY KEY, name TEXT NOT NULL DEFAULT '', version TEXT NOT NULL DEFAULT '', host TEXT NOT NULL DEFAULT '', workspace TEXT NOT NULL DEFAULT '', labels_json TEXT NOT NULL DEFAULT '{}', status TEXT NOT NULL DEFAULT 'offline', last_seen_at TEXT NOT NULL DEFAULT '', latest_snapshot_json TEXT NOT NULL DEFAULT '{}')`,
		`CREATE TABLE IF NOT EXISTS monitor_events (id INTEGER PRIMARY KEY AUTOINCREMENT, runtime_id TEXT NOT NULL, sequence INTEGER NOT NULL, sent_at TEXT NOT NULL, type TEXT NOT NULL, payload_json TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS idx_monitor_events_runtime_sent ON monitor_events(runtime_id, sent_at)`,
		`CREATE INDEX IF NOT EXISTS idx_monitor_events_type_sent ON monitor_events(type, sent_at)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) UpsertRuntime(runtimeID string, hello RuntimeHelloPayload, seenAt time.Time) error {
	if strings.TrimSpace(runtimeID) == "" {
		return fmt.Errorf("runtime id is required")
	}
	labelsJSON, err := json.Marshal(nonNilStringMap(hello.Labels))
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO monitor_runtimes (runtime_id, name, version, host, workspace, labels_json, status, last_seen_at)
VALUES (?, ?, ?, ?, ?, ?, COALESCE((SELECT status FROM monitor_runtimes WHERE runtime_id = ?), 'offline'), ?)
ON CONFLICT(runtime_id) DO UPDATE SET name = excluded.name, version = excluded.version, host = excluded.host, workspace = excluded.workspace, labels_json = excluded.labels_json, last_seen_at = excluded.last_seen_at`,
		runtimeID, hello.Name, hello.Version, hello.Host, hello.Workspace, string(labelsJSON), runtimeID, formatTime(seenAt))
	return err
}

func (s *Store) MarkRuntimeStatus(runtimeID, status string, seenAt time.Time) error {
	if strings.TrimSpace(runtimeID) == "" {
		return fmt.Errorf("runtime id is required")
	}
	if status == "" {
		status = RuntimeStatusOffline
	}
	_, err := s.db.Exec(`UPDATE monitor_runtimes SET status = ?, last_seen_at = ? WHERE runtime_id = ?`, status, formatTime(seenAt), runtimeID)
	return err
}

func (s *Store) RecordSnapshot(runtimeID string, snapshot RuntimeSnapshotPayload, seenAt time.Time) error {
	if strings.TrimSpace(runtimeID) == "" {
		return fmt.Errorf("runtime id is required")
	}
	snapshotJSON, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE monitor_runtimes SET latest_snapshot_json = ?, last_seen_at = ? WHERE runtime_id = ?`, string(snapshotJSON), formatTime(seenAt), runtimeID)
	return err
}

func (s *Store) RecordEvent(env Envelope) error {
	if err := env.Validate(0); err != nil {
		return err
	}
	_, err := s.db.Exec(`INSERT INTO monitor_events (runtime_id, sequence, sent_at, type, payload_json) VALUES (?, ?, ?, ?, ?)`, env.RuntimeID, env.Sequence, formatTime(env.SentAt), env.Type, string(env.Payload))
	return err
}

func (s *Store) ListRuntimes() ([]RuntimeRecord, error) {
	rows, err := s.db.Query(`SELECT runtime_id, name, version, host, workspace, labels_json, status, last_seen_at, latest_snapshot_json FROM monitor_runtimes ORDER BY runtime_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []RuntimeRecord
	for rows.Next() {
		record, err := scanRuntime(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

func (s *Store) GetRuntime(runtimeID string) (*RuntimeRecord, error) {
	row := s.db.QueryRow(`SELECT runtime_id, name, version, host, workspace, labels_json, status, last_seen_at, latest_snapshot_json FROM monitor_runtimes WHERE runtime_id = ?`, runtimeID)
	record, err := scanRuntime(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func (s *Store) ListEvents(filter EventFilter) ([]EventRecord, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	query := `SELECT id, runtime_id, sequence, sent_at, type, payload_json FROM monitor_events`
	var where []string
	var args []any
	if strings.TrimSpace(filter.RuntimeID) != "" {
		where = append(where, "runtime_id = ?")
		args = append(args, filter.RuntimeID)
	}
	if strings.TrimSpace(filter.Type) != "" {
		where = append(where, "type = ?")
		args = append(args, filter.Type)
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY sent_at DESC, id DESC LIMIT ?"
	args = append(args, limit)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []EventRecord
	for rows.Next() {
		var record EventRecord
		var payload string
		if err := rows.Scan(&record.ID, &record.RuntimeID, &record.Sequence, &record.SentAt, &record.Type, &payload); err != nil {
			return nil, err
		}
		record.Payload = json.RawMessage(payload)
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

func (s *Store) CountEventsByRuntimeType() ([]EventTypeCount, error) {
	rows, err := s.db.Query(`SELECT runtime_id, type, COUNT(*) FROM monitor_events GROUP BY runtime_id, type ORDER BY runtime_id, type`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var counts []EventTypeCount
	for rows.Next() {
		var count EventTypeCount
		if err := rows.Scan(&count.RuntimeID, &count.Type, &count.Count); err != nil {
			return nil, err
		}
		counts = append(counts, count)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return counts, nil
}

func (s *Store) ListEventDurationMeasurements() ([]EventDurationMeasurement, error) {
	rows, err := s.db.Query(`SELECT runtime_id, type, payload_json FROM monitor_events ORDER BY runtime_id, type, sent_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var measurements []EventDurationMeasurement
	for rows.Next() {
		var runtimeID string
		var eventType string
		var payloadJSON string
		if err := rows.Scan(&runtimeID, &eventType, &payloadJSON); err != nil {
			return nil, err
		}
		var payload EventPayload
		if err := json.Unmarshal([]byte(payloadJSON), &payload); err != nil {
			continue
		}
		durationMS, ok := eventDurationMS(payload.Attributes)
		if !ok {
			continue
		}
		measurements = append(measurements, EventDurationMeasurement{
			RuntimeID:  runtimeID,
			Type:       eventType,
			Kind:       payload.Kind,
			ToolName:   payload.ToolName,
			Status:     eventStatus(payload),
			DurationMS: durationMS,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return measurements, nil
}

func (s *Store) CleanupBefore(cutoff time.Time) (int64, error) {
	result, err := s.db.Exec(`DELETE FROM monitor_events WHERE sent_at < ?`, formatTime(cutoff))
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func eventDurationMS(attrs map[string]any) (float64, bool) {
	if attrs == nil {
		return 0, false
	}
	value, ok := attrs["duration_ms"]
	if !ok {
		value, ok = attrs["durationMs"]
	}
	if !ok {
		return 0, false
	}
	switch v := value.(type) {
	case float64:
		return v, v >= 0
	case float32:
		return float64(v), v >= 0
	case int:
		return float64(v), v >= 0
	case int64:
		return float64(v), v >= 0
	case json.Number:
		f, err := v.Float64()
		return f, err == nil && f >= 0
	default:
		return 0, false
	}
}

func eventStatus(payload EventPayload) string {
	if payload.Attributes != nil {
		if isError, ok := payload.Attributes["is_error"].(bool); ok {
			if isError {
				return "error"
			}
			return "ok"
		}
		if isError, ok := payload.Attributes["isError"].(bool); ok {
			if isError {
				return "error"
			}
			return "ok"
		}
	}
	lowerKind := strings.ToLower(payload.Kind)
	if strings.Contains(lowerKind, "failed") || strings.Contains(lowerKind, "error") {
		return "error"
	}
	return "ok"
}

type runtimeScanner interface {
	Scan(dest ...any) error
}

func scanRuntime(scanner runtimeScanner) (RuntimeRecord, error) {
	var record RuntimeRecord
	var labelsJSON string
	var snapshotJSON string
	if err := scanner.Scan(&record.RuntimeID, &record.Name, &record.Version, &record.Host, &record.Workspace, &labelsJSON, &record.Status, &record.LastSeenAt, &snapshotJSON); err != nil {
		return RuntimeRecord{}, err
	}
	if labelsJSON == "" {
		labelsJSON = "{}"
	}
	if err := json.Unmarshal([]byte(labelsJSON), &record.Labels); err != nil {
		return RuntimeRecord{}, err
	}
	if record.Labels == nil {
		record.Labels = map[string]string{}
	}
	if snapshotJSON != "" && snapshotJSON != "{}" {
		if err := json.Unmarshal([]byte(snapshotJSON), &record.LatestSnapshot); err != nil {
			return RuntimeRecord{}, err
		}
	}
	return record, nil
}

func nonNilStringMap(value map[string]string) map[string]string {
	if value == nil {
		return map[string]string{}
	}
	return value
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		value = time.Now().UTC()
	}
	return value.UTC().Format(time.RFC3339Nano)
}
