// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"fmt"
	"strings"
)

// assistantStatusLine renders a compact Flutter-style status line for assistant messages.
// During a turn: "● Working · 1s" or "● Thinking · 2s"
// After a turn: "✓ Done · 3 tools · 2 files changed · 5s"
func assistantStatusLine(entry bubbleEntry, isLatestAssistant bool) []string {
	if isLatestAssistant && entry.Streaming {
		return renderWorkingStatus(entry)
	}
	if !isLatestAssistant && entry.Streaming {
		// Show a simplified "Working" indicator for non-latest streaming (from history view)
		return renderWorkingStatus(entry)
	}
	return renderDoneStatus(entry)
}

// renderWorkingStatus shows the working/thinking indicator with elapsed time.
func renderWorkingStatus(entry bubbleEntry) []string {
	elapsed := formatDuration(entry.Duration)
	status := "Working"
	if entry.Content == "" && entry.Finish == "" {
		status = "Thinking"
	}
	line := fmt.Sprintf("● %s · %s", status, elapsed)
	return []string{mutedStyle.Render(line)}
}

// renderDoneStatus shows the done indicator with turn summary (tools, files, duration).
func renderDoneStatus(entry bubbleEntry) []string {
	parts := []string{"✓ Done"}

	// Count tools
	toolCount := 0
	for _, tool := range entry.ToolNames {
		_ = tool
		toolCount++
	}
	if entry.ToolCount > 0 {
		toolCount = entry.ToolCount
	}

	// Count file changes
	fileChanges := len(entry.ChangedFiles)
	if len(entry.ChangedStats) > 0 {
		fileChanges = len(entry.ChangedStats)
	}

	// Format duration
	elapsed := formatDuration(entry.Duration)

	if toolCount > 0 {
		parts = append(parts, fmt.Sprintf("%d tool%s", toolCount, plural(toolCount)))
	}
	if fileChanges > 0 {
		parts = append(parts, fmt.Sprintf("%d file%s changed", fileChanges, plural(fileChanges)))
	}
	parts = append(parts, fmt.Sprintf("%s", elapsed))

	line := strings.Join(parts, " · ")
	return []string{mutedStyle.Render(line)}
}

// turnActivitySummary renders the Flutter-style turn activity summary block.
// This shows tools used, files changed, and work duration in a compact panel.
func turnActivitySummary(entry bubbleEntry, width int) []string {
	parts := []string{}

	// Header: icon + summary label
	hasFiles := len(entry.ChangedFiles) > 0 || len(entry.ChangedStats) > 0
	hasImages := len(entry.PreviewImages) > 0

	if !hasFiles && !hasImages {
		return nil
	}

	// Main label
	label := "Worked for " + formatDuration(entry.Duration)
	headerLine := toolDoneHeaderStyle.Render("├─ " + label)
	parts = append(parts, headerLine)

	// Files changed section
	if len(entry.ChangedStats) > 0 {
		parts = append(parts, "")
		parts = append(parts, changedFileSummaryHeaderStyle.Render("  Files changed:"))
		// Show top 5 files
		stats := entry.ChangedStats
		if len(stats) > 5 {
			stats = stats[:5]
		}
		for _, stat := range stats {
			added := ""
			if stat.Added > 0 {
				added = changedFileSummaryAddStyle.Render(fmt.Sprintf(" +%d", stat.Added))
			}
			removed := ""
			if stat.Removed > 0 {
				removed = changedFileSummaryRemoveStyle.Render(fmt.Sprintf(" -%d", stat.Removed))
			}
			fileLine := changedFileSummaryLineStyle.Render(fmt.Sprintf("    %s%s%s", stat.Path, added, removed))
			parts = append(parts, fileLine)
		}
		if len(entry.ChangedStats) > 5 {
			parts = append(parts, mutedStyle.Render(fmt.Sprintf("    ... %d more", len(entry.ChangedStats)-5)))
		}
	}

	// Files by changed files list (no stats)
	if len(entry.ChangedFiles) > 0 && len(entry.ChangedStats) == 0 {
		parts = append(parts, "")
		parts = append(parts, changedFileSummaryHeaderStyle.Render("  Files changed:"))
		files := entry.ChangedFiles
		if len(files) > 10 {
			files = files[:10]
		}
		for _, file := range files {
			parts = append(parts, changedFileSummaryLineStyle.Render(fmt.Sprintf("    %s", file)))
		}
		if len(entry.ChangedFiles) > 10 {
			parts = append(parts, mutedStyle.Render(fmt.Sprintf("    ... %d more", len(entry.ChangedFiles)-10)))
		}
	}

	// Tools used
	if entry.ToolCount > 0 {
		parts = append(parts, "")
		parts = append(parts, toolDoneHeaderStyle.Render("  Tools:"))
		// Show unique tool names
		seen := make(map[string]bool)
		for _, name := range entry.ToolNames {
			if seen[name] {
				continue
			}
			seen[name] = true
			parts = append(parts, toolDoneDetailStyle.Render(fmt.Sprintf("    %s", name)))
		}
	}

	// Preview images
	if len(entry.PreviewImages) > 0 {
		parts = append(parts, "")
		parts = append(parts, toolDoneHeaderStyle.Render("  Images:"))
		images := entry.PreviewImages
		if len(images) > 5 {
			images = images[:5]
		}
		for _, img := range images {
			parts = append(parts, toolDoneDetailStyle.Render(fmt.Sprintf("    %s", img)))
		}
		if len(entry.PreviewImages) > 5 {
			parts = append(parts, mutedStyle.Render(fmt.Sprintf("    ... %d more", len(entry.PreviewImages)-5)))
		}
	}

	parts = append(parts, "")
	return parts
}

