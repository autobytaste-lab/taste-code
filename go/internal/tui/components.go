// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Reusable Lip Gloss styled component builders (badges, labels, dividers) for consistent visual elements across the REPL interface including session metadata display and tool block borders.
package tui

import (
	"fmt"
	"strings"
)

// DiffViewer renders an interactive diff between two text versions.
type DiffViewer struct {
	oldContent string
	newContent string
	cursorLine int
	showHunks  bool
}

// NewDiffViewer creates a new diff viewer for the given old and new content.
func NewDiffViewer(oldContent, newContent string) *DiffViewer {
	return &DiffViewer{
		oldContent: oldContent,
		newContent: newContent,
		showHunks:  true,
	}
}

// Render renders the diff as a unified diff format.
func (d *DiffViewer) Render() string {
	if d.oldContent == d.newContent {
		return "No changes detected."
	}

	oldLines := strings.Split(d.oldContent, "\n")
	newLines := strings.Split(d.newContent, "\n")

	var sb strings.Builder
	sb.WriteString("--- old\n+++ new\n")

	hunks := computeUnifiedHunks(oldLines, newLines)
	for i, hunk := range hunks {
		if d.showHunks && i > 0 {
			sb.WriteString("\n@@ ")
			sb.WriteString(fmt.Sprintf("-%d,%d +%d,%d", hunk.OldStart, hunk.OldEnd-hunk.OldStart, hunk.NewStart, hunk.NewEnd-hunk.NewStart))
			sb.WriteString(" @@\n")
		}

		for _, line := range hunk.Lines {
			switch line.Type {
			case "context":
				sb.WriteString(" ")
				sb.WriteString(line.Content)
			case "added":
				sb.WriteString("+")
				sb.WriteString(line.Content)
			case "removed":
				sb.WriteString("-")
				sb.WriteString(line.Content)
			}
			sb.WriteString("\n")
		}
	}

	return sb.String()
}

// DiffLine represents a single line in a unified diff.
type DiffLine struct {
	Type    string // "context", "added", "removed"
	Content string
}

// DiffHunk represents a contiguous block of changes.
type DiffHunk struct {
	OldStart int
	OldEnd   int
	NewStart int
	NewEnd   int
	Lines    []DiffLine
}

// computeUnifiedHunks computes unified diff hunks between old and new line arrays.
func computeUnifiedHunks(oldLines, newLines []string) []DiffHunk {
	var hunks []DiffHunk

	i, j := 0, 0
	for i < len(oldLines) && j < len(newLines) {
		if oldLines[i] == newLines[j] {
			// Context line — accumulate for hunk
			hunk := DiffHunk{OldStart: i + 1, NewStart: j + 1}
			contextCount := 0
			for i < len(oldLines) && j < len(newLines) && oldLines[i] == newLines[j] {
				if contextCount >= 3 {
					hunks = append(hunks, hunk)
					hunk = DiffHunk{OldStart: i + 1, NewStart: j + 1}
					contextCount = 0
				}
				hunk.Lines = append(hunk.Lines, DiffLine{"context", oldLines[i]})
				i++
				j++
				contextCount++
			}
			if len(hunk.Lines) > 0 && contextCount < 3 {
				hunks = append(hunks, hunk)
			}
			continue
		}

		// Start of a change — collect the hunk
		startOld := i
		startNew := j
		var lines []DiffLine

		// Collect context before
		ctxBefore := 0
		for i > startOld && ctxBefore < 3 {
			i--
			j--
			lines = append([]DiffLine{{"context", oldLines[i]}}, lines...)
			ctxBefore++
		}

		// Collect removed/added lines
		for i < len(oldLines) && j < len(newLines) {
			if oldLines[i] == newLines[j] {
				break
			}
			lines = append(lines, DiffLine{"removed", oldLines[i]})
			i++
			lines = append(lines, DiffLine{"added", newLines[j]})
			j++
		}

		// Collect context after
		ctxAfter := 0
		for i < len(oldLines) && j < len(newLines) && oldLines[i] == newLines[j] {
			if ctxAfter >= 3 {
				break
			}
			lines = append(lines, DiffLine{"context", oldLines[i]})
			i++
			j++
			ctxAfter++
		}

		hunks = append(hunks, DiffHunk{
			OldStart: startOld + 1,
			OldEnd:   i,
			NewStart: startNew + 1,
			NewEnd:   j,
			Lines:    lines,
		})
	}

	// Handle remaining lines in old (deletions)
	for i < len(oldLines) {
		hunks = append(hunks, DiffHunk{
			OldStart: i + 1,
			OldEnd:   len(oldLines),
			Lines:    []DiffLine{{"removed", oldLines[i]}},
		})
		i++
	}

	// Handle remaining lines in new (additions)
	for j < len(newLines) {
		hunks = append(hunks, DiffHunk{
			NewStart: j + 1,
			NewEnd:   len(newLines),
			Lines:    []DiffLine{{"added", newLines[j]}},
		})
		j++
	}

	return hunks
}

