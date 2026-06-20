# Realtime Local Voice Agent Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a local-first true duplex realtime voice mode in TasteCode, integrated into the existing Flutter composer and Go conversation runtime.

**Architecture:** Add a runtime-owned realtime voice session service with a transport-neutral protocol, fake engine first, then Apple Silicon local-engine adapter. Flutter captures/plays audio and renders events; Go owns session state, STT/VAD/TTS routing, normal turn/tool integration, and hard-cancel interruption.

**Tech Stack:** Go, gRPC/protobuf, existing TasteCode `webui` and `runtime` packages, Flutter/Dart, `record`, `audioplayers`, generated protobuf clients, fake deterministic test engines.

---

## Scope Check

This is one cohesive feature because the protocol, runtime state machine, engine adapter, and composer UI must agree on the same session/event model. The plan is still split into independently testable tasks: protocol, runtime session core, gRPC service, Flutter client models, composer UI integration, fake end-to-end flow, and Apple Silicon adapter seam.

## File Structure

### New Go files

- `go/internal/realtimevoice/types.go` — transport-neutral session states, client messages, runtime events, audio format, engine interfaces.
- `go/internal/realtimevoice/session.go` — realtime session coordinator, state transitions, audio-frame handling, transcript commit, assistant sentence segmentation, TTS queue, hard-cancel behavior.
- `go/internal/realtimevoice/session_test.go` — deterministic tests for lifecycle, transcript flow, sentence segmentation, and interruption.
- `go/internal/realtimevoice/fake_engine.go` — test/dev fake `RealtimeVoiceEngine` that emits scripted partials, commits, and fake WAV payloads.
- `go/internal/realtimevoice/fake_engine_test.go` — fake engine behavior tests.
- `proto/tastecode/ui/v1/voice.proto` — gRPC message/service definition for bidirectional realtime voice streaming.
- `go/internal/webui/grpc_voice.go` — gRPC service method that bridges protobuf stream messages to `realtimevoice.Session`.
- `go/internal/webui/grpc_voice_test.go` — bufconn tests for realtime voice stream start/audio/commit/interrupt/stop.

### Modified Go files

- `go/internal/webui/grpc_services.go` — embed/register `VoiceServiceServer`.
- `go/internal/webui/server.go` — add optional `RealtimeVoiceFactory`/feature flag plumbing if config constructor needs it.
- Generated Go files under `go/internal/grpcui/uiv1/` — generated from `voice.proto`.

### New Flutter files

- `clients/flutter/tastecode_ui/lib/src/data/realtime_voice_models.dart` — Dart state/event models independent of generated protobufs.
- `clients/flutter/tastecode_ui/lib/src/data/realtime_voice_client.dart` — client interface and gRPC implementation wrapper.
- `clients/flutter/tastecode_ui/test/realtime_voice_models_test.dart` — model mapping tests.
- `clients/flutter/tastecode_ui/test/realtime_voice_client_test.dart` — fake transport/client behavior tests.

### Modified Flutter files

- `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart` — import/export new realtime voice files or add `part` if current library structure requires it.
- `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart` — expose `RuntimeRealtimeVoiceApiClient` factory and add `_voiceClient` to `TasteCodeGrpcApi`.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart` — add realtime voice state fields and initialize client.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_projects_attachments.dart` — route mic button to realtime session when feature flag is enabled; retain existing short-record fallback.
- `clients/flutter/tastecode_ui/lib/src/components/composer_input.dart` — render partial transcript/status as ephemeral composer content.
- `clients/flutter/tastecode_ui/lib/src/components/composer_footer.dart` or `components/composer_actions.dart` — adjust mic button states and stop action.
- Generated Dart files under `clients/flutter/tastecode_ui/lib/src/generated/proto/tastecode/ui/v1/` — generated from `voice.proto`.

---

### Task 1: Add Transport-Neutral Go Realtime Voice Types

**Files:**
- Create: `go/internal/realtimevoice/types.go`
- Test: `go/internal/realtimevoice/session_test.go`

- [ ] **Step 1: Write the failing state/type test**

Create `go/internal/realtimevoice/session_test.go` with:

```go
package realtimevoice

import "testing"

func TestSessionStateStringsAreStable(t *testing.T) {
	cases := map[SessionState]string{
		SessionStateIdle:               "idle",
		SessionStateListening:          "listening",
		SessionStateUserSpeaking:       "user_speaking",
		SessionStateCommittingUserTurn: "committing_user_turn",
		SessionStateAssistantThinking:  "assistant_thinking",
		SessionStateAssistantSpeaking:  "assistant_speaking",
		SessionStateInterrupted:        "interrupted",
		SessionStateStopping:           "stopping",
		SessionStateError:              "error",
	}
	for state, want := range cases {
		if got := string(state); got != want {
			t.Fatalf("state %v = %q, want %q", state, got, want)
		}
	}
}

func TestAudioFormatDefaultsToPCM16Mono16k(t *testing.T) {
	format := DefaultAudioFormat()
	if format.Encoding != AudioEncodingPCM16 || format.SampleRateHz != 16000 || format.Channels != 1 {
		t.Fatalf("DefaultAudioFormat() = %+v, want pcm16 16k mono", format)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run:

```bash
go test ./go/internal/realtimevoice -run 'TestSessionStateStringsAreStable|TestAudioFormatDefaultsToPCM16Mono16k' -count=1
```

Expected: FAIL because package/types do not exist.

- [ ] **Step 3: Add the minimal type definitions**

Create `go/internal/realtimevoice/types.go`:

```go
package realtimevoice

import (
	"context"
	"time"
)

type SessionState string

const (
	SessionStateIdle               SessionState = "idle"
	SessionStateListening          SessionState = "listening"
	SessionStateUserSpeaking       SessionState = "user_speaking"
	SessionStateCommittingUserTurn SessionState = "committing_user_turn"
	SessionStateAssistantThinking  SessionState = "assistant_thinking"
	SessionStateAssistantSpeaking  SessionState = "assistant_speaking"
	SessionStateInterrupted        SessionState = "interrupted"
	SessionStateStopping           SessionState = "stopping"
	SessionStateError              SessionState = "error"
)

type AudioEncoding string

const (
	AudioEncodingPCM16 AudioEncoding = "pcm16"
	AudioEncodingOpus  AudioEncoding = "opus"
)

type AudioFormat struct {
	Encoding     AudioEncoding
	SampleRateHz int
	Channels     int
}

func DefaultAudioFormat() AudioFormat {
	return AudioFormat{Encoding: AudioEncodingPCM16, SampleRateHz: 16000, Channels: 1}
}

type SessionConfig struct {
	SessionID       string
	ChatID          string
	WorkspaceRoot   string
	ModelRouteJSON  string
	PermissionMode  string
	TurnMode        string
	TurnEconomyMode string
	AudioFormat     AudioFormat
}

type AudioFrame struct {
	Sequence  int64
	Timestamp time.Time
	Format    AudioFormat
	Data      []byte
}

type TranscriptEvent struct {
	Text      string
	Final     bool
	Sequence  int64
	StartedAt time.Time
	EndedAt   time.Time
}

type TTSRequest struct {
	Sequence int64
	Text     string
}

type TTSAudio struct {
	Sequence int64
	Text     string
	MimeType string
	Data     []byte
}

type EngineEvent struct {
	PartialTranscript   *TranscriptEvent
	CommittedTranscript *TranscriptEvent
	Interrupted         bool
	Error               error
}

type RealtimeVoiceEngine interface {
	Start(ctx context.Context, config SessionConfig) error
	AcceptAudio(ctx context.Context, frame AudioFrame) error
	Events() <-chan EngineEvent
	Synthesize(ctx context.Context, req TTSRequest) (TTSAudio, error)
	Stop(ctx context.Context) error
}

type TurnRunner interface {
	RunVoiceTurn(ctx context.Context, input string, config SessionConfig, emit func(RuntimeTurnEvent)) error
	StopVoiceTurn(ctx context.Context, config SessionConfig) error
}

type RuntimeTurnEvent struct {
	Seq    int64
	Type   string
	Text   string
	Status string
	JSON   string
}

type EventType string

const (
	EventSessionStarted          EventType = "session_started"
	EventSessionStateChanged     EventType = "session_state_changed"
	EventPartialTranscript       EventType = "partial_transcript"
	EventCommittedTranscript     EventType = "committed_transcript"
	EventTurn                    EventType = "turn_event"
	EventAssistantSentence       EventType = "assistant_sentence"
	EventTTSAudio                EventType = "tts_audio"
	EventAssistantAudioCancelled EventType = "assistant_audio_cancelled"
	EventSessionError            EventType = "session_error"
	EventSessionStopped          EventType = "session_stopped"
)

