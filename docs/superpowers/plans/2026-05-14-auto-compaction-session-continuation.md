# Auto-Compaction Session Continuation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** Ensure auto-compaction is an internal continuation checkpoint, so UI turns continue automatically after weak post-compaction progress text or fail with an explicit diagnostic instead of silently returning to ready.

**Architecture:** The Go runtime owns continuation semantics inside `ConversationRuntime.RunTurn`, using existing progress-only detection, transient provider-only continuation messages, iteration bounds, and session persistence paths. The web stream forwards runtime compaction/error/done details without inventing continuation logic, while Flutter displays compaction as continuing activity and renders bounded continuation failures explicitly.

**Tech Stack:** Go runtime/webui packages with `testing` and `httptest`; Flutter/Dart runtime models and widget tests.

---

## File Structure

- Modify `go/internal/runtime/conversation.go`: tighten continuation eligibility so it keys off auto-compaction during the active turn, not only a session that was already compacted at turn start; keep synthetic prompts transient; return explicit bounded-continuation diagnostics.
- Modify `go/internal/runtime/conversation_test.go`: add tests for active-turn compaction continuation, transient prompt persistence, tool-call continuation, bounded retry failure, and final-answer non-continuation.
- Modify `go/internal/webui/server_test.go`: add `/api/turn` stream regression coverage showing no terminal `done` is emitted until runtime continuation finishes and that explicit continuation failure is serialized as an error event.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`: show active/inactive compaction status as continuing activity and preserve explicit error text/status.
- Modify `clients/flutter/tastecode_ui/test/widget_test.dart`: add widget coverage for compaction continuing status and bounded continuation failure display.

---

### Task 1: Runtime continuation after active-turn compaction

**Files:**
- Modify: `go/internal/runtime/conversation.go:408-623`
- Modify: `go/internal/runtime/conversation.go:1087-1098`
- Test: `go/internal/runtime/conversation_test.go`

- [x] **Step 1: Write failing runtime test for active-turn compaction continuation**

Add this test near the existing progress-only continuation test in `go/internal/runtime/conversation_test.go`:

```go
func TestRunTurnAutoContinuesProgressOnlyAfterActiveTurnCompaction(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idx := requests.Add(1)
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		encoded, _ := json.Marshal(body["messages"])
		switch idx {
		case 1:
			if !strings.Contains(string(encoded), "[message text compacted for provider context]") {
				t.Fatalf("first request did not use compacted provider projection; messages=%s", encoded)
			}
			writeSSE(t, w,
				`{"choices":[{"delta":{"content":"I'll inspect the code and run tests now."},"finish_reason":"stop"}],"usage":{"prompt_tokens":120,"completion_tokens":9,"total_tokens":129}}`,
				`[DONE]`,
			)
		case 2:
			if !strings.Contains(string(encoded), progressOnlyContinuationPrompt) {
				t.Fatalf("second request missing transient continuation prompt; messages=%s", encoded)
			}
			writeSSE(t, w,
				`{"choices":[{"delta":{"content":"Final answer after continuing."},"finish_reason":"stop"}],"usage":{"prompt_tokens":130,"completion_tokens":5,"total_tokens":135}}`,
				`[DONE]`,
			)
		default:
			t.Fatalf("unexpected provider request %d", idx)
		}
	}))
	defer server.Close()

	sess := session.New()
	largePriorContext := strings.Repeat("large local transcript context line\n", defaultTextContextBudgetTokens*5)
	if err := sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(largePriorContext)})); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	rt := New(sess, newLocalOpenAICompatibleChatConversationTestClient(t, server.URL), WithMaxIterations(3))

	summary, err := rt.RunTurn(context.Background(), "continue the local-provider task")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("provider requests = %d; want 2", got)
	}
	if summary.Iterations != 2 {
		t.Fatalf("iterations = %d; want 2", summary.Iterations)
	}
	if summary.AutoCompaction == nil {
		t.Fatal("summary.AutoCompaction = nil, want active-turn compaction recorded")
	}
	if len(summary.AssistantMessages) != 2 {
		t.Fatalf("assistant messages = %d; want progress + final", len(summary.AssistantMessages))
	}
	if got := summary.AssistantMessages[1].TextContent(); got != "Final answer after continuing." {
		t.Fatalf("final assistant text = %q", got)
	}
}
```

If the same test already exists with a different name, update it so the assertion checks `summary.AutoCompaction != nil` and the second provider request contains `progressOnlyContinuationPrompt`.

- [x] **Step 2: Run test to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/runtime -run TestRunTurnAutoContinuesProgressOnlyAfterActiveTurnCompaction -count=1
```

