# Central Go Runtime Smart Monitor Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a read-only central Go runtime monitor MVP with authenticated runtime ingest, SQLite-backed history, read APIs, a minimal Go-served dashboard, and an opt-in runtime-side streaming agent.

**Architecture:** Add a focused `go/internal/monitor` package for protocol models, coordinator state/storage, HTTP handlers, and runtime agent code. Wire coordinator mode through `tastecode monitor` and expose runtime agent opt-in through config/web runtime startup without changing normal runtime behavior. Keep v1 read-only and token-protected.

**Tech Stack:** Go, `net/http`, `github.com/gorilla/websocket`, `modernc.org/sqlite`, existing `config`, `runtime`, `webui`, `cli`, and `cmd/tastecode` patterns.

---

## File Structure

Create these focused files:

- `go/internal/monitor/protocol.go` — versioned message envelope and payload DTOs shared by runtime agents and coordinator.
- `go/internal/monitor/store.go` — SQLite schema, persistence, query helpers, and retention cleanup for monitor history.
- `go/internal/monitor/coordinator.go` — in-memory latest-state index, authenticated runtime stream ingest, summary APIs, and browser stream hub.
- `go/internal/monitor/agent.go` — opt-in runtime-side background agent, metrics snapshots, WebSocket connect/reconnect, bounded send queue.
- `go/internal/monitor/dashboard.go` — minimal Go HTML dashboard for `/admin/monitor`.
- `go/internal/monitor/*_test.go` — focused unit/HTTP tests for protocol validation, store, coordinator, and agent behavior.

Modify existing files:

- `go/internal/config/types.go` — add `MonitorConfig` under `RuntimeFeatureConfig` and default JSON.
- `go/internal/cli/args.go` — add `Monitor` CLI action and parse `tastecode monitor` options.
- `go/internal/cli/help.go` — document `tastecode monitor`.
- `go/cmd/tastecode/main.go` — dispatch `tastecode monitor`; start runtime monitor agent when config is present.
- `go/cmd/tastecode/main_test.go` and `go/internal/cli/args_test.go` — parsing/dispatch coverage.

Implementation order: protocol → store → coordinator APIs → dashboard → CLI mode → runtime agent → config/web runtime wiring.

---

### Task 1: Define monitor protocol models and validation

**Files:**
- Create: `go/internal/monitor/protocol.go`
- Create: `go/internal/monitor/protocol_test.go`

- [ ] **Step 1: Write failing protocol tests**

Create `go/internal/monitor/protocol_test.go`:

```go
package monitor

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestEnvelopeValidateAcceptsRuntimeSnapshot(t *testing.T) {
	env := Envelope{
		Version:   ProtocolVersion,
		RuntimeID: "runtime-1",
		Sequence:  7,
		SentAt:    time.Date(2026, 5, 9, 12, 0, 0, 0, time.UTC),
		Type:      MessageRuntimeSnapshot,
		Payload: mustRawMessage(t, RuntimeSnapshotPayload{
			CPUPercent:     12.5,
			MemoryBytes:    1024,
			Goroutines:     9,
			UptimeSeconds:  30,
			ActiveSessions: 2,
			ActiveTools:    1,
		}),
	}
	if err := env.Validate(1024); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestEnvelopeValidateRejectsBadVersion(t *testing.T) {
	env := Envelope{Version: 99, RuntimeID: "runtime-1", SentAt: time.Now(), Type: MessageRuntimeHello, Payload: json.RawMessage(`{}`)}
	err := env.Validate(1024)
	if err == nil || !strings.Contains(err.Error(), "unsupported monitor protocol version") {
		t.Fatalf("Validate() error = %v, want unsupported version", err)
	}
}

func TestEnvelopeValidateRejectsOversizedPayload(t *testing.T) {
	env := Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", SentAt: time.Now(), Type: MessageLogEvent, Payload: json.RawMessage(`{"line":"` + strings.Repeat("x", 64) + `"}`)}
	err := env.Validate(16)
	if err == nil || !strings.Contains(err.Error(), "payload too large") {
		t.Fatalf("Validate() error = %v, want payload too large", err)
	}
}

func mustRawMessage(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return raw
}
```

- [ ] **Step 2: Run protocol tests and verify they fail**

Run:

```bash
go test ./internal/monitor -run TestEnvelope -count=1
```

Expected: FAIL because `go/internal/monitor` and protocol types do not exist.

- [ ] **Step 3: Implement protocol models**

Create `go/internal/monitor/protocol.go`:

```go
package monitor

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const ProtocolVersion = 1

const (
	MessageRuntimeHello    = "runtime_hello"
	MessageRuntimeSnapshot = "runtime_snapshot"
	MessageSessionEvent    = "session_event"
	MessageTurnEvent       = "turn_event"
	MessageToolEvent       = "tool_event"
	MessageDiagnosticEvent = "diagnostic_event"
	MessageLogEvent        = "log_event"
	MessageRuntimeShutdown = "runtime_shutdown"
)

var validMessageTypes = map[string]struct{}{
	MessageRuntimeHello:    {},
	MessageRuntimeSnapshot: {},
	MessageSessionEvent:    {},
	MessageTurnEvent:       {},
	MessageToolEvent:       {},
	MessageDiagnosticEvent: {},
	MessageLogEvent:        {},
	MessageRuntimeShutdown: {},
}

type Envelope struct {
	Version   int             `json:"version"`
	RuntimeID string          `json:"runtime_id"`
	Sequence  uint64          `json:"sequence"`
	SentAt    time.Time       `json:"sent_at"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

func (e Envelope) Validate(maxPayloadBytes int) error {
	if e.Version != ProtocolVersion {
		return fmt.Errorf("unsupported monitor protocol version: %d", e.Version)
	}
	if strings.TrimSpace(e.RuntimeID) == "" {
		return fmt.Errorf("runtime_id is required")
	}
	if e.SentAt.IsZero() {
		return fmt.Errorf("sent_at is required")
	}
	if _, ok := validMessageTypes[e.Type]; !ok {
		return fmt.Errorf("unsupported monitor message type: %s", e.Type)
	}
	if len(e.Payload) == 0 {
		return fmt.Errorf("payload is required")
	}
	if maxPayloadBytes > 0 && len(e.Payload) > maxPayloadBytes {
		return fmt.Errorf("payload too large: %d bytes exceeds %d", len(e.Payload), maxPayloadBytes)
	}
	return nil
}

type RuntimeHelloPayload struct {
	Name         string            `json:"name,omitempty"`
	Version      string            `json:"version,omitempty"`
	Host         string            `json:"host,omitempty"`
	Workspace    string            `json:"workspace,omitempty"`
	Labels       map[string]string `json:"labels,omitempty"`
	Capabilities []string          `json:"capabilities,omitempty"`
}

type RuntimeSnapshotPayload struct {
	CPUPercent     float64 `json:"cpuPercent"`
	MemoryBytes    uint64  `json:"memoryBytes"`
	Goroutines     int     `json:"goroutines"`
	UptimeSeconds  int64   `json:"uptimeSeconds"`
	ActiveSessions int     `json:"activeSessions"`
	ActiveTurns    int     `json:"activeTurns"`
	ActiveTools    int     `json:"activeTools"`
	Provider       string  `json:"provider,omitempty"`
	Model          string  `json:"model,omitempty"`
}

