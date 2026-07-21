# Badger Durable LLM Turn Event Stream Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a Badger-backed durable LLM turn event stream where raw events are canonical forever-retained history and Badger materialized views drive efficient UI invalidation/reconnect behavior.

**Architecture:** Add focused Go packages for durable turn events, Badger-backed persistence, deterministic projection/materialization, and debug/view APIs. Integrate them behind the existing `webui` turn stream first as a compatibility layer: existing NDJSON events continue to work, while new canonical `stream/v1/...` records and `view/v1/...` snapshots are written and exposed. Flutter then learns to track view versions and fetch snapshots on invalidation without losing support for legacy raw text events.

**Tech Stack:** Go, Badger via `go/internal/kvstore`, existing `go/internal/webui` HTTP NDJSON turn stream, existing runtime/session history, Flutter/Dart runtime API client and chat UI state, Go `testing`, Flutter `flutter test`.

---

## Reference documents

- Approved spec: `docs/AutoByTaste/specs/2026-07-21-badger-durable-llm-turn-event-stream-design.md`
- Existing Badger wrapper: `go/internal/kvstore/store.go`
- Runtime Badger access: `go/internal/runtimestore/badger.go`
- Current turn stream server: `go/internal/webui/turn_handlers.go`
- Current in-memory turn hub: `go/internal/webui/turn_event_hub.go`
- Current stream DTO: `go/internal/webui/api_types.go`
- Current stream tests: `go/internal/webui/turn_ndjson_test.go`
- Flutter turn client: `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`
- Flutter turn stream UI: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`

## Scope and sequencing

This plan is intentionally incremental. Do not remove the existing in-memory hub or legacy NDJSON event types in the first pass. The first working milestone is: every streamed chat turn writes canonical Badger events and materialized Badger views, while existing clients still render normally. Later tasks add view fetch APIs, invalidation events, Flutter version tracking, and debug replay.

## File structure

Create a new package instead of growing `webui` further:

- `go/internal/turnstream/events.go` — canonical event envelope, event type constants, producer constants, validation helpers.
- `go/internal/turnstream/keys.go` — Badger namespace/key builders for `stream/v1/...` and `view/v1/...`.
- `go/internal/turnstream/store.go` — `Store` wrapper over `kvstore.Store` with append/get/list methods.
- `go/internal/turnstream/materializer.go` — deterministic projection from canonical events into view structs.
- `go/internal/turnstream/views.go` — serialized view DTOs for turn state, assistant message, tool state, and metrics.
- `go/internal/turnstream/legacy.go` — conversion from current `webui.streamEvent` concepts into canonical turn events; keep package boundaries clean by exposing generic constructors, not importing `webui`.
- `go/internal/turnstream/test_helpers_test.go` — test helpers for temporary Badger stores and fixture events.
- `go/internal/webui/turn_event_persistence.go` — webui adapter that maps `streamEvent` to `turnstream.Event`, appends it, runs materialization, and emits invalidations.
- `go/internal/webui/turn_event_views_handlers.go` — HTTP handlers for materialized view fetch and debug replay.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_turn_views.dart` — Dart DTOs for view invalidations and snapshots.
- Modify `go/internal/webui/routes.go`, `go/internal/webui/api_types.go`, `go/internal/webui/turn_handlers.go`, `go/internal/webui/turn_event_hub.go`, `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`, and `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart` only at integration points.

---

### Task 1: Canonical event model and deterministic event IDs

**Files:**
- Create: `go/internal/turnstream/events.go`
- Create: `go/internal/turnstream/events_test.go`

- [ ] **Step 1: Write failing tests for event validation and assistant-delta authorization**

Create `go/internal/turnstream/events_test.go`:

```go
package turnstream

import "testing"

func TestEventValidateRequiresCanonicalFields(t *testing.T) {
	event := Event{
		SchemaVersion: 1,
		Codec:         CodecJSON,
		EventID:       "01J-test",
		WorkspaceID:   "workspace",
		SessionID:     "chat-a",
		TurnID:        "turn-1",
		ProducerID:    "model-a",
		ProducerType:  ProducerModelStream,
		ProducerSeq:   1,
		EventType:     EventAssistantContentDelta,
		CreatedAt:     "2026-07-21T00:00:00Z",
		Payload:       []byte(`{"text":"hi"}`),
	}
	if err := event.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	event.WorkspaceID = ""
	if err := event.Validate(); err == nil {
		t.Fatal("Validate() succeeded without workspace id")
	}
}

func TestAssistantContentDeltaRequiresAuthorizedModelProducer(t *testing.T) {
	event := Event{
		SchemaVersion:      1,
		Codec:              CodecJSON,
		EventID:            "01J-test",
		WorkspaceID:        "workspace",
		SessionID:          "chat-a",
		TurnID:             "turn-1",
		ProducerID:         "tool-a",
		ProducerType:       ProducerToolRunner,
		ProducerSeq:        1,
		EventType:          EventAssistantContentDelta,
		CreatedAt:          "2026-07-21T00:00:00Z",
		AssistantMessageID: "assistant-1",
		Payload:            []byte(`{"text":"bad"}`),
	}
	if event.AssistantDeltaAuthorized("model-a") {
		t.Fatal("tool runner was authorized to emit assistant content")
	}
	event.ProducerID = "model-a"
	event.ProducerType = ProducerModelStream
	if !event.AssistantDeltaAuthorized("model-a") {
		t.Fatal("model stream producer was not authorized")
	}
}

func TestNewEventIDSortsByLogicalOrder(t *testing.T) {
	first := NewEventID(EventIDParts{TurnEpoch: 1, LogicalTimeUnixNano: 100, ProducerPriority: 20, ProducerID: "model", ProducerSeq: 1, RandomSuffix: "aaa"})
	second := NewEventID(EventIDParts{TurnEpoch: 1, LogicalTimeUnixNano: 100, ProducerPriority: 20, ProducerID: "model", ProducerSeq: 2, RandomSuffix: "aaa"})
	if !(first < second) {
		t.Fatalf("event IDs not lexicographically ordered: %q !< %q", first, second)
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
go test ./go/internal/turnstream
```

Expected: FAIL because package/types do not exist.

- [ ] **Step 3: Implement canonical event types**

Create `go/internal/turnstream/events.go`:

```go
package turnstream

import (
	"fmt"
	"strings"
)

const SchemaVersion = 1

const (
	CodecJSON        = "json"
	CodecCBOR        = "cbor"
	CodecMessagePack = "messagepack"
	CodecProtobuf    = "protobuf"
	CodecFlatBuffers = "flatbuffers"
)

const (
	ProducerModelStream = "model_stream"
	ProducerToolRunner  = "tool_runner"
	ProducerLifecycle   = "lifecycle"
	ProducerMetrics     = "metrics"
	ProducerUI          = "ui"
)

const (
	EventTurnStarted             = "turn.lifecycle.started"
	EventTurnCompleted           = "turn.lifecycle.completed"
	EventTurnFailed              = "turn.lifecycle.failed"
	EventTurnCancelled           = "turn.lifecycle.cancelled"
	EventUserInputSubmitted      = "user.input.submitted"
	EventAssistantMessageStarted = "assistant.message.started"
	EventAssistantContentDelta   = "assistant.content.delta"
	EventAssistantPartStarted    = "assistant.content.part.started"
	EventAssistantPartCompleted  = "assistant.content.part.completed"
	EventAssistantMessageDone    = "assistant.message.completed"
	EventToolCallStarted         = "tool.call.started"
	EventToolCallDelta           = "tool.call.delta"
	EventToolCallCompleted       = "tool.call.completed"
	EventToolCallFailed          = "tool.call.failed"
	EventProviderNativeDelta     = "provider.native.delta"
	EventProviderUsageReported   = "provider.usage.reported"
	EventProviderStopReported    = "provider.stop.reported"
	EventMetricTiming            = "metric.timing"
	EventMetricToken             = "metric.token"
	EventMetricBackpressure      = "metric.backpressure"
	EventHeartbeat               = "heartbeat"
	EventError                   = "error"
)

type Event struct {
	SchemaVersion       int    `json:"schemaVersion"`
	Codec               string `json:"codec"`
	EventID             string `json:"eventID"`
	WorkspaceID         string `json:"workspaceID"`
	SessionID           string `json:"sessionID"`
	TurnID              string `json:"turnID"`
	TurnEpoch           uint64 `json:"turnEpoch,omitempty"`
	ProducerID          string `json:"producerID"`
	ProducerType        string `json:"producerType"`
	ProducerPriority    int    `json:"producerPriority,omitempty"`
	ProducerSeq         uint64 `json:"producerSeq"`
	EventType           string `json:"eventType"`
	CreatedAt           string `json:"createdAt"`
	ObservedAt          string `json:"observedAt,omitempty"`
	CausalParentEventID string `json:"causalParentEventID,omitempty"`
	AssistantMessageID  string `json:"assistantMessageID,omitempty"`
	ToolCallID          string `json:"toolCallID,omitempty"`
	NativeProvider      string `json:"nativeProvider,omitempty"`
	NativePayloadCodec  string `json:"nativePayloadCodec,omitempty"`
	ContentHash         string `json:"contentHash,omitempty"`
	Payload             []byte `json:"payload"`
}

type EventIDParts struct {
	TurnEpoch           uint64
	LogicalTimeUnixNano int64
	ProducerPriority    int
	ProducerID          string
	ProducerSeq         uint64
	RandomSuffix        string
}

func NewEventID(parts EventIDParts) string {
	producerID := sanitizeIDPart(parts.ProducerID)
	suffix := sanitizeIDPart(parts.RandomSuffix)
	return fmt.Sprintf("%020d-%020d-%04d-%s-%020d-%s", parts.TurnEpoch, parts.LogicalTimeUnixNano, parts.ProducerPriority, producerID, parts.ProducerSeq, suffix)
}

func (e Event) Validate() error {
	if e.SchemaVersion == 0 {
		return fmt.Errorf("schemaVersion is required")
	}
	if strings.TrimSpace(e.Codec) == "" {
		return fmt.Errorf("codec is required")
	}
	if strings.TrimSpace(e.EventID) == "" {
		return fmt.Errorf("eventID is required")
	}
	if strings.TrimSpace(e.WorkspaceID) == "" {
		return fmt.Errorf("workspaceID is required")
	}
	if strings.TrimSpace(e.SessionID) == "" {
		return fmt.Errorf("sessionID is required")
	}
	if strings.TrimSpace(e.TurnID) == "" {
		return fmt.Errorf("turnID is required")
	}
	if strings.TrimSpace(e.ProducerID) == "" {
		return fmt.Errorf("producerID is required")
	}
	if strings.TrimSpace(e.ProducerType) == "" {
		return fmt.Errorf("producerType is required")
	}
	if e.ProducerSeq == 0 {
		return fmt.Errorf("producerSeq is required")
	}
	if strings.TrimSpace(e.EventType) == "" {
		return fmt.Errorf("eventType is required")
	}
	if strings.TrimSpace(e.CreatedAt) == "" {
		return fmt.Errorf("createdAt is required")
	}
	if e.Payload == nil {
		return fmt.Errorf("payload is required")
	}
	return nil
}

func (e Event) AssistantDeltaAuthorized(authorizedProducerID string) bool {
	if e.EventType != EventAssistantContentDelta {
		return true
	}
	return strings.TrimSpace(e.ProducerType) == ProducerModelStream && strings.TrimSpace(e.ProducerID) == strings.TrimSpace(authorizedProducerID)
}

func sanitizeIDPart(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "none"
	}
	value = strings.ReplaceAll(value, "/", "_")
	value = strings.ReplaceAll(value, " ", "_")
	return value
}
```

