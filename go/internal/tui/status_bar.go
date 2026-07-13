// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// StatusBar: bottom bar showing model, provider, permission mode, context window usage (used/max tokens), and session status using Lip Gloss styled segments.
package tui

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// LlmStatus represents what the LLM is currently doing — drives the animated footer display.
type LlmStatus int

const (
	LlmIdle LlmStatus = iota
	LlmWaiting
	LlmPromptProcessing
	LlmThinking
	LlmStreaming
	LlmPlanning
	LlmExecutingTool
)

// LlmStatus.String returns the string representation used for display and logging.
func (s LlmStatus) String() string {
	switch s {
	case LlmIdle:
		return "idle"
	case LlmWaiting:
		return "waiting"
	case LlmPromptProcessing:
		return "processing"
	case LlmThinking:
		return "thinking"
	case LlmStreaming:
		return "streaming"
	case LlmPlanning:
		return "planning"
	case LlmExecutingTool:
		return "executing"
	default:
		return "unknown"
	}
}

// SpinnerColor returns the ANSI color code for this status.
func (s LlmStatus) SpinnerColor() string {
	switch s {
	case LlmIdle:
		return "\x1b[90m" // DarkGrey
	case LlmWaiting:
		return "\x1b[33m" // Yellow
	case LlmPromptProcessing:
		return "\x1b[35m" // Magenta
	case LlmThinking:
		return "\x1b[36m" // Cyan
	case LlmStreaming:
		return "\x1b[32m" // Green
	case LlmPlanning:
		return "\x1b[34m" // Blue
	case LlmExecutingTool:
		return "\x1b[38;5;208m" // Orange (256-color)
	default:
		return "\x1b[90m"
	}
}

// StepLabel returns the step counter string for tool execution display.
func (s LlmStatus) StepLabel(toolName string, step uint32, total *uint32) string {
	if s != LlmExecutingTool || toolName == "" {
		return ""
	}
	if total != nil && *total > 0 {
		return fmt.Sprintf("step %d/%d", step, *total)
	}
	return fmt.Sprintf("step %d", step)
}

// ScrollRegionSetup reserves the bottom row for the status bar by setting the terminal scroll region.
func ScrollRegionSetup(out io.Writer) error {
	_, rows := TerminalSize()
	if rows < 3 {
		return nil
	}
	// Save cursor, set scroll region (ANSI CSI Ps;Ps r), restore cursor.
	fmt.Fprint(out, "\x1b7")
	fmt.Fprintf(out, "\x1b[1;%dr", rows-2)
	fmt.Fprint(out, "\x1b8")
	return out.(io.Closer).Close() // best-effort flush via Close; callers should Flush explicitly
}

// ScrollRegionTeardown restores the terminal scroll region to full screen.
func ScrollRegionTeardown(out io.Writer) error {
	_, err := fmt.Fprint(out, "\x1b[r")
	if f, ok := out.(interface{ Flush() error }); ok {
		return f.Flush()
	}
	return err
}

// TerminalSize returns the current terminal dimensions (cols, rows).
func TerminalSize() (int, int) {
	// In a real implementation this would use syscall or crossterm.
	// For now return a sensible default.
	return 80, 24
}

// StatusBar is a persistent one-line status bar rendered on the terminal's bottom row.
type StatusBar struct {
	Model             string
	InputTokens       uint32
	OutputTokens      uint32
	TokenBudget       *uint32
	CostUSD           float64
	SessionID         string
	GitBranch         *string
	ContextWindowUsed uint32
	ContextWindowMax  *uint32
	LlmStatus         LlmStatus
	TokensPerSecond   float64
	ToolName          string
	ToolStep          uint32
	ToolTotal         *uint32
	RequestStartedAt  *time.Time
	PromptProgress    *float32 // fractional [0,1] for prompt processing
	AutoByTaste        string
}

// Default returns a zero-value StatusBar.
func DefaultStatusBar() StatusBar {
	return StatusBar{
		Model: "unknown",
	}
}

// TotalTokens returns the sum of input and output tokens.
func (s *StatusBar) TotalTokens() uint32 {
	return s.InputTokens + s.OutputTokens
}

