package tui

import (
	"fmt"
	"strings"
)

// ComponentState tracks dirty state for a layout component.
type ComponentState struct {
	dirty         bool
	lastCols      int
	lastRows      int
}

func NewComponentState() *ComponentState {
	return &ComponentState{dirty: true}
}

func (s *ComponentState) IsDirty() bool          { return s.dirty }
func (s *ComponentState) MarkClean()             { s.dirty = false }
func (s *ComponentState) MarkDirty()             { s.dirty = true }
func (s *ComponentState) LastRenderSize() (int, int) {
	return s.lastCols, s.lastRows
}
func (s *ComponentState) SetLastRenderSize(cols, rows int) {
	s.lastCols, s.lastRows = cols, rows
}

// ComponentRegistry tracks dirty flags for all layout sections.
type ComponentRegistry struct {
	states map[string]*ComponentState
}

func NewComponentRegistry() *ComponentRegistry {
	return &ComponentRegistry{states: make(map[string]*ComponentState)}
}

func (r *ComponentRegistry) Get(name string) *ComponentState {
	if _, ok := r.states[name]; !ok {
		r.states[name] = NewComponentState()
	}
	return r.states[name]
}

func (r *ComponentRegistry) MarkAllDirty() {
	for _, s := range r.states {
		s.MarkDirty()
	}
}

func (r *ComponentRegistry) HasDirty() bool {
	for _, s := range r.states {
		if s.IsDirty() {
			return true
		}
	}
	return false
}

// HeaderInfo contains data displayed in the header section.
type HeaderInfo struct {
	Model         string
	PermissionMode string
	Branch        *string
	Workspace     string
	Directory     string
	SessionID     string
	AutoSavePath  string
	Theme         string
}

func DefaultHeaderInfo() HeaderInfo {
	return HeaderInfo{
		Model:          "unknown",
		PermissionMode: "danger-full-access",
		Workspace:      "unknown",
		Directory:      ".",
		Theme:          "dark",
		AutoSavePath:   ".tastecode/sessions/<session-id>.jsonl",
	}
}

// ComputedHeight returns the number of lines this header will render.
func (h *HeaderInfo) ComputedHeight() int {
	leftItems := []struct{ label, value string }{
		{"Model", h.Model},
		{"Permission", h.PermissionMode},
		{"Branch", branchDisplay(h.Branch)},
		{"Workspace", h.Workspace},
	}
	rightItems := []struct{ label, value string }{
		{"Directory", h.Directory},
		{"Session", h.SessionID},
		{"Auto-save", h.AutoSavePath},
		{"Theme", h.Theme},
	}

	// Estimate: top border + title + separator + rows + bottom border
	return 1 + 1 + 1 + len(leftItems) + len(rightItems) + 1
}

func branchDisplay(b *string) string {
	if b == nil || *b == "" {
		return "unknown"
	}
	return *b
}