type EventPayload struct {
	ID          string         `json:"id,omitempty"`
	SessionID   string         `json:"sessionId,omitempty"`
	Workspace   string         `json:"workspace,omitempty"`
	Kind        string         `json:"kind"`
	Severity    string         `json:"severity,omitempty"`
	ToolName    string         `json:"toolName,omitempty"`
	Message     string         `json:"message,omitempty"`
	RawInput    string         `json:"rawInput,omitempty"`
	RawOutput   string         `json:"rawOutput,omitempty"`
	OccurredAt  time.Time      `json:"occurredAt,omitempty"`
	Attributes  map[string]any `json:"attributes,omitempty"`
}

type LogPayload struct {
	Level      string    `json:"level,omitempty"`
	Line       string    `json:"line"`
	SessionID  string    `json:"sessionId,omitempty"`
	Workspace  string    `json:"workspace,omitempty"`
	OccurredAt time.Time `json:"occurredAt,omitempty"`
}
```

- [ ] **Step 4: Run protocol tests and verify they pass**

Run:

```bash
go test ./internal/monitor -run TestEnvelope -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit protocol models**

```bash
git add go/internal/monitor/protocol.go go/internal/monitor/protocol_test.go
git commit -m "feat: add monitor protocol models"
```

---

### Task 2: Add SQLite monitor store

**Files:**
- Create: `go/internal/monitor/store.go`
- Create: `go/internal/monitor/store_test.go`

- [ ] **Step 1: Write failing store tests**

Create `go/internal/monitor/store_test.go`:

```go
package monitor

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreUpsertsRuntimeAndListsSummary(t *testing.T) {
	store := openTestStore(t)
	defer store.Close()

	hello := RuntimeHelloPayload{Name: "Prod One", Host: "host-a", Version: "v1", Labels: map[string]string{"team": "ops"}}
	if err := store.UpsertRuntime("runtime-1", hello, time.Now().UTC()); err != nil {
		t.Fatalf("UpsertRuntime: %v", err)
	}
	if err := store.MarkRuntimeStatus("runtime-1", RuntimeStatusOnline, time.Now().UTC()); err != nil {
		t.Fatalf("MarkRuntimeStatus: %v", err)
	}

	runtimes, err := store.ListRuntimes()
	if err != nil {
		t.Fatalf("ListRuntimes: %v", err)
	}
	if len(runtimes) != 1 || runtimes[0].RuntimeID != "runtime-1" || runtimes[0].Status != RuntimeStatusOnline {
		t.Fatalf("runtimes = %+v", runtimes)
	}
	if runtimes[0].Labels["team"] != "ops" {
		t.Fatalf("labels = %+v", runtimes[0].Labels)
	}
}

func TestStoreRecordsSnapshotAndEvents(t *testing.T) {
	store := openTestStore(t)
	defer store.Close()
	now := time.Now().UTC()
	if err := store.UpsertRuntime("runtime-1", RuntimeHelloPayload{Name: "Runtime"}, now); err != nil {
		t.Fatalf("UpsertRuntime: %v", err)
	}
	if err := store.RecordSnapshot("runtime-1", RuntimeSnapshotPayload{CPUPercent: 11, MemoryBytes: 22, Goroutines: 3, ActiveSessions: 1}, now); err != nil {
		t.Fatalf("RecordSnapshot: %v", err)
	}
	payload := json.RawMessage(`{"kind":"failed","message":"boom"}`)
	if err := store.RecordEvent(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 1, SentAt: now, Type: MessageToolEvent, Payload: payload}); err != nil {
		t.Fatalf("RecordEvent: %v", err)
	}

	detail, err := store.GetRuntime("runtime-1")
	if err != nil {
		t.Fatalf("GetRuntime: %v", err)
	}
	if detail == nil || detail.LatestSnapshot.Goroutines != 3 || detail.LatestSnapshot.ActiveSessions != 1 {
		t.Fatalf("detail = %+v", detail)
	}
	events, err := store.ListEvents(EventFilter{RuntimeID: "runtime-1", Limit: 10})
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(events) != 1 || events[0].Type != MessageToolEvent || string(events[0].Payload) != string(payload) {
		t.Fatalf("events = %+v", events)
	}
}

func TestStoreRetentionDeletesOldRows(t *testing.T) {
	store := openTestStore(t)
	defer store.Close()
	old := time.Now().UTC().Add(-40 * 24 * time.Hour)
	fresh := time.Now().UTC()
	if err := store.UpsertRuntime("runtime-1", RuntimeHelloPayload{Name: "Runtime"}, fresh); err != nil {
		t.Fatalf("UpsertRuntime: %v", err)
	}
	if err := store.RecordEvent(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 1, SentAt: old, Type: MessageLogEvent, Payload: json.RawMessage(`{"line":"old"}`)}); err != nil {
		t.Fatalf("RecordEvent old: %v", err)
	}
	if err := store.RecordEvent(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 2, SentAt: fresh, Type: MessageLogEvent, Payload: json.RawMessage(`{"line":"fresh"}`)}); err != nil {
		t.Fatalf("RecordEvent fresh: %v", err)
	}
	deleted, err := store.CleanupBefore(fresh.Add(-30 * 24 * time.Hour))
	if err != nil {
		t.Fatalf("CleanupBefore: %v", err)
	}
	if deleted == 0 {
		t.Fatal("CleanupBefore deleted 0 rows, want at least 1")
	}
	events, err := store.ListEvents(EventFilter{Limit: 10})
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(events) != 1 || events[0].Sequence != 2 {
		t.Fatalf("events after cleanup = %+v", events)
	}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "monitor.sqlite"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	return store
}
```

- [ ] **Step 2: Run store tests and verify they fail**

```bash
go test ./internal/monitor -run TestStore -count=1
```

Expected: FAIL with undefined store types/functions.

- [ ] **Step 3: Implement store schema and methods**

Create `go/internal/monitor/store.go` with these concrete definitions and SQL operations:

