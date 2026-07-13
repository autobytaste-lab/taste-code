// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Layout constants and responsive width calculations for the REPL frame including padding, max line widths, context window bar dimensions, and theme-aware spacing.
package tui

import (
	"fmt"
	"strings"
)

// ── Component state ──────────────────────────────────────────────────────────

// ComponentStateImpl tracks dirty state and render sizes for a layout section.
type ComponentStateImpl struct {
	Dirty    bool
	LastCols *int
	LastRows *int
}

// NewComponentStateImpl creates a new component state (starts dirty).
func NewComponentStateImpl() *ComponentStateImpl {
	return &ComponentStateImpl{Dirty: true}
}

// IsDirty returns true if this component needs redrawing.
func (c *ComponentStateImpl) IsDirty() bool {
	return c.Dirty
}

// MarkClean marks the component as clean.
func (c *ComponentStateImpl) MarkClean() {
	c.Dirty = false
}

// MarkDirty marks the component as dirty.
func (c *ComponentStateImpl) MarkDirty() {
	c.Dirty = true
}

// LastRenderSize returns the last terminal size this component was rendered at.
func (c *ComponentStateImpl) LastRenderSize() (cols, rows int, ok bool) {
	if c.LastCols == nil || c.LastRows == nil {
		return 0, 0, false
	}
	return *c.LastCols, *c.LastRows, true
}

// SetLastRenderSize updates the cached render size.
func (c *ComponentStateImpl) SetLastRenderSize(cols, rows int) {
	c.LastCols = &cols
	c.LastRows = &rows
}

// ComponentRegistry tracks dirty flags and render sizes for all layout sections.
type ComponentRegistry struct {
	States map[string]*ComponentStateImpl
}

// NewComponentRegistry creates a new component registry.
func NewComponentRegistry() *ComponentRegistry {
	return &ComponentRegistry{States: make(map[string]*ComponentStateImpl)}
}

// Get gets a mutable reference to a component's state by name.
func (r *ComponentRegistry) Get(name string) *ComponentStateImpl {
	if _, ok := r.States[name]; !ok {
		r.States[name] = NewComponentStateImpl()
	}
	return r.States[name]
}

// MarkAllDirty marks all components as dirty.
func (r *ComponentRegistry) MarkAllDirty() {
	for _, state := range r.States {
		state.MarkDirty()
	}
}

// HasDirty returns true if any component is dirty.
func (r *ComponentRegistry) HasDirty() bool {
	for _, state := range r.States {
		if state.IsDirty() {
			return true
		}
	}
	return false
}

// ── Header ───────────────────────────────────────────────────────────────────

// HeaderInfo holds information displayed in the header section.
type HeaderInfo struct {
	Model          string
	PermissionMode string
	Branch         *string
	Workspace      string
	Directory      string
	SessionID      string
	AutoSavePath   string
	Theme          string
}

// DefaultHeaderInfo returns a zero-value HeaderInfo.
func DefaultHeaderInfo() HeaderInfo {
	return HeaderInfo{
		Model:          "unknown",
		PermissionMode: "danger-full-access",
		Workspace:      "unknown",
		Directory:      ".",
		SessionID:      "",
		AutoSavePath:   ".tastecode/sessions/<session-id>.jsonl",
		Theme:          "dark",
	}
}

// ComputedHeight computes the actual number of lines this header will render.
func (h *HeaderInfo) ComputedHeight() int {
	branchDisplay := "unknown"
	if h.Branch != nil && *h.Branch != "" {
		branchDisplay = *h.Branch
	}

	leftItems := [][]string{
		{"Permission", h.PermissionMode},
		{"Branch", branchDisplay},
		{"Workspace", h.Workspace},
	}
	rightItems := [][]string{
		{"Directory", h.Directory},
		{"Session", h.SessionID},
		{"Auto-save", h.AutoSavePath},
		{"Theme", h.Theme},
	}

	cols := 80
	width := cols - 2
	halfCols := (width - 4) / 2

	maxLeftLabel := 0
	for _, item := range leftItems {
		l := len([]rune(item[0]))
		if l > maxLeftLabel {
			maxLeftLabel = l
		}
	}

	totalLeftWidth := 0
	for _, item := range leftItems {
		totalLeftWidth += maxLeftLabel + 2 + len([]rune(item[1]))
	}
	avgLeftWidth := totalLeftWidth / len(leftItems)

	isSingleColumn := avgLeftWidth > halfCols && len(rightItems) > 0

	if isSingleColumn {
		return 1 + 1 + 1 + len(leftItems) + len(rightItems) + 1
	}
	// Two-column layout
	maxRows := len(leftItems)
	if len(rightItems) > maxRows {
		maxRows = len(rightItems)
	}
	return 1 + 1 + 1 + maxRows + 1
}