- [ ] **Step 4: Run tests to verify pass**

Run:

```bash
go test ./go/internal/turnstream
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add go/internal/turnstream/events.go go/internal/turnstream/events_test.go
git commit -m "feat: add canonical turn stream event model"
```

---

### Task 2: Badger key builders and prefix scans

**Files:**
- Create: `go/internal/turnstream/keys.go`
- Create: `go/internal/turnstream/keys_test.go`
- Modify: `go/internal/kvstore/store.go`
- Modify: `go/internal/kvstore/store_test.go`

- [ ] **Step 1: Write failing tests for stream/view keys and `ListPrefix`**

Create `go/internal/turnstream/keys_test.go`:

```go
package turnstream

import "testing"

func TestStreamEventKey(t *testing.T) {
	key := StreamEventKey("ws", "session", "turn", "event")
	want := "stream/v1/ws/ws/session/session/turn/turn/event/event"
	if key != want {
		t.Fatalf("StreamEventKey() = %q, want %q", key, want)
	}
}

func TestStreamTurnPrefix(t *testing.T) {
	prefix := StreamTurnPrefix("ws", "session", "turn")
	want := "stream/v1/ws/ws/session/session/turn/turn/event/"
	if prefix != want {
		t.Fatalf("StreamTurnPrefix() = %q, want %q", prefix, want)
	}
}

func TestViewAssistantKey(t *testing.T) {
	key := ViewAssistantKey("ws", "session", "turn", "assistant")
	want := "view/v1/ws/ws/session/session/turn/turn/assistant/assistant"
	if key != want {
		t.Fatalf("ViewAssistantKey() = %q, want %q", key, want)
	}
}
```

Add this test to `go/internal/kvstore/store_test.go`:

```go
func TestStoreListPrefixReturnsOnlyMatchingKeysInOrder(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	for _, key := range []string{"stream/a/002", "stream/a/001", "stream/b/001"} {
		if err := store.Put("turnstream", key, []byte(key)); err != nil {
			t.Fatalf("Put(%q) error = %v", key, err)
		}
	}

	entries, err := store.ListPrefix("turnstream", "stream/a/")
	if err != nil {
		t.Fatalf("ListPrefix() error = %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("len(entries) = %d, want 2", len(entries))
	}
	if entries[0].Key != "stream/a/001" || entries[1].Key != "stream/a/002" {
		t.Fatalf("entries not ordered by key: %#v", entries)
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore ./internal/turnstream
```

Expected: FAIL because key helpers and `ListPrefix` do not exist.

- [ ] **Step 3: Implement key helpers**

Create `go/internal/turnstream/keys.go`:

```go
package turnstream

import "strings"

const Namespace = "turnstream"

func StreamEventKey(workspaceID, sessionID, turnID, eventID string) string {
	return StreamTurnPrefix(workspaceID, sessionID, turnID) + cleanKeyPart(eventID)
}

func StreamTurnPrefix(workspaceID, sessionID, turnID string) string {
	return "stream/v1/ws/" + cleanKeyPart(workspaceID) + "/session/" + cleanKeyPart(sessionID) + "/turn/" + cleanKeyPart(turnID) + "/event/"
}

func ViewTurnStateKey(workspaceID, sessionID, turnID string) string {
	return "view/v1/ws/" + cleanKeyPart(workspaceID) + "/session/" + cleanKeyPart(sessionID) + "/turn/" + cleanKeyPart(turnID) + "/state"
}

func ViewAssistantKey(workspaceID, sessionID, turnID, assistantMessageID string) string {
	return "view/v1/ws/" + cleanKeyPart(workspaceID) + "/session/" + cleanKeyPart(sessionID) + "/turn/" + cleanKeyPart(turnID) + "/assistant/" + cleanKeyPart(assistantMessageID)
}

func ViewToolKey(workspaceID, sessionID, turnID, toolCallID string) string {
	return "view/v1/ws/" + cleanKeyPart(workspaceID) + "/session/" + cleanKeyPart(sessionID) + "/turn/" + cleanKeyPart(turnID) + "/tools/" + cleanKeyPart(toolCallID)
}

func ViewMetricsKey(workspaceID, sessionID, turnID string) string {
	return "view/v1/ws/" + cleanKeyPart(workspaceID) + "/session/" + cleanKeyPart(sessionID) + "/turn/" + cleanKeyPart(turnID) + "/metrics"
}

func cleanKeyPart(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "default"
	}
	value = strings.ReplaceAll(value, "/", "_")
	value = strings.ReplaceAll(value, "\x00", "_")
	return value
}
```

- [ ] **Step 4: Add `ListPrefix` to `kvstore.Store`**

Modify `go/internal/kvstore/store.go` after `List`:

```go
// ListPrefix returns entries in namespace whose decoded key starts with keyPrefix.
func (s *Store) ListPrefix(namespace, keyPrefix string) ([]Entry, error) {
	namespace, err := validatePart("namespace", namespace)
	if err != nil {
		return nil, err
	}
	keyPrefix = strings.TrimSpace(keyPrefix)
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	encodedPrefix := []byte(namespace + keySeparator + keyPrefix)
	entries := []Entry{}
	if err := db.View(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = true
		iterator := txn.NewIterator(opts)
		defer iterator.Close()
		for iterator.Seek(encodedPrefix); iterator.ValidForPrefix(encodedPrefix); iterator.Next() {
			item := iterator.Item()
			keyCopy := item.KeyCopy(nil)
			if s.isExpired(keyCopy) {
				continue
			}
			decodedNamespace, decodedKey, err := decodeKey(keyCopy)
			if err != nil {
				return err
			}
			var copied []byte
			if err := item.Value(func(value []byte) error {
				copied = append([]byte(nil), value...)
				return nil
			}); err != nil {
				return err
			}
			entries = append(entries, Entry{Namespace: decodedNamespace, Key: decodedKey, Value: copied})
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("list kvstore namespace=%q prefix=%q: %w", namespace, keyPrefix, err)
	}
	return entries, nil
}
```

- [ ] **Step 5: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore ./internal/turnstream
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add go/internal/turnstream/keys.go go/internal/turnstream/keys_test.go go/internal/kvstore/store.go go/internal/kvstore/store_test.go
git commit -m "feat: add turn stream badger key prefixes"
```

---

### Task 3: Turn stream store append and replay APIs

**Files:**
- Create: `go/internal/turnstream/store.go`
- Create: `go/internal/turnstream/store_test.go`

- [ ] **Step 1: Write failing store tests**

Create `go/internal/turnstream/store_test.go`:

```go
package turnstream