// Render renders the header as a bordered banner.
func (h *HeaderInfo) Render(cols int) string {
	width := cols - 2 // margin on each side
	var sb strings.Builder

	// Top border
	sb.WriteString(fmt.Sprintf("\x1b[90m╭%s╮\n", strings.Repeat("━", width)))

	// Title line
	title := " TasteCode 🦞"
	padding := max(0, width-len(title))
	sb.WriteString(fmt.Sprintf("\x1b[31m│ %s%s\x1b[0m\n", title, strings.Repeat(" ", padding)))

	// Separator
	sb.WriteString(fmt.Sprintf("\x1b[90m│%s│\n", strings.Repeat("─", width)))

	leftItems := []struct{ label, value string }{
		{"Model", h.Model},
		{"Permission", h.PermissionMode},
		{"Branch", branchDisplay(h.Branch)},
		{"Workspace", h.Workspace},
	}
	rightItems := []struct{ label, value string }{
		{"Directory", h.Directory},
		{"Session", h.SessionID},
		{"Auto-save", h.AutoSavePath},
		{"Theme", h.Theme},
	}

	maxLeftLabel := 0
	for _, item := range leftItems {
		if len(item.label) > maxLeftLabel {
			maxLeftLabel = len(item.label)
		}
	}
	maxRightLabel := 0
	for _, item := range rightItems {
		if len(item.label) > maxRightLabel {
			maxRightLabel = len(item.label)
		}
	}

	leftColWidths := make([]int, len(leftItems))
	for i, item := range leftItems {
		leftColWidths[i] = maxLeftLabel + 2 + len(item.value)
	}
	rightColWidths := make([]int, len(rightItems))
	for i, item := range rightItems {
		rightColWidths[i] = maxRightLabel + 2 + len(item.value)
	}

	halfCols := (width - 4) / 2
	avgLeftWidth := 0
	if len(leftColWidths) > 0 {
		sum := 0
		for _, w := range leftColWidths {
			sum += w
		}
		avgLeftWidth = sum / len(leftColWidths)
	}

	isSingleColumn := avgLeftWidth > halfCols && len(rightItems) > 0

	if isSingleColumn {
		// Single column layout
		for i, item := range leftItems {
			sb.WriteString(h.renderHeaderRow(item.label, item.value, leftColWidths[i], width))
			if i < len(leftItems)-1 {
				sb.WriteString("\n")
			}
		}
		for _, item := range rightItems {
			sb.WriteString("\n")
			sb.WriteString(h.renderHeaderRow(item.label, item.value, 0, width))
		}
	} else {
		// Two-column layout
		maxRows := len(leftItems)
		if len(rightItems) > maxRows {
			maxRows = len(rightItems)
		}
		for i := 0; i < maxRows; i++ {
			sb.WriteString(fmt.Sprintf("\x1b[90m│ \x1b[0m"))

			if i < len(leftItems) {
				h.renderHeaderCol(&sb, leftItems[i].label, leftItems[i].value, leftColWidths[i], true)
			} else if len(leftColWidths) > 0 {
				sb.WriteString(strings.Repeat(" ", leftColWidths[0]))
			}

			sb.WriteString("  ") // gutter

			if i < len(rightItems) {
				h.renderHeaderCol(&sb, rightItems[i].label, rightItems[i].value, rightColWidths[i], false)
			} else if len(rightColWidths) > 0 {
				sb.WriteString(strings.Repeat(" ", rightColWidths[0]))
			}

			sb.WriteString(fmt.Sprintf("\x1b[90m │\x1b[0m\n"))
		}
	}

	// Bottom border
	sb.WriteString(fmt.Sprintf("\x1b[90m╰%s╯\n", strings.Repeat("━", width)))

	return sb.String()
}

func (h *HeaderInfo) renderHeaderRow(label, value string, _ int, maxWidth int) string {
	line := fmt.Sprintf("  %s  %s", label, value)
	if len(line) > maxWidth-4 {
		truncated := line[:max(max(0, maxWidth-7), 0)]
		return fmt.Sprintf("\x1b[90m│ \x1b[0m\x1b[37m%s…\x1b[0m\x1b[90m │\x1b[0m\n", truncated)
	}
	return fmt.Sprintf("\x1b[90m│ \x1b[0m\x1b[37m%s\x1b[0m\x1b[90m │\x1b[0m\n", line)
}

func (h *HeaderInfo) renderHeaderCol(sb *strings.Builder, label, value string, colWidth int, isLeft bool) {
	paddedLabel := fmt.Sprintf("%-*s", max(0, colWidth-len(value)), label)
	if isLeft {
		sb.WriteString(fmt.Sprintf("\x1b[90m%s\x1b[0m\x1b[36m%s\x1b[0m", paddedLabel, value))
	} else {
		sb.WriteString(fmt.Sprintf("\x1b[90m%s\x1b[0m\x1b[33m%s\x1b[0m", paddedLabel, value))
	}
}

// BodyState tracks the scrollable body area.
type BodyState struct {
	Lines         []string
	ViewHeight    int
	ScrollOffset  int
	IsScrolledUp  bool
}

func NewBodyState() *BodyState {
	return &BodyState{Lines: make([]string, 0), ViewHeight: 20}
}

func (s *BodyState) PushLine(line string) {
	s.Lines = append(s.Lines, line)
}

func (s *BodyState) Clear() {
	s.Lines = s.Lines[:0]
	s.ScrollOffset = 0
	s.IsScrolledUp = false
}

func (s *BodyState) MarkScrolledUp(linesAbove int) {
	s.IsScrolledUp = true
	if linesAbove > 0 && linesAbove > s.ScrollOffset {
		s.ScrollOffset = linesAbove
	}
}

func (s *BodyState) MarkAtBottom() {
	s.IsScrolledUp = false
	s.ScrollOffset = 0
}

