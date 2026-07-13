// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// renderCodeReviewDiffBlock implements the render code review diff block operation.
func renderCodeReviewDiffBlock(entry bubbleEntry, width int) []string {
	return renderCodeReviewDiffBlockWithFrame(entry, width, 0)
}

// renderCodeReviewDiffBlockWithFrame implements the render code review diff block with frame
// operation.
func renderCodeReviewDiffBlockWithFrame(entry bubbleEntry, width int, frame int) []string {
	var lines []string
	statusRenderedFirst := entry.Streaming && entry.Finish == ""
	if statusRenderedFirst {
		lines = append(lines, renderAssistantStreamingStatusLine(entry, frame))
		lines = append(lines, "")
		lines = append(lines, renderAssistantTextLine("  Code changes"))
	} else {
		lines = append(lines, assistantBullet(entry, frame)+responseStyle.Render(" Code changes"))
	}
	for _, raw := range strings.Split(entry.Content, "\n") {
		if strings.HasPrefix(strings.TrimSpace(raw), "```") {
			continue
		}
		if raw == "" {
			lines = append(lines, "")
			continue
		}
		lines = append(lines, renderCodeReviewDiffLine(raw, max(1, width-2)))
	}
	lines = append(lines, "")
	lines = append(lines, renderChangedFilesSummary(entry.ChangedFiles, entry.ChangedStats, width)...)
	lines = append(lines, "")
	return lines
}

// renderTurnPreviewImages implements the render turn preview images operation.
func renderTurnPreviewImages(paths []string, width int) []string {
	paths = uniqueStrings(paths)
	if len(paths) == 0 {
		return nil
	}
	path := strings.TrimSpace(paths[0])
	if path == "" {
		return nil
	}
	var lines []string
	lineWidth := max(20, width-2)
	lines = append(lines, changedFileSummaryHeaderStyle.Width(lineWidth).Render("  browser preview:"))
	if preview := renderSmallImagePreview(path, 32, 10); len(preview) > 0 {
		for _, line := range preview {
			lines = append(lines, responseStyle.Render("  ")+line)
		}
	}
	lines = append(lines, changedFileSummaryLineStyle.Render("  image asset: "+shortenMiddle(path, max(8, lineWidth-15))))
	return lines
}

// renderChangedFilesSummary implements the render changed files summary operation.
func renderChangedFilesSummary(files []string, stats []changedFileSummary, width int) []string {
	stats = normalizeChangedFileSummaries(stats, files)
	if len(stats) == 0 {
		return nil
	}
	label := "files changed"
	if len(stats) == 1 {
		label = "file changed"
	}
	lineWidth := max(20, width-2)
	lines := []string{changedFileSummaryHeaderStyle.Width(lineWidth).Render(fmt.Sprintf("  %s:", label))}
	for _, stat := range stats {
		lines = append(lines, renderChangedFileSummaryLine(stat, lineWidth))
	}
	return lines
}

// renderChangedFileSummaryLine implements the render changed file summary line operation.
func renderChangedFileSummaryLine(stat changedFileSummary, width int) string {
	width = max(20, width)
	addText := fmt.Sprintf("  +%d", stat.Added)
	removeText := fmt.Sprintf(" -%d", stat.Removed)
	pathWidth := max(8, width-2-utf8Runes(addText)-utf8Runes(removeText))
	pathText := "  " + shortenMiddle(stat.Path, pathWidth)
	visibleWidth := utf8Runes(pathText) + utf8Runes(addText) + utf8Runes(removeText)
	padding := strings.Repeat(" ", max(0, width-visibleWidth))
	return changedFileSummaryLineStyle.Render(pathText) +
		changedFileSummaryAddStyle.Render(addText) +
		changedFileSummaryRemoveStyle.Render(removeText) +
		changedFileSummaryLineStyle.Render(padding)
}

// renderCodeReviewDiffLine implements the render code review diff line operation.
func renderCodeReviewDiffLine(line string, width int) string {
	line = fitLine(line, width)
	display := "  " + line
	lineWidth := max(1, width+2)
	switch {
	case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") || strings.HasPrefix(line, "@@") || isDiffMetaPrefix(line):
		return diffMetaStyle.Render(display)
	case strings.HasPrefix(line, "+"):
		return diffAddStyle.Width(lineWidth).Render(display)
	case strings.HasPrefix(line, "-"):
		return diffRemoveStyle.Width(lineWidth).Render(display)
	default:
		return diffContextStyle.Render(display)
	}
}

// looksLikeCodeReviewDiff implements the looks like code review diff operation.
func looksLikeCodeReviewDiff(content string) bool {
	if strings.TrimSpace(content) == "" {
		return false
	}
	hasAdd := false
	hasRemove := false
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "diff --git ") || strings.HasPrefix(line, "@@") {
			return true
		}
		if strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") {
			continue
		}
		if strings.HasPrefix(line, "+") {
			hasAdd = true
			continue
		}
		if strings.HasPrefix(line, "-") {
			hasRemove = true
		}
	}
	return hasAdd && hasRemove
}

// renderErrorBlock implements the render error block operation.
func renderErrorBlock(entry bubbleEntry, width int) []string {
	var lines []string
	contentWidth := max(1, width-2)
	for i, line := range wrapText(entry.Content, contentWidth) {
		if strings.TrimSpace(line) == "" && i == 0 {
			line = "(error)"
		}
		if i == 0 {
			lines = append(lines, errorStyle.Render("● "+line))
			continue
		}
		lines = append(lines, errorStyle.Render("  "+line))
	}
	lines = append(lines, "")
	lines = append(lines, mutedStyle.Render("* Cooked for "+formatCookedDuration(entry.Duration)))
	lines = append(lines, "")
	return lines
}

// renderToolBlock implements the render tool block operation.
func renderToolBlock(entry bubbleEntry, width int, showOutput bool) []string {
	return renderToolBlockWithFrame(entry, width, showOutput, 0)
}

// renderToolSectionWithFrame implements the render tool section with frame operation.
func renderToolSectionWithFrame(entries []bubbleEntry, width int, showOutput bool, frame int) []string {
	if len(entries) == 0 {
		return nil
	}
	innerWidth := max(20, width-2)
	lines := []string{renderToolLoopAggregateRow(entries, innerWidth, frame, showOutput)}
	groups := groupToolEntries(entries)
	if !showOutput && !toolGroupsDefaultExpanded(groups) {
		lines = append(lines, "")
		return lines
	}
	for idx, group := range groups {
		renderGroup := group
		groupShowOutput := showOutput
		if !showOutput {
			if !toolGroupDefaultsExpanded(group) {
				continue
			}
			renderGroup = defaultExpandedToolGroup(group)
			if len(renderGroup.Entries) == 0 {
				continue
			}
			groupShowOutput = true
		}
		block := trimTrailingBlankLines(renderToolGroupWithFrame(renderGroup, innerWidth, groupShowOutput, frame, idx+1, len(groups)))
		for _, line := range block {
			lines = append(lines, "  "+line)
		}
	}
	lines = append(lines, "")
	return lines
}

// renderCollapsedTodoToolRows implements the render collapsed todo tool rows operation.
func renderCollapsedTodoToolRows(entries []bubbleEntry, width int, frame int) []string {
	var lines []string
	todoIndex := 0
	todoTotal := 0
	for _, entry := range entries {
		if isTodoToolName(entry.ToolName) {
			todoTotal++
		}
	}
	for _, entry := range entries {
		if !isTodoToolName(entry.ToolName) {
			continue
		}
		todoIndex++
		block := trimTrailingBlankLines(renderToolBlockRowWithFrame(entry, max(20, width-2), false, frame, todoIndex, todoTotal))
		for _, line := range block {
			lines = append(lines, "  "+line)
		}
	}
	return lines
}

// renderCollapsedToolPreviewRows renders compact inline per-tool summaries under the aggregate
// row. The collapsed view should still communicate what each tool did, a short result preview,
// and any file-difference line totals without requiring ctrl+o.
func renderCollapsedToolPreviewRows(entries []bubbleEntry, width int, frame int) []string {
	var lines []string
	for idx, entry := range entries {
		var block []string
		if isTodoToolName(entry.ToolName) {
			block = trimTrailingBlankLines(renderToolBlockRowWithFrame(entry, max(20, width-2), false, frame, idx+1, len(entries)))
		} else {
			block = trimTrailingBlankLines(renderCollapsedToolPreviewRow(entry, max(20, width-2), frame, idx+1, len(entries)))
		}
		for _, line := range block {
			lines = append(lines, "  "+line)
		}
	}
	return lines
}

// renderCollapsedRelevantToolPreviewRows renders compact, safe per-tool rows for the tools where
// the target is useful in compact mode: searching, reading, writing, and editing. Other tools stay
// behind ctrl+o so commands, raw output, and unknown plugin data do not leak into compact mode.
func renderCollapsedRelevantToolPreviewRows(entries []bubbleEntry, width int, frame int) []string {
	var lines []string
	for _, entry := range entries {
		row := collapsedRelevantToolPreviewText(entry)
		if row == "" {
			continue
		}
		if status := collapsedToolStatus(entry); status != "" {
			row += "  ·  " + status
		}
		if diff := collapsedToolDifferenceSummary(entry); diff != "" {
			row += "  ·  " + diff
		}
		if entry.Running && !entry.IsError {
			row = runningToolCallRevealText(row, frame)
		} else if entry.IsError {
			row = toolErrorHeaderStyle.Render(row)
		} else {
			row = toolDoneDetailStyle.Render(row)
		}
		lines = append(lines, "  "+fitLine(row, max(1, width-2)))
	}
	return lines
}

