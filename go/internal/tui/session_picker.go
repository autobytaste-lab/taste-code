// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// SessionPicker: interactive list view for selecting/creating sessions from the TUI, supporting key-based selection, filtering by session ID/metadata, and new-session creation.
package tui

import (
	"fmt"
	"strings"
)

// ── Session picker (port of session_picker.rs) ────────────────────────────────

// SessionEntry represents a session entry shown in the picker.
type SessionEntry struct {
	ID           string
	Title        string
	LastUpdated  string // Human-readable relative time, e.g. "2h ago"
	MessageCount int
}

// PickerResult is the result of the picker interaction.
type PickerResult int

const (
	PickerCancelled PickerResult = iota
	PickerSelected
)

// SessionPicker renders an interactive session selection list.
type SessionPicker struct {
	sessions []SessionEntry
	cursor   int
	filter   string
	page     int // current page number
	pageSize int
}

// NewSessionPicker creates a new session picker.
func NewSessionPicker(items []SessionEntry) *SessionPicker {
	return &SessionPicker{
		sessions: items,
		pageSize: 10,
	}
}

// FilterSessions filters sessions by title or ID (case-insensitive).
func FilterSessions(sessions []SessionEntry, filter string) []SessionEntry {
	if filter == "" {
		return sessions
	}
	lower := strings.ToLower(filter)
	var result []SessionEntry
	for _, s := range sessions {
		if strings.Contains(strings.ToLower(s.Title), lower) ||
			strings.Contains(strings.ToLower(s.ID), lower) {
			result = append(result, s)
		}
	}
	return result
}

// TruncateStr truncates a string to max characters, appending '…' if truncated.
func TruncateStr(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	result := string(runes[:maxLen-1])
	result += "…"
	return result
}

// SetFilter sets the text filter and resets cursor.
func (sp *SessionPicker) SetFilter(f string) {
	sp.filter = f
	sp.cursor = 0
	sp.page = 0
}

// VisibleSessions returns the sessions visible after filtering.
func (sp *SessionPicker) VisibleSessions() []SessionEntry {
	return FilterSessions(sp.sessions, sp.filter)
}

// Render renders the current page of sessions with selection indicator.
func (sp *SessionPicker) Render() string {
	visible := sp.VisibleSessions()
	if len(visible) == 0 {
		return "No sessions available."
	}

	start := sp.page * sp.pageSize
	end := start + sp.pageSize
	if end > len(visible) {
		end = len(visible)
	}

	var sb strings.Builder
	sb.WriteString("=== Sessions ===\n\n")

	for i := start; i < end; i++ {
		item := visible[i]
		prefix := "  "
		if i == sp.cursor {
			prefix = "▸ " // Selection arrow
		}

		idShort := item.ID
		if len(item.ID) > 8 {
			idShort = item.ID[:8]
		}

		sb.WriteString(fmt.Sprintf("%s%s  \"%s\"  %d msgs  %s\n",
			prefix, idShort, item.Title, item.MessageCount, item.LastUpdated))
	}

	if sp.filter != "" {
		sb.WriteString(fmt.Sprintf("\nFilter: %s_\n", sp.filter))
	}

	totalPages := (len(visible) + sp.pageSize - 1) / sp.pageSize
	if totalPages > 1 {
		sb.WriteString(fmt.Sprintf("[Page %d/%d] — Use ↑/↓ to navigate, Enter to select",
			sp.page+1, totalPages))
	} else {
		sb.WriteString("[Use ↑/↓ to navigate, Enter to select]")
	}

	return sb.String()
}

// MoveUp moves the cursor up.
func (sp *SessionPicker) MoveUp() bool {
	if sp.cursor <= 0 {
		return false
	}
	sp.cursor--
	if sp.cursor < sp.page*sp.pageSize {
		sp.page--
	}
	return true
}

// MoveDown moves the cursor down.
func (sp *SessionPicker) MoveDown() bool {
	visible := sp.VisibleSessions()
	if sp.cursor >= len(visible)-1 {
		return false
	}
	sp.cursor++
	maxPage := (len(visible)+sp.pageSize-1)/sp.pageSize - 1
	if sp.page < maxPage && sp.cursor >= (sp.page+1)*sp.pageSize {
		sp.page++
	}
	return true
}

// Selected returns the currently selected session.
func (sp *SessionPicker) Selected() (*SessionEntry, bool) {
	visible := sp.VisibleSessions()
	if len(visible) == 0 || sp.cursor < 0 || sp.cursor >= len(visible) {
		return nil, false
	}
	return &visible[sp.cursor], true
}

// ── Gradient header ──────────────────────────────────────────────────────────

// GradientHeader renders a styled header with gradient-like formatting.
type GradientHeader struct {
	title    string
	subtitle string
	width    int
}

// NewGradientHeader creates a new gradient header.
func NewGradientHeader(title, subtitle string, width int) *GradientHeader {
	if width <= 0 {
		width = 60
	}
	return &GradientHeader{
		title:    title,
		subtitle: subtitle,
		width:    width,
	}
}

// Render renders the header with decorative borders.
func (gh *GradientHeader) Render() string {
	var sb strings.Builder

	// Top border
	sb.WriteString(strings.Repeat("─", gh.width))

	// Title line — center it
	titleLine := fmt.Sprintf(" %s ", gh.title)
	padding := (gh.width - len(titleLine)) / 2
	if padding > 0 {
		sb.WriteString("\n")
		for i := 0; i < padding; i++ {
			sb.WriteString(" ")
		}
		sb.WriteString(titleLine)
	}

	// Subtitle line (optional)
	if gh.subtitle != "" {
		subLine := fmt.Sprintf(" %s ", gh.subtitle)
		sb.WriteString("\n")
		padding = (gh.width - len(subLine)) / 2
		if padding > 0 {
			for i := 0; i < padding; i++ {
				sb.WriteString(" ")
			}
		}
		sb.WriteString(subLine)
	}

	// Bottom border
	sb.WriteString("\n")
	sb.WriteString(strings.Repeat("─", gh.width))

	return sb.String()
}
