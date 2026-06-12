# Local-First API Runtime Gateway Runtime APIs Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Extend the completed local-first gateway foundation with authenticated project-scoped session, SSE event, file, and tool execution APIs.

**Architecture:** Keep `internal/gateway.Server` as the HTTP boundary and add small gateway-owned adapters for runtime sessions and safe project file access. The first implementation uses an in-process `RuntimeBridge` interface with deterministic tests; later work can swap the bridge to the full `internal/runtime.ConversationRuntime` without changing the REST surface.

**Tech Stack:** Go 1.24, `net/http`, `httptest`, `encoding/json`, existing `internal/gateway` repository/project/auth/audit services, existing runtime `ToolExecutor` interface shape.

---

## Scope check

The prior plan `docs/AutoByTaste/plans/2026-05-08-local-first-api-runtime-gateway.md` is implemented and `go test ./...` passes as of this plan creation. This continuation covers only the next working slice: gateway runtime sessions, one-shot message events, project-bounded file read/write, and project-scoped tool execution. It intentionally does not implement cloud broker sync, remote mobile UI, or full LLM streaming parity.

## File structure

Create or modify these focused files:

- Create `internal/gateway/runtime_bridge.go` — runtime-facing gateway interface, in-memory bridge, event subscription, and tool executor adapter types.
- Create `internal/gateway/runtime_bridge_test.go` — deterministic tests for session creation, message events, tool calls, and event fan-out.
- Modify `internal/gateway/server.go` — route project/session/file/tool endpoints to small handler methods.
- Create `internal/gateway/server_runtime_test.go` — authenticated HTTP tests for session creation, message submission, and SSE events.
- Create `internal/gateway/server_files_test.go` — authenticated HTTP tests for project-bounded file read/write and path escape rejection.
- Create `internal/gateway/server_tools_test.go` — authenticated HTTP tests for project-scoped tool execution and audit records.
- Modify `README.md` — add smoke examples for session, file, and tool APIs after implementation passes.

---

### Task 1: Runtime bridge interface and in-memory implementation

**Files:**
- Create: `internal/gateway/runtime_bridge.go`
- Create: `internal/gateway/runtime_bridge_test.go`

- [ ] **Step 1: Write failing runtime bridge tests**

Create `internal/gateway/runtime_bridge_test.go`:

```go
package gateway

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestMemoryRuntimeBridgeCreatesSessionAndPublishesMessageEvent(t *testing.T) {
	ctx := context.Background()
	bridge := NewMemoryRuntimeBridge(func() time.Time { return time.Unix(1700000000, 0).UTC() })

	session, err := bridge.StartSession(ctx, ProjectID("proj-1"), "hello gateway")
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	if session.ID == "" || session.ProjectID != "proj-1" || session.State != RuntimeSessionReady {
		t.Fatalf("unexpected session: %#v", session)
	}

	events, cancel := bridge.Subscribe(ctx, session.ID)
	defer cancel()
	message, err := bridge.SendMessage(ctx, session.ID, "summarize this project")
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if message.Event != RuntimeEventMessage || message.SessionID != session.ID {
		t.Fatalf("unexpected message event: %#v", message)
	}

	select {
	case got := <-events:
		if got.ID == "" || got.Event != RuntimeEventMessage || got.Payload["text"] != "summarize this project" {
			t.Fatalf("unexpected subscribed event: %#v", got)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for subscribed event")
	}
}

func TestMemoryRuntimeBridgeExecutesInjectedTool(t *testing.T) {
	ctx := context.Background()
	bridge := NewMemoryRuntimeBridge(func() time.Time { return time.Unix(1700000000, 0).UTC() })
	bridge.SetToolExecutor(staticToolExecutor{output: `{"ok":true}`})
	session, err := bridge.StartSession(ctx, ProjectID("proj-1"), "")
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	result, err := bridge.ExecuteTool(ctx, session.ID, "read_file", `{"path":"/tmp/demo"}`)
	if err != nil {
		t.Fatalf("ExecuteTool: %v", err)
	}
	if result.ToolName != "read_file" || result.Output != `{"ok":true}` {
		t.Fatalf("unexpected tool result: %#v", result)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(result.Output), &decoded); err != nil {
		t.Fatalf("tool output should stay JSON: %v", err)
	}
}

type staticToolExecutor struct{ output string }

func (s staticToolExecutor) Execute(context.Context, string, string) (string, error) { return s.output, nil }
```

