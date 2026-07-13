// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"strings"
	"testing"
)

// ── FilterSessions tests (port of session_picker.rs tests) ────────────────────

func TestFilterByTitle(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abc123", Title: "Fix auth bug", LastUpdated: "2h ago", MessageCount: 10},
		{ID: "def456", Title: "Add streaming", LastUpdated: "1d ago", MessageCount: 5},
	}
	filtered := FilterSessions(sessions, "auth")
	if len(filtered) != 1 {
		t.Fatalf("expected 1 result, got %d", len(filtered))
	}
	if filtered[0].ID != "abc123" {
		t.Errorf("expected ID abc123, got %s", filtered[0].ID)
	}
}

// TestFilterByID verifies the behavior covered by filter by id.
func TestFilterByID(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abc123", Title: "Fix auth bug", LastUpdated: "2h ago", MessageCount: 10},
	}
	filtered := FilterSessions(sessions, "ABC")
	if len(filtered) != 1 {
		t.Fatalf("expected 1 result, got %d", len(filtered))
	}
}

// TestFilterEmptyReturnsAll verifies the behavior covered by filter empty returns all.
func TestFilterEmptyReturnsAll(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abc", Title: "test", LastUpdated: "now", MessageCount: 1},
	}
	filtered := FilterSessions(sessions, "")
	if len(filtered) != 1 {
		t.Fatalf("expected 1 result, got %d", len(filtered))
	}
}

// TestFilterNoMatchReturnsEmpty verifies the behavior covered by filter no match returns empty.
func TestFilterNoMatchReturnsEmpty(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abc", Title: "test", LastUpdated: "now", MessageCount: 1},
	}
	filtered := FilterSessions(sessions, "xyz")
	if len(filtered) != 0 {
		t.Fatalf("expected 0 results, got %d", len(filtered))
	}
}

// ── TruncateStr tests ─────────────────────────────────────────────────────────

func TestTruncateLongString(t *testing.T) {
	s := strings.Repeat("a", 100)
	truncated := TruncateStr(s, 10)
	if len([]rune(truncated)) != 10 {
		t.Fatalf("expected 10 chars, got %d", len([]rune(truncated)))
	}
	if !strings.HasSuffix(truncated, "…") {
		t.Error("expected truncated string to end with …")
	}
}

// TestTruncateShortString verifies the behavior covered by truncate short string.
func TestTruncateShortString(t *testing.T) {
	s := "hello"
	truncated := TruncateStr(s, 10)
	if truncated != "hello" {
		t.Errorf("expected 'hello', got %q", truncated)
	}
}

// TestTruncateExactLength verifies the behavior covered by truncate exact length.
func TestTruncateExactLength(t *testing.T) {
	s := "hello"
	truncated := TruncateStr(s, 5)
	if truncated != "hello" {
		t.Errorf("expected 'hello', got %q", truncated)
	}
}

// ── SessionPicker tests ───────────────────────────────────────────────────────

func TestSessionPickerEmpty(t *testing.T) {
	picker := NewSessionPicker(nil)
	if picker.Render() != "No sessions available." {
		t.Errorf("expected 'No sessions available.', got %q", picker.Render())
	}
}

// TestSessionPickerSelected verifies the behavior covered by session picker selected.
func TestSessionPickerSelected(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abc123", Title: "Fix auth bug", LastUpdated: "2h ago", MessageCount: 10},
		{ID: "def456", Title: "Add streaming", LastUpdated: "1d ago", MessageCount: 5},
	}
	picker := NewSessionPicker(sessions)
	selected, ok := picker.Selected()
	if !ok {
		t.Fatal("expected a selected session")
	}
	if selected.ID != "abc123" {
		t.Errorf("expected ID abc123, got %s", selected.ID)
	}
}

// TestSessionPickerNavigation verifies the behavior covered by session picker navigation.
func TestSessionPickerNavigation(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abc123", Title: "Fix auth bug", LastUpdated: "2h ago", MessageCount: 10},
		{ID: "def456", Title: "Add streaming", LastUpdated: "1d ago", MessageCount: 5},
	}
	picker := NewSessionPicker(sessions)

	// Move down
	picker.MoveDown()
	selected, ok := picker.Selected()
	if !ok || selected.ID != "def456" {
		t.Errorf("expected def456 after MoveDown, got %v", selected)
	}

	// Move up
	picker.MoveUp()
	selected, ok = picker.Selected()
	if !ok || selected.ID != "abc123" {
		t.Errorf("expected abc123 after MoveUp, got %v", selected)
	}
}

// TestSessionPickerMoveUpAtTop verifies the behavior covered by session picker move up at top.
func TestSessionPickerMoveUpAtTop(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abc123", Title: "Fix auth bug", LastUpdated: "2h ago", MessageCount: 10},
	}
	picker := NewSessionPicker(sessions)
	moved := picker.MoveUp()
	if moved {
		t.Error("expected MoveUp to return false at top")
	}
}