Expected: FAIL if `shouldAutoContinueProgressOnlyAssistant` only sees `turnStartedWithCompactedSession` and does not consider compaction recorded during this turn.

- [x] **Step 3: Track compaction during the active turn**

In `go/internal/runtime/conversation.go`, immediately before the assistant/tool loop, replace the existing `turnStartedWithCompactedSession`-only continuation state with an active-turn helper:

```go
	turnStartedWithCompactedSession := r.session.Compaction != nil
	turnHadAutoCompaction := turnStartedWithCompactedSession
```

Inside the loop, immediately after:

```go
		if r.maybePreflightCompaction(ctx) {
			break
		}
```

add:

```go
		r.mu.Lock()
		turnHadAutoCompaction = turnHadAutoCompaction || r.preflightAutoCompaction != nil
		r.mu.Unlock()
```

Near the existing post-turn compaction assignment:

```go
	postTurnAutoCompaction := r.maybePostTurnCompaction()
```

add:

```go
	turnHadAutoCompaction = turnHadAutoCompaction || postTurnAutoCompaction != nil
```

- [x] **Step 4: Use active-turn compaction in continuation decision**

In the no-tool branch in `RunTurn`, change:

```go
			if r.shouldAutoContinueProgressOnlyAssistant(assistantMsg, turnStartedWithCompactedSession) {
```

to:

```go
			if r.shouldAutoContinueProgressOnlyAssistant(assistantMsg, turnHadAutoCompaction) {
```

Rename the second parameter of `shouldAutoContinueProgressOnlyAssistant` to match the new semantics:

```go
func (r *ConversationRuntime) shouldAutoContinueProgressOnlyAssistant(msg types.ConversationMessage, turnHadAutoCompaction bool) bool {
	if r == nil || r.apiClient == nil {
		return false
	}
	if !turnHadAutoCompaction && !r.apiClient.UsesLocalOpenAICompatibleAPI() {
		return false
	}
	if len(msg.ToolUses()) > 0 {
		return false
	}
	return assistantTextLooksProgressOnly(msg.TextContent())
}
```

- [x] **Step 5: Run runtime test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/runtime -run TestRunTurnAutoContinuesProgressOnlyAfterActiveTurnCompaction -count=1
```

Expected: PASS.

- [x] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/runtime/conversation.go go/internal/runtime/conversation_test.go && git commit -m "fix: continue after active-turn compaction progress text"
```

---

### Task 2: Synthetic continuation prompt remains transient and tool continuation works

**Files:**
- Modify: `go/internal/runtime/conversation.go:587-623`
- Test: `go/internal/runtime/conversation_test.go`

- [x] **Step 1: Write failing persistence test for transient continuation prompt**

Add this test to `go/internal/runtime/conversation_test.go`:

```go
func TestRunTurnDoesNotPersistProgressOnlyContinuationPrompt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		encoded, _ := json.Marshal(body["messages"])
		if strings.Contains(string(encoded), progressOnlyContinuationPrompt) {
			writeSSE(t, w,
				`{"choices":[{"delta":{"content":"Final answer after transient continuation."},"finish_reason":"stop"}]}`,
				`[DONE]`,
			)
			return
		}
		writeSSE(t, w,
			`{"choices":[{"delta":{"content":"I'll inspect the code now."},"finish_reason":"stop"}]}`,
			`[DONE]`,
		)
	}))
	defer server.Close()

	sess := session.New()
	largePriorContext := strings.Repeat("large local transcript context line\n", defaultTextContextBudgetTokens*5)
	if err := sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(largePriorContext)})); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	repo := &recordingSessionRepository{}
	rt := New(sess, newLocalOpenAICompatibleChatConversationTestClient(t, server.URL), WithMaxIterations(3), WithSessionRepository(repo, persist.SessionHandle{
		ID:            sess.SessionID,
		WorkspaceRoot: sess.WorkspaceRoot(),
		Backend:       persist.BackendJSONL,
		URI:           filepath.Join(t.TempDir(), sess.SessionID+".jsonl"),
	}))

	if _, err := rt.RunTurn(context.Background(), "continue without persisting synthetic prompt"); err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	for i, msg := range sess.Messages {
		if msg.Role == types.MessageRoleUser && strings.Contains(msg.TextContent(), progressOnlyContinuationPrompt) {
			t.Fatalf("session message %d persisted synthetic continuation prompt: %#v", i, msg)
		}
	}
	for i, msg := range repo.appended {
		if msg.Role == types.MessageRoleUser && strings.Contains(msg.TextContent(), progressOnlyContinuationPrompt) {
			t.Fatalf("repository append %d persisted synthetic continuation prompt: %#v", i, msg)
		}
	}
}
```

- [x] **Step 2: Write failing tool-continuation test**

Add this test below the transient prompt test:

```go
func TestRunTurnAutoContinuationCanExecuteToolUse(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idx := requests.Add(1)
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		encoded, _ := json.Marshal(body["messages"])
		switch idx {
		case 1:
			writeSSE(t, w,
				`{"choices":[{"delta":{"content":"I'll read the file now."},"finish_reason":"stop"}]}`,
				`[DONE]`,
			)
		case 2:
			if !strings.Contains(string(encoded), progressOnlyContinuationPrompt) {
				t.Fatalf("second request missing continuation prompt; messages=%s", encoded)
			}
			writeSSE(t, w,
				`{"choices":[{"delta":{"tool_calls":[{"id":"call_read","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"/tmp/example.txt\"}"}}]},"finish_reason":"tool_calls"}]}`,
				`[DONE]`,
			)
		case 3:
			if !strings.Contains(string(encoded), "tool output after continuation") {
				t.Fatalf("third request missing tool result; messages=%s", encoded)
			}
			writeSSE(t, w,
				`{"choices":[{"delta":{"content":"Final answer after tool execution."},"finish_reason":"stop"}]}`,
				`[DONE]`,
			)
		default:
			t.Fatalf("unexpected provider request %d", idx)
		}
	}))
	defer server.Close()

	sess := session.New()
	largePriorContext := strings.Repeat("large local transcript context line\n", defaultTextContextBudgetTokens*5)
	if err := sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(largePriorContext)})); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	rt := New(sess, newLocalOpenAICompatibleChatConversationTestClient(t, server.URL), WithMaxIterations(4))
	rt.toolExecutor = fakeToolExecutor{outputs: map[string]string{"read_file": "tool output after continuation"}}

	summary, err := rt.RunTurn(context.Background(), "continue and use tools")
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if got := requests.Load(); got != 3 {
		t.Fatalf("provider requests = %d; want 3", got)
	}
	if len(summary.ToolResults) != 1 {
		t.Fatalf("tool results = %d; want 1", len(summary.ToolResults))
	}
	if got := summary.AssistantMessages[len(summary.AssistantMessages)-1].TextContent(); got != "Final answer after tool execution." {
		t.Fatalf("final assistant text = %q", got)
	}
}
```

If `fakeToolExecutor` has a different shape in this test file, adapt only the construction line to the existing helper; keep the assertions unchanged.

