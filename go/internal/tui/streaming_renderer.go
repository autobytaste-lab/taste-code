// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// StreamingRenderer provides incremental text rendering as SSE deltas arrive — buffers partial lines, flushes complete lines with styling, handles markdown-like formatting for tool blocks inline.
package tui

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// StreamingRenderer renders streaming text output with cursor and progress indicators.
type StreamingRenderer struct {
	content    string
	cursorPos  int
	isActive   bool
	lastUpdate time.Time
	mu         sync.Mutex
}

// NewStreamingRenderer creates a new streaming renderer.
func NewStreamingRenderer() *StreamingRenderer {
	return &StreamingRenderer{
		isActive: false,
	}
}

// Start begins a new stream session.
func (r *StreamingRenderer) Start() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.content = ""
	r.cursorPos = 0
	r.isActive = true
	r.lastUpdate = time.Now()
}

// Append adds text to the current stream.
func (r *StreamingRenderer) Append(text string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.content += text
	r.cursorPos = len(r.content)
	r.lastUpdate = time.Now()
}

// Finish ends the stream and returns final content.
func (r *StreamingRenderer) Finish() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.isActive = false
	return r.content
}

// Render renders the current streaming state with cursor indicator.
func (r *StreamingRenderer) Render() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.isActive {
		return r.content
	}

	var sb strings.Builder
	sb.WriteString(r.content)

	// Add blinking cursor indicator
	now := time.Now()
	if now.Sub(r.lastUpdate).Milliseconds()%1000 < 500 {
		sb.WriteString("▌") // Block cursor
	} else {
		sb.WriteString("_") // Underline cursor
	}

	return sb.String()
}

// IsActive returns whether the stream is still active.
func (r *StreamingRenderer) IsActive() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.isActive
}

// ThinkingLine renders a thinking/processing indicator.
type ThinkingLine struct {
	state    int // 0=idle, 1=thinking, 2=processing
	duration time.Duration
	started  time.Time
	mu       sync.Mutex
}

const (
	ThinkingIdle = iota
	ThinkingActive
	Processing
)

// NewThinkingLine creates a new thinking line indicator.
func NewThinkingLine() *ThinkingLine {
	return &ThinkingLine{state: ThinkingIdle}
}

// SetThinking starts the thinking state.
func (t *ThinkingLine) SetThinking() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.state = ThinkingActive
	t.started = time.Now()
}

// SetProcessing starts the processing state.
func (t *ThinkingLine) SetProcessing() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.state = Processing
	t.started = time.Now()
}

// Clear clears the thinking line.
func (t *ThinkingLine) Clear() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.state = ThinkingIdle
}

// Render renders the current thinking state with animation.
func (t *ThinkingLine) Render() string {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.state == ThinkingIdle {
		return ""
	}

	elapsed := time.Since(t.started)
	dots := int(elapsed.Milliseconds()) / 300 % 4

	var dotsStr strings.Builder
	for i := 0; i < dots; i++ {
		dotsStr.WriteString(".")
	}

	switch t.state {
	case ThinkingActive:
		return fmt.Sprintf("⠋ Thinking%s", dotsStr.String())
	case Processing:
		return fmt.Sprintf("⚙️ Processing%s", dotsStr.String())
	default:
		return ""
	}
}

// ToolBlock renders a tool execution block with status.
type ToolBlock struct {
	name     string
	input    map[string]interface{}
	output   string
	status   string // "pending", "running", "success", "error"
	duration time.Duration
	started  time.Time
	mu       sync.Mutex
}

// NewToolBlock creates a new tool execution block.
func NewToolBlock(name string, input map[string]interface{}) *ToolBlock {
	return &ToolBlock{
		name:    name,
		input:   input,
		status:  "pending",
		started: time.Now(),
	}
}

// SetRunning marks the tool as running.
func (tb *ToolBlock) SetRunning() {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.status = "running"
}

// SetSuccess marks the tool as successful with output.
func (tb *ToolBlock) SetSuccess(output string) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.status = "success"
	tb.output = output
	tb.duration = time.Since(tb.started)
}

// SetError marks the tool as failed with error message.
func (tb *ToolBlock) SetError(errMsg string) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.status = "error"
	tb.output = fmt.Sprintf("Error: %s", errMsg)
	tb.duration = time.Since(tb.started)
}

// Render renders the tool block with status and output.
func (tb *ToolBlock) Render() string {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	var sb strings.Builder

	// Status icon
	switch tb.status {
	case "pending":
		sb.WriteString("⏳ ")
	case "running":
		sb.WriteString("🔄 ")
	case "success":
		sb.WriteString("✅ ")
	case "error":
		sb.WriteString("❌ ")
	default:
		sb.WriteString("  ")
	}

	sb.WriteString(fmt.Sprintf("**%s**", tb.name))

	if len(tb.input) > 0 {
		sb.WriteString(":")
		for k, v := range tb.input {
			sb.WriteString(fmt.Sprintf("\n  %s = %v", k, v))
		}
	}

	if tb.status == "running" {
		elapsed := time.Since(tb.started)
		sb.WriteString(fmt.Sprintf("\n  ⏱️ Running for %s...", formatDuration(elapsed)))
	} else if tb.output != "" {
		outputPreview := tb.output
		if len(outputPreview) > 200 {
			outputPreview = outputPreview[:200] + "..."
		}
		sb.WriteString(fmt.Sprintf("\n  %s", outputPreview))

		if tb.duration > 0 {
			sb.WriteString(fmt.Sprintf(" (%s)", formatDuration(tb.duration)))
		}
	}

	return sb.String()
}

// TurnSummary renders a summary of a completed turn.
type TurnSummary struct {
	iterations    int
	totalTokens   int
	inputTokens   int
	outputTokens  int
	toolCalls     int
	toolSuccesses int
	toolErrors    int
	duration      time.Duration
	hasCompaction bool
}

// NewTurnSummary creates a new turn summary.
func NewTurnSummary() *TurnSummary {
	return &TurnSummary{}
}

// AddToolCall records a tool call.
func (ts *TurnSummary) AddToolCall(success bool) {
	ts.toolCalls++
	if success {
		ts.toolSuccesses++
	} else {
		ts.toolErrors++
	}
}

// SetDuration sets the turn duration.
func (ts *TurnSummary) SetDuration(d time.Duration) {
	ts.duration = d
}

// SetCompaction marks that compaction occurred.
func (ts *TurnSummary) SetCompaction() {
	ts.hasCompaction = true
}

// Render renders a formatted summary of the turn.
func (ts *TurnSummary) Render() string {
	var sb strings.Builder

	sb.WriteString("=== Turn Summary ===\n")
	sb.WriteString(fmt.Sprintf("  Iterations: %d\n", ts.iterations))
	sb.WriteString(fmt.Sprintf("  Tokens: %d total (%d in, %d out)\n", ts.totalTokens, ts.inputTokens, ts.outputTokens))
	sb.WriteString(fmt.Sprintf("  Tool calls: %d (✅ %d, ❌ %d)\n", ts.toolCalls, ts.toolSuccesses, ts.toolErrors))

	if ts.duration > 0 {
		sb.WriteString(fmt.Sprintf("  Duration: %s\n", formatDuration(ts.duration)))
	}

	if ts.hasCompaction {
		sb.WriteString("  ⚠️ Session compaction occurred\n")
	}

	return sb.String()
}

// Helper functions.

func formatDuration(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("%dms", d.Milliseconds())
	case d < time.Minute:
		return fmt.Sprintf("%.1fs", d.Seconds())
	default:
		return fmt.Sprintf("%.1fm", d.Minutes())
	}
}