// FormatPlain produces a plain-text status line, truncating for narrow terminals.
func (s *StatusBar) FormatPlain(maxWidth int) string {
	if maxWidth <= 0 {
		maxWidth = 80
	}
	var showBranch bool
	if s.GitBranch != nil && *s.GitBranch != "" {
		showBranch = true
	}
	showIn := true
	shortSession := false
	showBudget := s.TokenBudget != nil && *s.TokenBudget > 0

	for {
		session := s.sessionDisplay(shortSession)
		line := s.composePlain(showBranch, showIn, session, showBudget)
		if len([]rune(line)) <= maxWidth {
			return line
		}
		if showBranch {
			showBranch = false
			continue
		}
		if !shortSession && len(s.SessionID) > 8 {
			shortSession = true
			continue
		}
		if showBudget {
			showBudget = false
			continue
		}
		if showIn {
			showIn = false
			continue
		}
		return truncateRuneCount(line, maxWidth)
	}
}

// StatusBar.sessionDisplay implements the session display operation for the StatusBar receiver.
func (s *StatusBar) sessionDisplay(aggressive bool) string {
	if s.SessionID == "" {
		return "—"
	}
	runes := []rune(s.SessionID)
	count := len(runes)
	if aggressive {
		if count <= 6 {
			return s.SessionID
		}
		prefix := string(runes[:4])
		return prefix + "…"
	}
	if count <= 12 {
		return s.SessionID
	}
	prefix := string(runes[:8])
	return prefix + "…"
}

// StatusBar.composePlain implements the compose plain operation for the StatusBar receiver.
func (s *StatusBar) composePlain(includeBranch, includeIn bool, session string, includeBudget bool) string {
	total := s.TotalTokens()
	var tokensBody string
	if includeBudget && s.TokenBudget != nil && *s.TokenBudget > 0 {
		tokensBody = fmt.Sprintf("%s/%s", formatNumber(total), formatBudget(*s.TokenBudget))
	} else {
		tokensBody = formatNumber(total)
	}

	var parts []string
	parts = append(parts, fmt.Sprintf("model:%s", s.Model))
	parts = append(parts, fmt.Sprintf("tokens:%s", tokensBody))
	if speed := formatStatusTokenSpeed(s.TokensPerSecond); speed != "" {
		parts = append(parts, fmt.Sprintf("speed:%s", speed))
	}

	if includeIn {
		var inBody string
		if s.ContextWindowMax != nil && *s.ContextWindowMax > 0 {
			inBody = fmt.Sprintf("%s/%s", formatContextWindowNumberUsage(s.ContextWindowUsed, *s.ContextWindowMax), formatBudget(*s.ContextWindowMax))
		} else {
			inBody = formatNumber(s.ContextWindowUsed)
		}
		parts = append(parts, fmt.Sprintf("in:%s", inBody))
	}

	parts = append(parts, fmt.Sprintf("cost:%s", formatUSDShort(s.CostUSD)))
	parts = append(parts, fmt.Sprintf("session:%s", session))

	if includeBranch && s.GitBranch != nil && *s.GitBranch != "" {
		parts = append(parts, fmt.Sprintf("branch:%s", *s.GitBranch))
	}
	if AutoByTaste := strings.TrimSpace(s.AutoByTaste); AutoByTaste != "" {
		parts = append(parts, "AutoByTaste:"+AutoByTaste)
	}

	line := strings.Join(parts, "  ")

	// Append high-utilization warning when context exceeds 80%.
	if s.ContextWindowMax != nil && *s.ContextWindowMax > 0 {
		max := *s.ContextWindowMax
		if contextWindowAbovePercent(s.ContextWindowUsed, max, 80) {
			line += "  ⚠ /compact or /clear"
		}
	}

	return line
}

// Render draws the status bar on the terminal.
func (s *StatusBar) Render(out io.Writer) error {
	cols, rows := TerminalSize()
	if rows < 3 || cols == 0 {
		return nil
	}
	lastRow := rows - 1
	separatorRow := rows - 2

	fmt.Fprint(out, "\x1b7") // Save cursor

	if s.LlmStatus == LlmIdle {
		fmt.Fprintf(out, "\x1b[%d;H\x1b[2K", separatorRow)
		fmt.Fprintf(out, "\x1b[%d;H\x1b[2K", lastRow)
		plain := s.FormatPlain(cols)
		s.queueColoredSpans(out, plain)
	} else {
		// Streaming: animated status on separator_row, static info line below.
		fmt.Fprintf(out, "\x1b[%d;H\x1b[2K", separatorRow)
		s.queueLlmStatusLine(out, cols)
		fmt.Fprintf(out, "\x1b[%d;H\x1b[2K", lastRow)
		plain := s.FormatPlain(cols)
		s.queueColoredSpans(out, plain)
	}

	fmt.Fprint(out, "\x1b8") // Restore cursor
	return flushWriter(out)
}