// collapsedRelevantToolPreviewText returns a plain-English compact row for tools whose target is
// useful and safe to show in compact mode.
func collapsedRelevantToolPreviewText(entry bubbleEntry) string {
	input, _ := parseJSONMap(entry.ToolInput)
	output, _ := parseJSONMap(entry.Content)
	switch strings.ToLower(strings.TrimSpace(entry.ToolName)) {
	case "read_file", "read":
		if path := compactToolHeaderPath(firstToolHeaderString(input, output, "path", "filePath", "file_path", "filename", "filepath")); path != "" {
			return "◇ Reading file " + path
		}
		return "◇ Reading file"
	case "write_file", "create_file", "write":
		if path := compactToolHeaderPath(firstToolHeaderString(input, output, "path", "filePath", "file_path", "filename", "filepath")); path != "" {
			return "◇ Writing file " + path
		}
		return "◇ Writing file"
	case "edit_file", "notebook_edit", "edit":
		if path := compactToolHeaderPath(firstToolHeaderString(input, output, "path", "filePath", "file_path", "filename", "filepath")); path != "" {
			return "◇ Editing file " + path
		}
		return "◇ Editing file"
	case "rg", "grep_search", "grep":
		query := firstToolHeaderString(input, output, "pattern", "query")
		path := firstToolHeaderString(input, output, "path", "cwd", "directory", "dir")
		if query != "" && path != "" {
			return "◇ Searching project for \"" + compactLiveToolValue(query) + "\" in " + compactLiveToolValue(path)
		}
		if query != "" {
			return "◇ Searching project for \"" + compactLiveToolValue(query) + "\""
		}
		if path != "" {
			return "◇ Searching project in " + compactLiveToolValue(path)
		}
		return "◇ Searching project"
	case "glob_search", "glob":
		pattern := firstToolHeaderString(input, output, "pattern", "query")
		path := firstToolHeaderString(input, output, "path", "cwd", "directory", "dir")
		if pattern != "" && path != "" {
			return "◇ Searching project for " + compactLiveToolValue(pattern) + " in " + compactLiveToolValue(path)
		}
		if pattern != "" {
			return "◇ Searching project for " + compactLiveToolValue(pattern)
		}
		if path != "" {
			return "◇ Searching project in " + compactLiveToolValue(path)
		}
		return "◇ Searching project"
	default:
		return ""
	}
}

// renderCollapsedRunningToolPreviewRows renders only active tool calls in the compact view. This
// keeps completed turns summarized as one safe aggregate line, while still revealing the pending
// call before it executes/finishes.
func renderCollapsedRunningToolPreviewRows(entries []bubbleEntry, width int, frame int) []string {
	var running []bubbleEntry
	for _, entry := range entries {
		if entry.Running && !entry.IsError {
			running = append(running, entry)
		}
	}
	if len(running) == 0 {
		return nil
	}
	return renderCollapsedToolPreviewRows(running, width, frame)
}

// renderCollapsedToolPreviewRow implements a compact one-tool preview row.
func renderCollapsedToolPreviewRow(entry bubbleEntry, width int, frame int, index int, total int) []string {
	rawName := defaultString(entry.ToolName, "tool")
	name := displayToolName(rawName)
	glyph := "◇"
	status := collapsedToolStatus(entry)
	header := glyph + " " + name
	if detail := toolHeaderDetail(rawName, entry); detail != "" {
		header += " " + detail
	}
	if status != "" {
		header += "  ·  " + status
	}
	if diff := collapsedToolDifferenceSummary(entry); diff != "" {
		header += "  ·  " + diff
	}
	if preview := collapsedToolPreviewText(entry, frame, max(12, width-utf8Runes(header)-5)); preview != "" {
		header += "  → " + preview
	}
	if entry.Running && !entry.IsError {
		header = runningToolCallRevealText(header, frame)
	} else if entry.IsError {
		header = toolErrorHeaderStyle.Render(header)
	} else {
		header = toolDoneDetailStyle.Render(header)
	}
	return []string{fitLine(header, max(1, width))}
}

// collapsedToolStatus implements the collapsed tool status operation.
func collapsedToolStatus(entry bubbleEntry) string {
	if entry.IsError {
		return "error"
	}
	if entry.Running {
		return "running"
	}
	return ""
}

// collapsedToolPreviewText returns a concise, single-line output preview for the collapsed tool
// row. It avoids duplicating the header detail and keeps screenshots/read/search/team outputs
// discoverable while preserving the detailed ctrl+o view.
func collapsedToolPreviewText(entry bubbleEntry, frame int, width int) string {
	if entry.Running {
		summary := FormatLiveToolAction(BubbleREPLToolBlock{Name: entry.ToolName, Input: entry.ToolInput, Running: true})
		if summary.Known && strings.TrimSpace(summary.Action) != "" {
			return fitLine(summary.Action, max(1, width))
		}
	}
	if isBashToolName(entry.ToolName) && !entry.Running {
		if _, ok := parseJSONMap(entry.Content); !ok {
			return ""
		}
	}
	lines := toolOutputDisplayLines(entry, false, frame)
	if isSearchPreviewPreferredTool(entry.ToolName) && !entry.Running {
		if preferred := toolOutputDisplayLines(entry, true, frame); len(preferred) > 0 {
			lines = preferred
		}
	}
	if len(lines) == 0 && !entry.Running {
		lines = toolOutputDisplayLines(entry, true, frame)
	}
	for _, line := range lines {
		line = compactWhitespace(stripANSIForToolPreview(line))
		if line == "" || strings.HasPrefix(line, "Code changes") || strings.HasPrefix(line, "@@ ") || strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") || strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-") {
			continue
		}
		return fitLine(line, max(1, width))
	}
	if entry.Running && strings.TrimSpace(entry.ToolInput) != "" {
		return fitLine(summarizeToolInput(entry.ToolInput), max(1, width))
	}
	return ""
}

// isSearchPreviewPreferredTool returns true when the expanded formatter has better compact
// count wording than generic JSON field rendering.
func isSearchPreviewPreferredTool(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "grep_search", "grep", "glob_search", "glob":
		return true
	default:
		return false
	}
}

// collapsedToolDifferenceSummary returns a compact difference line for file-changing tools.
func collapsedToolDifferenceSummary(entry bubbleEntry) string {
	stats := changedFileSummariesFromToolEntry(entry)
	if len(stats) == 0 {
		return ""
	}
	files := len(stats)
	added := 0
	removed := 0
	for _, stat := range stats {
		added += max(0, stat.Added)
		removed += max(0, stat.Removed)
	}
	parts := []string{countLabel(files, "file", "files")}
	if added > 0 || removed > 0 {
		parts = append(parts, fmt.Sprintf("+%d -%d", added, removed))
	}
	return strings.Join(parts, " ")
}

// stripANSIForToolPreview removes terminal escape sequences before measuring or compacting
// inline preview text.
func stripANSIForToolPreview(value string) string {
	var b strings.Builder
	runes := []rune(value)
	for i := 0; i < len(runes); i++ {
		if runes[i] == '\x1b' && i+1 < len(runes) && runes[i+1] == '[' {
			i += 2
			for i < len(runes) && (runes[i] < '@' || runes[i] > '~') {
				i++
			}
			continue
		}
		b.WriteRune(runes[i])
	}
	return b.String()
}

type toolEntryGroup struct {
	Entries   []bubbleEntry
	Exploring bool
}

type toolLoopAggregateSummary struct {
	Total       int
	Running     int
	Failed      int
	Completed   int
	Status      string
	Phase       string
	Detail      string
	DetailEntry *bubbleEntry
	ErrorReason string
}

// buildToolLoopAggregateSummary implements the build tool loop aggregate summary operation.
func buildToolLoopAggregateSummary(entries []bubbleEntry) toolLoopAggregateSummary {
	summary := toolLoopAggregateSummary{Total: len(entries), Status: "done", Phase: "Working"}
	if len(entries) == 0 {
		return summary
	}
	var latestRunning *bubbleEntry
	var latestFailed *bubbleEntry
	var latestAny *bubbleEntry
	for i := range entries {
		entry := entries[i]
		latestAny = &entries[i]
		if entry.Running {
			summary.Running++
			latestRunning = &entries[i]
			continue
		}
		if entry.IsError {
			summary.Failed++
			latestFailed = &entries[i]
			continue
		}
		summary.Completed++
	}
	if summary.Running > 0 {
		summary.Status = "running"
		summary.DetailEntry = latestRunning
	} else if summary.Failed > 0 {
		summary.Status = "error"
		summary.DetailEntry = latestFailed
	} else {
		summary.Status = "done"
		summary.DetailEntry = latestAny
	}
	if summary.DetailEntry != nil {
		summary.Phase = aggregateToolPhase(*summary.DetailEntry, summary.Status)
	}
	if detail := aggregateToolDetail(entries, summary); detail != "" {
		summary.Detail = detail
		summary.ErrorReason = detail
	}
	return summary
}

// aggregateToolPhase returns the compact, non-technical activity phrase for a tool loop.
func aggregateToolPhase(entry bubbleEntry, status string) string {
	switch compactToolCategory(entry.ToolName) {
	case "read":
		return "Reading files"
	case "edit":
		return "Editing files"
	case "search":
		return "Searching project"
	case "check":
		return "Running checks"
	case "task":
		return "Updating task list"
	case "agent":
		return "Coordinating agents"
	case "workflow":
		return "Running workflow"
	default:
		return "Working"
	}
}

