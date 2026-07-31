// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/tui"
)

// TestSubmitNDJSONStreamCapturesFullEventSequence exercises the full NDJSON
// output that the Flutter HTTP client consumes — incremental text events
// followed by a terminal done event whose result.output contains the full
// assistant text.  This is the exact layer where duplication can occur if
// Flutter appends *both* the stream text fragments *and* the done
// result.output (which by design is the accumulated output).
//
// The test validates three invariants that the downstream Flutter consumer
// must enforce:
//   - At least one "text" event is emitted before "done".
//   - The "done" event carries a non-empty result.output.
//   - Concatenating all "text" event texts equals done.result.output — the
//     server does NOT deduplicate; the client must handle this.
func TestSubmitNDJSONStreamCapturesFullEventSequence(t *testing.T) {
	expectedOutput := "Hello, this is the full assistant response."

	submitFn := func(ctx context.Context, input string, emitFunc tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		// Simulate a streaming assistant that emits text incrementally.
		chunks := []string{"Hello, ", "this ", "is ", "the ", "full ", "assistant ", "response."}
		for _, chunk := range chunks {
			emitFunc(tui.BubbleREPLStreamEvent{Text: chunk})
		}

		// After all chunks, the TUI returns the full output.
		return tui.BubbleREPLSubmitResult{
			Output: expectedOutput,
		}, nil
	}

	srv := NewHandler(Config{
		Submit: submitFn,
		CWD:    t.TempDir(),
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", strings.NewReader(`{"input":"hello"}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	// Parse the NDJSON stream line by line.
	ndjsonLines := rec.Body.String()
	scanner := bufio.NewScanner(strings.NewReader(ndjsonLines))
	scanner.Split(bufio.ScanLines)

	var textEvents []streamEvent
	var doneEvent *streamEvent

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		var evt streamEvent
		if err := json.Unmarshal([]byte(line), &evt); err != nil {
			t.Fatalf("failed to parse NDJSON line: %v: %s", err, line)
		}
		if evt.Type == "text" {
			textEvents = append(textEvents, evt)
		} else if evt.Type == "done" {
			doneEvent = &evt
		}
	}

	if len(textEvents) == 0 {
		t.Fatal("expected at least one 'text' event in the stream")
	}

	if doneEvent == nil {
		t.Fatal("expected a 'done' event in the stream")
	}

	// Collect all text from the text events.
	var accumulatedText string
	for _, evt := range textEvents {
		accumulatedText += evt.Text
	}

	// The concatenation of all text event fragments must equal the
	// done event's result.output — this is the contract the server
	// guarantees.  If it doesn't match, it's a server bug.
	if accumulatedText != expectedOutput {
		t.Errorf("text event accumulation = %q, want %q", accumulatedText, expectedOutput)
	}

	if doneEvent.Result == nil {
		t.Fatal("done event has nil result")
	}

	if doneEvent.Result.Output != expectedOutput {
		t.Errorf("done.result.output = %q, want %q", doneEvent.Result.Output, expectedOutput)
	}

	t.Logf("NDJSON stream captured %d text events and 1 done event", len(textEvents))
	t.Logf("  text event fragments: %v", textEventTexts(textEvents))
	t.Logf("  done.result.output:   %q", doneEvent.Result.Output)
	t.Logf("  concatenated text:     %q", accumulatedText)
	t.Logf("  match: %v", accumulatedText == doneEvent.Result.Output)
}

// TestSubmitNDJSONNoTextEventsBeforeDone exercises the case where the
// assistant produces output only in the terminal done event (no
// incremental text events).  The server should still emit a done event.
func TestSubmitNDJSONNoTextEventsBeforeDone(t *testing.T) {
	expectedOutput := "Terminal-only output"

	submitFn := func(ctx context.Context, input string, emitFunc tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		return tui.BubbleREPLSubmitResult{
			Output: expectedOutput,
		}, nil
	}

	srv := NewHandler(Config{
		Submit: submitFn,
		CWD:    t.TempDir(),
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", strings.NewReader(`{"input":"hello"}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	scanner := bufio.NewScanner(strings.NewReader(rec.Body.String()))
	scanner.Split(bufio.ScanLines)

	var doneEvent *streamEvent
	textCount := 0

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		var evt streamEvent
		if err := json.Unmarshal([]byte(line), &evt); err != nil {
			t.Fatalf("failed to parse NDJSON line: %v: %s", err, line)
		}
		if evt.Type == "text" {
			textCount++
		} else if evt.Type == "done" {
			doneEvent = &evt
		}
	}

	if textCount > 0 {
		t.Errorf("expected 0 text events, got %d", textCount)
	}

	if doneEvent == nil {
		t.Fatal("expected a 'done' event")
	}

	if doneEvent.Result == nil {
		t.Fatal("done event has nil result")
	}

	if doneEvent.Result.Output != expectedOutput {
		t.Errorf("done.result.output = %q, want %q", doneEvent.Result.Output, expectedOutput)
	}

	t.Logf("No text events; done.result.output = %q", doneEvent.Result.Output)
}

// TestSubmitNDJSONToolUseTurn captures a turn that emits no text but
// produces tool calls in the terminal done event — a common vLLM path.
func TestSubmitNDJSONToolUseTurn(t *testing.T) {
	expectedOutput := ""

	submitFn := func(ctx context.Context, input string, emitFunc tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		return tui.BubbleREPLSubmitResult{
			Output: expectedOutput,
			Tools: []tui.BubbleREPLToolBlock{
				{
					ToolUseID: "tool-1",
					Name:      "read_file",
					Input:     `{"path": "README.md"}`,
					Output:    "File contents here",
				},
			},
		}, nil
	}

	srv := NewHandler(Config{
		Submit: submitFn,
		CWD:    t.TempDir(),
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", strings.NewReader(`{"input":"read file"}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	scanner := bufio.NewScanner(strings.NewReader(rec.Body.String()))
	scanner.Split(bufio.ScanLines)

	var textEvents []streamEvent
	var doneEvent *streamEvent

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		var evt streamEvent
		if err := json.Unmarshal([]byte(line), &evt); err != nil {
			t.Fatalf("failed to parse NDJSON line: %v: %s", err, line)
		}
		if evt.Type == "text" {
			textEvents = append(textEvents, evt)
		} else if evt.Type == "done" {
			doneEvent = &evt
		}
	}

	if len(textEvents) > 0 {
		t.Errorf("expected 0 text events, got %d", len(textEvents))
	}

	if doneEvent == nil {
		t.Fatal("expected a 'done' event")
	}

	if doneEvent.Result == nil {
		t.Fatal("done event has nil result")
	}

	if len(doneEvent.Result.Tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(doneEvent.Result.Tools))
	}

	if doneEvent.Result.Tools[0].Name != "read_file" {
		t.Errorf("tool name = %q, want 'read_file'", doneEvent.Result.Tools[0].Name)
	}

	t.Logf("tool-use turn: %d text events, done.result.output=%q, tools=%d",
		len(textEvents), doneEvent.Result.Output, len(doneEvent.Result.Tools))
}

// TestSubmitNDJSONStreamFullCapture is a regression test that captures the
// raw NDJSON response body and prints it verbatim — useful for debugging
// Flutter-side parser issues.
func TestSubmitNDJSONStreamFullCapture(t *testing.T) {
	submitFn := func(ctx context.Context, input string, emitFunc tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
		emitFunc(tui.BubbleREPLStreamEvent{Text: "Step 1\n"})
		emitFunc(tui.BubbleREPLStreamEvent{Text: "Step 2\n"})
		return tui.BubbleREPLSubmitResult{
			Output: "Step 1\nStep 2\nFinal answer.",
		}, nil
	}

	srv := NewHandler(Config{
		Submit: submitFn,
		CWD:    t.TempDir(),
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", strings.NewReader(`{"input":"test"}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	// Print the full NDJSON body for debugging — Flutter consumers can
	// compare against this output to verify their parser.
	t.Logf("Full NDJSON response body (%d bytes):\n%s",
		rec.Body.Len(), rec.Body.String())

	// Also verify parseability.
	var events []streamEvent
	scanner := bufio.NewScanner(strings.NewReader(rec.Body.String()))
	scanner.Split(bufio.ScanLines)

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		var evt streamEvent
		if err := json.Unmarshal([]byte(line), &evt); err != nil {
			t.Fatalf("failed to parse NDJSON line: %v: %s", err, line)
		}
		events = append(events, evt)
	}

	if len(events) < 3 {
		t.Fatalf("expected at least 3 events (text, text, done), got %d", len(events))
	}

	t.Logf("Parsed %d events: %s", len(events), eventTypes(events))
}

// TestChatTurnResumeAllowsEmptyInput covers the browser/mobile resume path used after
// a tab/app wakes from background or sleep. Reattach requests intentionally send
// an empty input with resume=true because they are subscribing to an already
// running turn, not starting a new prompt.
func TestChatTurnResumeAllowsEmptyInput(t *testing.T) {
	srv := NewHandler(Config{
		SubmitChat: func(context.Context, string, string, string, ChatModelRoute, []ChatAttachment, string, tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			t.Fatal("resume without an active hub should not start a new chat turn")
			return tui.BubbleREPLSubmitResult{}, nil
		},
		CWD: t.TempDir(),
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", strings.NewReader(`{"chatId":"chat-1","input":"","resume":true,"afterSeq":7}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code == http.StatusBadRequest && strings.Contains(rec.Body.String(), "input is required") {
		t.Fatalf("resume request with empty input was rejected: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "chat turn is not available to resume") {
		t.Fatalf("expected resume-not-available stream error, got body: %s", rec.Body.String())
	}
}

func TestChatTurnStillRejectsEmptyInputForNewTurn(t *testing.T) {
	srv := NewHandler(Config{
		SubmitChat: func(context.Context, string, string, string, ChatModelRoute, []ChatAttachment, string, tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			t.Fatal("empty non-resume input should be rejected before SubmitChat")
			return tui.BubbleREPLSubmitResult{}, nil
		},
		CWD: t.TempDir(),
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", strings.NewReader(`{"chatId":"chat-1","input":""}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "input is required") {
		t.Fatalf("expected input validation error, got body: %s", rec.Body.String())
	}
}

func TestChatHistoryForRunningChatIncludesActiveTurnBoundary(t *testing.T) {
	workspaceRoot := t.TempDir()
	srv := NewHandler(Config{
		CWD: workspaceRoot,
		SubmitChat: func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, attachments []ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			emit(tui.BubbleREPLStreamEvent{Text: "partial active text"})
			<-ctx.Done()
			return tui.BubbleREPLSubmitResult{}, ctx.Err()
		},
	})

	startReq := httptest.NewRequest(
		http.MethodPost,
		"/api/turn",
		strings.NewReader(`{"input":"hello","chatId":"running-chat","workspaceRoot":"`+workspaceRoot+`"}`),
	)
	startRec := httptest.NewRecorder()
	go srv.ServeHTTP(startRec, startReq)

	var body chatConversationResponse
	for attempt := 0; attempt < 50; attempt++ {
		time.Sleep(20 * time.Millisecond)
		stateReq := httptest.NewRequest(
			http.MethodGet,
			"/api/chat-history/running-chat?cwd="+url.QueryEscape(workspaceRoot),
			nil,
		)
		stateRec := httptest.NewRecorder()
		srv.ServeHTTP(stateRec, stateReq)
		if stateRec.Code != http.StatusOK {
			continue
		}
		body = chatConversationResponse{}
		if err := json.Unmarshal(stateRec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode chat history: %v: %s", err, stateRec.Body.String())
		}
		if body.Running && body.ActiveTurnStartSeq > 0 && body.ActiveTurnLastSeq >= body.ActiveTurnStartSeq {
			break
		}
	}

	if !body.Running {
		t.Fatalf("running = false, want true; body = %+v", body)
	}
	if body.LoadedThroughSeq <= 0 {
		t.Fatalf("loadedThroughSeq = %d, want positive", body.LoadedThroughSeq)
	}
	if body.ActiveTurnStartSeq <= 0 {
		t.Fatalf("activeTurnStartSeq = %d, want positive", body.ActiveTurnStartSeq)
	}
	if body.ActiveTurnLastSeq < body.ActiveTurnStartSeq {
		t.Fatalf("activeTurnLastSeq = %d, want >= activeTurnStartSeq %d", body.ActiveTurnLastSeq, body.ActiveTurnStartSeq)
	}
}

// ---------- helpers ----------

func textEventTexts(events []streamEvent) []string {
	texts := make([]string, 0, len(events))
	for _, e := range events {
		texts = append(texts, e.Text)
	}
	return texts
}

func eventTypes(events []streamEvent) []string {
	types := make([]string, 0, len(events))
	for _, e := range events {
		types = append(types, e.Type)
	}
	return types
}