// Render renders the visible portion of the body inside a bordered box.
func (s *BodyState) Render(cols, rows int) string {
	width := cols - 2
	estimatedHeaderLines := 12
	footerLines := 3
	availableHeight := max(0, rows-estimatedHeaderLines-footerLines)

	if availableHeight == 0 {
		return ""
	}

	bodyHeight := availableHeight
	s.ViewHeight = bodyHeight

	var sb strings.Builder

	// Top border
	sb.WriteString(fmt.Sprintf("\x1b[90m╭%s╮\n", strings.Repeat("─", width)))

	totalLines := len(s.Lines)
	endLine := 0
	if totalLines > 0 {
		endLine = max(0, totalLines-s.ScrollOffset)
	}
	startLine := 0
	if totalLines > 0 {
		startLine = max(0, endLine-bodyHeight)
	}

	// Scroll-back indicator
	if s.IsScrolledUp && startLine > 0 {
		linesAbove := totalLines - endLine
		indicator := fmt.Sprintf(" ▲ %d line%s above", linesAbove, pluralize(linesAbove))
		sb.WriteString(fmt.Sprintf("\x1b[90m│ \x1b[0m\x1b[33m%s\x1b[0m", indicator))
		padding := max(0, width-2-len(indicator))
		sb.WriteString(strings.Repeat(" ", padding))
		sb.WriteString(fmt.Sprintf("\x1b[90m │\x1b[0m\n"))
	}

	maxContentWidth := max(0, width-10) // line number + borders

	for i := startLine; i < endLine; i++ {
		sb.WriteString(fmt.Sprintf("\x1b[90m│ \x1b[0m"))

		// Line number
		lineNum := fmt.Sprintf("%4d", i+1)
		sb.WriteString(fmt.Sprintf("\x1b[90m%s │\x1b[0m", lineNum))

		content := s.Lines[i]
		if len(content) > maxContentWidth {
			truncated := content[:max(0, maxContentWidth)]
			sb.WriteString(truncated)
			extra := len(content) - maxContentWidth
			sb.WriteString(fmt.Sprintf("\x1b[90m…\x1b[0m\x1b[33m (+%d)\x1b[0m", extra))
		} else {
			sb.WriteString(fmt.Sprintf("\x1b[37m%s\x1b[0m", content))
		}

		used := 10 + maxContentWidth
		if len(content) <= maxContentWidth {
			used = 10 + len(content)
		}
		padding := max(0, width-used)
		sb.WriteString(strings.Repeat(" ", padding))
		sb.WriteString(fmt.Sprintf("\x1b[90m │\x1b[0m\n"))
	}

	// Fill remaining lines
	renderedCount := endLine - startLine
	for i := 0; i < bodyHeight-renderedCount; i++ {
		sb.WriteString(fmt.Sprintf("\x1b[90m│%s│\x1b[0m\n", strings.Repeat(" ", width)))
	}

	// Bottom border
	sb.WriteString(fmt.Sprintf("\x1b[90m╰%s╯\n", strings.Repeat("─", width)))

	return sb.String()
}

// FooterInfo contains data displayed in the footer section.
type FooterInfo struct {
	InputTokens  uint32
	OutputTokens uint32
	TokenBudget  *uint32
	CostUSD      float64
	SessionID    string
	GitBranch    *string
	Warning      *string
}

func DefaultFooterInfo() FooterInfo {
	return FooterInfo{}
}

func (f *FooterInfo) TotalTokens() uint32 {
	return f.InputTokens + f.OutputTokens
}

// ComputedHeight returns the number of lines this footer will render.
func (f *FooterInfo) ComputedHeight() int {
	height := 4 // top border + progress bar + info line + bottom border
	if f.Warning != nil && *f.Warning != "" {
		height++
	}
	return height
}