- [x] **Step 3: Run tests to verify failures**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/runtime -run 'TestRunTurnDoesNotPersistProgressOnlyContinuationPrompt|TestRunTurnAutoContinuationCanExecuteToolUse' -count=1
```

Expected: FAIL if the synthetic prompt is persisted or if continuation state is not cleared correctly after a tool call.

- [x] **Step 4: Keep continuation messages provider-only**

In `go/internal/runtime/conversation.go`, verify the continuation branch only assigns `transientProviderMessages` and does not call `pushSessionMessage`:

```go
				progressOnlyContinuations++
				transientProviderMessages = []types.ConversationMessage{types.NewUserText(progressOnlyContinuationPrompt)}
				forceRequiredToolChoice = true
				r.logInfo("turn.progress_only_auto_continue",
					"session_id", r.session.SessionID,
					"iteration", r.currentIteration,
					"attempt", progressOnlyContinuations,
				)
				continue
```

After successful tool execution, keep the existing reset:

```go
		progressOnlyContinuations = 0
```

Do not append `transientProviderMessages` to `summary`, `session.Messages`, or the `SessionRepository`.

- [x] **Step 5: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/runtime -run 'TestRunTurnDoesNotPersistProgressOnlyContinuationPrompt|TestRunTurnAutoContinuationCanExecuteToolUse' -count=1
```

Expected: PASS.

- [x] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/runtime/conversation.go go/internal/runtime/conversation_test.go && git commit -m "test: cover transient compaction continuation prompts"
```

---

### Task 3: Explicit bounded-continuation failure diagnostic

**Files:**
- Modify: `go/internal/runtime/conversation.go:592-606`
- Test: `go/internal/runtime/conversation_test.go`

- [x] **Step 1: Write failing bounded-failure test**

Add this test to `go/internal/runtime/conversation_test.go`:

```go
func TestRunTurnProgressOnlyContinuationLimitReturnsExplicitCompactionDiagnostic(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		writeSSE(t, w,
			`{"choices":[{"delta":{"content":"I'll inspect the code now."},"finish_reason":"stop"}]}`,
			`[DONE]`,
		)
	}))
	defer server.Close()

	sess := session.New()
	largePriorContext := strings.Repeat("large local transcript context line\n", defaultTextContextBudgetTokens*5)
	if err := sess.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock(largePriorContext)})); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	rt := New(sess, newLocalOpenAICompatibleChatConversationTestClient(t, server.URL), WithMaxIterations(5))

	summary, err := rt.RunTurn(context.Background(), "continue after compaction")
	if err == nil {
		t.Fatal("RunTurn error = nil, want explicit continuation-limit diagnostic")
	}
	if !strings.Contains(err.Error(), "Context was compacted") || !strings.Contains(err.Error(), "retry attempts") {
		t.Fatalf("RunTurn error = %q, want context compaction continuation diagnostic", err.Error())
	}
	if summary == nil || len(summary.AssistantMessages) != maxProgressOnlyAutoContinuations+1 {
		t.Fatalf("assistant messages = %d, want %d", len(summary.AssistantMessages), maxProgressOnlyAutoContinuations+1)
	}
	if got := requests.Load(); got != int32(maxProgressOnlyAutoContinuations+1) {
		t.Fatalf("provider requests = %d, want %d", got, maxProgressOnlyAutoContinuations+1)
	}
}
```

- [x] **Step 2: Run test to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/runtime -run TestRunTurnProgressOnlyContinuationLimitReturnsExplicitCompactionDiagnostic -count=1
```

Expected: FAIL if the error text is generic, does not mention compaction, or does not mention retry attempts.

- [x] **Step 3: Implement explicit diagnostic text**

In `go/internal/runtime/conversation.go`, replace the current max-progress continuation error construction with:

