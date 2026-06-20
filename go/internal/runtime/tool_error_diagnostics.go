package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
)

const toolErrorDiagnosticsSource = "conversation_runtime.execute_tool"

// ToolErrorDiagnosticsOptions configures local per-session tool error diagnostics.
type ToolErrorDiagnosticsOptions struct {
	WorkspaceRoot string
	SessionID     string
	// DiagnosticsRoot overrides the default diagnostics artifact root. When set,
	// events are written under DiagnosticsRoot/<session_id>/ instead of the
	// default user-level doctor directory.
	DiagnosticsRoot       string
	Now                   func() time.Time
	Logger                *logger.Logger
	NotificationThreshold int
	Notify                func(ToolErrorDiagnosticNotification) error
}

// ToolErrorDiagnosticsRecorder persists failed tool execution events and grouped issue summaries.
type ToolErrorDiagnosticsRecorder struct {
	workspaceRoot         string
	sessionID             string
	diagnosticsRoot       string
	now                   func() time.Time
	logger                *logger.Logger
	notificationThreshold int
	notify                func(ToolErrorDiagnosticNotification) error
	mu                    sync.Mutex
	sequence              uint64
}

// ToolErrorDiagnosticEvent is a raw failed tool execution record stored in events.jsonl.
type ToolErrorDiagnosticEvent struct {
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

// ToolErrorDiagnosticsSummary is the grouped issue file stored as issues.json.
type ToolErrorDiagnosticsSummary struct {
	SessionID     string                     `json:"session_id"`
	WorkspaceRoot string                     `json:"workspace_root"`
	UpdatedAt     string                     `json:"updated_at"`
	TotalEvents   int                        `json:"total_events"`
	IssueCount    int                        `json:"issue_count"`
	Issues        []ToolErrorDiagnosticIssue `json:"issues"`
}

// ToolErrorDiagnosticIssue groups repeated failures by fingerprint.
type ToolErrorDiagnosticIssue struct {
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

// ToolErrorDiagnosticNotification is emitted once when a repeated issue reaches the alert threshold.
type ToolErrorDiagnosticNotification struct {
	Type           string                   `json:"type"`
	SessionID      string                   `json:"session_id"`
	WorkspaceRoot  string                   `json:"workspace_root"`
	Timestamp      string                   `json:"timestamp"`
	Threshold      int                      `json:"threshold"`
	Message        string                   `json:"message"`
	DiagnosticsDir string                   `json:"diagnostics_dir"`
	IssuesPath     string                   `json:"issues_path"`
	ReportPath     string                   `json:"report_path"`
	Issue          ToolErrorDiagnosticIssue `json:"issue"`
}

// NewToolErrorDiagnosticsRecorder creates a local tool-error diagnostics recorder.
func NewToolErrorDiagnosticsRecorder(opts ToolErrorDiagnosticsOptions) *ToolErrorDiagnosticsRecorder {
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
	return &ToolErrorDiagnosticsRecorder{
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
func (r *ToolErrorDiagnosticsRecorder) RecordToolFailure(event ToolErrorDiagnosticEvent) error {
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
	if err := appendToolErrorDiagnosticEvent(filepath.Join(dir, "events.jsonl"), event); err != nil {
		return err
	}
	summaryPath := filepath.Join(dir, "issues.json")
	summary, err := readToolErrorDiagnosticsSummary(summaryPath)
	if err != nil {
		return err
	}
	summary = upsertToolErrorDiagnosticIssue(summary, event)
	if err := writeToolErrorDiagnosticsSummary(summaryPath, summary); err != nil {
		return err
	}
	reportPath := filepath.Join(dir, "BUG_REPORT.md")
	if err := WriteToolErrorDiagnosticsBugReport(reportPath, summary, summaryPath, filepath.Join(dir, "events.jsonl")); err != nil {
		return err
	}
	return r.maybeNotifyThreshold(dir, summaryPath, reportPath, event, summary)
}

// ToolErrorDiagnosticsRecorder.maybeNotifyThreshold implements the maybe notify threshold
// operation for the ToolErrorDiagnosticsRecorder receiver.
func (r *ToolErrorDiagnosticsRecorder) maybeNotifyThreshold(dir, summaryPath, reportPath string, event ToolErrorDiagnosticEvent, summary ToolErrorDiagnosticsSummary) error {
	threshold := r.notificationThreshold
	if threshold <= 0 {
		threshold = 3
	}
	var issue *ToolErrorDiagnosticIssue
	for i := range summary.Issues {
		if summary.Issues[i].Fingerprint == event.Fingerprint {
			issue = &summary.Issues[i]
			break
		}
	}
	if issue == nil || issue.Count != threshold {
		return nil
	}
	notification := ToolErrorDiagnosticNotification{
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
	if err := appendToolErrorDiagnosticNotification(filepath.Join(dir, "notifications.jsonl"), notification); err != nil {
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
		if err := r.notify(notification); err != nil {
			return err
		}
	}
	return nil
}

// appendToolErrorDiagnosticNotification implements the append tool error diagnostic
// notification operation.
func appendToolErrorDiagnosticNotification(path string, notification ToolErrorDiagnosticNotification) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := json.Marshal(notification)
	if err != nil {
		return err
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		return err
	}
	return nil
}

// ToolErrorDiagnosticsRecorder.completeEvent implements the complete event operation for the
// ToolErrorDiagnosticsRecorder receiver.
func (r *ToolErrorDiagnosticsRecorder) completeEvent(event ToolErrorDiagnosticEvent) ToolErrorDiagnosticEvent {
	if event.SessionID == "" {
		event.SessionID = r.sessionID
	}
	if event.WorkspaceRoot == "" {
		event.WorkspaceRoot = r.workspaceRoot
	}
	if event.Source == "" {
		event.Source = toolErrorDiagnosticsSource
	}
	if event.Timestamp == "" {
		event.Timestamp = r.now().UTC().Format(time.RFC3339Nano)
	}
	if event.Sequence == 0 {
		event.Sequence = r.sequence
		r.sequence++
	}
	if event.CanonicalToolName == "" {
		event.CanonicalToolName = NormalizeToolName(event.ToolName)
	}
	if event.NormalizedError == "" {
		event.NormalizedError = normalizeToolError(event.Error, event.WorkspaceRoot, event.SessionID)
	}
	if event.Fingerprint == "" {
		event.Fingerprint = toolErrorFingerprint(event.CanonicalToolName, event.NormalizedError)
	}
	if event.ErrorCategory == "" {
		event.ErrorCategory = categorizeToolError(event.Error)
	}
	return event
}

// ToolErrorDiagnosticsRecorder.dir implements the dir operation for the
// ToolErrorDiagnosticsRecorder receiver.
func (r *ToolErrorDiagnosticsRecorder) dir(sessionID string) string {
	if root := strings.TrimSpace(r.diagnosticsRoot); root != "" {
		return filepath.Join(root, sessionID)
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, ".tastecode", "doctor", sessionID)
	}
	return filepath.Join(r.workspaceRoot, ".tastecode", "doctor", sessionID)
}

// appendToolErrorDiagnosticEvent implements the append tool error diagnostic event operation.
func appendToolErrorDiagnosticEvent(path string, event ToolErrorDiagnosticEvent) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		return err
	}
	return nil
}

// readToolErrorDiagnosticsSummary implements the read tool error diagnostics summary operation.
func readToolErrorDiagnosticsSummary(path string) (ToolErrorDiagnosticsSummary, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ToolErrorDiagnosticsSummary{}, nil
		}
		return ToolErrorDiagnosticsSummary{}, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return ToolErrorDiagnosticsSummary{}, nil
	}
	var summary ToolErrorDiagnosticsSummary
	if err := json.Unmarshal(data, &summary); err != nil {
		return ToolErrorDiagnosticsSummary{}, err
	}
	return summary, nil
}

