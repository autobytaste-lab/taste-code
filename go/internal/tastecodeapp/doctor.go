// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"sort"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	toolspkg "github.com/autobytaste-lab/tastecode-go/internal/tools"
	"github.com/autobytaste-lab/tastecode-go/internal/webui"
)

// runDoctor implements the run doctor operation.
func runDoctor(sessionID, agentMode, fixMode string, format cli.OutputFormat) {
	runDoctorWithReport(sessionID, agentMode, fixMode, "", format)
}

// runDoctorWithReport implements the run doctor with report operation.
func runDoctorWithReport(sessionID, agentMode, fixMode, reportMode string, format cli.OutputFormat) {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "working directory error: %v\n", err)
		return
	}
	sessionID = strings.TrimSpace(sessionID)
	agentMode = strings.ToLower(strings.TrimSpace(agentMode))
	fixMode = strings.ToLower(strings.TrimSpace(fixMode))
	reportMode = strings.ToLower(strings.TrimSpace(reportMode))
	if reportMode != "" {
		if reportMode != "all" {
			if format == cli.OutputJSON {
				_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
					"kind":  "diagnostics_report",
					"error": fmt.Sprintf("unsupported report mode %q", reportMode),
				})
				return
			}
			fmt.Printf("Unsupported doctor report mode %q\n", reportMode)
			return
		}
		report, err := buildDiagnosticsReport(cwd)
		if format == cli.OutputJSON {
			if err != nil {
				payload := map[string]any{
					"kind":              "diagnostics_report",
					"diagnostics_roots": diagnosticsRoots(cwd),
					"error":             err.Error(),
				}
				_ = json.NewEncoder(os.Stdout).Encode(payload)
				return
			}
			_ = json.NewEncoder(os.Stdout).Encode(report)
			return
		}
		if err != nil {
			fmt.Printf("Could not build diagnostics report: %v\n", err)
			return
		}
		printDiagnosticsReport(report)
		return
	}
	if sessionID == "" {
		if agentMode == "auto" || agentMode == "allow" || fixMode == "auto" || fixMode == "allow" {
			autoMode := agentMode == "auto" || fixMode == "auto"
			if autoMode {
				if candidate, ok := selectAutoDiagnosticSession(cwd); ok {
					sessionID = candidate.id
				}
			}
			sessions, err := availableDiagnosticSessions(cwd)
			if err != nil {
				if format == cli.OutputJSON {
					_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"kind": "diagnostics_sessions", "sessions": sessions, "error": err.Error()})
					return
				}
				fmt.Printf("Could not list diagnostics: %v\n", err)
				return
			}
			if sessionID != "" {
				// Selected by auto mode.
			} else if len(sessions) == 1 {
				sessionID = sessions[0]
			} else {
				printAvailableDiagnosticSessions(cwd, format)
				if format != cli.OutputJSON && len(sessions) > 1 {
					fmt.Println("Choose a session id before running doctor with --agent, or keep only one actionable issue session.")
				}
				return
			}
		} else {
			runLocalDoctorWithDiagnosticSessions(cwd, format)
			return
		}
	}
	summary, issuesPath, err := loadDiagnosticsSummary(cwd, sessionID)
	if err != nil {
		if format == cli.OutputJSON {
			_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
				"kind":       "diagnostics_missing",
				"session_id": sessionID,
				"path":       issuesPath,
				"error":      err.Error(),
			})
			return
		}
		fmt.Printf("No diagnostics found for session %s\n", sessionID)
		fmt.Printf("Expected: %s\n", issuesPath)
		fmt.Println("Run `tastecode doctor` to list sessions with doctor diagnostics.")
		return
	}
	ensureDiagnosticsBugReport(summary, issuesPath)
	if fixMode == "allow" || fixMode == "auto" {
		fix, err := startDiagnosticsFixAgent(cwd, summary, issuesPath)
		if format == cli.OutputJSON {
			payload := map[string]any{"kind": "diagnostics_fix", "summary": summary, "fix_status": fix}
			if err != nil {
				payload["error"] = err.Error()
			}
			_ = json.NewEncoder(os.Stdout).Encode(payload)
			return
		}
		printDiagnosticsSummary(summary, issuesPath)
		fmt.Println()
		printDiagnosticsFixStatus(fix, err)
		return
	}
	if agentMode == "allow" || agentMode == "auto" {
		agent, err := startDiagnosticsPlanningAgent(cwd, summary, issuesPath)
		if format == cli.OutputJSON {
			payload := map[string]any{"kind": "diagnostics_agent", "summary": summary}
			if agent != nil {
				payload["agent"] = agent
			}
			if err != nil {
				payload["error"] = err.Error()
			}
			_ = json.NewEncoder(os.Stdout).Encode(payload)
			return
		}
		printDiagnosticsSummary(summary, issuesPath)
		fmt.Println()
		if err != nil {
			fmt.Printf("Diagnostics planning agent failed to start: %v\n", err)
			return
		}
		fmt.Println("Diagnostics planning agent started")
		fmt.Printf("  Agent ID       %s\n", agent.AgentID)
		fmt.Printf("  Status         %s\n", agent.Status)
		fmt.Printf("  Manifest       %s\n", agent.ManifestFile)
		fmt.Printf("  Plan output    %s\n", agent.OutputFile)
		return
	}
	if format == cli.OutputJSON {
		_ = json.NewEncoder(os.Stdout).Encode(summary)
		return
	}
	printDiagnosticsSummary(summary, issuesPath)
}

type diagnosticsFixStatus struct {
	Kind        string                `json:"kind"`
	SessionID   string                `json:"session_id"`
	Status      string                `json:"status"`
	FixedIssue  string                `json:"fixed_issue,omitempty"`
	FixedIssues []string              `json:"fixed_issues,omitempty"`
	Agent       *toolspkg.AgentOutput `json:"agent,omitempty"`
	Error       string                `json:"error,omitempty"`
	UpdatedAt   string                `json:"updated_at"`
	IssuesPath  string                `json:"issues_path"`
	StatusPath  string                `json:"status_path"`
}
type diagnosticsReport struct {
	Kind             string                     `json:"kind"`
	DiagnosticsRoots []string                   `json:"diagnostics_roots"`
	SessionCount     int                        `json:"session_count"`
	TotalEvents      int                        `json:"total_events"`
	IssueCount       int                        `json:"issue_count"`
	Sessions         []diagnosticsReportSession `json:"sessions"`
}
type diagnosticsReportSession struct {
	SessionID  string                                 `json:"session_id"`
	Root       string                                 `json:"root"`
	IssuesPath string                                 `json:"issues_path"`
	ReportPath string                                 `json:"report_path,omitempty"`
	Summary    runtimepkg.ToolErrorDiagnosticsSummary `json:"summary"`
}