```go
				if progressOnlyContinuations >= maxProgressOnlyAutoContinuations {
					err := fmt.Errorf("Context was compacted, but the model stopped without continuing the task after %d retry attempts. The last response only described intended work and did not call a tool or provide a final answer.", progressOnlyContinuations)
					r.recordTurnFailed("progress_only_no_tool", r.currentIteration, err.Error())
					r.logError("turn.progress_only_without_tool", err,
						"session_id", r.session.SessionID,
						"iteration", r.currentIteration,
						"continuation_attempts", progressOnlyContinuations,
					)
					return &summary, err
				}
```

- [x] **Step 4: Run bounded-failure test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/runtime -run TestRunTurnProgressOnlyContinuationLimitReturnsExplicitCompactionDiagnostic -count=1
```

Expected: PASS.

- [x] **Step 5: Run focused runtime regression tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/runtime -run 'TestRunTurn.*Compaction|TestRunTurn.*ProgressOnly|TestRunTurn.*Continuation' -count=1
```

Expected: PASS.

- [x] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/runtime/conversation.go go/internal/runtime/conversation_test.go && git commit -m "fix: report bounded compaction continuation failure"
```

---

### Task 4: Web stream does not finish until runtime continuation finishes

**Files:**
- Test: `go/internal/webui/server_test.go:3181-3231`

- [x] **Step 1: Write stream ordering test for delayed done**

Add this test near `TestTurnEndpointStreamsRuntimeEvents` in `go/internal/webui/server_test.go`:

```go
func TestTurnEndpointStreamsCompactionBeforeContinuationDone(t *testing.T) {
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			if input != "continue" {
				t.Fatalf("input = %q, want continue", input)
			}
			emit(tui.BubbleREPLStreamEvent{AutoCompaction: &types.AutoCompactionEvent{
				RemovedMessageCount: 3,
				Reason:              "emergency",
				BeforeTokens:        120000,
				AfterTokens:         32000,
			}})
			emit(tui.BubbleREPLStreamEvent{Text: "I'll inspect the code now."})
			emit(tui.BubbleREPLStreamEvent{Tool: &tui.BubbleREPLToolBlock{
				ToolUseID: "tool-1",
				Name:      "read_file",
				Input:     `{"path":"/repo/main.go"}`,
				Running:   true,
			}})
			emit(tui.BubbleREPLStreamEvent{Tool: &tui.BubbleREPLToolBlock{
				ToolUseID: "tool-1",
				Name:      "read_file",
				Output:    "package main",
			}})
			emit(tui.BubbleREPLStreamEvent{Text: "Final answer after continuation."})
			return tui.BubbleREPLSubmitResult{Output: "Final answer after continuation."}, nil
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(`{"input":"continue"}`))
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
	compactionIdx, toolIdx, doneIdx := -1, -1, -1
	for i, event := range events {
		switch event.Type {
		case "compaction":
			compactionIdx = i
		case "tool":
			if toolIdx == -1 {
				toolIdx = i
			}
		case "done":
			doneIdx = i
		}
	}
	if compactionIdx == -1 || toolIdx == -1 || doneIdx == -1 {
		t.Fatalf("missing compaction/tool/done events: %#v", events)
	}
	if !(compactionIdx < toolIdx && toolIdx < doneIdx) {
		t.Fatalf("event order compaction=%d tool=%d done=%d, want compaction before continuation tool before done", compactionIdx, toolIdx, doneIdx)
	}
}
```

- [x] **Step 2: Write error stream serialization test**

Add this test below the ordering test:

```go
func TestTurnEndpointStreamsExplicitCompactionContinuationFailure(t *testing.T) {
	failure := "Context was compacted, but the model stopped without continuing the task after 2 retry attempts."
	handler := NewHandler(Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			emit(tui.BubbleREPLStreamEvent{AutoCompaction: &types.AutoCompactionEvent{
				Reason:       "emergency",
				BeforeTokens: 120000,
				AfterTokens:  32000,
			}})
			return tui.BubbleREPLSubmitResult{Output: failure}, errors.New(failure)
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/turn", bytes.NewBufferString(`{"input":"continue"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want streaming 200 with terminal error event: %s", rec.Code, rec.Body.String())
	}

	var errEvent *streamEvent
	if err := scanNDJSON(strings.NewReader(rec.Body.String()), func(event streamEvent) error {
		if event.Type == "error" {
			errEvent = &event
		}
		return nil
	}); err != nil {
		t.Fatalf("scan stream: %v", err)
	}
	if errEvent == nil {
		t.Fatalf("missing error event in stream: %s", rec.Body.String())
	}
	if !strings.Contains(errEvent.Error, "Context was compacted") || !strings.Contains(errEvent.Error, "retry attempts") {
		t.Fatalf("error event = %#v, want explicit compaction continuation diagnostic", errEvent)
	}
}
```

- [x] **Step 3: Run webui tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/webui -run 'TestTurnEndpointStreamsCompactionBeforeContinuationDone|TestTurnEndpointStreamsExplicitCompactionContinuationFailure' -count=1
```

