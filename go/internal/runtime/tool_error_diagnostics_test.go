// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// TestToolErrorDiagnosticsRecorderRecordsFirstFailure verifies the behavior covered by tool
// error diagnostics recorder records first failure.
func TestToolErrorDiagnosticsRecorderRecordsFirstFailure(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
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
		PluginTool:    testBoolPtr(false),
	})
	if err != nil {
		t.Fatalf("record failure: %v", err)
	}

	eventsPath := filepath.Join(root, ".tastecode", "doctor", "session-test", "events.jsonl")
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

	reportPath := filepath.Join(root, ".tastecode", "doctor", "session-test", "BUG_REPORT.md")
	report, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read bug report: %v", err)
	}
	reportText := string(report)
	for _, want := range []string{"TasteCode Doctor Bug Report", "Go Runtime Cost Snapshot", "bash:exit status <number>", "events.jsonl"} {
		if !strings.Contains(reportText, want) {
			t.Fatalf("bug report missing %q:\n%s", want, reportText)
		}
	}
	if strings.Contains(reportText, `{"command":"false"}`) || strings.Contains(reportText, "partial") {
		t.Fatalf("bug report should not include raw input/output:\n%s", reportText)
	}
}

// TestToolErrorDiagnosticsRecorderGroupsVolatileFailures verifies the behavior covered by tool
// error diagnostics recorder groups volatile failures.
func TestToolErrorDiagnosticsRecorderGroupsVolatileFailures(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{WorkspaceRoot: root, SessionID: "session-test"})
	for _, exitStatus := range []string{"exit status 1", "exit status 2"} {
		if err := recorder.RecordToolFailure(ToolErrorDiagnosticEvent{ToolName: "bash", Error: exitStatus, FailureOutput: exitStatus}); err != nil {
			t.Fatalf("record failure: %v", err)
		}
	}

	issues := readToolDiagnosticsSummaryForTest(t, root, "session-test")
	if issues.TotalEvents != 2 || issues.IssueCount != 1 || len(issues.Issues) != 1 {
		t.Fatalf("unexpected issues summary: %#v", issues)
	}
	issue := issues.Issues[0]
	if issue.Count != 2 {
		t.Fatalf("issue count = %d, want 2", issue.Count)
	}
	if issue.NormalizedError != "exit status <number>" {
		t.Fatalf("normalized error = %q", issue.NormalizedError)
	}
	if issue.Fingerprint != "bash:exit status <number>" {
		t.Fatalf("fingerprint = %q", issue.Fingerprint)
	}
}

// TestToolErrorDiagnosticsRecorderSeparatesDifferentTools verifies the behavior covered by
// tool error diagnostics recorder separates different tools.
func TestToolErrorDiagnosticsRecorderSeparatesDifferentTools(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{WorkspaceRoot: root, SessionID: "session-test"})
	for _, toolName := range []string{"bash", "read_file"} {
		if err := recorder.RecordToolFailure(ToolErrorDiagnosticEvent{ToolName: toolName, Error: "exit status 1"}); err != nil {
			t.Fatalf("record failure: %v", err)
		}
	}
	issues := readToolDiagnosticsSummaryForTest(t, root, "session-test")
	if issues.TotalEvents != 2 || issues.IssueCount != 2 || len(issues.Issues) != 2 {
		t.Fatalf("unexpected issues summary: %#v", issues)
	}
}

