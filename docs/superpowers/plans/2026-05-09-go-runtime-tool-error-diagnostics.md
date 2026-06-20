# Go Runtime Tool Error Diagnostics Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:executing-plans to implement this plan task-by-task. Follow the checklist in order, run the named tests after each task, and commit only when a task's tests pass.

**Goal:** Record failed Go runtime tool executions to local per-session diagnostics artifacts, group recurring failures by tool + normalized error fingerprint, and expose a CLI command to inspect grouped issues.

**Architecture:** Add a focused `ToolErrorDiagnosticsRecorder` in `go/internal/runtime`, wire it into `ConversationRuntime.executeTool` only on actual `executeToolCall` errors, enable it from REPL/prompt runtime construction, and add a small CLI action (`tastecode diagnostics [session-id]` / `--session`) that reads `.tastecode/diagnostics/<session-id>/issues.json`. Diagnostics are best-effort, local-only, mutex-protected, and never change the model-visible tool result.

**Tech Stack:** Go runtime, Go CLI parser/main command, JSONL/JSON filesystem persistence, existing `go test` suites.

---

## File structure

- Add: `go/internal/runtime/tool_error_diagnostics.go`
  - Define raw event, issue summary, recorder options, normalization/fingerprinting, JSONL append, and `issues.json` update logic.
- Add: `go/internal/runtime/tool_error_diagnostics_test.go`
  - Component tests for raw event append, issue grouping, normalization, raw preservation, concurrency, and best-effort write failure behavior.
- Modify: `go/internal/runtime/conversation.go`
  - Add optional recorder field/option, plugin metadata result for `executeToolCall`, and recording on tool execution errors.
- Modify: `go/internal/runtime/conversation_test.go`
  - Runtime tests for recording errors and not recording success/permission/hook/AutoByTaste denials.
- Modify: `go/internal/cli/args.go`
  - Add `Diagnostics` CLI action and parse `diagnostics`, `diagnostics <session-id>`, and `diagnostics --session <session-id>`.
- Modify: `go/internal/cli/args_test.go`
  - Parser coverage for diagnostics command and help alias handling.
- Modify: `go/internal/cli/help.go`
  - Add diagnostics to help text/topic list if local help topics are enumerated there.
- Modify: `go/cmd/tastecode/main.go`
  - Wire runtime recorder options in REPL/prompt construction and implement `runDiagnostics` CLI output.
- Modify: `go/cmd/tastecode/main_test.go`
  - CLI command output tests for existing/missing diagnostics and no raw input/output in human-readable mode.

---

### Task 1: Add recorder data model and first-event persistence

**Files:**
- Add: `go/internal/runtime/tool_error_diagnostics.go`
- Add tests: `go/internal/runtime/tool_error_diagnostics_test.go`

- [ ] **Step 1: Add failing component test for first failed event**

Create `go/internal/runtime/tool_error_diagnostics_test.go` with a test like:

```go
func TestToolErrorDiagnosticsRecorderRecordsFirstFailure(t *testing.T) {
	root := t.TempDir()
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{
		WorkspaceRoot: root,
		SessionID:     "session-test",
	})

	err := recorder.RecordToolFailure(ToolErrorDiagnosticEvent{
		ToolUseID:     "toolu_123",
		Iteration:     2,
		ToolName:      "bash",
		Input:         `{"command":"false"}`,
		RawOutput:     "partial",
		FailureOutput: "exit status 1",
		Error:         "exit status 1",
		DurationMs:    42,
		PluginTool:    boolPtr(false),
	})
	if err != nil {
		t.Fatalf("record failure: %v", err)
	}

	eventsPath := filepath.Join(root, ".tastecode", "diagnostics", "session-test", "events.jsonl")
	data, err := os.ReadFile(eventsPath)
	if err != nil {
		t.Fatalf("read events: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("events lines = %d, want 1: %s", len(lines), data)
	}
	var raw ToolErrorDiagnosticEvent
	if err := json.Unmarshal([]byte(lines[0]), &raw); err != nil {
		t.Fatalf("event is invalid json: %v", err)
	}
	if raw.SessionID != "session-test" || raw.ToolName != "bash" || raw.Input == "" {
		t.Fatalf("unexpected raw event: %#v", raw)
	}

	issues := readToolDiagnosticsSummaryForTest(t, root, "session-test")
	if issues.TotalEvents != 1 || issues.IssueCount != 1 || len(issues.Issues) != 1 {
		t.Fatalf("unexpected issues summary: %#v", issues)
	}
	if issues.Issues[0].Count != 1 || issues.Issues[0].LatestInput == "" {
		t.Fatalf("unexpected issue: %#v", issues.Issues[0])
	}
}
```