func compactToolCategory(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "read_file", "read", "read_mcp_resource", "list_mcp_resources":
		return "read"
	case "write_file", "create_file", "write", "edit_file", "notebook_edit", "edit":
		return "edit"
	case "rg", "grep_search", "grep", "glob_search", "glob", "web_search", "tool_search", "search":
		return "search"
	case "bash", "run_shell_command", "shell", "powershell":
		return "check"
	case "todo_write", "todowrite", "todo":
		return "task"
	case "team_create", "team_get", "team_list", "team_status", "team_orchestrate", "team_cleanup", "team_delete", "agent", "task_create", "autonomous":
		return "agent"
	case "AutoByTaste", "gsd":
		return "workflow"
	default:
		return ""
	}
}

// aggregateToolDetail returns only compact-safe error detail. Normal compact rows intentionally
// avoid paths, commands, tool names, and result previews.
func aggregateToolDetail(entries []bubbleEntry, summary toolLoopAggregateSummary) string {
	if summary.Status != "error" || summary.DetailEntry == nil {
		return ""
	}
	return compactToolErrorReason(*summary.DetailEntry)
}

func compactToolErrorReason(entry bubbleEntry) string {
	if !entry.IsError {
		return ""
	}
	for _, candidate := range compactToolErrorReasonCandidates(entry.Content) {
		if candidate = sanitizeCompactToolReason(candidate); candidate != "" {
			return candidate
		}
	}
	return ""
}

func compactToolErrorReasonCandidates(content string) []string {
	content = strings.TrimSpace(content)
	if content == "" || len(content) > 4096 {
		return nil
	}
	if parsed, ok := parseJSONMap(content); ok {
		keys := []string{"error", "stderr", "message", "reason"}
		candidates := make([]string, 0, len(keys))
		for _, key := range keys {
			if value, ok := parsed[key]; ok {
				candidates = append(candidates, fmt.Sprint(value))
			}
		}
		return candidates
	}
	return []string{content}
}

func sanitizeCompactToolReason(reason string) string {
	reason = strings.TrimSpace(reason)
	if idx := strings.Index(reason, "\n"); idx >= 0 {
		reason = strings.TrimSpace(reason[:idx])
	}
	reason = compactWhitespace(reason)
	if reason == "" || len(reason) > 160 {
		return ""
	}
	lower := strings.ToLower(reason)
	unsafeTerms := []string{"token", "secret", "api_key", "apikey", "password", "authorization", "bearer ", "private key"}
	for _, term := range unsafeTerms {
		if strings.Contains(lower, term) {
			return ""
		}
	}
	if strings.Contains(reason, "{") || strings.Contains(reason, "}") || strings.Contains(reason, "[") || strings.Contains(reason, "]") {
		return ""
	}
	return fitLine(reason, 96)
}

// renderToolLoopAggregateRow implements the render tool loop aggregate row operation.
func renderToolLoopAggregateRow(entries []bubbleEntry, width int, frame int, showOutput bool) string {
	summary := buildToolLoopAggregateSummary(entries)
	glyph := "◆"
	glyphStyle := toolDoneHeaderStyle
	nameStyle := toolDoneHeaderStyle
	metaStyle := toolDoneMetaStyle
	label := defaultString(summary.Phase, "Working")
	statusLabel := summary.Status
	if summary.Status == "done" {
		statusLabel = "Done"
	} else if summary.Status == "error" {
		statusLabel = "Problem"
	} else if summary.Status == "running" {
		statusLabel = "Working"
	}
	if summary.Status == "running" {
		glyphStyle = toolHeaderStyle
		nameStyle = toolHeaderStyle
		metaStyle = mutedStyle
		label = animatedToolName(label, frame, true)
	} else if summary.Status == "error" {
		glyphStyle = toolErrorHeaderStyle
		nameStyle = toolErrorHeaderStyle
		metaStyle = toolErrorHeaderStyle
	}
	parts := []string{toolCountLabel(summary.Total)}
	if summary.Running > 0 {
		parts = append(parts, fmt.Sprintf("%d running", summary.Running))
	}
	if summary.Failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", summary.Failed))
	}
	line := ""
	if summary.Status == "running" {
		line = glyph + " " + statusLabel + ": " + defaultString(summary.Phase, "Working")
		if len(parts) > 0 {
			line += "  ·  " + strings.Join(parts, "  ·  ")
		}
		return fitLine(runningToolCallRevealText(line, frame), max(1, width))
	}
	line = glyphStyle.Render(glyph) + " " + nameStyle.Render(statusLabel+": "+label)
	if len(parts) > 0 {
		line += metaStyle.Render("  ·  " + strings.Join(parts, "  ·  "))
	}
	if summary.ErrorReason != "" {
		line += metaStyle.Render("  ·  " + summary.ErrorReason)
	}
	return fitLine(line, max(1, width))
}

// toolCountLabel implements the tool count label operation.
func toolCountLabel(count int) string {
	if count == 1 {
		return "1 step"
	}
	return fmt.Sprintf("%d steps", count)
}

func countLabel(count int, singular string, plural string) string {
	if count == 1 {
		return "1 " + singular
	}
	return fmt.Sprintf("%d %s", count, plural)
}

// groupToolEntries implements the group tool entries operation.
func groupToolEntries(entries []bubbleEntry) []toolEntryGroup {
	groups := make([]toolEntryGroup, 0, len(entries))
	exploring := make([]bubbleEntry, 0)
	flushExploring := func() {
		if len(exploring) == 0 {
			return
		}
		group := make([]bubbleEntry, len(exploring))
		copy(group, exploring)
		groups = append(groups, toolEntryGroup{Entries: group, Exploring: true})
		exploring = exploring[:0]
	}
	for _, entry := range entries {
		if isExplorationToolName(entry.ToolName) {
			exploring = append(exploring, entry)
			continue
		}
		flushExploring()
		groups = append(groups, toolEntryGroup{Entries: []bubbleEntry{entry}})
	}
	flushExploring()
	return groups
}

func toolGroupsDefaultExpanded(groups []toolEntryGroup) bool {
	for _, group := range groups {
		if toolGroupDefaultsExpanded(group) {
			return true
		}
	}
	return false
}

func toolGroupDefaultsExpanded(group toolEntryGroup) bool {
	for _, entry := range group.Entries {
		if entry.Running {
			continue
		}
		if isDefaultExpandedToolName(entry.ToolName) {
			return true
		}
	}
	return false
}

func defaultExpandedToolGroup(group toolEntryGroup) toolEntryGroup {
	filtered := toolEntryGroup{Exploring: group.Exploring}
	for _, entry := range group.Entries {
		if entry.Running || !isDefaultExpandedToolName(entry.ToolName) {
			continue
		}
		filtered.Entries = append(filtered.Entries, entry)
	}
	return filtered
}

func isDefaultExpandedToolName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "read_file", "read", "write_file", "create_file", "write", "edit_file", "notebook_edit", "edit":
		return true
	default:
		return false
	}
}

// renderToolGroupWithFrame implements the render tool group with frame operation.
func renderToolGroupWithFrame(group toolEntryGroup, width int, showOutput bool, frame int, index int, total int) []string {
	if len(group.Entries) == 0 {
		return nil
	}
	if group.Exploring {
		return renderExploringToolGroupWithFrame(group.Entries, width, showOutput, frame, index, total)
	}
	return renderToolBlockRowWithFrame(group.Entries[0], width, showOutput, frame, index, total)
}

// renderToolSectionHeader implements the render tool section header operation.
func renderToolSectionHeader(entries []bubbleEntry, groups []toolEntryGroup, frame int) string {
	label := toolSectionHeader(entries, groups)
	if label == "" {
		return ""
	}
	header := toolSectionHeaderStyle.Render(label)
	stats := make([]string, 0, 3)
	if phase := toolSectionRunningPhase(entries); phase != "" {
		stats = append(stats, animatedPhaseLabel(phase, frame))
	}
	stats = append(stats, toolSectionStatusParts(entries, frame)...)
	if len(stats) == 0 {
		return header
	}
	return header + mutedStyle.Render("  ·  ") + strings.Join(stats, mutedStyle.Render("  ·  "))
}

// toolSectionHeader implements the tool section header operation.
func toolSectionHeader(entries []bubbleEntry, groups []toolEntryGroup) string {
	if len(groups) <= 1 {
		return ""
	}
	if len(groups) != len(entries) {
		label := "Steps"
		if len(groups) == 1 {
			label = "Step"
		}
		return fmt.Sprintf("%s  %d", label, len(groups))
	}
	label := "Steps"
	if len(entries) == 1 {
		label = "Step"
	}
	return fmt.Sprintf("%s  %d", label, len(entries))
}

// toolSectionStatusParts implements the tool section status parts operation.
func toolSectionStatusParts(entries []bubbleEntry, frame int) []string {
	running := 0
	failed := 0
	for _, entry := range entries {
		if entry.Running {
			running++
		}
		if entry.IsError {
			failed++
		}
	}
	parts := make([]string, 0, 2)
	if running > 0 {
		parts = append(parts, toolRunningStatusStyle(frame).Render(fmt.Sprintf("%d running", running)))
	}
	if failed > 0 {
		parts = append(parts, toolErrorHeaderStyle.Render(fmt.Sprintf("%d failed", failed)))
	}
	return parts
}