// Render renders the footer with context window progress bar and info.
func (f *FooterInfo) Render(cols int) string {
	width := cols - 2
	var sb strings.Builder

	// Top border
	sb.WriteString(fmt.Sprintf("\x1b[90m╭%s╮\n", strings.Repeat("─", width)))

	// Progress bar
	if f.TokenBudget != nil && *f.TokenBudget > 0 {
		barWidth := min(40, max(0, width-20))
		budget := *f.TokenBudget
		total := f.TotalTokens()
		ratio := float64(total) / float64(budget)
		if ratio > 1.0 {
			ratio = 1.0
		}
		filled := int(float64(barWidth) * ratio)
		empty := max(0, barWidth-filled)

		barColor := "\x1b[32m" // green
		if ratio >= 0.8 {
			barColor = "\x1b[31m" // red
		} else if ratio >= 0.5 {
			barColor = "\x1b[33m" // yellow
		}

		sb.WriteString(fmt.Sprintf("\x1b[90m│ \x1b[0m\x1b[90mContext: \x1b[0m"))
		sb.WriteString(fmt.Sprintf("%s%s\x1b[0m", barColor, strings.Repeat("█", filled)))
		sb.WriteString(fmt.Sprintf("\x1b[90m%s\x1b[0m", strings.Repeat("░", empty)))
		sb.WriteString(fmt.Sprintf("\x1b[37m %s/%s\x1b[0m", formatNumber(total), formatBudget(budget)))
		sb.WriteString(fmt.Sprintf("\x1b[90m │\x1b[0m\n"))
	} else {
		sb.WriteString(fmt.Sprintf("\x1b[90m│%s│\x1b[0m\n", strings.Repeat(" ", width)))
	}

	// Info line
	infoLine := f.composeInfoLine(width)
	sb.WriteString(fmt.Sprintf("\x1b[90m│ \x1b[0m\x1b[37m%s\x1b[0m\x1b[90m │\x1b[0m\n", infoLine))

	// Warning line
	if f.Warning != nil && *f.Warning != "" {
		warning := *f.Warning
		maxWarnWidth := max(0, width-4)
		displayWarning := warning
		if len(warning) > maxWarnWidth {
			truncated := warning[:max(0, maxWarnWidth-3)]
			extra := len(warning) - maxWarnWidth + 3
			displayWarning = fmt.Sprintf("%s… (+%d)", truncated, extra)
		}
		sb.WriteString(fmt.Sprintf("\x1b[90m│ \x1b[0m\x1b[31m%s\x1b[0m\x1b[90m │\x1b[0m\n", displayWarning))
	}

	// Bottom border
	sb.WriteString(fmt.Sprintf("\x1b[90m╰%s╯\n", strings.Repeat("─", width)))

	return sb.String()
}

func (f *FooterInfo) composeInfoLine(maxWidth int) string {
	total := f.TotalTokens()
	costStr := formatUSD(f.CostUSD)

	sessionDisplay := "—"
	if f.SessionID != "" {
		if len(f.SessionID) > 12 {
			sessionDisplay = f.SessionID[:8] + "…"
		} else {
			sessionDisplay = f.SessionID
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
	for len(line) > maxWidth-4 && len(parts) > 2 {
		parts = parts[:len(parts)-1]
		line = strings.Join(parts, "  ")
	}
	return line
}

// IncrementalMarkdownStream handles incremental streaming of assistant responses.
type IncrementalMarkdownStream struct {
	committed  string
	pending    string
	tailLines  int
	tailSaved  bool
}

func NewIncrementalMarkdownStream() *IncrementalMarkdownStream {
	return &IncrementalMarkdownStream{}
}

// PushText adds text to the stream and returns any committed output.
func (s *IncrementalMarkdownStream) PushText(delta string, renderer MarkdownRenderer) string {
	s.pending += delta

	// Simple markdown rendering: convert basic markdown to ANSI
	rendered := renderer.RenderMarkdown(s.pending)

	// Commit everything up to newline boundaries for stream-safety
	lastNewline := strings.LastIndex(rendered, "\n")
	if lastNewline >= 0 && len(rendered)-lastNewline <= 80 {
		// Flush at newline boundary if tail is short enough
		s.committed += rendered[:lastNewline+1]
		s.pending = rendered[lastNewline+1:]
	} else {
		s.committed += rendered
		s.pending = ""
	}

	return s.committed
}

// Flush returns any remaining pending content.
func (s *IncrementalMarkdownStream) Flush(renderer MarkdownRenderer) string {
	if s.pending != "" {
		rendered := renderer.RenderMarkdown(s.pending)
		s.committed += rendered
		s.pending = ""
	}
	return s.committed
}

// Committed returns the committed portion.
func (s *IncrementalMarkdownStream) Committed() string {
	return s.committed
}

// Pending returns any uncommitted text.
func (s *IncrementalMarkdownStream) Pending() string {
	return s.pending
}

// MarkdownRenderer renders markdown to ANSI terminal output.
type MarkdownRenderer interface {
	RenderMarkdown(text string) string
}

// SimpleMarkdownRenderer provides basic markdown-to-ANSI rendering.
type SimpleMarkdownRenderer struct{}

func (r *SimpleMarkdownRenderer) RenderMarkdown(text string) string {
	var sb strings.Builder
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(r.renderLine(line))
	}
	return sb.String()
}

func (r *SimpleMarkdownRenderer) renderLine(line string) string {
	// Code blocks
	if strings.HasPrefix(line, "```") {
		return fmt.Sprintf("\x1b[90m%s\x1b[0m", line)
	}

	// Inline code
	result := ""
	inCode := false
	for _, ch := range line {
		if ch == '`' {
			if inCode {
				result += "\x1b[0m"
				inCode = false
			} else {
				result += "\x1b[38;5;246m" // gray for inline code
				inCode = true
			}
		} else if ch == '*' && !inCode {
			// Bold
			if len(result) > 0 && result[len(result)-2:] == "**" {
				result += "\x1b[1m"
			} else {
				result += "*"
			}
		} else if ch == '_' && !inCode {
			// Italic
			if len(result) > 0 && result[len(result)-2:] == "__" {
				result += "\x1b[3m"
			} else {
				result += "_"
			}
		} else {
			result += string(ch)
		}
	}

	if inCode {
		result += "\x1b[0m"
	}

	return result
}

// Helpers

func formatNumber(n uint32) string {
	s := fmt.Sprintf("%d", n)
	var out strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out.WriteString(",")
		}
		out.WriteRune(c)
	}
	return out.String()
}