// startDiagnosticsFixAgent implements the start diagnostics fix agent operation.
func startDiagnosticsFixAgent(cwd string, summary runtimepkg.ToolErrorDiagnosticsSummary, issuesPath string) (diagnosticsFixStatus, error) {
	status := diagnosticsFixStatus{
		Kind:       "diagnostics_fix_status",
		SessionID:  summary.SessionID,
		Status:     "starting",
		UpdatedAt:  time.Now().UTC().Format(time.RFC3339Nano),
		IssuesPath: issuesPath,
		StatusPath: filepath.Join(filepath.Dir(issuesPath), "fix_status.json"),
	}
	status.FixedIssues = diagnosticsFixedIssueLabels(summary)
	if len(status.FixedIssues) > 0 {
		status.FixedIssue = status.FixedIssues[0]
	}
	agent, err := startDiagnosticsAgent(cwd, "diagnostics-fix", "implement", "Attempt to fix TasteCode tool diagnostics and report exactly what issue was fixed", buildDiagnosticsFixPrompt(summary, issuesPath))
	status.Agent = agent
	if err != nil {
		status.Status = "failed"
		status.Error = err.Error()
	} else {
		status.Status = "fix_started"
	}
	if writeErr := writeDiagnosticsFixStatus(status); writeErr != nil && err == nil {
		status.Status = "failed"
		status.Error = writeErr.Error()
		err = writeErr
	}
	return status, err
}

// writeDiagnosticsFixStatus implements the write diagnostics fix status operation.
func writeDiagnosticsFixStatus(status diagnosticsFixStatus) error {
	if status.StatusPath == "" {
		return fmt.Errorf("doctor fix status path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(status.StatusPath), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(status.StatusPath, append(data, '\n'), 0644)
}

// readDiagnosticsFixStatus implements the read diagnostics fix status operation.
func readDiagnosticsFixStatus(issuesPath string) (diagnosticsFixStatus, bool) {
	statusPath := filepath.Join(filepath.Dir(issuesPath), "fix_status.json")
	data, err := os.ReadFile(statusPath)
	if err != nil {
		return diagnosticsFixStatus{}, false
	}
	var status diagnosticsFixStatus
	if err := json.Unmarshal(data, &status); err != nil {
		return diagnosticsFixStatus{}, false
	}
	if status.StatusPath == "" {
		status.StatusPath = statusPath
	}
	return status, true
}

// diagnosticsFixedIssueLabels implements the diagnostics fixed issue labels operation.
func diagnosticsFixedIssueLabels(summary runtimepkg.ToolErrorDiagnosticsSummary) []string {
	issues := append([]runtimepkg.ToolErrorDiagnosticIssue{}, summary.Issues...)
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Count == issues[j].Count {
			return issues[i].Fingerprint < issues[j].Fingerprint
		}
		return issues[i].Count > issues[j].Count
	})
	labels := make([]string, 0, len(issues))
	for _, issue := range issues {
		tool := firstNonEmptyString(issue.ToolName, issue.CanonicalToolName)
		if tool == "" {
			tool = "tool"
		}
		label := fmt.Sprintf("%s: %s", tool, issue.Fingerprint)
		if issue.LatestError != "" {
			label = fmt.Sprintf("%s (%s)", label, issue.LatestError)
		}
		labels = append(labels, label)
	}
	return labels
}

// printDiagnosticsFixStatus implements the print diagnostics fix status operation.
func printDiagnosticsFixStatus(status diagnosticsFixStatus, err error) {
	fmt.Println("Doctor auto-fix")
	if err != nil {
		fmt.Printf("  Status         failed\n")
		fmt.Printf("  Error          %v\n", err)
		if status.StatusPath != "" {
			fmt.Printf("  Status file    %s\n", status.StatusPath)
		}
		return
	}
	fmt.Printf("  Status         %s\n", status.Status)
	if status.FixedIssue != "" {
		fmt.Printf("  Fixed issue    %s\n", status.FixedIssue)
	}
	if status.Agent != nil {
		fmt.Printf("  Agent ID       %s\n", status.Agent.AgentID)
		fmt.Printf("  Agent status   %s\n", status.Agent.Status)
		fmt.Printf("  Output         %s\n", status.Agent.OutputFile)
	}
	fmt.Printf("  Status file    %s\n", status.StatusPath)
}

// startDiagnosticsPlanningAgent implements the start diagnostics planning agent operation.
func startDiagnosticsPlanningAgent(cwd string, summary runtimepkg.ToolErrorDiagnosticsSummary, issuesPath string) (*toolspkg.AgentOutput, error) {
	return startDiagnosticsAgent(cwd, "diagnostics-plan", "plan", "Analyze TasteCode tool diagnostics and write a fix plan", buildDiagnosticsPlanningPrompt(summary, issuesPath))
}

// startDiagnosticsAgent implements the start diagnostics agent operation.
func startDiagnosticsAgent(cwd, name, responsibility, description, prompt string) (*toolspkg.AgentOutput, error) {
	subagentType := "Plan"
	if responsibility == "implement" {
		subagentType = "Implement"
	}
	privacy := "allow_cloud"
	workspaceDir := cwd
	isolateWorkspace := false
	store := toolspkg.NewAgentStore(filepath.Join(cwd, ".tastecode", "agents"))
	return store.ExecuteAgent(toolspkg.AgentInput{
		Description:      description,
		Prompt:           prompt,
		SubagentType:     &subagentType,
		Name:             &name,
		Responsibility:   &responsibility,
		Privacy:          &privacy,
		WorkspaceDir:     &workspaceDir,
		IsolateWorkspace: &isolateWorkspace,
	})
}

