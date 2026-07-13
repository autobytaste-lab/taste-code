// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package toolerrors

import (
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"sort"
	"strings"
)

// WriteBugReport writes a concise Markdown report for admins.
func WriteBugReport(path string, summary Summary, issuesPath, eventsPath string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("tool diagnostics report path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	issues := append([]Issue(nil), summary.Issues...)
	sortIssues(issues)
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
	writeReportField(&b, "Heap allocated", formatBytes(mem.Alloc))
	writeReportField(&b, "Memory reserved", formatBytes(mem.Sys))
	writeReportField(&b, "GC cycles", fmt.Sprintf("%d", mem.NumGC))

	b.WriteString("\n## Issues\n\n")
	if len(issues) == 0 {
		b.WriteString("No grouped diagnostic issues are currently recorded.\n")
	} else {
		for i, issue := range issues {
			tool := firstNonEmpty(issue.ToolName, issue.CanonicalToolName, "unknown")
			fmt.Fprintf(&b, "### %d. %s\n\n", i+1, compactValue(issue.Fingerprint, 220))
			writeReportField(&b, "Tool", tool)
			writeReportField(&b, "Count", fmt.Sprintf("%d", issue.Count))
			writeReportField(&b, "First seen", issue.FirstSeen)
			writeReportField(&b, "Last seen", issue.LastSeen)
			writeReportField(&b, "Normalized error", compactValue(issue.NormalizedError, 400))
			writeReportField(&b, "Latest error", compactValue(issue.LatestError, 400))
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

func sortIssues(issues []Issue) {
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Count == issues[j].Count {
			return issues[i].Fingerprint < issues[j].Fingerprint
		}
		return issues[i].Count > issues[j].Count
	})
}

func writeReportField(b *strings.Builder, label, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	fmt.Fprintf(b, "- %s: %s\n", label, compactValue(value, 500))
}

func compactValue(value string, limit int) string {
	value = strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
	if limit > 0 && len(value) > limit {
		return strings.TrimSpace(value[:limit]) + "..."
	}
	return value
}

func formatBytes(value uint64) string {
	const mib = 1024 * 1024
	if value < mib {
		return fmt.Sprintf("%d B", value)
	}
	return fmt.Sprintf("%.1f MiB", float64(value)/mib)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