Add local helpers in the test file as needed (`boolPtr`, `readToolDiagnosticsSummaryForTest`).

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run TestToolErrorDiagnosticsRecorderRecordsFirstFailure -count=1
```

Expected: FAIL because recorder types/functions do not exist.

- [ ] **Step 3: Implement recorder model and first-event write**

Add `go/internal/runtime/tool_error_diagnostics.go` containing:

- `ToolErrorDiagnosticsOptions` with `WorkspaceRoot`, `SessionID`, optional `Now func() time.Time`, and optional `Logger *logger.Logger`.
- `ToolErrorDiagnosticsRecorder` with options, `mu sync.Mutex`, and `sequence uint64`.
- `ToolErrorDiagnosticEvent` matching the approved spec fields:
  - `session_id`, `tool_use_id`, `iteration`, `sequence`, `timestamp`, `source`, `workspace_root`, `tool_name`, `canonical_tool_name`, `input`, `raw_output`, `failure_output`, `error`, `duration_ms`, `normalized_error`, `fingerprint`, optional `plugin_tool`, optional `error_category`.
- `ToolErrorDiagnosticsSummary` with `session_id`, `workspace_root`, `updated_at`, `total_events`, `issue_count`, `issues`.
- `ToolErrorDiagnosticIssue` with spec fields: `fingerprint`, `tool_name`, `canonical_tool_name`, `normalized_error`, `first_seen`, `last_seen`, `count`, `latest_event_sequence`, `latest_error`, `latest_input`, `latest_output`, `examples`.
- `NewToolErrorDiagnosticsRecorder(opts ToolErrorDiagnosticsOptions) *ToolErrorDiagnosticsRecorder`.
- `RecordToolFailure(event ToolErrorDiagnosticEvent) error`.
- Path helpers:
  - directory: `filepath.Join(workspaceRoot, ".tastecode", "diagnostics", sessionID)`
  - events: `<dir>/events.jsonl`
  - summary: `<dir>/issues.json`

Initial implementation should:

1. Lock recorder mutex.
2. Fill defaults: session ID, workspace root, source `conversation_runtime.execute_tool`, timestamp in `time.RFC3339Nano`, sequence, canonical tool name via existing `NormalizeToolName` or `canonicalExecutorToolName` if more appropriate.
3. Compute normalized error and fingerprint.
4. `os.MkdirAll(dir, 0755)`.
5. Append one compact JSON object plus newline to `events.jsonl` using `os.OpenFile(..., os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)`.
6. Read existing `issues.json` if present; otherwise start a new summary.
7. Upsert issue by fingerprint, preserving `first_seen`, incrementing `count`, updating latest fields, and appending the event sequence to `examples`.
8. Set `total_events`, `issue_count`, and `updated_at`.
9. Write `issues.json` atomically enough for v1: marshal indented JSON to a temp file in the same directory, then `os.Rename`.

Keep `examples` bounded to the latest 10 sequences to avoid unbounded growth in summaries.

- [ ] **Step 4: Run first-event test**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run TestToolErrorDiagnosticsRecorderRecordsFirstFailure -count=1
```

Expected: PASS.

---

### Task 2: Implement grouping, normalization, and concurrency coverage

**Files:**
- Modify: `go/internal/runtime/tool_error_diagnostics.go`
- Modify tests: `go/internal/runtime/tool_error_diagnostics_test.go`

- [ ] **Step 1: Add failing tests for grouping and volatile normalization**

Add tests covering:

1. Two `bash` failures with `exit status 1` and `exit status 2` group into one issue whose normalized error is `exit status <number>`.
2. Same error text for different tools creates separate issues.
3. Errors containing the workspace root, session ID, UUID/long hex, ISO-like timestamps, and durations normalize volatile pieces to placeholders.
4. Raw `events.jsonl` still preserves original exact input/output/error.

Recommended test names:

```go
func TestToolErrorDiagnosticsRecorderGroupsVolatileFailures(t *testing.T)
func TestToolErrorDiagnosticsRecorderSeparatesDifferentTools(t *testing.T)
func TestNormalizeToolErrorRemovesVolatileDetails(t *testing.T)
func TestToolErrorDiagnosticsRecorderPreservesRawEventFields(t *testing.T)
```

- [ ] **Step 2: Add failing concurrency test**

Add a test that starts 20 goroutines, all calling `RecordToolFailure`, then verifies:

- `events.jsonl` has 20 lines.
- `issues.json.total_events == 20`.
- No duplicate `sequence` values in raw events.
- Grouped count is 20 when all errors normalize to the same fingerprint.

- [ ] **Step 3: Run tests to verify failures**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run 'TestToolErrorDiagnosticsRecorder|TestNormalizeToolError' -count=1
```

Expected: FAIL until normalization and concurrency details are complete.

- [ ] **Step 4: Implement normalization helpers**

In `tool_error_diagnostics.go`, add helpers such as:

```go
func normalizeToolError(errText, workspaceRoot, sessionID string) string
func toolErrorFingerprint(canonicalToolName, normalizedError string) string
func categorizeToolError(errText string) string
```

Normalization must satisfy the spec at minimum:

- Replace exact workspace-root absolute path with `<workspace>`.
- Replace exact session ID with `<session>`.
- Replace UUID-like strings with `<id>`.
- Replace long hex/alphanumeric IDs with `<id>`.
- Replace ISO/RFC3339-like timestamps with `<timestamp>`.
- Replace duration forms like `123ms`, `1.23s`, `2m3s` with `<duration>`.
- Replace `exit status <digits>` with `exit status <number>`.
- Replace obvious `line <digits>`, `column <digits>`, and `:<line>:<column>` forms with `<number>` placeholders.
- Collapse repeated whitespace and trim.

Do not normalize raw event fields except `normalized_error` and `fingerprint`.

- [ ] **Step 5: Run recorder test subset**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run 'TestToolErrorDiagnosticsRecorder|TestNormalizeToolError' -count=1
```

Expected: PASS.

---

### Task 3: Wire recorder into `ConversationRuntime.executeTool`

**Files:**
- Modify: `go/internal/runtime/conversation.go`
- Modify tests: `go/internal/runtime/conversation_test.go`

- [ ] **Step 1: Add failing runtime test for tool execution error recording**

Append a test near existing `executeTool` tests in `go/internal/runtime/conversation_test.go`:

```go
func TestConversationRuntimeRecordsToolErrorDiagnostics(t *testing.T) {
	root := t.TempDir()
	sess := session.NewWithWorkspace("session-diagnostics", root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{
		WorkspaceRoot: root,
		SessionID:     sess.SessionID,
	})
	exec := NewStaticToolExecutor().Register("bash", func(input string) (string, error) {
		return "partial output", fmt.Errorf("exit status 1")
	})
	rt := New(sess, nil,
		WithToolExecutor(exec),
		WithToolErrorDiagnostics(recorder),
	)

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		Type:      types.EventToolUse,
		ToolUseID: "toolu_diag",
		ToolName:  "bash",
		ToolInput: `{"command":"false"}`,
	}, nil)
	if err != nil {
		t.Fatalf("executeTool returned error: %v", err)
	}
	blocks := result.ToolResults()
	if len(blocks) != 1 || !blocks[0].IsError {
		t.Fatalf("expected model-visible tool error, got %#v", result)
	}

	issues := readToolDiagnosticsSummaryForTest(t, root, sess.SessionID)
	if issues.TotalEvents != 1 || len(issues.Issues) != 1 {
		t.Fatalf("unexpected diagnostics: %#v", issues)
	}
	if issues.Issues[0].ToolName != "bash" || issues.Issues[0].LatestOutput == "" {
		t.Fatalf("unexpected issue: %#v", issues.Issues[0])
	}
}
```

Adjust `session.NewWithWorkspace` if the exact constructor differs; use the same session constructors already present in `conversation_test.go`.

- [ ] **Step 2: Add failing runtime negative tests**

Add tests for:

- Successful tool calls do not create `.tastecode/diagnostics/<session-id>/issues.json`.
- Permission denied result does not create diagnostics.
- Hook cancel/deny/fail result does not create diagnostics.
- AutoByTaste gate block does not create diagnostics.
- Recorder write failure does not change model-visible tool result.

