// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// SummaryCompressionBudget controls how aggressively compaction summaries are compressed by token budget. DefaultSummaryCompressionBudget targets 6000 tokens with configurable preservation ratios.
package runtime

import (
	"strings"
)

const defaultMaxChars = 1200
const defaultMaxLines = 24
const defaultMaxLineChars = 160

// SummaryCompressionBudget controls how aggressively a summary is compressed.
type SummaryCompressionBudget struct {
	MaxChars     int
	MaxLines     int
	MaxLineChars int
}

// DefaultSummaryCompressionBudget returns the standard compression budget.
func DefaultSummaryCompressionBudget() SummaryCompressionBudget {
	return SummaryCompressionBudget{
		MaxChars:     defaultMaxChars,
		MaxLines:     defaultMaxLines,
		MaxLineChars: defaultMaxLineChars,
	}
}

// SummaryCompressionResult holds the outcome of compressing a summary.
type SummaryCompressionResult struct {
	Summary               string
	OriginalChars         int
	CompressedChars       int
	OriginalLines         int
	CompressedLines       int
	RemovedDuplicateLines int
	OmittedLines          int
	Truncated             bool
}

// CompressSummary compresses a summary text according to the given budget.
func CompressSummary(summary string, budget SummaryCompressionBudget) SummaryCompressionResult {
	originalChars := len([]rune(summary))
	originalLines := strings.Count(summary, "\n") + 1

	if originalLines == 0 || budget.MaxChars == 0 || budget.MaxLines == 0 {
		return SummaryCompressionResult{
			Summary:               "",
			OriginalChars:         originalChars,
			CompressedChars:       0,
			OriginalLines:         originalLines,
			CompressedLines:       0,
			RemovedDuplicateLines: 0,
			OmittedLines:          originalLines,
			Truncated:             originalChars > 0,
		}
	}

	normalized := normalizeLines(summary, budget.MaxLineChars)
	if len(normalized.Lines) == 0 {
		return SummaryCompressionResult{
			Summary:               "",
			OriginalChars:         originalChars,
			CompressedChars:       0,
			OriginalLines:         originalLines,
			CompressedLines:       0,
			RemovedDuplicateLines: normalized.RemovedDuplicateLines,
			OmittedLines:          len(normalized.Lines),
			Truncated:             true,
		}
	}

	selected := selectLineIndexes(normalized.Lines, budget)
	compressedLines := make([]string, 0, len(selected))
	for _, idx := range selected {
		compressedLines = append(compressedLines, normalized.Lines[idx])
	}
	if len(compressedLines) == 0 {
		compressedLines = append(compressedLines, truncateLine(normalized.Lines[0], budget.MaxChars))
	}

	omittedLines := len(normalized.Lines) - len(compressedLines)
	if omittedLines > 0 {
		pushLineWithBudget(&compressedLines, omissionNotice(omittedLines), budget)
	}

	compressedSummary := strings.Join(compressedLines, "\n")

	return SummaryCompressionResult{
		Summary:               compressedSummary,
		OriginalChars:         originalChars,
		CompressedChars:       len([]rune(compressedSummary)),
		OriginalLines:         originalLines,
		CompressedLines:       len(compressedLines),
		RemovedDuplicateLines: normalized.RemovedDuplicateLines,
		OmittedLines:          omittedLines,
		Truncated:             compressedSummary != strings.TrimSpace(summary),
	}
}

// CompressSummaryText is a convenience wrapper that uses the default budget.
func CompressSummaryText(summary string) string {
	return CompressSummary(summary, DefaultSummaryCompressionBudget()).Summary
}

// normalizedSummary holds lines after deduplication and whitespace normalization.
type normalizedSummary struct {
	Lines                 []string
	RemovedDuplicateLines int
}

// normalizeLines implements the normalize lines operation.
func normalizeLines(summary string, maxLineChars int) normalizedSummary {
	seen := make(map[string]bool)
	var lines []string
	var removedDuplicateLines int

	for _, rawLine := range strings.Split(summary, "\n") {
		normalized := collapseInlineWhitespace(rawLine)
		if normalized == "" {
			continue
		}

		truncated := truncateLine(normalized, maxLineChars)
		dedupeKey := strings.ToLower(truncated)
		if seen[dedupeKey] {
			removedDuplicateLines++
			continue
		}
		seen[dedupeKey] = true

		lines = append(lines, truncated)
	}

	return normalizedSummary{
		Lines:                 lines,
		RemovedDuplicateLines: removedDuplicateLines,
	}
}

// selectLineIndexes implements the select line indexes operation.
func selectLineIndexes(lines []string, budget SummaryCompressionBudget) []int {
	selected := make(map[int]bool)

	for priority := 0; priority <= 3; priority++ {
		for index, line := range lines {
			if selected[index] || linePriority(line) != priority {
				continue
			}

			candidateLines := make([]string, 0, len(selected)+1)
			for si := range selected {
				candidateLines = append(candidateLines, lines[si])
			}
			candidateLines = append(candidateLines, line)

			if len(candidateLines) > budget.MaxLines {
				continue
			}
			if joinedCharCount(candidateLines) > budget.MaxChars {
				continue
			}

			selected[index] = true
		}
	}

	result := make([]int, 0, len(selected))
	for idx := range selected {
		result = append(result, idx)
	}
	return result
}

// pushLineWithBudget implements the push line with budget operation.
func pushLineWithBudget(lines *[]string, line string, budget SummaryCompressionBudget) {
	candidateLines := make([]string, len(*lines)+1)
	copy(candidateLines, *lines)
	candidateLines[len(candidateLines)-1] = line

	if len(candidateLines) <= budget.MaxLines && joinedCharCount(candidateLines) <= budget.MaxChars {
		*lines = append(*lines, line)
	}
}

// joinedCharCount implements the joined char count operation.
func joinedCharCount(lines []string) int {
	total := 0
	for _, l := range lines {
		total += len([]rune(l))
	}
	total += max(0, len(lines)-1) // newlines between lines
	return total
}

// linePriority implements the line priority operation.
func linePriority(line string) int {
	if line == "Summary:" || line == "Conversation summary:" || isCoreDetail(line) {
		return 0
	}
	if isSectionHeader(line) {
		return 1
	}
	if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "  - ") {
		return 2
	}
	return 3
}

// isCoreDetail implements the is core detail operation.
func isCoreDetail(line string) bool {
	prefixes := []string{
		"- Scope:",
		"- Current work:",
		"- Pending work:",
		"- Key files referenced:",
		"- Tools mentioned:",
		"- Recent user requests:",
		"- Previously compacted context:",
		"- Newly compacted context:",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	return false
}

// isSectionHeader implements the is section header operation.
func isSectionHeader(line string) bool {
	return len(line) > 0 && line[len(line)-1] == ':'
}

// omissionNotice implements the omission notice operation.
func omissionNotice(omittedLines int) string {
	return "- … " + itoa(omittedLines) + " additional line(s) omitted."
}

// collapseInlineWhitespace implements the collapse inline whitespace operation.
func collapseInlineWhitespace(line string) string {
	parts := strings.Fields(line)
	return strings.Join(parts, " ")
}

// truncateLine implements the truncate line operation.
func truncateLine(line string, maxChars int) string {
	if maxChars == 0 || len([]rune(line)) <= maxChars {
		return line
	}
	if maxChars == 1 {
		return "…"
	}
	runes := []rune(line)
	truncated := string(runes[:maxChars-1]) + "…"
	return truncated
}

// itoa implements the itoa operation.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