type Event struct {
	Type       EventType
	SessionID  string
	State      SessionState
	Text       string
	Sequence   int64
	MimeType   string
	Audio      []byte
	TurnEvent  *RuntimeTurnEvent
	Error      string
	OccurredAt time.Time
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run:

```bash
go test ./go/internal/realtimevoice -run 'TestSessionStateStringsAreStable|TestAudioFormatDefaultsToPCM16Mono16k' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add go/internal/realtimevoice/types.go go/internal/realtimevoice/session_test.go
git commit -m "feat: add realtime voice core types"
```

---

### Task 2: Implement Session Lifecycle And Transcript Commit Flow

**Files:**
- Create: `go/internal/realtimevoice/session.go`
- Modify: `go/internal/realtimevoice/session_test.go`

- [ ] **Step 1: Add failing lifecycle and commit tests**

Append to `go/internal/realtimevoice/session_test.go`:

```go
func TestSessionStartAudioCommitAndStop(t *testing.T) {
	engine := NewFakeEngine()
	runner := &fakeTurnRunner{}
	session := NewSession(SessionConfig{SessionID: "voice-1", ChatID: "chat-1", AudioFormat: DefaultAudioFormat()}, engine, runner)

	ctx := context.Background()
	if err := session.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if got := collectEventTypes(session.Events(), 2); !equalEventTypes(got, []EventType{EventSessionStarted, EventSessionStateChanged}) {
		t.Fatalf("start event types = %v", got)
	}

	engine.QueuePartial("hel", 1)
	engine.QueueCommit("hello", 2)
	if err := session.AcceptAudio(ctx, AudioFrame{Sequence: 1, Format: DefaultAudioFormat(), Data: []byte{1, 2, 3}}); err != nil {
		t.Fatalf("AcceptAudio: %v", err)
	}
	got := collectEventTypes(session.Events(), 4)
	want := []EventType{EventPartialTranscript, EventCommittedTranscript, EventSessionStateChanged, EventTurn}
	if !equalEventTypes(got, want) {
		t.Fatalf("event types = %v, want %v", got, want)
	}
	if runner.inputs[0] != "hello" {
		t.Fatalf("runner input = %q, want hello", runner.inputs[0])
	}

	if err := session.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	got = collectEventTypes(session.Events(), 2)
	want = []EventType{EventSessionStateChanged, EventSessionStopped}
	if !equalEventTypes(got, want) {
		t.Fatalf("stop event types = %v, want %v", got, want)
	}
}

type fakeTurnRunner struct {
	inputs  []string
	stopped int
}

func (r *fakeTurnRunner) RunVoiceTurn(ctx context.Context, input string, config SessionConfig, emit func(RuntimeTurnEvent)) error {
	r.inputs = append(r.inputs, input)
	emit(RuntimeTurnEvent{Seq: int64(len(r.inputs)), Type: "assistant_delta", Text: "Hi there."})
	return nil
}

func (r *fakeTurnRunner) StopVoiceTurn(ctx context.Context, config SessionConfig) error {
	r.stopped++
	return nil
}

func collectEventTypes(ch <-chan Event, n int) []EventType {
	out := make([]EventType, 0, n)
	for len(out) < n {
		select {
		case event := <-ch:
			out = append(out, event.Type)
		case <-time.After(time.Second):
			return out
		}
	}
	return out
}

func equalEventTypes(a, b []EventType) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run:

```bash
go test ./go/internal/realtimevoice -run TestSessionStartAudioCommitAndStop -count=1
```

Expected: FAIL because `NewSession`, session methods, and fake engine do not exist.

- [ ] **Step 3: Implement the session coordinator**

Create `go/internal/realtimevoice/session.go`:

```go
package realtimevoice

import (
	"context"
	"strings"
	"sync"
	"time"
)

type Session struct {
	mu       sync.Mutex
	config   SessionConfig
	engine   RealtimeVoiceEngine
	runner   TurnRunner
	state    SessionState
	events   chan Event
	turnCtx  context.Context
	turnStop context.CancelFunc
}

func NewSession(config SessionConfig, engine RealtimeVoiceEngine, runner TurnRunner) *Session {
	if config.AudioFormat.Encoding == "" {
		config.AudioFormat = DefaultAudioFormat()
	}
	return &Session{config: config, engine: engine, runner: runner, state: SessionStateIdle, events: make(chan Event, 64)}
}

func (s *Session) Events() <-chan Event { return s.events }

func (s *Session) Start(ctx context.Context) error {
	if err := s.engine.Start(ctx, s.config); err != nil {
		s.emit(Event{Type: EventSessionError, SessionID: s.config.SessionID, Error: err.Error(), OccurredAt: time.Now().UTC()})
		return err
	}
	s.emit(Event{Type: EventSessionStarted, SessionID: s.config.SessionID, State: SessionStateListening, OccurredAt: time.Now().UTC()})
	s.setState(SessionStateListening)
	go s.forwardEngineEvents(ctx)
	return nil
}

func (s *Session) AcceptAudio(ctx context.Context, frame AudioFrame) error {
	return s.engine.AcceptAudio(ctx, frame)
}

func (s *Session) Interrupt(ctx context.Context) error {
	s.setState(SessionStateInterrupted)
	s.emit(Event{Type: EventAssistantAudioCancelled, SessionID: s.config.SessionID, OccurredAt: time.Now().UTC()})
	s.mu.Lock()
	cancel := s.turnStop
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if s.runner != nil {
		return s.runner.StopVoiceTurn(ctx, s.config)
	}
	return nil
}

func (s *Session) Stop(ctx context.Context) error {
	s.setState(SessionStateStopping)
	if err := s.engine.Stop(ctx); err != nil {
		s.emit(Event{Type: EventSessionError, SessionID: s.config.SessionID, Error: err.Error(), OccurredAt: time.Now().UTC()})
		return err
	}
	s.emit(Event{Type: EventSessionStopped, SessionID: s.config.SessionID, State: SessionStateStopping, OccurredAt: time.Now().UTC()})
	return nil
}

func (s *Session) forwardEngineEvents(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-s.engine.Events():
			if !ok {
				return
			}
			s.handleEngineEvent(ctx, event)
		}
	}
}

func (s *Session) handleEngineEvent(ctx context.Context, event EngineEvent) {
	if event.Error != nil {
		s.setState(SessionStateError)
		s.emit(Event{Type: EventSessionError, SessionID: s.config.SessionID, Error: event.Error.Error(), OccurredAt: time.Now().UTC()})
		return
	}
	if event.Interrupted {
		_ = s.Interrupt(ctx)
		return
	}
	if event.PartialTranscript != nil {
		s.emit(Event{Type: EventPartialTranscript, SessionID: s.config.SessionID, Text: event.PartialTranscript.Text, Sequence: event.PartialTranscript.Sequence, OccurredAt: time.Now().UTC()})
	}
	if event.CommittedTranscript != nil {
		text := strings.TrimSpace(event.CommittedTranscript.Text)
		if text == "" {
			return
		}
		s.setState(SessionStateCommittingUserTurn)
		s.emit(Event{Type: EventCommittedTranscript, SessionID: s.config.SessionID, Text: text, Sequence: event.CommittedTranscript.Sequence, OccurredAt: time.Now().UTC()})
		s.runTurn(ctx, text)
	}
}

func (s *Session) runTurn(ctx context.Context, text string) {
	if s.runner == nil {
		return
	}
	s.setState(SessionStateAssistantThinking)
	turnCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.turnCtx = turnCtx
	s.turnStop = cancel
	s.mu.Unlock()
	_ = s.runner.RunVoiceTurn(turnCtx, text, s.config, func(turn RuntimeTurnEvent) {
		s.emit(Event{Type: EventTurn, SessionID: s.config.SessionID, TurnEvent: &turn, Text: turn.Text, Sequence: turn.Seq, OccurredAt: time.Now().UTC()})
	})
}

func (s *Session) setState(state SessionState) {
	s.mu.Lock()
	s.state = state
	s.mu.Unlock()
	s.emit(Event{Type: EventSessionStateChanged, SessionID: s.config.SessionID, State: state, OccurredAt: time.Now().UTC()})
}

func (s *Session) emit(event Event) {
	select {
	case s.events <- event:
	default:
	}
}
```

- [ ] **Step 4: Add imports required by the test**

Ensure `go/internal/realtimevoice/session_test.go` imports:

```go
import (
	"context"
	"testing"
	"time"
)
```

- [ ] **Step 5: Run the test to verify it passes after Task 3 fake engine exists**

If Task 3 has not yet added `NewFakeEngine`, this test still fails with `undefined: NewFakeEngine`; continue to Task 3 before expecting PASS.

- [ ] **Step 6: Commit after Task 3 passes the lifecycle test**

```bash
git add go/internal/realtimevoice/session.go go/internal/realtimevoice/session_test.go go/internal/realtimevoice/fake_engine.go
git commit -m "feat: add realtime voice session lifecycle"
```

---

### Task 3: Add Deterministic Fake Realtime Voice Engine

**Files:**
- Create: `go/internal/realtimevoice/fake_engine.go`
- Create: `go/internal/realtimevoice/fake_engine_test.go`

- [ ] **Step 1: Write failing fake engine tests**

Create `go/internal/realtimevoice/fake_engine_test.go`:

```go
package realtimevoice

import (
	"context"
	"testing"
	"time"
)