// changedFileSummaryHeaderStyle is defined in bubble_repl_render_assistant.go

// thinkingIndicator renders the animated "Thinking" indicator for empty assistant messages.
func thinkingIndicator(frame int) []string {
	dots := "..."
	switch frame % 3 {
	case 0:
		dots = "·"
	case 1:
		dots = "··"
	case 2:
		dots = "···"
	}
	line := fmt.Sprintf("● Thinking · %s", dots)
	return []string{mutedStyle.Render(line)}
}

// renderThinkingBlock renders a collapsible thinking/reasoning block.
// In TUI we show it as a muted section with a header.
func renderThinkingBlock(text string, width int) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	content := strings.TrimSpace(text)
	if len(content) > 2000 {
		content = content[:2000] + "..."
	}
	lines := []string{
		ruleStyle.Render("── Reasoning ──"),
	}
	for _, line := range wrapText(content, max(20, width-4)) {
		lines = append(lines, mutedStyle.Render("  "+line))
	}
	lines = append(lines, ruleStyle.Render("────────────────"))
	lines = append(lines, "")
	return lines
}

// renderAskBlock renders an ask_user_question prompt with options.
func renderAskBlock(question string, options []string, width int) []string {
	if question == "" && len(options) == 0 {
		return nil
	}
	lines := []string{
		toolHeaderStyle.Render("── Question ──"),
	}
	if question != "" {
		for _, line := range wrapText(question, max(20, width-4)) {
			lines = append(lines, responseStyle.Render("  "+line))
		}
	}
	if len(options) > 0 {
		lines = append(lines, "")
		lines = append(lines, toolDoneHeaderStyle.Render("  Options:"))
		for i, opt := range options {
			lines = append(lines, toolDoneDetailStyle.Render(fmt.Sprintf("    %d. %s", i+1, opt)))
		}
	}
	lines = append(lines, "")
	return lines
}

// renderAssistantBlockAsFlutter renders an assistant message with its full context
// (status line, reasoning, content, tools, and turn summary) as a single Flutter-style block.
func renderAssistantBlockAsFlutter(entry bubbleEntry, index int, model bubbleREPLModel, width int, frame int) []string {
	var lines []string

	// 1. Status line (Flutter's _AssistantTurnStatusLine)
	isLatest := index == len(model.history)-1 || model.history[index+1].Role != "tool"
	lines = append(lines, assistantStatusLine(entry, isLatest)...)
	lines = append(lines, "")

	// 2. Reasoning block (Flutter's reasoning elements)
	if entry.Reasoning != "" {
		lines = append(lines, renderThinkingBlock(entry.Reasoning, width)...)
	}

	// 3. Assistant content (Flutter's text elements)
	content := normalizeAssistantDisplayContent(entry.Content)
	if content != "" {
		block := renderAssistantBlockWithFrame(entry, width, frame)
		lines = append(lines, block...)
	}

	// 4. Check if this turn has tools (for Flutter-style activity summary and tool display)
	hasTools := false
	toolEnd := index
	for j := index + 1; j < len(model.history); j++ {
		if model.history[j].Role == "tool" {
			hasTools = true
			toolEnd = j
		} else {
			break
		}
	}

	// 5. Render tool blocks for this turn (if any)
	if hasTools {
		for j := index + 1; j <= toolEnd; j++ {
			toolEntry := model.history[j]
			if toolEntry.ToolName != "" {
				toolLines := renderToolBlock(toolEntry, width, true)
				lines = append(lines, toolLines...)
			}
		}
	}

	// 6. Turn activity summary (Flutter's _TurnActivitySummary)
	if entry.Duration > 0 {
		// Gather tool info from trailing tool entries
		if hasTools {
			for j := index + 1; j <= toolEnd; j++ {
				toolEntry := model.history[j]
				if toolEntry.ToolName != "" {
					entry.ToolNames = append(entry.ToolNames, toolEntry.ToolName)
				}
				if toolEntry.ToolCount > 0 {
					entry.ToolCount += toolEntry.ToolCount
				}
				entry.ChangedFiles = append(entry.ChangedFiles, toolEntry.ChangedFiles...)
				entry.ChangedStats = append(entry.ChangedStats, toolEntry.ChangedStats...)
				entry.PreviewImages = append(entry.PreviewImages, toolEntry.PreviewImages...)
			}
		}

		// Render turn activity summary
		summary := turnActivitySummary(entry, width)
		if summary != nil {
			lines = append(lines, summary...)
		}
	}

	if len(lines) == 0 {
		// Fallback: streaming thinking indicator
		lines = append(lines, thinkingIndicator(frame)...)
	}
	lines = append(lines, "")

	return lines
}