Expected: PASS if `/api/turn` already serializes stream events in emit order and terminal errors as `error` events. If it fails because `errors` or `types` is not imported, add the imports to `go/internal/webui/server_test.go`:

```go
import (
	"errors"
	// existing imports...
	"github.com/autobytaste/taste-code/go/internal/types"
)
```

- [ ] **Step 4: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/webui/server_test.go && git commit -m "test: cover compaction continuation turn stream"
```

---

### Task 5: Flutter displays compaction as continuing activity and explicit failures

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart:57-240`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart:241-460`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [x] **Step 1: Write widget test for active compaction continuing status**

Add this test to `clients/flutter/tastecode_ui/test/widget_test.dart` near existing turn-stream widget tests:

```dart
testWidgets('compaction event shows continuing activity before done', (tester) async {
  final client = _StreamingTurnClient(events: [
    {'type': 'start'},
    {
      'type': 'compaction',
      'compaction': {
        'reason': 'emergency',
        'beforeTokens': 120000,
        'afterTokens': 32000,
        'removedMessageCount': 3,
      },
    },
    {'type': 'text', 'text': 'Final answer after continuation.'},
    {
      'type': 'done',
      'result': {'output': 'Final answer after continuation.'},
    },
  ]);
  await pumpDesktopTasteCodeApp(
    tester,
    api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
  );

  await enterPromptAndSend(tester, 'Continue after compaction');
  await pumpUiTick(tester);

  expect(find.textContaining('context compacted'), findsWidgets);
  expect(find.text('Final answer after continuation.'), findsWidgets);
});
```

If the local test helpers use different names, use the existing helpers in the same file for pumping the app and submitting a prompt; keep the event payload and expectations unchanged.

- [x] **Step 2: Write widget test for explicit continuation failure**

Add this test below the compaction status test:

```dart
testWidgets('compaction continuation failure is rendered explicitly', (tester) async {
  const message =
      'Context was compacted, but the model stopped without continuing the task after 2 retry attempts.';
  final client = _StreamingTurnClient(events: [
    {'type': 'start'},
    {
      'type': 'compaction',
      'compaction': {
        'reason': 'emergency',
        'beforeTokens': 120000,
        'afterTokens': 32000,
      },
    },
    {'type': 'error', 'error': message},
  ]);
  await pumpDesktopTasteCodeApp(
    tester,
    api: TasteCodeApi(baseUrl: 'http://runtime.test', client: client),
  );

  await enterPromptAndSend(tester, 'Continue after compaction');
  await pumpUiTick(tester);

  expect(find.textContaining('Context was compacted'), findsWidgets);
  expect(find.textContaining('retry attempts'), findsWidgets);
});
```

- [x] **Step 3: Run widget tests to verify failure if status is missing**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'compaction event shows continuing activity before done'
```

Expected: FAIL if active compaction does not update visible status/activity, or PASS if current active-message text is already visible enough.