// buildDiagnosticsPlanningPrompt implements the build diagnostics planning prompt operation.
func buildDiagnosticsPlanningPrompt(summary runtimepkg.ToolErrorDiagnosticsSummary, issuesPath string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Analyze TasteCode tool error diagnostics and write a concrete plan to fix the issue.\n\n")
	fmt.Fprintf(&b, "Session: %s\n", summary.SessionID)
	if summary.WorkspaceRoot != "" {
		fmt.Fprintf(&b, "Workspace: %s\n", summary.WorkspaceRoot)
	}
	fmt.Fprintf(&b, "Issues file: %s\n", issuesPath)
	fmt.Fprintf(&b, "Raw events: %s\n", filepath.Join(filepath.Dir(issuesPath), "events.jsonl"))
	fmt.Fprintf(&b, "Total events: %d\nIssue count: %d\n\n", summary.TotalEvents, summary.IssueCount)
	if len(summary.Issues) == 0 {
		b.WriteString("No grouped issues are present. Inspect the diagnostics files and explain whether this is expected.\n")
	} else {
		b.WriteString("Grouped issues:\n")
		for i, issue := range summary.Issues {
			fmt.Fprintf(&b, "%d. fingerprint=%s tool=%s count=%d latest_error=%q normalized=%q\n",
				i+1,
				issue.Fingerprint,
				firstNonEmptyString(issue.ToolName, issue.CanonicalToolName),
				issue.Count,
				issue.LatestError,
				issue.NormalizedError,
			)
		}
	}
	b.WriteString("\nDeliverables:\n")
	b.WriteString("- Identify the most likely root cause from the grouped diagnostics.\n")
	b.WriteString("- Name the files or commands that should be inspected next.\n")
	b.WriteString("- Write a step-by-step fix plan with verification commands.\n")
	b.WriteString("- Do not modify files; this agent should only produce a plan.\n")
	return b.String()
}

// buildDiagnosticsFixPrompt implements the build diagnostics fix prompt operation.
func buildDiagnosticsFixPrompt(summary runtimepkg.ToolErrorDiagnosticsSummary, issuesPath string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Auto-fix TasteCode tool error diagnostics when a safe local fix is possible.\n\n")
	fmt.Fprintf(&b, "Session: %s\n", summary.SessionID)
	if summary.WorkspaceRoot != "" {
		fmt.Fprintf(&b, "Workspace: %s\n", summary.WorkspaceRoot)
	}
	fmt.Fprintf(&b, "Issues file: %s\n", issuesPath)
	fmt.Fprintf(&b, "Status file to update: %s\n", filepath.Join(filepath.Dir(issuesPath), "fix_status.json"))
	fmt.Fprintf(&b, "Raw events: %s\n", filepath.Join(filepath.Dir(issuesPath), "events.jsonl"))
	fmt.Fprintf(&b, "Total events: %d\nIssue count: %d\n\n", summary.TotalEvents, summary.IssueCount)
	for i, issue := range summary.Issues {
		fmt.Fprintf(&b, "%d. fingerprint=%s tool=%s count=%d latest_error=%q normalized=%q\n", i+1, issue.Fingerprint, firstNonEmptyString(issue.ToolName, issue.CanonicalToolName), issue.Count, issue.LatestError, issue.NormalizedError)
	}
	b.WriteString("\nInstructions:\n")
	b.WriteString("- Inspect the diagnostics files and repository.\n")
	b.WriteString("- Apply only safe, local, targeted fixes for the reported issue.\n")
	b.WriteString("- If the issue is user command failure/no-op or cannot be safely fixed, do not change code; explain why.\n")
	b.WriteString("- Update the doctor status file with what issue was fixed, files changed, verification run, and remaining work.\n")
	b.WriteString("- Re-run relevant tests or commands when practical.\n")
	return b.String()
}

type diagnosticSessionCandidate struct {
	id      string
	path    string
	root    string
	modTime time.Time
}

// diagnosticsRoots implements the diagnostics roots operation.
func diagnosticsRoots(cwd string) []string {
	var roots []string
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		roots = append(roots, filepath.Join(home, ".tastecode", "doctor"))
	}
	if strings.TrimSpace(cwd) != "" {
		roots = append(roots,
			filepath.Join(cwd, ".tastecode", "diagnostics"),
			filepath.Join(cwd, ".tastecode", "doctor"),
		)
	}
	return dedupeCleanPaths(roots)
}

// diagnosticsRoot implements the diagnostics root operation.
func diagnosticsRoot(cwd string) string {
	roots := diagnosticsRoots(cwd)
	if len(roots) > 0 {
		return roots[0]
	}
	return filepath.Join(cwd, ".tastecode", "doctor")
}

// dedupeCleanPaths implements the dedupe clean paths operation.
func dedupeCleanPaths(paths []string) []string {
	seen := map[string]bool{}
	var deduped []string
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		cleaned := filepath.Clean(path)
		key := cleaned
		if resolved, err := filepath.EvalSymlinks(cleaned); err == nil && strings.TrimSpace(resolved) != "" {
			key = filepath.Clean(resolved)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		deduped = append(deduped, cleaned)
	}
	return deduped
}

// diagnosticIssuePaths implements the diagnostic issue paths operation.
func diagnosticIssuePaths(cwd, sessionID string) []string {
	roots := diagnosticsRoots(cwd)
	paths := make([]string, 0, len(roots))
	for _, root := range roots {
		paths = append(paths, filepath.Join(root, sessionID, "issues.json"))
	}
	return paths
}

// loadDiagnosticsSummary implements the load diagnostics summary operation.
func loadDiagnosticsSummary(cwd, sessionID string) (runtimepkg.ToolErrorDiagnosticsSummary, string, error) {
	paths := diagnosticIssuePaths(cwd, sessionID)
	if len(paths) == 0 {
		paths = []string{filepath.Join(diagnosticsRoot(cwd), sessionID, "issues.json")}
	}
	var missing []string
	for _, issuesPath := range paths {
		summary, err := readDiagnosticsSummaryFile(issuesPath)
		if err == nil {
			if strings.TrimSpace(summary.SessionID) == "" {
				summary.SessionID = sessionID
			}
			return summary, issuesPath, nil
		}
		if !os.IsNotExist(err) {
			return runtimepkg.ToolErrorDiagnosticsSummary{}, issuesPath, err
		}
		missing = append(missing, issuesPath)
	}
	return runtimepkg.ToolErrorDiagnosticsSummary{}, strings.Join(missing, " or "), os.ErrNotExist
}

// readDiagnosticsSummaryFile implements the read diagnostics summary file operation.
func readDiagnosticsSummaryFile(issuesPath string) (runtimepkg.ToolErrorDiagnosticsSummary, error) {
	data, err := os.ReadFile(issuesPath)
	if err != nil {
		return runtimepkg.ToolErrorDiagnosticsSummary{}, err
	}
	var summary runtimepkg.ToolErrorDiagnosticsSummary
	if err := json.Unmarshal(data, &summary); err != nil {
		return runtimepkg.ToolErrorDiagnosticsSummary{}, err
	}
	return summary, nil
}

// availableDiagnosticSessions implements the available diagnostic sessions operation.
func availableDiagnosticSessions(cwd string) ([]string, error) {
	candidates, err := availableDiagnosticSessionCandidates(cwd)
	sessions := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		sessions = append(sessions, candidate.id)
	}
	return sessions, err
}

