// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import "github.com/autobytaste-lab/tastecode-go/internal/diagnostics/toolerrors"

// Compatibility aliases keep existing runtime callers source-compatible while
// the implementation and transport-neutral models live in diagnostics/toolerrors.
type ToolErrorDiagnostics = toolerrors.Recorder
type ToolErrorDiagnosticsOptions = toolerrors.Options
type ToolErrorDiagnosticsRecorder = toolerrors.FileRecorder
type ToolErrorDiagnosticEvent = toolerrors.Event
type ToolErrorDiagnosticsSummary = toolerrors.Summary
type ToolErrorDiagnosticIssue = toolerrors.Issue
type ToolErrorDiagnosticNotification = toolerrors.Notification

// NewToolErrorDiagnosticsRecorder creates a local tool-error diagnostics recorder.
func NewToolErrorDiagnosticsRecorder(opts ToolErrorDiagnosticsOptions) *ToolErrorDiagnosticsRecorder {
	return toolerrors.NewRecorder(opts)
}

// WriteToolErrorDiagnosticsBugReport writes a concise Markdown report for admins.
func WriteToolErrorDiagnosticsBugReport(path string, summary ToolErrorDiagnosticsSummary, issuesPath, eventsPath string) error {
	return toolerrors.WriteBugReport(path, summary, issuesPath, eventsPath)
}

// normalizeToolError remains as an internal compatibility seam for runtime tests.
func normalizeToolError(errText, workspaceRoot, sessionID string) string {
	return toolerrors.NormalizeError(errText, workspaceRoot, sessionID)
}