- [x] **Step 4: Update active and inactive compaction handling**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`, keep inactive compaction status as continuing work by ensuring the existing inactive branch says `compacting context` and remains running when the chat has live work:

```dart
      case 'compaction':
        final compaction = event.compaction;
        if (compaction != null) {
          _ensureAssistantForChat(chat).appendText(
            '\n[context compacted: ${compaction.afterTokens} tokens; continuing...]\n',
          );
        }
        summary = withStatus(
          'compacting context; continuing',
          running: chat.hasLiveWork,
          waiting: false,
          preview: '[context compacted; continuing]',
        );
        break;
```

In the active `_applyEventToChat` compaction branch, set status and use the same visible activity text:

```dart
        case 'compaction':
          final compaction = event.compaction;
          if (compaction != null) {
            _ensureAssistantForChat(chat).appendText(
              '\n[context compacted: ${compaction.afterTokens} tokens; continuing...]\n',
            );
          }
          chat.status = 'compacting context; continuing';
          break;
```

Keep error handling unchanged except for preserving explicit text through the existing branch:

```dart
        case 'error':
          _applyActiveErrorEventToChat(chat, event);
          break;
```

Do not add client-side hidden resubmission logic.

- [x] **Step 5: Run Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'compaction'
```

Expected: PASS for the two new compaction tests and any existing compaction/provider model tests selected by the filter.

- [ ] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code && git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart clients/flutter/tastecode_ui/test/widget_test.dart && git commit -m "fix: show compaction continuation status in UI"
```

---

### Task 6: Full regression and final verification

**Files:**
- Verify: `go/internal/runtime/conversation.go`
- Verify: `go/internal/webui/server_test.go`
- Verify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`

- [x] **Step 1: Run focused Go runtime and webui tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/runtime ./go/internal/webui -run 'Compaction|ProgressOnly|Continuation|TurnEndpointStreams' -count=1
```

Expected: PASS.

- [x] **Step 2: Run broader Go tests for impacted packages**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && go test ./go/internal/runtime ./go/internal/tastecodeapp ./go/internal/webui -count=1
```

Expected: PASS.

- [x] **Step 3: Run Flutter model and widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/widget_test.dart
```

Expected: PASS.

- [x] **Step 4: Inspect final diff**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git diff --stat && git diff -- go/internal/runtime/conversation.go go/internal/runtime/conversation_test.go go/internal/webui/server_test.go clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart clients/flutter/tastecode_ui/test/widget_test.dart
```

Expected: Diff only covers runtime continuation, tests, web stream regression tests, and Flutter compaction status rendering.

- [ ] **Step 5: Final commit**

If previous task commits were not made separately, create one final commit:

```bash
cd /Users/dev/autobytaste/taste-code && git add go/internal/runtime/conversation.go go/internal/runtime/conversation_test.go go/internal/webui/server_test.go clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart clients/flutter/tastecode_ui/test/widget_test.dart && git commit -m "fix: continue sessions after auto-compaction"
```

Expected: Commit succeeds.

---

## Self-Review

**Spec coverage:**
- Runtime continuation after auto-compaction: Tasks 1-3.
- Synthetic continuation is not visible user history: Task 2.
- Tool work resumes after continuation: Task 2.
- Bounded continuation limit with explicit reason: Task 3.
- Web stream does not report successful done too early: Task 4.
- Flutter shows compaction activity and explicit failures: Task 5.
- Existing behavior around provider errors/tool errors is preserved by only continuing after progress-only text with no tool calls.

**Placeholder scan:** No `TBD`, generic `TODO`, or unspecified test instructions remain. Each code-changing step includes concrete code or an exact verification command.

**Type consistency:** The plan uses existing names visible in the codebase: `ConversationRuntime`, `progressOnlyContinuationPrompt`, `maxProgressOnlyAutoContinuations`, `types.AutoCompactionEvent`, `tui.BubbleREPLStreamEvent`, `RuntimeEvent`, `event.compaction`, and `chat.status`.
