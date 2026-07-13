// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package toolerrors

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// NewRecorder creates a local tool-error diagnostics recorder.
func NewRecorder(opts Options) *FileRecorder {
	root := strings.TrimSpace(opts.WorkspaceRoot)
	if root == "" {
		if cwd, err := os.Getwd(); err == nil {
			root = cwd
		} else {
			root = "."
		}
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	threshold := opts.NotificationThreshold
	if threshold <= 0 {
		threshold = 3
	}
	return &FileRecorder{
		workspaceRoot:         root,
		sessionID:             strings.TrimSpace(opts.SessionID),
		diagnosticsRoot:       strings.TrimSpace(opts.DiagnosticsRoot),
		now:                   now,
		logger:                opts.Logger,
		notificationThreshold: threshold,
		notify:                opts.Notify,
	}
}

// RecordToolFailure appends a raw failed-tool event and updates the grouped issues summary.
func (r *FileRecorder) RecordToolFailure(event Event) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	event = r.completeEvent(event)
	if event.SessionID == "" {
		return fmt.Errorf("tool diagnostics session id is empty")
	}

	dir := r.dir(event.SessionID)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	eventsPath := filepath.Join(dir, "events.jsonl")
	if err := appendEvent(eventsPath, event); err != nil {
		return err
	}
	summaryPath := filepath.Join(dir, "issues.json")
	summary, err := readSummary(summaryPath)
	if err != nil {
		return err
	}
	summary = upsertIssue(summary, event)
	if err := writeSummary(summaryPath, summary); err != nil {
		return err
	}
	reportPath := filepath.Join(dir, "BUG_REPORT.md")
	if err := WriteBugReport(reportPath, summary, summaryPath, eventsPath); err != nil {
		return err
	}
	return r.maybeNotifyThreshold(dir, summaryPath, reportPath, event, summary)
}

func (r *FileRecorder) maybeNotifyThreshold(dir, summaryPath, reportPath string, event Event, summary Summary) error {
	threshold := r.notificationThreshold
	if threshold <= 0 {
		threshold = 3
	}
	var issue *Issue
	for i := range summary.Issues {
		if summary.Issues[i].Fingerprint == event.Fingerprint {
			issue = &summary.Issues[i]
			break
		}
	}
	if issue == nil || issue.Count != threshold {
		return nil
	}
	notification := Notification{
		Type:           "tool_error_diagnostics_threshold",
		SessionID:      event.SessionID,
		WorkspaceRoot:  event.WorkspaceRoot,
		Timestamp:      event.Timestamp,
		Threshold:      threshold,
		Message:        fmt.Sprintf("TasteCode diagnostics noticed %d repeated %s tool errors. Review %s and run systematic debugging.", threshold, issue.CanonicalToolName, reportPath),
		DiagnosticsDir: dir,
		IssuesPath:     summaryPath,
		ReportPath:     reportPath,
		Issue:          *issue,
	}
	if err := appendNotification(filepath.Join(dir, "notifications.jsonl"), notification); err != nil {
		return err
	}
	if r.logger != nil {
		r.logger.Info("tool.diagnostics_threshold_reached",
			"session_id", notification.SessionID,
			"tool_name", notification.Issue.ToolName,
			"fingerprint", notification.Issue.Fingerprint,
			"count", notification.Issue.Count,
			"threshold", notification.Threshold,
			"issues_path", notification.IssuesPath,
		)
	}
	if r.notify != nil {
		return r.notify(notification)
	}
	return nil
}

func (r *FileRecorder) completeEvent(event Event) Event {
	if event.SessionID == "" {
		event.SessionID = r.sessionID
	}
	if event.WorkspaceRoot == "" {
		event.WorkspaceRoot = r.workspaceRoot
	}
	if event.Source == "" {
		event.Source = defaultSource
	}
	if event.Timestamp == "" {
		event.Timestamp = r.now().UTC().Format(time.RFC3339Nano)
	}
	if event.Sequence == 0 {
		event.Sequence = r.sequence
		r.sequence++
	}
	if event.CanonicalToolName == "" {
		event.CanonicalToolName = normalizeToolName(event.ToolName)
	}
	if event.NormalizedError == "" {
		event.NormalizedError = normalizeError(event.Error, event.WorkspaceRoot, event.SessionID)
	}
	if event.Fingerprint == "" {
		event.Fingerprint = fingerprint(event.CanonicalToolName, event.NormalizedError)
	}
	if event.ErrorCategory == "" {
		event.ErrorCategory = categorizeError(event.Error)
	}
	return event
}

func (r *FileRecorder) dir(sessionID string) string {
	if root := strings.TrimSpace(r.diagnosticsRoot); root != "" {
		return filepath.Join(root, sessionID)
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, ".tastecode", "doctor", sessionID)
	}
	return filepath.Join(r.workspaceRoot, ".tastecode", "doctor", sessionID)
}

func appendNotification(path string, notification Notification) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := json.Marshal(notification)
	if err != nil {
		return err
	}
	_, err = file.Write(append(data, '\n'))
	return err
}