// queueLlmStatusLine draws the footer during LLM activity.
func (s *StatusBar) queueLlmStatusLine(out io.Writer, cols int) {
	var elapsed time.Duration
	if s.RequestStartedAt != nil {
		elapsed = time.Since(*s.RequestStartedAt)
	}
	timer := formatElapsed(elapsed)
	status := s.LlmStatus.String()

	inTok := formatNumber(s.InputTokens)
	outTok := formatNumber(s.OutputTokens)
	speedTok := formatStatusTokenSpeed(s.TokensPerSecond)
	modelAbbrev := truncateRuneCount(s.Model, 24)

	// Context percentage segment.
	var ctxStr string
	if s.ContextWindowMax != nil && *s.ContextWindowMax > 0 {
		pct := contextWindowPercent(s.ContextWindowUsed, *s.ContextWindowMax)
		ctxStr = fmt.Sprintf("  ctx:%d%%", pct)
	}

	// Prompt processing progress.
	var progressSegment string
	if s.LlmStatus == LlmPromptProcessing && s.PromptProgress != nil {
		progressSegment = fmt.Sprintf("  %.0f%%", float64(*s.PromptProgress)*100.0)
	}

	// Tool execution step label.
	var extraSegment string
	if s.LlmStatus == LlmExecutingTool && s.ToolName != "" {
		stepLabel := s.LlmStatus.StepLabel(s.ToolName, s.ToolStep, s.ToolTotal)
		truncatedTool := truncateRuneCount(displayToolName(s.ToolName), 20)
		extraSegment = fmt.Sprintf("  %s · %s", stepLabel, truncatedTool)
	}

	speedSegment := ""
	if speedTok != "" {
		speedSegment = "   " + speedTok
	}

	content := fmt.Sprintf("  %s%s%s   %s   ↑ %s   ↓ %s%s%s   %s",
		status, progressSegment, extraSegment, timer, inTok, outTok, speedSegment, ctxStr, modelAbbrev)

	contentLen := len([]rune(content))
	pad := cols - contentLen
	if pad < 0 {
		pad = 0
	}

	ctxColor := "\x1b[32m" // Green default
	if s.ContextWindowMax != nil && *s.ContextWindowMax > 0 {
		pct := contextWindowPercent(s.ContextWindowUsed, *s.ContextWindowMax)
		switch {
		case pct > 80:
			ctxColor = "\x1b[31m" // Red
		case pct >= 50:
			ctxColor = "\x1b[33m" // Yellow
		default:
			ctxColor = "\x1b[32m" // Green
		}
	}

	fmt.Fprintf(out, "\x1b[48;2;15;20;40m") // Dark background
	fmt.Fprintf(out, "%s", s.LlmStatus.SpinnerColor())
	fmt.Fprint(out, status)

	if progressSegment != "" {
		fmt.Fprintf(out, "\x1b[35m%s", progressSegment) // Magenta
	}

	if extraSegment != "" {
		toolColor := "\x1b[90m"
		if s.LlmStatus == LlmExecutingTool {
			toolColor = "\x1b[38;5;208m" // Orange
		}
		fmt.Fprintf(out, "%s%s", toolColor, extraSegment)
	}

	fmt.Fprint(out, "\x1b[90m   ")
	fmt.Fprintf(out, "\x1b[33m%s", timer)
	fmt.Fprint(out, "\x1b[90m   ↑ ")
	fmt.Fprintf(out, "\x1b[38;2;150;200;255m%s", inTok)
	fmt.Fprint(out, "\x1b[90m   ↓ ")
	fmt.Fprintf(out, "\x1b[32m%s", outTok)
	if speedTok != "" {
		fmt.Fprint(out, "\x1b[90m   ")
		fmt.Fprintf(out, "\x1b[38;2;125;211;252m%s", speedTok)
	}

	if ctxStr != "" {
		fmt.Fprint(out, "\x1b[90m  ctx:")
		fmt.Fprintf(out, "%s", ctxColor)
		ctxValue := strings.TrimPrefix(ctxStr, "  ctx:")
		fmt.Fprint(out, ctxValue)
	}

	fmt.Fprintf(out, "\x1b[38;2;80;80;100m   %s", modelAbbrev)
	if pad > 0 {
		fmt.Fprint(out, strings.Repeat("\x1b[90m ", pad))
	}
	fmt.Fprint(out, "\x1b[0m") // Reset
}

