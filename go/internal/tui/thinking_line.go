// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ThinkingLine provides animated indicator while the LLM is reasoning/processing — cycles through frames of an ASCII spinner with configurable animation interval.
package tui

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

// THINKING_TRACE_EXPANDED is a global flag controlling whether the full
// thinking trace is dumped after the collapsed summary.
var ThinkingTraceExpanded atomic.Bool

// init performs package initialization before normal execution starts.
func init() {
	ThinkingTraceExpanded.Store(false)
}

// ThinkingTraceExpanded returns true if the full thinking dump should be shown.
func ThinkingTraceExpandedFlag() bool {
	return ThinkingTraceExpanded.Load()
}

// ToggleThinkingTraceExpanded toggles the global thinking trace flag and returns the new state.
func ToggleThinkingTraceExpanded() bool {
	next := !ThinkingTraceExpanded.Load()
	ThinkingTraceExpanded.Store(next)
	return next
}

const thinkingSpinnerLen = 10

var thinkingSpinner = [thinkingSpinnerLen]string{
	"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏",
}

// StreamingThinking tracks one extended-thinking block while streaming to stdout.
type StreamingThinking struct {
	active       bool
	buffer       strings.Builder
	started      *time.Time
	lineSaved    bool
	emit         bool
	outputTokens uint32
	spinIdx      int
}

// NewStreamingThinking creates a new StreamingThinking instance.
func NewStreamingThinking(emit bool) *StreamingThinking {
	return &StreamingThinking{
		active:       false,
		buffer:       strings.Builder{},
		started:      nil,
		lineSaved:    false,
		emit:         emit,
		outputTokens: 0,
		spinIdx:      0,
	}
}

// IsActive returns true if the thinking block is currently active.
func (s *StreamingThinking) IsActive() bool {
	return s.active
}

// Begin starts streaming a thinking block with initial content.
func (s *StreamingThinking) Begin(initial string) error {
	s.active = true
	s.buffer.Reset()
	s.buffer.WriteString(initial)
	now := time.Now()
	s.started = &now
	s.lineSaved = false
	if s.emit && len(initial) > 0 {
		return s.redrawLine(nil, initial)
	}
	return nil
}

// AppendDelta appends a chunk of thinking text and redraws the line.
func (s *StreamingThinking) AppendDelta(chunk string) error {
	if !s.active {
		return nil
	}
	s.buffer.WriteString(chunk)
	if s.emit {
		return s.redrawLine(nil, "")
	}
	return nil
}

// Tick advances the spinner animation. Call every ~120ms during streaming.
func (s *StreamingThinking) Tick() error {
	if !s.active || !s.emit {
		return nil
	}
	s.spinIdx = (s.spinIdx + 1) % thinkingSpinnerLen
	return s.redrawLine(nil, "")
}

// SetTokens updates the output-token counter.
func (s *StreamingThinking) SetTokens(n uint32) {
	s.outputTokens = n
}

// RedactedOneShot handles a provider returning a redacted thinking block.
func (s *StreamingThinking) RedactedOneShot() error {
	s.reset()
	if s.emit {
		fmt.Println("")
		fmt.Printf("\x1b[2m  thinking  redacted\x1b[0m\n")
	}
	return nil
}

// FinalizeIfActive collapses live thinking into a compact summary line.
func (s *StreamingThinking) FinalizeIfActive() error {
	if !s.active {
		return nil
	}

	var secs uint64
	if s.started != nil {
		secs = uint64(time.Since(*s.started).Seconds())
	}

	tokensPart := ""
	if s.outputTokens > 0 {
		tokensPart = fmt.Sprintf(" (%s tokens)", formatNumber(s.outputTokens))
	}

	if s.emit {
		if s.lineSaved {
			fmt.Printf("\r\x1b[K")
		} else {
			fmt.Println("")
		}
		// Green checkmark for completed thinking.
		fmt.Printf("\x1b[32m  ✓\x1b[0m\x1b[2m  thinking  %ds%s\x1b[0m\n", secs, tokensPart)

		if ThinkingTraceExpandedFlag() && s.buffer.Len() > 0 {
			fmt.Println(strings.TrimSpace(s.buffer.String()))
		}
	}

	s.reset()
	return nil
}

// StreamingThinking.redrawLine implements the redraw line operation for the StreamingThinking
// receiver.
func (s *StreamingThinking) redrawLine(_ interface{}, initial string) error {
	if s.started == nil {
		return nil
	}

	secs := uint64(time.Since(*s.started).Seconds())
	spinner := thinkingSpinner[s.spinIdx%thinkingSpinnerLen]

	tokensPart := ""
	if s.outputTokens > 0 {
		tokensPart = fmt.Sprintf("  %s tokens", formatNumber(s.outputTokens))
	}

	var display string
	if s.lineSaved {
		display = fmt.Sprintf("  %s  \x1b[36mthinking\x1b[0m  \x1b[33m%ds\x1b[0m%s", spinner, secs, tokensPart)
	} else {
		display = fmt.Sprintf("\n  %s  \x1b[36mthinking\x1b[0m  \x1b[33m%ds\x1b[0m%s", spinner, secs, tokensPart)
	}

	if s.lineSaved {
		fmt.Printf("\r\x1b[K")
	} else {
		fmt.Println("")
		s.lineSaved = true
	}
	fmt.Printf("\x1b[2m%s\x1b[0m", display)
	return nil
}

// StreamingThinking.reset implements the reset operation for the StreamingThinking receiver.
func (s *StreamingThinking) reset() {
	s.active = false
	s.buffer.Reset()
	s.started = nil
	s.lineSaved = false
}
