package tui

import (
	"fmt"
	"strings"
)

// SessionPicker renders an interactive session selection list.
type SessionPicker struct {
	sessions []SessionItem
	cursor   int
	page     int // current page number
	pageSize int
}

// SessionItem represents a selectable session entry.
type SessionItem struct {
	ID        string
	Name      string
	MessageCount int
	CreatedAt string
	IsActive  bool
}

// NewSessionPicker creates a new session picker.
func NewSessionPicker(items []SessionItem) *SessionPicker {
	return &SessionPicker{
		sessions: items,
		pageSize: 10,
	}
}

// Render renders the current page of sessions with selection indicator.
func (sp *SessionPicker) Render() string {
	if len(sp.sessions) == 0 {
		return "No sessions available."
	}

	start := sp.page * sp.pageSize
	end := start + sp.pageSize
	if end > len(sp.sessions) {
		end = len(sp.sessions)
	}

	var sb strings.Builder
	sb.WriteString("=== Sessions ===\n\n")

	for i := start; i < end; i++ {
		item := sp.sessions[i]
		prefix := "  "
		if i == sp.cursor {
			prefix = "▸ " // Selection arrow
		}

		activeMarker := ""
		if item.IsActive {
			activeMarker = " *"
		}

		sb.WriteString(fmt.Sprintf("%s[%d] %s%s (%d messages)\n",
			prefix, i+1, item.Name, activeMarker, item.MessageCount))
	}

	totalPages := (len(sp.sessions) + sp.pageSize - 1) / sp.pageSize
	if totalPages > 1 {
		sb.WriteString(fmt.Sprintf("\n[Page %d/%d] — Use ↑/↓ to navigate, Enter to select",
			sp.page+1, totalPages))
	} else {
		sb.WriteString("\n[Use ↑/↓ to navigate, Enter to select]")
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
	if sp.cursor >= len(sp.sessions)-1 {
		return false
	}
	sp.cursor++
	maxPage := (len(sp.sessions) + sp.pageSize - 1) / sp.pageSize - 1
	if sp.page < maxPage && sp.cursor >= (sp.page+1)*sp.pageSize {
		sp.page++
	}
	return true
}

// Selected returns the currently selected session.
func (sp *SessionPicker) Selected() (*SessionItem, bool) {
	if len(sp.sessions) == 0 || sp.cursor < 0 || sp.cursor >= len(sp.sessions) {
		return nil, false
	}
	return &sp.sessions[sp.cursor], true
}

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
