// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package toolerrors records failed tool executions and produces local,
// grouped diagnostics artifacts without depending on the conversation runtime.
package toolerrors

import (
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
)

const defaultSource = "conversation_runtime.execute_tool"

// Recorder is the outbound diagnostics port used by conversation execution.
type Recorder interface {
	RecordToolFailure(Event) error
}

// Options configures local per-session tool error diagnostics.
type Options struct {
	WorkspaceRoot string
	SessionID     string
	// DiagnosticsRoot overrides the default diagnostics artifact root. When set,
	// events are written under DiagnosticsRoot/<session_id>/ instead of the
	// default user-level doctor directory.
	DiagnosticsRoot       string
	Now                   func() time.Time
	Logger                *logger.Logger
	NotificationThreshold int
	Notify                func(Notification) error
}

// FileRecorder persists failed tool execution events and grouped issue summaries.
type FileRecorder struct {
	workspaceRoot         string
	sessionID             string
	diagnosticsRoot       string
	now                   func() time.Time
	logger                *logger.Logger
	notificationThreshold int
	notify                func(Notification) error
	mu                    sync.Mutex
	sequence              uint64
}

// Event is a raw failed tool execution record stored in events.jsonl.
type Event struct {
	SessionID         string `json:"session_id"`
	ToolUseID         string `json:"tool_use_id"`
	Iteration         int    `json:"iteration"`
	Sequence          uint64 `json:"sequence"`
	Timestamp         string `json:"timestamp"`
	Source            string `json:"source"`
	WorkspaceRoot     string `json:"workspace_root"`
	ToolName          string `json:"tool_name"`
	CanonicalToolName string `json:"canonical_tool_name"`
	Input             string `json:"input"`
	RawOutput         string `json:"raw_output"`
	FailureOutput     string `json:"failure_output"`
	Error             string `json:"error"`
	DurationMs        int64  `json:"duration_ms"`
	NormalizedError   string `json:"normalized_error"`
	Fingerprint       string `json:"fingerprint"`
	PluginTool        *bool  `json:"plugin_tool,omitempty"`
	ErrorCategory     string `json:"error_category,omitempty"`
}

// Summary is the grouped issue file stored as issues.json.
type Summary struct {
	SessionID     string  `json:"session_id"`
	WorkspaceRoot string  `json:"workspace_root"`
	UpdatedAt     string  `json:"updated_at"`
	TotalEvents   int     `json:"total_events"`
	IssueCount    int     `json:"issue_count"`
	Issues        []Issue `json:"issues"`
}

// Issue groups repeated failures by fingerprint.
type Issue struct {
	Fingerprint         string   `json:"fingerprint"`
	ToolName            string   `json:"tool_name"`
	CanonicalToolName   string   `json:"canonical_tool_name"`
	NormalizedError     string   `json:"normalized_error"`
	FirstSeen           string   `json:"first_seen"`
	LastSeen            string   `json:"last_seen"`
	Count               int      `json:"count"`
	LatestEventSequence uint64   `json:"latest_event_sequence"`
	LatestError         string   `json:"latest_error"`
	LatestInput         string   `json:"latest_input"`
	LatestOutput        string   `json:"latest_output"`
	Examples            []uint64 `json:"examples"`
}

// Notification is emitted once when a repeated issue reaches the alert threshold.
type Notification struct {
	Type           string `json:"type"`
	SessionID      string `json:"session_id"`
	WorkspaceRoot  string `json:"workspace_root"`
	Timestamp      string `json:"timestamp"`
	Threshold      int    `json:"threshold"`
	Message        string `json:"message"`
	DiagnosticsDir string `json:"diagnostics_dir"`
	IssuesPath     string `json:"issues_path"`
	ReportPath     string `json:"report_path"`
	Issue          Issue  `json:"issue"`
}