// availableDiagnosticSessionCandidates implements the available diagnostic session candidates
// operation.
func availableDiagnosticSessionCandidates(cwd string) ([]diagnosticSessionCandidate, error) {
	return diagnosticSessionCandidates(cwd, true)
}

// allDiagnosticSessionCandidates implements the all diagnostic session candidates operation.
func allDiagnosticSessionCandidates(cwd string) ([]diagnosticSessionCandidate, error) {
	return diagnosticSessionCandidates(cwd, false)
}

// diagnosticSessionCandidates implements the diagnostic session candidates operation.
func diagnosticSessionCandidates(cwd string, dedupe bool) ([]diagnosticSessionCandidate, error) {
	roots := diagnosticsRoots(cwd)
	var candidates []diagnosticSessionCandidate
	var firstErr error
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			issuesPath := filepath.Join(root, entry.Name(), "issues.json")
			info, err := os.Stat(issuesPath)
			if err != nil {
				continue
			}
			candidates = append(candidates, diagnosticSessionCandidate{id: entry.Name(), path: issuesPath, root: root, modTime: info.ModTime()})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].modTime.Equal(candidates[j].modTime) {
			if candidates[i].id == candidates[j].id {
				return candidates[i].root < candidates[j].root
			}
			return candidates[i].id < candidates[j].id
		}
		return candidates[i].modTime.After(candidates[j].modTime)
	})
	if !dedupe {
		if firstErr != nil && len(candidates) == 0 {
			return nil, firstErr
		}
		return candidates, nil
	}
	seen := map[string]bool{}
	deduped := candidates[:0]
	for _, candidate := range candidates {
		if seen[candidate.id] {
			continue
		}
		seen[candidate.id] = true
		deduped = append(deduped, candidate)
	}
	if firstErr != nil && len(deduped) == 0 {
		return nil, firstErr
	}
	return deduped, nil
}

// selectAutoDiagnosticSession implements the select auto diagnostic session operation.
func selectAutoDiagnosticSession(cwd string) (diagnosticSessionCandidate, bool) {
	candidates, err := availableDiagnosticSessionCandidates(cwd)
	if err != nil || len(candidates) == 0 {
		return diagnosticSessionCandidate{}, false
	}
	actionable := make([]diagnosticSessionCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		summary, err := readDiagnosticsSummaryFile(candidate.path)
		if err != nil {
			continue
		}
		if summary.IssueCount > 0 || len(summary.Issues) > 0 {
			actionable = append(actionable, candidate)
		}
	}
	if len(actionable) == 0 {
		return diagnosticSessionCandidate{}, false
	}
	sort.SliceStable(actionable, func(i, j int) bool {
		iPriority := diagnosticRootPriority(cwd, actionable[i].root)
		jPriority := diagnosticRootPriority(cwd, actionable[j].root)
		if iPriority != jPriority {
			return iPriority < jPriority
		}
		if actionable[i].modTime.Equal(actionable[j].modTime) {
			return actionable[i].id < actionable[j].id
		}
		return actionable[i].modTime.After(actionable[j].modTime)
	})
	return actionable[0], true
}

// diagnosticRootPriority implements the diagnostic root priority operation.
func diagnosticRootPriority(cwd, root string) int {
	cwd = filepath.Clean(strings.TrimSpace(cwd))
	root = filepath.Clean(strings.TrimSpace(root))
	if cwd != "" {
		switch root {
		case filepath.Join(cwd, ".tastecode", "diagnostics"):
			return 0
		case filepath.Join(cwd, ".tastecode", "doctor"):
			return 1
		}
	}
	return 2
}

// diagnosticsRootsLabel implements the diagnostics roots label operation.
func diagnosticsRootsLabel(cwd string) string {
	roots := diagnosticsRoots(cwd)
	if len(roots) == 0 {
		return diagnosticsRoot(cwd)
	}
	return strings.Join(roots, ", ")
}

// ensureDiagnosticsBugReport implements the ensure diagnostics bug report operation.
func ensureDiagnosticsBugReport(summary runtimepkg.ToolErrorDiagnosticsSummary, issuesPath string) string {
	if strings.TrimSpace(issuesPath) == "" || strings.Contains(issuesPath, " or ") {
		return ""
	}
	reportPath := filepath.Join(filepath.Dir(issuesPath), "BUG_REPORT.md")
	_ = runtimepkg.WriteToolErrorDiagnosticsBugReport(reportPath, summary, issuesPath, filepath.Join(filepath.Dir(issuesPath), "events.jsonl"))
	return reportPath
}

// buildDiagnosticsReport implements the build diagnostics report operation.
func buildDiagnosticsReport(cwd string) (diagnosticsReport, error) {
	report := diagnosticsReport{
		Kind:             "diagnostics_report",
		DiagnosticsRoots: diagnosticsRoots(cwd),
	}
	candidates, err := allDiagnosticSessionCandidates(cwd)
	if err != nil {
		return report, err
	}
	for _, candidate := range candidates {
		summary, err := readDiagnosticsSummaryFile(candidate.path)
		if err != nil {
			return report, fmt.Errorf("read diagnostics summary %s: %w", candidate.path, err)
		}
		if strings.TrimSpace(summary.SessionID) == "" {
			summary.SessionID = candidate.id
		}
		issueCount := diagnosticsSummaryIssueCount(summary)
		reportPath := ensureDiagnosticsBugReport(summary, candidate.path)
		report.Sessions = append(report.Sessions, diagnosticsReportSession{
			SessionID:  summary.SessionID,
			Root:       candidate.root,
			IssuesPath: candidate.path,
			ReportPath: reportPath,
			Summary:    summary,
		})
		report.TotalEvents += summary.TotalEvents
		report.IssueCount += issueCount
	}
	report.SessionCount = len(report.Sessions)
	return report, nil
}

// diagnosticsSummaryIssueCount implements the diagnostics summary issue count operation.
func diagnosticsSummaryIssueCount(summary runtimepkg.ToolErrorDiagnosticsSummary) int {
	if summary.IssueCount > 0 {
		return summary.IssueCount
	}
	return len(summary.Issues)
}