// TestSessionPickerMoveDownAtBottom verifies the behavior covered by session picker move down
// at bottom.
func TestSessionPickerMoveDownAtBottom(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abc123", Title: "Fix auth bug", LastUpdated: "2h ago", MessageCount: 10},
	}
	picker := NewSessionPicker(sessions)
	moved := picker.MoveDown()
	if moved {
		t.Error("expected MoveDown to return false at bottom")
	}
}

// TestSessionPickerFilter verifies the behavior covered by session picker filter.
func TestSessionPickerFilter(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abc123", Title: "Fix auth bug", LastUpdated: "2h ago", MessageCount: 10},
		{ID: "def456", Title: "Add streaming", LastUpdated: "1d ago", MessageCount: 5},
	}
	picker := NewSessionPicker(sessions)
	picker.SetFilter("auth")

	selected, ok := picker.Selected()
	if !ok || selected.ID != "abc123" {
		t.Errorf("expected abc123 after filtering 'auth', got %v", selected)
	}

	visible := picker.VisibleSessions()
	if len(visible) != 1 {
		t.Errorf("expected 1 visible session, got %d", len(visible))
	}
}

// TestSessionPickerFilterResetsCursor verifies the behavior covered by session picker filter
// resets cursor.
func TestSessionPickerFilterResetsCursor(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abc123", Title: "Fix auth bug", LastUpdated: "2h ago", MessageCount: 10},
		{ID: "def456", Title: "Add streaming", LastUpdated: "1d ago", MessageCount: 5},
	}
	picker := NewSessionPicker(sessions)
	picker.MoveDown() // cursor at 1
	picker.SetFilter("auth")
	if picker.cursor != 0 {
		t.Errorf("expected cursor reset to 0, got %d", picker.cursor)
	}
}

// TestSessionPickerRenderWithFilter verifies the behavior covered by session picker render
// with filter.
func TestSessionPickerRenderWithFilter(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abc123", Title: "Fix auth bug", LastUpdated: "2h ago", MessageCount: 10},
		{ID: "def456", Title: "Add streaming", LastUpdated: "1d ago", MessageCount: 5},
	}
	picker := NewSessionPicker(sessions)
	picker.SetFilter("auth")

	rendered := picker.Render()
	if !strings.Contains(rendered, "Filter: auth_") {
		t.Error("expected filter line in rendered output")
	}
	if !strings.Contains(rendered, "Fix auth bug") {
		t.Error("expected 'Fix auth bug' in rendered output")
	}
	if strings.Contains(rendered, "Add streaming") {
		t.Error("did not expect 'Add streaming' in filtered output")
	}
}

// TestSessionPickerRenderTruncatesLongID verifies the behavior covered by session picker
// render truncates long id.
func TestSessionPickerRenderTruncatesLongID(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abcdef1234567890", Title: "Short", LastUpdated: "now", MessageCount: 1},
	}
	picker := NewSessionPicker(sessions)

	rendered := picker.Render()
	if strings.Contains(rendered, "abcdef1234567890") {
		t.Error("expected long ID to be truncated")
	}
	if !strings.Contains(rendered, "abcdef12") {
		t.Error("expected truncated ID 'abcdef12'")
	}
}

// ── GradientHeader tests ──────────────────────────────────────────────────────

func TestGradientHeaderRender(t *testing.T) {
	h := NewGradientHeader("Title", "Subtitle", 40)
	rendered := h.Render()
	if !strings.Contains(rendered, "Title") {
		t.Error("expected 'Title' in rendered output")
	}
	if !strings.Contains(rendered, "Subtitle") {
		t.Error("expected 'Subtitle' in rendered output")
	}
}

// TestGradientHeaderNoSubtitle verifies the behavior covered by gradient header no subtitle.
func TestGradientHeaderNoSubtitle(t *testing.T) {
	h := NewGradientHeader("Title", "", 40)
	rendered := h.Render()
	if !strings.Contains(rendered, "Title") {
		t.Error("expected 'Title' in rendered output")
	}
	if strings.Contains(rendered, "Subtitle") {
		t.Error("did not expect 'Subtitle' in rendered output")
	}
}

// TestGradientHeaderDefaultWidth verifies the behavior covered by gradient header default width.
func TestGradientHeaderDefaultWidth(t *testing.T) {
	h := NewGradientHeader("Title", "", 0)
	rendered := h.Render()
	line := strings.Split(rendered, "\n")[0]
	if len([]rune(line)) != 60 {
		t.Errorf("expected width 60, got %d", len([]rune(line)))
	}
}