func TestFakeEngineEmitsQueuedPartialAndCommitOnAudio(t *testing.T) {
	engine := NewFakeEngine()
	engine.QueuePartial("hel", 1)
	engine.QueueCommit("hello", 2)
	if err := engine.Start(context.Background(), SessionConfig{SessionID: "voice-1"}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := engine.AcceptAudio(context.Background(), AudioFrame{Sequence: 1, Data: []byte{1}}); err != nil {
		t.Fatalf("AcceptAudio: %v", err)
	}
	first := waitEngineEvent(t, engine.Events())
	if first.PartialTranscript == nil || first.PartialTranscript.Text != "hel" {
		t.Fatalf("first event = %+v, want partial hel", first)
	}
	second := waitEngineEvent(t, engine.Events())
	if second.CommittedTranscript == nil || second.CommittedTranscript.Text != "hello" {
		t.Fatalf("second event = %+v, want commit hello", second)
	}
}

func TestFakeEngineSynthesizeReturnsWavBytes(t *testing.T) {
	engine := NewFakeEngine()
	audio, err := engine.Synthesize(context.Background(), TTSRequest{Sequence: 7, Text: "Hello."})
	if err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	if audio.Sequence != 7 || audio.Text != "Hello." || audio.MimeType != "audio/wav" || len(audio.Data) == 0 {
		t.Fatalf("audio = %+v", audio)
	}
}

func waitEngineEvent(t *testing.T, ch <-chan EngineEvent) EngineEvent {
	t.Helper()
	select {
	case event := <-ch:
		return event
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for engine event")
		return EngineEvent{}
	}
}
```

- [ ] **Step 2: Run the fake engine tests to verify they fail**

Run:

```bash
go test ./go/internal/realtimevoice -run TestFakeEngine -count=1
```

Expected: FAIL because `NewFakeEngine` does not exist.

- [ ] **Step 3: Implement the fake engine**

Create `go/internal/realtimevoice/fake_engine.go`:

```go
package realtimevoice

import (
	"context"
	"sync"
	"time"
)

type FakeEngine struct {
	mu     sync.Mutex
	events chan EngineEvent
	queue  []EngineEvent
}

func NewFakeEngine() *FakeEngine {
	return &FakeEngine{events: make(chan EngineEvent, 64)}
}

func (e *FakeEngine) Start(ctx context.Context, config SessionConfig) error {
	_, _ = ctx, config
	return nil
}

func (e *FakeEngine) AcceptAudio(ctx context.Context, frame AudioFrame) error {
	_, _ = ctx, frame
	e.mu.Lock()
	queued := append([]EngineEvent(nil), e.queue...)
	e.queue = nil
	e.mu.Unlock()
	for _, event := range queued {
		e.events <- event
	}
	return nil
}

func (e *FakeEngine) Events() <-chan EngineEvent { return e.events }

func (e *FakeEngine) Synthesize(ctx context.Context, req TTSRequest) (TTSAudio, error) {
	_, _ = ctx
	return TTSAudio{Sequence: req.Sequence, Text: req.Text, MimeType: "audio/wav", Data: []byte("RIFF-fake-wav")}, nil
}

func (e *FakeEngine) Stop(ctx context.Context) error {
	_ = ctx
	return nil
}

func (e *FakeEngine) QueuePartial(text string, sequence int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.queue = append(e.queue, EngineEvent{PartialTranscript: &TranscriptEvent{Text: text, Sequence: sequence, StartedAt: time.Now().UTC()}})
}

func (e *FakeEngine) QueueCommit(text string, sequence int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.queue = append(e.queue, EngineEvent{CommittedTranscript: &TranscriptEvent{Text: text, Final: true, Sequence: sequence, EndedAt: time.Now().UTC()}})
}

func (e *FakeEngine) QueueInterrupt() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.queue = append(e.queue, EngineEvent{Interrupted: true})
}
```

- [ ] **Step 4: Run all realtimevoice tests**

Run:

```bash
go test ./go/internal/realtimevoice -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

If Task 2 was not committed yet, use the Task 2 commit command. Otherwise run:

```bash
git add go/internal/realtimevoice/fake_engine.go go/internal/realtimevoice/fake_engine_test.go
git commit -m "test: add fake realtime voice engine"
```

---

### Task 4: Add Sentence-Level TTS Queue And Hard-Cancel Tests

**Files:**
- Modify: `go/internal/realtimevoice/session.go`
- Modify: `go/internal/realtimevoice/session_test.go`

- [ ] **Step 1: Add failing sentence and interrupt tests**

Append to `go/internal/realtimevoice/session_test.go`:

```go
func TestSessionSynthesizesCompletedAssistantSentences(t *testing.T) {
	engine := NewFakeEngine()
	runner := &fakeTurnRunner{assistantText: "First sentence. Second"}
	session := NewSession(SessionConfig{SessionID: "voice-1", AudioFormat: DefaultAudioFormat()}, engine, runner)
	ctx := context.Background()
	if err := session.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	collectEventTypes(session.Events(), 2)
	engine.QueueCommit("hello", 1)
	if err := session.AcceptAudio(ctx, AudioFrame{Sequence: 1, Format: DefaultAudioFormat(), Data: []byte{1}}); err != nil {
		t.Fatalf("AcceptAudio: %v", err)
	}
	got := collectEventTypes(session.Events(), 7)
	if !containsEventType(got, EventAssistantSentence) || !containsEventType(got, EventTTSAudio) {
		t.Fatalf("events = %v, want sentence and tts audio", got)
	}
}

func TestSessionInterruptStopsTurnAndCancelsAudio(t *testing.T) {
	engine := NewFakeEngine()
	runner := &fakeTurnRunner{assistantText: "Long answer."}
	session := NewSession(SessionConfig{SessionID: "voice-1", AudioFormat: DefaultAudioFormat()}, engine, runner)
	ctx := context.Background()
	if err := session.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	collectEventTypes(session.Events(), 2)
	if err := session.Interrupt(ctx); err != nil {
		t.Fatalf("Interrupt: %v", err)
	}
	got := collectEventTypes(session.Events(), 2)
	want := []EventType{EventSessionStateChanged, EventAssistantAudioCancelled}
	if !equalEventTypes(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if runner.stopped != 1 {
		t.Fatalf("runner stopped = %d, want 1", runner.stopped)
	}
}

func containsEventType(events []EventType, want EventType) bool {
	for _, event := range events {
		if event == want {
			return true
		}
	}
	return false
}
```

Change `fakeTurnRunner.RunVoiceTurn` in the same file to:

```go
func (r *fakeTurnRunner) RunVoiceTurn(ctx context.Context, input string, config SessionConfig, emit func(RuntimeTurnEvent)) error {
	r.inputs = append(r.inputs, input)
	text := r.assistantText
	if text == "" {
		text = "Hi there."
	}
	emit(RuntimeTurnEvent{Seq: int64(len(r.inputs)), Type: "assistant_delta", Text: text})
	return nil
}
```

And add the field:

```go
type fakeTurnRunner struct {
	inputs        []string
	stopped       int
	assistantText string
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
go test ./go/internal/realtimevoice -run 'TestSessionSynthesizesCompletedAssistantSentences|TestSessionInterruptStopsTurnAndCancelsAudio' -count=1
```

Expected: sentence test FAILS because `EventAssistantSentence` and `EventTTSAudio` are not emitted.

- [ ] **Step 3: Implement sentence segmentation and TTS emission**

In `go/internal/realtimevoice/session.go`, replace the `EventTurn` emit block inside `runTurn` with:

```go
	sentenceBuffer := ""
	_ = s.runner.RunVoiceTurn(turnCtx, text, s.config, func(turn RuntimeTurnEvent) {
		s.emit(Event{Type: EventTurn, SessionID: s.config.SessionID, TurnEvent: &turn, Text: turn.Text, Sequence: turn.Seq, OccurredAt: time.Now().UTC()})
		for _, sentence := range completeSentences(&sentenceBuffer, turn.Text) {
			s.setState(SessionStateAssistantSpeaking)
			s.emit(Event{Type: EventAssistantSentence, SessionID: s.config.SessionID, Text: sentence, Sequence: turn.Seq, OccurredAt: time.Now().UTC()})
			audio, err := s.engine.Synthesize(turnCtx, TTSRequest{Sequence: turn.Seq, Text: sentence})
			if err != nil {
				s.emit(Event{Type: EventSessionError, SessionID: s.config.SessionID, Error: err.Error(), OccurredAt: time.Now().UTC()})
				return
			}
			s.emit(Event{Type: EventTTSAudio, SessionID: s.config.SessionID, Text: audio.Text, Sequence: audio.Sequence, MimeType: audio.MimeType, Audio: audio.Data, OccurredAt: time.Now().UTC()})
		}
	})
```

Add this helper to `session.go`:

```go
func completeSentences(buffer *string, delta string) []string {
	*buffer += delta
	var out []string
	start := 0
	for i, r := range *buffer {
		if r == '.' || r == '!' || r == '?' {
			sentence := strings.TrimSpace((*buffer)[start : i+1])
			if sentence != "" {
				out = append(out, sentence)
			}
			start = i + 1
		}
	}
	*buffer = strings.TrimSpace((*buffer)[start:])
	return out
}
```

- [ ] **Step 4: Run all realtimevoice tests**

Run:

```bash
go test ./go/internal/realtimevoice -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add go/internal/realtimevoice/session.go go/internal/realtimevoice/session_test.go
git commit -m "feat: add sentence tts and voice interruption"
```

---

### Task 5: Define Realtime Voice gRPC Protocol

**Files:**
- Create: `proto/tastecode/ui/v1/voice.proto`
- Modify generated Go: `go/internal/grpcui/uiv1/voice.pb.go`, `go/internal/grpcui/uiv1/voice_grpc.pb.go`
- Modify generated Dart: `clients/flutter/tastecode_ui/lib/src/generated/proto/tastecode/ui/v1/voice.pb.dart`, `voice.pbenum.dart`, `voice.pbgrpc.dart`, `voice.pbjson.dart`

- [ ] **Step 1: Add the proto file**

Create `proto/tastecode/ui/v1/voice.proto`:

```proto
syntax = "proto3";

package tastecode.ui.v1;

import "proto/tastecode/ui/v1/chat.proto";
import "proto/tastecode/ui/v1/turn.proto";

option go_package = "github.com/autobytaste-lab/tastecode-go/internal/grpcui/uiv1;uiv1";

message VoiceAudioFormat {
  string encoding = 1;
  int32 sample_rate_hz = 2;
  int32 channels = 3;
}

message StartVoiceSession {
  string chat_id = 1;
  string workspace_root = 2;
  ChatModelRoute model_route = 3;
  string permission_mode = 4;
  string turn_mode = 5;
  string turn_economy_mode = 6;
  VoiceAudioFormat audio_format = 7;
}

message VoiceAudioFrame {
  int64 sequence = 1;
  int64 timestamp_unix_millis = 2;
  VoiceAudioFormat audio_format = 3;
  bytes data = 4;
}

message VoicePlaybackPosition {
  int64 sequence = 1;
  bool finished = 2;
}

message VoiceClientMessage {
  oneof kind {
    StartVoiceSession start_session = 1;
    VoiceAudioFrame audio_frame = 2;
    VoicePlaybackPosition playback_position = 3;
    bool interrupt = 4;
    bool stop_session = 5;
    bool cancel_session = 6;
  }
}

message VoiceSessionStateChanged {
  string state = 1;
}

message VoiceTranscript {
  string text = 1;
  int64 sequence = 2;
}

message VoiceTurnEvent {
  SubmitTurnResponse event = 1;
}

message VoiceAssistantSentence {
  string text = 1;
  int64 sequence = 2;
}

message VoiceTTSAudio {
  string text = 1;
  int64 sequence = 2;
  string mime_type = 3;
  bytes data = 4;
}

message VoiceSessionStarted {
  string voice_session_id = 1;
}

message VoiceSessionError {
  string message = 1;
  bool terminal = 2;
}

message VoiceServerEvent {
  int64 seq = 1;
  oneof kind {
    VoiceSessionStarted session_started = 2;
    VoiceSessionStateChanged session_state_changed = 3;
    VoiceTranscript partial_transcript = 4;
    VoiceTranscript committed_transcript = 5;
    VoiceTurnEvent turn_event = 6;
    VoiceAssistantSentence assistant_sentence = 7;
    VoiceTTSAudio tts_audio = 8;
    bool assistant_audio_cancelled = 9;
    VoiceSessionError session_error = 10;
    bool session_stopped = 11;
  }
}

service VoiceService {
  rpc StreamVoice(stream VoiceClientMessage) returns (stream VoiceServerEvent);
}
```

- [ ] **Step 2: Generate Go protobuf files**

Run from repo root:

```bash
protoc -I/Users/dev/autobytaste/taste-code \
  --go_out=/Users/dev/autobytaste/taste-code/go --go_opt=module=github.com/autobytaste-lab/tastecode-go \
  --go-grpc_out=/Users/dev/autobytaste/taste-code/go --go-grpc_opt=module=github.com/autobytaste-lab/tastecode-go \
  /Users/dev/autobytaste/taste-code/proto/tastecode/ui/v1/voice.proto
```

Expected: creates `go/internal/grpcui/uiv1/voice.pb.go` and `go/internal/grpcui/uiv1/voice_grpc.pb.go`.

- [ ] **Step 3: Generate Dart protobuf files**

Run:

```bash
protoc -I/Users/dev/autobytaste/taste-code \
  --dart_out=grpc:/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/generated \
  /Users/dev/autobytaste/taste-code/proto/tastecode/ui/v1/voice.proto
```

Expected: creates Dart generated files under `clients/flutter/tastecode_ui/lib/src/generated/proto/tastecode/ui/v1/`.

- [ ] **Step 4: Verify generated Go compiles**

Run:

```bash
go test ./go/internal/grpcui/uiv1 -count=1
```

Expected: PASS or `[no test files]`.

- [ ] **Step 5: Commit**

```bash
git add proto/tastecode/ui/v1/voice.proto go/internal/grpcui/uiv1/voice*.go clients/flutter/tastecode_ui/lib/src/generated/proto/tastecode/ui/v1/voice*.dart
git commit -m "feat: add realtime voice grpc protocol"
```

---

### Task 6: Bridge Realtime Voice Session To gRPC Service

**Files:**
- Create: `go/internal/webui/grpc_voice.go`
- Create: `go/internal/webui/grpc_voice_test.go`
- Modify: `go/internal/webui/grpc_services.go`

- [ ] **Step 1: Register the service in the runtime gRPC server**

In `go/internal/webui/grpc_services.go`, add to `runtimeGRPCServer`:

```go
	uiv1.UnimplementedVoiceServiceServer
```

And in `newRuntimeGRPCServer`, after `RegisterTurnServiceServer`:

```go
	uiv1.RegisterVoiceServiceServer(grpcServer, runtimeServer)
```

- [ ] **Step 2: Add failing bufconn stream test**

Create `go/internal/webui/grpc_voice_test.go`:

```go
package webui

import (
	"context"
	"net"
	"testing"
	"time"

	uiv1 "github.com/autobytaste-lab/tastecode-go/internal/grpcui/uiv1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/test/bufconn"
)

func TestGRPCVoiceServiceStartsAndStopsSession(t *testing.T) {
	workspace := t.TempDir()
	listener := bufconn.Listen(1024 * 1024)
	grpcServer := newRuntimeGRPCServer(newServer(Config{Submit: noopSubmit, CWD: workspace}))
	go func() { _ = grpcServer.Serve(listener) }()
	t.Cleanup(grpcServer.Stop)

	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }),
		grpc.WithInsecure(),
	)
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client := uiv1.NewVoiceServiceClient(conn)
	stream, err := client.StreamVoice(ctx)
	if err != nil {
		t.Fatalf("StreamVoice: %v", err)
	}
	if err := stream.Send(&uiv1.VoiceClientMessage{Kind: &uiv1.VoiceClientMessage_StartSession{StartSession: &uiv1.StartVoiceSession{ChatId: "chat-1", WorkspaceRoot: workspace, AudioFormat: &uiv1.VoiceAudioFormat{Encoding: "pcm16", SampleRateHz: 16000, Channels: 1}}}}); err != nil {
		t.Fatalf("send start: %v", err)
	}
	first, err := recvVoiceEvent(stream)
	if err != nil {
		t.Fatalf("recv first: %v", err)
	}
	if first.GetSessionStarted().GetVoiceSessionId() == "" {
		t.Fatalf("first event = %+v, want session_started", first)
	}
	if err := stream.Send(&uiv1.VoiceClientMessage{Kind: &uiv1.VoiceClientMessage_StopSession{StopSession: true}}); err != nil {
		t.Fatalf("send stop: %v", err)
	}
}

func recvVoiceEvent(stream uiv1.VoiceService_StreamVoiceClient) (*uiv1.VoiceServerEvent, error) {
	type result struct {
		event *uiv1.VoiceServerEvent
		err   error
	}
	ch := make(chan result, 1)
	go func() {
		event, err := stream.Recv()
		ch <- result{event: event, err: err}
	}()
	select {
	case got := <-ch:
		return got.event, got.err
	case <-time.After(time.Second):
		return nil, context.DeadlineExceeded
	}
}
```

- [ ] **Step 3: Run test to verify it fails**

Run:

```bash
go test ./go/internal/webui -run TestGRPCVoiceServiceStartsAndStopsSession -count=1
```

Expected: FAIL because `StreamVoice` is unimplemented.

- [ ] **Step 4: Implement minimal gRPC service with fake engine**

Create `go/internal/webui/grpc_voice.go`:

```go
package webui

import (
	"context"
	"fmt"
	"time"

	realtimevoice "github.com/autobytaste-lab/tastecode-go/internal/realtimevoice"
	uiv1 "github.com/autobytaste-lab/tastecode-go/internal/grpcui/uiv1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *runtimeGRPCServer) StreamVoice(stream uiv1.VoiceService_StreamVoiceServer) error {
	ctx := stream.Context()
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	start := first.GetStartSession()
	if start == nil {
		return status.Error(codes.InvalidArgument, "first voice message must start a session")
	}
	config := realtimevoice.SessionConfig{
		SessionID:       fmt.Sprintf("voice-%d", time.Now().UnixNano()),
		ChatID:          start.GetChatId(),
		WorkspaceRoot:   start.GetWorkspaceRoot(),
		PermissionMode:  start.GetPermissionMode(),
		TurnMode:        start.GetTurnMode(),
		TurnEconomyMode: start.GetTurnEconomyMode(),
		AudioFormat: realtimevoice.AudioFormat{
			Encoding:     realtimevoice.AudioEncoding(start.GetAudioFormat().GetEncoding()),
			SampleRateHz: int(start.GetAudioFormat().GetSampleRateHz()),
			Channels:     int(start.GetAudioFormat().GetChannels()),
		},
	}
	if config.AudioFormat.Encoding == "" {
		config.AudioFormat = realtimevoice.DefaultAudioFormat()
	}
	session := realtimevoice.NewSession(config, realtimevoice.NewFakeEngine(), noopVoiceTurnRunner{})
	if err := session.Start(ctx); err != nil {
		return status.Error(codes.Internal, err.Error())
	}
	done := make(chan error, 1)
	go func() {
		for event := range session.Events() {
			if err := stream.Send(voiceEventToProto(event)); err != nil {
				done <- err
				return
			}
		}
	}()
	for {
		select {
		case err := <-done:
			return err
		default:
		}
		msg, err := stream.Recv()
		if err != nil {
			_ = session.Stop(context.Background())
			return nil
		}
		switch kind := msg.GetKind().(type) {
		case *uiv1.VoiceClientMessage_AudioFrame:
			_ = session.AcceptAudio(ctx, voiceAudioFrameFromProto(kind.AudioFrame))
		case *uiv1.VoiceClientMessage_Interrupt:
			if kind.Interrupt {
				_ = session.Interrupt(ctx)
			}
		case *uiv1.VoiceClientMessage_StopSession:
			if kind.StopSession {
				return session.Stop(ctx)
			}
		case *uiv1.VoiceClientMessage_CancelSession:
			if kind.CancelSession {
				_ = session.Interrupt(ctx)
				return session.Stop(ctx)
			}
		}
	}
}

type noopVoiceTurnRunner struct{}

func (noopVoiceTurnRunner) RunVoiceTurn(ctx context.Context, input string, config realtimevoice.SessionConfig, emit func(realtimevoice.RuntimeTurnEvent)) error {
	_, _ = ctx, config
	emit(realtimevoice.RuntimeTurnEvent{Seq: 1, Type: "assistant_delta", Text: "Heard: " + input + "."})
	return nil
}

func (noopVoiceTurnRunner) StopVoiceTurn(ctx context.Context, config realtimevoice.SessionConfig) error {
	_, _ = ctx, config
	return nil
}

func voiceAudioFrameFromProto(frame *uiv1.VoiceAudioFrame) realtimevoice.AudioFrame {
	return realtimevoice.AudioFrame{Sequence: frame.GetSequence(), Timestamp: time.UnixMilli(frame.GetTimestampUnixMillis()), Format: realtimevoice.AudioFormat{Encoding: realtimevoice.AudioEncoding(frame.GetAudioFormat().GetEncoding()), SampleRateHz: int(frame.GetAudioFormat().GetSampleRateHz()), Channels: int(frame.GetAudioFormat().GetChannels())}, Data: frame.GetData()}
}

func voiceEventToProto(event realtimevoice.Event) *uiv1.VoiceServerEvent {
	out := &uiv1.VoiceServerEvent{Seq: event.Sequence}
	switch event.Type {
	case realtimevoice.EventSessionStarted:
		out.Kind = &uiv1.VoiceServerEvent_SessionStarted{SessionStarted: &uiv1.VoiceSessionStarted{VoiceSessionId: event.SessionID}}
	case realtimevoice.EventSessionStateChanged:
		out.Kind = &uiv1.VoiceServerEvent_SessionStateChanged{SessionStateChanged: &uiv1.VoiceSessionStateChanged{State: string(event.State)}}
	case realtimevoice.EventPartialTranscript:
		out.Kind = &uiv1.VoiceServerEvent_PartialTranscript{PartialTranscript: &uiv1.VoiceTranscript{Text: event.Text, Sequence: event.Sequence}}
	case realtimevoice.EventCommittedTranscript:
		out.Kind = &uiv1.VoiceServerEvent_CommittedTranscript{CommittedTranscript: &uiv1.VoiceTranscript{Text: event.Text, Sequence: event.Sequence}}
	case realtimevoice.EventAssistantSentence:
		out.Kind = &uiv1.VoiceServerEvent_AssistantSentence{AssistantSentence: &uiv1.VoiceAssistantSentence{Text: event.Text, Sequence: event.Sequence}}
	case realtimevoice.EventTTSAudio:
		out.Kind = &uiv1.VoiceServerEvent_TtsAudio{TtsAudio: &uiv1.VoiceTTSAudio{Text: event.Text, Sequence: event.Sequence, MimeType: event.MimeType, Data: event.Audio}}
	case realtimevoice.EventAssistantAudioCancelled:
		out.Kind = &uiv1.VoiceServerEvent_AssistantAudioCancelled{AssistantAudioCancelled: true}
	case realtimevoice.EventSessionError:
		out.Kind = &uiv1.VoiceServerEvent_SessionError{SessionError: &uiv1.VoiceSessionError{Message: event.Error}}
	case realtimevoice.EventSessionStopped:
		out.Kind = &uiv1.VoiceServerEvent_SessionStopped{SessionStopped: true}
	default:
		out.Kind = &uiv1.VoiceServerEvent_SessionStateChanged{SessionStateChanged: &uiv1.VoiceSessionStateChanged{State: string(event.State)}}
	}
	return out
}
```

- [ ] **Step 5: Run gRPC voice test**

Run:

```bash
go test ./go/internal/webui -run TestGRPCVoiceServiceStartsAndStopsSession -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add go/internal/webui/grpc_services.go go/internal/webui/grpc_voice.go go/internal/webui/grpc_voice_test.go
git commit -m "feat: expose realtime voice grpc stream"
```

---

### Task 7: Add Flutter Realtime Voice Models And Client Interface

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/data/realtime_voice_models.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/data/realtime_voice_client.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Test: `clients/flutter/tastecode_ui/test/realtime_voice_models_test.dart`

- [ ] **Step 1: Write failing Flutter model tests**

Create `clients/flutter/tastecode_ui/test/realtime_voice_models_test.dart`:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/tastecode_ui.dart';

