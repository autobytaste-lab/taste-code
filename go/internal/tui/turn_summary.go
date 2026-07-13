// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// TurnSummaryRenderer summarizes a completed conversation turn displaying token usage breakdown, time elapsed, and context window impact after each LLM response completes.
package tui

import (
	"encoding/json"
	"fmt"
	"strings"
)

// MessageTurnSummary holds the data needed to render a post-turn summary.
type MessageTurnSummary struct {
	AssistantMessages []AssistantMessage
	CostDelta         *float64
	ChangedFiles      []string
}

// AssistantMessage represents one assistant message in a turn.
type AssistantMessage struct {
	Blocks []ContentBlock
}

// ContentBlock is a variant representing different block types from the LLM response.
type ContentBlock struct {
	BlockType string // "text", "tool_use", etc.
	Name      string // tool name for tool_use blocks
	Input     string // JSON input string for tool_use blocks
	Text      string // text content for text blocks
}

// WriteTools lists tool names known to modify files.
var writeTools = []string{
	"str_replace_editor",
	"str_replace_based_edit_tool",
	"write_file",
	"create_file",
	"edit_file",
}

const (
	turnSummaryReset = "\x1b[0m"
	turnSummaryDim   = "\x1b[2m"
	turnSummaryBold  = "\x1b[1m"
	turnSummaryBlue  = "\x1b[38;5;75m"
	turnSummaryCyan  = "\x1b[38;5;81m"
	turnSummaryGreen = "\x1b[38;5;114m"
	turnSummaryGold  = "\x1b[38;5;220m"
)