// TestNormalizeToolErrorRemovesVolatileDetails verifies the behavior covered by normalize tool
// error removes volatile details.
func TestNormalizeToolErrorRemovesVolatileDetails(t *testing.T) {
	root := "/tmp/workspace-root"
	sessionID := "session-1778304252260-2"
	errText := root + "/go/main.go:123:45: session-1778304252260-2 failed at 2026-05-09T12:34:56.789Z after 123ms with id 123e4567-e89b-12d3-a456-426614174000 and hex abcdef1234567890 line 99 column 12 exit status 7"
	normalized := normalizeToolError(errText, root, sessionID)

	for _, forbidden := range []string{root, sessionID, "2026-05-09", "123ms", "123e4567", "abcdef1234567890", "line 99", "column 12", "exit status 7"} {
		if strings.Contains(normalized, forbidden) {
			t.Fatalf("normalized error still contains %q: %s", forbidden, normalized)
		}
	}
	for _, want := range []string{"<workspace>", "<session>", "<timestamp>", "<duration>", "<id>", "line <number>", "column <number>", "exit status <number>"} {
		if !strings.Contains(normalized, want) {
			t.Fatalf("normalized error missing %q: %s", want, normalized)
		}
	}
}

// TestToolErrorDiagnosticsRecorderPreservesRawEventFields verifies the behavior covered by
// tool error diagnostics recorder preserves raw event fields.
func TestToolErrorDiagnosticsRecorderPreservesRawEventFields(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{WorkspaceRoot: root, SessionID: "session-test"})
	rawError := fmt.Sprintf("open %s/file.txt: exit status 42", root)
	if err := recorder.RecordToolFailure(ToolErrorDiagnosticEvent{
		ToolName:      "bash",
		Input:         `{"command":"cat secret"}`,
		RawOutput:     "raw secret output",
		FailureOutput: "model visible failure",
		Error:         rawError,
	}); err != nil {
		t.Fatalf("record failure: %v", err)
	}

	events := readToolDiagnosticEventsForTest(t, root, "session-test")
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	if events[0].Error != rawError || events[0].RawOutput != "raw secret output" || events[0].Input != `{"command":"cat secret"}` {
		t.Fatalf("raw fields were not preserved: %#v", events[0])
	}
	if !strings.Contains(events[0].NormalizedError, "<workspace>") {
		t.Fatalf("normalized error did not replace workspace: %#v", events[0])
	}
}

// TestToolErrorDiagnosticsRecorderConcurrentRecords verifies the behavior covered by tool
// error diagnostics recorder concurrent records.
func TestToolErrorDiagnosticsRecorderConcurrentRecords(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{WorkspaceRoot: root, SessionID: "session-test"})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := recorder.RecordToolFailure(ToolErrorDiagnosticEvent{
				ToolUseID: fmt.Sprintf("toolu_%d", i),
				ToolName:  "bash",
				Error:     fmt.Sprintf("exit status %d", i%3+1),
			}); err != nil {
				t.Errorf("record failure: %v", err)
			}
		}()
	}
	wg.Wait()

	events := readToolDiagnosticEventsForTest(t, root, "session-test")
	if len(events) != 20 {
		t.Fatalf("event count = %d, want 20", len(events))
	}
	seen := make(map[uint64]bool)
	for _, event := range events {
		if seen[event.Sequence] {
			t.Fatalf("duplicate sequence %d in events: %#v", event.Sequence, events)
		}
		seen[event.Sequence] = true
	}
	issues := readToolDiagnosticsSummaryForTest(t, root, "session-test")
	if issues.TotalEvents != 20 || issues.IssueCount != 1 || len(issues.Issues) != 1 {
		t.Fatalf("unexpected issues summary: %#v", issues)
	}
	if issues.Issues[0].Count != 20 {
		t.Fatalf("issue count = %d, want 20", issues.Issues[0].Count)
	}
}