```go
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
	RuntimeID      string            `json:"runtimeId"`
	Name           string            `json:"name,omitempty"`
	Version        string            `json:"version,omitempty"`
	Host           string            `json:"host,omitempty"`
	Workspace      string            `json:"workspace,omitempty"`
	Labels         map[string]string `json:"labels,omitempty"`
	Status         string            `json:"status"`
	LastSeenAt     string            `json:"lastSeenAt"`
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

func (s *Store) UpsertRuntime(runtimeID string, hello RuntimeHelloPayload, now time.Time) error {
	labels, _ := json.Marshal(hello.Labels)
	_, err := s.db.Exec(`INSERT INTO monitor_runtimes(runtime_id, name, version, host, workspace, labels_json, status, last_seen_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(runtime_id) DO UPDATE SET name=excluded.name, version=excluded.version, host=excluded.host, workspace=excluded.workspace, labels_json=excluded.labels_json, last_seen_at=excluded.last_seen_at`, runtimeID, hello.Name, hello.Version, hello.Host, hello.Workspace, string(labels), RuntimeStatusOnline, now.Format(time.RFC3339Nano))
	return err
}

func (s *Store) MarkRuntimeStatus(runtimeID, status string, now time.Time) error {
	_, err := s.db.Exec(`UPDATE monitor_runtimes SET status = ?, last_seen_at = ? WHERE runtime_id = ?`, status, now.Format(time.RFC3339Nano), runtimeID)
	return err
}

func (s *Store) RecordSnapshot(runtimeID string, snapshot RuntimeSnapshotPayload, at time.Time) error {
	raw, _ := json.Marshal(snapshot)
	_, err := s.db.Exec(`UPDATE monitor_runtimes SET latest_snapshot_json = ?, last_seen_at = ? WHERE runtime_id = ?`, string(raw), at.Format(time.RFC3339Nano), runtimeID)
	return err
}

func (s *Store) RecordEvent(env Envelope) error {
	_, err := s.db.Exec(`INSERT INTO monitor_events(runtime_id, sequence, sent_at, type, payload_json) VALUES (?, ?, ?, ?, ?)`, env.RuntimeID, env.Sequence, env.SentAt.Format(time.RFC3339Nano), env.Type, string(env.Payload))
	return err
}

func (s *Store) ListRuntimes() ([]RuntimeRecord, error) {
	rows, err := s.db.Query(`SELECT runtime_id, name, version, host, workspace, labels_json, status, last_seen_at, latest_snapshot_json FROM monitor_runtimes ORDER BY runtime_id ASC`)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []RuntimeRecord
	for rows.Next() {
		rec, err := scanRuntime(rows)
		if err != nil { return nil, err }
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *Store) GetRuntime(runtimeID string) (*RuntimeRecord, error) {
	row := s.db.QueryRow(`SELECT runtime_id, name, version, host, workspace, labels_json, status, last_seen_at, latest_snapshot_json FROM monitor_runtimes WHERE runtime_id = ?`, runtimeID)
	rec, err := scanRuntime(row)
	if err == sql.ErrNoRows { return nil, nil }
	if err != nil { return nil, err }
	return &rec, nil
}

func (s *Store) ListEvents(filter EventFilter) ([]EventRecord, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 500 { limit = 100 }
	query := `SELECT id, runtime_id, sequence, sent_at, type, payload_json FROM monitor_events WHERE 1=1`
	args := []any{}
	if strings.TrimSpace(filter.RuntimeID) != "" { query += ` AND runtime_id = ?`; args = append(args, filter.RuntimeID) }
	if strings.TrimSpace(filter.Type) != "" { query += ` AND type = ?`; args = append(args, filter.Type) }
	query += ` ORDER BY id DESC LIMIT ?`; args = append(args, limit)
	rows, err := s.db.Query(query, args...)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []EventRecord
	for rows.Next() {
		var rec EventRecord
		var payload string
		if err := rows.Scan(&rec.ID, &rec.RuntimeID, &rec.Sequence, &rec.SentAt, &rec.Type, &payload); err != nil { return nil, err }
		rec.Payload = json.RawMessage(payload)
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *Store) CleanupBefore(cutoff time.Time) (int64, error) {
	result, err := s.db.Exec(`DELETE FROM monitor_events WHERE sent_at < ?`, cutoff.Format(time.RFC3339Nano))
	if err != nil { return 0, err }
	return result.RowsAffected()
}

type runtimeScanner interface{ Scan(dest ...any) error }

func scanRuntime(scanner runtimeScanner) (RuntimeRecord, error) {
	var rec RuntimeRecord
	var labelsJSON, snapshotJSON string
	if err := scanner.Scan(&rec.RuntimeID, &rec.Name, &rec.Version, &rec.Host, &rec.Workspace, &labelsJSON, &rec.Status, &rec.LastSeenAt, &snapshotJSON); err != nil { return RuntimeRecord{}, err }
	_ = json.Unmarshal([]byte(labelsJSON), &rec.Labels)
	_ = json.Unmarshal([]byte(snapshotJSON), &rec.LatestSnapshot)
	if rec.Labels == nil { rec.Labels = map[string]string{} }
	return rec, nil
}
```

- [ ] **Step 4: Run store tests and full monitor package tests**

```bash
go test ./internal/monitor -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit store**

```bash
git add go/internal/monitor/store.go go/internal/monitor/store_test.go
git commit -m "feat: persist monitor runtime history"
```

---

### Task 3: Implement coordinator ingest and read APIs

**Files:**
- Create: `go/internal/monitor/coordinator.go`
- Create: `go/internal/monitor/coordinator_test.go`

- [ ] **Step 1: Write failing coordinator HTTP tests**

Create `go/internal/monitor/coordinator_test.go`:

```go
package monitor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestCoordinatorRejectsMissingToken(t *testing.T) {
	coord := newTestCoordinator(t, "secret")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/monitor/v1/runtimes", nil)
	coord.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestCoordinatorAcceptsRuntimeHelloAndListsRuntime(t *testing.T) {
	coord := newTestCoordinator(t, "secret")
	server := httptest.NewServer(coord)
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/admin/monitor/v1/runtime-stream"
	header := http.Header{"Authorization": []string{"Bearer secret"}}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	env := Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 1, SentAt: time.Now().UTC(), Type: MessageRuntimeHello, Payload: mustRawMessage(t, RuntimeHelloPayload{Name: "Runtime One", Host: "host-a"})}
	if err := conn.WriteJSON(env); err != nil {
		t.Fatalf("write hello: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/monitor/v1/runtimes", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	coord.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body struct{ Runtimes []RuntimeRecord `json:"runtimes"` }
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Runtimes) != 1 || body.Runtimes[0].RuntimeID != "runtime-1" || body.Runtimes[0].Name != "Runtime One" {
		t.Fatalf("body = %+v", body)
	}
}

func TestCoordinatorRecordsSnapshotAndEvents(t *testing.T) {
	coord := newTestCoordinator(t, "secret")
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 1, SentAt: time.Now().UTC(), Type: MessageRuntimeHello, Payload: mustRawMessage(t, RuntimeHelloPayload{Name: "Runtime"})}); err != nil {
		t.Fatalf("hello: %v", err)
	}
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 2, SentAt: time.Now().UTC(), Type: MessageRuntimeSnapshot, Payload: mustRawMessage(t, RuntimeSnapshotPayload{CPUPercent: 40, Goroutines: 12, ActiveTools: 2})}); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if err := coord.handleEnvelope(Envelope{Version: ProtocolVersion, RuntimeID: "runtime-1", Sequence: 3, SentAt: time.Now().UTC(), Type: MessageToolEvent, Payload: mustRawMessage(t, EventPayload{Kind: "failed", ToolName: "bash", Message: "exit status 1"})}); err != nil {
		t.Fatalf("event: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/monitor/v1/runtimes/runtime-1", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	coord.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK { t.Fatalf("detail status = %d body=%s", rec.Code, rec.Body.String()) }
	if !strings.Contains(rec.Body.String(), `"activeTools":2`) { t.Fatalf("detail body = %s", rec.Body.String()) }

	req = httptest.NewRequest(http.MethodGet, "/admin/monitor/v1/events?runtime_id=runtime-1", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	coord.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK { t.Fatalf("events status = %d body=%s", rec.Code, rec.Body.String()) }
	if !strings.Contains(rec.Body.String(), MessageToolEvent) { t.Fatalf("events body = %s", rec.Body.String()) }
}

func newTestCoordinator(t *testing.T, token string) *Coordinator {
	t.Helper()
	store := openTestStore(t)
	t.Cleanup(func() { _ = store.Close() })
	return NewCoordinator(CoordinatorConfig{Store: store, AdminToken: token, MaxPayloadBytes: 64 * 1024})
}
```

- [ ] **Step 2: Run coordinator tests and verify they fail**

```bash
go test ./internal/monitor -run TestCoordinator -count=1
```

Expected: FAIL with undefined coordinator types/functions.

- [ ] **Step 3: Implement coordinator handlers**

Create `go/internal/monitor/coordinator.go` with:

```go
package monitor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type CoordinatorConfig struct {
	Store           *Store
	AdminToken      string
	MaxPayloadBytes int
}

type Coordinator struct {
	store           *Store
	adminToken      string
	maxPayloadBytes int
	mu              sync.Mutex
	latest          map[string]RuntimeRecord
	upgrader        websocket.Upgrader
}

func NewCoordinator(cfg CoordinatorConfig) *Coordinator {
	maxPayload := cfg.MaxPayloadBytes
	if maxPayload <= 0 { maxPayload = 1024 * 1024 }
	return &Coordinator{
		store: cfg.Store, adminToken: strings.TrimSpace(cfg.AdminToken), maxPayloadBytes: maxPayload,
		latest: map[string]RuntimeRecord{},
		upgrader: websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }},
	}
}