// upsertToolErrorDiagnosticIssue implements the upsert tool error diagnostic issue operation.
func upsertToolErrorDiagnosticIssue(summary ToolErrorDiagnosticsSummary, event ToolErrorDiagnosticEvent) ToolErrorDiagnosticsSummary {
	summary.SessionID = event.SessionID
	summary.WorkspaceRoot = event.WorkspaceRoot
	summary.UpdatedAt = event.Timestamp
	summary.TotalEvents++

	for i := range summary.Issues {
		if summary.Issues[i].Fingerprint == event.Fingerprint {
			issue := &summary.Issues[i]
			issue.LastSeen = event.Timestamp
			issue.Count++
			issue.LatestEventSequence = event.Sequence
			issue.LatestError = event.Error
			issue.LatestInput = event.Input
			issue.LatestOutput = latestDiagnosticOutput(event)
			issue.Examples = appendBoundedExamples(issue.Examples, event.Sequence)
			summary.IssueCount = len(summary.Issues)
			return summary
		}
	}

	summary.Issues = append(summary.Issues, ToolErrorDiagnosticIssue{
		Fingerprint:         event.Fingerprint,
		ToolName:            event.ToolName,
		CanonicalToolName:   event.CanonicalToolName,
		NormalizedError:     event.NormalizedError,
		FirstSeen:           event.Timestamp,
		LastSeen:            event.Timestamp,
		Count:               1,
		LatestEventSequence: event.Sequence,
		LatestError:         event.Error,
		LatestInput:         event.Input,
		LatestOutput:        latestDiagnosticOutput(event),
		Examples:            []uint64{event.Sequence},
	})
	summary.IssueCount = len(summary.Issues)
	return summary
}