- [ ] **Step 2: Run tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestMemoryRuntimeBridge' -count=1
```

Expected: FAIL with undefined `NewMemoryRuntimeBridge`, runtime session/event constants, and `RuntimeBridge` methods.

- [ ] **Step 3: Add runtime bridge implementation**

Create `internal/gateway/runtime_bridge.go`:

```go
package gateway

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type RuntimeSessionState string

type RuntimeEventType string

const (
	RuntimeSessionReady RuntimeSessionState = "ready"
	RuntimeSessionClosed RuntimeSessionState = "closed"

	RuntimeEventSessionStarted RuntimeEventType = "session_started"
	RuntimeEventMessage        RuntimeEventType = "message"
	RuntimeEventToolResult     RuntimeEventType = "tool_result"
)

type GatewayToolExecutor interface {
	Execute(ctx context.Context, toolName string, input string) (string, error)
}

type RuntimeSessionView struct {
	ID        SessionID           `json:"id"`
	ProjectID ProjectID           `json:"project_id"`
	State     RuntimeSessionState `json:"state"`
	CreatedAt time.Time           `json:"created_at"`
	UpdatedAt time.Time           `json:"updated_at"`
}

type RuntimeEvent struct {
	ID        string         `json:"id"`
	SessionID SessionID      `json:"session_id"`
	ProjectID ProjectID      `json:"project_id"`
	Event     RuntimeEventType `json:"event"`
	Payload   map[string]any  `json:"payload"`
	CreatedAt time.Time      `json:"created_at"`
}

type ToolExecutionResult struct {
	ID        string    `json:"id"`
	SessionID SessionID `json:"session_id"`
	ToolName  string    `json:"tool_name"`
	Input     string    `json:"input"`
	Output    string    `json:"output"`
	CreatedAt time.Time `json:"created_at"`
}

type RuntimeBridge interface {
	StartSession(ctx context.Context, projectID ProjectID, initialPrompt string) (RuntimeSessionView, error)
	SendMessage(ctx context.Context, sessionID SessionID, text string) (RuntimeEvent, error)
	ExecuteTool(ctx context.Context, sessionID SessionID, toolName string, input string) (ToolExecutionResult, error)
	Subscribe(ctx context.Context, sessionID SessionID) (<-chan RuntimeEvent, func())
}

type MemoryRuntimeBridge struct {
	mu          sync.Mutex
	clock       Clock
	executor    GatewayToolExecutor
	sessions    map[SessionID]RuntimeSessionView
	subscribers map[SessionID]map[chan RuntimeEvent]struct{}
}

func NewMemoryRuntimeBridge(clock Clock) *MemoryRuntimeBridge {
	if clock == nil {
		clock = time.Now
	}
	return &MemoryRuntimeBridge{
		clock:       clock,
		sessions:    map[SessionID]RuntimeSessionView{},
		subscribers: map[SessionID]map[chan RuntimeEvent]struct{}{},
	}
}

func (b *MemoryRuntimeBridge) SetToolExecutor(executor GatewayToolExecutor) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.executor = executor
}

func (b *MemoryRuntimeBridge) StartSession(_ context.Context, projectID ProjectID, initialPrompt string) (RuntimeSessionView, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.clock().UTC()
	session := RuntimeSessionView{ID: SessionID("sess-" + randomToken(9)), ProjectID: projectID, State: RuntimeSessionReady, CreatedAt: now, UpdatedAt: now}
	b.sessions[session.ID] = session
	b.publishLocked(RuntimeEvent{ID: "evt-" + randomToken(9), SessionID: session.ID, ProjectID: projectID, Event: RuntimeEventSessionStarted, Payload: map[string]any{"initial_prompt": initialPrompt}, CreatedAt: now})
	return session, nil
}

