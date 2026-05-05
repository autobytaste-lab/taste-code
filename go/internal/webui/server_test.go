package webui

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/tui"
)

func TestSessionEndpoint(t *testing.T) {
	handler := NewHandler(Config{
		Submit:          noopSubmit,
		Model:           "gpt-test",
		Provider:        "local",
		SessionID:       "session-123",
		CWD:             "/tmp/project",
		ContextUsed:     12,
		ContextMax:      256,
		PermissionMode:  "workspace-write",
		ReasoningEffort: "medium",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body sessionResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	if body.Model != "gpt-test" || body.Provider != "local" || body.SessionID != "session-123" {
		t.Fatalf("unexpected session payload: %+v", body)
	}
	if body.ContextUsed != 12 || body.ContextMax != 256 {
		t.Fatalf("unexpected context payload: %+v", body)
	}
}

func TestAPIOptionsPreflightAllowsFlutterWebClient(t *testing.T) {
	handler := NewHandler(Config{Submit: noopSubmit})
	req := httptest.NewRequest(http.MethodOptions, "/api/turn", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("allow origin = %q", got)
	}
	if !strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Fatalf("allow methods = %q", rec.Header().Get("Access-Control-Allow-Methods"))
	}
}

func TestFilesEndpointReturnsProjectTree(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "internal"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	req := httptest.NewRequest(http.MethodGet, "/api/files?depth=2", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body fileTreeResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode files: %v", err)
	}
	if body.CWD != dir || len(body.Root.Children) == 0 {
		t.Fatalf("unexpected file tree: %+v", body)
	}
}

func TestChatHistoryEndpointReturnsProjectChatItems(t *testing.T) {
	dir := t.TempDir()
	sessionDir := filepath.Join(dir, ".tastecode", "sessions", "workspace")
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatalf("mkdir sessions: %v", err)
	}
	sessionPath := filepath.Join(sessionDir, "chat.jsonl")
	raw := strings.Join([]string{
		`{"type":"session_meta","session_id":"session-secret"}`,
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"Build a project dashboard"}]}}`,
		`{"type":"message","message":{"role":"assistant","blocks":[{"type":"text","text":"ok"}]}}`,
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"Add a review panel"}]}}`,
		"",
	}, "\n")
	if err := os.WriteFile(sessionPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write session: %v", err)
	}
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir, AutosavePath: sessionPath})
	req := httptest.NewRequest(http.MethodGet, "/api/chat-history", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body chatHistoryResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode chat history: %v", err)
	}
	if len(body.History) != 1 {
		t.Fatalf("history len = %d, want 1: %+v", len(body.History), body)
	}
	item := body.History[0]
	if item.Title != "Build a project dashboard" || item.Preview != "Add a review panel" || item.TurnCount != 2 || !item.Active {
		t.Fatalf("unexpected chat history item: %+v", item)
	}
	if strings.Contains(rec.Body.String(), "session-secret") || strings.Contains(rec.Body.String(), "chat.jsonl") {
		t.Fatalf("chat history should not expose session internals: %s", rec.Body.String())
	}
}