// latestDiagnosticOutput implements the latest diagnostic output operation.
func latestDiagnosticOutput(event ToolErrorDiagnosticEvent) string {
	if event.FailureOutput != "" {
		return event.FailureOutput
	}
	return event.RawOutput
}

// appendBoundedExamples implements the append bounded examples operation.
func appendBoundedExamples(examples []uint64, sequence uint64) []uint64 {
	examples = append(examples, sequence)
	if len(examples) <= 10 {
		return examples
	}
	return append([]uint64(nil), examples[len(examples)-10:]...)
}

// writeToolErrorDiagnosticsSummary implements the write tool error diagnostics summary operation.
func writeToolErrorDiagnosticsSummary(path string, summary ToolErrorDiagnosticsSummary) error {
	data, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".issues-*.json")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// WriteToolErrorDiagnosticsBugReport writes a concise Markdown report for admins.
func WriteToolErrorDiagnosticsBugReport(path string, summary ToolErrorDiagnosticsSummary, issuesPath, eventsPath string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("tool diagnostics report path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	issues := append([]ToolErrorDiagnosticIssue(nil), summary.Issues...)
	sortToolErrorDiagnosticIssues(issues)
	issueCount := summary.IssueCount
	if issueCount == 0 {
		issueCount = len(issues)
	}

	var mem goruntime.MemStats
	goruntime.ReadMemStats(&mem)

	var b strings.Builder
	b.WriteString("# TasteCode Doctor Bug Report\n\n")
	b.WriteString("This local report is generated from grouped diagnostics for admin/operator review. It intentionally omits raw tool input and raw output; use the raw events file only when deeper debugging is required.\n\n")
	b.WriteString("## Session\n\n")
	writeReportField(&b, "Session", summary.SessionID)
	writeReportField(&b, "Workspace", summary.WorkspaceRoot)
	writeReportField(&b, "Updated", summary.UpdatedAt)
	writeReportField(&b, "Total events", fmt.Sprintf("%d", summary.TotalEvents))
	writeReportField(&b, "Grouped issues", fmt.Sprintf("%d", issueCount))
	writeReportField(&b, "Issues file", issuesPath)
	writeReportField(&b, "Raw events", eventsPath)

	b.WriteString("\n## Go Runtime Cost Snapshot\n\n")
	writeReportField(&b, "Go", fmt.Sprintf("%s %s/%s", goruntime.Version(), goruntime.GOOS, goruntime.GOARCH))
	writeReportField(&b, "CPUs", fmt.Sprintf("%d", goruntime.NumCPU()))
	writeReportField(&b, "Goroutines", fmt.Sprintf("%d", goruntime.NumGoroutine()))
	writeReportField(&b, "Heap allocated", formatDiagnosticBytes(mem.Alloc))
	writeReportField(&b, "Memory reserved", formatDiagnosticBytes(mem.Sys))
	writeReportField(&b, "GC cycles", fmt.Sprintf("%d", mem.NumGC))

	b.WriteString("\n## Issues\n\n")
	if len(issues) == 0 {
		b.WriteString("No grouped diagnostic issues are currently recorded.\n")
	} else {
		for i, issue := range issues {
			tool := firstNonEmptyDiagnosticString(issue.ToolName, issue.CanonicalToolName, "unknown")
			fmt.Fprintf(&b, "### %d. %s\n\n", i+1, compactReportValue(issue.Fingerprint, 220))
			writeReportField(&b, "Tool", tool)
			writeReportField(&b, "Count", fmt.Sprintf("%d", issue.Count))
			writeReportField(&b, "First seen", issue.FirstSeen)
			writeReportField(&b, "Last seen", issue.LastSeen)
			writeReportField(&b, "Normalized error", compactReportValue(issue.NormalizedError, 400))
			writeReportField(&b, "Latest error", compactReportValue(issue.LatestError, 400))
			if issue.LatestEventSequence > 0 {
				writeReportField(&b, "Latest event sequence", fmt.Sprintf("%d", issue.LatestEventSequence))
			}
			b.WriteString("\n")
		}
	}

	b.WriteString("## Admin Next Steps\n\n")
	b.WriteString("1. Inspect the top issue fingerprint and latest error.\n")
	b.WriteString("2. Open the raw events file only if the grouped report does not contain enough evidence.\n")
	b.WriteString("3. Run `/doctor <session-id>` after fixing to confirm the issue count stops increasing.\n")

	return os.WriteFile(path, []byte(b.String()), 0644)
}

// sortToolErrorDiagnosticIssues implements the sort tool error diagnostic issues operation.
func sortToolErrorDiagnosticIssues(issues []ToolErrorDiagnosticIssue) {
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Count == issues[j].Count {
			return issues[i].Fingerprint < issues[j].Fingerprint
		}
		return issues[i].Count > issues[j].Count
	})
}