func (b *MemoryRuntimeBridge) SendMessage(_ context.Context, sessionID SessionID, text string) (RuntimeEvent, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	session, ok := b.sessions[sessionID]
	if !ok {
		return RuntimeEvent{}, fmt.Errorf("session not found")
	}
	now := b.clock().UTC()
	event := RuntimeEvent{ID: "evt-" + randomToken(9), SessionID: sessionID, ProjectID: session.ProjectID, Event: RuntimeEventMessage, Payload: map[string]any{"text": text}, CreatedAt: now}
	session.UpdatedAt = now
	b.sessions[sessionID] = session
	b.publishLocked(event)
	return event, nil
}

func (b *MemoryRuntimeBridge) ExecuteTool(ctx context.Context, sessionID SessionID, toolName string, input string) (ToolExecutionResult, error) {
	b.mu.Lock()
	session, ok := b.sessions[sessionID]
	executor := b.executor
	b.mu.Unlock()
	if !ok {
		return ToolExecutionResult{}, fmt.Errorf("session not found")
	}
	if executor == nil {
		return ToolExecutionResult{}, fmt.Errorf("tool executor not configured")
	}
	output, err := executor.Execute(ctx, toolName, input)
	if err != nil {
		return ToolExecutionResult{}, err
	}
	now := b.clock().UTC()
	result := ToolExecutionResult{ID: "tool-" + randomToken(9), SessionID: sessionID, ToolName: toolName, Input: input, Output: output, CreatedAt: now}
	b.mu.Lock()
	b.publishLocked(RuntimeEvent{ID: "evt-" + randomToken(9), SessionID: sessionID, ProjectID: session.ProjectID, Event: RuntimeEventToolResult, Payload: map[string]any{"tool_name": toolName, "output": output}, CreatedAt: now})
	b.mu.Unlock()
	return result, nil
}

func (b *MemoryRuntimeBridge) Subscribe(ctx context.Context, sessionID SessionID) (<-chan RuntimeEvent, func()) {
	ch := make(chan RuntimeEvent, 8)
	b.mu.Lock()
	if b.subscribers[sessionID] == nil {
		b.subscribers[sessionID] = map[chan RuntimeEvent]struct{}{}
	}
	b.subscribers[sessionID][ch] = struct{}{}
	b.mu.Unlock()
	cancel := func() {
		b.mu.Lock()
		delete(b.subscribers[sessionID], ch)
		b.mu.Unlock()
		close(ch)
	}
	go func() {
		<-ctx.Done()
		cancel()
	}()
	return ch, cancel
}

func (b *MemoryRuntimeBridge) publishLocked(event RuntimeEvent) {
	for ch := range b.subscribers[event.SessionID] {
		select {
		case ch <- event:
		default:
		}
	}
}
```

- [ ] **Step 4: Run bridge tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
gofmt -w internal/gateway/runtime_bridge.go internal/gateway/runtime_bridge_test.go
go test ./internal/gateway -run 'TestMemoryRuntimeBridge' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/gateway/runtime_bridge.go internal/gateway/runtime_bridge_test.go
git commit -m "feat: add gateway runtime bridge"
```

---

### Task 2: Authenticated runtime session and SSE endpoints

**Files:**
- Modify: `internal/gateway/server.go`
- Create: `internal/gateway/server_runtime_test.go`

- [ ] **Step 1: Write failing HTTP runtime tests**

Create `internal/gateway/server_runtime_test.go`:

```go
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestServerCreatesRuntimeSessionAndStreamsEvents(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	auth := NewAuthService(repo, func() time.Time { return now })
	owner, _ := auth.BootstrapOwner(ctx)
	pairing, _ := auth.StartPairing(ctx, owner.ID, "test")
	credential, _, _ := auth.CompletePairing(ctx, pairing.PairingID, pairing.Code)
	project, _ := NewProjectService(repo, func() time.Time { return now }).OpenProject(ctx, t.TempDir(), "Demo")
	bridge := NewMemoryRuntimeBridge(func() time.Time { return now })
	server := NewServer(ServerConfig{Repository: repo, Auth: auth, Audit: NewAuditService(repo, func() time.Time { return now }, 7*24*time.Hour), Projects: NewProjectService(repo, func() time.Time { return now }), Workers: NewWorkerManager(repo, func() time.Time { return now }), Sandbox: NewDefaultSandboxAdapter(), Runtime: bridge})

	req := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/"+string(project.ID)+"/sessions", bytes.NewBufferString(`{"prompt":"hello"}`))
	req.Header.Set("Authorization", "Bearer "+credential)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create session status = %d body=%s", rec.Code, rec.Body.String())
	}
	var session RuntimeSessionView
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	if session.ID == "" || session.ProjectID != project.ID {
		t.Fatalf("unexpected session: %#v", session)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/gateway/sessions/"+string(session.ID)+"/messages", bytes.NewBufferString(`{"text":"what changed?"}`))
	req.Header.Set("Authorization", "Bearer "+credential)
	rec = httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("message status = %d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/gateway/sessions/"+string(session.ID)+"/events?once=1", nil)
	req.Header.Set("Authorization", "Bearer "+credential)
	rec = httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("events status = %d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("content-type = %q", ct)
	}
}
```

- [ ] **Step 2: Run tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestServerCreatesRuntimeSessionAndStreamsEvents' -count=1
```

Expected: FAIL because `ServerConfig.Runtime` and the new routes do not exist.

- [ ] **Step 3: Add runtime config and routes**

Modify `internal/gateway/server.go`:

```go
// Add to ServerConfig.
Runtime RuntimeBridge
```

Add these `ServeHTTP` cases before the default case:

```go
case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/sessions"):
	s.withAuth(w, r, s.handleCreateRuntimeSession)
case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/sessions/") && strings.HasSuffix(r.URL.Path, "/messages"):
	s.withAuth(w, r, s.handleRuntimeMessage)
case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/gateway/sessions/") && strings.HasSuffix(r.URL.Path, "/events"):
	s.withAuth(w, r, s.handleRuntimeEvents)
```

Add these helper and handler functions to `internal/gateway/server.go`:

```go
func projectIDFromSessionPath(path string) (ProjectID, bool) {
	trimmed := strings.TrimPrefix(path, "/api/gateway/projects/")
	parts := strings.Split(trimmed, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] != "sessions" {
		return "", false
	}
	return ProjectID(parts[0]), true
}

func sessionIDFromNestedPath(path, suffix string) (SessionID, bool) {
	trimmed := strings.TrimPrefix(path, "/api/gateway/sessions/")
	trimmed = strings.TrimSuffix(trimmed, suffix)
	trimmed = strings.TrimSuffix(trimmed, "/")
	if trimmed == "" || strings.Contains(trimmed, "/") {
		return "", false
	}
	return SessionID(trimmed), true
}

func (s *Server) handleCreateRuntimeSession(w http.ResponseWriter, r *http.Request, device PairedDevice) {
	projectID, ok := projectIDFromSessionPath(r.URL.Path)
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	if s.cfg.Runtime == nil {
		writeError(w, http.StatusServiceUnavailable, GatewayError{Code: "runtime_unavailable", Message: "runtime bridge is not configured", RequestID: requestID(r)})
		return
	}
	if _, found, err := s.cfg.Repository.GetProject(r.Context(), projectID); err != nil || !found {
		writeError(w, http.StatusNotFound, GatewayError{Code: "project_not_found", Message: "project not found", RequestID: requestID(r)})
		return
	}
	var input struct{ Prompt string `json:"prompt"` }
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_json", Message: "request body must be valid JSON", RequestID: requestID(r)})
		return
	}
	session, err := s.cfg.Runtime.StartSession(r.Context(), projectID, input.Prompt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "session_start_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	_, _ = s.cfg.Audit.Record(r.Context(), AuditEvent{Type: AuditWorkerStarted, ActorID: device.OwnerID, DeviceID: device.ID, ProjectID: projectID, SessionID: session.ID, Target: "runtime_session", Result: "success", RequestID: requestID(r)})
	writeJSON(w, http.StatusCreated, session)
}