// printAvailableDiagnosticSessions implements the print available diagnostic sessions operation.
func printAvailableDiagnosticSessions(cwd string, format cli.OutputFormat) {
	sessions, err := availableDiagnosticSessions(cwd)
	if format == cli.OutputJSON {
		payload := map[string]any{"kind": "diagnostics_sessions", "sessions": sessions, "diagnostics_roots": diagnosticsRoots(cwd)}
		if err != nil {
			payload["error"] = err.Error()
		}
		_ = json.NewEncoder(os.Stdout).Encode(payload)
		return
	}
	fmt.Println("Tool Error Diagnostics")
	if err != nil {
		fmt.Printf("Could not list diagnostics: %v\n", err)
		return
	}
	if len(sessions) == 0 {
		fmt.Printf("No doctor diagnostics sessions found under %s\n", diagnosticsRootsLabel(cwd))
		return
	}
	fmt.Printf("Roots: %s\n", diagnosticsRootsLabel(cwd))
	fmt.Println("Available sessions:")
	for _, sessionID := range sessions {
		fmt.Printf("  %s\n", sessionID)
	}
	fmt.Println("Run: tastecode doctor <session-id>")
}

// printDiagnosticsReport implements the print diagnostics report operation.
func printDiagnosticsReport(report diagnosticsReport) {
	fmt.Println("Tool Error Diagnostics Report")
	fmt.Printf("Roots: %s\n", strings.Join(report.DiagnosticsRoots, ", "))
	fmt.Printf("Sessions: %d\n", report.SessionCount)
	fmt.Printf("Total events: %d\n", report.TotalEvents)
	fmt.Printf("Issues: %d\n", report.IssueCount)
	if len(report.Sessions) == 0 {
		fmt.Printf("No doctor diagnostics sessions found under %s\n", strings.Join(report.DiagnosticsRoots, ", "))
		return
	}
	for _, session := range report.Sessions {
		summary := session.Summary
		fmt.Println()
		fmt.Printf("Session: %s\n", session.SessionID)
		if summary.WorkspaceRoot != "" {
			fmt.Printf("  Workspace: %s\n", summary.WorkspaceRoot)
		}
		if summary.UpdatedAt != "" {
			fmt.Printf("  Updated: %s\n", summary.UpdatedAt)
		}
		fmt.Printf("  Events: %d\n", summary.TotalEvents)
		fmt.Printf("  Issues: %d\n", diagnosticsSummaryIssueCount(summary))
		fmt.Printf("  Issues file: %s\n", session.IssuesPath)
		fmt.Printf("  Raw events: %s\n", filepath.Join(filepath.Dir(session.IssuesPath), "events.jsonl"))
		if session.ReportPath != "" {
			fmt.Printf("  Bug report: %s\n", session.ReportPath)
		}
		for i, issue := range summary.Issues {
			fmt.Printf("  %d. %s\n", i+1, issue.Fingerprint)
			fmt.Printf("     Tool: %s\n", firstNonEmptyString(issue.ToolName, issue.CanonicalToolName))
			fmt.Printf("     Count: %d\n", issue.Count)
			if issue.FirstSeen != "" || issue.LastSeen != "" {
				fmt.Printf("     Seen: %s -> %s\n", issue.FirstSeen, issue.LastSeen)
			}
			if issue.LatestError != "" {
				fmt.Printf("     Latest error: %s\n", issue.LatestError)
			}
			if issue.NormalizedError != "" {
				fmt.Printf("     Normalized: %s\n", issue.NormalizedError)
			}
		}
	}
}

// printDiagnosticsSummary implements the print diagnostics summary operation.
func printDiagnosticsSummary(summary runtimepkg.ToolErrorDiagnosticsSummary, issuesPath string) {
	fmt.Println("Tool Error Diagnostics")
	fmt.Printf("Session: %s\n", summary.SessionID)
	if summary.WorkspaceRoot != "" {
		fmt.Printf("Workspace: %s\n", summary.WorkspaceRoot)
	}
	if summary.UpdatedAt != "" {
		fmt.Printf("Updated: %s\n", summary.UpdatedAt)
	}
	fmt.Printf("Total events: %d\n", summary.TotalEvents)
	fmt.Printf("Issues: %d\n", summary.IssueCount)
	fmt.Printf("Issues file: %s\n", issuesPath)
	fmt.Printf("Raw events: %s\n", filepath.Join(filepath.Dir(issuesPath), "events.jsonl"))
	if reportPath := ensureDiagnosticsBugReport(summary, issuesPath); reportPath != "" {
		fmt.Printf("Bug report: %s\n", reportPath)
	}
	if status, ok := readDiagnosticsFixStatus(issuesPath); ok {
		fmt.Printf("Fix status: %s\n", status.Status)
		if status.FixedIssue != "" {
			fmt.Printf("Fixed issue: %s\n", status.FixedIssue)
		}
		fmt.Printf("Fix status file: %s\n", status.StatusPath)
	}
	if len(summary.Issues) == 0 {
		return
	}
	fmt.Println()
	for i, issue := range summary.Issues {
		fmt.Printf("%d. %s\n", i+1, issue.Fingerprint)
		fmt.Printf("   Tool: %s\n", firstNonEmptyString(issue.ToolName, issue.CanonicalToolName))
		fmt.Printf("   Count: %d\n", issue.Count)
		if issue.FirstSeen != "" || issue.LastSeen != "" {
			fmt.Printf("   Seen: %s -> %s\n", issue.FirstSeen, issue.LastSeen)
		}
		if issue.LatestError != "" {
			fmt.Printf("   Latest error: %s\n", issue.LatestError)
		}
		if issue.NormalizedError != "" {
			fmt.Printf("   Normalized: %s\n", issue.NormalizedError)
		}
	}
}

// runLocalDoctor implements the run local doctor operation.
func runLocalDoctor(format cli.OutputFormat) {
	checks := collectDoctorChecks()
	summary := summarizeDoctorChecks(checks)
	if format == cli.OutputJSON {
		payload := map[string]interface{}{
			"kind":    "doctor",
			"checks":  checks,
			"summary": summary,
		}
		data, err := json.Marshal(payload)
		if err != nil {
			fmt.Println(`{"kind":"doctor","checks":[],"summary":{"total":0,"ok":0,"warnings":0,"failures":1},"error":"marshal doctor output"}`)
			return
		}
		fmt.Println(string(data))
		return
	}

	fmt.Println("Doctor")
	fmt.Printf("  Summary          %d ok, %d warnings, %d failures\n", summary.OK, summary.Warnings, summary.Failures)
	fmt.Println("  Checks")
	for _, check := range checks {
		fmt.Printf("    %-8s %-22s %s\n", check.Status, check.Name, check.Message)
	}
}