// toolSectionRunningPhase implements the tool section running phase operation.
func toolSectionRunningPhase(entries []bubbleEntry) string {
	phase := ""
	for _, entry := range entries {
		if entry.Role != "tool" || !entry.Running {
			continue
		}
		next := toolPhaseLabel(entry.ToolName)
		if phase == "" {
			phase = next
			continue
		}
		if phase != next {
			return "Working"
		}
	}
	return phase
}

// trimTrailingBlankLines implements the trim trailing blank lines operation.
func trimTrailingBlankLines(lines []string) []string {
	end := len(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return lines[:end]
}

// renderToolBlockWithFrame implements the render tool block with frame operation.
func renderToolBlockWithFrame(entry bubbleEntry, width int, showOutput bool, frame int) []string {
	return renderToolBlockRowWithFrame(entry, width, showOutput, frame, 0, 0)
}

// renderExploringToolGroupWithFrame implements the render exploring tool group with frame operation.
func renderExploringToolGroupWithFrame(entries []bubbleEntry, width int, showOutput bool, frame int, index int, total int) []string {
	running := 0
	failed := 0
	for _, entry := range entries {
		if entry.Running {
			running++
		}
		if entry.IsError {
			failed++
		}
	}
	glyph := "◆"
	glyphStyle := toolDoneHeaderStyle
	nameText := toolDoneHeaderStyle.Render("Exploring")
	statusStyle := toolDoneMetaStyle
	detailStyle := toolDoneDetailStyle
	status := ""
	if failed > 0 {
		glyphStyle = toolErrorHeaderStyle
		nameText = toolErrorHeaderStyle.Render("Exploring")
		statusStyle = toolErrorHeaderStyle
		detailStyle = toolErrorHeaderStyle
		status = " error"
	} else if running > 0 {
		glyphStyle = toolHeaderStyle
		nameText = animatedToolName("Exploring", frame, true)
		statusStyle = toolHeaderStyle
		detailStyle = toolHeaderDetailStyle
		status = " running"
	}
	header := ""
	if running > 0 && failed == 0 {
		header = glyph + " Exploring" + status
		if meta := exploringGroupMeta(entries, index, total); meta != "" {
			header += "  ·  " + meta
		}
		if detail := exploringGroupDetail(entries); detail != "" {
			header += " " + detail
		}
		header = runningToolCallRevealText(header, frame)
	} else {
		header = glyphStyle.Render(glyph) + " " + nameText + statusStyle.Render(status)
		if meta := exploringGroupMeta(entries, index, total); meta != "" {
			header += mutedStyle.Render("  ·  " + meta)
		}
		if detail := exploringGroupDetail(entries); detail != "" {
			header += detailStyle.Render(" " + detail)
		}
	}
	lines := []string{header}
	if showOutput {
		innerWidth := max(20, width-2)
		for idx, entry := range entries {
			block := trimTrailingBlankLines(renderToolBlockRowWithFrame(entry, innerWidth, showOutput, frame, idx+1, len(entries)))
			for _, line := range block {
				lines = append(lines, "  "+line)
			}
		}
	}
	lines = append(lines, "")
	return lines
}

// exploringGroupMeta implements the exploring group meta operation.
func exploringGroupMeta(entries []bubbleEntry, index int, total int) string {
	parts := make([]string, 0, 2)
	if index > 0 && total > 1 {
		parts = append(parts, fmt.Sprintf("%d/%d", index, total))
	}
	parts = append(parts, fmt.Sprintf("%d tools", len(entries)))
	return strings.Join(parts, "  ·  ")
}

// exploringGroupDetail implements the exploring group detail operation.
func exploringGroupDetail(entries []bubbleEntry) string {
	labels := make([]string, 0, min(3, len(entries)))
	for _, entry := range entries {
		label := explorationToolDetail(entry)
		if label != "" {
			labels = append(labels, label)
		}
		if len(labels) == 3 {
			break
		}
	}
	if len(labels) == 0 {
		return ""
	}
	detail := strings.Join(labels, ", ")
	if extra := len(entries) - len(labels); extra > 0 {
		detail += fmt.Sprintf(", +%d", extra)
	}
	return detail
}

// explorationToolDetail implements the exploration tool detail operation.
func explorationToolDetail(entry bubbleEntry) string {
	name := displayToolName(entry.ToolName)
	if detail := toolHeaderDetail(entry.ToolName, entry); detail != "" {
		return strings.TrimSpace(name + " " + detail)
	}
	return name
}

// isExplorationToolName implements the is exploration tool name operation.
func isExplorationToolName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "read_file", "read", "read_mcp_resource", "list_mcp_resources",
		"grep_search", "glob_search", "web_search", "tool_search", "grep", "glob", "search":
		return true
	default:
		return false
	}
}

// renderToolBlockRowWithFrame implements the render tool block row with frame operation.
func renderToolBlockRowWithFrame(entry bubbleEntry, width int, showOutput bool, frame int, index int, total int) []string {
	rawName := defaultString(entry.ToolName, "tool")
	name := displayToolName(rawName)
	askWaiting := entry.Running && isAskUserQuestionTool(rawName)
	glyph := "◆"
	nameText := toolDoneHeaderStyle.Render(name)
	statusStyle := toolDoneMetaStyle
	glyphStyle := toolDoneHeaderStyle
	detailStyle := toolDoneDetailStyle
	metaStyle := toolDoneMetaStyle
	status := ""
	if entry.IsError {
		nameText = toolErrorHeaderStyle.Render(name)
		statusStyle = toolErrorHeaderStyle
		glyphStyle = toolErrorHeaderStyle
		detailStyle = toolErrorHeaderStyle
		metaStyle = toolErrorHeaderStyle
		status = " error"
	} else if entry.Running {
		nameText = animatedToolName(name, frame, true)
		statusStyle = toolHeaderStyle
		glyphStyle = toolHeaderStyle
		detailStyle = toolHeaderDetailStyle
		metaStyle = mutedStyle
		status = " running"
		if isBashToolName(rawName) {
			nameText = animatedToolName("Executing", frame, true)
		}
		if askWaiting {
			nameText = askUserQuestionHeaderStyle(frame).Render(name)
			glyphStyle = askUserQuestionHeaderStyle(frame)
			detailStyle = askUserQuestionHeaderStyle(frame)
			status += "  " + askUserQuestionWaitLabel(frame)
		}
	}
	header := ""
	if entry.Running && !entry.IsError && !askWaiting {
		label := name
		if isBashToolName(rawName) {
			label = "Executing"
		}
		header = glyph + " " + label + status
		if detail := toolHeaderDetail(rawName, entry); detail != "" {
			header += " " + detail
		}
		if meta := toolHeaderMeta(entry, index, total); meta != "" {
			header += "  ·  " + meta
		}
		header = runningToolCallRevealText(header, frame)
	} else {
		header = glyphStyle.Render(glyph) + " " + nameText + statusStyle.Render(status)
		if detail := toolHeaderDetail(rawName, entry); detail != "" && !askWaiting {
			header += detailStyle.Render(" " + detail)
		}
		if meta := toolHeaderMeta(entry, index, total); meta != "" {
			header += metaStyle.Render("  ·  " + meta)
		}
	}
	header = fitLine(header, max(1, width))
	lines := []string{header}
	if entry.Running && isBashToolName(rawName) {
		lines = append(lines, "")
		return lines
	}
	contentWidth := max(1, width-2)
	for _, line := range preparedToolOutputDisplayLines(entry, showOutput, frame, contentWidth) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		rendered := "  " + line
		if entry.IsError {
			lines = append(lines, errorStyle.Render(rendered))
		} else if askWaiting {
			lines = append(lines, askUserQuestionLineStyle(frame).Render(rendered))
		} else if styled := renderRunningFileToolActionLine(entry, rendered); styled != "" {
			lines = append(lines, styled)
		} else if isFileChangeTool(name) {
			lines = append(lines, renderToolDiffLine(rendered, !showOutput, width))
		} else if isBashToolName(rawName) {
			lines = append(lines, renderBashToolLine(rendered, width))
		} else if isTodoToolName(rawName) {
			lines = append(lines, renderTodoToolLine(rendered))
		} else if isMarkdownToolOutputEntry(entry) {
			lines = append(lines, responseStyle.Render("  ")+renderMarkdownToolDisplayLine(line))
		} else if !entry.Running {
			lines = append(lines, toolDoneBodyStyle.Render(rendered))
		} else {
			lines = append(lines, toolStyle.Render(rendered))
		}
	}
	lines = append(lines, "")
	return lines
}

// renderRunningFileToolActionLine colors the file name in live file-tool action sentences such
// as "Editing bubble_repl_test.go" while leaving stored history text plain.
func renderRunningFileToolActionLine(entry bubbleEntry, line string) string {
	if !entry.Running || entry.IsError || !isFileChangeTool(entry.ToolName) {
		return ""
	}
	summary := FormatLiveToolAction(BubbleREPLToolBlock{Name: entry.ToolName, Input: entry.ToolInput, Running: true})
	if !summary.Known || strings.TrimSpace(summary.Action) == "" || strings.TrimSpace(line) != summary.Action {
		return ""
	}
	return colorLiveToolActionFilename(line)
}

