// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Conversation tool diagnostics, invalidation, deduplication, and parallel execution tests.
package runtime

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestConversationRuntimeRecordsToolErrorDiagnostics verifies the behavior covered by
// conversation runtime records tool error diagnostics.
func TestConversationRuntimeRecordsToolErrorDiagnostics(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	sess := session.New().WithWorkspaceRoot(root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{
		WorkspaceRoot: root,
		SessionID:     sess.SessionID,
	})
	rt := New(sess, nil,
		WithToolExecutor(fakeToolExecutor{output: "partial output", err: fmt.Errorf("exit status 1")}),
		WithToolErrorDiagnostics(recorder),
	)

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		Type:      types.EventToolUse,
		ToolUseID: "toolu_diag",
		ToolName:  "bash",
		ToolInput: `{"command":"false"}`,
	}, NewHookAbortSignal())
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

// TestConversationRuntimeDoesNotRecordSuccessfulToolDiagnostics verifies the behavior covered
// by conversation runtime does not record successful tool diagnostics.
func TestConversationRuntimeDoesNotRecordSuccessfulToolDiagnostics(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	sess := session.New().WithWorkspaceRoot(root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{WorkspaceRoot: root, SessionID: sess.SessionID})
	rt := New(sess, nil,
		WithToolExecutor(fakeToolExecutor{output: "ok"}),
		WithToolErrorDiagnostics(recorder),
	)

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "read_file",
		ToolInput: `{"path":"a.txt"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	if blocks := result.ToolResults(); len(blocks) != 1 || blocks[0].IsError {
		t.Fatalf("expected successful tool result, got %#v", result)
	}
	assertNoDiagnosticsSummary(t, root, sess.SessionID)
}

// TestConversationRuntimeDoesNotRecordPermissionDeniedDiagnostics verifies the behavior
// covered by conversation runtime does not record permission denied diagnostics.
func TestConversationRuntimeDoesNotRecordPermissionDeniedDiagnostics(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	sess := session.New().WithWorkspaceRoot(root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{WorkspaceRoot: root, SessionID: sess.SessionID})
	rt := New(sess, nil,
		WithPermissionPolicy(NewPermissionPolicy(PermissionReadOnly, nil, nil, nil)),
		WithToolExecutor(fakeToolExecutor{output: "should not run", err: fmt.Errorf("should not record")}),
		WithToolErrorDiagnostics(recorder),
	)

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "write_file",
		ToolInput: `{"path":"a.txt","content":"x"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	if blocks := result.ToolResults(); len(blocks) != 1 || !blocks[0].IsError {
		t.Fatalf("expected permission error tool result, got %#v", result)
	}
	assertNoDiagnosticsSummary(t, root, sess.SessionID)
}

// TestConversationRuntimeDoesNotRecordHookDeniedDiagnostics verifies the behavior covered by
// conversation runtime does not record hook denied diagnostics.
func TestConversationRuntimeDoesNotRecordHookDeniedDiagnostics(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	sess := session.New().WithWorkspaceRoot(root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{WorkspaceRoot: root, SessionID: sess.SessionID})
	rt := New(sess, nil,
		WithHookRunner(staticHookRunner{pre: &HookResult{Deny: true, Messages: []string{"blocked by hook"}}}),
		WithToolExecutor(fakeToolExecutor{output: "should not run", err: fmt.Errorf("should not record")}),
		WithToolErrorDiagnostics(recorder),
	)

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "bash",
		ToolInput: `{"command":"false"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	if blocks := result.ToolResults(); len(blocks) != 1 || !blocks[0].IsError {
		t.Fatalf("expected hook denied tool result, got %#v", result)
	}
	assertNoDiagnosticsSummary(t, root, sess.SessionID)
}

// TestConversationRuntimeDoesNotRecordAutoByTasteGateDiagnostics verifies the behavior covered
// by conversation runtime does not record AutoByTaste gate diagnostics.
func TestConversationRuntimeDoesNotRecordAutoByTasteGateDiagnostics(t *testing.T) {
	root := t.TempDir()
	sess := session.New().WithWorkspaceRoot(root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{WorkspaceRoot: root, SessionID: sess.SessionID})
	rt := New(sess, nil,
		WithPermissionPolicy(NewPermissionPolicy(PermissionReadOnly, nil, nil, nil)),
		WithToolExecutor(fakeToolExecutor{output: "should not run", err: fmt.Errorf("should not record")}),
		WithToolErrorDiagnostics(recorder),
	)
	rt.SetAutoByTastetate(NewBundledBrainstormingAutoByTastetate())

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "write_file",
		ToolInput: `{"path":"docs/AutoByTaste/plans/demo.md","content":"x"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	if blocks := result.ToolResults(); len(blocks) != 1 || !blocks[0].IsError {
		t.Fatalf("expected AutoByTaste gate tool result, got %#v", result)
	}
	assertNoDiagnosticsSummary(t, root, sess.SessionID)
}

// TestConversationRuntimeDiagnosticsFailureDoesNotChangeToolResult verifies the behavior
// covered by conversation runtime diagnostics failure does not change tool result.
func TestConversationRuntimeDiagnosticsFailureDoesNotChangeToolResult(t *testing.T) {
	rt := New(session.New(), nil,
		WithToolExecutor(fakeToolExecutor{output: "partial output", err: fmt.Errorf("exit status 1")}),
		WithToolErrorDiagnostics(failingToolDiagnosticsRecorder{}),
	)

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "bash",
		ToolInput: `{"command":"false"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	blocks := result.ToolResults()
	if len(blocks) != 1 || !blocks[0].IsError {
		t.Fatalf("expected failed tool result, got %#v", result)
	}
	if !strings.Contains(blocks[0].Output, "exit status 1") {
		t.Fatalf("tool output changed after diagnostics failure: %q", blocks[0].Output)
	}
}

// TestExecuteToolInvalidatesPromptContextAfterMutatingTool verifies the behavior covered by
// execute tool invalidates prompt context after mutating tool.
func TestExecuteToolInvalidatesPromptContextAfterMutatingTool(t *testing.T) {
	provider := &invalidatingPromptContextProvider{}
	rt := New(session.New(), nil,
		WithPromptContextProvider(provider),
		WithToolExecutor(fakeToolExecutor{output: "ok"}),
	)
	_, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "write_file",
		ToolInput: `{"path":"a.txt","content":"x"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	if got := atomic.LoadInt32(&provider.invalidations); got != 1 {
		t.Fatalf("expected one invalidation, got %d", got)
	}
}

// TestExecuteToolAllowsAutoByTasteImplementationToolInDangerFullAccess verifies the behavior
// covered by execute tool allows AutoByTaste implementation tool in danger full access.
func TestExecuteToolAllowsAutoByTasteImplementationToolInDangerFullAccess(t *testing.T) {
	rt := New(session.New(), nil,
		WithPermissionPolicy(NewPermissionPolicy(PermissionDangerFull, nil, nil, nil)),
		WithToolExecutor(fakeToolExecutor{output: "ok"}),
	)
	rt.SetAutoByTastetate(NewBundledBrainstormingAutoByTastetate())

	result, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "write_file",
		ToolInput: `{"path":"internal/runtime/foo.go","content":"package runtime"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	blocks := result.ToolResults()
	if len(blocks) != 1 {
		t.Fatalf("tool result blocks = %d, want 1", len(blocks))
	}
	if blocks[0].IsError {
		t.Fatalf("tool result should be allowed in danger full access: %+v", blocks[0])
	}
}

// TestExecuteToolDoesNotInvalidatePromptContextAfterReadOnlyTool verifies the behavior covered
// by execute tool does not invalidate prompt context after read only tool.
func TestExecuteToolDoesNotInvalidatePromptContextAfterReadOnlyTool(t *testing.T) {
	provider := &invalidatingPromptContextProvider{}
	rt := New(session.New(), nil,
		WithPromptContextProvider(provider),
		WithToolExecutor(fakeToolExecutor{output: "ok"}),
	)
	_, err := rt.executeTool(context.Background(), types.AssistantEvent{
		ToolUseID: "tool-1",
		ToolName:  "read_file",
		ToolInput: `{"path":"a.txt"}`,
	}, NewHookAbortSignal())
	if err != nil {
		t.Fatalf("executeTool: %v", err)
	}
	if got := atomic.LoadInt32(&provider.invalidations); got != 0 {
		t.Fatalf("expected no invalidation, got %d", got)
	}
}

// TestExecuteToolUsesRunsReadOnlyBatchInParallel verifies the behavior covered by execute tool
// uses runs read only batch in parallel.
func TestExecuteToolUsesRunsReadOnlyBatchInParallel(t *testing.T) {
	started := make(chan string, 2)
	release := make(chan struct{})
	rt := New(session.New(), nil,
		WithToolExecutor(blockingToolExecutor{started: started, release: release}),
		WithParallelismConfig(ParallelismConfig{Enabled: true, ToolReadParallelism: 2}),
	)

	done := make(chan []types.ConversationMessage, 1)
	errs := make(chan error, 1)
	go func() {
		results, err := rt.executeToolUses(context.Background(), []types.AssistantEvent{
			{Type: types.EventToolUse, ToolUseID: "tool-1", ToolName: "read_file", ToolInput: `{"path":"a.txt"}`},
			{Type: types.EventToolUse, ToolUseID: "tool-2", ToolName: "grep_search", ToolInput: `{"pattern":"x"}`},
		}, NewHookAbortSignal(), nil)
		if err != nil {
			errs <- err
			return
		}
		done <- results
	}()

	waitForToolStart(t, started)
	waitForToolStart(t, started)
	close(release)

	select {
	case err := <-errs:
		t.Fatalf("executeToolUses: %v", err)
	case results := <-done:
		if len(results) != 2 {
			t.Fatalf("results = %d, want 2", len(results))
		}
		if got := results[0].ToolResults()[0].ToolUseID; got != "tool-1" {
			t.Fatalf("first result ID = %q, want original order tool-1", got)
		}
		if got := results[1].ToolResults()[0].ToolUseID; got != "tool-2" {
			t.Fatalf("second result ID = %q, want original order tool-2", got)
		}
	case <-time.After(time.Second):
		t.Fatal("executeToolUses did not finish after release")
	}
}

func TestExecuteToolUsesDeduplicatesSameToolInputAcrossIDs(t *testing.T) {
	started := make(chan string, 2)
	release := make(chan struct{})
	rt := New(session.New(), nil,
		WithToolExecutor(blockingToolExecutor{started: started, release: release}),
	)

	var streamedToolUses []types.AssistantEvent
	done := make(chan []types.ConversationMessage, 1)
	errs := make(chan error, 1)
	go func() {
		results, err := rt.executeToolUses(context.Background(), []types.AssistantEvent{
			{Type: types.EventToolUse, ToolUseID: "call_a", ToolName: "bash", ToolInput: `{"command":"git status --short"}`},
			{Type: types.EventToolUse, ToolUseID: "call_b", ToolName: "bash", ToolInput: `{ "command" : "git status --short" }`},
		}, NewHookAbortSignal(), func(event types.AssistantEvent) {
			if event.Type == types.EventToolUse {
				streamedToolUses = append(streamedToolUses, event)
			}
		})
		if err != nil {
			errs <- err
			return
		}
		done <- results
	}()

	waitForToolStart(t, started)
	select {
	case extra := <-started:
		t.Fatalf("unexpected second executed tool start: %s", extra)
	default:
	}
	close(release)

	select {
	case err := <-errs:
		t.Fatalf("executeToolUses: %v", err)
	case results := <-done:
		if len(results) != 1 {
			t.Fatalf("results = %d, want one deduplicated tool result", len(results))
		}
		if got := results[0].ToolResults()[0].ToolUseID; got != "call_a" {
			t.Fatalf("result id = %q, want first duplicate id call_a", got)
		}
		if len(streamedToolUses) != 1 {
			t.Fatalf("streamed tool uses = %#v; want one start event", streamedToolUses)
		}
	case <-time.After(time.Second):
		t.Fatal("executeToolUses did not finish")
	}
}

// TestExecuteToolUsesStreamsParallelResultsAsTheyComplete verifies the behavior covered by
// execute tool uses streams parallel results as they complete.
func TestExecuteToolUsesStreamsParallelResultsAsTheyComplete(t *testing.T) {
	started := make(chan string, 2)
	readRelease := make(chan struct{})
	grepRelease := make(chan struct{})
	rt := New(session.New(), nil,
		WithToolExecutor(releaseByToolExecutor{
			started: started,
			releases: map[string]<-chan struct{}{
				"read_file":   readRelease,
				"grep_search": grepRelease,
			},
		}),
		WithParallelismConfig(ParallelismConfig{Enabled: true, ToolReadParallelism: 2}),
	)

	streamed := make(chan string, 2)
	done := make(chan []types.ConversationMessage, 1)
	errs := make(chan error, 1)
	go func() {
		results, err := rt.executeToolUses(context.Background(), []types.AssistantEvent{
			{Type: types.EventToolUse, ToolUseID: "tool-1", ToolName: "read_file", ToolInput: `{"path":"a.txt"}`},
			{Type: types.EventToolUse, ToolUseID: "tool-2", ToolName: "grep_search", ToolInput: `{"pattern":"x"}`},
		}, NewHookAbortSignal(), func(event types.AssistantEvent) {
			if event.Type == types.EventToolResult {
				streamed <- event.ToolUseID
			}
		})
		if err != nil {
			errs <- err
			return
		}
		done <- results
	}()

	waitForToolStart(t, started)
	waitForToolStart(t, started)
	close(grepRelease)
	if got := waitForToolResult(t, streamed); got != "tool-2" {
		t.Fatalf("first streamed result = %q, want completed grep result tool-2", got)
	}

	select {
	case <-done:
		t.Fatal("executeToolUses finished before slower parallel tool completed")
	default:
	}

	close(readRelease)
	if got := waitForToolResult(t, streamed); got != "tool-1" {
		t.Fatalf("second streamed result = %q, want slower read result tool-1", got)
	}

	select {
	case err := <-errs:
		t.Fatalf("executeToolUses: %v", err)
	case results := <-done:
		if len(results) != 2 {
			t.Fatalf("results = %d, want 2", len(results))
		}
		if got := results[0].ToolResults()[0].ToolUseID; got != "tool-1" {
			t.Fatalf("first result ID = %q, want original order tool-1", got)
		}
		if got := results[1].ToolResults()[0].ToolUseID; got != "tool-2" {
			t.Fatalf("second result ID = %q, want original order tool-2", got)
		}
	case <-time.After(time.Second):
		t.Fatal("executeToolUses did not finish after all releases")
	}
}
