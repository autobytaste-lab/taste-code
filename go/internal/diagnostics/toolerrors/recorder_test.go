// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package toolerrors

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecorderGroupsEquivalentFailures(t *testing.T) {
	root := t.TempDir()
	recorder := NewRecorder(Options{
		WorkspaceRoot:   "/workspace/project",
		SessionID:       "session-test",
		DiagnosticsRoot: root,
		Now: func() time.Time {
			return time.Date(2026, time.July, 12, 10, 30, 0, 0, time.UTC)
		},
	})

	for _, failure := range []string{"exit status 1", "exit status 9"} {
		err := recorder.RecordToolFailure(Event{
			ToolName:      "BASH",
			Input:         `{"command":"false"}`,
			RawOutput:     "partial output",
			FailureOutput: failure,
			Error:         failure,
		})
		if err != nil {
			t.Fatalf("RecordToolFailure(%q): %v", failure, err)
		}
	}

	summary := readSummaryForTest(t, filepath.Join(root, "session-test", "issues.json"))
	if summary.TotalEvents != 2 || summary.IssueCount != 1 || len(summary.Issues) != 1 {
		t.Fatalf("unexpected summary: %#v", summary)
	}
	issue := summary.Issues[0]
	if issue.Count != 2 || issue.Fingerprint != "bash:exit status <number>" {
		t.Fatalf("equivalent failures were not grouped: %#v", issue)
	}

	event := readFirstEventForTest(t, filepath.Join(root, "session-test", "events.jsonl"))
	if event.Source != defaultSource || event.CanonicalToolName != "bash" || event.ErrorCategory != "command_exit" {
		t.Fatalf("event defaults were not completed: %#v", event)
	}
	if event.Input != `{"command":"false"}` || event.RawOutput != "partial output" {
		t.Fatalf("raw event evidence was not preserved: %#v", event)
	}
}

func TestRecorderNotifiesOnceAtThreshold(t *testing.T) {
	root := t.TempDir()
	var notifications []Notification
	recorder := NewRecorder(Options{
		SessionID:             "session-test",
		DiagnosticsRoot:       root,
		NotificationThreshold: 2,
		Notify: func(notification Notification) error {
			notifications = append(notifications, notification)
			return nil
		},
	})

	for i := 0; i < 3; i++ {
		if err := recorder.RecordToolFailure(Event{ToolName: "read-file", Error: "permission denied"}); err != nil {
			t.Fatalf("RecordToolFailure(%d): %v", i, err)
		}
	}
	if len(notifications) != 1 {
		t.Fatalf("notifications = %d, want 1", len(notifications))
	}
	notification := notifications[0]
	if notification.Threshold != 2 || notification.Issue.Count != 2 || notification.Issue.CanonicalToolName != "read_file" {
		t.Fatalf("unexpected notification: %#v", notification)
	}
	if _, err := os.Stat(filepath.Join(root, "session-test", "notifications.jsonl")); err != nil {
		t.Fatalf("notification artifact: %v", err)
	}
}

func TestWriteBugReportOmitsRawEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "BUG_REPORT.md")
	summary := Summary{
		SessionID:     "session-test",
		WorkspaceRoot: "/workspace/project",
		TotalEvents:   1,
		Issues: []Issue{{
			Fingerprint:     "bash:exit status <number>",
			ToolName:        "bash",
			NormalizedError: "exit status <number>",
			LatestError:     "exit status 1",
			LatestInput:     "secret input",
			LatestOutput:    "secret output",
			Count:           1,
		}},
	}
	if err := WriteBugReport(path, summary, "issues.json", "events.jsonl"); err != nil {
		t.Fatalf("WriteBugReport: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	report := string(data)
	for _, want := range []string{"TasteCode Doctor Bug Report", "bash:exit status <number>", "events.jsonl"} {
		if !strings.Contains(report, want) {
			t.Fatalf("report missing %q:\n%s", want, report)
		}
	}
	if strings.Contains(report, "secret input") || strings.Contains(report, "secret output") {
		t.Fatalf("report leaked raw evidence:\n%s", report)
	}
}

func readSummaryForTest(t *testing.T, path string) Summary {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read summary: %v", err)
	}
	var summary Summary
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	return summary
}

func readFirstEventForTest(t *testing.T, path string) Event {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read events: %v", err)
	}
	line := strings.Split(strings.TrimSpace(string(data)), "\n")[0]
	var event Event
	if err := json.Unmarshal([]byte(line), &event); err != nil {
		t.Fatalf("decode event: %v", err)
	}
	return event
}

var _ Recorder = (*FileRecorder)(nil)