void main() {
  test('RealtimeVoiceState parses stable runtime values', () {
    expect(realtimeVoiceStateFromString('listening'), RealtimeVoiceState.listening);
    expect(realtimeVoiceStateFromString('assistant_speaking'), RealtimeVoiceState.assistantSpeaking);
    expect(realtimeVoiceStateFromString('unknown'), RealtimeVoiceState.error);
  });

  test('RealtimeVoiceEvent constructors preserve transcript and audio', () {
    final partial = RealtimeVoiceEvent.partialTranscript('hel', sequence: 1);
    expect(partial.type, RealtimeVoiceEventType.partialTranscript);
    expect(partial.text, 'hel');
    expect(partial.sequence, 1);

    final audio = RealtimeVoiceEvent.ttsAudio('Hello.', sequence: 2, mimeType: 'audio/wav', bytes: [1, 2]);
    expect(audio.type, RealtimeVoiceEventType.ttsAudio);
    expect(audio.bytes, [1, 2]);
  });
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/realtime_voice_models_test.dart
```

Expected: FAIL because model classes do not exist.

- [ ] **Step 3: Implement Dart models**

Create `clients/flutter/tastecode_ui/lib/src/data/realtime_voice_models.dart`:

```dart
enum RealtimeVoiceState {
  idle,
  listening,
  userSpeaking,
  committingUserTurn,
  assistantThinking,
  assistantSpeaking,
  interrupted,
  stopping,
  error,
}

RealtimeVoiceState realtimeVoiceStateFromString(String value) {
  switch (value.trim()) {
    case 'idle':
      return RealtimeVoiceState.idle;
    case 'listening':
      return RealtimeVoiceState.listening;
    case 'user_speaking':
      return RealtimeVoiceState.userSpeaking;
    case 'committing_user_turn':
      return RealtimeVoiceState.committingUserTurn;
    case 'assistant_thinking':
      return RealtimeVoiceState.assistantThinking;
    case 'assistant_speaking':
      return RealtimeVoiceState.assistantSpeaking;
    case 'interrupted':
      return RealtimeVoiceState.interrupted;
    case 'stopping':
      return RealtimeVoiceState.stopping;
    case 'error':
    default:
      return RealtimeVoiceState.error;
  }
}

enum RealtimeVoiceEventType {
  sessionStarted,
  stateChanged,
  partialTranscript,
  committedTranscript,
  turnEvent,
  assistantSentence,
  ttsAudio,
  assistantAudioCancelled,
  error,
  stopped,
}

class RealtimeVoiceAudioFormat {
  const RealtimeVoiceAudioFormat({
    this.encoding = 'pcm16',
    this.sampleRateHz = 16000,
    this.channels = 1,
  });

  final String encoding;
  final int sampleRateHz;
  final int channels;
}

class RealtimeVoiceSessionConfig {
  const RealtimeVoiceSessionConfig({
    required this.chatId,
    required this.workspaceRoot,
    this.permissionMode = '',
    this.turnMode = '',
    this.turnEconomyMode = '',
    this.audioFormat = const RealtimeVoiceAudioFormat(),
  });

  final String chatId;
  final String workspaceRoot;
  final String permissionMode;
  final String turnMode;
  final String turnEconomyMode;
  final RealtimeVoiceAudioFormat audioFormat;
}

class RealtimeVoiceEvent {
  const RealtimeVoiceEvent({
    required this.type,
    this.state = RealtimeVoiceState.idle,
    this.sessionId = '',
    this.text = '',
    this.sequence = 0,
    this.mimeType = '',
    this.bytes = const [],
    this.error = '',
  });

  factory RealtimeVoiceEvent.partialTranscript(String text, {int sequence = 0}) {
    return RealtimeVoiceEvent(type: RealtimeVoiceEventType.partialTranscript, text: text, sequence: sequence);
  }

  factory RealtimeVoiceEvent.ttsAudio(String text, {int sequence = 0, String mimeType = 'audio/wav', List<int> bytes = const []}) {
    return RealtimeVoiceEvent(type: RealtimeVoiceEventType.ttsAudio, text: text, sequence: sequence, mimeType: mimeType, bytes: bytes);
  }

  final RealtimeVoiceEventType type;
  final RealtimeVoiceState state;
  final String sessionId;
  final String text;
  final int sequence;
  final String mimeType;
  final List<int> bytes;
  final String error;
}

abstract interface class RealtimeVoiceSession {
  Stream<RealtimeVoiceEvent> get events;
  Future<void> sendAudioFrame(List<int> bytes, {required int sequence});
  Future<void> interrupt();
  Future<void> stop();
  Future<void> cancel();
}

abstract interface class RealtimeVoiceClient {
  Future<RealtimeVoiceSession> startSession(RealtimeVoiceSessionConfig config);
}
```

- [ ] **Step 4: Export models**

Modify `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart` to add:

```dart
export 'data/realtime_voice_models.dart';
```

- [ ] **Step 5: Run model test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/realtime_voice_models_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add clients/flutter/tastecode_ui/lib/src/data/realtime_voice_models.dart clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart clients/flutter/tastecode_ui/test/realtime_voice_models_test.dart
git commit -m "feat: add realtime voice flutter models"
```

---

### Task 8: Add Flutter gRPC Realtime Voice Client Wrapper

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/data/realtime_voice_client.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`
- Test: `clients/flutter/tastecode_ui/test/realtime_voice_client_test.dart`

- [ ] **Step 1: Write failing client mapping test**

Create `clients/flutter/tastecode_ui/test/realtime_voice_client_test.dart`:

```dart
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/data/realtime_voice_client.dart';
import 'package:tastecode_ui/tastecode_ui.dart';

void main() {
  test('voice event maps grpc-like state and transcript payloads', () {
    final state = mapVoiceStateChangedForTest('assistant_speaking');
    expect(state.type, RealtimeVoiceEventType.stateChanged);
    expect(state.state, RealtimeVoiceState.assistantSpeaking);

    final transcript = mapVoiceTranscriptForTest('hello', 4, committed: false);
    expect(transcript.type, RealtimeVoiceEventType.partialTranscript);
    expect(transcript.text, 'hello');
    expect(transcript.sequence, 4);
  });
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/realtime_voice_client_test.dart
```

Expected: FAIL because client file/functions do not exist.

- [ ] **Step 3: Implement client mapping helpers and gRPC wrapper skeleton**

Create `clients/flutter/tastecode_ui/lib/src/data/realtime_voice_client.dart`:

```dart
import 'dart:async';
import 'package:grpc/grpc.dart' as grpc;

import '../generated/proto/tastecode/ui/v1/voice.pb.dart' as voicepb;
import '../generated/proto/tastecode/ui/v1/voice.pbgrpc.dart' as voicegrpc;
import 'realtime_voice_models.dart';

RealtimeVoiceEvent mapVoiceStateChangedForTest(String state) {
  return RealtimeVoiceEvent(
    type: RealtimeVoiceEventType.stateChanged,
    state: realtimeVoiceStateFromString(state),
  );
}

RealtimeVoiceEvent mapVoiceTranscriptForTest(String text, int sequence, {required bool committed}) {
  return RealtimeVoiceEvent(
    type: committed ? RealtimeVoiceEventType.committedTranscript : RealtimeVoiceEventType.partialTranscript,
    text: text,
    sequence: sequence,
  );
}

class GrpcRealtimeVoiceClient implements RealtimeVoiceClient {
  GrpcRealtimeVoiceClient(this._client);

  final voicegrpc.VoiceServiceClient _client;

  @override
  Future<RealtimeVoiceSession> startSession(RealtimeVoiceSessionConfig config) async {
    final controller = StreamController<voicepb.VoiceClientMessage>();
    controller.add(voicepb.VoiceClientMessage(
      startSession: voicepb.StartVoiceSession(
        chatId: config.chatId,
        workspaceRoot: config.workspaceRoot,
        permissionMode: config.permissionMode,
        turnMode: config.turnMode,
        turnEconomyMode: config.turnEconomyMode,
        audioFormat: voicepb.VoiceAudioFormat(
          encoding: config.audioFormat.encoding,
          sampleRateHz: config.audioFormat.sampleRateHz,
          channels: config.audioFormat.channels,
        ),
      ),
    ));
    final response = _client.streamVoice(controller.stream);
    return _GrpcRealtimeVoiceSession(controller, response.map(_mapServerEvent));
  }
}

class _GrpcRealtimeVoiceSession implements RealtimeVoiceSession {
  _GrpcRealtimeVoiceSession(this._sink, this.events);

  final StreamController<voicepb.VoiceClientMessage> _sink;
  @override
  final Stream<RealtimeVoiceEvent> events;

  @override
  Future<void> sendAudioFrame(List<int> bytes, {required int sequence}) async {
    _sink.add(voicepb.VoiceClientMessage(
      audioFrame: voicepb.VoiceAudioFrame(sequence: sequence, data: bytes),
    ));
  }

  @override
  Future<void> interrupt() async {
    _sink.add(voicepb.VoiceClientMessage(interrupt: true));
  }

  @override
  Future<void> stop() async {
    _sink.add(voicepb.VoiceClientMessage(stopSession: true));
    await _sink.close();
  }

  @override
  Future<void> cancel() async {
    _sink.add(voicepb.VoiceClientMessage(cancelSession: true));
    await _sink.close();
  }
}

RealtimeVoiceEvent _mapServerEvent(voicepb.VoiceServerEvent event) {
  if (event.hasSessionStarted()) {
    return RealtimeVoiceEvent(type: RealtimeVoiceEventType.sessionStarted, sessionId: event.sessionStarted.voiceSessionId);
  }
  if (event.hasSessionStateChanged()) {
    return mapVoiceStateChangedForTest(event.sessionStateChanged.state);
  }
  if (event.hasPartialTranscript()) {
    return mapVoiceTranscriptForTest(event.partialTranscript.text, event.partialTranscript.sequence.toInt(), committed: false);
  }
  if (event.hasCommittedTranscript()) {
    return mapVoiceTranscriptForTest(event.committedTranscript.text, event.committedTranscript.sequence.toInt(), committed: true);
  }
  if (event.hasAssistantSentence()) {
    return RealtimeVoiceEvent(type: RealtimeVoiceEventType.assistantSentence, text: event.assistantSentence.text, sequence: event.assistantSentence.sequence.toInt());
  }
  if (event.hasTtsAudio()) {
    return RealtimeVoiceEvent.ttsAudio(event.ttsAudio.text, sequence: event.ttsAudio.sequence.toInt(), mimeType: event.ttsAudio.mimeType, bytes: event.ttsAudio.data);
  }
  if (event.hasAssistantAudioCancelled()) {
    return const RealtimeVoiceEvent(type: RealtimeVoiceEventType.assistantAudioCancelled);
  }
  if (event.hasSessionError()) {
    return RealtimeVoiceEvent(type: RealtimeVoiceEventType.error, error: event.sessionError.message);
  }
  if (event.hasSessionStopped()) {
    return const RealtimeVoiceEvent(type: RealtimeVoiceEventType.stopped);
  }
  return const RealtimeVoiceEvent(type: RealtimeVoiceEventType.error, error: 'Unknown realtime voice event');
}
```

- [ ] **Step 4: Wire client into runtime API factory**

Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`:

1. Import generated/client model file if this file is not part of the main library.
2. Add a factory:

```dart
RealtimeVoiceClient runtimeRealtimeVoiceClientFor(
  TasteCodeApi api, {
  RuntimeApiTransport? transport,
  String grpcEndpoint = '',
}) {
  final resolvedTransport = transport ?? runtimeApiTransportFromEnvironment();
  if (resolvedTransport == RuntimeApiTransport.grpc) {
    final grpcApi = TasteCodeGrpcApi(
      endpoint: grpcEndpoint.trim().isEmpty
          ? runtimeGrpcEndpointFromEnvironment(httpBaseUrl: api.baseUrl)
          : grpcEndpoint.trim(),
      pairingToken: api.pairingToken,
      runtimeAuthToken: api.runtimeAuthToken,
    );
    return grpcApi.realtimeVoiceClient;
  }
  throw UnsupportedError('Realtime voice requires gRPC transport in the first implementation');
}
```

3. In `TasteCodeGrpcApi`, add a field initialized from `_channel`:

```dart
late final voicegrpc.VoiceServiceClient _voiceClient;
```

In constructor:

```dart
_voiceClient = voicegrpc.VoiceServiceClient(_channel);
```

Add getter:

```dart
RealtimeVoiceClient get realtimeVoiceClient => GrpcRealtimeVoiceClient(_voiceClient);
```

- [ ] **Step 5: Run Flutter client tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/realtime_voice_models_test.dart test/realtime_voice_client_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add clients/flutter/tastecode_ui/lib/src/data/realtime_voice_client.dart clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart clients/flutter/tastecode_ui/test/realtime_voice_client_test.dart
git commit -m "feat: add flutter realtime voice client"
```

---

### Task 9: Integrate Realtime Voice State Into Composer Without Removing Fallback

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_projects_attachments.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer_input.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart` or create `clients/flutter/tastecode_ui/test/realtime_voice_composer_test.dart`

- [ ] **Step 1: Add failing widget test for partial transcript display**

Create `clients/flutter/tastecode_ui/test/realtime_voice_composer_test.dart`:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/tastecode_ui.dart';

void main() {
  testWidgets('composer shows realtime voice partial transcript as status', (tester) async {
    final controller = TextEditingController();
    final focusNode = FocusNode();
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: _ComposerTextInput(
          controller: controller,
          focusNode: focusNode,
          mobileLayout: false,
          uiMode: TasteCodeUIMode.chat,
          voiceComposerStatus: 'Listening: hel',
          voiceRecording: true,
          voiceTranscribing: false,
          onPasteImage: () async {},
          onSubmit: () {},
        ),
      ),
    ));
    expect(find.text('Listening: hel'), findsOneWidget);
    expect(controller.text, isEmpty);
  });
}
```

If `_ComposerTextInput` is private and inaccessible from tests, move this test into an existing library-level widget test pattern used by current composer tests, or test through the public composer widget that already constructs `_ComposerTextInput`.

- [ ] **Step 2: Run the widget test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/realtime_voice_composer_test.dart
```

Expected: PASS if current status rendering is sufficient; otherwise FAIL and continue.

- [ ] **Step 3: Add realtime voice state fields**

In `_TasteCodeHomeState` in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`, add fields near existing voice fields:

```dart
RealtimeVoiceClient? _realtimeVoiceClient;
RealtimeVoiceSession? _realtimeVoiceSession;
StreamSubscription<RealtimeVoiceEvent>? _realtimeVoiceSubscription;
RealtimeVoiceState _realtimeVoiceState = RealtimeVoiceState.idle;
String _realtimeVoicePartialTranscript = '';
int _realtimeVoiceAudioSequence = 0;
bool _realtimeVoiceEnabled = false;
```

In `initState`, initialize:

```dart
_realtimeVoiceEnabled = const bool.fromEnvironment('TASTECODE_REALTIME_VOICE_ENABLED');
if (_realtimeVoiceEnabled) {
  try {
    _realtimeVoiceClient = runtimeRealtimeVoiceClientFor(_api);
  } catch (_) {
    _realtimeVoiceClient = null;
  }
}
```

In `dispose`, add:

```dart
unawaited(_realtimeVoiceSubscription?.cancel());
unawaited(_realtimeVoiceSession?.cancel());
```

- [ ] **Step 4: Route mic toggle to realtime when enabled**

In `_toggleVoiceRecording()` in `taste_code_home_projects_attachments.dart`, add at the top after the mounted/transcribing guard:

```dart
if (_realtimeVoiceEnabled && _realtimeVoiceClient != null) {
  await _toggleRealtimeVoiceSession();
  return;
}
```

Add methods in the same extension:

```dart
Future<void> _toggleRealtimeVoiceSession() async {
  if (_realtimeVoiceSession != null) {
    await _stopRealtimeVoiceSession();
    return;
  }
  await _startRealtimeVoiceSession();
}