func (c *Coordinator) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !c.authorized(r) { http.Error(w, "unauthorized", http.StatusUnauthorized); return }
	switch {
	case r.URL.Path == "/admin/monitor/v1/runtime-stream": c.handleRuntimeStream(w, r)
	case r.URL.Path == "/admin/monitor/v1/runtimes": c.handleRuntimes(w, r)
	case strings.HasPrefix(r.URL.Path, "/admin/monitor/v1/runtimes/"): c.handleRuntimeDetail(w, r)
	case r.URL.Path == "/admin/monitor/v1/events" || r.URL.Path == "/admin/monitor/v1/diagnostics" || r.URL.Path == "/admin/monitor/v1/logs": c.handleEvents(w, r)
	default: http.NotFound(w, r)
	}
}

func (c *Coordinator) authorized(r *http.Request) bool {
	if c.adminToken == "" { return false }
	return strings.TrimSpace(r.Header.Get("Authorization")) == "Bearer "+c.adminToken
}

func (c *Coordinator) handleRuntimeStream(w http.ResponseWriter, r *http.Request) {
	conn, err := c.upgrader.Upgrade(w, r, nil)
	if err != nil { return }
	defer conn.Close()
	for {
		var env Envelope
		if err := conn.ReadJSON(&env); err != nil { return }
		if err := c.handleEnvelope(env); err != nil {
			_ = conn.WriteJSON(map[string]string{"status": "error", "error": err.Error()})
			continue
		}
		_ = conn.WriteJSON(map[string]string{"status": "ok"})
	}
}

func (c *Coordinator) handleEnvelope(env Envelope) error {
	if err := env.Validate(c.maxPayloadBytes); err != nil { return err }
	now := time.Now().UTC()
	switch env.Type {
	case MessageRuntimeHello:
		var payload RuntimeHelloPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil { return fmt.Errorf("decode runtime_hello: %w", err) }
		if err := c.store.UpsertRuntime(env.RuntimeID, payload, now); err != nil { return err }
	case MessageRuntimeSnapshot:
		var payload RuntimeSnapshotPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil { return fmt.Errorf("decode runtime_snapshot: %w", err) }
		if err := c.store.RecordSnapshot(env.RuntimeID, payload, now); err != nil { return err }
	case MessageSessionEvent, MessageTurnEvent, MessageToolEvent, MessageDiagnosticEvent, MessageLogEvent, MessageRuntimeShutdown:
		if err := c.store.RecordEvent(env); err != nil { return err }
		if env.Type == MessageRuntimeShutdown { _ = c.store.MarkRuntimeStatus(env.RuntimeID, RuntimeStatusOffline, now) }
	}
	if rec, err := c.store.GetRuntime(env.RuntimeID); err == nil && rec != nil {
		c.mu.Lock(); c.latest[env.RuntimeID] = *rec; c.mu.Unlock()
	}
	return nil
}

func (c *Coordinator) handleRuntimes(w http.ResponseWriter, r *http.Request) {
	runtimes, err := c.store.ListRuntimes()
	writeJSONOrError(w, map[string]any{"runtimes": runtimes}, err)
}

func (c *Coordinator) handleRuntimeDetail(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/admin/monitor/v1/runtimes/")
	rec, err := c.store.GetRuntime(id)
	if err != nil { writeJSONOrError(w, nil, err); return }
	if rec == nil { http.NotFound(w, r); return }
	writeJSONOrError(w, rec, nil)
}

func (c *Coordinator) handleEvents(w http.ResponseWriter, r *http.Request) {
	filter := EventFilter{RuntimeID: r.URL.Query().Get("runtime_id"), Type: r.URL.Query().Get("type"), Limit: 100}
	if r.URL.Path == "/admin/monitor/v1/diagnostics" { filter.Type = MessageDiagnosticEvent }
	if r.URL.Path == "/admin/monitor/v1/logs" { filter.Type = MessageLogEvent }
	events, err := c.store.ListEvents(filter)
	writeJSONOrError(w, map[string]any{"events": events}, err)
}