// colorLiveToolActionFilename colors only the final filename/path token in a live file action.
func colorLiveToolActionFilename(line string) string {
	trimmedRight := strings.TrimRight(line, " \t")
	trailing := line[len(trimmedRight):]
	tokenStart := strings.LastIndexAny(trimmedRight, " \t") + 1
	if tokenStart <= 0 || tokenStart >= len(trimmedRight) {
		return toolStyle.Render(line)
	}
	filenameStart := tokenStart
	if slash := strings.LastIndexAny(trimmedRight[tokenStart:], "/\\"); slash >= 0 {
		filenameStart = tokenStart + slash + 1
	}
	if filenameStart >= len(trimmedRight) {
		return toolStyle.Render(line)
	}
	return toolStyle.Render(trimmedRight[:filenameStart]) + changedFileSummaryLineStyle.Render(trimmedRight[filenameStart:]) + toolStyle.Render(trailing)
}

// isBashToolName implements the is bash tool name operation.
func isBashToolName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "bash", "run_shell_command", "shell", "powershell":
		return true
	default:
		return false
	}
}

// renderBashToolLine implements the render bash tool line operation.
func renderBashToolLine(line string, width int) string {
	line = fitLine(line, max(1, width))
	trimmed := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(trimmed, "$ "):
		return bashPromptLineStyle.Render(line)
	case strings.HasPrefix(trimmed, "exit "), strings.Contains(trimmed, " · "), strings.HasPrefix(trimmed, "background pid "), strings.HasPrefix(trimmed, "output saved "):
		return bashMetaLineStyle.Render(line)
	case strings.HasPrefix(trimmed, "no output"), strings.HasPrefix(trimmed, "running"):
		return bashMutedLineStyle.Render(line)
	default:
		return bashOutputLineStyle.Render(line)
	}
}

// isTodoToolName implements the is todo tool name operation.
func isTodoToolName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "todowrite", "todo_write", "todos", "todo":
		return true
	default:
		return false
	}
}

// renderTodoToolLine implements the render todo tool line operation.
func renderTodoToolLine(line string) string {
	return todoToolLineStyle(line).Render(line)
}

// todoToolLineStyle implements the todo tool line style operation.
func todoToolLineStyle(line string) lipgloss.Style {
	trimmed := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(trimmed, "todos updated"):
		return todoSummaryLineStyle
	case strings.HasPrefix(trimmed, "✓ "):
		return todoDoneLineStyle
	case strings.HasPrefix(trimmed, "◆ "):
		return todoActiveLineStyle
	case strings.HasPrefix(trimmed, "○ "):
		return todoPendingLineStyle
	case strings.HasPrefix(trimmed, "previous saved state:"):
		return todoMetaLineStyle
	case strings.HasPrefix(trimmed, "tip:"):
		return todoTipLineStyle
	default:
		return toolStyle
	}
}

// toolHeaderMeta implements the tool header meta operation.
func toolHeaderMeta(entry bubbleEntry, index int, total int) string {
	if !entry.Running && !entry.IsError {
		return ""
	}
	var parts []string
	if index > 0 && total > 1 {
		parts = append(parts, fmt.Sprintf("%d/%d", index, total))
	}
	if entry.IsError {
		parts = append(parts, "failed")
	}
	if !entry.Running && isBashToolName(entry.ToolName) {
		if parsed, ok := parseJSONMap(entry.Content); ok {
			if status := bashStatusMeta(parsed); status != "" {
				parts = append(parts, status)
			}
		}
	}
	return strings.Join(parts, "  ·  ")
}

// animatedToolName implements the animated tool name operation.
func animatedToolName(name string, frame int, running bool) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "tool"
	}
	if running {
		return runningToolCallRevealText(name, frame)
	}
	return gradientText(name, 1, []lipgloss.Color{"#E3C75F"})
}

// runningToolCallRevealText implements the running tool call reveal text operation.
func runningToolCallRevealText(text string, frame int) string {
	return revealText(text, frame, runningRevealPalette())
}

// revealText implements the reveal text operation.
func revealText(text string, frame int, palette []lipgloss.Color) string {
	if len(palette) == 0 || text == "" {
		return text
	}
	runes := []rune(text)
	stripeWidth := len(palette)
	cycle := max(1, len(runes)+stripeWidth)
	center := positiveMod(frame, cycle) - stripeWidth/2
	var b strings.Builder
	for i, r := range runes {
		idx := i - center
		if idx < 0 || idx >= stripeWidth {
			idx = 0
		}
		b.WriteString(lipgloss.NewStyle().Foreground(palette[idx]).Render(string(r)))
	}
	return b.String()
}

// runningRevealPalette implements the running reveal palette operation.
func runningRevealPalette() []lipgloss.Color {
	// Terminal adaptation of the referenced CSS reveal:
	// light gray text, bright white center, light gray text, swept left-to-right by frame.
	return []lipgloss.Color{
		"#999999",
		"#B3B3B3",
		"#D9D9D9",
		"#FFFFFF",
		"#D9D9D9",
		"#B3B3B3",
		"#999999",
	}
}

// gradientText implements the gradient text operation.
func gradientText(text string, offset int, palette []lipgloss.Color) string {
	if len(palette) == 0 {
		return text
	}
	var b strings.Builder
	for i, r := range []rune(text) {
		color := palette[positiveMod(i+offset, len(palette))]
		b.WriteString(lipgloss.NewStyle().Foreground(color).Render(string(r)))
	}
	return b.String()
}

// toolHeaderDetail implements the tool header detail operation.
func toolHeaderDetail(rawName string, entry bubbleEntry) string {
	token := strings.ToLower(strings.TrimSpace(rawName))
	input, _ := parseJSONMap(entry.ToolInput)
	output, _ := parseJSONMap(entry.Content)
	switch token {
	case "read_file", "read":
		return compactToolHeaderPath(firstToolHeaderString(input, output, "path", "filePath", "file_path"))
	case "write_file", "write", "create_file", "edit_file", "edit", "notebook_edit":
		return compactToolHeaderPath(firstToolHeaderString(input, output, "path", "filePath", "file_path"))
	case "rg", "grep_search", "grep":
		return firstToolHeaderString(input, output, "pattern", "query")
	case "glob_search", "glob":
		return firstToolHeaderString(input, output, "pattern", "path")
	case "web_fetch", "fetch_url", "fetch":
		return firstToolHeaderString(input, output, "url")
	case "web_search", "tool_search", "search":
		return firstToolHeaderString(input, output, "query", "pattern")
	case "bash", "run_shell_command", "shell", "powershell":
		if command := bashCommandForDisplay(output, entry.ToolInput); command != "" {
			return "$ " + command
		}
	case "todo_write", "todowrite", "todo":
		if count := toolHeaderTodoCount(input, output); count > 0 {
			return fmt.Sprintf("%d tasks", count)
		}
	case "ask_user_question", "askuserquestion":
		return firstToolHeaderString(input, output, "question")
	case "team_create", "team_get", "team_status", "team_list", "teamstatus", "teamcreate", "teamget", "teamlist":
		return firstToolHeaderString(input, output, "teamName", "team_name", "name", "teamID", "team_id")
	case "video":
		return videoToolHeaderDetail(input, output, entry.Running)
	case "agent", "task_create":
		return firstToolHeaderString(input, output, "name", "task", "objective", "description")
	}
	return ""
}

// toolRunningStatusStyle implements the tool running status style operation.
func toolRunningStatusStyle(frame int) lipgloss.Style {
	palette := runningRevealPalette()
	return lipgloss.NewStyle().Foreground(palette[positiveMod(frame+3, len(palette))])
}

