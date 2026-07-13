// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Full-text search within conversation history in the TUI using incremental query matching with result highlighting via Lip Gloss styling and navigation between matches.
package tui

import (
	"fmt"
	"strconv"
	"strings"
)

// SearchMatch represents a single search match within session messages.
type SearchMatch struct {
	Turn         int           // 1-based turn number in the session
	Role         string        // Role of the message author (user, assistant)
	ContextLines []ContextLine // Surrounding context lines (3 before + match + 3 after)
}

// ContextLine represents one line of context around a search match.
type ContextLine struct {
	Text    string
	IsMatch bool
}

const contextRadius = 3

// SearchMessages searches messages for query, returning up to maxResults matches.
// Each message is a tuple of (turn, role, text). The function searches
// case-insensitively and returns surrounding context lines.
func SearchMessages(messages [][3]string, query string, maxResults int) []SearchMatch {
	if query == "" || maxResults <= 0 {
		return nil
	}

	queryLower := strings.ToLower(query)
	var results []SearchMatch

	for _, msg := range messages {
		if len(results) >= maxResults {
			break
		}

		turnStr, role, text := msg[0], msg[1], msg[2]
		lines := strings.Split(text, "\n")
		for lineIdx, line := range lines {
			if len(results) >= maxResults {
				break
			}

			if strings.Contains(strings.ToLower(line), queryLower) {
				start := lineIdx - contextRadius
				if start < 0 {
					start = 0
				}
				end := lineIdx + contextRadius + 1
				if end > len(lines) {
					end = len(lines)
				}

				var context []ContextLine
				for i := start; i < end; i++ {
					context = append(context, ContextLine{
						Text:    lines[i],
						IsMatch: i == lineIdx,
					})
				}

				results = append(results, SearchMatch{
					Turn:         func() int { n, _ := strconv.Atoi(turnStr); return n }(),
					Role:         role,
					ContextLines: context,
				})
			}
		}
	}

	return results
}

// RenderSearchResults renders search results as ANSI-colored output.
func RenderSearchResults(matches []SearchMatch, query string) string {
	if len(matches) == 0 {
		return "\x1b[2mNo matches found for \"" + query + "\".\x1b[0m"
	}

	var out strings.Builder
	cyan := "\x1b[1;36m"
	yellow := "\x1b[1;33m"
	green := "\x1b[38;5;70m"
	dim := "\x1b[2m"
	bold := ""
	reset := "\x1b[0m"

	out.WriteString(cyan)
	out.WriteString("Found ")
	out.WriteString(bold)
	out.WriteString(fmt.Sprintf("%d", len(matches)))
	out.WriteString(reset)
	out.WriteString(" match(es) for \"")
	out.WriteString(query)
	out.WriteString("\".\x1b[0m\n\n")

	for _, m := range matches {
		out.WriteString(yellow)
		out.WriteString("  Turn ")
		out.WriteString(fmt.Sprintf("%d", m.Turn))
		out.WriteString(reset)
		out.WriteString(dim)
		out.WriteString("(" + m.Role + ")\x1b[0m")

		for _, cl := range m.ContextLines {
			if cl.IsMatch {
				highlighted := HighlightQueryInLine(cl.Text, query)
				out.WriteString(green)
				out.WriteString("  → ")
				out.WriteString(highlighted)
				out.WriteString(reset)
			} else {
				out.WriteString(dim)
				out.WriteString("    " + cl.Text + "\x1b[0m")
			}
			out.WriteByte('\n')
		}
		out.WriteByte('\n')
	}

	return out.String()
}

// HighlightQueryInLine highlights occurrences of query in line using ANSI reverse/bold.
func HighlightQueryInLine(line, query string) string {
	queryLower := strings.ToLower(query)
	lineLower := strings.ToLower(line)
	var result strings.Builder
	result.Grow(len(line) + 32)
	lastEnd := 0

	for pos := strings.Index(lineLower[lastEnd:], queryLower); pos >= 0; lastEnd += pos + len(query) {
		absPos := lastEnd + pos
		result.WriteString(line[lastEnd:absPos])
		result.WriteString("\x1b[7m") // reverse video
		result.WriteString(line[absPos : absPos+len(query)])
		result.WriteString("\x1b[27m") // reset reverse
		lastEnd = absPos + len(query)
	}

	result.WriteString(line[lastEnd:])
	return result.String()
}