func (s *Server) handleRuntimeMessage(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	sessionID, ok := sessionIDFromNestedPath(r.URL.Path, "/messages")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	var input struct{ Text string `json:"text"` }
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || strings.TrimSpace(input.Text) == "" {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_message", Message: "text is required", RequestID: requestID(r)})
		return
	}
	event, err := s.cfg.Runtime.SendMessage(r.Context(), sessionID, input.Text)
	if err != nil {
		writeError(w, http.StatusNotFound, GatewayError{Code: "session_not_found", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	writeJSON(w, http.StatusAccepted, event)
}

func (s *Server) handleRuntimeEvents(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	sessionID, ok := sessionIDFromNestedPath(r.URL.Path, "/events")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	if r.URL.Query().Get("once") == "1" {
		_ = WriteSSE(w, "ready", map[string]any{"session_id": sessionID})
		return
	}
	events, cancel := s.cfg.Runtime.Subscribe(r.Context(), sessionID)
	defer cancel()
	for event := range events {
		if err := WriteSSE(w, string(event.Event), event); err != nil {
			return
		}
	}
}
```

- [ ] **Step 4: Run runtime HTTP tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
gofmt -w internal/gateway/server.go internal/gateway/server_runtime_test.go
go test ./internal/gateway -run 'TestServerCreatesRuntimeSessionAndStreamsEvents' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/gateway/server.go internal/gateway/server_runtime_test.go
git commit -m "feat: add gateway runtime session endpoints"
```

---

### Task 3: Project-bounded file read and write endpoints

**Files:**
- Modify: `internal/gateway/server.go`
- Create: `internal/gateway/server_files_test.go`

- [ ] **Step 1: Write failing file endpoint tests**

Create `internal/gateway/server_files_test.go`:

```go
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestServerReadsAndWritesProjectFilesInsideBoundary(t *testing.T) {
	ctx := context.Background()
	repo, auth, credential, server := testGatewayServerWithAuth(t)
	project, _ := NewProjectService(repo, func() time.Time { return time.Unix(1700000000, 0).UTC() }).OpenProject(ctx, t.TempDir(), "Demo")

	req := httptest.NewRequest(http.MethodPut, "/api/gateway/projects/"+string(project.ID)+"/files", bytes.NewBufferString(`{"path":"notes/hello.txt","content":"hello gateway"}`))
	req.Header.Set("Authorization", "Bearer "+credential)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("write status = %d body=%s", rec.Code, rec.Body.String())
	}
	if got, err := os.ReadFile(filepath.Join(project.WorkspacePath, "notes", "hello.txt")); err != nil || string(got) != "hello gateway" {
		t.Fatalf("file content = %q err=%v", got, err)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/gateway/projects/"+string(project.ID)+"/files?path=notes/hello.txt", nil)
	req.Header.Set("Authorization", "Bearer "+credential)
	rec = httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("read status = %d body=%s", rec.Code, rec.Body.String())
	}
	var output map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &output); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if output["content"] != "hello gateway" || output["path"] != "notes/hello.txt" {
		t.Fatalf("unexpected output: %#v", output)
	}
}

func TestServerRejectsFilePathEscape(t *testing.T) {
	repo, _, credential, server := testGatewayServerWithAuth(t)
	project, _ := NewProjectService(repo, time.Now).OpenProject(context.Background(), t.TempDir(), "Demo")
	req := httptest.NewRequest(http.MethodPut, "/api/gateway/projects/"+string(project.ID)+"/files", bytes.NewBufferString(`{"path":"../escape.txt","content":"no"}`))
	req.Header.Set("Authorization", "Bearer "+credential)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func testGatewayServerWithAuth(t *testing.T) (*MemoryRepository, *AuthService, string, *Server) {
	t.Helper()
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	auth := NewAuthService(repo, func() time.Time { return now })
	owner, err := auth.BootstrapOwner(ctx)
	if err != nil { t.Fatalf("BootstrapOwner: %v", err) }
	pairing, err := auth.StartPairing(ctx, owner.ID, "test")
	if err != nil { t.Fatalf("StartPairing: %v", err) }
	credential, _, err := auth.CompletePairing(ctx, pairing.PairingID, pairing.Code)
	if err != nil { t.Fatalf("CompletePairing: %v", err) }
	server := NewServer(ServerConfig{Repository: repo, Auth: auth, Audit: NewAuditService(repo, func() time.Time { return now }, 7*24*time.Hour), Projects: NewProjectService(repo, func() time.Time { return now }), Workers: NewWorkerManager(repo, func() time.Time { return now }), Sandbox: NewDefaultSandboxAdapter(), Runtime: NewMemoryRuntimeBridge(func() time.Time { return now })})
	return repo, auth, credential, server
}
```

- [ ] **Step 2: Run tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestServerReadsAndWritesProjectFilesInsideBoundary|TestServerRejectsFilePathEscape' -count=1
```

Expected: FAIL because `/files` routes are not registered.

- [ ] **Step 3: Add file routes and handlers**

Add these imports to `internal/gateway/server.go` if missing:

```go
"os"
"path/filepath"
```

Add these `ServeHTTP` cases before the default case:

```go
case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/files"):
	s.withAuth(w, r, s.handleReadProjectFile)
case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/files"):
	s.withAuth(w, r, s.handleWriteProjectFile)
```

Add these helpers and handlers:

```go
func projectIDFromFilesPath(path string) (ProjectID, bool) {
	trimmed := strings.TrimPrefix(path, "/api/gateway/projects/")
	parts := strings.Split(trimmed, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] != "files" {
		return "", false
	}
	return ProjectID(parts[0]), true
}

func (s *Server) handleReadProjectFile(w http.ResponseWriter, r *http.Request, device PairedDevice) {
	projectID, ok := projectIDFromFilesPath(r.URL.Path)
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	relativePath := r.URL.Query().Get("path")
	absolutePath, err := s.cfg.Projects.ResolveProjectPath(r.Context(), projectID, relativePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "file_path_invalid", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	data, err := os.ReadFile(absolutePath)
	if err != nil {
		writeError(w, http.StatusNotFound, GatewayError{Code: "file_read_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	_, _ = s.cfg.Audit.Record(r.Context(), AuditEvent{Type: AuditFileOperation, ActorID: device.OwnerID, DeviceID: device.ID, ProjectID: projectID, Target: relativePath, Result: "read", RequestID: requestID(r)})
	writeJSON(w, http.StatusOK, map[string]string{"path": relativePath, "content": string(data)})
}

func (s *Server) handleWriteProjectFile(w http.ResponseWriter, r *http.Request, device PairedDevice) {
	projectID, ok := projectIDFromFilesPath(r.URL.Path)
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	var input struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_json", Message: "request body must be valid JSON", RequestID: requestID(r)})
		return
	}
	absolutePath, err := s.cfg.Projects.ResolveProjectPath(r.Context(), projectID, input.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "file_path_invalid", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	if err := os.MkdirAll(filepath.Dir(absolutePath), 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "file_write_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	if err := os.WriteFile(absolutePath, []byte(input.Content), 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "file_write_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	_, _ = s.cfg.Audit.Record(r.Context(), AuditEvent{Type: AuditFileOperation, ActorID: device.OwnerID, DeviceID: device.ID, ProjectID: projectID, Target: input.Path, Result: "write", RequestID: requestID(r)})
	writeJSON(w, http.StatusOK, map[string]string{"path": input.Path, "status": "written"})
}
```

- [ ] **Step 4: Run file endpoint tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
gofmt -w internal/gateway/server.go internal/gateway/server_files_test.go
go test ./internal/gateway -run 'TestServerReadsAndWritesProjectFilesInsideBoundary|TestServerRejectsFilePathEscape' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/gateway/server.go internal/gateway/server_files_test.go
git commit -m "feat: add gateway project file endpoints"
```

---

### Task 4: Project-scoped tool execution endpoint

**Files:**
- Modify: `internal/gateway/server.go`
- Create: `internal/gateway/server_tools_test.go`

- [ ] **Step 1: Write failing tool endpoint test**

Create `internal/gateway/server_tools_test.go`:

```go
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestServerExecutesToolForRuntimeSessionAndAudits(t *testing.T) {
	repo, _, credential, server := testGatewayServerWithAuth(t)
	bridge := NewMemoryRuntimeBridge(func() time.Time { return time.Unix(1700000000, 0).UTC() })
	bridge.SetToolExecutor(staticToolExecutor{output: `{"content":"hello"}`})
	server.cfg.Runtime = bridge
	project, _ := NewProjectService(repo, time.Now).OpenProject(context.Background(), t.TempDir(), "Demo")
	session, _ := bridge.StartSession(context.Background(), project.ID, "")

	req := httptest.NewRequest(http.MethodPost, "/api/gateway/sessions/"+string(session.ID)+"/tools", bytes.NewBufferString(`{"tool_name":"read_file","input":"{\"path\":\"/tmp/demo\"}"}`))
	req.Header.Set("Authorization", "Bearer "+credential)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var result ToolExecutionResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if result.ToolName != "read_file" || result.Output != `{"content":"hello"}` {
		t.Fatalf("unexpected result: %#v", result)
	}
	events, err := repo.ListAuditEvents(context.Background(), 10)
	if err != nil {
		t.Fatalf("ListAuditEvents: %v", err)
	}
	if len(events) == 0 || events[0].Type != AuditToolOperation || events[0].Result != "success" {
		t.Fatalf("missing tool audit event: %#v", events)
	}
}
```

- [ ] **Step 2: Run test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestServerExecutesToolForRuntimeSessionAndAudits' -count=1
```

Expected: FAIL because `/tools` route is not registered.

- [ ] **Step 3: Add tool route and handler**

Add this `ServeHTTP` case before the default case:

```go
case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/sessions/") && strings.HasSuffix(r.URL.Path, "/tools"):
	s.withAuth(w, r, s.handleRuntimeTool)
```

Add this handler to `internal/gateway/server.go`:

```go
func (s *Server) handleRuntimeTool(w http.ResponseWriter, r *http.Request, device PairedDevice) {
	sessionID, ok := sessionIDFromNestedPath(r.URL.Path, "/tools")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	if s.cfg.Runtime == nil {
		writeError(w, http.StatusServiceUnavailable, GatewayError{Code: "runtime_unavailable", Message: "runtime bridge is not configured", RequestID: requestID(r)})
		return
	}
	var input struct {
		ToolName string `json:"tool_name"`
		Input    string `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || strings.TrimSpace(input.ToolName) == "" {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_tool_request", Message: "tool_name and input are required", RequestID: requestID(r)})
		return
	}
	result, err := s.cfg.Runtime.ExecuteTool(r.Context(), sessionID, input.ToolName, input.Input)
	if err != nil {
		_, _ = s.cfg.Audit.Record(r.Context(), AuditEvent{Type: AuditToolOperation, ActorID: device.OwnerID, DeviceID: device.ID, SessionID: sessionID, Target: input.ToolName, Result: "failed", RequestID: requestID(r)})
		writeError(w, http.StatusBadRequest, GatewayError{Code: "tool_execution_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	_, _ = s.cfg.Audit.Record(r.Context(), AuditEvent{Type: AuditToolOperation, ActorID: device.OwnerID, DeviceID: device.ID, SessionID: sessionID, Target: input.ToolName, Result: "success", RequestID: requestID(r)})
	writeJSON(w, http.StatusOK, result)
}
```

- [ ] **Step 4: Run tool endpoint tests and gateway package tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
gofmt -w internal/gateway/server.go internal/gateway/server_tools_test.go
go test ./internal/gateway -run 'TestServerExecutesToolForRuntimeSessionAndAudits' -count=1
go test ./internal/gateway -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/gateway/server.go internal/gateway/server_tools_test.go
git commit -m "feat: add gateway tool execution endpoint"
```

---

### Task 5: README smoke examples and final verification

**Files:**
- Modify: `README.md`
- Test: full Go suite

- [ ] **Step 1: Add runtime API smoke documentation**

Append this subsection under the existing `## Local-first API gateway` README section:

```markdown
### Gateway runtime API smoke flow

After pairing a device and receiving a bearer credential, use the gateway APIs with the credential on a trusted local network:

```sh
# Create a project worker boundary.
curl -sS -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"workspace_path":"/Users/dev/autobytaste/taste-code/go","display_name":"TasteCode Go"}' \
  http://127.0.0.1:8766/api/gateway/projects

# Start a runtime session for a project.
curl -sS -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"Inspect the project status."}' \
  http://127.0.0.1:8766/api/gateway/projects/proj-example/sessions

# Read a project-bounded file.
curl -sS -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  'http://127.0.0.1:8766/api/gateway/projects/proj-example/files?path=README.md'

# Execute a tool in a runtime session.
curl -sS -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"tool_name":"grep_search","input":"{\"path\":\"/Users/dev/autobytaste/taste-code/go\",\"pattern\":\"Local-first API gateway\"}"}' \
  http://127.0.0.1:8766/api/gateway/sessions/sess-example/tools
```

Project file paths are resolved relative to the registered workspace and path escapes are rejected. Tool calls are audited and remain subject to the runtime tool executor and permission policy used by the configured gateway runtime bridge.
```

- [ ] **Step 2: Run formatting and targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
gofmt -w internal/gateway/*.go
go test ./internal/gateway -count=1
go test ./cmd/tastecode -count=1
```

Expected: PASS.

- [ ] **Step 3: Run the full Go suite**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./...
```

Expected: PASS. If an unrelated existing package fails, capture the package name, failing test, and error output in the handoff before committing.

- [ ] **Step 4: Commit docs and verification**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add README.md internal/gateway
git commit -m "docs: add gateway runtime api smoke flow"
```

---

## Final verification

- [ ] Confirm the gateway package passes:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -count=1
```

Expected: PASS.

- [ ] Confirm the command package still passes:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./cmd/tastecode -count=1
```

Expected: PASS.

- [ ] Confirm all packages pass:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./...
```

Expected: PASS.

- [ ] Confirm task-sized commits:

```bash
cd /Users/dev/autobytaste/taste-code/go
git log --oneline -8
```

Expected: commits include runtime bridge, runtime endpoints, project file endpoints, tool endpoint, and docs.

## Self-review notes

Spec coverage:

- Gateway runtime session creation: Task 2.
- SSE event endpoint: Task 2.
- Project-bounded file APIs: Task 3.
- Tool execution through a runtime bridge: Tasks 1 and 4.
- Authenticated access and audit records: Tasks 2, 3, and 4.
- README smoke documentation: Task 5.

Placeholder scan:

- No `TBD`, `TODO`, `implement later`, or `similar to` placeholders remain.
- Each code-changing step includes concrete code snippets and exact commands.

Type consistency:

- `RuntimeBridge`, `RuntimeSessionView`, `RuntimeEvent`, and `ToolExecutionResult` are introduced in Task 1 before server tasks use them.
- Server tasks use existing `ProjectID`, `SessionID`, `AuditEvent`, `AuditFileOperation`, `AuditToolOperation`, `ProjectService.ResolveProjectPath`, and `WriteSSE` names from the completed gateway foundation.