func writeJSONOrError(w http.ResponseWriter, value any, err error) {
	if err != nil { http.Error(w, err.Error(), http.StatusInternalServerError); return }
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
```

- [ ] **Step 4: Run coordinator tests and full monitor tests**

```bash
go test ./internal/monitor -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit coordinator**

```bash
git add go/internal/monitor/coordinator.go go/internal/monitor/coordinator_test.go
git commit -m "feat: add monitor coordinator ingest api"
```

---

### Task 4: Add minimal dashboard page

**Files:**
- Create: `go/internal/monitor/dashboard.go`
- Modify: `go/internal/monitor/coordinator.go`
- Modify: `go/internal/monitor/coordinator_test.go`

- [ ] **Step 1: Add failing dashboard test**

Append to `go/internal/monitor/coordinator_test.go`:

```go
func TestCoordinatorServesDashboardHTML(t *testing.T) {
	coord := newTestCoordinator(t, "secret")
	req := httptest.NewRequest(http.MethodGet, "/admin/monitor", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	coord.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "TasteCode Runtime Monitor") || !strings.Contains(body, "/admin/monitor/v1/runtimes") {
		t.Fatalf("dashboard body = %s", body)
	}
}
```

- [ ] **Step 2: Run dashboard test and verify it fails**

```bash
go test ./internal/monitor -run TestCoordinatorServesDashboardHTML -count=1
```

Expected: FAIL with 404.

- [ ] **Step 3: Implement dashboard HTML handler**

Create `go/internal/monitor/dashboard.go`:

```go
package monitor

import "net/http"

const dashboardHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>TasteCode Runtime Monitor</title>
  <style>
    body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;margin:24px;background:#0f172a;color:#e2e8f0}
    h1{margin-bottom:4px}.muted{color:#94a3b8}.card{background:#111827;border:1px solid #334155;border-radius:12px;padding:16px;margin:12px 0}
    table{width:100%;border-collapse:collapse}th,td{border-bottom:1px solid #334155;padding:8px;text-align:left}code{color:#93c5fd}
  </style>
</head>
<body>
  <h1>TasteCode Runtime Monitor</h1>
  <p class="muted">Read-only central coordinator dashboard.</p>
  <div class="card"><strong>Fleet API:</strong> <code>/admin/monitor/v1/runtimes</code></div>
  <div class="card"><table id="runtimes"><thead><tr><th>Runtime</th><th>Status</th><th>Host</th><th>CPU</th><th>RAM</th><th>Goroutines</th><th>Active Tools</th></tr></thead><tbody></tbody></table></div>
<script>
async function loadRuntimes(){
  const res = await fetch('/admin/monitor/v1/runtimes', {headers: {'Authorization': localStorage.monitorToken ? 'Bearer '+localStorage.monitorToken : ''}});
  if(!res.ok){document.querySelector('#runtimes tbody').innerHTML='<tr><td colspan="7">Set localStorage.monitorToken to the admin token, then refresh.</td></tr>';return;}
  const body = await res.json();
  document.querySelector('#runtimes tbody').innerHTML = (body.runtimes || []).map(r => '<tr><td>'+r.runtimeId+'</td><td>'+r.status+'</td><td>'+(r.host||'')+'</td><td>'+(r.latestSnapshot?.cpuPercent||0)+'</td><td>'+(r.latestSnapshot?.memoryBytes||0)+'</td><td>'+(r.latestSnapshot?.goroutines||0)+'</td><td>'+(r.latestSnapshot?.activeTools||0)+'</td></tr>').join('') || '<tr><td colspan="7">No runtimes connected.</td></tr>';
}
loadRuntimes(); setInterval(loadRuntimes, 5000);
</script>
</body>
</html>`

func (c *Coordinator) handleDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(dashboardHTML))
}
```

Modify the `ServeHTTP` switch in `go/internal/monitor/coordinator.go` to add this case before API cases:

```go
case r.URL.Path == "/admin/monitor":
	c.handleDashboard(w, r)
```

- [ ] **Step 4: Run monitor tests**

```bash
go test ./internal/monitor -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit dashboard**

```bash
git add go/internal/monitor/dashboard.go go/internal/monitor/coordinator.go go/internal/monitor/coordinator_test.go
git commit -m "feat: serve monitor dashboard"
```

---

### Task 5: Add `tastecode monitor` coordinator CLI mode

**Files:**
- Modify: `go/internal/cli/args.go`
- Modify: `go/internal/cli/help.go`
- Modify: `go/internal/cli/args_test.go`
- Modify: `go/cmd/tastecode/main.go`
- Modify: `go/cmd/tastecode/main_test.go`

- [ ] **Step 1: Add failing CLI parser tests**

Append to `go/internal/cli/args_test.go`:

```go
func TestParseMonitorCommand(t *testing.T) {
	action, err := ParseArgs([]string{"monitor", "--host", "127.0.0.1", "--port", "9999", "--token", "secret", "--retention-days", "14"})
	if err != nil { t.Fatalf("ParseArgs: %v", err) }
	monitor, ok := action.(*Monitor)
	if !ok { t.Fatalf("action = %T, want *Monitor", action) }
	if monitor.Host != "127.0.0.1" || monitor.Port != 9999 || monitor.Token != "secret" || monitor.RetentionDays != 14 {
		t.Fatalf("monitor = %+v", monitor)
	}
}

func TestParseMonitorCommandRejectsMissingToken(t *testing.T) {
	_, err := ParseArgs([]string{"monitor", "--host", "127.0.0.1"})
	if err == nil || !strings.Contains(err.Error(), "--token is required") {
		t.Fatalf("err = %v, want token required", err)
	}
}
```

If `args_test.go` does not already import `strings`, add it to the import block.

- [ ] **Step 2: Run CLI parser tests and verify they fail**

```bash
go test ./internal/cli -run TestParseMonitor -count=1
```

Expected: FAIL because `Monitor` action does not exist.

- [ ] **Step 3: Implement CLI action and parser**

In `go/internal/cli/args.go`, add near other action structs:

```go
// Monitor starts the central read-only runtime monitor coordinator.
type Monitor struct {
	Host          string
	Port          int
	Token         string
	RetentionDays int
	StorePath     string
}

func (*Monitor) isCliAction() {}
```

In `ParseArgs`, include `monitor` in the local subcommand switch next to `web`, `diagnostics`, and other local commands. Add parser function:

```go
func parseMonitorArgs(args []string) (CliAction, error) {
	monitor := &Monitor{Host: "127.0.0.1", Port: 8775, RetentionDays: 30}
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--host":
			if i+1 >= len(args) { return nil, fmt.Errorf("missing value for --host") }
			monitor.Host = args[i+1]; i++
		case strings.HasPrefix(arg, "--host="):
			monitor.Host = strings.TrimPrefix(arg, "--host=")
		case arg == "--port":
			if i+1 >= len(args) { return nil, fmt.Errorf("missing value for --port") }
			port, err := parseWebPort(args[i+1]); if err != nil { return nil, err }
			monitor.Port = port; i++
		case strings.HasPrefix(arg, "--port="):
			port, err := parseWebPort(strings.TrimPrefix(arg, "--port=")); if err != nil { return nil, err }
			monitor.Port = port
		case arg == "--token":
			if i+1 >= len(args) { return nil, fmt.Errorf("missing value for --token") }
			monitor.Token = args[i+1]; i++
		case strings.HasPrefix(arg, "--token="):
			monitor.Token = strings.TrimPrefix(arg, "--token=")
		case arg == "--retention-days":
			if i+1 >= len(args) { return nil, fmt.Errorf("missing value for --retention-days") }
			days, err := strconv.Atoi(args[i+1]); if err != nil || days <= 0 { return nil, fmt.Errorf("invalid value for --retention-days: %s", args[i+1]) }
			monitor.RetentionDays = days; i++
		case strings.HasPrefix(arg, "--retention-days="):
			value := strings.TrimPrefix(arg, "--retention-days=")
			days, err := strconv.Atoi(value); if err != nil || days <= 0 { return nil, fmt.Errorf("invalid value for --retention-days: %s", value) }
			monitor.RetentionDays = days
		case arg == "--store":
			if i+1 >= len(args) { return nil, fmt.Errorf("missing value for --store") }
			monitor.StorePath = args[i+1]; i++
		case strings.HasPrefix(arg, "--store="):
			monitor.StorePath = strings.TrimPrefix(arg, "--store=")
		default:
			return nil, fmt.Errorf("unknown monitor option: %s", arg)
		}
	}
	if strings.TrimSpace(monitor.Token) == "" { return nil, fmt.Errorf("--token is required for monitor") }
	if strings.TrimSpace(monitor.Host) == "" { return nil, fmt.Errorf("--host cannot be empty") }
	return monitor, nil
}
```