func TestTerminalEndpointCreatesAndRunsCommand(t *testing.T) {
	dir := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: dir})
	createReq := httptest.NewRequest(http.MethodPost, "/api/terminals", strings.NewReader(`{"name":"Build"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, createReq)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", rec.Code, rec.Body.String())
	}
	var terminal terminalDTO
	if err := json.NewDecoder(rec.Body).Decode(&terminal); err != nil {
		t.Fatalf("decode terminal: %v", err)
	}
	runReq := httptest.NewRequest(http.MethodPost, "/api/terminals/"+terminal.ID+"/run", strings.NewReader(`{"command":"printf hello"}`))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, runReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("run status = %d: %s", rec.Code, rec.Body.String())
	}
	var event terminalEventDTO
	if err := json.NewDecoder(rec.Body).Decode(&event); err != nil {
		t.Fatalf("decode terminal event: %v", err)
	}
	if event.ExitCode != 0 || event.Output != "hello" {
		t.Fatalf("unexpected terminal event: %+v", event)
	}
}

func TestTurnEndpointStreamsRuntimeEvents(t *testing.T) {
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			if input != "hello" {
				t.Fatalf("input = %q, want hello", input)
			}
			emit(tui.BubbleREPLStreamEvent{Text: "hi"})
			emit(tui.BubbleREPLStreamEvent{Tool: &tui.BubbleREPLToolBlock{
				ToolUseID: "tool-1",
				Name:      "read_file",
				Input:     `{"path":"main.go"}`,
				Running:   true,
			}})
			emit(tui.BubbleREPLStreamEvent{Tool: &tui.BubbleREPLToolBlock{
				ToolUseID: "tool-1",
				Name:      "read_file",
				Output:    "package main",
			}})
			emit(tui.BubbleREPLStreamEvent{ContextWindow: &tui.BubbleREPLContextWindow{Used: 10, Max: 100}})
			return tui.BubbleREPLSubmitResult{
				ContextWindow: tui.BubbleREPLContextWindow{Used: 12, Max: 100},
			}, nil
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(`{"input":"hello"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var events []streamEvent
	if err := scanNDJSON(strings.NewReader(rec.Body.String()), func(event streamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("scan stream: %v", err)
	}
	if len(events) < 5 {
		t.Fatalf("expected streamed events, got %d: %#v", len(events), events)
	}
	if events[0].Type != "start" {
		t.Fatalf("first event = %q, want start", events[0].Type)
	}
	if !hasEvent(events, "text") || !hasEvent(events, "tool") || !hasEvent(events, "context") || !hasEvent(events, "done") {
		t.Fatalf("missing expected events: %#v", events)
	}
}

func TestAskPromptRoundTrip(t *testing.T) {
	answerSeen := make(chan string, 1)
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			reply := make(chan string, 1)
			emit(tui.BubbleREPLStreamEvent{Ask: &tui.BubbleREPLAskPrompt{
				Question: "Pick one",
				Options:  []string{"A", "B"},
				Reply:    reply,
			}})
			select {
			case answer := <-reply:
				answerSeen <- answer
				return tui.BubbleREPLSubmitResult{Output: "answered " + answer}, nil
			case <-ctx.Done():
				return tui.BubbleREPLSubmitResult{}, ctx.Err()
			}
		},
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	res, err := http.Post(server.URL+"/api/turn", "application/json", strings.NewReader(`{"input":"choose"}`))
	if err != nil {
		t.Fatalf("post turn: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("turn status = %d", res.StatusCode)
	}

	var askID string
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = scanNDJSON(res.Body, func(event streamEvent) error {
			if event.Type == "ask" && event.Ask != nil {
				askID = event.Ask.ID
				body := strings.NewReader(`{"answer":"B"}`)
				replyRes, replyErr := http.Post(server.URL+"/api/ask/"+askID, "application/json", body)
				if replyErr != nil {
					t.Errorf("post ask: %v", replyErr)
					return nil
				}
				replyRes.Body.Close()
				if replyRes.StatusCode != http.StatusOK {
					t.Errorf("ask status = %d", replyRes.StatusCode)
				}
			}
			return nil
		})
	}()

	select {
	case answer := <-answerSeen:
		if answer != "B" {
			t.Fatalf("answer = %q, want B", answer)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for ask answer")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for stream completion")
	}
	if askID == "" {
		t.Fatal("ask id was not streamed")
	}
}

func TestDisplayURLUsesLocalhostForWildcard(t *testing.T) {
	got := DisplayURL("0.0.0.0:8123")
	if got != "http://localhost:8123" {
		t.Fatalf("DisplayURL = %q", got)
	}
}

func noopSubmit(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
	return tui.BubbleREPLSubmitResult{}, nil
}

func hasEvent(events []streamEvent, kind string) bool {
	for _, event := range events {
		if event.Type == kind {
			return true
		}
	}
	return false
}

func scanNDJSON(r io.Reader, handle func(streamEvent) error) error {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var event streamEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			return err
		}
		if err := handle(event); err != nil {
			return err
		}
	}
	return scanner.Err()
}