// IsWriteTool returns true if the tool name is known to modify files.
func IsWriteTool(name string) bool {
	lower := strings.ToLower(name)
	for _, w := range writeTools {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return strings.Contains(lower, "write") ||
		strings.Contains(lower, "edit") ||
		strings.Contains(lower, "create") ||
		strings.Contains(lower, "patch")
}

// ExtractFilePath extracts a file path from a JSON tool-use input string.
func ExtractFilePath(input string) *string {
	var v map[string]interface{}
	if err := json.Unmarshal([]byte(input), &v); err != nil {
		return nil
	}

	for _, key := range []string{"path", "filePath", "file_path", "filename", "filepath"} {
		if val, ok := v[key]; ok {
			if str, ok := val.(string); ok && str != "" {
				return &str
			}
		}
	}
	return nil
}

// RenderTurnSummary renders a compact, scannable summary card after each completed assistant turn.
func RenderTurnSummary(summary *MessageTurnSummary) string {
	if summary == nil || len(summary.AssistantMessages) == 0 {
		return ""
	}

	toolCounts := make(map[string]int)
	changedFiles := uniqueStrings(summary.ChangedFiles)
	assistantSummary := assistantTextSummary(summary.AssistantMessages)

	for _, msg := range summary.AssistantMessages {
		for _, block := range msg.Blocks {
			if block.BlockType == "tool_use" {
				toolCounts[block.Name]++
				if IsWriteTool(block.Name) {
					if path := ExtractFilePath(block.Input); path != nil && !containsString(changedFiles, *path) {
						changedFiles = append(changedFiles, *path)
					}
				}
			}
		}
	}

	if len(toolCounts) == 0 && assistantSummary == "" {
		return ""
	}

	changedFiles = artifactDisplayFiles(changedFiles)

	var lines []string
	lines = append(lines, fmt.Sprintf("  %s╭─%s %s%sTurn summary%s", turnSummaryBlue, turnSummaryReset, turnSummaryBold, turnSummaryBlue, turnSummaryReset))
	if assistantSummary != "" {
		lines = append(lines, fmt.Sprintf("  %s│%s  %sAssistant%s %s", turnSummaryBlue, turnSummaryReset, turnSummaryDim, turnSummaryReset, assistantSummary))
	}
	if len(toolCounts) > 0 {
		lines = append(lines, fmt.Sprintf("  %s│%s  %sTools%s     %s", turnSummaryBlue, turnSummaryReset, turnSummaryDim, turnSummaryReset, renderToolChips(toolCounts)))
	}
	lines = append(lines, fmt.Sprintf("  %s│%s  %sChanged%s   %s", turnSummaryBlue, turnSummaryReset, turnSummaryDim, turnSummaryReset, renderChangedFiles(changedFiles)))

	if summary.CostDelta != nil && *summary.CostDelta > 0.0001 {
		lines = append(lines, fmt.Sprintf("  %s│%s  %sCost%s      %s%s%s", turnSummaryBlue, turnSummaryReset, turnSummaryDim, turnSummaryReset, turnSummaryGold, FormatCost(*summary.CostDelta), turnSummaryReset))
	}

	lines = append(lines, fmt.Sprintf("  %s╰─%s %sDone%s", turnSummaryBlue, turnSummaryReset, turnSummaryGreen, turnSummaryReset))
	return strings.Join(lines, "\n") + "\n"
}

// assistantTextSummary implements the assistant text summary operation.
func assistantTextSummary(messages []AssistantMessage) string {
	var parts []string
	for _, msg := range messages {
		for _, block := range msg.Blocks {
			if block.BlockType != "text" {
				continue
			}
			text := strings.TrimSpace(block.Text)
			if text != "" {
				parts = append(parts, compactWhitespace(text))
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return truncateRunes(strings.Join(parts, " "), 140)
}

// compactWhitespace implements the compact whitespace operation.
func compactWhitespace(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

// truncateRunes implements the truncate runes operation.
func truncateRunes(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	if limit == 1 {
		return "…"
	}
	return string(runes[:limit-1]) + "…"
}

// renderToolChips implements the render tool chips operation.
func renderToolChips(counts map[string]int) string {
	var parts []string
	for _, name := range sortedToolNames(counts) {
		count := counts[name]
		short := shortenToolName(name)
		label := short
		if count > 1 {
			label = fmt.Sprintf("%s ×%d", short, count)
		}
		parts = append(parts, fmt.Sprintf("%s%s%s", turnSummaryCyan, label, turnSummaryReset))
	}
	return strings.Join(parts, fmt.Sprintf(" %s•%s ", turnSummaryDim, turnSummaryReset))
}

// artifactDisplayFiles implements the artifact display files operation.
func artifactDisplayFiles(paths []string) []string {
	var out []string
	for _, path := range uniqueStrings(paths) {
		if isTurnSummaryArtifactPath(path) {
			out = append(out, path)
		}
	}
	return out
}

// isTurnSummaryArtifactPath implements the is turn summary artifact path operation.
func isTurnSummaryArtifactPath(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	lower := strings.ToLower(path)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return true
	}
	if i := strings.IndexAny(lower, "?#"); i >= 0 {
		lower = lower[:i]
	}
	if isDocumentationPath(lower) || isMarkdownPath(lower) || isImagePath(lower) || isVideoPath(lower) {
		return true
	}
	return isDocumentPath(lower)
}

// isDocumentationPath implements the is documentation path operation.
func isDocumentationPath(path string) bool {
	normalized := strings.ReplaceAll(path, "\\", "/")
	return strings.HasPrefix(normalized, "docs/") ||
		strings.Contains(normalized, "/docs/") ||
		strings.Contains(normalized, "/documentation/") ||
		strings.HasPrefix(normalized, "documentation/")
}

// isMarkdownPath implements the is markdown path operation.
func isMarkdownPath(path string) bool {
	return hasAnySuffix(path, []string{".md", ".markdown", ".mdown", ".mdx"})
}

// isImagePath implements the is image path operation.
func isImagePath(path string) bool {
	return hasAnySuffix(path, []string{
		".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico",
		".tif", ".tiff", ".avif",
	})
}

// isVideoPath implements the is video path operation.
func isVideoPath(path string) bool {
	return hasAnySuffix(path, []string{
		".mp4", ".mov", ".m4v", ".webm", ".avi", ".mkv", ".ogv", ".3gp", ".3g2",
	})
}

// isDocumentPath implements the is document path operation.
func isDocumentPath(path string) bool {
	return hasAnySuffix(path, []string{
		".pdf", ".txt", ".rtf", ".doc", ".docx", ".ppt", ".pptx", ".xls", ".xlsx", ".csv",
	})
}

// hasAnySuffix implements the has any suffix operation.
func hasAnySuffix(value string, suffixes []string) bool {
	for _, suffix := range suffixes {
		if strings.HasSuffix(value, suffix) {
			return true
		}
	}
	return false
}

// renderChangedFiles implements the render changed files operation.
func renderChangedFiles(changedFiles []string) string {
	n := len(changedFiles)
	if n == 0 {
		return fmt.Sprintf("%sNo file edits%s", turnSummaryDim, turnSummaryReset)
	}

	var names []string
	for _, p := range changedFiles[:min(3, n)] {
		names = append(names, baseName(p))
	}
	if extra := n - 3; extra > 0 {
		names = append(names, fmt.Sprintf("+%d more", extra))
	}

	fileLabel := "files"
	if n == 1 {
		fileLabel = "file"
	}

	return fmt.Sprintf("%s%d %s%s %s(%s)%s", turnSummaryGreen, n, fileLabel, turnSummaryReset, turnSummaryDim, strings.Join(names, ", "), turnSummaryReset)
}

// sortedToolNames implements the sorted tool names operation.
func sortedToolNames(counts map[string]int) []string {
	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	// Simple sort for deterministic output.
	for i := 0; i < len(names); i++ {
		for j := i + 1; j < len(names); j++ {
			if names[i] > names[j] {
				names[i], names[j] = names[j], names[i]
			}
		}
	}
	return names
}

// uniqueStrings implements the unique strings operation.
func uniqueStrings(values []string) []string {
	var out []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !containsString(out, value) {
			out = append(out, value)
		}
	}
	return out
}

// containsString implements the contains string operation.
func containsString(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}

// min implements the min operation.
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// shortenToolName maps verbose tool names to short display labels.
func shortenToolName(name string) string {
	switch name {
	case "str_replace_editor", "str_replace_based_edit_tool":
		return "edit"
	case "bash", "shell", "run_shell_command":
		return "bash"
	case "read_file", "view_file":
		return "read"
	case "write_file", "create_file", "edit_file":
		return "write"
	case "glob_search":
		return "glob"
	case "grep_search":
		return "grep"
	case "list_directory":
		return "ls"
	case "web_search":
		return "search"
	case "web_fetch", "fetch_url":
		return "fetch"
	default:
		return name
	}
}

// baseName implements the base name operation.
func baseName(path string) string {
	if i := strings.LastIndex(path, "/"); i >= 0 {
		return path[i+1:]
	}
	if i := strings.LastIndex(path, "\\"); i >= 0 {
		return path[i+1:]
	}
	return path
}

// formatCost formats a cost value as a dollar amount.
func FormatCost(cost float64) string {
	if cost < 0.01 {
		return fmt.Sprintf("$%.4f", cost)
	}
	return fmt.Sprintf("$%.3f", cost)
}