// Pager renders scrollable content with navigation hints.
type Pager struct {
	content  string
	pageSize int
	cursor   int // current line offset
}

// NewPager creates a pager for the given content.
func NewPager(content string, pageSize int) *Pager {
	if pageSize == 0 {
		pageSize = 24
	}
	return &Pager{content: content, pageSize: pageSize}
}

// Render renders the current page of content with navigation hints.
func (p *Pager) Render() string {
	lines := strings.Split(p.content, "\n")
	totalLines := len(lines)
	if totalLines == 0 {
		return "(empty)"
	}

	start := p.cursor
	end := start + p.pageSize
	if end > totalLines {
		end = totalLines
	}

	var sb strings.Builder
	for i := start; i < end && i < totalLines; i++ {
		sb.WriteString(fmt.Sprintf("%4d | %s\n", i+1, lines[i]))
	}

	// Navigation hints
	if end < totalLines {
		sb.WriteString("\n[Press down to scroll — " + fmt.Sprintf("%d more lines]", totalLines-end))
	} else if start > 0 {
		sb.WriteString("\n[At bottom — press up to scroll back]")
	}

	return sb.String()
}

// PageDown moves the cursor forward by one page.
func (p *Pager) PageDown() bool {
	if p.cursor+p.pageSize >= len(strings.Split(p.content, "\n")) {
		return false
	}
	p.cursor += p.pageSize
	return true
}

// PageUp moves the cursor backward by one page.
func (p *Pager) PageUp() bool {
	if p.cursor <= 0 {
		return false
	}
	p.cursor -= p.pageSize
	if p.cursor < 0 {
		p.cursor = 0
	}
	return true
}

// Search highlights matches in the content.
type Search struct {
	content       string
	query         string
	caseSensitive bool
	matches       []int // start positions of matches
	currentMatch  int
}

// NewSearch creates a search over the given content.
func NewSearch(content string) *Search {
	return &Search{content: content, caseSensitive: false}
}

// SetQuery sets the search query and finds all matches.
func (s *Search) SetQuery(query string, caseSensitive bool) {
	s.query = query
	s.caseSensitive = caseSensitive
	s.matches = nil
	s.currentMatch = 0

	if query == "" {
		return
	}

	searchContent := s.content
	if !caseSensitive {
		searchContent = strings.ToLower(searchContent)
		queryLower := strings.ToLower(query)
		idx := 0
		for {
			pos := strings.Index(searchContent[idx:], queryLower)
			if pos < 0 {
				break
			}
			s.matches = append(s.matches, idx+pos)
			idx += pos + len(query)
		}
	} else {
		idx := 0
		for {
			pos := strings.Index(searchContent[idx:], query)
			if pos < 0 {
				break
			}
			s.matches = append(s.matches, idx+pos)
			idx += pos + len(query)
		}
	}

	if len(s.matches) > 0 {
		s.currentMatch = 0
	}
}

// NextMatch advances to the next match.
func (s *Search) NextMatch() bool {
	if len(s.matches) == 0 || s.query == "" {
		return false
	}
	s.currentMatch++
	if s.currentMatch >= len(s.matches) {
		s.currentMatch = 0 // wrap around
	}
	return true
}

// PrevMatch goes to the previous match.
func (s *Search) PrevMatch() bool {
	if len(s.matches) == 0 || s.query == "" {
		return false
	}
	s.currentMatch--
	if s.currentMatch < 0 {
		s.currentMatch = len(s.matches) - 1 // wrap around
	}
	return true
}

// RenderWithHighlights renders content with highlighted matches.
func (s *Search) RenderWithHighlights() string {
	if s.query == "" || len(s.matches) == 0 {
		return s.content
	}

	content := s.content
	var sb strings.Builder

	lastEnd := 0
	for i, matchStart := range s.matches {
		if i != s.currentMatch {
			continue
		}

		matchEnd := matchStart + len(s.query)

		sb.WriteString(content[lastEnd:matchStart])
		sb.WriteString(">>")
		sb.WriteString(content[matchStart:matchEnd])
		sb.WriteString("<<")
		lastEnd = matchEnd
		break // Only highlight current match
	}

	if lastEnd < len(content) {
		sb.WriteString(content[lastEnd:])
	}

	sb.WriteString(fmt.Sprintf("\n\n[%d/%d matches]", s.currentMatch+1, len(s.matches)))
	return sb.String()
}

// MatchCount returns the number of matches found.
func (s *Search) MatchCount() int {
	return len(s.matches)
}