// runLocalDoctorWithDiagnosticSessions implements the run local doctor with diagnostic
// sessions operation.
func runLocalDoctorWithDiagnosticSessions(cwd string, format cli.OutputFormat) {
	checks := collectDoctorChecks()
	summary := summarizeDoctorChecks(checks)
	sessions, sessionsErr := availableDiagnosticSessions(cwd)
	if format == cli.OutputJSON {
		payload := map[string]interface{}{
			"kind":                "doctor",
			"checks":              checks,
			"summary":             summary,
			"diagnostic_sessions": sessions,
			"diagnostics_root":    diagnosticsRoot(cwd),
			"diagnostics_roots":   diagnosticsRoots(cwd),
		}
		if sessionsErr != nil {
			payload["diagnostic_sessions_error"] = sessionsErr.Error()
		}
		data, err := json.Marshal(payload)
		if err != nil {
			fmt.Println(`{"kind":"doctor","checks":[],"summary":{"total":0,"ok":0,"warnings":0,"failures":1},"error":"marshal doctor output"}`)
			return
		}
		fmt.Println(string(data))
		return
	}

	fmt.Println("Doctor")
	fmt.Printf("  Summary          %d ok, %d warnings, %d failures\n", summary.OK, summary.Warnings, summary.Failures)
	fmt.Println("  Checks")
	for _, check := range checks {
		fmt.Printf("    %-8s %-22s %s\n", check.Status, check.Name, check.Message)
	}
	fmt.Println()
	fmt.Println("Tool Error Diagnostics")
	if sessionsErr != nil {
		fmt.Printf("  Could not list diagnostics: %v\n", sessionsErr)
		return
	}
	if len(sessions) == 0 {
		fmt.Printf("  No doctor diagnostics sessions found under %s\n", diagnosticsRootsLabel(cwd))
		return
	}
	fmt.Printf("  Roots: %s\n", diagnosticsRootsLabel(cwd))
	fmt.Println("  Available sessions:")
	for _, sessionID := range sessions {
		fmt.Printf("    %s\n", sessionID)
	}
	fmt.Println("  Run: tastecode doctor <session-id>")
}

// runAuthCommand implements the run auth command operation.
func runAuthCommand(args string, format cli.OutputFormat) error {
	command, tokenPath, manual, err := parseAuthCommandArgs(args)
	if err != nil {
		return err
	}
	switch command {
	case "status":
		status := api.CodexOAuthStatus(tokenPath)
		printCodexOAuthStatus(status, format)
		return nil
	case "refresh":
		status, err := api.RefreshCodexOAuthTokenFile(tokenPath)
		if err != nil {
			return err
		}
		printCodexOAuthStatus(status, format)
		return nil
	case "login":
		opts := api.CodexOAuthLoginOptions{
			TokenPath: tokenPath,
			OnAuthURL: func(authURL string) {
				if format == cli.OutputJSON {
					return
				}
				fmt.Println("OpenAI Codex OAuth")
				fmt.Printf("  Auth URL         %s\n", authURL)
				fmt.Println("  Callback         http://localhost:1455/auth/callback")
			},
			Prompt: func(prompt string) (string, error) {
				if format == cli.OutputJSON {
					fmt.Fprint(os.Stderr, prompt)
				} else {
					fmt.Print(prompt)
				}
				line, readErr := bufio.NewReader(os.Stdin).ReadString('\n')
				return strings.TrimSpace(line), readErr
			},
		}
		if !manual {
			opts.OpenURL = openBrowserURL
		} else {
			opts.ManualFallbackDelay = time.Nanosecond
		}
		result, err := api.LoginCodexOAuth(context.Background(), opts)
		if err != nil {
			return err
		}
		if format == cli.OutputJSON {
			payload := map[string]interface{}{
				"kind":      "auth",
				"provider":  "codex",
				"status":    "ok",
				"path":      result.TokenPath,
				"accountId": result.AccountID,
				"expiresAt": result.ExpiresAt,
			}
			data, marshalErr := json.Marshal(payload)
			if marshalErr != nil {
				return marshalErr
			}
			fmt.Println(string(data))
			return nil
		}
		fmt.Println("OpenAI Codex OAuth complete")
		fmt.Printf("  Account          %s\n", result.AccountID)
		fmt.Printf("  Saved            %s\n", result.TokenPath)
		if !result.ExpiresAt.IsZero() {
			fmt.Printf("  Expires          %s\n", result.ExpiresAt.Format(time.RFC3339))
		}
		return nil
	default:
		return fmt.Errorf("unknown auth command %q", command)
	}
}

// parseAuthCommandArgs implements the parse auth command args operation.
func parseAuthCommandArgs(args string) (command string, tokenPath string, manual bool, err error) {
	command = "status"
	tokens := strings.Fields(args)
	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		switch token {
		case "codex", "chatgpt", "openai-codex", "openai_codex":
			continue
		case "status", "login", "refresh":
			command = token
		case "--manual":
			manual = true
		case "--token-path":
			if i+1 >= len(tokens) {
				return "", "", false, fmt.Errorf("--token-path requires a path")
			}
			tokenPath = tokens[i+1]
			i++
		default:
			if strings.HasPrefix(token, "--token-path=") {
				tokenPath = strings.TrimPrefix(token, "--token-path=")
				if tokenPath == "" {
					return "", "", false, fmt.Errorf("--token-path requires a path")
				}
				continue
			}
			if token == "--help" || token == "-h" || token == "help" {
				return "", "", false, fmt.Errorf("usage: tastecode auth [status|login|refresh] [--token-path PATH] [--manual]")
			}
			return "", "", false, fmt.Errorf("unknown auth argument %q", token)
		}
	}
	return command, tokenPath, manual, nil
}

// printCodexOAuthStatus implements the print codex o auth status operation.
func printCodexOAuthStatus(status api.CodexOAuthFileStatus, format cli.OutputFormat) {
	if format == cli.OutputJSON {
		payload := map[string]interface{}{
			"kind":     "auth",
			"provider": "codex",
			"status":   status,
		}
		data, err := json.Marshal(payload)
		if err != nil {
			fmt.Println(`{"kind":"auth","provider":"codex","error":"marshal status"}`)
			return
		}
		fmt.Println(string(data))
		return
	}
	fmt.Println("OpenAI Codex OAuth")
	fmt.Printf("  Path             %s\n", status.Path)
	fmt.Printf("  Exists           %t\n", status.Exists)
	fmt.Printf("  Valid            %t\n", status.Valid)
	fmt.Printf("  Refresh token    %t\n", status.HasRefreshToken)
	if status.AccountID != "" {
		fmt.Printf("  Account          %s\n", status.AccountID)
	}
	if !status.ExpiresAt.IsZero() {
		fmt.Printf("  Expires          %s\n", status.ExpiresAt.Format(time.RFC3339))
	}
}