// Render produces the header as a multi-line banner with borders (plain-text, ANSI-colored).
func (h *HeaderInfo) Render() string {
	cols := 80
	width := cols - 2

	var out strings.Builder

	// Top border
	out.WriteString("\x1b[90m╭")
	out.WriteString(strings.Repeat("━", width))
	out.WriteString("╮\n\x1b[0m")

	// Title line — centered with emoji branding
	title := " TasteCode 🦞"
	padding := width - len([]rune(title))
	if padding < 0 {
		padding = 0
	}
	out.WriteString("\x1b[31m│ ")
	out.WriteString(title)
	out.WriteString(strings.Repeat(" ", padding))
	out.WriteString("\x1b[0m\n")

	// Separator
	out.WriteString("\x1b[90m│")
	out.WriteString(strings.Repeat("─", width))
	out.WriteString("│\n\x1b[0m")

	// Info rows
	branchDisplay := "unknown"
	if h.Branch != nil && *h.Branch != "" {
		branchDisplay = *h.Branch
	}

	leftItems := [][]string{
		{"Permission", h.PermissionMode},
		{"Branch", branchDisplay},
		{"Workspace", h.Workspace},
	}
	rightItems := [][]string{
		{"Directory", h.Directory},
		{"Session", h.SessionID},
		{"Auto-save", h.AutoSavePath},
		{"Theme", h.Theme},
	}

	maxLeftLabel := 0
	for _, item := range leftItems {
		l := len([]rune(item[0]))
		if l > maxLeftLabel {
			maxLeftLabel = l
		}
	}
	maxRightLabel := 0
	for _, item := range rightItems {
		l := len([]rune(item[0]))
		if l > maxRightLabel {
			maxRightLabel = l
		}
	}

	leftColWidths := make([]int, len(leftItems))
	for i, item := range leftItems {
		leftColWidths[i] = maxLeftLabel + 2 + len([]rune(item[1]))
	}
	rightColWidths := make([]int, len(rightItems))
	for i, item := range rightItems {
		rightColWidths[i] = maxRightLabel + 2 + len([]rune(item[1]))
	}

	avgLeftWidth := 0
	for _, w := range leftColWidths {
		avgLeftWidth += w
	}
	avgLeftWidth = avgLeftWidth / len(leftColWidths)
	halfCols := (width - 4) / 2

	if avgLeftWidth > halfCols && len(rightItems) > 0 {
		// Single column layout
		for i, item := range leftItems {
			out.WriteString(h.renderHeaderRow(item[0], item[1], width))
			if i < len(leftItems)-1 {
				out.WriteString("\n")
			}
		}
		for i, item := range rightItems {
			if i > 0 {
				out.WriteString("\n")
			}
			out.WriteString(h.renderHeaderRow(item[0], item[1], width))
		}
	} else {
		// Two-column layout
		maxRows := len(leftItems)
		if len(rightItems) > maxRows {
			maxRows = len(rightItems)
		}
		for i := 0; i < maxRows; i++ {
			out.WriteString("\x1b[90m│ \x1b[0m")
			if i < len(leftItems) {
				out.WriteString(h.renderHeaderCol(leftItems[i][0], leftItems[i][1], leftColWidths[i], true))
			} else {
				out.WriteString(strings.Repeat(" ", leftColWidths[0]))
			}
			out.WriteString("  ")
			if i < len(rightItems) {
				out.WriteString(h.renderHeaderCol(rightItems[i][0], rightItems[i][1], rightColWidths[i], false))
			} else {
				out.WriteString(strings.Repeat(" ", rightColWidths[0]))
			}
			out.WriteString("\x1b[90m │\x1b[0m\n")
		}
	}

	// Bottom border
	out.WriteString("\x1b[90m╰")
	out.WriteString(strings.Repeat("━", width))
	out.WriteString("╯\n\x1b[0m")

	return out.String()
}