Future<void> _startRealtimeVoiceSession() async {
  final client = _realtimeVoiceClient;
  if (client == null) {
    _setHomeState(() {
      _status = 'realtime voice unavailable';
      _voiceComposerStatus = 'Local realtime voice is unavailable; using recording mode.';
    });
    return;
  }
  final session = await client.startSession(RealtimeVoiceSessionConfig(
    chatId: _activeChatId,
    workspaceRoot: _workspacePath,
    permissionMode: _permissionMode.name,
    turnMode: _uiMode.name,
    turnEconomyMode: _turnEconomyMode,
  ));
  _realtimeVoiceSession = session;
  _realtimeVoiceSubscription = session.events.listen(_handleRealtimeVoiceEvent);
  _setHomeState(() {
    _voiceRecording = true;
    _realtimeVoiceState = RealtimeVoiceState.listening;
    _voiceComposerStatus = 'Live voice listening…';
    _status = 'live voice listening';
  });
}

Future<void> _stopRealtimeVoiceSession() async {
  final session = _realtimeVoiceSession;
  _realtimeVoiceSession = null;
  await _realtimeVoiceSubscription?.cancel();
  _realtimeVoiceSubscription = null;
  if (session != null) {
    await session.stop();
  }
  _setHomeState(() {
    _voiceRecording = false;
    _realtimeVoiceState = RealtimeVoiceState.idle;
    _realtimeVoicePartialTranscript = '';
    _clearVoiceComposerStatus();
    _status = 'live voice stopped';
  });
}
```

Adjust field names (`_activeChatId`, `_permissionMode`, `_turnEconomyMode`) to the exact existing names in `taste_code_home.dart`; if a field does not exist, use the same values currently passed to `_queueInputForActiveChat` or `_turnApi.streamTurn`.

- [ ] **Step 5: Handle realtime voice events**

Add:

```dart
void _handleRealtimeVoiceEvent(RealtimeVoiceEvent event) {
  if (!mounted) {
    return;
  }
  switch (event.type) {
    case RealtimeVoiceEventType.stateChanged:
      _setHomeState(() {
        _realtimeVoiceState = event.state;
        _voiceComposerStatus = _statusForRealtimeVoiceState(event.state);
      });
      break;
    case RealtimeVoiceEventType.partialTranscript:
      _setHomeState(() {
        _realtimeVoicePartialTranscript = event.text;
        _voiceComposerStatus = 'Listening: ${event.text}';
      });
      break;
    case RealtimeVoiceEventType.committedTranscript:
      _setHomeState(() {
        _realtimeVoicePartialTranscript = '';
        _voiceComposerStatus = 'Sending: ${event.text}';
      });
      break;
    case RealtimeVoiceEventType.ttsAudio:
      unawaited(playSynthesizedWavBytes(_turnSummaryAudioPlayer, Uint8List.fromList(event.bytes)));
      break;
    case RealtimeVoiceEventType.assistantAudioCancelled:
      unawaited(_turnSummaryAudioPlayer.stop());
      _setHomeState(() {
        _voiceComposerStatus = 'Canceling response…';
      });
      break;
    case RealtimeVoiceEventType.error:
      _setHomeState(() {
        _voiceRecording = false;
        _voiceComposerStatus = event.error;
        _status = 'realtime voice error';
      });
      break;
    case RealtimeVoiceEventType.stopped:
      _setHomeState(() {
        _voiceRecording = false;
        _realtimeVoiceState = RealtimeVoiceState.idle;
        _clearVoiceComposerStatus();
      });
      break;
    case RealtimeVoiceEventType.sessionStarted:
    case RealtimeVoiceEventType.turnEvent:
    case RealtimeVoiceEventType.assistantSentence:
      break;
  }
}

String _statusForRealtimeVoiceState(RealtimeVoiceState state) {
  switch (state) {
    case RealtimeVoiceState.listening:
      return 'Live voice listening…';
    case RealtimeVoiceState.userSpeaking:
      return 'Listening to you…';
    case RealtimeVoiceState.assistantThinking:
      return 'Assistant thinking…';
    case RealtimeVoiceState.assistantSpeaking:
      return 'Assistant speaking…';
    case RealtimeVoiceState.interrupted:
      return 'Canceling response…';
    case RealtimeVoiceState.stopping:
      return 'Stopping live voice…';
    case RealtimeVoiceState.idle:
    case RealtimeVoiceState.committingUserTurn:
    case RealtimeVoiceState.error:
      return '';
  }
}
```

- [ ] **Step 6: Run Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/realtime_voice_models_test.dart test/realtime_voice_client_test.dart test/realtime_voice_composer_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_projects_attachments.dart clients/flutter/tastecode_ui/lib/src/components/composer_input.dart clients/flutter/tastecode_ui/test/realtime_voice_composer_test.dart
git commit -m "feat: integrate realtime voice composer state"
```

---

### Task 10: Connect Voice Turns To Existing Runtime Turn Streaming

**Files:**
- Modify: `go/internal/webui/grpc_voice.go`
- Modify: `go/internal/webui/grpc_voice_test.go`
- Possibly modify: `go/internal/webui/server.go` if existing submit/stop functions need wrappers.

- [ ] **Step 1: Add failing test for committed transcript creating turn event**

Extend `go/internal/webui/grpc_voice_test.go` with a new test that configures fake engine access. If direct engine injection is not available yet, first add a `Config.RealtimeVoiceEngineFactory` field and use it here.

```go
func TestGRPCVoiceServiceCommittedTranscriptProducesTurnEvent(t *testing.T) {
	workspace := t.TempDir()
	// Use Config.Submit callback to return a deterministic assistant delta.
	server := newServer(Config{
		Submit: func(ctx context.Context, req SubmitRequest, emit func(StreamEvent)) error {
			emit(StreamEvent{Type: "assistant_delta", Text: "Running tests."})
			return nil
		},
		CWD: workspace,
	})
	_ = server
	// Complete this test by using the same bufconn setup from TestGRPCVoiceServiceStartsAndStopsSession,
	// sending start_session and an audio_frame, and asserting a turn_event arrives after the fake engine commit.
}
```

Replace the comment in the test with actual setup copied from `TestGRPCVoiceServiceStartsAndStopsSession`, then assert:

```go
if got.GetTurnEvent().GetEvent().GetText() == "" {
	t.Fatalf("turn event = %+v, want assistant text", got)
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run:

```bash
go test ./go/internal/webui -run TestGRPCVoiceServiceCommittedTranscriptProducesTurnEvent -count=1
```

Expected: FAIL because the service uses `noopVoiceTurnRunner` instead of the existing turn stream.

- [ ] **Step 3: Replace noop runner with webui-backed runner**

In `go/internal/webui/grpc_voice.go`, replace `noopVoiceTurnRunner` usage with:

```go
runner := webuiVoiceTurnRunner{server: s.server}
session := realtimevoice.NewSession(config, realtimevoice.NewFakeEngine(), runner)
```

Add:

```go
type webuiVoiceTurnRunner struct {
	server *Server
}

func (r webuiVoiceTurnRunner) RunVoiceTurn(ctx context.Context, input string, config realtimevoice.SessionConfig, emit func(realtimevoice.RuntimeTurnEvent)) error {
	return r.server.submitVoiceTurn(ctx, input, config, emit)
}

func (r webuiVoiceTurnRunner) StopVoiceTurn(ctx context.Context, config realtimevoice.SessionConfig) error {
	return r.server.stopVoiceTurn(ctx, config)
}
```

In the same file or a focused helper file, add wrappers that call existing submit/stop paths. The exact body must follow current `SubmitTurn` implementation in `grpc_services.go`; map each existing streamed event into `realtimevoice.RuntimeTurnEvent`:

```go
func (s *Server) submitVoiceTurn(ctx context.Context, input string, config realtimevoice.SessionConfig, emit func(realtimevoice.RuntimeTurnEvent)) error {
	return s.submitTurnFromRuntime(ctx, submitTurnRequest{
		Input:           input,
		ChatID:          config.ChatID,
		WorkspaceRoot:   config.WorkspaceRoot,
		TurnMode:        config.TurnMode,
		TurnEconomyMode: config.TurnEconomyMode,
	}, func(event submitTurnEvent) {
		emit(realtimevoice.RuntimeTurnEvent{Seq: event.Seq, Type: event.Type, Text: event.Text, Status: event.Status, JSON: event.ResultJSON})
	})
}
```

If `submitTurnFromRuntime`, `submitTurnRequest`, or `submitTurnEvent` names differ, extract the shared logic from existing `SubmitTurn` into these names first, then update `SubmitTurn` to call the helper. Keep the helper covered by existing `SubmitTurn` tests and the new voice test.

- [ ] **Step 4: Run webui gRPC tests**

Run:

```bash
go test ./go/internal/webui -run 'TestGRPCVoiceService|TestGRPCTurnService' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add go/internal/webui/grpc_voice.go go/internal/webui/grpc_voice_test.go go/internal/webui/grpc_services.go go/internal/webui/server.go
git commit -m "feat: route realtime voice through conversation turns"
```

---

### Task 11: Add Apple Silicon Engine Adapter Seam And Health Gate

**Files:**
- Create: `go/internal/realtimevoice/apple_engine.go`
- Create: `go/internal/realtimevoice/engine_factory.go`
- Create: `go/internal/realtimevoice/engine_factory_test.go`
- Modify: `go/internal/webui/grpc_voice.go`

- [ ] **Step 1: Write engine factory tests**

Create `go/internal/realtimevoice/engine_factory_test.go`:

```go
package realtimevoice