// firstToolHeaderString implements the first tool header string operation.
func firstToolHeaderString(input, output map[string]interface{}, keys ...string) string {
	for _, source := range []map[string]interface{}{input, output} {
		if source == nil {
			continue
		}
		if value := firstStringField(source, keys...); strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// compactToolHeaderPath implements the compact tool header path operation.
func compactToolHeaderPath(value string) string {
	value = strings.Trim(strings.TrimSpace(value), `"'`)
	if value == "" {
		return ""
	}
	if idx := strings.LastIndexAny(value, `/\`); idx >= 0 && idx+1 < len(value) {
		value = value[idx+1:]
	}
	return value
}

// toolHeaderTodoCount implements the tool header todo count operation.
func toolHeaderTodoCount(input, output map[string]interface{}) int {
	for _, source := range []map[string]interface{}{input, output} {
		if source == nil {
			continue
		}
		if todos := arrayField(source, "todos", "newTodos", "new_todos"); len(todos) > 0 {
			return len(todos)
		}
	}
	return 0
}

// isBrowserPreviewToolName implements the is browser preview tool name operation.
func isBrowserPreviewToolName(name string) bool {
	token := strings.ToLower(strings.TrimSpace(name))
	return token == "browser_screenshot"
}

// bubbleREPLModel.recordPreviewImagesFromToolEntry implements the record preview images from
// tool entry operation for the bubbleREPLModel receiver.
func (m *bubbleREPLModel) recordPreviewImagesFromToolEntry(entry bubbleEntry) {
	if entry.Running || entry.IsError || !isBrowserPreviewToolName(entry.ToolName) {
		return
	}
	for _, path := range entry.ImagePaths {
		path = strings.TrimSpace(path)
		if path == "" || containsString(m.turnPreviewImages, path) {
			continue
		}
		m.turnPreviewImages = append(m.turnPreviewImages, path)
	}
	m.applyTurnChangedFilesToSummary()
}

// changedFilesFromToolEntry implements the changed files from tool entry operation.
func changedFilesFromToolEntry(entry bubbleEntry) []string {
	return changedFilePathsFromSummaries(changedFileSummariesFromToolEntry(entry))
}

// changedFileSummariesFromToolEntry implements the changed file summaries from tool entry operation.
func changedFileSummariesFromToolEntry(entry bubbleEntry) []changedFileSummary {
	token := strings.ToLower(strings.TrimSpace(entry.ToolName))
	input, _ := parseJSONMap(entry.ToolInput)
	output, _ := parseJSONMap(entry.Content)
	var stats []changedFileSummary
	stats = appendChangedFileSummaryFields(stats, output, "changedFiles", "changed_files", "filesChanged", "files_changed", "fileChanges", "file_changes")
	stats = appendChangedFileSummaryFields(stats, input, "changedFiles", "changed_files", "filesChanged", "files_changed", "fileChanges", "file_changes")
	if isFileMutationToolName(token) {
		stats = appendChangedFileSummaryFields(stats, output, "files", "file", "modifiedFiles", "modified_files", "createdFiles", "created_files", "updatedFiles", "updated_files", "writtenFiles", "written_files")
		stats = appendChangedFileSummaryFields(stats, input, "files", "file", "modifiedFiles", "modified_files", "createdFiles", "created_files", "updatedFiles", "updated_files", "writtenFiles", "written_files")
		if path := firstToolHeaderString(input, output, "path", "filePath", "file_path", "filename", "filepath"); path != "" {
			added, removed := changedLineTotals(output)
			if added == 0 && removed == 0 {
				added, removed = changedLineTotals(input)
			}
			if !changedFileSummaryHasLineStats(stats, path) {
				stats = mergeChangedFileSummaries(stats, changedFileSummary{Path: path, Added: added, Removed: removed})
			}
		}
	}
	return normalizeChangedFileSummaries(stats, nil)
}

// appendChangedFileSummaryFields implements the append changed file summary fields operation.
func appendChangedFileSummaryFields(stats []changedFileSummary, source map[string]interface{}, names ...string) []changedFileSummary {
	if source == nil {
		return stats
	}
	for _, name := range names {
		raw, ok := source[name]
		if !ok {
			continue
		}
		stats = appendChangedFileSummaryValue(stats, raw)
	}
	if gitDiff, ok := source["gitDiff"].(map[string]interface{}); ok {
		stats = appendChangedFileSummaryFields(stats, gitDiff, "changedFiles", "changed_files", "filesChanged", "files_changed", "files")
	}
	return stats
}

// appendChangedFileSummaryValue implements the append changed file summary value operation.
func appendChangedFileSummaryValue(stats []changedFileSummary, raw interface{}) []changedFileSummary {
	switch typed := raw.(type) {
	case []interface{}:
		for _, item := range typed {
			stats = appendChangedFileSummaryValue(stats, item)
		}
	case []string:
		for _, item := range typed {
			stats = mergeChangedFileSummaries(stats, changedFileSummary{Path: item})
		}
	case string:
		stats = mergeChangedFileSummaries(stats, changedFileSummary{Path: typed})
	case map[string]interface{}:
		if path := changedFilePathFromMap(typed); path != "" {
			added, removed := changedLineTotals(typed)
			stats = mergeChangedFileSummaries(stats, changedFileSummary{Path: path, Added: added, Removed: removed})
		}
		stats = appendChangedFileSummaryFields(stats, typed, "changedFiles", "changed_files", "filesChanged", "files_changed", "fileChanges", "file_changes")
	}
	return stats
}

// changedFilePathFromMap implements the changed file path from map operation.
func changedFilePathFromMap(source map[string]interface{}) string {
	if source == nil {
		return ""
	}
	if path := firstStringField(source, "path", "filePath", "file_path", "filename", "filepath", "name"); path != "" {
		return path
	}
	if nested, ok := source["file"].(map[string]interface{}); ok {
		return firstStringField(nested, "path", "filePath", "file_path", "filename", "filepath", "name")
	}
	return ""
}

// changedFileSummaryHasLineStats implements the changed file summary has line stats operation.
func changedFileSummaryHasLineStats(stats []changedFileSummary, path string) bool {
	path = normalizeChangedFilePath(path)
	if path == "" {
		return false
	}
	for _, stat := range stats {
		if normalizeChangedFilePath(stat.Path) == path && (stat.Added > 0 || stat.Removed > 0) {
			return true
		}
	}
	return false
}

// isFileMutationToolName implements the is file mutation tool name operation.
func isFileMutationToolName(name string) bool {
	token := strings.ToLower(strings.TrimSpace(name))
	switch token {
	case "write_file", "write", "create_file", "edit_file", "edit", "notebook_edit", "apply_patch", "patch", "str_replace_editor", "str_replace_based_edit_tool":
		return true
	default:
		return strings.Contains(token, "write") ||
			strings.Contains(token, "edit") ||
			strings.Contains(token, "patch")
	}
}

// appendUniqueStrings implements the append unique strings operation.
func appendUniqueStrings(items []string, values ...string) []string {
	for _, value := range normalizeChangedFileList(values) {
		if !containsString(items, value) {
			items = append(items, value)
		}
	}
	return items
}

// mergeChangedFileSummaries implements the merge changed file summaries operation.
func mergeChangedFileSummaries(items []changedFileSummary, values ...changedFileSummary) []changedFileSummary {
	merged := make(map[string]changedFileSummary, len(items)+len(values))
	for _, item := range append(append([]changedFileSummary(nil), items...), values...) {
		path := normalizeChangedFilePath(item.Path)
		if path == "" {
			continue
		}
		current := merged[path]
		current.Path = path
		current.Added += max(0, item.Added)
		current.Removed += max(0, item.Removed)
		merged[path] = current
	}
	out := make([]changedFileSummary, 0, len(merged))
	for _, item := range merged {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out
}

// normalizeChangedFileSummaries implements the normalize changed file summaries operation.
func normalizeChangedFileSummaries(stats []changedFileSummary, fallbackFiles []string) []changedFileSummary {
	var merged []changedFileSummary
	merged = mergeChangedFileSummaries(merged, stats...)
	for _, file := range normalizeChangedFileList(fallbackFiles) {
		merged = mergeChangedFileSummaries(merged, changedFileSummary{Path: file})
	}
	return merged
}

// changedFilePathsFromSummaries implements the changed file paths from summaries operation.
func changedFilePathsFromSummaries(stats []changedFileSummary) []string {
	paths := make([]string, 0, len(stats))
	for _, stat := range normalizeChangedFileSummaries(stats, nil) {
		paths = append(paths, stat.Path)
	}
	return paths
}

// changedLineTotals implements the changed line totals operation.
func changedLineTotals(source map[string]interface{}) (int, int) {
	if source == nil {
		return 0, 0
	}
	added := intField(source, "addedLines", "added_lines", "additions", "insertions")
	removed := intField(source, "removedLines", "removed_lines", "deletions", "deletes")
	if added == 0 && removed == 0 {
		added, removed = structuredPatchLineTotals(source)
	}
	if added == 0 && removed == 0 {
		if content := stringField(source, "content"); content != "" {
			added = countContentLines(content)
		}
	}
	return added, removed
}

// structuredPatchLineTotals implements the structured patch line totals operation.
func structuredPatchLineTotals(source map[string]interface{}) (int, int) {
	patch := arrayField(source, "structuredPatch", "structured_patch")
	if len(patch) == 0 {
		return 0, 0
	}
	added := 0
	removed := 0
	for _, rawHunk := range patch {
		hunk, _ := rawHunk.(map[string]interface{})
		if hunk == nil {
			continue
		}
		for _, line := range stringArrayField(hunk, "lines") {
			switch {
			case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
				continue
			case strings.HasPrefix(line, "+"):
				added++
			case strings.HasPrefix(line, "-"):
				removed++
			}
		}
	}
	return added, removed
}

// countContentLines implements the count content lines operation.
func countContentLines(content string) int {
	content = strings.TrimRight(content, "\n")
	if content == "" {
		return 0
	}
	return len(strings.Split(content, "\n"))
}

// normalizeChangedFileList implements the normalize changed file list operation.
func normalizeChangedFileList(files []string) []string {
	out := make([]string, 0, len(files))
	for _, file := range files {
		file = normalizeChangedFilePath(file)
		if file == "" || containsString(out, file) {
			continue
		}
		out = append(out, file)
	}
	sort.Strings(out)
	return out
}

// normalizeChangedFilePath implements the normalize changed file path operation.
func normalizeChangedFilePath(file string) string {
	file = strings.Trim(strings.TrimSpace(file), `"'`)
	if file == "" || file == "." || file == "/" {
		return ""
	}
	file = strings.ReplaceAll(file, "\\", "/")
	return file
}

// toolParallelLabel implements the tool parallel label operation.
func toolParallelLabel(entry bubbleEntry) string {
	if entry.ParallelIndex > 0 && entry.ParallelTotal > 1 {
		return fmt.Sprintf("parallel %d/%d", entry.ParallelIndex, entry.ParallelTotal)
	}
	return "parallel"
}

// animatedPhaseLabel implements the animated phase label operation.
func animatedPhaseLabel(phase string, frame int) string {
	phase = strings.TrimSpace(phase)
	if phase == "" {
		phase = "Thinking"
	}
	label := revealText(phase, frame, runningRevealPalette())
	if strings.EqualFold(phase, "Thinking") || strings.EqualFold(phase, "Running") {
		return revealText("*", frame, runningRevealPalette()) + " " + label
	}
	return label
}

// toolPhaseLabel implements the tool phase label operation.
func toolPhaseLabel(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "read_file", "read", "read_mcp_resource", "list_mcp_resources":
		return "Exploring"
	case "grep_search", "glob_search", "web_search", "tool_search", "grep", "glob":
		return "Exploring"
	case "write_file", "edit_file", "notebook_edit", "todo_write", "write", "edit":
		return "Writing"
	case "agent", "task_create", "team_create", "autonomous", "automation", "mcp", "lsp", "skill":
		return "Exploring"
	case "video":
		return "Composing video"
	case "web_fetch":
		return "Fetching"
	case "bash", "powershell", "repl":
		return "Running"
	case "ask_user_question":
		return "Waiting"
	default:
		return "Working"
	}
}

// isAskUserQuestionTool implements the is ask user question tool operation.
func isAskUserQuestionTool(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "ask_user_question", "askuserquestion":
		return true
	default:
		return false
	}
}

// isFileChangeTool implements the is file change tool operation.
func isFileChangeTool(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "write_file", "write", "edit_file", "edit":
		return true
	default:
		return false
	}
}