Use test names:

```go
func TestConversationRuntimeDoesNotRecordSuccessfulToolDiagnostics(t *testing.T)
func TestConversationRuntimeDoesNotRecordPermissionDeniedDiagnostics(t *testing.T)
func TestConversationRuntimeDoesNotRecordHookDeniedDiagnostics(t *testing.T)
func TestConversationRuntimeDoesNotRecordAutoByTasteGateDiagnostics(t *testing.T)
func TestConversationRuntimeDiagnosticsFailureDoesNotChangeToolResult(t *testing.T)
```

For recorder write failure, configure a recorder with an unwritable/bad `WorkspaceRoot` or add an injectable test recorder interface in Step 3 if simpler.

- [ ] **Step 3: Run tests to verify failures**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run 'TestConversationRuntime.*Diagnostics' -count=1
```

Expected: FAIL because runtime option/field is missing.

- [ ] **Step 4: Add optional recorder field and option**

In `go/internal/runtime/conversation.go`:

- Add field to `ConversationRuntime` near `sessionTracer`:

```go
	toolErrorDiagnostics *ToolErrorDiagnosticsRecorder
```

- Add option near `WithSessionTracer`:

```go
func WithToolErrorDiagnostics(recorder *ToolErrorDiagnosticsRecorder) Option {
	return func(r *ConversationRuntime) { r.toolErrorDiagnostics = recorder }
}
```

- If testability needs an interface, define:

```go
type ToolErrorDiagnostics interface {
	RecordToolFailure(ToolErrorDiagnosticEvent) error
}
```

and store the interface. Use the concrete recorder constructor in production.

- [ ] **Step 5: Return plugin metadata from `executeToolCall`**

Change:

```go
func (r *ConversationRuntime) executeToolCall(ctx context.Context, toolName string, input string) (string, error)
```

to return metadata:

```go
type toolExecutionMetadata struct {
	PluginTool bool
}

func (r *ConversationRuntime) executeToolCall(ctx context.Context, toolName string, input string) (string, toolExecutionMetadata, error)
```

Implementation:

- If matched plugin tool: `return tool.Execute(input)` rewritten as `output, err := tool.Execute(input); return output, toolExecutionMetadata{PluginTool: true}, err`.
- Built-in executor path returns `PluginTool: false`.

Update the single call site in `executeTool`.

- [ ] **Step 6: Record only actual executor/plugin errors**

In `executeTool`, after:

```go
output, meta, err := r.executeToolCall(ctx, tu.ToolName, effectiveInput)
```

and after computing `failureOutput := repairableToolFailureOutput(output, err)`, call a helper before post-failure hooks mutate the output:

```go
r.recordToolErrorDiagnostics(ToolErrorDiagnosticEvent{
	ToolUseID:     tu.ToolUseID,
	Iteration:     r.currentIteration,
	ToolName:      tu.ToolName,
	Input:         effectiveInput,
	RawOutput:     output,
	FailureOutput: failureOutput,
	Error:         err.Error(),
	DurationMs:    time.Since(started).Milliseconds(),
	PluginTool:    &meta.PluginTool,
})
```

Add helper:

```go
func (r *ConversationRuntime) recordToolErrorDiagnostics(event ToolErrorDiagnosticEvent) {
	if r == nil || r.toolErrorDiagnostics == nil {
		return
	}
	if err := r.toolErrorDiagnostics.RecordToolFailure(event); err != nil {
		r.logError("tool.diagnostics_record_failed", err,
			"session_id", r.session.SessionID,
			"tool_name", event.ToolName,
		)
	}
}
```

This placement ensures permission denials, hook denials/cancels, and AutoByTaste blocks remain out of scope.

- [ ] **Step 7: Run runtime tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run 'TestConversationRuntime.*Diagnostics|TestToolErrorDiagnosticsRecorder|TestNormalizeToolError' -count=1
```

Expected: PASS.

---

### Task 4: Enable diagnostics recorder in REPL and prompt runtime construction

**Files:**
- Modify: `go/cmd/tastecode/main.go`
- Optionally tests: existing runtime tests or focused command helper tests if construction is extracted

- [ ] **Step 1: Locate both runtime construction paths**

Use:

```bash
cd /Users/dev/autobytaste/taste-code
grep -n "runtimepkg.New(sess" -n go/cmd/tastecode/main.go
```

At minimum, wire the recorder in the interactive REPL path near existing `traceOptions` setup around `main.go` line ~1745. Also wire the one-shot prompt path if it constructs a `ConversationRuntime` separately.

- [ ] **Step 2: Add a small helper for production options**

In `go/cmd/tastecode/main.go`, add a helper near other runtime-option helpers:

```go
func toolErrorDiagnosticsRuntimeOption(cwd string, sess *session.Session) runtimepkg.Option {
	workspaceRoot := cwd
	if sess != nil && sess.WorkspaceRoot() != "" {
		workspaceRoot = sess.WorkspaceRoot()
	}
	return runtimepkg.WithToolErrorDiagnostics(runtimepkg.NewToolErrorDiagnosticsRecorder(runtimepkg.ToolErrorDiagnosticsOptions{
		WorkspaceRoot: workspaceRoot,
		SessionID:     sess.SessionID,
		Logger:        logger.Default(),
	}))
}
```

Guard nils if the session type exposes fields differently.

- [ ] **Step 3: Append the option when constructing runtimes**

In REPL runtime construction:

```go
runtimeOptions := replRuntimeOptions(...)
runtimeOptions = append(runtimeOptions, toolErrorDiagnosticsRuntimeOption(cwd, sess))
runtimeOptions = append(runtimeOptions, traceOptions...)
rt := runtimepkg.New(sess, client, runtimeOptions...)
```

In prompt runtime construction, append the same option before `runtimepkg.New`.

Diagnostics should always be enabled locally; no feature flag is required by the approved spec.