Update help text in `go/internal/cli/help.go` to include:

```text
  monitor              Start central runtime monitor coordinator
  monitor --token KEY  Serve monitor UI and ingest APIs
```

- [ ] **Step 4: Add coordinator runner in main**

In `go/cmd/tastecode/main.go`, add import if missing:

```go
monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
```

Add switch case in `main()`:

```go
case *cli.Monitor:
	if err := runMonitor(context.Background(), a); err != nil {
		fmt.Fprintf(os.Stderr, "monitor error: %v\n", err)
		os.Exit(1)
	}
```

Add function near `runGatewayServer`:

```go
func runMonitor(ctx context.Context, action *cli.Monitor) error {
	cwd, err := os.Getwd()
	if err != nil { return err }
	storePath := strings.TrimSpace(action.StorePath)
	if storePath == "" { storePath = monitorpkg.DefaultStorePath(cwd) }
	store, err := monitorpkg.OpenStore(storePath)
	if err != nil { return err }
	defer store.Close()
	coord := monitorpkg.NewCoordinator(monitorpkg.CoordinatorConfig{Store: store, AdminToken: action.Token, MaxPayloadBytes: 1024 * 1024})
	addr := net.JoinHostPort(action.Host, strconv.Itoa(action.Port))
	httpServer := &http.Server{Addr: addr, Handler: coord, ReadHeaderTimeout: 5 * time.Second}
	go func() { <-ctx.Done(); _ = httpServer.Shutdown(context.Background()) }()
	fmt.Printf("TasteCode runtime monitor\n  URL http://%s/admin/monitor\n", addr)
	if action.RetentionDays > 0 {
		_, _ = store.CleanupBefore(time.Now().UTC().Add(-time.Duration(action.RetentionDays) * 24 * time.Hour))
	}
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed { return err }
	return nil
}
```

- [ ] **Step 5: Run parser and command package tests**

```bash
go test ./internal/cli -run TestParseMonitor -count=1
go test ./cmd/tastecode -run Test -count=1
```

Expected: PASS. If existing `cmd/tastecode` tests are broad and slow, record the exact failing unrelated test before proceeding.

- [ ] **Step 6: Commit monitor CLI mode**

```bash
git add go/internal/cli/args.go go/internal/cli/help.go go/internal/cli/args_test.go go/cmd/tastecode/main.go go/cmd/tastecode/main_test.go
git commit -m "feat: add monitor coordinator command"
```

---

### Task 6: Add runtime monitor config

**Files:**
- Modify: `go/internal/config/types.go`
- Modify: `go/internal/config/config_test.go`

- [ ] **Step 1: Add failing config tests**

Append to `go/internal/config/config_test.go`:

```go
func TestRuntimeMonitorConfigParses(t *testing.T) {
	dir := t.TempDir()
	settings := `{
	  "monitor": {
	    "enabled": true,
	    "coordinatorURL": "ws://127.0.0.1:8775/admin/monitor/v1/runtime-stream",
	    "token": "secret",
	    "runtimeID": "runtime-1",
	    "name": "Runtime One",
	    "labels": {"team":"ops"},
	    "snapshotIntervalMs": 2500
	  }
	}`
	if err := os.MkdirAll(filepath.Join(dir, ".tastecode"), 0o755); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(dir, ".tastecode", "settings.json"), []byte(settings), 0o644); err != nil { t.Fatal(err) }
	cfg, err := LoadFromDir(dir)
	if err != nil { t.Fatalf("LoadFromDir: %v", err) }
	monitor := cfg.FeatureConfig.Monitor
	if !monitor.Enabled || monitor.CoordinatorURL == "" || monitor.Token != "secret" || monitor.RuntimeID != "runtime-1" || monitor.Labels["team"] != "ops" || monitor.SnapshotIntervalMS != 2500 {
		t.Fatalf("monitor = %+v", monitor)
	}
}
```

Ensure imports include `os` and `path/filepath` if not already present.

- [ ] **Step 2: Run config test and verify it fails**

```bash
go test ./internal/config -run TestRuntimeMonitorConfigParses -count=1
```

Expected: FAIL because `Monitor` config field does not exist.

- [ ] **Step 3: Implement config structs and JSON mapping**

In `go/internal/config/types.go`, add this struct near `WebUIConfig`:

```go
// MonitorConfig controls optional central runtime monitor reporting.
type MonitorConfig struct {
	Enabled            bool              `json:"enabled,omitempty"`
	CoordinatorURL     string            `json:"coordinatorURL,omitempty"`
	Token              string            `json:"token,omitempty"`
	RuntimeID          string            `json:"runtimeID,omitempty"`
	Name               string            `json:"name,omitempty"`
	Labels             map[string]string `json:"labels,omitempty"`
	SnapshotIntervalMS int               `json:"snapshotIntervalMs,omitempty"`
}
```

Add the field to `RuntimeFeatureConfig`:

```go
Monitor MonitorConfig
```

Update the config decoding path in `go/internal/config/types.go` so top-level JSON key `monitor` maps into `FeatureConfig.Monitor`. Follow the existing pattern used for `webUI`, `performance`, and `knowledgeGraph`: add a `Monitor MonitorConfig `json:"monitor,omitempty"`` field to the raw settings struct used by `LoadFromDir`, then copy it into `RuntimeFeatureConfig.Monitor` during normalization/merge.

Add this object to `DefaultSettingsJSON` after `webUI`:

```json
  "monitor": {
    "enabled": false,
    "coordinatorURL": "",
    "token": "",
    "runtimeID": "",
    "name": "",
    "labels": {},
    "snapshotIntervalMs": 5000
  },
```

- [ ] **Step 4: Run config tests**

```bash
go test ./internal/config -run TestRuntimeMonitorConfigParses -count=1
go test ./internal/config -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit monitor config**

```bash
git add go/internal/config/types.go go/internal/config/config_test.go
git commit -m "feat: add runtime monitor config"
```

---

### Task 7: Implement runtime monitor agent

**Files:**
- Create: `go/internal/monitor/agent.go`
- Create: `go/internal/monitor/agent_test.go`

- [ ] **Step 1: Write failing agent tests**

Create `go/internal/monitor/agent_test.go`:

```go
package monitor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestAgentDisabledWithoutConfig(t *testing.T) {
	agent := NewAgent(AgentConfig{})
	if agent.Enabled() {
		t.Fatal("agent enabled with empty config")
	}
}

func TestAgentBuildsHelloAndSnapshot(t *testing.T) {
	agent := NewAgent(AgentConfig{CoordinatorURL: "ws://example.invalid", Token: "secret", RuntimeID: "runtime-1", Name: "Runtime", Workspace: "/tmp/work", SnapshotInterval: time.Second})
	hello := agent.helloEnvelope()
	if hello.Type != MessageRuntimeHello || hello.RuntimeID != "runtime-1" {
		t.Fatalf("hello = %+v", hello)
	}
	var helloPayload RuntimeHelloPayload
	if err := json.Unmarshal(hello.Payload, &helloPayload); err != nil { t.Fatal(err) }
	if helloPayload.Name != "Runtime" || helloPayload.Workspace != "/tmp/work" {
		t.Fatalf("hello payload = %+v", helloPayload)
	}
	snapshot := agent.snapshotEnvelope()
	if snapshot.Type != MessageRuntimeSnapshot || snapshot.Sequence <= hello.Sequence {
		t.Fatalf("snapshot = %+v hello = %+v", snapshot, hello)
	}
	var snapshotPayload RuntimeSnapshotPayload
	if err := json.Unmarshal(snapshot.Payload, &snapshotPayload); err != nil { t.Fatal(err) }
	if snapshotPayload.Goroutines <= 0 || snapshotPayload.UptimeSeconds < 0 {
		t.Fatalf("snapshot payload = %+v", snapshotPayload)
	}
}