// TestToolErrorDiagnosticsRecorderNotifiesOnThirdRepeatedFailure verifies the behavior covered
// by tool error diagnostics recorder notifies on third repeated failure.
func TestToolErrorDiagnosticsRecorderNotifiesOnThirdRepeatedFailure(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	var notifications []ToolErrorDiagnosticNotification
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{
		WorkspaceRoot: root,
		SessionID:     "session-test",
		Notify: func(notification ToolErrorDiagnosticNotification) error {
			notifications = append(notifications, notification)
			return nil
		},
	})
	for i := 0; i < 4; i++ {
		if err := recorder.RecordToolFailure(ToolErrorDiagnosticEvent{ToolName: "bash", Error: "exit status 1"}); err != nil {
			t.Fatalf("record failure %d: %v", i, err)
		}
	}
	if len(notifications) != 1 {
		t.Fatalf("notifications = %d, want 1: %#v", len(notifications), notifications)
	}
	notification := notifications[0]
	if notification.Type != "tool_error_diagnostics_threshold" || notification.Threshold != 3 {
		t.Fatalf("unexpected notification metadata: %#v", notification)
	}
	if notification.Issue.Count != 3 || notification.Issue.CanonicalToolName != "bash" {
		t.Fatalf("unexpected notification issue: %#v", notification.Issue)
	}
	if !strings.Contains(notification.Message, "3 repeated bash tool errors") || !strings.Contains(notification.Message, "systematic debugging") {
		t.Fatalf("unexpected notification message: %q", notification.Message)
	}
	if notification.IssuesPath == "" || notification.DiagnosticsDir == "" {
		t.Fatalf("notification missing artifact paths: %#v", notification)
	}
	if notification.ReportPath == "" || !strings.HasSuffix(notification.ReportPath, "BUG_REPORT.md") {
		t.Fatalf("notification missing bug report path: %#v", notification)
	}

	path := filepath.Join(root, ".tastecode", "doctor", "session-test", "notifications.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read notifications: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("notification lines = %d, want 1: %s", len(lines), data)
	}
	var persisted ToolErrorDiagnosticNotification
	if err := json.Unmarshal([]byte(lines[0]), &persisted); err != nil {
		t.Fatalf("notification is invalid json: %v", err)
	}
	if persisted.Issue.Fingerprint != notification.Issue.Fingerprint || persisted.Threshold != notification.Threshold {
		t.Fatalf("persisted notification mismatch: %#v vs %#v", persisted, notification)
	}
}

// TestToolErrorDiagnosticsRecorderCustomNotificationThreshold verifies the behavior covered by
// tool error diagnostics recorder custom notification threshold.
func TestToolErrorDiagnosticsRecorderCustomNotificationThreshold(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	var count int
	recorder := NewToolErrorDiagnosticsRecorder(ToolErrorDiagnosticsOptions{
		WorkspaceRoot:         root,
		SessionID:             "session-test",
		NotificationThreshold: 2,
		Notify: func(ToolErrorDiagnosticNotification) error {
			count++
			return nil
		},
	})
	for i := 0; i < 3; i++ {
		if err := recorder.RecordToolFailure(ToolErrorDiagnosticEvent{ToolName: "read_file", Error: "permission denied"}); err != nil {
			t.Fatalf("record failure %d: %v", i, err)
		}
	}
	if count != 1 {
		t.Fatalf("notification count = %d, want 1", count)
	}
}

// testBoolPtr implements the test bool ptr operation.
func testBoolPtr(value bool) *bool {
	return &value
}

// readToolDiagnosticsSummaryForTest implements the read tool diagnostics summary for test operation.
func readToolDiagnosticsSummaryForTest(t *testing.T, root, sessionID string) ToolErrorDiagnosticsSummary {
	t.Helper()
	path := filepath.Join(root, ".tastecode", "doctor", sessionID, "issues.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read issues: %v", err)
	}
	var summary ToolErrorDiagnosticsSummary
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatalf("issues summary is invalid json: %v\n%s", err, data)
	}
	return summary
}

// readToolDiagnosticEventsForTest implements the read tool diagnostic events for test operation.
func readToolDiagnosticEventsForTest(t *testing.T, root, sessionID string) []ToolErrorDiagnosticEvent {
	t.Helper()
	path := filepath.Join(root, ".tastecode", "doctor", sessionID, "events.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read events: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	events := make([]ToolErrorDiagnosticEvent, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var event ToolErrorDiagnosticEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("event is invalid json: %v\n%s", err, line)
		}
		events = append(events, event)
	}
	return events
}