// HeaderInfo.renderHeaderRow implements the render header row operation for the HeaderInfo receiver.
func (h *HeaderInfo) renderHeaderRow(label, value string, maxWidth int) string {
	line := fmt.Sprintf("  %s  %s", label, value)
	display := line
	if len([]rune(line)) > maxWidth-4 {
		take := maxWidth - 7
		if take < 0 {
			take = 0
		}
		runes := []rune(line)
		display = string(runes[:take]) + "…"
	}
	return fmt.Sprintf("\x1b[90m│ \x1b[0m\x1b[37m%s\x1b[0m\x1b[90m │\x1b[0m\n", display)
}

// HeaderInfo.renderHeaderCol implements the render header col operation for the HeaderInfo receiver.
func (h *HeaderInfo) renderHeaderCol(label, value string, colWidth int, isLeft bool) string {
	paddedLabel := fmt.Sprintf("%-*s", colWidth-len([]rune(value)), label)
	if isLeft {
		return fmt.Sprintf("\x1b[90m%s\x1b[0m\x1b[36m%s\x1b[0m", paddedLabel, value)
	}
	return fmt.Sprintf("\x1b[90m%s\x1b[0m\x1b[33m%s\x1b[0m", paddedLabel, value)
}

// ── Body (scrollable task area) ──────────────────────────────────────────────

// BodyState holds state for the scrollable body area.
type BodyState struct {
	Lines          []string
	ViewportHeight int
	ScrollOffset   int
	IsScrolledUp   bool
}

// NewBodyState creates a new body state.
func NewBodyState() *BodyState {
	return &BodyState{
		Lines:          make([]string, 0),
		ViewportHeight: 20,
	}
}

// PushLine adds a line to the body content.
func (b *BodyState) PushLine(line string) {
	b.Lines = append(b.Lines, line)
}

// Clear clears all body content.
func (b *BodyState) Clear() {
	b.Lines = make([]string, 0)
	b.ScrollOffset = 0
	b.IsScrolledUp = false
}

// MarkScrolledUp marks that the user has scrolled up.
func (b *BodyState) MarkScrolledUp(linesAbove int) {
	b.IsScrolledUp = true
	if linesAbove > 0 && linesAbove > b.ScrollOffset {
		b.ScrollOffset = linesAbove
	}
}

// MarkAtBottom marks that the user has scrolled back to bottom.
func (b *BodyState) MarkAtBottom() {
	b.IsScrolledUp = false
	b.ScrollOffset = 0
}