func TestAgentStreamsHelloToCoordinator(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	received := make(chan Envelope, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" { t.Errorf("auth = %q", r.Header.Get("Authorization")) }
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil { t.Errorf("upgrade: %v", err); return }
		defer conn.Close()
		var env Envelope
		if err := conn.ReadJSON(&env); err != nil { t.Errorf("read: %v", err); return }
		received <- env
	}))
	defer server.Close()

	agent := NewAgent(AgentConfig{CoordinatorURL: "ws" + server.URL[len("http"):], Token: "secret", RuntimeID: "runtime-1", SnapshotInterval: time.Hour})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go agent.Run(ctx)
	select {
	case env := <-received:
		if env.Type != MessageRuntimeHello || env.RuntimeID != "runtime-1" { t.Fatalf("env = %+v", env) }
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for hello")
	}
}
```

- [ ] **Step 2: Run agent tests and verify they fail**

```bash
go test ./internal/monitor -run TestAgent -count=1
```

Expected: FAIL because `Agent` does not exist.

- [ ] **Step 3: Implement the agent**

Create `go/internal/monitor/agent.go`:

```go
package monitor

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	goruntime "runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

type AgentConfig struct {
	CoordinatorURL   string
	Token            string
	RuntimeID        string
	Name             string
	Version          string
	Workspace        string
	Labels           map[string]string
	Provider         string
	Model            string
	SnapshotInterval time.Duration
	BackoffInitial   time.Duration
	BackoffMax       time.Duration
}

type Agent struct {
	cfg      AgentConfig
	started  time.Time
	sequence atomic.Uint64
}

func NewAgent(cfg AgentConfig) *Agent {
	if cfg.SnapshotInterval <= 0 { cfg.SnapshotInterval = 5 * time.Second }
	if cfg.BackoffInitial <= 0 { cfg.BackoffInitial = 250 * time.Millisecond }
	if cfg.BackoffMax <= 0 { cfg.BackoffMax = 30 * time.Second }
	if strings.TrimSpace(cfg.RuntimeID) == "" {
		host, _ := os.Hostname()
		cfg.RuntimeID = "runtime-" + strings.TrimSpace(host)
	}
	return &Agent{cfg: cfg, started: time.Now().UTC()}
}

func (a *Agent) Enabled() bool {
	return strings.TrimSpace(a.cfg.CoordinatorURL) != "" && strings.TrimSpace(a.cfg.Token) != ""
}

func (a *Agent) Run(ctx context.Context) {
	if !a.Enabled() { return }
	backoff := a.cfg.BackoffInitial
	for ctx.Err() == nil {
		if err := a.runOnce(ctx); err == nil { return }
		select {
		case <-ctx.Done(): return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > a.cfg.BackoffMax { backoff = a.cfg.BackoffMax }
	}
}

func (a *Agent) runOnce(ctx context.Context) error {
	header := http.Header{"Authorization": []string{"Bearer " + a.cfg.Token}}
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, a.cfg.CoordinatorURL, header)
	if err != nil { return err }
	defer conn.Close()
	if err := conn.WriteJSON(a.helloEnvelope()); err != nil { return err }
	ticker := time.NewTicker(a.cfg.SnapshotInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = conn.WriteJSON(a.shutdownEnvelope())
			return nil
		case <-ticker.C:
			if err := conn.WriteJSON(a.snapshotEnvelope()); err != nil { return err }
		}
	}
}

func (a *Agent) helloEnvelope() Envelope {
	host, _ := os.Hostname()
	return a.envelope(MessageRuntimeHello, RuntimeHelloPayload{Name: a.cfg.Name, Version: a.cfg.Version, Host: host, Workspace: a.cfg.Workspace, Labels: a.cfg.Labels, Capabilities: []string{"runtime_snapshot", "events", "logs"}})
}

func (a *Agent) snapshotEnvelope() Envelope {
	var mem goruntime.MemStats
	goruntime.ReadMemStats(&mem)
	return a.envelope(MessageRuntimeSnapshot, RuntimeSnapshotPayload{MemoryBytes: mem.Alloc, Goroutines: goruntime.NumGoroutine(), UptimeSeconds: int64(time.Since(a.started).Seconds()), Provider: a.cfg.Provider, Model: a.cfg.Model})
}

func (a *Agent) shutdownEnvelope() Envelope {
	return a.envelope(MessageRuntimeShutdown, EventPayload{Kind: "shutdown", Message: "runtime monitor agent stopped", OccurredAt: time.Now().UTC()})
}

func (a *Agent) envelope(kind string, payload any) Envelope {
	raw, _ := json.Marshal(payload)
	return Envelope{Version: ProtocolVersion, RuntimeID: a.cfg.RuntimeID, Sequence: a.sequence.Add(1), SentAt: time.Now().UTC(), Type: kind, Payload: raw}
}
```

- [ ] **Step 4: Run agent and monitor tests**

```bash
go test ./internal/monitor -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit agent**

```bash
git add go/internal/monitor/agent.go go/internal/monitor/agent_test.go
git commit -m "feat: add runtime monitor agent"
```

---

### Task 8: Wire runtime agent into web/runtime startup

**Files:**
- Modify: `go/cmd/tastecode/main.go`
- Modify: `go/cmd/tastecode/main_test.go`

- [ ] **Step 1: Add a focused config-to-agent test**

In `go/cmd/tastecode/main_test.go`, add:

```go
func TestMonitorAgentConfigFromFeatureConfig(t *testing.T) {
	feature := config.RuntimeFeatureConfig{
		Monitor: config.MonitorConfig{
			Enabled: true,
			CoordinatorURL: "ws://127.0.0.1:8775/admin/monitor/v1/runtime-stream",
			Token: "secret",
			RuntimeID: "runtime-1",
			Name: "Runtime One",
			Labels: map[string]string{"team": "ops"},
			SnapshotIntervalMS: 2500,
		},
	}
	agentCfg, ok := monitorAgentConfigFromFeature(feature, "/tmp/work", "anthropic", "claude")
	if !ok { t.Fatal("ok = false") }
	if agentCfg.CoordinatorURL == "" || agentCfg.Token != "secret" || agentCfg.RuntimeID != "runtime-1" || agentCfg.Workspace != "/tmp/work" || agentCfg.Provider != "anthropic" || agentCfg.Model != "claude" || agentCfg.SnapshotInterval != 2500*time.Millisecond {
		t.Fatalf("agentCfg = %+v", agentCfg)
	}
}

func TestMonitorAgentConfigDisabledWhenIncomplete(t *testing.T) {
	feature := config.RuntimeFeatureConfig{Monitor: config.MonitorConfig{Enabled: true, Token: "secret"}}
	_, ok := monitorAgentConfigFromFeature(feature, "/tmp/work", "anthropic", "claude")
	if ok { t.Fatal("ok = true, want false without coordinator URL") }
}
```