import "testing"

func TestEngineFactoryUsesFakeWhenExperimentalEngineUnavailable(t *testing.T) {
	factory := EngineFactory{UseFake: true}
	engine, status := factory.NewEngine()
	if engine == nil {
		t.Fatal("engine is nil")
	}
	if !status.Available || status.Engine != "fake" {
		t.Fatalf("status = %+v, want available fake", status)
	}
}

func TestEngineFactoryReportsAppleSiliconUnavailableWithoutRuntime(t *testing.T) {
	factory := EngineFactory{PreferAppleSilicon: true}
	_, status := factory.NewEngine()
	if status.Engine != "apple_silicon_mlx" {
		t.Fatalf("engine = %q, want apple_silicon_mlx", status.Engine)
	}
	if status.Available {
		t.Fatalf("status available = true, want false until local runtime adapter is configured")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
go test ./go/internal/realtimevoice -run TestEngineFactory -count=1
```

Expected: FAIL because `EngineFactory` does not exist.

- [ ] **Step 3: Implement factory and Apple adapter seam**

Create `go/internal/realtimevoice/engine_factory.go`:

```go
package realtimevoice

type EngineStatus struct {
	Engine    string
	Available bool
	Detail    string
}

type EngineFactory struct {
	UseFake             bool
	PreferAppleSilicon  bool
	AppleRuntimeCommand string
}

func (f EngineFactory) NewEngine() (RealtimeVoiceEngine, EngineStatus) {
	if f.UseFake {
		return NewFakeEngine(), EngineStatus{Engine: "fake", Available: true, Detail: "fake realtime voice engine"}
	}
	if f.PreferAppleSilicon {
		engine := NewAppleSiliconEngine(f.AppleRuntimeCommand)
		return engine, engine.Status()
	}
	return NewFakeEngine(), EngineStatus{Engine: "fake", Available: true, Detail: "fallback fake realtime voice engine"}
}
```

Create `go/internal/realtimevoice/apple_engine.go`:

```go
package realtimevoice

import (
	"context"
	"fmt"
)

type AppleSiliconEngine struct {
	command string
	events  chan EngineEvent
}

func NewAppleSiliconEngine(command string) *AppleSiliconEngine {
	return &AppleSiliconEngine{command: command, events: make(chan EngineEvent, 64)}
}

func (e *AppleSiliconEngine) Status() EngineStatus {
	if e.command == "" {
		return EngineStatus{Engine: "apple_silicon_mlx", Available: false, Detail: "Apple Silicon realtime voice runtime command is not configured"}
	}
	return EngineStatus{Engine: "apple_silicon_mlx", Available: true, Detail: "Apple Silicon realtime voice runtime command configured"}
}

func (e *AppleSiliconEngine) Start(ctx context.Context, config SessionConfig) error {
	_, _ = ctx, config
	if !e.Status().Available {
		return fmt.Errorf(e.Status().Detail)
	}
	return nil
}

func (e *AppleSiliconEngine) AcceptAudio(ctx context.Context, frame AudioFrame) error {
	_, _ = ctx, frame
	return nil
}

func (e *AppleSiliconEngine) Events() <-chan EngineEvent { return e.events }

func (e *AppleSiliconEngine) Synthesize(ctx context.Context, req TTSRequest) (TTSAudio, error) {
	_, _ = ctx
	return TTSAudio{}, fmt.Errorf("Apple Silicon TTS adapter is not connected")
}

func (e *AppleSiliconEngine) Stop(ctx context.Context) error {
	_ = ctx
	return nil
}
```

- [ ] **Step 4: Use factory in gRPC service**

In `go/internal/webui/grpc_voice.go`, replace `realtimevoice.NewFakeEngine()` with a server factory. Start with fake enabled unless an env var enables Apple runtime:

```go
factory := realtimevoice.EngineFactory{UseFake: !envBool("TASTECODE_REALTIME_VOICE_APPLE"), PreferAppleSilicon: envBool("TASTECODE_REALTIME_VOICE_APPLE"), AppleRuntimeCommand: strings.TrimSpace(os.Getenv("TASTECODE_REALTIME_VOICE_COMMAND"))}
engine, engineStatus := factory.NewEngine()
if !engineStatus.Available {
	return status.Error(codes.FailedPrecondition, engineStatus.Detail)
}
session := realtimevoice.NewSession(config, engine, webuiVoiceTurnRunner{server: s.server})
```

Add imports `os` and `strings` if needed.

- [ ] **Step 5: Run tests**

Run:

```bash
go test ./go/internal/realtimevoice ./go/internal/webui -run 'TestEngineFactory|TestGRPCVoiceService' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add go/internal/realtimevoice/apple_engine.go go/internal/realtimevoice/engine_factory.go go/internal/realtimevoice/engine_factory_test.go go/internal/webui/grpc_voice.go
git commit -m "feat: add realtime voice engine factory"
```

---

### Task 12: End-To-End Verification And Documentation

**Files:**
- Modify: `docs/AutoByTaste/specs/2026-06-12-realtime-voice-agent-design.md` only if implementation reveals a design correction.
- Create or modify: `docs/AutoByTaste/plans/2026-06-12-realtime-voice-agent.md` with final verification notes if this plan changes during execution.
- Modify: `README.md` or `clients/flutter/tastecode_ui/README.md` if feature flag usage should be visible to developers.

- [ ] **Step 1: Run focused Go tests**

Run:

```bash
go test ./go/internal/realtimevoice ./go/internal/webui -count=1
```

Expected: PASS.

- [ ] **Step 2: Run focused Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/realtime_voice_models_test.dart test/realtime_voice_client_test.dart test/realtime_voice_composer_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run generated protocol compile checks**

Run:

```bash
go test ./go/internal/grpcui/uiv1 -count=1
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && dart analyze lib/src/data/realtime_voice_models.dart lib/src/data/realtime_voice_client.dart
```

Expected: Go package passes or has no tests; Dart analyzer reports no issues for the new files.

- [ ] **Step 4: Manual fake-engine smoke test**

Run the runtime with fake realtime voice enabled:

```bash
TASTECODE_REALTIME_VOICE_ENABLED=1 TASTECODE_API_TRANSPORT=grpc go run ./go/cmd/tastecode --cwd /Users/dev/autobytaste/taste-code
```

In another terminal run Flutter desktop:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter run -d macos --dart-define=TASTECODE_REALTIME_VOICE_ENABLED=true --dart-define=TASTECODE_API_TRANSPORT=grpc
```

Expected: app launches, mic enters live voice state, fake engine/service can start and stop without crashing. If fake engine does not emit audio from real mic frames yet, verify no regressions and fallback recording still works.

- [ ] **Step 5: Document feature flag and fallback**

Add to `clients/flutter/tastecode_ui/README.md`:

```markdown
### Experimental realtime voice

Realtime voice is gated behind `TASTECODE_REALTIME_VOICE_ENABLED=true` and currently requires gRPC transport. The first implementation uses a fake/dev engine unless the local Apple Silicon voice runtime is configured with `TASTECODE_REALTIME_VOICE_APPLE=1` and `TASTECODE_REALTIME_VOICE_COMMAND`. If realtime voice is unavailable, the existing short-recording voice flow remains the fallback.
```

- [ ] **Step 6: Run README/docs diff check**

Run:

```bash
git diff -- clients/flutter/tastecode_ui/README.md docs/AutoByTaste/plans/2026-06-12-realtime-voice-agent.md | sed -n '1,220p'
```

Expected: diff only contains realtime voice documentation/plan updates.

- [ ] **Step 7: Final commit**

```bash
git add clients/flutter/tastecode_ui/README.md docs/AutoByTaste/plans/2026-06-12-realtime-voice-agent.md
git commit -m "docs: document realtime voice rollout"
```

---

## Self-Review

### Spec Coverage

- Explicit composer-based live voice session: Tasks 7-9.
- Runtime-owned session service: Tasks 1-6 and 10.
- Streaming protocol: Task 5.
- Partial/committed transcript flow: Tasks 2, 3, 6, 8, 9.
- Sentence-level TTS: Task 4.
- Hard-cancel interruption: Tasks 4, 6, 8, 9.
- Full tool use under existing permission mode: Task 10 routes committed speech to the existing turn runtime instead of a separate policy path.
- Apple Silicon first target with cross-platform seam: Task 11.
- Error/fallback/feature flag behavior: Tasks 9, 11, 12.
- Tests and rollout: Every task includes tests; Task 12 covers focused verification and docs.

### Placeholder Scan

This plan intentionally avoids `TBD`, unresolved placeholders, and vague “handle edge cases” instructions. Where existing code names may differ, the plan instructs extraction of a named helper from the current implementation and keeps tests attached to that extraction.

### Type Consistency

- Go core type names use `SessionConfig`, `AudioFrame`, `RealtimeVoiceEngine`, `TurnRunner`, `RuntimeTurnEvent`, and `Event` consistently.
- Protocol names use `VoiceClientMessage`, `VoiceServerEvent`, and `VoiceService.StreamVoice` consistently.
- Flutter names use `RealtimeVoiceClient`, `RealtimeVoiceSession`, `RealtimeVoiceEvent`, and `RealtimeVoiceState` consistently.