// Render produces the visible portion of the body inside a bordered box.
func (b *BodyState) Render() string {
	cols := 80
	width := cols - 2

	estimatedHeaderLines := 12
	footerLines := 3
	rows := 24
	availableHeight := rows - estimatedHeaderLines - footerLines
	if availableHeight <= 0 {
		return ""
	}

	bodyHeight := availableHeight
	b.ViewportHeight = bodyHeight

	var out strings.Builder

	// Top border
	out.WriteString("\x1b[90m╭")
	out.WriteString(strings.Repeat("─", width))
	out.WriteString("╮\n\x1b[0m")

	// Determine visible range
	totalLines := len(b.Lines)
	endLine := 0
	if totalLines > 0 {
		endLine = totalLines - b.ScrollOffset
		if endLine < 0 {
			endLine = 0
		}
	}
	startLine := 0
	if totalLines > 0 {
		startLine = endLine - bodyHeight
		if startLine < 0 {
			startLine = 0
		}
	}

	// Render scroll-back indicator when user has scrolled up
	if b.IsScrolledUp && startLine > 0 {
		linesAbove := totalLines - endLine
		if linesAbove < 0 {
			linesAbove = 0
		}
		indicator := fmt.Sprintf(" ▲ %d line%s above", linesAbove, plural(linesAbove))
		out.WriteString("\x1b[90m│ \x1b[0m\x1b[33m")
		out.WriteString(indicator)
		out.WriteString("\x1b[0m")
		used := 2 + len([]rune(indicator))
		padding := width - used
		if padding < 0 {
			padding = 0
		}
		out.WriteString(strings.Repeat(" ", padding))
		out.WriteString("\x1b[90m │\x1b[0m\n")
	}

	// Render visible lines with line numbers
	for i := startLine; i < endLine; i++ {
		out.WriteString("\x1b[90m│ \x1b[0m")
		lineNum := fmt.Sprintf("%4d", i+1)
		out.WriteString("\x1b[90m")
		out.WriteString(lineNum)
		out.WriteString(" │\x1b[0m")

		content := b.Lines[i]
		maxContentWidth := width - 10
		contentLen := len([]rune(content))
		if contentLen > maxContentWidth {
			runes := []rune(content)
			truncated := string(runes[:maxContentWidth])
			out.WriteString(truncated)
			out.WriteString("\x1b[90m…\x1b[0m")
			out.WriteString(fmt.Sprintf("\x1b[33m (+%d)\x1b[0m", contentLen-maxContentWidth))
		} else {
			out.WriteString("\x1b[37m")
			out.WriteString(content)
			out.WriteString("\x1b[0m")
		}

		used := 10 + contentLen
		if contentLen > maxContentWidth {
			used = 10 + maxContentWidth
		}
		padding := width - used
		if padding < 0 {
			padding = 0
		}
		out.WriteString(strings.Repeat(" ", padding))
		out.WriteString("\x1b[90m │\x1b[0m\n")
	}

	// Fill remaining body lines with empty rows
	renderedCount := endLine - startLine
	if renderedCount < 0 {
		renderedCount = 0
	}
	for range bodyHeight - renderedCount {
		out.WriteString("\x1b[90m│")
		out.WriteString(strings.Repeat(" ", width))
		out.WriteString(" │\x1b[0m\n")
	}

	// Bottom border
	out.WriteString("\x1b[90m╰")
	out.WriteString(strings.Repeat("─", width))
	out.WriteString("╯\n\x1b[0m")

	return out.String()
}

// plural implements the plural operation.
func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// ── Footer ───────────────────────────────────────────────────────────────────

// FooterInfo holds status information displayed in the footer section.
type FooterInfo struct {
	InputTokens  uint32
	OutputTokens uint32
	TokenBudget  *uint32
	CostUSD      float64
	SessionID    string
	GitBranch    *string
	Warning      *string
}

// DefaultFooterInfo returns a zero-value FooterInfo.
func DefaultFooterInfo() FooterInfo {
	return FooterInfo{}
}

// TotalTokens returns the sum of input and output tokens.
func (f *FooterInfo) TotalTokens() uint32 {
	return f.InputTokens + f.OutputTokens
}

// ComputedHeight computes the actual number of lines this footer will render.
func (f *FooterInfo) ComputedHeight() int {
	height := 4 // base: borders + progress + info
	if f.Warning != nil && *f.Warning != "" {
		height++
	}
	return height
}

// Render produces the footer with context window progress bar, cost, session info.
func (f *FooterInfo) Render() string {
	cols := 80
	width := cols - 2

	var out strings.Builder

	// Top border
	out.WriteString("\x1b[90m╭")
	out.WriteString(strings.Repeat("─", width))
	out.WriteString("╮\n\x1b[0m")

	// Context window progress bar
	out.WriteString(f.renderProgressBarInline(width))

	// Info line
	infoLine := f.composeInfoLine(width)
	out.WriteString("\x1b[90m│ \x1b[0m\x1b[37m")
	out.WriteString(infoLine)
	out.WriteString("\x1b[0m\x1b[90m │\x1b[0m\n")

	// Warning/error line if present
	if f.Warning != nil && *f.Warning != "" {
		out.WriteString("\x1b[90m│ \x1b[0m\x1b[31m")
		warning := *f.Warning
		warningLen := len([]rune(warning))
		maxWarningWidth := width - 4
		if warningLen > maxWarningWidth {
			take := width - 7
			if take < 0 {
				take = 0
			}
			runes := []rune(warning)
			out.WriteString(string(runes[:take]))
			out.WriteString("\x1b[0m\x1b[33m")
			out.WriteString(fmt.Sprintf("… (+%d)", warningLen-maxWarningWidth))
		} else {
			out.WriteString(warning)
		}
		out.WriteString("\x1b[0m\x1b[90m │\x1b[0m\n")
	}

	// Bottom border
	out.WriteString("\x1b[90m╰")
	out.WriteString(strings.Repeat("─", width))
	out.WriteString("╯\n\x1b[0m")

	return out.String()
}