- [ ] **Step 4: Run broad command/runtime tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime ./cmd/tastecode -run 'Diagnostics|Prompt|Repl|Runtime' -count=1
```

Expected: PASS.

---

### Task 5: Add CLI parser action for `diagnostics`

**Files:**
- Modify: `go/internal/cli/args.go`
- Modify tests: `go/internal/cli/args_test.go`
- Modify: `go/internal/cli/help.go`

- [ ] **Step 1: Add failing parser tests**

In `go/internal/cli/args_test.go`, add tests:

```go
func TestParseArgsDiagnostics(t *testing.T) {
	action, err := ParseArgs([]string{"diagnostics"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	d, ok := action.(*Diagnostics)
	if !ok {
		t.Fatalf("action = %T, want *Diagnostics", action)
	}
	if d.SessionID != "" {
		t.Fatalf("SessionID = %q, want empty", d.SessionID)
	}
}

func TestParseArgsDiagnosticsSessionPositional(t *testing.T) {
	action, err := ParseArgs([]string{"diagnostics", "session-123"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	d := action.(*Diagnostics)
	if d.SessionID != "session-123" {
		t.Fatalf("SessionID = %q", d.SessionID)
	}
}

func TestParseArgsDiagnosticsSessionFlag(t *testing.T) {
	action, err := ParseArgs([]string{"diagnostics", "--session", "session-123"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	d := action.(*Diagnostics)
	if d.SessionID != "session-123" {
		t.Fatalf("SessionID = %q", d.SessionID)
	}
}
```

Also add error tests for missing `--session` value and too many positional args.

- [ ] **Step 2: Run tests to verify failures**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/cli -run Diagnostics -count=1
```

Expected: FAIL because `Diagnostics` action does not exist.

- [ ] **Step 3: Implement action and parser**

In `go/internal/cli/args.go`:

- Add action type near `Doctor`:

```go
type Diagnostics struct {
	SessionID    string
	OutputFormat OutputFormat
}

func (*Diagnostics) isCliAction() {}
```

- Include `"diagnostics"` in `isLocalHelpSubcommand` if adding a help topic.
- Include `"diagnostics"` in `isSubcommand`.
- In the main subcommand switch add:

```go
case "diagnostics":
	return parseDiagnosticsArgs(rest[1:], outputFormat)
```

- Implement:

```go
func parseDiagnosticsArgs(args []string, outputFormat OutputFormat) (CliAction, error) {
	var sessionID string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--session":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("missing value for --session")
			}
			sessionID = args[i+1]
			i++
		case "--json":
			outputFormat = OutputJSON
		default:
			if strings.HasPrefix(args[i], "-") {
				return nil, fmtUnknownOption(args[i])
			}
			if sessionID != "" {
				return nil, fmt.Errorf("diagnostics accepts at most one session id")
			}
			sessionID = args[i]
		}
	}
	return &Diagnostics{SessionID: sessionID, OutputFormat: outputFormat}, nil
}
```

`--json` is optional in the spec but cheap here because parser already has `OutputJSON`.

- [ ] **Step 4: Update help text**

In `go/internal/cli/help.go`, add `diagnostics` to the local command list and add a short help topic if the file has topic-specific rendering.

Suggested copy:

```text
Diagnostics:
  tastecode diagnostics [session-id]
  tastecode diagnostics --session <session-id>

Inspect grouped failed tool-call diagnostics stored under .tastecode/diagnostics/.
```

- [ ] **Step 5: Run CLI tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/cli -run 'Diagnostics|Help' -count=1
```

Expected: PASS.

---

### Task 6: Implement `tastecode diagnostics` command output

**Files:**
- Modify: `go/cmd/tastecode/main.go`
- Modify tests: `go/cmd/tastecode/main_test.go`

- [ ] **Step 1: Add failing command-output tests**

In `go/cmd/tastecode/main_test.go`, add tests for a helper function rather than full `main()`:

```go
func TestRunDiagnosticsPrintsGroupedIssues(t *testing.T) {
	tmpDir := t.TempDir()
	origWd, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil { t.Fatal(err) }
	defer os.Chdir(origWd)

	writeDiagnosticsSummaryForTest(t, tmpDir, "session-1", runtimepkg.ToolErrorDiagnosticsSummary{
		SessionID:     "session-1",
		WorkspaceRoot: tmpDir,
		UpdatedAt:     "2026-05-09T12:00:00Z",
		TotalEvents:   2,
		IssueCount:    1,
		Issues: []runtimepkg.ToolErrorDiagnosticIssue{{
			Fingerprint:        "bash:exit status <number>",
			ToolName:           "bash",
			CanonicalToolName:  "bash",
			NormalizedError:    "exit status <number>",
			FirstSeen:          "2026-05-09T11:00:00Z",
			LastSeen:           "2026-05-09T12:00:00Z",
			Count:              2,
			LatestEventSequence: 1,
			LatestError:        "exit status 1",
			LatestInput:        `{"command":"secret"}`,
			LatestOutput:       "raw secret output",
		}},
	})

	output := captureStdout(func() { runDiagnostics("session-1", cli.OutputText) }, t)
	for _, want := range []string{"Tool Error Diagnostics", "session-1", "bash", "2", "exit status 1", "events.jsonl"} {
		if !strings.Contains(output, want) { t.Fatalf("missing %q in %s", want, output) }
	}
	if strings.Contains(output, "secret") || strings.Contains(output, "raw secret output") {
		t.Fatalf("human diagnostics output should not include raw input/output: %s", output)
	}
}
```

Add tests:

```go
func TestRunDiagnosticsMissingSessionPrintsHelpfulMessage(t *testing.T)
func TestRunDiagnosticsWithoutSessionListsAvailableSessions(t *testing.T)
func TestRunDiagnosticsJSONPrintsSummary(t *testing.T)
```

- [ ] **Step 2: Run command tests to verify failures**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./cmd/tastecode -run Diagnostics -count=1
```

Expected: FAIL because action/helper is not implemented.

- [ ] **Step 3: Wire action in `main()`**

In `go/cmd/tastecode/main.go`, add switch case near `Doctor`:

```go
case *cli.Diagnostics:
	runDiagnostics(a.SessionID, a.OutputFormat)
```

- [ ] **Step 4: Implement diagnostics helpers**

Add functions near `runDoctor` or other local status commands:

```go
func runDiagnostics(sessionID string, format cli.OutputFormat) {
	cwd, err := os.Getwd()
	if err != nil { ... }
	if strings.TrimSpace(sessionID) == "" {
		printAvailableDiagnosticSessions(cwd, format)
		return
	}
	summary, path, err := loadDiagnosticsSummary(cwd, sessionID)
	if err != nil {
		// Helpful text, non-panic. Existing tests can assert text.
		fmt.Printf("No diagnostics found for session %s\n", sessionID)
		fmt.Printf("Expected: %s\n", path)
		return
	}
	if format == cli.OutputJSON {
		_ = json.NewEncoder(os.Stdout).Encode(summary)
		return
	}
	printDiagnosticsSummary(summary, path)
}
```

Helpers:

- `diagnosticsRoot(cwd string) string` => `filepath.Join(cwd, ".tastecode", "diagnostics")`.
- `loadDiagnosticsSummary(cwd, sessionID string) (runtimepkg.ToolErrorDiagnosticsSummary, string, error)`.
- `availableDiagnosticSessions(cwd string) ([]string, error)` reads directories containing `issues.json`, sorted by directory mod time descending if convenient, otherwise lexicographic.
- `printAvailableDiagnosticSessions(cwd string, format cli.OutputFormat)`:
  - JSON: print `{ "kind": "diagnostics_sessions", "sessions": [...] }`.
  - Text: print available IDs and `Run: tastecode diagnostics <session-id>`.
- `printDiagnosticsSummary(summary, issuesPath string)`:
  - Print title, session, workspace, totals, updated time.
  - For each issue print fingerprint/tool/count/first/last/latest error.
  - Print raw events path: sibling `events.jsonl`.
  - Do **not** print `LatestInput` or `LatestOutput` in text mode.

- [ ] **Step 5: Run command tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./cmd/tastecode -run Diagnostics -count=1
```

Expected: PASS.

---

### Task 7: Full verification and cleanup

**Files:** all modified Go files

- [ ] **Step 1: Format Go code**

```bash
cd /Users/dev/autobytaste/taste-code/go
gofmt -w internal/runtime/tool_error_diagnostics.go internal/runtime/tool_error_diagnostics_test.go internal/runtime/conversation.go internal/runtime/conversation_test.go internal/cli/args.go internal/cli/args_test.go internal/cli/help.go cmd/tastecode/main.go cmd/tastecode/main_test.go
```

- [ ] **Step 2: Run focused test suites**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime ./internal/cli ./cmd/tastecode -run 'Diagnostics|ToolError|ConversationRuntime.*Diagnostics|Help' -count=1
```

Expected: PASS.

- [ ] **Step 3: Run broader Go tests for touched packages**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime ./internal/cli ./cmd/tastecode -count=1
```

Expected: PASS.

- [ ] **Step 4: Manual smoke test with a failing tool**

From a disposable workspace or with a controlled prompt, run a one-shot prompt that triggers a failing allowed tool. Example shape:

```bash
cd /Users/dev/autobytaste/taste-code/go
go run ./cmd/tastecode prompt 'Use bash to run: false'
```

Then inspect:

```bash
find .tastecode/diagnostics -maxdepth 2 -type f -print
# choose the session id, then:
go run ./cmd/tastecode diagnostics <session-id>
```

Expected:

- `events.jsonl` contains one raw failed tool event.
- `issues.json` contains one grouped issue.
- CLI text output lists the issue and raw events path without printing raw input/output.

- [ ] **Step 5: Confirm diagnostics artifacts are ignored/untracked**

```bash
cd /Users/dev/autobytaste/taste-code
git status --short -- .tastecode go/.tastecode
```

Expected: no new tracked diagnostics artifacts. If `.tastecode/diagnostics` appears as untracked, add or verify an ignore rule before committing.

- [ ] **Step 6: Final full package test if time permits**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./... -count=1
```

Expected: PASS or only known unrelated failures documented in the final response.

---

## Acceptance criteria checklist

- [ ] Failed `executeToolCall` results append raw events to `.tastecode/diagnostics/<session-id>/events.jsonl`.
- [ ] `issues.json` groups failures by canonical tool name + normalized error fingerprint.
- [ ] Volatile details are normalized while raw event fields remain exact.
- [ ] Recorder is mutex-protected and passes concurrent recording tests.
- [ ] Permission denials, hook denials/cancels/failures, and AutoByTaste gate blocks do not record diagnostics in v1.
- [ ] Recorder failures are logged/best-effort and do not change model-visible tool results.
- [ ] REPL and prompt runtime construction enable local diagnostics automatically.
- [ ] `tastecode diagnostics [session-id]` prints grouped issues and raw events path.
- [ ] Human-readable CLI diagnostics output does not print full raw input/output by default.
- [ ] Focused Go tests pass for runtime, CLI parser, and command output.
