// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// drainStreamCh drains all available messages from a buffered stream channel
// and returns concatenated text from bubbleStreamDeltaMsg instances.
func drainStreamCh(streamCh chan tea.Msg) string {
	var allText string
	for {
		select {
		case msg := <-streamCh:
			switch m := msg.(type) {
			case bubbleStreamDeltaMsg:
				allText += m.Text
			}
		default:
			// No more messages available right now.
			return allText
		}
	}
}

// TestBubbleStreamEmitterDedupCumulativeSnapshots verifies that the bubble
// stream emitter correctly detects and deduplicates vLLM-style cumulative
// snapshot deltas. In this mode each delta contains the full response so
// far ("Hello", "Hello world", "Hello world foo.") instead of true deltas
// ("", "Hello", " world", " foo."). Without dedup the emitter would send
// "HelloHello worldHello world foo." to the UI.
func TestBubbleStreamEmitterDedupCumulativeSnapshots(t *testing.T) {
	streamCh := make(chan tea.Msg, 64)
	emitter := newBubbleStreamEmitter(t.Context(), streamCh, time.Now())

	// Simulate cumulative snapshots from vLLM.
	deltas := []string{"Hello", "Hello world", "Hello world foo."}
	for _, d := range deltas {
		emitter.Emit(BubbleREPLStreamEvent{Text: d})
		// Flush to emit to channel.
		emitter.FlushText()
	}

	// Drain all messages from the channel.
	allText := drainStreamCh(streamCh)

	expected := "Hello world foo."
	if allText != expected {
		t.Errorf("expected %q, got %q (len %d vs %d)",
			expected, allText, len(expected), len(allText))
	}
}

// TestBubbleStreamEmitterTrueDeltasStillWork verifies that true-delta
// streams (the normal case where each delta is just the new token) are not
// affected by the cumulative snapshot dedup logic.
func TestBubbleStreamEmitterTrueDeltasStillWork(t *testing.T) {
	streamCh := make(chan tea.Msg, 64)
	emitter := newBubbleStreamEmitter(t.Context(), streamCh, time.Now())

	// Simulate true deltas from a standard provider.
	deltas := []string{"Hello", " world", " foo."}
	for _, d := range deltas {
		emitter.Emit(BubbleREPLStreamEvent{Text: d})
		// Flush to emit to channel.
		emitter.FlushText()
	}

	// Drain all messages from the channel.
	allText := drainStreamCh(streamCh)

	expected := "Hello world foo."
	if allText != expected {
		t.Errorf("expected %q, got %q (len %d vs %d)",
			expected, allText, len(expected), len(allText))
	}
}

// TestBubbleStreamEmitterMixedCumulativeAndTrue verifies that the emitter
// handles a mix correctly: if a true delta arrives that doesn't start with
// the cumulative prefix, it's treated as a true delta and appended normally.
func TestBubbleStreamEmitterMixedCumulativeAndTrue(t *testing.T) {
	streamCh := make(chan tea.Msg, 64)
	emitter := newBubbleStreamEmitter(t.Context(), streamCh, time.Now())

	// First: cumulative snapshots.
	emitter.Emit(BubbleREPLStreamEvent{Text: "Hello"})
	emitter.FlushText()
	emitter.Emit(BubbleREPLStreamEvent{Text: "Hello world"})
	emitter.FlushText()

	// Then: a true delta (perhaps from a different model or provider path
	// that switches mid-turn — unlikely but let's handle it).
	// " world" does NOT start with "Hello world", so it should be treated
	// as a true delta.
	emitter.Emit(BubbleREPLStreamEvent{Text: " world"})
	emitter.FlushText()

	// Drain all messages.
	allText := drainStreamCh(streamCh)

	// "Hello world" from cumulative snapshots, then " world" as true delta.
	expected := "Hello world world"
	if allText != expected {
		t.Errorf("expected %q, got %q", expected, allText)
	}
}