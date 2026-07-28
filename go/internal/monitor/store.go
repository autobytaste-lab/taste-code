// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package monitor

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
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

type EventKindCount struct {
	RuntimeID string `json:"runtimeId"`
	Type      string `json:"type"`
	Kind      string `json:"kind"`
	Severity  string `json:"severity"`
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

type TokenUsageTotal struct {
	RuntimeID           string
	Project             string
	Provider            string
	Model               string
	InputTokens         float64
	OutputTokens        float64
	CacheCreationTokens float64
	CacheReadTokens     float64
	TotalTokens         float64
	Requests            uint64
}

type EventFilter struct {
	RuntimeID string
	Type      string
	Limit     int
}

// DefaultStorePath implements the default store path operation.
func DefaultStorePath(root string) string {
	if strings.TrimSpace(root) == "" {
		root = "."
	}
	return filepath.Join(root, ".tastecode", "monitor.sqlite")
}

// OpenStore opens store.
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

// OpenStoreReadOnly opens the monitor SQLite database for read-only access.
// Unlike OpenStore it does not create the file or apply schema, so it is safe
// to point at a database owned by another process (the standalone
// `tastecode monitor` coordinator). The connection uses SQLite's read-only
// mode plus a busy_timeout so brief reads never collide with the coordinator's
// writes. Returns an error if the file does not exist or cannot be opened.
func OpenStoreReadOnly(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("monitor sqlite path is required")
	}
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	dsn := fmt.Sprintf("file:%s?mode=ro&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

// Store.Close closes resources used by close for the Store receiver.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Store.applySchema implements the apply schema operation for the Store receiver.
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

// Store.UpsertRuntime implements the upsert runtime operation for the Store receiver.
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

// Store.MarkRuntimeStatus implements the mark runtime status operation for the Store receiver.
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

// Store.RecordSnapshot implements the record snapshot operation for the Store receiver.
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

// Store.RecordEvent implements the record event operation for the Store receiver.
func (s *Store) RecordEvent(env Envelope) error {
	if err := env.Validate(0); err != nil {
		return err
	}
	_, err := s.db.Exec(`INSERT INTO monitor_events (runtime_id, sequence, sent_at, type, payload_json) VALUES (?, ?, ?, ?, ?)`, env.RuntimeID, env.Sequence, formatTime(env.SentAt), env.Type, string(env.Payload))
	return err
}

// Store.ListRuntimes lists runtimes for the Store receiver.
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

// Store.GetRuntime returns runtime for the Store receiver.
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

// Store.ListEvents lists events for the Store receiver.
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

// Store.CountEventsByRuntimeType implements the count events by runtime type operation for the
// Store receiver.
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

// Store.CountEventsByRuntimeTypeKind implements the count events by runtime type kind
// operation for the Store receiver.
func (s *Store) CountEventsByRuntimeTypeKind() ([]EventKindCount, error) {
	rows, err := s.db.Query(`SELECT runtime_id, type, payload_json FROM monitor_events ORDER BY runtime_id, type`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type key struct {
		runtimeID string
		eventType string
		kind      string
		severity  string
	}
	counts := map[key]int64{}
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
		kind := strings.TrimSpace(payload.Kind)
		if kind == "" {
			continue
		}
		severity := strings.TrimSpace(payload.Severity)
		if severity == "" {
			severity = eventStatus(payload)
		}
		counts[key{runtimeID: runtimeID, eventType: eventType, kind: kind, severity: severity}]++
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	keys := make([]key, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		if keys[i].runtimeID != keys[j].runtimeID {
			return keys[i].runtimeID < keys[j].runtimeID
		}
		if keys[i].eventType != keys[j].eventType {
			return keys[i].eventType < keys[j].eventType
		}
		if keys[i].kind != keys[j].kind {
			return keys[i].kind < keys[j].kind
		}
		return keys[i].severity < keys[j].severity
	})
	result := make([]EventKindCount, 0, len(keys))
	for _, k := range keys {
		result = append(result, EventKindCount{
			RuntimeID: k.runtimeID,
			Type:      k.eventType,
			Kind:      k.kind,
			Severity:  k.severity,
			Count:     counts[k],
		})
	}
	return result, nil
}

// Store.SumLLMTokenUsage implements the sum llm token usage operation for the Store receiver.
func (s *Store) SumLLMTokenUsage() ([]TokenUsageTotal, error) {
	rows, err := s.db.Query(`SELECT e.runtime_id, COALESCE(r.workspace, ''), e.payload_json FROM monitor_events e LEFT JOIN monitor_runtimes r ON r.runtime_id = e.runtime_id ORDER BY e.runtime_id, e.sent_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type key struct {
		runtimeID string
		project   string
		provider  string
		model     string
	}
	totals := map[key]*TokenUsageTotal{}
	for rows.Next() {
		var runtimeID string
		var runtimeWorkspace string
		var payloadJSON string
		if err := rows.Scan(&runtimeID, &runtimeWorkspace, &payloadJSON); err != nil {
			return nil, err
		}
		var payload EventPayload
		if err := json.Unmarshal([]byte(payloadJSON), &payload); err != nil {
			continue
		}
		if payload.Kind != "llm_usage" || payload.Attributes == nil {
			continue
		}
		provider, _ := stringPayloadAttribute(payload.Attributes, "provider")
		model, _ := stringPayloadAttribute(payload.Attributes, "model")
		project := projectForTokenUsage(payload.Workspace, runtimeWorkspace)
		k := key{runtimeID: runtimeID, project: project, provider: provider, model: model}
		total := totals[k]
		if total == nil {
			total = &TokenUsageTotal{RuntimeID: runtimeID, Project: project, Provider: provider, Model: model}
			totals[k] = total
		}
		inputTokens, _ := numericAttribute(payload.Attributes, "input_tokens", "inputTokens")
		outputTokens, _ := numericAttribute(payload.Attributes, "output_tokens", "outputTokens")
		cacheCreationTokens, _ := numericAttribute(payload.Attributes, "cache_creation_tokens", "cacheCreationTokens", "cache_creation_input_tokens")
		cacheReadTokens, _ := numericAttribute(payload.Attributes, "cache_read_input_tokens", "cacheReadInputTokens", "cache_read_tokens")
		totalTokens, ok := numericAttribute(payload.Attributes, "total_tokens", "totalTokens")
		if !ok {
			totalTokens = inputTokens + outputTokens + cacheCreationTokens + cacheReadTokens
		}
		total.InputTokens += inputTokens
		total.OutputTokens += outputTokens
		total.CacheCreationTokens += cacheCreationTokens
		total.CacheReadTokens += cacheReadTokens
		total.TotalTokens += totalTokens
		total.Requests++
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	keys := make([]key, 0, len(totals))
	for k := range totals {
		keys = append(keys, k)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		if keys[i].runtimeID != keys[j].runtimeID {
			return keys[i].runtimeID < keys[j].runtimeID
		}
		if keys[i].project != keys[j].project {
			return keys[i].project < keys[j].project
		}
		if keys[i].provider != keys[j].provider {
			return keys[i].provider < keys[j].provider
		}
		return keys[i].model < keys[j].model
	})
	result := make([]TokenUsageTotal, 0, len(keys))
	for _, k := range keys {
		result = append(result, *totals[k])
	}
	return result, nil
}

// Store.ListEventDurationMeasurements lists event duration measurements for the Store receiver.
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

// Store.CleanupBefore implements the cleanup before operation for the Store receiver.
func (s *Store) CleanupBefore(cutoff time.Time) (int64, error) {
	result, err := s.db.Exec(`DELETE FROM monitor_events WHERE sent_at < ?`, formatTime(cutoff))
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// eventDurationMS implements the event duration ms operation.
func eventDurationMS(attrs map[string]any) (float64, bool) {
	return numericAttribute(attrs, "duration_ms", "durationMs")
}

// numericAttribute implements the numeric attribute operation.
func numericAttribute(attrs map[string]any, keys ...string) (float64, bool) {
	if attrs == nil {
		return 0, false
	}
	var value any
	var ok bool
	for _, key := range keys {
		value, ok = attrs[key]
		if ok {
			break
		}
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

// stringPayloadAttribute implements the string payload attribute operation.
func stringPayloadAttribute(attrs map[string]any, key string) (string, bool) {
	if attrs == nil {
		return "", false
	}
	value, ok := attrs[key]
	if !ok {
		return "", false
	}
	text, ok := value.(string)
	if !ok {
		return "", false
	}
	return strings.TrimSpace(text), strings.TrimSpace(text) != ""
}

// projectForTokenUsage implements the project for token usage operation.
func projectForTokenUsage(eventWorkspace, runtimeWorkspace string) string {
	project := strings.TrimSpace(eventWorkspace)
	if project == "" {
		project = strings.TrimSpace(runtimeWorkspace)
	}
	if project == "" {
		return "unknown"
	}
	return filepath.Base(project)
}

// eventStatus implements the event status operation.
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

// scanRuntime implements the scan runtime operation.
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

// nonNilStringMap implements the non nil string map operation.
func nonNilStringMap(value map[string]string) map[string]string {
	if value == nil {
		return map[string]string{}
	}
	return value
}

// formatTime implements the format time operation.
func formatTime(value time.Time) string {
	if value.IsZero() {
		value = time.Now().UTC()
	}
	return value.UTC().Format(time.RFC3339Nano)
}