func formatBudget(n uint32) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%dM", n/1_000_000)
	} else if n >= 1_000 {
		return fmt.Sprintf("%dk", n/1_000)
	}
	return fmt.Sprintf("%d", n)
}

func formatUSD(cost float64) string {
	if cost < 0.0005 {
		return "$0.00"
	}
	return fmt.Sprintf("$%.3f", cost)
}

func pluralize(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// Tests
func TestHeaderInfoDefaultHasExpectedFields() bool {
	info := DefaultHeaderInfo()
	return info.Model == "unknown" && info.PermissionMode == "danger-full-access" && info.Theme == "dark"
}

func TestFooterInfoComputesTotalTokens() bool {
	info := FooterInfo{InputTokens: 12000, OutputTokens: 847}
	return info.TotalTokens() == 12847
}

func TestFormatNumberAddsCommas() bool {
	return formatNumber(1234) == "1,234" && formatNumber(1_000_000) == "1,000,000" && formatNumber(0) == "0"
}

func TestFormatBudgetShorthand() bool {
	return formatBudget(200_000) == "200k" && formatBudget(1_500_000) == "1M" && formatBudget(999) == "999"
}

func TestFormatUSDShortRounds() bool {
	return formatUSD(0.0001) == "$0.00" && formatUSD(0.042) == "$0.042" && formatUSD(1.5) == "$1.500"
}

func TestBodyStatePushAndClear() bool {
	state := NewBodyState()
	state.PushLine("Hello")
	state.PushLine("World")
	if len(state.Lines) != 2 {
		return false
	}
	state.Clear()
	return len(state.Lines) == 0
}

func TestBodyStateScrolledUpFlag() bool {
	state := NewBodyState()
	if state.IsScrolledUp {
		return false
	}
	state.MarkScrolledUp(5)
	if !state.IsScrolledUp || state.ScrollOffset != 5 {
		return false
	}
	state.MarkAtBottom()
	return !state.IsScrolledUp && state.ScrollOffset == 0
}

func TestComponentRegistryTracksDirtyState() bool {
	reg := NewComponentRegistry()
	body := reg.Get("body")
	if !body.IsDirty() {
		return false
	}
	body.MarkClean()
	if body.IsDirty() {
		return false
	}
	body.MarkDirty()
	return body.IsDirty()
}

func TestIncrementalMarkdownStreamCommitsAndFlushes() bool {
	stream := NewIncrementalMarkdownStream()
	renderer := &SimpleMarkdownRenderer{}

	var out strings.Builder
	out.WriteString(stream.PushText("Hello", renderer))
	out.WriteString(stream.PushText("\n\nWorld", renderer))
	out.WriteString(stream.Flush(renderer))

	result := stream.Committed()
	return strings.Contains(result, "Hello") && strings.Contains(result, "World")
}