// queueColoredSpans renders a plain-text status line with ANSI color segments.
func (s *StatusBar) queueColoredSpans(out io.Writer, plain string) {
	segments := strings.Split(plain, "  ")
	for i, seg := range segments {
		if i > 0 {
			fmt.Fprint(out, "  ")
		}
		switch {
		case strings.HasPrefix(seg, "model:"):
			rest := strings.TrimPrefix(seg, "model:")
			fmt.Fprintf(out, "\x1b[90mmodel:\x1b[0m\x1b[36m%s\x1b[0m", rest)
		case strings.HasPrefix(seg, "tokens:"):
			rest := strings.TrimPrefix(seg, "tokens:")
			fmt.Fprintf(out, "\x1b[90mtokens:\x1b[0m\x1b[33m%s\x1b[0m", rest)
		case strings.HasPrefix(seg, "speed:"):
			rest := strings.TrimPrefix(seg, "speed:")
			fmt.Fprintf(out, "\x1b[90mspeed:\x1b[0m\x1b[36m%s\x1b[0m", rest)
		case strings.HasPrefix(seg, "cost:"):
			rest := strings.TrimPrefix(seg, "cost:")
			fmt.Fprintf(out, "\x1b[90mcost:\x1b[0m\x1b[32m%s\x1b[0m", rest)
		case strings.HasPrefix(seg, "session:"):
			rest := strings.TrimPrefix(seg, "session:")
			fmt.Fprintf(out, "\x1b[90msession:\x1b[0m\x1b[35m%s\x1b[0m", rest)
		case strings.HasPrefix(seg, "branch:"):
			rest := strings.TrimPrefix(seg, "branch:")
			fmt.Fprintf(out, "\x1b[90mbranch:\x1b[0m\x1b[34m%s\x1b[0m", rest)
		case strings.HasPrefix(seg, "in:"):
			rest := strings.TrimPrefix(seg, "in:")
			inColor := "\x1b[36m" // Cyan default
			if s.ContextWindowMax != nil && *s.ContextWindowMax > 0 {
				pct := contextWindowPercent(s.ContextWindowUsed, *s.ContextWindowMax)
				switch {
				case pct > 80:
					inColor = "\x1b[31m" // Red
				case pct >= 50:
					inColor = "\x1b[33m" // Yellow
				default:
					inColor = "\x1b[36m" // Cyan
				}
			}
			fmt.Fprintf(out, "\x1b[90min:\x1b[0m%s%s\x1b[0m", inColor, rest)
		case strings.HasPrefix(seg, "⚠"):
			fmt.Fprintf(out, "\x1b[31m%s\x1b[0m", seg)
		default:
			fmt.Fprintf(out, "\x1b[90m%s\x1b[0m", seg)
		}
	}
}

// --- Helper functions (shared with layout.go) ---

func formatUSDShort(cost float64) string {
	if cost < 0.0005 {
		return "$0.00"
	}
	return fmt.Sprintf("$%.3f", cost)
}

// formatStatusTokenSpeed implements the format status token speed operation.
func formatStatusTokenSpeed(tokensPerSecond float64) string {
	return formatTokenSpeed(tokensPerSecond)
}

// truncateRuneCount truncates a string to at most max runes, appending '…' if truncated.
func truncateRuneCount(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	take := max - 1
	if take < 0 {
		take = 0
	}
	return string(runes[:take]) + "…"
}

// formatElapsed formats a Duration as MmSs or S.s seconds.
func formatElapsed(elapsed time.Duration) string {
	totalSec := elapsed.Seconds()
	if totalSec >= 60 {
		m := int(totalSec) / 60
		s := int(totalSec) % 60
		return fmt.Sprintf("%dm%02ds", m, s)
	}
	return fmt.Sprintf("%.1fs", float64(elapsed.Milliseconds())/1000.0)
}

// flushWriter attempts to call Flush on a writer if it implements the interface.
func flushWriter(w io.Writer) error {
	if f, ok := w.(interface{ Flush() error }); ok {
		return f.Flush()
	}
	return nil
}