import (
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

func TestStoreAppendAndListTurnEvents(t *testing.T) {
	kv, err := kvstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer kv.Close()

	store := NewStore(kv)
	first := testEvent("event-001", 1, "Hello, ")
	second := testEvent("event-002", 2, "world")
	if err := store.Append(first); err != nil {
		t.Fatalf("Append(first) error = %v", err)
	}
	if err := store.Append(second); err != nil {
		t.Fatalf("Append(second) error = %v", err)
	}

	events, err := store.ListTurnEvents("workspace", "chat-a", "turn-1")
	if err != nil {
		t.Fatalf("ListTurnEvents() error = %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("len(events) = %d, want 2", len(events))
	}
	if string(events[0].Payload) != `{"text":"Hello, "}` || string(events[1].Payload) != `{"text":"world"}` {
		t.Fatalf("events not replayed in order: %#v", events)
	}
}

func TestStoreAppendRejectsInvalidEvent(t *testing.T) {
	kv, err := kvstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer kv.Close()

	store := NewStore(kv)
	if err := store.Append(Event{}); err == nil {
		t.Fatal("Append(Event{}) succeeded")
	}
}

func testEvent(eventID string, seq uint64, text string) Event {
	return Event{
		SchemaVersion:      SchemaVersion,
		Codec:              CodecJSON,
		EventID:            eventID,
		WorkspaceID:        "workspace",
		SessionID:          "chat-a",
		TurnID:             "turn-1",
		ProducerID:         "model-a",
		ProducerType:       ProducerModelStream,
		ProducerSeq:        seq,
		EventType:          EventAssistantContentDelta,
		CreatedAt:          "2026-07-21T00:00:00Z",
		AssistantMessageID: "assistant-1",
		Payload:            []byte(`{"text":"` + text + `"}`),
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
go test ./go/internal/turnstream
```

Expected: FAIL because `NewStore`, `Append`, and `ListTurnEvents` do not exist.

- [ ] **Step 3: Implement store wrapper**

Create `go/internal/turnstream/store.go`:

```go
package turnstream

import (
	"encoding/json"
	"fmt"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

type Store struct {
	kv *kvstore.Store
}

func NewStore(kv *kvstore.Store) *Store {
	return &Store{kv: kv}
}

func (s *Store) Available() bool {
	return s != nil && s.kv != nil
}

func (s *Store) Append(event Event) error {
	if !s.Available() {
		return fmt.Errorf("turn stream store is unavailable")
	}
	if err := event.Validate(); err != nil {
		return fmt.Errorf("validate turn stream event: %w", err)
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal turn stream event: %w", err)
	}
	key := StreamEventKey(event.WorkspaceID, event.SessionID, event.TurnID, event.EventID)
	if err := s.kv.Put(Namespace, key, encoded); err != nil {
		return fmt.Errorf("append turn stream event: %w", err)
	}
	return nil
}

func (s *Store) ListTurnEvents(workspaceID, sessionID, turnID string) ([]Event, error) {
	if !s.Available() {
		return nil, fmt.Errorf("turn stream store is unavailable")
	}
	entries, err := s.kv.ListPrefix(Namespace, StreamTurnPrefix(workspaceID, sessionID, turnID))
	if err != nil {
		return nil, err
	}
	events := make([]Event, 0, len(entries))
	for _, entry := range entries {
		var event Event
		if err := json.Unmarshal(entry.Value, &event); err != nil {
			return nil, fmt.Errorf("decode turn stream event key=%q: %w", entry.Key, err)
		}
		events = append(events, event)
	}
	return events, nil
}

func (s *Store) PutView(key string, view any) error {
	if !s.Available() {
		return fmt.Errorf("turn stream store is unavailable")
	}
	encoded, err := json.Marshal(view)
	if err != nil {
		return fmt.Errorf("marshal view: %w", err)
	}
	if err := s.kv.Put(Namespace, key, encoded); err != nil {
		return fmt.Errorf("put view key=%q: %w", key, err)
	}
	return nil
}

func (s *Store) GetView(key string, out any) (bool, error) {
	if !s.Available() {
		return false, fmt.Errorf("turn stream store is unavailable")
	}
	data, found, err := s.kv.Get(Namespace, key)
	if err != nil || !found {
		return found, err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return true, fmt.Errorf("decode view key=%q: %w", key, err)
	}
	return true, nil
}
```

- [ ] **Step 4: Run tests**

Run:

```bash
go test ./go/internal/turnstream
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add go/internal/turnstream/store.go go/internal/turnstream/store_test.go
git commit -m "feat: add turn stream badger store"
```

---

### Task 4: Materialized assistant and turn views

**Files:**
- Create: `go/internal/turnstream/views.go`
- Create: `go/internal/turnstream/materializer.go`
- Create: `go/internal/turnstream/materializer_test.go`

- [ ] **Step 1: Write failing materializer tests**

Create `go/internal/turnstream/materializer_test.go`:

```go
package turnstream

import (
	"encoding/json"
	"testing"
)

func TestMaterializerBuildsAssistantTextView(t *testing.T) {
	events := []Event{
		testEvent("event-001", 1, "Hello, "),
		testEvent("event-002", 2, "world"),
	}
	views, invalidations, err := MaterializeTurn(events, MaterializeOptions{AuthorizedModelProducerID: "model-a"})
	if err != nil {
		t.Fatalf("MaterializeTurn() error = %v", err)
	}
	assistant := views.Assistants["assistant-1"]
	if assistant.Text != "Hello, world" {
		t.Fatalf("assistant.Text = %q, want %q", assistant.Text, "Hello, world")
	}
	if assistant.ViewVersion != 2 {
		t.Fatalf("assistant.ViewVersion = %d, want 2", assistant.ViewVersion)
	}
	if len(invalidations) != 2 {
		t.Fatalf("len(invalidations) = %d, want 2", len(invalidations))
	}
}

func TestMaterializerRejectsUnauthorizedAssistantDelta(t *testing.T) {
	event := testEvent("event-001", 1, "bad")
	event.ProducerID = "tool-a"
	event.ProducerType = ProducerToolRunner
	views, _, err := MaterializeTurn([]Event{event}, MaterializeOptions{AuthorizedModelProducerID: "model-a"})
	if err != nil {
		t.Fatalf("MaterializeTurn() error = %v", err)
	}
	if got := views.Assistants["assistant-1"].Text; got != "" {
		t.Fatalf("unauthorized delta was materialized: %q", got)
	}
	if len(views.Errors) != 1 {
		t.Fatalf("len(views.Errors) = %d, want 1", len(views.Errors))
	}
}

func TestDecodeAssistantDeltaPayload(t *testing.T) {
	payload, _ := json.Marshal(AssistantDeltaPayload{Text: "hello"})
	got, err := DecodeAssistantDeltaPayload(payload)
	if err != nil {
		t.Fatalf("DecodeAssistantDeltaPayload() error = %v", err)
	}
	if got.Text != "hello" {
		t.Fatalf("Text = %q, want hello", got.Text)
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
go test ./go/internal/turnstream
```

Expected: FAIL because materializer/view types do not exist.

- [ ] **Step 3: Implement view DTOs**

Create `go/internal/turnstream/views.go`:

```go
package turnstream

type TurnViews struct {
	Turn       TurnStateView               `json:"turn"`
	Assistants map[string]AssistantView    `json:"assistants"`
	Tools      map[string]ToolView         `json:"tools"`
	Metrics    MetricsView                 `json:"metrics"`
	Errors     []ProjectionError           `json:"errors,omitempty"`
}

type TurnStateView struct {
	ViewVersion           uint64 `json:"viewVersion"`
	DerivedThroughEventID string `json:"derivedThroughEventID"`
	UpdatedAt             string `json:"updatedAt"`
	WorkspaceID           string `json:"workspaceID"`
	SessionID             string `json:"sessionID"`
	TurnID                string `json:"turnID"`
	Status                string `json:"status"`
}

type AssistantView struct {
	ViewVersion           uint64   `json:"viewVersion"`
	DerivedThroughEventID string   `json:"derivedThroughEventID"`
	UpdatedAt             string   `json:"updatedAt"`
	AssistantMessageID    string   `json:"assistantMessageID"`
	Text                  string   `json:"text"`
	TypedParts            []Part   `json:"typedParts"`
	FinishReason          string   `json:"finishReason,omitempty"`
}

type Part struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

type ToolView struct {
	ViewVersion           uint64 `json:"viewVersion"`
	DerivedThroughEventID string `json:"derivedThroughEventID"`
	UpdatedAt             string `json:"updatedAt"`
	ToolCallID            string `json:"toolCallID"`
	Name                  string `json:"name,omitempty"`
	Status                string `json:"status"`
	Input                 string `json:"input,omitempty"`
	Output                string `json:"output,omitempty"`
	IsError               bool   `json:"isError,omitempty"`
}

type MetricsView struct {
	ViewVersion           uint64 `json:"viewVersion"`
	DerivedThroughEventID string `json:"derivedThroughEventID"`
	UpdatedAt             string `json:"updatedAt"`
	OutputTokens          int64  `json:"outputTokens,omitempty"`
	TokensPerSecond       int64  `json:"tokensPerSecond,omitempty"`
	DurationMS            int64  `json:"durationMs,omitempty"`
}

type ProjectionError struct {
	EventID string `json:"eventID"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

type ViewInvalidation struct {
	Type                  string `json:"type"`
	WorkspaceID           string `json:"workspaceID"`
	SessionID             string `json:"sessionID"`
	TurnID                string `json:"turnID"`
	View                  string `json:"view"`
	AssistantMessageID    string `json:"assistantMessageID,omitempty"`
	ToolCallID            string `json:"toolCallID,omitempty"`
	Version               uint64 `json:"version"`
	DerivedThroughEventID string `json:"derivedThroughEventID"`
	UpdatedAt             string `json:"updatedAt"`
}

type AssistantDeltaPayload struct {
	Text string `json:"text"`
}
```

- [ ] **Step 4: Implement materializer**

Create `go/internal/turnstream/materializer.go`:

```go
package turnstream

import (
	"encoding/json"
	"fmt"
)

type MaterializeOptions struct {
	AuthorizedModelProducerID string
}

func MaterializeTurn(events []Event, options MaterializeOptions) (TurnViews, []ViewInvalidation, error) {
	views := TurnViews{
		Assistants: map[string]AssistantView{},
		Tools:      map[string]ToolView{},
	}
	invalidations := []ViewInvalidation{}
	for _, event := range events {
		if err := event.Validate(); err != nil {
			views.Errors = append(views.Errors, ProjectionError{EventID: event.EventID, Type: "validation", Message: err.Error()})
			continue
		}
		views.Turn.WorkspaceID = event.WorkspaceID
		views.Turn.SessionID = event.SessionID
		views.Turn.TurnID = event.TurnID
		views.Turn.ViewVersion++
		views.Turn.DerivedThroughEventID = event.EventID
		views.Turn.UpdatedAt = event.CreatedAt
		if event.EventType == EventTurnStarted {
			views.Turn.Status = "running"
		}
		if event.EventType == EventTurnCompleted {
			views.Turn.Status = "completed"
		}
		if event.EventType == EventTurnFailed || event.EventType == EventTurnCancelled {
			views.Turn.Status = "failed"
		}
		invalidations = append(invalidations, ViewInvalidation{
			Type:                  "view.invalidated",
			WorkspaceID:           event.WorkspaceID,
			SessionID:             event.SessionID,
			TurnID:                event.TurnID,
			View:                  "turn.state",
			Version:               views.Turn.ViewVersion,
			DerivedThroughEventID: event.EventID,
			UpdatedAt:             event.CreatedAt,
		})

		if event.EventType == EventAssistantContentDelta {
			if !event.AssistantDeltaAuthorized(options.AuthorizedModelProducerID) {
				views.Errors = append(views.Errors, ProjectionError{EventID: event.EventID, Type: "unauthorized_assistant_delta", Message: "assistant content delta emitted by unauthorized producer"})
				continue
			}
			payload, err := DecodeAssistantDeltaPayload(event.Payload)
			if err != nil {
				views.Errors = append(views.Errors, ProjectionError{EventID: event.EventID, Type: "decode_failed", Message: err.Error()})
				continue
			}
			assistantID := event.AssistantMessageID
			if assistantID == "" {
				assistantID = "assistant"
			}
			assistant := views.Assistants[assistantID]
			assistant.AssistantMessageID = assistantID
			assistant.Text += payload.Text
			assistant.TypedParts = []Part{{Type: "markdown", Text: assistant.Text}}
			assistant.ViewVersion++
			assistant.DerivedThroughEventID = event.EventID
			assistant.UpdatedAt = event.CreatedAt
			views.Assistants[assistantID] = assistant
			invalidations = append(invalidations, ViewInvalidation{
				Type:                  "view.invalidated",
				WorkspaceID:           event.WorkspaceID,
				SessionID:             event.SessionID,
				TurnID:                event.TurnID,
				View:                  "assistant",
				AssistantMessageID:    assistantID,
				Version:               assistant.ViewVersion,
				DerivedThroughEventID: event.EventID,
				UpdatedAt:             event.CreatedAt,
			})
		}
	}
	return views, invalidations, nil
}

func DecodeAssistantDeltaPayload(data []byte) (AssistantDeltaPayload, error) {
	var payload AssistantDeltaPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return AssistantDeltaPayload{}, fmt.Errorf("decode assistant delta payload: %w", err)
	}
	return payload, nil
}
```

- [ ] **Step 5: Run tests**

Run:

```bash
go test ./go/internal/turnstream
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add go/internal/turnstream/views.go go/internal/turnstream/materializer.go go/internal/turnstream/materializer_test.go
git commit -m "feat: materialize turn stream views"
```

---

### Task 5: Persist materialized views to Badger

**Files:**
- Modify: `go/internal/turnstream/store.go`
- Create: `go/internal/turnstream/view_store_test.go`

- [ ] **Step 1: Write failing tests for saving views**

Create `go/internal/turnstream/view_store_test.go`:

```go
package turnstream

import (
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

func TestStoreSaveAndLoadTurnViews(t *testing.T) {
	kv, err := kvstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer kv.Close()
	store := NewStore(kv)

	events := []Event{testEvent("event-001", 1, "Hello")}
	views, _, err := MaterializeTurn(events, MaterializeOptions{AuthorizedModelProducerID: "model-a"})
	if err != nil {
		t.Fatalf("MaterializeTurn() error = %v", err)
	}
	if err := store.SaveTurnViews(views); err != nil {
		t.Fatalf("SaveTurnViews() error = %v", err)
	}

	assistant, found, err := store.GetAssistantView("workspace", "chat-a", "turn-1", "assistant-1")
	if err != nil {
		t.Fatalf("GetAssistantView() error = %v", err)
	}
	if !found {
		t.Fatal("assistant view not found")
	}
	if assistant.Text != "Hello" {
		t.Fatalf("assistant.Text = %q, want Hello", assistant.Text)
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
go test ./go/internal/turnstream
```

Expected: FAIL because `SaveTurnViews` and `GetAssistantView` do not exist.

- [ ] **Step 3: Implement view persistence helpers**

Append to `go/internal/turnstream/store.go`:

```go
func (s *Store) SaveTurnViews(views TurnViews) error {
	if views.Turn.WorkspaceID != "" {
		if err := s.PutView(ViewTurnStateKey(views.Turn.WorkspaceID, views.Turn.SessionID, views.Turn.TurnID), views.Turn); err != nil {
			return err
		}
	}
	for _, assistant := range views.Assistants {
		key := ViewAssistantKey(views.Turn.WorkspaceID, views.Turn.SessionID, views.Turn.TurnID, assistant.AssistantMessageID)
		if err := s.PutView(key, assistant); err != nil {
			return err
		}
	}
	for _, tool := range views.Tools {
		key := ViewToolKey(views.Turn.WorkspaceID, views.Turn.SessionID, views.Turn.TurnID, tool.ToolCallID)
		if err := s.PutView(key, tool); err != nil {
			return err
		}
	}
	if views.Metrics.ViewVersion > 0 {
		if err := s.PutView(ViewMetricsKey(views.Turn.WorkspaceID, views.Turn.SessionID, views.Turn.TurnID), views.Metrics); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) GetAssistantView(workspaceID, sessionID, turnID, assistantMessageID string) (AssistantView, bool, error) {
	var view AssistantView
	found, err := s.GetView(ViewAssistantKey(workspaceID, sessionID, turnID, assistantMessageID), &view)
	return view, found, err
}

func (s *Store) GetTurnStateView(workspaceID, sessionID, turnID string) (TurnStateView, bool, error) {
	var view TurnStateView
	found, err := s.GetView(ViewTurnStateKey(workspaceID, sessionID, turnID), &view)
	return view, found, err
}
```

- [ ] **Step 4: Run tests**

Run:

```bash
go test ./go/internal/turnstream
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add go/internal/turnstream/store.go go/internal/turnstream/view_store_test.go
git commit -m "feat: persist turn stream materialized views"
```

---

### Task 6: WebUI adapter writes canonical events while preserving legacy NDJSON

**Files:**
- Create: `go/internal/webui/turn_event_persistence.go`
- Create: `go/internal/webui/turn_event_persistence_test.go`
- Modify: `go/internal/webui/api_types.go`
- Modify: `go/internal/webui/turn_event_hub.go`
- Modify: `go/internal/webui/turn_handlers.go`

- [ ] **Step 1: Add fields to `streamEvent` for invalidations without changing old events**

Modify `go/internal/webui/api_types.go` `streamEvent` struct by adding fields at the end:

```go
	TurnID               string `json:"turnId,omitempty"`
	EventID              string `json:"eventId,omitempty"`
	View                 string `json:"view,omitempty"`
	ViewVersion          uint64 `json:"viewVersion,omitempty"`
	AssistantMessageID   string `json:"assistantMessageId,omitempty"`
	DerivedThroughEventID string `json:"derivedThroughEventId,omitempty"`
```

- [ ] **Step 2: Write failing adapter test**

Create `go/internal/webui/turn_event_persistence_test.go`:

```go
package webui

import (
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	"github.com/autobytaste-lab/tastecode-go/internal/turnstream"
)

func TestPersistentTurnEventSinkAppendsAndMaterializesText(t *testing.T) {
	kv, err := kvstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer kv.Close()

	sink := newPersistentTurnEventSink(turnstream.NewStore(kv), persistentTurnScope{
		WorkspaceID:               "workspace",
		SessionID:                 "chat-a",
		TurnID:                    "turn-1",
		AuthorizedModelProducerID: "model-stream",
	})
	invalidations := sink.Publish(streamEvent{Type: "text", Text: "Hello"})
	if len(invalidations) == 0 {
		t.Fatal("expected at least one invalidation")
	}
	view, found, err := sink.store.GetAssistantView("workspace", "chat-a", "turn-1", "assistant")
	if err != nil {
		t.Fatalf("GetAssistantView() error = %v", err)
	}
	if !found {
		t.Fatal("assistant view not found")
	}
	if view.Text != "Hello" {
		t.Fatalf("view.Text = %q, want Hello", view.Text)
	}
}
```

- [ ] **Step 3: Run tests to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run TestPersistentTurnEventSinkAppendsAndMaterializesText
```

Expected: FAIL because adapter does not exist and `streamEvent` lacks new fields.

- [ ] **Step 4: Implement adapter**

Create `go/internal/webui/turn_event_persistence.go`:

```go
package webui

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/turnstream"
)

type persistentTurnScope struct {
	WorkspaceID               string
	SessionID                 string
	TurnID                    string
	AuthorizedModelProducerID string
}

type persistentTurnEventSink struct {
	mu       sync.Mutex
	store    *turnstream.Store
	scope    persistentTurnScope
	modelSeq uint64
	lifeSeq  uint64
	events   []turnstream.Event
}

func newPersistentTurnEventSink(store *turnstream.Store, scope persistentTurnScope) *persistentTurnEventSink {
	return &persistentTurnEventSink{store: store, scope: scope}
}

func (s *persistentTurnEventSink) Publish(event streamEvent) []streamEvent {
	if s == nil || s.store == nil || !s.store.Available() {
		return nil
	}
	canonical, ok := s.canonicalEvent(event)
	if !ok {
		return nil
	}
	if err := s.store.Append(canonical); err != nil {
		return []streamEvent{{Type: "error", Error: fmt.Sprintf("persist turn event: %v", err)}}
	}
	s.mu.Lock()
	s.events = append(s.events, canonical)
	events := append([]turnstream.Event(nil), s.events...)
	s.mu.Unlock()
	views, invalidations, err := turnstream.MaterializeTurn(events, turnstream.MaterializeOptions{AuthorizedModelProducerID: s.scope.AuthorizedModelProducerID})
	if err != nil {
		return []streamEvent{{Type: "error", Error: fmt.Sprintf("materialize turn event: %v", err)}}
	}
	if err := s.store.SaveTurnViews(views); err != nil {
		return []streamEvent{{Type: "error", Error: fmt.Sprintf("save turn view: %v", err)}}
	}
	out := make([]streamEvent, 0, len(invalidations))
	for _, invalidation := range invalidations {
		out = append(out, streamEvent{
			Type:                  invalidation.Type,
			ChatID:                invalidation.SessionID,
			TurnID:                invalidation.TurnID,
			View:                  invalidation.View,
			ViewVersion:           invalidation.Version,
			AssistantMessageID:    invalidation.AssistantMessageID,
			DerivedThroughEventID: invalidation.DerivedThroughEventID,
		})
	}
	return out
}

func (s *persistentTurnEventSink) canonicalEvent(event streamEvent) (turnstream.Event, bool) {
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	producerID := "lifecycle"
	producerType := turnstream.ProducerLifecycle
	producerPriority := 10
	eventType := ""
	payload := map[string]any{"legacyType": event.Type}
	seq := uint64(0)
	assistantID := ""
	switch event.Type {
	case "start":
		s.lifeSeq++
		seq = s.lifeSeq
		eventType = turnstream.EventTurnStarted
	case "done":
		s.lifeSeq++
		seq = s.lifeSeq
		eventType = turnstream.EventTurnCompleted
		payload["durationMs"] = event.DurationMS
	case "error":
		s.lifeSeq++
		seq = s.lifeSeq
		eventType = turnstream.EventTurnFailed
		payload["error"] = event.Error
	case "heartbeat":
		s.lifeSeq++
		seq = s.lifeSeq
		eventType = turnstream.EventHeartbeat
		payload["durationMs"] = event.DurationMS
	case "text":
		s.modelSeq++
		seq = s.modelSeq
		producerID = s.scope.AuthorizedModelProducerID
		producerType = turnstream.ProducerModelStream
		producerPriority = 20
		eventType = turnstream.EventAssistantContentDelta
		assistantID = "assistant"
		payload = map[string]any{"text": event.Text}
	default:
		return turnstream.Event{}, false
	}
	encoded, _ := json.Marshal(payload)
	eventID := turnstream.NewEventID(turnstream.EventIDParts{
		TurnEpoch:           1,
		LogicalTimeUnixNano: now.UnixNano(),
		ProducerPriority:    producerPriority,
		ProducerID:          producerID,
		ProducerSeq:         seq,
		RandomSuffix:        fmt.Sprintf("%06d", seq),
	})
	return turnstream.Event{
		SchemaVersion:      turnstream.SchemaVersion,
		Codec:              turnstream.CodecJSON,
		EventID:            eventID,
		WorkspaceID:        s.scope.WorkspaceID,
		SessionID:          s.scope.SessionID,
		TurnID:             s.scope.TurnID,
		TurnEpoch:          1,
		ProducerID:         producerID,
		ProducerType:       producerType,
		ProducerPriority:   producerPriority,
		ProducerSeq:        seq,
		EventType:          eventType,
		CreatedAt:          now.Format(time.RFC3339Nano),
		ObservedAt:         now.Format(time.RFC3339Nano),
		AssistantMessageID: assistantID,
		Payload:            encoded,
	}, true
}
```

- [ ] **Step 5: Integrate sink into `turnEventHub` without changing callers**

Modify `go/internal/webui/turn_event_hub.go`:

```go
type turnEventHub struct {
	mu          sync.Mutex
	nextSeq     int64
	history     []streamEvent
	subscribers map[chan streamEvent]struct{}
	closed      bool
	persistent  *persistentTurnEventSink
}

func newTurnEventHub() *turnEventHub {
	return &turnEventHub{subscribers: make(map[chan streamEvent]struct{})}
}

func newPersistentTurnEventHub(sink *persistentTurnEventSink) *turnEventHub {
	hub := newTurnEventHub()
	hub.persistent = sink
	return hub
}
```

Inside `Publish`, after assigning `event.Seq` and before unlocking, keep existing event append. After sending the original event to subscribers, publish invalidations returned by the sink through a helper that appends and sends them with their own legacy `Seq`:

```go
	invalidations := h.persistent.Publish(event)
```

Then after the original subscriber send loop:

```go
	for _, invalidation := range invalidations {
		h.publishDerived(invalidation)
	}
```

Add helper:

```go
func (h *turnEventHub) publishDerived(event streamEvent) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.nextSeq++
	event.Seq = h.nextSeq
	h.history = append(h.history, event)
	subscribers := make([]chan streamEvent, 0, len(h.subscribers))
	for subscriber := range h.subscribers {
		subscribers = append(subscribers, subscriber)
	}
	h.mu.Unlock()
	for _, subscriber := range subscribers {
		sendTurnEventToSubscriber(subscriber, event)
	}
}
```

- [ ] **Step 6: Wire persistent hub in `chatTurnHub` when Badger is available**

In `go/internal/webui/turn_handlers.go`, replace:

```go
hub := newTurnEventHub()
```

with:

```go
turnIDString := fmt.Sprintf("%d", turnID)
hub := newTurnEventHub()
if s.runtimeStore != nil && s.runtimeStore.BadgerAvailable() {
	hub = newPersistentTurnEventHub(newPersistentTurnEventSink(turnstream.NewStore(s.runtimeStore.KV()), persistentTurnScope{
		WorkspaceID:               workspaceIDForTurnStream(workspaceRoot),
		SessionID:                 chatID,
		TurnID:                    turnIDString,
		AuthorizedModelProducerID: "model-stream",
	}))
}
```

If `runtimeStore.KV()` does not exist, add a small accessor in `go/internal/runtimestore` or use the server’s existing access pattern. Prefer adding:

```go
func (s *Store) KV() *kvstore.Store { if s == nil { return nil }; return s.kv }
```

in `go/internal/runtimestore/badger.go`.

Add helper in `turn_event_persistence.go`:

```go
func workspaceIDForTurnStream(workspaceRoot string) string {
	if strings.TrimSpace(workspaceRoot) == "" {
		return "default"
	}
	return strings.TrimSpace(workspaceRoot)
}
```

Import `strings`, `turnstream`, and `runtimestore` accessor dependencies as needed.

- [ ] **Step 7: Run targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestPersistentTurnEventSink|TestSubmitNDJSON'
go test ./go/internal/turnstream
```

Expected: PASS. Existing NDJSON tests still pass because original `text` and `done` events still appear.

- [ ] **Step 8: Commit**

```bash
git add go/internal/webui/turn_event_persistence.go go/internal/webui/turn_event_persistence_test.go go/internal/webui/api_types.go go/internal/webui/turn_event_hub.go go/internal/webui/turn_handlers.go go/internal/runtimestore/badger.go
git commit -m "feat: persist webui turn stream events"
```

---

### Task 7: HTTP APIs for materialized views and raw replay

**Files:**
- Create: `go/internal/webui/turn_event_views_handlers.go`
- Create: `go/internal/webui/turn_event_views_handlers_test.go`
- Modify: `go/internal/webui/routes.go`

- [ ] **Step 1: Write failing handler tests**

Create `go/internal/webui/turn_event_views_handlers_test.go`:

```go
package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	"github.com/autobytaste-lab/tastecode-go/internal/turnstream"
)

func TestHandleTurnAssistantViewReturnsMaterializedView(t *testing.T) {
	kv, err := kvstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer kv.Close()
	store := turnstream.NewStore(kv)
	views, _, err := turnstream.MaterializeTurn([]turnstream.Event{testTurnstreamEventForWebUITest("event-001", "Hello")}, turnstream.MaterializeOptions{AuthorizedModelProducerID: "model-stream"})
	if err != nil {
		t.Fatalf("MaterializeTurn() error = %v", err)
	}
	if err := store.SaveTurnViews(views); err != nil {
		t.Fatalf("SaveTurnViews() error = %v", err)
	}

	srv := NewHandler(Config{CWD: t.TempDir()})
	srv.turnStreamStoreForTest = store
	req := httptest.NewRequest(http.MethodGet, "/api/turn/views/assistant?workspaceId=workspace&sessionId=chat-a&turnId=turn-1&assistantMessageId=assistant-1", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var view turnstream.AssistantView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if view.Text != "Hello" {
		t.Fatalf("view.Text = %q, want Hello", view.Text)
	}
}

func TestHandleTurnRawEventsReturnsEvents(t *testing.T) {
	kv, err := kvstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer kv.Close()
	store := turnstream.NewStore(kv)
	if err := store.Append(testTurnstreamEventForWebUITest("event-001", "Hello")); err != nil {
		t.Fatalf("Append() error = %v", err)
	}

	srv := NewHandler(Config{CWD: t.TempDir()})
	srv.turnStreamStoreForTest = store
	req := httptest.NewRequest(http.MethodGet, "/api/turn/raw-events?workspaceId=workspace&sessionId=chat-a&turnId=turn-1", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "assistant.content.delta") {
		t.Fatalf("response missing event: %s", rec.Body.String())
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestHandleTurnAssistantView|TestHandleTurnRawEvents'
```

Expected: FAIL because handlers/routes do not exist.

- [ ] **Step 3: Add handler implementation**

Create `go/internal/webui/turn_event_views_handlers.go`:

```go
package webui

import (
	"net/http"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/turnstream"
)

func (s *Server) turnStreamStore() *turnstream.Store {
	if s.turnStreamStoreForTest != nil {
		return s.turnStreamStoreForTest
	}
	if s.runtimeStore == nil || !s.runtimeStore.BadgerAvailable() {
		return nil
	}
	return turnstream.NewStore(s.runtimeStore.KV())
}

func (s *Server) handleTurnAssistantView(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	store := s.turnStreamStore()
	if store == nil || !store.Available() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "turn stream store is unavailable"})
		return
	}
	q := r.URL.Query()
	workspaceID := strings.TrimSpace(q.Get("workspaceId"))
	sessionID := strings.TrimSpace(q.Get("sessionId"))
	turnID := strings.TrimSpace(q.Get("turnId"))
	assistantID := firstNonEmpty(strings.TrimSpace(q.Get("assistantMessageId")), "assistant")
	view, found, err := store.GetAssistantView(workspaceID, sessionID, turnID, assistantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "assistant view not found"})
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleTurnStateView(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	store := s.turnStreamStore()
	if store == nil || !store.Available() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "turn stream store is unavailable"})
		return
	}
	q := r.URL.Query()
	view, found, err := store.GetTurnStateView(strings.TrimSpace(q.Get("workspaceId")), strings.TrimSpace(q.Get("sessionId")), strings.TrimSpace(q.Get("turnId")))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "turn state view not found"})
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleTurnRawEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	store := s.turnStreamStore()
	if store == nil || !store.Available() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "turn stream store is unavailable"})
		return
	}
	q := r.URL.Query()
	events, err := store.ListTurnEvents(strings.TrimSpace(q.Get("workspaceId")), strings.TrimSpace(q.Get("sessionId")), strings.TrimSpace(q.Get("turnId")))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, events)
}
```

Add `turnStreamStoreForTest *turnstream.Store` to `Server` in `go/internal/webui/server.go`.

- [ ] **Step 4: Register routes**

Modify `go/internal/webui/routes.go` to add:

```go
mux.HandleFunc("/api/turn/views/assistant", s.handleTurnAssistantView)
mux.HandleFunc("/api/turn/views/state", s.handleTurnStateView)
mux.HandleFunc("/api/turn/raw-events", s.handleTurnRawEvents)
```

- [ ] **Step 5: Add test helper event**

Add to `turn_event_views_handlers_test.go`:

```go
func testTurnstreamEventForWebUITest(eventID string, text string) turnstream.Event {
	return turnstream.Event{
		SchemaVersion:      turnstream.SchemaVersion,
		Codec:              turnstream.CodecJSON,
		EventID:            eventID,
		WorkspaceID:        "workspace",
		SessionID:          "chat-a",
		TurnID:             "turn-1",
		ProducerID:         "model-stream",
		ProducerType:       turnstream.ProducerModelStream,
		ProducerSeq:        1,
		EventType:          turnstream.EventAssistantContentDelta,
		CreatedAt:          "2026-07-21T00:00:00Z",
		AssistantMessageID: "assistant-1",
		Payload:            []byte(`{"text":"` + text + `"}`),
	}
}
```

- [ ] **Step 6: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestHandleTurnAssistantView|TestHandleTurnRawEvents'
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add go/internal/webui/turn_event_views_handlers.go go/internal/webui/turn_event_views_handlers_test.go go/internal/webui/routes.go go/internal/webui/server.go
git commit -m "feat: expose turn stream views and raw replay"
```

---

### Task 8: Flutter DTOs and API methods for view invalidations/snapshots

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/data/runtime_turn_views.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Write failing Dart DTO tests**

Add to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('RuntimeViewInvalidation parses view invalidated event', () {
  final event = RuntimeEvent.fromJson({
    'type': 'view.invalidated',
    'chatId': 'chat-a',
    'turnId': 'turn-1',
    'view': 'assistant',
    'viewVersion': 2,
    'assistantMessageId': 'assistant',
    'derivedThroughEventId': 'event-2',
  });
  expect(event.type, 'view.invalidated');
  expect(event.view, 'assistant');
  expect(event.viewVersion, 2);
  expect(event.assistantMessageId, 'assistant');
});

test('RuntimeAssistantView parses materialized assistant snapshot', () {
  final view = RuntimeAssistantView.fromJson({
    'viewVersion': 2,
    'derivedThroughEventID': 'event-2',
    'assistantMessageID': 'assistant',
    'text': 'Hello world',
    'typedParts': [
      {'type': 'markdown', 'text': 'Hello world'},
    ],
  });
  expect(view.viewVersion, 2);
  expect(view.text, 'Hello world');
  expect(view.typedParts.single.type, 'markdown');
});
```

- [ ] **Step 2: Run Flutter tests to verify failure**

Run:

```bash
cd clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart
```

Expected: FAIL because DTO fields/classes do not exist.

- [ ] **Step 3: Add Dart view DTOs**

Create `clients/flutter/tastecode_ui/lib/src/data/runtime_turn_views.dart`:

```dart
part of 'runtime_models.dart';

class RuntimeAssistantView {
  const RuntimeAssistantView({
    required this.viewVersion,
    required this.derivedThroughEventId,
    required this.assistantMessageId,
    required this.text,
    required this.typedParts,
  });

  final int viewVersion;
  final String derivedThroughEventId;
  final String assistantMessageId;
  final String text;
  final List<RuntimeTypedPart> typedParts;

  factory RuntimeAssistantView.fromJson(Map<String, dynamic> json) {
    return RuntimeAssistantView(
      viewVersion: _intFromJson(json['viewVersion']),
      derivedThroughEventId: _stringFromJson(
        json['derivedThroughEventID'] ?? json['derivedThroughEventId'],
      ),
      assistantMessageId: _stringFromJson(
        json['assistantMessageID'] ?? json['assistantMessageId'],
      ),
      text: _stringFromJson(json['text']),
      typedParts: _listOfMaps(json['typedParts'])
          .map(RuntimeTypedPart.fromJson)
          .toList(growable: false),
    );
  }
}

class RuntimeTypedPart {
  const RuntimeTypedPart({required this.type, this.text = ''});

  final String type;
  final String text;

  factory RuntimeTypedPart.fromJson(Map<String, dynamic> json) {
    return RuntimeTypedPart(
      type: _stringFromJson(json['type']),
      text: _stringFromJson(json['text']),
    );
  }
}
```

Add the part directive in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`:

```dart
part 'runtime_turn_views.dart';
```

If `_intFromJson`, `_stringFromJson`, or `_listOfMaps` names differ, use the existing helpers in `runtime_models.dart` and keep the tests’ expected behavior unchanged.

- [ ] **Step 4: Extend `RuntimeEvent`**

In the existing `RuntimeEvent` class, add fields:

```dart
final String turnId;
final String eventId;
final String view;
final int viewVersion;
final String assistantMessageId;
final String derivedThroughEventId;
```

Parse them in `RuntimeEvent.fromJson` from:

```dart
turnId: _stringFromJson(json['turnId']),
eventId: _stringFromJson(json['eventId']),
view: _stringFromJson(json['view']),
viewVersion: _intFromJson(json['viewVersion']),
assistantMessageId: _stringFromJson(json['assistantMessageId']),
derivedThroughEventId: _stringFromJson(json['derivedThroughEventId']),
```

- [ ] **Step 5: Add API method to fetch assistant view**

Extend `RuntimeTurnApiClient` in `runtime_api_client.dart`:

```dart
Future<RuntimeAssistantView> fetchTurnAssistantView({
  required String workspaceId,
  required String sessionId,
  required String turnId,
  String assistantMessageId = 'assistant',
});
```

Implement for `TasteCodeApi` using GET `/api/turn/views/assistant` with query parameters. Implement for `TasteCodeGrpcApi` by delegating to HTTP `TasteCodeApi` until gRPC proto support is added.

- [ ] **Step 6: Run tests**

Run:

```bash
cd clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add clients/flutter/tastecode_ui/lib/src/data/runtime_turn_views.dart clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: add flutter turn view DTOs"
```

---

### Task 9: Flutter consumes view invalidations while keeping legacy text fallback

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart` or create focused widget/state tests if existing helpers support them.

- [ ] **Step 1: Add chat state for known view versions**

In `RuntimeChatConversation` or the existing `ChatConversation` model, add:

```dart
final Map<String, int> knownTurnViewVersions = <String, int>{};
```

Use keys like:

```dart
String runtimeViewVersionKey({
  required String turnId,
  required String view,
  String assistantMessageId = '',
}) => '$turnId|$view|$assistantMessageId';
```

- [ ] **Step 2: Route `view.invalidated` events in `_listenToTurnStream`**

In `taste_code_home_turn_stream.dart`, find the central event switch/if-chain that handles `RuntimeEvent` types. Add this branch before legacy `text` handling:

```dart
if (event.type == 'view.invalidated' && event.view == 'assistant') {
  await _handleAssistantViewInvalidation(chat, event);
  continue;
}
```

Add helper:

```dart
Future<void> _handleAssistantViewInvalidation(
  ChatConversation chat,
  RuntimeEvent event,
) async {
  final turnId = event.turnId.trim();
  final assistantId = event.assistantMessageId.trim().isEmpty
      ? 'assistant'
      : event.assistantMessageId.trim();
  final key = runtimeViewVersionKey(
    turnId: turnId,
    view: event.view,
    assistantMessageId: assistantId,
  );
  final known = chat.knownTurnViewVersions[key] ?? 0;
  if (event.viewVersion <= known) {
    return;
  }
  final view = await _turnApi.fetchTurnAssistantView(
    workspaceId: chat.workspacePath,
    sessionId: chat.id,
    turnId: turnId,
    assistantMessageId: assistantId,
  );
  chat.knownTurnViewVersions[key] = view.viewVersion;
  final assistant = chat.activeAssistant ?? _ensureActiveAssistantMessage(chat);
  assistant.setText(view.text);
  _mutateChatAndSummary(chat, () {
    _upsertSummaryForChat(chat);
  });
}
```

Use the actual helper that creates/gets the active assistant in this file. If there is no `_ensureActiveAssistantMessage`, add a small focused helper that follows the existing active-assistant creation path used when the first legacy `text` event arrives.

- [ ] **Step 3: Keep legacy text path as fallback**

Do not remove the existing text batching/appending path. Add a guard so if a view invalidation has already advanced the assistant for a turn, legacy text events do not duplicate text. Use a per-chat boolean/key:

```dart
final usesMaterializedAssistantView = chat.knownTurnViewVersions.keys.any(
  (key) => key.contains('|assistant|'),
);
if (usesMaterializedAssistantView && event.type == 'text') {
  continue;
}
```

Make this guard specific to the active turn ID once turn IDs are reliably present on text events.

- [ ] **Step 4: Run Flutter tests**

Run:

```bash
cd clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 5: Manual verification**

Run the app against the server and start a chat turn. Verify in browser/dev logs that:

- `view.invalidated` events arrive.
- The assistant message updates from `fetchTurnAssistantView`.
- No duplicate assistant text appears.
- Stopping a turn still works.

- [ ] **Step 6: Commit**

```bash
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: consume turn view invalidations in flutter"
```

---

### Task 10: Reconnect by materialized view version

**Files:**
- Modify: `go/internal/webui/api_types.go`
- Modify: `go/internal/webui/turn_handlers.go`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`
- Create or modify: `go/internal/webui/turn_view_resume_test.go`

- [ ] **Step 1: Extend turn request with known view versions**

In Go `turnRequest`, add:

```go
KnownViews map[string]uint64 `json:"knownViews,omitempty"`
```

In Dart `streamTurn`, add optional parameter:

```dart
Map<String, int> knownViews = const <String, int>{},
```

Include it in the POST body when non-empty.

- [ ] **Step 2: Write failing Go resume test**

Create `go/internal/webui/turn_view_resume_test.go`:

```go
package webui

import "testing"

func TestViewInvalidationNewerThanKnownView(t *testing.T) {
	known := map[string]uint64{"turn-1|assistant|assistant": 1}
	in := streamEvent{Type: "view.invalidated", TurnID: "turn-1", View: "assistant", AssistantMessageID: "assistant", ViewVersion: 2}
	if !viewInvalidationNewerThanKnown(in, known) {
		t.Fatal("version 2 should be newer than known version 1")
	}
	in.ViewVersion = 1
	if viewInvalidationNewerThanKnown(in, known) {
		t.Fatal("version 1 should not be newer than known version 1")
	}
}
```

- [ ] **Step 3: Implement known-view filtering helper**

Add to `turn_handlers.go` or a focused helper file:

```go
func viewInvalidationKey(event streamEvent) string {
	return event.TurnID + "|" + event.View + "|" + event.AssistantMessageID
}

func viewInvalidationNewerThanKnown(event streamEvent, known map[string]uint64) bool {
	if event.Type != "view.invalidated" || len(known) == 0 {
		return true
	}
	return event.ViewVersion > known[viewInvalidationKey(event)]
}
```

In `handleChatTurnStream`, before `writer.Write(event)`, skip stale invalidations:

```go
if event.Type == "view.invalidated" && !viewInvalidationNewerThanKnown(event, req.KnownViews) {
	continue
}
```

- [ ] **Step 4: Flutter sends known views on resume**

When `streamTurn(... resume: true ...)` is called, pass `knownViews: chat.knownTurnViewVersions`.

- [ ] **Step 5: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run TestViewInvalidationNewerThanKnown
cd clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add go/internal/webui/api_types.go go/internal/webui/turn_handlers.go go/internal/webui/turn_view_resume_test.go clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart
git commit -m "feat: resume turn streams by view version"
```

---

### Task 11: Debug replay and rebuild command hooks

**Files:**
- Modify: `go/internal/webui/turn_event_views_handlers.go`
- Modify: `go/internal/webui/turn_event_views_handlers_test.go`
- Modify: `go/internal/turnstream/store.go`
- Create: `go/internal/turnstream/rebuild_test.go`

- [ ] **Step 1: Write failing rebuild test**

Create `go/internal/turnstream/rebuild_test.go`:

```go
package turnstream

import (
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

func TestRebuildTurnViewsFromRawEvents(t *testing.T) {
	kv, err := kvstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer kv.Close()
	store := NewStore(kv)
	if err := store.Append(testEvent("event-001", 1, "Hello")); err != nil {
		t.Fatalf("Append() error = %v", err)
	}
	views, err := store.RebuildTurnViews("workspace", "chat-a", "turn-1", MaterializeOptions{AuthorizedModelProducerID: "model-a"})
	if err != nil {
		t.Fatalf("RebuildTurnViews() error = %v", err)
	}
	if views.Assistants["assistant-1"].Text != "Hello" {
		t.Fatalf("rebuilt text = %q", views.Assistants["assistant-1"].Text)
	}
}
```

- [ ] **Step 2: Implement rebuild helper**

Append to `go/internal/turnstream/store.go`:

```go
func (s *Store) RebuildTurnViews(workspaceID, sessionID, turnID string, options MaterializeOptions) (TurnViews, error) {
	events, err := s.ListTurnEvents(workspaceID, sessionID, turnID)
	if err != nil {
		return TurnViews{}, err
	}
	views, _, err := MaterializeTurn(events, options)
	if err != nil {
		return TurnViews{}, err
	}
	if err := s.SaveTurnViews(views); err != nil {
		return TurnViews{}, err
	}
	return views, nil
}
```

- [ ] **Step 3: Add HTTP rebuild endpoint for debug use**

In `turn_event_views_handlers.go`, add POST handler `/api/turn/rebuild-views`:

```go
func (s *Server) handleTurnRebuildViews(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	store := s.turnStreamStore()
	if store == nil || !store.Available() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "turn stream store is unavailable"})
		return
	}
	var req struct {
		WorkspaceID string `json:"workspaceId"`
		SessionID   string `json:"sessionId"`
		TurnID      string `json:"turnId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	views, err := store.RebuildTurnViews(req.WorkspaceID, req.SessionID, req.TurnID, turnstream.MaterializeOptions{AuthorizedModelProducerID: "model-stream"})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, views)
}
```

Import `encoding/json`.

- [ ] **Step 4: Register route and test it**

Add route:

```go
mux.HandleFunc("/api/turn/rebuild-views", s.handleTurnRebuildViews)
```

Add a handler test that appends a raw event, POSTs rebuild, and asserts the response contains the assistant text.

- [ ] **Step 5: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/turnstream ./internal/webui -run 'TestRebuildTurnViews|TestHandleTurn'
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add go/internal/turnstream/store.go go/internal/turnstream/rebuild_test.go go/internal/webui/turn_event_views_handlers.go go/internal/webui/turn_event_views_handlers_test.go go/internal/webui/routes.go
git commit -m "feat: rebuild turn views from raw events"
```

---

### Task 12: Broaden event conversion for tools, errors, metrics, and lifecycle

**Files:**
- Modify: `go/internal/webui/turn_event_persistence.go`
- Modify: `go/internal/webui/turn_event_persistence_test.go`
- Modify: `go/internal/turnstream/materializer.go`
- Modify: `go/internal/turnstream/materializer_test.go`

- [ ] **Step 1: Add tests for tool and metric events**

Add cases asserting:

- `streamEvent{Type:"tool", Tool:&toolDTO{ID:"tool-1", Name:"read_file", Output:"ok"}}` becomes `tool.call.completed` and writes `ToolView`.
- `streamEvent{Type:"token_speed", TokenSpeed:&tokenSpeedDTO{OutputTokens:10}}` becomes `metric.token` and writes `MetricsView`.
- `streamEvent{Type:"error", Error:"boom"}` sets turn state to failed.

Use existing DTO types from `api_types.go`.

- [ ] **Step 2: Extend `canonicalEvent` switch**

Map current legacy events:

```go
case "tool":
    eventType = turnstream.EventToolCallCompleted
case "token_speed":
    eventType = turnstream.EventMetricToken
case "context":
    eventType = turnstream.EventMetricTiming
case "thinking", "reasoning":
    eventType = turnstream.EventProviderNativeDelta
```

Encode the full legacy event in payload for audit/debug while also including normalized fields the materializer needs.

- [ ] **Step 3: Extend materializer**

Handle:

- `EventToolCallCompleted` → update `views.Tools[toolCallID]`.
- `EventMetricToken` → update `views.Metrics`.
- `EventTurnFailed` → set turn state `failed`.
- `EventProviderNativeDelta` → do not change assistant text, but keep turn version advancing.

- [ ] **Step 4: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/turnstream ./internal/webui -run 'TestMaterializer|TestPersistentTurnEventSink'
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add go/internal/webui/turn_event_persistence.go go/internal/webui/turn_event_persistence_test.go go/internal/turnstream/materializer.go go/internal/turnstream/materializer_test.go
git commit -m "feat: persist tool metric and lifecycle turn events"
```

---

### Task 13: Legacy history compatibility and migration bridge

**Files:**
- Modify: `go/internal/webui/chat_history_store.go`
- Create: `go/internal/webui/chat_history_turnstream_bridge_test.go`

- [ ] **Step 1: Write compatibility tests**

Add tests for two cases:

1. If Badger assistant view exists for a loaded active/recent turn, chat conversation rendering can use the materialized view text.
2. If no raw events/views exist, existing JSONL/session history path remains unchanged.

- [ ] **Step 2: Add optional view overlay helper**

Add a focused helper in `chat_history_store.go`:

```go
func (s *Server) assistantViewForChatTurn(workspaceID, sessionID, turnID, assistantID string) (turnstream.AssistantView, bool) {
	store := s.turnStreamStore()
	if store == nil || !store.Available() {
		return turnstream.AssistantView{}, false
	}
	view, found, err := store.GetAssistantView(workspaceID, sessionID, turnID, assistantID)
	if err != nil || !found {
		return turnstream.AssistantView{}, false
	}
	return view, true
}
```

Only apply this where the server can reliably map a chat message to a turn ID. Do not guess for old JSONL sessions; those remain legacy materialized data.

- [ ] **Step 3: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestChatHistory|Test.*TurnstreamBridge'
```

Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add go/internal/webui/chat_history_store.go go/internal/webui/chat_history_turnstream_bridge_test.go
git commit -m "feat: bridge chat history to turn stream views"
```

---

### Task 14: Verification, performance, and docs update

**Files:**
- Modify: `docs/AutoByTaste/specs/2026-07-21-badger-durable-llm-turn-event-stream-design.md` only if implementation clarified behavior.
- Create: `docs/AutoByTaste/notes/badger-turn-stream-verification.md` or add to existing developer docs if there is a better local convention.

- [ ] **Step 1: Run Go package tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore ./internal/turnstream ./internal/webui
```

Expected: PASS.

- [ ] **Step 2: Run Flutter tests**

Run:

```bash
cd clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 3: Manual streaming verification**

Start the server/UI using the repo’s normal development command. Submit a chat turn and verify:

- Badger contains keys under `turnstream` namespace with `stream/v1/ws/...`.
- Badger contains keys under `turnstream` namespace with `view/v1/ws/...`.
- The NDJSON stream includes legacy `text`/`done` events plus `view.invalidated` events.
- Flutter renders a single assistant response without duplicate text.
- Disconnect/reconnect resumes by `knownViews` and does not replay stale invalidations.
- `/api/turn/raw-events` returns canonical events.
- `/api/turn/rebuild-views` rebuilds the assistant view from raw events.

- [ ] **Step 4: Document verification commands**

Create `docs/AutoByTaste/notes/badger-turn-stream-verification.md`:

```markdown
# Badger Turn Stream Verification

## Automated checks

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore ./internal/turnstream ./internal/webui
cd clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart
```

## Manual checks

1. Start a chat turn.
2. Confirm `view.invalidated` events arrive in the turn stream.
3. Fetch `/api/turn/views/assistant?workspaceId=<workspace>&sessionId=<chat>&turnId=<turn>&assistantMessageId=assistant`.
4. Fetch `/api/turn/raw-events?workspaceId=<workspace>&sessionId=<chat>&turnId=<turn>`.
5. POST `/api/turn/rebuild-views` with the same identifiers.
6. Confirm Flutter shows one assistant response with no duplicated terminal output.
```
```

- [ ] **Step 5: Final status check**

Run:

```bash
git status --short
git log --oneline -5
```

Expected: only intentional doc/test/code changes staged or committed; recent commits show each implementation phase.

- [ ] **Step 6: Commit docs**

```bash
git add docs/AutoByTaste/notes/badger-turn-stream-verification.md docs/AutoByTaste/specs/2026-07-21-badger-durable-llm-turn-event-stream-design.md
git commit -m "docs: add badger turn stream verification notes"
```

---

## Self-review

### Spec coverage

- Raw events canonical and forever retained: Tasks 1-3, 6, 7, 11.
- Badger key layout: Task 2.
- JSON codec now, future codec field preserved: Tasks 1 and 3. Additional binary codecs remain enabled by schema and can be added without changing envelope.
- Multiple direct producers and authorized assistant deltas: Tasks 1, 4, 6, 12.
- Normalized typed parts plus native/debug payloads: Tasks 4 and 12.
- Incremental materialized Badger views: Tasks 4-6.
- UI lightweight invalidation events: Tasks 6, 8, 9.
- Hybrid reconnect by view version/raw event ID: Tasks 7, 10, 11.
- Error handling/rebuild: Tasks 4, 6, 11.
- Testing strategy: every task includes targeted tests; Task 14 includes integration verification.

### Intentional implementation constraints

- First implementation uses JSON payloads while preserving `codec` for CBOR/MessagePack/Protobuf/FlatBuffers. Do not add binary codec dependencies until a measured need exists.
- First implementation stores provider-native/debug payloads as JSON legacy-event payloads for non-text event types. Provider-specific byte-for-byte fragments can be added once provider adapters expose them at this layer.
- Existing NDJSON stream remains backward compatible until Flutter view invalidation behavior is proven stable.