// openBrowserURL implements the open browser url operation.
func openBrowserURL(rawURL string) error {
	var cmd *exec.Cmd
	switch goruntime.GOOS {
	case "darwin":
		cmd = exec.Command("open", rawURL)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
	default:
		cmd = exec.Command("xdg-open", rawURL)
	}
	return cmd.Start()
}

// notifyMacOS implements the notify mac os operation.
func notifyMacOS(title, subtitle, message string) error {
	if goruntime.GOOS != "darwin" {
		return nil
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return nil
	}
	args := []string{"-e", fmt.Sprintf("display notification %s with title %s", appleScriptQuote(message), appleScriptQuote(title))}
	if strings.TrimSpace(subtitle) != "" {
		args[1] += " subtitle " + appleScriptQuote(subtitle)
	}
	cmd := exec.Command("osascript", args...)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("macOS notification failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// appleScriptQuote implements the apple script quote operation.
func appleScriptQuote(value string) string {
	data, err := json.Marshal(value)
	if err != nil {
		return `""`
	}
	return string(data)
}

// startCloudflareQuickTunnel implements the start cloudflare quick tunnel operation.
func startCloudflareQuickTunnel(ctx context.Context, localURL string, out *os.File) (string, func(), error) {
	if _, err := exec.LookPath("cloudflared"); err != nil {
		return "", nil, fmt.Errorf("cloudflared is not installed or not on PATH")
	}
	if configPath, ok := cloudflaredNamedTunnelConfigPath(); ok {
		return startCloudflareNamedTunnel(ctx, configPath, out)
	}
	ctx, cancel := context.WithCancel(ctx)
	configFile, err := os.CreateTemp("", "tastecode-cloudflared-*.yml")
	if err != nil {
		cancel()
		return "", nil, err
	}
	configPath := configFile.Name()
	if _, err := fmt.Fprintf(configFile, "url: %s\n", localURL); err != nil {
		_ = configFile.Close()
		_ = os.Remove(configPath)
		cancel()
		return "", nil, err
	}
	if err := configFile.Close(); err != nil {
		_ = os.Remove(configPath)
		cancel()
		return "", nil, err
	}
	protocol := strings.TrimSpace(os.Getenv("TASTECODE_CLOUDFLARED_PROTOCOL"))
	if protocol == "" {
		protocol = "http2"
	}
	cmd := exec.CommandContext(ctx, "cloudflared", "tunnel", "--protocol", protocol, "--config", configPath, "--url", localURL)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = os.Remove(configPath)
		cancel()
		return "", nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		_ = os.Remove(configPath)
		cancel()
		return "", nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = os.Remove(configPath)
		cancel()
		return "", nil, err
	}
	cleanup := func() {
		cancel()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = os.Remove(configPath)
	}
	urlCh := make(chan string, 1)
	scanTunnelOutput := func(scanner *bufio.Scanner) {
		re := regexp.MustCompile(`https://[a-zA-Z0-9.-]+\.trycloudflare\.com`)
		for scanner.Scan() {
			line := scanner.Text()
			if out != nil {
				fmt.Fprintln(out, line)
			}
			if match := re.FindString(line); match != "" {
				select {
				case urlCh <- strings.TrimRight(match, "/"):
				default:
				}
			}
		}
	}
	go scanTunnelOutput(bufio.NewScanner(stdout))
	go scanTunnelOutput(bufio.NewScanner(stderr))

	select {
	case tunnelURL := <-urlCh:
		if out != nil {
			fmt.Fprintf(out, "Cloudflare tunnel URL %s\n", tunnelURL)
		}
		return tunnelURL, cleanup, nil
	case <-time.After(20 * time.Second):
		cleanup()
		return "", nil, fmt.Errorf("timed out waiting for cloudflared tunnel URL")
	case <-ctx.Done():
		cleanup()
		return "", nil, ctx.Err()
	}
}

// cloudflaredNamedTunnelConfigPath returns the managed tunnel config for the default
// TasteCode domain. Set TASTECODE_CLOUDFLARED_CONFIG=off to force a quick
// trycloudflare.com tunnel instead.
func cloudflaredNamedTunnelConfigPath() (string, bool) {
	configured := strings.TrimSpace(os.Getenv("TASTECODE_CLOUDFLARED_CONFIG"))
	if strings.EqualFold(configured, "off") || strings.EqualFold(configured, "false") || strings.EqualFold(configured, "quick") {
		return "", false
	}
	candidates := []string{}
	if configured != "" {
		candidates = append(candidates, os.ExpandEnv(configured))
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, ".tastecode", "cloudflared-tastecode.yml"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".tastecode", "cloudflared-tastecode.yml"))
	}
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, true
		}
	}
	return "", false
}

func startCloudflareNamedTunnel(ctx context.Context, configPath string, out *os.File) (string, func(), error) {
	ctx, cancel := context.WithCancel(ctx)
	protocol := strings.TrimSpace(os.Getenv("TASTECODE_CLOUDFLARED_PROTOCOL"))
	args := []string{"tunnel"}
	if protocol != "" {
		args = append(args, "--protocol", protocol)
	}
	args = append(args, "--config", configPath, "run")
	cmd := exec.CommandContext(ctx, "cloudflared", args...)
	cmd.Stdout = out
	cmd.Stderr = out
	if err := cmd.Start(); err != nil {
		cancel()
		return "", nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	cleanup := func() {
		cancel()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}
	if out != nil {
		fmt.Fprintf(out, "Cloudflare named tunnel URL %s (config %s)\n", webui.DefaultPublicBaseURL, configPath)
	}
	return webui.DefaultPublicBaseURL, cleanup, nil
}

type doctorCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}
type doctorSummary struct {
	Total    int `json:"total"`
	OK       int `json:"ok"`
	Warnings int `json:"warnings"`
	Failures int `json:"failures"`
}