// FooterInfo.renderProgressBarInline implements the render progress bar inline operation for
// the FooterInfo receiver.
func (f *FooterInfo) renderProgressBarInline(width int) string {
	if f.TokenBudget == nil {
		return ""
	}

	barWidth := width - 20
	if barWidth > 40 {
		barWidth = 40
	}
	if barWidth <= 0 {
		return ""
	}

	budget := *f.TokenBudget
	if budget == 0 {
		return ""
	}
	total := f.TotalTokens()
	displayTotal, overBudget := clampContextWindowUsed(total, budget)
	ratio := float64(displayTotal) / float64(budget)
	filled := int(ratio * float64(barWidth))
	empty := barWidth - filled
	if empty < 0 {
		empty = 0
	}

	barColor := "\x1b[32m" // Green default
	if ratio >= 0.8 {
		barColor = "\x1b[31m" // Red
	} else if ratio >= 0.5 {
		barColor = "\x1b[33m" // Yellow
	}

	var out strings.Builder
	out.WriteString("\x1b[90m│ \x1b[0m\x1b[90mContext: \x1b[0m")
	out.WriteString(barColor)
	out.WriteString(strings.Repeat("█", filled))
	out.WriteString("\x1b[0m\x1b[90m")
	out.WriteString(strings.Repeat("░", empty))
	out.WriteString("\x1b[0m\x1b[37m ")
	out.WriteString(formatNumber(displayTotal))
	if overBudget {
		out.WriteString("+")
	}
	out.WriteString("/")
	out.WriteString(formatBudget(budget))
	out.WriteString("\x1b[0m\x1b[90m │\x1b[0m\n")

	return out.String()
}

// FooterInfo.composeInfoLine implements the compose info line operation for the FooterInfo receiver.
func (f *FooterInfo) composeInfoLine(maxWidth int) string {
	total := f.TotalTokens()
	costStr := formatUSDShort(f.CostUSD)

	sessionDisplay := "—"
	if strings.TrimSpace(f.SessionID) != "" {
		sessionDisplay = f.SessionID
		if len([]rune(f.SessionID)) > 12 {
			runes := []rune(f.SessionID)
			sessionDisplay = string(runes[:8]) + "…"
		}
	}

	parts := []string{
		fmt.Sprintf("tokens:%d", total),
		fmt.Sprintf("cost:%s", costStr),
		fmt.Sprintf("session:%s", sessionDisplay),
	}
	if f.GitBranch != nil && *f.GitBranch != "" {
		parts = append(parts, fmt.Sprintf("branch:%s", *f.GitBranch))
	}

	line := strings.Join(parts, "  ")
	// Truncate from the right if needed, but always keep at least tokens and cost
	for len([]rune(line)) > maxWidth-4 && len(parts) > 2 {
		parts = parts[:len(parts)-1]
		line = strings.Join(parts, "  ")
	}

	return line
}

// ── Helpers ──────────────────────────────────────────────────────────────────

// formatNumber formats a number with commas (e.g., 1,234).
func formatNumber(n uint32) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out.WriteRune(',')
		}
		out.WriteRune(c)
	}
	return out.String()
}

// formatBudget formats a budget number with shorthand (e.g., 200k, 1M).
func formatBudget(n uint32) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%dM", n/1_000_000)
	}
	if n >= 1_000 {
		return fmt.Sprintf("%dk", n/1_000)
	}
	return fmt.Sprintf("%d", n)
}

// maxInt returns the maximum of two ints.
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// minInt returns the minimum of two ints.
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