// renderToolDiffLine implements the render tool diff line operation.
func renderToolDiffLine(line string, compact bool, width int) string {
	trimmed := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(trimmed, "+++") || strings.HasPrefix(trimmed, "---") || strings.HasPrefix(trimmed, "@@"):
		if compact {
			return compactDiffMetaStyle.Width(max(1, width)).Render(line)
		}
		return diffMetaStyle.Render(line)
	case strings.HasPrefix(trimmed, "+"):
		if compact {
			return renderCompactDiffChangedLine(line, '+', max(1, width))
		}
		return diffAddStyle.Render(line)
	case strings.HasPrefix(trimmed, "-"):
		if compact {
			return renderCompactDiffChangedLine(line, '-', max(1, width))
		}
		return diffRemoveStyle.Render(line)
	default:
		if compact {
			return compactDiffContextStyle.Render(line)
		}
		return toolStyle.Render(line)
	}
}

// renderCompactDiffChangedLine implements the render compact diff changed line operation.
func renderCompactDiffChangedLine(line string, kind byte, width int) string {
	gutterFg := lipgloss.Color("#18B35E")
	bg := diffAddBgColor
	if kind == '-' {
		gutterFg = lipgloss.Color("#E04C4C")
		bg = diffRemoveBgColor
	}
	prefix, code, ok := splitNumberedDiffCode(line)
	if !ok {
		return compactDiffRowStyle(gutterFg, bg, true).Width(max(1, width)).Render(line)
	}
	padding := strings.Repeat(" ", max(0, width-lipgloss.Width(line)))
	var out strings.Builder
	out.WriteString(compactDiffRowStyle(gutterFg, bg, true).Render(prefix))
	out.WriteString(renderCompactCodeSyntaxWithBackground(code, bg))
	if padding != "" {
		out.WriteString(compactDiffRowStyle(lipgloss.Color("#F3F4F8"), bg, false).Render(padding))
	}
	return out.String()
}

// splitNumberedDiffCode implements the split numbered diff code operation.
func splitNumberedDiffCode(line string) (string, string, bool) {
	pipe := strings.Index(line, "|")
	if pipe < 0 {
		return "", "", false
	}
	codeStart := pipe + 1
	if codeStart < len(line) && line[codeStart] == ' ' {
		codeStart++
	}
	return line[:codeStart], line[codeStart:], true
}

// compactDiffRowStyle implements the compact diff row style operation.
func compactDiffRowStyle(fg lipgloss.Color, bg lipgloss.Color, bold bool) lipgloss.Style {
	style := lipgloss.NewStyle().Foreground(fg).Background(bg)
	if bold {
		style = style.Bold(true)
	}
	return style
}

// renderCompactCodeSyntax implements the render compact code syntax operation.
func renderCompactCodeSyntax(code string) string {
	return renderCompactCodeSyntaxWithBackground(code, "")
}

// renderCompactCodeSyntaxWithBackground implements the render compact code syntax with
// background operation.
func renderCompactCodeSyntaxWithBackground(code string, bg lipgloss.Color) string {
	var out strings.Builder
	runes := []rune(code)
	for i := 0; i < len(runes); {
		ch := runes[i]
		if isCodeWhitespace(ch) {
			start := i
			for i < len(runes) && isCodeWhitespace(runes[i]) {
				i++
			}
			out.WriteString(compactSyntaxStyleWithBackground("#F3F4F8", bg, false, false).Render(string(runes[start:i])))
			continue
		}
		if ch == '/' && i+1 < len(runes) && runes[i+1] == '/' {
			out.WriteString(compactSyntaxStyleWithBackground("#9EA1A8", bg, false, true).Render(string(runes[i:])))
			break
		}
		if ch == '#' {
			out.WriteString(compactSyntaxStyleWithBackground("#9EA1A8", bg, false, true).Render(string(runes[i:])))
			break
		}
		if ch == '"' || ch == '\'' || ch == '`' {
			start := i
			quote := ch
			i++
			escaped := false
			for i < len(runes) {
				current := runes[i]
				i++
				if escaped {
					escaped = false
					continue
				}
				if current == '\\' && quote != '`' {
					escaped = true
					continue
				}
				if current == quote {
					break
				}
			}
			out.WriteString(compactSyntaxStyleWithBackground("#65D98A", bg, false, false).Render(string(runes[start:i])))
			continue
		}
		if isCodeDigit(ch) {
			start := i
			for i < len(runes) && (isCodeDigit(runes[i]) || runes[i] == '.' || runes[i] == '_' || isCodeAlpha(runes[i])) {
				i++
			}
			out.WriteString(compactSyntaxStyleWithBackground("#7DD3FC", bg, false, false).Render(string(runes[start:i])))
			continue
		}
		if isCodeIdentStart(ch) {
			start := i
			for i < len(runes) && isCodeIdentPart(runes[i]) {
				i++
			}
			token := string(runes[start:i])
			fg := "#E2A45C"
			bold := false
			if isCompactCodeKeyword(token) {
				fg = "#FF6B6B"
			} else if nextNonSpaceRune(runes, i) == '(' {
				fg = "#B778FF"
				bold = true
			}
			out.WriteString(compactSyntaxStyleWithBackground(fg, bg, bold, false).Render(token))
			continue
		}
		fg := "#C9CDD6"
		if strings.ContainsRune("=:+-*/%!<>|&.", ch) {
			fg = "#F59E0B"
		}
		out.WriteString(compactSyntaxStyleWithBackground(fg, bg, false, false).Render(string(ch)))
		i++
	}
	return out.String()
}

// compactSyntaxStyle implements the compact syntax style operation.
func compactSyntaxStyle(fg string, bold bool, italic bool) lipgloss.Style {
	return compactSyntaxStyleWithBackground(fg, "", bold, italic)
}

// compactSyntaxStyleWithBackground implements the compact syntax style with background operation.
func compactSyntaxStyleWithBackground(fg string, bg lipgloss.Color, bold bool, italic bool) lipgloss.Style {
	style := lipgloss.NewStyle().Foreground(lipgloss.Color(fg))
	if bg != "" {
		style = style.Background(bg)
	}
	if bold {
		style = style.Bold(true)
	}
	if italic {
		style = style.Italic(true)
	}
	return style
}

// isCompactCodeKeyword implements the is compact code keyword operation.
func isCompactCodeKeyword(token string) bool {
	switch token {
	case "break", "case", "catch", "class", "const", "continue", "default", "defer", "do", "else", "enum", "export", "extends", "fallthrough", "finally", "for", "func", "function", "go", "if", "import", "interface", "let", "map", "package", "range", "return", "select", "struct", "switch", "type", "var", "while":
		return true
	default:
		return false
	}
}

// nextNonSpaceRune implements the next non space rune operation.
func nextNonSpaceRune(runes []rune, start int) rune {
	for i := start; i < len(runes); i++ {
		if !isCodeWhitespace(runes[i]) {
			return runes[i]
		}
	}
	return 0
}

// isCodeWhitespace implements the is code whitespace operation.
func isCodeWhitespace(ch rune) bool {
	return ch == ' ' || ch == '\t'
}

// isCodeDigit implements the is code digit operation.
func isCodeDigit(ch rune) bool {
	return ch >= '0' && ch <= '9'
}

// isCodeAlpha implements the is code alpha operation.
func isCodeAlpha(ch rune) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

// isCodeIdentStart implements the is code ident start operation.
func isCodeIdentStart(ch rune) bool {
	return isCodeAlpha(ch) || ch == '_'
}

// isCodeIdentPart implements the is code ident part operation.
func isCodeIdentPart(ch rune) bool {
	return isCodeIdentStart(ch) || isCodeDigit(ch)
}

// askUserQuestionWaitLabel implements the ask user question wait label operation.
func askUserQuestionWaitLabel(frame int) string {
	return "answer needed"
}

// askUserQuestionPromptCue implements the ask user question prompt cue operation.
func askUserQuestionPromptCue(frame int) string {
	return "answer needed - type a choice below"
}

// askUserQuestionHeaderStyle implements the ask user question header style operation.
func askUserQuestionHeaderStyle(frame int) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(askUserQuestionGradientColor(frame))
}

// askUserQuestionLineStyle implements the ask user question line style operation.
func askUserQuestionLineStyle(frame int) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(askUserQuestionGradientColor(frame))
}

// askUserQuestionGradientColor implements the ask user question gradient color operation.
func askUserQuestionGradientColor(frame int) lipgloss.Color {
	palette := []lipgloss.Color{
		"#FDE68A",
		"#F3D96B",
		"#E3C75F",
		"#F8EFA6",
	}
	return palette[positiveMod(frame, len(palette))]
}

