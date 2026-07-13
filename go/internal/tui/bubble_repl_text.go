// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// formatCookedDuration implements the format cooked duration operation.
func formatCookedDuration(d time.Duration) string {
	if d <= 0 {
		return "0ms"
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Round(time.Millisecond).Milliseconds())
	}
	if d < 10*time.Second {
		return fmt.Sprintf("%.1fs", float64(d.Round(100*time.Millisecond))/float64(time.Second))
	}
	return fmt.Sprintf("%ds", int(d.Round(time.Second).Seconds()))
}

// assistantSpeedSuffix implements the assistant speed suffix operation.
func assistantSpeedSuffix(entry bubbleEntry) string {
	metrics := formatLLMDecodeMetrics(entry.PromptTime, entry.TTFT, entry.DecodeTime, entry.TokenSpeed, entry.OutputTokens)
	if metrics == "" {
		return ""
	}
	return " · " + metrics
}

// formatLLMDecodeMetrics implements the format llm decode metrics operation.
func formatLLMDecodeMetrics(promptTime, ttft, decodeTime time.Duration, tokensPerSecond float64, outputTokens uint32) string {
	var parts []string
	if promptTime > 0 {
		parts = append(parts, "prompt "+formatCookedDuration(promptTime))
	}
	return strings.Join(parts, " · ")
}

// formatTokenSpeed implements the format token speed operation.
func formatTokenSpeed(tokensPerSecond float64) string {
	if tokensPerSecond <= 0 {
		return ""
	}
	switch {
	case tokensPerSecond >= 100:
		return fmt.Sprintf("%.0f tok/s", tokensPerSecond)
	case tokensPerSecond >= 10:
		return fmt.Sprintf("%.1f tok/s", tokensPerSecond)
	default:
		return fmt.Sprintf("%.2f tok/s", tokensPerSecond)
	}
}

// formatCompactionNotice implements the format compaction notice operation.
func formatCompactionNotice(event BubbleREPLCompactionEvent) string {
	var parts []string
	parts = append(parts, "context compacted")
	if event.Reason != "" {
		parts = append(parts, event.Reason)
	}
	if event.TaskKind != "" {
		parts = append(parts, "task="+event.TaskKind)
	}
	if event.RemovedMessageCount > 0 {
		parts = append(parts, fmt.Sprintf("removed=%d", event.RemovedMessageCount))
	}
	if saved := event.BeforeTokens - event.AfterTokens; saved > 0 {
		parts = append(parts, fmt.Sprintf("saved=%d tokens", saved))
	}
	if event.BackupID != "" {
		parts = append(parts, "backup="+event.BackupID)
	}
	if len(parts) == 1 {
		return ""
	}
	return strings.Join(parts, " · ")
}

// formatCompactCount implements the format compact count operation.
func formatCompactCount(value uint64) string {
	switch {
	case value >= 1_000_000:
		return fmt.Sprintf("%dm", value/1_000_000)
	case value >= 1_000:
		return fmt.Sprintf("%dk", value/1_000)
	default:
		return fmt.Sprintf("%d", value)
	}
}

// summarizeToolInput implements the summarize tool input operation.
func summarizeToolInput(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "{}"
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return fitLine(trimmed, 120)
	}
	for _, key := range []string{"command", "path", "filePath", "file_path", "pattern", "query", "url"} {
		if value := stringField(parsed, key); strings.TrimSpace(value) != "" {
			return key + "=" + fitLine(value, 100)
		}
	}
	if pretty, err := json.Marshal(parsed); err == nil {
		return fitLine(string(pretty), 120)
	}
	return fitLine(trimmed, 120)
}

// statusMarker implements the status marker operation.
func statusMarker(frame int) string {
	if positiveMod(frame, 2) == 0 {
		return "*"
	}
	return "✱"
}

// positiveMod implements the positive mod operation.
func positiveMod(value int, divisor int) int {
	if divisor <= 0 {
		return 0
	}
	result := value % divisor
	if result < 0 {
		result += divisor
	}
	return result
}

// permissionFooterText implements the permission footer text operation.
func permissionFooterText(mode string) string {
	switch mode {
	case "danger_full_access":
		return "bypass permissions on"
	case "workspace_write":
		return "workspace write on"
	case "readonly":
		return "read only"
	case "":
		return "permissions active"
	default:
		return strings.ReplaceAll(mode, "_", " ")
	}
}

// defaultString implements the default string operation.
func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// wrapText implements the wrap text operation.
func wrapText(text string, width int) []string {
	if width <= 0 {
		width = 80
	}
	var out []string
	for _, paragraph := range strings.Split(text, "\n") {
		runes := []rune(paragraph)
		if len(runes) == 0 {
			out = append(out, "")
			continue
		}
		for len(runes) > width {
			cut := width
			for i := width; i > 0; i-- {
				if runes[i-1] == ' ' || runes[i-1] == '\t' {
					cut = i
					break
				}
			}
			out = append(out, strings.TrimSpace(string(runes[:cut])))
			runes = []rune(strings.TrimLeft(string(runes[cut:]), " \t"))
		}
		out = append(out, string(runes))
	}
	return out
}