Add imports for `time` and `monitorpkg` only if needed; because `main_test.go` is package `main`, helper return type can be inferred in assertions without importing monitor package if the helper returns it.

- [ ] **Step 2: Run the new test and verify it fails**

```bash
go test ./cmd/tastecode -run TestMonitorAgentConfig -count=1
```

Expected: FAIL because `monitorAgentConfigFromFeature` does not exist.

- [ ] **Step 3: Implement config-to-agent helper and startup**

In `go/cmd/tastecode/main.go`, add import alias if not already present:

```go
monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
```

Add helper near `runReplFrontend` helpers:

```go
func monitorAgentConfigFromFeature(feature config.RuntimeFeatureConfig, cwd, provider, model string) (monitorpkg.AgentConfig, bool) {
	mon := feature.Monitor
	if !mon.Enabled || strings.TrimSpace(mon.CoordinatorURL) == "" || strings.TrimSpace(mon.Token) == "" {
		return monitorpkg.AgentConfig{}, false
	}
	interval := time.Duration(mon.SnapshotIntervalMS) * time.Millisecond
	if interval <= 0 { interval = 5 * time.Second }
	return monitorpkg.AgentConfig{CoordinatorURL: mon.CoordinatorURL, Token: mon.Token, RuntimeID: mon.RuntimeID, Name: mon.Name, Workspace: cwd, Labels: mon.Labels, Provider: provider, Model: model, SnapshotInterval: interval}, true
}
```

After `client` and `sess` are initialized in `runReplFrontend`, start the agent in the background:

```go
if agentCfg, ok := monitorAgentConfigFromFeature(cfg.FeatureConfig, cwd, client.Provider().String(), client.Model()); ok {
	agent := monitorpkg.NewAgent(agentCfg)
	monitorCtx, monitorCancel := context.WithCancel(context.Background())
	defer monitorCancel()
	go agent.Run(monitorCtx)
	monitor.Info("monitor.agent_started", "session_id", sess.SessionID, "runtime_id", agentCfg.RuntimeID, "coordinator_url", agentCfg.CoordinatorURL)
}
```

Place this after `monitor` is initialized so failures can be logged, and before entering REPL/web serving. Do not return an error if the agent cannot connect; the agent handles retry.

- [ ] **Step 4: Run command tests**

```bash
go test ./cmd/tastecode -run TestMonitorAgentConfig -count=1
go test ./cmd/tastecode -count=1
```

Expected: PASS, unless unrelated existing command tests fail; record unrelated failures with exact names.

- [ ] **Step 5: Commit runtime wiring**

```bash
git add go/cmd/tastecode/main.go go/cmd/tastecode/main_test.go
git commit -m "feat: wire runtime monitor agent"
```

---

### Task 9: Final integration verification and docs polish

**Files:**
- Modify: `docs/AutoByTaste/plans/2026-05-09-central-go-runtime-smart-monitor.md` only if implementation discoveries require plan corrections before execution continues.
- No product docs are required for v1 beyond CLI help unless the implementing worker adds a README snippet.

- [ ] **Step 1: Run targeted package tests**

```bash
go test ./internal/monitor -count=1
go test ./internal/config -count=1
go test ./internal/cli -count=1
go test ./cmd/tastecode -count=1
```

Expected: PASS.

- [ ] **Step 2: Run broader Go tests for touched areas**

```bash
go test ./internal/webui ./internal/runtime ./internal/session ./cmd/tastecode -count=1
```

Expected: PASS. If an unrelated pre-existing failure appears, capture package, test name, and output in the implementation notes.

- [ ] **Step 3: Manual smoke test coordinator startup**

Run in one terminal from `/Users/dev/autobytaste/taste-code/go`:

```bash
go run ./cmd/tastecode monitor --token secret --host 127.0.0.1 --port 8775 --store /tmp/tastecode-monitor-smoke.sqlite
```

Expected output includes:

```text
TasteCode runtime monitor
  URL http://127.0.0.1:8775/admin/monitor
```

- [ ] **Step 4: Manual smoke test runtime reporting**

In another terminal from `/Users/dev/autobytaste/taste-code/go`, create a temporary project settings file:

```bash
mkdir -p .tastecode
cat > .tastecode/settings.json <<'JSON'
{
  "monitor": {
    "enabled": true,
    "coordinatorURL": "ws://127.0.0.1:8775/admin/monitor/v1/runtime-stream",
    "token": "secret",
    "runtimeID": "local-smoke-runtime",
    "name": "Local Smoke Runtime",
    "labels": {"env":"smoke"},
    "snapshotIntervalMs": 1000
  }
}
JSON
go run ./cmd/tastecode web --host 127.0.0.1 --port 8765 --no-open --no-tunnel
```

Expected: the web runtime starts normally. The coordinator dashboard/API shows `local-smoke-runtime`.

Verify with:

```bash
curl -s -H 'Authorization: Bearer secret' http://127.0.0.1:8775/admin/monitor/v1/runtimes | grep local-smoke-runtime
```

Expected: `grep` finds `local-smoke-runtime`.

- [ ] **Step 5: Cleanup manual smoke files**

```bash
rm -f /tmp/tastecode-monitor-smoke.sqlite /tmp/tastecode-monitor-smoke.sqlite-shm /tmp/tastecode-monitor-smoke.sqlite-wal
```

If the `.tastecode/settings.json` file existed before the smoke test, restore it from backup instead of deleting it.

- [ ] **Step 6: Final commit if smoke fixes were needed**

If any fixes were required during smoke testing:

```bash
git add go/internal/monitor go/internal/config go/internal/cli go/cmd/tastecode
git commit -m "fix: stabilize runtime monitor smoke flow"
```

If no fixes were required, do not create an empty commit.

---

## Self-Review Notes

Spec coverage:

- Central coordinator service: Tasks 3, 4, and 5.
- Runtime streaming agents: Tasks 7 and 8.
- Static config: Task 6.
- Shared token auth: Tasks 3 and 5.
- SQLite history and retention: Task 2 and Task 5.
- Go web UI: Task 4.
- Read-only behavior: Tasks 3–5 expose only GET/read stream plus runtime ingest; no mutation APIs are planned.
- Operational details: protocol/store preserve raw JSON payloads in Tasks 1–3.
- Best-effort runtime behavior: Task 7 reconnects in background and Task 8 starts it without blocking runtime startup.

Implementation risk notes:

- The exact config loader internals in `go/internal/config/types.go` must be followed during Task 6; use existing `webUI` and `performance` parsing as the template.
- CPU percent is allowed to be zero in the first agent implementation because portable CPU sampling is not already present; memory, goroutines, and uptime provide the v1 baseline and the protocol leaves CPU available for later improvement.
- Browser dashboard token handling is intentionally minimal for v1. APIs remain protected; operators can set `localStorage.monitorToken` for the private deployment dashboard.