const toolOutputPreviewLineLimit = 8

const repairableToolFailureAdvisory = "Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible."
const repairableToolFailureAdvisoryPrefix = "Tool execution failed. Diagnose the failure and retry with a corrected tool call"

// hideRepairableToolFailureAdvisoryLines removes the provider-facing repair instruction from TUI
// tool output while keeping concrete stdout/stderr/error details visible for the user.
func hideRepairableToolFailureAdvisoryLines(lines []string) []string {
	if len(lines) == 0 {
		return nil
	}
	filtered := make([]string, 0, len(lines))
	for _, line := range lines {
		if isRepairableToolFailureAdvisoryLine(line) {
			continue
		}
		filtered = append(filtered, line)
	}
	return filtered
}

func isRepairableToolFailureAdvisoryLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed == repairableToolFailureAdvisory || strings.HasPrefix(trimmed, repairableToolFailureAdvisoryPrefix)
}

// toolDetailsHiddenInCollapsedRow implements the tool details hidden in collapsed row operation.
func toolDetailsHiddenInCollapsedRow(entry bubbleEntry) bool {
	if entry.Role != "tool" || entry.Running || entry.IsError {
		return false
	}
	if len(entry.ImagePaths) > 0 && !isBrowserPreviewToolName(entry.ToolName) {
		return false
	}
	if strings.TrimSpace(entry.Content) == "" {
		return false
	}
	if isFileChangeTool(displayToolName(entry.ToolName)) || isBashToolName(entry.ToolName) || isTodoToolName(entry.ToolName) || isAskUserQuestionTool(entry.ToolName) {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(entry.ToolName)) {
	case "video":
		return false
	}
	return true
}

// preparedToolOutputDisplayLines implements the prepared tool output display lines operation.
func preparedToolOutputDisplayLines(entry bubbleEntry, showOutput bool, frame int, width int) []string {
	if !showOutput && toolDetailsHiddenInCollapsedRow(entry) {
		return nil
	}
	raw := hideRepairableToolFailureAdvisoryLines(toolOutputDisplayLines(entry, showOutput, frame))
	if len(raw) == 0 {
		return nil
	}
	if width <= 0 {
		width = 80
	}
	wrapped := make([]string, 0, len(raw))
	for _, line := range raw {
		if strings.TrimSpace(line) == "" {
			wrapped = append(wrapped, "")
			continue
		}
		wrapped = append(wrapped, wrapText(line, width)...)
	}
	if showOutput || len(wrapped) <= toolOutputPreviewLineLimit || entry.Running || entry.IsError || isFileChangeTool(displayToolName(entry.ToolName)) {
		return wrapped
	}
	hidden := len(wrapped) - toolOutputPreviewLineLimit
	result := append([]string{}, wrapped[:toolOutputPreviewLineLimit]...)
	result = append(result, fmt.Sprintf("... %d lines hidden (ctrl+o for details)", hidden))
	return result
}

// isMarkdownToolOutputEntry implements the is markdown tool output entry operation.
func isMarkdownToolOutputEntry(entry bubbleEntry) bool {
	content := strings.TrimSpace(entry.Content)
	if content == "" {
		return false
	}
	if parsed, ok := parseJSONMap(content); ok {
		return strings.TrimSpace(markdownToolText(parsed)) != ""
	}
	return false
}

// toolOutputDisplayLines implements the tool output display lines operation.
func toolOutputDisplayLines(entry bubbleEntry, showOutput bool, frame int) []string {
	if len(entry.ImagePaths) > 0 && !isBrowserPreviewToolName(entry.ToolName) {
		lines := make([]string, 0, len(entry.ImagePaths)*10+1)
		if strings.TrimSpace(entry.Content) != "" {
			lines = append(lines, "screenshot captured")
		}
		for _, path := range entry.ImagePaths {
			path = strings.TrimSpace(path)
			if path == "" {
				continue
			}
			preview := renderSmallImagePreview(path, 32, 10)
			if len(preview) > 0 {
				lines = append(lines, preview...)
			}
			lines = append(lines, "image asset: "+path)
		}
		if len(lines) > 0 {
			return lines
		}
	}
	content := strings.TrimSpace(entry.Content)
	if !showOutput {
		return hiddenToolDisplayLines(entry, content, frame)
	}
	if content == "" {
		if entry.Running && entry.ToolInput != "" {
			if isBashToolName(entry.ToolName) {
				return formatBashRunningToolLines(entry.ToolInput)
			}
			return []string{"running with " + summarizeToolInput(entry.ToolInput)}
		}
		if entry.Running {
			return []string{"running"}
		}
		return nil
	}
	if isBashToolName(entry.ToolName) && entry.Running {
		return formatBashRunningToolLines(entry.ToolInput)
	}
	if entry.IsError {
		if parsed, ok := parseJSONMap(content); ok {
			if lines := formatMarkdownToolOutput(parsed); len(lines) > 0 {
				return lines
			}
			if lines := formatGenericToolOutput(parsed); len(lines) > 0 {
				return lines
			}
		}
		return strings.Split(content, "\n")
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		return strings.Split(content, "\n")
	}

	switch strings.ToLower(entry.ToolName) {
	case "team_create", "team_get", "team_list", "teamstatus", "teamcreate", "teamget", "teamlist", "autonomous", "automation", "agent":
		if lines := formatWorkforceToolOutput(entry.ToolName, content); len(lines) > 0 {
			return lines
		}
	case "todowrite", "todo_write", "todos":
		if lines := formatTodoToolOutput(parsed); len(lines) > 0 {
			return lines
		}
	case "ask_user_question", "askuserquestion":
		if lines := formatAskUserQuestionResult(parsed, entry.ToolInput); len(lines) > 0 {
			return lines
		}
	case "bash", "run_shell_command", "shell", "powershell":
		if lines := formatBashToolOutput(parsed, entry.ToolInput, true); len(lines) > 0 {
			return lines
		}
	case "video":
		if lines := formatVideoToolOutput(parsed, true); len(lines) > 0 {
			return lines
		}
	case "write_file", "write":
		input, _ := parseJSONMap(entry.ToolInput)
		if lines := formatWriteToolOutputWithInput(parsed, input, showOutput); len(lines) > 0 {
			return lines
		}
	case "edit_file", "edit":
		input, _ := parseJSONMap(entry.ToolInput)
		if lines := formatEditToolOutputWithInput(parsed, input, showOutput); len(lines) > 0 {
			return lines
		}
	case "read_file", "read":
		if lines := formatReadToolOutput(parsed); len(lines) > 0 {
			return lines
		}
	case "glob_search", "glob":
		if lines := formatCountToolOutput(parsed, "numFiles", "files"); len(lines) > 0 {
			return lines
		}
	case "rg", "grep_search", "grep":
		if lines := formatSearchToolOutput(parsed); len(lines) > 0 {
			return lines
		}
	}

	if lines := formatMarkdownToolOutput(parsed); len(lines) > 0 {
		return lines
	}
	if lines := formatGenericToolOutput(parsed); len(lines) > 0 {
		return lines
	}
	return nil
}

// hiddenToolDisplayLines implements the hidden tool display lines operation.
func hiddenToolDisplayLines(entry bubbleEntry, content string, frame int) []string {
	switch strings.ToLower(strings.TrimSpace(entry.ToolName)) {
	case "bash", "run_shell_command", "shell", "powershell":
		if entry.Running {
			return formatBashRunningToolLines(entry.ToolInput)
		}
		if parsed, ok := parseJSONMap(content); ok {
			return formatBashToolOutput(parsed, entry.ToolInput, false)
		}
		return nil
	case "write_file", "write":
		if parsed, ok := parseJSONMap(content); ok {
			input, _ := parseJSONMap(entry.ToolInput)
			return formatWriteToolOutputWithInput(parsed, input, false)
		}
		return nil
	case "edit_file", "edit":
		if parsed, ok := parseJSONMap(content); ok {
			input, _ := parseJSONMap(entry.ToolInput)
			return formatEditToolOutputWithInput(parsed, input, false)
		}
		return nil
	case "todowrite", "todo_write", "todos", "todo":
		if entry.Running {
			if parsed, ok := parseJSONMap(entry.ToolInput); ok {
				return formatTodoToolOutput(parsed)
			}
			return nil
		}
		if parsed, ok := parseJSONMap(content); ok {
			return formatTodoToolOutput(parsed)
		}
		return nil
	case "rg", "grep_search", "grep":
		if parsed, ok := parseJSONMap(content); ok {
			return formatSearchToolOutput(parsed)
		}
		return nil
	case "video":
		if entry.Running {
			return formatVideoToolRunning(entry.ToolInput, frame)
		}
		if parsed, ok := parseJSONMap(content); ok {
			return formatVideoToolOutput(parsed, false)
		}
		return nil
	}
	if isAskUserQuestionTool(entry.ToolName) && entry.Running {
		lines := []string{askUserQuestionPromptCue(frame)}
		lines = append(lines, formatAskUserQuestionPrompt(entry.ToolInput)...)
		return lines
	}
	if parsed, ok := parseJSONMap(content); ok {
		if lines := formatMarkdownToolOutput(parsed); len(lines) > 0 {
			return lines
		}
		return formatGenericToolOutput(parsed)
	}
	if content != "" {
		return strings.Split(content, "\n")
	}
	return nil
}