// fitViewport implements the fit viewport operation.
func fitViewport(view string, width int, height int) string {
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	sourceLines := strings.Split(view, "\n")
	lines := make([]string, 0, len(sourceLines))
	for _, line := range sourceLines {
		lines = append(lines, wrapVisibleLine(line, width)...)
	}
	if len(lines) > height {
		lines = lines[len(lines)-height:]
	}
	return strings.Join(lines, "\n")
}

// fitLine implements the fit line operation.
func fitLine(line string, width int) string {
	if width <= 0 {
		width = 80
	}
	if visibleRuneLen(line) <= width {
		return line
	}
	if width <= 1 {
		return truncateVisibleRunes(line, width)
	}
	return truncateVisibleRunes(line, width-1) + "~"
}

// fitMultiline implements the fit multiline operation.
func fitMultiline(text string, width int) string {
	if text == "" {
		return ""
	}
	if width <= 0 {
		width = 80
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = fitLine(line, width)
	}
	return strings.Join(lines, "\n")
}

// wrapFooterLine implements the wrap footer line operation.
func wrapFooterLine(line string, width int) []string {
	return wrapVisibleLine(line, width)
}

// wrapVisibleLine implements the wrap visible line operation.
func wrapVisibleLine(line string, width int) []string {
	if width <= 0 {
		width = 80
	}
	if width < 1 {
		width = 1
	}
	if line == "" {
		return []string{""}
	}
	if visibleRuneLen(line) <= width {
		return []string{line}
	}
	var lines []string
	remaining := line
	for visibleRuneLen(remaining) > width {
		chunk, rest := splitVisibleLineAtWidth(remaining, width)
		lines = append(lines, chunk)
		remaining = rest
		if remaining == "" {
			break
		}
	}
	if remaining != "" {
		lines = append(lines, remaining)
	}
	return lines
}

// splitVisibleLineAtWidth implements the split visible line at width operation.
func splitVisibleLineAtWidth(s string, width int) (string, string) {
	if width <= 0 {
		return "", s
	}
	visible := 0
	var chunk strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '\x1b' {
			if end, ok := ansiEscapeSequenceEnd(s, i); ok {
				chunk.WriteString(s[i:end])
				i = end
				continue
			}
		}
		if visible >= width {
			return chunk.String(), strings.TrimLeft(s[i:], " \t")
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 0 {
			break
		}
		chunk.WriteString(s[i : i+size])
		visible++
		i += size
	}
	return chunk.String(), ""
}

// ansiEscapeSequenceEnd implements the ansi escape sequence end operation.
func ansiEscapeSequenceEnd(s string, start int) (int, bool) {
	if start < 0 || start >= len(s) || s[start] != '\x1b' {
		return start, false
	}
	if start+1 >= len(s) {
		return len(s), true
	}
	switch s[start+1] {
	case '[':
		for i := start + 2; i < len(s); i++ {
			if isANSIFinalByte(s[i]) {
				return i + 1, true
			}
		}
		return len(s), true
	case ']':
		return ansiStringTerminatorEnd(s, start+2), true
	case 'P', 'X', '^', '_':
		return ansiStringTerminatorEnd(s, start+2), true
	default:
		if start+2 < len(s) {
			return start + 2, true
		}
		return len(s), true
	}
}

// ansiStringTerminatorEnd implements the ansi string terminator end operation.
func ansiStringTerminatorEnd(s string, start int) int {
	for i := start; i < len(s); i++ {
		if s[i] == '\a' {
			return i + 1
		}
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '\\' {
			return i + 2
		}
	}
	return len(s)
}

// isANSIFinalByte implements the is ansi final byte operation.
func isANSIFinalByte(b byte) bool {
	return b >= 0x40 && b <= 0x7e
}

// visibleRuneLen implements the visible rune len operation.
func visibleRuneLen(s string) int {
	count := 0
	for i := 0; i < len(s); {
		if s[i] == '\x1b' {
			if end, ok := ansiEscapeSequenceEnd(s, i); ok {
				i = end
				continue
			}
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		if size == 0 {
			continue
		}
		count++
		i += size
	}
	return count
}

// truncateVisibleRunes implements the truncate visible runes operation.
func truncateVisibleRunes(s string, width int) string {
	if width <= 0 {
		return ""
	}
	visible := 0
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '\x1b' {
			if end, ok := ansiEscapeSequenceEnd(s, i); ok {
				b.WriteString(s[i:end])
				i = end
				continue
			}
		}
		if visible >= width {
			break
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 0 {
			break
		}
		b.WriteString(s[i : i+size])
		visible++
		i += size
	}
	return b.String()
}

// shortenMiddle implements the shorten middle operation.
func shortenMiddle(s string, width int) string {
	runes := []rune(s)
	if width <= 0 || len(runes) <= width {
		return s
	}
	if width <= 3 {
		return string(runes[:width])
	}
	left := (width - 1) / 2
	right := width - 1 - left
	return string(runes[:left]) + "~" + string(runes[len(runes)-right:])
}

// max implements the max operation.
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