// writeReportField implements the write report field operation.
func writeReportField(b *strings.Builder, label, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	fmt.Fprintf(b, "- %s: %s\n", label, compactReportValue(value, 500))
}

// compactReportValue implements the compact report value operation.
func compactReportValue(value string, limit int) string {
	value = strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
	if limit > 0 && len(value) > limit {
		return strings.TrimSpace(value[:limit]) + "..."
	}
	return value
}

// formatDiagnosticBytes implements the format diagnostic bytes operation.
func formatDiagnosticBytes(value uint64) string {
	const mib = 1024 * 1024
	if value < mib {
		return fmt.Sprintf("%d B", value)
	}
	return fmt.Sprintf("%.1f MiB", float64(value)/mib)
}

// firstNonEmptyDiagnosticString implements the first non empty diagnostic string operation.
func firstNonEmptyDiagnosticString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// normalizeToolError implements the normalize tool error operation.
func normalizeToolError(errText, workspaceRoot, sessionID string) string {
	normalized := strings.TrimSpace(errText)
	if workspaceRoot != "" {
		normalized = strings.ReplaceAll(normalized, workspaceRoot, "<workspace>")
	}
	if sessionID != "" {
		normalized = strings.ReplaceAll(normalized, sessionID, "<session>")
	}
	normalized = isoTimestampPattern.ReplaceAllString(normalized, "<timestamp>")
	normalized = uuidPattern.ReplaceAllString(normalized, "<id>")
	normalized = longHexPattern.ReplaceAllString(normalized, "<id>")
	normalized = durationPattern.ReplaceAllString(normalized, "<duration>")
	normalized = exitStatusPattern.ReplaceAllString(normalized, "exit status <number>")
	normalized = linePattern.ReplaceAllString(normalized, "line <number>")
	normalized = columnPattern.ReplaceAllString(normalized, "column <number>")
	normalized = lineColumnPattern.ReplaceAllString(normalized, ":<number>:<number>")
	return strings.Join(strings.Fields(normalized), " ")
}

var (
	isoTimestampPattern = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}[T ][0-9:.]+(?:Z|[+-]\d{2}:?\d{2})?\b`)
	uuidPattern         = regexp.MustCompile(`\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`)
	longHexPattern      = regexp.MustCompile(`\b[0-9a-fA-F]{12,}\b`)
	durationPattern     = regexp.MustCompile(`\b\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h)(?:\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h))*\b`)
	exitStatusPattern   = regexp.MustCompile(`\bexit status \d+\b`)
	linePattern         = regexp.MustCompile(`\bline \d+\b`)
	columnPattern       = regexp.MustCompile(`\bcolumn \d+\b`)
	lineColumnPattern   = regexp.MustCompile(`:(\d+):(\d+)\b`)
)

// toolErrorFingerprint implements the tool error fingerprint operation.
func toolErrorFingerprint(canonicalToolName, normalizedError string) string {
	return strings.TrimSpace(canonicalToolName) + ":" + strings.TrimSpace(normalizedError)
}

// categorizeToolError implements the categorize tool error operation.
func categorizeToolError(errText string) string {
	lower := strings.ToLower(errText)
	switch {
	case strings.Contains(lower, "unknown tool"):
		return "unknown_tool"
	case strings.Contains(lower, "exit status"):
		return "command_exit"
	case strings.Contains(lower, "json"):
		return "json_parse"
	case strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline exceeded"):
		return "timeout"
	case strings.Contains(lower, "permission denied") || strings.Contains(lower, "no such file"):
		return "io"
	default:
		return ""
	}
}