// collectDoctorChecks implements the collect doctor checks operation.
func collectDoctorChecks() []doctorCheck {
	var checks []doctorCheck
	cwd, err := os.Getwd()
	if err != nil {
		return append(checks, doctorCheck{Name: "cwd", Status: "failure", Message: "cannot read current working directory", Detail: err.Error()})
	}
	checks = append(checks, doctorCheck{Name: "cwd", Status: "ok", Message: cwd})

	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		checks = append(checks, doctorCheck{Name: "config", Status: "failure", Message: "configuration failed to load", Detail: err.Error()})
	} else {
		checks = append(checks, doctorCheck{Name: "config", Status: "ok", Message: fmt.Sprintf("%d config files loaded", len(cfg.LoadedEntries))})
		checks = append(checks, doctorProviderCheck(cfg))
		checks = append(checks, doctorMCPCommandChecks(cfg.FeatureConfig.Mcp)...)
	}

	if store, err := session.FromCwd(cwd); err != nil {
		checks = append(checks, doctorCheck{Name: "sessions", Status: "failure", Message: "session directory is not writable", Detail: err.Error()})
	} else {
		checks = append(checks, doctorCheck{Name: "sessions", Status: "ok", Message: store.SessionsDir()})
	}

	if path, err := exec.LookPath("git"); err != nil {
		checks = append(checks, doctorCheck{Name: "git", Status: "warning", Message: "git executable not found"})
	} else if out, err := exec.Command("git", "-C", cwd, "rev-parse", "--is-inside-work-tree").CombinedOutput(); err != nil {
		checks = append(checks, doctorCheck{Name: "git", Status: "warning", Message: "current directory is not a git worktree", Detail: strings.TrimSpace(string(out))})
	} else {
		checks = append(checks, doctorCheck{Name: "git", Status: "ok", Message: path})
	}

	if path, err := exec.LookPath("go"); err != nil {
		checks = append(checks, doctorCheck{Name: "go", Status: "warning", Message: "go executable not found"})
	} else if out, err := exec.Command(path, "version").CombinedOutput(); err != nil {
		checks = append(checks, doctorCheck{Name: "go", Status: "warning", Message: "go version failed", Detail: strings.TrimSpace(string(out))})
	} else {
		checks = append(checks, doctorCheck{Name: "go", Status: "ok", Message: strings.TrimSpace(string(out))})
	}
	checks = append(checks, doctorRuntimeCostCheck())

	return checks
}

// doctorRuntimeCostCheck implements the doctor runtime cost check operation.
func doctorRuntimeCostCheck() doctorCheck {
	var mem goruntime.MemStats
	goruntime.ReadMemStats(&mem)
	status := "ok"
	if mem.Sys > 1024*1024*1024 || goruntime.NumGoroutine() > 1000 {
		status = "warning"
	}
	return doctorCheck{
		Name:   "go-runtime-cost",
		Status: status,
		Message: fmt.Sprintf(
			"%s %s/%s cpus=%d goroutines=%d heap=%s reserved=%s gc=%d",
			goruntime.Version(),
			goruntime.GOOS,
			goruntime.GOARCH,
			goruntime.NumCPU(),
			goruntime.NumGoroutine(),
			formatDoctorBytes(mem.Alloc),
			formatDoctorBytes(mem.Sys),
			mem.NumGC,
		),
	}
}

// formatDoctorBytes implements the format doctor bytes operation.
func formatDoctorBytes(value uint64) string {
	const mib = 1024 * 1024
	if value < mib {
		return fmt.Sprintf("%dB", value)
	}
	return fmt.Sprintf("%.1fMiB", float64(value)/mib)
}

// doctorProviderCheck implements the doctor provider check operation.
func doctorProviderCheck(cfg *config.RuntimeConfig) doctorCheck {
	provider := "anthropic"
	if cfg != nil && cfg.FeatureConfig.DefaultProvider != nil && strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider) != "" {
		provider = strings.ToLower(strings.TrimSpace(*cfg.FeatureConfig.DefaultProvider))
	}
	envName := providerAPIKeyEnv(provider)
	if envName == "" {
		return doctorCheck{Name: "provider", Status: "warning", Message: fmt.Sprintf("unknown provider %q", provider)}
	}
	if strings.TrimSpace(os.Getenv(envName)) == "" {
		return doctorCheck{Name: "provider", Status: "warning", Message: fmt.Sprintf("%s is not set for provider %s", envName, provider)}
	}
	return doctorCheck{Name: "provider", Status: "ok", Message: fmt.Sprintf("%s configured for %s", envName, provider)}
}

// providerAPIKeyEnv implements the provider api key env operation.
func providerAPIKeyEnv(provider string) string {
	switch provider {
	case "anthropic":
		return "ANTHROPIC_API_KEY"
	case "openai":
		return "OPENAI_API_KEY"
	case "xai":
		return "XAI_API_KEY"
	case "dashscope":
		return "DASHSCOPE_API_KEY"
	default:
		return ""
	}
}

// doctorMCPCommandChecks implements the doctor mcp command checks operation.
func doctorMCPCommandChecks(collection config.McpConfigCollection) []doctorCheck {
	configs := mcpServerConfigsFromConfig(collection)
	if len(configs) == 0 {
		return nil
	}
	checks := make([]doctorCheck, 0, len(configs))
	for _, server := range configs {
		name := "mcp:" + server.Name
		transport := strings.ToLower(strings.TrimSpace(server.Transport))
		if transport == "" {
			transport = "stdio"
		}
		if transport != "stdio" {
			if strings.TrimSpace(server.URL) == "" {
				checks = append(checks, doctorCheck{Name: name, Status: "warning", Message: fmt.Sprintf("%s URL is empty", transport)})
				continue
			}
			message := fmt.Sprintf("remote %s endpoint %s", transport, server.URL)
			if strings.Contains(strings.ToLower(server.Name), "cloudflare") && strings.TrimSpace(server.HeadersHelper) != "" && strings.TrimSpace(os.Getenv("CLOUDFLARE_API_TOKEN")) == "" {
				message += " (set CLOUDFLARE_API_TOKEN for authenticated tools)"
			}
			checks = append(checks, doctorCheck{Name: name, Status: "ok", Message: message})
			continue
		}
		if strings.TrimSpace(server.Command) == "" {
			checks = append(checks, doctorCheck{Name: name, Status: "warning", Message: "stdio command is empty"})
			continue
		}
		if path, err := exec.LookPath(server.Command); err != nil {
			checks = append(checks, doctorCheck{Name: name, Status: "warning", Message: fmt.Sprintf("command %q not found", server.Command)})
		} else {
			checks = append(checks, doctorCheck{Name: name, Status: "ok", Message: path})
		}
	}
	return checks
}

// summarizeDoctorChecks implements the summarize doctor checks operation.
func summarizeDoctorChecks(checks []doctorCheck) doctorSummary {
	summary := doctorSummary{Total: len(checks)}
	for _, check := range checks {
		switch check.Status {
		case "ok":
			summary.OK++
		case "warning":
			summary.Warnings++
		case "failure":
			summary.Failures++
		}
	}
	return summary
}
